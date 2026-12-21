# on9-turbolab.pak

Runs the **TurboLab** 4-phase cycle-accurate HD6309E bus tracer and interactive workbench on the **TFR/911H**.

## Usage

```sh
./tether.sh on9-turbolab.pak
./tether.sh on9-turbolab.pak WITH trigger = r/0xFFFE WITH trace_count = 100
```

## Notes

- **Boards:** TFR/911H only.
- **Arguments:** Any trailing arguments after `on9-turbolab.pak` are forwarded verbatim as `WITH ...` clauses to `on tfr911h run turbolab`.
- **Quit tether:** Press `^C` (`Ctrl-C`).
