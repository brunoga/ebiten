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
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// This file gives a window on Wayland its decorations: the title bar and the
// borders. A compositor may draw them, but it does not have to, and GNOME
// does not. The platform follows GLFW 3.4 and has three ways to get
// decorations:
//
//  1. The compositor draws them, when it has the xdg-decoration protocol.
//  2. libdecor draws them. See wl_libdecor_linbsd.go.
//  3. The platform draws four plain rectangles around the window: a title
//     area that moves the window, and borders that resize it. They have no
//     title text and no buttons.
//
// In every case the size of a window is the size of its content, without
// the decorations, as on X11.

// wlDecorationEnvironmentVariable names the environment variable that
// chooses the decorations. Its value is server, libdecor, fallback or none.
// It exists to test each way, and to avoid one that misbehaves.
const wlDecorationEnvironmentVariable = "EBITENGINE_GLFW_WAYLAND_DECORATION"

// The sizes of the plain decorations in logical coordinates, as in GLFW.
const (
	wlDecorationBorder  = 4
	wlDecorationCaption = 24
)

// wlDecorationEdge names one of the four surfaces of the plain decorations.
type wlDecorationEdge int

const (
	wlDecorationEdgeNone wlDecorationEdge = iota
	wlDecorationEdgeTop
	wlDecorationEdgeLeft
	wlDecorationEdgeRight
	wlDecorationEdgeBottom
)

// wlDecorationSurface is one rectangle of the plain decorations.
type wlDecorationSurface struct {
	surface    uintptr // wl_surface
	subsurface uintptr // wl_subsurface
	viewport   uintptr // wp_viewport
}

// wlWindowDecoration is the state of the decorations of one window.
type wlWindowDecoration struct {
	// The object that asks the compositor to draw the decorations.
	xdgDecoration uintptr // zxdg_toplevel_decoration_v1
	// The frame of libdecor, which owns the xdg-shell objects of the window.
	libdecorFrame uintptr // struct libdecor_frame*

	// clientSide reports whether the platform has to draw the decorations
	// by itself.
	clientSide bool
	// The plain decorations. active reports whether they exist.
	active bool
	buffer uintptr // wl_buffer
	edges  [4]wlDecorationSurface
}

// decorationRequestFromEnvironment returns the value of the environment
// variable when it is valid, and an empty string otherwise.
func decorationRequestFromEnvironment() string {
	switch value := os.Getenv(wlDecorationEnvironmentVariable); value {
	case "server", "libdecor", "fallback", "none":
		return value
	}
	return ""
}

// initDecorations prepares the way that windows get their decorations.
// libdecor is only loaded when it will be used, because it brings GTK into
// the process.
func initDecorations() {
	wl := &_glfw.platformWindow.wl
	wl.decorationRequest = decorationRequestFromEnvironment()
	switch wl.decorationRequest {
	case "libdecor":
		initLibdecor()
	case "":
		if wl.decorationManager == 0 {
			initLibdecor()
		}
	}
}

// plainDecorationsPossible reports whether the compositor has what the
// plain decorations need.
func plainDecorationsPossible() bool {
	wl := &_glfw.platformWindow.wl
	return wl.subcompositor != 0 && wl.viewporter != 0 && (wl.singlePixelManager != 0 || wl.shm != 0)
}

// useLibdecor reports whether new windows get a frame of libdecor.
func useLibdecor() bool {
	wl := &_glfw.platformWindow.wl
	if wl.libdecor.context == 0 {
		return false
	}
	return wl.decorationRequest == "libdecor" || (wl.decorationRequest == "" && wl.decorationManager == 0)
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

// setDecorated shows or hides the decorations of a window that is shown.
func (w *Window) setDecorated(decorated bool) {
	d := &w.platform.wl.decoration
	switch {
	case d.libdecorFrame != 0:
		_glfw.platformWindow.wl.libdecor.frameSetVisibility(d.libdecorFrame, decorated)
	case d.xdgDecoration != 0:
		mode := uint32(zxdgToplevelDecorationModeClientSide)
		if decorated {
			mode = zxdgToplevelDecorationModeServerSide
		}
		wlRequest(d.xdgDecoration, zxdgToplevelDecorationSetMode, wlUint(mode))
	}
	w.updateDecorations()
}

// createXdgDecoration asks the compositor to draw the decorations of a
// window that has an xdg_toplevel.
func (w *Window) createXdgDecoration() {
	wl := &_glfw.platformWindow.wl
	d := &w.platform.wl.decoration

	d.xdgDecoration = wlConstructor(wl.decorationManager, zxdgDecorationManagerGetToplevelDecoration,
		zxdgToplevelDecorationInterface.addr(), wlNewID, wlObject(w.platform.wl.xdgToplevel))
	if d.xdgDecoration == 0 {
		return
	}
	wlAddListener(d.xdgDecoration, xdgDecorationListener)

	mode := uint32(zxdgToplevelDecorationModeClientSide)
	if w.decorated {
		mode = zxdgToplevelDecorationModeServerSide
	}
	wlRequest(d.xdgDecoration, zxdgToplevelDecorationSetMode, wlUint(mode))
}

var xdgDecorationListener = newWLListener(xdgDecorationHandleConfigure)

func xdgDecorationHandleConfigure(data, xdgDecoration uintptr, mode uint32) {
	for _, w := range _glfw.windows {
		if w.platform.wl.decoration.xdgDecoration != xdgDecoration {
			continue
		}
		// A compositor may refuse to draw the decorations. The platform
		// then draws the plain ones.
		w.platform.wl.decoration.clientSide = mode == zxdgToplevelDecorationModeClientSide
		w.updateDecorations()
		return
	}
}

// wantPlainDecorations reports whether the window should have the plain
// decorations now. A fullscreen window has none.
func (w *Window) wantPlainDecorations() bool {
	return w.platform.wl.decoration.clientSide && w.decorated &&
		w.monitor == nil && !w.platform.wl.fullscreen &&
		w.platform.wl.xdgToplevel != 0 && plainDecorationsPossible()
}

// decorationInsets returns the sizes of the plain decorations on each side
// of the content in logical coordinates. They are zero when the window has
// no plain decorations.
func (w *Window) decorationInsets() (left, top, right, bottom int) {
	if !w.platform.wl.decoration.active {
		return 0, 0, 0, 0
	}
	return wlDecorationBorder, wlDecorationCaption, wlDecorationBorder, wlDecorationBorder
}

// decorationRect returns the position of an edge relative to the content,
// and its size, in logical coordinates.
func (w *Window) decorationRect(edge wlDecorationEdge) (x, y, width, height int) {
	const (
		b = wlDecorationBorder
		c = wlDecorationCaption
	)
	cw, ch := w.platform.wl.width, w.platform.wl.height
	switch edge {
	case wlDecorationEdgeTop:
		return 0, -c, cw, c
	case wlDecorationEdgeLeft:
		return -b, -c, b, ch + c
	case wlDecorationEdgeRight:
		return cw, -c, b, ch + c
	default:
		return -b, ch, cw + 2*b, b
	}
}

// updateDecorations creates, resizes or destroys the plain decorations so
// that they match the state of the window, and tells the compositor which
// part of the window is the window without its shadow, which includes the
// decorations.
func (w *Window) updateDecorations() {
	d := &w.platform.wl.decoration

	want := w.wantPlainDecorations()
	if want && !d.active {
		w.createPlainDecorations()
	} else if !want && d.active {
		w.destroyPlainDecorations()
	}

	if d.active {
		for i := range d.edges {
			x, y, width, height := w.decorationRect(wlDecorationEdge(i + 1))
			e := &d.edges[i]
			wlRequest(e.subsurface, wlSubsurfaceSetPosition, wlInt(int32(x)), wlInt(int32(y)))
			wlRequest(e.viewport, wpViewportSetDestination, wlInt(int32(width)), wlInt(int32(height)))
			wlRequest(e.surface, wlSurfaceCommit)
		}
	}

	if d.clientSide && w.platform.wl.xdgSurface != 0 {
		left, top, right, bottom := w.decorationInsets()
		wlRequest(w.platform.wl.xdgSurface, xdgSurfaceSetWindowGeometry,
			wlInt(int32(-left)), wlInt(int32(-top)),
			wlInt(int32(w.platform.wl.width+left+right)), wlInt(int32(w.platform.wl.height+top+bottom)))
	}
}

// createDecorationBuffer returns a buffer of one grey pixel, which the
// viewport of each edge stretches to the size of the edge.
func createDecorationBuffer() uintptr {
	const grey = 224

	wl := &_glfw.platformWindow.wl

	if wl.singlePixelManager != 0 {
		// The protocol takes each channel as a 32-bit value.
		const v = grey * (0xffffffff / 255)
		return wlConstructor(wl.singlePixelManager, wpSinglePixelBufferManagerCreateU32RGBA,
			wlBufferInterface, wlNewID, wlUint(v), wlUint(v), wlUint(v), wlUint(0xffffffff))
	}

	const (
		formatXRGB8888 = 1
		size           = 4
	)
	fd, err := unix.MemfdCreate("ebitengine-decoration", unix.MFD_CLOEXEC)
	if err != nil {
		return 0
	}
	defer func() {
		_ = unix.Close(fd)
	}()
	if _, err := unix.Pwrite(fd, []byte{grey, grey, grey, 0xff}, 0); err != nil {
		return 0
	}
	pool := wlConstructor(wl.shm, wlShmCreatePool, wlShmPoolInterface, wlNewID, wlInt(int32(fd)), wlInt(size))
	if pool == 0 {
		return 0
	}
	buffer := wlConstructor(pool, wlShmPoolCreateBuffer, wlBufferInterface,
		wlNewID, wlInt(0), wlInt(1), wlInt(1), wlInt(size), wlUint(formatXRGB8888))
	wlDestroyRequest(pool, wlShmPoolDestroy)
	return buffer
}

// createPlainDecorations creates the four rectangles around the content.
func (w *Window) createPlainDecorations() {
	wl := &_glfw.platformWindow.wl
	d := &w.platform.wl.decoration

	d.buffer = createDecorationBuffer()
	if d.buffer == 0 {
		return
	}

	for i := range d.edges {
		e := &d.edges[i]
		e.surface = wlConstructor(wl.compositor, wlCompositorCreateSurface, wlSurfaceInterface, wlNewID)
		e.subsurface = wlConstructor(wl.subcompositor, wlSubcompositorGetSubsurface, wlSubsurfaceInterface,
			wlNewID, wlObject(e.surface), wlObject(w.platform.wl.surface))
		e.viewport = wlConstructor(wl.viewporter, wpViewporterGetViewport,
			wpViewportInterface.addr(), wlNewID, wlObject(e.surface))
		wlRequest(e.surface, wlSurfaceAttach, wlObject(d.buffer), wlInt(0), wlInt(0))

		region := wlConstructor(wl.compositor, wlCompositorCreateRegion, wlRegionInterface, wlNewID)
		wlRequest(region, wlRegionAdd, wlInt(0), wlInt(0), wlInt(1<<30), wlInt(1<<30))
		wlRequest(e.surface, wlSurfaceSetOpaqueRegion, wlObject(region))
		wlDestroyRequest(region, wlRegionDestroy)
	}
	d.active = true
}

// destroyPlainDecorations removes the four rectangles.
func (w *Window) destroyPlainDecorations() {
	wl := &_glfw.platformWindow.wl
	d := &w.platform.wl.decoration

	if wl.decorationFocus == w {
		wl.decorationFocus = nil
		wl.decorationEdge = wlDecorationEdgeNone
	}
	for i := range d.edges {
		e := &d.edges[i]
		if e.viewport != 0 {
			wlDestroyRequest(e.viewport, wpViewportDestroy)
		}
		if e.subsurface != 0 {
			wlDestroyRequest(e.subsurface, wlSubsurfaceDestroy)
		}
		if e.surface != 0 {
			wlDestroyRequest(e.surface, wlSurfaceDestroy)
		}
		*e = wlDecorationSurface{}
	}
	if d.buffer != 0 {
		wlDestroyRequest(d.buffer, wlBufferDestroy)
		d.buffer = 0
	}
	d.active = false
}

// decorationFromSurface returns the window and the edge that a surface of
// the plain decorations belongs to.
func decorationFromSurface(surface uintptr) (*Window, wlDecorationEdge) {
	if surface == 0 {
		return nil, wlDecorationEdgeNone
	}
	for _, w := range _glfw.windows {
		d := &w.platform.wl.decoration
		if !d.active {
			continue
		}
		for i := range d.edges {
			if d.edges[i].surface == surface {
				return w, wlDecorationEdge(i + 1)
			}
		}
	}
	return nil, wlDecorationEdgeNone
}

// decorationAction returns what a press of the left button does at a
// position on an edge: the edge to resize for the xdg_toplevel resize
// request, or zero, which on the title area means to move the window. It
// also returns the cursor shape for the position.
func decorationAction(edge wlDecorationEdge, x, y float64, contentWidth int, resizable bool) (resizeEdge uint32, shape uint32) {
	if !resizable {
		return 0, wlCursorShapeDefault
	}

	const b = wlDecorationBorder
	switch edge {
	case wlDecorationEdgeTop:
		if y < b {
			return xdgToplevelResizeEdgeTop, wlCursorShapeNSResize
		}
		return 0, wlCursorShapeDefault
	case wlDecorationEdgeLeft:
		if y < b {
			return xdgToplevelResizeEdgeTopLeft, wlCursorShapeNWSEResize
		}
		return xdgToplevelResizeEdgeLeft, wlCursorShapeEWResize
	case wlDecorationEdgeRight:
		if y < b {
			return xdgToplevelResizeEdgeTopRight, wlCursorShapeNESWResize
		}
		return xdgToplevelResizeEdgeRight, wlCursorShapeEWResize
	case wlDecorationEdgeBottom:
		if x < b {
			return xdgToplevelResizeEdgeBottomLeft, wlCursorShapeNESWResize
		}
		if x > float64(contentWidth+b) {
			return xdgToplevelResizeEdgeBottomRight, wlCursorShapeNWSEResize
		}
		return xdgToplevelResizeEdgeBottom, wlCursorShapeNSResize
	}
	return 0, wlCursorShapeDefault
}

// decorationPointerEnter handles a pointer that enters a surface that is
// not the content of a window. It reports whether the surface is an edge of
// the plain decorations.
func decorationPointerEnter(serial uint32, surface uintptr, sx, sy int32) bool {
	wl := &_glfw.platformWindow.wl
	w, edge := decorationFromSurface(surface)
	if w == nil {
		return false
	}
	wl.decorationFocus = w
	wl.decorationEdge = edge
	wl.pointerEnterSerial = serial
	decorationPointerMotion(sx, sy)
	return true
}

// decorationPointerMotion sets the cursor for the position on the edge.
func decorationPointerMotion(sx, sy int32) {
	wl := &_glfw.platformWindow.wl
	w := wl.decorationFocus
	if w == nil {
		return
	}
	wl.decorationPointerX = wlFixedToFloat(sx)
	wl.decorationPointerY = wlFixedToFloat(sy)

	if wl.cursorShapeDevice == 0 {
		return
	}
	_, shape := decorationAction(wl.decorationEdge, wl.decorationPointerX, wl.decorationPointerY, w.platform.wl.width, w.resizable)
	wlRequest(wl.cursorShapeDevice, wpCursorShapeDeviceSetShape, wlUint(wl.pointerEnterSerial), wlUint(shape))
}

// decorationPointerButton handles a button press on an edge.
func decorationPointerButton(serial uint32, button uint32, pressed bool) {
	const (
		buttonLeft  = linuxBtnLeft
		buttonRight = linuxBtnLeft + 1
	)

	wl := &_glfw.platformWindow.wl
	w := wl.decorationFocus
	if w == nil || !pressed || w.platform.wl.xdgToplevel == 0 || wl.seat == 0 {
		return
	}
	toplevel := w.platform.wl.xdgToplevel

	switch button {
	case buttonLeft:
		resizeEdge, _ := decorationAction(wl.decorationEdge, wl.decorationPointerX, wl.decorationPointerY, w.platform.wl.width, w.resizable)
		if resizeEdge != 0 {
			wlRequest(toplevel, xdgToplevelResize, wlObject(wl.seat), wlUint(serial), wlUint(resizeEdge))
		} else if wl.decorationEdge == wlDecorationEdgeTop {
			wlRequest(toplevel, xdgToplevelMove, wlObject(wl.seat), wlUint(serial))
		}
	case buttonRight:
		if wl.decorationEdge == wlDecorationEdgeTop {
			// The position is relative to the content, and the title area
			// is above it.
			x := int32(wl.decorationPointerX)
			y := int32(wl.decorationPointerY) - wlDecorationCaption
			wlRequest(toplevel, xdgToplevelShowWindowMenu, wlObject(wl.seat), wlUint(serial), wlInt(x), wlInt(y))
		}
	}
}

// fmtLibdecorError describes an error that libdecor has reported.
func fmtLibdecorError(code int32, message string) error {
	return fmt.Errorf("glfw: wayland: libdecor error %d: %s: %w", code, message, PlatformError)
}
