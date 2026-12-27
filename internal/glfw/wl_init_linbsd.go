// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2014 Jonas Ådahl <jadahl@gmail.com>
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

import (
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// wlBind binds a global of the registry and returns the proxy.
func wlBind(name uint32, iface uintptr, version uint32) uintptr {
	// The request has the signature "usun". The library sends the name of
	// the interface and the version for the untyped new_id by itself, but
	// the array must still hold them.
	//
	// The version is also limited by the one that the interface has in the
	// library that is loaded. The core interfaces come from that library,
	// which may be older than the compositor. An object of a version that the
	// library does not know would get events that the library cannot decode,
	// and the library ends the connection on the first of them. An interface
	// of a protocol extension is Go memory, which must not be reached through
	// an integer address, and the platform defines it at the version it
	// handles anyway.
	if _, ok := wlExtensionInterfaceNames[iface]; !ok {
		if v := (*wlInterface)(unsafe.Pointer(iface)).version; v > 0 && version > uint32(v) {
			version = uint32(v)
		}
	}
	ifaceName := wlInterfaceName(iface)
	args := []wlArgument{wlUint(name), wlArgument(ifaceName), wlUint(version), wlNewID}
	return wlMarshal(_glfw.platformWindow.wl.registry, wlRegistryBind, iface, version, 0, args)
}

var registryListener = newWLListener(registryHandleGlobal, registryHandleGlobalRemove)

func registryHandleGlobal(data, registry uintptr, name uint32, iface uintptr, version uint32) {
	wl := &_glfw.platformWindow.wl

	switch goString(iface) {
	case "wl_compositor":
		wl.compositor = wlBind(name, wlCompositorInterface, min(version, wlCompositorMaxVersion))
	case "wl_seat":
		if wl.seat == 0 {
			wl.seat = wlBind(name, wlSeatInterface, min(version, wlSeatMaxVersion))
			wlAddListener(wl.seat, seatListener)
			createDataDevice()
			createTextInput()
		}
	case "wl_output":
		addOutput(name, version)
	case "xdg_wm_base":
		wl.wmBase = wlBind(name, xdgWmBaseInterface.addr(), min(version, xdgWmBaseMaxVersion))
		wlAddListener(wl.wmBase, wmBaseListener)
	case "wp_viewporter":
		wl.viewporter = wlBind(name, wpViewporterInterface.addr(), min(version, wpViewporterMaxVersion))
	case "wp_commit_timing_manager_v1":
		wl.commitTimingManager = wlBind(name, wpCommitTimingManagerInterface.addr(), min(version, wpCommitTimingManagerMaxVersion))
	case "wp_fractional_scale_manager_v1":
		wl.fractionalScaleManager = wlBind(name, wpFractionalScaleManagerInterface.addr(), min(version, wpFractionalScaleMaxVersion))
	case "zxdg_output_manager_v1":
		wl.xdgOutputManager = wlBind(name, zxdgOutputManagerInterface.addr(), min(version, zxdgOutputManagerMaxVersion))
		// The outputs that came before the manager get their xdg_output now.
		for _, monitor := range wl.outputs {
			monitor.addXdgOutput()
		}
	case "wl_data_device_manager":
		wl.clipboard.manager = wlBind(name, wlDataDeviceManagerInterface, min(version, wlDataDeviceManagerMaxVersion))
		createDataDevice()
	case "zwp_pointer_constraints_v1":
		wl.pointerConstraints = wlBind(name, zwpPointerConstraintsInterface.addr(), min(version, zwpPointerConstraintsMaxVersion))
	case "zwp_relative_pointer_manager_v1":
		wl.relativePointerManager = wlBind(name, zwpRelativePointerManagerInterface.addr(), min(version, zwpRelativePointerMaxVersion))
	case "zwp_text_input_manager_v3":
		wl.textInput.manager = wlBind(name, zwpTextInputManagerInterface.addr(), min(version, zwpTextInputManagerMaxVersion))
		createTextInput()
	case "wl_subcompositor":
		wl.subcompositor = wlBind(name, wlSubcompositorInterface, min(version, wlSubcompositorMaxVersion))
	case "wl_shm":
		wl.shm = wlBind(name, wlShmInterface, min(version, wlShmMaxVersion))
	case "zxdg_decoration_manager_v1":
		wl.decorationManager = wlBind(name, zxdgDecorationManagerInterface.addr(), min(version, zxdgDecorationManagerMaxVersion))
	case "wp_single_pixel_buffer_manager_v1":
		wl.singlePixelManager = wlBind(name, wpSinglePixelBufferInterface.addr(), min(version, wpSinglePixelBufferMaxVersion))
	case "wp_cursor_shape_manager_v1":
		wl.cursorShapeManager = wlBind(name, wpCursorShapeManagerInterface.addr(), min(version, wpCursorShapeManagerMaxVersion))
		createCursorShapeDevice()
	}
}

func registryHandleGlobalRemove(data, registry uintptr, name uint32) {
	removeOutput(name)
}

var wmBaseListener = newWLListener(wmBaseHandlePing)

func wmBaseHandlePing(data, wmBase uintptr, serial uint32) {
	wlRequest(wmBase, xdgWmBasePong, wlUint(serial))
}

func platformInitWayland() error {
	wl := &_glfw.platformWindow.wl

	if err := loadWaylandLibraries(); err != nil {
		return err
	}
	initWaylandProtocols()

	wl.display = wlDisplayConnect(0)
	if wl.display == 0 {
		return fmt.Errorf("%w: wayland: failed to connect to the display", ErrPlatformUnavailable)
	}

	wl.windowsBySurface = map[uintptr]*Window{}
	createKeyTablesWayland()
	if err := initXkb(); err != nil {
		return err
	}

	if err := unix.Pipe2(wl.emptyEventPipe[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		return fmt.Errorf("%w: wayland: failed to create the empty event pipe: %v", ErrPlatform, err)
	}

	// The display is a proxy of version 0, and the registry inherits that
	// version, as in the code that wayland-scanner generates.
	wl.registry = wlMarshal(wl.display, wlDisplayGetRegistry, wlRegistryInterface, 0, 0, []wlArgument{wlNewID})
	if wl.registry == 0 {
		return fmt.Errorf("%w: wayland: failed to get the registry", ErrPlatform)
	}
	wlAddListener(wl.registry, registryListener)

	// The first roundtrip receives the globals. The second one receives the
	// first events of the objects that the first one has bound, which
	// includes the seat capabilities and the outputs. The third one receives
	// the events of the objects that the second one has created.
	for range 3 {
		if wlDisplayRoundtrip(wl.display) < 0 {
			return fmt.Errorf("%w: wayland: failed to talk to the compositor", ErrPlatform)
		}
	}

	if wl.compositor == 0 {
		return fmt.Errorf("%w: wayland: the compositor has no wl_compositor", ErrPlatform)
	}
	if wl.wmBase == 0 {
		return fmt.Errorf("%w: wayland: the compositor has no xdg_wm_base", ErrPlatform)
	}

	// A compositor without an output, or a system on which EGL does not work
	// on Wayland, cannot show a window. Both are found here, where the caller
	// can still choose X11, and not when the first window is created.
	if len(wl.outputs) == 0 {
		return fmt.Errorf("%w: wayland: the compositor has no output", ErrPlatformUnavailable)
	}
	if err := initEGL(); err != nil {
		return err
	}

	initDecorations()

	return nil
}

func platformTerminateWayland() error {
	wl := &_glfw.platformWindow.wl

	terminateEGL()

	if wl.display == 0 {
		return nil
	}

	for _, monitor := range wl.outputs {
		monitor.destroyOutput()
	}
	wl.outputs = nil

	if wl.cursorShapeDevice != 0 {
		wlDestroyRequest(wl.cursorShapeDevice, wpCursorShapeDeviceDestroy)
		wl.cursorShapeDevice = 0
	}
	if wl.cursorShapeManager != 0 {
		wlDestroyRequest(wl.cursorShapeManager, wpCursorShapeManagerDestroy)
	}
	if wl.pointer != 0 {
		releaseSeatDevice(wl.pointer, wlPointerRelease)
	}
	if wl.keyboard != 0 {
		releaseSeatDevice(wl.keyboard, wlKeyboardRelease)
	}
	if wl.touch != 0 {
		releaseSeatDevice(wl.touch, wlTouchRelease)
	}
	if wl.seat != 0 {
		if wlProxyGetVersion(wl.seat) >= 5 {
			wlDestroyRequest(wl.seat, wlSeatRelease)
		} else {
			wlProxyDestroy(wl.seat)
		}
	}
	terminateTextInput()
	terminateCursors()
	terminateLibdecor()
	terminateClipboard()
	if wl.decorationManager != 0 {
		wlDestroyRequest(wl.decorationManager, zxdgDecorationManagerDestroy)
	}
	if wl.singlePixelManager != 0 {
		wlDestroyRequest(wl.singlePixelManager, wpSinglePixelBufferManagerDestroy)
	}
	if wl.shm != 0 {
		wlProxyDestroy(wl.shm)
	}
	if wl.subcompositor != 0 {
		wlDestroyRequest(wl.subcompositor, wlSubcompositorDestroy)
	}
	if wl.xdgOutputManager != 0 {
		wlDestroyRequest(wl.xdgOutputManager, zxdgOutputManagerDestroy)
	}
	if wl.fractionalScaleManager != 0 {
		wlDestroyRequest(wl.fractionalScaleManager, wpFractionalScaleManagerDestroy)
	}
	if wl.viewporter != 0 {
		wlDestroyRequest(wl.viewporter, wpViewporterDestroy)
	}
	if wl.commitTimingManager != 0 {
		wlDestroyRequest(wl.commitTimingManager, wpCommitTimingManagerDestroy)
	}
	if wl.wmBase != 0 {
		wlDestroyRequest(wl.wmBase, xdgWmBaseDestroy)
	}
	if wl.compositor != 0 {
		wlProxyDestroy(wl.compositor)
	}
	if wl.registry != 0 {
		wlProxyDestroy(wl.registry)
	}

	terminateXkb()

	wlFlushDisplay(wl.display)
	wlDisplayDisconnect(wl.display)
	wl.display = 0

	if wl.emptyEventPipe[0] != 0 || wl.emptyEventPipe[1] != 0 {
		_ = unix.Close(wl.emptyEventPipe[0])
		_ = unix.Close(wl.emptyEventPipe[1])
		wl.emptyEventPipe = [2]int{}
	}

	return nil
}

// handleEvents reads and dispatches the events of the display. It waits for
// events for at most the given number of milliseconds, or without a limit
// when the timeout is negative.
func handleEvents(timeout int) error {
	wl := &_glfw.platformWindow.wl

	// These send requests, and libdecor may wait for the compositor in
	// them, which must happen before this thread announces a read.
	sendPendingUnfullscreen()
	updateTextInput()

	// The other threads of the process may read the display too, as the
	// EGL library does when it swaps buffers. wl_display_prepare_read
	// announces the intention to read, and fails while the queue of this
	// thread still has events.
	for wlDisplayPrepareRead(wl.display) != 0 {
		if wlDisplayDispatchPending(wl.display) < 0 {
			return connectionLost()
		}
	}

	// The compositor only answers requests that it has received.
	if err := flushDisplay(); err != nil {
		wlDisplayCancelRead(wl.display)
		return err
	}

	// A held key repeats on time even when no event arrives, so the wait
	// ends when the next repeat is due.
	if d, ok := wl.repeat.wait(time.Now()); ok {
		ms := int((d + time.Millisecond - 1) / time.Millisecond)
		if timeout < 0 || ms < timeout {
			timeout = ms
		}
	}

	fds := []unix.PollFd{
		{Fd: wlDisplayGetFd(wl.display), Events: unix.POLLIN},
		{Fd: int32(wl.emptyEventPipe[0]), Events: unix.POLLIN},
	}
	for {
		_, err := unix.Poll(fds, timeout)
		if errors.Is(err, unix.EINTR) {
			// The Go runtime interrupts system calls with signals. A wait
			// starts again, and a poll without a timeout has its answer.
			if timeout != 0 {
				continue
			}
		}
		break
	}

	if fds[0].Revents&unix.POLLIN != 0 {
		if wlDisplayReadEvents(wl.display) < 0 {
			return connectionLost()
		}
	} else {
		wlDisplayCancelRead(wl.display)
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
			return connectionLost()
		}
	}

	if fds[1].Revents&unix.POLLIN != 0 {
		var buf [64]byte
		for {
			n, err := unix.Read(wl.emptyEventPipe[0], buf[:])
			if n <= 0 || err != nil {
				break
			}
		}
	}

	if wlDisplayDispatchPending(wl.display) < 0 {
		return connectionLost()
	}
	if wl.libdecor.context != 0 {
		// This also runs the main loop of the plugin that draws the
		// decorations.
		wl.libdecor.dispatch(wl.libdecor.context, 0)
	}
	fireKeyRepeats()
	return flushDisplay()
}

// connectionLost handles a fatal error of the display connection. The
// connection cannot be used again, so every window is asked to close once,
// and every later call reports the error.
func connectionLost() error {
	wl := &_glfw.platformWindow.wl
	if !wl.lost {
		wl.lost = true
		for _, window := range _glfw.windows {
			window.inputWindowCloseRequest()
		}
	}
	return fmt.Errorf("%w: wayland: the connection to the compositor was lost", ErrPlatform)
}

func platformPollEventsWayland() error {
	return handleEvents(0)
}

func platformWaitEventsWayland() error {
	return handleEvents(-1)
}

func platformWaitEventsTimeoutWayland(timeout float64) error {
	return handleEvents(int(math.Ceil(timeout * 1000)))
}

func platformPostEmptyEventWayland() error {
	for {
		_, err := unix.Write(_glfw.platformWindow.wl.emptyEventPipe[1], []byte{0})
		if errors.Is(err, unix.EINTR) {
			continue
		}
		// A full pipe already wakes the waiting thread.
		return nil
	}
}
