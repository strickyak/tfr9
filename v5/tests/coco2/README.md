# CoCo 2 Per-Pak Repeatable Hardware Tests (`tests/coco2/`)

Standalone Python 3 (stdlib-only) test scripts for every `.pak` compatible with a
real **Tandy Color Computer 2** + **Centipede 32z** (with optional **FujiNet Hat**),
covering both native CoCo 2 targets (`gerbil_sam64k`, `gerbil_fdc`, `gerbil_centiscope`)
and "Become CoCo 3" targets (`gerbil_gime`).

## Scripts

| Script | Pak | What it verifies |
|---|---|---|
| `test_coco2_basic.py` | `coco2-basic.pak` | Disk Extended Color BASIC 1.1, `?MEM;6*7`, `DIR` (`LOADER`) |
| `test_coco2_hdbdos_becker.py` | `coco2-hdbdos-becker.pak` | HDB-DOS Becker CoCo 2 (**FoggyNet** disks + `SAVE` + `run=fuji` `MAIN.BIN`; plus **FujiNet Hat** if seated) |
| `test_coco2_hdbdos_sdc.py` | `coco2-hdbdos-sdc.pak` | HDB-DOS CoCoSDC CoCo 2, `DIR 0`, `DRIVE OFF 1`, `SAVE` to floppy & VHD, `DRIVE #1` |
| `test_coco3_basic.py` | `coco3-basic.pak` | "Become CoCo 3" (`gerbil_gime`) Super Extended BASIC 2.1, `?6*7;MEM`, `DIR`, `WIDTH 80`, `RUN "HSCREEN2"` |
| `test_coco3_hdbdos_becker.py` | `coco3-hdbdos-becker.pak` | "Become CoCo 3" HDB-DOS Becker (**FoggyNet** disks + `SAVE` + `WIDTH 80` + `run=fuji` `MAIN3.BIN`; plus **FujiNet Hat** if seated) |
| `test_coco3_hdbdos_sdc.py` | `coco3-hdbdos-sdc.pak` | "Become CoCo 3" HDB-DOS CoCoSDC, `DIR 0`, `DRIVE OFF 1`, `SAVE`, `DRIVE #1`, `WIDTH 80` |
| `test_on23_fdc.py` | `on23-fdc.pak` | Minimal zero-SLENB# FDC + Disk 1.1 ROM (`trace`), verifies `DISK EXTENDED COLOR BASIC 1.1`, `[gerbil_fdc]`, and `f!d0` |
| `test_on23_centiscope.py` | `on23-centiscope.pak` | Passive bus analyzer, verifies live `cy-F`/`cy-r`/`cy-w` & CoCo 2 `$A027` traces |
| `test_coco2_nitros9_l1.py` | `coco2-nitros9-l1.pak` | Floppy-booted NitrOS-9 Level 1 (`DOS`), `Time ?`, `OS9:`, `basic09`, `ident cmds/runb` |
| `test_flat65280_nitros9_l1.py` | `flat65280-nitros9-l1.pak` | NitrOS-9 Level 1 (`flat65280`, serial console), `mdir`, `mfree`, `echo` |
| `test_deep65280_nitros9_l2.py` | `deep65280-nitros9-l2.pak` | NitrOS-9 Level 2 (`deep65280`, serial console), `mdir`, `mfree`, and `2m` TetherDrum RAM |
| `test_foggy_jamesbrown.py` | `foggy-jamesbrown.pak` | NitrOS-9 L2 JamesBrown over **FoggyNet** (USB), `ls`, `basic09`, `date`, `info` (`HydraDsk`), `fnstatus`, `fnlisthosts`, `fnlistdevs` |
| `test_jamesbrown.py` | `jamesbrown.pak` | NitrOS-9 L2 JamesBrown over **physical FujiNet Hat** (auto-skips if no Hat), `ls`, `basic09`, `date`, `info`, `fnstatus`, `fnlisthosts`, `fnlistdevs` |

> **Note:** `coco3-nitros9-l2.pak`, `coco3-nitros9-eou.pak`, and `h-coco3-nitros9-eou.pak` are
> tested in [`tests/coco3/`](../coco3/) (and on TFR/911H) because stock CoCo 3 NitrOS-9 `Clock`
> relies on GIME VBORD `/IRQ`, which is not present on the CoCo 2 cartridge bus.

## Usage

Run all 13 tests:

```sh
./tests/coco2/run_all.py
./tests/coco2/run_all.py --id=z444444
./tests/coco2/run_all.py --mode=foggy   # or --mode=hat or --mode=both (default)
```

Run any individual pak test:

```sh
./tests/coco2/test_coco2_basic.py --id=z444444
./tests/coco2/test_coco2_hdbdos_becker.py --id=z444444 --mode=foggy
./tests/coco2/test_foggy_jamesbrown.py --id=z444444
```

Logs are written to `build/systest-logs/coco2/`. Exit codes: `0` = PASS, `1` = FAIL, `2` = SKIP.
