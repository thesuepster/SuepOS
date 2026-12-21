#!/usr/bin/env python3
"""Turn suepos.toml into a live-build config directory.

Usage: generate.py <suepos.toml> <work-dir>

Writes <work-dir>/auto/{config,build,clean} and <work-dir>/config/... so that
`lb config && lb build` in <work-dir> builds the image. Only files this script
owns are written; live-build fills in the rest when `lb config` runs.
"""
import shlex
import sys
import tomllib
from pathlib import Path

REQUIRED = {
    "os": ["name", "version", "codename", "edition"],
    "base": ["distribution", "architecture", "mirror", "archive_areas"],
    "image": ["format", "bootloaders"],
    "live": ["username", "hostname", "locale", "keyboard", "timezone"],
}


def fail(msg: str) -> None:
    sys.exit(f"suepos.toml: {msg}")


def load(path: Path) -> dict:
    try:
        cfg = tomllib.loads(path.read_text())
    except tomllib.TOMLDecodeError as e:
        fail(f"not valid TOML: {e}")
    for section, keys in REQUIRED.items():
        if section not in cfg:
            fail(f"missing [{section}] section")
        for key in keys:
            if key not in cfg[section]:
                fail(f"missing {section}.{key}")
    return cfg


def image_name(cfg: dict) -> str:
    o = cfg["os"]
    return f"{o['name'].lower()}-{o['version']}-{o['codename']}-{o['edition']}"


def lb_config_args(cfg: dict) -> list[str]:
    b, img, live = cfg["base"], cfg["image"], cfg["live"]
    o = cfg["os"]
    yesno = lambda v: "true" if v else "false"
    boot = [
        "boot=live", "components", "quiet",
        f"hostname={live['hostname']}",
        f"username={live['username']}",
        f"locales={live['locale']}",
        f"keyboard-layouts={live['keyboard']}",
        f"timezone={live['timezone']}",
    ]
    return [
        "--mode", "debian",
        "--distribution", b["distribution"],
        "--architectures", b["architecture"],
        "--archive-areas", " ".join(b["archive_areas"]),
        "--mirror-bootstrap", b["mirror"],
        "--mirror-chroot", b["mirror"],
        "--mirror-binary", b["mirror"],
        "--security", yesno(b.get("security", True)),
        "--updates", yesno(b.get("updates", True)),
        "--binary-images", img["format"],
        "--bootloaders", ",".join(img["bootloaders"]),
        "--debian-installer", "none",
        "--firmware-chroot", "true",
        "--image-name", image_name(cfg),
        "--iso-application", f"{o['name']} {o['version']}",
        "--iso-publisher", img.get("publisher", o["name"]),
        "--iso-volume", f"{o['name']} {o['version']} {o['codename'].capitalize()}"[:32],
        "--bootappend-live", " ".join(boot),
    ]


def write(path: Path, text: str, mode: int = 0o644) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    path.chmod(mode)


def main() -> None:
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    cfg = load(Path(sys.argv[1]))
    work = Path(sys.argv[2])

    flat = lb_config_args(cfg)
    args = " \\\n  ".join(f"{flat[i]} {shlex.quote(flat[i + 1])}" for i in range(0, len(flat), 2))
    write(work / "auto/config",
          "#!/bin/sh\n# Generated from suepos.toml by image/generate.py. Do not edit.\n"
          f"set -e\nlb config noauto \\\n  {args} \\\n  \"$@\"\n", 0o755)
    write(work / "auto/build",
          "#!/bin/sh\nset -e\nlb build noauto \"$@\" 2>&1 | tee build.log\n", 0o755)
    write(work / "auto/clean",
          "#!/bin/sh\nset -e\nlb clean noauto \"$@\"\nrm -f config/binary config/bootstrap "
          "config/chroot config/common config/source build.log\n", 0o755)

    pkgs = cfg.get("packages", {}).get("install", [])
    write(work / "config/package-lists/suepos.list.chroot",
          "# Generated from suepos.toml [packages].install\n" + "\n".join(pkgs) + "\n")

    print(image_name(cfg))


if __name__ == "__main__":
    main()
