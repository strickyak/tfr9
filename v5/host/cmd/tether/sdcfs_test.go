package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func setupSdcFixture(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "sdc")
	outside = filepath.Join(base, "outside")
	for _, d := range []string{root, filepath.Join(root, "GAMES"), outside} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "startup.cfg"), []byte("0=/SDCEXP.DSK\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "GAMES", "Donkey.dsk"), []byte("DSKDATA"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("nope"), 0644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.dsk"))
	}
	old := *SDC_DIR
	*SDC_DIR = root
	t.Cleanup(func() { *SDC_DIR = old })
	return root, outside
}

func TestSdcDisabledWhenUnset(t *testing.T) {
	old := *SDC_DIR
	*SDC_DIR = ""
	t.Cleanup(func() { *SDC_DIR = old })

	r := handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc"})
	if r.Status == 0 {
		t.Fatalf("expected stat @sdc to fail when -sdc is unset")
	}
}

func TestSdcCaseInsensitiveAndTraversal(t *testing.T) {
	setupSdcFixture(t)

	// Root stat
	r := handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc"})
	if r.Status != 0 || r.IsDir != 1 {
		t.Fatalf("stat @sdc failed: %+v", r)
	}

	// Case-insensitive file & directory lookup
	r = handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/STARTUP.CFG"})
	if r.Status != 0 || r.IsDir != 0 || r.Size != 15 {
		t.Fatalf("stat @sdc/STARTUP.CFG failed: %+v", r)
	}
	r = handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/games/DONKEY.DSK"})
	if r.Status != 0 || r.Size != 7 {
		t.Fatalf("stat @sdc/games/DONKEY.DSK failed: %+v", r)
	}

	// Open + read case-insensitive
	o := handleRpcReq(RpcRequest{Method: "open", Path: "@sdc/games/DONKEY.DSK", Flags: 1})
	if o.Status != 0 {
		t.Fatalf("open failed: %+v", o)
	}
	rd := handleRpcReq(RpcRequest{Method: "read", Handle: o.Handle, Length: 16})
	if rd.Status != 0 || string(rd.Data) != "DSKDATA" {
		t.Fatalf("read failed: %+v", rd)
	}
	_ = handleRpcReq(RpcRequest{Method: "close", Handle: o.Handle})

	// Traversal escape must stay jailed inside @sdc
	r = handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/../../outside/secret.txt"})
	if r.Status == 0 {
		t.Fatalf("expected traversal escape to fail: %+v", r)
	}

	// Symlink must be invisible
	if runtime.GOOS != "windows" {
		r = handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/LINK.DSK"})
		if r.Status == 0 {
			t.Fatalf("expected symlink to be invisible: %+v", r)
		}
	}
}

func TestSdcMkdirRenameRemove(t *testing.T) {
	setupSdcFixture(t)

	if r := handleRpcReq(RpcRequest{Method: "mkdir", Path: "@sdc/SUB"}); r.Status != 0 {
		t.Fatalf("mkdir failed: %+v", r)
	}
	if r := handleRpcReq(RpcRequest{Method: "rename", Path: "@sdc/sub", Path2: "@sdc/SUB2"}); r.Status != 0 {
		t.Fatalf("rename failed: %+v", r)
	}
	if r := handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/SUB2"}); r.Status != 0 || r.IsDir != 1 {
		t.Fatalf("stat renamed dir failed: %+v", r)
	}
	if r := handleRpcReq(RpcRequest{Method: "remove", Path: "@sdc/SUB2"}); r.Status != 0 {
		t.Fatalf("remove failed: %+v", r)
	}
}

func TestSdcReadOnlyRootWithSdcxCfg(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0555 test is POSIX-only")
	}
	root, _ := setupSdcFixture(t)
	if err := os.Chmod(root, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(root, 0755)
		sdcOverlayMu.Lock()
		if sdcOverlayDir != "" {
			_ = os.RemoveAll(sdcOverlayDir)
			sdcOverlayDir = ""
		}
		sdcOverlayMu.Unlock()
	})

	// Before creation, stat @sdc/SDCX.CFG must report not found.
	if r := handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/SDCX.CFG"}); r.Status == 0 {
		t.Fatalf("expected SDCX.CFG not found initially: %+v", r)
	}
	// Creating SDCX.CFG on read-only root must succeed via writable overlay.
	o := handleRpcReq(RpcRequest{Method: "open", Path: "@sdc/SDCX.CFG", Flags: 3 | 0x0100 | 0x0400})
	if o.Status != 0 {
		t.Fatalf("expected SDCX.CFG create to succeed via overlay: %+v", o)
	}
	if w := handleRpcReq(RpcRequest{Method: "write", Handle: o.Handle, Data: []byte("SDCXCFG")}); w.Status != 0 {
		t.Fatalf("write SDCX.CFG failed: %+v", w)
	}
	_ = handleRpcReq(RpcRequest{Method: "close", Handle: o.Handle})

	// Subsequent stat must find the overlay SDCX.CFG while root remains untouched.
	if r := handleRpcReq(RpcRequest{Method: "stat", Path: "@sdc/SDCX.CFG"}); r.Status != 0 || r.Size != 7 {
		t.Fatalf("stat overlay SDCX.CFG failed: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(root, "SDCX.CFG")); !os.IsNotExist(err) {
		t.Fatalf("expected read-only root to remain untouched")
	}
}
