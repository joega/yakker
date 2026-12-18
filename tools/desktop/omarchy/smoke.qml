import QtQuick
import Quickshell
import qs.Commons
import qs.Commons as Commons
import "plugin" as Widget

ShellRoot {
  id: root
  property int step: 0
  readonly property bool fixture: Quickshell.env("YAKKER_WIDGET_FIXTURE") === "1"

  PanelWindow {
    anchors { top: true; right: true; left: true }
    implicitHeight: Style.bar.sizeHorizontal
    color: Commons.Color.background
    Widget.BarWidget {
      id: widget
      anchors.centerIn: parent
      height: Style.bar.sizeHorizontal
      settings: ({stationId: "stale", volume: 1, muted: true})
    }
  }

  Timer {
    interval: 250
    running: true
    repeat: true
    onTriggered: {
      const radio = widget.radio, panel = widget.testPanel
      if (!panel || !radio.ready || !radio.stations.length) return
      switch (root.step) {
      case 0:
        if (root.fixture && (!widget.recordingActive || radio.volume !== 42 ||
            radio.stationId !== "wbz-fm" || !radio.favoriteIds.includes("wbz-fm"))) return
        widget.testButton.pressed(Qt.LeftButton)
        break
      case 1:
        if (!widget.opened) return
        widget.testButton.pressed(Qt.RightButton)
        break
      case 2:
        if (!panel.testPicker.popupOpen) return
        panel.testPicker.close()
        panel.openRecordings(false)
        break
      case 3:
        if (!panel.recordingsOpen || panel.testLibrary.tab !== "library") return
        panel.openSchedules()
        break
      case 4:
        if (panel.testLibrary.tab !== "schedules") return
        panel.openSettings()
        break
      case 5:
        if (!panel.settingsOpen) return
        panel.selectSettingsTab("storage")
        break
      case 6:
        if (!panel.settingsStorage) return
        panel.selectSettingsTab("alerts")
        break
      case 7:
        panel.selectSettingsTab("stations")
        break
      case 8:
        panel.closeSettings()
        panel.showPlayer()
        radio.commitVolume(37)
        break
      case 9:
        if (radio.controllerSerial < 2 || radio.volume !== 37) return
        if (root.fixture) {
          widget.testButton.wheelMoved(120)
          widget.testButton.pressed(Qt.MiddleButton)
          radio.toggleFavorite("wbz-fm")
          radio.setRecordingNotifications(false)
          radio.setRecordingStartNotifications(true)
          panel.testDesktop.clicked()
        } else widget.close()
        break
      case 10:
        if (widget.opened) return
        if (root.fixture && (radio.controllerSerial < 8 || radio.volume !== 42 ||
            radio.favoriteIds.length || radio.recordingNotifications || !radio.recordingStartNotifications)) return
        console.log("WIDGET_SMOKE_PASS", radio.stations.length, "stations")
        Qt.quit()
        return
      }
      console.log("WIDGET_STEP", root.step++)
    }
  }
}
