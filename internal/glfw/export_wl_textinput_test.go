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

// TextInputPending gives the tests access to textInputPending.
type TextInputPending struct {
	p textInputPending
}

func (t *TextInputPending) SetPreedit(text string, begin, end int32) {
	t.p.setPreedit(text, begin, end)
}

func (t *TextInputPending) SetCommit(text string) { t.p.setCommit(text) }

// Done returns the change of the group of events: the final text, and the
// composition with its selection when the composition has changed.
func (t *TextInputPending) Done() (commit string, hasCommit bool, preedit string, selectionStart, selectionEnd int, preeditChanged bool) {
	c := t.p.done()
	return c.commit, c.hasCommit, c.preedit, c.selectionStart, c.selectionEnd, c.preeditChanged
}
