#!/bin/sh
# tether.sh -- self-contained portable launcher for TFR/911H and Centipede 32z (POSIX sh).
# Finds the right tether binary for this OS/arch (build/tether or bin/tether.<plat>.exe).
# Examples:
#   ./tether.sh coco3-basic.pak
#   ./tether.sh --wire=id=yksi jamesbrown.pak
#   ./tether.sh -just-scan
#   ./tether.sh -just-cold-init-centipede32z=z10 -wire=/dev/ttyACM0
set -eu

DIR=$(cd "$(dirname "$0")" && pwd)

# --- 1. Locate executable tether binary (inlined from scripts/find-tether.sh) ---
TETHER_BIN=""
if [ -n "${TETHER:-}" ]; then
  if [ -x "$TETHER" ]; then
    TETHER_BIN=$TETHER
  else
    echo "tether.sh: TETHER='$TETHER' is not executable" >&2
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
        echo "tether.sh: found $cand, but it is not marked executable (run: chmod +x \"$cand\")" >&2
        exit 2
      fi
    done
  fi
  if [ -z "$TETHER_BIN" ]; then
    echo "tether.sh: no tether binary found for $os/$arch under $DIR (run 'make tether', or check bin/tether.*.exe)" >&2
    if [ "$os" = "Darwin" ]; then
      echo "tether.sh: on macOS, if Gatekeeper blocks downloaded binaries, run: xattr -dr com.apple.quarantine \"$DIR\"" >&2
    fi
    exit 2
  fi
fi

# --- 2. Inspect flags (--id=<id> -> -wire=id=<id>; pass self-handling modes straight through) ---
is_passthrough=0
is_just=0
has_wire=0
has_pc=0
has_centipede=0

n=$#
i=0
while [ "$i" -lt "$n" ]; do
  arg=$1
  shift
  i=$((i + 1))
  case "$arg" in
    --id=*)
      set -- "$@" "-wire=id=${arg#--id=}"
      has_wire=1
      continue
      ;;
    --id)
      if [ "$i" -ge "$n" ]; then
        echo "tether.sh: --id requires an argument" >&2
        exit 2
      fi
      set -- "$@" "-wire=id=$1"
      shift
      i=$((i + 1))
      has_wire=1
      continue
      ;;
    -h|--help|-exit|--exit|\
    -just-list-sessions|--just-list-sessions|\
    -just-scan|--just-scan|\
    -just-bootsel|--just-bootsel|\
    -just-diagnose-rp2350b|--just-diagnose-rp2350b|\
    -just-diagnose-fujinet|--just-diagnose-fujinet|\
    -just-cold-init-centipede32z|--just-cold-init-centipede32z|\
    -just-cold-init-centipede32z=*|--just-cold-init-centipede32z=*|\
    -just-cold-init-tfr911h|--just-cold-init-tfr911h|\
    -just-cold-init-tfr911h=*|--just-cold-init-tfr911h=*|\
    -just-cold-init-fujinet-esp32-devkitc|--just-cold-init-fujinet-esp32-devkitc|\
    -just-cold-init-fujinet-esp32-devkitc=*|--just-cold-init-fujinet-esp32-devkitc=*)
      is_passthrough=1
      ;;
    -just-*|--just-*)
      is_just=1
      ;;
    -wire|-wire=*|--wire|--wire=*)
      has_wire=1
      ;;
    -pc|-pc=*|--pc|--pc=*)
      has_pc=1
      ;;
    -centipede|-centipede=*|--centipede|--centipede=*)
      has_centipede=1
      ;;
  esac
  set -- "$@" "$arg"
done

if [ "$is_passthrough" -eq 1 ]; then
  exec "$TETHER_BIN" "$@"
fi

wire_arg=""
board_desc="board"
centipede_mode=""

if [ "$has_wire" -eq 0 ]; then
  if [ -n "${WIRE:-}" ]; then
    wire_arg=$WIRE
  else
    board_list=$("$TETHER_BIN" -just-scan 2>/dev/null || true)
    lcount=0
    first_dev=""
    first_label=""
    if [ -n "$board_list" ]; then
      OLD_IFS=$IFS
      IFS='
'
      for line in $board_list; do
        [ -n "$line" ] || continue
        lcount=$((lcount + 1))
        if [ "$lcount" -eq 1 ]; then
          first_dev=${line%%  *}
          first_label=${line#*  }
        fi
      done
      IFS=$OLD_IFS
    fi

    if [ "$lcount" -eq 1 ]; then
      wire_arg=$first_dev
      case ",$first_label," in
        *,b=tfr9,*)
          board_desc="TFR/911H"
          centipede_mode="false"
          ;;
        *,b=centipede,*)
          board_desc="Centipede 32z"
          centipede_mode="true"
          ;;
      esac
    elif [ "$lcount" -gt 1 ]; then
      echo "error: multiple labeled boards are connected:" >&2
      printf '%s\n' "$board_list" | sed 's/^/  /' >&2
      echo "Pass --wire=id=<id>, --id=<id>, or -wire=/dev/..." >&2
      exit 1
    else
      # Fallback for a single unlabeled board during cold bring-up.
      raw_devs=""
      rcount=0
      for d in /dev/ttyACM* /dev/cu.usbmodem*; do
        [ -e "$d" ] || continue
        raw_devs="$raw_devs $d"
        rcount=$((rcount + 1))
      done
      if [ "$rcount" -eq 1 ]; then
        wire_arg=${raw_devs# }
      elif [ "$rcount" -gt 1 ]; then
        echo "error: multiple unlabeled USB serial devices found:$raw_devs" >&2
        echo "Pass -wire=/dev/... explicitly." >&2
        exit 1
      else
        echo "error: no TFR/911H or Centipede 32z USB serial device found." >&2
        exit 1
      fi
    fi
  fi
fi

if [ "$has_centipede" -eq 0 ] && [ -n "$centipede_mode" ]; then
  set -- -centipede="$centipede_mode" "$@"
fi
if [ -n "$wire_arg" ]; then
  set -- -wire="$wire_arg" "$@"
fi

if [ "$is_just" -eq 1 ]; then
  exec "$TETHER_BIN" "$@"
fi

if [ "$has_pc" -eq 0 ]; then
  pc_dir="${TMPDIR:-/tmp}/tfr9-pc"
  mkdir -p "$pc_dir"
  set -- -pc "$pc_dir" "$@"
fi

if [ -t 0 ]; then
  echo "Connecting to $board_desc${wire_arg:+ on $wire_arg} (type 'bye' at TCL> to start CPU; ^C quits tether; '^J reset ^J' fixes terminal)." >&2
fi

exec "$TETHER_BIN" "$@"
