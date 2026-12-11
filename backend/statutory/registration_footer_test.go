package statutory

import (
	"html"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Pratik, 10 Dec 2026: forms whose official format has no LIN / S&E slot
// print them in the employer signatory footer.
func registrationTestText(t *testing.T, id string, regs map[string]string, state string, sig *workforce.Signatory) string {
	t.Helper()
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := lib.Get(id)
	if !ok {
		t.Fatalf("%s not in the library", id)
	}
	req := syntheticRequest(e)
	// The footer does not depend on how many workers are printed; two keep
	// each render fast.
	if len(req.Employees) > 2 {
		req.Employees = req.Employees[:2]
	}
	req.Location.Registrations = regs
	req.Location.State = state
	req.Signatory = sig
	return html.UnescapeString(printedText(t, req))
}

func TestRegistrationFooterCentralForms(t *testing.T) {
	for _, id := range []string{
		"karma-lc-central-code-ir-iii-register-for-certifide-standing-orders",
		"karma-lc-central-code-oshwc-xx-register-for-leave-with-wages",
		"karma-lc-central-code-wages-v-wage-slip",
	} {
		// both values, Maharashtra location: LIN and S&E number
		txt := registrationTestText(t, id, map[string]string{"lin": "LIN-SYN-0101", "se": "MH/MUM/SE/SYN/01"}, "Maharashtra", nil)
		// one per printed page/card (Form XX and the wage slip print one per worker)
		if n := strings.Count(txt, "LIN: LIN-SYN-0101"); n < 1 {
			t.Errorf("%s: LIN footer printed %d times, want 1", id, n)
		}
		if n := strings.Count(txt, "S&E Reg. No.: MH/MUM/SE/SYN/01"); n < 1 {
			t.Errorf("%s: S&E footer printed %d times, want 1", id, n)
		}
		// Gujarat location: LIN only, the S&E number is a Maharashtra registration
		txt = registrationTestText(t, id, map[string]string{"lin": "LIN-SYN-0101", "se": "GJ/SE/SYN/01"}, "Gujarat", nil)
		if !strings.Contains(txt, "LIN: LIN-SYN-0101") || strings.Contains(txt, "S&E Reg. No.") {
			t.Errorf("%s: Gujarat location should print LIN only", id)
		}
		// nothing recorded: no labels at all
		txt = registrationTestText(t, id, nil, "Maharashtra", nil)
		if strings.Contains(txt, "LIN:") || strings.Contains(txt, "S&E Reg. No.") {
			t.Errorf("%s: blank registration printed a label", id)
		}
	}
}

func TestRegistrationFooterKarnatakaSEForms(t *testing.T) {
	for _, id := range []string{
		"se-karnataka-employee-id-card-format",
		"se-karnataka-form-f-register-of-leave-with-wages",
		"se-karnataka-form-h-leave-with-wages-book",
		"se-karnataka-form-t-part-i-muster-roll",
		"se-karnataka-form-t-part-ii-register-of-wages",
	} {
		txt := registrationTestText(t, id, map[string]string{"lin": "LIN-SYN-0202"}, "Karnataka", nil)
		if n := strings.Count(txt, "LIN: LIN-SYN-0202"); n < 1 {
			t.Errorf("%s: LIN footer missing", id)
		}
		if strings.Contains(txt, "S&E Reg. No.") {
			t.Errorf("%s: S&E label printed without a value", id)
		}
		txt = registrationTestText(t, id, nil, "Karnataka", nil)
		if strings.Contains(txt, "LIN:") {
			t.Errorf("%s: blank LIN printed a label", id)
		}
	}
}

func TestRegistrationFooterMaharashtraSEForms(t *testing.T) {
	for _, id := range []string{
		"se-maharashtra-muster-roll-cum-wage-part-i",
		"se-maharashtra-muster-roll-cum-wages-register-part-ii",
		"se-maharashtra-form-o-format-2023",
		"se-maharashtra-attendances-cum-wage-slip",
		"se-maharashtra-employee-id-format-1",
	} {
		txt := registrationTestText(t, id, map[string]string{"lin": "LIN-SYN-0303", "se": "MH/MUM/SE/SYN/03"}, "Maharashtra", nil)
		if !strings.Contains(txt, "LIN: LIN-SYN-0303") {
			t.Errorf("%s: LIN footer missing", id)
		}
		if !strings.Contains(txt, "S&E Reg. No.: MH/MUM/SE/SYN/03") {
			t.Errorf("%s: S&E footer missing", id)
		}
		// S&E number recorded, no LIN: only the S&E line
		txt = registrationTestText(t, id, map[string]string{"se": "MH/MUM/SE/SYN/03"}, "Maharashtra", nil)
		if strings.Contains(txt, "LIN:") || !strings.Contains(txt, "S&E Reg. No.: MH/MUM/SE/SYN/03") {
			t.Errorf("%s: expected only the S&E line", id)
		}
		txt = registrationTestText(t, id, nil, "Maharashtra", nil)
		if strings.Contains(txt, "LIN:") || strings.Contains(txt, "S&E Reg. No.") {
			t.Errorf("%s: blank registrations printed a label", id)
		}
	}
}

// Form XX: the signature is inside the "Note:" line; the LIN goes under it and
// the official note text stays as it is.
func TestRegistrationFooterFormXXKeepsNote(t *testing.T) {
	id := "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages"
	txt := registrationTestText(t, id, map[string]string{"lin": "LIN-SYN-0404"}, "Gujarat", nil)
	if !strings.Contains(txt, "Note: Separate page shall be allotted to each worker.") {
		t.Errorf("Form XX note text changed or missing")
	}
	if !strings.Contains(txt, "Signature of Employer/Register Keeper/Representative.") {
		t.Errorf("Form XX signature text changed or missing")
	}
	note, lin := strings.Index(txt, "Signature of Employer/Register Keeper"), strings.Index(txt, "LIN: LIN-SYN-0404")
	if note < 0 || lin < note {
		t.Errorf("LIN should follow the signature note (note %d, lin %d)", note, lin)
	}
}

// A form outside the list is unchanged.
func TestRegistrationFooterOnlyListedForms(t *testing.T) {
	e := workforce.FormatEntry{ID: "not-listed", FooterLines: []string{"Signature of contractor"}}
	if g := withRegistrationFooter(e, workforce.Location{Registrations: map[string]string{"lin": "L1", "se": "S1"}}); len(g) != 1 || g[0] != "Signature of contractor" {
		t.Fatalf("unlisted form changed: %q", g)
	}
}
