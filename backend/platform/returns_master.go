package platform

import (
	"interim-registers/returnsout"
	"interim-registers/workforce"
)

// addMasterReturns adds the researched returns. An item already present for
// the same obligation, location and period is kept. A formula that does not
// give a date is listed as unsupported.
func addMasterReturns(items []workforce.ReturnDue, unsupported []workforce.ReturnUnsupported, locs []workforce.Location, from, to, today string) ([]workforce.ReturnDue, []workforce.ReturnUnsupported) {
	have := map[string]bool{}
	for _, it := range items {
		have[it.Obligation+"|"+it.LocationID+"|"+it.Period] = true
	}
	more, un := returnsout.MasterCalendar(locs, from, to, today)
	for _, it := range more {
		if have[it.Obligation+"|"+it.LocationID+"|"+it.Period] {
			continue
		}
		items = append(items, it)
	}
	return items, append(unsupported, un...)
}
