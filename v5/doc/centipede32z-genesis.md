# Centipede 32z Genesis — Assembly Bring-Up, Initialization & Test Guide

*(Looking for the other boards? See [tfr911h-genesis.md](tfr911h-genesis.md) and [fujinet-hat-genesis.md](fujinet-hat-genesis.md).)*

This document is for the person who **assembles, initializes, tests, and ships** a new **Centipede 32z** board. It walks through bringing a freshly soldered RP2350B board from blank flash to flashed, uniquely labeled, LittleFS-formatted, electrically diagnosed, and verified on a CoCo.

---

## Introduction & Choosing a Technique

There are **four techniques** for initializing a Centipede 32z board, formed by `{ cold-init, manual } × { scripts/*.sh, direct ./tether.sh commands }`:

| Technique | Method | Command | When to use |
|---|---|---|---|
| **Technique One** *(Recommended)* | Cold-init via demo script | `sh scripts/centipede32z-genesis-cold-init-demo.sh <ID> /dev/ttyACM0` | **Start here.** We hope Technique One works every time — it automates flashing, labeling, LittleFS formatting, scanning, 48-GPIO diagnostics, and `--id` verification with narrated output. |
| **Technique Two** | Manual steps via demo script | `sh scripts/centipede32z-genesis-manual-demo.sh <ID> /dev/ttyACM0` | Use if Technique One's combined `-just-cold-init-centipede32z` step fails and you want the script to run each individual command one at a time so you can see exactly where it stops. |
| **Technique Three** | Direct cold-init command | `./tether.sh -just-cold-init-centipede32z=<ID> -wire=/dev/ttyACM0` | Use if you prefer running `./tether.sh` directly without wrapper scripts, then running `-just-scan` and `-just-diagnose-rp2350b` yourself. |
| **Technique Four** | Direct manual commands | `cp` + individual `./tether.sh -just-*` commands | Full manual fallback — zero wrapper scripts and zero combined cold-init logic. Ideal for troubleshooting a stubborn board or unfamiliar Linux environment. |

Because these field procedures are still young, **all four techniques are written out step-by-step below** (with deliberate redundancy so you can jump directly to any technique and follow it top to bottom without flipping back and forth).

---

## Critical Rules Before You Begin

1. **UNPLUG ALL OTHER BOARDS DURING GENESIS (ONE BOARD AT A TIME):**
   Strongly avoid having more than one Centipede 32z, TFR/911H, Raspberry Pi Pico, or other USB-serial (`/dev/ttyACM*`) board plugged into your PC while doing Genesis. With only the single target board connected:
   - Its BOOTSEL drive is unambiguously `/media/$USER/RP2350/`.
   - Its USB serial device is predictably **`/dev/ttyACM0`** every time (even across reboots).
   - You cannot accidentally overwrite the firmware or flash label of another board.

2. **ALWAYS GIVE EVERY BOARD A UNIQUE ID:**
   You **must** pass a unique board ID on the `scripts/centipede32z-genesis-*.sh` command line (and in `-just-cold-init-centipede32z=<ID>` or `-just-set-label`).
   - Pick the next unused ID from your production/shipment log (e.g., `z201`, `z202`, `z203`, ...).
   - Use short printable ASCII with **no spaces, commas (`,`), or equals signs (`=`)**.
   - **Do not rely on the script's built-in default (`z201`)** for multiple boards — `tether --id=<ID>` selects boards by this ID, and duplicate IDs will collide if two boards are ever plugged into the same host.

---

## Prerequisites

- **Linux PC** (x86_64 or Raspberry Pi) with a known-good **USB-C data cable** (avoid charge-only cables).
- Your Linux user should be in the `dialout` group so `/dev/ttyACM0` can be opened without `sudo`.
- A `tfr9/v5` release directory (containing `tether.sh`, `bin/centipede32z.uf2`, `scripts/centipede32z-genesis-*.sh`, and `*.pak`) — or a built `tfr9/v5` source checkout (where firmware is at `build/centipede32z.uf2` and paks are at `build/paks/*.pak`).
- Perform initial Genesis **on the bench (unplugged from any CoCo, powered only over USB)**, then do the final CoCo check plugged into a powered CoCo.

---

## How to Put Centipede 32z into BOOTSEL Mode

All four techniques start by putting the Centipede 32z into RP2350 **BOOTSEL** (USB Mass Storage) mode:

1. **Unplug all other RP2350 / `/dev/ttyACM*` boards** from the Linux PC.
2. **Plug in USB** from the Centipede 32z to the Linux PC.
3. **Press the two white buttons on the Centipede 32z card:**
   - Hold down the **inner** white button (`BOOTSEL` / `FLASH`).
   - While holding it, press and release the **outer** white button (`RESET` — the button closest to the USB plug).
   - Release the **inner** white button.
   *(If the board already has working v5 firmware, the demo scripts in Techniques One and Two can also enter BOOTSEL automatically via `./tether.sh --just-bootsel --wire /dev/ttyACM0`.)*
4. **Confirm the BOOTSEL drive mounted:**
   Run `df` or `ls /media/$USER/RP2350/`. You should see a mounted volume named **`RP2350`** (for example `/media/strick/RP2350/` or `/run/media/$USER/RP2350/`) containing `INFO_UF2.TXT`.

---

## Technique One (Recommended): Automated Cold-Init Demo Script

**Start with Technique One.** It invokes `-just-cold-init-centipede32z` and wraps it with preflight checks, BOOTSEL verification, `-just-scan`, `-just-get-label`, `-just-diagnose-rp2350b`, and `--id=<ID>` verification — printing every command it runs and every `[CHECK OK]` result.

1. Unplug all other USB-serial / RP2350 boards so `/dev/ttyACM0` is predictable.
2. Plug in the Centipede 32z via USB and put it in **BOOTSEL** mode (hold **inner** white button, press/release **outer** white button, release inner). Confirm `/media/$USER/RP2350/` is mounted.
3. Choose a **unique ID** for this board (replace `z201` below with your next unique ID!) and run:
   ```sh
   sh scripts/centipede32z-genesis-cold-init-demo.sh z201 /dev/ttyACM0
   ```
   *(The script automatically picks `bin/centipede32z.uf2` in a release directory, or `build/centipede32z.uf2` in a source checkout. You can pass an explicit UF2 path as a 3rd argument if desired.)*
4. Watch the narrated output through all steps:
   - **Steps 0–2:** Verifies `/media/$USER/RP2350/` and prints `INFO_UF2.TXT`.
   - **Steps 3–7:** Runs `./tether.sh -just-cold-init-centipede32z=z201 -wire=/dev/ttyACM0 -uf2=...` (flashes UF2, waits for `/dev/ttyACM0`, sets and verifies flash label, reformats LittleFS, checks `TCL>`).
   - **Step 8:** Runs `-just-scan` and `-just-get-label` to confirm `id=z201,name=z201`.
   - **Step 9:** Runs `-just-diagnose-rp2350b` and confirms **`RP2350B VERDICT: PASS`** with **0 bridges**.
   - **Step 10:** Queries the board by `--id=z201` and prints `$board $default_host $detected_reset_pc`.
5. Look for the final banner: `AUTOMATED COLD-INIT DEMO COMPLETE — ALL CHECKS PASSED!`.
6. Proceed to [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) and [Live CoCo Functional Smoke Tests](#live-coco-functional-smoke-tests).

---

## Technique Two: Manual-Steps Demo Script

Use Technique Two if Technique One fails during `-just-cold-init-centipede32z` and you want an automated, chatty run that executes every individual flashing and initialization command separately.

1. Unplug all other USB-serial / RP2350 boards so `/dev/ttyACM0` is predictable.
2. Plug in the Centipede 32z via USB and put it in **BOOTSEL** mode (hold **inner** white button, press/release **outer** white button, release inner). Confirm `/media/$USER/RP2350/` is mounted.
3. Choose a **unique ID** for this board (replace `z201` below!) and run:
   ```sh
   sh scripts/centipede32z-genesis-manual-demo.sh z201 /dev/ttyACM0
   ```
4. Watch the narrated output through all steps:
   - **Steps 0–2:** Verifies `/media/$USER/RP2350/` (`df -h` and `INFO_UF2.TXT`).
   - **Step 3:** Runs `cp <uf2> /media/$USER/RP2350/` and `sync`.
   - **Steps 4–5:** Waits for `/media/$USER/RP2350/` to unmount and `/dev/ttyACM0` to appear.
   - **Step 6:** Runs `-just-set-label` and verifies readback with `-just-get-label`.
   - **Step 7:** Runs `-just-reformat` and verifies LittleFS via `-just-inject 'ls /'`.
   - **Step 8:** Runs `-just-scan` and checks that `id=z201` is listed.
   - **Step 9:** Runs `-just-diagnose-rp2350b` and checks for **`PASS`** (0 bridges).
   - **Step 10:** Runs `--id=z201 -just-inject 'echo $board $default_host $detected_reset_pc'`.
5. Look for the final banner: `MANUAL INITIALIZATION DEMO COMPLETE — ALL CHECKS PASSED!`.
6. Proceed to [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) and [Live CoCo Functional Smoke Tests](#live-coco-functional-smoke-tests).

---

## Technique Three: Direct Automated Cold-Init Command (`./tether.sh`)

Use Technique Three if you want to run `./tether.sh -just-cold-init-centipede32z` directly without using any `scripts/*.sh` wrapper.

1. Unplug all other USB-serial / RP2350 boards so `/dev/ttyACM0` is predictable.
2. Plug in the Centipede 32z via USB and put it in **BOOTSEL** mode (hold **inner** white button, press/release **outer** white button, release inner).
3. Verify the BOOTSEL volume is mounted (`df` or `ls /media/$USER/RP2350/INFO_UF2.TXT`).
4. Run the single cold-init command, passing your **unique board ID** (replace `z201`!) and explicit `-wire=/dev/ttyACM0` (mandatory safety check):
   ```sh
   ./tether.sh -just-cold-init-centipede32z=z201 -wire=/dev/ttyACM0
   ```
   *(Pass `-uf2=build/centipede32z.uf2` if you want to specify a non-default UF2 file.)*
   This copies the UF2, waits for `/dev/ttyACM0` to reboot, writes and verifies `p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201`, reformats LittleFS, and checks the `TCL>` REPL.
5. Verify USB board discovery with `-just-scan`:
   ```sh
   ./tether.sh -just-scan
   ```
   Confirm the output lists `/dev/ttyACM0` and `id=z201,name=z201`:
   ```text
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00  /dev/ttyACM0  p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201
   ```
6. Run the 48-GPIO electrical & solder-bridge diagnostic:
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-rp2350b
   ```
   Confirm **`RP2350B VERDICT: PASS`** and **0 bridges**.
7. Verify `--id` addressing works:
   ```sh
   ./tether.sh --id=z201 -just-inject 'echo $board $default_host $detected_reset_pc'
   ```
8. Proceed to [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) and [Live CoCo Functional Smoke Tests](#live-coco-functional-smoke-tests).

---

## Technique Four: Direct Manual `./tether.sh` Commands (Full Manual Fallback)

Use Technique Four when troubleshooting or when you want total step-by-step control with zero scripts and zero combined commands.

0. **Unplug all other USB-serial / RP2350 boards**, then **plug in USB** from the Centipede 32z to your Linux PC.

1. **Enter BOOTSEL mode using the two white buttons on the Centipede 32z card:**
   - Hold down the **inner** white button (`BOOTSEL` / `FLASH`).
   - While holding it, press and release the **outer** white button (`RESET` — closest to the USB plug).
   - Release the **inner** white button.
   *(If the board already has working firmware, you can also run `./tether.sh --just-bootsel --wire /dev/ttyACM0`.)*

2. **Verify the BOOTSEL USB drive mounted:**
   Run `df` or `mount`. A USB Mass Storage volume named **`RP2350`** should appear, e.g. `/media/$USER/RP2350/` (or `/run/media/$USER/RP2350/`), containing `INFO_UF2.TXT`.

3. **Flash the Centipede 32z firmware:**
   ```sh
   cp bin/centipede32z.uf2 /media/$USER/RP2350/
   ```
   *(Use `build/centipede32z.uf2` if running from a source build. The copy takes a few seconds.)*

4. **Wait for the board to reboot:**
   The `/media/$USER/RP2350/` mount disappears automatically once the UF2 finishes writing, and the on-board LED blinks during startup.

5. **Confirm `/dev/ttyACM0` appeared:**
   ```sh
   ls -l /dev/ttyACM*
   ```
   `/dev/ttyACM0` should appear (wait ~2 seconds for the startup LED blink to finish).

6. **Write the board's unique flash label and read it back:**
   Replace `z201` with a **unique** ID from your log (short printable ASCII, no spaces, commas, or `=`):
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-set-label 'p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201'
   ./tether.sh --wire /dev/ttyACM0 -just-get-label
   ```
   - `p=1` — protocol version 1
   - `b=centipede,v=32z` — board type and hardware revision
   - `mhz=250` — RP2350B system clock
   - `id=z201,name=z201` — unique board identifier and display name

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
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00  /dev/ttyACM0  p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201
   ```

9. **Run the 48-GPIO RP2350B electrical & solder-bridge diagnostic:**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-rp2350b
   ```
   Confirm **`RP2350B VERDICT: PASS`** and **0 bridges**.

10. **Verify `--id` addressing works:**
    ```sh
    ./tether.sh --id=z201 -just-inject 'echo $board $default_host $detected_reset_pc'
    ```

---

## Interpreting `-just-diagnose-rp2350b`

`-just-diagnose-rp2350b` tests all 48 RP2350B GPIOs for opens, stuck highs/lows, external pull-ups/pull-downs, Schmitt-trigger clocks (`EBAR`/`QBAR`), and pin-to-pin solder bridges.

### On the Bench (Unplugged from CoCo, USB-Only)
- **Solder bridges:** Must report **0 bridges**. Any reported bridge between adjacent pins usually indicates a solder whisker on the RP2350B, cartridge connector, or series resistor network.
- **Clocks (`EBAR` GP21, `QBAR` GP22):** No clock transitions when unplugged from a CoCo (Schmitt drivers idle, expected).
- **Open-drain control lines (`CART#`, `SLENB#`, `HALT#`, `NMI#`, `RESET#`):** Should not be stuck `DRV_LOW`.
- **Address/Data bus (`D0..D7`, `A0..A15`):** Should float (`HI_Z`) with no pin-to-pin shorts.

### Plugged into a Powered CoCo (Final Hardware Verification)
After the bench diagnostic passes, plug the Centipede 32z into a test **CoCo 2** (and/or **CoCo 3**), power on the CoCo, and re-run:

```sh
./tether.sh --id=z201 -just-diagnose-rp2350b
```

- **Clocks (`EBAR` GP21, `QBAR` GP22):** Should report active ~0.895 MHz `CLOCK` (~50% duty cycle) with quadrature OK.
- **CoCo 3 note:** On a real CoCo 3, `G_RESET#` (GP31) reporting `DRV_LOW` during the diagnostic is **normal** — passive boot holds `RESET#` low and the CoCo 3's reset supervisor capacitor takes ~10–80 ms to recharge after release.
- **Auto-detect sanity check:**
  ```sh
  ./tether.sh --id=z201 -just-inject 'echo $board $default_host $detected_reset_pc'
  ```
  - On a CoCo 2: expects `centipede32z coco2 a027` (and the CoCo 2 display should show the PMODE4 `TCL>` console).
  - On a CoCo 3: expects `centipede32z coco3 8c1b`.

---

## Live CoCo Functional Smoke Tests

Before boxing the board, run at least one live `.pak` boot on a real CoCo:

- **On a CoCo 2:**
  ```sh
  ./tether.sh --id=z201 coco2-basic.pak
  ./tether.sh --id=z201 coco3-basic.pak
  ```
  *(In a source checkout, use `build/paks/coco2-basic.pak` / `build/paks/coco3-basic.pak`.)*
  Verify Color BASIC boots cleanly on the monitor, keyboard input works, and `DIR` lists the virtual floppy.

- **On a CoCo 3:**
  ```sh
  ./tether.sh --id=z201 coco3-basic.pak
  ```
  Verify Super Extended Color BASIC boots cleanly on the monitor, keyboard input works, and `DIR` works.

- **Full automated suite (optional, from a release directory):**
  ```sh
  sh systest-paks.sh
  ```

---

## Pre-Shipment Checklist

- [ ] Visual solder inspection (USB-C, RP2350B, buttons, Schmitt trigger, cartridge edge connector, resistor networks).
- [ ] Firmware flashed (`bin/centipede32z.uf2` from the target release).
- [ ] **Unique** board label written and recorded in shipment log (`-just-scan` confirms `id=` and `name=`).
- [ ] LittleFS reformatted (`-just-reformat`).
- [ ] `-just-diagnose-rp2350b` passes with zero solder bridges (both on bench and on a CoCo).
- [ ] Live `.pak` boot verified on a CoCo (display + keyboard + virtual disk `DIR`).
- [ ] Physical label/sticker on the board (if used) matches the flash `id=`/`name=`.

---

## Troubleshooting

| Symptom | Likely Cause / Fix |
|---|---|
| `/media/$USER/RP2350/` never mounts | Try a known-good USB-C **data** cable; ensure you hold the **inner** button *before* pressing/releasing the **outer** (USB-side) button and keep holding it until after the outer button is released. On headless Linux without an automounter, check `lsblk` and mount the `RP2350` partition manually. |
| Board shows up as `/dev/ttyACM1` instead of `/dev/ttyACM0` | Another USB-serial device is plugged in (or a stale device was open). Unplug all other RP2350/serial boards — or pass the exact device shown by `./tether.sh -just-scan` (or its persistent `/dev/serial/by-id/...` symlink). |
| `/dev/ttyACM0: permission denied` | Add your user to `dialout` (`sudo usermod -aG dialout $USER`) and log out/in. |
| `/dev/ttyACM0: device or resource busy` | Another `tether` or serial monitor (or `ModemManager`) has the port open. Close it, or stop `ModemManager`. |
| `-just-set-label` fails with `Phase 1 TCL> only` | The board is in Phase 2 (running a CPU engine). Reset into Phase 1 with `./tether.sh --wire /dev/ttyACM0 -just-restart=27` and retry. |
| `-just-diagnose-rp2350b` reports a bridge or stuck pin | Inspect the named GPIO pin(s) under magnification for solder bridges, cold joints, or inverted/missing passives. |
| USB hub hangs mid-flash (`did not unmount`) | Unplug and replug the board's USB cable (prefer a direct PC port over an unpowered USB hub), re-enter BOOTSEL, and retry. |
