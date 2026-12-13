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

package glfw_test

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

func TestTouchPointer(t *testing.T) {
	var p glfw.TouchPointer

	// The first finger is the pointer.
	if !p.Down(3) {
		t.Fatal("the first touch point did not become the pointer")
	}
	if !p.Tracks(3) {
		t.Error("the pointer does not follow its touch point")
	}

	// A second finger is ignored while the first one is down.
	if p.Down(5) {
		t.Error("a second touch point became the pointer")
	}
	if p.Tracks(5) {
		t.Error("the pointer follows a second touch point")
	}
	if p.Up(5) {
		t.Error("lifting a second touch point released the pointer")
	}
	if !p.Tracks(3) {
		t.Error("lifting a second touch point ended the pointer")
	}

	// Lifting the first finger releases the pointer, once.
	if !p.Up(3) {
		t.Error("lifting the touch point did not release the pointer")
	}
	if p.Up(3) {
		t.Error("the pointer was released twice")
	}

	// The next finger is the pointer again, also with the same ID.
	if !p.Down(3) {
		t.Error("a new touch point did not become the pointer")
	}

	// A cancelled touch releases the pointer, once.
	if !p.Cancel() {
		t.Error("Cancel did not release the pointer")
	}
	if p.Cancel() || p.Tracks(3) {
		t.Error("the pointer is still there after Cancel")
	}
}
