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
	"time"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

func TestFrameTimeout(t *testing.T) {
	tests := []struct {
		refreshRate int
		want        time.Duration
	}{
		{0, 50 * time.Millisecond},
		{60, 50 * time.Millisecond},
		{144, 50 * time.Millisecond},
		{30, 100 * time.Millisecond},
		{24, 125 * time.Millisecond},
	}
	for _, tc := range tests {
		if got := glfw.FrameTimeout(tc.refreshRate); got != tc.want {
			t.Errorf("FrameTimeout(%d) = %v, want %v", tc.refreshRate, got, tc.want)
		}
	}
}
