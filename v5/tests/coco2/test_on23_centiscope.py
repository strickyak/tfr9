#!/usr/bin/env python3
"""Repeatable real-CoCo 2 test for on23-centiscope.pak (passive bus cycle analyzer)."""

import sys
import time
from coco2_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_on23_centiscope(board):
    lp = log_path_for(board, "on23-centiscope")
    sess = WebSession(board, pak_path("on23-centiscope"), log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"

        deadline = time.monotonic() + 25.0
        saw_read = False
        saw_write = False
        saw_coco2_rom = False
        while time.monotonic() < deadline:
            txt = sess.read_log()
            low = txt.lower()
            if "cy-F " in txt or "cy-r " in txt:
                saw_read = True
            if "cy-w " in txt:
                saw_write = True
            if "a027" in low or "fffe" in low or "ff00" in low or "ff20" in low:
                saw_coco2_rom = True
            if saw_read and saw_write and saw_coco2_rom:
                break
            time.sleep(0.3)

        assert saw_read, f"on23-centiscope emitted no read/FIC cycle lines (see {lp})"
        assert saw_write, f"on23-centiscope emitted no write cycle lines (see {lp})"
        assert saw_coco2_rom, f"on23-centiscope did not observe CoCo 2 $A027/$FFFE/$FF00 cycles (see {lp})"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("on23-centiscope", test_on23_centiscope))
