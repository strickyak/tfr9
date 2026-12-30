#!/bin/sh
# make-jamesbrown-dsk.sh -- build build/tfr911-jamesbrown.dsk for run-tfr911h-jamesbrown.sh.
#
# Stages a clean build workspace in build/jamesbrown-work/ from os/jamesbrown-dillera/
# (keeping os/jamesbrown-dillera/ read-only), builds the base NitrOS-9 Level 2 disk image,
# stamps the OS-9 RBF LSN 0 volume name to 'tfr911-jamesbrown.dsk', and installs
# os/nitros9/cmds/basic09 (imported from v4/turbolab/data/cmds/basic09) plus the 5 CMOC C
# FujiNet apps into CMDS.
set -eu

V5=$(cd "$(dirname "$0")/.." && pwd)
. "$V5/scripts/env.sh"

L2_DIR=${DILLERA_L2_DIR:-$V5/os/jamesbrown-dillera}
WORK="$V5/build/jamesbrown-work"
BASE_DSK=${JAMESBROWN_BASE_DSK:-$WORK/build/tfr911-level2.dsk}
BASIC09_MOD="$V5/os/nitros9/cmds/basic09"
OUT=${1:-$V5/build/tfr911-jamesbrown.dsk}

if [ ! -f "$BASIC09_MOD" ]; then
  echo "error: missing $BASIC09_MOD" >&2
  exit 1
fi

if [ -z "${JAMESBROWN_BASE_DSK:-}" ]; then
  if [ ! -d "$L2_DIR" ]; then
    echo "error: JamesBrown source tree not found at $L2_DIR (set DILLERA_L2_DIR)" >&2
    exit 1
  fi
  rm -rf "$WORK"
  mkdir -p "$WORK"
  for item in Makefile rmake-l2.tcl unix.tcl startup helpmsg.unix launcher.asm gen-rom-header.py modules games fujinet; do
    if [ -e "$L2_DIR/$item" ]; then
      cp -R "$L2_DIR/$item" "$WORK/$item"
    fi
  done
  mkdir -p "$WORK/build/tfr911/level2"
  # Upstream nitros9 level1/modules/init.asm `use builddate` when NOS9VER!=0.
  printf ' fcc "%s "\n' "$(date +%Y-%m-%d)" > "$WORK/build/tfr911/level2/builddate"
  # Upstream toolshed `os9 format -l99999` fails (99999 = 3*3*41*271 -> 271 spt > 255);
  # 99840 (195x128x4) is <= 99999 and formats cleanly on both old and new toolshed.
  sed 's/-sectors 99999/-sectors 99840/' "$WORK/rmake-l2.tcl" > "$WORK/rmake-l2.tcl.tmp" && \
    mv "$WORK/rmake-l2.tcl.tmp" "$WORK/rmake-l2.tcl"
  if [ -f "$WORK/helpmsg.unix" ]; then
    if [ -f "$SHELF/nitros9/level2/coco3/sys/helpmsg" ]; then
      cat "$SHELF/nitros9/level2/coco3/sys/helpmsg" "$WORK/helpmsg.unix" > "$WORK/build/helpmsg"
    else
      cp "$WORK/helpmsg.unix" "$WORK/build/helpmsg"
    fi
  fi
  JOBS=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)
  MAKEFLAGS= MFLAGS= make -C "$WORK" -j "$JOBS" NITROS9_DIR="$SHELF/nitros9" FN_APPS="" build/tfr911-level2.dsk
elif [ ! -f "$BASE_DSK" ]; then
  echo "error: JAMESBROWN_BASE_DSK not found: $BASE_DSK" >&2
  exit 1
fi

mkdir -p "$(dirname "$OUT")"
cp "$BASE_DSK" "$OUT"

# Stamp RBF LSN 0 DD.NAM (offset 0x1F, 32 bytes, high-bit terminated) to 'tfr911-jamesbrown.dsk'.
python3 - "$OUT" << 'PY'
import sys
path = sys.argv[1]
with open(path, "r+b") as f:
    name = bytearray(b"tfr911-jamesbrown.dsk")
    name[-1] |= 0x80
    field = bytes(name) + b"\x00" * (32 - len(name))
    assert len(field) == 32
    f.seek(0x1F)
    f.write(field)
PY

os9 copy -r "$BASIC09_MOD" "$OUT,CMDS/basic09"
os9 attr -q -r -e -pr -pe -nw -npw -ns "$OUT,CMDS/basic09"

# Build and install the 5 CMOC C FujiNet apps (fnnews, fnweather, fnstocks, fnbounce, fnbattleship)
FN_APPS_DIR="$V5/build/fn-apps"
sh "$V5/scripts/build-jamesbrown-fn-apps.sh" "$FN_APPS_DIR"
for app in fnnews fnweather fnstocks fnbounce fnbattleship; do
  os9 copy -r "$FN_APPS_DIR/bin/$app" "$OUT,CMDS/$app"
  os9 attr -q -r -w -e -pr -pe "$OUT,CMDS/$app"
done

echo "built $OUT (with CMDS/basic09 + fnnews fnweather fnstocks fnbounce fnbattleship)"
