import QtQuick

// Page up / page down for a list: one jump per tap, so the e-ink screen redraws once, not while scrolling.
Row {
    id: p
    property var app
    property var target
    spacing: Math.round(20 * app.u)

    function jump(dir) {
        const t = p.target
        const top = t.originY - t.topMargin
        const bottom = Math.max(top, t.originY + t.contentHeight + t.bottomMargin - t.height)
        t.contentY = Math.max(top, Math.min(bottom, t.contentY + dir * t.height * 0.85))
    }

    Btn { u: p.app.u; text: "▲"; keys: "Alt+Up"; hint: "Alt+↑"; enabled: !p.target.atYBeginning; onClicked: p.jump(-1) }
    Btn { u: p.app.u; text: "▼"; keys: "Alt+Down"; hint: "Alt+↓"; enabled: !p.target.atYEnd; onClicked: p.jump(1) }
}
