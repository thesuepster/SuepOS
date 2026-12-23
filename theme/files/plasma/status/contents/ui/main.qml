import QtQuick
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.plasma.plasmoid
import org.kde.plasma.core as PlasmaCore
import org.kde.plasma.plasma5support as P5Support

// A dashboard panel for the desktop. It asks the system a few things once, then
// only wakes up when the minute changes.
PlasmoidItem {
    id: root
    preferredRepresentation: fullRepresentation
    Plasmoid.backgroundHints: PlasmaCore.Types.DefaultBackground | PlasmaCore.Types.ConfigurableBackground

    property date now: new Date()
    property double bootTime: 0
    property string who: ""
    property string system: ""
    property string kernel: ""

    function uptime() {
        if (!bootTime) return ""
        const m = Math.max(0, Math.floor((now.getTime() - bootTime) / 60000))
        const d = Math.floor(m / 1440), h = Math.floor(m / 60) % 24
        return (d ? d + "d " : "") + h + "h " + String(m % 60).padStart(2, "0") + "m"
    }

    P5Support.DataSource {
        id: ask
        engine: "executable"
        connectedSources: ["sh -c 'cut -d\" \" -f1 /proc/uptime; echo \"$(id -un)@$(uname -n)\"; . /etc/os-release; echo \"$PRETTY_NAME\"; uname -r'"]
        onNewData: (source, data) => {
            const lines = data.stdout.trim().split("\n")
            root.bootTime = Date.now() - parseFloat(lines[0]) * 1000
            root.who = lines[1] || ""
            root.system = lines[2] || ""
            root.kernel = lines[3] || ""
            disconnectSource(source)
        }
    }

    Timer {
        // Until the next full minute, so the clock is never late.
        interval: 60050 - (root.now.getTime() % 60000)
        running: true; repeat: true
        onTriggered: root.now = new Date()
    }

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
                text: "STATUS"
            }
            Rectangle { Layout.fillWidth: true; height: 1; color: Kirigami.Theme.highlightColor; opacity: 0.35 }
        }
        Text {
            Layout.fillWidth: true
            Layout.fillHeight: true
            verticalAlignment: Text.AlignVCenter
            font { family: "VT323"; pixelSize: Math.min(parent.width / 2.1, parent.height * 0.52) }
            color: Kirigami.Theme.highlightColor
            text: Qt.formatTime(root.now, "HH:mm")
        }
        component Line: RowLayout {
            property string label
            property string value
            Layout.fillWidth: true
            Text { Layout.preferredWidth: unit * 5; font { family: "Space Mono"; pixelSize: unit * 0.72 } color: Kirigami.Theme.disabledTextColor; text: label }
            Text { Layout.fillWidth: true; elide: Text.ElideRight; textFormat: Text.PlainText; font { family: "Space Mono"; pixelSize: unit * 0.72 } color: Kirigami.Theme.textColor; text: value }
        }
        Line { label: "date"; value: Qt.formatDate(root.now, "dddd yyyy-MM-dd") }
        Line { label: "you"; value: root.who }
        Line { label: "uptime"; value: root.uptime() }
        Line { label: "system"; value: root.system }
        Line { label: "kernel"; value: root.kernel }
    }
}
