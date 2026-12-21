#!/usr/bin/env python3
"""Turn suepos.toml into a live-build config directory.

Usage: generate.py <suepos.toml> <work-dir>

Writes <work-dir>/auto/{config,build,clean} and <work-dir>/config/... so that
`lb config && lb build` in <work-dir> builds the image. Only files this script
owns are written; live-build fills in the rest when `lb config` runs.

What ends up in the image:
  config/package-lists/   every package list in suepos.toml
  config/includes.chroot/ image/rootfs/ as-is, plus generated files (identity,
                          Plasma defaults, Calamares config staged in
                          /usr/share/suepos)
  config/hooks/normal/    scripts run inside the image after packages are in:
                          trim, identity and shell, installer
"""
import shlex
import shutil
import sys
import tomllib
from pathlib import Path

import calamares

HERE = Path(__file__).resolve().parent
STAGE = "usr/share/suepos"   # generated files the hooks move into place

REQUIRED = {
    "os": ["name", "version", "codename", "edition"],
    "base": ["distribution", "architecture", "mirror", "archive_areas"],
    "image": ["format", "bootloaders"],
    "live": ["username", "hostname", "locale", "keyboard", "timezone"],
    "branding": ["home_url", "support_url", "bug_url", "accent", "background"],
    "desktop": ["environment", "terminal", "packages"],
    "shell": ["default"],
    "installer": ["enabled"],
}
BALOO = ("off", "filenames", "full")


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
    if cfg["desktop"]["environment"] != "plasma":
        fail("desktop.environment: only \"plasma\" is supported so far")
    if cfg.get("trim", {}).get("baloo", "off") not in BALOO:
        fail(f"trim.baloo must be one of {', '.join(BALOO)}")
    inst = cfg["installer"]
    if inst["enabled"]:
        for key in ("filesystem", "subvolumes"):
            if key not in inst:
                fail(f"missing installer.{key}")
        if inst["filesystem"] == "btrfs" and not any(sv.get("mount") == "/" for sv in inst["subvolumes"]):
            fail("installer.subvolumes needs one with mount = \"/\"")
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


def requested_packages(cfg: dict) -> dict[str, list[str]]:
    """Package lists by name; each becomes one live-build package list."""
    lists = {
        "base": cfg.get("packages", {}).get("install", []),
        "desktop": cfg["desktop"]["packages"],
        "shell": cfg["shell"].get("packages", [cfg["shell"]["default"]]),
    }
    if cfg["installer"]["enabled"]:
        lists["installer"] = cfg["installer"].get("packages", [])
    return lists


def write_packages(cfg: dict, work: Path) -> None:
    for name, pkgs in requested_packages(cfg).items():
        write(work / f"config/package-lists/suepos-{name}.list.chroot",
              f"# Generated from suepos.toml ({name})\n" + "\n".join(pkgs) + "\n")


def os_release(cfg: dict) -> str:
    o, br, b = cfg["os"], cfg["branding"], cfg["base"]
    codename = o["codename"].capitalize()
    r, g, bl = (int(br["accent"].lstrip("#")[i:i + 2], 16) for i in (0, 2, 4))
    fields = {
        "PRETTY_NAME": f"{o['name']} {o['version']} ({codename})",
        "NAME": o["name"],
        "VERSION_ID": str(o["version"]),
        "VERSION": f"{o['version']} ({codename})",
        # Kept as the Debian codename: third-party repo scripts read it to pick
        # their Debian suite. The SuepOS codename has its own field.
        "VERSION_CODENAME": b["distribution"],
        "SUEPOS_CODENAME": o["codename"],
        "DEBIAN_CODENAME": b["distribution"],
        "ID": o["name"].lower(),
        "ID_LIKE": "debian",
        "VARIANT": o["edition"].capitalize(),
        "VARIANT_ID": o["edition"],
        "HOME_URL": br["home_url"],
        "SUPPORT_URL": br["support_url"],
        "BUG_REPORT_URL": br["bug_url"],
        "ANSI_COLOR": f"38;2;{r};{g};{bl}",
    }
    return "".join(f'{k}="{v}"\n' for k, v in fields.items())


def ini(sections: dict[str, dict[str, str]]) -> str:
    out = "# Generated from suepos.toml by image/generate.py\n"
    for name, keys in sections.items():
        out += f"[{name}]\n" + "".join(f"{k}={v}\n" for k, v in keys.items()) + "\n"
    return out


def write_includes(cfg: dict, work: Path) -> None:
    inc = work / "config/includes.chroot"
    shutil.copytree(HERE / "rootfs", inc, dirs_exist_ok=True)
    o = cfg["os"]

    # Identity. The hook diverts Debian's copies and puts these in place.
    write(inc / STAGE / "os-release", os_release(cfg))
    write(inc / STAGE / "issue",
          f"{o['name']} {o['version']} ({o['codename'].capitalize()}) \\n \\l\n\n")
    write(inc / STAGE / "issue.net", f"{o['name']} {o['version']}\n")
    write(inc / "etc/default/grub.d/suepos.cfg",
          f'# Generated from suepos.toml\nGRUB_DISTRIBUTOR="{o["name"]}"\n')

    # Plasma defaults for every user (KDE reads /etc/xdg before ~/.config).
    term = cfg["desktop"]["terminal"]
    write(inc / "etc/xdg/kdeglobals", ini({"General": {
        "TerminalApplication": term, "TerminalService": f"org.kde.{term}.desktop"}}))
    baloo = cfg.get("trim", {}).get("baloo", "off")
    write(inc / "etc/xdg/baloofilerc", ini({
        "Basic Settings": {"Indexing-Enabled": "false" if baloo == "off" else "true"},
        "General": {"only basic indexing": "true" if baloo == "filenames" else "false"},
    }))
    for entry in cfg.get("trim", {}).get("autostart_off", []):
        write(inc / f"etc/skel/.config/autostart/{entry}.desktop",
              ini({"Desktop Entry": {"Type": "Application", "Name": entry, "Hidden": "true"}}))

    if cfg["installer"]["enabled"]:
        for rel, text in calamares.config_files(cfg).items():
            write(inc / STAGE / "calamares" / rel, text)
        slug = o["name"].lower()
        for img in (HERE / "calamares/branding").iterdir():
            dest = inc / STAGE / "calamares/branding" / slug / img.name
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(img, dest)
        write(inc / "usr/share/applications/suepos-install.desktop", ini({"Desktop Entry": {
            "Type": "Application",
            "Name": f"Install {o['name']}",
            "Comment": f"Install {o['name']} {o['version']} on this computer",
            "Exec": "/usr/local/bin/suepos-install",
            "Icon": "calamares",
            "Terminal": "false",
            "Categories": "System;",
        }}), 0o755)


def hook(name: str, body: str) -> str:
    return f"#!/bin/sh\n# {name}: generated from suepos.toml by image/generate.py\nset -e\n{body}"


TRIM = r"""
protected="{protected}"
remove=""
for p in {remove}; do
  if dpkg-query -W -f='${{Status}}' "$p" 2>/dev/null | grep -q 'install ok installed'; then
    remove="$remove $p"
  fi
done
if [ -z "$remove" ]; then echo "■ Trim: nothing to remove"; exit 0; fi
# Refuse to purge anything suepos.toml asked for (that would gut the desktop).
for p in $(apt-get -s purge $remove | sed -n 's/^Purg \([^ ]*\).*/\1/p'); do
  case " $protected " in *" $p "*)
    echo "✗ Trim: purging$remove would also remove $p, which suepos.toml installs." >&2
    echo "  Take it out of [trim].remove." >&2; exit 1 ;;
  esac
done
echo "■ Trim: purging$remove"
apt-get purge -y $remove
apt-get autoremove --purge -y
"""

IDENTITY = r"""
# Divert Debian's files so base-files upgrades can't put them back.
for f in /usr/lib/os-release /etc/issue /etc/issue.net; do
  dpkg-divert --quiet --local --rename --divert "$f.debian" --add "$f"
done
install -m 644 /{stage}/os-release /usr/lib/os-release
ln -sf ../usr/lib/os-release /etc/os-release
install -m 644 /{stage}/issue /etc/issue
install -m 644 /{stage}/issue.net /etc/issue.net
rm -f /{stage}/os-release /{stage}/issue /{stage}/issue.net

# Default login shell for new users (adduser for the live user, useradd for
# the installer). Root keeps bash.
sed -i 's|^#\?DSHELL=.*|DSHELL={shell}|' /etc/adduser.conf
if grep -q '^#\?SHELL=' /etc/default/useradd; then
  sed -i 's|^#\?SHELL=.*|SHELL={shell}|' /etc/default/useradd
else
  echo 'SHELL={shell}' >> /etc/default/useradd
fi
"""

INSTALLER = r"""
rm -rf /etc/calamares
mv /{stage}/calamares /etc/calamares
systemctl enable suepos-live-session.service
"""


def write_hooks(cfg: dict, work: Path) -> None:
    d = work / "config/hooks/normal"
    trim = cfg.get("trim", {})
    protected = sorted({p for pkgs in requested_packages(cfg).values() for p in pkgs})
    if trim.get("remove"):
        write(d / "0500-suepos-trim.hook.chroot", hook("trim", TRIM.format(
            protected=" ".join(protected),
            remove=" ".join(shlex.quote(p) for p in trim["remove"]))), 0o755)
    write(d / "0510-suepos-identity.hook.chroot", hook("identity", IDENTITY.format(
        stage=STAGE, shell=f"/usr/bin/{cfg['shell']['default']}")), 0o755)
    if cfg["installer"]["enabled"]:
        write(d / "0520-suepos-installer.hook.chroot",
              hook("installer", INSTALLER.format(stage=STAGE)), 0o755)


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

    write_packages(cfg, work)
    write_includes(cfg, work)
    write_hooks(cfg, work)

    print(image_name(cfg))


if __name__ == "__main__":
    main()
