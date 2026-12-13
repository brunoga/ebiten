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

func TestTextInputPending(t *testing.T) {
	type change struct {
		commit         string
		hasCommit      bool
		preedit        string
		start, end     int
		preeditChanged bool
	}
	var p glfw.TextInputPending
	done := func() change {
		var c change
		c.commit, c.hasCommit, c.preedit, c.start, c.end, c.preeditChanged = p.Done()
		return c
	}
	check := func(name string, got, want change) {
		t.Helper()
		if got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}

	// A group without events changes nothing.
	check("empty group", done(), change{})

	// A composition starts. The caret is after the three bytes of the text.
	p.SetPreedit("あ", 3, 3)
	check("composition starts", done(), change{preedit: "あ", start: 3, end: 3, preeditChanged: true})

	// The composition grows, with a part selected.
	p.SetPreedit("あい", 0, 3)
	check("composition grows", done(), change{preedit: "あい", start: 0, end: 3, preeditChanged: true})

	// A hidden cursor puts the caret at the end.
	p.SetPreedit("あい", -1, -1)
	check("hidden cursor", done(), change{preedit: "あい", start: 6, end: 6, preeditChanged: true})

	// Positions outside the text are corrected.
	p.SetPreedit("ab", 5, 1)
	check("positions outside the text", done(), change{preedit: "ab", start: 2, end: 2, preeditChanged: true})

	// The text is committed. The group names no composition, which ends
	// the one that was shown.
	p.SetCommit("愛")
	check("commit", done(), change{commit: "愛", hasCommit: true, preeditChanged: true})

	// The end of the composition is reported once.
	check("after the commit", done(), change{})

	// A commit and a new composition can arrive in one group.
	p.SetCommit("a")
	p.SetPreedit("b", 1, 1)
	check("commit and composition", done(), change{commit: "a", hasCommit: true, preedit: "b", start: 1, end: 1, preeditChanged: true})

	// A group without a composition cancels it without a commit.
	check("composition cancelled", done(), change{preeditChanged: true})

	// An empty commit is no text.
	p.SetCommit("")
	check("empty commit", done(), change{})
}
