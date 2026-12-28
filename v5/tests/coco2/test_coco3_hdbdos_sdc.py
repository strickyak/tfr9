#!/usr/bin/env python3
"""Repeatable real-CoCo 2 ('Become CoCo 3') test for coco3-hdbdos-sdc.pak."""

import sys
import time
from coco2_testlib import WebSession, log_path_for, pak_path, run_standalone


def test_coco3_hdbdos_sdc(board):
    lp = log_path_for(board, "coco3-hdbdos-sdc")
    sess = WebSession(board, pak_path("coco3-hdbdos-sdc"), log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"
        ok, mode, scr = sess.wait_text_contains("COCOSDC", timeout=25)
        assert ok, f"Missing 'COCOSDC' HDB-DOS banner (mode={mode!r}):\n{scr}"

        # Default DRIVE ON: DIR 0 reads CoCoSDC #0 Volume 0
        time.sleep(0.4)
        sess.send_text_keys("DIR 0\r")
        ok, mode, scr = sess.wait_text_contains("VOL0", timeout=15)
        assert ok, f"'DIR 0' did not list VOL0:\n{scr}"

        # DRIVE OFF 1: 2 emulated WD1773 floppies (0, 1) + CoCoSDC HDB volumes (2, 3)
        sess.send_text_keys("DRIVE OFF 1\r")
        time.sleep(0.6)
        for drv, needle in [(0, "FLOPPY0"), (1, "FLOPPY1")]:
            sess.send_text_keys(f"DIR {drv}\r")
            ok, mode, scr = sess.wait_text_contains(needle, timeout=15)
            assert ok, f"After DRIVE OFF 1, 'DIR {drv}' did not list {needle}:\n{scr}"
            time.sleep(0.3)

        # Let Disk BASIC's 2-second 60 Hz floppy motor-off IRQ (`CLR $FF40`) expire
        # before starting CoCoSDC transfers so it cannot exit SDC command mode mid-sector.
        time.sleep(2.5)
        for drv, needle in [(2, "VOL2"), (3, "VOL3")]:
            sess.send_text_keys(f"DIR {drv}\r")
            ok, mode, scr = sess.wait_text_contains(needle, timeout=15)
            assert ok, f"After DRIVE OFF 1, 'DIR {drv}' did not list {needle}:\n{scr}"
            time.sleep(0.3)

        # Read/write SAVE test on emulated floppy (0) and CoCoSDC HDB volume (2)
        sess.send_text_keys('10 ?"OK"\r')
        time.sleep(0.4)
        sess.send_text_keys('SAVE "0:SAVF0"\r')
        time.sleep(1.5)
        sess.send_text_keys("DIR 0\r")
        ok, mode, scr = sess.wait_text_contains("SAVF0", timeout=15)
        assert ok, f"SAVE 0:SAVF0 missing from DIR 0:\n{scr}"

        time.sleep(2.5)
        sess.send_text_keys('SAVE "2:SAVH2"\r')
        time.sleep(1.5)
        sess.send_text_keys("DIR 2\r")
        ok, mode, scr = sess.wait_text_contains("SAVH2", timeout=15)
        assert ok, f"SAVE 2:SAVH2 missing from DIR 2:\n{scr}"

        # Switch to CoCoSDC DRIVE #1 (vhd1)
        sess.send_text_keys("DRIVE ON\r")
        time.sleep(0.4)
        sess.send_text_keys("DRIVE #1\r")
        time.sleep(0.6)
        sess.send_text_keys("DIR 0\r")
        ok, mode, scr = sess.wait_text_contains("SDC1V0", timeout=15)
        assert ok, f"After 'DRIVE #1', 'DIR 0' did not list SDC1V0:\n{scr}"

        # 80-column GIME text
        sess.send_text_keys("WIDTH 80\r")
        ok, mode, _ = sess.wait_mode_matches(r"GIME TEXT 80x2[45]", timeout=15)
        assert ok, f"'WIDTH 80' did not switch to GIME TEXT 80x24/25 (mode={mode!r})"
    finally:
        sess.close()


if __name__ == "__main__":
    sys.exit(run_standalone("coco3-hdbdos-sdc", test_coco3_hdbdos_sdc))
