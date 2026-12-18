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

package ui

/*
#cgo LDFLAGS: -lEGL

#include <EGL/egl.h>
#include <stdint.h>
#include <time.h>

// eglPresentationTimeANDROID belongs to the extension EGL_ANDROID_presentation_time, which every
// Android version that Ebitengine supports has.
extern EGLBoolean eglPresentationTimeANDROID(EGLDisplay dpy, EGLSurface surface, int64_t time);

static int64_t ebitenMonotonicNow(void) {
	struct timespec ts;
	clock_gettime(CLOCK_MONOTONIC, &ts);
	return (int64_t)ts.tv_sec * 1000000000LL + (int64_t)ts.tv_nsec;
}

static void ebitenPresentAt(int64_t t) {
	EGLDisplay d = eglGetCurrentDisplay();
	EGLSurface s = eglGetCurrentSurface(EGL_DRAW);
	if (d == EGL_NO_DISPLAY || s == EGL_NO_SURFACE) {
		return;
	}
	eglPresentationTimeANDROID(d, s, t);
}
*/
import "C"

import (
	"time"
)

// presentationTimeAuto is NATIVE_WINDOW_TIMESTAMP_AUTO, with which the system stamps a buffer by
// itself.
const presentationTimeAuto = -1 << 63

// paceNext is the time on the monotonic clock, in nanoseconds, at which the last frame is to be
// shown, or 0 when frames are not paced. Only the thread that renders uses it.
var paceNext int64

// PaceFrame makes the frame that was just drawn stay on the screen long enough for SetMaxFPS.
// It must be called on the thread that renders, with the context current, after the frame is drawn
// and before the view presents it.
//
// Android does not take a swap interval above 1. Instead every buffer can carry the time at which
// it is to be shown, and the system holds it back until then. PaceFrame gives each frame a time
// one period after the frame before it. It also waits until the frame before is due, so that the
// game never runs more than one frame ahead of the display.
func (u *UserInterface) PaceFrame() {
	fps := u.MaxFPS()
	if fps <= 0 {
		if paceNext != 0 {
			// The time stays with the window until it is changed, so it is given back to the
			// system, which then stamps every buffer when it is queued.
			C.ebitenPresentAt(C.int64_t(presentationTimeAuto))
		}
		paceNext = 0
		return
	}
	period := int64(time.Second) / int64(fps)
	now := int64(C.ebitenMonotonicNow())
	// The first frame, and a frame after the game fell more than a period behind, start a new
	// rhythm from now.
	if paceNext == 0 || paceNext < now-period {
		paceNext = now
	}
	if wait := paceNext - now; wait > 0 {
		time.Sleep(time.Duration(wait))
	}
	paceNext += period
	C.ebitenPresentAt(C.int64_t(paceNext))
}
