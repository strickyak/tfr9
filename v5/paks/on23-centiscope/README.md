# `on23-centiscope.pak` — Passive Bus Cycle Logic Analyzer (CoCo 1, 2, and 3)

## Overview

`on23-centiscope.pak` turns a **Centipede 32z** cartridge running the standard v5
`centipede32z.uf2` firmware into a **strictly passive 6809/6309 bus observer**
(`gerbil_centiscope` engine):

- **Never responds to any READ cycle:** `SLENB#` and `D0..D7` are never driven,
  neither at startup (`passive_boot = true` skips the active `gspoon` console)
  nor while tracing.
- **Works on CoCo 1, CoCo 2, and CoCo 3:** requires no tight read-reply
  turnaround and does not try to track CoCo 3 GIME/MMU address translations on
  the RP2350B.
- **Streams compressed bus cycles over USB:** every observed read (`cy-F`
  First Instruction Cycle predicted by `CpuTracker`, or `cy-r` operand/data
  read) and write (`cy-w`, enabled by `ram_verbose = true`) is compressed on
  Core 0 (`C_COMPRESSED_CYCLES`) and logged by `tether` to stderr, while also
  passively mirroring writes to the live web screen (`http://localhost:8080`).
- **Survives CoCo physical RESET:** pressing the CoCo's RESET button does not
  reboot the Pico, so you can capture full cold/warm reset traces from
  `$FFFE/$FFFF`.
- **Stays discoverable in `--just-scan`:** unlike v4's standalone
  `centiscope.uf2`, this runs inside standard v5 `centipede32z.uf2`, so
  `--just-scan`, `-just-get-cycles`, `-just-get-text`, `-just-restart`, and
  `-just-reflash` all keep working.

## Hardware

- **Board:** `centipede32z` plugged into a **CoCo 1**, **CoCo 2**, or **CoCo 3**
  (for cycle-level tracing on **TFR/911H**, use `on9-turbolab.pak` instead).

## Usage

Capture a full read + write trace to a log file (`stderr`):

```sh
./tether.sh build/paks/on23-centiscope.pak 2> /tmp/centiscope.log
```

With an explicit board selector when multiple boards are attached:

```sh
./tether.sh -wire id=praha build/paks/on23-centiscope.pak 2> /tmp/centiscope.log
```

### Optional Arguments (after `on23-centiscope.pak`)

- `writes` / `writes-only` — log only write cycles (`cy-w`) for near-full-speed
  tracing with minimal `HALT#` throttling (also keeps the live web display
  updated).
- `reads` / `all` — log both read and write cycles (default).
- `nohalt` — disable `HALT#` FIFO flow control so the RP2350B never pulls
  `HALT#` low either (100% zero-pin-drive passive; read cycles may drop if the
  bus outruns USB).
- `coco1` / `coco2` / `coco3` — select the host label (`coco2` or `coco3`; both
  run the identical passive `gerbil_centiscope` engine).

### Inspecting the Trace

Each line in the stderr log shows the cycle type, 16-bit bus address, 8-bit
data bus byte, and monotonic cycle number:

```text
cy-F a027   -> 1a  #12  ORCC #$50
cy-r a028   -> 50  #13
cy-w 0400 <- 20    #145  ' '
```

### Joining Traces with ROM Assembly Listings (`-abslists`)

Pass comma-separated `lwasm` `.list` files with absolute addresses via
`-abslists` to annotate every `cy-F` instruction fetch with its original
assembly source, labels, and comments. For example, using the ROM listings in
`../../toolshed/cocoroms/`:

```sh
# CoCo 1 / CoCo 2 Color BASIC + Extended Color BASIC:
./tether.sh \
  -abslists ../../toolshed/cocoroms/bas13.rom.list,../../toolshed/cocoroms/extbas11.rom.list \
  build/paks/on23-centiscope.pak 2> /tmp/centiscope.log

# Add Disk BASIC 1.1 if a disk controller ROM is present:
./tether.sh \
  -abslists ../../toolshed/cocoroms/bas13.rom.list,../../toolshed/cocoroms/extbas11.rom.list,../../toolshed/cocoroms/disk11.rom.list \
  build/paks/on23-centiscope.pak 2> /tmp/centiscope.log

# CoCo 3 Super Extended Color BASIC:
./tether.sh \
  -abslists ../../toolshed/cocoroms/coco3.rom.list \
  build/paks/on23-centiscope.pak coco3 2> /tmp/centiscope.log
```

To inspect the last 256 bus cycles on demand from another terminal, or exit back
to the Tcl prompt:

```sh
./tether.sh -just-get-cycles
./tether.sh -just-restart=27
```
