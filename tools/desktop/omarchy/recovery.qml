import QtQuick
import Quickshell
import Quickshell.Services.Notifications
import qs.Commons
import "plugin" as Widget

ShellRoot {
  // In this private session the restarted shell must receive artwork from
  // the recording owner, even after its Gio child has exited.
  NotificationServer {
    imageSupported: true
    onNotification: n => {
      n.tracked = true
      console.log("RECORDING_NOTICE", n.appName, n.summary, n.body, n.image)
      if (n.appName === "Yakker" && n.summary === "Recording saved" &&
          n.body.includes("Test stream") && /[0-9]+:[0-9]{2}/.test(n.body) &&
          String(n.image).startsWith("image://qsimage/"))
        artwork.source = n.image
    }
  }
  PanelWindow {
    anchors { top: true; left: true; right: true }
    implicitHeight: Style.bar.sizeHorizontal
    Image { id: artwork; visible: false }
    Widget.BarWidget {
      id: widget
      anchors.centerIn: parent
      height: Style.bar.sizeHorizontal
    }
  }
  Timer {
    property int phase: 0
    running: true
    repeat: true
    interval: 200
    onTriggered: {
      const r = widget.radio
      if (!r.ready || r.stationId !== "fixture" || !r.recordings.metadata) return
      const items = r.recordings.recordings || []
      const active = items.find(x => x.status === "recording")
      if (!Quickshell.env("REATTACH")) {
        if (phase === 0) {
          r.play()
          phase++
        } else if (phase === 1 && r.bufferEnd > 1) {
          r.startRecording(r.recordings.revision, "fixture", 5)
          phase++
        } else if (phase === 2 && active && r.bufferEnd > 4) {
          r.liveAction("markLive", 0)
          phase++
        } else if (phase === 3 && active && r.liveMarks.length === 1) {
          r.send({action: "openDesktop"})
          console.log("CAPTURING", active.id, r.bufferEnd)
          phase++
        }
        return
      }
      if (phase === 0 && active && active.id === Quickshell.env("REATTACH") &&
          r.playbackState === "playing" && r.bufferEnd > Number(Quickshell.env("END")) + 1) {
        console.log("RECOVERED", active.id, r.bufferEnd)
        if (r.liveMarks.length !== 1) throw new Error("Live bookmark lost during reattach")
        r.liveAction("jumpLive", r.liveMarks[0].id)
        phase++
      } else if (phase === 1 && active && r.behindLive > 4) {
        r.liveAction("quickSave", 0)
        phase++
      } else if (phase === 2 && active && !r.quickBusy && r.quickSerial >= 2 &&
                 r.recordings.clips?.some(c => c.playable && c.durationSeconds > 1)) {
        console.log("LIVE_CLIP_PASS", r.recordings.clips[0].durationSeconds)
        r.liveAction("removeLive", r.liveMarks[0].id)
        r.goLive()
        phase++
      } else if (phase === 3 && active && !r.liveMarks.length && r.behindLive < 2) {
        r.liveAction("replay", 10)
        phase++
      } else if (phase === 4 && active && r.behindLive > 7) {
        r.togglePause()
        r.skip(-2)
        phase++
      } else if (phase === 5 && active && r.paused && r.bufferEnd-r.position >= 1.8) {
        r.goLive()
        r.stopRecording(r.recordings.revision, active.id)
        phase++
      } else if (phase === 6 && artwork.status === Image.Ready && !active && !r.paused && items.some(x => x.playable)) {
        r.stop()
        console.log("RECORDING_PASS")
        Qt.quit()
      }
    }
  }
}
