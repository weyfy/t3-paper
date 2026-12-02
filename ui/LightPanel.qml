import QtQuick

// The tablet's frontlight: fixed steps and finer − / +. The helper writes the level (backend/light.go).
// A tap outside the box closes it.
Item {
    id: p
    property var app
    readonly property real u: app.u
    visible: app.lightOpen
    function set(v) { app.send(15, { percent: Math.max(0, Math.min(100, v)) }) }

    MouseArea { anchors.fill: parent; onClicked: p.app.lightOpen = false }
    Rectangle { anchors.fill: parent; color: Theme.paper; opacity: 0.6 }

    Rectangle {
        anchors.right: parent.right; anchors.rightMargin: Math.round(30 * p.u)
        y: Math.round(130 * p.u)
        width: Math.round(col.implicitWidth + 80 * p.u)
        height: Math.round(col.implicitHeight + 80 * p.u)
        color: Theme.paper
        border.width: Math.round(Theme.line); border.color: Theme.ink; radius: Math.round(14 * p.u); antialiasing: false
        MouseArea { anchors.fill: parent } // taps on the box do not close it

        Column {
            id: col
            x: Math.round(40 * p.u); y: Math.round(40 * p.u)
            spacing: Math.round(28 * p.u)
            Row {
                spacing: Math.round(24 * p.u)
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    anchors.verticalCenter: parent.verticalCenter
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type42 * p.u); font.bold: true
                    text: "Light " + p.app.light.percent + "%"
                }
                Btn { u: p.u; text: "−"; keys: "Ctrl+-"; hint: "−"; width: Math.round(110 * p.u); enabled: p.app.light.percent > 0; onClicked: p.set(p.app.light.percent - 5) }
                Btn { u: p.u; text: "+"; keys: "Ctrl+="; hint: "+"; width: Math.round(110 * p.u); enabled: p.app.light.percent < 100; onClicked: p.set(p.app.light.percent + 5) }
            }
            // Its level as a bar, in steps of 5.
            Rectangle {
                width: Math.round(steps.width); height: Math.round(44 * p.u)
                border.width: Math.round(Theme.line); border.color: Theme.ink; radius: Math.round(6 * p.u); antialiasing: false
                Rectangle { x: Math.round(6 * p.u); y: Math.round(6 * p.u); height: Math.round(parent.height - 12 * p.u); color: Theme.ink
                    width: Math.round((parent.width - 12 * p.u) * p.app.light.percent / 100)}
                MouseArea { anchors.fill: parent; onClicked: (m) => p.set(Math.round(m.x / width * 20) * 5) }
            }
            Row {
                id: steps
                spacing: Math.round(16 * p.u)
                Repeater {
                    model: [0, 10, 25, 40, 60, 80, 100]
                    Btn {
                        required property int modelData
                        u: p.u
                        strong: p.app.light.percent === modelData
                        text: modelData === 0 ? "Off" : modelData
                        onClicked: p.set(modelData)
                    }
                }
            }
            Btn { u: p.u; quiet: true; text: "Done"; onClicked: p.app.lightOpen = false }
        }
    }
}
