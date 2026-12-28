# Proposal: HydraPort Multi-Headed I/O Specification (Christmas Proposal)

**Status:** Draft Proposal (aligned with the Christmas Proposal in [io-port-summary.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-summary.md))  
**Address Window:** 4-byte HydraPort window via `hydra=<ff60..ff7a>` (default **`$FF60–$FF63`**) + 1-byte non-multiplexed IRQ register via `hirq=<ff60..ff7e>` (default **`$FF7E`**)  
**Target Platforms:** TFR/911H, Centipede 32z (CoCo 1/2/3), and 6809/6309 emulators

> [!NOTE]
> **Why `$FF60–$FF7E` instead of `$FF8A–$FF8F` or `$FF7F` MPI slots?**
> 1. Real CoCo 3 hardware testing (`957b7bd` vs. `8fcb0e9`, see [seated-but-unpowered-hat-problem.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/seated-but-unpowered-hat-problem.md)) showed active `D4` (`0x10`) bus contention inside `$FF80–$FF8F`, ruling out the earlier `$FF8A–$FF8F` draft range.
> 2. Managing hardware-switch and runtime `$FF7F` Multi-Pak slot combinations quickly becomes error-prone once multiple cartridges are involved. Placing HydraPort and `hirq` in the unbanked **`$FF60–$FF7E`** window makes them **always available across all MPI slots**, stays inside buffered-MPI `DBEN` (`$FF40–$FF7F`) and strictly below forbidden `$FF7F`, and lets `v5`'s `IoMap::Claim` catch address conflicts automatically.

---

## 1. Motivation

The CoCo 1/2/3 `$FF00–$FFFF` I/O page is crowded (see [io-port-summary.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-summary.md)). Rather than consuming a fresh fixed address range for every new virtual peripheral — or spending 8 dedicated bytes on a once-per-minute RTC — **HydraPort** multiplexes up to **128 independent device "heads" (`HydraType` `64..191` / `$40..$BF`)** behind a compact **4-byte** window, paired with a **1-byte** non-multiplexed IRQ flag register (`hirq`).

Unlike naive multiplexed I/O schemes (where two drivers or an interrupt handler can silently clobber each other's selected device), HydraPort enforces **strict claim/free ownership in hardware**: any protocol violation immediately latches a **Hardware Fault**, turning subtle concurrency bugs into an instant, unmistakable failure.

---

## 2. Configuration & Register Map (`hydra=ff60`, `hirq=ff7e`)

### `.pak` / Tcl Arguments

- **`hydra=<hex>`** — selects the base address of the **4 contiguous HydraPort registers**.
  - **Default:** `hydra=ff60` (`$FF60–$FF63`).
  - **Valid range:** any hex address from **`ff60` to `ff7a`** (inclusive). The upper bound `ff7a` places the 4 bytes at `$FF7A–$FF7D`, leaving `$FF7E` free for default `hirq=ff7e` and staying strictly below forbidden `$FF7F`.
- **`hirq=<hex>`** — selects the single byte address for **Hydra IRQ flags (`Q0..Q7`)**.
  - **Default:** `hirq=ff7e` (`$FF7E`).
  - **Valid range:** any single byte in **`ff60..ff7e`** that does not overlap `hydra` or any other claimed device.
- **Conflict checking:** Both `hydra` (`base..base+3`) and `hirq` (`addr..addr`) are registered through `IoMap::Claim`, so overlapping `hydra`, `hirq`, Orchestra-90 (`$FF7A–$FF7B`), Deluxe RS-232 (`$FF68–$FF6B`), or any other enabled device is rejected immediately at boot/configuration time.

### Register Layout

| Offset / Default | Name | Access | Role |
|---|---|---|---|
| **`base+0`** (`$FF60`) | `HYDRA_SW` | R/W | **Switch / Claim port** — selects active `HydraType` (`64..191` / `$40..$BF`) or frees (`0`). |
| **`base+1`** (`$FF61`) | `HYDRA_CS` | R/W | **Control / Status port** — head-specific command, flags, and ready/error status. |
| **`base+2`** (`$FF62`) | `HYDRA_D0` | R/W | **Data port 0** (MSB for big-endian 16-bit `LDD`/`STD` transfers). |
| **`base+3`** (`$FF63`) | `HYDRA_D1` | R/W | **Data port 1** (LSB for big-endian 16-bit `LDD`/`STD` transfers). |
| **`hirq`** (`$FF7E`) | `HYDRA_IRQ` | R / W1C | **Non-multiplexed IRQ flags (`Q0..Q7`)** — bit 0 = `Q0` (`$01`) .. bit 7 = `Q7` (`$80`). **Read** returns which combination of `Q0..Q7` is firing; **write** acknowledges and turns off the corresponding `1` bits bitwise (`0` bits unchanged). |

### Why This Layout?
- **`$FF60–$FF63` is the cleanest unbanked gap:** Below Deluxe RS-232 (`$FF68–$FF6B`), below `e1` / Orchestra-90 (`$FF70–$FF7B`), below Tandy Speech/Sound Cartridge (`$FF7D–$FF7E`), and outside `$FF80–$FF8F`. *(Hardware verified 2026-12-27 on real CoCo 3 + FujiNet Hat `z201`: `info` at `$FF60–$FF61` and `rtc` at `$FF62–$FF69` passed with **0 errors / 0 `D4` flips** at both **0.895 MHz** and **1.79 MHz** double-speed!)*
- **2-byte Data window (`HYDRA_D0:D1`):** Keeps the entire HydraPort to just **4 bytes** while still supporting fast 6809/6309 16-bit transfers (`LDD`/`STD`, `LDX`/`STX`) for streaming heads (`e1_rtc`, `e1_info`, `hydradsk`, `acia`).
- **Non-multiplexed `hirq` (`Q0..Q7`):** NitrOS-9's native `F$IRQ` polling table (`IOMan`/`Clock`) can check a device's assigned `Q` bit directly at `hirq` **without claiming `HYDRA_SW`**. Write-1-to-clear (`W1C`) acknowledges only the serviced bit(s) without read-modify-write races.
- **Conflict-checked `Q` numbers:** Each Hydra device that uses a non-multiplexed IRQ is configured with its `Q` number (`Q0..Q7`). Firmware enforces a `Q`-bit ownership check (parallel to `IoMap::Claim`) so two enabled devices can never collide on the same `Q` bit.
- **Valid `HydraType` range (`64..191`, `$40..$BF`):**
  - Excludes `$00` (reserved for **Free**).
  - Excludes `$01..$3F` (catches stray small integers, booleans, and low-bit glitches).
  - Excludes `$C0..$FF` (catches signed negative bytes and `$FF` unmapped-bus / fault reads).

---

## 3. Switch Protocol & State Machine

HydraPort has three hardware states: **FREE**, **CLAIMED(`T`)**, and **FAULT**.

```mermaid
stateDiagram-v2
    [*] --> FREE : Hardware RESET#
    FREE --> FREE : "Write HYDRA_SW = 0 (idempotent no-op)"
    FREE --> CLAIMED : "Write HYDRA_SW = T (64..191)"
    CLAIMED --> FREE : "Write HYDRA_SW = 0"
    FREE --> FAULT : "Write HYDRA_SW not in {0, 64..191} OR any R/W of CS/D0/D1"
    CLAIMED --> FAULT : "Write HYDRA_SW != 0 (double-claim or illegal value)"
    FAULT --> [*] : "Hardware RESET# only"
```

### Exact Rules for `HYDRA_SW` (`base+0`, default `$FF60`)

1. **Reset state:** On hardware `RESET#`, HydraPort starts in **FREE** (`HYDRA_SW == 0`).
2. **Claiming:** When in **FREE**, writing `T` with **`64 <= T <= 191` (`$40..$BF`)** claims the HydraPort and routes `base+1..base+3` (`HYDRA_CS`, `HYDRA_D0`, `HYDRA_D1`) to head `T`.
   - **Uninstalled valid head (no-device response):** Claiming a valid `T` (`64..191`) that has no head installed succeeds (`HYDRA_SW` reads back `T`); reads from `HYDRA_CS`, `HYDRA_D0`, and `HYDRA_D1` return **`$FF`**, and writes to those three ports are ignored until freed (`0`).
3. **Freeing (idempotent):** Writing **`0` (`$00`)** returns **CLAIMED** to **FREE**, and is a benign **no-op** when already **FREE** (so startup/cleanup code may safely execute `CLR HYDRA_SW`).
4. **Access while Free → Hardware Fault (strict):** Any read or write to `HYDRA_CS`, `HYDRA_D0`, or `HYDRA_D1` while in **FREE** immediately triggers **Hardware Fault** (catches drivers that forgot to claim).
5. **Double-claim → Hardware Fault:** Once **CLAIMED**, the port **must** be freed (`0`) before another claim can be made. Writing *any* non-zero value (including re-writing the same `T`, another valid `T2`, or an out-of-range byte) while **CLAIMED** immediately triggers **Hardware Fault**.
6. **Out-of-range write → Hardware Fault:** Writing any value outside `{0} ∪ [64..191]` (i.e., `1..63` or `192..255`) in *any* state immediately triggers **Hardware Fault**.
7. **Reading `HYDRA_SW`:**
   - In **FREE**: returns `$00`.
   - In **CLAIMED(`T`)**: returns `T` (`$40..$BF`) — always the latest value written.
   - In **FAULT**: returns `$FF`.

### Hardware Fault Behavior

Once a **Hardware Fault** occurs:
- It is **sticky (latched)** until a full hardware `RESET#` / firmware restart; software cannot clear it by writing `HYDRA_SW`.
- **All HydraPort devices immediately cease operating** — further writes to `base+0..base+3` are ignored (no device side effects occur), and HydraPort de-asserts any pending interrupt line / clears `hirq` so no further HydraPort interrupts are raised.
- **All reads from `base+0..base+3` return `$FF`.** (Because `$FF` is never a valid `FREE` or `CLAIMED` value, software can unambiguously detect a fault via `LDA HYDRA_SW; INCA; BEQ fault`.)
- **Emulators and RP2350B firmware diagnostics** may immediately panic, halt, or log the fault context (previous `HydraType`, offending write value, and recent bus-cycle PC history).

---

## 4. Interrupt Safety & Concurrency Rules

Because HydraPort is a single shared 4-byte window across all 128 heads:

1. **Mask interrupts around every HydraPort transaction:** Whenever there is any possibility that an `IRQ`/`FIRQ` handler or an OS preemptive scheduler (such as NitrOS-9's clock tick) could use HydraPort or switch threads, code **must** disable interrupts before claiming and restore `CC` after freeing:

   ```asm
   ; Safe 6809/6309 HydraPort critical section (default hydra=ff60)
   HYDRA_SW  EQU $FF60
   HYDRA_CS  EQU $FF61
   HYDRA_D0  EQU $FF62
   HYDRA_D1  EQU $FF63

   USE_HEAD:
           PSHS    CC              ; save current IRQ/FIRQ mask
           ORCC    #$50            ; disable IRQ and FIRQ
           LDA     #MY_HEAD        ; 64..191 ($40..$BF)
           STA     HYDRA_SW        ; claim HydraPort
           ; ... short read/write sequence on HYDRA_CS / HYDRA_D0..D1 ...
           CLR     HYDRA_SW        ; free HydraPort (write 0)
           PULS    CC              ; restore prior interrupt mask
           RTS
   ```

2. **Keep claims short and leaf-level:** Do not invoke OS system calls (`SWI2`), blocking waits, or arbitrary callbacks while holding a HydraPort claim. If a head requires asynchronous work (e.g. disk I/O), submit the request in one short claim, free the port, wait/yield, and collect the result in a subsequent claim.
3. **Re-entrancy detection for free:** If a driver accidentally leaves interrupts enabled and an ISR (or preempted process) tries to claim HydraPort while it is already claimed, the second `STA HYDRA_SW` immediately trips **Hardware Fault** instead of silently corrupting device state.
4. **Non-multiplexed IRQ Dispatch via `hirq` (`$FF7E`, `Q0..Q7`):**
   - An IRQ/FIRQ handler (including NitrOS-9's native `F$IRQ` polling table) inspects `hirq` directly without claiming `HYDRA_SW`, and clears only its own `Qn` bit via write-1-to-clear (`W1C`):

   ```asm
   HYDRA_IRQ EQU $FF7E             ; default hirq=ff7e
   Q0_BIT    EQU $01               ; e.g. acia0 default IRQ bit

   ACIA0_ISR:
           LDA     HYDRA_IRQ       ; read firing Q0..Q7 bitmask (no claim needed)
           BITA    #Q0_BIT         ; is our Q bit firing?
           BEQ     NOT_OURS
           LDA     #Q0_BIT
           STA     HYDRA_IRQ       ; W1C: acknowledge ONLY Q0 (leaves Q1..Q7 intact)
           ; Interrupts are masked in ISR (add ORCC #$40 if FIRQ can also use Hydra):
           LDA     #$50            ; acia0 head ID
           STA     HYDRA_SW        ; claim HydraPort
           ; ... read RX byte(s) from HYDRA_D0/D1, check HYDRA_CS ...
           CLR     HYDRA_SW        ; free HydraPort before returning
   ```

   - **Caution:** If an `IRQ` handler claims HydraPort while an unmasked `FIRQ` handler can *also* touch HydraPort, mask `FIRQ` (`ORCC #$40`) before claiming `HYDRA_SW` inside the `IRQ` handler (or forbid `FIRQ` handlers from claiming HydraPort).
5. **Centipede 32z `SLENB#` note:** On a real CoCo 1/2/3, `$FF60–$FF7E` is unmapped on the motherboard and inside buffered-MPI `DBEN`, so writes have zero motherboard side effects and reads drive `D0..D7` directly without needing `SLENB#`.

---

## 5. Head ID Registry (`64..191` / `$40..$BF`)

All 128 valid head IDs (`$40..$BF`) form a **single flat address space** — there is no rigid sub-range partitioning, with one fixed exception: **`$40` is permanently reserved for `hydra_discovery`**. New heads are assigned directly in the registry below.

| Head ID (Hex) | Dec | Name | Default `hirq` Bit | Description |
|---|---:|---|---|---|
| **`$40`** | 64 | `hydra_discovery` | *(none)* | **Always present when HydraPort is enabled.** Read claimed `hirq` (`Q0..Q7`) bitmap, query presence/version of any ID (`32..191`), and stream optional NUL-terminated ASCII device info. |
| **`$41`** | 65 | `e1_info` | *(none)* | Firmware/board diagnostic text stream (replaces fixed `$FF7C–$FF7D`). |
| **`$42`** | 66 | `e1_rtc` | *(none)* | 8-byte binary wall-clock RTC stream (`century..sec`, replaces fixed `$FF72–$FF79`). |
| **`$43`** | 67 | `e1_audio` | *(none)* | SN76489 PSG data + keyclick/bell/raw-arrow control (replaces fixed `$FF70–$FF71`). |
| **`$44`** | 68 | `hydradsk` | *(none)* | **HydraDsk** (or `HyDsk` in size-constrained OS-9 binaries): HydraPort-multiplexed virtual hard disk (4-byte header + 256-byte FIFO protocol, distinct from legacy `$FF80–$FF86` `EmuDsk`). |
| **`$50`** | 80 | `acia0` | **`Q0` (`$01`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 0 (e.g. NitrOS-9 `/Term`). |
| **`$51`** | 81 | `acia1` | **`Q1` (`$02`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 1. |
| **`$52`** | 82 | `acia2` | **`Q2` (`$04`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 2. |
| **`$53`** | 83 | `acia3` | **`Q3` (`$08`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 3. |
| **`$54`** | 84 | `acia4` | **`Q4` (`$10`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 4. |
| **`$55`** | 85 | `acia5` | **`Q5` (`$20`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 5. |
| **`$56`** | 86 | `acia6` | **`Q6` (`$40`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 6. |
| **`$57`** | 87 | `acia7` | **`Q7` (`$80`)** *(if IRQ enabled)* | Virtual MC6850 ACIA channel 7. |
| **`$60`** | 96 | `random` | *(none)* | **RP2350B Hardware TRNG byte stream.** `HYDRA_CS` always reads `$01` (`Not Busy`, `No Error`, `Data Ready`); each read from `HYDRA_D0` or `HYDRA_D1` returns the next random byte (16-bit `LDD` yields 2 bytes); writes to `CS`/`D0`/`D1` are ignored. |
| **`$61`** | 97 | `led25` | *(none)* | **GPIO 25 LED control (Centipede 32z & TFR/911H).** Default owner flashes 3× on RP2350B restart, then lights LED25 during IRQ/FIRQ/NMI handling (directly from generated IRQ/FIRQ/NMI pins on TFR/911H; heuristically from `$FFF6–$FFFD` vector fetch to `RTI` / saved-`CC` pop on Centipede 32z). Claiming `$61` transfers exclusive ownership of GPIO 25 away from the default owner (persisting across `Free` → `Claim` until hardware `RESET#`). Writing `HYDRA_D0` or `HYDRA_D1` sets the LED to bit 0 (`1` = on, `0` = off); reading `D0`/`D1` returns the current `0`/`1` state; `HYDRA_CS` reads `$01` (writes ignored). |

> [!NOTE]
> **`acia0`..`acia7` (`$50..$57`) and `Q0..Q7`:** When interrupts are allowed for an ACIA head, `aciaN` defaults to `hirq` bit **`QN`** (`1 << N`). A device can be configured with a different `Q` number (or polled with no `Q` bit), and the firmware's `Q`-bit allocator verifies that no two active devices claim the same `Q` bit.

### Discovery Idiom (`$40` — `hydra_discovery`)

Having **`$40`** (`hydra_discovery`) always installed gives guest software a clean, fault-free way to detect HydraPort, check claimed IRQs, probe a single head, or enumerate all installed devices:

1. **Check presence/fault:** Read `HYDRA_SW`. If `$FF`, HydraPort is absent or in Hardware Fault; if `$00`, HydraPort is present and free.
2. **Claim `$40`** (with interrupts masked via `ORCC #$50`): resets `hydra_discovery` to its initial post-claim state.
3. **Optional — Read claimed `hirq` bitmap from `HYDRA_D0`:** Before writing to `HYDRA_D0`, reading `HYDRA_D0` returns an 8-bit bitmap showing which `hirq` bits (`Q0` = `$01` .. `Q7` = `$80`) are currently claimed by active devices (`1` = claimed, `0` = free).
4. **Query a head/device (`Write HYDRA_D0 = N`, with `32 <= N <= 191` / `$20..$BF`):**
   - Selects ID `N` and resets both the `HYDRA_D0` result and the `HYDRA_D1` ASCII stream cursor to byte 0.
   - **Read `HYDRA_D0`:** returns **`$00`** if head `N` is not present, **ASCII `'1'` (`$31`)** if head `N` is version 1, or another non-zero version byte (e.g. `'2'` / `$32`) for another version of that device.
   - **Optional — Read `HYDRA_D1` until `$00`:** streams the device's NUL-terminated ASCII human-readable name & info string one byte per read (immediately returns `$00` if not advertised or if head `N` is absent).
   - **Enumerate or query another head:** writing another number (`32..191`) to `HYDRA_D0` resets both `HYDRA_D0` and `HYDRA_D1` for the new query — no need to release and re-claim `$40` between queries.
5. **Free:** Write `0` (`CLR HYDRA_SW`) and restore `CC`.

```asm
; Probe head $42 (e1_rtc) and optionally read its ASCII info string into ,X
PROBE_RTC:
        PSHS    CC
        ORCC    #$50
        LDA     #$40            ; claim hydra_discovery
        STA     HYDRA_SW
        LDB     HYDRA_D0        ; (optional) B = claimed Q0..Q7 IRQ bitmap
        LDA     #$42            ; query e1_rtc (any ID 32..191)
        STA     HYDRA_D0        ; resets D0 version & D1 ASCII stream
        LDA     HYDRA_D0        ; A = 0 (absent), '1' ($31 = v1), or other version byte
        BEQ     PROBE_DONE      ; not present
INFO_LP:
        LDB     HYDRA_D1        ; stream optional ASCII name/info until NUL
        STB     ,X+
        BNE     INFO_LP
PROBE_DONE:
        CLR     HYDRA_SW        ; free HydraPort
        PULS    CC
        RTS                     ; A holds version byte (0 if absent)
```

---

## 6. Firmware Implementation Sketch (RP2350B Core 1)

HydraPort maps cleanly onto Core 1's `IN_RAM` I/O dispatch table with **zero flash calls** and minimal SRAM cost:

- Configuration state (set on Core 0 at launch, validated via `IoMap::Claim`):
  - `g_hydra_base` (`0xFF60..0xFF7A`, default `0xFF60`) → `IoClaim(g_hydra_base, g_hydra_base + 3, "hydra")`
  - `g_hirq_addr` (`0xFF60..0xFF7E`, default `0xFF7E`) → `IoClaim(g_hirq_addr, g_hirq_addr, "hirq")`
  - `uint8_t g_hirq_owner_mask` (8-bit `Q0..Q7` allocation mask: `ClaimHydraIrq(q_num, owner_name)` fails cleanly if bit `1u << q_num` is already claimed!).
- Core 1 SRAM state:
  - `static HydraHead* g_hydra_heads[128]` (indexed by `g_hydra_sw - 64`, with `read_cs/write_cs/read_d0/write_d0/read_d1/write_d1` handlers).
  - `static byte g_hydra_sw = 0;`
  - `static bool g_hydra_fault = false;`
  - `static volatile byte g_hirq_flags = 0;` (set atomically by heads raising their assigned `Qn`; cleared bitwise by `write(g_hirq_addr, d)` via `g_hirq_flags &= ~d`).
- On `write(g_hydra_base + 0, d)`:
  - If `g_hydra_fault`: ignore.
  - Else if `d == 0`: `g_hydra_sw = 0;` (idempotent — freeing while already free is a no-op).
  - Else if `g_hydra_sw == 0 && d >= 64 && d <= 191`: `g_hydra_sw = d;` (if head installed, optionally call `on_claim()`).
  - Else: `g_hydra_fault = true; g_hirq_flags = 0;` and record `(g_hydra_sw, d)` for Core 0 diagnostics / emulator panic.
- On `read/write(g_hydra_base + 1..3)`:
  - If `g_hydra_fault`: reads return `0xFF`, writes ignored.
  - Else if `g_hydra_sw == 0`: **strict Hardware Fault** (`g_hydra_fault = true; g_hirq_flags = 0;`, reads return `0xFF`).
  - Else if `g_hydra_heads[g_hydra_sw - 64] == nullptr`: reads return `0xFF`, writes ignored (no-device response).
  - Else dispatch to `g_hydra_heads[g_hydra_sw - 64]`.
- On `read(g_hydra_base + 0)`:
  - Returns `g_hydra_fault ? 0xFF : g_hydra_sw`.

---

## 7. Remaining Open Design Questions

*(Decided above: freeing when already free is a benign no-op; accessing `HYDRA_CS`/`D0`/`D1` while free triggers strict Hardware Fault; claiming an uninstalled valid `HydraType` `64..191` succeeds and reads back `$FF` on the 3 data/control ports.)*

1. **Persistent Head State across Claim/Free:**
   - Recommended: per-head internal state (stream cursor, FIFOs, command state) persists across `Free` → `Claim` cycles so multi-step operations can release the port between chunks, with an explicit reset bit in `HYDRA_CS` (note: `$40` `hydra_discovery` resets its own query state on Claim).
2. **Common `HYDRA_CS` status bit conventions:**
   - Should we standardize common bits in `HYDRA_CS` across heads (e.g., bit 7 = `BUSY`, bit 6 = `ERROR`, bit 0 = `RX_READY`, bit 1 = `TX_READY`)?
3. **`hirq` read value during Hardware Fault:**
   - Confirm that `hirq` reads `$00` during Hardware Fault (preventing a spurious IRQ storm while `HYDRA_SW..HYDRA_D1` read `$FF`).
