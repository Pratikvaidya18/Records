package platform

import (
	"os"
	"strings"
	"testing"
)

func TestCommercialSchemaBillsSuccessOnceAndKeepsThePayerApart(t *testing.T) {
	b, err := os.ReadFile("../storage/commercial.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, table := range []string{
		"records.commercial_account", "records.account_beneficiary", "records.offer", "records.offer_version",
		"records.quote", "records.quote_line", "records.customer_order", "records.order_line",
		"records.invoice", "records.invoice_line", "records.credit_note", "records.payment",
		"records.entitlement", "records.usage_definition", "records.usage_reservation", "records.usage_event",
		"records.usage_adjustment", "records.usage_dispute", "records.mandate", "records.period_close",
		"records.corporate_group", "records.group_link", "records.format_discussion", "records.return_submission",
		"records.deployment_profile", "records.collection_account", "records.remittance",
	} {
		if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS "+table) {
			t.Errorf("missing %s", table)
		}
	}
	for _, need := range []string{
		"PRIMARY KEY (beneficiary_tenant_id, subject_kind, subject_id)",
		"period is closed",
		"pricing_mode IN ('quote', 'fixed', 'usage')",
		"status IN ('pending', 'confirmed', 'failed', 'uncertain')",
		"The payer is not the record owner",
		"Card numbers are not a column",
	} {
		if !strings.Contains(sql, need) {
			t.Errorf("missing decision %s", need)
		}
	}
	if strings.Contains(sql, "card_number") || strings.Contains(sql, "pan ") {
		t.Error("a card number must not be stored")
	}
}
