package workforce

import (
	"regexp"
	"strings"
)

// A trainee is not an employee for an ordinary employment register.
// The words are read from designation, department, nature of employment
// and nature of work. NAPS is the National Apprenticeship Promotion Scheme.
// NATS is the National Apprenticeship Training Scheme.
var traineeKindRE = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(naps|nats|apprenticeship|apprentices|apprentice|internship|interns|intern)(?:[^a-z0-9]|$)`)

// TraineeKind reports Apprentice, Intern, NAPS or NATS, or "" when the
// person is ordinary employment.
func TraineeKind(e Employee) string {
	return traineeKindText(e.Designation + "\n" + e.Department + "\n" + e.Nature + "\n" + e.NatureOfWork)
}

func traineeKindText(s string) string {
	m := traineeKindRE.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	switch strings.ToLower(m[1]) {
	case "naps":
		return "NAPS"
	case "nats":
		return "NATS"
	case "apprentice", "apprentices", "apprenticeship":
		return "Apprentice"
	default:
		return "Intern"
	}
}
