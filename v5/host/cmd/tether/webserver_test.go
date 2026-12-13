package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestServeRam(t *testing.T) {
	// Initialize dummy 64KB RAM
	ram := new(Coco1Ram)
	the_ram = ram

	// Put test pattern at 0x0400 (screen RAM)
	// 0x0F ("O"), 0x0B ("K"), 0x00 ("@"), 0x20 (" "), 0x01 ("A")
	ram.Poke1(0x0400, 0x0F) // VDG "O" (code 15), ASCII non-printable
	ram.Poke1(0x0401, 0x0B) // VDG "K" (code 11)
	ram.Poke1(0x0402, 0x00) // VDG "@" (code 0)
	ram.Poke1(0x0403, 0x20) // VDG " " (code 32)
	ram.Poke1(0x0404, 0x01) // VDG "A" (code 1)
	ram.Poke1(0x0405, 0x41) // ASCII "A" (0x41), VDG inverted "A" (code 65 -> 1 -> "A")

	// 1. Test default format (hexdump with dual ASCII + VDG views)
	req := httptest.NewRequest("GET", "/ram?addr=0x0400&len=16", nil)
	w := httptest.NewRecorder()
	serveRam(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body := w.Body.String()
	t.Logf("Hexdump output:\n%s", body)

	if !strings.HasPrefix(body, "00000400  0f 0b 00 20 01 41") {
		t.Errorf("unexpected hexdump prefix: %q", body)
	}
	// Check standard ASCII column (|... .A..........|) and VDG column (|OK@ A...........|)
	if !strings.Contains(body, "|OK@ A") {
		t.Errorf("VDG column missing expected chars: %q", body)
	}

	// 2. Test format=bin
	reqBin := httptest.NewRequest("GET", "/ram?addr=0x0400&len=6&format=bin", nil)
	wBin := httptest.NewRecorder()
	serveRam(wBin, reqBin)
	if wBin.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", wBin.Code)
	}
	if wBin.Header().Get("Content-Type") != "application/octet-stream" {
		t.Errorf("expected application/octet-stream, got %s", wBin.Header().Get("Content-Type"))
	}
	expectedBytes := []byte{0x0F, 0x0B, 0x00, 0x20, 0x01, 0x41}
	if wBin.Body.String() != string(expectedBytes) {
		t.Errorf("unexpected binary content: %x", wBin.Body.Bytes())
	}

	// 3. Test format=hex
	reqHex := httptest.NewRequest("GET", "/ram?addr=0x0400&len=6&format=hex", nil)
	wHex := httptest.NewRecorder()
	serveRam(wHex, reqHex)
	if wHex.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", wHex.Code)
	}
	if wHex.Body.String() != "0f0b00200141\n" {
		t.Errorf("unexpected hex output: %q", wHex.Body.String())
	}

	// 4. Test /ram.hex path
	reqPathHex := httptest.NewRequest("GET", "/ram.hex?addr=0x0400&len=6", nil)
	wPathHex := httptest.NewRecorder()
	serveRam(wPathHex, reqPathHex)
	if wPathHex.Body.String() != "0f0b00200141\n" {
		t.Errorf("unexpected /ram.hex output: %q", wPathHex.Body.String())
	}
}

func TestGetHscreenModes(t *testing.T) {
	ram := new(Coco3Ram)
	the_ram = ram

	// Enable GIME Graphics ($FF98 bit 7 = 1)
	ram.Poke1(0xFF98, 0x80)
	if !IsGimeGraphics() {
		t.Fatalf("expected IsGimeGraphics to be true")
	}

	// Test all 4 standard CoCo 3 HSCREEN modes
	// Mode 1: 0x15 (320x192, 4 colors, bpp=2)
	// Mode 2: 0x1E (320x192, 16 colors, bpp=4)
	// Mode 3: 0x14 (640x192, 2 colors, bpp=1, full 640 width)
	// Mode 4: 0x1D (640x192, 4 colors, bpp=2, full 640 width)
	testModes := []struct {
		mode    int
		ff99Val byte
		outW    int
	}{
		{1, 0x15, 320},
		{2, 0x1E, 320},
		{3, 0x14, 640},
		{4, 0x1D, 640},
	}

	for _, tm := range testModes {
		ram.Poke1(0xFF99, tm.ff99Val)
		ram.Poke1(0xFF9D, 0x00) // VSC MSB
		ram.Poke1(0xFF9E, 0x00) // VSC LSB

		screenData := GetHscreenScreen()
		if screenData == nil {
			t.Fatalf("HSCREEN %d: GetHscreenScreen returned nil", tm.mode)
		}

		// Expected length: 1 (OpBitmap) + 2 (X) + 2 (Y) + 2 (W) + 2 (H) + (outW * 192 * 3 RGB)
		expectedLen := 9 + (tm.outW * 192 * 3)
		if len(screenData) != expectedLen {
			t.Errorf("HSCREEN %d: expected length %d, got %d", tm.mode, expectedLen, len(screenData))
		}
		if screenData[0] != OpBitmap {
			t.Errorf("HSCREEN %d: expected OpBitmap %d, got %d", tm.mode, OpBitmap, screenData[0])
		}
	}
}

func TestGetGimeTextModes(t *testing.T) {
	ram := new(Coco3Ram)
	the_ram = ram

	// 1. In standard CoCo 2/3 WIDTH 32 mode:
	// $FF90 has bit 7 = 1 (COCO compatible)
	ram.Poke1(0xFF90, 0xCC)
	ram.Poke1(0xFF98, 0x00)
	if IsGimeText() {
		t.Errorf("expected IsGimeText to be false for WIDTH 32")
	}

	// 2. Test WIDTH 40 mode:
	// $FF90 has bit 7 = 0 (MMUEN+MC3+MC2 = 0x4C)
	// $FF98 = 0x03 (Text mode, 8 scanlines/row)
	// $FF99 = 0x05 (40 cols, attributes enabled)
	// $FF9D = 0xD8, $FF9E = 0x00 (Video start = 0xD800 * 8 & 0x1FFFF = 0x0C000)
	ram.Poke1(0xFF90, 0x4C)
	ram.Poke1(0xFF98, 0x03)
	ram.Poke1(0xFF99, 0x05)
	ram.Poke1(0xFF9D, 0xD8)
	ram.Poke1(0xFF9E, 0x00)

	if !IsGimeText() {
		t.Fatalf("expected IsGimeText to be true for WIDTH 40")
	}

	// Put test string at 0x0C000 with green background (attr 0), black foreground
	testStr := "HELLO COCO3 WIDTH 40"
	base := uint(0x0C000)
	for i := 0; i < len(testStr); i++ {
		ram.trackRam[base+uint(i*2)] = testStr[i]
		ram.trackRam[base+uint(i*2+1)] = 0x00 // attr: fg=8 (black), bg=0 (green)
	}

	screen40 := GetScreenForWebsocket()
	if screen40 == nil {
		t.Fatalf("GetScreenForWebsocket returned nil for WIDTH 40")
	}
	expectedLen := 9 + (320 * 192 * 3)
	if len(screen40) != expectedLen {
		t.Errorf("WIDTH 40: expected len %d, got %d", expectedLen, len(screen40))
	}

	// 3. Test WIDTH 80 mode (full 640x192 resolution, no lossy 2:1 horizontal glyph dropping):
	// $FF99 = 0x15 (80 cols, attributes enabled)
	ram.Poke1(0xFF99, 0x15)
	ram.trackRam[base+0] = 'x'
	ram.trackRam[base+1] = 0x00 // fg=palette[8] (black 0,0,0), bg=palette[0] (green)

	screen80 := GetScreenForWebsocket()
	if screen80 == nil {
		t.Fatalf("GetScreenForWebsocket returned nil for WIDTH 80")
	}
	expectedLen80 := 9 + (640 * 192 * 3)
	if len(screen80) != expectedLen80 {
		t.Fatalf("WIDTH 80: expected len %d, got %d", expectedLen80, len(screen80))
	}
	// Verify 'x' preserves all 5 columns of its diagonal strokes (px=1..5 across py=3..7)
	for _, pt := range [][2]int{{1, 3}, {2, 4}, {3, 5}, {4, 6}, {5, 7}, {5, 3}, {4, 4}, {2, 6}, {1, 7}} {
		off := 9 + (pt[1]*640+pt[0])*3
		if screen80[off] != 0 || screen80[off+1] != 0 || screen80[off+2] != 0 {
			t.Errorf("WIDTH 80 'x' diagonal stroke missing at (px=%d, py=%d): got RGB(%d,%d,%d)",
				pt[0], pt[1], screen80[off], screen80[off+1], screen80[off+2])
		}
	}

	// 3b. Test NitrOS-9 Level 2 REL 80-column non-attributed ("monochrome") boot screen:
	// REL sets $FF99 = $34 (80 cols, CRES=0 -> no attribute bytes) and writes $013F to $FFB0..$FFB1
	// ($FFB0 = $01 dark blue bg, $FFB1 = $3F bright white fg), leaving $FFB8 = $00 (black) from BASIC.
	ram.Poke1(0xFF99, 0x34)
	ram.Poke1(0xFFB0, 0x01) // dark blue (0, 0, 85)
	ram.Poke1(0xFFB1, 0x3F) // white (240, 240, 240)
	ram.Poke1(0xFFB8, 0x00) // black (must NOT be used as fg when hasAttrs == false!)
	ram.trackRam[base+0] = 'x'

	mono80 := GetScreenForWebsocket()
	expectedLenMono := 9 + (640 * 200 * 3) // $FF99 = $34 has LPF=1 (200 scanlines = 25 rows of 80 cols)
	if len(mono80) != expectedLenMono {
		t.Fatalf("monochrome WIDTH 80: expected len %d, got %d", expectedLenMono, len(mono80))
	}
	// Stroke pixel (1,3) of 'x' must be white (240,240,240); background pixel (0,0) must be dark blue (0,0,85).
	fgOff := 9 + (3*640+1)*3
	if mono80[fgOff] != 240 || mono80[fgOff+1] != 240 || mono80[fgOff+2] != 240 {
		t.Errorf("REL monochrome 80-col fg: expected white (240,240,240), got RGB(%d,%d,%d)",
			mono80[fgOff], mono80[fgOff+1], mono80[fgOff+2])
	}
	bgOff := 9
	if mono80[bgOff] != 0 || mono80[bgOff+1] != 0 || mono80[bgOff+2] != 85 {
		t.Errorf("REL monochrome 80-col bg: expected blue (0,0,85), got RGB(%d,%d,%d)",
			mono80[bgOff], mono80[bgOff+1], mono80[bgOff+2])
	}

	// 4. Test CoCo 1/2 mode (Coco1Ram):
	the_ram = new(Coco1Ram)
	if IsGimeText() {
		t.Errorf("expected IsGimeText to be false for Coco1Ram")
	}
	if IsGimeGraphics() {
		t.Errorf("expected IsGimeGraphics to be false for Coco1Ram")
	}

	// 5. Test GetScreenForWebsocket for CoCo 1/2 Text mode:
	the_ram.Poke1(0x0400, 'D')
	screenCoco2 := GetScreenForWebsocket()
	if screenCoco2 == nil {
		t.Fatalf("GetScreenForWebsocket returned nil for CoCo 2 text")
	}
	expectedCoco2Len := 9 + (256 * 192 * 3)
	if len(screenCoco2) != expectedCoco2Len {
		t.Errorf("CoCo 2 text: expected len %d, got %d", expectedCoco2Len, len(screenCoco2))
	}
}

func TestCoco2GraphicsModesAndKeys(t *testing.T) {
	ram := new(Coco1Ram)
	the_ram = ram
	SamBits = 0
	SamPoke1(0xFFC7) // F0 = 1
	SamPoke1(0xFFC9) // F1 = 1 -> $0600

	// Test all 5 Extended Color BASIC PMODE 0..4 modes ($B0, $C0, $D0, $E0, $F8)
	for pmode := 0; pmode <= 4; pmode++ {
		p1b := byte(0x80 | ((pmode + 3) << 4) | 0x08)
		ram.Poke1(0xFF22, p1b)
		ram.Poke1(0x0600, 0xAA)
		frame := GetScreenForWebsocket()
		expectedLen := 9 + (256 * 192 * 3)
		if len(frame) != expectedLen {
			t.Fatalf("PMODE %d: expected len %d, got %d", pmode, expectedLen, len(frame))
		}
		if frame[0] != OpBitmap {
			t.Fatalf("PMODE %d: expected OpBitmap, got %d", pmode, frame[0])
		}
	}

	// Test CoCo 2 browser key mappings
	if got := KeystrokeValue(0, "Escape"); got != 27 {
		t.Errorf("Escape: expected 27, got %d", got)
	}
	if got := KeystrokeValue(1, "Escape"); got != 127 {
		t.Errorf("Shift+Escape: expected 127, got %d", got)
	}
	if got := KeystrokeValue(0, "F1"); got != 12 {
		t.Errorf("F1: expected 12 (CLEAR), got %d", got)
	}
	if got := KeystrokeValue(0, "Home"); got != 12 {
		t.Errorf("Home: expected 12 (CLEAR), got %d", got)
	}
	if got := KeystrokeValue(0, "Shift"); got != 0 {
		t.Errorf("bare Shift: expected 0, got %d", got)
	}
}

func TestCoco3MmuWriteCyclesAndGimeScreens(t *testing.T) {
	c3 := new(Coco3Ram)
	c3.gimeRomMode = true
	the_ram = c3
	SamBits = 0
	SamPoke1(0xFFC9) // F1=1 -> $0400

	// Power-on CoCo 3 Task 0 & Task 1 MMU maps + cold-boot GIME palette
	task0 := [8]byte{0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F}
	task1 := [8]byte{0x38, 0x30, 0x31, 0x32, 0x33, 0x3D, 0x35, 0x3F}
	bootPal := [16]byte{18, 36, 11, 7, 63, 31, 9, 38, 0, 18, 0, 63, 0, 18, 0, 38}
	for s := uint(0); s < 8; s++ {
		c3.Poke1(0xFFA0+s, task0[s])
		c3.Poke1(0xFFA8+s, task1[s])
	}
	for i := uint(0); i < 16; i++ {
		c3.Poke1(0xFFB0+i, bootPal[i])
	}

	// 1. PIA1 DDRB setup ($FF23=0, $FF22=$FE, $FF23=$34) must NOT corrupt Pia1OutB() into GM=7!
	c3.Poke1(0xFF22, 0x00)
	c3.Poke1(0xFF23, 0x00)
	c3.Poke1(0xFF22, 0xFE) // DDRB write!
	c3.Poke1(0xFF23, 0x34)
	if got := Pia1OutB(); got != 0x00 {
		t.Fatalf("PIA1 DDRB write clobbered Pia1OutB(): got 0x%02X, want 0x00", got)
	}

	// 2. CoCo-compatible WIDTH 32 ($FF90 = 0xC8: COCO=1, MMUEN=1, MC3=1):
	//    CPU writes to $0400 via Task 0 ($FFA0=$38 -> physical $10400).
	//    Even if CPU later maps $FFA0=$30, GIME still scans $10400!
	c3.Poke1(0xFF90, 0xC8)
	c3.Poke1(0xFF91, 0x00)
	c3.Poke1(0x0400, 0x4F) // 'O' normal black-on-green
	c3.Poke1(0x0401, 0x4B) // 'K'
	c3.Poke1(0x0402, 0xAF) // blue semigraphics-4 full block
	if c3.PPeek1(0x10400) != 0x4F || c3.PPeek1(0x10402) != 0xAF {
		t.Fatalf("expected WIDTH 32 writes at physical 0x10400..0x10402, got %02X %02X",
			c3.PPeek1(0x10400), c3.PPeek1(0x10402))
	}
	// Remap $FFA0 to $30 (Block 0, all zeros) — GIME COCO=1 must still render $10400!
	c3.Poke1(0xFFA0, 0x30)
	frame32 := GetScreenForWebsocket()
	if len(frame32) != 9+256*192*3 {
		t.Fatalf("WIDTH 32: unexpected frame length %d", len(frame32))
	}
	// Semigraphics cell at col 2 (x=16..23, y=0..11) must be Blue (50, 80, 220), not Black (0, 0, 0)
	pixOff := 9 + (0*256+16)*3
	if frame32[pixOff] != 50 || frame32[pixOff+1] != 80 || frame32[pixOff+2] != 220 {
		t.Errorf("WIDTH 32 SG4 blue pixel mismatch at $10402: got RGB(%d,%d,%d)",
			frame32[pixOff], frame32[pixOff+1], frame32[pixOff+2])
	}
	c3.Poke1(0xFFA0, 0x38)

	// 3. Constant $FE00..$FEFF page (MC3 bit 3 = 0x08) must map to $1FE00 even if $FFA7=$30!
	c3.Poke1(0xFFA7, 0x30)
	c3.Poke1(0xFE04, 40)
	if c3.PPeek1(0x1FE04) != 40 {
		t.Fatalf("MC3 $FE04 write did not land at physical 0x1FE04 (got %d)", c3.PPeek1(0x1FE04))
	}
	c3.Poke1(0xFFA7, 0x3F)

	// 4. ROM-to-RAM copy & TY=1 all-RAM writes:
	//    On CoCo 3, writes to $8000..$FDFF always pass through MMU to underlying RAM (even when TY=0),
	//    so cold boot can copy/patch Super Extended BASIC into Blocks $3C..$3F and update $E0E1..$E0F0!
	c3.Poke1(0x8000, 0x55)
	if c3.trackRam[0x18000] != 0x55 {
		t.Fatalf("RAM write under ROM ($8000 -> $18000) failed: got 0x%02X", c3.trackRam[0x18000])
	}

	// 5. Native GIME WIDTH 40 transient MMU banking:
	//    CoCo 3 ROM sets $FFA1=$36, writes char+attr to $2000/$2001 (landing at $0C000/$0C001),
	//    then restores $FFA1=$39!
	c3.Poke1(0xFF90, 0x4C)
	c3.Poke1(0xFF98, 0x03)
	c3.Poke1(0xFF99, 0x05)
	c3.Poke1(0xFF9D, 0xD8)
	c3.Poke1(0xFF9E, 0x00)

	c3.Poke1(0xFFA1, 0x36)
	c3.Poke1(0x2000, 'A')
	c3.Poke1(0x2001, 0x00)
	c3.Poke1(0xFFA1, 0x39)
	if c3.PPeek1(0x0C000) != 'A' {
		t.Fatalf("WIDTH 40 transient $FFA1=$36 write missed physical 0x0C000 (got 0x%02X)", c3.PPeek1(0x0C000))
	}
	frame40 := GetScreenForWebsocket()
	if len(frame40) != 9+320*192*3 {
		t.Fatalf("WIDTH 40: unexpected frame length %d", len(frame40))
	}

	// 6. Native GIME HSCREEN 2 transient Task 1 switch:
	//    CoCo 3 ROM sets $FF91=1, writes pixel byte to $2000 (Task 1 slot 1 = $30 -> physical $00000),
	//    then sets $FF91=0!
	c3.Poke1(0xFF98, 0x80)
	c3.Poke1(0xFF99, 0x1E) // 320x192x16
	c3.Poke1(0xFF9D, 0xC0) // 0xC000 * 8 & 0x1FFFF = 0x00000
	c3.Poke1(0xFF9E, 0x00)
	c3.Poke1(0xFF91, 0x01)
	c3.Poke1(0x2000, 0x32) // pixel 0 = Red (3), pixel 1 = Blue (2)
	c3.Poke1(0xFF91, 0x00)
	if c3.PPeek1(0x00000) != 0x32 {
		t.Fatalf("HSCREEN 2 Task 1 write missed physical 0x00000 (got 0x%02X)", c3.PPeek1(0x00000))
	}
	frameHs2 := GetScreenForWebsocket()
	if len(frameHs2) != 9+320*192*3 {
		t.Fatalf("HSCREEN 2: unexpected frame length %d", len(frameHs2))
	}
	if frameHs2[9] != 220 || frameHs2[10] != 50 || frameHs2[11] != 50 {
		t.Errorf("HSCREEN 2 pixel 0 expected Red (220,50,50), got RGB(%d,%d,%d)",
			frameHs2[9], frameHs2[10], frameHs2[11])
	}
}

func TestCoco3_256K_MmuAndGimeScreens(t *testing.T) {
	c3 := new(Coco3Ram)
	c3.gimeRomMode = true
	c3.mmu256K = true
	the_ram = c3
	SamBits = 0
	SamPoke1(0xFFC9) // F1=1 -> $0400

	task0 := [8]byte{0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F}
	task1 := [8]byte{0x38, 0x30, 0x31, 0x32, 0x33, 0x3D, 0x35, 0x3F}
	bootPal := [16]byte{18, 36, 11, 7, 63, 31, 9, 38, 0, 18, 0, 63, 0, 18, 0, 38}
	for s := uint(0); s < 8; s++ {
		c3.Poke1(0xFFA0+s, task0[s])
		c3.Poke1(0xFFA8+s, task1[s])
	}
	for i := uint(0); i < 16; i++ {
		c3.Poke1(0xFFB0+i, bootPal[i])
	}

	// 1. CoCo-compatible WIDTH 32 ($FF90 = 0xC8) in 256K maps Bank $38 to physical $30000!
	c3.Poke1(0xFF90, 0xC8)
	c3.Poke1(0xFF91, 0x00)
	c3.Poke1(0x0400, 0xAF) // blue SG4 full block -> physical $30400
	if c3.PPeek1(0x30400) != 0xAF {
		t.Fatalf("256K WIDTH 32 write missed physical 0x30400 (got 0x%02X)", c3.PPeek1(0x30400))
	}
	c3.Poke1(0xFFA0, 0x00) // remap $FFA0 to Block 0; GIME COCO=1 must still scan $30400!
	frame32 := GetScreenForWebsocket()
	if len(frame32) != 9+256*192*3 {
		t.Fatalf("256K WIDTH 32: unexpected frame length %d", len(frame32))
	}
	if frame32[9] != 50 || frame32[10] != 80 || frame32[11] != 220 {
		t.Errorf("256K WIDTH 32 pixel 0 expected Blue (50,80,220), got RGB(%d,%d,%d)",
			frame32[9], frame32[10], frame32[11])
	}
	c3.Poke1(0xFFA0, 0x38)

	// 2. MC3 constant $FE00..$FEFF page in 256K maps to $3FE00 (and MC3=0 maps through slot 7).
	c3.Poke1(0xFFA7, 0x00)
	c3.Poke1(0xFE04, 80)
	if c3.PPeek1(0x3FE04) != 80 {
		t.Fatalf("256K MC3=1 $FE04 write missed physical 0x3FE04 (got %d)", c3.PPeek1(0x3FE04))
	}
	c3.Poke1(0xFF90, 0x40) // MC3=0 (e.g. NitrOS-9 L2 all-RAM slot 7)
	c3.Poke1(0xFE04, 99)
	if c3.PPeek1(0x01E04) != 99 {
		t.Fatalf("256K MC3=0 $FE04 write with $FFA7=0 missed physical 0x01E04 (got %d)", c3.PPeek1(0x01E04))
	}
	c3.Poke1(0xFFA7, 0x3F)

	// 3. Native GIME WIDTH 80 in 256K ($FF9D=$D8 -> 0xD800*8 & 0x3FFFF = $2C000, Block $36 = 22 -> $2C000).
	c3.Poke1(0xFF90, 0x4C)
	c3.Poke1(0xFF98, 0x03)
	c3.Poke1(0xFF99, 0x15)
	c3.Poke1(0xFF9D, 0xD8)
	c3.Poke1(0xFF9E, 0x00)
	c3.Poke1(0xFFA1, 0x36)
	c3.Poke1(0x2000, 'Z')
	c3.Poke1(0x2001, 0x00)
	c3.Poke1(0xFFA1, 0x39)
	if c3.PPeek1(0x2C000) != 'Z' {
		t.Fatalf("256K WIDTH 80 write via $FFA1=$36 missed physical 0x2C000 (got 0x%02X)", c3.PPeek1(0x2C000))
	}
	frame80 := GetScreenForWebsocket()
	if len(frame80) != 9+640*192*3 {
		t.Fatalf("256K WIDTH 80: unexpected frame length %d", len(frame80))
	}

	// 4. Native GIME HSCREEN 2 in 256K ($FF9D=$C0 -> 0xC000*8 & 0x3FFFF = $20000, Task 1 slot 1 = $30 -> $20000).
	c3.Poke1(0xFF98, 0x80)
	c3.Poke1(0xFF99, 0x1E)
	c3.Poke1(0xFF9D, 0xC0)
	c3.Poke1(0xFF9E, 0x00)
	c3.Poke1(0xFF91, 0x01)
	c3.Poke1(0x2000, 0x32) // Red, Blue
	c3.Poke1(0xFF91, 0x00)
	if c3.PPeek1(0x20000) != 0x32 {
		t.Fatalf("256K HSCREEN 2 write via Task 1 $30 missed physical 0x20000 (got 0x%02X)", c3.PPeek1(0x20000))
	}
	frameHs2 := GetScreenForWebsocket()
	if len(frameHs2) != 9+320*192*3 {
		t.Fatalf("256K HSCREEN 2: unexpected frame length %d", len(frameHs2))
	}
	if frameHs2[9] != 220 || frameHs2[10] != 50 || frameHs2[11] != 50 {
		t.Errorf("256K HSCREEN 2 pixel 0 expected Red (220,50,50), got RGB(%d,%d,%d)",
			frameHs2[9], frameHs2[10], frameHs2[11])
	}
}

func TestServeSessionAndAutoPortStep(t *testing.T) {
	defer resetBoardLabelState()
	setBoardLabel("p=1,b=centipede,v=32z,id=z99,name=zGengar")
	setActiveWebAddr(":8090", 8090)

	wcc := &WebConsoleConfig{
		Bind:    ":8080",
		Port:    8090,
		Session: "BilboSession",
	}
	mux := newWebMux(wcc)

	// 1a. Plain text GET /session with all 6 fields known
	req := httptest.NewRequest("GET", "/session", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /session: expected 200, got %d", w.Code)
	}
	if w.Body.String() != "8090 BilboSession centipede 32z z99 zGengar\n" {
		t.Errorf("GET /session: expected %q, got %q", "8090 BilboSession centipede 32z z99 zGengar\n", w.Body.String())
	}

	// 1b. Plain text GET /session with unknown fields -> "."
	setBoardLabel("p=1,b=centipede,v=32z,id=z99")
	muxSparse := newWebMux(&WebConsoleConfig{Bind: ":8080", Port: 8090})
	wSparse := httptest.NewRecorder()
	muxSparse.ServeHTTP(wSparse, httptest.NewRequest("GET", "/session", nil))
	if wSparse.Body.String() != "8090 . centipede 32z z99 .\n" {
		t.Errorf("GET /session sparse: expected %q, got %q", "8090 . centipede 32z z99 .\n", wSparse.Body.String())
	}

	// 1c. Invalid `[!-~]+` values (internal spaces, control/non-ASCII bytes, ".") -> "."
	//     while TrimSpace allows outer spaces around otherwise valid `[!-~]+` tokens.
	setBoardLabel("p=1,b= bad board ,v=32\x7fz,id= z99 ,name=zGen\xffgar")
	muxInvalid := newWebMux(&WebConsoleConfig{Bind: ":8080", Port: 8091, Session: "two words"})
	wInvalid := httptest.NewRecorder()
	muxInvalid.ServeHTTP(wInvalid, httptest.NewRequest("GET", "/session", nil))
	if wInvalid.Body.String() != "8091 . . . z99 .\n" {
		t.Errorf("GET /session invalid sanitization: expected %q, got %q", "8091 . . . z99 .\n", wInvalid.Body.String())
	}

	// 2. JSON GET /session.json and /session?format=json
	setBoardLabel("p=1,b=centipede,v=32z,id=z99,name=zGengar")
	for _, path := range []string{"/session.json", "/session?format=json"} {
		reqJ := httptest.NewRequest("GET", path, nil)
		wJ := httptest.NewRecorder()
		mux.ServeHTTP(wJ, reqJ)
		if wJ.Code != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d", path, wJ.Code)
		}
		var info SessionInfo
		if err := json.Unmarshal(wJ.Body.Bytes(), &info); err != nil {
			t.Fatalf("GET %s: invalid JSON %q: %v", path, wJ.Body.String(), err)
		}
		if !info.Tether || info.Session != "BilboSession" || info.Port != 8090 ||
			info.Board != "centipede" || info.Version != "32z" || info.BoardID != "z99" || info.BoardName != "zGengar" || info.PID <= 0 {
			t.Errorf("GET %s: unexpected SessionInfo: %+v", path, info)
		}
	}

	// 3a. Concurrent GET / requests & `<title>` with valid Session ("BilboSession Console")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rHome := httptest.NewRequest("GET", "/", nil)
			wHome := httptest.NewRecorder()
			mux.ServeHTTP(wHome, rHome)
			if wHome.Code != http.StatusOK || !strings.Contains(wHome.Body.String(), "<title>BilboSession Console</title>") {
				t.Errorf("concurrent GET / failed: code=%d body missing '<title>BilboSession Console</title>'", wHome.Code)
			}
		}()
	}
	wg.Wait()

	// 3b. Title fallback chain: Session -> name -> id -> "Console"
	titleCases := []struct {
		sess  string
		label string
		want  string
	}{
		{"  Frodo  ", "p=1,b=centipede,v=32z,id=z99,name=zGengar", "<title>Frodo Console</title>"},
		{"bad sess", "p=1,b=centipede,v=32z,id=z99,name=zGengar", "<title>zGengar Console</title>"},
		{"", "p=1,b=centipede,v=32z,id=z99,name=bad name", "<title>z99 Console</title>"},
		{".", "p=1,b=centipede,v=32z,id=.,name=", "<title>Console</title>"},
		{"", "", "<title>Console</title>"},
	}
	for _, tc := range titleCases {
		setBoardLabel(tc.label)
		m := newWebMux(&WebConsoleConfig{Bind: ":8080", Port: 8090, Session: tc.sess})
		wh := httptest.NewRecorder()
		m.ServeHTTP(wh, httptest.NewRequest("GET", "/", nil))
		if !strings.Contains(wh.Body.String(), tc.want) {
			t.Errorf("title for sess=%q label=%q: expected %q in HTML", tc.sess, tc.label, tc.want)
		}
	}
	setBoardLabel("p=1,b=centipede,v=32z,id=z99,name=zGengar")

	// 4. Auto-stepping port listener + ProbeSessions (-just-list-sessions)
	lnForeign, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen ephemeral failed: %v", err)
	}
	defer lnForeign.Close()
	foreignPort := lnForeign.Addr().(*net.TCPAddr).Port
	// Non-tether HTTP server returning 200 OK on /session without X-Tether-Session header must be ignored.
	srvForeign := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "not a tether server")
	})}
	go srvForeign.Serve(lnForeign)
	defer srvForeign.Close()

	lnStepped, actualBind, steppedPort, err := listenWebServerRange(
		"127.0.0.1:0", false, "127.0.0.1", foreignPort, foreignPort+10,
	)
	if err != nil {
		t.Fatalf("listenWebServerRange auto-step failed: %v", err)
	}
	defer lnStepped.Close()
	if steppedPort <= foreignPort || steppedPort > foreignPort+10 {
		t.Fatalf("expected steppedPort in (%d..%d], got %d (bind=%q)", foreignPort, foreignPort+10, steppedPort, actualBind)
	}

	srvTether := &http.Server{Handler: newWebMux(&WebConsoleConfig{
		Bind:    actualBind,
		Port:    steppedPort,
		Session: "BilboSession",
	})}
	go srvTether.Serve(lnStepped)
	defer srvTether.Close()

	lines := ProbeSessions("127.0.0.1", foreignPort, steppedPort, 1*time.Second)
	wantLine := fmt.Sprintf("%d BilboSession centipede 32z z99 zGengar", steppedPort)
	foundWant := false
	for _, lnStr := range lines {
		if strings.HasPrefix(lnStr, fmt.Sprintf("%d ", foreignPort)) {
			t.Errorf("ProbeSessions included non-tether server on port %d: %q", foreignPort, lnStr)
		}
		if lnStr == wantLine {
			foundWant = true
		}
	}
	if !foundWant {
		t.Errorf("ProbeSessions(%d..%d) = %v; missing %q", foreignPort, steppedPort, lines, wantLine)
	}

	if _, _, _, err := listenWebServerRange(lnForeign.Addr().String(), true, "127.0.0.1", foreignPort, foreignPort+10); err == nil {
		t.Errorf("expected explicit bind on occupied address %s to fail", lnForeign.Addr().String())
	}
}

func TestCoco3PaletteRGBAndComposite(t *testing.T) {
	savedCmp := *COCO3_CMP
	defer func() { *COCO3_CMP = savedCmp }()
	*COCO3_CMP = false

	// 1. Multi-Vue / GShell RGB grayscale (`GSHPAL0..3` = 0,0,0 -> 0; 1,1,1 -> 7; 2,2,2 -> 56; 3,3,3 -> 63)
	// plus pure RGB Red (36 = 3,0,0) and pure RGB Blue (9 = 0,0,3) must NOT be hijacked by Composite codes.
	gshCodes := [16]byte{0, 7, 56, 63, 36, 18, 9}
	rgbPal := coco3DecodePalette(gshCodes)
	wantGray := [4][3]uint8{{0, 0, 0}, {85, 85, 85}, {170, 170, 170}, {240, 240, 240}}
	for i, w := range wantGray {
		if rgbPal[i].R != w[0] || rgbPal[i].G != w[1] || rgbPal[i].B != w[2] {
			t.Errorf("RGB GSHPAL%d (code %d): got (%d,%d,%d), want (%d,%d,%d)",
				i, gshCodes[i], rgbPal[i].R, rgbPal[i].G, rgbPal[i].B, w[0], w[1], w[2])
		}
	}
	if rgbPal[4].R != 255 || rgbPal[4].G != 0 || rgbPal[4].B != 0 {
		t.Errorf("RGB code 36 (3,0,0): got (%d,%d,%d), want (255,0,0)", rgbPal[4].R, rgbPal[4].G, rgbPal[4].B)
	}
	if rgbPal[6].R != 0 || rgbPal[6].G != 0 || rgbPal[6].B != 255 {
		t.Errorf("RGB code 9 (0,0,3): got (%d,%d,%d), want (0,0,255)", rgbPal[6].R, rgbPal[6].G, rgbPal[6].B)
	}

	// 2. Unmodified CoCo 3 BASIC cold-boot `PALETTE CMP` ROM table still auto-decodes as Composite.
	basPal := coco3DecodePalette(coco3BasicColdCmpPalette)
	if basPal[1].R != 220 || basPal[1].G != 220 || basPal[1].B != 50 {
		t.Errorf("BASIC cold CMP slot 1 (code 36): got (%d,%d,%d), want Yellow (220,220,50)",
			basPal[1].R, basPal[1].G, basPal[1].B)
	}
	if basPal[3].R != 220 || basPal[3].G != 50 || basPal[3].B != 50 {
		t.Errorf("BASIC cold CMP slot 3 (code 7): got (%d,%d,%d), want Red (220,50,50)",
			basPal[3].R, basPal[3].G, basPal[3].B)
	}

	// 3. Explicit -cmp decodes Composite grayscale ($00, $10, $20, $30).
	*COCO3_CMP = true
	cmpGray := coco3DecodePalette([16]byte{0x00, 0x10, 0x20, 0x30})
	for i, w := range wantGray {
		if cmpGray[i].R != w[0] || cmpGray[i].G != w[1] || cmpGray[i].B != w[2] {
			t.Errorf("Composite gray %d: got (%d,%d,%d), want (%d,%d,%d)",
				i, cmpGray[i].R, cmpGray[i].G, cmpGray[i].B, w[0], w[1], w[2])
		}
	}
}

func TestWebJoystickTrackerAndAxes(t *testing.T) {
	// 1. Coordinate mapping for GIME native (640x400) and CoCo 2 VDG (512x384 at (64,8)):
	if jx, jy, ok := CanvasToJoystickAxes(0, 0, true); jx != 0 || jy != 0 || !ok {
		t.Errorf("GIME (0,0): got (%d,%d,%v), want (0,0,true)", jx, jy, ok)
	}
	if jx, jy, ok := CanvasToJoystickAxes(320, 192, true); jx != 32 || jy != 30 || !ok {
		t.Errorf("GIME (320,192): got (%d,%d,%v), want (32,30,true)", jx, jy, ok)
	}
	if jx, jy, ok := CanvasToJoystickAxes(634, 398, true); jx != 63 || jy != 63 || !ok {
		t.Errorf("GIME (634,398): got (%d,%d,%v), want (63,63,true)", jx, jy, ok)
	}
	if _, _, ok := CanvasToJoystickAxes(100, 440, true); ok {
		t.Errorf("status strip y=440 should report inScreen=false")
	}
	if jx, jy, ok := CanvasToJoystickAxes(64, 8, false); jx != 0 || jy != 0 || !ok {
		t.Errorf("VDG (64,8): got (%d,%d,%v), want (0,0,true)", jx, jy, ok)
	}
	if jx, jy, ok := CanvasToJoystickAxes(575, 391, false); jx != 63 || jy != 63 || !ok {
		t.Errorf("VDG (575,391): got (%d,%d,%v), want (63,63,true)", jx, jy, ok)
	}

	// 2. Deduplication, status-strip ignore, Right-click Btn 2, and fast double-click pulse stretching:
	var mu sync.Mutex
	var pkts [][5]byte
	tr := NewWebJoystickTracker(
		12*time.Millisecond,
		func() bool { return false },
		func() bool { return true },
		func(rx, ry, lx, ly, btns byte) {
			mu.Lock()
			pkts = append(pkts, [5]byte{rx, ry, lx, ly, btns})
			mu.Unlock()
		},
	)

	// Move within same 10px bucket -> emits exactly 1 packet:
	tr.HandleMouseEvent(InputEvent{Type: "mousemove", X: 100, Y: 63})
	tr.HandleMouseEvent(InputEvent{Type: "mousemove", X: 102, Y: 64})
	// Passive hover in status bar y=450 -> ignored:
	tr.HandleMouseEvent(InputEvent{Type: "mousemove", X: 500, Y: 450})

	mu.Lock()
	if len(pkts) != 1 || pkts[0] != [5]byte{10, 10, 32, 32, 0} {
		t.Fatalf("after deduplicated move + status hover: got %v, want [[10 10 32 32 0]]", pkts)
	}
	pkts = nil
	mu.Unlock()

	// Fast double-click (< 2 ms total) must stretch into DOWN -> UP -> DOWN -> UP!
	tr.HandleMouseEvent(InputEvent{Type: "mousedown", X: 40, Y: 80, Button: 0, Buttons: 1, HasButtons: true})
	tr.HandleMouseEvent(InputEvent{Type: "mouseup", X: 40, Y: 80, Button: 0, Buttons: 0, HasButtons: true})
	tr.HandleMouseEvent(InputEvent{Type: "mousedown", X: 40, Y: 80, Button: 0, Buttons: 1, HasButtons: true})
	tr.HandleMouseEvent(InputEvent{Type: "mouseup", X: 40, Y: 80, Button: 0, Buttons: 0, HasButtons: true})

	time.Sleep(70 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	var btnSeq []byte
	for _, p := range pkts {
		if len(btnSeq) == 0 || btnSeq[len(btnSeq)-1] != p[4] {
			btnSeq = append(btnSeq, p[4])
		}
	}
	wantSeq := []byte{CoCoJoyRightBtn1, 0, CoCoJoyRightBtn1, 0}
	if len(btnSeq) != len(wantSeq) {
		t.Fatalf("double-click button sequence = %v, want %v (pkts=%v)", btnSeq, wantSeq, pkts)
	}
	for i := range wantSeq {
		if btnSeq[i] != wantSeq[i] {
			t.Errorf("btnSeq[%d] = 0x%02x, want 0x%02x", i, btnSeq[i], wantSeq[i])
		}
	}
}

func TestCoco3KeyboardFeatures(t *testing.T) {
	savedRam := the_ram
	savedCoco3 := *COCO3
	defer func() {
		the_ram = savedRam
		*COCO3 = savedCoco3
	}()

	// 1. CoCo 2 mode keeps F1 = CLEAR (12) and Shift-arrow legacy codes:
	the_ram = new(Coco1Ram)
	*COCO3 = false
	if got := KeystrokeValue(0, "F1"); got != 12 {
		t.Errorf("CoCo 2 F1: got %d, want 12 (CLEAR)", got)
	}
	if got := KeystrokeValue(0, "ArrowLeft"); got != 130 {
		t.Errorf("CoCo 2 ArrowLeft: got %d, want 130", got)
	}

	// 2. CoCo 3 mode enables F1/F2 (plus Shift/Ctrl/Alt & F3..F6), Shift+CLEAR window cycling,
	//    Ctrl+BREAK (ESC), Ctrl+<letter>, Alt+<key> (0x80|ch), CapsLock, and unshifted Left/Right arrows:
	the_ram = new(Coco3Ram)
	cases := []struct {
		flags uint
		key   string
		want  byte
	}{
		{0, "F1", VK_COCO3_F1},
		{0, "F2", VK_COCO3_F2},
		{1, "F1", VK_COCO3_SHIFT_F1},
		{0, "F3", VK_COCO3_SHIFT_F1},
		{1, "F2", VK_COCO3_SHIFT_F2},
		{0, "F4", VK_COCO3_SHIFT_F2},
		{2, "F1", VK_COCO3_CTRL_F1},
		{0, "F5", VK_COCO3_CTRL_F1},
		{2, "F2", VK_COCO3_CTRL_F2},
		{0, "F6", VK_COCO3_CTRL_F2},
		{4, "F1", VK_COCO3_ALT_F1},
		{4, "F2", VK_COCO3_ALT_F2},
		{0, "Home", 12},
		{1, "Home", VK_COCO3_SHIFT_CLEAR},
		{2, "Home", VK_COCO3_CTRL_CLEAR},
		{2, "Escape", VK_COCO3_CTRL_BREAK},
		{2, "c", 3},
		{2, "C", 3},
		{2, "l", VK_COCO3_CTRL_L},
		{4, "a", 0x80 | 'a'},
		{5, "A", 0x80 | 'A'},
		{0, "CapsLock", VK_COCO3_CTRL_0},
		{1, "CapsLock", VK_COCO3_CAPSLOCK},
		{0, "ArrowLeft", 8},
		{1, "ArrowLeft", 130},
		{2, "ArrowLeft", VK_COCO3_CTRL_LEFT},
		{0, "ArrowRight", 9},
		{1, "ArrowRight", 131},
		{2, "ArrowRight", VK_COCO3_CTRL_RIGHT},
	}
	for _, tc := range cases {
		if got := KeystrokeValue(tc.flags, tc.key); got != tc.want {
			t.Errorf("CoCo 3 KeystrokeValue(flags=%d, %q) = %d, want %d", tc.flags, tc.key, got, tc.want)
		}
	}
}



