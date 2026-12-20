# coco2-basic.pak

Runs **CoCo 2 Disk Extended Color BASIC 1.1** (64 KB RAM) with Drive 0 (`coco2_basic.dsk`) containing BASIC demos (`LOADER.BAS`, `HELLO.BAS`, `PMODE1..4.BAS`).

## Usage

```sh
./tether.sh coco2-basic.pak
./tether.sh coco2-basic.pak drive0=/path/to/my.dsk
./tether.sh -pak-state="$HOME/pak-state" coco2-basic.pak
```

## Notes

- **Boards:** TFR/911H (browser display & keyboard at `http://localhost:8080/`) and Centipede 32z (real CoCo 2 video/keyboard + browser mirror).
- **Custom disks:** Override any drive with `drive0=<path>` .. `drive3=<path>` (aliases `d0=`..`d3=`, or flags `-drive0=<path>` .. `-drive3=<path>`).
- **Try in BASIC:** `DIR`, `RUN "LOADER.BAS"`, or pass a host `.bas` file via `bas=path/to/prog.bas`.
- **Persistence:** `coco2_basic.dsk` is staged writable at `/pak/rw/coco2_basic.dsk`. Pass `-pak-state=<dir>` to keep saved BASIC programs across runs.
- **Quit tether:** Press `^C` (`Ctrl-C`).
