# Reusing the Centipede 32z Hardware for Other Projects

The **Centipede 32z** is a general-purpose RP2350B board wired to the TRS-80 / Tandy Color Computer 40-pin cartridge bus, with a USB-C link to a host computer (PC, Mac, Linux on Amd64/IntelX86, or Raspberry Pi (Linux on ARM)). Although it was built for the TFR9 / `tether` ecosystem, the hardware is fully programmable and works well as a custom CoCo-to-USB bridge for independent projects (audio/video controllers, network bridges, custom peripherals, bus sniffers, etc.).

This guide explains the two ways to build on the Centipede 32z, how the RP2350B's PIO and dual cores divide the real-time bus work, and current hardware/timing caveats.

---

## 1. Two Paths to Build on Centipede 32z

When building your own CoCo-plus-USB application (for example, connecting a Raspberry Pi program over USB-C directly to the Centipede 32z), you can either **discard** the TFR9 software ecosystem or **embrace** it. Both paths start from the repository at `https://github.com/strickyak/tfr9/`.

### Path A: Discard the TFR9 Ecosystem (Standalone Firmware)

Use this path if you want a minimal, self-contained firmware with your own USB protocol and no dependency on `tether` or `.pak` files.

1. **Study the hardware** in `centipede-32z/` (schematics, PCB layout) and `v5/boards/centipede32z.h` (exact GPIO map).
2. **Study the real-time bus stack** in `v5/`:
   - **Gerbil PIO** (`firmware/products/centipede32z/gerbil.pio`) — synchronizes to the CoCo's `E` and `Q` clocks and samples/drives `D0–D7` and `SLENB#`.
   - **Core 1 foreground** (`firmware/engines/gerbil_guts.h`) — strict zero-flash-call SRAM loop that services every 6809 bus cycle.
   - **Core 0 background** (`firmware/products/centipede32z/main.cpp`) — handles USB, timers, interrupts, and asynchronous work.
   - **Inter-core communication** — lock-free SRAM ring buffers (`fg2bg` / `fg2bg_chars`) between Core 1 and Core 0.
3. **Replace the USB layer** with whatever framing or serial protocol your host software speaks.
4. **Pick a CoCo I/O model:** reuse the existing **Becker Port** (`firmware/lib/devices/becker.h`, `$FF41–$FF42`) or **MC6850 ACIA** (`firmware/lib/devices/acia_6850.h`, `$FF88–$FF89`) for a byte-stream serial interface, or invent your own memory-mapped I/O ports in `$FF40–$FF7F` / `$FF80–$FF8F`.
5. **Write one Engine** containing only the bus cycles your project needs, and discard the other engines (`gerbil_sam64k`, `gerbil_gime`, `gerbil_gep9`, `gerbil_io`) and Tcl/LittleFS layers.

Caveat: You must make certain that **Core 1 foreground** never calls a function or accesses data that is in Flash instead
of in SRAM.  One way to arrange this (if your firmware is small enough and you have extra SRAM) is to compile your entire
firmware with `pico_set_binary_type(${PROJECT} copy_to_ram)`.   Otherwise you have two tools to get things into RAM:
mark functions as `__not_in_flash_func` or mark them as `inline __attribute__((always_inline))` and only call them from
`__not_in_flash_func` functions.  You also have to mark constant data & tables that you use.
Consult your agent; it can get tricky.  If Flash memory is ever used, a cache miss can cause a delay of over
a microsecond, easily long enough to get out of sync with the Gerbil.

- **Pros:** Total control over USB protocol, smallest firmware footprint, zero extra latency in Core 1's hot loop, easy to tune for tight timing.
- **Cons:** You maintain your own flashing/booting/host tooling and won't automatically pick up upstream TFR9 fixes or utilities.

### Path B: Embrace the TFR9 Ecosystem (New Engine + Message Prefix + `.pak`)

Use this path if you want to keep `tether`, `.pak` packaging, cross-platform USB handling, web/terminal console, and board management, and plug your project cleanly into the shared framework.

1. **Create a named Engine** in `v5/firmware/engines/` (and register it in `ports.yaml` / `centipede_targets.h`). An Engine ties together:
   - The **Gerbil PIO** (the "rodent in a wheel" that stays locked to the CoCo clock),
   - The **Core 1 foreground** policy (must keep up with the Gerbil every cycle),
   - The **Core 0 background** handlers (USB, timers, virtual devices), and
   - Which CoCo read/write addresses the Centipede intercepts vs. leaves to the motherboard.
2. **Add a USB COBS message type** (a 1-byte packet prefix) on both sides: firmware (`firmware/lib/core/usb_pipeline.h`) and Go `tether` (`host/cmd/tether/`).
3. **Dispatch in `tether`** to route your new packet type to and from your host application (TCP/Unix socket, pipe, or Go package).
4. **Package a `.pak` file** (`paks/<your-pak>/` with `manifest.txt`, `run.tcl`, `README.md`, and any CoCo ROMs, BASIC programs, or disk images) that launches your Engine with its parameters.
5. **Upstream the Engine/RPC:** Once your Engine, virtual devices, and USB message type are merged into `tfr9`, the firmware side should stabilize quickly—after that you can iterate independently on your `.pak` (CoCo software, ROMs, disk images) without needing firmware changes.

- **Pros:** Reuses `tether` (Linux/macOS/Windows), automatic board discovery, reflashing (`-just-reflash` + 1200-baud BOOTSEL recovery), `.pak` distribution, and existing virtual devices.
- **Cons:** You work within `tether`'s COBS packet framing and `ports.yaml` I/O allocation rules.

---

## 2. How the RP2350B Divides the Work

```
CoCo 40-pin Cartridge Bus (E, Q, R/W, A0-A15, D0-D7, SLENB#, HALT#, NMI#, CART#, RESET#)
        │
        ▼
  ┌──────────────┐   RX/TX FIFOs   ┌───────────────────────────┐   SRAM ring   ┌──────────────────────────┐
  │  Gerbil PIO  │ ◄─────────────► │ Core 1 Foreground (IN_RAM)│ ◄───────────► │ Core 0 Background        │
  │  (pio0 sm0)  │   every E-cycle │  Policy::Read / Write     │  fg2bg FIFO   │  USB CDC, timers, host   │
  └──────────────┘                 │  ZERO XIP flash calls     │               │  protocol / VFS / audio  │
                                   └───────────────────────────┘               └──────────────────────────┘
```

### Why CPU Read Cycles Are Harder Than CPU Write Cycles

Understanding this asymmetry is key to designing a fast, reliable Centipede 32z peripheral:

- **CPU Read cycles (strict real-time deadline):** When the 6809 reads from a port or memory address you own, Core 1 must decode the address, fetch the byte from SRAM, and push `0x100 | data` to `gerbil.pio` **well before the falling edge of `E`** (so `gerbil.pio` can assert `SLENB#` and drive `D0–D7` in time for the 6809's data setup window). Core 1 can never wait on USB, flash, or Core 0 during a read—all data served on reads must already be staged in SRAM, and all Core 1 code must live in SRAM (`IN_RAM`, verified by `make check-core1`).
- **CPU Write cycles (asynchronous with hardware backpressure):** When the 6809 writes to your port or shadowed memory, Core 1 simply captures the address and byte and pushes it into the lock-free `fg2bg` FIFO for Core 0 to process at its leisure. If the 6809 writes faster than Core 0 can drain over USB, Core 1 asserts the open-drain **`HALT#` pin (`GPIO 29`)** once `fg2bg` crosses a high watermark, cleanly pausing the 6809 between instructions until the FIFO drops below a low watermark.

> **Tip for custom protocols:** If your peripheral needs to send variable-latency data from the Pi/PC back to the CoCo, expose a **status register + data register** (like the Becker Port or 6850 ACIA) backed by an SRAM ring buffer filled by Core 0, so the 6809 polls status from SRAM in a few nanoseconds instead of stalling the bus.

---

## 3. Centipede 32z GPIO Quick Reference

Defined in `v5/boards/centipede32z.h` (RP2350B, 48 GPIOs, 250 MHz system clock, 16 MB QSPI flash):

| GPIO(s) | Signal | Direction / Mode | Notes |
|---|---|---|---|
| `0..7` | `D0..D7` | PIO IN / OUT | 6809 data bus (driven only when `SLENB#` is asserted) |
| `8` | `G_CTS` | Input (active low) | Cartridge Select (`$C000–$FEFF`) — **never** drive PWM here |
| `9` | `G_SCS` | Input (active low) | Spare Chip Select (`$FF40–$FF5F`) |
| `10..11` | Audio L/R | Output (PWM) | Orchestra-90 stereo DAC |
| `12..13` | `UART0` TX/RX | UART | Optional FujiNet ESP32 hat serial bridge |
| `20` | `G_RW` | PIO Input | 6809 `R/W` (`1` = read, `0` = write) |
| `21` | `G_E` | PIO Input (`EBAR`) | **Inverted** 6809 `E` clock |
| `22` | `G_Q` | PIO Input (`QBAR`) | **Inverted** 6809 `Q` clock |
| `25` | `G_LED` | Output | On-board status LED |
| `26` | `G_SND` | Input / PWM | CoCo cartridge `SND` audio line to TV/monitor speaker |
| `27` | `G_CART` | Open-drain | Asserts CoCo `CART#` → PIA1 CB1 (`FIRQ#`) |
| `28` | `G_SLENB` | PIO side-set OD | Asserts `SLENB#` to disable motherboard RAM/ROM during reads |
| `29` | `G_HALT` | Open-drain | Pauses the 6809 cleanly between instructions (flow control / DMA) |
| `30` | `G_NMI` | Open-drain | Asserts 6809 `NMI#` |
| `31` | `G_RESET` | Input / Open-drain | Monitors CoCo reset button or resets the CoCo |
| `32..47` | `A0..A15` | Input (`gpio_hi_in`) | 16-bit 6809 address bus (`sio_hw->gpio_hi_in & 0xFFFF`) |

---

## 4. Compatibility & Stability Notes

- **Hardware & USB:** The Centipede 32z hardware and RP2350B USB-C link have proven solid and reliable.
- **Passive bus spy mode:** `v4/centipede-32z/centiscope-firmware/` (passively watching the bus without driving `SLENB#`/`D0–D7`) worked reliably on every **CoCo 1, CoCo 2, and CoCo 3** tested, including at the **1.79 MHz** double-speed poke (`$FFD9`). If your host project only needs to snoop CoCo memory/register writes (or only rarely responds), passive spying is the easiest and widest-compatibility starting point.
- **Active v5 firmware across CoCo models:**
  - **CoCo 2:** Reliable in v5 (including full RAM substitution, CoCo 3 GIME emulation, floppy/SDC, and NitrOS-9 Level 2).
  - **CoCo 1 and CoCo 3:** Current v5 firmware still has open issues on CoCo 1 and CoCo 3, though a third party has independently gotten the Centipede 32z working on a CoCo 3—so CoCo 3 support (at least at 0.895 MHz) is expected to be straightforward to fix.
- **0.895 MHz vs. 1.79 MHz (double speed):**
  - At **0.895 MHz** (1,117 ns per `E` cycle), active virtual devices have generous timing margin on the 250 MHz RP2350B.
  - At **1.79 MHz** (558 ns per `E` cycle), active read/write response windows are tight—especially on back-to-back write→read cycles when tracking complex state like the CoCo 3 MMU. Simpler custom engines that skip CoCo 3 MMU translation and only decode a handful of `$FFxx` ports have substantially more headroom and are better candidates for 1.79 MHz operation.

---

## 5. Starting Points to Read (for Humans and AI Assistants)

Both Gemini and Claude can navigate this codebase quickly. Point your assistant at:

- **Hardware & pinout:** `centipede-32z/` (schematics/PCB), `v5/boards/centipede32z.h`
- **Passive spy reference:** `v4/centipede-32z/centiscope-firmware/`
- **PIO & Core 1 engines:** `v5/firmware/products/centipede32z/gerbil.pio`, `v5/firmware/engines/gerbil_guts.h`
- **Core 0 & USB:** `v5/firmware/products/centipede32z/main.cpp`, `v5/firmware/lib/core/usb_pipeline.h`
- **Virtual I/O devices:** `v5/firmware/lib/devices/becker.h`, `acia_6850.h`, `floppy.h`, `cocosdc.h`
- **Host `tether` & `.pak` format:** `v5/host/cmd/tether/`, `v5/doc/pak-design.md`
- **Hardware emulation & design notes:** `v5/doc/hardware-emulation.md`, `v5/doc/v5-notes-and-recommendations-two-and-a-half.md`
