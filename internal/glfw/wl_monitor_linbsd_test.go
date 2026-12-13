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
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

func TestScaledPosition(t *testing.T) {
	tests := []struct {
		x, y         int
		scale        uint32
		wantX, wantY int
	}{
		{0, 0, 120, 0, 0},
		{1920, 0, 120, 1920, 0},
		{1920, 0, 240, 3840, 0},
		{1440, 900, 160, 1920, 1200},
		{-1920, 100, 180, -2880, 150},
	}
	for _, tc := range tests {
		x, y := glfw.ScaledPosition(tc.x, tc.y, tc.scale)
		if x != tc.wantX || y != tc.wantY {
			t.Errorf("ScaledPosition(%d, %d, %d) = %d, %d, want %d, %d", tc.x, tc.y, tc.scale, x, y, tc.wantX, tc.wantY)
		}
	}
}

// TestWaylandMonitors lists the monitors of the compositor of the session.
// It opens no window. It is skipped where there is no compositor.
func TestWaylandMonitors(t *testing.T) {
	if os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("there is no Wayland display")
	}
	t.Setenv(glfw.PlatformEnvironmentVariable, "wayland")
	// The decorations are not needed, and libdecor would bring GTK into the
	// test.
	t.Setenv("EBITENGINE_GLFW_WAYLAND_DECORATION", "none")

	monitors, err := glfw.WaylandMonitors()
	if err != nil {
		t.Skipf("the compositor cannot be used: %v", err)
	}
	if len(monitors) == 0 {
		t.Skip("the compositor has no monitors")
	}
	for i, m := range monitors {
		t.Logf("monitor %d: %q at %d,%d, %d×%d px, %d Hz, scale %.3f, %d×%d mm",
			i, m.Name, m.X, m.Y, m.Width, m.Height, m.RefreshRate, m.Scale, m.WidthMM, m.HeightMM)
		if m.Name == "" || m.Width <= 0 || m.Height <= 0 || m.Scale <= 0 {
			t.Errorf("monitor %d is incomplete: %+v", i, m)
		}
		for j, other := range monitors[:i] {
			if m.X < other.X+other.Width && other.X < m.X+m.Width && m.Y < other.Y+other.Height && other.Y < m.Y+m.Height {
				t.Errorf("monitors %d and %d overlap", j, i)
			}
		}
	}
}
