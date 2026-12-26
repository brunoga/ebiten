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
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"
)

// This file gives the Wayland platform the clipboard of the compositor, and
// the drop of files that are dragged onto a window, through wl_data_device.
//
// A program that sets the clipboard does not hand the text to the
// compositor. It offers the text as a wl_data_source, and writes the text to
// a pipe each time another program asks for it. A program that reads the
// clipboard gets a wl_data_offer for the current selection while it has the
// keyboard focus, and asks the owner to write the text to a pipe.
//
// A drag works in the same way. The window under the pointer gets a
// wl_data_offer when the drag enters it, says whether it takes the data, and
// reads the data after the drop. The platform takes lists of files, as the
// X11 platform does.

// The MIME types that the platform offers and accepts for text, in the
// order of preference.
//
// Only the types whose text is UTF-8 are listed. Text in STRING and TEXT is
// Latin-1, and text/plain has no charset.
var wlTextMimeTypes = []string{
	"text/plain;charset=utf-8",
	"UTF8_STRING",
}

// wlURIListMimeType is the MIME type of a list of files.
const wlURIListMimeType = "text/uri-list"

// wlDndActionCopy is the copy action of a drag.
const wlDndActionCopy = 1

// wlClipboardReadTimeout is the longest wait for the owner of the clipboard
// or the source of a drag to write its data.
const wlClipboardReadTimeout = time.Second

// wlClipboard is the state of the clipboard.
type wlClipboard struct {
	manager uintptr // wl_data_device_manager
	device  uintptr // wl_data_device

	// The source of the text that this program has set, while this program
	// owns the clipboard, and the text.
	source uintptr // wl_data_source
	text   string

	// The offers that the compositor has announced, with their MIME types.
	offers map[uintptr][]string
	// The offer of the current selection, or 0.
	selection uintptr // wl_data_offer
	// The offer of a drag that is over a window, or 0, and the window.
	drag       uintptr // wl_data_offer
	dragWindow *Window
	// The action that the compositor has chosen for the drag, from version 3
	// of wl_data_offer, or 0 when it has chosen none.
	dragAction uint32
}

// createDataDevice creates the data device of the seat, once both the seat
// and the manager exist.
func createDataDevice() {
	wl := &_glfw.platformWindow.wl
	c := &wl.clipboard
	if c.manager == 0 || wl.seat == 0 || c.device != 0 {
		return
	}
	c.device = wlConstructor(c.manager, wlDataDeviceManagerGetDataDevice, wlDataDeviceInterface, wlNewID, wlObject(wl.seat))
	if c.device == 0 {
		return
	}
	c.offers = map[uintptr][]string{}
	wlAddListener(c.device, dataDeviceListener)
}

// terminateClipboard destroys the objects of the clipboard.
func terminateClipboard() {
	c := &_glfw.platformWindow.wl.clipboard
	if c.source != 0 {
		wlDestroyRequest(c.source, wlDataSourceDestroy)
	}
	for offer := range c.offers {
		wlDestroyRequest(offer, wlDataOfferDestroy)
	}
	if c.device != 0 {
		if wlProxyGetVersion(c.device) >= 2 {
			wlDestroyRequest(c.device, wlDataDeviceRelease)
		} else {
			wlProxyDestroy(c.device)
		}
	}
	if c.manager != 0 {
		wlProxyDestroy(c.manager)
	}
	*c = wlClipboard{}
}

// destroyOffer destroys an offer that is no longer in use.
func (c *wlClipboard) destroyOffer(offer uintptr) {
	if offer == 0 {
		return
	}
	if _, ok := c.offers[offer]; !ok {
		return
	}
	delete(c.offers, offer)
	wlDestroyRequest(offer, wlDataOfferDestroy)
}

var dataDeviceListener = newWLListener(
	dataDeviceHandleDataOffer,
	dataDeviceHandleEnter,
	dataDeviceHandleLeave,
	dataDeviceHandleMotion,
	dataDeviceHandleDrop,
	dataDeviceHandleSelection,
)

func dataDeviceHandleDataOffer(data, device uintptr, offer uintptr) {
	c := &_glfw.platformWindow.wl.clipboard
	if offer == 0 {
		return
	}
	// The MIME types of the offer arrive as events of the offer, before the
	// event that says what the offer is for.
	c.offers[offer] = nil
	wlAddListener(offer, dataOfferListener)
}

func dataDeviceHandleEnter(data, device uintptr, serial uint32, surface uintptr, x, y int32, offer uintptr) {
	wl := &_glfw.platformWindow.wl
	c := &wl.clipboard
	c.destroyOffer(c.drag)
	c.drag = offer
	c.dragWindow = wl.windowsBySurface[surface]
	c.dragAction = 0
	if offer == 0 {
		return
	}

	// The window takes a list of files and nothing else. A drag over a
	// decoration is not a drag over the window.
	if c.dragWindow == nil || !dragOfferAccepted(c.offers[offer]) {
		wlRequest(offer, wlDataOfferAccept, wlUint(serial), wlArgument(0))
		return
	}
	s := newWLCString(wlURIListMimeType)
	wlRequest(offer, wlDataOfferAccept, wlUint(serial), s.arg())
	s.free()
	if wlProxyGetVersion(offer) >= 3 {
		wlRequest(offer, wlDataOfferSetActions, wlUint(wlDndActionCopy), wlUint(wlDndActionCopy))
	}
}

// dragOfferAccepted reports whether the window takes a drag with the given
// MIME types.
func dragOfferAccepted(mimeTypes []string) bool {
	return slices.Contains(mimeTypes, wlURIListMimeType)
}

func dataDeviceHandleLeave(data, device uintptr) {
	c := &_glfw.platformWindow.wl.clipboard
	c.destroyOffer(c.drag)
	c.drag = 0
	c.dragWindow = nil
}

func dataDeviceHandleMotion(data, device uintptr, time uint32, x, y int32) {
}

func dataDeviceHandleDrop(data, device uintptr) {
	c := &_glfw.platformWindow.wl.clipboard
	offer, window := c.drag, c.dragWindow
	c.drag = 0
	c.dragWindow = nil
	if offer == 0 {
		return
	}
	defer c.destroyOffer(offer)
	if window == nil || !dragOfferAccepted(c.offers[offer]) {
		return
	}

	text, err := readDataOffer(offer, wlURIListMimeType)
	if wlProxyGetVersion(offer) >= 3 && c.dragAction != 0 {
		// This tells the source that the drop is complete. It is an error
		// when the compositor has chosen no action.
		wlRequest(offer, wlDataOfferFinish)
	}
	if err != nil {
		_glfw.errors = append(_glfw.errors, err)
		return
	}
	if paths := parseUriList(text); len(paths) > 0 {
		window.inputDrop(paths)
	}
}

func dataDeviceHandleSelection(data, device uintptr, offer uintptr) {
	c := &_glfw.platformWindow.wl.clipboard
	if c.selection != offer {
		c.destroyOffer(c.selection)
	}
	c.selection = offer
}

var dataOfferListener = newWLListener(
	dataOfferHandleOffer,
	dataOfferHandleSourceActions,
	dataOfferHandleAction,
)

func dataOfferHandleOffer(data, offer uintptr, mimeType uintptr) {
	c := &_glfw.platformWindow.wl.clipboard
	if _, ok := c.offers[offer]; ok {
		c.offers[offer] = append(c.offers[offer], goString(mimeType))
	}
}

func dataOfferHandleSourceActions(data, offer uintptr, actions uint32) {
}

func dataOfferHandleAction(data, offer uintptr, action uint32) {
	c := &_glfw.platformWindow.wl.clipboard
	if offer == c.drag {
		c.dragAction = action
	}
}

var dataSourceListener = newWLListener(
	dataSourceHandleTarget,
	dataSourceHandleSend,
	dataSourceHandleCancelled,
	dataSourceHandleDndDropPerformed,
	dataSourceHandleDndFinished,
	dataSourceHandleAction,
)

func dataSourceHandleTarget(data, source uintptr, mimeType uintptr) {
}

func dataSourceHandleSend(data, source uintptr, mimeType uintptr, fd int32) {
	c := &_glfw.platformWindow.wl.clipboard
	if source != c.source || !slices.Contains(wlTextMimeTypes, goString(mimeType)) {
		_ = unix.Close(int(fd))
		return
	}
	sendClipboardText(int(fd), c.text)
}

// sendClipboardText writes the text to the pipe of a program that reads the
// clipboard, and closes the pipe. The reader may be slow, or may not read at
// all, so the write happens beside the main loop.
func sendClipboardText(fd int, text string) {
	f := os.NewFile(uintptr(fd), "clipboard")
	go func() {
		defer func() {
			_ = f.Close()
		}()
		_, _ = f.WriteString(text)
	}()
}

func dataSourceHandleCancelled(data, source uintptr) {
	// Another program has set the clipboard.
	c := &_glfw.platformWindow.wl.clipboard
	if source == c.source {
		c.source = 0
		c.text = ""
	}
	wlDestroyRequest(source, wlDataSourceDestroy)
}

func dataSourceHandleDndDropPerformed(data, source uintptr) {
}

func dataSourceHandleDndFinished(data, source uintptr) {
}

func dataSourceHandleAction(data, source uintptr, action uint32) {
}

// chooseTextMimeType returns the MIME type to read text with from an offer
// with the given types, or an empty string when the offer has no text.
func chooseTextMimeType(offered []string) string {
	for _, mimeType := range wlTextMimeTypes {
		if slices.Contains(offered, mimeType) {
			return mimeType
		}
	}
	return ""
}

func platformSetClipboardStringWayland(str string) error {
	wl := &_glfw.platformWindow.wl
	c := &wl.clipboard

	if c.device == 0 {
		// Without a data device the text stays in this program.
		c.text = str
		return nil
	}

	if c.source != 0 {
		wlDestroyRequest(c.source, wlDataSourceDestroy)
		c.source = 0
	}
	c.source = wlConstructor(c.manager, wlDataDeviceManagerCreateDataSource, wlDataSourceInterface, wlNewID)
	if c.source == 0 {
		return fmt.Errorf("%w: wayland: failed to create the clipboard data source", ErrPlatform)
	}
	wlAddListener(c.source, dataSourceListener)
	for _, mimeType := range wlTextMimeTypes {
		s := newWLCString(mimeType)
		wlRequest(c.source, wlDataSourceOffer, s.arg())
		s.free()
	}
	c.text = str

	// The compositor only accepts the selection from the program that got
	// the input event with this serial.
	wlRequest(c.device, wlDataDeviceSetSelection, wlObject(c.source), wlUint(wl.inputSerial))
	return flushDisplay()
}

func platformGetClipboardStringWayland() (string, error) {
	wl := &_glfw.platformWindow.wl
	c := &wl.clipboard

	// The text of this program needs no trip through the compositor.
	if c.source != 0 || c.device == 0 {
		return c.text, nil
	}
	if c.selection == 0 {
		// The X11 platform reports an empty clipboard in the same way.
		return "", fmt.Errorf("%w: wayland: the clipboard is empty", ErrFormatUnavailable)
	}
	mimeType := chooseTextMimeType(c.offers[c.selection])
	if mimeType == "" {
		return "", fmt.Errorf("%w: wayland: the clipboard holds no text", ErrFormatUnavailable)
	}

	return readDataOffer(c.selection, mimeType)
}

// readDataOffer asks the owner of an offer for its data in a MIME type and
// reads the data. It does not wait for the owner without an end.
//
// No events are handled during the wait, because a read can start from an
// event handler, such as the handler of a drop or a key callback that pastes,
// and the handlers must not run inside each other. The owner is another
// program, which writes without help from this one.
func readDataOffer(offer uintptr, mimeType string) (string, error) {
	// Only the end that this program reads is non-blocking. The other end
	// goes to the owner, which may not expect a non-blocking pipe.
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_CLOEXEC); err != nil {
		return "", fmt.Errorf("%w: wayland: failed to create the data pipe: %v", ErrPlatform, err)
	}
	defer func() {
		_ = unix.Close(fds[0])
	}()
	if err := unix.SetNonblock(fds[0], true); err != nil {
		_ = unix.Close(fds[1])
		return "", fmt.Errorf("%w: wayland: failed to set up the data pipe: %v", ErrPlatform, err)
	}

	s := newWLCString(mimeType)
	wlRequest(offer, wlDataOfferReceive, s.arg(), wlInt(int32(fds[1])))
	s.free()
	// The owner writes to its copy of the descriptor. This program must
	// close its own copy, or the end of the text would never arrive.
	_ = unix.Close(fds[1])
	if err := flushDisplay(); err != nil {
		return "", err
	}

	var text []byte
	buf := make([]byte, 4096)
	// The time limit starts again each time data arrives, so that a slow
	// owner of a long text is not cut off.
	deadline := time.Now().Add(wlClipboardReadTimeout)
	for {
		n, err := unix.Read(fds[0], buf)
		switch {
		case n > 0:
			text = append(text, buf[:n]...)
			deadline = time.Now().Add(wlClipboardReadTimeout)
			continue
		case n == 0 && err == nil:
			// The owner has closed the pipe, so the text is complete.
			return string(text), nil
		case errors.Is(err, unix.EINTR):
			continue
		case !errors.Is(err, unix.EAGAIN):
			return "", fmt.Errorf("%w: wayland: failed to read the data: %v", ErrPlatform, err)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", fmt.Errorf("%w: wayland: the owner of the data did not answer", ErrPlatform)
		}
		pfd := []unix.PollFd{{Fd: int32(fds[0]), Events: unix.POLLIN}}
		if _, err := unix.Poll(pfd, int(remaining.Milliseconds())+1); err != nil && !errors.Is(err, unix.EINTR) {
			return "", fmt.Errorf("%w: wayland: failed to wait for the data: %v", ErrPlatform, err)
		}
	}
}
