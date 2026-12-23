# Centipede 32z Genesis — Assembly Bring-Up, Initialization & Test Guide

This document is for the person who **assembles, initializes, tests, and ships** a new **Centipede 32z** board. It covers bringing a freshly soldered RP2350B board from blank flash to labeled, formatted, diagnosed, and ready to ship.

---

## Prerequisites

- **Linux PC** (x86_64 or Raspberry Pi) with a **USB-C data cable** (avoid charge-only cables).
- Your Linux user should be in the `dialout` group so `/dev/ttyACM*` can be opened without `sudo`.
- A `tfr9/v5` release directory (containing `tether.sh`, `bin/centipede32z.uf2`, `scripts/*-genesis-*-demo.sh`, and `*.pak`) — or a built `tfr9/v5` source checkout (where firmware is at `build/centipede32z.uf2` and paks are at `build/paks/*.pak`).
- **Serial-device tip:** If other USB serial boards are already plugged into the PC, check `ls /dev/ttyACM*` before and after plugging in the new Centipede 32z so you know whether it enumerated as `/dev/ttyACM0`, `/dev/ttyACM1`, `/dev/ttyACM2`, etc. Substitute the right device in the commands below.

---

## Centipede 32z Manual Initialization

Perform these steps on the bench (unplugged from any CoCo, powered over USB):

0. **Plug in USB** from the Centipede 32z to your Linux PC.

1. **Enter BOOTSEL mode using the two white buttons on the Centipede 32z card:**
   - Hold down the **inner** white button (`BOOTSEL` / `FLASH`).
   - While holding it, press and release the **outer** white button (`RESET` — the button closest to the USB plug).
   - Release the **inner** white button.

   *(Note: If the board already has working firmware and you want to put it back into BOOTSEL mode without pressing buttons, you can run `./tether.sh --just-bootsel --wire /dev/ttyACM0`.)*

2. **Verify the BOOTSEL USB drive mounted:**
   Run `df` or `mount`. A USB Mass Storage volume named **`RP2350`** should appear, e.g.:
   ```text
   /media/$USER/RP2350/
   ```
   (for example `/media/strick/RP2350/` or `/run/media/$USER/RP2350/`). It should contain `INFO_UF2.TXT`.

3. **Flash the Centipede 32z firmware:**
   ```sh
   cp bin/centipede32z.uf2 /media/$USER/RP2350/
   ```
   *(Use `build/centipede32z.uf2` if running from a source build instead of an unpacked release. The copy takes a few seconds.)*

4. **Wait for the board to reboot:**
   The `/media/$USER/RP2350/` mount disappears automatically once the UF2 finishes writing, and the on-board LED blinks during startup.

5. **Confirm the USB serial device appeared:**
   ```sh
   ls -l /dev/ttyACM*
   ```
   A new device `/dev/ttyACM0` (or `/dev/ttyACM1`, `/dev/ttyACM2`, etc.) should appear.

6. **Write the board's unique flash label:**
   Choose a **unique** board ID/name (replace `z201` with the next serial/ID in your log; use short printable ASCII without spaces, commas, or `=`):
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-set-label 'p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201'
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
   The board should be listed with its serial path and the label you just wrote, e.g.:
   ```text
   /dev/serial/by-id/usb-Raspberry_Pi_Pico_...-if00  /dev/ttyACM0  p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201
   ```

9. **Run the 48-GPIO RP2350B electrical & solder-bridge diagnostic:**
   ```sh
   ./tether.sh --wire /dev/ttyACM0 -just-diagnose-rp2350b
   ```
   Review the report carefully (see [Interpreting `-just-diagnose-rp2350b`](#interpreting--just-diagnose-rp2350b) below).

---

## Automated One-Command Alternative (Linux)

Once the board is in BOOTSEL mode (Step 1–2 above, `/media/$USER/RP2350/` mounted), you can run Steps 3–7 in one command with `-just-cold-init-centipede32z` (which requires an explicit `-wire` for safety):

```sh
./tether.sh -just-cold-init-centipede32z=z201 -wire=/dev/ttyACM0
```

This copies `bin/centipede32z.uf2`, waits for `/dev/ttyACM0` to come back, writes the label `p=1,b=centipede,v=32z,mhz=250,id=z201,name=z201`, reformats LittleFS, and checks the `TCL>` REPL. Follow up with `-just-scan` and `-just-diagnose-rp2350b` as in Steps 8–9.

### Ready-to-Run Demo Scripts
Both flows are also packaged as narrated, self-checking scripts in `scripts/`:
```sh
sh scripts/centipede32z-genesis-manual-demo.sh z201 /dev/ttyACM0
sh scripts/centipede32z-genesis-cold-init-demo.sh z201 /dev/ttyACM0
```

---

## Interpreting `-just-diagnose-rp2350b`

`-just-diagnose-rp2350b` tests all 48 RP2350B GPIOs for opens, stuck highs/lows, external pull-ups/pull-downs, Schmitt-trigger clocks (`EBAR`/`QBAR`), and pin-to-pin solder bridges.

### On the Bench (Unplugged from CoCo, USB-Only)
- **Solder bridges:** Must report **0 bridges**. Any reported bridge between adjacent pins usually indicates a solder whisker on the RP2350B, cartridge connector, or series resistor network.
- **Clocks (`EBAR` GP21, `QBAR` GP22):** No clock transitions when unplugged from a CoCo (expected).
- **Open-drain control lines (`CART#`, `SLENB#`, `HALT#`, `NMI#`, `RESET#`):** Should not be stuck `DRV_LOW`.
- **Address/Data bus (`D0..D7`, `A0..A15`):** Should float (`HI_Z`) with no pin-to-pin shorts.

### Plugged into a Powered CoCo (Final Hardware Verification)
After the bench diagnostic passes, plug the Centipede 32z into a test **CoCo 2** (and/or **CoCo 3**), power on the CoCo, and re-run:

```sh
./tether.sh --id=z201 -just-diagnose-rp2350b
```

- **Clocks (`EBAR` GP21, `QBAR` GP22):** Should report active ~0.895 MHz `CLOCK` (~50% duty cycle) via the Schmitt trigger.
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
- [ ] Unique board label written and recorded in shipment log (`-just-scan` confirms `id=` and `name=`).
- [ ] LittleFS reformatted (`-just-reformat`).
- [ ] `-just-diagnose-rp2350b` passes with zero solder bridges (both on bench and on a CoCo).
- [ ] Live `.pak` boot verified on a CoCo (display + keyboard + virtual disk `DIR`).
- [ ] Physical label/sticker on the board (if used) matches the flash `id=`/`name=`.

---

## Troubleshooting

| Symptom | Likely Cause / Fix |
|---|---|
| `/media/$USER/RP2350/` never mounts after Step 1 | Try a known-good USB-C **data** cable; ensure you hold the **inner** button *before* pressing/releasing the **outer** (USB-side) button and keep holding it until after the outer button is released. On headless Linux without a desktop automounter, check `lsblk` and mount the `RP2350` partition manually. |
| `/dev/ttyACM0: permission denied` | Add your user to `dialout` (`sudo usermod -aG dialout $USER`) and log out/in. |
| `/dev/ttyACM0: device or resource busy` | Another `tether` or serial monitor (or `ModemManager`) has the port open. Close it, or stop `ModemManager`. |
| `-just-set-label` fails with `Phase 1 TCL> only` | The board is in Phase 2 (running a CPU engine). Reset into Phase 1 with `./tether.sh --wire /dev/ttyACM0 -just-restart=27` and retry. |
| `-just-diagnose-rp2350b` reports a bridge or stuck pin | Inspect the named GPIO pin(s) under magnification for solder bridges, cold joints, or inverted/missing passives. |
