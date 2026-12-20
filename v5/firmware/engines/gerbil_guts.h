#pragma once
// gerbil_guts.h -- Gerbil PIO bus-cycle engines for Centipede 32z (core 1 foreground, IN_RAM).
//
// Spec section 5.5 / 7 / Appendix C:
// Mirrors `firmware/engines/guts.h` (Hamster) for the CoCo 40-pin cartridge bus (`gerbil.pio`),
// instantiated into dedicated IN_RAM core-1 loops with zero per-cycle engine branches:
//   - gerbil_sam64k_foreground      (CoCo 2 64 KB RAM substitution + Disk 1.1 ROM + floppy + IODriveMask)
//   - gerbil_gime_foreground        (CoCo 3 128K/256K MMU + GIME + Palette + ROM/OS + IODriveMask)
//   - gerbil_gep9_foreground        (Hatvan 256-byte paged Gep9MMU + RTI TaskFuse + capability-gated IODriveMask)
//   - gerbil_io_foreground          (Pure I/O cartridge engine for real CoCo 3 + IODriveMask)
//   - gerbil_centiscope_foreground  (Strictly passive CoCo 1/2/3 bus logic analyzer: never drives SLENB# or D0..D7)
//
// Core 1 runs strictly out of SRAM with zero calls into XIP flash (`scripts/check-core1-sram.sh -s`).

#ifndef GERBIL_HIGH_WATERMARK
#define GERBIL_HIGH_WATERMARK 700
#endif
#ifndef GERBIL_LOW_WATERMARK
#define GERBIL_LOW_WATERMARK 250
#endif

// Dedicated SRAM ROM staging arrays outside `ram[256 * 1024]` so all 32 x 8 KB frames of `ram[]`
// remain available as pure 256 KB guest RAM in CoCo 3 / NitrOS-9 Level 2 modes while Core 1 reads
// Disk 1.1 ROM and CoCo 3 ROM from zero-wait-state SRAM.
// sram_coco3_rom[32 KB] and sram_disk11_rom[8 KB] live in g_engine_sram_overlay (gep9_mmu.h),
// mutually exclusive with gep9_mmu so both boards save 40 KB of SRAM for heap.

// Shared foreground state configured on core 0 before `BG2FG_EXIT_CONSOLE`:
volatile bool SamTyBit = false;
volatile bool SamP1Bit = false;
volatile byte g_pia0_ff02 = 0xFF;
volatile uint16_t g_sam_bits = 0;
volatile byte g_pia1_ff22 = 0x00;
volatile byte g_pia1_crb = 0x34;
volatile uint32_t g_fg2bg_push_fail = 0;
bool g_sam64k_ram_enabled = true;
bool g_disk11_rom_enabled = false;
bool g_floppy_enabled = false;
bool g_gime_rom_mode = false;
bool fg_halt_for_flow_control = false;
bool fg_halt_active = false;
volatile uint nmi_fuse = 0;
volatile uint cart_fuse = 0;

struct CycleRecord {
  uint16_t abus;
  uint8_t dbus;
  uint8_t flags;  // bit 0: reading
};
volatile CycleRecord g_cycle_history[256];
volatile uint8_t g_cycle_history_idx = 0;
volatile bool g_freeze_cycles = false;

FORCE_INLINE void IN_RAM GerbilAssertHalt() {
  gpio_set_dir(G_HALT, GPIO_OUT);
  gpio_put(G_LED, 1);
  fg_halt_active = true;
}

FORCE_INLINE void IN_RAM GerbilReleaseHalt() {
  gpio_set_dir(G_HALT, GPIO_IN);
  gpio_put(G_LED, 0);
  fg_halt_active = false;
  fg_halt_for_flow_control = false;
}

FORCE_INLINE void IN_RAM GerbilAssertCart() {
  gpio_set_dir(G_CART, GPIO_OUT);
  cart_fuse = 6;
}

FORCE_INLINE bool IN_RAM GerbilEmuDskWantsHalt() {
  if (likely(!emudsk_dma_busy)) return false;
  if (emudsk_bra_phase >= 2) {
    int8_t st = g_emudsk_req.status.load(std::memory_order_acquire);
    if (st >= 0) {
      emudsk_status = (byte)st;
      emudsk_dma_busy = false;
      return false;
    }
  }
  return true;
}

FORCE_INLINE bool IN_RAM GerbilDrumWantsHalt() {
#if USE_TETHER_DRUM
  if (likely(!g_drum_halt_pending)) return false;
  if (g_drum_req_sent && g_drum_sync_status.load(std::memory_order_acquire) >= 0) {
    g_drum_halt_pending = false;
    g_drum_req_sent = false;
    return false;
  }
  return true;
#else
  return false;
#endif
}

FORCE_INLINE void IN_RAM GerbilFlowControlCheck(bool check_fifo) {
  if (check_fifo) {
    uint sz = fg2bg.size();
    if (!fg_halt_for_flow_control) {
      if (sz >= GERBIL_HIGH_WATERMARK) {
        fg_halt_for_flow_control = true;
      }
    } else {
      if (sz <= GERBIL_LOW_WATERMARK) {
        fg_halt_for_flow_control = false;
      }
    }
  }
  bool want_halt = fg_halt_for_flow_control ||
                   GerbilDrumWantsHalt() ||
                   GerbilEmuDskWantsHalt() ||
                   (unlikely(g_floppy_enabled) && FloppyImpl::WantsHalt());
  if (want_halt != fg_halt_active) {
    if (want_halt) {
      GerbilAssertHalt();
    } else {
      GerbilReleaseHalt();
    }
  }
}

FORCE_INLINE void IN_RAM GerbilPushChore(uint32_t chore) {
  if (unlikely(!fg2bg.push(chore))) {
    g_fg2bg_push_fail++;
  }
}

FORCE_INLINE void IN_RAM GerbilPushRead(uint abus, byte dbus) {
  if (abus != 0xFFFF) {
    GerbilPushChore(((uint)FG2BG_READ << 24) | (abus << 8) | dbus);
  }
}

FORCE_INLINE void IN_RAM GerbilPushWrite(uint abus, byte dbus) {
  GerbilPushChore(((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus);
}

FORCE_INLINE void IN_RAM ShadowSamAndPiaWrite(uint abus, byte dbus) {
  const bool shadow_low64k = !g_deep_mmu_active && !g_gime_rom_mode;
  if ((abus & 0xFFE3u) == 0xFF02u) {
    g_pia0_ff02 = dbus;
    if (shadow_low64k) ram[0xFF02] = dbus;
  } else if ((abus & 0xFFE3u) == 0xFF23u) {
    g_pia1_crb = dbus;
    if (shadow_low64k) ram[0xFF23] = dbus;
  } else if ((abus & 0xFFE3u) == 0xFF22u) {
    if (g_pia1_crb & 0x04u) {
      g_pia1_ff22 = dbus;
      if (shadow_low64k) ram[0xFF22] = dbus;
    }
  } else if (abus >= 0xFFC0u && abus <= 0xFFDFu) {
    if (shadow_low64k) ram[abus] = dbus;
    uint bit = (abus - 0xFFC0u) >> 1;
    if (abus & 1u) {
      g_sam_bits = (uint16_t)(g_sam_bits | (1u << bit));
    } else {
      g_sam_bits = (uint16_t)(g_sam_bits & ~(1u << bit));
    }
    switch (abus & 0xFFu) {
      case 0xD4: SamP1Bit = false; break;
      case 0xD5: SamP1Bit = true;  break;
      case 0xDE: SamTyBit = false; break;
      case 0xDF: SamTyBit = true;  break;
      default: break;
    }
  }
}

// ═══════════════════════════════════════════════════════════════════
// Four Gerbil Bus Policies
// ═══════════════════════════════════════════════════════════════════

// 1. gerbil_sam64k: CoCo 2 64 KB RAM substitution + Disk 1.1 ROM + floppy + keyboard injector + IODriveMask.
//    Serves `on coco2 run rsbasic for coco2`, DECB preload, and `on coco2 run nitros9l1 for flat65280`.
struct GerbilSam64kPolicy {
  static constexpr bool kHasGimeTimer = false;
  static constexpr bool kHasDrumMmu = false;

  static FORCE_INLINE bool Read(uint, uint abus, byte& dbus) {
    if (likely(abus < 0x8000u)) {
      if (likely(g_sam64k_ram_enabled)) {
        dbus = ram[abus + ((!SamTyBit && SamP1Bit) ? 0x8000u : 0u)];
        return true;
      }
      return false;
    }

    if (likely(abus < 0xFF00u)) {
      if (SamTyBit && g_sam64k_ram_enabled) {
        dbus = ram[abus];
        return true;
      }
      // Decode $C000..$DFFF directly from `abus` (on CoCo 2, SAM gates CTS# with E, after rising Q).
      if (g_disk11_rom_enabled && 0xC000u <= abus && abus < 0xE000u) {
        dbus = sram_disk11_rom[abus - 0xC000u];
        return true;
      }
      return false;
    }

    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (IoIsDriven(lo)) {
      IOReader fn = IOReaders[lo];
      dbus = fn ? fn(abus) : 0xFF;
      return true;
    }
    if (unlikely(keyboard_injector::active && (abus & 0xFFE3u) == 0xFF00u)) {
      dbus = keyboard_injector::probe_table[keyboard_injector::active_table_idx][g_pia0_ff02];
      return true;
    }
    if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u)) {
      FloppyImpl::ReadScsFloppy(abus, dbus);
      return true;
    }
    return false;
  }

  static FORCE_INLINE void Write(uint, uint abus, byte dbus) {
    if (likely(abus < 0x8000u)) {
      ram[abus + ((!SamTyBit && SamP1Bit) ? 0x8000u : 0u)] = dbus;
      return;
    }
    if (likely(abus < 0xFF00u)) {
      ram[abus] = dbus;
      return;
    }

    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (IoIsDriven(lo)) {
      IOWriter fn = IOWriters[lo];
      if (fn) fn(abus, dbus);
      return;
    }
    if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u)) {
      ram[abus] = dbus;
      FloppyImpl::WriteScsFloppy(abus, dbus);
      return;
    }
    ShadowSamAndPiaWrite(abus, dbus);
  }
};

// 2. gerbil_gime: CoCo 3 128 KB / 256 KB MMU + GIME + Palette + ROM/OS + floppy + keyboard injector + IODriveMask.
//    Serves `on coco2 run rsbasic for coco3` ("Become CoCo 3"), `nitros9l2` (`deep65280`, `jamesbrown`, `coco3`), and `fuzix`.
struct GerbilGimePolicy {
  static constexpr bool kHasGimeTimer = true;
  static constexpr bool kHasDrumMmu = (USE_TETHER_DRUM != 0);

  static FORCE_INLINE uint32_t TranslateAddr(uint abus) {
    if (unlikely(abus >= 0xFE00u)) {
      // Constant $FE00..$FEFF page when MC3 (g_gime_init0 bit 3) is set or in OS mode.
      if (!g_gime_rom_mode || (g_gime_init0 & 0x08u) != 0) {
        return g_deep_fe_base | (abus & 0x1FFFu);
      }
    }
    return task_mmu_base[(abus >> 13) & 7u] | (abus & 0x1FFFu);
  }

  static FORCE_INLINE bool Read(uint, uint abus, byte& dbus) {
    if (likely(abus < 0xFF00u)) {
      if (g_gime_rom_mode && !SamTyBit && (abus < 0xFE00u || (g_gime_init0 & 0x08u) == 0)) {
        // Real TCC1014 GIME maps ROM into logical blocks $3C..$3F when TY=0 ($FFDE),
        // while all other blocks (including $7C..$7F, $BC..$BF, $FC..$FF in 2M mode) read RAM!
        uint8_t blk = active_mmu_blk[(abus >> 13) & 7u];
        uint8_t rom_blk0 = (uint8_t)(0x3Cu & g_deep_mmu_mask);
        uint8_t rel_blk = (uint8_t)(blk - rom_blk0);
        if (rel_blk < 4u) {
          uint32_t rom_off = ((uint32_t)rel_blk << 13) | (abus & 0x1FFFu);
          if (rom_off < 0x7E00u) {
            if (g_disk11_rom_enabled && (g_gime_init0 & 0x02u) == 0 &&
                0x4000u <= rom_off && rom_off < 0x6000u) {
              dbus = sram_disk11_rom[rom_off - 0x4000u];
            } else {
              dbus = sram_coco3_rom[rom_off];
            }
            return true;
          }
        }
      }
      dbus = ram[TranslateAddr(abus)];
      return true;
    }

    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (IoIsDriven(lo)) {
      IOReader fn = IOReaders[lo];
      dbus = fn ? fn(abus) : 0xFF;
      return true;
    }
    if (unlikely(keyboard_injector::active && (abus & 0xFFE3u) == 0xFF00u)) {
      dbus = keyboard_injector::probe_table[keyboard_injector::active_table_idx][g_pia0_ff02];
      return true;
    }
    if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u)) {
      FloppyImpl::ReadScsFloppy(abus, dbus);
      return true;
    }
    return false;
  }

  static FORCE_INLINE void Write(uint, uint abus, byte dbus) {
    if (likely(abus < 0xFF00u)) {
#if USE_TETHER_DRUM
      if (unlikely(g_drum_unmapped_slots != 0 && abus < 0xFE00u)) {
        if (drum_buffer_unmapped_write((uint16_t)abus, dbus, active_mmu_blk)) {
          return;
        }
      }
#endif
      // On CoCo 3 (just like CoCo 1/2 SAM), writes to $8000..$FDFF always go through the MMU
      // to underlying RAM even when TY=0 ($FFDE), enabling cold-boot ROM-to-RAM copy + patching,
      // and when TY=1 ($FFDF) both reads and writes access RAM (incl. $E0E1..$E0F0 MMU tables).
      uint32_t atrans = TranslateAddr(abus);
      ram[atrans] = dbus;
      // Mirror CoCo-compatible (COCO=1, BP=0) text writes in Block $38 to $0400..$05FF
      // so `tether --just-get-text` works without overwriting Block $00 in native GIME / NitrOS-9 L2!
      if (g_gime_rom_mode && (g_gime_init0 & 0x80u) != 0 && (g_gime_regs[8] & 0x80u) == 0 &&
          0x0400u <= abus && abus < 0x0600u &&
          active_mmu_blk[(abus >> 13) & 7u] == (uint8_t)(0x38u & g_deep_mmu_mask)) {
        ram[abus] = dbus;
      }
      return;
    }

    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (IoIsDriven(lo)) {
      IOWriter fn = IOWriters[lo];
      if (fn) fn(abus, dbus);
      return;
    }
    if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u)) {
      FloppyImpl::WriteScsFloppy(abus, dbus);
      return;
    }
    ShadowSamAndPiaWrite(abus, dbus);
  }
};

// 3. gerbil_gep9: Hatvan 256-byte paged Gep9MMU + RTI TaskFuse + capability-gated IODriveMask.
//    Serves `on coco2 run hatvan for coco2` and `on coco3 run hatvan for coco2`.
struct GerbilGep9Policy {
  static constexpr bool kHasGimeTimer = false;
  static constexpr bool kHasDrumMmu = false;

  static FORCE_INLINE bool Read(uint, uint abus, byte& dbus) {
    if (unlikely(gep9_mmu.task_fuse_step == 1)) {
      gep9_mmu.current_task = gep9_mmu.task_fuse_target;
      gep9_mmu.task_fuse_armed = false;
      gep9_mmu.task_fuse_step = 0;
    }

    if (likely(abus < 0xFF00u)) {
      dbus = *gep9_mmu.TranslateRead(gep9_mmu.current_task, (uint16_t)abus);
      if (unlikely(gep9_mmu.task_fuse_armed && gep9_mmu.task_fuse_step == 0 && dbus == 0x3Bu)) {
        gep9_mmu.task_fuse_step = 1;
      }
      return true;
    }

    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (lo >= 0xF0u) {
      if (abus != 0xFFFFu && (abus & 1u) == 0) {
        gep9_mmu.current_task = 0;
      }
      dbus = *gep9_mmu.TranslateVectorRead((uint16_t)abus);
      return true;
    }
    if (IoIsDriven(lo)) {
      if (gep9_mmu.current_task == 0 ||
          (gep9_mmu.task_flags[gep9_mmu.current_task] & 0x01u) != 0 ||
          ((uint16_t)(abus - gep9_embiggen_base) < 8u)) {
        IOReader fn = IOReaders[lo];
        dbus = fn ? fn(abus) : 0;
      } else {
        dbus = 0;
      }
      return true;
    }
    // Pass unclaimed $FF00..$FF3F (PIA) and $FFC0..$FFDF (SAM) to CoCo motherboard.
    return false;
  }

  static FORCE_INLINE void Write(uint, uint abus, byte dbus) {
    if (likely(abus < 0xFF00u)) {
      *gep9_mmu.TranslateWrite(gep9_mmu.current_task, (uint16_t)abus) = dbus;
      return;
    }
    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (lo >= 0xF0u) {
      if (gep9_mmu.current_task == 0) {
        *gep9_mmu.TranslateVectorWrite((uint16_t)abus) = dbus;
      }
      return;
    }
    if (IoIsDriven(lo)) {
      if (gep9_mmu.current_task == 0 ||
          (gep9_mmu.task_flags[gep9_mmu.current_task] & 0x01u) != 0 ||
          ((uint16_t)(abus - gep9_embiggen_base) < 8u)) {
        IOWriter fn = IOWriters[lo];
        if (fn) fn(abus, dbus);
      }
      return;
    }
    ShadowSamAndPiaWrite(abus, dbus);
  }
};

// 4. gerbil_io: Pure I/O cartridge engine for a real CoCo 3 (`on coco3 ...`).
//    Motherboard owns RAM, ROM, GIME, MMU, Palette, PIA, SAM, and Vectors; RP2350 drives only IODriveMask + floppy.
struct GerbilIoPolicy {
  static constexpr bool kHasGimeTimer = false;
  static constexpr bool kHasDrumMmu = false;

  static FORCE_INLINE bool Read(uint, uint abus, byte& dbus) {
    if (likely(abus < 0xFF00u)) {
      return false;
    }
    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (IoIsDriven(lo)) {
      IOReader fn = IOReaders[lo];
      dbus = fn ? fn(abus) : 0xFF;
      return true;
    }
    if (unlikely(keyboard_injector::active && (abus & 0xFFE3u) == 0xFF00u)) {
      dbus = keyboard_injector::probe_table[keyboard_injector::active_table_idx][g_pia0_ff02];
      return true;
    }
    if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u)) {
      FloppyImpl::ReadScsFloppy(abus, dbus);
      return true;
    }
    return false;
  }

  static FORCE_INLINE void Write(uint, uint abus, byte dbus) {
    if (likely(abus < 0xFF00u)) {
      // Passively shadow low 64K writes so `tether --just-get-text` can inspect screen memory.
      ram[abus] = dbus;
      return;
    }
    uint8_t lo = (uint8_t)(abus & 0xFFu);
    if (IoIsDriven(lo)) {
      IOWriter fn = IOWriters[lo];
      if (fn) fn(abus, dbus);
      return;
    }
    if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u)) {
      ram[abus] = dbus;
      FloppyImpl::WriteScsFloppy(abus, dbus);
      return;
    }
    ShadowSamAndPiaWrite(abus, dbus);
  }
};

// ═══════════════════════════════════════════════════════════════════
// Shared Gerbil PIO Handshake Template + 4 Instantiated IN_RAM Loops
// ═══════════════════════════════════════════════════════════════════

template <typename Policy>
FORCE_INLINE void GerbilForegroundLoop() {
  const PIO pio = pio0;
  constexpr uint sm = 0;
  // Defer `FG2BG_WRITE` FIFO push from write cycles (tight Phase-4 window) into the
  // next read cycle's post-put idle window (~700 ns slack) to eliminate atomic barriers
  // and Core-0 SRAM contention on the critical write->read path.
  uint32_t pending_write_chore = 0;

  while (true) {
    const uint signals = gerbil_program_get_word(pio, sm);
    const bool reading = ((signals & (1u << G_RW)) != 0);
    const uint abus = sio_hw->gpio_hi_in & 0xFFFFu;
    byte dbus = 0;

    if (likely(reading)) {
#if USE_TETHER_DRUM
      if constexpr (Policy::kHasDrumMmu) {
        if (unlikely(g_drum_halt_pending)) {
          if (g_drum_req_sent) {
            gerbil_program_put_word(pio, sm, 0x000u);
            dbus = (byte)gerbil_program_get_word(pio, sm);
          } else if (g_drum_bra_phase == 0 && abus < 0xFFF0u) {
            dbus = 0x20u;
            g_drum_bra_pc = (uint16_t)(abus + 1u);
            g_drum_bra_phase = 1;
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
          } else if (g_drum_bra_phase == 1 && abus == g_drum_bra_pc) {
            dbus = 0xFEu;
            g_drum_bra_phase = 0;  // Repeat `BRA -2` until CoCo 6809E enters hardware HALT
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
          } else {
            if (abus >= 0xFFF0u && abus != 0xFFFFu) g_drum_bra_phase = 2;
            if (Policy::Read(signals, abus, dbus)) {
              gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
            } else {
              gerbil_program_put_word(pio, sm, 0x000u);
              dbus = (byte)gerbil_program_get_word(pio, sm);
            }
          }
          goto gerbil_drum_post_cycle;
        }
      }
#endif
      if (unlikely(emudsk_dma_busy && emudsk_bra_phase < 2)) {
        dbus = (emudsk_bra_phase == 0) ? 0x20u : 0xFEu;
        emudsk_bra_phase = (uint8_t)(emudsk_bra_phase + 1u);
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
      } else if (Policy::Read(signals, abus, dbus)) {
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
      } else {
        gerbil_program_put_word(pio, sm, 0x000u);
        dbus = (byte)gerbil_program_get_word(pio, sm);
      }
      if (unlikely(pending_write_chore != 0)) {
        GerbilPushChore(pending_write_chore);
        pending_write_chore = 0;
      }
      if (unlikely(g_config.trace_reads)) {
        GerbilPushRead(abus, dbus);
      }
    } else {
      dbus = (byte)gerbil_program_get_word(pio, sm);
#if USE_TETHER_DRUM
      if constexpr (Policy::kHasDrumMmu) {
        if (unlikely(g_drum_halt_pending)) {
          // Keep `g_drum_bra_phase == 0` across multi-byte MMU writes (`STD $FFA8`);
          // only cancel `BRA -2` if an interrupt began pushing registers after a dummy opcode fetch.
          if (g_drum_bra_phase == 1) g_drum_bra_phase = 2;
          if (!g_drum_req_sent) {
            Policy::Write(signals, abus, dbus);
            if (unlikely(g_config.trace_writes)) {
              if (unlikely(pending_write_chore != 0)) {
                GerbilPushChore(pending_write_chore);
              }
              pending_write_chore = ((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus;
            }
          }
          if (!fg_halt_active) {
            GerbilAssertHalt();
          }
        } else {
          Policy::Write(signals, abus, dbus);
          if (unlikely(g_config.trace_writes)) {
            if (unlikely(pending_write_chore != 0)) {
              GerbilPushChore(pending_write_chore);
            }
            pending_write_chore = ((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus;
          }
          if (unlikely(g_drum_halt_pending && !fg_halt_active)) {
            GerbilAssertHalt();
          }
        }
      } else
#endif
      {
        Policy::Write(signals, abus, dbus);
        if (unlikely(g_config.trace_writes)) {
          if (unlikely(pending_write_chore != 0)) {
            GerbilPushChore(pending_write_chore);
          }
          pending_write_chore = ((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus;
        }
      }
      // Fast-return from write cycles (tight Phase-4 -> next Read deadline at 1.79 MHz CoCo 2 double speed):
      // skip flow-control, drum countdown, RESET, NMI/CART fuses here and run them in the ~500 ns idle slack
      // after `gerbil_program_put_word` on every read cycle.
      if (!g_freeze_cycles) {
        uint8_t h_idx = g_cycle_history_idx++;
        g_cycle_history[h_idx].abus = (uint16_t)abus;
        g_cycle_history[h_idx].dbus = dbus;
        g_cycle_history[h_idx].flags = 0u;
      }
      if constexpr (Policy::kHasGimeTimer) {
        if (unlikely(g_gime_timer_reload != 0)) {
          if (--g_gime_timer_count == 0) {
            g_gime_timer_count = g_gime_timer_reload;
            if ((g_gime_init0 & 0x20u) && (g_gime_firqenr & 0x20u)) {
              GerbilAssertCart();
            }
          }
        }
      }
      continue;
    }

#if USE_TETHER_DRUM
gerbil_drum_post_cycle:
    if constexpr (Policy::kHasDrumMmu) {
      if (unlikely(g_drum_halt_pending && !g_drum_req_sent)) {
        if (!fg_halt_active) {
          GerbilAssertHalt();
        }
        if (--g_drum_req_countdown == 0) {
          g_drum_bra_phase = 2;
          g_drum_sync_status.store(-1, std::memory_order_release);
          g_drum_req_sent = true;
          __dmb();
          (void)fg2bg.push((uint)FG2BG_DRUM_SYNC << 24);
        }
      }
    }
#endif

    if (!g_freeze_cycles) {
      uint8_t h_idx = g_cycle_history_idx++;
      g_cycle_history[h_idx].abus = (uint16_t)abus;
      g_cycle_history[h_idx].dbus = dbus;
      g_cycle_history[h_idx].flags = 1u;
    }

    GerbilFlowControlCheck(true);

    // CoCo physical RESET button pressed -> notify Core 0 to reboot cleanly!
    if (unlikely((signals & (1u << G_RESET)) == 0)) {
      coco_running = false;
      (void)fg2bg.push((uint)FG2BG_HOST_RESET << 24);
      while (true) {
        tight_loop_contents();
      }
    }

    if (unlikely(nmi_fuse != 0)) {
      uint f = --nmi_fuse;
      if (f == kFloppyNmiHoldCycles) {
        if ((floppy_latch & 0x80u) != 0) {
          floppy_latch &= ~0x80u;
          gpio_set_dir(G_NMI, GPIO_OUT);
        } else {
          nmi_fuse = 0;
        }
      } else if (f == 0) {
        gpio_set_dir(G_NMI, GPIO_IN);
      }
    }

    if constexpr (Policy::kHasGimeTimer) {
      if (unlikely(cart_fuse != 0)) {
        if (--cart_fuse == 0) {
          gpio_set_dir(G_CART, GPIO_IN);
        }
      }
      if (unlikely(g_gime_timer_reload != 0)) {
        if (--g_gime_timer_count == 0) {
          g_gime_timer_count = g_gime_timer_reload;
          if ((g_gime_init0 & 0x20u) && (g_gime_firqenr & 0x20u)) {
            GerbilAssertCart();
          }
        }
      }
    }
  }
}

// 5. gerbil_centiscope: Strictly passive CoCo 1 / CoCo 2 / CoCo 3 bus cycle observer.
//    Never asserts SLENB#, NMI#, or CART#, never drives D0..D7, never tracks CoCo 3 MMU
//    translations, and never reboots on CoCo physical RESET so resets can be traced live.
//    Passively shadows writes into `ram[abus]` + SAM/PIA state for virtual display / `-just-get-text`,
//    records `g_cycle_history` for `-just-get-cycles`, and optionally uses HALT# watermark flow control
//    (`g_config.centiscope_halt`, default true) so zero cycles are lost over USB.
void IN_RAM gerbil_centiscope_foreground() {
  const PIO pio = pio0;
  constexpr uint sm = 0;

  gpio_set_dir(G_SLENB, GPIO_IN);
  gpio_set_dir(G_NMI, GPIO_IN);
  gpio_set_dir(G_CART, GPIO_IN);
  GerbilReleaseHalt();

  const bool allow_halt = g_config.centiscope_halt;
  const bool trace_reads = g_config.trace_reads;
  const bool trace_writes = g_config.trace_writes;
  uint32_t pending_write_chore = 0;

  while (true) {
    const uint signals = gerbil_program_get_word(pio, sm);
    const bool reading = ((signals & (1u << G_RW)) != 0);
    const uint abus = (uint)(sio_hw->gpio_hi_in & 0xFFFFu);
    byte dbus;

    if (likely(reading)) {
      // Strictly passive read: tell gerbil.pio NOT to drive SLENB# or D0..D7, then capture bus byte at E falling.
      gerbil_program_put_word(pio, sm, 0x000u);
      dbus = (byte)gerbil_program_get_word(pio, sm);

      if (unlikely(pending_write_chore != 0)) {
        GerbilPushChore(pending_write_chore);
        pending_write_chore = 0;
      }
      if (trace_reads && likely((signals & (1u << G_RESET)) != 0)) {
        GerbilPushRead(abus, dbus);
      }

      if (!g_freeze_cycles) {
        uint8_t h_idx = g_cycle_history_idx++;
        g_cycle_history[h_idx].abus = (uint16_t)abus;
        g_cycle_history[h_idx].dbus = dbus;
        g_cycle_history[h_idx].flags = 1u;
      }

      if (allow_halt) {
        uint sz = fg2bg.size();
        if (!fg_halt_for_flow_control) {
          if (sz >= GERBIL_HIGH_WATERMARK) {
            fg_halt_for_flow_control = true;
            GerbilAssertHalt();
          }
        } else if (sz <= GERBIL_LOW_WATERMARK) {
          fg_halt_for_flow_control = false;
          GerbilReleaseHalt();
        }
      }
    } else {
      dbus = (byte)gerbil_program_get_word(pio, sm);
      ram[abus] = dbus;
      if (unlikely(abus >= 0xFF00u)) {
        ShadowSamAndPiaWrite(abus, dbus);
      }
      if (trace_writes) {
        if (unlikely(pending_write_chore != 0)) {
          GerbilPushChore(pending_write_chore);
        }
        pending_write_chore = ((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus;
      }
      if (!g_freeze_cycles) {
        uint8_t h_idx = g_cycle_history_idx++;
        g_cycle_history[h_idx].abus = (uint16_t)abus;
        g_cycle_history[h_idx].dbus = dbus;
        g_cycle_history[h_idx].flags = 0u;
      }
    }
  }
}

void IN_RAM gerbil_sam64k_foreground() { GerbilForegroundLoop<GerbilSam64kPolicy>(); }
void IN_RAM gerbil_gime_foreground()   { GerbilForegroundLoop<GerbilGimePolicy>(); }
void IN_RAM gerbil_gep9_foreground()   { GerbilForegroundLoop<GerbilGep9Policy>(); }
void IN_RAM gerbil_io_foreground()     { GerbilForegroundLoop<GerbilIoPolicy>(); }

using GerbilLoopFn = void (*)();

struct GerbilEngineEntry {
  const char* name;
  GerbilLoopFn loop_fn;
};

static const GerbilEngineEntry kGerbilEngines[] = {
  {"gerbil_sam64k",     gerbil_sam64k_foreground},
  {"gerbil_gime",       gerbil_gime_foreground},
  {"gerbil_gep9",       gerbil_gep9_foreground},
  {"gerbil_io",         gerbil_io_foreground},
  {"gerbil_centiscope", gerbil_centiscope_foreground},
};

static inline GerbilLoopFn FindGerbilEngine(const char* name) {
  if (!name) return nullptr;
  for (const GerbilEngineEntry& e : kGerbilEngines) {
    if (!strcmp(name, e.name)) return e.loop_fn;
  }
  return nullptr;
}
