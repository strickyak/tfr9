#!/usr/bin/env python3
"""Repeatable real-CoCo 3 test for on23-fdc.pak (minimal passive FDC + Disk 1.1 ROM)."""

import sys
import time
from coco3_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_on23_fdc(board):
    lp = log_path_for(board, "on23-fdc")
    # Pass `trace` so tether mirrors VDG/GIME screen writes for automated verification.
    # Note: `gerbil_fdc` is intentionally a minimal zero-SLENB# FDC+ROM engine without
    # $FF00 keyboard injection, so we verify Disk 1.1 ROM boot + WD1773 FDC init (`f!d0`).
    sess = WebSession(board, pak_path("on23-fdc"), extra_args=["coco3", "trace"], log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        ok, mode, scr = sess.wait_text_contains("DISK EXTENDED COLOR BASIC 2.1", timeout=25)
        assert ok, f"Missing 'DISK EXTENDED COLOR BASIC 2.1' banner (mode={mode!r}):\n{scr}"

        ok, mode, scr = sess.wait_text_contains("OK", timeout=10)
        assert ok, f"BASIC did not reach 'OK' prompt (mode={mode!r}):\n{scr}"

        time.sleep(0.5)
        log_txt = sess.read_log()
        assert "[gerbil_fdc]" in log_txt, f"Expected [gerbil_fdc] engine in log ({lp})"
        assert "f!d0" in log_txt, f"Expected Disk 1.1 ROM WD1773 Force Interrupt (f!d0) in log ({lp})"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("on23-fdc", test_on23_fdc))
