# foggy-jamesbrown.pak

Runs the **JamesBrown** NitrOS-9 Level 2 distribution with **FoggyNet** — FujiNet / DriveWire tunneled over USB (`with becker over usb`, `foggynet = true`), requiring **no physical ESP32 FujiNet Hat**.

## Usage

```sh
./tether.sh foggy-jamesbrown.pak
./tether.sh foggy-jamesbrown.pak 2m
./tether.sh -pak-state="$HOME/pak-state" foggy-jamesbrown.pak
```

## Notes

- **Boards:** TFR/911H (`tfr911-jamesbrown.dsk`, H6309) and Centipede 32z (`centipede32z-jamesbrown.dsk`, M6809E).
- **RAM options:** Pass `128k`, `256k`, `512k`, or `2m` after the `.pak` name.
- **Networking:** `manifest.txt` enables `-foggynet` automatically so `fnstatus`, `fnweather`, `fnnews`, `fnstocks`, and `/x0`–`/x3` mounts work over your PC's network via USB.
- **Quit tether:** `pass_ctrl_c = true` forwards `^C` to NitrOS-9; press **`^]`** (`Ctrl-]`) to exit `tether`.
