# deep65280-nitros9-l2.pak

Runs **NitrOS-9 Level 2 (`deep65280`)** with 8 KB MMU banking, serial console (`TermAcia`), and `EmuDsk` virtual disk (`deep0.dsk`).

## Usage

```sh
./tether.sh deep65280-nitros9-l2.pak
./tether.sh deep65280-nitros9-l2.pak 2m
```

## Notes

- **Boards:** TFR/911H and Centipede 32z (pass trailing `coco3` if running Centipede 32z on a CoCo 3 host).
- **RAM options:** Pass `128k`, `256k`, `512k`, or `2m` after the `.pak` name (defaults to `512k` via `TetherDrum` when tethered, or `256k` standalone).
- **Persistence:** `deep0.dsk` is staged writable at `/pak/rw/deep0.dsk`. Pass `-pak-state=<dir>` to preserve disk writes across runs.
- **Quit tether:** Press `^C` (`Ctrl-C`).
