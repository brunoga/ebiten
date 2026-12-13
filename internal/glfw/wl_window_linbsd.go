// Copyright 2026 The Ebitengine Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build freebsd || linux || netbsd

package glfw

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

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
		wlEGLWindowResize(w.platform.wl.eglWindow, int32(fbWidth), int32(fbHeight), 0, 0)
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
		wlRequest(w.platform.wl.surface, wlSurfaceSetBufferScale, wlInt(int32(scale/wlScaleDenominator)))
	}
	w.resizeLogical(w.platform.wl.width, w.platform.wl.height)

	s := float32(scale) / wlScaleDenominator
	w.inputWindowContentScale(s, s)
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

// applyCursor sets the cursor that the compositor shows while the pointer is
// over the window.
func (w *Window) applyCursor() {
	wl := &_glfw.platformWindow.wl
	if wl.pointerFocus != w || wl.pointer == 0 {
		return
	}

	if w.cursorMode != CursorNormal {
		// A cursor without a surface is hidden.
		wlRequest(wl.pointer, wlPointerSetCursor, wlUint(wl.pointerEnterSerial), wlObject(0), wlInt(0), wlInt(0))
		return
	}

	if wl.cursorShapeDevice == 0 {
		// Without the cursor-shape protocol a cursor needs an image from a
		// cursor theme, which this platform does not load yet. The cursor
		// keeps the image that it had before it entered the window.
		return
	}
	shape := uint32(wlCursorShapeDefault)
	if w.cursor != nil && w.cursor.platform.wl.shape != 0 {
		shape = w.cursor.platform.wl.shape
	}
	wlRequest(wl.cursorShapeDevice, wpCursorShapeDeviceSetShape, wlUint(wl.pointerEnterSerial), wlUint(shape))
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
	wl := &_glfw.platformWindow.wl

	if w.hasShell() {
		return nil
	}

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
			return fmt.Errorf("glfw: wayland: the compositor did not configure the window: %w", PlatformError)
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
		return fmt.Errorf("glfw: wayland: failed to create the xdg_surface: %w", PlatformError)
	}
	wlAddListener(w.platform.wl.xdgSurface, xdgSurfaceListener)

	w.platform.wl.xdgToplevel = wlConstructor(w.platform.wl.xdgSurface, xdgSurfaceGetToplevel,
		xdgToplevelInterface.addr(), wlNewID)
	if w.platform.wl.xdgToplevel == 0 {
		return fmt.Errorf("glfw: wayland: failed to create the xdg_toplevel: %w", PlatformError)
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
		return fmt.Errorf("glfw: wayland: failed to create the surface: %w", PlatformError)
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
		wlRequest(w.platform.wl.surface, wlSurfaceSetBufferScale, wlInt(int32(w.platform.wl.scale/wlScaleDenominator)))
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
	w.platform.wl.restoreWidth = w.platform.wl.width
	w.platform.wl.restoreHeight = w.platform.wl.height
	if w.platform.wl.viewport != 0 {
		wlRequest(w.platform.wl.viewport, wpViewportSetDestination, wlInt(int32(w.platform.wl.width)), wlInt(int32(w.platform.wl.height)))
	}

	if ctxconfig.client != NoAPI {
		// EGL is the only way to create a context on Wayland, so it is also
		// what the native context API means here.
		if ctxconfig.source == OSMesaContextAPI {
			return fmt.Errorf("glfw: wayland: OSMesa is not supported: %w", APIUnavailable)
		}
		if err := initEGL(); err != nil {
			return err
		}

		w.platform.wl.eglWindow = wlEGLWindowCreate(w.platform.wl.surface, int32(w.platform.wl.fbWidth), int32(w.platform.wl.fbHeight))
		if w.platform.wl.eglWindow == 0 {
			return fmt.Errorf("glfw: wayland: failed to create the EGL window: %w", PlatformError)
		}

		if err := createContextEGL(w, ctxconfig, fbconfig_); err != nil {
			return err
		}

		// A buffer swap attaches a buffer to the surface. That is a protocol
		// error before the compositor has configured the surface, and it
		// would show a window that is meant to be hidden.
		swapBuffers := w.context.swapBuffers
		w.context.swapBuffers = func(window *Window) error {
			if !window.platform.wl.visible.Load() {
				return nil
			}
			// The swap never waits inside the EGL library, which would
			// wait without an end while the window is hidden. See
			// wl_frame_linbsd.go.
			window.platform.wl.frame.beforeSwap(window)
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

	wlDisplayFlush(wl.display)
	return nil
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
	if w.monitor != nil && w.monitor.window == w {
		w.monitor.inputMonitorWindow(nil)
	}

	var err error
	if w.context.destroy != nil {
		err = w.context.destroy(w)
	}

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
		wlDisplayFlush(wl.display)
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

func (w *Window) platformShowWindowWayland() {
	if err := w.createShellObjects(); err != nil {
		_glfw.errors = append(_glfw.errors, err)
	}
}

func (w *Window) platformHideWindowWayland() {
	if !w.hasShell() {
		return
	}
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

func (w *Window) platformSetRawMouseMotionWayland(enabled bool) error {
	return nil
}

func platformRawMouseMotionSupportedWayland() bool {
	// Raw motion needs the relative-pointer protocol.
	return false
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

// handleEvents reads and dispatches the events of the display. It waits for
// events for at most the given number of milliseconds, or without a limit
// when the timeout is negative.
func handleEvents(timeout int) error {
	wl := &_glfw.platformWindow.wl

	// The other threads of the process may read the display too, as the
	// EGL library does when it swaps buffers. wl_display_prepare_read
	// announces the intention to read, and fails while the queue of this
	// thread still has events.
	for wlDisplayPrepareRead(wl.display) != 0 {
		if wlDisplayDispatchPending(wl.display) < 0 {
			return connectionLost()
		}
	}

	sendPendingUnfullscreen()

	// The compositor only answers requests that it has received.
	wlDisplayFlush(wl.display)

	// A held key repeats on time even when no event arrives, so the wait
	// ends when the next repeat is due.
	if d, ok := wl.repeat.wait(time.Now()); ok {
		ms := int((d + time.Millisecond - 1) / time.Millisecond)
		if timeout < 0 || ms < timeout {
			timeout = ms
		}
	}

	fds := []unix.PollFd{
		{Fd: wlDisplayGetFd(wl.display), Events: unix.POLLIN},
		{Fd: int32(wl.emptyEventPipe[0]), Events: unix.POLLIN},
	}
	for {
		_, err := unix.Poll(fds, timeout)
		if errors.Is(err, unix.EINTR) {
			// The Go runtime interrupts system calls with signals. A wait
			// starts again, and a poll without a timeout has its answer.
			if timeout != 0 {
				continue
			}
		}
		break
	}

	if fds[0].Revents&unix.POLLIN != 0 {
		if wlDisplayReadEvents(wl.display) < 0 {
			return connectionLost()
		}
	} else {
		wlDisplayCancelRead(wl.display)
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
			return connectionLost()
		}
	}

	if fds[1].Revents&unix.POLLIN != 0 {
		var buf [64]byte
		for {
			n, err := unix.Read(wl.emptyEventPipe[0], buf[:])
			if n <= 0 || err != nil {
				break
			}
		}
	}

	if wlDisplayDispatchPending(wl.display) < 0 {
		return connectionLost()
	}
	if wl.libdecor.context != 0 {
		// This also runs the main loop of the plugin that draws the
		// decorations.
		wl.libdecor.dispatch(wl.libdecor.context, 0)
	}
	fireKeyRepeats()
	wlDisplayFlush(wl.display)
	return nil
}

// connectionLost handles a fatal error of the display connection. The
// connection cannot be used again, so every window is asked to close.
func connectionLost() error {
	for _, window := range _glfw.windows {
		window.inputWindowCloseRequest()
	}
	return nil
}

func platformPollEventsWayland() error {
	return handleEvents(0)
}

func platformWaitEventsWayland() error {
	return handleEvents(-1)
}

func platformWaitEventsTimeoutWayland(timeout float64) error {
	return handleEvents(int(math.Ceil(timeout * 1000)))
}

func platformPostEmptyEventWayland() error {
	for {
		_, err := unix.Write(_glfw.platformWindow.wl.emptyEventPipe[1], []byte{0})
		if errors.Is(err, unix.EINTR) {
			continue
		}
		// A full pipe already wakes the waiting thread.
		return nil
	}
}

func (w *Window) platformGetCursorPosWayland() (xpos, ypos float64, err error) {
	return w.platform.wl.cursorPosX, w.platform.wl.cursorPosY, nil
}

func (w *Window) platformSetCursorPosWayland(xpos, ypos float64) error {
	// A Wayland client cannot move the pointer.
	return nil
}

func (w *Window) platformSetCursorModeWayland(mode int) error {
	// The hidden mode works. The disabled mode also hides the cursor, but
	// it does not lock the pointer, which needs the pointer-constraints and
	// relative-pointer protocols.
	w.applyCursor()
	return nil
}

func platformGetScancodeNameWayland(scancode int) (string, error) {
	if scancode < 0 || scancode > 0xff {
		return "", fmt.Errorf("glfw: wayland: invalid scancode %d: %w", scancode, InvalidValue)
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

// Shapes of the cursor-shape protocol.
const (
	wlCursorShapeDefault    = 1
	wlCursorShapePointer    = 4
	wlCursorShapeCrosshair  = 8
	wlCursorShapeText       = 9
	wlCursorShapeNotAllowed = 15
	wlCursorShapeEWResize   = 26
	wlCursorShapeNSResize   = 27
	wlCursorShapeNESWResize = 28
	wlCursorShapeNWSEResize = 29
	wlCursorShapeAllScroll  = 32
)

func (c *Cursor) platformCreateCursorWayland(img *image.NRGBA, xhot, yhot int) error {
	// A cursor from an image needs a wl_shm buffer. Such a cursor shows the
	// default shape for now.
	c.platform.wl.shape = wlCursorShapeDefault
	return nil
}

func (c *Cursor) platformCreateStandardCursorWayland(shape StandardCursor) error {
	switch shape {
	case ArrowCursor:
		c.platform.wl.shape = wlCursorShapeDefault
	case IBeamCursor:
		c.platform.wl.shape = wlCursorShapeText
	case CrosshairCursor:
		c.platform.wl.shape = wlCursorShapeCrosshair
	case HandCursor:
		c.platform.wl.shape = wlCursorShapePointer
	case HResizeCursor:
		c.platform.wl.shape = wlCursorShapeEWResize
	case VResizeCursor:
		c.platform.wl.shape = wlCursorShapeNSResize
	case ResizeNWSECursor:
		c.platform.wl.shape = wlCursorShapeNWSEResize
	case ResizeNESWCursor:
		c.platform.wl.shape = wlCursorShapeNESWResize
	case ResizeAllCursor:
		c.platform.wl.shape = wlCursorShapeAllScroll
	case NotAllowedCursor:
		c.platform.wl.shape = wlCursorShapeNotAllowed
	default:
		return fmt.Errorf("glfw: wayland: invalid standard cursor 0x%08X: %w", shape, InvalidEnum)
	}
	return nil
}

func (c *Cursor) platformDestroyCursorWayland() error {
	return nil
}

func (w *Window) platformSetCursorWayland(cursor *Cursor) error {
	w.applyCursor()
	return nil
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
