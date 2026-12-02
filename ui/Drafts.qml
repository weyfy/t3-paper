pragma Singleton
import QtQuick
import QtCore

// Unsent text per chat (ChatPage.qml), kept on the tablet across starts: {chatId: text} as JSON.
// Chat ids are unique across T3 servers, so the apps on one tablet can share the file.
Settings {
    location: "file:///home/root/.config/t3paper/drafts.ini"
    property string json: "{}"
}
