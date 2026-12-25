# The "Seated But Unpowered" FujiNet Hat Problem

When a **FujiNet ESP32-DevKitC Hat** (`hat-fuji-40c` or `hat-fuji-41d`) is physically seated on header **J3/J1** of a **Centipede 32z** or **TFR/911H** without a USB cable plugged into the ESP32-DevKitC itself, the host board may fail to power the Hat — leaving the ESP32 completely dead while still showing electrical loading on the RP2350B GPIO pins.

---

## 1. Symptoms & Diagnostic Signature

### What You See in Practice
- The host board (Centipede 32z or TFR/911H) boots normally and responds over `/dev/ttyACM*`.
- Launching `jamesbrown.pak` or `coco*-hdbdos-becker.pak hat run=fuji` times out talking to FujiNet (no 921,600-baud UART reply on GPIO 12/13; HDB-DOS's 2-second `DWRead` timeout drops to `OK`).
- Plugging a **power-only USB cable** (5 V wall adapter, power bank, or PC port) into the ESP32-DevKitC's own USB port immediately brings the Hat to life!

### Exact `rp2350b` / `--just-diagnose-fujinet` Electrical Signature
| Pin (RP2350B) | Hat Signal (`J1`) | Seated, **Unpowered** (`+3.3V = 0 V`) | Seated, **Powered** (`+3.3V = 3.3 V`) |
|---|---|---|---|
| **GP10** | `J1-5` (`H10CD` ← `R5` 1 K ← ESP32 `IO22` + 10 K pull-up) | **`PULLDN`** | **`PULLUP`** |
| **GP12** | `J1-9` (`H12` → ESP32 `IO33` UART1 RX) | **`PULLDN`** | **`PULLUP`** |
| **GP13** | `J1-11` (`H13` ← ESP32 `IO21` UART1 TX) | **`HI_Z`** | **`DRV_HIGH`** (`<- ESP32 IO21`) |

**Why `GP10` and `GP12` read `PULLDN` when unpowered:**
When the Hat's `+3.3V` rail is at **0 V**, the Hat's 10 K pull-up resistors (`R6`–`R15`) and the unpowered ESP32's internal ESD protection clamp diodes pull `IO22` (`GP10`) and `IO33` (`GP12`) **down toward GND** instead of up to 3.3 V.

*(Note: older `diagnose-rp2350b` / `becker.h` heuristics checked only `GP10 != HI_Z` and reported this state as `POWERED HAT WITH IDLE/UNBODGED TX (GP10=PULLDN, GP13=HI_Z)`. In reality, **`GP10=PULLDN` + `GP12=PULLDN` + `GP13=HI_Z`** is the classic signature of a **seated, unpowered Hat** — NOT a powered Hat with an unbodged TX pin!)*

---

## 2. Exact Power Path from the KiCad Schematics

Tracing `centipede-32z.kicad_pcb`, `tfr911h.kicad_pcb`, `hat-fuji-40c.kicad_pcb`, and `hat-fuji-41d.kicad_pcb`:

```text
Host USB-C (USB1) ──► VBUS ──► Host J3 pin 2
                                    │
                       (mating 2x10 header)
                                    ▼
                         Hat J1 pin 2 (/COCO_5V)
                                    │
                    D1 (PowerDI-123 Schottky, LCSC C110493)
                    pin 2 [small pad, Anode] ──► pin 1 [large pad, Cathode]
                                    │
                               Hat +5V
                                    │
                    Hat J2 pin 19 ──► ESP32-DevKitC U2 pin 19 (EXT_5V / 5V)
                                    │
                       ESP32-DevKitC onboard AMS1117-3.3 LDO
                                    │
                     ESP32 U2 pin 1 (3V3) ──► Hat J2 pin 1 (+3.3V)
                                    │
                  Hat +3.3V rail: ESP32, microSD (P2), LEDs (D2/D3), pull-ups (R6..R15)
```

**Important architectural details:**
1. **`J1 pin 4` (`3V3` from the host board) is intentionally `NC` (unconnected) on the Hat.** The Hat never draws 3.3 V from the host RP2350B regulator; it relies 100% on receiving 5 V on `J1 pin 2` and letting the ESP32-DevKitC's own 3.3 V regulator produce the Hat's `+3.3V` rail.
2. **On Centipede 32z, `J3 pin 2` is tied to `VBUS` (Centipede's USB-C 5 V), NOT `VSYS` / `Coco5V`.**
   - `Coco5V` (CoCo cartridge pin 9) feeds `D4` → `D5` → `VSYS`, while `D1` feeds `VBUS` → `VSYS` and blocks `VSYS` from back-feeding `VBUS`.
   - Therefore, if Centipede 32z is powered **only** from the CoCo cartridge slot (no USB-C plugged into Centipede), `J3 pin 2` (`VBUS`) is **0 V** and the Hat cannot be powered from the CoCo.
3. **The Hat's entire `+3.3V` rail depends on `J1 pin 2` → `D1` → `J2 pin 19` → ESP32 LDO.** Any single break or drop in that chain leaves the entire ESP32, microSD card, and pull-ups at 0 V.

---

## 3. Things to Check (10-Second Multimeter Procedure)

With the Hat seated on the host board, **USB-C plugged into the host board only** (nothing plugged into the ESP32-DevKitC), put your black multimeter lead on **`J1 pin 6` (`GND`)** and probe along the power chain in order:

| Step | Probe Point | Expected Voltage | If Wrong — Likely Cause |
|---|---|---|---|
| **1** | **`J1 pin 2`** (`/COCO_5V`, or small pad of `D1`) | **~4.8 – 5.0 V** | If **0 V**: Host board has no USB `VBUS` (powered only by CoCo), bad USB cable, or open solder joint on `J3 pin 2` / `J1 pin 2`. |
| **2** | **`D1` large pad** (Cathode) / **`J2 pin 19`** (`+5V`) | **~4.5 – 4.7 V** | If **0 V** while Step 1 is ~5 V: **`D1` (`C110493`, PowerDI-123) is rotated 180° (reversed polarity) or open/unpopulated!** *(PowerDI-123 180° rotation is a very common JLCPCB PCBA placement gotcha — verify the wide thermal tab is on the `+5V` / `J2-19` side and the narrow pad is on the `/COCO_5V` / `J1-2` side.)* |
| **3** | **ESP32-DevKitC `5V` pin** (module side of socket `J2`) | **~4.5 – 4.7 V** | If `J2 pin 19` has ~4.6 V but the ESP32's `5V` pin does not: **module pinout mismatch or 1-pin offset!** Note that `J2`/`J3` on the Hat are **20-pin** headers, while standard 38-pin ESP32-DevKitC modules have **19 pins per side** (`EXT_5V` = pin 19, leaving pin 20 empty — or shifted if inserted off by one pin). Also verify USB-C clone DevKitC pinouts, as some clones move `5V`/`VIN` or add an extra series diode. |
| **4** | **`J2 pin 1`** (`+3.3V`, ESP32 `3V3` pin) | **~3.3 V** | If `5V` is present at the ESP32 pin (~4.4–4.6 V) but `3V3` sags or brownout-resets during WiFi boot: **AMS1117-3.3 dropout margin.** The AMS1117-3.3 needs ~4.4–4.6 V minimum under 400 mA WiFi TX spikes; subtracting USB cable drop (~0.2 V) + `D1` Schottky drop (~0.35–0.45 V) from a weak 4.8 V USB port can starve the regulator even when `D1` is oriented correctly. |

---

## 4. Workaround vs. Hardware Fixes

### Immediate Workaround (No Soldering)
- Plug a **separate 5 V USB power cable** into the ESP32-DevKitC's own USB port (a power-only USB wall charger, power bank, or PC USB port works; a PC data cable on `/dev/ttyUSB0` is only needed for flashing, Genesis, or `--wipe-wifi`).
- Because `D1` on the Hat (when oriented normally) prevents Hat `+5V` from back-feeding `J1 pin 2` (`/COCO_5V`), powering the ESP32 directly via its own USB port is safe alongside the host board's USB-C cable.

### Permanent Hardware Inspection / Fixes
1. **Inspect `D1` (`C110493`, PowerDI-123) on `hat-fuji-40c` / `hat-fuji-41d`:**
   - Measure continuity / diode drop from `J1 pin 2` (anode) to `J2 pin 19` (cathode) in diode-test mode (~0.2–0.35 V forward, OL reverse).
   - If it conducts in the *reverse* direction (`J2 pin 19` → `J1 pin 2`), `D1` was placed 180° backwards during assembly and needs to be rotated (or removed and bridged if only one power source is used, though keeping a correctly oriented Schottky diode is strongly recommended to prevent back-feeding).
2. **Verify ESP32-DevKitC seating and `5V` pin alignment on `J2 pin 19`:**
   - Confirm pin 1 (`3V3`) aligns with `J2 pin 1` and `5V`/`EXT_5V` aligns with `J2 pin 19` (with `J2 pin 20` / `GND` unused on a 38-pin module).
3. **Check `VBUS` droop under load:**
   - If `D1` is correctly oriented and the ESP32 browns out during WiFi TX on a long/thin USB cable into Centipede/TFR911H, use a shorter/heavier USB-C cable on a direct PC port — or keep a dedicated USB power cable on the ESP32-DevKitC.
4. **Future firmware improvement (`becker.h` / `just_diagnose_fujinet.go`):**
   - Distinguish `GP10=PULLDN` (`SEATED BUT UNPOWERED HAT — check ESP32 USB power or Hat D1`) from `GP10=PULLUP` (`POWERED HAT`) so diagnostics immediately point users to the power chain rather than the `IO13 <-> IO21` bodge.

---

## 5. Controlled 4-State CoCo 3 Experiment (`z444444`) — `D1` Proof & `$FF80–$FF8F` `D4` Bus Contention

Follow-up testing on **2026-12-25** moved the exact same FujiNet Hat (`hat-fuji`, FW `v1.6.2-dev`, MAC `C8:F0:9E:36:EB:34`, 30.95 GB microSD) onto a real **CoCo 3** with Centipede 32z (`--id=z444444`, Pico ID `0563561B980D6058`) and ran a controlled 4-state experiment comparing two commits:

- **Commit `957b7bd`** — CoCo `jamesbrown` `EmuDsk` at **`$FF80–$FF86`** (outside `SCS#`) and `TermAcia` at **`$FF88–$FF89`**.
- **Commit `8fcb0e9`** — CoCo `jamesbrown` `EmuDsk` moved to **`$FF50–$FF56`** and `TermAcia` moved to **`$FF58–$FF59`** (both inside `SCS#` `$FF40–$FF5F`).

### Experimental Results (`OS9Boot` first 8,192 bytes dumped via `trace=writes` `/ram.bin`)

| Condition | Firmware / Disk Commit | Hat Seating & Power | `D4` (`0x10`) Flips / 8 KB | Clean Boots | Notes |
|---|---|---|---|---|---|
| **State (2)** | `957b7bd` (`$FF84`) | Hat seated, Hat USB-C **unplugged** (`z444444` USB-C `VBUS` ON) | **946** (100% `0x10`) | **0/4** | `rp2350b` reported **`FujiNet Hat: DETECTED`** (`GP10=PULLUP`, `GP12=PULLUP`, `GP13=DRV_HIGH`) — ESP32 powered over `J3-2 → D1 → EXT_5V`! |
| **State (1)** | `957b7bd` (`$FF84`) | Hat seated, Hat USB-C on **3rd power supply** (separate ground) | **191** (100% `0x10`) | ~1/5 | Symptoms: `NITROS9 6809 / FAILED`, hangs at `i2x`, or `WHAT?` in `startup` (`Init → Ynit`, `/Term → ?Term`). |
| **State (1) + `SLENB#`** | `957b7bd` + `0x300` `SLENB#` on `$FF80+` | Hat seated, 3rd power supply | **295** (100% `0x10`) | **0/3** | Asserting `SLENB#` in Phase 2 did **not** stop `$FF84` `D4` contention. |
| **State (1) + `4 mA`** | `957b7bd` + `4 mA` slow slew | Hat seated, 3rd power supply | Worse (`OS9Boot[:16]` failed) | **0/3** | Weaker RP2350 drive lost the `D4` tug-of-war even more often, while `coco3-nitros9-l2.pak` (`$FF4B` inside `SCS#`) still passed **51 KB @ 1.79 MHz with 0 errors** on the exact same `4 mA` UF2. |
| **State (3)** | `957b7bd` (`$FF84`) | Hat seated, Hat USB-C plugged into **same laptop** (shared ground) | **6** (100% `0x10`) | **0/4** | **32× fewer flips** than State (1) and **158× fewer** than State (2), but ~15 flips across 20 KB `OS9Boot` still failed CRC. |
| **State (4)** | `957b7bd` (`$FF84`) | **Hat physically removed** (`GPIO 10/12/13 HI_Z`) | **0** (`[]`) | **4/4 PASS** | `12 mA` RP2350 drive *barely* wins at `$FF84` with zero Hat load — zero margin. |
| **Inside `SCS#`** | **`8fcb0e9`** (`$FF50–$FF59`) | Hat seated, even in **State (1)** (3rd power supply!) | **0** | **5/5 PASS** | 4/4 `jamesbrown.pak` (`date`, `info`, `fnstatus`, `fnlisthosts`, `fnlistdevs`, `fnmount 0` all OK) + 1/1 `foggy-jamesbrown.pak`. |

### Additional Forensic Statistics from State (1) (`957b7bd`, `$FF84`, `12 mA`)
- **Single-bit signature:** 191/191 corrupted bytes in the first 8 KB had `XOR = 0x10` (`D4` flipped `0 → 1`); zero flips on any other data bit.
- **Exact FIFO cycle count:** An `emudsk_fifo_reads` counter confirmed every sector had exactly `256` `$FF84` reads (no missed or double-clocked cycles).
- **Strong data-pattern dependence:** `D4` flipped `0 → 1` primarily when `D3=1` and `D0/D1=1` (`0x89`: 90.9%, `0x8b`: 86.4%, `0x2b`/`0x4b`: 83.3%, `0x0b`: 73.1%, `0x0a`: 53.1%, `0x09`: 46.7%), and **0.0%** on `0x00` (0/496), `0x04` (0/598), `0x06` (0/792), `0x0c`, `0x0e`.
- **Clean elsewhere on the same bus:** CoCo 3 internal writes (`coco3-basic.pak` `$0400`, `KRN` `$0090–$009F`), `SCS#` reads (`$FF41–$FF42` Becker, `$FF4B` FDC, `$FF54` EmuDsk), and even `$FF7x` reads (`RtcPort` `$FF72–$FF79`, `InfoPort` `$FF7C–$FF7D` streaming `ID`/`512K`/`Kernel`/`Disks` containing `0x49`/`0x4b`/`0x6b`) had **zero** `D4` flips in State (1).

### Key Conclusions

1. **Hat diode `D1` is oriented correctly and working as intended:**
   - In **State (2)** on `z444444`, the exact same Hat powered up and ran cleanly with its own USB-C unplugged (`FujiNet Hat: DETECTED`), proving `D1` conducts forward from `J1 pin 2` (`/COCO_5V`) to `J2 pin 19` (`EXT_5V`).
   - Moving from **State (2)** → **State (3)** (plugging Hat USB-C into the laptop) dropped `$FF84` flips **158×** (`946 → 6`), proving `D1` cleanly handed the ESP32 load off from Centipede's `J3-2`/`GND` to the Hat's own USB-C rail.
   - The earlier "seated but unpowered" symptom on `z201` (`GP10=PULLDN, GP12=PULLDN, GP13=HI_Z`) was therefore **missing `VBUS` on `z201` `J3 pin 2`** (e.g., USB hub port power switched off while the CoCo 2 powered `z201` via `Coco5V` → `VSYS`, or an open joint on `z201` `J3-2`) — **not** a backwards `D1` on the Hat.
2. **Powering the Hat from the same laptop/hub as Centipede (State 3) is electrically cleanest:**
   - Even with `SCS#` giving full bus margin, a shared-ground laptop USB cable avoids pulling 200–350 mA WiFi TX spikes across Centipede's `J3/J1` pins, avoids the extra `D1` Schottky drop before the ESP32's `AMS1117-3.3` LDO, and avoids ground offset from a separate third power supply.
3. **Never place high-traffic real-CoCo-3 cartridge I/O in `$FF80–$FF8F`:**
   - `$FF80–$FF8F` sits in the GIME's reserved/ghosted decode window right below `$FF90–$FFBF` (fenced off by Tandy's CoCo 3 MPI PAL upgrade). Moving CoCo `jamesbrown` `EmuDsk`/`TermAcia` into `SCS#` (`$FF50–$FF59`, commit `8fcb0e9`) completely eliminated the `D4` contention.
