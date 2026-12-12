package main

import (
	"log"
	"sync"
)

const (
	P_TETHER_DRUM = 185

	DRUM_OP_RESET     = 1 // Pico -> Tether: [185, 1, nblk_hi, nblk_lo]
	DRUM_OP_WRITE     = 2 // Pico -> Tether: [185, 2, blk, chunk(0..15), 512B]
	DRUM_OP_FLUSH     = 3 // Pico -> Tether: [185, 3, blk, seq]
	DRUM_OP_FLUSH_ACK = 4 // Tether -> Pico: [185, 4, blk, seq]
	DRUM_OP_READ_REQ  = 5 // Pico -> Tether: [185, 5, blk, seq]
	DRUM_OP_READ_DATA = 6 // Tether -> Pico: [185, 6, blk, chunk(0..15), seq, 512B]

	TetherDrumBlockSize = 8192
	TetherDrumChunkSize = 512
	TetherDrumNumBlocks = 256
	TetherDrumSize      = TetherDrumNumBlocks * TetherDrumBlockSize // 2 MB
)

var (
	tetherDrumMu        sync.RWMutex
	TetherDrum          [TetherDrumSize]byte
	tetherDrumWriteMask [TetherDrumNumBlocks]uint16
	tetherDrumWrites    uint64
	tetherDrumFlushes   uint64
	tetherDrumReads     uint64
)

func ResetTetherDrum(numBlocks int) {
	tetherDrumMu.Lock()
	clear(TetherDrum[:])
	clear(tetherDrumWriteMask[:])
	tetherDrumWrites = 0
	tetherDrumFlushes = 0
	tetherDrumReads = 0
	tetherDrumMu.Unlock()
	if numBlocks > 0 {
		log.Printf("tether-drum: reset (%d blocks = %d KB backing store ready)", numBlocks, numBlocks*8)
	}
}

func ReadTetherDrumSlice(offset, length int) []byte {
	out := make([]byte, length)
	if offset < 0 || length <= 0 || offset >= TetherDrumSize {
		return out
	}
	end := offset + length
	if end > TetherDrumSize {
		end = TetherDrumSize
	}
	tetherDrumMu.RLock()
	copy(out, TetherDrum[offset:end])
	tetherDrumMu.RUnlock()
	return out
}

func HandleTetherDrum(pkt []byte, channelToPico chan []byte) {
	if len(pkt) < 2 || pkt[0] != P_TETHER_DRUM {
		return
	}
	switch pkt[1] {
	case DRUM_OP_RESET:
		nblks := 0
		if len(pkt) >= 4 {
			nblks = (int(pkt[2]) << 8) | int(pkt[3])
		}
		ResetTetherDrum(nblks)
		if (nblks == 16 || nblks == 32 || nblks == 64 || nblks == 256) && the_ram != nil {
			if c3, ok := the_ram.(*Coco3Ram); ok {
				c3.mmuMask = byte(nblks - 1)
				c3.mmu256K = nblks >= 32
			}
		}

	case DRUM_OP_WRITE:
		if len(pkt) < 4+TetherDrumChunkSize {
			return
		}
		blk := int(pkt[2])
		chunk := int(pkt[3])
		if chunk >= 16 {
			return
		}
		off := blk*TetherDrumBlockSize + chunk*TetherDrumChunkSize
		tetherDrumMu.Lock()
		if chunk == 0 {
			tetherDrumWriteMask[blk] = 0
		}
		copy(TetherDrum[off:off+TetherDrumChunkSize], pkt[4:4+TetherDrumChunkSize])
		tetherDrumWriteMask[blk] |= uint16(1) << uint(chunk)
		tetherDrumWrites++
		tetherDrumMu.Unlock()

		// Keep Coco3Ram shadow RAM synchronized with swapped-out chunks (preserving IoPhys shadow page).
		if c3, ok := the_ram.(*Coco3Ram); ok {
			io := int(c3.IoPhys())
			end := off + TetherDrumChunkSize
			if end <= len(c3.trackRam) && (end <= io || off >= io+256) {
				copy(c3.trackRam[off:end], pkt[4:4+TetherDrumChunkSize])
			}
		}

	case DRUM_OP_FLUSH:
		if len(pkt) < 4 {
			return
		}
		blk := pkt[2]
		seq := pkt[3]
		tetherDrumMu.Lock()
		gotMask := tetherDrumWriteMask[blk]
		if gotMask != 0xFFFF {
			tetherDrumMu.Unlock()
			log.Printf("tether-drum: incomplete write blk=$%02X seq=%d mask=$%04X (withholding ACK for retry)", blk, seq, gotMask)
			return
		}
		tetherDrumWriteMask[blk] = 0
		tetherDrumFlushes++
		tetherDrumMu.Unlock()
		if channelToPico != nil {
			channelToPico <- []byte{P_TETHER_DRUM, DRUM_OP_FLUSH_ACK, blk, seq}
		}

	case DRUM_OP_READ_REQ:
		if len(pkt) < 4 {
			return
		}
		blk := int(pkt[2])
		seq := pkt[3]
		base := blk * TetherDrumBlockSize
		var blockCopy [TetherDrumBlockSize]byte
		tetherDrumMu.Lock()
		copy(blockCopy[:], TetherDrum[base:base+TetherDrumBlockSize])
		tetherDrumReads++
		tetherDrumMu.Unlock()

		if channelToPico != nil {
			for chunk := 0; chunk < 16; chunk++ {
				resp := make([]byte, 5+TetherDrumChunkSize)
				resp[0] = P_TETHER_DRUM
				resp[1] = DRUM_OP_READ_DATA
				resp[2] = byte(blk)
				resp[3] = byte(chunk)
				resp[4] = seq
				copy(resp[5:], blockCopy[chunk*TetherDrumChunkSize:(chunk+1)*TetherDrumChunkSize])
				channelToPico <- resp
			}
		}
	}
}
