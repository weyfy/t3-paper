pragma Singleton
import QtQuick
import QtCore

// Screen settings kept on the tablet across starts (its own file, not xochitl's settings).
Settings {
    location: "file:///home/root/.config/t3paper/screen.ini"
    property bool keyHints: false // each button shows its keyboard key; off once they are learned
}
