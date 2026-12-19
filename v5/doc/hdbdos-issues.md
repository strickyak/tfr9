# HDBDOS & CoCoSDC Investigation Notes (`tfr911h` and CoCo 2 + Centipede 32z)

This document captures research from `../../toolshed/hdbdos/` (`hdbdos.asm`, `Makefile`, `sdc.asm`, `dwread.asm`, `dwwrite.asm`) and `/home/strick/doc/CoCo SDC User Guide.pdf`, mapped onto our v5 firmware (`tfr911h` and `centipede32z`) and `tether` (`foggynet`).

---

## 1. Which HDBDOS Build Works Best with Our Floppy Emulation?

Every HDBDOS build in `toolshed/hdbdos/hdbdos.asm` keeps Radio Shack Disk Extended Color BASIC 1.1's original WD1773 floppy `DSKCON` code (`$FF40` + `$FF48–$FF4B`) intact for drives `< HDFLAG`, and routes drives `>= HDFLAG` to a single compiled-in "hard disk" backend (DriveWire, CoCoSDC, IDE, or SCSI). There is no separate floppy-only build in `toolshed/hdbdos/Makefile`.

For our existing hardware/emulation (WD1773 floppy + Becker port), the best DriveWire builds are:

| Target | Best ROM | Build Flags | Why |
|---|---|---|---|
| CoCo 2 | `hdbdw3bckt.rom` | `-DDW -DLevel=1 -DBECKERTO` | Becker `$FF41/$FF42` + 2-second Vsync timeout |
| CoCo 3 | `hdbdw3bc3t.rom` | `-DDW -DLevel=2 -DBECKERTO` | Same + runtime CoCo 3 speed-poke (`$FFD9` when `$FFFC == $FE`) |

### Why `-DBECKERTO` (`bckt` / `bc3t`) instead of `-DBECKER` (`bck` / `bc3`)?

1. **Zero I/O collision with our floppy controller:**
   - Our WD1773 floppy uses `$FF40` (latch) and `$FF48–$FF4B` (FDC registers).
   - Becker uses `$FF41` (status, bit 1 = `0x02` RX ready) and `$FF42` (data).
   - In `firmware/engines/ports.tsv`, `firmware/engines/coco2_tfr911h.h`, and `firmware/engines/gerbil_guts.h` (`IoIsDriven()` checked before `g_floppy_enabled`), `$FF41–$FF42` and `$FF40`/`$FF48–$FF4B` coexist without conflict on both `tfr911h` and `centipede32z`.
2. **Cold-boot `AUTOEXEC.BAS` probe hangs without a timeout:**
   - On cold boot, HDBDOS clears `HDFLAG = 0` and immediately reads Drive 0, Track 0, Sector 1 to check for `AUTOEXEC.BAS` (`hdbdos.asm` lines 4029–4037), unless `SHIFT` is held.
   - Because `HDFLAG == 0`, that probe goes to DriveWire over Becker.
   - Plain `hdbdw3bck.rom` / `hdbdw3bc3.rom` (`dwread.asm` lines 167–184) have **no timeout** and spin forever on `$FF41` if no DriveWire server (FujiNet hat or FoggyNet) answers.
   - `hdbdw3bckt.rom` / `hdbdw3bc3t.rom` (`dwread.asm` lines 205–256) hook the 60 Hz PIA0 Vsync IRQ (`$010D` / `$FF03` bit 7) for a 2-second timeout—which works on both CoCo 2 + Centipede 32z and TFR/911H—so if DriveWire is absent it cleanly drops to the `OK` prompt.
3. **CoCo 2 motherboard `$FFD9` speed-poke snag in `hdbdw3bc3t.rom`:**
   - In `hdbdos.asm` (`SENDY`, lines 4215–4221), `-DLevel=2` checks `lda >$FFFC; cmpa #$FE` and executes `leax 3,x` (`$FFD6 + 3 = $FFD9`) to poke SAM R1=1 (1.79 MHz). On Centipede 32z inside a real CoCo 2 motherboard, writing `$FFD9` overclocks the CoCo 2 SAM and breaks VDG/DRAM refresh.
   - Patching `leax 3,x` (`30 03`) → `leax 2,x` (`30 02`, writing `$FFD8` = 0.895 MHz) in `scripts/make-paks.sh` (just like our NitrOS-9 Track 34 `REL` patch) makes `coco3-hdbdos-becker.pak` rock-solid on a real CoCo 2 while remaining harmless on TFR/911H.

### Disk ROM Loading Limitation Today

Currently `kDisk11RomFlash` (8 KB) is compiled into flash and unconditionally copied into the `$C000–$DFFF` ROM buffer by:
- `firmware/engines/coco2_tfr911h.h` (`setup_coco2_basic`, `setup_coco3_basic`)
- `firmware/products/centipede32z/centipede_targets.h` (`setup_centipede_rsbasic_coco2`, `setup_centipede_rsbasic_coco3`)

To run HDBDOS ROMs (each is also exactly 8,192 bytes) without bloating Pico flash, firmware should support an optional VFS path `Config(disk_rom)` that overrides `kDisk11RomFlash` when set.

---

## 2. Two Floppy Drives + Two DriveWire Drives

This is **not** a special HDBDOS build; it is built into every HDBDOS ROM via `DRIVE OFF n` (`hdbdos.asm` lines 4785–4800):

| Command | `HDFLAG` | Floppy Drives (WD1773) | HDB / DriveWire / SDC Drives |
|---|---:|---|---|
| `DRIVE ON` | `0` | none | `0..MAXDRV` |
| `DRIVE OFF 0` | `1` | `0` | `1..MAXDRV` |
| **`DRIVE OFF 1`** | **`2`** | **`0, 1`** | **`2..MAXDRV`** |
| `DRIVE OFF 2` | `3` | `0, 1, 2` | `3..MAXDRV` |
| `DRIVE OFF` or `DRIVE OFF 3` | `4` | `0, 1, 2, 3` | `4..MAXDRV` |

### How DriveWire Works on Our Two Boards

- Enable Becker at `$FF41–$FF42` via `with e1 with becker` (and `over usb` for FoggyNet).
- **Centipede 32z + 41D FujiNet hat:** Becker `$FF41–$FF42` speaks directly to the ESP32 FujiNet's DriveWire server (`OP_READEX` / `OP_WRITE`).
- **TFR/911H (or Centipede 32z with `becker over usb`):** Becker `$FF41–$FF42` speaks over USB COBS (`P_FOGGYNET`) to `host/internal/foggynet/`, which already implements `OP_READEX` (`0xD2`), `OP_REREADEX` (`0xF2`), and `OP_WRITE` (`0x57`).
- **Important FoggyNet gap to close:** Today `foggynet.NewServer` starts with all 4 device slots empty (`host/internal/foggynet/fuji.go:89-104`) until a FujiNet CLI mounts a disk. Under Disk BASIC / HDBDOS there is no FujiNet CLI, so `tether` + `foggynet` need initial DriveWire disk mounting (e.g., manifest/flag `foggynet_drive0` / `-dw0`) so DriveWire disk `#0` (and `#1`) is mounted at startup.

### HDBDOS Drive-Offset Math (`DSKCON2`)

In `hdbdos.asm` lines 4114–4143, drives `>= HDFLAG` are **not** mapped 1-to-1 to DriveWire virtual drive IDs; instead, logical drive `N` maps to 630-sector (161,280-byte) slice `N` (`LSN = N * 630 + track*18 + sector - 1`) inside the currently selected DriveWire disk `IDNUM` (default `0`, switched with `DRIVE #0`..`DRIVE #255`).
- Under `DRIVE OFF 1`:
  - `DIR 0`, `DIR 1` access our VFS floppy images (`Config(drive0)`, `Config(drive1)`).
  - `DIR 2`, `DIR 3` access slices 2 and 3 (LSNs `1260..1889` and `1890..2519`) of DriveWire disk `#0` (a multi-volume HDBDOS `.dsk`/`.vhd` image of at least 4 × 161,280 = 645,120 bytes).

---

## 3. CoCoSDC Hardware Interface (`CoCo SDC User Guide.pdf` & `sdc.asm`)

The CoCoSDC hardware interface breaks cleanly into three tiers:

### Tier 1 — Everything `hdbsdc.rom` (CoCoSDC HDBDOS) Actually Uses

Verified directly from `toolshed/hdbdos/sdc.asm` (137 lines) and `toolshed/hdbdos/hdbdos.asm` lines 4848–4878.
It uses **only `$FF40` and `$FF48–$FF4B`**—the exact same 5 addresses already claimed by our WD1773 floppy emulation (zero conflict with Becker `$FF41–$FF42`):

| Address | Mode | Function |
|---|---|---|
| `$FF40` (W) | Both | Control latch: `$43` enters SDC Command Mode; `$00` (or any value `!= $43`) returns to WD1773 FDC Emulation Mode |
| `$FF48` (W) | SDC | Command register: `$80`/`$81` Read LSN (drive 0/1), `$A0`/`$A1` Write LSN (drive 0/1), `$C0`/`$C1` Extended Command (drive 0/1) |
| `$FF48` (R) | SDC | Status register: bit 0 = `BUSY` (`$01`), bit 1 = `READY` (`$02`), bit 7 = `FAILED` (`$80`), plus error detail bits |
| `$FF49` (R/W) | SDC | Parameter 1 (LSN bits 23..16, or `'Q'` = `$51`) / Response byte 1 (size high byte) |
| `$FF4A` (R/W) | SDC | Parameter 2 (LSN bits 15..8) / Response byte 2 / **Data Reg A** (even byte of 16-bit `LDU ,Y` / `STU ,Y` pair) |
| `$FF4B` (R/W) | SDC | Parameter 3 (LSN bits 7..0) / Response byte 3 / **Data Reg B** (odd byte of 16-bit pair, or 8-bit `TFM` port) |

Commands issued by `hdbsdc.rom`:
1. **Query Size (`$C0`/`$C1`, `$FF49 = 'Q'`):** returns 24-bit sector count (`file_size / 256`) in `$FF49:$FF4A:$FF4B`.
2. **Read Logical Sector (`$80`/`$81`):** polls `$FF48` for `READY` (bit 1) or `FAILED` (bit 7), then reads 256 bytes via 32 × 8-byte unrolled `LDU ,Y` loops from `$FF4A/$FF4B`, then clears `$FF40`.
3. **Write Logical Sector (`$A0`/`$A1`):** polls `$FF48` for `READY` (bit 1) or `FAILED` (bit 7), writes 256 bytes via 64 × 4-byte unrolled `STU ,Y` loops to `$FF4A/$FF4B`, polls `$FF48` until `BUSY` (bit 0) clears, then clears `$FF40`.

#### Critical Ordering Subtlety Found in `sdc.asm`!

Compare `CommSDC.asm` (PDF p. 35) vs `toolshed/hdbdos/sdc.asm` (lines 48–54):
- `CommSDC.asm` writes `$43` to `$FF40` **first**, then writes `$FF49–$FF4B`.
- **`hdbsdc.rom` (`sdc.asm` `SETUP`) writes the 24-bit LSN to `$FF49–$FF4B` BEFORE writing `$43` to `$FF40`!**
- Likewise, `hdbdos.asm` (`GETMAX`) reads the `$FF49–$FF4B` Query Size response **before** `clr $FF40`, whereas Chapter 7 step 7–8 documents reading response bytes **after** `clr $FF40`.

**Design rule for our emulator:** `$FF49`, `$FF4A`, and `$FF4B` must share a single latch state between FDC mode (`floppy_track`, `floppy_sector`, `floppy_data`) and SDC parameter/response mode (or snapshot on `$FF40 = $43` entry and mirror Query responses back into `floppy_track`/`floppy_sector`/`floppy_data` on completion). That satisfies **both** `sdc.asm` and `CommSDC.asm` callers.

#### `hdbsdc.rom` Works on Both CoCo 2 and CoCo 3

Although `toolshed/hdbdos/Makefile` line 196 builds `hdbsdc.rom` with `-DLevel=2 -DSDC`, every `IFGT Level-1` check in `hdbdos.asm` is inside `IFDEF DW`. Therefore the single `hdbsdc.rom` binary works unmodified on both CoCo 2 and CoCo 3.

### Tier 2 — Full Chapter 7 Command Reference (`SDC-DOS`, `SDCX`, `SDCPLAY`, NitrOS-9 `llcocosdc`)

Still strictly within `$FF40` and `$FF48–$FF4B` (no conflict with Becker `$FF41–$FF42`):
- **LBA command flag bits (`$8x`/`$Ax`):**
  - Bit 1 (`$02`): single-sided LSN remap onto a double-sided floppy image.
  - Bit 2 (`$04`): 8-bit single-register data transfer through `$FF4B` only (used by HD6309 `TFM` in NitrOS-9 `llcocosdc`).
- **Extended SD/VFS commands (`$C0`/`$C1`, `$E0`/`$E1`):**
  - `M:<path>` (mount/eject slot 0 or 1), `N:<path>` (create & mount new DSK/SDF), `I` (`$49`, get 32-byte FAT dir entry for mounted image), `Q` (`$51`, query size), `D:<path>` / `C` (`$43`, chdir / getcwd), `L:<pattern>` / `>` (`$3E`, wildcard directory listing in 16 × 16-byte pages), `K:<path>` (mkdir), `X:<path>` (delete file or empty dir).
- **Streaming Mode (`$90`/`$91`, `$94`/`$95`, and `$D0` abort):** continuous 512-byte sector streaming (16-bit or 8-bit). Feasible via a 512-byte double buffer fed by Core 0 VFS.
- **Image formats:** raw `.DSK` / `.VHD` and `.JVC` are trivial; `.SDF` (copy-protected track-level format, Chapter 6) is only needed for copy-protected floppies under `SDC-DOS`, not for `hdbsdc.rom` or NitrOS-9.

### Tier 3 — On-Board 128 KB Flash Programming & Banking (`$FF42`, `$FF43`, Chapter 4)

- Used only by `SDC-DOS` (`RUN @bank`, `KILL MEM`, `WRITE MEM`, `COPY MEM`).
- **Hardware conflict:** `$FF42` (Flash Data) collides with **Becker Data (`$FF42`)**.
- Neither `hdbsdc.rom` nor NitrOS-9 accesses `$FF42–$FF43`. Can be left unimplemented (or made an optional mode mutually exclusive with Becker) without affecting HDBDOS or NitrOS-9.

---

## 4. Summary of Architecture Fit

- CoCoSDC Command Mode is **pure synchronous status-polling** (`BUSY`/`READY`/`FAILED` on `$FF48`), with no `HALT#` or NMI timing hazards. It matches our existing Core 1 ↔ Core 0 `EmuDsk` concurrency model.
- Existing `Config(vhd0)` and `Config(vhd1)` fields in `firmware/lib/core/config.h` are unused under `rsbasic` and already wired through `menu.h` and both boards' `ports_cmd.h`—giving CoCoSDC virtual drives 0 and 1 a clean home separate from WD1773 floppies `Config(drive0..drive3)`.
- Supporting Tier 1 (+ 8-bit `TFM` bit 2) unlocks `hdbsdc.rom` immediately on both `tfr911h` and `centipede32z` (for both CoCo 2 and CoCo 3), and lays the groundwork to boot stock CoCoSDC NitrOS-9 images (`68SDC.VHD` / `63SDC.VHD`) and `SDC-DOS` later.
