# TFR/911H User Tutorial — Concepts, Quick Start & Complete Guide

*(Looking for the other boards? See [centipede32z-tutorial.md](centipede32z-tutorial.md) and [fujinet-hat-tutorial.md](fujinet-hat-tutorial.md).)*

Welcome to the **TFR/911H** — a compact, USB-powered 6809/6309 single-board computer that pairs a **real Motorola MC6809E or Hitachi HD63C09E microprocessor** with a **Raspberry Pi RP2350B** acting as its programmable memory, I/O, disk, video, and network hardware.

This tutorial is written for someone new to TFR/911H. If your board is already flashed and labeled, jump straight into [Chapter 1: Quick Start](#chapter-1-quick-start) — with any luck you will be running CoCo 3 BASIC or NitrOS-9 Level 2 in under two minutes. If your board is brand new (blank flash) or needs firmware setup, see [tfr911h-genesis.md](tfr911h-genesis.md) first (and [fujinet-hat-genesis.md](fujinet-hat-genesis.md) if you have a physical FujiNet ESP32 Hat).

---

## Table of Contents

1. [Chapter 1: Quick Start](#chapter-1-quick-start)
2. [Chapter 2: Core Concepts](#chapter-2-core-concepts)
3. [Chapter 3: Guide to Every `.pak` on TFR/911H](#chapter-3-guide-to-every-pak-on-tfr911h)
4. [Chapter 4: Invoking `tether.sh` and the 8 Cross-Platform Binaries](#chapter-4-invoking-tethersh-and-the-8-cross-platform-binaries)
5. [Chapter 5: The `--just-*` Utility & Automation Commands](#chapter-5-the---just--utility--automation-commands)
6. [Chapter 6: Using the Browser Console (`http://localhost:8080/`–`:8099`)](#chapter-6-using-the-browser-console-httplocalhost80808099)
7. [Chapter 7: Troubleshooting & Next Steps](#chapter-7-troubleshooting--next-steps)
8. [Chapter 8: Advanced Concepts (`.pak` Authoring, Flash Storage & Internals)](#chapter-8-advanced-concepts-pak-authoring-flash-storage--internals)

---

## Chapter 1: Quick Start

Let's be optimistic — if your TFR/911H arrived already initialized (flashed, formatted, and labeled), getting your first 6809/6309 system running takes just three commands.

### 1. Plug In and Verify Your Board

1. Plug a **USB-C data cable** from your computer into the TFR/911H. (The LED blinks three times on startup.)
2. Open a terminal in your unpacked `tfr9-release-...` folder (or `v5/` source checkout) and run:
   ```sh
   ./tether.sh --just-scan
   ```
   You should see a line like:
   ```text
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_E05B94A584AB7256-if00  /dev/ttyACM0  p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201
   ```
   *(On Windows, run `.\bin\tether.win-amd64.exe -just-scan`. On macOS, if Gatekeeper blocks the binary, run `xattr -dr com.apple.quarantine .` once first. If nothing appears, see [Chapter 4](#chapter-4-invoking-tethersh-and-the-8-cross-platform-binaries) or [tfr911h-genesis.md](tfr911h-genesis.md).)*

### 2. Boot CoCo 3 Extended Color BASIC (Browser Screen)

```sh
./tether.sh coco3-basic.pak
```
*(In a source checkout, use `build/paks/coco3-basic.pak`.)*

1. Open **[http://localhost:8080/](http://localhost:8080/)** in your web browser.
2. You should see the green CoCo 3 Super Extended Color BASIC 2.1 screen (`OK`).
3. Click the browser window and try:
   ```basic
   DIR
   WIDTH 80
   PRINT 2 + 2
   ```
4. Press **`Ctrl-C`** in the terminal where `./tether.sh` is running when you are ready to stop.

### 3. Boot NitrOS-9 Level 2 in Your Terminal (No FujiNet Hat Needed)

```sh
./tether.sh foggy-jamesbrown.pak
```
Within a few seconds, NitrOS-9 Level 2 ("JamesBrown") boots right inside your terminal with Unix tools, Basic09, games, and simulated FujiNet networking over USB (`foggynet`). Try:
```text
dir
mmap
fnstatus
basic09
```
Press **`Ctrl-]`** (`^]`) to exit `tether` (in `foggy-jamesbrown.pak`, `Ctrl-C` is forwarded to NitrOS-9 so you can interrupt guest programs!).

If those worked — congratulations, your TFR/911H is up and running! Keep reading to learn how the pieces fit together, what else you can boot, how to save disk changes, and how to use the `--just-*` tools and browser console.

---

## Chapter 2: Core Concepts

Ordinary use of TFR/911H only requires a handful of simple ideas. *(If you want to author your own `.pak` files, run untethered from onboard flash, or learn how the firmware works under the hood, see [Chapter 8: Advanced Concepts](#chapter-8-advanced-concepts-pak-authoring-flash-storage--internals).)*

### 1. Real 6809E/6309E CPU + Tethered PC Companion
TFR/911H is **not** a software CPU emulator. Your programs execute natively on the physical **HD63C09E** (or **MC6809E**) chip in the 40-pin socket. The RP2350B chip on the board works together with the **`tether`** program running on your PC over USB to provide whatever machine you choose to boot — virtual floppy and hard drives, browser screen and keyboard, clock, audio, and network.

### 2. Board IDs (`--id=...`)
Every initialized board stores a short identifier in its label (for example `t201`), which `./tether.sh --just-scan` displays. If you only have one board plugged in, `./tether.sh` finds it automatically. If you have several boards plugged in, pass `--id=t201` so you always talk to the right one regardless of which `/dev/ttyACM*` or `COM` port your OS assigned.

### 3. `.pak` Software Packs & Saving Disk Changes Across Sessions (`-pak-state`)
Software for TFR/911H is distributed in **`.pak`** files — self-contained bundles (plain uncompressed ZIP archives) holding an operating system, its boot configuration, and its disk images.

`.pak` files themselves are **never modified**:
- **Temporary by default:** When you run `./tether.sh coco3-basic.pak`, `tether` stages temporary writable copies of the pak's disks in `/tmp/` and deletes them on exit. That means every fresh launch starts from a clean factory disk — great for experimenting without breaking anything.
- **Persistent disks with `-pak-state=<dir>`:** Whenever you want files you `SAVE` or edit to **persist from session to session**, pass `-pak-state=<dir>`:
  ```sh
  ./tether.sh -pak-state="$HOME/pak-state" coco3-basic.pak
  ./tether.sh -pak-state="$HOME/pak-state" foggy-jamesbrown.pak
  ```
  `tether` stores each pak's writable disks in its own subfolder (e.g., `$HOME/pak-state/coco3-basic/`) and automatically reuses them next time. To reset a pak back to factory state, simply delete its subfolder.

### 4. Using Your Own Disk Images & Virtual SD Cards
You don't have to rebuild a `.pak` just to run your own `.dsk` or `.vhd` image. Pass disk overrides right on the command line:
```sh
./tether.sh coco2-basic.pak drive0=/path/to/mygame.dsk
./tether.sh coco3-basic.pak d0=/path/to/disk0.dsk d1=/path/to/disk1.dsk
./tether.sh coco3-hdbdos-sdc.pak vhd0=/path/to/myhd.vhd
./tether.sh -sdc ~/my-coco-sdc-folder coco3-hdbdos-sdc.pak
```
Overridden host files are opened read-write directly on your PC (falling back to read-only if the file isn't writable), so changes to them are saved immediately.

### 5. Choosing Guest RAM Size (`128k` / `256k` / `512k` / `2m`)
CoCo 3 and NitrOS-9 Level 2 `.pak`s default to **512 KB** of guest RAM and accept an optional trailing size argument (`128k`, `256k`, `512k`, or `2m`):
```sh
./tether.sh coco3-basic.pak 256k
./tether.sh foggy-jamesbrown.pak 2m
```
*(256 KB and below run at maximum speed; 512 KB and 2 MB give you much more memory for large multitasking workloads.)*

### 6. Quitting `tether` (`Ctrl-C` vs. `Ctrl-]`)
- In BASIC and simple sessions, press **`Ctrl-C`** in the terminal to stop `tether`.
- In terminal OS sessions where you may want `Ctrl-C` inside the guest (`foggy-jamesbrown.pak`, `jamesbrown.pak`, `on9-fuzix-multicomp09.pak`, `on9-gep9-hatvan.pak`, or whenever you pass `-pass_ctrl_c`), `Ctrl-C` goes to the 6309E — press **`Ctrl-]`** (`^]`) to quit `tether`.
- If `tether` ever exits unexpectedly and leaves your Unix terminal without echo, type **`Ctrl-J` `reset` `Ctrl-J`**.

---

## Chapter 3: Guide to Every `.pak` on TFR/911H

All `.pak` filenames follow a simple naming convention:
- **No prefix** (e.g., `coco3-basic.pak`, `foggy-jamesbrown.pak`): **Universal** — runs on both TFR/911H and Centipede 32z.
- **`on9-`** (e.g., `on9-turbo9os.pak`): **TFR/911H only**.
- **`h-`** (e.g., `h-coco3-nitros9-eou.pak`): Requires a **Hitachi HD63C09E** CPU (uses 6309-only instructions; will not boot on an MC6809E).
- **`on23-`** (`on23-centiscope.pak`, `on23-fdc.pak`): **Centipede 32z only** (for a physical CoCo 1/2/3 — not for TFR/911H; trying to launch them on TFR/911H prints an explanatory error).

### Global Options Accepted by All `.pak`s
These flags go **before** the `.pak` filename (or as `key=value` after it where noted):
- `--id=<ID>` or `-wire=<DEV>` — choose which attached board to use.
- `-pak-state=<dir>` — persist disk writes across sessions.
- `--session=<name>` and `-bind=:8081` — name/pin the browser console port.
- `drive0=<path>` .. `drive3=<path>` (or `d0=`..`d3=` or `-drive0=...`) — replace virtual floppy/EmuDsk drives.
- `vhd0=<path>`, `vhd1=<path>` (or `-vhd0=...`) — replace CoCoSDC `.vhd` hard disk images.
- `dw0=<path>` .. `dw3=<path>` (or `-dw0=...`) — pre-mount DriveWire images for `foggynet`.
- `-pass_ctrl_c` — forward `Ctrl-C` to the guest (quit `tether` with `Ctrl-]`).

---

### A. Color BASIC & HDB-DOS `.pak`s (Browser Screen at `http://localhost:8080/`)

#### 1. `coco2-basic.pak`
- **What it is:** Emulated **CoCo 2** (64 KB RAM, Extended Color BASIC 1.1 + Disk Extended Color BASIC 1.1, RTC, SN76489/Orchestra-90 audio enhancements) with a demo floppy in Drive 0 (`LOADER.BAS`, `HELLO.BAS`, `PMODE1..4.BAS`).
- **Command:** `./tether.sh coco2-basic.pak`
- **Pak options:** `drive0=`..`drive3=` (`d0=`..`d3=`).
- **Known quirks:** CoCo 2 BASIC expects uppercase; the browser console maps normal lowercase typing to BASIC uppercase automatically.

#### 2. `coco3-basic.pak`
- **What it is:** Emulated **CoCo 3** (512 KB RAM by default, Super Extended Color BASIC 2.1 + Disk BASIC 1.1, GIME 40/80-column text & `HSCREEN` graphics, palette, RTC, audio) with demo floppy in Drive 0.
- **Command:** `./tether.sh coco3-basic.pak`
- **Pak options:**
  - Trailing RAM size: `128k`, `256k`, `512k` (default), or `2m` — e.g. `./tether.sh coco3-basic.pak 256k` or `./tether.sh coco3-basic.pak 2m`.
  - `drive0=`..`drive3=` (`d0=`..`d3=`).
- **Known quirks:** CoCo 3 speed pokes (`POKE 65497,0` / `$FFD9`) are accepted harmlessly — TFR/911H always runs your 6309E/6809E at full speed regardless of `$FFD8`/`$FFD9`.

#### 3. `coco2-hdbdos-becker.pak` and `coco3-hdbdos-becker.pak`
- **What they are:** CoCo 2 or CoCo 3 BASIC booting **HDB-DOS 1.5** over a **Becker DriveWire port** (`$FF41/$FF42`) paired with a multi-volume virtual DriveWire hard drive (`hdb_dw0.dsk`, 4 × 630-sector RS-DOS volumes) plus two standard floppy images (`floppy0.dsk`, `floppy1.dsk`). By default, DriveWire runs over USB via `tether`'s built-in `foggynet` (no FujiNet Hat needed!).
- **Commands:**
  ```sh
  ./tether.sh coco3-hdbdos-becker.pak
  ./tether.sh coco2-hdbdos-becker.pak
  ```
- **Pak options:**
  - `hat` — route the Becker port to a physical ESP32 FujiNet Hat over UART0 instead of USB `foggynet` (e.g. `./tether.sh coco3-hdbdos-becker.pak hat`).
  - `128k` | `256k` | `512k` | `2m` (`coco3-hdbdos-becker.pak` only).
  - `dw0=`..`dw3=` (DriveWire container images) and `drive0=`..`drive1=` (physical FDC floppy images, accessed after `DRIVE OFF 1`).
  - `-foggynet-dir=<dir>` — custom host state folder for `foggynet`.
- **Known quirks:** Use `DRIVE 0`..`DRIVE 3` in HDB-DOS to browse the 4 volumes inside `hdb_dw0.dsk`; use `DRIVE OFF 1` to switch to the FDC floppies.

#### 4. `coco2-hdbdos-sdc.pak` and `coco3-hdbdos-sdc.pak`
- **What they are:** CoCo 2 or CoCo 3 BASIC booting **HDB-DOS 1.5 for CoCoSDC** (`hdbsdc.rom`) with virtual CoCoSDC hardware (`$FF40..$FF4B`). Works in two modes:
  1. **Default VHD mode:** Mounts two bundled multi-volume HDB-DOS `.vhd` images (`hdb_sdc0.vhd`, `hdb_sdc1.vhd`) plus two FDC floppies.
  2. **Virtual SD Card Tree mode (`-sdc <host-dir>`):** Exposes a real host directory tree (e.g. a CoCoSDC SD card backup with `startup.cfg`, `SDCEXP.DSK`, and subdirectories of `.DSK` files!) at `/sdc`, supporting **SDC Explorer (`SDCX`)** directory browsing, mounting, and launching!
- **Commands:**
  ```sh
  ./tether.sh coco3-hdbdos-sdc.pak
  ./tether.sh -sdc ~/my-coco-sdc-tree coco3-hdbdos-sdc.pak
  ```
- **Pak options:**
  - `-sdc <host-dir>` — mount a host directory tree as the CoCoSDC SD card (reads `startup.cfg` automatically if present).
  - `128k` | `256k` | `512k` | `2m` (`coco3-hdbdos-sdc.pak` only).
  - `vhd0=`, `vhd1=`, `drive0=`, `drive1=`.
- **Known bugs/limitations:**
  - CoCoSDC long-filename synthetic 8.3 conversion is not yet implemented; classic 8.3 directory/file names (standard CoCoSDC archives) work cleanly.
  - Inside SDC Explorer, 1983 **OS-9 Level 1 v1.00** (`OS9L1V1M.DSK`) will not boot on a CoCo 3 ROM (`coco3-hdbdos-sdc.pak`) because its boot loader overwrites CoCo 3's `$FEFD` NMI vector — use `coco2-hdbdos-sdc.pak` for OS-9 Level 1 disks, and `coco3-hdbdos-sdc.pak` for OS-9 Level 2 (`OS9MV80A.DSK`, etc.).

---

### B. NitrOS-9 `.pak`s (Browser Video & Serial Console)

#### 5. `coco2-nitros9-l1.pak`
- **What it is:** **NitrOS-9 Level 1** booted via CoCo 2 floppy (`l1_coco.dsk`, auto-types `DOS` after 2.5 s), displayed on `http://localhost:8080/`, including `CMDS/basic09` and `CMDS/runb`.
- **Command:** `./tether.sh coco2-nitros9-l1.pak`
- **Pak options:** `drive0=`..`drive3=`, `-pak-state=<dir>`.

#### 6. `coco3-nitros9-l2.pak`
- **What it is:** **NitrOS-9 Level 2** booted via 80-track CoCo 3 floppy (`l2_coco3.dsk`, auto-types `DOS`), 80-column CoCo 3 browser display on `http://localhost:8080/`, including `CMDS/basic09` and `CMDS/runb`.
- **Command:** `./tether.sh coco3-nitros9-l2.pak`
- **Pak options:** `128k` | `256k` | `512k` (default) | `2m`, `drive0=`..`drive3=`, `-pak-state=<dir>`.

#### 7. `coco3-nitros9-eou.pak` (6809) and `h-coco3-nitros9-eou.pak` (6309)
- **What they are:** **NitrOS-9 Ease of Use (EoU)** — the full community CoCo 3 distribution with desktop/GUI, apps, games, and utilities on a CoCoSDC `.VHD` + EmuDsk boot floppy (`68EMU.dsk`/`68SDC.VHD` for 6809; `63EMU.dsk`/`63SDC.VHD` for 6309). Boots automatically via `DOS` into the browser display (`http://localhost:8080/`).
- **Commands:**
  ```sh
  ./tether.sh coco3-nitros9-eou.pak       # works on both MC6809E and HD63C09E
  ./tether.sh h-coco3-nitros9-eou.pak     # requires Hitachi HD63C09E!
  ```
- **Pak options:** `128k` | `256k` | `512k` (default) | `2m`, `drive0=`, `vhd0=`, `-pak-state=<dir>`.
- **Known quirks:**
  - `h-coco3-nitros9-eou.pak` requires an **HD63C09E** CPU; on an MC6809E, use `coco3-nitros9-eou.pak`.
  - These `.pak` files are large (~134 MB each) because they bundle the full EoU hard disk image; using `-pak-state=<dir>` avoids re-copying the `.VHD` to `/tmp` on every launch!

#### 8. `flat65280-nitros9-l1.pak`
- **What it is:** **NitrOS-9 Level 1** in 64 KB flat RAM using a fast terminal ACIA serial console (runs directly in your Unix/Windows terminal — no browser needed) + EmuDsk (`flat0.dsk`).
- **Command:** `./tether.sh flat65280-nitros9-l1.pak`
- **Pak options:** `drive0=`, `-pak-state=<dir>`.

#### 9. `deep65280-nitros9-l2.pak`
- **What it is:** **NitrOS-9 Level 2** in 512 KB MMU RAM using the fast terminal ACIA serial console + EmuDsk (`deep0.dsk`).
- **Command:** `./tether.sh deep65280-nitros9-l2.pak`
- **Pak options:** `128k` | `256k` | `512k` (default) | `2m`, `drive0=`, `-pak-state=<dir>`.

#### 10. `foggy-jamesbrown.pak` *(Recommended for terminal NitrOS-9 L2!)*
- **What it is:** **JamesBrown NitrOS-9 Level 2** running in your terminal with Unix tools (`ls`, `vi`, `man unix`), `basic09`, `tetris`, `info`, RTC, sound, and the complete FujiNet app suite (`fnstatus`, `fnconfig`, `fnhosts`, `fnweather`, `fnnews`, `fnstocks`, `/x0`..`/x3` TNFS/DriveWire mounts) — **requiring NO physical ESP32 FujiNet Hat** because `tether`'s built-in `foggynet` server simulates FujiNet over USB!
- **Command:** `./tether.sh foggy-jamesbrown.pak` (quit with **`Ctrl-]`**).
- **Pak options:**
  - `128k` | `256k` | `512k` (default) | `2m`.
  - `-foggynet-dir=<dir>` — directory holding `foggynet`'s virtual `/sd/` folder and config.
  - `-foggynet-log` — log FujiNet/DriveWire requests on the host for debugging.
  - `dw0=`..`dw3=` (pre-mounted DriveWire images), `drive0=`, `-pak-state=<dir>`.
- **See also:** `jamesbrown-fujinet-guide.md` and `jamesbrown-manual.pdf` in the release directory.

#### 11. `jamesbrown.pak`
- **What it is:** The exact same **JamesBrown NitrOS-9 Level 2** distribution as `foggy-jamesbrown.pak`, configured to talk to a **physical FujiNet ESP32-DevKitC Hat** over UART0 at 921,600 baud instead of USB `foggynet`.
- **Command:** `./tether.sh jamesbrown.pak` (quit with **`Ctrl-]`**).
- **Pak options:** `128k` | `256k` | `512k` (default) | `2m`, `drive0=`, `-pak-state=<dir>`.
- **Known requirement:** Requires a seated, initialized, bodged FujiNet Hat (`./tether.sh -just-diagnose-fujinet` should pass; see [fujinet-hat-genesis.md](fujinet-hat-genesis.md)). Without a physical hat, `fnstatus` will time out — use `foggy-jamesbrown.pak` instead!

---

### C. TFR/911H-Exclusive Systems & Tools (`on9-*`)

#### 12. `on9-turbo9os.pak`
- **What it is:** **Turbo9OS + Basic09** running directly from the firmware's built-in ROM (no disk image needed, instant terminal boot). Great sanity test! Try `mdir` or `basic09`.
- **Command:** `./tether.sh on9-turbo9os.pak`
- **Pak options:** None required.

#### 13. `on9-turbolab.pak`
- **What it is:** **TurboLab** — TFR/911H's 4-phase, cycle-accurate 6309/6809 bus logic analyzer and trigger tracer. Forwards any trailing command-line arguments straight into `on tfr911h run turbolab <args...>`.
- **Command example:**
  ```sh
  ./tether.sh on9-turbolab.pak WITH trigger = r/0xFFFE WITH trace_count = 100
  ```
- **Pak options:** Any TurboLab `WITH` clauses (`trigger`, `trace_count`, etc.).

#### 14. `on9-fuzix-multicomp09.pak`
- **What it is:** **FUZIX** — a Unix System V-like multi-process operating system for the 6809/6309 running in 256 KB banked RAM (`multicomp09` engine) right in your terminal. Log in as **`root`** (no password).
- **Command:** `./tether.sh -pak-state="$HOME/pak-state" on9-fuzix-multicomp09.pak` (quit with **`Ctrl-]`**).
- **Pak options:** `drive0=`, `-pak-state=<dir>`.
- **Known quirk:** Always run `shutdown` (or `sync`) inside FUZIX before quitting `tether` if using `-pak-state`, so the root filesystem stays clean.

#### 15. `on9-gep9-hatvan.pak`
- **What it is:** **Hatvan OS** running on the `gep9` EMBIGGEN paged-MMU hardware profile (terminal console).
- **Command:** `./tether.sh on9-gep9-hatvan.pak` (quit with **`Ctrl-]`**).
- **Pak options:** `drive0=`, `-pak-state=<dir>`.

---

### D. `.pak`s in the Release That Are NOT for TFR/911H
- `on23-centiscope.pak` — passive bus logic analyzer for **Centipede 32z** plugged into a real CoCo 1/2/3 (on TFR/911H, use `on9-turbolab.pak` instead).
- `on23-fdc.pak` — minimal FDC cartridge for **Centipede 32z** on a real CoCo 3 or CoCo 1/2 (on TFR/911H, use `coco3-basic.pak` instead).

---

## Chapter 4: Invoking `tether.sh` and the 8 Cross-Platform Binaries

**`tether`** is the host-side companion binary (compiled in Go, zero runtime dependencies) that connects your PC to the RP2350B over USB.

### Using `./tether.sh` (Linux, macOS, Git Bash / MSYS2)
On Unix-like systems, you normally run `./tether.sh` instead of calling a binary directly. It automatically picks the right binary in this order:
1. `$TETHER` environment variable (if set and executable),
2. `build/tether` (if you are in a source checkout and ran `make tether`),
3. `bin/tether.<os>-<arch>.exe` (in an unpacked release directory).

It also translates the convenience flag `--id=<ID>` into `-wire=id=<ID>` and auto-selects a single attached board when `--wire` is omitted.

### The 8 Pre-Compiled `tether` Binaries
A full `tfr9-release-<date>.zip` ships **8 static binaries** under `bin/` (a slim `-amd64` release ships only `tether.linux-amd64.exe`):

| Binary in `bin/` | Operating System & Architecture | How to invoke |
|---|---|---|
| `tether.linux-amd64.exe` | Linux 64-bit Intel/AMD (`x86_64`) | `./tether.sh ...` or `./bin/tether.linux-amd64.exe ...` |
| `tether.linux-386.exe` | Linux 32-bit x86 (`i386`/`i686`) | `./tether.sh ...` or `./bin/tether.linux-386.exe ...` |
| `tether.linux-arm64.exe` | Linux 64-bit ARM (`aarch64`, Raspberry Pi OS 64-bit) | `./tether.sh ...` or `./bin/tether.linux-arm64.exe ...` |
| `tether.linux-arm-7.exe` | Linux 32-bit ARMv7 (Raspberry Pi OS 32-bit) | `./tether.sh ...` or `./bin/tether.linux-arm-7.exe ...` |
| `tether.mac-arm64.exe` | macOS Apple Silicon (M1/M2/M3/M4) | `./tether.sh ...` or `./bin/tether.mac-arm64.exe ...` |
| `tether.mac-amd64.exe` | macOS Intel (`x86_64`) | `./tether.sh ...` or `./bin/tether.mac-amd64.exe ...` |
| `tether.win-amd64.exe` | Windows 64-bit (`x86_64`) | `.\bin\tether.win-amd64.exe ...` |
| `tether.win-386.exe` | Windows 32-bit (`x86`) | `.\bin\tether.win-386.exe ...` |

*(All 8 filenames end in `.exe` uniformly across platforms so release scripts stay uniform; the Linux and macOS ones are native ELF / Mach-O executables, not Windows PE binaries!)*

### Per-OS Setup & Quoting Notes
- **Linux:** Add yourself to the serial group once (`sudo usermod -aG dialout "$USER"` on Debian/Ubuntu, or `uucp` on Arch/Fedora), then log out and back in.
- **macOS:** After unzipping, clear Gatekeeper quarantine once:
  ```sh
  xattr -dr com.apple.quarantine .
  ```
  (Alternatively, click **"Open Anyway"** under *System Settings → Privacy & Security* after macOS blocks the first run.)
- **Windows PowerShell / CMD:** Invoke `.\bin\tether.win-amd64.exe` directly, use **spaces** instead of `=` between flags and values, and **quote** values containing commas (PowerShell splits unquoted `,`):
  ```powershell
  .\bin\tether.win-amd64.exe -just-scan
  .\bin\tether.win-amd64.exe -wire id=t201 coco3-basic.pak
  .\bin\tether.win-amd64.exe -wire COM5 -just-set-label "p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201"
  ```

### Selecting a Specific Board (`-wire` / `--id`)
When you have multiple boards attached, you can address your TFR/911H by:
- **Logical ID (recommended):** `./tether.sh --id=t201 coco3-basic.pak` (equivalent to `-wire=id=t201`)
- **Friendly name or board type:** `./tether.sh -wire=name=Desk911 ...` or `./tether.sh -wire=b=tfr9,v=911h ...`
- **Concrete serial device:** `./tether.sh -wire=/dev/ttyACM0 ...`, `-wire=/dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00`, `-wire=/dev/cu.usbmodem...` (macOS), or `-wire COM5` (Windows).

*(For opening the interactive `TCL>` console directly without a `.pak`, see [Chapter 8: Advanced Concepts](#chapter-8-advanced-concepts-pak-authoring-flash-storage--internals).)*

---

## Chapter 5: The `--just-*` Utility & Automation Commands

`tether` includes a rich suite of one-shot **`--just-*`** commands (single-dash `-just-*` and double-dash `--just-*` both work identically) that perform a task over PicoRPC and exit immediately — great for scripting, diagnostics, and maintenance.

### Discovery & Active Sessions
| Command | What it does |
|---|---|
| `./tether.sh --just-scan` | Probes all attached boards in parallel and prints each board's persistent device path, resolved `/dev/ttyACM*` link (on Linux), and flash label. |
| `./tether.sh --just-list-sessions` | Probes `localhost:8080..8099` and lists every currently running `tether` session (`port session b v id name`). |

### Hardware Health & Diagnostics
| Command | What it does |
|---|---|
| `./tether.sh --id=t201 --just-ping 42` | Sends a round-trip PicoRPC ping (`value=42`) to verify USB communication with Core 0. |
| `./tether.sh --id=t201 --just-diagnose-rp2350b` | Probes all 48 RP2350B GPIOs for opens, stuck highs/lows, and solder bridges, **and** runs a clocked 63x09E/6809E CPU socket test verifying `A0..A15`, `LIC/AVMA/BS/RW`, and the `$FFFE -> $FFFF` reset vector fetch! *(Without `--id`/`--wire`, probes all unlocked boards.)* |
| `./tether.sh --id=t201 --just-diagnose-fujinet` | Probes FujiNet hat pins (including GPIO 8 audio clearance), auto-scans 921,600-baud UART0, reads FujiNet version/MAC/WiFi/host slots, and prints a `JAMESBROWN VERDICT: PASS/FAIL`. |

### Flashing, Formatting, Labeling & Cold-Init
| Command | What it does |
|---|---|
| `./tether.sh --just-bootsel --wire /dev/ttyACM0` | Reboots the specified board into RP2350 BOOTSEL mode (`/media/$USER/RP2350`) and exits without flashing. **Requires explicit `--wire` for safety.** |
| `./tether.sh --id=t201 --just-reflash=bin/tfr911h.uf2` | Button-free firmware upgrade: reboots into BOOTSEL, copies the `.uf2` (preserving LittleFS and Flash Label), and waits for reboot. |
| `./tether.sh --id=t201 --just-get-label` | Prints the board's flash label from `0x10FFF000`. |
| `./tether.sh --id=t201 --just-set-label='p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201'` | Writes a validated flash label (Phase 1 `TCL>` only; must begin with `p=1,`). |
| `./tether.sh --id=t201 --just-reformat` | Reformats the 11 MB LittleFS flash filesystem (`/`). **(Erases all files in LittleFS; preserves firmware and flash label.)** |
| `./tether.sh --id=t201 --just-upload=myfiles.zip` | Uploads the contents of a `.zip` file into the board's LittleFS flash filesystem. |
| `./tether.sh -just-cold-init-tfr911h=t201 -wire=/dev/ttyACM0` | Linux one-command cold-init of a BOOTSEL TFR/911H (flashes UF2, writes label, formats LittleFS, verifies `TCL>` + `turbo9os`). See [tfr911h-genesis.md](tfr911h-genesis.md). |
| `./tether.sh -just-cold-init-fujinet-esp32-devkitc='SSID:PASS' -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0` | Linux amd64 one-command cold-init of a FujiNet ESP32-DevKitC hat; also supports `--skip-wifi` and `--wipe-wifi`. See [fujinet-hat-genesis.md](fujinet-hat-genesis.md). |

### Lifecycle & Remote Control
| Command | What it does |
|---|---|
| `./tether.sh --id=t201 --just-restart=27` | Cleanly reboots the RP2350B into the specified boot mode (`27` = stay in Phase 1 `TCL>` without running `/rc/init.tcl`). |
| `./tether.sh --id=t201 --just-inject 'ls -l /'` | Injects a single Tcl command into the Phase 1 `TCL>` shell, prints its result, and exits. |
| `./tether.sh --id=t201 --just-type 'PRINT 42\r'` | Injects keystrokes into a running CoCo BASIC / OS-9 guest via the PIA0 keyboard injector. |
| `./tether.sh --id=t201 --just-boot-pak=/lfs/my.pak` | Sends a `boot-pak` PicoRPC for a VFS pak path already on the board and exits. |

### Memory & Screen Capture (While a Guest Is Running or Paused)
| Command | What it does |
|---|---|
| `./tether.sh --id=t201 --just-get-text=0x0400,32,16` | Reads VDG text RAM (`addr,width,height`) from the Pico and prints the decoded screen to stdout. |
| `./tether.sh --id=t201 --just-get-pmode=4,1,0,/tmp/screen.png` | Captures a CoCo 2 PMODE graphics screen (`mode,page,colorset,file.png`) as a PNG image. |
| `./tether.sh --id=t201 --just-get-hscreen=2,/tmp/coco3.png` | Captures a CoCo 3 `HSCREEN` graphics screen (`mode,file.png`) as a PNG image. |
| `./tether.sh --id=t201 --just-get-ram=/tmp/ram.bin` | Downloads the Pico's raw `ram[]` buffer to a host file. |
| `./tether.sh --id=t201 --just-get-cycles` | Dumps real-time MCU status and the last 256 bus cycles (for hardware/bus debugging). |

---

## Chapter 6: Using the Browser Console (`http://localhost:8080/`–`:8099`)

Whenever you launch a `tether` session (unless `-bind=""` is passed), `tether` starts a built-in local web server that mirrors CoCo 2 / CoCo 3 video into your browser and sends keyboard and mouse/joystick input back to the 6309E/6809E.

### Multiple Sessions & Auto-Port Stepping (`:8080..:8099`)
- By default, `tether` binds to **`:8080`** (`http://localhost:8080/`).
- If `:8080` is already in use by another `tether` instance, `tether` automatically steps up through **`:8081`..`:8099`** and prints the exact URL it chose:
  ```text
  Internal web server started at ":8081" (http://localhost:8081/, session="CoCo3")
  ```
- Pass `--session=MyName` to label the browser tab title and status bar (e.g., `System Online [MyName tfr9 911h t201]`), or `-bind=:8085` to pin a specific port.
- Run `./tether.sh --just-list-sessions` from any terminal to see all running sessions and their ports!
- When opened via `localhost` or `127.0.0.1`, the browser tab **auto-reconnects** every second if you restart `tether` on the same port.

### Display Modes
The 640×500 pixelated `<canvas>` automatically switches rendering as the guest OS writes to the SAM, PIA1, and GIME registers:
- **CoCo 2 VDG:** 32×16 uppercase/inverse text, Semigraphics, and `PMODE 1`–`4` graphics.
- **CoCo 3 GIME:** `WIDTH 40` and `WIDTH 80` color text (with full 16-color palette, underline, blink) and `HSCREEN 1`–`4` graphics.

### Browser Keyboard Mapping
Click anywhere in the browser window to type into the running CoCo 2 / CoCo 3 system:

| Browser Key | CoCo 2 Action | CoCo 3 Action |
|---|---|---|
| Letters `a`–`z` | Typed as BASIC **UPPERCASE** | Normal lowercase/uppercase (respects Shift) |
| `Esc` | **BREAK** | **BREAK** (`Ctrl+Esc` = CoCo 3 `Ctrl+BREAK` / ESC `$1B`) |
| `Shift+Esc` or `Delete` | **Shift+BREAK** | **Shift+BREAK** |
| `Home` or `F12` | **CLEAR** | **CLEAR** (`Shift+Home` / `Ctrl+Home` supported) |
| `F1` | **CLEAR** (alias) | **CoCo 3 F1** (`Shift`/`Ctrl`/`Alt` modifiers supported) |
| `F2` | — | **CoCo 3 F2** (`Shift`/`Ctrl`/`Alt` modifiers supported) |
| `F3` / `F4` | — | **Shift+F1** / **Shift+F2** |
| `F5` / `F6` | — | **Ctrl+F1** / **Ctrl+F2** |
| Arrow keys | CoCo Up/Down/Left/Right | CoCo 3 Up/Down/Left/Right (`Shift`/`Ctrl` supported) |
| `PageUp` / `PageDown` | Shift+Up / Shift+Down | Shift+Up / Shift+Down |
| `CapsLock` | — | `Ctrl+0` (CoCo 3 OS-9 VTIO CapsLock) |
| `Shift+CapsLock` | — | `Shift+0` (CoCo BASIC Case Lock toggle) |
| `Ctrl+R`, `Ctrl+L`, `Ctrl+W` | Passed through to browser (reload, address bar, close tab) | Passed through to browser |

### Mouse as CoCo Joystick
Moving the mouse pointer inside the canvas updates the virtual **CoCo right joystick X/Y axes** (`0..63`), and **left-click / right-click** act as **Joystick Button 1 / Button 2** (context menu is suppressed on the canvas).

### Built-In HTTP Inspection & Scripting Endpoints
While `tether` is running on port `8080` (or `8081..8099`), you can also query it from `curl` or another browser tab:

| Endpoint | Purpose |
|---|---|
| `GET /` | Main browser console (canvas + WebSocket keyboard/mouse) |
| `GET /session` / `/session.json` | Plain-text or JSON metadata for this session (`port`, `session`, `b`, `v`, `id`, `name`) |
| `GET /ram` / `/ram.hex` / `/ram.bin` | Inspect `tether`'s cached copy of guest RAM (`?addr=0x0400&len=512`) |
| `GET/POST /pico_rpc/<method>` | Remote-control this live session via HTTP (`ping`, `restart`, `inject`, `type`, `key`, `get-text`, `get-ram`, `exit`) — e.g.: `curl "http://localhost:8080/pico_rpc/get-text?addr=0x0400&width=32&height=16"` or `curl "http://localhost:8080/pico_rpc/type?text=PRINT%2042\r"` |

---

## Chapter 7: Troubleshooting & Next Steps

| Symptom | Fix |
|---|---|
| `./tether.sh --just-scan` prints nothing | Check that your USB-C cable carries data (not charge-only), verify your user is in the `dialout` group on Linux, and confirm the board was initialized ([tfr911h-genesis.md](tfr911h-genesis.md)). |
| `serial device /dev/ttyACM0 is busy` | Another `tether` or serial terminal is already connected to that board. Run `./tether.sh --just-list-sessions` to find active sessions and close them. |
| `h-coco3-nitros9-eou.pak` hangs at boot | That `.pak` requires a **Hitachi HD63C09E**. If your socket has a Motorola **MC6809E**, use `coco3-nitros9-eou.pak` instead. |
| `jamesbrown.pak` `fnstatus` times out | `jamesbrown.pak` requires a physical FujiNet ESP32 Hat. Run `./tether.sh --id=<ID> --just-diagnose-fujinet` to check it, or use `foggy-jamesbrown.pak` if you have no hat. |
| `Ctrl-C` does not exit `tether` | You are in a `pass_ctrl_c` guest OS (`foggy-jamesbrown.pak`, `jamesbrown.pak`, `on9-fuzix-multicomp09.pak`, `on9-gep9-hatvan.pak`). Press **`Ctrl-]`** (`^]`) to quit `tether`. |
| Browser shows `Connection Lost` | Check that `tether` is still running and that your URL matches the port printed by `tether` (`:8080..:8099`). |
| Terminal stops echoing after a crash | Type **`Ctrl-J` `reset` `Ctrl-J`**. |

### Related Guides
- [tfr911h-genesis.md](tfr911h-genesis.md) — First-time board bring-up, firmware flashing, labeling, and 63x09E socket testing.
- [fujinet-hat-genesis.md](fujinet-hat-genesis.md) — Flashing and testing an optional FujiNet ESP32-DevKitC Hat.
- [jamesbrown-fujinet-guide.md](jamesbrown-fujinet-guide.md) & `jamesbrown-manual.pdf` — Using FujiNet apps, TNFS hosts, and `/x0`–`/x3` mounts inside JamesBrown NitrOS-9 Level 2.
- `io-map.md` — Complete `$FFxx` hardware I/O port map reference.

---

## Chapter 8: Advanced Concepts (`.pak` Authoring, Flash Storage & Internals)

Ordinary tethered users do not need anything in this chapter — read it if you want to **author custom `.pak` files**, configure **untethered booting from onboard flash**, tune performance, or **add new virtual peripherals**.

### 1. Phase 1 (`TCL>`) vs. Phase 2 (CPU Running)
Every TFR/911H boot progresses through two phases:
- **Phase 1 (`TCL>` Shell):** On reset, the RP2350B holds the 6809E/6309E cleanly in `RESET`/`HALT` while Core 0 runs an embedded **Tcl 6.7c** interpreter. In Phase 1 you can inspect onboard flash (`ls`, `cat`, `df`), choose an OS/hardware profile (`on tfr911h run ...`), or run built-in hardware diagnostics (`rp2350b diag`, `fujinet status`).
- **Phase 2 (CPU Running):** Executing `bye` (either interactively or at the end of a `.pak`'s `run.tcl`) launches Core 1's SRAM bus engine and releases `RESET`/`HALT` so the 6309E/6809E boots.

To enter the interactive `TCL>` prompt directly without booting a `.pak` (skipping any `/rc/init.tcl` startup script):
```sh
./tether.sh --id=t201 -bootmode=27
```
At `TCL>`, try `ports list`, `ls -l /`, `rp2350b diag`, or launch a built-in engine directly:
```tcl
on tfr911h run turbo9os for turbo9sim
bye
```

### 2. The 16 MB On-Board Flash Layout & Untethered LittleFS (`/`)
TFR/911H's 16 MB QSPI flash is divided into three independent regions:

| Flash Region | Offset | Size | Purpose | Survives `.uf2` upgrade? |
|---|---|---|---|---|
| **Firmware** | `0x000000..0x3FFFFF` | 4 MB | `bin/tfr911h.uf2` (RP2350B code + built-in BASIC & Turbo9OS ROMs) | Replaced by upgrade |
| **LittleFS (`/`)** | `0x400000..0xEFFFFF` | 11 MB | Persistent onboard filesystem (`/rc/init.tcl`, `/rc/modeN.tcl`, standalone `.pak`s or disk images) | **Yes** (unless `-just-reformat` is run) |
| **Board Flash Label** | `0xFFF000..0xFFFFFF` | 4 KB | Permanent board identity (`p=1,b=tfr9,v=911h,mhz=250,id=...,name=...`) | **Yes** |

For untethered or custom startup workflows, you can copy files into LittleFS from `TCL>` (e.g. `cp /pc/my.dsk /my.dsk`) or upload a `.zip` with `--just-upload=files.zip`, and write `/rc/init.tcl` or `/rc/mode0.tcl` using the `on tfr911h run ...` grammar.

### 3. Inside a `.pak` Archive & Authoring Your Own `.pak`
A `.pak` is a standard **stored (uncompressed) ZIP archive** (`zip -0`):
- **`manifest.txt`** — key-value metadata: `title`, `rw = <disk>` (files to stage as writable copies in `/pak/rw/`), `pass_ctrl_c = true`, `foggynet = true`, `dw0 = ...`, etc.
- **`run.tcl`** — Tcl startup script executed in Phase 1 with `$pak_dir`, `$board`, `$default_host`, and `$argv` set.
- **Payloads** — `.dsk`, `.vhd`, `.rom`, `.bin`, `.img` files referenced via `$pak_dir/...` or `[which-file /pak/rw/<name> "$pak_dir/<name>"]`.

**VFS resolution order when a `.pak` is mounted:**
1. `/pak/override/` — host overrides from `drive0=`/`vhd0=`/`dw0=` flags (highest priority)
2. `/pak/rw/` — staged writable copies (in `-pak-state/<pak>/` or `/tmp/tether-pak-rw-*`)
3. `/pak/<name>.pak!/...` — read-only entries streamed straight from the `.pak` ZIP

**Developing a new `.pak`:**
1. Unzip any existing `.pak` (e.g. `unzip coco3-basic.pak -d /tmp/my-pak`).
2. Edit `manifest.txt`, `run.tcl`, or swap disk/ROM images.
3. Run the unpacked directory directly without re-zipping:
   ```sh
   ./tether.sh -pak=/tmp/my-pak
   ```
4. When satisfied, pack it with compression disabled (`-0`):
   ```sh
   (cd /tmp/my-pak && zip -0 -r ../my-pak.pak .)
   ```

### 4. How `TetherDrum` Expanded RAM Works
The RP2350B dedicates 256 KB of fast onboard SRAM (`ram[]`) to guest memory:
- At `128k` or `256k`, all 8 KB MMU blocks live permanently in RP2350B SRAM (zero USB traffic for RAM).
- At `512k` or `2m`, `TetherDrum` uses the 256 KB SRAM as an associative cache of 8 KB frames backed by `tether` on your PC over USB COBS packets. Whenever the 6309E accesses an MMU block not currently resident in SRAM, Core 1 pauses briefly while Core 0 swaps an 8 KB block with `tether`.

### 5. Dual-Core Bus Architecture & Adding Peripherals
- **Core 1 (strictly in SRAM, zero flash calls):** Runs the PIO-driven `hamster` bus loop, clocking `E`/`Q` and servicing every 6809E/6309E read/write cycle via fast `$FFxx` I/O dispatch tables (`IOReaders[]` / `IOWriters[]`).
- **Core 0 (cooperative coroutines in Flash):** Handles USB COBS framing, VFS/disk RPCs, `TetherDrum` swaps, keyboard injection, RTC, Becker/FujiNet UART, and audio interrupts.
- All `$FFxx` port assignments across every engine are defined centrally in `firmware/engines/ports.tsv` and documented in **`io-map.md`** (included in every release). Every launch verifies its installed I/O map against the generated port table before releasing `RESET#`.

### 6. Bus Cycle Tracing Modes (`trace`)
`tether` and the v5 firmware share a unified `trace` vocabulary for selecting which 6809E/6309E bus cycles are streamed over USB to `tether` (for `http://localhost:8080/` display mirroring, `/ram` inspection, or instruction tracing):

| Tcl / CLI `trace` | Value | C++ / Go Enum | What Gets Streamed over USB |
|---|---|---|---|
| `none` | `0` | `TRACE_NONE` | Nothing (zero bus-cycle USB traffic) |
| `mirror` | `1` | `TRACE_MIRROR_SCREEN` | Video/GIME/MMU/SAM/palette registers + active framebuffer writes only |
| `write` / `writes` | `2` | `TRACE_WRITES` | Every CPU write cycle (default for TFR/911H BASIC / CoCo video sessions) |
| `all` | `3` | `TRACE_READS_WRITES` | Reads and writes (may omit known idle cycles from `LIC`/`FIC` or opcode heuristics) |
| `allplus` *(future)* | `4` | `TRACE_READS_WRITES_IDLES` | Reads, writes, **and** every idle cycle — for exact cycle-by-cycle timing of machine-code routines |

On TFR/911H, because Core 1 drives the 6309E/6809E directly (and already knows every write cycle without needing `HALT#` backpressure on an external motherboard), video-enabled `.pak`s stream **`writes`** by default while `on9-turbolab.pak` captures full read/write/FIC instruction traces. You can pass `-trace=<mode>` or `trace=<mode>` (or `set Config(trace) <mode>` in Tcl) when sharing `.pak` scripts across TFR/911H and Centipede 32z.
