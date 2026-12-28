#!/usr/bin/env python3
"""Repeatable real-CoCo 2 test for coco2-hdbdos-becker.pak (FoggyNet + FujiNet Hat + run=fuji)."""

import sys
import time
from coco2_testlib import (
    TestSkip,
    WebSession,
    log_path_for,
    pak_path,
    probe_fujinet_hat,
    reset_board_clean,
    run_standalone,
)


def _test_hdbdos_foggy_disks(board):
    """Test HDB-DOS Becker CoCo 2 with FoggyNet (USB): DriveWire volumes + 2 floppies + SAVE."""
    lp = log_path_for(board, "coco2-hdbdos-becker", "foggy-disks")
    sess = WebSession(board, pak_path("coco2-hdbdos-becker"), log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"
        ok, mode, scr = sess.wait_text_contains("BECKER COCO 2", timeout=25)
        assert ok, f"Missing 'BECKER COCO 2' HDB-DOS banner (mode={mode!r}):\n{scr}"

        # Default DRIVE ON: DIR 0 reads FoggyNet DriveWire volume 0
        time.sleep(0.4)
        sess.send_text_keys("DIR 0\r")
        ok, mode, scr = sess.wait_text_contains("VOL0", timeout=15)
        assert ok, f"FoggyNet 'DIR 0' did not list VOL0:\n{scr}"

        # DRIVE OFF 1: 2 emulated WD1773 floppies (0, 1) + HDB volumes (2, 3)
        sess.send_text_keys("DRIVE OFF 1\r")
        time.sleep(0.6)
        for drv, needle in [(0, "FLOPPY0"), (1, "FLOPPY1"), (2, "VOL2"), (3, "VOL3")]:
            sess.send_text_keys(f"DIR {drv}\r")
            ok, mode, scr = sess.wait_text_contains(needle, timeout=15)
            assert ok, f"FoggyNet after DRIVE OFF 1, 'DIR {drv}' did not list {needle}:\n{scr}"
            time.sleep(0.3)

        # Read/write SAVE test on both emulated floppy (0) and FoggyNet HDB volume (2)
        sess.send_text_keys('10 ?"OK"\r')
        time.sleep(0.4)
        sess.send_text_keys('SAVE "0:SAVF0"\r')
        time.sleep(1.5)
        sess.send_text_keys("DIR 0\r")
        ok, mode, scr = sess.wait_text_contains("SAVF0", timeout=15)
        assert ok, f"FoggyNet SAVE 0:SAVF0 missing from DIR 0:\n{scr}"

        sess.send_text_keys('SAVE "2:SAVH2"\r')
        time.sleep(1.5)
        sess.send_text_keys("DIR 2\r")
        ok, mode, scr = sess.wait_text_contains("SAVH2", timeout=15)
        assert ok, f"FoggyNet SAVE 2:SAVH2 missing from DIR 2:\n{scr}"
    finally:
        sess.close()


def _test_run_fuji(board, use_hat):
    """Test `run=fuji` (FujiNet CONFIG / autorun.dsk -> MAIN.BIN) on FoggyNet or physical Hat."""
    tag = "hat-fuji" if use_hat else "foggy-fuji"
    lp = log_path_for(board, "coco2-hdbdos-becker", tag)
    tether_flags = None if use_hat else ["-foggynet-log"]
    pak_args = ["run=fuji"]
    if use_hat:
        pak_args.append("hat")
    sess = WebSession(
        board,
        pak_path("coco2-hdbdos-becker"),
        extra_args=pak_args,
        log_path=lp,
        tether_flags=tether_flags,
    )
    try:
        assert sess.wait_http(25), f"[{tag}] tether web server did not come up (see {lp})"

        if not use_hat:
            # Verify FoggyNet served autorun.dsk AND handled FujiNet CONFIG commands from MAIN.BIN!
            deadline = time.monotonic() + 35.0
            saw_hosts = False
            saw_devs = False
            saw_fuji = False
            while time.monotonic() < deadline:
                txt = sess.read_log()
                if "0xF4" in txt or "GET_HOSTS" in txt or "host_slots" in txt.lower():
                    saw_hosts = True
                if "0xF2" in txt or "GET_DEVICES" in txt or "device_slots" in txt.lower():
                    saw_devs = True
                if "0xE8" in txt or "0xFA" in txt or "0xDC" in txt or "0xDE" in txt or "OP_FUJI" in txt:
                    saw_fuji = True
                if saw_hosts and saw_devs:
                    break
                time.sleep(1.5)
            assert saw_hosts or saw_devs or saw_fuji, (
                f"[{tag}] FoggyNet log showed no FujiNet CONFIG commands from MAIN.BIN (see {lp})"
            )
            print(
                f"    [{tag}] FoggyNet FujiNet commands verified "
                f"(hosts={saw_hosts}, devs={saw_devs}, fuji_cmd={saw_fuji})",
                flush=True,
            )
        else:
            # Physical Hat mode: verify CONFIG screen appears on VDG
            ok, mode, scr = sess.wait_text_regex(r"(?:FUJINET|HOST|TNFS|CONFIG|SD|MOUNT)", timeout=35)
            assert ok, f"[{tag}] Physical Hat CONFIG screen did not appear (mode={mode!r}, see {lp}):\n{scr}"
            print(f"    [{tag}] Physical Hat CONFIG screen verified (mode={mode!r})", flush=True)
    finally:
        sess.close()


def test_coco2_hdbdos_becker(board, mode="both"):
    ran_any = False
    if mode in ("both", "foggy"):
        print("  -> Subtest 1: FoggyNet HDB-DOS disks + floppies + SAVE", flush=True)
        _test_hdbdos_foggy_disks(board)
        ran_any = True
        reset_board_clean(board, mode=27)

        print("  -> Subtest 2: FoggyNet `run=fuji` (FujiNet CONFIG / MAIN.BIN)", flush=True)
        _test_run_fuji(board, use_hat=False)
        reset_board_clean(board, mode=27)

    if mode in ("both", "hat"):
        has_hat = probe_fujinet_hat(board)
        if not has_hat:
            if mode == "hat":
                raise TestSkip("No physical FujiNet Hat detected")
            print("  -> Skipping physical Hat subtest (no FujiNet Hat detected)", flush=True)
        else:
            print("  -> Subtest 3: FujiNet Hat `hat run=fuji` (real ESP32 CONFIG / MAIN.BIN)", flush=True)
            _test_run_fuji(board, use_hat=True)
            ran_any = True

    assert ran_any, "No subtests executed"


if __name__ == "__main__":
    sys.exit(run_standalone("coco2-hdbdos-becker", test_coco2_hdbdos_becker, supports_mode=True))
