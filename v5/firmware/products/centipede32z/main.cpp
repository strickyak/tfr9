// Centipede 32z Firmware (v5) — RP2350B CoCo 1/2/3 Cartridge Supervisor
//
// Shares `firmware/lib/` (core, fs, tcl, devices, mem, cpu_tracker) and `firmware/engines/`
// with `tfr911h`, driving the CoCo 40-pin cartridge bus via `gerbil.pio` and four dedicated
// IN_RAM Gerbil foreground engines (`gerbil_sam64k`, `gerbil_gime`, `gerbil_gep9`, `gerbil_io`).

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include <array>
#include <atomic>
#include <cstdint>
#include <memory>

#define FORCE_INLINE inline __attribute__((always_inline))
#define force_inline FORCE_INLINE
#define IN_RAM __not_in_flash("centipede")
#define IN_FLASH

#include "gerbil.pio.h"
#include "gerbil_fdc.pio.h"
#include "hardware/clocks.h"
#include "hardware/flash.h"
#include "hardware/gpio.h"
#include "hardware/pio.h"
#include "hardware/pwm.h"
#include "hardware/regs/addressmap.h"
#include "hardware/structs/qmi.h"
#include "hardware/structs/sio.h"
#include "hardware/sync.h"
#include "hardware/timer.h"
#include "hardware/uart.h"
#include "hardware/watchdog.h"
#include "pico/bootrom.h"
#include "pico/multicore.h"
#include "pico/rand.h"
#include "pico/stdlib.h"
#include "pico/time.h"

extern "C" {
int putchar_raw(int c);
}

#define LIKELY(x)   __builtin_expect(!!(x), 1)
#define UNLIKELY(x) __builtin_expect(!!(x), 0)
#define likely(x)   LIKELY(x)
#define unlikely(x) UNLIKELY(x)

#define MHz 250
#define DEFAULT_BOARD_HOST "coco2"
#define BOOT_BOARD_NAME "centipede32z"
#define SAM_BIT_16K 1
#define SAM_BIT_64K 0
#define USE_PMODE4 1
#define GREEN_PMODE 0
#define INVERSE_PMODE 0
#define FLOPPY_OVER_VFS 1
#define AUTO_GLOB 1
#define BUG_SPLASH_MILLIS 1500

using byte = unsigned char;
using addr16 = uint16_t;

// Board pin aliases used by shared device headers (`clock_stop.h`, `gep9_io.h`, `audio_sn76489.h`):
constexpr uint RESET = G_RESET;
constexpr uint HALT  = G_HALT;
constexpr uint NMI   = G_NMI;
constexpr uint LED   = G_LED;

// Tcl interpreter
#include "tcl6.7c/tcl.h"
Tcl_Interp* global_tcl_interp = nullptr;

// COBS + Cross-Core FIFOs
#include "cobs.h"
#include "cross-core.h"

enum : byte {
  BG2FG_PEEK = 1,
  BG2FG_POKE = 2,
  BG2FG_EXIT_CONSOLE = 3,
  BG2FG_START_COCO3_STANDBY = 4,
};

enum : byte {
  FG2BG_READ = 1,
  FG2BG_WRITE = 3,
  FG0BG_FIC = 5,
  FG2BG_PUTCHAR = 6,
  FG2BG_FLOPPY_LATCH = 10,
  FG2BG_FLOPPY_COMMAND = 11,
  FG2BG_W_256 = 12,
  FG2BG_PEEK_REPLY = 13,
  FG2BG_SPOON_ON_RESET = 14,
  FG2BG_START_KEYBOARD_INJECTOR = 15,
  FG2BG_EMUDSK = 16,
  FG2BG_GEP9_DISK = 17,
  FG2BG_FUZIX_SD_READ = 18,
  FG2BG_FUZIX_SD_WRITE = 19,
  FG2BG_HOST_RESET = 20,
  FG2BG_DRUM_SYNC = 21,
  FG2BG_SDC_CMD = 22,
  FG2BG_SDC_WRITE = 23,
  FG2BG_HOST_DETECTED = 24,
};

enum : byte {
  C_LOGGING = 130,
  T_DISK_READ = 173,
  C_DISK_WRITE = 174,
  C_COMPRESSED_CYCLES = 175,
  C_CORE_DUMP = 189,
  C_PRE_PUTCHAR = 191,
  C_PUTCHAR = 193,
  C_WRITE_CYCLE = 195,
  C_SHUTDOWN = 255,
};

// Cross-core queues (power-of-2 element counts)
CrossCoreFIFO<uint, 512> bg2fg;
CrossCoreFIFO<uint, 2048> fg2bg;
CrossCoreFIFO<byte, 4096> fg2bg_chars;  // 4096-byte dedicated console TX FIFO

FORCE_INLINE void IN_RAM Say(byte c) {
  (void)fg2bg_chars.push(c);
}
#define SAY(c) Say((byte)(c))
#define PUSH_TO_BG(cmd, addr, data) \
  ((void)fg2bg.push(((uint)(cmd) << 24) | (((uint)(addr) & 0xFFFFu) << 8) | ((uint)(data) & 0xFFu)))

extern volatile uint nmi_fuse;
static constexpr uint kFloppyNmiHoldCycles = 6u;
static constexpr uint kFloppyReadNmiDelayCycles = 11u;
#define ASSERT_NMI() do { gpio_set_dir(G_NMI, GPIO_OUT); nmi_fuse = kFloppyNmiHoldCycles; } while (0)
#define SCHEDULE_FLOPPY_READ_NMI() do { nmi_fuse = kFloppyNmiHoldCycles + kFloppyReadNmiDelayCycles; } while (0)

// Reboot persistence (`boot_mode`)
#define BOOT_MODE_CHECKER 0x5A3C96E1u
uint32_t __uninitialized_ram(boot_mode);
uint32_t __uninitialized_ram(boot_mode_check);

volatile bool startup_e_clock_detected = false;
volatile bool coco_running = false;
volatile bool spoon_has_work = false;
volatile bool g_passive_boot = false;

// Core + VFS + Console + Tcl libraries (order: vfs_rpc -> console -> tcl_io -> vfs -> gspoon fwd -> littlefs)
#include "config.h"
#include "rtc.h"
#include "restart.h"
#include "flash-label.h"
#include "cobs_tx.h"
#include "abort.h"
#include "heap.h"
#include "oom_abort.h"
#include "pcb.h"
#include "usb_pipeline.h"
#include "circbuf.h"
CircBuf<unsigned char, 1024> usb_raw_buf;
CircBuf<std::string*, 64> usb_packet_buf;
UsbReceiver usb_receiver(usb_raw_buf);
CobsDecoder<1024, 64> cobs_decoder(usb_raw_buf, usb_packet_buf);
#include "coro.h"
#include "vfs_rpc.h"

#ifndef T_RPC
#define T_RPC 180
#endif
#ifndef T_PICO_RPC
#define T_PICO_RPC 181
#endif
#ifndef T_WALLTIME
#define T_WALLTIME 182
#endif
#ifndef P_FOGGYNET
#define P_FOGGYNET 184
#endif
#ifndef P_BONOBO_MCP
#define P_BONOBO_MCP 150
#endif
#ifndef T_JOYSTICK
#define T_JOYSTICK 190
#endif

#include "bug.h"
#include "console.h"
#include "keyboard_injector.h"
#include "tcl_io.h"
extern "C" {
#include "lfs-centipede.h"
}
#include "vfs.h"

namespace gspoon {
extern Coro* g_spoon_coro;
Coro* g_spoon_coro = nullptr;
void SleepMillis(Coro* c, uint64_t ms);
}  // namespace gspoon

#include "littlefs.h"

static bool g_term_acia_arrow_keys = false;

// Physical 256 KB RAM + 16-byte vector RAM + I/O dispatch tables
byte ram[256 * 1024];
byte vector_ram[16];
bool is_an_os9 = false;
CircBuf<byte, 256> term_input;

using IOReader = byte (*)(uint addr);
using IOWriter = void (*)(uint addr, byte data);
IOReader IOReaders[256];
IOWriter IOWriters[256];

byte IN_RAM vector_ram_reader(uint a) { return vector_ram[a & 15u]; }

volatile byte sim_status_reg = 0;
volatile byte sim_control_reg = 0;

// Floppy disk emulation (`floppy.h`)
#include "floppy.h"

struct CentipedeFloppyTraits {
  static void Fatal(const char* s, int x) {
    cobs_printf("FATAL(%s, %d)\n", s, x);
    centipede_abort(s);
  }
};
using FloppyImpl = DoFloppy<CentipedeFloppyTraits>;

// PicoRPC + Tcl commands
#include "pico_rpc.h"
#include "tcl_commands.h"

// Memory & Device Subsystems (`firmware/lib/mem/` and `firmware/lib/devices/`)
#include "deep_mmu.h"
#include "gep9_mmu.h"
#include "io_install.h"
#include "tether_drum_usb.h"
#include "audio_sn76489.h"
#include "becker.h"
#include "rtc_port.h"
#include "orchestra90.h"
#include "info_port.h"
#include "emudsk.h"
#include "acia_term.h"
#include "gime.h"
#include "clock_stop.h"
#include "gep9_io.h"
#include "rp2350b_diag.h"
#include "enhancements.h"

// ROM flash images + Shared & Gerbil Engines
#include "disk11_rom.h"
#include "coco3_rom.h"
#include "flat65280.h"
#include "deep65280.h"
#include "gep9.h"
static void ResetCycleStreamForNewSession();
static std::atomic<bool> g_coco3_ready_for_standby{false};
static void centipede_start_coco3_standby();
static void centipede_stop_coco3_standby();

#include "gerbil_guts.h"
#include "centipede_targets.h"
#include "ports_cmd.h"
#include "gspoon.h"

// Cycle compression & 6809 instruction boundary tracker (Core 0 background)
#include "compress.h"
#include "cpu_tracker.h"

static cputracker::CpuTracker g_cpu_tracker;
static constexpr uint kCompressionThreshold = 60;
static uint32_t g_cycle_buffer[kCompressionThreshold + 4];
static uint8_t g_compression_buffer[4 * (kCompressionThreshold + 4) + 16];
static uint g_cycle_buf_count = 0;
static uint8_t g_pkt_write_counter_lsb = 0;
static bool g_compress_needs_reset = true;
static bool g_was_usb_tether_ok = false;

static void ResetCycleStreamForNewSession() {
  g_cycle_buf_count = 0;
  g_pkt_write_counter_lsb = 0;
  g_compress_needs_reset = true;
  if (g_launch_mode == LAUNCH_CENTISCOPE) {
    g_cpu_tracker.Reset();
  }
}

static bool IsRomPredicateForCompression(addr16 addr) {
  if (g_launch_mode == LAUNCH_CENTISCOPE) {
    // Passive CentiScope observes arbitrary CoCo 1/2/3 ROM/RAM without knowing ROM contents:
    // never omit dbus bytes from read cycles!
    return false;
  }
  if (!SamTyBit) {
    if (g_gime_rom_mode) {
      return 0x8000u <= addr && addr < 0xFE00u;
    }
    return (0x8000u <= addr && addr < 0xC000u) ||
           (g_disk11_rom_enabled && 0xC000u <= addr && addr < 0xE000u);
  }
  return false;
}

static void FlushCyclesWithCompression() {
  if (g_cycle_buf_count == 0) return;
  if (!usb_tether_ok()) {
    g_cycle_buf_count = 0;
    g_compress_needs_reset = true;
    return;
  }
  bool reset_now = g_compress_needs_reset;
  if (reset_now) {
    ResetCompressCycles();
    g_pkt_write_counter_lsb = 0;
    g_compress_needs_reset = false;
  }
  uint writes_in_pkt = 0;
  for (uint i = 0; i < g_cycle_buf_count; i++) {
    if ((g_cycle_buffer[i] >> 24) == FG2BG_WRITE) {
      writes_in_pkt++;
    }
  }
  g_compression_buffer[0] = C_COMPRESSED_CYCLES;
  g_compression_buffer[1] = (uint8_t)((g_cycle_buf_count & 0x7Fu) | (reset_now ? 0x80u : 0x00u));
  g_compression_buffer[2] = g_pkt_write_counter_lsb;
  g_compression_buffer[3] = (uint8_t)(g_fg2bg_push_fail & 0xFFu);
  uint n = CompressCycles(g_compression_buffer + 4, g_cycle_buffer, g_cycle_buf_count,
                          IsRomPredicateForCompression);
  CobsEncodeAndTransmit(g_compression_buffer, n + 4, putchar_raw);
  g_pkt_write_counter_lsb = (uint8_t)(g_pkt_write_counter_lsb + writes_in_pkt);
  g_cycle_buf_count = 0;
}

static void InsertCycleWithCompression(uint32_t chore) {
  g_cycle_buffer[g_cycle_buf_count++] = chore;
  if (g_cycle_buf_count >= kCompressionThreshold) {
    FlushCyclesWithCompression();
  }
}

// Product-specific PicoRPC handler (`get-status`, `get-cycles`, `get-video-state`)
static bool centipede_rpc_hook(const pcb::RpcRequest& req, pcb::RpcResponse& resp) {
  if (drum_handle_get_guest_ram(req, resp)) {
    return true;
  }
  if (req.method == "get-video-state") {
    FlushCyclesWithCompression();
    g_compress_needs_reset = true;
    resp.status = 0;
    resp.data.resize(54);
    uint8_t flags = 0;
    if (g_gime_rom_mode) flags |= 0x01u;
    if (SamTyBit) flags |= 0x02u;
    if (SamP1Bit) flags |= 0x04u;
    if (g_gerbil_loop_fn == gerbil_gime_foreground || g_launch_mode == LAUNCH_HOST_COCO3) flags |= 0x08u;
    if (g_deep_mmu_mask >= 0x1Fu) flags |= 0x10u;
    if (coco_running) flags |= 0x20u;
    if (g_gerbil_loop_fn == gerbil_io_foreground || g_gerbil_loop_fn == gerbil_fdc_foreground) flags |= 0x40u;
    uint16_t sam = g_sam_bits;
    resp.data[0] = (char)flags;
    resp.data[1] = (char)g_pia1_ff22;
    resp.data[2] = (char)g_pia1_crb;
    resp.data[3] = (char)(sam & 0xFFu);
    resp.data[4] = (char)((sam >> 8) & 0xFFu);
    resp.data[5] = (char)g_deep_mmu_mask;
    resp.data[6] = (char)g_gime_init0;
    resp.data[7] = (char)g_gime_init1;
    resp.data[8] = (char)g_gime_irqenr;
    resp.data[9] = (char)g_gime_firqenr;
    for (int i = 4; i < 16; i++) {
      resp.data[6 + i] = (char)g_gime_regs[i];
    }
    for (int s = 0; s < 8; s++) {
      resp.data[22 + s] = (char)deep65280_mmu[0][s];
      resp.data[30 + s] = (char)deep65280_mmu[1][s];
    }
    for (int i = 0; i < 16; i++) {
      resp.data[38 + i] = (char)g_gime_palette[i];
    }
    return true;
  }
  if (req.method == "get-status") {
    resp.status = 0;
    uint e_hi = 0, e_lo = 0, e_trans = 0;
    bool last_e = gpio_get(G_E);
    for (uint i = 0; i < 2000; i++) {
      bool cur_e = gpio_get(G_E);
      if (cur_e) e_hi++;
      else       e_lo++;
      if (cur_e != last_e) {
        e_trans++;
        last_e = cur_e;
      }
    }
    char buf[288];
    snprintf(buf, sizeof(buf),
             "halt=%d rst=%d e_trans=%u e_hi=%u e_lo=%u f2b_sz=%u active=%d pc=%u/%u cy_idx=%u frozen=%d mmu0=%02x base0=%05x Ty=%d P1=%d init0=%02x fast=%d rst_pc=%04x",
             gpio_get(G_HALT), gpio_get(G_RESET), e_trans, e_hi, e_lo,
             (unsigned)fg2bg.size(),
             keyboard_injector::active ? 1 : 0,
             (unsigned)keyboard_injector::script_pc,
             (unsigned)keyboard_injector::script_len,
             (unsigned)g_cycle_history_idx,
             g_freeze_cycles ? 1 : 0,
             (unsigned)deep65280_mmu[0][0],
             (unsigned)task_mmu_base[0],
             SamTyBit ? 1 : 0,
             SamP1Bit ? 1 : 0,
             (unsigned)g_coco3_init0,
             g_fdc_fast_speed ? 1 : 0,
             (unsigned)g_detected_reset_pc);
    resp.message = buf;
    return true;
  }
  if (req.method == "get-cycles") {
    resp.status = 0;
    uint8_t cur = g_cycle_history_idx;
    resp.data.resize(256 * 4);
    for (uint i = 0; i < 256; i++) {
      uint8_t slot = (uint8_t)((cur + i) & 0xFFu);
      resp.data[i * 4 + 0] = (char)(g_cycle_history[slot].abus >> 8);
      resp.data[i * 4 + 1] = (char)(g_cycle_history[slot].abus & 0xFFu);
      resp.data[i * 4 + 2] = (char)g_cycle_history[slot].dbus;
      resp.data[i * 4 + 3] = (char)g_cycle_history[slot].flags;
    }
    if (req.flags & 1) {
      g_freeze_cycles = false;
    }
    return true;
  }
  return false;
}

// ═══════════════════════════════════════════════════════════════════
// Core 0 Background Scheduler & Coroutines
// ═══════════════════════════════════════════════════════════════════

static inline void putbyte(byte x) {
  unsigned char pkt[2] = {C_PUTCHAR, x};
  CobsEncodeAndTransmit(pkt, 2, putchar_raw);
}

static inline void drain_chars() {
  if (!usb_tether_ok()) {
    byte discard;
    while (fg2bg_chars.pop(discard)) {}
    return;
  }
  byte c;
  while (fg2bg_chars.pop(c)) {
    putbyte(c);
  }
}

// Poll USB packets for terminal input once `coco_running` is true (OS consoles + keyboard injector).
static inline void PollRuntimeUsbInput() {
  if (!coco_running || !usb_tether_ok()) return;
  while (true) {
    std::string* pkt = usb_packet_buf.Yoink([](std::string* s) {
      return s && s->length() > 0 &&
             (unsigned char)(*s)[0] != T_RPC &&
             (unsigned char)(*s)[0] != T_PICO_RPC &&
             (unsigned char)(*s)[0] != T_DISK_READ &&
             (unsigned char)(*s)[0] != T_WALLTIME &&
             (unsigned char)(*s)[0] != P_FOGGYNET &&
             (unsigned char)(*s)[0] != P_TETHER_DRUM &&
             (unsigned char)(*s)[0] != P_BONOBO_MCP;
    });
    if (!pkt) break;
    byte cmd = (byte)(*pkt)[0];
    if (cmd == T_JOYSTICK) {
      delete pkt;
      continue;
    }
    if (cmd == T_HELLO) {
      // Discard tether's 3-byte startup handshake {T_HELLO=178, 129, 0} so 129/0
      // are never misread as keystrokes on /Term or the CoCo keyboard injector,
      // and reset the stateful cycle compressor for the newly attached tether session.
      ResetCycleStreamForNewSession();
      delete pkt;
      continue;
    }
    if (g_rx_poll_fn) {
      if ((cmd == C_PUTCHAR || cmd == 193) && pkt->size() >= 2) {
        byte c = (byte)(*pkt)[1];
        if (c == 10) c = 13;
        term_input.Put(c);
      } else if (cmd >= 1 && cmd <= 127) {
        for (size_t i = 0; i < pkt->length(); i++) {
          byte ch = (byte)(*pkt)[i];
          if (ch == 10) ch = 13;
          if (ch >= 1 && ch <= 127) term_input.Put(ch);
        }
      } else if (g_term_acia_arrow_keys && cmd >= 128 && cmd <= 159 && pkt->size() == 1) {
        term_input.Put(cmd);
      }
    } else {
      // BASIC / CoCo keyboard mode: feed incoming tether keystrokes into the PIA keyboard injector!
      if ((cmd == C_PUTCHAR || cmd == 193) && pkt->size() >= 2) {
        keyboard_injector::queue_char((*pkt)[1]);
      } else if (cmd >= 1 && cmd <= 131) {
        for (size_t i = 0; i < pkt->length(); i++) {
          keyboard_injector::queue_char((*pkt)[i]);
        }
      }
    }
    delete pkt;
  }
  if (g_rx_poll_fn) {
    g_rx_poll_fn();
  }
}

static volatile bool floppy_has_work = false;
static volatile uint floppy_pending_chore = 0;

static uint8_t drain_stack[4096]   __attribute__((aligned(8)));
static uint8_t floppy_stack[6144]  __attribute__((aligned(8)));
static uint8_t spoon_stack[16384]  __attribute__((aligned(8)));

static void drain_task(Coro& self) {
  uint idle_polls = 0;
  while (true) {
    bool usb_ok = usb_tether_ok();
    if (usb_ok != g_was_usb_tether_ok) {
      g_was_usb_tether_ok = usb_ok;
      if (usb_ok) {
        ResetCycleStreamForNewSession();
      }
    }

    uint popped = 0;
    while (popped < 64) {
      uint chore = 0;
      if (!fg2bg.pop(chore)) {
        break;
      }
      popped++;
      idle_polls = 0;
      uint kind = chore >> 24;
      uint addr = (chore >> 8) & 0xFFFFu;
      byte data = (byte)(chore & 0xFFu);

      if (kind == FG2BG_WRITE) {
        if (usb_ok) {
          g_cpu_tracker.ProcessCycle(cputracker::CycleType::WRITE, (uint16_t)addr, data);
          InsertCycleWithCompression(chore);
        }
        continue;
      }
      if (kind == FG2BG_READ) {
        if (usb_ok) {
          bool is_fic = g_cpu_tracker.ProcessCycle(cputracker::CycleType::READ, (uint16_t)addr, data);
          uint32_t tracked = is_fic ? (((uint32_t)FG0BG_FIC << 24) | (chore & 0x00FFFFFFu)) : chore;
          InsertCycleWithCompression(tracked);
        }
        continue;
      }

      switch (kind) {
        case FG2BG_PUTCHAR:
          if (usb_ok) putbyte(data);
          break;

        case FG2BG_FLOPPY_LATCH:
          FloppyImpl::BackgroundFifoFloppyLatch(data);
          break;

        case FG2BG_FLOPPY_COMMAND:
        case FG2BG_W_256:
        case FG2BG_FUZIX_SD_READ:
        case FG2BG_FUZIX_SD_WRITE:
        case FG2BG_EMUDSK:
        case FG2BG_DRUM_SYNC:
        case FG2BG_SDC_CMD:
        case FG2BG_SDC_WRITE:
          if (g_cycle_buf_count > 0 && usb_ok) {
            FlushCyclesWithCompression();
          }
          while (floppy_has_work) {
            coro_yield(&self);
          }
          floppy_pending_chore = chore;
          floppy_has_work = true;
          break;

        case FG2BG_GEP9_DISK: {
          Coro* saved = rpc::g_vfs_coro;
          rpc::g_vfs_coro = &self;
          uint8_t drv = g_gep9_disk_req.drive;
          if (drv > 3 || !g_drive_nodes[drv]) {
            g_gep9_disk_req.status.store(2, std::memory_order_release);
          } else {
            auto node = g_drive_nodes[drv];
            lfs_soff_t off = (lfs_soff_t)g_gep9_disk_req.sector * 256;
            if (node->seek(off, LFS_SEEK_SET, &self) != off) {
              g_gep9_disk_req.status.store(3, std::memory_order_release);
            } else {
              uint8_t task = g_gep9_disk_req.mem_task;
              uint32_t maddr24 = g_gep9_disk_req.mem_addr24;
              byte sec_buf[256];
              if (g_gep9_disk_req.command == 1) {
                if (node->read(sec_buf, 256) == 256) {
                  for (uint32_t i = 0; i < 256; i++) *gep9_mmu.TranslateWrite24(task, maddr24 + i) = sec_buf[i];
                  g_gep9_disk_req.status.store(1, std::memory_order_release);
                } else {
                  g_gep9_disk_req.status.store(4, std::memory_order_release);
                }
              } else if (g_gep9_disk_req.command == 2) {
                for (uint32_t i = 0; i < 256; i++) sec_buf[i] = *gep9_mmu.TranslateRead24(task, maddr24 + i);
                g_gep9_disk_req.status.store(node->write(sec_buf, 256) == 256 ? 1 : 4, std::memory_order_release);
              } else {
                g_gep9_disk_req.status.store(4, std::memory_order_release);
              }
            }
          }
          rpc::g_vfs_coro = saved;
          break;
        }

        case FG2BG_SPOON_ON_RESET:
          spoon_has_work = true;
          break;

        case FG2BG_START_KEYBOARD_INJECTOR:
          keyboard_injector::start_if_queued();
          break;

        case FG2BG_HOST_DETECTED: {
          const char* detected = (addr == 0x8C1Bu) ? "coco3" : (addr == 0xA027u) ? "coco2" : "unknown";
          const char* configured = g_port_settings.Host(kBoardHost);
          cobs_printf("\n[host-detect: reset PC=$%04x -> %s (configured: on %s)]\n",
                      (unsigned)addr, detected, configured);
          if (strcmp(detected, "unknown") != 0 && strcmp(detected, configured) != 0) {
            cobs_printf("[host-detect: WARNING: hardware is %s, but target was configured \"on %s\"!]\n",
                        detected, configured);
          }
          break;
        }

        case FG2BG_HOST_RESET:
          cobs_printf("\n[CoCo RESET detected -> restarting Centipede]\n");
          stdio_flush();
          sleep_ms(20);
          rp2350_reset_standard();
          break;

        default:
          break;
      }
      // Yield right away after any non-cycle chore so floppy/spoon/VFS tasks run immediately.
      break;
    }

    if (popped == 0) {
#if USE_TETHER_DRUM
      if (unlikely(!floppy_has_work && g_drum_req_sent &&
                   g_drum_sync_status.load(std::memory_order_acquire) < 0)) {
        floppy_pending_chore = ((uint)FG2BG_DRUM_SYNC << 24);
        floppy_has_work = true;
      }
#endif
      if (unlikely(!floppy_has_work &&
                   g_emudsk_req.status.load(std::memory_order_acquire) < 0)) {
        floppy_pending_chore = ((uint)FG2BG_EMUDSK << 24);
        floppy_has_work = true;
      }
      if (++idle_polls >= 16) {
        idle_polls = 0;
        if (g_cycle_buf_count > 0 && usb_ok) {
          FlushCyclesWithCompression();
        }
      }
    }
    coro_yield(&self);
  }
}

static void floppy_task(Coro& self) {
  while (true) {
    if (!floppy_has_work) {
      coro_yield(&self);
      continue;
    }
    uint chore = floppy_pending_chore;
    uint kind = chore >> 24;
    byte data = (byte)(chore & 0xFFu);

    switch (kind) {
      case FG2BG_FLOPPY_COMMAND:
        FloppyImpl::BackgroundFifoFloppyCommand(self, chore, data);
        break;
      case FG2BG_W_256:
        FloppyImpl::BackgroundFifoFloppyW256(self, data);
        break;
      case FG2BG_SDC_CMD:
        cocosdc::BackgroundCmd(self, data, floppy_track, floppy_sector, floppy_data);
        break;
      case FG2BG_SDC_WRITE:
        cocosdc::BackgroundWrite(self, data);
        break;
      case FG2BG_FUZIX_SD_READ: {
        Coro* saved = rpc::g_vfs_coro;
        rpc::g_vfs_coro = &self;
        uint32_t lba = chore & 0x00FFFFFFu;
        if (!g_fuzix_disk_opened && vfs_file_open(&g_fuzix_disk_file, "/pc/disk2.img", LFS_O_RDWR) >= 0) {
          g_fuzix_disk_opened = true;
        }
        if (g_fuzix_disk_opened) {
          vfs_file_seek(&g_fuzix_disk_file, (lfs_soff_t)lba * 512, LFS_SEEK_SET, &self);
          vfs_file_read(&g_fuzix_disk_file, fuzix_sd_buf, 512);
        }
        __dmb();
        fuzix_sd_ctl = 0xE0u;
        rpc::g_vfs_coro = saved;
        break;
      }
      case FG2BG_FUZIX_SD_WRITE: {
        Coro* saved = rpc::g_vfs_coro;
        rpc::g_vfs_coro = &self;
        uint32_t lba = chore & 0x00FFFFFFu;
        if (!g_fuzix_disk_opened && vfs_file_open(&g_fuzix_disk_file, "/pc/disk2.img", LFS_O_RDWR) >= 0) {
          g_fuzix_disk_opened = true;
        }
        if (g_fuzix_disk_opened) {
          vfs_file_seek(&g_fuzix_disk_file, (lfs_soff_t)lba * 512, LFS_SEEK_SET, &self);
          vfs_file_write(&g_fuzix_disk_file, fuzix_sd_buf, 512);
        }
        __dmb();
        fuzix_sd_ctl = 0x80u;
        rpc::g_vfs_coro = saved;
        break;
      }
      case FG2BG_EMUDSK:
        emudsk_service_bg(&self);
        break;
      case FG2BG_DRUM_SYNC:
        drum_service_bg(&self);
        break;
      default:
        break;
    }
    floppy_has_work = false;
  }
}

static void spoon_task(Coro& self) {
  while (true) {
    if (!spoon_has_work) {
      coro_yield(&self);
      continue;
    }
    if (!g_passive_boot) {
      GerbilReleaseHalt();
    }
    gspoon::BackgroundSpoonFeeder(&self);
    spoon_has_work = false;
  }
}

static bool timer_60hz_callback(struct repeating_timer*) {
  if (g_timer_60hz_fn) {
    g_timer_60hz_fn();
  }
  return true;
}

static void centipede_core0_background() {
  struct repeating_timer timer60;
  add_repeating_timer_us(-16667, timer_60hz_callback, nullptr, &timer60);

  Coro drain, floppy, spoon;
  coro_create(&drain, drain_task, drain_stack, sizeof(drain_stack));
  coro_create(&floppy, floppy_task, floppy_stack, sizeof(floppy_stack));
  coro_create(&spoon, spoon_task, spoon_stack, sizeof(spoon_stack));

  cobs_printf("Centipede v5: background coroutines initialized.\n");

  uint64_t last_tick_20ms = 0;
  while (true) {
    drain_chars();
    coro_resume(&drain);
    if (PumpUsbCobsHasWork()) PumpUsbCobs();

    drain_chars();
    coro_resume(&floppy);
    if (PumpUsbCobsHasWork()) PumpUsbCobs();

    drain_chars();
    coro_resume(&spoon);
    if (PumpUsbCobsHasWork()) PumpUsbCobs();

    PollRuntimeUsbInput();
    Phase2PollEnhancements();

    uint64_t cur_tick = get_system_ticks_20ms();
    if (cur_tick != last_tick_20ms) {
      last_tick_20ms = cur_tick;
      keyboard_injector::tick();
    }
  }
}

// ═══════════════════════════════════════════════════════════════════
// Core 1 Foreground Entry (strictly IN_RAM, zero flash calls!)
// ═══════════════════════════════════════════════════════════════════

static FORCE_INLINE bool detect_e_clock_sram() {
  uint transitions = 0;
  bool last_e = (sio_hw->gpio_in & (1u << G_E)) != 0;
  for (uint i = 0; i < 100000; i++) {
    bool cur_e = (sio_hw->gpio_in & (1u << G_E)) != 0;
    if (cur_e != last_e) {
      transitions++;
      last_e = cur_e;
      if (transitions >= 16) {
        startup_e_clock_detected = true;
        return true;
      }
    }
  }
  return false;
}

// Passively release HALT#/RESET# and observe the 6809E's first ROM fetch after $FFFE
// directly on A0..A15 (100% passive: PIO0 SM0 disabled, SLENB# and D0..D7 stay inputs).
// Returns the 16-bit reset target PC ($8C1B = CoCo 3, $A027 = CoCo 1/2, $B3B4 = Dragon),
// or 0 if timed out (CoCo off or RESET# held low).
static uint16_t IN_RAM probe_reset_vector_sram(uint max_cycles) {
  pio_sm_set_enabled(pio0, 0, false);
  gpio_set_dir(G_HALT, GPIO_IN);
  for (volatile uint i = 0; i < 10000; i++) {}
  gpio_set_dir(G_RESET, GPIO_IN);

  bool saw_fffe = false;
  uint16_t detected_pc = 0;
  for (uint cy = 0; cy < max_cycles; cy++) {
    uint spin = 0;
    while ((sio_hw->gpio_in & (1u << G_E)) == 0) {
      if (++spin > 2000u) goto done;
    }
    spin = 0;
    while ((sio_hw->gpio_in & (1u << G_E)) != 0) {
      if (++spin > 2000u) goto done;
    }
    // Brief settle (~100 ns) into E high (EBAR low), then sample control + A0..A15.
    for (volatile uint d = 0; d < 8; d++) {}
    uint32_t lo = sio_hw->gpio_in;
    if ((lo & (1u << G_RESET)) == 0) {
      saw_fffe = false;
      continue;
    }
    if ((lo & (1u << G_RW)) != 0) {
      uint16_t abus = (uint16_t)(sio_hw->gpio_hi_in & 0xFFFFu);
      if (abus == 0xFFFEu) {
        saw_fffe = true;
      } else if (saw_fffe && abus >= 0x8000u && abus < 0xFF00u) {
        detected_pc = abus;
        break;
      }
    }
  }

done:
  // Re-assert HALT# and RESET# low immediately so the CoCo stays cleanly halted
  // until either gspoon (CoCo 2) or `bye` (CoCo 3 / passive) starts.
  gpio_put(G_HALT, 0);  gpio_set_dir(G_HALT, GPIO_OUT);
  gpio_put(G_RESET, 0); gpio_set_dir(G_RESET, GPIO_OUT);
  return detected_pc;
}

static std::atomic<bool> g_standby_active{false};
static std::atomic<bool> g_standby_stop_req{false};

// Encode ASCII character into 6-bit MC6847 VDG screen byte.
// inverted=false -> bit6=1 (dark ink on bright bar, e.g. blue on white header)
// inverted=true  -> bit6=0 (bright ink on dark bg, e.g. white on midnight blue)
static byte coco3_standby_vdg_char(char c, bool inverted) {
  if (c >= 'a' && c <= 'z') c = (char)(c - 'a' + 'A');
  byte code = 0x20u;
  if (c >= '@' && c <= '_') {
    code = (byte)(c - '@');
  } else if (c >= ' ' && c <= '?') {
    code = (byte)c;
  }
  return inverted ? code : (byte)(code | 0x40u);
}

static void coco3_standby_put_row(byte* scr, int row, const char* text, bool inverted) {
  if (row < 0 || row >= 16) return;
  byte* dst = scr + row * 32;
  int len = (int)strlen(text);
  if (len > 32) len = 32;
  for (int i = 0; i < len; i++) {
    dst[i] = coco3_standby_vdg_char(text[i], inverted);
  }
}

static const char* coco3_standby_label_value(const char* key) {
  if (FlashLabel::Label[0] != 'p' || FlashLabel::Label[1] != '\0' ||
      FlashLabel::Label[2] != '1' || FlashLabel::Label[3] != '\0') {
    return nullptr;
  }
  const char* p = FlashLabel::Label;
  while (*p) {
    const char* q = p + strlen(p) + 1;
    if (strcmp(p, key) == 0 && *q) return q;
    p = q + strlen(q) + 1;
  }
  return nullptr;
}

// Build a 768-byte CoCo 3 Phase 1 standby ROM at $C000..$C2FF inside `sram_disk11_rom`
// (unused during Phase 1). Initializes GIME RGB palette, SAM ($0400), and PIA1, displays
// a blue-and-white Centipede 32z standby banner, and animates a cyan heartbeat spinner.
static void prepare_coco3_standby_rom() {
  // 59-byte lwasm-verified 6809 routine at $C000..$C03A (table at $C040, screen at $C100..$C2FF).
  static const byte kStandbyCode[59] = {
      0x1A, 0x50, 0x8E, 0xC0, 0x40, 0x10, 0xAE, 0x81, 0x27, 0x06, 0xA6, 0x80,
      0xA7, 0xA4, 0x20, 0xF5, 0x8E, 0xC1, 0x00, 0x10, 0x8E, 0x04, 0x00, 0xEC,
      0x81, 0xED, 0xA1, 0x8C, 0xC3, 0x00, 0x26, 0xF7, 0x8E, 0xC0, 0x37, 0xA6,
      0x80, 0xB7, 0x05, 0xFE, 0x10, 0x8E, 0x90, 0x00, 0x31, 0x3F, 0x26, 0xFC,
      0x8C, 0xC0, 0x3B, 0x26, 0xEE, 0x20, 0xE9, 0xD8, 0xD4, 0xD1, 0xD2,
  };
  struct RegWrite { uint16_t addr; byte val; };
  static const RegWrite kInitRegs[] = {
      // Task 0 MMU ($38..$3F) before enabling MMU in $FF90 (works on 128K & 512K CoCo 3)
      {0xFFA0, 0x38}, {0xFFA1, 0x39}, {0xFFA2, 0x3A}, {0xFFA3, 0x3B},
      {0xFFA4, 0x3C}, {0xFFA5, 0x3D}, {0xFFA6, 0x3E}, {0xFFA7, 0x3F},
      // GIME INIT1/IRQ/Video + midnight-blue RGB border ($01)
      {0xFF91, 0x00}, {0xFF92, 0x00}, {0xFF93, 0x00},
      {0xFF98, 0x00}, {0xFF99, 0x00}, {0xFF9A, 0x01},
      {0xFF9B, 0x00}, {0xFF9C, 0x00}, {0xFF9D, 0xE0}, {0xFF9E, 0x00}, {0xFF9F, 0x00},
      // GIME INIT0: COCO=1 (compat VDG), MMU=1, MC3=1, SCS=1, ROM=00 (external $C000)
      {0xFF90, 0xCC},
      // GIME 6-bit RGB palette: SG4 colors ($FFB0..$FFB7) + VDG dark=$01 blue, bright=$3F white
      {0xFFB0, 0x12}, {0xFFB1, 0x36}, {0xFFB2, 0x09}, {0xFFB3, 0x24},
      {0xFFB4, 0x3F}, {0xFFB5, 0x1B}, {0xFFB6, 0x2D}, {0xFFB7, 0x26},
      {0xFFBC, 0x01}, {0xFFBD, 0x3F}, {0xFFBE, 0x01}, {0xFFBF, 0x3F},
      // SAM: V=0 (32x16 alpha), F=2 ($0400), P1=0, R=0 (0.895 MHz), M=0, TY=0 (ROM)
      {0xFFC0, 0x00}, {0xFFC2, 0x00}, {0xFFC4, 0x00},
      {0xFFC6, 0x00}, {0xFFC9, 0x00}, {0xFFCA, 0x00}, {0xFFCC, 0x00},
      {0xFFCE, 0x00}, {0xFFD0, 0x00}, {0xFFD2, 0x00},
      {0xFFD4, 0x00}, {0xFFD6, 0x00}, {0xFFD8, 0x00},
      {0xFFDA, 0x00}, {0xFFDC, 0x00}, {0xFFDE, 0x00},
      // PIA1: DDRB=$F8, ORB=$00 (32x16 alpha, CSS=0 -> palette 12 & 13)
      {0xFF23, 0x00}, {0xFF22, 0xF8}, {0xFF23, 0x04}, {0xFF22, 0x00},
  };

  memset(sram_disk11_rom, 0x12, 0x300u);
  memcpy(sram_disk11_rom, kStandbyCode, sizeof(kStandbyCode));
  uint off = 0x40u;
  for (const RegWrite& rw : kInitRegs) {
    sram_disk11_rom[off++] = (byte)(rw.addr >> 8);
    sram_disk11_rom[off++] = (byte)(rw.addr & 0xFFu);
    sram_disk11_rom[off++] = rw.val;
  }
  sram_disk11_rom[off++] = 0x00;
  sram_disk11_rom[off++] = 0x00;

  byte* scr = sram_disk11_rom + 0x100u;
  // Body = midnight blue (inverted space $20); header rows 0..2 = crisp white bar ($60).
  memset(scr, 0x20, 512);
  memset(scr, 0x60, 96);
  coco3_standby_put_row(scr, 1, "  COPICO CENTIPEDE 32Z  (V5)    ", false);

  const char* id = coco3_standby_label_value("id");
  if (!id) id = coco3_standby_label_value("name");
  char id_line[36];
  snprintf(id_line, sizeof(id_line), "  BOARD:  %s", id ? id : "UNLABELED");

  coco3_standby_put_row(scr, 4, "  HOST:   COCO 3 ($8C1B)", true);
  coco3_standby_put_row(scr, 6, id_line, true);
  coco3_standby_put_row(scr, 8, "  STATUS: STANDBY / USB TCL>", true);
  coco3_standby_put_row(scr, 11, "  READY FOR TETHER OR .PAK", true);
  coco3_standby_put_row(scr, 13, "  RUN ./TETHER.SH ON HOST PC", true);
  coco3_standby_put_row(scr, 15, "  STANDBY HEARTBEAT:", true);
}

static void centipede_start_coco3_standby() {
  if (g_standby_active.load(std::memory_order_acquire)) return;
  prepare_coco3_standby_rom();
  pio_sm_set_enabled(pio0, 0, false);
  pio_clear_instruction_memory(pio0);
  pio_add_program_at_offset(pio0, &gerbil_fdc_program, 0);
  gerbil_fdc_program_init(pio0, 0, 0);
  g_standby_stop_req.store(false, std::memory_order_relaxed);
  g_standby_active.store(true, std::memory_order_release);
  (void)bg2fg.push((uint)BG2FG_START_COCO3_STANDBY << 24);
}

static void centipede_stop_coco3_standby() {
  if (!g_standby_active.load(std::memory_order_acquire)) return;
  g_standby_stop_req.store(true, std::memory_order_release);
  while (g_standby_active.load(std::memory_order_acquire)) {
    tight_loop_contents();
  }
  g_standby_stop_req.store(false, std::memory_order_relaxed);
  // Restore default `gerbil_program` so Core 0 launch/diag paths see the normal initial PIO state.
  pio_sm_set_enabled(pio0, 0, false);
  pio_clear_instruction_memory(pio0);
  pio_add_program_at_offset(pio0, &gerbil_program, 0);
  gerbil_program_init(pio0, 0, 0);
  pio_sm_set_enabled(pio0, 0, false);
}

// Core 1 IN_RAM standby loop for real CoCo 3 during Phase 1 TCL>:
// Uses gerbil_fdc.pio to redirect $8C1E ($0A->$08) into our 768-byte standby ROM at $C000..$C2FF
// so the CoCo 3 RGB/Composite monitor immediately displays a live Centipede 32z standby screen.
static void IN_RAM run_coco3_standby_sram() {
  const PIO pio = pio0;
  constexpr uint sm = 0;

  pio_sm_set_enabled(pio, sm, false);
  pio_sm_clear_fifos(pio, sm);
  pio_sm_restart(pio, sm);
  pio_sm_exec(pio, sm, pio_encode_jmp(0));
  pio_sm_set_enabled(pio, sm, true);

  gpio_set_dir(G_HALT, GPIO_IN);
  for (volatile uint i = 0; i < 10000; i++) {}
  gpio_set_dir(G_RESET, GPIO_IN);

  bool armed = true;
  while (true) {
    while (pio_sm_is_rx_fifo_empty(pio, sm)) {
      if (unlikely(g_standby_stop_req.load(std::memory_order_acquire))) {
        goto stop_standby;
      }
    }
    const uint signals = gerbil_program_get_word(pio, sm);
    const bool reading = ((signals & (1u << G_RW)) != 0);
    const uint abus = (uint)(sio_hw->gpio_hi_in & 0xFFFFu);

    if (likely(reading)) {
      if (unlikely(armed && abus == 0x8C1Eu)) {
        gerbil_program_put_word(pio, sm, 0x308u);  // SLENB# low + $08 (16K int + 16K ext ROM)
      } else if (unlikely(abus >= 0xC000u && abus < 0xC300u)) {
        gerbil_program_put_word(pio, sm, 0x100u | (uint32_t)sram_disk11_rom[abus - 0xC000u]);
        if (unlikely(abus == 0xC000u)) armed = false;
      } else {
        gerbil_program_put_word(pio, sm, 0x000u);
      }
      if (unlikely((signals & (1u << G_RESET)) == 0)) {
        armed = true;
      }
      if (unlikely(g_standby_stop_req.load(std::memory_order_acquire))) {
        goto stop_standby;
      }
    } else {
      while (pio_sm_is_rx_fifo_empty(pio, sm)) {
        if (unlikely(g_standby_stop_req.load(std::memory_order_acquire))) {
          goto stop_standby;
        }
      }
      (void)gerbil_program_get_word(pio, sm);
    }
  }

stop_standby:
  gpio_put(G_HALT, 0);  gpio_set_dir(G_HALT, GPIO_OUT);
  gpio_put(G_RESET, 0); gpio_set_dir(G_RESET, GPIO_OUT);
  pio_sm_set_enabled(pio, sm, false);
  pio_sm_clear_fifos(pio, sm);
  pio_sm_restart(pio, sm);
  pio_sm_exec(pio, sm, pio_encode_mov(pio_pindirs, pio_null) | pio_encode_sideset(1, 0));
  g_standby_active.store(false, std::memory_order_release);
}

static const char* centipede_detected_host() {
  if (g_boot_detected_reset_pc == 0x8C1Bu) return "coco3";
  return "coco2";
}

void IN_RAM centipede_core1_entry() {
  save_and_disable_interrupts();

  bool passive_wait = g_passive_boot;
  bool has_e_clock = detect_e_clock_sram();
  bool hot_powered = false;
  if (!has_e_clock && !passive_wait) {
    // No CoCo E clock yet — start USB-only Tcl REPL on Core 0 and poll until CoCo powers on.
    spoon_has_work = true;
    while (!detect_e_clock_sram()) {
      for (volatile uint i = 0; i < 2500000; i++) {}
    }
    has_e_clock = true;
    hot_powered = true;
    // CoCo was powered on while Centipede was already running on USB power:
    // keep HALT#/RESET# low ~250 ms so the CoCo's 5V rail & RC reset circuit stabilize cleanly.
    for (volatile uint i = 0; i < 10000000; i++) {}
  }

  // Passive Phase 1 host auto-detect from the CoCo's own hardware reset vector ($FFFE/$FFFF):
  //   $8C1B -> real CoCo 3 (skip gspoon completely; never drive SLENB# or D0..D7)
  //   $A027 -> real CoCo 1/2
  //   $B3B4 -> Dragon 32/64
  if (has_e_clock) {
    uint16_t rst_pc = probe_reset_vector_sram(hot_powered ? 500000u : 250000u);
    if (rst_pc == 0 && hot_powered) {
      for (volatile uint i = 0; i < 6000000; i++) {}
      rst_pc = probe_reset_vector_sram(500000u);
    }
    g_boot_detected_reset_pc = rst_pc;
    g_detected_reset_pc = rst_pc;
    if (rst_pc == 0x8C1Bu) {
      g_passive_boot = true;
      passive_wait = true;
    }
  }

  if (!passive_wait) {
    // Hold RESET# low briefly (~2 ms) so CoCo 2 reset cap discharges cleanly, then start gspoon!
    for (volatile uint i = 0; i < 100000; i++) {}
    pio_sm_set_enabled(pio0, 0, false);
    pio_sm_clear_fifos(pio0, 0);
    pio_sm_restart(pio0, 0);
    pio_sm_exec(pio0, 0, pio_encode_jmp(0));
    pio_sm_set_enabled(pio0, 0, true);
    gpio_set_dir(G_RESET, GPIO_IN);
    gpio_set_dir(G_HALT, GPIO_IN);

    // CoCo E/Q clocks are running: try CoCo 2 PMODE4 spoonfeed console; if host (e.g. CoCo 1)
    // does not sync on JMP $7E7E within ~110 ms, fall back cleanly to passive USB TCL>!
    if (!gspoon::SpoonfeedConsoleOnReset()) {
      pio_sm_set_enabled(pio0, 0, false);
      pio_sm_clear_fifos(pio0, 0);
      pio_sm_restart(pio0, 0);
      // Release D0..D7 and SLENB# back to inputs (gerbil.pio `.side_set 1 pindirs`: side 0 = SLENB# input).
      pio_sm_exec(pio0, 0, pio_encode_mov(pio_pindirs, pio_null) | pio_encode_sideset(1, 0));
      gpio_put(G_HALT, 0);  gpio_set_dir(G_HALT, GPIO_OUT);
      gpio_put(G_RESET, 0); gpio_set_dir(G_RESET, GPIO_OUT);
      g_passive_boot = true;
      passive_wait = true;
    }
  }

  if (passive_wait) {
    // Passive boot (CoCo 3 auto-detected, centiscope/fdc pak, or gspoon fallback on CoCo 1):
    // never drive SLENB# or D0..D7. Keep CoCo in HALT+RESET while Core 0 runs USB TCL> / run.tcl,
    // then reset PIO SM 0 to PC=0 and release HALT# & RESET# right as the selected engine starts.
    if (g_boot_detected_reset_pc == 0x8C1Bu) {
      g_coco3_ready_for_standby.store(true, std::memory_order_release);
    }
    spoon_has_work = true;
    while (true) {
      uint z = 0;
      if (bg2fg.pop(z)) {
        uint cmd = z >> 24;
        if (cmd == BG2FG_EXIT_CONSOLE) {
          break;
        }
        if (cmd == BG2FG_START_COCO3_STANDBY) {
          run_coco3_standby_sram();
        }
      }
      tight_loop_contents();
    }
    pio_sm_set_enabled(pio0, 0, false);
    pio_sm_clear_fifos(pio0, 0);
    pio_sm_restart(pio0, 0);
    pio_sm_exec(pio0, 0, pio_encode_jmp(0));
    pio_sm_set_enabled(pio0, 0, true);
    gpio_set_dir(G_HALT, GPIO_IN);
    for (volatile uint i = 0; i < 10000; i++) {}
    gpio_set_dir(G_RESET, GPIO_IN);
  }

  if (g_launch_mode != LAUNCH_CENTISCOPE && g_launch_mode != LAUNCH_FDC) {
    PUSH_TO_BG(FG2BG_START_KEYBOARD_INJECTOR, 0, 0);
  }
  coco_running = true;

  // Tail-call the specialized IN_RAM Gerbil foreground engine selected by Core 0 at `bye`!
  GerbilLoopFn fn = g_gerbil_loop_fn;
  if (fn) {
    fn();
  } else {
    gerbil_sam64k_foreground();
  }
}

// ═══════════════════════════════════════════════════════════════════
// Hardware Pin Init, QMI Flash Timing, and `main()`
// ═══════════════════════════════════════════════════════════════════

static void __not_in_flash_func(safe_adjust_flash_speed)() {
  uint32_t ints = save_and_disable_interrupts();
  constexpr uint32_t clkdiv = 4;   // 250 MHz / 4 = 62.5 MHz QSPI
  constexpr uint32_t rxdelay = 4;
  hw_write_masked(
      &qmi_hw->m[0].timing,
      ((clkdiv << QMI_M0_TIMING_CLKDIV_LSB) & QMI_M0_TIMING_CLKDIV_BITS) |
          ((rxdelay << QMI_M0_TIMING_RXDELAY_LSB) & QMI_M0_TIMING_RXDELAY_BITS),
      QMI_M0_TIMING_CLKDIV_BITS | QMI_M0_TIMING_RXDELAY_BITS);
  restore_interrupts(ints);
}

static void InitializeCentipedePins() {
  auto set_in = [](uint pin) {
    gpio_init(pin);
    gpio_set_dir(pin, GPIO_IN);
    gpio_set_pulls(pin, false, false);
  };
  auto set_od = [](uint pin) {
    gpio_init(pin);
    gpio_put(pin, 0);
    gpio_set_dir(pin, GPIO_IN);
    // True Hi-Z open-drain on the 5V CoCo bus: RP2350 internal pull-ups (~50 kOhm to 3.3V)
    // pull weak 5V lines (like Mini-MPI RESET#) DOWN to 3.3V, below MC6809E V_IHR (4.0V).
    gpio_set_pulls(pin, false, false);
  };

  for (uint pin = 0; pin < 8; pin++) set_in(pin);       // D0..D7
  set_in(G_CTS);
  set_in(G_SCS);
  set_in(G_RW);
  set_in(G_E);
  set_in(G_Q);

  gpio_init(G_LED);
  gpio_set_dir(G_LED, GPIO_OUT);
  gpio_put(G_LED, 0);

  gpio_init(G_SND);
  gpio_set_dir(G_SND, GPIO_IN);

  set_od(G_CART);
  set_od(G_SLENB);
  set_od(G_HALT);
  set_od(G_NMI);
  set_od(G_RESET);

  for (uint pin = 32; pin < 48; pin++) set_in(pin);     // A0..A15
}

int main() {
  InitializeCentipedePins();
  FlashLabel::InitLabel();
  set_sys_clock_khz(MHz * 1000, true);
  stdio_usb_init();
  safe_adjust_flash_speed();

  BootRequest peek_req;
  g_passive_boot = boot_req_peek(&peek_req) && ((peek_req.flags & BOOT_REQ_FLAG_PASSIVE) != 0);

  // Hold CoCo HALT# and RESET# low across startup LED blink so 6809E + PIAs reset cleanly.
  gpio_put(G_HALT, 0);  gpio_set_dir(G_HALT, GPIO_OUT);
  gpio_put(G_RESET, 0); gpio_set_dir(G_RESET, GPIO_OUT);
  for (uint i = 0; i < 3; i++) {
    gpio_put(G_LED, 1);
    sleep_ms(120);
    gpio_put(G_LED, 0);
    sleep_ms(120);
  }
  // Keep HALT# and RESET# held low until Core 1 starts its passive reset-vector probe.
  FlashLabel::PrintLabel();
  init_lfs();
  start_20ms_timer();

  g_product_rpc_hook = centipede_rpc_hook;
  g_pre_bye_rpc_hook = centipede_prepare_launch_on_core0;
  g_detected_host_fn = centipede_detected_host;
  rp2350b_diag::g_pre_diag_hook = centipede_stop_coco3_standby;

  global_tcl_interp = Tcl_CreateInterp();
  register_tcl_commands(global_tcl_interp);
  register_ports_commands(global_tcl_interp);
  RegisterEnhancementTclCommands(global_tcl_interp);

  g_config.SetStandard();
  if (boot_mode_check == boot_mode + BOOT_MODE_CHECKER &&
      (boot_mode == 3 || boot_mode == 89 || boot_mode == 90)) {
    g_config.become_coco3 = true;
  }
  g_config.trace = TRACE_NONE;
  g_config.floppy_pc = false;
  set_floppy_names();

  g_cpu_tracker.Reset();
  g_cpu_tracker.SetMode(cputracker::TrackerMode::PREDICTING);
  g_cpu_tracker.EnableRegisterSnarfing(true);
  ResetCompressCycles();

  // Load Gerbil PIO program on pio0 sm0 (kept disabled until Core 1 finishes passive host probe).
  pio_clear_instruction_memory(pio0);
  pio_add_program_at_offset(pio0, &gerbil_program, 0);
  gerbil_program_init(pio0, 0, 0);
  pio_sm_set_enabled(pio0, 0, false);
  cobs_printf("#gerbil_program.length=%d\n", gerbil_program.length);

  multicore_launch_core1(centipede_core1_entry);
  centipede_core0_background();
  return 0;
}
