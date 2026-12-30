package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBonoboConsoleSnoopLoadosAndStiff(t *testing.T) {
	ram := new(Coco1Ram)
	snoop := NewBonoboConsoleSnoop(ram)

	// 1. LoadOS Console_Init (subtype 2)
	snoop.ApplyConsolePacket([]byte{2})
	if got := ram.Peek1(0x0400); got != 0x9C {
		t.Fatalf("LoadOS top bar = $%02X, want $9C", got)
	}
	if got := string([]byte{
		ram.Peek1(0x0402), ram.Peek1(0x0403), ram.Peek1(0x0404),
		ram.Peek1(0x0405), ram.Peek1(0x0406), ram.Peek1(0x0407),
	}); got != "LOADOS" {
		t.Fatalf("LoadOS banner = %q, want LOADOS", got)
	}

	// 2. LoadOS PutRawByte (subtype 0)
	snoop.ApplyConsolePacket([]byte{0, 0x08, 0x09}) // "HI" in VDG inverted/upper
	if got := ram.Peek1(0x05C0); got != 0x08 {
		t.Fatalf("LoadOS char0 = $%02X, want $08", got)
	}
	if got := ram.Peek1(0x05C1); got != 0x09 {
		t.Fatalf("LoadOS char1 = $%02X, want $09", got)
	}
	if got := ram.Peek1(0x05C2); got != 0xFF {
		t.Fatalf("LoadOS cursor = $%02X, want $FF", got)
	}

	// 3. NekotOS Console_Init (subtype 3) + STIFF PutRawByte (subtype 1)
	snoop.ApplyConsolePacket([]byte{3})
	if got := ram.Peek1(0x0400); got != 0x8C {
		t.Fatalf("NekotOS top bar = $%02X, want $8C", got)
	}
	snoop.ApplyConsolePacket([]byte{1, 'F', 'A', 'T'})
	if got := []byte{ram.Peek1(0x049C), ram.Peek1(0x049D), ram.Peek1(0x049E), ram.Peek1(0x049F)}; !bytes.Equal(got, []byte{'F', 'A', 'T', 0xEF}) {
		t.Fatalf("STIFF tail = %x, want 464154ef", got)
	}
}

func TestBonoboConsoleSnoopMcpQuintSplitStream(t *testing.T) {
	ram := new(Coco1Ram)
	snoop := NewBonoboConsoleSnoop(ram)
	snoop.ApplyConsolePacket([]byte{3})

	// Build a stream with:
	//   1) NEKOT_POKE (66) 5 bytes "HELLO" to $04C0
	//   2) NEKOT_MEMCPY (65) 6 bytes: dst=$04A0, src=$04C0, siz=5
	//   3) NEKOT_LAUNCH (68) p=$131F (orange CSS=1)
	//   4) NEKOT_LAUNCH (68) p=$0000 (green CSS=0)
	var stream []byte
	stream = append(stream, nekotCmdPoke, 0, 5, 0x04, 0xC0)
	stream = append(stream, 'H', 'E', 'L', 'L', 'O')
	stream = append(stream, nekotCmdMemcpy, 0, 6, 0, 0)
	stream = append(stream, 0x04, 0xA0, 0x04, 0xC0, 0x00, 0x05)
	stream = append(stream, nekotCmdLaunch, 0, 0, 0x13, 0x1F)

	// Feed in awkward 3-byte chunks to verify arbitrary TCP boundary handling.
	for i := 0; i < len(stream); i += 3 {
		end := i + 3
		if end > len(stream) {
			end = len(stream)
		}
		snoop.FeedMcpToCoco(stream[i:end])
	}

	gotCopied := []byte{
		ram.Peek1(0x04A0), ram.Peek1(0x04A1), ram.Peek1(0x04A2),
		ram.Peek1(0x04A3), ram.Peek1(0x04A4),
	}
	if string(gotCopied) != "HELLO" {
		t.Fatalf("MEMCPY result at $04A0 = %q, want HELLO", string(gotCopied))
	}
	if got := ram.Peek1(0xFF22); got != 0x08 {
		t.Fatalf("CSS after game launch = $%02X, want $08", got)
	}

	// Switch back to ChatTask (p=0) -> green CSS=0.
	snoop.FeedMcpToCoco([]byte{nekotCmdLaunch, 0, 0, 0, 0})
	if got := ram.Peek1(0xFF22); got != 0x00 {
		t.Fatalf("CSS after ChatTask = $%02X, want $00", got)
	}

	// Verify samvdg.go renders the screen via GetCoco2TextScreen without panic.
	the_ram = ram
	pkt := GetCoco2TextScreen(0x0400, ram.Peek1(0xFF22))
	wantLen := 1 + 8 + 256*192*3
	if len(pkt) != wantLen || pkt[0] != OpBitmap {
		t.Fatalf("GetCoco2TextScreen len=%d op=%d, want len=%d op=%d", len(pkt), pkt[0], wantLen, OpBitmap)
	}
}

func TestBonoboPostmortemWriteAndDecode(t *testing.T) {
	dir := t.TempDir()

	var ram [bonoboPmRamSize]byte
	// Kernel hash at $0118..$011F
	copy(ram[0x0118:0x0120], []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x12, 0x34, 0x56, 0x78})
	// Screen text at $0420
	copy(ram[0x0420:], []byte("FATAL 42: TESTCRASH"))

	// gKern at $0650
	const gKernAddr = 0x0650
	ram[gKernAddr+8] = 1     // always_true
	ram[gKernAddr+9] = 1     // in_game
	ram[gKernAddr+14] = 0x01 // postmortem_sp = $01E0
	ram[gKernAddr+15] = 0xE0
	ram[gKernAddr+16] = 1 // postmortem_active

	// Synthetic 12-byte 6809 SWI3 frame at $01E0
	sp := 0x01E0
	ram[sp+0] = 0xD0 // CC: E, F, I set
	ram[sp+1] = 0x12 // A
	ram[sp+2] = 0x34 // B
	ram[sp+3] = 0x00 // DP
	ram[sp+4], ram[sp+5] = 0x11, 0x22 // X
	ram[sp+6], ram[sp+7] = 0x33, 0x44 // Y
	ram[sp+8], ram[sp+9] = 0x55, 0x66 // U
	ram[sp+10], ram[sp+11] = 0x0A, 0xB2 // PC = $0AB2 (_gFatal+$10)
	// Put a valid 6809 instruction (NOP = $12) at $0AB2
	ram[0x0AB2] = 0x12

	// Synthetic lwlink maps (kernel + game), embedded in NKPM v2 metadata.
	mapPath := filepath.Join(dir, "_kernel.decb.map")
	mapContent := "Symbol: _gKern (_kernel.o) = 0650\nSymbol: _gFatal (_kernel.o) = 0AA2\n"
	if err := os.WriteFile(mapPath, []byte(mapContent), 0644); err != nil {
		t.Fatal(err)
	}
	gameMapPath := filepath.Join(dir, "crash.map")
	gameMapContent := "Symbol: _main (crash.o) = 149B\n"
	if err := os.WriteFile(gameMapPath, []byte(gameMapContent), 0644); err != nil {
		t.Fatal(err)
	}

	ts := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	meta := BonoboPostmortemMeta{
		KernelMap:    mapPath,
		GameMap:      gameMapPath,
		KernelTarget: "for-16k-bonobo",
		GameName:     "crash",
	}
	pmPath, err := WritePostmortemFile(dir, ts, ram[:], meta)
	if err != nil {
		t.Fatalf("WritePostmortemFile: %v", err)
	}
	if !strings.Contains(filepath.Base(pmPath), "deadbeef12345678") {
		t.Fatalf("unexpected filename %q", pmPath)
	}

	// Decode with EMPTY CLI map overrides — must pick up embedded paths automatically.
	var out bytes.Buffer
	if err := DecodePostmortem(&out, pmPath, "", ""); err != nil {
		t.Fatalf("DecodePostmortem: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"deadbeef12345678",
		"Kernel Map:   " + mapPath,
		"Game Map:     " + gameMapPath,
		"FATAL 42: TESTCRASH",
		"postmortem_sp=$01E0",
		"PC=$0AB2 (_gFatal+$10)",
		"CC=$D0 [EFhInzvc]",
		"D =$1234 (A=$12 B=$34)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("decoded output missing %q:\n%s", want, text)
		}
	}
}

func TestNekotosPakManifestAndArgvOverrides(t *testing.T) {
	// Save & restore global flags.
	origMcp, origHandle, origName, origAirport, origZone :=
		*MCP, *BONOBO_HANDLE, *BONOBO_NAME, *BONOBO_AIRPORT, *BONOBO_ZONE
	defer func() {
		*MCP, *BONOBO_HANDLE, *BONOBO_NAME, *BONOBO_AIRPORT, *BONOBO_ZONE =
			origMcp, origHandle, origName, origAirport, origZone
	}()

	manifest := strings.NewReader(`
name = nekotos-16k
passive_boot = true
mcp = localhost:2321
handle = ZZZ
player_name = No Name
airport = ORD
zone = America/Chicago
`)
	m := parseManifestReader(manifest)
	explicit := map[string]bool{"airport": true}
	*BONOBO_AIRPORT = "DEN"

	ApplyPakManifestDefaults(m, explicit)
	if *MCP != "localhost:2321" || *BONOBO_HANDLE != "ZZZ" || *BONOBO_NAME != "No Name" || *BONOBO_AIRPORT != "DEN" || *BONOBO_ZONE != "America/Chicago" {
		t.Fatalf("unexpected manifest defaults: mcp=%q handle=%q name=%q airport=%q zone=%q",
			*MCP, *BONOBO_HANDLE, *BONOBO_NAME, *BONOBO_AIRPORT, *BONOBO_ZONE)
	}

	rem := ApplyNekotosOverrides([]string{
		"coco3", "mcp=pizga.net:2321", "handle=STR", "name=Strick", "airport=SFO", "zone=America/Los_Angeles", "trace=none",
	}, explicit)
	if strings.Join(rem, ",") != "coco3,trace=none" {
		t.Fatalf("remaining argv = %v, want [coco3 trace=none]", rem)
	}
	if *MCP != "pizga.net:2321" || *BONOBO_HANDLE != "STR" || *BONOBO_NAME != "Strick" || *BONOBO_AIRPORT != "DEN" || *BONOBO_ZONE != "America/Los_Angeles" {
		t.Fatalf("unexpected overrides: mcp=%q handle=%q name=%q airport=%q zone=%q",
			*MCP, *BONOBO_HANDLE, *BONOBO_NAME, *BONOBO_AIRPORT, *BONOBO_ZONE)
	}
}

func TestBonoboBridgeHardwareMirrorSuppressesSnoop(t *testing.T) {
	ram := new(Coco1Ram)
	b := &BonoboBridge{
		snoop: NewBonoboConsoleSnoop(ram),
	}

	// Before hardware mirror is enabled, HandleConsole writes to $0400..$05FF.
	b.HandleConsole([]byte{2}) // LoadOS Console_Init
	if got := ram.Peek1(0x0402); got != 'L' {
		t.Fatalf("before mirror: $0402 = 0x%02x, want 'L'", got)
	}

	// Enable hardware mirror and write a sentinel into $0400..$0403 as real bus writes would.
	b.EnableHardwareMirror()
	if !b.HardwareMirrorActive() {
		t.Fatal("HardwareMirrorActive() = false, want true")
	}
	ram.Poke1(0x0402, 'X')
	ram.Poke1(0xFF22, 0xC0) // PMODE1 graphics

	// Subsequent snoop console/reset packets must NOT clobber real hardware mirror RAM.
	b.HandleConsole([]byte{3}) // NekotOS Console_Init would set $FF22=0 and $0400..=$8C
	b.HandleReset()
	if got := ram.Peek1(0x0402); got != 'X' {
		t.Fatalf("after mirror: HandleConsole/HandleReset clobbered $0402 = 0x%02x, want 'X'", got)
	}
	if got := ram.Peek1(0xFF22); got != 0xC0 {
		t.Fatalf("after mirror: HandleConsole clobbered $FF22 = 0x%02x, want 0xC0", got)
	}
}
