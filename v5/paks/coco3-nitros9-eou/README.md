# coco3-nitros9-eou.pak

Runs L. Curtis Boyle's **NitrOS-9 Level 2 Ease of Use (EOU 1.0.1, M6809 edition)** for CoCo 3, booting from `68EMU.dsk` with `68SDC.VHD` mounted on `/DD` (`EmuDsk`), pre-configured for 80-column RGB display and live `$FF72` hardware RTC (`date -t`).

## Usage

```sh
./tether.sh coco3-nitros9-eou.pak
./tether.sh coco3-nitros9-eou.pak 2m
./tether.sh -pak-state="$HOME/pak-state" coco3-nitros9-eou.pak 2m
```

## Notes

- **Boards:** TFR/911H (runs HD6309E in 6809 mode), or Centipede 32z on a real CoCo 3 (`./tether.sh coco3-nitros9-eou.pak coco3`). Stock CoCo 3 `Clock` requires GIME VBORD `/IRQ`, which is unavailable on a CoCo 2 cartridge bus. For 6309 Native Mode, use `h6309-coco3-nitros9-eou.pak`.
- **RAM options:** Defaults to `512k`; pass `2m` for 2 MB (`2048k`, Disto bank select via `TetherDrum`).
- **GUI & Mouse:** Type `GSHELL` at the `{Term|02}/DD:` prompt. Move the mouse and left-click / double-click over the browser canvas at `http://localhost:8080/` to drive the CoCo joystick pointer and button.
- **Keyboard:** `Home` / `Shift+Home` cycles Multi-Vue windows (`CLEAR`), `F1`/`F2` (+ `Shift`/`Ctrl`/`Alt`), `Esc` = BREAK, `Ctrl+Esc` / `Ctrl+[` = ESC/EOF, `CapsLock` = VTIO case toggle.
- **Quit tether:** Press `^C` (`Ctrl-C`).
