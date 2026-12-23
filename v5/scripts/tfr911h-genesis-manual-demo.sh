#!/bin/sh
# tfr911h-genesis-manual-demo.sh -- Chatty step-by-step demonstration of
# TFR/911H manual board initialization (parallel to centipede32z-genesis-manual-demo.sh).
#
# Usage:
#   sh scripts/tfr911h-genesis-manual-demo.sh [BOARD_ID] [WIRE] [UF2]
#
# Examples:
#   sh scripts/tfr911h-genesis-manual-demo.sh
#   sh scripts/tfr911h-genesis-manual-demo.sh yksi /dev/ttyACM0
#   sh scripts/tfr911h-genesis-manual-demo.sh yksi /dev/serial/by-id/usb-Raspberry_Pi_Pico_E05B94A584AB7256-if00
#   sh scripts/tfr911h-genesis-manual-demo.sh t201 /dev/ttyACM1 build/tfr911h.uf2
#
# Portable POSIX sh (no bashisms).
set -eu

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
  cat <<'EOF'
Usage: sh scripts/tfr911h-genesis-manual-demo.sh [BOARD_ID] [WIRE] [UF2]

Runs every manual initialization step for a TFR/911H RP2350B board, narrating
each step, echoing the exact commands executed, and verifying the result after
every step.

Defaults:
  BOARD_ID  t201
  WIRE      /dev/ttyACM0  (or a persistent /dev/serial/by-id/usb-... path)
  UF2       bin/tfr911h.uf2 if present, else build/tfr911h.uf2
EOF
  exit 0
fi

V5=$(cd "$(dirname "$0")/.." && pwd)
cd "$V5"

BOARD_ID=${1:-t201}
WIRE=${2:-/dev/ttyACM0}
UF2=${3:-}

if [ -z "$UF2" ]; then
  if [ -f "$V5/bin/tfr911h.uf2" ]; then
    UF2="bin/tfr911h.uf2"
  elif [ -f "$V5/build/tfr911h.uf2" ]; then
    UF2="build/tfr911h.uf2"
  else
    echo "ERROR: Could not find bin/tfr911h.uf2 or build/tfr911h.uf2." >&2
    echo "       Build firmware first with: make tfr911h" >&2
    exit 1
  fi
fi

LABEL="p=1,b=tfr9,v=911h,mhz=250,id=${BOARD_ID},name=${BOARD_ID}"

banner() {
  printf '\n========================================================================\n'
  printf '  %s\n' "$1"
  printf '========================================================================\n'
}

say() {
  printf '[genesis-manual] %s\n' "$1"
}

check_ok() {
  printf '[CHECK OK] %s\n' "$1"
}

run_cmd() {
  printf '  + ' >&2
  for tok in "$@"; do
    printf '%s ' "$tok" >&2
  done
  printf '\n' >&2
  "$@"
}

find_bootsel_mount() {
  u=${USER:-}
  for pat in \
    "/media/${u}/RP2350" \
    "/run/media/${u}/RP2350" \
    /media/*/RP2350 \
    /run/media/*/RP2350 \
    "/media/${u}/RP"* \
    "/run/media/${u}/RP"*
  do
    if [ -f "$pat/INFO_UF2.TXT" ]; then
      printf '%s\n' "$pat"
      return 0
    fi
  done
  return 1
}

wait_for_bootsel_mount() {
  timeout_s=$1
  elapsed=0
  while [ "$elapsed" -lt "$timeout_s" ]; do
    if m=$(find_bootsel_mount); then
      printf '%s\n' "$m"
      return 0
    fi
    sleep 1
    elapsed=$((elapsed + 1))
  done
  return 1
}

# ---------------------------------------------------------------------------
# Preflight summary
# ---------------------------------------------------------------------------
banner "TFR/911H GENESIS — MANUAL INITIALIZATION DEMO"
say "Parallels: doc/tfr911h-genesis.md (Technique Two: Manual-Steps Demo Script)"
say "Working dir : $V5"
say "Board ID    : $BOARD_ID"
say "Flash label : $LABEL"
say "Serial wire : $WIRE"
say "Firmware UF2: $UF2"

if [ ! -f "$UF2" ]; then
  echo "ERROR: Firmware file not found: $UF2" >&2
  exit 1
fi
if [ ! -x "$V5/tether.sh" ] && [ ! -f "$V5/tether.sh" ]; then
  echo "ERROR: tether.sh not found in $V5" >&2
  exit 1
fi
run_cmd ls -lh "$UF2"

# ---------------------------------------------------------------------------
# Steps 0, 1, 2: Enter BOOTSEL mode & verify RP2350 mount
# ---------------------------------------------------------------------------
banner "STEPS 0-2: ENTER BOOTSEL MODE & VERIFY RP2350 USB DRIVE"
say "On a brand-new unprogrammed TFR/911H board, you would:"
say "  1. Plug in USB to the RP2350B board."
say "  2. Hold the BOOTSEL button while pressing & releasing RESET (or while plugging in USB)."
say "  3. Wait for /media/\$USER/RP2350/ to mount."
say ""
say "Checking whether an RP2350 BOOTSEL volume is already mounted..."

MOUNT_DIR=""
if MOUNT_DIR=$(find_bootsel_mount); then
  check_ok "RP2350 BOOTSEL volume is already mounted at: $MOUNT_DIR"
elif [ -e "$WIRE" ]; then
  say "No BOOTSEL mount yet, but $WIRE is present (board already has running firmware)."
  say "Putting the board into BOOTSEL mode via software (--just-bootsel)..."
  run_cmd ./tether.sh --just-bootsel --wire "$WIRE"
  say "Waiting up to 15 seconds for the RP2350 USB drive to mount..."
  if ! MOUNT_DIR=$(wait_for_bootsel_mount 15); then
    echo "ERROR: RP2350 BOOTSEL mount did not appear within 15 s." >&2
    echo "       Try entering BOOTSEL manually with the BOOTSEL+RESET buttons." >&2
    exit 1
  fi
  check_ok "RP2350 BOOTSEL volume mounted at: $MOUNT_DIR"
else
  say "Neither an RP2350 BOOTSEL mount nor $WIRE was found yet."
  say "Please plug in the TFR/911H and put it in BOOTSEL mode now"
  say "(hold BOOTSEL while pressing/releasing RESET)."
  say "Waiting up to 30 seconds for /media/\$USER/RP2350/ to appear..."
  if ! MOUNT_DIR=$(wait_for_bootsel_mount 30); then
    echo "ERROR: Timed out waiting for RP2350 BOOTSEL mount." >&2
    exit 1
  fi
  check_ok "RP2350 BOOTSEL volume mounted at: $MOUNT_DIR"
fi

say "Checking mount details with 'df -h' and reading INFO_UF2.TXT..."
run_cmd df -h "$MOUNT_DIR"
run_cmd cat "$MOUNT_DIR/INFO_UF2.TXT"
check_ok "Confirmed RP2350 BOOTSEL bootloader drive with INFO_UF2.TXT."

# ---------------------------------------------------------------------------
# Step 3: Flash the UF2 firmware
# ---------------------------------------------------------------------------
banner "STEP 3: FLASH TFR/911H FIRMWARE (UF2 COPY)"
say "Copying $UF2 into $MOUNT_DIR/ — this takes a few seconds."
run_cmd cp "$UF2" "$MOUNT_DIR/"
run_cmd sync
check_ok "UF2 copy completed."

# ---------------------------------------------------------------------------
# Steps 4 & 5: Wait for RP2350 unmount & serial device /dev/ttyACM*
# ---------------------------------------------------------------------------
banner "STEPS 4-5: WAIT FOR REBOOT & CONFIRM SERIAL DEVICE"
say "Step 4: Waiting for $MOUNT_DIR/ to unmount automatically as RP2350B reboots..."
elapsed=0
while [ -f "$MOUNT_DIR/INFO_UF2.TXT" ] && [ "$elapsed" -lt 15 ]; do
  sleep 1
  elapsed=$((elapsed + 1))
done
if [ -f "$MOUNT_DIR/INFO_UF2.TXT" ]; then
  echo "ERROR: $MOUNT_DIR/ did not unmount within 15 s after flashing." >&2
  exit 1
fi
check_ok "BOOTSEL mount $MOUNT_DIR disappeared (board rebooted into new firmware)."

say "Step 5: Waiting for USB serial device $WIRE to enumerate..."
elapsed=0
while [ ! -e "$WIRE" ] && [ "$elapsed" -lt 15 ]; do
  sleep 1
  elapsed=$((elapsed + 1))
done
if [ ! -e "$WIRE" ]; then
  echo "ERROR: Serial device $WIRE did not appear within 15 s." >&2
  ls -l /dev/ttyACM* /dev/serial/by-id/* 2>/dev/null || true
  exit 1
fi
run_cmd ls -l "$WIRE"
say "Pausing 2 seconds so the RP2350B finishes startup and enters Phase 1 TCL>..."
sleep 2
check_ok "Serial device $WIRE is up and ready."

# ---------------------------------------------------------------------------
# Step 6: Write the board's unique flash label & read it back
# ---------------------------------------------------------------------------
banner "STEP 6: WRITE UNIQUE FLASH LABEL & VERIFY READBACK"
say "Writing the permanent flash label to $WIRE:"
say "  $LABEL"
run_cmd ./tether.sh --wire "$WIRE" -just-set-label "$LABEL"

say "Reading the label back with -just-get-label to confirm it persisted in flash..."
GOT_LABEL=$(run_cmd ./tether.sh --wire "$WIRE" -just-get-label)
printf '%s\n' "$GOT_LABEL"
case "$GOT_LABEL" in
  *"id=${BOARD_ID}"*"name=${BOARD_ID}"*)
    check_ok "Flash label readback matches id=${BOARD_ID},name=${BOARD_ID}."
    ;;
  *)
    echo "ERROR: Expected label containing id=${BOARD_ID},name=${BOARD_ID}, got: $GOT_LABEL" >&2
    exit 1
    ;;
esac

# ---------------------------------------------------------------------------
# Step 7: Reformat LittleFS & verify empty root filesystem
# ---------------------------------------------------------------------------
banner "STEP 7: FORMAT ON-BOARD 11 MB LITTLEFS FILESYSTEM"
say "Formatting the RP2350B LittleFS flash partition on $WIRE..."
run_cmd ./tether.sh --wire "$WIRE" -just-reformat

say "Verifying LittleFS is mounted and readable via TCL> 'ls /'..."
run_cmd ./tether.sh --wire "$WIRE" -just-inject 'ls /'
check_ok "LittleFS formatted and mounted cleanly."

# ---------------------------------------------------------------------------
# Step 8: Verify board discovery with -just-scan
# ---------------------------------------------------------------------------
banner "STEP 8: VERIFY USB BOARD DISCOVERY (-just-scan)"
say "Scanning all attached tfr9/v5 boards with './tether.sh -just-scan'..."
SCAN_OUT=$(run_cmd ./tether.sh -just-scan)
printf '%s\n' "$SCAN_OUT"
case "$SCAN_OUT" in
  *"id=${BOARD_ID}"*)
    check_ok "-just-scan discovered board id=${BOARD_ID}."
    ;;
  *)
    echo "ERROR: -just-scan did not list id=${BOARD_ID}." >&2
    exit 1
    ;;
esac

# ---------------------------------------------------------------------------
# Step 9: Run 48-GPIO RP2350B + 63x09E CPU socket diagnostic
# ---------------------------------------------------------------------------
banner "STEP 9: 48-GPIO RP2350B & 63x09E CPU SOCKET DIAGNOSTIC"
say "Running './tether.sh --wire $WIRE -just-diagnose-rp2350b'..."
say "This checks all 48 GPIOs for opens, shorts/bridges, and runs the clocked"
say "63x09E/6809E socket verification (A0..A15, LIC/AVMA/BS/RW, \$FFFE->\$FFFF)."
run_cmd ./tether.sh --wire "$WIRE" -just-diagnose-rp2350b
check_ok "-just-diagnose-rp2350b exited 0 (PASS)."

# ---------------------------------------------------------------------------
# Step 10 (Verification): --id addressing & Phase 1 REPL check
# ---------------------------------------------------------------------------
banner "STEP 10: --id ADDRESSING & PHASE 1 REPL CHECK"
say "Querying the board by --id=$BOARD_ID (confirming label-based addressing works)"
say "and verifying board identity variables in Phase 1 TCL>..."
INFO_OUT=$(run_cmd ./tether.sh --id="$BOARD_ID" -just-inject 'echo $board $default_host $Label(id)')
printf '%s\n' "$INFO_OUT"
case "$INFO_OUT" in
  *"tfr911h"*"${BOARD_ID}"*)
    check_ok "Board responded via --id=$BOARD_ID as tfr911h (Label(id)=$BOARD_ID)."
    ;;
  *)
    echo "ERROR: Unexpected Phase 1 TCL> identity output: $INFO_OUT" >&2
    exit 1
    ;;
esac

# ---------------------------------------------------------------------------
# Final summary
# ---------------------------------------------------------------------------
banner "TFR/911H MANUAL INITIALIZATION DEMO COMPLETE — ALL CHECKS PASSED!"
say "Summary of verified steps for board '$BOARD_ID' on $WIRE:"
say "  [OK] Steps 1-2: Entered BOOTSEL mode and verified RP2350 USB drive"
say "  [OK] Steps 3-5: Flashed $UF2, rebooted, confirmed $WIRE"
say "  [OK] Step 6   : Wrote & read back flash label ($LABEL)"
say "  [OK] Step 7   : Reformatted 11 MB LittleFS & verified 'ls /'"
say "  [OK] Step 8   : Confirmed board discovery with -just-scan"
say "  [OK] Step 9   : Passed 48-GPIO + 63x09E socket -just-diagnose-rp2350b"
say "  [OK] Step 10  : Verified --id=$BOARD_ID addressing & Phase 1 TCL> identity"
say ""
PAK_PREFIX=""
if [ -d "$V5/build/paks" ] && [ ! -f "$V5/coco3-basic.pak" ]; then
  PAK_PREFIX="build/paks/"
fi
say "Next (optional live smoke tests on TFR/911H):"
say "  ./tether.sh --id=$BOARD_ID ${PAK_PREFIX}coco3-basic.pak"
say "  ./tether.sh --id=$BOARD_ID ${PAK_PREFIX}foggy-jamesbrown.pak"
