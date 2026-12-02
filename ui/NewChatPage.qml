import QtQuick
import QtQuick.Controls

// A new chat: pick the project, the model and its reasoning level, write the first message.
// The model starts as the project's own in T3; the list of models comes from T3's server config
// (backend/models.go). Without that list (older T3) the chat takes the project's model.
Item {
    id: page
    property var app
    readonly property bool moving: list.moving || mark.dragging // main.qml: fast e-ink while it moves
    property string projectId: ""
    readonly property real u: app.u
    property string picking: "" // "" = projects | model | effort
    property string instance: ""
    property string slug: ""
    property string effort: ""
    readonly property var chosen: {
        const ms = app.models || []
        for (let i = 0; i < ms.length; i++)
            if (ms[i].instance === instance && ms[i].slug === slug) return ms[i]
        return null
    }
    readonly property var efforts: chosen ? chosen.efforts : []
    readonly property string effortLabel: {
        for (let i = 0; i < efforts.length; i++) if (efforts[i].id === effort) return efforts[i].label
        return effort
    }
    readonly property var rows: picking === "model"
        ? (app.models || []).map(m => ({ title: m.name, sub: m.provider, mark: m.mark, on: m.instance === instance && m.slug === slug }))
        : picking === "effort"
        ? efforts.map(e => ({ title: e.label, sub: "", on: e.id === effort }))
        : (app.projects || []).map(p => ({ title: p.title, sub: "", on: p.id === projectId }))

    function clear() { first.text = ""; projectId = ""; picking = ""; instance = ""; slug = ""; effort = "" }
    function pick(i) {
        if (picking === "model") {
            const m = app.models[i]
            instance = m.instance; slug = m.slug
            if (!m.efforts.some(e => e.id === effort)) effort = m.defaultEffort
            picking = ""
        } else if (picking === "effort") {
            effort = efforts[i].id
            picking = ""
        } else {
            const p = app.projects[i]
            projectId = p.id; instance = p.instance; slug = p.slug; effort = p.effort
            if (chosen && effort === "") effort = chosen.defaultEffort
        }
    }

    Header {
        id: header
        app: page.app
        backText: page.picking === "" ? "‹ Chats" : "‹ Projects"
        onBack: page.picking === "" ? page.app.showChats(false) : page.picking = ""
        title: page.picking === "model" ? "Model" : page.picking === "effort" ? "Reasoning" : "New chat"
        subtitle: page.picking === "model" ? "For this chat only" : page.picking === "effort" ? (page.chosen ? page.chosen.name : "")
            : "Pick a project, then write"
    }

    ListView {
        id: list
        anchors.top: header.bottom
        anchors.bottom: modelBar.top
        width: Math.round(parent.width)
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        model: page.rows
        onModelChanged: if (page.picking !== "") positionViewAtIndex(Math.max(0, page.rows.findIndex(r => r.on)), ListView.Center)
        delegate: Rectangle {
            required property var modelData
            required property int index
            readonly property bool on: modelData.on
            width: Math.round(list.width)
            height: Math.round((modelData.sub ? 150 : 130) * page.u)
            color: Theme.paper
            ModelMark { visible: page.picking === "model"; x: Math.round(18); height: Math.round(26); anchors.verticalCenter: parent.verticalCenter; provider: modelData.mark || "" }
            Column {
                x: Math.round(page.picking === "model" ? 60 : Math.round(40 * page.u))
                width: Math.round(parent.width - 80 * page.u)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(6 * page.u)
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    width: Math.round(parent.width); elide: Text.ElideRight
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * page.u); font.bold: parent.parent.on
                    color: Theme.ink
                    text: (parent.parent.on ? "• " : "") + modelData.title
                }
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    visible: modelData.sub !== ""
                    width: Math.round(parent.width); elide: Text.ElideRight
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * page.u)
                    color: Theme.ink
                    text: modelData.sub
                }
            }
            Rectangle { anchors.bottom: parent.bottom; width: Math.round(parent.width); height: Math.round(1); color: Theme.ink }
            MouseArea { anchors.fill: parent; onClicked: page.pick(index) }
        }
        Text {
            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            visible: list.count === 0
            anchors.centerIn: parent
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * page.u)
            color: Theme.ink
            text: page.picking === "" ? "Loading projects…" : "Loading models…"
        }
    }
    ScrollMark { id: mark; target: list; u: page.u }

    // The chat's model and reasoning level; shown once a project is picked and T3 lists its models.
    Item {
        id: modelBar
        readonly property bool shown: page.projectId !== "" && page.picking === "" && (page.app.models || []).length > 0
        anchors.bottom: box.top
        width: Math.round(parent.width)
        height: Math.round(shown ? 130 * page.u : 0)
        visible: shown
        Rectangle { width: Math.round(parent.width); height: Math.round(Math.max(1, Math.round(4 * page.u))); color: Theme.ink }
        Row {
            anchors.left: parent.left; anchors.leftMargin: Math.round(30 * page.u)
            anchors.right: parent.right; anchors.rightMargin: Math.round(30 * page.u)
            anchors.verticalCenter: parent.verticalCenter
            spacing: Math.round(24 * page.u)
            Btn {
                id: modelBtn
                u: page.u
                width: Math.round(parent.width - (effortBtn.visible ? effortBtn.width + parent.spacing : 0))
                text: "Model: " + (page.chosen ? page.chosen.name : (page.slug || "project's own"))
                onClicked: page.picking = "model"
            }
            Btn {
                id: effortBtn
                u: page.u
                visible: page.efforts.length > 0
                width: Math.round(Math.min(implicitWidth, 560 * page.u))
                text: "Reasoning: " + page.effortLabel
                onClicked: page.picking = "effort"
            }
        }
    }

    Rectangle {
        id: box
        anchors.bottom: parent.bottom
        anchors.bottomMargin: Math.round(Qt.inputMethod.visible ? Qt.inputMethod.keyboardRectangle.height : 0)
        width: Math.round(parent.width)
        height: Math.round(520 * page.u)
        Rectangle { width: Math.round(parent.width); height: Math.round(Math.max(1, Math.round(4 * page.u))); color: Theme.ink }
        ScrollView {
            anchors.left: parent.left; anchors.leftMargin: Math.round(30 * page.u)
            anchors.right: parent.right; anchors.rightMargin: Math.round(30 * page.u)
            anchors.top: parent.top; anchors.topMargin: Math.round(30 * page.u)
            anchors.bottom: start.top; anchors.bottomMargin: Math.round(24 * page.u)
            TextArea {
                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                renderType: TextEdit.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                id: first
                wrapMode: TextEdit.Wrap
                textFormat: TextEdit.PlainText
                // The same type and frame as the chat's writing box.
                font.family: Theme.serif; font.pixelSize: Math.round(Theme.type42 * page.u)
                // Controls' built-in placeholder uses antialiasing; draw a native glyph layer instead.
                    Text {
                        visible: parent.text.length === 0
                        x: Math.round(parent.leftPadding); y: Math.round(parent.topPadding)
                        width: Math.round(parent.width - parent.leftPadding - parent.rightPadding)
                        text: "What should T3 do?"
                        font.family: Theme.serif; font.pixelSize: parent.font.pixelSize
                        color: Theme.ink
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    }
                color: Theme.ink; placeholderTextColor: Theme.ink; selectionColor: Theme.ink; selectedTextColor: Theme.paper
                // Enter sends, Shift+Enter starts a new line, as in T3 on a computer.
                Keys.onPressed: (event) => {
                    if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && !(event.modifiers & Qt.ShiftModifier)) {
                        event.accepted = true
                        if (start.enabled) start.clicked()
                    }
                }
                background: Rectangle { border.width: Theme.outline; border.color: Theme.ink; radius: Math.round(28 * page.u); antialiasing: false }
                leftPadding: Math.round(30 * page.u); rightPadding: Math.round(30 * page.u); topPadding: Math.round(22 * page.u); bottomPadding: Math.round(22 * page.u)
            }
        }
        Btn {
            id: start
            u: page.u
            strong: true
            text: "Start chat"
            keys: "Ctrl+Return"
            hint: "Ctrl+Enter"
            enabled: page.projectId !== "" && first.text.trim() !== ""
            anchors.right: parent.right; anchors.rightMargin: Math.round(30 * page.u)
            anchors.bottom: parent.bottom; anchors.bottomMargin: Math.round(30 * page.u)
            onClicked: {
                const msg = { projectId: page.projectId, text: first.text }
                if (page.chosen) { msg.instance = page.instance; msg.slug = page.slug; msg.effort = page.effort }
                page.app.send(10, msg)
                page.app.notice("Starting the chat…", false)
            }
        }
    }
}
