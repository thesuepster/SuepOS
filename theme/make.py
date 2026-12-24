#!/usr/bin/env python3
"""Puts the Event Horizon theme together.

Usage: make.py <pictures> <destdir>

<pictures> is what render/art.py and render/sounds.py wrote. Everything lands in
<destdir> as it will sit on the disk (debian/rules runs this). Colors come from
palettes.toml; files/ holds the parts written by hand, where @accent@ and the
like are filled in for each phosphor mode.
"""
import gzip
import json
import math
import random
import shutil
import subprocess
import sys
import tarfile
import tomllib
from pathlib import Path

HERE = Path(__file__).resolve().parent
FILES = HERE / "files"
PALETTES = tomllib.loads((HERE / "palettes.toml").read_text())
SPLASH_FRAMES = 40
KEYS = ("accent", "bright", "text", "dim", "line", "bg", "panel", "raised")

# The terminal's 16 colors before they are pulled toward the mode's own: black,
# red, green, yellow, blue, magenta, cyan, white. Red stays red in every mode.
ANSI = ["#1c1a17", "#ff4f3a", "#8ed14b", "#ffc233", "#5aa9e6", "#d982b5", "#5fd0b5", "#e6ddcc"]
ANSI_LIGHT = ["#2b2620", "#b8200c", "#3d7a10", "#8a5a00", "#1b5f9e", "#9a2f73", "#0f7565", "#6b6355"]


def rgb(c):
    return tuple(int(c[i:i + 2], 16) for i in (1, 3, 5))


def mix(a, b, t):
    return "#%02x%02x%02x" % tuple(round(x + (y - x) * t) for x, y in zip(rgb(a), rgb(b)))


def triple(c):
    return "%d,%d,%d" % rgb(c)


class Look:
    """One phosphor mode, dark or light."""

    def __init__(self, mode, light=False):
        p = PALETTES[mode]
        self.mode, self.light, self.disk = mode, light, p["disk"]
        self.name = p["name"] + (" Light" if light else "")
        src = p["paper"] if light else p
        for k in KEYS:
            setattr(self, k, src[k])
        self.id = f"org.suepos.eventhorizon.{mode}" + (".light" if light else "")
        self.scheme = f"EventHorizon{p['name']}" + ("Light" if light else "")
        self.wallpaper = f"{CODENAME}-{p['name']}" + ("-Light" if light else "")
        self.hole = f"BlackHole-{p['name']}"
        self.icons = "event-horizon" + ("-light" if light else "")

    def fill(self, text, **more):
        r, g, b = rgb(self.accent)
        values = {k: getattr(self, k) for k in KEYS + ("mode", "name", "id", "scheme", "wallpaper", "hole", "icons")}
        values |= {"kelvin": self.disk, "frames": SPLASH_FRAMES, "version": VERSION,
                   "r": f"{r / 255:.3f}", "g": f"{g / 255:.3f}", "b": f"{b / 255:.3f}",
                   "accent_rgb": triple(self.accent), "bg_rgb": triple(self.bg)} | more
        for k, v in values.items():
            text = text.replace(f"@{k}@", str(v))
        return text


def os_info():
    with open(HERE.parent / "suepos.toml", "rb") as f:
        return tomllib.load(f)["os"]


VERSION = f"{os_info()['version']}"
CODENAME = os_info()["codename"].capitalize()
DARK = [Look(m) for m in PALETTES]
LOOKS = DARK + [Look(m, light=True) for m in PALETTES]


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


def copy(src, dest):
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy(src, dest)


# --- fonts, wallpapers, icons, sounds --------------------------------------------

def shared(art, root):
    fonts = root / "usr/share/fonts/truetype/suepos"
    for f in (HERE / "fonts").glob("*.ttf"):
        copy(f, fonts / f.name)
    with tarfile.open(HERE / "fonts/SpaceMonoNerdFont.tar.xz") as t:
        for m in t.getmembers():
            if m.isfile() and "/" not in m.name and m.name.endswith(".ttf"):
                (fonts / m.name).write_bytes(t.extractfile(m).read())

    walls = root / "usr/share/wallpapers"
    meta = lambda i, n: json.dumps({"KPlugin": {"Id": i, "Name": n, "License": "MIT",
                                                "Authors": [{"Name": "SuepOS"}]}}, indent=2) + "\n"
    # Light and dark are wallpapers of their own: one that holds both shows up as
    # half of each in the list. `phosphor` reads the mode from these folder names.
    for look in LOOKS:
        d = walls / look.wallpaper
        write(d / "metadata.json", meta(look.wallpaper, f"{CODENAME} {look.name}"))
        copy(art / f"wallpapers/stars-{look.mode}{'-light' if look.light else ''}.jpg", d / "contents/images/3840x2160.jpg")
    for look in DARK:
        d = walls / look.hole
        write(d / "metadata.json", meta(look.hole, f"Black Hole {look.name}"))
        copy(art / f"wallpapers/hole-{look.mode}.jpg", d / "contents/images/3840x2160.jpg")

    shutil.copytree(art / "icons", root / "usr/share/icons", symlinks=True, dirs_exist_ok=True)

    for size in (32, 48, 64, 128, 256):
        copy(art / f"logo/amber-{size}.png", root / f"usr/share/icons/hicolor/{size}x{size}/apps/suepos.png")
    copy(FILES / "suepos-symbolic.svg", root / "usr/share/icons/hicolor/scalable/apps/suepos-symbolic.svg")
    copy(art / "logo/amber-256.png", root / "usr/share/pixmaps/suepos.png")
    shutil.copytree(art / "sounds", root / "usr/share/sounds/suepos/stereo", dirs_exist_ok=True)
    copy(FILES / "plasma_workspace.notifyrc", root / "etc/xdg/plasma_workspace.notifyrc")
    copy(FILES / "sounds.theme", root / "usr/share/sounds/suepos/index.theme")


# --- Plasma ------------------------------------------------------------------------

def color_scheme(p):
    neg, neu, pos = ("#b8200c", "#8a5a00", "#3d7a10") if p.light else ("#ff6a4d", "#ffc233", "#8ed14b")
    link = mix(p.accent, p.bright, 0.5)

    def group(bg, alt, fg=p.text, inactive=p.dim, active=p.accent):
        return {"BackgroundAlternate": alt, "BackgroundNormal": bg, "DecorationFocus": p.accent,
                "DecorationHover": p.accent, "ForegroundActive": active, "ForegroundInactive": inactive,
                "ForegroundLink": link, "ForegroundNegative": neg, "ForegroundNeutral": neu,
                "ForegroundNormal": fg, "ForegroundPositive": pos, "ForegroundVisited": p.dim}
    on = "#ffffff" if p.light else p.bg           # text on top of the accent color
    groups = {
        "Button": group(p.raised, mix(p.raised, p.accent, .25)),
        "Complementary": group(p.panel, p.raised),
        "Header": group(p.panel, p.bg), "Header][Inactive": group(p.bg, p.panel),
        "Selection": group(p.accent, mix(p.accent, p.bg, .3), on, mix(on, p.accent, .3), on)
        | {"ForegroundLink": on, "ForegroundVisited": on, "ForegroundNegative": "#ffffff" if p.light else "#7a1200",
           "ForegroundNeutral": on, "ForegroundPositive": "#ffffff" if p.light else "#1f4a00"},
        "Tooltip": group(p.raised, p.panel), "View": group(p.bg, p.panel), "Window": group(p.panel, p.raised),
    }
    out = """[ColorEffects:Disabled]
Color=56,56,56
ColorAmount=0
ColorEffect=0
ContrastAmount=0.6
ContrastEffect=1
IntensityAmount=0
IntensityEffect=0

[ColorEffects:Inactive]
ChangeSelectionColor=true
Enable=false

"""
    for name, values in groups.items():
        out += f"[Colors:{name}]\n" + "".join(f"{k}={triple(v)}\n" for k, v in values.items()) + "\n"
    return out + f"""[General]
ColorScheme={p.scheme}
Name=Event Horizon {p.name}
shadeSortColumn=true

[KDE]
contrast=4

[WM]
activeBackground={triple(p.raised)}
activeBlend={triple(p.accent)}
activeForeground={triple(p.accent)}
inactiveBackground={triple(p.panel)}
inactiveBlend={triple(p.dim)}
inactiveForeground={triple(p.dim)}
"""


def frame_svg(opacity, margin=6, radius=5, shadow=14, border=.55, inset=0):
    """A Plasma background: a see-through panel with a thin accent edge.

    The colors are names, not values, so Plasma fills in the ones in use.
    """
    r, s, c = radius, shadow, 32
    a, b = r, r + c                             # where the middle starts and ends
    bg, line = 'class="ColorScheme-Background" fill="currentColor"', 'class="ColorScheme-Highlight" fill="currentColor"'
    parts = []
    corners = {"topleft": 0, "topright": 90, "bottomright": 180, "bottomleft": 270}
    sides = {"top": 0, "right": 90, "bottom": 180, "left": 270}
    n = 2 * r + c
    turn = lambda deg: f'transform="rotate({deg} {n / 2} {n / 2})"' if deg else ""
    for name, deg in corners.items():
        for prefix, body in (("", f'<path {bg} opacity="{opacity}" d="M0 {r}A{r} {r} 0 0 1 {r} 0V{r}Z"/>'
                                  f'<path {line} opacity="{border}" d="M0 {r}A{r} {r} 0 0 1 {r} 0V1A{r - 1} {r - 1} 0 0 0 1 {r}Z"/>'),
                             ("mask-", f'<path d="M0 {r}A{r} {r} 0 0 1 {r} 0V{r}Z"/>')):
            parts.append(f'<g id="{prefix}{name}"><g {turn(deg)}>{body}</g></g>')
        parts.append(f'<g id="shadow-{name}"><g {turn(deg)}><rect x="{-s}" y="{-s}" width="{s + r}" height="{s + r}" fill="url(#corner)"/></g></g>')
    for name, deg in sides.items():
        for prefix, body in (("", f'<rect {bg} opacity="{opacity}" x="{a}" y="0" width="{c}" height="{r}"/>'
                                  f'<rect {line} opacity="{border}" x="{a}" y="0" width="{c}" height="1"/>'),
                             ("mask-", f'<rect x="{a}" y="0" width="{c}" height="{r}"/>')):
            parts.append(f'<g id="{prefix}{name}"><g {turn(deg)}>{body}</g></g>')
        parts.append(f'<g id="shadow-{name}"><g {turn(deg)}><rect x="{a}" y="{-s}" width="{c}" height="{s}" fill="url(#side)"/>'
                     f'<rect x="{a}" y="0" width="{c}" height="{r}" fill="none"/></g></g>')
    parts.append(f'<rect id="center" {bg} opacity="{opacity}" x="{a}" y="{a}" width="{c}" height="{c}"/>')
    parts.append(f'<rect id="mask-center" x="{a}" y="{a}" width="{c}" height="{c}"/>')
    parts.append(f'<rect id="shadow-center" x="{a}" y="{a}" width="{c}" height="{c}" fill="none"/>')
    for prefix, m in (("", margin), ("thick-", margin + 4), ("shadow-", s)):
        for i, side in enumerate(sides):
            w, h = (4, m) if side in ("top", "bottom") else (m, 4)
            parts.append(f'<rect id="{prefix}hint-{side}-margin" x="{80 + 20 * i}" y="0" width="{w}" height="{h}" fill="#f0f"/>')
    parts.append('<rect id="thick-center" x="80" y="40" width="4" height="4" fill="none"/>')
    parts.append('<rect id="hint-stretch-borders" x="90" y="40" width="4" height="4" fill="none"/>')
    reach = r / (s + r)
    return f"""<svg xmlns="http://www.w3.org/2000/svg" version="1.1" viewBox="-20 -20 180 90">
<defs>
<style id="current-color-scheme" type="text/css">.ColorScheme-Text {{ color:#f5d9a8; }} .ColorScheme-Background {{ color:#14100a; }} .ColorScheme-Highlight {{ color:#ffb000; }}</style>
<linearGradient id="side" x1="0" y1="1" x2="0" y2="0"><stop offset="0" stop-opacity=".45"/><stop offset=".4" stop-opacity=".16"/><stop offset="1" stop-opacity="0"/></linearGradient>
<radialGradient id="corner" gradientUnits="userSpaceOnUse" cx="{r}" cy="{r}" r="{s + r}"><stop offset="{reach:.3f}" stop-opacity=".45"/><stop offset="{reach + .4 * (1 - reach):.3f}" stop-opacity=".16"/><stop offset="1" stop-opacity="0"/></radialGradient>
</defs>
{chr(10).join(parts)}
</svg>
"""


def plasma(art, root):
    share = root / "usr/share"
    for p in LOOKS:
        write(share / f"color-schemes/{p.scheme}.colors", color_scheme(p))
        d = share / "plasma/look-and-feel" / p.id
        write(d / "metadata.json", json.dumps({
            "KPackageStructure": "Plasma/LookAndFeel",
            "KPlugin": {"Id": p.id, "Name": f"Event Horizon {p.name}", "License": "MIT", "Category": "",
                        "Description": "The SuepOS look", "Authors": [{"Name": "SuepOS"}],
                        "Website": "https://github.com/thesuepster/SuepOS"},
            "X-Plasma-APIVersion": "2"}, indent=2) + "\n")
        for f in (FILES / "plasma/look").rglob("*"):
            if f.is_file():
                write(d / "contents" / f.relative_to(FILES / "plasma/look"), p.fill(f.read_text()))
        dark = Look(p.mode)                      # what comes before the desktop is always dark
        write(d / "contents/splash/Splash.qml", dark.fill((FILES / "plasma/Splash.qml").read_text()))
        copy(art / f"login/logo-{p.mode}.png", d / "contents/splash/images/logo.png")
        for name in ("preview.png", "fullscreenpreview.jpg"):
            shot = HERE / f"previews/{p.mode}{'-light' if p.light else ''}.jpg"
            if shot.exists():
                from PIL import Image
                im = Image.open(shot)
                im = im.resize((600, 338)) if name == "preview.png" else im
                (d / "contents/previews").mkdir(parents=True, exist_ok=True)
                im.save(d / "contents/previews" / name)

    d = share / "plasma/desktoptheme/event-horizon"
    write(d / "metadata.json", json.dumps({
        "KPlugin": {"Id": "event-horizon", "Name": "Event Horizon", "License": "MIT",
                    "Description": "See-through panels with a thin glowing edge", "Authors": [{"Name": "SuepOS"}]},
        "X-Plasma-API": "5.0"}, indent=2) + "\n")
    write(d / "plasmarc", "[AdaptiveTransparency]\nenabled=true\n\n[BlurBehindEffect]\nenabled=true\n\n"
                          "[ContrastEffect]\nenabled=false\n")
    for variant, seen in (("", .86), ("translucent/", .72), ("solid/", 1), ("opaque/", 1)):
        for part, kw in (("widgets/panel-background", dict(margin=4)), ("dialogs/background", dict(margin=6)),
                         ("widgets/tooltip", dict(margin=6, shadow=8)), ("widgets/background", dict(margin=12, shadow=4))):
            f = d / f"{variant}{part}.svgz"
            f.parent.mkdir(parents=True, exist_ok=True)
            f.write_bytes(gzip.compress(frame_svg(seen, **kw).encode(), mtime=0))
    shutil.copytree(FILES / "plasma/status", share / "plasma/plasmoids/org.suepos.status", dirs_exist_ok=True)


# --- Konsole -------------------------------------------------------------------------

def konsole(root):
    for p in LOOKS:
        base = ANSI_LIGHT if p.light else ANSI
        out = f"[General]\nDescription=Event Horizon {p.name}\nOpacity={1 if p.light else 0.93}\nBlur=true\n\n"
        out += f"[Background]\nColor={triple(p.bg)}\n\n[BackgroundIntense]\nColor={triple(p.raised)}\n\n[BackgroundFaint]\nColor={triple(p.bg)}\n\n"
        out += f"[Foreground]\nColor={triple(p.text)}\n\n[ForegroundIntense]\nColor={triple(p.accent)}\n\n[ForegroundFaint]\nColor={triple(p.dim)}\n\n"
        for i, c in enumerate(base):
            pull = (.45, .08, .3, .3, .3, .3, .3, .5)[i]
            normal = mix(c, p.dim if i == 0 else p.text if i == 7 else p.accent, pull)
            strong = mix(normal, "#000000" if p.light else "#ffffff", .22) if i else p.dim
            out += f"[Color{i}]\nColor={triple(normal)}\n\n[Color{i}Intense]\nColor={triple(strong)}\n\n[Color{i}Faint]\nColor={triple(mix(normal, p.bg, .4))}\n\n"
        write(root / f"usr/share/konsole/{p.scheme}.colorscheme", out)
        write(root / f"usr/share/konsole/{p.scheme}.profile", p.fill((FILES / "konsole.profile").read_text()))
    # For a desktop with somebody's own theme on it.
    plain = DARK[0].fill((FILES / "konsole.profile").read_text()).replace(f"ColorScheme={DARK[0].scheme}", "ColorScheme=Breeze")
    plain = plain.replace(f"Name=Andromeda {DARK[0].name}", "Name=Andromeda Plain").replace("UseCustomCursorColor=true", "UseCustomCursorColor=false")
    write(root / "usr/share/konsole/Plain.profile", plain)


# --- login screen, boot splash, boot menu -----------------------------------------------

def login(art, root):
    d = root / "usr/share/sddm/themes/event-horizon"
    shutil.copytree(FILES / "sddm", d, dirs_exist_ok=True)
    qsb = shutil.which("qsb") or "/usr/lib/qt6/bin/qsb"
    subprocess.run([qsb, "--glsl", "300 es,150", "-o", d / "disk.frag.qsb", d / "disk.frag"], check=True)
    shutil.copytree(art / "login", d / "art", dirs_exist_ok=True)
    write(d / "theme.conf", DARK[0].fill((FILES / "sddm-theme.conf").read_text()))
    # SDDM reads this one too. `suep phosphor` changes the file it points to.
    (d / "theme.conf.user").unlink(missing_ok=True)
    (d / "theme.conf.user").symlink_to("/etc/suepos/login.conf")
    write(root / "usr/lib/sddm/sddm.conf.d/10-suepos.conf", (FILES / "sddm.conf").read_text())


def splash_stars(count=60):
    """A fixed scatter of stars for the boot splash, clear of the disk and the logo."""
    rng, lines = random.Random(13), []
    while len(lines) < count:
        way, far = rng.randrange(24), 0.10 + 0.46 * rng.random() ** 0.7
        dx, dy = rng.uniform(-.03, .03), rng.uniform(-.03, .03)
        x, y = far * math.cos(way * math.pi / 12) + dx, far * math.sin(way * math.pi / 12) + dy
        if abs(x) > .49 or not -.25 < y < .29 or (abs(x) < .24 and -.12 < y < .20):
            continue
        i = len(lines)
        lines.append(f"star[{i}].way = {way}; star[{i}].far = {far:.3f}; star[{i}].dx = {dx:.3f}; star[{i}].dy = {dy:.3f}; "
                     f"star[{i}].delay = {rng.randrange(45)}; star[{i}].light = {rng.uniform(.3, .95):.2f};")
    return {"starcount": count, "stars": "\n".join(lines)}


def boot(art, root):
    for p in DARK:
        d = root / f"usr/share/plymouth/themes/suepos-{p.mode}"
        shutil.copytree(art / f"splash/{p.mode}", d, dirs_exist_ok=True)
        write(d / f"suepos-{p.mode}.plymouth", p.fill((FILES / "plymouth/suepos.plymouth").read_text()))
        write(d / "suepos.script", p.fill((FILES / "plymouth/suepos.script").read_text(), **splash_stars()))
        grub_theme(art, root / f"usr/share/grub/themes/suepos-{p.mode}", p)


def grub_theme(art, d, p, title=f"SuepOS {VERSION}"):
    """Also used by image/generate.py, for the live ISO's menu."""
    shutil.copytree(art / f"grub/{p.mode}", d, dirs_exist_ok=True, ignore=shutil.ignore_patterns("bios.png"))
    write(d / "theme.txt", p.fill((FILES / "grub/theme.txt").read_text(), title=title))
    for font, size in (("VT323-Regular", 32), ("SpaceMono-Regular", 20), ("SpaceMono-Regular", 18),
                       ("SpaceMono-Regular", 16), ("SpaceMono-Regular", 14), ("SpaceMono-Bold", 20)):
        subprocess.run(["grub-mkfont", "-s", str(size), "-o", d / f"{font}-{size}.pf2",
                        HERE / f"fonts/{font}.ttf"], check=True)


# --- commands and terminal -----------------------------------------------------------------

def terminal(art, root):
    copy(FILES / "bin/suep", root / "usr/bin/suep")
    copy(FILES / "bin/phosphor", root / "usr/libexec/suep/phosphor")
    copy(FILES / "bin/phosphor-system", root / "usr/libexec/suep/phosphor-system")
    for f in ("usr/bin/suep", "usr/libexec/suep/phosphor", "usr/libexec/suep/phosphor-system"):
        (root / f).chmod(0o755)
    # Follows the wallpaper, and may recolor login and boot without a password.
    units = root / "usr/lib/systemd/user"
    for ext in ("path", "service"):
        copy(FILES / f"follow/suepos-follow-wallpaper.{ext}", units / f"suepos-follow-wallpaper.{ext}")
    wants = units / "plasma-workspace.target.wants"
    wants.mkdir(parents=True, exist_ok=True)
    (wants / "suepos-follow-wallpaper.path").unlink(missing_ok=True)
    (wants / "suepos-follow-wallpaper.path").symlink_to("../suepos-follow-wallpaper.path")
    copy(FILES / "follow/org.suepos.phosphor.policy", root / "usr/share/polkit-1/actions/org.suepos.phosphor.policy")
    copy(FILES / "follow/50-suepos-phosphor.rules", root / "usr/share/polkit-1/rules.d/50-suepos-phosphor.rules")
    copy(FILES / "fish/suep.fish", root / "usr/share/fish/vendor_completions.d/suep.fish")
    copy(FILES / "fish/suepos.fish", root / "usr/share/fish/vendor_conf.d/suepos.fish")
    for name in ("fish_prompt", "fish_right_prompt", "fish_greeting"):
        copy(FILES / f"fish/{name}.fish", root / f"usr/share/fish/vendor_functions.d/{name}.fish")
    copy(FILES / "fastfetch.jsonc", root / "etc/xdg/fastfetch/config.jsonc")
    copy(FILES / "logo.txt", root / "usr/share/suepos/logo.txt")
    # What each mode looks like, for the commands and for other SuepOS programs.
    for p in DARK:
        write(root / f"usr/share/suepos/phosphor/{p.mode}/palette",
              "# The SuepOS colors in use. Changed by `suep phosphor`.\n"
              + f"mode={p.mode}\nname={p.name}\n" + "".join(f"{k}={getattr(p, k)}\n" for k in KEYS))
        write(root / f"usr/share/suepos/phosphor/{p.mode}/login.conf", p.fill((FILES / "sddm-theme.conf").read_text()))


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    art, root = Path(sys.argv[1]), Path(sys.argv[2])
    shared(art, root)
    plasma(art, root)
    konsole(root)
    login(art, root)
    boot(art, root)
    terminal(art, root)


if __name__ == "__main__":
    main()
