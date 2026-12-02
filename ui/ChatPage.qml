import QtQuick
import QtQuick.Controls

// One chat: its messages, what it is doing, open approvals and questions, and a box to write.
Item {
    id: page
    property var app
    readonly property bool moving: list.moving || mark.dragging // main.qml: fast e-ink while it moves
    readonly property var chat: app.chat
    readonly property real u: app.u
    property bool first: true

    property bool loadingEarlier: false // "Show earlier" was tapped: the next update goes to the top
    property bool followNext: false     // a message was just sent: the next update goes to the end

    // Each chat keeps what was written and not sent: leaving the chat or closing the app does not lose it.
    // Kept on the tablet (Drafts.qml), by chat id.
    property var drafts: { try { return JSON.parse(Drafts.json) } catch (e) { return {} } }
    function keepDraft() {
        if (draftFor === "") return
        if (composer.text.trim() !== "") drafts[draftFor] = composer.text
        else delete drafts[draftFor]
        const j = JSON.stringify(drafts)
        if (Drafts.json !== j) { Drafts.json = j; Drafts.sync() } // on disk now: the app can be closed any time
    }
    Timer { id: draftTimer; interval: 1500; onTriggered: page.keepDraft() } // a pause in typing saves it
    property string draftFor: ""
    property bool sending: false // between Send and the helper's answer: no second send of the same text
    function reset(id) {
        keepDraft()
        draftFor = id || ""
        msgs.clear(); opened = ({}); first = true; loadingEarlier = false; followNext = false; sending = false
        composer.text = draftFor !== "" && drafts[draftFor] ? drafts[draftFor] : ""
    }
    function clearComposer() {
        composer.text = ""; sending = false; keepDraft()
        composer.focus = false; Qt.inputMethod.hide(); followNext = true; list.positionViewAtEnd()
    }
    // At the bottom, give or take a line: then new messages scroll into view, as in T3's web UI.
    function atBottom() { return list.contentY + list.height >= list.originY + list.contentHeight + list.bottomMargin - 80 * page.u }

    // Change only the rows that changed, so the e-ink screen redraws as little as possible.
    // The helper sends the newest messages only, so a new message drops the oldest row: drop it here too
    // instead of rebuilding the list.
    function update(m) {
        if (draftFor === "") draftFor = m.id // a chat just started from the New chat page
        const follow = first || followNext || atBottom()
        const items = m.messages
        if (items.length > 0 && msgs.count > 0 && msgs.get(0).mid !== items[0].id) {
            let k = -1
            for (let j = 1; j < msgs.count; j++) if (msgs.get(j).mid === items[0].id) { k = j; break }
            if (k > 0) msgs.remove(0, k)
        }
        let i = 0
        while (i < items.length && i < msgs.count && msgs.get(i).mid === items[i].id) {
            const r = msgs.get(i), n = items[i]
            if (r.html !== n.html || r.streaming !== n.streaming || r.when !== n.when
                || r.head !== (n.head || "") || r.summary !== (n.summary || "") || r.lines !== (n.lines || ""))
                msgs.set(i, { html: n.html, streaming: n.streaming, when: n.when, head: n.head || "", summary: n.summary || "", lines: n.lines || "" })
            i++
        }
        if (i < msgs.count) msgs.remove(i, msgs.count - i)
        for (; i < items.length; i++) {
            const n = items[i]
            msgs.append({ mid: n.id, role: n.role, html: n.html, streaming: n.streaming, when: n.when,
                          head: n.head || "", summary: n.summary || "", lines: n.lines || "" })
        }
        if (loadingEarlier && !first) Qt.callLater(() => list.positionViewAtBeginning())
        else if (follow) Qt.callLater(() => list.positionViewAtEnd())
        if (follow || loadingEarlier) followNext = false
        loadingEarlier = false
        first = false
    }

    ListModel { id: msgs }
    // Work rows opened by a tap, by row id; kept while the chat is open.
    property var opened: ({})
    function toggleWork(id) {
        const end = atBottom() // the last row opened at the bottom: keep the end in view, as it grows
        const o = Object.assign({}, opened); o[id] = !o[id]; opened = o
        if (end) Qt.callLater(() => list.positionViewAtEnd())
    }

    // T3's access modes, with the web UI's names (ModeMenu.qml).
    readonly property var accessNames: ({ "approval-required": "Supervised", "auto-accept-edits": "Auto-accept edits",
                                          "auto": "Auto", "full-access": "Full access" })
    readonly property bool running: !!chat && chat.state === "running"
    function can(name) { return typeof page.app[name] === "function" }

    Header {
        id: header
        app: page.app
        backText: "‹ Chats"
        onBack: page.app.showChats(false)
        title: page.chat ? page.chat.title : "Loading…"
        // Project and branch, as T3's breadcrumb; a tap opens the git page where there is one.
        richSubtitle: true
        subtitle: page.chat ? Theme.html(page.chat.project + (page.chat.branch ? "  ·  ⑂ " + page.chat.branch : "")) + Theme.counts(page.app.git.ins, page.app.git.del) : ""
        subtitleTappable: page.can("openWork")
        onSubtitleClicked: page.app.openWork("git")
        ToolTile { u: page.u; text: "Terminal"; symbol: ">_"; visible: !!page.chat && page.can("openTerminal"); onClicked: page.app.openTerminal() }
        ToolTile { u: page.u; text: "Diff"; symbol: "±"; visible: !!page.chat && page.can("openWork"); onClicked: page.app.openWork("diff") }
        ToolTile { u: page.u; text: "Files"; symbol: "▤"; visible: !!page.chat && page.can("openWork"); onClicked: page.app.openWork("files") }
        ToolTile { u: page.u; text: "More"; symbol: "···"; visible: !!page.chat && page.chat.section !== undefined; onClicked: chatMenu.open(page.chat) }
        // The chat refreshes itself (every 3 s while T3 works); Ctrl+R still asks now.
        Shortcut { sequence: "Ctrl+R"; enabled: page.visible; onActivated: page.app.send(12, {}) }
        Shortcut { sequence: "Ctrl+."; enabled: page.visible && page.running; onActivated: page.app.send(6, {}) }
        Shortcut {
            sequence: "Ctrl+P"; enabled: page.visible && !chatMenu.visible && !!page.chat && page.chat.section !== "settled" && page.chat.section !== undefined
            onActivated: page.app.send(14, { id: page.chat.id, action: page.chat.pinned ? "unpin" : "pin" })
        }
        Shortcut {
            sequence: "Ctrl+D"; enabled: page.visible && !chatMenu.visible && !!page.chat && page.chat.section !== undefined
            onActivated: page.app.send(14, { id: page.chat.id, action: page.chat.section === "settled" ? "unsettle" : "settle" })
        }
        Shortcut { sequence: "Shift+Tab"; enabled: page.visible && !!page.chat; onActivated: planToggle.flip() }
    }

    ListView {
        id: list
        anchors.top: header.bottom
        anchors.bottom: composerBox.top
        width: Math.round(parent.width)
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        cacheBuffer: Math.max(0, 2 * height) // rows are built ahead, so scrolling does not stop to lay them out
        spacing: Math.round(36 * page.u)
        topMargin: 30 * page.u
        bottomMargin: 30 * page.u
        model: msgs

        header: Item {
            width: Math.round(list.width)
            height: Math.round(page.chat && page.chat.earlier > 0 ? 130 * page.u : 0)
            Btn {
                visible: parent.height > 0
                u: page.u
                anchors.centerIn: parent
                keys: "Ctrl+H"
                text: page.chat ? "Show " + Math.min(20, page.chat.earlier) + " earlier of " + page.chat.earlier : ""
                onClicked: { page.loadingEarlier = true; page.app.send(11, {}) }
            }
        }

        // As T3's web UI: what you wrote in a framed bubble on the right, T3's answer as plain text across
        // the page, and between them one line per turn for the work ("Worked for 2m 13s", WorkRow.qml).
        delegate: Item {
            id: row
            required property string mid
            required property string role
            required property string html
            required property bool streaming
            required property string when
            required property string head
            required property string summary
            required property string lines
            readonly property bool mine: role === "user"
            readonly property bool work: role === "work"
            readonly property real side: 40 * page.u
            width: Math.round(list.width)
            height: Math.round(work ? workRow.implicitHeight : (mine ? bubble.height + meta.height + 8 * page.u : col.implicitHeight))

            WorkRow {
                id: workRow
                visible: row.work
                x: Math.round(row.side); width: Math.round(row.width - 2 * row.side)
                u: page.u
                head: row.head; summary: row.summary; lines: row.lines
                running: row.streaming
                expanded: !!page.opened[row.mid]
                onToggle: page.toggleWork(row.mid)
            }

            // Yours: at most 80% wide, as narrow as the text.
            Rectangle {
                id: bubble
                visible: row.mine
                readonly property real pad: 30 * page.u
                width: Math.round(Math.min(mineText.implicitWidth, (row.width - 2 * row.side) * 0.8 - 2 * pad) + 2 * pad)
                height: Math.round(mineText.height + 2 * Math.round(22 * page.u))
                x: Math.round(row.width - row.side - width)
                radius: Math.round(28 * page.u); antialiasing: false
                color: Theme.paper
                border.width: Theme.outline; border.color: Theme.ink
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    id: mineText
                    x: Math.round(bubble.pad); y: Math.round(22 * page.u)
                    width: Math.round(bubble.width - 2 * bubble.pad)
                    wrapMode: Text.Wrap
                    textFormat: Text.RichText
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type42 * page.u)
                    lineHeight: 1.12
                    text: row.mine ? row.html : ""
                }
            }
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                id: meta
                visible: row.mine && row.when !== ""
                height: Math.round(visible ? implicitHeight : 0)
                anchors.right: bubble.right; anchors.rightMargin: Math.round(12 * page.u)
                y: Math.round(bubble.height + 8 * page.u)
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type24 * page.u)
                text: row.when
            }

            // T3's: plain text over the full width; its time under it, small.
            Column {
                id: col
                visible: !row.mine && !row.work
                x: Math.round(row.side); width: Math.round(row.width - 2 * row.side)
                spacing: Math.round(10 * page.u)
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    width: Math.round(parent.width)
                    wrapMode: Text.Wrap
                    textFormat: Text.RichText
                     font.pixelSize: Math.round(Theme.type42 * page.u)
                    lineHeight: 1.12
                    text: col.visible ? "<style>code,pre {font-family: 'JetBrains Mono';}</style>" + row.html : ""
                    font.family: Theme.serif
                }
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    visible: row.when !== "" || row.streaming
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type24 * page.u)
                    font.italic: row.streaming
                    text: row.streaming ? "writing…" : row.when
                }
            }
        }

        footer: Column {
            width: Math.round(list.width)
            topPadding: Math.round(30 * page.u)
            spacing: Math.round(30 * page.u)
            // A failed turn, under the last message as in T3's web UI (what T3 does shows in the work row).
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                visible: !!page.chat && page.chat.state === "error"
                x: Math.round(40 * page.u); width: Math.round(list.width - 80 * page.u)
                wrapMode: Text.Wrap; maximumLineCount: 3; elide: Text.ElideRight
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type32 * page.u); font.italic: true
                color: Theme.ink
                text: !page.chat ? "" : "Error: " + (page.chat.error || "the turn failed")
            }
            Repeater {
                model: page.chat ? page.chat.pending : []
                Item {
                    required property var modelData
                    width: Math.round(list.width)
                    height: Math.round(card.height)
                    PendingCard { id: card; app: page.app; req: modelData; x: Math.round(30 * page.u); width: Math.round(list.width - 60 * page.u)}
                }
            }
        }

        Text {

            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.

            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            visible: msgs.count === 0
            anchors.centerIn: parent
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * page.u)
            color: Theme.ink
            text: page.chat ? "No messages yet" : (page.app.netState === "offline" ? "" : "Loading…")
        }
    }
    ScrollMark { id: mark; target: list; u: page.u }

    // The writing box, as T3's web UI: a rounded frame with the text, and under it the model, Build / Plan,
    // the access mode and a round send button (stop while T3 works and nothing is written).
    // It moves up above the on-screen keyboard.
    Rectangle {
        id: composerBox
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(Qt.inputMethod.visible ? Qt.inputMethod.keyboardRectangle.height : 0)
        width: Math.round(parent.width)
        height: Math.round(frame.height + 2 * Math.round(24 * page.u))
        color: Theme.paper

        Rectangle {
            id: frame
            x: Math.round(30 * page.u); y: Math.round(24 * page.u)
            width: Math.round(parent.width - 2 * x)
            height: Math.round(scroller.height + bar.height + Math.round(14 * page.u))
            radius: Math.round(28 * page.u); antialiasing: false
            color: Theme.paper
            border.width: Theme.outline; border.color: Theme.ink

            ScrollView {
                id: scroller
                x: Math.round(10 * page.u); y: Math.round(8 * page.u)
                width: Math.round(parent.width - 2 * x)
                height: Math.round(Math.min(Math.max(composer.implicitHeight, 90 * page.u), 420 * page.u))
                TextArea {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: TextEdit.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    id: composer
                    wrapMode: TextEdit.Wrap
                    textFormat: TextEdit.PlainText
                    font.family: Theme.serif; font.pixelSize: Math.round(Theme.type42 * page.u)
                    color: Theme.ink; placeholderTextColor: Theme.ink; selectionColor: Theme.ink; selectedTextColor: Theme.paper
                    onTextChanged: draftTimer.restart()
                    // Controls' built-in placeholder uses antialiasing; draw a native glyph layer instead.
                    Text {
                        visible: parent.text.length === 0
                        x: Math.round(parent.leftPadding); y: Math.round(parent.topPadding)
                        width: Math.round(parent.width - parent.leftPadding - parent.rightPadding)
                        text: page.running ? "Add to the running turn…" : "Ask anything…"
                        font.family: Theme.serif; font.pixelSize: parent.font.pixelSize
                        color: Theme.ink
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    }
                    // Enter sends, Shift+Enter starts a new line, as in T3 on a computer.
                    Keys.onPressed: (event) => {
                        if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && !(event.modifiers & Qt.ShiftModifier)) {
                            event.accepted = true
                            if (sendBtn.canSend) sendBtn.clicked()
                        } else if ((event.modifiers & Qt.ControlModifier) && (event.modifiers & Qt.ShiftModifier)
                                   && [Qt.Key_BracketLeft, Qt.Key_BraceLeft, Qt.Key_Udiaeresis, Qt.Key_BracketRight, Qt.Key_BraceRight, Qt.Key_Plus, Qt.Key_Asterisk].includes(event.key)) {
                            // The writing box takes T3's previous / next chat keys first (main.qml); pass them on.
                            event.accepted = true
                            page.app.stepChat([Qt.Key_BracketLeft, Qt.Key_BraceLeft, Qt.Key_Udiaeresis].includes(event.key) ? -1 : 1)
                        }
                    }
                    background: Item {}
                    leftPadding: Math.round(20 * page.u); rightPadding: Math.round(20 * page.u); topPadding: Math.round(16 * page.u); bottomPadding: Math.round(8 * page.u)
                }
            }

            // The frame's footer.
            Item {
                id: bar
                x: Math.round(24 * page.u); y: Math.round(scroller.y + scroller.height)
                width: Math.round(parent.width - 2 * x)
                height: Math.round(92 * page.u)
                Row {
                    id: barRow
                    anchors.left: parent.left; anchors.verticalCenter: parent.verticalCenter
                    anchors.right: pager.left; anchors.rightMargin: Math.round(20 * page.u)
                    spacing: Math.round(20 * page.u)
                    clip: true
                    ModelMark { id: barMark; height: Math.round(42 * page.u); anchors.verticalCenter: parent.verticalCenter; provider: page.chat ? page.chat.provider || "" : "" }
                    Text {
                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                        anchors.verticalCenter: parent.verticalCenter
                        // All the room the row has beside the mark and the two switches (wide on a screen on its
                        // side); on a narrow screen at least the old 340 units, cut with "…".
                        width: Math.round(Math.min(implicitWidth, Math.max(340 * page.u, barRow.width - barMark.width
                               - (planToggle.visible ? planToggle.width : 0) - (accessChip.visible ? accessChip.width : 0) - 3 * barRow.spacing)))
                        elide: Text.ElideRight
                        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type28 * page.u); font.bold: true
                        text: page.chat && page.chat.model ? page.chat.model : ""
                    }
                    // Build | Plan, one switch with two halves.
                    Rectangle {
                        id: planToggle
                        readonly property bool plan: !!page.chat && page.chat.interactionMode === "plan"
                        function flip() { page.app.send(26, { interactionMode: plan ? "default" : "plan" }) }
                        visible: !!page.chat && page.chat.interactionMode !== undefined && page.chat.interactionMode !== ""
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.round(toggleRow.implicitWidth)
                        height: Math.round(60 * page.u)
                        radius: Math.round(height / 2); antialiasing: false
                        color: Theme.paper
                        border.width: Theme.outline; border.color: Theme.ink
                        Row {
                            id: toggleRow
                            Repeater {
                                model: [{ k: "default", t: "Build" }, { k: "plan", t: "Plan" }]
                                Rectangle {
                                    id: half
                                    required property var modelData
                                    readonly property bool on: (modelData.k === "plan") === planToggle.plan
                                    width: Math.round(halfText.implicitWidth + Math.round(40 * page.u))
                                    height: Math.round(planToggle.height)
                                    radius: Math.round(height / 2); antialiasing: false
                                    color: on ? Theme.ink : "transparent"
                                    Text {
                                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                                        id: halfText
                                        anchors.centerIn: parent
                                        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type26 * page.u); font.bold: half.on
                                        color: half.on ? Theme.paper : Theme.ink
                                        text: half.modelData.t
                                    }
                                    MouseArea { anchors.fill: parent; onClicked: if (!half.on) planToggle.flip() }
                                }
                            }
                        }
                    }
                    // Access: Supervised … Full access; a tap opens the picker.
                    Btn {
                        id: accessChip
                        anchors.verticalCenter: parent.verticalCenter
                        u: page.u; quiet: true
                        visible: !!page.chat && !!page.chat.runtimeMode
                        text: page.chat ? (page.accessNames[page.chat.runtimeMode] || page.chat.runtimeMode) + "  ▾" : ""
                        onClicked: modeMenu.open(accessChip, page.chat.runtimeMode)
                    }
                }
                // Page up / down: off the messages, so it never covers text.
                Pager { id: pager; app: page.app; target: list
                    anchors.right: sendBtn.left; anchors.rightMargin: Math.round(20 * page.u)
                    anchors.verticalCenter: parent.verticalCenter }
                // Send (↑), or Stop (■) while T3 works and the box is empty.
                Rectangle {
                    id: sendBtn
                    readonly property bool stop: page.running && composer.text.trim() === ""
                    readonly property bool canSend: composer.text.trim() !== "" && !!page.chat && !page.sending
                    readonly property bool live: stop || canSend
                    signal clicked
                    onClicked: {
                        if (stop) page.app.send(6, {})
                        else if (canSend) { page.sending = true; page.app.send(5, { text: composer.text }) }
                    }
                    anchors.right: parent.right; anchors.verticalCenter: parent.verticalCenter
                    width: Math.round(76 * page.u); height: Math.round(width)
                    radius: Math.round(width / 2); antialiasing: false
                    color: live && !sendArea.pressed ? Theme.ink : Theme.paper
                    border.width: Theme.outline; border.color: Theme.ink
                    Text {
                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                        anchors.centerIn: parent
                        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * page.u); font.bold: true
                        color: sendBtn.live && !sendArea.pressed ? Theme.paper : Theme.ink
                        text: page.sending ? "…" : (sendBtn.stop ? "■" : "▲")
                    }
                    MouseArea { id: sendArea; anchors.fill: parent; anchors.margins: Math.round(-12 * page.u); onClicked: sendBtn.clicked() }
                }
            }
        }
    }

    ModeMenu { id: modeMenu; app: page.app; anchors.fill: parent; onPicked: (mode) => page.app.send(26, { runtimeMode: mode }) }
    ChatMenu { id: chatMenu; app: page.app; anchors.fill: parent }
}
