#!/usr/bin/env python3
"""Repeatable real-CoCo 3 test for foggy-jamesbrown.pak (NitrOS-9 L2 + FoggyNet over USB)."""

import datetime
import sys
from coco3_testlib import PtySession, log_path_for, pak_path, run_standalone


def test_foggy_jamesbrown(board):
    lp = log_path_for(board, "foggy-jamesbrown")
    sess = PtySession(board, pak_path("foggy-jamesbrown"), extra_args=["coco3"], log_path=lp)
    prompt_re = r"(?:\{[A-Za-z0-9|_]+\}|OS9:|/DD:)\s*"
    try:
        idx, _ = sess.expect(r"NitrOS-9", timeout=35)
        assert idx is not None, f"Missing NitrOS-9 boot banner (see {lp})"

        idx, _ = sess.expect([r"Time\s*\?", r"/DD:", r"OS9:"], timeout=30)
        if idx == 0:
            sess.send("2026/12/27 12:00:00\r")
            idx, _ = sess.expect([r"/DD:", r"OS9:"], timeout=20)
        assert idx is not None, f"Did not reach NitrOS-9 shell prompt (see {lp})"

        sess.send("ls\r")
        idx, _ = sess.expect(r"CMDS|SYS|cmds|sys", timeout=15)
        assert idx is not None, f"'ls' did not list CMDS/SYS (see {lp})"
        sess.expect(prompt_re, timeout=15)

        sess.send("basic09\r")
        idx, _ = sess.expect(r"B:|BASIC09", timeout=15)
        assert idx is not None, f"'basic09' did not launch (see {lp})"
        sess.send("bye\r")
        sess.expect(prompt_re, timeout=15)

        cur_year = str(datetime.datetime.now().year)
        sess.send("date\r")
        idx, _ = sess.expect(cur_year, timeout=15)
        assert idx is not None, f"'date' did not show live year {cur_year} (see {lp})"
        sess.expect(prompt_re, timeout=15)

        sess.send("info\r")
        idx, _ = sess.expect(r"Disks", timeout=20)
        assert idx is not None, f"'info' did not finish (see {lp})"
        sess.expect(prompt_re, timeout=15)

        # FoggyNet simulated FujiNet commands over USB
        sess.send("fnstatus\r")
        idx, _ = sess.expect(r"(?:simulated|FoggyNet|WiFi|SSID|IP|Connected|Version|MAC|Adapter)", timeout=20)
        assert idx is not None, f"'fnstatus' did not report FoggyNet status (see {lp})"
        sess.expect(prompt_re, timeout=15)

        sess.send("fnlisthosts\r")
        idx, _ = sess.expect(r"(?:SD|tnfs\.|apps\.|Host|1\.)", timeout=20)
        assert idx is not None, f"'fnlisthosts' did not list FoggyNet host slots (see {lp})"
        sess.expect(prompt_re, timeout=15)

        sess.send("fnlistdevs\r")
        idx, _ = sess.expect(r"(?:Device|Slot|0:|1:|Empty|RO|RW|\.)", timeout=20)
        assert idx is not None, f"'fnlistdevs' did not list FoggyNet device slots (see {lp})"
        sess.expect(prompt_re, timeout=15)
    finally:
        sess.close(quit_ctrl_rbracket=True)


if __name__ == "__main__":
    sys.exit(run_standalone("foggy-jamesbrown", test_foggy_jamesbrown))
