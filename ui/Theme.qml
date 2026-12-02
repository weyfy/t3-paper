pragma Singleton
import QtQuick
QtObject {
    readonly property color ink: "#000000"
    readonly property color paper: "#ffffff"
    readonly property color blue: "#2f5fa8"
    readonly property color amber: "#c98a12"
    readonly property color green: "#2f7a4a"
    readonly property color red: "#b23a32"
    readonly property color clay: "#c4643f"
    readonly property string sans: inter.name
    readonly property string mono: jetbrains.name
    readonly property string serif: source.name
    readonly property int type24: 24
    readonly property int type26: 26
    readonly property int type27: 27
    readonly property int type28: 28
    readonly property int type30: 30
    readonly property int type32: 32
    readonly property int type34: 34
    readonly property int type36: 36
    readonly property int type38: 38
    readonly property int type40: 40
    readonly property int type42: 42
    readonly property int type48: 48
    readonly property int type56: 56
    function html(value) { return String(value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;") }
    // The changed lines of a working tree; nothing for a clean tree or while the numbers are not read yet.
    function counts(plus, minus) { return !plus && !minus ? "" : " <b><font color='" + green + "'>+" + (plus || 0) + "</font> <font color='" + red + "'>−" + (minus || 0) + "</font></b>" }
    // AppLoad paints at 1620px; its 810px emulator downsamples by two.
    readonly property int line: 2
    readonly property int outline: 4
    readonly property int colourText: 26
    property FontLoader inter: FontLoader { source: "fonts/Inter-Regular.ttf" }
    property FontLoader interBold: FontLoader { source: "fonts/Inter-Bold.ttf" }
    property FontLoader jetbrains: FontLoader { source: "fonts/JetBrainsMono-Regular.ttf" }
    property FontLoader jetbrainsBold: FontLoader { source: "fonts/JetBrainsMono-Bold.ttf" }
    property FontLoader source: FontLoader { source: "fonts/SourceSerif4-Regular.ttf" }
    property FontLoader sourceBold: FontLoader { source: "fonts/SourceSerif4-Bold.ttf" }
}
