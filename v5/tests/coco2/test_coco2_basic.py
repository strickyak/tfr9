#!/usr/bin/env python3
"""Repeatable real-CoCo 2 test for coco2-basic.pak."""

import sys
import time
from coco2_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_coco2_basic(board):
    lp = log_path_for(board, "coco2-basic")
    sess = WebSession(board, pak_path("coco2-basic"), log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        ok, mode, scr = sess.wait_text_contains("DISK EXTENDED COLOR BASIC 1.1", timeout=25)
        assert ok, f"Missing Disk Extended Color BASIC 1.1 banner (mode={mode!r}):\n{scr}"
        ok, mode, scr = sess.wait_text_contains("OK", timeout=10)
        assert ok, f"Missing BASIC OK prompt (mode={mode!r}):\n{scr}"
        time.sleep(0.5)

        # Arithmetic + MEM sanity check
        sess.send_text_keys("?MEM;6*7\r")
        ok, mode, scr = sess.wait_text_contains("42", timeout=15)
        assert ok, f"BASIC '?MEM;6*7' did not print 42 (mode={mode!r}):\n{scr}"

        # Floppy DIR check
        sess.send_text_keys("DIR\r")
        ok, mode, scr = sess.wait_text_contains("LOADER", timeout=15)
        assert ok, f"BASIC 'DIR' did not list LOADER (mode={mode!r}):\n{scr}"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("coco2-basic", test_coco2_basic))
