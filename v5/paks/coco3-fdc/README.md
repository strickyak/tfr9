# `coco3-fdc.pak` — Minimal FDC + Disk 1.1 ROM Cartridge (Real CoCo 3 / CoCo 1/2)

## Overview

`coco3-fdc.pak` runs the dedicated **`gerbil_fdc`** engine on a **Centipede 32z**
cartridge plugged into a real **CoCo 3** (and also works on a real **CoCo 1/2**):

- **Zero `SLENB#` driving (`gerbil_fdc.pio`):** serves only standard cartridge
  space — Disk 1.1 (or custom HDB-DOS) ROM at `$C000–$DFFF` gated by CoCo 3
  GIME `INIT0` (`$FF90` bits `MC1:MC0`) and `SAM TY` (`$FFDE`/`$FFDF`), plus
  WD1773 FDC / CoCoSDC registers at `$FF40–$FF5F` gated by `INIT0` `MC2`.
- **Passive boot (`passive_boot = true`):** skips `gspoon` active bus driving
  at startup so the real CoCo 3 motherboard boots cleanly from its own ROM.
- **Auto-detects host machine:** inspects the first ROM fetch after `$FFFE`
  (`$8C1B` = CoCo 3, `$A027` = CoCo 1/2) and logs a warning if the configured
  `on <host>` does not match the attached CoCo.
- **0.895 MHz & 1.79 MHz (`$FFD9`) full-speed operation:** runs with zero
  write-trace `HALT#` pauses by default (pass `trace` if you want 0.895 MHz
  write-cycle streaming, which still auto-suspends on `POKE &HFFD9,0`).
- **Real-cartridge `RESET#`:** pressing the CoCo 3's physical RESET button
  resets the FDC/`INIT0` state without rebooting the RP2350B, so the CoCo 3
  reboots cleanly into `DISK EXTENDED COLOR BASIC 2.1` while USB stays up.

## Hardware

- **Board:** `centipede32z` plugged into a real **CoCo 3** (or **CoCo 1/2**).

## Usage

```sh
./tether.sh build/paks/coco3-fdc.pak
```

With a custom floppy image on Drive 0 (or CoCoSDC VHD):

```sh
./tether.sh build/paks/coco3-fdc.pak drive0=/path/to/mydisk.dsk
```

Optional arguments after `coco3-fdc.pak`:
- `trace` — enable 0.895 MHz write-cycle streaming over USB (off by default to avoid `HALT#` pauses; auto-pauses at 1.79 MHz).
- `coco2` / `coco1` — set host label to `coco2` (same `gerbil_fdc` engine).

## What to Try on the CoCo 3

1. Verify the CoCo 3 boots with **`DISK EXTENDED COLOR BASIC 2.1`**.
2. Run `DIR 0`, `LOAD` / `RUN` a program, and `SAVE "TEST"` at **0.895 MHz**.
3. Run `POKE &HFFD9,0` to switch to **1.79 MHz double speed**, then repeat
   `DIR 0`, `LOAD`, and `SAVE "FAST"`.
4. Press the CoCo 3's physical **RESET** button to confirm clean reboot back
   into Disk Extended Color BASIC 2.1.
