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

// GetWaylandDisplay returns the wl_display of the connection, or 0 when the
// X11 platform is in use.
func GetWaylandDisplay() (uintptr, error) {
	return _glfw.platformWindow.wl.display, nil
}

// GetWaylandMonitor returns the wl_output of the monitor, or 0 when the X11
// platform is in use.
func (m *Monitor) GetWaylandMonitor() (uintptr, error) {
	return m.platform.wl.output, nil
}

// GetWaylandWindow returns the wl_surface of the window, or 0 when the X11
// platform is in use.
func (w *Window) GetWaylandWindow() (uintptr, error) {
	return w.platform.wl.surface, nil
}
