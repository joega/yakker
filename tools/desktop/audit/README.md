# Phase 8A regression probes

These opt-in Linux tests assert the desired behavior and **fail on Beta 2**.
Run from the repository root with the [desktop build dependencies](../README.md#linux-x86-64-appimage).

```sh
tools/desktop/build.sh gio-test
tools/desktop/audit/reproduce.sh
```

Re-stage after editing production code. The runner uses Go's overlay mechanism
to include the fixtures in the staged package for this invocation only. It
returns the test exit code. The files use a separate extension so the ordinary
release suite can run independently. [Phase 8B](../../../docs/desktop/phase-8b.md)
adds ordinary regression coverage for each defect. Keep these original probes
unchanged for direct comparisons with the audited baseline.

| Probe | Failure in Beta 2 |
|---|---|
| TestAuditDamagedPreferences | Favoriting after a failed preferences read replaces the broken file. |
| TestAuditLibrary/deleted-rule-reappears | Saving a stale draft recreates a rule deleted through the widget. |
| TestAuditLibrary/restore-follows-old-path | The field shows B but confirmation applies the preview of A. |
| TestAuditLibrary/local-sleep-reset | Reopening the local recorder loses sleep protection. |
| TestAuditDeleteTuned | The split owner keeps the player active under the fallback station ID after deletion. |
| TestAuditCompletion | An injected missing completion ID blocks the next playback change even after Stop. |
| TestAuditFailedStart | A failed progress write leaves a loaded playhead without active output. |

These are component tests. They use disposable files, direct handlers,
an in-memory player, local pipes and injected errors. The completion fixture
starts with the missing ID already queued. It does not establish how often
the deletion timing occurs. The station test observes state, not sound.
