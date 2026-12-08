import QtQuick
import qs.Commons
import qs.Commons as Commons
import "." as Radio

Column {
  id: root
  property var updater: Radio.UpdateService
  property var ensureVisible: function(item) {}
  property color foreground: Commons.Color.foreground
  property bool confirmCleanup: false
  readonly property var summary: updater.backups
  spacing: Style.space(8)
  onVisibleChanged: { confirmCleanup = false; if (visible) updater.refreshBackups() }
  Component.onCompleted: if (visible) updater.refreshBackups()
  function sizeText(bytes) {
    const value = Math.max(0,Number(bytes) || 0)
    return value >= 1073741824 ? (value/1073741824).toFixed(1) + " GiB" : (value/1048576).toFixed(1) + " MiB"
  }
  Text {
    width: parent.width
    text: "Plugin backups"
    textFormat: Text.PlainText
    color: root.foreground
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1.25)
  }
  Text {
    width: parent.width
    text: root.updater.backupBusy ? "Checking backups…" : root.summary.available
      ? root.summary.count + (root.summary.count === 1 ? " backup · " : " backups · ") + root.sizeText(root.summary.bytes)
      : root.summary.message || "Backup storage is not available."
    textFormat: Text.PlainText; wrapMode: Text.Wrap
    color: root.foreground
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
  Text {
    width: parent.width
    text: "Keeps the latest two verified backups after a successful install or update. Recovery backups and local changes are preserved."
    textFormat: Text.PlainText; wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground,0.7)
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
  Text {
    width: parent.width
    visible: root.summary.available && (root.summary.protected > 0 || root.summary.preserved > 0)
    text: root.summary.protected + " needed for recovery · " + root.summary.preserved + " edited or unverified"
    textFormat: Text.PlainText; wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground,0.7)
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
  Text {
    width: parent.width
    visible: root.summary.available && root.summary.removable > 0
    text: root.summary.removable + " old backups · " + root.sizeText(root.summary.removableBytes) + " can be removed"
    textFormat: Text.PlainText; wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground,0.7)
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
  Flow {
    width: parent.width
    spacing: Style.space(8)
    Radio.FocusButton {
      objectName: "refreshBackups"
      text: "Refresh"
      fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
      foreground: root.foreground; focusable: true
      opacity: enabled ? 1 : 0.45
      enabled: !root.updater.backupBusy && !root.updater.updating
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      onClicked: { root.confirmCleanup = false; root.updater.refreshBackups() }
    }
    Radio.FocusButton {
      objectName: "cleanBackups"
      text: root.confirmCleanup ? "Confirm cleanup" : "Remove old backups"
      fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
      foreground: root.foreground; focusable: true
      opacity: enabled ? 1 : 0.45
      enabled: root.summary.available && root.summary.removable > 0 && !root.updater.backupBusy && !root.updater.updating
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      onClicked: {
        if (!root.confirmCleanup) { root.confirmCleanup = true; return }
        root.confirmCleanup = false
        root.updater.pruneBackups()
      }
    }
    Radio.FocusButton {
      visible: root.confirmCleanup
      text: "Cancel"
      fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
      foreground: root.foreground; focusable: true
      opacity: enabled ? 1 : 0.45
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      onClicked: root.confirmCleanup = false
    }
  }
  Text {
    width: parent.width
    visible: root.summary.available && (!!root.summary.message || root.summary.removed > 0)
    text: root.summary.message || "Removed " + root.summary.removed + " old backups · freed " + root.sizeText(root.summary.freedBytes)
    textFormat: Text.PlainText; wrapMode: Text.Wrap
    color: Qt.alpha(root.foreground,0.8)
    font.family: "Adwaita Sans"; font.pixelSize: Style.fontPx(1)
  }
}
