//go:build windows

package main

import (
	"sort"

	"golang.org/x/sys/windows/registry"
)

// discoverCandidateWires enumerates active Windows COM ports from
// HKLM\HARDWARE\DEVICEMAP\SERIALCOMM.
func discoverCandidateWires() ([]string, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return nil, true
	}
	defer k.Close()

	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, true
	}
	var out []string
	for _, name := range names {
		val, _, err := k.GetStringValue(name)
		if err == nil && val != "" {
			out = append(out, val)
		}
	}
	sort.Strings(out)
	return out, true
}
