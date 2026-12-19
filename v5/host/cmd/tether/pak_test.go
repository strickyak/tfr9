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
	defer func() {
		*FOGGYNET = prevFoggy
		*DW_DRIVE0 = prevDw0
	}()

	fm := PakManifest{Foggynet: true, HasFoggynet: true, FoggynetDrives: [4]string{"hdb_dw0.dsk"}}
	*FOGGYNET = false
	*DW_DRIVE0 = ""
	ApplyPakManifestDefaults(fm, map[string]bool{})
	if !*FOGGYNET {
		t.Fatalf("expected ApplyPakManifestDefaults to enable *FOGGYNET")
	}
	if *DW_DRIVE0 != "hdb_dw0.dsk" {
		t.Fatalf("expected ApplyPakManifestDefaults to set *DW_DRIVE0, got %q", *DW_DRIVE0)
	}
	*FOGGYNET = false
	*DW_DRIVE0 = "/custom.dsk"
	ApplyPakManifestDefaults(fm, map[string]bool{"foggynet": true, "dw0": true})
	if *FOGGYNET {
		t.Fatalf("expected explicit -foggynet=false to win over manifest foggynet=true")
	}
	if *DW_DRIVE0 != "/custom.dsk" {
		t.Fatalf("expected explicit -dw0 to win over manifest foggynet_drive0, got %q", *DW_DRIVE0)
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
