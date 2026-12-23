#!/bin/sh
# check-heap-headroom.sh ELF [MIN_BYTES]
#   Verify that Core 0 has enough SRAM heap between __end__ and __HeapLimit.
#   Portable POSIX sh + awk (no gawk extensions).
set -eu

elf=${1:-}
min_bytes=${2:-57344}
if [ -z "$elf" ] || [ ! -f "$elf" ]; then
  echo "usage: $0 file.elf [min_bytes]" >&2
  exit 2
fi

if ! command -v arm-none-eabi-nm >/dev/null 2>&1; then
  V5=$(cd "$(dirname "$0")/.." && pwd)
  # shellcheck source=scripts/env.sh
  . "$V5/scripts/env.sh"
fi

if ! arm-none-eabi-nm "$elf" | awk -v min="$min_bytes" '
  function hex(s,    i, c, v, n) {
    sub(/^0[xX]/, "", s)
    v = 0
    n = length(s)
    for (i = 1; i <= n; i++) {
      c = substr(s, i, 1)
      if (c >= "0" && c <= "9")      v = v * 16 + (c - "0")
      else if (c >= "a" && c <= "f") v = v * 16 + 10 + index("abcdef", c) - 1
      else if (c >= "A" && c <= "F") v = v * 16 + 10 + index("ABCDEF", c) - 1
    }
    return v
  }
  $3 == "__end__"     { end_hex = $1; end_val = hex($1); got_end = 1 }
  $3 == "__HeapLimit" { lim_hex = $1; lim_val = hex($1); got_lim = 1 }
  END {
    if (!got_end || !got_lim) {
      printf "check-heap-headroom: FAIL: missing __end__ or __HeapLimit symbol\n" > "/dev/stderr"
      exit 1
    }
    heap = lim_val - end_val
    printf "check-heap-headroom: %d bytes heap (__end__=0x%s, __HeapLimit=0x%s, min %d)\n", \
           heap, end_hex, lim_hex, min
    if (heap < min) {
      printf "check-heap-headroom: FAIL: heap headroom %d bytes is below minimum %d bytes\n", \
             heap, min > "/dev/stderr"
      exit 1
    }
  }
'; then
  echo "check-heap-headroom: largest SRAM symbols in $elf:" >&2
  arm-none-eabi-nm -S --size-sort -r "$elf" | awk '$1 ~ /^20/' | head -n 15 >&2
  exit 1
fi
