package compliance

import "strings"

// ruleStateScope is the list of states a state-bound rule applies to, read
// from the rule's catalogue entry (applies_when.state_scope in
// rules/catalogue.v1.json), so binding a rule to another state is a data
// change, not a code change. Several states may be listed, separated by
// commas or "|". An empty scope binds the rule to no state.
func ruleStateScope(r *Rule) []string {
	if r == nil {
		return nil
	}
	v, _ := r.AppliesWhen["state_scope"].(string)
	var out []string
	for _, s := range strings.FieldsFunc(v, func(c rune) bool { return c == ',' || c == '|' }) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// ruleInStateScope reports whether state is in the rule's catalogue state scope.
func ruleInStateScope(r *Rule, state string) bool {
	for _, s := range ruleStateScope(r) {
		if s == state {
			return true
		}
	}
	return false
}
