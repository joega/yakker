import QtQuick
import QtQuick.Window
import QtTest
import Quickshell
import "__PLUGIN__" as Plugin

ShellRoot {
  Window {
    visible: true
    width: 500
    height: 900
    Plugin.UpdateCard {
      id: card
      width: parent.width
      radio: Plugin.RadioService
    }
    Timer {
      interval: 400
      running: true
      onTriggered: {
        try { test.runChecks() }
        catch (e) { console.error("BETA_LIVE_FAILED", e, e.stack, JSON.stringify(card.beta), card.updater.betaAction) }
        Qt.quit()
      }
    }
    TestCase {
      id: test
      when: false
      function click(index, confirm) {
        const button = card.betaControls[index]
        verify(button.visible && button.enabled, button.text)
        mouseClick(button)
        if (confirm) {
          compare(card.confirmation, confirm)
          verify(!card.betaBusy)
          mouseClick(button)
        }
        tryVerify(() => !card.betaBusy, 250000)
        verify(card.beta.ok, card.beta.message)
        console.log("BETA_LIVE_STEP", index, card.beta.message)
      }
      function runChecks() {
        const r = card.radio
        // Simulate the idle stable player without acquiring the singleton
        // (which starts the 1.x playback controller and an automatic check).
        r.ready = true
        r.stationId = "wzgc-fm"
        r.volume = 41
        r.muted = true
        r.favoriteIds = ["wbz-fm", "wzgc-fm"]
        r.bufferMinutes = 15
        r.recordingNotifications = true
        r.recordingStartNotifications = true
        compare(card.updater.executable, Quickshell.env("LIVE_CLI"))
        tryVerify(() => !!card.beta && !card.betaBusy, 5000)
        verify(card.beta.ok && card.beta.supported && !card.beta.enabled && !card.beta.installed)
        click(0)
        verify(card.beta.enabled)
        click(1)
        compare(card.beta.version, Quickshell.env("LIVE_VERSION"))
        click(2, "install")
        compare(card.beta.installed, Quickshell.env("LIVE_VERSION"))
        verify(card.beta.canRollback)
        click(3)
        click(4, "rollback")
        verify(!card.beta.installed && !card.beta.enabled && !card.beta.canRollback)
        console.log("BETA_LIVE_PASS")
      }
    }
  }
}
