package main

import (
	"fmt"
	"syscall"
)

func init() {
	resourceReport = func() string {
		var u syscall.Rusage
		if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
			return ""
		}
		return fmt.Sprintf(" cpu_s=%.3f peak_rss_kib=%d", float64(u.Utime.Nano()+u.Stime.Nano())/1e9, u.Maxrss)
	}
}
