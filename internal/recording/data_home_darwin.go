package recording

import "os"

// macOS keeps per-user application data in ~/Library/Application Support.
func recordingDataHome() (string, error) { return os.UserConfigDir() }
