# coco3-nitros9-l2.pak

Boots **NitrOS-9 Level 2 (CoCo 3)** from an 80-track virtual floppy (`l2_coco3.dsk`) via Super Extended Color BASIC 2.1 (auto-types `DOS`), including standard Level 2 utilities (`mmap`, `smap`, `pmap`, `proc`, `info`), `basic09`, and `runb`.

## Usage

```sh
./tether.sh coco3-nitros9-l2.pak
./tether.sh coco3-nitros9-l2.pak 2m
```

## Notes

- **Boards:** TFR/911H, or Centipede 32z on a real CoCo 3 (`./tether.sh coco3-nitros9-l2.pak coco3`). Stock CoCo 3 `Clock` requires GIME VBORD `/IRQ`, which is unavailable on a CoCo 2 cartridge bus (use `deep65280-nitros9-l2.pak`, `jamesbrown.pak`, or `foggy-jamesbrown.pak` for NitrOS-9 Level 2 on a CoCo 2).
- **Startup prompt:** Answer `Time ?` (`yyyy/mm/dd hh:mm:ss`) at `setime </term` to reach the `{Term|02}/DD:` shell prompt.
- **RAM options:** Pass `128k`, `256k`, `512k` (default via `TetherDrum`), or `2m` (Disto 2 MB bank select).
- **Keyboard:** `Home` / `Shift+Home` = CLEAR (cycle windows), `Esc` = BREAK, `Ctrl+Esc` / `Ctrl+[` = ESC/EOF, `F1`/`F2` (+ `Shift`/`Ctrl`/`Alt`), `CapsLock` = VTIO case toggle (`Ctrl+0`).
- **Quit tether:** Press `^C` (`Ctrl-C`).
