// The first desktop a new user sees: one see-through panel, and the status
// panel on the desktop itself.
const panel = new Panel
panel.location = "bottom"
panel.height = 2 * Math.ceil(gridUnit * 2.6 / 2)

const start = panel.addWidget("org.kde.plasma.kickoff")
start.currentConfigGroup = ["General"]
start.writeConfig("icon", "suepos-symbolic")

const tasks = panel.addWidget("org.kde.plasma.icontasks")
tasks.currentConfigGroup = ["General"]
tasks.writeConfig("launchers", ["applications:org.kde.konsole.desktop", "preferred://filemanager", "preferred://browser"])

panel.addWidget("org.kde.plasma.marginsseparator")
panel.addWidget("org.kde.plasma.systemtray")

const clock = panel.addWidget("org.kde.plasma.digitalclock")
clock.currentConfigGroup = ["Appearance"]
clock.writeConfig("autoFontAndSize", false)
clock.writeConfig("fontFamily", "VT323")
clock.writeConfig("fontSize", 20)
clock.writeConfig("fontWeight", 400)
clock.writeConfig("use24hFormat", 2)
clock.writeConfig("dateFormat", "isoDate")

for (const desktop of desktopsForActivity(currentActivity())) {
    desktop.wallpaperPlugin = "org.kde.image"
    if (desktop.screen === 0) {
        // On the right: the icons on the desktop start on the left.
        const u = gridUnit, screen = screenGeometry(desktop.screen)
        desktop.addWidget("org.suepos.status", screen.width - 24 * u, 2 * u, 22 * u, 14 * u)
    }
}
