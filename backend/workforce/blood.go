package workforce

import "strings"

// RecognisedBloodGroup reports a group the registers treat as ordinary.
// Anything else is still printed as written, and is listed as an anomaly.
func RecognisedBloodGroup(v string) bool {
	s := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(v), " ", ""))
	switch s {
	case "A+", "A-", "B+", "B-", "O+", "O-", "AB+", "AB-", "A", "B", "O", "AB":
		return true
	default:
		return false
	}
}
