//go:build gio && ((!linux && !windows && (!darwin || ios)) || yakker_portable)

package main

func (*panel) hostEvent(any) {}
