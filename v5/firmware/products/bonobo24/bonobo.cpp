// bonobo.cpp -- Copico-Bonobo v2.4 firmware for tfr9/v5 -- strick@yak.net
//
// SPDX-License-Identifier: MIT
//
// Uses bidirectional COBS + 1-byte one's-complement checksum over USB CDC ACM
// (shared with tfr9/v5/firmware/lib/core/{cobs.h,cobs_tx.h}), with COBS tags
// chosen to be collision-free with tfr9/v5/host/cmd/tether.

#include <hardware/clocks.h>
#include <hardware/pio.h>
#include <hardware/structs/systick.h>
#include <hardware/timer.h>
#include <pico/stdlib.h>
#include <pico/time.h>
#include <setjmp.h>
#include <stdio.h>

#define IN_RAM
#include "cobs.h"
#include "cobs_tx.h"

jmp_buf restart_jmp_buf;

// Bonobo 2.4 GPIO Pin Assignments
// outputs:
#define G_LED 25
#define G_CART 6  // only effective if SPOON=0
#define G_NMI 7   // only effective if SPOON=0

// data bus:
#define G_D_BEGIN 8
#define G_D_SIZE 8
#define G_D_LIMIT (G_D_BEGIN + G_D_SIZE)

// outputs:
#define G_DIR 16    // data bus direction. 0=toCoco 1=toPico
#define G_HALT 17   // only effective if SPOON=0
#define G_SLENB 18  // only effective if SPOON=0
#define G_SPOON 19  // 0=drives CART, NMI, HALT, and SLENB to coco

// inputs:
#define G_RESET 20
#define G_ECLK 21
#define G_WC 22
#define G_RC 26
#define G_WD 27
#define G_RD 28

extern "C" {
extern int stdio_usb_in_chars(char* buf, int length);
}

#define LIKELY(x) __builtin_expect(!!(x), 1)
#define UNLIKELY(x) __builtin_expect(!!(x), 0)
#define FORCE_INLINE inline __attribute__((always_inline))

// Non-colliding COBS packet tags (shared with tfr9/v5/host/cmd/tether):
// C_PUTCHAR = 193 is defined in cobs_tx.h.
constexpr byte P_BONOBO_MCP = 150;       // Bidirectional raw MCP TCP stream
constexpr byte C_BONOBO_RESET = 151;     // Pico -> Tether: CoCo reset / portals restarted
constexpr byte C_BONOBO_CONSOLE = 152;   // Pico -> Tether: [subtype, bytes...]
constexpr byte C_BONOBO_PM_BEGIN = 153;  // Pico -> Tether: Postmortem dump starting
constexpr byte C_BONOBO_PM_DATA = 154;   // Pico -> Tether: [addr_hi, addr_lo, bytes...]
constexpr byte C_BONOBO_PM_END = 155;    // Pico -> Tether: Postmortem dump complete

// Zero-allocation COBS + one's-complement checksum RX decoder matching cobs.h.
template <uint MAX_PKT>
class FixedCobsRx {
 private:
  byte buf_[MAX_PKT];
  uint len_ = 0;
  uint code_ = 0;
  uint copy_len_ = 0;
  bool expecting_code_ = true;
  bool overflow_ = false;
  uint bad_checksums_ = 0;
  uint framing_errors_ = 0;

  void ResetState() {
    len_ = 0;
    code_ = 0;
    copy_len_ = 0;
    expecting_code_ = true;
    overflow_ = false;
  }

 public:
  void Reset() { ResetState(); }
  uint BadChecksums() const { return bad_checksums_; }
  uint FramingErrors() const { return framing_errors_; }

  template <typename Handler>
  void Feed(byte b, Handler&& on_packet) {
    if (b == 0) {
      if (expecting_code_ && !overflow_ && len_ > 0) {
        if (code_ < 0xFF) {
          len_--;  // Strip trailing implicit zero
        }
#if COBS_CHECKSUMS
        if (len_ >= 2) {
          byte sum = 0;
          for (uint i = 0; i < len_; i++) sum += buf_[i];
          if (sum == 0xFF) {
            on_packet(buf_, len_ - 1);  // Strip checksum byte
          } else {
            bad_checksums_++;
          }
        }
#else
        if (len_ >= 1) {
          on_packet(buf_, len_);
        }
#endif
      } else if (!expecting_code_ || overflow_) {
        framing_errors_++;
      }
      ResetState();
      return;
    }

    if (overflow_) return;

    if (expecting_code_) {
      code_ = b;
      copy_len_ = code_ - 1;
      expecting_code_ = (copy_len_ == 0);
    } else {
      if (len_ < MAX_PKT) {
        buf_[len_++] = b;
      } else {
        overflow_ = true;
        return;
      }
      copy_len_--;
      if (copy_len_ == 0) {
        expecting_code_ = true;
      }
    }

    if (expecting_code_ && code_ < 0xFF) {
      if (len_ < MAX_PKT) {
        buf_[len_++] = 0;
      } else {
        overflow_ = true;
      }
    }
  }
};

#include "_loados.decb.h"

#include "bootdata.h"
//
#include "spoon.pio.h"
#include "vector.pio.h"
//
#include "control.pio.h"
#include "read.pio.h"
#include "status.pio.h"
#include "write.pio.h"

struct repeating_timer TimerData;

CircBuf<byte, 90000> McpBuf;
FixedCobsRx<300> CobsRx;

void SendCobsTagged(byte tag, const byte* payload, size_t len) {
  if (!usb_tether_ok()) return;
  byte pkt[300];
  pkt[0] = tag;
  if (len > sizeof(pkt) - 1) len = sizeof(pkt) - 1;
  for (size_t i = 0; i < len; i++) {
    pkt[1 + i] = payload[i];
  }
  CobsEncodeAndTransmit(pkt, len + 1, [](int ch) { putchar_raw(ch); });
}

void PumpUsbRx() {
  byte usb_in[64];
  int n = stdio_usb_in_chars((char*)usb_in, sizeof(usb_in));
  if (n <= 0) return;
  uint prev_bad = CobsRx.BadChecksums();
  for (int i = 0; i < n; i++) {
    CobsRx.Feed(usb_in[i], [](const byte* pkt, uint plen) {
      if (plen == 0) return;
      if (pkt[0] == P_BONOBO_MCP) {
        for (uint j = 1; j < plen; j++) {
          McpBuf.Put(pkt[j]);
        }
      }
      // Other host->pico COBS tags (e.g. T_WALLTIME, T_HELLO) are ignored.
    });
  }
  if (CobsRx.BadChecksums() != prev_bad) {
    cobs_printf("[WARN: COBS RX bad checksum #%u]\n", CobsRx.BadChecksums());
  }
}

// For GPIO owned by the pico's ARM core (that is, this C++ code).

void InPin(int pin) {
  gpio_set_dir(pin, GPIO_IN);
  gpio_init(pin);
  gpio_set_dir(pin, GPIO_IN);
}

void OutPin(int pin, uint value) {
  gpio_put(pin, value);
  gpio_set_dir(pin, GPIO_OUT);
  gpio_put(pin, value);

  gpio_init(pin);  // GPIO needs to own the output pin.

  gpio_put(pin, value);
  gpio_set_dir(pin, GPIO_OUT);
  gpio_put(pin, value);
}

void SetLED(bool x) { gpio_put(G_LED, x); }

bool TryFifoGet(PIO pio, uint sm, byte* octet_ptr) {
  if (pio_sm_is_rx_fifo_empty(pio, sm)) return false;
  *octet_ptr = pio_sm_get(pio, sm);
  return true;
}

void FifoPut(PIO pio, uint sm, uint x) { pio_sm_put(pio, sm, x); }

// Portal state machines split across PIO0 (outputs: status, read) and
// PIO1 (inputs only: control, write) so each PIO block has plenty of room
// for multi-WAIT edge debouncing.
constexpr uint smS = 0, smR = 1;  // on pio0 (drive GD0..7 + G_DIR)
constexpr uint smC = 0, smW = 1;  // on pio1 (read-only)

void StopPortals() {
  pio_sm_set_enabled(pio0, smS, false);
  pio_sm_set_enabled(pio0, smR, false);
  pio_sm_set_enabled(pio1, smC, false);
  pio_sm_set_enabled(pio1, smW, false);

  pio_clear_instruction_memory(pio0);
  pio_clear_instruction_memory(pio1);

  pio_sm_restart(pio0, smS);
  pio_sm_restart(pio0, smR);
  pio_sm_restart(pio1, smC);
  pio_sm_restart(pio1, smW);
}

void StartPortals() {
  pio_sm_restart(pio0, smS);
  pio_sm_restart(pio0, smR);
  pio_sm_restart(pio1, smC);
  pio_sm_restart(pio1, smW);
  pio_clear_instruction_memory(pio0);
  pio_clear_instruction_memory(pio1);

  const uint offsetS = pio_add_program(pio0, &status_pio_program);
  status_pio_init(pio0, smS, offsetS);

  const uint offsetR = pio_add_program(pio0, &read_pio_program);
  read_pio_init(pio0, smR, offsetR);

  const uint offsetC = pio_add_program(pio1, &control_pio_program);
  control_pio_init(pio1, smC, offsetC);

  const uint offsetW = pio_add_program(pio1, &write_pio_program);
  write_pio_init(pio1, smW, offsetW);

  SendCobsTagged(C_BONOBO_RESET, nullptr, 0);
  cobs_printf("Portal prog offsets: C=%d(p1), S=%d(p0), R=%d(p0), W=%d(p1)\n",
              offsetC, offsetS, offsetR, offsetW);

  pio_sm_set_enabled(pio0, smS, true);
  pio_sm_set_enabled(pio0, smR, true);
  pio_sm_set_enabled(pio1, smC, true);
  pio_sm_set_enabled(pio1, smW, true);
}

void Panic() {
  cobs_printf("\nPanic!\nLONGJMP\n");
  longjmp(restart_jmp_buf, 1);
}

bool TimerCallback(repeating_timer_t* rt) {
  // NMI is Edge-Triggered, so exact timing is not important.
  gpio_put(G_SPOON, 0);
  gpio_put(G_NMI, 0);
  sleep_us(1);
  gpio_put(G_NMI, 1);
  gpio_put(G_SPOON, 1);
  return true;
}

bool timer_is_running;
void TimerStart(uint micros) {
  if (micros) {
    if (!timer_is_running) {
      OutPin(G_CART, 1);
      OutPin(G_NMI, 1);
      OutPin(G_HALT, 1);
      OutPin(G_SPOON, 1);
      alarm_pool_init_default();
      add_repeating_timer_us(micros, TimerCallback, nullptr, &TimerData);
      timer_is_running = true;
    }
  } else {
    if (timer_is_running) {
      cancel_repeating_timer(&TimerData);
      timer_is_running = false;
    }
  }
}

byte xfer_buffer[555];

void OperatePortals() {
  int count = 0;
  uint num_bytes_from_coco = 0;
  uint rx_got = 0;
  uint rx_extra = 0;
  uint tx_idx = 0;
  uint tx_len = 0;
  byte last_cmd = 0;
  absolute_time_t last_cmd_time = get_absolute_time();
  bool warned_smS = false;

  // Batched console mirror buffer (Option B: LoadOS / NekotOS STIFF).
  byte console_buf[33];  // [0]=subtype, [1..console_len]=raw VDG bytes
  uint console_len = 0;
  absolute_time_t console_first_time = get_absolute_time();

  // Postmortem state (cmd 247/246/245).
  bool pm_active = false;
  uint pm_addr = 0;

  auto flush_console = [&]() {
    if (console_len > 0) {
      SendCobsTagged(C_BONOBO_CONSOLE, console_buf, 1 + console_len);
      console_len = 0;
    }
  };

  auto handle_pm_begin = [&]() {
    flush_console();
    TimerStart(0);
    tx_idx = tx_len = 0;
    num_bytes_from_coco = rx_got = rx_extra = 0;
    pio_sm_clear_fifos(pio0, smR);
    pio_sm_clear_fifos(pio1, smW);
    pm_active = true;
    pm_addr = 0;
    SendCobsTagged(C_BONOBO_PM_BEGIN, nullptr, 0);
    cobs_printf("[BONOBO: Postmortem BEGIN]\n");
  };

  auto pump_fifos = [&]() {
    while (tx_idx < tx_len && !pio_sm_is_tx_fifo_full(pio0, smR)) {
      pio_sm_put(pio0, smR, xfer_buffer[tx_idx++]);
    }
    while (!pio_sm_is_rx_fifo_empty(pio1, smW)) {
      byte b = (byte)pio_sm_get(pio1, smW);
      if (rx_got < num_bytes_from_coco) {
        xfer_buffer[rx_got++] = b;
      } else {
        rx_extra++;
      }
    }
  };

  while (true) {
    byte octet;

    bool reset = gpio_get(G_RESET);
    if (reset == false) {  // Active Low
      flush_console();
      TimerStart(0);
      cobs_printf("\nOperate got RESET\n");
      break;
    }

    pump_fifos();
    PumpUsbRx();

    if (console_len > 0 &&
        absolute_time_diff_us(console_first_time, get_absolute_time()) >= 2000) {
      flush_console();
    }

    if (count > 0 && !warned_smS && !pio_sm_is_tx_fifo_empty(pio0, smS) &&
        absolute_time_diff_us(last_cmd_time, get_absolute_time()) > 100000) {
      warned_smS = true;
      cobs_printf(
          "[WARN: smS 'b' unread >100ms, last_cmd=%u smS=%u smR=%u tx=%u/%u "
          "smW=%u rx=%u/%u]\n",
          last_cmd, pio_sm_get_tx_fifo_level(pio0, smS),
          pio_sm_get_tx_fifo_level(pio0, smR), tx_idx, tx_len,
          pio_sm_get_rx_fifo_level(pio1, smW), rx_got, num_bytes_from_coco);
    }

    ////////////// From COCO

    if (TryFifoGet(pio1, smC, &octet)) {  // octet <- byte via Control Write
      pump_fifos();
      const byte cmd_octet = octet;
      last_cmd = cmd_octet;
      last_cmd_time = get_absolute_time();
      warned_smS = false;

      if (1 <= cmd_octet && cmd_octet <= 100) {
        // COCO READS n BYTES FROM MCP.
        uint n = cmd_octet;

        uint buffered;
        bool warned_wait = false;
        bool aborted_for_pm = false;
        absolute_time_t wait_start = get_absolute_time();
        do {
          if (gpio_get(G_RESET) == false) {
            flush_console();
            TimerStart(0);
            cobs_printf("\nOperate got RESET while waiting for %d bytes (have %d)\n",
                        n, McpBuf.NumBuffered());
            return;
          }
          // Allow Postmortem (cmd 247) to abort a stalled MCP read immediately.
          byte abort_cmd;
          if (TryFifoGet(pio1, smC, &abort_cmd)) {
            if (abort_cmd == 247) {
              handle_pm_begin();
              aborted_for_pm = true;
              break;
            }
          }
          PumpUsbRx();
          buffered = McpBuf.NumBuffered();
          if (!warned_wait && buffered < n &&
              absolute_time_diff_us(wait_start, get_absolute_time()) > 100000) {
            warned_wait = true;
            cobs_printf("[WARN: stalled >100ms waiting for %u bytes, have %u]\n",
                        n, buffered);
          }
        } while (buffered < n);

        if (!aborted_for_pm) {
          if (tx_idx < tx_len || !pio_sm_is_tx_fifo_empty(pio0, smR)) {
            cobs_printf("[WARN: smR leftover before cmd=%u: tx=%u/%u fifo=%u]\n",
                        cmd_octet, tx_idx, tx_len,
                        pio_sm_get_tx_fifo_level(pio0, smR));
            pio_sm_clear_fifos(pio0, smR);
          }

          for (uint i = 0; i < n; i++) {
            xfer_buffer[i] = McpBuf.Take();
          }
          tx_idx = 0;
          tx_len = n;
          pump_fifos();  // Prime smR TX FIFO BEFORE pushing 'b'!
        }

      } else if (101 <= cmd_octet && cmd_octet <= 200) {
        // COCO WRITES n BYTES TO PICO (for PUSH, Timer, Console, or Postmortem).
        uint n = cmd_octet - 100;

        if (num_bytes_from_coco != 0) {
          cobs_printf(
              "[WARN: cmd=%u with leftover num_bytes_from_coco=%u (pm=%d); resetting]\n",
              cmd_octet, num_bytes_from_coco, pm_active ? 1 : 0);
          num_bytes_from_coco = 0;
          rx_got = 0;
          rx_extra = 0;
        }

        if (rx_extra > 0 || !pio_sm_is_rx_fifo_empty(pio1, smW)) {
          cobs_printf("[WARN: smW leftover before cmd=%u: extra=%u fifo=%u]\n",
                      cmd_octet, rx_extra, pio_sm_get_rx_fifo_level(pio1, smW));
          pio_sm_clear_fifos(pio1, smW);
        }

        num_bytes_from_coco = n;
        rx_got = 0;
        rx_extra = 0;

      } else if (cmd_octet == 244) {
        // CONSOLE MIRROR (Option B):
        // Payload from CoCo: [subtype] (init: 2=LoadOS, 3=NekotOS) or
        //                    [subtype, vdg_byte] (0=LoadOS char, 1=NekotOS STIFF char).
        pump_fifos();
        if (rx_got >= 1) {
          byte subtype = xfer_buffer[0];
          if (subtype == 2 || subtype == 3) {
            flush_console();
            SendCobsTagged(C_BONOBO_CONSOLE, &subtype, 1);
          } else if ((subtype == 0 || subtype == 1) && rx_got >= 2) {
            if (console_len > 0 && console_buf[0] != subtype) {
              flush_console();
            }
            if (console_len == 0) {
              console_buf[0] = subtype;
              console_first_time = get_absolute_time();
            }
            console_buf[1 + console_len] = xfer_buffer[1];
            console_len++;
            if (console_len >= 32) {
              flush_console();
            }
          }
        }
        num_bytes_from_coco = 0;
        rx_got = 0;
        rx_extra = 0;

      } else if (cmd_octet == 247) {
        // POSTMORTEM BEGIN (aborts any in-flight transaction).
        handle_pm_begin();

      } else if (cmd_octet == 246) {
        // POSTMORTEM PUSH: send [pm_addr_hi, pm_addr_lo, xfer_buffer[0..n-1]].
        pump_fifos();
        if (pm_active && num_bytes_from_coco > 0 && num_bytes_from_coco <= 100) {
          byte pm_pkt[2 + 100];
          pm_pkt[0] = (byte)(pm_addr >> 8);
          pm_pkt[1] = (byte)(pm_addr & 0xFF);
          for (uint i = 0; i < num_bytes_from_coco; i++) {
            pm_pkt[2 + i] = xfer_buffer[i];
          }
          SendCobsTagged(C_BONOBO_PM_DATA, pm_pkt, 2 + num_bytes_from_coco);
          pm_addr += num_bytes_from_coco;
        }
        num_bytes_from_coco = 0;
        rx_got = 0;
        rx_extra = 0;

      } else if (cmd_octet == 245) {
        // POSTMORTEM END.
        if (pm_active) {
          SendCobsTagged(C_BONOBO_PM_END, nullptr, 0);
          cobs_printf("[BONOBO: Postmortem END (%u bytes)]\n", pm_addr);
          pm_active = false;
        }
        num_bytes_from_coco = 0;
        rx_got = 0;
        rx_extra = 0;

      } else if (cmd_octet == 250) {
        // QUERY SIZE OF MCP IN BUFFER
        if (tx_idx < tx_len || !pio_sm_is_tx_fifo_empty(pio0, smR)) {
          cobs_printf("[WARN: smR leftover before cmd=250: tx=%u/%u fifo=%u]\n",
                      tx_idx, tx_len, pio_sm_get_tx_fifo_level(pio0, smR));
          pio_sm_clear_fifos(pio0, smR);
        }

        uint size = McpBuf.NumBuffered();

        xfer_buffer[0] = (byte)(size >> 8);
        xfer_buffer[1] = (byte)(size >> 0);
        tx_idx = 0;
        tx_len = 2;
        pump_fifos();  // Prime smR TX FIFO BEFORE pushing 'b'!

      } else if (cmd_octet == 251) {
        // PUSH num_bytes_from_coco TO MCP over COBS.
        pump_fifos();

        if (!(1 <= num_bytes_from_coco && num_bytes_from_coco <= 100)) {
          cobs_printf("Got octet %d (PUSH) but num_bytes_from_coco is %d\n",
                      cmd_octet, num_bytes_from_coco);
          Panic();
        }
        if (rx_got != num_bytes_from_coco || rx_extra != 0) {
          cobs_printf("[WARN: PUSH got=%u/%u extra=%u smW_pc=%u g_wd=%d]\n",
                      rx_got, num_bytes_from_coco, rx_extra,
                      pio_sm_get_pc(pio1, smW), gpio_get(G_WD));
        }

        SendCobsTagged(P_BONOBO_MCP, xfer_buffer, num_bytes_from_coco);
        num_bytes_from_coco = 0;
        rx_got = 0;
        rx_extra = 0;

      } else if (cmd_octet == 252) {
        // Bonobo Presence Query
        flush_console();
        TimerStart(0);
        McpBuf.Reset();
        tx_idx = tx_len = 0;
        rx_got = rx_extra = num_bytes_from_coco = 0;
        pm_active = false;
        pm_addr = 0;

      } else if (cmd_octet == 249) {
        // Start the 2000 Hz Timer
        TimerStart(500 /* 2000 Hz */);

      } else if (cmd_octet == 248) {
        // Start the Programmable Timer,
        // First, use command 102 to write 2 bytes to xfer_buffer.
        pump_fifos();
        if (rx_got != num_bytes_from_coco || rx_extra != 0) {
          cobs_printf(
              "[WARN: cmd=248 got=%u/%u extra=%u smW_pc=%u g_wd=%d buf=%02x %02x]\n",
              rx_got, num_bytes_from_coco, rx_extra,
              pio_sm_get_pc(pio1, smW), gpio_get(G_WD),
              xfer_buffer[0], xfer_buffer[1]);
        }
        uint micros = (((uint)xfer_buffer[0]) << 8) + (uint)xfer_buffer[1];
        TimerStart(micros);
        num_bytes_from_coco = 0;
        rx_got = 0;
        rx_extra = 0;

      } else {
        cobs_printf("\n[%d] Panic: bad command byte %d\n", count, cmd_octet);
        Panic();
      }  // what octet

      if (!pio_sm_is_tx_fifo_empty(pio0, smS)) {
        cobs_printf("[WARN: smS fifo non-empty after cmd=%d]\n", cmd_octet);
      }
      FifoPut(pio0, smS, 'b');  // Good Status is 'b' for bonobo.

      count++;
    }  // if TryFifoGet -> octet
  }    // while true
}  // OperatePortals

void SpoonFeed(PIO pio) {
  constexpr uint sm = 0;  // Only uses sm0.

  bool reset;
  bool led = false;
  do {
    led = !led;
    SetLED(led);  // toggle the LED
    sleep_ms(50);

    // wait for RESET to activate
    reset = gpio_get(G_RESET);
  } while (reset == true);
  cobs_printf("SpoonFeed: Got reset.\n");

  // Lower HALT and SPOON to 0.
  pio_sm_set_pins_with_mask(pio, sm, /*values*/ 0x5u << 16,
                            /*mask*/ 0xFu << 16);

  sleep_ms(100);
  cobs_printf(" Debounced. ");

  do {
    sleep_ms(50);
    reset = gpio_get(G_RESET);
  } while (reset == false);
  cobs_printf(" Reset gone. ");

  sleep_ms(400);  // Time for other hardware to reset.
  cobs_printf(" Slept.\n");

  ///////////////////////////////
  //
  //  Spoon feed Reset Vector.

  pio_clear_instruction_memory(pio);
  const uint offsetVectorProgram = pio_add_program(pio, &vector_pio_program);
  vector_program_init(pio, sm, offsetVectorProgram);

  // FF=outputs $8888=reset_vector 00=inputs
  pio_sm_put(pio, sm, 0x008888FF);
  pio_sm_set_enabled(pio, sm, true);   // Run.
  sleep_us(20);                        // long enough.
  pio_sm_set_enabled(pio, sm, false);  // Stop.

  ///////////////////////////////
  //
  //  smF  (for six-byte fetch sequences)

  pio_clear_instruction_memory(pio);
  const uint offsetSpoonProgram = pio_add_program(pio, &spoon_pio_program);
  spoon_program_init(pio, sm, offsetSpoonProgram);

  const unsigned short* startF = COCO3_INIT_DATA;
  const unsigned short* limitF =
      (const unsigned short*)((char*)COCO3_INIT_DATA + sizeof COCO3_INIT_DATA);

  for (const unsigned short* p = startF; p < limitF; p += 2) {
    uint addr = p[0];
    uint value = p[1];  // one-byte value to put at addr.
    uint w1 = ((value & 0xFF) << 24) | 0xCCFF;  // CC = LDD immediate
    uint w2 =
        ((addr & 0xFF) << 16) | (addr & 0xFF00) | 0xF7;  // F7 = STB extended
    pio_sm_put(pio, sm, w1);
    pio_sm_put(pio, sm, w2);

    pio_sm_exec(pio, sm, offsetSpoonProgram);
    pio_sm_set_enabled(pio, sm, true);
    sleep_us(20);
    pio_sm_set_enabled(pio, sm, false);
  }

  const unsigned int* start2 = PairsOfWords;
  const unsigned int* limit2 =
      (const unsigned int*)((char*)PairsOfWords + sizeof PairsOfWords);

  for (const unsigned int* p = start2; p < limit2; p += 2) {
    pio_sm_put(pio, sm, p[0]);
    pio_sm_put(pio, sm, p[1]);

    pio_sm_exec(pio, sm, offsetSpoonProgram);
    pio_sm_set_enabled(pio, sm, true);
    sleep_us(20);
    pio_sm_set_enabled(pio, sm, false);
  }

  // Raise HALT and SPOON to 1.
  pio_sm_set_pins_with_mask(pio, sm, /*values*/ 0xFu << 16,
                            /*mask*/ 0xFu << 16);
}  // SpoonFeed

void InitializePins(PIO pio) {
  constexpr bool IN = false;
  constexpr bool OUT = true;
  uint sm = 0;
  pio_sm_restart(pio, sm);

  InPin(G_RESET);
  InPin(G_ECLK);
  InPin(G_WC);
  InPin(G_RC);
  InPin(G_WD);
  InPin(G_RD);

  OutPin(G_LED, 1);
  OutPin(G_CART, 1);
  OutPin(G_NMI, 1);

  for (uint pin = 8; pin < 16; pin++) {
    pio_gpio_init(pio, pin);
  }
  pio_sm_set_consecutive_pindirs(pio, sm, /*begin*/ 8, /*size*/ 8, IN);

  for (uint pin = 16; pin < 20; pin++) {
    pio_gpio_init(pio, pin);
  }
  pio_sm_set_consecutive_pindirs(pio, sm, /*begin*/ 16, /*size*/ 4, OUT);

  // Quickly HALT before CoCo goes too crazy.
  pio_sm_set_pins_with_mask(pio, sm, 0x5u << 16, 0xFu << 16);
}

int main2() {
  McpBuf.Reset();
  CobsRx.Reset();

  const PIO pio = pio0;

  InitializePins(pio);

  stdio_usb_init();
  cobs_printf("*** HELLO BONOBO v2.4 (COBS)\n");

  for (uint i = 0; i < sizeof xfer_buffer; i++) {
    xfer_buffer[i] = (byte)(i ^ 8);
  }

  while (true) {
    InitializePins(pio);
    SpoonFeed(pio);

    StartPortals();
    OperatePortals();
    StopPortals();
  }
}

int main() {
  int x = setjmp(restart_jmp_buf);
  if (x) cobs_printf("\n*** RESTART\n");
  main2();
}
