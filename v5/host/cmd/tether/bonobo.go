package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Bonobo v2.4 COBS packet tags (allocated in unused 150..155 range,
// collision-free with all existing tfr9/v5 COBS tags).
const (
	P_BONOBO_MCP      = 150 // Bidirectional raw MCP TCP stream
	C_BONOBO_RESET    = 151 // Pico -> Tether: CoCo reset / portals restarted
	C_BONOBO_CONSOLE  = 152 // Pico -> Tether: [subtype, raw_vdg_bytes...]
	C_BONOBO_PM_BEGIN = 153 // Pico -> Tether: Postmortem dump starting
	C_BONOBO_PM_DATA  = 154 // Pico -> Tether: [addr_hi, addr_lo, bytes...]
	C_BONOBO_PM_END   = 155 // Pico -> Tether: Postmortem dump complete
)

// NekotOS MCP quint commands (MCP -> CoCo).
const (
	nekotCmdMemcpy = 65
	nekotCmdPoke   = 66
	nekotCmdCall   = 67
	nekotCmdLaunch = 68
)

// Axiom/Lemma hello block tags (Tether -> MCP).
const (
	bonoboHelloHandle  = 0xFF00
	bonoboHelloName    = 0xFF01
	bonoboHelloZone    = 0xFF02
	bonoboHelloAirport = 0xFF03
)

const (
	bonoboPmMagic   = "NKPM\x02"
	bonoboPmHdrLen  = 24
	bonoboPmRamSize = 16384
)

type BonoboPostmortemMeta struct {
	KernelMap    string `json:"kernel_map,omitempty"`
	GameMap      string `json:"game_map,omitempty"`
	KernelTarget string `json:"kernel_target,omitempty"`
	GameName     string `json:"game_name,omitempty"`
}

var (
	MCP            = flag.String("mcp", "", "Connect Copico-Bonobo to NekotOS MCP server at host:port (e.g. localhost:2321)")
	BONOBO_HANDLE  = flag.String("handle", "ZZZ", "Three-letter handle for NekotOS/MCP user (with -mcp)")
	BONOBO_NAME    = flag.String("name", "No Name", "User name or pseudonym for NekotOS/MCP (with -mcp)")
	BONOBO_ZONE    = flag.String("zone", "", "Override timezone for NekotOS/MCP (default comes from -airport)")
	BONOBO_AIRPORT = flag.String("airport", "ORD", "Three-letter IANA airport code for NekotOS/MCP (with -mcp)")
	BONOBO_PM_DIR  = flag.String("pm_dir", "/tmp", "Directory where NekotOS postmortem-*.pm files are saved")
	JUST_DECODE_PM = flag.String("just-decode-pm", "", "Just mode: decode a saved NekotOS postmortem .pm file and exit (uses embedded maps unless -linkmap/-game_map override)")
	GAME_MAP       = flag.String("game_map", "", "Optional game .map file override for -just-decode-pm symbolization")
)

// BonoboConsoleSnoop maintains the 32x16 text console ($0400..$05FF) and
// PIA1B CSS bit ($FF22) inside Rammer so tfr9/v5's existing samvdg.go +
// webserver.go render the Bonobo console live over WebSocket.
type BonoboConsoleSnoop struct {
	mu           sync.Mutex
	ram          Rammer
	loadosCursor uint

	// Passive MCP->CoCo 5-byte quint stream parser state.
	hdrBuf [5]byte
	hdrPos int
	qCmd   byte
	qLen   int
	qParam uint
	payPos int
	payBuf [6]byte // only needed for NEKOT_MEMCPY (6 bytes)
}

func NewBonoboConsoleSnoop(ram Rammer) *BonoboConsoleSnoop {
	return &BonoboConsoleSnoop{
		ram:          ram,
		loadosCursor: 0x05C0,
	}
}

func (s *BonoboConsoleSnoop) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hdrPos = 0
	s.qLen = 0
	s.payPos = 0
	s.loadosCursor = 0x05C0
	if s.ram != nil {
		s.ram.Poke1(0xFF22, 0x00)
	}
}

// ApplyConsolePacket handles C_BONOBO_CONSOLE payloads:
//   subtype 0: LoadOS PutRawByte(x) stream
//   subtype 1: NekotOS STIFF PutRawByte(x) stream
//   subtype 2: LoadOS Console_Init()
//   subtype 3: NekotOS Console_Init()
func (s *BonoboConsoleSnoop) ApplyConsolePacket(payload []byte) {
	if len(payload) == 0 || s.ram == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	subtype := payload[0]
	switch subtype {
	case 2: // LoadOS Console_Init
		s.ram.Poke1(0xFF22, 0x00) // CSS=0 green
		for p := uint(0x0400); p < 0x0420; p++ {
			s.ram.Poke1(p, 0x9C)
		}
		for p := uint(0x0420); p < 0x05E0; p++ {
			s.ram.Poke1(p, 0x21)
		}
		for p := uint(0x05E0); p < 0x0600; p++ {
			s.ram.Poke1(p, 0x93)
		}
		for i, ch := range []byte("LOADOS") {
			s.ram.Poke1(0x0402+uint(i), ch)
			s.ram.Poke1(0x05E2+uint(i), ch)
		}
		s.loadosCursor = 0x05C0
		s.ram.Poke1(s.loadosCursor, 0xFF)

	case 0: // LoadOS PutRawByte
		for _, b := range payload[1:] {
			s.ram.Poke1(s.loadosCursor, b)
			s.loadosCursor++
			for s.loadosCursor >= 0x05E0 {
				for p := uint(0x0420); p < 0x05C0; p++ {
					s.ram.Poke1(p, s.ram.Peek1(p+32))
				}
				for p := uint(0x05C0); p < 0x05E0; p++ {
					s.ram.Poke1(p, 0x20)
				}
				s.loadosCursor -= 32
			}
			s.ram.Poke1(s.loadosCursor, 0xFF)
		}

	case 3: // NekotOS Console_Init
		s.ram.Poke1(0xFF22, 0x00) // CSS=0 green
		for p := uint(0x0400); p < 0x0420; p++ {
			s.ram.Poke1(p, 0x8C)
		}
		for p := uint(0x0420); p < 0x04A0; p++ {
			s.ram.Poke1(p, 0xEF)
		}
		for p := uint(0x04A0); p < 0x05E0; p++ {
			s.ram.Poke1(p, 0x60)
		}
		for p := uint(0x05E0); p < 0x0600; p++ {
			s.ram.Poke1(p, 0xA3)
		}
		s.ram.Poke1(0x05E1, 0xFF)

	case 1: // NekotOS STIFF PutRawByte ($0420..$049F)
		for _, b := range payload[1:] {
			for p := uint(0x0420); p < 0x049F; p++ {
				s.ram.Poke1(p, s.ram.Peek1(p+1))
			}
			s.ram.Poke1(0x049E, b)
			s.ram.Poke1(0x049F, 0xEF)
		}
	}
}

// FeedMcpToCoco passively parses the MCP -> CoCo quint stream and mirrors
// console pokes ($0400..$05FF), console memcpys, and CSS transitions.
func (s *BonoboConsoleSnoop) FeedMcpToCoco(data []byte) {
	if s.ram == nil || len(data) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, b := range data {
		if s.qLen > 0 {
			switch s.qCmd {
			case nekotCmdPoke:
				addr := s.qParam + uint(s.payPos)
				if addr >= 0x0400 && addr < 0x0600 {
					s.ram.Poke1(addr, b)
				}
			case nekotCmdMemcpy:
				if s.payPos < 6 {
					s.payBuf[s.payPos] = b
				}
			}
			s.payPos++
			if s.payPos >= s.qLen {
				if s.qCmd == nekotCmdMemcpy && s.qLen == 6 {
					dst := (uint(s.payBuf[0]) << 8) | uint(s.payBuf[1])
					src := (uint(s.payBuf[2]) << 8) | uint(s.payBuf[3])
					siz := (uint(s.payBuf[4]) << 8) | uint(s.payBuf[5])
					if dst >= 0x0400 && dst+siz <= 0x0600 && src >= 0x0400 && src+siz <= 0x0600 {
						for i := uint(0); i < siz; i++ {
							s.ram.Poke1(dst+i, s.ram.Peek1(src+i))
						}
					}
				}
				s.qLen = 0
				s.payPos = 0
			}
			continue
		}

		s.hdrBuf[s.hdrPos] = b
		s.hdrPos++
		if s.hdrPos < 5 {
			continue
		}
		s.hdrPos = 0
		s.qCmd = s.hdrBuf[0]
		s.qLen = (int(s.hdrBuf[1]) << 8) | int(s.hdrBuf[2])
		s.qParam = (uint(s.hdrBuf[3]) << 8) | uint(s.hdrBuf[4])
		s.payPos = 0

		if s.qLen == 0 {
			switch s.qCmd {
			case nekotCmdLaunch:
				if s.qParam == 0 {
					s.ram.Poke1(0xFF22, 0x00) // ChatTask: green (CSS=0)
				} else {
					s.ram.Poke1(0xFF22, 0x08) // In-game: orange (CSS=1)
				}
			}
		}
	}
}

// ApplyFullRam copies a 16 KB postmortem RAM image into the_ram (updating $0400..$05FF live).
func (s *BonoboConsoleSnoop) ApplyFullRam(ram16k []byte) {
	if s.ram == nil || len(ram16k) < bonoboPmRamSize {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := uint(0); i < bonoboPmRamSize; i++ {
		s.ram.Poke1(i, ram16k[i])
	}
}

// BonoboBridge connects tfr9/v5 tether's COBS link to a NekotOS MCP server,
// handles Option B console mirroring, and captures 16K Postmortem dumps.
type BonoboBridge struct {
	mcpAddr       string
	pmDir         string
	channelToPico chan []byte
	snoop         *BonoboConsoleSnoop

	mu             sync.Mutex
	conn           net.Conn
	closed         bool
	hardwareMirror atomic.Bool

	pmMu     sync.Mutex
	pmActive bool
	pmBuf    [bonoboPmRamSize]byte
	pmGot    int
}

func StartBonoboBridge(mcpAddr, pmDir string, channelToPico chan []byte, ram Rammer) *BonoboBridge {
	b := &BonoboBridge{
		mcpAddr:       mcpAddr,
		pmDir:         pmDir,
		channelToPico: channelToPico,
		snoop:         NewBonoboConsoleSnoop(ram),
	}
	go b.mcpLoop()
	return b
}

func (b *BonoboBridge) Close() {
	b.mu.Lock()
	b.closed = true
	c := b.conn
	b.conn = nil
	b.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

// EnableHardwareMirror switches the live browser display from the pieced-together
// BonoboConsoleSnoop to real hardware bus-cycle mirroring (e.g. Centipede 32z with
// `mirror` / `trace=mirror`, or TFR/911H). Once real bus write packets arrive,
// BonoboConsoleSnoop stops poking $0400..$05FF / $FF22 so it never fights real VDG/PMODE writes.
func (b *BonoboBridge) EnableHardwareMirror() {
	if b.hardwareMirror.CompareAndSwap(false, true) {
		log.Printf("Bonobo: live bus-cycle mirror active (disabling pieced-together VDG snoop)")
	}
}

func (b *BonoboBridge) HardwareMirrorActive() bool {
	return b.hardwareMirror.Load()
}

func (b *BonoboBridge) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}

func (b *BonoboBridge) sendAxiomStyleHellos(c net.Conn) error {
	payDF00 := make([]byte, 256)
	h := *BONOBO_HANDLE
	for i := 0; i < 8; i++ {
		if i < len(h) {
			payDF00[0xE0+i] = h[i]
		} else {
			payDF00[0xE0+i] = ' '
		}
	}
	pay01DA := make([]byte, 'T')

	const specialHandlingGreeting = "bonobo-nekotos"
	recs := []struct {
		id  uint
		val []byte
	}{
		{0xDF00, payDF00},
		{0x01DA, pay01DA},
		{bonoboHelloHandle, []byte(*BONOBO_HANDLE)},
		{bonoboHelloName, []byte(*BONOBO_NAME)},
		{bonoboHelloZone, []byte(*BONOBO_ZONE)},
		{bonoboHelloAirport, []byte(*BONOBO_AIRPORT)},
		{0, []byte(specialHandlingGreeting)}, // 0 must be last.
	}
	for _, rec := range recs {
		hdr := []byte{
			1,
			byte(len(rec.val) >> 8), byte(len(rec.val)),
			byte(rec.id >> 8), byte(rec.id),
		}
		if _, err := c.Write(hdr); err != nil {
			return err
		}
		if _, err := c.Write(rec.val); err != nil {
			return err
		}
	}
	return nil
}

func (b *BonoboBridge) mcpLoop() {
	var lastErr string
	for !b.isClosed() {
		conn, err := net.DialTimeout("tcp", b.mcpAddr, 5*time.Second)
		if err != nil {
			msg := err.Error()
			if msg != lastErr {
				log.Printf("Bonobo MCP dial %q failed: %v (retrying)", b.mcpAddr, err)
				lastErr = msg
			}
			time.Sleep(1 * time.Second)
			continue
		}
		lastErr = ""
		if err := b.sendAxiomStyleHellos(conn); err != nil {
			log.Printf("Bonobo MCP hello failed: %v", err)
			_ = conn.Close()
			time.Sleep(1 * time.Second)
			continue
		}

		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			_ = conn.Close()
			return
		}
		b.conn = conn
		b.mu.Unlock()

		log.Printf("Bonobo TCP MCP connected to %q (handle=%q airport=%q)", b.mcpAddr, *BONOBO_HANDLE, *BONOBO_AIRPORT)

		// Read MCP -> CoCo stream and send over COBS in <=250-byte P_BONOBO_MCP frames.
		const maxChunk = 250
		buf := make([]byte, 4096)
		for {
			n, rerr := conn.Read(buf)
			if n > 0 {
				if !b.hardwareMirror.Load() {
					b.snoop.FeedMcpToCoco(buf[:n])
				}
				for off := 0; off < n; off += maxChunk {
					end := off + maxChunk
					if end > n {
						end = n
					}
					pkt := make([]byte, 1+(end-off))
					pkt[0] = P_BONOBO_MCP
					copy(pkt[1:], buf[off:end])
					WriteBytes(b.channelToPico, pkt...)
				}
			}
			if rerr != nil {
				if !b.isClosed() {
					log.Printf("Bonobo MCP read closed: %v (reconnecting)", rerr)
				}
				break
			}
		}

		b.mu.Lock()
		if b.conn == conn {
			b.conn = nil
		}
		b.mu.Unlock()
		_ = conn.Close()
		time.Sleep(1 * time.Second)
	}
}

func (b *BonoboBridge) HandleFromPico(data []byte) {
	b.mu.Lock()
	c := b.conn
	b.mu.Unlock()
	if c == nil || len(data) == 0 {
		return
	}
	if _, err := c.Write(data); err != nil {
		log.Printf("Bonobo MCP write failed: %v", err)
		_ = c.Close()
	}
}

func (b *BonoboBridge) HandleReset() {
	if !b.hardwareMirror.Load() {
		b.snoop.Reset()
	}
	b.pmMu.Lock()
	b.pmActive = false
	b.pmGot = 0
	b.pmMu.Unlock()
	log.Printf("Bonobo: CoCo RESET")
}

func (b *BonoboBridge) HandleConsole(payload []byte) {
	if b.hardwareMirror.Load() {
		return
	}
	b.snoop.ApplyConsolePacket(payload)
}

func (b *BonoboBridge) HandlePmBegin() {
	b.pmMu.Lock()
	defer b.pmMu.Unlock()
	b.pmActive = true
	b.pmGot = 0
	for i := range b.pmBuf {
		b.pmBuf[i] = 0
	}
	log.Printf("Bonobo: Postmortem dump started...")
}

func (b *BonoboBridge) HandlePmData(payload []byte) {
	if len(payload) < 3 {
		return
	}
	addr := (int(payload[0]) << 8) | int(payload[1])
	chunk := payload[2:]

	b.pmMu.Lock()
	defer b.pmMu.Unlock()
	if !b.pmActive {
		b.pmActive = true
		b.pmGot = 0
	}
	for i, val := range chunk {
		if addr+i < bonoboPmRamSize {
			b.pmBuf[addr+i] = val
		}
	}
	b.pmGot += len(chunk)
}

func queryBonoboPostmortemMeta(mcpAddr, handle string) BonoboPostmortemMeta {
	var meta BonoboPostmortemMeta
	if mcpAddr == "" {
		return meta
	}
	conn, err := net.DialTimeout("tcp", mcpAddr, 1*time.Second)
	if err != nil {
		return meta
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))

	recs := []struct {
		id  uint
		val []byte
	}{
		{bonoboHelloHandle, []byte(handle)},
		{0, []byte("bonobo-pm-meta")}, // 0 must be last.
	}
	for _, rec := range recs {
		hdr := []byte{
			1,
			byte(len(rec.val) >> 8), byte(len(rec.val)),
			byte(rec.id >> 8), byte(rec.id),
		}
		if _, err := conn.Write(hdr); err != nil {
			return meta
		}
		if _, err := conn.Write(rec.val); err != nil {
			return meta
		}
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return meta
	}
	_ = json.Unmarshal(line, &meta)
	return meta
}

func (b *BonoboBridge) HandlePmEnd() {
	b.pmMu.Lock()
	ramCopy := b.pmBuf
	got := b.pmGot
	b.pmActive = false
	b.pmMu.Unlock()

	b.snoop.ApplyFullRam(ramCopy[:])
	meta := queryBonoboPostmortemMeta(b.mcpAddr, *BONOBO_HANDLE)
	path, err := WritePostmortemFile(b.pmDir, time.Now(), ramCopy[:], meta)
	if err != nil {
		log.Printf("Bonobo: Postmortem write error (%d bytes received): %v", got, err)
		return
	}
	fmt.Fprintf(os.Stderr, "\n*** NEKOTOS POSTMORTEM SAVED: %s (%d bytes, hash=%x) ***\n",
		path, got, ramCopy[0x0118:0x0120])
	if meta.KernelMap != "" || meta.GameMap != "" {
		fmt.Fprintf(os.Stderr, "*** Maps: kernel=%q game=%q ***\n", meta.KernelMap, meta.GameMap)
	}
	fmt.Fprintf(os.Stderr, "*** Analyze with: tether -just-decode-pm=%s ***\n", path)
	log.Printf("Bonobo: Postmortem saved to %s (%d bytes, hash=%x, kernel_map=%q, game_map=%q)",
		path, got, ramCopy[0x0118:0x0120], meta.KernelMap, meta.GameMap)
}

// WritePostmortemFile writes NKPM v2: 24-byte header + JSON metadata + 16 KB RAM image.
func WritePostmortemFile(dir string, ts time.Time, ram16k []byte, meta BonoboPostmortemMeta) (string, error) {
	if len(ram16k) < bonoboPmRamSize {
		return "", fmt.Errorf("ram too short: %d < %d", len(ram16k), bonoboPmRamSize)
	}
	if dir == "" {
		dir = "/tmp"
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	hash := ram16k[0x0118:0x0120]
	name := fmt.Sprintf("postmortem-%s-%x.pm", ts.Format("20060102-150405"), hash)
	path := filepath.Join(dir, name)

	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	if len(metaBytes) > 0xFFFF {
		return "", fmt.Errorf("postmortem metadata too large: %d", len(metaBytes))
	}

	out := make([]byte, bonoboPmHdrLen+len(metaBytes)+bonoboPmRamSize)
	copy(out[0:5], bonoboPmMagic)
	binary.BigEndian.PutUint16(out[6:8], uint16(len(metaBytes)))
	copy(out[8:16], hash)
	binary.BigEndian.PutUint64(out[16:24], uint64(ts.Unix()))
	copy(out[bonoboPmHdrLen:bonoboPmHdrLen+len(metaBytes)], metaBytes)
	copy(out[bonoboPmHdrLen+len(metaBytes):], ram16k[:bonoboPmRamSize])

	if err := os.WriteFile(path, out, 0644); err != nil {
		return "", err
	}
	return path, nil
}

// ---- Offline Postmortem Decoder (-just-decode-pm) ----

type pmSym struct {
	name string
	addr uint
}

func parseLwlinkMapSymbols(path string) ([]pmSym, map[string]uint, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	var syms []pmSym
	byName := make(map[string]uint)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "Symbol:") {
			continue
		}
		// Format: Symbol: _gKern (_kernel.o) = 0650
		rest := strings.TrimSpace(strings.TrimPrefix(line, "Symbol:"))
		eq := strings.LastIndex(rest, "=")
		if eq < 0 {
			continue
		}
		addrStr := strings.TrimSpace(rest[eq+1:])
		v, err := strconv.ParseUint(addrStr, 16, 16)
		if err != nil {
			continue
		}
		left := strings.TrimSpace(rest[:eq])
		name := left
		if sp := strings.IndexAny(left, " \t("); sp >= 0 {
			name = left[:sp]
		}
		if name == "" || strings.HasPrefix(name, `\`) {
			continue
		}
		byName[name] = uint(v)
		syms = append(syms, pmSym{name: name, addr: uint(v)})
	}
	sort.Slice(syms, func(i, j int) bool {
		if syms[i].addr != syms[j].addr {
			return syms[i].addr < syms[j].addr
		}
		return syms[i].name < syms[j].name
	})
	return syms, byName, sc.Err()
}

func isLocalLabel(name string) bool {
	if len(name) >= 2 && name[0] == 'L' && name[1] >= '0' && name[1] <= '9' {
		return true
	}
	if strings.HasPrefix(name, "LC") && len(name) >= 3 && name[2] >= '0' && name[2] <= '9' {
		return true
	}
	return false
}

func symbolizeAddr(syms []pmSym, addr uint) string {
	var bestNamed *pmSym
	var bestAny *pmSym
	for i := range syms {
		if syms[i].addr > addr {
			break
		}
		bestAny = &syms[i]
		if !isLocalLabel(syms[i].name) {
			bestNamed = &syms[i]
		}
	}
	pick := bestNamed
	if pick == nil {
		pick = bestAny
	}
	if pick == nil || addr-pick.addr > 0x0800 {
		return ""
	}
	if addr == pick.addr {
		return pick.name
	}
	return fmt.Sprintf("%s+$%X", pick.name, addr-pick.addr)
}

func pmPeek2(ram []byte, addr uint) uint {
	if int(addr+1) >= len(ram) {
		return 0
	}
	return (uint(ram[addr]) << 8) | uint(ram[addr+1])
}

func decode6809Frame(w io.Writer, label string, ram []byte, sp uint, syms []pmSym) {
	if sp == 0 || int(sp+12) > len(ram) {
		fmt.Fprintf(w, "  %s: SP=$%04X (unavailable/out of 16K range)\n", label, sp)
		return
	}
	cc := ram[sp+0]
	a := ram[sp+1]
	b := ram[sp+2]
	dp := ram[sp+3]
	x := pmPeek2(ram, sp+4)
	y := pmPeek2(ram, sp+6)
	u := pmPeek2(ram, sp+8)
	pc := pmPeek2(ram, sp+10)
	d := (uint(a) << 8) | uint(b)

	pcSym := symbolizeAddr(syms, pc)
	if pcSym != "" {
		pcSym = " (" + pcSym + ")"
	}
	fmt.Fprintf(w, "  %s (SP=$%04X):\n", label, sp)
	fmt.Fprintf(w, "    PC=$%04X%s  U=$%04X  X=$%04X  Y=$%04X\n", pc, pcSym, u, x, y)
	fmt.Fprintf(w, "    D =$%04X (A=$%02X B=$%02X)  DP=$%02X  CC=$%02X [%s]\n",
		d, a, b, dp, cc, formatCC(cc))

	// Disassemble around PC using Coco1Ram wrapper + existing dumpDisasm.
	if pc > 0 && int(pc) < len(ram) {
		tmpRam := new(Coco1Ram)
		copy(tmpRam.trackRam[:], ram)
		fmt.Fprintf(w, "    Disassembly at PC=$%04X:\n", pc)
		dumpDisasm(w, tmpRam, pc, 6)
	}

	// Dump stack words above the 12-byte trap frame with symbolization.
	fmt.Fprintf(w, "    Stack above frame ($%04X..):\n", sp+12)
	end := sp + 44
	if int(end) > len(ram) {
		end = uint(len(ram))
	}
	for a2 := sp + 12; a2+1 < end; a2 += 2 {
		val := pmPeek2(ram, a2)
		sym := symbolizeAddr(syms, val)
		if sym != "" {
			fmt.Fprintf(w, "      $%04X: $%04X  (%s)\n", a2, val, sym)
		} else {
			fmt.Fprintf(w, "      $%04X: $%04X\n", a2, val)
		}
	}
}

func formatVdgTextScreen(ram []byte, base uint) string {
	var sb strings.Builder
	for row := uint(0); row < 16; row++ {
		fmt.Fprintf(&sb, "  %2d |$%04X| ", row, base+row*32)
		for col := uint(0); col < 32; col++ {
			addr := base + row*32 + col
			if int(addr) < len(ram) {
				sb.WriteByte(vdgChar(ram[addr]))
			} else {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString("|\n")
	}
	return sb.String()
}

func DecodePostmortem(w io.Writer, pmPath, kernelMapPath, gameMapPath string) error {
	raw, err := os.ReadFile(pmPath)
	if err != nil {
		return err
	}
	if len(raw) < bonoboPmHdrLen+bonoboPmRamSize {
		return fmt.Errorf("invalid postmortem size %d (too short)", len(raw))
	}
	magic := string(raw[0:5])
	if magic != bonoboPmMagic {
		return fmt.Errorf("invalid postmortem magic %q (expected %q)", magic, bonoboPmMagic)
	}
	metaLen := int(binary.BigEndian.Uint16(raw[6:8]))
	wantLen := bonoboPmHdrLen + metaLen + bonoboPmRamSize
	if len(raw) != wantLen {
		return fmt.Errorf("invalid postmortem size %d (expected %d, metaLen=%d)", len(raw), wantLen, metaLen)
	}
	var meta BonoboPostmortemMeta
	if metaLen > 0 {
		if err := json.Unmarshal(raw[bonoboPmHdrLen:bonoboPmHdrLen+metaLen], &meta); err != nil {
			return fmt.Errorf("parse postmortem metadata: %w", err)
		}
	}
	ram := raw[bonoboPmHdrLen+metaLen:]
	hdrHash := raw[8:16]
	ts := time.Unix(int64(binary.BigEndian.Uint64(raw[16:24])), 0)
	ramHash := ram[0x0118:0x0120]

	if kernelMapPath == "" && meta.KernelMap != "" {
		kernelMapPath = meta.KernelMap
	}
	if gameMapPath == "" && meta.GameMap != "" {
		gameMapPath = meta.GameMap
	}

	var syms []pmSym
	byName := make(map[string]uint)
	for _, mp := range []string{kernelMapPath, gameMapPath} {
		if mp == "" {
			continue
		}
		s, m, err := parseLwlinkMapSymbols(mp)
		if err != nil {
			fmt.Fprintf(w, "  Warning: could not read map %q: %v\n", mp, err)
			continue
		}
		syms = append(syms, s...)
		for k, v := range m {
			byName[k] = v
		}
	}
	sort.Slice(syms, func(i, j int) bool {
		if syms[i].addr != syms[j].addr {
			return syms[i].addr < syms[j].addr
		}
		return syms[i].name < syms[j].name
	})

	fmt.Fprintf(w, "=== NEKOTOS POSTMORTEM: %s ===\n", pmPath)
	fmt.Fprintf(w, "  Captured:     %s\n", ts.Format(time.RFC3339))
	fmt.Fprintf(w, "  Kernel Hash:  %x (RAM $0118: %x)\n", hdrHash, ramHash)
	if kernelMapPath != "" {
		fmt.Fprintf(w, "  Kernel Map:   %s\n", kernelMapPath)
	}
	if gameMapPath != "" {
		fmt.Fprintf(w, "  Game Map:     %s\n", gameMapPath)
	}

	fmt.Fprintf(w, "\n--- VDG TEXT SCREEN ($0400..$05FF) ---\n")
	fmt.Fprint(w, formatVdgTextScreen(ram, 0x0400))

	if addr, ok := byName["_gKern"]; ok && int(addr+18) <= len(ram) {
		nmi := pmPeek2(ram, addr+0)
		lowC := pmPeek2(ram, addr+2)
		highC := pmPeek2(ram, addr+4)
		focusGame := ram[addr+6]
		focusDebug := ram[addr+7]
		alwaysTrue := ram[addr+8]
		inGame := ram[addr+9]
		oldLow := pmPeek2(ram, addr+10)
		savedSP := pmPeek2(ram, addr+12)
		pmSP := pmPeek2(ram, addr+14)
		pmActive := ram[addr+16]
		bonoboBusy := ram[addr+17]

		fmt.Fprintf(w, "\n--- gKern (@$%04X) ---\n", addr)
		fmt.Fprintf(w, "  in_game=%d focus_game=%d focus_debug=%d always_true=%d\n",
			inGame, focusGame, focusDebug, alwaysTrue)
		fmt.Fprintf(w, "  nmi_handler=$%04X low_curtain=$%04X (old=$%04X) high_curtain=$%04X\n",
			nmi, lowC, oldLow, highC)
		fmt.Fprintf(w, "  saved_stack_pointer=$%04X postmortem_sp=$%04X pm_active=%d bonobo_busy=%d\n",
			savedSP, pmSP, pmActive, bonoboBusy)

		fmt.Fprintf(w, "\n--- 6809 REGISTERS & STACK ---\n")
		if savedSP != 0 {
			decode6809Frame(w, "Hardware Trap Frame (saved_stack_pointer)", ram, savedSP, syms)
		}
		if pmSP != 0 {
			decode6809Frame(w, "Postmortem SWI3 Frame (postmortem_sp)", ram, pmSP, syms)
		}
	} else if kernelMapPath == "" {
		fmt.Fprintf(w, "\n  (Pass -linkmap=nekotos/build-for-16k-bonobo/_kernel.decb.map to decode gKern, registers, and symbols.)\n")
	}

	if addr, ok := byName["_gMono"]; ok && int(addr+4) <= len(ram) {
		fmt.Fprintf(w, "\n--- gMono (@$%04X) ---\n", addr)
		fmt.Fprintf(w, "  seconds=%d decis=%d ticks=%d\n",
			pmPeek2(ram, addr+2), ram[addr+1], ram[addr+0])
	}

	if addr, ok := byName["_gWall"]; ok && int(addr+6) <= len(ram) {
		fmt.Fprintf(w, "\n--- gWall (@$%04X) ---\n", addr)
		fmt.Fprintf(w, "  20%02d-%02d-%02d %02d:%02d:%02d\n",
			ram[addr+5], ram[addr+4], ram[addr+3],
			ram[addr+2], ram[addr+1], ram[addr+0])
	}

	fmt.Fprintf(w, "\n--- DIRECT PAGE ($0000..$00FF) ---\n")
	dumpHexLines(w, ram, 0x0000, 0x0100)
	fmt.Fprintf(w, "\n--- KERNEL STACK REGION ($0100..$0200) ---\n")
	dumpHexLines(w, ram, 0x0100, 0x0200)
	return nil
}

func RunDecodePostmortem(pmPath, kernelMapPath, gameMapPath string) {
	if err := DecodePostmortem(os.Stdout, pmPath, kernelMapPath, gameMapPath); err != nil {
		fmt.Fprintf(os.Stderr, "tether -just-decode-pm: %v\n", err)
		os.Exit(1)
	}
}
