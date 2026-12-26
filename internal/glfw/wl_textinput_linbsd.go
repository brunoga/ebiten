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

// This file gives the Wayland platform input methods, which is how text in
// Japanese, Chinese, Korean and other languages is typed, through the
// text-input protocol in its version 3.
//
// The program turns the text input on while it takes text, and tells the
// compositor where the caret is. The input method then sends the text that
// is being composed, which the program shows at the caret, and the text
// that is final. The events for one change arrive as a group that ends with
// a done event.
//
// The callbacks are the ones of the X11 platform in x11_ime_linbsd.go, so
// the layer above registers them in the same way for both platforms.

// wlTextInput is the state of the input method.
type wlTextInput struct {
	manager uintptr // zwp_text_input_manager_v3
	input   uintptr // zwp_text_input_v3

	// The window that the input method types into.
	focus *Window
	// Whether the text input is on for the window.
	enabled bool

	// The changes of the group of events that is arriving.
	pending textInputPending

	// The caret rectangle in logical coordinates, and whether the program
	// has set one.
	rectX, rectY, rectWidth, rectHeight int
	rectSet                             bool
}

// textInputPending collects the events of the text-input protocol until the
// done event applies them.
type textInputPending struct {
	// The text that is being composed, with the selected part in bytes.
	// A group of events without a preedit string ends the composition.
	preedit    string
	begin, end int32

	// The text that is final.
	commit    string
	hasCommit bool

	// Whether a composition is shown, so that its end is only reported
	// once.
	composing bool
}

// textInputChange is what a group of events changes.
type textInputChange struct {
	commit    string
	hasCommit bool

	// The composition, when preeditChanged is true. An empty text means
	// that the composition has ended.
	preedit        string
	selectionStart int
	selectionEnd   int
	preeditChanged bool
}

func (p *textInputPending) setPreedit(text string, begin, end int32) {
	p.preedit = text
	p.begin = begin
	p.end = end
}

func (p *textInputPending) setCommit(text string) {
	p.commit = text
	p.hasCommit = true
}

// done returns the change of the group of events and starts the next group.
func (p *textInputPending) done() textInputChange {
	var c textInputChange
	c.commit = p.commit
	c.hasCommit = p.hasCommit && p.commit != ""

	// The protocol replaces the composition with each group. A group that
	// names no composition removes the one that is shown.
	if p.preedit != "" || p.composing {
		c.preeditChanged = true
		c.preedit = p.preedit
		// The cursor is given in bytes. A negative value means that it is
		// hidden, which the callback has no way to say, so the caret goes
		// to the end.
		start, end := int(p.begin), int(p.end)
		if start < 0 || start > len(p.preedit) {
			start = len(p.preedit)
		}
		if end < start || end > len(p.preedit) {
			end = start
		}
		c.selectionStart = start
		c.selectionEnd = end
	}
	p.composing = p.preedit != ""

	p.preedit = ""
	p.begin = 0
	p.end = 0
	p.commit = ""
	p.hasCommit = false
	return c
}

// createTextInput creates the text input of the seat, once both the seat
// and the manager exist.
func createTextInput() {
	wl := &_glfw.platformWindow.wl
	t := &wl.textInput
	if t.manager == 0 || wl.seat == 0 || t.input != 0 {
		return
	}
	t.input = wlConstructor(t.manager, zwpTextInputManagerGetTextInput, zwpTextInputInterface.addr(), wlNewID, wlObject(wl.seat))
	if t.input != 0 {
		wlAddListener(t.input, textInputListener)
	}
}

// terminateTextInput destroys the objects of the input method.
func terminateTextInput() {
	t := &_glfw.platformWindow.wl.textInput
	if t.input != 0 {
		wlDestroyRequest(t.input, zwpTextInputDestroy)
	}
	if t.manager != 0 {
		wlDestroyRequest(t.manager, zwpTextInputManagerDestroy)
	}
	*t = wlTextInput{}
}

var textInputListener = newWLListener(
	textInputHandleEnter,
	textInputHandleLeave,
	textInputHandlePreeditString,
	textInputHandleCommitString,
	textInputHandleDeleteSurroundingText,
	textInputHandleDone,
)

func textInputHandleEnter(data, input uintptr, surface uintptr) {
	wl := &_glfw.platformWindow.wl
	wl.textInput.focus = wl.windowsBySurface[surface]
	wl.textInput.enabled = false
	// updateTextInput turns the text input on when the program takes text.
}

func textInputHandleLeave(data, input uintptr, surface uintptr) {
	t := &_glfw.platformWindow.wl.textInput
	w := t.focus
	t.focus = nil
	// The compositor has turned the text input off, and a composition that
	// was shown is gone.
	t.enabled = false
	composing := t.pending.composing
	t.pending = textInputPending{}
	if w != nil && composing && w.platform.preeditCallback != nil {
		w.platform.preeditCallback(w, "", 0, 0)
	}
}

func textInputHandlePreeditString(data, input uintptr, text uintptr, begin, end int32) {
	_glfw.platformWindow.wl.textInput.pending.setPreedit(goString(text), begin, end)
}

func textInputHandleCommitString(data, input uintptr, text uintptr) {
	_glfw.platformWindow.wl.textInput.pending.setCommit(goString(text))
}

func textInputHandleDeleteSurroundingText(data, input uintptr, beforeLength, afterLength uint32) {
	// An input method only asks to delete text around the caret when the
	// program has told it that text, which the platform does not do, and
	// the callbacks have no way to pass the request on.
}

func textInputHandleDone(data, input uintptr, serial uint32) {
	t := &_glfw.platformWindow.wl.textInput
	c := t.pending.done()
	w := t.focus
	if w == nil {
		return
	}

	// The final text comes first, because it replaces the composition that
	// was shown, and a new composition may follow it.
	if c.hasCommit {
		// The text goes to the character callback and to the text callback,
		// as the text that an X input method commits does.
		for _, r := range c.commit {
			w.inputChar(r, 0, true)
		}
		w.inputText(c.commit, true)
	}
	if c.preeditChanged && w.platform.preeditCallback != nil {
		w.platform.preeditCallback(w, c.preedit, c.selectionStart, c.selectionEnd)
	}
}

// updateTextInput turns the text input on while the program takes text, and
// off when it no longer does. It runs each time the events are handled,
// because the program says whether it takes text through a callback.
func updateTextInput() {
	t := &_glfw.platformWindow.wl.textInput
	w := t.focus
	if t.input == 0 || w == nil {
		return
	}

	// The text input follows the input method of the X11 platform. It is
	// on while the layer above takes text, which it says by registering its
	// handlers, and has not turned the input method off. A program that never
	// takes text keeps its keys away from the input method.
	active := w.platform.textInputActiveCallback != nil && !w.platform.inputMethodDisabled
	if active == t.enabled {
		return
	}
	t.enabled = active
	if active {
		wlRequest(t.input, zwpTextInputEnable)
		t.sendCursorRect()
	} else {
		wlRequest(t.input, zwpTextInputDisable)
	}
	wlRequest(t.input, zwpTextInputCommit)
}

// sendCursorRect sends the caret rectangle as a part of the next commit.
func (t *wlTextInput) sendCursorRect() {
	if !t.rectSet {
		return
	}
	wlRequest(t.input, zwpTextInputSetCursorRectangle,
		wlInt(int32(t.rectX)), wlInt(int32(t.rectY)), wlInt(int32(t.rectWidth)), wlInt(int32(t.rectHeight)))
}

// setTextInputCursorRectWayland tells the input method where the caret is,
// as a rectangle in the window in pixels, so that the input method can place
// its candidate window next to it.
func (w *Window) setTextInputCursorRectWayland(x, y, width, height int) {
	t := &_glfw.platformWindow.wl.textInput

	// The protocol works in logical coordinates.
	conv := func(pixels int) int {
		if w.platform.wl.fbWidth <= 0 || w.platform.wl.width <= 0 {
			return pixels
		}
		return pixels * w.platform.wl.width / w.platform.wl.fbWidth
	}
	t.rectX, t.rectY = conv(x), conv(y)
	t.rectWidth, t.rectHeight = max(conv(width), 1), max(conv(height), 1)
	t.rectSet = true

	if t.input != 0 && t.enabled && t.focus == w {
		t.sendCursorRect()
		wlRequest(t.input, zwpTextInputCommit)
	}
}

// resetTextInputWayland discards the composition that the input method
// holds for the window.
func (w *Window) resetTextInputWayland() {
	t := &_glfw.platformWindow.wl.textInput
	if t.input == 0 || t.focus != w || !t.enabled {
		return
	}
	// Turning the text input off and on again makes the input method start
	// from nothing.
	wlRequest(t.input, zwpTextInputDisable)
	wlRequest(t.input, zwpTextInputCommit)
	wlRequest(t.input, zwpTextInputEnable)
	t.sendCursorRect()
	wlRequest(t.input, zwpTextInputCommit)

	composing := t.pending.composing
	t.pending = textInputPending{}
	if composing && w.platform.preeditCallback != nil {
		w.platform.preeditCallback(w, "", 0, 0)
	}
}
