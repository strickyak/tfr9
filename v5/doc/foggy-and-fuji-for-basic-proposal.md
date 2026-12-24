# Proposal: FujiNet Hat & FoggyNet for CoCo BASIC (`tfr9/v5`)

**Status:** Design & Implementation Proposal  
**Target Platforms:** Centipede 32z (on CoCo 2 and real CoCo 3) and TFR/911H (CoCo 2 & CoCo 3 BASIC modes)  
**Scope:** Non-NitrOS-9 CoCo BASIC / DECB / HDB-DOS / DriveWire / CoCoSDC ecosystem — complementing `jamesbrown.pak` and `foggy-jamesbrown.pak` (which already cover NitrOS-9 Level 2).  
**Companion References:** [fujinet-terminology-and-projects-2026-12.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/fujinet-terminology-and-projects-2026-12.md), [io-port-summary.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-summary.md), [io-port-hydra.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-hydra.md), [hdbdos-plan.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/hdbdos-plan.md).

---

## 1. Executive Summary

`foggy-jamesbrown.pak` and `jamesbrown.pak` already give NitrOS-9 Level 2 users both simulated (FoggyNet) and hardware (FujiNet ESP32 Hat) FujiNet access. Users running **CoCo 2 and CoCo 3 Extended / Disk BASIC** (and HDB-DOS / DriveWire) now want the same dual capability — including the classic FujiNet experience of **booting straight into the FujiNet `CONFIG` disk/host selector (and Game Lobby)** on both:

1. **Physical FujiNet ESP32 Hat** (`hat` option, UART0 at 921,600 baud), and
2. **FoggyNet** (our Go simulated FujiNet server inside `tether`, over USB COBS `P_FOGGYNET = 184`).

### Key Findings from Source Audit
- **Our existing HDB-DOS Becker ROMs are already FujiNet-ready:** Both `coco2-hdbdos-becker.pak!/hdbdw3bckt.rom` (`[$D93F]=$DB1B`, `[$D941]=$DB0C`) and `coco3-hdbdos-becker.pak!/hdbdw3bc3t.rom` (`[$D93F]=$DB24`, `[$D941]=$DB15`) already expose the exact HDB-DOS `DWRead`/`DWWrite` indirect vectors used by `fujinet-lib/coco` and `fujinet-config`, **and** already include HDB-DOS's `DOAUTO` cold-boot `AUTOEXEC.BAS` auto-runner!
- **Reuse existing `.pak`s via a universal `run=X` CLI parameter + `.pak` `usage.txt` help:** Instead of duplicating 1 MB+ `.pak` archives, we introduce a broad `run=X` option (default `run=auto`, `run=` / `run=none` to suppress autorun, `run=fuji` to boot into FujiNet `CONFIG`, `run=lobby` to boot the Game Lobby, `run=dos` to auto-type `DOS\r`), plus universal `.pak` help (`help` / `-help` / `--help` / `h` / `-h` / `--h` / `run=help` prints `usage.txt` from inside the `.pak` and exits).
- **FoggyNet (`host/internal/foggynet/`) is already ~90% complete:** It implements DriveWire core opcodes, 34 `OP_FUJI` (`$E2`) commands, 15 `OP_NET` (`$E3`) commands, `OP_CLOCK` (`$E5`), JSON queries, HTTP/HTTPS/TCP, and live TNFS. Reaching full CoCo BASIC `CONFIG` + Lobby parity requires a small, well-bounded set of additions (`boot_config`/`autorun.dsk`, `0xD6`/`0xD9`/`0xD8`/`0xD1`/`0xD4`/`0xD5`, fixing `0xE7` `NEW_DISK` wire size, and adding UDP).

### Target Capability Matrix

| Platform | Engine | Transport (FoggyNet / Hat) | HDB-DOS ROM | `run=fuji` (CONFIG) | `run=lobby` | Web Mirror (`localhost:8080`) |
|---|---|---|---|---|---|---|
| **Centipede 32z on CoCo 2** | `gerbil_sam64k` / `gerbil_gime` | Becker `$FF41–$FF42` (USB COBS / UART0) | `hdbdw3bckt.rom` / `hdbdw3bc3t.rom` | CoCo 2 `WIFI`/`MAIN`/`FILES.BIN` (or CoCo 3 in Become-CoCo-3) | Yes | Full (`TRACE_WRITES`) |
| **Centipede 32z on real CoCo 3** | `gerbil_io` (`gerbil_fdc.pio`) | Becker `$FF41–$FF42` (USB COBS / UART0) | `hdbdw3bc3t.rom` | CoCo 3 `WIFI3`/`MAIN3`/`FILES3.BIN` (0.895 & 1.79 MHz) | Yes | Full (`TRACE_MIRROR_SCREEN`) |
| **TFR/911H (CoCo 2 & CoCo 3)** | `hamster_coco2` / `hamster_coco3` | Becker `$FF41–$FF42` (USB COBS / UART0) | `hdbdw3bckt.rom` / `hdbdw3bc3t.rom` | CoCo 2 & CoCo 3 `CONFIG` | Yes | Full (`TRACE_WRITES`) |

---

## 2. Part 1 — Existing FujiNet CoCo Protocols & Internals (Non-OS-9 / BASIC)

### 2.1 End-to-End Layered Stack

```mermaid
flowchart LR
    A["CoCo BASIC / DECB / CMOC App<br/>(CONFIG, Lobby, FujiNet apps)"] -->|"JSR [$D93F] DWRead<br/>JSR [$D941] DWWrite"| B["HDB-DOS Becker ROM<br/>($C000-$DFFF, AUTOEXEC.BAS)"]
    B -->|"$FF41 status / $FF42 data"| C["RP2350B Core 1 & Core 0<br/>(becker.h SRAM rings)"]
    C -->|"Hat mode:<br/>UART0 921,600 baud (non-inv)"| D["ESP32 FujiNet Hat<br/>(fujinet-firmware, FreeRTOS)"]
    C -->|"FoggyNet mode:<br/>USB COBS P_FOGGYNET=184"| E["Host PC tether (Go)<br/>(host/internal/foggynet)"]
    D -->|"WiFi STA (lwIP + mbedTLS)"| F["Internet: TNFS, HTTPS,<br/>TCP/UDP, FujiNet Lobby"]
    E -->|"Host OS TCP/TLS/UDP"| F
```

### 2.2 Retro CPU to ESP32 / WiFi Wire Standards

CoCo FujiNet rides on **DriveWire 3/4** extended with three FujiNet opcodes (`$E2`, `$E3`, `$E5`). Five physical/link transports carry the exact same byte stream:

| Link Standard | Hardware / Pins | Framing & Speed | Polarity | Used By |
|---|---|---|---|---|
| **Stock CoCo Bit-Banger** | CoCo serial port (`$FF20` TX / `$FF22` RX, PIA1) | Software bit-banged async UART; baud selected by ESP32 EPROM A14/A15 jumpers: **38,400** (CoCo 1), **57,600** (CoCo 2 / Dragon), **115,200** (CoCo 3 double-speed) | Inverted (`txInverted=true`, `rxInverted=true` on ESP32 UART2, except Dragon TX) | Stock CoCo FujiNet hardware (`PINMAP_COCO_DEVKITC` / `PINMAP_COCO_CART`) |
| **Becker Port (Memory-Mapped)** | **`$FF41`** (status: bit 1 `$02` = RX byte ready), **`$FF42`** (read RX byte / write TX byte) | Zero bit-banging; full bus-rate byte transfers | Logic-level parallel bus | Emulators (XRoar, VCC, MAME), CoCo3FPGA, **Centipede 32z & TFR/911H** (`becker.h`) |
| **`PINMAP_COCO_CENTIPEDE` UART** | RP2350B UART0 (GP12 TX / GP13 RX) ↔ ESP32 UART1 (RX=IO33 / TX=IO21, IO13 hi-Z) | **921,600 baud** (`FORCE_UART_BAUD=921600`), 8N1 | **Non-inverted** | **Our FujiNet ESP32-DevKitC Hat** on TFR/911H & Centipede 32z |
| **Bus-over-IP (BoIP)** | Loopback / LAN TCP socket (default port `65504`) | Raw DriveWire byte stream over TCP | n/a | FujiNet-PC & FujiNet Go CoCo (XRoar) |
| **USB COBS (`P_FOGGYNET=184`)** | RP2350B USB-CDC ↔ Host `tether` | Bidirectional COBS-framed packets carrying raw Becker `$FF41/$FF42` stream | n/a | **FoggyNet** inside `tether` |
| **Fujiversal (FujiBus / SLIP)** | ESP32-S3 USB Host ↔ Companion RP2040/RP2350 ("DBC") | SLIP-framed `FujiBusPacket` over USB-CDC (with `FUJI_DEVICEID::DBC = 0xFF` ROM push) | n/a | Upstream `FozzTexx/fujiversal` (different architecture; not needed on our boards) |

#### Wire Protocol: DriveWire Core + FujiNet Extensions (`fujinet-firmware/lib/bus/drivewire/drivewire.cpp`)

All multi-byte fields on the CoCo DriveWire wire are **big-endian** (6809 native) unless explicitly noted.

**1. Core DriveWire Disk & Control Opcodes:**
- **`$00` `OP_NOP`**, **`$49` `'I'` `OP_INIT`**, **`$54` `'T'` `OP_TERM`**, **`$46` `'F'` `OP_PRINTFLUSH`**: 0 payload bytes, 0 reply bytes.
- **`$FF`/`$FE`/`$F8` `OP_RESET1..3`**: 0 payload bytes. **Crucial FujiNet behavior:** `systemBus::op_reset()` sets `boot_config = true` and mounts `/autorun.dsk` (`CONFIG`) into Drive 0!
- **`$5A` `'Z'` `OP_DWINIT`**: Client sends `version:1`; server replies `0x04` (DW4 feature byte).
- **`$23` `'#'` `OP_TIME`**: Server replies 6 bytes `[year-1900, mon(1..12), day, hour, min, sec]`.
- **`$A5` `OP_JEFF`**: FujiNet identity probe; server replies 7 ASCII bytes `"FUJINET"`.
- **`$D2`/`$F2` `OP_READEX` / `OP_REREADEX`**:
  1. Client sends `[op:1, drive:1, lsn_be24:3]`.
  2. Server sends `256` bytes of sector data (or 256 zero bytes if error).
  3. Client computes 16-bit unsigned byte-sum checksum and sends `[chk_be16:2]`.
  4. Server compares checksum and sends `status:1` (`$00` OK, `$F3`/`243` checksum mismatch, `$D3`/`211` EOF, `$F4` read error, `$F6` drive not ready).
- **`$57`/`$77` `OP_WRITE` / `OP_REWRITE`**:
  1. Client sends `[op:1, drive:1, lsn_be24:3, data:256, chk_be16:2]`.
  2. Server writes sector and sends `status:1` (`$00` OK, `$F5` write error, `$F6` not ready).
- **`$80..$8F` `OP_FASTWRITE_0..F`**, **`$43`/`$63`/`$C3`/`$64` `OP_SER*`**, **`$47`/`$53` `OP_GETSTAT`/`OP_SETSTAT`**: Virtual serial channels & status stubs.

**2. FujiNet Transaction Framing (`$E2` `OP_FUJI`, `$E3` `OP_NET`, `$E5` `OP_CLOCK`):**

Unlike Atari SIO (which frames fixed command blocks with hardware `CMD` pin and ACK/NAK/COMPLETE bytes), DriveWire has **no out-of-band command pin and no packet-length header**. FujiNet therefore uses a **3-phase synchronous poll protocol** over the raw byte stream:

1. **Wait Ready:** Client sends `[OP_FUJI ($E2), $00]` (`FUJI_DEVICE_READY`) and reads 1 byte (`$01` = ready). Loops until ready.
2. **Send Command:**
   - For **`OP_FUJI` (`$E2`)**: `[0xE2, cmd:1, params..., payload...]` (parameter & payload lengths are implicit per `cmd`, decoded lazily on the ESP32 by `FujiDWPacket`).
   - For **`OP_NET` (`$E3`)**: `[0xE3, unit:1 (1..8), cmd:1, aux1:1, aux2:1, payload...]` (every `OP_NET` packet carries at least 2 aux bytes!).
   - For **`OP_CLOCK` (`$E5`)**: `[0xE5, cmd:1]` → immediately writes response bytes back without a separate `SEND_RESPONSE` step.
3. **Collect Outcome & Payload:**
   - **Check Error:** Client sends `[0xE2, 0x02]` (or `[0xE3, unit, 0x02, 0x00, 0x00]`) and reads 1 byte (`$01` = `NDEV_STATUS::SUCCESS`, `$80` = not connected, `$88`/`136` = EOF, `$90`/`144` = general error, `$A5` = invalid spec).
   - **Fetch Response (if command returns data):** Client sends `[0xE2, 0x01]` (or `[0xE3, unit, 0x01, len_hi, len_lo]`) and reads exact expected length (server zero-pads short responses to `len`).

#### Complete `OP_FUJI` (`$E2`) & `OP_NET` (`$E3`) Command Summary

| Prefix | Cmd | Name | Wire Args → Response | In `foggynet`? |
|---|---|---|---|---|
| `$E2` | `$00`/`$01`/`$02` | `READY` / `SEND_RESPONSE` / `SEND_ERROR` | Transaction framing | **Yes** |
| `$E2` | `$FF` | `FUJI_RESET` | Reboot FujiNet (in `foggynet`: remount boot disk / reset state) | **Yes** (needs `boot_config` reset) |
| `$E2` | `$FA`/`$EA`/`$FE`/`$FB`/`$FD`/`$FC` | WiFi status, enabled, get/set SSID, scan, scan result | `97B` `SSIDConfig`, `34B` `SSIDInfo` | **Yes** (simulated SSID `"simulated"`, status `3 = WL_CONNECTED`) |
| `$E2` | `$E8` / `$C4` | `GET_ADAPTERCONFIG` / `_EXTENDED` | `140B` / `249B` IP, gateway, netmask, DNS, MAC, BSSID, version | **Yes** |
| `$E2` | `$F4` / `$F3` | `READ_HOST_SLOTS` / `WRITE_HOST_SLOTS` | `8 × 32 = 256B` host names (`SD`, `tnfs.fujinet.online`, `apps.irata.online`, …) | **Yes** (add default Slot 2 `apps.irata.online`) |
| `$E2` | `$F2` / `$F1` | `READ_DEVICE_SLOTS` / `WRITE_DEVICE_SLOTS` | `4 × 38 = 152B` (`hostSlot:1, mode:1, basename[36]`) | **Yes** |
| `$E2` | `$E2` / `$DA` / `$A0..$A3` | `SET/GET_DEVICE_FULLPATH` | `ds:1, [hs:1, mode:1,] path[256]` | **Yes** |
| `$E2` | `$F9`/`$E6` / `$F8`/`$E9` / `$D7` | `MOUNT/UNMOUNT_HOST`, `MOUNT/UNMOUNT_IMAGE`, `MOUNT_ALL` | Mount/unmount TNFS or local SD `.dsk`/`.vdk` into slots 0..3 | **Yes** |
| `$E2` | `$F7`/`$F6`/`$F5`/`$E5`/`$E4` | `OPEN/READ/CLOSE_DIR`, `GET/SET_DIR_POS` | Directory listing (`$7F $7F` = EOF; optional 13B details prefix: timestamp, size_be32, is_dir, is_trunc, mediatype) | **Yes** |
| `$E2` | `$D9` | **`FUJI_CONFIG_BOOT`** | `enable:1` — disable/enable boot-to-CONFIG (unmounts slot 0 if `host_slot == $FF`) | **Missing → add in Phase F1** |
| `$E2` | `$D6` | **`FUJI_SET_BOOT_MODE`** | `mode:1` (`0` = `autorun.dsk`, `1` = `mount-and-boot.dsk`, `2` = `tnfs://tnfs.fujinet.online/COCO/lobby.dsk`) | **Missing → add in Phase F1** |
| `$E2` | `$E7` | **`FUJI_NEW_DISK`** | CoCo wire layout: **`numDisks:1, hostSlot:1, deviceSlot:1, filename[256]` (259 bytes)** → creates `numDisks × 315 × 512` B blank `.dsk` | **Bug (`261B` stub) → fix in Phase F2** |
| `$E2` | `$D8` | **`FUJI_COPY_FILE`** | `src_slot:1, dst_slot:1, copy_spec[256]` (`src|dst`) | **Missing → add in Phase F2** |
| `$E2` | `$D1`/`$D4`/`$D5` | `DEVICE_ENABLE_STATUS` / `DISABLE` / `ENABLE` | `devid:1` → enabled flag | **Missing → add in Phase F2** |
| `$E2` | `$DC`/`$DD`/`$DE`/`$DB` | `OPEN`/`READ`/`WRITE`/`CLOSE_APPKEY` | `creator_be16, app, key, mode`; `66B` (`len_be16 + data[64]`) | **Yes** (matches CMOC `fuji_read_appkey.c` big-endian `uint16_t`!) |
| `$E2` | `$D3` / `$BB` | `RANDOM_NUMBER` (`4B`) / `GENERATE_GUID` (`37B`) | Random & UUIDv4 | **Yes** |
| `$E2` | `$E0` / `$E1` | `GET/SET_HOST_PREFIX` | `hs:1, prefix[256]` | **Yes** |
| `$E2` | `$C2..$D0` | `HASH_*` / `BASE64_*` | Crypto/encoding offload on ESP32 | **Missing → optional Phase F2** |
| `$E3` | `'O'`/`'C'`/`'S'`/`'R'`/`'W'` | `N:` `OPEN` (`256B` URL), `CLOSE`, `STATUS` (`[avail_be16, conn, err]`), `READ`, `WRITE` | HTTP/HTTPS, TCP, **UDP**, TNFS, FTP, Telnet, SSH | **HTTP/HTTPS/TCP done; add UDP in Phase F2** |
| `$E3` | `$FC`/`$FB`/`'P'`/`'Q'`/`'M'`/`'T'` | `SET_PARSER` (JSON/XML), `SET_PARAM`, `PARSE`, `QUERY`, `HTTP_MODE`, `TRANSLATION` | JSON parsing & path query (`QueryJSON`), HTTP headers/POST, CR/LF translation | **Yes (JSON + HTTP)** |
| `$E3` | `','`/`'0'`/`$FD`/`$FE` | `CHDIR`, `GETCWD`, `USERNAME`, `PASSWORD` | Prefix & HTTP Basic Auth | **Yes** |

### 2.3 Standard C API (`fujinet-lib` under CMOC for CoCo BASIC/DECB)

On the CoCo, non-OS-9 FujiNet applications (`fujinet-config`, Lobby, Weather, News, 5-Card Stud, Fujitzee, etc.) are written in C for **CMOC** (6809 C compiler, big-endian `int`/`uint16_t`) and linked against **`fujinet-lib`** (`fujinet-fuji.h`, `fujinet-network.h`, `fujinet-clock.h`):

- **`fujinet-fuji.h`** (all `bool` functions return `true` on success, updating `fn_device_error`):
  - `fuji_get_adapter_config(&ac)` / `fuji_get_adapter_config_extended(&ace)`
  - `fuji_get_wifi_status(&st)` / `fuji_scan_for_networks(&cnt)` / `fuji_get_scan_result(i, &info)` / `fuji_set_ssid(&cfg)`
  - `fuji_get_host_slots(hosts, 8)` / `fuji_put_host_slots(hosts, 8)` / `fuji_mount_host_slot(hs)`
  - `fuji_open_directory(hs, path)` / `fuji_read_directory(maxlen, aux2, buf)` / `fuji_close_directory()`
  - `fuji_get_device_slots(devs, 4)` / `fuji_set_device_filename(mode, hs, ds, path)` / `fuji_mount_disk_image(ds, mode)` / `fuji_mount_all()`
  - `fuji_set_boot_config(0|1)` / `fuji_set_boot_mode(0|1|2)` / `fuji_create_new(&newDisk)` / `fuji_copy_file(src, dst, spec)` / `fuji_reset()`
  - `fuji_set_appkey_details(creator, app, DEFAULT)` / `fuji_read_appkey(key, &len, buf)` / `fuji_write_appkey(key, len, buf)`
- **`fujinet-network.h`** (returns `FN_ERR_OK = 0` or `FN_ERR_*`):
  - `network_open("N:HTTPS://...", OPEN_MODE_HTTP_GET, OPEN_TRANS_NONE)`
  - `network_status(spec, &avail, &connected, &err)`
  - `network_read(spec, buf, len)` / `network_write(spec, buf, len)` / `network_close(spec)`
  - `network_json_parse(spec)` / `network_json_query(spec, "/path/to/field", out)`
  - `network_http_set_channel_mode(spec, HTTP_CHAN_MODE_SET_HEADERS)`

### 2.4 Standard 6809 Assembly & CoCo BASIC Calling Conventions

#### 6809 Assembly Layer (`fujinet-lib/coco/src/bus/dwread.c` & `dwwrite.c`)

Every CoCo BASIC/DECB FujiNet binary delegates raw serial/Becker I/O to **HDB-DOS's two indirect ROM vectors**, so the **exact same CoCo `.BIN` binary** works transparently on bit-banger CoCo 1/2/3, Becker port `$FF41–$FF42`, and Dragon without recompiling!

| Vector Address (CoCo HDB-DOS) | Vector Address (Dragon) | Routine | Input Registers | Output Registers / Flags |
|---|---|---|---|---|
| **`[$D93F]`** | `[$F9FE]` *(or `$D93F` on HDB-DOS)* | **`DWRead`** | `X` = destination buffer pointer, `Y` = byte count (`0..65535`) | **`CC.Z == 1` (`BEQ`) = success**; **`CC.Z == 0` (`BNE`) = timeout / framing error** (`X`, `Y` may be modified; save with `PSHS X,Y`) |
| **`[$D941]`** | `[$FA00]` *(or `$D941` on HDB-DOS)* | **`DWWrite`** | `X` = source buffer pointer, `Y` = byte count (`0..65535`) | `CC` status returned; transmits `Y` raw bytes over active DriveWire transport (bit-banger or Becker `$FF41/$FF42`) |

Minimal 6809 assembly example (probing `"FUJINET"` via `OP_JEFF = $A5`):
```asm
DWREAD_VEC  EQU $D93F
DWWRITE_VEC EQU $D941

PROBE_FUJI:
        PSHS    X,Y
        LEAX    CMD_JEFF,PCR    ; 1-byte command: FCB $A5
        LDY     #1
        JSR     [DWWRITE_VEC]   ; send $A5
        LEAX    RESP_BUF,PCR    ; 7-byte buffer
        LDY     #7
        JSR     [DWREAD_VEC]    ; read "FUJINET"
        PULS    X,Y             ; CC.Z = 1 if 7 bytes arrived before timeout
        RTS
CMD_JEFF:
        FCB     $A5
```

#### Calling FujiNet from CoCo BASIC (Three Complementary Paths)

1. **Auto-boot via HDB-DOS `AUTOEXEC.BAS` (`autorun.dsk`):** On cold boot, HDB-DOS's `DOAUTO` searches Drive 0 for `AUTOEXEC.BAS`. FujiNet's `autorun.dsk` contains:
   ```basic
   10 ' FUJINET CONFIG AUTOEXEC
   20 LOADM "LOGO"
   30 LOADM "CFGLOAD":EXEC
   ```
   `CFGLOAD.BIN` calls DECB's `$CFC5` loader hook to run `CONFIG.BIN` (or CoCo 2 `WIFI/MAIN/FILES.BIN` vs. CoCo 3 `WIFI3/MAIN3/FILES3.BIN`). When the user mounts a disk in `CONFIG` and presses **Mount & Boot**, `CONFIG` executes `fuji_mount_all()` and `coldStart()` — HDB-DOS then boots straight into the newly mounted disk (whether BASIC, DECB `.BIN`, or OS-9)!
2. **FujiDOS ROM extensions (upstream optional ROM):** Extends HDB-DOS with native BASIC keywords like `FINFO` (show WiFi/IP/version) and `FUJIEXP` (boot explorer/image over TNFS).
3. **Small `DEFUSR` / `EXEC` ML shims for Color BASIC (Phase 4 enhancement):** Because `DWRead` (`[$D93F]`) and `DWWrite` (`[$D941]`) are already in HDB-DOS ROM, a small ~300-byte relocatable ML helper (`FN.BIN`) loaded into high BASIC RAM can expose `USR0`–`USR3` directly to ordinary Color BASIC programs (e.g., `S$=USR0("N:HTTPS://...")` for HTTP GET/JSON queries, or `X=USR1("MOUNT 0,1,/GAMES/PACMAN.DSK")`) without needing CMOC or NitrOS-9!

#### Coexistence with HDB-DOS, CoCoSDC (`hdbsdc.rom`), and SDCDOS
- **HDB-DOS Becker (`hdbdw3bckt.rom` / `hdbdw3bc3t.rom`) + WD1773 floppies:** Coexist cleanly (`$FF40` + `$FF48–$FF4B` for floppies, `$FF41–$FF42` for Becker); `DRIVE OFF 1` maps Drives 0–1 to floppies and Drives 2+ to DriveWire/FujiNet!
- **CoCoSDC (`hdbsdc.rom` / `SDC-DOS`) conflict:** CoCoSDC's Flash Data register uses **`$FF42`**, which collides with Becker Data (`$FF42`), and `hdbsdc.rom` has no `DWRead`/`DWWrite` vectors at `$D93F`/`$D941`. Therefore HDB-DOS Becker (`coco*-hdbdos-becker.pak`) and CoCoSDC (`coco*-hdbdos-sdc.pak`) remain distinct `.pak`s. *(Long-term: exposing a FujiNet head on **HydraPort** at `$FF8A–$FF8F` per [io-port-hydra.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-hydra.md) would allow simultaneous CoCoSDC + FoggyNet/FujiNet with zero `$FF42` conflict!)*

### 2.5 Inside the ESP32 (`fujinet-firmware`) & WiFi Hardware Operation

Reading `fujinet-firmware/src/main.cpp`, `lib/hardware/fnWiFi.cpp`, `lib/bus/drivewire/drivewire.cpp`, and `lib/device/fujiDevice/fujiDevice.cpp` reveals how the physical ESP32 FujiNet Hat actually operates:

1. **Dual-Core FreeRTOS Pinning (`src/main.cpp`):**
   - **ESP32 Core 0:** Runs the **ESP-IDF WiFi driver (`esp_wifi`)**, TCP/IP stack (**lwIP** via `esp_netif`), **mbedTLS** (TLS 1.2/1.3 for HTTPS/SSH), **mDNS**, **SNTP**, and the **WebUI HTTP daemon (`fnHTTPD`)**.
   - **ESP32 Core 1:** Runs **`fnLoop` (`fn_service_loop`)**, a dedicated high-priority task (`priority = 17`, `32 KB` stack, pinned to CPU 1). It never sleeps in a `vTaskDelay`; it calls `SYSTEM_BUS.service()` + `taskYIELD()` continuously so DriveWire bytes from UART1 are serviced with microsecond latency without being starved by WiFi beacons or TLS handshakes.
2. **WiFi Hardware Operation (`lib/hardware/fnWiFi.cpp`):**
   - Initializes `esp_netif_create_default_wifi_sta()` in **`WIFI_MODE_STA`** with **`WIFI_STORAGE_RAM`** (credentials live encrypted in LittleFS `fnconfig.ini`, keyed by `"FNK" + MAC`, not ESP-IDF NVS WiFi blob).
   - Disables 802.11 modem sleep (**`esp_wifi_set_ps(WIFI_PS_NONE)`**) so radio latency stays low during synchronous DriveWire/TNFS sector reads and interactive TCP sessions.
   - Connects automatically at boot using `fnconfig.ini`; emits `WIFI_EVENT` / `IP_EVENT_STA_GOT_IP` onto ESP-IDF's default event loop, updating `fnWiFi.connected()` and bringing up SNTP/mDNS/WebUI.
3. **ESP32 Dispatch Pipeline (`drivewire.cpp` → `FujiDWPacket` → `fujiDevice` / `drivewireNetwork`):**
   - `systemBus::service()` checks `_serial.available()` (on our Hat: **UART1, RX=IO33, TX=IO21, 921,600 baud, non-inverted**, `PINMAP_COCO_CENTIPEDE`) and polls open `_netDev` instances for incoming data (driving `DCD` when wired).
   - `_drivewire_process_cmd()` reads 1 opcode byte and switches:
     - Disk opcodes (`OP_READEX`, `OP_WRITE`) go straight to `theFuji->get_disk(drive_num)->disk_dev` (`MediaTypeDSK`/`VDK`/`MRM`/`CASDSK`, backed by `fnSDFAT`, `fsFlash` LittleFS, or `fnTNFS`).
     - `OP_RESET` (`$FF`/`$FE`/`$F8`) sets `boot_config = true` and mounts `/autorun.dsk` from LittleFS into Drive 0.
     - `OP_FUJI` (`$E2`) and `OP_NET` (`$E3`) construct a lazy `FujiDWPacket` (which reads `unit`, `command`, big-endian `param(i)`, and `data(len)` on demand from UART1), run `_transaction_handle_command()` for `$00` Ready / `$02` SendError / `$01` SendResponse, and otherwise dispatch into `fujiDevice::handlers` or `drivewireNetwork::processCommand()` (`NDevice` → `NetworkProtocolHTTP`/`TCP`/`UDP`/`TNFS`/`FTP`/`SSH`/`SMB`).
4. **Boot-to-CONFIG & Boot-to-Lobby Lifecycle (`fujiDevice.cpp`):**
   - At ESP32 boot, `drivewireFuji::setup()` loads `fnconfig.ini`, populates the 8 Host Slots and 4 Device Slots, and calls `insert_boot_device(boot_mode, ...)` — mounting `/autorun.dsk` on Drive 0 whenever `config_enabled = 1`.
   - `boot_mode = 0` → `/autorun.dsk` (`CONFIG`); `boot_mode = 1` → `/mount-and-boot.dsk`; `boot_mode = 2` → opens `tnfs://tnfs.fujinet.online/COCO/lobby.dsk` directly into Drive 0!

---

## 3. Universal `.pak` CLI Proposal: `run=X` & `.pak` `usage.txt` Help

Before detailing the Hat and FoggyNet plans, we adopt two cross-cutting `.pak` conventions that keep the release compact (reusing existing `.pak`s rather than duplicating 1 MB+ archives) and self-documenting:

### 3.1 The `run=X` Parameter (Default: `run=auto`)

Every `.pak` accepts an optional **`run=<mode>`** positional argument (or `-run=<mode>` flag in `tether`):
- **Default is `run=auto`:** Triggers the `.pak`'s natural autorun if it has one; if the `.pak` has no autorun, `run=auto` behaves identically to `run=none`.
- **`run=` or `run=none`:** Explicitly suppresses any autorun (no `autotype "DOS\r"`, no `autorun.dsk` mount, no `OP_RESET` on Hat, no `startup.cfg` `SDCX` launch), dropping straight to the BASIC `OK` prompt.
- **Explicit `run=X` modes** select alternate boot targets within the same `.pak`:

| `.pak` | `run=auto` (default) | `run=none` / `run=` | Additional `run=X` Modes |
|---|---|---|---|
| **`coco2-hdbdos-becker.pak`** | `none` (HDB-DOS BASIC `OK` with `hdb_dw0.dsk`) | BASIC `OK` (no `OP_RESET` on `hat`) | **`run=fuji`** (boot FujiNet `CONFIG`), **`run=lobby`** (boot Game Lobby), **`run=dos`** (autotype `DOS\r`) |
| **`coco3-hdbdos-becker.pak`** | `none` (CoCo 3 HDB-DOS BASIC `OK` with `hdb_dw0.dsk`) | CoCo 3 BASIC `OK` | **`run=fuji`**, **`run=lobby`**, **`run=dos`** |
| **`coco2-hdbdos-sdc.pak`** / **`coco3-hdbdos-sdc.pak`** | Without `-sdc`: `none`. With `-sdc`: `startup.cfg` (`SDCX`) | BASIC `OK` (skip `startup.cfg` auto-mount) | **`run=sdcx`**, **`run=dos`** |
| **`coco2-basic.pak`** / **`coco3-basic.pak`** | `none` (BASIC `OK`) | BASIC `OK` | **`run=dos`**, **`run=<PROG>`** (autotype `RUN "<PROG>"\r`) |
| **`coco2-nitros9-l1.pak`**, **`coco3-nitros9-l2.pak`**, **`coco3-nitros9-eou.pak`**, **`h-coco3-nitros9-eou.pak`** | **`dos`** (`autotype -delay 2500 "DOS\r"`) | Drops to BASIC `OK` (lets user `DIR` before typing `DOS`) | `run=dos` |
| **`on23-fdc.pak`** | `none` | BASIC `OK` | *(none — passive FDC keeps keyboard injector off)* |
| **Direct-boot OS & diagnostic `.pak`s** (`jamesbrown`, `foggy-jamesbrown`, `flat65280-nitros9-l1`, `deep65280-nitros9-l2`, `on9-fuzix-multicomp09`, `on9-gep9-hatvan`, `on9-turbo9os`, `on9-turbolab`, `on23-centiscope`) | Normal direct launch | Same as `run=auto` | *(no BASIC prompt)* |

### 3.2 Per-`.pak` Help (`usage.txt`)

Whenever a user passes any of **`help`**, **`-help`**, **`--help`**, **`h`**, **`-h`**, **`--h`**, or **`run=help`** alongside a `.pak` (e.g. `./tether.sh coco3-hdbdos-becker.pak help` or `./tether.sh coco3-hdbdos-becker.pak -h`):
1. `tether` intercepts the help request **before** opening any serial port or touching any board.
2. `tether` prints **`usage.txt`** from inside the `.pak` ZIP/directory (falling back to `README.md` if `usage.txt` is absent) and exits `0`.
3. Every `.pak` directory in `v5/paks/*/` gets a concise, plain-text **`usage.txt`** (20–35 lines, terminal-friendly) documenting its syntax, `run=X` values, board/RAM/host options (`coco2`/`coco3`, `cold`/`warm`, `hat`, `128k..2m`, `trace=...`, `drive0=...`/`dw0=...`/`-sdc`), and quick examples.
4. *(Note: `./tether.sh --help` with **no** `.pak` argument continues to print `tether`'s global CLI flag reference unchanged.)*

---

## 4. Part 2 — Engineering Plan: FujiNet Hat (Physical ESP32) for BASIC on `v5`

Goal: Running `./tether.sh coco3-hdbdos-becker.pak hat run=fuji cold` (or `coco2-hdbdos-becker.pak hat run=fuji`) boots straight into the physical ESP32 FujiNet Hat's `CONFIG` selector (and `run=lobby` boots into the Lobby) on **CoCo 2 (Centipede 32z)**, **real CoCo 3 (Centipede 32z)**, and **TFR/911H**.

### 4.1 Per-Platform Architecture & Checks

1. **Centipede 32z on CoCo 2 (`gerbil_sam64k` / `gerbil_gime`):**
   - Uses `on coco2 run rsbasic for coco2 with e1 with becker` (or `for coco3` for "Become CoCo 3").
   - `becker` claims `$FF41–$FF42` over UART0 (921,600 baud, non-inverted); Core 0 `becker::Pump()` drains `tx_ring` and `UartIrq` fills `rx_ring`.
   - `CONFIG` runs `WIFI.BIN`/`MAIN.BIN`/`FILES.BIN` (or `WIFI3`/`MAIN3`/`FILES3` in Become-CoCo-3), renders on both CoCo 2 TV and `http://localhost:8080/`.
2. **Centipede 32z on real CoCo 3 (`gerbil_io` + `gerbil_fdc.pio`):**
   - Uses `on coco3 run rsbasic for coco3 with e1 with becker`.
   - `$FF41–$FF42` is served directly by `IoIsDriven` in `gerbil_io_foreground()` (`0x100 | dbus`, no `SLENB#` needed, full 0.895 & 1.79 MHz compatibility).
   - `TRACE_MIRROR_SCREEN` live-mirrors `CONFIG`'s `LOGO` (PMODE4) and `WIFI3`/`MAIN3`/`FILES3` (40/80-col GIME text!) to `http://localhost:8080/` with zero `HALT#` lag.
   - **Important `cold` stub interaction:** When `CONFIG` finishes Mount & Boot and calls `coldStart()` (which clears `$0071` and jumps `[$FFFE]`), `gerbil_io` sees a clean CoCo 3 cold boot automatically — even with `cold_boot=1` (cold on launch only) or `cold_boot=2` (cold on every reset), `coldStart()` works cleanly without looping back into `CONFIG` because `fuji_mount_all()` already replaced Drive 0 on the ESP32!
3. **TFR/911H (`hamster_coco2` / `hamster_coco3`):**
   - Uses `on tfr911h run rsbasic for coco2|coco3 with e1 with becker`.
   - **Verify:** Confirm `becker::Pump()` is serviced in TFR/911H's Core 0 background loop for `hamster_coco2` and `hamster_coco3` (already serviced in `enhancements.h` — verify UART0 RX/TX ring throughput during 160 KB `autorun.dsk` + `lobby.dsk` loads and confirm GPIO 8 audio clearance when `audio` is not enabled).

### 4.2 Concrete Firmware & `.pak` Changes for FujiNet Hat

1. **Clean `OP_RESET` / `run=fuji` & `run=lobby` trigger on UART0 (`firmware/lib/devices/becker.h` + Tcl):**
   - Add a tiny Tcl command (or `Config(becker_init)` setting) executed right at `bye` after `BeckerPort::Install()`:
     - **`run=fuji` + `hat`:** Transmit `0xFF` (`OP_RESET`) on UART0 (and drain any stale RX bytes), forcing the ESP32 Hat into `boot_config = true` with `/autorun.dsk` mounted on Drive 0 even if a previous session left another disk mounted!
     - **`run=lobby` + `hat`:** Transmit `[0xE2, 0xD6, 0x02]` (`FUJI_SET_BOOT_MODE(2)`) followed by `[0xE2, 0x02]` (consume 1-byte status) so the ESP32 mounts `lobby.dsk` into Drive 0 before the CoCo boots!
     - **`run=none` / `run=auto` + `hat`:** Do **not** send `OP_RESET`; preserve whatever disks are currently mounted on the Hat (or let HDB-DOS boot directly to BASIC).
2. **Suppress `foggynet` goroutine in `tether` when `hat` is passed:**
   - Currently `coco*-hdbdos-becker/manifest.txt` sets `foggynet = true` unconditionally. When `hat` is present in `pakArgv`, `tether` should skip starting the unused `foggynet` server (and skip staging `hdb_dw0.dsk` if unused).
3. **HDB-DOS `DWRead` timeout check (`hdbdw3bc3t.rom` / `hdbdw3bckt.rom`):**
   - Our current Becker ROMs have a 2-second VSYNC timeout (`t` suffix) so `DIR 0` never hangs if no server is attached.
   - During `run=fuji` / `run=lobby` (especially `lobby.dsk` over TNFS or slow HTTPS requests via `N:`), the first `DWRead` can occasionally exceed 2 seconds on WiFi.
   - Verify whether `fujinet-lib`'s `bus_ready()` retry loop handles the 2-second timeout gracefully during `CONFIG` and `Lobby`; if TNFS sector reads timeout under WiFi jitter, build an alternate 8–10 second timeout Becker ROM (`hdbdw3bc3t.rom` with timeout bumped from 120 to 480 VSYNC ticks = 8 s) — still safe against hangs, generous for TLS/TNFS!
4. **Auto-`cold` on CoCo 3 when `run=fuji` or `run=lobby` is specified:**
   - On a real CoCo 3, HDB-DOS only executes `DOAUTO` (`AUTOEXEC.BAS`) on a **cold** boot (`$0071 != $55`). When `run=fuji` or `run=lobby` is passed on `coco3`, automatically default `Config(cold_boot)` to `1` (unless the user explicitly passed `warm`) so `AUTOEXEC.BAS` reliably launches `CONFIG`!

---

## 5. Part 3 — Engineering Plan: FoggyNet (Simulated FujiNet over USB) for BASIC on `v5`

Goal: Running `./tether.sh coco3-hdbdos-becker.pak run=fuji` (or `coco2-hdbdos-becker.pak run=fuji`) — with **no ESP32 Hat and no WiFi setup** — boots straight into the exact same FujiNet `CONFIG` UI, lets the user browse local SD (`-pak-state/.../foggynet/sd/`) and live TNFS servers (`tnfs.fujinet.online`, `apps.irata.online`), mount `.DSK` images into Slots 0–3, **Mount & Boot**, or press **`L`** for the **FujiNet Game Lobby** across all three platforms!

### 5.1 Phase F1 — Boot-to-CONFIG & Boot-to-Lobby Core (`host/internal/foggynet/`)

1. **`Options` & Boot-Disk State (`server.go`, `fuji.go`):**
   - Add to `foggynet.Options`:
     - `BootConfig bool` (true when `run=fuji` or `run=lobby`)
     - `BootMode byte` (`0` = CONFIG `autorun.dsk`, `1` = mount-and-boot, `2` = Lobby TNFS)
     - `ConfigDiskPath string` (path to staged read-only `autorun.dsk`)
   - Default Host Slots in `loadOrInitConfig()` (matching upstream `data/BUILD_COCO/fnconfig.ini`):
     - Slot 0: `"SD"` (maps to `<stateDir>/sd/`)
     - Slot 1: `"tnfs.fujinet.online"`
     - Slot 2: `"apps.irata.online"`
   - Implement `insertBootDevice(mode byte)`:
     - `mode == 0`: mount `ConfigDiskPath` (`autorun.dsk`) read-only in Slot 0 (`s.bootConfigActive = true`), without overwriting `s.cfg.DeviceSlots[0]`'s saved user slot config!
     - `mode == 2`: connect to `tnfs.fujinet.online` via existing `TNFSClient` (`tnfs.go`), open `/COCO/lobby.dsk` read-only, and mount it in Slot 0!
   - Update `opReset1`/`opReset2`/`opReset3` (`$FF`/`$FE`/`$F8`) in `server.go`: when `ConfigDiskPath != ""` and `s.bootConfig`, call `insertBootDevice(s.bootMode)` (matching `drivewire.cpp:op_reset()`).
   - Update `0xFF` (`FUJI_RESET`) in `fuji.go`: close open dir/appkey handles, re-apply `boot_mode` if `boot_config` is active (else keep mounted user slots).
2. **Add Missing Boot Control `OP_FUJI` Opcodes (`fuji.go`):**
   - **`0xD9` (`FUJICMD_CONFIG_BOOT`):** read 1 byte `enable`; set `s.bootConfig = (enable != 0)`. If `enable == 0` and `s.cfg.DeviceSlots[0].HostSlot == invalidHostSlot`, unmount Slot 0 (matches `fujiDevice.cpp:1529`).
   - **`0xD6` (`FUJICMD_SET_BOOT_MODE`):** read 1 byte `mode`; set `s.bootMode = mode`, `s.bootConfig = true`, call `insertBootDevice(mode)`.

### 5.2 Phase F2 — Protocol Completeness & Bug Fixes (`host/internal/foggynet/`)

1. **Fix `0xE7` (`FUJICMD_NEW_DISK`):**
   - Fix wire read from `261` bytes to the exact CoCo `fujinet-lib` layout (`fuji_create_new.c`): `numDisks:1, hostSlot:1, deviceSlot:1, filename[256]` (**259 bytes**).
   - For local SD host (`hostSlot == 0` / `"SD"`), create a blank `.dsk` of `numDisks * 315 * 512` bytes filled with `0xFF` (matching `drivewireDisk::write_blank`), persist slot config, and mount read-write!
2. **Implement `0xD8` (`FUJICMD_COPY_FILE`):**
   - Read `src_slot:1, dst_slot:1, copy_spec[256]` (`"srcPath|dstPath"`). Copy between local SD and TNFS hosts (lets `CONFIG` users download TNFS disks to their local FoggyNet `sd/` folder!).
3. **Implement `0xD1` / `0xD4` / `0xD5` (`DEVICE_ENABLE_STATUS` / `DISABLE_DEVICE` / `ENABLE_DEVICE`):**
   - Track per-device enabled flags (default enabled for slots `0x31..0x34` / `0x70..0x78`).
4. **Add `UDP` transport to `N:` (`network.go`):**
   - Extend `normalizeDeviceSpec` and `handleNetPacket` (`'O'`, `'S'`, `'R'`, `'W'`, `'C'`) to support `udp://host:port` (using `net.DialUDP` + background reader goroutine, matching our existing TCP pattern) so multiplayer Lobby games that use UDP work seamlessly.
5. **Optional `0xC2..0xD0` (`HASH_*` / `BASE64_*`):**
   - Trivial in Go (`encoding/base64`, `crypto/md5`, `crypto/sha1`, `crypto/sha256`, `crypto/sha512`) — ~80 lines in `fuji.go`, ensures any `fujinet-lib` app using ESP32 hash/base64 offload works on FoggyNet too.
6. **Disk image format note:**
   - `.dsk` (raw 256-byte sectors) already works in `localDiskFile` and `tnfsDisk`; add lightweight `.jvc` (optional 1..5 byte header skip) and `.vdk` (12+ byte header skip) offset detection so CoCo/Dragon archives on `tnfs.fujinet.online` mount cleanly!

### 5.3 Phase F3 — `tether` & `.pak` Integration + GPL-3.0 Compliance

1. **`tether` CLI & `.pak` Wiring (`host/cmd/tether/pak.go`, `tconsole.go`):**
   - Parse `run=<X>` (and `-run=<X>`) + help tokens (`help`, `-help`, `--help`, `h`, `-h`, `--h`, `run=help`).
   - On help token with a `.pak`: print `usage.txt` (fallback `README.md`) from the `.pak` and exit `0`.
   - On `run=fuji` (or `run=lobby`) with FoggyNet: pass `BootConfig: true`, `BootMode: 0` (or `2`), and `ConfigDiskPath: <pak>/autorun.dsk` into `foggynet.Options` (taking precedence over manifest `foggynet_drive0 = hdb_dw0.dsk`, while explicit `-dw0` still overrides if supplied!).
   - Persist FoggyNet state (`config.json`, `sd/`, `appkeys/`) under `-pak-state/<pak>/foggynet/` when `-pak-state` is provided (so user Host Slots and mounted disks survive across sessions!).
2. **GPL-3.0 Compliance for Bundled `autorun.dsk`:**
   - `autorun.dsk` itself contains only the 9 CoCo binary/BASIC files (no license text or source URL inside the disk image).
   - Therefore, wherever we bundle `autorun.dsk` (inside `coco2-hdbdos-becker.pak`, `coco3-hdbdos-becker.pak`, and `contrib/fujinet/` in releases):
     - Include unmodified **`autorun.dsk`** (copied from `fujinet-firmware/data/BUILD_COCO/autorun.dsk`).
     - Include **`COPYING`** (full GNU GPL v3 text) and **`NOTICE.txt`** naming the exact upstream source repos and pinned commit hashes (`FujiNetWIFI/fujinet-config`, `FujiNetWIFI/fujinet-lib`, `FujiNetWIFI/fujinet-firmware`) — and update `scripts/make-release.sh`'s `contrib/fujinet/NOTICE.txt` so `littlefs.bin`'s embedded `autorun.dsk` is equally documented.
3. **Optional Browser Console (`localhost:8080`) Visibility:**
   - Expose read-only FoggyNet status (`GET /foggynet.json`: Host Slots, Device Slots, active `N:` URLs) so users can see what's mounted without leaving the browser.

### 5.4 Phase F4 — Optional BASIC-Native Helpers & Future HydraPort Path

- **BASIC `FN.BIN` helper (optional, on `hdb_dw0.dsk`):** A small 6809 ML routine (`DEFUSR`) calling `JSR [$D93F]`/`[$D941]` so plain Color BASIC programs can fetch an HTTPS URL or JSON field in 5 lines of BASIC.
- **FujiDOS ROM evaluation:** Optional `rom=fujidos` variant if users want `FINFO` / `FUJIEXP` BASIC keywords built into ROM.
- **Future HydraPort (`$FF8A–$FF8F`) synergy:** Adding a FujiNet/Becker head on HydraPort ([io-port-hydra.md](file:///home/strick/modoc/coco-shelf/tfr9/v5/doc/io-port-hydra.md)) would allow CoCoSDC (`hdbsdc.rom` at `$FF40–$FF4B`) and FoggyNet/FujiNet to run simultaneously without `$FF42` contention.

---

## 6. Phased Implementation & Verification Roadmap

| Phase | Deliverable | Automated & Hardware Verification |
|---|---|---|
| **Phase 1** | Universal `run=X` parsing + `.pak` `usage.txt` help across all 20 `.pak`s | Go unit tests in `host/cmd/tether/pak_test.go`; `./tether.sh <pak> -h` for every `.pak`; `run=none` vs `run=auto` on `coco2-nitros9-l1.pak` & `coco3-hdbdos-sdc.pak`. |
| **Phase 2** | FoggyNet `boot_config`/`autorun.dsk` + `0xD9`/`0xD6`/`0xE7`/`0xD8`/`0xD1..D5` + UDP + GPL `COPYING`/`NOTICE.txt` in `coco*-hdbdos-becker.pak` | Go transcript tests in `host/internal/foggynet/foggynet_test.go` simulating full `CONFIG` & Lobby sequences (`OP_RESET`, `OP_FUJI` host/dir/mount/boot_mode, `OP_NET` HTTP/JSON/UDP). |
| **Phase 3** | FujiNet Hat `run=fuji` (`OP_RESET` on UART0) + `run=lobby` + `hat` skips `foggynet` goroutine + auto-`cold` on CoCo 3 | Live hardware tests on **TFR/911H (`yksi`)**, **CoCo 2 (`z201`)**, and **real CoCo 3 (`z444444`)** with both FoggyNet and physical FujiNet Hat: boot `CONFIG` → browse `tnfs.fujinet.online` → Mount & Boot a DECB game → boot Lobby (`L`) → verify `http://localhost:8080/` mirroring & 1.79 MHz stability. |
| **Phase 4** | Conformance cross-check & optional BASIC `FN.BIN` helper | Side-by-side wire log comparison between physical FujiNet Hat oracle (and XRoar + FujiNet-PC) and FoggyNet (`-foggynet-log`). |
