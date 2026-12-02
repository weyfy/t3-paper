import QtQuick
Item {
    id: tile
    property real u: 1
    property string text
    property string symbol
    signal clicked
    width: Math.round(120*u); height: Math.round(132*u)
    Rectangle {
        anchors.horizontalCenter: parent.horizontalCenter
        width: Math.round(88*tile.u); height: Math.round(width)
        radius: Math.round(16*tile.u); antialiasing: false
        color: Theme.paper; border.color: Theme.ink; border.width: Theme.outline
        Text {
            anchors.centerIn: parent; text: tile.symbol
            font.family: Theme.mono; font.pixelSize: Math.round(Theme.type36*tile.u); font.bold: true
            renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
        }
    }
    Text {
        anchors.bottom: parent.bottom; anchors.horizontalCenter: parent.horizontalCenter; text: tile.text
        font.family: Theme.sans; font.pixelSize: Math.round(Theme.type26*tile.u)
        renderType: Text.NativeRendering; antialiasing: false; font.hintingPreference: Font.PreferFullHinting
    }
    MouseArea { anchors.fill: parent; onClicked: tile.clicked() }
}
