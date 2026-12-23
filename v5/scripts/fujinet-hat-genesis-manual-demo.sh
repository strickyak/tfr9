#!/bin/sh
# fujinet-hat-genesis-manual-demo.sh -- Chatty demonstration of Technique Two
# ("Manual-Steps Demo Script") from doc/fujinet-hat-genesis.md.
#
# Usage:
#   sh scripts/fujinet-hat-genesis-manual-demo.sh [--skip-wifi] [--wipe-wifi] [HOST_WIRE] [ESP32_WIRE]
#
# Examples:
#   WIFI_SSID=mywifi WIFI_PASS=secret sh scripts/fujinet-hat-genesis-manual-demo.sh /dev/ttyACM0 /dev/ttyUSB0
#   sh scripts/fujinet-hat-genesis-manual-demo.sh --wipe-wifi /dev/ttyACM0 /dev/ttyUSB0
#   sh scripts/fujinet-hat-genesis-manual-demo.sh --skip-wifi /dev/ttyACM0 /dev/ttyUSB0
#
# Portable POSIX sh (no bashisms).
set -eu

SKIP_WIFI=0
WIPE_WIFI=0
POS1=""
POS2=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help)
      cat <<'EOF'
Usage: sh scripts/fujinet-hat-genesis-manual-demo.sh [--skip-wifi] [--wipe-wifi] [HOST_WIRE] [ESP32_WIRE]

Runs every manual initialization step for a FujiNet ESP32-DevKitC hat
individually (Technique Two from doc/fujinet-hat-genesis.md): esptool flash,
-just-diagnose-fujinet, optional WiFi setup + ping80, and optional WiFi wipe.

Flags:
  --skip-wifi   Flash and verify the 921600-baud UART0 link only (do not set WiFi)
  --wipe-wifi   After testing, erase NVS (0x9000+0x7000) and restore factory-clean
                littlefs.bin (0x570000) so bench WiFi credentials are not shipped

WiFi credentials (when --skip-wifi is not passed):
  Reads WIFI_SSID and WIFI_PASS (or FUJINET_WIFI_SSID / FUJINET_WIFI_PASS) from
  the environment. If WIFI_SSID is unset, prompts interactively (with visible echo).

Defaults:
  HOST_WIRE   /dev/ttyACM0  (or id=<BOARD_ID> or /dev/serial/by-id/...)
  ESP32_WIRE  /dev/ttyUSB0
EOF
      exit 0
      ;;
    --skip-wifi|-skip-wifi)
      SKIP_WIFI=1
      shift
      ;;
    --wipe-wifi|-wipe-wifi)
      WIPE_WIFI=1
      shift
      ;;
    --)
      shift
      break
      ;;
    -*)
      echo "ERROR: unknown flag '$1' (try --help)" >&2
      exit 2
      ;;
    *)
      if [ -z "$POS1" ]; then
        POS1=$1
      elif [ -z "$POS2" ]; then
        POS2=$1
      else
        echo "ERROR: unexpected extra argument '$1' (try --help)" >&2
        exit 2
      fi
      shift
      ;;
  esac
done

if [ "$#" -gt 0 ] && [ -z "$POS1" ]; then POS1=$1; shift; fi
if [ "$#" -gt 0 ] && [ -z "$POS2" ]; then POS2=$1; shift; fi

V5=$(cd "$(dirname "$0")/.." && pwd)
cd "$V5"

HOST_WIRE=${POS1:-/dev/ttyACM0}
ESP32_WIRE=${POS2:-/dev/ttyUSB0}

banner() {
  printf '\n========================================================================\n'
  printf '  %s\n' "$1"
  printf '========================================================================\n'
}

say() {
  printf '[fujinet-manual] %s\n' "$1"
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

tcl_escape() {
  # Escape \, ", $, [ for Tcl double-quoted string.
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g; s/\$/\\$/g; s/\[/\\[/g'
}

# Locate esptool and the 4 FujiNet .bin images (release contrib/fujinet/ or source checkout).
ESPTOOL=""
for cand in \
  "$V5/contrib/fujinet/esptool" \
  "$HOME/.platformio/packages/tool-esptool/esptool"
do
  if [ -x "$cand" ]; then
    ESPTOOL=$cand
    break
  fi
done
if [ -z "$ESPTOOL" ]; then
  ESPTOOL=$(command -v esptool 2>/dev/null || true)
fi
if [ -z "$ESPTOOL" ]; then
  echo "ERROR: esptool not found (checked contrib/fujinet/esptool, ~/.platformio, PATH)." >&2
  exit 1
fi

BIN_DIR=""
for cand in \
  "$V5/contrib/fujinet" \
  "${FUJINET_FIRMWARE_DIR:-$V5/../../fujinet-firmware}/.pio/build/fujinet-coco-devkitc-centipede"
do
  if [ -f "$cand/bootloader.bin" ] && [ -f "$cand/partitions.bin" ] && \
     [ -f "$cand/firmware.bin" ] && [ -f "$cand/littlefs.bin" ]; then
    BIN_DIR=$cand
    break
  fi
done
if [ -z "$BIN_DIR" ]; then
  echo "ERROR: FujiNet .bin images not found in contrib/fujinet/ or fujinet-firmware build dir." >&2
  exit 1
fi

# ---------------------------------------------------------------------------
# Resolve WiFi credentials (env first, then interactive prompt with echo on)
# ---------------------------------------------------------------------------
SSID=${WIFI_SSID:-${FUJINET_WIFI_SSID:-}}
PASS=${WIFI_PASS:-${FUJINET_WIFI_PASS:-}}

if [ "$SKIP_WIFI" -eq 0 ] && [ -z "$SSID" ]; then
  printf '\n'
  say "WiFi credentials not found in WIFI_SSID / WIFI_PASS environment variables."
  say "Enter bench WiFi credentials below (input is echoed so you can check typos):"
  printf '  WiFi SSID: '
  IFS= read -r SSID
  if [ -z "$SSID" ]; then
    echo "ERROR: WiFi SSID cannot be empty (or pass --skip-wifi to skip WiFi setup)." >&2
    exit 1
  fi
  printf '  WiFi password (leave empty for open network): '
  IFS= read -r PASS
fi

# ---------------------------------------------------------------------------
# Preflight summary
# ---------------------------------------------------------------------------
banner "FUJINET HAT GENESIS — MANUAL INITIALIZATION DEMO"
say "Parallels: doc/fujinet-hat-genesis.md (Technique Two: Manual-Steps Demo Script)"
say "Working dir : $V5"
say "Host wire   : $HOST_WIRE"
say "ESP32 wire  : $ESP32_WIRE"
say "esptool     : $ESPTOOL"
say "Images dir  : $BIN_DIR"
if [ "$SKIP_WIFI" -eq 1 ]; then
  say "WiFi mode   : --skip-wifi (flash + UART0 link verification only)"
elif [ "$WIPE_WIFI" -eq 1 ]; then
  say "WiFi mode   : test SSID='$SSID' + ping80, then --wipe-wifi for shipping"
else
  say "WiFi mode   : configure SSID='$SSID' + ping80 (keep WiFi saved)"
fi

# ---------------------------------------------------------------------------
# Step 1: Verify both USB devices
# ---------------------------------------------------------------------------
banner "STEP 1: VERIFY HOST BOARD ($HOST_WIRE) & ESP32 USB-UART ($ESP32_WIRE)"
if [ ! -e "$ESP32_WIRE" ]; then
  echo "ERROR: ESP32 USB-UART device not found: $ESP32_WIRE" >&2
  ls -l /dev/ttyUSB* 2>/dev/null || echo "  (no /dev/ttyUSB* devices found)" >&2
  exit 1
fi
run_cmd ls -l "$ESP32_WIRE"
check_ok "ESP32 USB-UART device $ESP32_WIRE is present."

run_cmd ./tether.sh -just-scan
run_cmd ./tether.sh -wire="$HOST_WIRE" -just-ping 777
check_ok "Host board $HOST_WIRE is alive and responding."

# ---------------------------------------------------------------------------
# Step 2: Flash all 4 ESP32 images via esptool
# ---------------------------------------------------------------------------
banner "STEP 2: FLASH FUJINET ESP32 FIRMWARE & LITTLEFS (esptool)"
say "Writing bootloader (0x1000), partitions (0x8000), firmware (0x10000), and littlefs (0x570000)..."
run_cmd "$ESPTOOL" --port "$ESP32_WIRE" --baud 460800 write-flash \
  0x1000   "$BIN_DIR/bootloader.bin" \
  0x8000   "$BIN_DIR/partitions.bin" \
  0x10000  "$BIN_DIR/firmware.bin" \
  0x570000 "$BIN_DIR/littlefs.bin"
say "Waiting 3 seconds for ESP32 FujiNet firmware to boot..."
sleep 3
check_ok "ESP32 flashed cleanly."

# ---------------------------------------------------------------------------
# Step 3: Verify 921,600-baud UART0 link & pin bodges (-just-diagnose-fujinet)
# ---------------------------------------------------------------------------
banner "STEP 3: VERIFY 921,600-BAUD UART0 LINK & PIN BODGES"
say "Running './tether.sh -wire=$HOST_WIRE -just-diagnose-fujinet'..."
DIAG_OUT=$(run_cmd ./tether.sh -wire="$HOST_WIRE" -just-diagnose-fujinet)
printf '%s\n' "$DIAG_OUT"
case "$DIAG_OUT" in
  *"JAMESBROWN VERDICT: PASS"*)
    check_ok "Hardware pin probe and 921,600-baud UART0 link PASSED."
    ;;
  *)
    echo "ERROR: -just-diagnose-fujinet did not report JAMESBROWN VERDICT: PASS." >&2
    exit 1
    ;;
esac

MAC_ADDR=$(printf '%s\n' "$DIAG_OUT" | awk '/MAC:/ { print $2; exit }')
if [ -n "$MAC_ADDR" ]; then
  check_ok "Recorded unique FujiNet ESP32 MAC address: $MAC_ADDR"
fi

# ---------------------------------------------------------------------------
# Steps 4-6: Configure WiFi, wait for CONNECTED, and test ping80 (unless --skip-wifi)
# ---------------------------------------------------------------------------
if [ "$SKIP_WIFI" -eq 0 ]; then
  banner "STEP 4: CONFIGURE WIFI CREDENTIALS ON FUJINET"
  ESC_SSID=$(tcl_escape "$SSID")
  ESC_PASS=$(tcl_escape "$PASS")
  say "Sending 'fujinet wifi' to $HOST_WIRE for SSID '$SSID'..."
  printf '  + ./tether.sh -wire=%s -just-inject '\''fujinet wifi "%s" "***"'\''\n' "$HOST_WIRE" "$SSID" >&2
  ./tether.sh -wire="$HOST_WIRE" -just-inject "fujinet wifi \"$ESC_SSID\" \"$ESC_PASS\""
  check_ok "fujinet wifi command accepted."

  banner "STEP 5: WAIT FOR WIFI CONNECTED (code 3)"
  say "Polling 'fujinet status' for up to 24 seconds..."
  connected=0
  attempt=0
  STATUS_OUT=""
  while [ "$attempt" -lt 12 ]; do
    sleep 2
    attempt=$((attempt + 1))
    STATUS_OUT=$(./tether.sh -wire="$HOST_WIRE" -just-inject 'fujinet status' 2>&1 || true)
    case "$STATUS_OUT" in
      *"CONNECTED (code 3)"*)
        connected=1
        break
        ;;
    esac
    say "  still connecting (attempt $attempt/12)..."
  done
  printf '%s\n' "$STATUS_OUT"
  if [ "$connected" -ne 1 ]; then
    echo "ERROR: FujiNet did not reach WiFi CONNECTED (code 3) within 24 s." >&2
    exit 1
  fi
  check_ok "FujiNet WiFi is CONNECTED (code 3)."

  banner "STEP 6: END-TO-END DNS + TCP:80 SMOKE TEST (fujinet ping80)"
  say "Running 'fujinet ping80 google.com' through the host board and FujiNet hat..."
  run_cmd ./tether.sh -wire="$HOST_WIRE" -just-inject 'fujinet ping80 google.com'
  check_ok "fujinet ping80 google.com succeeded."
else
  banner "STEPS 4-6: SKIPPED (--skip-wifi)"
  say "WiFi configuration and ping80 were skipped as requested (--skip-wifi)."
fi

# ---------------------------------------------------------------------------
# Step 7 (Optional): Wipe bench WiFi credentials before shipping (--wipe-wifi)
# ---------------------------------------------------------------------------
if [ "$WIPE_WIFI" -eq 1 ]; then
  banner "STEP 7: WIPE BENCH WIFI CREDENTIALS FOR SHIPPING (--wipe-wifi)"
  say "Erasing ESP32 NVS partition (0x9000, size 0x7000) to clear ESP-IDF WiFi NVS..."
  run_cmd "$ESPTOOL" --port "$ESP32_WIRE" --baud 460800 erase-region 0x9000 0x7000
  say "Restoring factory-clean littlefs.bin (0x570000) to clear fnconfig.ini..."
  run_cmd "$ESPTOOL" --port "$ESP32_WIRE" --baud 460800 write-flash 0x570000 "$BIN_DIR/littlefs.bin"
  say "Waiting 3 seconds for ESP32 boot, then re-verifying UART0 link..."
  sleep 3
  WIPE_DIAG=$(run_cmd ./tether.sh -wire="$HOST_WIRE" -just-diagnose-fujinet)
  printf '%s\n' "$WIPE_DIAG"
  case "$WIPE_DIAG" in
    *"JAMESBROWN VERDICT: PASS"*)
      check_ok "Post-wipe -just-diagnose-fujinet PASSED."
      ;;
    *)
      echo "ERROR: Post-wipe -just-diagnose-fujinet failed!" >&2
      exit 1
      ;;
  esac
  case "$WIPE_DIAG" in
    *"CONNECTED (code 3)"*)
      echo "ERROR: WiFi still reports CONNECTED after --wipe-wifi!" >&2
      exit 1
      ;;
    *)
      check_ok "Confirmed WiFi is NOT connected after --wipe-wifi (safe to ship)."
      ;;
  esac
fi

# ---------------------------------------------------------------------------
# Final summary
# ---------------------------------------------------------------------------
banner "FUJINET HAT MANUAL DEMO COMPLETE — ALL CHECKS PASSED!"
say "Summary:"
say "  [OK] Host board : $HOST_WIRE"
say "  [OK] ESP32 port : $ESP32_WIRE"
if [ -n "$MAC_ADDR" ]; then
  say "  [OK] ESP32 MAC  : $MAC_ADDR  (record this unique ID in your shipment log)"
fi
say "  [OK] Firmware   : Flashed 4 images + verified 921,600-baud UART0 & GPIO 8 clear"
if [ "$SKIP_WIFI" -eq 1 ]; then
  say "  [OK] WiFi       : Skipped (--skip-wifi)"
elif [ "$WIPE_WIFI" -eq 1 ]; then
  say "  [OK] WiFi       : Verified SSID='$SSID' + ping80 google.com, then wiped for shipping"
else
  say "  [OK] WiFi       : Configured SSID='$SSID' + verified ping80 google.com"
fi
say ""
PAK_PREFIX=""
if [ -d "$V5/build/paks" ] && [ ! -f "$V5/jamesbrown.pak" ]; then
  PAK_PREFIX="build/paks/"
fi
say "Next (optional live NitrOS-9 smoke test with physical FujiNet Hat):"
say "  ./tether.sh -wire=$HOST_WIRE ${PAK_PREFIX}jamesbrown.pak"
