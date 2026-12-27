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
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// This file paces the buffer swaps of a window.
//
// With a swap interval of 1 the EGL library waits in eglSwapBuffers until
// the compositor says that it has shown the last frame. A compositor says
// nothing while a window is hidden, minimized or covered, so the wait would
// have no end and the program would stand still.
//
// The platform therefore always gives EGL a swap interval of 0 and waits by
// itself. Before each swap it asks the compositor for a frame callback,
// which arrives when it is time to draw the next frame, and before the next
// swap it waits for that callback. The wait has a time limit, so a program
// with a hidden window keeps running at a low frame rate, as it does on
// X11.
//
// The swap runs on the thread that draws, and the events of the display are
// read on the main thread. The frame callbacks have an event queue of their
// own, which only the drawing thread reads, so that neither thread can take
// an event of the other.

// wlFrameTimeout is the shortest limit of the wait for a frame callback. A
// hidden window on a monitor with 60 Hz or more is drawn at 20 frames per
// second.
const wlFrameTimeout = 50 * time.Millisecond

// frameTimeout returns the limit of the wait for a frame callback on a
// monitor with the given refresh rate in Hz, or with an unknown rate when
// the rate is 0. A compositor may show a frame one or two refreshes late,
// so the limit is three refreshes of the monitor, and never less than
// wlFrameTimeout.
func frameTimeout(refreshRate int) time.Duration {
	if refreshRate <= 0 {
		return wlFrameTimeout
	}
	return max(wlFrameTimeout, 3*time.Second/time.Duration(refreshRate))
}

// wlFramePacer is the state of the pacing of one window. Only the thread
// that swaps the buffers uses it, apart from the swap interval.
type wlFramePacer struct {
	// The swap interval that the program asked for. Zero means that the
	// swap does not wait.
	interval atomic.Int32
	// The refresh rate of the window's monitor in Hz, or 0 when it is not
	// known.
	refreshRate atomic.Int32
	// The limit of the wait for a frame callback in nanoseconds, which
	// follows the monitor of the window.
	timeout atomic.Int64

	display uintptr // wl_display
	queue   uintptr // wl_event_queue
	// A wrapper of the wl_surface that belongs to the queue, so that the
	// callbacks that it creates belong to the queue from the start.
	surface uintptr
	// The callback that the last swap asked for, or 0.
	callback uintptr
	// done reports whether the callback has arrived.
	done bool
	// Whether EGL has been told not to wait.
	eglIntervalSet bool
	// The wp_commit_timer_v1 of the surface, or 0 when the compositor has
	// no wp_commit_timing_manager_v1. target is the time on the monotonic
	// clock, in nanoseconds, at which the last frame was to be shown, or 0.
	timer  uintptr
	target int64
}

// init prepares the pacer for a window that has a surface.
func (f *wlFramePacer) init(w *Window) {
	f.display = _glfw.platformWindow.wl.display
	f.queue = wlDisplayCreateQueue(f.display)
	if f.queue == 0 {
		return
	}
	f.surface = wlProxyCreateWrapper(w.platform.wl.surface)
	if f.surface == 0 {
		wlEventQueueDestroy(f.queue)
		f.queue = 0
		return
	}
	wlProxySetQueue(f.surface, f.queue)
	if m := _glfw.platformWindow.wl.commitTimingManager; m != 0 {
		f.timer = wlConstructor(m, wpCommitTimingManagerGetTimer, wpCommitTimerInterface.addr(), wlNewID, wlObject(w.platform.wl.surface))
	}
	f.interval.Store(1)
	f.timeout.Store(int64(wlFrameTimeout))
}

// setRefreshRate tells the pacer the refresh rate of the monitor that shows
// the window. The main thread calls it.
func (f *wlFramePacer) setRefreshRate(refreshRate int) {
	f.refreshRate.Store(int32(refreshRate))
	f.timeout.Store(int64(frameTimeout(refreshRate)))
}

// destroy frees the objects of the pacer. The drawing thread must not swap
// at the same time.
func (f *wlFramePacer) destroy() {
	f.dropCallback()
	if f.timer != 0 {
		wlDestroyRequest(f.timer, wpCommitTimerDestroy)
		f.timer = 0
	}
	if f.surface != 0 {
		wlProxyWrapperDestroy(f.surface)
		f.surface = 0
	}
	if f.queue != 0 {
		wlEventQueueDestroy(f.queue)
		f.queue = 0
	}
}

// dropCallback forgets the pending callback.
func (f *wlFramePacer) dropCallback() {
	if f.callback == 0 {
		return
	}
	wlFramePacers.Delete(f.callback)
	wlProxyDestroy(f.callback)
	f.callback = 0
	f.done = false
}

// wlFramePacers maps a pending wl_callback to its pacer. The handler of the
// callback has no other way to find the pacer, because the user data of a
// proxy would be a Go pointer in C memory.
var wlFramePacers syncMapOfPacers

var frameCallbackListener = newWLListener(frameCallbackHandleDone)

func frameCallbackHandleDone(data, callback uintptr, time uint32) {
	if f := wlFramePacers.Load(callback); f != nil {
		f.done = true
	}
}

// beforeSwap waits until it is time to draw the next frame, and asks for
// the callback that the next call waits for. It runs on the drawing thread
// with the context of the window current.
func (f *wlFramePacer) beforeSwap(w *Window) {
	if !f.eglIntervalSet {
		egl := &_glfw.platformContext.egl
		egl.SwapInterval(egl.display, 0)
		f.eglIntervalSet = true
	}
	if f.queue == 0 {
		return
	}

	if f.interval.Load() <= 0 {
		f.dropCallback()
		return
	}

	n := f.interval.Load()
	paced := n > 1 && f.timer != 0 && f.refreshRate.Load() > 0
	var step int64
	if paced {
		step = int64(n) * int64(time.Second) / int64(f.refreshRate.Load())
	}

	if f.callback != 0 {
		// A frame that carries a time is shown one step later, and so is its callback. The
		// limit of the wait must be longer than that, or every wait would end early.
		timeout := time.Duration(f.timeout.Load())
		if paced {
			timeout = max(timeout, time.Duration(step)*3/2)
		}
		if !f.wait(timeout) {
			// The callback did not arrive in time, so the compositor does not show the
			// window. The callback stays, and no further one is asked for until it has
			// arrived. A compositor keeps every callback until it paints the surface the
			// next time, so a new one with each swap of a hidden window would pile up
			// there without a limit. The frame also carries no time, because a compositor
			// may never apply a commit with a time to a surface that it does not paint.
			f.target = 0
			return
		}
		f.dropCallback()

		// Without wp_commit_timer_v1, a swap interval above 1 is a wait
		// on the clock. The callback arrived when the compositor began a
		// refresh, and a swap now would be shown with the next one, so the
		// wait ends a little after the last of the further refreshes
		// began. It is not exact, because a compositor begins its refreshes
		// at varying times.
		if n > 1 && f.timer == 0 {
			if hz := f.refreshRate.Load(); hz > 0 {
				period := time.Second / time.Duration(hz)
				time.Sleep(time.Duration(n-1)*period + period/4)
			}
		}
	}

	// With wp_commit_timer_v1 the frame carries the time at which it is to
	// be shown, and the compositor holds it back until then. Each frame
	// gets a time one step after the frame before it. The first frame,
	// and a frame after the program fell more than a step behind, start a
	// new rhythm from now. The time is never much more than a step ahead of
	// now, so the program cannot run ahead of the display.
	if paced {
		var ts unix.Timespec
		_ = unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts)
		now := ts.Nano()
		if f.target == 0 || f.target < now-step {
			f.target = now
		}
		// The callback of the frame before arrives when the compositor begins the refresh
		// that shows it, which is up to one refresh before its time. So the lead may be a
		// step and a refresh, or the rhythm would creep ahead by that much with every frame.
		f.target = min(f.target+step, now+step+step/int64(n))
		// The time is aimed at half a refresh before the one that is
		// wanted, so that a small error of the clock does not move the
		// frame to a neighbour.
		t := f.target - step/int64(n)/2
		sec := uint64(t / int64(time.Second))
		wlRequest(f.timer, wpCommitTimerSetTimestamp,
			wlUint(uint32(sec>>32)), wlUint(uint32(sec)), wlUint(uint32(t%int64(time.Second))))
	} else {
		f.target = 0
	}

	// The request takes effect with the commit that the swap makes.
	f.requestCallback()
}

// requestCallback asks the compositor for a frame callback with the next
// commit of the surface, and reports whether it could.
func (f *wlFramePacer) requestCallback() bool {
	f.callback = wlConstructor(f.surface, wlSurfaceFrame, wlCallbackInterface, wlNewID)
	if f.callback == 0 {
		return false
	}
	f.done = false
	wlFramePacers.Store(f.callback, f)
	wlAddListener(f.callback, frameCallbackListener)
	return true
}

// wait reads the events of the queue until the callback has arrived or the
// time is over, and reports whether the callback arrived.
func (f *wlFramePacer) wait(timeout time.Duration) bool {
	f.waitDone(timeout)
	return f.done
}

func (f *wlFramePacer) waitDone(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	fds := []unix.PollFd{{Fd: wlDisplayGetFd(f.display), Events: unix.POLLIN}}

	for !f.done {
		// Another thread may have read the events of this queue from the
		// socket already. They must be dispatched before the socket is
		// read again.
		for wlDisplayPrepareReadQueue(f.display, f.queue) != 0 {
			if wlDisplayDispatchQueuePending(f.display, f.queue) < 0 {
				return
			}
		}
		if f.done {
			wlDisplayCancelRead(f.display)
			return
		}
		if !wlFlushDisplay(f.display) {
			wlDisplayCancelRead(f.display)
			return
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			wlDisplayCancelRead(f.display)
			return
		}
		fds[0].Revents = 0
		n, err := unix.Poll(fds, int((remaining+time.Millisecond-1)/time.Millisecond))
		if n > 0 && fds[0].Revents&unix.POLLIN != 0 {
			if wlDisplayReadEvents(f.display) < 0 {
				return
			}
		} else {
			wlDisplayCancelRead(f.display)
			if err != nil && !errors.Is(err, unix.EINTR) {
				return
			}
			if fds[0].Revents&(unix.POLLERR|unix.POLLHUP) != 0 {
				return
			}
		}
		if wlDisplayDispatchQueuePending(f.display, f.queue) < 0 {
			return
		}
	}
}

// syncMapOfPacers is a map from a wl_callback to its pacer that several
// threads may use.
type syncMapOfPacers struct {
	mu sync.Mutex
	m  map[uintptr]*wlFramePacer
}

func (s *syncMapOfPacers) Store(callback uintptr, f *wlFramePacer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[uintptr]*wlFramePacer{}
	}
	s.m[callback] = f
}

func (s *syncMapOfPacers) Load(callback uintptr) *wlFramePacer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[callback]
}

func (s *syncMapOfPacers) Delete(callback uintptr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, callback)
}
