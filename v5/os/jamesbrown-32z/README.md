# `jamesbrown-32z` (NitrOS-9 Level 2 + FujiNet + Basic09 for CoCo 2 / CoCo 3)

CoCo-2 and CoCo-3 compatible Motorola 6809E edition of Andrew Diller's **JamesBrown** NitrOS-9 Level 2 + FujiNet + Unix commands + Games + `basic09` release, built into `build/centipede32z-jamesbrown.dsk` by `scripts/make-jamesbrown-32z-dsk.sh` (`make jamesbrown-32z-dsk`) and launched by `./run-centipede32z-jamesbrown.sh`.

## I/O Address Relocation (`on coco2|coco3 run nitros9l2 for jamesbrown`)

All ports that clashed with CoCo motherboard `PIA0`/`PIA1` (`$FF00–$FF3F`), `SAM` (`$FFC0–$FFDF`), or the CoCo 3 GIME `$FF80–$FF8F` range move onto the **Christmas Proposal HydraPort** (`$FF60–$FF63` + `hirq` `$FF7E`) and `SCS#`:

| Device | TFR/911H `jamesbrown` | `jamesbrown-32z` (`coco2` / `coco3`) | Notes |
|---|---|---|---|
| FujiNet Becker (`dwio`, `boot_dw`, `fn*`) | `$FF45–$FF46` | `$FF41–$FF42` | `UART0` GPIO 12/13 @ 921,600 baud (inside `SCS#`) |
| Console ACIA (`sc6850`, `/Term`) | `$FF14–$FF15` | `$FF58–$FF59` | Inside `SCS#` (`$FF40–$FF5F`); polled 60x/sec via `D.Poll` |
| **HydraPort** (`hydra`, `hirq`) | *(legacy fixed)* | **`$FF60–$FF63`**, **`$FF7E`** | 4-byte multiplexer + 1-byte W1C IRQ status (`Q0..Q7`): |
| — `$40` `hydra_discovery` (`info`) | — | `$FF60` head `$40` | Enumerates heads, versions, ASCII info, and claimed `Q` mask |
| — `$41` `e1_info` (`info`) | `$FF43–$FF44` | `$FF60` head `$41` | Write `$A5` to `HYDRA_CS`, poll `1`, stream from `HYDRA_D0` |
| — `$42` `e1_rtc` (`clock2_e1`) | `$FFC0–$FFC7` | `$FF60` head `$42` | Atomic 8-byte wall-clock snapshot, 4× 16-bit `LDD` reads |
| — `$43` `e1_audio` (`click`, `vi`, `tetris`, `zm`, `term`, `fn*`) | `$FF41–$FF42` | `$FF60` head `$43` | `HYDRA_CS` = control (bit 0 click, bit 7 raw arrows); `HYDRA_D0` = SN76489 |
| — `$44` `hydradsk` (`boot_emu`, `hydradsk`) | `$FF80–$FF86` (`emudsk`) | `$FF60` head `$44` | Non-blocking FIFO (`$10`/`$11`/`$12`), 128× 16-bit `LDD`/`STD` |
| GIME / MMU / Palette / Vectors | `$FF90–$FF93`, `$FFA0–$FFAF`, `$FFF0–$FFFF` | `$FF90–$FFBF`, `$FFF0–$FFFF` | `gerbil_gime` (256 KB SRAM) on `coco2`; real CoCo 3 motherboard under `gerbil_io` on `coco3` |

## Hardware Adaptations in `modules/`

1. **Strict Motorola 6809E (`--6809 -DH6309=0`):** All kernel, driver, utility, FujiNet, and C modules compile strictly for `MC6809E` (no 6309 opcodes).
2. **`rel.asm` (SAM `$FFD8` 0.895 MHz):** Keeps SAM `R1=0` (`$FFD8`) instead of `$FFD9` so a 16KB CoCo 2 preserves VDG refresh and keeps its `MC6809E` within spec. Exact `$130`-byte image size (`$ED00..$EE2F`).
3. **`boot_emu.asm`, `hydradsk.asm` & `hydradskdesc.asm` (HydraPort `$44` Non-Blocking 16-bit FIFO `HydraDsk`):** Claims head `$44` at `$FF60`, writes the 4-byte `[drive, LSN2..0]` header, issues `$10`/`$11`/`$12`, releases HydraPort between status polls so 60 Hz VSYNC & ACIA IRQs stay responsive during USB VFS I/O, and transfers 256-byte sectors via 128× `LDD`/`STD` on `$FF62–$FF63`.
4. **`clock.asm` & `clock2_e1.asm` (CoCo `PIA0` 60 Hz VSYNC `_IRQ` + HydraPort `$42` RTC):** Enables motherboard `PIA0` CB1 60 Hz VSYNC `_IRQ` (`$FF03 = $35`), disables GIME VBORD IRQs (`$FF92 = $00`) to prevent double-ticks on CoCo 3, links `Clock2` (HydraPort `$42`), and calls `DoPoll` every tick to service `sc6850` (`/Term` at `$FF58`).
5. **`dwread_becker_to.asm`:** 6809 Becker `DWRead` with a ~1.75s safety timeout so an unplugged hat or stalled upstream HTTP server returns `E$Read` (`$F4`) instead of spinning forever with interrupts masked.
