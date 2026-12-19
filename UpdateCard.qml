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
      enabled: !root.betaBusy && root.updater.available && !root.updater.updating && !root.updater.checking && root.idle
      onClicked: root.updater.install()
    }
    UpdateButton {
      id: automaticButton
      hasCursor: root.virtualFocus && root.cursor === 46
      objectName: "automaticUpdates"
      text: "Stable checks: " + (root.updater.status.automatic ? "On" : "Off")
      tooltipText: "Checks GitHub once a day. Downloads and installation start only when you choose Update and restart."
      Accessible.name: "Daily stable update checks: " + (root.updater.status.automatic ? "On" : "Off")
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

  readonly property var beta: updater.betaInfo || null
  readonly property bool betaBusy: !!updater.betaBusy
  readonly property bool betaReady: !updater.backupBusy && !betaBusy && !updater.updating && !updater.checking
  readonly property bool betaIdle: idle && radio.ready === true && Number(radio.recordings.activeCount || 0) === 0
  readonly property bool offerImport: !!beta?.enabled && beta.canRollback
  readonly property var betaControls: [channelButton, betaCheck, betaInstall, betaImport, betaRollback, previewButton]
  property string confirmation: ""
  function refreshBeta() {
    if (visible && typeof updater.runBeta === "function") updater.runBeta("status")
  }
  onVisibleChanged: {
    confirmation = ""
    if (visible) Qt.callLater(refreshBeta)
  }
  Component.onCompleted: Qt.callLater(refreshBeta)
  onBetaChanged: confirmation = ""
  onBetaReadyChanged: if (!betaReady) confirmation = ""
  onBetaIdleChanged: if (!betaIdle) confirmation = ""
  Timer {
    interval: 15000
    running: !!root.confirmation
    onTriggered: root.confirmation = ""
  }
  function confirmBeta(action) {
    if (!betaReady || !betaIdle) return
    if (confirmation !== action) {
      confirmation = action
      return
    }
    confirmation = ""
    updater.runBeta(action, beta.version)
  }
  component BetaText: Text {
    width: parent.width
    textFormat: Text.PlainText
    wrapMode: Text.Wrap
    color: root.foreground
    font.family: "Adwaita Sans"
    font.pixelSize: Style.fontPx(1)
  }
  Column {
    width: parent.width
    visible: !!root.beta
    spacing: Style.space(6)
    BetaText {
      font.weight: Font.DemiBold
      text: "Yakker Desktop" + (root.beta?.installed ? " · " + root.beta.installed : "")
    }
    BetaText {
      visible: !!root.beta?.supported
      text: root.beta?.installed
        ? (root.beta.inBar ? "Desktop uses this bar slot when you close settings. Middle-click Yakker for widget settings and rollback. Existing schedules stay active."
          : "This separate Desktop install keeps its own bar placement.")
        : "Installing Desktop switches this bar slot. Middle-click for widget settings and rollback."
    }
    BetaText {
      visible: !!root.beta?.enabled
      text: root.beta?.preview
        ? "Preview · Daily checks include betas and release candidates. You confirm each installation."
        : "Stable · Daily checks exclude betas. Choose Use Preview to try 2.1. You confirm each installation."
    }
    BetaText {
      visible: !!text
      text: root.betaBusy ? ({"automatic":"Checking Desktop…", "check":"Checking Desktop…", "install":"Installing Desktop…", "rollback":"Restoring Desktop…", "import":"Copying listening settings…"})[root.updater.betaAction] || "Updating Desktop settings…"
        : root.beta?.message || ""
    }
    Flow {
      width: parent.width
      spacing: Style.space(6)
      visible: !!root.beta?.supported
      UpdateButton {
        id: channelButton
        hasCursor: root.virtualFocus && root.cursor === 60
        text: root.beta?.enabled ? "Disable checks" : "Enable checks"
        enabled: root.betaReady
        onClicked: root.updater.runBeta(root.beta.enabled ? "disable" : "enable")
      }
      UpdateButton {
        id: previewButton
        hasCursor: root.virtualFocus && root.cursor === 65
        visible: !!root.beta?.enabled
        text: root.beta?.preview ? "Use Stable" : "Use Preview"
        enabled: root.betaReady
        onClicked: root.updater.runBeta(root.beta.preview ? "stable" : "preview")
      }
      UpdateButton {
        id: betaCheck
        hasCursor: root.virtualFocus && root.cursor === 61
        visible: !!root.beta?.enabled
        text: "Check Desktop"
        enabled: root.betaReady
        onClicked: root.updater.runBeta("check")
      }
    }
    BetaText {
      visible: !!root.beta?.enabled && !!root.beta.version && root.beta.installed !== root.beta.version
      text: "Available · " + (root.beta?.version || "") + (root.beta?.installed ? " · Stop playback, finish recordings and close the Desktop window first." : "")
    }
    BetaText {
      visible: !root.betaIdle && !!(root.beta?.version || root.beta?.installed)
      text: root.hold || "Stop playback and finish recordings before making changes."
    }
    UpdateButton {
      id: betaInstall
      hasCursor: root.virtualFocus && root.cursor === 62
      visible: !!root.beta?.enabled && !!root.beta.version && root.beta.installed !== root.beta.version
      text: root.confirmation === "install" ? "Confirm install" : root.beta?.installed ? "Update Desktop" : "Install Desktop"
      enabled: root.betaReady && root.betaIdle
      onClicked: root.confirmBeta("install")
    }
    BetaText {
      visible: root.offerImport
      text: "Before opening Desktop, optionally copy bundled station favorites, volume, mute, rewind and alerts. Existing Desktop settings are kept."
    }
    UpdateButton {
      id: betaImport
      hasCursor: root.virtualFocus && root.cursor === 63
      visible: root.offerImport
      text: "Copy listening settings"
      enabled: root.betaReady && root.betaIdle
      onClicked: {
        const r = root.radio
        root.updater.runBeta("import", {station: r.stationId, volume: r.volume, muted: r.muted, buffer: r.bufferMinutes,
          favorites: r.favoriteIds, notifications: r.recordingNotifications, starts: r.recordingStartNotifications})
      }
    }
    BetaText {
      visible: !!root.beta?.canRollback
      text: root.beta?.inBar ? "Finish recordings and close the Desktop window. Rollback restores the 1.x widget and keeps both libraries."
        : "Remove the separate Desktop widget from the bar, finish recordings and close its window before rollback."
    }
    UpdateButton {
      id: betaRollback
      hasCursor: root.virtualFocus && root.cursor === 64
      visible: !!root.beta?.canRollback
      text: root.confirmation === "rollback" ? "Confirm rollback" : "Roll back Desktop"
      enabled: root.betaReady && root.betaIdle
      onClicked: root.confirmBeta("rollback")
    }
  }
}
