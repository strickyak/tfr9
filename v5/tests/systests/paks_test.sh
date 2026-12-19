#!/bin/sh
# paks_test.sh -- Run the live hardware .pak system test suite (POSIX sh wrapper).
# Invoked by `make systest-paks`; delegates to top-level `systest-paks.sh`.
set -eu

SYSTEST_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
V5=$(CDPATH= cd -- "$SYSTEST_DIR/../.." && pwd)
exec sh "$V5/systest-paks.sh" "$@"
