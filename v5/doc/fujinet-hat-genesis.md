# FujiNet Hat Genesis — Assembly Bring-Up, Flashing & Test Guide

*(Looking for the RP2350B host boards? See [centipede32z-genesis.md](centipede32z-genesis.md) and [tfr911h-genesis.md](tfr911h-genesis.md).)*

This document is for the person who **assembles, flashes, tests, and ships** a new **FujiNet ESP32-DevKitC Hat** (`hat-fuji-40c` + bodges, or `hat-fuji-41d` + bodges) for Centipede 32z or TFR/911H. It walks through flashing a blank ESP32-DevKitC, verifying the 921,600-baud UART0 link and board bodges, testing WiFi + `google.com`, and optionally wiping bench WiFi credentials before shipping.

---

## Introduction & Choosing a Technique

There are **four techniques** for initializing a FujiNet Hat, formed by `{ cold-init, manual } × { scripts/*.sh, direct ./tether.sh / esptool commands }`:

| Technique | Method | Command | When to use |
|---|---|---|---|
| **Technique One** *(Recommended)* | Cold-init via demo script | `sh scripts/fujinet-hat-genesis-cold-init-demo.sh [--wipe-wifi] /dev/ttyACM0 /dev/ttyUSB0` | **Start here.** We hope Technique One works every time — it wraps `-just-cold-init-fujinet-esp32-devkitc`, checks `JAMESBROWN VERDICT: PASS`, and prints the ESP32's unique MAC address for your shipment log. |
| **Technique Two** | Manual steps via demo script | `sh scripts/fujinet-hat-genesis-manual-demo.sh [--wipe-wifi] /dev/ttyACM0 /dev/ttyUSB0` | Use if Technique One's combined cold-init fails and you want the script to run `esptool`, `-just-diagnose-fujinet`, `fujinet wifi`, `fujinet status`, `fujinet ping80`, and `--wipe-wifi` separately with narrated output. |
| **Technique Three** | Direct cold-init command | `./tether.sh -just-cold-init-fujinet-esp32-devkitc='SSID:PASS' -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0` | Use if you prefer running `./tether.sh` directly without wrapper scripts (also accepts `--skip-wifi` and `--wipe-wifi`). |
| **Technique Four** | Direct manual commands | `contrib/fujinet/esptool` + individual `./tether.sh` commands | Full manual fallback — zero wrapper scripts and zero combined cold-init logic. Ideal for troubleshooting a stubborn hat or solder joint. |

Because these field procedures are still young, **all four techniques are written out step-by-step below** (with deliberate redundancy so you can jump directly to any technique and follow it top to bottom).

---

## Critical Rules Before You Begin

1. **TWO USB CABLES — ONLY ONE HOST BOARD AND ONE HAT AT A TIME:**
   A FujiNet Hat must be seated on an **already-initialized Centipede 32z or TFR/911H host board** during Genesis, with **two USB cables** connected to your Linux PC:
   - **Cable 1 → Host board (Centipede 32z or TFR/911H):** enumerates as **`/dev/ttyACM0`**
   - **Cable 2 → ESP32-DevKitC on the FujiNet Hat:** enumerates as **`/dev/ttyUSB0`**
   Strongly unplug all other `/dev/ttyACM*` and `/dev/ttyUSB*` boards before starting so `/dev/ttyACM0` and `/dev/ttyUSB0` are 100% predictable and you cannot accidentally flash the wrong board.

2. **WIFI OPTIONS (`--skip-wifi` & `--wipe-wifi`) AND SHIPPING HYGIENE:**
   - **Default (neither flag):** Flashes firmware, verifies the 921,600-baud UART0 link, configures WiFi, waits for `CONNECTED (code 3)`, runs `fujinet ping80 google.com`, and **keeps** the WiFi credentials saved (convenient for your own bench).
   - **`--wipe-wifi` (Recommended before shipping!):** Performs the full WiFi + `ping80 google.com` RF/network verification, then **erases the ESP32 NVS partition (`0x9000`, 28 KB) and restores a factory-clean `littlefs.bin` (`0x570000`)**, and re-verifies the UART0 link — confirming the hat works over WiFi without shipping your private bench WiFi password!
   - **`--skip-wifi`:** Flashes firmware and verifies the 921,600-baud UART0 link + pin bodges only (no WiFi required; useful for offline bench assembly). Combine with `--wipe-wifi` (`--skip-wifi --wipe-wifi`) to also scrub any old credentials from a previously-used ESP32.
   - **Supplying WiFi credentials to the scripts (Techniques One & Two):** Set `WIFI_SSID` and `WIFI_PASS` in the environment (e.g., `export WIFI_SSID=mywifi WIFI_PASS=mysecret`). If `WIFI_SSID` is not set, the script prompts interactively (with normal visible echo so you can verify what you typed). Passwords are masked in echoed command lines.

3. **UNIQUE ID = FACTORY ESP32 MAC ADDRESS:**
   Unlike Centipede 32z and TFR/911H, FujiNet Hats do not use a custom flash label — every ESP32 already has a factory-burned unique **MAC address** (e.g., `C8:F0:9E:36:EB:34`), printed by `-just-diagnose-fujinet`. Record this MAC address in your shipment log.

---

## Prerequisites

- **Linux x86_64/amd64 PC** (the bundled `contrib/fujinet/esptool` binary is Linux x86_64) with **two known-good USB data cables** (one USB-C for the host board, one micro-USB/USB-C for the ESP32-DevKitC).
- Your Linux user should be in the `dialout` group so `/dev/ttyACM0` and `/dev/ttyUSB0` can be opened without `sudo`.
- An **already-initialized Centipede 32z or TFR/911H** host board (see [centipede32z-genesis.md](centipede32z-genesis.md) / [tfr911h-genesis.md](tfr911h-genesis.md)).
- A `tfr9/v5` release directory (containing `tether.sh`, `contrib/fujinet/{esptool,bootloader.bin,partitions.bin,firmware.bin,littlefs.bin}`, `scripts/fujinet-hat-genesis-*.sh`, and `jamesbrown.pak`) — or a built `tfr9/v5` source checkout alongside `fujinet-firmware`.

---

## Hardware Setup (Before Running Any Technique)

1. Unplug all other USB-serial devices (`/dev/ttyACM*`, `/dev/ttyUSB*`).
2. Seat the FujiNet Hat firmly onto J1 of the host Centipede 32z or TFR/911H (check pin 1 orientation!).
3. Plug USB Cable 1 into the host board (`/dev/ttyACM0`) and USB Cable 2 into the ESP32-DevKitC (`/dev/ttyUSB0`).
4. Confirm both serial ports are present:
   ```sh
   ./tether.sh -just-scan
   ls -l /dev/ttyUSB*
   ```

---

## Technique One (Recommended): Automated Cold-Init Demo Script

**Start with Technique One.** It invokes `-just-cold-init-fujinet-esp32-devkitc`, verifies `JAMESBROWN VERDICT: PASS`, confirms WiFi wipe (if requested), and extracts the ESP32 MAC address.

1. Connect the host board (`/dev/ttyACM0`) and ESP32-DevKitC (`/dev/ttyUSB0`) as above.
2. Run Technique One — choose one of the three WiFi modes:
   - **Bench test + keep WiFi (reads `WIFI_SSID`/`WIFI_PASS` env, or prompts interactively):**
     ```sh
     WIFI_SSID="your-ssid" WIFI_PASS="your-pass" \
       sh scripts/fujinet-hat-genesis-cold-init-demo.sh /dev/ttyACM0 /dev/ttyUSB0
     ```
     *(Or omit `WIFI_SSID`/`WIFI_PASS` to be prompted interactively with visible typing.)*
   - **Test WiFi + wipe credentials for customer shipment (recommended for shipping):**
     ```sh
     WIFI_SSID="your-ssid" WIFI_PASS="your-pass" \
       sh scripts/fujinet-hat-genesis-cold-init-demo.sh --wipe-wifi /dev/ttyACM0 /dev/ttyUSB0
     ```
   - **Offline bring-up (flash + 921,600-baud UART0 check only, no WiFi):**
     ```sh
     sh scripts/fujinet-hat-genesis-cold-init-demo.sh --skip-wifi /dev/ttyACM0 /dev/ttyUSB0
     ```
3. Watch the narrated output:
   - **Step 1:** Confirms `/dev/ttyUSB0` exists, runs `-just-scan`, and pings `/dev/ttyACM0`.
   - **Step 2:** Runs `-just-cold-init-fujinet-esp32-devkitc` (flashes all 4 `.bin` images, verifies 921,600-baud UART0 link, configures WiFi + runs `fujinet ping80 google.com` unless `--skip-wifi`, and wipes NVS + restores clean `littlefs.bin` if `--wipe-wifi`).
   - **Step 3:** Runs `-just-diagnose-fujinet`, checks **`JAMESBROWN VERDICT: PASS`**, prints the **ESP32 MAC address**, and (when `--wipe-wifi` is set) confirms WiFi is no longer connected.
4. Look for `FUJINET HAT COLD-INIT DEMO COMPLETE — ALL CHECKS PASSED!` and record the printed **ESP32 MAC** in your shipment log.

---

## Technique Two: Manual-Steps Demo Script

Use Technique Two if Technique One fails during `-just-cold-init-fujinet-esp32-devkitc` and you want an automated, chatty run that executes `esptool` and every `./tether.sh` command one at a time.

1. Connect the host board (`/dev/ttyACM0`) and ESP32-DevKitC (`/dev/ttyUSB0`).
2. Run Technique Two (supports the exact same `--wipe-wifi`, `--skip-wifi`, and `WIFI_SSID`/`WIFI_PASS` or interactive prompt):
   ```sh
   sh scripts/fujinet-hat-genesis-manual-demo.sh --wipe-wifi /dev/ttyACM0 /dev/ttyUSB0
   ```
   *(Omit `--wipe-wifi` to keep WiFi saved on your bench, or pass `--skip-wifi` for offline bring-up.)*
3. Watch each individual step run with narrated `[CHECK OK]` verification:
   - **Step 1:** Verifies `/dev/ttyUSB0` and pings `/dev/ttyACM0`.
   - **Step 2:** Runs `esptool write-flash` for `bootloader.bin` (`0x1000`), `partitions.bin` (`0x8000`), `firmware.bin` (`0x10000`), and `littlefs.bin` (`0x570000`).
   - **Step 3:** Runs `-just-diagnose-fujinet` and checks `JAMESBROWN VERDICT: PASS` + extracts MAC.
   - **Steps 4–6** *(skipped if `--skip-wifi`)*: Injects `fujinet wifi`, polls `fujinet status` for `CONNECTED (code 3)`, and runs `fujinet ping80 google.com`.
   - **Step 7** *(if `--wipe-wifi`)*: Runs `esptool erase-region 0x9000 0x7000`, restores `littlefs.bin` at `0x570000`, and re-verifies `-just-diagnose-fujinet`.
4. Look for `FUJINET HAT MANUAL DEMO COMPLETE — ALL CHECKS PASSED!` and log the ESP32 MAC.

---

## Technique Three: Direct Automated Cold-Init Command (`./tether.sh`)

Use Technique Three to run `./tether.sh -just-cold-init-fujinet-esp32-devkitc` directly without any `scripts/*.sh` wrapper.

1. Connect the host board (`/dev/ttyACM0`) and ESP32-DevKitC (`/dev/ttyUSB0`).
2. Run one of:
   - **Test WiFi + keep saved:**
     ```sh
     ./tether.sh -just-cold-init-fujinet-esp32-devkitc='your-ssid:your-pass' \
       -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0
     ```
   - **Test WiFi + wipe credentials for shipping:**
     ```sh
     ./tether.sh -just-cold-init-fujinet-esp32-devkitc='your-ssid:your-pass' --wipe-wifi \
       -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0
     ```
   - **Flash + UART0 link check only (no WiFi):**
     ```sh
     ./tether.sh -just-cold-init-fujinet-esp32-devkitc=none --skip-wifi \
       -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0
     ```
3. Run an independent final check and record the `MAC:` line:
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-fujinet
   ```

---

## Technique Four: Direct Manual Commands (Full Manual Fallback)

Use Technique Four when troubleshooting with zero scripts and zero combined commands.

1. **Verify both USB devices:**
   ```sh
   ./tether.sh -just-scan
   ls -l /dev/ttyUSB0
   ```
2. **Flash all 4 FujiNet images via `esptool`:**
   ```sh
   contrib/fujinet/esptool --port /dev/ttyUSB0 --baud 460800 write-flash \
     0x1000   contrib/fujinet/bootloader.bin \
     0x8000   contrib/fujinet/partitions.bin \
     0x10000  contrib/fujinet/firmware.bin \
     0x570000 contrib/fujinet/littlefs.bin
   ```
   *(Wait 3 seconds for the ESP32 to boot.)*
3. **Verify pin bodges and 921,600-baud UART0 link (and record the `MAC:` address):**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-fujinet
   ```
   Confirm `JAMESBROWN VERDICT: PASS`, `Audio/GPIO 8: clear`, and `TX=GPIO12 (IO33) / RX=GPIO13 (IO21), 921600 baud, normal`.
4. **Configure WiFi (optional — skip if offline):**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-inject 'fujinet wifi "your-ssid" "your-pass"'
   ```
5. **Wait a few seconds and check WiFi connection (`CONNECTED (code 3)`):**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-inject 'fujinet status'
   ```
6. **Verify end-to-end DNS + TCP:80 connectivity:**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-inject 'fujinet ping80 google.com'
   ```
7. **Wipe bench WiFi credentials before shipping (optional):**
   ```sh
   contrib/fujinet/esptool --port /dev/ttyUSB0 --baud 460800 erase-region 0x9000 0x7000
   contrib/fujinet/esptool --port /dev/ttyUSB0 --baud 460800 write-flash 0x570000 contrib/fujinet/littlefs.bin
   ```
   Wait 3 seconds and re-run `./tether.sh --wire /dev/ttyACM0 -just-diagnose-fujinet` to confirm `JAMESBROWN VERDICT: PASS` with WiFi disconnected.

---

## Interpreting `-just-diagnose-fujinet`

A healthy FujiNet Hat reports:
- **Pin Probe:** `GPIO 10 (H10CD): HIGH`, `GPIO 12 (H12): HIGH`, `GPIO 13 (H13): HIGH`, `GPIO 14/15: FLOAT`.
- **Audio/GPIO 8:** `clear (GPIO 8/9 floating, no SN76489 PWM conflict)`. If GPIO 8 or 9 reads driven (`DRV_HIGH`/`DRV_LOW`), check that resistors R1/R2 are removed on a `hat-fuji-40c` board.
- **UART0 Link:** `MATCH: TX=GPIO12 RX=GPIO13 baud=921600 polarity=normal`. If this fails, check the 40c TX/RX bodges (`J2-8 -> IO33`, `J3-15 -> IO21`) or the 41d `IO13 <-> IO21` bodge. *(In a source checkout, `sh scripts/diagnose_fujinet.sh matrix` can test every single J1-to-ESP32 trace directly over `/dev/ttyUSB0`.)*
- **Verdict:** `JAMESBROWN VERDICT: PASS — This FujiNet hat IS expected to work with jamesbrown!`.

---

## Live Functional Smoke Test (`jamesbrown.pak`)

Once the hat passes Genesis (and has WiFi configured for your bench test), keep the ESP32-DevKitC powered via its own USB cable (either left on your PC or moved to a USB power-only cable/charger — the host board does **not** power the FujiNet Hat) and boot NitrOS-9 Level 2 with the **physical FujiNet Hat** (`jamesbrown.pak`, *not* `foggy-jamesbrown.pak`):

```sh
./tether.sh --wire /dev/ttyACM0 jamesbrown.pak
```
*(In a source checkout, use `build/paks/jamesbrown.pak`.)*

At the NitrOS-9 shell prompt, verify:
```text
fnstatus
fnhosts
```
Confirm `fnstatus` reports the hat's SSID/IP/MAC and `fnhosts` lists the configured TNFS host slots. Press `Ctrl-]` (`^]`) to exit `tether`.

*(If you ran `jamesbrown.pak` with your bench WiFi configured and are about to ship the hat, run Step 7 of Technique Four — or re-run Technique One with `--skip-wifi --wipe-wifi` — to scrub your bench WiFi credentials before boxing!)*

---

## Pre-Shipment Checklist

- [ ] Visual solder & bodge inspection (`hat-fuji-40c` R1/R2 removed + TX/RX bodges, or `hat-fuji-41d` IO13↔IO21 bodge).
- [ ] All 4 ESP32 images flashed from `contrib/fujinet/` (`bootloader`, `partitions`, `firmware`, `littlefs`).
- [ ] `-just-diagnose-fujinet` reports **`JAMESBROWN VERDICT: PASS`** (`921600` normal, `Audio/GPIO 8: clear`).
- [ ] WiFi + `fujinet ping80 google.com` verified on bench.
- [ ] Bench WiFi credentials wiped (`--wipe-wifi`) before customer shipment.
- [ ] Unique ESP32 **MAC address** recorded in shipment log.

---

## Troubleshooting

| Symptom | Likely Cause / Fix |
|---|---|
| `esptool` hangs on `Connecting........_____` | Hold the ESP32-DevKitC's **`BOOT`** button while `esptool` connects, then release once writing begins. Also try a known-good USB data cable. |
| `/dev/ttyUSB0` not found | Check `ls /dev/ttyUSB*` and `dmesg | tail`. Ensure your USB cable carries data (not charge-only) and your user is in the `dialout` group. |
| `Audio/GPIO 8` conflict reported | On `hat-fuji-40c`, R1/R2 must be removed so ESP32 pins don't fight TFR/911H SN76489 PWM audio on GPIO 8. |
| UART0 scan fails (no 921,600-baud reply) | Check hat seating on J1, verify 40c TX/RX bodges or 41d `IO13 <-> IO21` bodge, and confirm the ESP32 was flashed with `fujinet-coco-devkitc-centipede` (`contrib/fujinet/`). |
| `WiFi did not reach CONNECTED (code 3)` | Double-check SSID/password spelling (remember ESP32 only supports **2.4 GHz** WiFi, not 5 GHz!). |
