#pragma once
// tether_drum_usb.h -- RP2350B Core-0 USB COBS swap service and PicoRPC `get-guest-ram` handler for TetherDrum.
// Included by `tfr911h/main.cpp` and `centipede32z/main.cpp` after `ram`, `usb_packet_buf`, `coro.h`, and `deep_mmu.h`.

static inline void drum_send_reset_usb(uint16_t num_blocks) {
  if (!usb_tether_ok()) return;
  // Drain any stale TetherDrum packets from a previous run.
  while (true) {
    std::string* stale = usb_packet_buf.Yoink([](std::string* s) {
      return s && s->size() >= 1 && (uint8_t)(*s)[0] == P_TETHER_DRUM;
    });
    if (!stale) break;
    delete stale;
  }
  uint8_t pkt[4] = {
    P_TETHER_DRUM,
    DRUM_OP_RESET,
    (uint8_t)(num_blocks >> 8),
    (uint8_t)(num_blocks & 0xFFu),
  };
  CobsEncodeAndTransmit(pkt, sizeof(pkt), [](int ch) { putchar_raw(ch); });
}

static inline void drum_init(uint8_t mask, bool pin_block0 = true) {
  g_deep_mmu_mask = mask;
  g_deep_fe_base = drum_init_tables(mask, pin_block0, DRUM_MAX_FRAMES);
#if USE_TETHER_DRUM
  if (mask > 0x1Fu) {
    drum_send_reset_usb((uint16_t)mask + 1u);
  }
#endif
}

#if USE_TETHER_DRUM

// Ensure `blk` (`0..g_deep_mmu_mask`) is resident in SRAM on Core 0, swapping an LRU victim over USB if needed.
static inline int drum_ensure_block_core0(Coro* self, uint8_t blk, uint32_t extra_protected_mask = 0) {
  blk = (uint8_t)(blk & g_deep_mmu_mask);
  int f = drum_touch_or_alloc_sram(blk);
  if (f >= 0) {
    return f;
  }

  // Pick a victim frame: either a remaining virgin frame (when `blk` was previously evicted to drum)
  // or the least-recently-used unprotected frame.
  int victim = -1;
  if (g_next_free_frame < g_drum_free_limit) {
    victim = (int)(g_next_free_frame++);
  } else {
    victim = drum_pick_lru_victim(deep65280_mmu, g_gime_mmu_enabled, g_deep_mmu_mask, extra_protected_mask);
  }
  if (victim < 0) {
    return 0;  // Should never happen: <= 23 active+pinned blocks out of 32 frames.
  }

  uint8_t vf = (uint8_t)victim;
  uint16_t old_blk16 = g_frame_to_block[vf];

  // 1. Write back `old_blk` to Go `tether` (`TetherDrum`) if dirty, waiting for `DRUM_OP_FLUSH_ACK`.
  if (old_blk16 != DRUM_NO_BLOCK) {
    uint8_t old_blk = (uint8_t)old_blk16;
    if (g_frame_dirty[vf]) {
      uint8_t seq = ++g_drum_seq;
      uint8_t wpkt[4 + 512];
      wpkt[0] = P_TETHER_DRUM;
      wpkt[1] = DRUM_OP_WRITE;
      wpkt[2] = old_blk;

      while (true) {
        bool waited_disconnect = false;
        while (!usb_tether_ok()) {
          waited_disconnect = true;
          if (self) coro_yield(self);
          else PumpUsbCobs();
        }
        if (waited_disconnect) {
          if (self) coro_yield(self);
          else PumpUsbCobs();
        }
        const byte* src = &ram[(uint32_t)vf << 13];
        // Drain any stale P_TETHER_DRUM packets before transmitting so usb_packet_buf never clogs.
        while (true) {
          std::string* stale = usb_packet_buf.Yoink([](std::string* s) {
            return s && !s->empty() && (uint8_t)(*s)[0] == P_TETHER_DRUM;
          });
          if (!stale) break;
          delete stale;
        }
        for (uint8_t chunk = 0; chunk < 16; chunk++) {
          wpkt[3] = chunk;
          memcpy(wpkt + 4, src + ((uint32_t)chunk << 9), 512);
          CobsEncodeAndTransmit(wpkt, sizeof(wpkt), [](int ch) { putchar_raw(ch); });
          if ((chunk & 1u) == 1u) {
            if (self) coro_yield(self);
            else PumpUsbCobs();
          }
        }
        uint8_t fpkt[4] = {P_TETHER_DRUM, DRUM_OP_FLUSH, old_blk, seq};
        CobsEncodeAndTransmit(fpkt, sizeof(fpkt), [](int ch) { putchar_raw(ch); });

        uint64_t deadline_us = time_us_64() + 1500000ULL;
        bool acked = false;
        while (time_us_64() < deadline_us) {
          // Consume ALL P_TETHER_DRUM packets (discarding any stale seq) so retries never fill usb_packet_buf.
          std::string* pkt = usb_packet_buf.Yoink([](std::string* s) {
            return s && !s->empty() && (uint8_t)(*s)[0] == P_TETHER_DRUM;
          });
          if (pkt) {
            bool match = pkt->size() >= 4 &&
                         (uint8_t)(*pkt)[1] == DRUM_OP_FLUSH_ACK &&
                         (uint8_t)(*pkt)[2] == old_blk &&
                         (uint8_t)(*pkt)[3] == seq;
            delete pkt;
            if (match) {
              acked = true;
              break;
            }
            continue;
          }
          if (self) coro_yield(self);
          else PumpUsbCobs();
        }
        if (acked) break;
        seq = ++g_drum_seq;
      }

      g_block_ever_evicted[old_blk >> 3] |= (uint8_t)(1u << (old_blk & 7u));
      g_drum_swap_outs++;
    }
    g_block_to_frame[old_blk] = DRUM_NO_FRAME;
    g_frame_to_block[vf] = DRUM_NO_BLOCK;
    g_frame_dirty[vf] = 0;
  }

  // 2. Populate `vf` with `blk`: zero-fill if never evicted to drum, else stream 16 x 512B from `TetherDrum`.
  byte* dst = &ram[(uint32_t)vf << 13];
  if ((g_block_ever_evicted[blk >> 3] & (uint8_t)(1u << (blk & 7u))) == 0) {
    memset(dst, 0, 8192);
  } else {
    uint8_t seq = ++g_drum_seq;
    while (true) {
      bool waited_disconnect = false;
      while (!usb_tether_ok()) {
        waited_disconnect = true;
        if (self) coro_yield(self);
        else PumpUsbCobs();
      }
      if (waited_disconnect) {
        if (self) coro_yield(self);
        else PumpUsbCobs();
      }
      while (true) {
        std::string* stale = usb_packet_buf.Yoink([](std::string* s) {
          return s && !s->empty() && (uint8_t)(*s)[0] == P_TETHER_DRUM;
        });
        if (!stale) break;
        delete stale;
      }
      uint8_t rpkt[4] = {P_TETHER_DRUM, DRUM_OP_READ_REQ, blk, seq};
      CobsEncodeAndTransmit(rpkt, sizeof(rpkt), [](int ch) { putchar_raw(ch); });

      uint16_t got_mask = 0;
      uint64_t deadline_us = time_us_64() + 1500000ULL;
      while (got_mask != 0xFFFFu && time_us_64() < deadline_us) {
        // Consume ALL P_TETHER_DRUM packets (discarding any stale seq) so retries never fill usb_packet_buf.
        std::string* pkt = usb_packet_buf.Yoink([](std::string* s) {
          return s && !s->empty() && (uint8_t)(*s)[0] == P_TETHER_DRUM;
        });
        if (pkt) {
          if (pkt->size() >= 5 + 512 &&
              (uint8_t)(*pkt)[1] == DRUM_OP_READ_DATA &&
              (uint8_t)(*pkt)[2] == blk &&
              (uint8_t)(*pkt)[4] == seq) {
            uint8_t chunk = (uint8_t)(*pkt)[3];
            if (chunk < 16) {
              memcpy(dst + ((uint32_t)chunk << 9), pkt->data() + 5, 512);
              got_mask |= (uint16_t)(1u << chunk);
            }
          }
          delete pkt;
          continue;
        }
        if (self) coro_yield(self);
        else PumpUsbCobs();
      }
      if (got_mask == 0xFFFFu) break;
      seq = ++g_drum_seq;
    }
    g_drum_swap_ins++;
  }

  g_block_to_frame[blk] = vf;
  g_frame_to_block[vf] = blk;
  drum_touch_frame_sram(vf);
  return (int)vf;
}

// Core-0 handler for `FG2BG_DRUM_SYNC`: swaps in every block mapped by Task 0, Task 1, and (if !MMUEN) $38..$3F,
// refreshes `task_mmu_base[]` / `active_mmu_blk[]`, and releases Core 1 (`g_drum_sync_status = 0`).
static inline void drum_service_bg(Coro* self) {
  if (g_drum_sync_status.load(std::memory_order_acquire) >= 0) {
    return;
  }
  if (unlikely(g_lru_clock >= 0xF0000000u)) {
    drum_lru_clock_wrap();
  }
  uint32_t newly_loaded_mask = 0;
  for (int t = 0; t < 2; t++) {
    for (int s = 0; s < 8; s++) {
      uint8_t blk = (uint8_t)(deep65280_mmu[t][s] & g_deep_mmu_mask);
      int f = drum_ensure_block_core0(self, blk, newly_loaded_mask);
      if (f >= 0 && f < DRUM_MAX_FRAMES) {
        newly_loaded_mask |= (1u << f);
      }
    }
  }
  if (!g_gime_mmu_enabled) {
    for (int s = 0; s < 8; s++) {
      uint8_t blk = (uint8_t)((0x38 + s) & g_deep_mmu_mask);
      int f = drum_ensure_block_core0(self, blk, newly_loaded_mask);
      if (f >= 0 && f < DRUM_MAX_FRAMES) {
        newly_loaded_mask |= (1u << f);
      }
    }
  }

  // Ensure any block targeted by deferred unmapped-slot writes is resident, then replay writes!
  uint8_t dw_cnt = g_drum_deferred_write_count;
  for (uint8_t i = 0; i < dw_cnt; i++) {
    uint8_t blk = (uint8_t)(g_drum_deferred_writes[i].blk & g_deep_mmu_mask);
    int f = drum_ensure_block_core0(self, blk, newly_loaded_mask);
    if (f >= 0 && f < DRUM_MAX_FRAMES) {
      newly_loaded_mask |= (1u << f);
    }
  }
  if (dw_cnt > 0) {
    drum_replay_deferred_writes(ram, g_deep_mmu_mask);
  } else {
    g_drum_unmapped_slots = 0;
  }

  update_task_mmu();
  __dmb();
  g_drum_sync_status.store(0, std::memory_order_release);
}

#else  // !USE_TETHER_DRUM

static inline void drum_service_bg(Coro*) {}

#endif  // USE_TETHER_DRUM

// PicoRPC `get-guest-ram`: reads up to 1024 bytes within a single 8 KB guest block `[offset .. offset+n)`.
//   - If the block is resident in RP2350B SRAM (`frame < 32`), returns `resp.handle = 1` and `resp.data`.
//   - If the block is non-resident (`DRUM_NO_FRAME`), returns `resp.handle = 0`, `resp.size = n`, and empty
//     `resp.data` so Go `tether` reads the authoritative bytes directly out of its local `TetherDrum` array!
static inline bool drum_handle_get_guest_ram(const pcb::RpcRequest& req, pcb::RpcResponse& resp) {
  if (req.method != "get-guest-ram") return false;
  uint32_t off = (req.offset > 0) ? (uint32_t)req.offset : 0u;
  uint32_t max_len = (req.length > 0) ? (uint32_t)req.length : 1024u;
  if (max_len > 1024u) max_len = 1024u;

  if (!g_deep_mmu_active) {
    uint32_t ram_sz = sizeof(ram);
    if (off >= ram_sz) {
      resp.status = 0;
      resp.handle = 1;
      resp.size = 0;
      resp.data.clear();
      return true;
    }
    uint32_t n = ram_sz - off;
    if (n > max_len) n = max_len;
    resp.status = 0;
    resp.handle = 1;
    resp.size = (int)n;
    resp.data.assign((const char*)&ram[off], n);
    return true;
  }

  uint32_t guest_sz = ((uint32_t)g_deep_mmu_mask + 1u) << 13;
  if (off >= guest_sz) {
    resp.status = 0;
    resp.handle = 1;
    resp.size = 0;
    resp.data.clear();
    return true;
  }
  uint32_t rem_in_blk = 8192u - (off & 0x1FFFu);
  uint32_t n = max_len < rem_in_blk ? max_len : rem_in_blk;
  uint8_t blk = (uint8_t)((off >> 13) & g_deep_mmu_mask);
  uint8_t f = drum_block_frame(blk);

  resp.status = 0;
  resp.size = (int)n;
  if (f < DRUM_MAX_FRAMES) {
    resp.handle = 1;
    uint32_t phys = ((uint32_t)f << 13) | (off & 0x1FFFu);
    resp.data.assign((const char*)&ram[phys], n);
  } else {
    resp.handle = 0;
    resp.data.clear();
  }
  return true;
}
