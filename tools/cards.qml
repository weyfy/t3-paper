import QtQuick
import "../ui"

// Test page: approval and question cards with sample data, without T3 (tools/README: run with qml6).
Rectangle {
    id: root
    width: 810; height: 1080
    color: "white"
    QtObject {
        id: app
        property real u: 0.5
        property string netState: "ok"
        function notice(t, e) { console.log("notice:", t) }
        function send(type, obj) { console.log("send:", type, JSON.stringify(obj)) }
    }
    Column {
        x: 15; y: 15; width: parent.width - 30; spacing: 15
        PendingCard {
            app: app; width: parent.width
            req: ({ kind: "approval", requestId: "a1", title: "Run a command?", detail: "rm -rf ~/t3-paper/dist && ./build.sh",
                    options: [{ label: "Approve", value: "accept" }, { label: "Always allow this session", value: "acceptForSession" },
                              { label: "Decline", value: "decline" }, { label: "Cancel", value: "cancel" }] })
        }
        PendingCard {
            app: app; width: parent.width
            req: ({ kind: "question", requestId: "q1", title: "Question", dismissible: false, lastFailure: "network down",
                    questions: [{ id: "0", header: "Install", question: "Install T3 Paper on the tablet now?", multiSelect: false, allowCustom: true,
                                  options: [{ label: "Yes, install", description: "Copies the app and reloads AppLoad", value: "yes" },
                                            { label: "Not now", description: "", value: "no" }] }] })
        }
    }
}
