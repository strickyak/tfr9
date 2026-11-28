#!/bin/sh
# 10_pak_boot_test.sh -- End-to-end .pak archive boot, /pak virtual mount,
# argv passing, and coexistence with numeric boot_mode. (POSIX sh.)
. "$(dirname "$0")/common.sh"
echo "Running Suite 10: .pak Archive Boot & Named BootRequest"

if ! need_board "pak boot tests"; then
  print_print_summary "Suite 10: .pak Archive Boot" "Suite 10: .pak Archive Boot"
fi

# Create a tiny self-checking .pak archive in a temp dir
TMP_PAK_DIR=$(mktemp -d "${TMPDIR:-/tmp}/pak_systest.XXXXXX")
cleanup_pak_test() { rm -rf "$TMP_PAK_DIR"; }
trap cleanup_pak_test EXIT

mkdir -p "$TMP_PAK_DIR/probe"
cat > "$TMP_PAK_DIR/probe/manifest.txt" <<'EOF'
name = probe
version = 1
description = Systest probe pak
terminal = cooked
EOF
cat > "$TMP_PAK_DIR/probe/run.tcl" <<'EOF'
puts "PAK_OK filepath=$pak_filepath dir=$pak_dir board=$board argc=$argc argv=$argv"
EOF
(cd "$TMP_PAK_DIR/probe" && zip -0 -q -r "$TMP_PAK_DIR/probe.pak" .)

log_test "Test 1: tether -pak mounts /pak and runs run.tcl with pak_filepath, pak_dir, board, argc, argv"
# Run tether -pak in cooked mode with empty stdin; cooked-drain=4s captures run.tcl output after reboot.
OUT=$(printf '' | "$TETHER" -wire="$WIRE" -cooked -cooked-drain=4s -pak="$TMP_PAK_DIR/probe.pak" -- alpha beta 2>&1 || true)
assert_contains "$OUT" "boot-pak: OK (/pak/probe.pak)" "boot-pak PicoRPC succeeded"
assert_contains "$OUT" "PAK_OK filepath=/pak/probe.pak dir=/pak/probe.pak!" "run.tcl received pak_filepath and pak_dir"
assert_contains "$OUT" "argc=2 argv=alpha beta" "run.tcl received argc and argv"

log_test "Test 2: Numeric boot_mode (--just-restart=27) still coexists with boot-pak"
run_tether --just-restart=27
assert_exit_code 0 "$TETHER_EXIT" "Tether --just-restart=27 exited 0"
assert_contains "$TETHER_STDOUT" "just-restart: OK" "Pico acknowledged numeric restart RPC"

log_test "Test 3: Interactive Tcl 'launch' command works from TCL> REPL (and /rc/modeN.tcl)"
run_tether -pc="$TMP_PAK_DIR" --just-inject='launch /pc/probe.pak hello world'
assert_exit_code 0 "$TETHER_EXIT" "Tcl launch command exited 0"
assert_contains "$TETHER_STDOUT" "argc=2 argv=hello world" "Interactive launch passed argv to run.tcl"

print_summary "Suite 10: .pak Archive Boot"
