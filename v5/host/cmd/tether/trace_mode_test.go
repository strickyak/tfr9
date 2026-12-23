package main

import "testing"

func TestParseTraceMode(t *testing.T) {
	cases := []struct {
		in   string
		want TraceMode
		name string
	}{
		{"0", TRACE_NONE, "none"},
		{"none", TRACE_NONE, "none"},
		{"NONE", TRACE_NONE, "none"},
		{"1", TRACE_MIRROR_SCREEN, "mirror"},
		{"mirror", TRACE_MIRROR_SCREEN, "mirror"},
		{"2", TRACE_WRITES, "writes"},
		{"write", TRACE_WRITES, "writes"},
		{"writes", TRACE_WRITES, "writes"},
		{"3", TRACE_READS_WRITES, "all"},
		{"all", TRACE_READS_WRITES, "all"},
		{"4", TRACE_READS_WRITES_IDLES, "allplus"},
		{"allplus", TRACE_READS_WRITES_IDLES, "allplus"},
	}
	for _, tc := range cases {
		got, err := ParseTraceMode(tc.in)
		if err != nil {
			t.Errorf("ParseTraceMode(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseTraceMode(%q) = %d, want %d", tc.in, got, tc.want)
		}
		if got.String() != tc.name {
			t.Errorf("TraceMode(%d).String() = %q, want %q", got, got.String(), tc.name)
		}
	}
	if _, err := ParseTraceMode("bogus"); err == nil {
		t.Errorf("ParseTraceMode(\"bogus\") expected error, got nil")
	}
}
