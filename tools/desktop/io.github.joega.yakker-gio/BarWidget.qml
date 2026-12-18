import QtQuick
import Qt.labs.folderlistmodel
import Quickshell.Io
import Quickshell
import Quickshell.Services.Mpris
import qs.Commons
import qs.Commons as Commons
import qs.Ui as Ui

Ui.BarWidget {
  id: root
  moduleName: "io.github.joega.yakker-gio"
  implicitWidth: button.implicitWidth
  implicitHeight: button.implicitHeight

  // Bind only to the Gio player. The original widget and other players
  // can stay active on the same session bus.
  readonly property var player: Mpris.players.values.find(p => p.dbusName === "org.mpris.MediaPlayer2.Yakker") || null
  readonly property var launcher: DesktopEntries.byId("io.github.joega.Yakker")
  readonly property bool playing: !!player && player.isPlaying
  readonly property bool recording: activeOwners > 0 || (!!player && Number(player.metadata["yakker:recordings"]) > 0)
  property int activeOwners: 0
  // Watch only private, non-sensitive leases. No polling process or timer
  // when idle. A crashed recorder cannot leave the bar lit indefinitely.
  Instantiator {
    model: FolderListModel {
      folder: "file://" + Quickshell.env("XDG_RUNTIME_DIR")
      showDirs: false
      nameFilters: ["yakker-active-*.lease"]
    }
    delegate: Item {
      id: owner
      required property string filePath
      property bool active: false
      onActiveChanged: root.activeOwners += active ? 1 : -1
      Component.onDestruction: active = false
      Timer { id: expiry; onTriggered: owner.active = false }
      FileView {
        path: owner.filePath
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoadFailed: owner.active = false
        onLoaded: {
          const remaining = Number(text()) - Date.now()
          owner.active = remaining > 0 && remaining <= 15000
          if (owner.active) {
            expiry.interval = Math.ceil(remaining)
            expiry.restart()
          }
        }
      }
    }
  }
  readonly property string station: player ? String(player.metadata["yakker:station"] || player.trackTitle || "Yakker") : "Yakker"
  readonly property string title: player ? String(player.trackTitle || "") : ""
  readonly property string glyph: recording ? "󰑋" : playing ? "󰐊" : title ? "󰏤" : "󰐹"

  Commons.Translations { id: strings; directory: Qt.resolvedUrl("i18n") }
  FontMetrics { id: metrics; font.family: button.fontFamily; font.pixelSize: button.fontSize }

  function press(mouseButton) {
    if (!player) {
      if (mouseButton === Qt.LeftButton && launcher) launcher.execute()
    } else if (mouseButton === Qt.LeftButton) {
      if (playing && player.canPause) player.pause()
      else if (!playing && player.canPlay) player.play()
    } else if (mouseButton === Qt.MiddleButton && player.canSeek) {
      player.seek(-30)
    } else if (mouseButton === Qt.RightButton && player.canGoNext) {
      player.next()
    }
  }

  function adjustVolume(delta) {
    if (player && player.volumeSupported && delta)
      player.volume = Math.min(1, Math.max(0, player.volume + (delta > 0 ? 0.05 : -0.05)))
  }

  Ui.WidgetButton {
    id: button
    anchors.fill: parent
    bar: root.bar
    text: root.vertical ? root.glyph : root.glyph + " " + metrics.elidedText(root.station, Text.ElideRight, Style.space(145))
    active: root.recording
    foreground: root.playing ? Commons.Color.accent : (root.bar ? root.bar.barForeground : Commons.Color.foreground)
    tooltipText: !root.player ? [root.recording ? strings.t("recording") : "",
      strings.t(root.launcher ? "launch" : "missing")].filter(Boolean).join("\n")
      : [root.station, root.title !== root.station ? root.title : "",
         root.recording ? strings.t("recording") : "",
         strings.t(root.playing ? "pause" : "play"), strings.t("controls")].filter(Boolean).join("\n")
    onPressed: mouseButton => root.press(mouseButton)
    onWheelMoved: delta => root.adjustVolume(delta)
  }
}
