#!/usr/bin/env python3
"""
coco2_testlib.py -- Shared stdlib-only helper library for repeatable real-CoCo 2
hardware tests (Centipede 32z plugged into a real CoCo 2, with optional FujiNet Hat).

Covers both native CoCo 2 targets (gerbil_sam64k, gerbil_fdc, gerbil_centiscope)
and "Become CoCo 3" targets (gerbil_gime).

Used by tests/coco2/test_*.py and tests/coco2/run_all.py.
Zero third-party dependencies (pure Python 3 standard library).
"""

import argparse
import base64
import json
import os
import pty
import re
import select
import signal
import socket
import struct
import subprocess
import sys
import termios
import time
import urllib.request

V5_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
TETHER = os.environ.get("TETHER", os.path.join(V5_ROOT, "build", "tether"))
PAKS_DIR = os.environ.get("PAKS_DIR", os.path.join(V5_ROOT, "build", "paks"))
LOG_DIR = os.environ.get("COCO2_LOG_DIR", os.path.join(V5_ROOT, "build", "systest-logs", "coco2"))

USE_COLOR = sys.stdout.isatty()
RED = "\033[0;31m" if USE_COLOR else ""
GREEN = "\033[0;32m" if USE_COLOR else ""
YELLOW = "\033[0;33m" if USE_COLOR else ""
CYAN = "\033[0;36m" if USE_COLOR else ""
BOLD = "\033[1m" if USE_COLOR else ""
NC = "\033[0m" if USE_COLOR else ""


class TestSkip(Exception):
    """Raised when a test cannot run on the current hardware (e.g. no FujiNet Hat)."""


def pak_path(name):
    if not name.endswith(".pak"):
        name += ".pak"
    p = os.path.join(PAKS_DIR, name)
    if not os.path.isfile(p):
        raise FileNotFoundError(f"Pak not found: {p} (run `make paks` first)")
    return p


def log_path_for(board, test_name, suffix=""):
    os.makedirs(LOG_DIR, exist_ok=True)
    bid = board.get("id") or board.get("name") or "coco2"
    tag = f"{test_name}-{suffix}" if suffix else test_name
    return os.path.join(LOG_DIR, f"{bid}-{tag}.log")


def parse_label(label_str):
    out = {}
    for part in label_str.strip().split(","):
        if "=" in part:
            k, v = part.split("=", 1)
            out[k.strip()] = v.strip()
    return out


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


def scan_centipede_boards():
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
        if lbl.get("b") != "centipede":
            continue
        boards.append({
            "dev": dev,
            "label": label_str,
            "id": lbl.get("id", ""),
            "name": lbl.get("name", ""),
            "kind": "centipede32z",
            "has_fujinet_hat": None,
        })
    return boards


def select_board(board_id=None, wire=None):
    board_id = board_id or os.environ.get("COCO2_ID", "")
    wire = wire or os.environ.get("COCO2_WIRE", "")
    if wire:
        return {
            "dev": wire,
            "label": "",
            "id": board_id or "custom",
            "name": board_id or "custom",
            "kind": "centipede32z",
            "has_fujinet_hat": None,
        }
    boards = scan_centipede_boards()
    if board_id:
        for b in boards:
            if b["id"] == board_id or b["name"] == board_id:
                return b
        raise RuntimeError(f"Centipede 32z board id={board_id!r} not found (attached: {[b['id'] for b in boards]})")
    if not boards:
        raise RuntimeError("No Centipede 32z board found via `tether -just-scan`")
    return boards[0]


def resolve_board_wire(board):
    bid = board.get("id", "")
    for _ in range(15):
        if board["dev"].startswith("/dev/serial/by-id/") and os.path.exists(board["dev"]):
            return board["dev"]
        if bid:
            for b in scan_centipede_boards():
                if b["id"] == bid:
                    board["dev"] = b["dev"]
                    return b["dev"]
        elif os.path.exists(board["dev"]):
            return board["dev"]
        time.sleep(1.0)
    return board["dev"]


def reset_board_clean(board, mode=27):
    """Restart board to a clean Phase-1 REPL (mode 27) and verify ping."""
    run_tether_just(["-wire=" + board["dev"], f"-just-restart={mode}"], timeout=15)
    time.sleep(1.5)
    for _ in range(12):
        dev = resolve_board_wire(board)
        rc, out = run_tether_just(["-wire=" + dev, "-just-ping=19"], timeout=8)
        if rc == 0 and "just-ping: OK" in out:
            return True
        time.sleep(1.0)
    return False


def probe_fujinet_hat(board, force=False):
    """Probe board once for a physical FujiNet Hat via `-just-diagnose-fujinet`."""
    if board.get("has_fujinet_hat") is not None and not force:
        return board["has_fujinet_hat"]
    rc, out = run_tether_just(["-wire=" + board["dev"], "-just-diagnose-fujinet"], timeout=45)
    lp = log_path_for(board, "fujinet-diag")
    with open(lp, "w") as f:
        f.write(out)
    ok = (rc == 0) and ("JAMESBROWN VERDICT: PASS" in out)
    board["has_fujinet_hat"] = ok
    board["fujinet_diag_log"] = lp
    board["fujinet_diag_out"] = out
    reset_board_clean(board, mode=27)
    return ok


# ---------------------------------------------------------------------------
# Stdlib PTY Session (for serial-console paks: flat65280, deep65280, jamesbrown)
# ---------------------------------------------------------------------------

class PtySession:
    def __init__(self, board, pak, extra_args=None, log_path=None):
        self.log_path = log_path
        self.buf = ""
        self.full_log = []
        cmd = [TETHER, "-bind=", "-wire=" + board["dev"], pak]
        if extra_args:
            cmd.extend(extra_args)
        self.cmd = cmd
        self.master_fd, slave_fd = pty.openpty()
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

    def drain(self, seconds=0.5):
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            chunk = self._read_some(min(0.15, max(0.01, deadline - time.monotonic())))
            if chunk is None:
                break

    def full_text(self):
        return "".join(self.full_log)

    def close(self, quit_ctrl_rbracket=True):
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
        if self.log_path:
            os.makedirs(os.path.dirname(self.log_path), exist_ok=True)
            with open(self.log_path, "w") as f:
                f.write(self.full_text())


# ---------------------------------------------------------------------------
# Stdlib HTTP + WebSocket Session (for CoCo 2 VDG & "Become CoCo 3" GIME paks)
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
            for p in range(0, len(rgb), 3):
                cols.add((rgb[p], rgb[p + 1], rgb[p + 2]))
            bitmaps.append({"w": w, "h": h, "colors": sorted(cols)})
        else:
            break
    return texts, bitmaps


def decode_vdg_32x16(raw512):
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
                chars.append(chr(v + 0x40) if v < 0x20 else chr(v))
        lines.append("".join(chars).rstrip())
    return "\n".join(lines)


def decode_gime_text(raw, cols=80, rows=25):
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


class WebSession:
    def __init__(self, board, pak, extra_args=None, pak_state=None, log_path=None, tether_flags=None):
        self.port = pick_free_port()
        self.log_path = log_path
        cmd = [
            TETHER,
            "-wire=" + board["dev"],
            f"-bind=127.0.0.1:{self.port}",
            "-cooked",
            "-cooked-drain=0",
        ]
        if tether_flags:
            cmd.extend(tether_flags)
        if pak_state:
            cmd.append(f"-pak-state={pak_state}")
        cmd.append(pak)
        if extra_args:
            cmd.extend(extra_args)
        self.cmd = cmd
        if log_path:
            os.makedirs(os.path.dirname(log_path), exist_ok=True)
            self._log_file = open(log_path, "w")
        else:
            self._log_file = subprocess.DEVNULL
        self.proc = subprocess.Popen(
            cmd,
            stdin=subprocess.DEVNULL,
            stdout=self._log_file,
            stderr=subprocess.STDOUT,
            start_new_session=True,
        )

    def wait_http(self, timeout=25.0):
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
        for _ in range(2):
            s, buf = ws_connect("127.0.0.1", self.port)
            time.sleep(0.25)
            s.close()
        s, buf = ws_connect("127.0.0.1", self.port)
        try:
            ws_recv_frame(s, buf)
            _, payload = ws_recv_frame(s, buf)
            return parse_ws_draw_batch(payload)
        finally:
            s.close()

    def send_text_keys(self, text, key_delay=0.12):
        s, _ = ws_connect("127.0.0.1", self.port)
        try:
            for ch in text:
                if ch in ("\r", "\n"):
                    ev = {"type": "keydown", "key": "Enter"}
                else:
                    ev = {"type": "keydown", "key": ch, "shift": ch.isupper()}
                ws_send_text(s, json.dumps(ev))
                time.sleep(key_delay)
            time.sleep(0.30)
        finally:
            s.close()

    def send_special_key(self, key, shift=False, ctrl=False, alt=False):
        s, _ = ws_connect("127.0.0.1", self.port)
        try:
            ws_send_text(s, json.dumps({
                "type": "keydown", "key": key,
                "shift": shift, "ctrl": ctrl, "alt": alt,
            }))
            time.sleep(0.20)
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

    def read_screen_and_mode(self):
        """Return (mode_str, screen_text, bitmaps) for either GIME TEXT or VDG 32x16."""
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
        else:
            try:
                screen_text = self.read_vdg_screen()
            except Exception:
                pass
        return mode_str, screen_text, bitmaps

    def wait_text_contains(self, needle, timeout=25.0):
        """Wait until `needle` (case-insensitive substring) appears on GIME or VDG screen."""
        deadline = time.monotonic() + timeout
        last_mode, last_txt = "", ""
        want = needle.lower()
        while time.monotonic() < deadline:
            try:
                last_mode, last_txt, _ = self.read_screen_and_mode()
                if want in last_txt.lower():
                    return True, last_mode, last_txt
            except Exception:
                pass
            time.sleep(0.8)
        return False, last_mode, last_txt

    def wait_text_regex(self, pattern, timeout=25.0):
        cre = re.compile(pattern, re.IGNORECASE | re.DOTALL)
        deadline = time.monotonic() + timeout
        last_mode, last_txt = "", ""
        while time.monotonic() < deadline:
            try:
                last_mode, last_txt, _ = self.read_screen_and_mode()
                if cre.search(last_txt):
                    return True, last_mode, last_txt
            except Exception:
                pass
            time.sleep(0.8)
        return False, last_mode, last_txt

    def wait_mode_matches(self, regex, timeout=20.0):
        cre = re.compile(regex, re.IGNORECASE)
        deadline = time.monotonic() + timeout
        last_mode, last_bm = "", []
        while time.monotonic() < deadline:
            try:
                texts, last_bm = self.ws_snapshot()
                last_mode = texts[0] if texts else ""
                if cre.search(last_mode):
                    return True, last_mode, last_bm
            except Exception:
                pass
            time.sleep(0.6)
        return False, last_mode, last_bm

    def read_log(self):
        if self.log_path and os.path.isfile(self.log_path):
            with open(self.log_path, "r", errors="replace") as f:
                return f.read()
        return ""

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
        if self._log_file is not subprocess.DEVNULL:
            try:
                self._log_file.close()
            except Exception:
                pass


# ---------------------------------------------------------------------------
# Standard CLI entry point for standalone per-pak scripts
# ---------------------------------------------------------------------------

def run_standalone(pak_name, test_fn, supports_mode=False):
    ap = argparse.ArgumentParser(description=f"Real CoCo 2 hardware test for {pak_name}.pak")
    ap.add_argument("--id", default="", help="Centipede 32z board id/name (default: first attached)")
    ap.add_argument("--wire", default="", help="Explicit serial device path")
    if supports_mode:
        ap.add_argument(
            "--mode",
            choices=("both", "foggy", "hat"),
            default="both",
            help="Backend mode to test: foggy, hat, or both (default: both)",
        )
    args = ap.parse_args()

    if not os.path.isfile(TETHER) or not os.access(TETHER, os.X_OK):
        print(f"{RED}FAIL:{NC} tether binary not found at {TETHER} (run `make tether`)", file=sys.stderr)
        return 1

    try:
        board = select_board(board_id=args.id, wire=args.wire)
    except Exception as e:
        print(f"{RED}FAIL:{NC} {e}", file=sys.stderr)
        return 1

    print(f"{BOLD}=== [{board['id']}] Testing {pak_name}.pak (CoCo 2) ==={NC}", flush=True)
    if not reset_board_clean(board, mode=27):
        print(f"{RED}FAIL:{NC} board {board['id']} did not respond to clean reset/ping", file=sys.stderr)
        return 1

    t0 = time.monotonic()
    rc = 0
    try:
        if supports_mode:
            test_fn(board, mode=args.mode)
        else:
            test_fn(board)
        dt = time.monotonic() - t0
        print(f"{GREEN}PASS:{NC} {pak_name}.pak ({dt:.1f}s)", flush=True)
        rc = 0
    except TestSkip as e:
        dt = time.monotonic() - t0
        print(f"{YELLOW}SKIP:{NC} {pak_name}.pak ({dt:.1f}s): {e}", flush=True)
        rc = 2
    except Exception as e:
        dt = time.monotonic() - t0
        print(f"{RED}FAIL:{NC} {pak_name}.pak ({dt:.1f}s): {e}", file=sys.stderr, flush=True)
        rc = 1
    finally:
        reset_board_clean(board, mode=27)
    return rc
