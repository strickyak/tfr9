#!/usr/bin/env python3
"""
run_all.py -- Run all standalone real-CoCo 2 per-pak hardware tests in tests/coco2/.

Usage:
  ./tests/coco2/run_all.py                      # auto-detect Centipede 32z, run all 13 paks
  ./tests/coco2/run_all.py --id=z444444         # target specific board id
  ./tests/coco2/run_all.py --mode=foggy         # FoggyNet only (skip Hat subtests)
  ./tests/coco2/run_all.py coco2-basic foggy-jamesbrown
"""

import argparse
import os
import subprocess
import sys
import time

from coco2_testlib import BOLD, CYAN, GREEN, LOG_DIR, NC, RED, YELLOW

THIS_DIR = os.path.dirname(os.path.abspath(__file__))

ALL_TESTS = [
    ("coco2-basic", "test_coco2_basic.py", False),
    ("coco2-hdbdos-becker", "test_coco2_hdbdos_becker.py", True),
    ("coco2-hdbdos-sdc", "test_coco2_hdbdos_sdc.py", False),
    ("coco3-basic", "test_coco3_basic.py", False),
    ("coco3-hdbdos-becker", "test_coco3_hdbdos_becker.py", True),
    ("coco3-hdbdos-sdc", "test_coco3_hdbdos_sdc.py", False),
    ("on23-fdc", "test_on23_fdc.py", False),
    ("on23-centiscope", "test_on23_centiscope.py", False),
    ("coco2-nitros9-l1", "test_coco2_nitros9_l1.py", False),
    ("flat65280-nitros9-l1", "test_flat65280_nitros9_l1.py", False),
    ("deep65280-nitros9-l2", "test_deep65280_nitros9_l2.py", False),
    ("foggy-jamesbrown", "test_foggy_jamesbrown.py", False),
    ("jamesbrown", "test_jamesbrown.py", False),
]


def main():
    ap = argparse.ArgumentParser(description="Run all CoCo 2 per-pak hardware tests")
    ap.add_argument("--id", default="", help="Centipede 32z board id/name")
    ap.add_argument("--wire", default="", help="Explicit serial device path")
    ap.add_argument("--mode", choices=("both", "foggy", "hat"), default="both",
                    help="Backend mode for dual-mode paks (default: both)")
    ap.add_argument("paks", nargs="*", help="Optional subset of pak stems to run")
    args = ap.parse_args()

    wanted = set(p[:-4] if p.endswith(".pak") else p for p in args.paks)
    selected = [t for t in ALL_TESTS if not wanted or t[0] in wanted]
    if not selected:
        print(f"{RED}No matching tests for {args.paks}{NC}", file=sys.stderr)
        return 1

    results = []
    t_all = time.monotonic()
    for name, script, supports_mode in selected:
        cmd = [sys.executable, os.path.join(THIS_DIR, script)]
        if args.id:
            cmd.append(f"--id={args.id}")
        if args.wire:
            cmd.append(f"--wire={args.wire}")
        if supports_mode:
            cmd.append(f"--mode={args.mode}")
        print(f"\n{CYAN}>>> Running {script} ...{NC}", flush=True)
        t0 = time.monotonic()
        cp = subprocess.run(cmd)
        dt = time.monotonic() - t0
        if cp.returncode == 0:
            st = "PASS"
        elif cp.returncode == 2:
            st = "SKIP"
        else:
            st = "FAIL"
        results.append((name, st, dt))

    total_dt = time.monotonic() - t_all
    n_pass = sum(1 for _, st, _ in results if st == "PASS")
    n_fail = sum(1 for _, st, _ in results if st == "FAIL")
    n_skip = sum(1 for _, st, _ in results if st == "SKIP")

    print("\n======================================================================")
    print(f" {BOLD}CoCo 2 Per-Pak Test Summary{NC} ({total_dt:.1f}s total, logs in {LOG_DIR})")
    print("======================================================================")
    for name, st, dt in results:
        col = GREEN if st == "PASS" else (RED if st == "FAIL" else YELLOW)
        print(f"  {col}{st:4s}{NC}  {name:24s}  {dt:5.1f}s")
    print("----------------------------------------------------------------------")
    print(f"  Passed: {GREEN}{n_pass}{NC}   Failed: {RED}{n_fail}{NC}   Skipped: {YELLOW}{n_skip}{NC}")
    print("======================================================================")
    return 0 if n_fail == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
