import QtQuick
import qs.Commons
import qs.Commons as Commons
import qs.Ui as Ui
import "." as Radio

Column {
  id: root
  required property var radio
  property var bar: null
  property color foreground: Commons.Color.foreground
  property var ensureVisible: function(item) {}
  property var pathFromUrl: function(url) { return "" }
  signal dismissed()
  signal browseClips()
  signal chooseFile()
  property double source: 0
  property bool fromRecording: false
  property real first: 0
  property real last: 0
  property real origin: 0
  property real start: 0
  property real end: 0
  property int saveSerial: 0
  property string pathError: ""
  property bool previewRequested: false
  property string edge: "start"
  property var playheadActions: ({})
  property int playheadSerial: 0
  property bool initialized: false
  property int waveSerial: 0
  property string requestedEdge: ""
  property bool wavePending: false
  property var waveform: null
  readonly property real minimumDuration: 0.5
  readonly property real maximumDuration: 120
  readonly property bool sameSource: radio.ready && radio.clipSource === source && source !== 0
  readonly property real availableFirst: fromRecording ? first : radio.bufferStart
  readonly property real availableLast: fromRecording ? last : radio.bufferEnd
  readonly property real marker: edge === "start" ? start : end
  readonly property real duration: end - start
  readonly property bool expired: sameSource && !fromRecording && (!edgeAvailable(start) || !edgeAvailable(end))
  readonly property bool validDuration: duration >= minimumDuration - 1e-9 && duration <= maximumDuration + 1e-9
  readonly property bool canUse: sameSource && initialized && !expired && validDuration && !playheadSerial
  readonly property bool saving: radio.clipBusy && radio.clipSaveSerial === saveSerial
  spacing: Style.space(8)

  function begin(recent) {
    source = radio.clipSource
    fromRecording = radio.playbackKind === "recording"
    first = fromRecording ? 0 : radio.bufferStart
    last = fromRecording ? radio.duration : radio.bufferEnd
    origin = first
    start = first
    end = first
    initialized = false
    saveSerial = 0
    pathError = ""
    previewRequested = false
    edge = "start"
    playheadActions = ({})
    playheadSerial = 0
    waveform = null
    waveSerial = 0
    readPlayhead(recent ? "recent" : "initial")
    Qt.callLater(function() {
      if (root.visible && !root.initialized) closeButton.forceActiveFocus()
    })
  }

  function finish() {
    if (sameSource && (radio.clipPreview || previewRequested)) radio.stopClipPreview()
    waveTimer.stop()
    wavePending = false
    source = 0
  }

  function focusSave() {
    if (saveButton.enabled) saveButton.forceActiveFocus()
    else closeButton.forceActiveFocus()
  }

  Connections {
    target: root.radio
    function onClipSourceChanged() {
      if (root.source && root.source !== root.radio.clipSource) root.source = 0
    }
    function onClipPlayheadChanged() {
      const reply = root.radio.clipPlayhead
      if (!root.sameSource || !reply) return
      const action = root.playheadActions[reply.serial]
      if (!action) return
      delete root.playheadActions[reply.serial]
      if (reply.serial === root.playheadSerial) root.playheadSerial = 0
      root.pathError = reply.error || ""
      if (reply.error) {
        if (!root.initialized && root.visible) closeButton.forceActiveFocus()
        return
      }
      root.first = reply.first
      root.last = reply.last
      if (action === "initial" || action === "recent") {
        const recent = action === "recent"
        const position = reply.position
        root.origin = reply.first
        root.end = recent || position - reply.first >= root.minimumDuration ? position : Math.min(reply.last, reply.first + 15)
        root.start = Math.max(reply.first, root.end - (recent ? 30 : 15))
        root.initialized = true
        root.queueWave()
        Qt.callLater(function() {
          if (root.visible && root.sameSource) startSlider.forceActiveFocus()
        })
      } else root.moveMarker(action, reply.position)
    }
    function onClipWaveformChanged() {
      const reply = root.radio.clipWaveform
      if (!root.sameSource || !reply || reply.serial !== root.waveSerial) return
      root.waveSerial = 0
      if (root.requestedEdge === root.edge && (reply.error || (root.marker >= reply.first && root.marker <= reply.last)))
        root.waveform = reply
      if (root.wavePending) root.queueWave()
    }
    function onClipWaveBusyChanged() {
      if (!root.radio.clipWaveBusy && root.wavePending) root.queueWave()
    }
  }

  function edgeAvailable(value) { return value >= availableFirst && value <= availableLast }

  function readPlayhead(action) {
    if (!sameSource) return
    playheadSerial = radio.readClipPlayhead(source)
    if (playheadSerial) playheadActions[playheadSerial] = action
    else pathError = "The player is disconnected."
  }

  function queueWave() {
    wavePending = true
    waveTimer.restart()
  }

  function focusEdge(which) {
    if (edge === which) return
    edge = which
    waveform = null
    queueWave()
  }

  function moveMarker(which, value) {
    if (radio.clipPreview || previewRequested) radio.stopClipPreview()
    previewRequested = false
    pathError = ""
    if (which === "start") start = value
    else end = value
    focusEdge(which)
    if (!waveform || !waveform.peaks || (value < waveform.first + .5 && waveform.first > availableFirst)
      || (value > waveform.last - .5 && waveform.last < availableLast)) queueWave()
  }

  function previewEdge(which) {
    focusEdge(which)
    pathError = ""
    previewRequested = true
    if (!radio.previewClipEdge(source, marker)) pathError = "The player is disconnected."
  }

  Timer {
    id: waveTimer
    interval: 160
    onTriggered: {
      if (!root.sameSource || !root.visible || root.playheadSerial || root.waveSerial || root.radio.clipWaveBusy) return
      root.wavePending = false
      if (!root.edgeAvailable(root.marker)) {
        root.waveform = null
        return
      }
      root.requestedEdge = root.edge
      root.waveSerial = root.radio.readClipWaveform(root.source, root.marker)
    }
  }

  function clock(value) {
    const tenths = Math.round(Math.max(0, value) * 10)
    return Math.floor(tenths / 600) + ":" + String(Math.floor(tenths / 10) % 60).padStart(2, "0") + "." + tenths % 10
  }

  function saveTo(url) {
    const path = pathFromUrl(url)
    if (!path) { pathError = "Choose a local file."; return }
    saveSerial = radio.saveClip(source, start, end, path)
    pathError = saveSerial ? "" : "Yakker is disconnected. Reopen the player and try again."
  }

  Keys.onEscapePressed: event => { event.accepted = true; root.dismissed() }
  Keys.onPressed: event => {
    if (event.modifiers !== Qt.NoModifier || !root.sameSource || event.isAutoRepeat) return
    if (event.key === Qt.Key_I && root.initialized) root.readPlayhead("start")
    else if (event.key === Qt.Key_O && root.initialized) root.readPlayhead("end")
    else if (event.key === Qt.Key_P) root.radio.togglePause()
    else return
    event.accepted = true
  }

  component Label: Text {
    width: parent.width
    color: root.foreground
    textFormat: Text.PlainText
    font.family: "Adwaita Sans"
    font.pixelSize: Style.fontPx(1)
    wrapMode: Text.Wrap
  }

  component Action: Radio.FocusButton {
    foreground: root.foreground
    fontSize: Style.fontPx(1)
    horizontalPadding: Style.space(7)
    focusable: true
    opacity: enabled ? 1 : .45
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
  }

  Label {
    text: "Clip"
    font.pixelSize: Style.fontPx(1.4)
    font.weight: Font.DemiBold
  }
  Label {
    text: (root.fromRecording ? "Saved recording" : "Buffered audio")
      + (root.sameSource && root.initialized ? " · Playhead " + root.clock(root.radio.position - root.origin)
        : root.sameSource && root.playheadSerial ? " · Reading playhead…" : "")
    opacity: .8
  }
  Ui.PanelSeparator { width: parent.width }

  Flow {
    width: parent.width
    spacing: Style.space(6)
    Label {
      width: implicitWidth
      height: markStartButton.height
      verticalAlignment: Text.AlignVCenter
      text: "Start · " + root.clock(startSlider.displayValue - root.origin)
    }
    Action {
      id: markStartButton
      text: "Set start · I"
      tooltipText: "Set Start at the playhead"
      enabled: root.sameSource && root.initialized
      onClicked: root.readPlayhead("start")
    }
    Action {
      id: previewStartButton
      text: "Preview start"
      enabled: root.sameSource && root.initialized && root.edgeAvailable(root.start)
      onClicked: root.previewEdge("start")
    }
  }
  Radio.FocusSlider {
    id: startSlider
    width: parent.width
    bar: root.bar
    foreground: root.foreground
    minimum: root.first
    maximum: root.last
    value: root.start
    step: .25
    pageStep: 5
    enabled: root.sameSource && root.initialized
    valueText: root.clock(displayValue - root.origin)
    Accessible.name: "Clip start"
    onActiveFocusChanged: if (activeFocus) {
      root.focusEdge("start")
      root.ensureVisible(this)
    }
    onReleased: value => root.moveMarker("start", value)
  }
  Flow {
    width: parent.width
    spacing: Style.space(6)
    Label {
      width: implicitWidth
      height: markEndButton.height
      verticalAlignment: Text.AlignVCenter
      text: "End · " + root.clock(endSlider.displayValue - root.origin)
    }
    Action {
      id: markEndButton
      text: "Set end · O"
      tooltipText: "Set End at the playhead"
      enabled: root.sameSource && root.initialized
      onClicked: root.readPlayhead("end")
    }
    Action {
      id: previewEndButton
      text: "Preview end"
      enabled: root.sameSource && root.initialized && root.edgeAvailable(root.end)
      onClicked: root.previewEdge("end")
    }
  }
  Radio.FocusSlider {
    id: endSlider
    width: parent.width
    bar: root.bar
    foreground: root.foreground
    minimum: root.first
    maximum: root.last
    value: root.end
    step: .25
    pageStep: 5
    enabled: root.sameSource && root.initialized
    valueText: root.clock(displayValue - root.origin)
    Accessible.name: "Clip end"
    onActiveFocusChanged: if (activeFocus) {
      root.focusEdge("end")
      root.ensureVisible(this)
    }
    onReleased: value => root.moveMarker("end", value)
  }
  Label { text: root.edge === "start" ? "Start waveform" : "End waveform" }
  Item {
    id: detail
    width: parent.width
    height: Style.space(56)
    readonly property bool hasWave: root.sameSource && !!root.waveform && !!root.waveform.peaks
      && root.marker >= root.waveform.first && root.marker <= root.waveform.last
    readonly property real low: hasWave ? Math.max(root.availableFirst, root.waveform.first) : 0
    readonly property real high: hasWave ? Math.min(root.availableLast, root.waveform.last) : 0
    readonly property bool adjustable: hasWave && high > low && root.edgeAvailable(root.marker)
    enabled: adjustable || activeFocus
    activeFocusOnTab: true
    Accessible.role: Accessible.Slider
    Accessible.name: root.edge === "start" ? "Fine-tune clip start" : "Fine-tune clip end"
    Accessible.description: adjustable ? "Left and right move the marker by 0.05 seconds." : "Waveform unavailable."
    Accessible.onIncreaseAction: adjust(.05)
    Accessible.onDecreaseAction: adjust(-.05)
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
    function adjust(delta) {
      if (adjustable) root.moveMarker(root.edge, Math.max(low, Math.min(high, root.marker + delta)))
    }
    Keys.onLeftPressed: event => { detail.adjust(-.05); event.accepted = true }
    Keys.onRightPressed: event => { detail.adjust(.05); event.accepted = true }
    Ui.BorderSurface {
      anchors.fill: parent
      radius: Style.space(6)
      color: Qt.alpha(root.foreground, .06)
      borderSpec: detail.activeFocus ? Border.controlSpec("focus", root.foreground, Commons.Color.accent) : Border.none()
    }
    Canvas {
      id: plot
      anchors.fill: parent
      anchors.margins: Style.space(5)
      visible: detail.hasWave
      property var wave: root.waveform
      property real mark: scrub.pressed ? scrub.position : root.marker
      property real selectionStart: root.start
      property real selectionEnd: root.end
      property color ink: root.foreground
      property color accent: Commons.Color.accent
      onWaveChanged: requestPaint()
      onMarkChanged: requestPaint()
      onSelectionStartChanged: requestPaint()
      onSelectionEndChanged: requestPaint()
      onInkChanged: requestPaint()
      onAccentChanged: requestPaint()
      onWidthChanged: requestPaint()
      onHeightChanged: requestPaint()
      function xFor(value) { return (value - wave.first) / (wave.last - wave.first) * width }
      onPaint: {
        const ctx = getContext("2d")
        ctx.clearRect(0, 0, width, height)
        if (!wave || !wave.peaks) return
        const left = Math.max(0, xFor(selectionStart))
        const right = Math.min(width, xFor(selectionEnd))
        if (right > left) {
          ctx.fillStyle = Qt.alpha(accent, .14)
          ctx.fillRect(left, 0, right - left, height)
        }
        ctx.fillStyle = Qt.alpha(ink, .62)
        const peak = Math.max(4500, ...wave.peaks)
        const step = width / wave.peaks.length
        for (let i = 0; i < wave.peaks.length; i++) {
          const bar = Math.max(1, wave.peaks[i] / peak * height * .9)
          ctx.fillRect(i * step, (height - bar) / 2, Math.max(1, step * .7), bar)
        }
        ctx.fillStyle = accent
        ctx.fillRect(Math.max(0, Math.min(width - 2, xFor(mark) - 1)), 0, 2, height)
      }
      MouseArea {
        id: scrub
        anchors.fill: parent
        enabled: detail.adjustable
        property real position: 0
        cursorShape: Qt.SizeHorCursor
        function positionAt(x) {
          const time = plot.wave.first + Math.max(0, Math.min(1, x / width)) * (plot.wave.last - plot.wave.first)
          return Math.max(detail.low, Math.min(detail.high, time))
        }
        onPressed: mouse => { detail.forceActiveFocus(); position = positionAt(mouse.x) }
        onPositionChanged: mouse => { if (pressed) position = positionAt(mouse.x) }
        onReleased: mouse => root.moveMarker(root.edge, positionAt(mouse.x))
      }
    }
    Label {
      anchors.centerIn: parent
      width: parent.width - Style.space(14)
      horizontalAlignment: Text.AlignHCenter
      visible: !detail.hasWave
      text: !root.sameSource || !root.edgeAvailable(root.marker) ? "Waveform unavailable"
        : root.waveform && root.waveform.error ? root.waveform.error : "Loading waveform…"
      opacity: .75
    }
  }
  Row {
    width: parent.width
    visible: detail.hasWave
    Label { width: parent.width / 2; text: root.waveform ? root.clock(root.waveform.first - root.origin) : "" }
    Label { width: parent.width / 2; horizontalAlignment: Text.AlignRight; text: root.waveform ? root.clock(root.waveform.last - root.origin) : "" }
  }
  Label {
    visible: root.validDuration
    text: root.clock(root.duration) + " selected"
    color: Commons.Color.accent
  }
  Label {
    visible: !!text
    color: Commons.Color.urgent
    text: root.pathError || (!root.sameSource ? "The audio source changed. Close Clip and reopen it to select new audio."
      : !root.initialized ? ""
      : root.expired ? "A marker is outside the rewind buffer. Reset it at the playhead."
      : !root.validDuration ? "Choose a range from half a second to two minutes, with Start before End."
      : root.saveSerial && root.radio.clipSaveSerial === root.saveSerial && root.radio.clipError ? root.radio.clipError
      : root.previewRequested ? root.radio.clipPreviewError : "")
  }
  Label {
    visible: root.saveSerial !== 0 && root.radio.clipSaveSerial === root.saveSerial && root.radio.clipSaved
    text: root.radio.clipInLibrary ? "Clip saved to Library." : "Audio file saved."
    color: Commons.Color.accent
  }
  Flow {
    width: parent.width
    spacing: Style.space(6)
    Action {
      id: previewButton
      text: root.radio.clipPreview ? "Stop preview" : "Preview loop"
      enabled: root.sameSource && (root.canUse || root.radio.clipPreview)
      onClicked: {
        if (root.radio.clipPreview) root.radio.stopClipPreview()
        else {
          root.previewRequested = true
          root.radio.previewClip(root.source, root.start, root.end)
        }
      }
    }
    Action {
      id: saveButton
      text: root.saving ? "Saving…" : "Save clip…"
      enabled: root.canUse && !root.radio.clipBusy
      onClicked: {
        root.pathError = ""
        root.chooseFile()
      }
    }
    Action {
      id: closeButton
      text: "Close"
      onClicked: root.dismissed()
    }
    Action {
      visible: root.saveSerial !== 0 && root.radio.clipSaveSerial === root.saveSerial && root.radio.clipInLibrary
      text: "View in Library"
      onClicked: root.browseClips()
    }
  }
}
