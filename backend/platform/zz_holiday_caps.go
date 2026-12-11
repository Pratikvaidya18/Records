// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Holiday calendar rights (holiday_calendar.go). The defaults per role are
// data (holiday_calendar_access.v1.json); each person's access ticks
// override them through the UAM rows below. This init runs after the other
// role files (file-name order), so every role exists when it runs.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed holiday_calendar_access.v1.json
var holidayAccessJSON []byte

type holidayAccessConfig struct {
	Capabilities map[string][]string `json:"capabilities"`
}

var holidayCaps = []string{"holiday_calendar.read", "holiday_calendar.manage"}

// loadHolidayAccess reads the defaults. An unknown capability or role is a
// configuration error, refused at start-up rather than silently ignored.
func loadHolidayAccess(b []byte, roles map[string]roleDef) (map[string][]string, error) {
	var c holidayAccessConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("holiday_calendar_access.v1.json: %w", err)
	}
	out := map[string][]string{}
	for capName, ids := range c.Capabilities {
		if !contains(holidayCaps, capName) {
			return nil, fmt.Errorf("holiday_calendar_access.v1.json: unknown capability %q", capName)
		}
		for _, id := range ids {
			if _, ok := roles[id]; !ok {
				return nil, fmt.Errorf("holiday_calendar_access.v1.json: unknown role %q", id)
			}
			out[id] = append(out[id], capName)
		}
	}
	for id := range out {
		sort.Strings(out[id])
	}
	return out, nil
}

func init() {
	add, err := loadHolidayAccess(holidayAccessJSON, roleTable)
	if err != nil {
		panic(err)
	}
	for id, cs := range add {
		d := roleTable[id]
		d.Caps = caps(d.Caps, cs)
		roleTable[id] = d
	}
	uamRows = append(uamRows,
		uamRow{ID: "HOL01", Group: "Organisation · holidays", Label: "Holiday calendar", Caps: []string{"holiday_calendar.read"}},
		uamRow{ID: "hol.manage", Group: "Organisation · holidays", Label: "Add, edit, delete and import holidays", Caps: []string{"holiday_calendar.manage"}},
	)
	uamRowsAddedLater["HOL01"] = true
	uamRowsAddedLater["hol.manage"] = true
}
