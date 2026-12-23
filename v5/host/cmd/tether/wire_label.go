package main

// Select --wire by attached board label (e.g. --wire=id=yksi,
// --wire=name=yksi-1, --wire=b=tfr9,v=911h).
//
// Platform-specific candidate device enumeration lives in
// wire_discover_{linux,darwin,windows,other}.go.

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/strickyak/tfr9/v5/host/internal/cobs"
)

const LABEL_PAYLOAD_SIZE = 256

func ValidateLabelString(label string) error {
	if !strings.HasPrefix(label, "p=1,") {
		return fmt.Errorf("Label must begin with %q but is %q", "p=1,", label)
	}
	if len(label) > LABEL_PAYLOAD_SIZE {
		return fmt.Errorf("Label is %d bytes, max is %d", len(label), LABEL_PAYLOAD_SIZE)
	}
	for i := 0; i < len(label); i++ {
		if label[i] < 0x20 || label[i] > 0x7E {
			return fmt.Errorf("Label contains non-printable ASCII byte 0x%02X at index %d", label[i], i)
		}
	}
	for _, seg := range strings.Split(label, ",") {
		eq := strings.IndexByte(seg, '=')
		if eq <= 0 || strings.IndexByte(seg[eq+1:], '=') >= 0 {
			return fmt.Errorf("Invalid key=value segment in label: %q", seg)
		}
	}
	return nil
}

// isLabelSelector reports whether a --wire value should be interpreted as a
// board label selector (key=val[,key=val...]) rather than a device path or URI.
func isLabelSelector(wire string) bool {
	if wire == "" {
		return false
	}
	if strings.HasPrefix(wire, "exec:") ||
		strings.HasPrefix(wire, "tcp://") ||
		strings.HasPrefix(wire, "unix://") {
		return false
	}
	if strings.ContainsAny(wire, `/\`) {
		return false
	}
	return strings.ContainsRune(wire, '=')
}

// parseLabelKV parses a comma-separated "k1=v1,k2=v2" string into a map.
// If strict is true (for user selectors), every segment must be a non-empty key=val.
func parseLabelKV(s string, strict bool) (map[string]string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "\x00\r\n ")
	if s == "" {
		if strict {
			return nil, fmt.Errorf("empty label selector")
		}
		return map[string]string{}, nil
	}
	m := make(map[string]string)
	for _, seg := range strings.Split(s, ",") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			if strict {
				return nil, fmt.Errorf("empty clause in label selector %q", s)
			}
			continue
		}
		eq := strings.IndexByte(seg, '=')
		if eq <= 0 || eq == len(seg)-1 {
			if strict {
				return nil, fmt.Errorf("invalid label clause %q (expected key=value)", seg)
			}
			continue
		}
		k := strings.TrimSpace(seg[:eq])
		v := strings.TrimSpace(seg[eq+1:])
		if k == "" || v == "" {
			if strict {
				return nil, fmt.Errorf("invalid label clause %q (expected key=value)", seg)
			}
			continue
		}
		m[k] = v
	}
	if strict && len(m) == 0 {
		return nil, fmt.Errorf("empty label selector %q", s)
	}
	return m, nil
}

// labelMatchesSelector reports whether rawLabel contains every key=value pair in want.
func labelMatchesSelector(rawLabel string, want map[string]string) bool {
	if len(want) == 0 {
		return false
	}
	got, _ := parseLabelKV(rawLabel, false)
	for k, v := range want {
		if gv, ok := got[k]; !ok || gv != v {
			return false
		}
	}
	return true
}

// probeWireLabel opens devPath, sends a get-label PicoRPC, and returns the board's label.
func probeWireLabel(devPath string, timeout time.Duration) (string, error) {
	opts := OpenSerialOptions{
		PortName:        devPath,
		BaudRate:        *BAUD,
		DataBits:        8,
		StopBits:        1,
		MinimumReadSize: 1,
		NonExclusive:    *NONEXCLUSIVE,
	}
	port, err := OpenSerial(opts)
	if err != nil {
		return "", err
	}
	closePort := func() {
		done := make(chan struct{})
		go func() {
			_ = port.Close()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	defer closePort()

	// Abort any partial COBS frame and send T_HELLO.
	_, _ = port.Write([]byte{0x00})
	hello := append(cobs.Encode([]byte{T_HELLO, 129, 0}), 0x00)
	if _, err := port.Write(hello); err != nil {
		return "", err
	}

	const probeSerial = 900001
	encodedReq := EncodeRpcRequest(RpcRequest{
		Method: "get-label",
		Serial: probeSerial,
	})
	pkt := append(cobs.Encode(append([]byte{T_PICO_RPC}, encodedReq...)), 0x00)

	type probeResult struct {
		label string
		err   error
	}
	resCh := make(chan probeResult, 1)

	go func() {
		buf := make([]byte, 1024)
		var cur []byte
		for {
			n, rerr := port.Read(buf)
			if rerr != nil {
				resCh <- probeResult{err: rerr}
				return
			}
			for i := 0; i < n; i++ {
				b := buf[i]
				if b == 0 {
					if len(cur) > 0 {
						decoded, derr := cobs.Decode(cur)
						cur = cur[:0]
						if derr == nil && len(decoded) > 1 && decoded[0] == T_PICO_RPC {
							resp := DecodeRpcResponse(decoded[1:])
							if resp.Serial == probeSerial {
								if resp.Status != 0 {
									resCh <- probeResult{err: fmt.Errorf("get-label status=%d %s", resp.Status, resp.Message)}
								} else {
									resCh <- probeResult{label: strings.TrimRight(string(resp.Data), "\x00\r\n ")}
								}
								return
							}
						}
					}
				} else {
					cur = append(cur, b)
					if len(cur) > 8192 {
						cur = cur[:0]
					}
				}
			}
		}
	}()

	time.Sleep(100 * time.Millisecond)
	if _, err := port.Write(pkt); err != nil {
		return "", err
	}

	select {
	case r := <-resCh:
		return r.label, r.err
	case <-time.After(timeout):
		return "", fmt.Errorf("timed out waiting for get-label")
	}
}

type wireProbeEntry struct {
	dev   string
	label string
	err   error
}

// resolveWireByLabel probes platform candidate serial devices and returns the
// unique device matching selector.
func resolveWireByLabel(selector string) (string, string, error) {
	want, err := parseLabelKV(selector, true)
	if err != nil {
		return "", "", fmt.Errorf("--wire=%q: %w", selector, err)
	}
	candidates, supported := discoverCandidateWires()
	if !supported {
		return "", "", fmt.Errorf("--wire=%q: selecting wire by board label is not supported on %s", selector, runtime.GOOS)
	}
	if len(candidates) == 0 {
		return "", "", fmt.Errorf("--wire=%q: no candidate serial devices found on %s", selector, runtime.GOOS)
	}

	results := make([]wireProbeEntry, len(candidates))
	var wg sync.WaitGroup
	for i, dev := range candidates {
		wg.Add(1)
		go func(idx int, d string) {
			defer wg.Done()
			lbl, perr := probeWireLabel(d, 1500*time.Millisecond)
			results[idx] = wireProbeEntry{dev: d, label: lbl, err: perr}
		}(i, dev)
	}
	wg.Wait()

	var matches []wireProbeEntry
	for _, r := range results {
		if r.err == nil && labelMatchesSelector(r.label, want) {
			matches = append(matches, r)
		}
	}

	if len(matches) == 1 {
		return matches[0].dev, matches[0].label, nil
	}

	var b strings.Builder
	if len(matches) == 0 {
		fmt.Fprintf(&b, "--wire=%q: no attached board matched (probed %d device(s)):", selector, len(results))
		for _, r := range results {
			if r.err != nil {
				fmt.Fprintf(&b, "\n  %s: (%v)", r.dev, r.err)
			} else {
				fmt.Fprintf(&b, "\n  %s: %s", r.dev, r.label)
			}
		}
		return "", "", fmt.Errorf("%s", b.String())
	}

	fmt.Fprintf(&b, "--wire=%q: ambiguous selector matched %d boards:", selector, len(matches))
	for _, m := range matches {
		fmt.Fprintf(&b, "\n  %s: %s", m.dev, m.label)
	}
	return "", "", fmt.Errorf("%s", b.String())
}

// ResolveWireFlag resolves *WIRE in-place if it is a board label selector.
func ResolveWireFlag() {
	if WIRE == nil || !isLabelSelector(*WIRE) {
		return
	}
	selector := *WIRE
	dev, lbl, err := resolveWireByLabel(selector)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tether: %v\n", err)
		os.Exit(1)
	}
	log.Printf("wire: %q -> %s (%s)", selector, dev, lbl)
	*WIRE = dev
}

// formatScanDevice returns dev followed by its resolved symlink target (e.g.
// "/dev/serial/by-id/usb-...  /dev/ttyACM0") when dev is a symlink, or just dev
// when it is already a direct device node.
func formatScanDevice(dev string) string {
	if resolved, err := filepath.EvalSymlinks(dev); err == nil && resolved != "" && resolved != dev {
		return fmt.Sprintf("%s  %s", dev, resolved)
	}
	return dev
}

// canonicalWirePath resolves symlinks when possible so /dev/serial/by-id/...
// and /dev/ttyACM0 compare equal for the same underlying device node.
func canonicalWirePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
		return resolved
	}
	return p
}

// findSessionForDevice returns the active tether SessionInfo serving dev (or
// matching label), or nil if no local tether server is attached to it.
func findSessionForDevice(dev, label string, sessions []SessionInfo) *SessionInfo {
	canonDev := canonicalWirePath(dev)
	for i := range sessions {
		s := &sessions[i]
		if s.Wire != "" && canonicalWirePath(s.Wire) == canonDev {
			return s
		}
	}
	if label != "" {
		for i := range sessions {
			s := &sessions[i]
			if s.Label != "" && s.Label == label {
				return s
			}
		}
	}
	return nil
}

// formatScanLine formats one --just-scan output line, appending the local
// tether web server URL and PID when a session is running on that device.
func formatScanLine(dev, label string, sess *SessionInfo) string {
	lbl := label
	if lbl == "" && sess != nil {
		lbl = sess.Label
	}
	if lbl == "" {
		lbl = "(busy)"
	}
	line := fmt.Sprintf("%s  %s", formatScanDevice(dev), lbl)
	if sess != nil && sess.Port > 0 {
		line += fmt.Sprintf("  http://localhost:%d  pid=%d", sess.Port, sess.PID)
	}
	return line
}

// RunJustScan probes all platform candidate serial devices in parallel and
// prints each attached board's device path (plus resolved symlink target, if
// any), flash label, and (if a local tether web server is running on that
// device) its http://localhost:<port> URL and PID.
func RunJustScan() {
	candidates, supported := discoverCandidateWires()
	if !supported {
		fmt.Fprintf(os.Stderr, "just-scan: scanning serial devices is not supported on %s\n", runtime.GOOS)
		os.Exit(1)
	}
	if len(candidates) == 0 {
		os.Exit(1)
	}

	var sessions []SessionInfo
	var sessWG sync.WaitGroup
	sessWG.Add(1)
	go func() {
		defer sessWG.Done()
		sessions = ProbeSessionInfos("127.0.0.1", autoPortStart, autoPortEnd, 500*time.Millisecond)
	}()

	results := make([]wireProbeEntry, len(candidates))
	var wg sync.WaitGroup
	for i, dev := range candidates {
		wg.Add(1)
		go func(idx int, d string) {
			defer wg.Done()
			lbl, perr := probeWireLabel(d, 1500*time.Millisecond)
			results[idx] = wireProbeEntry{dev: d, label: lbl, err: perr}
		}(i, dev)
	}
	wg.Wait()
	sessWG.Wait()

	found := 0
	for _, r := range results {
		if r.err == nil && r.label != "" {
			sess := findSessionForDevice(r.dev, r.label, sessions)
			fmt.Println(formatScanLine(r.dev, r.label, sess))
			found++
		} else if r.err != nil && isSerialBusy(r.err) {
			if sess := findSessionForDevice(r.dev, "", sessions); sess != nil {
				fmt.Println(formatScanLine(r.dev, "", sess))
				found++
			} else {
				fmt.Fprintf(os.Stderr, "%s  (busy)\n", formatScanDevice(r.dev))
			}
		}
	}
	if found == 0 {
		os.Exit(1)
	}
	os.Exit(0)
}
