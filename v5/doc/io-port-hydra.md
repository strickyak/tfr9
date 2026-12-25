# Proposal: HydraPort Multi-Headed I/O Specification (`$FF8A–$FF8F`)

> [!WARNING]
> **Address Range Under Reconsideration (2026-12-25):** Real CoCo 3 hardware testing (`957b7bd` vs. `8fcb0e9`, documented in [seated-but-unpowered-hat-problem.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/seated-but-unpowered-hat-problem.md) and [io-port-summary.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-summary.md)) showed that **`$FF80–$FF8F` suffers from `D4` (`0x10`) bus contention on real CoCo 3** (even with `SLENB#` asserted). `$FF8A–$FF8F` is therefore a **bad choice for real CoCo 3**; consider relocating HydraPort to **`$FF5A–$FF5F`** (inside `SCS#`) or **`$FF60–$FF67`** (external gap) pending MPI/Mini-MPI trade-off evaluation.

**Status:** Draft Proposal (base address under revision)  
**Address Window:** `$FF8A–$FF8F` (6-byte HydraPort window) + `$FF7E` (recommended 1-byte `InterruptFlagBits`, optional/relocatable)  
**Target Platforms:** TFR/911H, Centipede 32z (CoCo 1/2/3), and 6809/6309 emulators

---

## 1. Motivation

The CoCo 1/2/3 `$FF00–$FFFF` I/O page is crowded (see [io-port-summary.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-summary.md)). Rather than consuming a fresh fixed address range for every new virtual peripheral, **HydraPort** multiplexes up to **128 independent device "heads" (`HydraType` `64..191`)** behind a single **6-byte** CoCo-safe window at `$FF8A–$FF8F`.

Unlike naive multiplexed I/O schemes (where two drivers or an interrupt handler can silently clobber each other's selected device), HydraPort enforces **strict claim/free ownership in hardware**: any protocol violation immediately latches a **Hardware Fault**, turning subtle concurrency bugs into an instant, unmistakable failure.

---

## 2. Register Map (`$FF8A–$FF8F` + `$FF7E`)

| Address | Name | Access | Role |
|---|---|---|---|
| **`$FF7E`** *(recommended)* | `HYDRA_IF` | R / W1C | **InterruptFlagBits** — 1 bit per interrupting HydraPort device/channel. Read returns active interrupt bits; **write `1` bits to clear** specific interrupting conditions bitwise (writing `0` bits leaves those flags unchanged). |
| **`$FF8A`** | `HYDRA_SW` | R/W | **Switch / Claim port** — selects active `HydraType` (`64..191`) or frees (`0`). |
| **`$FF8B`** | `HYDRA_CS` | R/W | **Control / Status port** — head-specific command, flags, and ready/error status. |
| **`$FF8C`** | `HYDRA_D0` | R/W | **Data port 0** (MSB for big-endian 16/32-bit transfers). |
| **`$FF8D`** | `HYDRA_D1` | R/W | **Data port 1**. |
| **`$FF8E`** | `HYDRA_D2` | R/W | **Data port 2**. |
| **`$FF8F`** | `HYDRA_D3` | R/W | **Data port 3** (LSB for big-endian 16/32-bit transfers). |

### Why This Layout?
- **`$FF8A–$FF8F` is clean:** Unmapped on CoCo 1/2/3 motherboards (below GIME `$FF90`), outside MPI-banked `SCS#`, unused by legacy CoCo peripherals, and unclaimed by `e1` and every non-Hatvan `v5` target.
- **`$FF7E` (`HYDRA_IF`) sits in the `e1` spare byte:** Immediately readable by an IRQ/FIRQ dispatcher **without claiming `$FF8A`** first (`LDA $FF7E; BEQ not_hydra`). Using **write-1-to-clear (W1C)** eliminates read-modify-write races if a second HydraPort head raises its bit while the ISR is acknowledging the first. *(Legacy note: `$FF7E` is the spare byte below forbidden `$FF7F` Multi-Pak; it only overlaps a physical Tandy Speech/Sound Cartridge if one is installed in an MPI, so `$FF7E` is recommended as the default and relocatable if needed.)*
- **4-byte Data window (`$FF8C–$FF8F`):** Fits a 6809/6309 16-bit word (`LDD`/`STD`, `LDX`/`STX`), a 24-bit LSN/address, or a full 6309 32-bit quad (`LDQ`/`STQ`) in a single contiguous range.
- **Valid `HydraType` range (`64..191`, `$40..$BF`):**
  - Excludes `$00` (reserved for **Free**).
  - Excludes `$01..$3F` (catches stray small integers, booleans, and low-bit glitches).
  - Excludes `$C0..$FF` (catches signed negative bytes and `$FF` unmapped-bus / fault reads).
  - Conveniently spans uppercase ASCII (`'@'..'_'`, `$40..$5F`) if mnemonic head IDs are desired, while offering 128 total slots.

---

## 3. Switch Protocol & State Machine

HydraPort has three hardware states: **FREE**, **CLAIMED(`T`)**, and **FAULT**.

```mermaid
stateDiagram-v2
    [*] --> FREE : Hardware RESET#
    FREE --> CLAIMED : "Write $FF8A = T (64..191)"
    CLAIMED --> FREE : "Write $FF8A = 0"
    FREE --> FAULT : "Write $FF8A not in {0, 64..191}"
    CLAIMED --> FAULT : "Write $FF8A != 0 (double-claim or illegal value)"
    FAULT --> [*] : "Hardware RESET# only"
```

### Exact Rules for `HYDRA_SW` (`$FF8A`)

1. **Reset state:** On hardware `RESET#`, HydraPort starts in **FREE** (`HYDRA_SW == 0`).
2. **Claiming:** When in **FREE**, writing `T` with **`64 <= T <= 191` (`$40..$BF`)** claims the HydraPort and routes `$FF8B..$FF8F` to head `T`.
3. **Freeing:** When in **CLAIMED**, writing **`0` (`$00`)** releases the HydraPort and returns to **FREE**.
4. **Double-claim → Hardware Fault:** Once **CLAIMED**, the port **must** be freed (`0`) before another claim can be made. Writing *any* non-zero value (including re-writing the same `T`, another valid `T2`, or an out-of-range byte) while **CLAIMED** immediately triggers **Hardware Fault**.
5. **Out-of-range write → Hardware Fault:** Writing any value outside `{0} ∪ [64..191]` (i.e., `1..63` or `192..255`) in *any* state immediately triggers **Hardware Fault**.
6. **Reading `HYDRA_SW` (`$FF8A`):**
   - In **FREE**: returns `$00`.
   - In **CLAIMED(`T`)**: returns `T` (`$40..$BF`) — always the latest value written.
   - In **FAULT**: returns `$FF`.

### Hardware Fault Behavior

Once a **Hardware Fault** occurs:
- It is **sticky (latched)** until a full hardware `RESET#` / firmware restart; software cannot clear it by writing `$FF8A`.
- **All HydraPort devices immediately cease operating** — further writes to `$FF8A..$FF8F` are ignored (no device side effects occur), and HydraPort de-asserts any pending interrupt line / clears `$FF7E` (no further HydraPort interrupts are raised).
- **All reads from `$FF8A..$FF8F` return `$FF`.** (Because `$FF` is never a valid `FREE` or `CLAIMED` value, software can unambiguously detect a fault by checking `LDA $FF8A; INCA; BEQ fault`.)
- **Emulators and RP2350B firmware diagnostics** may immediately panic, halt, or log the fault context (e.g., previous `HydraType`, offending write value, and recent bus-cycle PC history).

---

## 4. Interrupt Safety & Concurrency Rules

Because HydraPort is a single shared bus window across all 128 heads:

1. **Mask interrupts around every HydraPort transaction:** Whenever there is any possibility that an `IRQ`/`FIRQ` handler or an OS preemptive scheduler (such as NitrOS-9's clock tick) could use HydraPort or switch threads, code **must** disable interrupts before claiming and restore `CC` after freeing:

   ```asm
   ; Safe 6809/6309 HydraPort critical section
   HYDRA_SW  EQU $FF8A
   HYDRA_CS  EQU $FF8B
   HYDRA_D0  EQU $FF8C

   USE_HEAD:
           PSHS    CC              ; save current IRQ/FIRQ mask
           ORCC    #$50            ; disable IRQ and FIRQ
           LDA     #MY_HEAD        ; 64..191 ($40..$BF)
           STA     HYDRA_SW        ; claim HydraPort
           ; ... short read/write sequence on HYDRA_CS / HYDRA_D0..D3 ...
           CLR     HYDRA_SW        ; free HydraPort (write 0)
           PULS    CC              ; restore prior interrupt mask
           RTS
   ```

2. **Keep claims short and leaf-level:** Do not invoke OS system calls (`SWI2`), blocking waits, or arbitrary callbacks while holding a HydraPort claim. If a head requires asynchronous work (e.g. disk I/O or network fetch), submit the request in one short claim, free the port, wait/yield, and poll/collect the result in a subsequent claim.
3. **Re-entrancy detection for free:** If a driver accidentally leaves interrupts enabled and an ISR (or another preempted process) tries to claim HydraPort while it is already claimed, the second `STA $FF8A` immediately trips **Hardware Fault** instead of silently corrupting device state.
4. **Interrupt Dispatch via `HYDRA_IF` (`$FF7E`):**
   - Because `HYDRA_IF` is outside `$FF8A–$FF8F`, an IRQ/FIRQ handler can inspect pending HydraPort interrupts in one instruction without touching `$FF8A`, and acknowledge individual sources atomically via write-1-to-clear (W1C):

   ```asm
   HYDRA_IF  EQU $FF7E

   HYDRA_ISR:
           LDA     HYDRA_IF        ; read active interrupt flag bits (no claim needed)
           BEQ     NOT_HYDRA       ; 0 -> not a HydraPort interrupt
           BITA    #BIT_MY_DEV     ; check our device's assigned bit
           BEQ     NEXT_DEV
           LDA     #BIT_MY_DEV
           STA     HYDRA_IF        ; W1C: clear ONLY our bit (leaves other bits intact!)
           ; Interrupts are already masked inside IRQ/FIRQ: safe to claim $FF8A briefly
           LDA     #MY_HEAD
           STA     HYDRA_SW
           ; ... service device via HYDRA_CS / HYDRA_D0..D3 ...
           CLR     HYDRA_SW        ; free HydraPort before returning
   ```

   - **Caution:** If an IRQ handler services HydraPort while an unmasked `FIRQ` handler can *also* touch HydraPort, mask `FIRQ` (`ORCC #$40`) before claiming `$FF8A` inside the IRQ handler (or forbid FIRQ handlers from claiming HydraPort).
5. **Centipede 32z `SLENB#` note:** On a real CoCo 1/2/3, `$FF8A–$FF8F` and `$FF7E` are unmapped on the motherboard, so writes have zero motherboard side effects and reads drive `D0..D7` directly without needing `SLENB#` (fast path at both 0.895 MHz and 1.79 MHz).

---

## 5. Proposed `HydraType` Allocation (`64..191` / `$40..$BF`)

A suggested partitioning of the 128 head IDs so core platform heads, legacy-compatible heads, and experimental user heads never collide:

| `HydraType` Range | Hex | Allocation |
|---|---|---|
| **`64`** | `$40` | **Hydra Registry / Discovery Head** — probe whether HydraPort is present, read spec version, query whether a given `HydraType` is installed, and read fault/diagnostics metadata. |
| **`65..95`** | `$41..$5F` | **Core `tfr9` System Heads** — e.g. Info/Telemetry, RTC, Block/VFS storage, Console/Logging, High-Res Timer/RNG, Audio, Network/FujiNet. |
| **`96..127`** | `$60..$7F` | **OS-Specific / Driver Heads** — e.g. NitrOS-9, Fuzix, BASIC extensions. |
| **`128..175`** | `$80..$AF` | **Reserved for future standard heads**. |
| **`176..191`** | `$B0..$BF` | **Experimental / Private / User-Defined Heads** (guaranteed never assigned by standard firmware). |

### Discovery Idiom (Head `$40`)
Having head **`$40`** (`64`) always present whenever HydraPort is enabled gives guest software a clean, fault-free way to detect HydraPort and check which optional heads exist:
1. Check `LDA $FF8A`: if `$FF`, HydraPort is absent or in Hardware Fault; if `$00`, HydraPort is present and free.
2. Under `ORCC #$50`: claim `$40`, read magic/version from `$FF8C..$FF8F`, query head bitmask/presence, then `CLR $FF8A`.

---

## 6. Firmware Implementation Sketch (RP2350B Core 1)

HydraPort maps cleanly onto Core 1's `IN_RAM` I/O dispatch table with **zero flash calls** and minimal SRAM cost:

- `static HydraHead* g_hydra_heads[128]` (or compact struct table of `read_cs/write_cs/read_d/write_d` function pointers in SRAM — ~2 KB total, or a switch/index table).
- `static byte g_hydra_sw = 0;` and `static bool g_hydra_fault = false;`
- On `write($FF8A, d)`:
  - If `g_hydra_fault`: ignore.
  - Else if `d == 0`: handle free (see Open Question #1 below).
  - Else if `g_hydra_sw == 0 && d >= 64 && d <= 191`: `g_hydra_sw = d;` (optionally call head's `on_claim()`).
  - Else: `g_hydra_fault = true;` and record `(g_hydra_sw, d)` for Core 0 diagnostic logging / emulator panic.
- On `read($FF8A..$FF8F)`:
  - If `g_hydra_fault`: return `0xFF`.
  - If `$FF8A`: return `g_hydra_sw`.
  - Else dispatch to `g_hydra_heads[g_hydra_sw - 64]` (see Open Questions #2–#3).

---

## 7. Open Design Questions to Finalize

Before implementing HydraPort in `v5`, a few edge cases should be explicitly decided:

1. **Freeing when already Free (`Write $FF8A = 0` while `HYDRA_SW == 0`):**
   - *Option A (Strict):* Double-free triggers **Hardware Fault** (catches mismatched release bugs).
   - *Option B (Idempotent):* Allowed as a no-op (lets startup/init routines safely run `CLR $FF8A` without checking current state).
2. **Accessing `$FF8B..$FF8F` while Free (`HYDRA_SW == 0`):**
   - *Option A (Strict):* Any read or write to `$FF8B..$FF8F` while unclaimed triggers **Hardware Fault** (catches drivers that forgot to claim!).
   - *Option B (Benign):* Reads return `$FF` (or `$00`), writes are ignored.
3. **Claiming a valid `HydraType` (`64..191`) that has no head installed:**
   - *Option A (Fault):* Claiming an uninstalled head triggers **Hardware Fault** (requires checking Registry head `$40` first).
   - *Option B (No-device response):* Claim succeeds (`$FF8A` reads back `T`), `$FF8B..$FF8F` read `$FF` and ignore writes until freed (`0`), allowing simple probe-by-claim without faulting.
4. **Resetting per-head state on Claim/Free vs. Persistent Head State:**
   - Should a head's internal state (e.g., an open stream offset or queued bytes) persist across `Free` → `Claim` cycles (recommended, so multi-step operations can release the port between chunks), with an explicit reset bit in `HYDRA_CS` (`$FF8B`)?
5. **Single-byte `HYDRA_CS` convention:**
   - Should we standardize common status bits in `$FF8B` across all heads (for example: bit 7 = `BUSY`, bit 6 = `ERROR`, bit 0 = `RX_READY`, bit 1 = `TX_READY`)?
6. **Assigning the 8 bits of `HYDRA_IF` (`$FF7E`):**
   - Should the 8 bits of `$FF7E` be statically assigned to the highest-priority interrupting heads (e.g., bit 0 = Timer, bit 1 = Console/ACIA RX, bit 2 = Network/Becker RX, bit 3 = Block/DMA done, ..., bit 7 = shared/overflow bit queried via Registry head `$40`), or dynamically allocated via the Registry head `$40`? Also confirm whether `$FF7E` reads `$00` (no spurious IRQ storm) or `$FF` during Hardware Fault.
