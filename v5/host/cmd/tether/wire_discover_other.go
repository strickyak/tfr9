//go:build !linux && !darwin && !windows

package main

// discoverCandidateWires reports that automatic wire discovery by board label
// is not supported on this platform.
func discoverCandidateWires() ([]string, bool) {
	return nil, false
}
