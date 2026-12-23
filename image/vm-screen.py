#!/usr/bin/env python3
"""Look at a VM's screen and type into it, through QEMU's monitor.

    image/vm-screen.py <monitor socket> shot out.png
    image/vm-screen.py <monitor socket> type "correct horse 42"   (then Enter)
    image/vm-screen.py <monitor socket> watch <dir> <seconds>     every new picture
"""
import hashlib
import socket
import sys
import time
from pathlib import Path


def monitor(path: str, *commands: str) -> None:
    with socket.socket(socket.AF_UNIX) as s:
        s.settimeout(10)
        s.connect(path)
        until_prompt(s)
        for c in commands:
            s.sendall(c.encode() + b"\n")
            until_prompt(s)


def until_prompt(s: socket.socket) -> None:
    got = b""
    while not got.endswith(b"(qemu) "):
        more = s.recv(4096)
        if not more:
            raise ConnectionError("the VM is gone")
        got += more


def shot(path: str, out: Path) -> None:
    monitor(path, f"screendump {out} -f png")


def watch(path: str, folder: Path, seconds: float) -> None:
    seen, start, new = set(), time.monotonic(), folder / ".new.png"
    while (now := time.monotonic() - start) < seconds:
        try:
            shot(path, new)
            digest = hashlib.sha256(new.read_bytes()).digest()
            if digest not in seen:
                seen.add(digest)
                new.rename(folder / f"boot-{now:05.1f}s.png")
        except OSError:
            pass   # not started yet
        time.sleep(1)
    new.unlink(missing_ok=True)


if __name__ == "__main__":
    sock, what, *args = sys.argv[1:]
    if what == "shot":
        shot(sock, Path(args[0]).resolve())
    elif what == "type":
        keys = [{" ": "spc"}.get(c, c) for c in args[0]] + ["ret"]
        for k in keys:
            monitor(sock, f"sendkey {k}")
            time.sleep(0.15)
    elif what == "watch":
        watch(sock, Path(args[0]).resolve(), float(args[1]))
    else:
        sys.exit(__doc__)
