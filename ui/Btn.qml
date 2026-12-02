import QtQuick

// A plain e-ink button: black frame, no animation; `strong` fills it black.
// `keys` is its keyboard shortcut (a Qt key sequence, e.g. "Alt+S"); `hint` is what the small key cap
// on the button says (default: the keys). Caps show while Prefs.keyHints is on.
Rectangle {
    id: b
    property alias text: label.text
    property bool strong: false
    property bool quiet: false // a thin frame and regular type: row actions, the less used buttons
    property real u: 1
    property string keys: ""
    property string hint: keys
    readonly property bool showHint: hint !== "" && Prefs.keyHints
    readonly property color ink: !enabled ? Theme.ink : ((strong || area.pressed) ? Theme.paper : Theme.ink)
    signal clicked

    implicitWidth: Math.round(Math.max(content.implicitWidth + (quiet ? 36 : 48) * u, 80 * u))
    implicitHeight: Math.round((quiet ? 72 : 88) * u)
    radius: Math.round(10 * u); antialiasing: false
    // Lines in whole pixels and black only: grey or fractional lines come out soft on e-ink.
    // Quiet and disabled buttons get the thinner line; disabled keeps a readable label.
    border.width: Theme.outline
    border.color: Theme.ink
    color: (strong || area.pressed) && enabled ? Theme.ink : Theme.paper

    Row {
        id: content
        anchors.centerIn: parent
        spacing: Math.round(16 * b.u)
        Text {
            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            id: label
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(Math.min(implicitWidth, b.width - 24 * b.u - (cap.visible ? cap.width + content.spacing : 0)))
            elide: Text.ElideRight
            font.family: Theme.sans
            font.pixelSize: Math.round((b.quiet ? Theme.type32 : Theme.type36) * b.u)
            font.bold: !b.quiet
            color: b.ink
        }
        Rectangle {
            id: cap
            visible: b.showHint
            anchors.verticalCenter: parent.verticalCenter
            width: Math.round(capText.implicitWidth + 16 * b.u)
            height: Math.round(capText.implicitHeight + 6 * b.u)
            radius: Math.round(6 * b.u); antialiasing: false
            color: "transparent"
            border.width: Theme.outline
            border.color: b.ink
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                id: capText
                anchors.centerIn: parent
                font.family: Theme.sans
                font.pixelSize: Math.round(Theme.type24 * b.u)
                color: b.ink
                text: b.hint
            }
        }
    }

    MouseArea {
        id: area
        anchors.fill: parent
        anchors.margins: -8 * b.u // a little more to hit with a finger
        onClicked: b.clicked()
    }

    // Only a button on screen answers its key (`visible` is false when a parent page is hidden).
    Shortcut {
        sequence: b.keys
        enabled: b.keys !== "" && b.visible && b.enabled
        onActivated: b.clicked()
        // Another shortcut with the same key makes Qt call it ambiguous and fire neither.
        // xochitl takes some keys before the app sees them (measured on the tablet 2026-10-22): Ctrl+N, O, Q, W, F,
        // Ctrl+Shift+N, Q, Alt+Q, Esc, PgUp, PgDn, Del, Home, End, Ctrl+Tab, F1. Do not use those here.
        onActivatedAmbiguously: b.clicked()
    }
}
