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

// x11PlatformFuncs returns the table of functions of the X11 platform.
func x11PlatformFuncs() *platformFuncs {
	return &platformFuncs{
		id: PlatformX11,

		eglConfigsNeedVisuals:   true,
		getEGLNativeDisplay:     getEGLNativeDisplayX11,
		getEGLNativeWindow:      getEGLNativeWindowX11,
		isEGLConfigTransparent:  isEGLConfigTransparentX11,
		appendEGLSurfaceAttribs: appendEGLSurfaceAttribsX11,

		init:                      platformInitX11,
		terminate:                 platformTerminateX11,
		getMonitorPos:             (*Monitor).platformGetMonitorPosX11,
		getMonitorContentScale:    (*Monitor).platformGetMonitorContentScaleX11,
		getMonitorWorkarea:        (*Monitor).platformGetMonitorWorkareaX11,
		appendVideoModes:          (*Monitor).platformAppendVideoModesX11,
		getVideoMode:              (*Monitor).platformGetVideoModeX11,
		createWindow:              (*Window).platformCreateWindowX11,
		destroyWindow:             (*Window).platformDestroyWindowX11,
		setWindowTitle:            (*Window).platformSetWindowTitleX11,
		setWindowIcon:             (*Window).platformSetWindowIconX11,
		getWindowPos:              (*Window).platformGetWindowPosX11,
		setWindowPos:              (*Window).platformSetWindowPosX11,
		getWindowSize:             (*Window).platformGetWindowSizeX11,
		setWindowSize:             (*Window).platformSetWindowSizeX11,
		setWindowSizeLimits:       (*Window).platformSetWindowSizeLimitsX11,
		setWindowAspectRatio:      (*Window).platformSetWindowAspectRatioX11,
		getFramebufferSize:        (*Window).platformGetFramebufferSizeX11,
		getWindowFrameSize:        (*Window).platformGetWindowFrameSizeX11,
		getWindowContentScale:     (*Window).platformGetWindowContentScaleX11,
		iconifyWindow:             (*Window).platformIconifyWindowX11,
		restoreWindow:             (*Window).platformRestoreWindowX11,
		maximizeWindow:            (*Window).platformMaximizeWindowX11,
		maximizeSupported:         (*Window).platformMaximizeSupportedX11,
		iconifySupported:          (*Window).platformIconifySupportedX11,
		restoreSupported:          (*Window).platformRestoreSupportedX11,
		showWindow:                (*Window).platformShowWindowX11,
		hideWindow:                (*Window).platformHideWindowX11,
		requestWindowAttention:    (*Window).platformRequestWindowAttentionX11,
		focusWindow:               (*Window).platformFocusWindowX11,
		setWindowMonitor:          (*Window).platformSetWindowMonitorX11,
		windowFocused:             (*Window).platformWindowFocusedX11,
		windowIconified:           (*Window).platformWindowIconifiedX11,
		windowVisible:             (*Window).platformWindowVisibleX11,
		windowMaximized:           (*Window).platformWindowMaximizedX11,
		windowHovered:             (*Window).platformWindowHoveredX11,
		framebufferTransparent:    (*Window).platformFramebufferTransparentX11,
		setWindowResizable:        (*Window).platformSetWindowResizableX11,
		setWindowDecorated:        (*Window).platformSetWindowDecoratedX11,
		setWindowFloating:         (*Window).platformSetWindowFloatingX11,
		setWindowMousePassthrough: (*Window).platformSetWindowMousePassthroughX11,
		getWindowOpacity:          (*Window).platformGetWindowOpacityX11,
		setWindowOpacity:          (*Window).platformSetWindowOpacityX11,
		setRawMouseMotion:         (*Window).platformSetRawMouseMotionX11,
		rawMouseMotionSupported:   platformRawMouseMotionSupportedX11,
		pollEvents:                platformPollEventsX11,
		waitEvents:                platformWaitEventsX11,
		waitEventsTimeout:         platformWaitEventsTimeoutX11,
		postEmptyEvent:            platformPostEmptyEventX11,
		getCursorPos:              (*Window).platformGetCursorPosX11,
		setCursorPos:              (*Window).platformSetCursorPosX11,
		setCursorMode:             (*Window).platformSetCursorModeX11,
		getScancodeName:           platformGetScancodeNameX11,
		getKeyScancode:            platformGetKeyScancodeX11,
		createCursor:              (*Cursor).platformCreateCursorX11,
		createStandardCursor:      (*Cursor).platformCreateStandardCursorX11,
		destroyCursor:             (*Cursor).platformDestroyCursorX11,
		setCursor:                 (*Window).platformSetCursorX11,
		setClipboardString:        platformSetClipboardStringX11,
		getClipboardString:        platformGetClipboardStringX11,
	}
}
