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
	"errors"
	"fmt"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// This file binds libwayland-client and libwayland-egl with purego. The C
// headers define most requests as inline functions around the variadic
// wl_proxy_marshal_flags. A variadic function cannot be called portably
// without cgo, so this file uses wl_proxy_marshal_array_flags, which takes the
// arguments as an array of union wl_argument.

// wlInterface mirrors struct wl_interface.
type wlInterface struct {
	_           structs.HostLayout
	name        uintptr // const char*
	version     int32
	methodCount int32
	methods     uintptr // const struct wl_message*
	eventCount  int32
	events      uintptr // const struct wl_message*
}

// wlMessage mirrors struct wl_message.
type wlMessage struct {
	_         structs.HostLayout
	name      uintptr // const char*
	signature uintptr // const char*
	types     uintptr // const struct wl_interface**
}

// wlArray mirrors struct wl_array.
type wlArray struct {
	_     structs.HostLayout
	size  uintptr
	alloc uintptr
	data  uintptr
}

// wlArgument mirrors union wl_argument. Every member of the union fits in a
// pointer, so the union has the size of a pointer.
type wlArgument uintptr

// wlInt returns an argument that holds a signed integer or a wl_fixed_t.
func wlInt(v int32) wlArgument {
	var a wlArgument
	*(*int32)(unsafe.Pointer(&a)) = v
	return a
}

// wlUint returns an argument that holds an unsigned integer.
func wlUint(v uint32) wlArgument {
	var a wlArgument
	*(*uint32)(unsafe.Pointer(&a)) = v
	return a
}

// wlObject returns an argument that holds an object, or no object when the
// proxy is 0.
func wlObject(proxy uintptr) wlArgument {
	return wlArgument(proxy)
}

// wlNewID is the argument for a new object. The library fills in the ID.
const wlNewID = wlArgument(0)

// wlMarshalFlagDestroy is WL_MARSHAL_FLAG_DESTROY. With this flag the library
// destroys the proxy after it has sent the request.
const wlMarshalFlagDestroy = 1 << 0

var (
	wlDisplayConnect         func(name uintptr) uintptr
	wlDisplayDisconnect      func(display uintptr)
	wlDisplayGetFd           func(display uintptr) int32
	wlDisplayFlush           func(display uintptr) int32
	wlDisplayGetError        func(display uintptr) int32
	wlDisplayRoundtrip       func(display uintptr) int32
	wlDisplayDispatchPending func(display uintptr) int32
	wlDisplayPrepareRead     func(display uintptr) int32
	wlDisplayReadEvents      func(display uintptr) int32
	wlDisplayCancelRead      func(display uintptr)

	wlDisplayCreateQueue          func(display uintptr) uintptr
	wlDisplayPrepareReadQueue     func(display uintptr, queue uintptr) int32
	wlDisplayDispatchQueuePending func(display uintptr, queue uintptr) int32
	wlEventQueueDestroy           func(queue uintptr)
	wlProxyCreateWrapper          func(proxy uintptr) uintptr
	wlProxyWrapperDestroy         func(wrapper uintptr)
	wlProxySetQueue               func(proxy uintptr, queue uintptr)

	wlProxyMarshalArrayFlags func(proxy uintptr, opcode uint32, iface uintptr, version uint32, flags uint32, args unsafe.Pointer) uintptr
	wlProxyAddListener       func(proxy uintptr, implementation uintptr, data uintptr) int32
	wlProxyGetVersion        func(proxy uintptr) uint32
	wlProxyDestroy           func(proxy uintptr)

	wlEGLWindowCreate  func(surface uintptr, width, height int32) uintptr
	wlEGLWindowDestroy func(eglWindow uintptr)
	wlEGLWindowResize  func(eglWindow uintptr, width, height, dx, dy int32)
)

// The core interfaces are data symbols of libwayland-client. Each variable
// holds the address of a struct wl_interface.
var (
	wlRegistryInterface   uintptr
	wlCompositorInterface uintptr
	wlSurfaceInterface    uintptr
	wlRegionInterface     uintptr
	wlSeatInterface       uintptr
	wlOutputInterface     uintptr
	wlPointerInterface    uintptr
	wlKeyboardInterface   uintptr
	wlTouchInterface      uintptr

	wlCallbackInterface uintptr

	wlDataDeviceManagerInterface uintptr
	wlDataDeviceInterface        uintptr
	wlDataSourceInterface        uintptr
	wlDataOfferInterface         uintptr

	wlSubcompositorInterface uintptr
	wlSubsurfaceInterface    uintptr
	wlShmInterface           uintptr
	wlShmPoolInterface       uintptr
	wlBufferInterface        uintptr
)

// loadWaylandLibraries opens libwayland-client and libwayland-egl and
// registers the functions and data symbols that the platform uses.
//
// The libraries are never closed. The interfaces of the protocols in
// wl_protocols_linbsd.go hold the addresses of the core interfaces, which
// are data of libwayland-client, and they are built only once.
func loadWaylandLibraries() error {
	wl := &_glfw.platformWindow.wl

	var err error
	for _, name := range []string{"libwayland-client.so.0", "libwayland-client.so"} {
		wl.clientHandle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err == nil {
			break
		}
	}
	if wl.clientHandle == 0 {
		return fmt.Errorf("%w: wayland: failed to load libwayland-client: %v", ErrPlatformUnavailable, err)
	}

	for _, name := range []string{"libwayland-egl.so.1", "libwayland-egl.so"} {
		wl.eglHandle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err == nil {
			break
		}
	}
	if wl.eglHandle == 0 {
		return fmt.Errorf("%w: wayland: failed to load libwayland-egl: %v", ErrPlatformUnavailable, err)
	}

	var missing string
	register := func(fptr any, handle uintptr, name string) {
		sym, err := purego.Dlsym(handle, name)
		if err != nil || sym == 0 {
			if missing == "" {
				missing = name
			}
			return
		}
		purego.RegisterFunc(fptr, sym)
	}
	data := func(ptr *uintptr, name string) {
		sym, err := purego.Dlsym(wl.clientHandle, name)
		if err != nil || sym == 0 {
			if missing == "" {
				missing = name
			}
			return
		}
		*ptr = sym
	}

	register(&wlDisplayConnect, wl.clientHandle, "wl_display_connect")
	register(&wlDisplayDisconnect, wl.clientHandle, "wl_display_disconnect")
	register(&wlDisplayGetFd, wl.clientHandle, "wl_display_get_fd")
	register(&wlDisplayFlush, wl.clientHandle, "wl_display_flush")
	register(&wlDisplayGetError, wl.clientHandle, "wl_display_get_error")
	register(&wlDisplayRoundtrip, wl.clientHandle, "wl_display_roundtrip")
	register(&wlDisplayDispatchPending, wl.clientHandle, "wl_display_dispatch_pending")
	register(&wlDisplayPrepareRead, wl.clientHandle, "wl_display_prepare_read")
	register(&wlDisplayReadEvents, wl.clientHandle, "wl_display_read_events")
	register(&wlDisplayCancelRead, wl.clientHandle, "wl_display_cancel_read")
	register(&wlDisplayCreateQueue, wl.clientHandle, "wl_display_create_queue")
	register(&wlDisplayPrepareReadQueue, wl.clientHandle, "wl_display_prepare_read_queue")
	register(&wlDisplayDispatchQueuePending, wl.clientHandle, "wl_display_dispatch_queue_pending")
	register(&wlEventQueueDestroy, wl.clientHandle, "wl_event_queue_destroy")
	register(&wlProxyCreateWrapper, wl.clientHandle, "wl_proxy_create_wrapper")
	register(&wlProxyWrapperDestroy, wl.clientHandle, "wl_proxy_wrapper_destroy")
	register(&wlProxySetQueue, wl.clientHandle, "wl_proxy_set_queue")
	register(&wlProxyMarshalArrayFlags, wl.clientHandle, "wl_proxy_marshal_array_flags")
	register(&wlProxyAddListener, wl.clientHandle, "wl_proxy_add_listener")
	register(&wlProxyGetVersion, wl.clientHandle, "wl_proxy_get_version")
	register(&wlProxyDestroy, wl.clientHandle, "wl_proxy_destroy")

	register(&wlEGLWindowCreate, wl.eglHandle, "wl_egl_window_create")
	register(&wlEGLWindowDestroy, wl.eglHandle, "wl_egl_window_destroy")
	register(&wlEGLWindowResize, wl.eglHandle, "wl_egl_window_resize")

	data(&wlRegistryInterface, "wl_registry_interface")
	data(&wlCompositorInterface, "wl_compositor_interface")
	data(&wlSurfaceInterface, "wl_surface_interface")
	data(&wlRegionInterface, "wl_region_interface")
	data(&wlSeatInterface, "wl_seat_interface")
	data(&wlOutputInterface, "wl_output_interface")
	data(&wlPointerInterface, "wl_pointer_interface")
	data(&wlKeyboardInterface, "wl_keyboard_interface")
	data(&wlTouchInterface, "wl_touch_interface")
	data(&wlCallbackInterface, "wl_callback_interface")
	data(&wlDataDeviceManagerInterface, "wl_data_device_manager_interface")
	data(&wlDataDeviceInterface, "wl_data_device_interface")
	data(&wlDataSourceInterface, "wl_data_source_interface")
	data(&wlDataOfferInterface, "wl_data_offer_interface")
	data(&wlSubcompositorInterface, "wl_subcompositor_interface")
	data(&wlSubsurfaceInterface, "wl_subsurface_interface")
	data(&wlShmInterface, "wl_shm_interface")
	data(&wlShmPoolInterface, "wl_shm_pool_interface")
	data(&wlBufferInterface, "wl_buffer_interface")

	if missing != "" {
		return fmt.Errorf("%w: wayland: the symbol %s is missing", ErrPlatformUnavailable, missing)
	}
	return nil
}

// wlRequest sends a request that creates no object.
func wlRequest(proxy uintptr, opcode uint32, args ...wlArgument) {
	wlMarshal(proxy, opcode, 0, 0, 0, args)
}

// wlDestroyRequest sends a destructor request and destroys the proxy.
func wlDestroyRequest(proxy uintptr, opcode uint32) {
	wlMarshal(proxy, opcode, 0, 0, wlMarshalFlagDestroy, nil)
}

// wlConstructor sends a request that creates an object of the given
// interface, and returns the proxy of the new object. One of the arguments
// must be wlNewID. The new object has the version of its parent.
func wlConstructor(proxy uintptr, opcode uint32, iface uintptr, args ...wlArgument) uintptr {
	return wlMarshal(proxy, opcode, iface, wlProxyGetVersion(proxy), 0, args)
}

// wlMarshal calls wl_proxy_marshal_array_flags. The library copies the
// arguments into its send buffer before it returns, so the array only has to
// live until the call ends.
func wlMarshal(proxy uintptr, opcode uint32, iface uintptr, version uint32, flags uint32, args []wlArgument) uintptr {
	// The array is on the heap so that it has a stable address during the
	// call. A request with no arguments still gets a valid pointer.
	buf := make([]wlArgument, len(args)+1)
	copy(buf, args)
	return wlProxyMarshalArrayFlags(proxy, opcode, iface, version, flags, unsafe.Pointer(&buf[0]))
}

// wlCString holds a NUL-terminated copy of a Go string at an address that
// does not change, for use as a string argument of a request.
type wlCString struct {
	pinner runtime.Pinner
	bytes  *byte
}

// newWLCString copies s. The caller must call free after the request.
func newWLCString(s string) *wlCString {
	b := make([]byte, len(s)+1)
	copy(b, s)
	c := &wlCString{bytes: &b[0]}
	c.pinner.Pin(c.bytes)
	return c
}

// arg returns the string as a request argument.
func (c *wlCString) arg() wlArgument {
	return wlArgument(uintptr(unsafe.Pointer(c.bytes)))
}

// free lets the garbage collector take the copy.
func (c *wlCString) free() {
	c.pinner.Unpin()
}

// wlListener holds the event handlers of one interface.
type wlListener struct {
	fns []any
	// table is the array of C function pointers for wl_proxy_add_listener.
	// The library keeps its address, so it is pinned and never freed.
	table  []uintptr
	once   sync.Once
	pinner runtime.Pinner
}

// newWLListener describes the event handlers of an interface. There is one
// Go function for each event of the interface, in the order of the
// protocol. Call newWLListener once for each interface and keep the result
// in a package variable.
func newWLListener(fns ...any) *wlListener {
	return &wlListener{fns: fns}
}

// wlAddListener sets the event handlers of a proxy. The C function pointers
// are created at the first use, so that a program on X11 creates none.
//
// wlAddListener may be called from any thread.
func wlAddListener(proxy uintptr, listener *wlListener) {
	listener.once.Do(func() {
		listener.table = make([]uintptr, len(listener.fns))
		for i, fn := range listener.fns {
			listener.table[i] = purego.NewCallback(fn)
		}
		listener.pinner.Pin(&listener.table[0])
	})
	wlProxyAddListener(proxy, uintptr(unsafe.Pointer(&listener.table[0])), 0)
}

// wlUint32Array returns a copy of an array of 32-bit values.
func wlUint32Array(array uintptr) []uint32 {
	if array == 0 {
		return nil
	}
	a := (*wlArray)(unsafe.Pointer(array))
	if a.data == 0 || a.size < 4 {
		return nil
	}
	return append([]uint32(nil), unsafe.Slice((*uint32)(unsafe.Pointer(a.data)), a.size/4)...)
}

// wlFixedToFloat converts a wl_fixed_t, which has 8 fractional bits.
func wlFixedToFloat(v int32) float64 {
	return float64(v) / 256
}

// wlInterfaceName returns the name member of a struct wl_interface as the
// address of a C string.
func wlInterfaceName(iface uintptr) uintptr {
	// An interface of a protocol extension is Go memory, which must not be
	// reached through an integer address.
	if name, ok := wlExtensionInterfaceNames[iface]; ok {
		return name
	}
	return (*wlInterface)(unsafe.Pointer(iface)).name
}

// wlFlushDisplay sends the requests that wait in the buffer of the display.
// When the socket is full, it waits until the compositor has read enough,
// because libwayland before 1.23 treats a full buffer at the next request as
// a fatal error. It reports false when the connection is broken.
//
// wlFlushDisplay may be called from any thread.
func wlFlushDisplay(display uintptr) bool {
	for wlDisplayFlush(display) < 0 {
		// wl_display_flush fails with EAGAIN when the socket is full, and
		// that is not an error of the display.
		if wlDisplayGetError(display) != 0 {
			return false
		}
		fds := []unix.PollFd{{Fd: wlDisplayGetFd(display), Events: unix.POLLOUT}}
		if _, err := unix.Poll(fds, -1); err != nil && !errors.Is(err, unix.EINTR) {
			return false
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
			return false
		}
	}
	return true
}

// flushDisplay is wlFlushDisplay for the main thread. A broken connection
// asks every window to close.
func flushDisplay() error {
	if !wlFlushDisplay(_glfw.platformWindow.wl.display) {
		return connectionLost()
	}
	return nil
}

// createShmBuffer creates a buffer of shared memory with the given pixels.
// format is a format of wl_shm, and stride is the length of a row in bytes.
func createShmBuffer(width, height, stride int, format uint32, pixels []byte) uintptr {
	wl := &_glfw.platformWindow.wl
	if wl.shm == 0 || width <= 0 || height <= 0 || len(pixels) != stride*height {
		return 0
	}

	fd, err := createAnonymousFile()
	if err != nil {
		return 0
	}
	defer func() {
		_ = unix.Close(fd)
	}()
	for written := 0; written < len(pixels); {
		n, err := unix.Pwrite(fd, pixels[written:], int64(written))
		if err != nil || n <= 0 {
			return 0
		}
		written += n
	}

	pool := wlConstructor(wl.shm, wlShmCreatePool, wlShmPoolInterface, wlNewID, wlInt(int32(fd)), wlInt(int32(len(pixels))))
	if pool == 0 {
		return 0
	}
	buffer := wlConstructor(pool, wlShmPoolCreateBuffer, wlBufferInterface,
		wlNewID, wlInt(0), wlInt(int32(width)), wlInt(int32(height)), wlInt(int32(stride)), wlUint(format))
	// The buffer keeps the memory of the pool.
	wlDestroyRequest(pool, wlShmPoolDestroy)
	return buffer
}

// The formats of wl_shm.
const (
	wlShmFormatARGB8888 = 0
	wlShmFormatXRGB8888 = 1
)
