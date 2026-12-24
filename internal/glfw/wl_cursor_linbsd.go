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
	"math"
	"os"
	"strconv"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// This file handles the cursor on Wayland: its image, and the lock of the
// pointer that the disabled cursor mode needs.
//
// A client sets the cursor each time the pointer enters one of its
// surfaces. A standard cursor is named through the cursor-shape protocol,
// and the compositor draws it. Without that protocol the platform loads the
// image from a cursor theme with libwayland-cursor. A custom cursor is an
// image that the platform puts into a buffer of shared memory. An image is
// shown on a surface of its own, which is given to the pointer.

// Shapes of the cursor-shape protocol.
const (
	wlCursorShapeDefault    = 1
	wlCursorShapePointer    = 4
	wlCursorShapeCrosshair  = 8
	wlCursorShapeText       = 9
	wlCursorShapeNotAllowed = 15
	wlCursorShapeEWResize   = 26
	wlCursorShapeNSResize   = 27
	wlCursorShapeNESWResize = 28
	wlCursorShapeNWSEResize = 29
	wlCursorShapeAllScroll  = 32
)

// wlCursorThemeNames gives the names of a shape in a cursor theme. The
// first name is the one of the CSS specification, which newer themes use,
// and the others are the names of the X11 cursor font.
var wlCursorThemeNames = map[uint32][]string{
	wlCursorShapeDefault:    {"default", "left_ptr"},
	wlCursorShapePointer:    {"pointer", "hand2", "hand1"},
	wlCursorShapeCrosshair:  {"crosshair", "cross"},
	wlCursorShapeText:       {"text", "xterm"},
	wlCursorShapeNotAllowed: {"not-allowed", "crossed_circle"},
	wlCursorShapeEWResize:   {"ew-resize", "sb_h_double_arrow"},
	wlCursorShapeNSResize:   {"ns-resize", "sb_v_double_arrow"},
	wlCursorShapeNESWResize: {"nesw-resize", "size_bdiag"},
	wlCursorShapeNWSEResize: {"nwse-resize", "size_fdiag"},
	wlCursorShapeAllScroll:  {"all-scroll", "fleur"},
}

// wlCursorImage mirrors struct wl_cursor_image of wayland-cursor.h.
type wlCursorImage struct {
	width    uint32
	height   uint32
	hotspotX uint32
	hotspotY uint32
	delay    uint32
}

// wlCursor mirrors struct wl_cursor of wayland-cursor.h.
type wlCursor struct {
	imageCount uint32
	images     uintptr // struct wl_cursor_image**
	name       uintptr // char*
}

// wlCursorThemes is the state of libwayland-cursor.
type wlCursorThemes struct {
	// Whether the library has been looked for.
	tried  bool
	handle uintptr // dlopened libwayland-cursor

	// The themes that are loaded, by their scale.
	themes map[int]uintptr // struct wl_cursor_theme*

	themeLoad      func(name *byte, size int32, shm uintptr) uintptr
	themeDestroy   func(theme uintptr)
	themeGetCursor func(theme uintptr, name string) uintptr
	imageGetBuffer func(image uintptr) uintptr
}

// load opens libwayland-cursor at the first use.
func (t *wlCursorThemes) load() bool {
	if t.tried {
		return t.handle != 0
	}
	t.tried = true

	handle, err := purego.Dlopen("libwayland-cursor.so.0", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil || handle == 0 {
		return false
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
	register(&t.themeLoad, "wl_cursor_theme_load")
	register(&t.themeDestroy, "wl_cursor_theme_destroy")
	register(&t.themeGetCursor, "wl_cursor_theme_get_cursor")
	register(&t.imageGetBuffer, "wl_cursor_image_get_buffer")
	if !complete {
		_ = purego.Dlclose(handle)
		return false
	}
	t.handle = handle
	t.themes = map[int]uintptr{}
	return true
}

// cursorThemeSize returns the size of the cursors of the user in logical
// coordinates, from the environment variable that all toolkits read.
func cursorThemeSize() int {
	if size, err := strconv.Atoi(os.Getenv("XCURSOR_SIZE")); err == nil && size > 0 && size <= 512 {
		return size
	}
	return 24
}

// theme returns the cursor theme of the user for a whole scale, or 0.
func (t *wlCursorThemes) theme(scale int) uintptr {
	wl := &_glfw.platformWindow.wl
	if wl.shm == 0 || !t.load() {
		return 0
	}
	if theme, ok := t.themes[scale]; ok {
		return theme
	}

	// A nil name means the default theme.
	var name *byte
	if s := os.Getenv("XCURSOR_THEME"); s != "" {
		b := append([]byte(s), 0)
		name = &b[0]
	}
	theme := t.themeLoad(name, int32(cursorThemeSize()*scale), wl.shm)
	t.themes[scale] = theme
	return theme
}

// image returns the first image of a shape in the theme, and its buffer.
// ok is false when the theme does not have the shape. An animated cursor
// shows its first image only.
func (t *wlCursorThemes) image(shape uint32, scale int) (buffer uintptr, img wlCursorImage, ok bool) {
	theme := t.theme(scale)
	if theme == 0 {
		return 0, wlCursorImage{}, false
	}
	for _, name := range wlCursorThemeNames[shape] {
		cursor := t.themeGetCursor(theme, name)
		if cursor == 0 {
			continue
		}
		c := (*wlCursor)(unsafe.Pointer(cursor))
		if c.imageCount == 0 || c.images == 0 {
			continue
		}
		image := *(*uintptr)(unsafe.Pointer(c.images))
		if image == 0 {
			continue
		}
		buffer := t.imageGetBuffer(image)
		if buffer == 0 {
			continue
		}
		return buffer, *(*wlCursorImage)(unsafe.Pointer(image)), true
	}
	return 0, wlCursorImage{}, false
}

// terminateCursors frees the cursor surface, the themes and the lock of the
// pointer.
func terminateCursors() {
	wl := &_glfw.platformWindow.wl

	unlockPointer()
	if wl.relativePointerManager != 0 {
		wlDestroyRequest(wl.relativePointerManager, zwpRelativePointerManagerDestroy)
	}
	if wl.pointerConstraints != 0 {
		wlDestroyRequest(wl.pointerConstraints, zwpPointerConstraintsDestroy)
	}

	if wl.cursorViewport != 0 {
		wlDestroyRequest(wl.cursorViewport, wpViewportDestroy)
	}
	if wl.cursorSurface != 0 {
		wlDestroyRequest(wl.cursorSurface, wlSurfaceDestroy)
	}
	t := &wl.cursorTheme
	if t.handle != 0 {
		for _, theme := range t.themes {
			if theme != 0 {
				t.themeDestroy(theme)
			}
		}
		_ = purego.Dlclose(t.handle)
	}
	*t = wlCursorThemes{}
}

// premultipliedBGRA converts an image to the pixel format of a wl_shm
// buffer of the format ARGB8888 on a little-endian machine: blue, green,
// red and alpha, with the colors multiplied by the alpha.
func premultipliedBGRA(img *image.NRGBA) []byte {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	out := make([]byte, 0, width*height*4)
	for y := range height {
		row := img.Pix[y*img.Stride : y*img.Stride+width*4]
		for x := 0; x < len(row); x += 4 {
			a := uint32(row[x+3])
			mul := func(c byte) byte {
				return byte((uint32(c)*a + 127) / 255)
			}
			out = append(out, mul(row[x+2]), mul(row[x+1]), mul(row[x]), byte(a))
		}
	}
	return out
}

// createShmBuffer creates a buffer of shared memory with the given pixels
// in the format ARGB8888.
func createShmBuffer(width, height int, pixels []byte) uintptr {
	const formatARGB8888 = 0

	wl := &_glfw.platformWindow.wl
	if wl.shm == 0 || width <= 0 || height <= 0 || len(pixels) != width*height*4 {
		return 0
	}

	fd, err := unix.MemfdCreate("ebitengine-cursor", unix.MFD_CLOEXEC)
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
		wlNewID, wlInt(0), wlInt(int32(width)), wlInt(int32(height)), wlInt(int32(width*4)), wlUint(formatARGB8888))
	// The buffer keeps the memory of the pool.
	wlDestroyRequest(pool, wlShmPoolDestroy)
	return buffer
}

func (c *Cursor) platformCreateCursorWayland(img *image.NRGBA, xhot, yhot int) error {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	buffer := createShmBuffer(width, height, premultipliedBGRA(img))
	if buffer == 0 {
		return fmt.Errorf("glfw: wayland: failed to create the cursor buffer: %w", PlatformError)
	}
	c.platform.wl.buffer = buffer
	c.platform.wl.width = width
	c.platform.wl.height = height
	c.platform.wl.hotX = xhot
	c.platform.wl.hotY = yhot
	return nil
}

func (c *Cursor) platformCreateStandardCursorWayland(shape StandardCursor) error {
	switch shape {
	case ArrowCursor:
		c.platform.wl.shape = wlCursorShapeDefault
	case IBeamCursor:
		c.platform.wl.shape = wlCursorShapeText
	case CrosshairCursor:
		c.platform.wl.shape = wlCursorShapeCrosshair
	case HandCursor:
		c.platform.wl.shape = wlCursorShapePointer
	case HResizeCursor:
		c.platform.wl.shape = wlCursorShapeEWResize
	case VResizeCursor:
		c.platform.wl.shape = wlCursorShapeNSResize
	case ResizeNWSECursor:
		c.platform.wl.shape = wlCursorShapeNWSEResize
	case ResizeNESWCursor:
		c.platform.wl.shape = wlCursorShapeNESWResize
	case ResizeAllCursor:
		c.platform.wl.shape = wlCursorShapeAllScroll
	case NotAllowedCursor:
		c.platform.wl.shape = wlCursorShapeNotAllowed
	default:
		return fmt.Errorf("glfw: wayland: invalid standard cursor 0x%08X: %w", shape, InvalidEnum)
	}
	return nil
}

func (c *Cursor) platformDestroyCursorWayland() error {
	if c.platform.wl.buffer != 0 {
		wlDestroyRequest(c.platform.wl.buffer, wlBufferDestroy)
		c.platform.wl.buffer = 0
	}
	// A window that still uses the cursor shows the default one from now.
	for _, w := range _glfw.windows {
		if w.cursor == c {
			w.cursor = nil
			w.applyCursor()
		}
	}
	return nil
}

func (w *Window) platformSetCursorWayland(cursor *Cursor) error {
	w.applyCursor()
	return nil
}

// showCursorImage shows a buffer as the cursor. The size of the image and
// the hot spot are in logical coordinates. bufferScale is the scale of the
// buffer when the image has more pixels than its logical size and there is
// no viewport to say so.
func showCursorImage(buffer uintptr, width, height, hotX, hotY int, bufferScale int, viewport bool) {
	wl := &_glfw.platformWindow.wl

	if wl.cursorSurface == 0 {
		wl.cursorSurface = wlConstructor(wl.compositor, wlCompositorCreateSurface, wlSurfaceInterface, wlNewID)
		if wl.cursorSurface == 0 {
			return
		}
		if wl.viewporter != 0 {
			wl.cursorViewport = wlConstructor(wl.viewporter, wpViewporterGetViewport,
				wpViewportInterface.addr(), wlNewID, wlObject(wl.cursorSurface))
		}
	}

	wlRequest(wl.cursorSurface, wlSurfaceSetBufferScale, wlInt(int32(bufferScale)))
	if wl.cursorViewport != 0 {
		if viewport {
			wlRequest(wl.cursorViewport, wpViewportSetDestination, wlInt(int32(width)), wlInt(int32(height)))
		} else {
			// This removes a destination that an earlier cursor has set.
			wlRequest(wl.cursorViewport, wpViewportSetDestination, wlInt(-1), wlInt(-1))
		}
	}
	wlRequest(wl.cursorSurface, wlSurfaceAttach, wlObject(buffer), wlInt(0), wlInt(0))
	wlRequest(wl.cursorSurface, wlSurfaceDamage, wlInt(0), wlInt(0), wlInt(math.MaxInt32), wlInt(math.MaxInt32))
	wlRequest(wl.cursorSurface, wlSurfaceCommit)
	wlRequest(wl.pointer, wlPointerSetCursor, wlUint(wl.pointerEnterSerial), wlObject(wl.cursorSurface), wlInt(int32(hotX)), wlInt(int32(hotY)))
}

// customCursorGeometry returns the logical size and hot spot of a custom
// cursor in a window with the given scale. The pixels of the image are
// pixels of the screen, as the pixels of the window are, when the
// compositor can scale the image.
func customCursorGeometry(width, height, hotX, hotY int, scale uint32, viewport bool) (w, h, hx, hy int) {
	if !viewport || scale == 0 {
		return width, height, hotX, hotY
	}
	conv := func(pixels int) int {
		return int(math.Round(float64(pixels) * wlScaleDenominator / float64(scale)))
	}
	return max(1, conv(width)), max(1, conv(height)), conv(hotX), conv(hotY)
}

// applyCursor sets the cursor that the compositor shows while the pointer is
// over the window.
func (w *Window) applyCursor() {
	wl := &_glfw.platformWindow.wl
	if wl.pointerFocus != w || wl.pointer == 0 {
		return
	}

	if w.cursorMode != CursorNormal {
		// A cursor without a surface is hidden.
		wlRequest(wl.pointer, wlPointerSetCursor, wlUint(wl.pointerEnterSerial), wlObject(0), wlInt(0), wlInt(0))
		return
	}

	shape := uint32(wlCursorShapeDefault)
	if c := w.cursor; c != nil {
		if c.platform.wl.buffer != 0 {
			viewport := wl.viewporter != 0
			width, height, hotX, hotY := customCursorGeometry(c.platform.wl.width, c.platform.wl.height,
				c.platform.wl.hotX, c.platform.wl.hotY, w.platform.wl.scale, viewport)
			showCursorImage(c.platform.wl.buffer, width, height, hotX, hotY, 1, viewport)
			return
		}
		if c.platform.wl.shape != 0 {
			shape = c.platform.wl.shape
		}
	}

	if wl.cursorShapeDevice != 0 {
		wlRequest(wl.cursorShapeDevice, wpCursorShapeDeviceSetShape, wlUint(wl.pointerEnterSerial), wlUint(shape))
		return
	}

	// Without the cursor-shape protocol the image comes from the cursor
	// theme, in a size for the next whole scale. Without a theme the cursor
	// keeps the image that it had before it entered the window.
	scale := int((w.platform.wl.scale + wlScaleDenominator - 1) / wlScaleDenominator)
	buffer, img, ok := wl.cursorTheme.image(shape, scale)
	if !ok && shape != wlCursorShapeDefault {
		buffer, img, ok = wl.cursorTheme.image(wlCursorShapeDefault, scale)
	}
	if !ok {
		return
	}
	showCursorImage(buffer, int(img.width)/scale, int(img.height)/scale, int(img.hotspotX)/scale, int(img.hotspotY)/scale, scale, false)
}

func (w *Window) platformSetCursorModeWayland(mode int) error {
	wl := &_glfw.platformWindow.wl

	// The disabled mode hides the cursor and locks the pointer to the
	// window, so that the pointer can move without an end. The position of
	// the cursor is then a sum of the relative motion, which the shared
	// core keeps.
	if mode == CursorDisabled {
		lockPointer(w)
	} else if wl.lockedWindow == w {
		unlockPointer()
	}
	w.applyCursor()
	return nil
}

func (w *Window) platformSetRawMouseMotionWayland(enabled bool) error {
	// The relative motion event carries both the accelerated and the raw
	// motion, and the handler chooses.
	return nil
}

func platformRawMouseMotionSupportedWayland() bool {
	return _glfw.platformWindow.wl.relativePointerManager != 0
}

// lockPointer locks the pointer to the window and asks for its relative
// motion. The compositor holds the lock while the window has the focus, and
// gives it back when the focus returns.
func lockPointer(w *Window) {
	wl := &_glfw.platformWindow.wl
	if wl.lockedWindow == w {
		return
	}
	unlockPointer()
	if wl.pointer == 0 || wl.pointerConstraints == 0 || wl.relativePointerManager == 0 {
		return
	}

	wl.relativePointer = wlConstructor(wl.relativePointerManager, zwpRelativePointerManagerGetRelativePointer,
		zwpRelativePointerInterface.addr(), wlNewID, wlObject(wl.pointer))
	if wl.relativePointer != 0 {
		wlAddListener(wl.relativePointer, relativePointerListener)
	}
	wl.lockedPointer = wlConstructor(wl.pointerConstraints, zwpPointerConstraintsLockPointer,
		zwpLockedPointerInterface.addr(), wlNewID, wlObject(w.platform.wl.surface), wlObject(wl.pointer),
		wlObject(0), wlUint(zwpPointerConstraintsLifetimePersistent))
	if wl.lockedPointer != 0 {
		wlAddListener(wl.lockedPointer, lockedPointerListener)
	}
	wl.lockedWindow = w
}

// unlockPointer gives the pointer back.
func unlockPointer() {
	wl := &_glfw.platformWindow.wl
	if wl.relativePointer != 0 {
		wlDestroyRequest(wl.relativePointer, zwpRelativePointerDestroy)
		wl.relativePointer = 0
	}
	if wl.lockedPointer != 0 {
		wlDestroyRequest(wl.lockedPointer, zwpLockedPointerDestroy)
		wl.lockedPointer = 0
	}
	wl.lockedWindow = nil
}

var lockedPointerListener = newWLListener(lockedPointerHandleLocked, lockedPointerHandleUnlocked)

func lockedPointerHandleLocked(data, lockedPointer uintptr) {
}

func lockedPointerHandleUnlocked(data, lockedPointer uintptr) {
}

var relativePointerListener = newWLListener(relativePointerHandleRelativeMotion)

func relativePointerHandleRelativeMotion(data, relativePointer uintptr, timeHi, timeLo uint32, dx, dy, dxUnaccel, dyUnaccel int32) {
	w := _glfw.platformWindow.wl.lockedWindow
	if w == nil || w.cursorMode != CursorDisabled {
		return
	}

	x, y := wlFixedToFloat(dx), wlFixedToFloat(dy)
	if w.rawMouseMotion {
		x, y = wlFixedToFloat(dxUnaccel), wlFixedToFloat(dyUnaccel)
	}
	// The motion is in logical coordinates, and the cursor position of the
	// window is in pixels.
	if w.platform.wl.width > 0 && w.platform.wl.height > 0 {
		x *= float64(w.platform.wl.fbWidth) / float64(w.platform.wl.width)
		y *= float64(w.platform.wl.fbHeight) / float64(w.platform.wl.height)
	}
	w.inputCursorPos(w.virtualCursorPosX+x, w.virtualCursorPosY+y)
}
