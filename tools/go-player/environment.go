package main

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"time"
)

var errNetworkChanged = errors.New("network addresses changed")

// Use wall time here. On Linux the monotonic clock stops during suspend.
// A large forward clock correction also causes a harmless refresh.
type environment struct {
	wall    time.Time
	network string
}

// Playback and the local recorder poll independently. Share successful
// probes briefly without sharing callbacks or masking a wall-clock jump.
var addresses struct {
	sync.Mutex
	at  time.Time
	key string
}

func networkKey() (string, error) {
	addresses.Lock()
	defer addresses.Unlock()
	now := time.Now().Round(0)
	if elapsed := now.Sub(addresses.at); elapsed >= 0 && elapsed < 500*time.Millisecond {
		return addresses.key, nil
	}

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
	addresses.at, addresses.key = now, strings.Join(keys, ",")
	return addresses.key, nil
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
