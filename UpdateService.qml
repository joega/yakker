pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import "." as Radio

// One persisted check deadline and detached installer, shared by every monitor.
Item {
  id: root
  property int clients: 0
  property var backups: ({available:false,count:0,bytes:0,removable:0,protected:0,preserved:0,removed:0,message:""})
  property bool backupBusy: false
  property string backupBuffer: ""
  property bool startupCleanupPending: true
  property bool startupBackupQuery: false
  function refreshBackups() { runBackups("--backups") }
  function pruneBackups() { runBackups("--prune-backups") }
  function runBackups(action) {
    if (backupQuery.running || updating || betaBusy) return
    backupBusy = true; backupBuffer = ""
    startupBackupQuery = action === "--startup-backups"
    backupQuery.command = [executable,"update",action]
    backupQuery.running = true
  }
  Timer {
    interval: 1000
    running: root.clients > 0 && root.startupCleanupPending && !root.betaBusy && !root.updating && !root.backupBusy
      && Radio.RadioService.ready && Radio.RadioService.controllerVersion === root.status.installed
    repeat: true
    onTriggered: root.runBackups("--startup-backups")
  }
  Process {
    id: backupQuery
    stdout: SplitParser {
      onRead: data => {
        if (root.backupBuffer.length + data.length > 8192) { backupQuery.running = false; root.backupBuffer = ""; return }
        root.backupBuffer += data
      }
    }
    onExited: (code, exitStatus) => {
      root.backupBusy = false
      try {
        const value = JSON.parse(root.backupBuffer)
        if (!value || typeof value.count !== "number" || typeof value.bytes !== "number") throw new Error("Invalid backup summary")
        root.backups = value
        if (root.startupBackupQuery) root.startupCleanupPending = value.retry === true
      } catch(e) {
        root.backups = {available:false,message:"Backup information could not be read. Try Refresh."}
        if (root.startupBackupQuery) root.startupCleanupPending = false
      }
      root.backupBuffer = ""
    }
  }
  property var status: ({state:"idle",installed:"",available:"",message:"Check for a newer Yakker release.",automatic:true})
  property double latestIssueAt: 0
  property string lastIssueKey: ""
  onStatusChanged: {
    const failure = status.state === "failed" || status.state === "rolled_back"
    const key = failure ? status.state + ":" + Number(status.checkedAt || 0) : ""
    if (key && lastIssueKey !== key) latestIssueAt = Date.now()
    lastIssueKey = key
  }
  property bool checking: false
  property bool starting: false
  property bool recoveryAttempted: false
  property double startedAt: 0
  readonly property bool updating: starting || ["downloading","verifying","restarting"].indexOf(status.state) >= 0
  readonly property bool available: !!status.available && ["available","failed","rolled_back"].indexOf(status.state) >= 0
  readonly property string executable: decodeURIComponent(Qt.resolvedUrl("yakker").toString().replace(/^file:\/\//, ""))
  function acquire() {
    clients++
    if (clients === 1) {
      runBeta("status")
      run("--automatic")
    }
  }
  function release() { clients = Math.max(0,clients-1) }
  function run(action) {
    if (query.running || (betaBusy && betaAction !== "status")) return
    checking = action === "--check" || action === "--automatic"
    buffer = ""
    query.command = [executable,"update",action]
    query.running = true
  }
  function check() { if (!updating) { recoveryAttempted = false; run("--check") } }
  function automatic(enabled) { if (!updating) run(enabled ? "--enable-automatic" : "--disable-automatic") }
  function install() {
    if (!available || updating || checking || betaBusy) return
    starting = true; startedAt = Date.now()
    Quickshell.execDetached([executable,"update","--apply"])
  }
  property string buffer: ""
  Timer {
    interval: root.updating ? 1000 : 60000
    running: root.clients > 0
    repeat: true
    onTriggered: root.run(root.updating ? "--status" : "--automatic")
  }
  Process {
    id: query
    stdout: SplitParser {
      onRead: data => {
        if (root.buffer.length + data.length > 32768) { query.running = false; root.buffer = ""; return }
        root.buffer += data
      }
    }
    onExited: (code, exitStatus) => {
      root.checking = false
      try {
        const value = JSON.parse(root.buffer)
        if (value && typeof value.state === "string" && typeof value.message === "string" && value.message.length <= 512) {
          root.status = value
          if (["downloading","verifying","restarting","updated","rolled_back","failed"].indexOf(value.state) >= 0) root.starting = false
          if (root.clients > 0 && value.recoveryNeeded === true && !root.starting && !root.recoveryAttempted) {
            root.recoveryAttempted = true
            root.starting = true; root.startedAt = Date.now()
            Quickshell.execDetached([root.executable,"update","--recover"])
          }
        }
      } catch(e) {
        root.status = Object.assign({},root.status,{state:"failed",message:"The update helper did not respond. Reinstall the current release and try again."})
        root.starting = false
      }
      if (root.starting && Date.now()-root.startedAt > 15000) {
        root.starting = false
        root.status = Object.assign({},root.status,{state:"failed",message:"The updater did not start. Check for updates and try again."})
      }
      root.buffer = ""
      Qt.callLater(root.checkBetaDue)
    }
  }

  // The Desktop beta is a separate, manual channel. Share its worker between
  // monitors so closing the panel cannot interrupt installation or rollback.
  // Keep settings available for the optional import until the installer closes.
  property int openPanels: 0
  onOpenPanelsChanged: if (!openPanels) awaitingClose = false
  property bool awaitingClose: false
  readonly property bool showDesktop: betaInfo?.inBar === true && !awaitingClose
    && betaAction !== "rollback" && betaAction !== "install"
  // A separate worker keeps notification failures out of the updater UI.
  function welcomeDesktop() {
    if (showDesktop && betaInfo?.welcomePending === true && !welcome.running)
      welcome.running = true
  }
  Process {
    id: welcome
    command: [root.executable, "beta", "welcome"]
  }
  // Share one timer across monitors. The CLI rechecks the persisted deadline
  // under lock, including after a restart, sleep or wall-clock correction.
  function checkBetaDue() {
    if (!clients || !betaInfo?.enabled || openPanels || betaBusy || checking || backupBusy || updating) return
    const remaining = Number(betaInfo.nextCheck || 0) * 1000 - Date.now()
    if (remaining <= 0 || remaining > 86400000) runBeta("automatic")
  }
  Timer {
    interval: 61000
    repeat: true
    running: root.clients > 0 && root.betaInfo?.enabled === true
    onTriggered: root.checkBetaDue()
  }
  property var betaInfo: null
  property string betaAction: ""
  property string betaRequest: ""
  property string betaBuffer: ""
  readonly property bool betaBusy: betaAction !== ""
  function runBeta(action, detail) {
    if (betaBusy || updating || ((backupBusy || checking) && action !== "status")) return
    if (action !== "status" && (!betaInfo || !betaInfo.supported)) return
    if ((action === "automatic" || action === "check" || action === "install") && !betaInfo.enabled) return
    if (action === "install" && (!detail || detail !== betaInfo.version)) return
    if (action === "rollback" && !betaInfo.canRollback) return
    if (action === "import" && !(betaInfo.enabled && betaInfo.canRollback)) return
    const detach = showDesktop && (action === "rollback" || action === "install")
    betaAction = action
    betaRequest = action === "import" ? JSON.stringify(detail) + "\n" : ""
    betaBuffer = ""
    betaQuery.stdinEnabled = action === "import"
    betaQuery.command = [executable, "beta", action].concat(action === "install" ? [detail] : [])
    if (detach) releaseDesktop.restart()
    else startBeta()
  }
  // Desktop retires its last Quickshell client after one second. The helper
  // still checks for live clients, windows and recordings before swapping files.
  Timer { id: releaseDesktop; interval: 1300; onTriggered: root.startBeta() }
  function startBeta() {
    betaStartup.restart()
    betaQuery.running = true
  }
  // Some Quickshell versions don't emit exited if the executable is absent.
  Timer {
    id: betaStartup
    interval: 5000
    onTriggered: {
      if (!betaQuery.running) {
        root.betaAction = ""
        root.betaRequest = ""
        root.betaInfo = null
      }
    }
  }
  Process {
    id: betaQuery
    onStarted: {
      betaStartup.stop()
      if (root.betaAction === "import") {
        write(root.betaRequest)
        root.betaRequest = ""
        stdinEnabled = false
      }
    }
    stdout: SplitParser {
      onRead: data => {
        if (root.betaBuffer.length + data.length > 8192) {
          root.betaBuffer = ""
          betaQuery.running = false
          return
        }
        root.betaBuffer += data
      }
    }
    onExited: (code, status) => {
      betaStartup.stop()
      try {
        const value = JSON.parse(root.betaBuffer)
        if (!value || ["ok", "enabled", "supported", "canRollback"].some(k => typeof value[k] !== "boolean")
            || ["version", "installed", "message"].some(k => typeof value[k] !== "string" || value[k].length > 512))
          throw Error("Invalid beta response")
        if (root.betaAction === "install" && value.ok && value.inBar === true) {
          root.awaitingClose = root.openPanels > 0
        }
        root.betaInfo = value.busy === true && root.betaInfo
          ? Object.assign({}, root.betaInfo, {ok: false, message: value.message}) : value
      } catch (e) {
        // Older helpers have no beta command. Keep the stable controls usable.
        root.betaInfo = root.betaInfo ? Object.assign({}, root.betaInfo,
          {ok: false, version: "", message: "Desktop beta did not respond. Reopen settings to refresh."}) : null
      }
      root.betaRequest = ""
      root.betaBuffer = ""
      root.betaAction = ""
    }
  }
}
