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
	"errors"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

func TestPlatformCandidates(t *testing.T) {
	const (
		x11     = glfw.PlatformX11
		wayland = glfw.PlatformWayland
	)

	tests := []struct {
		name           string
		request        string
		sessionType    string
		waylandDisplay string
		want           []int
		wantExplicit   bool
		wantErr        bool
	}{
		{name: "X11 session", sessionType: "x11", want: []int{x11}},
		{name: "no session", want: []int{x11}},
		{name: "Wayland session", sessionType: "wayland", waylandDisplay: "wayland-0", want: []int{wayland, x11}},
		// A wrapper that keeps its programs on its own X server removes the name of the display.
		{name: "Wayland session type only", sessionType: "wayland", want: []int{x11}},
		{name: "Wayland display only", waylandDisplay: "wayland-0", want: []int{wayland, x11}},
		{name: "X11 asked for in a Wayland session", request: "x11", sessionType: "wayland", waylandDisplay: "wayland-0", want: []int{x11}, wantExplicit: true},
		{name: "Wayland asked for in an X11 session", request: "wayland", sessionType: "x11", want: []int{wayland}, wantExplicit: true},
		{name: "unknown platform", request: "mir", sessionType: "wayland", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(glfw.PlatformEnvironmentVariable, tc.request)
			t.Setenv("XDG_SESSION_TYPE", tc.sessionType)
			t.Setenv("WAYLAND_DISPLAY", tc.waylandDisplay)

			got, explicit, err := glfw.PlatformCandidateIDs()
			if tc.wantErr {
				if !errors.Is(err, glfw.PlatformError) {
					t.Fatalf("err = %v, want PlatformError", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) || explicit != tc.wantExplicit {
				t.Errorf("got %#x, explicit %v, want %#x, explicit %v", got, explicit, tc.want, tc.wantExplicit)
			}
		})
	}
}
