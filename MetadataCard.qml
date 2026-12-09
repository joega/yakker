import QtQuick
import QtQuick.Dialogs
import qs.Commons
import qs.Commons as Commons
import "." as Radio

Column {
  id: root
  required property var radio
  property color foreground: Commons.Color.foreground
  property var ensureVisible: function(item) {}
  property var pathFromUrl: function(url) { return "" }
  required property var presentPicker
  readonly property var metadata: (radio.recordings || {}).metadata || ({backups:[],keep:8})
  readonly property var preview: metadata.preview || null
  property bool expanded: false
  property int serial: 0
  readonly property bool busy: serial !== 0
  property string error: ""
  property string shownPreviewToken: ""
  readonly property bool canRestore: radio.ready && !radio.wanted && Number((radio.recordings || {}).activeCount || 0) === 0
  spacing: Style.space(8)

  function command(action, values) {
    if (busy) return
    error = ""
    serial = radio.metadataCommand(action, values || {})
    if (!serial) error = "Recording manager is unavailable. Reopen Yakker and try again."
    else timeout.restart()
  }
  function importFile(url) {
    const path = pathFromUrl(url)
    if (!path) { error = "Choose a local metadata file."; return }
    expanded = true
    command("metadataPreview", {path:path})
  }
  function exportFile(url) {
    const path = pathFromUrl(url)
    if (!path) { error = "Choose a new local metadata filename."; return }
    command("metadataExport", {path:path})
  }
  onPreviewChanged: {
    const token = preview ? String(preview.token || "") : ""
    if (token !== shownPreviewToken) {
      if (preview) Qt.callLater(function() { root.ensureVisible(restoreButton) })
      else if (shownPreviewToken && expanded && visible) Qt.callLater(function() { expandButton.forceActiveFocus() })
      shownPreviewToken = token
    }
  }
  Timer {
    id: timeout
    interval: 15000
    onTriggered: { root.serial = 0; root.error = "The metadata request timed out. Reopen Yakker before retrying." }
  }
  Connections {
    target: root.radio
    function onRecordingMutationSerialChanged() {
      if (!root.serial || root.radio.recordingMutationSerial !== root.serial) return
      timeout.stop()
      root.serial = 0
      root.error = root.radio.recordingError || ""
      if (root.error) Qt.callLater(function() { root.ensureVisible(feedback) })
    }
    function onReadyChanged() {
      if (!root.radio.ready && root.busy) {
        timeout.stop(); root.serial = 0
        root.error = "Recording manager disconnected. Reopen Yakker before retrying."
      }
    }
  }
  component Hint: Text {
    width: parent.width
    textFormat: Text.PlainText
    wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground, 0.7)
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
  Hint { text: "Recording metadata"; color: root.foreground; font.pixelSize: Style.fontPx(1.25); font.weight: Font.DemiBold }
  Hint { text: ((root.metadata.backups || []).length) + " backups · keeps newest " + (root.metadata.keep || 8) + ". Audio files are not included." }
  Flow {
    width: parent.width
    spacing: Style.space(6)
    Action {
      id: backupButton
      text: "Back up now"
      enabled: root.radio.ready && root.metadata.writable === true && !root.busy
      onClicked: root.command("metadataBackup")
    }
    Action {
      id: exportButton
      text: "Export…"
      enabled: backupButton.enabled
      onClicked: root.presentPicker(exportDialog, exportButton)
    }
    Action {
      id: expandButton
      text: root.expanded ? "Hide backups" : "Restore…"
      enabled: root.radio.ready && !root.busy
      onClicked: { root.expanded = !root.expanded; if (root.expanded) Qt.callLater(function() { root.ensureVisible(importButton) }) }
    }
  }
  Hint {
    id: feedback
    visible: !!text
    text: root.error || root.metadata.error || root.metadata.message || ""
    color: root.error || root.metadata.error ? Commons.Color.urgent : Qt.alpha(root.foreground, 0.7)
  }
  Column {
    width: parent.width
    visible: root.expanded
    spacing: Style.space(8)
    Hint { text: "Restore schedules, library entries and listening positions. Stop listening and recording first. Restored schedules stay paused until you review them." }
    Hint { visible: !root.canRestore; text: "Stop listening and finish recordings before previewing a restore."; color: Commons.Color.urgent }
    Repeater {
      model: root.metadata.backups || []
      delegate: Column {
        required property var modelData
        width: parent.width
        spacing: Style.space(3)
        Hint { text: modelData.reason + " · " + new Date(modelData.createdAt).toLocaleString(Qt.locale(Commons.I18n.formatLocale), "MMM d yyyy, h:mm AP") }
        Action {
          text: "Preview backup"
          enabled: root.canRestore && !root.busy
          onClicked: root.command("metadataPreview", {backupId:modelData.id})
        }
      }
    }
    Action {
      id: importButton
      text: "Import metadata file…"
      enabled: root.canRestore && !root.busy
      onClicked: root.presentPicker(importDialog, importButton)
    }
    Column {
      width: parent.width
      visible: root.preview !== null
      spacing: Style.space(8)
      Hint { text: "Restore preview"; color: root.foreground; font.weight: Font.DemiBold }
      Hint { visible: root.preview !== null && root.preview.legacyIndex === true; text: "This older recording index has no backup checksum. Use a copy you trust." }
      Hint { text: root.preview ? root.preview.schedules + " schedules (paused) · " + root.preview.recordings + " library entries" : "" }
      Hint { text: root.preview ? root.preview.availableAudio + " audio files available · " + root.preview.unavailableAudio + " missing or unavailable" : "" }
      Hint { text: root.preview ? root.preview.retainedNewer + " newer library entries will be kept. Audio files will not be moved, deleted or recreated." : "" }
      Hint { text: "The current index will be preserved before replacement." }
      Hint { visible: root.preview !== null && root.preview.recoveringCorruptIndex === true; text: "This damaged index cannot identify newer audio. Files missing from the backup will stay on disk but will not appear in Library automatically." }
      Action {
        id: restoreButton
        text: "Confirm restore"
        color: Qt.alpha(Commons.Color.accent, 0.16)
        enabled: root.canRestore && !root.busy && root.preview !== null
        onClicked: root.command("metadataRestore", {token:root.preview.token})
      }
    }
  }
  FileDialog {
    id: importDialog
    title: "Choose Yakker metadata backup"
    fileMode: FileDialog.OpenFile
    nameFilters: ["Yakker metadata (*.json)"]
    onAccepted: root.importFile(selectedFile)
  }
  FileDialog {
    id: exportDialog
    title: "Export Yakker metadata (audio excluded)"
    fileMode: FileDialog.SaveFile
    defaultSuffix: "json"
    nameFilters: ["Yakker metadata (*.json)"]
    onAccepted: root.exportFile(selectedFile)
  }
}
