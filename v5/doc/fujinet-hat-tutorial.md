# FujiNet Hat User Tutorial — Concepts, Quick Start & Complete Guide

*(Looking for the host RP2350B boards? See [tfr911h-tutorial.md](tfr911h-tutorial.md) and [centipede32z-tutorial.md](centipede32z-tutorial.md).)*

Welcome to the **FujiNet ESP32-DevKitC Hat** for **TFR/911H** and **Centipede 32z**! The FujiNet Hat plugs onto header **J1** of either board and gives your 6809/6309 real **2.4 GHz WiFi**, **TNFS network disk drives (`/x0`–`/x3`)**, **HDB-DOS Becker DriveWire**, **NTP network time**, and classic FujiNet apps (`fnweather`, `fnnews`, `fnstocks`, `fnbounce`, `fnbattleship`) — all over a dedicated 921,600-baud UART link between the RP2350B and the ESP32.

This tutorial is written for someone new to the FujiNet Hat. If your hat is already flashed and configured for your WiFi, jump straight into [Chapter 1: Quick Start](#chapter-1-quick-start). If your hat is brand new (blank ESP32), needs firmware flashing, or needs bench WiFi setup/wiping, see [fujinet-hat-genesis.md](fujinet-hat-genesis.md) first.

---

## Table of Contents

1. [Chapter 1: Quick Start](#chapter-1-quick-start)
2. [Chapter 2: Core Concepts](#chapter-2-core-concepts)
3. [Chapter 3: Guide to Every `.pak` That Uses the FujiNet Hat](#chapter-3-guide-to-every-pak-that-uses-the-fujinet-hat)
4. [Chapter 4: Invoking `tether.sh` and the 8 Cross-Platform Binaries](#chapter-4-invoking-tethersh-and-the-8-cross-platform-binaries)
5. [Chapter 5: The `--just-*` Utility & Diagnostic Commands](#chapter-5-the---just--utility--diagnostic-commands)
6. [Chapter 6: Using the Browser Console (`http://localhost:8080/`–`:8099`) & FujiNet WebUI](#chapter-6-using-the-browser-console-httplocalhost80808099--fujinet-webui)
7. [Chapter 7: Troubleshooting & Next Steps](#chapter-7-troubleshooting--next-steps)
8. [Chapter 8: Advanced Concepts (Hardware Bodges, UART Link, `fujinet` Tcl & Custom Builds)](#chapter-8-advanced-concepts-hardware-bodges-uart-link-fujinet-tcl--custom-builds)

---

## Chapter 1: Quick Start

Let's be optimistic — if your FujiNet Hat is already flashed and seated on an initialized TFR/911H or Centipede 32z, connect:
1. A **USB-C data cable** from your PC to the host board (TFR/911H or Centipede 32z).
2. A **separate USB power cable** into the FujiNet Hat's own ESP32-DevKitC USB port — **the host board does NOT power the FujiNet Hat**. For normal everyday operation, a power-only USB wall adapter, powered hub, or PC USB port is fine (you only need a PC **data** connection on `/dev/ttyUSB0` when flashing firmware or wiping WiFi during Genesis).

### 1. Check the FujiNet Hat Health

Open a terminal in your unpacked `tfr9-release-...` folder (or `v5/` source checkout) and run:
```sh
./tether.sh --just-diagnose-fujinet
```
*(If you have multiple boards attached, add `--id=t201` or `--id=z201`.)*

You should see:
```text
JAMESBROWN VERDICT: PASS — This FujiNet hat IS expected to work with jamesbrown!
  - Hardware:     GPIO 12/13 @ 921600 normal
  - FujiNet FW:   v1.6.2-dev  (MAC C8:F0:9E:36:EB:34)
  - Audio/GPIO 8: clear (GPIO 8/9 floating, no SN76489 PWM conflict)
```
*(If WiFi isn't configured yet, configure it in one command right from your PC — use a **2.4 GHz** network:)*
```sh
./tether.sh --just-inject 'fujinet wifi "Your24GHzSSID" "YourPassword"'
./tether.sh --just-inject 'fujinet status'
```
*(If `-just-diagnose-fujinet` fails or the ESP32 is blank, see [fujinet-hat-genesis.md](fujinet-hat-genesis.md).)*

### 2. Boot `jamesbrown.pak` (NitrOS-9 Level 2 + Real FujiNet Hat)

```sh
./tether.sh jamesbrown.pak
```
*(In a source checkout, use `build/paks/jamesbrown.pak`.)*

At the NitrOS-9 `OS9:` prompt in your terminal, try:
```text
fnstatus
fnweather
fnnews
fnconfig
```
Press **`Ctrl-]`** (`^]`) to quit `tether` when you are finished (`Ctrl-C` is sent into NitrOS-9).

If `fnstatus` showed your real IP address and `fnweather` printed your live local forecast — your FujiNet Hat is online and working!

---

## Chapter 2: Core Concepts

Ordinary use of the FujiNet Hat only requires a handful of practical concepts. *(For PCB revision 40c vs. 41d hardware bodges, UART0 pin mappings, ESP32 partition offsets, and low-level `fujinet` Tcl debugging, see [Chapter 8: Advanced Concepts](#chapter-8-advanced-concepts-hardware-bodges-uart-link-fujinet-tcl--custom-builds).)*

### 1. Physical FujiNet Hat (`jamesbrown.pak`) vs. USB-Simulated `foggynet` (`foggy-jamesbrown.pak`)
- **`jamesbrown.pak`** (and `coco*-hdbdos-becker.pak hat`) talks to your **physical ESP32 FujiNet Hat** over 921,600-baud UART0 — real 2.4 GHz WiFi, real ESP32 microSD slot, and its own web admin page on your LAN.
- **`foggy-jamesbrown.pak`** (and `coco*-hdbdos-becker.pak` without `hat`) runs the exact same software using `tether`'s built-in USB simulator (**`foggynet`**), without touching the physical ESP32 Hat. Make sure you launch **`jamesbrown.pak`** (or pass `hat` to HDB-DOS Becker) when you want to use the physical hat!

### 2. Host Slots (`0`–`7`) vs. Device Slots (`0`–`3` → `/x0`–`/x3`)
FujiNet separates *where disk images live* from *which drive letter they are mounted on*:
- **Host slots (`0`–`7`):** Slot `0` is **`SD`** (the microSD card on your FujiNet Hat); slots `1`–`7` are remote **TNFS servers** on the Internet or your LAN (such as `tnfs.fujinet.online` or `apps.irata.online`).
- **Device slots (`0`–`3`):** Map 1-to-1 to NitrOS-9 DriveWire RBF drives **`/x0`**, **`/x1`**, **`/x2`**, **`/x3`**.
  - Mount extra OS-9 `.dsk` images on **`/x1`–`/x3`** (leave `/x0` free in case a disk uses `/x0` as root).
  - Use **`fnconfig`** (interactive TUI menu) to add TNFS hosts, browse remote directories, and mount `.dsk` images onto `/x1`–`/x3`, then run `dir /x1` in NitrOS-9! *(See `jamesbrown-fujinet-guide.md` for full CLI scripting examples like `fnsethost`, `fnmount`, `fnsetdevfile`, `fnmountimg`.)*

### 3. 2.4 GHz WiFi Only & Two USB Cables (Dedicated Hat Power)
- The ESP32-DevKitC supports **2.4 GHz WiFi only** (not 5 GHz).
- **The FujiNet Hat requires its own USB power cable at all times** — it is **not** powered by the host TFR/911H or Centipede 32z over J1.
- **Normal everyday operation:** Connect a USB data cable to the host board (TFR/911H or Centipede 32z), plus a **second USB cable for power** into the ESP32-DevKitC's own USB port (a 5 V USB wall charger, power bank, or PC USB port all work — data is not needed during normal use).
- **Flashing / Genesis / WiFi wiping:** That second USB cable on the ESP32-DevKitC must be a **data** cable plugged into your PC (`/dev/ttyUSB0`) so `esptool` can write flash or wipe WiFi credentials.

### 4. Persisting Disk Changes (`-pak-state`) & Saving FujiNet Settings
- **FujiNet settings** (WiFi SSID/password, host slots, device slot assignments) are stored persistently inside the ESP32's own flash — they survive host reboots automatically.
- **Guest NitrOS-9 root disk changes** (files you save to `/dd` inside `jamesbrown.pak`) are temporary unless you pass `-pak-state=<dir>`:
  ```sh
  ./tether.sh -pak-state="$HOME/pak-state" jamesbrown.pak
  ```

### 5. Quitting `tether` (`Ctrl-]` vs. `Ctrl-C`)
In `jamesbrown.pak`, `Ctrl-C` is forwarded to NitrOS-9 — press **`Ctrl-]`** (`^]`) to exit `tether`. In BASIC HDB-DOS (`coco3-hdbdos-becker.pak hat`), press **`Ctrl-C`** to exit `tether`.

---

## Chapter 3: Guide to Every `.pak` That Uses the FujiNet Hat

Every `.pak` below works on **both TFR/911H and Centipede 32z** (with your FujiNet Hat seated on J1):

### 1. `jamesbrown.pak` *(Primary FujiNet Hat Experience)*
- **What it is:** **JamesBrown NitrOS-9 Level 2** configured for a **physical FujiNet Hat** over UART0 at 921,600 baud. Includes Unix tools (`ls`, `vi`, `man unix`), `basic09`, `tetris`, `info`, and the complete FujiNet suite in `/DD/CMDS`:
  - `fnstatus` — firmware version, WiFi status, IP, MAC
  - `fnconfig` — full-screen TUI for WiFi, host slots, TNFS directory browser, and `/x0`–`/x3` mounting
  - `fnlisthosts`, `fnsethost`, `fnmount`, `fnlistdevs`, `fnsetdevfile`, `fnmountimg`, `fngetdevfile` — command-line host/disk management
  - `fnweather`, `fnnews`, `fnstocks`, `fnbounce`, `fnbattleship` — live Internet apps & games!
- **Command:** `./tether.sh jamesbrown.pak` (quit with **`Ctrl-]`**).
- **Pak options:**
  - `128k` | `256k` | `512k` (default) | `2m` (guest RAM size on TFR/911H and CoCo 2)
  - `coco2` | `coco3` (Centipede 32z host override)
  - `drive0=<path>`, `-pak-state=<dir>`
- **Known quirks:**
  - `dir /x1` requires an **OS-9 RBF** `.dsk` image (look for `(OS-9)` folders on `apps.irata.online`), not a Disk BASIC (DECB) `.dsk`.
  - If `fnstatus` times out, verify the hat with `./tether.sh --just-diagnose-fujinet`.

### 2. `coco3-hdbdos-becker.pak` with `hat`
- **What it is:** **CoCo 3 Super Extended Color BASIC 2.1 + HDB-DOS 1.5 (Becker DriveWire)** routed to your **physical FujiNet Hat** instead of USB `foggynet`. Lets CoCo 3 BASIC mount and boot DECB `.dsk` images straight from your FujiNet Hat's microSD card or TNFS servers!
- **Command:**
  ```sh
  ./tether.sh coco3-hdbdos-becker.pak hat
  ```
- **Pak options:**
  - **`hat`** *(required to use the physical FujiNet Hat — without `hat`, this pak uses USB `foggynet`!)*
  - `128k` | `256k` | `512k` | `2m`, `coco2` | `coco3`, `cold` | `warm`, `drive0=`..`drive1=` (FDC floppies after `DRIVE OFF 1`), `-pak-state=<dir>`.
- **Known bugs:** On a physical CoCo 3 with Centipede 32z, `http://localhost:8080/` shows `@@@@@@...` (use your CoCo 3's monitor; web-page typing still works).

### 3. `coco2-hdbdos-becker.pak` with `hat`
- **What it is:** **CoCo 2 Extended Color BASIC 1.1 + HDB-DOS 1.5 (Becker DriveWire)** routed to your **physical FujiNet Hat**.
- **Command:**
  ```sh
  ./tether.sh coco2-hdbdos-becker.pak hat
  ```
- **Pak options:** **`hat`** *(required for physical hat)*, `drive0=`..`drive1=`, `-pak-state=<dir>`.

### 4. Companion USB-Only `.pak` (No Hat Needed): `foggy-jamesbrown.pak`
- **What it is:** If you want to test JamesBrown apps or compare behavior against your physical FujiNet Hat, `./tether.sh foggy-jamesbrown.pak` runs the exact same NitrOS-9 disk over USB `foggynet` without using the ESP32 Hat.

---

## Chapter 4: Invoking `tether.sh` and the 8 Cross-Platform Binaries

All FujiNet Hat commands run through your host board's `tether` connection:

### Using `./tether.sh` (Linux, macOS, Git Bash / MSYS2)
`./tether.sh` automatically selects `$TETHER`, `build/tether`, or the matching `bin/tether.<os>-<arch>.exe`, translates `--id=<ID>` to `-wire=id=<ID>`, and auto-selects a single attached board.

### The 8 Pre-Compiled `tether` Binaries
A full `tfr9-release-<date>.zip` includes **8 static binaries** under `bin/`:

| Binary in `bin/` | Operating System & Architecture | Notes |
|---|---|---|
| `tether.linux-amd64.exe` | Linux 64-bit (`x86_64`) | Supports all commands **including** `-just-cold-init-fujinet-esp32-devkitc` (bundled `contrib/fujinet/esptool` is Linux `x86_64`) |
| `tether.linux-386.exe` | Linux 32-bit (`x86`) | Runtime, diagnostics, and `.pak` launches |
| `tether.linux-arm64.exe` | Linux 64-bit ARM (Raspberry Pi 64-bit) | Runtime, diagnostics, and `.pak` launches |
| `tether.linux-arm-7.exe` | Linux 32-bit ARMv7 (Raspberry Pi 32-bit) | Runtime, diagnostics, and `.pak` launches |
| `tether.mac-arm64.exe` | macOS Apple Silicon | Clear quarantine once: `xattr -dr com.apple.quarantine .` |
| `tether.mac-amd64.exe` | macOS Intel (`x86_64`) | Clear quarantine once: `xattr -dr com.apple.quarantine .` |
| `tether.win-amd64.exe` | Windows 64-bit (`x86_64`) | Use spaces instead of `=` in PowerShell (`.\bin\tether.win-amd64.exe -wire id=z201 jamesbrown.pak`) |
| `tether.win-386.exe` | Windows 32-bit (`x86`) | Same PowerShell quoting rules as `win-amd64` |

*(Linux users: make sure your user is in `dialout` or `uucp` so both `/dev/ttyACM0` and `/dev/ttyUSB0` open without `sudo`.)*

---

## Chapter 5: The `--just-*` Utility & Diagnostic Commands

These one-shot commands (single-dash `-just-*` and double-dash `--just-*` both work) let you inspect, configure, flash, and verify your FujiNet Hat directly from your PC terminal:

### FujiNet Hat Diagnostics & Configuration
| Command | What it does |
|---|---|
| `./tether.sh --id=z201 --just-diagnose-fujinet` | Full electrical pin probe (J1 GPIO 10–19 + GPIO 8/9 audio check), 921,600-baud UART0 auto-scan, `OP_TIME`, FujiNet firmware version, MAC, WiFi status, host/device slots, and `JAMESBROWN VERDICT: PASS/FAIL`. |
| `./tether.sh --id=z201 --just-inject 'fujinet status'` | Prints live FujiNet firmware version, clock, WiFi SSID/IP/MAC, and host/device slots. |
| `./tether.sh --id=z201 --just-inject 'fujinet wifi "SSID" "PASS"'` | Configures 2.4 GHz WiFi credentials on the hat via the host board (the hat still needs its own USB power cable, though no PC data connection on `/dev/ttyUSB0` is needed). |
| `./tether.sh --id=z201 --just-inject 'fujinet ping80 google.com'` | Runs an end-to-end DNS + TCP port 80 test through the RP2350B → UART0 → ESP32 → WiFi → Internet. |
| `./tether.sh --id=z201 --just-inject 'fujinet pins'` | Prints electrical pin states on J1 (`GPIO 8..19`). |

### Cold-Init, Flashing & Pre-Shipment WiFi Wipe (Linux `x86_64`, requires `-wire` + `-esp32wire`)
| Command | What it does |
|---|---|
| `./tether.sh -just-cold-init-fujinet-esp32-devkitc='SSID:PASS' -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0` | Flashes all 4 `contrib/fujinet/*.bin` images, verifies 921,600-baud UART0, configures WiFi, waits for `CONNECTED (code 3)`, and runs `fujinet ping80 google.com`. |
| `... --wipe-wifi` | Runs the full WiFi + `ping80` test, then **erases ESP32 NVS (`0x9000`+`0x7000`) and restores clean `littlefs.bin` (`0x570000`)** so bench WiFi credentials aren't shipped! |
| `./tether.sh -just-cold-init-fujinet-esp32-devkitc=none --skip-wifi -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0` | Flashes all 4 images and verifies 921,600-baud UART0 + pin bodges offline (no WiFi required). |

### Host-Board Commands Commonly Used Alongside the Hat
| Command | What it does |
|---|---|
| `./tether.sh --just-scan` | Lists attached host boards (Centipede 32z / TFR/911H) with `/dev/ttyACM*` paths and IDs. |
| `./tether.sh --just-list-sessions` | Lists active `tether` web sessions on `localhost:8080..8099`. |
| `./tether.sh --id=z201 --just-diagnose-rp2350b` | Checks all 48 host RP2350B GPIOs (also flags unbodged `hat-fuji-40c` R2 conflict on GPIO 8!). |
| `./tether.sh --id=z201 --just-restart=27` | Cleanly returns the host board to Phase 1 (`TCL>`) before running `fujinet` Tcl commands. |

---

## Chapter 6: Using the Browser Console (`http://localhost:8080/`–`:8099`) & FujiNet WebUI

With a FujiNet Hat, there are **two distinct web pages** you may use:

### 1. `tether`'s Local Console (`http://localhost:8080/`–`:8099`)
- Starts automatically whenever you launch `tether` (stepping across `:8080..:8099` if multiple boards are running; use `--session=Name` and `--just-list-sessions` to keep track of tabs).
- **For `coco2-hdbdos-becker.pak hat` and `coco3-hdbdos-becker.pak hat`:** Renders the CoCo 2 / CoCo 3 screen on the 640×500 canvas and forwards browser keyboard (`Esc`=BREAK, `Home`/`F12`=CLEAR, `F1`/`F2`=CoCo 3 F1/F2, arrows) and mouse-as-joystick to the guest. *(On a physical CoCo 3 with Centipede 32z, browser typing works while video uses the CoCo 3's own monitor.)*
- **For `jamesbrown.pak`:** NitrOS-9 runs as a text terminal right inside your PC terminal window, so you don't need `localhost:8080` for display — though `http://localhost:8080/session` and `/pico_rpc/*` remain available for session discovery and automation.

### 2. The FujiNet Hat's Own WebUI (`http://<FujiNet-IP>/`)
- Because the physical ESP32 FujiNet Hat joins your local 2.4 GHz WiFi network, it runs **FujiNet's built-in web administration interface** at the IP address printed by `--just-diagnose-fujinet` or `fnstatus` (for example, `http://192.168.4.27/` or `http://fujinet.local/`).
- Open that IP address in any browser on your LAN to manage WiFi networks, edit host slots (`0`–`7`), browse/upload files on the hat's microSD card, mount `.dsk` images into device slots (`0`–`3`), and inspect printer/modem settings visually!

---

## Chapter 7: Troubleshooting & Next Steps

| Symptom | Fix |
|---|---|
| `fnstatus` times out or `--just-diagnose-fujinet` reports `IDLE/UNBODGED TX` / no reply | First check that the FujiNet Hat has **its own USB power cable plugged into the ESP32-DevKitC** (the host board does not power the hat). Then exit with `Ctrl-]` and run `./tether.sh --just-diagnose-fujinet` to confirm J1 seating and `contrib/fujinet/` (`fujinet-coco-devkitc-centipede`) firmware. |
| WiFi won't connect (`CONNECTED (code 3)` never appears) | Verify your router broadcasts **2.4 GHz** WiFi (ESP32 does not support 5 GHz) and check SSID/password spelling. |
| `Audio/GPIO 8` conflict reported | On `hat-fuji-40c`, resistors **R1 and R2** must be removed so ESP32 pins don't fight TFR/911H's SN76489 PWM audio on GPIO 8. |
| `dir /x1` gives an OS-9 error on a mounted `.dsk` | Check that the `.dsk` is an **OS-9 RBF** disk (not a Disk BASIC DECB floppy image) and that the host slot is mounted (`fnmount`). |
| `esptool` hangs at `Connecting........_____` | Hold the ESP32-DevKitC's **`BOOT`** button while `esptool` connects, then release once writing starts. |
| Want to use JamesBrown without a physical hat | Launch `./tether.sh foggy-jamesbrown.pak` instead! |

### Related Guides
- [fujinet-hat-genesis.md](fujinet-hat-genesis.md) — Step-by-step flashing, diagnostics, and pre-shipment `--wipe-wifi` procedures (all 4 techniques).
- [jamesbrown-fujinet-guide.md](jamesbrown-fujinet-guide.md) & `jamesbrown-manual.pdf` — Complete guide to `fnconfig`, TNFS mounting, and `/DD/CMDS` FujiNet apps.
- [tfr911h-tutorial.md](tfr911h-tutorial.md) & [centipede32z-tutorial.md](centipede32z-tutorial.md) — Full tutorials for the host RP2350B boards.

---

## Chapter 8: Advanced Concepts (Hardware Bodges, UART Link, `fujinet` Tcl & Custom Builds)

Ordinary users do not need this chapter — read it if you are assembling/bodging a `hat-fuji-40c` or `hat-fuji-41d` PCB, debugging a solder joint, or building custom `fujinet-firmware`.

### 1. RP2350B J1 Pinout & Board Revision Bodges (`40c` vs. `41d`)
The RP2350B communicates with the ESP32-DevKitC over **UART0 at 921,600 baud (normal polarity)** via header J1:
- **GPIO 12 (J1-9, RP2350B UART0 TX)** → **ESP32 IO33** (FujiNet UART RX)
- **GPIO 13 (J1-11, RP2350B UART0 RX)** ← **ESP32 IO21** (FujiNet UART TX; on `hat-fuji-41d`, J2-15 routes to IO13, so a bodge ties IO13 ↔ IO21 and firmware leaves IO13 hi-Z)
- **GPIO 10 (J1-5, `H10CD`)** ← **ESP32 IO22** (`PIN_CD`, 1 K pull-up)
- **GPIO 8 & 9 (J1-1 / J1-3):** Must stay **unconnected (R1 & R2 removed on `hat-fuji-40c`)** so TFR/911H's SN76489 PWM audio on GPIO 8 has no contention.

In a source checkout, with **both** the host board (`/dev/ttyACM0`) and ESP32 (`/dev/ttyUSB0`) connected, `sh scripts/diagnose_fujinet.sh matrix` holds the ESP32 in ROM bootloader and sweeps every RP2350B pin `GPIO 8..19` while reading the ESP32's live `GPIO_IN_REG` to pinpoint any open trace, missing bodge, or solder bridge.

### 2. ESP32 8 MB Flash Partition Layout (`fujinet-coco-devkitc-centipede`)
| Partition | Offset | Size | Purpose |
|---|---|---|---|
| `bootloader.bin` | `0x001000` | — | ESP32 2nd-stage bootloader |
| `partitions.bin` | `0x008000` | 4 KB | Partition table |
| `nvs` | `0x009000` | 28 KB (`0x7000`) | ESP-IDF NVS (includes cached WiFi STA credentials; erased by `--wipe-wifi`) |
| `main` (`firmware.bin`) | `0x010000` | 5 MB (`0x500000`) | FujiNet CoCo Centipede firmware (`921600` baud, RX=IO33, TX=IO21) |
| `update` | `0x510000` | 384 KB | OTA/update slot |
| `storage` (`littlefs.bin`) | `0x570000` | 2.6 MB (`0x290000`) | LittleFS holding WebUI, `fnconfig.ini`, `/ca.pem` (restored by `--wipe-wifi`) |

### 3. Low-Level `fujinet` Tcl Commands (Phase 1 `TCL>`)
In Phase 1 (`./tether.sh -bootmode=27`), the built-in `fujinet` Tcl command exposes `fujinet diag`, `fujinet pins`, `fujinet scan`, `fujinet status`, `fujinet wifi <ssid> ?pass?`, `fujinet ping80 <host>`, and `fujinet pin <gpio> <0|1|z>` for interactive bus debugging.

### 4. Rebuilding `fujinet-firmware` from Source
In a source checkout with `../fujinet-firmware` cloned alongside `tfr9`, run `make flash-fujinet` (invokes `scripts/flash-fujinet.sh`, supporting `--keep-fs` to preserve LittleFS and `--rebuild` to recompile with PlatformIO for environment `fujinet-coco-devkitc-centipede`).
