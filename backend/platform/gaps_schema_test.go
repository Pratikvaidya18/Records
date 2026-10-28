package platform

import (
	"os"
	"strings"
	"testing"
)

func TestGapsSchemaClosesTheMissingRows(t *testing.T) {
	b, err := os.ReadFile("../storage/gaps.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, need := range []string{
		"records.register_output ADD COLUMN IF NOT EXISTS dataset_id",
		"status <> 'issued' OR dataset_id IS NOT NULL",
		"return_obligation_form",
		"displayed_by",
		"a membership lists a place that does not exist",
		"records.user_session",
		"records.consent",
		"law IN ('dpdp', 'gdpr')",
		"records.payroll_connection",
		"records.wage_handoff",
		"records.advisory_letter",
		"records.excel_request",
		"records.payment_attempt",
		"provider IN ('razorpay')",
		"records.mail_outbox",
		"records_app must not bypass row security",
	} {
		if !strings.Contains(sql, need) {
			t.Errorf("missing %s", need)
		}
	}
}
