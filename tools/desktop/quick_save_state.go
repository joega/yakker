package main

// The engine owner publishes both edges of an export. A child that misses
// the busy snapshot can still distinguish successive identical confirmations.
type quickSaveState struct {
	Serial       uint64
	Busy, Failed bool
	Message      string
}
