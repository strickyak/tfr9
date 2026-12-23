# Centipede 32z User Tutorial — Concepts, Quick Start & Complete Guide

*(Looking for the other boards? See [tfr911h-tutorial.md](tfr911h-tutorial.md) and [fujinet-hat-tutorial.md](fujinet-hat-tutorial.md).)*

Welcome to the **Copico Centipede 32z** — a USB-tethered RP2350B cartridge that plugs into the cartridge slot of a **real TRS-80 Color Computer 1, 2, or 3**. It can give your CoCo instant virtual floppy drives, CoCoSDC / HDB-DOS hard drives, DriveWire/FujiNet networking, real-time clock, and SN76489/Orchestra-90 audio — and on a CoCo 2, it can even expand your machine to 512 KB–2 MB of RAM and run **CoCo 3 Extended BASIC** and **NitrOS-9 Level 2**!

This tutorial is written for someone new to Centipede 32z. If your card is already initialized, jump straight into [Chapter 1: Quick Start](#chapter-1-quick-start) — with any luck you'll be running BASIC or NitrOS-9 on your CoCo in two minutes. If your card is brand new (blank flash) or needs firmware flashing/labeling, start with [centipede32z-genesis.md](centipede32z-genesis.md) (and [fujinet-hat-genesis.md](fujinet-hat-genesis.md) if you have a physical FujiNet ESP32 Hat).

---

## Table of Contents

1. [Chapter 1: Quick Start](#chapter-1-quick-start)
2. [Chapter 2: Core Concepts](#chapter-2-core-concepts)
3. [Chapter 3: Guide to Every `.pak` on Centipede 32z](#chapter-3-guide-to-every-pak-on-centipede-32z)
4. [Chapter 4: Invoking `tether.sh` and the 8 Cross-Platform Binaries](#chapter-4-invoking-tethersh-and-the-8-cross-platform-binaries)
5. [Chapter 5: The `--just-*` Utility & Automation Commands](#chapter-5-the---just--utility--automation-commands)
6. [Chapter 6: Using the Browser Console (`http://localhost:8080/`–`:8099`)](#chapter-6-using-the-browser-console-httplocalhost80808099)
7. [Chapter 7: Troubleshooting & Next Steps](#chapter-7-troubleshooting--next-steps)
8. [Chapter 8: Advanced Concepts (Auto-Detect, Engines, `.pak` Authoring & Flash)](#chapter-8-advanced-concepts-auto-detect-engines-pak-authoring--flash)

---

## Chapter 1: Quick Start

Let's be optimistic — if your Centipede 32z arrived already initialized (flashed, formatted, and labeled), getting started takes just three steps.

### 1. Plug In and Verify Your Card

1. **Power OFF your CoCo**, then gently seat the Centipede 32z into the CoCo's cartridge slot.
2. Connect a **USB-C data cable** from your PC to the Centipede 32z, then **power ON your CoCo**.
3. Open a terminal in your unpacked `tfr9-release-...` folder (or `v5/` source checkout) and run:
   ```sh
   ./tether.sh --just-scan
   ```
   You should see a line like:
   ```text
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_1B410CC389782718-if00  /dev/ttyACM0  p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201
   ```
   *(On Windows, run `.\bin\tether.win-amd64.exe -just-scan`. On macOS, run `xattr -dr com.apple.quarantine .` once first if Gatekeeper blocks it. If nothing appears, see [Chapter 4](#chapter-4-invoking-tethersh-and-the-8-cross-platform-binaries) or [centipede32z-genesis.md](centipede32z-genesis.md).)*

### 2. Boot Extended Color BASIC with a Virtual Floppy

- **On a CoCo 2:**
  ```sh
  ./tether.sh coco2-basic.pak
  ```
  Your CoCo 2's monitor (and **[http://localhost:8080/](http://localhost:8080/)** in your PC browser!) shows Disk Extended Color BASIC 1.1. Try typing `DIR` on either the CoCo keyboard or the browser window!
- **On a CoCo 3** (or to make a **CoCo 2** act like a 512 KB CoCo 3 in the browser!):
  ```sh
  ./tether.sh coco3-basic.pak
  ```
  *(Tip: if your CoCo 3 does a warm start showing only `OK`, add `cold`: `./tether.sh coco3-basic.pak cold`.)*
  Try `DIR` on your CoCo 3 keyboard! Press **`Ctrl-C`** in your terminal when ready to stop.

### 3. Boot NitrOS-9 Level 2 in Your PC Terminal (No FujiNet Hat Needed)

```sh
./tether.sh foggy-jamesbrown.pak
```
NitrOS-9 Level 2 ("JamesBrown") boots using your CoCo's real 6809E/6309E CPU, with its console right in your PC terminal, Unix tools, Basic09, and simulated FujiNet networking over USB (`foggynet`). Try `dir`, `mmap`, and `fnstatus`. Press **`Ctrl-]`** (`^]`) to exit `tether`.

If those worked — congratulations! Keep reading to learn how CoCo 2 and CoCo 3 modes differ, how to save disk edits across sessions, what every `.pak` does, and how to use your own `.dsk`/`.vhd`/CoCoSDC folders.

---

## Chapter 2: Core Concepts

Ordinary tethered use of Centipede 32z only requires a few practical ideas. *(For hardware auto-detect internals, `SLENB#` vs. passive bus engines, `TCL>`, onboard flash storage, and `.pak` authoring, see [Chapter 8: Advanced Concepts](#chapter-8-advanced-concepts-auto-detect-engines-pak-authoring--flash).)*

### 1. Real CoCo CPU + Tethered Smart Cartridge
Centipede 32z uses your CoCo's own **6809E** (or upgraded **6309E**) CPU, keyboard, and video display, while the RP2350B on the cartridge and **`tether`** on your PC supply virtual disks, ROMs, clock, audio, and networking over USB.

### 2. Automatic CoCo 2 vs. CoCo 3 Detection
When Centipede 32z boots, it **automatically detects** whether it is plugged into a CoCo 2 or a CoCo 3:
- **On a CoCo 2:** Centipede 32z can supply a 64 KB CoCo 2 RAM/Disk BASIC cartridge (`coco2-basic.pak`), **and** it can also "Become a CoCo 3" (`coco3-basic.pak`, `coco3-nitros9-l2.pak`, `jamesbrown.pak`) by providing 512 KB–2 MB of expanded RAM and rendering CoCo 3 GIME video on `http://localhost:8080/`!
- **On a CoCo 3:** Centipede 32z uses your CoCo 3's own motherboard RAM, ROM, and GIME video while providing virtual Disk BASIC floppies, HDB-DOS Becker/CoCoSDC, SDC Explorer (`-sdc`), and NitrOS-9 at both 0.895 MHz and 1.79 MHz (`$FFD9`) double speed.
- **Manual override & `cold` boot:** If you ever plug into an unusual CoCo variant where auto-detect guesses wrong, pass `coco2` or `coco3` after the `.pak` name. On a CoCo 3, pass **`cold`** after the `.pak` name (e.g. `./tether.sh coco3-hdbdos-sdc.pak cold`) to force a clean cold reset instead of a warm `OK` restart.

### 3. Board IDs (`--id=...`)
Every initialized Centipede 32z has a short board ID (e.g., `z201`), shown by `./tether.sh --just-scan`. With one board connected, `./tether.sh` finds it automatically; with multiple boards connected, pass `--id=z201` to target the exact card you want.

### 4. `.pak` Software Packs & Saving Disk Changes Across Sessions (`-pak-state`)
Software is packaged in immutable **`.pak`** archives:
- **Temporary by default:** Without `-pak-state`, writable disk copies live in `/tmp/` and vanish when you exit, so every launch starts fresh.
- **Persistent disks with `-pak-state=<dir>`:** Pass `-pak-state=<dir>` whenever you want saved BASIC programs or OS-9 files to persist across runs:
  ```sh
  ./tether.sh -pak-state="$HOME/pak-state" coco3-basic.pak
  ./tether.sh -pak-state="$HOME/pak-state" foggy-jamesbrown.pak
  ```
  Delete `$HOME/pak-state/<pak-name>/` anytime to factory-reset that pak's disks.

### 5. Using Your Own `.dsk`, `.vhd`, or CoCoSDC SD Card Tree
Pass your own host files directly on the command line (opened read-write directly on your PC):
```sh
./tether.sh coco2-basic.pak drive0=/path/to/mygame.dsk
./tether.sh coco3-basic.pak d0=/path/to/disk0.dsk d1=/path/to/disk1.dsk
./tether.sh coco3-hdbdos-sdc.pak vhd0=/path/to/myhd.vhd
./tether.sh -sdc ~/my-coco-sdc-folder coco3-hdbdos-sdc.pak cold
```

### 6. Quitting `tether` (`Ctrl-C` vs. `Ctrl-]`)
- In BASIC and simple cartridge sessions, press **`Ctrl-C`** in your PC terminal to stop `tether`.
- In terminal NitrOS-9 sessions (`foggy-jamesbrown.pak`, `jamesbrown.pak`, or `-pass_ctrl_c`), `Ctrl-C` goes to NitrOS-9 — press **`Ctrl-]`** (`^]`) to quit `tether`.
- If your Unix terminal loses echo after an abrupt exit, type **`Ctrl-J` `reset` `Ctrl-J`**.

---

## Chapter 3: Guide to Every `.pak` on Centipede 32z

Filename prefixes tell you what each `.pak` targets:
- **No prefix** (e.g. `coco3-basic.pak`, `foggy-jamesbrown.pak`): **Universal** — runs on Centipede 32z (CoCo 2 & CoCo 3) and TFR/911H.
- **`on23-`** (`on23-fdc.pak`, `on23-centiscope.pak`): **Centipede 32z only** (on a physical CoCo 1, 2, or 3).
- **`h-`** (`h-coco3-nitros9-eou.pak`): Requires a **Hitachi HD63C09E** CPU inside your CoCo (will not run on a stock MC6809E).
- **`on9-`** (`on9-turbo9os.pak`, `on9-turbolab.pak`, `on9-fuzix-multicomp09.pak`, `on9-gep9-hatvan.pak`): **TFR/911H only** — not for Centipede 32z.

### Global Options Accepted by All `.pak`s
- `--id=<ID>` or `-wire=<DEV>` — choose which attached board to use.
- `-pak-state=<dir>` — persist disk writes across sessions.
- `--session=<name>` and `-bind=:8081` — label or pin the browser console port.
- `drive0=`..`drive3=` (`d0=`..`d3=` or `-drive0=...`), `vhd0=`..`vhd1=`, `dw0=`..`dw3=` — override host disk images.
- `coco2` / `coco3` (trailing word) — override host auto-detect if needed.
- `cold` / `warm` (trailing word) — force cold reset (clears warm-start flag) on CoCo 3 / CoCo 2.

---

### A. Color BASIC & HDB-DOS `.pak`s

#### 1. `coco2-basic.pak`
- **What it is:** **CoCo 2 Disk Extended Color BASIC 1.1** (64 KB RAM substitution on CoCo 2, Disk 1.1 ROM, Drive 0 demos `LOADER.BAS`, `HELLO.BAS`, `PMODE1..4.BAS`, RTC, audio). Works on your CoCo 2 monitor and mirrors live to `http://localhost:8080/`.
- **Command:** `./tether.sh coco2-basic.pak`
- **Pak options:** `drive0=`..`drive3=` (`d0=`..`d3=`).

#### 2. `coco3-basic.pak`
- **What it is:** **CoCo 3 Super Extended Color BASIC 2.1 + Disk BASIC 1.1**:
  - **On a real CoCo 3:** Uses your CoCo 3's own RAM, ROM, and video monitor, providing fast virtual floppy drives (0.895 MHz & 1.79 MHz), RTC, and enhancements.
  - **On a real CoCo 2 ("Become CoCo 3"):** Supplies 512 KB RAM (or `128k`/`256k`/`2m`) + CoCo 3 ROM + emulated GIME video rendered on `http://localhost:8080/` (`WIDTH 40`/`80`, `HSCREEN`)!
- **Command:** `./tether.sh coco3-basic.pak` (or `./tether.sh coco3-basic.pak cold` on a CoCo 3)
- **Pak options:** `coco2` | `coco3`, `cold` | `warm`, `128k` | `256k` | `512k` | `2m` (on CoCo 2), `drive0=`..`drive3=`.
- **Known bugs:**
  - **Real CoCo 3 warm attach:** Live mirroring on `http://localhost:8080/` works for 32×16 text, PMODE 0–4, `WIDTH 40`/`80`, and `HSCREEN 1–4` (at both 0.895 MHz and 1.79 MHz) via filtered video-write streaming. Because guest DRAM lives on the CoCo 3 motherboard, a warm start without `cold` only shows newly updated screen lines until you run `CLS` (pass `cold` for a full screen from boot).
  - **CoCo 2 "Become CoCo 3":** CoCo 3 `WIDTH 40`/`80` and `HSCREEN` modes appear on `http://localhost:8080/` (a physical CoCo 2 has no GIME chip for its own TV output).

#### 3. `coco2-hdbdos-becker.pak` and `coco3-hdbdos-becker.pak`
- **What they are:** **HDB-DOS 1.5 over Becker DriveWire** (`$FF41/$FF42`) with a 4-volume DriveWire container (`hdb_dw0.dsk`) + two FDC floppies (`floppy0.dsk`, `floppy1.dsk`). Defaults to USB `foggynet` (no FujiNet Hat needed).
- **Commands:**
  ```sh
  ./tether.sh coco3-hdbdos-becker.pak
  ./tether.sh coco2-hdbdos-becker.pak
  ```
- **Pak options:** `hat` (use a physical FujiNet ESP32 Hat over UART0 instead of USB `foggynet`), `coco2` | `coco3`, `cold`, `128k`..`2m`, `dw0=`..`dw3=`, `drive0=`..`drive1=`, `-foggynet-dir=<dir>`.

#### 4. `coco2-hdbdos-sdc.pak` and `coco3-hdbdos-sdc.pak`
- **What they are:** **HDB-DOS 1.5 for CoCoSDC** (`hdbsdc.rom`) with virtual CoCoSDC hardware (`$FF40..$FF4B`).
  - **Default VHD mode:** Mounts two multi-volume HDB-DOS `.vhd` images (`hdb_sdc0.vhd`, `hdb_sdc1.vhd`) + two FDC floppies.
  - **Virtual SD Card Tree mode (`-sdc <dir>`):** Mounts a host directory tree (e.g. a CoCoSDC SD card backup with `startup.cfg`, `SDCEXP.DSK`, and subdirectories of `.DSK` images!) at `/sdc` so you can boot **SDC Explorer (`SDCX`)**, browse folders, mount disks, and `DOS`-boot OS-9 or DECB games!
- **Commands:**
  ```sh
  ./tether.sh coco3-hdbdos-sdc.pak cold
  ./tether.sh -sdc ~/my-coco-sdc-folder coco3-hdbdos-sdc.pak cold
  ```
- **Pak options:** `-sdc <host-dir>`, `coco2` | `coco3`, `cold` | `warm`, `128k`..`2m`, `vhd0=`..`vhd1=`, `drive0=`..`drive1=`.
- **Known bugs/limitations:**
  - Long-filename synthetic 8.3 conversion is not yet implemented; standard 8.3 CoCoSDC archives work cleanly.
  - **1983 OS-9 Level 1 v1.00 (`OS9L1V1M.DSK`)** cannot boot on a real **CoCo 3** (its Track 34 boot loader overwrites CoCo 3's `$FEFD` NMI vector with `$E5`). Boot OS-9 Level 1 on a CoCo 2 (`coco2-hdbdos-sdc.pak`), and boot **OS-9 Level 2** (e.g. `OS9MV80A.DSK` Multi-Vue — works at 1.79 MHz!) on a CoCo 3.

---

### B. NitrOS-9 `.pak`s

#### 5. `coco2-nitros9-l1.pak`
- **What it is:** **NitrOS-9 Level 1** via CoCo 2 floppy boot (auto-types `DOS`), including `CMDS/basic09` and `CMDS/runb`.
- **Command:** `./tether.sh coco2-nitros9-l1.pak`
- **Pak options:** `drive0=`..`drive3=`, `-pak-state=<dir>`.

#### 6. `coco3-nitros9-l2.pak`
- **What it is:** **NitrOS-9 Level 2** via 80-track CoCo 3 floppy boot (auto-types `DOS`), including `CMDS/basic09` and `CMDS/runb`.
- **Command:** `./tether.sh coco3-nitros9-l2.pak`
- **Pak options:** `coco2` | `coco3`, `cold`, `128k` | `256k` | `512k` (default) | `2m` (on CoCo 2), `drive0=`..`drive3=`, `-pak-state=<dir>`.

#### 7. `coco3-nitros9-eou.pak` (6809) and `h-coco3-nitros9-eou.pak` (6309)
- **What they are:** **NitrOS-9 Ease of Use (EoU)** full CoCo 3 distribution (`68EMU.dsk`/`68SDC.VHD` for stock MC6809E; `63EMU.dsk`/`63SDC.VHD` for upgraded HD63C09E).
- **Commands:**
  ```sh
  ./tether.sh coco3-nitros9-eou.pak       # works on MC6809E and HD63C09E
  ./tether.sh h-coco3-nitros9-eou.pak     # requires HD63C09E inside your CoCo!
  ```
- **Pak options:** `coco2` | `coco3`, `cold`, `128k`..`2m`, `drive0=`, `vhd0=`, `-pak-state=<dir>` (strongly recommended since these `.pak`s are ~134 MB).

#### 8. `flat65280-nitros9-l1.pak` and `deep65280-nitros9-l2.pak`
- **What they are:** Fast serial-console **NitrOS-9 Level 1** (64 KB) and **NitrOS-9 Level 2** (512 KB MMU) running in your PC terminal over USB.
- **Commands:** `./tether.sh flat65280-nitros9-l1.pak` or `./tether.sh deep65280-nitros9-l2.pak`
- **Pak options:** `coco2` | `coco3`, `128k`..`2m` (`deep65280`), `drive0=`, `-pak-state=<dir>`.

#### 9. `foggy-jamesbrown.pak` *(Recommended for terminal NitrOS-9 L2!)*
- **What it is:** **JamesBrown NitrOS-9 Level 2** in your PC terminal with Unix tools (`ls`, `vi`, `man unix`), `basic09`, `tetris`, `info`, and the full FujiNet app suite (`fnstatus`, `fnconfig`, `fnweather`, `fnnews`, `fnstocks`, `/x0`..`/x3` TNFS/DriveWire) simulated over USB via `foggynet` — **no physical FujiNet Hat required**.
- **Command:** `./tether.sh foggy-jamesbrown.pak` (quit with **`Ctrl-]`**).
- **Pak options:** `coco2` | `coco3`, `128k`..`2m`, `-foggynet-dir=<dir>`, `-foggynet-log`, `dw0=`..`dw3=`, `drive0=`, `-pak-state=<dir>`.

#### 10. `jamesbrown.pak`
- **What it is:** Same **JamesBrown NitrOS-9 Level 2**, talking to a **physical FujiNet ESP32-DevKitC Hat** seated on your Centipede 32z over UART0 at 921,600 baud.
- **Command:** `./tether.sh jamesbrown.pak` (quit with **`Ctrl-]`**).
- **Pak options:** `coco2` | `coco3`, `128k`..`2m`, `drive0=`, `-pak-state=<dir>`.
- **Known requirement:** Requires a seated, initialized FujiNet Hat (see [fujinet-hat-genesis.md](fujinet-hat-genesis.md) and [fujinet-hat-tutorial.md](fujinet-hat-tutorial.md)).

---

### C. Centipede-Exclusive Cartridges & Bus Tools (`on23-*`)

#### 11. `on23-fdc.pak`
- **What it is:** Minimal **zero-`SLENB#` Floppy Disk Controller + Disk BASIC 1.1 ROM cartridge** for a physical CoCo 3 or CoCo 1/2. Never asserts `SLENB#` and runs cleanly at both 0.895 MHz and 1.79 MHz (`$FFD9`). Ideal when you want a rock-solid virtual floppy drive with zero motherboard interference.
- **Command:** `./tether.sh on23-fdc.pak`
- **Pak options:** `coco2` | `coco3`, `trace` | `notrace` (default `notrace`), `drive0=`..`drive3=`, `-pak-state=<dir>`.

#### 12. `on23-centiscope.pak`
- **What it is:** **CentiScope** — a 100% passive 6809/6309 bus cycle logic analyzer for **CoCo 1, CoCo 2, and CoCo 3**. It never drives the data bus or `SLENB#`; it only logs CPU bus cycles to stderr, optionally annotated with assembly source listings!
- **Command examples:**
  ```sh
  ./tether.sh on23-centiscope.pak 2> /tmp/trace.log
  ./tether.sh -abslists /path/to/coco3.rom.list on23-centiscope.pak 2> /tmp/trace.log
  ./tether.sh on23-centiscope.pak writes nohalt 2> /tmp/writes.log
  ```
- **Pak options:** `coco1` | `coco2` | `coco3`, `all` | `reads` | `writes` (or `writes-only`), `halt` (default, lossless flow-control) | `nohalt` (never halts the CoCo, may drop cycles under bursts), plus `-abslists <file.list>` flag before the `.pak`.

---

## Chapter 4: Invoking `tether.sh` and the 8 Cross-Platform Binaries

**`tether`** is the zero-dependency Go binary on your PC that talks to Centipede 32z over USB.

### Using `./tether.sh` (Linux, macOS, Git Bash / MSYS2)
`./tether.sh` automatically chooses the right executable in order:
1. `$TETHER` (if set and executable),
2. `build/tether` (in a built source checkout),
3. `bin/tether.<os>-<arch>.exe` (in an unpacked release directory).

It also translates `--id=<ID>` into `-wire=id=<ID>` and auto-selects your card when only one board is attached.

### The 8 Pre-Compiled `tether` Binaries
A full `tfr9-release-<date>.zip` includes **8 static binaries** under `bin/` (a slim `-amd64` release includes only `tether.linux-amd64.exe`):

| Binary in `bin/` | Operating System & Architecture | How to invoke |
|---|---|---|
| `tether.linux-amd64.exe` | Linux 64-bit Intel/AMD (`x86_64`) | `./tether.sh ...` or `./bin/tether.linux-amd64.exe ...` |
| `tether.linux-386.exe` | Linux 32-bit x86 (`i386`/`i686`) | `./tether.sh ...` or `./bin/tether.linux-386.exe ...` |
| `tether.linux-arm64.exe` | Linux 64-bit ARM (Raspberry Pi OS 64-bit) | `./tether.sh ...` or `./bin/tether.linux-arm64.exe ...` |
| `tether.linux-arm-7.exe` | Linux 32-bit ARMv7 (Raspberry Pi OS 32-bit) | `./tether.sh ...` or `./bin/tether.linux-arm-7.exe ...` |
| `tether.mac-arm64.exe` | macOS Apple Silicon (M1/M2/M3/M4) | `./tether.sh ...` or `./bin/tether.mac-arm64.exe ...` |
| `tether.mac-amd64.exe` | macOS Intel (`x86_64`) | `./tether.sh ...` or `./bin/tether.mac-amd64.exe ...` |
| `tether.win-amd64.exe` | Windows 64-bit (`x86_64`) | `.\bin\tether.win-amd64.exe ...` |
| `tether.win-386.exe` | Windows 32-bit (`x86`) | `.\bin\tether.win-386.exe ...` |

### Per-OS Setup & Quoting Notes
- **Linux:** Add your user to `dialout` (`sudo usermod -aG dialout "$USER"` on Debian/Ubuntu, or `uucp` on Arch/Fedora), then log out and back in.
- **macOS:** Clear Gatekeeper quarantine once after unzipping: `xattr -dr com.apple.quarantine .` (or use *System Settings → Privacy & Security → Open Anyway*).
- **Windows PowerShell / CMD:** Call `.\bin\tether.win-amd64.exe` directly, separate flags and values with **spaces** (not `=`), and **quote** values containing commas:
  ```powershell
  .\bin\tether.win-amd64.exe -just-scan
  .\bin\tether.win-amd64.exe -wire id=z201 coco2-basic.pak
  .\bin\tether.win-amd64.exe -wire COM5 -just-set-label "p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201"
  ```

### Selecting a Specific Card (`-wire` / `--id`)
- **Logical ID (recommended):** `./tether.sh --id=z201 coco2-basic.pak`
- **Board type or friendly name:** `./tether.sh -wire=b=centipede,v=32z ...` or `-wire=name=CoCo3Card`
- **Concrete serial device:** `-wire=/dev/ttyACM0`, `-wire=/dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00`, `-wire=/dev/cu.usbmodem...` (macOS), or `-wire COM5` (Windows).

---

## Chapter 5: The `--just-*` Utility & Automation Commands

`tether` accepts both single-dash (`-just-*`) and double-dash (`--just-*`) one-shot commands that talk to Centipede 32z over PicoRPC and exit immediately:

### Discovery & Active Sessions
| Command | What it does |
|---|---|
| `./tether.sh --just-scan` | Probes all attached boards in parallel and prints each board's persistent path, resolved `/dev/ttyACM*` link (Linux), and flash label. |
| `./tether.sh --just-list-sessions` | Lists all running `tether` web sessions on `localhost:8080..8099`. |

### Hardware Health & Diagnostics
| Command | What it does |
|---|---|
| `./tether.sh --id=z201 --just-ping 42` | Verifies USB communication with Core 0 (`OK (value=42)`). |
| `./tether.sh --id=z201 --just-diagnose-rp2350b` | Probes all 48 RP2350B GPIOs for opens, shorts/solder bridges, Schmitt-trigger `E`/`Q` clocks (~0.895 MHz & quadrature when plugged into a powered CoCo), and cartridge bus signals. |
| `./tether.sh --id=z201 --just-diagnose-fujinet` | Probes FujiNet Hat pins (including GPIO 8 audio clearance), auto-scans 921,600-baud UART0, reads FujiNet version/MAC/WiFi, and prints a `JAMESBROWN VERDICT`. |

### Flashing, Formatting, Labeling & Cold-Init
| Command | What it does |
|---|---|
| `./tether.sh --just-bootsel --wire /dev/ttyACM0` | Reboots the card into RP2350 BOOTSEL mode without flashing. **Requires explicit `--wire`.** |
| `./tether.sh --id=z201 --just-reflash=bin/centipede32z.uf2` | Button-free firmware upgrade (preserves LittleFS and Flash Label). |
| `./tether.sh --id=z201 --just-get-label` | Prints the board's flash label from `0x10FFF000`. |
| `./tether.sh --id=z201 --just-set-label='p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201'` | Writes a validated flash label (Phase 1 `TCL>` only). |
| `./tether.sh --id=z201 --just-reformat` | Reformats the 11 MB LittleFS partition (preserves firmware and flash label). |
| `./tether.sh --id=z201 --just-upload=myfiles.zip` | Uploads `.zip` contents into onboard LittleFS. |
| `./tether.sh -just-cold-init-centipede32z=z201 -wire=/dev/ttyACM0` | Linux one-command cold-init of a BOOTSEL Centipede 32z. See [centipede32z-genesis.md](centipede32z-genesis.md). |
| `./tether.sh -just-cold-init-fujinet-esp32-devkitc='SSID:PASS' -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0` | Linux amd64 cold-init of a FujiNet Hat (supports `--skip-wifi` and `--wipe-wifi`). See [fujinet-hat-genesis.md](fujinet-hat-genesis.md). |

### Lifecycle, Remote Typing & Screen Capture
| Command | What it does |
|---|---|
| `./tether.sh --id=z201 --just-restart=27` | Reboots Centipede 32z into Phase 1 (`TCL>`). |
| `./tether.sh --id=z201 --just-inject 'echo $board $default_host $detected_reset_pc'` | Injects a Tcl command into Phase 1 `TCL>` and prints the output (e.g. `centipede32z coco2 a027` or `centipede32z coco3 8c1b`). |
| `./tether.sh --id=z201 --just-type 'DIR\r'` | Injects keystrokes into a running CoCo BASIC / OS-9 guest via the PIA0 keyboard injector! |
| `./tether.sh --id=z201 --just-get-text=0x0400,32,16` | Reads VDG text RAM from the Pico and prints the decoded screen. |
| `./tether.sh --id=z201 --just-get-pmode=4,1,0,/tmp/screen.png` | Captures a CoCo 2 PMODE graphics screen as PNG (CoCo 2 modes). |
| `./tether.sh --id=z201 --just-get-hscreen=2,/tmp/coco3.png` | Captures an emulated CoCo 3 `HSCREEN` screen as PNG (CoCo 2 "Become CoCo 3" mode). |
| `./tether.sh --id=z201 --just-get-ram=/tmp/ram.bin` | Downloads raw Pico `ram[]` to a file. |
| `./tether.sh --id=z201 --just-get-cycles` | Prints MCU status (`halt`, `rst`, `e_trans`, `fast`, `rst_pc`) and the last 256 bus cycles. |

---

## Chapter 6: Using the Browser Console (`http://localhost:8080/`–`:8099`)

Whenever `tether` runs, it serves a local browser console on **`http://localhost:8080/`** (automatically stepping through `:8081..:8099` if multiple sessions are running; pass `--session=CoCo2` to label the browser tab, and run `./tether.sh --just-list-sessions` to see all active ports).

### What Works Where (CoCo 2 vs. Real CoCo 3)
- **On a CoCo 2 (`coco2-basic.pak`, `coco3-basic.pak`, `coco3-nitros9-l2.pak`, etc.):** Both **live screen mirroring** (CoCo 2 VDG 32×16 & PMODE 1–4, plus emulated CoCo 3 `WIDTH 40`/`80` & `HSCREEN` 1–4!) and **browser keyboard injection** work seamlessly.
- **On a real CoCo 3 (`coco3-basic.pak`, `coco3-hdbdos-sdc.pak`, `coco3-hdbdos-becker.pak`):** Both **live screen mirroring** (32×16 VDG text, PMODE 0–4, `WIDTH 40`/`80`, and `HSCREEN 1–4`, at 0.895 MHz and 1.79 MHz!) and **browser keyboard injection** work seamlessly via filtered video-write streaming. *(Pass `cold` or run `CLS` if you attached mid-session so the whole screen redraws.)*

### Browser Keyboard Mapping & Mouse Joystick
| Browser Key | CoCo 2 Action | CoCo 3 Action |
|---|---|---|
| Letters `a`–`z` | BASIC **UPPERCASE** | Normal lowercase/uppercase |
| `Esc` | **BREAK** | **BREAK** (`Ctrl+Esc` = CoCo 3 `Ctrl+BREAK` / ESC) |
| `Shift+Esc` / `Delete` | **Shift+BREAK** | **Shift+BREAK** |
| `Home` / `F12` | **CLEAR** | **CLEAR** (`Shift`/`Ctrl` supported) |
| `F1` / `F2` | `F1` = **CLEAR** | **CoCo 3 F1 / F2** (`Shift`/`Ctrl`/`Alt` supported) |
| `F3`–`F6` | — | `Shift+F1`, `Shift+F2`, `Ctrl+F1`, `Ctrl+F2` |
| Arrows / `PageUp` / `PageDown` | CoCo arrows & Shift+Up/Down | CoCo 3 arrows (`Shift`/`Ctrl` supported) |
| `CapsLock` / `Shift+CapsLock` | — | `Ctrl+0` (OS-9 VTIO CapsLock) / `Shift+0` (BASIC Case Lock) |
| `Ctrl+R`, `Ctrl+L`, `Ctrl+W` | Passed through to browser | Passed through to browser |

- **Mouse as Joystick** (on CoCo 2 emulated modes): moving the mouse over the canvas drives the joystick X/Y axes; left/right clicks press Joystick Button 1 / Button 2.
- **HTTP Endpoints:** `/session`, `/session.json`, `/ram` (`/ram.hex`, `/ram.bin`), and `/pico_rpc/<method>` (`ping`, `restart`, `inject`, `type`, `key`, `get-text`, `get-ram`, `exit`).

---

## Chapter 7: Troubleshooting & Next Steps

| Symptom | Fix |
|---|---|
| CoCo 3 boots straight to `OK` instead of cold banner / `startup.cfg` | Pass `cold` after the `.pak` name (e.g., `./tether.sh coco3-hdbdos-sdc.pak cold`). |
| `http://localhost:8080/` shows `@` on untouched lines after warm-starting a real CoCo 3 | Pass `cold` after the `.pak` name (or run `CLS` in BASIC) so the CoCo 3 redraws the screen into the mirrored buffer. |
| `./tether.sh --just-scan` shows nothing | Check USB-C data cable, Linux `dialout` group, and [centipede32z-genesis.md](centipede32z-genesis.md). |
| OS-9 Level 1 v1.00 (`OS9L1V1M.DSK`) fails on CoCo 3 | 1983 OS-9 L1 v1.00 overwrites CoCo 3's `$FEFD` NMI vector — run it on a CoCo 2, or boot OS-9 Level 2 (`OS9MV80A.DSK`) on CoCo 3. |
| Pressing the CoCo's physical RESET button restarts Centipede 32z | Expected on CoCo 2 active modes; `tether` notices the USB disconnect or restart cleanly. |
| `Ctrl-C` does not exit `tether` | In `foggy-jamesbrown.pak` / `jamesbrown.pak`, press **`Ctrl-]`** (`^]`) to quit `tether`. |

### Related Guides
- [centipede32z-genesis.md](centipede32z-genesis.md) — First-time board bring-up, firmware flashing, labeling, and 48-GPIO + CoCo clock diagnostics.
- [fujinet-hat-tutorial.md](fujinet-hat-tutorial.md) & [fujinet-hat-genesis.md](fujinet-hat-genesis.md) — Using and initializing an optional FujiNet ESP32 Hat on Centipede 32z.
- [auto-detect-coco.md](auto-detect-coco.md) — Deep dive into CoCo 1/2/3 hardware reset-vector auto-detection and the CoCo 3 cold-boot stub.
- [reusing-the-centipede32z-hardware.md](reusing-the-centipede32z-hardware.md) — Hardware pinout and guide for writing your own RP2350B firmware on Centipede 32z.
- `io-map.md` — Complete `$FFxx` hardware I/O port map reference.

---

## Chapter 8: Advanced Concepts (Auto-Detect, Engines, `.pak` Authoring & Flash)

Ordinary tethered users do not need anything in this chapter — read it if you want to understand how Centipede 32z interacts with your CoCo's bus, author custom `.pak` files, or run untethered from onboard flash.

### 1. Phase 1 (`gspoon` vs. Passive USB `TCL>`) & Hardware Auto-Detect
On startup, Core 1 checks whether the CoCo's `E` clock (GP21) is running. If so, it passively releases `HALT#`/`RESET#` (never driving `SLENB#` or `D0..D7`) and watches the 6809E's first ROM fetch after `$FFFE`:
- **`$A027`** → **CoCo 1/2:** Core 1 starts `gspoon` (showing a PMODE4 `TCL>` console directly on the CoCo 2's screen while also serving USB `TCL>`).
- **`$8C1B`** → **CoCo 3:** Core 1 sets passive mode (`g_passive_boot = true`), keeps the CoCo 3 cleanly halted until `bye`, and serves `TCL>` over USB only.
- **`$B3B4`** → **Dragon 32/64** (falls back to passive USB `TCL>`).
- **No `E` clock (unplugged on USB bench):** Core 0 runs USB-only `TCL>` while Core 1 waits for a CoCo to power on.

To enter `TCL>` manually without booting a `.pak`, run `./tether.sh --id=z201 -bootmode=27`.

### 2. Active `SLENB#` Substitution vs. Pure Passive I/O Engines
- **On a CoCo 2 (`gerbil_sam64k` / `gerbil_gime`):** Centipede 32z can assert `SLENB#` (GP28) on memory reads to substitute the RP2350B's own 64 KB / 256 KB SRAM (and `TetherDrum` 512 KB–2 MB paged RAM) and ROMs in place of the CoCo 2's internal memory — that's how a 16K/64K CoCo 2 can "Become a CoCo 3"!
- **On a real CoCo 3 (`gerbil_io` / `gerbil_fdc`):** Centipede 32z uses the zero-push `gerbil_fdc.pio` state machine and only drives `D0..D7` on cartridge ROM (`$C000..$DFFF`) and cartridge I/O (`$FF40..$FF5F`, plus optional enhancements). That keeps read latency well inside the CoCo 3's tight **1.79 MHz (`$FFD9`)** window!
- **CoCo 3 `cold` boot stub:** When you pass `cold` on a real CoCo 3, `gerbil_io` briefly overrides the single ROM byte at `$8C1E` (`$0A` → `$08`) via `SLENB#`, directing reset into an 11-byte SRAM stub at `$C000..$C00A` that clears `$0071` (`RSTFLG`) and jumps back to `$8C1B` for a clean cold boot before any DRAM is touched.

### 3. The 16 MB On-Board Flash Layout & Untethered LittleFS (`/`)
Same 3-region layout as TFR/911H: **4 MB firmware** (`0x000000..0x3FFFFF`), **11 MB LittleFS (`/`)** (`0x400000..0xEFFFFF`), and **4 KB Board Flash Label** (`0xFFF000..0xFFFFFF`). For untethered startup, place scripts in `/rc/init.tcl` or `/rc/mode0.tcl` using the `on coco2 run ...` / `on coco3 run ...` grammar, or upload files with `--just-upload`.

### 4. Inside a `.pak` Archive & Authoring Your Own `.pak`
A `.pak` is an uncompressed ZIP (`zip -0`) containing `manifest.txt`, `run.tcl`, and disk/ROM payloads. At runtime, VFS resolves `/pak/override/` (CLI disk overrides) → `/pak/rw/` (`-pak-state` or `/tmp` writable copies) → `/pak/<name>.pak!/...` (read-only ZIP entries). Unzip any `.pak`, edit it, test the folder directly with `./tether.sh -pak=/tmp/my-pak`, and pack with `zip -0 -r ../my-pak.pak .`.

### 5. `TetherDrum` Expanded RAM
On CoCo 2 "Become CoCo 3" and NitrOS-9 L2 modes, `128k` and `256k` live 100% in RP2350B SRAM, while `512k` and `2m` transparently page 8 KB MMU frames over USB with `tether`.

### 6. Bus Cycle Tracing Modes (`trace`)
Core 1 can stream compressed 6809E bus cycles over USB to `tether` for browser screen mirroring (`http://localhost:8080/`), live `/ram` inspection, or full bus-level tracing (`on23-centiscope.pak`). There are four active tracing levels (plus one planned timing mode):

| Tcl / CLI `trace` | Value | C++ / Go Enum | What Gets Streamed over USB |
|---|---|---|---|
| `none` | `0` | `TRACE_NONE` | Nothing (zero USB bus traffic, zero `HALT#`) |
| `mirror` | `1` | `TRACE_MIRROR_SCREEN` | Video/GIME/MMU/SAM/palette registers + active framebuffer writes only (zero `HALT#`; works at 0.895 MHz & 1.79 MHz) |
| `write` / `writes` | `2` | `TRACE_WRITES` | Every CPU write cycle (full live `/ram` mirror in `tether`) |
| `all` | `3` | `TRACE_READS_WRITES` | Reads and writes (may omit known idle cycles identified via LIC/FIC or opcode heuristics) |
| `allplus` *(future)* | `4` | `TRACE_READS_WRITES_IDLES` | Reads, writes, **and** every idle cycle — for exact cycle-by-cycle timing of machine-code routines |

**Sensible defaults (so ordinary users never have to think about tracing):**
- **CoCo 2 & "Become CoCo 3" BASIC:** defaults to **`writes`** (`TRACE_WRITES`).
- **Real CoCo 3 (`coco3-basic.pak`, `coco3-hdbdos-sdc.pak`, `coco3-hdbdos-becker.pak`):** defaults to **`mirror`** (`TRACE_MIRROR_SCREEN`), keeping `http://localhost:8080/` live even at 1.79 MHz (`POKE 65497,0`) without HALTing the 6809E.
- **`on23-centiscope.pak`:** defaults to **`all`** (`TRACE_READS_WRITES`).
- **`on23-fdc.pak` & serial-console OS `.pak`s (`jamesbrown`, `fuzix`, `hatvan`, etc.):** default to **`none`** (`TRACE_NONE`).

**Overriding the tracing mode:**
```sh
./tether.sh -trace=none coco3-basic.pak cold        # disable USB screen mirroring
./tether.sh coco3-basic.pak cold trace=writes       # stream all 0.895 MHz writes for /ram
./tether.sh on23-fdc.pak trace=mirror cold          # add live web display to minimal FDC
```
In Tcl scripts (`run.tcl` or `TCL>`), set `set Config(trace) mirror` (or `none`, `writes`, `all`).
