#pragma once
// tether_drum.h -- Demand-paged 8 KB MMU LRU SRAM cache backed over USB COBS by Go `tether` (`P_TETHER_DRUM = 185`).
//
// Treat RP2350B's 256 KB `ram[]` (32 frames of 8 KB) as a zero-branch-hot-path LRU cache of up to 256 logical
// 8 KB blocks (2 MB):
//   - `128k` (mask 0x0F, 16 blocks) and `256k` (mask 0x1F, 32 blocks): pre-mapped 1:1 in SRAM; 0 USB swaps.
//   - `512k` (mask 0x3F, 64 blocks) and `2m`   (mask 0xFF, 256 blocks): 32-frame LRU cache in SRAM; blocks not
//     currently in Task 0, Task 1, or pinned ($00, $3F) are swapped in 512 B COBS chunks on demand while Core 1
//     holds the 6809E/63C09E cleanly halted (`BRA -2` + `HALT#`) with E/Q clocks running continuously.
//
// The core LRU state and functions compile both on RP2350B and standalone on the PC (`tests/host/tether_drum_test.cpp`).

#include <atomic>
#include <cstddef>
#include <cstdint>
#include <cstring>

#ifndef P_TETHER_DRUM
#define P_TETHER_DRUM 185
#endif

#ifndef IN_RAM
#define IN_RAM
#endif
#ifndef FORCE_INLINE
#define FORCE_INLINE inline
#endif
#ifndef likely
#define likely(x) __builtin_expect(!!(x), 1)
#endif
#ifndef unlikely
#define unlikely(x) __builtin_expect(!!(x), 0)
#endif

enum TetherDrumOp : uint8_t {
  DRUM_OP_RESET     = 1,  // Pico -> Tether: [185, 1, nblk_hi, nblk_lo]
  DRUM_OP_WRITE     = 2,  // Pico -> Tether: [185, 2, blk, chunk(0..15), 512B]
  DRUM_OP_FLUSH     = 3,  // Pico -> Tether: [185, 3, blk, seq]
  DRUM_OP_FLUSH_ACK = 4,  // Tether -> Pico: [185, 4, blk, seq]
  DRUM_OP_READ_REQ  = 5,  // Pico -> Tether: [185, 5, blk, seq]
  DRUM_OP_READ_DATA = 6,  // Tether -> Pico: [185, 6, blk, chunk(0..15), seq, 512B]
};

static constexpr uint8_t  DRUM_NO_FRAME   = 0xFFu;
static constexpr uint16_t DRUM_NO_BLOCK   = 0xFFFFu;
static constexpr uint8_t  DRUM_MAX_FRAMES = 32u;
// 32 bus cycles (~10 us at 3.3 MHz, ~36 us at 0.895 MHz) guarantees any in-flight multi-byte store
// (`STD $FFA4`, `PSHU`) plus a full 18-cycle 6809E IRQ stacking/vector sequence finishes and the CPU
// enters hardware HALT before Core 1 signals Core 0 (`FG2BG_DRUM_SYNC`) and tri-states the data bus.
static constexpr uint8_t DRUM_HALT_SETTLE_CYCLES = 32u;

#if USE_TETHER_DRUM

// ── Static SRAM LRU & Halt-Sync State (< 450 bytes BSS) ──
static uint8_t  g_block_to_frame[256];
static uint16_t g_frame_to_block[DRUM_MAX_FRAMES];
static uint8_t  g_frame_dirty[DRUM_MAX_FRAMES];
static uint8_t  g_frame_pinned[DRUM_MAX_FRAMES];
static uint32_t g_frame_lru_tick[DRUM_MAX_FRAMES];
static uint8_t  g_block_ever_evicted[32];  // 256-bit bitmap: 1 once block has been flushed to TetherDrum
static uint32_t g_lru_clock        = 1;
static uint8_t  g_drum_num_frames  = DRUM_MAX_FRAMES;
static uint8_t  g_drum_free_limit  = DRUM_MAX_FRAMES;  // Frames 0..(limit-1) are sequential free pool; frame 31 is pinned $3F
static uint8_t  g_next_free_frame  = 0;
static uint8_t  g_drum_seq         = 0;
static uint32_t g_drum_swap_outs   = 0;
static uint32_t g_drum_swap_ins    = 0;

// Core 1 <-> Core 0 halt handshake:
static volatile bool     g_drum_halt_pending  = false;
static volatile uint8_t  g_drum_bra_phase     = 2;
static volatile uint16_t g_drum_bra_pc        = 0;
static volatile uint8_t  g_drum_req_countdown = 0;
static volatile bool     g_drum_req_sent      = false;
static std::atomic<int8_t> g_drum_sync_status{0};  // -1 while Core 0 swap pending, 0 when ready

// Unmapped-slot write buffer (Centipede 32z / Gerbil):
// On a real CoCo 2 motherboard, HALT# asserted after cycle N is not sampled until cycle N+1+.
// If a 60 Hz PIA0 IRQ or ACIA IRQ fires on cycle N+1 right after `STB $FF91` (switching to a task
// whose stack slot was evicted to drum), the 6809E pushes 12 register bytes before entering HALT.
// Capturing writes to unmapped slots here prevents corrupting kernel block $00 and replays the
// exact bytes into the newly swapped-in block inside `drum_service_bg()` before releasing HALT#.
struct DrumDeferredWrite {
  uint8_t  blk;
  uint8_t  val;
  uint16_t off;
};
static constexpr uint8_t DRUM_MAX_DEFERRED_WRITES = 32u;
static DrumDeferredWrite g_drum_deferred_writes[DRUM_MAX_DEFERRED_WRITES];
static volatile uint8_t  g_drum_deferred_write_count = 0;
static volatile uint8_t  g_drum_unmapped_slots       = 0;

static FORCE_INLINE bool IN_RAM drum_buffer_unmapped_write(uint16_t abus, uint8_t val,
                                                           const uint8_t active_blk[8]) {
  uint8_t slot = (uint8_t)(abus >> 13);
  if (likely((g_drum_unmapped_slots & (uint8_t)(1u << slot)) == 0)) {
    return false;
  }
  uint8_t cnt = g_drum_deferred_write_count;
  if (cnt < DRUM_MAX_DEFERRED_WRITES) {
    g_drum_deferred_writes[cnt].blk = active_blk[slot];
    g_drum_deferred_writes[cnt].val = val;
    g_drum_deferred_writes[cnt].off = (uint16_t)(abus & 0x1FFFu);
    g_drum_deferred_write_count = (uint8_t)(cnt + 1u);
  }
  return true;
}

static inline void drum_replay_deferred_writes(uint8_t* ram_base, uint8_t mask) {
  uint8_t cnt = g_drum_deferred_write_count;
  for (uint8_t i = 0; i < cnt; i++) {
    uint8_t b = (uint8_t)(g_drum_deferred_writes[i].blk & mask);
    uint8_t f = g_block_to_frame[b];
    if (f < DRUM_MAX_FRAMES) {
      ram_base[((uint32_t)f << 13) | g_drum_deferred_writes[i].off] = g_drum_deferred_writes[i].val;
      g_frame_dirty[f] = 1;
    }
  }
  g_drum_deferred_write_count = 0;
  g_drum_unmapped_slots = 0;
}

static inline uint32_t drum_lru_clock_wrap() {
  for (uint8_t i = 0; i < DRUM_MAX_FRAMES; i++) {
    g_frame_lru_tick[i] = 1;
  }
  g_lru_clock = 2;
  return 2;
}

static FORCE_INLINE void IN_RAM drum_touch_frame_sram(uint8_t f) {
  g_frame_dirty[f] = 1;
  g_frame_lru_tick[f] = ++g_lru_clock;
}

// Fast Core-1 IN_RAM lookup/allocation: returns frame 0..31 on hit or virgin free frame, or -1 on cache miss.
static FORCE_INLINE int IN_RAM drum_touch_or_alloc_sram(uint8_t blk) {
  uint8_t f = g_block_to_frame[blk];
  if (likely(f != DRUM_NO_FRAME)) {
    drum_touch_frame_sram(f);
    return (int)f;
  }
  uint8_t nf = g_next_free_frame;
  if (nf < g_drum_free_limit &&
      (g_block_ever_evicted[blk >> 3] & (uint8_t)(1u << (blk & 7u))) == 0) {
    g_next_free_frame = (uint8_t)(nf + 1u);
    g_block_to_frame[blk] = nf;
    g_frame_to_block[nf] = blk;
    drum_touch_frame_sram(nf);
    return (int)nf;
  }
  return -1;
}

static FORCE_INLINE uint8_t IN_RAM drum_block_frame(uint8_t blk) {
  return g_block_to_frame[blk];
}

// Arm Core-1 `BRA -2` + `HALT#` synchronization so the CPU halts cleanly before executing against a missing block.
// Kept tiny and barrier-free (no `stlb`!) so Centipede 32z's 1.79 MHz write->read critical path never misses E-fall;
// `g_drum_sync_status.store(-1, release)` is issued at the Core-1 handoff right before `g_drum_req_sent = true`.
static FORCE_INLINE void IN_RAM drum_request_halt_sync() {
  if (!g_drum_halt_pending) {
    g_drum_bra_phase = 0;
    g_drum_bra_pc = 0;
    g_drum_req_countdown = DRUM_HALT_SETTLE_CYCLES;
    g_drum_req_sent = false;
    g_drum_halt_pending = true;
  } else if (!g_drum_req_sent) {
    // Second byte of a multi-byte MMU write (e.g. `STD $FFA4`) also missed: extend settle countdown.
    g_drum_req_countdown = DRUM_HALT_SETTLE_CYCLES;
  }
}

// Core-0 setup helper: returns physical offset `frame * 8192` in `ram[]` for `blk & mask`.
static inline uint32_t drum_alloc_or_get_phys(uint8_t blk, uint8_t mask) {
  uint8_t b = (uint8_t)(blk & mask);
  int f = drum_touch_or_alloc_sram(b);
  return (f >= 0) ? ((uint32_t)f << 13) : 0u;
}

// Pure C++ table initializer (callable by host unit tests without Pico SDK).
static inline uint32_t drum_init_tables(uint8_t mask, bool pin_block0 = true,
                                        uint8_t num_frames = DRUM_MAX_FRAMES) {
  memset(g_block_to_frame, DRUM_NO_FRAME, sizeof(g_block_to_frame));
  for (uint8_t i = 0; i < DRUM_MAX_FRAMES; i++) {
    g_frame_to_block[i] = DRUM_NO_BLOCK;
  }
  memset(g_frame_dirty, 0, sizeof(g_frame_dirty));
  memset(g_frame_pinned, 0, sizeof(g_frame_pinned));
  memset(g_frame_lru_tick, 0, sizeof(g_frame_lru_tick));
  memset(g_block_ever_evicted, 0, sizeof(g_block_ever_evicted));
  g_lru_clock = 1;
  g_drum_num_frames = (num_frames <= DRUM_MAX_FRAMES) ? num_frames : DRUM_MAX_FRAMES;
  g_drum_free_limit = g_drum_num_frames;
  g_next_free_frame = 0;
  g_drum_seq = 0;
  g_drum_swap_outs = 0;
  g_drum_swap_ins = 0;
  g_drum_halt_pending = false;
  g_drum_bra_phase = 2;
  g_drum_bra_pc = 0;
  g_drum_req_countdown = 0;
  g_drum_req_sent = false;
  g_drum_sync_status.store(0, std::memory_order_relaxed);
  g_drum_deferred_write_count = 0;
  g_drum_unmapped_slots = 0;

  if (mask <= 0x1Fu && g_drum_num_frames >= (uint8_t)(mask + 1u)) {
    // 128 KB (16 blocks) or 256 KB (32 blocks): pre-map 1:1 into frames 0..mask; 0 swaps ever occur.
    for (uint8_t b = 0; b <= mask; b++) {
      g_block_to_frame[b] = b;
      g_frame_to_block[b] = b;
      g_frame_lru_tick[b] = ++g_lru_clock;
    }
    g_next_free_frame = (uint8_t)(mask + 1u);
    g_drum_free_limit = g_next_free_frame;
    uint8_t fe_blk = (uint8_t)(0x3Fu & mask);
    g_frame_pinned[fe_blk] = 1;
    if (pin_block0) g_frame_pinned[0] = 1;
    return (uint32_t)fe_blk << 13;
  }

  // 512 KB (64 blocks) or 2 MB (256 blocks): pin block ($3F & mask) in top frame (frame 31 = 0x3E000)
  // and optionally block $00 in frame 0 (0x00000), leaving frames 0..30 sequential for initial allocations.
  uint8_t fe_blk = (uint8_t)(0x3Fu & mask);
  uint8_t fe_frame = (uint8_t)(g_drum_num_frames - 1u);
  g_drum_free_limit = fe_frame;
  g_block_to_frame[fe_blk] = fe_frame;
  g_frame_to_block[fe_frame] = fe_blk;
  g_frame_pinned[fe_frame] = 1;
  drum_touch_frame_sram(fe_frame);

  if (pin_block0) {
    int f0 = drum_touch_or_alloc_sram(0x00u);
    if (f0 >= 0) g_frame_pinned[f0] = 1;
  }
  return (uint32_t)fe_frame << 13;
}

// Pick the least-recently-used frame not currently pinned and not referenced by Task 0, Task 1,
// or unmapped $38..$3F (when !mmu_enabled). Returns frame index 0..31, or -1 if none eligible.
static inline int drum_pick_lru_victim(const uint8_t mmu[2][8], bool mmu_enabled,
                                       uint8_t mask, uint32_t extra_protected_mask = 0) {
  if (unlikely(g_lru_clock >= 0xF0000000u)) {
    drum_lru_clock_wrap();
  }
  uint32_t prot = extra_protected_mask;
  for (uint8_t f = 0; f < g_drum_num_frames; f++) {
    if (g_frame_pinned[f]) prot |= (1u << f);
  }
  for (int t = 0; t < 2; t++) {
    for (int s = 0; s < 8; s++) {
      uint8_t f = g_block_to_frame[mmu[t][s] & mask];
      if (f < DRUM_MAX_FRAMES) prot |= (1u << f);
    }
  }
  if (!mmu_enabled) {
    for (int s = 0; s < 8; s++) {
      uint8_t f = g_block_to_frame[(uint8_t)(0x38 + s) & mask];
      if (f < DRUM_MAX_FRAMES) prot |= (1u << f);
    }
  }

  int best_f = -1;
  uint32_t best_tick = 0xFFFFFFFFu;
  for (uint8_t f = 0; f < g_drum_num_frames; f++) {
    if (prot & (1u << f)) continue;
    if (best_f < 0 || g_frame_lru_tick[f] < best_tick) {
      best_tick = g_frame_lru_tick[f];
      best_f = (int)f;
    }
  }
  return best_f;
}

#else  // !USE_TETHER_DRUM

static constexpr bool g_drum_halt_pending = false;
static constexpr uint8_t g_drum_unmapped_slots = 0;
static constexpr uint32_t g_drum_swap_outs = 0;
static constexpr uint32_t g_drum_swap_ins = 0;

static FORCE_INLINE bool IN_RAM drum_buffer_unmapped_write(uint16_t, uint8_t, const uint8_t[8]) { return false; }
static inline void drum_replay_deferred_writes(uint8_t*, uint8_t) {}

static FORCE_INLINE int IN_RAM drum_touch_or_alloc_sram(uint8_t blk) { return (int)(blk & 0x1Fu); }
static FORCE_INLINE uint8_t IN_RAM drum_block_frame(uint8_t blk) { return (uint8_t)(blk & 0x1Fu); }
static FORCE_INLINE void IN_RAM drum_request_halt_sync() {}
static inline uint32_t drum_alloc_or_get_phys(uint8_t blk, uint8_t mask) {
  return (uint32_t)(blk & mask & 0x1Fu) << 13;
}
static inline uint32_t drum_init_tables(uint8_t mask, bool = true, uint8_t = 32) {
  return (uint32_t)(0x3Fu & mask & 0x1Fu) << 13;
}

#endif  // USE_TETHER_DRUM
