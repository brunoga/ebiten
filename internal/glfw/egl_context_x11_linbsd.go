// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2002-2006 Marcus Geelnard
// SPDX-FileCopyrightText: 2006-2019 Camilla Löwy <elmindreda@glfw.org>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build (freebsd || linux || netbsd) && !ebitenginewayland

package glfw

import (
	"fmt"
	"unsafe"
)

// This file holds the parts of the EGL context code that depend on X11. The
// Wayland platform has its own versions of these functions.

// eglConfigsNeedVisuals reports whether an EGLConfig is only usable when it
// has a native visual. An X11 window needs a Visual.
const eglConfigsNeedVisuals = true

// getEGLNativeDisplay returns the EGLDisplay of the X11 display.
func getEGLNativeDisplay() uintptr {
	return _glfw.platformContext.egl.GetDisplay(_glfw.platformWindow.display)
}

// eglNativeWindow returns the window handle that the EGL surface is created
// on.
func (w *Window) eglNativeWindow() _XID {
	return w.platform.handle
}

// isEGLConfigTransparent reports whether the Visual of the EGLConfig supports
// framebuffer transparency.
func isEGLConfigTransparent(config uintptr, visualID int32) bool {
	var vi _XVisualInfo
	vi.Visualid = _VisualID(visualID)
	var count int32
	visPtr := xGetVisualInfo(_glfw.platformWindow.display, _VisualIDMask, &vi, &count)
	if visPtr == 0 {
		return false
	}
	defer xFree(visPtr)
	return isVisualTransparentX11((*_XVisualInfo)(unsafe.Pointer(visPtr)).Visual)
}

// appendEGLPlatformSurfaceAttribs appends the window surface attributes that
// only this platform needs. X11 needs none.
func appendEGLPlatformSurfaceAttribs(attribs []int32, fbconfig *fbconfig) []int32 {
	return attribs
}

// chooseVisualEGL returns the Visual and depth of the chosen EGLConfig.
func chooseVisualEGL(wndconfig *wndconfig, ctxconfig *ctxconfig, fbconfig *fbconfig) (visual uintptr, depth int32, err error) {
	native, err := chooseEGLConfig(ctxconfig, fbconfig)
	if err != nil {
		return 0, 0, err
	}

	var visualID int32
	_glfw.platformContext.egl.GetConfigAttrib(_glfw.platformContext.egl.display, native, _EGL_NATIVE_VISUAL_ID, &visualID)

	var desired _XVisualInfo
	desired.Screen = int32(_glfw.platformWindow.screen)
	desired.Visualid = _VisualID(visualID)

	var count int32
	resultPtr := xGetVisualInfo(_glfw.platformWindow.display, _VisualScreenMask|_VisualIDMask, &desired, &count)
	if resultPtr == 0 {
		return 0, 0, fmt.Errorf("glfw: egl: failed to retrieve Visual for EGLConfig: %w", PlatformError)
	}
	defer xFree(resultPtr)

	result := (*_XVisualInfo)(unsafe.Pointer(resultPtr))
	visual = result.Visual
	depth = result.Depth

	return visual, depth, nil
}
