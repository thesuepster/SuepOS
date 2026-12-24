"""Calamares installer config, generated from suepos.toml.

Calamares reads YAML, and JSON is valid YAML, so every file is written as JSON
under a short comment header. config_files() returns {path: text}, with paths
relative to /etc/calamares.
"""
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "theme"))
import make as theme  # noqa: E402  (theme/make.py: the colors)

HEADER = "# Generated from suepos.toml by image/calamares.py. Do not edit.\n"

# Removed from the installed system: the live-boot machinery and the installer.
LIVE_ONLY_PACKAGES = [
    "calamares", "live-boot", "live-boot-initramfs-tools", "live-config",
    "live-config-systemd", "live-tools",
]

# Cleans the live-session helpers out of the installed system.
CLEANUP = (
    "systemctl disable suepos-live-session.service suepos-live-clock.service || true; "
    "rm -rf /etc/calamares /etc/systemd/system/suepos-live-*.service "
    "/usr/local/sbin/suepos-live-* /usr/local/bin/suepos-install "
    "/usr/share/applications/suepos-install.desktop; "
    # The installer lets an empty computer name through, and a system needs one.
    "if ! grep -q . /etc/hostname; then echo {fallback} > /etc/hostname; "
    "sed -i 's/^127\\.0\\.1\\.1.*/127.0.1.1\\t{fallback}/' /etc/hosts; fi"
)

# grub-efi-amd64 ships in the image, so UEFI installs need no network. A BIOS
# machine swaps it for grub-pc from the Debian mirror.
BOOT_PREP = (
    "if [ ! -d /sys/firmware/efi ]; then "
    "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y grub-pc; fi"
)

# Turns snapshots on in the new system. Comes after the last package change, so
# that one doesn't get a snapshot full of installer leftovers.
SNAPSHOTS = "/usr/libexec/spkg/snapshot setup"


def dump(data: dict) -> str:
    return HEADER + json.dumps(data, indent=2, ensure_ascii=False) + "\n"


def config_files(cfg: dict) -> dict[str, str]:
    o, br, inst, sh = cfg["os"], cfg["branding"], cfg["installer"], cfg["shell"]
    name, version = o["name"], str(o["version"])
    codename = o["codename"].capitalize()
    slug = o["name"].lower()
    files: dict[str, str] = {}
    snapshots = cfg.get("snapshots", {}).get("enabled", False)

    files["settings.conf"] = dump({
        "modules-search": ["local"],
        "instances": [
            {"id": "bootprep", "module": "shellprocess", "config": "shellprocess-bootprep.conf"},
            {"id": "snapshots", "module": "shellprocess", "config": "shellprocess-snapshots.conf"},
            {"id": "cleanup", "module": "shellprocess", "config": "shellprocess-cleanup.conf"},
        ],
        "sequence": [
            {"show": ["welcome", "locale", "keyboard", "partition", "users", "summary"]},
            {"exec": [
                "partition", "mount", "unpackfs", "machineid", "fstab", "locale",
                "keyboard", "localecfg", "users", "displaymanager", "networkcfg",
                "hwclock", "shellprocess@bootprep", "grubcfg", "bootloader",
                "packages", "shellprocess@cleanup",
                *(["shellprocess@snapshots"] if snapshots else []), "initramfscfg", "initramfs",
                "umount",
            ]},
            {"show": ["finished"]},
        ],
        "branding": slug,
        "prompt-install": True,
        "dont-chroot": False,
        "oem-setup": False,
        "disable-cancel": False,
        "disable-cancel-during-exec": False,
        "hide-back-and-next-during-exec": True,
        "quit-at-end": False,
    })

    look = theme.Look(cfg["theme"]["phosphor"])
    for f in (HERE / "calamares/branding").iterdir():
        files[f"branding/{slug}/{f.name}"] = look.fill(
            f.read_text(), title=f"{name} {version}",
            branding=f"/etc/calamares/branding/{slug}")

    files[f"branding/{slug}/branding.desc"] = dump({
        "componentName": slug,
        "welcomeStyleCalamares": False,
        "welcomeExpandingLogo": True,
        "windowExpanding": "normal",
        "windowSize": "1000px,680px",
        "windowPlacement": "center",
        "sidebar": "qml",
        "navigation": "widget",
        "strings": {
            "productName": name,
            "shortProductName": name,
            "version": f"{version} ({codename})",
            "shortVersion": version,
            "versionedName": f"{name} {version} \u201c{codename}\u201d",
            "shortVersionedName": f"{name} {version}",
            "bootloaderEntryName": name,
            "productUrl": br["home_url"],
            "supportUrl": br["support_url"],
            "knownIssuesUrl": br["bug_url"],
            "releaseNotesUrl": br["support_url"],
        },
        "images": {
            "productLogo": "wordmark.png",
            "productIcon": "icon.png",
            "productWelcome": "welcome.png",
        },
        "slideshow": "show.qml",
        "slideshowAPI": 2,
        "style": {
            "SidebarBackground": look.panel,
            "SidebarText": look.dim,
            "SidebarTextCurrent": look.bg,
            "SidebarBackgroundCurrent": look.accent,
        },
    })

    files["modules/welcome.conf"] = dump({
        "showSupportUrl": True,
        "showKnownIssuesUrl": True,
        "showReleaseNotesUrl": False,
        "requirements": {
            "requiredStorage": inst.get("min_disk_gb", 20),
            "requiredRam": inst.get("min_ram_gb", 2),
            "internetCheckUrl": "http://deb.debian.org",
            "check": ["storage", "ram", "power", "internet", "root"],
            "required": ["storage", "ram", "root"],
        },
    })

    files["modules/locale.conf"] = dump({
        "localeGenPath": "/etc/locale.gen",
        "geoip": {"style": "json", "url": "https://geoip.kde.org/v1/calamares", "selector": ""},
    })

    files["modules/keyboard.conf"] = dump({
        "xOrgConfFileName": "/etc/X11/xorg.conf.d/00-keyboard.conf",
        "convertedKeymapPath": "/lib/kbd/keymaps/xkb",
        "writeEtcDefaultKeyboard": True,
    })

    fs = inst.get("filesystem", "btrfs")
    files["modules/partition.conf"] = dump({
        "efi": {"mountPoint": "/boot/efi", "recommendedSize": "512MiB",
                "minimumSize": "300MiB", "label": "EFI"},
        "efiSystemPartition": "/boot/efi",
        "userSwapChoices": ["none", "small"],
        "initialSwapChoice": inst.get("swap", "none"),
        "drawNestedPartitions": False,
        "alwaysShowPartitionLabels": True,
        "initialPartitioningChoice": "erase",
        "defaultFileSystemType": fs,
        "availableFileSystemTypes": [fs],
    })

    opts = inst.get("mount_options", ["noatime"])
    files["modules/mount.conf"] = dump({
        "extraMounts": [
            {"device": "proc", "fs": "proc", "mountPoint": "/proc"},
            {"device": "sys", "fs": "sysfs", "mountPoint": "/sys"},
            {"device": "/dev", "mountPoint": "/dev", "options": ["bind"]},
            {"device": "devpts", "fs": "devpts", "mountPoint": "/dev/pts"},
            {"device": "tmpfs", "fs": "tmpfs", "mountPoint": "/run"},
            {"device": "/run/udev", "mountPoint": "/run/udev", "options": ["bind"]},
            {"device": "efivarfs", "fs": "efivarfs",
             "mountPoint": "/sys/firmware/efi/efivars", "efi": True},
        ],
        "btrfsSubvolumes": [
            {"mountPoint": sv["mount"], "subvolume": "/" + sv["name"]}
            for sv in inst["subvolumes"]
        ],
        "mountOptions": [
            {"filesystem": "default", "options": ["defaults"]},
            {"filesystem": "efi", "options": ["defaults", "umask=0077"]},
            {"filesystem": "btrfs", "options": ["defaults", *opts],
             "ssdOptions": ["discard=async"]},
        ],
    })

    files["modules/fstab.conf"] = dump({"crypttabOptions": "luks"})

    files["modules/unpackfs.conf"] = dump({
        "unpack": [{"source": "/run/live/medium/live/filesystem.squashfs",
                    "sourcefs": "squashfs", "destination": ""}],
    })

    files["modules/machineid.conf"] = dump({"systemd": True, "dbus": True, "dbus-symlink": True})

    groups = [{"name": "users", "must_exist": True, "system": True}]
    groups += [g for g in inst.get("groups", []) if g != "users"]
    files["modules/users.conf"] = dump({
        "defaultGroups": groups,
        "autologinGroup": "autologin",
        "doAutologin": False,
        "setRootPassword": False,
        "doReusePassword": False,
        # What "Require strong passwords" asks for. Without the tick, the installer
        # only warns. The word list comes from cracklib-runtime.
        "passwordRequirements": {"minLength": 8, "libpwquality": [
            "minlen=8", "maxrepeat=3", "maxsequence=4"]},
        "allowWeakPasswords": True,
        "allowWeakPasswordsDefault": False,
        "user": {"shell": f"/usr/bin/{sh['default']}", "forbidden_names": ["root"]},
        "hostname": {"location": "EtcFile", "writeHostsFile": True,
                     # Not a valid name, so the installer suggests none and waits.
                     "template": "^",
                     "forbidden_names": ["localhost"]},
    })

    files["modules/displaymanager.conf"] = dump({
        "displaymanagers": ["sddm"],
        "basicSetup": False,
        "sysconfigSetup": False,
    })

    files["modules/shellprocess-bootprep.conf"] = dump({
        "dontChroot": False,
        "timeout": 900,
        "script": [{"command": BOOT_PREP, "timeout": 900}],
    })

    files["modules/shellprocess-snapshots.conf"] = dump({
        "dontChroot": False,
        "timeout": 60,
        "script": [SNAPSHOTS],
    })

    files["modules/grubcfg.conf"] = dump({
        "overwrite": False,
        "keepDistributor": False,
        "prefer_grub_d": False,
        "defaults": {
            "GRUB_TIMEOUT": 5,
            "GRUB_DEFAULT": "0",
            "GRUB_DISABLE_SUBMENU": True,
            "GRUB_TERMINAL_OUTPUT": "gfxterm",
            "GRUB_DISABLE_RECOVERY": False,
        },
    })

    files["modules/bootloader.conf"] = dump({
        "efiBootLoader": "grub",
        "kernel": "/vmlinuz",
        "img": "/initrd.img",
        "timeout": "5",
        "grubInstall": "grub-install",
        "grubMkconfig": "grub-mkconfig",
        "grubCfg": "/boot/grub/grub.cfg",
        "grubProbe": "grub-probe",
        "efiBootMgr": "efibootmgr",
        "efiBootloaderId": slug,
        "installEFIFallback": True,
    })

    files["modules/packages.conf"] = dump({
        "backend": "apt",
        "update_db": False,
        "update_system": False,
        "skip_if_no_internet": False,
        "operations": [{"try_remove": LIVE_ONLY_PACKAGES}],
    })

    files["modules/shellprocess-cleanup.conf"] = dump({
        "dontChroot": False,
        "timeout": 120,
        "script": [CLEANUP.format(fallback=o["codename"])],
    })

    files["modules/initramfs.conf"] = dump({"kernel": "all"})

    files["modules/finished.conf"] = dump({
        "restartNowMode": "user-checked",
        "restartNowCommand": "systemctl -i reboot",
        "notifyOnFinished": False,
    })

    return files
