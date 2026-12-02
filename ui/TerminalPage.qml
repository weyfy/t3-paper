import QtQuick

Item {
    id: page
    property var app
    property real u: app.u
    property var screen: ({ rows: [], cursorRow: -1, cursorCol: -1, status: "connecting", cwd: "" })
    readonly property bool moving: visible && activity.running
    readonly property int cellWidth: Math.ceil(cellMeasure.implicitWidth)
    readonly property int cellHeight: Math.ceil(cellMeasure.implicitHeight)
    readonly property int pad: Math.round(14 * u) // between the frame and the text
    readonly property int cols: Math.max(2, Math.floor((display.width - 2 * pad) / cellWidth))
    readonly property int rows: Math.max(2, Math.floor((display.height - 2 * pad) / cellHeight))
    function open() {
        screen = { rows: [], cursorRow: -1, cursorCol: -1, status: "connecting", cwd: "" }
        command.text = ""
        display.forceActiveFocus()
        resizeTimer.restart()
    }
    function update(value) { screen = value; activity.restart() }
    function write(data) { if (data.length) { app.send(17, {data: data}); activity.restart() } }
    function submit() { if (command.text.length) { write(command.text + "\r"); command.text = ""; display.forceActiveFocus() } }
    onColsChanged: if (visible) resizeTimer.restart()
    onRowsChanged: if (visible) resizeTimer.restart()
    Timer { id: resizeTimer; interval: 100; onTriggered: if (page.visible) page.app.send(16, {cols: page.cols, rows: page.rows}) }
    Timer { id: activity; interval: 450 }
    FontMetrics { id: metrics; font.family: Theme.mono; font.pixelSize: Math.round(Theme.type36 * page.u); font.hintingPreference: Font.PreferFullHinting }

    Text {
        id: cellMeasure; visible: false; text: "M"
        font.family: Theme.mono; font.pixelSize: Math.round(Theme.type36 * page.u)
        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
    }

    Header {
        id: header
        app: page.app
        title: "Terminal"
        subtitle: page.screen.cwd
        backText: "‹ Chat"
        onBack: { page.app.send(18, {}); page.app.page = "chat" }
    }
    Rectangle {
        border.width: Theme.outline; border.color: Theme.ink; color: Theme.paper
        id: display
        anchors.top: header.bottom
        anchors.bottom: controls.top
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.margins: Math.round(24 * page.u)
        clip: true
        focus: page.visible
        MouseArea { anchors.fill: parent; onClicked: display.forceActiveFocus() }
        Column {
            x: page.pad; y: page.pad
            Repeater {
                model: page.screen.rows || []
                Row {
                    required property var modelData
                    height: Math.round(page.cellHeight)
                    Repeater {
                        model: modelData
                        Rectangle {
                            required property var modelData
                            width: Math.round(Array.from(modelData.t).length * page.cellWidth); height: Math.round(page.cellHeight)
                            color: modelData.inv ? Theme.ink : Theme.paper
                            Text {
                                text: modelData.t; textFormat: Text.PlainText
                                font.family: Theme.mono; font.pixelSize: metrics.font.pixelSize
                                font.bold: modelData.b || modelData.fg !== "ink"
                                color: modelData.inv ? Theme.paper : Theme[modelData.fg]
                                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                            }
                        }
                    }
                }
            }
        }

        Rectangle {
            visible: page.screen.cursorRow >= 0 && page.screen.cursorCol >= 0
            x: Math.round(page.pad + page.screen.cursorCol * page.cellWidth)
            y: Math.round(page.pad + page.screen.cursorRow * page.cellHeight)
            width: Math.round(page.cellWidth); height: Math.round(page.cellHeight)
            color: Theme.ink
            Text {
                text: ((page.screen.textRows || [])[page.screen.cursorRow] || "").charAt(page.screen.cursorCol)
                font.family: metrics.font.family; font.pixelSize: metrics.font.pixelSize

                color: Theme.paper
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            }
        }
        Keys.onShortcutOverride: event => {
            if ((event.modifiers & Qt.ControlModifier) && event.key >= Qt.Key_A && event.key <= Qt.Key_Z)
                event.accepted = true
        }
        Keys.onPressed: event => {
            let data = ""
            if (event.modifiers & Qt.AltModifier || event.modifiers & Qt.MetaModifier) return
            if ((event.modifiers & Qt.ControlModifier) && event.key >= Qt.Key_A && event.key <= Qt.Key_Z)
                data = String.fromCharCode(event.key - Qt.Key_A + 1)
            else {
                switch (event.key) {
                case Qt.Key_Return: case Qt.Key_Enter: data = "\r"; break
                case Qt.Key_Backspace: data = "\x7f"; break
                case Qt.Key_Tab: data = "\t"; break
                case Qt.Key_Escape: data = "\x1b"; break
                case Qt.Key_Up: data = "\x1b[A"; break
                case Qt.Key_Down: data = "\x1b[B"; break
                case Qt.Key_Right: data = "\x1b[C"; break
                case Qt.Key_Left: data = "\x1b[D"; break
                default: if (!(event.modifiers & Qt.ControlModifier)) data = event.text
                }
            }
            if (data.length) { page.write(data); event.accepted = true }
        }
    }
    Column {
        id: controls
        anchors.left: parent.left; anchors.right: parent.right
        anchors.bottom: parent.bottom
        anchors.margins: Math.round(24 * page.u)
        spacing: Math.round(20 * page.u)
        Row {
            spacing: Math.round(16 * page.u)
            Text {
                width: Math.round(Math.max(100 * page.u, controls.width - restartBtn.width - clearBtn.width - 2 * parent.spacing)) // the buttons end at the right edge
                anchors.verticalCenter: parent.verticalCenter
                font.bold: true
                color: page.screen.status === "running" ? Theme.green : Theme.red
                text: "● " + page.screen.status + (display.activeFocus ? " · Keyboard ready" : " · Command")
                font.family: Theme.sans; font.pixelSize: Math.max(Theme.colourText, Math.round(Theme.type32 * page.u))
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            }
            Btn { id: restartBtn; u: page.u; text: "Restart"; onClicked: { page.app.send(19, {what:"restart"}); display.forceActiveFocus() } }
            Btn { id: clearBtn; u: page.u; text: "Clear"; onClicked: { page.app.send(19, {what:"clear"}); display.forceActiveFocus() } }
        }
        Row {
            spacing: Math.round(12 * page.u)
            Repeater {
                model: [
                    {label:"Esc",data:"\x1b"}, {label:"Tab",data:"\t"},
                    {label:"Ctrl+C",data:"\x03"}, {label:"Ctrl+D",data:"\x04"},
                    {label:"↑ Up",data:"\x1b[A"}, {label:"↓ Down",data:"\x1b[B"},
                    {label:"← Left",data:"\x1b[D"}, {label:"→ Right",data:"\x1b[C"},
                    {label:"Enter",data:"\r"}
                ]
                Btn {
                    required property var modelData
                    u: page.u; text: modelData.label
                    onClicked: { page.write(modelData.data); display.forceActiveFocus() }
                }
            }
        }
        Row {
            width: Math.round(parent.width)
            spacing: Math.round(20 * page.u)
            Rectangle {
                width: Math.round(parent.width - sendButton.width - parent.spacing)
                height: Math.round(sendButton.height)
                color: Theme.paper
                border.color: Theme.ink; border.width: Theme.outline
                TextInput {
                    id: command
                    anchors.fill: parent; anchors.margins: Math.round(14 * page.u)
                    font.family: Theme.mono; font.pixelSize: Math.round(Theme.type34 * page.u)
                    color: Theme.ink; selectionColor: Theme.ink; selectedTextColor: Theme.paper
                    clip: true; selectByMouse: true
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    onAccepted: page.submit()
                }
                Text {
                    visible: !command.text && !command.activeFocus
                    anchors.left: parent.left; anchors.leftMargin: Math.round(14 * page.u)
                    anchors.verticalCenter: parent.verticalCenter
                    text: "Type a command"
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * page.u)
                    color: Theme.ink
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                }
            }
            Btn { id: sendButton; u: page.u; text: "Send"; strong: true; onClicked: page.submit() }
        }
    }
}
