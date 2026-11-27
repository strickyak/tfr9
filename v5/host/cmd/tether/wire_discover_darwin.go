//go:build darwin

package main

import (
	"path/filepath"
	"sort"
)

// discoverCandidateWires returns macOS USB CDC ACM callout devices (/dev/cu.usbmodem*).
func discoverCandidateWires() ([]string, bool) {
	matches, err := filepath.Glob("/dev/cu.usbmodem*")
	if err != nil {
		return nil, true
	}
	sort.Strings(matches)
	return matches, true
}
