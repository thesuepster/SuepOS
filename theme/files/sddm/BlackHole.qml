import QtQuick

// The black hole behind the login. Live where the graphics can do it, a still
// picture where they can't (or when theme.conf says live=false, as Lite does).
Item {
    id: hole
    property string mode: "amber"
    property real kelvin: 3000
    property bool live: true
    readonly property bool moving: live && GraphicsInfo.api !== GraphicsInfo.Software
    readonly property real cycle: 48        // seconds for the clouds to come around

    // Always 1600x900, whatever the screen: the maps are exact at that size, and
    // the work stays the same on a 4K screen.
    component Map: Image { visible: false; smooth: false; cache: false }
    Map { id: r0; source: "art/r0.png" }
    Map { id: a0; source: "art/a0.png" }
    Map { id: r1; source: "art/r1.png" }
    Map { id: a1; source: "art/a1.png" }
    Map { id: clouds; source: "art/clouds.png"; smooth: true }
    Map { id: heat; source: "art/heat.png"; smooth: true }
    Map { id: back; source: "art/back-" + hole.mode + ".png"; smooth: true }

    Item {
        id: view
        width: 1600; height: 900
        anchors.centerIn: parent
        scale: Math.max(hole.width / width, hole.height / height)
        Image {
            anchors.fill: parent
            source: "art/still-" + hole.mode + ".jpg"
            visible: !shader.visible
        }
        ShaderEffect {
            id: shader
            anchors.fill: parent
            visible: hole.moving && status !== ShaderEffect.Error
            layer.enabled: true
            layer.smooth: true
            layer.textureSize: Qt.size(1600, 900)
            property real phase: 0.3
            property real kelvin: hole.kelvin
            property real level: 0
            property var r0: r0
            property var a0: a0
            property var r1: r1
            property var a1: a1
            property var clouds: clouds
            property var heat: heat
            property var back: back
            fragmentShader: "disk.frag.qsb"
        }
    }

    // 30 pictures a second at most. Nothing is drawn between them. A computer that
    // can't even manage 12 gets a disk that stands still.
    Timer {
        property double start: Date.now()
        property int count: 0
        property bool slow: false
        interval: 33; repeat: true
        running: shader.visible && !slow
        onTriggered: {
            const t = (Date.now() - start) / 1000
            count++
            if (t > 4 && count / t < 12) slow = true
            shader.phase = (0.3 + t / hole.cycle) % 1
            if (shader.level < 1) shader.level = Math.min(1, t / 1.2)
        }
    }
}
