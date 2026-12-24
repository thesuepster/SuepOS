import QtQuick

// SuepOS login: a black hole, a clock and a terminal prompt.
Rectangle {
    id: root
    width: 1920; height: 1080
    color: "black"

    readonly property string mode: config.stringValue("mode") || "amber"
    readonly property color accent: config.stringValue("accent") || "#ffb000"
    readonly property color bright: config.stringValue("bright") || "#ffd27a"
    readonly property color textColor: config.stringValue("text") || "#f5d9a8"
    readonly property color dim: config.stringValue("dim") || "#a5803f"
    readonly property color line: config.stringValue("line") || "#4a3410"
    readonly property real u: Math.max(0.62, Math.min(width / 1920, height / 1080))
    readonly property string mono: "Space Mono"
    readonly property string retro: "VT323"

    property int userIndex: Math.max(0, userModel.lastIndex)
    property int sessionIndex: Math.max(0, sessionModel.lastIndex)
    property var users: []
    property var sessions: []
    property string message: ""
    property bool busy: false
    property date now: new Date()
    property double bootTime: 0
    readonly property string userName: users.length ? users[userIndex].name : typedName.text


    // The models only show their contents to a view, so read them out once.
    Repeater {
        model: userModel
        Item { Component.onCompleted: root.users = root.users.concat([{ name: model.name, real: model.realName || model.name }]) }
    }
    Repeater {
        model: sessionModel
        Item { Component.onCompleted: root.sessions = root.sessions.concat([model.name]) }
    }

    function login() {
        if (busy) return
        busy = true
        message = ""
        sddm.login(userName, password.text, sessionIndex)
    }

    function uptime() {
        if (!bootTime) return ""
        const m = Math.max(0, Math.floor((now.getTime() - bootTime) / 60000))
        const d = Math.floor(m / 1440), h = Math.floor(m / 60) % 24
        return "up " + (d ? d + "d " : "") + h + "h " + String(m % 60).padStart(2, "0") + "m"
    }

    Timer {
        interval: 1000; running: true; repeat: true
        onTriggered: {
            const t = new Date(), jump = t - root.now
            root.now = t
            if (jump < 0 || jump > 5000) root.readUptime()    // the clock was set
        }
    }

    function readUptime() {
        // The system allows this theme to read files (see 10-suepos.conf).
        const ask = new XMLHttpRequest()
        ask.onreadystatechange = function () {
            const s = parseFloat(ask.responseText)
            if (ask.readyState === XMLHttpRequest.DONE && s > 0) root.bootTime = Date.now() - s * 1000
        }
        try { ask.open("GET", "file:///proc/uptime"); ask.send() } catch (e) {}
    }

    Component.onCompleted: {
        readUptime()
        password.forceActiveFocus()
    }

    Connections {
        target: sddm
        function onLoginFailed() {
            root.busy = false
            root.message = "WRONG PASSWORD"
            password.text = ""
            password.forceActiveFocus()
            shake.restart()
        }
        function onLoginSucceeded() { leave.start() }
    }

    BlackHole {
        anchors.fill: parent
        mode: root.mode
        kelvin: config.intValue("kelvin") || 3000
        live: config.stringValue("live") !== "false"
    }

    // --- top: status bar -------------------------------------------------------
    Rectangle {
        id: bar
        width: parent.width; height: 44 * root.u
        color: "#99000000"
        Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: root.line }
        Text {
            anchors { left: parent.left; leftMargin: 24 * root.u; verticalCenter: parent.verticalCenter }
            font { family: root.mono; pixelSize: 16 * root.u }
            color: root.dim
            textFormat: Text.PlainText
            text: "■ " + (sddm.hostName || "suepos")
        }
        Text {
            anchors.centerIn: parent
            font { family: root.mono; pixelSize: 16 * root.u }
            color: root.dim
            text: root.uptime()
        }
        Text {
            anchors { right: parent.right; rightMargin: 24 * root.u; verticalCenter: parent.verticalCenter }
            font { family: root.mono; pixelSize: 16 * root.u }
            color: root.dim
            text: Qt.formatDate(root.now, "ddd yyyy-MM-dd")
        }
    }

    Image {
        anchors { left: parent.left; top: bar.bottom; leftMargin: 40 * root.u; topMargin: 34 * root.u }
        source: "art/logo-" + root.mode + ".png"
        height: 72 * root.u; fillMode: Image.PreserveAspectFit
        horizontalAlignment: Image.AlignLeft
        smooth: true; mipmap: true
    }

    Text {
        id: clock
        anchors { right: parent.right; top: bar.bottom; rightMargin: 40 * root.u; topMargin: 10 * root.u }
        font { family: root.retro; pixelSize: 150 * root.u }
        color: root.accent
        text: Qt.formatTime(root.now, "HH:mm")
    }
    Text {
        anchors { right: clock.right; top: clock.bottom; topMargin: -22 * root.u }
        font { family: root.retro; pixelSize: 34 * root.u }
        color: root.dim
        text: Qt.formatDate(root.now, "dddd, d MMMM").toUpperCase()
    }

    // --- the prompt --------------------------------------------------------------
    Rectangle {
        id: panel
        width: 620 * root.u
        height: rows.height + 44 * root.u
        anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom; bottomMargin: 96 * root.u }
        color: "#d9050403"
        border { width: 1; color: root.message ? root.bright : root.line }
        radius: 4

        SequentialAnimation {
            id: shake
            NumberAnimation { target: panel; property: "anchors.horizontalCenterOffset"; to: 10; duration: 45 }
            NumberAnimation { target: panel; property: "anchors.horizontalCenterOffset"; to: -10; duration: 80 }
            NumberAnimation { target: panel; property: "anchors.horizontalCenterOffset"; to: 0; duration: 45 }
        }

        Column {
            id: rows
            anchors { left: parent.left; right: parent.right; top: parent.top; margins: 22 * root.u }
            spacing: 14 * root.u

            Item {
                width: parent.width; height: title.height
                Rectangle { id: square; width: 15 * root.u; height: width; color: root.accent; anchors.verticalCenter: parent.verticalCenter }
                Text {
                    id: title
                    anchors { left: square.right; leftMargin: 12 * root.u }
                    font { family: root.retro; pixelSize: 32 * root.u }
                    color: root.accent
                    text: root.message || (root.busy ? "LOGGING IN" : "LOGIN")
                }
                Text {
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    font { family: root.retro; pixelSize: 26 * root.u }
                    color: root.bright
                    text: keyboard.capsLock ? "CAPS LOCK" : ""
                }
            }

            Row {
                spacing: 14 * root.u
                TextButton {
                    label: "<"; visible: root.users.length > 1
                    accent: root.accent; dim: root.dim
                    font { family: root.mono; pixelSize: 20 * root.u }
                    onClicked: { root.userIndex = (root.userIndex + root.users.length - 1) % root.users.length; password.text = ""; password.forceActiveFocus() }
                }
                Text {
                    visible: root.users.length > 0
                    font { family: root.mono; pixelSize: 20 * root.u }
                    color: root.textColor
                    textFormat: Text.PlainText
                    text: root.users.length ? root.users[root.userIndex].real : ""
                }
                TextInput {
                    id: typedName
                    visible: root.users.length === 0
                    width: 400 * root.u
                    font { family: root.mono; pixelSize: 20 * root.u }
                    color: root.textColor
                    activeFocusOnTab: visible
                    onAccepted: password.forceActiveFocus()
                    Text { visible: !parent.text; text: "user name"; font: parent.font; color: root.dim }
                }
                TextButton {
                    label: ">"; visible: root.users.length > 1
                    accent: root.accent; dim: root.dim
                    font { family: root.mono; pixelSize: 20 * root.u }
                    onClicked: { root.userIndex = (root.userIndex + 1) % root.users.length; password.text = ""; password.forceActiveFocus() }
                }
            }

            Item {
                width: parent.width; height: 34 * root.u
                Text {
                    id: ask
                    anchors.verticalCenter: parent.verticalCenter
                    font { family: root.mono; pixelSize: 20 * root.u }
                    color: root.dim
                    text: "password:"
                }
                TextInput {
                    id: password
                    anchors { left: ask.right; leftMargin: 12 * root.u; right: parent.right; verticalCenter: parent.verticalCenter }
                    clip: true
                    font { family: root.mono; pixelSize: 20 * root.u }
                    color: root.accent
                    echoMode: TextInput.Password
                    passwordCharacter: "•"
                    selectionColor: root.accent
                    activeFocusOnTab: true
                    enabled: !root.busy
                    onAccepted: root.login()
                    // The block cursor.
                    cursorDelegate: Rectangle {
                        width: 12 * root.u
                        color: root.accent
                        visible: password.activeFocus && root.now.getSeconds() % 2 === 0
                    }
                }
            }
        }
    }

    // --- bottom: session, keyboard, power ------------------------------------------
    Row {
        anchors { left: parent.left; bottom: parent.bottom; margins: 24 * root.u }
        spacing: 20 * root.u
        TextButton {
            label: root.sessions.length ? root.sessions[root.sessionIndex] : ""
            visible: root.sessions.length > 0
            accent: root.accent; dim: root.dim
            font { family: root.mono; pixelSize: 15 * root.u }
            onClicked: root.sessionIndex = (root.sessionIndex + 1) % root.sessions.length
        }
        TextButton {
            visible: keyboard.enabled && keyboard.layouts.length > 1
            label: visible ? keyboard.layouts[keyboard.currentLayout].shortName : ""
            accent: root.accent; dim: root.dim
            font { family: root.mono; pixelSize: 15 * root.u }
            onClicked: keyboard.currentLayout = (keyboard.currentLayout + 1) % keyboard.layouts.length
        }
    }
    Text {
        anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom; bottomMargin: 24 * root.u }
        font { family: root.mono; pixelSize: 13 * root.u }
        color: root.dim
        opacity: 0.8
        text: config.stringValue("footer")
    }
    Row {
        anchors { right: parent.right; bottom: parent.bottom; margins: 24 * root.u }
        spacing: 20 * root.u
        TextButton {
            label: "SLEEP"; visible: sddm.canSuspend
            accent: root.accent; dim: root.dim
            font { family: root.mono; pixelSize: 15 * root.u }
            onClicked: sddm.suspend()
        }
        TextButton {
            label: "RESTART"; visible: sddm.canReboot
            accent: root.accent; dim: root.dim
            font { family: root.mono; pixelSize: 15 * root.u }
            onClicked: sddm.reboot()
        }
        TextButton {
            label: "SHUT DOWN"; visible: sddm.canPowerOff
            accent: root.accent; dim: root.dim
            font { family: root.mono; pixelSize: 15 * root.u }
            onClicked: sddm.powerOff()
        }
    }

    // Fall into the dark, then the desktop comes up from it.
    Rectangle {
        id: dark
        anchors.fill: parent
        color: "black"
        opacity: 0
        NumberAnimation { id: leave; target: dark; property: "opacity"; to: 1; duration: 350 }
    }
}
