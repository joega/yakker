import QtQuick
import QtQuick.Window
import Quickshell
import QtTest
import qs.Commons as Commons
import "plugin" as Plugin

ShellRoot {
  Window {
    id: window
    visible: true
    width: 420; height: 650
    color: "#111111"
    Plugin.Panel { id: panel; width: window.width; height: window.height }
    Timer { interval: 300; running: true; onTriggered: test.runChecks() }
    TestCase {
      id: test
      when: false
      function capture(name) {
        let done = false, saved = false
        window.contentItem.grabToImage(function(result) { saved = result.saveToFile("__OUTPUT__/" + name + ".png"); done = true })
        tryVerify(function() { return done },5000);verify(saved)
      }
      function runChecks() {
        try {
          panel.open(); panel.radio.acquire({})
          tryVerify(function() { return panel.radio.ready },5000)
          verify(!panel.radio.recordings.available,"Fixture index was not corrupt")
          panel.openSettingsStorage();wait(100)
          const card = panel.testView.testMetadata
          verify(!card.testBackup.enabled)
          verify(card.testExpand.enabled,"Recovery controls unavailable with corrupt index")
          card.testExpand.forceActiveFocus();keyClick(Qt.Key_Return);wait(80)
          compare(card.testHistory.count,1)
          capture("corrupt-index-backups")
          const choose = card.testHistory.itemAt(0).testPreview
          choose.forceActiveFocus();keyClick(Qt.Key_Return)
          tryVerify(function() { return !card.busy && card.preview !== null },5000)
          compare(card.error,"")
          compare(card.preview.recordings,1)
          compare(card.preview.availableAudio,1)
          capture("corrupt-index-restore-preview")
          card.testRestore.forceActiveFocus();keyClick(Qt.Key_Return)
          tryVerify(function() { return !card.busy && panel.radio.recordings.available },5000)
          compare(card.error,"")
          compare(panel.radio.recordings.recordings.length,1)
          compare(panel.radio.recordings.recordings[0].id,"test-recording")
          verify(!panel.radio.wanted)
          verify(!card.preview)
          wait(80);verify(card.testExpand.activeFocus,"Restore did not return focus to a stable control")
          capture("metadata-restored")
          console.log("YAKKER_METADATA_RECOVERY_PASS")
        } catch(error) {
          console.error("YAKKER_METADATA_RECOVERY_FAIL",error.stack || error)
        } finally {
          panel.radio.release();Qt.quit()
        }
      }
    }
  }
}
