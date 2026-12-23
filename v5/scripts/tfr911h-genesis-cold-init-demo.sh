#!/bin/sh
# tfr911h-genesis-cold-init-demo.sh -- Chatty demonstration of the
# automated "-just-cold-init-tfr911h" workflow (parallel to centipede32z-genesis-cold-init-demo.sh).
#
# Usage:
#   sh scripts/tfr911h-genesis-cold-init-demo.sh [BOARD_ID] [WIRE] [UF2]
#
# Examples:
#   sh scripts/tfr911h-genesis-cold-init-demo.sh
#   sh scripts/tfr911h-genesis-cold-init-demo.sh yksi /dev/ttyACM0
#   sh scripts/tfr911h-genesis-cold-init-demo.sh yksi /dev/serial/by-id/usb-Raspberry_Pi_Pico_E05B94A584AB7256-if00
#   sh scripts/tfr911h-genesis-cold-init-demo.sh t201 /dev/ttyACM1 build/tfr911h.uf2
#
# Portable POSIX sh (no bashisms).
set -eu

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
  cat <<'EOF'
Usage: sh scripts/tfr911h-genesis-cold-init-demo.sh [BOARD_ID] [WIRE] [UF2]

Demonstrates the automated one-command workflow for a TFR/911H RP2350B board
using -just-cold-init-tfr911h, followed by -just-scan, -just-get-label,
-just-diagnose-rp2350b (48-GPIO + 63x09E socket test), and --id verification.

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

banner() {
  printf '\n========================================================================\n'
  printf '  %s\n' "$1"
  printf '========================================================================\n'
}

say() {
  printf '[genesis-cold-init] %s\n' "$1"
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
banner "TFR/911H GENESIS — AUTOMATED COLD-INIT DEMO"
say "Parallels: doc/tfr911h-genesis.md (Technique One: Automated Cold-Init Demo Script)"
say "Working dir : $V5"
say "Board ID    : $BOARD_ID"
say "Serial wire : $WIRE"
say "Firmware UF2: $UF2"

if [ ! -f "$UF2" ]; then
  echo "ERROR: Firmware file not found: $UF2" >&2
  exit 1
fi
run_cmd ls -lh "$UF2"

# ---------------------------------------------------------------------------
# Steps 0-2: Put board into BOOTSEL mode (prerequisite for cold-init)
# ---------------------------------------------------------------------------
banner "STEPS 0-2: PREPARE RP2350 BOOTSEL MOUNT"
say "-just-cold-init-tfr911h expects the board to already be in BOOTSEL mode"
say "(USB Mass Storage drive /media/\$USER/RP2350/ mounted with INFO_UF2.TXT)."
say "On a fresh unprogrammed TFR/911H board, hold BOOTSEL while pressing/releasing"
say "RESET (or while plugging in USB)."
say ""
say "Checking whether an RP2350 BOOTSEL volume is already mounted..."

MOUNT_DIR=""
if MOUNT_DIR=$(find_bootsel_mount); then
  check_ok "RP2350 BOOTSEL volume is already mounted at: $MOUNT_DIR"
elif [ -e "$WIRE" ]; then
  say "No BOOTSEL mount yet, but $WIRE is present (board already has running firmware)."
  say "Entering BOOTSEL mode automatically via '--just-bootsel --wire $WIRE'..."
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
  say "Please plug in the TFR/911H and put it in BOOTSEL mode now."
  say "Waiting up to 30 seconds for /media/\$USER/RP2350/ to appear..."
  if ! MOUNT_DIR=$(wait_for_bootsel_mount 30); then
    echo "ERROR: Timed out waiting for RP2350 BOOTSEL mount." >&2
    exit 1
  fi
  check_ok "RP2350 BOOTSEL volume mounted at: $MOUNT_DIR"
fi

say "Inspecting the BOOTSEL drive before invoking -just-cold-init-tfr911h..."
run_cmd df -h "$MOUNT_DIR"
run_cmd cat "$MOUNT_DIR/INFO_UF2.TXT"
check_ok "BOOTSEL drive $MOUNT_DIR is ready for cold-init."

# ---------------------------------------------------------------------------
# Steps 3-7 (One Command): -just-cold-init-tfr911h
# ---------------------------------------------------------------------------
banner "STEPS 3-7 (ONE COMMAND): -just-cold-init-tfr911h"
say "Running a single tether command that automates Manual Steps 3 through 7:"
say "  1. Copies $UF2 to $MOUNT_DIR/ and waits for reboot on $WIRE"
say "  2. Writes & verifies label: p=1,b=tfr9,v=911h,mhz=250,id=${BOARD_ID},name=${BOARD_ID}"
say "  3. Reformats the 11 MB LittleFS flash partition"
say "  4. Reboots into Phase 1 TCL>, verifies ping, Label(id), 'ls /', and"
say "     launches the built-in 'on tfr911h run turbo9os for turbo9sim; bye' smoke test"
say "(Note: -wire=$WIRE is mandatory here as a safety guard so tether never guesses a board.)"
run_cmd ./tether.sh -just-cold-init-tfr911h="$BOARD_ID" -wire="$WIRE" -uf2="$UF2"
check_ok "-just-cold-init-tfr911h=$BOARD_ID completed cleanly."

# ---------------------------------------------------------------------------
# Step 8: Post-init verification with -just-scan & -just-get-label
# ---------------------------------------------------------------------------
banner "STEP 8: VERIFY BOARD DISCOVERY (-just-scan & -just-get-label)"
say "Checking that '-just-scan' discovers the freshly initialized board..."
SCAN_OUT=$(run_cmd ./tether.sh -just-scan)
printf '%s\n' "$SCAN_OUT"
case "$SCAN_OUT" in
  *"id=${BOARD_ID}"*)
    check_ok "-just-scan reports board id=${BOARD_ID}."
    ;;
  *)
    echo "ERROR: -just-scan did not list id=${BOARD_ID}." >&2
    exit 1
    ;;
esac

say "Confirming full flash label via '-just-get-label'..."
GOT_LABEL=$(run_cmd ./tether.sh --wire "$WIRE" -just-get-label)
printf '%s\n' "$GOT_LABEL"
case "$GOT_LABEL" in
  *"p=1,b=tfr9,v=911h,mhz=250,id=${BOARD_ID},name=${BOARD_ID}"*)
    check_ok "Flash label matches expected TFR/911H schema."
    ;;
  *)
    echo "ERROR: Unexpected label from -just-get-label: $GOT_LABEL" >&2
    exit 1
    ;;
esac

# ---------------------------------------------------------------------------
# Step 9: Run 48-GPIO RP2350B + 63x09E CPU socket diagnostic
# ---------------------------------------------------------------------------
banner "STEP 9: 48-GPIO RP2350B & 63x09E CPU SOCKET DIAGNOSTIC"
say "Running './tether.sh --wire $WIRE -just-diagnose-rp2350b'..."
say "This cleanly restarts into Phase 1, probes all 48 GPIOs for shorts/bridges,"
say "and verifies the socketed 63x09E/6809E CPU (A0..A15, control lines, \$FFFE->\$FFFF)."
run_cmd ./tether.sh --wire "$WIRE" -just-diagnose-rp2350b
check_ok "-just-diagnose-rp2350b exited 0 (PASS)."

# ---------------------------------------------------------------------------
# Step 10: --id addressing & Phase 1 REPL verification
# ---------------------------------------------------------------------------
banner "STEP 10: --id ADDRESSING & PHASE 1 REPL CHECK"
say "Addressing the board by its new logical ID (--id=$BOARD_ID) and checking"
say "Phase 1 TCL> identity variables..."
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
banner "TFR/911H AUTOMATED COLD-INIT DEMO COMPLETE — ALL CHECKS PASSED!"
say "Summary of verified steps for board '$BOARD_ID' on $WIRE:"
say "  [OK] Steps 0-2: Entered BOOTSEL mode and verified RP2350 USB drive"
say "  [OK] Steps 3-7: One-command -just-cold-init-tfr911h=$BOARD_ID flashed,"
say "                  labeled, reformatted LittleFS, and smoke-tested TCL> + turbo9os"
say "  [OK] Step 8   : Confirmed board discovery (-just-scan) and label readback"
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
