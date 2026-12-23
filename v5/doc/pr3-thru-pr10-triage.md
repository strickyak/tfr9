# Triage of GitHub Pull Requests #3–#10 (`strickyak/tfr9`)

*Reviewed against `v5` (`work` @ `7c6d667`) on 2026-12-23.*

All eight open PRs (#3–#10) were opened against legacy trees (`v3/` or `v4/centipede-32z/` on `main`) before our recent `v5/` rewrite and `.pak` architecture. **None of them can be merged as-is into `v5/`**, and **most have been superseded or already fixed in `v5/`**. However, auditing them directly against the `v5/` codebase turned up **one live 1-byte bug still in `v5/` (PR #10)**, **several high-value web-viewer enhancements worth porting (PR #8)**, and **one real untethered `/fd` LittleFS write bug (PR #7)**.

---

## Executive Triage Summary

| PR | Author | Target Tree | Summary | Status in `v5` | Priority / Recommendation |
|---|---|---|---|---|---|
| **#10** | RichStephens | `v4/centipede-32z` | Keep `$FF22` PB2 (RAM size) an input (`$FA` vs `$FE`) so CoCo keys `F,N,V,6,.` aren't corrupted in `gspoon` | **STILL A BUG in `v5`** (`gspoon.h:38` still has `0xfe`) | **P0 — Port to `v5` now** (1-byte fix, zero risk), then close PR |
| **#8** | RichStephens | `v4/centipede-32z/tether` | Web viewer zoom, RGB/CMP palette, `$FF9F` scroll, all PMODEs, CoCo 3 status hint, `/disks` hot-swap UI, test `.bas` files | **Partially done in `v5`** (PMODEs, `$FF22`, 64-color RGB, 2M RAM, `$FF9F` text); **still missing:** `$FF9F` in HSCREEN, zoom/scaling, RGB/CMP toggle, `/disks` UI, CoCo 3 trace hint | **P1 — Cherry-pick high-value pieces to `v5/host/cmd/tether/`**, then close PR |
| **#7** | RichStephens | `v4/centipede-32z` | In-place LittleFS `/fd` sector writes (`lfs_file_overwrite`, ~55 ms vs 1.3 s COW timeout) | **STILL A BUG in `v5` for `/fd`** (unnoticed in tethered `.pak`s which use `/pak/rw` over USB) | **P2 — Keep in backlog for untethered `/fd`** (port when untethered flash disks are prioritized), close v4 PR |
| **#4** | wdathing | `v4/centipede-32z` | FujiNet Becker port (`$FF41/$FF42`) + UART0 RX IRQ + HDB-DOS + `IN_RAM` template fix + `menu.h` `[` hotkey fix | **95% superseded & surpassed in `v5`** (`becker.h`, `foggynet`, HDB-DOS paks, `check-core1-sram.sh`); tiny `menu.h` `[` parser edge case remains | **P3 — Close as superseded by `v5`** (optionally port 3-line `menu.h` fix) |
| **#5** | RichStephens | `v4/centipede-32z` | Real CoCo 3 `gspoon` via `$FFF0-$FFFF` + GCC 14 `IN_FLASH` fix + flicker-free `menu.h` repaint | **Superseded by `v5`** (auto-detect `$8C1B`, passive USB `TCL>`, `IN_FLASH` fixed); `$FFF0-$FFFF` technique only needed for future untethered CoCo 3 screen menu | **P3 — Close as superseded by `v5`** (save `$FFF0-$FFFF` note for future untethered CoCo 3 UI) |
| **#9** | RichStephens | `v4/centipede-32z` | Select floppy Drive 3 with `$FF40` bit 6 (not bit 3 motor) and don't treat it as Side 2 | **ALREADY FIXED in `v5`** (`firmware/lib/devices/floppy_geom.h` + `floppy_geom_test`) | **P4 — Close as already fixed in `v5`** |
| **#6** | RichStephens | `v4/centipede-32z` | Disk BASIC 1.1 & FDC on a real CoCo 3 (including 1.79 MHz) | **FULLY SUPERSEDED in `v5`** (`gerbil_io`, `gerbil_fdc`, `on23-fdc.pak`, `coco3-basic.pak`, OS-9 L2 1.79 MHz) | **P4 — Close as superseded by `v5`** |
| **#3** | DrPitre | `v3/` + root `go.mod` | Fix `v3` macOS build (`eval` for `time()`, `nitros9/lib/` copy, `gorilla/websocket` in `go.mod`) | **Obsolete** (`v3/` is deprecated; `v5` has POSIX `check-sh`, `v5/host/go.mod` with `gorilla/websocket`, and self-contained `.pak`s) | **P4 — Close as obsolete (`v3` deprecated)** |

---

## Detailed Per-PR Review

### PR #3 — Fix v3 build on macOS and against current nitros9 layout
- **Author / Date:** `DrPitre` (Boisy Gene Pitre) — 2026-08-11
- **Target Version:** `v3` (`go.mod`, `go.sum`, `v3/create-nitros9disk.sh`, `v3/make-all-905-both_1_2.sh`)
- **What it does:**
  1. Wraps `time() { "$@"; }` fallback in `eval` so macOS `/bin/sh` (bash) does not choke on `time` as a reserved word at parse time.
  2. Copies `libalib.a`/`libcoco.a`/`libnet.a` from current `nitros9/recipes/*/floppy/.lib/` into legacy `nitros9/lib/`.
  3. Adds missing `github.com/gorilla/websocket` entry to root `go.mod`/`go.sum`.
- **Still an issue in `v5`?** **No.** `v3/` is deprecated (`v3.decprecated/`). In `v5/`:
  - `v5/host/go.mod` already pins `github.com/gorilla/websocket v1.5.3`.
  - All `v5/` shell scripts follow POSIX `sh` and are gated by `make check-sh` (`AGENTS.md` Rule Five).
  - Prebuilt macOS `tether.mac-arm64.exe` and `tether.mac-amd64.exe` binaries ship in releases.
- **Priority:** **P4 (Close / Obsolete).** Thank Boisy for the macOS portability fixes and explain that `v3/` is retired in favor of `v5/`.

---

### PR #4 — Centipede 32z: FujiNet becker port + HDB-DOS, selectable from the Tcl menu
- **Author / Date:** `wdathing` — 2026-10-07
- **Target Version:** `v4/centipede-32z` (10 files)
- **What it does:**
  1. Bridges `$FF41/$FF42` Becker port to FujiNet on UART0 (GPIO 12/13, 921,600 baud) with Core 0 UART RX IRQ draining into cross-core FIFOs.
  2. Serves HDB-DOS at `$C000` in place of Disk 1.1 (`hdbdos3_rom.h`), selectable from `rc/mode1.tcl` or Hold `F` (`rc/mode70.tcl`).
  3. Adds `/rc/local.tcl` sourcing from `rc/init.tcl`.
  4. **Critical bug discovery:** Identified that GCC ignores `IN_RAM` on C++ class template member functions, silently placing `DoCoco64k`/`DoCoco128k` I/O handlers in Flash and causing XIP misses / corrupted `DSKCON` pointers.
  5. Fixes `menu.h` hotkey parser so `[` + hotkey is matched instead of scanning inside `/fd/f[0123]`.
  6. Notes hardware VBUS power drop (`1.68V`) when powered only from the CoCo cartridge port without USB.
- **Still an issue / already done in `v5`?**
  - **Already done & surpassed in `v5`:**
    - `firmware/lib/devices/becker.h` implements full `$FF41/$FF42` Becker port with highest-priority NVIC (`0x00`) UART0 RX IRQ at 1/8 FIFO, auto-scan diagnostics (`--just-diagnose-fujinet`), AND USB-simulated `foggynet`.
    - `coco2-hdbdos-becker.pak`, `coco3-hdbdos-becker.pak` (both USB `foggynet` and physical `hat` modes), `jamesbrown.pak`, and `foggy-jamesbrown.pak` ship in every release.
    - `scripts/check-core1-sram.sh` (`make check-core1`) and `scripts/check-no-lambda-io.sh` statically guarantee 0 flash calls from Core 1 SRAM on every build.
  - **Minor leftover in `v5`:** `firmware/lib/tcl/menu.h:165-175` still scans inside any `[...]` pair for `hotkey`, so a template containing `[0123]` could misfire. Very low impact now that `.pak`s replaced the interactive Tcl menu for normal usage.
- **Priority:** **P3 (Close / Superseded by `v5`).** Credit `wdathing` — both the `IN_RAM`-on-templates catch and the Core 0 UART0 RX IRQ architecture are built into `v5`. Optionally cherry-pick the 3-line `menu.h` `[` + hotkey match if `menu.h` is ever edited.

---

### PR #5 — Centipede 32z: make `FOR_COCO3` work on a real CoCo 3
- **Author / Date:** `RichStephens` — 2026-11-03
- **Target Version:** `v4/centipede-32z` (7 files)
- **What it does:**
  1. Makes the on-CoCo `gspoon` PMODE4 Tcl menu work on a real CoCo 3 by feeding `$FFF0-$FFFF` (`LDD #x / STB addr / JMP $FFF0`) instead of `$7E7E` (because CoCo 3 GIME routes `$7E7E` to motherboard RAM, never the cart), holding `HALT#` between accesses.
  2. Launches into a passive bus-watch loop so `IOReaders` don't fight the CoCo 3's real GIME (`$FF90..`).
  3. Fixes GCC 14 `IN_FLASH` section type conflict, fixes `centiscope-firmware/gerbil.pio`, corrects `gerbil.pio` drive-flag comments, and makes `menu.h` repaint only changed fields instead of clearing the screen.
- **Still an issue / already done in `v5`?**
  - **Superseded in `v5`:** `v5` auto-detects a real CoCo 3 at boot via its `$8C1B` hardware reset vector (`probe_reset_vector_sram`), runs Phase 1 `TCL>` passively over USB without needing a compile-time `FOR_COCO3` build, and has dedicated `gerbil_io`, `gerbil_fdc`, and `on23-centiscope.pak` engines.
  - **GCC 14 `IN_FLASH`:** Already fixed in `v5` (`#define IN_FLASH` in `firmware/products/centipede32z/main.cpp:19`).
  - **Still useful reference:** Feeding `$FFF0-$FFFF` during `gspoon` is a clever hardware discovery worth remembering if we ever want an **untethered** on-screen menu on a real CoCo 3. Flicker-free `menu.h` field repaint is a nice minor polish item.
- **Priority:** **P3 (Close / Superseded by `v5`).** Thank Rich for the detailed CoCo 3 GIME bus analysis (which aligns directly with `v5`'s passive CoCo 3 architecture).

---

### PR #6 — Centipede 32z: Disk BASIC and floppies on a real CoCo 3
- **Author / Date:** `RichStephens` — 2026-11-03
- **Target Version:** `v4/centipede-32z` (stacked on PR #5)
- **What it does:**
  1. Serves `disk11` ROM at `$C000-$DFFF` while `TY=0` and `$FF90` MC bits route `$C000-$DFFF` to the cart (tracking `$FF90`, `$FFDE`, `$FFDF`).
  2. Answers `$FF40-$FF4F` by address (rather than sampled `SCS#`), verified on a real CoCo 3 including `POKE 65497,0` (1.79 MHz).
  3. Blinks LED25 on FDC commands.
- **Still an issue / already done in `v5`?** **Completely superseded & surpassed in `v5`.**
  - `v5`'s `gerbil_io_foreground` and `gerbil_fdc_foreground` (`gerbil_fdc.pio` zero-push state machine + inline `$FF48-$FF4B` fast path) handle Disk BASIC 1.1, HDB-DOS, FDC, and CoCoSDC on a real CoCo 3 at both 0.895 MHz and 1.79 MHz (`$FFD9`), verified booting NitrOS-9 Level 2 Multi-Vue (`OS9MV80A.DSK`) with zero sector retries.
- **Priority:** **P4 (Close / Fully Superseded by `v5`).**

---

### PR #7 — Centipede 32z: write floppy sectors to flash in place
- **Author / Date:** `RichStephens` — 2026-11-03
- **Target Version:** `v4/centipede-32z` (stacked on PR #5 & #6; touches `floppy.h`, `vfs.h`, `lfs.c`, `lfs.h`, `centipede.cpp`)
- **What it does:**
  1. Fixes two bugs in onboard LittleFS (`/fd`) floppy saves: (a) `floppy.h` never commits/syncs LittleFS writes so changes vanish on reset, and (b) standard LittleFS COW `lfs_file_sync()` rewrites the file tail (~1.3 s/sector on a 161 KB image), exceeding DECB `DSKCON`'s ~1.2 s timeout!
  2. Adds `lfs_file_overwrite()` to vendored LittleFS (`lfs.c`) to erase/program only the affected 4 KB flash block in-place (~51–55 ms/sector) while holding `HALT#` until complete.
- **Still an issue in `v5`?** **YES — still unfixed in `v5` for `/fd` (on-board LittleFS) floppies!**
  - Verified in `v5/firmware/lib/devices/floppy.h:335-345`: `BackgroundFifoFloppyW256` calls `vfs_file_write()` with no `sync` and no in-place overwrite.
  - **Why we haven't hit it in `v5`:** All `v5` `.pak` workflows use `/pak/rw/` over USB (`/pc` host storage), where the PC filesystem commits writes in <1 ms. However, anyone booting untethered from a floppy image stored in onboard LittleFS (`/fd`) will still lose writes on reset.
  - **Tradeoff noted by author:** In-place 4 KB block overwrite sacrifices LittleFS's power-loss atomicity and wear-leveling for that block (acceptable for occasional untethered floppy saves).
- **Priority:** **P2 (Backlog for Untethered `/fd` Support).** Close the `v4` PR with thanks, and log porting `lfs_file_overwrite` (plus `WantsHalt` on `/fd` write busy) to `v5` whenever untethered LittleFS floppy support becomes a priority.

---

### PR #8 — `tether`: viewer scaling, all PMODEs, CoCo 3 palette, `$FF9F` and a disk page
- **Author / Date:** `RichStephens` — 2026-11-04 (updated 2026-11-07)
- **Target Version:** `v4/centipede-32z/tether/` and `v4/centipede-32z/misc/` (12 files, +1,819 / -170 lines, including unit tests `disks_test.go` and `webserver_test.go`!)
- **What it does:**
  1. **Web `/disks` management page:** Hot-swap `/pc` drive 0–3 images live without restarting `tether`, and stage `/fd` flash copies; persists slot assignments in `~/.config/centipede-tether/disk-slots.json`.
  2. **CoCo power & trace status indicator:** Polls `E` clock every 2 s (`System Online` / `System Offline` / `Board not connected`), and on CoCo 3 explicitly tells the user when no write-trace screen updates are arriving!
  3. **Browser viewer UX fixes:** Zoom controls (`-`, `+`, `Fit` remembered in browser), dynamic canvas sizing matching screen mode (fixes `WIDTH 80` pixel loss!).
  4. **Video fidelity fixes:** All 5 PMODEs (`0..4`) in both color sets, `$FF22` color-set fix, dark-green `SCREEN 1,0` background matching XRoar, **RGB vs. Composite (CMP) monitor switch** with all 64 CoCo 3 palette colors, VDG modes honoring CoCo 3 palette, **`$FF9F` horizontal offset & 256-byte virtual rows in BOTH HSCREEN and GIME text**, `--coco3_ram_kb=512`.
  5. **Test programs:** `modes.bas` (all PMODE/SCREEN combos) and `hires.bas` (HSCREEN modes + all 64 palette codes).
- **Already done in `v5` vs. STILL missing in `v5`:**
  - *Already done in `v5/host/cmd/tether/`*: All 5 PMODEs (`GetCoco2GraphicsScreen` GM=0..7), `$FF22` color set (`Pia1OutB()`), 64-color CoCo 3 RGB palette + VDG compat palette (`coco3CompatPalette()`), 128K–2M `Coco3Ram`, and `$FF9F` in GIME **text** mode (`samvdg.go:498`).
  - *Still missing in `v5` and directly worth porting*:
    1. **`$FF9F` horizontal offset & 256-byte row stride in `GetGimeGraphicsScreen()`** (`samvdg.go:355-415` ignores `$FF9F` today — breaks horizontal scrolling in HSCREEN games like `RGSCROLL`!).
    2. **Canvas zoom controls (`-`, `+`, `Fit`) & native resolution sizing** (today `webserver.go` pins `<canvas width="640" height="500">` and `WIDTH 80` text gets scaled awkwardly).
    3. **RGB / Composite (CMP) monitor palette switch** on the web page.
    4. **CoCo 3 "no screen updates arriving" status banner** (directly prevents confusion over the real-CoCo 3 `@@@@@@...` known bug!).
    5. **Live `/disks` hot-swap web page** (very handy for swapping `.dsk` images in drives 0–3 during a running BASIC/SDC session without restarting `tether`!).
    6. **`modes.bas` and `hires.bas`** video regression test programs.
- **Priority:** **P1 (High-Value Cherry-Pick for `v5`).** Cannot merge directly (targets `v4`), but this is a clean, well-tested body of work that should be ported piece-by-piece into `v5/host/cmd/tether/`.

---

### PR #9 — Centipede 32z: select floppy drive 3 with `$FF40` bit 6
- **Author / Date:** `RichStephens` — 2026-11-04
- **Target Version:** `v4/centipede-32z/three/firmware/floppy.h`
- **What it does:** Fixes `$FF40` Drive 3 selection to use bit 6 (`0x40`, when bits 0..2 are 0) instead of bit 3 (motor enable), and prevents bit 6 from also adding a Side-2 offset when Drive 3 is selected (both reads and writes).
- **Still an issue in `v5`?** **NO — ALREADY FIXED in `v5`!**
  - Verified in `v5/firmware/lib/devices/floppy_geom.h:99-120`:
    - `FloppyDriveFromLatch`: checks bits `0x01`, `0x02`, `0x04`, then `0x40 -> 3`.
    - `FloppyComputeLSN`: `uint32_t side = (hnum < 3 && (latch & 0x40)) ? 1u : 0u;` (used by both reads and writes, and unit-tested by `tests/host/floppy_geom_test.cpp`).
- **Priority:** **P4 (Close / Already Fixed in `v5`).**

---

### PR #10 — Centipede 32z: keep `$FF22` PB2 an input
- **Author / Date:** `RichStephens` — 2026-11-05
- **Target Version:** `v4/centipede-32z/firmware/gspoon.h`
- **What it does:** Changes `Coco2StartupGPokes` entry `{0xff22, 0xfe}` → **`{0xff22, 0xfa}`** (keeping PIA1 PB2 — the "RAM SIZE INPUT" pin, wired in the keyboard matrix to `$FF02` bit 6 / Column 7 — as an **input** instead of driving it low as an output), and fixes nearby typos (`PB7 = A*/G`).
  - When PB2 is driven low, Column 7 keys **`F`, `N`, `V`, `6`, `.`** are misread as **`@`, `H`, `P`, `0`, `8`** when typing on the physical CoCo keyboard inside `gspoon`'s on-screen `TCL>` console!
  - Notably, `wdathing` in PR #4 independently flagged this same 64K CoCo 2 PB2 bug (`0xfe` vs `0xfc`/`0xfa`).
- **Still an issue in `v5`?** **YES — LIVE BUG STILL IN `v5`!**
  - Verified at `v5/firmware/products/centipede32z/gspoon.h:38`:
    ```cpp
    {0xff22, 0xfe},  // PB* outputs, except PB0 input.
    ```
  - Color BASIC itself initializes `$FF22` DDRB to `$F8` (PB0, PB1, PB2 inputs); `$FA` keeps PB1 (1-bit sound) as output while leaving PB0 and PB2 as inputs.
- **Priority:** **P0 (Fix Immediately in `v5`).** Apply the 1-byte `{0xff22, 0xfe}` → `{0xff22, 0xfa}` fix (and comment cleanup) in `v5/firmware/products/centipede32z/gspoon.h`, test typing `f n v 6 .` on a physical CoCo 2 in `gspoon`, and close PR #10 with credit to Rich Stephens.

---

## Recommended Next Actions (in Priority Order)

1. **P0 (Now — 5 minutes):** Port PR #10's 1-byte fix (`{0xff22, 0xfe}` → `{0xff22, 0xfa}`) to `v5/firmware/products/centipede32z/gspoon.h` and verify on `z201` (CoCo 2).
2. **P1 (Next feature sprint):** Cherry-pick from PR #8 into `v5/host/cmd/tether/`:
   - (a) `$FF9F` horizontal offset & 256-byte row stride in `GetGimeGraphicsScreen()`,
   - (b) browser zoom (`-`, `+`, `Fit`) + crisp `WIDTH 80` canvas sizing + RGB/CMP monitor switch + CoCo 3 "no screen updates" status hint,
   - (c) live `/disks` hot-swap web page (adapted to `v5`'s `/pak/override` / VFS drive model),
   - (d) import `modes.bas` and `hires.bas` as viewer test fixtures.
3. **P2 (When prioritizing untethered `/fd` flash disks):** Port PR #7's `lfs_file_overwrite` in-place 4 KB flash write path to `v5/firmware/lib/devices/floppy.h` + vendored `littlefs`.
4. **Close PRs #3, #4, #5, #6, #7, #8, #9, #10 on GitHub** with warm, specific thank-you notes explaining that active development moved to `v5/` and noting which fixes are already in `v5/` (PRs #3, #4, #5, #6, #9) vs. being ported directly into `v5/` (PR #10 immediately, PR #8 selectively, PR #7 tracked for untethered `/fd`).
