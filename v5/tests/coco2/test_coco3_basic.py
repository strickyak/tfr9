#!/usr/bin/env python3
"""Repeatable real-CoCo 2 ('Become CoCo 3' via gerbil_gime) test for coco3-basic.pak."""

import sys
import time
from coco2_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_coco3_basic(board):
    lp = log_path_for(board, "coco3-basic")
    sess = WebSession(board, pak_path("coco3-basic"), log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        ok, mode, scr = sess.wait_text_contains("EXTENDED COLOR BASIC 2.", timeout=25)
        assert ok, f"Missing CoCo 3 Super Extended BASIC 2.1 banner (mode={mode!r}):\n{scr}"
        ok, mode, scr = sess.wait_text_contains("OK", timeout=10)
        assert ok, f"Missing BASIC OK prompt (mode={mode!r}):\n{scr}"
        time.sleep(0.5)

        # Arithmetic + MEM sanity check
        sess.send_text_keys("?6*7;MEM\r")
        ok, mode, scr = sess.wait_text_contains("42", timeout=15)
        assert ok, f"BASIC '?6*7;MEM' did not print 42 (mode={mode!r}):\n{scr}"

        # Floppy DIR check
        sess.send_text_keys("DIR\r")
        ok, mode, scr = sess.wait_text_contains("HSCREEN2", timeout=15)
        assert ok, f"BASIC 'DIR' did not list HSCREEN2 (mode={mode!r}):\n{scr}"

        # 80-column GIME text check
        sess.send_text_keys("WIDTH 80\r")
        ok, mode, _ = sess.wait_mode_matches(r"GIME TEXT 80x2[45]", timeout=15)
        assert ok, f"'WIDTH 80' did not switch to GIME TEXT 80x24/25 (mode={mode!r})"

        # HSCREEN 2 demo check
        sess.send_text_keys('RUN "HSCREEN2"\r')
        ok, mode, _ = sess.wait_mode_matches(r"GIME GFX 320x192", timeout=18)
        assert ok, f"'RUN \"HSCREEN2\"' did not switch to GIME GFX 320x192 (mode={mode!r})"
        time.sleep(0.5)
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("coco3-basic", test_coco3_basic))
