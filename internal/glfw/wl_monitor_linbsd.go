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
	"math"
	"slices"
)

// This file handles the outputs of the compositor. The prototype reports
// each wl_output as a monitor with one video mode, the current one.

// addOutput binds a wl_output global.
func addOutput(name uint32, version uint32) {
	wl := &_glfw.platformWindow.wl

	if version < 2 {
		// Version 1 has no done event, so the platform could not tell when
		// the description of the output is complete.
		return
	}

	monitor := &Monitor{}
	monitor.platform.wl.name = name
	monitor.platform.wl.scale = 1
	monitor.platform.wl.output = wlBind(name, wlOutputInterface, min(version, wlOutputMaxVersion))
	if monitor.platform.wl.output == 0 {
		return
	}
	wlAddListener(monitor.platform.wl.output, outputListener)
	wl.outputs = append(wl.outputs, monitor)
	monitor.addXdgOutput()
}

// addXdgOutput asks for the logical size of the output, which gives the
// fractional scale of the output before any window exists.
func (m *Monitor) addXdgOutput() {
	wl := &_glfw.platformWindow.wl
	if wl.xdgOutputManager == 0 || m.platform.wl.xdgOutput != 0 {
		return
	}
	m.platform.wl.xdgOutput = wlConstructor(wl.xdgOutputManager, zxdgOutputManagerGetXdgOutput,
		zxdgOutputInterface.addr(), wlNewID, wlObject(m.platform.wl.output))
	wlAddListener(m.platform.wl.xdgOutput, xdgOutputListener)
}

// removeOutput handles the removal of a global, which is an output when the
// name matches one.
func removeOutput(name uint32) {
	wl := &_glfw.platformWindow.wl
	for i, monitor := range wl.outputs {
		if monitor.platform.wl.name != name {
			continue
		}
		wl.outputs = slices.Delete(wl.outputs, i, i+1)
		if monitor.platform.wl.registered {
			monitor.platform.wl.registered = false
			_ = inputMonitor(monitor, Disconnected, 0)
		}
		monitor.destroyOutput()
		return
	}
}

// destroyOutput destroys the protocol objects of the monitor.
func (m *Monitor) destroyOutput() {
	if m.platform.wl.xdgOutput != 0 {
		wlDestroyRequest(m.platform.wl.xdgOutput, zxdgOutputDestroy)
		m.platform.wl.xdgOutput = 0
	}
	if m.platform.wl.output != 0 {
		if wlProxyGetVersion(m.platform.wl.output) >= 3 {
			wlDestroyRequest(m.platform.wl.output, wlOutputRelease)
		} else {
			wlProxyDestroy(m.platform.wl.output)
		}
		m.platform.wl.output = 0
	}
}

func monitorFromOutput(output uintptr) *Monitor {
	for _, monitor := range _glfw.platformWindow.wl.outputs {
		if monitor.platform.wl.output == output {
			return monitor
		}
	}
	return nil
}

func monitorFromXdgOutput(xdgOutput uintptr) *Monitor {
	for _, monitor := range _glfw.platformWindow.wl.outputs {
		if monitor.platform.wl.xdgOutput == xdgOutput {
			return monitor
		}
	}
	return nil
}

var outputListener = newWLListener(
	outputHandleGeometry,
	outputHandleMode,
	outputHandleDone,
	outputHandleScale,
	outputHandleName,
	outputHandleDescription,
)

func outputHandleGeometry(data, output uintptr, x, y, physicalWidth, physicalHeight, subpixel int32, make_, model uintptr, transform int32) {
	monitor := monitorFromOutput(output)
	if monitor == nil {
		return
	}
	monitor.platform.wl.x = int(x)
	monitor.platform.wl.y = int(y)
	monitor.platform.wl.widthMM = int(physicalWidth)
	monitor.platform.wl.heightMM = int(physicalHeight)
	monitor.platform.wl.make_ = goString(make_)
	monitor.platform.wl.model = goString(model)
	monitor.platform.wl.transform = int(transform)
}

func outputHandleMode(data, output uintptr, flags uint32, width, height, refresh int32) {
	const modeCurrent = 1

	monitor := monitorFromOutput(output)
	if monitor == nil || flags&modeCurrent == 0 {
		return
	}
	monitor.platform.wl.mode = VidMode{
		Width:       int(width),
		Height:      int(height),
		RedBits:     8,
		GreenBits:   8,
		BlueBits:    8,
		RefreshRate: int(math.Round(float64(refresh) / 1000)),
	}
	// The shared core caches the list of modes.
	monitor.modes = nil
}

func outputHandleDone(data, output uintptr) {
	monitor := monitorFromOutput(output)
	if monitor == nil {
		return
	}

	if monitor.platform.wl.connector != "" {
		monitor.name = monitor.platform.wl.connector
	} else {
		monitor.name = monitor.platform.wl.make_ + " " + monitor.platform.wl.model
	}

	if monitor.platform.wl.registered || monitor.platform.wl.mode.Width == 0 {
		return
	}
	monitor.platform.wl.registered = true
	_ = inputMonitor(monitor, Connected, _GLFW_INSERT_LAST)
}

func outputHandleScale(data, output uintptr, factor int32) {
	monitor := monitorFromOutput(output)
	if monitor == nil {
		return
	}
	monitor.platform.wl.scale = int(factor)
}

func outputHandleName(data, output uintptr, name uintptr) {
	monitor := monitorFromOutput(output)
	if monitor == nil {
		return
	}
	monitor.platform.wl.connector = goString(name)
}

func outputHandleDescription(data, output uintptr, description uintptr) {
}

var xdgOutputListener = newWLListener(
	xdgOutputHandleLogicalPosition,
	xdgOutputHandleLogicalSize,
	xdgOutputHandleDone,
	xdgOutputHandleName,
	xdgOutputHandleDescription,
)

func xdgOutputHandleLogicalPosition(data, xdgOutput uintptr, x, y int32) {
	monitor := monitorFromXdgOutput(xdgOutput)
	if monitor == nil {
		return
	}
	monitor.platform.wl.hasLogicalPos = true
	monitor.platform.wl.logicalX = int(x)
	monitor.platform.wl.logicalY = int(y)
}

func xdgOutputHandleLogicalSize(data, xdgOutput uintptr, width, height int32) {
	monitor := monitorFromXdgOutput(xdgOutput)
	if monitor == nil {
		return
	}
	monitor.platform.wl.logicalWidth = int(width)
	monitor.platform.wl.logicalHeight = int(height)
}

func xdgOutputHandleDone(data, xdgOutput uintptr) {
}

func xdgOutputHandleName(data, xdgOutput uintptr, name uintptr) {
}

func xdgOutputHandleDescription(data, xdgOutput uintptr, description uintptr) {
}

// scale120 returns the scale of the monitor in units of 1/120.
//
// wl_output only has an integer scale, which a compositor rounds up when
// the real scale has a fraction. The ratio of the mode to the logical size
// gives the real scale. A rotated output has its logical size rotated, so
// the longer sides are compared.
func (m *Monitor) scale120() uint32 {
	mode := max(m.platform.wl.mode.Width, m.platform.wl.mode.Height)
	logical := max(m.platform.wl.logicalWidth, m.platform.wl.logicalHeight)
	// A window can only have a fractional scale when there is a viewport.
	if mode > 0 && logical > 0 && _glfw.platformWindow.wl.viewporter != 0 {
		return uint32(math.Round(float64(mode) * wlScaleDenominator / float64(logical)))
	}
	return uint32(max(m.platform.wl.scale, 1)) * wlScaleDenominator
}

func (m *Monitor) platformGetMonitorPosWayland() (xpos, ypos int, ok bool) {
	if m.platform.wl.hasLogicalPos {
		return m.platform.wl.logicalX, m.platform.wl.logicalY, true
	}
	return m.platform.wl.x, m.platform.wl.y, true
}

func (m *Monitor) platformGetMonitorContentScaleWayland() (xscale, yscale float32, err error) {
	scale := float32(m.scale120()) / wlScaleDenominator
	return scale, scale, nil
}

func (m *Monitor) platformGetMonitorWorkareaWayland() (xpos, ypos, width, height int) {
	// Wayland does not tell a client which part of an output is free of
	// panels, so the work area is the whole monitor.
	xpos, ypos, _ = m.platformGetMonitorPosWayland()
	return xpos, ypos, m.platform.wl.mode.Width, m.platform.wl.mode.Height
}

func (m *Monitor) platformAppendVideoModesWayland(monitors []*VidMode) ([]*VidMode, error) {
	mode := m.platform.wl.mode
	return append(monitors, &mode), nil
}

func (m *Monitor) platformGetVideoModeWayland() *VidMode {
	mode := m.platform.wl.mode
	return &mode
}
