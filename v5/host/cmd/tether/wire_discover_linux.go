//go:build linux

package main

import (
	"path/filepath"
	"sort"
)

// discoverCandidateWires returns Linux serial devices that may be an attached
// RP2350B board. Prefers stable /dev/serial/by-id/ paths over /dev/ttyACM*
// and deduplicates by resolved device path.
func discoverCandidateWires() ([]string, bool) {
	seenReal := make(map[string]bool)
	var out []string

	addGlob := func(pattern string) {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return
		}
		sort.Strings(matches)
		for _, m := range matches {
			realPath, err := filepath.EvalSymlinks(m)
			if err != nil {
				realPath = m
			}
			if seenReal[realPath] {
				continue
			}
			seenReal[realPath] = true
			out = append(out, m)
		}
	}

	// Prefer stable by-id paths so watchdog reboots keep the exact same board path.
	addGlob("/dev/serial/by-id/usb-Raspberry_Pi_Pico_*-if00")
	addGlob("/dev/ttyACM*")
	return out, true
}
