import QtQuick
import Quickshell
import "plugin" as Legacy

ShellRoot {
  id: root
  property int step: 0
  PanelWindow {
    implicitWidth: 360
    implicitHeight: 400
    Legacy.UpdateCard {
      id: card
      width: parent.width
      updater: ({ status: {state: "current", installed: "1.12.0", automatic: true, message: "Current"},
                  available: false, updating: false, checking: false })
      radio: QtObject {
        property bool ready: true
        property int volume: 41
        property bool muted: true
        property string stationId: "wzgc-fm"
        property var favoriteIds: ["wbz-fm", "custom-skip"]
        property int bufferMinutes: 0
        property bool recordingNotifications: false
        property bool recordingStartNotifications: true
        property bool wanted: true
        property string updateHold: ""
        property string backgroundRecording: "running"
        property var recordings: ({activeCount: 0})
      }
    }
  }
  Timer {
    interval: 100
    running: true
    repeat: true
    onTriggered: {
      const install = card.controls[3]
      switch (root.step) {
      case 0:
        if (install.enabled) throw Error("allowed install while playing")
        card.radio.recordings = {activeCount: 1}
        card.radio.wanted = false
        break
      case 1:
        if (install.enabled) throw Error("allowed install while recording")
        card.radio.recordings = {activeCount: 0}
        break
      case 2:
        if (!install.enabled) throw Error("cannot install when idle")
        install.clicked()
        if (!card.confirmDesktop || card.desktopBusy) throw Error("missing confirmation")
        install.clicked()
        break
      case 3:
        if (!card.desktopResult) return
        if (!card.desktopInstalled) throw Error(card.desktopResult)
        if (!card.controls[4].enabled) throw Error("import disabled")
        card.controls[4].clicked()
        break
      case 4:
        if (!card.importResult) return
        if (card.importResult.startsWith("Listening settings copied.")) console.log("HANDOFF_PASS")
        else console.error(card.importResult)
        Qt.quit()
        return
      }
      root.step++
    }
  }
}
