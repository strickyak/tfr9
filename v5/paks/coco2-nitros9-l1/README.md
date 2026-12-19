# coco2-nitros9-l1.pak

Boots **NitrOS-9 Level 1 (CoCo 2)** from a virtual floppy (`l1_coco.dsk`) via Disk BASIC 1.1 (automatically types `DOS`), with `CMDS/basic09` and `CMDS/runb` installed.

## Usage

```sh
./tether.sh coco2-nitros9-l1.pak
./tether.sh -pak-state="$HOME/pak-state" coco2-nitros9-l1.pak
```

## Notes

- **Boards:** TFR/911H (browser display & keyboard at `http://localhost:8080/`) and Centipede 32z.
- **Startup:** `startup` runs `setime </term` (`Time ?`); enter `YY/MM/DD HH:MM:SS` or press `Enter` to reach the `OS9:` prompt.
- **Persistence:** `l1_coco.dsk` is staged writable at `/pak/rw/l1_coco.dsk`. Pass `-pak-state=<dir>` to keep disk writes across runs.
- **Quit tether:** Press `^C` (`Ctrl-C`).
