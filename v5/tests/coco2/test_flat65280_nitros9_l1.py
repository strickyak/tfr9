#!/usr/bin/env python3
"""Repeatable real-CoCo 2 test for flat65280-nitros9-l1.pak (NitrOS-9 Level 1 serial console)."""

import sys
from coco2_testlib import PtySession, log_path_for, pak_path, run_standalone


def test_flat65280_nitros9_l1(board):
    lp = log_path_for(board, "flat65280-nitros9-l1")
    sess = PtySession(board, pak_path("flat65280-nitros9-l1"), log_path=lp)
    try:
        idx, _ = sess.expect(r"OS9:", timeout=30)
        assert idx is not None, f"Timed out waiting for NitrOS-9 L1 'OS9:' prompt (see {lp})"

        sess.send("mdir\r")
        idx, _ = sess.expect(r"Krn", timeout=15)
        assert idx is not None, f"'mdir' did not list Krn (see {lp})"
        sess.expect(r"OS9:", timeout=15)

        sess.send("mfree\r")
        idx, _ = sess.expect(r"Total", timeout=15)
        assert idx is not None, f"'mfree' did not report Total (see {lp})"
        sess.expect(r"OS9:", timeout=15)

        sess.send("echo PAK_FLAT_OK\r")
        idx, _ = sess.expect(r"PAK_FLAT_OK.*OS9:", timeout=15)
        assert idx is not None, f"'echo' failed (see {lp})"
    finally:
        sess.close(quit_ctrl_rbracket=False)


if __name__ == "__main__":
    sys.exit(run_standalone("flat65280-nitros9-l1", test_flat65280_nitros9_l1))
