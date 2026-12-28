#!/usr/bin/env python3
"""Repeatable real-CoCo 3 test for h-coco3-nitros9-eou.pak (HD63C09E Native Mode EOU 1.0.1)."""

import datetime
import sys
import time
from coco3_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_h_coco3_nitros9_eou(board):
    lp = log_path_for(board, "h-coco3-nitros9-eou")
    sess = WebSession(board, pak_path("h-coco3-nitros9-eou"), extra_args=["coco3", "cold"], log_path=lp)
    try:
        assert sess.wait_http(30), f"tether web server did not come up (see {lp})"

        ok, mode, scr = sess.wait_text_contains("}/DD:", timeout=120)
        if not ok:
            ok, mode, scr = sess.wait_text_contains("/DD:", timeout=15)
        assert ok, f"EOU (6309) did not reach /DD: prompt (mode={mode!r}):\n{scr}"
        assert "80x25" in mode, f"Expected GIME TEXT 80x25, got {mode!r}"

        # Clear screen first so H6309 TFM scroll bursts don't drop characters from the video mirror
        sess.send_text_keys("display 0c\r")
        time.sleep(0.8)

        # Live HydraPort $42 RTC
        cur_year = str(datetime.datetime.now().year)
        sess.send_text_keys("date -t\r")
        ok, mode, scr = sess.wait_text_contains(cur_year, timeout=15)
        assert ok, f"'date -t' did not show current year {cur_year}:\n{scr}"

        # Memory check
        sess.send_text_keys("mfree\r")
        ok, mode, scr = sess.wait_text_contains("Total:", timeout=15)
        assert ok, f"'mfree' did not show Total:\n{scr}"

        # GSHELL 640x192x4 RGB check
        sess.send_text_keys("gshell\r")
        ok, mode, bm = sess.wait_mode_matches(r"GIME GFX 640x192x4", timeout=25)
        assert ok, f"'gshell' did not enter GIME GFX 640x192x4 (mode={mode!r})"
        time.sleep(3.0)
        _, bm = sess.ws_snapshot()
        assert bm and len(bm[0]["colors"]) >= 3, f"GSHELL did not draw desktop bitmap: {bm}"
        assert (255, 0, 0) not in bm[0]["colors"], f"GSHELL rendered composite red palette: {bm[0]['colors']}"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("h-coco3-nitros9-eou", test_h_coco3_nitros9_eou))
