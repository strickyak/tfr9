#!/usr/bin/env python3
"""Repeatable real-CoCo 2 test for coco2-nitros9-l1.pak (floppy-booted NitrOS-9 Level 1)."""

import sys
import time
from coco2_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_coco2_nitros9_l1(board):
    lp = log_path_for(board, "coco2-nitros9-l1")
    sess = WebSession(board, pak_path("coco2-nitros9-l1"), log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        # NitrOS-9 L1 relocates the SAM VDG display base (e.g. VDG TEXT/SG4 @$A800) and
        # runs `setime </term` (`Time ?`) in its startup script before printing `OS9:`.
        deadline = time.monotonic() + 40.0
        last_mode, last_scr = "", ""
        saw_shell = False
        sent_time = False
        while time.monotonic() < deadline:
            try:
                last_mode, last_scr, _ = sess.read_screen_and_mode()
                low = last_scr.lower()
                if "os9:" in low:
                    saw_shell = True
                    break
                if ("time ?" in low or "time?" in low or "welcome to nitros-9" in low) and not sent_time:
                    sess.send_text_keys("26/12/28 12:00:00\r")
                    sent_time = True
            except Exception:
                pass
            time.sleep(1.0)
        assert saw_shell, f"NitrOS-9 L1 did not reach 'OS9:' prompt (mode={last_mode!r}):\n{last_scr}"

        sess.send_text_keys("basic09\r")
        ok, mode, scr = sess.wait_text_contains("b:", timeout=15)
        assert ok, f"'basic09' did not show B: prompt (mode={mode!r}):\n{scr}"
        sess.send_text_keys("bye\r")
        ok, mode, scr = sess.wait_text_contains("os9:", timeout=15)
        assert ok, f"'bye' did not return to OS9: (mode={mode!r}):\n{scr}"

        sess.send_text_keys("ident cmds/runb\r")
        ok, mode, scr = sess.wait_text_contains("runb", timeout=15)
        assert ok, f"'ident cmds/runb' did not find RunB (mode={mode!r}):\n{scr}"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("coco2-nitros9-l1", test_coco2_nitros9_l1))
