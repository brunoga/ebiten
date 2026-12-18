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
	"unsafe"

	"github.com/ebitengine/purego"
)

// This file binds libdecor, the library that draws window decorations for
// clients of compositors that draw none, such as GNOME. libdecor loads a
// plugin that does the drawing. The usual plugin draws with GTK, so that the
// title bar looks like the title bars of other applications.
//
// A window that libdecor decorates gives its xdg_surface and its
// xdg_toplevel to the library. The platform then talks to the frame of the
// library and no longer to the xdg-shell objects.

// Window states of libdecor, from libdecor.h.
const (
	libdecorWindowStateActive      = 1 << 0
	libdecorWindowStateMaximized   = 1 << 1
	libdecorWindowStateFullscreen  = 1 << 2
	libdecorWindowStateTiledLeft   = 1 << 3
	libdecorWindowStateTiledRight  = 1 << 4
	libdecorWindowStateTiledTop    = 1 << 5
	libdecorWindowStateTiledBottom = 1 << 6
	libdecorWindowStateSuspended   = 1 << 7
)

// libdecorActionResize is LIBDECOR_ACTION_RESIZE, the capability of a frame
// to be resized by the user.
const libdecorActionResize = 1 << 1

// libdecorState is the state of libdecor in the platform.
type libdecorState struct {
	handle  uintptr // dlopened libdecor
	context uintptr // struct libdecor*

	// The tables of C function pointers that the library keeps the address
	// of. They mirror struct libdecor_interface and struct
	// libdecor_frame_interface, which end in reserved entries.
	contextInterface *[11]uintptr
	frameInterface   *[14]uintptr

	new_                        func(display uintptr, iface unsafe.Pointer) uintptr
	unref                       func(context uintptr)
	dispatch                    func(context uintptr, timeout int32) int32
	decorate                    func(context uintptr, surface uintptr, iface unsafe.Pointer, userData uintptr) uintptr
	frameUnref                  func(frame uintptr)
	frameSetTitle               func(frame uintptr, title string)
	frameSetAppID               func(frame uintptr, appID string)
	frameSetCapabilities        func(frame uintptr, capabilities int32)
	frameUnsetCapabilities      func(frame uintptr, capabilities int32)
	frameSetMinContentSize      func(frame uintptr, width, height int32)
	frameSetMaxContentSize      func(frame uintptr, width, height int32)
	frameSetFullscreen          func(frame uintptr, output uintptr)
	frameUnsetFullscreen        func(frame uintptr)
	frameSetMaximized           func(frame uintptr)
	frameUnsetMaximized         func(frame uintptr)
	frameSetMinimized           func(frame uintptr)
	frameSetVisibility          func(frame uintptr, visible bool)
	frameMap                    func(frame uintptr)
	frameCommit                 func(frame uintptr, state uintptr, configuration uintptr)
	stateNew                    func(width, height int32) uintptr
	stateFree                   func(state uintptr)
	configurationGetContentSize func(configuration uintptr, frame uintptr, width, height *int32) bool
	configurationGetWindowState func(configuration uintptr, windowState *int32) bool
}

// initLibdecor loads libdecor and starts it on the display. It reports
// nothing when the library is missing or does not start, because the
// platform then draws plain decorations by itself.
func initLibdecor() {
	wl := &_glfw.platformWindow.wl
	ld := &wl.libdecor

	handle, err := purego.Dlopen("libdecor-0.so.0", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil || handle == 0 {
		return
	}

	complete := true
	register := func(fptr any, name string) {
		sym, err := purego.Dlsym(handle, name)
		if err != nil || sym == 0 {
			complete = false
			return
		}
		purego.RegisterFunc(fptr, sym)
	}
	register(&ld.new_, "libdecor_new")
	register(&ld.unref, "libdecor_unref")
	register(&ld.dispatch, "libdecor_dispatch")
	register(&ld.decorate, "libdecor_decorate")
	register(&ld.frameUnref, "libdecor_frame_unref")
	register(&ld.frameSetTitle, "libdecor_frame_set_title")
	register(&ld.frameSetAppID, "libdecor_frame_set_app_id")
	register(&ld.frameSetCapabilities, "libdecor_frame_set_capabilities")
	register(&ld.frameUnsetCapabilities, "libdecor_frame_unset_capabilities")
	register(&ld.frameSetMinContentSize, "libdecor_frame_set_min_content_size")
	register(&ld.frameSetMaxContentSize, "libdecor_frame_set_max_content_size")
	register(&ld.frameSetFullscreen, "libdecor_frame_set_fullscreen")
	register(&ld.frameUnsetFullscreen, "libdecor_frame_unset_fullscreen")
	register(&ld.frameSetMaximized, "libdecor_frame_set_maximized")
	register(&ld.frameUnsetMaximized, "libdecor_frame_unset_maximized")
	register(&ld.frameSetMinimized, "libdecor_frame_set_minimized")
	register(&ld.frameSetVisibility, "libdecor_frame_set_visibility")
	register(&ld.frameMap, "libdecor_frame_map")
	register(&ld.frameCommit, "libdecor_frame_commit")
	register(&ld.stateNew, "libdecor_state_new")
	register(&ld.stateFree, "libdecor_state_free")
	register(&ld.configurationGetContentSize, "libdecor_configuration_get_content_size")
	register(&ld.configurationGetWindowState, "libdecor_configuration_get_window_state")
	if !complete {
		_ = purego.Dlclose(handle)
		*ld = libdecorState{}
		return
	}

	ld.contextInterface = &[11]uintptr{
		purego.NewCallback(libdecorHandleError),
	}
	ld.frameInterface = &[14]uintptr{
		purego.NewCallback(libdecorFrameHandleConfigure),
		purego.NewCallback(libdecorFrameHandleClose),
		purego.NewCallback(libdecorFrameHandleCommit),
		purego.NewCallback(libdecorFrameHandleDismissPopup),
	}

	ld.context = ld.new_(wl.display, unsafe.Pointer(ld.contextInterface))
	if ld.context == 0 {
		_ = purego.Dlclose(handle)
		*ld = libdecorState{}
		return
	}
	ld.handle = handle

	// The library and its plugin finish their start with requests of their
	// own, which take two trips to the compositor to answer.
	for range 2 {
		ld.dispatch(ld.context, 0)
		wlDisplayRoundtrip(wl.display)
	}
	ld.dispatch(ld.context, 0)
}

// terminateLibdecor frees what initLibdecor has created. The library stays
// loaded, because its plugin registers types with GLib that cannot be
// registered again.
func terminateLibdecor() {
	ld := &_glfw.platformWindow.wl.libdecor
	if ld.context != 0 {
		ld.unref(ld.context)
	}
	*ld = libdecorState{}
}

func libdecorHandleError(context uintptr, code int32, message uintptr) {
	_glfw.errors = append(_glfw.errors, fmtLibdecorError(code, goString(message)))
}

func windowFromLibdecorFrame(frame uintptr) *Window {
	for _, window := range _glfw.windows {
		if window.platform.wl.decoration.libdecorFrame == frame {
			return window
		}
	}
	return nil
}

func libdecorFrameHandleConfigure(frame uintptr, configuration uintptr, userData uintptr) {
	ld := &_glfw.platformWindow.wl.libdecor
	w := windowFromLibdecorFrame(frame)
	if w == nil {
		return
	}

	var c wlConfigure
	var state int32
	if ld.configurationGetWindowState(configuration, &state) {
		c.activated = state&libdecorWindowStateActive != 0
		c.maximized = state&libdecorWindowStateMaximized != 0
		c.fullscreen = state&libdecorWindowStateFullscreen != 0
		c.suspended = state&libdecorWindowStateSuspended != 0
		const tiled = libdecorWindowStateTiledLeft | libdecorWindowStateTiledRight |
			libdecorWindowStateTiledTop | libdecorWindowStateTiledBottom
		c.mandatory = c.maximized || c.fullscreen || state&tiled != 0
	}

	// The library gives the size of the content, without the decorations.
	// It does not say whether the user is resizing the window, so the
	// platform follows every size that it gives.
	var width, height int32
	if ld.configurationGetContentSize(configuration, frame, &width, &height) {
		c.width = int(width)
		c.height = int(height)
		c.followSuggestion = true
	}

	w.applyConfigure(c)

	// The answer to a configuration is the state that the window now has.
	s := ld.stateNew(int32(w.platform.wl.width), int32(w.platform.wl.height))
	ld.frameCommit(frame, s, configuration)
	ld.stateFree(s)
	w.platform.wl.configured = true

	// The new state of the decorations takes effect with a commit of the
	// surface. A program that draws commits with each buffer swap, but a
	// program that waits would leave the decorations as they were.
	wlRequest(w.platform.wl.surface, wlSurfaceCommit)

	w.updateFocus()
}

func libdecorFrameHandleClose(frame uintptr, userData uintptr) {
	if w := windowFromLibdecorFrame(frame); w != nil {
		w.inputWindowCloseRequest()
	}
}

func libdecorFrameHandleCommit(frame uintptr, userData uintptr) {
	if w := windowFromLibdecorFrame(frame); w != nil {
		wlRequest(w.platform.wl.surface, wlSurfaceCommit)
	}
}

func libdecorFrameHandleDismissPopup(frame uintptr, seatName uintptr, userData uintptr) {
}

// createLibdecorFrame gives the surface to libdecor, which makes it a
// toplevel window with decorations.
func (w *Window) createLibdecorFrame() bool {
	wl := &_glfw.platformWindow.wl
	ld := &wl.libdecor
	d := &w.platform.wl.decoration

	d.libdecorFrame = ld.decorate(ld.context, w.platform.wl.surface, unsafe.Pointer(ld.frameInterface), 0)
	if d.libdecorFrame == 0 {
		return false
	}

	s := ld.stateNew(int32(w.platform.wl.width), int32(w.platform.wl.height))
	ld.frameCommit(d.libdecorFrame, s, 0)
	ld.stateFree(s)

	if w.platform.wl.appID != "" {
		ld.frameSetAppID(d.libdecorFrame, w.platform.wl.appID)
	}
	ld.frameSetTitle(d.libdecorFrame, w.platform.wl.title)
	return true
}

// libdecorCommitSize tells libdecor the size of the content after the
// program has changed it.
func (w *Window) libdecorCommitSize() {
	ld := &_glfw.platformWindow.wl.libdecor
	frame := w.platform.wl.decoration.libdecorFrame
	if frame == 0 {
		return
	}
	s := ld.stateNew(int32(w.platform.wl.width), int32(w.platform.wl.height))
	ld.frameCommit(frame, s, 0)
	ld.stateFree(s)
}
