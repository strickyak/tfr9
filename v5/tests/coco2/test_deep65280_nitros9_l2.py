#!/usr/bin/env python3
"""Repeatable real-CoCo 2 test for deep65280-nitros9-l2.pak (NitrOS-9 Level 2 + 2m TetherDrum)."""

import os
import sys
from coco2_testlib import (
    PtySession,
    log_path_for,
    pak_path,
    reset_board_clean,
    run_standalone,
)


def test_deep65280_nitros9_l2(board):
    # Subtest 1: Default RAM
    lp = log_path_for(board, "deep65280-nitros9-l2", "default")
    sess = PtySession(board, pak_path("deep65280-nitros9-l2"), log_path=lp)
    try:
        idx, _ = sess.expect(r"OS9:", timeout=35)
        assert idx is not None, f"Timed out waiting for NitrOS-9 L2 'OS9:' prompt (see {lp})"

        sess.send("mdir\r")
        idx, _ = sess.expect(r"Krn", timeout=15)
        assert idx is not None, f"'mdir' did not list Krn (see {lp})"
        sess.expect(r"OS9:", timeout=15)

        sess.send("mfree\r")
        idx, _ = sess.expect(r"Total", timeout=15)
        assert idx is not None, f"'mfree' did not report Total (see {lp})"
        sess.expect(r"OS9:", timeout=15)
    finally:
        sess.close(quit_ctrl_rbracket=False)

    if os.environ.get("SKIP_2M") == "1":
        return

    # Subtest 2: 2m TetherDrum RAM option
    reset_board_clean(board, mode=27)
    lp2 = log_path_for(board, "deep65280-nitros9-l2", "2m")
    sess = PtySession(board, pak_path("deep65280-nitros9-l2"), extra_args=["2m"], log_path=lp2)
    try:
        idx, _ = sess.expect(r"OS9:", timeout=40)
        assert idx is not None, f"2m: timed out waiting for 'OS9:' (see {lp2})"

        sess.send("mfree\r")
        idx, _ = sess.expect(r"Total", timeout=15)
        assert idx is not None, f"2m: 'mfree' did not report Total (see {lp2})"
        sess.expect(r"OS9:", timeout=15)
    finally:
        sess.close(quit_ctrl_rbracket=False)


if __name__ == "__main__":
    sys.exit(run_standalone("deep65280-nitros9-l2", test_deep65280_nitros9_l2))
