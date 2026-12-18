# flat65280-nitros9-l1.pak

Runs **NitrOS-9 Level 1 (`flat65280`)** in 64 KB flat RAM with a serial console (`TermAcia`) and `EmuDsk` virtual disk (`flat0.dsk`).

## Usage

```sh
./tether.sh flat65280-nitros9-l1.pak
./tether.sh -pak-state="$HOME/pak-state" flat65280-nitros9-l1.pak
```

## Notes

- **Boards:** TFR/911H and Centipede 32z (pass trailing `coco3` if running Centipede 32z on a CoCo 3 host).
- **Persistence:** `flat0.dsk` is staged writable at `/pak/rw/flat0.dsk`. Pass `-pak-state=<dir>` to keep changes across runs.
- **Quit tether:** Press `^C` (`Ctrl-C`).
