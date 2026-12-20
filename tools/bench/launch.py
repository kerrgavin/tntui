#!/usr/bin/env python3
"""Measure exec → first frame for bin/tntui through a pseudo-terminal.

Usage: tools/bench/launch.py [-n RUNS] [--packs DIR] [--bin PATH]

Starts the app in a pty (120×30), times until the whole first frame (header
through bottom bar) has been written, then quits it with Ctrl-c. Prints the
median, min and max over the runs. The first run (cold file cache) is
reported separately.
"""
import argparse
import fcntl
import os
import pty
import re
import select
import signal
import statistics
import struct
import sys
import termios
import time

# A whole first frame: the header ("monsters │ …") through the bottom bar
# (" monsters"), in the output with escape sequences removed.
FRAME = re.compile(r"monsters │.*\n monsters", re.S)
ANSI = re.compile(rb"\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[@-_]")


def launch(binary, packs, timeout=5.0):
    pid, fd = pty.fork()
    if pid == 0:
        os.execv(binary, [binary, "-packs", packs])
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 30, 120, 0, 0))
    start = time.perf_counter()
    buf = b""
    elapsed = None
    while time.perf_counter() - start < timeout:
        r, _, _ = select.select([fd], [], [], 0.05)
        if fd in r:
            try:
                chunk = os.read(fd, 65536)
            except OSError:
                break
            if not chunk:
                break
            buf += chunk
            if FRAME.search(ANSI.sub(b"", buf).decode("utf-8", "replace").replace("\r", "")):
                elapsed = time.perf_counter() - start
                break
    try:
        os.write(fd, b"\x03")
        deadline = time.perf_counter() + 2
        while time.perf_counter() < deadline:
            done, _ = os.waitpid(pid, os.WNOHANG)
            if done:
                break
            select.select([fd], [], [], 0.02)
            try:
                os.read(fd, 65536)
            except OSError:
                pass
        else:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)
    finally:
        os.close(fd)
    if elapsed is None:
        sys.exit("no first frame within %.0f s; output:\n%r" % (timeout, buf[-500:]))
    return elapsed * 1000


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("-n", type=int, default=20)
    ap.add_argument("--packs", default="packs")
    ap.add_argument("--bin", default="bin/tntui")
    a = ap.parse_args()
    cold = launch(a.bin, a.packs)
    runs = [launch(a.bin, a.packs) for _ in range(a.n)]
    print("launch → first frame (%s): median %.1f ms, min %.1f, max %.1f over %d runs (first run %.1f ms)"
          % (a.packs, statistics.median(runs), min(runs), max(runs), len(runs), cold))


if __name__ == "__main__":
    main()
