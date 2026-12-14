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
	"runtime"
	"unsafe"
)

// This file describes the Wayland protocols that the platform speaks.
//
// libwayland-client exports a struct wl_interface for each core interface
// only. A C program gets the interfaces of protocol extensions from code that
// wayland-scanner generates. This file builds the same structures in Go, with
// the C layout, from the protocol XML files of wayland-protocols.
//
// The library reads these structures whenever it sends a request or receives
// an event, so they must stay at the same address until the process ends.
// The Go heap does not move objects, and wlProtocolMemory keeps a reference
// to every allocation so that the garbage collector does not free them.

// Request opcodes of the core protocol. An opcode is the position of the
// request in the interface.
const (
	wlDisplayGetRegistry = 1

	wlRegistryBind = 0

	wlCompositorCreateSurface = 0
	wlCompositorCreateRegion  = 1

	wlSurfaceDestroy         = 0
	wlSurfaceAttach          = 1
	wlSurfaceDamage          = 2
	wlSurfaceFrame           = 3
	wlSurfaceSetOpaqueRegion = 4
	wlSurfaceCommit          = 6
	wlSurfaceSetBufferScale  = 8

	wlRegionDestroy = 0
	wlRegionAdd     = 1

	wlSeatGetPointer  = 0
	wlSeatGetKeyboard = 1
	wlSeatGetTouch    = 2
	wlSeatRelease     = 3

	wlPointerSetCursor = 0
	wlPointerRelease   = 1

	wlKeyboardRelease = 0

	wlTouchRelease = 0

	wlOutputRelease = 0

	wlSubcompositorDestroy       = 0
	wlSubcompositorGetSubsurface = 1

	wlSubsurfaceDestroy     = 0
	wlSubsurfaceSetPosition = 1

	wlShmCreatePool = 0

	wlShmPoolCreateBuffer = 0
	wlShmPoolDestroy      = 1

	wlBufferDestroy = 0

	wlDataDeviceManagerCreateDataSource = 0
	wlDataDeviceManagerGetDataDevice    = 1

	wlDataSourceOffer   = 0
	wlDataSourceDestroy = 1

	wlDataDeviceSetSelection = 1
	wlDataDeviceRelease      = 2

	wlDataOfferAccept     = 0
	wlDataOfferReceive    = 1
	wlDataOfferDestroy    = 2
	wlDataOfferFinish     = 3
	wlDataOfferSetActions = 4
)

// Request opcodes of the protocol extensions.
const (
	xdgWmBaseDestroy       = 0
	xdgWmBaseGetXdgSurface = 2
	xdgWmBasePong          = 3

	xdgSurfaceDestroy           = 0
	xdgSurfaceGetToplevel       = 1
	xdgSurfaceSetWindowGeometry = 3
	xdgSurfaceAckConfigure      = 4

	xdgToplevelDestroy         = 0
	xdgToplevelSetTitle        = 2
	xdgToplevelSetAppID        = 3
	xdgToplevelShowWindowMenu  = 4
	xdgToplevelMove            = 5
	xdgToplevelResize          = 6
	xdgToplevelSetMaxSize      = 7
	xdgToplevelSetMinSize      = 8
	xdgToplevelSetMaximized    = 9
	xdgToplevelUnsetMaximized  = 10
	xdgToplevelSetFullscreen   = 11
	xdgToplevelUnsetFullscreen = 12
	xdgToplevelSetMinimized    = 13

	wpViewporterDestroy     = 0
	wpViewporterGetViewport = 1

	wpCommitTimingManagerDestroy  = 0
	wpCommitTimingManagerGetTimer = 1

	wpCommitTimerSetTimestamp = 0
	wpCommitTimerDestroy      = 1

	wpViewportDestroy        = 0
	wpViewportSetDestination = 2

	wpFractionalScaleManagerDestroy            = 0
	wpFractionalScaleManagerGetFractionalScale = 1

	wpFractionalScaleDestroy = 0

	zxdgOutputManagerDestroy      = 0
	zxdgOutputManagerGetXdgOutput = 1

	zxdgOutputDestroy = 0

	wpCursorShapeManagerDestroy    = 0
	wpCursorShapeManagerGetPointer = 1

	wpCursorShapeDeviceDestroy  = 0
	wpCursorShapeDeviceSetShape = 1

	zxdgDecorationManagerDestroy               = 0
	zxdgDecorationManagerGetToplevelDecoration = 1

	zxdgToplevelDecorationDestroy = 0
	zxdgToplevelDecorationSetMode = 1

	wpSinglePixelBufferManagerDestroy       = 0
	wpSinglePixelBufferManagerCreateU32RGBA = 1

	zwpPointerConstraintsDestroy     = 0
	zwpPointerConstraintsLockPointer = 1

	zwpLockedPointerDestroy = 0

	zwpRelativePointerManagerDestroy            = 0
	zwpRelativePointerManagerGetRelativePointer = 1

	zwpRelativePointerDestroy = 0

	zwpTextInputManagerDestroy      = 0
	zwpTextInputManagerGetTextInput = 1

	zwpTextInputDestroy            = 0
	zwpTextInputEnable             = 1
	zwpTextInputDisable            = 2
	zwpTextInputSetCursorRectangle = 6
	zwpTextInputCommit             = 7
)

// zwpPointerConstraintsLifetimePersistent asks for a pointer lock that the
// compositor takes away while the window has no focus and gives back when
// the focus returns.
const zwpPointerConstraintsLifetimePersistent = 2

// States in the array of the xdg_toplevel configure event.
const (
	xdgToplevelStateMaximized   = 1
	xdgToplevelStateFullscreen  = 2
	xdgToplevelStateResizing    = 3
	xdgToplevelStateActivated   = 4
	xdgToplevelStateTiledLeft   = 5
	xdgToplevelStateTiledRight  = 6
	xdgToplevelStateTiledTop    = 7
	xdgToplevelStateTiledBottom = 8
	xdgToplevelStateSuspended   = 9
)

// Edges for the xdg_toplevel resize request.
const (
	xdgToplevelResizeEdgeTop         = 1
	xdgToplevelResizeEdgeBottom      = 2
	xdgToplevelResizeEdgeLeft        = 4
	xdgToplevelResizeEdgeTopLeft     = 5
	xdgToplevelResizeEdgeBottomLeft  = 6
	xdgToplevelResizeEdgeRight       = 8
	xdgToplevelResizeEdgeTopRight    = 9
	xdgToplevelResizeEdgeBottomRight = 10
)

// Modes of the xdg-decoration protocol.
const (
	zxdgToplevelDecorationModeClientSide = 1
	zxdgToplevelDecorationModeServerSide = 2
)

// The highest version of each global that the platform binds. The listener
// tables have one handler for each event up to these versions, so a version
// must not be raised without adding the handlers for the new events.
const (
	wlCompositorMaxVersion          = 6
	wlSeatMaxVersion                = 5
	wlOutputMaxVersion              = 4
	xdgWmBaseMaxVersion             = 6
	zxdgOutputManagerMaxVersion     = 3
	wpViewporterMaxVersion          = 1
	wpCommitTimingManagerMaxVersion = 1
	wpFractionalScaleMaxVersion     = 1
	wpCursorShapeManagerMaxVersion  = 1
	wlSubcompositorMaxVersion       = 1
	wlDataDeviceManagerMaxVersion   = 3
	wlShmMaxVersion                 = 1
	zxdgDecorationManagerMaxVersion = 1
	zwpPointerConstraintsMaxVersion = 1
	zwpTextInputManagerMaxVersion   = 1
	zwpRelativePointerMaxVersion    = 1
	wpSinglePixelBufferMaxVersion   = 1
)

// The interfaces of the protocol extensions. initWaylandProtocols fills them.
var (
	xdgWmBaseInterface                 = new(wlInterface)
	xdgPositionerInterface             = new(wlInterface)
	xdgSurfaceInterface                = new(wlInterface)
	xdgToplevelInterface               = new(wlInterface)
	xdgPopupInterface                  = new(wlInterface)
	wpViewporterInterface              = new(wlInterface)
	wpViewportInterface                = new(wlInterface)
	wpCommitTimingManagerInterface     = new(wlInterface)
	wpCommitTimerInterface             = new(wlInterface)
	wpFractionalScaleManagerInterface  = new(wlInterface)
	wpFractionalScaleInterface         = new(wlInterface)
	zxdgOutputManagerInterface         = new(wlInterface)
	zxdgOutputInterface                = new(wlInterface)
	wpCursorShapeManagerInterface      = new(wlInterface)
	wpCursorShapeDeviceInterface       = new(wlInterface)
	zwpTabletToolInterface             = new(wlInterface)
	zxdgDecorationManagerInterface     = new(wlInterface)
	zxdgToplevelDecorationInterface    = new(wlInterface)
	wpSinglePixelBufferInterface       = new(wlInterface)
	zwpPointerConstraintsInterface     = new(wlInterface)
	zwpLockedPointerInterface          = new(wlInterface)
	zwpConfinedPointerInterface        = new(wlInterface)
	zwpRelativePointerManagerInterface = new(wlInterface)
	zwpRelativePointerInterface        = new(wlInterface)
	zwpTextInputManagerInterface       = new(wlInterface)
	zwpTextInputInterface              = new(wlInterface)
)

// wlProtocolMemory refers to all the memory that the interfaces above point
// to, because the interfaces hold the addresses as integers. The memory is
// also pinned, because libwayland keeps the addresses for the life of the
// process.
var (
	wlProtocolMemory []any
	wlProtocolPinner runtime.Pinner
)

// wlExtensionInterfaceNames maps the address of each interface above to its
// name.
var wlExtensionInterfaceNames = map[uintptr]uintptr{}

// wlMessageSpec describes one request or event. The signature has the format
// of wayland-scanner. The types are the interfaces of the object and new_id
// arguments, as addresses, with 0 for every other argument. A nil types means
// that the message has no object arguments.
type wlMessageSpec struct {
	name      string
	signature string
	types     []uintptr
}

// wlStaticCString returns the address of a NUL-terminated copy of s that is
// never freed.
func wlStaticCString(s string) uintptr {
	b := make([]byte, len(s)+1)
	copy(b, s)
	wlProtocolMemory = append(wlProtocolMemory, b)
	wlProtocolPinner.Pin(&b[0])
	return uintptr(unsafe.Pointer(&b[0]))
}

// wlSignatureArgCount returns the number of arguments in a signature. The
// digits of a version and the mark of a nullable argument are not arguments.
func wlSignatureArgCount(signature string) int {
	var n int
	for _, c := range signature {
		if c != '?' && (c < '0' || c > '9') {
			n++
		}
	}
	return n
}

// wlStaticMessages converts the specifications into an array of struct
// wl_message that is never freed, and returns its address.
func wlStaticMessages(specs []wlMessageSpec) uintptr {
	if len(specs) == 0 {
		return 0
	}
	messages := make([]wlMessage, len(specs))
	for i, spec := range specs {
		n := wlSignatureArgCount(spec.signature)
		if spec.types != nil && len(spec.types) != n {
			panic("glfw: wayland: the types of the message " + spec.name + " do not match its signature")
		}
		// The library reads one entry for each argument. A message with no
		// arguments still needs a valid pointer.
		types := make([]uintptr, max(n, 1))
		copy(types, spec.types)
		wlProtocolMemory = append(wlProtocolMemory, types)
		wlProtocolPinner.Pin(&types[0])

		messages[i].name = wlStaticCString(spec.name)
		messages[i].signature = wlStaticCString(spec.signature)
		messages[i].types = uintptr(unsafe.Pointer(&types[0]))
	}
	wlProtocolMemory = append(wlProtocolMemory, messages)
	wlProtocolPinner.Pin(&messages[0])
	return uintptr(unsafe.Pointer(&messages[0]))
}

// define fills an interface.
func (i *wlInterface) define(name string, version int32, methods, events []wlMessageSpec) {
	i.name = wlStaticCString(name)
	wlExtensionInterfaceNames[i.addr()] = i.name
	i.version = version
	i.methodCount = int32(len(methods))
	i.methods = wlStaticMessages(methods)
	i.eventCount = int32(len(events))
	i.events = wlStaticMessages(events)
}

// addr returns the address of the interface for the C library.
//
// Each interface is allocated once and stays referenced by its package
// variable. The Go heap does not move objects.
func (i *wlInterface) addr() uintptr {
	return uintptr(unsafe.Pointer(i))
}

// initWaylandProtocols builds the interfaces of the protocol extensions. It
// needs the addresses of the core interfaces, so loadWaylandLibraries must
// run first.
func initWaylandProtocols() {
	if xdgWmBaseInterface.name != 0 {
		return
	}

	// The platform never creates objects of these interfaces. They
	// only have to exist because requests of other interfaces refer to them.
	xdgPositionerInterface.define("xdg_positioner", 6, nil, nil)
	xdgPopupInterface.define("xdg_popup", 6, nil, nil)
	zwpTabletToolInterface.define("zwp_tablet_tool_v2", 1, nil, nil)

	// xdg-shell, from stable/xdg-shell/xdg-shell.xml.
	xdgWmBaseInterface.define("xdg_wm_base", 6,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"create_positioner", "n", []uintptr{xdgPositionerInterface.addr()}},
			{"get_xdg_surface", "no", []uintptr{xdgSurfaceInterface.addr(), wlSurfaceInterface}},
			{"pong", "u", nil},
		},
		[]wlMessageSpec{
			{"ping", "u", nil},
		})
	xdgSurfaceInterface.define("xdg_surface", 6,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_toplevel", "n", []uintptr{xdgToplevelInterface.addr()}},
			{"get_popup", "n?oo", []uintptr{xdgPopupInterface.addr(), xdgSurfaceInterface.addr(), xdgPositionerInterface.addr()}},
			{"set_window_geometry", "iiii", nil},
			{"ack_configure", "u", nil},
		},
		[]wlMessageSpec{
			{"configure", "u", nil},
		})
	xdgToplevelInterface.define("xdg_toplevel", 6,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"set_parent", "?o", []uintptr{xdgToplevelInterface.addr()}},
			{"set_title", "s", nil},
			{"set_app_id", "s", nil},
			{"show_window_menu", "ouii", []uintptr{wlSeatInterface, 0, 0, 0}},
			{"move", "ou", []uintptr{wlSeatInterface, 0}},
			{"resize", "ouu", []uintptr{wlSeatInterface, 0, 0}},
			{"set_max_size", "ii", nil},
			{"set_min_size", "ii", nil},
			{"set_maximized", "", nil},
			{"unset_maximized", "", nil},
			{"set_fullscreen", "?o", []uintptr{wlOutputInterface}},
			{"unset_fullscreen", "", nil},
			{"set_minimized", "", nil},
		},
		[]wlMessageSpec{
			{"configure", "iia", nil},
			{"close", "", nil},
			{"configure_bounds", "4ii", nil},
			{"wm_capabilities", "5a", nil},
		})

	// viewporter, from stable/viewporter/viewporter.xml.
	wpViewporterInterface.define("wp_viewporter", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_viewport", "no", []uintptr{wpViewportInterface.addr(), wlSurfaceInterface}},
		},
		nil)
	wpViewportInterface.define("wp_viewport", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"set_source", "ffff", nil},
			{"set_destination", "ii", nil},
		},
		nil)

	// commit-timing, from staging/commit-timing/commit-timing-v1.xml.
	wpCommitTimingManagerInterface.define("wp_commit_timing_manager_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_timer", "no", []uintptr{wpCommitTimerInterface.addr(), wlSurfaceInterface}},
		},
		nil)
	wpCommitTimerInterface.define("wp_commit_timer_v1", 1,
		[]wlMessageSpec{
			{"set_timestamp", "uuu", nil},
			{"destroy", "", nil},
		},
		nil)

	// fractional-scale, from staging/fractional-scale/fractional-scale-v1.xml.
	wpFractionalScaleManagerInterface.define("wp_fractional_scale_manager_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_fractional_scale", "no", []uintptr{wpFractionalScaleInterface.addr(), wlSurfaceInterface}},
		},
		nil)
	wpFractionalScaleInterface.define("wp_fractional_scale_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
		},
		[]wlMessageSpec{
			{"preferred_scale", "u", nil},
		})

	// xdg-output, from unstable/xdg-output/xdg-output-unstable-v1.xml.
	zxdgOutputManagerInterface.define("zxdg_output_manager_v1", 3,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_xdg_output", "no", []uintptr{zxdgOutputInterface.addr(), wlOutputInterface}},
		},
		nil)
	zxdgOutputInterface.define("zxdg_output_v1", 3,
		[]wlMessageSpec{
			{"destroy", "", nil},
		},
		[]wlMessageSpec{
			{"logical_position", "ii", nil},
			{"logical_size", "ii", nil},
			{"done", "", nil},
			{"name", "2s", nil},
			{"description", "2s", nil},
		})

	// cursor-shape, from staging/cursor-shape/cursor-shape-v1.xml.
	wpCursorShapeManagerInterface.define("wp_cursor_shape_manager_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_pointer", "no", []uintptr{wpCursorShapeDeviceInterface.addr(), wlPointerInterface}},
			{"get_tablet_tool_v2", "no", []uintptr{wpCursorShapeDeviceInterface.addr(), zwpTabletToolInterface.addr()}},
		},
		nil)
	wpCursorShapeDeviceInterface.define("wp_cursor_shape_device_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"set_shape", "uu", nil},
		},
		nil)

	// xdg-decoration, from
	// unstable/xdg-decoration/xdg-decoration-unstable-v1.xml.
	zxdgDecorationManagerInterface.define("zxdg_decoration_manager_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_toplevel_decoration", "no", []uintptr{zxdgToplevelDecorationInterface.addr(), xdgToplevelInterface.addr()}},
		},
		nil)
	zxdgToplevelDecorationInterface.define("zxdg_toplevel_decoration_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"set_mode", "u", nil},
			{"unset_mode", "", nil},
		},
		[]wlMessageSpec{
			{"configure", "u", nil},
		})

	// single-pixel-buffer, from
	// staging/single-pixel-buffer/single-pixel-buffer-v1.xml.
	wpSinglePixelBufferInterface.define("wp_single_pixel_buffer_manager_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"create_u32_rgba_buffer", "nuuuu", []uintptr{wlBufferInterface, 0, 0, 0, 0}},
		},
		nil)

	// pointer-constraints, from
	// unstable/pointer-constraints/pointer-constraints-unstable-v1.xml. The
	// platform never confines the pointer, so the interface of a confined
	// pointer only has to exist.
	zwpConfinedPointerInterface.define("zwp_confined_pointer_v1", 1, nil, nil)
	zwpPointerConstraintsInterface.define("zwp_pointer_constraints_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"lock_pointer", "noo?ou", []uintptr{zwpLockedPointerInterface.addr(), wlSurfaceInterface, wlPointerInterface, wlRegionInterface, 0}},
			{"confine_pointer", "noo?ou", []uintptr{zwpConfinedPointerInterface.addr(), wlSurfaceInterface, wlPointerInterface, wlRegionInterface, 0}},
		},
		nil)
	zwpLockedPointerInterface.define("zwp_locked_pointer_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"set_cursor_position_hint", "ff", nil},
			{"set_region", "?o", []uintptr{wlRegionInterface}},
		},
		[]wlMessageSpec{
			{"locked", "", nil},
			{"unlocked", "", nil},
		})

	// relative-pointer, from
	// unstable/relative-pointer/relative-pointer-unstable-v1.xml.
	zwpRelativePointerManagerInterface.define("zwp_relative_pointer_manager_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_relative_pointer", "no", []uintptr{zwpRelativePointerInterface.addr(), wlPointerInterface}},
		},
		nil)
	zwpRelativePointerInterface.define("zwp_relative_pointer_v1", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
		},
		[]wlMessageSpec{
			{"relative_motion", "uuffff", nil},
		})

	// text-input, from unstable/text-input/text-input-unstable-v3.xml.
	zwpTextInputManagerInterface.define("zwp_text_input_manager_v3", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"get_text_input", "no", []uintptr{zwpTextInputInterface.addr(), wlSeatInterface}},
		},
		nil)
	zwpTextInputInterface.define("zwp_text_input_v3", 1,
		[]wlMessageSpec{
			{"destroy", "", nil},
			{"enable", "", nil},
			{"disable", "", nil},
			{"set_surrounding_text", "sii", nil},
			{"set_text_change_cause", "u", nil},
			{"set_content_type", "uu", nil},
			{"set_cursor_rectangle", "iiii", nil},
			{"commit", "", nil},
		},
		[]wlMessageSpec{
			{"enter", "o", []uintptr{wlSurfaceInterface}},
			{"leave", "o", []uintptr{wlSurfaceInterface}},
			{"preedit_string", "?sii", nil},
			{"commit_string", "?s", nil},
			{"delete_surrounding_text", "uu", nil},
			{"done", "u", nil},
		})
}
