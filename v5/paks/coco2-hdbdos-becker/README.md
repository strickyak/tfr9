# coco2-hdbdos-becker.pak

Runs **CoCo 2 HDB-DOS 1.5** (`hdbdw3bckt.rom`, Becker port `$FF41–$FF42` with 2-second Vsync timeout) with a 4-volume DriveWire virtual disk (`hdb_dw0.dsk`) served by FoggyNet over USB and two emulated WD1773 floppies (`floppy0.dsk`, `floppy1.dsk`).

## Usage

```sh
./tether.sh coco2-hdbdos-becker.pak
./tether.sh coco2-hdbdos-becker.pak hat    # Centipede 32z: use physical FujiNet hat UART instead of USB FoggyNet
./tether.sh -pak-state="$HOME/pak-state" coco2-hdbdos-becker.pak
```

## Try in BASIC

- `DIR 0` — lists DriveWire Volume 0 (`HELLO.BAS`, `VOL0.BAS`).
- `DRIVE OFF 1` — maps Drives 0–1 to emulated floppies and Drives 2+ to DriveWire:
  - `DIR 0` → `FLOPPY0.BAS` (emulated floppy 0)
  - `DIR 1` → `FLOPPY1.BAS` (emulated floppy 1)
  - `DIR 2` → `VOL2.BAS` (DriveWire slice 2)
  - `DIR 3` → `VOL3.BAS` (DriveWire slice 3)
- `DRIVE ON` — returns Drives 0+ to DriveWire.
- `DRIVE OFF` — maps Drives 0–3 to emulated floppies.
- **Quit tether:** Press `^C` (`Ctrl-C`).
