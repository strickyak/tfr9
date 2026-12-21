# Hardware Emulation Quick Reference (`tfr9/v5`)

A concise engineering reference for the four key emulated I/O devices on `tfr911h` and `centipede32z`: register maps, command/status codes, timing constraints, and **Snags for the Unwary** (grounded in both real silicon manuals and our v5 firmware).

**Cross-device port map summary (CoCo / v5 defaults):**

| Address | Floppy (WD1773) | M6850 ACIA | Becker Port | CoCoSDC |
|---|---|---|---|---|
| `$FF40` | Control Latch (W) | — | — | Control Latch (`$43` = SDC mode, `$00` = FDC) |
| `$FF41` | — | — | Status (R, `e1`) | — |
| `$FF42` | — | — | Data (R/W, `e1`) | Flash Data *(conflicts with Becker!)* |
| `$FF43` | — | — | — | Flash Control / Bank *(0..7)* |
| `$FF45–$FF46` | — | — | Status/Data (`tfr911h` `jamesbrown`) | — |
| `$FF48` | Command (W) / Status (R) | — | — | Command (W) / Status (R) |
| `$FF49` | Track (R/W) | — | — | Param 1 / Response 1 |
| `$FF4A` | Sector (R/W) | — | — | Param 2 / Response 2 / Data A (even) |
| `$FF4B` | Data (R/W) | — | — | Param 3 / Response 3 / Data B (odd / 8-bit) |
| `$FF88–$FF89` | — | Status/Ctrl, RX/TX *(default)* | — | — |
| `$FF14–$FF15` | — | Status/Ctrl, RX/TX (`tfr911h` `jamesbrown`) | — | — |
| `$FFD0–$FFD1` / `$FF60–$FF61` | — | Status/Ctrl, RX/TX (`fuzix`) | — | — |

---

## 1. Floppy Drive Controller (WD1773 / Tandy FD-502)

Firmware files: `firmware/lib/devices/floppy.h`, `firmware/lib/devices/floppy_geom.h`.

### Registers

| Address | Read | Write |
|---|---|---|
| `$FF40` | *(undefined / bus float)* | **Drive Control Latch** (FD-502 external latch, not part of WD1773) |
| `$FF48` | **Status Register** | **Command Register** |
| `$FF49` | **Track Register** | **Track Register** (0-based: `0..34/39/79`) |
| `$FF4A` | **Sector Register** | **Sector Register** (**1-based**: `1..18` DD, `1..10` SD 256B) |
| `$FF4B` | **Data Register** | **Data Register** (sector data byte, or target track for Seek) |

#### `$FF40` Drive Control Latch (Write-Only)

| Bit | Mask | Meaning |
|---:|---:|---|
| 7 | `$80` | **`HALTENA`** — Enable `HALT#` gating (stalls CPU until `DRQ` or `INTRQ`; auto-cleared on `INTRQ`/NMI) |
| 6 | `$40` | **Side 1 select** when bits 0–2 != 0; **Drive 3 select** when bits 0–2 == 0 |
| 5 | `$20` | **DDEN** — `1` = Double Density (MFM), `0` = Single Density (FM) |
| 4 | `$10` | **Write Precompensation** enable |
| 3 | `$08` | **Motor On** |
| 2 | `$04` | **Drive 2** select |
| 1 | `$02` | **Drive 1** select |
| 0 | `$01` | **Drive 0** select |

#### `$FF48` Command Codes (Write)

| Type | Opcode | Command | Notes |
|---:|---:|---|---|
| I | `$00–$0F` | **Restore** | Seek to Track 0 (`floppy_track = 0`) |
| I | `$10–$1F` | **Seek** | Seek to track number currently in Data Reg `$FF4B` |
| I | `$20–$3F` | **Step** | Repeat last step direction (bit 4 = update Track reg) |
| I | `$40–$5F` | **Step-In** | Increment Track reg if bit 4 (`$10`) set |
| I | `$60–$7F` | **Step-Out** | Decrement Track reg if bit 4 (`$10`) set |
| II | `$80–$9F` | **Read Sector** | Bit 4 = multi-sector, bit 3 = side compare, bit 2 = 15 ms settle, bit 1 = side value |
| II | `$A0–$BF` | **Write Sector** | Same option bits; bit 0 = deleted data mark |
| III | `$C0–$CF` | **Read Address** | Returns 6-byte ID field |
| III | `$E0–$EF` | **Read Track** | Raw track dump |
| III | `$F0–$FF` | **Write Track** | Format track (`DSKINI`) |
| IV | `$D0–$DF` | **Force Interrupt** | `$D0` terminates cleanly with no `INTRQ`; `$D8` fires `INTRQ` immediately |

#### `$FF48` Status Register (Read)

| Bit | Mask | Type I (Restore/Seek/Step) | Type II / III (Read/Write) |
|---:|---:|---|---|
| 7 | `$80` | Motor On | Motor On |
| 6 | `$40` | Write Protect | **Write Protect** |
| 5 | `$20` | Spin-Up complete | Record Type / Write Fault |
| 4 | `$10` | Seek Error | **Record Not Found (RNF)** |
| 3 | `$08` | CRC Error | **CRC Error** |
| 2 | `$04` | Track 0 (`1` at track 0) | **Lost Data** |
| 1 | `$02` | Index Pulse | **DRQ** (Data Request — byte ready in `$FF4B`) |
| 0 | `$01` | **BUSY** | **BUSY** |

### Timing Considerations

* **Real FD-502 transfer loop:** With `HALTENA` (`$FF40` bit 7) set, every CPU access to `$FF4B` is held off via `HALT#` until `DRQ` asserts (~32 µs/byte in MFM). After the 256th byte and 2-byte CRC (~64 µs later), `INTRQ` fires **`NMI#`**, which aborts the tight `LDA $FF4B / STA ,X+` loop and clears `HALTENA`.
* **Board difference (`tfr911h` vs `centipede32z`):**
  - On `centipede32z`, the CoCo motherboard clock cannot be stopped, so Core 1 asserts `HALT#` (`WantsHalt()`) while Core 0 performs VFS sector reads.
  - On `tfr911h`, `HALT#` has weak `R/W` pull-up issues on the socketed 6309, so Hamster simply pauses clocking during slow VFS transfers instead of asserting `HALT#`.
* **Core 1 vs Core 0:** Core 1 must never block or execute from Flash (`IN_RAM` only). On writes, Core 1 double-buffers all 256 bytes into `floppy_write_bufs[2][256]` and snapshots `(latch, track, sector)` at byte 256 before pushing `FG2BG_W_256` to Core 0.

### Snags for the Unwary

1. **`$FF40` is written *AFTER* `$FF48`!** Disk BASIC (`DSKCON`) and NitrOS-9 (`boot_1773`, `rb1773`) write the Read/Write command to `$FF48` *first*, then write drive/side/`HALTENA` to `$FF40` ~15–22 µs later. If Core 0 reads `floppy_latch` immediately upon receiving `FG2BG_FLOPPY_COMMAND`, it gets the previous sector's latch! (`floppy.h` waits up to 100 µs for `floppy_latch_written` on reads and snapshots `floppy_latch` at byte 256 on writes.)
2. **Synchronous NMI breaks HD6309 native mode (`MD.NM=1`)!** Firing `NMI#` on the exact bus cycle of byte 255's `$FF4B` read causes a 6309 in native mode to take NMI *after* `LDA $FF4B` and *before* `STA ,X+`, silently dropping the last byte of every sector. Delay NMI by a few cycles (`SCHEDULE_FLOPPY_READ_NMI()`), matching real hardware's CRC delay.
3. **`NMI#` is falling-edge-triggered:** `NMI#` must be released high before the next sector completes. Never queue NMI release behind a deep `FG2BG` trace FIFO—use a dedicated high-priority volatile flag (`nmi_pending` / `nmi_fuse`).
4. **Reading `$FF48` must clear `DRQ` (bit 1)** while keeping `BUSY` (bit 0). Disk BASIC `DSKCON` depends on this; leaving `DRQ` sticky freezes subsequent sector reads.
5. **Drive 3 vs Side 1 overloading:** `$FF40` bit 6 means Drive 3 *only* when bits 0–2 are all `0`, and means Side 1 otherwise. (Therefore Drive 3 on a stock FD-502 is single-sided only.)
6. **Sectors are 1-based (`1..18`), tracks are 0-based:** LSN 0 is Track 0, Side 0, **Sector 1**. Also watch for OS-9 mixed-density disks where Track 0 Side 0 has 10 sectors (`DD.SPT`) while all other tracks have 18 (`DD.TKS`).
7. **Idle `$FF4B` readback is a hardware probe:** NitrOS-9 `rb1773` writes a test pattern to `$FF4B` when idle and reads it back to detect controller presence. Always return `floppy_data` when `!floppy_in_read`.

---

## 2. Motorola MC6850 ACIA

Firmware files: `firmware/lib/devices/acia_term.h` (real 6850 semantics), `firmware/lib/devices/acia_tfr.h` (custom `turbo9sim` UART — see Snag #5!).

### Port Numbers in v5 (`firmware/engines/ports.tsv`)

| Target / OS | Status (R) / Control (W) | RX Data (R) / TX Data (W) |
|---|---:|---:|
| `flat65280`, `deep65280`, `coco3` NitrOS-9, Centipede `jamesbrown` | `$FF88` | `$FF89` |
| `tfr911h` `jamesbrown` | `$FF14` | `$FF15` |
| `fuzix` (`tfr911h` `multicomp09`) | `$FFD0` | `$FFD1` |
| `fuzix` (`centipede32z` `coco2`) | `$FF60` | `$FF61` |
| `turbo9os` / `turbolab` (`turbo9sim_acia`, **not** a 6850!) | `$FF02` (R/W) / `$FF03` (R/W) | `$FF01` (RX) / `$FF00` (TX) |

### Register Bitfields (Real MC6850)

#### Control Register (`Base + 0`, Write-Only)

| Bits | Mask | Field | Values |
|---|---:|---|---|
| 7 | `$80` | **RIE** (RX IRQ Enable) | `1` = assert `/IRQ` on `RDRF=1` (or `OVRN=1` / `/DCD` rise) |
| 6–5 | `$60` | **TC2:TC1** (TX Control & RTS) | `00` = RTS low, TX IRQ off; **`01` (`$20`) = RTS low, TX IRQ ON**; `10` = RTS high, TX IRQ off; `11` = RTS low, send BREAK |
| 4–2 | `$1C` | **WS3:WS1** (Word Select) | `000`=7E2, `001`=7O2, `010`=7E1, `011`=7O1, `100`=8N2, **`101`=8N1**, `110`=8E1, `111`=8O1 |
| 1–0 | `$03` | **CDS2:CDS1** (Clock Divide) | `00`=÷1, `01`=÷16, `10`=÷64, **`11` (`$03`) = Master Reset** |

Common Control bytes: `$03` = Master Reset; `$15` = 8N1 ÷16 polled; `$95` = 8N1 ÷16 + RX IRQ; `$B5` = 8N1 ÷16 + RX & TX IRQ.

#### Status Register (`Base + 0`, Read-Only)

| Bit | Mask | Name | Meaning |
|---:|---:|---|---|
| 7 | `$80` | **`IRQ`** | `1` if this ACIA is actively driving `/IRQ` low (combinational: `(RDRF && RIE) || (TDRE && TC==01)`) |
| 6 | `$40` | `PE` | Parity Error |
| 5 | `$20` | `OVRN` | Receiver Overrun (cleared by reading RDR) |
| 4 | `$10` | `FE` | Framing Error |
| 3 | `$08` | `/CTS` | Clear To Send (`0` = asserted; when `1` on real silicon, forces `TDRE = 0`) |
| 2 | `$04` | `/DCD` | Data Carrier Detect (`0` = carrier present) |
| 1 | `$02` | **`TDRE`** | Transmit Data Register Empty (`1` = ready to accept TX byte; always `1` in our FIFO emulation) |
| 0 | `$01` | **`RDRF`** | Receive Data Register Full (`1` = RX byte waiting at `Base + 1`; cleared on reading `Base + 1`) |

#### Data Register (`Base + 1`)

* **Read (RDR):** Returns received byte and clears `RDRF` (and RX `IRQ`).
* **Write (TDR):** Sends byte (in v5 pushes to high-priority USB TX FIFO via `Say(d)`).

### Timing & Concurrency Considerations

* **Level-triggered combinational `/IRQ`:** `/IRQ` stays low for as long as `(RDRF && (ctrl & 0x80)) || (TDRE && (ctrl & 0x60) == 0x20)`.
* **Core 0 → Core 1 memory ordering:** `term_acia_poll_rx()` writes `rx_char`, executes `__dmb()`, and *then* sets `rx_has_char = true` so Core 1 never observes a stale character.
* **No hardware FIFO on real 6850:** Software expects 1 byte at a time; `term_acia_poll_rx()` holds further bytes in `term_input` until the guest reads the current byte and clears `rx_has_char`.

### Snags for the Unwary

1. **Master Reset (`$03`) is mandatory on real silicon:** The MC6850 has no `/RESET` pin; power-on state is undefined until software writes `$03` to Control before writing the operating mode byte (`$15` / `$95`).
2. **TX IRQ (`$20` in `CR6:5`) causes an instant IRQ storm if left enabled!** Because `TDRE` is `1` whenever the TX register is empty (always `1` in emulation), enabling `CR6:5 = 01` continuously asserts `/IRQ`. Guest drivers (like NitrOS-9 `acia`) turn TX IRQ ON when queueing output and **must** write `CR6:5 = 00` inside the ISR once the TX queue empties.
3. **Status bit 7 (`$80`) MUST mirror the combinational IRQ line:** NitrOS-9's IRQ polling table checks `bit 7` of Status to recognize which device caused the interrupt. Emulating `RDRF`/`TDRE` without setting bit 7 breaks interrupt-driven NitrOS-9 consoles.
4. **Read and Write at `Base + 0` are completely different registers:** You cannot read back the Control register; reading `Base + 0` always returns Status.
5. **`turbo9sim_acia` (`$FF00–$FF03`) is NOT an MC6850:** In `acia_tfr.h`, `$FF00` is TX, `$FF01` is RX, `$FF02` is Status (bit 0 = timer IRQ, bit 1 = RX ready; write-1-to-clear!), and `$FF03` is Control. Don't confuse its bit layout with `acia_term.h`.
6. **Arrow-key translation (`acia_term.h`):** `tether` encodes Up/Down/Left/Right/PgUp/PgDn as bytes `128..133`. `term_acia_poll_rx()` translates `128..131` to CoCo 3 arrow codes (`$0C, $0A, $08, $09`) unless `audio::control` bit 7 is set (raw mode for `vi`).
7. **Handlers must be named `IN_RAM` functions (never lambdas):** Flash XIP cache misses stall Core 1 past the 6809 E-clock window and return garbage on the data bus.

---

## 3. Becker Port (DriveWire / FujiNet Bridge)

Firmware file: `firmware/lib/devices/becker.h`. Host server: `host/internal/foggynet/`.

### Port Numbers in v5 (`firmware/engines/ports.tsv`)

| Configuration | Status (R) | Data (R/W) |
|---|---:|---:|
| Standard CoCo / enhancement map `e1` / Centipede `jamesbrown` | **`$FF41`** | **`$FF42`** |
| `tfr911h` `jamesbrown` (SBC port profile) | **`$FF45`** | **`$FF46`** |
| *(Other historical CoCo builds, not v5 defaults)* | `$FF6C` (CoCo3FPGA WiFi), `$FF4C` (J&M CP FDC) | `$FF6D`, `$FF44` |

### Registers

| Address | Read | Write |
|---|---|---|
| `Base + 0` (`$FF41` / `$FF45`) | **Status:** `0x02` (bit 1) if RX byte available, else `0x00` | *(ignored / no-op)* |
| `Base + 1` (`$FF42` / `$FF46`) | **RX Data:** pop next byte from `rx_ring` (`0xFF` if empty) | **TX Data:** push byte onto `tx_ring` |

### Backends in v5

* **Hardware UART0 (FujiNet hat):** default GPIO 12 TX → ESP32 IO33, GPIO 13 RX ← ESP32 IO21, `921600` baud 8N1 normal polarity (`dw.baud`, `dw.tx`, `dw.rx`, `dw.polarity`, `dw.over = bitbang|uart`).
* **USB FoggyNet (`becker.over = usb`, i.e. `with becker over usb`):** bidirectional byte stream tunneled over USB COBS packet type `P_FOGGYNET = 184` to `tether`'s `host/internal/foggynet/` server.

### Essential DriveWire / FujiNet Opcodes Carried Over Becker

| Opcode | Name | Wire Exchange |
|---:|---|---|
| `$23` (`'#'`) | `OP_TIME` | Guest sends `1B` → server sends `6B` `[yr-1900, mon, day, hr, min, sec]` |
| `$5A` (`'Z'`) | `OP_DWINIT` | Guest sends `[0x5A, clientID]` → server replies `1B` version (`0x04` / `0xFF`) |
| `$D2` (`'R'+128`) | `OP_READEX` | Guest sends `[0xD2, drv, lsn2, lsn1, lsn0]` → server sends `256B` → guest sends `2B` BE sum checksum → server sends `1B` RC (`$00`=OK, `$F3`=CRC, `$F6`=NotRdy) |
| `$F2` (`'r'+128`) | `OP_REREADEX` | Retry of `OP_READEX` (identical wire format) |
| `$57` (`'W'`) | `OP_WRITE` | Guest sends `[0x57, drv, lsn2, lsn1, lsn0, 256B data, 2B BE sum]` → server sends `1B` RC |
| `$E2` | `OP_FUJI` | FujiNet control (`$01` GetResponse, `$02` GetError, `$E8` AdapterConfig, `$F2/$F4` Slots, `$F8/$F9` Mount, `$FA/$FB` WiFi) |
| `$E3` | `OP_NET` | FujiNet N: device (`[0xE3, unit, cmd, aux1, aux2, ...]`: `'O'` Open, `'R'` Read, `'W'` Write, `'S'` Status, `'C'` Close) |

### Timing Considerations

* **921600 baud bursts:** 256 bytes arrive in ~2.8 ms (~10.8 µs/byte). The RP2350 UART0 hardware FIFO is only 32 bytes (~350 µs), so `becker.h` sets the UART0 RX IRQ watermark to 1/8 FIFO (4 bytes) at **highest NVIC priority (`0x00`)** so TinyUSB interrupts cannot cause UART overruns; `UartIrq()` drains into a 2,048-byte lock-free `CrossCoreFIFO`.
* **Background pumping:** Core 0 must regularly call `becker::Pump()` to flush `tx_ring` onto UART0 (or USB `P_FOGGYNET` packets) and feed USB `P_FOGGYNET` RX packets into `rx_ring`.

### Snags for the Unwary

1. **RX-ready is bit 1 (`$02`), NOT bit 0 (`$01`)!** Polling bit 0 (an MC6850 habit) hangs forever.
2. **No TX-ready bit and no hardware flow control:** Guests blast TX bytes back-to-back at bus speed (`sta BECKDATA`). Our 2,048-byte `tx_ring` absorbs writes; overflowing it increments `becker::stat_tx_drops`.
3. **Plain `-DBECKER` drivers (`hdbdw3bck.rom` / `hdbdw3bc3.rom`) have NO timeout!** If no DriveWire server responds, `DWRead` loops on `$FF41` forever (including on cold boot when HDBDOS probes Drive 0 for `AUTOEXEC.BAS`). Use `-DBECKERTO` (`hdbdw3bckt.rom` / `hdbdw3bc3t.rom`), which adds a 2-second 60 Hz PIA0 Vsync IRQ timeout.
4. **`with e1` does NOT turn Becker on!** `with e1` only sets the default port map (`$FF41–$FF42`); you must also pass `with becker` (and `over usb` for FoggyNet).
5. **DriveWire checksum is a plain 16-bit big-endian byte sum** (not CRC-16). Also, on `OP_READEX` error (e.g. `$F6` Not Ready), the server still transmits 256 zero bytes and consumes the 2-byte checksum before returning the error code.
6. **Hardware UART polarity & timeout:** Stock CoCo bit-banger DriveWire is inverted (`dw.over = bitbang`); Centipede/41d FujiNet UART0 is non-inverted (`normal`) at `921600` baud. If a GPIO probe glitches the ESP32 RX line, wait >500 ms for the ESP32's `readTimeout` to reset before probing again.
7. **`$FF42` collision with CoCoSDC Flash Data:** Becker `$FF41–$FF42` coexists cleanly with WD1773 floppy and CoCoSDC Command Mode (`$FF40`, `$FF48–$FF4B`), **not** with CoCoSDC's Flash Data register (`$FF42`).

---

## 4. CoCoSDC (Darren Atkinson's SD Card Controller)

Reference sources: `/home/strick/doc/CoCo SDC User Guide.pdf` (Chapter 1, 4, 6, 7), `../../toolshed/hdbdos/sdc.asm`, and `doc/hdbdos-issues.md`.

### Registers (CoCo Address Scheme)

| Address | FDC Emulation Mode (`$FF40 != $43`) | SDC Command Mode (`$FF40 == $43`) |
|---|---|---|
| `$FF40` (W) | WD1773 Control Latch | Write **`$43`** to enter Command Mode; write **`$00`** (or any `!= $43`) to return to FDC Mode |
| `$FF42` (R/W) | *(not used by HDBDOS / NitrOS-9)* | Flash Data Register *(collides with Becker `$FF42`!)* |
| `$FF43` (W) | *(not used by HDBDOS / NitrOS-9)* | Flash Control / Bank Register (bits 2..0 = 16 KB bank `0..7`) |
| `$FF48` (W/R) | WD1773 Command / Status | **SDC Command (W) / SDC Status (R)** |
| `$FF49` (R/W) | WD1773 Track | **PREG1:** LSN bits 23..16 / extended subcommand / Response byte 1 |
| `$FF4A` (R/W) | WD1773 Sector | **PREG2 / DATREGA:** LSN bits 15..8 / Response byte 2 / **even data byte (16-bit mode)** |
| `$FF4B` (R/W) | WD1773 Data | **PREG3 / DATREGB:** LSN bits 7..0 / Response byte 3 / **odd data byte (or 8-bit `TFM` port)** |

*(Note: With the Dragon DIP switch ON, the register map rearranges to `$FF40–$FF43` = Cmd/Params and `$FF48/$FF4A/$FF4B` = Latch/Flash. Always use the CoCo scheme on CoCo / TFR911H.)*

### `$FF48` Status Register Bits (SDC Command Mode)

| Bit | Mask | Meaning |
|---:|---:|---|
| 7 | `$80` | **`FAILED`** — set on any error |
| 6 | `$40` | **Write Protected** (Write Sector on locked/RO image) |
| 5 | `$20` | **Already In Use / Directory Not Empty** (Mount / Delete) |
| 4 | `$10` | **Not Found / Invalid LSN / No Image Mounted** |
| 3 | `$08` | **Miscellaneous Hardware Error** |
| 2 | `$04` | **Invalid Path Name** (or listing not initiated) |
| 1 | `$02` | **`READY`** — controller ready for 256B (or 512B stream) transfer on `$FF4A/$FF4B` |
| 0 | `$01` | **`BUSY`** — command executing |

### `$FF48` Command Codes (Bit 0 = Drive `0` or `1`; Bit 5 = Host Sends 256B Block)

| Opcode | Command | Params (`$FF49–$FF4B`) | Data Block | Response |
|---:|---|---|---|---|
| **`$80–$87`** | **Read Logical Sector** | 24-bit LSN (`$FF49` hi, `$FF4A` mid, `$FF4B` lo) | Returns **256B** | Status only. Bit 0 = drive, bit 1 = SS-to-DS LSN remap, bit 2 = 8-bit `$FF4B` (`TFM`) |
| **`$90–$95`** | **Low-Level Stream** | 24-bit starting 512B block | Returns **512B** sectors continuously | Bit 0 = drive, bit 2 = 8-bit `$FF4B`. Poll `READY` before each 512B block |
| **`$A0–$A7`** | **Write Logical Sector** | 24-bit LSN (`$FF49` hi, `$FF4A` mid, `$FF4B` lo) | Host sends **256B** | Poll `READY`, write 256B, then poll until `BUSY=0`. Bit 0 = drive, bit 1 = SS-to-DS remap |
| **`$C0`/`$C1`** | **Query Size** | `$FF49 = 'Q'` (`$51`) | None | 24-bit sector count (`size / 256`) returned in **`$FF49:$FF4A:$FF4B`** |
| **`$C0`/`$C1`** | **Get Mounted Info** | `$FF49 = 'I'` (`$49`) | Returns **256B** | Bytes `0..31` = FAT dir entry (`0..7` name, `8..10` ext, `11` attr, `28..31` size **LSB-first**) |
| **`$C0`** | **Get Current Dir** | `$FF49 = 'C'` (`$43`) | Returns **256B** | Bytes `0..31` = leaf dir entry (root returns zeroed name + status bits 4 & 7 set!) |
| **`$C0`** | **Directory Page** | `$FF49 = '>'` (`$3E`) | Returns **256B** | 16 × 16-byte records (`0..7` name, `8..10` ext, `11` attr, `12..15` size **MSB-first**) |
| **`$D0`** | **Abort Stream** | None | None | Stops active `$9x` stream |
| **`$E0`/`$E1`** | **Mount / Eject** | None | Sends **256B** `"M:<path>\0"` | Mounts image on drive 0/1; `"M:\0"` alone ejects |
| **`$E0`/`$E1`** | **Mount New Image** | `$FF49=cyls` (0=DSK), `$FF4A=sides`, `$FF4B=0` | Sends **256B** `"N:<path>\0"` | Creates 630-sector DSK (all 0s) or SDF image if absent, then mounts |
| **`$E0`** | **Set Current Dir** | None | Sends **256B** `"D:<path>\0"` | Supports `/abs`, relative, `.`, `..` |
| **`$E0`** | **Init Dir Listing** | None | Sends **256B** `"L:<glob>\0"` | e.g. `L:*.*` or `L:GAMES/*.SDF`; follow with `'>'` pages until an unused zero record |
| **`$E0`** | **Create Directory** | None | Sends **256B** `"K:<path>\0"` | Creates single leaf directory |
| **`$E0`** | **Delete File/Dir** | None | Sends **256B** `"X:<path>\0"` | Deletes file or empty directory |
| **`$E0`** | **Rename File/Dir** | None | Sends **256B** `"R:<old>\0<new>\0"` | Renames file or directory (used by SDC Explorer `SDCX.BIN`) |

*(Note: `hdbsdc.rom` uses `$C0/$C1 'Q'`, `$80/$81`, and `$A0/$A1`; SDC Explorer `SDCX.BIN` uses `$FF42`/`$FF43` presence readback plus `$C0` `'I'`/`'C'`/`'>'` and `$E0`/`$E1` `M:`/`N:`/`D:`/`L:`/`K:`/`X:`/`R:` — all implemented in `cocosdc.h`.)*

### Timing Considerations

* **No `HALT#` and no `NMI#` in Command Mode:** Everything is synchronous status-polling (`BUSY` bit 0, `READY` bit 1, `FAILED` bit 7 on `$FF48`).
* **Real ATmega328P delays:** After writing `$FF40 = $43`, `BUSY` may stay set up to 2.5 s while the MCU finishes background SD work; after writing `$FF48`, the manual specifies waiting ≥ 20 µs before reading `$FF48` (`sdc.asm` uses `exg a,a` ≈ 8 µs). In our RP2350 emulator, Core 1 sets `BUSY=1` synchronously on the `$FF48` write cycle, so polling works safely with zero guest delay.
* **Burst transfer:** Once `READY=1`, all 256 bytes (or 512 bytes in stream mode) transfer at full CPU bus speed with no per-byte polling (`LDU ,Y` / `STU ,Y` with `Y = $FF4A`).

### Snags for the Unwary

1. **`hdbsdc.rom` (`sdc.asm`) writes `$FF49–$FF4B` *BEFORE* writing `$43` to `$FF40`!** In `sdc.asm` `SETUP`, the 24-bit LSN is stored into `$FF49–$FF4B` while the controller is still in FDC mode, and `$43` is written to `$FF40` on the *next* instruction—whereas `CommSDC.asm` writes `$FF40 = $43` first. An emulator **must** snapshot/share `$FF49–$FF4B` across the FDC→SDC mode transition, or `hdbsdc.rom` will hit LSN 0 on every read/write!
2. **Response readback order also differs across callers:** `hdbdos.asm` (`GETMAX`) reads the `'Q'` response from `$FF49–$FF4B` *before* `clr $FF40`, whereas `CoCo SDC User Guide` Chapter 7 (steps 7–8) documents reading response bytes *after* `clr $FF40`. Mirror Query response bytes into both SDC and FDC register latches so both orders work.
3. **16-bit vs 8-bit data port rules:** In 16-bit mode (cmd bit 2 = `0`), the even byte **must** be read/written at `$FF4A` (`DATREGA`) before the odd byte at `$FF4B` (`DATREGB`), matching 6809 big-endian `LDU ,Y` / `STU ,Y`. In 8-bit mode (cmd bit 2 = `1`, used by HD6309 `TFM`), **every** byte transfers through `$FF4B` only.
4. **Opposite file-size endianness in metadata responses:** `'I'` (Get Info) returns the 4-byte file size **LSB-first** (raw FAT32 dir entry, bytes 28–31), whereas `'>'` (Directory Page) returns the 4-byte file size **MSB-first** (6809 native, bytes 12–15)!
5. **`HREAD` (`sdc.asm`) does NOT poll `BUSY` after byte 255—`HWRITE` DOES:** After reading the 256th byte, `sdc.asm` goes straight to `clr $FF40`. After writing the 256th byte, `sdc.asm` loops on `$FF48` until `BUSY` clears (or `FAILED` sets). Core 1 must reset `sdc_in_read` on both byte 256 and `$FF40 != $43`, and must hold `BUSY=1` after write byte 255 until Core 0 finishes the VFS write.
6. **Command strings still require a full 256-byte write:** Even a 3-byte command like `"M:\0"` must send all 256 bytes through `$FF4A/$FF4B` before the controller begins executing it.
7. **Bit 5 (`$20`) means "host sends 256B block":** `CommSDC.asm` tests `bita #$20` to distinguish send-block commands (`$Ax`, `$Ex`) from receive/no-data commands (`$8x`, `$Cx`).
8. **Root directory sentinel on `'C'` (Get Current Dir):** When at the SD root directory, `'C'` returns an all-zero 11-byte name **and sets status bits 4 and 7 (`$90`)**—not status `$00`!
9. **Flash registers `$FF42–$FF43` collide with Becker `$FF42`:** Neither `hdbsdc.rom` nor NitrOS-9 `llcocosdc` uses `$FF42–$FF43`, so omit Flash programming when Becker is enabled.
