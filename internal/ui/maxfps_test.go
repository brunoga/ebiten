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

package ui_test

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/ui"
)

func TestVsyncInterval(t *testing.T) {
	for _, c := range []struct {
		maxFPS, refreshRate, want int
	}{
		{0, 60, 1},
		{60, 0, 1},
		{60, 60, 1},
		{60, 59, 1},
		{60, 75, 1},
		{60, 90, 2},
		{60, 120, 2},
		{60, 144, 2},
		{60, 240, 4},
		{30, 60, 2},
		{30, 59, 2},
		{30, 120, 4},
		{30, 144, 5},
		{120, 60, 1},
	} {
		if got := ui.VsyncInterval(c.maxFPS, c.refreshRate); got != c.want {
			t.Errorf("VsyncInterval(%d, %d) = %d, want %d", c.maxFPS, c.refreshRate, got, c.want)
		}
	}
}
