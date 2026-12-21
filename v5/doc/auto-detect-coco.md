# Host Machine Auto-Detection on Centipede 32z (`tfr9/v5`)

How Centipede 32z automatically distinguishes a real **CoCo 3** from a **CoCo 2** (and USB-only / CoCo 1 / Dragon hosts) before `.pak` scripts run, plus the hardware edge cases and limitations around it.

---

## 1. Why Auto-Detection Matters

A single Centipede 32z board can be plugged into a **CoCo 1**, **CoCo 2**, **CoCo 3**, (potentially **Dragon 32/64**), or powered standalone over **USB-only**. Meanwhile, many `.pak` archives (`coco3-basic.pak`, `coco3-hdbdos-sdc.pak`, `coco3-hdbdos-becker.pak`, `coco3-nitros9-l2.pak`, `coco3-nitros9-eou.pak`, `h-coco3-nitros9-eou.pak`, `jamesbrown.pak`, `foggy-jamesbrown.pak`, `on23-fdc.pak`, `on23-centiscope.pak`) are **universal** — the same `.pak` runs on `tfr911h`, on a real CoCo 2, and on a real CoCo 3.

Those hosts require fundamentally different bus behavior on Centipede 32z:

| Host | Phase 1 (`TCL>` console) | Phase 2 (Runtime engine) | `SLENB#` usage |
|---|---|---|---|
| **CoCo 2** | Active `gspoon` PMODE4 video/keyboard console (`JMP $7E7E` takeover) | `gerbil_sam64k` or `gerbil_gime` ("Become CoCo 3") | Full bus takeover on most reads |
| **CoCo 3** | Passive USB-only `TCL>` (CoCo held in `HALT#` + `RESET#`) | `gerbil_io` or `gerbil_fdc` (real GIME/RAM/video, cartridge I/O + ROM only) | Off (`$C000-$DFFF`, `$FF40-$FF8F`), selective Phase 2 `SLENB#` only for PIA0 key injection / one-shot `$8C1E -> $08` cold-boot intercept |
| **CoCo 1 / non-`SLENB#`** | Passive USB-only `TCL>` (fallback when `gspoon` does not sync) | Passive engines (`gerbil_centiscope`, `gerbil_fdc`) | Off |
| **USB-only (no CoCo)** | Passive USB-only `TCL>` | — (waits for E clock) | Off |

Without Phase 1 auto-detect, two things broke on a real CoCo 3:
1. **Phase 1 hang:** After `--just-reflash` or `restart(27)` (used by `-just-diagnose-rp2350b`, `-just-inject`, and interactive USB `TCL>`), Core 1 spun forever in `gspoon::Synchronize7E()` waiting for a CoCo 2 `SLENB#` takeover that never succeeds on a CoCo 3. Core 0 never started `BackgroundSpoonFeeder()`, so PicoRPC `inject` timed out.
2. **Wrong engine selected:** Running `./tether.sh build/paks/coco3-hdbdos-sdc.pak` without an explicit `coco3` argument defaulted to `on coco2` (`gerbil_gime`), which cannot run on a real CoCo 3.

---

## 2. How Auto-Detect Works

Detection happens in **three layers** across Core 1 SRAM and Core 0:

### Layer 1: Passive Reset-Vector Probe (`probe_reset_vector_sram`)

Firmware: `firmware/products/centipede32z/main.cpp`.

1. **Hold the CoCo cleanly in reset across RP2350 startup:**
   `main()` pulls `G_HALT#` and `G_RESET#` low before the 720 ms startup LED blink and keeps them low through LittleFS/Tcl initialization and `gerbil_program_init()`. `pio0` SM 0 is immediately disabled (`pio_sm_set_enabled(pio0, 0, false)`) so `SLENB#` and `D0..D7` remain high-Z inputs.
2. **Check for a running E clock (`detect_e_clock_sram`):**
   Core 1 samples `G_EBAR` (GPIO 21) via `sio_hw->gpio_in` for ≥ 16 transitions.
   - If absent (board unplugged or CoCo switched off), Core 1 sets `spoon_has_work = true` so USB `TCL>` starts immediately, and polls in the background until E clock appears.
3. **Passively observe the 6809E/6309E hardware reset vector on `A0..A15`:**
   When E clock is present, Core 1 runs `probe_reset_vector_sram(250000u)` (up to ~280 ms at 0.895 MHz) with `pio0` SM 0 **disabled**:
   - Releases `G_HALT#`, delays briefly, then releases `G_RESET#`.
   - Synchronizes on each rising edge of `E` (`G_EBAR` falling `1 -> 0`), waits ~100 ns for settling, and reads `sio_hw->gpio_in` (control pins) and `sio_hw->gpio_hi_in & 0xFFFF` (`A0..A15`).
   - While `G_RESET#` is still low (charging through the CoCo's RC reset circuit), clears `saw_fffe = false` and ignores the cycle.
   - Once `G_RESET#` is high and `R/W = 1` (read):
     - Seeing `abus == 0xFFFE` sets `saw_fffe = true`.
     - The first subsequent read in `$8000–$FEFF` is the **16-bit reset target PC** driven by the CPU onto `A0..A15` as it fetches its very first instruction from ROM!
   - Immediately re-asserts `G_HALT#` and `G_RESET#` low so the CoCo stays parked while Core 0 runs `TCL>` / `run.tcl`.

#### Recognized Reset Vectors

| First ROM Fetch after `$FFFE` | Hardware | Phase 1 Action | `$default_host` |
|---|---|---|---|
| **`$8C1B`** | **CoCo 3** (Super Extended Color BASIC / GIME startup) | Sets `g_passive_boot = true`; skips `gspoon` completely (never drives `SLENB#` or `D0..D7`) | `"coco3"` |
| **`$A027`** | **CoCo 1 / CoCo 2** (Color BASIC cold start) | Pulses `RESET#` ~2 ms, starts `gspoon` (`TrySynchronize7E`); falls back to passive if sync times out | `"coco2"` |
| **`$B3B4`** | **Dragon 32 / 64** *(future)* | Falls through to `gspoon` / passive fallback | `"coco2"` *(currently)* |
| **`$0000`** | **Timeout / USB-only / `RESET#` held** | Falls back to passive USB `TCL>` if E absent or `gspoon` times out | `"coco2"` |

**Why watch `A0..A15` instead of `D0..D7`?**
- No data-bus settling race or duplicate `$FFFE` read glitches while the CPU exits reset.
- Completely passive: `pio0` SM 0 is off, so `SLENB#` and `D0..D7` are never driven on a CoCo 3.
- Faster on CoCo 3: finishes as soon as the reset capacitor rises (~20–80 ms), vs waiting out a 110 ms `gspoon` timeout.

### Layer 2: Bounded `gspoon` Sync Fallback (`TrySynchronize7E`)

Firmware: `firmware/products/centipede32z/gspoon.h`, `firmware/products/centipede32z/main.cpp`.

If `probe_reset_vector_sram()` returns `$A027` (or another non-`$8C1B` vector) and `g_passive_boot` is not set:
- Core 1 resets `pio0` SM 0, releases `G_RESET#` and `G_HALT#`, and calls `gspoon::SpoonfeedConsoleOnReset()`.
- `TrySynchronize7E(100000u)` tries to sync on two consecutive `JMP $7E7E` loops within 100,000 bus cycles (~110 ms).
  - On a real **CoCo 2**, sync succeeds in < 0.02 ms and the PMODE4 screen comes up normally.
  - On a **CoCo 1** (or a CoCo 2 with a poor `SLENB#` cartridge contact), it times out cleanly, stops `pio0` SM 0, executes `mov pindirs, null side 0` to release `D0..D7` and `SLENB#` back to inputs, re-asserts `G_HALT#`/`G_RESET#` low, sets `g_passive_boot = true`, and starts USB `TCL>`.
- In `BackgroundSpoonFeeder()`, when `g_passive_boot` is true, both the PMODE4 splash screen and the CoCo 2 keyboard-hold scan (`console::poke(0xFF02)` / `console::peek(0xFF00)`) are skipped, and fresh boots default to `boot_mode = 27` (stay in USB `TCL>` REPL).

### Layer 3: Phase 2 Runtime Cross-Check (`FG2BG_HOST_DETECTED`)

Firmware: `firmware/engines/gerbil_guts.h`, `firmware/products/centipede32z/ports_cmd.h`.

1. **Pre-launch check (`centipede_prepare_launch_on_core0`):** If Phase 1 detected `$8C1B` (real CoCo 3) and the selected target still uses a CoCo 2 `SLENB#` takeover engine (`gerbil_sam64k`, `gerbil_gime`, or `gerbil_gep9`), Core 0 prints a warning over USB.
2. **Runtime check (`gerbil_io_foreground` / `gerbil_fdc_foreground`):** After `bye` releases `HALT#`/`RESET#`, the active CoCo 3 engines also watch the first ROM fetch after `$FFFE` and report `FG2BG_HOST_DETECTED` to Core 0:
   ```
   [host-detect: reset PC=$8c1b -> coco3 (configured: on coco3)]
   ```
   and print a warning if the live reset vector disagrees with the configured `on <host>`.

---

## 3. How Tcl & `.pak` Scripts Use It

Firmware: `firmware/lib/tcl/tcl_commands.h`.

Three global Tcl variables are populated in `register_tcl_commands()`, refreshed in `BackgroundSpoonFeeder()` once Core 1 finishes probing, and refreshed again in `launch_cmd()` right before sourcing `$pak_dir/run.tcl`:

| Variable | Values | Meaning |
|---|---|---|
| `$board` | `"tfr911h"` or `"centipede32z"` | Which RP2350B board firmware is running |
| `$default_host` | `"tfr911h"`, `"coco2"`, or `"coco3"` | Recommended `on <host>` for this board + detected CoCo |
| `$detected_reset_pc` | 4-digit hex (e.g. `"8c1b"`, `"a027"`, `"0000"`) | Raw reset target PC seen in Phase 1 (`"0000"` on `tfr911h` or USB-only) |

Universal `.pak` `run.tcl` scripts use a backwards-compatible pattern (safe even on older firmware that lacks `$default_host`):

```tcl
if {[info exists default_host]} { set host $default_host } elseif {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
}
```

You can inspect what Centipede detected at any time from the host:

```sh
./tether.sh -just-inject 'echo $board $default_host $detected_reset_pc'
# On a real CoCo 3: centipede32z coco3 8c1b
# On a real CoCo 2: centipede32z coco2 a027
```

Explicit command-line arguments (`./tether.sh build/paks/coco3-basic.pak coco3`) still override `$default_host`, and `tether` also sets `BOOT_REQ_FLAG_PASSIVE` when `coco3` is in `argv` or `passive_boot = 1` is in `manifest.txt`.

### Manual Overrides & Cold/Warm Boot Control

| Argument | Effect |
|---|---|
| `coco3` | Forces `on coco3` (`gerbil_io`/`gerbil_fdc`/`gerbil_centiscope`) and sets `BOOT_REQ_FLAG_PASSIVE` (skips `gspoon` even if auto-detect saw a custom ROM vector or timed out). |
| `coco2` | Forces `on coco2` on multi-host packs (`coco3-*`, `jamesbrown`, `on23-*`). |
| `-passive` *(tether flag)* | Forces `BOOT_REQ_FLAG_PASSIVE` without changing `$host` (safe for CoCo 1 or modified buses). |
| `cold` | Sets `Config(cold_boot) = 2`: forces a DRAM-proof hardware cold boot on pak launch **and** re-arms on every physical CoCo 3 RESET button press. On instruction #2 after RESET (`$8C1D: LDA #$0A; STA >$FF90; CLR >$FFDE; JMP >$C000`), Core 1 overrides the single ROM byte `$8C1E` from `$0A` to `$08` (`MMUEN=0, MC3=1, 16K int + 16K ext ROM`) via Phase 2 `SLENB#`, diverting `$8C25 JMP >$C000` into an 11-byte SRAM stub (`ORCC #$50; CLR >$FEED; CLR >$0071; JMP >$8C1B`) before restoring real `$8C1E` and real cartridge ROM. Runs with zero reliance on MMU state, stack, `CART#`, or `$010F`/`$FEF4` vectors left in CoCo 3 DRAM by prior games/OSes. |
| `warm` | Sets `Config(cold_boot) = 0`: skips the `$8C1E -> $08` cold-boot stub so the CoCo 3 performs a normal warm start (preserving BASIC RAM across launch). |
| *(default)* | `Config(cold_boot) = 1`: runs the one-shot `$8C1E -> $08` → 11-byte `$C000` cold-boot stub on pak launch so switching `.pak` ROMs or restarting after a game always cold-boots cleanly (instead of warm-starting to `OK` or hanging on trashed DRAM), while subsequent physical RESET presses remain normal warm resets. |

---

## 4. Issues, Edge Cases, and Snags for the Unwary

### 4.1 CoCo 1 vs CoCo 2 Ambiguity (`$A027`)
Both CoCo 1 and CoCo 2 execute Color BASIC starting at **`$A027`**, so the reset vector alone cannot distinguish them.
- **Current behavior:** After seeing `$A027`, Centipede tries `gspoon::TrySynchronize7E(100000u)`. A CoCo 2 syncs immediately; a CoCo 1 (or any host where `SLENB#` takeover fails) times out in ~110 ms and falls back cleanly to passive USB `TCL>`.
- **Caveat:** `$default_host` stays `"coco2"` after a `TrySynchronize7E` timeout. That is right for `on23-centiscope.pak` / `on23-fdc.pak`, but a CoCo 1 cannot run CoCo 2 `SLENB#` engines (`gerbil_sam64k` / `gerbil_gime`). Distinguishing CoCo 1 vs CoCo 2 cleanly would require either checking the Color BASIC ROM version byte or marking `g_gspoon_failed` separately.

### 4.2 Custom / Patched Internal ROMs
Auto-detect relies on standard Tandy ROM reset vectors (`$8C1B` for CoCo 3, `$A027` for CoCo 1/2).
- If a CoCo 3 has a modified internal ROM whose reset vector is *not* `$8C1B`, `probe_reset_vector_sram()` will not classify it as CoCo 3; `TrySynchronize7E` will still save Phase 1 from hanging, and passing `coco3` explicitly (`./tether.sh build/paks/coco3-basic.pak coco3`) overrides `$default_host`.
- Conversely, a CoCo 2 with a custom ROM whose reset vector happens to be `$8C1B` (extremely unlikely) would be misclassified as CoCo 3 unless `coco2` is passed explicitly.

### 4.3 CoCo 3 `RESET#` RC Capacitor Rise Time
Unlike a CoCo 2 (where `RESET#` rebounds quickly), the CoCo 3's reset supervisor RC circuit takes **~10–80 ms** to charge back above logic-high after Centipede releases `G_RESET#`. Several subtleties follow directly from this:
1. **Probe timeout budget:** `probe_reset_vector_sram(250000u)` allows ~280 ms at 0.895 MHz — enough margin for slow RC charge times across different CoCo 3 boards and aged capacitors.
2. **Ignoring pre-reset cycles:** While `G_RESET# == 0`, `probe_reset_vector_sram()` forces `saw_fffe = false` and skips sampling so floating/reset-state addresses cannot trigger a false detection.
3. **CoCo 2 engines after passive boot:** CoCo 2 `SLENB#` engines (`gerbil_sam64k` / `gerbil_gime` in `gerbil_guts.h`) treat `G_RESET# == 0` on any cycle as "user pressed the physical RESET button" and immediately reboot the RP2350B (`FG2BG_HOST_RESET`). On a CoCo 3 where passive boot held `G_RESET#` low until `bye`, launching a CoCo 2 engine immediately trips `FG2BG_HOST_RESET` while the RC cap is still charging! CoCo 3 engines (`gerbil_io`, `gerbil_fdc`) instead treat `G_RESET# == 0` as a normal CoCo reset (re-initializing cartridge/FDC/GIME shadow state without rebooting the Pico).
4. **Why `rp2350b` diagnostic reports `G_RESET# DRV_LOW` on CoCo 3:** In `firmware/lib/devices/rp2350b_diag.h`, `RunFullProbe()` releases all 48 GPIOs to inputs and waits only 30 µs before sampling. Because passive Phase 1 was holding `G_RESET#` low, the CoCo 3's reset capacitor is still near 0 V during the 1 ms diagnostic burst, so GP31 reports `DRV_LOW` — this is completely normal and actually beneficial (the 6809E stays parked during the electrical probe).

### 4.4 CoCo Powered On *After* Centipede Boots (USB-Only Start)
If Centipede boots while the CoCo is powered off (or unplugged):
- Core 1 starts USB `TCL>` immediately with `$default_host = "coco2"` and `$detected_reset_pc = "0000"`, while polling `detect_e_clock_sram()` in the background.
- When the CoCo is later powered on, Core 1 sees E clock, runs `probe_reset_vector_sram()`, and updates `g_boot_detected_reset_pc`.
- Running `launch <pak>` refreshes `$default_host` and `$detected_reset_pc` before `run.tcl` executes. However, if you type `echo $default_host` directly at an already-open interactive `TCL>` prompt (without running `launch` or restarting), the Tcl variable still holds its initial value until `launch` refreshes it.

### 4.5 Physical RESET Button Held During Boot
If the user holds down the CoCo's physical RESET button while Centipede boots, `G_RESET#` stays low for the entire ~280 ms probe window, so `probe_reset_vector_sram()` times out with `$detected_reset_pc = "0000"`. On a CoCo 3, `TrySynchronize7E` then also times out (~110 ms) and falls back cleanly to USB `TCL>` rather than wedging.

### 4.6 CPU Type (Motorola 6809E vs Hitachi 6309E) Is *Not* Auto-Detected
Reset-vector probing identifies the **host machine's ROM** (`$8C1B` vs `$A027`), **not** whether the socketed CPU is a 6809E or a 6309E:
- Both 6809E and 6309E CoCo 3s boot from `$8C1B`.
- Choosing `coco3-nitros9-eou.pak` (6809, universal) vs `h-coco3-nitros9-eou.pak` (6309-only, `h-` prefix) remains explicit.
- *(Note: Detecting 6309E passively on a real CoCo 3 cartridge port is non-trivial without executing a probe instruction like `LDMD`/`CLRD` or observing cycle-count differences on specific opcodes — which requires active bus injection.)*

### 4.7 Double-Speed Poke (`$FFD9`) & Soft Reset
- After a hardware `RESET#` pulse (which `main()` always asserts for ≥ 720 ms), both SAM and GIME always reset to **0.895 MHz** standard speed. Therefore `probe_reset_vector_sram()` always runs at 0.895 MHz (where 250 MHz RP2350B has ~280 CPU cycles per E cycle — plenty of margin for bit-banged E-edge polling in SRAM).
- If a future change ever skips the initial `RESET#` pulse on a CoCo 3 already running at 1.79 MHz, `probe_reset_vector_sram()` would not see `$FFFE` anyway (the CPU wouldn't reset).

### 4.8 Multi-Pak Interface (MPI) and Companion Cartridges
If Centipede 32z is installed in an MPI or Y-cable alongside another cartridge:
- An autostart cartridge asserting `CART#` does **not** change the initial `$FFFE/$FFFF` reset vector (the CoCo still fetches `$8C1B` or `$A027` first, and only checks `CART#` later inside BASIC init), so reset-vector detection still works.
- However, any companion device that interferes with `SLENB#`, `RESET#`, or `$C000–$DFFF` during boot may affect `gspoon` or Phase 2 operation.

### 4.9 Extra Reset Pulse on CoCo 2 (and `on23-centiscope.pak`)
- On a **CoCo 2**, `probe_reset_vector_sram()` briefly releases `RESET#` to see `$A027` (~5–30 ms), then re-asserts `RESET#` for ~2 ms before starting `gspoon`. On a CoCo 2 the reset capacitor discharges in microseconds, so ~2 ms is ample, and total added boot time is negligible (~10–30 ms).
- On **`on23-centiscope.pak`**, the Phase 1 probe runs *before* `run.tcl` and then holds `HALT#` + `RESET#` low again until `bye`, so the CentiScope capture still begins cleanly at cold-boot `$FFFE/$FFFF` while also getting accurate `$default_host`.
- **Testing checklist:** Whenever `centipede_core1_entry()` or `probe_reset_vector_sram()` is changed, verify:
  1. `make centipede32z tfr911h check-core1` reports **`0 flash call(s) from SRAM functions`** (everything Core 1 calls must remain `IN_RAM`).
  2. Real **CoCo 3**: `--just-reflash`, `--just-ping`, `-just-inject 'echo $default_host $detected_reset_pc'` → `coco3 8c1b`, `-just-diagnose-rp2350b` → `PASS`, and `./tether.sh build/paks/coco3-hdbdos-sdc.pak` (no `coco3` arg) boots `gerbil_io`.
  3. Real **CoCo 2**: `--just-reflash`, PMODE4 splash + `TCL>` console appears, `-just-inject 'echo $default_host $detected_reset_pc'` → `coco2 a027`, and `./tether.sh build/paks/coco2-basic.pak` / `coco3-basic.pak` boot `gerbil_sam64k` / `gerbil_gime`.
  4. **Unplugged (USB-only)**: USB `TCL>` responds immediately without waiting for E clock.
