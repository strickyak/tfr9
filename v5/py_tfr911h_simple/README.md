# `py_tfr911h_simple`: Literate MicroPython Supervisor for the TFR/911H

## 1. Pedagogical Goal

The **TFR/911H** circuit board pairs a physical Hitachi **HD63C09E** 8/16-bit microprocessor with a 48-GPIO Raspberry Pi **RP2350B** microcontroller. The board has **no external RAM, ROM, UART, or clock crystal** for the 6309E. Instead, every signal pin of the microprocessor connects directly to an RP2350B GPIO pin, and the microcontroller synthesizes the entire surrounding computer in software: quadrature `E` and `Q` clocks, 64 KB of memory, hardware interrupt vectors, a tick timer, and a serial console bridged over USB.

[`turbo9os.py`](turbo9os.py) is a teaching implementation of that supervisor written for graduate computer-architecture students who already know programming and CPU hardware fundamentals. Whereas the production C++ firmware splits work across dual ARM cores and an RP2350 PIO state machine running at ~3.3 MHz, `turbo9os.py` prioritizes **clarity and directness** over raw clock speed:

1. **A single self-contained Python file** — No external helper modules or separate binary files need to be copied onto flash. Both the **Turbo9OS** Level 1 OS-9 ROM image and the optional **Basic09** language module are embedded as Base64 strings at the bottom of [`turbo9os.py`](turbo9os.py).
2. **Top-down Literate Programming structure** — Inspired by Knuth's *Literate Programming* (without `weave` or `tangle`), the file is meant to be read straight through from line 1 to the end:
   *Prologue → Constants → Global State → `main()` → Supervisor Loop → Four-Phase 6809E Bus Cycle → Console & Timer Peripherals → ROM & Vector Loader → GPIO, Parallel Bus & Reset Primitives → Embedded Base64 ROMs*.
   Prose blocks introduce each concept before the code, and plain-English comments precede every bitwise expression so bit-masking idioms never obscure hardware intent.
3. **No RP2350 PIO state machines or Viper pointer tricks** — Every phase of the Motorola 6809E quadrature bus cycle (`step_cycle()`) runs in plain, standard Python on a single core. Hot bus functions carry `@micropython.native` so MicroPython compiles them to ARM Thumb-2 instructions instead of interpreted bytecode (~20% faster) while preserving 100% normal Python semantics and zero changes to function bodies.
4. **No artificial delay loops** — Each MicroPython phase takes ~11 µs (~23 kHz effective 6809E bus clock), naturally satisfying the HD63C09E's nanosecond setup and hold requirements by two orders of magnitude.
5. **Concise hardware identifiers** — Short, readable names (`G_E`, `G_Q`, `G_RW`, `G_RESET`, `G_IRQ`, `G_HALT`, `IO_TX`, `IO_RX`, `IO_STAT`, `IO_CTRL`) keep bus logic compact and easy to scan.

---

## 2. Quick Start with Thonny

### Prerequisites

- A **TFR/911H** board flashed with **48-pin RP2350B MicroPython** (e.g., the `pico2b` / `RPI_PICO2B` build so GPIOs 32–47 for `A0..A15` are enabled) connected via USB.
  - On Linux, MicroPython's USB CDC serial port enumerates as **`/dev/ttyACM0`** (`/dev/serial/by-id/usb-MicroPython_Board_in_FS_mode_...`), on macOS as `/dev/cu.usbmodem*`, and on Windows as `COM*`.
- **Thonny 4.0+** installed on your host computer. *(Linux tip: if Zenity file dialogs misbehave on your desktop, configure Thonny to use its built-in Tcl/Tk UI dialogs.)*

### Running `turbo9os.py`

1. Launch **`thonny`**.
2. In **Tools → Options → Interpreter** (or the interpreter selector in the bottom-right corner), choose **MicroPython (RP2040)** / **MicroPython (Raspberry Pi Pico)** and select port **`/dev/ttyACM0`**.
3. Open [`turbo9os.py`](turbo9os.py) in Thonny and click **Run** (or press **F5**). You do not need to save it as `main.py` on the board; Thonny streams and runs it directly in RAM.
4. Thonny's Shell pane immediately prints:
   ```text
   [tfr911h: ROM $7AB5..$FEFF, RESET=$7AC9, 339K heap free; booting Turbo9OS (~15s)...]
   ```
   While OS-9 initializes on the physical HD63C09E, the onboard LED blinks steadily at ~2 Hz as a bus-clock heartbeat. After **~15–16 seconds**, the OS-9 shell banner and prompt appear:
   ```text
   Shell

   TOS:
   ```
5. Type interactive OS-9 commands into Thonny's Shell pane and press **Enter**:
   - `mdir` — list all loaded OS-9 modules in memory
   - `mfree` — show free 256-byte RAM pages
   - `procs` — list active and sleeping OS-9 processes
   - `basic09` — launch Motorola/Microware **BASIC09** (`bye` returns to `TOS:`)
6. Click **Stop** (or press **Ctrl-C**) in Thonny at any time. The `KeyboardInterrupt` cleanup handler tri-states `D0..D7`, asserts `/HALT` and `/RESET`, stops `E` and `Q` low, turns off the LED, prints `[tfr911h: stopped; CPU held in RESET]`, and returns cleanly to MicroPython's `>>>` prompt.

> **Optional configuration:** Set `INCLUDE_BASIC09 = False` near the top of [`turbo9os.py`](turbo9os.py) to load only the core ~11 KB Turbo9OS ROM (`$D4DE..$FEFF`), freeing 90 additional 256-byte RAM pages for user processes (`193` free pages vs `103` with Basic09) and shaving ~2 seconds off cold boot.

---

## 3. Internal Architecture and Walkthrough

### 3.1 Top-Down Map of `turbo9os.py`

| Section | Lines | Responsibility |
|---|---|---|
| Prologue | `1–21` | Hardware overview and standard MicroPython imports (`binascii`, `gc`, `micropython`, `select`, `sys`, `machine.Pin`, `machine.mem32`) |
| 1. Configuration & Constants | `24–99` | `INCLUDE_BASIC09` toggle, GPIO pin numbers (`G_*`), RP2350B `SIO` register addresses, `$FF00..$FF03` I/O map, cycle counts, and OS-9 vector table |
| 2. Global Machine State | `102–121` | 64 KB `ram = bytearray(65536)`, console/timer state variables, and `Pin` handles |
| 3. Top-Level Program (`main`) | `124–142` | Four-step boot sequence: `init_gpio()`, `load_rom()`, print banner, `reset_cpu()`, `run_machine()` |
| 4. Supervisor Loop (`run_machine`) | `145–177` | Runs bursts of `BURST = 128` bus cycles between timer/console checks; catches `KeyboardInterrupt` to park the CPU safely |
| 5. Four-Phase 6809E Bus Cycle | `180–253` | Quadrature `Q`/`E` waveform diagram, `@micropython.native` `step_cycle()`, and `bus_read()` / `bus_write()` |
| 6. Console & Timer (`$FF00..$FF03`) | `256–382` | `io_read()`, `io_write()`, cycle-counted `tick_timer()` with LED heartbeat, flow-controlled raw `poll_console()`, and combinational `sync_irq()` |
| 7. ROM & Vector Loader | `385–449` | `load_rom()`, dynamic downward-packing `place_rom_below()`, `$87CD` module magic check, and `$FFF0..$FFFF` vector installation |
| 8. GPIO, Parallel Bus & Reset | `452–594` | Open-drain control setup (`init_gpio()`), simultaneous `RESET + HALT` `reset_cpu()`, parallel `SIO` data/address helpers, and zero-allocation `Pin.value()` helpers |
| 9. Embedded ROM Images | `597–1207` | Multi-line Base64 `TURBO9OS_B64` (`turbo9os.rom.h`) and `BASIC09_B64` (`basic09.mod.h`), ending with `if __name__ == "__main__": main()` |

---

### 3.2 TFR/911H 48-GPIO Pin Map

The TFR/911H PCB groups the 8-bit data bus into the low byte of RP2350B GPIO Bank 0 (`GPIO 0..7`) and the 16-bit address bus into the low halfword of GPIO Bank 1 (`GPIO 32..47`) so each parallel bus can be transferred in a single 32-bit register operation:

| 6309E Signal | RP2350B GPIO(s) | Electrical Mode & Role |
|---|---|---|
| `D0..D7` | `0..7` | Bidirectional 8-bit data bus (inputs with pull-ups by default; driven push-pull only during CPU Read Phases 3 & 4) |
| `/RESET` (`G_RESET`) | `20` | Active-low open-drain input to CPU (`0 V` when output-enabled; pulled to `3.3 V` when tri-stated) |
| `/NMI` (`G_NMI`) | `21` | Active-low open-drain input to CPU (kept released high) |
| `/IRQ` (`G_IRQ`) | `22` | Active-low open-drain interrupt line, driven combinationally from `(io_stat & io_ctrl) != 0` |
| `/FIRQ` (`G_FIRQ`) | `23` | Active-low open-drain fast interrupt line (kept released high) |
| `/HALT` (`G_HALT`) | `24` | Active-low open-drain halt line (asserted alongside `/RESET` during startup and shutdown) |
| `LED` (`G_LED`) | `25` | Active-high push-pull onboard status/heartbeat LED |
| `LIC`, `AVMA`, `BS` | `26, 27, 28` | CPU status outputs (configured as inputs with pull-ups) |
| `E`, `Q` (`G_E`, `G_Q`) | `29, 30` | Push-pull quadrature clock inputs driven by the RP2350B |
| `R/W` (`G_RW`) | `31` | CPU bus-direction output (`1` = CPU read cycle, `0` = CPU write cycle) |
| `A0..A15` | `32..47` | 16-bit address bus outputs from the CPU (`Bank 1` bits `0..15`) |

Open-drain behavior on `GPIO 20..24` is implemented cleanly without changing pin modes repeatedly: `init_gpio()` clears those pins' output latches to `0` once (`SIO_OUT_CLR`) and enables internal pull-ups. From then on, `assert_low(pin)` simply enables the pin's output driver (`SIO_OE_SET = 1 << pin`, pulling the wire to `0 V`), and `release_high(pin)` disables the output driver (`SIO_OE_CLR = 1 << pin`, allowing the pull-up to return the line to `3.3 V` without ever actively driving high).

---

### 3.3 The Four-Phase 6809E Quadrature Bus Cycle (`step_cycle`)

External-clock `6809E` and `6309E` processors divide every bus cycle into four equal phases of two 50%-duty-cycle clocks, `Q` and `E`, where **`Q` leads `E` by 90 degrees** (each clock is high for two phases and low for two phases):

```text
         :  Phase 1  :  Phase 2  :  Phase 3  :  Phase 4  :  Phase 1  :
         :  E=0 Q=0  :  E=0 Q=1  :  E=1 Q=1  :  E=1 Q=0  :  E=0 Q=0  :
                     .-----------------------.                       .-
   Q    _____________|                       |_______________________|
        -.                       .-----------------------.
   E     |_______________________|                       |_____________
```

`step_cycle()` implements those four phases directly in 14 lines of Python:

1. **Phase 1 (`E=0, Q=0`)** — `set_e(0)` ends the previous bus cycle; the CPU latches incoming read data on this falling edge of `E`. Only *after* `E` is low does `release_data()` tri-state `D0..D7`, satisfying the CPU's read-data hold time before the CPU begins driving a new address and `R/W`.
2. **Phase 2 (`E=0, Q=1`)** — `set_q(1)` raises `Q`. By this point `A0..A15` and `R/W` from the CPU are stable, so `read_addr()` and `read_rw()` sample them.
3. **Phase 3 (`E=1, Q=1`)** — `set_e(1)` raises `E`. On a read cycle (`reading == 1`), the RP2350B looks up `bus_read(addr)` and drives the byte onto `D0..D7`. On a write cycle (`reading == 0`), `D0..D7` remain inputs while the CPU drives its outgoing byte.
4. **Phase 4 (`E=1, Q=0`)** — `set_q(0)` lowers `Q`. On a write cycle, the CPU's data byte is guaranteed stable on `D0..D7`, so `read_data()` samples it and `bus_write()` stores it. On a read cycle, `D0..D7` remain driven through Phase 4 until `E` falls in the next Phase 1.

---

### 3.4 Parallel `SIO` Port Registers and Avoiding GC Clock Stalls

Two implementation details keep the dynamic-CMOS HD63C09E running smoothly in MicroPython:

1. **Parallel `SIO` transfers for `A0..A15` and `D0..D7`:**
   Looping over 16 `Pin` objects in Python on every bus cycle would drop the bus clock to ~2–3 kHz (requiring 3–4 minutes just to finish OS-9's cold-boot module scan). Reading `mem32[SIO_HI_IN] & 0xFFFF` samples all 16 address lines in one instruction, and writing `SIO_OUT_CLR`, `SIO_OUT_SET`, and `SIO_OE_SET` drives all 8 data lines simultaneously.
2. **Zero per-cycle heap allocations (`Pin.value()` for bits 29–31):**
   On 32-bit MicroPython, unboxed "small integers" are signed 31-bit values (`-0x40000000 .. +0x3FFFFFFF`). Because `G_Q = 30` (`0x40000000`) and `G_RW = 31` (`0x80000000`) occupy the top two bits of `SIO_IN` (`GPIO 0..31`), reading `mem32[SIO_IN]` while `Q = 1` or `R/W = 1` produces an unsigned 32-bit value `>= 0x40000000` — allocating a 16-byte big-integer object on the MicroPython heap on **every single bus cycle** (~20,000 allocations/second). Those allocations would trigger full-heap garbage-collection sweeps twice per second, freezing `E` and `Q` for several milliseconds mid-instruction.
   - Reading `R/W` via `pin_rw.value()` and driving `E`, `Q`, and `LED` via `Pin.value()` return unboxed `0`/`1` small integers directly from C (`0` heap bytes allocated).
   - Meanwhile, `read_data()` (`mem32[SIO_IN] & 0xFF`) is called **only** during Phase 4 of a **write** cycle (`Q = 0` and `R/W = 0`), when bits 30 and 31 of `SIO_IN` are both `0`, so `mem32[SIO_IN]` always fits in a 31-bit small integer (`0` heap bytes allocated).
   - As a result, `step_cycle()` allocates **zero** heap memory and runs without GC clock stalls.

---

### 3.5 Memory Map, Console Bridge, and Cycle-Scaled Timer

The 6809E sees a 64 KB address space backed by `ram = bytearray(65536)`:

- **`$0000 .. $FEFF` — RAM and Preloaded OS-9 ROM Modules:**
  Reads and writes access `ram[addr]` directly. At boot, `load_rom()` packs the ROM modules immediately below `$FF00` (`$7AB5..$FEFF` with Basic09, or `$D4DE..$FEFF` without Basic09).
- **`$FF00 .. $FF03` — Turbo9Sim Console and Timer Peripheral:**
  Shared by Turbo9OS's `scvt` terminal driver and `tk` clock module:
  - **`$FF00` (`IO_TX`)**: Writing transmits a 7-bit ASCII byte (`val & 0x7F`) to `sys.stdout`. Because OS-9 emits `CR + LF` (`0x0D, 0x0A`) while MicroPython's USB CDC console already expands `LF` into `CR + LF`, `0x0D` (and `0x00` NUL padding) is skipped so Thonny's Shell pane never prints double blank lines.
  - **`$FF01` (`IO_RX`)**: Reading returns the buffered input byte `io_rx`, clears `IRQ_RX` (`&= ~IRQ_RX`), and immediately updates `/IRQ`.
  - **`$FF02` (`IO_STAT`)**: Bit 0 (`IRQ_TIMER = 0x01`) indicates a timer tick is pending; Bit 1 (`IRQ_RX = 0x02`) indicates a console byte is waiting. Uses hardware **write-1-to-clear** convention (`io_stat &= ~(val & (IRQ_TIMER | IRQ_RX))`).
  - **`$FF03` (`IO_CTRL`)**: Interrupt-enable mask matching `IO_STAT`'s bits.
- **`$FFF0 .. $FFFF` — Read-Only 6809 Hardware Vectors:**
  Preloaded in `ram[$FFF0..$FFFF]`, with writes ignored in `bus_write()` so user code cannot overwrite interrupt or reset vectors.

Three subtle details make interactive OS-9 responsive under Thonny:

1. **Combinational `/IRQ` release (`sync_irq()`):** In real hardware, AND/OR gates compute `/IRQ` continuously from `(io_stat & io_ctrl) != 0`. Calling `sync_irq()` immediately whenever `io_stat` or `io_ctrl` changes releases `/IRQ` on the exact bus cycle that acknowledges an interrupt — *before* the 6309E executes `RTI` — preventing phantom re-interrupts.
2. **Cycle-scaled tick timer (`TICK_CYCLES = 4096`):** On a 1 MHz 6809, a 60 Hz wall-clock tick fires every 16,667 bus cycles (<2% ISR overhead). At MicroPython's ~23 kHz bus clock (~390 cycles per 17 ms), a 17 ms wall-clock interrupt would spend >80% of all CPU cycles inside OS-9's timer ISR! Firing `IRQ_TIMER` once every `4,096` bus cycles keeps timer ISR overhead under 7% while preserving preemptive timeslicing and toggling the onboard LED (~2 Hz heartbeat).
3. **Flow-controlled, non-blocking console input (`poll_console()`):** When you submit a line in Thonny, Thonny sends the whole line at once ending in `LF` (`0x0A`), whereas OS-9 expects `CR` (`0x0D`) and has only a 1-byte receive register at `$FF01`. `poll_console()` leaves queued bytes inside MicroPython's USB buffer until `(io_stat & IRQ_RX) == 0`, checks `events[0][1] & select.POLLIN` explicitly (so USB hangup flags never block `read(1)`), reads a single raw byte via `sys.stdin.buffer.read(1)` (avoiding UTF-8 multi-byte waits), and translates `LF` → `CR` (collapsing `CRLF`).

---

### 3.6 Dynamic ROM Packing and Hardware Reset

- **Size-independent ROM loader (`load_rom()` & `place_rom_below()`):**
  Rather than hardcoding module byte lengths, `load_rom()` starts a cursor at `IO_BASE` (`$FF00`) and packs each enabled Base64 image downward (`BASIC09_B64` first when `INCLUDE_BASIC09` is `True`, then `TURBO9OS_B64`). Each image is decoded, copied into `ram[base:top]`, and garbage-collected before decoding the next, so peak temporary heap usage is limited to a single module and replacement ROM images of slightly larger or smaller sizes require zero constant adjustments. `load_rom()` then verifies the OS-9 `$87CD` module sync word at `begin` and computes the 6809 `RESET` vector (`$FFFE..$FFFF`) from the `kernel` module's big-endian entry offset at `begin + 9..10`.
- **Dynamic-CMOS HD63C09E reset (`reset_cpu()`):**
  1. `main()` prints the startup banner *before* calling `reset_cpu()` so USB serial transmission never pauses `E` and `Q` after the CPU exits reset.
  2. The HD63C09E has dynamic internal logic: asserting `/RESET` while `E` and `Q` are stopped does nothing. Furthermore, experiments on live hardware showed that when OS-9 sits idle at `TOS:` inside `CWAI` (`0x3C`, *Clear CC and Wait for Interrupt*) and clocks are stopped for several seconds (for instance, after clicking **Stop** in Thonny), internal latches can decay into a bus-wedged state that `/RESET` alone fails to clear unless `/HALT` is asserted alongside it.
  3. Holding **both `/RESET` and `/HALT` low** for `RESET_CYCLES = 256` `idle_cycle()`s and releasing both lines together into `run_machine()` resets the HD63C09E reliably into 6809E compatibility mode on every cold or warm run.

---

### 3.7 Measured Timings on Live Hardware (`RP2350B` + `HD63C09E`)

Measured on a TFR/911H running MicroPython `v1.29.0` (`pico2b`) over `/dev/ttyACM0`:

| Operation | With `@micropython.native` | Plain Bytecode (no decorator) |
|---|---|---|
| Cold boot to `TOS:` (`INCLUDE_BASIC09 = True`, `$7AB5..$FEFF`) | **14.6 – 16.1 s** | **18.5 s** |
| Cold boot to `TOS:` (`INCLUDE_BASIC09 = False`, `$D4DE..$FEFF`) | **~13 s** | **16.6 s** |
| `mfree` command at `TOS:` | **6.2 – 6.6 s** | **7.2 – 7.8 s** |
| `mdir` / `procs` commands at `TOS:` | **~7.5 s** | **9.3 – 9.7 s** |
| Free MicroPython heap after ROM load (Thonny `raw_paste`) | **`339 KB`** | **`341 KB`** |
