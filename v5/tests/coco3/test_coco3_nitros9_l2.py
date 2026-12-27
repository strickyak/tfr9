#!/usr/bin/env python3
"""Repeatable real-CoCo 3 test for coco3-nitros9-l2.pak."""

import sys
import time
from coco3_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_coco3_nitros9_l2(board):
    lp = log_path_for(board, "coco3-nitros9-l2")
    sess = WebSession(board, pak_path("coco3-nitros9-l2"), extra_args=["coco3", "cold"], log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        deadline = time.monotonic() + 50.0
        mode, scr = "", ""
        saw_shell = False
        sent_time = False
        while time.monotonic() < deadline:
            try:
                mode, scr, _ = sess.read_screen_and_mode()
                low = scr.lower()
                if "os9:" in low or "/dd:" in low:
                    saw_shell = True
                    break
                if ("time ?" in low or "time?" in low) and not sent_time:
                    sess.send_text_keys("2026/12/27 12:00:00\r")
                    sent_time = True
            except Exception:
                pass
            time.sleep(1.0)
        assert saw_shell, f"NitrOS-9 L2 did not reach shell prompt (mode={mode!r}):\n{scr}"
        assert "80x2" in mode, f"Expected 80-column GIME text mode, got {mode!r}"

        sess.send_text_keys("mfree\r")
        ok, mode, scr = sess.wait_text_contains("Total", timeout=15)
        assert ok, f"'mfree' did not print Total:\n{scr}"

        sess.send_text_keys("info\r")
        # Wait for `info` to finish its Modules section (and press Enter if paged / return to shell)
        ok, mode, scr = sess.wait_text_contains("Modules", timeout=20)
        assert ok, f"'info' did not finish printing Modules:\n{scr}"
        time.sleep(2.0)
        sess.send_text_keys("\r")
        time.sleep(1.0)

        sess.send_text_keys("basic09\r")
        ok, mode, scr = sess.wait_text_contains("B:", timeout=20)
        assert ok, f"'basic09' did not show B: prompt:\n{scr}"
        sess.send_text_keys("bye\r")
        ok, mode, scr = sess.wait_text_regex(r"(?:os9:|/dd:)", timeout=15)
        assert ok, f"'bye' did not return to shell:\n{scr}"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("coco3-nitros9-l2", test_coco3_nitros9_l2))
