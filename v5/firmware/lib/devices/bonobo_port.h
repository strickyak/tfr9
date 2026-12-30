#pragma once
// bonobo_port.h -- 4-byte Copico-Bonobo v2.4 compatible portal device ($FF68..$FF6B)
// for Centipede 32z (and future TFR/911H) running NekotOS-16K.
//
// Hardware-faithful 4-byte layout (real Bonobo did not decode A0):
//   base+0, base+1 ($FF68, $FF69): Control (write) / Status (read; 'b' = $62 ready)
//   base+2, base+3 ($FF6A, $FF6B): Data stream (read/write); aliasing allows 16-bit LDD/STD.
//
// Core 1 runs strictly out of SRAM with named IN_RAM functions (zero lambdas, zero flash).
// Core 0 (`bonobo_port::Pump()`) exchanges COBS+checksum packets over USB with tether:
//   P_BONOBO_MCP      = 150 (bidirectional raw MCP TCP stream)
//   C_BONOBO_RESET    = 151 (Pico -> Tether: CoCo reset / portal started)
//   C_BONOBO_CONSOLE  = 152 (Pico -> Tether: [subtype, raw_vdg_bytes...])
//   C_BONOBO_PM_BEGIN = 153 (Pico -> Tether: Postmortem start)
//   C_BONOBO_PM_DATA  = 154 (Pico -> Tether: [addr_hi, addr_lo, bytes...])
//   C_BONOBO_PM_END   = 155 (Pico -> Tether: Postmortem complete)
//
// Compiles cleanly on Linux host for unit testing when BONOBO_HOST_TEST is defined.

#include <stddef.h>
#include <stdint.h>
#include <string.h>

#ifndef IN_RAM
#define IN_RAM
#endif
#ifndef FORCE_INLINE
#define FORCE_INLINE inline
#endif

#ifndef P_BONOBO_MCP
#define P_BONOBO_MCP 150
#endif
#ifndef C_BONOBO_RESET
#define C_BONOBO_RESET 151
#endif
#ifndef C_BONOBO_CONSOLE
#define C_BONOBO_CONSOLE 152
#endif
#ifndef C_BONOBO_PM_BEGIN
#define C_BONOBO_PM_BEGIN 153
#endif
#ifndef C_BONOBO_PM_DATA
#define C_BONOBO_PM_DATA 154
#endif
#ifndef C_BONOBO_PM_END
#define C_BONOBO_PM_END 155
#endif

namespace bonobo_port {

using byte = unsigned char;
using uint = unsigned int;

constexpr uint16_t kDefaultBase = 0xFF68u;
constexpr size_t kRxRingCap = 8192u;   // power of 2
constexpr size_t kEvRingCap = 4096u;   // power of 2

// Internal Core 1 -> Core 0 event tags in ev_ring: [tag, len, payload[0..len-1]]
constexpr byte kEvMcpPush = P_BONOBO_MCP;
constexpr byte kEvReset   = C_BONOBO_RESET;
constexpr byte kEvConsole = C_BONOBO_CONSOLE;
constexpr byte kEvPmBegin = C_BONOBO_PM_BEGIN;
constexpr byte kEvPmData  = C_BONOBO_PM_DATA;
constexpr byte kEvPmEnd   = C_BONOBO_PM_END;
constexpr byte kEvTimer   = 1u;  // 2-byte big-endian microseconds (0 = cancel)

// Minimal lock-free SPSC byte ring backed by caller-provided SRAM buffer
// (uses top 12 KB of `ram[256*1024]` on RP2350B so BonoboPort adds ~0 KB static BSS!).
template <size_t CAP>
struct SpscByteRing {
  static_assert((CAP & (CAP - 1u)) == 0u, "CAP must be power of 2");
  static constexpr size_t kMask = CAP - 1u;
  volatile size_t head = 0;  // producer writes
  volatile size_t tail = 0;  // consumer reads
  byte* buf = nullptr;

  FORCE_INLINE void IN_RAM Init(byte* storage) {
    buf = storage;
    head = 0;
    tail = 0;
  }

  FORCE_INLINE void IN_RAM Reset() {
    head = 0;
    tail = 0;
  }

  FORCE_INLINE void IN_RAM Drain() {
    tail = head;
    __sync_synchronize();
  }

  FORCE_INLINE size_t IN_RAM Size() const {
    return (head - tail) & kMask;
  }

  FORCE_INLINE size_t IN_RAM Free() const {
    return kMask - Size();
  }

  FORCE_INLINE bool IN_RAM Push(byte b) {
    size_t h = head;
    size_t next = (h + 1u) & kMask;
    if (next == tail) return false;
    buf[h] = b;
    __sync_synchronize();
    head = next;
    return true;
  }

  FORCE_INLINE bool IN_RAM Pop(byte& out) {
    size_t t = tail;
    if (t == head) return false;
    out = buf[t];
    __sync_synchronize();
    tail = (t + 1u) & kMask;
    return true;
  }
};

#ifdef BONOBO_HOST_TEST
inline byte g_host_rx_storage[kRxRingCap];
inline byte g_host_ev_storage[kEvRingCap];
inline byte g_host_scratch[512];
#endif

constexpr uint8_t kXferBufCap = 128u;

struct State {
  bool active = false;
  uint16_t port_base = kDefaultBase;

  SpscByteRing<kRxRingCap> rx_ring;  // Core 0 -> Core 1 (MCP -> CoCo)
  SpscByteRing<kEvRingCap> ev_ring;  // Core 1 -> Core 0 (CoCo -> MCP/Console/PM/Timer)

  // Core 1 portal state (touched ONLY by Core 1 once active, or Core 0 during Reset/Install).
  // xfer_buf points to 128 bytes preceded by 2 header bytes (xfer_buf[-2..-1]) for PM addr.
  byte* xfer_buf = nullptr;
  uint8_t tx_idx = 0;
  uint8_t tx_len = 0;
  uint8_t rx_expect = 0;
  uint8_t rx_got = 0;
  uint8_t pending_read_n = 0;
  bool pending_pm_push = false;
  bool status_ready = false;
  bool pm_active = false;
  uint16_t pm_addr = 0;

  // Core 0 console batching & timer state.
  byte* console_buf = nullptr;  // [0]=subtype, [1..console_len]=vdg bytes (33 bytes)
  uint8_t console_len = 0;
  uint64_t console_first_us = 0;
  bool timer_running = false;

  void Reset() {
#ifdef BONOBO_HOST_TEST
    rx_ring.Init(g_host_rx_storage);
    ev_ring.Init(g_host_ev_storage);
    xfer_buf = g_host_scratch + 2u;
    console_buf = g_host_scratch + 256u;
#else
    // Reuse top 16 KB of ram[256*1024] (unused under gerbil_io and 16K/64K CoCo 2).
    rx_ring.Init(ram + 0x3C000u);
    ev_ring.Init(ram + 0x3E000u);
    xfer_buf = ram + 0x3F002u;
    console_buf = ram + 0x3F100u;
#endif
    tx_idx = 0;
    tx_len = 0;
    rx_expect = 0;
    rx_got = 0;
    pending_read_n = 0;
    pending_pm_push = false;
    status_ready = false;
    pm_active = false;
    pm_addr = 0;
    console_len = 0;
    console_first_us = 0;
  }
};

inline State g_state;

__attribute__((noinline))
static bool IN_RAM PushEvent(byte tag, const byte* pay, uint8_t len) {
  auto& r = g_state.ev_ring;
  if (r.Free() < (size_t)(2u + len)) return false;
  size_t h = r.head;
  constexpr size_t mask = SpscByteRing<kEvRingCap>::kMask;
  byte* buf = r.buf;
  buf[h] = tag; h = (h + 1u) & mask;
  buf[h] = len; h = (h + 1u) & mask;
  for (uint8_t i = 0; i < len; i++) {
    buf[h] = pay[i];
    h = (h + 1u) & mask;
  }
  __sync_synchronize();
  r.head = h;
  return true;
}

__attribute__((noinline))
static void IN_RAM ResetPortalVars() {
  g_state.tx_idx = 0;
  g_state.tx_len = 0;
  g_state.rx_expect = 0;
  g_state.rx_got = 0;
  g_state.pending_read_n = 0;
  g_state.pending_pm_push = false;
  g_state.status_ready = false;
  g_state.pm_active = false;
  g_state.pm_addr = 0;
}

__attribute__((noinline))
static void IN_RAM CompletePendingReadIfReady() {
  uint8_t need = g_state.pending_read_n;
  if (need > 0 && g_state.rx_ring.Size() >= need) {
    auto& r = g_state.rx_ring;
    size_t t = r.tail;
    constexpr size_t mask = SpscByteRing<kRxRingCap>::kMask;
    const byte* buf = r.buf;
    for (uint8_t i = 0; i < need; i++) {
      g_state.xfer_buf[i] = buf[t];
      t = (t + 1u) & mask;
    }
    __sync_synchronize();
    r.tail = t;
    g_state.tx_idx = 0;
    g_state.tx_len = need;
    g_state.pending_read_n = 0;
    g_state.status_ready = true;
  }
}

__attribute__((noinline))
static bool IN_RAM TryPushPmChunk() {
  g_state.xfer_buf[-2] = (byte)(g_state.pm_addr >> 8);
  g_state.xfer_buf[-1] = (byte)(g_state.pm_addr & 0xFFu);
  if (!PushEvent(kEvPmData, g_state.xfer_buf - 2, (uint8_t)(2u + g_state.rx_got))) {
    return false;
  }
  g_state.pm_addr = (uint16_t)(g_state.pm_addr + g_state.rx_got);
  g_state.rx_expect = 0;
  g_state.rx_got = 0;
  g_state.pending_pm_push = false;
  g_state.status_ready = true;
  return true;
}

static void IN_RAM HardwareReset() {
  g_state.rx_ring.Drain();
  ResetPortalVars();
  const byte zero2[2] = {0, 0};
  (void)PushEvent(kEvTimer, zero2, 2);
  (void)PushEvent(kEvReset, nullptr, 0);
}

static byte IN_RAM ReadControl(uint) {
  CompletePendingReadIfReady();
  if (g_state.pending_pm_push) (void)TryPushPmChunk();
  if (g_state.status_ready) {
    g_state.status_ready = false;
    return 'b';  // 0x62
  }
  return 0x00u;
}

static void IN_RAM WriteControl(uint, byte cmd) {
  g_state.status_ready = false;

  if (cmd == 247u) {
    // PM_BEGIN: immediately aborts any stalled read or partial transaction.
    ResetPortalVars();
    g_state.pm_active = true;
    const byte zero2[2] = {0, 0};
    (void)PushEvent(kEvTimer, zero2, 2);
    (void)PushEvent(kEvPmBegin, nullptr, 0);
    g_state.status_ready = true;
    return;
  }

  if (1u <= cmd && cmd <= 100u) {
    g_state.pending_pm_push = false;
    g_state.pending_read_n = cmd;
    CompletePendingReadIfReady();
    return;
  }

  if (101u <= cmd && cmd <= 200u) {
    g_state.pending_read_n = 0;
    g_state.pending_pm_push = false;
    g_state.rx_expect = (uint8_t)(cmd - 100u);
    g_state.rx_got = 0;
    g_state.status_ready = true;
    return;
  }

  if (cmd == 250u) {
    // Query unread MCP byte count (2-byte big-endian).
    g_state.pending_read_n = 0;
    size_t sz = g_state.rx_ring.Size();
    if (sz > 0xFFFFu) sz = 0xFFFFu;
    g_state.xfer_buf[0] = (byte)(sz >> 8);
    g_state.xfer_buf[1] = (byte)(sz & 0xFFu);
    g_state.tx_idx = 0;
    g_state.tx_len = 2;
    g_state.status_ready = true;
    return;
  }

  if (cmd == 251u) {
    // Push rx_got bytes to MCP.
    if (g_state.rx_got >= 1u && g_state.rx_got <= 100u) {
      (void)PushEvent(kEvMcpPush, g_state.xfer_buf, g_state.rx_got);
    }
    g_state.rx_expect = 0;
    g_state.rx_got = 0;
    g_state.status_ready = true;
    return;
  }

  if (cmd == 252u) {
    // Probe / reset portal buffers and stop NMI timer.
    g_state.rx_ring.Drain();
    ResetPortalVars();
    const byte zero2[2] = {0, 0};
    (void)PushEvent(kEvTimer, zero2, 2);
    g_state.status_ready = true;
    return;
  }

  if (cmd == 244u) {
    // Option B live console mirror: [subtype] or [subtype, vdg_byte].
    if (g_state.rx_got >= 1u && g_state.rx_got <= 2u) {
      (void)PushEvent(kEvConsole, g_state.xfer_buf, g_state.rx_got);
    }
    g_state.rx_expect = 0;
    g_state.rx_got = 0;
    g_state.status_ready = true;
    return;
  }

  if (cmd == 246u) {
    // PM_PUSH: stream chunk with backpressure via pending_pm_push so no chunk is dropped.
    if (g_state.pm_active && g_state.rx_got > 0u && g_state.rx_got <= 100u) {
      if (!TryPushPmChunk()) {
        g_state.pending_pm_push = true;
      }
      return;
    }
    g_state.rx_expect = 0;
    g_state.rx_got = 0;
    g_state.status_ready = true;
    return;
  }

  if (cmd == 245u) {
    // PM_END.
    if (g_state.pm_active) {
      (void)PushEvent(kEvPmEnd, nullptr, 0);
      g_state.pm_active = false;
    }
    g_state.rx_expect = 0;
    g_state.rx_got = 0;
    g_state.status_ready = true;
    return;
  }

  if (cmd == 249u) {
    // Start 2000 Hz NMI timer (500 us).
    const byte us500[2] = {0x01u, 0xF4u};
    (void)PushEvent(kEvTimer, us500, 2);
    g_state.status_ready = true;
    return;
  }

  if (cmd == 248u) {
    // Start/stop programmable NMI timer (2-byte big-endian microseconds; 0 = stop).
    if (g_state.rx_got >= 2u) {
      (void)PushEvent(kEvTimer, g_state.xfer_buf, 2);
    }
    g_state.rx_expect = 0;
    g_state.rx_got = 0;
    g_state.status_ready = true;
    return;
  }

  // Unknown command: ignore cleanly without stalling.
  g_state.status_ready = true;
}

static byte IN_RAM ReadData(uint) {
  if (g_state.tx_idx < g_state.tx_len) {
    return g_state.xfer_buf[g_state.tx_idx++];
  }
  return 0xFFu;
}

static void IN_RAM WriteData(uint, byte d) {
  if (g_state.rx_got < g_state.rx_expect && g_state.rx_got < kXferBufCap) {
    g_state.xfer_buf[g_state.rx_got++] = d;
  }
}

#ifndef BONOBO_HOST_TEST

inline struct repeating_timer g_nmi_timer;
inline std::string* usb_rx_pkt = nullptr;
inline size_t usb_rx_pos = 1;

static bool nmi_timer_callback(repeating_timer_t*) {
#ifdef G_NMI
  // Centipede 32z NMI# is open-drain active-low (GPIO_OUT drives 0, GPIO_IN releases high).
  gpio_put(G_NMI, 0);
  gpio_set_dir(G_NMI, GPIO_OUT);
  busy_wait_us_32(2);
  gpio_set_dir(G_NMI, GPIO_IN);
#endif
  return true;
}

inline void SetNmiTimer(uint16_t micros) {
  if (g_state.timer_running) {
    cancel_repeating_timer(&g_nmi_timer);
    g_state.timer_running = false;
  }
  if (micros > 0) {
    add_repeating_timer_us((int64_t)micros, nmi_timer_callback, nullptr, &g_nmi_timer);
    g_state.timer_running = true;
  }
}

inline void SendTagged(byte tag, const byte* pay, size_t len) {
  if (!usb_tether_ok()) return;
  unsigned char pkt[1 + 128];
  pkt[0] = tag;
  if (len > 128u) len = 128u;
  if (len > 0 && pay) memcpy(pkt + 1, pay, len);
  CobsEncodeAndTransmit(pkt, 1u + len, putchar_raw);
}

inline void FlushConsole() {
  if (g_state.console_len > 0) {
    SendTagged(C_BONOBO_CONSOLE, g_state.console_buf, 1u + g_state.console_len);
    g_state.console_len = 0;
  }
}

inline void Deactivate() {
  SetNmiTimer(0);
  FlushConsole();
  g_state.active = false;
  if (usb_rx_pkt) {
    delete usb_rx_pkt;
    usb_rx_pkt = nullptr;
  }
  usb_rx_pos = 1;
}

inline void Pump() {
  if (!g_state.active) return;

  // 1. Pull incoming P_BONOBO_MCP packets from USB into rx_ring.
  while (g_state.rx_ring.Free() > 0) {
    if (!usb_rx_pkt) {
      usb_rx_pkt = usb_packet_buf.Yoink([](std::string* s) {
        return s && !s->empty() && (unsigned char)(*s)[0] == P_BONOBO_MCP;
      });
      usb_rx_pos = 1;
      if (!usb_rx_pkt) break;
    }
    while (usb_rx_pos < usb_rx_pkt->size()) {
      byte b = (byte)(*usb_rx_pkt)[usb_rx_pos];
      if (!g_state.rx_ring.Push(b)) break;
      usb_rx_pos++;
    }
    if (usb_rx_pos >= usb_rx_pkt->size()) {
      delete usb_rx_pkt;
      usb_rx_pkt = nullptr;
      usb_rx_pos = 1;
    } else {
      break;
    }
  }

  // 2. Drain Core 1 -> Core 0 events from ev_ring.
  while (g_state.ev_ring.Size() >= 2u) {
    // Peek/read header only when entire event is present (Core 1 pushes atomically per event).
    byte tag = 0, len = 0;
    (void)g_state.ev_ring.Pop(tag);
    (void)g_state.ev_ring.Pop(len);
    byte pay[128];
    uint8_t n = (len <= sizeof(pay)) ? len : (uint8_t)sizeof(pay);
    for (uint8_t i = 0; i < len; i++) {
      byte b = 0;
      while (!g_state.ev_ring.Pop(b)) {}
      if (i < n) pay[i] = b;
    }

    switch (tag) {
      case kEvMcpPush:
        SendTagged(P_BONOBO_MCP, pay, n);
        break;
      case kEvReset:
        FlushConsole();
        SendTagged(C_BONOBO_RESET, nullptr, 0);
        break;
      case kEvConsole:
        if (n >= 1u) {
          byte subtype = pay[0];
          if (subtype == 2u || subtype == 3u) {
            FlushConsole();
            SendTagged(C_BONOBO_CONSOLE, &subtype, 1u);
          } else if ((subtype == 0u || subtype == 1u) && n >= 2u) {
            if (g_state.console_len > 0 && g_state.console_buf[0] != subtype) {
              FlushConsole();
            }
            if (g_state.console_len == 0) {
              g_state.console_buf[0] = subtype;
              g_state.console_first_us = time_us_64();
            }
            g_state.console_buf[1u + g_state.console_len++] = pay[1];
            if (g_state.console_len >= 32u) {
              FlushConsole();
            }
          }
        }
        break;
      case kEvPmBegin:
        FlushConsole();
        SendTagged(C_BONOBO_PM_BEGIN, nullptr, 0);
        cobs_printf("[BONOBO: Postmortem BEGIN]\n");
        break;
      case kEvPmData:
        SendTagged(C_BONOBO_PM_DATA, pay, n);
        break;
      case kEvPmEnd:
        SendTagged(C_BONOBO_PM_END, nullptr, 0);
        cobs_printf("[BONOBO: Postmortem END]\n");
        break;
      case kEvTimer:
        if (n >= 2u) {
          uint16_t micros = ((uint16_t)pay[0] << 8) | pay[1];
          SetNmiTimer(micros);
        }
        break;
      default:
        break;
    }
  }

  if (g_state.console_len > 0 && (time_us_64() - g_state.console_first_us) >= 2000u) {
    FlushConsole();
  }
}

#endif  // !BONOBO_HOST_TEST

}  // namespace bonobo_port

#ifndef BONOBO_HOST_TEST

struct BonoboPort {
  static constexpr uint16_t kDefaultBase = bonobo_port::kDefaultBase;

  static void Install(uint16_t base = kDefaultBase) {
    bonobo_port::Deactivate();
    bonobo_port::g_state.Reset();
    bonobo_port::g_state.port_base = base;
    bonobo_port::g_state.active = true;
    // 4-byte window: $FF68/$FF69 control/status (A0 undecoded), $FF6A/$FF6B data (allows 16-bit LDD/STD).
    IoClaim(base, (uint16_t)(base + 3u), "bonobo");
    IoSet((uint16_t)(base + 0u), bonobo_port::ReadControl, bonobo_port::WriteControl);
    IoSet((uint16_t)(base + 1u), bonobo_port::ReadControl, bonobo_port::WriteControl);
    IoSet((uint16_t)(base + 2u), bonobo_port::ReadData,    bonobo_port::WriteData);
    IoSet((uint16_t)(base + 3u), bonobo_port::ReadData,    bonobo_port::WriteData);
    bonobo_port::SendTagged(C_BONOBO_RESET, nullptr, 0);
  }
};

#endif  // !BONOBO_HOST_TEST
