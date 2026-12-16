import QtQuick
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
  readonly property bool recording: !!player && Number(player.metadata["yakker:recordings"]) > 0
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
    tooltipText: !root.player ? strings.t(root.launcher ? "launch" : "missing")
      : [root.station, root.title !== root.station ? root.title : "",
         root.recording ? strings.t("recording") : "",
         strings.t(root.playing ? "pause" : "play"), strings.t("controls")].filter(Boolean).join("\n")
    onPressed: mouseButton => root.press(mouseButton)
    onWheelMoved: delta => root.adjustVolume(delta)
  }
}
