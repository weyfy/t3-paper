import QtQuick

// Where you are in a list: a thin track at the right edge with a black block for the part on screen.
// It is also a scroll bar: drag the block, or tap or drag anywhere on the track and the list goes there.
// The touch strip is wider than the drawn bar so a finger finds it. No animation, so e-ink redraws only
// when the list moves. Hidden when everything fits.
Item {
    id: s
    property var target // a ListView or Flickable
    property real u: 1
    readonly property bool dragging: area.pressed // the page's `moving`: fast e-ink while the bar is dragged
    anchors.top: target.top; anchors.bottom: target.bottom; anchors.right: target.right
    width: Math.round(56 * u)
    visible: target.visibleArea.heightRatio < 0.999

    readonly property real barX: width - 6 * u - 18 * u
    Rectangle { x: Math.round(s.barX + 9 * s.u); width: Math.round(1); height: Math.round(parent.height); color: Theme.ink }
    Rectangle {
        id: thumb
        x: Math.round(s.barX); width: Math.round(18 * s.u); radius: Math.round(width / 2); antialiasing: false; color: Theme.ink
        y: Math.round(Math.max(0, Math.min(s.height - height, s.target.visibleArea.yPosition * s.height)))
        height: Math.round(Math.max(60 * s.u, s.target.visibleArea.heightRatio * s.height))
    }

    MouseArea {
        id: area
        anchors.fill: parent
        preventStealing: true // the list must not take the drag as its own flick
        property real grab: 0 // where on the block the finger holds it
        // Block top at y: Math.round(the list's position follows in proportion.)
        function go(y) {
            const t = s.target
            const free = s.height - thumb.height
            const f = free > 0 ? Math.max(0, Math.min(1, y / free)) : 0
            const top = t.originY - t.topMargin
            const bottom = Math.max(top, t.originY + t.contentHeight + t.bottomMargin - t.height)
            t.cancelFlick()
            t.contentY = top + f * (bottom - top)
        }
        onPressed: (m) => {
            // On the block: hold it where it was touched. On the track: the block centres on the finger.
            grab = (m.y >= thumb.y && m.y <= thumb.y + thumb.height) ? m.y - thumb.y : thumb.height / 2
            go(m.y - grab)
        }
        onPositionChanged: (m) => { if (pressed) go(m.y - grab) }
    }
}
