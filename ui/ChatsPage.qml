import QtQuick

// The chat list: open chats (needs you, running, pinned, newest), or the newest settled ones.
// Hold a chat still for its menu; hold and move it to put it elsewhere (open chats only).
Item {
    id: page
    property var app
    readonly property bool moving: list.moving || mark.dragging // main.qml: fast e-ink while it moves
    readonly property real rowH: Math.round(200 * app.u)
    readonly property string activeText: {
        let run = 0, you = 0
        for (const c of app.chats) { if (c.state === "running") run++; else if (c.state === "needs-you") you++ }
        const parts = []
        if (you) parts.push(you + (you === 1 ? " needs you" : " need you"))
        if (run) parts.push(run + " working")
        return parts.length ? parts.join("  ·  ") : "Nothing running"
    }

    // Dragging: the chat held, where the finger is (in the list) and the gap it would land in.
    property var dragChat: null
    property int dragFrom: -1
    property bool dragging: false
    property real fingerY: 0
    property int slot: -1

    // The rows, kept in place: a new list moves, inserts, removes or rewrites only the rows that changed, so
    // the screen redraws those, not every row (battery, 2026-11-18: rebuilding all rows on each update cost
    // several seconds of a full CPU core). Each row holds its chat as JSON, plus where its group starts.
    ListModel { id: rows }
    function sync(items) {
        for (let i = 0; i < items.length; i++) {
            const it = items[i]
            const j = JSON.stringify(Object.assign({}, it, {
                head: i === 0 || items[i - 1].group !== it.group,
                lastPinned: it.section === "pinned" && (i + 1 >= items.length || items[i + 1].section !== "pinned")
            }))
            let k = -1
            for (let r = i; r < rows.count; r++) if (rows.get(r).cid === it.id) { k = r; break }
            if (k < 0) rows.insert(i, { cid: it.id, j: j })
            else {
                if (k !== i) rows.move(k, i, 1)
                if (rows.get(i).j !== j) rows.setProperty(i, "j", j)
            }
        }
        if (rows.count > items.length) rows.remove(items.length, rows.count - items.length)
    }
    Connections { target: page.app; function onChatsChanged() { page.sync(page.app.chats) } }
    Component.onCompleted: sync(app.chats)

    function slotAt(y) { return Math.max(0, Math.min(list.count, Math.round((list.contentY - list.originY + y) / rowH))) }
    function endHold(drop) {
        if (drop && dragging && slot !== dragFrom && slot !== dragFrom + 1)
            app.send(13, { id: dragChat.id, afterId: slot === 0 ? "" : app.chats[slot - 1].id })
        else if (!dragging && dragChat) menu.open(dragChat)
        dragChat = null; dragFrom = -1; dragging = false; slot = -1
        list.interactive = true
        app.holding = false
    }

    Header {
        id: header
        app: page.app
        logo: true // T3's wordmark, then "Code": the web UI's sidebar head
        title: "Code"
        // What is active now, not how many chats are open.
        subtitle: page.app.settled ? "Settled chats, newest first" : page.activeText
        Btn { u: page.app.u; text: "+ New chat"; keys: "Ctrl+Shift+O"; strong: true; onClicked: { page.app.page = "new"; page.app.send(9, {}) } }
        Btn { u: page.app.u; quiet: true; text: "Close"; keys: "Ctrl+Shift+W"; onClicked: page.app.close() }
    }

    Row {
        id: tabs
        anchors.top: header.bottom; anchors.topMargin: Math.round(24 * page.app.u)
        anchors.left: parent.left; anchors.leftMargin: Math.round(30 * page.app.u)
        spacing: Math.round(16 * page.app.u)
        Tab { u: page.app.u; text: "Active"; keys: "Alt+O"; selected: !page.app.settled; onClicked: page.app.showChats(false) }
        Tab { u: page.app.u; keys: "Alt+S"; text: page.app.settledCount < 0 ? "Settled" : "Settled (" + page.app.settledCount + ")"; selected: page.app.settled; onClicked: page.app.showChats(true) }
        Tab { u: page.app.u; text: "Usage"; keys: "Ctrl+U"; onClicked: page.app.page = "usage" }
        Btn { u: page.app.u; quiet: true; text: "Refresh"; keys: "Ctrl+R"; onClicked: page.app.send(12, {}) }
        Btn { u: page.app.u; quiet: true; text: Prefs.keyHints ? "Hide keys" : "Show keys"; keys: "Ctrl+K"; onClicked: Prefs.keyHints = !Prefs.keyHints }
    }
    Pager {
        id: pager
        app: page.app
        target: list
        anchors.top: tabs.top
        anchors.right: parent.right; anchors.rightMargin: Math.round(30 * page.app.u)
    }

    ListView {
        id: list
        anchors.top: tabs.bottom; anchors.topMargin: Math.round(24 * page.app.u)
        anchors.bottom: parent.bottom
        width: Math.round(parent.width)
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        // All rows are built ahead: scrolling does not stop to lay them out, and a held row survives page turns.
        cacheBuffer: Math.max(2 * height, count * page.rowH)
        model: rows

        Text {

            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.

            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            visible: list.count === 0
            anchors.centerIn: parent
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * page.app.u)
            color: Theme.ink
            text: page.app.netState === "offline" ? "" : "Loading chats…"
        }

        onContentYChanged: if (page.dragging) page.slot = page.slotAt(page.fingerY)

        // Rows are a bare Item on the page's white: a filled Rectangle per row cut scrolling on the tablet from
        // ~24 to ~12 frames a second. The press shade and the drag frame exist only while they show.
        delegate: Item {
            id: row
            required property int index
            required property string j
            readonly property var chat: JSON.parse(j)
            width: Math.round(list.width)
            height: Math.round(page.rowH)
            Text {
                visible: chat.head
                x: Math.round(40 * page.app.u); y: Math.round(4)
                text: (chat.group || "Earlier").toUpperCase()
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type26 * page.app.u); font.bold: true; font.letterSpacing: 2
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            }
            Rectangle { x: Math.round(8); y: Math.round(28); width: Math.round(3); height: Math.round(parent.height - 38); visible: chat.pinned; color: Theme.ink }
            ModelMark { x: Math.round(24); y: Math.round((parent.height-height)/2)+10; height: Math.round(64 * page.app.u); provider: chat.provider || "" }
            Rectangle { anchors.fill: parent; visible: rowArea.pressed; color: Theme.paper }
            Rectangle {
                anchors.fill: parent; visible: page.dragFrom === row.index
                color: "transparent"; border.width: Math.round(Theme.line); border.color: Theme.ink
            }

            Column {
                anchors.left: parent.left; anchors.leftMargin: Math.round(150 * page.app.u)
                anchors.right: badge.left; anchors.rightMargin: Math.round(24 * page.app.u)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(8 * page.app.u)
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    width: Math.round(parent.width); elide: Text.ElideRight
                    font.family: Theme.serif; font.pixelSize: Math.round(Theme.type48 * page.app.u); font.bold: true
                    text: chat.title
                }
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    width: Math.round(parent.width); elide: Text.ElideRight
                    font.family: Theme.mono; font.pixelSize: Math.round(Theme.type30 * page.app.u)
                    color: Theme.ink
                    text: chat.project + (chat.branch ? " · ⑂ " + chat.branch : "") + (chat.when ? "  ·  " + chat.when : "")
                }
            }
            // Its key, as in T3 Code (main.qml): Ctrl+1 … Ctrl+9 for the first nine.
            Rectangle {
                id: jumpCap
                visible: false
                anchors.right: acts.left; anchors.rightMargin: Math.round(visible ? 24 * page.app.u : 0)
                anchors.verticalCenter: parent.verticalCenter
                width: Math.round(visible ? jumpText.implicitWidth + 16 * page.app.u : 0)
                height: Math.round(jumpText.implicitHeight + 6 * page.app.u)
                radius: Math.round(6 * page.app.u); antialiasing: false
                color: "transparent"
                border.width: Math.round(Theme.line); border.color: Theme.ink
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    id: jumpText
                    anchors.centerIn: parent
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type24 * page.app.u)
                    text: "Ctrl+" + (row.index + 1)
                }
            }
            StateBadge {
                id: badge
                app: page.app
                chatState: chat.state
                working: chat.working || ""
                need: chat.need || ""
                anchors.right: parent.right; anchors.rightMargin: Math.round(40 * page.app.u)
                anchors.verticalCenter: parent.verticalCenter
            }
            // Under the last pinned chat a heavier line, where the pinned ones end.
            readonly property bool lastPinned: chat.lastPinned
            Rectangle { anchors.bottom: parent.bottom; width: Math.round(parent.width); height: Theme.line; color: Theme.ink }
            MouseArea {
                id: rowArea
                anchors.fill: parent
                pressAndHoldInterval: 600
                preventStealing: page.dragChat !== null
                property real startY: 0
                onPressed: (mouse) => startY = mapToItem(list, mouse.x, mouse.y).y
                onClicked: page.app.openChat(chat.id)
                onPressAndHold: {
                    list.interactive = false // the list stops scrolling; this finger now moves the chat
                    page.app.holding = true
                    page.dragChat = chat; page.dragFrom = row.index
                    page.fingerY = startY
                }
                onPositionChanged: (mouse) => {
                    if (!page.dragChat) return
                    page.fingerY = mapToItem(list, mouse.x, mouse.y).y
                    if (!page.dragging && Math.abs(page.fingerY - startY) > 40 * page.app.u && !page.app.settled) page.dragging = true
                    if (page.dragging) page.slot = page.slotAt(page.fingerY)
                }
                onReleased: if (page.dragChat) page.endHold(true)
                onCanceled: if (page.dragChat) page.endHold(false)
            }
            // Pin and settle on every row, the long-press menu's two most used actions (ChatMenu.qml).
            Row {
                id: acts
                visible: false // Hold a row for Pin / Settle; keep titles readable.
                z: 2
                anchors.right: badge.left; anchors.rightMargin: Math.round(24 * page.app.u)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(16 * page.app.u)
                Btn {
                    u: page.app.u; quiet: true
                    visible: chat.section !== "settled"
                    text: chat.pinned ? "Unpin" : "Pin"
                    onClicked: page.app.send(14, { id: chat.id, action: chat.pinned ? "unpin" : "pin" })
                }
                Btn {
                    u: page.app.u; quiet: true
                    text: chat.section === "settled" ? "Un-settle" : "Settle"
                    onClicked: page.app.send(14, { id: chat.id, action: chat.section === "settled" ? "unsettle" : "settle" })
                }
            }
        }
    }
    // Where the held chat lands: a black line in the gap.
    Rectangle {
        visible: page.dragging && page.slot >= 0 && y > list.y - height && y < list.y + list.height
        x: Math.round(20 * page.app.u); width: Math.round(list.width - 40 * page.app.u)
        height: Math.round(10 * page.app.u)
        color: Theme.ink
        y: Math.round(list.y + page.slot * page.rowH - (list.contentY - list.originY) - height / 2)
    }
    // Held near the top or bottom edge: turn the page, once a second.
    Timer {
        interval: 900; repeat: true
        readonly property real edge: 100 * page.app.u
        running: page.dragging && (page.fingerY < edge || page.fingerY > list.height - edge)
        onTriggered: pager.jump(page.fingerY < edge ? -1 : 1)
    }

    ScrollMark { id: mark; target: list; u: page.app.u }
    ChatMenu { id: menu; app: page.app; anchors.fill: parent }
}
