import QtQuick

// One turn's work, as T3's web UI shows it between the messages: "Worked for 2m 13s" over what it ran,
// edited and called (backend/timeline.go). A tap opens or folds the list; a running turn shows its
// last steps without a tap.
Item {
    id: w
    property real u: 1
    property string head
    property string summary
    property string lines
    property bool running: false
    property bool expanded: false
    signal toggle
    readonly property var all: lines === "" ? [] : lines.split("\n")
    readonly property var shown: expanded ? all : (running ? all.slice(-4) : [])
    implicitHeight: Math.round(col.implicitHeight)

    Rectangle { width: Math.round(3); height: Math.round(parent.height); color: w.running ? Theme.blue : Theme.ink }
    Column {
        id: col
        x: Math.round(12); width: Math.round(parent.width - 12)
        spacing: Math.round(6 * w.u)
        Row {
            width: Math.round(parent.width)
            spacing: Math.round(12 * w.u)
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                id: chevron
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type24 * w.u)
                text: w.all.length === 0 ? "•" : (w.expanded ? "▼" : "▶")
            }
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                id: headText
                font.family: Theme.sans; font.bold: true
                color: w.running ? Theme.blue : Theme.ink
                font.pixelSize: Math.max(Theme.colourText, Math.round(Theme.type30 * w.u))
                text: w.head
            }
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                width: Math.round(parent.width - chevron.width - headText.width - 2 * parent.spacing)
                elide: Text.ElideRight
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type28 * w.u)
                text: w.summary
            }
        }
        Repeater {
            model: w.shown
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                required property string modelData
                x: Math.round(42 * w.u)
                width: Math.round(col.width - x)
                elide: Text.ElideRight
                font.family: Theme.mono; font.pixelSize: Math.round(Theme.type26 * w.u)
                text: modelData
            }
        }
    }
    MouseArea {
        anchors.fill: parent
        anchors.margins: Math.round(-10 * w.u)
        enabled: w.all.length > 0
        onClicked: w.toggle()
    }
}
