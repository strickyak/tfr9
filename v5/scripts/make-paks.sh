#!/bin/sh
# Build stored-ZIP (zip -0) .pak bundles into build/paks/ for all available v5 configurations.
# Usage: sh scripts/make-paks.sh [OUT_DIR]
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V5_ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
V5="$V5_ROOT"
. "$V5_ROOT/scripts/env.sh"
OUT_DIR=${1:-"$V5_ROOT/build/paks"}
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

# 1. turbo9os.pak (TFR/911H)
d="$STAGE_ROOT/turbo9os"
mkdir -p "$d"
cat > "$d/manifest.txt" <<'EOF'
name = turbo9os
version = v5
description = Turbo9OS on TFR/911H (built-in ROM)
boards = tfr911h
EOF
cat > "$d/run.tcl" <<'EOF'
on tfr911h run turbo9os for turbo9sim
bye
EOF
pack_dir turbo9os "$d"

# 2. turbolab.pak (TFR/911H, forwards argv as WITH clauses)
d="$STAGE_ROOT/turbolab"
mkdir -p "$d"
cat > "$d/manifest.txt" <<'EOF'
name = turbolab
version = v5
description = TurboLab interactive 6309 workbench (pass WITH clauses in argv)
boards = tfr911h
EOF
cat > "$d/run.tcl" <<'EOF'
if {$argc > 0} {
  eval [concat [list on tfr911h run turbolab] $argv]
} else {
  on tfr911h run turbolab
}
bye
EOF
pack_dir turbolab "$d"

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
  mkdir -p "$d"
  cp "$FLAT_IMG" "$d/flat65280.img"
  cp "$FLAT_DSK" "$d/flat0.dsk"
  cat > "$d/manifest.txt" <<'EOF'
name = flat65280-nitros9-l1
version = v5
description = NitrOS-9 Level 1 (flat65280) for TFR/911H and Centipede 32z
boards = tfr911h, centipede32z
os9_level = 1
rw = flat0.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
}
on $host run nitros9l1 for flat65280
set Config(flat_img) "$pak_dir/flat65280.img"
set Config(drive0)   [which-file /pak/rw/flat0.dsk "$pak_dir/flat0.dsk"]
set Config(drive1)   ""
bye
EOF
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
  mkdir -p "$d"
  cp "$DEEP_IMG" "$d/deep65280.img"
  cp "$DEEP_DSK" "$d/deep0.dsk"
  cat > "$d/manifest.txt" <<'EOF'
name = deep65280-nitros9-l2
version = v5
description = NitrOS-9 Level 2 (deep65280) for TFR/911H and Centipede 32z
boards = tfr911h, centipede32z
os9_level = 2
rw = deep0.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
eval "on $host run nitros9l2 for deep65280$ram_opt"
set Config(flat_img) "$pak_dir/deep65280.img"
set Config(drive0)   [which-file /pak/rw/deep0.dsk "$pak_dir/deep0.dsk"]
set Config(drive1)   ""
bye
EOF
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
  mkdir -p "$d"
  [ -n "$JB_TFR" ] && cp "$JB_TFR" "$d/tfr911-jamesbrown.dsk"
  [ -n "$JB_32Z" ] && cp "$JB_32Z" "$d/centipede32z-jamesbrown.dsk"
  cat > "$d/manifest.txt" <<'EOF'
name = jamesbrown
version = v5
description = NitrOS-9 Level 2 + FujiNet + Basic09 (JamesBrown)
boards = tfr911h, centipede32z
pass_ctrl_c = true
os9_level = 2
rw = tfr911-jamesbrown.dsk, centipede32z-jamesbrown.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
if {[string compare $board tfr911h] == 0} {
  eval "on tfr911h run nitros9l2 for jamesbrown$ram_opt"
  set Config(drive0) [which-file /pak/rw/tfr911-jamesbrown.dsk "$pak_dir/tfr911-jamesbrown.dsk"]
} else {
  set host coco2
  foreach arg $argv {
    if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  }
  eval "on $host run nitros9l2 for jamesbrown$ram_opt"
  set Config(drive0) [which-file /pak/rw/centipede32z-jamesbrown.dsk "$pak_dir/centipede32z-jamesbrown.dsk"]
}
set Config(flat_img) ""
set Config(drive1)   ""
bye
EOF
  pack_dir jamesbrown "$d"

  # 5b. foggy-jamesbrown.pak (universal: JamesBrown over USB foggynet, no ESP32 hardware required)
  d="$STAGE_ROOT/foggy-jamesbrown"
  mkdir -p "$d"
  if [ -n "$JB_TFR" ]; then cp "$JB_TFR" "$d/tfr911-jamesbrown.dsk"; fi
  if [ -n "$JB_32Z" ]; then cp "$JB_32Z" "$d/centipede32z-jamesbrown.dsk"; fi
  cat > "$d/manifest.txt" <<'EOF'
name = foggy-jamesbrown
version = v5
description = NitrOS-9 Level 2 + FoggyNet (USB simulated FujiNet) + Basic09
boards = tfr911h, centipede32z
pass_ctrl_c = true
os9_level = 2
foggynet = true
rw = tfr911-jamesbrown.dsk, centipede32z-jamesbrown.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
if {[string compare $board tfr911h] == 0} {
  eval "on tfr911h run nitros9l2 for jamesbrown with becker over usb$ram_opt"
  set Config(drive0) [which-file /pak/rw/tfr911-jamesbrown.dsk "$pak_dir/tfr911-jamesbrown.dsk"]
} else {
  set host coco2
  foreach arg $argv {
    if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  }
  eval "on $host run nitros9l2 for jamesbrown with becker over usb$ram_opt"
  set Config(drive0) [which-file /pak/rw/centipede32z-jamesbrown.dsk "$pak_dir/centipede32z-jamesbrown.dsk"]
}
set Config(flat_img) ""
set Config(drive1)   ""
bye
EOF
  pack_dir foggy-jamesbrown "$d"
fi

# 6. coco2-basic.pak (universal: TFR/911H + Centipede 32z)
C2_DSK=$(find_first \
  "$V5_ROOT/build/coco2_basic.dsk" \
  "$V5_ROOT/images/coco2_basic.dsk" || true)
if [ -n "$C2_DSK" ]; then
  d="$STAGE_ROOT/coco2-basic"
  mkdir -p "$d"
  cp "$C2_DSK" "$d/coco2_basic.dsk"
  cat > "$d/manifest.txt" <<'EOF'
name = coco2-basic
version = v5
description = Color BASIC / Extended BASIC / Disk BASIC 1.1 (CoCo 2)
boards = tfr911h, centipede32z
rw = coco2_basic.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
on $host run rsbasic for coco2 with e1 with info with rtc
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/coco2_basic.dsk "$pak_dir/coco2_basic.dsk"]
bye
EOF
  pack_dir coco2-basic "$d"
fi

# 7. coco3-basic.pak (universal: TFR/911H + Centipede 32z)
C3_DSK=$(find_first \
  "$V5_ROOT/build/coco3_basic.dsk" \
  "$V5_ROOT/images/coco3_basic.dsk" || true)
if [ -n "$C3_DSK" ]; then
  d="$STAGE_ROOT/coco3-basic"
  mkdir -p "$d"
  cp "$C3_DSK" "$d/coco3_basic.dsk"
  cat > "$d/manifest.txt" <<'EOF'
name = coco3-basic
version = v5
description = CoCo 3 Super Extended Color BASIC 2.1 (TFR/911H & Centipede 32z)
boards = tfr911h, centipede32z
coco3_display = true
rw = coco3_basic.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
eval "on $host run rsbasic for coco3 with e1 with info with rtc$ram_opt"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/coco3_basic.dsk "$pak_dir/coco3_basic.dsk"]
bye
EOF
  pack_dir coco3-basic "$d"
fi

# 8. coco2-nitros9-l1.pak (universal: TFR/911H + Centipede 32z floppy boot with autotype DOS)
L1_COCO=$(find_first \
  "${V5_IMG_COCO2_L1_FLOPPY:-}" \
  "${V5_DSK_COCO2_L1:-}" \
  "$V5_ROOT/images/l1_coco.dsk" \
  "$SHELF/nitros9/recipes/coco/floppy/l1_coco.dsk" \
  "$V5_ROOT/build/demo-pc/coco2_nitros9_l1/f0" \
  "$V5_ROOT/build/demo-pc/centipede32z-coco2-nitros9-l1/f0" || true)
if [ -n "$L1_COCO" ]; then
  d="$STAGE_ROOT/coco2-nitros9-l1"
  mkdir -p "$d"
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
  cat > "$d/manifest.txt" <<'EOF'
name = coco2-nitros9-l1
version = v5
description = NitrOS-9 Level 1 via Disk BASIC 1.1 floppy boot (auto-types DOS)
boards = tfr911h, centipede32z
rw = l1_coco.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
on $host run rsbasic for coco2 with e1 with info with rtc
set Config(ram_64k) 1
set Config(rom_disk11) 1
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/l1_coco.dsk "$pak_dir/l1_coco.dsk"]
autotype -delay 2500 "DOS\r"
bye
EOF
  pack_dir coco2-nitros9-l1 "$d"
fi

# 8b. coco3-nitros9-l2.pak (universal: TFR/911H + Centipede 32z CoCo 3 floppy boot with autotype DOS)
L2_COCO3=$(find_first \
  "${V5_IMG_COCO3_L2_FLOPPY:-}" \
  "${V5_DSK_COCO3_L2:-}" \
  "$V5_ROOT/build/l2_coco3.dsk" \
  "$V5_ROOT/images/l2_coco3.dsk" || true)
if [ -z "$L2_COCO3" ] && [ -d "$SHELF/nitros9/recipes/coco3/floppy" ]; then
  sh "$V5_ROOT/scripts/make-coco3-l2-dsk.sh" "$V5_ROOT/build/l2_coco3.dsk"
  L2_COCO3="$V5_ROOT/build/l2_coco3.dsk"
fi
if [ -n "$L2_COCO3" ]; then
  d="$STAGE_ROOT/coco3-nitros9-l2"
  mkdir -p "$d"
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
  cat > "$d/manifest.txt" <<'EOF'
name = coco3-nitros9-l2
version = v5
description = NitrOS-9 Level 2 (CoCo 3) via Super Extended BASIC 2.1 floppy boot (auto-types DOS)
boards = tfr911h, centipede32z
coco3_display = true
rw = l2_coco3.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
eval "on $host run rsbasic for coco3 with e1 with info with rtc$ram_opt"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/l2_coco3.dsk "$pak_dir/l2_coco3.dsk"]
autotype -delay 2500 "DOS\r"
bye
EOF
  pack_dir coco3-nitros9-l2 "$d"
fi

# Helper: build a CoCo 3 NitrOS-9 Level 2 Ease of Use (EOU 1.0.1) .pak (M6809 or H6309 edition)
build_eou_pak() {
  eou_pak_name=$1
  eou_cpu_label=$2
  eou_boards=$3
  eou_dir=$4
  eou_zip=$5
  eou_dsk_stem=$6
  eou_vhd_stem=$7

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
  mkdir -p "$d"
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
  # 2) Replace the 102-byte `clock2_soft` module at the end of `OS9Boot` in-place with a 102-byte
  #    6809/6309 `Clock2` driver reading our e1 RtcPort at $FF72-$FF79 (fed live by tether T_WALLTIME).
  python3 - "$d/$eou_dsk_file" <<'PY'
import sys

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
bt_end = bt_lsn * 256 + bt_sz
c2_off = bt_end - 0x66
if c2_off >= 0xC00 and bt_end <= len(buf) and buf[c2_off:c2_off+4] == b"\x87\xcd\x00\x66" and buf[c2_off+0x0D:c2_off+0x13] == b"Clock\xb2":
    c2 = bytearray(0x66)
    hdr8 = [0x87, 0xCD, 0x00, 0x66, 0x00, 0x0D, 0x21, 0x80]
    par = 0xFF
    for b in hdr8:
        par ^= b
    body = bytes(hdr8 + [par, 0x00, 0x14, 0x00, 0x00]) + b"Clock\xb2\x02" + bytes([
        0x20, 0x06, 0x12,              # Init:    BRA GetTime ; NOP
        0x20, 0x03, 0x12,              # GetTime: BRA GetTime ; NOP
        0x20, 0x00,                    # SetTime: BRA GetTime
        0x8E, 0xFF, 0x72,              # GetTime: LDX #$FF72 (e1 RtcPort)
        0xEC, 0x84,                    #          LDD ,X     (CC, YY)
        0x80, 0x14,                    #          SUBA #20
        0x2B, 0x05,                    #          BMI yr1
        0xCB, 0x64, 0x4A, 0x2A, 0xFB,  # yr0:     ADDB #100 ; DECA ; BPL yr0
        0xD7, 0x28,                    # yr1:     STB <D.Year
        0xEC, 0x02, 0xDD, 0x29,        #          LDD 2,X ; STD <D.Month
        0xEC, 0x04, 0x97, 0x34,        #          LDD 4,X ; STA <D.Daywk
        0xD7, 0x2B,                    #          STB <D.Hour
        0xEC, 0x06, 0xDD, 0x2C,        #          LDD 6,X ; STD <D.Min
        0x86, 0x3C, 0x97, 0x2E,        #          LDA #60 ; STA <D.Tick
        0x39,                          #          RTS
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

  cat > "$d/manifest.txt" <<EOF
name = $eou_pak_name
version = v5
description = NitrOS-9 Level 2 Ease of Use (EOU 1.0.1, $eou_cpu_label) for CoCo 3 (auto-types DOS)
boards = $eou_boards
coco3_display = true
rw = $eou_dsk_file, $eou_vhd_file
EOF
  cat > "$d/run.tcl" <<EOF
if {[string compare \$board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set ram_opt ""
foreach arg \$argv {
  if {[string compare \$arg coco3] == 0 || [string compare \$arg coco2] == 0} { set host \$arg }
  if {[string compare \$arg 128k] == 0 || [string compare \$arg 256k] == 0 || [string compare \$arg 512k] == 0 || [string compare \$arg 2m] == 0} { set ram_opt " with ram = \$arg" }
}
if {[string compare \$host coco3] != 0 && [string compare \$ram_opt ""] == 0} {
  set ram_opt " with ram = 512k"
}
eval "on \$host run rsbasic for coco3 with e1 with emudsk with info with rtc\$ram_opt"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/$eou_dsk_file "\$pak_dir/$eou_dsk_file"]
set Config(vhd0)   [which-file /pak/rw/$eou_vhd_file "\$pak_dir/$eou_vhd_file"]
set Config(vhd1)   ""
autotype -delay 2500 "DOS\r"
bye
EOF
  pack_dir "$eou_pak_name" "$d"
}

# 8c. coco3-nitros9-eou.pak (NitrOS-9 Level 2 Ease of Use 1.0.1 M6809: 68EMU.dsk floppy + 68SDC.VHD hard disk)
build_eou_pak \
  coco3-nitros9-eou \
  M6809 \
  "tfr911h, centipede32z" \
  "${V5_IMG_EOU_DIR:-$V5_ROOT/build/eou-101-m6809}" \
  "${V5_IMG_EOU_ZIP:-$SHELF/inputs/eou-101-m6809.zip}" \
  68EMU \
  68SDC

# 8d. h6309-coco3-nitros9-eou.pak (NitrOS-9 Level 2 Ease of Use 1.0.1 H6309 native mode: 63EMU.DSK + 63SDC.VHD)
build_eou_pak \
  h6309-coco3-nitros9-eou \
  H6309 \
  "tfr911h, centipede32z" \
  "${V5_IMG_EOU63_DIR:-$V5_ROOT/build/eou-101-h6309}" \
  "${V5_IMG_EOU63_ZIP:-$SHELF/inputs/eou-101-h6309.zip}" \
  63EMU \
  63SDC

# 9. gep9-hatvan.pak (TFR/911H)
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
  d="$STAGE_ROOT/gep9-hatvan"
  mkdir -p "$d"
  cp "$HV_KERN" "$d/kernel_6809.decb"
  cp "$HV_RBF"  "$d/rbf_6809.decb"
  cp "$HV_PROC" "$d/procfs_6809.decb"
  cp "$HV_DSK"  "$d/hatvan0.dsk"
  cat > "$d/manifest.txt" <<'EOF'
name = gep9-hatvan
version = v5
description = Hatvan OS on TFR/911H (gep9 engine)
boards = tfr911h
pass_ctrl_c = true
rw = hatvan0.dsk
EOF
  cat > "$d/run.tcl" <<'EOF'
on tfr911h run hatvan for gep9
set Config(flat_img) "$pak_dir/kernel_6809.decb"
set Config(task1)    "$pak_dir/rbf_6809.decb"
set Config(task2)    "$pak_dir/procfs_6809.decb"
set Config(drive0)   [which-file /pak/rw/hatvan0.dsk "$pak_dir/hatvan0.dsk"]
set Config(drive1)   ""
bye
EOF
  pack_dir gep9-hatvan "$d"
else
  echo "make-paks.sh: skipping gep9-hatvan.pak ($HV_BUILD_DIR not found or missing kernel_6809.decb / rbf_6809.decb / procfs_6809.decb / disk0.dsk)" >&2
fi

# 10. fuzix-multicomp09.pak (TFR/911H)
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
  d="$STAGE_ROOT/fuzix-multicomp09"
  mkdir -p "$d"
  cp "$FZ_BIN" "$d/fuzix.bin"
  cp "$FZ_DSK" "$d/disk.img"
  # Replace partition 1 (32 MB Fuzix rootfs at sector 2048) with the clean filesys.img when available,
  # so fuzix-multicomp09.pak always boots cleanly with zero fsck errors.
  if [ -n "$FZ_CLEAN_ROOT" ]; then
    dd if="$FZ_CLEAN_ROOT" of="$d/disk.img" bs=512 seek=2048 count=65536 conv=notrunc status=none
  fi
  cat > "$d/manifest.txt" <<'EOF'
name = fuzix-multicomp09
version = v5
description = FUZIX 6809 (multicomp09) on TFR/911H
boards = tfr911h
pass_ctrl_c = true
rw = disk.img
EOF
  cat > "$d/run.tcl" <<'EOF'
on tfr911h run fuzix for multicomp09
set Config(flat_img) "$pak_dir/fuzix.bin"
set Config(drive0)   [which-file /pak/rw/disk.img "$pak_dir/disk.img"]
set Config(drive1)   ""
set Config(drive2)   ""
set Config(drive3)   ""
bye
EOF
  pack_dir fuzix-multicomp09 "$d"
fi

rm -rf "$STAGE_ROOT"
echo "Done. Built .pak files in $OUT_DIR:"
ls -lh "$OUT_DIR"/*.pak 2>/dev/null || true
