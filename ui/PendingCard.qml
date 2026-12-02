import QtQuick
import QtQuick.Controls

// One open approval or question of the chat, answered here as in T3.
Rectangle {
    id: card
    property var app
    property var req // backend/view.go pending
    property var picks: ({}) // question id -> [values]
    property var custom: ({}) // question id -> text
    readonly property real u: app.u

    width: Math.round(parent ? parent.width : 0)
    height: Math.round(body.implicitHeight + 60 * u)
    radius: Math.round(14 * u); antialiasing: false
    border.width: Theme.outline
    border.color: Theme.ink

    function toggle(q, value) {
        const p = Object.assign({}, picks)
        const cur = p[q.id] || []
        if (q.multiSelect) p[q.id] = cur.indexOf(value) >= 0 ? cur.filter(v => v !== value) : cur.concat([value])
        else p[q.id] = cur[0] === value ? [] : [value]
        picks = p
    }
    function answer() {
        const out = {}
        for (const q of req.questions) {
            const text = (custom[q.id] || "").trim()
            const chosen = picks[q.id] || []
            if (text !== "") out[q.id] = text
            else if (chosen.length === 0) { app.notice("Answer every question first.", true); return }
            else if (q.multiSelect) out[q.id] = req.dismissible ? chosen.join(", ") : chosen
            else out[q.id] = chosen[0]
        }
        app.send(8, { requestId: req.requestId, answers: out })
    }

    Column {
        id: body
        x: Math.round(30 * card.u); y: Math.round(30 * card.u)
        width: Math.round(card.width - 60 * card.u)
        spacing: Math.round(24 * card.u)

        Text {

            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.

            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            width: Math.round(parent.width); wrapMode: Text.Wrap
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * card.u); font.bold: true
            text: card.req.title
            color: Theme.amber
        }
        Text {
            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            visible: card.req.kind === "approval" && !!card.req.detail
            width: Math.round(parent.width); wrapMode: Text.WrapAnywhere
            textFormat: Text.PlainText
            font.family: Theme.mono; font.pixelSize: Math.round(Theme.type30 * card.u)
            text: card.req.detail || ""
        }
        Flow {
            visible: card.req.kind === "approval"
            width: Math.round(parent.width)
            spacing: Math.round(20 * card.u)
            Repeater {
                model: card.req.kind === "approval" ? card.req.options : []
                Btn {
                    required property var modelData
                    required property int index
                    u: card.u
                    text: modelData.label
                    keys: index < 9 ? "Ctrl+" + (index + 1) : ""
                    strong: modelData.value === "accept"
                    onClicked: card.app.send(7, { requestId: card.req.requestId, decision: modelData.value })
                }
            }
        }

        Repeater {
            model: card.req.kind === "question" ? card.req.questions : []
            Column {
                id: qcol
                required property var modelData
                width: Math.round(body.width)
                spacing: Math.round(18 * card.u)
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    width: Math.round(parent.width); wrapMode: Text.Wrap
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * card.u); font.bold: true
                    color: Theme.ink
                    text: qcol.modelData.header.toUpperCase() + (qcol.modelData.multiSelect ? "  ·  pick any" : "")
                }
                Text {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    width: Math.round(parent.width); wrapMode: Text.Wrap
                    textFormat: Text.PlainText
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type36 * card.u)
                    text: qcol.modelData.question
                }
                Repeater {
                    model: qcol.modelData.options
                    Rectangle {
                        id: opt
                        required property var modelData
                        readonly property bool on: (card.picks[qcol.modelData.id] || []).indexOf(modelData.value) >= 0
                        width: Math.round(qcol.width)
                        height: Math.round(optText.implicitHeight + 40 * card.u)
                        radius: Math.round(10 * card.u); antialiasing: false
                        border.width: Theme.outline
                        color: on ? Theme.ink : Theme.paper
                        Text {
                            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                            id: optText
                            x: Math.round(30 * card.u); width: Math.round(parent.width - 60 * card.u)
                            anchors.verticalCenter: parent.verticalCenter
                            wrapMode: Text.Wrap
                            textFormat: Text.PlainText
                            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type34 * card.u)
                            color: opt.on ? Theme.paper : Theme.ink
                            text: (opt.on ? "• " : "") + opt.modelData.label + (opt.modelData.description ? "\n" + opt.modelData.description : "")
                        }
                        MouseArea { anchors.fill: parent; onClicked: card.toggle(qcol.modelData, opt.modelData.value) }
                    }
                }
                TextArea {
                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                    renderType: TextEdit.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    visible: qcol.modelData.allowCustom
                    width: Math.round(parent.width)
                    wrapMode: TextEdit.Wrap
                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type34 * card.u)
                    // As roomy as an option above it, so a finger finds it and the text does not touch the frame.
                    leftPadding: Math.round(30 * card.u); rightPadding: Math.round(30 * card.u)
                    topPadding: Math.round(20 * card.u); bottomPadding: Math.round(20 * card.u)
                    // Controls' built-in placeholder uses antialiasing; draw a native glyph layer instead.
                    Text {
                        visible: parent.text.length === 0
                        x: Math.round(parent.leftPadding); y: Math.round(parent.topPadding)
                        width: Math.round(parent.width - parent.leftPadding - parent.rightPadding)
                        text: "Or type your own answer"
                        font.family: Theme.sans; font.pixelSize: parent.font.pixelSize; font.italic: true
                        color: Theme.ink
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                    }
                    background: Rectangle { border.width: Theme.outline; border.color: Theme.ink; radius: Math.round(8 * card.u); antialiasing: false }
                    onTextChanged: { const c = Object.assign({}, card.custom); c[qcol.modelData.id] = text; card.custom = c }
                }
            }
        }
        Btn {
            visible: card.req.kind === "question"
            u: card.u
            strong: true
            text: "Send answer"
            keys: "Ctrl+Return"
            hint: "Ctrl+Enter"
            onClicked: card.answer()
        }
        Text {
            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
            visible: !!card.req.lastFailure
            width: Math.round(parent.width); wrapMode: Text.Wrap
            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * card.u); font.italic: true
            text: "Last answer failed: " + (card.req.lastFailure || "")
        }
    }
}
