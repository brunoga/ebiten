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
	"fmt"
	"image"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
)

func TestChooseTextMimeType(t *testing.T) {
	tests := []struct {
		offered []string
		want    string
	}{
		{nil, ""},
		{[]string{"image/png"}, ""},
		// Text without a charset may not be UTF-8.
		{[]string{"text/plain", "STRING"}, ""},
		{[]string{"TEXT", "STRING", "text/plain", "text/plain;charset=utf-8"}, "text/plain;charset=utf-8"},
		{[]string{"text/html", "UTF8_STRING", "STRING"}, "UTF8_STRING"},
	}
	for _, tc := range tests {
		if got := glfw.ChooseTextMimeType(tc.offered); got != tc.want {
			t.Errorf("ChooseTextMimeType(%q) = %q, want %q", tc.offered, got, tc.want)
		}
	}
}

// TestWaylandClipboardManually opens a window and prints the text of the
// clipboard twice a second, to try the clipboard against other programs by
// hand or from a script. It only runs when the environment variable
// EBITENGINE_GLFW_TEST_CLIPBOARD is set. The value "get" only reads. The
// value "set:TEXT" sets the clipboard to TEXT once the window has the focus.
// EBITENGINE_GLFW_TEST_SECONDS is the time to run, which is 5 by default.
// With EBITENGINE_GLFW_TEST_CURSOR=custom the window has a cursor from an
// image, which is a red square with a blue pixel at its hot spot.
func TestWaylandClipboardManually(t *testing.T) {
	role := os.Getenv("EBITENGINE_GLFW_TEST_CLIPBOARD")
	if role == "" {
		t.Skip("EBITENGINE_GLFW_TEST_CLIPBOARD is not set")
	}
	seconds, _ := strconv.ParseFloat(os.Getenv("EBITENGINE_GLFW_TEST_SECONDS"), 64)
	if seconds <= 0 {
		seconds = 5
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := glfw.Init(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = glfw.Terminate()
	}()
	for hint, value := range map[glfw.Hint]int{
		glfw.ClientAPI:           glfw.OpenGLESAPI,
		glfw.ContextVersionMajor: 3,
		glfw.ContextVersionMinor: 0,
		glfw.ContextCreationAPI:  glfw.EGLContextAPI,
	} {
		if err := glfw.WindowHint(hint, value); err != nil {
			t.Fatal(err)
		}
	}
	w, err := glfw.CreateWindow(400, 300, "clipboard "+role, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = w.Destroy()
	}()
	if err := w.MakeContextCurrent(); err != nil {
		t.Fatal(err)
	}

	if os.Getenv("EBITENGINE_GLFW_TEST_CURSOR") == "custom" {
		const size = 32
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for i := 0; i < len(img.Pix); i += 4 {
			copy(img.Pix[i:], []byte{0xff, 0, 0, 0xff})
		}
		copy(img.Pix[img.PixOffset(size/2, size/2):], []byte{0, 0, 0xff, 0xff})
		cursor, err := glfw.CreateCursor(img, size/2, size/2)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.SetCursor(cursor); err != nil {
			t.Fatal(err)
		}
	}

	start := time.Now()
	say := func(format string, args ...any) {
		fmt.Printf("%7.3f  %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, args...))
	}

	text, set := strings.CutPrefix(role, "set:")
	var done bool
	next := start
	for time.Since(start) < time.Duration(seconds*float64(time.Second)) {
		if err := glfw.PollEvents(); err != nil {
			t.Fatal(err)
		}
		// The window only appears, and only gets the focus, once it has
		// content.
		if err := w.SwapBuffers(); err != nil {
			t.Fatal(err)
		}

		focused, _ := w.GetAttrib(glfw.Focused)
		if set && !done && focused == glfw.True {
			done = true
			if err := w.SetClipboardString(text); err != nil {
				t.Fatal(err)
			}
			say("set %q", text)
		}
		if time.Now().After(next) {
			next = next.Add(500 * time.Millisecond)
			got, err := glfw.GetClipboardString()
			say("focused %v, clipboard %q, error %v", focused == glfw.True, got, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
