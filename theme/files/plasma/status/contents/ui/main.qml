import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.plasmoid
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.plasma5support as P5Support

// A dashboard panel for the desktop. It looks at the clock once a second, but only
// draws something when the text on it changes.
PlasmoidItem {
    id: root
    preferredRepresentation: fullRepresentation
    Plasmoid.backgroundHints: PlasmaCore.Types.DefaultBackground | PlasmaCore.Types.ConfigurableBackground

    property double last: 0
    property double bootTime: 0
    property string clock: ""
    property string day: ""
    property string uptime: ""
    property string who: ""
    property string system: ""
    property string kernel: ""

    function tick() {
        const now = new Date(), jump = now.getTime() - last
        // The clock was set, or the computer slept: count from the start again.
        if (last && (jump < 0 || jump > 5000)) askSystem()
        last = now.getTime()
        clock = Qt.formatTime(now, "HH:mm")
        day = Qt.formatDate(now, "dddd yyyy-MM-dd")
        if (!bootTime) return
        const s = Math.max(0, Math.floor((last - bootTime) / 1000))
        const d = Math.floor(s / 86400), h = Math.floor(s / 3600) % 24
        const two = n => String(n % 60).padStart(2, "0")
        uptime = s < 3600 ? Math.floor(s / 60) + "m " + two(s) + "s"
                          : (d ? d + "d " : "") + h + "h " + two(Math.floor(s / 60)) + "m"
    }

    function askSystem() { ask.connectSource(ask.question) }

    P5Support.DataSource {
        id: ask
        // The live system has nobody to name, so it only shows the computer.
        readonly property string question: "sh -c 'cut -d\" \" -f1 /proc/uptime; [ -d /run/live ] && uname -n || echo \"$(id -un)@$(uname -n)\"; . /etc/os-release; echo \"$PRETTY_NAME\"; uname -r'"
        engine: "executable"
        onNewData: (source, data) => {
            const lines = data.stdout.trim().split("\n")
            disconnectSource(source)
            root.bootTime = Date.now() - parseFloat(lines[0]) * 1000
            root.who = lines[1] || ""
            root.system = lines[2] || ""
            root.kernel = lines[3] || ""
            root.tick()
        }
    }

    Component.onCompleted: { tick(); askSystem() }
    Timer { interval: 1000; running: true; repeat: true; onTriggered: root.tick() }

    fullRepresentation: ColumnLayout {
        readonly property int unit: Kirigami.Units.gridUnit
        Layout.minimumWidth: unit * 16
        Layout.minimumHeight: unit * 11
        Layout.preferredWidth: unit * 22
        Layout.preferredHeight: unit * 14
        spacing: 0

        RowLayout {
            spacing: Kirigami.Units.smallSpacing * 2
            Rectangle { width: unit * 0.6; height: width; color: Kirigami.Theme.highlightColor }
            Text {
                font { family: "VT323"; pixelSize: unit * 1.4 }
                color: Kirigami.Theme.highlightColor
                text: "ANDROMEDA"
            }
            Rectangle { Layout.fillWidth: true; height: 1; color: Kirigami.Theme.highlightColor; opacity: 0.35 }
        }
        Text {
            Layout.fillWidth: true
            Layout.fillHeight: true
            verticalAlignment: Text.AlignVCenter
            font { family: "VT323"; pixelSize: Math.min(parent.width / 2.1, parent.height * 0.52) }
            color: Kirigami.Theme.highlightColor
            text: root.clock
        }
        component Line: RowLayout {
            property string label
            property string value
            Layout.fillWidth: true
            Text { Layout.preferredWidth: unit * 5; font { family: "Space Mono"; pixelSize: unit * 0.72 } color: Kirigami.Theme.disabledTextColor; text: label }
            Text { Layout.fillWidth: true; elide: Text.ElideRight; textFormat: Text.PlainText; font { family: "Space Mono"; pixelSize: unit * 0.72 } color: Kirigami.Theme.textColor; text: value }
        }
        Line { label: "date"; value: root.day }
        Line { label: "host"; value: root.who }
        Line { label: "uptime"; value: root.uptime }
        Line { label: "system"; value: root.system }
        Line { label: "kernel"; value: root.kernel }
    }
}
