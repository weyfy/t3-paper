import QtQuick

// Home | Work: one pill per T3 server in the top bar. The active one is inverted; an inactive one shows
// its count of chats that need you on a small amber badge (a still mark, so the colour has time to settle).
Rectangle {
    id: control
    property var app
    readonly property int pad: Math.round(6 * app.u)
    visible: app.servers.length > 1
    width: visible ? segments.width + 2 * pad : 0
    height: Math.round(72 * app.u)
    radius: Math.round(height / 2)
    color: Theme.paper
    border.color: Theme.ink; border.width: Theme.outline
    antialiasing: false
    Row {
        id: segments
        x: control.pad; y: control.pad
        spacing: Math.round(4 * control.app.u)
        Repeater {
            model: control.app.servers
            Rectangle {
                id: seg
                required property var modelData
                readonly property bool badge: !modelData.active && modelData.need > 0
                width: Math.round(content.width + 40 * control.app.u)
                height: control.height - 2 * control.pad
                radius: Math.round(height / 2)
                antialiasing: false
                color: modelData.active ? Theme.ink : Theme.paper
                Row {
                    id: content
                    anchors.centerIn: parent
                    spacing: Math.round(10 * control.app.u)
                    Text {
                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                        anchors.verticalCenter: parent.verticalCenter
                        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * control.app.u); font.bold: true
                        color: seg.modelData.active ? Theme.paper : Theme.ink
                        text: seg.modelData.name
                    }
                    Rectangle {
                        visible: seg.badge
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.max(height, Math.round(count.implicitWidth + 20 * control.app.u))
                        height: Math.round(40 * control.app.u)
                        radius: Math.round(height / 2); antialiasing: false
                        color: Theme.amber
                        Text {
                            id: count
                            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                            anchors.centerIn: parent
                            font.family: Theme.sans; font.pixelSize: Math.max(Theme.colourText, Math.round(Theme.type26 * control.app.u)); font.bold: true
                            color: Theme.paper
                            text: seg.modelData.need
                        }
                    }
                }
                MouseArea { anchors.fill: parent; onClicked: control.app.switchServer(seg.modelData.name) }
            }
        }
    }
}
