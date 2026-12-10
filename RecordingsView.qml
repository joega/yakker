import QtQuick
import QtQuick.Controls as QQC
import QtQuick.Dialogs
import qs.Commons
import qs.Commons as Commons
import qs.Ui as Ui
import "." as Radio

Column {
  id: root
  required property var radio
  property color foreground: Commons.Color.foreground
  property var bar
  property bool embedded: false
  property bool externalBack: false
  property bool settingsTabbed: false
  property string storageSection: "storage"
  property string storageFeedback: ""
  property string storageDraftFolder: ""
  property string storageDraftCap: ""
  readonly property bool storageDirty: folderField.text !== storageDraftFolder || capField.text !== storageDraftCap
  readonly property string uiFontFamily: "Adwaita Sans"
  property var ensureVisible: function(item) {}
  required property var presentPicker
  property bool pickerOpen: false
  signal back()
  signal playbackShortcut(string text)
  signal storageClosed()
  signal requestStorage(string section)
  signal clipRevealed()
  spacing: Style.space(8)
  readonly property var snapshot: radio.recordings || ({})
  readonly property bool available: radio.ready && snapshot.available === true
  readonly property string readiness: !radio.ready ? "unavailable" : snapshot.schedulerReadiness || "checking"
  readonly property string backgroundMode: radio.backgroundRecording
  readonly property string sleepProtection: !radio.recordingSleepProtection ? "off"
    : !radio.ready ? "unavailable" : snapshot.sleepProtection === "off" ? "starting" : snapshot.sleepProtection || "starting"
  readonly property var schedulerStatus: ({
    checking: ["Checking scheduler…", ""],
    ready: ["Ready to record", backgroundMode === "running" ? "Keep the computer awake until capture starts. The shell can restart during a recording." : "Keep Yakker running and the computer awake until capture starts."],
    idle: ["No upcoming recordings", "Create or enable a schedule to queue a capture."],
    updating: ["Scheduler paused for update", "Wait for Yakker to finish restarting."],
    busy: ["All recording slots are in use", "Upcoming captures can start when a slot frees up."],
    index: ["Recording index needs attention", "Check or restore recording metadata in Storage."],
    tools: ["Recording tools unavailable", "Check FFmpeg and FFprobe in Storage → Diagnostics, then reopen Yakker."],
    folder: ["Recording folder unavailable", "Check that the drive is mounted and the folder is writable."],
    cap: ["Recording library limit reached", "Free space or raise the library limit in Storage."],
    space: ["Recording drive is low on space", "Free disk space or choose a different folder in Storage."],
    history: ["Recording history is full", "Remove old entries from the Library."],
    attention: ["Scheduler needs attention", "Review the recording error details."],
    unavailable: ["Scheduler unavailable", "Reopen Yakker and check Storage → Diagnostics if the problem continues."]
  })[readiness] || ["Checking scheduler…", ""]
  readonly property var sleepStatus: ({
    off: "Sleep protection is off.",
    standby: "Sleep protection starts when a capture is active.",
    starting: "Requesting sleep protection…",
    active: "Sleep protection is active.",
    unavailable: "Sleep protection unavailable. Keep the computer awake or toggle protection to retry."
  })[sleepProtection]
  onAvailableChanged: if (editing && available) previewDelay.restart()
  property bool editing: false
  property string editingId: ""
  property int editRevision: 0
  property var days: []
  property bool scheduleEnabled: true
  property int preRollSeconds: 30
  property int postRollSeconds: 60
  property bool timezoneEditing: false
  property int pendingSerial: 0
  property int playbackSerial: 0
  property string playbackId: ""
  property bool playbackShowPlayer: false
  property string pendingKind: ""
  property string localError: ""
  onLocalErrorChanged: if (localError && visible) Qt.callLater(function() { root.ensureVisible(localErrorText) })
  property string confirmation: ""
  property int confirmRevision: 0
  property var expandedRecordings: ({})
  property bool storageEditing: false
  property int storageRevision: 0
  property string stationValue: ""
  property int previewSerial: 0
  property string previewKey: ""
  property string previewText: ""
  property string previewCaptureText: ""
  property var preflight: null
  property bool preflightUnavailable: false
  property string tab: "library"
  property string librarySection: "recordings"
  property int clipsPage: 0
  property int revealSerial: 0
  property bool nowEditing: false
  readonly property string viewMode: settingsTabbed ? "storage" : editing ? "editor" : storageEditing ? "storage" : nowEditing ? "now" : tab
  property string scheduleKind: "weekly"
  property string nowStation: ""
  property int nowRevision: 0
  property string searchText: ""
  property string statusFilter: "all"
  readonly property bool hasLibraryFilters: !!searchText.trim() || statusFilter !== "all"
  readonly property var libraryShows: groupRecordings(snapshot.recordings || [])
  readonly property var filteredRecordings: libraryShows.filter(function(r) {
    const q = root.searchText.trim().toLowerCase()
    return (!q || ((r.label || "") + " " + (r.stationName || "")).toLowerCase().indexOf(q) >= 0)
      && (root.statusFilter === "all" || r.status === root.statusFilter
        || (r.parts || []).some(function(p) { return p.status === root.statusFilter }))
  })
  property int libraryPage: 0
  readonly property int pageSize: 20
  readonly property int libraryPages: Math.max(1, Math.ceil(filteredRecordings.length / pageSize))
  readonly property string clipQuery: clipSearchField.text.trim().toLowerCase()
  readonly property var filteredClips: {
    const clips = snapshot.clips || []
    if (!clipQuery) return clips
    return clips.filter(function(c) {
      return [c.title, c.stationName, c.sourceTitle].some(function(value) {
        return String(value || "").toLowerCase().includes(clipQuery)
      })
    })
  }
  readonly property int clipsPages: Math.max(1, Math.ceil(filteredClips.length / pageSize))
  readonly property string formKey: JSON.stringify(scheduleForm())
  readonly property bool pending: pendingSerial !== 0 || metadataSettings.busy
  readonly property var sortedSchedules: (snapshot.schedules || []).slice().sort(function(a, b) {
    const rank = function(s) { return s.enabled && s.nextStart ? 0 : s.enabled ? 1 : 2 }
    const order = rank(a) - rank(b)
    if (order) return order
    const time = function(s) { const n = Date.parse(s.nextCaptureStart || s.nextStart); return isFinite(n) ? n : Infinity }
    if (time(a) !== time(b)) return time(a) < time(b) ? -1 : 1
    return String(a.label || a.stationName).localeCompare(String(b.label || b.stationName))
  })
  readonly property int upcomingCount: sortedSchedules.filter(function(s) { return s.enabled && !!s.nextStart }).length
  readonly property var latestAttempts: {
    const bySchedule = Object.create(null)
    for (const row of snapshot.recordings || []) {
      const prior = bySchedule[row.scheduleId]
      if (!prior || row.plannedStart > prior.plannedStart) bySchedule[row.scheduleId] = row
    }
    return bySchedule
  }
  onSortedSchedulesChanged: syncRows(scheduleRows, sortedSchedules)
  ListModel { id: scheduleRows; dynamicRoles: true }
  ListModel { id: libraryRows; dynamicRoles: true }
  ListModel { id: clipRows; dynamicRoles: true }

  function syncRows(model, rows) {
    for (let i = 0; i < rows.length; i++) {
      let found = -1
      for (let j = i; j < model.count; j++) if (model.get(j).rowData.id === rows[i].id) { found = j; break }
      if (found < 0) model.insert(i, {rowData: rows[i]})
      else {
        if (found !== i) model.move(found, i, 1)
        if (JSON.stringify(model.get(i).rowData) !== JSON.stringify(rows[i])) model.setProperty(i, "rowData", rows[i])
      }
    }
    if (model.count > rows.length) model.remove(rows.length, model.count - rows.length)
  }
  function refreshRows() {
    syncRows(scheduleRows, sortedSchedules)
    syncRows(libraryRows, filteredRecordings.slice(libraryPage * pageSize, (libraryPage + 1) * pageSize))
  }
  function refreshClipRows() {
    syncRows(clipRows, filteredClips.slice(clipsPage * pageSize, (clipsPage + 1) * pageSize))
  }
  onSnapshotChanged: {
    if (confirmation && confirmRevision !== Number(snapshot.revision)) confirmation = ""
    const retained = {}, records = libraryShows
    for (let i = 0; i < records.length; i++) if (expandedRecordings[records[i].id]) retained[records[i].id] = true
    expandedRecordings = retained
    if (libraryPage >= Math.max(1, Math.ceil(filteredRecordings.length / pageSize))) libraryPage = Math.max(0, Math.ceil(filteredRecordings.length / pageSize) - 1)
    refreshRows()
  }
  // The derived filter can update after snapshot's change handler. Refresh
  // from its own notification so a single incoming snapshot always fills the
  // visible page, including when the current page needs clamping.
  onFilteredRecordingsChanged: {
    if (libraryPage >= Math.max(1, Math.ceil(filteredRecordings.length / pageSize))) libraryPage = Math.max(0, Math.ceil(filteredRecordings.length / pageSize) - 1)
    refreshRows()
  }
  onLibraryPageChanged: { confirmation = ""; refreshRows() }
  onClipsPagesChanged: if (clipsPage >= clipsPages) clipsPage = clipsPages - 1
  onClipsPageChanged: refreshClipRows()
  onClipQueryChanged: clipsPage = 0
  onFilteredClipsChanged: refreshClipRows()
  onSearchTextChanged: { confirmation = ""; libraryPage = 0; refreshRows() }
  onStatusFilterChanged: { confirmation = ""; libraryPage = 0; refreshRows() }
  Component.onCompleted: { refreshRows(); refreshClipRows() }
  onFormKeyChanged: invalidateSchedulePreview()
  onEditingChanged: invalidateSchedulePreview()
  Timer {
    id: previewDelay
    interval: 500
    onTriggered: if (root.editing && root.available && root.stationValue && (root.scheduleKind === "once" ? dateField.text.length === 10 : root.days.length > 0)
                    && /^\d{2}:\d{2}$/.test(startField.text) && /^\d{2}:\d{2}$/.test(endField.text) && zoneField.text.trim()) root.previewNext()
  }
  component FieldLabel: Text {
    width: parent.width
    textFormat: Text.PlainText
    color: root.foreground
    font.family: root.uiFontFamily
    font.pixelSize: Style.fontPx(1.083)
    font.weight: Font.DemiBold
  }
  component Hint: Text {
    width: parent.width
    textFormat: Text.PlainText
    color: Qt.alpha(root.foreground, 0.65)
    font.family: root.uiFontFamily
    font.pixelSize: Style.fontPx(1)
    wrapMode: Text.Wrap
  }

  component DetailStat: Column {
    property string label: ""
    property string value: ""
    property color valueColor: root.foreground
    spacing: Style.space(4)
    Hint { text: parent.label }
    Text { width: parent.width; text: parent.value; textFormat: Text.PlainText; color: parent.valueColor; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.083); font.weight: Font.Medium; wrapMode: Text.Wrap }
  }
  component DetailLine: Row {
    property string label: ""
    property alias value: detailValue.text
    width: parent.width
    spacing: Style.space(10)
    Hint { width: Style.space(66); text: parent.label }
    Text { id: detailValue; width: parent.width - Style.space(66) - parent.spacing; textFormat: Text.PlainText; color: Qt.alpha(root.foreground, 0.85); font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1); wrapMode: Text.Wrap }
  }

  component StorageToggle: Ui.Toggle {
    width: parent.width
    foreground: root.foreground
    fontFamily: root.uiFontFamily
    titleSize: Style.fontPx(1.083)
    descriptionSize: Style.fontPx(1)
    borderSpec: activeFocus ? Border.controlSpec("focus", foreground, accent) : Border.none()
    opacity: enabled ? 1 : 0.45
    Accessible.role: Accessible.CheckBox
    Accessible.name: label
    Accessible.description: description
    Accessible.checkable: true
    Accessible.checked: checked
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
  }
  component MissedRecordingNote: Column {
    required property var recording
    property bool inSchedules: false
    readonly property var guidance: root.missedGuidance(recording)
    width: parent.width
    spacing: Style.space(4)
    visible: !!guidance
    FieldLabel {
      text: parent.guidance ? (parent.inSchedules ? "Last missed · " + root.shortDateText(parent.recording.plannedStart) + "\n" : "") + parent.guidance.title : ""
      color: Commons.Color.urgent
    }
    Hint { text: parent.guidance ? parent.guidance.detail : "" }
    Radio.FocusButton {
      objectName: "missedRecordingAction"
      visible: !!text
      width: Math.min(implicitWidth, parent.width)
      text: parent.guidance ? root.missedActionLabel(parent.guidance.action, parent.inSchedules) : ""
      enabled: !root.pending && root.radio.ready
      fontSize: Style.fontPx(1)
      horizontalPadding: Style.space(6)
      foreground: root.foreground
      focusable: true
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      onClicked: root.followMissedAction(parent.guidance.action, parent.recording)
    }
  }

  function activate() {
    if (backButton.visible) focusItem(backButton)
    else if (recordingsUnavailable.visible) focusItem(recordingsUnavailable.actionText ? recordingsUnavailable.primaryControl : recordingsUnavailable.secondaryControl)
    else if (tab === "schedules") focusItem(newScheduleButton)
    else if (librarySection === "clips") focusItem(clipsTab)
    else focusItem(emptyLibrary.visible && !hasLibraryFilters ? emptyLibrary.primaryControl : searchField)
  }
  function clearLibraryFilters() {
    searchField.text = ""; searchText = ""; statusFilter = "all"; libraryPage = 0
    confirmation = ""
    if (visible) activate()
  }
  function goBack() {
    if (pending) return
    localError = ""; confirmation = ""
    if (editing) { editing = false; tab = "schedules" }
    else if (storageEditing) { if (settingsTabbed) { back(); return }; storageEditing = false; storageClosed() }
    else if (nowEditing) nowEditing = false
    else { back(); return }
    if (visible) activate()
  }
  Keys.onEscapePressed: event => { event.accepted = true; root.goBack() }
  // Text fields consume their own letters before keys bubble to this view.
  // Keep listening shortcuts available from buttons and the library itself.
  Keys.onPressed: event => {
    if (event.modifiers !== Qt.NoModifier || "p[]gmr".indexOf(event.text.toLowerCase()) < 0 || !event.text) return
    root.playbackShortcut(event.text)
    event.accepted = true
  }
  function focusItem(item) {
    // Hidden editor fields can retain focus. Re-queueing that focus would
    // steal it back from a control the user reaches before the next frame.
    if (root.visible && item.visible && item.activeFocus) { root.ensureVisible(item); return }
    Qt.callLater(function() { if (!root.visible || !item.visible) return; item.forceActiveFocus(); root.ensureVisible(item) })
  }
  function beginEdit(s) {
    if (pending) return
    storageEditing = false; nowEditing = false; tab = "schedules"
    s = s || {}
    scheduleKind = s.kind || "weekly"
    const today = new Date()
    dateField.text = s.date || today.getFullYear() + "-" + String(today.getMonth()+1).padStart(2, "0") + "-" + String(today.getDate()).padStart(2, "0")
    timezoneEditing = false
    editingId = s.id || ""
    editRevision = Number(snapshot.revision) || 0
    stationValue = s.stationId || radio.stationId
    labelField.text = s.label || ""
    days = (s.weekdays || []).slice()
    startField.text = s.startTime || "14:00"
    endField.text = s.endTime || "14:20"
    zoneField.text = s.timezone || snapshot.localTimezone || "UTC"
    scheduleEnabled = s.enabled === undefined ? true : s.enabled
    preRollSeconds = s.id ? Number(s.preRollSeconds || 0) : 30
    postRollSeconds = s.id ? Number(s.postRollSeconds || 0) : 60
    localError = ""; confirmation = ""; editing = true
    focusItem(labelField)
  }
  function submit(serial, kind) {
    if (!serial) { localError = "Recording manager is disconnected. Your changes are preserved."; return }
    pendingSerial = serial; pendingKind = kind; localError = ""
  }
  function save() {
    if (pending) return
    if (scheduleEnabled && editRevision === Number(snapshot.revision)
      && (previewKey !== formKey || previewSerial || !previewText)) {
      if (!previewSerial) previewNext()
      ensureVisible(review)
      return
    }
    submit(radio.upsertSchedule(editRevision, scheduleForm(), true), "schedule")
  }
  function refreshDraft() {
    if (editingId && !(snapshot.schedules || []).some(function(s) { return s.id === root.editingId })) { localError = "This schedule was removed. Create a new schedule to use this draft."; return }
    editRevision = Number(snapshot.revision) || 0
    localError = ""
    invalidateSchedulePreview()
  }
  function scheduleForm() {
    return {id: editingId, stationId: stationValue, label: labelField.text.trim(), kind: scheduleKind, date: scheduleKind === "once" ? dateField.text.trim() : "", weekdays: scheduleKind === "weekly" ? days : [], startTime: startField.text.trim(), endTime: endField.text.trim(), timezone: zoneField.text.trim(), enabled: scheduleEnabled, preRollSeconds: preRollSeconds, postRollSeconds: postRollSeconds}
  }
  function paddingOptions(value) {
    const values = [0, 15, 30, 60, 120, 300, 600]
    if (values.indexOf(value) < 0) { values.push(value); values.sort(function(a,b) { return a-b }) }
    return values.map(function(n) { return {value:String(n), label:n === 0 ? "Off" : n < 60 ? n + " sec" : n % 60 === 0 ? n/60 + " min" : n + " sec"} })
  }
  function previewNext() {
    previewDelay.stop()
    previewKey = formKey
    previewSerial = radio.previewSchedule(scheduleForm())
    previewText = previewSerial ? "Calculating…" : "Recording manager disconnected."
  }
  function invalidateSchedulePreview() {
    previewSerial = 0
    previewKey = ""
    previewText = ""
    previewCaptureText = ""
    preflight = null
    preflightUnavailable = false
    if (editing) previewDelay.restart()
    else previewDelay.stop()
  }
  function toggleDay(day) {
    const d = days.slice(), i = d.indexOf(day)
    if (i < 0) d.push(day); else d.splice(i, 1)
    d.sort(function(a,b) { return a-b }); days = d
  }
  function action(kind, id, revision) {
    if (pending) return
    if (kind === "deleteSchedule" || kind === "deleteRecording") {
      const key = kind + ":" + id
      if (confirmation !== key) { confirmation = key; confirmRevision = revision; return }
      revision = confirmRevision
      confirmation = ""
    }
    submit(radio[kind](revision, id), kind)
  }
  function playItem(id, fromStart) {
    trackPlayback(id, radio.playRecording(id, fromStart === true), false)
  }
  function trackPlayback(id, serial, showPlayer) {
    localError = ""
    playbackId = id
    playbackShowPlayer = showPlayer
    playbackSerial = serial
    if (!playbackSerial) localError = "Recording manager is disconnected."
  }
  function playAt(id, position) {
    trackPlayback(id, radio.playRecordingAt(id, position), true)
  }
  function beginStorage() {
    if (pending) return
    editing = false; nowEditing = false
    if (!available) { localError = "Recording manager is unavailable."; activate(); return }
    storageRevision = Number(snapshot.revision) || 0
    folderField.text = snapshot.settings.folder || ""
    capField.text = String((Number(snapshot.settings.storageCapBytes) || 0) / 1073741824)
    storageDraftFolder = folderField.text; storageDraftCap = capField.text
    storageFeedback = ""
    storageEditing = true; localError = ""; focusItem(storageSection === "alerts" ? recordingAlertsToggle : folderField)
  }
  function focusStorage(section) {
    if (section === "diagnostics") diagnosticsSettings.focusCheck()
    else if (section === "background") focusItem(backgroundRetryButton.visible ? backgroundRetryButton : backgroundRecordingButton)
    else focusItem(folderField)
  }
  function openStorage(section) {
    if (embedded) requestStorage(section || "")
    else { beginStorage(); focusStorage(section) }
  }
  function missedGuidance(recording) {
    if (!recording || recording.status !== "missed") return null
    const reason = String(recording.reason || "")
    if (reason === "library storage cap reached")
      return {title: "Recording library limit reached", detail: "Free space in the Library or raise its limit before the next capture.", action: "storage"}
    if (reason === "free-space reserve reached")
      return {title: "Recording drive was low on space", detail: "Free disk space or choose a folder on a drive with more space.", action: "storage"}
    if (reason === "recording folder is unavailable or unwritable" || reason === "cannot inspect recording free space")
      return {title: "Recording folder was unavailable", detail: "Check that the drive is mounted and writable, or choose another folder.", action: "storage"}
    if (reason === "scheduled interval elapsed while plugin was unavailable" || reason.startsWith("plugin unavailable for more than"))
      return {title: "Recorder unavailable during the capture window", detail: "Keep the computer awake when a capture is due. Background recording can keep capturing through shell restarts.", action: "background"}
    if (reason === "simultaneous recording limit reached")
      return {title: "All recording slots were in use", detail: "Check for overlapping shows and adjust their start, end, or padding times.", action: "schedule"}
    if (reason.startsWith("recording encoder unavailable") || reason.startsWith("recording probe unavailable"))
      return {title: "Recording tools were unavailable", detail: "Check FFmpeg, libopus, and FFprobe before the next capture.", action: "diagnostics"}
    if (reason === "start time does not exist because of a timezone transition" || reason === "end time does not exist or is not after start")
      return {title: "The scheduled time was unavailable", detail: "Check the saved timezone and choose times outside the clock change.", action: "schedule"}
    return {title: "Recording missed", detail: reason || "No reason was saved for this capture.", action: ""}
  }
  function missedActionLabel(action, inSchedules) {
    if (action === "storage") return "Open recording storage"
    if (action === "diagnostics") return "Check recording tools"
    if (action === "background") return backgroundMode === "unavailable" ? "Retry background service" : "Background recording settings"
    if (action === "schedule" && available && !inSchedules) return "Review schedules"
    return ""
  }
  function followMissedAction(action, recording) {
    if (action === "background" && backgroundMode === "unavailable") {
      radio.changeBackgroundRecording("retry")
    } else if (action === "schedule") {
      const rule = sortedSchedules.find(function(s) { return s.id === recording.scheduleId })
      if (rule) beginEdit(rule)
      else { tab = "schedules"; activate() }
    } else {
      openStorage(action)
    }
  }
  function focusNotifications() { focusItem(recordingAlertsToggle) }
  function beginNow() {
    if (pending || !available) return
    editing = false; storageEditing = false; nowEditing = true; tab = "library"
    nowStation = radio.stationId || ""; nowRevision = Number(snapshot.revision) || 0
    durationField.text = "30"; localError = ""; focusItem(durationField)
  }
  function startNow() {
    const value = Number(durationField.text)
    if (!nowStation || !/^\d+$/.test(durationField.text) || value < 1 || value > 720) {
      localError = "Choose a station and a duration from 1 to 720 minutes."; return
    }
    submit(radio.startRecording(nowRevision, nowStation, value), "now")
  }
  function toggleDetails(id) {
    const next = Object.assign({}, expandedRecordings)
    if (next[id]) { delete next[id]; confirmation = "" }
    else next[id] = true
    expandedRecordings = next
  }
  function folderUrl(path) {
    if (!path || path[0] !== "/" || path.indexOf("//") === 0 || path.indexOf("\0") >= 0) return ""
    return "file://" + path.split("/").map(function(part) { return encodeURIComponent(part) }).join("/")
  }
  function pathFromFolderUrl(value) {
    const url = String(value)
    // Only hostless local file URLs are accepted. URL query and fragment
    // delimiters must be percent encoded when they are part of a filename.
    if (url.indexOf("file:///") !== 0 || /[?#]/.test(url)) return ""
    try {
      const path = decodeURIComponent(url.substring(7))
      return folderUrl(path) ? path : ""
    } catch (e) { return "" }
  }
  function saveStorage() {
    const old = snapshot.settings || {}
    submit(radio.recordingSettings(storageRevision, {folder: folderField.text, storageCapBytes: Math.round(Number(capField.text) * 1073741824), freeSpaceReserveBytes: old.freeSpaceReserveBytes, concurrency: old.concurrency}), "settings")
  }
  function timeText(hours, minutes, seconds) {
    const locale = Qt.locale(Commons.I18n.formatLocale)
    return String(hours % 12 || 12).padStart(2, "0") + ":" + String(minutes).padStart(2, "0")
      + (seconds === undefined ? "" : ":" + String(seconds).padStart(2, "0")) + (hours < 12 ? locale.amText : locale.pmText).toUpperCase()
  }
  function scheduleTimeText(value) {
    const parts = /^(\d{2}):(\d{2})$/.exec(String(value || ""))
    return parts ? timeText(Number(parts[1]), Number(parts[2])) : String(value || "")
  }
  function dateText(value, sourceTime, precise) {
    if (!value) return ""
    let d = new Date(value)
    if (isNaN(d.getTime())) return String(value)
    // Schedule occurrences already carry their saved timezone's UTC offset.
    // Read their wall-clock fields in UTC to avoid converting them to the
    // machine timezone (or applying the machine's different DST rules).
    if (sourceTime) d = new Date(String(value).replace(/(?:Z|[+-]\d{2}:\d{2})$/, "Z"))
    const day = sourceTime ? d.getUTCDay() : d.getDay()
    const month = sourceTime ? d.getUTCMonth() : d.getMonth()
    const date = sourceTime ? d.getUTCDate() : d.getDate()
    const year = sourceTime ? d.getUTCFullYear() : d.getFullYear()
    const hours = sourceTime ? d.getUTCHours() : d.getHours()
    const minutes = sourceTime ? d.getUTCMinutes() : d.getMinutes()
    const locale = Qt.locale(Commons.I18n.formatLocale)
    return locale.dayName(day, Locale.ShortFormat) + " " + locale.monthName(month, Locale.ShortFormat)
      + " " + date + " " + year + " " + timeText(hours, minutes, precise ? (sourceTime ? d.getUTCSeconds() : d.getSeconds()) : undefined)
  }
  function recordingRangeText(start, end, ongoing, precise) {
    const a = new Date(start), b = new Date(end)
    if (!start || isNaN(a.getTime())) return "Time unavailable"
    if (!end || isNaN(b.getTime())) return dateText(start, false, precise) + (ongoing ? " · In progress" : " · End time unavailable")
    const sameDay = a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
    return dateText(start, false, precise) + " – " + (sameDay ? timeText(b.getHours(), b.getMinutes(), precise ? b.getSeconds() : undefined) : "\n" + dateText(end, false, precise))
  }

  function shortDateText(value) {
    const date = new Date(value)
    if (!value || isNaN(date.getTime())) return "Date unavailable"
    const locale = Qt.locale(Commons.I18n.formatLocale)
    return locale.dayName(date.getDay(), Locale.ShortFormat) + " " + locale.monthName(date.getMonth(), Locale.ShortFormat)
      + " " + date.getDate() + (date.getFullYear() !== new Date().getFullYear() ? " " + date.getFullYear() : "")
      + " · " + timeText(date.getHours(), date.getMinutes())
  }
  function seconds(value) {
    const number = Number(value)
    return isFinite(number) && number > 0 ? number : 0
  }
  function groupRecordings(records) {
    const groups = {}, order = []
    records.forEach(function(r) {
      const key = r.showId || r.id
      if (!groups[key]) { groups[key] = []; order.push(key) }
      groups[key].push(r)
    })
    return order.map(function(key) {
      const parts = groups[key].slice().sort(function(a, b) {
        const time = function(p) { return Date.parse(p.startedAt || p.plannedStart) || 0 }
        return time(a) - time(b) || String(a.id).localeCompare(String(b.id))
      })
      if (parts.length === 1) return parts[0]
      const playable = parts.filter(function(p) { return p.playable === true })
      let latest = null
      parts.forEach(function(p) {
        if (p.lastPlayedAt && (!latest || Date.parse(p.lastPlayedAt) > Date.parse(latest.lastPlayedAt))) latest = p
      })
      // Older indexes have positions but no last-played/completion metadata.
      if (!latest) playable.forEach(function(p) { if (root.seconds(p.resumePosition) > 0) latest = p })
      let next = null
      if (latest && (latest.playbackCompleted || !latest.playable)) {
        const later = parts.slice(parts.indexOf(latest) + 1)
        next = later.find(function(p) { return p.playable === true }) || (latest.playbackCompleted ? later[0] : null)
      }
      const target = next || (latest && !latest.playbackCompleted ? latest : null) || playable[0] || parts[0]
      return Object.assign({}, parts[0], {
        id: key, parts: parts, resumeId: target.id, resumeNext: !!next,
        playable: playable.length > 0,
        status: parts.some(function(p) { return p.status === "recording" }) ? "recording" : playable.length ? "partial" : parts.some(function(p) { return p.status === "missing" }) ? "missing" : "error",
        durationSeconds: playable.reduce(function(sum, p) { return sum + root.seconds(p.durationSeconds) }, 0),
        bytes: parts.reduce(function(sum, p) { return sum + root.seconds(p.bytes) }, 0)
      })
    })
  }
  function recordingPart(id) {
    return (snapshot.recordings || []).find(function(p) { return p.id === id }) || ({})
  }
  function partProgress(part) {
    const playing = radio.playbackKind === "recording" && radio.recordingId === part.id && radio.wanted
    const position = playing ? seconds(radio.position) : seconds(part.resumePosition)
    return (playing ? (radio.paused ? "Paused · " : "Playing · ") : part.playbackCompleted ? "Finished · " : "")
      + (position > 0 ? radio.clock(position) + " / " : "")
      + (seconds(part.durationSeconds) > 0 ? radio.clock(part.durationSeconds) : "Duration unavailable")
  }
  function recordingStation(recording) {
    return radio.stations.find(function(station) { return station.id === recording.stationId })
      || {name: recording.stationName || "Saved recording", icon: "󰲸"}
  }
  function repeatText(schedule) {
    if (schedule.kind === "once") return "One time · " + schedule.date
    const days = (schedule.weekdays || []).slice().sort(function(a,b) { return a-b })
    if (days.join(",") === "1,2,3,4,5") return "Weekdays"
    if (days.length === 7) return "Every day"
    return days.map(function(day) { return ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"][day] }).join(", ") || "No days selected"
  }
  function occurrenceText(start, end, precise) {
    // Keep saved schedule wall-clock fields, including their timezone offset.
    const wall = function(value) { return new Date(String(value).replace(/(?:Z|[+-]\d{2}:\d{2})$/, "Z")) }
    const a = wall(start), b = wall(end)
    if (isNaN(a.getTime())) return "Time unavailable"
    const locale = Qt.locale(Commons.I18n.formatLocale)
    const day = function(d) { return locale.dayName(d.getUTCDay(), Locale.ShortFormat) + " " + locale.monthName(d.getUTCMonth(), Locale.ShortFormat) + " " + d.getUTCDate() + (d.getUTCFullYear() !== new Date().getFullYear() ? " " + d.getUTCFullYear() : "") }
    return day(a) + " · " + timeText(a.getUTCHours(), a.getUTCMinutes(), precise ? a.getUTCSeconds() : undefined)
      + (isNaN(b.getTime()) ? "" : "–" + (a.getUTCDate() !== b.getUTCDate() || a.getUTCMonth() !== b.getUTCMonth() || a.getUTCFullYear() !== b.getUTCFullYear() ? day(b) + " · " : "") + timeText(b.getUTCHours(), b.getUTCMinutes(), precise ? b.getUTCSeconds() : undefined))
  }
  function durationText() {
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(startField.text) || !/^([01]\d|2[0-3]):[0-5]\d$/.test(endField.text)) return ""
    const minutes = function(value) { return Number(value.slice(0,2))*60 + Number(value.slice(3)) }
    const a = minutes(startField.text), b = minutes(endField.text), span = (b-a+1440)%1440
    if (!span) return "Choose different start and end times."
    if (span > 720) return "Choose a recording up to 12 hours."
    return (span >= 60 ? Math.floor(span/60) + " hr" + (span%60 ? " " + span%60 + " min" : "") : span + " min") + (b < a ? " · Ends the next day" : " recording")
  }
  function sizeText(n) {
    const bytes = Math.max(0, Number(n) || 0)
    if (bytes < 1024) return Math.round(bytes) + " B"
    if (bytes < 1048576) return (bytes / 1024).toFixed(1) + " KiB"
    if (bytes < 1073741824) return (bytes / 1048576).toFixed(1) + " MiB"
    return (bytes / 1073741824).toFixed(2) + " GiB"
  }
  function statusText(value) {
    return ({recording:"Recording", complete:"Complete", partial:"Partial", error:"Failed", missed:"Missed", missing:"Missing"})[value] || String(value || "")
  }
  component LibraryAction: Radio.FocusButton {
    foreground: root.foreground
    focusable: true
    fontSize: Style.fontPx(1)
    horizontalPadding: Style.space(6)
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
  }
  component BookmarkList: Column {
    id: marks
    required property var recording
    spacing: Style.space(4)
    visible: (recording.bookmarks || []).length > 0
    Ui.PanelSeparator { width: parent.width }
    FieldLabel { text: "Bookmarks" }
    Repeater {
      id: bookmarkRows
      model: marks.recording.bookmarks || []
      Flow {
        required property var modelData
        width: marks.width
        spacing: Style.space(6)
        LibraryAction {
          id: bookmarkJump
          text: root.radio.clock(parent.modelData.position) + " · " + parent.modelData.name
          width: Math.min(implicitWidth, parent.width)
          tooltipText: "Play from " + parent.modelData.name
          iconName: "play"
          enabled: marks.recording.playable && root.radio.ready && !root.pending
          onClicked: root.playAt(marks.recording.id, parent.modelData.position)
        }
        LibraryAction {
          text: "Remove"
          Accessible.name: "Remove bookmark " + parent.modelData.name
          enabled: root.available && !root.pending
          onClicked: root.submit(root.radio.removeBookmark(root.snapshot.revision, marks.recording.id, parent.modelData.id), "removeBookmark")
        }
      }
    }
  }
  Connections {
    target: root.radio
    function onClipRevealChanged() {
      const reply = root.radio.clipReveal
      if (!root.revealSerial || !reply || reply.serial !== root.revealSerial) return
      root.revealSerial = 0
      if (!root.visible || root.viewMode !== "library" || root.librarySection !== "clips") return
      root.localError = reply.error || ""
      if (!reply.error) root.clipRevealed()
    }
    function onSchedulePreviewSerialChanged() {
      if (!root.previewSerial || root.radio.schedulePreviewSerial !== root.previewSerial || root.previewKey !== root.formKey) return
      root.previewSerial = 0
      const p = root.radio.schedulePreview || {}
      root.previewText = root.radio.schedulePreviewError || (p.nextStart ? root.occurrenceText(p.nextStart, p.nextEnd) + " · " + p.timezone : (root.scheduleEnabled ? "No upcoming occurrence." : "This schedule is disabled."))
      root.previewCaptureText = !root.radio.schedulePreviewError && p.nextCaptureStart && (root.preRollSeconds || root.postRollSeconds) ? "Captures " + root.occurrenceText(p.nextCaptureStart, p.nextCaptureEnd, true) : ""
      root.preflight = root.radio.schedulePreflight
      root.preflightUnavailable = !!p.nextCaptureStart && !root.preflight
    }
    function onRecordingMutationSerialChanged() {
      if (!root.pendingSerial || root.radio.recordingMutationSerial !== root.pendingSerial) return
      const kind = root.pendingKind
      root.pendingSerial = 0; root.pendingKind = ""
      root.localError = root.radio.recordingError || ""
      if (root.radio.recordingMutationOK) {
        if (kind === "schedule" || kind === "deleteSchedule") {
          root.editing = false
          if (root.visible) root.activate()
        }
        if (kind === "settings") {
          if (root.settingsTabbed) { root.beginStorage(); root.storageFeedback = "Storage saved." }
          else { root.storageEditing = false; root.storageClosed() }
        }
        if (kind === "now") { root.nowEditing = false; root.tab = "library" }
        if (["deleteRecording", "locateClip", "removeClip", "removeBookmark"].indexOf(kind) >= 0 && root.visible && root.viewMode === "library") root.activate()
      }
    }
    function onStatusReceived(serial) {
      if (!root.playbackSerial || serial < root.playbackSerial) return
      if (root.radio.error) {
        root.playbackSerial = 0; root.localError = root.radio.error
      } else if (root.radio.playbackKind === "recording" && root.radio.recordingId === root.playbackId && root.radio.wanted) {
        root.playbackSerial = 0
        if (!root.embedded || root.playbackShowPlayer) root.back()
      }
    }
    function onReadyChanged() {
      if (!root.radio.ready && root.revealSerial) { root.revealSerial = 0; root.localError = "Recording manager disconnected." }
      if (!root.radio.ready && root.previewSerial) { root.previewSerial = 0; root.previewText = "Recording manager disconnected." }
      if (!root.radio.ready && root.playbackSerial) { root.playbackSerial = 0; root.localError = "Recording manager disconnected." }
      if (!root.radio.ready && root.pending) {
        root.pendingSerial = 0; root.pendingKind = ""
        root.localError = "Recording manager disconnected. Your changes are preserved."
      }
    }
  }
  Radio.FocusButton {
    id: backButton
    visible: !root.externalBack && (!root.embedded || root.editing || root.storageEditing || root.nowEditing)
    text: root.editing ? "Schedules" : root.nowEditing ? "Library" : "Back"
    iconName: "left"
    foreground: Qt.alpha(root.foreground, 0.8)
    fontSize: Style.fontPx(1)
    horizontalPadding: Style.space(6)
    focusable: true
    enabled: !root.pending
    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
    onClicked: root.goBack()
  }
  Text {
    width: parent.width
    visible: !root.externalBack
    text: root.storageEditing ? "Recording storage" : root.nowEditing ? "Record now" : root.editing ? (root.editingId ? "Edit schedule" : "New schedule") : root.tab === "schedules" ? "Upcoming recordings" : root.librarySection === "clips" ? "Your clips" : "Your recordings"
    textFormat: Text.PlainText
    color: root.foreground
    font.family: root.uiFontFamily
    font.pixelSize: Style.fontPx(1.5)
    font.weight: Font.DemiBold
  }
  Radio.StateCard {
    id: recordingsUnavailable
    width: parent.width
    visible: !root.available || !!root.snapshot.error
    title: root.available ? "Recording needs attention" : "Recordings unavailable"
    description: root.backgroundMode === "unavailable" ? "Scheduled captures need the background service to reconnect." : root.available ? "Check the details, then review your recording storage settings." : "Yakker can’t load the recording library right now. Return to the player and try again later."
    iconName: "folder"
    iconColor: Commons.Color.urgent
    foreground: root.foreground
    actionText: root.backgroundMode === "unavailable" ? "Retry background service" : root.available && root.viewMode !== "storage" ? "Storage settings" : ""
    actionEnabled: !root.pending && root.radio.ready
    secondaryText: "Return to player"
    secondaryEnabled: !root.pending
    detailText: root.radio.backgroundError || root.snapshot.error || (!root.radio.ready ? "Recording manager disconnected." : "Recording manager unavailable.")
    ensureVisible: root.ensureVisible
    onAction: root.backgroundMode === "unavailable" ? root.radio.changeBackgroundRecording("retry") : root.openStorage()
    onSecondary: root.back()
  }
  Text { id: localErrorText; width: parent.width; visible: root.localError.length > 0; text: root.localError; textFormat: Text.PlainText; color: Commons.Color.urgent; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1); wrapMode: Text.Wrap }
  Text { width: parent.width; visible: root.pending; text: "Working…"; textFormat: Text.PlainText; color: root.foreground; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1) }
  Row { width: parent.width; spacing: Style.space(4); visible: !root.embedded && (root.viewMode === "library" || root.viewMode === "schedules")
    Radio.FocusButton { width: (parent.width-parent.spacing)/2; text: "Library"; selected: root.tab === "library"; foreground: root.foreground; bordered: true; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.tab = "library" }
    Radio.FocusButton { width: (parent.width-parent.spacing)/2; text: "Schedules"; selected: root.tab === "schedules"; foreground: root.foreground; bordered: true; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.tab = "schedules" }
  }
  Column {
    width: parent.width
    spacing: Style.space(12)
    visible: root.viewMode === "schedules"
    Row {
      width: parent.width
      spacing: Style.space(8)
      Hint {
        width: Math.max(0, parent.width - newScheduleButton.width - parent.spacing)
        anchors.verticalCenter: parent.verticalCenter
        text: root.upcomingCount ? root.upcomingCount + (root.upcomingCount === 1 ? " upcoming schedule" : " upcoming schedules") : "Plan a show for later"
      }
      Radio.FocusButton {
        id: newScheduleButton
        text: "New schedule"
        iconName: "plus"
        fontSize: Style.fontPx(1)
        color: Qt.alpha(Commons.Color.accent, 0.12)
        foreground: root.foreground
        focusable: true
        enabled: root.available && !root.pending
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        onClicked: root.beginEdit(null)
      }
    }
    Hint { visible: root.available && !(root.snapshot.schedules || []).length; text: "Record a favorite show once or every week. Your saved shows will appear in Library." }
    Column {
      width: parent.width
      spacing: Style.space(4)
      FieldLabel {
        id: schedulerReadinessLabel
        text: root.schedulerStatus[0]
        color: root.readiness === "ready" ? Commons.Color.accent : root.foreground
      }
      Hint { visible: !!text; text: root.schedulerStatus[1] }
      Hint {
        visible: root.radio.recordingSleepProtection && (root.sleepProtection === "active" || root.sleepProtection === "unavailable")
        text: root.sleepStatus
      }
    }
    Repeater {
      id: scheduleRepeater
      model: scheduleRows
      Column {
        id: scheduleRow
        required property var rowData
        required property int index
        readonly property bool upcoming: rowData.enabled && !!rowData.nextStart
        readonly property bool nextUp: upcoming && index === 0
        width: root.width
        spacing: Style.space(8)
        Ui.PanelSeparator { width: parent.width }
        Item { width: 1; height: Style.space(2) }
        FieldLabel {
          visible: scheduleRow.nextUp || !scheduleRow.rowData.enabled && (scheduleRow.index === 0 || !!root.sortedSchedules[scheduleRow.index-1] && root.sortedSchedules[scheduleRow.index-1].enabled)
          text: scheduleRow.nextUp ? "NEXT UP" : "PAUSED"
          color: scheduleRow.nextUp ? Commons.Color.accent : Qt.alpha(root.foreground, 0.6)
          font.pixelSize: Style.fontPx(0.833)
          font.letterSpacing: Style.space(1)
        }
        Row {
          width: parent.width
          spacing: Style.space(12)
          Radio.StationLogo { width: Style.space(36); height: width; station: root.recordingStation(scheduleRow.rowData); fallbackColor: root.foreground }
          Column {
            width: parent.width - Style.space(36) - parent.spacing
            spacing: Style.space(3)
            Text { id: scheduleTitle; width: parent.width; text: scheduleRow.rowData.label || scheduleRow.rowData.stationName; textFormat: Text.PlainText; color: root.foreground; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.25); font.weight: Font.DemiBold; wrapMode: Text.Wrap }
            Hint { text: scheduleRow.rowData.stationName }
          }
        }
        Text {
          width: parent.width
          text: scheduleRow.upcoming ? root.occurrenceText(scheduleRow.rowData.nextStart, scheduleRow.rowData.nextEnd)
            : scheduleRow.rowData.enabled ? "No upcoming recording" : "Schedule paused"
          textFormat: Text.PlainText
          color: scheduleRow.nextUp ? Commons.Color.accent : root.foreground
          font.family: root.uiFontFamily
          font.pixelSize: Style.fontPx(1.083)
          font.weight: Font.Medium
          wrapMode: Text.Wrap
        }
        Hint { text: root.repeatText(scheduleRow.rowData) + (scheduleRow.upcoming ? "" : " · " + root.scheduleTimeText(scheduleRow.rowData.startTime) + "–" + root.scheduleTimeText(scheduleRow.rowData.endTime)) + " · " + scheduleRow.rowData.timezone }
        Hint { visible: scheduleRow.upcoming && !!(scheduleRow.rowData.preRollSeconds || scheduleRow.rowData.postRollSeconds); text: "Captures " + root.occurrenceText(scheduleRow.rowData.nextCaptureStart, scheduleRow.rowData.nextCaptureEnd, true); font.pixelSize: Style.fontPx(0.917) }
        MissedRecordingNote {
          id: scheduleMissed
          recording: root.latestAttempts[scheduleRow.rowData.id] || null
          inSchedules: true
        }
        Radio.FocusButton {
          id: scheduleEditButton
          text: "Edit schedule"
          fontSize: Style.fontPx(1)
          horizontalPadding: Style.space(6)
          foreground: Qt.alpha(root.foreground, 0.8)
          focusable: true
          enabled: root.available && !root.pending
          onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
          onClicked: root.beginEdit(scheduleRow.rowData)
        }
      }
    }
  }
  Column {
    width: parent.width
    spacing: Style.space(16)
    visible: root.editing
    enabled: !root.pending
    Column {
      width: parent.width; spacing: Style.space(6)
      FieldLabel { text: "Show name" }
      Radio.FocusTextField { id: labelField; width: parent.width; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.167); placeholderText: "Optional · e.g. Morning drive"; Accessible.name: "Show name (optional)"; foreground: root.foreground; maximumLength: 160; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
      FieldLabel { text: "Station" }
      Radio.FocusDropdown { searchable: true; emptyText: "No matching stations"; id: stationPicker; label: "Station"; fontFamily: root.uiFontFamily; width: parent.width; showLabel: false; placeholderText: "Choose station"; value: root.stationValue; options: root.radio.stationOptions; foreground: root.foreground; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onChanged: value => { root.stationValue = value } }
    }
    Ui.PanelSeparator { width: parent.width }
    Column {
      width: parent.width; spacing: Style.space(8)
      FieldLabel { text: "When" }
      Row {
        width: parent.width; spacing: Style.space(4)
        Radio.FocusButton { width: (parent.width-parent.spacing)/2; text: "Every week"; selected: root.scheduleKind === "weekly"; foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.scheduleKind = "weekly" }
        Radio.FocusButton { width: (parent.width-parent.spacing)/2; text: "One time"; selected: root.scheduleKind === "once"; foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.scheduleKind = "once" }
      }
      Column {
        width: parent.width; spacing: Style.space(6); visible: root.scheduleKind === "once"
        FieldLabel { text: "Date · YYYY-MM-DD" }
        Radio.FocusTextField { id: dateField; width: parent.width; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.167); placeholderText: "YYYY-MM-DD"; Accessible.name: "Recording date YYYY-MM-DD"; foreground: root.foreground; maximumLength: 10; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
      }
      Row {
        width: parent.width; spacing: Style.space(2); visible: root.scheduleKind === "weekly"
        Repeater { model: ["Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"]
          Radio.FocusButton { required property int index; required property string modelData; width: (parent.width - parent.spacing * 6) / 7; text: modelData; Accessible.name: ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"][index]; Accessible.checkable: true; Accessible.checked: selected; selected: root.days.indexOf(index) >= 0; foreground: root.foreground; focusable: true; horizontalPadding: 0; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.toggleDay(index) }
        }
      }
      Row {
        width: parent.width; spacing: Style.space(12)
        Column {
          width: (parent.width-parent.spacing)/2; spacing: Style.space(6)
          FieldLabel { text: "Start · 24h" }
          Radio.FocusTextField { id: startField; width: parent.width; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.167); placeholderText: "HH:mm"; Accessible.name: "Start time in 24-hour format"; foreground: root.foreground; maximumLength: 5; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
        }
        Column {
          width: (parent.width-parent.spacing)/2; spacing: Style.space(6)
          FieldLabel { text: "End · 24h" }
          Radio.FocusTextField { id: endField; width: parent.width; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.167); placeholderText: "HH:mm"; Accessible.name: "End time in 24-hour format"; foreground: root.foreground; maximumLength: 5; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
        }
      }
      Hint { text: root.durationText() || "Enter start and end times." }
      Row {
        width: parent.width; spacing: Style.space(12)
        Radio.FocusDropdown { id: startPadding; width: (parent.width-parent.spacing)/2; label: "Start early"; value: String(root.preRollSeconds); options: root.paddingOptions(root.preRollSeconds); foreground: root.foreground; onChanged: value => { root.preRollSeconds = Number(value) }; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
        Radio.FocusDropdown { id: endPadding; width: (parent.width-parent.spacing)/2; label: "End late"; value: String(root.postRollSeconds); options: root.paddingOptions(root.postRollSeconds); foreground: root.foreground; onChanged: value => { root.postRollSeconds = Number(value) }; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
      }
      Hint { text: "Extra time helps keep the beginning and ending. Padding counts toward recording limits."; font.pixelSize: Style.fontPx(0.917) }
      Row {
        width: parent.width; spacing: Style.space(8)
        Hint { width: Math.max(0, parent.width - changeZone.width - parent.spacing); anchors.verticalCenter: parent.verticalCenter; text: zoneField.text }
        Radio.FocusButton { id: changeZone; text: root.timezoneEditing ? "Done" : "Change zone"; fontSize: Style.fontPx(1); horizontalPadding: Style.space(6); foreground: root.foreground; focusable: true; onClicked: { root.timezoneEditing = !root.timezoneEditing; if (root.timezoneEditing) root.focusItem(zoneField) } }
      }
      Radio.FocusTextField { id: zoneField; visible: root.timezoneEditing; width: parent.width; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.167); placeholderText: "e.g. America/New_York"; Accessible.name: "Recording timezone"; foreground: root.foreground; maximumLength: 128; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
    }
    Ui.Toggle {
      id: scheduleEnabledToggle
      width: parent.width
      label: "Schedule enabled"
      description: root.scheduleEnabled ? "Records automatically at the chosen time" : "Keep this schedule paused"
      checked: root.scheduleEnabled
      foreground: root.foreground
      fontFamily: root.uiFontFamily
      titleSize: Style.fontPx(1.083)
      descriptionSize: Style.fontPx(1)
      Accessible.role: Accessible.CheckBox
      Accessible.name: label
      Accessible.checked: checked
      onClicked: root.scheduleEnabled = !root.scheduleEnabled
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
    }
    Rectangle {
      width: parent.width
      implicitHeight: review.implicitHeight + Style.space(20)
      radius: Style.space(8)
      color: Qt.alpha(Commons.Color.accent, 0.07)
      Column {
        id: review
        x: Style.space(10); y: Style.space(10); width: parent.width - Style.space(20); spacing: Style.space(5)
        FieldLabel { text: "Next recording" }
        Hint { text: !root.scheduleEnabled ? "Paused · enable this schedule to record automatically." : root.previewText || (root.previewSerial ? "Checking next recording…" : root.scheduleKind === "weekly" && !root.days.length ? "Choose at least one day." : "Your next recording time will appear here."); color: Qt.alpha(root.foreground, 0.8) }
        Hint { visible: root.scheduleEnabled && !!root.previewCaptureText; text: root.previewCaptureText; color: Qt.alpha(root.foreground, 0.8) }
        Hint {
          visible: root.scheduleEnabled && root.preflightUnavailable
          text: "Conflict and storage checks are temporarily unavailable."
        }
        Hint {
          id: scheduleConflictWarning
          visible: root.scheduleEnabled && !!root.preflight?.conflict
          text: {
            const conflict = root.preflight?.conflict
            if (!conflict) return ""
            const slots = root.preflight.concurrency
            const when = root.occurrenceText(conflict.at, "", true)
            return "Recording conflict · " + when + "\n" + (slots === 1 ? "The recording slot" : "All " + slots + " recording slots")
              + " may be in use by " + conflict.shows.join(", ") + ". Adjust the times or padding to avoid a missed capture."
          }
          color: Commons.Color.urgent
        }
        Hint {
          visible: root.scheduleEnabled && !!root.preflight?.estimatedBytes
          text: visible ? "Estimated audio · " + root.sizeText(root.preflight.estimatedBytes) + " for the next capture" : ""
          color: Qt.alpha(root.foreground, 0.8)
        }
        Hint {
          visible: root.scheduleEnabled && !!root.preflight?.estimatedBytes
          text: {
            const p = root.preflight
            if (!p || !p.estimatedBytes) return ""
            return root.sizeText(p.libraryBytes) + " left under the Library cap"
              + (p.diskChecked ? " · " + root.sizeText(p.diskBytes) + " above the disk reserve" : " · Recording disk space unavailable")
          }
        }
        Hint {
          id: scheduleStorageWarning
          visible: root.scheduleEnabled && !!root.preflight?.estimatedBytes
            && (root.preflight.estimatedBytes > root.preflight.libraryBytes
              || root.preflight.diskChecked && root.preflight.estimatedBytes > root.preflight.diskBytes)
          text: "Current storage may be too low for this capture."
          color: Commons.Color.urgent
        }
      }
    }
    Radio.FocusButton { id: refreshDraftButton; width: parent.width; visible: root.editRevision !== Number(root.snapshot.revision); text: "Refresh and keep this draft"; foreground: root.foreground; focusable: true; enabled: !root.pending; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.refreshDraft() }
    Row {
      width: parent.width; spacing: Style.space(8)
      Radio.FocusButton { id: saveScheduleButton; width: (parent.width-parent.spacing)*0.65; text: root.pending && root.pendingKind === "schedule" ? "Saving…" : root.editingId ? "Save changes" : "Create schedule"; color: Qt.alpha(Commons.Color.accent, 0.16); foreground: root.foreground; focusable: true; enabled: root.available && !root.pending; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.save() }
      Radio.FocusButton { width: (parent.width-parent.spacing)*0.35; text: "Cancel"; foreground: root.foreground; focusable: true; enabled: !root.pending; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.goBack() }
    }
    Radio.FocusButton { id: deleteScheduleButton; visible: !!root.editingId; text: root.confirmation === "deleteSchedule:" + root.editingId ? "Confirm delete schedule" : "Delete schedule"; fontSize: Style.fontPx(1); horizontalPadding: Style.space(6); foreground: Commons.Color.urgent; focusable: true; enabled: root.available && !root.pending; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: root.action("deleteSchedule", root.editingId, root.editRevision) }
  }
  Row {
    width: parent.width
    spacing: Style.space(6)
    visible: root.viewMode === "library"
    LibraryAction {
      width: (parent.width - parent.spacing) / 2
      text: "Recordings"
      selected: root.librarySection === "recordings"
      Accessible.role: Accessible.PageTab
      Accessible.selected: selected
      onClicked: { root.librarySection = "recordings"; root.localError = "" }
    }
    LibraryAction {
      id: clipsTab
      width: (parent.width - parent.spacing) / 2
      text: "Clips"
      selected: root.librarySection === "clips"
      Accessible.role: Accessible.PageTab
      Accessible.selected: selected
      onClicked: { root.librarySection = "clips"; root.localError = "" }
    }
  }
  Column {
    width: parent.width
    spacing: Style.space(12)
    visible: root.viewMode === "library" && root.librarySection === "recordings"
    Row {
      width: parent.width
      spacing: Style.space(8)
      visible: (root.snapshot.recordings || []).length > 0 || root.hasLibraryFilters
      Radio.FocusButton {
        id: libraryRecordButton
        visible: !emptyLibrary.visible || root.hasLibraryFilters
        text: "Record now"
        iconName: "record"
        iconSize: Style.space(16)
        fontSize: Style.fontPx(1)
        foreground: root.foreground
        focusable: true
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        enabled: root.available && !root.pending
        onClicked: root.beginNow()
      }
      Item { width: Math.max(0, parent.width - (libraryRecordButton.visible ? libraryRecordButton.width + parent.spacing : 0) - libraryStorageButton.width - parent.spacing); height: 1 }
      Radio.FocusButton {
        id: libraryStorageButton
        text: "Storage"
        iconName: "folder"
        iconSize: Style.space(16)
        fontSize: Style.fontPx(1)
        foreground: Qt.alpha(root.foreground, 0.8)
        focusable: true
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        enabled: root.available && !root.pending
        onClicked: root.openStorage()
      }
    }
    Grid {
      id: libraryFilters
      width: parent.width
      columns: width < Style.space(340) ? 1 : 2
      columnSpacing: Style.space(8)
      rowSpacing: Style.space(8)
      visible: (root.snapshot.recordings || []).length > 0 || root.hasLibraryFilters
      Radio.FocusTextField {
        id: searchField
        searchField: true
        clearable: true
        width: parent.columns === 1 ? parent.width : parent.width - statusPicker.width - parent.columnSpacing
        font.family: root.uiFontFamily
        font.pixelSize: Style.fontPx(1.167)
        placeholderText: "Search recordings"
        Accessible.name: "Search title or station"
        foreground: root.foreground
        maximumLength: 160
        onTextChanged: root.searchText = text
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      }
      Radio.FocusDropdown {
        id: statusPicker
        label: "Recording status"
        width: parent.columns === 1 ? parent.width : Style.space(132)
        fontFamily: root.uiFontFamily
        showLabel: false
        value: root.statusFilter
        foreground: root.foreground
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        options: [{value:"all", label:"All statuses"}, {value:"recording", label:"Recording"}, {value:"complete", label:"Saved"}, {value:"partial", label:"Partial"}, {value:"error", label:"Failed"}, {value:"missing", label:"Missing"}, {value:"missed", label:"Missed"}]
        onChanged: value => { root.statusFilter = value }
      }
    }
    Radio.StateCard {
      id: emptyLibrary
      width: parent.width
      visible: root.available && !root.snapshot.error && root.filteredRecordings.length === 0
      title: root.hasLibraryFilters ? "No matching recordings" : "No recordings yet"
      description: root.hasLibraryFilters
        ? ((root.snapshot.recordings || []).length ? "Try a different title or station, or clear the search and status filter." : "There are no recordings to search yet. Clear the filters to start your library.")
        : "Record a station now, or schedule a show for later. Your saved audio will appear here."
      iconName: root.hasLibraryFilters ? "search" : "folder"
      foreground: root.foreground
      actionText: root.hasLibraryFilters ? "Clear filters" : "Record now"
      secondaryText: root.hasLibraryFilters ? "" : "New schedule"
      actionEnabled: !root.pending
      secondaryEnabled: !root.pending
      ensureVisible: root.ensureVisible
      onAction: root.hasLibraryFilters ? root.clearLibraryFilters() : root.beginNow()
      onSecondary: root.beginEdit(null)
    }
    Repeater {
      id: libraryRepeater
      model: libraryRows
      Column {
        id: recordRow
        required property var rowData
        readonly property var modelData: rowData
        readonly property bool grouped: !!rowData.parts && rowData.parts.length > 1
        readonly property var parts: grouped ? rowData.parts : [rowData]
        // Keep nested controls alive across progress checkpoints, just like the
        // top-level rows, so an incoming snapshot does not discard Tab focus.
        ListModel { id: partRows; dynamicRoles: true }
        onPartsChanged: if (partRows) root.syncRows(partRows, grouped ? parts : [])
        Component.onCompleted: root.syncRows(partRows, grouped ? parts : [])
        readonly property bool expanded: !!root.expandedRecordings[rowData.id]
        readonly property bool capturing: !grouped && rowData.status === "recording"
        readonly property bool playingHere: root.radio.playbackKind === "recording" && root.radio.wanted && parts.some(function(p) { return p.id === root.radio.recordingId })
        readonly property var selectedPart: grouped ? root.recordingPart(playingHere ? root.radio.recordingId : rowData.resumeId) : rowData
        readonly property int partNumber: grouped ? parts.findIndex(function(p) { return p.id === recordRow.selectedPart.id }) + 1 : 1
        readonly property bool opening: playingHere && !root.radio.paused && root.radio.playbackState !== "playing"
        readonly property real durationSeconds: playingHere && root.seconds(root.radio.duration) > 0 ? root.seconds(root.radio.duration) : root.seconds(selectedPart.durationSeconds)
        readonly property real rawPosition: playingHere ? root.seconds(root.radio.position) : Math.floor(root.seconds(selectedPart.resumePosition))
        readonly property real listeningPosition: durationSeconds > 0 ? Math.min(rawPosition, durationSeconds) : rawPosition
        readonly property bool hasResume: listeningPosition > 0.5 && (durationSeconds === 0 || listeningPosition < durationSeconds - 0.5)
        readonly property string primaryLabel: capturing ? "Stop capture" : opening ? "Opening…" : playingHere && !root.radio.paused ? "Pause"
          : grouped ? (hasResume || rowData.resumeNext || (playingHere && root.radio.paused) ? "Resume" : "Play") + " · Part " + partNumber
          : hasResume ? "Resume · " + root.radio.clock(listeningPosition) : "Play"
        readonly property string progressLabel: grouped ? (playingHere ? "Part " + partNumber + " · " + root.partProgress(selectedPart)
          : selectedPart.status === "recording" ? "Next part is still recording"
          : selectedPart.playable !== true ? "Part " + partNumber + " unavailable · choose another part"
          : "Part " + partNumber + " · " + root.partProgress(selectedPart))
          : (rowData.status !== "complete" && !capturing ? root.statusText(rowData.status) + " · " : "") + (capturing ? "Recording live audio"
          : rowData.playable !== true ? (rowData.status === "missing" ? "File unavailable" : "No playable audio")
          : opening ? "Opening recording…"
          : durationSeconds > 0 ? ((playingHere ? (root.radio.paused ? "Paused · " : "Playing · ") : "")
              + (listeningPosition > 0 || playingHere ? root.radio.clock(listeningPosition) + " / " + root.radio.clock(durationSeconds) + " · " + root.radio.clock(durationSeconds - listeningPosition) + " left" : root.radio.clock(durationSeconds) + " · Not started"))
          : (listeningPosition > 0 ? root.radio.clock(listeningPosition) + " listened · " : "") + "Duration unavailable")
        width: root.width
        spacing: Style.space(8)
        Item { width: 1; height: Style.space(2) }
        Row {
          width: parent.width
          spacing: Style.space(12)
          Radio.StationLogo {
            width: Style.space(40)
            height: width
            station: root.recordingStation(recordRow.rowData)
            fallbackColor: Commons.Color.accent
          }
          Column {
            width: parent.width - Style.space(52)
            spacing: Style.space(3)
            Text {
              id: recordTitle
              width: parent.width
              text: recordRow.rowData.label || recordRow.rowData.stationName || "Saved recording"
              textFormat: Text.PlainText
              color: root.foreground
              font.family: root.uiFontFamily
              font.pixelSize: Style.fontPx(1.25)
              font.weight: Font.DemiBold
              wrapMode: Text.Wrap
            }
            Text { width: parent.width; text: (recordRow.rowData.stationName || "Unknown station") + " · " + root.shortDateText(recordRow.rowData.startedAt || recordRow.rowData.plannedStart); textFormat: Text.PlainText; color: root.foreground; opacity: 0.8; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1); wrapMode: Text.Wrap }
          }
        }
        Column {
          width: parent.width
          spacing: Style.space(6)
          Hint {
            visible: recordRow.grouped
            text: (recordRow.rowData.status === "recording" ? "Recording · " : "Interrupted · ") + recordRow.parts.length + " parts · "
              + (recordRow.rowData.playable ? root.radio.clock(root.seconds(recordRow.rowData.durationSeconds)) + " saved audio" : "Audio unavailable")
          }
          QQC.ProgressBar {
            id: listeningProgress
            width: parent.width
            height: Style.space(3)
            visible: recordRow.selectedPart.playable === true && !recordRow.capturing && recordRow.durationSeconds > 0 && (recordRow.listeningPosition > 0 || recordRow.playingHere)
            from: 0
            to: recordRow.durationSeconds > 0 ? recordRow.durationSeconds : 1
            value: recordRow.listeningPosition
            Accessible.name: "Listening progress for " + (recordRow.rowData.label || recordRow.rowData.stationName)
            Accessible.description: (recordRow.grouped ? "Part " + recordRow.partNumber + " of " + recordRow.parts.length + ": " : "") + root.radio.clock(recordRow.listeningPosition) + " of " + root.radio.clock(recordRow.durationSeconds)
            background: Rectangle { radius: height / 2; color: Qt.alpha(root.foreground, 0.14) }
            contentItem: Item { Rectangle { width: parent.width * listeningProgress.visualPosition; height: parent.height; radius: height / 2; color: Commons.Color.accent } }
          }
          Text { width: parent.width; visible: !libraryMissed.visible; text: recordRow.progressLabel; textFormat: Text.PlainText; color: recordRow.capturing ? Commons.Color.urgent : recordRow.playingHere ? Commons.Color.accent : root.foreground; opacity: recordRow.playingHere || recordRow.capturing ? 1 : 0.8; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1); wrapMode: Text.Wrap }
          MissedRecordingNote { id: libraryMissed; recording: recordRow.grouped ? null : recordRow.rowData }
        }
        Flow {
          width: parent.width
          spacing: Style.space(8)
          Radio.FocusButton {
            id: rowPrimary
            visible: recordRow.capturing || recordRow.selectedPart.playable === true
            text: recordRow.primaryLabel
            iconName: recordRow.capturing ? "stop" : recordRow.playingHere && !root.radio.paused ? "pause" : "play"
            iconSize: Style.space(16)
            fontSize: Style.fontPx(1)
            foreground: recordRow.capturing ? Commons.Color.urgent : Commons.Color.accent
            background: Qt.alpha(foreground, 0.09)
            tooltipText: text + " · " + (recordRow.rowData.label || recordRow.rowData.stationName)
            focusable: true
            enabled: root.radio.ready && !root.pending && !recordRow.opening && (recordRow.capturing ? root.available : recordRow.rowData.playable === true)
            opacity: enabled ? 1 : 0.4
            onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
            onClicked: {
              if (recordRow.capturing) root.action("stopRecording", recordRow.rowData.id, root.snapshot.revision)
              else if (recordRow.playingHere) root.radio.togglePause()
              else root.playItem(recordRow.selectedPart.id, recordRow.durationSeconds > 0 && recordRow.listeningPosition >= recordRow.durationSeconds - 0.5)
            }
          }
          Item { width: Math.max(0, parent.width - (rowPrimary.visible ? rowPrimary.width + parent.spacing : 0) - rowDetails.width - parent.spacing); height: 1; visible: width > 0 }
          Radio.FocusButton {
            id: rowDetails
            text: recordRow.grouped ? (recordRow.expanded ? "Hide parts" : "Parts") : recordRow.expanded ? "Hide details" : "Details"
            fontSize: Style.fontPx(1)
            foreground: Qt.alpha(root.foreground, 0.8)
            focusable: true
            Accessible.checkable: true
            Accessible.checked: recordRow.expanded
            onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
            onClicked: root.toggleDetails(recordRow.rowData.id)
          }
        }
        Rectangle {
          id: recordingMetadata
          width: parent.width
          implicitHeight: (recordRow.grouped ? partsBody.implicitHeight : detailsBody.implicitHeight) + Style.space(24)
          visible: recordRow.expanded
          radius: Style.space(8)
          color: Qt.alpha(root.foreground, 0.035)
          Column {
            id: partsBody
            visible: recordRow.grouped
            x: Style.space(12); y: Style.space(12)
            width: parent.width - Style.space(24)
            spacing: Style.space(12)
            DetailLine { label: "Scheduled"; value: root.recordingRangeText(recordRow.rowData.plannedStart, recordRow.rowData.plannedEnd, false) }
            Hint { text: "Playback continues to the next available part. Each part has its own timeline." }
            Repeater {
              id: partsRepeater
              model: partRows
              Column {
                id: partRow
                required property var rowData
                readonly property var modelData: rowData
                required property int index
                readonly property bool playing: root.radio.playbackKind === "recording" && root.radio.recordingId === modelData.id && root.radio.wanted
                readonly property bool active: modelData.status === "recording"
                readonly property string deleteKey: "deleteRecording:" + modelData.id
                width: partsBody.width
                spacing: Style.space(6)
                Ui.PanelSeparator { width: parent.width }
                Hint { visible: partRow.index > 0; text: "Capture interrupted · gap length unknown"; font.pixelSize: Style.fontPx(0.917) }
                FieldLabel { text: "Part " + (partRow.index + 1) + " · " + root.statusText(partRow.modelData.status) }
                Hint { text: root.recordingRangeText(partRow.modelData.startedAt, partRow.modelData.endedAt, partRow.active); font.pixelSize: Style.fontPx(0.917) }
                Hint { text: partRow.active ? "Recording live audio" : !partRow.modelData.playable ? "Audio unavailable" : root.partProgress(partRow.modelData) }
                MissedRecordingNote { recording: partRow.modelData }
                Hint { visible: !!partRow.modelData.reason && partRow.modelData.status !== "missed"; text: partRow.modelData.reason || ""; font.pixelSize: Style.fontPx(0.917) }
                Hint { visible: root.confirmation === partRow.deleteKey; text: "Delete part " + (partRow.index + 1) + " and its audio file? Other parts are kept."; color: Commons.Color.urgent }
                Flow {
                  width: parent.width
                  spacing: Style.space(8)
                  Radio.FocusButton {
                    id: partPlay
                    visible: partRow.active || partRow.modelData.playable === true
                    text: partRow.active ? "Stop capture" : partRow.playing ? (root.radio.paused ? "Resume" : "Pause") : root.seconds(partRow.modelData.resumePosition) > 0 ? "Resume" : "Play"
                    iconName: partRow.active ? "stop" : partRow.playing && !root.radio.paused ? "pause" : "play"
                    fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
                    foreground: partRow.active ? Commons.Color.urgent : Commons.Color.accent
                    Accessible.name: text + " part " + (partRow.index + 1)
                    focusable: true
                    enabled: root.radio.ready && !root.pending && (!partRow.active || root.available)
                    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                    onClicked: {
                      if (partRow.active) root.action("stopRecording", partRow.modelData.id, root.snapshot.revision)
                      else if (partRow.playing) root.radio.togglePause()
                      else root.playItem(partRow.modelData.id, false)
                    }
                  }
                  Radio.FocusButton {
                    text: "Restart"
                    visible: partRow.modelData.playable === true
                    fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
                    foreground: Qt.alpha(root.foreground, 0.75)
                    Accessible.name: "Play part " + (partRow.index + 1) + " from start"
                    focusable: true; enabled: root.radio.ready && !root.pending
                    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                    onClicked: { root.confirmation = ""; root.playItem(partRow.modelData.id, true) }
                  }
                  Radio.FocusButton {
                    id: partDelete
                    text: root.confirmation === partRow.deleteKey ? "Confirm delete" : "Delete"
                    fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
                    foreground: root.confirmation === partRow.deleteKey ? Commons.Color.urgent : Qt.alpha(root.foreground, 0.65)
                    Accessible.name: text + " part " + (partRow.index + 1)
                    focusable: true; enabled: root.available && !root.pending && !partRow.active
                    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                    onClicked: root.action("deleteRecording", partRow.modelData.id, root.snapshot.revision)
                  }
                  Radio.FocusButton {
                    visible: root.confirmation === partRow.deleteKey
                    text: "Cancel"
                    fontSize: Style.fontPx(1); horizontalPadding: Style.space(6)
                    foreground: Qt.alpha(root.foreground, 0.75)
                    focusable: true; enabled: !root.pending
                    onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                    onClicked: { root.confirmation = ""; root.focusItem(partDelete) }
                  }
                }
                BookmarkList { width: parent.width; recording: partRow.modelData }
              }
            }
          }
          Column {
            id: detailsBody
            visible: !recordRow.grouped
            x: Style.space(12); y: Style.space(12)
            width: parent.width - Style.space(24)
            spacing: Style.space(12)
            Row {
              width: parent.width
              spacing: Style.space(12)
              DetailStat { width: (parent.width - parent.spacing * 2) / 3; label: "Status"; value: root.statusText(recordRow.rowData.status); valueColor: recordRow.capturing || ["error", "missing"].indexOf(recordRow.rowData.status) >= 0 ? Commons.Color.urgent : root.foreground }
              DetailStat { id: detailsDuration; width: (parent.width - parent.spacing * 2) / 3; label: "Duration"; value: recordRow.capturing ? "In progress" : recordRow.durationSeconds > 0 ? root.radio.clock(recordRow.durationSeconds) : "Unknown" }
              DetailStat { width: (parent.width - parent.spacing * 2) / 3; label: "File size"; value: recordRow.rowData.bytes === undefined || recordRow.rowData.bytes === null ? "Unknown" : root.sizeText(recordRow.rowData.bytes) }
            }
            BookmarkList { id: recordingBookmarks; width: parent.width; recording: recordRow.rowData }
            Ui.PanelSeparator { width: parent.width }
            Column {
              width: parent.width
              spacing: Style.space(8)
              DetailLine { id: detailsScheduled; label: "Scheduled"; value: root.recordingRangeText(recordRow.rowData.plannedStart, recordRow.rowData.plannedEnd, false) }
              DetailLine { label: "Capture window"; visible: !!recordRow.rowData.captureStart && (recordRow.rowData.captureStart !== recordRow.rowData.plannedStart || recordRow.rowData.captureEnd !== recordRow.rowData.plannedEnd); value: root.recordingRangeText(recordRow.rowData.captureStart, recordRow.rowData.captureEnd, false, true) }
              DetailLine { id: detailsCaptured; label: "Recorded"; value: recordRow.rowData.startedAt ? root.recordingRangeText(recordRow.rowData.startedAt, recordRow.rowData.endedAt, recordRow.capturing) : ["missed", "error"].indexOf(recordRow.rowData.status) >= 0 ? "No capture started" : "Time unavailable" }
              Hint { text: "Times shown in local time."; font.pixelSize: Style.fontPx(0.833) }
            }
            Column {
              width: parent.width
              spacing: Style.space(4)
              visible: !!recordRow.rowData.reason && recordRow.rowData.status !== "missed"
              FieldLabel { text: "Recording note" }
              Hint { id: detailsReason; text: recordRow.rowData.reason || ""; color: Qt.alpha(root.foreground, 0.8) }
            }
            Hint {
              visible: root.confirmation === "deleteRecording:" + recordRow.rowData.id
              text: "Delete this recording and its audio file?"
              color: Commons.Color.urgent
            }
            Flow {
              width: parent.width
              spacing: Style.space(8)
              Radio.FocusButton {
                id: rowRestart
                visible: recordRow.rowData.playable === true
                text: "Play from start"
                tooltipText: "Restart this recording from the beginning"
                fontSize: Style.fontPx(1)
                horizontalPadding: Style.space(6)
                foreground: Qt.alpha(root.foreground, 0.75)
                focusable: true
                enabled: root.radio.ready && !root.pending
                opacity: enabled ? 1 : 0.4
                onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                onClicked: { root.confirmation = ""; root.playItem(recordRow.rowData.id, true) }
              }
              Radio.FocusButton {
                id: rowDelete
                text: root.confirmation === "deleteRecording:" + recordRow.rowData.id ? "Confirm delete" : "Delete"
                tooltipText: "Delete this recording and its audio file"
                fontSize: Style.fontPx(1)
                horizontalPadding: Style.space(6)
                foreground: root.confirmation === "deleteRecording:" + recordRow.rowData.id ? Commons.Color.urgent : Qt.alpha(root.foreground, 0.65)
                focusable: true
                enabled: root.available && !root.pending && !recordRow.capturing
                opacity: enabled ? 1 : 0.4
                onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                onClicked: { root.action("deleteRecording", recordRow.rowData.id, root.snapshot.revision); if (!root.pending) root.focusItem(rowDelete) }
              }
              Radio.FocusButton {
                id: rowCancelDelete
                visible: root.confirmation === "deleteRecording:" + recordRow.rowData.id
                text: "Cancel"
                fontSize: Style.fontPx(1)
                horizontalPadding: Style.space(6)
                foreground: Qt.alpha(root.foreground, 0.75)
                focusable: true
                enabled: !root.pending
                onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
                onClicked: { root.confirmation = ""; root.focusItem(rowDelete) }
              }
            }
          }
        }
        Item { width: 1; height: Style.space(2) }
        Ui.PanelSeparator { width: parent.width }
      }
    }
    Row { width: parent.width; spacing: Style.space(4); visible: root.libraryPages > 1
      Radio.FocusButton { width: (parent.width-parent.spacing)/2; text: "← Previous"; foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); enabled: root.libraryPage > 0; onClicked: root.libraryPage-- }
      Radio.FocusButton { width: (parent.width-parent.spacing)/2; text: "Next →"; foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); enabled: root.libraryPage + 1 < root.libraryPages; onClicked: root.libraryPage++ }
    }
    Text { width: parent.width; visible: root.libraryPages > 1; text: "Page " + (root.libraryPage + 1) + " of " + root.libraryPages; textFormat: Text.PlainText; color: root.foreground; font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1) }
  }
  Column {
    width: parent.width
    spacing: Style.space(12)
    visible: root.viewMode === "library" && root.librarySection === "clips"
    Radio.FocusTextField {
      id: clipSearchField
      width: parent.width
      visible: (root.snapshot.clips || []).length > 0 || text.length > 0
      searchField: true
      clearable: true
      placeholderText: "Search clips"
      Accessible.name: "Search clips by title, station, or source recording"
      foreground: root.foreground
      maximumLength: 160
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
    }
    Hint {
      visible: !clipRows.count
      text: root.snapshot.libraryError || (root.filteredClips.length === 0 && root.clipQuery ? "No matching clips."
        : root.radio.backgroundRefresh ? "Clips will be available after the background recorder refreshes."
        : "No clips yet. Save a clip from the player to find it here.")
    }
    Repeater {
      id: clipsRepeater
      model: clipRows
      Column {
        id: savedClipRow
        required property var rowData
        readonly property var original: root.recordingPart(rowData.sourceRecordingId)
        readonly property bool playing: root.radio.playingClip && root.radio.wanted && root.radio.recordingId === rowData.id
        width: root.width
        spacing: Style.space(6)
        FieldLabel { text: savedClipRow.rowData.title }
        Hint {
          text: [savedClipRow.rowData.stationName, root.shortDateText(savedClipRow.rowData.createdAt), root.radio.clock(Math.round(savedClipRow.rowData.durationSeconds))].filter(Boolean).join(" · ")
        }
        Hint {
          text: savedClipRow.rowData.sourceRecordingId
            ? "From " + (savedClipRow.rowData.sourceTitle || "source recording") + " · " + root.radio.clock(savedClipRow.rowData.sourceStart)
            : "From live rewind"
        }
        Hint {
          visible: !savedClipRow.rowData.playable
          text: savedClipRow.rowData.canLocate ? "Clip audio is missing or has changed."
            : "Yakker has no fingerprint for this clip. Return the original file to its previous location."
        }
        Hint { visible: !!savedClipRow.rowData.sourceRecordingId && !savedClipRow.original.playable; text: "Original recording unavailable." }
        Flow {
          width: parent.width
          spacing: Style.space(6)
          LibraryAction {
            id: playSavedClip
            text: savedClipRow.playing ? (root.radio.paused ? "Resume" : "Pause") : "Play clip"
            enabled: (savedClipRow.playing || !!savedClipRow.rowData.playable) && root.radio.ready && !root.pending
            onClicked: {
              if (savedClipRow.playing) root.radio.togglePause()
              else root.trackPlayback(savedClipRow.rowData.id, root.radio.playClip(savedClipRow.rowData.id), false)
            }
          }
          LibraryAction {
            id: playOriginal
            text: "Play original here"
            visible: !!savedClipRow.rowData.sourceRecordingId
            enabled: !!savedClipRow.original.playable && root.radio.ready && !root.pending
            onClicked: root.playAt(savedClipRow.rowData.sourceRecordingId, savedClipRow.rowData.sourceStart)
          }
          LibraryAction {
            id: revealSavedClip
            text: "Reveal in folder"
            visible: !!savedClipRow.rowData.playable
            enabled: root.available && !root.pending && !root.revealSerial
            onClicked: {
              root.revealSerial = root.radio.revealClip(savedClipRow.rowData.id)
              root.localError = root.revealSerial ? "" : "Recording manager disconnected. Reopen the player and try again."
            }
          }
          LibraryAction {
            id: locateSavedClip
            text: "Locate file…"
            visible: !savedClipRow.rowData.playable && !!savedClipRow.rowData.canLocate
            enabled: root.available && !root.pending && !root.radio.backgroundRefresh
            onClicked: {
              locateClipDialog.clipId = savedClipRow.rowData.id
              root.localError = ""
              root.presentPicker(locateClipDialog, this)
            }
          }
          LibraryAction {
            text: "Remove from Library"
            tooltipText: "Remove this entry and keep the audio file"
            enabled: root.available && !root.pending
            onClicked: root.submit(root.radio.removeClip(root.snapshot.revision, savedClipRow.rowData.id), "removeClip")
          }
        }
        Ui.PanelSeparator { width: parent.width }
      }
    }
    Row {
      width: parent.width
      spacing: Style.space(6)
      visible: root.clipsPages > 1
      LibraryAction { text: "← Previous"; enabled: root.clipsPage > 0; onClicked: root.clipsPage-- }
      LibraryAction { text: "Next →"; enabled: root.clipsPage + 1 < root.clipsPages; onClicked: root.clipsPage++ }
      Hint { width: implicitWidth; text: (root.clipsPage + 1) + " / " + root.clipsPages }
    }
  }
  Column {
    width: parent.width
    spacing: Style.space(16)
    visible: root.nowEditing
    enabled: !root.pending
    Hint { text: "Save a show while you listen, or record another station in the background." }
    Column {
      width: parent.width; spacing: Style.space(6)
      FieldLabel { text: "Station" }
      Radio.FocusDropdown { searchable: true; emptyText: "No matching stations"; fontFamily: root.uiFontFamily; width: parent.width; showLabel: false; placeholderText: "Choose station"; value: root.nowStation; options: root.radio.stationOptions; foreground: root.foreground; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onChanged: value => { root.nowStation = value } }
    }
    Column {
      width: parent.width; spacing: Style.space(8)
      FieldLabel { text: "Record for" }
      Row {
        width: parent.width; spacing: Style.space(4)
        Repeater { model: [15, 30, 60]; Radio.FocusButton { required property int modelData; width: (parent.width-parent.spacing*2)/3; text: modelData + " min"; selected: Number(durationField.text) === modelData; foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); onClicked: durationField.text = String(modelData) } }
      }
      Row {
        width: parent.width; spacing: Style.space(12)
        Radio.FocusTextField { id: durationField; width: Style.space(88); font.family: root.uiFontFamily; font.pixelSize: Style.fontPx(1.167); placeholderText: "30"; Accessible.name: "Recording duration in minutes"; foreground: root.foreground; maximumLength: 3; inputMethodHints: Qt.ImhDigitsOnly; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this) }
        Hint { width: parent.width - durationField.width - parent.spacing; anchors.verticalCenter: parent.verticalCenter; text: "minutes · up to 12 hours" }
      }
    }
    Hint { text: "Stops automatically. Find the recording and its progress in Library." }
    Radio.FocusButton { id: startNowButton; width: parent.width; text: root.pending && root.pendingKind === "now" ? "Starting…" : "Start recording"; iconName: "record"; color: Qt.alpha(Commons.Color.accent, 0.16); foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); enabled: root.available && !root.pending; onClicked: root.startNow() }
    Radio.FocusButton { width: parent.width; visible: root.nowRevision !== Number(root.snapshot.revision); text: "Refresh and keep this draft"; foreground: root.foreground; focusable: true; onActiveFocusChanged: if (activeFocus) root.ensureVisible(this); enabled: !root.pending; onClicked: { root.nowRevision = Number(root.snapshot.revision) || 0; root.localError = "" } }
  }
  FileDialog {
    id: locateClipDialog
    property string clipId: ""
    title: "Locate clip audio"
    fileMode: FileDialog.OpenFile
    nameFilters: ["Opus audio (*.opus *.OPUS)"]
    onRejected: clipId = ""
    onAccepted: {
      const id = clipId
      clipId = ""
      if (!id || root.pending) return
      const path = root.pathFromFolderUrl(selectedFile)
      if (path) root.submit(root.radio.locateClip(root.snapshot.revision, id, path), "locateClip")
      else root.localError = "Choose a local Opus file for the clip."
    }
  }
  FolderDialog { id: folderDialog; title: "Choose recording folder"; onAccepted: { const path = root.pathFromFolderUrl(selectedFolder); if (path) { folderField.text = path; root.localError = "" } else root.localError = "Choose a local folder." } }
  Column {
    id: storageSettings
    width: parent.width
    spacing: Style.space(18)
    visible: (root.storageEditing || root.settingsTabbed) && root.storageSection === "storage"
    enabled: !root.pending
    Column {
      width: parent.width
      spacing: Style.space(8)
      FieldLabel { text: "Storage"; font.pixelSize: Style.fontPx(1.25) }
      Row {
        width: parent.width
        spacing: Style.space(8)
        Hint { width: (parent.width - parent.spacing) / 2; text: root.sizeText(root.snapshot.usedBytes) + " used"; color: root.foreground }
        Hint { width: (parent.width - parent.spacing) / 2; text: root.sizeText((root.snapshot.settings || {}).storageCapBytes) + " limit"; horizontalAlignment: Text.AlignRight }
      }
      QQC.ProgressBar {
        id: storageUsage
        width: parent.width
        height: Style.space(4)
        visible: root.available && Number((root.snapshot.settings || {}).storageCapBytes) > 0
        from: 0
        to: Math.max(1, Number((root.snapshot.settings || {}).storageCapBytes) || 0)
        value: Math.min(to, Math.max(0, Number(root.snapshot.usedBytes) || 0))
        Accessible.name: "Recording storage usage"
        Accessible.description: root.sizeText(root.snapshot.usedBytes) + " of " + root.sizeText((root.snapshot.settings || {}).storageCapBytes)
        background: Rectangle { radius: height / 2; color: Qt.alpha(root.foreground, 0.14) }
        contentItem: Item { Rectangle { width: parent.width * storageUsage.visualPosition; height: parent.height; radius: height / 2; color: Commons.Color.accent } }
      }
    }
    Column {
      width: parent.width
      spacing: Style.space(6)
      FieldLabel { text: "Save recordings to" }
      Radio.FocusTextField {
        id: folderField
        width: parent.width
        font.family: root.uiFontFamily
        font.pixelSize: Style.fontPx(1.167)
        placeholderText: "Absolute folder path"
        Accessible.name: "Recording folder (absolute path)"
        foreground: root.foreground
        maximumLength: 4096
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      }
      Row {
        width: parent.width
        spacing: Style.space(18)
        Radio.FocusButton {
          id: chooseFolderButton
          text: "Choose folder"
          iconName: "folder"
          iconSize: Style.space(16)
          fontSize: Style.fontPx(1)
          horizontalPadding: Style.space(6)
          foreground: Qt.alpha(root.foreground, 0.8)
          focusable: true
          onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
          onClicked: {
            const url = root.folderUrl(folderField.text)
            if (url) folderDialog.currentFolder = url
            root.presentPicker(folderDialog, chooseFolderButton)
          }
        }
        Radio.FocusButton {
          id: openFolderButton
          text: "Open folder"
          fontSize: Style.fontPx(1)
          horizontalPadding: Style.space(6)
          foreground: Qt.alpha(root.foreground, 0.8)
          focusable: true
          onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
          onClicked: { const url = root.folderUrl(folderField.text); if (!url || !Qt.openUrlExternally(url)) root.localError = "Enter a local absolute folder path to open." }
        }
      }
      Hint { text: "Applies to future recordings. Existing files stay in place." }
    }
    Column {
      width: parent.width
      spacing: Style.space(6)
      FieldLabel { text: "Library limit" }
      Row {
        width: parent.width
        spacing: Style.space(10)
        Radio.FocusTextField {
          id: capField
          width: Style.space(100)
          font.family: root.uiFontFamily
          font.pixelSize: Style.fontPx(1.167)
          placeholderText: "5"
          Accessible.name: "Library limit in GiB"
          foreground: root.foreground
          inputMethodHints: Qt.ImhFormattedNumbersOnly
          onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        }
        Hint { width: parent.width - capField.width - parent.spacing; text: "GiB"; anchors.verticalCenter: parent.verticalCenter }
      }
      Hint { text: "Saved shows are kept when the library is full." }
      Hint { text: "Keeps " + root.sizeText((root.snapshot.settings || {}).freeSpaceReserveBytes) + " free on disk · up to " + ((root.snapshot.settings || {}).concurrency || 3) + " recordings at once" }
    }
    Radio.FocusButton {
      id: refreshStorageButton
      visible: root.storageRevision !== Number(root.snapshot.revision)
      text: "Refresh and keep these settings"
      fontSize: Style.fontPx(1)
      horizontalPadding: Style.space(6)
      foreground: root.foreground
      focusable: true
      onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
      onClicked: { root.storageRevision = Number(root.snapshot.revision) || 0; root.localError = "" }
    }
    Hint { visible: !!root.storageFeedback && !root.storageDirty; text: root.storageFeedback; color: Commons.Color.accent }
    Row {
      width: parent.width
      spacing: Style.space(8)
      Radio.FocusButton {
        id: saveStorageButton
        width: (parent.width - parent.spacing) * 0.65
        text: root.pending && root.pendingKind === "settings" ? "Saving…" : "Save storage"
        color: Qt.alpha(Commons.Color.accent, 0.16)
        foreground: root.foreground
        focusable: true
        opacity: enabled ? 1 : 0.45
        enabled: root.available && !root.pending && (!root.settingsTabbed || root.storageDirty)
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        onClicked: root.saveStorage()
      }
      Radio.FocusButton {
        id: cancelStorageButton
        width: (parent.width - parent.spacing) * 0.35
        text: root.settingsTabbed ? "Reset" : "Cancel"
        foreground: root.foreground
        focusable: true
        opacity: enabled ? 1 : 0.45
        enabled: !root.pending && (!root.settingsTabbed || root.storageDirty)
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        onClicked: root.settingsTabbed ? root.beginStorage() : root.goBack()
      }
    }
    Radio.DiagnosticsCard {
      id: diagnosticsSettings
      width: parent.width
      radio: root.radio
      foreground: root.foreground
      ensureVisible: root.ensureVisible
      pathFromUrl: root.pathFromFolderUrl
      presentPicker: root.presentPicker
      pickerOpen: root.pickerOpen
    }
    Column {
      width: parent.width
      spacing: Style.space(6)
      StorageToggle {
        id: recordingSleepToggle
        label: "Prevent sleep while recording"
        description: root.sleepStatus
        checked: root.radio.recordingSleepProtection
        enabled: root.radio.ready && (root.backgroundMode === "off" || root.backgroundMode === "running")
        onClicked: root.radio.setRecordingSleepProtection(!checked)
      }
      Hint { text: "Applies to active captures. Scheduled recordings cannot wake this computer." }
    }
    Column {
      width: parent.width
      spacing: Style.space(6)
      visible: root.backgroundMode !== ""
      FieldLabel { text: "Background recording" }
      Hint {
        visible: root.backgroundMode !== "changing"
        text: ({
          off: "Keep scheduled and manual captures running through shell restarts while signed in.",
          running: "Service running. Captures continue through shell restarts.",
          unavailable: "The service is enabled but unreachable. Retry it or switch back to shell recording."
        })[root.backgroundMode] || ""
      }
      Hint {
        visible: Number(root.snapshot.activeCount) > 0 && root.backgroundMode !== "unavailable"
        text: "Finish or stop active captures before switching modes."
      }
      Hint {
        visible: !!root.radio.backgroundRefresh
        text: root.radio.backgroundRefresh === "refreshing" ? "Refreshing the background recorder…" : "Background recorder refresh pending. Yakker waits for an idle window."
      }
      Hint { visible: !!root.radio.backgroundError; text: root.radio.backgroundError }
      Radio.FocusButton {
        id: backgroundRecordingButton
        width: Math.min(implicitWidth, parent.width)
        text: root.backgroundMode === "changing" ? "Switching…" : root.backgroundMode === "off" ? "Enable background recording" : "Disable background recording"
        enabled: root.radio.ready && root.backgroundMode !== "changing" && (root.backgroundMode === "unavailable" || Number(root.snapshot.activeCount) === 0)
        foreground: root.foreground
        fontFamily: root.uiFontFamily
        focusable: true
        opacity: enabled ? 1 : 0.45
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        onClicked: root.radio.changeBackgroundRecording(root.backgroundMode === "off" ? "enable" : "disable")
      }
      Radio.FocusButton {
        id: backgroundRetryButton
        width: Math.min(implicitWidth, parent.width)
        text: "Retry background service"
        visible: root.backgroundMode === "unavailable"
        enabled: root.radio.ready
        foreground: root.foreground
        fontFamily: root.uiFontFamily
        focusable: true
        onActiveFocusChanged: if (activeFocus) root.ensureVisible(this)
        onClicked: root.radio.changeBackgroundRecording("retry")
      }
    }
    Radio.MetadataCard {
      id: metadataSettings
      width: parent.width
      radio: root.radio
      foreground: root.foreground
      ensureVisible: root.ensureVisible
      pathFromUrl: root.pathFromFolderUrl
      presentPicker: root.presentPicker
    }
    Radio.BackupCard {
      id: backupSettings
      width: parent.width
      foreground: root.foreground
      ensureVisible: root.ensureVisible
    }
  }
  Column {
    id: notificationSettings
    visible: (root.storageEditing || root.settingsTabbed) && root.storageSection === "alerts"
    width: parent.width
    spacing: Style.space(6)
    FieldLabel { text: "Notifications"; font.pixelSize: Style.fontPx(1.25) }
    Hint { text: "Changes apply immediately." }
    StorageToggle {
      id: recordingAlertsToggle
      label: "Recording alerts"
      description: "Completed shows, missed recordings and problems"
      checked: root.radio.recordingNotifications
      onClicked: root.radio.setRecordingNotifications(!checked)
    }
    StorageToggle {
      id: recordingStartToggle
      label: "When recording starts"
      description: enabled ? "Also notify when a capture begins" : "Turn on recording alerts to enable"
      checked: root.radio.recordingStartNotifications
      enabled: root.radio.recordingNotifications
      onClicked: if (enabled) root.radio.setRecordingStartNotifications(!checked)
    }
  }
}
