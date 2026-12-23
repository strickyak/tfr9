package main

import (
	"fmt"
	"strings"
)

// TraceMode selects which 6809/6309 bus cycles the firmware streams over USB.
// Matches C++ enum TraceMode in firmware/lib/core/config.h and Tcl/CLI `trace`:
//   none=0, mirror=1, write(s)=2, all=3, [future: allplus=4].
type TraceMode uint8

const (
	TRACE_NONE               TraceMode = 0 // none: stream no bus cycles
	TRACE_MIRROR_SCREEN      TraceMode = 1 // mirror: video/MMU/SAM/palette regs + active framebuffer writes
	TRACE_WRITES             TraceMode = 2 // write(s): stream all CPU write cycles
	TRACE_READS_WRITES       TraceMode = 3 // all: reads & writes (may omit known idle cycles from LIC/FIC or heuristics)
	TRACE_READS_WRITES_IDLES TraceMode = 4 // allplus (future): reads, writes & every idle cycle for exact routine timing
)

func (m TraceMode) String() string {
	switch m {
	case TRACE_NONE:
		return "none"
	case TRACE_MIRROR_SCREEN:
		return "mirror"
	case TRACE_WRITES:
		return "writes"
	case TRACE_READS_WRITES:
		return "all"
	case TRACE_READS_WRITES_IDLES:
		return "allplus"
	default:
		return fmt.Sprintf("unknown(%d)", uint8(m))
	}
}

// ParseTraceMode parses a Tcl/CLI trace mode string (none/0, mirror/1, write/writes/2, all/3, allplus/4).
func ParseTraceMode(s string) (TraceMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "0", "none":
		return TRACE_NONE, nil
	case "1", "mirror", "mirror_screen":
		return TRACE_MIRROR_SCREEN, nil
	case "2", "write", "writes":
		return TRACE_WRITES, nil
	case "3", "all", "reads_writes":
		return TRACE_READS_WRITES, nil
	case "4", "allplus", "reads_writes_idles":
		return TRACE_READS_WRITES_IDLES, nil
	default:
		return TRACE_NONE, fmt.Errorf("invalid trace mode %q (expected none|mirror|write|writes|all|allplus or 0..4)", s)
	}
}
