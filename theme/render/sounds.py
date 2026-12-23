#!/usr/bin/env python3
"""Makes the SuepOS sounds: a low startup hum and soft terminal blips.

Usage: sounds.py <output-dir>     (needs oggenc)
"""
import subprocess
import sys
from pathlib import Path

import numpy as np

RATE = 48000
rng = np.random.default_rng(13)


def t(seconds):
    return np.arange(int(RATE * seconds)) / RATE


def fade(x, attack, release):
    n, a, r = len(x), int(RATE * attack), int(RATE * release)
    env = np.ones(n)
    env[:a] = np.sin(np.linspace(0, np.pi / 2, a)) ** 2
    env[n - r:] *= np.cos(np.linspace(0, np.pi / 2, r)) ** 2
    return x * env


def soft(freq, seconds, decay, level=0.25, slide=0.0):
    """A rounded blip: one tone and a little of the octave above."""
    s = t(seconds)
    phase = 2 * np.pi * freq * (s + slide * s ** 2)
    x = (np.sin(phase) + 0.22 * np.sin(2 * phase) + 0.05 * np.sin(3 * phase)) * np.exp(-s / decay)
    return fade(x * level, 0.004, min(0.05, seconds / 3))


def after(*parts):
    """Lays sounds over each other: (start in seconds, sound), ..."""
    n = max(int(start * RATE) + len(x) for start, x in parts)
    out = np.zeros(n)
    for start, x in parts:
        i = int(start * RATE)
        out[i:i + len(x)] += x
    return out


def hum(seconds, rising=True):
    """The disk spinning up: a low chord whose overtones open as it goes."""
    s = t(seconds)
    k = s / seconds if rising else 1 - s / seconds
    x = np.zeros_like(s)
    for f, level in ((55, .5), (82.5, .28), (110, .30), (165, .14), (220, .10), (277.2, .05), (330, .06)):
        wobble = 1 + 0.0015 * np.sin(2 * np.pi * (0.4 + f / 900) * s + f)
        opens = np.clip((k - f / 520) * 2.2 + 0.35, 0, 1)
        x += level * opens * np.sin(2 * np.pi * np.cumsum(f * wobble) / RATE)
    air = np.convolve(rng.normal(0, 1, len(s)), np.hanning(160) / 80, "same")
    x += 0.035 * air * k
    return fade(np.tanh(x * 0.7) * 0.55, seconds * (0.45 if rising else 0.04), seconds * 0.45)


def wide(x, ms=9):
    """Two channels, the right one a hair late, so it sits around you."""
    d = int(RATE * ms / 1000)
    return np.stack([np.append(x, np.zeros(d)), np.append(np.zeros(d), x) * 0.9], 1)


SOUNDS = {
    "desktop-login": lambda: wide(after((0, hum(3.6)), (1.7, soft(440, 1.4, .5, .07)), (1.95, soft(659.3, 1.5, .6, .06)))),
    "desktop-logout": lambda: wide(hum(2.0, rising=False)),
    "bell": lambda: wide(soft(587.3, .22, .06, .22), 3),
    "dialog-information": lambda: wide(after((0, soft(523.3, .3, .09, .2)), (.09, soft(784, .4, .13, .18))), 4),
    "dialog-question": lambda: wide(after((0, soft(523.3, .3, .09, .2)), (.1, soft(698.5, .4, .13, .18))), 4),
    "dialog-warning": lambda: wide(after((0, soft(392, .35, .1, .26)), (.13, soft(392, .4, .12, .26))), 4),
    "dialog-error": lambda: wide(after((0, soft(233.1, .4, .14, .34)), (.12, soft(174.6, .55, .2, .34))), 5),
    "message-new-instant": lambda: wide(after((0, soft(659.3, .25, .07, .17)), (.08, soft(987.8, .4, .12, .14))), 4),
    "message-new-email": lambda: wide(after((0, soft(587.3, .25, .08, .17)), (.09, soft(880, .25, .08, .15)), (.18, soft(1174.7, .4, .12, .11))), 4),
    "device-added": lambda: wide(after((0, soft(329.6, .2, .06, .24)), (.08, soft(493.9, .3, .1, .22))), 4),
    "device-removed": lambda: wide(after((0, soft(493.9, .2, .06, .24)), (.08, soft(329.6, .3, .1, .22))), 4),
    "power-plug": lambda: wide(soft(196, .5, .16, .3, .5), 5),
    "power-unplug": lambda: wide(soft(262, .5, .16, .3, -.35), 5),
    "battery-low": lambda: wide(after((0, soft(293.7, .3, .1, .26)), (.16, soft(261.6, .3, .1, .26)), (.32, soft(220, .5, .16, .26))), 5),
    "audio-volume-change": lambda: wide(soft(698.5, .09, .025, .18), 2),
    "battery-caution": lambda: wide(after((0, soft(293.7, .3, .1, .24)), (.16, soft(261.6, .5, .15, .24))), 5),
    "battery-full": lambda: wide(after((0, soft(392, .3, .1, .2)), (.14, soft(523.3, .5, .16, .18))), 5),
    "outcome-success": lambda: wide(after((0, soft(523.3, .2, .06, .18)), (.08, soft(659.3, .35, .1, .17))), 4),
    "outcome-failure": lambda: wide(after((0, soft(311.1, .25, .08, .28)), (.1, soft(233.1, .4, .14, .28))), 4),
    "completion-fail": lambda: wide(after((0, soft(329.6, .3, .1, .26)), (.12, soft(261.6, .3, .1, .26)), (.24, soft(196, .6, .2, .28))), 5),
    "completion-success": lambda: wide(after((0, soft(440, .3, .1, .18)), (.1, soft(554.4, .3, .1, .17)), (.2, soft(659.3, .6, .2, .16))), 5),
    "trash-empty": lambda: wide(fade(np.convolve(rng.normal(0, 1, int(RATE * .35)), np.hanning(60) / 30, "same")
                                     * np.exp(-t(.35) / .1) * .22, .01, .1), 6),
}


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    out = Path(sys.argv[1])
    out.mkdir(parents=True, exist_ok=True)
    for name, make in SOUNDS.items():
        pcm = (np.clip(make(), -1, 1) * 32767).astype("<i2").tobytes()
        subprocess.run(["oggenc", "--quiet", "--raw", "--raw-rate", str(RATE), "--raw-chan", "2", "-q", "5",
                        "--serial", "13", "-o", str(out / f"{name}.oga"), "-"], input=pcm, check=True)


if __name__ == "__main__":
    main()
