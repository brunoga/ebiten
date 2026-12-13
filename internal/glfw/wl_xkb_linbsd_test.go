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

package glfw_test

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

// Linux key codes that the tests press.
const (
	keyCodeQ          = 16
	keyCodeA          = 30
	keyCodeApostrophe = 40
	keyCodeLeftShift  = 42
	keyCodeLeftCtrl   = 29
	keyCodeCapsLock   = 58
	keyCodeF1         = 59
	keyCodeUp         = 103
)

func TestKeyRepeatTiming(t *testing.T) {
	var r glfw.KeyRepeat
	t0 := time.Unix(1000, 0)

	// Without repeat information no key repeats.
	r.Start(keyCodeA, t0)
	if _, ok := r.Wait(t0); ok {
		t.Fatal("a key repeats before the compositor has given a rate")
	}

	// 25 repeats per second after 600 ms.
	r.SetInfo(25, 600)
	r.Start(keyCodeA, t0)
	if d, ok := r.Wait(t0); !ok || d != 600*time.Millisecond {
		t.Errorf("Wait at the press = %v, %v, want 600ms, true", d, ok)
	}
	if n := r.Take(t0.Add(599 * time.Millisecond)); n != 0 {
		t.Errorf("Take before the delay = %d, want 0", n)
	}
	if n := r.Take(t0.Add(600 * time.Millisecond)); n != 1 {
		t.Errorf("Take at the delay = %d, want 1", n)
	}
	if d, ok := r.Wait(t0.Add(600 * time.Millisecond)); !ok || d != 40*time.Millisecond {
		t.Errorf("Wait after the first repeat = %v, %v, want 40ms, true", d, ok)
	}
	if n := r.Take(t0.Add(639 * time.Millisecond)); n != 0 {
		t.Errorf("Take before the second repeat = %d, want 0", n)
	}
	// Two intervals have passed, so two repeats are due.
	if n := r.Take(t0.Add(685 * time.Millisecond)); n != 2 {
		t.Errorf("Take after two intervals = %d, want 2", n)
	}
	// The schedule keeps its phase: the next repeat is at 720 ms.
	if d, _ := r.Wait(t0.Add(685 * time.Millisecond)); d != 35*time.Millisecond {
		t.Errorf("Wait after a late Take = %v, want 35ms", d)
	}
	// A time that is past the next repeat gives no negative wait.
	if d, _ := r.Wait(t0.Add(time.Second)); d != 0 {
		t.Errorf("Wait past the next repeat = %v, want 0", d)
	}
}

func TestKeyRepeatBurst(t *testing.T) {
	var r glfw.KeyRepeat
	t0 := time.Unix(1000, 0)
	r.SetInfo(25, 600)
	r.Start(keyCodeA, t0)

	// After a long stall only a few repeats are reported, and the schedule
	// starts again from the present.
	late := t0.Add(10 * time.Second)
	if n := r.Take(late); n != glfw.KeyRepeatMaxBurst {
		t.Errorf("Take after a stall = %d, want %d", n, glfw.KeyRepeatMaxBurst)
	}
	if d, _ := r.Wait(late); d != 40*time.Millisecond {
		t.Errorf("Wait after a stall = %v, want 40ms", d)
	}
}

func TestKeyRepeatStops(t *testing.T) {
	var r glfw.KeyRepeat
	t0 := time.Unix(1000, 0)
	r.SetInfo(25, 600)

	// The release of another key does not end the repeat.
	r.Start(keyCodeA, t0)
	r.Release(keyCodeQ)
	if _, ok := r.Wait(t0); !ok {
		t.Error("the release of another key ended the repeat")
	}

	// The release of the key ends it.
	r.Release(keyCodeA)
	if _, ok := r.Wait(t0); ok {
		t.Error("the release of the key did not end the repeat")
	}
	if n := r.Take(t0.Add(time.Second)); n != 0 {
		t.Errorf("Take after the release = %d, want 0", n)
	}

	// A second key takes over, with its own delay.
	r.Start(keyCodeA, t0)
	r.Start(keyCodeQ, t0.Add(300*time.Millisecond))
	if got := r.Scancode(); got != keyCodeQ {
		t.Errorf("the repeating key = %d, want %d", got, keyCodeQ)
	}
	if n := r.Take(t0.Add(700 * time.Millisecond)); n != 0 {
		t.Errorf("Take before the delay of the second key = %d, want 0", n)
	}
	if n := r.Take(t0.Add(900 * time.Millisecond)); n != 1 {
		t.Errorf("Take at the delay of the second key = %d, want 1", n)
	}

	// Stop ends the repeat, as a loss of focus does.
	r.Stop()
	if _, ok := r.Wait(t0); ok {
		t.Error("Stop did not end the repeat")
	}

	// A rate of zero turns the repeat off, also for a key that repeats.
	r.Start(keyCodeA, t0)
	r.SetInfo(0, 600)
	if _, ok := r.Wait(t0); ok {
		t.Error("a rate of zero did not end the repeat")
	}
	r.Start(keyCodeA, t0)
	if _, ok := r.Wait(t0); ok {
		t.Error("a key repeats with a rate of zero")
	}
}

func TestModifiersFromMask(t *testing.T) {
	const invalid = glfw.XkbModInvalid

	tests := []struct {
		name                                          string
		mask                                          uint32
		control, alt, shift, super, capsLock, numLock uint32
		want                                          glfw.ModifierKey
	}{
		{"nothing", 0, 2, 3, 0, 6, 1, 4, 0},
		{"core shift", 1 << 0, 2, 3, 0, 6, 1, 4, glfw.ModShift},
		{"core control and alt", 1<<2 | 1<<3, 2, 3, 0, 6, 1, 4, glfw.ModControl | glfw.ModAlt},
		{"core super and locks", 1<<6 | 1<<1 | 1<<4, 2, 3, 0, 6, 1, 4, glfw.ModSuper | glfw.ModCapsLock | glfw.ModNumLock},
		{"other order", 1<<5 | 1<<7, 5, 7, 9, 10, 11, 12, glfw.ModControl | glfw.ModAlt},
		{"other order, bits of the core order", 1<<0 | 1<<2, 5, 7, 9, 10, 11, 12, 0},
		{"missing modifiers", 0xffffffff, invalid, invalid, 0, invalid, invalid, invalid, glfw.ModShift},
		{"index past the mask", 0xffffffff, 32, 40, 0, 6, 1, 4, glfw.ModShift | glfw.ModSuper | glfw.ModCapsLock | glfw.ModNumLock},
	}
	for _, tc := range tests {
		got := glfw.ModifiersFromMask(tc.mask, tc.control, tc.alt, tc.shift, tc.super, tc.capsLock, tc.numLock)
		if got != tc.want {
			t.Errorf("%s: got %#x, want %#x", tc.name, got, tc.want)
		}
	}
}

func TestKeyboardWithoutXkb(t *testing.T) {
	glfw.StartTestKeyboardWithoutXkb()

	// The modifiers follow the order of the X11 core modifiers.
	if got, want := glfw.UpdateModifiers(1<<0|1<<2, 0, 1<<1, 0), glfw.ModShift|glfw.ModControl|glfw.ModCapsLock; got != want {
		t.Errorf("modifiers = %#x, want %#x", got, want)
	}
	if _, ok := glfw.TextForKey(keyCodeA); ok {
		t.Error("a key gave text without a keymap")
	}
	if name, err := glfw.ScancodeName(keyCodeA); name != "" || err != nil {
		t.Errorf("ScancodeName = %q, %v, want an empty name", name, err)
	}
	if !glfw.KeyRepeats(keyCodeA) || !glfw.KeyRepeats(keyCodeUp) {
		t.Error("a letter or an arrow does not repeat")
	}
	if glfw.KeyRepeats(keyCodeLeftShift) || glfw.KeyRepeats(keyCodeCapsLock) {
		t.Error("a modifier or a lock key repeats")
	}
}

func TestKeyTable(t *testing.T) {
	glfw.StartTestKeyboardWithoutXkb()

	for code, key := range map[int]glfw.Key{
		keyCodeA:         glfw.KeyA,
		keyCodeQ:         glfw.KeyQ,
		keyCodeLeftShift: glfw.KeyLeftShift,
		keyCodeF1:        glfw.KeyF1,
		keyCodeUp:        glfw.KeyUp,
		1:                glfw.KeyEscape,
		28:               glfw.KeyEnter,
		57:               glfw.KeySpace,
		87:               glfw.KeyF11,
		255:              glfw.KeyUnknown,
		1000:             glfw.KeyUnknown,
	} {
		if got := glfw.TranslateKey(code); got != key {
			t.Errorf("TranslateKey(%d) = %d, want %d", code, got, key)
		}
		if key != glfw.KeyUnknown {
			if got := glfw.KeyScancode(key); got != code {
				t.Errorf("KeyScancode(%d) = %d, want %d", key, got, code)
			}
		}
	}
}

func TestKeyboardWithXkb(t *testing.T) {
	if !glfw.StartTestKeyboard("us", "") {
		t.Skip("libxkbcommon or the us layout is not installed")
	}
	defer glfw.StopTestKeyboard()

	shift := uint32(1) << glfw.ModIndex("Shift")
	control := uint32(1) << glfw.ModIndex("Control")
	alt := uint32(1) << glfw.ModIndex("Mod1")
	super := uint32(1) << glfw.ModIndex("Mod4")
	capsLock := uint32(1) << glfw.ModIndex("Lock")
	numLock := uint32(1) << glfw.ModIndex("Mod2")

	text := func(code int) rune {
		r, ok := glfw.TextForKey(code)
		if !ok {
			return -1
		}
		return r
	}

	if got := glfw.UpdateModifiers(0, 0, 0, 0); got != 0 {
		t.Errorf("no modifiers = %#x, want 0", got)
	}
	if got := text(keyCodeA); got != 'a' {
		t.Errorf("text of A = %q, want 'a'", got)
	}
	if got := text(keyCodeF1); got != -1 {
		t.Errorf("text of F1 = %q, want none", got)
	}
	if got := text(keyCodeLeftShift); got != -1 {
		t.Errorf("text of Shift = %q, want none", got)
	}

	if got := glfw.UpdateModifiers(shift, 0, 0, 0); got != glfw.ModShift {
		t.Errorf("Shift = %#x, want %#x", got, glfw.ModShift)
	}
	if got := text(keyCodeA); got != 'A' {
		t.Errorf("text of Shift+A = %q, want 'A'", got)
	}

	if got := glfw.UpdateModifiers(0, 0, capsLock|numLock, 0); got != glfw.ModCapsLock|glfw.ModNumLock {
		t.Errorf("locks = %#x, want %#x", got, glfw.ModCapsLock|glfw.ModNumLock)
	}
	if got := text(keyCodeA); got != 'A' {
		t.Errorf("text of A with Caps Lock = %q, want 'A'", got)
	}

	if got, want := glfw.UpdateModifiers(control|alt, super, 0, 0), glfw.ModControl|glfw.ModAlt|glfw.ModSuper; got != want {
		t.Errorf("Control, Alt and a latched Super = %#x, want %#x", got, want)
	}
	glfw.UpdateModifiers(0, 0, 0, 0)

	for code, want := range map[int]string{
		keyCodeA:          "a",
		keyCodeQ:          "q",
		keyCodeApostrophe: "'",
		keyCodeF1:         "",
		keyCodeLeftShift:  "",
	} {
		if got, err := glfw.ScancodeName(code); got != want || err != nil {
			t.Errorf("ScancodeName(%d) = %q, %v, want %q", code, got, err, want)
		}
	}
	if _, err := glfw.ScancodeName(-1); err == nil {
		t.Error("ScancodeName(-1) gave no error")
	}

	if !glfw.KeyRepeats(keyCodeA) || !glfw.KeyRepeats(keyCodeUp) {
		t.Error("a letter or an arrow does not repeat")
	}
	if glfw.KeyRepeats(keyCodeLeftShift) || glfw.KeyRepeats(keyCodeLeftCtrl) || glfw.KeyRepeats(keyCodeCapsLock) {
		t.Error("a modifier or a lock key repeats")
	}
}

func TestKeyboardLayout(t *testing.T) {
	if !glfw.StartTestKeyboard("fr", "") {
		t.Skip("libxkbcommon or the fr layout is not installed")
	}
	defer glfw.StopTestKeyboard()

	// The key that is Q on a US keyboard is A on a French one. The GLFW key
	// names the position, and the text and the name follow the layout.
	if got := glfw.TranslateKey(keyCodeQ); got != glfw.KeyQ {
		t.Errorf("TranslateKey = %d, want %d", got, glfw.KeyQ)
	}
	if got, ok := glfw.TextForKey(keyCodeQ); !ok || got != 'a' {
		t.Errorf("text = %q, %v, want 'a'", got, ok)
	}
	if got, _ := glfw.ScancodeName(keyCodeQ); got != "a" {
		t.Errorf("ScancodeName = %q, want \"a\"", got)
	}
}

func TestKeyboardCompose(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if !glfw.StartTestKeyboard("us", "intl") {
		t.Skip("libxkbcommon or the us(intl) layout is not installed")
	}
	defer glfw.StopTestKeyboard()
	if !glfw.HasCompose() {
		t.Skip("the locale en_US.UTF-8 has no compose table")
	}

	// The apostrophe key of this layout is a dead acute accent. It gives no
	// text by itself, and the next letter comes with the accent.
	if got, ok := glfw.TextForKey(keyCodeApostrophe); ok {
		t.Errorf("the dead key gave the text %q", got)
	}
	if got, ok := glfw.TextForKey(keyCodeA); !ok || got != 'á' {
		t.Errorf("text after the dead key = %q, %v, want 'á'", got, ok)
	}
	// The sequence is over, so the letter is plain again.
	if got, ok := glfw.TextForKey(keyCodeA); !ok || got != 'a' {
		t.Errorf("text after the sequence = %q, %v, want 'a'", got, ok)
	}
}
