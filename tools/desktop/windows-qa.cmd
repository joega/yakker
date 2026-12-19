@echo off
setlocal
pushd "%~dp0" || exit /b 1
set "YAKKER_MP3=%CD%\tone.mp3"
set "YAKKER_QA_EXE=%CD%\Yakker.exe"
set "YAKKER_TEST_TRAY=1"
set "YAKKER_TEST_DEVICE="
set "YAKKER_TEST_REOPEN="
if /i "%~1"=="audio" (
  echo This check plays a test tone. Lower your volume before continuing.
  pause
  set "YAKKER_TEST_DEVICE=1"
)
if not exist "tone.mp3" goto failed
if /i "%~1"=="endurance" (
  echo Running silent playback and recording in a temporary library.
  echo Windows will open and close repeatedly and the test GUI will be terminated once.
  if not defined YAKKER_WINDOWS_SOAK set "YAKKER_WINDOWS_SOAK=35m"
  set "YAKKER_QA_SPLIT=1"
  set "YAKKER_QA_GUI_CRASH=1"
  desktop.test.exe -test.v -test.timeout=12h -test.run=TestWindowsEndurance >windows-results.txt 2>&1
  if errorlevel 1 goto failed
  goto passed
)
echo Running local Windows storage and audio checks...
recording.test.exe -test.v -test.timeout=2m -test.run="TestWindows|TestPublishAudio|TestFinalizeAudio|TestCaptureBackendStarts" >windows-results.txt 2>&1
if errorlevel 1 goto failed
engine.test.exe -test.v -test.timeout=2m -test.run="TestUnicodeClipPublication|TestPrivateRewindFile|TestDiskWrapSeekAndClip" >>windows-results.txt 2>&1
if errorlevel 1 goto failed
desktop.test.exe -test.v -test.timeout=4m -test.run="TestWindowsGUITransport|TestWindowsClosePolicy|TestWindowsPlayerShell|TestWindowsScheduledTray|TestWindowsTrayOnly|TestWindowsTray|TestWindowsMediaCommands|TestWindowsMediaKeys|TestWindowsDialogBoundaries|TestWindowsListening|TestListening|TestWindowsLivePlayer|TestCutRoundTrip|TestDesktopRadio|TestStationPreferences|TestDesktopMetadataReview|TestCaptureDialogsAtMinimumSize|TestCaptureRemaining|TestScheduleRepeatControls|TestSettingsNavigationAndDuration|TestIconVariants" >>windows-results.txt 2>&1
if errorlevel 1 goto failed
:passed
echo Passed. See windows-results.txt for details.
popd
exit /b 0
:failed
echo Check the extracted files and windows-results.txt for errors.
popd
exit /b 1
