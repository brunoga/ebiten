// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

import (
	"fmt"
	"math"
	"slices"

	"github.com/ebitengine/purego"
)

// This file is the window part of the Wayland platform, after wl_window.c of
// GLFW 3.4.
//
// Some functions of the platform do nothing on Wayland, because the
// protocols give a client no way to do what they ask, or because the
// platform does not do it yet. This is the complete list.
//
// A Wayland client cannot do these:
//
//   - platformSetWindowPosWayland and platformGetWindowPosWayland: a client
//     cannot place or find its window. The platform keeps a position on the
//     monitor of the window. See wl_monitor_linbsd.go.
//   - platformSetCursorPosWayland: a client cannot move the pointer.
//   - platformSetWindowFloatingWayland: a client cannot keep its window
//     above the others.
//   - platformGetWindowOpacityWayland and platformSetWindowOpacityWayland:
//     there is no opacity of a whole window. The opacity is always 1.
//   - platformRestoreWindowWayland for a minimized window: only the user can
//     bring it back. A maximized window is restored.
//   - platformWindowIconifiedWayland: the compositor does not say whether a
//     window is minimized. The answer follows the requests of the program.
//   - platformSetWindowIconWayland: the icon comes from the desktop entry
//     that matches the app ID.
//
// The platform does not do these yet:
//
//   - platformFocusWindowWayland and platformRequestWindowAttentionWayland,
//     which need the xdg-activation protocol.
//   - platformSetWindowMousePassthroughWayland, which needs an empty input
//     region.
//   - platformSetWindowAspectRatioWayland, which the platform would have to
//     apply to each size from the compositor.
//   - platformGetWindowFrameSizeWayland for decorations that the compositor
//     or libdecor draws, whose sizes are not known. It is exact for the
//     plain decorations.
//   - platformAppendVideoModesWayland lists the current mode only.
//   - platformSetClipboardStringWayland and
//     platformGetClipboardStringWayland, which need wl_data_device.

// pixelsFromLogical converts a logical length to buffer pixels. The
// fractional-scale protocol requires rounding half away from zero.
func pixelsFromLogical(logical int, scale uint32) int {
	return max(1, (logical*int(scale)+wlScaleDenominator/2)/wlScaleDenominator)
}

// logicalFromPixels converts a length in buffer pixels to logical
// coordinates.
func logicalFromPixels(pixels int, scale uint32) int {
	return max(1, int(math.Round(float64(pixels)*wlScaleDenominator/float64(scale))))
}

// applySize gives the window a logical size and a buffer size, and tells the
// shared core when the buffer size has changed.
func (w *Window) applySize(width, height, fbWidth, fbHeight int) {
	if !w.platform.wl.sizeMandatory && w.monitor == nil {
		w.platform.wl.restoreWidth = width
		w.platform.wl.restoreHeight = height
	}

	if w.platform.wl.viewport == 0 {
		// Without a viewport, the buffer must be the logical size times the
		// whole scale. Any other size is a protocol error.
		s := int(w.platform.wl.scale / wlScaleDenominator)
		fbWidth, fbHeight = width*s, height*s
	}

	logicalChanged := width != w.platform.wl.width || height != w.platform.wl.height
	fbChanged := fbWidth != w.platform.wl.fbWidth || fbHeight != w.platform.wl.fbHeight
	if !logicalChanged && !fbChanged {
		return
	}

	w.platform.wl.width = width
	w.platform.wl.height = height
	w.platform.wl.fbWidth = fbWidth
	w.platform.wl.fbHeight = fbHeight

	// The viewport maps the buffer to the logical size, whatever the ratio
	// between the two is. The new state takes effect with the next commit,
	// which is the next buffer swap.
	if w.platform.wl.viewport != 0 {
		wlRequest(w.platform.wl.viewport, wpViewportSetDestination, wlInt(int32(width)), wlInt(int32(height)))
	}
	if w.platform.wl.eglWindow != 0 {
		w.platform.wl.swapMutex.Lock()
		w.platform.wl.bufferChanged = true
		w.platform.wl.bufferWidth = fbWidth
		w.platform.wl.bufferHeight = fbHeight
		w.platform.wl.swapMutex.Unlock()
	}
	w.updateSizeLimits()
	w.updateDecorations()

	if fbChanged {
		w.inputFramebufferSize(fbWidth, fbHeight)
		w.inputWindowSize(fbWidth, fbHeight)
	}
}

// resizeLogical gives the window a logical size and the buffer size that
// follows from it.
func (w *Window) resizeLogical(width, height int) {
	fbWidth := pixelsFromLogical(width, w.platform.wl.scale)
	fbHeight := pixelsFromLogical(height, w.platform.wl.scale)
	if w.platform.wl.fullscreen && w.platform.wl.modeWidth > 0 && w.platform.wl.modeHeight > 0 {
		fbWidth = w.platform.wl.modeWidth
		fbHeight = w.platform.wl.modeHeight
	}
	w.applySize(width, height, fbWidth, fbHeight)
}

// setScale changes the scale of the window. The logical size stays and the
// buffer size follows the scale.
func (w *Window) setScale(scale uint32) {
	if w.platform.wl.viewport == 0 {
		// Without a viewport only whole scales are possible.
		scale = (scale + wlScaleDenominator - 1) / wlScaleDenominator * wlScaleDenominator
	}
	if scale == 0 || scale == w.platform.wl.scale {
		return
	}
	w.platform.wl.scale = scale
	if w.platform.wl.viewport == 0 {
		// The new scale must come with a buffer of the new size, which the
		// next swap after this one attaches.
		w.platform.wl.swapMutex.Lock()
		w.platform.wl.bufferChanged = true
		w.platform.wl.bufferScale = int(scale / wlScaleDenominator)
		w.platform.wl.bufferWidth = w.platform.wl.fbWidth
		w.platform.wl.bufferHeight = w.platform.wl.fbHeight
		w.platform.wl.swapMutex.Unlock()
	}
	w.resizeLogical(w.platform.wl.width, w.platform.wl.height)

	s := float32(scale) / wlScaleDenominator
	w.inputWindowContentScale(s, s)

	// The cursor follows the scale of the window.
	w.applyCursor()
}

// updateSizeLimits sends the size limits of the window to the compositor.
func (w *Window) updateSizeLimits() {
	if !w.hasShell() {
		return
	}

	// A fullscreen window has no limits, because a compositor may refuse to
	// make a window fullscreen when the window cannot have the size of the
	// monitor.
	var minWidth, minHeight, maxWidth, maxHeight int
	if w.monitor == nil {
		if !w.resizable {
			// A window that just left fullscreen still has the size of the
			// monitor until the compositor configures it, so the limits
			// are the size that the window returns to.
			minWidth, minHeight = w.platform.wl.width, w.platform.wl.height
			if w.platform.wl.sizeMandatory && w.platform.wl.restoreWidth > 0 && w.platform.wl.restoreHeight > 0 {
				minWidth, minHeight = w.platform.wl.restoreWidth, w.platform.wl.restoreHeight
			}
			maxWidth, maxHeight = minWidth, minHeight
		} else {
			limit := func(pixels int) int {
				if pixels == DontCare {
					return 0
				}
				return logicalFromPixels(pixels, w.platform.wl.scale)
			}
			minWidth, minHeight = limit(w.minwidth), limit(w.minheight)
			maxWidth, maxHeight = limit(w.maxwidth), limit(w.maxheight)
		}
	}
	w.shellSetSizeLimits(minWidth, minHeight, maxWidth, maxHeight)
}

// updateFocus tells the shared core when the input focus of the window has
// changed. The focus follows the keyboard. A seat without a keyboard never
// sends a keyboard enter event, so the focus then follows the activated
// state of the window.
func (w *Window) updateFocus() {
	wl := &_glfw.platformWindow.wl
	focused := wl.keyboardFocus == w
	if wl.keyboard == 0 {
		focused = w.platform.wl.activated && w.platform.wl.visible.Load()
	}
	if focused == w.platform.wl.focused {
		return
	}
	w.platform.wl.focused = focused
	w.inputWindowFocus(focused)
}

// inputPointerPos reports a pointer position that arrived in logical
// surface coordinates as wl_fixed_t values.
func (w *Window) inputPointerPos(sx, sy int32) {
	x := wlFixedToFloat(sx)
	y := wlFixedToFloat(sy)
	if w.platform.wl.width > 0 && w.platform.wl.height > 0 {
		x *= float64(w.platform.wl.fbWidth) / float64(w.platform.wl.width)
		y *= float64(w.platform.wl.fbHeight) / float64(w.platform.wl.height)
	}
	w.platform.wl.cursorPosX = x
	w.platform.wl.cursorPosY = y
	w.inputCursorPos(x, y)
}

// wlConfigure is a configuration of a window from the compositor, which
// comes from the xdg-shell objects or from libdecor.
type wlConfigure struct {
	// The size in logical coordinates, or zero when the compositor leaves
	// the size to the client. From the xdg-shell objects it includes the
	// plain decorations. From libdecor it is the size of the content.
	width, height int

	activated  bool
	maximized  bool
	fullscreen bool
	suspended  bool

	// mandatory reports whether the compositor requires the size, which is
	// true while the window is maximized, fullscreen or tiled.
	mandatory bool
	// followSuggestion reports whether the window takes a size that is not
	// mandatory.
	followSuggestion bool
}

// applyConfigure gives the window the state and the size of a
// configuration.
func (w *Window) applyConfigure(c wlConfigure) {
	wasMandatory := w.platform.wl.sizeMandatory
	w.platform.wl.sizeMandatory = c.mandatory
	w.platform.wl.fullscreen = c.fullscreen
	w.platform.wl.activated = c.activated

	// Wayland does not say whether a window is minimized. A window that the
	// program has minimized is no longer minimized when it becomes active,
	// or when the compositor says that it can be seen again.
	if c.activated || (w.platform.wl.suspended && !c.suspended) {
		w.platform.wl.iconified = false
	}
	w.platform.wl.suspended = c.suspended

	// The plain decorations come and go with the fullscreen state, and the
	// size of the content follows from the decorations that the window has
	// in its new state.
	w.updateDecorations()
	left, top, right, bottom := w.decorationInsets()
	width := c.width - left - right
	height := c.height - top - bottom
	hasSize := c.width > 0 && c.height > 0 && width > 0 && height > 0

	switch {
	case wasMandatory && !c.mandatory && w.platform.wl.restoreWidth > 0 && w.platform.wl.restoreHeight > 0:
		// The window is free again, so it returns to the size that it had
		// before.
		w.resizeLogical(w.platform.wl.restoreWidth, w.platform.wl.restoreHeight)
	case hasSize && c.mandatory:
		w.resizeLogical(width, height)
	case hasSize && c.followSuggestion && (width != w.platform.wl.width || height != w.platform.wl.height):
		// A suggestion that repeats the size of the window changes nothing.
		// Without this check the buffer could change by a pixel, because
		// the program chose its size in pixels and the suggestion is in
		// logical coordinates.
		w.resizeLogical(width, height)
	}

	if c.maximized != w.platform.wl.maximized {
		w.platform.wl.maximized = c.maximized
		w.inputWindowMaximize(c.maximized)
	}
}

var xdgSurfaceListener = newWLListener(xdgSurfaceHandleConfigure)

func xdgSurfaceHandleConfigure(data, xdgSurface uintptr, serial uint32) {
	var w *Window
	for _, window := range _glfw.windows {
		if window.platform.wl.xdgSurface == xdgSurface {
			w = window
			break
		}
	}
	if w == nil {
		return
	}

	// Without a mandatory state the size in the event is only a suggestion,
	// and the application decides the size of its window. The window
	// follows the suggestion while the user resizes it, and that size is
	// then the size of the window like one that the application chose.
	p := w.platform.wl.pending
	w.applyConfigure(wlConfigure{
		width:      p.width,
		height:     p.height,
		activated:  p.activated,
		maximized:  p.maximized,
		fullscreen: p.fullscreen,
		suspended:  p.suspended,
		mandatory:  p.mandatory,

		followSuggestion: p.resizing,
	})

	wlRequest(xdgSurface, xdgSurfaceAckConfigure, wlUint(serial))
	w.platform.wl.configured = true

	w.updateFocus()
}

var xdgToplevelListener = newWLListener(
	xdgToplevelHandleConfigure,
	xdgToplevelHandleClose,
	xdgToplevelHandleConfigureBounds,
	xdgToplevelHandleWmCapabilities,
)

func windowFromToplevel(xdgToplevel uintptr) *Window {
	for _, window := range _glfw.windows {
		if window.platform.wl.xdgToplevel == xdgToplevel {
			return window
		}
	}
	return nil
}

func xdgToplevelHandleConfigure(data, xdgToplevel uintptr, width, height int32, states uintptr) {
	w := windowFromToplevel(xdgToplevel)
	if w == nil {
		return
	}

	// The state takes effect when the xdg_surface configure event arrives.
	p := &w.platform.wl.pending
	p.width = int(width)
	p.height = int(height)
	p.activated = false
	p.maximized = false
	p.fullscreen = false
	p.suspended = false
	p.mandatory = false
	p.resizing = false
	for _, state := range wlUint32Array(states) {
		switch state {
		case xdgToplevelStateMaximized:
			p.maximized = true
			p.mandatory = true
		case xdgToplevelStateFullscreen:
			p.fullscreen = true
			p.mandatory = true
		case xdgToplevelStateTiledLeft, xdgToplevelStateTiledRight,
			xdgToplevelStateTiledTop, xdgToplevelStateTiledBottom:
			p.mandatory = true
		case xdgToplevelStateResizing:
			p.resizing = true
		case xdgToplevelStateActivated:
			p.activated = true
		case xdgToplevelStateSuspended:
			p.suspended = true
		}
	}
}

func xdgToplevelHandleClose(data, xdgToplevel uintptr) {
	if w := windowFromToplevel(xdgToplevel); w != nil {
		w.inputWindowCloseRequest()
	}
}

func xdgToplevelHandleConfigureBounds(data, xdgToplevel uintptr, width, height int32) {
}

func xdgToplevelHandleWmCapabilities(data, xdgToplevel uintptr, capabilities uintptr) {
	const (
		capabilityMaximize = 2
		capabilityMinimize = 4
	)
	for _, window := range _glfw.windows {
		if window.platform.wl.xdgToplevel != xdgToplevel {
			continue
		}
		caps := wlUint32Array(capabilities)
		window.platform.wl.wmCapabilitiesKnown = true
		window.platform.wl.canMaximize = slices.Contains(caps, capabilityMaximize)
		window.platform.wl.canMinimize = slices.Contains(caps, capabilityMinimize)
		return
	}
}

var fractionalScaleListener = newWLListener(fractionalScaleHandlePreferredScale)

func fractionalScaleHandlePreferredScale(data, fractionalScale uintptr, scale uint32) {
	for _, window := range _glfw.windows {
		if window.platform.wl.fractionalScale == fractionalScale {
			window.setScale(scale)
			return
		}
	}
}

// createShellObjects gives the surface the role of a toplevel window, which
// is what shows the window, and waits for the compositor to configure it.
// The xdg-shell objects belong to libdecor when it decorates the window, and
// to the platform otherwise.
func (w *Window) createShellObjects() error {
	if w.hasShell() {
		return nil
	}
	// Objects that were made before a failure would make the next attempt
	// a protocol error.
	if err := w.createShellObjectsImpl(); err != nil {
		w.destroyShellObjects()
		return err
	}
	return nil
}

func (w *Window) createShellObjectsImpl() error {
	wl := &_glfw.platformWindow.wl

	if !useLibdecor() || !w.createLibdecorFrame() {
		if err := w.createXdgShellObjects(); err != nil {
			return err
		}
	}

	if w.monitor != nil {
		w.shellSetFullscreen(w.monitor)
	} else if w.platform.wl.wantMaximized {
		w.shellSetMaximized()
	}
	w.platform.wl.wantMaximized = false
	w.updateSizeLimits()

	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		if !w.decorated {
			wl.libdecor.frameSetVisibility(frame, false)
		}
		// This commits the surface for the first time.
		wl.libdecor.frameMap(frame)
	} else {
		// The first commit has no buffer. The compositor answers it with
		// the first configure event, and only then may a buffer be
		// attached.
		wlRequest(w.platform.wl.surface, wlSurfaceCommit)
	}
	for i := 0; !w.platform.wl.configured; i++ {
		if wlDisplayRoundtrip(wl.display) < 0 || i == 100 {
			return fmt.Errorf("%w: wayland: the compositor did not configure the window", ErrPlatform)
		}
		if wl.libdecor.context != 0 {
			wl.libdecor.dispatch(wl.libdecor.context, 0)
		}
	}

	w.platform.wl.visible.Store(true)
	w.updateFocus()
	return nil
}

// createXdgShellObjects creates the xdg_surface and the xdg_toplevel of the
// window, and chooses who draws its decorations.
func (w *Window) createXdgShellObjects() error {
	wl := &_glfw.platformWindow.wl

	w.platform.wl.xdgSurface = wlConstructor(wl.wmBase, xdgWmBaseGetXdgSurface,
		xdgSurfaceInterface.addr(), wlNewID, wlObject(w.platform.wl.surface))
	if w.platform.wl.xdgSurface == 0 {
		return fmt.Errorf("%w: wayland: failed to create the xdg_surface", ErrPlatform)
	}
	wlAddListener(w.platform.wl.xdgSurface, xdgSurfaceListener)

	w.platform.wl.xdgToplevel = wlConstructor(w.platform.wl.xdgSurface, xdgSurfaceGetToplevel,
		xdgToplevelInterface.addr(), wlNewID)
	if w.platform.wl.xdgToplevel == 0 {
		return fmt.Errorf("%w: wayland: failed to create the xdg_toplevel", ErrPlatform)
	}
	wlAddListener(w.platform.wl.xdgToplevel, xdgToplevelListener)

	if w.platform.wl.appID != "" {
		w.sendString(xdgToplevelSetAppID, w.platform.wl.appID)
	}
	w.sendString(xdgToplevelSetTitle, w.platform.wl.title)

	// The compositor draws the decorations when it can. Otherwise the
	// platform draws the plain ones, unless the user asked for none.
	request := wl.decorationRequest
	switch {
	case wl.decorationManager != 0 && (request == "" || request == "server"):
		w.createXdgDecoration()
	case request == "" || request == "fallback" || request == "libdecor":
		w.platform.wl.decoration.clientSide = true
	}
	w.updateDecorations()
	return nil
}

// destroyShellObjects takes the toplevel role from the surface, which hides
// the window.
func (w *Window) destroyShellObjects() {
	wl := &_glfw.platformWindow.wl
	d := &w.platform.wl.decoration

	w.platform.wl.visible.Store(false)
	w.platform.wl.configured = false
	w.platform.wl.activated = false
	w.platform.wl.sizeMandatory = false
	w.platform.wl.fullscreen = false
	w.platform.wl.suspended = false

	w.destroyPlainDecorations()
	d.clientSide = false
	if d.xdgDecoration != 0 {
		wlDestroyRequest(d.xdgDecoration, zxdgToplevelDecorationDestroy)
		d.xdgDecoration = 0
	}
	if d.libdecorFrame != 0 {
		// The library destroys the xdg-shell objects of its frame.
		if wl.libdecor.context != 0 {
			wl.libdecor.frameUnref(d.libdecorFrame)
		}
		d.libdecorFrame = 0
	}

	if w.platform.wl.xdgToplevel != 0 {
		wlDestroyRequest(w.platform.wl.xdgToplevel, xdgToplevelDestroy)
		w.platform.wl.xdgToplevel = 0
	}
	if w.platform.wl.xdgSurface != 0 {
		wlDestroyRequest(w.platform.wl.xdgSurface, xdgSurfaceDestroy)
		w.platform.wl.xdgSurface = 0
	}
}

// hasShell reports whether the window has its shell objects, which means
// that it is shown.
func (w *Window) hasShell() bool {
	return w.platform.wl.xdgToplevel != 0 || w.platform.wl.decoration.libdecorFrame != 0
}

// The shell methods below send a request for the toplevel window through
// libdecor when it owns the window, and to the xdg_toplevel otherwise. The
// caller checks hasShell first.

func (w *Window) shellSetTitle(title string) {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		_glfw.platformWindow.wl.libdecor.frameSetTitle(frame, title)
		return
	}
	w.sendString(xdgToplevelSetTitle, title)
}

// shellSetSizeLimits sets the smallest and the largest size of the content
// in logical coordinates. Zero means that there is no limit.
func (w *Window) shellSetSizeLimits(minWidth, minHeight, maxWidth, maxHeight int) {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		ld := &_glfw.platformWindow.wl.libdecor
		if w.resizable {
			ld.frameSetCapabilities(frame, libdecorActionResize)
		} else {
			ld.frameUnsetCapabilities(frame, libdecorActionResize)
		}
		ld.frameSetMinContentSize(frame, int32(minWidth), int32(minHeight))
		ld.frameSetMaxContentSize(frame, int32(maxWidth), int32(maxHeight))
		// libdecor sends the limits with the next commit of the frame.
		if w.platform.wl.configured {
			w.libdecorCommitSize()
		}
		return
	}

	// The limits of an xdg_toplevel include the decorations.
	left, top, right, bottom := w.decorationInsets()
	grow := func(size, extra int) int32 {
		if size == 0 {
			return 0
		}
		return int32(size + extra)
	}
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelSetMinSize,
		wlInt(grow(minWidth, left+right)), wlInt(grow(minHeight, top+bottom)))
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelSetMaxSize,
		wlInt(grow(maxWidth, left+right)), wlInt(grow(maxHeight, top+bottom)))
}

func (w *Window) shellSetFullscreen(monitor *Monitor) {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		_glfw.platformWindow.wl.libdecor.frameSetFullscreen(frame, monitor.platform.wl.output)
		return
	}
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelSetFullscreen, wlObject(monitor.platform.wl.output))
}

func (w *Window) shellUnsetFullscreen() {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		_glfw.platformWindow.wl.libdecor.frameUnsetFullscreen(frame)
		return
	}
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelUnsetFullscreen)
}

func (w *Window) shellSetMaximized() {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		_glfw.platformWindow.wl.libdecor.frameSetMaximized(frame)
		return
	}
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelSetMaximized)
}

func (w *Window) shellUnsetMaximized() {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		_glfw.platformWindow.wl.libdecor.frameUnsetMaximized(frame)
		return
	}
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelUnsetMaximized)
}

func (w *Window) shellSetMinimized() {
	if frame := w.platform.wl.decoration.libdecorFrame; frame != 0 {
		_glfw.platformWindow.wl.libdecor.frameSetMinimized(frame)
		return
	}
	wlRequest(w.platform.wl.xdgToplevel, xdgToplevelSetMinimized)
}

// sendString sends an xdg_toplevel request that has one string argument.
func (w *Window) sendString(opcode uint32, s string) {
	c := newWLCString(s)
	defer c.free()
	wlRequest(w.platform.wl.xdgToplevel, opcode, c.arg())
}

func (w *Window) platformCreateWindowWayland(wndconfig *wndconfig, ctxconfig *ctxconfig, fbconfig_ *fbconfig) error {
	wl := &_glfw.platformWindow.wl

	w.platform.wl.surface = wlConstructor(wl.compositor, wlCompositorCreateSurface, wlSurfaceInterface, wlNewID)
	if w.platform.wl.surface == 0 {
		return fmt.Errorf("%w: wayland: failed to create the surface", ErrPlatform)
	}
	wl.windowsBySurface[w.platform.wl.surface] = w
	wlAddListener(w.platform.wl.surface, surfaceListener)

	w.platform.wl.title = wndconfig.title
	w.platform.wl.appID = wndconfig.instanceName
	w.platform.wl.transparent = fbconfig_.transparent
	w.platform.wl.wantMaximized = wndconfig.maximized

	// The fractional scale of a window is only known once the window is on
	// an output. Until then the window has the scale of its monitor, or of
	// the first monitor.
	w.platform.wl.scale = wlScaleDenominator
	if w.monitor != nil {
		w.platform.wl.scale = w.monitor.scale120()
	} else if len(_glfw.monitors) > 0 {
		w.platform.wl.scale = _glfw.monitors[0].scale120()
	}

	if wl.viewporter != 0 {
		w.platform.wl.viewport = wlConstructor(wl.viewporter, wpViewporterGetViewport,
			wpViewportInterface.addr(), wlNewID, wlObject(w.platform.wl.surface))
	}
	if w.platform.wl.viewport != 0 && wl.fractionalScaleManager != 0 {
		w.platform.wl.fractionalScale = wlConstructor(wl.fractionalScaleManager, wpFractionalScaleManagerGetFractionalScale,
			wpFractionalScaleInterface.addr(), wlNewID, wlObject(w.platform.wl.surface))
		wlAddListener(w.platform.wl.fractionalScale, fractionalScaleListener)
	}
	if w.platform.wl.viewport == 0 {
		w.platform.wl.scale = (w.platform.wl.scale + wlScaleDenominator - 1) / wlScaleDenominator * wlScaleDenominator
		setBufferScale(w.platform.wl.surface, int(w.platform.wl.scale/wlScaleDenominator))
	}

	if !fbconfig_.transparent {
		// An opaque region lets the compositor skip what is behind the
		// window. The compositor clips the region to the surface, so one
		// large rectangle covers every size that the window will have.
		region := wlConstructor(wl.compositor, wlCompositorCreateRegion, wlRegionInterface, wlNewID)
		wlRequest(region, wlRegionAdd, wlInt(0), wlInt(0), wlInt(math.MaxInt32), wlInt(math.MaxInt32))
		wlRequest(w.platform.wl.surface, wlSurfaceSetOpaqueRegion, wlObject(region))
		wlDestroyRequest(region, wlRegionDestroy)
	}

	// The shared core gives the size in buffer pixels.
	w.platform.wl.fbWidth = wndconfig.width
	w.platform.wl.fbHeight = wndconfig.height
	w.platform.wl.width = logicalFromPixels(wndconfig.width, w.platform.wl.scale)
	w.platform.wl.height = logicalFromPixels(wndconfig.height, w.platform.wl.scale)
	if w.platform.wl.viewport == 0 {
		s := int(w.platform.wl.scale / wlScaleDenominator)
		w.platform.wl.fbWidth = w.platform.wl.width * s
		w.platform.wl.fbHeight = w.platform.wl.height * s
	}
	w.platform.wl.restoreWidth = w.platform.wl.width
	w.platform.wl.restoreHeight = w.platform.wl.height
	if w.platform.wl.viewport != 0 {
		wlRequest(w.platform.wl.viewport, wpViewportSetDestination, wlInt(int32(w.platform.wl.width)), wlInt(int32(w.platform.wl.height)))
	}

	if ctxconfig.client != NoAPI {
		// EGL is the only way to create a context on Wayland, so it is also
		// what the native context API means here.
		if ctxconfig.source == OSMesaContextAPI {
			return fmt.Errorf("%w: wayland: OSMesa is not supported", ErrAPIUnavailable)
		}
		if err := initEGL(); err != nil {
			return err
		}

		w.platform.wl.eglWindow = wlEGLWindowCreate(w.platform.wl.surface, int32(w.platform.wl.fbWidth), int32(w.platform.wl.fbHeight))
		if w.platform.wl.eglWindow == 0 {
			return fmt.Errorf("%w: wayland: failed to create the EGL window", ErrPlatform)
		}

		if err := createContextEGL(w, ctxconfig, fbconfig_); err != nil {
			return err
		}

		// A buffer swap attaches a buffer to the surface. That is a protocol
		// error before the compositor has configured the surface, and it
		// would show a window that is meant to be hidden.
		swapBuffers := w.context.swapBuffers
		w.context.swapBuffers = func(window *Window) error {
			wl := &window.platform.wl
			if wl.visible.Load() {
				// The swap never waits inside the EGL library, which would
				// wait without an end while the window is hidden. See
				// wl_frame_linbsd.go. The wait is outside the lock, so that
				// the main thread is never held up by it.
				wl.frame.beforeSwap(window)
			}

			wl.swapMutex.Lock()
			defer wl.swapMutex.Unlock()
			defer window.applyBufferChange()
			if !wl.visible.Load() {
				// The window was hidden. A callback that a commit before
				// that asked for never arrives.
				wl.frame.dropCallback()
				return nil
			}
			return swapBuffers(window)
		}
		w.context.swapInterval = func(window *Window, interval int) error {
			window.platform.wl.frame.interval.Store(int32(interval))
			return nil
		}
		w.platform.wl.frame.init(w)

		if err := w.refreshContextAttribs(ctxconfig); err != nil {
			return err
		}
	}

	if w.monitor != nil {
		w.monitor.inputMonitorWindow(w)
		w.setFullscreenMode(w.monitor, wndconfig.width, wndconfig.height)
	}
	if w.monitor != nil || wndconfig.visible {
		if err := w.createShellObjects(); err != nil {
			return err
		}
	}

	return flushDisplay()
}

func (w *Window) platformDestroyWindowWayland() error {
	wl := &_glfw.platformWindow.wl

	if wl.pointerFocus == w {
		wl.pointerFocus = nil
	}
	if wl.keyboardFocus == w {
		wl.keyboardFocus = nil
		wl.repeat.stop()
	}
	if wl.lockedWindow == w {
		unlockPointer()
	}
	if wl.touchWindow == w {
		wl.touchWindow = nil
		wl.touchPointer = touchPointer{}
	}
	if wl.decorationFocus == w {
		wl.decorationFocus = nil
		wl.decorationEdge = wlDecorationEdgeNone
	}
	if w.monitor != nil && w.monitor.window == w {
		w.monitor.inputMonitorWindow(nil)
	}

	var err error
	if w.context.destroy != nil {
		err = w.context.destroy(w)
	}

	// A swap that is still running finishes first.
	w.platform.wl.swapMutex.Lock()
	defer w.platform.wl.swapMutex.Unlock()

	if w.platform.wl.eglWindow != 0 {
		wlEGLWindowDestroy(w.platform.wl.eglWindow)
		w.platform.wl.eglWindow = 0
	}
	w.platform.wl.frame.destroy()

	w.destroyShellObjects()

	if w.platform.wl.fractionalScale != 0 {
		wlDestroyRequest(w.platform.wl.fractionalScale, wpFractionalScaleDestroy)
		w.platform.wl.fractionalScale = 0
	}
	if w.platform.wl.viewport != 0 {
		wlDestroyRequest(w.platform.wl.viewport, wpViewportDestroy)
		w.platform.wl.viewport = 0
	}
	if w.platform.wl.surface != 0 {
		delete(wl.windowsBySurface, w.platform.wl.surface)
		wlDestroyRequest(w.platform.wl.surface, wlSurfaceDestroy)
		w.platform.wl.surface = 0
	}

	if wl.display != 0 {
		_ = flushDisplay()
	}
	return err
}

func (w *Window) platformSetWindowTitleWayland(title string) error {
	w.platform.wl.title = title
	if w.hasShell() {
		w.shellSetTitle(title)
	}
	return nil
}

func (w *Window) platformSetWindowIconWayland(images []*Image) error {
	// A Wayland window takes its icon from the desktop entry that matches
	// its app ID.
	return nil
}

func (w *Window) platformGetWindowPosWayland() (xpos, ypos int, err error) {
	// A Wayland client cannot know where its window is. The position that
	// it gets is on the monitor that shows the window.
	return w.platform.wl.posX, w.platform.wl.posY, nil
}

func (w *Window) platformSetWindowPosWayland(xpos, ypos int) error {
	// A Wayland client cannot place its window. The position is kept, so
	// that a program that moves its window to a monitor and then makes it
	// fullscreen gets the fullscreen on that monitor.
	w.platform.wl.posX = xpos
	w.platform.wl.posY = ypos
	return nil
}

func (w *Window) platformGetWindowSizeWayland() (width, height int, err error) {
	if w.platform.wl.unfullscreenPending {
		// The window has left fullscreen for the program, which asks for
		// the size to return to later. The request to the compositor is
		// still held back, so the real size is the fullscreen size.
		return w.platform.wl.unfullscreenWidth, w.platform.wl.unfullscreenHeight, nil
	}
	return w.platform.wl.fbWidth, w.platform.wl.fbHeight, nil
}

func (w *Window) platformSetWindowSizeWayland(width, height int) error {
	logicalWidth := logicalFromPixels(width, w.platform.wl.scale)
	logicalHeight := logicalFromPixels(height, w.platform.wl.scale)

	if w.monitor != nil || w.platform.wl.sizeMandatory {
		// The compositor decides the size now. The window gets the
		// requested size when it is free again.
		w.platform.wl.restoreWidth = logicalWidth
		w.platform.wl.restoreHeight = logicalHeight
		return nil
	}

	// The buffer gets exactly the requested size, even when the logical
	// size had to be rounded.
	w.applySize(logicalWidth, logicalHeight, width, height)
	w.libdecorCommitSize()
	return nil
}

func (w *Window) platformSetWindowSizeLimitsWayland(minwidth, minheight, maxwidth, maxheight int) error {
	w.updateSizeLimits()
	return nil
}

func (w *Window) platformSetWindowAspectRatioWayland(numer, denom int) error {
	// The xdg-shell protocol has no aspect ratio. The platform would have
	// to apply the ratio itself to each size from the compositor.
	return nil
}

func (w *Window) platformGetFramebufferSizeWayland() (width, height int, err error) {
	return w.platform.wl.fbWidth, w.platform.wl.fbHeight, nil
}

func (w *Window) platformGetWindowFrameSizeWayland() (left, top, right, bottom int, err error) {
	// The sizes of the plain decorations are known. The compositor and
	// libdecor do not tell the sizes of theirs.
	l, t, r, b := w.decorationInsets()
	scale := w.platform.wl.scale
	px := func(logical int) int {
		if logical == 0 {
			return 0
		}
		return pixelsFromLogical(logical, scale)
	}
	return px(l), px(t), px(r), px(b), nil
}

func (w *Window) platformGetWindowContentScaleWayland() (xscale, yscale float32, err error) {
	scale := float32(w.platform.wl.scale) / wlScaleDenominator
	return scale, scale, nil
}

func (w *Window) platformIconifyWindowWayland() {
	if w.hasShell() {
		w.shellSetMinimized()
		w.platform.wl.iconified = true
	}
}

func (w *Window) platformRestoreWindowWayland() {
	if !w.hasShell() {
		return
	}
	// A Wayland client cannot restore a minimized window. Only the user
	// can do that.
	w.platform.wl.iconified = false
	if w.platform.wl.maximized {
		w.shellUnsetMaximized()
	}
}

func (w *Window) platformMaximizeWindowWayland() error {
	if !w.hasShell() {
		w.platform.wl.wantMaximized = true
		return nil
	}
	w.shellSetMaximized()
	return nil
}

func (w *Window) platformMaximizeSupportedWayland() bool {
	// A compositor that does not say what it supports supports everything.
	return !w.platform.wl.wmCapabilitiesKnown || w.platform.wl.canMaximize
}

func (w *Window) platformIconifySupportedWayland() bool {
	return !w.platform.wl.wmCapabilitiesKnown || w.platform.wl.canMinimize
}

func (w *Window) platformRestoreSupportedWayland() bool {
	return true
}

func (w *Window) platformShowWindowWayland() {
	if err := w.createShellObjects(); err != nil {
		_glfw.errors = append(_glfw.errors, err)
	}
}

func (w *Window) platformHideWindowWayland() {
	if !w.hasShell() {
		return
	}
	// No buffer may be attached between the end of the role and the
	// commit below, so the swap waits.
	w.platform.wl.swapMutex.Lock()
	defer w.platform.wl.swapMutex.Unlock()
	w.destroyShellObjects()
	// A commit without a buffer removes the content of the surface.
	wlRequest(w.platform.wl.surface, wlSurfaceAttach, wlObject(0), wlInt(0), wlInt(0))
	wlRequest(w.platform.wl.surface, wlSurfaceCommit)
	w.updateFocus()
}

func (w *Window) platformRequestWindowAttentionWayland() {
	// This needs the xdg-activation protocol.
}

func (w *Window) platformFocusWindowWayland() error {
	// A Wayland client cannot take the focus. Asking for it needs the
	// xdg-activation protocol.
	return nil
}

// setFullscreenMode remembers the buffer size that the application wants in
// fullscreen. The size only matters when it is not the size of the monitor
// mode, and the compositor can only scale a buffer when there is a viewport.
func (w *Window) setFullscreenMode(monitor *Monitor, width, height int) {
	w.platform.wl.modeWidth = 0
	w.platform.wl.modeHeight = 0
	if monitor == nil || w.platform.wl.viewport == 0 {
		return
	}
	mode := monitor.platform.wl.mode
	if width > 0 && height > 0 && (width != mode.Width || height != mode.Height) {
		w.platform.wl.modeWidth = width
		w.platform.wl.modeHeight = height
	}
}

func (w *Window) platformSetWindowMonitorWayland(monitor *Monitor, xpos, ypos, width, height, refreshRate int) error {
	if w.monitor != nil && w.monitor != monitor && w.monitor.window == w {
		w.monitor.inputMonitorWindow(nil)
	}
	w.inputWindowMonitor(monitor)

	if monitor != nil {
		monitor.inputMonitorWindow(w)
		w.placeOnMonitor(monitor)
		w.setFullscreenMode(monitor, width, height)
		// A request to leave fullscreen that has not been sent yet is no
		// longer wanted.
		w.platform.wl.unfullscreenPending = false
		if w.hasShell() {
			w.updateSizeLimits()
			w.shellSetFullscreen(monitor)
			if w.platform.wl.fullscreen {
				// The window is fullscreen already, so no configure event
				// will apply a new buffer size.
				w.resizeLogical(w.platform.wl.width, w.platform.wl.height)
			}
		}
		return nil
	}

	w.setFullscreenMode(nil, 0, 0)
	w.platform.wl.restoreWidth = logicalFromPixels(width, w.platform.wl.scale)
	w.platform.wl.restoreHeight = logicalFromPixels(height, w.platform.wl.scale)
	if w.hasShell() {
		// The request is sent when the events are handled next. A program
		// moves a fullscreen window to another monitor by leaving
		// fullscreen and entering it again at once. A compositor that gets
		// both requests may put the window back on the old monitor, as
		// GNOME does, so the first request is not sent when the second one
		// follows directly.
		w.platform.wl.unfullscreenPending = true
		w.platform.wl.unfullscreenWidth = width
		w.platform.wl.unfullscreenHeight = height
	}
	if !w.platform.wl.sizeMandatory {
		w.applySize(w.platform.wl.restoreWidth, w.platform.wl.restoreHeight, width, height)
		w.libdecorCommitSize()
	}
	return nil
}

func (w *Window) platformWindowFocusedWayland() bool {
	return w.platform.wl.focused
}

func (w *Window) platformWindowIconifiedWayland() bool {
	return w.platform.wl.iconified
}

func (w *Window) platformWindowVisibleWayland() bool {
	return w.platform.wl.visible.Load()
}

func (w *Window) platformWindowMaximizedWayland() bool {
	return w.platform.wl.maximized
}

func (w *Window) platformWindowHoveredWayland() (bool, error) {
	return w.platform.wl.hovered, nil
}

func (w *Window) platformFramebufferTransparentWayland() bool {
	return w.platform.wl.transparent
}

func (w *Window) platformSetWindowResizableWayland(enabled bool) error {
	w.updateSizeLimits()
	return nil
}

func (w *Window) platformSetWindowDecoratedWayland(enabled bool) error {
	if w.hasShell() {
		w.setDecorated(enabled)
	}
	return nil
}

func (w *Window) platformSetWindowFloatingWayland(enabled bool) error {
	// A Wayland client cannot keep its window above the others.
	return nil
}

func (w *Window) platformSetWindowMousePassthroughWayland(enabled bool) error {
	// This needs an empty input region on the surface.
	return nil
}

func (w *Window) platformGetWindowOpacityWayland() (float32, error) {
	return 1, nil
}

func (w *Window) platformSetWindowOpacityWayland(opacity float32) error {
	return nil
}

// sendPendingUnfullscreen sends the requests to leave fullscreen that
// platformSetWindowMonitorWayland has held back.
func sendPendingUnfullscreen() {
	for _, w := range _glfw.windows {
		if !w.platform.wl.unfullscreenPending {
			continue
		}
		w.platform.wl.unfullscreenPending = false
		if !w.hasShell() || w.monitor != nil {
			continue
		}
		// The configure event that answers this request gives the window
		// its restored size.
		w.shellUnsetFullscreen()
		w.updateSizeLimits()
		// The program may have switched the decorations while the window
		// was fullscreen, when the shared core does not tell the platform.
		w.setDecorated(w.decorated)
	}
}

func (w *Window) platformGetCursorPosWayland() (xpos, ypos float64, err error) {
	return w.platform.wl.cursorPosX, w.platform.wl.cursorPosY, nil
}

func (w *Window) platformSetCursorPosWayland(xpos, ypos float64) error {
	// A Wayland client cannot move the pointer.
	return nil
}

func platformGetScancodeNameWayland(scancode int) (string, error) {
	if scancode < 0 || scancode > 0xff {
		return "", fmt.Errorf("%w: wayland: invalid scancode %d", ErrInvalidValue, scancode)
	}
	if translateKeyWayland(scancode) == KeyUnknown {
		return "", nil
	}
	return scancodeName(scancode), nil
}

func platformGetKeyScancodeWayland(key Key) int {
	// A scancode on Wayland is a Linux key code, which names a physical
	// key. It is the same in every keymap, so the table is enough.
	return _glfw.platformWindow.wl.scancodes[key]
}

// The functions below follow the outputs that show a window.

// placeOnMonitor gives the window a position on the monitor, which is the
// position of a window in the middle of the monitor.
func (w *Window) placeOnMonitor(m *Monitor) {
	mx, my := m.pixelPos()
	mode := m.platform.wl.mode
	w.platform.wl.posX = mx + max(0, (mode.Width-w.platform.wl.fbWidth)/2)
	w.platform.wl.posY = my + max(0, (mode.Height-w.platform.wl.fbHeight)/2)
}

// updatePosition keeps the position of the window on a monitor that shows
// the window.
func (w *Window) updatePosition() {
	outputs := w.platform.wl.outputs
	if len(outputs) == 0 {
		return
	}
	for _, m := range outputs {
		if m.containsPixel(w.platform.wl.posX, w.platform.wl.posY) {
			return
		}
	}
	// The newest output is where the window went.
	w.placeOnMonitor(outputs[len(outputs)-1])
}

// enterOutput handles a window that an output starts to show.
func (w *Window) enterOutput(m *Monitor) {
	if !slices.Contains(w.platform.wl.outputs, m) {
		w.platform.wl.outputs = append(w.platform.wl.outputs, m)
	}
	w.platform.wl.frame.setRefreshRate(m.platform.wl.mode.RefreshRate)
	w.updatePosition()
	w.updateScaleFromOutputs()
}

// leaveOutput handles a window that an output no longer shows.
func (w *Window) leaveOutput(m *Monitor) {
	i := slices.Index(w.platform.wl.outputs, m)
	if i < 0 {
		return
	}
	w.platform.wl.outputs = slices.Delete(w.platform.wl.outputs, i, i+1)
	w.updatePosition()
	w.updateScaleFromOutputs()
}

// updateScaleFromOutputs gives the window the largest scale of the outputs
// that show it. This is only needed with a compositor that does not tell
// the scale of a surface in another way.
func (w *Window) updateScaleFromOutputs() {
	if w.platform.wl.fractionalScale != 0 || wlProxyGetVersion(w.platform.wl.surface) >= 6 {
		return
	}
	var scale int
	for _, m := range w.platform.wl.outputs {
		scale = max(scale, m.platform.wl.scale)
	}
	if scale > 0 {
		w.setScale(uint32(scale) * wlScaleDenominator)
	}
}

var surfaceListener = newWLListener(
	surfaceHandleEnter,
	surfaceHandleLeave,
	surfaceHandlePreferredBufferScale,
	surfaceHandlePreferredBufferTransform,
)

func surfaceHandleEnter(data, surface uintptr, output uintptr) {
	w := _glfw.platformWindow.wl.windowsBySurface[surface]
	m := monitorFromOutput(output)
	if w == nil || m == nil {
		return
	}
	w.enterOutput(m)
}

func surfaceHandleLeave(data, surface uintptr, output uintptr) {
	w := _glfw.platformWindow.wl.windowsBySurface[surface]
	m := monitorFromOutput(output)
	if w == nil || m == nil {
		return
	}
	w.leaveOutput(m)
}

func surfaceHandlePreferredBufferScale(data, surface uintptr, factor int32) {
	w := _glfw.platformWindow.wl.windowsBySurface[surface]
	// The fractional scale is more exact, and it arrives in an event of its
	// own.
	if w == nil || w.platform.wl.fractionalScale != 0 || factor <= 0 {
		return
	}
	w.setScale(uint32(factor) * wlScaleDenominator)
}

func surfaceHandlePreferredBufferTransform(data, surface uintptr, transform uint32) {
}

// The functions below are the parts of the EGL context code that depend on
// the window system.

// _EGL_PLATFORM_WAYLAND_KHR and _EGL_PRESENT_OPAQUE_EXT are from eglext.h.
const (
	_EGL_PLATFORM_WAYLAND_KHR = 0x31d8
	_EGL_PRESENT_OPAQUE_EXT   = 0x31df
)

// getEGLNativeDisplayWayland returns the EGLDisplay of the Wayland display.
func getEGLNativeDisplayWayland() uintptr {
	egl := &_glfw.platformContext.egl
	display := _glfw.platformWindow.wl.display

	// eglGetPlatformDisplay names the window system, while eglGetDisplay
	// has to guess it from the pointer.
	if sym, err := purego.Dlsym(egl.handle, "eglGetPlatformDisplay"); err == nil && sym != 0 {
		var getPlatformDisplay func(platform int32, nativeDisplay uintptr, attribList uintptr) uintptr
		purego.RegisterFunc(&getPlatformDisplay, sym)
		if d := getPlatformDisplay(_EGL_PLATFORM_WAYLAND_KHR, display, 0); d != _EGL_NO_DISPLAY {
			return d
		}
	}
	return egl.GetDisplay(display)
}

// getEGLNativeWindowWayland returns the wl_egl_window that the EGL surface
// is created on.
func getEGLNativeWindowWayland(w *Window) uintptr {
	return w.platform.wl.eglWindow
}

// isEGLConfigTransparentWayland reports whether the EGLConfig supports
// framebuffer transparency. On Wayland every buffer with an alpha channel is
// blended.
func isEGLConfigTransparentWayland(config uintptr, visualID int32) bool {
	return getEGLConfigAttrib(config, _EGL_ALPHA_SIZE) > 0
}

// appendEGLSurfaceAttribsWayland appends the window surface attributes that
// only this platform needs.
func appendEGLSurfaceAttribsWayland(attribs []int32, fbconfig *fbconfig) []int32 {
	// An EGLConfig with alpha bits gives buffers with an alpha channel. This
	// attribute tells the compositor to ignore the channel, so that it does
	// not blend an opaque window.
	if !fbconfig.transparent && _glfw.platformContext.egl.EXT_present_opaque {
		attribs = append(attribs, _EGL_PRESENT_OPAQUE_EXT, 1)
	}
	return attribs
}

// applyBufferChange gives the EGL window the buffer size and the surface the
// buffer scale that the main thread asked for. It runs on the render thread
// right after a swap, with swapMutex held, so that the next buffer is drawn
// at the new size and arrives with the new scale.
func (w *Window) applyBufferChange() {
	wl := &w.platform.wl
	if !wl.bufferChanged || wl.eglWindow == 0 {
		return
	}
	wl.bufferChanged = false
	if wl.bufferScale != 0 {
		setBufferScale(wl.surface, wl.bufferScale)
		wl.bufferScale = 0
	}
	wlEGLWindowResize(wl.eglWindow, int32(wl.bufferWidth), int32(wl.bufferHeight), 0, 0)
}

// setBufferScale sets the scale of the buffers of a surface. The request
// exists from version 3 of wl_surface.
func setBufferScale(surface uintptr, scale int) {
	if wlProxyGetVersion(surface) < 3 {
		return
	}
	wlRequest(surface, wlSurfaceSetBufferScale, wlInt(int32(scale)))
}

func platformSetClipboardStringWayland(str string) error {
	return fmt.Errorf("%w: wayland: the clipboard is not supported yet", ErrPlatform)
}

func platformGetClipboardStringWayland() (string, error) {
	return "", fmt.Errorf("%w: wayland: the clipboard is not supported yet", ErrPlatform)
}
