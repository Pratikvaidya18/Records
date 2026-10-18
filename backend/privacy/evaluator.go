// Package privacy implements a synthetic policy assessment contract, not legal
// inference or release authority. Every integration dependency is server owned.
package privacy

import (
	"errors"
	"fmt"
	"reflect"
	"time"
)

var ErrDenied = errors.New("privacy denied or unavailable")

type Binding struct {
	Tenant       string `json:"tenant"`
	Organization string `json:"organization"`
}
type Actor struct {
	Subject string
	Binding Binding
}
type Context struct {
	Purpose        string   `json:"purpose"`
	Controller     string   `json:"controller"`
	Processor      string   `json:"processor"`
	DecisionRef    string   `json:"privacyDecisionRef"`
	Classification string   `json:"classification"`
	Compartments   []string `json:"compartments"`
}
type Inventory struct {
	Categories   []string `json:"categories"`
	Fields       []string `json:"fields"`
	Compartments []string `json:"compartments"`
	AgeClass     string   `json:"age_class"`
	FlowIDs      []string `json:"flow_ids"`
}

// Resource is an authoritative immutable version, including its historical lineage.
// Inventory is not accepted from HTTP; Classify must derive it from actual data.
type Resource struct {
	ID        string
	Binding   Binding
	Privacy   Context
	Inventory Inventory
}
type PolicyResolver interface {
	Resolve(string, string, string, time.Time) (Policy, error)
}
type Evaluator struct {
	Registry  PolicyResolver
	Clock     func() time.Time
	Classify  func(Resource) (Inventory, error)
	Authorize func(Actor, string, Resource, Policy, time.Time) bool
	Evidence  func(string, string, time.Time) bool
}

func list(v any) []string {
	a, ok := v.([]any)
	if !ok {
		if s, ok := v.([]string); ok {
			return s
		}
		return nil
	}
	out := make([]string, 0, len(a))
	for _, x := range a {
		s, ok := x.(string)
		if !ok {
			return nil
		}
		out = append(out, s)
	}
	return out
}
func obj(v any) map[string]any {
	if p, ok := v.(Policy); ok {
		return map[string]any(p)
	}
	m, _ := v.(map[string]any)
	return m
}
func str(v any) string { s, _ := v.(string); return s }
func contains(a []string, v string) bool {
	for _, s := range a {
		if s == v {
			return true
		}
	}
	return false
}
func subset(a, b []string) bool {
	for _, s := range a {
		if !contains(b, s) {
			return false
		}
	}
	return true
}
func instant(v any) (time.Time, error) { return policyInstant(v) }
func active(start, end any, now time.Time) bool {
	s, e := instant(start)
	if e != nil {
		return false
	}
	f, e := instant(end)
	return e == nil && !now.Before(s) && now.Before(f)
}
func before(now time.Time, end any) bool { t, e := instant(end); return e == nil && now.Before(t) }

func (e *Evaluator) Check(actor Actor, action string, resources []Resource, request Context) error {
	if e == nil || e.Registry == nil || e.Clock == nil || e.Classify == nil || e.Authorize == nil || e.Evidence == nil || len(resources) == 0 || (action != "read" && action != "write") || !reflect.DeepEqual(request, resources[0].Privacy) {
		return ErrDenied
	}
	now := e.Clock()
	if now.IsZero() {
		return ErrDenied
	}
	for _, r := range resources {
		if r.Binding != actor.Binding {
			return ErrDenied
		}
		p, err := e.Registry.Resolve(actor.Binding.Tenant, actor.Binding.Organization, r.Privacy.DecisionRef, now)
		if err != nil {
			return ErrDenied
		}
		// Resolve is an interface boundary: normalize an immutable JSON copy before
		// validating or inspecting it, including non-default Go slice/map types.
		normalized, normalizeErr := policyCopy(p)
		if normalizeErr != nil {
			return ErrDenied
		}
		p = normalized

		// Never trust a custom resolver's malformed or wrong-owner policy.
		if ValidatePolicy(p) != nil {
			return ErrDenied
		}
		if str(p["tenant"]) != actor.Binding.Tenant || str(p["organization"]) != actor.Binding.Organization || str(p["id"])+"@"+fmt.Sprint(p["version"]) != r.Privacy.DecisionRef || !active(p["valid_from"], p["valid_until"], now) || !before(now, p["review_due"]) {
			return ErrDenied
		}
		c := r.Privacy
		if c.Purpose != str(p["purpose"]) || c.Controller != str(p["controller"]) || c.Processor != str(p["processor"]) || !contains(list(p["allowed_actions"]), action) {
			return ErrDenied
		}
		i, err := e.Classify(r)
		if err != nil || len(i.Categories) == 0 || len(i.Fields) == 0 || len(i.FlowIDs) == 0 {
			return ErrDenied
		}
		if !subset(i.Categories, list(p["categories"])) || !subset(i.Fields, list(p["fields"])) {
			return ErrDenied
		}
		if !subset(i.Compartments, list(p["compartments"])) || !subset(c.Compartments, i.Compartments) || !subset(i.Compartments, c.Compartments) || (len(i.Compartments) > 0 && c.Classification != "restricted") {
			return ErrDenied
		}
		age := obj(p["age_assessments"])
		if _, ok := age[i.AgeClass]; !ok {
			return ErrDenied
		}
		flows := obj(p["flows"])
		for _, id := range i.FlowIDs {
			if _, ok := flows[id]; !ok {
				return ErrDenied
			}
		}
		if !e.Authorize(actor, action, r, p, now) {
			return ErrDenied
		}
		refs := []string{str(p["role_assessment_ref"]), str(p["instructions_ref"]), str(p["notice_ref"]), str(p["screening_ref"]), str(age[i.AgeClass])}
		if str(p["conflict_status"]) == "resolved" {
			refs = append(refs, str(p["conflict_resolution_ref"]))
		}
		for _, cat := range i.Categories {
			b := obj(obj(p["basis_assessments"])[cat])
			ret := obj(obj(p["retention"])[cat])
			refs = append(refs, str(b["basis_ref"]))
			if b["special_category"] == true {
				refs = append(refs, str(b["special_condition_ref"]))
			}
			if b["consent_based"] == true {
				refs = append(refs, str(b["consent_validity_ref"]))
			}
			if !active(ret["start"], ret["end"], now) || !before(now, ret["review_due"]) {
				return ErrDenied
			}
			refs = append(refs, str(ret["authority_ref"]), str(ret["trigger_ref"]))
		}
		for _, id := range i.FlowIDs {
			f := obj(flows[id])
			if !before(now, f["valid_until"]) {
				return ErrDenied
			}
			for _, k := range []string{"vendor_ref", "contract_ref", "transfer_assessment_ref", "localisation_assessment_ref"} {
				refs = append(refs, str(f[k]))
			}
		}
		phases, _ := p["phases"].([]any)
		for _, ph := range phases {
			f := obj(ph)
			refs = append(refs, str(f["source_ref"]), str(f["assessment_ref"]))
		}
		digest, err := Fingerprint(p)
		if err != nil {
			return ErrDenied
		}
		for _, ref := range refs {
			if !e.Evidence(ref, digest, now) {
				return ErrDenied
			}
		}
	}
	return nil
}

// PhaseStatus exposes assessment metadata; it does not determine applicable law.
func PhaseStatus(phase map[string]any, now time.Time) (string, error) {
	confirmed, ok := phase["calendar_confirmed"].(bool)
	if !ok {
		return "", ErrDenied
	}
	at, err := instant(phase["planning_effective_at"])
	if err != nil {
		return "", ErrDenied
	}
	if !confirmed {
		return "planning_date_unconfirmed", nil
	}
	if now.Before(at) {
		return "future", nil
	}
	return "effective", nil
}
