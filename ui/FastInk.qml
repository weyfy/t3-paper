import QtQuick

// Fast e-ink for one area of the screen (main.qml: the whole app).
// xochitl has the element built in (ScreenModeItem from xofm.libs.epaper): the screen redraws the
// rectangle it covers with the given waveform mode (Mono, Animation, Content). It is made at run time,
// so the app still loads where the module is missing, as in the AppLoad PC emulator.
Item {
    id: root
    property bool fast: false
    property string mode: "Mono"

    Component.onCompleted: {
        // xochitl's QML name is ScreenModeItem; EPScreenModeItem is its C++ base, tried second.
        for (const type of ["ScreenModeItem", "EPScreenModeItem"]) {
            try {
                const item = Qt.createQmlObject("import xofm.libs.epaper\n" + type + " { anchors.fill: parent; visible: parent.fast; mode: "
                                                + type + "." + mode + " }", root, "FastInk")
                console.info("FastInk: " + type + " on, mode " + mode + " = " + item.mode)
                return
            } catch (e) {
                console.warn("FastInk: " + type + ": " + e)
            }
        }
    }
}
