import QtQuick 2.15
import calamares.slideshow 1.0

// What there is to look at while SuepOS copies itself to the disk.
Presentation {
    id: show

    function onActivate() { timer.running = true }
    function onLeave() { timer.running = false }

    Timer {
        id: timer
        interval: 14000; repeat: true
        onTriggered: show.goToNextSlide()
    }

    component Page: Slide {
        id: page
        property string picture
        property string heading
        property string body
        property string code
        anchors.fill: parent
        Rectangle { anchors.fill: parent; color: "@bg@" }
        Image { anchors.fill: parent; source: page.picture; fillMode: Image.PreserveAspectCrop; smooth: true }
        Rectangle {
            anchors { left: parent.left; bottom: parent.bottom; margins: 24 }
            width: Math.min(parent.width - 48, 520)
            height: words.height + 36
            color: "#d9050403"
            border { width: 1; color: "@line@" }
            radius: 4
            Column {
                id: words
                anchors { left: parent.left; right: parent.right; top: parent.top; margins: 18 }
                spacing: 8
                Row {
                    spacing: 10
                    Rectangle { width: 14; height: 14; color: "@accent@"; anchors.verticalCenter: parent.verticalCenter }
                    Text { font { family: "VT323"; pixelSize: 28 } color: "@accent@"; text: page.heading }
                }
                Text {
                    width: parent.width; wrapMode: Text.WordWrap
                    font { family: "Space Mono"; pixelSize: 13 }
                    color: "@text@"; text: page.body
                }
                Text {
                    visible: page.code !== ""
                    font { family: "Space Mono"; pixelSize: 13 }
                    color: "@bright@"; text: page.code; textFormat: Text.PlainText
                }
            }
        }
    }

    Page {
        picture: "slide-hole.jpg"
        heading: "@title@"
        body: "Copying the system to your disk. This takes a few minutes, and then you restart into it."
    }
    Page {
        picture: "slide-stars.jpg"
        heading: "ANDROMEDA"
        body: "This release is named after M31, the nearest large galaxy to ours. The light that reaches you tonight left it about 2.5 million years ago."
    }
    Page {
        picture: "slide-hole.jpg"
        heading: "ONE COMMAND FOR SOFTWARE"
        body: "spkg finds and installs from Debian and Flathub alike. It takes a snapshot first, so any change can be taken back."
        code: "> spkg install vlc\n> spkg undo"
    }
    Page {
        picture: "slide-stars.jpg"
        heading: "PICK YOUR PHOSPHOR"
        body: "Amber, green or blue, from the boot menu to the desktop. The black hole follows with the nearest color a real one could have."
        code: "> suep phosphor green"
    }
}
