package platform

import (
	"encoding/json"
	"testing"
)

// karmaDeskEnv seeds the five Karma desk sign-ins (synthetic org, test data dir).
func karmaDeskEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newEnv(t)
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	return e
}

func memberIDByEmail(t *testing.T, c *client, email string) string {
	t.Helper()
	for _, x := range c.do("GET", "/members", nil).json(t)["items"].([]any) {
		m := x.(map[string]any)
		if m["email"] == email {
			return m["id"].(string)
		}
	}
	t.Fatalf("no member %s", email)
	return ""
}

func meCaps(t *testing.T, c *client) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, x := range c.do("GET", "/me", nil).json(t)["capabilities"].([]any) {
		out[x.(string)] = true
	}
	return out
}

// Every desk administrator can tick GOV01 for the preparer, the grant is
// stored, and a fresh read (and the preparer's own next request) shows it.
func TestAccessSaveGOV01PersistsForEveryAdmin(t *testing.T) {
	for _, admin := range []string{"pratik@karmamgmt.com", "divya@karmamgmt.com", "abhishek@karmamgmt.com"} {
		t.Run(admin, func(t *testing.T) {
			e := karmaDeskEnv(t)
			a := e.login(admin, ShowcasePassword)
			id := memberIDByEmail(t, a, "tejaswi@karmamgmt.com")
			before := a.do("GET", "/members/"+id+"/grants", nil)
			if before.Status != 200 {
				t.Fatalf("read grants %d %s", before.Status, before.Body)
			}
			g := before.json(t)
			if g["customised"] != false {
				t.Fatalf("fresh preparer is already customised: %v", g["customised"])
			}
			ticks := map[string]map[string]bool{}
			if b, _ := json.Marshal(g["ticks"]); json.Unmarshal(b, &ticks) != nil {
				t.Fatal("ticks not an object")
			}
			if ticks["GOV01"]["view"] {
				t.Fatal("GOV01 already ticked for a preparer")
			}
			ticks["GOV01"] = map[string]bool{"view": true, "edit": true}
			put := a.do("PUT", "/members/"+id+"/grants", map[string]any{"ticks": ticks, "notify": map[string]any{"email": true}})
			if put.Status != 200 {
				t.Fatalf("save %d %s", put.Status, put.Body)
			}
			// Re-read with a new session: the tick is stored, not just echoed.
			b := e.login(admin, ShowcasePassword)
			after := b.do("GET", "/members/"+id+"/grants", nil).json(t)
			got := after["ticks"].(map[string]any)["GOV01"].(map[string]any)
			if after["customised"] != true || got["view"] != true || got["edit"] != true {
				t.Fatalf("after reload: customised %v GOV01 %v", after["customised"], got)
			}
			// The preparer now holds the GOV01 capabilities.
			tej := e.login("tejaswi@karmamgmt.com", ShowcasePassword)
			if c := meCaps(t, tej); !c["layout.read"] || !c["layout.write"] {
				t.Fatalf("preparer caps after GOV01 tick: layout.read=%v layout.write=%v", c["layout.read"], c["layout.write"])
			}
		})
	}
}

// The preparer cannot open anyone's access matrix.
func TestAccessSavePreparerCannotManage(t *testing.T) {
	e := karmaDeskEnv(t)
	adm := e.login("abhishek@karmamgmt.com", ShowcasePassword)
	id := memberIDByEmail(t, adm, "abhishek@karmamgmt.com")
	tej := e.login("tejaswi@karmamgmt.com", ShowcasePassword)
	if r := tej.do("PUT", "/members/"+id+"/grants", map[string]any{"ticks": map[string]any{}}); r.Status != 403 {
		t.Fatalf("preparer saved someone's access: %d", r.Status)
	}
}
