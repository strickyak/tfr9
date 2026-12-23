#!/bin/sh
# fujinet-hat-genesis-cold-init-demo.sh -- Chatty demonstration of Technique One
# ("Automated Cold-Init Demo Script") from doc/fujinet-hat-genesis.md.
#
# Usage:
#   sh scripts/fujinet-hat-genesis-cold-init-demo.sh [--skip-wifi] [--wipe-wifi] [HOST_WIRE] [ESP32_WIRE]
#
# Examples:
#   WIFI_SSID=mywifi WIFI_PASS=secret sh scripts/fujinet-hat-genesis-cold-init-demo.sh /dev/ttyACM0 /dev/ttyUSB0
#   sh scripts/fujinet-hat-genesis-cold-init-demo.sh --wipe-wifi /dev/ttyACM0 /dev/ttyUSB0
#   sh scripts/fujinet-hat-genesis-cold-init-demo.sh --skip-wifi /dev/ttyACM0 /dev/ttyUSB0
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
Usage: sh scripts/fujinet-hat-genesis-cold-init-demo.sh [--skip-wifi] [--wipe-wifi] [HOST_WIRE] [ESP32_WIRE]

Demonstrates Technique One from doc/fujinet-hat-genesis.md using
-just-cold-init-fujinet-esp32-devkitc, followed by -just-diagnose-fujinet
and ESP32 MAC address reporting.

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
  printf '[fujinet-cold-init] %s\n' "$1"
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
banner "FUJINET HAT GENESIS — AUTOMATED COLD-INIT DEMO"
say "Parallels: doc/fujinet-hat-genesis.md (Technique One: Automated Cold-Init Demo Script)"
say "Working dir : $V5"
say "Host wire   : $HOST_WIRE"
say "ESP32 wire  : $ESP32_WIRE"
if [ "$SKIP_WIFI" -eq 1 ]; then
  say "WiFi mode   : --skip-wifi (flash + UART0 link verification only)"
elif [ "$WIPE_WIFI" -eq 1 ]; then
  say "WiFi mode   : test SSID='$SSID' + ping80, then --wipe-wifi for shipping"
else
  say "WiFi mode   : configure SSID='$SSID' + ping80 (keep WiFi saved)"
fi

# ---------------------------------------------------------------------------
# Step 1: Verify both serial devices & host board readiness
# ---------------------------------------------------------------------------
banner "STEP 1: VERIFY HOST BOARD ($HOST_WIRE) & ESP32 USB-UART ($ESP32_WIRE)"
say "A FujiNet Hat requires TWO USB cables during Genesis:"
say "  1. Host RP2350B board (Centipede 32z or TFR/911H) on $HOST_WIRE"
say "  2. ESP32-DevKitC USB-UART on $ESP32_WIRE"
say ""
if [ ! -e "$ESP32_WIRE" ]; then
  echo "ERROR: ESP32 USB-UART device not found: $ESP32_WIRE" >&2
  ls -l /dev/ttyUSB* 2>/dev/null || echo "  (no /dev/ttyUSB* devices found)" >&2
  exit 1
fi
run_cmd ls -l "$ESP32_WIRE"
check_ok "ESP32 USB-UART device $ESP32_WIRE is present."

say "Scanning host RP2350B boards with './tether.sh -just-scan'..."
run_cmd ./tether.sh -just-scan
say "Verifying host board $HOST_WIRE responds to -just-ping..."
run_cmd ./tether.sh -wire="$HOST_WIRE" -just-ping 777
check_ok "Host board $HOST_WIRE is alive and responding."

# ---------------------------------------------------------------------------
# Step 2: One-command cold-init (-just-cold-init-fujinet-esp32-devkitc)
# ---------------------------------------------------------------------------
banner "STEP 2: ONE-COMMAND COLD-INIT (-just-cold-init-fujinet-esp32-devkitc)"
say "Running a single tether command that flashes all 4 ESP32 images from contrib/fujinet/,"
say "verifies the 921,600-baud UART0 link and 40c/41d pin wiring via $HOST_WIRE,"
if [ "$SKIP_WIFI" -eq 0 ]; then
  say "configures WiFi ('$SSID'), waits for CONNECTED (code 3), and runs 'fujinet ping80 google.com'"
fi
if [ "$WIPE_WIFI" -eq 1 ]; then
  say "and finally wipes NVS (0x9000+0x7000) + restores clean littlefs.bin (0x570000) for shipping."
fi

if [ "$SKIP_WIFI" -eq 1 ]; then
  if [ "$WIPE_WIFI" -eq 1 ]; then
    run_cmd ./tether.sh -just-cold-init-fujinet-esp32-devkitc=none --skip-wifi --wipe-wifi \
      -wire="$HOST_WIRE" -esp32wire="$ESP32_WIRE"
  else
    run_cmd ./tether.sh -just-cold-init-fujinet-esp32-devkitc=none --skip-wifi \
      -wire="$HOST_WIRE" -esp32wire="$ESP32_WIRE"
  fi
else
  if [ "$WIPE_WIFI" -eq 1 ]; then
    printf '  + ./tether.sh -just-cold-init-fujinet-esp32-devkitc=%s:*** --wipe-wifi -wire=%s -esp32wire=%s\n' \
      "$SSID" "$HOST_WIRE" "$ESP32_WIRE" >&2
    ./tether.sh -just-cold-init-fujinet-esp32-devkitc="${SSID}:${PASS}" --wipe-wifi \
      -wire="$HOST_WIRE" -esp32wire="$ESP32_WIRE"
  else
    printf '  + ./tether.sh -just-cold-init-fujinet-esp32-devkitc=%s:*** -wire=%s -esp32wire=%s\n' \
      "$SSID" "$HOST_WIRE" "$ESP32_WIRE" >&2
    ./tether.sh -just-cold-init-fujinet-esp32-devkitc="${SSID}:${PASS}" \
      -wire="$HOST_WIRE" -esp32wire="$ESP32_WIRE"
  fi
fi
check_ok "-just-cold-init-fujinet-esp32-devkitc completed cleanly."

# ---------------------------------------------------------------------------
# Step 3: Independent post-init -just-diagnose-fujinet & MAC capture
# ---------------------------------------------------------------------------
banner "STEP 3: POST-INIT DIAGNOSTIC & ESP32 MAC ADDRESS CHECK"
say "Running './tether.sh -wire=$HOST_WIRE -just-diagnose-fujinet' to verify final state"
say "and record the ESP32's factory-unique MAC address for your shipment log..."
DIAG_OUT=$(run_cmd ./tether.sh -wire="$HOST_WIRE" -just-diagnose-fujinet)
printf '%s\n' "$DIAG_OUT"

case "$DIAG_OUT" in
  *"JAMESBROWN VERDICT: PASS"*)
    check_ok "-just-diagnose-fujinet reported JAMESBROWN VERDICT: PASS."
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

if [ "$WIPE_WIFI" -eq 1 ]; then
  case "$DIAG_OUT" in
    *"CONNECTED (code 3)"*)
      echo "ERROR: --wipe-wifi was requested, but FujiNet still reports WiFi CONNECTED!" >&2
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
banner "FUJINET HAT COLD-INIT DEMO COMPLETE — ALL CHECKS PASSED!"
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
