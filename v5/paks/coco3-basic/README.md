# coco3-basic.pak

Runs **CoCo 3 Super Extended Color BASIC 2.1 + Disk BASIC 1.1** with GIME display (`WIDTH 40` / `WIDTH 80`, `HSCREEN 1..4`) and Drive 0 (`coco3_basic.dsk`).

## Usage

```sh
./tether.sh coco3-basic.pak
./tether.sh coco3-basic.pak 2m
./tether.sh coco3-basic.pak drive0=/path/to/my.dsk
```

## Notes

- **Boards:** TFR/911H and Centipede 32z (view GIME screen and type in the browser at `http://localhost:8080/`).
- **Custom disks:** Override any drive with `drive0=<path>` .. `drive3=<path>` (aliases `d0=`..`d3=`, or flags `-drive0=<path>` .. `-drive3=<path>`).
- **RAM options:** Pass `128k`, `256k`, `512k`, or `2m` after the `.pak` name.
- **Try in BASIC:** `DIR`, `WIDTH 80`, `RUN "HSCREEN2"`, or pass a host `.bas` file via `bas=path/to/prog.bas`.
- **Keyboard:** `Esc` = BREAK, `Home` = CLEAR, `Shift+CapsLock` = BASIC Shift+0 case toggle.
- **Quit tether:** Press `^C` (`Ctrl-C`).
