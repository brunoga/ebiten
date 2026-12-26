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
	"fmt"
	"image"
	"os"
)

// This file lets one program run on X11 or on Wayland. It follows the design
// of GLFW 3.4: each platform fills a table of functions, the library chooses
// one table when it starts, and the shared core reaches the platform through
// the table.
//
// The shared core calls functions and methods whose names start with
// platform, as it does on Windows and macOS, where each of them exists once.
// Here each of them is a wrapper around the entry of the table. The
// functions of the X11 platform end in X11 and the functions of the Wayland
// platform end in Wayland.

// The platforms, with the values of GLFW_PLATFORM_X11 and
// GLFW_PLATFORM_WAYLAND.
const (
	PlatformWayland = 0x00060003
	PlatformX11     = 0x00060004
)

// platformEnvironmentVariable names the environment variable that chooses
// the platform. Its value is x11 or wayland.
const platformEnvironmentVariable = "EBITENGINE_GLFW_PLATFORM"

// platformFuncs is the table of functions of one platform.
type platformFuncs struct {
	// id is the platform, such as PlatformX11.
	id int

	// The parts of the EGL context code that depend on the window system.
	// eglConfigsNeedVisuals reports whether an EGLConfig is only usable when
	// it has a native visual.
	eglConfigsNeedVisuals   bool
	getEGLNativeDisplay     func() uintptr
	getEGLNativeWindow      func(w *Window) uintptr
	isEGLConfigTransparent  func(config uintptr, visualID int32) bool
	appendEGLSurfaceAttribs func(attribs []int32, fbconfig *fbconfig) []int32

	init                      func() error
	terminate                 func() error
	getMonitorPos             func(m *Monitor) (xpos, ypos int, ok bool)
	getMonitorContentScale    func(m *Monitor) (xscale, yscale float32, err error)
	getMonitorWorkarea        func(m *Monitor) (xpos, ypos, width, height int)
	appendVideoModes          func(m *Monitor, monitors []*VidMode) ([]*VidMode, error)
	getVideoMode              func(m *Monitor) (*VidMode, error)
	createWindow              func(w *Window, wndconfig *wndconfig, ctxconfig *ctxconfig, fbconfig_ *fbconfig) error
	destroyWindow             func(w *Window) error
	setWindowTitle            func(w *Window, title string) error
	setWindowIcon             func(w *Window, images []*Image) error
	getWindowPos              func(w *Window) (xpos, ypos int, err error)
	setWindowPos              func(w *Window, xpos, ypos int) error
	getWindowSize             func(w *Window) (width, height int, err error)
	setWindowSize             func(w *Window, width, height int) error
	setWindowSizeLimits       func(w *Window, minwidth, minheight, maxwidth, maxheight int) error
	setWindowAspectRatio      func(w *Window, numer, denom int) error
	getFramebufferSize        func(w *Window) (width, height int, err error)
	getWindowFrameSize        func(w *Window) (left, top, right, bottom int, err error)
	getWindowContentScale     func(w *Window) (xscale, yscale float32, err error)
	iconifyWindow             func(w *Window)
	restoreWindow             func(w *Window)
	maximizeWindow            func(w *Window) error
	maximizeSupported         func(w *Window) bool
	iconifySupported          func(w *Window) bool
	restoreSupported          func(w *Window) bool
	showWindow                func(w *Window)
	hideWindow                func(w *Window)
	requestWindowAttention    func(w *Window)
	focusWindow               func(w *Window) error
	setWindowMonitor          func(w *Window, monitor *Monitor, xpos, ypos, width, height, refreshRate int) error
	windowFocused             func(w *Window) bool
	windowIconified           func(w *Window) bool
	windowVisible             func(w *Window) bool
	windowMaximized           func(w *Window) bool
	windowHovered             func(w *Window) (bool, error)
	framebufferTransparent    func(w *Window) bool
	setWindowResizable        func(w *Window, enabled bool) error
	setWindowDecorated        func(w *Window, enabled bool) error
	setWindowFloating         func(w *Window, enabled bool) error
	setWindowMousePassthrough func(w *Window, enabled bool) error
	getWindowOpacity          func(w *Window) (float32, error)
	setWindowOpacity          func(w *Window, opacity float32) error
	setRawMouseMotion         func(w *Window, enabled bool) error
	rawMouseMotionSupported   func() bool
	pollEvents                func() error
	waitEvents                func() error
	waitEventsTimeout         func(timeout float64) error
	postEmptyEvent            func() error
	getCursorPos              func(w *Window) (xpos, ypos float64, err error)
	setCursorPos              func(w *Window, xpos, ypos float64) error
	setCursorMode             func(w *Window, mode int) error
	getScancodeName           func(scancode int) (string, error)
	getKeyScancode            func(key Key) int
	createCursor              func(c *Cursor, img *image.NRGBA, xhot, yhot int) error
	createStandardCursor      func(c *Cursor, shape StandardCursor) error
	destroyCursor             func(c *Cursor) error
	setCursor                 func(w *Window, cursor *Cursor) error
	setClipboardString        func(str string) error
	getClipboardString        func() (string, error)
}

// _platform is the table of the platform in use, or of the platform that
// was in use last. It is nil until Init has chosen a platform.
var _platform *platformFuncs

// GetPlatform returns the platform in use, such as PlatformX11, or 0 while
// the library is not initialized.
func GetPlatform() int {
	if _platform == nil || !_glfw.initialized {
		return 0
	}
	return _platform.id
}

// platformCandidates returns the platforms to try, in order. explicit
// reports whether the user asked for the platform, in which case there is
// one candidate and its failure is an error.
//
// This function is the one place that decides which platform a program
// gets.
func platformCandidates() (candidates []*platformFuncs, explicit bool, err error) {
	switch value := os.Getenv(platformEnvironmentVariable); value {
	case "":
	case "x11":
		return []*platformFuncs{x11PlatformFuncs()}, true, nil
	case "wayland":
		return []*platformFuncs{wlPlatformFuncs()}, true, nil
	default:
		// Init ignores ErrInvalidValue for a reason of its own, so this
		// mistake is reported as another error.
		return nil, false, fmt.Errorf("%w: %s must be x11 or wayland, not %q", ErrPlatform, platformEnvironmentVariable, value)
	}

	// A program in a Wayland session has the name of the Wayland display.
	// X11 stays as the fallback, because the session may have Xwayland.
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return []*platformFuncs{wlPlatformFuncs(), x11PlatformFuncs()}, false, nil
	}
	return []*platformFuncs{x11PlatformFuncs()}, false, nil
}

func platformInit() error {
	candidates, explicit, err := platformCandidates()
	if err != nil {
		return err
	}

	for i, candidate := range candidates {
		// The table is set before the platform starts, so that the shared
		// core can clean up after a platform that failed half way.
		_platform = candidate
		err := _platform.init()
		if err == nil {
			return nil
		}

		// The Wayland platform can be terminated at any point of its start,
		// so it closes what it has opened. The X11 platform cleans up after
		// a failed start as it always has.
		if candidate.id == PlatformWayland {
			_ = _platform.terminate()
			_glfw.platformWindow = platformLibraryWindowState{}
			_glfw.platformContext = platformLibraryContextState{}
			_glfw.monitors = nil
		}
		if explicit || i == len(candidates)-1 {
			return err
		}
		// The platform was only a guess, so the next one gets a clean start
		// and the user hears nothing of the failure.
	}
	return nil
}

func platformTerminate() error {
	if _platform == nil {
		return nil
	}
	// The table stays, as the state of a platform did before there was a
	// table, because the shared core may still call the platform.
	return _platform.terminate()
}

func (m *Monitor) platformGetMonitorPos() (xpos, ypos int, ok bool) {
	return _platform.getMonitorPos(m)
}

func (m *Monitor) platformGetMonitorContentScale() (xscale, yscale float32, err error) {
	return _platform.getMonitorContentScale(m)
}

func (m *Monitor) platformGetMonitorWorkarea() (xpos, ypos, width, height int) {
	return _platform.getMonitorWorkarea(m)
}

func (m *Monitor) platformAppendVideoModes(monitors []*VidMode) ([]*VidMode, error) {
	return _platform.appendVideoModes(m, monitors)
}

func (m *Monitor) platformGetVideoMode() (*VidMode, error) {
	return _platform.getVideoMode(m)
}

func (w *Window) platformCreateWindow(wndconfig *wndconfig, ctxconfig *ctxconfig, fbconfig_ *fbconfig) error {
	return _platform.createWindow(w, wndconfig, ctxconfig, fbconfig_)
}

func (w *Window) platformDestroyWindow() error {
	return _platform.destroyWindow(w)
}

func (w *Window) platformSetWindowTitle(title string) error {
	return _platform.setWindowTitle(w, title)
}

func (w *Window) platformSetWindowIcon(images []*Image) error {
	return _platform.setWindowIcon(w, images)
}

func (w *Window) platformGetWindowPos() (xpos, ypos int, err error) {
	return _platform.getWindowPos(w)
}

func (w *Window) platformSetWindowPos(xpos, ypos int) error {
	return _platform.setWindowPos(w, xpos, ypos)
}

func (w *Window) platformGetWindowSize() (width, height int, err error) {
	return _platform.getWindowSize(w)
}

func (w *Window) platformSetWindowSize(width, height int) error {
	return _platform.setWindowSize(w, width, height)
}

func (w *Window) platformSetWindowSizeLimits(minwidth, minheight, maxwidth, maxheight int) error {
	return _platform.setWindowSizeLimits(w, minwidth, minheight, maxwidth, maxheight)
}

func (w *Window) platformSetWindowAspectRatio(numer, denom int) error {
	return _platform.setWindowAspectRatio(w, numer, denom)
}

func (w *Window) platformGetFramebufferSize() (width, height int, err error) {
	return _platform.getFramebufferSize(w)
}

func (w *Window) platformGetWindowFrameSize() (left, top, right, bottom int, err error) {
	return _platform.getWindowFrameSize(w)
}

func (w *Window) platformGetWindowContentScale() (xscale, yscale float32, err error) {
	return _platform.getWindowContentScale(w)
}

func (w *Window) platformIconifyWindow() {
	_platform.iconifyWindow(w)
}

func (w *Window) platformRestoreWindow() {
	_platform.restoreWindow(w)
}

func (w *Window) platformMaximizeWindow() error {
	return _platform.maximizeWindow(w)
}

func (w *Window) platformMaximizeSupported() bool {
	return _platform.maximizeSupported(w)
}

func (w *Window) platformIconifySupported() bool {
	return _platform.iconifySupported(w)
}

func (w *Window) platformRestoreSupported() bool {
	return _platform.restoreSupported(w)
}

func (w *Window) platformShowWindow() {
	_platform.showWindow(w)
}

func (w *Window) platformHideWindow() {
	_platform.hideWindow(w)
}

func (w *Window) platformRequestWindowAttention() {
	_platform.requestWindowAttention(w)
}

func (w *Window) platformFocusWindow() error {
	return _platform.focusWindow(w)
}

func (w *Window) platformSetWindowMonitor(monitor *Monitor, xpos, ypos, width, height, refreshRate int) error {
	return _platform.setWindowMonitor(w, monitor, xpos, ypos, width, height, refreshRate)
}

func (w *Window) platformWindowFocused() bool {
	return _platform.windowFocused(w)
}

func (w *Window) platformWindowIconified() bool {
	return _platform.windowIconified(w)
}

func (w *Window) platformWindowVisible() bool {
	return _platform.windowVisible(w)
}

func (w *Window) platformWindowMaximized() bool {
	return _platform.windowMaximized(w)
}

func (w *Window) platformWindowHovered() (bool, error) {
	return _platform.windowHovered(w)
}

func (w *Window) platformFramebufferTransparent() bool {
	return _platform.framebufferTransparent(w)
}

func (w *Window) platformSetWindowResizable(enabled bool) error {
	return _platform.setWindowResizable(w, enabled)
}

func (w *Window) platformSetWindowDecorated(enabled bool) error {
	return _platform.setWindowDecorated(w, enabled)
}

func (w *Window) platformSetWindowFloating(enabled bool) error {
	return _platform.setWindowFloating(w, enabled)
}

func (w *Window) platformSetWindowMousePassthrough(enabled bool) error {
	return _platform.setWindowMousePassthrough(w, enabled)
}

func (w *Window) platformGetWindowOpacity() (float32, error) {
	return _platform.getWindowOpacity(w)
}

func (w *Window) platformSetWindowOpacity(opacity float32) error {
	return _platform.setWindowOpacity(w, opacity)
}

func (w *Window) platformSetRawMouseMotion(enabled bool) error {
	return _platform.setRawMouseMotion(w, enabled)
}

func platformRawMouseMotionSupported() bool {
	return _platform.rawMouseMotionSupported()
}

func platformPollEvents() error {
	return _platform.pollEvents()
}

func platformWaitEvents() error {
	return _platform.waitEvents()
}

func platformWaitEventsTimeout(timeout float64) error {
	return _platform.waitEventsTimeout(timeout)
}

func platformPostEmptyEvent() error {
	return _platform.postEmptyEvent()
}

func (w *Window) platformGetCursorPos() (xpos, ypos float64, err error) {
	return _platform.getCursorPos(w)
}

func (w *Window) platformSetCursorPos(xpos, ypos float64) error {
	return _platform.setCursorPos(w, xpos, ypos)
}

func (w *Window) platformSetCursorMode(mode int) error {
	return _platform.setCursorMode(w, mode)
}

func platformGetScancodeName(scancode int) (string, error) {
	return _platform.getScancodeName(scancode)
}

func platformGetKeyScancode(key Key) int {
	return _platform.getKeyScancode(key)
}

func (c *Cursor) platformCreateCursor(img *image.NRGBA, xhot, yhot int) error {
	return _platform.createCursor(c, img, xhot, yhot)
}

func (c *Cursor) platformCreateStandardCursor(shape StandardCursor) error {
	return _platform.createStandardCursor(c, shape)
}

func (c *Cursor) platformDestroyCursor() error {
	return _platform.destroyCursor(c)
}

func (w *Window) platformSetCursor(cursor *Cursor) error {
	return _platform.setCursor(w, cursor)
}

func platformSetClipboardString(str string) error {
	return _platform.setClipboardString(str)
}

func platformGetClipboardString() (string, error) {
	return _platform.getClipboardString()
}
