//go:build !windows

package recording

import "os"

func syncDirectory(dir *os.File) error             { return dir.Sync() }
func replaceIndex(src, dst string) error           { return os.Rename(src, dst) }
func createIndexTemp(dir string) (*os.File, error) { return os.CreateTemp(dir, ".recordings-*.tmp") }
func createBackupDir(base *os.Root) error          { return base.Mkdir("metadata-backups", 0700) }
