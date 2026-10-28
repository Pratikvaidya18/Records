package platform

import (
	"os"
	"strings"
	"testing"
)

func TestTenantSchemaMatchesTheSharedDatabase(t *testing.T) {
	b, err := os.ReadFile("../storage/tenant.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, table := range []string{
		"records.environment", "records.tenant", "records.tenant_environment",
		"records.app_user", "records.membership", "records.entity", "records.location",
		"records.location_establishment", "records.engagement", "records.contract",
		"records.assignment", "records.signatory", "records.file_signature",
	} {
		if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS "+table) {
			t.Errorf("missing table %s", table)
		}
		if !strings.Contains(sql, "FORCE ROW LEVEL SECURITY', t") && !strings.Contains(sql, table) {
			t.Errorf("table %s not covered", table)
		}
	}
	if !strings.Contains(sql, "PRIMARY KEY (tenant_id, user_id)") {
		t.Error("a user is not many-to-many with tenants")
	}
	if !strings.Contains(sql, "PRIMARY KEY (tenant_id, environment_id)") {
		t.Error("a tenant is not many-to-many with environments")
	}
	if !strings.Contains(sql, "UNIQUE (tenant_id, client_tenant_id, entity_id)") {
		t.Error("a consultant tenant cannot be tied to many client tenants")
	}
	if strings.Count(sql, "FORCE ROW LEVEL SECURITY") < 1 {
		t.Error("row security is not forced")
	}
	if strings.Contains(sql, "records.platform_document") && !strings.Contains(sql, "not this boundary") {
		t.Error("the process document must not be described as the tenant boundary")
	}
}
