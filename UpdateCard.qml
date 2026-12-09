import QtQuick
import qs.Commons
import qs.Commons as Commons
import "." as Radio

Column {
  id: root
  required property var radio
  property var updater: Radio.UpdateService
  property var ensureVisible: function(item) {}
  property color foreground: Commons.Color.foreground
  property int cursor: -1
  property bool virtualFocus: false
  readonly property var controls: [checkButton, installButton, automaticButton]
  readonly property alias installControl: installButton
  readonly property string hold: radio.wanted ? "Stop listening before updating."
    : radio.backgroundRecording !== "running" && Number(radio.recordings.activeCount || 0) > 0 ? "Finish active recordings before updating."
    : String(radio.updateHold || "")
  readonly property bool idle: !hold
  readonly property bool supported: ["development", "unsupported"].indexOf(root.updater.status.state) < 0
  spacing: Style.space(6)

  component UpdateButton: Radio.FocusButton {
    fontSize: Style.fontPx(1)
    horizontalPadding: Style.space(8)
    verticalPadding: Style.space(4)
    foreground: root.foreground
    focusable: true
    opacity: enabled ? 1 : 0.45
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
  }
  Row {
    width: parent.width
    spacing: Style.space(8)
    Text {
      width: Math.max(0,parent.width-version.implicitWidth-parent.spacing)
      text: "App updates"
      textFormat: Text.PlainText
      color: root.foreground
      font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1.083); font.weight: Font.DemiBold
    }
    Text {
      id: version
      text: root.updater.status.installed || ""
      textFormat: Text.PlainText
      color: Qt.alpha(root.foreground,0.65)
      font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
    }
  }
  Text {
    width: parent.width
    text: root.updater.checking ? "Checking for updates…"
      : root.updater.status.state === "available" ? "Version " + root.updater.status.available + " available"
      : root.updater.status.message
    textFormat: Text.PlainText
    wrapMode: Text.Wrap
    color: root.updater.available ? Commons.Color.accent : Qt.alpha(root.foreground,0.8)
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
  Flow {
    width: parent.width
    spacing: Style.space(6)
    UpdateButton {
      id: checkButton
      hasCursor: root.virtualFocus && root.cursor === 44
      objectName: "checkUpdates"
      text: root.updater.checking ? "Checking…" : "Check now"
      Accessible.name: "Check for updates"
      enabled: root.supported && !root.updater.checking && !root.updater.updating
      onClicked: root.updater.check()
    }
    UpdateButton {
      id: installButton
      hasCursor: root.virtualFocus && root.cursor === 45
      objectName: "installUpdate"
      visible: root.updater.available || root.updater.updating
      text: root.updater.updating ? "Updating…" : "Update and restart"
      tooltipText: root.radio.backgroundRecording === "running" ? "Restarts the Omarchy shell. Background captures keep running through compatible updates." : "Restarts the Omarchy shell. Schedules and saved recordings are kept."
      Accessible.name: "Update and restart"
      enabled: root.updater.available && !root.updater.updating && !root.updater.checking && root.idle
      onClicked: root.updater.install()
    }
    UpdateButton {
      id: automaticButton
      hasCursor: root.virtualFocus && root.cursor === 46
      objectName: "automaticUpdates"
      text: "Daily checks: " + (root.updater.status.automatic ? "On" : "Off")
      tooltipText: "Checks GitHub once a day. Downloads and installation start only when you choose Update and restart."
      Accessible.name: "Daily update checks: " + (root.updater.status.automatic ? "On" : "Off")
      enabled: root.supported && !root.updater.updating && !root.updater.checking
      onClicked: root.updater.automatic(!root.updater.status.automatic)
    }
  }
  Text {
    width: parent.width
    visible: root.updater.available && !root.idle
    text: root.hold
    textFormat: Text.PlainText; wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground,0.7)
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
}
