# coco3-nitros9-l2.pak

Boots **NitrOS-9 Level 2 (CoCo 3)** from an 80-track virtual floppy (`l2_coco3.dsk`) via Super Extended Color BASIC 2.1 (auto-types `DOS`), including standard Level 2 utilities (`mmap`, `smap`, `pmap`, `proc`, `info`), `basic09`, and `runb`.

## Usage

```sh
./tether.sh coco3-nitros9-l2.pak
./tether.sh coco3-nitros9-l2.pak 2m
```

## Notes

- **Boards:** TFR/911H and Centipede 32z (open `http://localhost:8080/` for the 80-column GIME display and CoCo 3 keyboard).
- **RAM options:** Pass `128k`, `256k`, `512k` (default via `TetherDrum`), or `2m` (Disto 2 MB bank select).
- **Keyboard:** `Home` / `Shift+Home` = CLEAR (cycle windows), `Esc` = BREAK, `Ctrl+Esc` / `Ctrl+[` = ESC/EOF, `F1`/`F2` (+ `Shift`/`Ctrl`/`Alt`), `CapsLock` = VTIO case toggle (`Ctrl+0`).
- **Quit tether:** Press `^C` (`Ctrl-C`).
