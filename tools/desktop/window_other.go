//go:build gio && ((!windows && !linux) || yakker_portable)

package main

type hostWindow struct{}

func (*panel) hostEvent(any)         {}
func (*panel) recorderOwner() string { return "Window owns the recorder. Keep it open for schedules." }
func (*panel) backgroundControls(C)  {}

func (*panel) awaitWindow() bool { return true }
func (*panel) inTray() bool      { return false }

func (*panel) superviseGUI() bool { return false }

func (*panel) engineOnly() bool { return false }
