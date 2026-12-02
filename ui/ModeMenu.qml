import QtQuick

// The composer's access picker, as in T3's web UI: Supervised, Auto-accept edits, Auto, Full access.
// Opens above the chip that called it; a tap outside closes it.
Item {
    id: m
    property var app
    readonly property real u: app.u
    property string current: ""
    property Item anchorItem: null
    signal picked(string mode)
    visible: false
    function open(at, cur) { anchorItem = at; current = cur; visible = true }
    readonly property var modes: [
        { mode: "approval-required", label: "Supervised", detail: "Asks before commands and edits" },
        { mode: "auto-accept-edits", label: "Auto-accept edits", detail: "Edits without asking, asks for commands" },
        { mode: "auto", label: "Auto", detail: "Decides itself what needs asking" },
        { mode: "full-access", label: "Full access", detail: "Never asks" }
    ]

    MouseArea { anchors.fill: parent; onClicked: m.visible = false }
    Rectangle {
        id: box
        readonly property point p: m.anchorItem ? m.anchorItem.mapToItem(m, 0, 0) : Qt.point(0, 0)
        x: Math.round(Math.max(Math.round(20 * m.u), Math.min(m.width - width - Math.round(20 * m.u), p.x)))
        y: Math.round(Math.max(Math.round(20 * m.u), p.y - height - Math.round(12 * m.u)))
        width: Math.round(700 * m.u)
        height: Math.round(col.implicitHeight + Math.round(24 * m.u))
        color: Theme.paper
        border.width: Theme.outline; border.color: Theme.ink
        radius: Math.round(16 * m.u); antialiasing: false
        MouseArea { anchors.fill: parent }
        Column {
            id: col
            // Inside the frame: a row over the full width would cover the frame's sides.
            x: box.border.width; y: Math.round(12 * m.u)
            width: Math.round(parent.width - 2 * x)
            Repeater {
                model: m.modes
                Rectangle {
                    required property var modelData
                    readonly property bool on: modelData.mode === m.current
                    width: Math.round(col.width)
                    height: Math.round(96 * m.u)
                    color: rowArea.pressed ? Theme.ink : Theme.paper
                    // The current mode: a drawn dot, not a glyph (the tablet's fonts have no check mark).
                    Rectangle {
                        visible: parent.on
                        width: Math.round(18 * m.u); height: width; radius: Math.round(width / 2); antialiasing: false
                        x: Math.round(30 * m.u); y: Math.round(inner.y + label.height / 2 - height / 2)
                        color: rowArea.pressed ? Theme.paper : Theme.ink
                    }
                    Column {
                        id: inner
                        anchors.verticalCenter: parent.verticalCenter
                        x: Math.round(66 * m.u)
                        width: Math.round(parent.width - x - 30 * m.u)
                        Text {
                            id: label
                            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type32 * m.u); font.bold: true
                            color: rowArea.pressed ? Theme.paper : Theme.ink
                            text: modelData.label
                        }
                        Text {
                            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type26 * m.u)
                            color: rowArea.pressed ? Theme.paper : Theme.ink
                            text: modelData.detail
                        }
                    }
                    MouseArea {
                        id: rowArea
                        anchors.fill: parent
                        onClicked: { m.visible = false; if (modelData.mode !== m.current) m.picked(modelData.mode) }
                    }
                }
            }
        }
    }
}
