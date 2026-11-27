package main

// Native Go port of scripts/diagnose_rp2350b.sh:
//   tether [--wire=...] --just-diagnose-rp2350b
//
// Runs non-destructive 48-GPIO electrical, clock, bus, and solder-bridge
// diagnostics via the firmware's `rp2350b raw` Tcl command, works on
// Linux/macOS/Windows with zero Python/shell dependencies.

import (
	"fmt"
	"math"
	"math/bits"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type rpDiagMeta struct {
	fw      string
	id      string
	sysMHz  int
	burstUs int
	eqQ     [4]int
	eqSeq   [3]int
}

type rpDiagPin struct {
	cls   string
	pd    int
	pu    int
	lf    int
	lh    int
	hf    int
	hh    int
	edges int
	hz    int
	duty  int
}

type rpDiagCPU struct {
	ran     bool
	drvAbus uint16
	rstAbus uint16
	ctrlDrv uint8
	ctrlVal uint8
	fffe    bool
	ffff    bool
}

type rpDiagRole struct {
	sig  string
	desc string
}

var (
	reRpMeta = regexp.MustCompile(`META fw=(\S+) id=(\S+) sys_mhz=(\d+) burst_us=(\d+) eq_q=(\d+),(\d+),(\d+),(\d+) eq_seq=(\d+),(\d+),(\d+)`)
	reRpPin  = regexp.MustCompile(`PIN (\d+) (\S+)\s+pd=(\d+) pu=(\d+) lf=(\d+) lh=(\d+) hf=(\d+) hh=(\d+) edges=(\d+) hz=(\d+) duty=(\d+)`)
	reRpSh   = regexp.MustCompile(`SHORT count=(\d+)(.*)`)
	reRpCPU  = regexp.MustCompile(`CPU ran=(\d+) drv_abus=([0-9A-Fa-f]+) rst_abus=([0-9A-Fa-f]+) ctrl_drv=([0-9A-Fa-f]+) ctrl_val=([0-9A-Fa-f]+) fffe=(\d+) ffff=(\d+)`)
)

func rpTfrRoles() map[int]rpDiagRole {
	m := map[int]rpDiagRole{
		8:  {"AUDIO/H8", "SN76489 PWM Audio / J1-1 (40c R2 NC)"},
		9:  {"H9", "J1-3 (40c R1 NC)"},
		10: {"H10CD", "J1-5 Hat PIN_CD (IO22) / Orch90-L"},
		11: {"H11", "J1-7 Hat NC / Orch90-R"},
		12: {"UART0_TX", "J1-9 -> Hat ESP32 IO33 (RX)"},
		13: {"UART0_RX", "J1-11 <- Hat ESP32 IO21 (TX)"},
		14: {"H14", "J1-13 <- Hat ESP32 IO26 (CASS_OUT)"},
		15: {"H15", "J1-15 <- Hat ESP32 IO25 (DAC1)"},
		16: {"H16", "J1-17 Expansion J4-1"},
		17: {"H17", "J1-19 Expansion J4-3"},
		18: {"H18", "J1-20 Expansion J4-5"},
		19: {"H19", "J1-18 Expansion J4-7"},
		20: {"RESET#", "63x09E _RESET (open-drain)"},
		21: {"NMI#", "63x09E _NMI (open-drain)"},
		22: {"IRQ#", "63x09E _IRQ (open-drain)"},
		23: {"FIRQ#", "63x09E _FIRQ (open-drain)"},
		24: {"HALT#", "63x09E _HALT (open-drain)"},
		25: {"LED", "On-board Status LED"},
		26: {"LIC", "63x09E Last Instruction Cycle (CPU out)"},
		27: {"AVMA", "63x09E Advanced Valid Mem Addr (CPU out)"},
		28: {"BS", "63x09E Bus Status (CPU out)"},
		29: {"E", "63x09E E Clock (RP2350B out -> CPU in)"},
		30: {"Q", "63x09E Q Clock (RP2350B out -> CPU in)"},
		31: {"R/W", "63x09E Read/Write (CPU out)"},
	}
	for i := 0; i < 8; i++ {
		m[i] = rpDiagRole{fmt.Sprintf("D%d", i), "63x09E Data Bus"}
	}
	for i := 0; i < 16; i++ {
		m[32+i] = rpDiagRole{fmt.Sprintf("A%d", i), fmt.Sprintf("63x09E Address A%d", i)}
	}
	return m
}

func rpCentRoles() map[int]rpDiagRole {
	m := map[int]rpDiagRole{
		8:  {"G_CTS#", "CoCo CTS# ($C000-$FEFF select, CoCo out)"},
		9:  {"G_SCS#", "CoCo SCS# ($FF40-$FF5F select, CoCo out)"},
		10: {"H10/OR_L", "J1-5 Hat PIN_CD (IO22) / Orch90-L"},
		11: {"ORCH_R", "Orchestra-90 Right PWM"},
		12: {"UART0_TX", "J1-9 -> Hat ESP32 IO33 (RX)"},
		13: {"UART0_RX", "J1-11 <- Hat ESP32 IO21 (TX)"},
		14: {"H14", "J1-13 <- Hat ESP32 IO26 (CASS_OUT)"},
		15: {"H15", "J1-15 <- Hat ESP32 IO25 (DAC1)"},
		16: {"H16", "J1-17 Expansion J4-1"},
		17: {"H17", "J1-19 Expansion J4-3"},
		18: {"H18", "J1-20 Expansion J4-5"},
		19: {"H19", "J1-18 Expansion J4-7"},
		20: {"G_RW", "CoCo 6809E R/W (CoCo out)"},
		21: {"G_EBAR", "Schmitt Inverter <- CoCo E Clock"},
		22: {"G_QBAR", "Schmitt Inverter <- CoCo Q Clock"},
		23: {"GP23", "Unused / internal"},
		24: {"GP24", "Unused / internal"},
		25: {"G_LED", "On-board Status LED"},
		26: {"G_SND", "CoCo Cart SND Audio"},
		27: {"G_CART", "CoCo Cart CART# (PIA1 CB1 FIRQ)"},
		28: {"G_SLENB#", "CoCo Cart SLENB# (bus disable)"},
		29: {"G_HALT#", "CoCo 6809E HALT# (open-drain)"},
		30: {"G_NMI#", "CoCo 6809E NMI# (open-drain)"},
		31: {"G_RESET#", "CoCo RESET# (open-drain / input)"},
	}
	for i := 0; i < 8; i++ {
		m[i] = rpDiagRole{fmt.Sprintf("D%d", i), "CoCo Cart Data Bus"}
	}
	for i := 0; i < 16; i++ {
		m[32+i] = rpDiagRole{fmt.Sprintf("A%d", i), fmt.Sprintf("CoCo Cart Address A%d", i)}
	}
	return m
}

func rpAtoi(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}

func rpHex(s string) uint64 {
	v, _ := strconv.ParseUint(s, 16, 64)
	return v
}

func rpRestartQuiet(dev string, mode uint32) {
	saved := *WIRE
	*WIRE = dev
	defer func() { *WIRE = saved }()

	ch, disconnect := justConnect("diagnose-rp2350b")
	payload := []byte{byte(mode >> 24), byte(mode >> 16), byte(mode >> 8), byte(mode)}
	_, _ = PicoRpcCall(ch, "restart", payload, 5*time.Second)
	reconnectWireAfterReboot("diagnose-rp2350b", disconnect)
}

func rpQueryLabelAndRaw(dev string) (labelLine string, rawText string, err error) {
	saved := *WIRE
	*WIRE = dev
	defer func() { *WIRE = saved }()

	ch, disconnect := justConnect("diagnose-rp2350b")
	defer disconnect()

	if lResp, lErr := PicoRpcCall(ch, "get-label", nil, 3*time.Second); lErr == nil && lResp.Status == 0 {
		raw := strings.TrimRight(string(lResp.Data), "\x00\r\n ")
		for _, ln := range strings.Split(raw, "\n") {
			if strings.HasPrefix(ln, "p=1,") {
				labelLine = strings.TrimSpace(ln)
				break
			}
		}
	}

	resp, rErr := PicoRpcCall(ch, "inject", []byte("rp2350b raw"), 20*time.Second)
	if rErr != nil {
		return labelLine, "", rErr
	}
	rawText = string(resp.Data)
	if rawText == "" {
		rawText = resp.Message
	}
	if resp.Status != 0 {
		return labelLine, rawText, fmt.Errorf("rp2350b raw returned status=%d: %s", resp.Status, rawText)
	}
	return labelLine, rawText, nil
}

func diagnoseOneRP2350B(dev string) bool {
	fmt.Fprintf(os.Stderr, "=== Probing RP2350B on %s ===\n", dev)

	// Enter Phase 1 (TCL>) cleanly so PIO bus engines are idle before probing GPIOs.
	rpRestartQuiet(dev, 27)
	time.Sleep(1500 * time.Millisecond)

	labelLine, rawText, err := rpQueryLabelAndRaw(dev)

	// Restore fresh Phase 1 state (resynchronizes Centipede PMODE4 spoonfeeder if CoCo is on).
	rpRestartQuiet(dev, 27)

	if err != nil || !strings.Contains(rawText, "META fw=") {
		fmt.Printf("ERROR: failed to run 'rp2350b raw' on %s (does this board have current v5 firmware?)\n", dev)
		if strings.Contains(rawText, "unknown command") || strings.Contains(rawText, "invalid command name") {
			fmt.Println("  Hint: reflash the board with 'make tfr911h' or 'make centipede32z' so it has the 'rp2350b' Tcl command.")
		} else if err != nil {
			fmt.Printf("  %v\n", err)
		}
		return false
	}

	meta := rpDiagMeta{fw: "?", id: "?", sysMHz: 250, burstUs: 28}
	if m := reRpMeta.FindStringSubmatch(rawText); m != nil {
		meta.fw = m[1]
		meta.id = m[2]
		meta.sysMHz = rpAtoi(m[3])
		if b := rpAtoi(m[4]); b > 0 {
			meta.burstUs = b
		}
		for i := 0; i < 4; i++ {
			meta.eqQ[i] = rpAtoi(m[5+i])
		}
		for i := 0; i < 3; i++ {
			meta.eqSeq[i] = rpAtoi(m[9+i])
		}
	}

	pins := make(map[int]rpDiagPin)
	for _, m := range reRpPin.FindAllStringSubmatch(rawText, -1) {
		g := rpAtoi(m[1])
		pins[g] = rpDiagPin{
			cls:   m[2],
			pd:    rpAtoi(m[3]),
			pu:    rpAtoi(m[4]),
			lf:    rpAtoi(m[5]),
			lh:    rpAtoi(m[6]),
			hf:    rpAtoi(m[7]),
			hh:    rpAtoi(m[8]),
			edges: rpAtoi(m[9]),
			hz:    rpAtoi(m[10]),
			duty:  rpAtoi(m[11]),
		}
	}

	type shortPair struct{ a, b int }
	var shorts []shortPair
	if m := reRpSh.FindStringSubmatch(rawText); m != nil && rpAtoi(m[1]) > 0 {
		for _, pair := range strings.Fields(m[2]) {
			if a, b, ok := strings.Cut(pair, "-"); ok {
				shorts = append(shorts, shortPair{rpAtoi(a), rpAtoi(b)})
			}
		}
	}

	var cpu rpDiagCPU
	if m := reRpCPU.FindStringSubmatch(rawText); m != nil {
		cpu.ran = rpAtoi(m[1]) != 0
		cpu.drvAbus = uint16(rpHex(m[2]))
		cpu.rstAbus = uint16(rpHex(m[3]))
		cpu.ctrlDrv = uint8(rpHex(m[4]))
		cpu.ctrlVal = uint8(rpHex(m[5]))
		cpu.fffe = rpAtoi(m[6]) != 0
		cpu.ffff = rpAtoi(m[7]) != 0
	}

	p21 := pins[21]
	p22 := pins[22]
	f21 := p21.hz
	f22 := p22.hz

	eqOsc := (f21 >= 300000 && f21 <= 4500000) && (f22 >= 300000 && f22 <= 4500000)
	eqSchmittDC := !eqOsc &&
		(p21.cls == "DRV_HIGH" || p21.cls == "DRV_LOW") &&
		(p22.cls == "DRV_HIGH" || p22.cls == "DRV_LOW")

	inferredBoard := "unknown"
	popState := "unknown"
	cocoSpeedDesc := ""

	switch {
	case eqOsc:
		inferredBoard = "centipede32z"
		popState = "POPULATED (plugged into powered CoCo)"
		mhz := float64(f21+f22) / 2000000.0
		switch {
		case mhz >= 0.80 && mhz <= 1.00:
			cocoSpeedDesc = fmt.Sprintf("%.3f MHz (standard 0.895 MHz CoCo E/Q)", mhz)
		case mhz >= 1.65 && mhz <= 1.95:
			cocoSpeedDesc = fmt.Sprintf("%.3f MHz (double-speed 1.790 MHz CoCo E/Q)", mhz)
		case mhz >= 2.60 && mhz <= 3.10:
			cocoSpeedDesc = fmt.Sprintf("%.3f MHz (2.86 MHz high-speed E/Q)", mhz)
		default:
			cocoSpeedDesc = fmt.Sprintf("%.3f MHz", mhz)
		}
	case eqSchmittDC:
		inferredBoard = "centipede32z"
		popState = fmt.Sprintf("UNPOPULATED / UNPLUGGED (CoCo absent; Schmitt triggers stiffly driving GP21=%s, GP22=%s)", p21.cls, p22.cls)
	case cpu.ran:
		inferredBoard = "tfr911h"
		if cpu.drvAbus == 0xFFFF && (cpu.ctrlDrv&0xC) == 0xC {
			popState = "POPULATED (63x09E / 6809E CPU installed in 40-pin socket)"
		} else if cpu.drvAbus == 0 && cpu.ctrlDrv == 0 {
			popState = "UNPOPULATED (40-pin 63x09E socket empty — fresh out of the box)"
		} else {
			popState = fmt.Sprintf("PARTIALLY POPULATED / SOCKET FAULT (drv_abus=0x%04X, ctrl_drv=0x%X)", cpu.drvAbus, cpu.ctrlDrv)
		}
	default:
		inferredBoard = meta.fw
		popState = "AMBIGUOUS (check pin table below)"
	}

	roles := rpTfrRoles()
	if inferredBoard == "centipede32z" {
		roles = rpCentRoles()
	}

	pulseCyc := 1
	if meta.sysMHz > 160 {
		pulseCyc = 2
	}
	pulseNs := float64(pulseCyc) * (1000.0 / float64(meta.sysMHz))
	msps := 1024.0 / float64(meta.burstUs)

	lblDisplay := labelLine
	if lblDisplay == "" {
		lblDisplay = "(none)"
	}

	fmt.Println("=== RP2350B Hardware & 48-GPIO Diagnostic ===")
	fmt.Printf("  Serial Port:   %s\n", dev)
	fmt.Printf("  Pico ID:       %s   Flash Label: %s\n", meta.id, lblDisplay)
	fmt.Printf("  Firmware:      %s   (clk_sys=%d MHz, impulse=%d cyc = %.1f ns, burst=%.1f MSa/s)\n",
		meta.fw, meta.sysMHz, pulseCyc, pulseNs, msps)
	fmt.Printf("  Inferred PCB:  %s\n", inferredBoard)
	fmt.Printf("  Population:    %s\n", popState)
	if cocoSpeedDesc != "" {
		fmt.Printf("  E/Q Clocks:    GP21(EBAR)=%.4f MHz (%d%%), GP22(QBAR)=%.4f MHz (%d%%) — %s\n",
			float64(f21)/1e6, p21.duty, float64(f22)/1e6, p22.duty, cocoSpeedDesc)
		fmt.Printf("  Quadrature:    states 00=%d 01=%d 11=%d 10=%d | steps fwd=%d rev=%d diag=%d\n",
			meta.eqQ[0], meta.eqQ[1], meta.eqQ[3], meta.eqQ[2], meta.eqSeq[0], meta.eqSeq[1], meta.eqSeq[2])
	}

	p10 := pins[10].cls
	p12 := pins[12].cls
	p13 := pins[13].cls
	hatDesc := "not detected (GPIO 10/12/13 High-Z)"
	if p13 == "DRV_HIGH" && (p12 == "DRV_HIGH" || p12 == "PULLUP" || p12 == "WK_PU") {
		cdState := fmt.Sprintf("GP10=%s", p10)
		if p10 == "DRV_LOW" || p10 == "PULLDN" {
			cdState = "WiFi CD# asserted via R5 1K"
		}
		hatDesc = fmt.Sprintf("DETECTED (GP12=%s, GP13=DRV_HIGH <- ESP32 IO21, %s)", p12, cdState)
	} else if (p10 == "PULLUP" || p10 == "DRV_HIGH" || p10 == "DRV_LOW" || p10 == "PULLDN") && p13 == "HI_Z" {
		hatDesc = fmt.Sprintf("POWERED HAT WITH IDLE/UNBODGED TX (GP10=%s, GP13=HI_Z — check 41d IO13<->IO21 bodge or ESP32 FW)", p10)
	}
	fmt.Printf("  FujiNet Hat:   %s\n", hatDesc)
	if cpu.ran {
		if cpu.drvAbus == 0 && cpu.ctrlDrv == 0 {
			fmt.Println("  63x09E Probe:  socket empty (0/16 addr & 0/4 status lines driven under E/Q clock)")
		} else {
			nAddr := bits.OnesCount16(cpu.drvAbus)
			nCtrl := bits.OnesCount8(cpu.ctrlDrv)
			vecOK := fmt.Sprintf("NO ($FFFE=%v, $FFFF=%v)", cpu.fffe, cpu.ffff)
			if cpu.fffe && cpu.ffff {
				vecOK = "YES ($FFFE -> $FFFF)"
			}
			fmt.Printf("  63x09E Probe:  %d/16 addr + %d/4 ctrl/status driven under E/Q clock; RESET vector fetch: %s\n",
				nAddr, nCtrl, vecOK)
		}
	}
	fmt.Println()

	fmt.Println("  GPIO  Signal     State      Freq / Pull & Impulse (pd,pu | L:fast->20us | H:fast->20us)  Description")
	fmt.Println("  ----  ---------  ---------  -----------------------------------------------------------  -----------")
	for g := 0; g < 48; g++ {
		d, ok := pins[g]
		if !ok {
			continue
		}
		r, rok := roles[g]
		if !rok {
			r = rpDiagRole{fmt.Sprintf("GP%d", g), ""}
		}
		var detail string
		if d.hz > 0 {
			if d.hz >= 1000000 {
				detail = fmt.Sprintf("%7.3f MHz  duty=%2d%%  (burst_edges=%d)", float64(d.hz)/1e6, d.duty, d.edges)
			} else if d.hz >= 1000 {
				detail = fmt.Sprintf("%7.1f kHz  duty=%2d%%  (burst_edges=%d)", float64(d.hz)/1e3, d.duty, d.edges)
			} else {
				detail = fmt.Sprintf("%7d Hz   duty=%2d%%  (burst_edges=%d)", d.hz, d.duty, d.edges)
			}
		} else {
			detail = fmt.Sprintf("pd=%d pu=%d  |  L:%d->%d  H:%d->%d", d.pd, d.pu, d.lf, d.lh, d.hf, d.hh)
		}
		fmt.Printf("   %02d   %-9s  %-9s  %-59s  %s\n", g, r.sig, d.cls, detail, r.desc)
	}
	fmt.Println()

	var problems []string
	var notes []string

	if (inferredBoard == "tfr911h" || inferredBoard == "centipede32z") && meta.fw != inferredBoard {
		problems = append(problems, fmt.Sprintf("Firmware mismatch: running '%s' firmware, but electrical signature is '%s'!", meta.fw, inferredBoard))
	}
	if strings.Contains(labelLine, "b=tfr9") && inferredBoard == "centipede32z" {
		problems = append(problems, fmt.Sprintf("Flash label says '%s', but electrical signature is Centipede 32z!", labelLine))
	}
	if strings.Contains(labelLine, "b=centipede") && inferredBoard == "tfr911h" {
		problems = append(problems, fmt.Sprintf("Flash label says '%s', but electrical signature is TFR/911H!", labelLine))
	}
	for _, s := range shorts {
		sa := roles[s.a].sig
		if sa == "" {
			sa = fmt.Sprintf("GP%d", s.a)
		}
		sb := roles[s.b].sig
		if sb == "" {
			sb = fmt.Sprintf("GP%d", s.b)
		}
		problems = append(problems, fmt.Sprintf("Pin-to-pin short/bridge detected: GPIO %d (%s) <-> GPIO %d (%s)", s.a, sa, s.b, sb))
	}

	if inferredBoard == "centipede32z" {
		if eqOsc {
			if meta.eqSeq[0]+meta.eqSeq[1] < 10 {
				problems = append(problems, "GP21/GP22 clocks active but quadrature transitions missing")
			}
			maxF := math.Max(float64(f21), float64(f22))
			if math.Abs(float64(f21-f22)) > maxF*0.05 {
				problems = append(problems, fmt.Sprintf("EBAR (%d Hz) and QBAR (%d Hz) frequencies differ by >5%%!", f21, f22))
			}
			for _, cp := range []struct {
				g    int
				name string
			}{{8, "G_CTS#"}, {9, "G_SCS#"}} {
				if pins[cp.g].cls == "HI_Z" {
					problems = append(problems, fmt.Sprintf("GPIO %d (%s) is HI_Z while CoCo E/Q clocks are running (cartridge finger dirty/open?)", cp.g, cp.name))
				}
			}
			if pins[20].cls == "HI_Z" {
				problems = append(problems, "GPIO 20 (G_RW) is HI_Z while CoCo E/Q clocks are running (cartridge finger open?)")
			}
			var hizAddr []string
			for g := 32; g < 48; g++ {
				if pins[g].cls == "HI_Z" {
					hizAddr = append(hizAddr, fmt.Sprintf("A%d(GP%d)", g-32, g))
				}
			}
			if len(hizAddr) > 0 {
				problems = append(problems, "Floating address pin(s) while CoCo is running: "+strings.Join(hizAddr, ", "))
			}
		} else {
			var stuck []string
			checkPins := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 20}
			for g := 26; g < 48; g++ {
				checkPins = append(checkPins, g)
			}
			for _, g := range checkPins {
				if pins[g].cls == "DRV_HIGH" || pins[g].cls == "DRV_LOW" {
					stuck = append(stuck, fmt.Sprintf("GP%d(%s=%s)", g, roles[g].sig, pins[g].cls))
				}
			}
			if len(stuck) > 0 {
				problems = append(problems, "Unexpected driven cartridge pin(s) while unplugged from CoCo: "+strings.Join(stuck, ", "))
			}
		}
	} else if inferredBoard == "tfr911h" {
		if cpu.ran {
			if cpu.drvAbus == 0 && cpu.ctrlDrv == 0 {
				notes = append(notes, "Unpopulated TFR/911H: 40-pin 63x09E socket is empty and all bus GPIOs are clean High-Z.")
				var stuck []string
				checkPins := []int{0, 1, 2, 3, 4, 5, 6, 7, 20, 21, 22, 23, 24}
				for g := 26; g < 48; g++ {
					checkPins = append(checkPins, g)
				}
				for _, g := range checkPins {
					if pins[g].cls == "DRV_HIGH" || pins[g].cls == "DRV_LOW" {
						stuck = append(stuck, fmt.Sprintf("GP%d(%s=%s)", g, roles[g].sig, pins[g].cls))
					}
				}
				if len(stuck) > 0 {
					problems = append(problems, "Stuck bus pin(s) on unpopulated TFR/911H: "+strings.Join(stuck, ", "))
				}
			} else {
				var missingA []string
				for i := 0; i < 16; i++ {
					if (cpu.drvAbus & (1 << i)) == 0 {
						missingA = append(missingA, fmt.Sprintf("A%d(GP%d)", i, 32+i))
					}
				}
				if len(missingA) > 0 {
					problems = append(problems, "63x09E did not drive address pin(s) during RESET: "+strings.Join(missingA, ", "))
				}
				for _, c := range []struct {
					bit  uint8
					g    int
					name string
				}{{0, 26, "LIC"}, {1, 27, "AVMA"}, {2, 28, "BS"}, {3, 31, "R/W"}} {
					if (cpu.ctrlDrv & (1 << c.bit)) == 0 {
						problems = append(problems, fmt.Sprintf("63x09E did not drive %s (GPIO %d) during RESET", c.name, c.g))
					}
				}
				if !(cpu.fffe && cpu.ffff) {
					problems = append(problems, fmt.Sprintf("63x09E did not perform BS=1 reset vector fetch $FFFE->$FFFF after releasing RESET# (saw $FFFE=%v, $FFFF=%v)", cpu.fffe, cpu.ffff))
				} else {
					notes = append(notes, "63x09E clocked RESET test PASSED: all 16 address lines + LIC/AVMA/BS/RW actively driven, $FFFE->$FFFF vector fetch verified! (Note: unclocked 63C09E holds A0..A15 & R/W Hi-Z before clocking.)")
				}
			}
		}
		if pins[8].cls == "DRV_HIGH" || pins[8].cls == "DRV_LOW" {
			problems = append(problems, fmt.Sprintf("TFR/911H GPIO 8 (AUDIO/H8) is %s — unbodged hat-fuji-40c R2 conflicts with SN76489 PWM audio!", pins[8].cls))
		}
	}

	rule := strings.Repeat("=", 76)
	fmt.Println(rule)
	if len(problems) == 0 {
		fmt.Printf("RP2350B VERDICT: PASS — %s (%s)\n", inferredBoard, popState)
		fmt.Println("  - HI_Z Shorts:  0 bridges detected across floating GPIOs")
		if cocoSpeedDesc != "" {
			fmt.Printf("  - CoCo Clocks:  %s, quadrature OK\n", cocoSpeedDesc)
		}
		for _, nt := range notes {
			fmt.Printf("  - Note:         %s\n", nt)
		}
		fmt.Println(rule)
		return true
	}

	fmt.Printf("RP2350B VERDICT: FAIL — %s (%s)\n", inferredBoard, popState)
	fmt.Printf("Problems discovered (%d):\n", len(problems))
	for i, p := range problems {
		fmt.Printf("  %d. %s\n", i+1, p)
	}
	for _, nt := range notes {
		fmt.Printf("  Note: %s\n", nt)
	}
	fmt.Println(rule)
	return false
}

// RunJustDiagnoseRP2350B diagnoses the explicit --wire board, or all unlocked
// candidate RP2350B boards when --wire was not specified.
func RunJustDiagnoseRP2350B(explicitWire bool) {
	var wires []string
	if explicitWire {
		wires = []string{*WIRE}
	} else {
		cands, supported := discoverCandidateWires()
		if !supported || len(cands) == 0 {
			wires = []string{*WIRE}
		} else {
			for _, c := range cands {
				if _, err := probeWireLabel(c, 1500*time.Millisecond); err == nil {
					wires = append(wires, c)
				}
			}
			if len(wires) == 0 {
				fmt.Fprintf(os.Stderr, "just-diagnose-rp2350b: no unlocked RP2350B board found on USB (is tether already open on it?)\n")
				os.Exit(1)
			}
		}
	}

	allOK := true
	for i, dev := range wires {
		if i > 0 {
			fmt.Println()
		}
		if !diagnoseOneRP2350B(dev) {
			allOK = false
		}
	}
	if !allOK {
		os.Exit(1)
	}
	os.Exit(0)
}
