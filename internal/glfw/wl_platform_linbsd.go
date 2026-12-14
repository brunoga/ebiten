// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

import (
	"sync"
	"sync/atomic"
)

// This file holds the Wayland-specific platform state. It is the wl member
// of the platform state of the shared core's Window, Monitor, Cursor, and
// library structs, which x11_platform_linbsd.go defines. The EGL context
// state is the same for both platforms and is defined there too.
//
// Sizes and positions that the shared core sees are in buffer pixels, as on
// X11. The Wayland protocol works in logical coordinates, which are buffer
// pixels divided by the scale. The platform converts between the two, so that
// the layer above needs no knowledge of Wayland.

// wlScaleDenominator is the denominator of the scales in this platform, as in
// the fractional-scale protocol. A scale of 160 means 160/120, or 133%.
const wlScaleDenominator = 120

type wlWindowState struct {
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

	// swapMutex keeps a buffer swap on the render thread apart from the
	// changes of the main thread that the swap depends on: hiding and
	// destroying the window, and a new buffer size or scale.
	swapMutex sync.Mutex
	// The buffer size and the buffer scale that the next swap applies after
	// it has attached its buffer, so that the buffer after it is drawn with
	// them. The EGL library must not resize its buffers while another thread
	// draws into them. bufferScale is 0 when the scale does not change. They
	// are guarded by swapMutex.
	bufferChanged             bool
	bufferWidth, bufferHeight int
	bufferScale               int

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
		suspended     bool
		// mandatory reports whether the compositor requires the size, which
		// is true while the window is maximized, fullscreen or tiled.
		mandatory bool
		// resizing reports whether the user is resizing the window.
		resizing bool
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
	// unfullscreenPending reports whether a request to leave fullscreen
	// waits to be sent.
	unfullscreenPending bool
	// The size in pixels that the window has after it has left fullscreen.
	unfullscreenWidth, unfullscreenHeight int
	// wantMaximized holds a request to maximize that came before the
	// window had its shell objects.
	wantMaximized bool

	// suspended reports whether the compositor has said that nobody can
	// see the window, which is the case for a minimized window.
	suspended bool

	// The window management capabilities from xdg_toplevel version 5.
	// Without the event, the compositor supports everything.
	wmCapabilitiesKnown bool
	canMaximize         bool
	canMinimize         bool

	// The outputs that show a part of the window, in the order in which
	// the window entered them.
	outputs []*Monitor
	// The position of the window in the coordinates of the monitors. A
	// Wayland client cannot know where its window is, and cannot move it.
	// The platform keeps a position that is on the monitor that shows the
	// window, because the layer above finds the monitor of a window from
	// its position. See wl_monitor_linbsd.go.
	posX, posY int

	// The pacing of the buffer swaps. See wl_frame_linbsd.go.
	frame wlFramePacer

	// The decorations of the window. See wl_decoration_linbsd.go.
	decoration wlWindowDecoration

	// focused is the last focus state reported to the shared core.
	focused bool
	hovered bool

	title string
	appID string

	// Whether the buffer has an alpha channel that the compositor blends.
	transparent bool

	// The last cursor position in buffer pixels.
	cursorPosX, cursorPosY float64
}

type wlMonitorState struct {
	output    uintptr // wl_output
	xdgOutput uintptr // zxdg_output_v1
	// The name of the wl_output global in the registry.
	name uint32

	// The values from the wl_output events.
	x, y              int
	widthMM, heightMM int
	scale             int
	transform         int
	make_, model      string
	// The size of the current mode in the orientation of the panel.
	modeWidth, modeHeight int
	// The current mode, with the size in the orientation that the user
	// sees.
	mode      VidMode
	connector string

	// The size of the output in logical coordinates, from xdg-output. It is
	// zero when the compositor has no xdg-output.
	logicalWidth, logicalHeight int
	hasLogicalPos               bool
	logicalX, logicalY          int

	// Whether the shared core knows the monitor, and the state of the
	// monitor that the shared core was told last.
	registered bool
	reported   wlOutputState
}

type wlCursorState struct {
	// The shape in the cursor-shape protocol, for a standard cursor.
	shape uint32

	// The image of a custom cursor, with its size and its hot spot in
	// pixels. The buffer is 0 for a standard cursor.
	buffer        uintptr // wl_buffer
	width, height int
	hotX, hotY    int
}

type wlLibraryState struct {
	clientHandle uintptr // dlopened libwayland-client
	eglHandle    uintptr // dlopened libwayland-egl

	display  uintptr // wl_display
	registry uintptr // wl_registry

	compositor             uintptr // wl_compositor
	seat                   uintptr // wl_seat
	pointer                uintptr // wl_pointer
	keyboard               uintptr // wl_keyboard
	touch                  uintptr // wl_touch
	wmBase                 uintptr // xdg_wm_base
	viewporter             uintptr // wp_viewporter
	commitTimingManager    uintptr // wp_commit_timing_manager_v1
	fractionalScaleManager uintptr // wp_fractional_scale_manager_v1
	xdgOutputManager       uintptr // zxdg_output_manager_v1
	cursorShapeManager     uintptr // wp_cursor_shape_manager_v1
	cursorShapeDevice      uintptr // wp_cursor_shape_device_v1
	subcompositor          uintptr // wl_subcompositor
	shm                    uintptr // wl_shm
	singlePixelManager     uintptr // wp_single_pixel_buffer_manager_v1
	decorationManager      uintptr // zxdg_decoration_manager_v1

	// The surface that shows a cursor image, and the cursor themes. See
	// wl_cursor_linbsd.go.
	cursorSurface  uintptr // wl_surface
	cursorViewport uintptr // wp_viewport
	cursorTheme    wlCursorThemes

	// The lock of the pointer for the disabled cursor mode.
	pointerConstraints     uintptr // zwp_pointer_constraints_v1
	relativePointerManager uintptr // zwp_relative_pointer_manager_v1
	lockedPointer          uintptr // zwp_locked_pointer_v1
	relativePointer        uintptr // zwp_relative_pointer_v1
	lockedWindow           *Window

	// The input method. See wl_textinput_linbsd.go.
	textInput wlTextInput

	// The touch point that acts as the pointer. See wl_touch_linbsd.go.
	touchPointer touchPointer
	touchWindow  *Window

	// The clipboard. See wl_clipboard_linbsd.go.
	clipboard wlClipboard
	// The serial of the last input event, which a change of the clipboard
	// must name.
	inputSerial uint32

	// The library that draws decorations on compositors that draw none.
	libdecor libdecorState
	// The decorations that the user asked for with the environment
	// variable, or an empty string.
	decorationRequest string
	// The decoration surface that the pointer is over, and the pointer
	// position on it in logical coordinates.
	decorationFocus    *Window
	decorationEdge     wlDecorationEdge
	decorationPointerX float64
	decorationPointerY float64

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
	// The scrolling of the current wl_pointer frame.
	scroll wlScroll

	// The keymap of the keyboard, through libxkbcommon.
	xkb xkbState
	// The key that repeats while it is held.
	repeat keyRepeat

	// Linux key code to GLFW key LUT
	keycodes [256]Key
	// GLFW key to Linux key code LUT
	scancodes [KeyLast + 1]int

	// A pipe that wakes platformWaitEventsWayland.
	emptyEventPipe [2]int

	// lost reports whether the connection to the compositor is broken.
	lost bool
}
