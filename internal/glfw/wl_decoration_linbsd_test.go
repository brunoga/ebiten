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

func TestDecorationAction(t *testing.T) {
	const (
		top    = glfw.DecorationEdgeTop
		left   = glfw.DecorationEdgeLeft
		right  = glfw.DecorationEdgeRight
		bottom = glfw.DecorationEdgeBottom

		move = 0
		// The edges of the xdg_toplevel resize request.
		resizeTop         = 1
		resizeBottom      = 2
		resizeLeft        = 4
		resizeTopLeft     = 5
		resizeBottomLeft  = 6
		resizeRight       = 8
		resizeTopRight    = 9
		resizeBottomRight = 10

		contentWidth = 800
	)

	tests := []struct {
		name      string
		edge      int
		x, y      float64
		resizable bool
		want      uint32
	}{
		{"title area", top, 400, 12, true, move},
		{"top border", top, 400, 2, true, resizeTop},
		{"left border", left, 2, 200, true, resizeLeft},
		{"top left corner", left, 2, 2, true, resizeTopLeft},
		{"right border", right, 2, 200, true, resizeRight},
		{"top right corner", right, 2, 2, true, resizeTopRight},
		{"bottom border", bottom, 400, 2, true, resizeBottom},
		{"bottom left corner", bottom, 2, 2, true, resizeBottomLeft},
		{"bottom right corner", bottom, 806, 2, true, resizeBottomRight},
		{"title area of a fixed window", top, 400, 12, false, move},
		{"top border of a fixed window", top, 400, 2, false, move},
		{"corner of a fixed window", bottom, 806, 2, false, move},
	}
	for _, tc := range tests {
		got, shape := glfw.DecorationAction(tc.edge, tc.x, tc.y, contentWidth, tc.resizable)
		if got != tc.want {
			t.Errorf("%s: resize edge = %d, want %d", tc.name, got, tc.want)
		}
		if (got == move) != (shape == glfw.CursorShapeDefault) {
			t.Errorf("%s: cursor shape %d does not match the action", tc.name, shape)
		}
	}
}
