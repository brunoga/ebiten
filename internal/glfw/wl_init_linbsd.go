// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Button codes from linux/input-event-codes.h.
const (
	linuxBtnLeft = 0x110
)

// createKeyTablesWayland fills the tables that translate between Linux key codes
// and GLFW keys. A wl_keyboard key event carries a Linux key code, which
// names a physical key, so the tables do not depend on the layout.
func createKeyTablesWayland() {
	wl := &_glfw.platformWindow.wl

	for i := range wl.keycodes {
		wl.keycodes[i] = KeyUnknown
	}
	for i := range wl.scancodes {
		wl.scancodes[i] = -1
	}

	// The key codes are the KEY_ constants of linux/input-event-codes.h.
	for code, key := range map[int]Key{
		41:  KeyGraveAccent,
		2:   Key1,
		3:   Key2,
		4:   Key3,
		5:   Key4,
		6:   Key5,
		7:   Key6,
		8:   Key7,
		9:   Key8,
		10:  Key9,
		11:  Key0,
		57:  KeySpace,
		12:  KeyMinus,
		13:  KeyEqual,
		16:  KeyQ,
		17:  KeyW,
		18:  KeyE,
		19:  KeyR,
		20:  KeyT,
		21:  KeyY,
		22:  KeyU,
		23:  KeyI,
		24:  KeyO,
		25:  KeyP,
		26:  KeyLeftBracket,
		27:  KeyRightBracket,
		30:  KeyA,
		31:  KeyS,
		32:  KeyD,
		33:  KeyF,
		34:  KeyG,
		35:  KeyH,
		36:  KeyJ,
		37:  KeyK,
		38:  KeyL,
		39:  KeySemicolon,
		40:  KeyApostrophe,
		44:  KeyZ,
		45:  KeyX,
		46:  KeyC,
		47:  KeyV,
		48:  KeyB,
		49:  KeyN,
		50:  KeyM,
		51:  KeyComma,
		52:  KeyPeriod,
		53:  KeySlash,
		43:  KeyBackslash,
		1:   KeyEscape,
		15:  KeyTab,
		42:  KeyLeftShift,
		54:  KeyRightShift,
		29:  KeyLeftControl,
		97:  KeyRightControl,
		56:  KeyLeftAlt,
		100: KeyRightAlt,
		125: KeyLeftSuper,
		126: KeyRightSuper,
		127: KeyMenu,
		69:  KeyNumLock,
		58:  KeyCapsLock,
		210: KeyPrintScreen,
		99:  KeyPrintScreen,
		70:  KeyScrollLock,
		119: KeyPause,
		111: KeyDelete,
		14:  KeyBackspace,
		28:  KeyEnter,
		102: KeyHome,
		107: KeyEnd,
		104: KeyPageUp,
		109: KeyPageDown,
		110: KeyInsert,
		105: KeyLeft,
		106: KeyRight,
		108: KeyDown,
		103: KeyUp,
		59:  KeyF1,
		60:  KeyF2,
		61:  KeyF3,
		62:  KeyF4,
		63:  KeyF5,
		64:  KeyF6,
		65:  KeyF7,
		66:  KeyF8,
		67:  KeyF9,
		68:  KeyF10,
		87:  KeyF11,
		88:  KeyF12,
		183: KeyF13,
		184: KeyF14,
		185: KeyF15,
		186: KeyF16,
		187: KeyF17,
		188: KeyF18,
		189: KeyF19,
		190: KeyF20,
		191: KeyF21,
		192: KeyF22,
		193: KeyF23,
		194: KeyF24,
		98:  KeyKPDivide,
		55:  KeyKPMultiply,
		74:  KeyKPSubtract,
		78:  KeyKPAdd,
		82:  KeyKP0,
		79:  KeyKP1,
		80:  KeyKP2,
		81:  KeyKP3,
		75:  KeyKP4,
		76:  KeyKP5,
		77:  KeyKP6,
		71:  KeyKP7,
		72:  KeyKP8,
		73:  KeyKP9,
		83:  KeyKPDecimal,
		117: KeyKPEqual,
		96:  KeyKPEnter,
		86:  KeyWorld2,
	} {
		wl.keycodes[code] = key
		// Two key codes name the print screen key. The table keeps the lower
		// one so that the result does not depend on the order of the map.
		if wl.scancodes[key] < 0 || code < wl.scancodes[key] {
			wl.scancodes[key] = code
		}
	}
}

// wlBind binds a global of the registry and returns the proxy.
func wlBind(name uint32, iface uintptr, version uint32) uintptr {
	// The request has the signature "usun". The library sends the name of
	// the interface and the version for the untyped new_id by itself, but
	// the array must still hold them.
	// The version is also limited by the one that the interface has in the library that is
	// loaded. The core interfaces come from that library, which may be older than the
	// compositor. An object of a version that the library does not know would get events that
	// the library cannot decode, and the library ends the connection on the first of them.
	if v := (*wlInterface)(unsafe.Pointer(iface)).version; v > 0 && version > uint32(v) {
		version = uint32(v)
	}
	ifaceName := wlInterfaceName(iface)
	args := []wlArgument{wlUint(name), wlArgument(ifaceName), wlUint(version), wlNewID}
	return wlMarshal(_glfw.platformWindow.wl.registry, wlRegistryBind, iface, version, 0, args)
}

var registryListener = newWLListener(registryHandleGlobal, registryHandleGlobalRemove)

func registryHandleGlobal(data, registry uintptr, name uint32, iface uintptr, version uint32) {
	wl := &_glfw.platformWindow.wl

	switch goString(iface) {
	case "wl_compositor":
		wl.compositor = wlBind(name, wlCompositorInterface, min(version, wlCompositorMaxVersion))
	case "wl_seat":
		if wl.seat == 0 {
			wl.seat = wlBind(name, wlSeatInterface, min(version, wlSeatMaxVersion))
			wlAddListener(wl.seat, seatListener)
			createDataDevice()
			createTextInput()
		}
	case "wl_output":
		addOutput(name, version)
	case "xdg_wm_base":
		wl.wmBase = wlBind(name, xdgWmBaseInterface.addr(), min(version, xdgWmBaseMaxVersion))
		wlAddListener(wl.wmBase, wmBaseListener)
	case "wp_viewporter":
		wl.viewporter = wlBind(name, wpViewporterInterface.addr(), min(version, wpViewporterMaxVersion))
	case "wp_commit_timing_manager_v1":
		wl.commitTimingManager = wlBind(name, wpCommitTimingManagerInterface.addr(), min(version, wpCommitTimingManagerMaxVersion))
	case "wp_fractional_scale_manager_v1":
		wl.fractionalScaleManager = wlBind(name, wpFractionalScaleManagerInterface.addr(), min(version, wpFractionalScaleMaxVersion))
	case "zxdg_output_manager_v1":
		wl.xdgOutputManager = wlBind(name, zxdgOutputManagerInterface.addr(), min(version, zxdgOutputManagerMaxVersion))
		// The outputs that came before the manager get their xdg_output now.
		for _, monitor := range wl.outputs {
			monitor.addXdgOutput()
		}
	case "wl_data_device_manager":
		wl.clipboard.manager = wlBind(name, wlDataDeviceManagerInterface, min(version, wlDataDeviceManagerMaxVersion))
		createDataDevice()
	case "zwp_pointer_constraints_v1":
		wl.pointerConstraints = wlBind(name, zwpPointerConstraintsInterface.addr(), min(version, zwpPointerConstraintsMaxVersion))
	case "zwp_relative_pointer_manager_v1":
		wl.relativePointerManager = wlBind(name, zwpRelativePointerManagerInterface.addr(), min(version, zwpRelativePointerMaxVersion))
	case "zwp_text_input_manager_v3":
		wl.textInput.manager = wlBind(name, zwpTextInputManagerInterface.addr(), min(version, zwpTextInputManagerMaxVersion))
		createTextInput()
	case "wl_subcompositor":
		wl.subcompositor = wlBind(name, wlSubcompositorInterface, min(version, wlSubcompositorMaxVersion))
	case "wl_shm":
		wl.shm = wlBind(name, wlShmInterface, min(version, wlShmMaxVersion))
	case "zxdg_decoration_manager_v1":
		wl.decorationManager = wlBind(name, zxdgDecorationManagerInterface.addr(), min(version, zxdgDecorationManagerMaxVersion))
	case "wp_single_pixel_buffer_manager_v1":
		wl.singlePixelManager = wlBind(name, wpSinglePixelBufferInterface.addr(), min(version, wpSinglePixelBufferMaxVersion))
	case "wp_cursor_shape_manager_v1":
		wl.cursorShapeManager = wlBind(name, wpCursorShapeManagerInterface.addr(), min(version, wpCursorShapeManagerMaxVersion))
		createCursorShapeDevice()
	}
}

func registryHandleGlobalRemove(data, registry uintptr, name uint32) {
	removeOutput(name)
}

var wmBaseListener = newWLListener(wmBaseHandlePing)

func wmBaseHandlePing(data, wmBase uintptr, serial uint32) {
	wlRequest(wmBase, xdgWmBasePong, wlUint(serial))
}

var seatListener = newWLListener(seatHandleCapabilities, seatHandleName)

func seatHandleCapabilities(data, seat uintptr, capabilities uint32) {
	const (
		capabilityPointer  = 1
		capabilityKeyboard = 2
		capabilityTouch    = 4
	)

	wl := &_glfw.platformWindow.wl

	if capabilities&capabilityPointer != 0 && wl.pointer == 0 {
		wl.pointer = wlConstructor(seat, wlSeatGetPointer, wlPointerInterface, wlNewID)
		wlAddListener(wl.pointer, pointerListener)
		createCursorShapeDevice()
	} else if capabilities&capabilityPointer == 0 && wl.pointer != 0 {
		if wl.cursorShapeDevice != 0 {
			wlDestroyRequest(wl.cursorShapeDevice, wpCursorShapeDeviceDestroy)
			wl.cursorShapeDevice = 0
		}
		unlockPointer()
		releaseSeatDevice(wl.pointer, wlPointerRelease)
		wl.pointer = 0
		if window := wl.pointerFocus; window != nil {
			wl.pointerFocus = nil
			window.platform.wl.hovered = false
			window.inputCursorEnter(false)
		}
	}

	if capabilities&capabilityKeyboard != 0 && wl.keyboard == 0 {
		wl.keyboard = wlConstructor(seat, wlSeatGetKeyboard, wlKeyboardInterface, wlNewID)
		if wlProxyGetVersion(wl.keyboard) < 4 {
			// Only version 4 and later send the repeat rate. These are the
			// values that most compositors use.
			wl.repeat.setInfo(25, 600)
		}
		wlAddListener(wl.keyboard, keyboardListener)
	} else if capabilities&capabilityKeyboard == 0 && wl.keyboard != 0 {
		releaseSeatDevice(wl.keyboard, wlKeyboardRelease)
		wl.keyboard = 0
		wl.repeat.stop()
		wl.keyboardFocus = nil
		wl.modifiers = 0
	}

	if capabilities&capabilityTouch != 0 && wl.touch == 0 {
		wl.touch = wlConstructor(seat, wlSeatGetTouch, wlTouchInterface, wlNewID)
		wlAddListener(wl.touch, touchListener)
	} else if capabilities&capabilityTouch == 0 && wl.touch != 0 {
		releaseSeatDevice(wl.touch, wlTouchRelease)
		wl.touch = 0
		endTouchPointer()
	}

	// Without a keyboard the focus follows the activated state of the
	// window, so every window has to look at its focus again.
	for _, window := range _glfw.windows {
		window.updateFocus()
	}
}

func seatHandleName(data, seat uintptr, name uintptr) {
}

// releaseSeatDevice destroys a wl_pointer or a wl_keyboard. The release
// request exists from version 3. Before that only the proxy can be
// destroyed.
func releaseSeatDevice(proxy uintptr, releaseOpcode uint32) {
	if wlProxyGetVersion(proxy) >= 3 {
		wlDestroyRequest(proxy, releaseOpcode)
		return
	}
	wlProxyDestroy(proxy)
}

// createCursorShapeDevice creates the object that sets the cursor of the
// pointer by name, once both the pointer and the manager exist.
func createCursorShapeDevice() {
	wl := &_glfw.platformWindow.wl
	if wl.cursorShapeManager == 0 || wl.pointer == 0 || wl.cursorShapeDevice != 0 {
		return
	}
	wl.cursorShapeDevice = wlConstructor(wl.cursorShapeManager, wpCursorShapeManagerGetPointer,
		wpCursorShapeDeviceInterface.addr(), wlNewID, wlObject(wl.pointer))
}

var keyboardListener = newWLListener(
	keyboardHandleKeymap,
	keyboardHandleEnter,
	keyboardHandleLeave,
	keyboardHandleKey,
	keyboardHandleModifiers,
	keyboardHandleRepeatInfo,
)

func keyboardHandleKeymap(data, keyboard uintptr, format uint32, fd int32, size uint32) {
	const formatXkbV1 = 1

	wl := &_glfw.platformWindow.wl

	// The file descriptor belongs to the client, so it must be closed in
	// every case.
	defer func() {
		_ = unix.Close(int(fd))
	}()
	if format != formatXkbV1 {
		return
	}

	// The key that repeats may mean something else in the new keymap.
	wl.repeat.stop()
	setKeymapFromFd(int(fd), int(size))
}

func keyboardHandleEnter(data, keyboard uintptr, serial uint32, surface uintptr, keys uintptr) {
	wl := &_glfw.platformWindow.wl
	wl.inputSerial = serial
	window := wl.windowsBySurface[surface]
	if window == nil {
		return
	}
	wl.keyboardFocus = window
	window.updateFocus()
}

func keyboardHandleLeave(data, keyboard uintptr, serial uint32, surface uintptr) {
	wl := &_glfw.platformWindow.wl
	wl.repeat.stop()
	window := wl.keyboardFocus
	if window == nil {
		return
	}
	wl.keyboardFocus = nil
	window.updateFocus()
}

func keyboardHandleKey(data, keyboard uintptr, serial uint32, timestamp uint32, code uint32, state uint32) {
	const (
		stateReleased = 0
		statePressed  = 1
	)

	wl := &_glfw.platformWindow.wl
	wl.inputSerial = serial
	window := wl.keyboardFocus
	if window == nil {
		return
	}

	scancode := int(code)
	key := translateKeyWayland(scancode)

	switch state {
	case statePressed:
		// A new key takes over the repeat. A key that does not repeat,
		// such as a modifier, leaves the repeat of the held key alone.
		if keyRepeats(scancode) {
			wl.repeat.start(scancode, time.Now())
		}
		window.inputKey(key, scancode, Press, wl.modifiers)
		window.inputTextWayland(scancode)
	case stateReleased:
		wl.repeat.release(scancode)
		window.inputKey(key, scancode, Release, wl.modifiers)
	}
}

func keyboardHandleModifiers(data, keyboard uintptr, serial uint32, depressed uint32, latched uint32, locked uint32, group uint32) {
	_glfw.platformWindow.wl.modifiers = updateModifiers(depressed, latched, locked, group)
}

func keyboardHandleRepeatInfo(data, keyboard uintptr, rate int32, delay int32) {
	_glfw.platformWindow.wl.repeat.setInfo(rate, delay)
}

var pointerListener = newWLListener(
	pointerHandleEnter,
	pointerHandleLeave,
	pointerHandleMotion,
	pointerHandleButton,
	pointerHandleAxis,
	pointerHandleFrame,
	pointerHandleAxisSource,
	pointerHandleAxisStop,
	pointerHandleAxisDiscrete,
)

func pointerHandleEnter(data, pointer uintptr, serial uint32, surface uintptr, sx, sy int32) {
	wl := &_glfw.platformWindow.wl
	window := wl.windowsBySurface[surface]
	if window == nil {
		// The surface may be an edge of the plain decorations. It may also
		// belong to libdecor, which handles the pointer on its surfaces by
		// itself.
		decorationPointerEnter(serial, surface, sx, sy)
		return
	}

	wl.pointerEnterSerial = serial
	wl.pointerFocus = window
	window.platform.wl.hovered = true

	// The compositor leaves the cursor undefined when the pointer enters a
	// surface, so the client must set it each time.
	window.applyCursor()

	window.inputCursorEnter(true)
	window.inputPointerPos(sx, sy)
}

func pointerHandleLeave(data, pointer uintptr, serial uint32, surface uintptr) {
	wl := &_glfw.platformWindow.wl
	wl.decorationFocus = nil
	wl.decorationEdge = wlDecorationEdgeNone
	window := wl.pointerFocus
	if window == nil {
		return
	}
	wl.pointerFocus = nil
	window.platform.wl.hovered = false
	window.inputCursorEnter(false)
}

func pointerHandleMotion(data, pointer uintptr, time uint32, sx, sy int32) {
	window := _glfw.platformWindow.wl.pointerFocus
	if window == nil {
		decorationPointerMotion(sx, sy)
		return
	}
	if window.cursorMode == CursorDisabled {
		// The position of a disabled cursor only follows the relative
		// motion.
		return
	}
	window.inputPointerPos(sx, sy)
}

func pointerHandleButton(data, pointer uintptr, serial uint32, time uint32, button uint32, state uint32) {
	const statePressed = 1

	wl := &_glfw.platformWindow.wl
	wl.inputSerial = serial
	window := wl.pointerFocus
	if window == nil {
		decorationPointerButton(serial, button, state == statePressed)
		return
	}

	// The button codes of Linux and the buttons of GLFW have the same
	// order: left, right, middle, and then the extra buttons.
	if button < linuxBtnLeft || button-linuxBtnLeft > uint32(MouseButtonLast) {
		return
	}
	action := Release
	if state == statePressed {
		action = Press
	}
	window.inputMouseClick(MouseButton(button-linuxBtnLeft), action, wl.modifiers)
}

func pointerHandleAxis(data, pointer uintptr, time uint32, axis uint32, value int32) {
	const (
		axisVerticalScroll   = 0
		axisHorizontalScroll = 1
	)

	window := _glfw.platformWindow.wl.pointerFocus
	if window == nil {
		return
	}

	// One step of a mouse wheel is a value of 10. The sign is the opposite
	// of the GLFW convention.
	offset := -wlFixedToFloat(value) / 10
	switch axis {
	case axisHorizontalScroll:
		window.inputScroll(offset, 0)
	case axisVerticalScroll:
		window.inputScroll(0, offset)
	}
}

func pointerHandleFrame(data, pointer uintptr) {
}

func pointerHandleAxisSource(data, pointer uintptr, source uint32) {
}

func pointerHandleAxisStop(data, pointer uintptr, time uint32, axis uint32) {
}

func pointerHandleAxisDiscrete(data, pointer uintptr, axis uint32, discrete int32) {
}

func platformInitWayland() error {
	wl := &_glfw.platformWindow.wl

	if err := loadWaylandLibraries(); err != nil {
		return err
	}
	initWaylandProtocols()

	wl.display = wlDisplayConnect(0)
	if wl.display == 0 {
		return fmt.Errorf("glfw: wayland: failed to connect to the display: %w", APIUnavailable)
	}

	wl.windowsBySurface = map[uintptr]*Window{}
	createKeyTablesWayland()
	initXkb()

	if err := unix.Pipe2(wl.emptyEventPipe[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		return fmt.Errorf("glfw: wayland: failed to create the empty event pipe: %v: %w", err, PlatformError)
	}

	// The display is a proxy of version 0, and the registry inherits that
	// version, as in the code that wayland-scanner generates.
	wl.registry = wlMarshal(wl.display, wlDisplayGetRegistry, wlRegistryInterface, 0, 0, []wlArgument{wlNewID})
	if wl.registry == 0 {
		return fmt.Errorf("glfw: wayland: failed to get the registry: %w", PlatformError)
	}
	wlAddListener(wl.registry, registryListener)

	// The first roundtrip receives the globals. The second one receives the
	// first events of the objects that the first one has bound, which
	// includes the seat capabilities and the outputs. The third one receives
	// the events of the objects that the second one has created.
	for range 3 {
		if wlDisplayRoundtrip(wl.display) < 0 {
			return fmt.Errorf("glfw: wayland: failed to talk to the compositor: %w", PlatformError)
		}
	}

	if wl.compositor == 0 {
		return fmt.Errorf("glfw: wayland: the compositor has no wl_compositor: %w", APIUnavailable)
	}
	if wl.wmBase == 0 {
		return fmt.Errorf("glfw: wayland: the compositor has no xdg_wm_base: %w", APIUnavailable)
	}

	// A compositor without an output, or a system on which EGL does not work on Wayland, cannot
	// show a window. Both are found here, where the caller can still choose X11, and not when
	// the first window is created.
	if len(wl.outputs) == 0 {
		return fmt.Errorf("glfw: wayland: the compositor has no output: %w", APIUnavailable)
	}
	if err := initEGL(); err != nil {
		return err
	}

	initDecorations()

	return nil
}

func platformTerminateWayland() error {
	wl := &_glfw.platformWindow.wl

	terminateEGL()

	if wl.display == 0 {
		return nil
	}

	for _, monitor := range wl.outputs {
		monitor.destroyOutput()
	}
	wl.outputs = nil

	if wl.cursorShapeDevice != 0 {
		wlDestroyRequest(wl.cursorShapeDevice, wpCursorShapeDeviceDestroy)
	}
	if wl.cursorShapeManager != 0 {
		wlDestroyRequest(wl.cursorShapeManager, wpCursorShapeManagerDestroy)
	}
	if wl.pointer != 0 {
		releaseSeatDevice(wl.pointer, wlPointerRelease)
	}
	if wl.keyboard != 0 {
		releaseSeatDevice(wl.keyboard, wlKeyboardRelease)
	}
	if wl.touch != 0 {
		releaseSeatDevice(wl.touch, wlTouchRelease)
	}
	if wl.seat != 0 {
		if wlProxyGetVersion(wl.seat) >= 5 {
			wlDestroyRequest(wl.seat, wlSeatRelease)
		} else {
			wlProxyDestroy(wl.seat)
		}
	}
	terminateTextInput()
	terminateCursors()
	terminateLibdecor()
	terminateClipboard()
	if wl.decorationManager != 0 {
		wlDestroyRequest(wl.decorationManager, zxdgDecorationManagerDestroy)
	}
	if wl.singlePixelManager != 0 {
		wlDestroyRequest(wl.singlePixelManager, wpSinglePixelBufferManagerDestroy)
	}
	if wl.shm != 0 {
		wlProxyDestroy(wl.shm)
	}
	if wl.subcompositor != 0 {
		wlDestroyRequest(wl.subcompositor, wlSubcompositorDestroy)
	}
	if wl.xdgOutputManager != 0 {
		wlDestroyRequest(wl.xdgOutputManager, zxdgOutputManagerDestroy)
	}
	if wl.fractionalScaleManager != 0 {
		wlDestroyRequest(wl.fractionalScaleManager, wpFractionalScaleManagerDestroy)
	}
	if wl.viewporter != 0 {
		wlDestroyRequest(wl.viewporter, wpViewporterDestroy)
	}
	if wl.commitTimingManager != 0 {
		wlDestroyRequest(wl.commitTimingManager, wpCommitTimingManagerDestroy)
	}
	if wl.wmBase != 0 {
		wlDestroyRequest(wl.wmBase, xdgWmBaseDestroy)
	}
	if wl.compositor != 0 {
		wlProxyDestroy(wl.compositor)
	}
	if wl.registry != 0 {
		wlProxyDestroy(wl.registry)
	}

	terminateXkb()

	wlDisplayFlush(wl.display)
	wlDisplayDisconnect(wl.display)
	wl.display = 0

	if wl.emptyEventPipe[0] != 0 || wl.emptyEventPipe[1] != 0 {
		_ = unix.Close(wl.emptyEventPipe[0])
		_ = unix.Close(wl.emptyEventPipe[1])
		wl.emptyEventPipe = [2]int{}
	}

	return nil
}
