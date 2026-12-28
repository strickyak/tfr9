#pragma once
// hydra_port.h -- HydraPort 4-byte Multi-Headed I/O Multiplexer + 1-byte `hirq` (Christmas Proposal).
//
// Spec: doc/io-port-hydra.md
//   - 4-byte HydraPort window (`hydra=ff60..ff7a`, default 0xFF60..0xFF63):
//       base+0  HYDRA_SW  (R/W)   Switch / Claim port: 64..191 ($40..$BF) claims, 0 frees
//       base+1  HYDRA_CS  (R/W)   Control / Status port for active head
//       base+2  HYDRA_D0  (R/W)   Data port 0 (MSB for big-endian 16-bit LDD/STD)
//       base+3  HYDRA_D1  (R/W)   Data port 1 (LSB for big-endian 16-bit LDD/STD)
//   - 1-byte non-multiplexed IRQ register (`hirq=ff60..ff7e`, default 0xFF7E):
//       Q0 (0x01) .. Q7 (0x80): Read = active IRQ bitmask; Write = Write-1-to-Clear (W1C).
//
// Finalized state machine rules:
//   - Reset state: FREE (HYDRA_SW == 0).
//   - Freeing when already FREE (Write HYDRA_SW = 0): idempotent no-op (not an error).
//   - Accessing HYDRA_CS / HYDRA_D0 / HYDRA_D1 while FREE: strict Hardware Fault.
//   - Double-claim or out-of-range write (not in {0, 64..191}) to HYDRA_SW: Hardware Fault.
//   - Claiming a valid HydraType (64..191) with no head installed: succeeds (HYDRA_SW reads T);
//     CS/D0/D1 read 0xFF and ignore writes until freed (0).
//   - Hardware Fault (sticky until hardware reset): all HydraPort devices stop operating,
//     all 4 HydraPort addresses read 0xFF, writes are ignored, and `hirq` clears & reads 0x00.
//
// All Core 1 handlers are named IN_RAM functions (zero lambdas, zero XIP flash reads).
// Compiles cleanly on Linux host for unit testing when HYDRA_HOST_TEST is defined.

#include <stddef.h>
#include <stdint.h>
#include <string.h>

#ifndef IN_RAM
#define IN_RAM
#endif
#ifndef FORCE_INLINE
#define FORCE_INLINE inline
#endif

namespace hydra {

using byte = unsigned char;
using uint = unsigned int;

// Registry Head IDs (flat 128-entry space: 64..191 / 0x40..0xBF)
constexpr uint8_t kHeadMin       = 0x40u;  // 64
constexpr uint8_t kHeadMax       = 0xBFu;  // 191
constexpr uint8_t kNumHeads      = 128u;
constexpr uint8_t kQueryMin      = 0x20u;  // 32 (32..63 = optional non-Hydra / system query IDs)
constexpr uint8_t kNumSysQueries = 32u;    // 32..63

constexpr uint8_t kHeadDiscovery = 0x40u;  // hydra_discovery (always present when HydraPort enabled)
constexpr uint8_t kHeadInfo      = 0x41u;  // e1_info
constexpr uint8_t kHeadRtc       = 0x42u;  // e1_rtc
constexpr uint8_t kHeadAudio     = 0x43u;  // e1_audio
constexpr uint8_t kHeadHydraDsk  = 0x44u;  // hydradsk (HydraPort multiplexed virtual disk)
constexpr uint8_t kHeadAcia0     = 0x50u;  // acia0 .. acia7 ($50..$57, default Q0..Q7)
constexpr uint8_t kHeadAcia7     = 0x57u;
constexpr uint8_t kHeadRandom    = 0x60u;  // random (RP2350B hardware TRNG byte stream)
constexpr uint8_t kHeadLed25     = 0x61u;  // led25 (GPIO 25 LED ownership & bit-0 control)

// Default addresses (Christmas Proposal)
constexpr uint16_t kDefaultBase      = 0xFF60u;
constexpr uint16_t kMinBase          = 0xFF60u;
constexpr uint16_t kMaxBase          = 0xFF7Au;  // $FF7A..$FF7D (leaves $FF7E for hirq, < $FF7F)
constexpr uint16_t kDefaultHirq      = 0xFF7Eu;
constexpr uint16_t kMinHirq          = 0xFF60u;
constexpr uint16_t kMaxHirq          = 0xFF7Eu;

// Fault reason codes (for diagnostics / emulators)
enum FaultReason : uint8_t {
  kFaultNone          = 0,
  kFaultBadSwWrite    = 1,  // Out-of-range write (1..63 or 192..255) to HYDRA_SW
  kFaultDoubleClaim   = 2,  // Non-zero write to HYDRA_SW while already CLAIMED
  kFaultReadWhileFree = 3,  // Read of HYDRA_CS / D0 / D1 while FREE
  kFaultWriteWhileFree = 4, // Write to HYDRA_CS / D0 / D1 while FREE
};

// Per-head Core-1 SRAM callback table (all function pointers MUST be named IN_RAM functions).
struct HeadOps {
  byte version;                     // 0 = not installed; '1' (0x31) = v1; etc.
  uint8_t info_slot;                // index into Core::info_pool, or 0xFF if none
  int8_t irq_q;                     // -1 = no Q bit, or 0..7 for Q0..Q7
  void (*on_claim)(uint8_t head_id);
  void (*on_free)(uint8_t head_id);
  byte (*read_cs)(uint8_t head_id);
  void (*write_cs)(uint8_t head_id, byte d);
  byte (*read_d0)(uint8_t head_id);
  void (*write_d0)(uint8_t head_id, byte d);
  byte (*read_d1)(uint8_t head_id);
  void (*write_d1)(uint8_t head_id, byte d);
};

// Optional read-only metadata for query IDs 32..63 ($20..$3F) via $40 hydra_discovery.
struct SysQueryEntry {
  byte version;
  uint8_t info_slot;
};

static constexpr uint8_t kMaxInstalledHeads = 24;
static constexpr uint8_t kMaxInfoSlots = 24;
static constexpr uint8_t kInfoSlotLen  = 32;

// Head $61 LED25 state (checked by LedOn/LedOff & GerbilAssertHalt/GerbilReleaseHalt)
inline volatile bool g_led25_owned = false;
inline volatile byte g_led25_state = 0;

// Forward declarations of fast-path static IN_RAM dispatch sentinels.
static byte IN_RAM const_ff_read(uint8_t);
static void IN_RAM noop_write(uint8_t, byte);
static byte IN_RAM fault_read_cs(uint8_t);
static byte IN_RAM fault_read_d0(uint8_t);
static byte IN_RAM fault_read_d1(uint8_t);
static void IN_RAM fault_write_cs(uint8_t, byte);
static void IN_RAM fault_write_d0(uint8_t, byte);
static void IN_RAM fault_write_d1(uint8_t, byte);

struct Core {
  uint16_t base_addr = kDefaultBase;
  uint16_t hirq_addr = kDefaultHirq;
  bool active = false;
  bool hirq_active = false;

  // Live Core-1 state (strictly SRAM)
  volatile byte sw = 0;
  volatile bool fault = false;
  volatile bool fault_reported = false;
  volatile byte fault_prev_sw = 0;
  volatile byte fault_bad_val = 0;
  volatile uint8_t fault_reason = kFaultNone;
  volatile byte irq_flags = 0;

  // Pre-resolved active head callbacks (updated on WriteSw / Fault / Reset so
  // hot-path 1.79 MHz reads of CS/D0/D1 execute in ~4 ARM instructions!).
  byte (*cur_read_cs)(uint8_t)       = fault_read_cs;
  void (*cur_write_cs)(uint8_t, byte) = fault_write_cs;
  byte (*cur_read_d0)(uint8_t)       = fault_read_d0;
  void (*cur_write_d0)(uint8_t, byte) = fault_write_d0;
  byte (*cur_read_d1)(uint8_t)       = fault_read_d1;
  void (*cur_write_d1)(uint8_t, byte) = fault_write_d1;

  // IRQ Q0..Q7 conflict-checked registry (configured on Core 0)
  uint8_t irq_claimed_mask = 0;
  const char* irq_owners[8] = {nullptr, nullptr, nullptr, nullptr, nullptr, nullptr, nullptr, nullptr};

  // Discovery ($40) per-claim pre-cached state (strictly SRAM, O(1) 3-instruction read)
  volatile byte disc_cached_ver = 0;
  const char* volatile disc_cached_info_ptr = nullptr;

  // Compact O(1) head table & SRAM string pool (zero XIP flash reads from Core 1)
  uint8_t head_slot[kNumHeads];           // 0xFF = absent, else index into slots[]
  HeadOps slots[kMaxInstalledHeads];
  uint8_t num_slots = 0;
  SysQueryEntry sys_queries[kNumSysQueries];
  char info_pool[kMaxInfoSlots][kInfoSlotLen];
  uint8_t info_pool_used = 0;

  // Optional emulator/host fault hook (nullptr on bare-metal Pico)
  void (*on_fault)(uint8_t reason, byte prev_sw, byte bad_val) = nullptr;

  FORCE_INLINE void SetFreeDispatch() {
    cur_read_cs  = fault_read_cs;
    cur_write_cs = fault_write_cs;
    cur_read_d0  = fault_read_d0;
    cur_write_d0 = fault_write_d0;
    cur_read_d1  = fault_read_d1;
    cur_write_d1 = fault_write_d1;
  }

  FORCE_INLINE void SetNoDeviceDispatch() {
    cur_read_cs  = const_ff_read;
    cur_write_cs = noop_write;
    cur_read_d0  = const_ff_read;
    cur_write_d0 = noop_write;
    cur_read_d1  = const_ff_read;
    cur_write_d1 = noop_write;
  }

  void ResetAll() {
    base_addr = kDefaultBase;
    hirq_addr = kDefaultHirq;
    active = false;
    hirq_active = false;
    sw = 0;
    fault = false;
    fault_reported = false;
    fault_prev_sw = 0;
    fault_bad_val = 0;
    fault_reason = kFaultNone;
    irq_flags = 0;
    SetFreeDispatch();
    irq_claimed_mask = 0;
    for (int i = 0; i < 8; i++) irq_owners[i] = nullptr;
    disc_cached_ver = 0;
    disc_cached_info_ptr = nullptr;
    memset(head_slot, 0xFF, sizeof(head_slot));
    memset(slots, 0, sizeof(slots));
    for (uint i = 0; i < kMaxInstalledHeads; i++) {
      slots[i].info_slot = 0xFFu;
      slots[i].irq_q = -1;
    }
    num_slots = 0;
    memset(sys_queries, 0, sizeof(sys_queries));
    for (uint i = 0; i < kNumSysQueries; i++) {
      sys_queries[i].info_slot = 0xFFu;
    }
    memset(info_pool, 0, sizeof(info_pool));
    info_pool_used = 0;
  }

  FORCE_INLINE const HeadOps* FindHead(uint8_t head_id) const {
    if (head_id < kHeadMin || head_id > kHeadMax) return nullptr;
    uint8_t s = head_slot[head_id - kHeadMin];
    if (s >= kMaxInstalledHeads) return nullptr;
    return &slots[s];
  }

  // Hardware RESET# (preserves installed heads & Q assignments, clears fault/claim/IRQs).
  FORCE_INLINE void HardwareReset() {
    sw = 0;
    fault = false;
    fault_reported = false;
    fault_prev_sw = 0;
    fault_bad_val = 0;
    fault_reason = kFaultNone;
    irq_flags = 0;
    SetFreeDispatch();
    disc_cached_ver = 0;
    disc_cached_info_ptr = nullptr;
    g_led25_owned = false;
    g_led25_state = 0;
  }

  uint8_t AllocInfoString(const char* s) {
    if (!s || !s[0]) return 0xFFu;
    if (info_pool_used >= kMaxInfoSlots) return 0xFFu;
    uint8_t slot = info_pool_used++;
    size_t n = strlen(s);
    if (n >= kInfoSlotLen) n = kInfoSlotLen - 1;
    memcpy(info_pool[slot], s, n);
    info_pool[slot][n] = '\0';
    return slot;
  }

  bool RegisterHead(uint8_t head_id, byte version, const char* info_str,
                    void (*on_claim)(uint8_t), void (*on_free)(uint8_t),
                    byte (*read_cs)(uint8_t), void (*write_cs)(uint8_t, byte),
                    byte (*read_d0)(uint8_t), void (*write_d0)(uint8_t, byte),
                    byte (*read_d1)(uint8_t), void (*write_d1)(uint8_t, byte),
                    int8_t irq_q = -1) {
    if (head_id < kHeadMin || head_id > kHeadMax || version == 0) return false;
    uint8_t& s = head_slot[head_id - kHeadMin];
    if (s >= kMaxInstalledHeads) {
      if (num_slots >= kMaxInstalledHeads) return false;
      s = num_slots++;
    }
    HeadOps& h = slots[s];
    h.version = version;
    h.info_slot = AllocInfoString(info_str);
    h.irq_q = irq_q;
    h.on_claim = on_claim;
    h.on_free = on_free;
    h.read_cs = read_cs;
    h.write_cs = write_cs;
    h.read_d0 = read_d0;
    h.write_d0 = write_d0;
    h.read_d1 = read_d1;
    h.write_d1 = write_d1;
    return true;
  }

  bool RegisterSysQuery(uint8_t query_id, byte version, const char* info_str) {
    if (query_id < kQueryMin || query_id >= kHeadMin || version == 0) return false;
    SysQueryEntry& e = sys_queries[query_id - kQueryMin];
    e.version = version;
    e.info_slot = AllocInfoString(info_str);
    return true;
  }

  // Conflict-checked Q0..Q7 allocator. Returns false if q >= 8 or already claimed.
  bool ClaimIrq(uint8_t q, const char* owner, const char** conflict_owner = nullptr) {
    if (conflict_owner) *conflict_owner = nullptr;
    if (q >= 8u) return false;
    uint8_t bit = (uint8_t)(1u << q);
    if ((irq_claimed_mask & bit) != 0) {
      if (conflict_owner) *conflict_owner = irq_owners[q];
      return false;
    }
    irq_claimed_mask = (uint8_t)(irq_claimed_mask | bit);
    irq_owners[q] = owner ? owner : "?";
    return true;
  }

  FORCE_INLINE void RaiseIrq(uint8_t q) {
    if (q < 8u && !fault) {
      irq_flags = (byte)(irq_flags | (byte)(1u << q));
    }
  }

  FORCE_INLINE void TriggerFault(uint8_t reason, byte bad_val) {
    if (!fault) {
      fault_prev_sw = sw;
      fault_bad_val = bad_val;
      fault_reason = reason;
      fault = true;
      irq_flags = 0;
      SetNoDeviceDispatch();
      if (on_fault) on_fault(reason, fault_prev_sw, bad_val);
    }
  }

  FORCE_INLINE byte ReadSw() const {
    return fault ? 0xFFu : sw;
  }

  FORCE_INLINE void WriteSw(byte d) {
    if (fault) return;
    if (d == 0u) {
      // Idempotent free: freeing while already FREE is a benign no-op.
      if (sw != 0u) {
        const HeadOps* h = FindHead(sw);
        if (h && h->version != 0u && h->on_free) h->on_free(sw);
        sw = 0u;
        SetFreeDispatch();
      }
      return;
    }
    if (d < kHeadMin || d > kHeadMax) {
      TriggerFault(kFaultBadSwWrite, d);
      return;
    }
    if (sw != 0u) {
      TriggerFault(kFaultDoubleClaim, d);
      return;
    }
    sw = d;
    const HeadOps* h = FindHead(d);
    if (h && h->version != 0u) {
      cur_read_cs  = h->read_cs  ? h->read_cs  : const_ff_read;
      cur_write_cs = h->write_cs ? h->write_cs : noop_write;
      cur_read_d0  = h->read_d0  ? h->read_d0  : const_ff_read;
      cur_write_d0 = h->write_d0 ? h->write_d0 : noop_write;
      cur_read_d1  = h->read_d1  ? h->read_d1  : const_ff_read;
      cur_write_d1 = h->write_d1 ? h->write_d1 : noop_write;
      if (h->on_claim) h->on_claim(d);
    } else {
      // Option B: uninstalled valid head -> CS/D0/D1 read 0xFF, writes ignored until freed
      SetNoDeviceDispatch();
    }
  }

  // off: 1 = HYDRA_CS, 2 = HYDRA_D0, 3 = HYDRA_D1
  FORCE_INLINE byte ReadReg(uint8_t off) {
    if (off == 1u) return cur_read_cs(sw);
    if (off == 2u) return cur_read_d0(sw);
    if (off == 3u) return cur_read_d1(sw);
    return 0xFFu;
  }

  FORCE_INLINE void WriteReg(uint8_t off, byte d) {
    if (off == 1u) cur_write_cs(sw, d);
    else if (off == 2u) cur_write_d0(sw, d);
    else if (off == 3u) cur_write_d1(sw, d);
  }

  FORCE_INLINE byte ReadIrq() const {
    return fault ? 0x00u : irq_flags;
  }

  FORCE_INLINE void WriteIrq(byte d) {
    if (!fault) {
      irq_flags = (byte)(irq_flags & (byte)(~d));  // Write-1-to-Clear (W1C)
    }
  }
};

// Global singleton Core (lives in SRAM .bss/.data)
inline Core g_core;

// Fast-path static IN_RAM dispatch sentinels
static byte IN_RAM const_ff_read(uint8_t) { return 0xFFu; }
static void IN_RAM noop_write(uint8_t, byte) {}
static byte IN_RAM fault_read_cs(uint8_t) { g_core.TriggerFault(kFaultReadWhileFree, 1u); return 0xFFu; }
static byte IN_RAM fault_read_d0(uint8_t) { g_core.TriggerFault(kFaultReadWhileFree, 2u); return 0xFFu; }
static byte IN_RAM fault_read_d1(uint8_t) { g_core.TriggerFault(kFaultReadWhileFree, 3u); return 0xFFu; }
static void IN_RAM fault_write_cs(uint8_t, byte) { g_core.TriggerFault(kFaultWriteWhileFree, 1u); }
static void IN_RAM fault_write_d0(uint8_t, byte) { g_core.TriggerFault(kFaultWriteWhileFree, 2u); }
static void IN_RAM fault_write_d1(uint8_t, byte) { g_core.TriggerFault(kFaultWriteWhileFree, 3u); }

// ---------------------------------------------------------------------------
// Head $40: hydra_discovery (always registered when HydraPort is installed)
// ---------------------------------------------------------------------------
static void IN_RAM disc_on_claim(uint8_t) {
  // Before first write to D0: D0 reads claimed Q0..Q7 IRQ bitmap, D1 reads 0.
  g_core.disc_cached_ver = g_core.irq_claimed_mask;
  g_core.disc_cached_info_ptr = nullptr;
}

static byte IN_RAM disc_read_cs(uint8_t) {
  return 0x01u;  // Ready
}

static byte IN_RAM disc_read_d0(uint8_t) {
  return g_core.disc_cached_ver;
}

static void IN_RAM disc_write_d0(uint8_t, byte d) {
  byte ver = 0u;
  uint8_t slot = 0xFFu;
  if (d >= kHeadMin && d <= kHeadMax) {
    const HeadOps* h = g_core.FindHead(d);
    if (h) {
      ver = h->version;
      slot = h->info_slot;
    }
  } else if (d >= kQueryMin && d < kHeadMin) {
    ver = g_core.sys_queries[d - kQueryMin].version;
    slot = g_core.sys_queries[d - kQueryMin].info_slot;
  }
  g_core.disc_cached_ver = ver;
  g_core.disc_cached_info_ptr = (slot < kMaxInfoSlots) ? g_core.info_pool[slot] : nullptr;
}

static byte IN_RAM disc_read_d1(uint8_t) {
  const char* p = g_core.disc_cached_info_ptr;
  if (!p) return 0u;
  byte ch = (byte)*p;
  if (ch != 0u) g_core.disc_cached_info_ptr = p + 1;
  return ch;
}

inline void InstallDiscoveryHead() {
  g_core.RegisterHead(
      kHeadDiscovery, (byte)'1', "hydra_discovery v1",
      disc_on_claim, nullptr,
      disc_read_cs, nullptr,
      disc_read_d0, disc_write_d0,
      disc_read_d1, nullptr);
}

// ---------------------------------------------------------------------------
// Head $60: random (RP2350B hardware TRNG SRAM ring + xorshift fallback)
//
// Core 0 fills the 64-byte SRAM ring from RP2350B's hardware TRNG (`get_rand_32()`
// in `pico_rand`, backed by `trng_hw->ehr_data`). Core 1 pops bytes in ~9 ARM
// instructions (~36 ns, 1.79 MHz CoCo 3 safe) with zero flash calls or stalls;
// if a rapid burst outruns Core 0 refill, it falls back seamlessly to a
// TRNG-seeded 32-bit xorshift until Core 0 tops the ring back up.
//   - HYDRA_CS: always reads 0x01 (bit7=0 Not Busy, bit6=0 No Error, bit0=1 Ready)
//   - HYDRA_D0 / HYDRA_D1: each read returns the next random byte (16-bit LDD gives 2 bytes)
//   - Writes to CS / D0 / D1: ignored
// ---------------------------------------------------------------------------
constexpr uint8_t kRandBufSize = 64u;
constexpr uint8_t kRandBufMask = kRandBufSize - 1u;
inline byte g_rand_buf[kRandBufSize] = {};
inline volatile uint8_t g_rand_head = 0;
inline volatile uint8_t g_rand_tail = 0;
inline uint32_t g_rand_state = 0x9E3779B9u;

static byte IN_RAM head_random_read_cs(uint8_t) {
  return 0x01u;  // Not Busy (bit7=0), No Error (bit6=0), Data Ready (bit0=1)
}

static byte IN_RAM head_random_read_data(uint8_t) {
  uint8_t t = g_rand_tail;
  if (t != g_rand_head) {
    byte b = g_rand_buf[t & kRandBufMask];
    g_rand_tail = (uint8_t)(t + 1u);
    return b;
  }
  uint32_t s = g_rand_state;
  s ^= s << 13;
  s ^= s >> 17;
  s ^= s << 5;
  g_rand_state = s;
  return (byte)s;
}

inline void RandomPushWord(uint32_t w) {
  uint8_t h = g_rand_head;
  g_rand_buf[(h + 0u) & kRandBufMask] = (byte)(w & 0xFFu);
  g_rand_buf[(h + 1u) & kRandBufMask] = (byte)((w >> 8) & 0xFFu);
  g_rand_buf[(h + 2u) & kRandBufMask] = (byte)((w >> 16) & 0xFFu);
  g_rand_buf[(h + 3u) & kRandBufMask] = (byte)((w >> 24) & 0xFFu);
#ifndef HYDRA_HOST_TEST
  __dmb();
#endif
  g_rand_head = (uint8_t)(h + 4u);
  if (w != 0u) g_rand_state ^= w;
  if (g_rand_state == 0u) g_rand_state = 0x9E3779B9u;
}

inline void RandomReset() {
  g_rand_head = 0;
  g_rand_tail = 0;
  g_rand_state = 0x9E3779B9u;
}

inline void InstallRandomHead() {
  g_core.RegisterHead(
      kHeadRandom, (byte)'1', "random v1",
      nullptr, nullptr,
      head_random_read_cs, nullptr,
      head_random_read_data, nullptr,
      head_random_read_data, nullptr);
}

// ---------------------------------------------------------------------------
// Head $61: led25 (GPIO 25 LED ownership & bit-0 control)
//
// - Claiming $61 transfers ownership of GPIO 25 from default IRQ/HALT activity
//   to this head (`g_led25_owned = true`, persisting across Free->Claim until
//   hardware RESET#) and syncs GPIO 25 to `g_led25_state` (initially 0 = off).
// - Writing HYDRA_D0 or HYDRA_D1 sets GPIO 25 to bit 0 (1 = on, 0 = off).
// - Reading HYDRA_D0 or HYDRA_D1 returns the current bit-0 LED state (0 or 1).
// - Reading HYDRA_CS returns 0x01 (Not Busy, No Error, Ready); CS writes ignored.
// ---------------------------------------------------------------------------
static FORCE_INLINE void Led25ApplyHardware(byte on) {
#ifndef HYDRA_HOST_TEST
  gpio_put(25u, on != 0u);
#else
  (void)on;
#endif
}

static void IN_RAM head_led25_on_claim(uint8_t) {
  g_led25_owned = true;
  Led25ApplyHardware(g_led25_state);
}

static byte IN_RAM head_led25_read_cs(uint8_t) {
  return 0x01u;
}

static byte IN_RAM head_led25_read_data(uint8_t) {
  return g_led25_state;
}

static void IN_RAM head_led25_write_data(uint8_t, byte d) {
  byte on = (byte)(d & 1u);
  g_led25_state = on;
  Led25ApplyHardware(on);
}

inline void InstallLed25Head() {
  g_led25_owned = false;
  g_led25_state = 0;
  g_core.RegisterHead(
      kHeadLed25, (byte)'1', "led25 v1",
      head_led25_on_claim, nullptr,
      head_led25_read_cs, nullptr,
      head_led25_read_data, head_led25_write_data,
      head_led25_read_data, head_led25_write_data);
}

// ---------------------------------------------------------------------------
// Named IN_RAM bus dispatchers for IoSet() (never lambdas!)
// ---------------------------------------------------------------------------
static byte IN_RAM bus_read_sw(uint)           { return g_core.ReadSw(); }
static void IN_RAM bus_write_sw(uint, byte d)  { g_core.WriteSw(d); }
static byte IN_RAM bus_read_cs(uint)           { return g_core.cur_read_cs(g_core.sw); }
static void IN_RAM bus_write_cs(uint, byte d)  { g_core.cur_write_cs(g_core.sw, d); }
static byte IN_RAM bus_read_d0(uint)           { return g_core.cur_read_d0(g_core.sw); }
static void IN_RAM bus_write_d0(uint, byte d)  { g_core.cur_write_d0(g_core.sw, d); }
static byte IN_RAM bus_read_d1(uint)           { return g_core.cur_read_d1(g_core.sw); }
static void IN_RAM bus_write_d1(uint, byte d)  { g_core.cur_write_d1(g_core.sw, d); }
static byte IN_RAM bus_read_irq(uint)          { return g_core.ReadIrq(); }
static void IN_RAM bus_write_irq(uint, byte d) { g_core.WriteIrq(d); }

}  // namespace hydra

// ---------------------------------------------------------------------------
// Firmware-integrated Hydra heads ($41..$44, $50) & Install() helpers
// (excluded during standalone Linux host unit tests with -DHYDRA_HOST_TEST)
// ---------------------------------------------------------------------------
#ifndef HYDRA_HOST_TEST

#include "pico/rand.h"

namespace hydra {

// --- Head $41: e1_info ---
static byte IN_RAM head_info_read_cs(uint8_t)          { return info_read_status(0); }
static void IN_RAM head_info_write_cs(uint8_t, byte d) { info_write_trigger(0, d); }
static byte IN_RAM head_info_read_d0(uint8_t)          { return info_read_stream(0); }

// --- Head $42: e1_rtc (8-byte atomic snapshot on claim or write_cs(0); D0/D1 both advance for LDD) ---
inline byte g_rtc_snap[8] = {20, 26, 1, 1, 4, 0, 0, 0};
inline volatile uint8_t g_rtc_snap_pos = 0;

static void IN_RAM head_rtc_snapshot(uint8_t) {
  for (int i = 0; i < 8; i++) g_rtc_snap[i] = g_rtc_regs[i];
  g_rtc_snap_pos = 0;
}
static byte IN_RAM head_rtc_read_cs(uint8_t) {
  return g_wall_seconds ? 1u : 0u;
}
static void IN_RAM head_rtc_write_cs(uint8_t h, byte d) {
  if (d == 0u) head_rtc_snapshot(h);
}
static byte IN_RAM head_rtc_read_byte(uint8_t) {
  uint8_t p = g_rtc_snap_pos;
  if (p >= 8u) return 0u;
  g_rtc_snap_pos = (uint8_t)(p + 1u);
  return g_rtc_snap[p];
}

// --- Head $43: e1_audio (CS = audio::control R/W, D0 = SN76489 chip write) ---
static byte IN_RAM head_audio_read_cs(uint8_t)          { return audio::control; }
static void IN_RAM head_audio_write_cs(uint8_t, byte d) { audio::control = d; }
static void IN_RAM head_audio_write_d0(uint8_t, byte d) {
  audio::stat_chip_writes++;
  audio::WriteChip(d);
}

// --- Head $44: hydradsk (CS = cmd/status, D0/D1 = 4B header [drv, LSN2..0] or 256B sector FIFO) ---
// Shares the underlying Core 0 VFS/FIFO backend with legacy $FF80 EmuDsk, under the HydraDsk protocol.
inline volatile uint8_t g_hydradsk_hdr_pos = 0;
inline volatile bool g_hydradsk_write_fifo_active = false;

static byte IN_RAM head_hydradsk_read_cs(uint8_t) {
  return emudsk_read_cmd(0);
}
static void IN_RAM head_hydradsk_write_cs(uint8_t, byte d) {
  if (d == 0x00u) {
    g_hydradsk_hdr_pos = 0;
    g_hydradsk_write_fifo_active = false;
    emudsk_fifo_mode = false;
    return;
  }
  g_hydradsk_write_fifo_active = (d == 0x11u);
  emudsk_write_command(0, d);
}
static byte IN_RAM head_hydradsk_read_data(uint8_t) {
  if (emudsk_fifo_mode) {
    return emudsk_fifo_buf[emudsk_fifo_idx++];
  }
  uint8_t p = g_hydradsk_hdr_pos;
  g_hydradsk_hdr_pos = (uint8_t)((p + 1u) & 3u);
  if (p == 0u) return emudsk_drive;
  return emudsk_lsn[p - 1u];
}
static void IN_RAM head_hydradsk_write_data(uint8_t, byte d) {
  if (g_hydradsk_write_fifo_active) {
    emudsk_fifo_buf[emudsk_fifo_idx++] = d;
    return;
  }
  uint8_t p = g_hydradsk_hdr_pos;
  g_hydradsk_hdr_pos = (uint8_t)((p + 1u) & 3u);
  if (p == 0u) emudsk_drive = d;
  else emudsk_lsn[p - 1u] = d;
}

// --- Head $50: acia0 (CS = MC6850 status/ctrl, D0 = RX/TX data, defaults to Q0 in hirq) ---
inline int8_t g_acia0_irq_q = -1;

static byte IN_RAM head_acia0_read_cs(uint8_t)          { return flat65280_acia_read_status(0); }
static void IN_RAM head_acia0_write_cs(uint8_t, byte d) { flat65280_acia_write_ctrl(0, d); }
static byte IN_RAM head_acia0_read_d0(uint8_t)          { return flat65280_acia_read_rx(0); }
static void IN_RAM head_acia0_write_d0(uint8_t, byte d) { flat65280_acia_write_tx(0, d); }

inline void PollHydra() {
  if (!g_core.active) return;
  if (g_core.fault && !g_core.fault_reported) {
    g_core.fault_reported = true;
    const uint16_t base = g_core.base_addr;
    const uint8_t reason = g_core.fault_reason;
    const byte prev = g_core.fault_prev_sw;
    const byte bad = g_core.fault_bad_val;
    const char* reg = (bad == 1u) ? "HYDRA_CS" : (bad == 2u) ? "HYDRA_D0" : (bad == 3u) ? "HYDRA_D1" : "HYDRA_?";
    switch (reason) {
      case kFaultBadSwWrite:
        cobs_printf("[HYDRA FAULT at $%04X: bad-sw-write (val=$%02X, prev_sw=$%02X)]\n",
                    (unsigned)base, (unsigned)bad, (unsigned)prev);
        break;
      case kFaultDoubleClaim:
        cobs_printf("[HYDRA FAULT at $%04X: double-claim (tried=$%02X while holding=$%02X)]\n",
                    (unsigned)base, (unsigned)bad, (unsigned)prev);
        break;
      case kFaultReadWhileFree:
        cobs_printf("[HYDRA FAULT at $%04X: read-while-free (%s, prev_sw=$%02X)]\n",
                    (unsigned)base, reg, (unsigned)prev);
        break;
      case kFaultWriteWhileFree:
        cobs_printf("[HYDRA FAULT at $%04X: write-while-free (%s, prev_sw=$%02X)]\n",
                    (unsigned)base, reg, (unsigned)prev);
        break;
      default:
        cobs_printf("[HYDRA FAULT at $%04X: reason=%u (val=$%02X, prev_sw=$%02X)]\n",
                    (unsigned)base, (unsigned)reason, (unsigned)bad, (unsigned)prev);
        break;
    }
  }
  if (g_acia0_irq_q >= 0 && flat65280_rx_has_char && ((flat65280_acia_ctrl & 0x80u) != 0)) {
    g_core.RaiseIrq((uint8_t)g_acia0_irq_q);
  }
  // Top up the $60 random SRAM ring from RP2350B hardware TRNG (up to 4 words/tick).
  for (int i = 0; i < 4; i++) {
    uint8_t used = (uint8_t)(g_rand_head - g_rand_tail);
    if (used > (uint8_t)(kRandBufSize - 4u)) break;
    RandomPushWord(get_rand_32());
  }
}

}  // namespace hydra

struct HydraPort {
  static constexpr uint16_t kDefaultBase = hydra::kDefaultBase;
  static constexpr uint16_t kDefaultHirq = hydra::kDefaultHirq;

  static void Reset() {
    hydra::g_core.ResetAll();
    hydra::g_rtc_snap_pos = 0;
    hydra::g_hydradsk_hdr_pos = 0;
    hydra::g_hydradsk_write_fifo_active = false;
    hydra::g_acia0_irq_q = -1;
    hydra::RandomReset();
    hydra::g_led25_owned = false;
    hydra::g_led25_state = 0;
  }

  static void Install(uint16_t base = kDefaultBase) {
    hydra::g_core.base_addr = base;
    hydra::g_core.active = true;
    hydra::g_core.HardwareReset();

    IoClaim(base, (uint16_t)(base + 3u), "hydra");
    IoSet((uint16_t)(base + 0u), hydra::bus_read_sw, hydra::bus_write_sw);
    IoSet((uint16_t)(base + 1u), hydra::bus_read_cs, hydra::bus_write_cs);
    IoSet((uint16_t)(base + 2u), hydra::bus_read_d0, hydra::bus_write_d0);
    IoSet((uint16_t)(base + 3u), hydra::bus_read_d1, hydra::bus_write_d1);

    // $40: hydra_discovery (always installed)
    hydra::InstallDiscoveryHead();

    // $41: e1_info
    g_info_active = true;
    g_guest_boot_us = time_us_64();
    hydra::g_core.RegisterHead(
        hydra::kHeadInfo, (byte)'1', "e1_info v1",
        nullptr, nullptr,
        hydra::head_info_read_cs, hydra::head_info_write_cs,
        hydra::head_info_read_d0, nullptr,
        nullptr, nullptr);

    // $42: e1_rtc
    g_rtc_active = true;
    rtc_refresh_regs(/*force=*/true);
    hydra::g_core.RegisterHead(
        hydra::kHeadRtc, (byte)'1', "e1_rtc v1",
        hydra::head_rtc_snapshot, nullptr,
        hydra::head_rtc_read_cs, hydra::head_rtc_write_cs,
        hydra::head_rtc_read_byte, nullptr,
        hydra::head_rtc_read_byte, nullptr);

    // $43: e1_audio (ensure PWM audio subsystem is ready without claiming fixed $FF70-$FF71)
    audio::installed = true;
    audio::EnsureInit();
    hydra::g_core.RegisterHead(
        hydra::kHeadAudio, (byte)'1', "e1_audio v1",
        nullptr, nullptr,
        hydra::head_audio_read_cs, hydra::head_audio_write_cs,
        nullptr, hydra::head_audio_write_d0,
        nullptr, nullptr);

    // $44: hydradsk (HydraPort multiplexed virtual hard disk)
    emudsk_fifo_mode = false;
    emudsk_fifo_idx = 0;
    emudsk_status = 0;
    emudsk_dma_busy = false;
    emudsk_bra_phase = 0;
    hydra::g_hydradsk_hdr_pos = 0;
    hydra::g_hydradsk_write_fifo_active = false;
    if ((g_config.vhd0 && g_config.vhd0[0]) || (g_config.vhd1 && g_config.vhd1[0])) {
      EmuDsk::OpenVhdDrives();
    }
    hydra::g_core.RegisterHead(
        hydra::kHeadHydraDsk, (byte)'1', "hydradsk v1",
        nullptr, nullptr,
        hydra::head_hydradsk_read_cs, hydra::head_hydradsk_write_cs,
        hydra::head_hydradsk_read_data, hydra::head_hydradsk_write_data,
        hydra::head_hydradsk_read_data, hydra::head_hydradsk_write_data);

    // $50: acia0 (defaults to Q0 if hirq is enabled or claimed).
    // Do NOT override g_rx_poll_fn here: CoCo PIA0 keyboard targets (rsbasic / EOU)
    // rely on g_rx_poll_fn == nullptr so tether keystrokes feed keyboard_injector.
    flat65280_acia_ctrl = 0;
    flat65280_rx_has_char = false;
    int8_t acia0_q = 0;
    const char* conflict = nullptr;
    if (!hydra::g_core.ClaimIrq((uint8_t)acia0_q, "acia0", &conflict)) {
      cobs_printf("[hydra: Q%d already claimed by %s]\n", (int)acia0_q, conflict ? conflict : "?");
      centipede_abort("hydra IRQ conflict");
    }
    hydra::g_acia0_irq_q = acia0_q;
    hydra::g_core.RegisterHead(
        hydra::kHeadAcia0, (byte)'1', "acia0 Q0 v1",
        nullptr, nullptr,
        hydra::head_acia0_read_cs, hydra::head_acia0_write_cs,
        hydra::head_acia0_read_d0, hydra::head_acia0_write_d0,
        nullptr, nullptr, acia0_q);

    // $60: random (RP2350B hardware TRNG byte stream; pre-fill 64B SRAM ring on Core 0)
    hydra::RandomReset();
    for (uint8_t i = 0; i < hydra::kRandBufSize; i += 4u) {
      hydra::RandomPushWord(get_rand_32());
    }
    hydra::InstallRandomHead();

    // $61: led25 (GPIO 25 LED ownership & bit-0 control)
    hydra::InstallLed25Head();
  }

  static void InstallHirq(uint16_t addr = kDefaultHirq) {
    hydra::g_core.hirq_addr = addr;
    hydra::g_core.hirq_active = true;
    hydra::g_core.irq_flags = 0;
    IoClaim(addr, addr, "hirq");
    IoSet(addr, hydra::bus_read_irq, hydra::bus_write_irq);
  }
};

#endif  // HYDRA_HOST_TEST
