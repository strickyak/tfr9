# turbolab.pak

Runs the **TurboLab** 4-phase cycle-accurate HD6309E bus tracer and interactive workbench on the **TFR/911H**.

## Usage

```sh
./tether.sh turbolab.pak
./tether.sh turbolab.pak WITH trigger = r/0xFFFE WITH trace_count = 100
```

## Notes

- **Boards:** TFR/911H only.
- **Arguments:** Any trailing arguments after `turbolab.pak` are forwarded verbatim as `WITH ...` clauses to `on tfr911h run turbolab`.
- **Quit tether:** Press `^C` (`Ctrl-C`).
