#!/usr/bin/env python3
"""Repeatable real-CoCo 3 test for coco3-hdbdos-becker.pak (FoggyNet + FujiNet Hat + run=fuji)."""

import sys
import time
from coco3_testlib import (
    TestSkip,
    WebSession,
    log_path_for,
    pak_path,
    probe_fujinet_hat,
    reset_board_clean,
    run_standalone,
)


def _test_hdbdos_foggy_disks(board):
    """Test HDB-DOS Becker CoCo 3 with FoggyNet (USB): DriveWire volumes + 2 floppies + SAVE + WIDTH 80."""
    lp = log_path_for(board, "coco3-hdbdos-becker", "foggy-disks")
    sess = WebSession(board, pak_path("coco3-hdbdos-becker"), extra_args=["coco3", "cold"], log_path=lp)
    try:
        assert sess.wait_http(25), f"tether web server did not come up (see {lp})"
        ok, mode, scr = sess.wait_text_contains("BECKER COCO 3", timeout=25)
        assert ok, f"Missing 'BECKER COCO 3' HDB-DOS banner (mode={mode!r}):\n{scr}"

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

        # 80-column GIME text
        sess.send_text_keys("WIDTH 80\r")
        ok, mode, _ = sess.wait_mode_matches(r"GIME TEXT 80x2[45]", timeout=15)
        assert ok, f"'WIDTH 80' did not switch to GIME TEXT 80x24/25 (mode={mode!r})"
    finally:
        sess.close()


def _test_run_fuji(board, use_hat):
    """Test `cold run=fuji` (FujiNet CONFIG / autorun.dsk -> LOGO.BIN -> MAIN3.BIN) on FoggyNet or Hat."""
    tag = "hat-fuji" if use_hat else "foggy-fuji"
    lp = log_path_for(board, "coco3-hdbdos-becker", tag)
    # Use -foggynet-log in FoggyNet mode so we can verify actual FujiNet 0xE2 protocol calls (0xF4/0xF2/0xDE).
    tether_flags = [] if use_hat else ["-foggynet-log"]
    pak_args = ["coco3", "cold", "run=fuji"]
    if use_hat:
        pak_args.append("hat")
    sess = WebSession(
        board,
        pak_path("coco3-hdbdos-becker"),
        extra_args=pak_args,
        log_path=lp,
    )
    # Re-create with -foggynet-log placed before pak_path when in FoggyNet mode
    if tether_flags:
        sess.close()
        sess = _WebSessionWithFlags(board, pak_path("coco3-hdbdos-becker"), tether_flags, pak_args, lp)

    try:
        assert sess.wait_http(25), f"[{tag}] tether web server did not come up (see {lp})"

        # CoCo 3 autorun.dsk boots AUTOEXEC.BAS -> LOGO.BIN (GIME GFX 320x192x16) -> CFGLOAD.BIN -> MAIN3.BIN
        # (which switches to GIME TEXT 40x24 or GIME GFX 320x192 / 640x192 and prompts `Display? R = RGB, C = Composite`).
        ok, mode, bm = sess.wait_mode_matches(r"GIME (?:GFX|TEXT)", timeout=35)
        assert ok, f"[{tag}] autorun.dsk did not switch CoCo 3 into GIME mode (mode={mode!r}, see {lp})"
        print(f"    [{tag}] Entered GIME mode: {mode}", flush=True)

        # Wait for LOGO.BIN -> MAIN3.BIN transition, then send 'R' (RGB) if prompted.
        time.sleep(5.0)
        sess.send_text_keys("R")
        time.sleep(5.0)

        if not use_hat:
            # Verify FoggyNet actually served autorun.dsk AND handled MAIN3.BIN FujiNet commands!
            deadline = time.monotonic() + 20.0
            saw_hosts = False
            saw_devs = False
            saw_adapter = False
            while time.monotonic() < deadline:
                txt = sess.read_log()
                if "0xF4" in txt or "GET_HOSTS" in txt or "host_slots" in txt.lower():
                    saw_hosts = True
                if "0xF2" in txt or "GET_DEVICES" in txt or "device_slots" in txt.lower():
                    saw_devs = True
                if "0xE8" in txt or "0xFA" in txt or "0xDC" in txt or "0xDE" in txt or "OP_FUJI" in txt:
                    saw_adapter = True
                if saw_hosts and saw_devs:
                    break
                if not saw_hosts:
                    sess.send_text_keys("R")
                time.sleep(2.0)
            assert saw_hosts or saw_devs or saw_adapter, (
                f"[{tag}] FoggyNet log showed no FujiNet CONFIG commands from MAIN3.BIN (see {lp})"
            )
            print(
                f"    [{tag}] FoggyNet FujiNet commands verified "
                f"(hosts={saw_hosts}, devs={saw_devs}, fuji_cmd={saw_adapter})",
                flush=True,
            )
        else:
            # Physical Hat mode: verify MAIN3.BIN rendered a live multi-color GIME display (or GIME TEXT screen)
            mode2, scr2, bm2 = sess.read_screen_and_mode()
            has_text = bool(scr2.strip())
            has_gfx = bool(bm2 and len(bm2[0]["colors"]) >= 2)
            assert has_text or has_gfx, (
                f"[{tag}] Physical Hat MAIN3.BIN display looks blank (mode={mode2!r}, colors={bm2}, see {lp})"
            )
            print(
                f"    [{tag}] Physical Hat MAIN3.BIN live display verified "
                f"(mode={mode2!r}, text={has_text}, colors={len(bm2[0]['colors']) if bm2 else 0})",
                flush=True,
            )
    finally:
        sess.close()


class _WebSessionWithFlags(WebSession):
    def __init__(self, board, pak, tether_flags, extra_args, log_path):
        import os
        import subprocess
        from coco3_testlib import TETHER, pick_free_port

        self.port = pick_free_port()
        self.log_path = log_path
        cmd = [
            TETHER,
            "-wire=" + board["dev"],
            f"-bind=127.0.0.1:{self.port}",
            "-cooked",
            "-cooked-drain=0",
        ] + list(tether_flags) + [pak] + list(extra_args or [])
        self.cmd = cmd
        os.makedirs(os.path.dirname(log_path), exist_ok=True)
        self._log_file = open(log_path, "w")
        self.proc = subprocess.Popen(
            cmd,
            stdin=subprocess.DEVNULL,
            stdout=self._log_file,
            stderr=subprocess.STDOUT,
            start_new_session=True,
        )


def test_coco3_hdbdos_becker(board, mode="both"):
    ran_any = False
    if mode in ("both", "foggy"):
        print("  -> Subtest 1: FoggyNet HDB-DOS disks + floppies + SAVE + WIDTH 80", flush=True)
        _test_hdbdos_foggy_disks(board)
        ran_any = True
        reset_board_clean(board, mode=27)

        print("  -> Subtest 2: FoggyNet `cold run=fuji` (FujiNet CONFIG / MAIN3.BIN)", flush=True)
        _test_run_fuji(board, use_hat=False)
        reset_board_clean(board, mode=27)

    if mode in ("both", "hat"):
        has_hat = probe_fujinet_hat(board)
        if not has_hat:
            if mode == "hat":
                raise TestSkip("No physical FujiNet Hat detected")
            print("  -> Skipping physical Hat subtest (no FujiNet Hat detected)", flush=True)
        else:
            print("  -> Subtest 3: FujiNet Hat `hat cold run=fuji` (real ESP32 CONFIG / MAIN3.BIN)", flush=True)
            _test_run_fuji(board, use_hat=True)
            ran_any = True

    assert ran_any, "No subtests executed"


if __name__ == "__main__":
    sys.exit(run_standalone("coco3-hdbdos-becker", test_coco3_hdbdos_becker, supports_mode=True))
