# on9-gep9-hatvan.pak

Runs **Hatvan OS** on the **TFR/911H** using the `gep9` 256-byte paged MMU (`hamster_gep9`) and EMBIGGEN capability-gated I/O engine.

## Usage

```sh
./tether.sh on9-gep9-hatvan.pak
./tether.sh -pak-state="$HOME/pak-state" on9-gep9-hatvan.pak
```

## Notes

- **Boards:** TFR/911H only.
- **Persistence:** `hatvan0.dsk` is staged writable at `/pak/rw/hatvan0.dsk`. Pass `-pak-state=<dir>` to keep disk writes across runs.
- **Quit tether:** `pass_ctrl_c = true` forwards `^C` to Hatvan OS; press **`^]`** (`Ctrl-]`) to exit `tether`.
