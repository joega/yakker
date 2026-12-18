pragma Singleton
import QtQuick
import Quickshell.Io
import "RecordingNotices.js" as RecordingNotices

// One controller per shell engine, shared by every monitor and popup.
Item {
  id: root
  property int clients: 0
  property bool initialized: false
  property int serial: 0
  property int latestIntent: 0
  property int latestStationIntent: 0
  property int latestVolumeIntent: 0
  property int latestMuteIntent: 0
  property bool retiring: false
  property bool pendingPlay: false
  property int helperRestarts: 0
  property bool ready: false
  property string controllerVersion: ""
  property int controllerSerial: 0
  property string updateHold: ""
  property bool updateReady: false
  property string updateError: ""
  property string playbackState: "stopped"
  property bool wanted: false
  property bool paused: false
  property int bufferMinutes: 0
  property bool temporaryBuffer: false
  readonly property bool bufferActive: bufferMinutes > 0 || temporaryBuffer
  property bool dvr: false
  property real position: 0
  property real bufferStart: 0
  property real bufferEnd: 0
  property bool bufferExpired: false
  readonly property real behindLive: Math.max(0, bufferEnd - position)
  readonly property string bufferText: !wanted ? "Buffer starts when you play" : !dvr ? "Building buffer…"
    : (paused ? "Paused · " : behindLive > 3 ? "" : "Live · ")
      + ((paused || behindLive > 3) ? clock(behindLive) + " behind live · " : "")
      + clock(bufferEnd - bufferStart) + " available"
  property string error: ""
  property var recordings: ({available: false, error: "", revision: 0, settings: {}, schedules: [], recordings: [], usedBytes: 0, activeCount: 0})
  property int recordingMutationSerial: 0
  property bool recordingMutationOK: false
  property string recordingError: ""
  property double clipSource: 0
  property bool clipPreview: false
  property bool clipEdgePreview: false
  property string clipPreviewError: ""
  property var clipPlayhead: null
  property var clipReveal: null
  property var clipWaveform: null
  property bool clipWaveBusy: false
  property int clipSaveSerial: 0
  property bool clipBusy: false
  property bool clipSaved: false
  property bool clipInLibrary: false
  property bool playingClip: false
  property string clipError: ""
  property string latestIssue: "none"
  property double latestIssueAt: 0
  property var schedulePreview: ({})
  property var schedulePreflight: null
  property int schedulePreviewSerial: 0
  property string schedulePreviewError: ""
  property string playbackKind: "live"
  property string recordingId: ""
  property string recordingTitle: ""
  property bool continuedRecording: false
  property real duration: 0
  property real playbackSpeed: 1
  property string playbackProgressError: ""
  property int sleepRemaining: 0
  property bool recordingNotifications: true
  property bool recordingStartNotifications: false
  property bool recordingSleepProtection: false
  property string backgroundRecording: ""
  property string backgroundError: ""
  property string backgroundRefresh: ""
  property var noticeState: ({initialized: false, rows: {}, error: ""})
  property var noticeQueue: []
  property string customStationError: ""
  property string customCatalogError: ""
  property int customMutationSerial: 0
  property bool customMutationOK: false
  property string title: ""
  readonly property var noStation: ({id: "", name: "Choose a station", subtitle: "", icon: "󰐹"})
  property var station: noStation
  readonly property bool hasStation: stationId.length > 0 && station.id === stationId
  property var stations: []
  // Saved audio can come from a different station than the selected live one.
  readonly property var playbackStation: {
    if (playbackKind !== "recording") return station
    if (playingClip) {
      const clip = (recordings.clips || []).find(function(item) { return item.id === root.recordingId })
      return {name: clip && clip.stationName ? clip.stationName : "Saved clip", icon: "󰲸"}
    }
    const item = (recordings.recordings || []).find(function(recording) { return recording.id === root.recordingId })
    return stations.find(function(source) { return item && source.id === item.stationId })
      || {name: item ? item.stationName : "Saved recording", icon: "󰲸"}
  }
  property var favoriteIds: []
  readonly property var countryNames: ({US: "United States (US)", CA: "Canada (CA)", GB: "United Kingdom (UK)", IE: "Ireland (IE)"})
  readonly property var stationOptions: {
    const favorites = [], others = []
    for (const item of stations) {
      const favorite = root.favoriteIds.indexOf(item.id) !== -1
      const category = item.category === "sports" ? "Sports" : item.category === "news" ? "News" : ""
      const option = {value: item.id, name: item.name, city: item.city || "", category: item.category || "", categoryLabel: category, favorite: favorite, station: item,
        countryName: ({US:"United States", CA:"Canada", GB:"United Kingdom", IE:"Ireland"})[item.country] || item.country || "",
        label: (favorite ? "♥ " : "") + (item.city ? item.city + " · " : "") + item.name,
        description: [root.countryNames[item.country] || item.country || "", category, item.subtitle || ""].filter(function(part) { return !!part }).join(" · ")}
      if (favorite) favorites.push(option); else others.push(option)
    }
    return favorites.concat(others)
  }
  property int volume: 65
  property bool muted: false
  property int retry: 0
  property int retryDelay: 0
  property int playerPid: 0
  property string stationId: ""
  property string mprisPlugin: ""
  property int pendingVolume: -1
  readonly property bool playbackPaused: wanted && paused && playbackState === "paused"
  readonly property bool playbackStopped: !wanted && playbackState === "stopped"
  readonly property string statusText: playbackState === "playing" ? (playbackKind === "recording" ? (playingClip ? "Playing clip" : "Playing recording") : (dvr && behindLive > 3 ? "Delayed · " + clock(behindLive) : "Live"))
    : playbackPaused ? (playbackKind === "recording" ? (playingClip ? "Clip paused" : "Recording paused") : "Paused · buffering")
    : playbackState === "connecting" ? "Connecting…"
    : playbackState === "retrying" ? "Reconnecting in " + retryDelay + "s · attempt " + retry + "/5"
    : playbackState === "error" ? "Unable to play" : playbackKind === "recording" ? "Recording stopped" : !hasStation ? "Choose a station to start listening" : "Listening stopped"
  readonly property string playbackDetail: playbackStopped ? (playbackKind === "recording" ? "Position saved · Resume from Library"
      : hasStation ? "Stream disconnected · Replay cleared" : "Choose a station, then press Play")
    : playbackPaused ? (playbackKind === "recording" ? "Position saved · Resume when ready"
      : bufferExpired ? "Stream stays connected · Earlier audio expired" : "Stream stays connected · Resume keeps your place") : ""
  signal preferencesChanged(int volume, bool muted, string stationId, int bufferMinutes)
  signal favoritesUpdated()
  signal statusReceived(int serial)

  function noteIssue(category) {
    latestIssue = category
    latestIssueAt = Date.now()
  }

  function normalizeFavorites(value) {
    if (!Array.isArray(value)) return []
    const result = []
    for (const id of value) {
      if (typeof id === "string" && /^[A-Za-z0-9_-]{1,128}$/.test(id) && result.indexOf(id) === -1) result.push(id)
      if (result.length >= 1000) break
    }
    return result
  }
  function toggleFavorite(id) {
    if (!stations.some(function(station) { return station.id === id })) return
    const next = favoriteIds.slice()
    const index = next.indexOf(id)
    if (index < 0) {
      if (next.length >= 1000) return
      next.push(id)
    } else next.splice(index, 1)
    favoriteIds = next
    favoritesUpdated()
  }

  function clock(seconds) {
    const value = Math.max(0, Math.floor(seconds))
    return Math.floor(value / 60) + ":" + (value % 60 < 10 ? "0" : "") + (value % 60)
  }

  function acquire(settings) {
    clients++
    helperRetry.stop()
    retire.stop()
    shutdownGuard.stop()
    if (!initialized) {
      initialized = true
      const v = Number(settings.volume === undefined ? 65 : settings.volume)
      volume = isFinite(v) ? Math.max(0, Math.min(100, Math.round(v))) : 65
      muted = settings.muted === true
    }
    configureSettings(settings)
    if (!helper.running) helper.running = true
    else configure()
  }
  function release() {
    clients = Math.max(0, clients - 1)
    if (!clients) retire.restart()
  }
  function send(command) {
    if (!ready || !helper.running) return 0
    command.serial = ++serial
    if (["play", "stop", "pause", "seek", "skip", "live", "playRecording", "playClip", "seekRecording", "speed", "sleepTimer"].indexOf(command.action) >= 0) latestIntent = serial
    if (command.action === "configure") latestStationIntent = serial
    if (command.action === "volume") latestVolumeIntent = serial
    if (command.action === "mute") latestMuteIntent = serial
    helper.write(JSON.stringify(command) + "\n")
    return command.serial
  }
  function configureSettings(settings) {
    const protect = settings.recordingSleepProtection === true
    if ((backgroundRecording === "" || backgroundRecording === "off") && recordingSleepProtection !== protect) {
      recordingSleepProtection = protect
      send({action: "initialRecordingSleepProtection", enabled: protect})
    }
    favoriteIds = normalizeFavorites(settings.favorites)
    recordingNotifications = settings.recordingNotifications !== false
    recordingStartNotifications = settings.recordingStartNotifications === true
    if (!recordingNotifications) noticeQueue = []
    else if (!recordingStartNotifications) noticeQueue = noticeQueue.filter(function(notice) { return notice.kind !== "start" })
    const selected = String(settings.stationId || "")
    const mpris = String(settings.mprisPlugin || "")
    const minutes = [0,5,15,30].indexOf(Number(settings.bufferMinutes)) >= 0 ? Number(settings.bufferMinutes) : 0
    if (stationId === selected && mprisPlugin === mpris && bufferMinutes === minutes) return
    stationId = selected
    mprisPlugin = mpris
    bufferMinutes = minutes
    configure()
  }
  function configure() {
    send({action: "configure", incrementalLibrary: true, stationId: stationId, mprisPlugin: mprisPlugin, bufferMinutes: bufferMinutes})
  }
  function selectStation(id) {
    if (id === stationId) { if (playbackKind === "recording") goLive(); return }
    for (let i = 0; i < stations.length; i++) {
      if (stations[i].id !== id) continue
      stationId = id
      station = stations[i]
      title = ""
      error = ""
      playbackState = wanted ? "connecting" : "stopped"
      configure()
      preferencesChanged(volume, muted, stationId, bufferMinutes)
      return
    }
  }
  function play() {
    if (!hasStation && !(playbackKind === "recording" && wanted)) return
    helperRetry.stop()
    helperRestarts = 0
    wanted = true
    if (!ready || !helper.running) {
      pendingPlay = true
      if (!helper.running) helper.running = true
      return
    }
    send({action: "play"})
  }
  function stop() { pendingPlay = false; wanted = false; send({action: "stop"}) }
  function togglePlayback() { wanted ? stop() : play() }
  function togglePause() { if (wanted) send({action: paused ? "play" : "pause"}) }
  function skip(seconds) { if (dvr || (playbackKind === "recording" && wanted)) send({action: "skip", value: seconds}) }
  function seek(seconds) { if (dvr) send({action: "seek", value: seconds}) }
  function goLive() { send({action: "live"}) }
  function setBufferMinutes(minutes) {
    if ([0,5,15,30].indexOf(minutes) < 0 || minutes === bufferMinutes) return
    bufferMinutes = minutes
    dvr = false
    paused = false
    position = 0; bufferStart = 0; bufferEnd = 0; bufferExpired = false
    playbackState = wanted ? "connecting" : "stopped"
    configure()
    preferencesChanged(volume, muted, stationId, bufferMinutes)
  }
  function setVolume(value) {
    pendingVolume = Math.max(0, Math.min(100, Math.round(value)))
    volumeFlush.restart()
  }
  function metadataCommand(action, values) {
    return send(Object.assign({action:action,revision:Number(recordings.revision)||0},values||{}))
  }
  function commitVolume(value) {
    volumeFlush.stop()
    pendingVolume = -1
    volume = Math.max(0, Math.min(100, Math.round(value)))
    send({action: "volume", value: volume})
    preferencesChanged(volume, muted, stationId, bufferMinutes)
  }
  function toggleMute() {
    muted = !muted
    send({action: "mute", value: muted})
    preferencesChanged(volume, muted, stationId, bufferMinutes)
  }
  function recordingSettings(revision, settings) { return send({action: "recordingSettings", revision: revision, settings: settings}) }
  function upsertSchedule(revision, schedule, refreshStation) { return send({action: "upsertSchedule", revision: revision, schedule: schedule, refreshStation: refreshStation === true}) }
  function previewSchedule(schedule) { return send({action: "previewSchedule", schedule: schedule}) }
  function deleteSchedule(revision, id) { return send({action: "deleteSchedule", revision: revision, id: id}) }
  function stopRecording(revision, id) { return send({action: "stopRecording", revision: revision, id: id}) }
  function deleteRecording(revision, id) { return send({action: "deleteRecording", revision: revision, id: id}) }
  function locateClip(revision, id, path) { return send({action: "locateClip", revision: revision, id: id, path: path}) }
  function removeClip(revision, id) { return send({action: "removeClip", revision: revision, id: id}) }
  function addBookmark(id, name, position) { return send({action: "addBookmark", revision: Number(recordings.revision) || 0, id: id, bookmark: {name: name, position: position}}) }
  function removeBookmark(revision, id, bookmarkId) { return send({action: "removeBookmark", revision: revision, id: id, bookmark: {id: bookmarkId}}) }
  function startRecording(revision, stationId, durationMinutes) { return send({action: "startRecording", revision: revision, stationId: stationId, durationMinutes: durationMinutes}) }
  function playRecording(id, fromStart) { return send({action: "playRecording", id: id, fromStart: fromStart === true}) }
  function playRecordingAt(id, position) { return send({action: "playRecording", id: id, position: position}) }
  function playClip(id) { return send({action: "playClip", id: id}) }
  function revealClip(id) { return send({action: "revealClip", id: id}) }
  function seekRecording(value) { return send({action: "seekRecording", value: value}) }
  function previewClip(source, start, end) { return send({action: "previewClip", source: source, start: start, end: end}) }
  function previewClipEdge(source, position) { return send({action: "previewClipEdge", source: source, position: position}) }
  function readClipPlayhead(source) { return send({action: "clipPlayhead", source: source}) }
  function readClipWaveform(source, position) { return send({action: "clipWaveform", source: source, position: position}) }
  function stopClipPreview() { return send({action: "stopClipPreview"}) }
  function saveClip(source, start, end, path) { return send({action: "saveClip", source: source, start: start, end: end, path: path}) }
  function setPlaybackSpeed(value) { return send({action: "speed", value: value}) }
  function setSleepTimer(minutes) { return send({action: "sleepTimer", minutes: minutes}) }
  function setRecordingNotifications(value) {
    recordingNotifications = value === true
    if (!recordingNotifications) noticeQueue = []
    preferencesChanged(volume, muted, stationId, bufferMinutes)
  }
  function setRecordingStartNotifications(value) {
    recordingStartNotifications = value === true
    if (!recordingStartNotifications) noticeQueue = noticeQueue.filter(function(notice) { return notice.kind !== "start" })
    preferencesChanged(volume, muted, stationId, bufferMinutes)
  }
  function setRecordingSleepProtection(value) {
    if (backgroundRecording === "off") {
      recordingSleepProtection = value === true
      preferencesChanged(volume, muted, stationId, bufferMinutes)
    }
    send({action: "recordingSleepProtection", enabled: value === true})
  }
  function changeBackgroundRecording(operation) {
    send({action: "backgroundRecording", operation: operation})
  }
  function observeRecordings(snapshot) {
    const result = RecordingNotices.update(noticeState, snapshot, recordingNotifications, recordingStartNotifications, backgroundRecording === "unavailable")
    if (result.failed) noteIssue("recording")
    noticeState = result.state
    noticeQueue = noticeQueue.concat(result.notices).slice(-20)
    pumpNotice()
  }
  function pumpNotice() {
    if (!recordingNotifications) { noticeQueue = []; return }
    if (notifier.running || !noticeQueue.length) return
    const queue = noticeQueue.slice(), notice = queue.shift()
    noticeQueue = queue
    notifier.command = ["notify-send", "--app-name=Yakker", "--icon=audio-radio", "--",
                        notice.title, RecordingNotices.escapeMarkup(notice.body)]
    notifier.running = true
    noticeTimeout.restart()
  }
  Process {
    id: notifier
    onExited: { noticeTimeout.stop(); Qt.callLater(root.pumpNotice) }
  }
  Timer {
    id: noticeTimeout
    interval: 5000
    onTriggered: { notifier.running = false; Qt.callLater(root.pumpNotice) }
  }
  function saveCustomStation(station) {
    if (!ready || !helper.running) { customStationError = "Station manager is unavailable. Try again when Yakker reconnects."; return 0 }
    customStationError = ""
    return send({action: "upsertStation", station: station})
  }
  function deleteCustomStation(id) {
    if (!ready || !helper.running) { customStationError = "Station manager is unavailable. Try again when Yakker reconnects."; return 0 }
    customStationError = ""
    return send({action: "deleteStation", stationId: id})
  }

  Timer {
    id: volumeFlush
    interval: 60
    onTriggered: {
      root.send({action: "volume", value: root.pendingVolume})
      root.pendingVolume = -1
    }
  }
  Timer {
    id: retire
    interval: 1000
    onTriggered: {
      helperRetry.stop()
      root.volumeFlushStop()
      root.retiring = true
      root.send({action: "quit"})
      shutdownGuard.restart()
    }
  }
  function volumeFlushStop() { volumeFlush.stop(); pendingVolume = -1 }
  Timer {
    id: helperRetry
    interval: Math.min(8000, 1000 * Math.pow(2, Math.max(0, root.helperRestarts - 1)))
    onTriggered: if (root.clients > 0 && !helper.running) helper.running = true
  }
  Timer {
    id: helperStable
    interval: 60000
    onTriggered: if (root.ready && helper.running) root.helperRestarts = 0
  }
  Timer {
    id: shutdownGuard
    interval: 25000
    onTriggered: if (root.clients === 0) helper.running = false
  }
  Process {
    id: helper
    command: [decodeURIComponent(Qt.resolvedUrl("yakker-controller").toString().replace(/^file:\/\//, ""))]
    stdinEnabled: true
    onStarted: {
      helperStable.restart()
      root.retiring = false
      root.ready = true
      root.customCatalogError = ""
      root.configure()
      if (root.recordingSleepProtection) root.send({action: "initialRecordingSleepProtection", enabled: true})
      root.send({action: "volume", value: root.volume})
      root.send({action: "mute", value: root.muted})
      if (root.pendingPlay) { root.pendingPlay = false; root.send({action: "play"}) }
    }
    stdout: SplitParser {
      onRead: data => {
        try {
          const next = JSON.parse(data)
          root.controllerVersion = String(next.version || "")
          root.controllerSerial = Number(next.serial) || 0
          root.updateHold = String(next.updateHold || "")
          root.updateReady = next.updateReady === true
          root.updateError = String(next.updateError || "")
          root.clipSource = Number(next.clipSource) || 0
          root.clipPreview = next.clipPreview === true
          root.clipEdgePreview = next.clipEdgePreview === true
          root.clipPreviewError = String(next.clipPreviewError || "")
          if (next.clipPlayhead?.serial !== root.clipPlayhead?.serial) root.clipPlayhead = next.clipPlayhead || null
          if (next.clipReveal?.serial !== root.clipReveal?.serial) root.clipReveal = next.clipReveal || null
          if (next.clipWaveform?.serial !== root.clipWaveform?.serial) root.clipWaveform = next.clipWaveform || null
          root.clipWaveBusy = next.clipWaveBusy === true
          root.clipSaveSerial = Number(next.clipSaveSerial) || 0
          root.clipBusy = next.clipBusy === true
          root.clipSaved = next.clipSaved === true
          root.clipInLibrary = next.clipInLibrary === true
          root.clipError = String(next.clipError || "")
          const previousBackground = root.backgroundRecording
          root.backgroundRecording = String(next.backgroundRecording || "")
          root.backgroundError = String(next.backgroundError || "")
          root.backgroundRefresh = String(next.backgroundRefresh || "")
          if (next.recordings && typeof next.recordings === "object") {
            root.recordings = next.recordings
            if (root.backgroundRecording === "running" || root.backgroundRecording === "off" && previousBackground && previousBackground !== "off") {
              const protect = next.recordings.sleepProtectionEnabled === true
              if (protect !== root.recordingSleepProtection) {
                root.recordingSleepProtection = protect
                root.preferencesChanged(root.volume, root.muted, root.stationId, root.bufferMinutes)
              }
            }
            root.observeRecordings(next.recordings)
          }
          if (typeof next.schedulePreviewSerial === "number" && next.schedulePreviewSerial > root.schedulePreviewSerial) {
            root.schedulePreview = next.schedulePreview || ({})
            root.schedulePreflight = next.schedulePreflight || null
            root.schedulePreviewError = next.schedulePreviewError || ""
            root.schedulePreviewSerial = next.schedulePreviewSerial
          }
          if (typeof next.recordingMutationSerial === "number" && next.recordingMutationSerial > root.recordingMutationSerial) {
            root.recordingMutationOK = next.recordingMutationOK === true
            root.recordingError = next.recordingError || ""
            if (!root.recordingMutationOK) root.noteIssue("recording")
            root.recordingMutationSerial = next.recordingMutationSerial
          }
          if (Array.isArray(next.stations)) root.stations = next.stations
          if (typeof next.customStationError === "string") root.customStationError = next.customStationError
          if (!next.customMutationSerial && typeof next.customStationError === "string") root.customCatalogError = next.customStationError
          if (typeof next.customMutationSerial === "number" && next.customMutationSerial > root.customMutationSerial) {
            root.customMutationOK = next.customMutationOK === true
            root.customMutationSerial = next.customMutationSerial
          }
          if ((next.serial || 0) >= Math.max(root.latestIntent, root.latestStationIntent)) {
            if (next.error && (root.error !== next.error || root.playbackState !== next.state)) root.noteIssue("playback")
            root.playbackState = next.state || "error"
            root.wanted = next.wanted === true
            root.paused = next.paused === true
            root.temporaryBuffer = next.temporaryBuffer === true
            root.dvr = next.dvr === true
            root.playbackKind = next.playbackKind || "live"
            root.recordingId = next.recordingId || ""
            root.playingClip = next.playingClip === true
            root.recordingTitle = next.recordingTitle || ""
            root.continuedRecording = next.continuedRecording === true
            root.duration = Number(next.duration) || 0
            root.playbackSpeed = Number(next.playbackSpeed) || 1
            root.playbackProgressError = String(next.playbackProgressError || "")
            root.sleepRemaining = Math.max(0, Number(next.sleepRemaining) || 0)
            root.position = Number(next.position) || 0
            root.bufferStart = Number(next.bufferStart) || 0
            root.bufferEnd = Number(next.bufferEnd) || 0
            root.bufferExpired = next.bufferExpired === true
            if ([0,5,15,30].indexOf(next.bufferMinutes) >= 0) root.bufferMinutes = next.bufferMinutes
            root.error = next.error || ""
            root.title = next.title || ""
            const selectedStation = next.station && next.station.id ? next.station : root.noStation
            const changedStation = root.stationId !== selectedStation.id
            root.station = selectedStation
            root.stationId = selectedStation.id
            if (changedStation) root.preferencesChanged(root.volume, root.muted, root.stationId, root.bufferMinutes)
            root.retry = next.retry || 0
            root.retryDelay = next.retryDelay || 0
            root.playerPid = next.playerPid || 0
            root.statusReceived(Number(next.serial) || 0)
          }
          if ((next.serial || 0) >= root.latestVolumeIntent && typeof next.volume === "number") root.volume = next.volume
          if ((next.serial || 0) >= root.latestMuteIntent && typeof next.muted === "boolean") root.muted = next.muted
        } catch (e) { console.warn("Yakker: invalid helper response: " + e) }
      }
    }
    stderr: SplitParser { onRead: data => console.warn("Yakker: " + data) }
    onExited: exitCode => {
      helperStable.stop()
      root.ready = false
      root.wanted = false
      root.continuedRecording = false
      root.paused = false
      root.temporaryBuffer = false
      root.dvr = false
      root.clipSource = 0
      root.clipPreview = false
      root.clipEdgePreview = false
      root.clipPlayhead = null
      root.clipReveal = null
      root.clipWaveform = null
      root.clipWaveBusy = false
      root.clipBusy = false
      root.recordings = Object.assign({}, root.recordings, {available: false, activeCount: 0, error: "Recording manager disconnected."})
      if (!root.retiring && root.clients > 0) root.observeRecordings(root.recordings)
      root.playerPid = 0
      root.sleepRemaining = 0
      root.playbackSpeed = 1
      root.playbackState = root.clients ? "error" : "stopped"
      if (root.clients && !root.error) root.error = "Yakker controller exited (" + exitCode + "). Press Retry."
      if (!root.retiring && root.clients > 0) root.noteIssue("controller")
      shutdownGuard.stop()
      if (root.retiring && root.clients) Qt.callLater(function() { helper.running = true })
      else if (root.clients > 0 && root.helperRestarts < 5) { root.helperRestarts++; helperRetry.restart() }
      root.retiring = false
    }
  }
}
