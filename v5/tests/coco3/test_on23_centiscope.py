#!/usr/bin/env python3
"""Repeatable real-CoCo 3 test for on23-centiscope.pak (passive bus cycle analyzer)."""

import sys
import time
from coco3_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_on23_centiscope(board):
    lp = log_path_for(board, "on23-centiscope")
    sess = WebSession(board, pak_path("on23-centiscope"), extra_args=["coco3"], log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        deadline = time.monotonic() + 25.0
        saw_read = False
        saw_write = False
        saw_coco3_vec = False
        while time.monotonic() < deadline:
            txt = sess.read_log()
            if "cy-F " in txt or "cy-r " in txt:
                saw_read = True
            if "cy-w " in txt:
                saw_write = True
            if "8c1b" in txt.lower() or "ff90" in txt.lower():
                saw_coco3_vec = True
            if saw_read and saw_write and saw_coco3_vec:
                break
            time.sleep(0.3)

        assert saw_read, f"on23-centiscope emitted no read/FIC cycle lines (see {lp})"
        assert saw_write, f"on23-centiscope emitted no write cycle lines (see {lp})"
        assert saw_coco3_vec, f"on23-centiscope did not observe CoCo 3 $8C1B/$FF90 cycles (see {lp})"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("on23-centiscope", test_on23_centiscope))
