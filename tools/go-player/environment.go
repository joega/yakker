package main

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"time"
)

var errNetworkChanged = errors.New("network addresses changed")

// Use wall time here. On Linux the monotonic clock stops during suspend.
// A large forward clock correction also causes a harmless refresh.
type environment struct {
	wall    time.Time
	network string
}

func networkKey() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	var keys []string
	for _, a := range addrs {
		if ip, ok := a.(*net.IPNet); ok && ip.IP.IsGlobalUnicast() {
			keys = append(keys, a.String())
		}
	}
	slices.Sort(keys)
	return strings.Join(keys, ","), nil
}

func (e *environment) check(now time.Time, key string, err error) (wake, changed bool) {
	wall := now.Round(0)
	wake = !e.wall.IsZero() && wall.Sub(e.wall) >= 5*time.Second
	e.wall = wall
	if err == nil {
		changed = key != e.network
		e.network = key
	}
	return
}

func watchEnvironment(ctx context.Context, refresh func(error), reopen func()) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		key, _ := networkKey()
		e := environment{time.Now().Round(0), key}
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				key, err := networkKey()
				wake, changed := e.check(time.Now(), key, err)
				if wake {
					refresh(errors.New("resumed after clock gap"))
					reopen()
				} else if changed {
					refresh(errNetworkChanged)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
