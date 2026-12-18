package recording

import (
	_ "time/tzdata" // Standalone Windows hosts have no IANA zoneinfo directory.

	"golang.org/x/sys/windows/registry"
)

func hostTimezone(valid func(string) bool) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, registry.QUERY_VALUE)
	if err != nil {
		return "UTC"
	}
	defer k.Close()
	name, _, err := k.GetStringValue("TimeZoneKeyName")
	if zone := windowsZones[name]; err == nil && valid(zone) {
		return zone
	}
	return "UTC"
}
