import QtQuick

// Plan usage, every account on its own: each limit window with the share left, a bar, when it resets and
// the pace (use ahead of or under the clock). Per provider first one line pooled over its accounts, as the
// browser's headline shows it. Data: backend/usage.go, refreshed every 5 minutes.
Item {
    id: page
    property var app
    readonly property bool moving: flick.moving || mark.dragging // main.qml: fast e-ink while it moves
    readonly property real u: app.u

    function paceText(pace) { return pace === "ahead" ? "ahead of pace" : pace === "under" ? "under pace" : pace === "on" ? "on pace" : "" }

    Header {
        id: header
        app: page.app
        backText: "‹ Chats"
        onBack: page.app.page = "chats"
        title: "Plan usage"
        subtitle: page.app.usage.reduce((n, g) => n + g.accounts.length, 0) + " accounts · shares left"
        Pager { app: page.app; target: flick }
    }

    Flickable {
        id: flick
        anchors.top: header.bottom; anchors.bottom: parent.bottom
        width: Math.round(parent.width)
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        contentHeight: col.implicitHeight + 80 * page.u

        Column {
            id: col
            x: Math.round(40 * page.u); y: Math.round(30 * page.u)
            width: Math.round(flick.width - 100 * page.u)
            spacing: Math.round(30 * page.u)

            Text {

                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.

                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                visible: page.app.usage.length === 0
                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type38 * page.u); color: Theme.ink
                text: "Not read from T3 yet."
            }

            Repeater {
                model: page.app.usage
                delegate: Column {
                    id: group
                    required property var modelData
                    // The bar has the provider's colour, as its mark has: clay for Claude, ink for the others.
                    readonly property color ink: modelData.provider === "claude" ? Theme.clay : Theme.ink
                    width: Math.round(col.width)
                    spacing: Math.round(20 * page.u)

                    Row {
                        spacing: Math.round(18 * page.u)
                        ModelMark { height: Math.round(50 * page.u); anchors.verticalCenter: parent.verticalCenter; provider: group.modelData.provider || "" }
                        Text {
                            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                            anchors.verticalCenter: parent.verticalCenter
                            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type48 * page.u); font.bold: true
                            text: group.modelData.name
                        }
                    }
                    Text {
                        // The pooled line says something only when there is more than one account.
                        // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                        visible: group.modelData.accounts.length > 1
                        width: Math.round(parent.width); wrapMode: Text.Wrap
                        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type32 * page.u); color: Theme.ink
                        text: "All " + group.modelData.accounts.length + " together: "
                              + group.modelData.windows.map(w => w.label + " " + w.left + "%").join(" · ") + " left"
                    }

                    Repeater {
                        model: group.modelData.accounts
                        delegate: Rectangle {
                            required property var modelData
                            width: Math.round(col.width)
                            height: Math.round(card.implicitHeight + 50 * page.u)
                            border.width: Math.round(Theme.line); border.color: Theme.ink; radius: Math.round(12 * page.u); antialiasing: false

                            Column {
                                id: card
                                x: Math.round(30 * page.u); y: Math.round(25 * page.u)
                                width: Math.round(parent.width - 60 * page.u)
                                spacing: Math.round(14 * page.u)
                                Text {
                                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                                    visible: modelData.name !== "" && modelData.name !== group.modelData.name // not the provider's name twice
                                    width: Math.round(parent.width); elide: Text.ElideRight
                                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type40 * page.u); font.bold: true
                                    text: modelData.name
                                }
                                Text {
                                    // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                                    renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                                    visible: modelData.plan !== ""
                                    font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * page.u); color: Theme.ink
                                    text: modelData.plan
                                }
                                Repeater {
                                    model: modelData.windows
                                    delegate: Row {
                                        required property var modelData
                                        spacing: Math.round(24 * page.u)
                                        Text {
                                            // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                                            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                                            width: Math.round(160 * page.u); horizontalAlignment: Text.AlignRight
                                            anchors.verticalCenter: parent.verticalCenter
                                            font.family: Theme.sans; font.pixelSize: Math.round(Theme.type56 * page.u); font.bold: true
                                            text: modelData.left + "%"
                                        }
                                        Rectangle { // the share left, as a bar
                                            anchors.verticalCenter: parent.verticalCenter
                                            width: Math.round(Math.max(300 * page.u, Math.min(card.width * 0.4, 800 * page.u))); height: Math.round(44 * page.u)
                                            border.width: Math.round(Theme.line); border.color: Theme.ink
                                            Rectangle { x: Math.round(6 * page.u); y: Math.round(6 * page.u); height: Math.round(parent.height - 12 * page.u); color: group.ink
                                                width: Math.round(Math.max(0, (parent.width - 12 * page.u) * modelData.left / 100))}
                                        }
                                        Column {
                                            anchors.verticalCenter: parent.verticalCenter
                                            Text { renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting; font.family: Theme.sans; font.pixelSize: Math.round(Theme.type34 * page.u); font.bold: true; text: modelData.label + " left" }
                                            Text {
                                                // Sharp on e-ink: hinted glyphs on whole pixels, no grey anti-aliased edges.
                                                renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
                                                font.family: Theme.sans; font.pixelSize: Math.round(Theme.type30 * page.u); color: Theme.ink
                                                text: [modelData.resets, page.paceText(modelData.pace)].filter(s => s).join(" · ")
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    ScrollMark { id: mark; target: flick; u: page.u }
}
