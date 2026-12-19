# Implementation Plan: HDBDOS (Becker DriveWire & CoCoSDC) on `tfr911h` and CoCo 2 / Centipede 32z

Goal: Add clean firmware, host (`tether`/`foggynet`), `.pak`, and systest support so **both** `tfr911h` and CoCo 2 + `centipede32z` can run all four HDBDOS configurations:

1. **`coco2-hdbdos-becker.pak`** — `hdbdw3bckt.rom` (CoCo 2: 2 floppies + DriveWire over Becker)
2. **`coco3-hdbdos-becker.pak`** — `hdbdw3bc3t.rom` (emulating CoCo 3: 2 floppies + DriveWire over Becker)
3. **`coco2-hdbdos-sdc.pak`** — `hdbsdc.rom` (CoCo 2: CoCoSDC virtual hard disks + WD1773 floppies)
4. **`coco3-hdbdos-sdc.pak`** — `hdbsdc.rom` (emulating CoCo 3: CoCoSDC virtual hard disks + WD1773 floppies)

See [hdbdos-issues.md](hdbdos-issues.md) for the underlying hardware, ROM, and timing analysis.

---

## Phase 1: Selectable 8 KB Disk ROM (`Config(disk_rom)`)

Both Becker HDBDOS and CoCoSDC HDBDOS are 8,192-byte `$C000–$DFFF` cartridge ROMs, the exact same size as Radio Shack `disk11.rom`. Rather than compiling extra ROMs into RP2350 flash, load them from VFS (`/pak/...` or `/pc/...`).

### Firmware changes
1. **`firmware/lib/core/config.h`**:
   - Add `char disk_rom[128];` to `struct Config` and clear it in `SetAll()`.
2. **`firmware/lib/tcl/menu.h`**, **`firmware/products/tfr911h/ports_cmd.h`**, **`firmware/products/centipede32z/ports_cmd.h`**:
   - Wire `Config(disk_rom)` in `menu store`, `menu fetch`, and `sync_config_from_tcl()`.
3. **`firmware/lib/devices/disk11_rom.h`** (or a small helper `LoadDiskRom8K(byte* dst, Coro* coro)`):
   - If `g_config.disk_rom[0] == '\0'`, `memcpy(dst, kDisk11RomFlash, 8192)`.
   - Otherwise, open `g_config.disk_rom` via `vfs_file_open(..., LFS_O_RDONLY)` and read 8,192 bytes into `dst` (zero/0xFF-pad if shorter; fall back to `kDisk11RomFlash` and log a warning if open fails).
4. **Hook into all 4 `rsbasic` setups**:
   - `firmware/engines/coco2_tfr911h.h`:
     - `setup_coco2_basic()` → load into `&ram[kCoco2RomSramBase + 0x4000u]`
     - `setup_coco3_basic()` → load into `sram_disk11_rom`, then copy to MMU block `$3E` (already done on line 207)
   - `firmware/products/centipede32z/centipede_targets.h`:
     - `setup_centipede_rsbasic_coco2()` → load into `sram_disk11_rom`
     - `setup_centipede_rsbasic_coco3()` → load into `sram_disk11_rom`, then copy to MMU block `$3E` (already done on line 316)

**Verification:** Existing `coco2-basic.pak` and `coco3-basic.pak` remain unchanged (`disk_rom` empty → `kDisk11RomFlash`), and setting `Config(disk_rom)` to an HDBDOS ROM boots with the HDBDOS sign-on banner on all 4 board/machine combinations.

---

## Phase 2: FoggyNet Pre-Mounted DriveWire Disks (`tether` + `foggynet`)

HDBDOS Becker (`hdbdw3bckt.rom` / `hdbdw3bc3t.rom`) talks DriveWire over Becker `$FF41–$FF42`.
- On **Centipede 32z + 41D FujiNet hat**, a physical FujiNet serves DriveWire disks mounted in its slots.
- On **TFR/911H** (and Centipede 32z when using USB FoggyNet), `host/internal/foggynet/` already implements `OP_READEX` (`0xD2`), `OP_REREADEX` (`0xF2`), and `OP_WRITE` (`0x57`), **but starts with all 4 device slots empty**.

### Host changes
1. **`host/internal/foggynet/server.go` & `host/internal/foggynet/fuji.go`**:
   - Add `InitialDisks [maxDeviceSlots]string` to `foggynet.Options`.
   - In `NewServer()` (after `loadOrInitConfig()`), for each non-empty `opts.InitialDisks[slot]`, open that host file read/write (falling back to read-only if needed) and attach it directly to `s.disks[slot]` (with `mounted = true`, `file`, `rw`) so DriveWire `OP_READEX` / `OP_WRITE` works immediately on cold boot without requiring FujiNet CLI commands.
   - Add a unit test in `host/internal/foggynet/foggynet_test.go` verifying `InitialDisks[0]` serves `OP_READEX` and `OP_WRITE` right after `NewServer()`.
2. **`host/cmd/tether/pak.go` & `host/cmd/tether/tconsole.go`**:
   - Add optional manifest keys `foggynet_drive0`..`foggynet_drive3` (resolved against `activePak.RwDir` first if listed in `rw = ...`, else `activePak.Dir`, matching `which-file` semantics).
   - Add optional CLI flags `-dw0`..`-dw3` (override manifest values if passed explicitly).
   - Pass resolved paths into `foggynet.Options.InitialDisks` when starting the FoggyNet server.
   - Note: keep `with becker` working on `rsbasic` for both `tfr911h` and `coco2`/`coco3` (`ports.tsv` already places `becker` at `$FF41–$FF42` in map `e1` with zero collision against floppy `$FF40` and `$FF48–$FF4B`). Verify `becker::Pump()` runs in the Core 0 background loop for `hamster_coco2`, `hamster_coco3`, `gerbil_sam64k`, and `gerbil_gime` whenever `becker::active` is true!

**Verification:** `go test ./...` passes; booting `hdbdw3bckt.rom` with `foggynet = true` and `foggynet_drive0 = hdb_dw0.dsk` reads DriveWire drive 0 immediately on cold boot (no 2-second timeout), `DIR 0` lists DriveWire slice 0, and after `DRIVE OFF 1`, `DIR 0`/`DIR 1` list VFS floppies while `DIR 2`/`DIR 3` list DriveWire slices 2 & 3.

---

## Phase 3: CoCoSDC Tier 1 (+ 8-bit `TFM`) Hardware Emulation (`cocosdc.h`)

Implement CoCoSDC Command Mode alongside our WD1773 floppy emulation inside the exact same `$FF40` + `$FF48–$FF4B` window.

### Firmware changes
1. **New header `firmware/lib/devices/cocosdc.h`**:
   - **Backing images:** Uses existing `g_config.vhd0` (SDC drive 0) and `g_config.vhd1` (SDC drive 1).
     - Keeps `Config(drive0..drive3)` completely separate for WD1773 floppies, so `DRIVE OFF 1` under `hdbsdc.rom` can simultaneously use `drive0`/`drive1` as floppies AND `vhd0`/`vhd1` as CoCoSDC virtual hard disks!
     - Opens images lazily via Core 0 VFS (`LFS_O_RDWR`, fallback `LFS_O_RDONLY` with write-protect status bit).
     - Closes and resets state cleanly in `set_cocosdc_names()` (called alongside `set_floppy_names()`).
   - **Shared `$FF40` / `$FF48–$FF4B` dispatch (integrated into `floppy.h`):**
     - `volatile bool sdc_cmd_mode = false;`
     - On write `$FF40`:
       - If `dbus == 0x43`: enter SDC mode (`sdc_cmd_mode = true`), **snapshot `floppy_track`, `floppy_sector`, `floppy_data` into `sdc_preg[0..2]`** (critical for `hdbsdc.rom`'s `sdc.asm`, which writes LSN bytes to `$FF49–$FF4B` *before* writing `$43` to `$FF40`!), clear `sdc_in_read`/`sdc_in_write`, set `sdc_status = 0x00` (not busy).
       - Else: exit SDC mode (`sdc_cmd_mode = false`) and run normal floppy latch write.
     - While `sdc_cmd_mode == true`, `ReadScsFloppy` / `WriteScsFloppy` delegate `$FF48–$FF4B` to `CocoSdc::ReadReg` / `CocoSdc::WriteReg` (all `FORCE_INLINE` + `IN_RAM`):
       - `$FF48` (R): return `sdc_status.load(memory_order_acquire)`.
       - `$FF48` (W): latch `sdc_cmd = dbus`, snapshot `sdc_preg[0..2]`, clear `sdc_data_idx = 0`, `sdc_8bit = (dbus & 0x04) != 0`:
         - Read LSN (`0x80..0x87`) or Query/Ext Read (`0xC0..0xC1`): set `sdc_status = 0x01` (BUSY), `sdc_in_read = true`, `sdc_in_write = false`, push `FG2BG_SDC_CMD`.
         - Write LSN (`0xA0..0xA7`): set `sdc_status = 0x03` (BUSY | READY), `sdc_in_write = true`, `sdc_in_read = false` (Core 1 receives 256 bytes first, then pushes `FG2BG_SDC_WRITE`).
       - `$FF49` (R/W): read/write `sdc_preg[0]` (and keep `floppy_track` synced when idle).
       - `$FF4A` (R/W):
         - When `sdc_in_read && !sdc_8bit`: return `sdc_buf[sdc_data_idx++]` (even byte).
         - When `sdc_in_write && !sdc_8bit`: `sdc_buf[sdc_data_idx++] = dbus` (even byte).
         - Otherwise: read/write `sdc_preg[1]` (and keep `floppy_sector` synced).
       - `$FF4B` (R/W):
         - When `sdc_in_read`: return `sdc_buf[sdc_data_idx++]` (odd byte in 16-bit mode, or every byte in 8-bit `TFM` mode). When `sdc_data_idx >= 256`, set `sdc_in_read = false` and `sdc_status = 0x00`.
         - When `sdc_in_write`: `sdc_buf[sdc_data_idx++] = dbus`. When `sdc_data_idx >= 256`, set `sdc_in_write = false`, `sdc_status = 0x01` (BUSY), snapshot into write buffer, and push `FG2BG_SDC_WRITE`.
         - Otherwise: read/write `sdc_preg[2]` (and keep `floppy_data` synced).
   - **Core 0 background handlers (`BackgroundSdcCmd` / `BackgroundSdcWrite`):**
     - `FG2BG_SDC_CMD`:
       - **`$C0`/`$C1` with `sdc_preg[0] == 'Q'` (`0x51`) — Query Size:** open `vhd[cmd & 1]`, seek to end, compute `sectors = file_size / 256`, store 24-bit big-endian count into `sdc_preg[0..2]` **and** mirror into `floppy_track`/`floppy_sector`/`floppy_data` (so both `hdbdos.asm` and `CommSDC.asm` callers read the right bytes regardless of `clr $FF40` order). Store `sdc_status = 0x00` (release), or `0x80` if no image mounted.
       - **`$80..$87` — Read Logical Sector:** open `vhd[cmd & 1]`, compute 24-bit `lsn` from `sdc_preg[0..2]` (applying bit 1 single-sided remap if set on a DS floppy image), check bounds, `vfs_file_seek` + `vfs_file_read` 256 bytes into `sdc_buf`, reset `sdc_data_idx = 0`, store `sdc_status = 0x03` (`BUSY | READY`, release). On out-of-range/unmounted, store `0x80 | 0x10` (`FAILED | INVALID`).
     - `FG2BG_SDC_WRITE`:
       - **`$A0..$A7` — Write Logical Sector:** open `vhd[cmd & 1]`, fail with `0x80 | 0x40` (`FAILED | WRITE_PROTECT`) if read-only, check bounds, `vfs_file_seek` + `vfs_file_write` 256 bytes, store `sdc_status = 0x00` (release) on success or `0x80 | 0x10` on error.
2. **Wire `FG2BG_SDC_CMD` & `FG2BG_SDC_WRITE` into both boards:**
   - `firmware/products/tfr911h/main.cpp` + `firmware/products/tfr911h/drain.h`
   - `firmware/products/centipede32z/main.cpp`
   - Enable CoCoSDC alongside floppy whenever `g_config.vhd0[0] || g_config.vhd1[0]` (or always active in `DoFloppy` when `$FF40 == $43`, since real WD1773 software never writes `$43`—both drive 0 and drive 1 selected simultaneously with density bit set and motor off!).
3. **Future Phase 3b (Optional Follow-Up, not needed for the 4 HDBDOS paks):**
   - Add Tier 2 extended commands (`M:`, `N:`, `I`, `D:`, `C`, `L:`, `>`, `K:`, `X:`, `$90`/`$91` streaming) to run Darren Atkinson's `SDC-DOS` and `SDCX` utilities, and enable CoCoSDC on `nitros9l2` for `coco3` to boot stock `68SDC.VHD`/`63SDC.VHD` without `EmuDsk`.

### Note on SRAM Budget (`centipede32z`)
`cocosdc.h` needs only one 256-byte read buffer + one 256-byte write buffer (~512 bytes total in SRAM), or can even reuse `floppy_buf` and `floppy_write_bufs[0]` since WD1773 mode and SDC Command Mode are mutually exclusive! Zero meaningful SRAM overhead.

---

## Phase 4: Build & Package the Four `.pak` Files

### ROM Sourcing
- Import/copy the three 8 KB ROM binaries (`hdbdw3bckt.rom`, `hdbdw3bc3t.rom`, `hdbsdc.rom`) from `../../toolshed/hdbdos/` (or locate them in `scripts/make-paks.sh` via `find_first` from `$V5_ROOT/images/hdbdos/` and `$SHELF/toolshed/hdbdos/`, just like NitrOS-9 images; optionally commit or stage built ROMs so builds stay self-contained without depending on `../v4/`).

### Disk Images for Each `.pak`
- **Multi-volume HDBDOS disk image (`hdb_multi.dsk`, 4 × 161,280 B = 645,120 B, or 8 × 161,280 B = 1,290,240 B):**
  - Created cleanly in `scripts/make-paks.sh` using `decb dskini` + `decb copy` (from ToolShed `decb`, or pure Python/shell concatenation of 4 formatted 35-track RS-DOS `.dsk` volumes!):
    - Volume 0 (HDBDOS Drive 0): contains `HELLO.BAS` / `INFO.BAS` (prints drive number & environment) + `README.TXT`
    - Volume 1 (HDBDOS Drive 1): contains `VOL1.BAS`
    - Volume 2 (HDBDOS Drive 2): contains `VOL2.BAS` (immediately visible as `DIR 2` after `DRIVE OFF 1`!)
    - Volume 3 (HDBDOS Drive 3): contains `VOL3.BAS` (immediately visible as `DIR 3` after `DRIVE OFF 1`!)
- **Two emulated floppy images (`floppy0.dsk`, `floppy1.dsk`, 161,280 B each):**
  - Formatted 35-track RS-DOS disks with distinct marker files (`FLOPPY0.BAS` on drive 0, `FLOPPY1.BAS` on drive 1) so `DRIVE OFF 1` clearly demonstrates drives 0 & 1 on floppy vs drives 2 & 3 on DriveWire / CoCoSDC!

### The Four New `.pak` Directories under `paks/`

| # | Pak Name | Disk ROM | Boards | Host / Engine | Drive Layout | Extra `argv` Options |
|---|---|---|---|---|---|---|
| 1 | **`coco2-hdbdos-becker`** | `hdbdw3bckt.rom` | `tfr911h`, `centipede32z` | `on $host run rsbasic for coco2 with e1 with becker [over usb] with info with rtc` | DW `#0` = `hdb_dw0.dsk` (FoggyNet or FujiNet hat); Floppy 0/1 = `floppy0.dsk`, `floppy1.dsk` | `hat` (use physical FujiNet hat UART on Centipede 32z instead of USB FoggyNet) |
| 2 | **`coco3-hdbdos-becker`** | `hdbdw3bc3t.rom` | `tfr911h`, `centipede32z` | `on $host run rsbasic for coco3 with e1 with becker [over usb] with info with rtc` | DW `#0` = `hdb_dw0.dsk`; Floppy 0/1 = `floppy0.dsk`, `floppy1.dsk` | `hat`, `coco2`/`coco3`, `128k`/`256k`/`512k`/`2m` |
| 3 | **`coco2-hdbdos-sdc`** | `hdbsdc.rom` | `tfr911h`, `centipede32z` | `on $host run rsbasic for coco2 with e1 with info with rtc` | CoCoSDC `vhd0` = `hdb_sdc0.vhd`, `vhd1` = `hdb_sdc1.vhd`; Floppy 0/1 = `floppy0.dsk`, `floppy1.dsk` | — |
| 4 | **`coco3-hdbdos-sdc`** | `hdbsdc.rom` | `tfr911h`, `centipede32z` | `on $host run rsbasic for coco3 with e1 with info with rtc` | CoCoSDC `vhd0` = `hdb_sdc0.vhd`, `vhd1` = `hdb_sdc1.vhd`; Floppy 0/1 = `floppy0.dsk`, `floppy1.dsk` | `coco2`/`coco3`, `128k`/`256k`/`512k`/`2m` |

Each `paks/<name>/` directory will contain:
- `manifest.txt` (`name`, `version`, `description`, `boards = tfr911h, centipede32z`, `rw = ...`, and for the Becker paks `foggynet = true` + `foggynet_drive0 = hdb_dw0.dsk`)
- `run.tcl` (sets `Config(disk_rom)`, `Config(drive0)`, `Config(drive1)`, and `Config(vhd0)`/`Config(vhd1)` for SDC paks)
- `README.md` (clear quick-start instructions covering `DIR 0`, `DRIVE OFF 1`, `DIR 0`/`DIR 1` floppies vs `DIR 2`/`DIR 3` HDB volumes, `DRIVE ON`, `DRIVE #1`, `SAVE`/`LOAD` persistence, and `hat` option on Centipede 32z)

Update `scripts/make-paks.sh` to assemble all four `.pak` archives into `build/paks/`.

---

## Phase 5: Automated & Live Hardware Verification

1. **Unit & Host Tests (`make test` / `go test ./...` / `make check-sh`):**
   - `foggynet` unit test for `InitialDisks` + `OP_READEX` / `OP_WRITE` across multiple 630-sector HDBDOS slices.
   - C++ host-side unit test for `CocoSdc` state machine (testing both `sdc.asm` pre-latch LSN ordering and `CommSDC.asm` post-latch LSN ordering, `'Q'` size query, 16-bit `$FF4A/$FF4B` read/write, 8-bit `$FF4B` `TFM` read/write, and return to WD1773 floppy mode on `$FF40 = 0`).
   - `make check-sh` to verify POSIX `sh` compliance of `scripts/make-paks.sh`.
2. **Firmware Build & Flash:**
   - Build both `tfr911h` and `centipede32z` UF2s (`make firmware`), confirm `centipede32z` SRAM usage stays comfortably within limits.
   - Flash both attached boards (`tfr911h` and `centipede32z`).
3. **Live Pak System Tests (`tests/systests/paks_test.py` & `make systest-paks`):**
   - Add automated test cases for all 4 new paks across **both** `tfr911h` and `centipede32z`:
     1. Boot and verify HDBDOS sign-on banner (`HDB-DOS 1.5 BECKER COCO 2/3` or `HDB-DOS 1.5 CoCoSDC`) and `OK` prompt.
     2. `DIR 0` — verify Volume 0 files from DriveWire / CoCoSDC (`HELLO   BAS`).
     3. `DRIVE OFF 1` → `DIR 0` (`FLOPPY0 BAS`), `DIR 1` (`FLOPPY1 BAS`), `DIR 2` (`VOL2    BAS`), `DIR 3` (`VOL3    BAS`) — proves 2 floppies + 2 HDB volumes simultaneously!
     4. Write test (`SAVE "TEST"` on drive 0 and drive 2, then `DIR` / `LOAD`) — proves read-write persistence on both floppy and DriveWire/CoCoSDC backends.
     5. For CoCoSDC paks: `DRIVE #1` + `DIR 0` — proves switching between `vhd0` and `vhd1`.
     6. For Becker paks on Centipede 32z with 41D FujiNet hat: optional test with `hat` argument against the physical FujiNet.

---

## Recommended Implementation Order

1. **Phase 1 (`Config(disk_rom)`) + Phase 2 (FoggyNet `InitialDisks`)** → immediately unlocks paks **#1** (`coco2-hdbdos-becker`) and **#2** (`coco3-hdbdos-becker`) on both boards!
2. **Phase 3 (`cocosdc.h` Tier 1 + 8-bit `TFM`)** → unlocks paks **#3** (`coco2-hdbdos-sdc`) and **#4** (`coco3-hdbdos-sdc`) on both boards!
3. **Phase 4 (`paks/` + `make-paks.sh`) + Phase 5 (unit tests + `systest-paks`)** → verifies all 4 paks on both `tfr911h` and `centipede32z`.
