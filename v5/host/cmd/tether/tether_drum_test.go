package main

import (
	"bytes"
	"testing"
)

func TestTetherDrumProtocolAnd2MBBackingStore(t *testing.T) {
	ch := make(chan []byte, 64)

	// 1. RESET clears all 2 MB (256 blocks).
	TetherDrum[0] = 0xAA
	TetherDrum[TetherDrumSize-1] = 0xBB
	HandleTetherDrum([]byte{P_TETHER_DRUM, DRUM_OP_RESET, 0x01, 0x00}, ch)
	if TetherDrum[0] != 0 || TetherDrum[TetherDrumSize-1] != 0 {
		t.Fatalf("DRUM_OP_RESET did not clear 2MB TetherDrum")
	}

	// 2. Write & Flush blocks across the full 2 MB range (0x00, 0x38, 0x7F, 0xFF) and read back!
	for _, blk := range []byte{0x00, 0x38, 0x7F, 0xFF} {
		var expected [TetherDrumBlockSize]byte
		for chunk := byte(0); chunk < 16; chunk++ {
			pkt := make([]byte, 4+TetherDrumChunkSize)
			pkt[0] = P_TETHER_DRUM
			pkt[1] = DRUM_OP_WRITE
			pkt[2] = blk
			pkt[3] = chunk
			for i := 0; i < TetherDrumChunkSize; i++ {
				val := byte((int(blk)*31 + int(chunk)*17 + i) & 0xFF)
				pkt[4+i] = val
				expected[int(chunk)*TetherDrumChunkSize+i] = val
			}
			HandleTetherDrum(pkt, ch)
		}

		seq := blk ^ 0xA5
		HandleTetherDrum([]byte{P_TETHER_DRUM, DRUM_OP_FLUSH, blk, seq}, ch)
		select {
		case ack := <-ch:
			wantAck := []byte{P_TETHER_DRUM, DRUM_OP_FLUSH_ACK, blk, seq}
			if !bytes.Equal(ack, wantAck) {
				t.Fatalf("block 0x%02X FLUSH_ACK mismatch: got %x, want %x", blk, ack, wantAck)
			}
		default:
			t.Fatalf("block 0x%02X: no FLUSH_ACK emitted", blk)
		}

		readSeq := blk ^ 0x5A
		HandleTetherDrum([]byte{P_TETHER_DRUM, DRUM_OP_READ_REQ, blk, readSeq}, ch)
		var reassembled [TetherDrumBlockSize]byte
		for chunk := byte(0); chunk < 16; chunk++ {
			select {
			case rpkt := <-ch:
				if len(rpkt) != 5+TetherDrumChunkSize ||
					rpkt[0] != P_TETHER_DRUM ||
					rpkt[1] != DRUM_OP_READ_DATA ||
					rpkt[2] != blk ||
					rpkt[3] != chunk ||
					rpkt[4] != readSeq {
					t.Fatalf("block 0x%02X chunk %d header mismatch: %x", blk, chunk, rpkt[:5])
				}
				copy(reassembled[int(chunk)*TetherDrumChunkSize:], rpkt[5:])
			default:
				t.Fatalf("block 0x%02X: missing READ_DATA chunk %d", blk, chunk)
			}
		}
		if reassembled != expected {
			t.Fatalf("block 0x%02X round-trip payload mismatch", blk)
		}
	}
}

func TestCoco3_512K_And_2M_MmuAndGimeScreens(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mask    byte
		ramSize uint
	}{
		{"512K", 0x3F, 512 * 1024},
		{"2M", 0xFF, 2 * 1024 * 1024},
	} {
		c3 := new(Coco3Ram)
		c3.gimeRomMode = true
		c3.mmu256K = true
		c3.mmuMask = tc.mask
		the_ram = c3
		SamBits = 0
		SamPoke1(0xFFC9) // F1=1 -> $0400

		if c3.RamSize() != tc.ramSize {
			t.Fatalf("%s: RamSize() = %d, want %d", tc.name, c3.RamSize(), tc.ramSize)
		}
		// In both 512K and 2M CoCo 3 modes, Block $3F I/O shadow lives at 0x7FF00 (never 0x1FFF00 in Block $FF!).
		if c3.IoPhys() != 0x7FF00 {
			t.Fatalf("%s: IoPhys() = 0x%06X, want 0x07FF00", tc.name, c3.IoPhys())
		}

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

		// WIDTH 32 (COCO=1): Bank $38 -> physical 0x70400 in both 512K and 2M!
		c3.Poke1(0xFF90, 0xC8)
		c3.Poke1(0xFF91, 0x00)
		c3.Poke1(0x0400, 0xAF) // blue SG4 block
		if c3.PPeek1(0x70400) != 0xAF {
			t.Fatalf("%s: WIDTH 32 write missed 0x70400 (got 0x%02X)", tc.name, c3.PPeek1(0x70400))
		}
		c3.Poke1(0xFFA0, 0x01)
		frame32 := GetScreenForWebsocket()
		if frame32[9] != 50 || frame32[10] != 80 || frame32[11] != 220 {
			t.Errorf("%s: WIDTH 32 pixel 0 expected Blue (50,80,220), got RGB(%d,%d,%d)",
				tc.name, frame32[9], frame32[10], frame32[11])
		}
		c3.Poke1(0xFFA0, 0x38)

		// Native GIME HSCREEN 2 ($FF9D=$C0 -> physical 0x60000 via Task 1 $30):
		c3.Poke1(0xFF90, 0x4C)
		c3.Poke1(0xFF98, 0x80)
		c3.Poke1(0xFF99, 0x1E)
		c3.Poke1(0xFF9D, 0xC0)
		c3.Poke1(0xFF9E, 0x00)
		c3.Poke1(0xFF91, 0x01)
		c3.Poke1(0x2000, 0x32)
		c3.Poke1(0xFF91, 0x00)
		if c3.PPeek1(0x60000) != 0x32 {
			t.Fatalf("%s: HSCREEN 2 write missed 0x60000 (got 0x%02X)", tc.name, c3.PPeek1(0x60000))
		}
		frameHs2 := GetScreenForWebsocket()
		if frameHs2[9] != 220 || frameHs2[10] != 50 || frameHs2[11] != 50 {
			t.Errorf("%s: HSCREEN 2 pixel 0 expected Red (220,50,50), got RGB(%d,%d,%d)",
				tc.name, frameHs2[9], frameHs2[10], frameHs2[11])
		}

		// In 2MB mode, verify NitrOS-9 Level 2 GrfDrv/Co3HiRes 512 KB video bank select ($FF9B = 0..3):
		// GrfDrv allocates /Term near the top of 2 MB RAM (e.g. Block $FE = 0x1FC000: $FF9B=3, $FF9D=$F8, $FF9E=$00),
		// even when Block $3E (0x07C000, bank 0) contains unrelated ROM/program bytes!
		if tc.mask == 0xFF {
			c3.trackRam[0x07C000] = '?'
			c3.trackRam[0x07C001] = 0x1F // bogus colorful attr in bank 0
			c3.Poke1(0xFF98, 0x03)       // GIME text mode
			c3.Poke1(0xFF99, 0x15)       // 80x24 attributed text
			c3.Poke1(0xFF9B, 0x03)       // 512 KB video bank 3 (+0x180000)
			c3.Poke1(0xFF9D, 0xF8)       // +0x7C000 -> 0x1FC000 (Block $FE)
			c3.Poke1(0xFF9E, 0x00)
			c3.Poke1(0xFFB2, 11)         // bg slot 2 = blue (50, 80, 220)
			c3.Poke1(0xFFBB, 63)         // fg slot 8+3 = white (240, 240, 240)
			c3.trackRam[0x1FC000] = 'x'
			c3.trackRam[0x1FC001] = (3 << 3) | 2 // white on blue

			if got := gimeVideoBase(); got != 0x1FC000 {
				t.Fatalf("2M gimeVideoBase() = 0x%06X, want 0x1FC000", got)
			}
			frame2m := GetScreenForWebsocket()
			fgOff := 9 + (3*640+1)*3
			if frame2m[fgOff] != 240 || frame2m[fgOff+1] != 240 || frame2m[fgOff+2] != 240 {
				t.Errorf("2M $FF9B=3 text fg expected white (240,240,240), got RGB(%d,%d,%d)",
					frame2m[fgOff], frame2m[fgOff+1], frame2m[fgOff+2])
			}
			if frame2m[9] != 50 || frame2m[10] != 80 || frame2m[11] != 220 {
				t.Errorf("2M $FF9B=3 text bg expected blue (50,80,220), got RGB(%d,%d,%d)",
					frame2m[9], frame2m[10], frame2m[11])
			}
		}
	}
}
