#!/bin/sh
# Build stored-ZIP (zip -0) .pak bundles into build/paks/ for all available v5 configurations.
# Static files (manifest.txt, run.tcl, README.md, optional startup.bas / startup / startup.type)
# are staged from paks/<name>/; disk/ROM images are located/built and combined here.
# Usage: sh scripts/make-paks.sh [OUT_DIR]
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V5_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
V5="$V5_ROOT"
. "$V5_ROOT/scripts/env.sh"
OUT_DIR=${1:-"$V5_ROOT/build/paks"}
PAKS_SRC="$V5_ROOT/paks"
STAGE_ROOT="$V5_ROOT/build/pak-stage"

if ! command -v zip >/dev/null 2>&1; then
  echo "make-paks.sh: 'zip' command not found" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"
rm -rf "$STAGE_ROOT"
mkdir -p "$STAGE_ROOT"

# Helper: find first existing file among arguments
find_first() {
  for p in "$@"; do
    if [ -n "$p" ] && [ -f "$p" ]; then
      printf '%s\n' "$p"
      return 0
    fi
  done
  return 1
}

# Helper: copy static source files from paks/<name>/ into a staging directory
# (manifest.txt, run.tcl, README.md, and any optional files like startup.bas).
stage_pak_src() {
  pak_name=$1
  dst_dir=$2
  src_dir="$PAKS_SRC/$pak_name"
  if [ ! -d "$src_dir" ]; then
    echo "make-paks.sh: missing pak source directory: $src_dir" >&2
    exit 1
  fi
  mkdir -p "$dst_dir"
  for f in "$src_dir"/*; do
    [ -f "$f" ] || continue
    base=$(basename "$f")
    case "$base" in
      *~|*.swp|*.bak|build-pak.sh|*.asm) continue ;;
    esac
    cp "$f" "$dst_dir/$base"
  done
  if [ ! -f "$dst_dir/manifest.txt" ] || [ ! -f "$dst_dir/run.tcl" ]; then
    echo "make-paks.sh: $src_dir must contain manifest.txt and run.tcl" >&2
    exit 1
  fi
}

# Helper: pack a staged directory into OUT_DIR/<name>.pak using stored ZIP (zip -0)
pack_dir() {
  pak_name=$1
  src_dir=$2
  out_pak="$OUT_DIR/$pak_name.pak"
  rm -f "$out_pak"
  (cd "$src_dir" && zip -0 -q -r "$out_pak" .)
  sz=$(wc -c < "$out_pak" | tr -d ' ')
  printf '  packed %-30s (%s bytes)\n' "$pak_name.pak" "$sz"
}

echo "Building .pak archives into $OUT_DIR ..."

# 1. on9-turbo9os.pak (TFR/911H)
d="$STAGE_ROOT/on9-turbo9os"
stage_pak_src on9-turbo9os "$d"
pack_dir on9-turbo9os "$d"

# 2. on9-turbolab.pak (TFR/911H, forwards argv as WITH clauses)
d="$STAGE_ROOT/on9-turbolab"
stage_pak_src on9-turbolab "$d"
pack_dir on9-turbolab "$d"

# 2b. on23-centiscope.pak (Centipede 32z passive bus observer for CoCo 1/2/3)
d="$STAGE_ROOT/on23-centiscope"
stage_pak_src on23-centiscope "$d"
pack_dir on23-centiscope "$d"

# 3. flat65280-nitros9-l1.pak (universal: TFR/911H + Centipede 32z)
FLAT_IMG=$(find_first \
  "${V5_IMG_FLAT_BOOT:-}" \
  "${V5_IMG_FLAT65280:-}" \
  "$V5_ROOT/images/flat65280/flat65280.img" \
  "$V5_ROOT/images/flat65280.img" \
  "$SHELF/nitros9/recipes/flat65280/flat65280.img" \
  "$V5_ROOT/build/flat65280.img" \
  "$V5_ROOT/build/demo-pc/tfr911h-flat65280/flat65280.img" || true)
FLAT_DSK=$(find_first \
  "${V5_IMG_FLAT_DISK:-}" \
  "${V5_DSK_FLAT0:-}" \
  "$V5_ROOT/images/flat65280/flat0.dsk" \
  "$V5_ROOT/images/flat0.dsk" \
  "$SHELF/nitros9/recipes/flat65280/flat0.dsk" \
  "$V5_ROOT/build/flat0.dsk" \
  "$V5_ROOT/build/demo-pc/tfr911h-flat65280/flat0.dsk" || true)
if [ -n "$FLAT_IMG" ] && [ -n "$FLAT_DSK" ]; then
  d="$STAGE_ROOT/flat65280-nitros9-l1"
  stage_pak_src flat65280-nitros9-l1 "$d"
  cp "$FLAT_IMG" "$d/flat65280.img"
  cp "$FLAT_DSK" "$d/flat0.dsk"
  pack_dir flat65280-nitros9-l1 "$d"
fi

# 4. deep65280-nitros9-l2.pak (universal: TFR/911H + Centipede 32z)
DEEP_IMG=$(find_first \
  "${V5_IMG_DEEP_BOOT:-}" \
  "${V5_IMG_DEEP65280:-}" \
  "$V5_ROOT/images/deep65280/deep65280.img" \
  "$V5_ROOT/images/deep65280.img" \
  "$SHELF/nitros9/recipes/deep65280/deep65280.img" \
  "$V5_ROOT/build/deep65280.img" \
  "$V5_ROOT/build/demo-pc/tfr911h-deep65280/deep65280.img" || true)
DEEP_DSK=$(find_first \
  "${V5_IMG_DEEP_DISK:-}" \
  "${V5_DSK_DEEP0:-}" \
  "$V5_ROOT/images/deep65280/deep0.dsk" \
  "$V5_ROOT/images/deep0.dsk" \
  "$SHELF/nitros9/recipes/deep65280/deep0.dsk" \
  "$V5_ROOT/build/deep0.dsk" \
  "$V5_ROOT/build/demo-pc/tfr911h-deep65280/deep0.dsk" || true)
if [ -n "$DEEP_IMG" ] && [ -n "$DEEP_DSK" ]; then
  d="$STAGE_ROOT/deep65280-nitros9-l2"
  stage_pak_src deep65280-nitros9-l2 "$d"
  cp "$DEEP_IMG" "$d/deep65280.img"
  cp "$DEEP_DSK" "$d/deep0.dsk"
  pack_dir deep65280-nitros9-l2 "$d"
fi

# 5. jamesbrown.pak (universal: carries TFR/911H and/or Centipede 32z disks)
JB_TFR=$(find_first \
  "$V5_ROOT/build/tfr911-jamesbrown.dsk" \
  "$V5_ROOT/images/tfr911-jamesbrown.dsk" || true)
JB_32Z=$(find_first \
  "$V5_ROOT/build/centipede32z-jamesbrown.dsk" \
  "$V5_ROOT/images/centipede32z-jamesbrown.dsk" || true)
if [ -n "$JB_TFR" ] || [ -n "$JB_32Z" ]; then
  d="$STAGE_ROOT/jamesbrown"
  stage_pak_src jamesbrown "$d"
  [ -n "$JB_TFR" ] && cp "$JB_TFR" "$d/tfr911-jamesbrown.dsk"
  [ -n "$JB_32Z" ] && cp "$JB_32Z" "$d/centipede32z-jamesbrown.dsk"
  pack_dir jamesbrown "$d"

  # 5b. foggy-jamesbrown.pak (universal: JamesBrown over USB foggynet, no ESP32 hardware required)
  d="$STAGE_ROOT/foggy-jamesbrown"
  stage_pak_src foggy-jamesbrown "$d"
  if [ -n "$JB_TFR" ]; then cp "$JB_TFR" "$d/tfr911-jamesbrown.dsk"; fi
  if [ -n "$JB_32Z" ]; then cp "$JB_32Z" "$d/centipede32z-jamesbrown.dsk"; fi
  pack_dir foggy-jamesbrown "$d"
fi

# 6. coco2-basic.pak (universal: TFR/911H + Centipede 32z)
C2_DSK=$(find_first \
  "$V5_ROOT/build/coco2_basic.dsk" \
  "$V5_ROOT/images/coco2_basic.dsk" || true)
if [ -n "$C2_DSK" ]; then
  d="$STAGE_ROOT/coco2-basic"
  stage_pak_src coco2-basic "$d"
  cp "$C2_DSK" "$d/coco2_basic.dsk"
  pack_dir coco2-basic "$d"
fi

# 7. coco3-basic.pak (universal: TFR/911H + Centipede 32z)
C3_DSK=$(find_first \
  "$V5_ROOT/build/coco3_basic.dsk" \
  "$V5_ROOT/images/coco3_basic.dsk" || true)
if [ -n "$C3_DSK" ]; then
  d="$STAGE_ROOT/coco3-basic"
  stage_pak_src coco3-basic "$d"
  cp "$C3_DSK" "$d/coco3_basic.dsk"
  pack_dir coco3-basic "$d"

  # 7a. on23-fdc.pak (Centipede 32z minimal zero-SLENB# FDC+Disk1.1 cartridge for real CoCo 3 & CoCo 1/2)
  d="$STAGE_ROOT/on23-fdc"
  stage_pak_src on23-fdc "$d"
  cp "$C3_DSK" "$d/coco3_basic.dsk"
  pack_dir on23-fdc "$d"
fi

# 7b-e. HDB-DOS 1.5 paks (Becker DriveWire + CoCoSDC, CoCo 2 & CoCo 3)
HDB_BCK2=$(find_first \
  "$V5_ROOT/images/hdbdos/hdbdw3bckt.rom" \
  "$SHELF/toolshed/hdbdos/hdbdw3bckt.rom" || true)
HDB_BCK3=$(find_first \
  "$V5_ROOT/images/hdbdos/hdbdw3bc3t.rom" \
  "$SHELF/toolshed/hdbdos/hdbdw3bc3t.rom" || true)
HDB_SDC=$(find_first \
  "$V5_ROOT/images/hdbdos/hdbsdc.rom" \
  "$SHELF/toolshed/hdbdos/hdbsdc.rom" || true)

make_rsdos_vol() {
  vol_path=$1
  bas_name=$2
  bas_text=$3
  rm -f "$vol_path"
  decb dskini -3 "$vol_path" >/dev/null
  printf '%s\n' "$bas_text" > "$STAGE_ROOT/_tmp.bas"
  decb copy -0 -a -t -r "$STAGE_ROOT/_tmp.bas" "$vol_path,$bas_name" >/dev/null
  rm -f "$STAGE_ROOT/_tmp.bas"
}

if command -v decb >/dev/null 2>&1 && { [ -n "$HDB_BCK2" ] || [ -n "$HDB_BCK3" ] || [ -n "$HDB_SDC" ]; }; then
  HDB_WORK="$STAGE_ROOT/_hdb_disks"
  mkdir -p "$HDB_WORK"

  # Two 35-track RS-DOS floppy images with distinct marker files for DRIVE OFF 1 testing.
  make_rsdos_vol "$HDB_WORK/floppy0.dsk" "FLOPPY0.BAS" '10 PRINT "HELLO FROM FLOPPY 0!"'
  make_rsdos_vol "$HDB_WORK/floppy1.dsk" "FLOPPY1.BAS" '10 PRINT "HELLO FROM FLOPPY 1!"'

  # Four-volume (4 x 630 sectors = 645,120 bytes) HDB-DOS container image for Drive #0.
  make_rsdos_vol "$HDB_WORK/v0.dsk" "VOL0.BAS" '10 PRINT "HELLO FROM HDB VOLUME 0!"'
  printf '%s\n' '10 PRINT "HDB-DOS 1.5 READY! TRY DRIVE OFF 1"' > "$STAGE_ROOT/_tmp.bas"
  decb copy -0 -a -t -r "$STAGE_ROOT/_tmp.bas" "$HDB_WORK/v0.dsk,HELLO.BAS" >/dev/null
  rm -f "$STAGE_ROOT/_tmp.bas"
  make_rsdos_vol "$HDB_WORK/v1.dsk" "VOL1.BAS" '10 PRINT "HELLO FROM HDB VOLUME 1!"'
  make_rsdos_vol "$HDB_WORK/v2.dsk" "VOL2.BAS" '10 PRINT "HELLO FROM HDB VOLUME 2!"'
  make_rsdos_vol "$HDB_WORK/v3.dsk" "VOL3.BAS" '10 PRINT "HELLO FROM HDB VOLUME 3!"'
  cat "$HDB_WORK/v0.dsk" "$HDB_WORK/v1.dsk" "$HDB_WORK/v2.dsk" "$HDB_WORK/v3.dsk" > "$HDB_WORK/hdb_multi0.dsk"

  # Two-volume (2 x 630 sectors = 322,560 bytes) HDB-DOS container image for CoCoSDC Drive #1.
  make_rsdos_vol "$HDB_WORK/s1v0.dsk" "SDC1V0.BAS" '10 PRINT "HELLO FROM COCOSDC #1 VOL 0!"'
  make_rsdos_vol "$HDB_WORK/s1v1.dsk" "SDC1V1.BAS" '10 PRINT "HELLO FROM COCOSDC #1 VOL 1!"'
  cat "$HDB_WORK/s1v0.dsk" "$HDB_WORK/s1v1.dsk" > "$HDB_WORK/hdb_multi1.dsk"

  FN_AUTORUN=$(find_first \
    "${V5_IMG_FUJINET_AUTORUN:-}" \
    "$V5_ROOT/images/fujinet/autorun.dsk" \
    "$SHELF/fujinet-firmware/data/BUILD_COCO/autorun.dsk" || true)
  FN_COPYING=$(find_first \
    "$V5_ROOT/images/fujinet/COPYING" \
    "$SHELF/fujinet-firmware/LICENSE" || true)

  stage_fujinet_autorun() {
    dst=$1
    if [ -n "$FN_AUTORUN" ]; then
      cp "$FN_AUTORUN" "$dst/autorun.dsk"
      if [ -n "$FN_COPYING" ]; then
        cp "$FN_COPYING" "$dst/COPYING"
      fi
      cat > "$dst/NOTICE.txt" <<'EOF'
This .pak bundles unmodified third-party FujiNet CoCo CONFIG software
(autorun.dsk) for `run=fuji` and `run=lobby` modes.

  - autorun.dsk (AUTOEXEC.BAS, LOGO.BIN, CFGLOAD.BIN, WIFI/MAIN/FILES.BIN,
    WIFI3/MAIN3/FILES3.BIN)
    Licensed under the GNU General Public License v3 (see COPYING).
    Upstream source repositories:
      https://github.com/FujiNetWIFI/fujinet-firmware
        (data/BUILD_COCO/autorun.dsk, commit 6779002aa00d23ea182c124b096585a4b7c68e97)
      https://github.com/FujiNetWIFI/fujinet-config
        (CoCo CONFIG client, commit 2cb4ba00c2941b41f0fab6fa310d6d0591a46f7e)
      https://github.com/FujiNetWIFI/fujinet-lib
        (CoCo DriveWire/FujiNet C library, commit 52f55b24ac7a160e6a0b3249333251d2f6ca11e4)
EOF
    fi
  }

  if [ -n "$HDB_BCK2" ]; then
    d="$STAGE_ROOT/coco2-hdbdos-becker"
    stage_pak_src coco2-hdbdos-becker "$d"
    cp "$HDB_BCK2" "$d/hdbdw3bckt.rom"
    cp "$HDB_WORK/hdb_multi0.dsk" "$d/hdb_dw0.dsk"
    cp "$HDB_WORK/floppy0.dsk"    "$d/floppy0.dsk"
    cp "$HDB_WORK/floppy1.dsk"    "$d/floppy1.dsk"
    stage_fujinet_autorun "$d"
    pack_dir coco2-hdbdos-becker "$d"
  fi
  if [ -n "$HDB_BCK3" ]; then
    d="$STAGE_ROOT/coco3-hdbdos-becker"
    stage_pak_src coco3-hdbdos-becker "$d"
    cp "$HDB_BCK3" "$d/hdbdw3bc3t.rom"
    # Patch SENDY's CoCo 3 speed-poke (`leax 3,x` -> `$FFD9`) to `leax 2,x` (`$FFD8`, 0.895 MHz)
    # so Centipede 32z in a real CoCo 2 does not overclock the motherboard SAM/VDG/DRAM
    # (harmless on TFR/911H, which runs full speed regardless of $FFD8/$FFD9).
    python3 - "$d/hdbdw3bc3t.rom" <<'PY'
import sys
p = sys.argv[1]
buf = bytearray(open(p, "rb").read())
pat = bytes([0x8E, 0xFF, 0xD6, 0xB6, 0xFF, 0xFC, 0x81, 0xFE, 0x26, 0x02, 0x30, 0x03, 0xA7, 0x84])
idx = buf.find(pat)
if idx >= 0:
    buf[idx + 11] = 0x02  # leax 3,x ($FFD9) -> leax 2,x ($FFD8)
    open(p, "wb").write(buf)
PY
    cp "$HDB_WORK/hdb_multi0.dsk" "$d/hdb_dw0.dsk"
    cp "$HDB_WORK/floppy0.dsk"    "$d/floppy0.dsk"
    cp "$HDB_WORK/floppy1.dsk"    "$d/floppy1.dsk"
    stage_fujinet_autorun "$d"
    pack_dir coco3-hdbdos-becker "$d"
  fi
  if [ -n "$HDB_SDC" ]; then
    d="$STAGE_ROOT/coco2-hdbdos-sdc"
    stage_pak_src coco2-hdbdos-sdc "$d"
    cp "$HDB_SDC" "$d/hdbsdc.rom"
    cp "$HDB_WORK/hdb_multi0.dsk" "$d/hdb_sdc0.vhd"
    cp "$HDB_WORK/hdb_multi1.dsk" "$d/hdb_sdc1.vhd"
    cp "$HDB_WORK/floppy0.dsk"    "$d/floppy0.dsk"
    cp "$HDB_WORK/floppy1.dsk"    "$d/floppy1.dsk"
    pack_dir coco2-hdbdos-sdc "$d"

    d="$STAGE_ROOT/coco3-hdbdos-sdc"
    stage_pak_src coco3-hdbdos-sdc "$d"
    cp "$HDB_SDC" "$d/hdbsdc.rom"
    cp "$HDB_WORK/hdb_multi0.dsk" "$d/hdb_sdc0.vhd"
    cp "$HDB_WORK/hdb_multi1.dsk" "$d/hdb_sdc1.vhd"
    cp "$HDB_WORK/floppy0.dsk"    "$d/floppy0.dsk"
    cp "$HDB_WORK/floppy1.dsk"    "$d/floppy1.dsk"
    pack_dir coco3-hdbdos-sdc "$d"
  fi
fi

# 8. coco2-nitros9-l1.pak (universal: TFR/911H + Centipede 32z floppy boot with autotype DOS)
L1_COCO=$(find_first \
  "${V5_IMG_COCO2_L1_FLOPPY:-}" \
  "${V5_DSK_COCO2_L1:-}" \
  "$V5_ROOT/images/l1_coco.dsk" \
  "$SHELF/build-nitros9-L1.coco2.6809.t80/l1_coco.dsk" \
  "$SHELF/nitros9/recipes/coco/floppy/l1_coco.dsk" \
  "$V5_ROOT/build/demo-pc/coco2_nitros9_l1/f0" \
  "$V5_ROOT/build/demo-pc/centipede32z-coco2-nitros9-l1/f0" || true)
if [ -n "$L1_COCO" ]; then
  d="$STAGE_ROOT/coco2-nitros9-l1"
  stage_pak_src coco2-nitros9-l1 "$d"
  cp "$L1_COCO" "$d/l1_coco.dsk"
  # Install 6809 Basic09 and RunB into CMDS/ (runs on both Centipede 32z 6809E and TFR/911H 6309).
  L1_BASIC09=$(find_first \
    "$V5_ROOT/os/nitros9/cmds/basic09" \
    "$SHELF/nitros9-languages/basic09/basic09_6809" || true)
  L1_RUNB=$(find_first \
    "$V5_ROOT/os/nitros9/cmds/runb" \
    "$SHELF/@nitros9~modoc/level1/coco1/cmds/runb" \
    "$SHELF/nitros9-languages/basic09/runb_6809" || true)
  if command -v os9 >/dev/null 2>&1; then
    if [ -n "$L1_BASIC09" ]; then
      os9 copy -r "$L1_BASIC09" "$d/l1_coco.dsk,CMDS/basic09"
      os9 attr -q -r -e -pr -pe -nw -npw -ns "$d/l1_coco.dsk,CMDS/basic09"
    fi
    if [ -n "$L1_RUNB" ]; then
      os9 copy -r "$L1_RUNB" "$d/l1_coco.dsk,CMDS/runb"
      os9 attr -q -r -e -pr -pe -nw -npw -ns "$d/l1_coco.dsk,CMDS/runb"
    fi
  fi
  pack_dir coco2-nitros9-l1 "$d"
fi

# 8b. coco3-nitros9-l2.pak (universal: TFR/911H + Centipede 32z CoCo 3 floppy boot with autotype DOS)
L2_COCO3=$(find_first \
  "${V5_IMG_COCO3_L2_FLOPPY:-}" \
  "${V5_DSK_COCO3_L2:-}" \
  "$V5_ROOT/build/l2_coco3.dsk" \
  "$V5_ROOT/images/l2_coco3.dsk" \
  "$SHELF/build-nitros9-L2.coco3.6809.t80/l2_coco3.dsk" || true)
if [ -z "$L2_COCO3" ] && [ -d "$SHELF/nitros9/recipes/coco3/floppy" ]; then
  sh "$V5_ROOT/scripts/make-coco3-l2-dsk.sh" "$V5_ROOT/build/l2_coco3.dsk"
  L2_COCO3="$V5_ROOT/build/l2_coco3.dsk"
fi
if [ -n "$L2_COCO3" ]; then
  d="$STAGE_ROOT/coco3-nitros9-l2"
  stage_pak_src coco3-nitros9-l2 "$d"
  cp "$L2_COCO3" "$d/l2_coco3.dsk"
  # Patch Track 34 REL (`stb >$FFD9` -> `stb >$FFD8`) and recompute REL's OS-9 24-bit CRC so
  # Centipede 32z on a real CoCo 2 stays at 0.895 MHz (harmless on TFR/911H, which runs full speed).
  python3 - "$d/l2_coco3.dsk" <<'PY'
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
        # Recompute OS-9 24-bit CRC (poly 0x800063, init 0xFFFFFF, inverted output)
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
  # Ensure 6809 Basic09 and RunB are present in CMDS/ (runs on both Centipede 32z 6809E and TFR/911H 6309).
  if command -v os9 >/dev/null 2>&1; then
    L2_BASIC09=$(find_first \
      "$V5_ROOT/os/nitros9/cmds/basic09" \
      "$SHELF/nitros9-languages/basic09/basic09_6809" || true)
    L2_RUNB=$(find_first \
      "$V5_ROOT/os/nitros9/cmds/runb" \
      "$SHELF/@nitros9~modoc/level1/coco1/cmds/runb" \
      "$SHELF/nitros9-languages/basic09/runb_6809" || true)
    if [ -n "$L2_BASIC09" ] && ! os9 attr "$d/l2_coco3.dsk,CMDS/basic09" >/dev/null 2>&1; then
      os9 copy -r "$L2_BASIC09" "$d/l2_coco3.dsk,CMDS/basic09"
      os9 attr -q -r -e -pr -pe -nw -npw -ns "$d/l2_coco3.dsk,CMDS/basic09"
    fi
    if [ -n "$L2_RUNB" ] && ! os9 attr "$d/l2_coco3.dsk,CMDS/runb" >/dev/null 2>&1; then
      os9 copy -r "$L2_RUNB" "$d/l2_coco3.dsk,CMDS/runb"
      os9 attr -q -r -e -pr -pe -nw -npw -ns "$d/l2_coco3.dsk,CMDS/runb"
    fi
  fi
  pack_dir coco3-nitros9-l2 "$d"
fi

# Helper: build a CoCo 3 NitrOS-9 Level 2 Ease of Use (EOU 1.0.1) .pak (M6809 or H6309 edition)
build_eou_pak() {
  eou_pak_name=$1
  eou_dir=$2
  eou_zip=$3
  eou_dsk_stem=$4
  eou_vhd_stem=$5

  eou_src_dsk=$(find_first "$eou_dir/$eou_dsk_stem.dsk" "$eou_dir/$eou_dsk_stem.DSK" || true)
  eou_src_vhd=$(find_first "$eou_dir/$eou_vhd_stem.VHD" "$eou_dir/$eou_vhd_stem.vhd" || true)
  if { [ -z "$eou_src_dsk" ] || [ -z "$eou_src_vhd" ]; } && [ -f "$eou_zip" ]; then
    if command -v unzip >/dev/null 2>&1; then
      mkdir -p "$eou_dir"
      unzip -q -o "$eou_zip" -d "$eou_dir"
      eou_src_dsk=$(find_first "$eou_dir/$eou_dsk_stem.dsk" "$eou_dir/$eou_dsk_stem.DSK" || true)
      eou_src_vhd=$(find_first "$eou_dir/$eou_vhd_stem.VHD" "$eou_dir/$eou_vhd_stem.vhd" || true)
    fi
  fi

  if [ -z "$eou_src_dsk" ] || [ -z "$eou_src_vhd" ]; then
    echo "make-paks.sh: skipping $eou_pak_name.pak ($eou_zip and $eou_dir/{$eou_dsk_stem.dsk,$eou_vhd_stem.VHD} not found)" >&2
    return 0
  fi

  eou_dsk_file="$eou_dsk_stem.dsk"
  eou_vhd_file="$eou_vhd_stem.VHD"
  d="$STAGE_ROOT/$eou_pak_name"
  stage_pak_src "$eou_pak_name" "$d"
  cp "$eou_src_dsk" "$d/$eou_dsk_file"
  cp "$eou_src_vhd" "$d/$eou_vhd_file"

  # Activate EOU's emulator RGB / 80-column profile (`BOOTS/env.file.emusoftclock`: MONTYPE=1, DEFTYPE=7)
  # and hardware-RTC startup (`BOOTS/startup.emuhwareclock`: skips interactive `Time ?` prompt).
  if command -v os9 >/dev/null 2>&1; then
    if os9 copy "$d/$eou_vhd_file,BOOTS/env.file.emusoftclock" "$d/env.file.emusoftclock" >/dev/null 2>&1; then
      os9 copy -r "$d/env.file.emusoftclock" "$d/$eou_vhd_file,SYS/env.file"
      os9 attr -q -r -w -pr -npw -ne -npe -ns "$d/$eou_vhd_file,SYS/env.file"
      rm -f "$d/env.file.emusoftclock"
    fi
    if os9 copy "$d/$eou_vhd_file,BOOTS/startup.emuhwareclock" "$d/startup.emuhwareclock" >/dev/null 2>&1; then
      os9 copy -r "$d/startup.emuhwareclock" "$d/$eou_vhd_file,startup"
      os9 attr -q -r -w -pr -npw -ne -npe -ns "$d/$eou_vhd_file,startup"
      rm -f "$d/startup.emuhwareclock"
    fi
  fi

  # 1) Patch Track 34 REL (`stb >$FFD9` -> `stb >$FFD8`) for Centipede 32z CoCo 2 safety.
  # 2) Assemble compact HydraDsk driver (`HyDsk`, head $44 at $FF60-$FF63, <= 234 B), splice it
  #    in-place over OS9Boot's legacy $FF80 EmuDsk module, and retarget DD/H1 descriptors in
  #    OS9Boot from `EmuDsk` ($FF80) to `HyDsk` ($FF60) so real CoCo 3 + FujiNet Hat boots
  #    with zero $FF80 D4 bus contention and non-blocking FIFO I/O.
  # 3) Replace the 102-byte `clock2_soft` module at the end of `OS9Boot` in-place with a
  #    102-byte 6809/6309 `Clock2` driver reading HydraPort head $42 (e1_rtc at $FF60/$FF62).
  eou_hydsk_mod="$STAGE_ROOT/eou_hydsk.mod"
  if [ ! -f "$eou_hydsk_mod" ] && command -v lwasm >/dev/null 2>&1 && [ -f "$V5_ROOT/os/coco3/eou_hydsk.asm" ]; then
    n9_dir=""
    for cand in "$SHELF/nitros9" "$V5_ROOT/../../nitros9" "$HOME/modoc/coco-shelf/nitros9"; do
      if [ -d "$cand/defs" ] && [ -d "$cand/level2/coco3" ]; then
        n9_dir="$cand"
        break
      fi
    done
    if [ -n "$n9_dir" ]; then
      (cd "$STAGE_ROOT" && lwasm --6809 -DH6309=0 \
        --pragma=pcaspcr,nosymbolcase,condundefzero,undefextern,dollarnotlocal,noforwardrefmax \
        --no-warn=ifp1 --format=os9 -Dcoco3=1 \
        -I"$n9_dir/level2/coco3" -I"$n9_dir/defs" \
        -o "$eou_hydsk_mod" "$V5_ROOT/os/coco3/eou_hydsk.asm" >/dev/null)
    fi
  fi

  python3 - "$d/$eou_dsk_file" "$eou_hydsk_mod" <<'PY'
import os, sys

def os9_crc24(data_without_crc):
    crc = 0xFFFFFF
    for b in data_without_crc:
        crc ^= b << 16
        for _ in range(8):
            crc <<= 1
            if crc & 0x1000000:
                crc ^= 0x1800063
    return crc ^ 0xFFFFFF

p = sys.argv[1]
hydsk_mod_path = sys.argv[2] if len(sys.argv) > 2 else ""
buf = bytearray(open(p, "rb").read())
dirty = False

for sides in (1, 2):
    trk34_off = (34 * sides) * 18 * 256
    if len(buf) >= trk34_off + 18 * 256 and buf[trk34_off:trk34_off+2] == b"OS" and buf[trk34_off+6:trk34_off+8] == b"\x87\xcd":
        mod_off = trk34_off + 6
        mod_sz = (buf[mod_off + 2] << 8) | buf[mod_off + 3]
        rel = buf[mod_off:mod_off + mod_sz]
        idx = rel.find(b"\xf7\xff\xd9")
        if idx >= 0:
            rel[idx + 2] = 0xD8
            crc = os9_crc24(rel[:-3])
            rel[-3] = (crc >> 16) & 0xFF
            rel[-2] = (crc >> 8) & 0xFF
            rel[-1] = crc & 0xFF
            buf[mod_off:mod_off + mod_sz] = rel
            dirty = True
        break

bt_lsn = (buf[0x15] << 16) | (buf[0x16] << 8) | buf[0x17]
bt_sz = (buf[0x18] << 8) | buf[0x19]
bt_start = bt_lsn * 256
bt_end = bt_start + bt_sz

if hydsk_mod_path and os.path.isfile(hydsk_mod_path) and bt_end <= len(buf):
    new_mod = open(hydsk_mod_path, "rb").read()
    # 1) Splice HyDsk driver over EmuDsk driver module
    pos = bt_start
    while True:
        name_pos = buf.find(b"EmuDs\xeb", pos, bt_end)
        if name_pos < 0:
            break
        hdr = buf.rfind(b"\x87\xcd", max(bt_start, name_pos - 48), name_pos)
        if hdr < bt_start:
            pos = name_pos + 1
            continue
        old_sz = (buf[hdr + 2] << 8) | buf[hdr + 3]
        ty = buf[hdr + 6]
        if ty == 0xE1:  # Device driver module (`EmuDsk` -> `HyDsk`)
            if len(new_mod) > old_sz:
                raise SystemExit(f"EOU HyDsk splice failed: new_mod={len(new_mod)} > old_sz={old_sz}")
            patched = bytearray(old_sz)
            patched[:len(new_mod) - 3] = new_mod[:-3]
            patched[2] = (old_sz >> 8) & 0xFF
            patched[3] = old_sz & 0xFF
            par = 0xFF
            for b in patched[:8]:
                par ^= b
            patched[8] = par
            crc = os9_crc24(patched[:-3])
            patched[-3] = (crc >> 16) & 0xFF
            patched[-2] = (crc >> 8) & 0xFF
            patched[-1] = crc & 0xFF
            buf[hdr:hdr + old_sz] = patched
            dirty = True
            pos = hdr + old_sz
        elif ty == 0xF1:  # Device descriptor (`DD`, `H1`: `EmuDsk` @ $FF80 -> `HyDsk` @ $FF60)
            desc = bytearray(buf[hdr:hdr + old_sz])
            rel_name = name_pos - hdr
            desc[rel_name:rel_name + 6] = b"HyDs\xeb\x00"
            if desc[14:17] == b"\x07\xff\x80":
                desc[16] = 0x60
            crc = os9_crc24(desc[:-3])
            desc[-3] = (crc >> 16) & 0xFF
            desc[-2] = (crc >> 8) & 0xFF
            desc[-1] = crc & 0xFF
            buf[hdr:hdr + old_sz] = desc
            dirty = True
            pos = hdr + old_sz
        else:
            pos = name_pos + 1

c2_off = bt_end - 0x66
if c2_off >= 0xC00 and bt_end <= len(buf) and buf[c2_off:c2_off+4] == b"\x87\xcd\x00\x66" and buf[c2_off+0x0D:c2_off+0x13] == b"Clock\xb2":
    c2 = bytearray(0x66)
    hdr8 = [0x87, 0xCD, 0x00, 0x66, 0x00, 0x0D, 0x21, 0x80]
    par = 0xFF
    for b in hdr8:
        par ^= b
    body = bytes(hdr8 + [par, 0x00, 0x14, 0x00, 0x00]) + b"Clock\xb2\x03" + bytes([
        0x20, 0x06, 0x12,              # Init:    BRA GetTime ; NOP
        0x20, 0x03, 0x12,              # GetTime: BRA GetTime ; NOP
        0x20, 0x00,                    # SetTime: BRA GetTime
        0x34, 0x01,                    # GetTime: PSHS CC
        0x1A, 0x50,                    #          ORCC #$50
        0x86, 0x42,                    #          LDA #$42 (HydraPort e1_rtc)
        0xB7, 0xFF, 0x60,              #          STA >$FF60 (claim)
        0x8E, 0xFF, 0x62,              #          LDX #$FF62 (HYDRA_D0/D1)
        0xEC, 0x84,                    #          LDD ,X     (CC, YY)
        0x80, 0x14,                    #          SUBA #20
        0x2B, 0x05,                    #          BMI yr1
        0xCB, 0x64, 0x4A, 0x2A, 0xFB,  # yr0:     ADDB #100 ; DECA ; BPL yr0
        0xD7, 0x28,                    # yr1:     STB <D.Year
        0xEC, 0x84, 0xDD, 0x29,        #          LDD ,X ; STD <D.Month
        0xEC, 0x84, 0x97, 0x34,        #          LDD ,X ; STA <D.Daywk
        0xD7, 0x2B,                    #          STB <D.Hour
        0xEC, 0x84, 0xDD, 0x2C,        #          LDD ,X ; STD <D.Min
        0x86, 0x3C, 0x97, 0x2E,        #          LDA #60 ; STA <D.Tick
        0x7F, 0xFF, 0x60,              #          CLR >$FF60 (free)
        0x35, 0x81,                    #          PULS CC,PC
    ])
    c2[:len(body)] = body
    crc = os9_crc24(c2[:-3])
    c2[-3] = (crc >> 16) & 0xFF
    c2[-2] = (crc >> 8) & 0xFF
    c2[-1] = crc & 0xFF
    buf[c2_off:bt_end] = c2
    dirty = True

if dirty:
    open(p, "wb").write(buf)
PY

  pack_dir "$eou_pak_name" "$d"
}

# 8c. coco3-nitros9-eou.pak (NitrOS-9 Level 2 Ease of Use 1.0.1 M6809: 68EMU.dsk floppy + 68SDC.VHD hard disk)
build_eou_pak \
  coco3-nitros9-eou \
  "${V5_IMG_EOU_DIR:-$V5_ROOT/build/eou-101-m6809}" \
  "${V5_IMG_EOU_ZIP:-$SHELF/inputs/eou-101-m6809.zip}" \
  68EMU \
  68SDC

# 8d. h-coco3-nitros9-eou.pak (NitrOS-9 Level 2 Ease of Use 1.0.1 H6309 native mode: 63EMU.DSK + 63SDC.VHD)
build_eou_pak \
  h-coco3-nitros9-eou \
  "${V5_IMG_EOU63_DIR:-$V5_ROOT/build/eou-101-h6309}" \
  "${V5_IMG_EOU63_ZIP:-$SHELF/inputs/eou-101-h6309.zip}" \
  63EMU \
  63SDC

# 9. on9-gep9-hatvan.pak (TFR/911H)
HV_BUILD_DIR="${V5_IMG_HATVAN_DIR:-$HOME/github.com/strickyak/hatvan-os/build}"
HV_KERN=$(find_first \
  "${V5_IMG_HATVAN_KERNEL:-}" \
  "$V5_ROOT/images/hatvan/kernel_6809.decb" \
  "$HV_BUILD_DIR/kernel_6809.decb" \
  "$V5_ROOT/build/demo-pc/tfr911h-gep9-hatvan/kernel_6809.decb" || true)
HV_RBF=$(find_first \
  "${V5_IMG_HATVAN_RBF:-}" \
  "$V5_ROOT/images/hatvan/rbf_6809.decb" \
  "$HV_BUILD_DIR/rbf_6809.decb" \
  "$V5_ROOT/build/demo-pc/tfr911h-gep9-hatvan/rbf_6809.decb" || true)
HV_PROC=$(find_first \
  "${V5_IMG_HATVAN_PROCFS:-}" \
  "$V5_ROOT/images/hatvan/procfs_6809.decb" \
  "$HV_BUILD_DIR/procfs_6809.decb" \
  "$V5_ROOT/build/demo-pc/tfr911h-gep9-hatvan/procfs_6809.decb" || true)
HV_DSK=$(find_first \
  "${V5_DSK_HATVAN0:-}" \
  "$V5_ROOT/images/hatvan/disk0.dsk" \
  "$V5_ROOT/images/hatvan/hatvan0.dsk" \
  "$HV_BUILD_DIR/disk0.dsk" \
  "$HV_BUILD_DIR/hatvan0.dsk" \
  "$V5_ROOT/build/demo-pc/tfr911h-gep9-hatvan/hatvan0.dsk" || true)
if [ -n "$HV_KERN" ] && [ -n "$HV_RBF" ] && [ -n "$HV_PROC" ] && [ -n "$HV_DSK" ]; then
  d="$STAGE_ROOT/on9-gep9-hatvan"
  stage_pak_src on9-gep9-hatvan "$d"
  cp "$HV_KERN" "$d/kernel_6809.decb"
  cp "$HV_RBF"  "$d/rbf_6809.decb"
  cp "$HV_PROC" "$d/procfs_6809.decb"
  cp "$HV_DSK"  "$d/hatvan0.dsk"
  pack_dir on9-gep9-hatvan "$d"
else
  echo "make-paks.sh: skipping on9-gep9-hatvan.pak ($HV_BUILD_DIR not found or missing kernel_6809.decb / rbf_6809.decb / procfs_6809.decb / disk0.dsk)" >&2
fi

# 10. on9-fuzix-multicomp09.pak (TFR/911H)
FZ_BIN=$(find_first \
  "${V5_IMG_FUZIX_BIN:-}" \
  "$V5_ROOT/images/fuzix/fuzix.bin" \
  "$HOME/nand/github.com/EtchedPixels/FUZIX/Kernel/fuzix.bin" || true)
FZ_DSK=$(find_first \
  "${V5_IMG_FUZIX_DISK:-}" \
  "$V5_ROOT/images/fuzix/disk.img" \
  "$HOME/nand/github.com/EtchedPixels/FUZIX/Images/multicomp09/disk.img" || true)
FZ_CLEAN_ROOT=$(find_first \
  "${V5_IMG_FUZIX_ROOTFS:-}" \
  "$HOME/nand/github.com/EtchedPixels/FUZIX/Images/multicomp09/filesys.img" || true)
if [ -n "$FZ_BIN" ] && [ -n "$FZ_DSK" ]; then
  d="$STAGE_ROOT/on9-fuzix-multicomp09"
  stage_pak_src on9-fuzix-multicomp09 "$d"
  cp "$FZ_BIN" "$d/fuzix.bin"
  cp "$FZ_DSK" "$d/disk.img"
  # Replace partition 1 (32 MB Fuzix rootfs at sector 2048) with the clean filesys.img when available,
  # so on9-fuzix-multicomp09.pak always boots cleanly with zero fsck errors.
  if [ -n "$FZ_CLEAN_ROOT" ]; then
    dd if="$FZ_CLEAN_ROOT" of="$d/disk.img" bs=512 seek=2048 count=65536 conv=notrunc status=none
  fi
  pack_dir on9-fuzix-multicomp09 "$d"
fi

# 11. nekotos-16k.pak (Centipede 32z on CoCo 1/2 >=16K & CoCo 3)
LOADOS_DECB=$(find_first \
  "$V5_ROOT/build/bonobo24/loados/loados.decb" || true)
if [ -z "$LOADOS_DECB" ] && command -v gcc6809 >/dev/null 2>&1 && command -v lwlink >/dev/null 2>&1; then
  mkdir -p "$STAGE_ROOT/_loados_build"
  ( cd "$STAGE_ROOT/_loados_build" && \
    gcc6809 -std=gnu99 -Os -g -fwhole-program -fomit-frame-pointer \
      -I"$V5_ROOT/firmware/products/bonobo24/loados" \
      -c "$V5_ROOT/firmware/products/bonobo24/loados/loados.c" -o loados.o && \
    lwlink --decb -o loados.decb loados.o --entry=entry \
      --script="$V5_ROOT/firmware/products/bonobo24/loados/loados.script" \
      --map=loados.map >/dev/null )
  LOADOS_DECB="$STAGE_ROOT/_loados_build/loados.decb"
fi
if [ -n "$LOADOS_DECB" ] && command -v lwasm >/dev/null 2>&1 && command -v python3 >/dev/null 2>&1; then
  d="$STAGE_ROOT/nekotos-16k"
  stage_pak_src nekotos-16k "$d"
  mkdir -p "$STAGE_ROOT/_nekotos_rom"
  LOADOS_EXEC=$(python3 - "$LOADOS_DECB" "$STAGE_ROOT/_nekotos_rom/loados_flat.bin" <<'PY'
import sys
src, dst = sys.argv[1], sys.argv[2]
data = open(src, "rb").read()
buf = bytearray([0xFF] * 0x1000)
pos = 0
exec_addr = 0x3000
while pos + 5 <= len(data):
    tag = data[pos]
    length = (data[pos + 1] << 8) | data[pos + 2]
    addr = (data[pos + 3] << 8) | data[pos + 4]
    pos += 5
    if tag == 0x00:
        seg = data[pos:pos + length]
        pos += length
        if addr < 0x3000 or addr + length > 0x4000:
            raise SystemExit(f"loados segment 0x{addr:04X}+0x{length:04X} outside 0x3000..0x3FFF")
        buf[addr - 0x3000:addr - 0x3000 + length] = seg
    elif tag == 0xFF:
        exec_addr = addr
        break
    else:
        raise SystemExit(f"unexpected DECB tag 0x{tag:02X}")
open(dst, "wb").write(buf)
print(f"0x{exec_addr:04X}")
PY
)
  ( cd "$STAGE_ROOT/_nekotos_rom" && \
    lwasm --raw --pragma=newsource,cescapes -I"$STAGE_ROOT/_nekotos_rom" \
      -D"LOADOS_EXEC=$LOADOS_EXEC" \
      -o "$d/loados-cart.rom" "$PAKS_SRC/nekotos-16k/loados_cart.asm" )
  rom_sz=$(wc -c < "$d/loados-cart.rom" | tr -d ' ')
  if [ "$rom_sz" -ne 8192 ]; then
    echo "make-paks.sh: loados-cart.rom is $rom_sz bytes, expected 8192" >&2
    exit 1
  fi
  pack_dir nekotos-16k "$d"
else
  echo "make-paks.sh: skipping nekotos-16k.pak (missing loados.decb / gcc6809 / lwasm)" >&2
fi

rm -rf "$STAGE_ROOT"
echo "Done. Built .pak files in $OUT_DIR:"
ls -lh "$OUT_DIR"/*.pak 2>/dev/null || true
