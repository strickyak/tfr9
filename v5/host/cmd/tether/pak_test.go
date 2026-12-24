package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestPakZip(t *testing.T, dir, name string, files map[string]string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for k, v := range files {
		hdr := &zip.FileHeader{
			Name:   k,
			Method: zip.Store, // stored (zip -0)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseManifestReader(t *testing.T) {
	raw := `
# Comment line
name = jamesbrown
version = 2026-11-27
description = NitrOS-9 Level 2
boards = tfr911h, centipede32z
pass_ctrl_c = true
os9_level = 2
coco3_display = false
passive_boot = true
ram_verbose = true
foggynet = true
foggynet_drive0 = hdb_dw0.dsk
foggynet_drive1 = hdb_dw1.dsk
terminal = cooked # inline comment
rw = disk0.dsk, disk1.dsk
`
	m := parseManifestReader(strings.NewReader(raw))
	if m.Name != "jamesbrown" || m.Version != "2026-11-27" {
		t.Fatalf("unexpected name/version: %+v", m)
	}
	if len(m.Boards) != 2 || m.Boards[0] != "tfr911h" || m.Boards[1] != "centipede32z" {
		t.Fatalf("unexpected boards: %+v", m.Boards)
	}
	if !m.HasPassCtrlC || !m.PassCtrlC {
		t.Fatalf("expected pass_ctrl_c=true, got %+v", m)
	}
	if !m.HasOs9Level || m.Os9Level != 2 {
		t.Fatalf("expected os9_level=2, got %+v", m)
	}
	if !m.HasFoggynet || !m.Foggynet {
		t.Fatalf("expected foggynet=true, got %+v", m)
	}
	if !m.HasPassiveBoot || !m.PassiveBoot {
		t.Fatalf("expected passive_boot=true, got %+v", m)
	}
	if !m.HasRamVerbose || !m.RamVerbose {
		t.Fatalf("expected ram_verbose=true, got %+v", m)
	}
	if m.FoggynetDrives[0] != "hdb_dw0.dsk" || m.FoggynetDrives[1] != "hdb_dw1.dsk" {
		t.Fatalf("unexpected foggynet drives: %+v", m.FoggynetDrives)
	}
	if m.Terminal != "cooked" {
		t.Fatalf("expected terminal=cooked, got %q", m.Terminal)
	}
	if len(m.RwFiles) != 2 || m.RwFiles[0] != "disk0.dsk" || m.RwFiles[1] != "disk1.dsk" {
		t.Fatalf("unexpected rw files: %+v", m.RwFiles)
	}

	prevFoggy := *FOGGYNET
	prevDw0 := *DW_DRIVE0
	prevRamVerbose := *RAM_VERBOSE
	defer func() {
		*FOGGYNET = prevFoggy
		*DW_DRIVE0 = prevDw0
		*RAM_VERBOSE = prevRamVerbose
	}()

	fm := PakManifest{Foggynet: true, HasFoggynet: true, RamVerbose: true, HasRamVerbose: true, FoggynetDrives: [4]string{"hdb_dw0.dsk"}}
	*FOGGYNET = false
	*DW_DRIVE0 = ""
	*RAM_VERBOSE = false
	ApplyPakManifestDefaults(fm, map[string]bool{})
	if !*FOGGYNET {
		t.Fatalf("expected ApplyPakManifestDefaults to enable *FOGGYNET")
	}
	if !*RAM_VERBOSE {
		t.Fatalf("expected ApplyPakManifestDefaults to enable *RAM_VERBOSE")
	}
	if *DW_DRIVE0 != "hdb_dw0.dsk" {
		t.Fatalf("expected ApplyPakManifestDefaults to set *DW_DRIVE0, got %q", *DW_DRIVE0)
	}
	*FOGGYNET = false
	*RAM_VERBOSE = false
	*DW_DRIVE0 = "/custom.dsk"
	ApplyPakManifestDefaults(fm, map[string]bool{"foggynet": true, "dw0": true, "ram_verbose": true})
	if *FOGGYNET {
		t.Fatalf("expected explicit -foggynet=false to win over manifest foggynet=true")
	}
	if *RAM_VERBOSE {
		t.Fatalf("expected explicit -ram_verbose=false to win over manifest ram_verbose=true")
	}
	if *DW_DRIVE0 != "/custom.dsk" {
		t.Fatalf("expected explicit -dw0 to win over manifest foggynet_drive0, got %q", *DW_DRIVE0)
	}
	if !pakArgvRequestsCoco3Host([]string{"512k", "coco3"}) || !pakArgvRequestsCoco3Host([]string{"COCO3"}) {
		t.Fatalf("expected pakArgvRequestsCoco3Host to match coco3")
	}
	if pakArgvRequestsCoco3Host([]string{"coco2", "512k"}) {
		t.Fatalf("expected pakArgvRequestsCoco3Host to be false for coco2")
	}
}

func TestMountPakZipReadOnlyAndRwStaging(t *testing.T) {
	tmp := t.TempDir()
	pakPath := createTestPakZip(t, tmp, "demo.pak", map[string]string{
		"run.tcl":      "bye\n",
		"manifest.txt": "name = demo\nrw = disk0.dsk\n",
		"disk0.dsk":    "DISKDATA",
		"startup":      "echo hi\n",
		"startup.bas":  "10 PRINT \"HI\"\n",
		"startup.type": "DOS\\r",
	})

	prevActive := activePak
	defer func() {
		CleanupPak()
		activePak = prevActive
	}()

	pm, err := MountPak(pakPath, "")
	if err != nil {
		t.Fatalf("MountPak failed: %v", err)
	}
	if pm.VfsPath != "/pak/demo.pak" {
		t.Fatalf("expected /pak/demo.pak, got %q", pm.VfsPath)
	}
	if pm.RwDir == "" {
		t.Fatalf("expected RwDir to be staged for rw = disk0.dsk")
	}

	// Verify /pak root stat & dir_open
	resp := handlePakRpcReq(RpcRequest{Method: "stat", Path: "@pak"})
	if resp.Status != 0 || resp.IsDir != 1 {
		t.Fatalf("stat @pak failed: %+v", resp)
	}

	// Verify /pak/demo.pak is strictly read-only
	roOpen := handlePakRpcReq(RpcRequest{Method: "open", Path: "@pak/demo.pak", Flags: 3 /* LFS_O_RDWR */})
	if roOpen.Status == 0 {
		t.Fatalf("expected RDWR open of immutable .pak to fail")
	}
	rdOpen := handlePakRpcReq(RpcRequest{Method: "open", Path: "@pak/demo.pak", Flags: 1 /* LFS_O_RDONLY */})
	if rdOpen.Status != 0 {
		t.Fatalf("expected RDONLY open of .pak to succeed: %+v", rdOpen)
	}
	handleRpcReq(RpcRequest{Method: "close", Handle: rdOpen.Handle})

	// Verify /pak/rw/disk0.dsk is writable
	rwOpen := handlePakRpcReq(RpcRequest{Method: "open", Path: "@pak/rw/disk0.dsk", Flags: 3 /* LFS_O_RDWR */})
	if rwOpen.Status != 0 {
		t.Fatalf("expected RDWR open of /pak/rw/disk0.dsk to succeed: %+v", rwOpen)
	}
	handleRpcReq(RpcRequest{Method: "close", Handle: rwOpen.Handle})

	// Verify ParsePakHooks detects startup, startup.bas, startup.type
	hooks, err := pm.ParsePakHooks(nil)
	if err != nil {
		t.Fatalf("ParsePakHooks failed: %v", err)
	}
	if string(hooks.StartupText) != "echo hi\n" {
		t.Fatalf("unexpected StartupText: %q", string(hooks.StartupText))
	}
	if hooks.BasFilePath == "" || !hooks.Autorun {
		t.Fatalf("expected BasFilePath + Autorun=true, got %+v", hooks)
	}
	os.Remove(hooks.BasFilePath)
	if hooks.TypeText != "DOS\r" {
		t.Fatalf("expected TypeText=%q, got %q", "DOS\r", hooks.TypeText)
	}

	// Verify nostartup=1 disables hooks
	hooksOff, err := pm.ParsePakHooks([]string{"nostartup=1"})
	if err != nil {
		t.Fatalf("ParsePakHooks(nostartup=1) failed: %v", err)
	}
	if len(hooksOff.StartupText) != 0 || hooksOff.BasFilePath != "" || hooksOff.TypeText != "" {
		t.Fatalf("expected empty hooks with nostartup=1, got %+v", hooksOff)
	}
}

func TestPakDriveOverrides(t *testing.T) {
	tmp := t.TempDir()
	pakPath := createTestPakZip(t, tmp, "demo.pak", map[string]string{
		"run.tcl":      "bye\n",
		"manifest.txt": "name = demo\nrw = disk0.dsk\n",
		"disk0.dsk":    "ORIG",
	})
	d0Path := filepath.Join(tmp, "custom0.dsk")
	d1Path := filepath.Join(tmp, "custom1.dsk")
	vhd0Path := filepath.Join(tmp, "custom0.vhd")
	dw0Path := filepath.Join(tmp, "custom_dw0.dsk")
	for p, content := range map[string]string{
		d0Path:   "CUSTOM_D0",
		d1Path:   "CUSTOM_D1",
		vhd0Path: "CUSTOM_VHD0",
		dw0Path:  "CUSTOM_DW0",
	} {
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	prevActive := activePak
	prevDw0 := *DW_DRIVE0
	defer func() {
		CleanupPak()
		activePak = prevActive
		*DW_DRIVE0 = prevDw0
	}()

	pm, err := MountPak(pakPath, "")
	if err != nil {
		t.Fatalf("MountPak failed: %v", err)
	}

	explicit := map[string]bool{}
	rewritten, err := pm.ApplyDriveOverrides(
		map[string]string{"drive0": d1Path}, // flag overridden by argv drive0= below
		[]string{"512k", "drive0=" + d0Path, "d1=" + d1Path, "vhd0=" + vhd0Path, "dw0=" + dw0Path},
		explicit,
	)
	if err != nil {
		t.Fatalf("ApplyDriveOverrides failed: %v", err)
	}
	gotArgv := strings.Join(rewritten, " ")
	wantArgv := "512k drive0=/pak/override/drive0 drive1=/pak/override/drive1 vhd0=/pak/override/vhd0"
	if gotArgv != wantArgv {
		t.Fatalf("rewritten argv = %q, want %q", gotArgv, wantArgv)
	}
	if *DW_DRIVE0 != dw0Path || !explicit["dw0"] {
		t.Fatalf("expected dw0 override to set *DW_DRIVE0=%q and explicit[dw0]=true, got %q / %v", dw0Path, *DW_DRIVE0, explicit["dw0"])
	}

	// Verify /pak/override/drive0 resolves to d0Path and is readable/writable via VFS RPC
	st := handlePakRpcReq(RpcRequest{Method: "stat", Path: "@pak/override/drive0"})
	if st.Status != 0 || st.Size != len("CUSTOM_D0") {
		t.Fatalf("stat @pak/override/drive0 failed: %+v", st)
	}
	op := handlePakRpcReq(RpcRequest{Method: "open", Path: "@pak/override/drive0", Flags: 3})
	if op.Status != 0 {
		t.Fatalf("open @pak/override/drive0 failed: %+v", op)
	}
	rd := handleRpcReq(RpcRequest{Method: "read", Handle: op.Handle, Length: 16})
	handleRpcReq(RpcRequest{Method: "close", Handle: op.Handle})
	if rd.Status != 0 || string(rd.Data) != "CUSTOM_D0" {
		t.Fatalf("read @pak/override/drive0 = %q (status %d), want CUSTOM_D0", string(rd.Data), rd.Status)
	}

	// Unconfigured override slot returns error
	missing := handlePakRpcReq(RpcRequest{Method: "stat", Path: "@pak/override/drive2"})
	if missing.Status == 0 {
		t.Fatalf("expected stat @pak/override/drive2 to fail when not overridden")
	}

	// Missing host file returns error
	if _, err := pm.ApplyDriveOverrides(nil, []string{"drive2=" + filepath.Join(tmp, "nope.dsk")}, nil); err == nil {
		t.Fatalf("expected error for missing override file")
	}
}

func TestDetectPakHelpAndReadPakHelp(t *testing.T) {
	tmp := t.TempDir()
	pakZip := createTestPakZip(t, tmp, "demo.pak", map[string]string{
		"manifest.txt": "name = demo\ndescription = Demo Pak\n",
		"run.tcl":      "bye\n",
		"usage.txt":    "demo.pak -- Usage text here\n",
		"README.md":    "# Demo README\n",
	})
	fallbackZip := createTestPakZip(t, tmp, "fallback.pak", map[string]string{
		"manifest.txt": "name = fallback\n",
		"run.tcl":      "bye\n",
		"README.md":    "# Fallback README\n",
	})

	cases := []struct {
		args      []string
		wantHelp  bool
		wantPak   string
	}{
		{[]string{"--help"}, false, ""},
		{[]string{"-h"}, false, ""},
		{[]string{pakZip}, false, pakZip},
		{[]string{pakZip, "help"}, true, pakZip},
		{[]string{pakZip, "-help"}, true, pakZip},
		{[]string{pakZip, "--help"}, true, pakZip},
		{[]string{pakZip, "h"}, true, pakZip},
		{[]string{pakZip, "-h"}, true, pakZip},
		{[]string{pakZip, "--h"}, true, pakZip},
		{[]string{pakZip, "run=help"}, true, pakZip},
		{[]string{"-pak", pakZip, "-h"}, true, pakZip},
		{[]string{"--pak=" + pakZip, "-run=help"}, true, pakZip},
		{[]string{"-run", "help", pakZip}, true, pakZip},
	}
	for _, tc := range cases {
		gotPak, gotHelp := detectPakHelpRequest(tc.args)
		if gotHelp != tc.wantHelp || gotPak != tc.wantPak {
			t.Errorf("detectPakHelpRequest(%v) = (%q, %v), want (%q, %v)",
				tc.args, gotPak, gotHelp, tc.wantPak, tc.wantHelp)
		}
	}

	txt, err := ReadPakHelp(pakZip)
	if err != nil || !strings.Contains(txt, "Usage text here") {
		t.Fatalf("ReadPakHelp(usage.txt) = %q, %v", txt, err)
	}
	fb, err := ReadPakHelp(fallbackZip)
	if err != nil || !strings.Contains(fb, "Fallback README") {
		t.Fatalf("ReadPakHelp(README fallback) = %q, %v", fb, err)
	}
}

func TestExtractPakRunMode(t *testing.T) {
	mode, exp, out := extractPakRunMode([]string{"512k"}, "", false)
	if mode != "auto" || exp || strings.Join(out, " ") != "512k" {
		t.Fatalf("default: got (%q, %v, %v)", mode, exp, out)
	}

	mode, exp, out = extractPakRunMode([]string{"coco3", "run="}, "", false)
	if mode != "none" || !exp || strings.Join(out, " ") != "coco3 run=none" {
		t.Fatalf("run=: got (%q, %v, %v)", mode, exp, out)
	}

	mode, exp, out = extractPakRunMode([]string{"hat"}, "fuji", true)
	if mode != "fuji" || !exp || strings.Join(out, " ") != "hat run=fuji" {
		t.Fatalf("-run=fuji: got (%q, %v, %v)", mode, exp, out)
	}

	mode, exp, out = extractPakRunMode([]string{"run=lobby", "512k"}, "fuji", true)
	if mode != "lobby" || !exp || strings.Join(out, " ") != "512k run=lobby" {
		t.Fatalf("argv overrides flag: got (%q, %v, %v)", mode, exp, out)
	}
}
