import QtQuick
Btn {
    id: tab
    property bool selected: false
    quiet: true
    border.width: Math.round(0)
    radius: Math.round(0)
    Rectangle { anchors.bottom: parent.bottom; width: Math.round(parent.width); height: Math.round(selected ? 2 : 0); color: Theme.ink }
}
