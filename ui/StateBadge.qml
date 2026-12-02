import QtQuick

// What a chat is doing, in the words of T3's web sidebar: "Working 4m", "Approval", "Input", "Failed".
// Small still status marks use the e-ink palette; needs-you has an amber fill.
Rectangle {
    id: s
    property var app
    property string chatState: "idle"
    property string working: "" // backend: how long the turn has run
    property string need: ""    // backend: Approval | Input
    readonly property string word: chatState === "running" ? "Working" + (working ? " " + working : "")
        : chatState === "needs-you" ? (need || "Needs you")
        : chatState === "error" ? "Failed" : chatState === "done" ? "Done" : ""

    visible: word !== ""
    width: Math.round(label.implicitWidth + 32 * app.u)
    height: Math.round(64 * app.u)
    radius: Math.round(28 * app.u); antialiasing: false
    border.width: Theme.outline
    border.color: statusInk
    readonly property color statusInk: chatState === "running" ? Theme.blue : chatState === "needs-you" ? Theme.amber : chatState === "done" ? Theme.green : Theme.red
    color: chatState === "needs-you" ? Theme.amber : Theme.paper
    Text {
        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
        id: label
        anchors.centerIn: parent
        font.family: Theme.sans; font.pixelSize: Math.max(Theme.colourText, Math.round(Theme.type30 * s.app.u)); font.bold: true
        color: s.chatState === "needs-you" ? Theme.paper : s.statusInk
        text: (s.chatState === "running" ? "● " : "") + s.word
    }
}
