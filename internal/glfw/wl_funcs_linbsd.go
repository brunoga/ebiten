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

// wlPlatformFuncs returns the table of functions of the Wayland platform.
func wlPlatformFuncs() *platformFuncs {
	return &platformFuncs{
		id: PlatformWayland,

		// Wayland has no visuals, and some drivers report none.
		eglConfigsNeedVisuals:   false,
		getEGLNativeDisplay:     getEGLNativeDisplayWayland,
		getEGLNativeWindow:      getEGLNativeWindowWayland,
		isEGLConfigTransparent:  isEGLConfigTransparentWayland,
		appendEGLSurfaceAttribs: appendEGLSurfaceAttribsWayland,

		init:                      platformInitWayland,
		terminate:                 platformTerminateWayland,
		getMonitorPos:             (*Monitor).platformGetMonitorPosWayland,
		getMonitorContentScale:    (*Monitor).platformGetMonitorContentScaleWayland,
		getMonitorWorkarea:        (*Monitor).platformGetMonitorWorkareaWayland,
		appendVideoModes:          (*Monitor).platformAppendVideoModesWayland,
		getVideoMode:              (*Monitor).platformGetVideoModeWayland,
		createWindow:              (*Window).platformCreateWindowWayland,
		destroyWindow:             (*Window).platformDestroyWindowWayland,
		setWindowTitle:            (*Window).platformSetWindowTitleWayland,
		setWindowIcon:             (*Window).platformSetWindowIconWayland,
		getWindowPos:              (*Window).platformGetWindowPosWayland,
		setWindowPos:              (*Window).platformSetWindowPosWayland,
		getWindowSize:             (*Window).platformGetWindowSizeWayland,
		setWindowSize:             (*Window).platformSetWindowSizeWayland,
		setWindowSizeLimits:       (*Window).platformSetWindowSizeLimitsWayland,
		setWindowAspectRatio:      (*Window).platformSetWindowAspectRatioWayland,
		getFramebufferSize:        (*Window).platformGetFramebufferSizeWayland,
		getWindowFrameSize:        (*Window).platformGetWindowFrameSizeWayland,
		getWindowContentScale:     (*Window).platformGetWindowContentScaleWayland,
		iconifyWindow:             (*Window).platformIconifyWindowWayland,
		restoreWindow:             (*Window).platformRestoreWindowWayland,
		maximizeWindow:            (*Window).platformMaximizeWindowWayland,
		maximizeSupported:         (*Window).platformMaximizeSupportedWayland,
		iconifySupported:          (*Window).platformIconifySupportedWayland,
		restoreSupported:          (*Window).platformRestoreSupportedWayland,
		showWindow:                (*Window).platformShowWindowWayland,
		hideWindow:                (*Window).platformHideWindowWayland,
		requestWindowAttention:    (*Window).platformRequestWindowAttentionWayland,
		focusWindow:               (*Window).platformFocusWindowWayland,
		setWindowMonitor:          (*Window).platformSetWindowMonitorWayland,
		windowFocused:             (*Window).platformWindowFocusedWayland,
		windowIconified:           (*Window).platformWindowIconifiedWayland,
		windowVisible:             (*Window).platformWindowVisibleWayland,
		windowMaximized:           (*Window).platformWindowMaximizedWayland,
		windowHovered:             (*Window).platformWindowHoveredWayland,
		framebufferTransparent:    (*Window).platformFramebufferTransparentWayland,
		setWindowResizable:        (*Window).platformSetWindowResizableWayland,
		setWindowDecorated:        (*Window).platformSetWindowDecoratedWayland,
		setWindowFloating:         (*Window).platformSetWindowFloatingWayland,
		setWindowMousePassthrough: (*Window).platformSetWindowMousePassthroughWayland,
		getWindowOpacity:          (*Window).platformGetWindowOpacityWayland,
		setWindowOpacity:          (*Window).platformSetWindowOpacityWayland,
		setRawMouseMotion:         (*Window).platformSetRawMouseMotionWayland,
		rawMouseMotionSupported:   platformRawMouseMotionSupportedWayland,
		pollEvents:                platformPollEventsWayland,
		waitEvents:                platformWaitEventsWayland,
		waitEventsTimeout:         platformWaitEventsTimeoutWayland,
		postEmptyEvent:            platformPostEmptyEventWayland,
		getCursorPos:              (*Window).platformGetCursorPosWayland,
		setCursorPos:              (*Window).platformSetCursorPosWayland,
		setCursorMode:             (*Window).platformSetCursorModeWayland,
		getScancodeName:           platformGetScancodeNameWayland,
		getKeyScancode:            platformGetKeyScancodeWayland,
		createCursor:              (*Cursor).platformCreateCursorWayland,
		createStandardCursor:      (*Cursor).platformCreateStandardCursorWayland,
		destroyCursor:             (*Cursor).platformDestroyCursorWayland,
		setCursor:                 (*Window).platformSetCursorWayland,
		setClipboardString:        platformSetClipboardStringWayland,
		getClipboardString:        platformGetClipboardStringWayland,
	}
}
