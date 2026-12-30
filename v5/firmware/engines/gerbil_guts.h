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
volatile byte g_coco3_init0 = 0x04;     // CoCo 3 GIME INIT0 ($FF90) mirror; reset default 0x04 (MC2=1, MC1:0=00 -> CoCo 1/2/3 safe)
volatile bool g_fdc_fast_speed = false; // Set on $FFD9 (1.79 MHz), cleared on $FFD8 (0.895 MHz)
volatile bool g_fdc_fast_pio = false;   // True when pio0 is loaded with zero-push gerbil_fdc.pio
volatile uint16_t g_detected_reset_pc = 0;  // Auto-detected host reset PC ($8C1B=CoCo 3, $A027=CoCo 1/2)
volatile byte g_pia0_ff02 = 0xFF;
volatile uint16_t g_sam_bits = 0;
volatile byte g_pia1_ff22 = 0x00;
volatile byte g_pia1_crb = 0x34;
volatile uint32_t g_fg2bg_push_fail = 0;
bool g_sam64k_ram_enabled = true;
bool g_disk11_rom_enabled = false;
bool g_coco3_boot_rom_redirect = false;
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

FORCE_INLINE void IN_RAM GerbilLedOn()  { if (!hydra::g_led25_owned) gpio_put(G_LED, 1); }
FORCE_INLINE void IN_RAM GerbilLedOff() { if (!hydra::g_led25_owned) gpio_put(G_LED, 0); }

// Default GPIO 25 LED owner on Centipede 32z: tracks IRQ/FIRQ/NMI handling heuristically.
// Called ONLY during Phase 3+4 post-put idle slack (zero impact on 1.79 MHz read timing):
//   - ON when an interrupt vector ($FFF6-$FFFD: FIRQ/IRQ/NMI) is fetched (latching the
//     last write address `last_write_abus`, which is where the 6809/6309 stacked CC).
//   - OFF on RTI (`dbus == 0x3B` when captured, or `abus == irq_sp_cc` popping saved CC),
//     on RESET vector ($FFFE), or after a safety timeout (across OS-9 task switches).
// Automatically yields once HydraPort head $61 (`led25`) claims ownership (`g_led25_owned`).
struct GerbilIrqLedTracker {
  bool active = false;
  uint16_t sp_cc = 0;
  uint16_t last_write_abus = 0;
  uint16_t fuse = 0;

  FORCE_INLINE void Reset() {
    active = false;
    fuse = 0;
    GerbilLedOff();
  }

  FORCE_INLINE void OnWrite(uint abus) {
    last_write_abus = (uint16_t)abus;
  }

  FORCE_INLINE void OnReadPostPut(uint abus, byte dbus, bool have_dbus) {
    if (unlikely(abus >= 0xFFF6u && abus <= 0xFFFDu)) {
      active = true;
      sp_cc = last_write_abus;
      fuse = 4096u;
      GerbilLedOn();
    } else if (unlikely(active)) {
      if ((uint16_t)abus == sp_cc || (have_dbus && dbus == 0x3Bu) ||
          abus == 0xFFFEu || --fuse == 0u) {
        active = false;
        GerbilLedOff();
      }
    }
  }
};

FORCE_INLINE void IN_RAM GerbilAssertHalt() {
  gpio_set_dir(G_HALT, GPIO_OUT);
  fg_halt_active = true;
}

FORCE_INLINE void IN_RAM GerbilReleaseHalt() {
  gpio_set_dir(G_HALT, GPIO_IN);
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

FORCE_INLINE void IN_RAM ShadowGimeWrite(uint abus, byte dbus) {
  if (abus < 0xFFA0u) {
    uint r = abus - 0xFF90u;
    if (r == 0u) {
      g_gime_init0 = dbus;
      g_coco3_init0 = dbus;
    } else if (r == 1u) {
      g_gime_init1 = dbus;
    } else if (r == 2u) {
      g_gime_irqenr = dbus;
    } else if (r == 3u) {
      g_gime_firqenr = dbus;
    } else {
      g_gime_regs[r] = dbus;
    }
  } else if (abus < 0xFFB0u) {
    uint idx = abus - 0xFFA0u;
    deep65280_mmu[idx >> 3][idx & 7u] = dbus;
  } else {
    g_gime_palette[abus - 0xFFB0u] = (byte)(dbus & 0x3Fu);
  }
}

// Filter CoCo 3 motherboard writes for lightweight web-display mirroring:
// streams video/MMU/palette/SAM registers + writes inside the active video
// buffer, while dropping ZP/stack ($0000..$03FF, $7Exx) and PIA0 ($FF02)
// keyboard-scan spam so fg2bg never saturates or HALTs the CoCo 3.
static bool __no_inline_not_in_flash_func(ShouldMirrorCoco3VideoWrite)(uint abus) {
  if (abus >= 0xFF00u) {
    if (abus >= 0xFF90u && abus <= 0xFFDFu) return true;
    return (abus & 0xFFE2u) == 0xFF22u;  // $FF22/$FF23 (PIA1 VDG mode & CRB)
  }
  if (abus < 0x0400u || abus >= 0xFE00u) {
    return false;
  }
  if (bonobo_port::g_state.active && abus < 0x4000u) {
    // NekotOS-16K games place text & PMODE1/3/4 framebuffers (including double buffers)
    // anywhere in $0400..$3FFF; mirror all 15 KB above stack/DP when trace=mirror is enabled.
    return true;
  }
  if ((g_coco3_init0 & 0x80u) != 0) {
    // CoCo 2 compatible video mode (32x16 VDG text = 512B, PMODE 0..4 = up to 6KB).
    uint32_t sam_fb = ((uint32_t)(g_sam_bits >> 3) & 0x7Fu) << 9;
    uint32_t sam_len = ((g_pia1_ff22 & 0x80u) != 0) ? 0x1800u : 0x0200u;
    if ((uint32_t)(abus - sam_fb) < sam_len) return true;
    // Also mirror default Disk BASIC PMODE 0..4 pages ($0E00..$25FF) written before SCREEN 1.
    if (abus >= 0x0E00u && abus < 0x2600u) return true;
    // Also catch pre-switch clears to CoCo 3 BASIC's GIME text buffer ($6C000..$6DFFF,
    // block $36, or active VOFF) before WIDTH 40/80 flips INIT0 bit 7 to 0.
    uint slot = abus >> 13;
    uint blk = (g_coco3_init0 & 0x40u)
                   ? (uint)(deep65280_mmu[g_gime_init1 & 1u][slot] & 0x3Fu)
                   : (0x38u + slot);
    if (blk == 0x36u) return true;
    if (g_gime_regs[13] != 0) {
      uint32_t phys = (blk << 13) | (abus & 0x1FFFu);
      uint32_t vbase = (((uint32_t)g_gime_regs[13] << 11) | ((uint32_t)g_gime_regs[14] << 3)) & 0x7FFFFu;
      if ((uint32_t)(phys - vbase) < 0x2000u) return true;
    }
    return false;
  }
  // CoCo 3 GIME native mode (WIDTH 40/80 text = up to 8KB; HSCREEN 1..4 = up to 48KB).
  uint slot = abus >> 13;
  uint blk = (g_coco3_init0 & 0x40u)
                 ? (uint)(deep65280_mmu[g_gime_init1 & 1u][slot] & 0x3Fu)
                 : (0x38u + slot);
  uint32_t phys = (blk << 13) | (abus & 0x1FFFu);
  uint32_t vbase = (((uint32_t)g_gime_regs[13] << 11) | ((uint32_t)g_gime_regs[14] << 3)) & 0x7FFFFu;
  uint32_t vlen = ((g_gime_regs[8] & 0x80u) != 0) ? 0xC000u : 0x2000u;
  return (uint32_t)(phys - vbase) < vlen;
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

// 4. gerbil_io: Pure I/O + external Cartridge ROM engine for a real CoCo 3 (`on coco3 ...`).
//    Motherboard owns RAM, internal ROM, GIME, MMU, Palette, PIA, SAM, and Vectors; RP2350 drives:
//      - $C000..$DFFF external Disk 1.1 / HDB-DOS ROM (when g_disk11_rom_enabled && !SamTyBit && (g_coco3_init0 & 3) != 2)
//      - $FF00..$FFEF IODriveMask devices (becker, audio, rtc, orchestra90, info, emudsk, acia, clockstop, fuzix)
//      - $FF40..$FF5F WD1773 FDC / CoCoSDC (when g_floppy_enabled && (g_coco3_init0 & 4) != 0)
//      - $FF00 PIA0 keyboard injector (only when keyboard_injector::active, using SLENB# bit 9 = 1)
//    All cartridge-space reads drive D0..D7 WITHOUT SLENB# (bit 9 = 0), using zero-push gerbil_fdc.pio when
//    booted passively so Core 1 has ~310 ns of Phase 3+4 slack even at 1.79 MHz ($FFD9).
// 11-byte 6809/6309 cold-boot stub in SRAM, entered directly from CoCo 3 reset ($8C1B)
// by overriding ONE byte of internal ROM at $8C1E ($0A -> $08: MMUEN=0, MC3=1, 16K int +
// 16K ext ROM at $C000) before $8C25 JMP $C000. Runs with ORCC #$50 on instruction #5
// after RESET, with ZERO reliance on MMU registers ($FFA0-$FFAF), CART#, FIRQ ($010F/$FEF4),
// stack, or any state left in CoCo 3 DRAM!
// With MMUEN=0 and MC3=1 ($FF90=$08): $C000 is always external ROM (CTS#), $FE00-$FEFF is
// always block $3F RAM ($FEED = INT.FLAG), and $0000-$1FFF is always block $38 RAM ($0071 = RSTFLG).
// Clearing both flags and jumping back to $8C1B guarantees a 100% clean CoCo 3 cold boot.
static const byte __not_in_flash("cold_boot_stub") kColdBootStubRom[16] = {
    0x1A, 0x50,              // C000: ORCC #$50       ; disable IRQ & FIRQ
    0x7F, 0xFE, 0xED,        // C002: CLR  >$FEED     ; clear CoCo 3 INT.FLAG (block $3F, MC3=1)
    0x7F, 0x00, 0x71,        // C005: CLR  >$0071     ; clear Color BASIC RSTFLG (block $38, MMUEN=0)
    0x7E, 0x8C, 0x1B,        // C008: JMP  >$8C1B     ; restart CoCo 3 cold reset with real ROM!
    0x12, 0x12, 0x12, 0x12, 0x12
};

void IN_RAM gerbil_io_foreground() {
  const PIO pio = pio0;
  constexpr uint sm = 0;

  gpio_set_dir(G_NMI, GPIO_IN);
  gpio_set_dir(G_CART, GPIO_IN);
  GerbilReleaseHalt();

  const bool fast_pio = g_fdc_fast_pio;
  const bool floppy_en = g_floppy_enabled;
  const bool disk_rom_en = g_disk11_rom_enabled;
  const bool boot_rom_redirect = g_coco3_boot_rom_redirect;
  const TraceMode trace_mode = g_config.trace;
  const bool want_all_writes = (trace_mode >= TRACE_WRITES);
  const bool want_mirror_screen = (trace_mode == TRACE_MIRROR_SCREEN);
  const uint8_t cold_boot_mode = g_config.cold_boot;
  bool fast_speed = false;
  bool saw_fffe = false;
  // Cold-boot state: 0=off/done, 1=armed (override $8C1E -> $08 via Phase 2 SLENB#, or $0071 -> $00 on CoCo 2),
  // 2=executing 11-byte $C000..$C00A cold-boot stub in external ROM.
  bool cold_boot_done = false;
  bool boot_redirect_armed = (fast_pio && boot_rom_redirect);
  uint8_t cold_stub_state = (fast_pio && !boot_rom_redirect && cold_boot_mode > 0) ? 1u : 0u;
  uint16_t detected_pc = 0;
  uint32_t pending_write_chore = 0;
  uint8_t reset_high_streak = 0;
  uint8_t reset_low_streak = 0;
  bool in_reset = true;
  GerbilIrqLedTracker irq_led;
  irq_led.Reset();

  while (true) {
    const uint signals = gerbil_program_get_word(pio, sm);
    const bool reading = ((signals & (1u << G_RW)) != 0);
    const uint abus = (uint)(sio_hw->gpio_hi_in & 0xFFFFu);
    byte dbus = 0;

    if (likely(reading)) {
      if (abus >= 0xFF00u) {
        // Ultra-fast FDC/SDC read path for 1.79 MHz ($FFD9) CoCo 3 OS-9/NitrOS-9/DECB:
        // Push $FF4B data / $FF48 status into PIO TX FIFO in ~15 cycles (~60 ns) BEFORE
        // doing post-byte bookkeeping so D0..D7 is driven right when E rises (~280 ns setup!).
        if (floppy_en && (abus & 0xFFFCu) == 0xFF48u && (g_coco3_init0 & 0x04u) != 0) {
          if (!cocosdc::sdc_cmd_mode) {
            if (abus == 0xFF4Bu && floppy_in_read) {
              dbus = *floppy_ptr++;
              gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
              floppy_data = dbus;
              if (unlikely(floppy_ptr >= floppy_read_end)) {
                floppy_in_read = false;
                byte st = floppy_status.load(std::memory_order_relaxed);
                floppy_status.store((byte)(st & ~0x03u), std::memory_order_relaxed);
                floppy_ptr = floppy_buf;
                if ((floppy_latch & 0x80u) != 0) {
                  SCHEDULE_FLOPPY_READ_NMI();
                }
              }
            } else if (abus == 0xFF48u) {
              dbus = floppy_status.load(std::memory_order_acquire);
              gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
              floppy_status.store((byte)(dbus & 1u), std::memory_order_relaxed);
            } else {
              dbus = (abus == 0xFF49u) ? floppy_track : (abus == 0xFF4Au) ? floppy_sector : floppy_data;
              gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
            }
          } else {
            cocosdc::ReadReg(abus & 15u, dbus);
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
          }
        } else {
          uint8_t lo = (uint8_t)(abus & 0xFFu);
          if (IoIsDriven(lo)) {
            IOReader fn = IOReaders[lo];
            dbus = fn ? fn(abus) : 0xFFu;
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
          } else if (unlikely(floppy_en && 0x40u <= lo && lo < 0x60u && (g_coco3_init0 & 0x04u) != 0)) {
            FloppyImpl::ReadScsFloppy(abus, dbus);
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
          } else if (unlikely(keyboard_injector::active && (abus & 0xFFE3u) == 0xFF00u)) {
            dbus = keyboard_injector::probe_table[keyboard_injector::active_table_idx][g_pia0_ff02];
            gerbil_program_put_word(pio, sm, 0x300u | (uint32_t)dbus);  // Assert SLENB# to override PIA0
          } else {
            gerbil_program_put_word(pio, sm, 0x000u);
            if (unlikely(!fast_pio)) {
              dbus = (byte)gerbil_program_get_word(pio, sm);
            }
          }
        }
      } else if (unlikely(emudsk_dma_busy && emudsk_bra_phase < 2)) {
        dbus = (emudsk_bra_phase == 0) ? 0x20u : 0xFEu;
        emudsk_bra_phase = (uint8_t)(emudsk_bra_phase + 1u);
        gerbil_program_put_word(pio, sm, 0x300u | (uint32_t)dbus);
      } else if (unlikely(boot_redirect_armed && abus == 0x8C1Eu)) {
        // Redirect CoCo 3 internal ROM $8C1E ($0A -> $08) so $8C25 JMP $C000 enters our Track-34 OS loader.
        gerbil_program_put_word(pio, sm, 0x300u | 0x08u);
      } else if (unlikely(cold_stub_state == 1u && abus == 0x8C1Eu)) {
        // Override CoCo 3 internal ROM byte at $8C1E ($0A -> $08: 16K ext ROM at $C000) so $8C25 JMP $C000
        // enters kColdBootStubRom immediately after reset (before any DRAM or $010F is touched!).
        cold_stub_state = 2u;
        gerbil_program_put_word(pio, sm, 0x300u | 0x08u);
      } else if (unlikely(cold_stub_state == 1u && abus == 0x0071u && detected_pc == 0xA027u)) {
        // Real CoCo 2 running passive engine: override $0071 (RSTFLG) -> $00 via SLENB#.
        cold_boot_done = true;
        cold_stub_state = 0u;
        gerbil_program_put_word(pio, sm, 0x300u | 0x00u);
      } else if (unlikely(cold_stub_state == 2u && abus >= 0xC000u && abus < 0xC010u &&
                          !SamTyBit && (g_coco3_init0 & 0x03u) != 0x02u)) {
        dbus = kColdBootStubRom[abus - 0xC000u];
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
        if (abus == 0xC00Au) {
          cold_boot_done = true;
          cold_stub_state = 0u;  // Last byte of JMP >$8C1B fetched -> restore real $8C1E + real cartridge ROM!
        }
      } else if (unlikely(disk_rom_en && abus >= 0xC000u && abus < 0xE000u &&
                          !SamTyBit && (g_coco3_init0 & 0x03u) != 0x02u)) {
        dbus = sram_disk11_rom[abus - 0xC000u];
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
        if (unlikely(boot_redirect_armed && abus == 0xC000u)) {
          boot_redirect_armed = false;
        }
      } else {
        gerbil_program_put_word(pio, sm, 0x000u);
        if (unlikely(!fast_pio)) {
          dbus = (byte)gerbil_program_get_word(pio, sm);
        }
      }

      // Phase 3+4 slack (~310 ns even at 1.79 MHz with gerbil_fdc.pio):
      // Debounce G_RESET over 16 consecutive read cycles (~18 us at 0.895 MHz / ~9 us at 1.79 MHz)
      // so RC-cap charging edges never spam Bonobo RESETs and single-cycle glitches never reset state.
      if (unlikely((signals & (1u << G_RESET)) == 0)) {
        reset_high_streak = 0;
        if (!in_reset && ++reset_low_streak >= 16u) {
          in_reset = true;
          if (bonobo_port::g_state.active) bonobo_port::HardwareReset();
        }
        if (in_reset) {
          g_coco3_init0 = 0x84u;
          g_gime_init0 = 0x84u;
          g_gime_init1 = 0x00u;
          g_pia1_ff22 = 0x00u;
          g_pia1_crb = 0x00u;
          g_sam_bits = 0x0010u;  // F1=1 -> $0400 default VDG text page
          for (int i = 4; i < 16; i++) g_gime_regs[i] = 0;
          for (int s = 0; s < 8; s++) {
            deep65280_mmu[0][s] = (byte)(0x38u + s);
            deep65280_mmu[1][s] = (byte)(0x38u + s);
          }
          SamTyBit = false;
          fast_speed = false;
          g_fdc_fast_speed = false;
          saw_fffe = false;
          detected_pc = 0;
          g_detected_reset_pc = 0;
          boot_redirect_armed = (fast_pio && boot_rom_redirect);
          cold_stub_state = (fast_pio && !boot_rom_redirect && (cold_boot_mode >= 2 || (cold_boot_mode == 1 && !cold_boot_done))) ? 1u : 0u;
          pending_write_chore = 0;
          hydra::g_core.HardwareReset();
          irq_led.Reset();
          floppy_in_read = false;
          floppy_in_write = false;
          floppy_latch = 0;
          floppy_status.store(0, std::memory_order_relaxed);
          nmi_fuse = 0;
          gpio_set_dir(G_NMI, GPIO_IN);
          if (fg_halt_active) GerbilReleaseHalt();
          continue;
        }
      } else {
        reset_low_streak = 0;
        if (unlikely(in_reset) && ++reset_high_streak >= 16u) {
          in_reset = false;
        }
      }

      if (unlikely(detected_pc == 0)) {
        if (abus == 0xFFFEu) {
          saw_fffe = true;
        } else if (saw_fffe && abus >= 0x8000u && abus < 0xFF00u) {
          detected_pc = (uint16_t)abus;
          g_detected_reset_pc = detected_pc;
          PUSH_TO_BG(FG2BG_HOST_DETECTED, detected_pc, 0);
        }
      }

      if (unlikely(pending_write_chore != 0)) {
        GerbilPushChore(pending_write_chore);
        pending_write_chore = 0;
      }

      irq_led.OnReadPostPut(abus, dbus, !fast_pio);

      bool want_halt = GerbilEmuDskWantsHalt() ||
                       (unlikely(g_floppy_enabled) && FloppyImpl::WantsHalt());
      if (!fast_speed && want_all_writes) {
        uint sz = fg2bg.size();
        if (!fg_halt_for_flow_control) {
          if (sz >= GERBIL_HIGH_WATERMARK) fg_halt_for_flow_control = true;
        } else if (sz <= GERBIL_LOW_WATERMARK) {
          fg_halt_for_flow_control = false;
        }
        want_halt = want_halt || fg_halt_for_flow_control;
      }
      if (unlikely(want_halt != fg_halt_active)) {
        if (want_halt) GerbilAssertHalt();
        else           GerbilReleaseHalt();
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
    } else {
      dbus = (byte)gerbil_program_get_word(pio, sm);
      irq_led.OnWrite(abus);
      if (unlikely(abus >= 0xFF00u)) {
        if (abus >= 0xFF90u && abus <= 0xFFBFu) {
          ShadowGimeWrite(abus, dbus);
        } else if (abus == 0xFFDEu) {
          SamTyBit = false;
        } else if (abus == 0xFFDFu) {
          SamTyBit = true;
        } else if (abus == 0xFFD9u) {
          fast_speed = true;
          g_fdc_fast_speed = true;
        } else if (abus == 0xFFD8u) {
          fast_speed = false;
          g_fdc_fast_speed = false;
        }
        uint8_t lo = (uint8_t)(abus & 0xFFu);
        if (IoIsDriven(lo)) {
          IOWriter fn = IOWriters[lo];
          if (fn) fn(abus, dbus);
        } else if (unlikely(g_floppy_enabled && 0x40u <= lo && lo < 0x60u && (g_coco3_init0 & 0x04u) != 0)) {
          FloppyImpl::WriteScsFloppy(abus, dbus);
        } else if ((abus & 0xFFE3u) == 0xFF02u) {
          g_pia0_ff02 = dbus;
        } else if (abus < 0xFF90u || abus >= 0xFFC0u) {
          ShadowSamAndPiaWrite(abus, dbus);
        }
      } else if (!fast_speed) {
        ram[abus] = dbus;
      }

      if (unlikely(want_all_writes ? !fast_speed
                                   : (want_mirror_screen && ShouldMirrorCoco3VideoWrite(abus)))) {
        if (unlikely(pending_write_chore != 0)) {
          GerbilPushChore(pending_write_chore);
        }
        pending_write_chore = ((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus;
      }
    }
  }
}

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
  uint8_t reset_high_streak = 0;
  uint8_t reset_low_streak = 0;
  GerbilIrqLedTracker irq_led;
  irq_led.Reset();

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
      if (unlikely(g_config.trace >= TRACE_READS_WRITES)) {
        GerbilPushRead(abus, dbus);
      }
      irq_led.OnReadPostPut(abus, dbus, true);
    } else {
      dbus = (byte)gerbil_program_get_word(pio, sm);
      irq_led.OnWrite(abus);
      const TraceMode tm = g_config.trace;
      const bool emit_write = unlikely(tm != TRACE_NONE) &&
                              (tm >= TRACE_WRITES || ShouldMirrorCoco3VideoWrite(abus));
#if USE_TETHER_DRUM
      if constexpr (Policy::kHasDrumMmu) {
        if (unlikely(g_drum_halt_pending)) {
          // Keep `g_drum_bra_phase == 0` across multi-byte MMU writes (`STD $FFA8`);
          // only cancel `BRA -2` if an interrupt began pushing registers after a dummy opcode fetch.
          if (g_drum_bra_phase == 1) g_drum_bra_phase = 2;
          if (!g_drum_req_sent) {
            Policy::Write(signals, abus, dbus);
            if (emit_write) {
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
          if (emit_write) {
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
        if (emit_write) {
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
    // Debounce both rising (16 high cycles after passive_wait RC ramp) and falling
    // (16 low cycles, ~18 us at 0.895 MHz / ~9 us at 1.79 MHz) so RC charging edge
    // jitter or single-cycle bus glitches never false-trigger FG2BG_HOST_RESET.
    if (likely((signals & (1u << G_RESET)) != 0)) {
      if (unlikely(reset_high_streak < 16u)) reset_high_streak++;
      reset_low_streak = 0;
    } else if (unlikely(reset_high_streak >= 16u)) {
      if (++reset_low_streak >= 16u) {
        coco_running = false;
        (void)fg2bg.push((uint)FG2BG_HOST_RESET << 24);
        while (true) {
          tight_loop_contents();
        }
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
  const TraceMode trace_mode = g_config.trace;
  const bool trace_reads = (trace_mode >= TRACE_READS_WRITES);
  const bool trace_writes = (trace_mode >= TRACE_WRITES);
  const bool mirror_screen = (trace_mode == TRACE_MIRROR_SCREEN);
  uint32_t pending_write_chore = 0;
  GerbilIrqLedTracker irq_led;
  irq_led.Reset();

  while (true) {
    const uint signals = gerbil_program_get_word(pio, sm);
    const bool reading = ((signals & (1u << G_RW)) != 0);
    const uint abus = (uint)(sio_hw->gpio_hi_in & 0xFFFFu);
    byte dbus;

    if (likely(reading)) {
      // Strictly passive read: tell gerbil.pio NOT to drive SLENB# or D0..D7, then capture bus byte at E falling.
      gerbil_program_put_word(pio, sm, 0x000u);
      dbus = (byte)gerbil_program_get_word(pio, sm);
      irq_led.OnReadPostPut(abus, dbus, true);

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
      irq_led.OnWrite(abus);
      ram[abus] = dbus;
      if (unlikely(abus >= 0xFF00u)) {
        if (abus >= 0xFF90u && abus <= 0xFFBFu) {
          ShadowGimeWrite(abus, dbus);
        } else {
          ShadowSamAndPiaWrite(abus, dbus);
        }
      }
      if (trace_writes || (mirror_screen && ShouldMirrorCoco3VideoWrite(abus))) {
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

// 6. gerbil_fdc: Minimal CoCo 3 / CoCo 2 FDC + Disk ROM cartridge engine (never asserts SLENB# when using gerbil_fdc.pio).
//    Serves ONLY:
//      - $C000..$DFFF external Disk ROM (`sram_disk11_rom`, Disk 1.1 or HDB-DOS) when !SamTyBit && (g_coco3_init0 & 3) != 2
//      - $FF40..$FF5F WD1773 FDC / CoCoSDC registers when (g_coco3_init0 & 4) != 0
//    Auto-detects host machine type via first instruction fetch after $FFFE ($8C1B = CoCo 3, $A027 = CoCo 1/2).
//    At 0.895 MHz ($FFD8), optionally streams write cycles for live web display/debugging; on $FFD9 (1.79 MHz),
//    automatically disables write streaming for maximum Core 1 timing headroom.
//    On physical CoCo RESET# low, resets FDC/INIT0 cartridge state without rebooting the RP2350B.
void IN_RAM gerbil_fdc_foreground() {
  const PIO pio = pio0;
  constexpr uint sm = 0;

  gpio_set_dir(G_NMI, GPIO_IN);
  gpio_set_dir(G_CART, GPIO_IN);
  GerbilReleaseHalt();

  const bool fast_pio = g_fdc_fast_pio;
  const TraceMode trace_mode = g_config.trace;
  const bool want_all_writes = (trace_mode >= TRACE_WRITES);
  const bool want_mirror_screen = (trace_mode == TRACE_MIRROR_SCREEN);
  const uint8_t cold_boot_mode = g_config.cold_boot;
  bool fast_speed = false;
  bool saw_fffe = false;
  // Cold-boot state: 0=off/done, 1=armed (override $8C1E -> $08 via Phase 2 SLENB#, or $0071 -> $00 on CoCo 2),
  // 2=executing 11-byte $C000..$C00A cold-boot stub in external ROM.
  bool cold_boot_done = false;
  uint8_t cold_stub_state = (fast_pio && cold_boot_mode > 0) ? 1u : 0u;
  uint16_t detected_pc = 0;
  uint32_t pending_write_chore = 0;
  GerbilIrqLedTracker irq_led;
  irq_led.Reset();

  while (true) {
    const uint signals = gerbil_program_get_word(pio, sm);
    const bool reading = ((signals & (1u << G_RW)) != 0);
    const uint abus = (uint)(sio_hw->gpio_hi_in & 0xFFFFu);
    byte dbus = 0;

    if (likely(reading)) {
      if ((abus & 0xFFFCu) == 0xFF48u && (g_coco3_init0 & 0x04u) != 0) {
        if (!cocosdc::sdc_cmd_mode) {
          if (abus == 0xFF4Bu && floppy_in_read) {
            dbus = *floppy_ptr++;
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
            floppy_data = dbus;
            if (unlikely(floppy_ptr >= floppy_read_end)) {
              floppy_in_read = false;
              byte st = floppy_status.load(std::memory_order_relaxed);
              floppy_status.store((byte)(st & ~0x03u), std::memory_order_relaxed);
              floppy_ptr = floppy_buf;
              if ((floppy_latch & 0x80u) != 0) {
                SCHEDULE_FLOPPY_READ_NMI();
              }
            }
          } else if (abus == 0xFF48u) {
            dbus = floppy_status.load(std::memory_order_acquire);
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
            floppy_status.store((byte)(dbus & 1u), std::memory_order_relaxed);
          } else {
            dbus = (abus == 0xFF49u) ? floppy_track : (abus == 0xFF4Au) ? floppy_sector : floppy_data;
            gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
          }
        } else {
          cocosdc::ReadReg(abus & 15u, dbus);
          gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
        }
      } else if (unlikely(abus >= 0xFF40u && abus < 0xFF60u && (g_coco3_init0 & 0x04u) != 0)) {
        FloppyImpl::ReadScsFloppy(abus, dbus);
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
      } else if (unlikely(cold_stub_state == 1u && abus == 0x8C1Eu)) {
        // Override CoCo 3 internal ROM byte at $8C1E ($0A -> $08: 16K ext ROM at $C000) so $8C25 JMP $C000
        // enters kColdBootStubRom immediately after reset (before any DRAM or $010F is touched!).
        cold_stub_state = 2u;
        gerbil_program_put_word(pio, sm, 0x300u | 0x08u);
      } else if (unlikely(cold_stub_state == 1u && abus == 0x0071u && detected_pc == 0xA027u)) {
        // Real CoCo 2 running passive engine: override $0071 (RSTFLG) -> $00 via SLENB#.
        cold_boot_done = true;
        cold_stub_state = 0u;
        gerbil_program_put_word(pio, sm, 0x300u | 0x00u);
      } else if (unlikely(cold_stub_state == 2u && abus >= 0xC000u && abus < 0xC010u &&
                          !SamTyBit && (g_coco3_init0 & 0x03u) != 0x02u)) {
        dbus = kColdBootStubRom[abus - 0xC000u];
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
        if (abus == 0xC00Au) {
          cold_boot_done = true;
          cold_stub_state = 0u;  // Last byte of JMP >$8C1B fetched -> restore real $8C1E + real cartridge ROM!
        }
      } else if (unlikely(abus >= 0xC000u && abus < 0xE000u && !SamTyBit && (g_coco3_init0 & 0x03u) != 0x02u)) {
        dbus = sram_disk11_rom[abus - 0xC000u];
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)dbus);
      } else {
        gerbil_program_put_word(pio, sm, 0x000u);
        if (unlikely(!fast_pio)) {
          dbus = (byte)gerbil_program_get_word(pio, sm);
        }
      }

      // Phase 3+4 slack (~310 ns even at 1.79 MHz with gerbil_fdc.pio!):
      if (unlikely((signals & (1u << G_RESET)) == 0)) {
        // CoCo RESET# held low: reset cartridge state cleanly without rebooting RP2350B.
        g_coco3_init0 = 0x04u;
        SamTyBit = false;
        fast_speed = false;
        g_fdc_fast_speed = false;
        saw_fffe = false;
        detected_pc = 0;
        g_detected_reset_pc = 0;
        cold_stub_state = (fast_pio && (cold_boot_mode >= 2 || (cold_boot_mode == 1 && !cold_boot_done))) ? 1u : 0u;
        pending_write_chore = 0;
        irq_led.Reset();
        floppy_in_read = false;
        floppy_in_write = false;
        floppy_latch = 0;
        floppy_status.store(0, std::memory_order_relaxed);
        nmi_fuse = 0;
        gpio_set_dir(G_NMI, GPIO_IN);
        if (fg_halt_active) GerbilReleaseHalt();
        continue;
      }

      // Auto-detect CoCo 3 ($8C1B) vs CoCo 1/2 ($A027) from first ROM fetch after $FFFE.
      if (unlikely(detected_pc == 0)) {
        if (abus == 0xFFFEu) {
          saw_fffe = true;
        } else if (saw_fffe && abus >= 0x8000u && abus < 0xFF00u) {
          detected_pc = (uint16_t)abus;
          g_detected_reset_pc = detected_pc;
          PUSH_TO_BG(FG2BG_HOST_DETECTED, detected_pc, 0);
        }
      }

      if (unlikely(pending_write_chore != 0)) {
        GerbilPushChore(pending_write_chore);
        pending_write_chore = 0;
      }

      irq_led.OnReadPostPut(abus, dbus, !fast_pio);

      // Floppy HALT# wait-state (and optional FIFO flow control when write-tracing at 0.895 MHz).
      bool want_halt = FloppyImpl::WantsHalt();
      if (!fast_speed && want_all_writes) {
        uint sz = fg2bg.size();
        if (!fg_halt_for_flow_control) {
          if (sz >= GERBIL_HIGH_WATERMARK) fg_halt_for_flow_control = true;
        } else if (sz <= GERBIL_LOW_WATERMARK) {
          fg_halt_for_flow_control = false;
        }
        want_halt = want_halt || fg_halt_for_flow_control;
      }
      if (unlikely(want_halt != fg_halt_active)) {
        if (want_halt) GerbilAssertHalt();
        else           GerbilReleaseHalt();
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
    } else {
      dbus = (byte)gerbil_program_get_word(pio, sm);
      irq_led.OnWrite(abus);
      if (unlikely(abus >= 0xFF00u)) {
        if (abus >= 0xFF90u && abus <= 0xFFBFu) {
          ShadowGimeWrite(abus, dbus);
        } else if (abus == 0xFFDEu) {
          SamTyBit = false;
        } else if (abus == 0xFFDFu) {
          SamTyBit = true;
        } else if (abus == 0xFFD9u) {
          fast_speed = true;
          g_fdc_fast_speed = true;
        } else if (abus == 0xFFD8u) {
          fast_speed = false;
          g_fdc_fast_speed = false;
        } else if (abus >= 0xFF40u && abus < 0xFF60u && (g_coco3_init0 & 0x04u) != 0) {
          FloppyImpl::WriteScsFloppy(abus, dbus);
        } else if (abus < 0xFF90u || abus >= 0xFFC0u) {
          ShadowSamAndPiaWrite(abus, dbus);
        }
      } else if (!fast_speed) {
        ram[abus] = dbus;
      }

      if (unlikely(want_all_writes ? !fast_speed
                                   : (want_mirror_screen && ShouldMirrorCoco3VideoWrite(abus)))) {
        if (unlikely(pending_write_chore != 0)) {
          GerbilPushChore(pending_write_chore);
        }
        pending_write_chore = ((uint)FG2BG_WRITE << 24) | (abus << 8) | dbus;
      }
    }
  }
}

void IN_RAM gerbil_sam64k_foreground() { GerbilForegroundLoop<GerbilSam64kPolicy>(); }
void IN_RAM gerbil_gime_foreground()   { GerbilForegroundLoop<GerbilGimePolicy>(); }
void IN_RAM gerbil_gep9_foreground()   { GerbilForegroundLoop<GerbilGep9Policy>(); }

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
  {"gerbil_fdc",        gerbil_fdc_foreground},
};

static inline GerbilLoopFn FindGerbilEngine(const char* name) {
  if (!name) return nullptr;
  for (const GerbilEngineEntry& e : kGerbilEngines) {
    if (!strcmp(name, e.name)) return e.loop_fn;
  }
  return nullptr;
}
