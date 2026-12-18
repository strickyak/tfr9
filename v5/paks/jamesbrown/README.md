# jamesbrown.pak

Runs the **JamesBrown** NitrOS-9 Level 2 distribution with Unix utilities (`ls`, `vi`, `man unix`), games (`tetris`), `basic09`, `info`, and physical **FujiNet ESP32 Hat** support (`fnstatus`, `fnconfig`, `fnweather`, `fnnews`, `fnstocks`, `fnbounce`, `fnbattleship`, `/x0`–`/x3` DriveWire mounts).

If you do **not** have a physical ESP32 FujiNet Hat attached, use `foggy-jamesbrown.pak` instead.

## Usage

```sh
./tether.sh jamesbrown.pak
./tether.sh jamesbrown.pak 2m
./tether.sh -pak-state="$HOME/pak-state" jamesbrown.pak
```

## Notes

- **Boards:** TFR/911H (`tfr911-jamesbrown.dsk`, H6309) and Centipede 32z (`centipede32z-jamesbrown.dsk`, M6809E).
- **RAM options:** Pass `128k`, `256k`, `512k`, or `2m` after the `.pak` name.
- **Quit tether:** `pass_ctrl_c = true` forwards `^C` to NitrOS-9; press **`^]`** (`Ctrl-]`) to exit `tether`.
- **More docs:** See `jamesbrown-fujinet-guide.md` and `jamesbrown-manual.pdf` in the release archive.
