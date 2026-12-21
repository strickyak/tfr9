package main

// Virtual /sdc filesystem mounted via -sdc <dir> for CoCoSDC SD-card directory tree emulation.
// Follows the same safety model as pcfs.go (symlinks and special files are invisible; paths cannot
// escape above the root; O_NOFOLLOW + SameFile re-check), plus case-insensitive path resolution so
// CoCo uppercase 8.3 commands (e.g. STARTUP.CFG, M:/SDCEXP.DSK, D:GAMES) match mixed/lowercase host
// files on Linux/macOS.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var (
	sdcOverlayMu  sync.Mutex
	sdcOverlayDir string
)

func isSdcxCfgPath(rpcPath string) bool {
	rel := strings.TrimPrefix(rpcPath, "@sdc")
	clean := path.Clean("/" + rel)
	return strings.EqualFold(clean, "/SDCX.CFG")
}

// sdcOverlayPath returns a writable host path for SDCX.CFG when the -sdc root is read-only
// (keeping read-only archives like ~/BIG-Coco-SDC-2026-04-03 completely untouched).
func sdcOverlayPath() (string, error) {
	sdcOverlayMu.Lock()
	defer sdcOverlayMu.Unlock()
	if sdcOverlayDir == "" {
		if activePak != nil && activePak.RwDir != "" {
			sdcOverlayDir = activePak.RwDir
		} else {
			d, err := os.MkdirTemp("", "tether-sdc-cfg-*")
			if err != nil {
				return "", err
			}
			sdcOverlayDir = d
		}
	}
	return filepath.Join(sdcOverlayDir, "SDCX.CFG"), nil
}

// sdcDirWritable reports whether creating a file in dir is permitted.
func sdcDirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".tether-wcheck-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	_ = os.Remove(name)
	return true
}

func isSdcRpcPath(p string) bool {
	return p == "@sdc" || strings.HasPrefix(p, "@sdc/")
}

func sdcRoot() (string, error) {
	if *SDC_DIR == "" {
		return "", errors.New("no /sdc mounted")
	}
	root := *SDC_DIR
	fi, err := os.Stat(root)
	if err != nil || !fi.IsDir() {
		return "", fmt.Errorf("no /sdc: %s does not exist or is not a directory", root)
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	return root, nil
}

// sdcFindChild resolves one path component inside cur, trying exact match first and falling back
// to a case-insensitive match among visible entries.
func sdcFindChild(cur, comp string) (string, os.FileInfo, error) {
	cand := filepath.Join(cur, comp)
	fi, err := os.Lstat(cand)
	if err == nil {
		return cand, fi, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	entries, rerr := os.ReadDir(cur)
	if rerr != nil {
		return "", nil, err
	}
	for _, e := range entries {
		if !pcVisible(e) {
			continue
		}
		if strings.EqualFold(e.Name(), comp) {
			matched := filepath.Join(cur, e.Name())
			mfi, merr := os.Lstat(matched)
			if merr == nil {
				return matched, mfi, nil
			}
		}
	}
	return "", nil, err
}

func sdcResolve(rpcPath string, final pcFinal) (string, error) {
	root, err := sdcRoot()
	if err != nil {
		return "", err
	}
	if isSdcxCfgPath(rpcPath) {
		// If SDCX.CFG already exists in the overlay, or the -sdc root is read-only, use the writable overlay.
		if ov, oerr := sdcOverlayPath(); oerr == nil {
			if _, serr := os.Stat(ov); serr == nil {
				return ov, nil
			}
			if !sdcDirWritable(root) {
				if final == pcMayCreate {
					return ov, nil
				}
				// For pcMustExist, check whether a real SDCX.CFG exists in root; if not, report ErrNotExist.
				if _, _, rerr := sdcFindChild(root, "SDCX.CFG"); rerr != nil {
					return "", rerr
				}
			}
		}
	}
	rel := strings.TrimPrefix(rpcPath, "@sdc")
	if strings.ContainsAny(rel, "\x00\\") {
		return "", &fs.PathError{Op: "sdc", Path: rel, Err: fs.ErrInvalid}
	}
	clean := path.Clean("/" + rel)
	if clean == "/" {
		return root, nil
	}
	comps := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := root
	for i, c := range comps {
		if runtime.GOOS == "windows" && pcWindowsBad(c) {
			return "", &fs.PathError{Op: "sdc", Path: rel, Err: fs.ErrInvalid}
		}
		last := i == len(comps)-1
		nextPath, fi, err := sdcFindChild(cur, c)
		if err != nil {
			if last && final == pcMayCreate && errors.Is(err, fs.ErrNotExist) {
				return filepath.Join(cur, c), nil
			}
			return "", err
		}
		if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return "", pcNotExist(rel)
		}
		if !last && !fi.IsDir() {
			return "", &fs.PathError{Op: "sdc", Path: rel, Err: errors.New("not a directory")}
		}
		if last && !fi.IsDir() && !fi.Mode().IsRegular() {
			return "", pcNotExist(rel)
		}
		cur = nextPath
	}
	return cur, nil
}

func handleSdcRpcReq(req RpcRequest) RpcResponse {
	var resp RpcResponse
	resp.Serial = req.Serial
	fail := func(err error) {
		resp.Status = 1
		resp.Message = err.Error()
	}

	switch req.Method {
	case "stat":
		realPath, err := sdcResolve(req.Path, pcMustExist)
		if err != nil {
			fail(err)
			return resp
		}
		info, err := os.Stat(realPath)
		if err != nil {
			fail(err)
			return resp
		}
		resp.Status = 0
		resp.Size = int(info.Size())
		if info.IsDir() {
			resp.IsDir = 1
		}
		resp.Data = []byte(info.Name())
		return resp

	case "open":
		final := pcMustExist
		if (req.Flags & 0x0100) != 0 { // LFS_O_CREAT
			final = pcMayCreate
		}
		realPath, err := sdcResolve(req.Path, final)
		if err != nil {
			fail(err)
			return resp
		}
		var osFlags int
		if (req.Flags & 3) == 1 {
			osFlags = os.O_RDONLY
		} else if (req.Flags & 3) == 2 {
			osFlags = os.O_WRONLY
		} else {
			osFlags = os.O_RDWR
		}
		if (req.Flags & 0x0100) != 0 {
			osFlags |= os.O_CREATE
		}
		if (req.Flags & 0x0200) != 0 {
			osFlags |= os.O_EXCL
		}
		if (req.Flags & 0x0400) != 0 {
			osFlags |= os.O_TRUNC
		}
		if (req.Flags & 0x0800) != 0 {
			osFlags |= os.O_APPEND
		}
		f, err := pcOpenFile(realPath, osFlags, 0644)
		if err != nil {
			fail(err)
			return resp
		}
		h := nextHandle
		nextHandle++
		tetherHandles[h] = f
		resp.Status = 0
		resp.Handle = h
		return resp

	case "dir_open":
		realPath, err := sdcResolve(req.Path, pcMustExist)
		if err != nil {
			fail(err)
			return resp
		}
		f, err := pcOpenFile(realPath, os.O_RDONLY, 0)
		if err == nil {
			if fi, e := f.Stat(); e != nil || !fi.IsDir() {
				f.Close()
				err = errors.New("not a directory")
			}
		}
		if err != nil {
			fail(err)
			return resp
		}
		h := nextHandle
		nextHandle++
		tetherDirHandles[h] = f
		resp.Status = 0
		resp.Handle = h
		return resp

	case "mkdir":
		realPath, err := sdcResolve(req.Path, pcMayCreate)
		if err != nil {
			fail(err)
			return resp
		}
		if err := os.Mkdir(realPath, 0755); err != nil {
			fail(err)
			return resp
		}
		resp.Status = 0
		return resp

	case "remove":
		realPath, err := sdcResolve(req.Path, pcMustExist)
		if err != nil {
			fail(err)
			return resp
		}
		if err := os.Remove(realPath); err != nil {
			fail(err)
			return resp
		}
		resp.Status = 0
		return resp

	case "rename":
		realPath1, err := sdcResolve(req.Path, pcMustExist)
		if err != nil {
			fail(err)
			return resp
		}
		if !isSdcRpcPath(req.Path2) {
			fail(errors.New("rename destination must be under /sdc"))
			return resp
		}
		realPath2, err := sdcResolve(req.Path2, pcMayCreate)
		if err != nil {
			fail(err)
			return resp
		}
		if err := os.Rename(realPath1, realPath2); err != nil {
			fail(err)
			return resp
		}
		resp.Status = 0
		return resp

	default:
		fail(fmt.Errorf("unsupported /sdc RPC method: %s", req.Method))
		return resp
	}
}
