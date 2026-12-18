//go:build !yakker_portable

package main

import "github.com/joega/yakker/internal/recording"

func librarySupported() bool { return recording.LocalStorageSupported() }
