#!/usr/bin/env python3
"""Makes the Event Horizon icon theme.

Usage: icons.py <output-dir> [breeze icon folder]

Every icon is a glyph on a dark tile with a thin glowing edge, like the panels on
the desktop. The colors are names instead of values, so Plasma fills in the ones
in use and the icons follow `suep phosphor` by themselves.

Most glyphs are Breeze's own single-color ones (LGPL), enlarged; a few are drawn
here. Anything not listed comes from Breeze as it is.
"""
import re
import sys
from pathlib import Path

BREEZE = Path("/usr/share/icons/breeze-dark")
PLACES = ("actions/22", "status/22", "devices/22", "apps/22", "preferences/22", "categories/22",
          "places/22", "applets/22", "mimetypes/22", "actions/16", "devices/16", "status/16", "apps/16")

# Drawn on a 22 x 22 grid, like Breeze's.
OWN = {
    "ring": '<path fill-rule="evenodd" d="M11 3.2a7.6 7.6 0 1 1 0 15.2a7.6 7.6 0 1 1 0-15.2zM11.5 5.1a5.7 5.7 0 1 0 0 11.4a5.7 5.7 0 1 0 0-11.4z"/>'
            '<path d="M.8 12.6C6 9.6 16 8.4 21.2 9.8C16 13.4 6 14.6.8 12.6z"/>',
    "prompt": '<path d="M4 6l1.4-1.4L11.8 11l-6.4 6.4L4 16l5-5zM12 16h7v2h-7z"/>',
    "globe": '<path fill-rule="evenodd" d="M11 2a9 9 0 1 1 0 18a9 9 0 1 1 0-18zM11 3c-1.3 0-3 2.8-3.2 7h6.4C14 5.800 12.300 3 11 3zM8.200 3.500A8 8 0 0 0 3.060 10H6.800c.1-2.600.6-4.900 1.400-6.500zM13.800 3.500c.8 1.600 1.300 3.900 1.400 6.500h3.740A8 8 0 0 0 13.800 3.500zM3.060 12a8 8 0 0 0 5.140 6.500C7.400 16.900 6.900 14.600 6.800 12zM7.800 12c.2 4.200 1.900 7 3.200 7s3-2.800 3.200-7zM15.200 12c-.1 2.600-.6 4.900-1.400 6.500A8 8 0 0 0 18.940 12z"/>',
    "calculator": '<path fill-rule="evenodd" d="M4 2h14v18H4zM5 3v16h12V3zM7 5h8v3H7zM7 10h2v2H7zM10 10h2v2h-2zM13 10h2v2h-2zM7 13h2v2H7zM10 13h2v2h-2zM13 13h2v5h-2zM7 16h5v2H7z"/>',
    "grid": '<path fill-rule="evenodd" d="M3 4h16v14H3zM4 8v2.500h4V8zM9 8v2.500h4V8zM14 8v2.500h4V8zM4 11.500V14h4v-2.500zM9 11.500V14h4v-2.500zM14 11.500V14h4v-2.500zM4 15v2h4v-2zM9 15v2h4v-2zM14 15v2h4v-2z"/>',
    "battery": '<path fill-rule="evenodd" d="M2 6h16v3h2v4h-2v3H2zM3 7v8h14V7zM4.500 8.500h8v5h-8z"/>',
    "bluetooth": '<path fill="none" stroke="currentColor" stroke-width="1.3" d="M6 6.500l10 9L11 19.500v-17l5 4l-10 9"/>',
    "drawer": '<path d="M3 5h6l2 2h8v2H3zM3 10h16v7H3zM4 11v5h14v-5z" fill-rule="evenodd"/>',
}

# icon name: glyph. Several names share a glyph where they mean the same.
APPS = {
    "prompt": "utilities-terminal org.kde.konsole konsole xterm Alacritty kitty yakuake org.kde.yakuake",
    "globe": "firefox firefox-esr firefox-default internet-web-browser web-browser applications-internet applications-network falkon org.kde.falkon konqueror",
    "drawer": "system-file-manager org.kde.dolphin dolphin",
    "ring": "suepos plasma plasmashell",
    "configure": "preferences-system systemsettings preferences-desktop preferences preferences-other applications-system",
    "document-edit": "kate org.kde.kate kwrite org.kde.kwrite accessories-text-editor gedit",
    "archive-insert": "ark org.kde.ark utilities-file-archiver",
    "software-updates-updates": "plasmadiscover muondiscover org.kde.discover system-software-install system-software-update",
    "view-statistics": "utilities-system-monitor org.kde.plasma-systemmonitor ksysguard org.kde.ksysguard preferences-system-performance",
    "documentinfo": "hwinfo org.kde.kinfocenter",
    "view-preview": "gwenview org.kde.gwenview",
    "viewpdf": "okular org.kde.okular graphics-viewer-document",
    "camera-photo": "spectacle org.kde.spectacle accessories-screenshot-tool",
    "calculator": "accessories-calculator kcalc org.kde.kcalc",
    "edit-find": "kfind org.kde.kfind plasma-search preferences-desktop-search preferences-desktop-baloo krunner",
    "klipper": "klipper",
    "media-playback-start": "vlc mpv haruna org.kde.haruna dragonplayer applications-multimedia preferences-desktop-multimedia",
    "view-media-track": "elisa org.kde.elisa juk amarok",
    "mail-message": "internet-mail kmail thunderbird evolution org.gnome.Evolution",
    "applications-games": "steam lutris heroic preferences-desktop-gaming input-gaming",
    "draw-brush": "gimp krita org.kde.krita kolourpaint org.kde.kolourpaint applications-graphics inkscape",
    "code-context": "applications-development kdevelop org.kde.kdevelop code visual-studio-code vscodium",
    "x-office-document": "libreoffice-writer applications-office libreoffice-startcenter",
    "grid": "x-office-spreadsheet libreoffice-calc",
    "x-office-presentation": "libreoffice-impress",
    "tools": "applications-utilities preferences-desktop-menu-edit",
    "view-list-icons": "applications-all applications-other preferences-desktop-icons preferences-desktop-virtual",
    "download": "ktorrent org.kde.ktorrent transmission kget org.kde.kget system-software-package-download",
    "help-contents": "help-browser system-help khelpcenter org.kde.khelpcenter",
    "wallet-open": "kwalletmanager kwalletmanager5 org.kde.kwalletmanager5",
    "smartphone": "kdeconnect org.kde.kdeconnect preferences-kde-connect kdeconnect-app",
    "drive-harddisk": "partitionmanager org.kde.partitionmanager calamares preferences-system-disks preferences-devices-tree",
    "drive-removable-media": "device-notifier",
    "computer": "computer qemu virt-manager preferences-virtualization-vm",
    "user-trash": "user-trash",
    "accessories-character-map": "accessories-character-map preferences-desktop-emoticons org.kde.plasma.emojier",
    "dialog-messages": "konversation neochat org.kde.neochat discord telegram",
    "tools-report-bug": "tools-report-bug",
    "system-run": "system-run",
    # System Settings
    "preferences-desktop-accessibility": "preferences-desktop-accessibility kaccess",
    "activities": "preferences-desktop-activities",
    "color-management": "preferences-desktop-color preferences-desktop-display-color",
    "edit-select": "preferences-desktop-cursors",
    "favorite": "preferences-desktop-default-applications",
    "video-display": "preferences-desktop-display preferences-desktop-display-randr",
    "games-config-theme": "preferences-desktop-theme preferences-desktop-theme-global preferences-desktop-theme-applications preferences-desktop-plasma-theme preferences-desktop-plasma",
    "tools-wizard": "preferences-desktop-effects",
    "document-share": "preferences-desktop-feedback",
    "document-multiple": "preferences-desktop-filetype-association",
    "font": "preferences-desktop-font preferences-desktop-font-installer kfontview",
    "input-keyboard": "preferences-desktop-keyboard input-keyboard-virtual",
    "key-enter": "preferences-desktop-keyboard-shortcut",
    "clock": "preferences-desktop-launch-feedback preferences-system-time preferences-system-network-ntp",
    "globe-small": "preferences-desktop-locale",
    "input-mouse": "preferences-desktop-mouse",
    "notifications": "preferences-desktop-notification preferences-desktop-notification-bell",
    "input-tablet": "preferences-desktop-tablet",
    "input-touchscreen": "preferences-desktop-touchscreen preferences-desktop-gestures-touch",
    "input-touchpad": "preferences-desktop-touchpad preferences-desktop-peripherals",
    "transform-move": "preferences-desktop-gestures-screenedges",
    "audio-volume-high": "preferences-desktop-sound multimedia-volume-control",
    "window": "preferences-desktop-theme-windowdecorations preferences-system-windows preferences-system-windows-actions preferences-system-windows-behavior preferences-system-tabbox",
    "user": "preferences-desktop-user preferences-system-users system-users",
    "password-copy": "preferences-desktop-user-password preferences-desktop-cryptography dialog-password",
    "viewimage": "preferences-desktop-wallpaper",
    "system-lock-screen": "preferences-desktop-screensaver system-lock-screen preferences-system-login",
    "network-wired": "preferences-system-network preferences-system-network-ethernet",
    "network-wireless": "network-wireless preferences-system-network-wireless",
    "network-vpn": "network-vpn preferences-system-network-vpn",
    "network-server": "preferences-system-network-server preferences-system-network-proxy preferences-system-network-share-windows preferences-system-network-share preferences-system-services",
    "bluetooth": "preferences-system-bluetooth",
    "network-connect": "preferences-desktop-thunderbolt",
    "battery": "preferences-system-power-management preferences-system-power",
    "system-log-out": "preferences-system-session-services preferences-system-session",
    "chronometer": "preferences-system-splash",
    "media-playback-start-circled": "preferences-system-startup",
    "security-high": "preferences-security preferences-security-firewall preferences-system-firewall",
    "document-print": "printer preferences-devices-printer",
    "document-scan": "scanner preferences-devices-scanner",
    "utilities-log-viewer": "utilities-log-viewer preferences-log",
}

# What goes on the front of each folder.
FOLDERS = {
    "": "folder inode-directory folder-open folder-black folder-blue folder-brown folder-cyan folder-green folder-grey folder-orange folder-red folder-violet folder-yellow folder-magenta",
    "document-multiple": "folder-documents folder-text folder-txt",
    "download": "folder-download folder-downloads",
    "viewimage": "folder-pictures folder-picture folder-image folder-images",
    "view-media-track": "folder-music folder-sound",
    "media-playback-start": "folder-videos folder-video",
    "document-share": "folder-publicshare folder-public",
    "document-new-from-template": "folder-templates folder-template",
    "go-home": "user-home folder-home",
    "computer": "user-desktop folder-desktop desktop",
    "code-context": "folder-development folder-script folder-html folder-build",
    "applications-games": "folder-games",
    "favorite": "folder-favorites folder-bookmark folder-important",
    "network-wired": "folder-remote folder-network network-workgroup",
    "folder-cloud": "folder-cloud",
    "clock": "folder-recent folder-temp",
    "object-locked": "folder-locked folder-encrypted",
    "configure": "folder-root",
    "archive-insert": "folder-tar",
    "vcs-branch": "folder-git",
}

# Used when Breeze has no glyph by the first name.
ELSE = {
    "software-updates-updates": "update-none", "documentinfo": "help-about", "view-preview": "viewimage",
    "viewpdf": "document-preview", "klipper": "edit-paste",
    "view-media-track": "media-track-show-active", "mail-message": "mail-read", "applications-games": "input-gamepad",
    "x-office-document": "document-edit", "x-office-presentation": "view-presentation",
    "tools": "configure", "wallet-open": "wallet-closed", "preferences-desktop-accessibility": "user",
    "color-management": "color-picker", "globe-small": "globe", "font": "draw-text", "input-touchpad": "input-touchpad-on",
    "input-touchscreen": "tablet", "input-tablet": "tablet", "window": "window-new",
    "network-wireless": "network-wireless-connected-100", "network-connect": "network-bluetooth",
    "media-playback-start-circled": "media-playback-start", "document-scan": "scanner",
    "utilities-log-viewer": "view-list-text", "password-copy": "password-show-on", "key-enter": "input-keyboard",
    "computer": "computer-laptop", "document-new-from-template": "document-new", "folder-cloud": "cloudstatus",
    "games-config-theme": "preferences-desktop-theme-global", "accessories-character-map": "smiley", "smartphone": "phone",
    "vcs-branch": "vcs-commit", "drive-harddisk": "drive-harddisk-symbolic", "video-display": "monitor", "favorite": "bookmarks",
    "code-context": "dialog-xml-editor", "document-share": "emblem-shared-symbolic", "security-high": "security-high-symbolic",
}

STYLE = ('<defs><style type="text/css" id="current-color-scheme">.ColorScheme-Text { color:#f5d9a8; } '
         ".ColorScheme-Background { color:#14100a; } .ColorScheme-Highlight { color:#ffb000; }</style></defs>")
LIT, BACK = 'class="ColorScheme-Highlight" fill="currentColor"', 'class="ColorScheme-Background" fill="currentColor"'


def glyph(name, breeze):
    """(size of its grid, drawing) for a single-color glyph, painted in the accent color."""
    while name:
        if name in OWN:
            return 22, f"<g {LIT}>{OWN[name]}</g>"
        for place in PLACES:
            f = breeze / place / f"{name}.svg"
            if f.exists() and (found := plain(f.read_text())):
                return found
        name = ELSE.get(name)
    return None


def plain(svg):
    """The drawing inside a Breeze icon, or None if it has more than one color."""
    size = re.search(r'viewBox="0 0 ([\d.]+) ([\d.]+)"', svg)
    inside = re.search(r"<svg[^>]*>(.*)</svg>", svg, re.S)
    if not size or not inside:
        return None
    body = re.sub(r"<defs.*?</defs>|<style.*?</style>|<!--.*?-->|<metadata.*?</metadata>", "", inside[1], flags=re.S).strip()
    if "ColorScheme-Text" not in body or re.search(r"url\(|#[0-9a-fA-F]{3,6}|<image|xlink|inkscape:|sodipodi:|ColorScheme-(?!Text)", body):
        return None
    return float(size[1]), re.sub(r"\s+", " ", body.replace("ColorScheme-Text", "ColorScheme-Highlight"))


def svg(size, body):
    return f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {size} {size}">{STYLE}{body}</svg>\n'


def placed(found, x, y, size):
    grid, body = found
    return f'<g transform="translate({x} {y}) scale({size / grid:.4f})">{body}</g>'


def tile(found):
    return svg(48, f'<rect {BACK} x="3" y="3" width="42" height="42" rx="7"/>'
                   f'<rect {LIT} opacity=".10" x="3" y="3" width="42" height="42" rx="7"/>'
                   f'<path {LIT} opacity=".65" fill-rule="evenodd" d="M10 3h28a7 7 0 0 1 7 7v28a7 7 0 0 1-7 7H10a7 7 0 0 1-7-7V10a7 7 0 0 1 7-7z'
                   'M10 4a6 6 0 0 0-6 6v28a6 6 0 0 0 6 6h28a6 6 0 0 0 6-6V10a6 6 0 0 0-6-6z"/>' + placed(found, 9, 9, 30))


def folder(found):
    shape = "M6 9h12.500l4 4H42a2.500 2.500 0 0 1 2.500 2.500V37.500A2.500 2.500 0 0 1 42 40H6A2.500 2.500 0 0 1 3.500 37.500v-26A2.500 2.500 0 0 1 6 9z"
    inner = "M6 10A1.500 1.500 0 0 0 4.500 11.500V17h39v-1.500A1.500 1.500 0 0 0 42 14H22.100l-4-4zM4.500 18v19.500A1.500 1.500 0 0 0 6 39h36a1.500 1.500 0 0 0 1.500-1.500V18z"
    return svg(48, f'<path {BACK} d="{shape}"/><path {LIT} opacity=".16" d="{shape}"/>'
                   f'<path {LIT} opacity=".30" d="M6 9h12.500l4 4H42a2.500 2.500 0 0 1 2.500 2.500V17h-41v-5.500A2.500 2.500 0 0 1 6 9z"/>'
                   f'<path {LIT} opacity=".85" fill-rule="evenodd" d="{shape}{inner}"/>'
                   + (placed(found, 16, 20.5, 16) if found else ""))


def index(name, inherits, comment):
    dirs = {"apps/48": (48, 25, 512, "Applications"), "places/48": (48, 25, 512, "Places"),
            "apps/22": (22, 16, 24, "Applications"), "places/22": (22, 16, 24, "Places")}
    out = (f"[Icon Theme]\nName={name}\nComment={comment}\nInherits={inherits},hicolor\nFollowsColorScheme=true\n"
           f"Example=folder\nDesktopDefault=48\nToolbarDefault=22\nMainToolbarDefault=22\nSmallDefault=16\nPanelDefault=48\nDialogDefault=32\n"
           f"Directories={','.join(dirs)}\n")
    for d, (size, low, high, context) in dirs.items():
        out += f"\n[{d}]\nSize={size}\nMinSize={low}\nMaxSize={high}\nType=Scalable\nContext={context}\n"
    return out


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


def main(out, breeze):
    missing = []
    for theme, inherits, name in (("event-horizon", "breeze-dark", "Event Horizon"),
                                  ("event-horizon-light", "breeze", "Event Horizon Light")):
        d = out / theme
        write(d / "index.theme", index(name, inherits, "Glowing glyphs on dark tiles, in the colors of the desktop"))
        for kind, table in (("apps", APPS), ("places", FOLDERS)):
            for want, names in table.items():
                found = glyph(want, breeze)
                if want and not found:
                    missing.append(want)
                    continue
                first, *others = names.split()
                write(d / f"{kind}/48/{first}.svg", tile(found) if kind == "apps" else folder(found))
                # At 16 to 24 pixels a tile would only be in the way. Breeze has
                # small folders in one color already.
                small = found if kind == "apps" else glyph(first, breeze) or glyph("folder", breeze)
                write(d / f"{kind}/22/{first}.svg", svg(22, placed(small, 0, 0, 22)))
                for size in ("48", "22"):
                    for other in others:
                        link = d / f"{kind}/{size}/{other}.svg"
                        link.unlink(missing_ok=True)
                        link.symlink_to(f"{first}.svg")
    if missing:
        sys.exit("No single-color glyph in Breeze for: " + " ".join(dict.fromkeys(missing)))


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3):
        sys.exit(__doc__)
    main(Path(sys.argv[1]), Path(sys.argv[2]) if len(sys.argv) == 3 else BREEZE)
