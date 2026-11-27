package main

// Native Go port of the live diagnostic & JamesBrown compatibility verdict
// from scripts/diagnose_fujinet.sh:
//   tether [--wire=...] --just-diagnose-fujinet
//
// Runs `fujinet diag` on the RP2350B (pin probe + 921600-baud UART scan +
// OP_TIME + AdapterConfig + WiFi/IP/MAC + Host/Device slots) and evaluates
// the JAMESBROWN VERDICT across Linux/macOS/Windows with zero Python/shell deps.

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reFnPin   = regexp.MustCompile(`GPIO\s+(\d+)\s+\([^)]+\):\s+([A-Z]+)`)
	reFnMatch = regexp.MustCompile(`MATCH:\s+TX=GPIO(\d+)\s+RX=GPIO(\d+)\s+baud=(\d+)\s+polarity=(\S+)`)
	reFnVer   = regexp.MustCompile(`(?m)^\s*Version:\s*(\S+)`)
	reFnMac   = regexp.MustCompile(`(?m)^\s*MAC:\s*([0-9A-Fa-f:]{17})`)
)

func runFujinetDiagInject(dev string) (string, error) {
	saved := *WIRE
	*WIRE = dev
	defer func() { *WIRE = saved }()

	ch, disconnect := justConnect("diagnose-fujinet")
	defer disconnect()

	resp, err := PicoRpcCall(ch, "inject", []byte("fujinet diag"), 25*time.Second)
	if err != nil {
		return "", err
	}
	body := string(resp.Data)
	if body == "" {
		body = resp.Message
	}
	if resp.Status != 0 {
		return body, fmt.Errorf("fujinet diag returned status=%d: %s", resp.Status, body)
	}
	return body, nil
}

func diagnoseOneFujinet(dev string) bool {
	fmt.Printf("=== Host Board: %s ===\n", dev)

	body, err := runFujinetDiagInject(dev)
	if err != nil || !strings.Contains(body, "=== FujiNet") {
		// Board may be in Phase 2 (6809 running); restart into Phase 1 (mode 27) and retry once.
		rpRestartQuiet(dev, 27)
		time.Sleep(1500 * time.Millisecond)
		body, err = runFujinetDiagInject(dev)
	}

	idx := strings.Index(body, "=== FujiNet")
	if idx >= 0 {
		body = body[idx:]
	}
	if body != "" {
		fmt.Print(body)
		if !strings.HasSuffix(body, "\n") {
			fmt.Println()
		}
	}

	var problems []string
	var ver, mac string

	if err != nil || idx < 0 {
		problems = append(problems, "tether failed to run 'fujinet diag' on the host board")
	} else {
		pinStates := make(map[int]string)
		for _, m := range reFnPin.FindAllStringSubmatch(body, -1) {
			g, _ := strconv.Atoi(m[1])
			pinStates[g] = m[2]
		}

		if st, ok := pinStates[8]; ok && st != "FLOAT" {
			problems = append(problems, fmt.Sprintf("GPIO 8 is %s (expected FLOAT; unbodged 40c R2 conflicts with jamesbrown GPIO 8 PWM audio)", st))
		}
		if st, ok := pinStates[9]; ok && st != "FLOAT" {
			problems = append(problems, fmt.Sprintf("GPIO 9 is %s (expected FLOAT; unbodged 40c R1 still installed)", st))
		}
		if st := pinStates[10]; st != "HIGH" && st != "LOW" {
			if st == "" {
				st = "?"
			}
			problems = append(problems, fmt.Sprintf("GPIO 10 (J1-5 <- R5 <- ESP32 IO22 PIN_CD) is %s (expected HIGH or LOW; hat unseated or R5 open?)", st))
		}
		if st := pinStates[12]; st != "HIGH" {
			if st == "" {
				st = "?"
			}
			problems = append(problems, fmt.Sprintf("GPIO 12 (J1-9 -> ESP32 IO33 UART1_RX) is %s (expected HIGH pull-up; check J1-9->J2-8 solder joint)", st))
		}
		if st := pinStates[13]; st != "HIGH" {
			if st == "" {
				st = "?"
			}
			problems = append(problems, fmt.Sprintf("GPIO 13 (J1-11 <- ESP32 IO21 UART1_TX) is %s (expected idle HIGH; check IO13<->IO21 bodge on 41d, J1-11->J3-15 bodge on 40c, or ESP32 firmware)", st))
		}

		matches := reFnMatch.FindAllStringSubmatch(body, -1)
		jbOK := false
		for _, m := range matches {
			if m[1] == "12" && m[2] == "13" && m[3] == "921600" && m[4] == "normal" {
				jbOK = true
				break
			}
		}
		if !jbOK {
			if len(matches) > 0 {
				m := matches[0]
				problems = append(problems, fmt.Sprintf(
					"FujiNet answered on TX=GPIO%s RX=GPIO%s baud=%s polarity=%s, but jamesbrown requires TX=GPIO12 RX=GPIO13 baud=921600 polarity=normal (run 'make flash-fujinet')",
					m[1], m[2], m[3], m[4]))
			} else {
				problems = append(problems, "No DriveWire OP_TIME reply on TX=GPIO12 RX=GPIO13 @ 921600 normal (flash ESP32 with 'make flash-fujinet' or check GPIO 12/13 wiring)")
			}
		}

		if vm := reFnVer.FindStringSubmatch(body); vm != nil {
			ver = vm[1]
		}
		if mm := reFnMac.FindStringSubmatch(body); mm != nil {
			mac = mm[1]
		}
		hasHosts := strings.Contains(body, "Host slots:")
		if jbOK {
			if ver == "" || mac == "" {
				problems = append(problems, "OP_FUJI GetAdapterConfig failed (check FujiNet firmware version / OP_DWINIT framing)")
			} else if !hasHosts {
				problems = append(problems, "OP_FUJI ReadHostSlots failed (LittleFS storage missing? Run 'make flash-fujinet')")
			}
		}
	}

	rule := strings.Repeat("=", 72)
	fmt.Println(rule)
	if len(problems) == 0 {
		if ver == "" {
			ver = "unknown"
		}
		if mac == "" {
			mac = "unknown"
		}
		fmt.Println("JAMESBROWN VERDICT: PASS — This FujiNet hat IS expected to work with jamesbrown!")
		fmt.Println("  - Hardware:     GPIO 12/13 @ 921600 normal")
		fmt.Printf("  - FujiNet FW:   %s  (MAC %s)\n", ver, mac)
		fmt.Println("  - Audio/GPIO 8: clear (GPIO 8/9 floating, no SN76489 PWM conflict)")
		fmt.Println("  - UART0 link:   TX=GPIO12 (IO33) / RX=GPIO13 (IO21), 921600 baud, normal")
		fmt.Println(rule)
		return true
	}

	fmt.Println("JAMESBROWN VERDICT: FAIL — This FujiNet hat is NOT expected to work with jamesbrown!")
	fmt.Printf("Problems discovered (%d):\n", len(problems))
	for i, p := range problems {
		fmt.Printf("  %d. %s\n", i+1, p)
	}
	fmt.Println(rule)
	return false
}

// RunJustDiagnoseFujinet diagnoses the FujiNet hat on the explicit --wire board,
// or on all unlocked candidate RP2350B boards when --wire was not specified.
func RunJustDiagnoseFujinet(explicitWire bool) {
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
				fmt.Fprintf(os.Stderr, "just-diagnose-fujinet: no unlocked RP2350B board found on USB (is tether already open on it?)\n")
				os.Exit(1)
			}
		}
	}

	allOK := true
	for i, dev := range wires {
		if i > 0 {
			fmt.Println()
		}
		if !diagnoseOneFujinet(dev) {
			allOK = false
		}
	}
	if !allOK {
		os.Exit(1)
	}
	os.Exit(0)
}
