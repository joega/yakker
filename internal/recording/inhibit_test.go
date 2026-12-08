package recording

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type testSleepLease struct {
	done chan struct{}
	once sync.Once
}

func (l *testSleepLease) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}
func (l *testSleepLease) Done() <-chan struct{} { return l.done }

func awaitSleepState(t *testing.T, m *Manager, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if got := m.Snapshot().SleepProtection; got == want {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("sleep protection is %q, want %q", got, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSleepProtectionFollowsActiveCapturesAndPreference(t *testing.T) {
	m, now, starts := engineFixture(t)
	leases := make(chan *testSleepLease, 4)
	m.inhibit = func(context.Context) (sleepLease, error) {
		lease := &testSleepLease{done: make(chan struct{})}
		leases <- lease
		return lease, nil
	}
	awaitSleepState(t, m, "off")
	m.SetSleepProtection(true)
	awaitSleepState(t, m, "standby")
	saveRule(t, m, rule("weekly"))
	awaitSleepState(t, m, "standby")
	*now = now.Add(time.Hour)
	tick(m)
	if *starts != 1 {
		t.Fatal("scheduled capture did not start")
	}
	awaitSleepState(t, m, "active")
	first := <-leases

	if err := m.StartNow(m.Snapshot().Revision, rule("manual"), time.Minute); err != nil {
		t.Fatal(err)
	}
	overlap := m.Snapshot()
	if overlap.ActiveCount != 2 || overlap.SleepProtection != "active" || len(leases) != 0 {
		t.Fatal("overlapping captures did not share one inhibitor")
	}
	m.SetSleepProtection(false)
	awaitSleepState(t, m, "off")
	select {
	case <-first.Done():
	default:
		t.Fatal("turning off sleep protection left the inhibitor held")
	}
	if m.Snapshot().ActiveCount != 2 {
		t.Fatal("turning off sleep protection interrupted a capture")
	}

	m.SetSleepProtection(true)
	awaitSleepState(t, m, "active")
	second := <-leases
	waitForCount := func(want int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			tick(m)
			if m.Snapshot().ActiveCount == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("recording count did not reach %d", want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	// The manual capture ends first while the scheduled capture stays active.
	for _, r := range m.Snapshot().Recordings {
		if r.ScheduleID != "weekly" && r.Status == "recording" {
			if err := m.StopRecording(m.Snapshot().Revision, r.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	waitForCount(1)
	select {
	case <-second.Done():
		t.Fatal("ending the first capture released protection for the second")
	default:
	}
	*now = now.Add(time.Hour)
	waitForCount(0)
	awaitSleepState(t, m, "standby")
	select {
	case <-second.Done():
	default:
		t.Fatal("the last capture ended but its inhibitor survived")
	}
	if err := m.StartNow(m.Snapshot().Revision, rule("manual"), time.Minute); err != nil {
		t.Fatal(err)
	}
	awaitSleepState(t, m, "active")
	third := <-leases
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-third.Done():
	default:
		t.Fatal("recorder shutdown left the inhibitor held")
	}
}

func TestSleepProtectionFailureDoesNotStopRecording(t *testing.T) {
	m, _, _ := engineFixture(t)
	m.inhibit = func(context.Context) (sleepLease, error) {
		return nil, errors.New("test policy denial")
	}
	m.SetSleepProtection(true)
	if err := m.StartNow(m.Snapshot().Revision, rule("manual"), time.Minute); err != nil {
		t.Fatal(err)
	}
	awaitSleepState(t, m, "unavailable")
	if m.Snapshot().ActiveCount != 1 {
		t.Fatal("failed sleep inhibition prevented recording")
	}
}

func TestSleepProtectionClosesLateInhibitorAfterTurningOff(t *testing.T) {
	m, _, _ := engineFixture(t)
	requested := make(chan struct{})
	lease := &testSleepLease{done: make(chan struct{})}
	m.inhibit = func(ctx context.Context) (sleepLease, error) {
		close(requested)
		<-ctx.Done()
		// Simulate logind granting the request as cancellation races with it.
		return lease, nil
	}
	m.SetSleepProtection(true)
	if err := m.StartNow(m.Snapshot().Revision, rule("manual"), time.Minute); err != nil {
		t.Fatal(err)
	}
	select {
	case <-requested:
	case <-time.After(3 * time.Second):
		t.Fatal("inhibitor was not requested")
	}
	m.SetSleepProtection(false)
	awaitSleepState(t, m, "off")
	select {
	case <-lease.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("late inhibitor leaked after disabling sleep protection")
	}
}

func TestSleepProtectionReapsHelperWhenReleased(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "systemd-inhibit")
	t.Setenv("PATH", dir)
	fixture := "#!/bin/sh\n" +
		"test \"$1\" = --what=sleep && test \"$2\" = --mode=block && test \"$5\" = --no-ask-password || exit 1\n" +
		"shift 5\nexec \"$@\"\n"
	if err := os.WriteFile(path, []byte(fixture), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	lease, err := inhibitSleep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-lease.Done():
	case <-ctx.Done():
		t.Fatal("inhibitor helper survived EOF")
	}
}
