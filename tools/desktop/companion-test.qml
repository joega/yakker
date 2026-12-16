import QtQuick
import Quickshell
import qs.Commons

// Only used by the isolated smoke test, on a private D-Bus session.
ShellRoot {
  id: root
  property int step: 0
  property var widget
  FloatingWindow {
    implicitWidth: 320
    implicitHeight: 44
    color: Color.background
    Item { id: host; anchors.centerIn: parent; width: 280; height: Style.bar.sizeHorizontal }
  }
  Timer {
    interval: 100
    running: true
    repeat: true
    onTriggered: {
      if (!root.widget) {
        const component = Qt.createComponent(Qt.resolvedUrl("companion/BarWidget.qml"))
        if (component.status !== Component.Ready) {
          console.error(component.errorString())
          Qt.quit()
          return
        }
        root.widget = component.createObject(host)
        return
      }
      const w = root.widget
      if (root.step === 4 && !w.player && w.recording) {
        console.log("HEADLESS_ACTIVE")
        root.step++
      } else if (root.step === 5 && !w.player && !w.recording) {
        console.log("HEADLESS_CLEAR")
        root.step++
      } else if (root.step === 6 && !w.player && w.recording) {
        console.log("LEASE_SEEN")
        root.step++
      } else if (root.step === 7 && !w.player && !w.recording) {
        console.log("LEASE_EXPIRED")
        Qt.quit()
      }
      if (!w.player) return
      if (root.step === 0 && w.playing && w.station === "Test stream" && w.recording) {
        console.log("CAPTURE_VISIBLE", w.title)
        w.press(Qt.LeftButton)
        root.step++
      } else if (root.step === 1 && !w.playing) {
        w.adjustVolume(120)
        root.step++
      } else if (root.step === 2 && Math.abs(w.player.volume - 0.55) < 0.001) {
        w.press(Qt.MiddleButton)
        w.press(Qt.LeftButton)
        root.step++
      } else if (root.step === 3 && w.playing) {
        console.log("COMPANION_PASS")
        root.step++
      }
    }
  }
}
