package main

// Cold-initialize a brand-new RP2350B Centipede 32z board on Linux:
//   tether -just-cold-init-centipede32z=<id> -wire=/dev/ttyACM0 [-uf2=build/centipede32z.uf2]
//
// Safety:
//   - Linux only (Intel or Raspberry Pi).
//   - Requires explicit non-empty -wire=/dev/... (never auto-searches).
//   - User must have already put the board into BOOTSEL flashing mode
//     (/media/$USER/RP* mounted with INFO_UF2.TXT).
//
// Steps:
//   1. Copy centipede32z.uf2 to the mounted /media/$USER/RP* BOOTSEL volume and wait for reboot.
//   2. Set flash label with 5 keys: p=1,b=centipede,v=32z,id=<id>,name=<id>.
//   3. Reformat the LittleFS (TinyFS) flash filesystem.
//   4. (No files required in LittleFS now that .pak files are used.)
//   5. Verify TCL> REPL + LittleFS, and if plugged into a powered CoCo, boot built-in rsbasic (no .pak needed).

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func findDefaultCentipedeUf2() (string, error) {
	if *UF2_PATH != "" {
		if st, err := os.Stat(*UF2_PATH); err != nil || st.IsDir() || st.Size() == 0 {
			return "", fmt.Errorf("invalid -uf2 path %q: %v", *UF2_PATH, err)
		}
		return *UF2_PATH, nil
	}
	candidates := []string{
		"bin/centipede32z.uf2",
		"build/centipede32z.uf2",
		"centipede32z.uf2",
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "centipede32z.uf2"),
			filepath.Join(exeDir, "..", "bin", "centipede32z.uf2"),
			filepath.Join(exeDir, "..", "build", "centipede32z.uf2"),
			filepath.Join(exeDir, "..", "centipede32z.uf2"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("could not find centipede32z.uf2 (checked %v; build with 'make centipede32z' or pass -uf2=...)", candidates)
}

func findLinuxBootselMounts() []string {
	user := os.Getenv("USER")
	var patterns []string
	if user != "" {
		patterns = append(patterns,
			filepath.Join("/media", user, "RP*"),
			filepath.Join("/run/media", user, "RP*"),
		)
	}
	patterns = append(patterns, "/media/*/RP*", "/run/media/*/RP*")

	seen := make(map[string]bool)
	var out []string
	for _, pat := range patterns {
		matches, err := filepath.Glob(pat)
		if err != nil {
			continue
		}
		for _, m := range matches {
			if seen[m] {
				continue
			}
			if _, err := os.Stat(filepath.Join(m, "INFO_UF2.TXT")); err == nil {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	if len(out) == 0 {
		return findBootselMounts()
	}
	return out
}

func RunJustColdInitCentipede32z(id string, explicitWire bool) {
	const tag = "just-cold-init-centipede32z"

	if runtime.GOOS != "linux" {
		fmt.Fprintf(os.Stderr, "%s: supported on Linux only (current OS: %s)\n", tag, runtime.GOOS)
		os.Exit(1)
	}
	if !explicitWire || *WIRE == "" {
		fmt.Fprintf(os.Stderr, "%s: safety check failed: you MUST explicitly pass -wire=/dev/ttyACM... (refusing to guess a board)\n", tag)
		os.Exit(1)
	}
	if isLabelSelector(*WIRE) {
		fmt.Fprintf(os.Stderr, "%s: -wire must be a concrete serial device path (e.g. /dev/ttyACM0), not a label selector %q\n", tag, *WIRE)
		os.Exit(1)
	}

	id = strings.TrimSpace(id)
	if _, ok := validLabelOrSessionValue(id); !ok || strings.ContainsAny(id, ",=") {
		fmt.Fprintf(os.Stderr, "%s: invalid board id %q (must be printable non-space ASCII without ',' or '=')\n", tag, id)
		os.Exit(1)
	}
	label := fmt.Sprintf("p=1,b=centipede,v=32z,id=%s,name=%s", id, id)
	if err := ValidateLabelString(label); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", tag, err)
		os.Exit(1)
	}

	uf2Path, err := findDefaultCentipedeUf2()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", tag, err)
		os.Exit(1)
	}

	// Step 1: Copy centipede32z.uf2 to /media/$USER/RP*
	fmt.Printf("[%s] Step 1/5: Copying %s to BOOTSEL mount (/media/$USER/RP*)...\n", tag, uf2Path)
	mounts := findLinuxBootselMounts()
	if len(mounts) == 0 {
		fmt.Fprintf(os.Stderr, "%s: no mounted BOOTSEL volume (/media/$USER/RP* with INFO_UF2.TXT) found.\n", tag)
		fmt.Fprintf(os.Stderr, "  Hold the BOOTSEL button while plugging in / resetting the RP2350B first.\n")
		os.Exit(1)
	}
	if len(mounts) > 1 {
		fmt.Fprintf(os.Stderr, "%s: multiple BOOTSEL volumes mounted (%v); refusing ambiguous flash.\n", tag, mounts)
		os.Exit(1)
	}

	dstPath, err := copyUf2ToMount(uf2Path, mounts[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: failed copying UF2 to %s: %v\n", tag, mounts[0], err)
		os.Exit(1)
	}
	fmt.Printf("  copied %s -> %s, waiting for reboot on %s...\n", uf2Path, dstPath, *WIRE)

	unmountDeadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(unmountDeadline) {
		if _, err := os.Stat(filepath.Join(mounts[0], "INFO_UF2.TXT")); err != nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}

	// Wait for the specified -wire device to appear after reboot.
	devDeadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(devDeadline) {
		if _, err := os.Stat(*WIRE); err == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if _, err := os.Stat(*WIRE); err != nil {
		fmt.Fprintf(os.Stderr, "%s: serial device %s did not appear within 12s after flashing\n", tag, *WIRE)
		os.Exit(1)
	}
	time.Sleep(1500 * time.Millisecond)

	// Enter Phase 1 (TCL>, mode 27) cleanly so set-label and reformat run in Phase 1.
	rpRestartQuiet(*WIRE, 27)
	time.Sleep(1500 * time.Millisecond)

	// Step 2: Set flash label (p, b, v, id, name)
	fmt.Printf("[%s] Step 2/5: Setting flash label %q...\n", tag, label)
	ch, disconnect := justConnect(tag)
	resp, err := PicoRpcCall(ch, "set-label", []byte(label), 10*time.Second)
	if err != nil || resp.Status != 0 {
		disconnect()
		fmt.Fprintf(os.Stderr, "%s: set-label failed: status=%d msg=%q err=%v\n", tag, resp.Status, resp.Message, err)
		os.Exit(1)
	}
	if got := strings.TrimRight(string(resp.Data), "\x00\r\n "); got != label {
		disconnect()
		fmt.Fprintf(os.Stderr, "%s: set-label readback mismatch: got %q, want %q\n", tag, got, label)
		os.Exit(1)
	}
	fmt.Printf("  label verified: %s\n", label)

	// Step 3: Reformat LittleFS (TinyFS)
	fmt.Printf("[%s] Step 3/5: Reformatting LittleFS filesystem...\n", tag)
	resp, err = PicoRpcCall(ch, "reformat", nil, 15*time.Second)
	if err != nil || resp.Status != 0 {
		disconnect()
		fmt.Fprintf(os.Stderr, "%s: reformat failed: status=%d msg=%q err=%v\n", tag, resp.Status, resp.Message, err)
		os.Exit(1)
	}
	fmt.Println("  LittleFS reformatted: OK")

	// Step 4: Install required files into LittleFS (none required with .pak)
	fmt.Printf("[%s] Step 4/5: Installing required LittleFS files (none required with .pak — OK)\n", tag)
	disconnect()

	// Step 5: Boot into TCL> and verify REPL + LittleFS (+ built-in rsbasic if plugged into a CoCo)
	fmt.Printf("[%s] Step 5/5: Rebooting into TCL> and running smoke test...\n", tag)
	rpRestartQuiet(*WIRE, 27)
	time.Sleep(1500 * time.Millisecond)

	ch, disconnect = justConnect(tag)
	defer disconnect()

	if err := PicoRpcPing(ch, 12345); err != nil {
		fmt.Fprintf(os.Stderr, "%s: post-init ping failed: %v\n", tag, err)
		os.Exit(1)
	}
	injResp, err := PicoRpcCall(ch, "inject", []byte("set Label(id)"), 5*time.Second)
	if err != nil || injResp.Status != 0 || strings.TrimSpace(string(injResp.Data)) != id {
		fmt.Fprintf(os.Stderr, "%s: TCL> Label(id) check failed: status=%d data=%q err=%v\n", tag, injResp.Status, string(injResp.Data), err)
		os.Exit(1)
	}
	lsResp, err := PicoRpcCall(ch, "inject", []byte("ls /"), 5*time.Second)
	if err != nil || lsResp.Status != 0 {
		fmt.Fprintf(os.Stderr, "%s: TCL> 'ls /' check failed: status=%d msg=%q err=%v\n", tag, lsResp.Status, lsResp.Message, err)
		os.Exit(1)
	}
	fmt.Printf("  TCL> verified: Label(id)=%s, LittleFS mounted OK\n", id)

	// Check if plugged into a powered CoCo (E-clock active); if so, boot built-in rsbasic (requires no .pak).
	stResp, stErr := PicoRpcCall(ch, "get-status", nil, 3*time.Second)
	hasEClock := stErr == nil && stResp.Status == 0 && strings.Contains(string(stResp.Data), "E=ACTIVE")
	if hasEClock {
		fmt.Println("  CoCo E-clock detected: launching built-in 'on coco2 run rsbasic for coco2; bye'...")
		byeResp, byeErr := PicoRpcCall(ch, "inject", []byte("on coco2 run rsbasic for coco2; bye"), 10*time.Second)
		if byeErr != nil || (byeResp.Status != 0 && byeResp.Status != 9 /* TCL_BYE */) {
			fmt.Fprintf(os.Stderr, "%s: built-in rsbasic launch failed: status=%d msg=%q err=%v\n", tag, byeResp.Status, byeResp.Message, byeErr)
			os.Exit(1)
		}
		fmt.Println("  built-in rsbasic launched OK!")
	} else {
		fmt.Println("  No CoCo E-clock detected (board is standalone on USB); staying in TCL>.")
	}

	fmt.Printf("[%s] COMPLETE — board %q (%s) is ready!\n", tag, id, *WIRE)
	os.Exit(0)
}
