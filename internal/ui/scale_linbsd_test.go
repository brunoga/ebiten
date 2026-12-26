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

//go:build (freebsd || (linux && !android) || netbsd) && !nintendosdk && !playstation5

package ui_test

import (
	"math"
	"math/big"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/internal/ui"
)

// The Wayland platform of GLFW gives a scale as a float32 of a number of
// 120ths.
func waylandContentScale(n int) float32 {
	return float32(n) / 120
}

// offscreenSize is the size of the offscreen of a game whose LayoutF returns
// the outside size times the device scale factor: Ebitengine rounds the
// size up.
func offscreenSize(outside, deviceScaleFactor float64) int {
	return int(math.Ceil(outside * deviceScaleFactor))
}

// TestWaylandScalePrecisionAt133Percent shows where the precision is lost
// for a 1920×1200 fullscreen window at a scale of 160/120, and that the
// Wayland conversions do not lose it.
func TestWaylandScalePrecisionAt133Percent(t *testing.T) {
	const n = 160

	// The scale as it was: the float32 of GLFW, widened.
	old := float64(waylandContentScale(n))
	// The scale as it is on Wayland now.
	scale := ui.WaylandScaleFactorForTest(waylandContentScale(n))
	t.Logf("scale as a widened float32: %.17g", old)
	t.Logf("scale on Wayland:           %.17g", scale)
	if scale != float64(n)/120 {
		t.Errorf("scale = %.17g, want %.17g", scale, float64(n)/120)
	}

	for _, pixels := range []int{1920, 1200} {
		oldOutside := float64(pixels) / old
		oldOffscreen := offscreenSize(oldOutside, old)
		t.Logf("before: %d px / %.17g = %.17g DIP, times the scale = %.17g, offscreen %d",
			pixels, old, oldOutside, oldOutside*old, oldOffscreen)

		outside := ui.DIPFromPixelWithoutExcessForTest(float64(pixels), scale)
		offscreen := offscreenSize(outside, scale)
		t.Logf("now:    %d px / %.17g = %.17g DIP, times the scale = %.17g, offscreen %d",
			pixels, scale, outside, outside*scale, offscreen)
		if offscreen != pixels {
			t.Errorf("offscreen for %d px = %d", pixels, offscreen)
		}
	}

	// The fault that was reported: the offscreen was one pixel wider than
	// the screen.
	if got := offscreenSize(1920/old, old); got != 1921 {
		t.Errorf("the old path gives %d for 1920 px, and the test expects it to show the fault with 1921", got)
	}

	// A windowed game gets its requested size in device-independent pixels
	// as the outside size. 900 at this scale is exactly 1200 pixels.
	if got := offscreenSize(900, old); got != 1201 {
		t.Errorf("the old scale gives %d for 900 DIP, and the test expects it to show the fault with 1201", got)
	}
	if got := offscreenSize(900, scale); got != 1200 {
		t.Errorf("offscreen for 900 DIP = %d, want 1200", got)
	}
}

// TestWaylandScaleRoundTrip checks, for every scale from 120/120 to 480/120
// and every size from 1 to 8192 pixels, that a size in pixels that is
// converted to device-independent pixels, multiplied by the device scale
// factor and rounded up is the size in pixels again.
func TestWaylandScaleRoundTrip(t *testing.T) {
	var plainFailures, corrections, cases int
	for n := 120; n <= 480; n++ {
		scale := ui.WaylandScaleFactorForTest(waylandContentScale(n))
		checkWaylandScale(t, n, scale)
		for pixels := 1; pixels <= 8192; pixels++ {
			cases++
			p := float64(pixels)

			// A plain division is what the conversion was.
			if offscreenSize(p/scale, scale) != pixels {
				plainFailures++
			}

			outside := ui.DIPFromPixelWithoutExcessForTest(p, scale)
			if outside != p/scale {
				corrections++
			}
			if got := offscreenSize(outside, scale); got != pixels {
				t.Fatalf("scale %d/120, %d px: %.17g DIP times %.17g = %.17g, offscreen %d",
					n, pixels, outside, scale, outside*scale, got)
			}
			// The correction is a hair, not a pixel.
			if diff := p - outside*scale; diff < 0 || diff > 1e-9 {
				t.Fatalf("scale %d/120, %d px: the way back is off by %g", n, pixels, diff)
			}
		}
	}
	t.Logf("%d cases: a plain division with the float64 scale fails in %d, and the conversion corrects %d",
		cases, plainFailures, corrections)
	if plainFailures == 0 {
		t.Error("a plain division never fails, so the correction is not needed any more")
	}
}

// TestWaylandScaleWholeSizes checks that a size in device-independent
// pixels whose product with the scale is a whole number of pixels gives
// exactly that number, so that a windowed game gets an offscreen of the size
// of its window.
func TestWaylandScaleWholeSizes(t *testing.T) {
	var cases, float32Failures, nearestFailures int
	for n := 120; n <= 480; n++ {
		scale := ui.WaylandScaleFactorForTest(waylandContentScale(n))
		old := float64(waylandContentScale(n))
		nearest := float64(n) / 120
		for dip := 1; dip <= 8192; dip++ {
			if dip*n%120 != 0 {
				continue
			}
			cases++
			want := dip * n / 120
			if got := offscreenSize(float64(dip), scale); got != want {
				t.Fatalf("scale %d/120, %d DIP: offscreen %d, want %d", n, dip, got, want)
			}
			if offscreenSize(float64(dip), old) != want {
				float32Failures++
			}
			if offscreenSize(float64(dip), nearest) != want {
				nearestFailures++
			}
		}
	}
	t.Logf("%d cases: the widened float32 scale fails in %d, and the nearest float64 in %d", cases, float32Failures, nearestFailures)
}

// checkWaylandScale checks that the scale is the largest float64 that is
// not above n/120.
func checkWaylandScale(t *testing.T, n int, scale float64) {
	t.Helper()
	// The comparison is exact with rational numbers.
	want := new(big.Rat).SetFrac64(int64(n), 120)
	got := new(big.Rat).SetFloat64(scale)
	next := new(big.Rat).SetFloat64(math.Nextafter(scale, math.Inf(1)))
	if got.Cmp(want) > 0 || next.Cmp(want) <= 0 {
		t.Fatalf("scale for %d/120 = %.17g, which is not the largest float64 that is not above it", n, scale)
	}
}

// TestDIPFromPixelWithoutExcess checks the conversion at its edges.
func TestDIPFromPixelWithoutExcess(t *testing.T) {
	scale := 160.0 / 120.0
	if got := ui.DIPFromPixelWithoutExcessForTest(0, scale); got != 0 {
		t.Errorf("0 px = %v DIP", got)
	}
	// A position can be negative. The result never has a larger size than
	// the pixels allow.
	for _, x := range []float64{-1921, -201, -0.5, 0.5, 201, 1921.25} {
		got := ui.DIPFromPixelWithoutExcessForTest(x, scale)
		if math.Abs(got*scale) > math.Abs(x) {
			t.Errorf("%v px: %.17g DIP times the scale is %.17g", x, got, got*scale)
		}
		if math.Abs(got-x/scale) > 1e-9 {
			t.Errorf("%v px: %.17g DIP is far from %.17g", x, got, x/scale)
		}
	}
	// A scale of 1 changes nothing.
	for _, x := range []float64{1, 1920, 0.25} {
		if got := ui.DIPFromPixelWithoutExcessForTest(x, 1); got != x {
			t.Errorf("%v px at scale 1 = %v DIP", x, got)
		}
	}
}
