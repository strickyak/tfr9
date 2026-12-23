# TFR/911H Genesis — Assembly Bring-Up, Initialization & Test Guide

*(Looking for the other boards? See [centipede32z-genesis.md](centipede32z-genesis.md) and [fujinet-hat-genesis.md](fujinet-hat-genesis.md).)*

This document is for the person who **assembles, initializes, tests, and ships** a new **TFR/911H** board. It walks through bringing a freshly soldered RP2350B board (with or without a 63C09E/6809E CPU in its 40-pin socket) from blank flash to flashed, uniquely labeled, LittleFS-formatted, electrically diagnosed, and verified with a live `.pak` boot.

---

## Introduction & Choosing a Technique

There are **four techniques** for initializing a TFR/911H board, formed by `{ cold-init, manual } × { scripts/*.sh, direct ./tether.sh commands }`:

| Technique | Method | Command | When to use |
|---|---|---|---|
| **Technique One** *(Recommended)* | Cold-init via demo script | `sh scripts/tfr911h-genesis-cold-init-demo.sh <ID> /dev/ttyACM0` | **Start here.** We hope Technique One works every time — it automates flashing, labeling, LittleFS formatting, built-in `turbo9os` smoke boot, scanning, 48-GPIO + 63x09E CPU socket diagnostics, and `--id` verification with narrated output. |
| **Technique Two** | Manual steps via demo script | `sh scripts/tfr911h-genesis-manual-demo.sh <ID> /dev/ttyACM0` | Use if Technique One's combined `-just-cold-init-tfr911h` step fails and you want the script to run each individual command one at a time so you can see exactly where it stops. |
| **Technique Three** | Direct cold-init command | `./tether.sh -just-cold-init-tfr911h=<ID> -wire=/dev/ttyACM0` | Use if you prefer running `./tether.sh` directly without wrapper scripts, then running `-just-scan` and `-just-diagnose-rp2350b` yourself. |
| **Technique Four** | Direct manual commands | `cp` + individual `./tether.sh -just-*` commands | Full manual fallback — zero wrapper scripts and zero combined cold-init logic. Ideal for troubleshooting a stubborn board or unfamiliar Linux environment. |

Because these field procedures are still young, **all four techniques are written out step-by-step below** (with deliberate redundancy so you can jump directly to any technique and follow it top to bottom without flipping back and forth).

---

## Critical Rules Before You Begin

1. **UNPLUG ALL OTHER BOARDS DURING GENESIS (ONE BOARD AT A TIME):**
   Strongly avoid having more than one TFR/911H, Centipede 32z, Raspberry Pi Pico, or other USB-serial (`/dev/ttyACM*`) board plugged into your PC while doing Genesis. With only the single target board connected:
   - Its BOOTSEL drive is unambiguously `/media/$USER/RP2350/`.
   - Its USB serial device is predictably **`/dev/ttyACM0`** every time (even across reboots).
   - You cannot accidentally overwrite the firmware or flash label of another board.

2. **ALWAYS GIVE EVERY BOARD A UNIQUE ID:**
   You **must** pass a unique board ID on the `scripts/tfr911h-genesis-*.sh` command line (and in `-just-cold-init-tfr911h=<ID>` or `-just-set-label`).
   - Pick the next unused ID from your production/shipment log (e.g., `t201`, `t202`, `t203`, ...).
   - Use short printable ASCII with **no spaces, commas (`,`), or equals signs (`=`)**.
   - **Do not rely on the script's built-in default (`t201`)** for multiple boards — `tether --id=<ID>` selects boards by this ID, and duplicate IDs will collide if two boards are ever plugged into the same host.

---

## Prerequisites

- **Linux PC** (x86_64 or Raspberry Pi) with a known-good **USB-C data cable** (avoid charge-only cables; prefer a direct PC USB port over an unpowered hub).
- Your Linux user should be in the `dialout` group so `/dev/ttyACM0` can be opened without `sudo`.
- A `tfr9/v5` release directory (containing `tether.sh`, `bin/tfr911h.uf2`, `scripts/tfr911h-genesis-*.sh`, and `*.pak`) — or a built `tfr9/v5` source checkout (where firmware is at `build/tfr911h.uf2` and paks are at `build/paks/*.pak`).
- You can run Genesis with the 40-pin CPU socket **empty** (to check for solder bridges before inserting a CPU) and/or **populated with a 63C09E or 6809E** (to verify the CPU socket and `$FFFE -> $FFFF` reset vector fetch).

---

## How to Put TFR/911H into BOOTSEL Mode

All four techniques start by putting the TFR/911H's RP2350B into **BOOTSEL** (USB Mass Storage) mode:

1. **Unplug all other RP2350 / `/dev/ttyACM*` boards** from the Linux PC.
2. **Enter BOOTSEL using the board buttons:**
   - Hold down the **`BOOTSEL`** button while pressing and releasing **`RESET`** (or hold **`BOOTSEL`** while plugging in the USB-C cable), then release `BOOTSEL`.
   *(If the board already has working v5 firmware, the demo scripts in Techniques One and Two can also enter BOOTSEL automatically via `./tether.sh --just-bootsel --wire /dev/ttyACM0`.)*
3. **Confirm the BOOTSEL drive mounted:**
   Run `df` or `ls /media/$USER/RP2350/`. You should see a mounted volume named **`RP2350`** (for example `/media/strick/RP2350/` or `/run/media/$USER/RP2350/`) containing `INFO_UF2.TXT`.

---

## Technique One (Recommended): Automated Cold-Init Demo Script

**Start with Technique One.** It invokes `-just-cold-init-tfr911h` and wraps it with preflight checks, BOOTSEL verification, `-just-scan`, `-just-get-label`, `-just-diagnose-rp2350b` (48-GPIO + 63x09E CPU socket test), and `--id=<ID>` verification — printing every command it runs and every `[CHECK OK]` result.

1. Unplug all other USB-serial / RP2350 boards so `/dev/ttyACM0` is predictable.
2. Plug in the TFR/911H via USB and put it in **BOOTSEL** mode (hold `BOOTSEL` while pressing/releasing `RESET` or while plugging in USB). Confirm `/media/$USER/RP2350/` is mounted.
3. Choose a **unique ID** for this board (replace `t201` below with your next unique ID!) and run:
   ```sh
   sh scripts/tfr911h-genesis-cold-init-demo.sh t201 /dev/ttyACM0
   ```
   *(The script automatically picks `bin/tfr911h.uf2` in a release directory, or `build/tfr911h.uf2` in a source checkout. You can pass an explicit UF2 path as a 3rd argument if desired.)*
4. Watch the narrated output through all steps:
   - **Steps 0–2:** Verifies `/media/$USER/RP2350/` and prints `INFO_UF2.TXT`.
   - **Steps 3–7:** Runs `./tether.sh -just-cold-init-tfr911h=t201 -wire=/dev/ttyACM0 -uf2=...` (flashes UF2, waits for `/dev/ttyACM0`, sets and verifies flash label, reformats LittleFS, checks `TCL>`, and launches built-in `turbo9os`).
   - **Step 8:** Runs `-just-scan` and `-just-get-label` to confirm `id=t201,name=t201`.
   - **Step 9:** Runs `-just-diagnose-rp2350b` and confirms **`RP2350B VERDICT: PASS`** with **0 bridges** (and 63x09E `$FFFE -> $FFFF` vector fetch verified if CPU is socketed).
   - **Step 10:** Queries the board by `--id=t201` and verifies `tfr911h tfr911h t201`.
5. Look for the final banner: `TFR/911H AUTOMATED COLD-INIT DEMO COMPLETE — ALL CHECKS PASSED!`.
6. Proceed to [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) and [Live TFR/911H Functional Smoke Tests](#live-tfr911h-functional-smoke-tests).

---

## Technique Two: Manual-Steps Demo Script

Use Technique Two if Technique One fails during `-just-cold-init-tfr911h` and you want an automated, chatty run that executes every individual flashing and initialization command separately.

1. Unplug all other USB-serial / RP2350 boards so `/dev/ttyACM0` is predictable.
2. Plug in the TFR/911H via USB and put it in **BOOTSEL** mode. Confirm `/media/$USER/RP2350/` is mounted.
3. Choose a **unique ID** for this board (replace `t201` below!) and run:
   ```sh
   sh scripts/tfr911h-genesis-manual-demo.sh t201 /dev/ttyACM0
   ```
4. Watch the narrated output through all steps:
   - **Steps 0–2:** Verifies `/media/$USER/RP2350/` (`df -h` and `INFO_UF2.TXT`).
   - **Step 3:** Runs `cp <uf2> /media/$USER/RP2350/` and `sync`.
   - **Steps 4–5:** Waits for `/media/$USER/RP2350/` to unmount and `/dev/ttyACM0` to appear.
   - **Step 6:** Runs `-just-set-label` and verifies readback with `-just-get-label`.
   - **Step 7:** Runs `-just-reformat` and verifies LittleFS via `-just-inject 'ls /'`.
   - **Step 8:** Runs `-just-scan` and checks that `id=t201` is listed.
   - **Step 9:** Runs `-just-diagnose-rp2350b` and checks for **`PASS`** (0 bridges + 63x09E socket test).
   - **Step 10:** Runs `--id=t201 -just-inject 'echo $board $default_host $Label(id)'`.
5. Look for the final banner: `TFR/911H MANUAL INITIALIZATION DEMO COMPLETE — ALL CHECKS PASSED!`.
6. Proceed to [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) and [Live TFR/911H Functional Smoke Tests](#live-tfr911h-functional-smoke-tests).

---

## Technique Three: Direct Automated Cold-Init Command (`./tether.sh`)

Use Technique Three if you want to run `./tether.sh -just-cold-init-tfr911h` directly without using any `scripts/*.sh` wrapper.

1. Unplug all other USB-serial / RP2350 boards so `/dev/ttyACM0` is predictable.
2. Plug in the TFR/911H via USB and put it in **BOOTSEL** mode.
3. Verify the BOOTSEL volume is mounted (`df` or `ls /media/$USER/RP2350/INFO_UF2.TXT`).
4. Run the single cold-init command, passing your **unique board ID** (replace `t201`!) and explicit `-wire=/dev/ttyACM0` (mandatory safety check):
   ```sh
   ./tether.sh -just-cold-init-tfr911h=t201 -wire=/dev/ttyACM0
   ```
   *(Pass `-uf2=build/tfr911h.uf2` if you want to specify a non-default UF2 file.)*
   This copies the UF2, waits for `/dev/ttyACM0` to reboot, writes and verifies `p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201`, reformats LittleFS, checks `TCL>`, and launches built-in `turbo9os`.
5. Verify USB board discovery with `-just-scan`:
   ```sh
   ./tether.sh -just-scan
   ```
   Confirm the output lists `/dev/ttyACM0` and `id=t201,name=t201`:
   ```text
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00  /dev/ttyACM0  p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201
   ```
6. Run the 48-GPIO + 63x09E socket diagnostic:
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-rp2350b
   ```
   Confirm **`RP2350B VERDICT: PASS`** and **0 bridges**.
7. Verify `--id` addressing works:
   ```sh
   ./tether.sh --id=t201 -just-inject 'echo $board $default_host $Label(id)'
   ```
   Expects `tfr911h tfr911h t201`.
8. Proceed to [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) and [Live TFR/911H Functional Smoke Tests](#live-tfr911h-functional-smoke-tests).

---

## Technique Four: Direct Manual `./tether.sh` Commands (Full Manual Fallback)

Use Technique Four when troubleshooting or when you want total step-by-step control with zero scripts and zero combined commands.

0. **Unplug all other USB-serial / RP2350 boards**, then **plug in USB** from the TFR/911H to your Linux PC.

1. **Enter BOOTSEL mode:**
   - Hold down **`BOOTSEL`** while pressing and releasing **`RESET`** (or while plugging in USB), then release `BOOTSEL`.
   *(If the board already has working firmware, you can also run `./tether.sh --just-bootsel --wire /dev/ttyACM0`.)*

2. **Verify the BOOTSEL USB drive mounted:**
   Run `df` or `mount`. A USB Mass Storage volume named **`RP2350`** should appear, e.g. `/media/$USER/RP2350/` (or `/run/media/$USER/RP2350/`), containing `INFO_UF2.TXT`.

3. **Flash the TFR/911H firmware:**
   ```sh
   cp bin/tfr911h.uf2 /media/$USER/RP2350/
   ```
   *(Use `build/tfr911h.uf2` if running from a source build. The copy takes a few seconds.)*

4. **Wait for the board to reboot:**
   The `/media/$USER/RP2350/` mount disappears automatically once the UF2 finishes writing, and the on-board LED blinks 3 times during startup.

5. **Confirm `/dev/ttyACM0` appeared:**
   ```sh
   ls -l /dev/ttyACM*
   ```
   `/dev/ttyACM0` should appear (wait ~2 seconds for startup to finish).

6. **Write the board's unique flash label and read it back:**
   Replace `t201` with a **unique** ID from your log (short printable ASCII, no spaces, commas, or `=`):
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-set-label 'p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201'
   ./tether.sh --wire /dev/ttyACM0 -just-get-label
   ```
   - `p=1` — protocol version 1
   - `b=tfr9,v=911h` — board type and hardware revision
   - `mhz=250` — RP2350B system clock
   - `id=t201,name=t201` — unique board identifier and display name

7. **Format the on-board 11 MB LittleFS flash filesystem:**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-reformat
   ```

8. **Verify board discovery with `-just-scan`:**
   ```sh
   ./tether.sh -just-scan
   ```
   Expected output:
   ```text
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00  /dev/ttyACM0  p=1,b=tfr9,v=911h,mhz=250,id=t201,name=t201
   ```

9. **Run the 48-GPIO RP2350B & 63x09E CPU socket diagnostic:**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-rp2350b
   ```
   Confirm **`RP2350B VERDICT: PASS`** and **0 bridges**.

10. **Verify `--id` addressing works:**
    ```sh
    ./tether.sh --id=t201 -just-inject 'echo $board $default_host $Label(id)'
    ```
    Expects `tfr911h tfr911h t201`.

---

## Interpreting `-just-diagnose-rp2350b`

`-just-diagnose-rp2350b` tests all 48 RP2350B GPIOs for opens, stuck highs/lows, external pull-ups/pull-downs, pin-to-pin solder bridges, and (when a 63C09E/6809E is installed) runs a live clocked CPU reset test.

### Unpopulated Board (40-Pin CPU Socket Empty)
- **Solder bridges:** Must report **0 bridges**. Any reported bridge indicates a solder whisker on the RP2350B or 40-pin socket.
- **Bus lines (`D0..D7`, `A0..A15`, `E`, `Q`):** Should float (`HI_Z`) with no pin-to-pin shorts.
- **Verdict:** `PASS — tfr911h (UNPOPULATED (63x09E socket empty, bus lines HI_Z))`.

### Populated Board (63C09E or 6809E Installed in 40-Pin Socket)
- **Solder bridges:** Must report **0 bridges**.
- **63x09E clocked RESET test:** Must report:
  ```text
  RP2350B VERDICT: PASS — tfr911h (POPULATED (63x09E / 6809E CPU installed in 40-pin socket))
    - HI_Z Shorts:  0 bridges detected across floating GPIOs
    - Note:         63x09E clocked RESET test PASSED: all 16 address lines + LIC/AVMA/BS/RW actively driven, $FFFE->$FFFF vector fetch verified!
  ```
- If only some `A0..A15` or `LIC/AVMA/BS/RW` pins show as driven, re-seat the CPU in the 40-pin socket and inspect the named pins for bent legs or cold solder joints.

### Optional FujiNet Hat Check
If a FujiNet ESP32 hat is installed on J1:
- GPIO 8 (`AUDIO/H8`) must **not** report `DRV_HIGH`/`DRV_LOW` (that flags an unbodged `hat-fuji-40c` R2 resistor conflicting with SN76489 audio).
- Run the FujiNet link diagnostic:
  ```sh
  ./tether.sh --id=t201 -just-diagnose-fujinet
  ```

---

## Live TFR/911H Functional Smoke Tests

Before boxing a populated TFR/911H board, run at least one live `.pak` boot:

- **CoCo 3 Extended BASIC (browser display at `http://localhost:8080/`):**
  ```sh
  ./tether.sh --id=t201 coco3-basic.pak
  ```
  *(In a source checkout, use `build/paks/coco3-basic.pak`.)*
  Verify Super Extended Color BASIC boots cleanly and `DIR` lists the virtual floppy.

- **NitrOS-9 Level 2 (`foggy-jamesbrown.pak` — needs no FujiNet Hat):**
  ```sh
  ./tether.sh --id=t201 foggy-jamesbrown.pak
  ```
  *(In a source checkout, use `build/paks/foggy-jamesbrown.pak`. Simulated FujiNet/DriveWire runs over USB via `foggynet`, so no ESP32 FujiNet Hat is required.)*
  Verify NitrOS-9 boots to the shell prompt and responds to `dir` / `mmap`.

- **Full automated suite (optional, from a release directory):**
  ```sh
  sh systest-paks.sh
  ```

---

## Pre-Shipment Checklist

- [ ] Visual solder inspection (USB-C, RP2350B, buttons, 40-pin CPU socket, expansion headers, pull-up resistors).
- [ ] Firmware flashed (`bin/tfr911h.uf2` from the target release).
- [ ] **Unique** board label written and recorded in shipment log (`-just-scan` confirms `id=` and `name=`).
- [ ] LittleFS reformatted (`-just-reformat`).
- [ ] `-just-diagnose-rp2350b` passes with zero solder bridges (and 63x09E clocked `$FFFE -> $FFFF` vector fetch verified if CPU is installed).
- [ ] Live `.pak` boot verified (`coco3-basic.pak` and/or `foggy-jamesbrown.pak`).
- [ ] Physical label/sticker on the board (if used) matches the flash `id=`/`name=`.

---

## Troubleshooting

| Symptom | Likely Cause / Fix |
|---|---|
| `/media/$USER/RP2350/` never mounts | Try a known-good USB-C **data** cable; hold `BOOTSEL` *before* pressing/releasing `RESET` (or while plugging in USB) and keep holding it until after `RESET` is released. On headless Linux without an automounter, check `lsblk` and mount the `RP2350` partition manually. |
| Board shows up as `/dev/ttyACM1` instead of `/dev/ttyACM0` | Another USB-serial device is plugged in (or a stale device was open). Unplug all other RP2350/serial boards — or pass the exact device shown by `./tether.sh -just-scan` (or its persistent `/dev/serial/by-id/...` symlink). |
| `/dev/ttyACM0: permission denied` | Add your user to `dialout` (`sudo usermod -aG dialout $USER`) and log out/in. |
| `/dev/ttyACM0: device or resource busy` | Another `tether` or serial monitor (or `ModemManager`) has the port open. Close it, or stop `ModemManager`. |
| `-just-set-label` fails with `Phase 1 TCL> only` | The board is in Phase 2 (running the 63x09E CPU). Reset into Phase 1 with `./tether.sh --wire /dev/ttyACM0 -just-restart=27` and retry. |
| `-just-diagnose-rp2350b` reports a bridge or missing CPU bus line | Inspect the named GPIO pin(s) under magnification for solder bridges, bent CPU legs, or cold solder joints. |
| USB hub hangs mid-flash (`did not unmount`) | Unplug and replug the board's USB cable (prefer a direct PC port over an unpowered USB hub), re-enter BOOTSEL, and retry. |
