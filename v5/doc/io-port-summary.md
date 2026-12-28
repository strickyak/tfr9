# CoCo & `tfr9/v5` I/O Port Summary (`$FF00–$FFFF`)

Unified hex-sorted reference covering:
- Built-in **MC6883 SAM** and **CoCo 1 / 2 / 3** motherboard hardware
- Common **legacy CoCo peripherals** (cartridges & Multi-Pak devices)
- Current **`tfr9/v5`** targets and enhancement map **`e1`** (*excluding* Hatvan, `flat65280`, and `deep65280`)

For the machine-checked `v5` source of truth, see [ports.tsv](file:///home/strick/modoc/coco-shelf/tfr9/v5/firmware/engines/ports.tsv) and generated `build/generated/io-map.md`.

---

## Hardware Decoding Zones on a Real CoCo

| Zone | Real CoCo Hardware Decode | Notes |
|---|---|---|
| `$FF00–$FF3F` | Motherboard PIA0 & PIA1 | Mirrored every 4 bytes across 32-byte windows; **never** place a CoCo cartridge device here. |
| `$FF40–$FF5F` | Cartridge `SCS#` (Spare Chip Select) | Banked per slot by a Multi-Pak Interface (MPI). On CoCo 3, requires GIME `$FF90` bit 2 (`SCS=1`) to assert `SCS#`. |
| `$FF60–$FF7E` | Cartridge (unbanked / global decode) | Not gated by `SCS#`; cartridges decode `A0..A15` themselves and remain visible across MPI slot switches. |
| `$FF7F` | Multi-Pak Interface (MPI) slot select | **FORBIDDEN** in `v5` (`gen-ports.sh` and `IoMap::Claim` reject it as a hard error). |
| `$FF80–$FF8F` | Reserved/unmapped below GIME `$FF90` | **Snag (real CoCo 3!):** Outside `SCS#` (`$FF40–$FF5F`); empirical testing on a real CoCo 3 (`gerbil_io`) showed active `D4` (`0x10`) `0→1` bus contention on `$FF84` reads (even with `SLENB#` asserted!). CoCo `jamesbrown` therefore places `emudsk` and `acia` inside `SCS#` at `$FF50–$FF59`. |
| `$FF90–$FFBF` | CoCo 3 GIME, MMU & Palette | Motherboard-owned on a real CoCo 3 (`gerbil_io`); RP2350-emulated on TFR/911H and CoCo 2 "Become CoCo 3" (`gerbil_gime`). |
| `$FFC0–$FFDF` | Motherboard SAM (or GIME SAM-compat) | Even address = clear bit, odd address = set bit. **Never** place a CoCo cartridge device here. |
| `$FFE0–$FFEF` | Unmapped on CoCo 1/2/3 motherboards | Free on all non-Hatvan `v5` targets (below `$FFF0` vectors). |
| `$FFF0–$FFFF` | 6809 / 6309 hardware vectors | Owned by CoCo 3 motherboard ROM/RAM in `gerbil_io`; provided by RP2350 on TFR/911H and CoCo 2 active modes. |

> **Centipede 32z (`SLENB#`) Snag:** On a real CoCo 1/2/3, asserting `SLENB#` can substitute a *read*, but **writes are never vetoed** — the motherboard's real PIA/SAM/GIME still sees every write. Never assign a cartridge register to an address where a write triggers a real motherboard side effect.

---

## Master I/O Map (`$FF00–$FFFF`, Sorted by Address)

| Range | Usage | Notes & Snags |
|---|---|---|
| **`$FF00–$FF03`** | **CoCo 1/2/3:** PIA0 (`CRA`, `ORA/DDRA`, `CRB`, `ORB/DDRB`) — keyboard rows, joystick comparator, HSYNC/VSYNC IRQs, analog mux.<br>**`v5` (`tfr911h` `turbo9os`/`turbolab`):** `turbo9sim_acia` | **Snag (mirroring):** PIA0 repeats 8 times across `$FF00–$FF1F` (`addr & 0xFFE3`).<br>**Snag (keyboard spam):** BASIC `POLCAT` writes `$FF02` continuously; CoCo 3 `TRACE_MIRROR_SCREEN` deliberately drops `$FF02` writes so `fg2bg` never overflows.<br>**Snag (injection):** Centipede keyboard injection overrides `$FF00` reads via Phase-2 `SLENB#` (`gerbil_fdc.pio` `0x300`).<br>**Snag (`tfr911h`):** `turbo9sim_acia` only works on TFR/911H (no real PIA0). |
| **`$FF04–$FF1F`** | **CoCo 1/2/3:** PIA0 mirror images.<br>**`v5` (`tfr911h` `jamesbrown`):** `acia` (`$FF14–$FF15`) | **Snag:** `$FF14–$FF15` is Andrew Diller's SBC ACIA address — works on TFR/911H (no CoCo PIA0), but **cannot** be used on a physical CoCo 1/2/3 (mirrors PIA0; CoCo `jamesbrown` moves ACIA inside `SCS#` to `$FF58–$FF59`). |
| **`$FF20–$FF23`** | **CoCo 1/2/3:** PIA1 — 6-bit DAC audio, cassette I/O, bit-banger RS-232 (`$FF20`), VDG mode & CSS (`$FF22`), 1-bit sound (`$FF23`), CART FIRQ | **Snag (mirroring):** PIA1 repeats 8 times across `$FF20–$FF3F` (`addr & 0xFFE3`).<br>**Snag (DDRB vs ORB):** `$FF22` writes go to **DDRB** (not ORB/VDG mode) whenever `$FF23` bit 2 == `0`! Shadowing code must track `$FF23` (`pia1_crb`) or DDRB writes (`$F8`) corrupt the mirrored VDG mode.<br>**Snag (legacy DriveWire):** Traditional CoCo bit-banger DriveWire uses `$FF20` (TX) and `$FF22` (RX); `v5` prefers Becker (`$FF41–$FF42`) or USB `foggynet`. |
| **`$FF24–$FF3F`** | **CoCo 1/2/3:** PIA1 mirror images | Reserved (`coco_pia`); off-limits on all CoCo 1/2/3 targets. |
| **`$FF40`** | **Legacy & `v5` (`rsbasic`, `fdc`):** Floppy Drive Control Latch (`floppy_latch`: drive select, motor, density, HALT/NMI enable).<br>**Legacy & `v5` (CoCoSDC):** SDC control/mode latch (`$43` enters command mode) | **Snag (CoCo 3 `SCS`):** GIME only decodes `$FF40–$FF5F` as `SCS#` when `$FF90` bit 2 == `1` (`SCS=1`).<br>**Snag (shared latch):** WD1773 floppy emulation and CoCoSDC share `$FF40` — writing `$43` switches `$FF48–$FF4B` into CoCoSDC command mode (`cocosdc::sdc_cmd_mode`), while normal floppy motor/drive writes switch back to WD1773 mode. |
| **`$FF41–$FF42`** | **Legacy & `v5` (`e1`, `coco2`/`coco3` `jamesbrown`, `*-hdbdos-becker`):** Becker Port (`$FF41` status bit 1 = RX ready, `$FF42` data).<br>**Legacy:** Game Master Cartridge SN76489 (`$FF41`); CoCoSDC Flash Data/Control (`$FF42–$FF43`).<br>**`v5` (`tfr911h` `jamesbrown`):** `audio` SN76489 + control (`$FF41–$FF42`) | **Snag (conflicts):** Becker at `$FF41–$FF42` conflicts with a real RS floppy controller (whose latch is partially decoded on some controllers), with Game Master Cartridge (`$FF41`), and with CoCoSDC's Flash Data register (`$FF42`). In `v5`, `IoIsDriven` gives Becker priority when installed, so `becker` and `sdc` paks are kept separate.<br>**Snag (`tfr911h` vs CoCo):** `tfr911h` `jamesbrown` puts `audio` here; `e1` / CoCo `jamesbrown` moves `audio` to `$FF70–$FF71`. |
| **`$FF43–$FF44`** | **Legacy:** CoCoSDC Flash Control (`$FF43` — reads `$00` on CoCoSDC hardware; `$FF42` Flash Data).<br>**`v5` (`tfr911h` `jamesbrown`):** `info` diagnostic port (`$FF43–$FF44`) | **Snag:** `$FF43` is probed by `SDCX` / HDB-DOS SDC to detect a real CoCoSDC; `e1` / CoCo `jamesbrown` moves `info` to `$FF7C–$FF7D` to avoid `$FF4x`. |
| **`$FF45–$FF46`** | **`v5` (`tfr911h` `jamesbrown`):** `becker` (`$FF45` status, `$FF46` data) | **Snag:** Diller SBC address used only on `tfr911h` `jamesbrown`; `e1` and CoCo `jamesbrown` use standard `$FF41–$FF42`. |
| **`$FF47`** | *(unused in `v5`)* | Inside `SCS#` floppy controller window; some older floppy controllers mirror `$FF40` across `$FF40–$FF47`. |
| **`$FF48–$FF4B`** | **Legacy & `v5` (`rsbasic`, `fdc`):** WD1773 / FD1793 FDC (`$FF48` cmd/status, `$FF49` track, `$FF4A` sector, `$FF4B` data).<br>**Legacy & `v5` (`*-hdbdos-sdc`):** CoCoSDC Command/Status (`$FF48`), Param 1–3 / Data (`$FF49–$FF4B`) | **Snag (1.79 MHz timing):** On a real CoCo 3 at `$FFD9` (1.79 MHz), `gerbil_io` / `gerbil_fdc` has a dedicated ultra-fast inline path for `$FF48–$FF4B` (pushes TX word in ~60 ns before bookkeeping) using zero-push `gerbil_fdc.pio`.<br>**Snag (NMI):** Real Disk 1.1 & OS-9 floppy drivers expect `NMI#` on sector completion when `$FF40` bit 7 is set (HALT-driven DRQ pacing). |
| **`$FF4C–$FF4F`** | **Legacy:** Often mirror of `$FF48–$FF4B` on real Tandy FD-501/502 controllers | Unused in `v5` (CoCoSDC & WD1773 decode `$FF48–$FF4B` cleanly). |
| **`$FF50–$FF5F`** | **`v5` (`coco2`/`coco3` `jamesbrown`):** `emudsk` (`$FF50–$FF56`, non-blocking byte-FIFO `$10`/`$11`/`$12`) and `acia` (`$FF58–$FF59`, virtual MC6850 `/Term`).<br>**Legacy:** Glenside / Cloud-9 / Disto IDE & SuperIDE (`$FF50–$FF57` ATA regs, `$FF58` 16-bit data latch), TC^3 SCSI (`$FF50–$FF5F`), Disto/Cloud-9 RTC (`$FF50–$FF51` / `$FF58`), DriveWire/CoCoIDE adapters | Inside `SCS#` (`$FF40–$FF5F`, MPI-banked), where real CoCo 3 GIME explicitly tri-states its internal data bus (0 errors even at 4 mA / 1.79 MHz). CoCo `jamesbrown` places `emudsk` and `acia` here to avoid real CoCo 3 `D4` contention in `$FF80–$FF8F`. |
| **`$FF60–$FF67`** | **Legacy:** Mostly unused (occasional jumper-selected SCSI, printer, or hobbyist Ethernet/UART cards).<br>**`v5` (`coco2`/`coco3` `fuzix`):** `acia` (`$FF60–$FF61`) + `uart_stubs` (`$FF62–$FF65`) | **Cleanest legacy-free block in `$FF6x`** (below Deluxe RS-232 Pak at `$FF68–$FF6B`). Outside `SCS#` (not MPI-banked). |
| **`$FF68–$FF6B`** | **Legacy:** **Tandy Deluxe RS-232 Program Pak** (MOS 6551 ACIA — `$FF68` data, `$FF69` status, `$FF6A` command, `$FF6B` control).<br>**`v5` (`coco2`/`coco3` `fuzix`):** `sd` (`$FF68–$FF6C`) | **Snag:** `$FF68–$FF6B` is the most standard legacy serial-port address on real CoCo 1/2/3 hardware (OS-9 `/t2`, Colorcom/E). Avoid overlapping if a physical Deluxe RS-232 Pak is in an MPI. |
| **`$FF6C–$FF6F`** | **Legacy:** Tandy Modem Pak / **Color MIDI** (6850 ACIA at `$FF6E–$FF6F` or `$FF6C–$FF6D`) / 2nd 6551 ACIA on dual-serial cards.<br>**`v5` (`coco2`/`coco3` `fuzix`):** `$FF6C` is last byte of `sd` (`$FF68–$FF6C`) | `$FF6D–$FF6F` unused by all `v5` targets. |
| **`$FF70–$FF71`** | **`v5` (`e1`, `coco2`/`coco3` `jamesbrown`):** `audio` — SN76489 sound generator (`$FF70` data) + control (`$FF71`: bit 0 keyclick, bit 1 bell, bit 7 raw tether arrow keys).<br>**Legacy:** Occasional Disto/third-party RAM/RTC/parallel ports (`$FF70–$FF77`) | **Snag (arrow keys):** `$FF71` bit 7 toggles whether `TermAcia` passes tether arrow/page keys raw (for `vi`/Unix apps) or translates them to CoCo arrow codes (`$08/$09/$0A/$0C`).<br>**Snag (GPIO 8):** On TFR/911H, audio PWM drives GPIO 8 (J3 pin 1 — check FujiNet hat clearance with `--just-diagnose-fujinet`). |
| **`$FF72–$FF79`** | **`v5` (`e1`, `coco2`/`coco3` `jamesbrown`):** `rtc` — 8 binary wall-clock registers (century, year, month, day, wday, hour, min, sec), fed by `tether` `T_WALLTIME` (182).<br>**Legacy:** Disto/No-Slot/SmartWatch RTC variants (various addresses in `$FF70–$FF79`) | Compatible with `clock2_jvemu` / `clock2_tfr911`. Registers are indexed relative to `g_rtc_base`, so the unaligned base `$FF72` works cleanly. *(On `tfr911h` `jamesbrown`, RTC is at `$FFC0–$FFC7` instead.)* |
| **`$FF7A–$FF7B`** | **Legacy & `v5` (`e1`):** **Orchestra-90cc** stereo 8-bit DAC (`$FF7A` Left, `$FF7B` Right) | RP2350 PWM slice 5 (GPIO 10 Left, GPIO 11 Right). Matches original Tandy Orchestra-90cc address verbatim. |
| **`$FF7C–$FF7D`** | **`v5` (`e1`, `coco2`/`coco3` `jamesbrown`):** `info` — firmware diagnostic stream (`$FF7C` write `$A5` trigger / read `0|1` ready; `$FF7D` read `Key\tValue\n` stream, `0` = EOF).<br>**Legacy:** **Tandy Speech/Sound Cartridge** (SSC: `$FF7D` control, `$FF7E` data) | **Snag (legacy overlap):** `$FF7D` overlaps a physical Tandy Speech/Sound Cartridge if one is installed in an MPI. |
| **`$FF7E`** | **Legacy:** Tandy Speech/Sound Cartridge data (`$FF7E`).<br>**`v5`:** **Spare** (unclaimed) | Explicitly reserved as `spare` in the `v5` spec. |
| **`$FF7F`** | **Legacy:** **Tandy Multi-Pak Interface (MPI)** slot select (bits 5–4 = CTS/ROM slot, bits 1–0 = SCS/IO slot) | **HARD FORBIDDEN in `v5`!** Both `scripts/gen-ports.sh` and `IoMap::Claim` refuse any device claiming `$FF7F`. |
| **`$FF80–$FF86`** | **`v5` (`e1`, `tfr911h` `jamesbrown`, `nitros9l2/coco3`):** `emudsk` — virtual disk (`$FF80–$FF82` 24-bit LSN, `$FF83` cmd/status, `$FF84–$FF85` buffer/FIFO, `$FF86` drive) | **Snag (real CoCo 3 `D4` contention!):** Outside `SCS#` (`$FF40–$FF5F`), real CoCo 3 hardware contends on `D4` (`0x10`) during `$FF84` reads (even with `SLENB#`). CoCo `jamesbrown` therefore uses `$FF50–$FF56` inside `SCS#` instead.<br>**Snag (DMA vs FIFO):** Legacy DMA commands (`0x00`/`0x01`) write into RP2350 `ram[]` and cannot reach real CoCo 3 motherboard DRAM; always use FIFO commands (`0x10`/`0x11`/`0x12`/`0x02`) on Centipede 32z. |
| **`$FF87`** | **Legacy & non-flat/deep `v5`:** Unused | Used only by `flat65280`/`deep65280` (`clockstop`), excluded here. |
| **`$FF88–$FF89`** | **`v5` (`nitros9l2/coco3`):** `acia` — virtual MC6850 ACIA (`$FF88` status/control, `$FF89` RX/TX data) bridged to `tether` USB console | *(CoCo `jamesbrown` moves ACIA inside `SCS#` to `$FF58–$FF59`; `tfr911h` `jamesbrown` uses `$FF14–$FF15`.)* |
| **`$FF8A–$FF8F`** | **Legacy & non-Hatvan `v5`:** Unclaimed (6 bytes) — **DO NOT USE on real CoCo 3!** | **BAD IDEA for new CoCo 3 devices:** Although unmapped in emulators, `$FF8A–$FF8F` sits inside the same `$FF80–$FF8F` GIME reserved/ghosted block where real CoCo 3 hardware showed `D4` (`0x10`) bus contention at `$FF84` (even with `SLENB#`, `957b7bd` vs `8fcb0e9`). Consider **`$FF5A–$FF5F`** (inside `SCS#`) or **`$FF60–$FF67`** (external gap) instead. |
| **`$FF90–$FF9F`** | **CoCo 3 (and `v5` `hamster_coco3`, `hamster_gime`, `gerbil_gime`):** **TCC1014 GIME** — `$FF90` `INIT0` (bit 7 `COCO`, bit 6 `MMU`, bit 5 `IRQ`, bit 4 `FIRQ`, bit 3 `MC3`/`$FExx`, bit 2 `SCS`, bits 1–0 `ROM`), `$FF91` `INIT1` (bit 0 MMU task), `$FF92–$FF93` `IRQENR`/`FIRQENR`, `$FF94–$FF95` timer, `$FF98–$FF99` `VMODE`/`VRES`, `$FF9A` border, `$FF9B` Disto 2 MB video bank, `$FF9C` VSC, `$FF9D–$FF9E` `VOFF`, `$FF9F` HOFF | **Snag (RGB blanking on reset):** Real GIME resets `$FF9A` and `$FFB0–$FFBF` to `$00` (pure black) and blanks RGB while `RESET#` is held low (why Centipede 32z runs a `$C000` standby ROM on CoCo 3).<br>**Snag (`$FF9B` Disto DAT):** Unused on stock 128K/512K GIME; bits 1–0 select 512 KB video bank (`A20..A19`) on 2 MB upgrades & `tether` `TetherDrum`.<br>**Snag (real CoCo 3):** Motherboard-owned in `gerbil_io`/`gerbil_fdc` — Core 1 only *shadows* writes for `TRACE_MIRROR_SCREEN` and `get-video-state`. |
| **`$FFA0–$FFAF`** | **CoCo 3 (and `v5` GIME targets):** **GIME MMU** — `$FFA0–$FFA7` Task 0 (slots 0–7), `$FFA8–$FFAF` Task 1 (slots 0–7), 8 KB blocks (`$00–$3F` for 512 KB, `$00–$FF` for 2 MB) | **Snag (128K vs 512K):** Stock 128K CoCo 3 only uses blocks `$30–$3F` (upper 4 bits ignored/wrapped); 512K uses `$00–$3F` (6 bits); 2 MB uses `$00–$FF`.<br>**Snag (`TetherDrum`):** On TFR/911H and CoCo 2 "Become CoCo 3", `128k`/`256k` live in RP2350 SRAM, while `512k`/`2m` page 8 KB frames over USB with `tether`. |
| **`$FFB0–$FFBF`** | **CoCo 3 (and `v5` GIME targets):** **GIME 16-entry 6-bit Palette** (6 bits `R1 G1 B1 R0 G0 B0` in RGB mode, or 2-bit luma + 4-bit phase in NTSC Composite mode) | **Snag (RGB vs CMP):** CoCo 3 BASIC boots with a Composite palette table; pass `-cmp` to `tether` to force Composite decoding (auto-detected for BASIC's cold palette).<br>**Snag (VDG text colors):** In CoCo-compat 32×16 text (`CSS=0`), palette 12 (`$FFBC`) = dark ink/bg and palette 13 (`$FFBD`) = bright ink/bg (`CSS=1` uses 14 & 15). |
| **`$FFC0–$FFDF`** | **CoCo 1/2/3 (built-in MC6883 SAM):** Bit-addressed control registers (even = clear, odd = set):<br>• `$FFC0–$FFC5` `V0–V2` (VDG mode)<br>• `$FFC6–$FFD3` `F0–F6` (display offset × 512 B)<br>• `$FFD4–$FFD5` `P1` (32K RAM page)<br>• `$FFD6–$FFD9` `R0–R1` (CPU clock: `$FFD8`=0.895 MHz, `$FFD9`=1.79 MHz)<br>• `$FFDA–$FFDD` `M0–M1` (RAM size)<br>• `$FFDE–$FFDF` `TY` (`$FFDE`=32K RAM/32K ROM, `$FFDF`=64K all-RAM)<br>**`v5` (`tfr911h` `jamesbrown`):** `rtc` (`$FFC0–$FFC7`)<br>**`v5` (`tfr911h` `fuzix/multicomp09`):** `acia` (`$FFD0–$FFD1`), `uart_stubs` (`$FFD2–$FFD5`), `sd` (`$FFD8–$FFDC`), `timer` (`$FFDD`), `mmu` (`$FFDE–$FFDF`) | **Snag (SAM side effects):** On a real CoCo, **any** write (regardless of data byte) flips the addressed SAM bit, and even stray reads can trigger SAM writes on some boards — **never** place a CoCo cartridge device in `$FFC0–$FFDF` (`tfr911h` `jamesbrown` RTC and `multicomp09` Fuzix only work there because TFR/911H has no physical SAM!).<br>**Snag (`$FFD9` 1.79 MHz):** Double-speed mode halves the E-clock period to 559 ns! On a real CoCo 3, `gerbil_fdc.pio` handles 1.79 MHz cleanly, and `TRACE_MIRROR_SCREEN` mirrors video without `HALT#` (full `TRACE_WRITES` is skipped at `$FFD9`).<br>**Snag (`$FFDF` all-RAM):** Disables `$C000–$DFFF` cartridge ROM; NitrOS-9 `rel` hits `CLR $FFDF` immediately on boot, cleanly turning off our `$C000` Track-34 boot loader. |
| **`$FFE0–$FFEF`** | **Legacy & non-Hatvan `v5`:** **Completely free** (16 bytes) | Unmapped on CoCo 1/2/3 motherboards. *(Note: right below `$FFE0`, CoCo 3 uses `$FE00–$FEFF` as constant vector-mirror RAM when `$FF90` bit 3 `MC3=1`; 1983 OS-9 Level 1 v1.00 crashes on real CoCo 3 because its boot loader overwrites `$FEFD`!)* |
| **`$FFF0–$FFFF`** | **6809 / 6309 Hardware Vectors:** `$FFF0` Reserved (`6309` DIV0/Illegal), `$FFF2` SWI3, `$FFF4` SWI2, `$FFF6` FIRQ, `$FFF8` IRQ, `$FFFA` SWI, `$FFFC` NMI, `$FFFE` RESET | **Auto-detect reset PCs:** `$A027` = CoCo 1/2, `$8C1B` = CoCo 3, `$B3B4` = Dragon 32/64.<br>**Snag (CoCo 3 `$8C1E` trick):** CoCo 3's `$8C1B` reset routine loads `$FF90` from `$8C1E` (`$0A` = 32K internal ROM) then runs `JMP $C000`. Centipede 32z uses a one-shot Phase-2 `SLENB#` override on `$8C1E` (`$0A → $08`) to enter its `$C000` cold-boot stub, standby banner, or Track-34 NitrOS-9 loader without touching motherboard DRAM. |

---

## Quick Takeaway: Cleanest Free Windows for New CoCo-Safe Devices

> [!WARNING]
> **Reconsideration of `$FF8A–$FF8F`:** Choosing `$FF8A–$FF8F` (previously listed #1 here and proposed for HydraPort in [io-port-hydra.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-hydra.md)) was a **bad idea for real CoCo 3 hardware**. Controlled 4-state testing on real CoCo 3 (`z444444`, commit `957b7bd` vs. `8fcb0e9`; see [seated-but-unpowered-hat-problem.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/seated-but-unpowered-hat-problem.md)) demonstrated active `D4` (`0x10`) bus contention in `$FF80–$FF8F` (up to 946 flips/8 KB, unaffected by `SLENB#`), whereas addresses inside `SCS#` (`$FF40–$FF5F`) had 0 errors even at 4 mA / 1.79 MHz and `$FF7x` (`$FF72–$FF7D`) read cleanly.

Better candidates for new CoCo-safe devices (such as HydraPort):

1. **`$FF5A–$FF5F` (6 bytes, inside `SCS#`)** — directly above CoCo `jamesbrown`'s `emudsk` (`$FF50–$FF56`) and `acia` (`$FF58–$FF59`), inside the CoCo 3 GIME's officially tri-stated `SCS#` (`$FF40–$FF5F`) window. *(MPI-banked per slot; overlaps legacy TC^3 SCSI `$FF50–$FF5F` only if one is in the same slot.)*
2. **`$FF60–$FF67` (8 bytes, external gap outside `SCS#`)** — cleanest legacy-free window in `$FF6x` (below Deluxe RS-232 at `$FF68–$FF6B`, outside `$FF80–$FF8F` GIME space); only `coco2`/`coco3` `fuzix` uses `$FF60–$FF65`. *(Unbanked across MPI slots; should be stress-tested on real CoCo 3 just like `$FF7D`.)*
3. **`$FFE0–$FFEF` (16 bytes)** — free on non-Hatvan `v5` targets, though also outside `SCS#` and needs real CoCo 3 bus-contention verification before relying on it.
4. **`$FF7E` (1 byte)** — single spare byte in `e1` (right below forbidden `$FF7F`; overlaps legacy Tandy Speech/Sound Cartridge).
5. ~~`$FF8A–$FF8F` (6 bytes)~~ — **avoid on real CoCo 3** (inside `$FF80–$FF8F` GIME contention zone).

---

## Appendix: About `e1` (Enhancement map 1)

`e1` (*Enhancement map 1*) is the standard CoCo-safe default I/O address map defined in [ports.tsv](file:///home/strick/modoc/coco-shelf/tfr9/v5/firmware/engines/ports.tsv#L217-L223). Writing `with e1` in a `run.tcl` selects these default addresses for optional enhancements; each individual device is only enabled when also requested with its own `with <device>` clause (e.g. `with rtc`, `with info`, `with becker`, `with emudsk`, `with audio`, `with orchestra90`).

### Devices covered by `e1`

| Device | Address Range | Notes |
|---|---|---|
| `becker` | `$FF41–$FF42` | DriveWire / FujiNet Becker port (inside `SCS#`) |
| `audio` | `$FF70–$FF71` | SN76489 PSG audio + control (keyclick, bell, raw arrow keys) |
| `rtc` | `$FF72–$FF79` | 8-byte binary live wall-clock RTC (`date -t` in EOU & BASIC) |
| `orchestra90` | `$FF7A–$FF7B` | Orchestra-90cc stereo 8-bit PWM DAC |
| `info` | `$FF7C–$FF7D` | Firmware/board diagnostic stream |
| `emudsk` | `$FF80–$FF86` | EmuDsk virtual hard disk *(warning: outside `SCS#` — triggers CoCo 3 + FujiNet Hat `D4` contention on real CoCo 3 EOU boots)* |

### Which `.pak`s use `e1`

`e1` is **not** specific to JamesBrown — it is used by **all 10 `rsbasic`-based `.pak`s** (both CoCo 2 and CoCo 3):

- `coco2-basic`, `coco3-basic` (`with e1 with info with rtc`)
- `coco2-hdbdos-becker`, `coco3-hdbdos-becker` (`with e1 with becker [over usb] with info with rtc`)
- `coco2-hdbdos-sdc`, `coco3-hdbdos-sdc` (`with e1 with info with rtc`)
- `coco2-nitros9-l1`, `coco3-nitros9-l2` (`with e1 with info with rtc`)
- `coco3-nitros9-eou`, `h-coco3-nitros9-eou` (`with e1 with emudsk with info with rtc`)

By contrast, `jamesbrown.pak` and `foggy-jamesbrown.pak` do not use `with e1`; they have dedicated `nitros9l2 for jamesbrown` target rows in [ports.tsv](file:///home/strick/modoc/coco-shelf/tfr9/v5/firmware/engines/ports.tsv#L152-L201). On `coco2`/`coco3`, JamesBrown mirrors `e1`'s addresses for `becker` (`$FF41–$FF42`), `audio` (`$FF70–$FF71`), `rtc` (`$FF72–$FF79`), and `info` (`$FF7C–$FF7D`), while placing `emudsk` at `$FF50–$FF56` and `acia` at `$FF58–$FF59` inside `SCS#`. On `tfr911h`, JamesBrown uses Andrew Diller's SBC addresses instead (`acia` `$FF14–$FF15`, `audio` `$FF41–$FF42`, `info` `$FF43–$FF44`, `becker` `$FF45–$FF46`, `emudsk` `$FF80–$FF86`, `rtc` `$FFC0–$FFC7`).

### Port-Relocation Hardness Ranking

Heuristic **1–5 hardness score** (`1` = trivial to relocate or multiplex behind HydraPort, `5` = practically immovable legacy/ecosystem standard), weighted by source ownership, spread of guest consumers, and timing/IRQ constraints:

| Rank | Device | Current Addr (Bytes) | Hardness | Why | HydraPort Fit |
|---|---|---:|:---:|---|---|
| **1** | **`info`** | `$FF7C–$FF7D` (2 B) | **1 / 5** | Only our own `info` CLI reads it; zero legacy software; user-triggered, not speed-critical. | **Ideal Hydra head** (also removes `$FF7D` overlap with Tandy Speech/Sound Cartridge). |
| **2** | **`rtc`** | `$FF72–$FF79` (**8 B**) | **1.5 / 5** | Only two tiny NitrOS-9 `Clock2` drivers we own (`clock2_e1.asm` + EOU's 102-byte `make-paks.sh` patch); called once per minute. | **Biggest space win** — collapses 8 dedicated bytes to 0; reads 8 bytes sequentially in a short loop. |
| **3** | **`acia`** *(non-`e1`)* | `$FF58–$FF59` (2 B) | **2 / 5** | Only NitrOS-9 `sc6850` (`/Term`); we own driver and descriptor. | **Moderate caveat:** `Clock` polls it inside the 60 Hz VSYNC IRQ, so foreground Hydra users must mask IRQs (`ORCC #$50`) — doable, or keep 2 dedicated bytes for lock-free polling. |
| **4** | **`audio` (SN76489 + Ctrl)** | `$FF70–$FF71` (2 B) | **2.5 / 5** | Used only by our own JamesBrown tools (`click`, `vi`, `tetris`, `zm`, `bounce`, `battleship`), all with source (`$FF71` control alone is **1.5 / 5**). *(Legacy Game Master Cart binaries expect SN76489 at `$FF41`, not `$FF70`.)* | **Great Hydra head** — chip writes are sparse note/volume commands, not real-time PCM samples. |
| **5** | **`emudsk`** | `$FF80–$FF86` (7 B) *(or `$FF50–$FF56`)* | **2.5 / 5** *(ours)*<br>**3.5 / 5** *(EOU)* | NitrOS-9 only. Trivial in JamesBrown (`boot_emu` + `emudsk`). Upstream EOU `68EMU.dsk`/`63EMU.dsk` hard-codes `$FF80`, **but** EOU already ships native CoCoSDC `.VHD`s (`$FF40–$FF4B`). | **Good Hydra head** for our own OS builds, or replace with CoCoSDC (`$FF40–$FF4B`) for upstream EOU. |
| **6** | **`orchestra90`** | `$FF7A–$FF7B` (2 B) | **4.5 / 5** | 1980s compiled BASIC/ML music players & games hard-code `$FF7A`/`$FF7B` without source, and stream raw PCM in cycle-counted loops where Hydra claim/free overhead would break timing. | **Do NOT Hydra-ize.** Keep at `$FF7A–$FF7B` (opt-in only). |
| **7** | **`becker`** | `$FF41–$FF42` (2 B) | **5 / 5** | Hard-coded across HDB-DOS (`hdbdw3bc3t.rom`), FujiNet `MAIN3.BIN`/`fujinet-lib`/Lobby apps, DriveWire BASIC utilities, and NitrOS-9 `dwio`. Already safely inside `SCS#`. | **Do NOT move or Hydra-ize.** |
| *(ref)* | **`WD1773` / `CoCoSDC`** | `$FF40`, `$FF42–$FF43`, `$FF48–$FF4B` | **5 / 5** | Universal RS-DOS / HDB-DOS / NitrOS-9 standards — and already share `$FF40–$FF4B` inside `SCS#`. | **Do NOT move or Hydra-ize.** |

### The Christmas Proposal (4-Byte HydraPort + `hirq` in `$FF60–$FF7E`)

Rather than wrestling with `$FF7F` MPI hardware-switch / runtime-latch slot combinations (which get brittle quickly beyond simple rules of thumb like "CoCoSDC in Slot 4"), place a **4-byte HydraPort** and a **1-byte non-multiplexed IRQ register** in the **unbanked, always-available `$FF60–$FF7E` window** (outside `SCS#`, inside buffered-MPI `DBEN`, below forbidden `$FF7F`, and outside the `$FF80–$FF8F` CoCo 3 GIME contention zone), letting `v5`'s existing `IoMap::Claim` port-conflict checker catch any overlap automatically.

#### Proposed `.pak` / Tcl Arguments

- **`hydra=<hex>`** (default **`hydra=ff60`**, valid range **`ff60..ff7a`**):
  - Names the first of **4 contiguous addresses** (`base+0` `HYDRA_SW` switch/claim `64..191` or `0`=free, `base+1` `HYDRA_CS` control/status, `base+2` `HYDRA_D0`, `base+3` `HYDRA_D1`; see [io-port-hydra.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-hydra.md)).
  - Default **`$FF60–$FF63`** sits in the cleanest legacy-free gap in `$FF6x` (well below Deluxe RS-232 at `$FF68–$FF6B`, Orchestra-90 at `$FF7A–$FF7B`, and Tandy SSC at `$FF7D–$FF7E`).
  - Upper bound **`ff7a`** maps `$FF7A–$FF7D`, leaving `$FF7E` open for `hirq` and staying strictly below forbidden `$FF7F`.
- **`hirq=<hex>`** (default **`hirq=ff7e`**, relocatable within `$FF60–$FF7E`):
  - Single 8-bit **Hydra IRQ register** with bits named **`Q0`** (`$01`) through **`Q7`** (`$80`).
  - **Read:** returns the bitmask of all `Q0..Q7` sources currently firing — directly usable by NitrOS-9's native `F$IRQ` polling table (`IOMan`/`Clock`) **without touching or claiming `HYDRA_SW`**.
  - **Write (W1C):** writing `1` bits acknowledges and clears only the corresponding `Qn` flags (race-free in ISRs; `0` bits are untouched).
  - **Conflict-checked `Q` allocation:** any Hydra device needing a non-multiplexed IRQ (e.g. `acia` `/Term`) is configured with an explicit `Q0..Q7` bit, and firmware enforces a `Q`-bit ownership check (parallel to `IoMap::Claim`) so two devices can never collide on the same `Q` bit or overlapping `$FF60–$FF7E` port.

#### Devices Migrated & Net Payoff

Move the **Hardness ≤ 2.5 `e1` devices** — **`info` (2 B) + `rtc` (8 B) + `audio` (2 B) + `hydradsk` (replacing 7 B `emudsk`) = 19 bytes** (plus optional **`acia`** with its own `Q` bit) — behind the **4-byte HydraPort + 1-byte `hirq` (5 bytes total)**:

- **Always available across all MPI slots:** no `$FF7F` slot juggling needed to read RTC, stream `info`, play audio, or service NitrOS-9 IRQs.
- **Reclaims 14 bytes** (19 B → 5 B, or 16 B if `acia` also moves in), while preserving 16-bit `LDD`/`STD` transfers on `D0:D1`.
- **Empties `$FF70–$FF79` and `$FF7C–$FF7D` completely** — leaving `$FF7x` clear except opt-in Orchestra-90 (`$FF7A–$FF7B`) and default `hirq` (`$FF7E`, relocatable if a physical Speech/Sound Cartridge is installed).
- **Abandons `$FF80–$FF8F` completely** — eliminating real CoCo 3 GIME `D4` bus contention for good (with upstream EOU migrated to CoCoSDC `$FF40–$FF4B` or Hydra).
- **Leaves only truly immovable legacy ecosystems at fixed ports:** `$FF40–$FF4B` (WD1773 Floppy / CoCoSDC / Becker, inside `SCS#`) and opt-in `$FF7A–$FF7B` (Orchestra-90).
- *(Hardware verified 2026-12-27 on real CoCo 3 + FujiNet Hat `z201`: `info` at `$FF60–$FF61` and `rtc` at `$FF62–$FF69` passed 2,000+ reads + repeated 250-byte ASCII streams with **0 errors / 0 `D4` flips** at both **0.895 MHz** and **1.79 MHz** `POKE 65497,0`.)*
