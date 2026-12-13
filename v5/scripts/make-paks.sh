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

# 8c. coco3-nitros9-eou.pak (NitrOS-9 Level 2 Ease of Use 1.0.1 M6809: 68EMU.dsk floppy + 68SDC.VHD hard disk)
EOU_DIR="${V5_IMG_EOU_DIR:-$V5_ROOT/build/eou-101-m6809}"
EOU_ZIP="${V5_IMG_EOU_ZIP:-$SHELF/inputs/eou-101-m6809.zip}"
if { [ ! -f "$EOU_DIR/68EMU.dsk" ] || [ ! -f "$EOU_DIR/68SDC.VHD" ]; } && [ -f "$EOU_ZIP" ]; then
  if command -v unzip >/dev/null 2>&1; then
    mkdir -p "$EOU_DIR"
    unzip -q -o "$EOU_ZIP" -d "$EOU_DIR"
  fi
fi
if [ -f "$EOU_DIR/68EMU.dsk" ] && [ -f "$EOU_DIR/68SDC.VHD" ]; then
  d="$STAGE_ROOT/coco3-nitros9-eou"
  mkdir -p "$d"
  cp "$EOU_DIR/68EMU.dsk" "$d/68EMU.dsk"
  cp "$EOU_DIR/68SDC.VHD" "$d/68SDC.VHD"
  # Activate EOU's emulator RGB / 80-column profile (`BOOTS/env.file.emusoftclock`: MONTYPE=1, DEFTYPE=7)
  # so GShell and /Term use RGB grayscale/colors out of the box instead of Composite (`MONTYPE=0`).
  if command -v os9 >/dev/null 2>&1; then
    if os9 copy "$d/68SDC.VHD,BOOTS/env.file.emusoftclock" "$d/env.file.emusoftclock" >/dev/null 2>&1; then
      os9 copy -r "$d/env.file.emusoftclock" "$d/68SDC.VHD,SYS/env.file"
      os9 attr -q -r -w -pr -npw -ne -npe -ns "$d/68SDC.VHD,SYS/env.file"
      rm -f "$d/env.file.emusoftclock"
    fi
  fi
  # Patch Track 34 REL (`stb >$FFD9` -> `stb >$FFD8`) and recompute REL's OS-9 24-bit CRC so
  # Centipede 32z on a real CoCo 2 stays at 0.895 MHz (harmless on TFR/911H, which runs full speed).
  python3 - "$d/68EMU.dsk" <<'PY'
import sys
p = sys.argv[1]
buf = bytearray(open(p, "rb").read())
for sides in (1, 2):
    trk34_off = (34 * sides) * 18 * 256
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
        break
PY
  cat > "$d/manifest.txt" <<'EOF'
name = coco3-nitros9-eou
version = v5
description = NitrOS-9 Level 2 Ease of Use (EOU 1.0.1, M6809) for CoCo 3 (auto-types DOS)
boards = tfr911h, centipede32z
coco3_display = true
rw = 68EMU.dsk, 68SDC.VHD
EOF
  cat > "$d/run.tcl" <<'EOF'
if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
if {[string compare $host coco3] != 0 && [string compare $ram_opt ""] == 0} {
  set ram_opt " with ram = 512k"
}
eval "on $host run rsbasic for coco3 with e1 with emudsk with info with rtc$ram_opt"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/68EMU.dsk "$pak_dir/68EMU.dsk"]
set Config(vhd0)   [which-file /pak/rw/68SDC.VHD "$pak_dir/68SDC.VHD"]
set Config(vhd1)   ""
autotype -delay 2500 "DOS\r"
bye
EOF
  pack_dir coco3-nitros9-eou "$d"
else
  echo "make-paks.sh: skipping coco3-nitros9-eou.pak ($EOU_ZIP and $EOU_DIR/{68EMU.dsk,68SDC.VHD} not found)" >&2
fi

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
