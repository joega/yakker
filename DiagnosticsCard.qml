import QtQuick
import QtQuick.Dialogs
import Quickshell.Io
import qs.Commons
import qs.Commons as Commons
import "." as Radio

Column {
  id: root
  required property var radio
  property var updater: Radio.UpdateService
  property color foreground: Commons.Color.foreground
  property var ensureVisible: function(item) {}
  property var pathFromUrl: function(url) { return "" }
  required property var presentPicker
  property bool pickerOpen: false
  property bool expanded: false
  property bool showingPreview: false
  property var result: null
  property var chosenSnapshot: null
  property string feedback: ""
  property bool failed: false
  property string reply: ""
  property string request: ""
  property bool saving: false
  property bool retryingBackground: false
  readonly property bool hasPreview: showingPreview && result !== null
  readonly property string executable: decodeURIComponent(Qt.resolvedUrl("yakker").toString().replace(/^file:\/\//, ""))
  spacing: Style.space(8)

  function focusCheck() {
    toggle.forceActiveFocus()
    ensureVisible(toggle)
  }

  Connections {
    target: root.radio
    function onBackgroundRecordingChanged() {
      if (root.retryingBackground && root.radio.backgroundRecording !== "changing") {
        root.retryingBackground = false
        if (root.expanded) root.refresh()
      }
    }
  }

  function readHealth() {
    const recordings = radio.recordings || {}
    const settings = recordings.settings || {}
    const metadata = recordings.metadata || {}
    const update = updater.status || {}
    let recorder = "unknown"
    if (radio.backgroundRecording === "unavailable") recorder = "unavailable"
    else if (metadata.writable === false) recorder = "index"
    else if (metadata.error) recorder = "backup"
    else if (recordings.error) recorder = recordings.available === true ? "issue" : "unavailable"
    else if (recordings.available === true) recorder = "ready"

    const playback = radio.playbackState === "error" && radio.playbackKind === "recording" ? "saved-error" : radio.playbackState
    const updateIsLatest = Number(updater.latestIssueAt || 0) > Number(radio.latestIssueAt || 0)
    return {controllerReady: radio.ready === true, playback: playback, recorder: recorder,
      folder: String(settings.folder || "").slice(0, 4097), usedBytes: Number(recordings.usedBytes) || 0,
      capBytes: Number(settings.storageCapBytes) || 0, reserveBytes: Number(settings.freeSpaceReserveBytes) || 0,
      update: updater.updating ? "restarting" : update.state || "idle",
      updateHeld: !!radio.updateHold || radio.wanted || radio.backgroundRecording !== "running" && Number(recordings.activeCount) > 0,
      recoveryNeeded: update.recoveryNeeded === true, recentFailure: updateIsLatest ? "update" : radio.latestIssue || "none"}
  }

  function run(savingReport, data) {
    if (worker.running) return
    feedback = ""
    failed = false
    saving = savingReport
    reply = ""
    request = JSON.stringify(data) + "\n"
    worker.command = [executable, "support", saving ? "--save" : "--preview"]
    worker.running = true
  }

  function refresh() {
    if (worker.running) return
    showingPreview = false
    result = null
    run(false, readHealth())
  }

  function saveFile(url) {
    const path = pathFromUrl(url)
    const snapshot = chosenSnapshot
    chosenSnapshot = null
    if (!snapshot || !path) {
      failed = true
      feedback = "Choose a new local report filename."
      return
    }
    run(true, {path: path, snapshot: snapshot})
  }

  onVisibleChanged: if (!visible) Qt.callLater(function() {
    // The picker briefly hides the surface without leaving Storage.
    if (!root.visible && !root.pickerOpen && !saveDialog.visible) {
      root.expanded = false
      root.showingPreview = false
    }
  })

  Process {
    id: worker
    stdinEnabled: true
    onStarted: {
      write(root.request)
      root.request = ""
      timeout.restart()
    }
    stdout: SplitParser {
      onRead: data => {
        if (root.reply.length + data.length > 16384) {
          root.reply = ""
          worker.running = false
          return
        }
        root.reply += data
      }
    }
    onExited: code => {
      timeout.stop()
      root.request = ""
      if (code === 0 && root.saving) {
        root.feedback = "Support report saved."
      } else if (code === 0) {
        try {
          const value = JSON.parse(root.reply)
          if (!Array.isArray(value.checks) || !value.snapshot || typeof value.report !== "string") throw new Error()
          root.result = value
        } catch (error) {
          root.failed = true
          root.feedback = "Could not read diagnostics. Try Refresh."
        }
      } else {
        root.failed = true
        root.feedback = root.saving ? "Could not save the report. Choose a writable folder and a new filename." : "Could not check app health. Try Refresh."
      }
      root.reply = ""
    }
  }
  Timer {
    id: timeout
    interval: 12000
    onTriggered: worker.running = false
  }

  component Hint: Text {
    width: parent.width
    textFormat: Text.PlainText
    wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground, 0.75)
    font.family: "Adwaita Sans"
    font.pixelSize: Style.fontPx(1)
  }
  component Action: Radio.FocusButton {
    foreground: root.foreground
    fontSize: Style.fontPx(1)
    horizontalPadding: Style.space(6)
    focusable: true
    opacity: enabled ? 1 : 0.45
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
  }

  Hint { text: "Diagnostics"; color: root.foreground; font.weight: Font.DemiBold; font.pixelSize: Style.fontPx(1.25) }
  Action {
    id: toggle
    text: root.expanded ? "Hide diagnostics" : "Check app health"
    onClicked: {
      root.expanded = !root.expanded
      if (root.expanded) root.refresh()
      else root.showingPreview = false
    }
  }

  Column {
    width: parent.width
    visible: root.expanded
    spacing: Style.space(8)
    Hint {
      visible: !root.hasPreview && (worker.running || !!root.feedback)
      text: worker.running ? (root.saving ? "Saving report…" : "Checking app health…") : root.feedback
      color: root.failed ? Commons.Color.urgent : Qt.alpha(root.foreground, 0.75)
    }
    Repeater {
      model: root.result && !root.hasPreview ? root.result.checks : []
      delegate: Column {
        required property var modelData
        width: parent.width
        spacing: Style.space(2)
        Hint { text: modelData.label + " · " + modelData.status; color: root.foreground }
        Hint { visible: !!text; text: modelData.action || "" }
        Action {
          text: root.retryingBackground ? "Retrying…" : "Retry background service"
          visible: modelData.label === "Background recording" && root.result
            && ["stopped", "failed", "missing", "unreachable"].indexOf(root.result.snapshot.background) >= 0
          enabled: root.radio.ready && root.radio.backgroundRecording === "unavailable" && !root.retryingBackground
          onClicked: {
            root.retryingBackground = true
            root.radio.changeBackgroundRecording("retry")
          }
        }
      }
    }
    Flow {
      width: parent.width
      spacing: Style.space(6)
      Action { text: "Refresh"; enabled: !worker.running; onClicked: root.refresh() }
      Action {
        id: previewButton
        text: root.showingPreview ? "Hide report" : "Preview report"
        enabled: !!root.result && !worker.running
        onClicked: {
          root.showingPreview = !root.showingPreview
          if (root.showingPreview) Qt.callLater(function() { root.ensureVisible(previewStart) })
        }
      }
    }
    Column {
      width: parent.width
      visible: root.hasPreview
      spacing: Style.space(8)
      Hint { text: "Support report preview"; color: root.foreground; font.weight: Font.DemiBold }
      Hint { text: "This report contains health statuses and suggested steps. It excludes logs, private paths, station details, and stream URLs." }
      TextEdit {
        width: parent.width
        text: root.result ? root.result.report : ""
        textFormat: TextEdit.PlainText
        readOnly: true
        selectByMouse: true
        wrapMode: TextEdit.Wrap
        color: root.foreground
        font.family: "Adwaita Sans"
        font.pixelSize: Style.fontPx(1)
        Accessible.name: "Support report text"
        // Reveal the first lines as well as the title when opening the preview.
        Item { id: previewStart; width: 1; height: Math.min(parent.height, Style.space(96)) }
      }
      Action {
        id: saveButton
        text: "Save report…"
        enabled: !worker.running
        onClicked: {
          root.chosenSnapshot = root.result.snapshot
          root.presentPicker(saveDialog, saveButton)
        }
      }
      Hint {
        visible: worker.running || !!root.feedback
        text: worker.running ? "Saving report…" : root.feedback
        color: root.failed ? Commons.Color.urgent : Qt.alpha(root.foreground, 0.75)
      }
    }
  }
  FileDialog {
    id: saveDialog
    title: "Save Yakker support report"
    fileMode: FileDialog.SaveFile
    defaultSuffix: "txt"
    nameFilters: ["Text reports (*.txt)"]
    options: FileDialog.DontConfirmOverwrite
    onAccepted: root.saveFile(selectedFile)
    onRejected: root.chosenSnapshot = null
  }
}
