package recording

import (
	"testing"
	"time"
)

func TestWindowsScheduleZones(t *testing.T) {
	for key, zone := range windowsZones {
		if _, err := time.LoadLocation(zone); err != nil {
			t.Errorf("%s: %v", key, err)
		}
	}
	for key, want := range map[string][2]int{"Eastern Standard Time": {-300, -240}, "India Standard Time": {330, 330}, "UTC": {0, 0}} {
		loc, err := time.LoadLocation(windowsZones[key])
		if err != nil {
			t.Fatal(err)
		}
		for i, month := range []time.Month{time.January, time.July} {
			_, offset := time.Date(2026, month, 15, 12, 0, 0, 0, loc).Zone()
			if offset != want[i]*60 {
				t.Errorf("%s %v: offset %d", key, month, offset)
			}
		}
	}
	t.Log("machine zone", machineTimezone())
}
