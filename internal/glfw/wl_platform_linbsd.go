// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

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

type wlLibraryState struct {
	clientHandle uintptr // dlopened libwayland-client

	display  uintptr // wl_display
	registry uintptr // wl_registry

	compositor       uintptr // wl_compositor
	wmBase           uintptr // xdg_wm_base
	viewporter       uintptr // wp_viewporter
	xdgOutputManager uintptr // zxdg_output_manager_v1

	// Every wl_output that the compositor has announced, including the
	// ones that the shared core does not know yet.
	outputs []*Monitor

	// A pipe that wakes platformWaitEventsWayland.
	emptyEventPipe [2]int

	// lost reports whether the connection to the compositor is broken.
	lost bool
}
