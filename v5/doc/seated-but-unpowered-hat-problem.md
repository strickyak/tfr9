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
