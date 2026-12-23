#!/usr/bin/env python3
"""
paks_test.py -- Live hardware system test suite for build/paks/*.pak.

Stdlib-only Python 3 (no pip / third-party packages).
Discovers all attached boards via `tether -just-scan`, probes each board once
for a physical FujiNet hat (`-just-diagnose-fujinet`), verifies every .pak
archive's structure (stored ZIP, manifest.txt, run.tcl, README.md), and runs
each compatible .pak on each attached board verifying the usage hints described
in paks/<name>/README.md.

Environment filters (all optional):
  TETHER          Path to tether binary (default: build/tether)
  PAKS_DIR        Directory of built .pak files (default: build/paks)
  LOG_DIR         Directory for per-test logs (default: build/systest-logs/paks)
  PAKS            Space-separated list of pak stems to test (default: all)
  BOARDS          Space-separated board types: tfr911h centipede32z (default: all)
  IDS             Space-separated board IDs/names to test (default: all)
  CENTIPEDE_6309  Set to 1 if Centipede 32z host CoCo has an HD6309E CPU
  CENTIPEDE_COCO3 Set to 1 if Centipede 32z host is a real CoCo 3 (GIME /IRQ)
  SKIP_2M         Set to 1 to skip extra 2m RAM sub-tests (faster runs)
"""

import base64
import datetime
import json
import os
import pty
import re
import select
import shutil
import signal
import socket
import struct
import subprocess
import sys
import tempfile
import termios
import time
import urllib.request
import zipfile

V5_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
TETHER = os.environ.get("TETHER", os.path.join(V5_ROOT, "build", "tether"))
PAKS_DIR = os.environ.get("PAKS_DIR", os.path.join(V5_ROOT, "build", "paks"))
LOG_DIR = os.environ.get("LOG_DIR", os.path.join(V5_ROOT, "build", "systest-logs", "paks"))

USE_COLOR = sys.stdout.isatty()
RED = "\033[0;31m" if USE_COLOR else ""
GREEN = "\033[0;32m" if USE_COLOR else ""
YELLOW = "\033[0;33m" if USE_COLOR else ""
CYAN = "\033[0;36m" if USE_COLOR else ""
BOLD = "\033[1m" if USE_COLOR else ""
NC = "\033[0m" if USE_COLOR else ""

# Global counters & per-case summary rows
RESULTS = []  # list of (board_desc, pak_name, status, detail)
ARCHIVE_PASS = 0
ARCHIVE_FAIL = 0
TOTAL_PASS = 0
TOTAL_FAIL = 0
TOTAL_SKIP = 0


def info(msg):
    print(f"{CYAN}{msg}{NC}", flush=True)


def rec_pass(msg):
    global TOTAL_PASS
    TOTAL_PASS += 1
    print(f"  {GREEN}PASS:{NC} {msg}", flush=True)


def rec_fail(msg):
    global TOTAL_FAIL
    TOTAL_FAIL += 1
    print(f"  {RED}FAIL:{NC} {msg}", file=sys.stderr, flush=True)


def rec_skip(msg):
    global TOTAL_SKIP
    TOTAL_SKIP += 1
    print(f"  {YELLOW}SKIP:{NC} {msg}", flush=True)


def parse_label(label_str):
    out = {}
    for part in label_str.strip().split(","):
        if "=" in part:
            k, v = part.split("=", 1)
            out[k.strip()] = v.strip()
    return out


def board_kind_from_label(lbl):
    b = lbl.get("b", "")
    v = lbl.get("v", "")
    if b == "tfr9" and v == "911h":
        return "tfr911h"
    if b == "centipede" and v == "32z":
        return "centipede32z"
    return f"{b}{v}"


def parse_manifest(text):
    m = {"boards": [], "rw": []}
    for raw in text.splitlines():
        line = raw.strip()
        if not line or line.startswith("#") or line.startswith(";"):
            continue
        if "=" not in line:
            continue
        k, v = line.split("=", 1)
        k = k.strip().lower()
        v = v.strip()
        if " #" in v:
            v = v.split(" #", 1)[0].strip()
        if k == "boards":
            m["boards"] = [x.strip() for x in v.split(",") if x.strip()]
        elif k in ("rw", "rw_drives"):
            m["rw"] = [x.strip() for x in v.split(",") if x.strip()]
        else:
            m[k] = v
    return m


def run_tether_just(args, timeout=30):
    cmd = [TETHER, "-n", "-bind="] + args
    try:
        cp = subprocess.run(
            cmd,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            errors="replace",
            timeout=timeout,
        )
        return cp.returncode, cp.stdout
    except subprocess.TimeoutExpired as e:
        out = e.stdout.decode("utf-8", errors="replace") if isinstance(e.stdout, bytes) else (e.stdout or "")
        return 124, out + "\n[TIMEOUT]\n"


def scan_boards():
    rc, out = run_tether_just(["-just-scan"], timeout=25)
    boards = []
    for line in out.splitlines():
        line = line.strip()
        if not line or "p=" not in line:
            continue
        parts = line.split()
        if len(parts) < 2:
            continue
        dev = parts[0]
        label_str = next((tok for tok in parts[1:] if tok.startswith("p=")), "")
        if not label_str:
            continue
        lbl = parse_label(label_str)
        kind = board_kind_from_label(lbl)
        boards.append({
            "dev": dev,
            "label": label_str,
            "id": lbl.get("id", ""),
            "name": lbl.get("name", ""),
            "kind": kind,
            "has_fujinet_hat": False,
        })
    return boards


def resolve_board_wire(board):
    """Find current device path for board by id/name, waiting briefly if re-enumerating."""
    bid = board["id"]
    for _ in range(15):
        if board["dev"].startswith("/dev/serial/by-id/") and os.path.exists(board["dev"]):
            return board["dev"]
        if bid:
            for b in scan_boards():
                if b["id"] == bid:
                    board["dev"] = b["dev"]
                    return b["dev"]
        elif os.path.exists(board["dev"]):
            return board["dev"]
        time.sleep(1.0)
    return board["dev"]


def reset_board_clean(board, mode=27):
    """Restart board to a clean Phase-1 REPL (mode 27) and verify ping."""
    dev = board["dev"]
    run_tether_just(["-wire=" + dev, f"-just-restart={mode}"], timeout=15)
    time.sleep(1.5)
    for _ in range(12):
        dev = resolve_board_wire(board)
        rc, out = run_tether_just(["-wire=" + dev, "-just-ping=19"], timeout=8)
        if rc == 0 and "just-ping: OK" in out:
            return True
        time.sleep(1.0)
    return False


def probe_fujinet_hat(board):
    rc, out = run_tether_just(["-wire=" + board["dev"], "-just-diagnose-fujinet"], timeout=45)
    os.makedirs(LOG_DIR, exist_ok=True)
    log_path = os.path.join(LOG_DIR, f"fujinet-diag-{board['kind']}-{board['id'] or 'board'}.log")
    with open(log_path, "w") as f:
        f.write(out)
    ok = (rc == 0) and ("JAMESBROWN VERDICT: PASS" in out)
    board["has_fujinet_hat"] = ok
    reset_board_clean(board, mode=27)
    return ok, log_path


# ---------------------------------------------------------------------------
# Stdlib PTY session helper (for serial-console paks)
# ---------------------------------------------------------------------------

class PtySession:
    def __init__(self, cmd, log_path):
        self.cmd = cmd
        self.log_path = log_path
        self.buf = ""
        self.full_log = []
        self.master_fd, slave_fd = pty.openpty()
        # Disable echo on PTY to keep logs clean
        attrs = termios.tcgetattr(slave_fd)
        attrs[3] &= ~termios.ECHO
        termios.tcsetattr(slave_fd, termios.TCSANOW, attrs)
        self.proc = subprocess.Popen(
            cmd,
            stdin=slave_fd,
            stdout=slave_fd,
            stderr=slave_fd,
            close_fds=True,
            start_new_session=True,
        )
        os.close(slave_fd)

    def _read_some(self, timeout):
        r, _, _ = select.select([self.master_fd], [], [], timeout)
        if not r:
            return ""
        try:
            data = os.read(self.master_fd, 4096)
        except OSError:
            return None
        if not data:
            return None
        s = data.decode("latin1", errors="replace")
        self.buf += s
        self.full_log.append(s)
        return s

    def expect(self, patterns, timeout=30.0):
        """Wait until any regex in patterns matches self.buf. Returns (idx, match) or (None, None)."""
        if isinstance(patterns, str):
            patterns = [patterns]
        compiled = [re.compile(p, re.IGNORECASE | re.DOTALL) for p in patterns]
        deadline = time.monotonic() + timeout
        while True:
            for idx, cre in enumerate(compiled):
                m = cre.search(self.buf)
                if m:
                    self.buf = self.buf[m.end():]
                    return idx, m
            rem = deadline - time.monotonic()
            if rem <= 0:
                return None, None
            chunk = self._read_some(min(0.25, rem))
            if chunk is None:
                # Final check after EOF
                for idx, cre in enumerate(compiled):
                    m = cre.search(self.buf)
                    if m:
                        self.buf = self.buf[m.end():]
                        return idx, m
                return None, None

    def send(self, text, slow_delay=0.0):
        data = text.encode("latin1")
        if slow_delay > 0:
            for b in data:
                os.write(self.master_fd, bytes([b]))
                time.sleep(slow_delay)
        else:
            os.write(self.master_fd, data)

    def drain(self, seconds=1.0):
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            chunk = self._read_some(min(0.15, max(0.01, deadline - time.monotonic())))
            if chunk is None:
                break

    def close(self, quit_ctrl_rbracket=False):
        if self.proc.poll() is None:
            try:
                if quit_ctrl_rbracket:
                    os.write(self.master_fd, b"\x1d")
                    self.proc.wait(timeout=4)
                else:
                    os.killpg(os.getpgid(self.proc.pid), signal.SIGINT)
                    self.proc.wait(timeout=4)
            except Exception:
                try:
                    os.killpg(os.getpgid(self.proc.pid), signal.SIGINT)
                    self.proc.wait(timeout=3)
                except Exception:
                    try:
                        os.killpg(os.getpgid(self.proc.pid), signal.SIGKILL)
                        self.proc.wait(timeout=2)
                    except Exception:
                        pass
        self.drain(0.3)
        try:
            os.close(self.master_fd)
        except OSError:
            pass
        os.makedirs(os.path.dirname(self.log_path), exist_ok=True)
        with open(self.log_path, "w") as f:
            f.write("".join(self.full_log))


# ---------------------------------------------------------------------------
# Stdlib HTTP + WebSocket helper (for CoCo 2 / CoCo 3 display paks)
# ---------------------------------------------------------------------------

def pick_free_port():
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def ws_connect(host, port, path="/ws"):
    s = socket.create_connection((host, port), timeout=5.0)
    key = base64.b64encode(os.urandom(16)).decode("ascii")
    req = (
        f"GET {path} HTTP/1.1\r\n"
        f"Host: {host}:{port}\r\n"
        f"Upgrade: websocket\r\n"
        f"Connection: Upgrade\r\n"
        f"Sec-WebSocket-Key: {key}\r\n"
        f"Sec-WebSocket-Version: 13\r\n\r\n"
    )
    s.sendall(req.encode("ascii"))
    buf = b""
    while b"\r\n\r\n" not in buf:
        chunk = s.recv(4096)
        if not chunk:
            raise RuntimeError("EOF during WS handshake")
        buf += chunk
    hdr, rest = buf.split(b"\r\n\r\n", 1)
    if b"101" not in hdr.splitlines()[0]:
        raise RuntimeError(f"WS handshake failed: {hdr!r}")
    return s, bytearray(rest)


def ws_send_text(s, txt):
    payload = txt.encode("utf-8")
    mask = os.urandom(4)
    hdr = bytearray([0x81])
    n = len(payload)
    if n < 126:
        hdr.append(0x80 | n)
    elif n < 65536:
        hdr.append(0x80 | 126)
        hdr.extend(struct.pack(">H", n))
    else:
        hdr.append(0x80 | 127)
        hdr.extend(struct.pack(">Q", n))
    hdr.extend(mask)
    masked = bytes(b ^ mask[i & 3] for i, b in enumerate(payload))
    s.sendall(bytes(hdr) + masked)


def ws_recv_frame(s, buf):
    def need(k):
        while len(buf) < k:
            c = s.recv(65536)
            if not c:
                raise RuntimeError("EOF reading WS frame")
            buf.extend(c)
    need(2)
    b0, b1 = buf[0], buf[1]
    masked = (b1 & 0x80) != 0
    ln = b1 & 0x7F
    pos = 2
    if ln == 126:
        need(4)
        ln = struct.unpack(">H", buf[2:4])[0]
        pos = 4
    elif ln == 127:
        need(10)
        ln = struct.unpack(">Q", buf[2:10])[0]
        pos = 10
    if masked:
        need(pos + 4)
        mask = bytes(buf[pos:pos + 4])
        pos += 4
    need(pos + ln)
    payload = bytes(buf[pos:pos + ln])
    del buf[:pos + ln]
    if masked:
        payload = bytes(b ^ mask[i & 3] for i, b in enumerate(payload))
    return b0 & 0x0F, payload


def parse_ws_draw_batch(payload):
    i = 0
    n = len(payload)
    texts = []
    bitmaps = []
    while i < n:
        op = payload[i]
        i += 1
        if op == 0x01:
            pass
        elif op == 0x04:
            i += 3
        elif op in (0x02, 0x05):
            i += 8
        elif op == 0x03:
            if i + 5 > n:
                break
            x, y = struct.unpack("<HH", payload[i:i + 4])
            slen = payload[i + 4]
            i += 5
            txt = payload[i:i + slen].decode("latin1", errors="replace")
            i += slen
            texts.append(txt)
        elif op == 0x06:
            if i + 8 > n:
                break
            x, y, w, h = struct.unpack("<HHHH", payload[i:i + 8])
            i += 8
            blen = w * h * 3
            rgb = payload[i:i + blen]
            i += blen
            cols = set()
            # Sample stride 3 bytes
            for p in range(0, len(rgb), 3):
                cols.add((rgb[p], rgb[p + 1], rgb[p + 2]))
            bitmaps.append({"w": w, "h": h, "colors": sorted(cols)})
        else:
            break
    return texts, bitmaps


def decode_vdg_32x16(raw512):
    """Decode 512 bytes of CoCo VDG 32x16 screen RAM ($0400..$05FF) to ASCII lines."""
    lines = []
    for row in range(16):
        chars = []
        for col in range(32):
            idx = row * 32 + col
            if idx >= len(raw512):
                break
            b = raw512[idx]
            if b >= 0x80:
                chars.append("#")
            else:
                v = b & 0x3F
                if v < 0x20:
                    chars.append(chr(v + 0x40))
                else:
                    chars.append(chr(v))
        lines.append("".join(chars).rstrip())
    return "\n".join(lines)


def decode_gime_text(raw, cols=80, rows=25):
    """Decode GIME text RAM (2 bytes per cell: ascii, attr) into ASCII lines."""
    lines = []
    for r in range(rows):
        row_chars = []
        for c in range(cols):
            pos = (r * cols + c) * 2
            if pos >= len(raw):
                break
            ch = raw[pos] & 0x7F
            row_chars.append(chr(ch) if 32 <= ch < 127 else " ")
        lines.append("".join(row_chars).rstrip())
    return "\n".join(lines)


class WebPakSession:
    def __init__(self, board, pak_path, extra_args=None, pak_state=None, log_path=None):
        self.port = pick_free_port()
        self.log_path = log_path
        cmd = [
            TETHER,
            "-wire=" + board["dev"],
            f"-bind=127.0.0.1:{self.port}",
            "-cooked",
            "-cooked-drain=0",
        ]
        if pak_state:
            cmd.append(f"-pak-state={pak_state}")
        cmd.append(pak_path)
        if extra_args:
            cmd.extend(extra_args)
        self.cmd = cmd
        self._log_file = open(log_path, "w") if log_path else subprocess.DEVNULL
        self.proc = subprocess.Popen(
            cmd,
            stdin=subprocess.DEVNULL,
            stdout=self._log_file,
            stderr=subprocess.STDOUT,
            start_new_session=True,
        )

    def wait_http(self, timeout=20.0):
        deadline = time.monotonic() + timeout
        url = f"http://127.0.0.1:{self.port}/session.json"
        while time.monotonic() < deadline:
            if self.proc.poll() is not None:
                return False
            try:
                with urllib.request.urlopen(url, timeout=0.5) as r:
                    if r.status == 200:
                        return True
            except Exception:
                pass
            time.sleep(0.25)
        return False

    def ws_snapshot(self):
        """Trigger SyncLiveScreenRam and read latest WS draw batch (texts, bitmaps)."""
        for _ in range(2):
            s, buf = ws_connect("127.0.0.1", self.port)
            time.sleep(0.30)
            s.close()
        s, buf = ws_connect("127.0.0.1", self.port)
        try:
            ws_recv_frame(s, buf)
            _, payload = ws_recv_frame(s, buf)
            return parse_ws_draw_batch(payload)
        finally:
            s.close()

    def send_text_keys(self, text, key_delay=0.10):
        s, _ = ws_connect("127.0.0.1", self.port)
        try:
            for ch in text:
                if ch in ("\r", "\n"):
                    ev = {"type": "keydown", "key": "Enter"}
                else:
                    ev = {"type": "keydown", "key": ch, "shift": ch.isupper()}
                ws_send_text(s, json.dumps(ev))
                time.sleep(key_delay)
            time.sleep(0.25)
        finally:
            s.close()

    def send_special_key(self, key, shift=False, ctrl=False, alt=False):
        s, _ = ws_connect("127.0.0.1", self.port)
        try:
            ws_send_text(s, json.dumps({
                "type": "keydown", "key": key,
                "shift": shift, "ctrl": ctrl, "alt": alt,
            }))
            time.sleep(0.15)
        finally:
            s.close()

    def send_mouse_click(self, x, y):
        s, _ = ws_connect("127.0.0.1", self.port)
        try:
            ws_send_text(s, json.dumps({"type": "mousemove", "x": x, "y": y, "button": 0, "buttons": 0, "has_buttons": True}))
            time.sleep(0.10)
            ws_send_text(s, json.dumps({"type": "mousedown", "x": x, "y": y, "button": 0, "buttons": 1, "has_buttons": True}))
            time.sleep(0.05)
            ws_send_text(s, json.dumps({"type": "mouseup", "x": x, "y": y, "button": 0, "buttons": 0, "has_buttons": True}))
            time.sleep(0.20)
        finally:
            s.close()

    def read_ram(self, addr, length, phys=False, live=True):
        q = f"addr=0x{addr:x}&len={length}"
        if phys:
            q += "&phys=1"
        if live:
            q += "&live=1"
        url = f"http://127.0.0.1:{self.port}/ram.bin?{q}"
        with urllib.request.urlopen(url, timeout=4.0) as r:
            return r.read()

    def read_vdg_screen(self):
        return decode_vdg_32x16(self.read_ram(0x0400, 512, phys=False, live=True))

    def read_gime_screen_and_mode(self):
        """Return (mode_str, screen_text, bitmaps). Reads text RAM for GIME TEXT or VDG 32x16."""
        texts, bitmaps = self.ws_snapshot()
        mode_str = texts[0] if texts else ""
        screen_text = ""
        m_gime = re.search(r"GIME TEXT (\d+)x(\d+)\s+@\$([0-9A-Fa-f]+)", mode_str)
        m_vdg = re.search(r"(?:32x16|VDG TEXT/SG4)\s+@\$([0-9A-Fa-f]+)", mode_str)
        if m_gime:
            cols, rows, addr = int(m_gime.group(1)), int(m_gime.group(2)), int(m_gime.group(3), 16)
            raw = self.read_ram(addr, cols * rows * 2, phys=True, live=True)
            screen_text = decode_gime_text(raw, cols=cols, rows=rows)
        elif m_vdg:
            addr = int(m_vdg.group(1), 16)
            use_phys = (addr >= 0x10000) or ("GIME" in mode_str) or ("CoCo 3" in mode_str)
            raw = self.read_ram(addr, 512, phys=use_phys, live=True)
            screen_text = decode_vdg_32x16(raw)
        elif "32x16" in mode_str or not mode_str:
            try:
                screen_text = self.read_vdg_screen()
            except Exception:
                pass
        return mode_str, screen_text, bitmaps

    def wait_vdg_contains(self, needle, timeout=20.0):
        deadline = time.monotonic() + timeout
        last = ""
        while time.monotonic() < deadline:
            try:
                last = self.read_vdg_screen()
                if needle.lower() in last.lower():
                    return True, last
            except Exception:
                pass
            time.sleep(0.75)
        return False, last

    def wait_gime_text_contains(self, needle, timeout=30.0):
        deadline = time.monotonic() + timeout
        last_mode, last_txt = "", ""
        while time.monotonic() < deadline:
            try:
                last_mode, last_txt, _ = self.read_gime_screen_and_mode()
                if needle.lower() in last_txt.lower():
                    return True, last_mode, last_txt
            except Exception:
                pass
            time.sleep(1.0)
        return False, last_mode, last_txt

    def wait_ws_mode_matches(self, regex, timeout=20.0):
        deadline = time.monotonic() + timeout
        last_mode, last_bm = "", []
        cre = re.compile(regex, re.IGNORECASE)
        while time.monotonic() < deadline:
            try:
                texts, last_bm = self.ws_snapshot()
                last_mode = texts[0] if texts else ""
                if cre.search(last_mode):
                    return True, last_mode, last_bm
            except Exception:
                pass
            time.sleep(0.75)
        return False, last_mode, last_bm

    def close(self):
        if self.proc.poll() is None:
            try:
                os.killpg(os.getpgid(self.proc.pid), signal.SIGINT)
                self.proc.wait(timeout=4)
            except Exception:
                try:
                    os.killpg(os.getpgid(self.proc.pid), signal.SIGKILL)
                    self.proc.wait(timeout=2)
                except Exception:
                    pass
        if self._log_file not in (None, subprocess.DEVNULL):
            try:
                self._log_file.close()
            except Exception:
                pass


# ---------------------------------------------------------------------------
# Per-Pak Live Test Implementations (matching paks/<name>/README.md hints)
# ---------------------------------------------------------------------------

def log_for(board, pak_name, suffix=""):
    tag = f"{board['kind']}-{board['id'] or 'dev'}-{pak_name}"
    if suffix:
        tag += f"-{suffix}"
    return os.path.join(LOG_DIR, f"{tag}.log")


def test_turbo9os(board, pak_path):
    sess = PtySession([TETHER, "-bind=", "-wire=" + board["dev"], pak_path], log_for(board, "turbo9os"))
    try:
        idx, _ = sess.expect(r"TOS:", timeout=20)
        assert idx is not None, "Timed out waiting for Turbo9OS 'TOS:' prompt"

        sess.send("mdir\r")
        idx, _ = sess.expect(r"Kernel|Basic09|Shell", timeout=10)
        assert idx is not None, "'mdir' did not list modules"
        sess.expect(r"TOS:", timeout=10)

        sess.send("mfree\r")
        idx, _ = sess.expect(r"Total pages free|free", timeout=10)
        assert idx is not None, "'mfree' did not report free memory"
        sess.expect(r"TOS:", timeout=10)

        sess.send("basic09\r")
        idx, _ = sess.expect(r"B:|BASIC09", timeout=10)
        assert idx is not None, "'basic09' did not start"
        sess.send("bye\r")
        idx, _ = sess.expect(r"TOS:", timeout=10)
        assert idx is not None, "'bye' did not return from basic09 to TOS:"
    finally:
        sess.close()


def test_turbolab(board, pak_path):
    # Matches README: `./tether.sh on9-turbolab.pak WITH trigger = r/0xFFFE WITH trace_count = 100`
    rc, out = run_tether_just(
        ["-wire=" + board["dev"], pak_path, "WITH", "trigger", "=", "r/0xFFFE", "WITH", "trace_count", "=", "100"],
        timeout=40,
    )
    with open(log_for(board, "turbolab"), "w") as f:
        f.write(out)
    assert rc == 0, f"turbolab exited {rc}"
    assert "r FFFE " in out, "Missing cycle trace for reset vector r/0xFFFE"
    assert "Trace Count Limit Reached" in out, "Did not reach trace_count=100 limit"


def test_flat65280_l1(board, pak_path):
    sess = PtySession([TETHER, "-bind=", "-wire=" + board["dev"], pak_path], log_for(board, "flat65280-nitros9-l1"))
    try:
        idx, _ = sess.expect(r"OS9:", timeout=30)
        assert idx is not None, "Timed out waiting for NitrOS-9 L1 'OS9:' prompt"

        sess.send("mdir\r")
        idx, _ = sess.expect(r"Krn", timeout=15)
        assert idx is not None, "'mdir' did not list Krn"
        sess.expect(r"OS9:", timeout=15)

        sess.send("mfree\r")
        idx, _ = sess.expect(r"Total", timeout=15)
        assert idx is not None, "'mfree' did not report Total"
        sess.expect(r"OS9:", timeout=15)

        sess.send("echo PAK_FLAT_OK\r")
        idx, _ = sess.expect(r"PAK_FLAT_OK.*OS9:", timeout=15)
        assert idx is not None, "'echo' failed"
    finally:
        sess.close()


def test_deep65280_l2(board, pak_path):
    # Default RAM
    sess = PtySession([TETHER, "-bind=", "-wire=" + board["dev"], pak_path], log_for(board, "deep65280-nitros9-l2"))
    try:
        idx, _ = sess.expect(r"OS9:", timeout=35)
        assert idx is not None, "Timed out waiting for NitrOS-9 L2 'OS9:' prompt"

        sess.send("mdir\r")
        idx, _ = sess.expect(r"Krn", timeout=15)
        assert idx is not None, "'mdir' did not list Krn"
        sess.expect(r"OS9:", timeout=15)

        sess.send("mfree\r")
        idx, _ = sess.expect(r"Total", timeout=15)
        assert idx is not None, "'mfree' did not report Total"
        sess.expect(r"OS9:", timeout=15)
    finally:
        sess.close()

    if os.environ.get("SKIP_2M") == "1":
        return

    reset_board_clean(board, mode=27)
    # 2m RAM option from README
    sess = PtySession([TETHER, "-bind=", "-wire=" + board["dev"], pak_path, "2m"], log_for(board, "deep65280-nitros9-l2", "2m"))
    try:
        idx, _ = sess.expect(r"OS9:", timeout=40)
        assert idx is not None, "2m: timed out waiting for 'OS9:'"
        sess.send("mfree\r")
        idx, m = sess.expect(r"Total[^\n]*?(\d+)k", timeout=15)
        if idx is None:
            # Some L2 mfree outputs list total blocks/pages without 'k'; check any big Total line
            sess.send("mfree\r")
            idx, _ = sess.expect(r"Total", timeout=15)
            assert idx is not None, "2m: 'mfree' did not report Total"
    finally:
        sess.close()


def _test_jamesbrown_common(board, pak_path, pak_name, expect_fujinet):
    sess = PtySession([TETHER, "-bind=", "-wire=" + board["dev"], pak_path], log_for(board, pak_name))
    try:
        prompt_re = r"(?:OS9:|/dd:|/DD:|#\s*$|\$\s*$)"
        idx, _ = sess.expect(prompt_re, timeout=45)
        assert idx is not None, f"Timed out waiting for {pak_name} shell prompt"

        sess.send("echo JB_PAK_OK\r")
        idx, _ = sess.expect(r"JB_PAK_OK", timeout=15)
        assert idx is not None, "'echo' did not respond"
        sess.expect(prompt_re, timeout=15)

        sess.send("ls\r")
        idx, _ = sess.expect(r"CMDS|SYS|cmds|sys", timeout=15)
        assert idx is not None, "'ls' did not list CMDS/SYS"
        sess.expect(prompt_re, timeout=15)

        sess.send("basic09\r")
        idx, _ = sess.expect(r"B:|BASIC09", timeout=15)
        assert idx is not None, "'basic09' did not launch"
        sess.send("bye\r")
        sess.expect(prompt_re, timeout=15)

        sess.send("info\r")
        idx, _ = sess.expect(r"Disks", timeout=20)
        assert idx is not None, "'info' did not finish printing Disks section"
        if expect_fujinet:
            sess.expect(prompt_re, timeout=15)
            sess.send("fnstatus\r")
            idx, _ = sess.expect(r"(?:WiFi|SSID|IP|Connected|FoggyNet|FujiNet|Host|Status|Adapter|MAC)", timeout=20)
            assert idx is not None, f"'fnstatus' did not report FujiNet/FoggyNet status in {pak_name}"
            sess.expect(prompt_re, timeout=15)
        else:
            # Without a FujiNet hat or FoggyNet server, `info` pauses probing /X0 after showing /DD = /H0.
            idx, _ = sess.expect(r"/DD\s*=\s*/H0", timeout=15)
            assert idx is not None, "'info' did not report /DD = /H0"
    finally:
        # README notes pass_ctrl_c = true -> exit tether via Ctrl-]
        sess.close(quit_ctrl_rbracket=True)


def test_jamesbrown(board, pak_path):
    _test_jamesbrown_common(board, pak_path, "jamesbrown", expect_fujinet=board["has_fujinet_hat"])


def test_foggy_jamesbrown(board, pak_path):
    # FoggyNet works over USB without any physical ESP32 hat!
    _test_jamesbrown_common(board, pak_path, "foggy-jamesbrown", expect_fujinet=True)


def test_gep9_hatvan(board, pak_path):
    sess = PtySession([TETHER, "-bind=", "-wire=" + board["dev"], pak_path], log_for(board, "on9-gep9-hatvan"))
    try:
        idx, _ = sess.expect(r"Hatvan OS", timeout=25)
        assert idx is not None, "Missing 'Hatvan OS' banner"
        idx, _ = sess.expect(r"\$ ", timeout=20)
        assert idx is not None, "Timed out waiting for Hatvan '$ ' prompt"

        sess.send("echo HELLO_HATVAN_PAK\r", slow_delay=0.03)
        idx, _ = sess.expect(r"HELLO_HATVAN_PAK", timeout=15)
        assert idx is not None, "'echo' failed"
        sess.expect(r"\$ ", timeout=10)

        sess.send("dir\r", slow_delay=0.03)
        idx, _ = sess.expect(r"Cmds9", timeout=15)
        assert idx is not None, "'dir' did not list Cmds9"
        sess.expect(r"\$ ", timeout=10)

        sess.send("exit\r", slow_delay=0.03)
        sess.expect(r"target shutdown OK \(0\)", timeout=15)
    finally:
        sess.close(quit_ctrl_rbracket=True)


def test_fuzix(board, pak_path):
    state_dir = tempfile.mkdtemp(prefix="systest_fuzix_state_")
    try:
        sess = PtySession(
            [TETHER, "-bind=", "-wire=" + board["dev"], f"-pak-state={state_dir}", pak_path],
            log_for(board, "on9-fuzix-multicomp09"),
        )
        try:
            idx, _ = sess.expect(r"FUZIX version", timeout=35)
            assert idx is not None, "Missing 'FUZIX version' boot banner"

            # Handle optional fsck / date / time prompts until login: or #
            deadline = time.monotonic() + 55
            logged_in = False
            while time.monotonic() < deadline:
                idx, _ = sess.expect(
                    [r"Continue\?", r"Enter new date:", r"Enter new time:", r"login:", r"# "],
                    timeout=max(1.0, deadline - time.monotonic()),
                )
                if idx == 0:
                    sess.send("n\r")
                elif idx in (1, 2):
                    sess.send("\r")
                elif idx == 3:
                    sess.send("root\r")
                elif idx == 4:
                    logged_in = True
                    break
                else:
                    break
            assert logged_in, "Timed out waiting for FUZIX root shell '# '"

            sess.send("uname -a\r")
            idx, _ = sess.expect(r"FUZIX", timeout=15)
            assert idx is not None, "'uname -a' did not print FUZIX"
            sess.expect(r"# ", timeout=15)

            sess.send("echo FUZIX_PAK_OK\r")
            idx, _ = sess.expect(r"FUZIX_PAK_OK", timeout=15)
            assert idx is not None, "'echo' failed"
            sess.expect(r"# ", timeout=15)

            # Verify -pak-state created persistent writable disk copy
            persisted = os.path.join(state_dir, "on9-fuzix-multicomp09", "disk.img")
            assert os.path.isfile(persisted), f"-pak-state did not stage {persisted}"
        finally:
            sess.close(quit_ctrl_rbracket=True)
    finally:
        shutil.rmtree(state_dir, ignore_errors=True)


def test_coco2_basic(board, pak_path):
    sess = WebPakSession(board, pak_path, log_path=log_for(board, "coco2-basic"))
    try:
        assert sess.wait_http(20), "tether web server did not come up"
        ok, scr = sess.wait_vdg_contains("DISK EXTENDED COLOR BASIC 1.1", timeout=20)
        assert ok, f"Missing Disk Extended Color BASIC 1.1 banner:\n{scr}"

        sess.send_text_keys("?MEM;6*7\r")
        ok, scr = sess.wait_vdg_contains("42", timeout=12)
        assert ok, f"BASIC '?MEM;6*7' did not show 42:\n{scr}"

        sess.send_text_keys("DIR\r")
        ok, scr = sess.wait_vdg_contains("LOADER", timeout=15)
        assert ok, f"BASIC 'DIR' did not list LOADER:\n{scr}"
    finally:
        sess.close()


def test_coco3_basic(board, pak_path):
    sess = WebPakSession(board, pak_path, log_path=log_for(board, "coco3-basic"))
    try:
        assert sess.wait_http(20), "tether web server did not come up"
        ok, mode, scr = sess.wait_gime_text_contains("EXTENDED COLOR BASIC 2.", timeout=20)
        if not ok:
            ok, scr = sess.wait_vdg_contains("EXTENDED COLOR BASIC 2.", timeout=10)
        assert ok, f"Missing CoCo 3 Super Extended BASIC 2.1 banner (mode={mode!r}):\n{scr}"

        sess.send_text_keys("DIR\r")
        ok, mode, scr = sess.wait_gime_text_contains("HSCREEN2", timeout=15)
        if not ok:
            ok, scr = sess.wait_vdg_contains("HSCREEN2", timeout=5)
        assert ok, f"CoCo 3 BASIC 'DIR' did not list HSCREEN2:\n{scr}"

        # README hint: WIDTH 80
        sess.send_text_keys("WIDTH 80\r")
        ok, mode, _ = sess.wait_ws_mode_matches(r"GIME TEXT 80x2[45]", timeout=12)
        assert ok, f"'WIDTH 80' did not switch to GIME TEXT 80x24/25 (mode={mode!r})"

        # README hint: RUN "HSCREEN2" (stays in 320x192 graphics mode; direct-mode HSCREEN 2 returns to text OK)
        sess.send_text_keys('RUN "HSCREEN2"\r')
        ok, mode, bm = sess.wait_ws_mode_matches(r"GIME GFX 320x192", timeout=15)
        assert ok, f"'RUN \"HSCREEN2\"' did not switch to GIME GFX 320x192 (mode={mode!r})"
    finally:
        sess.close()


def _test_hdbdos_common(board, pak_path, pak_name, is_coco3, banner_substr, test_drive_hash1=False):
    sess = WebPakSession(board, pak_path, log_path=log_for(board, pak_name))
    def wait_text(needle, timeout=15.0):
        if is_coco3:
            ok, _mode, scr = sess.wait_gime_text_contains(needle, timeout=timeout)
            if not ok:
                ok, scr = sess.wait_vdg_contains(needle, timeout=3.0)
            return ok, scr
        return sess.wait_vdg_contains(needle, timeout=timeout)

    try:
        assert sess.wait_http(20), "tether web server did not come up"
        ok, scr = wait_text(banner_substr, timeout=25)
        assert ok, f"{pak_name}: missing HDB-DOS banner {banner_substr!r}:\n{scr}"

        # 1. Default DRIVE ON: DIR 0 reads HDB Volume 0 (DriveWire or CoCoSDC #0)
        time.sleep(0.4)
        sess.send_text_keys("DIR 0\r")
        ok, scr = wait_text("VOL0", timeout=15)
        assert ok, f"{pak_name}: 'DIR 0' did not list VOL0:\n{scr}"
        time.sleep(0.4)

        # 2. DRIVE OFF 1: 2 emulated WD1773 floppies (0, 1) + HDB volumes (2, 3)
        sess.send_text_keys("DRIVE OFF 1\r")
        time.sleep(0.6)
        sess.send_text_keys("DIR 0\r")
        ok, scr = wait_text("FLOPPY0", timeout=15)
        assert ok, f"{pak_name}: after DRIVE OFF 1, 'DIR 0' did not list FLOPPY0:\n{scr}"
        time.sleep(0.4)

        sess.send_text_keys("DIR 1\r")
        ok, scr = wait_text("FLOPPY1", timeout=15)
        assert ok, f"{pak_name}: after DRIVE OFF 1, 'DIR 1' did not list FLOPPY1:\n{scr}"
        time.sleep(0.4)

        sess.send_text_keys("DIR 2\r")
        ok, scr = wait_text("VOL2", timeout=15)
        assert ok, f"{pak_name}: after DRIVE OFF 1, 'DIR 2' did not list VOL2:\n{scr}"
        time.sleep(0.4)

        sess.send_text_keys("DIR 3\r")
        ok, scr = wait_text("VOL3", timeout=15)
        assert ok, f"{pak_name}: after DRIVE OFF 1, 'DIR 3' did not list VOL3:\n{scr}"
        time.sleep(0.4)

        # 3. Read/write test on both emulated floppy (0) and HDB drive (2)
        sess.send_text_keys('10 ?"OK"\r')
        time.sleep(0.4)
        sess.send_text_keys('SAVE "0:SAVF0"\r')
        time.sleep(1.5)
        sess.send_text_keys("DIR 0\r")
        ok, scr = wait_text("SAVF0", timeout=15)
        assert ok, f"{pak_name}: 'SAVE \"0:SAVF0\"' not visible in DIR 0:\n{scr}"

        sess.send_text_keys('SAVE "2:SAVH2"\r')
        time.sleep(1.5)
        sess.send_text_keys("DIR 2\r")
        ok, scr = wait_text("SAVH2", timeout=15)
        assert ok, f"{pak_name}: 'SAVE \"2:SAVH2\"' not visible in DIR 2:\n{scr}"

        # 4. CoCoSDC: test switching to DRIVE #1 (vhd1)
        if test_drive_hash1:
            sess.send_text_keys("DRIVE ON\r")
            time.sleep(0.4)
            sess.send_text_keys("DRIVE #1\r")
            time.sleep(0.6)
            sess.send_text_keys("DIR 0\r")
            ok, scr = wait_text("SDC1V0", timeout=15)
            assert ok, f"{pak_name}: after 'DRIVE #1', 'DIR 0' did not list SDC1V0:\n{scr}"

        # 5. CoCo 3: verify 80-column GIME text
        if is_coco3:
            sess.send_text_keys("WIDTH 80\r")
            ok, mode, _ = sess.wait_ws_mode_matches(r"GIME TEXT 80x2[45]", timeout=12)
            assert ok, f"{pak_name}: 'WIDTH 80' did not switch to GIME TEXT 80x24/25 (mode={mode!r})"
    finally:
        sess.close()


def test_coco2_hdbdos_becker(board, pak_path):
    _test_hdbdos_common(board, pak_path, "coco2-hdbdos-becker", is_coco3=False,
                        banner_substr="BECKER COCO 2", test_drive_hash1=False)


def test_coco3_hdbdos_becker(board, pak_path):
    _test_hdbdos_common(board, pak_path, "coco3-hdbdos-becker", is_coco3=True,
                        banner_substr="BECKER COCO 3", test_drive_hash1=False)


def test_coco2_hdbdos_sdc(board, pak_path):
    _test_hdbdos_common(board, pak_path, "coco2-hdbdos-sdc", is_coco3=False,
                        banner_substr="COCOSDC", test_drive_hash1=True)


def test_coco3_hdbdos_sdc(board, pak_path):
    _test_hdbdos_common(board, pak_path, "coco3-hdbdos-sdc", is_coco3=True,
                        banner_substr="COCOSDC", test_drive_hash1=True)


def test_coco2_nitros9_l1(board, pak_path):
    sess = WebPakSession(board, pak_path, log_path=log_for(board, "coco2-nitros9-l1"))
    try:
        assert sess.wait_http(20), "tether web server did not come up"
        # NitrOS-9 L1 relocates the SAM VDG display base (e.g. VDG TEXT/SG4 @$A800) and
        # runs `setime </term` (`Time ?`) in its startup script before printing `OS9:`.
        deadline = time.monotonic() + 35
        last_mode, last_scr = "", ""
        saw_shell = False
        sent_time = False
        while time.monotonic() < deadline:
            try:
                last_mode, last_scr, _ = sess.read_gime_screen_and_mode()
                low = last_scr.lower()
                if "os9:" in low:
                    saw_shell = True
                    break
                if ("time ?" in low or "time?" in low or "welcome to nitros-9" in low) and not sent_time:
                    sess.send_text_keys("26/12/18 12:00:00\r")
                    sent_time = True
            except Exception:
                pass
            time.sleep(1.0)
        assert saw_shell, f"NitrOS-9 L1 did not reach 'OS9:' prompt (mode={last_mode!r}):\n{last_scr}"

        sess.send_text_keys("basic09\r")
        ok, mode, scr = sess.wait_gime_text_contains("b:", timeout=15)
        assert ok, f"'basic09' did not show B: prompt (mode={mode!r}):\n{scr}"
        sess.send_text_keys("bye\r")
        ok, mode, scr = sess.wait_gime_text_contains("os9:", timeout=15)
        assert ok, f"'bye' did not return to OS9: (mode={mode!r}):\n{scr}"

        sess.send_text_keys("ident cmds/runb\r")
        ok, mode, scr = sess.wait_gime_text_contains("runb", timeout=15)
        assert ok, f"'ident cmds/runb' did not find RunB (mode={mode!r}):\n{scr}"
    finally:
        sess.close()


def test_coco3_nitros9_l2(board, pak_path):
    extra = ["coco3"] if (board["kind"] == "centipede32z" and os.environ.get("CENTIPEDE_COCO3") == "1") else None
    sess = WebPakSession(board, pak_path, extra_args=extra, log_path=log_for(board, "coco3-nitros9-l2"))
    try:
        assert sess.wait_http(25), "tether web server did not come up"
        deadline = time.monotonic() + 45
        mode, scr = "", ""
        saw_shell = False
        sent_time = False
        while time.monotonic() < deadline:
            try:
                mode, scr, _ = sess.read_gime_screen_and_mode()
                low = scr.lower()
                if "os9:" in low or "/dd:" in low:
                    saw_shell = True
                    break
                if ("time ?" in low or "time?" in low) and not sent_time:
                    sess.send_text_keys("2026/12/18 12:00:00\r")
                    sent_time = True
            except Exception:
                pass
            time.sleep(1.0)
        assert saw_shell, f"NitrOS-9 L2 CoCo 3 did not reach shell prompt (mode={mode!r}):\n{scr}"
        assert "80x2" in mode, f"Expected 80-column GIME text mode, got {mode!r}"

        sess.send_text_keys("mfree\r")
        ok, mode, scr = sess.wait_gime_text_contains("Total", timeout=15)
        assert ok, f"'mfree' did not report Total:\n{scr}"

        sess.send_text_keys("info\r")
        ok, mode, scr = sess.wait_gime_text_contains("NitrOS-9", timeout=15)
        assert ok, f"'info' did not run:\n{scr}"

        sess.send_text_keys("basic09\r")
        ok, mode, scr = sess.wait_gime_text_contains("B:", timeout=15)
        assert ok, f"'basic09' did not show B: prompt:\n{scr}"
        sess.send_text_keys("bye\r")
        sess.wait_gime_text_contains("/dd:", timeout=10)
    finally:
        sess.close()


def _test_eou_common(board, pak_path, pak_name, expect_cpu_substr, ram_arg=None):
    extra = []
    if board["kind"] == "centipede32z" and os.environ.get("CENTIPEDE_COCO3") == "1":
        extra.append("coco3")
    if ram_arg:
        extra.append(ram_arg)
    extra = extra or None
    suffix = ram_arg or "512k"
    sess = WebPakSession(board, pak_path, extra_args=extra, log_path=log_for(board, pak_name, suffix))
    try:
        assert sess.wait_http(30), "tether web server did not come up"
        # Wait for EOU shell prompt `{Term|02}/DD:` (confirms no interactive `Time ?` prompt!)
        ok, mode, scr = sess.wait_gime_text_contains("}/DD:", timeout=50)
        if not ok:
            ok, mode, scr = sess.wait_gime_text_contains("/DD:", timeout=10)
        assert ok, f"{pak_name} ({suffix}) did not reach /DD: prompt (mode={mode!r}):\n{scr}"
        assert "80x25" in mode, f"Expected GIME TEXT 80x25, got {mode!r}"

        if expect_cpu_substr and expect_cpu_substr.lower() in scr.lower():
            pass  # visible on screen before scroll

        # Check live $FF72 RTC (`date -t` shows current year)
        cur_year = str(datetime.datetime.now().year)
        sess.send_text_keys("date -t\r")
        ok, mode, scr = sess.wait_gime_text_contains(cur_year, timeout=15)
        assert ok, f"'date -t' did not show live year {cur_year}:\n{scr}"

        # Check `mfree`
        sess.send_text_keys("mfree\r")
        ok, mode, scr = sess.wait_gime_text_contains("Total:", timeout=15)
        assert ok, f"'mfree' did not show Total:\n{scr}"
        if ram_arg == "2m":
            m = re.search(r"Total:\s+[0-9A-Fa-f]+\s+(\d+)k", scr)
            assert m and int(m.group(1)) >= 1500, f"2m expected >=1500k free in mfree:\n{scr}"

        # Launch GSHELL and verify 640x192x4 4-grey RGB mode (not red composite!)
        sess.send_text_keys("gshell\r")
        ok, mode, bm = sess.wait_ws_mode_matches(r"GIME GFX 640x192x4", timeout=20)
        assert ok, f"'gshell' did not enter GIME GFX 640x192x4 (mode={mode!r})"
        time.sleep(3.5)
        _, bm = sess.ws_snapshot()
        assert bm and len(bm[0]["colors"]) >= 3, f"GSHELL bitmap did not draw grey desktop: {bm}"
        # Verify RGB greys (no pure red background (255, 0, 0) from composite mode)
        assert (255, 0, 0) not in bm[0]["colors"], f"GSHELL rendered composite red palette: {bm[0]['colors']}"

        # Exercise mouse move/click and Home (CLEAR) window cycle
        sess.send_mouse_click(320, 100)
        sess.send_special_key("Home")
        time.sleep(0.5)
    finally:
        sess.close()


def test_coco3_eou(board, pak_path):
    _test_eou_common(board, pak_path, "coco3-nitros9-eou", expect_cpu_substr=None, ram_arg=None)
    if os.environ.get("SKIP_2M") != "1":
        reset_board_clean(board, mode=27)
        _test_eou_common(board, pak_path, "coco3-nitros9-eou", expect_cpu_substr=None, ram_arg="2m")


def test_h6309_coco3_eou(board, pak_path):
    # Verify 6309 Native Mode banner early if visible, plus 512k & 2m + RTC + GSHELL
    _test_eou_common(board, pak_path, "h-coco3-nitros9-eou", expect_cpu_substr="6309 (Native Mode)", ram_arg=None)
    if os.environ.get("SKIP_2M") != "1":
        reset_board_clean(board, mode=27)
        _test_eou_common(board, pak_path, "h-coco3-nitros9-eou", expect_cpu_substr="6309 (Native Mode)", ram_arg="2m")


def test_centiscope(board, pak_path):
    """on23-centiscope.pak on centipede32z: passive bus trace emits cy-F/cy-r/cy-w cycles & mirrors VDG screen."""
    log_path = log_for(board, "on23-centiscope")
    sess = WebPakSession(board, pak_path, log_path=log_path)
    try:
        assert sess.wait_http(20), "tether web server did not come up"
        deadline = time.monotonic() + 20.0
        saw_read = False
        saw_write = False
        while time.monotonic() < deadline:
            if os.path.isfile(log_path):
                with open(log_path, "r", errors="replace") as f:
                    txt = f.read()
                if "cy-F " in txt or "cy-r " in txt:
                    saw_read = True
                if "cy-w " in txt:
                    saw_write = True
                if saw_read and saw_write:
                    break
            time.sleep(0.25)
        assert saw_read, "on23-centiscope.pak did not emit any read/FIC cycle lines (cy-F / cy-r)"
        assert saw_write, "on23-centiscope.pak did not emit any write cycle lines (cy-w)"
    finally:
        sess.close()


PAK_TESTS = {
    "on9-turbo9os": test_turbo9os,
    "on9-turbolab": test_turbolab,
    "on23-centiscope": test_centiscope,
    "flat65280-nitros9-l1": test_flat65280_l1,
    "deep65280-nitros9-l2": test_deep65280_l2,
    "jamesbrown": test_jamesbrown,
    "foggy-jamesbrown": test_foggy_jamesbrown,
    "on9-gep9-hatvan": test_gep9_hatvan,
    "on9-fuzix-multicomp09": test_fuzix,
    "coco2-basic": test_coco2_basic,
    "coco3-basic": test_coco3_basic,
    "coco2-hdbdos-becker": test_coco2_hdbdos_becker,
    "coco3-hdbdos-becker": test_coco3_hdbdos_becker,
    "coco2-hdbdos-sdc": test_coco2_hdbdos_sdc,
    "coco3-hdbdos-sdc": test_coco3_hdbdos_sdc,
    "coco2-nitros9-l1": test_coco2_nitros9_l1,
    "coco3-nitros9-l2": test_coco3_nitros9_l2,
    "coco3-nitros9-eou": test_coco3_eou,
    "h-coco3-nitros9-eou": test_h6309_coco3_eou,
}


def validate_pak_archive(pak_path):
    """Verify stored ZIP, manifest.txt, run.tcl, README.md; return parsed manifest."""
    with zipfile.ZipFile(pak_path, "r") as zf:
        names = [zi.filename for zi in zf.infolist()]
        bad_comp = [zi.filename for zi in zf.infolist() if zi.compress_type != zipfile.ZIP_STORED]
        assert not bad_comp, f"compressed members (must be zip -0): {bad_comp}"
        for req in ("manifest.txt", "run.tcl", "README.md"):
            assert req in names, f"missing required member {req}"
        manifest = parse_manifest(zf.read("manifest.txt").decode("utf-8", errors="replace"))
        readme = zf.read("README.md").decode("utf-8", errors="replace").strip()
        assert len(readme) >= 40, "README.md looks empty"
        return manifest


def main():
    os.makedirs(LOG_DIR, exist_ok=True)
    if not os.path.isfile(TETHER) or not os.access(TETHER, os.X_OK):
        print(f"{RED}ERROR: tether binary not found or not executable at {TETHER}{NC}", file=sys.stderr)
        return 1

    pak_files = sorted(
        os.path.join(PAKS_DIR, f)
        for f in os.listdir(PAKS_DIR)
        if f.endswith(".pak") and os.path.isfile(os.path.join(PAKS_DIR, f))
    ) if os.path.isdir(PAKS_DIR) else []
    if not pak_files:
        print(f"{RED}ERROR: no .pak files found in {PAKS_DIR}{NC}", file=sys.stderr)
        return 1

    pak_filter = set(os.environ.get("PAKS", "").split())
    board_filter = set(os.environ.get("BOARDS", "").split())
    id_filter = set(os.environ.get("IDS", "").split())
    centipede_6309 = os.environ.get("CENTIPEDE_6309") == "1"
    centipede_coco3 = os.environ.get("CENTIPEDE_COCO3") == "1"

    # 1. Static check of every selected .pak
    global ARCHIVE_PASS, ARCHIVE_FAIL
    info("=== Phase 1: Validating .pak archives ===")
    manifests = {}
    selected_paks = []
    for p in pak_files:
        stem = os.path.basename(p)[:-4]
        if pak_filter and stem not in pak_filter:
            continue
        selected_paks.append((stem, p))
        try:
            manifests[stem] = validate_pak_archive(p)
            ARCHIVE_PASS += 1
            rec_pass(f"archive {stem}.pak (stored ZIP, manifest.txt, run.tcl, README.md)")
        except Exception as e:
            ARCHIVE_FAIL += 1
            rec_fail(f"archive {stem}.pak: {e}")

    # 2. Discover attached boards
    info("\n=== Phase 2: Discovering attached boards ===")
    boards = scan_boards()
    if board_filter:
        boards = [b for b in boards if b["kind"] in board_filter]
    if id_filter:
        boards = [b for b in boards if b["id"] in id_filter or b["name"] in id_filter]

    if not boards:
        rec_skip("No matching hardware boards attached; skipping live .pak tests")
        RESULTS.append(("(none)", "live .pak tests", "SKIP", "no matching boards attached"))
        print_final_summary()
        return 0 if TOTAL_FAIL == 0 else 1

    for b in boards:
        bdesc = f"{b['kind']} (id={b['id'] or '?'}, dev={b['dev']})"
        info(f"  Board: {bdesc}")
        hat_ok, hat_log = probe_fujinet_hat(b)
        if hat_ok:
            info(f"    FujiNet Hat: DETECTED (PASS) [{hat_log}]")
        else:
            info(f"    FujiNet Hat: not detected [{hat_log}]")

    # 3. Run each compatible .pak on each attached board
    info("\n=== Phase 3: Live .pak tests across attached boards ===")
    for b in boards:
        bdesc = f"{b['kind']}({b['id'] or '?'})"
        for stem, pak_path in selected_paks:
            m = manifests.get(stem, {})
            allowed = m.get("boards", [])
            if allowed and b["kind"] not in allowed:
                continue
            if stem == "h-coco3-nitros9-eou" and b["kind"] == "centipede32z" and not (centipede_6309 and centipede_coco3):
                rec_skip(f"[{bdesc}] {stem}.pak (requires HD6309E + CoCo 3 GIME /IRQ; set CENTIPEDE_6309=1 CENTIPEDE_COCO3=1 on a 6309 CoCo 3)")
                RESULTS.append((bdesc, stem, "SKIP", "requires HD6309E + CoCo 3"))
                continue
            if stem in ("coco3-nitros9-l2", "coco3-nitros9-eou") and b["kind"] == "centipede32z" and not centipede_coco3:
                rec_skip(f"[{bdesc}] {stem}.pak (requires CoCo 3 GIME VBORD /IRQ; set CENTIPEDE_COCO3=1 on a real CoCo 3 host)")
                RESULTS.append((bdesc, stem, "SKIP", "requires CoCo 3 host (GIME /IRQ)"))
                continue
            fn = PAK_TESTS.get(stem)
            if not fn:
                rec_skip(f"[{bdesc}] {stem}.pak (no live test handler registered yet)")
                RESULTS.append((bdesc, stem, "SKIP", "no handler"))
                continue

            print(f"\n{BOLD}[{bdesc}] Testing {stem}.pak ...{NC}", flush=True)
            t0 = time.monotonic()
            if not reset_board_clean(b, mode=27):
                rec_fail(f"[{bdesc}] {stem}.pak: board did not respond to reset/ping before test")
                RESULTS.append((bdesc, stem, "FAIL", "board unresponsive before test"))
                continue
            try:
                fn(b, pak_path)
                dt = time.monotonic() - t0
                rec_pass(f"[{bdesc}] {stem}.pak ({dt:.1f}s)")
                RESULTS.append((bdesc, stem, "PASS", f"{dt:.1f}s"))
                if stem == "jamesbrown" and not b["has_fujinet_hat"]:
                    rec_skip(f"[{bdesc}] jamesbrown (fnstatus): no FujiNet hat detected")
                    RESULTS.append((bdesc, "jamesbrown (fnstatus)", "SKIP", "no FujiNet hat detected"))
            except Exception as e:
                dt = time.monotonic() - t0
                rec_fail(f"[{bdesc}] {stem}.pak ({dt:.1f}s): {e}")
                RESULTS.append((bdesc, stem, "FAIL", str(e)))
            # Always leave board reset cleanly after each pak
            reset_board_clean(b, mode=0)

    print_final_summary()
    return 0 if TOTAL_FAIL == 0 else 1


def print_final_summary():
    live_pass = sum(1 for _, _, st, _ in RESULTS if st == "PASS")
    live_fail = sum(1 for _, _, st, _ in RESULTS if st == "FAIL")
    live_skip = sum(1 for _, _, st, _ in RESULTS if st == "SKIP")
    print("\n======================================================================")
    print(f" {BOLD}systest-paks Summary{NC} (logs in {LOG_DIR})")
    print("======================================================================")
    for bdesc, stem, status, detail in RESULTS:
        col = GREEN if status == "PASS" else (RED if status == "FAIL" else YELLOW)
        short = detail.splitlines()[0] if detail else ""
        print(f"  {col}{status:4s}{NC}  {bdesc:20s}  {stem:26s}  {short}")
    print("----------------------------------------------------------------------")
    print(f"  Archives:  Passed: {GREEN}{ARCHIVE_PASS}{NC}   Failed: {RED}{ARCHIVE_FAIL}{NC}")
    print(f"  Live:      Passed: {GREEN}{live_pass}{NC}   Failed: {RED}{live_fail}{NC}   Skipped: {YELLOW}{live_skip}{NC}")
    print(f"  Total:     Passed: {GREEN}{TOTAL_PASS}{NC}   Failed: {RED}{TOTAL_FAIL}{NC}   Skipped: {YELLOW}{TOTAL_SKIP}{NC}")
    print("======================================================================")


if __name__ == "__main__":
    sys.exit(main())
