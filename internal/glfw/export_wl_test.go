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

import (
	"time"
)

// ScaledPosition calls scaledPosition.
func ScaledPosition(x, y int, scale uint32) (int, int) {
	return scaledPosition(x, y, scale)
}

// MonitorInfo describes a monitor of the Wayland platform for the tests.
type MonitorInfo struct {
	Name              string
	X, Y              int
	Width, Height     int
	RefreshRate       int
	Scale             float32
	WidthMM, HeightMM int
}

// WaylandMonitors connects to the compositor without opening a window and
// returns its monitors. It returns an error when there is no compositor.
func WaylandMonitors() ([]MonitorInfo, error) {
	// The platform starts by itself, without the choice of Init.
	_glfw = library{}
	_platform = wlPlatformFuncs()
	defer func() {
		_ = _platform.terminate()
		_glfw = library{}
		_platform = nil
	}()
	if err := _platform.init(); err != nil {
		return nil, err
	}

	var infos []MonitorInfo
	for _, m := range _glfw.monitors {
		x, y, _ := m.platformGetMonitorPos()
		mode, err := m.platformGetVideoMode()
		if err != nil {
			return nil, err
		}
		scale, _, _ := m.platformGetMonitorContentScale()
		infos = append(infos, MonitorInfo{
			Name:        m.name,
			X:           x,
			Y:           y,
			Width:       mode.Width,
			Height:      mode.Height,
			RefreshRate: mode.RefreshRate,
			Scale:       scale,
			WidthMM:     m.platform.wl.widthMM,
			HeightMM:    m.platform.wl.heightMM,
		})
	}
	return infos, nil
}

// FrameTimeout calls frameTimeout.
func FrameTimeout(refreshRate int) time.Duration {
	return frameTimeout(refreshRate)
}
