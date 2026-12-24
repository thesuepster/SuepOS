import io.calamares.ui 1.0
import io.calamares.core 1.0
import QtQuick 2.15

// The steps on the left, as a terminal would list them.
Rectangle {
    id: side
    width: 224
    height: 640
    color: "@panel@"

    Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: "@line@" }

    Image {
        id: logo
        anchors { left: parent.left; top: parent.top; leftMargin: 20; topMargin: 26 }
        width: 150; fillMode: Image.PreserveAspectFit
        source: "file:/" + Branding.imagePath(Branding.ProductLogo)
        smooth: true; mipmap: true
    }
    Text {
        id: edition
        anchors { left: logo.left; top: logo.bottom; topMargin: 6 }
        font { family: "VT323"; pixelSize: 18 }
        color: "@dim@"
        text: "@title@"
    }

    Column {
        anchors { left: parent.left; right: parent.right; top: edition.bottom; topMargin: 34 }
        Repeater {
            model: ViewManager
            Rectangle {
                readonly property bool current: index === ViewManager.currentStepIndex
                readonly property bool done: index < ViewManager.currentStepIndex
                width: parent.width - 1; height: 38
                color: current ? "@accent@" : "transparent"
                Text {
                    anchors { left: parent.left; leftMargin: 20; verticalCenter: parent.verticalCenter }
                    font { family: "Space Mono"; pixelSize: 14; bold: current }
                    color: current ? "@bg@" : done ? "@accent@" : "@dim@"
                    text: (current ? "■ " : done ? "✓ " : "· ") + display
                }
            }
        }
    }

    Text {
        anchors { left: logo.left; bottom: parent.bottom; bottomMargin: 20 }
        font { family: "Space Mono"; pixelSize: 11 }
        color: "@dim@"
        text: "Powered by Debian"
    }
}
