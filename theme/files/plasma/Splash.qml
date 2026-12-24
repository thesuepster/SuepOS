import QtQuick

// Between login and desktop: the logo, and a light running along a row of blocks.
// Nobody knows how long the desktop will take, so this only says that something is
// happening, not how far along it is.
Rectangle {
    id: root
    color: "black"
    property int stage                           // set by Plasma
    readonly property real u: Math.max(0.62, Math.min(width / 1920, height / 1080))
    readonly property int blocks: 14

    Item {
        id: content
        anchors.fill: parent
        opacity: 0
        NumberAnimation on opacity { to: 1; duration: 400 }

        Image {
            id: logo
            anchors { horizontalCenter: parent.horizontalCenter; verticalCenter: parent.verticalCenter; verticalCenterOffset: -40 * root.u }
            source: "images/logo.png"
            height: 92 * root.u
            fillMode: Image.PreserveAspectFit
            smooth: true; mipmap: true
        }
        Row {
            id: row
            property real light: -3
            // Out of one side and back in at the other, like something in orbit.
            NumberAnimation on light { from: -3; to: root.blocks + 6; duration: 1700; loops: Animation.Infinite }
            anchors { horizontalCenter: parent.horizontalCenter; top: logo.bottom; topMargin: 52 * root.u }
            spacing: 8 * root.u
            Repeater {
                model: root.blocks
                Rectangle {
                    readonly property real behind: row.light - index     // blocks since the light went by
                    width: 16 * root.u; height: 10 * root.u
                    color: "@accent@"
                    opacity: 0.16 + 0.84 * (behind < 0 ? Math.max(0, 1 + behind) : Math.max(0, 1 - behind / 6))
                }
            }
        }
    }
}
