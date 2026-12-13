package platform

import (
	"os"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestTenantRowSigsChangeOnlyForChangedTenant(t *testing.T) {
	st := &fileState{Orgs: map[string]workforce.Org{"a": {ID: "a"}, "b": {ID: "b"}}, Locations: map[string]workforce.Location{
		"la": {ID: "la", OrgID: "a"}, "lb": {ID: "lb", OrgID: "b"}}, Datasets: map[string]workforce.Dataset{
		"da": {ID: "da", OrgID: "a", Employees: []workforce.Employee{{Code: "1"}}}, "db": {ID: "db", OrgID: "b"}}}
	s1 := tenantRowSigs(st)
	if s1["a"] == "" || s1["a"] == s1["b"] {
		t.Fatalf("sigs %v", s1)
	}
	if s2 := tenantRowSigs(st); s2["a"] != s1["a"] || s2["b"] != s1["b"] {
		t.Fatal("not stable")
	}
	d := st.Datasets["da"]
	d.Employees = []workforce.Employee{{Code: "1", Name: "x"}}
	st.Datasets["da"] = d
	s3 := tenantRowSigs(st)
	if s3["a"] == s1["a"] || s3["b"] != s1["b"] {
		t.Fatalf("change in a: a %v->%v b %v->%v", s1["a"], s3["a"], s1["b"], s3["b"])
	}
	l := st.Locations["lb"]
	l.Name = "renamed"
	st.Locations["lb"] = l
	if s4 := tenantRowSigs(st); s4["b"] == s3["b"] {
		t.Fatal("location change not seen")
	}
}

// storage/scale.sql carries every statement platform applies on open.
func TestScaleSQLMatchesStorageFile(t *testing.T) {
	b, err := os.ReadFile("../storage/scale.sql")
	if err != nil {
		t.Fatal(err)
	}
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	file := norm(string(b))
	for _, stmt := range scaleStatements() {
		if !strings.Contains(file, norm(stmt)) {
			t.Errorf("storage/scale.sql lacks: %s", norm(stmt))
		}
	}
	if !strings.Contains(file, "Global (not tenant-scoped, no RLS)") {
		t.Error("rate_limit must be documented as global")
	}
}

// Without a database the limits use the in-process store and still apply.
func TestFileStoreUsesMemoryLimiter(t *testing.T) {
	e := newEnv(t)
	if _, ok := e.srv.limits.(*pgLimiterStore); ok {
		t.Fatal("file store must not use the Postgres limiter")
	}
}
