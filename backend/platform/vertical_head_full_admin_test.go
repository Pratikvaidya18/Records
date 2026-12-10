package platform

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

// Pratik's decision of 10 Dec 2026: the Karma vertical head holds complete
// administrator rights, the same capability set as the system administrator.

func assertVerticalHeadFullAdmin(t *testing.T) {
	t.Helper()
	vh, ok := roleTable["karma_vertical_head"]
	if !ok {
		t.Fatal("karma_vertical_head is missing from the role table")
	}
	sa, ok := roleTable["platform_admin"]
	if !ok {
		t.Fatal("platform_admin is missing from the role table")
	}
	for _, c := range []string{"audit.read", "privacy.manage", "support.grant"} {
		if !contains(vh.Caps, c) {
			t.Errorf("vertical head lacks %s", c)
		}
	}
	got := append([]string(nil), vh.Caps...)
	want := append([]string(nil), sa.Caps...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		var missing, extra []string
		for _, c := range want {
			if !contains(got, c) {
				missing = append(missing, c)
			}
		}
		for _, c := range got {
			if !contains(want, c) {
				extra = append(extra, c)
			}
		}
		t.Errorf("vertical head caps differ from the system administrator's: missing %v, extra %v", missing, extra)
	}
	// the role keeps its own identity
	if vh.Label != "Karma vertical head" || !vh.Admin {
		t.Errorf("vertical head label %q admin %v", vh.Label, vh.Admin)
	}
	// a Karma operator or manager does not gain administrator rights
	for _, id := range []string{"karma_operator", "karma_manager"} {
		for _, c := range []string{"access.manage", "audit.read", "audit.platform", "privacy.manage", "support.grant"} {
			if contains(roleTable[id].Caps, c) {
				t.Errorf("%s gained %s", id, c)
			}
		}
	}
}

func TestVerticalHeadHoldsTheSystemAdministratorCapabilities(t *testing.T) {
	assertVerticalHeadFullAdmin(t)
}

// The vertical head and the system administrator sit in the same Karma desk
// org, so with the same capabilities every capability-guarded route answers
// them alike.
func TestVerticalHeadRoutesMatchTheSystemAdministrator(t *testing.T) {
	e := seeded(t)
	if err := e.srv.EnsureKarmaDesk(false); err != nil {
		t.Fatal(err)
	}
	pratik := e.login("pratik@karmamgmt.com", ShowcasePassword)
	divya := e.login("divya@karmamgmt.com", ShowcasePassword)
	me := divya.do("GET", "/me", nil).json(t)
	if me["role"] != "karma_vertical_head" || me["role_label"] != "Karma vertical head" {
		t.Fatalf("vertical head me %v", me)
	}
	checked := 0
	for _, rt := range e.srv.router.routes {
		if rt.cap == "" {
			continue
		}
		segs := make([]string, len(rt.segs))
		for i, s := range rt.segs {
			if strings.HasPrefix(s, "{") {
				s = "doesnotexist"
			}
			segs[i] = s
		}
		path := "/" + strings.Join(segs, "/")
		isForbidden := func(c *client) bool {
			r := c.do(rt.method, path, map[string]any{})
			return r.Status == http.StatusForbidden && strings.Contains(string(r.Body), `"code":"forbidden"`)
		}
		pf, df := isForbidden(pratik), isForbidden(divya)
		if pf != df {
			t.Errorf("%s %s (%s): system administrator forbidden=%v, vertical head forbidden=%v", rt.method, path, rt.cap, pf, df)
		}
		if df && contains(roleTable["platform_admin"].Caps, rt.cap) {
			t.Errorf("%s %s forbidden for the vertical head although the role holds %s", rt.method, path, rt.cap)
		}
		checked++
	}
	if checked < 100 {
		t.Fatalf("only %d capability routes checked", checked)
	}
}
