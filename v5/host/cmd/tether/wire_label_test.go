package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsLabelSelector(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"id=yksi", true},
		{"name=yksi-1", true},
		{"b=tfr9,v=911h", true},
		{"p=1,b=centipede,id=z10", true},
		{"/dev/ttyACM0", false},
		{"/dev/serial/by-id/usb-Raspberry_Pi_Pico_E05B-if00", false},
		{"/dev/cu.usbmodem1101", false},
		{"COM3", false},
		{`\\.\COM12`, false},
		{"exec:gep9 -disk0=foo.dsk", false},
		{"tcp://127.0.0.1:2323", false},
		{"unix:///tmp/foo.sock", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isLabelSelector(tc.in); got != tc.want {
			t.Errorf("isLabelSelector(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestParseLabelKVAndMatch(t *testing.T) {
	yksi := "p=1,b=tfr9,v=911h,mhz=250,id=yksi,name=yksi-1"
	z10 := "p=1,b=centipede,v=32z,mhz=250,seed=1fbf5fb9-38f3-4c81-9da5-1ea8d08c3dd8,h=pizga.net,name=Vinelix,id=z10"

	good := []struct {
		sel   string
		label string
		match bool
	}{
		{"id=yksi", yksi, true},
		{"id=yksi", z10, false},
		{"name=yksi-1", yksi, true},
		{"b=tfr9,v=911h", yksi, true},
		{"b=tfr9,v=32z", yksi, false},
		{"b=centipede,v=32z", z10, true},
		{"name=Vinelix,id=z10", z10, true},
		{"p=1", yksi, true},
		{"p=1", z10, true},
	}
	for _, tc := range good {
		want, err := parseLabelKV(tc.sel, true)
		if err != nil {
			t.Fatalf("parseLabelKV(%q) unexpected error: %v", tc.sel, err)
		}
		if got := labelMatchesSelector(tc.label, want); got != tc.match {
			t.Errorf("labelMatchesSelector(%q, %q) = %v, want %v", tc.label, tc.sel, got, tc.match)
		}
	}

	bad := []string{"", "id=", "=yksi", "foo", "id=yksi,", "id=yksi,bad"}
	for _, sel := range bad {
		if _, err := parseLabelKV(sel, true); err == nil {
			t.Errorf("parseLabelKV(%q, strict=true) expected error, got nil", sel)
		}
	}
}

func TestIsSerialDeviceWire(t *testing.T) {
	yes := []string{
		"/dev/ttyACM0",
		"/dev/serial/by-id/usb-Raspberry_Pi_Pico_E05B94A584AB7256-if00",
		"/dev/cu.usbmodem14201",
		"COM3",
	}
	for _, w := range yes {
		if !isSerialDeviceWire(w) {
			t.Errorf("isSerialDeviceWire(%q) = false, want true", w)
		}
	}
	no := []string{
		"",
		"id=yksi",
		"b=tfr9,v=911h",
		"exec:/bin/true",
		"tcp://127.0.0.1:9999",
		"unix:///tmp/sock",
	}
	for _, w := range no {
		if isSerialDeviceWire(w) {
			t.Errorf("isSerialDeviceWire(%q) = true, want false", w)
		}
	}
}

func TestFormatScanDevice(t *testing.T) {
	dir := t.TempDir()
	// Resolve TempDir itself in case /tmp is a symlink (e.g. macOS /private/tmp).
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(dir): %v", err)
	}
	target := filepath.Join(realDir, "ttyACM0")
	if err := os.WriteFile(target, nil, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	link := filepath.Join(realDir, "usb-Raspberry_Pi_Pico-if00")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}

	if got, want := formatScanDevice(target), target; got != want {
		t.Errorf("formatScanDevice(direct) = %q, want %q", got, want)
	}
	if got, want := formatScanDevice(link), link+"  "+target; got != want {
		t.Errorf("formatScanDevice(symlink) = %q, want %q", got, want)
	}

	lbl := "p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201"
	sessions := []SessionInfo{
		{Tether: true, Port: 8080, PID: 4242, Wire: target, Label: lbl},
	}
	// Session opened via direct /dev/ttyACM0 must match candidate symlink /dev/serial/by-id/...
	matched := findSessionForDevice(link, "", sessions)
	if matched == nil || matched.Port != 8080 || matched.PID != 4242 {
		t.Fatalf("findSessionForDevice(symlink) = %+v, want port=8080 pid=4242", matched)
	}
	wantLine := link + "  " + target + "  " + lbl + "  http://localhost:8080  pid=4242"
	if got := formatScanLine(link, "", matched); got != wantLine {
		t.Errorf("formatScanLine = %q, want %q", got, wantLine)
	}
	wantNoSess := link + "  " + target + "  " + lbl
	if got := formatScanLine(link, lbl, nil); got != wantNoSess {
		t.Errorf("formatScanLine(nil sess) = %q, want %q", got, wantNoSess)
	}
}
