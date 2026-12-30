package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// --- Protocol OpCodes ---
const (
	OpClear    = 0x01
	OpLine     = 0x02
	OpText     = 0x03
	OpSetColor = 0x04
	OpFillRect = 0x05
	OpBitmap   = 0x06
)

// --- Input Structure (JSON) ---
// This matches the JSON sent by your index.html
type InputEvent struct {
	Type       string `json:"type"`
	Key        string `json:"key,omitempty"`
	X          int    `json:"x,omitempty"`
	Y          int    `json:"y,omitempty"`
	Button     int    `json:"button,omitempty"`
	Buttons    int    `json:"buttons,omitempty"`
	HasButtons bool   `json:"has_buttons,omitempty"`
	Ctrl       bool   `json:"ctrl,omitempty"`
	Shift      bool   `json:"shift,omitempty"`
	Alt        bool   `json:"alt,omitempty"`
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

const (
	autoPortStart = 8080
	autoPortEnd   = 8099
)

type WebConsoleConfig struct {
	Bind         string
	Port         int
	ExplicitBind bool
	Session      string
	Ready        chan struct{}
	Key          func(flags uint, s string)
	Move         func(x, y int)
	Down         func(x, y int)
	Up           func(x, y int)
	Mouse        func(ev InputEvent)
}

type SessionInfo struct {
	Tether    bool   `json:"tether"`
	Port      int    `json:"port"`
	Session   string `json:"session"`
	Board     string `json:"board"`
	Version   string `json:"version"`
	BoardID   string `json:"board_id"`
	BoardName string `json:"board_name"`
	Bind      string `json:"bind"`
	Wire      string `json:"wire"`
	Label     string `json:"label"`
	PID       int    `json:"pid"`
}

var (
	webInfoMu     sync.RWMutex
	activeWebBind string
	activeWebPort int
)

func setActiveWebAddr(bind string, port int) {
	webInfoMu.Lock()
	activeWebBind = bind
	activeWebPort = port
	webInfoMu.Unlock()
}

func getActiveWebAddr() (string, int) {
	webInfoMu.RLock()
	defer webInfoMu.RUnlock()
	return activeWebBind, activeWebPort
}

func sessionName(wcc *WebConsoleConfig) string {
	if wcc != nil && wcc.Session != "" {
		return strings.TrimSpace(wcc.Session)
	}
	if SESSION != nil {
		return strings.TrimSpace(*SESSION)
	}
	return ""
}

func listenWebServerRange(bind string, explicit bool, host string, startPort, endPort int) (net.Listener, string, int, error) {
	if !explicit {
		var lastErr error
		for p := startPort; p <= endPort; p++ {
			cand := fmt.Sprintf("%s:%d", host, p)
			ln, err := net.Listen("tcp", cand)
			if err == nil {
				port := p
				if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
					port = tcpAddr.Port
				}
				return ln, cand, port, nil
			}
			lastErr = err
		}
		return nil, "", 0, fmt.Errorf("no free web server port in %s:%d..:%d: %w", host, startPort, endPort, lastErr)
	}
	ln, err := net.Listen("tcp", bind)
	if err != nil {
		return nil, "", 0, err
	}
	port := 0
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		port = tcpAddr.Port
	}
	return ln, bind, port, nil
}

func listenWebServer(bind string, explicit bool) (net.Listener, string, int, error) {
	return listenWebServerRange(bind, explicit || bind != ":8080", "", autoPortStart, autoPortEnd)
}

func computeConsoleTitle(sess string, lf LabelFields) string {
	if tok, ok := validLabelOrSessionValue(sess); ok {
		return tok + " Console"
	}
	if tok, ok := validLabelOrSessionValue(lf.Name); ok {
		return tok + " Console"
	}
	if tok, ok := validLabelOrSessionValue(lf.ID); ok {
		return tok + " Console"
	}
	return "Console"
}

func ensureBoardLabelLoaded() {
	if isBoardLabelQueried() {
		return
	}
	if WIRE == nil || *WIRE == "" || strings.HasPrefix(*WIRE, "exec:") {
		return
	}
	ch := GetChannelToPico()
	if ch == nil && serialRuntimeStarted.Load() {
		deadline := time.Now().Add(400 * time.Millisecond)
		for time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
			if isBoardLabelQueried() {
				return
			}
			if ch = GetChannelToPico(); ch != nil {
				break
			}
		}
	}
	if ch != nil {
		SyncBoardLabelFromPico(ch, 800*time.Millisecond)
	}
}

func serveSession(wcc *WebConsoleConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Tether-Session", "1")
		w.Header().Set("X-Tether-Pid", strconv.Itoa(os.Getpid()))

		ensureBoardLabelLoaded()

		sessTok, sessOK := validLabelOrSessionValue(sessionName(wcc))
		sess := ""
		if sessOK {
			sess = sessTok
		}
		label := getBoardLabel()
		lf := parseLabelFields(label)

		bind, port := getActiveWebAddr()
		if wcc != nil {
			if wcc.Port > 0 {
				port = wcc.Port
			}
			if bind == "" {
				bind = wcc.Bind
			}
		}
		if port <= 0 && r.Host != "" {
			if _, pStr, err := net.SplitHostPort(r.Host); err == nil {
				if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
					port = p
				}
			}
		}

		wantJSON := strings.HasSuffix(r.URL.Path, ".json") || strings.ToLower(r.URL.Query().Get("format")) == "json"
		if wantJSON {
			wireVal := ""
			if WIRE != nil {
				wireVal = *WIRE
			}
			info := SessionInfo{
				Tether:    true,
				Port:      port,
				Session:   sess,
				Board:     lf.Board,
				Version:   lf.Version,
				BoardID:   lf.ID,
				BoardName: lf.Name,
				Bind:      bind,
				Wire:      wireVal,
				Label:     label,
				PID:       os.Getpid(),
			}
			body, err := json.Marshal(info)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Write(append(body, '\n'))
			return
		}

		portField := "."
		if port > 0 {
			portField = strconv.Itoa(port)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "%s %s %s %s %s %s\n",
			portField,
			dotOrValidToken(sess),
			dotOrValidToken(lf.Board),
			dotOrValidToken(lf.Version),
			dotOrValidToken(lf.ID),
			dotOrValidToken(lf.Name),
		)
	}
}

func ProbeSessions(host string, startPort, endPort int, timeout time.Duration) []string {
	if startPort > endPort {
		return nil
	}
	count := endPort - startPort + 1
	results := make([]string, count)
	client := &http.Client{
		Timeout: timeout,
	}
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		port := startPort + i
		wg.Add(1)
		go func(idx, p int) {
			defer wg.Done()
			url := fmt.Sprintf("http://%s:%d/session", host, p)
			resp, err := client.Get(url)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			if resp.Header.Get("X-Tether-Session") == "1" {
				body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
				if err != nil {
					return
				}
				fields := strings.Fields(strings.TrimSpace(string(body)))
				if len(fields) >= 6 {
					results[idx] = fmt.Sprintf("%d %s %s %s %s %s",
						p,
						dotOrValidToken(fields[1]),
						dotOrValidToken(fields[2]),
						dotOrValidToken(fields[3]),
						dotOrValidToken(fields[4]),
						dotOrValidToken(fields[5]),
					)
					return
				}
			}
			if resp.Header.Get("X-Tether-Pid") != "" || resp.Header.Get("X-Tether-Session") == "1" {
				respJ, errJ := client.Get(fmt.Sprintf("http://%s:%d/session.json", host, p))
				if errJ != nil {
					return
				}
				defer respJ.Body.Close()
				if respJ.StatusCode != http.StatusOK {
					return
				}
				bodyJ, errJ := io.ReadAll(io.LimitReader(respJ.Body, 8192))
				if errJ != nil {
					return
				}
				var info SessionInfo
				if json.Unmarshal(bodyJ, &info) == nil && info.Tether {
					lf := parseLabelFields(info.Label)
					results[idx] = fmt.Sprintf("%d %s %s %s %s %s",
						p,
						dotOrValidToken(info.Session),
						dotOrValidToken(lf.Board),
						dotOrValidToken(lf.Version),
						dotOrValidToken(lf.ID),
						dotOrValidToken(lf.Name),
					)
				}
			}
		}(i, port)
	}
	wg.Wait()

	var lines []string
	for _, line := range results {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// ProbeSessionInfos queries /session.json across host:startPort..endPort in
// parallel and returns the SessionInfo for every responding tether server.
func ProbeSessionInfos(host string, startPort, endPort int, timeout time.Duration) []SessionInfo {
	if startPort > endPort {
		return nil
	}
	count := endPort - startPort + 1
	results := make([]*SessionInfo, count)
	client := &http.Client{
		Timeout: timeout,
	}
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		port := startPort + i
		wg.Add(1)
		go func(idx, p int) {
			defer wg.Done()
			url := fmt.Sprintf("http://%s:%d/session.json", host, p)
			resp, err := client.Get(url)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
			if err != nil {
				return
			}
			var info SessionInfo
			if json.Unmarshal(body, &info) != nil || !info.Tether {
				return
			}
			if info.Port <= 0 {
				info.Port = p
			}
			results[idx] = &info
		}(i, port)
	}
	wg.Wait()

	var infos []SessionInfo
	for _, info := range results {
		if info != nil {
			infos = append(infos, *info)
		}
	}
	return infos
}

func RunJustListSessions() {
	lines := ProbeSessions("127.0.0.1", autoPortStart, autoPortEnd, 1500*time.Millisecond)
	for _, line := range lines {
		fmt.Println(line)
	}
}

func newWebMux(wcc *WebConsoleConfig) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", serveHome(wcc))
	mux.HandleFunc("/ws", handleWebSocket(wcc))
	mux.HandleFunc("/session", serveSession(wcc))
	mux.HandleFunc("/session.json", serveSession(wcc))
	mux.HandleFunc("/ram", serveRam)
	mux.HandleFunc("/ram.bin", serveRam)
	mux.HandleFunc("/ram.hex", serveRam)
	mux.HandleFunc("/screen.txt", serveScreenText)
	mux.HandleFunc("/pico_rpc", servePicoRpc)
	mux.HandleFunc("/pico_rpc/", servePicoRpc)
	return mux
}

func WebServer(wcc *WebConsoleConfig) {
	ln, actualBind, port, err := listenWebServer(wcc.Bind, wcc.ExplicitBind)
	if err != nil {
		if wcc.Ready != nil {
			close(wcc.Ready)
		}
		log.Fatal(err)
	}
	wcc.Port = port
	setActiveWebAddr(actualBind, port)
	mux := newWebMux(wcc)

	sess := sessionName(wcc)
	urlHint := ""
	if port > 0 {
		urlHint = fmt.Sprintf(" (http://localhost:%d/", port)
		if sess != "" {
			urlHint += fmt.Sprintf(", session=%q", sess)
		}
		urlHint += ")"
	} else if sess != "" {
		urlHint = fmt.Sprintf(" (session=%q)", sess)
	}
	fmt.Printf("Internal web server started at %q%s\n", actualBind, urlHint)
	if wcc.Ready != nil {
		close(wcc.Ready)
	}
	log.Fatal(http.Serve(ln, mux))
}

func parseUintParam(s string) (uint, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		v, err := strconv.ParseUint(s[2:], 16, 64)
		return uint(v), err == nil
	}
	if strings.HasPrefix(s, "$") {
		v, err := strconv.ParseUint(s[1:], 16, 64)
		return uint(v), err == nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err == nil {
		return uint(v), true
	}
	v, err = strconv.ParseUint(s, 16, 64)
	return uint(v), err == nil
}

func vdgChar(b byte) byte {
	if (b & 0x80) == 0 {
		ch := b & 0x3F
		if ch < 32 {
			return '@' + ch
		} else {
			return ' ' + (ch - 32)
		}
	}
	return '.'
}

func asciiChar(b byte) byte {
	if b >= 32 && b <= 126 {
		return b
	}
	return '.'
}

func serveScreenText(w http.ResponseWriter, r *http.Request) {
	if the_ram == nil {
		http.Error(w, "RAM not initialized", http.StatusServiceUnavailable)
		return
	}
	raw := the_ram.GetTrackRam()
	if len(raw) < 0x0600 {
		http.Error(w, "RAM too small", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	var sb strings.Builder
	for row := 0; row < 16; row++ {
		for col := 0; col < 32; col++ {
			sb.WriteByte(vdgChar(the_ram.Peek1(0x0400 + uint(row*32+col))))
		}
		sb.WriteByte('\n')
	}
	_, _ = io.WriteString(w, sb.String())
}

func serveRam(w http.ResponseWriter, r *http.Request) {
	if the_ram == nil {
		http.Error(w, "RAM not initialized", http.StatusServiceUnavailable)
		return
	}
	raw := the_ram.GetTrackRam()
	if raw == nil {
		http.Error(w, "RAM not available", http.StatusServiceUnavailable)
		return
	}

	q := r.URL.Query()
	addrStr := q.Get("addr")
	if addrStr == "" {
		addrStr = q.Get("offset")
	}
	lenStr := q.Get("len")
	if lenStr == "" {
		lenStr = q.Get("size")
	}
	if lenStr == "" {
		lenStr = q.Get("length")
	}
	format := strings.ToLower(q.Get("format"))
	if format == "" {
		if strings.HasSuffix(r.URL.Path, ".bin") {
			format = "bin"
		} else if strings.HasSuffix(r.URL.Path, ".hex") {
			format = "hex"
		}
	}

	isPhys := q.Get("phys") != "" || q.Get("raw") != ""
	_, isCoco3 := the_ram.(*Coco3Ram)
	if (q.Get("live") == "1" || q.Get("sync") == "1") && currentChannelToPico != nil && isCoco3 {
		refreshVideoStateFromPico(currentChannelToPico, false)
		raw = the_ram.GetTrackRam()
	}

	start := uint(0)
	if addrStr != "" {
		if val, ok := parseUintParam(addrStr); ok {
			if !isPhys && isCoco3 && val <= 0xFFFF {
				start = the_ram.Physical(val)
			} else if val < uint(len(raw)) {
				start = val
			}
		}
	} else if isCoco3 && !isPhys {
		// In CoCo 3, default to active 64K RAM base (0x10000) rather than unused physical 0
		start = the_ram.Physical(0)
	}

	length := uint(len(raw)) - start
	if isCoco3 && !isPhys && addrStr == "" && length > 0x10000 {
		length = 0x10000 // default to 64K for CoCo 3 active space
	}
	if val, ok := parseUintParam(lenStr); ok && val > 0 {
		if start+val <= uint(len(raw)) {
			length = val
		}
	}

	// On-demand live sync from Pico if requested
	if (q.Get("live") == "1" || q.Get("sync") == "1") && currentChannelToPico != nil {
		syncLen := length
		if syncLen > 8192 {
			syncLen = 8192
		}
		var data []byte
		var err error
		if isCoco3 {
			data, err = fetchGuestRamRange(currentChannelToPico, int(start), int(syncLen))
		} else {
			data, err = fetchRamRange(currentChannelToPico, int(start), int(syncLen))
		}
		if err == nil && len(data) > 0 {
			if c3, ok := the_ram.(*Coco3Ram); ok {
				copyCoco3RamPreservingIo(c3, raw, start, data)
			} else {
				copy(raw[start:], data)
			}
		}
	}

	data := raw[start : start+length]

	switch format {
	case "bin", "binary", "raw":
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)

	case "hex":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(hex.EncodeToString(data) + "\n"))

	default:
		// Default: text/plain hexdump with dual ASCII + VDG character views
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		var buf bytes.Buffer
		for i := 0; i < len(data); i += 16 {
			chunkLen := 16
			if i+chunkLen > len(data) {
				chunkLen = len(data) - i
			}
			curAddr := start + uint(i)
			fmt.Fprintf(&buf, "%08x  ", curAddr)

			// 16 hex bytes in two groups of 8
			for j := 0; j < 16; j++ {
				if j < chunkLen {
					fmt.Fprintf(&buf, "%02x ", data[i+j])
				} else {
					buf.WriteString("   ")
				}
				if j == 7 {
					buf.WriteByte(' ')
				}
			}

			// Column 1: Standard ASCII
			buf.WriteString(" |")
			for j := 0; j < chunkLen; j++ {
				buf.WriteByte(asciiChar(data[i+j]))
			}
			for j := chunkLen; j < 16; j++ {
				buf.WriteByte(' ')
			}
			buf.WriteString("|")

			// Column 2: VDG 64-char Text
			buf.WriteString(" |")
			for j := 0; j < chunkLen; j++ {
				buf.WriteByte(vdgChar(data[i+j]))
			}
			for j := chunkLen; j < 16; j++ {
				buf.WriteByte(' ')
			}
			buf.WriteString("|\n")
		}
		w.Write(buf.Bytes())
	}
}
func serveHome(wcc *WebConsoleConfig) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		ensureBoardLabelLoaded()
		title := computeConsoleTitle(sessionName(wcc), parseLabelFields(getBoardLabel()))
		pageHTML := strings.Replace(webHTML, "<title>Console</title>", "<title>"+html.EscapeString(title)+"</title>", 1)
		http.ServeContent(w, r, "index.html", StartupTime, strings.NewReader(pageHTML))
	}
}

func handleWebSocket(wcc *WebConsoleConfig) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		// Upgrade the HTTP connection to a WebSocket
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println("Upgrade error:", err)
			return
		}
		defer conn.Close()

		// Mutex is required because we might write to the socket from multiple places
		// (though in this simple example we only write from the main loop)
		var mu sync.Mutex

		// ---------------------------------------------------------
		// CHANNEL 1: INPUT LOOP (Client -> Server)
		// ---------------------------------------------------------
		// We run this in a separate goroutine so it doesn't block the graphics loop.
		go func() {
			for {
				var input InputEvent
				err := conn.ReadJSON(&input)
				if err != nil {
					break
				}

				// LOGIC UPDATE: Handle modifiers and Mouse Moves
				if input.Type == "keydown" {
					// Build a string like "CTRL+ALT+A"
					prefix := ""
					flags := uint(0)
					if input.Ctrl {
						prefix += "CTRL+"
						flags |= 2
					}
					if input.Alt {
						prefix += "ALT+"
						flags |= 4
					}
					if input.Shift {
						prefix += "SHIFT+"
						flags |= 1
					}

					fmt.Printf("KEY: %s%s\n", prefix, input.Key)
					wcc.Key(flags, input.Key)

				} else if input.Type == "mousemove" {
					if wcc.Mouse != nil {
						wcc.Mouse(input)
					} else if wcc.Move != nil {
						wcc.Move(input.X, input.Y)
					}

				} else if input.Type == "mousedown" {
					if wcc.Mouse != nil {
						wcc.Mouse(input)
					} else if wcc.Down != nil {
						wcc.Down(input.X, input.Y)
					}

				} else if input.Type == "mouseup" {
					if wcc.Mouse != nil {
						wcc.Mouse(input)
					} else if wcc.Up != nil {
						wcc.Up(input.X, input.Y)
					}
				}
			}
		}()

		// ---------------------------------------------------------
		// CHANNEL 2: OUTPUT LOOP (Server -> Client)
		// ---------------------------------------------------------
		// This ticker drives the web mirror frame rate (~13 FPS, 77 ms).
		// Coprime to 100 ms (10 Hz) so single-buffered XOR games don't phase-lock blank.
		ticker := time.NewTicker(77 * time.Millisecond)
		defer ticker.Stop()

		for range ticker.C {
			// Prepare the Binary Buffer
			buf := new(bytes.Buffer)

			// 1. Draw Status Strip (Bottom Area y=400..499 on 640x500 canvas)
			buf.WriteByte(OpSetColor)
			buf.Write([]byte{36, 40, 36})

			buf.WriteByte(OpFillRect)
			binary.Write(buf, binary.LittleEndian, uint16(0))   // X
			binary.Write(buf, binary.LittleEndian, uint16(400)) // Y (Start below screen)
			binary.Write(buf, binary.LittleEndian, uint16(640)) // W
			binary.Write(buf, binary.LittleEndian, uint16(100)) // H

			// 2. Clear Screen Surround (Top Area y=0..399 on 640x500 canvas)
			buf.WriteByte(OpSetColor)
			buf.Write([]byte{0, 0, 0}) // Black

			buf.WriteByte(OpFillRect)
			binary.Write(buf, binary.LittleEndian, uint16(0))
			binary.Write(buf, binary.LittleEndian, uint16(0))
			binary.Write(buf, binary.LittleEndian, uint16(640))
			binary.Write(buf, binary.LittleEndian, uint16(400))

			// 3. Draw Active VDG / GIME Framebuffer
			pixelData := GetScreenForWebsocket()
			if pixelData != nil {
				buf.Write(pixelData)
			}

			// 4. Draw Live Video Mode Status Line
			statusText := Coco2StatusLine()
			if len(statusText) > 54 {
				statusText = statusText[:54]
			}
			if len(statusText) > 0 {
				buf.WriteByte(OpSetColor)
				buf.Write([]byte{160, 230, 160})
				buf.WriteByte(OpText)
				binary.Write(buf, binary.LittleEndian, uint16(20))
				binary.Write(buf, binary.LittleEndian, uint16(444))
				buf.WriteByte(byte(len(statusText)))
				buf.WriteString(statusText)

				hint := "Esc:BREAK  F1/Home:CLEAR  Shift+0:Case"
				if isCoco3KeyboardMode() {
					hint = "Esc:BREAK  Home:CLEAR  F1/F2:F-Keys  CapsLock:Case"
				}
				buf.WriteByte(OpSetColor)
				buf.Write([]byte{160, 165, 160})
				buf.WriteByte(OpText)
				binary.Write(buf, binary.LittleEndian, uint16(20))
				binary.Write(buf, binary.LittleEndian, uint16(480))
				buf.WriteByte(byte(len(hint)))
				buf.WriteString(hint)
			}

			/*
				patchW, patchH := 32, 32
				buf.WriteByte(OpBitmap)
				binary.Write(buf, binary.LittleEndian, uint16(boxX))
				binary.Write(buf, binary.LittleEndian, uint16(boxY))
				binary.Write(buf, binary.LittleEndian, uint16(patchW))
				binary.Write(buf, binary.LittleEndian, uint16(patchH))

				// Create random noise for pixel data
				pixelData := make([]byte, patchW*patchH*3)
				for i := 0; i < len(pixelData); i++ {
					pixelData[i] = uint8(rand.Intn(255))
				}
				buf.Write(pixelData)
			*/

			// Send the batch
			mu.Lock()
			err := conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())
			mu.Unlock()

			if err != nil {
				log.Println("Write error:", err)
				break
			}
		}
	}
}

// CoCo 3 virtual key codes matching firmware/lib/core/keyboard_injector.h:
const (
	VK_COCO3_F1          byte = 134
	VK_COCO3_F2          byte = 135
	VK_COCO3_SHIFT_F1    byte = 136
	VK_COCO3_SHIFT_F2    byte = 137
	VK_COCO3_CTRL_F1     byte = 138
	VK_COCO3_CTRL_F2     byte = 139
	VK_COCO3_ALT_F1      byte = 140
	VK_COCO3_ALT_F2      byte = 141
	VK_COCO3_SHIFT_CLEAR byte = 142
	VK_COCO3_CTRL_CLEAR  byte = 143
	VK_COCO3_CTRL_BREAK  byte = 144
	VK_COCO3_CTRL_UP     byte = 145
	VK_COCO3_CTRL_DOWN   byte = 146
	VK_COCO3_CTRL_LEFT   byte = 147
	VK_COCO3_CTRL_RIGHT  byte = 148
	VK_COCO3_CAPSLOCK    byte = 149
	VK_COCO3_CTRL_0      byte = 150
	VK_COCO3_CTRL_L      byte = 151
)

func isCoco3KeyboardMode() bool {
	if _, ok := the_ram.(*Coco3Ram); ok {
		return true
	}
	return COCO3 != nil && *COCO3
}

func KeystrokeValue(flags uint, s string) byte {
	coco3 := isCoco3KeyboardMode()
	hasShift := (flags & 1) != 0
	hasCtrl := (flags & 2) != 0
	hasAlt := (flags & 4) != 0

	if len(s) == 1 {
		ch := s[0]
		if hasCtrl {
			switch {
			case ch == 'l' || ch == 'L':
				if coco3 {
					return VK_COCO3_CTRL_L // distinct from 12 = CLEAR
				}
				return 12
			case ch >= 'a' && ch <= 'z':
				return ch - 'a' + 1
			case ch >= 'A' && ch <= 'Z':
				return ch - 'A' + 1
			case ch == '[' && coco3:
				return VK_COCO3_CTRL_BREAK // ASCII 0x1B ESC in CoCo 3 VTIO
			case ch == '\\':
				return 0x1C
			case ch == ']':
				return 0x1D
			case ch == '^' || ch == '6':
				return 0x1E
			case ch == '_':
				return 0x1F
			case ch == '0' && coco3:
				return VK_COCO3_CTRL_0
			}
		}
		if coco3 && hasAlt && ch >= 0x20 && ch <= 0x7E {
			return 0x80 | ch
		}
		return ch
	}

	switch s {
	case "Enter":
		return '\n'
	case "Backspace":
		return 8
	case "Tab":
		return 9
	case "Escape":
		if coco3 && hasCtrl {
			return VK_COCO3_CTRL_BREAK // Ctrl+BREAK = 0x1B ESC in CoCo 3 VTIO
		}
		if hasShift {
			return 127 // Shift+Break
		}
		return 27 // CoCo Break
	case "Delete":
		return 127 // CoCo Shift+Break
	case "Home", "Clear", "F12":
		if coco3 && hasCtrl {
			return VK_COCO3_CTRL_CLEAR
		}
		if coco3 && hasShift {
			return VK_COCO3_SHIFT_CLEAR
		}
		return 12 // CoCo Clear
	case "F1":
		if !coco3 {
			return 12 // CoCo 2 alias: F1 = CLEAR
		}
		if hasAlt {
			return VK_COCO3_ALT_F1
		}
		if hasCtrl {
			return VK_COCO3_CTRL_F1
		}
		if hasShift {
			return VK_COCO3_SHIFT_F1
		}
		return VK_COCO3_F1
	case "F2":
		if !coco3 {
			return 0
		}
		if hasAlt {
			return VK_COCO3_ALT_F2
		}
		if hasCtrl {
			return VK_COCO3_CTRL_F2
		}
		if hasShift {
			return VK_COCO3_SHIFT_F2
		}
		return VK_COCO3_F2
	case "F3":
		if coco3 {
			return VK_COCO3_SHIFT_F1
		}
		return 0
	case "F4":
		if coco3 {
			return VK_COCO3_SHIFT_F2
		}
		return 0
	case "F5":
		if coco3 {
			return VK_COCO3_CTRL_F1
		}
		return 0
	case "F6":
		if coco3 {
			return VK_COCO3_CTRL_F2
		}
		return 0
	case "ArrowUp":
		if coco3 && hasCtrl {
			return VK_COCO3_CTRL_UP
		}
		if hasShift {
			return 132
		}
		return 128
	case "ArrowDown":
		if coco3 && hasCtrl {
			return VK_COCO3_CTRL_DOWN
		}
		if hasShift {
			return 133
		}
		return 129
	case "ArrowLeft":
		if coco3 && hasCtrl {
			return VK_COCO3_CTRL_LEFT
		}
		if coco3 && !hasShift {
			return 8 // Unshifted CoCo 3 Left arrow (130 is Shift+Left = $18 in VTIO)
		}
		return 130
	case "ArrowRight":
		if coco3 && hasCtrl {
			return VK_COCO3_CTRL_RIGHT
		}
		if coco3 && !hasShift {
			return 9 // Unshifted CoCo 3 Right arrow (131 is Shift+Right = $19 in VTIO)
		}
		return 131
	case "PageUp":
		return 132
	case "PageDown":
		return 133
	case "CapsLock":
		if coco3 {
			if hasShift {
				return VK_COCO3_CAPSLOCK // Shift+0 toggles CoCo BASIC case lock
			}
			return VK_COCO3_CTRL_0 // Ctrl+0 toggles CoCo 3 OS-9 VTIO CapsLock (Shift+0 types '0' in VTIO!)
		}
		return 0
	case "Shift", "Control", "Alt", "Meta":
		return 0
	default:
		log.Printf("KV?  [[[%x,%q]]]  ", flags, s)
		return 0
	}
}

var StartupTime = time.Now()

var webHTML = strings.ReplaceAll(CONTENT, `"""`, "`")

const CONTENT = `
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>Console</title>
    <style>
        body { background-color: #222; color: #fff; font-family: monospace; display: flex; flex-direction: column; align-items: center; padding-top: 30px; }
        canvas { 
            background: #000; 
            width: 640px;
            height: 500px;
            max-width: 95vw;
            image-rendering: pixelated; /* Essential for retro look */
            box-shadow: 0 0 20px rgba(0,0,0,0.5);
            /* (NOT YET) cursor: none; */ /* (NOT YET) Hide standard cursor for immersion */
        }
        #status { color: #888; margin-top: 10px; font-size: 0.9em; }
        #legend { color: #aaa; margin-top: 6px; font-size: 0.85em; }
    </style>
</head>
<body>
    <canvas id="screen" width="640" height="500"></canvas>
    <div id="status">Connecting...</div>
    <div id="legend">CoCo 2 Keys: lowercase &rarr; BASIC UPPERCASE &nbsp;|&nbsp; Esc &rarr; BREAK &nbsp;|&nbsp; F1 / Home &rarr; CLEAR &nbsp;|&nbsp; Shift+0 &rarr; Case Lock</div>

    <script>
        const canvas = document.getElementById('screen');
        const ctx = canvas.getContext('2d', { alpha: false }); 
        const statusDiv = document.getElementById('status');
        
        let socket = null;
        let reconnectTimer = null;
        const canAutoReconnect = (window.location.hostname === "localhost" || window.location.hostname === "127.0.0.1");

        function isValidToken(s) {
            return typeof s === "string" && s !== "." && /^[!-~]+$/.test(s);
        }
        function chooseTitle(sess, name, id) {
            if (isValidToken(sess)) return sess + " Console";
            if (isValidToken(name)) return name + " Console";
            if (isValidToken(id)) return id + " Console";
            return "Console";
        }
        let sessionTag = "";
        function updateOnlineStatus() {
            if (socket && socket.readyState === WebSocket.OPEN) {
                statusDiv.innerText = sessionTag ? ("System Online [" + sessionTag + "]") : "System Online";
                statusDiv.style.color = "#0f0";
            }
        }
        function refreshSession() {
            fetch("/session", { cache: "no-store" })
                .then((resp) => resp.ok ? resp.text() : "")
                .then((txt) => {
                    const parts = txt.trim().split(/\s+/);
                    if (parts.length >= 6) {
                        document.title = chooseTitle(parts[1], parts[5], parts[4]);
                        const tags = parts.slice(1, 6).filter(isValidToken);
                        sessionTag = tags.join(" ");
                    } else {
                        sessionTag = "";
                    }
                    updateOnlineStatus();
                })
                .catch(() => {});
        }

        // --- PART 1: INCOMING GRAPHICS (Binary) ---
        function handleMessage(event) {
            const buffer = event.data;
            const view = new DataView(buffer);
            let offset = 0;

            while (offset < buffer.byteLength) {
                const opCode = view.getUint8(offset++);

                switch (opCode) {
                    case 0x01: // CLEAR
                        ctx.clearRect(0, 0, canvas.width, canvas.height);
                        break;

                    case 0x02: // LINE
                        const lx1 = view.getUint16(offset, true); offset += 2;
                        const ly1 = view.getUint16(offset, true); offset += 2;
                        const lx2 = view.getUint16(offset, true); offset += 2;
                        const ly2 = view.getUint16(offset, true); offset += 2;
                        ctx.beginPath();
                        ctx.moveTo(lx1, ly1);
                        ctx.lineTo(lx2, ly2);
                        ctx.stroke();
                        break;

                    case 0x03: // TEXT
                        const tx = view.getUint16(offset, true); offset += 2;
                        const ty = view.getUint16(offset, true); offset += 2;
                        const len = view.getUint8(offset++);
                        const textBytes = new Uint8Array(buffer, offset, len);
                        const text = new TextDecoder().decode(textBytes);
                        offset += len;
                        ctx.font = "20px monospace";
                        ctx.fillText(text, tx, ty);
                        break;

                    case 0x04: // SET COLOR
                        const r = view.getUint8(offset++);
                        const g = view.getUint8(offset++);
                        const b = view.getUint8(offset++);
                        const colorString = """rgb(${r},${g},${b})""";
                        ctx.fillStyle = colorString;
                        ctx.strokeStyle = colorString;
                        break;

                    case 0x05: // FILL RECT
                        const rx = view.getUint16(offset, true); offset += 2;
                        const ry = view.getUint16(offset, true); offset += 2;
                        const rw = view.getUint16(offset, true); offset += 2;
                        const rh = view.getUint16(offset, true); offset += 2;
                        ctx.fillRect(rx, ry, rw, rh);
                        break;

                    case 0x06: { // BITMAP PATCH
                        const bx = view.getUint16(offset, true); offset += 2;
                        const by = view.getUint16(offset, true); offset += 2;
                        const bw = view.getUint16(offset, true); offset += 2;
                        const bh = view.getUint16(offset, true); offset += 2;

                        if (offset + bw * bh * 3 > buffer.byteLength) {
                            console.warn("Truncated bitmap patch received, ignoring");
                            offset = buffer.byteLength;
                            break;
                        }

                        const scaleX = (bw > 320) ? 1 : 2;
                        const scaleY = (bh > 250) ? 1 : 2;
                        const outW = bw * scaleX;
                        const outH = bh * scaleY;
                        const imgData = ctx.createImageData(outW, outH);
                        const d = imgData.data;
                        const rowBytes = outW * 4;

                        for (let y = 0; y < bh; y++) {
                            let dst = (y * scaleY) * rowBytes;
                            if (scaleX === 1) {
                                for (let x = 0; x < bw; x++) {
                                    d[dst]     = view.getUint8(offset++);
                                    d[dst + 1] = view.getUint8(offset++);
                                    d[dst + 2] = view.getUint8(offset++);
                                    d[dst + 3] = 255;
                                    dst += 4;
                                }
                            } else {
                                for (let x = 0; x < bw; x++) {
                                    const r = view.getUint8(offset++);
                                    const g = view.getUint8(offset++);
                                    const b = view.getUint8(offset++);
                                    d[dst]     = r;
                                    d[dst + 1] = g;
                                    d[dst + 2] = b;
                                    d[dst + 3] = 255;
                                    d[dst + 4] = r;
                                    d[dst + 5] = g;
                                    d[dst + 6] = b;
                                    d[dst + 7] = 255;
                                    dst += 8;
                                }
                            }
                            if (scaleY === 2) {
                                const rowStart = (y * 2) * rowBytes;
                                d.copyWithin(rowStart + rowBytes, rowStart, rowStart + rowBytes);
                            }
                        }
                        ctx.putImageData(imgData, bx * scaleX, by * scaleY);
                        break;
                    }
                        
                    default:
                        // Sync lost or unknown command
                        offset = buffer.byteLength; 
                }
            }
        }

        function scheduleReconnect() {
            if (!canAutoReconnect || reconnectTimer !== null) return;
            reconnectTimer = setTimeout(() => {
                reconnectTimer = null;
                connectWebSocket();
            }, 1000);
        }

        function connectWebSocket() {
            if (reconnectTimer !== null) {
                clearTimeout(reconnectTimer);
                reconnectTimer = null;
            }
            const proto = (window.location.protocol === "https:") ? "wss://" : "ws://";
            const ws = new WebSocket(proto + window.location.host + "/ws");
            ws.binaryType = "arraybuffer";
            socket = ws;

            ws.onopen = () => {
                if (ws !== socket) return;
                updateOnlineStatus();
                refreshSession();
            };

            ws.onmessage = handleMessage;

            ws.onerror = () => {
                if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) {
                    ws.close();
                }
            };

            ws.onclose = () => {
                if (ws !== socket) return;
                if (canAutoReconnect) {
                    statusDiv.innerText = "Connection Lost — Reconnecting...";
                    statusDiv.style.color = "#f90";
                    scheduleReconnect();
                } else {
                    statusDiv.innerText = "Connection Lost";
                    statusDiv.style.color = "#f00";
                }
            };
        }

        connectWebSocket();

        // --- PART 2: OUTGOING INPUTS (JSON) ---

        // 1. Keyboard Events
        window.addEventListener('keydown', (e) => {
            if (socket && socket.readyState === WebSocket.OPEN) {
                if (e.ctrlKey && (e.key === 'r' || e.key === 'R' || e.key === 'l' || e.key === 'L' || e.key === 'w' || e.key === 'W')) {
                    return; // Allow standard browser reload/location shortcuts
                }
                // Prevent default for CoCo control/function keys, arrows, space, Alt combos, Backspace, Tab
                if (e.altKey ||
                    ["Space","ArrowUp","ArrowDown","ArrowLeft","ArrowRight","Backspace","Tab","Escape","F1","F2","F3","F4","F5","F6","F12","Home","PageUp","PageDown","Delete"].indexOf(e.code) > -1 ||
                    ["Escape","F1","F2","F3","F4","F5","F6","F12","Home","Backspace","Tab"].indexOf(e.key) > -1) {
                    e.preventDefault();
                }

                // SEND MODIFIERS along with the key
                socket.send(JSON.stringify({
                    type: "keydown",
                    key: e.key,
                    ctrl: e.ctrlKey,   // true if Ctrl is held
                    shift: e.shiftKey, // true if Shift is held
                    alt: e.altKey      // true if Alt is held
                }));
            }
        });

        // 2. Mouse Movement & Buttons (CoCo Joystick + Button 1 / Button 2)
        function canvasCoords(e) {
            const rect = canvas.getBoundingClientRect();
            const sx = rect.width > 0 ? (canvas.width / rect.width) : 1;
            const sy = rect.height > 0 ? (canvas.height / rect.height) : 1;
            return {
                x: Math.floor((e.clientX - rect.left) * sx),
                y: Math.floor((e.clientY - rect.top) * sy)
            };
        }
        function sendMouse(type, e) {
            if (socket && socket.readyState === WebSocket.OPEN) {
                const pt = canvasCoords(e);
                socket.send(JSON.stringify({
                    type: type,
                    x: pt.x,
                    y: pt.y,
                    button: e.button || 0,
                    buttons: (typeof e.buttons === "number") ? e.buttons : 0,
                    has_buttons: (typeof e.buttons === "number")
                }));
            }
        }
        canvas.addEventListener('contextmenu', (e) => {
            e.preventDefault();
        });
        canvas.addEventListener('mousemove', (e) => {
            sendMouse("mousemove", e);
        });
        canvas.addEventListener('mousedown', (e) => {
            if (e.button === 0 || e.button === 2) {
                e.preventDefault();
            }
            sendMouse("mousedown", e);
        });
        window.addEventListener('mouseup', (e) => {
            sendMouse("mouseup", e);
        });

    </script>
</body>
</html>
`

func servePicoRpc(w http.ResponseWriter, r *http.Request) {
	channelToPico := GetChannelToPico()
	if channelToPico == nil {
		http.Error(w, "Pico serial connection not active", http.StatusServiceUnavailable)
		return
	}

	r.ParseForm()
	method := r.FormValue("method")
	if method == "" {
		method = r.FormValue("cmd")
	}
	if method == "" {
		trimmed := strings.TrimPrefix(r.URL.Path, "/pico_rpc")
		trimmed = strings.TrimPrefix(trimmed, "/")
		if trimmed != "" {
			method = trimmed
		}
	}
	if method == "" {
		http.Error(w, "Missing 'method' or 'cmd' parameter (allowed: ping, restart, inject, type, get-text, get-ram, exit)", http.StatusBadRequest)
		return
	}

	switch method {
	case "ping":
		valStr := r.FormValue("value")
		val := uint32(42)
		if valStr != "" {
			if v, err := strconv.ParseUint(valStr, 10, 32); err == nil {
				val = uint32(v)
			}
		}
		payload := make([]byte, 4)
		binary.LittleEndian.PutUint32(payload, val)
		resp, err := PicoRpcCall(channelToPico, "ping", payload, 5*time.Second)
		if err != nil {
			http.Error(w, fmt.Sprintf("Ping failed: %v", err), http.StatusGatewayTimeout)
			return
		}
		if resp.Status != 0 {
			http.Error(w, fmt.Sprintf("Ping error: status=%d message=%s", resp.Status, resp.Message), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "OK (value=%d)\n", val)

	case "restart":
		modeStr := r.FormValue("mode")
		if modeStr == "" {
			modeStr = r.FormValue("bootmode")
		}
		bootMode := uint32(0)
		if modeStr != "" {
			if v, err := strconv.ParseUint(modeStr, 10, 32); err == nil {
				bootMode = uint32(v)
			}
		}
		payload := make([]byte, 4)
		binary.BigEndian.PutUint32(payload, bootMode)
		resp, err := PicoRpcCall(channelToPico, "restart", payload, 5*time.Second)
		if err != nil {
			http.Error(w, fmt.Sprintf("Restart failed: %v", err), http.StatusGatewayTimeout)
			return
		}
		if resp.Status != 0 {
			http.Error(w, fmt.Sprintf("Restart error: status=%d message=%s", resp.Status, resp.Message), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "OK (restarted into mode %d)\n", bootMode)

	case "inject":
		cmdStr := r.FormValue("cmd")
		if cmdStr == "" {
			cmdStr = r.FormValue("tcl")
		}
		if cmdStr == "" && r.Body != nil {
			bodyBytes, _ := io.ReadAll(r.Body)
			cmdStr = string(bodyBytes)
		}
		cmdStr = strings.TrimSpace(cmdStr)
		if cmdStr == "" {
			http.Error(w, "Missing Tcl command to inject", http.StatusBadRequest)
			return
		}
		resp, err := PicoRpcCall(channelToPico, "inject", []byte(cmdStr), 60*time.Second)
		if err != nil {
			http.Error(w, fmt.Sprintf("Inject failed: %v", err), http.StatusGatewayTimeout)
			return
		}
		if resp.Status != 0 {
			http.Error(w, fmt.Sprintf("Inject error (status %d): %s", resp.Status, string(resp.Data)), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Write(resp.Data)
		if len(resp.Data) == 0 || resp.Data[len(resp.Data)-1] != '\n' {
			w.Write([]byte("\n"))
		}

	case "type":
		text := r.FormValue("text")
		if text == "" {
			text = r.FormValue("data")
		}
		if text == "" && r.Body != nil {
			bodyBytes, _ := io.ReadAll(r.Body)
			text = string(bodyBytes)
		}
		if text == "" {
			http.Error(w, "Missing text to type", http.StatusBadRequest)
			return
		}
		cps := 5.0
		if cpsStr := r.FormValue("cps"); cpsStr != "" {
			if v, err := strconv.ParseFloat(cpsStr, 64); err == nil && v > 0 {
				cps = v
			}
		}
		downTicks, upTicks := CpsToTicks(cps)
		unescaped := strings.ReplaceAll(text, `\r`, "\r")
		unescaped = strings.ReplaceAll(unescaped, `\n`, "\n")
		unescaped = strings.ReplaceAll(unescaped, `\t`, "\t")
		req := RpcRequest{
			Method: "type",
			Data:   []byte(unescaped),
			Length: downTicks,
			Flags:  upTicks,
		}
		resp, err := PicoRpcCallReq(channelToPico, req, 60*time.Second)
		if err != nil {
			http.Error(w, fmt.Sprintf("Type failed: %v", err), http.StatusGatewayTimeout)
			return
		}
		if resp.Status != 0 {
			http.Error(w, fmt.Sprintf("Type error: status=%d message=%s", resp.Status, resp.Message), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "OK (queued %d chars at %.2f cps, %d down / %d up ticks)\n", len(unescaped), cps, downTicks, upTicks)

	case "key", "keys":
		text := r.FormValue("text")
		if text == "" {
			text = r.FormValue("data")
		}
		if text == "" && r.Body != nil {
			bodyBytes, _ := io.ReadAll(r.Body)
			text = string(bodyBytes)
		}
		unescaped := strings.ReplaceAll(text, `\r`, "\r")
		unescaped = strings.ReplaceAll(unescaped, `\n`, "\n")
		unescaped = strings.ReplaceAll(unescaped, `\t`, "\t")
		cps := 0.0
		if cpsStr := r.FormValue("cps"); cpsStr != "" {
			if v, err := strconv.ParseFloat(cpsStr, 64); err == nil && v > 0 {
				cps = v
			}
		}
		delay := 20 * time.Millisecond
		if cps > 0 {
			delay = time.Duration(float64(time.Second) / cps)
		}
		for _, b := range []byte(unescaped) {
			WriteBytes(channelToPico, b)
			time.Sleep(delay)
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "OK (sent %d keys)\n", len(unescaped))

	case "get-text":
		addr := 0x0400
		width := 32
		height := 16
		if aStr := r.FormValue("addr"); aStr != "" {
			if a, ok := parseUintParam(aStr); ok {
				addr = int(a)
			}
		}
		if wStr := r.FormValue("width"); wStr != "" {
			if v, err := strconv.Atoi(wStr); err == nil && v > 0 {
				width = v
			}
		}
		if hStr := r.FormValue("height"); hStr != "" {
			if v, err := strconv.Atoi(hStr); err == nil && v > 0 {
				height = v
			}
		}
		data, err := fetchRamRange(channelToPico, addr, width*height)
		if err != nil {
			http.Error(w, fmt.Sprintf("Get-text failed: %v", err), http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		for row := 0; row < height; row++ {
			start := row * width
			end := start + width
			var line strings.Builder
			for i := start; i < end; i++ {
				if i < len(data) {
					line.WriteByte(decodeVdgByte(data[i]))
				} else {
					line.WriteByte(' ')
				}
			}
			fmt.Fprintln(w, line.String())
		}

	case "get-ram":
		addr := 0
		size := 65536
		if aStr := r.FormValue("addr"); aStr != "" {
			if a, ok := parseUintParam(aStr); ok {
				addr = int(a)
			}
		}
		if sStr := r.FormValue("size"); sStr != "" {
			if s, ok := parseUintParam(sStr); ok {
				size = int(s)
			}
		}
		data, err := fetchRamRange(channelToPico, addr, size)
		if err != nil {
			http.Error(w, fmt.Sprintf("Get-ram failed: %v", err), http.StatusGatewayTimeout)
			return
		}
		if r.FormValue("format") == "hex" {
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte(hex.Dump(data)))
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(data)
		}

	case "exit", "shutdown", "kill":
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintln(w, "OK (tether shutting down)")
		go func() {
			time.Sleep(100 * time.Millisecond)
			os.Exit(0)
		}()

	default:
		dataStr := r.FormValue("data")
		var payload []byte
		if dataStr != "" {
			payload = []byte(dataStr)
		} else if r.Body != nil {
			payload, _ = io.ReadAll(r.Body)
		}
		resp, err := PicoRpcCall(channelToPico, method, payload, 30*time.Second)
		if err != nil {
			http.Error(w, fmt.Sprintf("RPC %q failed: %v", method, err), http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(resp.Data)
	}
}

