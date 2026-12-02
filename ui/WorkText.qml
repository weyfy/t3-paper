import QtQuick
Text {
    property real u: 1
    renderType: Text.NativeRendering
    antialiasing: false
    font.hintingPreference: Font.PreferFullHinting
    font.family: Theme.sans
    font.pixelSize: Math.round(Theme.type34 * u)
    color: Theme.ink
    textFormat: Text.PlainText
    wrapMode: Text.Wrap
}
