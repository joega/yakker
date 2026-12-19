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
    Loader {
      id: slot
      active: true
      anchors.bottom: parent.bottom
      sourceComponent: Component { Plugin.BarWidget {
        settings: ({stationId:"wzgc-fm", volume:41, muted:true, favorites:["wbz-fm","wzgc-fm"],
          bufferMinutes:15, recordingNotifications:true, recordingStartNotifications:true})
      } }
    }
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
        catch (e) { console.error("BETA_LIVE_FAILED", e, e.stack, JSON.stringify(card.beta), card.updater.betaAction, card.hold, card.betaReady, card.radio.ready) }
        Qt.quit()
      }
    }
    TestCase {
      id: test
      when: false
      function click(index, confirm, refused) {
        wait(120)
        const button = card.betaControls[index]
        tryVerify(() => button.visible && button.enabled, 15000)
        verify(button.visible && button.enabled, button.text)
        mouseClick(button)
        if (confirm) {
          compare(card.confirmation, confirm)
          verify(!card.betaBusy)
          mouseClick(button)
        }
        tryVerify(() => !card.betaBusy, 250000)
        compare(card.beta.ok, !refused, card.beta.message)
        console.log("BETA_LIVE_STEP", index, card.beta.message)
      }
      function runChecks() {
        const r = card.radio
        tryVerify(() => r.ready && card.betaReady, 60000)
        verify(!slot.item.desktopActive)
        slot.item.showStableUpdates()
        tryVerify(() => slot.item.stableOpen, 3000)
        compare(card.updater.executable, Quickshell.env("LIVE_CLI"))
        tryVerify(() => !!card.beta && !card.betaBusy, 5000)
        verify(card.beta.ok && card.beta.supported && !card.beta.enabled && !card.beta.installed)
        click(0)
        verify(card.beta.enabled && !card.beta.preview)
        click(1)
        compare(card.beta.version, Quickshell.env("LIVE_STABLE"))
        click(5)
        verify(card.beta.preview && !card.beta.version)
        slot.item.close()
        tryVerify(() => !slot.item.opened && card.betaReady, 5000)
        card.updater.checkBetaDue()
        tryVerify(() => card.betaReady && card.beta.nextCheck * 1000 > Date.now(), 30000)
        verify(!card.beta.installed && !slot.item.desktopActive)
        compare(card.beta.version, Quickshell.env("LIVE_VERSION"))
        card.updater.checkBetaDue()
        verify(!card.betaBusy)
        slot.item.showStableUpdates()
        tryVerify(() => slot.item.stableOpen, 3000)
        click(1)
        compare(card.beta.version, Quickshell.env("LIVE_VERSION"))
        click(2, "install")
        compare(card.beta.installed, Quickshell.env("LIVE_VERSION"))
        verify(card.beta.canRollback)
        click(3)
        verify(card.beta.inBar)
        verify(!slot.item.desktopActive)
        slot.item.close()
        tryVerify(() => slot.item && slot.item.desktopActive && card.betaReady && r.ready, 60000)
        console.log("BETA_BAR_ACTIVE")
        for (const button of [Qt.LeftButton, Qt.RightButton]) {
          mouseClick(slot.item, slot.item.width / 2, slot.item.height / 2, button)
          tryVerify(() => slot.item.opened && !slot.item.stableOpen, 3000)
          slot.item.close()
          tryVerify(() => !slot.item.opened, 3000)
          wait(250)
        }
        mouseClick(slot.item, slot.item.width / 2, slot.item.height / 2, Qt.MiddleButton)
        tryVerify(() => slot.item.stableOpen, 3000)
        click(4, "rollback", true)
        verify(card.beta.message.includes("stop listening"))
        tryVerify(() => slot.item.desktopActive, 3000)
        click(4, "rollback")
        tryVerify(() => !slot.item.desktopActive, 3000)
        verify(!card.beta.installed && !card.beta.enabled && !card.beta.canRollback)
        console.log("BETA_LIVE_PASS")
      }
    }
  }
}
