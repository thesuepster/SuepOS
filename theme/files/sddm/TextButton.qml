import QtQuick

// A word in brackets: [ RESTART ]. Works with the mouse, Tab and Enter.
Text {
    id: button
    property string label
    property color accent
    property color dim
    signal clicked()
    text: "[ " + label + " ]"
    color: area.containsMouse || activeFocus ? accent : dim
    activeFocusOnTab: visible
    Accessible.role: Accessible.Button
    Accessible.name: label
    Keys.onReturnPressed: clicked()
    Keys.onEnterPressed: clicked()
    Keys.onSpacePressed: clicked()
    MouseArea {
        id: area
        anchors.fill: parent
        anchors.margins: -6
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: button.clicked()
    }
}
