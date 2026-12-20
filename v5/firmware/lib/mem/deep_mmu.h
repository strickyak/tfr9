#pragma once
// deep_mmu.h -- CoCo 3 / Deep65280 8 KB task MMU state and address translation.
// Shared by TFR911H (`hamster_gime`, `hamster_coco3`) and Centipede 32z (`gerbil_gime`).

#ifndef USE_TETHER_DRUM
#define USE_TETHER_DRUM (512 * 1024)
#endif

#include "tether_drum.h"

#if USE_TETHER_DRUM >= (2048 * 1024)
static constexpr uint8_t kDefaultDrumMask = 0xFFu;  // 2 MB (256 blocks)
#elif USE_TETHER_DRUM >= (512 * 1024)
static constexpr uint8_t kDefaultDrumMask = 0x3Fu;  // 512 KB (64 blocks)
#else
static constexpr uint8_t kDefaultDrumMask = 0x1Fu;  // 256 KB (32 blocks, pure SRAM)
#endif

static constexpr uint32_t kMmuUnmappedBase = 0xFFFFFFFFu;
static uint8_t  deep65280_mmu[2][8];
static uint8_t  deep65280_active_task = 0;
static bool     g_gime_mmu_enabled = true;
static uint8_t  g_deep_mmu_mask = kDefaultDrumMask; // 0x0F (128K), 0x1F (256K), 0x3F (512K), or 0xFF (2M)
static uint32_t g_deep_fe_base  = 0x3E000u;  // Physical SRAM base of pinned block ($3F & g_deep_mmu_mask)
static uint8_t  mmu_task_blk[2][8];          // Precomputed masked block numbers for Task 0 and Task 1
static uint32_t mmu_task_base[2][8];         // Precomputed physical SRAM offsets (`frame << 13`, or kMmuUnmappedBase)
static uint8_t  active_mmu_blk[8];           // Masked logical block numbers for active slots 0..7
static uint32_t task_mmu_base[8];            // Physical SRAM byte offsets (`frame << 13`) for active slots 0..7

// Fast Core-1 IN_RAM task/MMUEN switch (`$FF90`/`$FF91` write): copies precomputed Task 0/1 physical bases
// in ~20 Cortex-M33 cycles (~80 ns) so Centipede 32z (`gerbil_gime`) never misses a 0.895 MHz CoCo 2 E-clock edge.
static FORCE_INLINE void IN_RAM fast_switch_task_mmu() {
  if (likely(g_gime_mmu_enabled)) {
    const uint8_t t = deep65280_active_task;
    uint32_t unmapped_bits = 0;
    for (int s = 0; s < 8; s++) {
      active_mmu_blk[s] = mmu_task_blk[t][s];
      uint32_t b = mmu_task_base[t][s];
      unmapped_bits |= b;
      task_mmu_base[s] = b;
    }
#if USE_TETHER_DRUM
    if (unlikely(unmapped_bits & 1u)) {
      uint8_t unmapped_mask = 0;
      for (int s = 0; s < 8; s++) {
        if (task_mmu_base[s] == kMmuUnmappedBase) {
          task_mmu_base[s] = 0;
          unmapped_mask |= (uint8_t)(1u << s);
        }
      }
      g_drum_unmapped_slots = unmapped_mask;
      drum_request_halt_sync();
    } else {
      g_drum_unmapped_slots = 0;
    }
#else
    (void)unmapped_bits;
#endif
    return;
  }

  const uint8_t mask = g_deep_mmu_mask;
#if USE_TETHER_DRUM
  uint8_t unmapped_mask = 0;
  for (int s = 0; s < 8; s++) {
    uint8_t blk = (uint8_t)((0x38u + s) & mask);
    active_mmu_blk[s] = blk;
    uint8_t f = drum_block_frame(blk);
    if (likely(f < DRUM_MAX_FRAMES)) {
      task_mmu_base[s] = (uint32_t)f << 13;
    } else {
      task_mmu_base[s] = 0;
      unmapped_mask |= (uint8_t)(1u << s);
    }
  }
  g_drum_unmapped_slots = unmapped_mask;
  if (unlikely(unmapped_mask != 0)) {
    drum_request_halt_sync();
  }
#else
  for (int s = 0; s < 8; s++) {
    uint8_t blk = (uint8_t)((0x38u + s) & mask & 0x1Fu);
    active_mmu_blk[s] = blk;
    task_mmu_base[s] = (uint32_t)blk << 13;
  }
#endif
}

// Full Core-0 rebuild (setup and post-swap `drum_service_bg`): refreshes Task 0, Task 1, and active slot tables.
static inline void IN_RAM update_task_mmu() {
  const uint8_t mask = g_deep_mmu_mask;
#if USE_TETHER_DRUM
  for (int t = 0; t < 2; t++) {
    for (int s = 0; s < 8; s++) {
      uint8_t blk = (uint8_t)(deep65280_mmu[t][s] & mask);
      mmu_task_blk[t][s] = blk;
      int f = drum_touch_or_alloc_sram(blk);
      mmu_task_base[t][s] = (f >= 0) ? ((uint32_t)f << 13) : kMmuUnmappedBase;
    }
  }
  if (!g_gime_mmu_enabled) {
    for (int s = 0; s < 8; s++) {
      uint8_t blk = (uint8_t)((0x38u + s) & mask);
      (void)drum_touch_or_alloc_sram(blk);
    }
  }
#else
  for (int t = 0; t < 2; t++) {
    for (int s = 0; s < 8; s++) {
      uint8_t blk = (uint8_t)(deep65280_mmu[t][s] & mask & 0x1Fu);
      mmu_task_blk[t][s] = blk;
      mmu_task_base[t][s] = (uint32_t)blk << 13;
    }
  }
#endif
  fast_switch_task_mmu();
}

static inline uint32_t IN_RAM translate_deep_addr(uint16_t logical) {
  if (logical >= 0xFE00 && logical < 0xFF00) {
    return g_deep_fe_base | (logical & 0x1FFF);
  }
  return task_mmu_base[logical >> 13] | (logical & 0x1FFF);
}
