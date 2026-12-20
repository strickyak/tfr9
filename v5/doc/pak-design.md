# `.pak` Software Pack & Named Boot Design Proposal

**Status:** Accepted design (2026-11-27) — supersedes the strawman in `doc/v5-notes-and-recommendations-two-and-a-half.md` Appendix F and adds a named `.pak` + `argv` boot mechanism across both **TFR/911H** and **Centipede 32z** alongside the existing numeric `boot_mode` (`/rc/modeN.tcl`) mechanism.

---

## 1. Audit of Current `run-*.sh` Configurations

There are currently **15** top-level `run-*.sh` launchers (plus two shared helpers `scripts/run-tfr911h-demo.sh` and `scripts/run-centipede32z-demo.sh`). Every one of them performs the same five jobs in slightly different ways:

1. **Find & stage files** into a per-demo `-pc` directory (`build/demo-pc/<name>/`) by copying (because `tether` refuses symlinks under `/pc`).
2. **Select hardware & engine** via Tcl `on <host> run <os> for <target> [with ...]`.
3. **Attach memory images, disks, and mode bits** via `Config(...)` (and `menu store Config` on some scripts).
4. **Trigger boot** using a hardcoded numeric `bootmode` (`9010..9060` writing `/pc/modeN.tcl`) or `-just-restart=27` + `-just-inject=...`.
5. **Configure host `tether` flags** (`-centipede`, `-coco3`, `-level=1|2`, `-pass_ctrl_c`, `-cooked`/`-readline`/`-n`, `-wire=...`).

### 1.1 Complete Configuration Inventory

| Launcher | Board / Host | Tcl Target (`on`/`run`/`for`/`with`) | Preloaded Memory Images | Attached Disks | `Config(...)` Mode Bits | Current Boot Mechanism | Host `tether` Flags |
|---|---|---|---|---|---|---|---|
| `run-tfr911h-turbo9os.sh` | `tfr911h` | `on tfr911h run turbo9os for turbo9sim` | *(built-in ROM)* | none | defaults | `bootmode=9010` (`/pc/mode9010.tcl`) | *(default)* |
| `run-tfr911h-turbolab.sh` | `tfr911h` | `on tfr911h run turbolab [with ...]` | built-in or `with image = ...` | none | CLI `WITH` args | `bootmode=9020` | *(default)* |
| `run-tfr911h-flat65280-nitros9-l1.sh` | `tfr911h` | `on tfr911h run nitros9l1 for flat65280` | `flat_img=/pc/flat65280.img` (64 KB) | `drive0=/pc/flat0.dsk` (EmuDsk) | `drive1=""` | `bootmode=9031` | *(default)* |
| `run-tfr911h-deep65280-nitros9-l2.sh` | `tfr911h` | `on tfr911h run nitros9l2 for deep65280` | `flat_img=/pc/deep65280.img` (64 KB) | `drive0=/pc/deep0.dsk` (EmuDsk) | `drive1=""` | `bootmode=9032` | *(default)* |
| `run-tfr911h-jamesbrown.sh` | `tfr911h` | `on tfr911h run nitros9l2 for jamesbrown` | *(Track-34 boot from `drive0`)* | `drive0=/pc/tfr911-jamesbrown.dsk` | `flat_img=""`, `drive1=""` | `bootmode=9033` | `-pass_ctrl_c -level=2` |
| `run-tfr911h-gep9-hatvan.sh` | `tfr911h` | `on tfr911h run hatvan for gep9` | `flat_img=kernel_6809.decb`, `task1=rbf_6809.decb`, `task2=procfs_6809.decb` | `drive0=/pc/hatvan0.dsk` | `drive1..3=""` | `bootmode=9040` | `-pass_ctrl_c` (+ `-c`/`-r`/`-n`) |
| `run-tfr911h-fuzix.sh` | `tfr911h` | `on tfr911h run fuzix for multicomp09` | `flat_img=/pc/fuzix.bin` | `drive0=/pc/disk.img` (SD) | `drive1..3=""` | `bootmode=9050` | *(default)* |
| `run-tfr911h-coco2-basic.sh` | `tfr911h` | `on tfr911h run rsbasic for coco2 with e1 with info with rtc` | *(built-in CoCo 2 + Disk 1.1 ROMs)* | `/pc/f0` (`coco2_basic.dsk`, floppy) | defaults (`floppy_pc`) | `bootmode=9060` | browser `:8080` |
| `run-centipede32z-coco2-basic.sh` | `centipede32z` (`coco2`) | `on coco2 run rsbasic for coco2 with e1 with info with rtc` | *(built-in Disk 1.1 ROM)* | `/pc/f0` (`coco2_basic.dsk`, floppy) | `floppy_pc=1`, `floppy_fd=0` | `restart=27` + `just-inject` | `-centipede` |
| `run-centipede32z-coco2-nitros9-l1.sh` | `centipede32z` (`coco2`) | `on coco2 run rsbasic for coco2 with e1 with info with rtc` | *(built-in Disk 1.1 ROM)* | `/pc/f0` (`l1_coco.dsk`, floppy) | `ram_64k=1`, `rom_disk11=1`, `floppy_pc=1`, `floppy_fd=0` | `restart=27` + `just-inject` | `-centipede` (user types `DOS`) |
| `run-centipede32z-coco3-basic.sh` | `centipede32z` (`coco2`) | `on coco2 run rsbasic for coco3 with e1 with info with rtc` | *(built-in CoCo 3 + Disk 1.1 ROMs)* | `/pc/f0` (`coco3_basic.dsk`, floppy) | `floppy_pc=1`, `floppy_fd=0` | `restart=27` + `just-inject` | `-centipede -coco3` |
| `run-centipede32z-flat65280-nitros9-l1.sh` | `centipede32z` (`coco2`\|`coco3`) | `on $HOST_COCO run nitros9l1 for flat65280` | `flat_img=/pc/flat65280.img` | `drive0=/pc/flat0.dsk` (EmuDsk) | `drive1=""` | `bootmode=9031` | `-centipede -level=1` |
| `run-centipede32z-deep65280-nitros9-l2.sh` | `centipede32z` (`coco2`\|`coco3`) | `on $HOST_COCO run nitros9l2 for deep65280` | `flat_img=/pc/deep65280.img` | `drive0=/pc/deep0.dsk` (EmuDsk) | `drive1=""` | `bootmode=9032` | `-centipede -level=2` |
| `run-centipede32z-nitros9-coco3.sh` | `centipede32z` (`coco2`\|`coco3`) | `on $HOST_COCO run nitros9l2 for coco3` | optional `flat_img=/pc/coco3.img` or Track-34 | `drive0=/pc/coco3.dsk` (EmuDsk) | `drive1=""` | `bootmode=9033` | `-centipede -level=2` |
| `run-centipede32z-jamesbrown.sh` | `centipede32z` (`coco2`\|`coco3`) | `on $HOST_COCO run nitros9l2 for jamesbrown` | *(Track-34 boot from `drive0`)* | `drive0=/pc/centipede32z-jamesbrown.dsk` | `flat_img=""`, `drive1=""` | `bootmode=9034` | `-centipede -pass_ctrl_c -level=2` |
| `run-gep9-jamesbrown.sh` *(sim)* | host `gep9` | *(host Go simulator, not RP2350B)* | *(Track-34 boot)* | `-disk0 tfr911-jamesbrown.dsk` | `foggynet` | `-wire=exec:gep9 ...` | `-pass_ctrl_c -level=2` |

### 1.2 Friction & Gaps Exposed by the Audit

1. **Numeric `bootmode` collisions & boilerplate:** We had to invent arbitrary numbers (`9010..9060`) to dodge stale `/rc/modeN.tcl` files in LittleFS (spec S55), and every script duplicates `PC_DIR` staging, wire discovery, and `modeN.tcl` generation.
2. **Two incompatible disk attachment conventions:** `EmuDsk`/`Hatvan`/`Fuzix` take VFS paths in `Config(drive0..3)`, whereas `floppy.h` ignores `Config(drive0..3)` and hardcodes `/pc/f0..f3` or `/fd/f0..f3` based on `Config(floppy_pc)` / `Config(floppy_fd)`.
3. **64-byte path buffers in `Config`:** `flat_img[64]`, `drive0..3[64]`, `task1[64]`, `task2[64]` in `firmware/lib/core/config.h` are too short for paths like `/pc/paks/centipede32z-jamesbrown.pak!/centipede32z-jamesbrown.dsk` (64 chars!).
4. **Split host vs. firmware config:** Options like `-pass_ctrl_c`, `-level=2`, `-coco3`, and board selection (`b=tfr9` vs `b=centipede`) live only in the shell scripts today; booting from Tcl alone cannot convey them to `tether`.
5. **Ad-hoc runtime arguments:** `-coco2`/`-coco3`, TurboLab `WITH ...` clauses, and future options (`--ram=512k`, auto-type commands, custom `startup` or `.BAS` files) each have custom shell parsing.

---

## 2. `.pak` Archive Format Comparison & Recommendation

| Criterion | **Stored ZIP (`zip -0`)** *(Recommended)* | Deflated ZIP (`zip`) | Unix `ar` (uncompressed) |
|---|---|---|---|
| **Already supported in v5 firmware?** | **Yes** — `ZipArchiveNode` (`vfs.h`, S50) detects `PK\x03\x04` by content (works on `.pak` today) and streams stored entries at `data_ofs + pos` with **zero heap buffers** and full `seek()`. | Partially — miniz streaming inflater works sequentially (`05_zip_stream_test.sh`), but needs **~47 KB contiguous heap** (tight vs. ~55–59 KB free, S51) and cannot seek backwards without restarting. | No — would need a new `ArArchiveNode` (~100 lines in `vfs.h`, simple 60-byte ASCII headers `!<arch>\n`). |
| **Random-access disk images (`*.dsk`, `*.img`)** | **Excellent** — O(1) seek straight to `data_ofs + offset`. | **Unsuitable** — random sector reads/writes are impossible or painfully slow. | **Excellent** — O(1) seek straight to `member_ofs + offset`. |
| **Subdirectories & long filenames** | **Full support** (`disks/d0.dsk`, `docs/README.md`, arbitrary UTF-8 names). | Full support. | **Poor** — flat namespace only; 16-char filename limit in classic `ar` with incompatible GNU (`//` table) vs. BSD/macOS (`#1/len`) extensions. |
| **Cross-platform tooling (Linux / macOS / Windows / Go)** | **Universal** — `zip`/`unzip`, Go `archive/zip`, Python `zipfile`, native OS file explorers. | Universal. | Unix/macOS `ar` (with BSD vs. GNU quirks); awkward on Windows; not in Go stdlib. |
| **In-place writable disk images** | Breaks ZIP CRC32 unless CRC is updated or ignored; **better handled via copy-on-write / sidecar** (see §2.1). | Impossible in place. | Works in place (no checksums), **but** mutates the distributed `.pak` file directly. |

### Recommendation
Use **uncompressed ("stored", method 0) ZIP (`zip -0`)** as the canonical `.pak` format:
- It works out of the box with v5's existing `ZipArchiveNode` streaming reader (S50), Go's `archive/zip`, and every desktop OS.
- Small text members (`run.tcl`, `manifest.txt`, `startup`, `startup.bas`) *may* be stored or deflated (storing everything with `zip -0` is simplest and avoids miniz's 47 KB inflate buffer altogether).
- Large binary/disk images (`*.dsk`, `*.img`, `*.bin`, `*.decb`) **must be stored (`zip -0`)**.
- **Unpacked directory equivalence:** During development, a plain directory containing `run.tcl` and its assets works identically to a `.pak` archive (no re-packing needed on every edit).

### 2.1 Writable Disks & Immutability
A `.pak` file should be treated as an **immutable distribution artifact** (like a `.iso` or `.app` bundle). When a guest OS writes to a disk image inside a `.pak` (e.g. saving a BASIC program or editing a file on NitrOS-9 `drive0`):
- **Read-only by default** if opened directly from `$pak_dir/disk0.dsk` (safe for LittleFS `/lfs/paks/` and shared `/pc/paks/`).
- **Writable session overlay / copy (on `/pc` via `tether`):** `tether` can expose a per-pak writable state directory (e.g., `<state-dir>/<pak-stem>/disk0.dsk` or `-rw` sidecar) initialized lazily by copying the stored member out of the `.pak` on first write (or on launch when `run.tcl` / `manifest.txt` marks a drive `rw`).
- **Explicit external disk override:** Passing `drive0=/pc/mywork.dsk` in `argv` mounts a user's own writable disk directly without touching the `.pak`.

---

## 3. Anatomy of a `.pak` Archive

```text
jamesbrown.pak                      # ZIP archive (zip -0)
├── run.tcl                         # Required: entry script executed by RP2350B Tcl
├── manifest.txt                    # Optional: declarative metadata & host tether defaults
├── startup                         # Optional: OS-9 startup script (see §5.2)
├── startup.bas                     # Optional: initial Color BASIC program (see §5.3)
├── startup.type                    # Optional: post-boot auto-type keystrokes (see §5.1)
├── centipede32z-jamesbrown.dsk     # Stored (method 0) OS-9 / DECB / Fuzix disk image(s)
├── tfr911-jamesbrown.dsk           # (A universal pak can carry both or board-specific images)
└── README.md                       # Optional documentation
```

### 3.1 `manifest.txt` (Declarative, Never Executed on PC)
Consistent with the v5 Threat Model (spec R18: *the PC never executes user-contributed code*), `tether` only parses plain `key = value` lines from `manifest.txt` (ignoring unknown keys) to configure **host-side defaults** before booting the Pico:

```ini
name = jamesbrown
version = 2026-11-27
description = NitrOS-9 Level 2 + FujiNet + Basic09 (Andrew Diller edition)
boards = tfr911h, centipede32z
pass_ctrl_c = true
os9_level = 2
# coco3_display = true    # used by coco3-basic.pak
# foggynet = true         # used by foggy-jamesbrown.pak (simulated FujiNet over USB)
# terminal = cbreak       # cbreak | cooked | readline
```

Explicit CLI flags passed to `tether` (e.g. `-cooked`, `-bind=:8081`, `-wire=...`) always override `manifest.txt`.

### 3.2 Tcl Environment Set Before Sourcing `run.tcl`
When the firmware executes a `.pak`, it sets these global Tcl variables before running `source $pak_dir/run.tcl`:

| Variable | Value | Purpose |
|---|---|---|
| `pak_filepath` | Resolved VFS path of the `.pak` file (or dev directory), e.g. `/pak/jamesbrown.pak` or `/lfs/paks/coco2-basic.pak` | Exact path requested by the user / boot block |
| `pak_dir` | `"$pak_filepath!"` if archive, or `"$pak_filepath"` if directory | Uniform prefix for reading members: `"$pak_dir/disk0.dsk"` |
| `argv` | Tcl list of extra arguments (e.g. `{coco3 ram=512k type=DOS\r}`) | Replaces ad-hoc shell argument parsing |
| `argc` | `[llength $argv]` | Argument count |
| `board` | `"tfr911h"` or `"centipede32z"` | Allows one universal `.pak` to support both boards |

### 3.3 Example `run.tcl` Scripts

**Example 1 — Universal `deep65280.pak` (works on both TFR/911H and Centipede 32z):**
```tcl
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
}
on $host run nitros9l2 for deep65280
set Config(flat_img) "$pak_dir/deep65280.img"
set Config(drive0)   "$pak_dir/deep0.dsk"
set Config(drive1)   ""
bye
```

**Example 2 — `coco2-nitros9-l1.pak` (auto-typing `DOS` after BASIC boots):**
```tcl
on coco2 run rsbasic for coco2 with e1 with info with rtc
set Config(drive0) "$pak_dir/l1_coco.dsk"
autotype -delay 2500 "DOS\r"
bye
```

**Example 3 — `hatvan-gep9.pak`:**
```tcl
on tfr911h run hatvan for gep9
set Config(flat_img) "$pak_dir/kernel_6809.decb"
set Config(task1)    "$pak_dir/rbf_6809.decb"
set Config(task2)    "$pak_dir/procfs_6809.decb"
set Config(drive0)   "$pak_dir/hatvan0.dsk"
bye
```

**Example 4 — `turbolab.pak` (passing `WITH` clauses via `argv`):**
```tcl
eval [concat [list on tfr911h run turbolab] $argv]
bye
```

---

## 4. Named Packfile + `argv` Boot (Alongside Numeric `boot_mode`)

### 4.1 Watchdog-Surviving `BootRequest` in `__uninitialized_ram`
Today both firmwares persist `uint32_t boot_mode` + `boot_mode_check` across `rp2350_reset_standard()`. We keep numeric `boot_mode` intact and add a validated `BootRequest` struct in `__uninitialized_ram` (`firmware/lib/core/boot_req.h`, ~400 bytes) for named `.pak` boots:

```cpp
struct BootRequest {
  uint32_t magic;         // 0x50414B35 ('PAK5')
  uint32_t crc32;         // CRC32 over flags..argv_buf
  uint8_t  flags;         // bit 0: stay_in_repl; bit 1: booted_via_rpc
  uint8_t  reserved;
  uint16_t argv_len;      // bytes used in argv_buf (NUL-separated entries)
  char     pak_path[128]; // e.g. "/pak/jamesbrown.pak", "/lfs/paks/foo.pak", or "jamesbrown"
  char     argv_buf[256]; // arg0\0arg1\0...
};
```

- On boot, `repl.h` (TFR/911H) and `gspoon.h` (Centipede 32z) first check `BootRequest` (`magic` + `crc32`, then clear `magic = 0` so a subsequent power-cycle or panic doesn't loop).
- If `BootRequest` is valid:
  - If `stay_in_repl` is set, drop straight to `TCL>` without sourcing any startup scripts.
  - Otherwise, if `pak_path[0] != '\0'`, wait for `usb_tether_ok()` when `pak_path` starts with `/pc` or `/pak` (using the existing S53/S54 DTR wait), then execute `boot $pak_path {*}$argv`.
- If no `BootRequest` is present, fall through to the existing numeric `boot_mode` (`/rc/modeN.tcl` and keyboard-held boot key) path unchanged.

### 4.2 Zero-Copy `/pak` Virtual Mount in `tether`
When a user runs:

```sh
tether -pak paks/jamesbrown.pak -- coco2 ram=512k
```

1. `tether` opens `paks/jamesbrown.pak` (either a `.pak` archive or an unpacked directory) directly on the host **without copying 10 MB disk images into `/tmp/pc`**, and exposes it to the firmware's VFS under a dedicated read-only root **`/pak`** (e.g. `/pak/jamesbrown.pak`), while `/pc` remains available for the user's normal `-pc` directory.
2. `tether` reads optional `manifest.txt` from the `.pak` to pick the matching board (`b=tfr9` vs `b=centipede`) if `-wire` was not specified, and applies host defaults (`-pass_ctrl_c`, `-level`, `-coco3`, `-foggynet`).
3. `tether` sends a new PicoRPC **`boot-pak`** (payload: `flags`, `pak_path`, `argv[]`) which populates `BootRequest` and calls `rp2350_reset_standard()`.
4. After USB re-enumeration (~2 s), firmware runs `launch /pak/jamesbrown.pak coco2 ram=512k`, sourcing `/pak/jamesbrown.pak!/run.tcl` with `pak_filepath`, `pak_dir`, and `argv` set!

### 4.3 Interactive Tcl `launch` Command & `/rc/modeN.tcl` Integration
- From `TCL>`, a user (or any `/rc/modeN.tcl` script) can run:
  ```tcl
  launch jamesbrown.pak coco2
  launch /coco3-basic.pak startup.bas=HSCREEN2.BAS
  ```
- Relative paths (no leading `/`) are resolved directly against the current working directory (`pwd`, which defaults to `/`) via `vfs_normalize_path` — there is no implicit search path.
- **Standalone Centipede 32z cold boot (numeric `boot_mode` + `/rc/modeN.tcl` kept):**
  - Holding down a key while booting the CoCo continues to select numeric `boot_mode` and run `/rc/modeN.tcl` (and `27` / `BREAK` continues to enter `TCL>`).
  - Any `/rc/modeN.tcl` script can directly invoke `launch <pak> ?argv?` — either unconditionally or as the action of an interactive Tcl `menu`:
    ```tcl
    # Example /rc/mode1.tcl: direct .pak launch
    launch /coco3-basic.pak

    # Example /rc/mode2.tcl: Tcl menu launching .pak files with argv
    set choice [menu choose "Select Pack" {
      {"CoCo 2 BASIC"        "/coco2-basic.pak"}
      {"CoCo 3 BASIC (512K)" "/coco3-basic.pak ram=512k"}
      {"JamesBrown NitrOS-9" "/jamesbrown.pak coco2"}
    }]
    if {$choice ne ""} {
      eval [concat [list launch] $choice]
    }
    ```
  - `restart <N>` (numeric `boot_mode`) remains permanently supported alongside `boot <pak> ?argv?` and `tether -pak`.

---

## 5. Special Members & `argv` Automation Features

A `.pak` (or the caller's `argv`) can customize what happens immediately after the guest OS or BASIC starts, using standard member names inside the `.pak` that `argv` can override:

### 5.1 Post-Boot Auto-Type (`startup.type` member or `type=...` in `argv`)
- **Use cases:** automatically running `DOS` in `coco2-nitros9-l1.pak`, running `LOAD"LOADER":RUN` in a BASIC demo pak, or running a benchmark/test command in NitrOS-9 / Hatvan / Fuzix.
- **Convention:**
  - Special `.pak` member: `startup.type` (plain text; `\r` or `\n` mapped to Enter).
  - `argv` override: `type=DOS\r`, `type_delay=2500` (ms), `type_cps=5`.
- **Mechanism:**
  - Add a Tcl command `autotype [-delay MS] [-cps N] <text>` (and `autotype -file <vfs-path>`).
  - On **CoCo BASIC** targets (`gerbil_sam64k`, `gerbil_gime`, `hamster_coco2`): queues into the existing `keyboard_injector` (`firmware/lib/core/keyboard_injector.h`) with a `start_delay_ms` countdown checked by `keyboard_injector::tick()` once Core 1 is running.
  - On **serial-console OS** targets (NitrOS-9, Hatvan, Fuzix, Turbo9OS): feeds characters into `term_input` after `start_delay_ms` (or optionally after matching a prompt substring like `OS9:` / `$ ` on `fg2bg_chars` / `tether`).

### 5.2 OS-9 `startup` File Injection (`startup` member or `startup=...` in `argv`)
- **Use cases:** shipping a shared base OS-9 disk image inside a `.pak` while customizing the boot commands (`echo`, `fnconfig`, `setime`, launching an app or test harness) without rebuilding the `.dsk` image.
- **Convention:**
  - Special `.pak` member: `startup` (plain text, LF converted to OS-9 CR `$0D`).
  - `argv` override: `startup=/pc/my-startup` (path) or `startup_cmd=free;mfree`.
- **Mechanism:**
  - Because `tether` already manages the writable session copy/overlay of `drive0` (§2.1), `tether` writes/replaces the root `/startup` file inside the RBF disk image before `bye` launches Core 1 (using a small Go RBF file-writer in `host/internal/rbf` — or invoking `os9 copy -r -l` when available — keeping the `.pak` immutable).
  - When a `.pak` is booted standalone from `/lfs/paks/` without `tether`, `run.tcl` can fall back to `autotype` or read an already-baked `startup` on the disk.

### 5.3 Initial `.BAS` Program Injection (`startup.bas` member or `bas=...` in `argv`)
- **Use cases:** distributing single-program CoCo 2 / CoCo 3 BASIC `.pak`s (`pmode4-demo.pak`, `hscreen2-demo.pak`, a user's game) where the user just runs `tether -pak pmode4-demo.pak` and the program loads (and optionally `RUN`s) immediately!
- **Convention:**
  - Special `.pak` member: `startup.bas` (ASCII or tokenized `.BAS`).
  - `argv` override: `bas=/pc/myprog.bas` (or a filename already on `drive0`), plus `autorun=1` (default `1` for `startup.bas`, `0` to stop at `OK` ready to `LIST`/`EDIT`).
- **Two implementation paths (both leverage existing code):**
  1. **Direct RAM load via `tether` (`bas_token.go` + `load_command.go`):** Once BASIC reaches its `OK` prompt, `tether` tokenizes `startup.bas` using the existing `host/cmd/tether/bas_token.go`, pokes the tokenized bytes into BASIC program RAM (`TXTTAB` at `$0019..$001A`, updating `VARTAB`/`ARYTAB`/`ARYEND` at `$001B..$0020`, just like `~load`), and if `autorun=1` sends `RUN\r` via `keyboard_injector`. Works even with **no floppy disk** attached!
  2. **DECB disk injection + `autotype`:** Stage `startup.bas` as `STARTUP.BAS` onto the session copy of `drive0` (via `decb copy -0 -a` or a Go DECB writer) and `autotype "RUN\"STARTUP\"\r"`. Works identically across Color BASIC, Extended Color BASIC, Disk BASIC 1.1, and CoCo 3 Super Extended BASIC 2.1 (including large programs that interact with `PCLEAR`/`HBUFF`).
- **Recommendation:** Support path (1) (`bas_token.go` + RAM poke) when no floppy is mounted or for instant zero-disk `.pak`s, and path (2) when a floppy `drive0` is present (or allow `run.tcl` / `manifest.txt` to choose).

### 5.4 Host Disk Overrides (`drive0=`..`drive3=`, `vhd0=`..`vhd1=`, `dw0=`..`dw3=`)
- **Use cases:** launching any `.pak` with an external application's disk image (e.g., `./tether.sh coco2-basic.pak drive0=/path/to/game.dsk`, or `./tether.sh coco3-hdbdos-sdc.pak vhd0=/path/to/my.vhd`).
- **Syntax:** positional `argv` tokens `drive0=<path>`..`drive3=<path>` (short aliases `d0=`..`d3=`), `vhd0=<path>`, `vhd1=<path>`, `dw0=<path>`..`dw3=<path>`, or matching CLI flags `-drive0`, `-drive1`, `-drive2`, `-drive3`, `-vhd0`, `-vhd1`, `-dw0`..`-dw3`.
- **Mechanism:** `tether` validates the host file, maps it at `/pak/override/<key>`, and forwards a compact `<key>=/pak/override/<key>` token to `launch_cmd`. Firmware strips the token from `$argv` and applies it over `Config(<key>)` / `g_config.<key>` inside `bye`, so every `.pak` supports drive overrides automatically without per-pak `run.tcl` boilerplate (see §8 for full VFS resolution details).

### 5.5 Default Handling in `boot`
To keep individual `run.tcl` files tiny, a shared helper (or built-in `boot` post-hook) can automatically apply `startup.type`, `startup`, and `startup.bas` whenever those members exist in `$pak_dir` (unless `run.tcl` overrides them or `argv` passes `nostartup=1`).

---

## 6. Summary of Required Changes (Phased Implementation)

| Phase | Scope | Key Files |
|---|---|---|
| **1. Firmware foundations** | Widen `Config` path buffers (`64 → 128`); teach `floppy.h` to honor `Config(drive0..3)` (fallback `/pc/f0..f3`); add `BootRequest` (`boot_req.h`), `boot-pak` PicoRPC, and `boot <pak> ?argv?` Tcl command setting `pak_filepath`, `pak_dir`, `argv`, `argc`, `board`. | `firmware/lib/core/{config.h,boot_req.h}`, `firmware/lib/devices/floppy.h`, `firmware/lib/tcl/{pico_rpc.h,tcl_commands.h}`, `firmware/products/{tfr911h/repl.h,centipede32z/gspoon.h}` |
| **2. Tether `-pak` & `/pak` mount** | Add `-pak <file-or-dir>` flag (`-- argv...`), read `manifest.txt` for board/tether defaults, mount `.pak` at `/pak` without copying, manage per-session writable disk overlays, and send `boot-pak` PicoRPC. | `host/cmd/tether/{tconsole.go,pcfs.go,pico_rpc.go,pak.go}` |
| **3. Automation hooks** | Add `autotype` Tcl command (`keyboard_injector` delay + `term_input` injection); add `startup` (OS-9 RBF injection) and `startup.bas` (`bas_token.go` RAM poke / DECB staging + `autorun`). | `firmware/lib/core/keyboard_injector.h`, `host/cmd/tether/{pak.go,bas_token.go,load_command.go}` |
| **4. Pack & migrate `run-*.sh`** | Add `scripts/make-paks.sh` (`zip -0`) producing `.pak` bundles for all 15 configurations; convert `run-*.sh` to thin wrappers around `tether -pak ...`; update systests & `make release`; keep numeric `boot_mode` + `/rc/modeN.tcl` (with `boot <pak> ?argv?` / `menu` support). | `scripts/make-paks.sh`, `run-*.sh`, `rc/mode*.tcl`, `tests/systests/` |

---

## 7. Accepted Decisions (2026-11-27)

1. **Writable disks inside `.pak`:** Keep `.pak` files strictly immutable for the first pass, with a `tether`-managed writable copy for `rw` drives.
2. **Metadata file:** Use a single `manifest.txt` carrying both human metadata (`name`, `version`, `description`) and host `tether` defaults (`boards`, `pass_ctrl_c`, `os9_level`, `coco3_display`).
3. **Standalone `/rc/modeN.tcl`:** Do **not** replace `/rc/modeN.tcl` — booting the CoCo while holding down a key continues to use `/rc/modeN.tcl`.
4. **Numeric `boot_mode`:** Keep numeric `boot_mode` permanently, and allow `/rc/modeN.tcl` scripts (including interactive Tcl `menu` selections) to launch `.pak` files with `argv` via `boot <pak> ?argv?`.

---

## 8. `/pak` and `/pak/override/` VFS Resolution

### 8.1 Pico VFS Mount (`/pak` → `@pak` RPC Namespace)
- At the VFS root in `firmware/lib/fs/vfs.h`, `LittleFsNode::lookup()` intercepts three virtual top-level directories:
  - `/lfs` → onboard RP2350 LittleFS flash
  - `/pc` → `TetherFsNode("")` (served from `-pc=<dir>` on the host)
  - `/pak` → `TetherFsNode("@pak")` (served from the mounted `.pak` in `tether`)
- Looking up children under `/pak` builds an RPC path prefixed with `@pak/`, e.g.:
  - `/pak/coco2-basic.pak` → `@pak/coco2-basic.pak`
  - `/pak/rw/coco2_basic.dsk` → `@pak/rw/coco2_basic.dsk`
  - `/pak/override/drive0` → `@pak/override/drive0`
- For a `.pak` stored-ZIP file (`@pak/coco2-basic.pak/run.tcl`), the Pico's `ZipNode` layer in `vfs.h` opens `@pak/coco2-basic.pak` as a single read-only file over RPC and parses its stored ZIP directory on the Pico (no host unzipping needed).

### 8.2 Host `tether` Routing (`@pak` → `handlePakRpcReq` → `pakResolve`)
- When a VFS RPC (`stat`, `open`, `dir_open`, `mkdir`, `remove`) arrives in `host/cmd/tether/rpc.go`, `isPakRpcPath(req.Path)` matches `@pak` or `@pak/...` and dispatches to `handlePakRpcReq()` in `host/cmd/tether/pak.go`.
- `pakResolve()` strips `@pak`, rejects `\x00` and `\`, normalizes with `path.Clean("/" + sub)` (preventing `..` escape), and dispatches into four cases:

| VFS Path | Host Target | Access | Security / Symlink Rule |
|---|---|---|---|
| `/pak` | Synthetic root dir (`isRoot = true`) | Read-only | Lists `<BaseName>` (and `rw/` if active) |
| `/pak/override/<key>` | `activePak.OverrideFiles[key]` (`drive0..3`, `vhd0..1`) | Read-write* | Exact key lookup only (no subpaths, no traversal); maps only to paths explicitly passed by the user on the PC CLI (`drive0=...` / `-drive0=...`) |
| `/pak/rw/<file>` | `activePak.RwDir/<file>` (temp dir or `-pak-state/<pak>/`) | Read-write | Walked component-by-component with `os.Lstat`; rejects symlinks and irregular files |
| `/pak/<BaseName>[/...]` | `activePak.HostPath` (`.pak` ZIP or unpacked dir) | Strictly read-only | `handlePakRpcReq` rejects any write/create/truncate open flag; `os.Lstat` rejects symlinks in unpacked dirs |

*\*For `/pak/override/<key>`, `pakResolve` returns `readOnly = false`, so `tether` attempts `O_RDWR` first; if the host file lacks write permission, `open` returns an error and the Pico driver (`floppy.h`, `emudsk.h`, `cocosdc.h`) automatically falls back to `LFS_O_RDONLY`.*

### 8.3 Why `/pak/override/` Works This Way
1. **No arbitrary host-filesystem access from the Pico:** The Pico can only open the fixed slot names (`drive0..3`, `vhd0..1`) that the PC user explicitly bound on the command line via `ApplyDriveOverrides()`; unconfigured slots return `ENOENT`.
2. **Fits the Pico's 256-byte `BootRequest` argv buffer:** Instead of sending arbitrarily long host paths over `boot-pak` PicoRPC, `tether` registers `OverrideFiles["drive0"] = absHostPath` locally and sends only the 26-byte token `drive0=/pak/override/drive0`.
3. **Zero per-`.pak` boilerplate:** `launch_cmd()` in `firmware/lib/tcl/tcl_commands.h` captures those tokens before `run.tcl` runs, and `sync_tcl_config_paths()` applies them over `Config(drive0..3)` / `Config(vhd0..1)` at `bye`, so every `.pak` honors overrides without modifying its `run.tcl`.
