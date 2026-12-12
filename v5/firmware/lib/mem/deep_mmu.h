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

static uint8_t  deep65280_mmu[2][8];
static uint8_t  deep65280_active_task = 0;
static bool     g_gime_mmu_enabled = true;
static uint8_t  g_deep_mmu_mask = kDefaultDrumMask; // 0x0F (128K), 0x1F (256K), 0x3F (512K), or 0xFF (2M)
static uint32_t g_deep_fe_base  = 0x3E000u;  // Physical SRAM base of pinned block ($3F & g_deep_mmu_mask)
static uint8_t  active_mmu_blk[8];           // Masked logical block numbers for active slots 0..7
static uint32_t task_mmu_base[8];            // Physical SRAM byte offsets (`frame << 13`) for active slots 0..7

static inline void IN_RAM update_task_mmu() {
  uint8_t mask = g_deep_mmu_mask;
#if USE_TETHER_DRUM
  bool any_miss = false;
  for (int s = 0; s < 8; s++) {
    uint8_t raw_blk = g_gime_mmu_enabled ? deep65280_mmu[deep65280_active_task][s] : (uint8_t)(0x38 + s);
    uint8_t blk = (uint8_t)(raw_blk & mask);
    active_mmu_blk[s] = blk;
    int f = drum_touch_or_alloc_sram(blk);
    if (likely(f >= 0)) {
      task_mmu_base[s] = (uint32_t)f << 13;
    } else {
      task_mmu_base[s] = 0;
      any_miss = true;
    }
  }
  if (unlikely(any_miss)) {
    drum_request_halt_sync();
  }
#else
  for (int s = 0; s < 8; s++) {
    uint8_t raw_blk = g_gime_mmu_enabled ? deep65280_mmu[deep65280_active_task][s] : (uint8_t)(0x38 + s);
    uint8_t blk = (uint8_t)(raw_blk & mask & 0x1Fu);
    active_mmu_blk[s] = blk;
    task_mmu_base[s] = (uint32_t)blk << 13;
  }
#endif
}

static inline uint32_t IN_RAM translate_deep_addr(uint16_t logical) {
  if (logical >= 0xFE00 && logical < 0xFF00) {
    return g_deep_fe_base | (logical & 0x1FFF);
  }
  return task_mmu_base[logical >> 13] | (logical & 0x1FFF);
}
