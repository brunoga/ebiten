// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

import (
	"time"

	"golang.org/x/sys/unix"
)

// This file is the input part of the Wayland platform, after wl_init.c of
// GLFW 3.4: the seat with its pointer and keyboard.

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
		wl.decorationFocus = nil
		wl.decorationEdge = wlDecorationEdgeNone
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

// releaseSeatDevice destroys a wl_pointer, a wl_keyboard or a wl_touch. The
// release request exists from version 3. Before that only the proxy can be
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
	resetCompose()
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
	resetCompose()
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

// wlScroll collects the scroll events of one wl_pointer frame.
type wlScroll struct {
	// The amounts of the axis events in surface coordinates, which are
	// device-independent pixels.
	value [2]float64
	// The wheel steps of the axis_discrete events.
	discrete [2]int32
	// The source of the scrolling, and whether the frame has said it.
	source    uint32
	hasSource bool
	// Whether an axis event has arrived.
	changed bool
}

const (
	wlAxisVerticalScroll   = 0
	wlAxisHorizontalScroll = 1

	wlAxisSourceWheel      = 0
	wlAxisSourceFinger     = 1
	wlAxisSourceContinuous = 2
)

// wlAxisValuePerStep is the amount of an axis event for one step of a
// wheel without an axis_discrete event. Most compositors send 10, and
// wlroots sends 15.
const wlAxisValuePerStep = 10

func pointerHandleAxis(data, pointer uintptr, time uint32, axis uint32, value int32) {
	wl := &_glfw.platformWindow.wl
	if axis > wlAxisHorizontalScroll {
		return
	}
	wl.scroll.value[axis] += wlFixedToFloat(value)
	wl.scroll.changed = true
	// Before version 5 there are no frame events.
	if wlProxyGetVersion(pointer) < 5 {
		flushScroll()
	}
}

func pointerHandleFrame(data, pointer uintptr) {
	flushScroll()
}

func pointerHandleAxisSource(data, pointer uintptr, source uint32) {
	wl := &_glfw.platformWindow.wl
	wl.scroll.source = source
	wl.scroll.hasSource = true
}

func pointerHandleAxisStop(data, pointer uintptr, time uint32, axis uint32) {
}

func pointerHandleAxisDiscrete(data, pointer uintptr, axis uint32, discrete int32) {
	wl := &_glfw.platformWindow.wl
	if axis > wlAxisHorizontalScroll {
		return
	}
	wl.scroll.discrete[axis] += discrete
}

// flushScroll reports the scrolling of a frame. The signs of Wayland are the
// opposite of the GLFW convention.
//
// A wheel with steps is reported in notches. A touchpad and other devices
// without steps are reported in pixels.
func flushScroll() {
	wl := &_glfw.platformWindow.wl
	sc := wl.scroll
	wl.scroll = wlScroll{}
	window := wl.pointerFocus
	if window == nil || !sc.changed {
		return
	}

	x := -sc.value[wlAxisHorizontalScroll]
	y := -sc.value[wlAxisVerticalScroll]
	if sc.discrete != [2]int32{} {
		dx := -float64(sc.discrete[wlAxisHorizontalScroll])
		dy := -float64(sc.discrete[wlAxisVerticalScroll])
		window.inputScroll(dx, dy, dx, dy, ScrollUnitNotch)
		return
	}
	if sc.hasSource && (sc.source == wlAxisSourceFinger || sc.source == wlAxisSourceContinuous) {
		window.inputScroll(x/wlAxisValuePerStep, y/wlAxisValuePerStep, x, y, ScrollUnitPixel)
		return
	}
	window.inputScroll(x/wlAxisValuePerStep, y/wlAxisValuePerStep, x/wlAxisValuePerStep, y/wlAxisValuePerStep, ScrollUnitNotch)
}
