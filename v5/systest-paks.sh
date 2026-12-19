#!/bin/sh
# systest-paks.sh -- Self-contained live hardware .pak system test launcher (POSIX sh).
# Works both from an unpacked release directory (`sh systest-paks.sh`) and from a v5 checkout.
# Uses stdlib-only Python 3 (no pip / third-party packages).
#
# Optional env vars:
#   PAKS="turbo9os coco3-basic ..."   filter pak stems
#   BOARDS="tfr911h centipede32z"     filter board types
#   IDS="yksi praha"                  filter board flash-label ids/names
#   CENTIPEDE_6309=1                  also run h6309-coco3-nitros9-eou on centipede32z
#   CENTIPEDE_COCO3=1                 also run CoCo 3 GIME-IRQ NitrOS-9 L2/EOU paks on centipede32z (real CoCo 3 host)
#   SKIP_2M=1                         skip 2m RAM sub-tests
#   TETHER=/path/to/tether            override tether binary
#   PAKS_DIR=/path/to/paks            override .pak directory
#   LOG_DIR=/path/to/logs             override per-test log directory
set -eu

DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

# --- 1. Locate executable tether binary (same search order as tether.sh) ---
TETHER_BIN=""
if [ -n "${TETHER:-}" ]; then
  if [ -x "$TETHER" ]; then
    TETHER_BIN=$TETHER
  else
    echo "systest-paks.sh: TETHER='$TETHER' is not executable" >&2
    exit 2
  fi
elif [ -x "$DIR/build/tether" ]; then
  TETHER_BIN="$DIR/build/tether"
else
  os=$(uname -s 2>/dev/null || echo unknown)
  arch=$(uname -m 2>/dev/null || echo unknown)
  plat=""
  case "$os" in
    Linux)
      case "$arch" in
        x86_64|amd64)            plat="linux-amd64" ;;
        i386|i486|i586|i686|x86) plat="linux-386" ;;
        aarch64|arm64)           plat="linux-arm64" ;;
        armv7*|armv8l|arm*)      plat="linux-arm-7" ;;
      esac
      ;;
    Darwin)
      case "$arch" in
        arm64)  plat="mac-arm64" ;;
        x86_64) plat="mac-amd64" ;;
      esac
      ;;
    MINGW*|MSYS*|CYGWIN*)
      case "$arch" in
        x86_64|amd64) plat="win-amd64" ;;
        *86)          plat="win-386" ;;
      esac
      ;;
  esac
  if [ -n "$plat" ]; then
    for cand in \
      "$DIR/bin/tether.$plat.exe" \
      "$DIR/build/tether.$plat.exe" \
      "$DIR/tether.$plat.exe"
    do
      if [ -x "$cand" ]; then
        TETHER_BIN=$cand
        break
      fi
      if [ -f "$cand" ]; then
        echo "systest-paks.sh: found $cand, but it is not marked executable (run: chmod +x \"$cand\")" >&2
        exit 2
      fi
    done
  fi
  if [ -z "$TETHER_BIN" ]; then
    echo "systest-paks.sh: no tether binary found for $os/$arch under $DIR" >&2
    if [ "$os" = "Darwin" ]; then
      echo "systest-paks.sh: on macOS, if Gatekeeper blocks downloaded binaries, run: xattr -dr com.apple.quarantine \"$DIR\"" >&2
    fi
    exit 2
  fi
fi

# --- 2. Locate paks_test.py ---
TEST_PY=""
for cand in \
  "$DIR/bin/paks_test.py" \
  "$DIR/tests/systests/paks_test.py" \
  "$DIR/paks_test.py"
do
  if [ -f "$cand" ]; then
    TEST_PY=$cand
    break
  fi
done
if [ -z "$TEST_PY" ]; then
  echo "systest-paks.sh: paks_test.py not found under $DIR" >&2
  exit 2
fi

# --- 3. Locate .pak directory and log directory ---
if [ -z "${PAKS_DIR:-}" ]; then
  has_root_paks=0
  for pf in "$DIR"/*.pak; do
    if [ -f "$pf" ]; then
      has_root_paks=1
      break
    fi
  done
  if [ "$has_root_paks" -eq 1 ]; then
    PAKS_DIR=$DIR
  elif [ -d "$DIR/build/paks" ]; then
    PAKS_DIR="$DIR/build/paks"
  else
    PAKS_DIR=$DIR
  fi
fi

if [ -z "${LOG_DIR:-}" ]; then
  if [ -d "$DIR/build" ]; then
    LOG_DIR="$DIR/build/systest-logs/paks"
  else
    LOG_DIR="${TMPDIR:-/tmp}/tfr9-systest-paks-logs"
  fi
fi

if ! command -v python3 >/dev/null 2>&1; then
  echo "systest-paks.sh: python3 is required" >&2
  exit 1
fi

TETHER=$TETHER_BIN
PYTHONDONTWRITEBYTECODE=1
export TETHER PAKS_DIR LOG_DIR PYTHONDONTWRITEBYTECODE
exec python3 "$TEST_PY" "$@"
