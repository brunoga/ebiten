// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

//go:build freebsd || linux || netbsd

package glfw

var ParseUriList = parseUriList

var PackXSyncValue = packXSyncValue

const PlatformEnvironmentVariable = platformEnvironmentVariable

// PlatformCandidateIDs returns the platforms that platformCandidates
// chooses, as their IDs.
func PlatformCandidateIDs() (ids []int, explicit bool, err error) {
	candidates, explicit, err := platformCandidates()
	for _, candidate := range candidates {
		ids = append(ids, candidate.id)
	}
	return ids, explicit, err
}
