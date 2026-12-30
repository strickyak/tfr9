package main

// Virtual /pak mount, manifest.txt parser, and writable disk staging
// for .pak software packs (doc/pak-design.md §§2–4).
//
// Security (spec R18): tether NEVER executes code from a .pak on the PC;
// manifest.txt is strictly declarative key = value lines.
// The .pak file itself is always opened read-only (immutable).

import (
	"archive/zip"
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type PakManifest struct {
	Name         string
	Version      string
	Description  string
	Boards       []string
	PassCtrlC    bool
	HasPassCtrlC bool
	Os9Level     int
	HasOs9Level  bool
	Coco3Display   bool
	HasCoco3       bool
	PassiveBoot    bool
	HasPassiveBoot bool
	RamVerbose     bool
	HasRamVerbose  bool
	Foggynet       bool
	HasFoggynet    bool
	FoggynetDrives [4]string
	Mcp            string
	HasMcp         bool
	Handle         string
	HasHandle      bool
	PlayerName     string
	HasPlayerName  bool
	Airport        string
	HasAirport     bool
	Zone           string
	HasZone        bool
	Terminal       string // cbreak | cooked | readline
	RwFiles        []string
}

type PakMount struct {
	HostPath      string            // absolute host path to .pak file or unpacked directory
	IsDir         bool              // true if HostPath is an unpacked directory
	BaseName      string            // filename exposed at /pak/<BaseName>
	VfsPath       string            // "/pak/" + BaseName
	RwDir         string            // host directory exposed read-write at /pak/rw (may be "")
	TempRw        bool              // true if RwDir is a temp dir to remove on exit
	OverrideFiles map[string]string // virtual name (drive0..3, vhd0..1) -> trusted host file path at /pak/override/<name>
	Manifest      PakManifest
}

var activePak *PakMount

// virtualDirState backs dir_open/dir_read/dir_close for the synthetic /pak root directory.
type virtualDirEntry struct {
	Name  string
	IsDir bool
	Size  int64
}

type virtualDirState struct {
	entries []virtualDirEntry
	idx     int
}

var pakVirtualDirs = make(map[int]*virtualDirState)

func parseManifestReader(r io.Reader) PakManifest {
	var m PakManifest
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		// Strip trailing inline comments preceded by whitespace.
		if idx := strings.Index(val, " #"); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		switch key {
		case "name":
			m.Name = val
		case "version":
			m.Version = val
		case "description":
			m.Description = val
		case "boards":
			for _, b := range strings.Split(val, ",") {
				b = strings.TrimSpace(b)
				if b != "" {
					m.Boards = append(m.Boards, b)
				}
			}
		case "pass_ctrl_c":
			m.HasPassCtrlC = true
			m.PassCtrlC = (val == "true" || val == "1" || val == "yes")
		case "os9_level":
			if n, err := strconv.Atoi(val); err == nil {
				m.HasOs9Level = true
				m.Os9Level = n
			}
		case "coco3_display":
			m.HasCoco3 = true
			m.Coco3Display = (val == "true" || val == "1" || val == "yes")
		case "passive_boot":
			m.HasPassiveBoot = true
			m.PassiveBoot = (val == "true" || val == "1" || val == "yes")
		case "ram_verbose":
			m.HasRamVerbose = true
			m.RamVerbose = (val == "true" || val == "1" || val == "yes")
		case "foggynet":
			m.HasFoggynet = true
			m.Foggynet = (val == "true" || val == "1" || val == "yes")
		case "foggynet_drive0":
			m.FoggynetDrives[0] = val
		case "foggynet_drive1":
			m.FoggynetDrives[1] = val
		case "foggynet_drive2":
			m.FoggynetDrives[2] = val
		case "foggynet_drive3":
			m.FoggynetDrives[3] = val
		case "mcp":
			m.HasMcp = true
			m.Mcp = val
		case "handle":
			m.HasHandle = true
			m.Handle = val
		case "player_name":
			m.HasPlayerName = true
			m.PlayerName = val
		case "airport":
			m.HasAirport = true
			m.Airport = val
		case "zone":
			m.HasZone = true
			m.Zone = val
		case "terminal":
			m.Terminal = strings.ToLower(val)
		case "rw", "rw_drives":
			for _, f := range strings.Split(val, ",") {
				f = strings.TrimSpace(f)
				if f != "" {
					m.RwFiles = append(m.RwFiles, f)
				}
			}
		}
	}
	return m
}

// MountPak opens a .pak archive or unpacked directory for serving at /pak,
// parses its optional manifest.txt, and stages any declared rw disk copies.
func MountPak(pakPath string, stateDir string) (*PakMount, error) {
	absPath, err := filepath.Abs(pakPath)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("pak %q: %w", pakPath, err)
	}

	pm := &PakMount{
		HostPath: absPath,
		IsDir:    fi.IsDir(),
		BaseName: filepath.Base(absPath),
	}
	pm.VfsPath = "/pak/" + pm.BaseName

	// Read optional manifest.txt
	if pm.IsDir {
		mfPath := filepath.Join(absPath, "manifest.txt")
		if f, err := os.Open(mfPath); err == nil {
			pm.Manifest = parseManifestReader(f)
			f.Close()
		}
	} else {
		zr, err := zip.OpenReader(absPath)
		if err != nil {
			return nil, fmt.Errorf("pak %q is not a valid zip archive: %w", pakPath, err)
		}
		defer zr.Close()
		for _, zf := range zr.File {
			if strings.EqualFold(zf.Name, "manifest.txt") {
				if rc, err := zf.Open(); err == nil {
					pm.Manifest = parseManifestReader(rc)
					rc.Close()
				}
				break
			}
		}
	}

	// Stage writable copies for declared rw files (keeping the .pak immutable).
	if len(pm.Manifest.RwFiles) > 0 {
		if err := pm.stageRwFiles(stateDir); err != nil {
			return nil, err
		}
	}

	activePak = pm
	return pm, nil
}

func (pm *PakMount) ensureRwDir(stateDir string) error {
	if pm.RwDir != "" {
		return nil
	}
	if stateDir != "" {
		stem := strings.TrimSuffix(pm.BaseName, ".pak")
		dir := filepath.Join(stateDir, stem)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create pak-state dir %q: %w", dir, err)
		}
		pm.RwDir = dir
		pm.TempRw = false
	} else {
		dir, err := os.MkdirTemp("", "tether-pak-rw-*")
		if err != nil {
			return fmt.Errorf("create temp pak-rw dir: %w", err)
		}
		pm.RwDir = dir
		pm.TempRw = true
	}
	return nil
}

func (pm *PakMount) stageRwFiles(stateDir string) error {
	if err := pm.ensureRwDir(stateDir); err != nil {
		return err
	}
	for _, relName := range pm.Manifest.RwFiles {
		cleanName := path.Base(path.Clean("/" + relName))
		if cleanName == "." || cleanName == "/" || cleanName == "" {
			continue
		}
		dstPath := filepath.Join(pm.RwDir, cleanName)
		// If persistent -pak-state already has a copy, preserve it!
		if _, err := os.Stat(dstPath); err == nil {
			log.Printf("pak: reusing writable copy %s", dstPath)
			continue
		}
		if err := pm.extractMemberTo(relName, dstPath); err != nil {
			// A universal pak may list board-specific disks that aren't all present; warn & continue.
			log.Printf("pak: skipping rw member %q: %v", relName, err)
			continue
		}
		log.Printf("pak: staged writable copy /pak/rw/%s -> %s", cleanName, dstPath)
	}
	return nil
}

func (pm *PakMount) extractMemberTo(memberName, dstPath string) error {
	if pm.IsDir {
		srcPath := filepath.Join(pm.HostPath, filepath.FromSlash(memberName))
		in, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(dstPath)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	zr, err := zip.OpenReader(pm.HostPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if strings.EqualFold(zf.Name, memberName) {
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			out, err := os.Create(dstPath)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, rc)
			closeErr := out.Close()
			if err != nil {
				return err
			}
			return closeErr
		}
	}
	return fs.ErrNotExist
}

// pakArgvRequestsCoco3Host reports whether pak positional arguments select a real
// CoCo 3 motherboard host ("coco3"), which requires BOOT_REQ_FLAG_PASSIVE on Centipede 32z
// so gspoon does not actively drive the CoCo 3 bus before run.tcl launches gerbil_io / gerbil_fdc.
func pakArgvRequestsCoco3Host(argv []string) bool {
	return pakArgvHasToken(argv, "coco3")
}

func pakArgvHasToken(argv []string, tok string) bool {
	for _, a := range argv {
		if strings.EqualFold(strings.TrimSpace(a), tok) {
			return true
		}
	}
	return false
}

func isPakHelpToken(arg string) bool {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "help", "-help", "--help", "h", "-h", "--h", "run=help", "-run=help", "--run=help":
		return true
	}
	return false
}

func looksLikePakPath(arg string) bool {
	if arg == "" || strings.HasPrefix(arg, "-") {
		return false
	}
	if strings.HasSuffix(strings.ToLower(arg), ".pak") {
		return true
	}
	fi, err := os.Stat(arg)
	if err == nil && fi.IsDir() {
		if _, err1 := os.Stat(filepath.Join(arg, "run.tcl")); err1 == nil {
			if _, err2 := os.Stat(filepath.Join(arg, "manifest.txt")); err2 == nil {
				return true
			}
		}
	}
	return false
}

// detectPakHelpRequest pre-scans CLI args (before flag.Parse) so both
// `./tether.sh foo.pak -h` and `./tether.sh -pak foo.pak --help` print the
// .pak's usage.txt without touching any serial port or hardware.
func detectPakHelpRequest(args []string) (pakPath string, wantsHelp bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		lower := strings.ToLower(a)
		if isPakHelpToken(a) {
			wantsHelp = true
			continue
		}
		if lower == "-run" || lower == "--run" {
			if i+1 < len(args) {
				i++
				if strings.EqualFold(strings.TrimSpace(args[i]), "help") {
					wantsHelp = true
				}
			}
			continue
		}
		if lower == "-pak" || lower == "--pak" {
			if i+1 < len(args) {
				i++
				pakPath = args[i]
			}
			continue
		}
		if strings.HasPrefix(lower, "-pak=") {
			pakPath = a[len("-pak="):]
			continue
		}
		if strings.HasPrefix(lower, "--pak=") {
			pakPath = a[len("--pak="):]
			continue
		}
		if pakPath == "" && looksLikePakPath(a) {
			pakPath = a
		}
	}
	return pakPath, pakPath != "" && wantsHelp
}

// ReadPakHelp reads usage.txt from a .pak ZIP archive or unpacked directory,
// falling back to README.md, and finally to a brief summary of manifest.txt.
func ReadPakHelp(pakPath string) (string, error) {
	absPath, err := filepath.Abs(pakPath)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(absPath)
	if err != nil {
		return "", fmt.Errorf("pak %q: %w", pakPath, err)
	}
	pm := &PakMount{
		HostPath: absPath,
		IsDir:    fi.IsDir(),
		BaseName: filepath.Base(absPath),
	}
	if b, ok := pm.readMemberBytes("usage.txt"); ok {
		return string(b), nil
	}
	if b, ok := pm.readMemberBytes("README.md"); ok {
		return string(b), nil
	}
	if b, ok := pm.readMemberBytes("manifest.txt"); ok {
		m := parseManifestReader(strings.NewReader(string(b)))
		var sb strings.Builder
		name := m.Name
		if name == "" {
			name = pm.BaseName
		}
		fmt.Fprintf(&sb, "%s", name)
		if m.Description != "" {
			fmt.Fprintf(&sb, " -- %s", m.Description)
		}
		sb.WriteString("\n")
		if len(m.Boards) > 0 {
			fmt.Fprintf(&sb, "Boards: %s\n", strings.Join(m.Boards, ", "))
		}
		fmt.Fprintf(&sb, "Usage: ./tether.sh %s [options]\n", pm.BaseName)
		return sb.String(), nil
	}
	return fmt.Sprintf("%s: no usage.txt or README.md found in pak\n", pm.BaseName), nil
}

// extractPakRunMode resolves the universal run=<X> parameter from positional pak argv
// and/or the -run=<X> CLI flag. Default is "auto"; empty value ("run=") normalizes to "none".
// When an explicit run mode is given, normalizedArgv contains a single canonical "run=<mode>".
func extractPakRunMode(argv []string, flagRun string, hasFlagRun bool) (runMode string, hasExplicit bool, normalizedArgv []string) {
	runMode = "auto"
	if hasFlagRun {
		hasExplicit = true
		v := strings.TrimSpace(flagRun)
		if v == "" || strings.EqualFold(v, "none") {
			runMode = "none"
		} else {
			runMode = v
		}
	}
	out := make([]string, 0, len(argv)+1)
	for _, a := range argv {
		if eq := strings.IndexByte(a, '='); eq > 0 && strings.EqualFold(strings.TrimSpace(a[:eq]), "run") {
			hasExplicit = true
			v := strings.TrimSpace(a[eq+1:])
			if v == "" || strings.EqualFold(v, "none") {
				runMode = "none"
			} else {
				runMode = v
			}
			continue
		}
		out = append(out, a)
	}
	if hasExplicit {
		out = append(out, "run="+runMode)
	}
	return runMode, hasExplicit, out
}

// CleanupPak removes temporary writable staging directories on exit.
func CleanupPak() {
	if activePak != nil && activePak.TempRw && activePak.RwDir != "" {
		os.RemoveAll(activePak.RwDir)
	}
}

// ResolvePakDiskPath resolves a manifest foggynet_driveN filename to a host path,
// preferring the staged writable copy in activePak.RwDir, then an unpacked pak dir,
// then extracting from a .pak zip into RwDir if needed.
func ResolvePakDiskPath(name string) string {
	if name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		return name
	}
	if activePak != nil {
		if activePak.RwDir != "" {
			cand := filepath.Join(activePak.RwDir, name)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand
			}
		}
		if activePak.IsDir {
			cand := filepath.Join(activePak.HostPath, name)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
				return cand
			}
		} else {
			if activePak.RwDir == "" {
				_ = activePak.ensureRwDir(*PAK_STATE_DIR)
			}
			if activePak.RwDir != "" {
				// Extract a copy from the .pak archive so foggynet can open it as an os.File.
				dst := filepath.Join(activePak.RwDir, name)
				if err := os.MkdirAll(filepath.Dir(dst), 0755); err == nil {
					if err := activePak.extractMemberTo(name, dst); err == nil {
						return dst
					}
				}
			}
		}
	}
	return name
}

// ApplyPakManifestDefaults applies manifest.txt defaults for flags the user
// did not explicitly specify on the command line.
func ApplyPakManifestDefaults(m PakManifest, explicitFlags map[string]bool) {
	if m.HasPassCtrlC && !explicitFlags["pass_ctrl_c"] {
		*PASS_CTRL_C = m.PassCtrlC
	}
	if m.HasOs9Level && !explicitFlags["level"] {
		*LEVEL = m.Os9Level
	}
	if m.HasCoco3 && !explicitFlags["coco3"] {
		*COCO3 = m.Coco3Display
	}
	if m.HasRamVerbose && !explicitFlags["ram_verbose"] {
		*RAM_VERBOSE = m.RamVerbose
	}
	if m.HasFoggynet && !explicitFlags["foggynet"] {
		*FOGGYNET = m.Foggynet
	}
	if m.HasMcp && !explicitFlags["mcp"] {
		*MCP = m.Mcp
	}
	if m.HasHandle && !explicitFlags["handle"] {
		*BONOBO_HANDLE = m.Handle
	}
	if m.HasPlayerName && !explicitFlags["name"] {
		*BONOBO_NAME = m.PlayerName
	}
	if m.HasAirport && !explicitFlags["airport"] {
		*BONOBO_AIRPORT = m.Airport
	}
	if m.HasZone && !explicitFlags["zone"] {
		*BONOBO_ZONE = m.Zone
	}
	dwFlags := [4]*string{DW_DRIVE0, DW_DRIVE1, DW_DRIVE2, DW_DRIVE3}
	dwNames := [4]string{"dw0", "dw1", "dw2", "dw3"}
	for i := 0; i < 4; i++ {
		if m.FoggynetDrives[i] != "" && !explicitFlags[dwNames[i]] {
			*dwFlags[i] = ResolvePakDiskPath(m.FoggynetDrives[i])
		}
	}
	if m.Terminal != "" && !explicitFlags["cooked"] && !explicitFlags["readline"] {
		switch m.Terminal {
		case "cooked":
			*COOKED = true
		case "readline":
			*READLINE = true
		}
	}
}

// ApplyNekotosOverrides extracts NekotOS/MCP host-side key=value overrides
// (mcp=, handle=, name=, airport=, zone=) from .pak positional argv so they
// override manifest.txt defaults without taking space in BootRequest.argv_buf.
// Explicit CLI flags (-mcp, -handle, -name, -airport, -zone) still take precedence.
func ApplyNekotosOverrides(argv []string, explicitFlags map[string]bool) []string {
	var out []string
	for _, tok := range argv {
		eq := strings.IndexByte(tok, '=')
		if eq <= 0 {
			out = append(out, tok)
			continue
		}
		key := strings.ToLower(strings.TrimSpace(tok[:eq]))
		val := tok[eq+1:]
		switch key {
		case "mcp":
			if !explicitFlags["mcp"] {
				*MCP = val
			}
		case "handle":
			if !explicitFlags["handle"] {
				*BONOBO_HANDLE = val
			}
		case "name", "player_name":
			if !explicitFlags["name"] {
				*BONOBO_NAME = val
			}
		case "airport":
			if !explicitFlags["airport"] {
				*BONOBO_AIRPORT = val
			}
		case "zone":
			if !explicitFlags["zone"] {
				*BONOBO_ZONE = val
			}
		default:
			out = append(out, tok)
		}
	}
	return out
}

func isPakRpcPath(p string) bool {
	return p == "@pak" || strings.HasPrefix(p, "@pak/")
}

// pakResolve maps an "@pak..." VFS path to a host path and reports whether it is read-only.
// Special return: hostPath == "" with isRoot == true means the synthetic /pak root directory.
func pakResolve(rpcPath string, final pcFinal) (hostPath string, readOnly bool, isRoot bool, err error) {
	if activePak == nil {
		return "", true, false, fmt.Errorf("no /pak mounted")
	}
	if strings.ContainsAny(rpcPath, "\x00\\") {
		return "", true, false, &fs.PathError{Op: "pak", Path: rpcPath, Err: fs.ErrInvalid}
	}
	sub := strings.TrimPrefix(rpcPath, "@pak")
	clean := path.Clean("/" + sub)
	if clean == "/" {
		return "", true, true, nil
	}
	trimmed := strings.TrimPrefix(clean, "/")
	parts := strings.Split(trimmed, "/")

	// Case 1: /pak/override/<key> (explicit CLI/argv host disk overrides: drive0..3, vhd0..1)
	if parts[0] == "override" {
		if len(parts) != 2 || activePak.OverrideFiles == nil {
			return "", true, false, fs.ErrNotExist
		}
		hp, ok := activePak.OverrideFiles[parts[1]]
		if !ok || hp == "" {
			return "", true, false, fs.ErrNotExist
		}
		return hp, false, false, nil
	}

	// Case 2: /pak/rw or /pak/rw/<file> (writable session directory)
	if parts[0] == "rw" {
		if activePak.RwDir == "" {
			return "", false, false, fs.ErrNotExist
		}
		if len(parts) == 1 {
			return activePak.RwDir, false, false, nil
		}
		cur := activePak.RwDir
		for i, c := range parts[1:] {
			cur = filepath.Join(cur, c)
			last := i == len(parts[1:])-1
			fi, err := os.Lstat(cur)
			if err != nil {
				if last && final == pcMayCreate && errors.Is(err, fs.ErrNotExist) {
					return cur, false, false, nil
				}
				return "", false, false, err
			}
			if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				return "", false, false, fs.ErrNotExist
			}
		}
		return cur, false, false, nil
	}

	// Case 2: /pak/<BaseName>[/...] (strictly read-only)
	if !strings.EqualFold(parts[0], activePak.BaseName) {
		return "", true, false, fs.ErrNotExist
	}
	if len(parts) == 1 {
		return activePak.HostPath, true, false, nil
	}
	if !activePak.IsDir {
		return "", true, false, fs.ErrNotExist
	}
	cur := activePak.HostPath
	for _, c := range parts[1:] {
		cur = filepath.Join(cur, c)
		fi, err := os.Lstat(cur)
		if err != nil {
			return "", true, false, err
		}
		if fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return "", true, false, fs.ErrNotExist
		}
	}
	return cur, true, false, nil
}

// handlePakRpcReq serves VFS RPC requests targeting /pak ("@pak" / "@pak/...").
func handlePakRpcReq(req RpcRequest) RpcResponse {
	var resp RpcResponse
	resp.Serial = req.Serial
	fail := func(err error) {
		resp.Status = 1
		resp.Message = err.Error()
	}

	switch req.Method {
	case "stat":
		hostPath, _, isRoot, err := pakResolve(req.Path, pcMustExist)
		if err != nil {
			fail(err)
			return resp
		}
		if isRoot {
			resp.Status = 0
			resp.IsDir = 1
			resp.Size = 0
			resp.Data = []byte("pak")
			return resp
		}
		info, err := os.Stat(hostPath)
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
		if (req.Flags & 0x0100) != 0 {
			final = pcMayCreate
		}
		hostPath, readOnly, isRoot, err := pakResolve(req.Path, final)
		if err != nil {
			fail(err)
			return resp
		}
		if isRoot {
			fail(errors.New("is a directory"))
			return resp
		}
		acc := req.Flags & 3
		wantsWrite := (acc == 2 || acc == 3 || (req.Flags&0x0100) != 0 || (req.Flags&0x0400) != 0 || (req.Flags&0x0800) != 0)
		if readOnly && wantsWrite {
			fail(errors.New("read-only /pak filesystem"))
			return resp
		}
		var osFlags int
		if acc == 1 {
			osFlags = os.O_RDONLY
		} else if acc == 2 {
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
		f, err := os.OpenFile(hostPath, osFlags, 0644)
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
		hostPath, _, isRoot, err := pakResolve(req.Path, pcMustExist)
		if err != nil {
			fail(err)
			return resp
		}
		if isRoot {
			var entries []virtualDirEntry
			if fi, err := os.Stat(activePak.HostPath); err == nil {
				entries = append(entries, virtualDirEntry{
					Name:  activePak.BaseName,
					IsDir: fi.IsDir(),
					Size:  fi.Size(),
				})
			}
			if activePak.RwDir != "" {
				entries = append(entries, virtualDirEntry{
					Name:  "rw",
					IsDir: true,
					Size:  0,
				})
			}
			h := nextHandle
			nextHandle++
			pakVirtualDirs[h] = &virtualDirState{entries: entries}
			resp.Status = 0
			resp.Handle = h
			return resp
		}
		f, err := os.Open(hostPath)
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

	case "mkdir", "remove", "rename":
		fail(errors.New("read-only /pak filesystem"))
		return resp

	default:
		fail(fmt.Errorf("unsupported /pak RPC method: %s", req.Method))
		return resp
	}
}

// ----------------------------------------------------------------------------
// Phase 3: Special member & argv automation hooks (doc/pak-design.md §5)
//   - startup      (or argv startup=<path> / startup_cmd=<cmds>) -> OS-9 RBF drive0
//   - startup.bas  (or argv bas=<path>, autorun=0|1)             -> BASIC RAM poke + RUN
//   - startup.type (or argv type=<text>, type_delay=<ms>)        -> post-boot auto-type
// ----------------------------------------------------------------------------

type PakHooks struct {
	NoStartup   bool
	StartupText []byte
	BasFilePath string // host path to .BAS file (may be temp file extracted from .pak)
	BasTempFile bool
	Autorun     bool
	TypeText    string
	TypeDelayMs int
	TypeSerial  bool
}

func (pm *PakMount) readMemberBytes(memberName string) ([]byte, bool) {
	if pm.IsDir {
		b, err := os.ReadFile(filepath.Join(pm.HostPath, filepath.FromSlash(memberName)))
		if err != nil {
			return nil, false
		}
		return b, true
	}
	zr, err := zip.OpenReader(pm.HostPath)
	if err != nil {
		return nil, false
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if strings.EqualFold(zf.Name, memberName) {
			rc, err := zf.Open()
			if err != nil {
				return nil, false
			}
			defer rc.Close()
			b, err := io.ReadAll(rc)
			if err != nil {
				return nil, false
			}
			return b, true
		}
	}
	return nil, false
}

func unescapeTypeArg(s string) string {
	s = strings.ReplaceAll(s, `\r`, "\r")
	s = strings.ReplaceAll(s, `\n`, "\n")
	return s
}

// ApplyDriveOverrides processes host disk overrides from CLI flags (-drive0..-drive3, -vhd0..-vhd1)
// and positional pak argv tokens (drive0=<path>..drive3=<path>, d0=<path>..d3=<path>,
// vhd0=<path>, vhd1=<path>, dw0=<path>..dw3=<path>).
//
// Each validated host file for drive0..3 / vhd0..1 is registered at /pak/override/<key> and
// passed to the Pico as a short "<key>=/pak/override/<key>" argv token (keeping host paths
// out of the Pico's 256-byte BootRequest argv buffer). dw0..3 tokens set *DW_DRIVE0..3.
func (pm *PakMount) ApplyDriveOverrides(flagOverrides map[string]string, argv []string, explicitFlags map[string]bool) ([]string, error) {
	diskOverrides := make(map[string]string)
	for k, v := range flagOverrides {
		if v != "" {
			diskOverrides[k] = v
		}
	}

	dwPtrs := [4]*string{DW_DRIVE0, DW_DRIVE1, DW_DRIVE2, DW_DRIVE3}
	dwNames := [4]string{"dw0", "dw1", "dw2", "dw3"}

	var outArgv []string
	for _, a := range argv {
		eq := strings.IndexByte(a, '=')
		if eq < 0 {
			outArgv = append(outArgv, a)
			continue
		}
		k := strings.ToLower(strings.TrimSpace(a[:eq]))
		v := a[eq+1:]
		switch k {
		case "drive0", "d0":
			diskOverrides["drive0"] = v
		case "drive1", "d1":
			diskOverrides["drive1"] = v
		case "drive2", "d2":
			diskOverrides["drive2"] = v
		case "drive3", "d3":
			diskOverrides["drive3"] = v
		case "vhd0":
			diskOverrides["vhd0"] = v
		case "vhd1":
			diskOverrides["vhd1"] = v
		case "dw0", "dw1", "dw2", "dw3":
			idx := int(k[2] - '0')
			abs, err := validateOverrideFile(k, v)
			if err != nil {
				return nil, err
			}
			*dwPtrs[idx] = abs
			if explicitFlags != nil {
				explicitFlags[dwNames[idx]] = true
			}
			log.Printf("pak: override %s -> %s", k, abs)
		default:
			outArgv = append(outArgv, a)
		}
	}

	if len(diskOverrides) == 0 {
		return outArgv, nil
	}
	if pm.OverrideFiles == nil {
		pm.OverrideFiles = make(map[string]string, len(diskOverrides))
	}
	for _, key := range []string{"drive0", "drive1", "drive2", "drive3", "vhd0", "vhd1"} {
		raw, ok := diskOverrides[key]
		if !ok || raw == "" {
			continue
		}
		abs, err := validateOverrideFile(key, raw)
		if err != nil {
			return nil, err
		}
		pm.OverrideFiles[key] = abs
		log.Printf("pak: override %s -> %s", key, abs)
		outArgv = append(outArgv, fmt.Sprintf("%s=/pak/override/%s", key, key))
	}
	return outArgv, nil
}

func validateOverrideFile(key, rawPath string) (string, error) {
	abs, err := filepath.Abs(rawPath)
	if err != nil {
		return "", fmt.Errorf("%s=%q: %w", key, rawPath, err)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("%s=%q: %w", key, rawPath, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("%s=%q: is a directory", key, rawPath)
	}
	return abs, nil
}

// ParsePakHooks inspects .pak special members (startup, startup.bas, startup.type)
// and argv overrides (nostartup=1, startup=..., startup_cmd=..., bas=..., autorun=0|1,
// type=..., type_delay=..., type_mode=serial|keys).
func (pm *PakMount) ParsePakHooks(argv []string) (*PakHooks, error) {
	h := &PakHooks{
		Autorun:     true,
		TypeDelayMs: 3000,
		TypeSerial:  pm.Manifest.Os9Level > 0 || pm.Manifest.PassCtrlC,
	}

	var argStartupPath, argStartupCmd, argBasPath, argType string
	var hasArgType bool

	for _, a := range argv {
		eq := strings.IndexByte(a, '=')
		if eq < 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(a[:eq]))
		v := a[eq+1:]
		switch k {
		case "nostartup":
			h.NoStartup = (v == "1" || strings.EqualFold(v, "true"))
		case "run":
			rv := strings.TrimSpace(v)
			if rv == "" || strings.EqualFold(rv, "none") {
				h.NoStartup = true
			}
		case "startup":
			argStartupPath = v
		case "startup_cmd":
			argStartupCmd = v
		case "bas", "startup.bas":
			argBasPath = v
		case "autorun":
			h.Autorun = (v == "1" || strings.EqualFold(v, "true"))
		case "type", "autotype":
			argType = unescapeTypeArg(v)
			hasArgType = true
		case "type_delay":
			if ms, err := strconv.Atoi(v); err == nil && ms >= 0 {
				h.TypeDelayMs = ms
			}
		case "type_mode":
			h.TypeSerial = strings.EqualFold(v, "serial")
		}
	}

	if h.NoStartup {
		return h, nil
	}

	// 1. OS-9 startup script
	if argStartupCmd != "" {
		lines := strings.ReplaceAll(argStartupCmd, ";", "\n")
		if !strings.HasSuffix(lines, "\n") {
			lines += "\n"
		}
		h.StartupText = []byte(lines)
	} else if argStartupPath != "" {
		b, err := os.ReadFile(argStartupPath)
		if err != nil {
			return nil, fmt.Errorf("startup=%q: %w", argStartupPath, err)
		}
		h.StartupText = b
	} else if b, ok := pm.readMemberBytes("startup"); ok {
		h.StartupText = b
	}

	// 2. BASIC startup.bas
	if argBasPath != "" {
		if _, err := os.Stat(argBasPath); err != nil {
			return nil, fmt.Errorf("bas=%q: %w", argBasPath, err)
		}
		h.BasFilePath = argBasPath
	} else if b, ok := pm.readMemberBytes("startup.bas"); ok {
		tmp, err := os.CreateTemp("", "tether-startup-*.bas")
		if err != nil {
			return nil, err
		}
		_, werr := tmp.Write(b)
		cerr := tmp.Close()
		if werr != nil {
			os.Remove(tmp.Name())
			return nil, werr
		}
		if cerr != nil {
			os.Remove(tmp.Name())
			return nil, cerr
		}
		h.BasFilePath = tmp.Name()
		h.BasTempFile = true
	}

	// 3. Post-boot auto-type
	if hasArgType {
		h.TypeText = argType
	} else if b, ok := pm.readMemberBytes("startup.type"); ok {
		h.TypeText = unescapeTypeArg(string(b))
	}

	return h, nil
}

// ApplyPreBootHooks injects OS-9 `startup` into the first staged writable .dsk
// in /pak/rw (if os9 tool is available), leaving the .pak archive immutable.
func (pm *PakMount) ApplyPreBootHooks(h *PakHooks) {
	if h == nil || len(h.StartupText) == 0 || pm.RwDir == "" {
		return
	}
	if pm.OverrideFiles["drive0"] != "" {
		return
	}
	os9Bin, err := exec.LookPath("os9")
	if err != nil {
		log.Printf("pak: startup hook present, but 'os9' tool not in PATH; skipping OS-9 disk injection")
		return
	}
	// Find first staged .dsk in RwDir.
	entries, err := os.ReadDir(pm.RwDir)
	if err != nil {
		return
	}
	var targetDsk string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".dsk") {
			targetDsk = filepath.Join(pm.RwDir, e.Name())
			break
		}
	}
	if targetDsk == "" {
		return
	}
	tmp, err := os.CreateTemp("", "tether-os9-startup-*")
	if err != nil {
		log.Printf("pak: startup temp file error: %v", err)
		return
	}
	defer os.Remove(tmp.Name())
	_, _ = tmp.Write(h.StartupText)
	tmp.Close()

	cmd := exec.Command(os9Bin, "copy", "-r", "-l", tmp.Name(), targetDsk+",startup")
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("pak: os9 copy startup to %s failed: %v (%s)", targetDsk, err, strings.TrimSpace(string(out)))
	} else {
		log.Printf("pak: injected /startup into staged copy %s", targetDsk)
	}
}

// StartPostBootHooks runs startup.bas (RAM poke + optional RUN) and/or
// startup.type / type=... in the background after the Pico connects.
func (pm *PakMount) StartPostBootHooks(h *PakHooks) {
	if h == nil || (h.BasFilePath == "" && h.TypeText == "") {
		return
	}
	go func() {
		if h.BasTempFile && h.BasFilePath != "" {
			defer os.Remove(h.BasFilePath)
		}

		// Wait up to 20s for the serial channel to be ready.
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if GetChannelToPico() != nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		ch := GetChannelToPico()
		if ch == nil {
			log.Printf("pak: post-boot hook timed out waiting for Pico channel")
			return
		}

		// 1. startup.bas: wait for BASIC cold-start (TXTTAB in 0x0600..0x7000 and *TXTTAB == 0x0000)
		if h.BasFilePath != "" {
			basDeadline := time.Now().Add(15 * time.Second)
			loaded := false
			for time.Now().Before(basDeadline) {
				if the_ram != nil {
					zp, err := fetchRamRange(ch, int(the_ram.Physical(0x0010)), 32)
					if err == nil && len(zp) >= 32 {
						txttab := (uint(zp[0x19-0x10]) << 8) | uint(zp[0x1A-0x10])
						if txttab >= 0x0600 && txttab <= 0x7000 {
							time.Sleep(500 * time.Millisecond)
							if err := ExecuteLoadCommand(h.BasFilePath); err != nil {
								log.Printf("pak: startup.bas load failed: %v", err)
							} else {
								log.Printf("pak: loaded startup.bas (%s)", h.BasFilePath)
								loaded = true
								if h.Autorun {
									time.Sleep(200 * time.Millisecond)
									_, _ = PicoRpcCall(ch, "type", []byte("RUN\r"), 5*time.Second)
								}
							}
							break
						}
					}
				}
				time.Sleep(250 * time.Millisecond)
			}
			if !loaded {
				log.Printf("pak: startup.bas timed out waiting for BASIC TXTTAB")
			}
		}

		// 2. startup.type / type=...
		if h.TypeText != "" {
			if h.TypeDelayMs > 0 {
				time.Sleep(time.Duration(h.TypeDelayMs) * time.Millisecond)
			}
			if h.TypeSerial {
				for i := 0; i < len(h.TypeText); i++ {
					b := h.TypeText[i]
					if b == '\n' {
						b = '\r'
					}
					WriteBytes(ch, C_PUTCHAR, b)
					time.Sleep(80 * time.Millisecond)
				}
			} else {
				_, err := PicoRpcCall(ch, "type", []byte(h.TypeText), 5*time.Second)
				if err != nil {
					log.Printf("pak: autotype RPC failed: %v", err)
				}
			}
		}
	}()
}
