import QtQuick
import QtQuick.Window
import QtTest
import Quickshell
import "plugin" as Plugin

ShellRoot {
  Window {
    visible: true
    width: 320
    height: 380
    Plugin.Panel { id: panel; anchors.fill: parent }
    Timer {
      interval: 200
      running: true
      onTriggered: {
        try { test.runChecks() }
        catch(e) {
          console.error(e.stack, panel.cursor, JSON.stringify(panel.updater.betaInfo), panel.updater.betaAction)
          Qt.quit()
        }
      }
    }
    TestCase {
      id: test
      name: "BetaUpdate"
      when: false
      function runChecks() {
        const r = panel.radio, card = panel.updates, service = panel.updater
        r.ready = true
        r.volume = 41
        r.muted = true
        r.stationId = "wfan"
        r.favoriteIds = ["wfan"]
        r.bufferMinutes = 15
        panel.open()
        panel.openSettings()
        mouseMove(panel, panel.width - 2, panel.height - 2)
        wait(120)
        tryVerify(() => !!card.beta && !card.betaBusy, 3000)
        verify(!card.beta.enabled && !card.betaControls[1].visible)
        panel.catcher.forceActiveFocus()
        panel.cursor = 46
        keyClick(Qt.Key_Tab)
        compare(panel.cursor, 60)
        keyClick(Qt.Key_Return)
        tryVerify(() => card.beta.enabled && !card.betaBusy, 3000)
        verify(!card.betaControls[2].visible)
        keyClick(Qt.Key_Tab)
        compare(panel.cursor, 65)
        compare(card.betaControls[5].text, "Use Preview")
        keyClick(Qt.Key_Return)
        tryVerify(() => card.beta.preview && !card.betaBusy, 3000)
        compare(card.betaControls[5].text, "Use Stable")
        keyClick(Qt.Key_Tab)
        compare(panel.cursor, 61)
        keyClick(Qt.Key_Return)
        tryVerify(() => card.beta.version === "2.1.0-beta.1" && !card.betaBusy, 3000)
        compare(card.beta.message, "<b>Beta checked</b>")
        keyClick(Qt.Key_Tab)
        compare(panel.cursor, 62)
        wait(150)
        const install = card.betaControls[2]
        const top = install.mapToItem(panel.scroll, 0, 0).y
        verify(top >= -1 && top + install.height <= panel.scroll.height + 1, "Install button scrolled out of view")
        keyClick(Qt.Key_Return)
        compare(card.confirmation, "install")
        verify(!card.betaBusy)
        panel.cursor = 65
        keyClick(Qt.Key_Return)
        tryVerify(() => !card.beta.preview && !card.betaBusy, 3000)
        verify(!card.confirmation && !install.visible)
        keyClick(Qt.Key_Return)
        tryVerify(() => card.beta.preview && !card.betaBusy, 3000)
        keyClick(Qt.Key_Tab)
        keyClick(Qt.Key_Return)
        tryVerify(() => install.visible && !card.betaBusy, 3000)
        keyClick(Qt.Key_Tab)
        keyClick(Qt.Key_Return)
        compare(card.confirmation, "install")
        r.wanted = true
        verify(!install.enabled && !card.confirmation)
        r.backgroundRecording = "running"
        r.recordings = Object.assign({}, r.recordings, {activeCount:1})
        r.wanted = false
        verify(!install.enabled)
        r.recordings = Object.assign({}, r.recordings, {activeCount:0})
        r.updateHold = "A recording starts soon."
        verify(!install.enabled)
        r.updateHold = ""
        verify(install.enabled)
        keyClick(Qt.Key_Return)
        keyClick(Qt.Key_Return)
        tryVerify(() => !!card.beta.installed && !card.betaBusy, 3000)
        verify(!install.visible && card.beta.canRollback)
        compare(panel.cursor, 63)
        wait(150)
        const copy = card.betaControls[3]
        const copyTop = copy.mapToItem(panel.scroll, 0, 0).y
        verify(copyTop >= -1 && copyTop + copy.height <= panel.scroll.height + 1, "Copy control scrolled out of view")
        keyClick(Qt.Key_Return)
        tryVerify(() => !card.beta.ok && !card.betaBusy, 3000)
        compare(card.beta.message, "Existing settings kept.")
        panel.cursor = 60
        keyClick(Qt.Key_Return)
        tryVerify(() => !card.beta.enabled && !card.betaBusy, 3000)
        verify(!!card.beta.installed && !card.betaControls[1].visible)
        verify(!card.betaControls[3].visible)
        keyClick(Qt.Key_Tab)
        compare(panel.cursor, 64)
        keyClick(Qt.Key_Return)
        compare(card.confirmation, "rollback")
        verify(!card.betaBusy)
        keyClick(Qt.Key_Return)
        tryVerify(() => !card.beta.installed && !card.betaBusy, 3000)
        verify(!card.betaControls[4].visible && service.status.automatic)
        compare(panel.cursor, 60)
        service.betaInfo = Object.assign({}, card.beta, {enabled:true, installed:"2.0.0-beta.1", canRollback:false})
        verify(!card.betaControls[3].visible && !card.betaControls[4].visible)
        service.betaInfo = Object.assign({}, card.beta, {enabled:false, supported:false})
        verify(!card.betaControls[0].visible && card.controls[0].enabled)
        // Simulate a shell reload with an older CLI that only handles stable updates.
        service.betaInfo = null
        service.runBeta("status")
        tryVerify(() => !card.betaBusy, 3000)
        verify(!card.beta && card.controls[0].enabled && card.controls[2].enabled)
        card.updater = {status: {state:"current", automatic:true, message:"Current"},
                        updating:false, checking:false, available:false}
        verify(!card.beta && card.controls[0].enabled && card.controls[2].enabled)
        console.log("BETA_UI_PASS")
        Qt.quit()
      }
    }
  }
}
