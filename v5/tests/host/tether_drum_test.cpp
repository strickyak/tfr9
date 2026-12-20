// Host test for firmware/lib/mem/tether_drum.h & deep_mmu.h:
// Tests 128K (0x0F), 256K (0x1F), 512K (0x3F), and 2M (0xFF) LRU cache sizing, active/pinned frame
// protection, g_lru_clock 32-bit wrap rebasing, and a 2,000-step randomized 2 MB block swap stress test.
#include <cstdint>
#include <cstdio>
#include <cstring>
#include "deep_mmu.h"

static int failures = 0;
#define CHECK(cond, ...) do { if (!(cond)) { printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); failures++; } } while (0)

static uint8_t sram[32 * 8192];
static uint8_t backing_drum[256 * 8192];
static uint8_t ref_mem[256 * 8192];

// Host simulation of Core-0 `drum_ensure_block_core0` against `sram[]` and `backing_drum[]`.
static int sim_ensure_block(uint8_t blk, uint32_t extra_prot = 0) {
  blk &= g_deep_mmu_mask;
  int f = drum_touch_or_alloc_sram(blk);
  if (f >= 0) return f;

  int victim = -1;
  while (g_next_free_frame < g_drum_num_frames &&
         g_frame_to_block[g_next_free_frame] != DRUM_NO_BLOCK) {
    g_next_free_frame++;
  }
  if (g_next_free_frame < g_drum_num_frames) {
    victim = (int)(g_next_free_frame++);
  } else {
    victim = drum_pick_lru_victim(deep65280_mmu, g_gime_mmu_enabled, g_deep_mmu_mask, extra_prot);
  }
  CHECK(victim >= 0 && victim < 32, "valid victim frame for block %u", blk);
  uint8_t vf = (uint8_t)victim;
  uint16_t old_blk16 = g_frame_to_block[vf];

  if (old_blk16 != DRUM_NO_BLOCK) {
    uint8_t old_blk = (uint8_t)old_blk16;
    if (g_frame_dirty[vf]) {
      memcpy(&backing_drum[(uint32_t)old_blk << 13], &sram[(uint32_t)vf << 13], 8192);
      g_block_ever_evicted[old_blk >> 3] |= (uint8_t)(1u << (old_blk & 7u));
      g_drum_swap_outs++;
    }
    g_block_to_frame[old_blk] = DRUM_NO_FRAME;
    g_frame_to_block[vf] = DRUM_NO_BLOCK;
    g_frame_dirty[vf] = 0;
  }

  if ((g_block_ever_evicted[blk >> 3] & (uint8_t)(1u << (blk & 7u))) == 0) {
    memset(&sram[(uint32_t)vf << 13], 0, 8192);
  } else {
    memcpy(&sram[(uint32_t)vf << 13], &backing_drum[(uint32_t)blk << 13], 8192);
    g_drum_swap_ins++;
  }
  g_block_to_frame[blk] = vf;
  g_frame_to_block[vf] = blk;
  drum_touch_frame_sram(vf);
  return (int)vf;
}

int main() {
  // 1. 128K (0x0F) and 256K (0x1F) modes pre-map 1:1 with zero misses.
  const uint8_t sram_masks[2] = {0x0F, 0x1F};
  for (uint8_t mask : sram_masks) {
    g_deep_mmu_mask = mask;
    g_deep_fe_base = drum_init_tables(mask, /*pin_block0=*/true);
    CHECK(g_deep_fe_base == ((uint32_t)mask << 13), "fe_base for mask 0x%02X", mask);
    for (uint16_t b = 0; b <= mask; b++) {
      int f = drum_touch_or_alloc_sram((uint8_t)b);
      CHECK(f == (int)b, "1:1 frame for mask=0x%02X blk=%u got=%d", mask, b, f);
    }
    CHECK(!g_drum_halt_pending, "no halt in pure-SRAM mode 0x%02X", mask);
  }

  // 2. 512K (0x3F): pinned blocks ($00 in frame 0, $3F in frame 31) + Task0/Task1 protection + strict LRU order.
  g_deep_mmu_mask = 0x3F;
  g_deep_fe_base = drum_init_tables(0x3F, /*pin_block0=*/true);
  CHECK(g_deep_fe_base == 0x3E000u, "512K fe_base == 0x3E000 (got 0x%05X)", g_deep_fe_base);
  CHECK(drum_block_frame(0x00) == 0 && g_frame_pinned[0] == 1, "block $00 pinned in frame 0");
  CHECK(drum_block_frame(0x3F) == 31 && g_frame_pinned[31] == 1, "block $3F pinned in frame 31");

  for (int s = 0; s < 8; s++) {
    deep65280_mmu[0][s] = (uint8_t)(s + 1);      // blocks 1..8
    deep65280_mmu[1][s] = (uint8_t)(s + 9);      // blocks 9..16
  }
  g_gime_mmu_enabled = true;
  deep65280_active_task = 0;

  // Fill remaining 30 free frames (frames 1..30) with blocks 1..30:
  for (uint8_t b = 1; b <= 30; b++) {
    int f = drum_touch_or_alloc_sram(b);
    CHECK(f == (int)b, "sequential free frame alloc b=%u -> f=%d", b, f);
  }
  // 33rd distinct block (block 31) must miss on Core 1!
  CHECK(drum_touch_or_alloc_sram(31) == -1, "33rd distinct block triggers miss");

  // Blocks 1..16 are in Task 0 / Task 1, block 0 & $3F are pinned -> earliest unprotected LRU block is block 17 (frame 17)!
  int v1 = drum_pick_lru_victim(deep65280_mmu, /*mmu_enabled=*/true, 0x3F);
  CHECK(v1 == 17, "strict LRU victim skips pinned + Task0/Task1, expected frame 17, got %d", v1);

  // Touch frame 17, then verify next victim becomes frame 18!
  drum_touch_frame_sram(17);
  int v2 = drum_pick_lru_victim(deep65280_mmu, /*mmu_enabled=*/true, 0x3F);
  CHECK(v2 == 18, "after touching 17, LRU victim advances to 18 (got %d)", v2);

  // Force g_lru_clock near 32-bit wrap and verify Core-0 LRU rebasing keeps working cleanly.
  g_lru_clock = 0xFFFFFFFEu;
  drum_touch_frame_sram(18);
  int v3 = drum_pick_lru_victim(deep65280_mmu, /*mmu_enabled=*/true, 0x3F);
  CHECK(v3 >= 0 && g_lru_clock == 2 && g_frame_lru_tick[18] == 1, "g_lru_clock wrap rebase");

  // 3. Randomized 2,000-step 2 MB (256 blocks) write/swap/verify stress test!
  memset(sram, 0, sizeof(sram));
  memset(backing_drum, 0, sizeof(backing_drum));
  memset(ref_mem, 0, sizeof(ref_mem));
  g_deep_mmu_mask = 0xFF;
  g_deep_fe_base = drum_init_tables(0xFF, /*pin_block0=*/true);
  for (int s = 0; s < 8; s++) {
    deep65280_mmu[0][s] = (uint8_t)s;
    deep65280_mmu[1][s] = (uint8_t)(0x38 + s);
    sim_ensure_block(deep65280_mmu[0][s]);
    sim_ensure_block(deep65280_mmu[1][s]);
  }
  deep65280_active_task = 0;
  update_task_mmu();

  uint32_t rng = 0xC0C03256u;
  auto next_rand = [&]() -> uint32_t {
    rng ^= rng << 13;
    rng ^= rng >> 17;
    rng ^= rng << 5;
    return rng;
  };

  for (int step = 0; step < 2000; step++) {
    int task = (int)(next_rand() & 1u);
    int slot = (int)((next_rand() >> 1) % 7u);  // slots 0..6
    uint8_t blk = (uint8_t)((next_rand() >> 8) & 0xFFu);

    deep65280_mmu[task][slot] = blk;
    deep65280_active_task = (uint8_t)task;
    int f = drum_touch_or_alloc_sram(blk);
    if (f < 0) {
      drum_request_halt_sync();
      CHECK(g_drum_halt_pending, "halt armed on miss at step %d", step);
      f = sim_ensure_block(blk);
      g_drum_halt_pending = false;
      g_drum_req_sent = false;
      g_drum_sync_status.store(0, std::memory_order_relaxed);
    }
    update_task_mmu();

    // Verify existing contents of `blk` match `ref_mem` at 8 sample offsets, then write 8 new bytes!
    uint32_t phys_base = task_mmu_base[slot];
    uint32_t ref_base  = (uint32_t)blk << 13;
    for (int k = 0; k < 8; k++) {
      uint16_t off = (uint16_t)((next_rand() + k * 1021u) & 0x1FFFu);
      uint8_t got = sram[phys_base + off];
      uint8_t exp = ref_mem[ref_base + off];
      if (got != exp) {
        CHECK(false, "step %d blk 0x%02X off 0x%04X: got 0x%02X != exp 0x%02X", step, blk, off, got, exp);
        break;
      }
      uint8_t val = (uint8_t)(next_rand() & 0xFFu);
      sram[phys_base + off] = val;
      ref_mem[ref_base + off] = val;
    }
  }

  // Final full-2MB verification across all 256 blocks!
  for (uint32_t b = 0; b < 256; b++) {
    uint8_t f = drum_block_frame((uint8_t)b);
    const uint8_t* actual = (f < 32) ? &sram[(uint32_t)f << 13] : &backing_drum[b << 13];
    if (memcmp(actual, &ref_mem[b << 13], 8192) != 0) {
      CHECK(false, "final 2MB verify mismatch in block 0x%02X (resident frame=%u)", b, f);
    }
  }
  CHECK(g_drum_swap_outs > 500 && g_drum_swap_ins > 400,
        "expected heavy swapping in 2MB stress test (outs=%u, ins=%u)", g_drum_swap_outs, g_drum_swap_ins);
  uint32_t stress_outs = g_drum_swap_outs;
  uint32_t stress_ins = g_drum_swap_ins;

  // Test 5: Deferred unmapped-slot write buffering & replay (6809E IRQ stacking during drum miss).
  // Verify that a 12-byte stack push targeting an unmapped slot does not corrupt Block $00
  // and replays cleanly into the newly swapped-in block.
  {
    drum_init_tables(0x3Fu, /*pin_block0=*/true, 32);
    memset(sram, 0, sizeof(sram));
    // Put sentinel bytes in Block $00 (frame 0) at stack offset $01F0..$01FB.
    for (int i = 0; i < 12; i++) sram[0x01F0 + i] = (uint8_t)(0xA0 + i);

    uint8_t active_blk[8] = {0x16, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x3F};
    g_drum_unmapped_slots = 0x01u;  // slot 0 (block $16) unmapped
    for (int i = 0; i < 12; i++) {
      bool buffered = drum_buffer_unmapped_write((uint16_t)(0x01F0 + i), (uint8_t)(0x50 + i), active_blk);
      CHECK(buffered, "deferred write %d to unmapped slot 0 should be buffered", i);
    }
    // Writes to a mapped slot (slot 1) must NOT be intercepted.
    CHECK(!drum_buffer_unmapped_write(0x2010, 0x99, active_blk), "mapped slot 1 should not be buffered");
    // Block $00 must be completely untouched.
    for (int i = 0; i < 12; i++) {
      CHECK(sram[0x01F0 + i] == (uint8_t)(0xA0 + i), "Block $00 corrupted at offset 0x%04X", 0x01F0 + i);
    }
    // Simulate Core 0 loading block $16 into frame 5, then replaying deferred writes.
    int f16 = drum_touch_or_alloc_sram(0x16);
    CHECK(f16 > 0 && f16 < 31, "expected valid frame for block $16, got %d", f16);
    drum_replay_deferred_writes(sram, 0x3Fu);
    CHECK(g_drum_deferred_write_count == 0 && g_drum_unmapped_slots == 0,
          "deferred write state should reset after replay");
    for (int i = 0; i < 12; i++) {
      uint8_t got = sram[((uint32_t)f16 << 13) | (0x01F0 + i)];
      CHECK(got == (uint8_t)(0x50 + i), "replayed byte %d mismatch: got 0x%02X", i, got);
    }
  }

  if (failures) {
    printf("tether_drum_test: %d FAILURES\n", failures);
    return 1;
  }
  printf("tether_drum_test: OK (2MB stress: %u swap-outs, %u swap-ins, 0 mismatches)\n",
         stress_outs, stress_ins);
  return 0;
}
