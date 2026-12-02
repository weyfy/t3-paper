import QtQuick

Item {
    id: work
    property var app
    property string tab: "diff"
    property var diff: ({turns: 0, turn: 0, files: [], more: false, page: 0})
    property var folder: ({path: "", entries: []})
    property var file: null
    property var progress: ({text: "", done: true, error: false})
    property string confirmAction: ""
    property bool loading: false
    readonly property real u: app.u
    readonly property bool moving: visible && (body.moving || scroll.dragging)
    function reset() {
        diff = {turns: 0, turn: 0, files: [], more: false, page: 0}
        folder = {path: "", entries: []}; file = null; confirmAction = ""; loading = true
        progress = {text: "", done: true, error: false}; body.contentY = 0
    }
    function receive(type, m) {
        loading = false
        if (type === 114) diff = m
        if (type === 115) { folder = m; file = null }
        if (type === 116) file = m
        if (type === 118) progress = m
        body.contentY = 0
    }
    function browse(p) { loading = true; app.send(22, {path:p}) }
    function read(p, n) { loading = true; app.send(23, {path:p, page:n}) }
    function turn(n) { loading = true; app.send(21, {turn:n}) }
    onTabChanged: body.contentY = 0

    Header {
        id: header; app: work.app; title: "Work"; backText: "‹ Chat"
        richSubtitle: true
        subtitle: Theme.html(work.app.git.branch || "") + Theme.counts(work.app.git.ins, work.app.git.del)
        onBack: { work.confirmAction = ""; work.app.page = "chat"; work.app.send(3, {id:work.app.chatId}) }
    }
    Row {
        id: tabs; anchors.top: header.bottom; anchors.left: parent.left
        anchors.margins: Math.round(25 * work.u); spacing: Math.round(20 * work.u)
        Repeater {
            model: [{key:"diff",label:"Diff"},{key:"files",label:"Files"},{key:"git",label:"Git"}]
            Btn { required property var modelData; u: work.u; text: modelData.label; strong: work.tab === modelData.key; onClicked: work.tab = modelData.key }
        }
    }
    Flickable {
        id: body
        anchors.top: tabs.bottom; anchors.topMargin: Math.round(25 * work.u)
        anchors.bottom: footer.top; anchors.bottomMargin: Math.round(20 * work.u)
        anchors.left: parent.left; anchors.right: parent.right
        clip: true; contentWidth: width; contentHeight: content.height + 40 * work.u
        Column {
            id: content; x: Math.round(30 * work.u); width: Math.round(body.width - 100 * work.u); spacing: Math.round(22 * work.u)
            WorkText { u: work.u; visible: work.loading; text: "Loading…" }
            Column {
                width: Math.round(parent.width); spacing: Math.round(24 * work.u); visible: work.tab === "diff"
                Row {
                    spacing: Math.round(20 * work.u)
                    Btn { u: work.u; text: "‹"; enabled: work.diff.turn > 0; onClicked: work.turn(work.diff.turn - 1) }
                    WorkText { u: work.u; anchors.verticalCenter: parent.verticalCenter; text: work.diff.turn === 0 ? "Whole chat" : "Turn " + work.diff.turn + " / " + work.diff.turns }
                    Btn { u: work.u; text: "›"; enabled: work.diff.turn < work.diff.turns; onClicked: work.turn(work.diff.turn + 1) }
                }
                WorkText { u: work.u; width: Math.round(parent.width); visible: !work.loading && work.diff.files.length === 0; text: work.diff.turns === 0 ? "No completed checkpoints yet." : "No changes in this range." }
                Repeater {
                    model: work.diff.files
                    Column {
                        required property var modelData
                        width: Math.round(parent.width); spacing: Math.round(12 * work.u)
                        Rectangle { width: Math.round(parent.width); height: Math.round(Math.max(1, Math.round(2 * work.u))); color: Theme.ink }
                        WorkText { u: work.u; width: Math.round(parent.width); font.bold: true; textFormat: Text.RichText; text: Theme.html(modelData.path) + "   <font color='" + Theme.green + "'>+" + modelData.ins + "</font> <font color='" + Theme.red + "'>−" + modelData.del + "</font>" }
                        Repeater {
                            model: modelData.lines
                            Item {
                                required property var modelData
                                width: Math.round(parent.width); height: Math.round(patchLine.implicitHeight)
                                Rectangle { visible: modelData.kind === "add"; width: Math.round(1); height: Math.round(parent.height); color: Theme.ink }
                                WorkText { u: work.u; x: Math.round(10 * work.u); width: Math.round(30 * work.u); font.family: Theme.mono; text: modelData.kind === "add" ? "+" : modelData.kind === "del" ? "−" : "" }
                                WorkText { u: work.u; x: Math.round(45 * work.u); width: Math.round(110 * work.u); font.pixelSize: Math.round(Theme.type27 * work.u); font.family: Theme.mono; text: (modelData.old || "") + " " + (modelData.new || "") }
                                WorkText {
                                    id: patchLine; u: work.u; x: Math.round(165 * work.u); width: Math.round(parent.width - x)
                                    font.family: Theme.mono; font.pixelSize: Math.max(Theme.colourText, Math.round(Theme.type34 * work.u))
                                    font.bold: modelData.kind !== "context"; color: modelData.kind === "add" ? Theme.green : modelData.kind === "del" ? Theme.red : modelData.kind === "hunk" ? Theme.blue : Theme.ink; text: modelData.text || " "
                                }
                            }
                        }
                    }
                }
            }
            Column {
                width: Math.round(parent.width); spacing: Math.round(14 * work.u); visible: work.tab === "files"
                WorkText { u: work.u; width: Math.round(parent.width); font.bold: true; text: work.file ? work.file.path : "/" + work.folder.path }
                Btn {
                    u: work.u; text: ".."; visible: work.file !== null || work.folder.path !== ""
                    onClicked: work.browse(work.file ? work.folder.path : work.folder.path.split("/").slice(0,-1).join("/"))
                }
                WorkText { u: work.u; width: Math.round(parent.width); visible: !!(work.file ? work.file.truncated : work.folder.truncated); text: "T3 truncated this result. Some content is unavailable." }
                WorkText { u: work.u; visible: !work.file && !work.loading && work.folder.entries.length === 0; text: "This folder is empty." }
                Repeater {
                    model: work.file ? [] : work.folder.entries
                    Item {
                        // A plain row with one whole-pixel line below, as the chat list; folders in bold, as the web UI's tree.
                        required property var modelData
                        width: Math.round(parent.width); height: Math.round(Math.max(90 * work.u, entry.implicitHeight + 30 * work.u)) // whole pixels, or every other line falls between two
                        Rectangle { anchors.bottom: parent.bottom; width: Math.round(parent.width); height: Math.round(Math.max(2, Math.round(2 * work.u))); color: Theme.ink } // 2 px: a 1 px line at a fractional y can drop out
                        WorkText { id: entry; u: work.u; x: Math.round(18 * work.u); width: Math.round(parent.width - 36 * work.u); anchors.verticalCenter: parent.verticalCenter; font.bold: modelData.kind === "directory"; text: modelData.path.split("/").pop() + (modelData.kind === "directory" ? "/" : "") }
                        MouseArea { anchors.fill: parent; onClicked: modelData.kind === "directory" ? work.browse(modelData.path) : work.read(modelData.path,0) }
                    }
                }
                Repeater {
                    model: work.file ? work.file.lines : []
                    Row {
                        required property var modelData
                        width: Math.round(parent.width)
                        WorkText { u: work.u; width: Math.round(100 * work.u); font.family: Theme.mono; font.pixelSize: Math.round(Theme.type30 * work.u); text: modelData.new }
                        WorkText { u: work.u; width: Math.round(parent.width - 100 * work.u); font.family: Theme.mono; font.pixelSize: Math.round(Theme.type30 * work.u); text: modelData.text || " " }
                    }
                }
            }
            Column {
                width: Math.round(parent.width); spacing: Math.round(25 * work.u); visible: work.tab === "git"
                WorkText { u: work.u; width: Math.round(parent.width); font.bold: true; text: work.app.git.branch || "No branch" }
                WorkText { u: work.u; width: Math.round(parent.width); text: (work.app.git.upstream ? work.app.git.ahead + " ahead · " + work.app.git.behind + " behind" : "No upstream") + "\n" + (work.app.git.dirty ? "Uncommitted changes" : "Working tree clean") }
                Row {
                    spacing: Math.round(18 * work.u)
                    Btn { u: work.u; text: "Pull"; enabled: !!work.app.git.upstream && work.progress.done; onClicked: { work.progress = {text:"Pulling…",done:false}; work.app.send(24,{action:"pull"}) } }
                    Btn { u: work.u; text: "Commit"; enabled: !!work.app.git.dirty && work.progress.done; onClicked: { message.text = ""; work.confirmAction = "commit" } }
                    Btn { u: work.u; text: "Commit & push"; enabled: !!work.app.git.dirty && work.progress.done; onClicked: { message.text = ""; work.confirmAction = "commit_push" } }
                }
                WorkText { u: work.u; width: Math.round(parent.width); text: work.progress.text || ""; visible: text !== "" }
                Repeater {
                    model: work.app.git.files || []
                    WorkText { required property var modelData; u: work.u; width: Math.round(parent.width); font.family: Theme.mono; font.bold: true; textFormat: Text.RichText; text: "<font color='" + (modelData.status === "D" ? Theme.red : modelData.status === "A" || modelData.status === "??" ? Theme.green : Theme.amber) + "'>" + Theme.html(modelData.status || "") + "</font> " + Theme.html(modelData.path) + Theme.counts(modelData.insertions, modelData.deletions) }
                }
            }
        }
    }
    ScrollMark { id: scroll; target: body; u: work.u }
    Row {
        id: footer; anchors.bottom: parent.bottom; anchors.left: parent.left; anchors.margins: Math.round(25 * work.u)
        spacing: Math.round(22 * work.u)
        Pager { app: work.app; target: body }
        Btn { u: work.u; text: "Previous"; visible: work.tab === "diff" || (work.tab === "files" && work.file !== null); enabled: work.tab === "diff" ? work.diff.page > 0 : !!work.file && work.file.page > 0; onClicked: work.tab === "diff" ? work.app.send(25,{page:work.diff.page-1}) : work.read(work.file.path,work.file.page-1) }
        WorkText { u: work.u; anchors.verticalCenter: parent.verticalCenter; visible: work.tab === "diff" || (work.tab === "files" && work.file !== null); text: work.tab === "diff" ? "Page " + (work.diff.page + 1) : work.file ? (work.file.page + 1) + " / " + work.file.pages : "" }
        Btn { u: work.u; text: "Next"; visible: work.tab === "diff" || (work.tab === "files" && work.file !== null); enabled: work.tab === "diff" ? work.diff.more : !!work.file && work.file.page + 1 < work.file.pages; onClicked: work.tab === "diff" ? work.app.send(25,{page:work.diff.page+1}) : work.read(work.file.path,work.file.page+1) }
    }
    Rectangle {
        anchors.fill: parent; visible: work.confirmAction !== ""; color: Theme.paper
        MouseArea { anchors.fill: parent }
        Column {
            x: Math.round(60 * work.u); width: Math.round(parent.width - 120 * work.u); anchors.verticalCenter: parent.verticalCenter; spacing: Math.round(35 * work.u)
            WorkText { u: work.u; width: Math.round(parent.width); font.bold: true; text: work.confirmAction === "commit_push" ? "Commit & push?" : "Commit changes?" }
            WorkText { u: work.u; width: Math.round(parent.width); text: (work.app.git.files || []).length + " changed files. Leave the message empty for T3 to write it." }
            Rectangle {
                width: Math.round(parent.width); height: Math.round(230 * work.u); color: Theme.paper; border.color: Theme.ink; border.width: Math.round(Theme.line)
                TextEdit {
                    id: message; anchors.fill: parent; anchors.margins: Math.round(20 * work.u); wrapMode: TextEdit.Wrap
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type34 * work.u); color: Theme.ink; selectByMouse: true
                }
            }
            Row {
                spacing: Math.round(25 * work.u)
                Btn { u: work.u; text: "Cancel"; onClicked: work.confirmAction = "" }
                Btn { u: work.u; text: "Confirm"; strong: true; onClicked: { work.progress = {text:"Starting…",done:false}; work.app.send(24,{action:work.confirmAction,message:message.text}); work.confirmAction = "" } }
            }
        }
    }
}
