# coco2-hdbdos-sdc.pak

Runs **CoCo 2 HDB-DOS 1.5 for CoCoSDC** (`hdbsdc.rom`) backed by our emulated CoCoSDC LBA controller (`$FF40 = $43`, `$FF48–$FF4B`) with two virtual hard disks (`hdb_sdc0.vhd` as `#0`, `hdb_sdc1.vhd` as `#1`) plus two emulated WD1773 floppies (`floppy0.dsk`, `floppy1.dsk`).

## Usage

```sh
./tether.sh coco2-hdbdos-sdc.pak
./tether.sh -pak-state="$HOME/pak-state" coco2-hdbdos-sdc.pak
./tether.sh -sdc ~/BIG-Coco-SDC-2026-04-03 coco2-hdbdos-sdc.pak   # Mount SD-card tree & startup.cfg (then RUN"SDCX")
```

## Try in BASIC

- `DIR 0` — lists CoCoSDC `#0` Volume 0 (`HELLO.BAS`, `VOL0.BAS`).
- `DRIVE #1` then `DIR 0` — switches to CoCoSDC `#1` (`SDC1V0.BAS`), then `DRIVE #0` to switch back.
- `DRIVE OFF 1` — maps Drives 0–1 to emulated WD1773 floppies and Drives 2+ to CoCoSDC:
  - `DIR 0` → `FLOPPY0.BAS` (emulated floppy 0)
  - `DIR 1` → `FLOPPY1.BAS` (emulated floppy 1)
  - `DIR 2` → `VOL2.BAS` (CoCoSDC slice 2)
  - `DIR 3` → `VOL3.BAS` (CoCoSDC slice 3)
- **Quit tether:** Press `^C` (`Ctrl-C`).
