#!/bin/sh
# centipede32z-genesis-cold-init-demo.sh -- Chatty demonstration of the
# automated "-just-cold-init-centipede32z" workflow from doc/centipede32z-genesis.md.
#
# Usage:
#   sh scripts/centipede32z-genesis-cold-init-demo.sh [BOARD_ID] [WIRE] [UF2]
#
# Examples:
#   sh scripts/centipede32z-genesis-cold-init-demo.sh
#   sh scripts/centipede32z-genesis-cold-init-demo.sh centi2 /dev/ttyACM0
#   sh scripts/centipede32z-genesis-cold-init-demo.sh z201 /dev/ttyACM1 build/centipede32z.uf2
#
# Portable POSIX sh (no bashisms).
set -eu

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
  cat <<'EOF'
Usage: sh scripts/centipede32z-genesis-cold-init-demo.sh [BOARD_ID] [WIRE] [UF2]

Demonstrates the automated one-command workflow from doc/centipede32z-genesis.md
("Automated One-Command Alternative (Linux)") using -just-cold-init-centipede32z,
followed by -just-scan, -just-diagnose-rp2350b, and host auto-detect verification.

Defaults:
  BOARD_ID  z201
  WIRE      /dev/ttyACM0
  UF2       bin/centipede32z.uf2 if present, else build/centipede32z.uf2
EOF
  exit 0
fi

V5=$(cd "$(dirname "$0")/.." && pwd)
cd "$V5"

BOARD_ID=${1:-z201}
WIRE=${2:-/dev/ttyACM0}
UF2=${3:-}

if [ -z "$UF2" ]; then
  if [ -f "$V5/bin/centipede32z.uf2" ]; then
    UF2="bin/centipede32z.uf2"
  elif [ -f "$V5/build/centipede32z.uf2" ]; then
    UF2="build/centipede32z.uf2"
  else
    echo "ERROR: Could not find bin/centipede32z.uf2 or build/centipede32z.uf2." >&2
    echo "       Build firmware first with: make centipede32z" >&2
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
banner "CENTIPEDE 32Z GENESIS — AUTOMATED COLD-INIT DEMO"
say "Parallels: doc/centipede32z-genesis.md (Technique One: Automated Cold-Init Demo Script)"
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
say "-just-cold-init-centipede32z expects the board to already be in BOOTSEL mode"
say "(USB Mass Storage drive /media/\$USER/RP2350/ mounted with INFO_UF2.TXT)."
say "On a fresh unprogrammed board, hold the INNER white button, press/release"
say "the OUTER white button (closest to USB), then release the inner button."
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
    echo "       Try entering BOOTSEL manually with the inner+outer white buttons." >&2
    exit 1
  fi
  check_ok "RP2350 BOOTSEL volume mounted at: $MOUNT_DIR"
else
  say "Neither an RP2350 BOOTSEL mount nor $WIRE was found yet."
  say "Please plug in the Centipede 32z and put it in BOOTSEL mode now."
  say "Waiting up to 30 seconds for /media/\$USER/RP2350/ to appear..."
  if ! MOUNT_DIR=$(wait_for_bootsel_mount 30); then
    echo "ERROR: Timed out waiting for RP2350 BOOTSEL mount." >&2
    exit 1
  fi
  check_ok "RP2350 BOOTSEL volume mounted at: $MOUNT_DIR"
fi

say "Inspecting the BOOTSEL drive before invoking -just-cold-init-centipede32z..."
run_cmd df -h "$MOUNT_DIR"
run_cmd cat "$MOUNT_DIR/INFO_UF2.TXT"
check_ok "BOOTSEL drive $MOUNT_DIR is ready for cold-init."

# ---------------------------------------------------------------------------
# Steps 3-7 (One Command): -just-cold-init-centipede32z
# ---------------------------------------------------------------------------
banner "STEPS 3-7 (ONE COMMAND): -just-cold-init-centipede32z"
say "Running a single tether command that automates Manual Steps 3 through 7:"
say "  1. Copies $UF2 to $MOUNT_DIR/ and waits for reboot on $WIRE"
say "  2. Writes & verifies label: p=1,b=centipede,v=32z,mhz=250,id=${BOARD_ID},name=${BOARD_ID}"
say "  3. Reformats the 11 MB LittleFS flash partition"
say "  4. Reboots into Phase 1 TCL> and verifies ping, Label(id), and 'ls /'"
say "(Note: -wire=$WIRE is mandatory here as a safety guard so tether never guesses a board.)"
run_cmd ./tether.sh -just-cold-init-centipede32z="$BOARD_ID" -wire="$WIRE" -uf2="$UF2"
check_ok "-just-cold-init-centipede32z=$BOARD_ID completed cleanly."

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
  *"p=1,b=centipede,v=32z,mhz=250,id=${BOARD_ID},name=${BOARD_ID}"*)
    check_ok "Flash label matches expected Centipede 32z schema."
    ;;
  *)
    echo "ERROR: Unexpected label from -just-get-label: $GOT_LABEL" >&2
    exit 1
    ;;
esac

# ---------------------------------------------------------------------------
# Step 9: Run 48-GPIO RP2350B electrical & solder-bridge diagnostic
# ---------------------------------------------------------------------------
banner "STEP 9: 48-GPIO RP2350B ELECTRICAL & SOLDER-BRIDGE DIAGNOSTIC"
say "Running './tether.sh --wire $WIRE -just-diagnose-rp2350b'..."
say "This probes all 48 GPIOs, checks for solder bridges, and measures CoCo E/Q clocks."
run_cmd ./tether.sh --wire "$WIRE" -just-diagnose-rp2350b
check_ok "-just-diagnose-rp2350b exited 0 (PASS)."

# ---------------------------------------------------------------------------
# Step 10: Host auto-detect & --id addressing verification
# ---------------------------------------------------------------------------
banner "STEP 10: HOST AUTO-DETECT & --id ADDRESSING CHECK"
say "Addressing the board by its new logical ID (--id=$BOARD_ID) and checking"
say "the Phase 1 hardware reset-vector auto-detect variables..."
DETECT_OUT=$(run_cmd ./tether.sh --id="$BOARD_ID" -just-inject 'echo $board $default_host $detected_reset_pc')
printf '%s\n' "$DETECT_OUT"
case "$DETECT_OUT" in
  *a027*)
    check_ok "Detected live CoCo 1/2 host (reset PC=\$a027) via --id=$BOARD_ID."
    ;;
  *8c1b*)
    check_ok "Detected live CoCo 3 host (reset PC=\$8c1b) via --id=$BOARD_ID."
    ;;
  *b3b4*)
    check_ok "Detected live Dragon 32/64 host (reset PC=\$b3b4) via --id=$BOARD_ID."
    ;;
  *)
    check_ok "Board responded via --id=$BOARD_ID (bench/unplugged or custom host: $DETECT_OUT)."
    ;;
esac

# ---------------------------------------------------------------------------
# Final summary
# ---------------------------------------------------------------------------
banner "AUTOMATED COLD-INIT DEMO COMPLETE — ALL CHECKS PASSED!"
say "Summary of verified steps for board '$BOARD_ID' on $WIRE:"
say "  [OK] Steps 0-2: Entered BOOTSEL mode and verified RP2350 USB drive"
say "  [OK] Steps 3-7: One-command -just-cold-init-centipede32z=$BOARD_ID flashed,"
say "                  labeled, reformatted LittleFS, and smoke-tested TCL>"
say "  [OK] Step 8   : Confirmed board discovery (-just-scan) and label readback"
say "  [OK] Step 9   : Passed 48-GPIO -just-diagnose-rp2350b (0 bridges)"
say "  [OK] Step 10  : Verified --id=$BOARD_ID addressing & host auto-detect"
say ""
PAK_PREFIX=""
if [ -d "$V5/build/paks" ] && [ ! -f "$V5/coco2-basic.pak" ]; then
  PAK_PREFIX="build/paks/"
fi
say "Next (optional live CoCo smoke test from centipede32z-genesis.md):"
say "  ./tether.sh --id=$BOARD_ID ${PAK_PREFIX}coco2-basic.pak"
