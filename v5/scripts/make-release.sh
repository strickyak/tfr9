#!/bin/sh
# make-release.sh -- populate build/release/ and create build/tfr9-release.zip (POSIX sh).
#
# Layout:
#   tfr9-release/
#     README.md, jamesbrown-fujinet-guide.md, jamesbrown-manual.pdf, io-map.md,
#     centipede32z-genesis.md, tfr911h-genesis.md, fujinet-hat-genesis.md,
#     centipede32z-tutorial.md, tfr911h-tutorial.md, fujinet-hat-tutorial.md
#     tether.sh          (self-contained POSIX launcher)
#     systest-paks.sh    (self-contained live .pak test runner using bin/paks_test.py)
#     *.pak              (stored-ZIP software packs; unzip any .pak for raw images)
#     scripts/
#       centipede32z-genesis-manual-demo.sh
#       centipede32z-genesis-cold-init-demo.sh
#       tfr911h-genesis-manual-demo.sh
#       tfr911h-genesis-cold-init-demo.sh
#       fujinet-hat-genesis-manual-demo.sh
#       fujinet-hat-genesis-cold-init-demo.sh
#     bin/
#       tfr911h.uf2
#       centipede32z.uf2
#       paks_test.py
#       tether.<plat>.exe (8 cross-platform static binaries)
set -eu

V5=$(cd "$(dirname "$0")/.." && pwd)
. "$V5/scripts/env.sh"

if [ "${1:-}" = "--amd64" ]; then
  TS=$(date +%Y-%m-%d-%H%M-amd64)
  TETHER_BINS="tether.linux-amd64.exe"
else
  TS=$(date +%Y-%m-%d-%H%M)
  TETHER_BINS="
tether.linux-amd64.exe
tether.linux-386.exe
tether.linux-arm-7.exe
tether.linux-arm64.exe
tether.win-amd64.exe
tether.win-386.exe
tether.mac-arm64.exe
tether.mac-amd64.exe
"
fi

REL="$V5_BUILD/release"
ZIP_OUT="$V5_BUILD/tfr9-release-$TS.zip"
PAKS_DIR="$V5_BUILD/paks"
FN_DIR=${FUJINET_FIRMWARE_DIR:-$SHELF/fujinet-firmware}
FN_BUILD_DIR="$FN_DIR/.pio/build/fujinet-coco-devkitc-centipede"
if [ -z "${ESPTOOL_BIN:-}" ]; then
  if [ -x "$SHELF/bin/esptool" ]; then
    ESPTOOL_BIN="$SHELF/bin/esptool"
  elif [ -x "$HOME/.platformio/packages/tool-esptool/esptool" ]; then
    ESPTOOL_BIN="$HOME/.platformio/packages/tool-esptool/esptool"
  else
    ESPTOOL_BIN=$(command -v esptool 2>/dev/null || echo "$HOME/.platformio/packages/tool-esptool/esptool")
  fi
fi
ESPTOOL_LICENSE=${ESPTOOL_LICENSE:-$(dirname "$ESPTOOL_BIN")/LICENSE}

need_file() {
  if [ ! -f "$1" ]; then
    echo "make-release: missing required file: $1 ($2)" >&2
    exit 1
  fi
}

need_file "$V5/systest-paks.sh" "release systest-paks launcher"
need_file "$V5/tests/systests/paks_test.py" "release systest-paks runner"
need_file "$V5/doc/release-README.md" "release README"
need_file "$V5/doc/jamesbrown-fujinet-guide.md" "jamesbrown FujiNet guide"
need_file "$V5/doc/jamesbrown-manual.pdf" "jamesbrown manual PDF"
need_file "$V5/doc/centipede32z-genesis.md" "Centipede 32z genesis guide"
need_file "$V5/doc/tfr911h-genesis.md" "TFR/911H genesis guide"
need_file "$V5/doc/fujinet-hat-genesis.md" "FujiNet Hat genesis guide"
need_file "$V5/doc/centipede32z-tutorial.md" "Centipede 32z user tutorial"
need_file "$V5/doc/tfr911h-tutorial.md" "TFR/911H user tutorial"
need_file "$V5/doc/fujinet-hat-tutorial.md" "FujiNet Hat user tutorial"
need_file "$V5/scripts/centipede32z-genesis-manual-demo.sh" "Centipede 32z manual genesis demo"
need_file "$V5/scripts/centipede32z-genesis-cold-init-demo.sh" "Centipede 32z cold-init genesis demo"
need_file "$V5/scripts/tfr911h-genesis-manual-demo.sh" "TFR/911H manual genesis demo"
need_file "$V5/scripts/tfr911h-genesis-cold-init-demo.sh" "TFR/911H cold-init genesis demo"
need_file "$V5/scripts/fujinet-hat-genesis-manual-demo.sh" "FujiNet Hat manual genesis demo"
need_file "$V5/scripts/fujinet-hat-genesis-cold-init-demo.sh" "FujiNet Hat cold-init genesis demo"
need_file "$V5_BUILD/generated/io-map.md" "run: make gen-ports"
need_file "$V5_BUILD/tfr911h.uf2" "run: make tfr911h"
need_file "$V5_BUILD/centipede32z.uf2" "run: make centipede32z"
for tb in $TETHER_BINS; do
  need_file "$V5_BUILD/$tb" "run: make tethers"
done
need_file "$FN_BUILD_DIR/bootloader.bin" "FujiNet bootloader.bin"
need_file "$FN_BUILD_DIR/partitions.bin" "FujiNet partitions.bin"
need_file "$FN_BUILD_DIR/firmware.bin"   "FujiNet firmware.bin"
need_file "$FN_BUILD_DIR/littlefs.bin"   "FujiNet littlefs.bin"
need_file "$FN_DIR/LICENSE"              "FujiNet GPLv3 LICENSE"
need_file "$ESPTOOL_BIN"                 "esptool Linux x86_64 binary"

pak_count=0
for pf in "$PAKS_DIR"/*.pak; do
  [ -f "$pf" ] || continue
  pak_count=$((pak_count + 1))
done
if [ "$pak_count" -eq 0 ]; then
  echo "make-release: no .pak files found in $PAKS_DIR (run: make paks)" >&2
  exit 1
fi

if ! command -v zip >/dev/null 2>&1; then
  echo "make-release: 'zip' command not found in PATH" >&2
  exit 1
fi

rm -rf "$REL" "$ZIP_OUT" "$V5_BUILD/tfr9-release"
mkdir -p "$REL/bin" "$REL/scripts" "$REL/contrib/fujinet"

# Documentation
cp "$V5/doc/release-README.md" "$REL/README.md"
cp "$V5/doc/jamesbrown-fujinet-guide.md" "$REL/jamesbrown-fujinet-guide.md"
cp "$V5/doc/jamesbrown-manual.pdf" "$REL/jamesbrown-manual.pdf"
cp "$V5/doc/centipede32z-genesis.md" "$REL/centipede32z-genesis.md"
cp "$V5/doc/tfr911h-genesis.md" "$REL/tfr911h-genesis.md"
cp "$V5/doc/fujinet-hat-genesis.md" "$REL/fujinet-hat-genesis.md"
cp "$V5/doc/centipede32z-tutorial.md" "$REL/centipede32z-tutorial.md"
cp "$V5/doc/tfr911h-tutorial.md" "$REL/tfr911h-tutorial.md"
cp "$V5/doc/fujinet-hat-tutorial.md" "$REL/fujinet-hat-tutorial.md"
cp "$V5_BUILD/generated/io-map.md" "$REL/io-map.md"
chmod 0644 "$REL/README.md" "$REL/jamesbrown-fujinet-guide.md" "$REL/jamesbrown-manual.pdf" \
  "$REL/centipede32z-genesis.md" "$REL/tfr911h-genesis.md" "$REL/fujinet-hat-genesis.md" \
  "$REL/centipede32z-tutorial.md" "$REL/tfr911h-tutorial.md" "$REL/fujinet-hat-tutorial.md" \
  "$REL/io-map.md"

# Self-contained top-level launchers and board-genesis demo scripts
cp "$V5/tether.sh" "$REL/tether.sh"
cp "$V5/systest-paks.sh" "$REL/systest-paks.sh"
chmod 0755 "$REL/tether.sh" "$REL/systest-paks.sh"
cp "$V5/tests/systests/paks_test.py" "$REL/bin/paks_test.py"
chmod 0755 "$REL/bin/paks_test.py"
for gs in \
  centipede32z-genesis-manual-demo.sh \
  centipede32z-genesis-cold-init-demo.sh \
  tfr911h-genesis-manual-demo.sh \
  tfr911h-genesis-cold-init-demo.sh \
  fujinet-hat-genesis-manual-demo.sh \
  fujinet-hat-genesis-cold-init-demo.sh
do
  cp "$V5/scripts/$gs" "$REL/scripts/$gs"
  chmod 0755 "$REL/scripts/$gs"
done

# Software packs (*.pak) in the release root so `./tether.sh coco3-basic.pak` works directly
for pf in "$PAKS_DIR"/*.pak; do
  [ -f "$pf" ] || continue
  cp "$pf" "$REL/$(basename "$pf")"
  chmod 0644 "$REL/$(basename "$pf")"
done

# Firmware UF2s + 8 static cross-platform tether binaries in bin/
cp "$V5_BUILD/tfr911h.uf2" "$REL/bin/tfr911h.uf2"
cp "$V5_BUILD/centipede32z.uf2" "$REL/bin/centipede32z.uf2"
chmod 0644 "$REL/bin/tfr911h.uf2" "$REL/bin/centipede32z.uf2"

for tb in $TETHER_BINS; do
  cp "$V5_BUILD/$tb" "$REL/bin/$tb"
  chmod 0755 "$REL/bin/$tb"
done

# Third-party FujiNet ESP32-DevKitC images + esptool (Linux x86_64) + GPL COPYING
cp "$FN_BUILD_DIR/bootloader.bin" "$REL/contrib/fujinet/bootloader.bin"
cp "$FN_BUILD_DIR/partitions.bin" "$REL/contrib/fujinet/partitions.bin"
cp "$FN_BUILD_DIR/firmware.bin"   "$REL/contrib/fujinet/firmware.bin"
cp "$FN_BUILD_DIR/littlefs.bin"   "$REL/contrib/fujinet/littlefs.bin"
cp "$FN_DIR/LICENSE"              "$REL/contrib/fujinet/COPYING"
cp "$ESPTOOL_BIN"                 "$REL/contrib/fujinet/esptool"
chmod 0644 "$REL/contrib/fujinet/"*.bin "$REL/contrib/fujinet/COPYING"
chmod 0755 "$REL/contrib/fujinet/esptool"
if [ -f "$ESPTOOL_LICENSE" ]; then
  cp "$ESPTOOL_LICENSE" "$REL/contrib/fujinet/COPYING.esptool"
  chmod 0644 "$REL/contrib/fujinet/COPYING.esptool"
fi
cat > "$REL/contrib/fujinet/NOTICE.txt" <<'EOF'
This directory contains unmodified third-party binaries for flashing a
FujiNet CoCo ESP32-DevKitC hat (Linux x86_64/amd64):

  - bootloader.bin, partitions.bin, firmware.bin, littlefs.bin
    (littlefs.bin includes FujiNet CoCo CONFIG autorun.dsk)
    Built from fujinet-firmware / fujinet-config / fujinet-lib
    (GNU General Public License v3; see COPYING).
    Source:
      https://github.com/FujiNetWIFI/fujinet-firmware (commit 6779002aa00d23ea182c124b096585a4b7c68e97)
      https://github.com/FujiNetWIFI/fujinet-config   (commit 2cb4ba00c2941b41f0fab6fa310d6d0591a46f7e)
      https://github.com/FujiNetWIFI/fujinet-lib      (commit 52f55b24ac7a160e6a0b3249333251d2f6ca11e4)

  - esptool
    Espressif esptool standalone Linux x86_64 binary (GNU General Public
    License v2 or later; see COPYING.esptool and COPYING).
    Source: https://github.com/espressif/esptool
EOF
chmod 0644 "$REL/contrib/fujinet/NOTICE.txt"

# Create build/tfr9-release-$TS.zip with top-level directory `tfr9-release-$TS/`
ln -s release "$V5_BUILD/tfr9-release-$TS"
(
  cd "$V5_BUILD"
  zip -r -q tfr9-release-$TS.zip tfr9-release-$TS
)
rm -f "$V5_BUILD/tfr9-release-$TS"

echo "staged: $REL"
ls -lh "$ZIP_OUT"
