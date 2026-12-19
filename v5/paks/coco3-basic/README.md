# coco3-basic.pak

Runs **CoCo 3 Super Extended Color BASIC 2.1 + Disk BASIC 1.1** with GIME display (`WIDTH 40` / `WIDTH 80`, `HSCREEN 1..4`) and Drive 0 (`coco3_basic.dsk`).

## Usage

```sh
./tether.sh coco3-basic.pak
./tether.sh coco3-basic.pak 2m
```

## Notes

- **Boards:** TFR/911H and Centipede 32z (view GIME screen and type in the browser at `http://localhost:8080/`).
- **RAM options:** Pass `128k`, `256k`, `512k`, or `2m` after the `.pak` name.
- **Try in BASIC:** `DIR`, `WIDTH 80`, `RUN "HSCREEN2"`, or pass a host `.bas` file via `bas=path/to/prog.bas`.
- **Keyboard:** `Esc` = BREAK, `Home` = CLEAR, `Shift+CapsLock` = BASIC Shift+0 case toggle.
- **Quit tether:** Press `^C` (`Ctrl-C`).
