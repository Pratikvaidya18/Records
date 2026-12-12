package workforce

import "testing"

// Two clients both use employee code "001": a record finds its own client's
// person, never the other client's.
func TestEmployeeIndexScopesCodesPerClient(t *testing.T) {
	locs := []Location{
		{ID: "a1", Name: "Head Office", EntityID: "client-a"},
		{ID: "a2", Name: "Plant", EntityID: "client-a"},
		{ID: "b1", Name: "Head Office", EntityID: "client-b"},
		{ID: "legacy", Name: "Old Site"}, // in no client yet
	}
	emps := []Employee{
		{Code: "001", Name: "Asha", LocationID: "a1"},
		{Code: "001", Name: "Bilal", LocationID: "b1"},
		{Code: "002", Name: "Chitra", LocationID: "a1"},
		{Code: "003", Name: "Dev", LocationID: "legacy"},
	}
	x := NewEmployeeIndex(emps, locs)
	name := func(code, loc string) string {
		if e := x.Find(code, loc); e != nil {
			return e.Name
		}
		return ""
	}
	for _, c := range []struct{ code, loc, want string }{
		{"001", "a1", "Asha"},
		{"001", "a2", "Asha"}, // same client, another place
		{"001", "b1", "Bilal"},
		{"002", "b1", ""}, // client A's 002 is not client B's
		{"002", "a2", "Chitra"},
		{"003", "b1", "Dev"},       // an employee in no client is not excluded
		{"001", "Head Office", ""}, // a name two clients share: no guess
		{"001", "Plant", "Asha"},
		{"001", "elsewhere", ""}, // unknown place, two clients' people
		{"009", "a1", ""},
	} {
		if got := name(c.code, c.loc); got != c.want {
			t.Errorf("Find(%q, %q) = %q, want %q", c.code, c.loc, got, c.want)
		}
	}
	if x.SameClient(emps[1], "a1") || !x.SameClient(emps[0], "a2") || !x.SameClient(emps[3], "a1") {
		t.Fatal("SameClient")
	}
}
