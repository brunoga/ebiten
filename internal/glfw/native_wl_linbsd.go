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

//go:build (freebsd || linux || netbsd) && ebitenginewayland

package glfw

import (
	"fmt"
)

// GetWaylandDisplay returns the wl_display of the connection.
func GetWaylandDisplay() (uintptr, error) {
	return _glfw.platformWindow.display, nil
}

// GetWaylandMonitor returns the wl_output of the monitor.
func (m *Monitor) GetWaylandMonitor() (uintptr, error) {
	return m.platform.output, nil
}

// GetWaylandWindow returns the wl_surface of the window.
func (w *Window) GetWaylandWindow() (uintptr, error) {
	return w.platform.surface, nil
}

// The layer above still asks for the X11 objects on every Linux and BSD
// build. The functions below answer that there are none. They can go once
// the platform is chosen at run time, because the X11 versions will then
// report the same thing while Wayland is in use.

// GetX11Display returns 0, because there is no X11 display.
func GetX11Display() (uintptr, error) {
	return 0, nil
}

// GetX11Adapter returns 0, because there is no X11 display.
func (m *Monitor) GetX11Adapter() (uintptr, error) {
	return 0, nil
}

// GetX11Monitor returns 0, because there is no X11 display.
func (m *Monitor) GetX11Monitor() (uintptr, error) {
	return 0, nil
}

// GetX11Window returns 0, because there is no X11 display.
func (w *Window) GetX11Window() (uintptr, error) {
	return 0, nil
}

// GetX11InputContext returns 0, because there is no X input method.
func (w *Window) GetX11InputContext() (uintptr, error) {
	return 0, nil
}

// GetGLXContext returns an error, because the context is an EGL context.
func (w *Window) GetGLXContext() (uintptr, error) {
	return 0, fmt.Errorf("glfw: window has no GLX context: %w", NoWindowContext)
}

// The text input API below has the shape of the X11 one. The platform has
// no input method support yet, so the callbacks are stored and never called.

// PreeditCallback is called when the composition of the input method
// changes.
type PreeditCallback func(w *Window, text string, selStartInBytes, selEndInBytes int)

// TextInputCallback is called when the input method commits text.
type TextInputCallback func(w *Window, text string)

// TextInputActiveCallback is called to ask whether the application is
// taking text input.
type TextInputActiveCallback func(w *Window) bool

// SetPreeditCallback sets the preedit callback and returns the previous one.
func (w *Window) SetPreeditCallback(cbfun PreeditCallback) (PreeditCallback, error) {
	if !_glfw.initialized {
		return nil, NotInitialized
	}
	old := w.platform.preeditCallback
	w.platform.preeditCallback = cbfun
	return old, nil
}

// SetTextInputCallback sets the text input callback and returns the previous
// one.
func (w *Window) SetTextInputCallback(cbfun TextInputCallback) (TextInputCallback, error) {
	if !_glfw.initialized {
		return nil, NotInitialized
	}
	old := w.platform.textInputCallback
	w.platform.textInputCallback = cbfun
	return old, nil
}

// SetTextInputActiveCallback sets the callback that reports whether text
// input is active and returns the previous one.
func (w *Window) SetTextInputActiveCallback(cbfun TextInputActiveCallback) (TextInputActiveCallback, error) {
	if !_glfw.initialized {
		return nil, NotInitialized
	}
	old := w.platform.textInputActiveCallback
	w.platform.textInputActiveCallback = cbfun
	return old, nil
}

// ResetInputContext does nothing, because there is no input method.
func (w *Window) ResetInputContext() error {
	return nil
}
