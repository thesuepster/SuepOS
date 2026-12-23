import QtQuick

// Between login and desktop: the logo and a row of blocks filling up.
Rectangle {
    id: root
    color: "black"
    property int stage
    readonly property real u: Math.max(0.62, Math.min(width / 1920, height / 1080))

    Item {
        id: content
        anchors.fill: parent
        opacity: 0
        NumberAnimation on opacity { to: 1; duration: 400 }

        Image {
            id: logo
            anchors { horizontalCenter: parent.horizontalCenter; verticalCenter: parent.verticalCenter; verticalCenterOffset: -40 * root.u }
            source: "images/logo.png"
            height: 130 * root.u
            fillMode: Image.PreserveAspectFit
            smooth: true; mipmap: true
        }
        Column {
            anchors { horizontalCenter: parent.horizontalCenter; top: logo.bottom; topMargin: 48 * root.u }
            spacing: 14 * root.u
            Text {
                anchors.horizontalCenter: parent.horizontalCenter
                font { family: "VT323"; pixelSize: 30 * root.u }
                color: "@dim@"
                text: "STARTING THE DESKTOP"
            }
            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 8 * root.u
                Repeater {
                    model: 6
                    Rectangle {
                        width: 34 * root.u; height: 14 * root.u
                        color: index < root.stage ? "@accent@" : "@line@"
                        Behavior on color { ColorAnimation { duration: 200 } }
                    }
                }
            }
        }
    }
}
