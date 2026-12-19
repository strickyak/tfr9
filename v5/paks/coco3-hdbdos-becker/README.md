# coco3-hdbdos-becker.pak

Runs **CoCo 3 Super Extended Color BASIC + HDB-DOS 1.5** (`hdbdw3bc3t.rom`, Becker port `$FF41–$FF42` with 2-second Vsync timeout) with a 4-volume DriveWire virtual disk (`hdb_dw0.dsk`) served by FoggyNet over USB and two emulated WD1773 floppies (`floppy0.dsk`, `floppy1.dsk`).

## Usage

```sh
./tether.sh coco3-hdbdos-becker.pak
./tether.sh coco3-hdbdos-becker.pak hat        # Centipede 32z: physical FujiNet hat UART
./tether.sh coco3-hdbdos-becker.pak 512k       # 512 KB RAM (also supports 128k, 256k, 2m)
./tether.sh -pak-state="$HOME/pak-state" coco3-hdbdos-becker.pak
```

## Try in BASIC

- `WIDTH 80` — 80-column CoCo 3 text screen.
- `DIR 0` — lists DriveWire Volume 0 (`HELLO.BAS`, `VOL0.BAS`).
- `DRIVE OFF 1` — maps Drives 0–1 to emulated floppies and Drives 2+ to DriveWire:
  - `DIR 0` → `FLOPPY0.BAS` (emulated floppy 0)
  - `DIR 1` → `FLOPPY1.BAS` (emulated floppy 1)
  - `DIR 2` → `VOL2.BAS` (DriveWire slice 2)
  - `DIR 3` → `VOL3.BAS` (DriveWire slice 3)
- **Quit tether:** Press `^C` (`Ctrl-C`).
