import QtQuick
import qs.Commons
import qs.Commons as Commons
import "." as Radio

// These controls address the same live source as the clip editor. The owner
// expires marks as audio rolls out of the buffer, even with the popup closed.
Column {
  id: root
  required property var panelRoot
  readonly property var radio: panelRoot.radio
  readonly property var marks: radio.liveMarks
  readonly property bool live: radio.playbackKind === "live" && radio.wanted && radio.dvr && radio.clipSource > 0
  readonly property var selected: marks.find(m => m.id === selectedId) || marks[marks.length - 1] || null
  readonly property int selectedIndex: marks.indexOf(selected)
  property double selectedId: 0
  property double newestId: marks[marks.length - 1]?.id || 0
  onNewestIdChanged: selectedId = 0
  spacing: Style.space(5)
  visible: live || feedback.visible
  Commons.Translations { id: strings; directory: Qt.resolvedUrl("i18n") }

  readonly property var controls: [shortReplay, replay, longReplay, save, add, previous, jump, next, remove, editor]
  function cursorOrder(order) {
    for (const control of [shortReplay, replay, longReplay, save, add, editor, previous, jump, next, remove])
      if (control.visible && control.enabled) order.push(control.cursorId)
  }
  function activate(index) {
    const control = controls[index - 60]
    if (control && control.visible && control.enabled) control.clicked()
  }
  function shortcut(event) {
    if (!live || event.modifiers !== Qt.ControlModifier) return false
    const index = [Qt.Key_1, Qt.Key_2, Qt.Key_3, Qt.Key_S, Qt.Key_B, Qt.Key_J].indexOf(event.key)
    if (index < 0) return false
    if (!event.isAutoRepeat) {
      if (index === 5) {
        if (marks.length) radio.liveAction("jumpLive", 0)
      } else activate(60 + index)
    }
    return true
  }

  component LiveButton: Radio.FocusButton {
    required property int cursorId
    fontSize: Style.fontPx(1)
    foreground: root.panelRoot.barForeground
    horizontalPadding: Style.space(8)
    background: Qt.alpha(root.panelRoot.barForeground, 0.05)
    verticalPadding: Style.space(5)
    hasCursor: root.panelRoot.virtualFocus && root.panelRoot.cursor === cursorId
    onHovered: over => {
      if (over) {
        root.panelRoot.keyboardNavigation = false
        root.panelRoot.cursor = cursorId
      }
    }
  }
  component ReplayButton: LiveButton {
    required property int seconds
    text: strings.t("replaySeconds").arg(Commons.I18n.formatNumber(seconds))
    tooltipText: strings.t("replayHint").arg(Commons.I18n.formatNumber(seconds)).arg(cursorId - 59)
    enabled: root.panelRoot.canRewind
    onClicked: root.radio.liveAction("replay", seconds)
  }
  Flow {
    width: parent.width
    visible: root.live
    spacing: Style.space(5)
    ReplayButton { id: shortReplay; cursorId: 60; seconds: 10 }
    ReplayButton { id: replay; cursorId: 61; seconds: 30 }
    ReplayButton { id: longReplay; cursorId: 62; seconds: 60 }
    LiveButton {
      id: save
      cursorId: 63
      text: root.radio.quickBusy ? strings.t("saving") : strings.t("quickSave")
      tooltipText: strings.t("quickHint")
      enabled: root.panelRoot.canRewind && !root.radio.quickBusy
      foreground: Commons.Color.accent
      background: Qt.alpha(Commons.Color.accent, 0.1)
      onClicked: root.radio.liveAction("quickSave", 0)
    }
    LiveButton {
      id: add
      cursorId: 64
      text: strings.t("addMark")
      tooltipText: strings.t("markHint")
      onClicked: root.radio.liveAction("markLive", 0)
    }
    LiveButton {
      id: editor
      cursorId: 69
      text: strings.t("editClip")
      tooltipText: strings.t("editHint")
      enabled: root.panelRoot.canClip
      onClicked: root.panelRoot.openClip()
    }
  }
  Flow {
    width: parent.width
    visible: root.live && root.selected !== null
    spacing: Style.space(5)
    LiveButton {
      id: previous
      cursorId: 65
      text: "‹"
      tooltipText: strings.t("previousMark")
      enabled: root.selectedIndex > 0
      onClicked: root.selectedId = root.marks[root.selectedIndex - 1].id
    }
    LiveButton {
      id: jump
      cursorId: 66
      text: root.selected ? strings.t("jumpMark").arg(Commons.I18n.formatNumber(root.selectedIndex + 1))
            .arg(Commons.I18n.formatNumber(root.marks.length)).arg(root.radio.clock(root.radio.bufferEnd - root.selected.position)) : ""
      tooltipText: strings.t("jumpHint")
      onClicked: if (root.selected) root.radio.liveAction("jumpLive", root.selected.id)
    }
    LiveButton {
      id: next
      cursorId: 67
      text: "›"
      tooltipText: strings.t("nextMark")
      enabled: root.selectedIndex + 1 < root.marks.length
      onClicked: root.selectedId = root.marks[root.selectedIndex + 1].id
    }
    LiveButton {
      id: remove
      cursorId: 68
      text: strings.t("removeMark")
      tooltipText: strings.t("removeHint")
      onClicked: if (root.selected) root.radio.liveAction("removeLive", root.selected.id)
    }
  }
  Text {
    id: feedback
    width: parent.width
    visible: text.length > 0
    text: root.radio.liveFeedback
    textFormat: Text.PlainText
    wrapMode: Text.Wrap
    maximumLineCount: 2
    elide: Text.ElideRight
    font.family: root.panelRoot.uiFontFamily
    font.pixelSize: Style.fontPx(1)
    color: root.radio.liveFailed ? root.panelRoot.barForeground : Commons.Color.accent
  }
}
