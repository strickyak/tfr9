# FujiNet: Terminology, Projects, Platforms and Topologies (December 2026)

Purpose: help someone put together a 6809/6309 system (`tfr911h`, `centipede32z`) that uses FujiNet services, either through the ESP32 FujiNet Hat or through the Go "FoggyNet" server inside `tether`.

## 0. Conventions and provenance

- **Scare quotes mean our own invention.** A term in "double quotes" such as "Native-Bus Appliance" is a label we made up for this document. It is not FujiNet vocabulary. Standard terms appear in **bold** or `code`, never in scare quotes.
- **Sources.** This was written on 2026-12-19. I read the GitHub READMEs, docs, build files and source of the repos listed in section 3. I could not read the fujinet.online wiki directly, only search summaries of it. Claims from the repos are the most reliable. Anything marked **(inferred)** is my reading, not a statement by the project. Anything marked **(unverified)** I could not confirm.
- **Snapshots examined.**

| Repo | Commit | Commit date |
|---|---|---|
| `fujinet-firmware` | `7dd291e` | 2026-12-19 |
| `fujinet-bus-controller-firmware` | `8141243` | 2026-12-18 |
| `fujinet-nio/fujinet-nio` | `ceb0aed` | 2026-11-22 |
| `FozzTexx/fujiversal` (submodule of the firmware) | `35cf737` | not recorded |

- **Volatility warning.** These repos are changing daily. Several carry `AGENTS.md` or `CLAUDE.md` files, so much of the code and many of the READMEs are being written or revised with AI assistance. Pin commit hashes when you depend on behaviour, and expect the READMEs to drift.

---

## 1. Glossary

### 1.1 The project and its products

| Term | Meaning |
|---|---|
| **FujiNet** | The open-source project, and also the ESP32 device. A "multi-peripheral emulator and WiFi network device" for vintage computers. It emulates disks, printers, modems, clocks and a network adapter. |
| **FujiNet hardware** | The ESP32 board running `fujinet-firmware`. Not an official term, but the repos use it, e.g. "official Atari FujiNet hardware". |
| **`fujinet-firmware`** | The canonical firmware repo, formerly `fujinet-platformio`. The same source builds for the ESP32 and for the PC. |
| **FujiNet-PC** | The canonical firmware compiled for Linux, macOS and Windows with CMake. It was the separate repo `a8jan/fujinet-pc` and has since been merged into `fujinet-firmware`. |
| **FujiNet Go** | A family of apps. Each one fuses a machine emulator with FujiNet-PC in one process. "Go" is the verb, not the language. |
| **FujiNet-NIO** ("New-IO") | A separate clean-room C++ rewrite in the `fujinet-nio` GitHub org. The older firmware is called "legacy" in its docs. |
| **FujiNet Game System** | The multiplayer game ecosystem: lobby, game servers and cross-platform clients. |
| **Lobby** | The server that lists and matches multiplayer games. |
| **CONFIG** | The program a FujiNet boots into when nothing is mounted. It sets up WiFi, browses hosts and mounts images. One per platform, in `fujinet-config`. |
| **FujiDOS** | CoCo only. HDB-DOS with FujiNet commands added. It is the boot ROM for the CoCo Fujiversal cartridge and the boot device in the CoCo FujiNet Go app. |
| **`N:` device** | The network adapter device. Opens URLs (TCP, UDP, HTTP(S), TNFS, SMB, FTP, Telnet, SSH). Parses JSON and XML. Does TLS for the retro machine. |
| **Fuji device** | The management device: adapter config, WiFi, host and device slots, mounting. |
| **Host slot / device slot** | A host slot names a TNFS, SD or HTTP source. A device slot holds a mounted disk image. The CoCo build has 4 DriveWire disk slots. |
| **AppKey** | A small per-application key/value store in the FujiNet, so apps can save state. |

### 1.2 Protocols, buses and links

| Term | Meaning |
|---|---|
| **SIO** | Atari 8-bit serial bus. |
| **IWM / SmartPort / Disk II** | Apple II drive interfaces. |
| **AdamNet** | Coleco ADAM's bus. |
| **IEC** | Commodore serial bus. |
| **ComLynx** | Atari Lynx's serial link. |
| **DriveWire** | Boisy Pitre's protocol, from 2003, for CoCo and Dragon. A PC acts as disk, printer, clock and serial server for a real CoCo, so the CoCo software side is stable. |
| **Becker port** | The DriveWire byte stream, either at I/O registers (`$FF41/$FF42` on a CoCo) or carried over TCP in emulators. Named after Gary Becker's CoCo3FPGA work. Default TCP port in the FujiNet Go CoCo app: 65504. |
| **DriveWire opcodes `0xE2` and `0xE3`** | FujiNet's extensions to DriveWire. `0xE2` is Fuji control, `0xE3` is the `N:` network device. Our `foggynet` implements both. I did not find a standalone spec for them **(unverified)**. |
| **FujiBus** | FujiNet's own packet protocol. It is SLIP-framed `FujiBusPacket` frames, 115200 baud by default on RS-232. Used between the ESP32 and a companion MCU, on the generic RS-232 bus, and natively by NIO. |
| **SLIP** | The framing used by FujiBus. Also used for Apple II SmartPort-over-SLIP. |
| **NetSIO** | Atari SIO carried over UDP to an emulator. |
| **Bus-over-IP (BoIP)** | The PC build's generic way to carry a bus over TCP to an emulator. Used by the CoCo, ADAM, RS-232, Lynx and IEC targets. |
| **`devrelay`** | The Apple II SmartPort-over-SLIP code path, for AppleWin. |
| **TNFS** | Trivial Network File System, the file protocol FujiNet uses to mount remote disk images. Daemon: `tnfsd`. |
| **`IOChannel`** | In the firmware, the transport abstraction under the buses: UART, USB-ACM, TTY/COM, BoIP. |

### 1.3 Hardware and boards

| Term | Meaning |
|---|---|
| **Fujiversal** ("FujiNet Universal") | A hardware architecture. An ESP32-S3 runs FujiNet and a Pico (RP2040/RP2350) sits on the retro machine's cartridge, ROM or ISA bus. They are linked by USB with FujiBus on top. Repo: `FozzTexx/fujiversal`. |
| **Companion MCU** | The Pico in a Fujiversal setup. |
| **DBC** | What the firmware calls the companion MCU. `FUJI_DEVICEID::DBC = 0xFF`. The repo `fujinet-dbc-clients` is described as "Direct Bus Controllers". I read DBC as "Direct Bus Controller" **(inferred)**. |
| **`fujinet-bus-controller-firmware`** | The Pico firmware for the DBC. It emulates ROM, a WD1773 floppy controller and the CoCoSDC command mode, among others. |
| **FujiApple / FujiLoaf / FujiMac** | Names of specific boards (`fujiapple-rev0`, `fujiloaf-rev0`, `fujimac-rev0`). |
| **PicoROM / PicoPAC / PiRTO II / PlusCart-Pico / Minty / OneROM** | Third-party Pico-based ROM and cartridge emulators. Some are forked into FujiNet targets. OneROM is mentioned as a hoped-for target. |
| **`PINMAP_COCO_CENTIPEDE`** | An upstream pinmap whose comment says "Centipede board shares bitbanger pinout". Whether that Centipede is our Copico Centipede 32z family is **unverified**. |

### 1.4 Software-development terms

| Term | Meaning |
|---|---|
| **`BUILD_*` macros** | One platform macro per firmware build: `BUILD_ATARI`, `BUILD_APPLE`, `BUILD_ADAM`, `BUILD_COCO`, `BUILD_IEC`, `BUILD_LYNX`, `BUILD_MAC`, `BUILD_RS232` and others. |
| **`FUJINET_TARGET`** | The CMake equivalent for the PC build: `ATARI`, `APPLE`, `COCO`, `RS232`, `LYNX`, `ADAM`. |
| **`systemBus`** | The class each bus directory defines. One bus per build. |
| **"legacy bus"** | The upstream name for buses (CX16, RC2014, S-100 SPI) that predate the shared device base and fail to compile against it. NIO also uses "legacy" for the old firmware's buses. |
| **`fujinet-lib`** | The client-side library an application links to talk to FujiNet. 18 platforms, including `coco`. |
| **`defoogi`** | A Docker container with the cross-compilers and disk tools used to build FujiNet software. |
| **Meatloaf** | A GPL project for Commodore IEC. Its virtual-filesystem code is part of the firmware's IEC support. |

### 1.5 Names that are easy to confuse

| Looks like | Is actually |
|---|---|
| **FujiNet Go** | An emulator-plus-FujiNet app. Not the Go language. |
| **Go** in `FujiNetWIFI/servers` | The Go language. Used for game and app back-ends. |
| **FujiNet-PC** | The firmware port. It is *not* a protocol re-implementation. FoggyNet is a re-implementation. |
| **NIO** | A separate rewrite, speaks FujiBus. It is not "FujiNet-PC". |
| **FoggyNet** | Our project. I found it nowhere upstream. |
| **Centipede** | Upstream pinmap name vs. our `centipede32z`. See above. |

---

## 2. Topologies: how the approaches differ

### 2.1 Four questions that separate the approaches

1. **Where does the FujiNet "brain" run?** (the code that answers the retro machine's commands and makes the network calls) On an ESP32, a PC, an RP2350, or the retro machine itself.
2. **Whose code is it?** The canonical firmware, a clean-room rewrite, or an unrelated server for the same bus.
3. **How does the retro CPU reach it?** Through its real bus or serial pins, through a bus-emulating MCU, through an emulated device, or through a USB tether.
4. **What extra hardware is needed?** ESP32, Pico, cable, nothing.

### 2.2 The protocol stack, and where each approach cuts it

```
L5  Services     TNFS servers, game/lobby servers, HTTPS sites, weather/news
L4  Network      N: device logic: URL parsing, TCP/UDP/HTTP(S), TLS, JSON/XML, TNFS client
L3  Device       Fuji device (slots, mount, config), disk images, clock, printer
L2  Command      DriveWire opcodes (+0xE2/0xE3)   |  FujiBus   |  SIO / IWM / AdamNet commands
L1  Link         Becker $FF41/$FF42 or serial bit-bang/UART  |  SLIP / USB-CDC  |  UDP / TCP (BoIP)
L0  Physical     CoCo cartridge/serial pins, USB, WiFi
```

- **Canonical firmware (ESP32 or PC)** implements L1 to L4 together.
- **Clean-room rewrites (NIO, FoggyNet)** reimplement L2 to L4 and usually do not share code with the canonical firmware.
- **DriveWire servers** reimplement L2 and L3 for the DriveWire core opcodes only. They do not implement `0xE2` and `0xE3` **(inferred)**.
- **L5** is shared by every approach.

### 2.3 Categories ("our names")

| Category | Brain runs on | Code lineage | Bus attach | Extra hardware | Instances |
|---|---|---|---|---|---|
| **"Native-Bus Appliance"** | ESP32 | Canonical | Retro machine's own bus pins into the ESP32 | The FujiNet board | Atari SIO, Apple IWM, ADAM, CoCo/Dragon DriveWire, Lynx, IEC. **Our Hat.** |
| **"Two-Brain Appliance"** | ESP32-S3 plus Pico (DBC) | Canonical, plus separate Pico firmware | Pico emulates ROM/cart or floppy controller; ESP32 talks FujiBus over USB-CDC | ESP32-S3 plus Pico card | Fujiversal boards: MSX, ISA, CoCo cart, NES, Intellivision, and others. Also Mac 68k (Pico over 2 Mbaud UART). |
| **"Emulator Twin"** | PC | Canonical firmware compiled for the PC | Emulator speaks BoIP, NetSIO or SLIP to it over loopback TCP/UDP | None | FujiNet-PC with Altirra, atari800, AppleWin, XRoar |
| **"Cable Twin"** | PC | Canonical firmware | Real machine over a serial cable (SIO2PC/USB) | A cable | FujiNet-PC for Atari. CoCo: **unverified**; the PC CoCo target appears BoIP-only. |
| **"Fused Appliance"** | Same process as the emulator | Canonical, as a shared library | Loopback TCP inside one app | None | FujiNet Go (about 20 desktop apps plus Android) |
| **"Clean-Room Sibling"** | ESP32-S3, Pico 2 W, POSIX | New C++ rewrite | FujiBus over SLIP on USB-CDC, TCP, UART; some legacy-bus transports planned | Varies | FujiNet-NIO |
| **"Protocol Stand-In"** | PC | Independent, same bus | Real serial cable or the Becker port | USB-serial adapter | DriveWire servers (DW4, pyDriveWire, `drivewire-rs`), RetroServer |
| **"Tethered Stand-In"** | PC, reached through a USB tether from a bus-emulating board | Independent clean-room | Becker byte stream carried over USB COBS packets from the RP2350 board | The RP2350 board itself | **FoggyNet inside `tether`** |
| **"Service Shim"** | PC or cloud | Independent | The retro machine uses its *own* network device; nothing emulates a FujiNet | None | `fujinet-uci-relay` (C64 Ultimate) |
| **"Device-on-Host"** | The retro/handheld machine itself | Reimplementation in C | The host's own network stack | None | `fujinet-nio-palmOS` |
| **"Shared Back-End"** | Cloud, PC, SBC | Servers any approach talks to | n/a | n/a | `servers`, `fujinet-lobby`, `tnfsd` |

"Shared Back-End" is not a competing approach. It is the L5 layer every other category depends on.

### 2.4 Diagrams

**"Native-Bus Appliance"** (the FujiNet Hat on the CoCo/tfr911h)
```
 6809/6309 ---Becker/UART---> [ESP32: FujiNet firmware] ---WiFi---> internet / TNFS
              ($FF41/$FF42     L1..L4 in canonical code
               or bit-bang)
```

**"Two-Brain Appliance"** (Fujiversal)
```
 retro bus <--> [Pico/RP2350: DBC, emulates ROM/floppy] ==FujiBus/USB-CDC== [ESP32-S3: FujiNet] ---WiFi--->
```

**"Emulator Twin" and "Fused Appliance"**
```
 [XRoar emulator] --Becker/TCP 65504--> [FujiNet-PC (COCO target)] ---> internet
   separate processes ("Twin") or dlopen'd into one app ("Fused Appliance", FujiNet Go)
```

**"Tethered Stand-In"** (FoggyNet)
```
 6809/6309 --Becker regs $FF41/$FF42--> [RP2350 board firmware]
                                           == USB COBS packet type P_FOGGYNET = 184 ==>
                                    [PC: tether (Go) -> foggynet package] ---> internet / TNFS
                                    L2..L4 reimplemented in Go; L1 is ours
```

### 2.5 Where our two options sit

| Our option | Category | Relationship to upstream |
|---|---|---|
| Hat (rev 40C or 41D) | "Native-Bus Appliance" | Runs the canonical firmware, so it is the compatibility oracle. |
| FoggyNet in `tether` | "Tethered Stand-In" | Independent L2 to L4 reimplementation. Conformance must be tested against the oracle. |

The closest family members are the "Clean-Room Sibling" (NIO, same philosophy, different wire protocol) and the "Protocol Stand-In" (DriveWire servers, same bus, narrower scope).

---

## 3. Repositories

### 3.1 Canonical FujiNet (org `FujiNetWIFI`)

| Repo | What it is | Languages and tools |
|---|---|---|
| `fujinet-firmware` | The firmware. ESP32 and PC builds, all platforms. The wire-level specification, in practice. | C and C++ (about 78% C, 16% C++ by bytes, probably including vendored code), Python build scripts, HTML web UI |
| `fujinet-bus-controller-firmware` | Pico/RP2350 DBC firmware: ROM emulation, WD1773, CoCoSDC mode, MSX and ISA cards | C++, `picotool`, CMake/Makefile; boards `picorom` and `msxrp2350` |
| `fujinet-dbc-clients` | Console-side loaders, boot blocks and boot ROMs for the DBC. **Empty at last check.** | n/a |
| `fujinet-hardware` | Schematics and design files, with a `Coco/` directory (Rev000, Rev0000, a Dragon adapter, One-ROM-Fire-28C, ROM) | Diptrace |
| `fujinet-config` | The CONFIG program, cross-platform | C, assembly, cross-compiled in `defoogi` |
| `fujinet-lib` | Client library for apps. 18 platforms. CoCo uses `bus/coco/` with `dwread.c`, `dwwrite.c` and `fuji_bus_call.s`. | C (520 KB), assembly, Python, Makefiles |
| `fujinet-apps`, `fujinet-build-tools` | App collection, and templates and scripts for building FujiNet apps | cc65-oriented makefiles |
| `fujinet-emulator-bridge` | NetSIO hub so Altirra can use FujiNet-PC | Python |
| `fujinet-go-*` | The FujiNet Go apps, one repo per platform per form factor | C, C++, Objective-C, Kotlin |
| `fujinet-go-desktop-flatpaks` | Flatpak remote for all the desktop Go apps | n/a |
| `servers` | Game and app back-ends | **Go** 78%, Python, PHP |
| `fujinet-lobby`, `fujinet-news`, `fujinet-weather`, `fujinet-iss-tracker`, `fujinet-5cardstud`, `fujinet-fujitzee`, and others | Multi-platform client apps and their servers | C, assembly; some Go |
| `tnfsd` | TNFS server | C (MIT licensed), Python tests |
| `fujinet-manuals`, `fujinet-flasher`, `fujinet-bringup` | Docs, an ESP flasher GUI, and sample code for new-hardware bring-up | |

### 3.2 Related repos and organizations

| Repo | What it is |
|---|---|
| `fujinet-nio/*` | The NIO rewrite: `fujinet-nio`, `fujinet-nio-lib` (client C library), `fujinet-nio-driver` (MS-DOS driver), `nio-config`, `fujinet-nio-hardware`, and others. |
| `dillera/fujinet-nio-palmOS` | NIO device side inside Palm OS apps. |
| `FozzTexx/fujiversal` | The Fujiversal Pico firmware, a submodule of the firmware repo. Needs GCC 11 or newer and C++17. |
| `FozzTexx/defoogi` | The build container. Includes cc65, **CMOC** (6809), z88dk and others. |
| `a8jan/fujinet-pc`, `a8jan/fujinet-pc-launcher` | The original PC port (now merged), and a launcher bundling `fujinet-pc`, the NetSIO hub and Altirra's custom device. |
| `djtersteegc/Coco-FujiNet` | Early CoCo board testing. The README now points to `fujinet-hardware`. |
| `sidchoudhuri/fujinet-uci-relay` | The Go relay for C64 Ultimate. |
| `RetroCoreLabs/RetroServer` | .NET server for TNFS, Econet and DriveWire. |
| `justindthomas/drivewire-rs` | Rust DriveWire 3/4 server. |
| DriveWire 4, `pyDriveWire`, DriveWire Lite | Older DriveWire servers, in Java, Python and C. |
| Meatloaf (`idolpx`) | The IEC firmware project merged into FujiNet's IEC support **(inferred from `lib/meatloaf` provenance)**. |

### 3.3 Our own (local)

| Path | What it is |
|---|---|
| `~/modoc/coco-shelf/tfr9/v5/firmware/` | RP2350B firmware for both boards, C++ with Pico SDK, with an embedded Tcl 6.7c. |
| `host/cmd/tether` and `host/internal/foggynet` | The Go host tool and the simulated FujiNet and DriveWire server. |
| `host/cmd/tnfsd`, `host/cmd/tnfsfuse` | A read-only Go TNFS server and a FUSE client. |

---

## 4. Retro platforms

### 4.1 Platforms with upstream FujiNet buses

| Platform | Bus | ESP32 build | PC build | Notes |
|---|---|---|---|---|
| Atari 8-bit | SIO | Yes | Yes | The flagship. NetSIO for emulators. Real machine over a cable. |
| Apple II (and III) | SmartPort, Disk II | Yes | SmartPort over SLIP only | Targets AppleWin. |
| Coleco ADAM | AdamNet | Yes, own FreeRTOS task | Yes, BoIP | |
| **CoCo / Dragon** | **DriveWire** (UART, USB-CDC, Becker) | Yes | Yes, BoIP | PC build omits modem, cassette and CP/M devices. Disk, printer, clock, network and Fuji device are present. Cartridge ROM formats supported: `CoCoCartROM`, and the PMD 85 ROM modules. |
| Atari Lynx | ComLynx | Yes | Yes | |
| Commodore (C64, X16 over IEC) | IEC | Yes | No | Built on the IECDevice library. |
| Macintosh 68k | Floppy port | Yes | No | ESP32 plus a Pico at 2 Mbaud. |
| Generic serial | RS-232 FujiBus | Yes | Yes | H89, MS-DOS and every Fujiversal board. |
| Legacy: CX16 I2C, RC2014, S-100 SPI | various | Fails to compile against shared base | No | |

### 4.2 Platforms through the Fujiversal Pico route

MSX, PC ISA/PCjr, **CoCo** (RP2350B cartridge with FujiDOS), TRS-80 Model I, S-100, ZX Spectrum, NES, Sega Master System, Atari 2600/5200/7800, Intellivision, ColecoVision, Odyssey 2, Channel F, Astrocade, Arcadia 2001, RCA Studio II.

### 4.3 Client-side platforms (`fujinet-lib`)

adam, apple2, atari, atari5200, c64, **coco**, coleco, h89-cpm, h89-hdos, lynx, model2, msdos, msx, nes, pmd85, s100-cpm, trs80m1, zxspectrum.

### 4.4 Emulators paired in FujiNet Go

Altirra and atari800, AppleWin, **XRoar** (CoCo and Dragon), adamcore, openMSX, MesenCE, jzIntv, Stella, 86Box, and more. The CoCo one runs XRoar 1.11 headless, with CoCo 2 and CoCo 3 and a live 6809/HD6309 switch.

### 4.5 CoCo-specific facts that matter for us

- Upstream CoCo FujiNet is **DriveWire over a serial link**. On a stock CoCo that is the inverted bit-banger. The firmware sets `rxInverted` and `txInverted` for the standard UART build. Upstream's Centipede pinmap skips the inversion. Our notes say the Centipede/41D hat is non-inverted at 921600 baud.
- Client side, CoCo software uses **CMOC** (C for 6809) and a 6809 assembly stub (`fuji_bus_call.s`). The boot ROM is HDB-DOS (FujiDOS).
- The Dragon is a first-class sibling: CONFIG ships Dragon images and `.DWL` files.

---

## 5. Modern hardware assistance platforms

| Platform | Role | Where used |
|---|---|---|
| **ESP32** (classic, with PSRAM) | Original FujiNet MCU. The Atari v1 hardware. | `fujinet-v1-8mb` and similar |
| **ESP32-S3** | Newer FujiNet boards, USB host. Required for Fujiversal because it is the USB host to the Pico. | `esp32-s3-wroom-1-n16r8` and others |
| **ESP32 DevKitC** | Dev boards, used by the CoCo builds (`fujinet-coco-devkitc`) | CoCo |
| **RP2040 / RP2350 / RP2354A / RP2354B** | Companion MCU. Emulates ROM, a floppy controller, or a cartridge by cycle-accurate bus handling with PIO. | Fujiversal, Mac, Pico carts |
| **RP2350B on a Core2350B carrier** | The CoCo Fujiversal prototype (`coco_proto_260402`) | `fujiversal-drivewire` |
| **Raspberry Pi Pico 2 W** | Runs NIO itself as a complete FujiNet (Wi-Fi via the CYW43439). Brought up on a real board 2026-11-16. | NIO |
| **RP2350 bridges** | Zorro (Amiga) and Springboard (Handspring Visor) bridge skeletons | NIO |
| **PIO (RP2 programmable I/O)** | Bus timing: `.pio` files for CoCo, MSX and ISA | bus-controller firmware |
| **Raspberry Pi (SBC)** | `FujiNetPi` appears as a NIO machine profile. Also a common DriveWire server host. | NIO, DriveWire |
| **Our RP2350B boards** | `tfr911h` and `centipede32z` already contain the RP2350B and emulate the bus, memory and floppy; they are themselves the "companion MCU" in this vocabulary **(inferred)** | local |

---

## 6. Languages and base platforms

### 6.1 Firmware

| Component | Language | Base platform | Build |
|---|---|---|---|
| `fujinet-firmware` ESP32 | C and C++ | **ESP-IDF** under **PlatformIO** (`framework = espidf`, `espressif32@6.10.0`), **FreeRTOS**, lwIP, mbedTLS, LittleFS | `build.sh` generates `platformio.ini` from `build-platforms/*.ini`. `build_platform`, `build_bus` and `build_board` pick the target. |
| `fujinet-firmware` PC | C and C++ | POSIX or Win32. **No RTOS**: a cooperative task manager (`lib/task`) replaces FreeRTOS. | CMake (`fujinet_pc.cmake`, `FUJINET_TARGET`) |
| Fujiversal / bus controller (Pico) | C++17 | **Pico SDK 2.3.x**, `arm-none-eabi-gcc` 11 or newer (10.3.1 minimum for some), CMake and Ninja, PIO assembly | Built and flashed by the ESP32 firmware at boot via PICOBOOT |
| **FujiNet-NIO** | **C++20** | ESP32-S3 via ESP-IDF and PlatformIO. POSIX via CMake. Pico 2 W via Pico SDK and raw lwIP. | `build.sh`, profiles per board |
| Our firmware (`tfr911h`, `centipede32z`) | C++ | Pico SDK, RP2350B, TinyUSB | `make`, scripts |

### 6.2 Host and PC side

| Component | Language | Notes |
|---|---|---|
| FujiNet-PC | C/C++ | The firmware itself |
| FujiNet Go | C core, C++ (Qt), Objective-C (AppKit), C (GTK4, Win32), Kotlin (Android) | Native toolkits only. Emulators embedded as C/C++ cores. |
| `tether` / FoggyNet (ours) | **Go** | Static binaries for Linux, macOS and Windows |
| `servers`, `uci-relay` | **Go** | Back-end services |
| DriveWire servers | Java (DW4), Python, C, Rust, C# | |
| `fujinet-emulator-bridge` | Python | |

### 6.3 Retro-side (client) code

| CPU | Language and compiler |
|---|---|
| 6502 | C with **cc65**, assembly (Macroassembler AS) |
| **6809** | C with **CMOC**, assembly |
| Z80 | C with **z88dk** |
| 8048, F8, 2650, 1802 and other | Macroassembler AS |

Build container: `defoogi`.

### 6.4 Things the base platforms imply

- Anything that touches FreeRTOS tasks (the ADAM bus task is pinned to one core) cannot be assumed on the PC build.
- The firmware repos have strict layering tests, such as `no_build_ifdefs_in_fujidevice`, and forbid adding globals. Pull requests that cut across layers will be rejected.
- WiFi and TLS: on ESP32 it is mbedTLS. On PC it is the host's stack. FoggyNet gets Go's `crypto/tls` for free.

---

## 7. Things you might want but did not ask for

### 7.1 What FoggyNet has to reproduce (the conformance surface)

Based on what the CoCo firmware dispatches, a stand-in has to cover:
- DriveWire core: `OP_NOP`, `OP_TIME`, `OP_DWINIT`, `OP_INIT`/`OP_TERM`, `OP_READEX`/`REREADEX`, `OP_WRITE`/`REWRITE`, `GETSTAT`/`SETSTAT`, serial and printer opcodes.
- Fuji device (`0xE2`): adapter config, WiFi status and scan, host and device slots, and mount. Beyond that, the clock, AppKeys and directory access exist in the firmware but I did not map them to `0xE2` sub-commands **(unverified)**.
- `N:` device (`0xE3`): open, read, write, status and close, plus URL schemes and JSON/XML parsing. Upstream also has newer behaviour such as `set_prefix`, which I know only from a search summary **(unverified)**.
- Disk image formats: JVC, VDK, DMK, `.dsk`.
- CONFIG and FujiDOS expectations (what they probe at boot).

Where to read the truth: `lib/bus/drivewire/`, `lib/device/drivewire/`, `include/fujiCommandID.h` and `include/fujiDeviceID.h` in the firmware, and `bus/coco/` in `fujinet-lib` for the client's view. These are the de facto specification **(inferred)**.

### 7.2 A reference setup for testing

- **Reference implementation:** FujiNet Go CoCo, or FujiNet-PC COCO target with XRoar.
- **Same stream, two servers:** run the same HDB-DOS or CONFIG session against the reference and FoggyNet, then compare traces.
- **Core protocol cross-check:** a DriveWire server (DW4 or `drivewire-rs`) for opcodes that aren't FujiNet extensions.
- **Real-hardware oracle:** the Hat, when it is available.

### 7.3 Licensing

- `fujinet-firmware`, `fujinet-lib`, `fujinet-nio` and `fujinet-uci-relay`: **GPL-3.0**. `tnfsd`: **MIT**. `servers`: no license detected.
- Our release ships FujiNet ESP32 images with a GPL `COPYING`.
- A clean-room reimplementation avoids copying GPL code, but if source is reused or translated the GPL applies. This is a project policy question, not legal advice.

### 7.4 Services outside the device

- Most game servers are **HTTPS only**. That is why the Commodore Ultimate needed a relay. For us it means the PC-side Go TLS stack is an advantage.
- FujiNet games are multi-platform: a CoCo client and an Atari client may share a table via the lobby, so protocol quirks on the server side matter.

### 7.5 Naming and docs hazards

- Use "simulated FujiNet" for FoggyNet in docs. Avoid "FujiNet-PC".
- The upstream "legacy" label and NIO's "legacy" label mean different things. Say which.
- READMEs for new work (NIO, Fujiversal) are partly AI-generated and change daily. Check the commit date before trusting a claim.

### 7.6 Community and contact points

- Discord (`discord.gg/7MfFTvD`) and the AtariAge threads named in the firmware README.
- The `#FujiNet` hardware thread is on AtariAge, the software thread is separate.
- The FujiNet web site is `fujinet.online` and the wiki is `github.com/FujiNetWIFI/fujinet-platformio/wiki`. I did not read the wiki.

### 7.7 Suggested reading order

1. `fujinet-firmware/lib/README.md` and `lib/bus/README.md` for the layering.
2. `lib/bus/drivewire/`, `lib/device/drivewire/`, `include/fujiCommandID.h` for what CoCo speaks.
3. `fujinet-lib/bus/coco/` for the client side.
4. `fujinet-go-coco-desktop/README.md` for the reference setup.
5. `fujinet-nio/docs/architecture.md` for a clean-room design to compare with ours.
6. `fujinet-bus-controller-firmware` for how the Pico side emulates a CoCo cartridge.

### 7.8 Open questions

- Does the PC CoCo target ever drive a real serial port, so a PC could stand in for the Hat on a real CoCo? Only BoIP appears wired in `drivewire.cpp`. **(unverified)**
- Is the upstream "Centipede" pinmap the same board family as our `centipede32z`?
- Is there a written spec of the `0xE2`/`0xE3` extensions apart from the source?
- Does NIO plan a DriveWire or CoCo transport? I found none in the November 2026 snapshot.
- Does `fujinet-dbc-clients` (empty) have a CoCo boot ROM plan beyond `hdbdw3bc3.rom` in `fujinet-bus-controller-firmware`?
