# h6309-coco3-nitros9-eou.pak

Runs L. Curtis Boyle's **NitrOS-9 Level 2 Ease of Use (EOU 1.0.1, H6309 Native Mode edition)** for CoCo 3, booting from `63EMU.dsk` with `63SDC.VHD` mounted on `/DD` (`EmuDsk`), pre-configured for 80-column RGB display and live `$FF72` hardware RTC (`date -t`).

## Usage

```sh
./tether.sh h6309-coco3-nitros9-eou.pak
./tether.sh h6309-coco3-nitros9-eou.pak 2m
./tether.sh -pak-state="$HOME/pak-state" h6309-coco3-nitros9-eou.pak 2m
```

## Notes

- **CPU & host requirement:** Requires a **Hitachi HD6309E / HD63C09E** CPU and GIME VBORD `/IRQ` (standard on TFR/911H, or an HD6309-upgraded real CoCo 3 with Centipede 32z via `./tether.sh h6309-coco3-nitros9-eou.pak coco3`). For an MC6809E, use `coco3-nitros9-eou.pak`.
- **RAM options:** Defaults to `512k`; pass `2m` for 2 MB (`2048k`, Disto bank select via `TetherDrum`).
- **GUI & Mouse:** Type `GSHELL` at the `{Term|02}/DD:` prompt. Move the mouse and left-click / double-click over the browser canvas at `http://localhost:8080/` to drive the CoCo joystick pointer and button.
- **Keyboard:** `Home` / `Shift+Home` cycles Multi-Vue windows (`CLEAR`), `F1`/`F2` (+ `Shift`/`Ctrl`/`Alt`), `Esc` = BREAK, `Ctrl+Esc` / `Ctrl+[` = ESC/EOF, `CapsLock` = VTIO case toggle.
- **Quit tether:** Press `^C` (`Ctrl-C`).
