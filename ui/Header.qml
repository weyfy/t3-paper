import QtQuick

// Top bar: optional back button, a title with a small second line, buttons on the right (children),
// then Redraw on every page (a full e-ink refresh against ghosting), and under it a strip when T3
// cannot be reached.
Column {
    id: h
    property var app
    property string title
    property bool richSubtitle: false
    property string subtitle
    property string backText: ""
    property bool logo: false // T3's wordmark before the title, as in the web UI's sidebar
    signal subtitleClicked
    property bool subtitleTappable: false
    signal back
    default property alias buttons: pageButtons.data

    width: Math.round(parent.width)

    Item {
        width: Math.round(parent.width)
        height: Math.round(165 * h.app.u)

        Btn {
            id: backBtn
            u: h.app.u
            visible: h.backText !== ""
            anchors.left: parent.left; anchors.leftMargin: Math.round(30 * h.app.u)
            anchors.verticalCenter: parent.verticalCenter
            text: h.backText
            keys: "Alt+Left"; hint: "Alt+←"
            onClicked: h.back()
        }
        Column {
            anchors.left: backBtn.visible ? backBtn.right : parent.left
            anchors.leftMargin: Math.round(30 * h.app.u)
            anchors.right: right.left; anchors.rightMargin: Math.round(20 * h.app.u)
            anchors.verticalCenter: parent.verticalCenter
            Row {
                width: Math.round(parent.width)
                height: Math.max(titleText.implicitHeight, serverSwitch.visible ? serverSwitch.height : 0)
                spacing: Math.round(14 * h.app.u)
                T3Logo {
                    id: mark
                    visible: h.logo
                    anchors.verticalCenter: parent.verticalCenter
                    height: Math.round(36 * h.app.u)
                }
                ServerSwitch { id: serverSwitch; app: h.app; visible: h.logo && app.servers.length > 1; anchors.verticalCenter: parent.verticalCenter }
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    id: titleText
                    visible: !serverSwitch.visible
                    anchors.verticalCenter: parent.verticalCenter
                    width: Math.max(0, Math.round(parent.width - (mark.visible ? mark.width + parent.spacing : 0) - (serverSwitch.visible ? serverSwitch.width + parent.spacing : 0))); elide: Text.ElideRight
                    font.family: Theme.serif; font.pixelSize: Math.round(Theme.type48 * h.app.u); font.bold: true
                    text: h.title
                }
            }
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                width: Math.round(parent.width); elide: Text.ElideRight
                visible: h.subtitle !== ""
                font.family: Theme.mono; font.pixelSize: Math.max(Theme.colourText, Math.round(Theme.type30 * h.app.u))
                color: Theme.ink
                text: h.subtitle
                textFormat: h.richSubtitle ? Text.RichText : Text.PlainText
                MouseArea { anchors.fill: parent; anchors.margins: Math.round(-10 * h.app.u); enabled: h.subtitleTappable; onClicked: h.subtitleClicked() }
            }
        }
        Row {
            id: right
            anchors.right: parent.right; anchors.rightMargin: Math.round(30 * h.app.u)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(20 * h.app.u)
            Row { id: pageButtons; spacing: Math.round(20 * h.app.u); anchors.verticalCenter: parent.verticalCenter }
            // Redraw: a full e-ink refresh against ghosting (main.qml, redraw()).
            Btn { u: h.app.u; quiet: true; text: "Redraw"; keys: "Ctrl+L"; anchors.verticalCenter: parent.verticalCenter; onClicked: h.app.redraw() }
            // The clock, and under it the frontlight level; a tap opens the light panel (LightPanel.qml).
            Item {
                anchors.verticalCenter: parent.verticalCenter
                visible: h.logo && (h.app.clock.time !== "" || h.app.light.available)
                width: Math.round(Math.max(clockText.implicitWidth, lightText.implicitWidth))
                height: Math.round(clockCol.implicitHeight)
                Column {
                    id: clockCol
                    anchors.right: parent.right
                    Text {
                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                        id: clockText
                        anchors.right: parent.right
                        font.family: Theme.mono; font.pixelSize: Math.round(Theme.type36 * h.app.u); font.bold: true
                        text: h.app.clock.time
                    }
                    Text {
                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                        id: lightText
                        anchors.right: parent.right
                        visible: h.app.light.available
                        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type24 * h.app.u)
                        color: Theme.ink
                        text: "Light " + h.app.light.percent + "%"
                    }
                }
                MouseArea {
                    anchors.fill: parent; anchors.margins: Math.round(-20 * h.app.u)
                    enabled: h.app.light.available
                    onClicked: h.app.lightOpen = true
                }
            }
        }
    }
    Rectangle { width: Math.round(parent.width); height: Math.round(Math.max(1, Math.round(3 * h.app.u))); color: Theme.ink }
    Rectangle {
        width: Math.round(parent.width)
        height: Math.round(offline.implicitHeight + 30 * h.app.u)
        visible: h.app.netState === "offline"
        color: Theme.ink
        Text {
            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            id: offline
            anchors.verticalCenter: parent.verticalCenter
            x: Math.round(30 * h.app.u); width: Math.round(parent.width - 60 * h.app.u)
            wrapMode: Text.Wrap
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type34 * h.app.u)
            color: Theme.paper
            text: "Offline: " + h.app.netText + " Trying again."
        }
    }
}
