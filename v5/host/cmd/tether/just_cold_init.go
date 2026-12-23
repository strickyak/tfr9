package main

// Cold-initialize a brand-new RP2350B Centipede 32z or TFR/911H board on Linux:
//   tether -just-cold-init-centipede32z=<id> -wire=/dev/ttyACM0 [-uf2=bin/centipede32z.uf2]
//   tether -just-cold-init-tfr911h=<id>      -wire=/dev/ttyACM0 [-uf2=bin/tfr911h.uf2]
//
// Safety:
//   - Linux only (Intel or Raspberry Pi).
//   - Requires explicit non-empty -wire=/dev/... (never auto-searches).
//   - User must have already put the board into BOOTSEL flashing mode
//     (/media/$USER/RP* mounted with INFO_UF2.TXT).
//
// Steps:
//   1. Copy <board>.uf2 to the mounted /media/$USER/RP* BOOTSEL volume and wait for reboot.
//   2. Set flash label (p=1,b=<board>,v=<ver>,...,id=<id>,name=<id>).
//   3. Reformat the LittleFS (TinyFS) flash filesystem.
//   4. (No files required in LittleFS now that .pak files are used.)
//   5. Verify TCL> REPL + LittleFS, and run a built-in smoke boot (rsbasic on CoCo / turbo9os on TFR/911H).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func findDefaultBoardUf2(uf2Name, makeTarget string) (string, error) {
	if *UF2_PATH != "" {
		if st, err := os.Stat(*UF2_PATH); err != nil || st.IsDir() || st.Size() == 0 {
			return "", fmt.Errorf("invalid -uf2 path %q: %v", *UF2_PATH, err)
		}
		return *UF2_PATH, nil
	}
	candidates := []string{
		filepath.Join("bin", uf2Name),
		filepath.Join("build", uf2Name),
		uf2Name,
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, uf2Name),
			filepath.Join(exeDir, "..", "bin", uf2Name),
			filepath.Join(exeDir, "..", "build", uf2Name),
			filepath.Join(exeDir, "..", uf2Name),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("could not find %s (checked %v; build with 'make %s' or pass -uf2=...)", uf2Name, candidates, makeTarget)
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
	runJustColdInitBoard("just-cold-init-centipede32z", "centipede", "32z", "centipede32z.uf2", "centipede32z", id, explicitWire)
}

func RunJustColdInitTfr911h(id string, explicitWire bool) {
	runJustColdInitBoard("just-cold-init-tfr911h", "tfr9", "911h", "tfr911h.uf2", "tfr911h", id, explicitWire)
}

func runJustColdInitBoard(tag, board, version, uf2Name, makeTarget, id string, explicitWire bool) {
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
	label := fmt.Sprintf("p=1,b=%s,v=%s,mhz=250,id=%s,name=%s", board, version, id, id)
	if err := ValidateLabelString(label); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", tag, err)
		os.Exit(1)
	}

	uf2Path, err := findDefaultBoardUf2(uf2Name, makeTarget)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", tag, err)
		os.Exit(1)
	}

	// Step 1: Copy <board>.uf2 to /media/$USER/RP*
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

	if board == "tfr9" {
		fmt.Println("  Launching built-in 'on tfr911h run turbo9os for turbo9sim; bye'...")
		byeResp, byeErr := PicoRpcCall(ch, "inject", []byte("on tfr911h run turbo9os for turbo9sim; bye"), 10*time.Second)
		if byeErr != nil || (byeResp.Status != 0 && byeResp.Status != 9 /* TCL_BYE */) {
			fmt.Fprintf(os.Stderr, "%s: built-in turbo9os launch failed: status=%d msg=%q err=%v\n", tag, byeResp.Status, byeResp.Message, byeErr)
			os.Exit(1)
		}
		fmt.Println("  built-in turbo9os launched OK!")
	} else {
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
	}

	fmt.Printf("[%s] COMPLETE — board %q (%s) is ready!\n", tag, id, *WIRE)
	os.Exit(0)
}

func findFujinetContribAssets() (esptoolPath string, binDir string, err error) {
	var exeDir string
	if exe, e := os.Executable(); e == nil {
		exeDir = filepath.Dir(exe)
	}

	// 1. Locate esptool binary
	esptoolCands := []string{
		"contrib/fujinet/esptool",
	}
	if exeDir != "" {
		esptoolCands = append(esptoolCands,
			filepath.Join(exeDir, "..", "contrib", "fujinet", "esptool"),
			filepath.Join(exeDir, "contrib", "fujinet", "esptool"),
		)
	}
	if home, e := os.UserHomeDir(); e == nil {
		esptoolCands = append(esptoolCands, filepath.Join(home, ".platformio", "packages", "tool-esptool", "esptool"))
	}
	for _, c := range esptoolCands {
		if st, e := os.Stat(c); e == nil && !st.IsDir() {
			esptoolPath = c
			break
		}
	}
	if esptoolPath == "" {
		if p, e := exec.LookPath("esptool"); e == nil {
			esptoolPath = p
		}
	}
	if esptoolPath == "" {
		return "", "", fmt.Errorf("esptool not found (checked contrib/fujinet/esptool, ~/.platformio, PATH)")
	}

	// 2. Locate directory containing the 4 FujiNet .bin files
	requiredBins := []string{"bootloader.bin", "partitions.bin", "firmware.bin", "littlefs.bin"}
	hasAllBins := func(dir string) bool {
		for _, f := range requiredBins {
			if st, e := os.Stat(filepath.Join(dir, f)); e != nil || st.IsDir() || st.Size() == 0 {
				return false
			}
		}
		return true
	}

	dirCands := []string{
		"contrib/fujinet",
		"../../fujinet-firmware/.pio/build/fujinet-coco-devkitc-centipede",
	}
	if exeDir != "" {
		dirCands = append(dirCands,
			filepath.Join(exeDir, "..", "contrib", "fujinet"),
			filepath.Join(exeDir, "contrib", "fujinet"),
			filepath.Join(exeDir, "..", "..", "..", "fujinet-firmware", ".pio", "build", "fujinet-coco-devkitc-centipede"),
		)
	}
	if fnDir := os.Getenv("FUJINET_FIRMWARE_DIR"); fnDir != "" {
		dirCands = append(dirCands, filepath.Join(fnDir, ".pio", "build", "fujinet-coco-devkitc-centipede"))
	}
	for _, d := range dirCands {
		if hasAllBins(d) {
			binDir = d
			break
		}
	}
	if binDir == "" {
		return "", "", fmt.Errorf("FujiNet .bin images (bootloader/partitions/firmware/littlefs) not found in contrib/fujinet/ or fujinet-firmware/.pio/build/fujinet-coco-devkitc-centipede")
	}
	return esptoolPath, binDir, nil
}

// tclBrace safely wraps s in Tcl braces if it contains no unbalanced braces or trailing backslash;
// otherwise uses double-quoted escaping.
func tclEscapeArg(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '"', '$', '[':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	b.WriteByte('"')
	return b.String()
}

// wipeFujinetWifi erases the ESP32 NVS partition (0x9000, 28 KB) and re-flashes
// the factory-clean littlefs.bin (0x570000) so bench WiFi credentials are not
// left on a hat being prepared for shipment.
func wipeFujinetWifi(esptoolPath, esp32Wire, binDir string) error {
	eraseCmd := exec.Command(esptoolPath,
		"--port", esp32Wire,
		"--baud", "460800",
		"erase-region",
		"0x9000", "0x7000",
	)
	eraseCmd.Stdout = os.Stdout
	eraseCmd.Stderr = os.Stderr
	if err := eraseCmd.Run(); err != nil {
		return fmt.Errorf("esptool erase-region NVS failed: %w", err)
	}
	fsCmd := exec.Command(esptoolPath,
		"--port", esp32Wire,
		"--baud", "460800",
		"write-flash",
		"0x570000", filepath.Join(binDir, "littlefs.bin"),
	)
	fsCmd.Stdout = os.Stdout
	fsCmd.Stderr = os.Stderr
	if err := fsCmd.Run(); err != nil {
		return fmt.Errorf("esptool write-flash clean littlefs.bin failed: %w", err)
	}
	return nil
}

// RunJustColdInitFujinetEsp32Devkitc flashes a brand-new ESP32-DevKitC FujiNet hat
// from contrib/fujinet/, verifies the 921600-baud link via -wire, optionally
// configures WiFi + runs `fujinet ping80 google.com` (unless skipWifi), and
// optionally wipes WiFi credentials afterward (if wipeWifi).
func RunJustColdInitFujinetEsp32Devkitc(ssidPass string, explicitWire bool, esp32Wire string, skipWifi, wipeWifi bool) {
	const tag = "just-cold-init-fujinet-esp32-devkitc"

	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		fmt.Fprintf(os.Stderr, "%s: supported on Linux x86_64/amd64 only (current: %s/%s)\n", tag, runtime.GOOS, runtime.GOARCH)
		os.Exit(1)
	}
	if !explicitWire || *WIRE == "" {
		fmt.Fprintf(os.Stderr, "%s: you MUST explicitly pass -wire=/dev/ttyACM... (or -wire=id=...)\n", tag)
		os.Exit(1)
	}
	if esp32Wire == "" {
		fmt.Fprintf(os.Stderr, "%s: you MUST explicitly pass -esp32wire=/dev/ttyUSB...\n", tag)
		os.Exit(1)
	}
	if _, err := os.Stat(esp32Wire); err != nil {
		fmt.Fprintf(os.Stderr, "%s: ESP32 serial device %q not found: %v\n", tag, esp32Wire, err)
		os.Exit(1)
	}

	var ssid, pass string
	if !skipWifi {
		if idx := strings.IndexByte(ssidPass, ':'); idx >= 0 {
			ssid = ssidPass[:idx]
			pass = ssidPass[idx+1:]
		} else {
			ssid = ssidPass
		}
		if ssid == "" {
			fmt.Fprintf(os.Stderr, "%s: SSID cannot be empty (expected 'ssid:password', or pass --skip-wifi)\n", tag)
			os.Exit(1)
		}
	}

	esptoolPath, binDir, err := findFujinetContribAssets()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", tag, err)
		os.Exit(1)
	}

	totalSteps := 5
	if skipWifi {
		if wipeWifi {
			totalSteps = 3
		} else {
			totalSteps = 2
		}
	} else if wipeWifi {
		totalSteps = 6
	}

	// Step 1: Flash all 4 images via esptool
	fmt.Printf("[%s] Step 1/%d: Flashing ESP32 on %s using %s...\n", tag, totalSteps, esp32Wire, esptoolPath)
	cmd := exec.Command(esptoolPath,
		"--port", esp32Wire,
		"--baud", "460800",
		"write-flash",
		"0x1000", filepath.Join(binDir, "bootloader.bin"),
		"0x8000", filepath.Join(binDir, "partitions.bin"),
		"0x10000", filepath.Join(binDir, "firmware.bin"),
		"0x570000", filepath.Join(binDir, "littlefs.bin"),
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: esptool flash failed: %v\n", tag, err)
		os.Exit(1)
	}
	fmt.Println("  ESP32 flash complete; waiting 3s for FujiNet boot...")
	time.Sleep(3 * time.Second)

	// Step 2: Verify 921600-baud FujiNet link & LittleFS via -wire
	fmt.Printf("[%s] Step 2/%d: Verifying FujiNet hat link on %s...\n", tag, totalSteps, *WIRE)
	if !diagnoseOneFujinet(*WIRE) {
		fmt.Fprintf(os.Stderr, "%s: FujiNet hardware/link diagnostic failed on %s\n", tag, *WIRE)
		os.Exit(1)
	}

	if !skipWifi {
		// Step 3: Configure WiFi SSID & password (never print password!)
		fmt.Printf("[%s] Step 3/%d: Configuring FujiNet WiFi SSID %q...\n", tag, totalSteps, ssid)
		ch, disconnect := justConnect(tag)

		wifiCmd := fmt.Sprintf("fujinet wifi %s %s", tclEscapeArg(ssid), tclEscapeArg(pass))
		wResp, wErr := PicoRpcCall(ch, "inject", []byte(wifiCmd), 20*time.Second)
		if wErr != nil || wResp.Status != 0 {
			disconnect()
			fmt.Fprintf(os.Stderr, "%s: fujinet wifi failed: status=%d msg=%q err=%v\n", tag, wResp.Status, wResp.Message, wErr)
			os.Exit(1)
		}
		fmt.Printf("  %s\n", strings.TrimSpace(string(wResp.Data)))

		// Step 4: Wait for WiFi CONNECTED (code 3)
		fmt.Printf("[%s] Step 4/%d: Waiting for WiFi connection...\n", tag, totalSteps)
		connected := false
		var lastStatus string
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(1500 * time.Millisecond)
			sResp, sErr := PicoRpcCall(ch, "inject", []byte("fujinet status"), 10*time.Second)
			if sErr == nil && sResp.Status == 0 {
				lastStatus = string(sResp.Data)
				if strings.Contains(lastStatus, "CONNECTED (code 3)") {
					connected = true
					break
				}
			}
		}
		fmt.Print(lastStatus)
		if !strings.HasSuffix(lastStatus, "\n") {
			fmt.Println()
		}
		if !connected {
			disconnect()
			fmt.Fprintf(os.Stderr, "%s: WiFi did not reach CONNECTED (code 3) within 20s\n", tag)
			os.Exit(1)
		}

		// Step 5: End-to-end DNS + TCP:80 smoke test
		fmt.Printf("[%s] Step 5/%d: Running 'fujinet ping80 google.com'...\n", tag, totalSteps)
		pResp, pErr := PicoRpcCall(ch, "inject", []byte("fujinet ping80 google.com"), 15*time.Second)
		disconnect()
		if pErr != nil || pResp.Status != 0 {
			fmt.Fprintf(os.Stderr, "%s: fujinet ping80 failed: status=%d msg=%q err=%v\n", tag, pResp.Status, pResp.Message, pErr)
			os.Exit(1)
		}
		fmt.Print(string(pResp.Data))
		if !strings.HasSuffix(string(pResp.Data), "\n") {
			fmt.Println()
		}
	}

	if wipeWifi {
		stepNum := totalSteps
		fmt.Printf("[%s] Step %d/%d: Wiping WiFi credentials (erasing NVS 0x9000+0x7000 and restoring clean littlefs.bin)...\n",
			tag, stepNum, totalSteps)
		if err := wipeFujinetWifi(esptoolPath, esp32Wire, binDir); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", tag, err)
			os.Exit(1)
		}
		fmt.Println("  WiFi wipe complete; waiting 3s for FujiNet boot and re-verifying UART link...")
		time.Sleep(3 * time.Second)
		if !diagnoseOneFujinet(*WIRE) {
			fmt.Fprintf(os.Stderr, "%s: post-wipe FujiNet diagnostic failed on %s\n", tag, *WIRE)
			os.Exit(1)
		}
	}

	switch {
	case skipWifi && wipeWifi:
		fmt.Printf("[%s] COMPLETE — FujiNet hat on %s is flashed, UART-verified, and WiFi-wiped!\n", tag, *WIRE)
	case skipWifi:
		fmt.Printf("[%s] COMPLETE — FujiNet hat on %s is flashed and UART-verified (WiFi skipped)!\n", tag, *WIRE)
	case wipeWifi:
		fmt.Printf("[%s] COMPLETE — FujiNet hat on %s passed WiFi + ping80 test and is WiFi-wiped for shipping!\n", tag, *WIRE)
	default:
		fmt.Printf("[%s] COMPLETE — FujiNet hat on %s is flashed, verified, and online!\n", tag, *WIRE)
	}
	os.Exit(0)
}
