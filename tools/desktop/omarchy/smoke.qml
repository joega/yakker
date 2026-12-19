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
        if (root.fixture) {
          for (const key of [Qt.Key_1, Qt.Key_2, Qt.Key_3, Qt.Key_B, Qt.Key_S]) {
            if (!panel.testLive.shortcut({key: key, modifiers: Qt.ControlModifier}))
              throw new Error("Missing live shortcut")
          }
          root.step = 20
          return
        }
        widget.testButton.pressed(Qt.RightButton)
        break
      case 20:
        if (radio.liveMarks.length !== 1 || radio.liveFeedback !== "Saved to Clips") return
        panel.testLive.shortcut({key: Qt.Key_J, modifiers: Qt.ControlModifier})
        panel.testLive.activate(66)
        panel.testLive.shortcut({key: Qt.Key_S, modifiers: Qt.ControlModifier | Qt.ShiftModifier})
        panel.testLive.activate(70)
        panel.testLive.testField.text = "123"
        panel.testLive.applyEdit()
        panel.testLive.activate(71)
        panel.testLive.testField.text = "Opening drive"
        panel.testLive.applyEdit()
        root.step = 22
        return
      case 22:
        if (radio.liveMarks[0]?.name !== "Opening drive" || !panel.testLive.selected.expiring) return
        panel.testLive.activate(72)
        panel.testLive.activate(73)
        if (!panel.testLibrary.nowEditing || panel.testLibrary.nowHistory !== "mark:5" ||
            panel.testLibrary.historyOptions.map(choice => choice.value).join(",") !== "0,300,600,900,-1,mark:5")
          throw new Error("Missing recording history")
        panel.testLibrary.nowSource++
        panel.testLibrary.startNow()
        if (panel.testLibrary.pending || !panel.testLibrary.localError)
          throw new Error("A stale recording draft was submitted")
        panel.testLibrary.nowSource = radio.clipSource
        panel.testLibrary.startNow()
        root.step = 23
        return
      case 23:
        if (panel.testLibrary.pending || panel.testLibrary.nowEditing) return
        panel.showPlayer()
        panel.testLive.activate(68)
        panel.testLive.shortcut({key: Qt.Key_I, modifiers: Qt.NoModifier})
        root.step = 24
        return
      case 24:
        if (!panel.testEditor.initialized || panel.testEditor.start !== 71) return
        panel.testEditor.readPlayhead("end")
        root.step = 25
        return
      case 25:
        if (!panel.testEditor.canUse || panel.testEditor.end !== 82 || panel.testEditor.start !== 71) return
        panel.closeClip()
        root.step = 21
        return
      case 21:
        if (radio.liveMarks.length) return
        widget.testButton.pressed(Qt.RightButton)
        root.step = 2
        return
      case 2:
        if (!panel.testPicker.popupOpen) return
        panel.testPicker.close()
        panel.openRecordings(false)
        break
      case 3:
        if (!panel.recordingsOpen || panel.testLibrary.tab !== "library") return
        if (root.fixture) {
          panel.testLibrary.librarySection = "clips"
          const row = panel.testLibrary.testClips.itemAt(0)
          if (!row || !row.testEdit.enabled) return
          row.testEdit.clicked()
          row.testName.text = "New title"
          row.testEdit.clicked()
        }
        break
      case 4:
        if (root.fixture && (panel.testLibrary.pending || panel.testLibrary.editingClipId ||
            radio.recordings.clips[0].title !== "New title")) return
        if (root.fixture) {
          radio.setBufferMinutes(5)
          if (!radio.paused || !radio.dvr || !radio.bufferExpired || radio.position !== 90)
            throw new Error("Changing replay discarded paused history")
        }
        panel.openSchedules()
        break
      case 5:
        if (panel.testLibrary.tab !== "schedules") return
        if (root.fixture) {
          if (radio.playbackState !== "retrying" || radio.bufferMinutes !== 5 ||
              radio.activeBufferMinutes !== 30 || !radio.error.includes("MP3")) return
          panel.playbackShortcut("r")
        }
        panel.openSettings()
        break
      case 6:
        if (!panel.settingsOpen) return
        if (root.fixture && (radio.playbackState !== "playing" || radio.error || radio.bufferExpired)) return
        panel.selectSettingsTab("storage")
        break
      case 7:
        if (!panel.settingsStorage) return
        panel.selectSettingsTab("alerts")
        break
      case 8:
        panel.selectSettingsTab("stations")
        break
      case 9:
        panel.closeSettings()
        panel.showPlayer()
        radio.commitVolume(37)
        break
      case 10:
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
      case 11:
        if (widget.opened) return
        if (root.fixture && (radio.controllerSerial < 11 || radio.volume !== 42 ||
            radio.favoriteIds.length || radio.recordingNotifications || !radio.recordingStartNotifications)) return
        console.log("WIDGET_SMOKE_PASS", radio.stations.length, "stations")
        Qt.quit()
        return
      }
      console.log("WIDGET_STEP", root.step++)
    }
  }
}
