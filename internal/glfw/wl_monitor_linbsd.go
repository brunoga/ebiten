// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

import (
	"math"
	"slices"
)

// This file handles the outputs of the compositor, after wl_monitor.c of
// GLFW 3.4. Each wl_output is a monitor with one video mode, the current
// one, because a Wayland client cannot change the mode of an output.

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
		for _, window := range _glfw.windows {
			window.leaveOutput(monitor)
		}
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

	if monitor.platform.wl.mode.Width == 0 {
		return
	}
	if monitor.platform.wl.registered {
		// The shared core has no event for a monitor that changes. The
		// layer above reads all monitors again on every monitor event, so
		// a change of the mode, the scale or the position is reported as
		// the monitor being connected again.
		state := monitor.outputState()
		if state != monitor.platform.wl.reported && _glfw.callbacks.monitor != nil {
			monitor.platform.wl.reported = state
			_glfw.callbacks.monitor(monitor, Connected)
		}
		return
	}
	monitor.platform.wl.reported = monitor.outputState()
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

// wlOutputState is what the layer above reads from a monitor.
type wlOutputState struct {
	x, y  int
	mode  VidMode
	scale uint32
}

// outputState returns the current state of the monitor.
func (m *Monitor) outputState() wlOutputState {
	x, y := m.pixelPos()
	return wlOutputState{x: x, y: y, mode: m.platform.wl.mode, scale: m.scale120()}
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
	xpos, ypos = m.pixelPos()
	return xpos, ypos, true
}

// pixelPos returns the position of the monitor in pixels.
//
// The compositor places its outputs in logical coordinates, and the shared
// core sees the sizes of the monitors in pixels. The position is scaled by
// the scale of the monitor, so that monitors that are side by side in
// logical coordinates are also side by side in pixels when they have the
// same scale. With different scales there is no arrangement in pixels that
// is right for every monitor.
func (m *Monitor) pixelPos() (x, y int) {
	x, y = m.platform.wl.x, m.platform.wl.y
	if m.platform.wl.hasLogicalPos {
		x, y = m.platform.wl.logicalX, m.platform.wl.logicalY
	}
	return scaledPosition(x, y, m.scale120())
}

// scaledPosition converts a logical position to pixels.
func scaledPosition(x, y int, scale uint32) (int, int) {
	s := float64(scale) / wlScaleDenominator
	return int(math.Round(float64(x) * s)), int(math.Round(float64(y) * s))
}

// containsPixel reports whether a position in pixels is on the monitor.
func (m *Monitor) containsPixel(x, y int) bool {
	mx, my := m.pixelPos()
	mode := m.platform.wl.mode
	return x >= mx && x < mx+mode.Width && y >= my && y < my+mode.Height
}

// placeOnMonitor gives the window a position on the monitor, which is the
// position of a window in the middle of the monitor.
func (w *Window) placeOnMonitor(m *Monitor) {
	mx, my := m.pixelPos()
	mode := m.platform.wl.mode
	w.platform.wl.posX = mx + max(0, (mode.Width-w.platform.wl.fbWidth)/2)
	w.platform.wl.posY = my + max(0, (mode.Height-w.platform.wl.fbHeight)/2)
}

// updatePosition keeps the position of the window on a monitor that shows
// the window.
func (w *Window) updatePosition() {
	outputs := w.platform.wl.outputs
	if len(outputs) == 0 {
		return
	}
	for _, m := range outputs {
		if m.containsPixel(w.platform.wl.posX, w.platform.wl.posY) {
			return
		}
	}
	// The newest output is where the window went.
	w.placeOnMonitor(outputs[len(outputs)-1])
}

// enterOutput handles a window that an output starts to show.
func (w *Window) enterOutput(m *Monitor) {
	if !slices.Contains(w.platform.wl.outputs, m) {
		w.platform.wl.outputs = append(w.platform.wl.outputs, m)
	}
	w.platform.wl.frame.setRefreshRate(m.platform.wl.mode.RefreshRate)
	w.updatePosition()
	w.updateScaleFromOutputs()
}

// leaveOutput handles a window that an output no longer shows.
func (w *Window) leaveOutput(m *Monitor) {
	i := slices.Index(w.platform.wl.outputs, m)
	if i < 0 {
		return
	}
	w.platform.wl.outputs = slices.Delete(w.platform.wl.outputs, i, i+1)
	w.updatePosition()
	w.updateScaleFromOutputs()
}

// updateScaleFromOutputs gives the window the largest scale of the outputs
// that show it. This is only needed with a compositor that does not tell
// the scale of a surface in another way.
func (w *Window) updateScaleFromOutputs() {
	if w.platform.wl.fractionalScale != 0 || wlProxyGetVersion(w.platform.wl.surface) >= 6 {
		return
	}
	var scale int
	for _, m := range w.platform.wl.outputs {
		scale = max(scale, m.platform.wl.scale)
	}
	if scale > 0 {
		w.setScale(uint32(scale) * wlScaleDenominator)
	}
}

var surfaceListener = newWLListener(
	surfaceHandleEnter,
	surfaceHandleLeave,
	surfaceHandlePreferredBufferScale,
	surfaceHandlePreferredBufferTransform,
)

func surfaceHandleEnter(data, surface uintptr, output uintptr) {
	w := _glfw.platformWindow.wl.windowsBySurface[surface]
	m := monitorFromOutput(output)
	if w == nil || m == nil {
		return
	}
	w.enterOutput(m)
}

func surfaceHandleLeave(data, surface uintptr, output uintptr) {
	w := _glfw.platformWindow.wl.windowsBySurface[surface]
	m := monitorFromOutput(output)
	if w == nil || m == nil {
		return
	}
	w.leaveOutput(m)
}

func surfaceHandlePreferredBufferScale(data, surface uintptr, factor int32) {
	w := _glfw.platformWindow.wl.windowsBySurface[surface]
	// The fractional scale is more exact, and it arrives in an event of its
	// own.
	if w == nil || w.platform.wl.fractionalScale != 0 || factor <= 0 {
		return
	}
	w.setScale(uint32(factor) * wlScaleDenominator)
}

func surfaceHandlePreferredBufferTransform(data, surface uintptr, transform uint32) {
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
