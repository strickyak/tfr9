# CoCo 3 Per-Pak Repeatable Hardware Tests (`tests/coco3/`)

Standalone Python 3 (stdlib-only) test scripts for every `.pak` compatible with a
real **Tandy Color Computer 3** + **Centipede 32z** (with optional **FujiNet Hat**).

## Scripts

| Script | Pak | What it verifies |
|---|---|---|
| `test_coco3_basic.py` | `coco3-basic.pak` | Super Extended BASIC 2.1, `?6*7;MEM`, `DIR`, `WIDTH 80`, `RUN "HSCREEN2"` |
| `test_coco3_hdbdos_becker.py` | `coco3-hdbdos-becker.pak` | **FoggyNet** (`DIR 0`, `DRIVE OFF 1`, floppies + volumes, `SAVE`, `WIDTH 80`, `cold run=fuji` `MAIN3.BIN`) **and** **FujiNet Hat** (`hat cold` floppies + `hat cold run=fuji` real ESP32 `MAIN3.BIN`) |
| `test_coco3_hdbdos_sdc.py` | `coco3-hdbdos-sdc.pak` | HDB-DOS CoCoSDC banner, `DIR 0`, `DRIVE OFF 1`, `SAVE` to floppy & VHD, `DRIVE #1`, `WIDTH 80` |
| `test_on23_fdc.py` | `on23-fdc.pak` | Minimal passive-boot FDC + Disk 1.1 ROM (`coco3 trace`), `DIR`, `WIDTH 80` |
| `test_on23_centiscope.py` | `on23-centiscope.pak` | Passive bus analyzer (`coco3`), verifies live `cy-F`/`cy-r`/`cy-w` & `$8C1B`/`$FF90` traces |
| `test_coco3_nitros9_l2.py` | `coco3-nitros9-l2.pak` | Floppy-booted NitrOS-9 Level 2 (`DOS`), 80-col shell, `mfree`, `info`, `basic09` |
| `test_coco3_nitros9_eou.py` | `coco3-nitros9-eou.pak` | NitrOS-9 L2 EOU 1.0.1 (6809), 80×25 shell, live `$FF72` RTC (`date -t`), `mfree`, `gshell` RGB 640×192×4 |
| `test_h_coco3_nitros9_eou.py` | `h-coco3-nitros9-eou.pak` | NitrOS-9 L2 EOU 1.0.1 (HD63C09E Native Mode), 80×25 shell, live RTC, `mfree`, `gshell` RGB 640×192×4 |
| `test_foggy_jamesbrown.py` | `foggy-jamesbrown.pak` | NitrOS-9 L2 JamesBrown over **FoggyNet** (USB), `ls`, `basic09`, `date`, `info`, `fnstatus`, `fnlisthosts`, `fnlistdevs` |
| `test_jamesbrown.py` | `jamesbrown.pak` | NitrOS-9 L2 JamesBrown over **physical FujiNet Hat** (auto-skips if no Hat), `ls`, `basic09`, `date`, `info`, `fnstatus`, `fnlisthosts`, `fnlistdevs` |

## Usage

Run all 10 tests:

```sh
./tests/coco3/run_all.py
./tests/coco3/run_all.py --id=z201
./tests/coco3/run_all.py --mode=foggy   # or --mode=hat or --mode=both (default)
```

Run any individual pak test:

```sh
./tests/coco3/test_coco3_hdbdos_becker.py --id=z201 --mode=both
./tests/coco3/test_jamesbrown.py --id=z201
./tests/coco3/test_h_coco3_nitros9_eou.py --id=z201
```

Logs are written to `build/systest-logs/coco3/`. Exit codes: `0` = PASS, `1` = FAIL, `2` = SKIP.
