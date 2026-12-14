// Copyright 2016 Hajime Hoshi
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

//go:build (freebsd || (linux && !android) || netbsd) && !nintendosdk && !playstation5

package ui

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/hajimehoshi/ebiten/v2/internal/color"
	"github.com/hajimehoshi/ebiten/v2/internal/colormode"
	"github.com/hajimehoshi/ebiten/v2/internal/glfw"
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver"
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver/opengl"
)

func (u *UserInterface) initializePlatform() error {
	return nil
}

func (u *glfwBackend) setApplePressAndHoldEnabled(enabled bool) {
	// Do nothing.
}

type graphicsDriverCreatorImpl struct {
	transparent bool
	colorSpace  color.ColorSpace
}

func (g *graphicsDriverCreatorImpl) newAuto() (graphicsdriver.Graphics, GraphicsLibrary, error) {
	graphics, err := g.newOpenGL()
	return graphics, GraphicsLibraryOpenGL, err
}

func (*graphicsDriverCreatorImpl) newOpenGL() (graphicsdriver.Graphics, error) {
	return opengl.NewGraphics()
}

func (*graphicsDriverCreatorImpl) newDirectX() (graphicsdriver.Graphics, error) {
	return nil, errors.New("ui: DirectX is not supported in this environment")
}

func (*graphicsDriverCreatorImpl) newMetal() (graphicsdriver.Graphics, error) {
	return nil, errors.New("ui: Metal is not supported in this environment")
}

func (*graphicsDriverCreatorImpl) newPlayStation5() (graphicsdriver.Graphics, error) {
	return nil, errors.New("ui: PlayStation 5 is not supported in this environment")
}

func isGLXExtensionForGL2Available() bool {
	out, err := exec.Command("glxinfo").Output()
	if err != nil {
		return false
	}

	const (
		indent = "    "
		ext    = "GLX_EXT_create_context_es2_profile"
	)

	var listingExtensions bool
	for line := range strings.Lines(string(out)) {
		line = strings.TrimRight(line, "\r\n")
		if !listingExtensions {
			if line == "GLX extensions:" {
				listingExtensions = true
			}
			continue
		}

		if !strings.HasPrefix(line, indent) {
			listingExtensions = false
			break
		}

		for len(line) > 0 {
			head, tail, _ := strings.Cut(line, ",")
			if strings.TrimSpace(head) == ext {
				return true
			}
			line = tail
		}
	}
	return false
}

// setOpenGLWindowHints sets the GLFW hints to create a window with an OpenGL context.
//
// setOpenGLWindowHints must be called from the main thread.
func (u *glfwBackend) setOpenGLWindowHints() error {
	var isES bool
	if g, ok := u.graphicsDriver.(interface{ IsES() bool }); ok {
		isES = g.IsES()
	}

	if isES {
		if err := glfw.WindowHint(glfw.ClientAPI, glfw.OpenGLESAPI); err != nil {
			return err
		}
		if err := glfw.WindowHint(glfw.ContextVersionMajor, 3); err != nil {
			return err
		}
		if err := glfw.WindowHint(glfw.ContextVersionMinor, 0); err != nil {
			return err
		}
		// Use GLX if the extension allows, or use EGL otherwise.
		// Prefer GLX since EGL might not work well on Xwayland (#3152).
		// The Wayland platform has no GLX.
		if glfw.GetPlatform() == glfw.PlatformWayland || !isGLXExtensionForGL2Available() {
			if err := glfw.WindowHint(glfw.ContextCreationAPI, glfw.EGLContextAPI); err != nil {
				return err
			}
		}
		return nil
	}

	if err := glfw.WindowHint(glfw.ClientAPI, glfw.OpenGLAPI); err != nil {
		return err
	}
	if err := glfw.WindowHint(glfw.ContextVersionMajor, 3); err != nil {
		return err
	}
	if err := glfw.WindowHint(glfw.ContextVersionMinor, 2); err != nil {
		return err
	}
	return nil
}

// glfwMonitorSizeInGLFWPixels must be called from the main thread.
func glfwMonitorSizeInGLFWPixels(m *glfw.Monitor) (int, int, error) {
	vm, err := m.GetVideoMode()
	if err != nil {
		return 0, 0, err
	}
	physWidth, physHeight := vm.Width, vm.Height

	// TODO: if glfw/glfw#1961 gets fixed, this function may need revising.
	// In case GLFW decides to switch to returning logical pixels, we can just return 1.

	// Note: GLFW currently returns physical pixel sizes,
	// but we need to predict the window system-side size of the fullscreen window
	// for Ebitengine's `(*Monitor).Size()` public API.
	// Also at the moment we need this prior to switching to fullscreen, but that might be replaceable.
	// So this function computes the ratio of physical per logical pixels.
	if !ensureX11() {
		// No X11 connection? Assume we're on pure Wayland then.
		// GLFW/Wayland shouldn't be having this issue.
		return physWidth, physHeight, nil
	}

	display, err := glfw.GetX11Display()
	if err != nil || display == 0 {
		return physWidth, physHeight, nil
	}

	crtc, err := m.GetX11Adapter()
	if err != nil || crtc == 0 {
		return physWidth, physHeight, nil
	}

	w, h, ok := x11CrtcSize(display, uint(crtc))
	if !ok {
		// Monitor not known to XRandR. Weird.
		return physWidth, physHeight, nil
	}
	return w, h, nil
}

// onWayland reports whether GLFW runs on its Wayland platform. It is set on the main thread when
// the monitors are read for the first time, which is before any size is converted, and it is read
// from any thread.
var onWayland atomic.Bool

// waylandScaleDenominator is the denominator of every scale on Wayland. The fractional-scale
// protocol gives a scale as a number of 120ths, so that 160 is a scale of 133%.
const waylandScaleDenominator = 120

// monitorDeviceScaleFactor returns the device scale factor of a monitor with the given content scale.
func monitorDeviceScaleFactor(contentScale float32) float64 {
	wayland := glfw.GetPlatform() == glfw.PlatformWayland
	onWayland.Store(wayland)
	if wayland {
		return waylandScaleFactor(contentScale)
	}
	return float64(contentScale)
}

// waylandScaleFactor returns the scale that GLFW gives as a float32 with the precision of a
// float64, and never above the true scale.
//
// A scale on Wayland is a number of 120ths. Few of them are exact in binary: 160/120 is not, while
// the usual scales of Windows, such as 1.25 and 1.5, are. As a float32, 160/120 is too large by
// 4e-8, and a game that multiplies a size by it gets 1200.00004 for 900, which is 1201 pixels once
// it is rounded up.
//
// The nearest float64 is not enough either, because it can be above the true scale by its last
// bit: 30 times the nearest float64 to 124/120 is 31.000000000000004. The result is therefore the
// largest float64 that is not above the true scale. A size times this scale is then never above
// the true product, so a product that is a whole number of pixels never rounds up to the next
// one.
func waylandScaleFactor(contentScale float32) float64 {
	n := math.Round(float64(contentScale) * waylandScaleDenominator)
	scale := n / waylandScaleDenominator
	// The fused multiply-add gives the sign of scale*120 - n without a rounding of the product.
	if math.FMA(scale, waylandScaleDenominator, -n) > 0 {
		scale = math.Nextafter(scale, 0)
	}
	return scale
}

// dipFromPixelWithoutExcess converts pixels to device-independent pixels so that the way back
// never ends above the pixels: the result times the scale is the given pixels or a hair less,
// never more.
//
// A plain division does not promise that. The quotient is rounded, the product is rounded again,
// and for one size in twenty the product comes out one bit above the pixels. A game that sizes its
// offscreen as the outside size times the scale, rounded up, then gets an offscreen that is one
// pixel larger than its window, which Ebitengine has to scale instead of copy.
func dipFromPixelWithoutExcess(x float64, deviceScaleFactor float64) float64 {
	d := x / deviceScaleFactor
	if deviceScaleFactor <= 0 || math.IsInf(d, 0) || math.IsNaN(d) {
		return d
	}
	// One step is enough in every case that the tests cover. The loop is there so that the
	// promise does not depend on that.
	for i := 0; i < 4 && math.Abs(d*deviceScaleFactor) > math.Abs(x); i++ {
		d = math.Nextafter(d, 0)
	}
	return d
}

func dipFromGLFWPixel(x float64, deviceScaleFactor float64) float64 {
	if onWayland.Load() {
		return dipFromPixelWithoutExcess(x, deviceScaleFactor)
	}
	return x / deviceScaleFactor
}

func dipToGLFWPixel(x float64, deviceScaleFactor float64) float64 {
	return x * deviceScaleFactor
}

func (u *glfwBackend) adjustWindowPosition(x, y int, monitor *Monitor) (int, int, error) {
	return x, y, nil
}

func initialMonitorByOS() (*Monitor, error) {
	if !ensureX11() {
		// Assume we're on pure Wayland then.
		return nil, nil
	}

	display, err := glfw.GetX11Display()
	if err != nil || display == 0 {
		return nil, nil
	}

	x, y, _, ok := x11QueryPointer(display)
	if !ok {
		return nil, nil
	}

	// Find the monitor including the cursor.
	return theMonitors.monitorFromPosition(x, y), nil
}

func monitorFromWindowByOS(_ *glfw.Window) (*Monitor, error) {
	// TODO: Implement this correctly. (#1119).
	return nil, nil
}

func (u *glfwBackend) nativeWindow() (uintptr, error) {
	// TODO: Implement this.
	return 0, nil
}

func (u *glfwBackend) isWindowOccluded() (bool, error) {
	// The tick rate doesn't drop for an occluded window on X11, so skipping the present is not
	// needed to keep the game running. Occlusion is reported only as VisibilityNotify events,
	// which a compositing manager suppresses by redirecting windows to offscreen storage.
	return false, errors.ErrUnsupported
}

func (u *glfwBackend) isNativeFullscreen() (bool, error) {
	return false, nil
}

func (u *glfwBackend) isNativeFullscreenAvailable() bool {
	return false
}

func (u *glfwBackend) setNativeFullscreen(fullscreen bool) error {
	panic(fmt.Sprintf("ui: setNativeFullscreen is not implemented in this environment: %s", runtime.GOOS))
}

func (u *glfwBackend) setWindowResizingModeForOS(mode WindowResizingMode) error {
	return nil
}

func (u *glfwBackend) initializeWindowAfterCreation(w *glfw.Window) error {
	// A window that must stay invisible is never shown (#3495).
	// Its position stays unreliable, which doesn't matter as the window is not on the screen.
	if !u.desktopWindow.isWindowVisible() {
		return nil
	}

	// Show the window once before getting the position of the window.
	// On Linux/Unix, the window position is not reliable before showing.
	if err := w.Show(); err != nil {
		return err
	}

	// Hiding the window makes the position unreliable again. Do not call w.Hide() here (#1829)
	// Calling Hide is problematic especially on XWayland and/or Sway.
	// Apparently the window state is inconsistent just after the window is created, but we are not sure.
	// For more details, see the discussion in #1829.
	return nil
}

func (u *glfwBackend) skipTaskbar() error {
	return nil
}

func (u *glfwBackend) setDocumentEdited(edited bool) error {
	return nil
}

func (u *glfwBackend) afterWindowCreation() error {
	return nil
}

// setWindowColorModeImpl must be called from the main thread.
func (u *glfwBackend) setWindowColorModeImpl(mode colormode.ColorMode) error {
	if !ensureX11() {
		// Assume we're on pure Wayland then.
		return nil
	}

	display, err := glfw.GetX11Display()
	if err != nil {
		return err
	}
	if display == 0 {
		return nil
	}

	// Get the X11 window ID from GLFW
	window, err := u.window.GetX11Window()
	if err != nil {
		return err
	}

	var themeVariant string
	switch mode {
	case colormode.Light:
		themeVariant = "light"
	case colormode.Dark:
		themeVariant = "dark"
	case colormode.Unknown:
		// Keep themeVariant empty.
	}

	x11SetWindowThemeVariant(display, window, themeVariant)
	return nil
}

func (u *glfwBackend) syncModKeysFromOS() {}

// syncLockKeysFromOS updates the lock key state to the current OS state.
// Must be called on the main thread.
func (u *glfwBackend) syncLockKeysFromOS() {
	if !ensureX11() {
		return
	}
	display, err := glfw.GetX11Display()
	if err != nil || display == 0 {
		return
	}
	_, _, mask, ok := x11QueryPointer(display)
	if !ok {
		return
	}

	caps := NewLockKeyStateFromBool(mask&xLockMask != 0)
	num := NewLockKeyStateFromBool(mask&xMod2Mask != 0)
	u.input.setLockKeys(caps, num)
}

// x11CrtcSize returns the pixel size of the given CRTC. ok is false when RandR
// is unavailable or the CRTC cannot be queried.
func x11CrtcSize(display uintptr, crtc xID) (width, height int, ok bool) {
	if !xrandrLoaded {
		return 0, 0, false
	}
	resources := xrrGetScreenResourcesCurrent(display, x11RootWindow(display))
	if resources == 0 {
		return 0, 0, false
	}
	defer xrrFreeScreenResources(resources)

	info := xrrGetCrtcInfo(display, resources, crtc)
	if info == 0 {
		return 0, 0, false
	}
	defer xrrFreeCrtcInfo(info)

	ci := (*xrrCrtcInfo)(unsafe.Pointer(info))
	return int(ci.width), int(ci.height), true
}

// x11SetWindowThemeVariant sets the _GTK_THEME_VARIANT property on the window,
// or removes it when variant is empty.
func x11SetWindowThemeVariant(display, window uintptr, variant string) {
	gtkThemeVariant := xInternAtom(display, "_GTK_THEME_VARIANT", false)
	if variant == "" {
		_ = xDeleteProperty(display, xID(window), gtkThemeVariant)
	} else {
		utf8String := xInternAtom(display, "UTF8_STRING", false)
		data := []byte(variant)
		_ = xChangePropertyGeneric(display, xID(window), gtkThemeVariant, utf8String, xPropModeReplace, data)
	}
	// Properties are buffered until the next round-trip; flush so the change
	// takes effect immediately.
	xFlush(display)
}

// isVsyncIntervalReliable reports whether a swap interval above 1 gives the frame rate that it
// stands for. An X server that is Xwayland does not keep to it: 30 frames a second came out as
// 24 on one machine and as 50 on another. So SetMaxFPS is not available there, and a game goes
// on as it does without it.
func isVsyncIntervalReliable() bool {
	if onWayland.Load() {
		return true
	}
	return os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("XDG_SESSION_TYPE") != "wayland"
}
