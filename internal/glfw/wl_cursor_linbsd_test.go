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
	"bytes"
	"image"
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

func TestPremultipliedBGRA(t *testing.T) {
	// The image is a part of a larger one, so that its rows do not start
	// at the start of the pixel data.
	whole := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img := whole.SubImage(image.Rect(1, 0, 3, 2)).(*image.NRGBA)
	set := func(x, y int, r, g, b, a byte) {
		copy(whole.Pix[whole.PixOffset(x, y):], []byte{r, g, b, a})
	}
	set(1, 0, 255, 0, 0, 255)    // Opaque red.
	set(2, 0, 0, 255, 0, 128)    // Half transparent green.
	set(1, 1, 10, 20, 30, 0)     // Transparent.
	set(2, 1, 100, 200, 50, 255) // Opaque.

	want := []byte{
		0, 0, 255, 255,
		0, 128, 0, 128,
		0, 0, 0, 0,
		50, 200, 100, 255,
	}
	if got := glfw.PremultipliedBGRA(img); !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCustomCursorGeometry(t *testing.T) {
	tests := []struct {
		width, height, hotX, hotY  int
		scale                      uint32
		viewport                   bool
		wantW, wantH, wantX, wantY int
	}{
		{32, 32, 16, 8, 120, true, 32, 32, 16, 8},
		{32, 32, 16, 8, 240, true, 16, 16, 8, 4},
		{32, 48, 16, 12, 160, true, 24, 36, 12, 9},
		{1, 1, 0, 0, 240, true, 1, 1, 0, 0},
		// Without a viewport the compositor cannot scale the image.
		{32, 32, 16, 8, 240, false, 32, 32, 16, 8},
	}
	for _, tc := range tests {
		w, h, x, y := glfw.CustomCursorGeometry(tc.width, tc.height, tc.hotX, tc.hotY, tc.scale, tc.viewport)
		if w != tc.wantW || h != tc.wantH || x != tc.wantX || y != tc.wantY {
			t.Errorf("CustomCursorGeometry(%d, %d, %d, %d, %d, %v) = %d, %d, %d, %d, want %d, %d, %d, %d",
				tc.width, tc.height, tc.hotX, tc.hotY, tc.scale, tc.viewport, w, h, x, y, tc.wantW, tc.wantH, tc.wantX, tc.wantY)
		}
	}
}

// TestWaylandCursorTheme loads the cursor theme of the user through
// libwayland-cursor, which the platform uses for the standard cursors on a
// compositor without the cursor-shape protocol. It opens no window. It is
// skipped where there is no compositor or no theme.
func TestWaylandCursorTheme(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("there is no Wayland display")
	}
	t.Setenv(glfw.PlatformEnvironmentVariable, "wayland")
	t.Setenv("EBITENGINE_GLFW_WAYLAND_DECORATION", "none")

	sizes, ok := glfw.ThemeCursorSizes()
	if !ok {
		t.Skip("the compositor or the cursor theme cannot be used")
	}
	t.Logf("cursor sizes: %v", sizes)
	if sizes["default"] <= 0 {
		t.Errorf("the theme has no default cursor: %v", sizes)
	}
}
