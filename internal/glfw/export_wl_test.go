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
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// KeyRepeat gives the tests access to keyRepeat.
type KeyRepeat struct {
	r keyRepeat
}

func (k *KeyRepeat) SetInfo(rate, delay int32)       { k.r.setInfo(rate, delay) }
func (k *KeyRepeat) Start(scancode int, t time.Time) { k.r.start(scancode, t) }
func (k *KeyRepeat) Stop()                           { k.r.stop() }
func (k *KeyRepeat) Release(scancode int)            { k.r.release(scancode) }
func (k *KeyRepeat) Take(t time.Time) int            { return k.r.take(t) }
func (k *KeyRepeat) Scancode() int                   { return k.r.scancode }
func (k *KeyRepeat) Wait(t time.Time) (time.Duration, bool) {
	return k.r.wait(t)
}

const (
	KeyRepeatMaxBurst = keyRepeatMaxBurst
	XkbModInvalid     = xkbModInvalid
)

// ModifiersFromMask calls modifiersFromMask with the given modifier
// indexes.
func ModifiersFromMask(mask uint32, control, alt, shift, super, capsLock, numLock uint32) ModifierKey {
	return modifiersFromMask(mask, modifierIndexes{
		control:  control,
		alt:      alt,
		shift:    shift,
		super:    super,
		capsLock: capsLock,
		numLock:  numLock,
	})
}

// UpdateModifiers calls updateModifiers.
func UpdateModifiers(depressed, latched, locked, group uint32) ModifierKey {
	return updateModifiers(depressed, latched, locked, group)
}

// XkbRuleNames mirrors struct xkb_rule_names.
type xkbRuleNames struct {
	rules, model, layout, variant, options *byte
}

// StartTestKeyboard loads libxkbcommon and gives the platform the keymap of
// a layout, without a connection to a compositor. It reports false when the
// library or the layout is not installed. The caller must call
// StopTestKeyboard afterwards.
func StartTestKeyboard(layout, variant string) bool {
	_glfw.platformWindow.wl = wlLibraryState{}
	createKeyTablesWayland()
	initXkb()
	xkb := &_glfw.platformWindow.wl.xkb
	if xkb.handle == 0 {
		return false
	}

	var newFromNames func(context uintptr, names *xkbRuleNames, flags int32) uintptr
	var getAsString func(keymap uintptr, format int32) uintptr
	purego.RegisterLibFunc(&newFromNames, xkb.handle, "xkb_keymap_new_from_names")
	purego.RegisterLibFunc(&getAsString, xkb.handle, "xkb_keymap_get_as_string")

	cstring := func(s string) *byte {
		b := make([]byte, len(s)+1)
		copy(b, s)
		return &b[0]
	}
	names := &xkbRuleNames{layout: cstring(layout), variant: cstring(variant)}
	keymap := newFromNames(xkb.context, names, 0)
	if keymap == 0 {
		terminateXkb()
		return false
	}
	defer xkb.keymapUnref(keymap)

	// The text goes through setKeymap, as the text from a compositor does.
	// The few kilobytes that the library allocates for it are not freed.
	text := getAsString(keymap, xkbKeymapFormatTextV1)
	if text == 0 {
		terminateXkb()
		return false
	}
	var n int
	for *(*byte)(unsafe.Pointer(text + uintptr(n))) != 0 {
		n++
	}
	if !setKeymap(unsafe.Slice((*byte)(unsafe.Pointer(text)), n+1)) {
		terminateXkb()
		return false
	}
	return true
}

// StopTestKeyboard frees what StartTestKeyboard has created.
func StopTestKeyboard() {
	terminateXkb()
	_glfw.platformWindow.wl = wlLibraryState{}
}

// StartTestKeyboardWithoutXkb prepares the platform as it is when
// libxkbcommon is missing.
func StartTestKeyboardWithoutXkb() {
	_glfw.platformWindow.wl = wlLibraryState{}
	createKeyTablesWayland()
}

// HasCompose reports whether the locale has a compose table.
func HasCompose() bool {
	return _glfw.platformWindow.wl.xkb.composeState != 0
}

// ModIndex returns the index of a modifier in the keymap.
func ModIndex(name string) uint32 {
	xkb := &_glfw.platformWindow.wl.xkb
	return xkb.keymapModGetIndex(xkb.keymap, name)
}

func TextForKey(scancode int) (rune, bool) { return textForKey(scancode) }
func KeyRepeats(scancode int) bool         { return keyRepeats(scancode) }
func TranslateKey(scancode int) Key        { return translateKeyWayland(scancode) }

func ScancodeName(scancode int) (string, error) {
	return platformGetScancodeNameWayland(scancode)
}

func KeyScancode(key Key) int { return platformGetKeyScancodeWayland(key) }

const (
	DecorationEdgeTop    = int(wlDecorationEdgeTop)
	DecorationEdgeLeft   = int(wlDecorationEdgeLeft)
	DecorationEdgeRight  = int(wlDecorationEdgeRight)
	DecorationEdgeBottom = int(wlDecorationEdgeBottom)

	CursorShapeDefault = wlCursorShapeDefault
)

// DecorationAction calls decorationAction.
func DecorationAction(edge int, x, y float64, contentWidth int, resizable bool) (resizeEdge uint32, shape uint32) {
	return decorationAction(wlDecorationEdge(edge), x, y, contentWidth, resizable)
}

// ScaledPosition calls scaledPosition.
func ScaledPosition(x, y int, scale uint32) (int, int) {
	return scaledPosition(x, y, scale)
}

// MonitorInfo describes a monitor of the Wayland platform for the tests.
type MonitorInfo struct {
	Name              string
	X, Y              int
	Width, Height     int
	RefreshRate       int
	Scale             float32
	WidthMM, HeightMM int
}

// WaylandMonitors connects to the compositor without opening a window and
// returns its monitors. It returns an error when there is no compositor.
func WaylandMonitors() ([]MonitorInfo, error) {
	if err := Init(); err != nil {
		return nil, err
	}
	defer func() {
		_ = Terminate()
	}()

	var infos []MonitorInfo
	for _, m := range _glfw.monitors {
		x, y, _ := m.platformGetMonitorPos()
		mode := m.platformGetVideoMode()
		scale, _, _ := m.platformGetMonitorContentScale()
		infos = append(infos, MonitorInfo{
			Name:        m.name,
			X:           x,
			Y:           y,
			Width:       mode.Width,
			Height:      mode.Height,
			RefreshRate: mode.RefreshRate,
			Scale:       scale,
			WidthMM:     m.platform.wl.widthMM,
			HeightMM:    m.platform.wl.heightMM,
		})
	}
	return infos, nil
}

// ChooseTextMimeType calls chooseTextMimeType.
func ChooseTextMimeType(offered []string) string {
	return chooseTextMimeType(offered)
}

// TouchPointer gives the tests access to touchPointer.
type TouchPointer struct {
	t touchPointer
}

func (p *TouchPointer) Down(id int32) bool   { return p.t.down(id) }
func (p *TouchPointer) Tracks(id int32) bool { return p.t.tracks(id) }
func (p *TouchPointer) Up(id int32) bool     { return p.t.up(id) }
func (p *TouchPointer) Cancel() bool         { return p.t.cancel() }
