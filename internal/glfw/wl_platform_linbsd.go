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

//go:build (freebsd || linux || netbsd) && ebitenginewayland

package glfw

import (
	"sync/atomic"
)

// This file holds the Wayland-specific platform state embedded in the shared
// core's Window, Monitor, Cursor, and library structs.
//
// Sizes and positions that the shared core sees are in buffer pixels, as on
// X11. The Wayland protocol works in logical coordinates, which are buffer
// pixels divided by the scale. The platform converts between the two, so that
// the layer above needs no knowledge of Wayland.

// wlScaleDenominator is the denominator of the scales in this platform, as in
// the fractional-scale protocol. A scale of 160 means 160/120, or 133%.
const wlScaleDenominator = 120

type platformWindowState struct {
	surface         uintptr // wl_surface
	eglWindow       uintptr // wl_egl_window
	xdgSurface      uintptr // xdg_surface
	xdgToplevel     uintptr // xdg_toplevel
	viewport        uintptr // wp_viewport
	fractionalScale uintptr // wp_fractional_scale_v1

	// The size of the surface in logical coordinates.
	width, height int
	// The size of the buffer in pixels. This is the window size and the
	// framebuffer size that the shared core sees.
	fbWidth, fbHeight int
	// The scale of the window in units of 1/120.
	scale uint32

	// visible reports whether the window has its shell objects. The thread
	// that swaps the buffers reads it.
	visible atomic.Bool

	// The state from the last xdg_toplevel configure event that the
	// xdg_surface configure event has applied.
	activated  bool
	maximized  bool
	fullscreen bool

	// The state from an xdg_toplevel configure event that waits for its
	// xdg_surface configure event.
	pending struct {
		width, height int
		activated     bool
		maximized     bool
		fullscreen    bool
		// mandatory reports whether the compositor requires the size, which
		// is true while the window is maximized, fullscreen, tiled or
		// resized by the user.
		mandatory bool
	}

	// configured reports whether the compositor has configured the
	// xdg_surface. A buffer must not be attached before that.
	configured bool
	// sizeMandatory reports whether the last applied configure event
	// required its size.
	sizeMandatory bool
	// The logical size that the window has when the compositor does not
	// require a size.
	restoreWidth, restoreHeight int
	// The buffer size that the application asked for in fullscreen, when
	// it is not the size of the monitor mode. The compositor scales such a
	// buffer to the monitor, which takes the place of a video mode change.
	// Both are zero when the buffer has the size of the surface in pixels.
	modeWidth, modeHeight int
	// Wayland does not tell a client whether a window is minimized. The
	// flag is set by a request to minimize and cleared when the window
	// becomes active again.
	iconified bool
	// wantMaximized holds a request to maximize that came before the
	// window had its shell objects.
	wantMaximized bool

	// focused is the last focus state reported to the shared core.
	focused bool
	hovered bool

	title string
	appID string

	// Whether the buffer has an alpha channel that the compositor blends.
	transparent bool

	// The last cursor position in buffer pixels.
	cursorPosX, cursorPosY float64

	// Callbacks for text from an input method. The platform has no input
	// method support yet, so it stores the callbacks and never calls them.
	preeditCallback         PreeditCallback
	textInputCallback       TextInputCallback
	textInputActiveCallback TextInputActiveCallback
}

type platformMonitorState struct {
	output    uintptr // wl_output
	xdgOutput uintptr // zxdg_output_v1
	// The name of the wl_output global in the registry.
	name uint32

	// The values from the wl_output events.
	x, y              int
	widthMM, heightMM int
	scale             int
	transform         int
	mode              VidMode
	make_, model      string
	connector         string

	// The size of the output in logical coordinates, from xdg-output. It is
	// zero when the compositor has no xdg-output.
	logicalWidth, logicalHeight int
	hasLogicalPos               bool
	logicalX, logicalY          int

	// Whether the shared core knows the monitor.
	registered bool
}

type platformCursorState struct {
	// The shape in the cursor-shape protocol.
	shape uint32
}

type platformLibraryWindowState struct {
	clientHandle uintptr // dlopened libwayland-client
	eglHandle    uintptr // dlopened libwayland-egl

	display  uintptr // wl_display
	registry uintptr // wl_registry

	compositor             uintptr // wl_compositor
	seat                   uintptr // wl_seat
	pointer                uintptr // wl_pointer
	keyboard               uintptr // wl_keyboard
	wmBase                 uintptr // xdg_wm_base
	viewporter             uintptr // wp_viewporter
	fractionalScaleManager uintptr // wp_fractional_scale_manager_v1
	xdgOutputManager       uintptr // zxdg_output_manager_v1
	cursorShapeManager     uintptr // wp_cursor_shape_manager_v1
	cursorShapeDevice      uintptr // wp_cursor_shape_device_v1

	// Every wl_output that the compositor has announced, including the
	// ones that the shared core does not know yet.
	outputs []*Monitor

	// wl_surface to *Window mapping.
	windowsBySurface map[uintptr]*Window

	pointerFocus  *Window
	keyboardFocus *Window
	// The serial of the last pointer enter event, which a cursor change
	// must name.
	pointerEnterSerial uint32
	// The modifier state from the last wl_keyboard modifiers event.
	modifiers ModifierKey

	// The keymap of the keyboard, through libxkbcommon.
	xkb xkbState
	// The key that repeats while it is held.
	repeat keyRepeat

	// Linux key code to GLFW key LUT
	keycodes [256]Key
	// GLFW key to Linux key code LUT
	scancodes [KeyLast + 1]int

	// A pipe that wakes platformWaitEvents.
	emptyEventPipe [2]int
}

// platformContextState and platformLibraryContextState hold the EGL context
// state. Wayland has no other context creation API.
type platformContextState struct {
	egl struct {
		config  uintptr // EGLConfig
		handle  uintptr // EGLContext
		surface uintptr // EGLSurface
		client  uintptr // dlopened client library
	}
}

type platformLibraryContextState struct {
	egl struct {
		major, minor int32
		handle       uintptr
		display      uintptr
		prefix       bool

		KHR_create_context          bool
		KHR_create_context_no_error bool
		KHR_gl_colorspace           bool
		KHR_get_all_proc_addresses  bool
		KHR_context_flush_control   bool
		EXT_present_opaque          bool

		GetConfigAttrib     func(display uintptr, config uintptr, attribute int32, value *int32) bool
		GetConfigs          func(display uintptr, configs *uintptr, configSize int32, numConfig *int32) bool
		GetDisplay          func(displayID uintptr) uintptr
		GetError            func() int32
		Initialize          func(display uintptr, major, minor *int32) bool
		Terminate           func(display uintptr) bool
		BindAPI             func(api int32) bool
		CreateContext       func(display uintptr, config uintptr, shareContext uintptr, attribList *int32) uintptr
		DestroySurface      func(display uintptr, surface uintptr) bool
		DestroyContext      func(display uintptr, ctx uintptr) bool
		CreateWindowSurface func(display uintptr, config uintptr, win uintptr, attribList *int32) uintptr
		MakeCurrent         func(display uintptr, draw uintptr, read uintptr, ctx uintptr) bool
		SwapBuffers         func(display uintptr, surface uintptr) bool
		SwapInterval        func(display uintptr, interval int32) bool
		QueryString         func(display uintptr, name int32) uintptr
		GetProcAddress      func(procname string) uintptr
	}
}
