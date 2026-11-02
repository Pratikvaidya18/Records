package platform

import (
	"strings"

	"interim-registers/workforce"
)

// publishedReturnLayout picks a layout published from the editor for this
// return: a return or statement whose state matches, preferring a title that
// contains the obligation. Nil when none is published.
func publishedReturnLayout(lib workforce.Library, it workforce.ReturnDue) *workforce.FormatEntry {
	if lib == nil {
		return nil
	}
	var best *workforce.FormatEntry
	score := 0
	for _, e := range lib.All() {
		if e.Kind != "return" && e.Kind != "statement" && e.Kind != "notice" {
			continue
		}
		if e.State != "" && !strings.EqualFold(e.State, it.State) {
			continue
		}
		s := 1
		if strings.Contains(strings.ToLower(e.Title), strings.ToLower(it.Obligation)) ||
			(e.FormCode != "" && strings.Contains(strings.ToLower(it.Obligation), strings.ToLower(e.FormCode))) {
			s = 3
		}
		if e.State != "" {
			s++
		}
		if s > score {
			cp := e
			best, score = &cp, s
		}
	}
	return best
}
