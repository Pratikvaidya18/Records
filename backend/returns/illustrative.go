package returns

import "fmt"

// IllustrativeAnnualPayrollReview is a synthetic internal review, NOT a government return.
// No headcount average, wage eligibility, legal deadline, deductions, or legal formula is inferred.
func IllustrativeAnnualPayrollReview(year int) ReviewedReturnDefinition {
	periods := []Period{}
	for m := 1; m <= 12; m++ {
		start := fmt.Sprintf("%04d-%02d-01", year, m)
		p := Period{ID: fmt.Sprintf("%04d-%02d", year, m), Start: start, End: start}
		a, _, _ := dates(p)
		p.End = a.AddDate(0, 1, -1).Format("2006-01-02")
		periods = append(periods, p)
	}
	return ReviewedReturnDefinition{ID: "illustrative-annual-payroll-review", Revision: "1", ReviewReference: "synthetic-technical-fixture-only", PackVersion: "illustrative-pack-1", TemplateVersion: "review-dataset-1", EffectiveRuleVersion: "exact-minor-units-1", EffectiveFrom: periods[0].Start, EffectiveThrough: periods[11].End, Frequency: "annual", RequiredPeriods: periods, ExtraInputs: []Field{{Name: "preparer_note", Kind: "text", Required: true}}, Aggregates: []Aggregate{{Name: "paid_wages_minor", Operation: "sum_minor_units", Field: "paid_wages"}}, GroupByContractor: true, AllowVerifiedNil: true, Qualification: "illustrative"}
}
