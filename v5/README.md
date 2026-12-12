# tfr9 v5

## 1. Overview

**tfr9 v5** is a unified firmware, host-tool, and software-pack repository for two RP2350B-based 6809/6309 retrocomputing platforms:

- **TFR/911H** — a standalone single-board computer pairing an RP2350B with a real HD6309E/MC6809E CPU, emulated RAM/ROM/MMU/VDG/GIME/floppy/SD/ACIA peripherals, and an optional FujiNet ESP32 hat.
- **Copico Centipede 32z** — an RP2350B cartridge for a real Tandy Color Computer 2 or 3, providing 64K/128K/256K SRAM expansion plus 512K/2M demand-paged `TetherDrum` MMU RAM, CoCo 3 GIME/MMU ("Become CoCo 3" on a CoCo 2), virtual floppies, EmuDsk, real-time clock, and FujiNet support.

Both boards are driven by a single cross-platform Go host tool (**`tether`**, launched via `./tether.sh`) that serves a virtual `/pak` and `/pc` filesystem over USB COBS, provides an interactive serial console and browser-based VDG/CoCo 3 screen + keyboard, and boots self-contained **`.pak`** software bundles.

Supported guest systems include Radio Shack Color BASIC / Extended BASIC / CoCo 3 Super Extended BASIC 2.1, NitrOS-9 Level 1 & Level 2 (CoCo 2, CoCo 3, `flat65280`, `deep65280`, and **JamesBrown** with FujiNet + Basic09), **FUZIX** (`multicomp09`), **Hatvan OS** (`gep9`), **Turbo9OS**, and **TurboLab** (cycle-accurate 6309 bus tracer).

Design documents:
- Architecture & port-profile spec: [doc/v5-notes-and-recommendations-two-and-a-half.md](doc/v5-notes-and-recommendations-two-and-a-half.md)
- `.pak` bundle specification: [doc/pak-design.md](doc/pak-design.md)
- FujiNet / JamesBrown guide: [doc/jamesbrown-fujinet-guide.md](doc/jamesbrown-fujinet-guide.md)
- Workspace & contribution rules: [AGENTS.md](AGENTS.md)

---

## 2. How to Use a Release

A packaged release (`tfr9-release-YYYY-MM-DD-HHMM.zip`) is self-contained and requires no compiler or build tools:

```text
tfr9-release-YYYY-MM-DD-HHMM/
  README.md                    # quick-start release notes
  jamesbrown-fujinet-guide.md  # FujiNet networking & apps guide
  jamesbrown-manual.pdf        # JamesBrown user manual
  io-map.md                    # generated $FFxx hardware I/O map
  tether.sh                    # self-contained POSIX launcher
  *.pak                        # software packs (stored ZIPs; unzip to inspect images)
  bin/
    tfr911h.uf2                # TFR/911H RP2350B firmware
    centipede32z.uf2           # Centipede 32z RP2350B firmware
    tether.<os>-<arch>.exe     # 8 static host binaries (Linux/macOS/Windows)
  contrib/fujinet/             # FujiNet ESP32-DevKitC images + esptool (Linux amd64) + GPL COPYING
```

> **macOS note:** If Gatekeeper blocks downloaded binaries, clear the quarantine attribute once:
> ```sh
> xattr -dr com.apple.quarantine .
> ```

### Booting a `.pak`

Plug in a TFR/911H or Centipede 32z over USB and pass any `.pak` file directly to `./tether.sh`:

```sh
./tether.sh coco3-basic.pak
./tether.sh coco3-nitros9-l2.pak
./tether.sh jamesbrown.pak
```

`tether.sh` automatically selects the right `bin/tether.<os>-<arch>.exe` binary and auto-detects a single attached board. For video-based systems (CoCo 2/3 BASIC and CoCo 2/3 NitrOS-9), open the `http://localhost:8080/` URL printed by `tether` in a browser for the live screen and keyboard.

| `.pak` file | Boards | Description |
|---|---|---|
| `coco2-basic.pak` | TFR/911H, Centipede 32z | CoCo 2 64K Disk Extended Color BASIC 1.1 |
| `coco3-basic.pak` | TFR/911H, Centipede 32z | CoCo 3 512K Super Extended Color BASIC 2.1 (supports trailing `128k`/`256k`/`512k`/`2m`) |
| `coco2-nitros9-l1.pak` | TFR/911H, Centipede 32z | NitrOS-9 Level 1 (CoCo 2 floppy boot, auto-types `DOS`, incl. `basic09` & `runb`) |
| `coco3-nitros9-l2.pak` | TFR/911H, Centipede 32z | NitrOS-9 Level 2 (512K CoCo 3 80T floppy boot, auto-types `DOS`, incl. `basic09` & `runb`; accepts `128k`/`256k`/`512k`/`2m`) |
| `flat65280-nitros9-l1.pak` | TFR/911H, Centipede 32z | NitrOS-9 Level 1 (`flat65280` serial console) |
| `deep65280-nitros9-l2.pak` | TFR/911H, Centipede 32z | NitrOS-9 Level 2 (`deep65280` 512K serial console; accepts `128k`/`256k`/`512k`/`2m`) |
| `jamesbrown.pak` | TFR/911H, Centipede 32z | NitrOS-9 Level 2 (512K) + FujiNet (ESP32 hat) + Basic09 (serial console; accepts `128k`/`256k`/`512k`/`2m`) |
| `foggy-jamesbrown.pak` | TFR/911H, Centipede 32z | NitrOS-9 Level 2 (512K) + FoggyNet (USB simulated FujiNet, no ESP32 needed) + Basic09 |
| `gep9-hatvan.pak` | TFR/911H | Hatvan OS (`gep9` engine, serial console) |
| `fuzix-multicomp09.pak` | TFR/911H | FUZIX 6809 Unix (`multicomp09`, 32 MB root filesystem) |
| `turbo9os.pak` | TFR/911H | Built-in Turbo9OS monitor ROM |
| `turbolab.pak` | TFR/911H | Interactive 6309 bus tracer (accepts `WITH` clauses as extra args) |

### Keeping Disk Writes (`-pak-state`)

`.pak` archives are immutable. By default, writable disk images are staged to a temporary `/tmp/tether-pak-rw-*` directory and discarded on exit. To persist writes across sessions, pass `-pak-state=<dir>`:

```sh
./tether.sh -pak-state="$HOME/pak-state" fuzix-multicomp09.pak
./tether.sh -pak-state="$HOME/pak-state" coco3-nitros9-l2.pak
```

Writable copies are stored under `<dir>/<pak-name>/` and automatically reused on subsequent runs. Delete the copy in `<dir>/<pak-name>/` to reset to a fresh disk.

### Multiple Boards & Extra Arguments

```sh
./tether.sh -just-scan                                  # list attached boards and labels
./tether.sh --id=yksi jamesbrown.pak                    # select a board by label id
./tether.sh -wire=/dev/ttyACM0 coco2-basic.pak          # select a board by serial device
./tether.sh --id=z10 jamesbrown.pak coco3               # pass `coco3` when Centipede 32z is in a real CoCo 3
./tether.sh --id=yksi turbolab.pak WITH trigger = r/0xFFE8 WITH trace_count = 10000
```

### Flashing, Cold Init, and Diagnostics

```sh
# Reflash an already-running board over USB (auto-enters BOOTSEL and copies UF2):
./tether.sh -just-reflash=bin/tfr911h.uf2
./tether.sh -just-reflash=bin/centipede32z.uf2

# Cold-initialize a brand-new Centipede 32z or TFR/911H in BOOTSEL mode (Linux):
./tether.sh -just-cold-init-centipede32z=z10 -wire=/dev/ttyACM0
./tether.sh -just-cold-init-tfr911h=t1 -wire=/dev/ttyACM0

# Cold-initialize a raw FujiNet ESP32-DevKitC hat (Linux amd64; both boards on USB):
./tether.sh -just-cold-init-fujinet-esp32-devkitc='ssid:password' -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0

# Hardware diagnostics:
./tether.sh -just-diagnose-rp2350b
./tether.sh -just-diagnose-fujinet
```

---

## 3. How to Build and Add to the Project

All build intermediates, logs, binaries, `.pak` bundles, and release archives go into `build/` (git-ignored).

### Toolchain Check & Common Targets

`SHELF` defaults to `../..` (the `coco-shelf` directory containing `pico-sdk`, `nitros9`, `lwtools`, `toolshed`, `cmoc`, `fujinet-firmware`, etc.). Override with `make SHELF=/path/to/shelf ...`.

```sh
make help              # list all targets
make doctor            # verify toolchain and shelf paths
make tether            # build native build/tether
make tethers           # cross-build all 8 build/tether.<os>-<arch>.exe binaries
make tfr911h           # build build/tfr911h.uf2 (+ flash-size & SRAM checks)
make centipede32z      # build build/centipede32z.uf2 (+ flash-size & SRAM checks)
make coco2-basic-dsk coco3-basic-dsk coco3-l2-dsk jamesbrown-dsk jamesbrown-32z-dsk
make paks              # build all build/paks/*.pak bundles
make amd64-release     # fast release with only tether.linux-amd64.exe
make release           # full build + stage build/release/ + build/tfr9-release-*.zip
```

From a development checkout, `./tether.sh` prefers `build/tether` and runs `.pak` files directly from `build/paks/`:

```sh
./tether.sh build/paks/coco3-nitros9-l2.pak
./tether.sh --id=yksi -just-reflash=build/tfr911h.uf2
```

### Tests & Static Checks

```sh
make test-host         # C++ host unit tests (ASan/UBSan) + Go unit tests (no board needed)
make check-sh          # POSIX sh lint across all shell scripts (macOS-compatible, no bashisms)
make check-io          # verify I/O handlers are named IN_RAM functions, not lambdas
make check-core1       # verify Core-1 SRAM code makes zero unallowed XIP flash calls
make systest           # live hardware system tests (requires attached board; skips cleanly if absent)
```

### Repository Layout

| Directory | Purpose |
|---|---|
| `boards/` | Pico SDK board headers, pin maps, and flash layouts (`tfr911h_rp2350b.h`, `centipede32z.h`) |
| `firmware/lib/` | Shared RP2350B libraries (`core/`, `fs/`, `tcl/`, `bus/`, `mem/`, `devices/`) |
| `firmware/engines/` | `ports.tsv` (single source of truth for `$FFxx` ports) + `IN_RAM` Hamster & Gerbil bus engines |
| `firmware/products/` | UF2 product entry points: `tfr911h/` (incl. TurboLab) and `centipede32z/` |
| `host/` | Unified Go `tether` module (`cmd/tether`, `internal/cobs`, `internal/foggynet`, etc.) |
| `os/` | Guest OS assets, CoCo-safe NitrOS-9 modules (`os/jamesbrown-32z/`), 6809 `basic09`/`runb`, CoCo BASIC demos |
| `scripts/` | Portable POSIX `sh` build, packaging, flashing, and diagnostic scripts |
| `tests/` | `tests/host/` (C++ host tests) and `tests/systests/` (live hardware test suites) |
| `third_party/` | Vendored `littlefs`, `miniz`, `tcl6.7c` (with `PATCHES.md`) |
| `doc/` | Specifications, `.pak` design, and release guides |

### Adding to the Project

1. **Adding a new `.pak` bundle:**
   - Each `.pak` is a stored ZIP (`zip -0`) containing `manifest.txt`, `run.tcl`, and any ROM/disk images. See [doc/pak-design.md](doc/pak-design.md) for manifest keys (`boards`, `rw`, `coco3_display`, `pass_ctrl_c`, `os9_level`, `foggynet`) and Tcl helpers (`which-file`, `autotype`, `$board`, `$pak_dir`, `$argv`).
   - Add a staging block to [scripts/make-paks.sh](scripts/make-paks.sh) (and a `make-*-dsk.sh` + `Makefile` target if the disk image is built from source), then run `make check-sh && make paks`.
   - Note that the Pico's embedded Tcl 6.7c does not have `eq`; use `[string compare $a $b] == 0`.

2. **Adding a firmware engine, target, or I/O port:**
   - Declare every `(on, run, for)` target and its `$FFxx` port ranges in [firmware/engines/ports.tsv](firmware/engines/ports.tsv), then run `make gen-ports` to regenerate `build/generated/ports_gen.h` and `io-map.md`.
   - Keep Core-1 bus handlers and I/O readers/writers as named `IN_RAM` functions (no lambdas, no XIP flash calls) and verify with `make check-io check-core1 test-host`.

3. **Contribution rules (see [AGENTS.md](AGENTS.md)):**
   - Never edit, build in, or depend on `../v4/`.
   - Commit only on `work*` branches (never `main`).
   - Keep shell scripts strictly POSIX `sh` (`make check-sh`) and Makefiles GNU-make-3.81-compatible.
