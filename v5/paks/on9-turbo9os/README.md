# on9-turbo9os.pak

Runs **Turbo9OS** (built-in ROM image with Basic09) on the **TFR/911H** using the `turbo9sim` target (`hamster_flat` 64 KB RAM engine).

## Usage

```sh
./tether.sh on9-turbo9os.pak
```

## Notes

- **Boards:** TFR/911H only (uses the firmware's built-in Turbo9OS ROM; no external disk image needed).
- **Try in guest:** `mdir`, `basic09`, `mfree`.
- **Quit tether:** Press `^C` (`Ctrl-C`).
