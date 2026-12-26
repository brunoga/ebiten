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
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// This file gives the Wayland platform a keyboard that follows the layout of
// the user, through libxkbcommon.
//
// A wl_keyboard sends key codes, which name physical keys, and a keymap,
// which says what each key means in the current layout. libxkbcommon reads
// the keymap and turns key codes into key symbols and text. Without the
// library the platform still reports keys through its own table, but it
// reports no text and no key names.

// Constants from xkbcommon/xkbcommon.h and xkbcommon/xkbcommon-compose.h.
const (
	xkbLogLevelCritical    = 10
	xkbLogLevelError       = 20
	xkbKeymapFormatTextV1  = 1
	xkbStateModsEffective  = 1 << 3
	xkbModInvalid          = 0xffffffff
	xkbLayoutInvalid       = 0xffffffff
	xkbKeyNoSymbol         = 0
	xkbComposeFeedAccepted = 1
	xkbComposeComposing    = 1
	xkbComposeComposed     = 2
	xkbComposeCancelled    = 3

	// An xkb key code is the Linux key code plus 8, for historical reasons
	// of X11.
	xkbKeycodeOffset = 8
)

// xkbState is the state of libxkbcommon in the platform.
type xkbState struct {
	handle uintptr // dlopened libxkbcommon

	context      uintptr // xkb_context
	keymap       uintptr // xkb_keymap
	state        uintptr // xkb_state
	composeTable uintptr // xkb_compose_table
	composeState uintptr // xkb_compose_state

	// The indexes of the modifiers in the keymap, or xkbModInvalid for a
	// modifier that the keymap does not have.
	controlIndex  uint32
	altIndex      uint32
	shiftIndex    uint32
	superIndex    uint32
	capsLockIndex uint32
	numLockIndex  uint32

	contextNew            func(flags int32) uintptr
	contextSetLogLevel    func(context uintptr, level int32)
	contextUnref          func(context uintptr)
	keymapNewFromBuffer   func(context uintptr, buffer unsafe.Pointer, length uintptr, format int32, flags int32) uintptr
	keymapUnref           func(keymap uintptr)
	keymapModGetIndex     func(keymap uintptr, name string) uint32
	keymapKeyRepeats      func(keymap uintptr, key uint32) int32
	keymapKeyGetSymsLevel func(keymap uintptr, key uint32, layout uint32, level uint32, symsOut *uintptr) int32
	stateNew              func(keymap uintptr) uintptr
	stateUnref            func(state uintptr)
	stateUpdateMask       func(state uintptr, depressedMods, latchedMods, lockedMods, depressedLayout, latchedLayout, lockedLayout uint32) int32
	stateModIndexIsActive func(state uintptr, index uint32, typ int32) int32
	stateKeyGetOneSym     func(state uintptr, key uint32) uint32
	stateKeyGetLayout     func(state uintptr, key uint32) uint32

	composeTableNewFromLocale func(context uintptr, locale string, flags int32) uintptr
	composeTableUnref         func(table uintptr)
	composeStateNew           func(table uintptr, flags int32) uintptr
	composeStateUnref         func(state uintptr)
	composeStateFeed          func(state uintptr, keysym uint32) int32
	composeStateReset         func(state uintptr)
	composeStateGetStatus     func(state uintptr) int32
	composeStateGetOneSym     func(state uintptr) uint32
}

// initXkb loads libxkbcommon. The platform has no keyboard without it, so
// a missing library is an error, which lets the program fall back to X11,
// as GLFW does.
func initXkb() error {
	xkb := &_glfw.platformWindow.wl.xkb

	var handle uintptr
	for _, name := range []string{"libxkbcommon.so.0", "libxkbcommon.so"} {
		h, err := purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err == nil {
			handle = h
			break
		}
	}
	if handle == 0 {
		return fmt.Errorf("%w: wayland: failed to load libxkbcommon", ErrPlatformUnavailable)
	}

	complete := true
	register := func(fptr any, name string) {
		sym, err := purego.Dlsym(handle, name)
		if err != nil || sym == 0 {
			complete = false
			return
		}
		purego.RegisterFunc(fptr, sym)
	}
	register(&xkb.contextNew, "xkb_context_new")
	register(&xkb.contextUnref, "xkb_context_unref")
	register(&xkb.contextSetLogLevel, "xkb_context_set_log_level")
	register(&xkb.keymapNewFromBuffer, "xkb_keymap_new_from_buffer")
	register(&xkb.keymapUnref, "xkb_keymap_unref")
	register(&xkb.keymapModGetIndex, "xkb_keymap_mod_get_index")
	register(&xkb.keymapKeyRepeats, "xkb_keymap_key_repeats")
	register(&xkb.keymapKeyGetSymsLevel, "xkb_keymap_key_get_syms_by_level")
	register(&xkb.stateNew, "xkb_state_new")
	register(&xkb.stateUnref, "xkb_state_unref")
	register(&xkb.stateUpdateMask, "xkb_state_update_mask")
	register(&xkb.stateModIndexIsActive, "xkb_state_mod_index_is_active")
	register(&xkb.stateKeyGetOneSym, "xkb_state_key_get_one_sym")
	register(&xkb.stateKeyGetLayout, "xkb_state_key_get_layout")
	register(&xkb.composeTableNewFromLocale, "xkb_compose_table_new_from_locale")
	register(&xkb.composeTableUnref, "xkb_compose_table_unref")
	register(&xkb.composeStateNew, "xkb_compose_state_new")
	register(&xkb.composeStateUnref, "xkb_compose_state_unref")
	register(&xkb.composeStateFeed, "xkb_compose_state_feed")
	register(&xkb.composeStateReset, "xkb_compose_state_reset")
	register(&xkb.composeStateGetStatus, "xkb_compose_state_get_status")
	register(&xkb.composeStateGetOneSym, "xkb_compose_state_get_one_sym")
	if !complete {
		_ = purego.Dlclose(handle)
		return fmt.Errorf("%w: wayland: libxkbcommon lacks required entry points", ErrPlatformUnavailable)
	}

	xkb.context = xkb.contextNew(0)
	if xkb.context == 0 {
		_ = purego.Dlclose(handle)
		return fmt.Errorf("%w: wayland: failed to create the xkb context", ErrPlatform)
	}
	xkb.handle = handle

	// The compose table holds the sequences of dead keys and of the compose
	// key for the locale. A locale without a table only loses those
	// sequences.
	// The library prints an error when the locale has no table. That is
	// not an error for the platform, so the library is quiet meanwhile.
	xkb.contextSetLogLevel(xkb.context, xkbLogLevelCritical)
	xkb.composeTable = xkb.composeTableNewFromLocale(xkb.context, composeLocale(), 0)
	xkb.contextSetLogLevel(xkb.context, xkbLogLevelError)
	if xkb.composeTable != 0 {
		xkb.composeState = xkb.composeStateNew(xkb.composeTable, 0)
	}
	return nil
}

// composeLocale returns the locale of the user for text, as setlocale would
// find it in the environment.
func composeLocale() string {
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if locale := os.Getenv(name); locale != "" {
			return locale
		}
	}
	return "C"
}

// terminateXkb frees everything that initXkb and setKeymap have created.
func terminateXkb() {
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.handle == 0 {
		return
	}
	if xkb.composeState != 0 {
		xkb.composeStateUnref(xkb.composeState)
	}
	if xkb.composeTable != 0 {
		xkb.composeTableUnref(xkb.composeTable)
	}
	if xkb.state != 0 {
		xkb.stateUnref(xkb.state)
	}
	if xkb.keymap != 0 {
		xkb.keymapUnref(xkb.keymap)
	}
	if xkb.context != 0 {
		xkb.contextUnref(xkb.context)
	}
	_ = purego.Dlclose(xkb.handle)
	*xkb = xkbState{}
}

// setKeymapFromFd reads the keymap that a wl_keyboard keymap event carries.
// It does not close the file descriptor.
func setKeymapFromFd(fd int, size int) {
	if _glfw.platformWindow.wl.xkb.handle == 0 || size <= 0 {
		return
	}
	// From version 7 of wl_seat the file must be mapped privately. A
	// private mapping also works with the older versions.
	text, err := unix.Mmap(fd, 0, size, unix.PROT_READ, unix.MAP_PRIVATE)
	if err != nil {
		return
	}
	defer func() {
		_ = unix.Munmap(text)
	}()
	setKeymap(text)
}

// setKeymap compiles the text of a keymap and makes it the keymap of the
// keyboard. It reports whether the text was a valid keymap. The old keymap
// stays when the new one is not valid.
func setKeymap(text []byte) bool {
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.handle == 0 {
		return false
	}

	// The compositor ends the text with a NUL byte, which is not a part of
	// the keymap.
	for len(text) > 0 && text[len(text)-1] == 0 {
		text = text[:len(text)-1]
	}
	if len(text) == 0 {
		return false
	}

	keymap := xkb.keymapNewFromBuffer(xkb.context, unsafe.Pointer(&text[0]), uintptr(len(text)), xkbKeymapFormatTextV1, 0)
	if keymap == 0 {
		return false
	}
	state := xkb.stateNew(keymap)
	if state == 0 {
		xkb.keymapUnref(keymap)
		return false
	}

	if xkb.state != 0 {
		xkb.stateUnref(xkb.state)
	}
	if xkb.keymap != 0 {
		xkb.keymapUnref(xkb.keymap)
	}
	xkb.keymap = keymap
	xkb.state = state

	xkb.controlIndex = xkb.keymapModGetIndex(keymap, "Control")
	xkb.altIndex = xkb.keymapModGetIndex(keymap, "Mod1")
	xkb.shiftIndex = xkb.keymapModGetIndex(keymap, "Shift")
	xkb.superIndex = xkb.keymapModGetIndex(keymap, "Mod4")
	xkb.capsLockIndex = xkb.keymapModGetIndex(keymap, "Lock")
	xkb.numLockIndex = xkb.keymapModGetIndex(keymap, "Mod2")
	return true
}

// modifierIndexes holds the positions of the modifiers in a keymap.
type modifierIndexes struct {
	control, alt, shift, super, capsLock, numLock uint32
}

// modifiersFromMask converts a mask of active xkb modifiers to GLFW modifier
// bits. A modifier that the keymap does not have, or whose index does not
// fit in the mask, is not active.
func modifiersFromMask(mask uint32, indexes modifierIndexes) ModifierKey {
	active := func(index uint32) bool {
		return index < 32 && mask&(1<<index) != 0
	}

	var mods ModifierKey
	if active(indexes.control) {
		mods |= ModControl
	}
	if active(indexes.alt) {
		mods |= ModAlt
	}
	if active(indexes.shift) {
		mods |= ModShift
	}
	if active(indexes.super) {
		mods |= ModSuper
	}
	if active(indexes.capsLock) {
		mods |= ModCapsLock
	}
	if active(indexes.numLock) {
		mods |= ModNumLock
	}
	return mods
}

// coreModifierIndexes is the order of the eight core modifiers of X11. Every
// keymap that xkeyboard-config builds starts with them, so the platform
// assumes this order when it cannot read the keymap.
var coreModifierIndexes = modifierIndexes{
	shift:    0,
	capsLock: 1,
	control:  2,
	alt:      3,
	numLock:  4,
	super:    6,
}

// updateModifiers handles the masks of a wl_keyboard modifiers event and
// returns the GLFW modifier bits.
func updateModifiers(depressed, latched, locked, group uint32) ModifierKey {
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.state == 0 {
		return modifiersFromMask(depressed|latched|locked, coreModifierIndexes)
	}

	xkb.stateUpdateMask(xkb.state, depressed, latched, locked, 0, 0, group)

	// The state resolves the modifiers, which also covers the virtual
	// modifiers that a keymap maps to the real ones.
	var mask uint32
	indexes := modifierIndexes{
		control:  xkb.controlIndex,
		alt:      xkb.altIndex,
		shift:    xkb.shiftIndex,
		super:    xkb.superIndex,
		capsLock: xkb.capsLockIndex,
		numLock:  xkb.numLockIndex,
	}
	for _, index := range []uint32{indexes.control, indexes.alt, indexes.shift, indexes.super, indexes.capsLock, indexes.numLock} {
		if index < 32 && xkb.stateModIndexIsActive(xkb.state, index, xkbStateModsEffective) == 1 {
			mask |= 1 << index
		}
	}
	return modifiersFromMask(mask, indexes)
}

// composeSymbol passes a key symbol through the compose state. It returns
// the symbol that the key press produces, which is no symbol while a
// sequence is still open.
func composeSymbol(keysym uint32) uint32 {
	xkb := &_glfw.platformWindow.wl.xkb
	if keysym == xkbKeyNoSymbol || xkb.composeState == 0 {
		return keysym
	}
	if xkb.composeStateFeed(xkb.composeState, keysym) != xkbComposeFeedAccepted {
		return keysym
	}
	switch xkb.composeStateGetStatus(xkb.composeState) {
	case xkbComposeComposed:
		return xkb.composeStateGetOneSym(xkb.composeState)
	case xkbComposeComposing, xkbComposeCancelled:
		return xkbKeyNoSymbol
	default:
		return keysym
	}
}

// textForKey returns the code point that a press of the key produces in the
// current state of the keyboard. ok is false when the press produces no
// text.
func textForKey(scancode int) (codepoint rune, ok bool) {
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.state == 0 {
		return 0, false
	}
	keysym := xkb.stateKeyGetOneSym(xkb.state, uint32(scancode)+xkbKeycodeOffset)
	keysym = composeSymbol(keysym)
	if keysym == xkbKeyNoSymbol {
		return 0, false
	}
	return keySym2Unicode(keysym)
}

// inputTextWayland reports the text of a key press to the shared core. Text that
// is typed with Control or Alt held is a shortcut, so only the callback
// that also receives the modifiers gets it.
func (w *Window) inputTextWayland(scancode int) {
	codepoint, ok := textForKey(scancode)
	if !ok {
		return
	}
	mods := _glfw.platformWindow.wl.modifiers
	plain := mods&(ModControl|ModAlt) == 0
	w.inputChar(codepoint, mods, plain)
	// The text callback gets the text of the keys as well as the text of
	// the input method, as on X11.
	w.inputText(string(codepoint), plain)
}

// keyRepeats reports whether a key repeats while it is held. Without a
// keymap every key repeats except the modifiers and the lock keys.
func keyRepeats(scancode int) bool {
	wl := &_glfw.platformWindow.wl
	if wl.xkb.keymap != 0 {
		return wl.xkb.keymapKeyRepeats(wl.xkb.keymap, uint32(scancode)+xkbKeycodeOffset) == 1
	}

	if scancode < 0 || scancode >= len(wl.keycodes) {
		return false
	}
	switch wl.keycodes[scancode] {
	case KeyLeftShift, KeyRightShift, KeyLeftControl, KeyRightControl,
		KeyLeftAlt, KeyRightAlt, KeyLeftSuper, KeyRightSuper,
		KeyCapsLock, KeyNumLock, KeyScrollLock, KeyUnknown:
		return false
	}
	return true
}

// scancodeName returns the text on the key in the current layout, without
// modifiers, or an empty string when the key has no printable name.
func scancodeName(scancode int) string {
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.state == 0 {
		return ""
	}

	keycode := uint32(scancode) + xkbKeycodeOffset
	layout := xkb.stateKeyGetLayout(xkb.state, keycode)
	if layout == xkbLayoutInvalid {
		return ""
	}

	// The library returns a pointer into the keymap, which stays valid
	// while the keymap exists.
	var syms uintptr
	if xkb.keymapKeyGetSymsLevel(xkb.keymap, keycode, layout, 0, &syms) < 1 || syms == 0 {
		return ""
	}
	codepoint, ok := keySym2Unicode(*(*uint32)(unsafe.Pointer(syms)))
	if !ok || !utf8.ValidRune(codepoint) {
		return ""
	}
	return string(codepoint)
}

// keyRepeat decides when a held key repeats. Wayland leaves the repeat to
// the client. The compositor only says how fast keys repeat and how long
// the first repeat waits.
type keyRepeat struct {
	// The time between two repeats. Zero means that keys do not repeat.
	interval time.Duration
	// The time between the press and the first repeat.
	delay time.Duration

	active   bool
	scancode int
	// The time of the next repeat.
	next time.Time
}

// keyRepeatMaxBurst is the largest number of repeats that are reported at
// once. A program that did not process events for a while gets this many
// repeats, and not one for each interval that it missed.
const keyRepeatMaxBurst = 3

// setInfo takes the values of a wl_keyboard repeat_info event: the rate in
// repeats per second and the delay in milliseconds. A rate of zero turns
// the repeat off.
func (r *keyRepeat) setInfo(rate, delay int32) {
	r.interval = 0
	if rate > 0 {
		r.interval = time.Second / time.Duration(rate)
	}
	r.delay = time.Duration(max(delay, 0)) * time.Millisecond
	if r.interval == 0 {
		r.stop()
	}
}

// start begins to repeat a key that was pressed at the given time. It
// replaces a key that repeats already.
func (r *keyRepeat) start(scancode int, now time.Time) {
	if r.interval == 0 {
		return
	}
	r.active = true
	r.scancode = scancode
	r.next = now.Add(r.delay)
}

// stop ends the repeat.
func (r *keyRepeat) stop() {
	r.active = false
}

// release ends the repeat when the released key is the one that repeats.
func (r *keyRepeat) release(scancode int) {
	if r.active && r.scancode == scancode {
		r.active = false
	}
}

// wait returns how long it is until the next repeat. ok is false when no
// key repeats.
func (r *keyRepeat) wait(now time.Time) (d time.Duration, ok bool) {
	if !r.active {
		return 0, false
	}
	return max(r.next.Sub(now), 0), true
}

// take returns the number of repeats that are due at the given time, and
// schedules the next one.
func (r *keyRepeat) take(now time.Time) int {
	if !r.active || now.Before(r.next) {
		return 0
	}
	n := 1 + int(now.Sub(r.next)/r.interval)
	if n > keyRepeatMaxBurst {
		r.next = now.Add(r.interval)
		return keyRepeatMaxBurst
	}
	r.next = r.next.Add(time.Duration(n) * r.interval)
	return n
}

// fireKeyRepeats reports the repeats that are due to the window that has
// the keyboard.
func fireKeyRepeats() {
	wl := &_glfw.platformWindow.wl

	n := wl.repeat.take(time.Now())
	if n == 0 {
		return
	}
	window := wl.keyboardFocus
	if window == nil {
		wl.repeat.stop()
		return
	}

	scancode := wl.repeat.scancode
	key := translateKeyWayland(scancode)
	for range n {
		// The shared core turns the press of a key that is already down
		// into a repeat. It does not track an unknown key, so the platform
		// names the action itself.
		if key == KeyUnknown {
			window.inputKey(key, scancode, Repeat, wl.modifiers)
		} else {
			window.inputKey(key, scancode, Press, wl.modifiers)
		}
		window.inputTextWayland(scancode)

		// A callback may have ended the repeat.
		if !wl.repeat.active || wl.keyboardFocus != window {
			return
		}
	}
}

// translateKeyWayland returns the GLFW key of a Linux key code.
func translateKeyWayland(scancode int) Key {
	wl := &_glfw.platformWindow.wl
	if scancode < 0 || scancode >= len(wl.keycodes) {
		return KeyUnknown
	}
	return wl.keycodes[scancode]
}

// resetCompose drops a dead key or a compose sequence that has started, so
// that it does not combine with a key that is typed later, maybe in another
// window.
func resetCompose() {
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.composeState != 0 {
		xkb.composeStateReset(xkb.composeState)
	}
}
