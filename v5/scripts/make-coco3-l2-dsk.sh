#!/bin/sh
# make-coco3-l2-dsk.sh -- build CoCo 3 NitrOS-9 Level 2 (6809) floppy disk image
# build/l2_coco3.dsk for coco3-nitros9-l2.pak (universal: TFR/911H + Centipede 32z).
#
# Uses $SHELF/nitros9/recipes/coco3/floppy (CPU=6809, TRACKS=80: 80T/2S/18spt = 720 KB,
# includes CMDS/basic09, CMDS/runb, gfx, gfx2, inkey, syscall, grfdrv, shell,
# plus all standard Level 2 commands: mmap, smap, pmap, proc, dmem, modpatch,
# montype, reboot, wcreate, minted, cputype, cobbler, os9gen), staged in
# build/coco3-l2-work/ with two universal-hardware adaptations:
#   1. os/jamesbrown-32z/modules/clock.asm: uses motherboard PIA0 ($FF00-$FF03)
#      60 Hz VSYNC _IRQ instead of GIME $FF92 VBORD IRQ, so keyboard scanning
#      (vtio.dr D.AltIRQ) and clock ticks work on Centipede 32z (CoCo 2/3
#      cartridge slot has no _IRQ pin) AND on TFR/911H (hamster_coco3 ticks PIA0).
#   2. Track 34 REL patched `stb >$FFD9` -> `stb >$FFD8` (with recomputed 24-bit
#      OS-9 CRC) so Centipede 32z on a real CoCo 2 stays at 0.895 MHz.
set -eu

V5=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
. "$V5/scripts/env.sh"

RECIPE_DIR="$SHELF/nitros9/recipes/coco3/floppy"
CLOCK_ASM="$V5/os/jamesbrown-32z/modules/clock.asm"
L2_SRC=${DILLERA_L2_DIR:-$V5/os/jamesbrown-dillera}
INFO_SRC="$L2_SRC/games/info.c"
WORK="$V5/build/coco3-l2-work"
OUT=${1:-"$V5/build/l2_coco3.dsk"}

if [ ! -d "$RECIPE_DIR" ]; then
  echo "error: missing nitros9 coco3 floppy recipe: $RECIPE_DIR" >&2
  exit 1
fi
if [ ! -f "$CLOCK_ASM" ]; then
  echo "error: missing PIA0 clock source: $CLOCK_ASM" >&2
  exit 1
fi

rm -rf "$WORK"
mkdir -p "$WORK"
cp "$RECIPE_DIR/defsfile" "$RECIPE_DIR/recipe.mak" "$WORK/"
EXTRA_L2="cobbler cputype minted modpatch montype os9gen proc reboot wcreate"
if ! grep -q 'CMDS_BASE.*pmap' "$SHELF/nitros9/recipes/coco3/coco3.mak" 2>/dev/null; then
  EXTRA_L2="$EXTRA_L2 dmem mmap pmap smap"
fi
cat >> "$WORK/recipe.mak" <<EOF

# Add standard Level 2 & CoCo 3 Level 2 commands omitted from Level-1 STDCMDS.
LEVEL2_EXTRA_CMDS = $EXTRA_L2
CMDS_EXTRA += \$(LEVEL2_EXTRA_CMDS)
EOF
sed 's|include \.\./coco3\.mak|include $(NITROS9DIR)/recipes/coco3/coco3.mak|' \
  "$RECIPE_DIR/makefile" > "$WORK/makefile"
cp "$CLOCK_ASM" "$WORK/clock.asm"

# Clear inherited MAKEFLAGS/MFLAGS so `make -B release` does not break recipe sub-make.
MAKEFLAGS= MFLAGS= make -C "$WORK" NITROS9DIR="$SHELF/nitros9" CPU=6809 TRACKS=80

mkdir -p "$(dirname "$OUT")"
cp "$WORK/l2_coco3.dsk" "$OUT"

# Patch Track 34 REL (`stb >$FFD9` -> `stb >$FFD8`) and recompute OS-9 24-bit CRC.
python3 - "$OUT" <<'PY'
import sys
p = sys.argv[1]
buf = bytearray(open(p, "rb").read())
trk34_off = (34 * 2) * 18 * 256
if len(buf) >= trk34_off + 18 * 256 and buf[trk34_off:trk34_off+2] == b"OS" and buf[trk34_off+6:trk34_off+8] == b"\x87\xcd":
    mod_off = trk34_off + 6
    mod_sz = (buf[mod_off + 2] << 8) | buf[mod_off + 3]
    rel = buf[mod_off:mod_off + mod_sz]
    idx = rel.find(b"\xf7\xff\xd9")
    if idx >= 0:
        rel[idx + 2] = 0xD8
        crc = 0xFFFFFF
        for b in rel[:-3]:
            crc ^= b << 16
            for _ in range(8):
                crc <<= 1
                if crc & 0x1000000:
                    crc ^= 0x1800063
        crc ^= 0xFFFFFF
        rel[-3] = (crc >> 16) & 0xFF
        rel[-2] = (crc >> 8) & 0xFF
        rel[-1] = crc & 0xFF
        buf[mod_off:mod_off + mod_sz] = rel
        open(p, "wb").write(buf)
PY

# Build and install CMDS/info targeting the e1 InfoPort at $FF7C-$FF7D (plain text for CoCo 3 vtio).
if [ -f "$INFO_SRC" ] && command -v cmoc >/dev/null 2>&1; then
  python3 - "$INFO_SRC" "$WORK/info.c" <<'PY'
import pathlib, sys
src = pathlib.Path(sys.argv[1]).read_text()
repls = [
    ("0xFF43", "0xFF7C"),
    ("0xFF44", "0xFF7D"),
    ("$FF43", "$FF7C"),
    ("$FF44", "$FF7D"),
    ("byte ll, plain;", "byte ll, plain = 1;"),
    ("    put(\", as the TFR/911H pretends to be\");\n", ""),
    (" on the TFR/911H", " (CoCo 3)"),
    ("the clock runs from the GIME's VBORD IRQ", "the clock runs from PIA0 60Hz VSYNC IRQ"),
    ("Hardware (from the TFR/911H firmware)", "Hardware (from firmware)"),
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
]
for old, new in repls:
    if old not in src:
        raise SystemExit(f"make-coco3-l2-dsk: expected {old!r} in info.c")
    src = src.replace(old, new)
pathlib.Path(sys.argv[2]).write_text(src)
PY
  (cd "$WORK" && cmoc --os9 --function-stack=0 --add-os9-stack-space=1024 -o info info.c)
  os9 copy -r "$WORK/info" "$OUT,CMDS/info"
  os9 attr -q -r -e -pr -pe -nw -npw -ns "$OUT,CMDS/info"
else
  echo "error: missing $INFO_SRC or cmoc; cannot build CMDS/info for $OUT" >&2
  exit 1
fi

echo "built $OUT (80-track 720KB 6809 CoCo 3 NitrOS-9 L2, PIA0 60Hz clock, full L2 CMDS + basic09/runb/info)"
