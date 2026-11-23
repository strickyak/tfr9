# `TetherDrum` Demand-Paged 128 KB / 512 KB / 2 MB RAM Plan

## Goal Description

On both **TFR/911H** (`hamster_gime`) and **Centipede 32z in a CoCo 2** (`gerbil_gime`), the RP2350B firmware has a `256 KB` physical SRAM array (`byte ram[256 * 1024]`, 32 frames of `8 KB`) to serve 8 KB MMU blocks to the 6809/6309 CPU.

`TetherDrum` provides a **runtime choice of `128K` (`16` blocks), `512K` (`64` blocks, initial default), or `2M` (`256` blocks)** on every target that emulates the CoCo 3 / Deep65280 MMU — including `deep65280`, `jamesbrown`, `coco3` NitrOS-9 Level 2, `fuzix for coco2`, and `rsbasic for coco3` ("Become CoCo 3") — by treating RP2350B's `ram[]` as a lazy, demand-driven **LRU cache of 8 KB blocks** backed over USB COBS by a global `2 MB` array (`var TetherDrum [2 * 1024 * 1024]byte`) in Go `tether`.

### Decisions Incorporated
1. **Remove `DEEP_256K`:** Remove the `DEEP_256K` flag in both `$SHELF/nitros9` (`defs/deep65280.d`, `level2/modules/kernel/krn.asm`, `recipes/deep65280/deep65280.mak`) and `v5` firmware (`ram[256 * 1024]` is unconditional on RP2350B). Replace the compile-time `IFNE DEEP_256K` block in `krn.asm` with a 2-instruction runtime check (`cmpd #$0020` / `bne dp_mark_sys`) and rebuild `deep65280.img` so a single image dynamically boots in **128 KB**, **256 KB**, **512 KB**, or **2 MB**.
2. **Runtime `128K` / `512K` / `2M` selection across all emulated-MMU modes:**
   - Firmware work is guarded by `#define USE_TETHER_DRUM (512*1024)` and `#if USE_TETHER_DRUM`.
   - `USE_TETHER_DRUM` sets the default logical RAM size (`512K` initially; changing `#define USE_TETHER_DRUM (2048*1024)` later switches the default to `2M`).
   - Any emulated-MMU target (`hamster_gime` or `gerbil_gime`, including `on coco2 run rsbasic for coco3`) accepts `with ram = 128k | 512k | 2m` (and `--ram=128k|512k|2m` on the `run-*.sh` scripts):
     - **`128k`** (`g_deep_mmu_mask = 0x0F`, 16 blocks): fits entirely in RP2350B SRAM (`0` USB swaps).
     - **`512k`** (`g_deep_mmu_mask = 0x3F`, 64 blocks): caches 32 frames (or 27 frames in `rsbasic for coco3`) in SRAM, swapping on demand to `TetherDrum`.
     - **`2m`** (`g_deep_mmu_mask = 0xFF`, 256 blocks): caches 32 frames (or 27 frames in `rsbasic for coco3`) in SRAM, swapping on demand across the full `2 MB` `TetherDrum`.

---

## Architecture & CPU Halt Timing

```mermaid
sequenceDiagram
    participant CPU as 6809E / 63C09E
    participant C1 as RP2350B Core 1 (IN_RAM)
    participant C0 as RP2350B Core 0 (Coro)
    participant Go as Go tether (2MB TetherDrum)

    CPU->>C1: Write $FFA0..$FFAF (map block B)
    alt Hit in SRAM or Free Frame Available
        C1->>C1: Update LRU tick, dirty=1, task_mmu_base[slot]
    else Cache Miss (all SRAM frames full)
        C1->>CPU: Assert HALT# (+ feed BRA -2 if next cycle is opcode fetch)
        Note over CPU,C1: Multi-byte writes (e.g. STD $FFA5) finish;<br/>CPU halts with E/Q clocks still running
        C1->>C0: Push FG2BG_DRUM_SYNC
        C0->>C0: Pick LRU frame V not in Task0/Task1/pinned
        C0->>Go: 16x [P_TETHER_DRUM, WRITE, old_blk, chunk, 512B] + FLUSH
        Go-->>C0: [P_TETHER_DRUM, FLUSH_ACK, old_blk, seq]
        C0->>Go: [P_TETHER_DRUM, READ_REQ, B, seq]
        Go-->>C0: 16x [P_TETHER_DRUM, READ_DATA, B, chunk, seq, 512B]
        C0->>C0: Update block<->frame tables + task_mmu_base + __dmb()
        C0->>C1: g_drum_sync_status = 0
        C1->>CPU: Release HALT# (CPU resumes at exact PC)
    end
```

### Zero-Branch Hot Path & Pinning Invariants
- Across Task 0 (`8` slots), Task 1 (`8` slots), and pinned `$3F` (`0x3F & g_deep_mmu_mask`, plus block `$00` in CoCo 3 BASIC mode for the `$0400` text mirror), at most `18` distinct blocks are ever simultaneously active — strictly fewer than our `32` SRAM frames (`27` in `rsbasic for coco3`, where frames `27..31` hold `sram_coco3_rom` + `sram_disk11_rom`).
- Therefore:
  1. Every `$0000..$FEFF` read/write in `HamsterGimePolicy` and `GerbilGimePolicy` keeps its zero-branch `ram[task_mmu_base[slot] | off]` lookup.
  2. `$FF91` task switches never stall or swap.
  3. CoCo 3 ROM decode in `GerbilGimePolicy::Read` checks `(uint8_t)(active_mmu_blk[slot] - (0x3Cu & g_deep_mmu_mask)) < 4u`, which decodes `$0C..$0F` in `128K` mode and `$3C..$3F` in both `512K` and `2M` modes (keeping blocks `$7C..$7F`, `$BC..$BF`, and `$FC..$FF` as pure RAM in `2M` mode).

### Why `BRA -2` (`$20 $FE`) + `HALT#` is required on both Hamster and Gerbil
In both [`hamster.pio`](../firmware/products/tfr911h/hamster.pio) and [`gerbil.pio`](../firmware/products/centipede32z/gerbil.pio), `Q` has already fallen on the `$FFA0..$FFAF` write cycle before Core 1 receives the written byte:
- On a **multi-byte write** (`STD $FFA5`, `STY $FFA5`, `PSHU`) where an earlier byte misses: `HALT#` is asserted during that write cycle, >500 ns before `Q` falls on the final write cycle. All remaining write cycles of the instruction complete normally (updating `deep65280_mmu`), and the CPU halts immediately at the end of the instruction (`BS=1, AVMA=0` on TFR/911H; `abus == 0xFFFF` on Centipede 32z).
- On a **single-byte write** (`STA $FFA5`) or a miss on the last byte of `STD $FFA5`: `HALT#` misses `t_PCS` for that instruction, so the CPU performs one opcode fetch at `PC`. Core 1 feeds `$20` (`BRA`) and `$FE` (`-2`), restoring `PC` to the exact instruction after `STA $FFA5` while giving `HALT#` 3 full bus cycles of setup time so the CPU halts before executing any instruction against the not-yet-swapped slot.
- Pumping `E`/`Q` while `HALT#` is asserted keeps the dynamic-CMOS HD63C09E on TFR/911H and the external 0.895 MHz CoCo 2 clock on Centipede 32z running cleanly across the ~15 ms USB swap.

### USB COBS Protocol (`P_TETHER_DRUM = 185`)
512-byte chunks keep peak COBS packet heap usage at `517` bytes (avoiding multi-KB heap allocations under `TCL_MEM_DEBUG=1` / `PICO_MALLOC_PANIC=0`) while streaming at full USB CDC speed, and `FLUSH`/`FLUSH_ACK` makes swap-out idempotent across USB reconnects before `ram[frame << 13]` is overwritten by swap-in:

| Sub-op (`pkt[1]`) | Direction | Payload | Action |
|---|---|---|---|
| `DRUM_OP_RESET = 1` | Pico → Tether | `[185, 1, nblk_hi, nblk_lo]` | Zero `TetherDrum` (`2 MB`) and reset counters |
| `DRUM_OP_WRITE = 2` | Pico → Tether | `[185, 2, blk, chunk(0..15), 512B]` | Copy 512 B into `TetherDrum[blk*8192 + chunk*512]` |
| `DRUM_OP_FLUSH = 3` | Pico → Tether | `[185, 3, blk, seq]` | Reply `[185, 4, blk, seq]` once prior writes are committed |
| `DRUM_OP_FLUSH_ACK = 4` | Tether → Pico | `[185, 4, blk, seq]` | Confirms `blk` is safely stored in `TetherDrum` |
| `DRUM_OP_READ_REQ = 5` | Pico → Tether | `[185, 5, blk, seq]` | Stream 16 `DRUM_OP_READ_DATA` chunks for `blk` |
| `DRUM_OP_READ_DATA = 6` | Tether → Pico | `[185, 6, blk, chunk(0..15), seq, 512B]` | Copy 512 B into `ram[frame*8192 + chunk*512]` |

---

## Proposed Changes

### 1. NitrOS-9 `deep65280` Dynamic RAM Sizing (`$SHELF/nitros9`)

#### [MODIFY] `defs/deep65280.d`, `level2/modules/kernel/krn.asm`, `recipes/deep65280/deep65280.mak`
- Remove `DEEP_256K` from `deep65280.d` and `deep65280.mak`.
- In `krn.asm` (`dp_not128` 512 KB branch), replace `IFNE DEEP_256K` with `cmpd #$0020` / `bne dp_mark_sys` so `deep65280.img` marks `$01..$20` `NotRAM` only when physical RAM actually ghosts at 256 KB (`D == $0020`), while leaving all 64 blocks (`512K`) or 256 blocks (`2M`) available when `TetherDrum` is active.
- Rebuild `$SHELF/nitros9/recipes/deep65280/deep65280.img` and `deep0.dsk`.

---

### 2. Firmware Configuration, MMU, LRU Cache & Drum Client

#### [MODIFY] [`ports_config.h`](../firmware/lib/devices/ports_config.h)
- Accept `with ram = 128k | 512k | 2m` (case-insensitive, also `128kb`, `512kb`, `2mb`, `2048k`) in `ApplyWithItem()` and `PortsValidate()`.
- Reject `ram = ...` with a clear error message on targets whose engine does not emulate the GIME/Deep MMU (`hamster_gime`, `gerbil_gime`), or if `512k`/`2m` is requested when compiled with `USE_TETHER_DRUM == 0`.
- Provide `ResolveEmulatedMmuMask(const PortSettings& st, uint8_t default_mask)` returning `0x0F` (`128k`), `0x3F` (`512k`), or `0xFF` (`2m`).

#### [MODIFY] [`deep_mmu.h`](../firmware/lib/mem/deep_mmu.h)
- Remove `DEEP_256K` conditionals; define `#ifndef USE_TETHER_DRUM` / `#define USE_TETHER_DRUM (512*1024)` / `#endif`.
- Add `uint8_t active_mmu_blk[8]` alongside `task_mmu_base[8]`.
- Under `#if USE_TETHER_DRUM`, map `update_task_mmu()` through `g_block_to_frame[blk]`, touching `g_frame_lru_tick[f]` and setting `g_frame_dirty[f] = 1`.

#### [NEW] `firmware/lib/mem/tether_drum.h`
- Guarded by `#if USE_TETHER_DRUM`.
- Static SRAM state (`< 512` bytes BSS): `g_block_to_frame[256]`, `g_frame_to_block[32]`, `g_frame_dirty[32]`, `g_frame_pinned[32]`, `g_frame_lru_tick[32]`, `g_lru_clock`, `g_drum_num_frames` (`32` or `27`), `g_next_free_frame`, plus `g_drum_halt_pending`, `g_drum_bra_phase`, `g_drum_req_sent`, `g_drum_sync_status`, and swap counters.
- Core 1 `IN_RAM` fast-path `drum_touch_or_alloc_sram(uint8_t blk)` + miss trigger `drum_request_halt_sync()`.
- Core 0 `drum_init()`, `drum_ensure_block_core0()`, `drum_pick_lru_victim()`, and `drum_service_bg(Coro* self)`.

---

### 3. Firmware Engines, Devices, Products & Launch Scripts

#### [MODIFY] [`deep65280.h`](../firmware/engines/deep65280.h), [`gime.h`](../firmware/lib/devices/gime.h), [`info_port.h`](../firmware/lib/devices/info_port.h)
- Remove `DEEP_256K` conditionals.
- Wire `deep65280_write_mmu` and `coco3_gime_write_init0` (`!g_gime_mmu_enabled`) to `TetherDrum` under `#if USE_TETHER_DRUM`.
- Resolve `g_deep_mmu_mask` from `ResolveEmulatedMmuMask(g_port_settings, kDefaultDrumMask)` in `setup_deep65280()` and `load_nitros9l2_common()`.
- Guard `ram[0xFFB0 + idx]` shadow writes in `gime.h` with `if (!g_deep_mmu_active)` so SRAM frame 7 (`0x0E000..0x0FFFF`) is never overwritten.
- Report `TetherDrum` logical RAM size (`128K` / `512K` / `2048K`), resident SRAM cache size, and swap-in/out counts in `info_service()`.

#### [MODIFY] [`guts.h`](../firmware/engines/guts.h), [`gerbil_guts.h`](../firmware/engines/gerbil_guts.h)
- Use `g_deep_fe_base` in `HamsterGimePolicy`.
- Add per-cycle `g_drum_halt_pending` + `BRA -2` (`$20 $FE`) + `HALT#` handling in `HamsterForegroundLoop` (for `HamsterGimePolicy`) and `GerbilForegroundLoop` / `GerbilFlowControlCheck()`.
- In `GerbilGimePolicy::Read/Write`: use `(uint8_t)(active_mmu_blk[slot] - (0x3Cu & g_deep_mmu_mask)) < 4u` for CoCo 3 ROM decode and `(active_mmu_blk[slot] & g_deep_mmu_mask) == (0x38u & g_deep_mmu_mask)` for `$0400..$05FF` VDG text mirror; guard `ShadowSamAndPiaWrite`'s `ram[0xFFxx]` writes with `if (!g_deep_mmu_active)`.

#### [MODIFY] [`tfr911h/main.cpp`](../firmware/products/tfr911h/main.cpp), [`drain.h`](../firmware/products/tfr911h/drain.h), [`repl.h`](../firmware/products/tfr911h/repl.h), [`tcl_io.h`](../firmware/lib/tcl/tcl_io.h), [`centipede32z/main.cpp`](../firmware/products/centipede32z/main.cpp), [`centipede_targets.h`](../firmware/products/centipede32z/centipede_targets.h)
- Remove `DEEP_256K`, add `P_TETHER_DRUM = 185` and `FG2BG_DRUM_SYNC` -> `drum_service_bg(&self)`.
- Update `setup_centipede_rsbasic_coco3` (default `512K` under `USE_TETHER_DRUM`, `27` frames, honoring `with ram = 128k|512k|2m`), `setup_centipede_nitros9l2_*`, and `setup_centipede_fuzix_coco2`.
- Expose `g_deep_mmu_mask` in `get-video-state` byte 5 and add `get-guest-ram` PicoRPC for `--just-get-hscreen`.

#### [MODIFY] [`run-tfr911h-demo.sh`](../scripts/run-tfr911h-demo.sh), [`run-centipede32z-demo.sh`](../scripts/run-centipede32z-demo.sh), [`run-centipede32z-nitros9-coco3.sh`](../run-centipede32z-nitros9-coco3.sh)
- Support `-ram=128k|512k|2m` / `--ram=128k|512k|2m` CLI flag, appending `with ram = <size>` to the `on ... run ...` Tcl command.

---

### 4. Host Go `tether` (`TetherDrum` + 2 MB `Coco3Ram`)

#### [NEW] `host/cmd/tether/tether_drum.go`
- Global `var TetherDrum [2 * 1024 * 1024]byte` + `HandleTetherDrum()` implementing `DRUM_OP_RESET`, `DRUM_OP_WRITE`, `DRUM_OP_FLUSH` → `DRUM_OP_FLUSH_ACK`, and `DRUM_OP_READ_REQ` → 16 × `DRUM_OP_READ_DATA`.

#### [MODIFY] [`tconsole.go`](../host/cmd/tether/tconsole.go), [`ram_coco3.go`](../host/cmd/tether/ram_coco3.go), [`samvdg.go`](../host/cmd/tether/samvdg.go), [`pico_rpc.go`](../host/cmd/tether/pico_rpc.go)
- Dispatch `P_TETHER_DRUM = 185` in `tconsole.go`.
- Expand `COCO3_RAM_SIZE` in `ram_coco3.go` to `2 * 1024 * 1024` with dynamic `mmuMask` (`0x0F`, `0x1F`, `0x3F`, `0xFF`).
- Generalize `coco2VideoPhysAddr` in `samvdg.go` to `((0x38 & blockMask) << 13) + (addr & 0x7FFF)` and update `RunJustGetHscreen` in `pico_rpc.go`.

---

## Verification Plan

### Automated Host Tests & Builds
1. **`tests/host/tether_drum_test.cpp` & `tests/host/ports_config_test.cpp`**:
   - Test `128K` (`0x0F`), `512K` (`0x3F`), and `2M` (`0xFF`) modes, 32-frame OS mode and 27-frame CoCo 3 ROM mode, strict LRU victim selection, active Task 0/Task 1/pinned protection, dirty write-back integrity across 1,000+ random block ops, `g_lru_clock` wrap rebasing, and `with ram = 128k|512k|2m` validation.
2. **`host/cmd/tether/tether_drum_test.go`**:
   - Test `RESET`, `WRITE`, `FLUSH`/`FLUSH_ACK`, and `READ_REQ`/`READ_DATA` across all 256 blocks (`2 MB`).
3. **Build & static checks**:
   ```sh
   make check-sh && make check-io && make test-host && make tether tfr911h centipede32z
   ```
   *(Plus a build verification pass with `-DUSE_TETHER_DRUM=0` to confirm clean compilation when disabled.)*

### Live Hardware Verification (`tfr911h` `yksi` & `centipede32z` `z10` on CoCo 2)
1. Flash both boards and verify NitrOS-9 Level 2 (`deep65280`, `jamesbrown`, `coco3`) boots and reports **128 KB**, **512 KB (default)**, and **2 MB** via `mfree` / `free` / `info` on both `tfr911h` and `centipede32z` when launched with `--ram=128k`, default (`512k`), and `--ram=2m`.
2. Run a 6809/6309 multi-block memory stress test across both `512K` (64 blocks) and `2M` (256 blocks — 8× physical RP2350B SRAM!) on **both** `tfr911h` and `centipede32z`, exercising `STA` and `STD` MMU switches, forcing hundreds of live USB LRU swap-outs and swap-ins, and verifying **0 byte mismatches**.
3. Run existing hardware suites (`06_engines_test.sh`, `07_ports_test.sh`, `08_enhancements_test.sh`, `09_centipede_coco2_test.sh`) to verify zero regressions.
