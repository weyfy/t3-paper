import QtQuick
import QtQuick.Controls

// The long-press menu on a chat: T3's own actions (pin, rename, settle, wake, archive, delete).
// Covers the page; a tap outside the box closes it. Delete asks once more.
Item {
    id: m
    property var app
    property var chat: null // the chat item from the list
    readonly property real u: app.u
    property bool renaming: false
    property bool confirmDelete: false
    visible: chat !== null

    function open(c) { renaming = false; confirmDelete = false; chat = c }
    function close() { chat = null; nameField.focus = false; Qt.inputMethod.hide() }
    function run(action, extra) {
        const msg = { id: chat.id, action: action }
        if (extra) msg.title = extra
        app.send(14, msg)
        close()
    }

    MouseArea { anchors.fill: parent; onClicked: m.close() }
    Rectangle { anchors.fill: parent; color: Theme.paper; opacity: 0.6 }

    Rectangle {
        anchors.horizontalCenter: parent.horizontalCenter
        y: Math.round(Math.max(60 * m.u, Math.min(parent.height * 0.25, parent.height - height - (Qt.inputMethod.visible ? Qt.inputMethod.keyboardRectangle.height : 0) - 30 * m.u)))
        width: Math.round(Math.min(parent.width - 120 * m.u, 1100 * m.u))
        height: Math.round(col.implicitHeight + 80 * m.u)
        color: Theme.paper
        border.width: Math.round(Theme.line); border.color: Theme.ink; radius: Math.round(14 * m.u); antialiasing: false
        MouseArea { anchors.fill: parent } // taps on the box do not close it

        Column {
            id: col
            x: Math.round(40 * m.u); y: Math.round(40 * m.u)
            width: Math.round(parent.width - 80 * m.u)
            spacing: Math.round(24 * m.u)

            Text {

                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.

                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                width: Math.round(parent.width); elide: Text.ElideRight
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * m.u); font.bold: true
                text: m.chat ? m.chat.title : ""
            }

            // Rename: the name to type, then Save.
            Row {
                visible: m.renaming
                spacing: Math.round(20 * m.u)
                TextField {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: TextInput.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    id: nameField
                    width: Math.round(col.width - saveBtn.width - 20 * m.u)
                    height: Math.round(96 * m.u)
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type36 * m.u)
                    background: Rectangle { border.width: Math.round(Theme.line); border.color: Theme.ink; radius: Math.round(10 * m.u); antialiasing: false }
                    onAccepted: if (saveBtn.enabled) saveBtn.clicked()
                }
                Btn { id: saveBtn; u: m.u; strong: true; text: "Save"; hint: "Enter"; enabled: nameField.text.trim() !== ""; onClicked: m.run("rename", nameField.text.trim()) }
            }

            Flow {
                visible: !m.renaming
                width: Math.round(parent.width)
                spacing: Math.round(20 * m.u)
                readonly property string section: m.chat ? m.chat.section : ""
                Btn { u: m.u; text: "Pin"; keys: "Ctrl+P"; visible: parent.section === "active" || parent.section === "snoozed"; onClicked: m.run("pin") }
                Btn { u: m.u; text: "Unpin"; keys: "Ctrl+P"; visible: parent.section === "pinned"; onClicked: m.run("unpin") }
                Btn {
                    u: m.u; text: "Rename"; keys: "Ctrl+E"
                    onClicked: { nameField.text = m.chat.title; m.renaming = true; nameField.forceActiveFocus(); nameField.selectAll() }
                }
                Btn { u: m.u; text: "Settle"; keys: "Ctrl+D"; visible: parent.section !== "settled"; onClicked: m.run("settle") }
                Btn { u: m.u; text: "Un-settle"; keys: "Ctrl+D"; visible: parent.section === "settled"; onClicked: m.run("unsettle") }
                Btn { u: m.u; text: "Wake"; keys: "Alt+W"; visible: parent.section === "snoozed"; onClicked: m.run("wake") }
                Btn { u: m.u; text: "Archive"; keys: "Ctrl+A"; enabled: !!m.chat && m.chat.state !== "running"; onClicked: m.run("archive") }
                Btn {
                    u: m.u
                    text: m.confirmDelete ? "Really delete?" : "Delete"
                    keys: "Ctrl+Backspace"; hint: "Ctrl+Bksp"
                    strong: m.confirmDelete
                    onClicked: m.confirmDelete ? m.run("delete") : (m.confirmDelete = true)
                }
            }
            Btn { u: m.u; text: "Cancel"; keys: "Alt+Left"; hint: "Alt+←"; onClicked: m.close() }
        }
    }
}
