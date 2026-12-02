import QtQuick
import net.asivery.AppLoad 1.0

// T3 Paper: a simplified T3 Code for the reMarkable Paper Pro (AppLoad app).
// The Go backend (backend/) does the networking; message numbers are listed in backend/main.go.
Rectangle {
    id: app
    anchors.fill: parent
    color: Theme.paper

    // AppLoad calls these.
    signal close
    function unloading() { chatPage.keepDraft(); endpoint.terminate() } // stop the backend too: nothing runs after the app closes

    // One unit; 0.8 of the first design (2026-11-12: "not so bulky", closer to T3's web UI).
    property real u: 0.8 * Math.max(0.45, Math.min(width / 1620, height / 1500))
    property string page: "chats" // chats | chat | new | usage
    property string netState: "ok" // ok | offline | setup
    property string netText: ""
    property bool settled: false
    property var servers: []
    property string activeServer: ""
    property var chats: []
    property int settledCount: -1 // -1 until the helper has counted
    property bool holding: false // a chat in the list is held; list updates wait
    property var heldChats: null
    onHoldingChanged: if (!holding && heldChats) { chats = heldChats; heldChats = null }
    property var git: ({})
    property var chat: null
    property var projects: []
    property var models: [] // models a new chat can use (backend/models.go)
    property var light: ({ available: false, percent: 0 }) // the frontlight (backend/light.go)
    property var clock: ({ time: "", date: "" })
    property bool lightOpen: false
    property var usage: [] // plan usage per provider (backend/usage.go)
    property string noticeText: ""
    property bool noticeError: false

    function switchServer(name) {
        if (name === activeServer) return
        chatPage.keepDraft()
        send(27, {name: name})
    }
    function cycleServer() {
        const i = servers.findIndex(s => s.active)
        if (servers.length > 1) switchServer(servers[(i + 1) % servers.length].name)
    }
    Shortcut { sequence: "Ctrl+Shift+S"; enabled: app.servers.length > 1; onActivated: app.cycleServer() }
    function send(type, obj) { if (type !== 28) noteInput(); endpoint.sendMessage(type, JSON.stringify(obj || {})) }
    // Chats by keyboard, as in T3 Code: Ctrl+1 … Ctrl+9 open that chat of the list, Ctrl+Shift+[ and ] (Ü and + on a
    // German keyboard) the one before or after the open chat.
    function jumpChat(i) { if (i < chats.length) openChat(chats[i].id) }
    function stepChat(d) {
        const i = chats.findIndex(c => c.id === chatId)
        const n = i < 0 ? (d > 0 ? 0 : chats.length - 1) : i + d
        if (n >= 0 && n < chats.length) openChat(chats[n].id)
    }
    readonly property bool chatKeys: (page === "chats" || page === "chat") && netState !== "setup"
    Repeater {
        model: 9
        Item { Shortcut { sequence: "Ctrl+" + (index + 1); enabled: app.chatKeys; onActivated: app.jumpChat(index); onActivatedAmbiguously: app.jumpChat(index) } }
    }
    Shortcut { sequences: ["Ctrl+Shift+[", "Ctrl+Shift+{", "Ctrl+{", "Ctrl+Shift+Ü"]; enabled: app.chatKeys; onActivated: app.stepChat(-1); onActivatedAmbiguously: app.stepChat(-1) }
    Shortcut { sequences: ["Ctrl+Shift+]", "Ctrl+Shift+}", "Ctrl+}", "Ctrl+Shift++", "Ctrl+Shift+*"]; enabled: app.chatKeys; onActivated: app.stepChat(1); onActivatedAmbiguously: app.stepChat(1) }

    // Redraw (a button in every top bar, Ctrl+L): a full e-ink refresh that clears ghosting. First xochitl's own
    // ghost buster, the call AppLoad makes for its windows (forceClearNow); where that is missing, the app
    // flashes the whole screen black, then white, which drives every pixel through a full change.
    function redraw() {
        if (typeof ghostBuster !== "undefined" && ghostBuster.forceClearNow) {
            console.info("Redraw: ghostBuster")
            ghostBuster.forceClearNow("T3 Code Redraw")
            return
        }
        console.info("Redraw: flash")
        flashStep = 1; flashTimer.restart()
    }
    property int flashStep: 0 // 1 black, 2 white, 0 off
    Timer { id: flashTimer; interval: 350; repeat: true; onTriggered: { app.flashStep = (app.flashStep + 1) % 3; if (app.flashStep === 0) stop() } }

    // Battery: after idleMinutes without a touch or a key the helper stops fetching and the clock stops
    // (backend/idle.go); a bar says so, and the first touch only resumes: the open page is fetched at once.
    // The terminal page never pauses.
    readonly property int idleMinutes: 10
    property bool paused: false
    property double lastInput: Date.now()
    function noteInput() { lastInput = Date.now() }
    function pause() { paused = true; clock = ({ time: "", date: "" }); send(28, { idle: true }) }
    function resume() { paused = false; lastInput = Date.now(); send(28, { idle: false }) }
    Timer {
        interval: 30000; repeat: true; running: !app.paused && app.netState !== "setup"
        onTriggered: if (app.page !== "terminal" && Date.now() - app.lastInput >= app.idleMinutes * 60000) app.pause()
    }
    function showChats(isSettled) { settled = isSettled; page = "chats"; chat = null; send(2, { settled: isSettled }) }
    property string chatId: "" // the chat open or last opened, for previous / next
    function openChat(id) { chatId = id; git = ({}); chat = null; page = "chat"; chatPage.reset(id); send(3, { id: id }) }
    function openTerminal() { if (page !== "chat" || !chatId) return; page = "terminal"; terminalPage.open() }
    Shortcut { sequence: "Ctrl+`"; enabled: app.page === "chat"; onActivated: app.openTerminal() }
    onPageChanged: if (page !== "terminal") send(18, {})
    function openWork(tab) {
        if (page !== "chat" || !chatId) return
        workPage.reset(); workPage.tab = tab || "diff"; page = "work"; send(20, {})
    }
    Shortcut { sequence: "Ctrl+Shift+D"; enabled: app.page === "chat"; onActivated: app.openWork("diff") }
    Shortcut { sequence: "Ctrl+Shift+E"; enabled: app.page === "chat"; onActivated: app.openWork("files") }
    Shortcut { sequence: "Ctrl+Shift+G"; enabled: app.page === "chat"; onActivated: app.openWork("git") }
    function notice(text, isError) { noticeText = text; noticeError = isError; noticeTimer.restart() }

    AppLoad {
        id: endpoint
        applicationID: "t3paper"
        onMessageReceived: (type, contents) => {
            let m = {}
            try { m = JSON.parse(contents) } catch (e) { return }
            switch (type) {
            case 101: app.netState = m.state; app.netText = m.text; break
            case 102:
                app.settledCount = m.settledCount
                if (app.page === "chats" && m.settled === app.settled) {
                    if (app.holding) app.heldChats = m.items // a held row must not vanish under the finger
                    else app.chats = m.items
                }
                break
            case 103: if (app.page === "chat") { app.chat = m; chatPage.update(m) } break
            case 104: app.projects = m.items; break
            case 105: workPage.loading = false; app.notice(m.text, m.error); if (m.error) chatPage.sending = false; break
            case 106: chatPage.clearComposer(); break
            case 107: app.page = "chat"; app.chat = null; chatPage.reset(""); newPage.clear(); break
            case 108: app.usage = m.groups; break
            case 109: app.models = m.items; break
            case 110: app.light = m; break
            case 111: if (!app.paused) app.clock = m; break
            case 112: if (app.page === "terminal") terminalPage.update(m); break
            case 113: if (app.page === "terminal") app.notice(m.text, m.error); break
            case 114: case 115: case 116: case 118:
                if (app.page === "work") workPage.receive(type,m)
                break
            case 117: app.git = m; break
            case 119:
                app.servers = m.items
                if (app.activeServer !== m.active) {
                    app.activeServer = m.active
                    app.heldChats = null; app.holding = false
                    app.chats = []; app.chat = null; app.chatId = ""; app.git = ({})
                    app.projects = []; app.models = []; app.usage = []
                    app.noticeText = ""; app.settled = false; app.settledCount = -1
                    app.netState = "ok"; app.netText = ""
                    app.page = "chats"; workPage.reset(); newPage.clear()
                }
                break
            }
        }
    }

    Component.onCompleted: send(1, {})

    Timer { id: noticeTimer; interval: 7000; onTriggered: app.noticeText = "" }

    // E-ink: at rest the app draws in the screen's normal mode, with grey and smooth letters. While a list
    // moves or a key is typed it draws in the fastest mode (Animation, 1-bit: quick but jagged); when it
    // stops, the screen is drawn once more in the normal mode, so the jagged frames do not stay.
    readonly property bool inkMoving: chatsPage.moving || chatPage.moving || usagePage.moving || newPage.moving || terminalPage.moving
                                      || workPage.moving
    property bool inkFast: false
    onInkMovingChanged: if (inkMoving) { inkFast = true; inkSettle.stop() } else inkSettle.restart()
    Connections {
        target: app.Window.activeFocusItem
        ignoreUnknownSignals: true
        function onTextChanged() { app.noteInput(); app.inkFast = true; inkSettle.restart() }
    }
    Timer {
        id: inkSettle
        interval: 600
        onTriggered: { app.inkFast = false; inkRepaint.start() }
    }
    // The repaint: an invisible change of opacity makes Qt draw the whole app again, now in normal mode.
    Timer {
        id: inkRepaint
        interval: 60
        onTriggered: app.opacity = app.opacity === 1 ? 0.9999 : 1
    }
    FastInk { anchors.fill: parent; fast: app.inkFast; mode: "Animation" }

    ChatsPage {
        id: chatsPage
        app: app
        anchors.fill: parent
        visible: app.page === "chats"
    }

    ChatPage {
        id: chatPage
        app: app
        anchors.fill: parent
        visible: app.page === "chat"
    }

    TerminalPage {
        id: terminalPage
        app: app
        anchors.fill: parent
        visible: app.page === "terminal"
    }

    WorkPage { id: workPage; app: app; anchors.fill: parent; visible: app.page === "work" }

    UsagePage {
        id: usagePage
        app: app
        anchors.fill: parent
        visible: app.page === "usage"
    }

    NewChatPage {
        id: newPage
        app: app
        anchors.fill: parent
        visible: app.page === "new"
    }

    // Setup: the backend has no settings file yet.
    Rectangle {
        anchors.fill: parent
        visible: app.netState === "setup"
        color: Theme.paper
        Column {
            anchors.centerIn: parent
            width: Math.round(parent.width * 0.8)
            spacing: Math.round(40 * app.u)
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                width: Math.round(parent.width); wrapMode: Text.Wrap
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type56 * app.u); font.bold: true
                text: "T3 Paper is not set up"
            }
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                width: Math.round(parent.width); wrapMode: Text.Wrap
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type38 * app.u)
                text: app.netText + "\n\nIt needs the address of T3 Code and a key. The install script writes both (see the README)."
            }
            Btn { u: app.u; text: "Close"; keys: "Ctrl+Shift+W"; onClicked: app.close() }
        }
    }

    LightPanel { app: app; anchors.fill: parent }

    // A short message at the bottom; a tap hides it.
    Rectangle {
        visible: app.noticeText !== ""
        anchors.horizontalCenter: parent.horizontalCenter
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(220 * app.u)
        width: Math.round(Math.min(parent.width - 80 * app.u, noticeLabel.implicitWidth + 80 * app.u))
        height: Math.round(noticeLabel.implicitHeight + 50 * app.u)
        radius: Math.round(12 * app.u); antialiasing: false
        color: app.noticeError ? Theme.ink : Theme.paper
        border.width: Math.round(Theme.line)
        border.color: Theme.ink
        Text {
            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            id: noticeLabel
            anchors.centerIn: parent
            width: Math.round(Math.min(implicitWidth, app.width - 160 * app.u))
            wrapMode: Text.Wrap
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type36 * app.u)
            color: app.noticeError ? Theme.paper : Theme.ink
            text: app.noticeText
        }
        MouseArea { anchors.fill: parent; onClicked: app.noticeText = "" }
    }

    // Every touch counts as use (the idle pause above). A PointHandler only watches: the touch still reaches
    // what lies under it.
    Item { anchors.fill: parent; z: 90; PointHandler { onActiveChanged: if (active) app.noteInput() } }

    // Paused: the screen keeps the last page; the first tap anywhere resumes and does nothing else.
    MouseArea {
        anchors.fill: parent; z: 95
        visible: app.paused
        onClicked: app.resume()
        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: parent.bottom; anchors.bottomMargin: Math.round(220 * app.u)
            width: Math.round(Math.min(parent.width - 80 * app.u, pausedLabel.implicitWidth + 80 * app.u))
            height: Math.round(pausedLabel.implicitHeight + 50 * app.u)
            radius: Math.round(12 * app.u); antialiasing: false
            color: Theme.ink
            Text {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                id: pausedLabel
                anchors.centerIn: parent
                width: Math.round(Math.min(implicitWidth, app.width - 160 * app.u))
                wrapMode: Text.Wrap
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type36 * app.u)
                color: Theme.paper
                text: "Paused to save battery. Tap to go on."
            }
        }
    }

    // Redraw without ghostBuster: the whole screen black, then white (redraw() above).
    Rectangle {
        anchors.fill: parent; z: 100
        visible: app.flashStep > 0
        color: app.flashStep === 1 ? Theme.ink : Theme.paper
        MouseArea { anchors.fill: parent }
    }
}
