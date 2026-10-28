package platform

import (
	"os"
	"strings"
	"testing"
)

func TestProductSchemaKeepsTheHotPathAndTheBoundary(t *testing.T) {
	b, err := os.ReadFile("../storage/product.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, table := range []string{
		"records.format", "records.format_version", "records.validation_pack", "records.synonym",
		"records.tenant_format", "records.mapping_template", "records.mapping_template_version",
		"records.synonym_proposal", "records.dataset", "records.employee", "records.month_fact",
		"records.validation_run", "records.validation_finding", "records.register_run",
		"records.register_output", "records.download_job", "records.return_obligation",
		"records.return_filing", "records.notice_display", "records.inspector_notice",
		"records.subscription", "records.audit_event",
		"records.domain", "records.jurisdiction", "records.ruleset", "records.tenant_domain",
		"records.establishment_class", "records.coverage_statement",
	} {
		if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS "+table) {
			t.Errorf("missing %s", table)
		}
	}
	for _, need := range []string{
		"mapping_template_fingerprint",
		"register_output_lookup",
		"validation_finding_code",
		"an issued file is not rewritten",
		"PRIMARY KEY (tenant_id, location_id, employee_id, period)",
		"CHECK (channel IN ('online', 'offline', 'portal'))",
		"kind IN ('register', 'return', 'notice', 'abstract'",
		"Payroll cells are not",
	} {
		if !strings.Contains(sql, need) {
			t.Errorf("missing decision %s", need)
		}
	}
	if strings.Contains(sql, "CREATE TABLE IF NOT EXISTS records.platform_document") {
		t.Error("the process cache must not be redefined as a product table")
	}
}
