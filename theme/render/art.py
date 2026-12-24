#!/usr/bin/env python3
"""Draws every picture in the Event Horizon theme.

Usage: art.py <output-dir> [part ...]

Parts: wallpapers, login, splash, grub, installer, logo. All of them by default.
Pictures come out the same every time, so nothing drawn is kept in git.
"""
import sys
import tomllib
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFont

import blackhole as bh

ROOT = Path(__file__).resolve().parent.parent
FONTS = ROOT / "fonts"
MODES = tomllib.loads((ROOT / "palettes.toml").read_text())
EXPOSURE = 2.6
SPLASH_FRAMES = 40
OS = tomllib.loads((ROOT.parent / "suepos.toml").read_text())["os"]
LOGO = OS["codename"]                        # the word on every screen: "andromeda"


def rgb(color):
    return tuple(int(color[i:i + 2], 16) for i in (1, 3, 5))


def font(name, size):
    return ImageFont.truetype(str(FONTS / name), size)


def picture(srgb, seed=1):
    """0..1 floats to an 8-bit picture, with a little noise so dark skies don't band."""
    noise = np.random.default_rng(seed).random(srgb.shape[:2] + (1,), np.float32)
    return Image.fromarray(np.clip(srgb * 255 + noise, 0, 255).astype(np.uint8))


def save(img, path, **kw):
    path.parent.mkdir(parents=True, exist_ok=True)
    img.save(path, **kw)


# --- the dotted logo -----------------------------------------------------------

def dotted(text, height, color, scatter=0.0, seed=7, rows=17):
    """Text made of glowing dots, some of them drifting off to the right."""
    rng = np.random.default_rng(seed)
    f = font("SpaceMono-Bold.ttf", 200)
    x0, y0, x1, y1 = f.getbbox(text)
    big = Image.new("L", (x1 - x0, y1 - y0))
    ImageDraw.Draw(big).text((-x0, -y0), text, 255, f)
    cols = round(rows * big.width / big.height)
    grid = np.asarray(big.resize((cols, rows), Image.BOX)) / 255
    step = height / rows
    ss = 4                                   # drawn larger, then shrunk smoothly
    extra = int(scatter * cols)
    w, h = int((cols + extra + 1) * step), int(height + step)
    im = Image.new("L", (w * ss, h * ss))
    d = ImageDraw.Draw(im)
    for (r, c), cover in np.ndenumerate(grid):
        if cover < 0.42:
            continue
        x, y, size, glow = c + 0.5, r + 0.5, 0.40, 0.78 + 0.22 * rng.random()
        far = c / cols
        if scatter and rng.random() < max(0, far - 0.5) * 0.6:
            drift = rng.exponential(extra * 0.35)
            x, y = x + drift, y + rng.normal(0, 0.5 + drift * 0.12)
            size, glow = size * rng.uniform(0.35, 0.8), glow * np.exp(-drift / (extra + 1) * 1.6)
        d.ellipse([(x - size) * step * ss, (y - size) * step * ss,
                   (x + size) * step * ss, (y + size) * step * ss], fill=int(255 * glow))
    out = Image.new("RGBA", (w, h), rgb(color) + (0,))
    out.putalpha(im.resize((w, h), Image.LANCZOS))
    return out.crop((out.getbbox()[0], 0, w, h))


def heading(text, size, color):
    """VT323 text behind a ■, which VT323 itself doesn't have."""
    t = text_image(text, "VT323-Regular.ttf", size, color)
    box = t.height - 4
    im = Image.new("RGBA", (t.width + box + size // 3, t.height), rgb(color) + (0,))
    ImageDraw.Draw(im).rectangle([0, 2, box - 1, 1 + box], rgb(color) + (255,))
    im.paste(t, (box + size // 3, 0))
    return im


def text_image(text, name, size, color, pad=2):
    f = font(name, size)
    x0, y0, x1, y1 = f.getbbox(text)
    im = Image.new("RGBA", (x1 - x0 + 2 * pad, y1 - y0 + 2 * pad), rgb(color) + (0,))
    ImageDraw.Draw(im).text((pad - x0, pad - y0), text, rgb(color) + (255,), f)
    return im


def rounded(size, fill, outline, radius=6, width=1):
    im = Image.new("RGBA", size, (0, 0, 0, 0))
    ImageDraw.Draw(im).rounded_rectangle([0, 0, size[0] - 1, size[1] - 1], radius, fill, outline, width)
    return im


# --- black hole pictures -------------------------------------------------------

class Hole:
    """One traced view, lit in any phosphor mode."""

    def __init__(self, size, **view):
        self.size, self.view = size, view
        self.trace = bh.trace(*size, **view)
        self.noise, self.lut = bh.clouds(), bh.blackbody_lut()

    def sky(self, count, bright=1.0, seed=3):
        v = {k: self.view[k] for k in ("half_width", "center") if k in self.view}
        return bh.lensed_stars(self.size, count, seed, bright=bright, **v)

    def light(self, mode, phase=0.3, sky=None):
        img, clear = bh.shade(self.trace, self.noise, self.lut, MODES[mode]["disk"], phase, EXPOSURE)
        img += bh.bloom(img)
        return img if sky is None else img + sky * clear[..., None]


def wallpapers(out):
    size = (3840, 2160)
    hole = Hole(size, half_width=31.0, center=(0.56, 0.5))
    sky = hole.sky(9000)
    for mode in MODES:
        img = picture(bh.to_srgb(hole.light(mode, sky=sky)))
        save(img, out / f"wallpapers/hole-{mode}.jpg", quality=93)
    del hole, sky
    for mode, p in MODES.items():
        save(star_chart(size, p), out / f"wallpapers/stars-{mode}.jpg", quality=93)
        save(star_chart(size, p | p["paper"], paper=True), out / f"wallpapers/stars-{mode}-light.jpg", quality=93)


# The constellation behind the codename: name, right ascension and declination in
# degrees, magnitude, temperature. The rest of the sky is made up.
ANDROMEDA = {
    "Alpheratz": (2.097, 29.090, 2.06, 13800), "Mirach": (17.433, 35.621, 2.05, 3800),
    "Almach": (30.975, 42.330, 2.10, 4300), "δ": (9.832, 30.861, 3.27, 4360),
    "μ": (14.188, 38.499, 3.87, 8000), "ν": (12.454, 41.079, 4.53, 15000),
    "51": (24.498, 48.628, 3.57, 4700), "υ": (24.199, 41.405, 4.09, 6100),
    "φ": (17.375, 47.242, 4.25, 13000), "ξ": (20.585, 45.529, 4.88, 4700),
    "π": (9.220, 33.719, 4.36, 16000), "ε": (9.639, 29.312, 4.37, 5000),
    "ζ": (11.835, 24.267, 4.06, 4600), "η": (14.302, 23.418, 4.42, 4900),
    "ο": (345.480, 42.326, 3.62, 14000), "λ": (354.391, 46.458, 3.82, 4800),
    "κ": (355.102, 44.334, 4.14, 11000), "ι": (354.534, 43.268, 4.29, 13000),
}
LINES = ["Alpheratz δ Mirach Almach", "Mirach μ ν φ 51", "δ ε ζ η", "δ π", "λ κ ι ο"]
M31 = (10.685, 41.269)


def star_chart(size, p, paper=False):
    """The desktop: a quiet sky with the real Andromeda constellation in it.

    The light version is what a photographic plate of the same sky looks like:
    a negative, dark stars on a pale plate.
    """
    w, h = size
    rng = np.random.default_rng(31)

    def place(ra, dec):
        # Gnomonic projection around the constellation; east is left, as in the sky.
        a, d, d0 = np.radians(((ra - 14 + 180) % 360) - 180), np.radians(dec), np.radians(36)
        c = np.sin(d0) * np.sin(d) + np.cos(d0) * np.cos(d) * np.cos(a)
        x = np.cos(d) * np.sin(a) / c
        y = (np.cos(d0) * np.sin(d) - np.sin(d0) * np.cos(d) * np.cos(a)) / c
        return w * 0.64 - x * w * 0.80, h * 0.44 - y * w * 0.80

    img = np.zeros((h, w, 3), np.float32)
    n = 15000
    mag = np.minimum((rng.pareto(1.5, n) + 0.2) * 0.085, 1.2)
    color = bh.blackbody(np.clip(rng.lognormal(8.65, 0.38, n), 2600, 25000)) * mag[:, None]
    # The Milky Way runs just above Andromeda, so stars crowd towards the top.
    x, y = rng.integers(2, w - 2, n), (2 + rng.beta(0.75, 1.15, n) * (h - 5)).astype(int)
    img[y, x] += color
    big = mag > 0.3
    for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
        img[y[big] + dy, x[big] + dx] += color[big] * 0.35

    def dot(cx, cy, radius, col):
        r = int(radius * 5) + 2
        yy, xx = np.mgrid[int(cy) - r:int(cy) + r + 1, int(cx) - r:int(cx) + r + 1]
        d = np.hypot(xx - cx, yy - cy)
        lit = np.exp(-(d / radius) ** 2 * 1.4) * 1.5 + 0.10 * np.exp(-d / radius)
        img[yy[0, 0]:yy[-1, 0] + 1, xx[0, 0]:xx[0, -1] + 1] += lit[..., None] * col

    for ra, dec, m, kelvin in ANDROMEDA.values():
        dot(*place(ra, dec), 2.2 + 1.7 * max(0, 5 - m), bh.blackbody(np.array(kelvin)))
    # The galaxy itself: three degrees long, tilted 35 degrees east of north.
    gx, gy = place(*M31)
    px = w * 0.80 * np.radians(1)
    r = int(px * 3)
    yy, xx = np.mgrid[int(gy) - r:int(gy) + r, int(gx) - r:int(gx) + r]
    a = np.radians(35)
    along = ((xx - gx) * -np.sin(a) + (yy - gy) * -np.cos(a)) / px
    across = ((xx - gx) * np.cos(a) - (yy - gy) * np.sin(a)) / px
    d = np.hypot(along, across / 0.27)
    glow = 0.30 * np.exp(-d * 2.1) + 0.8 * np.exp(-(d / 0.10) ** 2)
    img[yy[0, 0]:yy[-1, 0] + 1, xx[0, 0]:xx[0, -1] + 1] += glow[..., None] * bh.blackbody(np.array(5000.0))

    sky = bh.to_srgb(img)
    bg, accent = np.array(rgb(p["bg"])) / 255, np.array(rgb(p["accent"])) / 255
    # Faint drifts of dust, worked out small and scaled up smoothly.
    q = bh.clouds(256, 256, seed=5)
    dust = Image.fromarray((q * 255).astype(np.uint8)).resize((24, 14), Image.BOX).resize((w, h), Image.BICUBIC)
    dust = (np.asarray(dust) / 255)[..., None] ** 2
    fall = np.clip(1 - np.hypot((np.arange(w) / w - .1)[None, :], (np.arange(h) / h - 1.05)[:, None]), 0, 1)[..., None] ** 2
    band = np.exp(-((np.arange(h)[:, None] / h + 0.12 - 0.10 * (np.arange(w) / w)[None, :]) / 0.30) ** 2)[..., None]
    if paper:
        base = bg * (1 - 0.05 * dust - 0.06 * dust * band) - 0.03 * fall
        ink = sky.max(-1, keepdims=True)
        srgb = base * (1 - 0.8 * ink) + np.array(rgb(p["text"])) / 255 * 0.8 * ink
    else:
        base = bg * 0.75 + accent * (0.035 * dust + 0.085 * fall + band * (0.03 + 0.16 * dust))
        srgb = base + sky * (1 - base)
    im = picture(srgb)

    over = Image.new("RGBA", (w * 2, h * 2))         # lines, drawn at twice the size
    d2 = ImageDraw.Draw(over)
    ink = rgb(p["accent"])
    for path in LINES:
        pts = [np.array(place(*ANDROMEDA[s][:2])) for s in path.split()]
        for a_, b_ in zip(pts, pts[1:]):
            u = (b_ - a_) / np.hypot(*(b_ - a_))
            a2, b2 = (a_ + u * 26) * 2, (b_ - u * 26) * 2
            d2.line([*a2, *b2], fill=ink + (105,), width=4)
    over = over.resize((w, h), Image.LANCZOS)
    d = ImageDraw.Draw(over)
    small = font("SpaceMono-Regular.ttf", 26)
    for name in ("Alpheratz", "Mirach", "Almach"):
        cx, cy = place(*ANDROMEDA[name][:2])
        d.text((cx + 26, cy + 14), name, ink + (165,), small)
    d.text((gx + 60, gy + 24), "M31", ink + (165,), small)
    im.paste(over, (0, 0), over)
    return im


# --- login screen --------------------------------------------------------------

LOGIN = (1600, 900)


def login(out):
    """Maps for the login screen's shader: for each pixel, which bit of the disk its
    light left from. The shader then only has to move the clouds."""
    hole = Hole(LOGIN, half_width=29.0, center=(0.5, 0.46))
    two = lambda v: ((np.clip(v, 0, 1) * 65535).astype(np.uint16) >> 8,
                     (np.clip(v, 0, 1) * 65535).astype(np.uint16) & 255)
    for i, layer in enumerate(hole.trace["layers"][:2]):
        m = layer["hit"]
        r = two(np.where(m, (layer["r"] - bh.R_IN) / (bh.R_OUT - bh.R_IN), 0))
        a = two(np.where(m, layer["angle"] / (2 * np.pi) % 1.0, 0))
        shift = np.where(m, np.clip(layer["shift"] / 2, 0, 1), 0) * 255
        for name, bands in ((f"r{i}", (*r, shift)), (f"a{i}", (*a, m * 255.0))):
            save(Image.fromarray(np.stack(bands, -1).astype(np.uint8)), out / f"login/{name}.png")
    # One extra column, so smoothing works across the seam.
    n = np.concatenate([hole.noise, hole.noise[:, :1]], 1)
    save(Image.fromarray((n * 255).astype(np.uint8)), out / "login/clouds.png")
    # Square roots, because the dim colors need the finer steps.
    save(Image.fromarray((np.sqrt(hole.lut)[None] * 255 + .5).astype(np.uint8)), out / "login/heat.png")
    sky = hole.sky(2600)
    # The thin inner ring stays still, so it can be drawn finely beforehand.
    w, h = LOGIN
    fine = bh.trace(w * 3, h * 3, half_width=29.0, center=(0.5, 0.46))
    fine["layers"] = fine["layers"][2:]
    for mode, p in MODES.items():
        full, clear = bh.shade(hole.trace, hole.noise, hole.lut, p["disk"], 0.3, EXPOSURE)
        glow = bh.bloom(full)
        ring, _ = bh.shade(fine, hole.noise, hole.lut, p["disk"], 0.3, EXPOSURE)
        ring = ring.reshape(h, 3, w, 3, 3).mean((1, 3))
        save(picture(bh.to_srgb(ring + glow + sky)), out / f"login/back-{mode}.png")
        save(picture(bh.to_srgb(full + glow + sky * clear[..., None])), out / f"login/still-{mode}.jpg", quality=94)
        save(dotted(LOGO, 150, p["accent"], scatter=0.12), out / f"login/logo-{mode}.png")


# --- boot splash ---------------------------------------------------------------

def splash(out):
    w, h = 800, 450
    hole = Hole((w * 2, h * 2), half_width=27.5)     # twice the size, then shrunk
    # The picture sits on plain black, so its glow has to end inside it.
    x, y = np.linspace(-1, 1, w), np.linspace(-1, 1, h)
    fade = np.clip((1 - np.abs(x)[None, :] ** 6) * (1 - np.abs(y)[:, None] ** 4), 0, 1)[..., None]
    rng = np.random.default_rng(1)
    dither = rng.random((h, w, 1), np.float32)
    for mode, p in MODES.items():
        d = out / f"splash/{mode}"
        frames = []
        for i in range(SPLASH_FRAMES):
            img = hole.light(mode, phase=i / SPLASH_FRAMES)
            img = img.reshape(h, 2, w, 2, 3).mean((1, 3))
            frames.append(np.clip(bh.to_srgb(img) * fade * 255 + dither * fade, 0, 255).astype(np.uint8))
        # The disk's colors sit close together, so 256 of them do, and the files
        # that have to be read at every start stay small.
        sample = Image.fromarray(np.concatenate(frames[::10], 0)).quantize(255, Image.MEDIANCUT)
        for i, f in enumerate(frames):
            save(Image.fromarray(f).quantize(palette=sample, dither=Image.NONE), d / f"disk-{i:02d}.png")
        splash_parts(d, p)


def splash_parts(d, p):
    save(dotted(LOGO, 72, p["accent"], scatter=0.10), d / "logo.png")
    # A star, and the same star streaking in from 24 directions.
    save(streak(3, p["bright"]), d / "star.png")
    base = streak(64, p["bright"])
    for i in range(24):
        save(base.rotate(-i * 15, Image.BICUBIC, expand=True), d / f"streak-{i:02d}.png")
    save(rounded((420, 46), rgb(p["bg"]) + (255,), rgb(p["accent"]) + (255,), 4), d / "entry.png")
    save(rounded((12, 20), rgb(p["accent"]) + (255,), None, 0), d / "bullet.png")
    save(heading("DISK PASSWORD", 30, p["accent"]), d / "ask.png")


def streak(length, color):
    im = Image.new("RGBA", (length, 3), rgb(color) + (0,))
    a = np.zeros((3, length))
    a[1] = np.linspace(0.1, 1, length)
    a[0] = a[2] = a[1] * 0.35
    im.putalpha(Image.fromarray((a * 255).astype(np.uint8)))
    return im


# --- boot menu -----------------------------------------------------------------

def grub(out):
    for mode, p in MODES.items():
        d = out / f"grub/{mode}"
        save(dotted(LOGO, 78, p["accent"], scatter=0.12), d / "logo.png")
        # The chosen entry: a filled bar in nine slices.
        box = rounded((24, 24), rgb(p["accent"]) + (255,), None, 4)
        slices(box, 4, d, "select")
        edge = rounded((24, 24), (0, 0, 0, 255), rgb(p["line"]) + (255,), 4)
        slices(edge, 8, d, "frame")
        # The live ISO's old-style BIOS menu wants one 640x480 picture.
        im = Image.new("RGB", (640, 480))
        logo = dotted(LOGO, 62, p["accent"], scatter=0.12)
        im.paste(logo, (48, 48), logo)
        ImageDraw.Draw(im).text((50, 132), f"{OS['name']} {OS['version']}", rgb(p["dim"]), font("VT323-Regular.ttf", 26))
        save(im, d / "bios.png")


def slices(box, cut, d, name):
    w, h = box.size
    xs, ys = (0, cut, w - cut, w), (0, cut, h - cut, h)
    for tag, i, j in (("nw", 0, 0), ("n", 1, 0), ("ne", 2, 0), ("w", 0, 1), ("c", 1, 1), ("e", 2, 1),
                      ("sw", 0, 2), ("s", 1, 2), ("se", 2, 2)):
        save(box.crop((xs[i], ys[j], xs[i + 1], ys[j + 1])), d / f"{name}_{tag}.png")


# --- installer -----------------------------------------------------------------

def installer(out):
    for mode, p in MODES.items():
        installer_mode(out / f"installer/{mode}", mode, p)


def installer_mode(d, mode, p):
    hole = Hole((1720, 600), half_width=41.0)
    save(picture(bh.to_srgb(hole.light(mode, sky=hole.sky(1400)))).resize((860, 300), Image.LANCZOS), d / "welcome.png")
    hole = Hole((1800, 1200), half_width=30.0, center=(0.62, 0.42))
    save(picture(bh.to_srgb(hole.light(mode, sky=hole.sky(3000)))), d / "slide-hole.jpg", quality=92)
    chart = star_chart((3840, 2160), p)
    save(chart.crop((960, 180, 3300, 1740)).resize((1800, 1200), Image.LANCZOS), d / "slide-stars.jpg", quality=92)
    save(text_image(LOGO, "SpaceMono-Bold.ttf", 90, p["accent"]), d / "wordmark.png")
    save(mark(128, p["accent"]), d / "icon.png")
    arrow = Image.new("RGBA", (48, 48), (0, 0, 0, 0))
    ImageDraw.Draw(arrow).polygon([(6, 14), (42, 14), (24, 36)], rgb(p["accent"]) + (255,))
    save(arrow.resize((12, 12), Image.LANCZOS), d / "down.png")


# --- logo ----------------------------------------------------------------------

def mark(size, color, ss=8):
    """The SuepOS mark: the bent disk as a ring, thicker on the side coming toward
    you, and the disk itself crossing in front. Plain enough for 16 pixels."""
    n = size * ss
    y, x = np.mgrid[0:n, 0:n] / n - 0.5 + 0.5 / n
    a = np.radians(-9)
    x, y = x * np.cos(a) - y * np.sin(a), x * np.sin(a) + y * np.cos(a)
    ring = (np.hypot(x, y + 0.02) < 0.335) & (np.hypot(x - 0.022, y + 0.02) > 0.235)
    # The disk is a thin lens shape: where two large circles overlap.
    lens = lambda grow: np.hypot(x, np.abs(y - 0.045) + 2.0) < 2.055 + grow
    gap = lens(0.035) & (np.abs(x) < 0.40)
    shape = (ring & ~gap) | lens(0)
    out = Image.new("RGBA", (size, size), rgb(color) + (0,))
    out.putalpha(Image.fromarray((shape * 255).astype(np.uint8)).resize((size, size), Image.BOX))
    return out


def logo(out):
    for mode, p in MODES.items():
        for size in (32, 48, 64, 128, 256):
            save(mark(size, p["accent"]), out / f"logo/{mode}-{size}.png")


PARTS = {f.__name__: f for f in (wallpapers, login, splash, grub, installer, logo)}

if __name__ == "__main__":
    if len(sys.argv) < 2 or any(p not in PARTS for p in sys.argv[2:]):
        sys.exit(__doc__)
    for part in sys.argv[2:] or PARTS:
        PARTS[part](Path(sys.argv[1]))
        print(f"  drew {part}", flush=True)
