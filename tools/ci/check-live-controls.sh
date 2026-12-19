#!/usr/bin/env bash
# A green go test run can still omit a file via build tags or skip a fixture.
# Require the same offline replay, bookmark and clip checks on every desktop.
set -euo pipefail
log=${1:?expected verbose desktop test log}
for test in TestLiveReplayAtHeardPosition TestLiveMarksExpireOutOfOrder \
    TestLiveMarksLimitAndExpiryNotice TestLiveRowsReleaseExpiredButtons \
    TestLiveKeyboardActions TestLiveControlsAtMinimumSize \
    TestQuickSaveHeardAudio TestQuickSaveTemporaryHistoryAndFailures \
    TestRetroFromBookmark TestRetroRetuneRecovery TestQuickSaveRangeAndAll TestLiveClipRange TestCaptureRewindBoundToLiveTune; do
    grep -q "^--- PASS: $test " "$log" || {
        echo "Missing live control test pass: $test" >&2
        exit 1
    }
done
echo "Live controls passed (replay, bookmarks, keyboard, layout and quick save)"
