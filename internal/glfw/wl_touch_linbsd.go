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

// This file handles a touch screen on Wayland.
//
// The shared core has no touch events on Linux, and neither has the layer
// above. On X11 a program still works with a touch screen, because the X
// server turns the first touch point into pointer events for a program that
// does not ask for touch events. A Wayland compositor does not do that. A
// client gets touch events when it asks for a wl_touch, and nothing when it
// does not. The platform therefore asks for the wl_touch and turns the
// first touch point into the motion and the left button of the pointer by
// itself, as the X server does.

// touchPointer follows the touch point that acts as the pointer. The first
// finger that touches the screen is the pointer until it is lifted. Other
// fingers that touch the screen meanwhile are ignored.
type touchPointer struct {
	active bool
	id     int32
}

// down handles a new touch point and reports whether it becomes the
// pointer.
func (t *touchPointer) down(id int32) bool {
	if t.active {
		return false
	}
	t.active = true
	t.id = id
	return true
}

// tracks reports whether the touch point is the pointer.
func (t *touchPointer) tracks(id int32) bool {
	return t.active && t.id == id
}

// up handles a touch point that is lifted and reports whether it was the
// pointer.
func (t *touchPointer) up(id int32) bool {
	if !t.tracks(id) {
		return false
	}
	t.active = false
	return true
}

// cancel ends the touch point that is the pointer and reports whether
// there was one.
func (t *touchPointer) cancel() bool {
	active := t.active
	t.active = false
	return active
}

var touchListener = newWLListener(
	touchHandleDown,
	touchHandleUp,
	touchHandleMotion,
	touchHandleFrame,
	touchHandleCancel,
)

func touchHandleDown(data, touch uintptr, serial uint32, time uint32, surface uintptr, id int32, x, y int32) {
	wl := &_glfw.platformWindow.wl
	wl.inputSerial = serial

	// A touch on a decoration is not a touch on the window. A touch on the
	// title area of the plain decorations moves the window, as a press of
	// the left button does.
	window := wl.windowsBySurface[surface]
	if window == nil {
		if w, edge := decorationFromSurface(surface); w != nil && edge == wlDecorationEdgeTop && w.platform.wl.xdgToplevel != 0 {
			wlRequest(w.platform.wl.xdgToplevel, xdgToplevelMove, wlObject(wl.seat), wlUint(serial))
		}
		return
	}
	if !wl.touchPointer.down(id) {
		return
	}
	wl.touchWindow = window
	window.inputPointerPos(x, y)
	window.inputMouseClick(MouseButtonLeft, Press, wl.modifiers)
}

func touchHandleUp(data, touch uintptr, serial uint32, time uint32, id int32) {
	wl := &_glfw.platformWindow.wl
	wl.inputSerial = serial
	if !wl.touchPointer.up(id) {
		return
	}
	if window := wl.touchWindow; window != nil {
		window.inputMouseClick(MouseButtonLeft, Release, wl.modifiers)
	}
	wl.touchWindow = nil
}

func touchHandleMotion(data, touch uintptr, time uint32, id int32, x, y int32) {
	wl := &_glfw.platformWindow.wl
	if !wl.touchPointer.tracks(id) || wl.touchWindow == nil {
		return
	}
	wl.touchWindow.inputPointerPos(x, y)
}

func touchHandleFrame(data, touch uintptr) {
}

func touchHandleCancel(data, touch uintptr) {
	endTouchPointer()
}

// endTouchPointer releases the button of a touch that ends without an up
// event.
func endTouchPointer() {
	wl := &_glfw.platformWindow.wl
	if !wl.touchPointer.cancel() {
		return
	}
	if window := wl.touchWindow; window != nil {
		window.inputMouseClick(MouseButtonLeft, Release, wl.modifiers)
	}
	wl.touchWindow = nil
}
