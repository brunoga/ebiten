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

//go:build freebsd || netbsd

package glfw

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// createAnonymousFile returns a file that has no name, for the shared memory
// of a wl_shm pool. The file is made in XDG_RUNTIME_DIR, which is in memory
// on most systems, and its name is removed at once.
func createAnonymousFile() (int, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return -1, fmt.Errorf("%w: wayland: XDG_RUNTIME_DIR is not set", ErrPlatform)
	}
	f, err := os.CreateTemp(dir, "ebitengine-shm-*")
	if err != nil {
		return -1, err
	}
	defer func() {
		_ = f.Close()
	}()
	if err := os.Remove(f.Name()); err != nil {
		return -1, err
	}
	// The file of os.File closes with it, so the caller gets a copy.
	return unix.Dup(int(f.Fd()))
}
