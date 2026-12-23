# TFR/911H & Centipede 32z Pre-Compiled Release (`v5`)

This archive contains everything needed to install, upgrade, and run the **TFR/911H** single-board computer (`RP2350B` + `HD63C09E` / `MC6809E`) and the **Copico Centipede 32z** CoCo 2 cartridge from **Linux**, **macOS**, or **Windows** — no compiler, Pico SDK, or Go toolchain required.

Unfortunately Coco3 hardware is not really supported yet.
Someone got it working, but that has not been included here yet.
However some of this firmware makes a Coco2 act more like a Coco3.

This release is now based on *.pak files for distributing software to run on your 6809.
The *.pak format is the same as a zip file with compression disabled ("zip -0" on Linux).
You can also unzip a `*.pak` to inspect or modify its files and run the resulting directory directly with `-pak=<dir>` (use `-pak-state=<dir>` to keep disk writes across runs).
Learning how to use this format will be essential to success with these boards.
We will need a better tutorial on that, but these notes should get you started.
See the `-pak-state=<dir>` feature at the end of this document.

NitrOS-9 support for the FujiNet Hat (bodged 40C or bodged 41D version) is in `jamesbrown.pak`, and **`foggy-jamesbrown.pak`** runs the exact same JamesBrown environment **without a physical ESP32 FujiNet Hat** by tunneling FujiNet/DriveWire over USB to `tether`'s built-in `foggynet` server.
It should be in most of the paks, but it's not there yet.
You can probably copy the OS9 binaries yourself from the CMDS directory
if you like.

---

## Contents of This Release

```text
tfr9-release-<date>/
├── README.md                     # This guide (Cold Install, Upgrade Install, Guest Systems)
├── jamesbrown-fujinet-guide.md   # FujiNet guide (hosts, /x0-/x3 mounting, apps)
├── jamesbrown-manual.pdf         # JamesBrown NitrOS-9 Level 2 user manual
├── io-map.md                     # Hardware $FFxx I/O address map reference
├── tether.sh                     # Self-contained POSIX launcher for bin/tether.<os>-<arch>.exe
├── systest-paks.sh               # Self-contained live hardware .pak verification suite (stdlib Python 3)
├── *.pak                         # Immutable stored-ZIP software packs (unzip any .pak for raw images):
│   ├── coco2-basic.pak           #   CoCo 2 64 KB Disk Extended Color BASIC 1.1 (TFR/911H & Centipede 32z)
│   ├── coco3-basic.pak           #   CoCo 3 512 KB Super Extended Color BASIC 2.1 (TFR/911H & Centipede 32z)
│   ├── coco2-nitros9-l1.pak      #   NitrOS-9 Level 1 via CoCo 2 floppy boot + basic09/runb (both boards)
│   ├── coco3-nitros9-l2.pak      #   NitrOS-9 Level 2 (512 KB CoCo 3 80T floppy boot + basic09/runb, both boards)
│   ├── flat65280-nitros9-l1.pak  #   NitrOS-9 Level 1 (flat65280 serial console, both boards)
│   ├── deep65280-nitros9-l2.pak  #   NitrOS-9 Level 2 (deep65280 512 KB serial console, both boards)
│   ├── jamesbrown.pak            #   NitrOS-9 Level 2 + FujiNet (ESP32 hat) + Unix tools + Basic09 (both boards)
│   ├── foggy-jamesbrown.pak      #   NitrOS-9 Level 2 + FoggyNet (USB simulated FujiNet, no ESP32 needed, both boards)
│   ├── on9-gep9-hatvan.pak       #   Hatvan OS (gep9 EMBIGGEN paged MMU, TFR/911H)
│   ├── on9-fuzix-multicomp09.pak #   FUZIX 6809 Unix (multicomp09 256 KB banked RAM, TFR/911H)
│   ├── on9-turbo9os.pak          #   Built-in Turbo9OS + Basic09 ROM (TFR/911H)
│   ├── on9-turbolab.pak          #   TurboLab 4-phase cycle-accurate 6309 bus tracer (TFR/911H)
│   ├── on23-centiscope.pak       #   Passive 6809/6309 bus cycle logic analyzer (Centipede 32z on CoCo 1/2/3)
│   └── on23-fdc.pak              #   Minimal zero-SLENB# FDC + Disk 1.1 cartridge (Centipede 32z on CoCo 3 & 1/2)
├── bin/                          # Firmware UF2s + static tether binaries:
│   ├── tfr911h.uf2               #   TFR/911H RP2350B firmware image
│   ├── centipede32z.uf2          #   Centipede 32z RP2350B firmware image
│   ├── paks_test.py              #   Stdlib-only Python 3 .pak test runner (invoked by systest-paks.sh)
│   ├── tether.linux-amd64.exe    #   Linux x86_64
│   ├── tether.linux-386.exe      #   Linux 32-bit x86 (full release)
│   ├── tether.linux-arm-7.exe    #   Linux 32-bit ARMv7 / Raspberry Pi OS 32-bit (full release)
│   ├── tether.linux-arm64.exe    #   Linux 64-bit ARM64 / Raspberry Pi OS 64-bit (full release)
│   ├── tether.mac-arm64.exe      #   macOS Apple Silicon (full release)
│   ├── tether.mac-amd64.exe      #   macOS Intel x86_64 (full release)
│   ├── tether.win-amd64.exe      #   Windows 64-bit x86_64 (full release)
│   └── tether.win-386.exe        #   Windows 32-bit x86 (full release)
└── contrib/fujinet/              # FujiNet ESP32-DevKitC images + esptool (Linux amd64) + GPL COPYING
```

### Host OS Notes

* **Linux USB serial permissions:** Ensure your user belongs to the serial group (`dialout` on Debian/Ubuntu, `uucp` on Arch/Fedora) so `/dev/ttyACM*` and `/dev/ttyUSB*` open without `sudo`:
  ```sh
  sudo usermod -aG dialout "$USER"   # log out and back in once after adding
  ```
* **macOS Gatekeeper quarantine:** If macOS blocks unsigned binaries downloaded in a `.zip`, clear the quarantine attribute once after unzipping:

  ```sh
  xattr -dr com.apple.quarantine .
  ```

* There is also a way to allow the tether program to run using macOS GUI:
  `System Settings → Privacy & Security`. Scroll down to the Security section at the bottom. After macOS blocks an unsigned app or binary from running, an "Open Anyway" button appears right beneath the warning message there. (Note: On macOS Monterey and older, this was called System Preferences → Security & Privacy under the General tab.)


* **Windows PowerShell / CMD:** Pass flags with a space instead of `=` and quote values containing commas (PowerShell splits unquoted `=` and `,`), for example:
  ```powershell
  .\bin\tether.win-amd64.exe -wire COM5 -just-get-label
  .\bin\tether.win-amd64.exe -wire COM5 coco3-basic.pak
  ```

---

## Understanding the 16 MB Flash Layout

Both TFR/911H and Centipede 32z carry 16 MB of onboard QSPI flash divided into three independent regions:

| Flash Offset | XIP Address | Size | Purpose |
|---|---|---|---|
| `0x000000 .. 0x3FFFFF` | `0x10000000 .. 0x103FFFFF` | 4 MB | **Firmware (`bin/tfr911h.uf2` or `bin/centipede32z.uf2`)** — RP2350B code + built-in ROMs |
| `0x400000 .. 0xEFFFFF` | `0x10400000 .. 0x10EFFFFF` | 11 MB | **LittleFS Flash Storage (`/`)** — persistent on-board files & `/rc` scripts |
| `0xFFF000 .. 0xFFFFFF` | `0x10FFF000 .. 0x10FFFFFF` | 4 KB | **Board Flash Label** — e.g. `p=1,b=tfr9,v=911h,mhz=250,id=t1,name=Desk911` |

Choose **Case 1 (Cold Install)** or **Case 2 (Upgrade Install)** below depending on the current state of your board.

---

## Case 1: Cold Install (New Board, Blank Flash, or Foreign Flash Contents)

Use **Cold Install** when a board has never been programmed, has uninitialized flash, or previously held unrelated firmware/files. Cold Install flashes the UF2, formats a clean 11 MB LittleFS filesystem, and writes the **Board Flash Label** so `./tether.sh` can automatically find your board by type, ID (`--id=...`), or name (`-wire=name=...`).

### Automated Cold Install for Centipede 32z or TFR/911H (Ubuntu Linux, AMD64 / Intel x86_64)

Put the board into BOOTSEL mode (hold `BOOTSEL`/`FLASH`, press and release `RESET`, release `BOOTSEL` so `RP2350` mounts), then run:

```sh
# For Centipede 32z:
./tether.sh -just-cold-init-centipede32z=z10 -wire=/dev/ttyACM0

# For TFR/911H:
./tether.sh -just-cold-init-tfr911h=t1 -wire=/dev/ttyACM0
```

This flashes `bin/centipede32z.uf2` (or `bin/tfr911h.uf2`), waits for the board to enumerate on `/dev/ttyACM0`, formats LittleFS, writes the board label (`id=z10` or `id=t1`), and verifies it.

### Step-by-Step Cold Install (TFR/911H, or Any OS)

#### Step 1 — Load the `.uf2` via BOOTSEL

1. Plug a USB-C **data** cable from your computer into the board.
2. Locate the **RESET** and **FLASH** (BOOTSEL) buttons near the USB-C connector.
3. **Hold down `FLASH`**, press and release **`RESET`** (while keeping `FLASH` held), then **release `FLASH`**.
4. Within 1–2 seconds, a USB Mass Storage drive named **`RP2350`** mounts on your computer:
   * **Linux:** `/media/$USER/RP2350` or `/run/media/$USER/RP2350`
   * **macOS:** `/Volumes/RP2350`
   * **Windows:** a drive letter (e.g. `D:\` or `E:\`) labeled `RP2350` containing `INFO_UF2.TXT`
5. Copy `bin/tfr911h.uf2` (or `bin/centipede32z.uf2`) onto the `RP2350` drive:
   ```sh
   # Linux example:
   cp bin/tfr911h.uf2 /media/$USER/RP2350/

   # macOS example:
   cp bin/tfr911h.uf2 /Volumes/RP2350/
   ```
   *(On Windows, macOS Finder, or Linux desktop, you can also drag-and-drop the `.uf2` onto `RP2350`.)*
6. After a few seconds, `RP2350` ejects automatically, the LED blinks 3 times, and a USB serial port appears (`/dev/ttyACM0` on Linux, `/dev/cu.usbmodem*` on macOS, `COMx` in Windows Device Manager).

#### Step 2 — Format Flash Storage & Write the Board Label

Pick a short identifier (`id`, e.g. `t1`) and optional friendly `name` (e.g. `Desk911` — ASCII, no spaces, commas, or `=`).

On **Linux / macOS**:

```sh
./tether.sh -wire=/dev/ttyACM0 -just-restart=27
./tether.sh -wire=/dev/ttyACM0 -just-reformat
./tether.sh -wire=/dev/ttyACM0 -just-set-label="p=1,b=tfr9,v=911h,mhz=250,id=t1,name=Desk911"
./tether.sh -wire=/dev/ttyACM0 -just-get-label
```

On **Windows PowerShell / CMD** (replace `COM5` with your board's port):

```powershell
.\bin\tether.win-amd64.exe -n -bind "" -wire COM5 -just-restart 27
.\bin\tether.win-amd64.exe -n -bind "" -wire COM5 -just-reformat
.\bin\tether.win-amd64.exe -n -bind "" -wire COM5 -just-set-label "p=1,b=tfr9,v=911h,mhz=250,id=t1,name=Desk911"
.\bin\tether.win-amd64.exe -n -bind "" -wire COM5 -just-get-label
```

*(For Centipede 32z, use `b=centipede,v=32z` in the label string.)*

> **Why write the label?**
> USB serial port names (`/dev/ttyACM0`, `/dev/ttyACM1`, `COM5`) can change across reboots or when multiple boards are plugged in. With a flash label written, `./tether.sh -just-scan` lists every attached board and `--id=t1` (or `-wire=name=Desk911`) always finds the right board.

### Cold-Initializing a FujiNet ESP32-DevKitC Hat (Ubuntu Linux AMD64 / Intel x86_64)

If you have a raw FujiNet ESP32-DevKitC hat seated on your TFR/911H or Centipede 32z with **both** the RP2350B (`-wire`) and the ESP32-DevKitC (`-esp32wire`) connected over USB, you can flash the bundled `contrib/fujinet/` images and configure WiFi in one command:

```sh
./tether.sh -just-cold-init-fujinet-esp32-devkitc='YourSSID:YourPassword' -wire=/dev/ttyACM0 -esp32wire=/dev/ttyUSB0
```

---

## Case 2: Upgrade Install (Board Already Has Label & Files in Flash)

Use **Upgrade Install** when your board is already set up and you want to update its firmware **without** losing your LittleFS files (`4..15 MB`) or your Board Flash Label (`0x10FFF000`).

Flashing a `.uf2` **only** writes to the first 4 MB firmware region (`0x10000000 .. 0x103FFFFF`). Do **not** run `-just-reformat` during an upgrade.

### Option A — Button-Free Upgrade (Linux / macOS with Desktop Automount)

```sh
./tether.sh -just-reflash=bin/tfr911h.uf2
# or for Centipede 32z:
./tether.sh -just-reflash=bin/centipede32z.uf2
```

*(If multiple boards are attached, pass `--id=t1` or `-wire=/dev/...`.)*
This commands the board into BOOTSEL mode, copies the `.uf2` to the mounted `RP2350` volume, and waits for it to reboot with your LittleFS and Flash Label intact.

### Option B — Manual BOOTSEL Upgrade (Windows, macOS, or Headless Linux)

1. Hold down **`FLASH`**, press and release **`RESET`**, then release **`FLASH`**.
2. The board will magically present a special USB drive to your computer, usually named `RP2350`.
3. Copy the new `bin/tfr911h.uf2` or `bin/centipede32z.uf2` onto the special `RP2350` USB drive.
4. The special USB drive will magically vanish.
5. Wait ~3 seconds for the board to reboot. Your LittleFS files and `0x10FFF000` Flash Label remain intact.

### Upgrade Note for `v4` Users with Custom `/rc` Scripts in Flash

In `v5`, the legacy `v4` `set Config(engine) ...` Tcl variable was replaced by the unified grammar:

```tcl
on tfr911h run <os> [for <target>] [with ...]
```

If you previously created `/rc/init.tcl` in Flash under `v4`, it runs automatically on startup unless bootmode `27` is used. To inspect or update `/rc` safely without running startup scripts:

```sh
./tether.sh -bootmode=27
TCL> ls -l /rc
```

---

## Running the Bundled Guest Operating Systems & Tools

Launch any guest `.pak` directly from this folder with `./tether.sh`:

| Command | Boards | Guest System / Tool & Notes |
|---|---|---|
| `./tether.sh coco2-basic.pak` | Both | **CoCo 2 Disk Extended Color BASIC 1.1** — 64 KB RAM + Drive 0 demos (`LOADER.BAS`, `HELLO.BAS`, `PMODE1..4.BAS`) + browser screen & keyboard on `http://localhost:8080/` |
| `./tether.sh coco3-basic.pak` | Both | **CoCo 3 Super Extended Color BASIC 2.1** — 512 KB `TetherDrum` RAM (or trailing `128k`/`256k`/`512k`/`2m`) + GIME display (`WIDTH 40`/`80`, `HSCREEN`) + browser screen & keyboard |
| `./tether.sh coco2-nitros9-l1.pak` | Both | **NitrOS-9 Level 1 (CoCo 2)** — floppy boot (auto-types `DOS`), includes `CMDS/basic09` and `CMDS/runb` |
| `./tether.sh coco3-nitros9-l2.pak` | Both | **NitrOS-9 Level 2 (512 KB CoCo 3)** — 80T floppy boot (auto-types `DOS`), 80-col CoCo 3 display, includes `CMDS/basic09` and `CMDS/runb` (pass `128k`, `256k`, `512k`, or `2m` to vary RAM) |
| `./tether.sh flat65280-nitros9-l1.pak` | Both | **NitrOS-9 Level 1 (`flat65280`)** — 64 KB flat RAM + serial console + EmuDsk |
| `./tether.sh deep65280-nitros9-l2.pak` | Both | **NitrOS-9 Level 2 (`deep65280`)** — 512 KB MMU RAM (or `128k`/`256k`/`512k`/`2m`) + serial console + EmuDsk |
| `./tether.sh jamesbrown.pak` | Both | **NitrOS-9 Level 2 (`jamesbrown`)** — Unix tools (`ls`, `vi`, `man unix`), games (`tetris`), `basic09`, `info`, and hardware FujiNet Hat (`fnstatus`, `fnconfig`, `fnweather`, `fnnews`, `fnstocks`, `fnbounce`, `fnbattleship` — see `jamesbrown-fujinet-guide.md` and `jamesbrown-manual.pdf`) |
| `./tether.sh foggy-jamesbrown.pak` | Both | **NitrOS-9 Level 2 (`foggy-jamesbrown`)** — same JamesBrown release + FujiNet apps & `/x0..x3` DriveWire mounts simulated over USB (`foggynet`), requiring **no** ESP32 FujiNet Hat |
| `./tether.sh on9-gep9-hatvan.pak` | TFR/911H | **Hatvan OS (`gep9`)** — 6309E + EMBIGGEN paged MMU |
| `./tether.sh on9-fuzix-multicomp09.pak` | TFR/911H | **FUZIX (`multicomp09`)** — Unix-like OS in 256 KB banked RAM (`root` login; `shutdown` cleanly before quitting) |
| `./tether.sh on9-turbo9os.pak` | TFR/911H | **Turbo9OS + Basic09** — built into firmware ROM; try `mdir` or `basic09` |
| `./tether.sh on9-turbolab.pak WITH trigger = r/0xFFFE WITH trace_count = 100` | TFR/911H | **TurboLab Cycle Tracer** — 4-phase cycle-accurate 6309 bus tracer (pass `WITH` clauses as extra args) |
| `./tether.sh on23-centiscope.pak 2> /tmp/trace.log` | Centipede 32z | **CentiScope Passive Bus Tracer** — works on CoCo 1, 2, and 3; join with ROM `.list` via `-abslists` |
| `./tether.sh on23-fdc.pak` | Centipede 32z | **Minimal FDC + Disk 1.1 Cartridge** — zero-`SLENB#` cartridge for real CoCo 3 & CoCo 1/2 (0.895 MHz & 1.79 MHz) |
| `./tether.sh` | Both | **Interactive `TCL>` Shell** — manage LittleFS (`ls`, `cp`, `df`, `cat`, `edit`), inspect `ports list`, or type `bye` |

*(Naming convention: universal `.pak`s have no host prefix; `on9-` = TFR/911H only; `on23-` = Centipede 32z on real CoCo 1/2/3 only; leading `h-` = Hitachi 6309 only, e.g. `h-coco3-nitros9-eou.pak`. On a real **CoCo 3** with Centipede 32z, pass `coco3` after universal CoCo 3 `.pak` names, e.g. `./tether.sh coco3-basic.pak coco3` or `./tether.sh coco3-nitros9-l2.pak coco3`.)*

### Useful Tips

* **Exiting `tether` (`^C` vs `^]`):**
  * Some `tether` commands and `.pak` sessions are terminated with **`^C`** (`Ctrl-C`) to return to your host shell.
  * Others forward `^C` directly into the guest OS (any `.pak` with `pass_ctrl_c = true`, such as `jamesbrown.pak`, `foggy-jamesbrown.pak`, `on9-gep9-hatvan.pak`, and `on9-fuzix-multicomp09.pak`, or any run with `-pass_ctrl_c`) — for those, press **`^]`** (`Ctrl-]`) to quit `tether`.
* **Custom host disk images (`drive0=`..`drive3=`, `vhd0=`..`vhd1=`, `dw0=`..`dw3=`):** Pass your own disk image to any `.pak` via positional args after the `.pak` (or flags `-drive0`..`-drive3`, `-vhd0`..`-vhd1`, `-dw0`..`-dw3`):
  ```sh
  ./tether.sh coco2-basic.pak drive0=/path/to/my.dsk
  ./tether.sh coco3-basic.pak drive0=/path/to/a.dsk drive1=/path/to/b.dsk
  ./tether.sh coco3-hdbdos-sdc.pak vhd0=/path/to/my.vhd
  ```
  Short aliases `d0=`..`d3=` are also accepted. Files are opened read-write (falling back to read-only if the host file lacks write permission).
* **Persistent disk writes (`-pak-state`) & factory reset:** `.pak` files are immutable stored ZIP archives. Without `-pak-state`, writable disk copies are staged to a temporary `/tmp/tether-pak-rw-*` directory and removed on clean exit. To keep disk writes across runs, pass `-pak-state=<dir>`:
  ```sh
  ./tether.sh -pak-state="$HOME/pak-state" on9-fuzix-multicomp09.pak
  ./tether.sh -pak-state="$HOME/pak-state" coco3-nitros9-l2.pak
  ```
  Writable copies are stored under `$HOME/pak-state/<pak-name>/` and reused automatically on later runs. Delete `$HOME/pak-state/<pak-name>/` at any time to revert to a fresh factory disk.
* **Targeting one board among several & named web sessions:**
  * List all attached labeled boards: `./tether.sh -just-scan`
  * Select a specific board: `./tether.sh --id=t1 jamesbrown.pak` (or `-wire=name=Desk911` or `-wire=/dev/ttyACM0`).
  * When running multiple `tether` sessions at once, the web server automatically steps across `:8080..:8099`; pass `--session=Bilbo` and run `./tether.sh -just-list-sessions` to list active sessions (`<port> <session> <b> <v> <id> <name>`).
* **Hardware, FujiNet & automated `.pak` verification:**
  * Run `./tether.sh -just-diagnose-rp2350b` to test all 48 RP2350B GPIOs, clocks, and bus lines.
  * Run `./tether.sh -just-diagnose-fujinet` to check FujiNet hat wiring, 921,600-baud UART link health, and WiFi status.
  * Run `sh systest-paks.sh` (requires Python 3, standard library only) to validate every `.pak` archive and boot-test each compatible `.pak` across all attached boards (including `fnstatus` on `jamesbrown.pak` if a FujiNet hat is detected). Filter with e.g. `PAKS="coco3-basic jamesbrown" IDS=yksi sh systest-paks.sh`.
* **Terminal reset:** If `tether` is ever killed abruptly and leaves your Unix terminal without echo, type `Ctrl-J` `reset` `Ctrl-J`.

---

## Known Bugs

* **Centipede 32z on a real CoCo 3 — web display (`http://localhost:8080/`) shows all `@@@@@@...`:**
  When running a Centipede 32z in a physical **CoCo 3** (using the passive `gerbil_io` engine, e.g. `./tether.sh coco3-basic.pak` or `coco3-hdbdos-sdc.pak`), the CoCo 3's own monitor/TV output works normally and typing into the `http://localhost:8080/` web page injects keystrokes into the CoCo 3 as expected, **but the web page display itself does not mirror the CoCo 3 screen** (it stays filled with `@` characters, i.e., `$00` bytes). This is because continuous write-cycle streaming (`trace_writes`) is disabled by default on real CoCo 3 hosts to avoid saturating the USB FIFO and HALTing the 6809E during BASIC keyboard polling. *(Mirroring on `http://localhost:8080/` works normally on TFR/911H and on Centipede 32z plugged into a CoCo 2.)*
