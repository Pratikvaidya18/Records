package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Real CSV bytes pass through discoverSource and confirmSource; no RawCells,
// parser receipts, facts or reviewed values are manufactured by this helper.
func formTCompleteSourceTestInput(t *testing.T, layout string, mutate func(string, [][]string) [][]string) (Batch, Intake) {
	t.Helper()
	batch := Batch{ID: "complete-batch-" + layout, ClientID: "demo", Period: formTCompletePeriod, Revision: 1, Tables: []Table{}}
	in := Intake{ID: "complete-intake-" + layout, ClientID: "demo", Period: formTCompletePeriod, Version: 1, BatchID: batch.ID, Sources: []IntakeSource{}}
	conf := IntakeConfirmation{Version: 1, Confirmed: true, Sources: []IntakeSourceConfirmation{}}
	for _, kind := range []string{"payroll", "attendance"} {
		raw, e := SampleFormTCompleteCSV(layout, kind)
		if e != nil {
			t.Fatal(e)
		}
		if mutate != nil {
			reader := csv.NewReader(bytes.NewReader(raw))
			reader.FieldsPerRecord = -1
			rows, e := reader.ReadAll()
			if e != nil {
				t.Fatal(e)
			}
			rows = mutate(kind, rows)
			var buf bytes.Buffer
			writer := csv.NewWriter(&buf)
			writer.WriteAll(rows)
			if writer.Error() != nil {
				t.Fatal(writer.Error())
			}
			raw = buf.Bytes()
		}
		d, e := discoverSource(kind+".csv", raw, nil)
		if e != nil {
			t.Fatal(e)
		}
		sourceID := "source-" + layout + "-" + kind
		header := 1
		if layout == "B" {
			header = 3
		}
		sh := d.Sheets[0]
		selection := SelectionRequest{FileHash: d.FileHash, GridHash: d.GridHash, SheetHashes: map[string]string{sh.ID: sh.GridHash}, Confirmed: true, Tables: []HeaderSelection{{HeaderMode: "single", SheetID: sh.ID, HeaderRow: header, FirstDataRow: header + 1, LastDataRow: len(sh.Rows), FirstColumn: 1, LastColumn: sheetColumnCount(sh)}}}
		for row := 1; row < header; row++ {
			if nonempty(sh.Rows[row-1]) {
				selection.ExcludedRows = append(selection.ExcludedRows, ExcludedSourceRow{sh.ID, row, "reviewed synthetic title exclusion"})
			}
		}
		selected, e := confirmSource(d, selection)
		if e != nil {
			t.Fatal(e)
		}
		if len(selected) != 1 {
			t.Fatal("exact selected table")
		}
		table := selected[0].Table
		table.ID = "table-" + layout + "-" + kind
		table.SourceID = sourceID
		table.IntakeID = in.ID
		table.SourceSelection = &selected[0].Selection
		table.SourceGridHash = d.GridHash
		table.SourceSheetHash = sh.GridHash
		batch.Tables = append(batch.Tables, table)
		in.Sources = append(in.Sources, IntakeSource{ID: sourceID, FileName: kind + ".csv", Raw: raw, Discovery: d})
		conf.Sources = append(conf.Sources, IntakeSourceConfirmation{sourceID, selection})
	}
	in.ConfirmedRequest = &conf
	in.ConfirmationFingerprint = digest(conf)
	return batch, in
}
func formTCompleteSourceTestReview(t *testing.T, b Batch, in Intake) (FormTCompleteSourceReview, *FormTCompleteReviewedSource) {
	t.Helper()
	p, e := ProposeFormTCompleteSource(b, in, 1)
	if e != nil {
		t.Fatal(e)
	}
	review, e := CreateFormTCompleteSourceReview(context.Background(), b, in, 1, p.Token, "review-"+b.ID, "2026-10-18T10:00:00Z")
	if e != nil {
		t.Fatal(e)
	}
	r, e := RestoreFormTCompleteSourceReview(context.Background(), b, in, 1, review)
	if e != nil {
		t.Fatal(e)
	}
	return review, r
}
func formTCompleteSourceTestFact(t *testing.T, p FormTCompleteProjection, s, date string) FormTCompleteFact {
	t.Helper()
	for _, f := range p.Facts {
		if f.SemanticID == "pilot."+s && f.Key.Date == date {
			return f
		}
	}
	t.Fatalf("missing fact %s %s", s, date)
	return FormTCompleteFact{}
}
func formTCompleteSourceTestChange(kind, target, column, value string, rows [][]string) [][]string {
	if kind == target {
		for i, h := range rows[0] {
			if h == column {
				rows[1][i] = value
				break
			}
		}
	}
	return rows
}
func TestFormTCompleteSourceTwoActualBundles(t *testing.T) {
	envelopes := map[string][]byte{}
	for _, layout := range []string{"A", "B"} {
		t.Run(layout, func(t *testing.T) {
			b, in := formTCompleteSourceTestInput(t, layout, nil)
			proposal, e := ProposeFormTCompleteSource(b, in, 1)
			if e != nil {
				t.Fatal(e)
			}
			if len(proposal.Selectors) != 93 || proposal.SelectedRows != 31 {
				t.Fatal("selector inventory")
			}
			review, r := formTCompleteSourceTestReview(t, b, in)
			ready := r.Readiness()
			if !ready.CompleteForSyntheticPreview {
				t.Fatalf("not complete: values=%d issues=%+v", ready.PresentValues, r.issues)
			}
			if len(ready.Requirements) != 44 || len(ready.ScopeRequirements) != 4 || ready.PresentValues != 70 || ready.Generated != 1 || ready.NoneConfirmed != 1 || ready.CaptureRequired != 1 || ready.BodyInstances != 73 || ready.BodySlots != 77 || ready.PlannedCells != 85 || ready.LegalQualified || ready.StatutoryReleaseAllowed {
				t.Fatal("honest counts")
			}
			p, e := r.Projection()
			if e != nil {
				t.Fatal(e)
			}
			if len(p.Facts) != 195 || len(p.ScopeFacts) != 4 || len(p.CoverageAssertions) != 6 || len(p.Requirements) != 73 || len(p.Witnesses) != 499 || len(p.Crosswalk.Content.Employees) != 2 {
				t.Fatalf("projection counts facts=%d witnesses=%d", len(p.Facts), len(p.Witnesses))
			}
			basic, gross, net, code := "125.25", "135.25", "130.25", "P"
			row, col := 2, 31
			if layout == "B" {
				basic, gross, net, code = "225.50", "235.50", "230.50", "WO"
				row, col = 4, 49
			}
			for semantic, want := range map[string]string{"basic_plus_da": basic, "gross": gross, "net_payable": net, "payable_days": "30.000", "overtime_hours": "0.000", "payment_mode_cheque": "Bank transfer / SYN-REF-SEP-001"} {
				if got := formTCompleteSourceTestFact(t, p, semantic, "").Value.Text; got != want {
					t.Fatalf("%s %s != %s", semantic, got, want)
				}
			}
			if got := formTCompleteSourceTestFact(t, p, "attendance_code", "2026-09-15").Value.Text; got != code {
				t.Fatal("attendance source-insensitive")
			}
			witness, ok := r.BasicWitness()
			if !ok || witness.SourceRow != row || witness.PhysicalColumn != col || witness.SourceLabel != "BasicWages" {
				t.Fatalf("physical witness %+v", witness)
			}
			for _, f := range p.Facts {
				if f.SemanticID == "pilot.employee_signature" || f.SemanticID == "pilot.suspension_dates" {
					t.Fatal("invented non-value fact")
				}
			}
			raw, e := r.EnvelopeBytes()
			if e != nil {
				t.Fatal(e)
			}
			again, e := r.EnvelopeBytes()
			if e != nil || !bytes.Equal(raw, again) {
				t.Fatal("nondeterministic envelope")
			}
			envelopes[layout] = raw
			for _, receipt := range p.Receipts {
				if hash(receipt.CanonicalBytes) != receipt.SHA256 || receipt.Encoding != "go-encoding-json-v1" {
					t.Fatal("receipt byte hash")
				}
			}
			persisted, _ := json.Marshal(review)
			var replay FormTCompleteSourceReview
			_ = json.Unmarshal(persisted, &replay)
			reopened, e := RestoreFormTCompleteSourceReview(context.Background(), b, in, 1, replay)
			if e != nil {
				t.Fatal(e)
			}
			later, _ := reopened.EnvelopeBytes()
			if !bytes.Equal(raw, later) {
				t.Fatal("restart changed transport")
			}
			public, _ := json.Marshal(ready)
			for _, private := range []string{"100.25", "200.50", "SYNTHETIC COMPLETE EMPLOYEE", "raw_representation", "original_bytes_base64"} {
				if bytes.Contains(public, []byte(private)) {
					t.Fatal("private data in counts")
				}
			}
			if dir := os.Getenv("FORM_T_COMPLETE_TEST_EXPORT_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				for name, data := range map[string][]byte{layout + "-envelope.json": raw, layout + "-review.json": persisted} {
					if e := os.WriteFile(filepath.Join(dir, name), data, 0600); e != nil {
						t.Fatal(e)
					}
				}
			}
		})
	}
	if bytes.Equal(envelopes["A"], envelopes["B"]) {
		t.Fatal("identical different-source envelopes")
	}
}
func TestFormTCompleteSourceMissingInvalidAndUnsupportedBlock(t *testing.T) {
	cases := []struct{ name, kind, column, value string }{
		{"blank_da", "payroll", "DearnessAllowance", ""}, {"precision", "payroll", "BasicWages", "100.251"}, {"exponent", "payroll", "BasicWages", "1e2"}, {"currency", "payroll", "Currency", "USD"}, {"scale", "payroll", "MoneyScale", "3"}, {"gross", "payroll", "GrossControl", "135.24"}, {"net", "payroll", "NetPayableControl", "130.24"}, {"partial_master", "payroll", "MasterEffectiveFrom", "2026-09-02"}, {"partial_scope", "payroll", "ScopeEffectiveToExclusive", "2026-09-30"}, {"missing_scope", "payroll", "Location", ""}, {"joining_midmonth", "payroll", "JoiningDate", "2026-09-02"}, {"forged_coverage", "payroll", "OTCoverage", "YES"}, {"partial_coverage", "payroll", "CoverageStart", "2026-09-02"}, {"positive_arrears", "payroll", "Arrears", "1.00"}, {"positive_suspension", "payroll", "SubsistenceAllowance", "1.00"}, {"incomplete_components", "payroll", "EarningsComponentCoverage", "PARTIAL"}, {"unknown_component", "payroll", "OtherEarningsComponentKind", "OTHER"}, {"payment_period", "payroll", "PaymentWagePeriod", "2026-10"}, {"payment_date", "payroll", "PaymentDate", "2026-10-06"}, {"payment_zero", "payroll", "PaymentAmount", "0.00"}, {"payment_mismatch", "payroll", "PaymentAmount", "130.24"}, {"signature_claim", "payroll", "SignatureCaptureState", "CAPTURED"}, {"unknown_code", "attendance", "AttendanceCode", "H"}, {"out_of_month", "attendance", "Date", "2026-10-01"}, {"positive_ot", "attendance", "OvertimeHours", "0.001"}, {"positive_nfh", "attendance", "NFHAllowanceAllocated", "0.01"}, {"bad_payable", "attendance", "PayableUnits", "1.001"}, {"wrong_unit", "attendance", "PayableUnit", "hours"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, in := formTCompleteSourceTestInput(t, "A", func(k string, r [][]string) [][]string {
				return formTCompleteSourceTestChange(k, tc.kind, tc.column, tc.value, r)
			})
			_, r := formTCompleteSourceTestReview(t, b, in)
			if r.Readiness().CompleteForSyntheticPreview {
				t.Fatal("invalid admitted")
			}
			if p, e := r.Projection(); e == nil || len(p.Facts) != 0 {
				t.Fatal("incomplete projection escaped")
			}
			if raw, e := r.EnvelopeBytes(); e == nil || len(raw) != 0 {
				t.Fatal("incomplete envelope escaped")
			}
			if tc.name == "blank_da" {
				if _, ok := r.BasicWitness(); !ok {
					t.Fatal("valid separate witness unavailable")
				}
			}
		})
	}
	for _, variant := range []string{"missing_date", "duplicate_date", "missing_column"} {
		t.Run(variant, func(t *testing.T) {
			b, in := formTCompleteSourceTestInput(t, "A", func(k string, rows [][]string) [][]string {
				if variant == "missing_date" && k == "attendance" {
					return rows[:30]
				}
				if variant == "duplicate_date" && k == "attendance" {
					for i, h := range rows[0] {
						if h == "Date" {
							rows[2][i] = rows[1][i]
						}
					}
				}
				if variant == "missing_column" && k == "payroll" {
					for i, h := range rows[0] {
						if h == "DearnessAllowance" {
							for j := range rows {
								rows[j] = append(rows[j][:i], rows[j][i+1:]...)
							}
							break
						}
					}
				}
				return rows
			})
			_, r := formTCompleteSourceTestReview(t, b, in)
			if r.Readiness().CompleteForSyntheticPreview {
				t.Fatal("incomplete admitted")
			}
		})
	}
}
func TestFormTCompleteSourceIdentityMutationAndCurrentness(t *testing.T) {
	for _, column := range []string{"EmployeeKey", "SourceSiteKey", "SourceEntityKey", "SourceEstablishmentKey", "EmployeeName", "ProfileId"} {
		t.Run(column, func(t *testing.T) {
			b, in := formTCompleteSourceTestInput(t, "A", func(k string, r [][]string) [][]string {
				return formTCompleteSourceTestChange(k, "payroll", column, "UNKNOWN", r)
			})
			if _, e := ProposeFormTCompleteSource(b, in, 1); e == nil {
				t.Fatal("unknown identity/profile admitted")
			}
		})
	}
	for _, variant := range []string{"source_bytes", "source_id", "selection", "raw_cell", "batch_revision", "validation_revision", "review_content", "review_bytes", "policy_pin", "wrong_intake"} {
		t.Run(variant, func(t *testing.T) {
			b, in := formTCompleteSourceTestInput(t, "A", nil)
			review, _ := formTCompleteSourceTestReview(t, b, in)
			switch variant {
			case "source_bytes":
				in.Sources[0].Raw = append(in.Sources[0].Raw, ' ')
			case "source_id":
				in.Sources[0].ID += "x"
			case "selection":
				b.Tables[0].SourceSelection.FirstColumn++
			case "raw_cell":
				b.Tables[0].Rows[0].RowNumber++
			case "batch_revision":
				b.Revision++
			case "validation_revision":
				b.ValidationVersion++
			case "review_content":
				review.Content.Grant.Subject = "forged"
			case "review_bytes":
				review.Receipt.CanonicalBytes = append(review.Receipt.CanonicalBytes, ' ')
			case "policy_pin":
				review.Content.PolicyPin.Digest = strings.Repeat("0", 64)
			case "wrong_intake":
				in.ID += "x"
			}
			if _, e := RestoreFormTCompleteSourceReview(context.Background(), b, in, 1, review); e == nil {
				t.Fatal("stale source/review accepted")
			}
		})
	}
}
func TestFormTCompleteSourceExactNormalizationAndNamedComponents(t *testing.T) {
	b, in := formTCompleteSourceTestInput(t, "A", func(k string, r [][]string) [][]string {
		for h, v := range map[string]string{"BasicWages": "100.2", "OtherEarningsComponentAmount": "1.25", "OtherDeductionsComponentAmount": "0.50", "GrossControl": "136.45", "TotalDeductionsControl": "5.50", "NetPayableControl": "130.95", "PaymentAmount": "130.95", "JoiningDate": "2020-02-29"} {
			r = formTCompleteSourceTestChange(k, "payroll", h, v, r)
		}
		return r
	})
	_, r := formTCompleteSourceTestReview(t, b, in)
	if !r.Readiness().CompleteForSyntheticPreview {
		t.Fatalf("valid components/normalization rejected %+v", r.issues)
	}
	p, _ := r.Projection()
	f := formTCompleteSourceTestFact(t, p, "basic_wages", "")
	if f.Value.Text != "100.20" || p.Witnesses[f.ValueWitnessIDs[0]].Raw.LexicalValue != "100.2" {
		t.Fatal("raw and normalized lost")
	}
	for s, w := range map[string]string{"gross": "136.45", "total_deductions": "5.50", "net_payable": "130.95"} {
		f := formTCompleteSourceTestFact(t, p, s, "")
		if f.Value.Text != w || len(f.ValueWitnessIDs) != 0 || len(f.ControlWitnessIDs) == 0 {
			t.Fatal("component/control distinction")
		}
	}
}
func TestFormTCompleteSourceCancellationAndImmutableCopy(t *testing.T) {
	b, in := formTCompleteSourceTestInput(t, "A", nil)
	review, r := formTCompleteSourceTestReview(t, b, in)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := RestoreFormTCompleteSourceReview(ctx, b, in, 1, review); e != context.Canceled {
		t.Fatalf("cancellation %v", e)
	}
	p, _ := r.Projection()
	p.Facts[0].Value.Text = "mutated"
	p.Originals[0].Bytes[0] = 'X'
	again, _ := r.Projection()
	if again.Facts[0].Value.Text == "mutated" || again.Originals[0].Bytes[0] == 'X' {
		t.Fatal("mutable snapshot escape")
	}
	b.Tables[0].Rows[0].Values["anything"] = "changed"
	if _, e := r.EnvelopeBytes(); e != nil {
		t.Fatal("snapshot changed")
	}
	if _, e := RestoreFormTCompleteSourceReview(context.Background(), b, in, 1, review); e == nil {
		t.Fatal("changed current source accepted")
	}
	if len(FormTCompleteCatalog()) != 57 || len(formTSemanticDefinitions()) != 46 {
		t.Fatal("catalog regression")
	}
}

func TestFormTCompleteSourcePayabilityIndependentAndScopeCoverage(t *testing.T) {
	b, in := formTCompleteSourceTestInput(t, "A", func(k string, rows [][]string) [][]string {
		changes := map[string]string{}
		if k == "payroll" {
			changes = map[string]string{"PayableDaysControl": "29.500", "MasterEffectiveFrom": "2026-01-01", "MasterEffectiveToExclusive": "2027-01-01", "ScopeEffectiveFrom": "2025-01-01", "ScopeEffectiveToExclusive": "2027-01-01"}
		} else {
			changes = map[string]string{"AttendanceCode": "A", "PayableUnits": "0.500"}
		}
		for h, v := range changes {
			rows = formTCompleteSourceTestChange(k, k, h, v, rows)
		}
		return rows
	})
	_, r := formTCompleteSourceTestReview(t, b, in)
	if !r.Readiness().CompleteForSyntheticPreview {
		t.Fatalf("independent payability or valid intervals blocked: %+v", r.issues)
	}
	p, _ := r.Projection()
	if formTCompleteSourceTestFact(t, p, "payable_days", "").Value.Text != "29.500" || formTCompleteSourceTestFact(t, p, "attendance_code", "2026-09-01").Value.Text != "A" {
		t.Fatal("code determined payable days")
	}
}
func TestFormTCompleteSourceEveryRequiredColumnBlankBlocks(t *testing.T) {
	profile := formTCompleteProfileValue()
	for kind, headers := range map[string][]string{"payroll": profile.Payroll.Headers, "attendance": profile.Attendance.Headers} {
		for _, header := range headers {
			t.Run(kind+"/"+header, func(t *testing.T) {
				b, in := formTCompleteSourceTestInput(t, "A", func(k string, rows [][]string) [][]string {
					return formTCompleteSourceTestChange(k, kind, header, "", rows)
				})
				proposal, e := ProposeFormTCompleteSource(b, in, 1)
				if e != nil {
					return
				}
				review, e := CreateFormTCompleteSourceReview(context.Background(), b, in, 1, proposal.Token, "missing-column-review", "2026-10-18T10:00:00Z")
				if e != nil {
					return
				}
				r, e := RestoreFormTCompleteSourceReview(context.Background(), b, in, 1, review)
				if e != nil {
					return
				}
				if r.Readiness().CompleteForSyntheticPreview {
					t.Fatalf("blank required %s admitted", header)
				}
				if raw, e := r.EnvelopeBytes(); e == nil || len(raw) > 0 {
					t.Fatal("blank source emitted envelope")
				}
			})
		}
	}
}
func TestFormTCompleteSourceDirectMonetaryWitnessesAndControlClosure(t *testing.T) {
	b, in := formTCompleteSourceTestInput(t, "A", nil)
	_, r := formTCompleteSourceTestReview(t, b, in)
	p, _ := r.Projection()
	used := map[string]string{}
	for _, f := range p.Facts {
		if f.Value.Type != "decimal_money" {
			continue
		}
		for _, id := range f.ValueWitnessIDs {
			if other := used[id]; other != "" {
				t.Fatalf("monetary leaf reused by %s and %s", other, f.SemanticID)
			}
			used[id] = f.SemanticID
		}
		for _, edge := range f.Components {
			if edge.FactID == f.ID {
				t.Fatal("self-referential control")
			}
			if edge.Role == "" {
				t.Fatal("unlabelled component")
			}
		}
	}
	basics := []string{"basic_wages", "dearness_allowance"}
	for _, s := range basics {
		f := formTCompleteSourceTestFact(t, p, s, "")
		if len(f.ValueWitnessIDs) != 1 || len(f.ControlWitnessIDs) == 0 {
			t.Fatal("missing value/control split")
		}
	}
	for _, semantic := range []string{"gross", "total_deductions", "net_payable"} {
		f := formTCompleteSourceTestFact(t, p, semantic, "")
		if len(f.ValueWitnessIDs) != 0 {
			t.Fatal("uploaded control relabeled as a derived amount")
		}
	}
}

func TestFormTCompleteSourceSafeSharedControlBlockingReasons(t *testing.T) {
	b, in := formTCompleteSourceTestInput(t, "A", func(k string, rows [][]string) [][]string {
		return formTCompleteSourceTestChange(k, "payroll", "Currency", "USD", rows)
	})
	_, r := formTCompleteSourceTestReview(t, b, in)
	ready := r.Readiness()
	if ready.CompleteForSyntheticPreview || len(ready.BlockingReasons) == 0 {
		t.Fatal("missing shared-control blocker")
	}
	found := false
	for i, reason := range ready.BlockingReasons {
		if reason == "control.Currency:SOURCE_DECLARATION_MISSING_OR_UNSUPPORTED" {
			found = true
		}
		if strings.Contains(reason, "USD") || strings.Contains(reason, "table-") || strings.Contains(reason, "source-") {
			t.Fatal("private values in public reason")
		}
		if i > 0 && ready.BlockingReasons[i-1] >= reason {
			t.Fatal("reasons not sorted and deduplicated")
		}
	}
	if !found {
		t.Fatal("currency blocker not actionable")
	}
}
