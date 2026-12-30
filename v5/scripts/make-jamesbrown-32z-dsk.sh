#!/bin/sh
# make-jamesbrown-32z-dsk.sh -- build CoCo-2 / CoCo-3 I/O-safe Motorola 6809E
# build/centipede32z-jamesbrown.dsk for run-centipede32z-jamesbrown.sh.
#
# Stages a clean build workspace in build/jamesbrown-32z-work/ from os/jamesbrown-dillera/
# (vendored from Andrew Diller's nitros9-l2) + $SHELF/nitros9 + v5's CoCo-safe overrides in os/jamesbrown-32z/:
#   - Console ACIA (`sc6850` /Term):       0xFF58-0xFF59 (inside SCS#, moved from 0xFF14 PIA0)
#   - FujiNet Becker (`dwio`, `boot_dw`):  0xFF41-0xFF42 (moved from 0xFF45)
#   - HydraPort (`hydra=ff60`, `hirq=ff7e`): 0xFF60-0xFF63 + 0xFF7E (Christmas Proposal)
#       * $40 hydra_discovery (`info` HydraPort section)
#       * $41 e1_info         (`info` Hardware section)
#       * $42 e1_rtc          (`clock2_e1`)
#       * $43 e1_audio        (`click`, `vi`, `tetris`, `zm`, `term`, `fnbounce`, `fnbattleship`)
#       * $44 hydradsk        (`boot_emu`, `hydradsk`, `hydradskdesc`, non-blocking 16-bit FIFO)
#       * $50 acia0           (claims Q0 in hirq)
#   - Clock (`clock.asm`):                 PIA0 60Hz VSYNC _IRQ + DoPoll every tick
#   - REL (`rel.asm`):                     SAM $FFD8 (0.895 MHz, safe for 16KB CoCo 2)
#   - CPU target:                          strict Motorola 6809 (`--6809 -DH6309=0`)
#   - Adds os/nitros9/cmds/basic09 to CMDS/basic09 with attributes r e pr pe.
set -eu

V5=$(cd "$(dirname "$0")/.." && pwd)
. "$V5/scripts/env.sh"

L2_SRC=${DILLERA_L2_DIR:-$V5/os/jamesbrown-dillera}
BASIC09_MOD="$V5/os/nitros9/cmds/basic09"
WORK="$V5/build/jamesbrown-32z-work"
OUT=${1:-$V5/build/centipede32z-jamesbrown.dsk}

if [ ! -d "$L2_SRC" ]; then
  echo "error: Diller nitros9-l2 source tree not found at $L2_SRC (set DILLERA_L2_DIR)" >&2
  exit 1
fi
if [ ! -f "$BASIC09_MOD" ]; then
  echo "error: missing $BASIC09_MOD" >&2
  exit 1
fi

rm -rf "$WORK"
mkdir -p "$WORK"

# Copy source directories/files only (never Diller's build/ or doc/).
for item in Makefile rmake-l2.tcl unix.tcl startup helpmsg.unix launcher.asm gen-rom-header.py modules games fujinet; do
  if [ -e "$L2_SRC/$item" ]; then
    cp -R "$L2_SRC/$item" "$WORK/$item"
  fi
done

# Overlay v5 CoCo-safe 6809 modules (rel, boot_emu, emudsk, clock, clock2_e1, click, dwread_becker_to).
cp "$V5"/os/jamesbrown-32z/modules/*.asm "$WORK/modules/"
cp "$V5/os/jamesbrown-32z/modules/dwread_becker_to.asm" "$WORK/fujinet/defs/"
rm -f "$WORK/fujinet/fujinet-lib/bus/os9/fuji_bus_call.s"

# Relocate all conflicting $FFxx addresses and switch assembler flags to strict --6809.
python3 - "$WORK" << 'PY'
import pathlib, sys

work = pathlib.Path(sys.argv[1])

def patch(rel, subs):
    p = work / rel
    txt = p.read_text()
    for old, new in subs:
        if old not in txt:
            raise SystemExit(f"make-jamesbrown-32z-dsk: expected {old!r} in {rel}")
        txt = txt.replace(old, new)
    p.write_text(txt)

patch("rmake-l2.tcl", [
    ("--6309", "--6809 -DH6309=0"),
    ("BECKBASE=0xFF45", "BECKBASE=0xFF41"),
    ("HwBASE=0xFF14", "HwBASE=0xFF58"),
    ("clock2_tfr911", "clock2_e1"),
    ("rbf  emudsk", "rbf  hydradsk"),
    ("emudskdesc", "hydradskdesc"),
    ("-sectors 99999", "-sectors 16384"),
])

patch("Makefile", [
    ("--6309", "--6809 -DH6309=0"),
])

patch("unix.tcl", [
    ("NitrOS-9 Level 2 on the TFR/911H", "NitrOS-9 Level 2 (jamesbrown-32z) on CoCo / Centipede 32z"),
])

(work / "startup").write_text(
    "echo NitrOS-9 Level 2 (jamesbrown-32z) on CoCo / Centipede 32z.  Unix-style commands: man unix\n"
)

patch("games/info.c", [
    ("Hardware (from the TFR/911H firmware)", "Hardware (from the Centipede 32z firmware)"),
    (" on the TFR/911H", " on CoCo / Centipede 32z"),
    (", as the TFR/911H pretends to be", " (CoCo / Centipede 32z)"),
    ("the clock runs from the GIME's VBORD IRQ", "the clock runs from PIA0 60Hz VSYNC IRQ"),
    (
        "        clusters = total / spc;\n",
        "        if (!total || !mapbytes || mapbytes > 8192 || (spc & (spc - 1)) ||\n"
        "            lsn0[0x1B] < 1 || lsn0[0x1B] > 12 || lsn0[0x1C] < 1 || lsn0[0x1C] > 31) {\n"
        "            put(\"not an OS-9 disk\");\n"
        "            endline();\n"
        "            os9_close(path);\n"
        "            continue;\n"
        "        }\n"
        "        clusters = total / spc;\n",
    ),
    (
        "void hardware_section(void) {\n"
        "    byte *port = (byte *)0xFF43;\n"
        "    byte *data = (byte *)0xFF44;\n"
        "    byte c, tries;\n"
        "    heading(\"Hardware (from the Centipede 32z firmware)\");\n"
        "    *port = 0xA5;\n"
        "    for (tries = 0; tries < 30 && *port != 1; tries++) os9_sleep(2);\n"
        "    if (*port != 1) {\n"
        "        put(\"  No report: this firmware has no info port.\");\n"
        "        endline();\n"
        "        return;\n"
        "    }\n"
        "    put(\"  \");\n"
        "    while ((c = *data) != 0) {\n"
        "        if (c == '\\t') tab(14);\n"
        "        else if (c == '\\n') {\n"
        "            endline();\n"
        "            put(\"  \");\n"
        "        } else putch((char)c);\n"
        "    }\n"
        "    ll = 0;\n"
        "}\n",
        "static byte hydra_info_trigger(void) {\n"
        "    byte st = 0;\n"
        "    asm {\n"
        "        pshs    cc\n"
        "        orcc    #$50\n"
        "        lda     #$41\n"
        "        sta     >$FF60\n"
        "        lda     #$A5\n"
        "        sta     >$FF61\n"
        "        lda     >$FF61\n"
        "        clr     >$FF60\n"
        "        puls    cc\n"
        "        sta     :st\n"
        "    }\n"
        "    return st;\n"
        "}\n"
        "static byte hydra_info_status(void) {\n"
        "    byte st = 0;\n"
        "    asm {\n"
        "        pshs    cc\n"
        "        orcc    #$50\n"
        "        lda     #$41\n"
        "        sta     >$FF60\n"
        "        lda     >$FF61\n"
        "        clr     >$FF60\n"
        "        puls    cc\n"
        "        sta     :st\n"
        "    }\n"
        "    return st;\n"
        "}\n"
        "static byte hydra_info_chunk(byte *dst, byte maxlen) {\n"
        "    byte n = 0;\n"
        "    asm {\n"
        "        pshs    cc,x\n"
        "        orcc    #$50\n"
        "        lda     #$41\n"
        "        sta     >$FF60\n"
        "        ldx     :dst\n"
        "        clrb\n"
        "@lp     cmpb    :maxlen\n"
        "        bhs     @dn\n"
        "        lda     >$FF62\n"
        "        beq     @dn\n"
        "        sta     ,x+\n"
        "        incb\n"
        "        bra     @lp\n"
        "@dn     clr     >$FF60\n"
        "        puls    cc,x\n"
        "        stb     :n\n"
        "    }\n"
        "    return n;\n"
        "}\n"
        "static byte hydra_disc_irq_mask(void) {\n"
        "    byte m = 0;\n"
        "    asm {\n"
        "        pshs    cc\n"
        "        orcc    #$50\n"
        "        lda     #$40\n"
        "        sta     >$FF60\n"
        "        lda     >$FF62\n"
        "        clr     >$FF60\n"
        "        puls    cc\n"
        "        sta     :m\n"
        "    }\n"
        "    return m;\n"
        "}\n"
        "static byte hydra_disc_query(byte id, char *namebuf) {\n"
        "    byte v = 0;\n"
        "    asm {\n"
        "        pshs    cc,x\n"
        "        orcc    #$50\n"
        "        lda     #$40\n"
        "        sta     >$FF60\n"
        "        lda     :id\n"
        "        sta     >$FF62\n"
        "        lda     >$FF62\n"
        "        sta     :v\n"
        "        ldx     :namebuf\n"
        "        tsta\n"
        "        beq     @z\n"
        "        ldb     #31\n"
        "@sl     lda     >$FF63\n"
        "        sta     ,x+\n"
        "        beq     @dn\n"
        "        decb\n"
        "        bne     @sl\n"
        "@z      clr     ,x\n"
        "@dn     clr     >$FF60\n"
        "        puls    cc,x\n"
        "    }\n"
        "    return v;\n"
        "}\n"
        "void hydra_section(void) {\n"
        "    byte h, v, qm;\n"
        "    char nb[32];\n"
        "    if ((*(volatile byte *)0xFF60) != 0) return;\n"
        "    qm = hydra_disc_irq_mask();\n"
        "    heading(\"HydraPort ($FF60-$FF63, hirq $FF7E)\");\n"
        "    put(\"  hirq claimed Q-mask: \"); puthex(qm, 2); endline();\n"
        "    for (h = 0x40; h <= 0xBF; h++) {\n"
        "        v = hydra_disc_query(h, nb);\n"
        "        if (!v) continue;\n"
        "        put(\"  \"); puthex(h, 2); put(\"  v\"); putch((char)v);\n"
        "        if (nb[0]) { put(\"  \"); put(nb); }\n"
        "        endline();\n"
        "    }\n"
        "}\n"
        "void hardware_section(void) {\n"
        "    byte buf[32], n, i, tries;\n"
        "    heading(\"Hardware (from the Centipede 32z firmware)\");\n"
        "    hydra_info_trigger();\n"
        "    for (tries = 0; tries < 30 && hydra_info_status() != 1; tries++) os9_sleep(2);\n"
        "    if (hydra_info_status() != 1) {\n"
        "        put(\"  No report: this firmware has no HydraPort e1_info.\");\n"
        "        endline();\n"
        "        return;\n"
        "    }\n"
        "    put(\"  \");\n"
        "    while ((n = hydra_info_chunk(buf, 32)) > 0) {\n"
        "        for (i = 0; i < n; i++) {\n"
        "            if (buf[i] == '\\t') tab(14);\n"
        "            else if (buf[i] == '\\n') { endline(); put(\"  \"); }\n"
        "            else putch((char)buf[i]);\n"
        "        }\n"
        "    }\n"
        "    ll = 0;\n"
        "    hydra_section();\n"
        "}\n",
    ),
])

patch("fujinet/modules/dwio.asm", [
    ("                    use       dwread.asm", "                    use       dwread_becker_to.asm"),
])

# Drain any stale late RX bytes in Becker ($FF41/$FF42) before starting a new SS.Fuji
# transaction, and use a fast (~80ms) probe timeout for FUJI$Ready ($E2 $00) when no
# hat is attached, vs a ~31s (0.895 MHz) / ~16s (1.79 MHz) initial-byte timeout for
# active FujiNet commands so WiFi scans (~4-5s) and WiFi association/DHCP (~5-15s)
# never time out mid-command.
patch("fujinet/modules/scdwv.asm", [
    (
        "                    orcc      #IntMasks           freeze the wire for the whole exchange\n"
        "                    ldx       3,s                 system buffer\n"
        "                    leax      2,x                 request bytes follow the prefix\n"
        "                    ldy       9,s                 request length\n"
        "                    ldu       <D.DWSubAddr\n"
        "                    jsr       DW$Write,u          send request\n"
        "                    ldy       1,s                 response length\n"
        "                    beq       FujiOut2            command wants no reply\n"
        "                    ldx       3,s                 reuse the system buffer for the response\n"
        "                    jsr       DW$Read,u           read raw response\n"
        "                    bcs       FujiIOE2\n"
        "                    bne       FujiIOE2\n",
        "                    orcc      #IntMasks           freeze the wire for the whole exchange\n"
        "FujiDrn@            ldb       >$FF41\n"
        "                    bitb      #$02\n"
        "                    beq       FujiDrnOk@\n"
        "                    ldb       >$FF42\n"
        "                    bra       FujiDrn@\n"
        "FujiDrnOk@          ldx       3,s                 system buffer\n"
        "                    leax      2,x                 request bytes follow the prefix\n"
        "                    ldy       9,s                 request length\n"
        "                    ldu       <D.DWSubAddr\n"
        "                    jsr       DW$Write,u          send request\n"
        "                    ldy       1,s                 response length\n"
        "                    beq       FujiOut2            command wants no reply\n"
        "                    ldu       3,s                 system buffer ([resplen:2][req0][req1]...)\n"
        "                    ldd       2,u                 peek first 2 request bytes before overwriting\n"
        "                    cmpd      #$E200              OP_FUJI + FUJI$Ready?\n"
        "                    bne       FujiWaitLong@\n"
        "                    lda       #1                  fast ~80ms probe when checking if hat exists\n"
        "                    ldx       #$1000\n"
        "                    bra       FujiPoll@\n"
        "FujiWaitLong@       lda       #24                 ~31s (0.895 MHz) / ~16s (1.79 MHz) for scan/connect\n"
        "FujiNextByte@       ldx       #$0000              65536 inner polls per outer tick\n"
        "FujiPoll@           ldb       >$FF41\n"
        "                    bitb      #$02\n"
        "                    bne       FujiGotByte@\n"
        "                    leax      -1,x\n"
        "                    bne       FujiPoll@\n"
        "                    deca\n"
        "                    bne       FujiNextByte@\n"
        "                    bra       FujiIOE2\n"
        "FujiGotByte@        ldb       >$FF42\n"
        "                    stb       ,u+\n"
        "                    lda       #2                  inter-byte safety timeout once streaming\n"
        "                    leay      -1,y\n"
        "                    bne       FujiNextByte@\n",
    ),
])

# Upstream FujiNet firmware returns 0 scan results (esp_wifi_scan_start error 12294 =
# ESP_ERR_WIFI_STATE) if a scan starts while WiFiManager is mid-reconnect to an
# unreachable saved SSID (~8s burst followed by 10s pause). Retry empty scans after a
# 2s sleep so fnconfig reliably catches the pause window and lists visible APs.
patch("fujinet/cmds/fnconfig.as", [
    (
        "                    ldd       #OP_FUJI*256+FUJI$ScanNetworks\n"
        "                    std       request,u\n"
        "                    leax      request,u\n"
        "                    ldy       #2\n"
        "                    lbsr      FBCmd\n"
        "                    lbcs      WifiScanExit\n"
        "                    leax      scanCount,u\n"
        "                    ldy       #1\n"
        "                    lbsr      FBRead\n"
        "                    lbcs      WifiScanExit\n"
        "                    lda       scanCount,u\n"
        "                    cmpa      #MAXNETWORKS\n",
        "                    lda       #6                  retry if STA is mid-reconnect (ESP_ERR_WIFI_STATE)\n"
        "                    sta       workidx,u\n"
        "WifiScanTry@        ldd       #OP_FUJI*256+FUJI$ScanNetworks\n"
        "                    std       request,u\n"
        "                    leax      request,u\n"
        "                    ldy       #2\n"
        "                    lbsr      FBCmd\n"
        "                    lbcs      WifiScanExit\n"
        "                    leax      scanCount,u\n"
        "                    ldy       #1\n"
        "                    lbsr      FBRead\n"
        "                    lbcs      WifiScanExit\n"
        "                    lda       scanCount,u\n"
        "                    bne       WifiScanGot@\n"
        "                    dec       workidx,u\n"
        "                    beq       WifiCountOK\n"
        "                    ldx       #120                2s pause for background reconnect burst to clear\n"
        "                    os9       F$Sleep\n"
        "                    bra       WifiScanTry@\n"
        "WifiScanGot@        cmpa      #MAXNETWORKS\n",
    ),
    (
        "                    leax      request,u\n"
        "                    ldy       #2+SSIDCFGSZ\n"
        "                    lbsr      FBCmd\n"
        "                    bcs       WifiConnectExit\n"
        "                    lbsr      LoadStatus\n"
        "WifiConnectExit     rts\n",
        "                    leax      request,u\n"
        "                    ldy       #2+SSIDCFGSZ\n"
        "                    lbsr      FBCmd\n"
        "                    bcs       WifiConnectExit\n"
        "                    lda       #12                 poll up to ~12s for WPA2 + DHCP IP\n"
        "                    sta       workidx,u\n"
        "WifiWaitIP@         lbsr      LoadStatus\n"
        "                    bcs       WifiConnectExit\n"
        "                    lda       wifistatus,u\n"
        "                    cmpa      #3\n"
        "                    beq       WifiConnectExit\n"
        "                    dec       workidx,u\n"
        "                    beq       WifiConnectExit\n"
        "                    ldx       #60                 1s sleep\n"
        "                    os9       F$Sleep\n"
        "                    bra       WifiWaitIP@\n"
        "WifiConnectExit     rts\n",
    ),
])

HYDRA_AUDIO_HELPERS = (
    "static byte hydra_sndctl_get(void) {\n"
    "    byte v = 0;\n"
    "    asm {\n"
    "        pshs    cc\n"
    "        orcc    #$50\n"
    "        lda     #$43\n"
    "        sta     >$FF60\n"
    "        lda     >$FF61\n"
    "        clr     >$FF60\n"
    "        puls    cc\n"
    "        sta     :v\n"
    "    }\n"
    "    return v;\n"
    "}\n"
    "static void hydra_sndctl_set(byte v) {\n"
    "    asm {\n"
    "        pshs    cc\n"
    "        orcc    #$50\n"
    "        lda     #$43\n"
    "        sta     >$FF60\n"
    "        lda     :v\n"
    "        sta     >$FF61\n"
    "        clr     >$FF60\n"
    "        puls    cc\n"
    "    }\n"
    "}\n"
    "static void hydra_snd_put(byte v) {\n"
    "    asm {\n"
    "        pshs    cc\n"
    "        orcc    #$50\n"
    "        lda     #$43\n"
    "        sta     >$FF60\n"
    "        lda     :v\n"
    "        sta     >$FF62\n"
    "        clr     >$FF60\n"
    "        puls    cc\n"
    "    }\n"
    "}\n"
)

patch("games/vi.c", [
    ("#define FF42 (*(byte *)0xFF42)", HYDRA_AUDIO_HELPERS),
    ("old_ff42 = FF42;\n    FF42 = old_ff42 | 0x80;",
     "old_ff42 = hydra_sndctl_get();\n    hydra_sndctl_set(old_ff42 | 0x80);"),
    ("FF42 = old_ff42 & 0x7F;",
     "hydra_sndctl_set(old_ff42 & 0x7F);"),
])

patch("games/tetris.c", [
    ("#define SND (*(volatile byte *)0xFF41)    // SN76489\n#define SNDCTL (*(volatile byte *)0xFF42) // bit 0: keyclicks",
     HYDRA_AUDIO_HELPERS),
    ("SND = (byte)(0x80 | (ch << 5) | (n & 15));\n    SND = (byte)((n >> 4) & 0x3F);",
     "hydra_snd_put((byte)(0x80 | (ch << 5) | (n & 15)));\n    hydra_snd_put((byte)((n >> 4) & 0x3F));"),
    ("SND = (byte)(0x90 | (ch << 5) | att);", "hydra_snd_put((byte)(0x90 | (ch << 5) | att));"),
    ("SND = 0xE5;", "hydra_snd_put(0xE5);"),
    ("saved_sndctl = SNDCTL;\n    SNDCTL = (byte)(saved_sndctl & ~1);",
     "saved_sndctl = hydra_sndctl_get();\n    hydra_sndctl_set((byte)(saved_sndctl & ~1));"),
    ("SNDCTL = saved_sndctl;", "hydra_sndctl_set(saved_sndctl);"),
    ("on the TFR/911H", "on Centipede 32z"),
])

patch("games/zm.c", [
    ("void plat_beep(byte high) {\n"
     "    zword n = high ? 112 : 447;     // about 1000 Hz and 250 Hz\n"
     "    byte *snd = (byte *)0xFF41;\n"
     "    *snd = (byte)(0x80 | (n & 15));\n"
     "    *snd = (byte)(n >> 4);\n"
     "    *snd = 0x90;                    // voice 0 loudest\n"
     "    asm {\n"
     "        ldx     #6\n"
     "        os9     $0A             ; F$Sleep: 1/10 second\n"
     "    }\n"
     "    *snd = 0x9F;                    // off\n"
     "}",
     HYDRA_AUDIO_HELPERS +
     "void plat_beep(byte high) {\n"
     "    zword n = high ? 112 : 447;\n"
     "    hydra_snd_put((byte)(0x80 | (n & 15)));\n"
     "    hydra_snd_put((byte)(n >> 4));\n"
     "    hydra_snd_put(0x90);\n"
     "    asm {\n"
     "        ldx     #6\n"
     "        os9     $0A\n"
     "    }\n"
     "    hydra_snd_put(0x9F);\n"
     "}"),
])

patch("fujinet/c/term.c", [
    ("#define FF42 (*(byte *)0xFF42)", HYDRA_AUDIO_HELPERS),
    ("old_ff42 = FF42;\n    FF42 = old_ff42 | 0x80;",
     "old_ff42 = hydra_sndctl_get();\n    hydra_sndctl_set(old_ff42 | 0x80);"),
    ("FF42 = old_ff42 & 0x7F;",
     "hydra_sndctl_set(old_ff42 & 0x7F);"),
    ("$FF15", "$FF59"),
])

patch("fujinet/bounce/src/os9/sound.c", [
    ("#ifdef BWC_HOST\nstatic byte SND;            // testing on Unix: no sound chip\n#else\n#define SND (*(volatile byte *)0xFF41)\n#endif",
     "#ifdef BWC_HOST\nstatic void hydra_snd_put(byte v) { (void)v; }\n#else\n"
     "static void hydra_snd_put(byte v) {\n"
     "    asm {\n"
     "        pshs    cc\n"
     "        orcc    #$50\n"
     "        lda     #$43\n"
     "        sta     >$FF60\n"
     "        lda     :v\n"
     "        sta     >$FF62\n"
     "        clr     >$FF60\n"
     "        puls    cc\n"
     "    }\n"
     "}\n#endif"),
    ("SND = 0x9F;", "hydra_snd_put(0x9F);"),
    ("SND = 0xBF;", "hydra_snd_put(0xBF);"),
    ("SND = 0xDF;", "hydra_snd_put(0xDF);"),
    ("SND = 0xFF;", "hydra_snd_put(0xFF);"),
    ("SND = 0xE4;", "hydra_snd_put(0xE4);"),
    ("SND = 0xF0;", "hydra_snd_put(0xF0);"),
    ("SND = (byte)(0xF0 | fade);", "hydra_snd_put((byte)(0xF0 | fade));"),
])

patch("fujinet/battleship/src/os9/sound.c", [
    ("#ifdef _CMOC_VERSION_\n#define SND (*(volatile byte *)0xFF41)\n#define SNDCTL (*(volatile byte *)0xFF42)\n#else\nstatic byte SND, SNDCTL;    // testing on Unix: no sound chip\n#endif",
     "#ifdef _CMOC_VERSION_\n" + HYDRA_AUDIO_HELPERS +
     "#else\nstatic byte hydra_sndctl_get(void) { return 0; }\nstatic void hydra_sndctl_set(byte v) { (void)v; }\nstatic void hydra_snd_put(byte v) { (void)v; }\n#endif"),
    ("SND = (byte)(0x80 | (voice << 5) | (period & 15));\n    SND = (byte)((period >> 4) & 0x3F);",
     "hydra_snd_put((byte)(0x80 | (voice << 5) | (period & 15)));\n    hydra_snd_put((byte)((period >> 4) & 0x3F));"),
    ("SND = (byte)(0x90 | (voice << 5) | att);", "hydra_snd_put((byte)(0x90 | (voice << 5) | att));"),
    ("SND = (byte)(0xE4 | rate);", "hydra_snd_put((byte)(0xE4 | rate));"),
    ("saved_ctl = SNDCTL;\n    SNDCTL = (byte)(saved_ctl & ~1);",
     "saved_ctl = hydra_sndctl_get();\n    hydra_sndctl_set((byte)(saved_ctl & ~1));"),
    ("SNDCTL = (byte)(SNDCTL | (saved_ctl & 1));",
     "hydra_sndctl_set((byte)(hydra_sndctl_get() | (saved_ctl & 1)));"),
    ("SNDCTL = (byte)(SNDCTL & ~1);",
     "hydra_sndctl_set((byte)(hydra_sndctl_get() & ~1));"),
])
PY

mkdir -p "$WORK/build/tfr911/level2"
# Upstream nitros9 level1/modules/init.asm `use builddate` when NOS9VER!=0.
printf ' fcc "%s "\n' "$(date +%Y-%m-%d)" > "$WORK/build/tfr911/level2/builddate"
if [ -f "$WORK/helpmsg.unix" ]; then
  if [ -f "$SHELF/nitros9/level2/coco3/sys/helpmsg" ]; then
    cat "$SHELF/nitros9/level2/coco3/sys/helpmsg" "$WORK/helpmsg.unix" > "$WORK/build/helpmsg"
  else
    cp "$WORK/helpmsg.unix" "$WORK/build/helpmsg"
  fi
fi

JOBS=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)
MAKEFLAGS= MFLAGS= make -C "$WORK" -j "$JOBS" NITROS9_DIR="$SHELF/nitros9" FN_APPS="" build/tfr911-level2.dsk

# Verify REL ($130 = 304 bytes) and Boot ($1D0 = 464 bytes) exact sizes so KRN lands at $F000.
REL_SZ=$(wc -c < "$WORK/build/tfr911/level2/rel_80.mod" | tr -d ' ')
BOOT_SZ=$(wc -c < "$WORK/build/tfr911/level2/boot_emu.mod" | tr -d ' ')
if [ "$REL_SZ" != "304" ] || [ "$BOOT_SZ" != "464" ]; then
  echo "error: kernel track alignment mismatch: rel_80.mod=$REL_SZ (want 304), boot_emu.mod=$BOOT_SZ (want 464)" >&2
  exit 1
fi

mkdir -p "$(dirname "$OUT")"
cp "$WORK/build/tfr911-level2.dsk" "$OUT"

# Stamp RBF LSN 0 DD.NAM (offset 0x1F, 32 bytes, high-bit terminated) to 'centipede32z-jamesbrown.dsk'.
python3 - "$OUT" << 'PY'
import sys
path = sys.argv[1]
with open(path, "r+b") as f:
    name = bytearray(b"centipede32z-jamesbrown.dsk")
    name[-1] |= 0x80
    field = bytes(name) + b"\x00" * (32 - len(name))
    assert len(field) == 32
    f.seek(0x1F)
    f.write(field)
PY

os9 copy -r "$BASIC09_MOD" "$OUT,CMDS/basic09"
os9 attr -q -r -e -pr -pe -nw -npw -ns "$OUT,CMDS/basic09"

# Build and install the 5 CoCo-safe CMOC C FujiNet apps (fnnews, fnweather, fnstocks, fnbounce, fnbattleship)
FN_APPS_32Z="$V5/build/fn-apps-32z"
FN_SRC_DIR="$WORK/fujinet" sh "$V5/scripts/build-jamesbrown-fn-apps.sh" "$FN_APPS_32Z"
for app in fnnews fnweather fnstocks fnbounce fnbattleship; do
  os9 copy -r "$FN_APPS_32Z/bin/$app" "$OUT,CMDS/$app"
  os9 attr -q -r -w -e -pr -pe "$OUT,CMDS/$app"
done

echo "built $OUT (Motorola 6809E, CoCo-safe I/O map, CMDS/basic09 + fnnews fnweather fnstocks fnbounce fnbattleship)"
