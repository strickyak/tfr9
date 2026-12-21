# on9-fuzix-multicomp09.pak

Runs **FUZIX** (Unix-like OS for 6809) using the `multicomp09` 256 KB 8 KB-banked engine (`hamster_multicomp`) on the **TFR/911H**.

## Usage

```sh
./tether.sh on9-fuzix-multicomp09.pak
./tether.sh -pak-state="$HOME/pak-state" on9-fuzix-multicomp09.pak
```

## Notes

- **Boards:** TFR/911H only.
- **Login & shutdown:** Log in as `root` (no password). Run `shutdown` cleanly inside FUZIX before exiting when using `-pak-state`.
- **Persistence:** `disk.img` is staged writable at `/pak/rw/disk.img`. Pass `-pak-state=<dir>` to preserve filesystem changes across runs.
- **Quit tether:** `pass_ctrl_c = true` forwards `^C` to FUZIX; press **`^]`** (`Ctrl-]`) to exit `tether`.
