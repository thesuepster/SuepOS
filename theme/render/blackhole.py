"""The Event Horizon black hole: a ray-traced Schwarzschild black hole with a
thin accretion disk.

Light paths are real: each pixel's photon follows u'' + u = 3u^2 (u = 1/r, mass
1), so the disk's far side arches over the shadow and its underside shows below.
So are the colors: a disk glows like a blackbody whose temperature falls
outwards, and its light is shifted by the disk's own motion (Doppler) and by
gravity. The side turning toward you is brighter and bluer. Only the brightness
range is squeezed, since no screen could show the real one.

Everything is computed once per picture size (trace), and then only the disk's
clouds move (shade). The login screen's shader does the same, from the same maps.
"""
import numpy as np

R_IN, R_OUT = 6.0, 21.0        # the disk starts at the last stable orbit
B_CRIT = 27 ** 0.5             # light aimed closer than this falls in
LOOPS = 1.25                   # turns the innermost gas makes per cloud cycle

# Hottest gas in each phosphor mode, in kelvin. There is no green blackbody: one
# that peaks in the green looks white.
TEMPERATURE = {"amber": 3000.0, "green": 6300.0, "blue": 15000.0}


def _paths(n_b=1400, n_phi=1500):
    """u(b, phi) for light arriving from far away, for a range of aims b.

    The aims crowd around B_CRIT, where a tiny change sends light elsewhere.
    """
    s = np.linspace(-1, 1, n_b)
    b = B_CRIT + np.sign(s) * np.where(s < 0, B_CRIT - 0.02, 45.0) * np.abs(s) ** 4
    phi = np.linspace(0, 3.2 * np.pi, n_phi)
    h = phi[1] - phi[0]
    u, v = np.zeros(n_b), 1 / b
    out = np.empty((n_phi, n_b), np.float32)
    acc = lambda u: 3 * u * u - u
    for i in range(n_phi):
        out[i] = u
        k1u, k1v = v, acc(u)
        k2u, k2v = v + h / 2 * k1v, acc(u + h / 2 * k1u)
        k3u, k3v = v + h / 2 * k2v, acc(u + h / 2 * k2u)
        k4u, k4v = v + h * k3v, acc(u + h * k3u)
        # Once in (u > 1/2) or away again (u < 0), light never comes back.
        gone = (u > 0.5) | (u < 0)
        u = np.where(gone, u, u + h / 6 * (k1u + 2 * k2u + 2 * k3u + k4u))
        v = np.where(gone, 0, v + h / 6 * (k1v + 2 * k2v + 2 * k3v + k4v))
    away = np.where((out < 0).any(0), (out < 0).argmax(0) * h, np.nan)
    return h, out, away


def trace(width, height, half_width=27.0, tilt=9.0, roll=-7.0, center=(0.5, 0.5)):
    """Where each pixel's light comes from.

    half_width: half of the picture's width, in black hole masses.
    tilt: how far above the disk we look from, in degrees.
    Returns the places where it crosses the disk, nearest first: whether it hits,
    the radius r, the angle around the disk, and the color shift.
    """
    h, table, _ = _paths()
    scale = 2 * half_width / width
    x = (np.arange(width) + 0.5 - width * center[0]) * scale
    y = (height * center[1] - np.arange(height) - 0.5) * scale
    x, y = np.meshgrid(x.astype(np.float32), y.astype(np.float32))
    c, s = np.cos(np.radians(roll)), np.sin(np.radians(roll))
    x, y = c * x + s * y, -s * x + c * y

    b = np.maximum(np.hypot(x, y), 1e-3)
    ct, st = np.cos(np.radians(tilt)), np.sin(np.radians(tilt))
    # Path plane: e1 points to us, e2 to where the pixel is on the sky.
    # World axes: z is the disk's axis, we sit in the x-z plane.
    e1 = (ct, 0.0, st)
    px, py = x / b, y / b
    e2 = (-st * py, px, ct * py)

    d = b - B_CRIT
    grid = np.sign(d) * (np.abs(d) / np.where(d < 0, B_CRIT - 0.02, 45.0)) ** 0.25
    col = np.clip((grid + 1) / 2 * (table.shape[1] - 1), 0, table.shape[1] - 1.001)
    c0 = col.astype(np.int32)
    cf = (col - c0).astype(np.float32)

    def u_at(phi):
        row = np.clip(phi / h, 0, table.shape[0] - 1.001)
        r0 = row.astype(np.int32)
        rf = (row - r0).astype(np.float32)
        return ((table[r0, c0] * (1 - cf) + table[r0, c0 + 1] * cf) * (1 - rf)
                + (table[r0 + 1, c0] * (1 - cf) + table[r0 + 1, c0 + 1] * cf) * rf)

    first = np.mod(np.arctan2(-e1[2], e2[2]), np.pi)
    spin = b * px * ct                      # angular momentum about the disk's axis
    layers = []
    for k in range(3):
        phi = first + k * np.pi
        u = u_at(phi)
        hit = (u > 1 / R_OUT) & (u < 1 / R_IN)
        r = 1 / np.where(hit, u, 1 / R_IN)
        wx = e1[0] * np.cos(phi) + e2[0] * np.sin(phi)
        wy = e1[1] * np.cos(phi) + e2[1] * np.sin(phi)
        shift = np.sqrt(1 - 3 / r) / (1 + r ** -1.5 * spin)
        layers.append({"hit": hit, "r": r.astype(np.float32),
                       "angle": np.arctan2(wy, wx).astype(np.float32),
                       "shift": shift.astype(np.float32)})
    return {"layers": layers, "b": b}


def clouds(width=1024, height=512, seed=13):
    """Streaky noise, seamless around the disk (x) and stretched along it."""
    rng = np.random.default_rng(seed)
    out = np.zeros((height, width), np.float32)
    total = 0
    for nx, ny, amp in ((3, 10, 1.0), (6, 26, .8), (13, 60, .6), (28, 130, .42), (60, 250, .28)):
        g = rng.random((ny + 1, nx)).astype(np.float32)
        ys = np.linspace(0, ny - 1e-4, height)
        xs = np.arange(width) / width * nx
        y0, x0 = ys.astype(int), xs.astype(int)
        fy, fx = ys - y0, xs - x0
        fy, fx = fy * fy * (3 - 2 * fy), fx * fx * (3 - 2 * fx)
        x1 = (x0 + 1) % nx
        a = g[y0][:, x0] * (1 - fx) + g[y0][:, x1] * fx
        b = g[y0 + 1][:, x0] * (1 - fx) + g[y0 + 1][:, x1] * fx
        out += amp * (a * (1 - fy)[:, None] + b * fy[:, None])
        total += amp
    out /= total
    lo, hi = np.percentile(out, (1, 99))
    return np.clip((out - lo) / (hi - lo), 0, 1).astype(np.float32)


def blackbody(kelvin):
    """Linear sRGB of a glowing body, at equal brightness (max channel 1)."""
    t = np.asarray(kelvin, np.float64)[..., None]
    nm = np.arange(380, 781, 5.0)
    planck = (nm / 560.0) ** -5 / np.expm1(1.4388e7 / (nm * t))
    g = lambda mu, a, b: np.exp(-0.5 * ((nm - mu) / np.where(nm < mu, a, b)) ** 2)
    # CIE 1931 eye response (Wyman, Sloan and Shirley's fit).
    xbar = 1.056 * g(599.8, 37.9, 31.0) + 0.362 * g(442.0, 16.0, 26.7) - 0.065 * g(501.1, 20.4, 26.2)
    ybar = 0.821 * g(568.8, 46.9, 40.5) + 0.286 * g(530.9, 16.3, 31.1)
    zbar = 1.217 * g(437.0, 11.8, 36.0) + 0.681 * g(459.0, 26.0, 13.8)
    xyz = np.stack([(planck * w).sum(-1) for w in (xbar, ybar, zbar)], -1)
    rgb = xyz @ np.array([[3.2406, -1.5372, -0.4986], [-0.9689, 1.8758, 0.0415],
                          [0.0557, -0.2040, 1.0570]]).T
    rgb = np.maximum(rgb, 0)
    return rgb / rgb.max(-1, keepdims=True)


LUT_MIN, LUT_MAX = 800.0, 40000.0


def blackbody_lut(n=512):
    """The colors from LUT_MIN to LUT_MAX kelvin, evenly spaced in log(T)."""
    return blackbody(np.geomspace(LUT_MIN, LUT_MAX, n)).astype(np.float32)


# Hottest point of the standard thin disk's temperature curve, so it peaks at 1.
_PEAK = (49 / 36 * R_IN) ** -0.75 * (1 - (36 / 49) ** 0.5) ** 0.25


def disk_temperature(r):
    """Standard thin disk (Shakura and Sunyaev), 1 at its hottest."""
    return r ** -0.75 * np.maximum(1 - np.sqrt(R_IN / r), 0) ** 0.25 / _PEAK


def shade(tr, noise, lut, kelvin, phase, exposure=1.0):
    """Light from the disk, linear RGB. phase 0..1 is one seamless cloud cycle."""
    h, w = tr["b"].shape
    img = np.zeros((h, w, 3), np.float32)
    clear = np.ones((h, w), np.float32)
    nh, nw = noise.shape
    for layer in tr["layers"]:
        m = layer["hit"]
        r, angle, shift = layer["r"][m], layer["angle"][m], layer["shift"][m]
        row = np.clip((r - R_IN) / (R_OUT - R_IN) * (nh - 1), 0, nh - 1.001)
        r0 = row.astype(np.int32)
        rf = row - r0
        # The gas near the hole overtakes the gas further out, which would wind the
        # clouds up forever. Two copies, each unwinding while the other shows.
        turn = LOOPS * (R_IN / r) ** 1.5
        dens = 0
        for k in (0.0, 0.5):
            p = (phase + k) % 1.0
            xs = ((angle / (2 * np.pi) + k * 0.37 - turn * (p - 0.5)) % 1.0) * nw
            x0 = xs.astype(np.int32) % nw
            xf = xs - np.floor(xs)
            x1 = (x0 + 1) % nw
            n = ((noise[r0, x0] * (1 - xf) + noise[r0, x1] * xf) * (1 - rf)
                 + (noise[r0 + 1, x0] * (1 - xf) + noise[r0 + 1, x1] * xf) * rf)
            dens = dens + n * (1 - abs(2 * p - 1))
        temp = disk_temperature(r) * shift
        edge = np.clip((R_OUT - r) / 7.0, 0, 1) ** 1.5
        light = temp ** 4 * (0.05 + 2.0 * dens ** 3) * edge * exposure
        cover = np.clip(edge * (0.35 + 1.1 * dens) * 1.3, 0, 1) * np.clip((r - R_IN) / 0.5, 0, 1)
        t = np.clip(np.log(np.maximum(temp * kelvin, LUT_MIN) / LUT_MIN) / np.log(LUT_MAX / LUT_MIN), 0, 1)
        color = lut[(t * (len(lut) - 1)).astype(np.int32)]
        img[m] += color * (light * clear[m])[:, None]
        clear[m] *= 1 - cover
    return img, clear


def blur(img, sigma):
    """Wide soft blur (three box passes)."""
    k = max(1, int(sigma))
    for axis in (0, 1):
        for _ in range(3):
            pad = [(0, 0)] * img.ndim
            pad[axis] = (k + 1, k)
            c = np.cumsum(np.pad(img, pad, mode="edge"), axis, dtype=np.float64)
            n = c.shape[axis]
            img = ((np.take(c, range(2 * k + 1, n), axis) - np.take(c, range(0, n - 2 * k - 1), axis))
                   / (2 * k + 1)).astype(np.float32)
    return img


def bloom(img, strength=0.07):
    """The glow around bright light, worked out at quarter size."""
    h, w = img.shape[:2]
    qh, qw = h // 4, w // 4
    small = np.minimum(img[:qh * 4, :qw * 4], 4).reshape(qh, 4, qw, 4, 3).mean((1, 3))
    glow = blur(small, w / 260) * 0.6 + blur(small, w / 70) * 0.9 + blur(small, w / 26) * 0.6
    ys = np.clip((np.arange(h) + .5) / 4 - .5, 0, qh - 1.001)
    xs = np.clip((np.arange(w) + .5) / 4 - .5, 0, qw - 1.001)
    y0, x0 = ys.astype(int), xs.astype(int)
    fy, fx = (ys - y0)[:, None, None].astype(np.float32), (xs - x0)[None, :, None].astype(np.float32)
    rows = lambda y: glow[y][:, x0] * (1 - fx) + glow[y][:, x0 + 1] * fx
    return strength * (rows(y0) * (1 - fy) + rows(y0 + 1) * fy)


def to_srgb(linear):
    """Squeeze the brightness range without washing out the color, then encode."""
    peak = linear.max(-1, keepdims=True)
    x = linear * (1 - np.exp(-peak)) / np.maximum(peak, 1e-6)
    # Very bright light does whiten a little, as it does to the eye.
    x = x + (np.clip(peak - 1.2, 0, 6) / 6) ** 1.0 * 0.35 * (1 - x)
    x = np.clip(x, 0, 1)
    s = np.where(x <= 0.0031308, 12.92 * x, 1.055 * x ** (1 / 2.4) - 0.055)
    return s


def lensed_stars(size, count, seed, half_width=27.0, center=(0.5, 0.5), dist=60.0, bright=1.0):
    """Stars behind the black hole, bent around it, linear RGB.

    Each star shows up twice: pushed outwards on its own side, and faintly on the
    other side, close to the shadow. Bending also makes it brighter or dimmer.
    """
    h, table, away = _paths()
    s = np.linspace(-1, 1, table.shape[1])
    aim = B_CRIT + np.sign(s) * np.where(s < 0, B_CRIT - 0.02, 45.0) * np.abs(s) ** 4
    ok = np.isfinite(away) & (aim > B_CRIT)
    aim, turn = aim[ok], away[ok] - aim[ok] / dist      # falls as aim grows
    w, ht = size
    rng = np.random.default_rng(seed)
    reach = 1.25 * half_width / dist
    sx, sy = rng.uniform(-reach, reach, count), rng.uniform(-reach, reach, count)
    theta, side = np.hypot(sx, sy), np.arctan2(sy, sx)
    mag = np.minimum((rng.pareto(1.5, count) + 0.2) * 0.05 * bright, 1.6)
    color = blackbody(np.clip(rng.lognormal(8.65, 0.38, count), 2600, 25000))
    img = np.zeros((ht, w, 3), np.float32)
    scale = w / (2 * half_width)
    for sign in (1, -1):
        b = np.interp(-(np.pi - sign * theta), -turn, aim, left=np.nan, right=np.nan)
        b2 = np.interp(-(np.pi - sign * (theta + 1e-3)), -turn, aim, left=np.nan, right=np.nan)
        gain = np.abs(b * (b2 - b) / 1e-3) / (dist ** 2 * np.maximum(theta, 1e-3))
        x = w * center[0] + sign * b * np.cos(side) * scale
        y = ht * center[1] - sign * b * np.sin(side) * scale
        keep = np.isfinite(b) & np.isfinite(gain) & (x > 1) & (x < w - 2) & (y > 1) & (y < ht - 2)
        light = np.minimum(mag * np.clip(gain, 0, 6), 1.6)[keep]
        xi, yi, c = x[keep].astype(int), y[keep].astype(int), color[keep] * light[:, None]
        np.add.at(img, (yi, xi), c.astype(np.float32))
        big = light > 0.35
        for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
            np.add.at(img, (yi[big] + dy, xi[big] + dx), c[big].astype(np.float32) * 0.3)
    return img
