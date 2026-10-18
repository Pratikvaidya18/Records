// Package privacy implements synthetic privacy contracts. Its in-memory registry
// is not a production policy store or a distributed revocation fence.
package privacy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Policy is the exact JSON assessment envelope, not proof of legal approval.
// Decode JSON with json.Decoder.UseNumber: version must be an integer, not 1.0.
type Policy map[string]any

func policyError(reason string) error { return fmt.Errorf("privacy denied: %s", reason) }
func policyText(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }) != ""
}
func policyObject(v any) (map[string]any, bool) { m, ok := v.(map[string]any); return m, ok }
func policyKeys(m map[string]any, keys ...string) bool {
	if len(m) != len(keys) {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}
func policyStrings(v any, nonempty, unique bool) ([]string, bool) {
	a, ok := v.([]any)
	if !ok || (nonempty && len(a) == 0) {
		return nil, false
	}
	result := make([]string, 0, len(a))
	seen := map[string]bool{}
	for _, x := range a {
		if !policyText(x) {
			return nil, false
		}
		s := x.(string)
		if unique && seen[s] {
			return nil, false
		}
		seen[s] = true
		result = append(result, s)
	}
	return result, true
}
func policyInstant(v any) (time.Time, error) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, policyError("invalid timestamp")
	}
	// Assessment timestamps require an explicit timezone. Accept the standard
	// ISO-8601 date/time separator forms used by the Python contract.
	if len(s) > 10 && s[10] == ' ' {
		s = s[:10] + "T" + s[11:]
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z0700", "2006-01-02T15:04:05.999999999Z07", "2006-01-02T15:04Z07:00"} {
		if t, e := time.Parse(layout, s); e == nil {
			_, offset := t.Zone()
			if t.Year() < 1 || offset <= -24*60*60 || offset >= 24*60*60 {
				return time.Time{}, policyError("invalid timestamp")
			}
			return t.UTC().Truncate(time.Microsecond), nil
		}
	}
	return time.Time{}, policyError("invalid timestamp")
}
func policyInterval(start, end, review any) bool {
	a, e1 := policyInstant(start)
	b, e2 := policyInstant(end)
	c, e3 := policyInstant(review)
	return e1 == nil && e2 == nil && e3 == nil && a.Before(b) && a.Before(c) && !c.After(b)
}
func policyVersion(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, e := strconv.ParseInt(string(n), 10, 64)
	return i, e == nil && i > 0
}
func policyDecode(data []byte) (Policy, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var p Policy
	if e := d.Decode(&p); e != nil || p == nil {
		return nil, policyError("malformed policy JSON")
	}
	return p, nil
}
func policyCopy(p Policy) (Policy, error) {
	b, e := policyCanonical(p)
	if e != nil {
		return nil, e
	}
	return policyDecode(b)
}

// ValidatePolicy rejects incomplete, extra, malformed or unresolved assessments.
// Optional evidence fields retain the Python contract's conditional semantics.
func ValidatePolicy(input Policy) error {
	p, e := policyCopy(input)
	if e != nil {
		return e
	}
	if !policyKeys(p, "id", "version", "tenant", "organization", "purpose", "controller", "processor", "role", "role_assessment_ref", "instructions_ref", "facts", "categories", "fields", "compartments", "allowed_actions", "basis_assessments", "notice_ref", "age_assessments", "retention", "flows", "phases", "screening_ref", "conflict_status", "conflict_resolution_ref", "approval_ref", "valid_from", "valid_until", "review_due") {
		return policyError("complete exact policy required")
	}
	for _, k := range []string{"id", "tenant", "organization", "purpose", "controller", "processor", "role_assessment_ref", "instructions_ref", "notice_ref", "screening_ref", "approval_ref"} {
		if !policyText(p[k]) {
			return policyError("missing " + k)
		}
	}
	if _, ok := policyVersion(p["version"]); !ok {
		return policyError("positive policy version required")
	}
	role, _ := p["role"].(string)
	if role != "processor" && role != "controller" && role != "joint_controller" {
		return policyError("role unresolved")
	}
	if p["controller"] == p["processor"] {
		return policyError("controller/processor identity conflict requires separate role records")
	}
	conflict, _ := p["conflict_status"].(string)
	if conflict != "none" && conflict != "resolved" {
		return policyError("unresolved legal conflict")
	}
	if conflict == "resolved" && !policyText(p["conflict_resolution_ref"]) {
		return policyError("conflict resolution missing")
	}
	facts, ok := policyObject(p["facts"])
	if !ok || !policyKeys(facts, "establishment", "targeting", "monitoring", "processing_locations", "person_locations", "jurisdictions", "source_collection") {
		return policyError("applicability facts missing")
	}
	for _, v := range facts {
		if !policyText(v) || v == "unknown" || v == "conflicting" {
			return policyError("unknown applicability facts")
		}
	}
	cats, ok := policyStrings(p["categories"], true, true)
	if !ok {
		return policyError("missing categories")
	}
	if _, ok := policyStrings(p["fields"], true, true); !ok {
		return policyError("missing fields")
	}
	actions, ok := policyStrings(p["allowed_actions"], true, true)
	if !ok {
		return policyError("missing allowed_actions")
	}
	for _, a := range actions {
		if a != "read" && a != "write" {
			return policyError("unsupported action")
		}
	}
	if _, ok := policyStrings(p["compartments"], false, false); !ok {
		return policyError("compartments required")
	}
	if !policyInterval(p["valid_from"], p["valid_until"], p["review_due"]) {
		return policyError("invalid validity or review deadline")
	}
	basis, ok := policyObject(p["basis_assessments"])
	if !ok || !policyKeys(basis, cats...) {
		return policyError("category basis assessment required")
	}
	for _, v := range basis {
		b, ok := policyObject(v)
		if !ok || !policyKeys(b, "basis_ref", "special_category", "special_condition_ref", "consent_based", "consent_validity_ref") {
			return policyError("basis shape")
		}
		special, sok := b["special_category"].(bool)
		consent, cok := b["consent_based"].(bool)
		if !policyText(b["basis_ref"]) || !sok || !cok {
			return policyError("basis unresolved")
		}
		if special && !policyText(b["special_condition_ref"]) {
			return policyError("special condition missing")
		}
		if consent && !policyText(b["consent_validity_ref"]) {
			return policyError("consent validity missing")
		}
	}
	ages, ok := policyObject(p["age_assessments"])
	if !ok {
		return policyError("age assessment required")
	}
	if _, ok := ages["adult"]; !ok {
		return policyError("age assessment required")
	}
	for k, v := range ages {
		if (k != "adult" && k != "minor" && k != "unknown") || !policyText(v) {
			return policyError("age assessment unresolved")
		}
	}
	retention, ok := policyObject(p["retention"])
	if !ok || !policyKeys(retention, cats...) {
		return policyError("category retention required")
	}
	for _, v := range retention {
		r, ok := policyObject(v)
		if !ok || !policyKeys(r, "authority_ref", "trigger_ref", "start", "end", "review_due", "hold_refs") {
			return policyError("retention shape")
		}
		_, holds := policyStrings(r["hold_refs"], false, false)
		if !policyText(r["authority_ref"]) || !policyText(r["trigger_ref"]) || !holds {
			return policyError("retention evidence missing")
		}
		if !policyInterval(r["start"], r["end"], r["review_due"]) {
			return policyError("finite retention required")
		}
	}
	flows, ok := policyObject(p["flows"])
	if !ok || len(flows) == 0 {
		return policyError("complete processing flow inventory required")
	}
	for _, v := range flows {
		f, ok := policyObject(v)
		if !ok || !policyKeys(f, "vendor_ref", "contract_ref", "locations", "transfer_assessment_ref", "localisation_assessment_ref", "valid_until") {
			return policyError("flow shape")
		}
		for _, k := range []string{"vendor_ref", "contract_ref", "transfer_assessment_ref", "localisation_assessment_ref"} {
			if !policyText(f[k]) {
				return policyError("flow approval missing")
			}
		}
		if _, ok := policyStrings(f["locations"], true, true); !ok {
			return policyError("flow approval missing")
		}
		if _, e := policyInstant(f["valid_until"]); e != nil {
			return e
		}
	}
	phases, ok := p["phases"].([]any)
	if !ok || len(phases) == 0 {
		return policyError("effective phases required")
	}
	for _, v := range phases {
		ph, ok := policyObject(v)
		if !ok || !policyKeys(ph, "regime", "source_ref", "commencement_formula", "planning_effective_at", "calendar_confirmed", "assessment_ref") {
			return policyError("phase shape")
		}
		for _, k := range []string{"regime", "source_ref", "commencement_formula", "assessment_ref"} {
			if !policyText(ph[k]) {
				return policyError("phase evidence missing")
			}
		}
		if _, e := policyInstant(ph["planning_effective_at"]); e != nil {
			return e
		}
		if _, ok := ph["calendar_confirmed"].(bool); !ok {
			return policyError("calendar confirmation missing")
		}
	}
	return nil
}

// Fingerprint matches Python json.dumps(sort_keys=True, separators=(',', ':'),
// ensure_ascii=True, allow_nan=False), including surrogate-pair Unicode escaping.
func Fingerprint(p Policy) (string, error) {
	b, e := policyCanonical(p)
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func policyCanonical(v any) ([]byte, error) {
	var b bytes.Buffer
	if e := policyEncode(&b, reflect.ValueOf(v), 0); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func policyQuote(b *bytes.Buffer, s string) error {
	if !utf8.ValidString(s) {
		return policyError("invalid UTF-8")
	}
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r >= 0x7f {
				if r <= 0xffff {
					fmt.Fprintf(b, `\u%04x`, r)
				} else {
					a, c := utf16.EncodeRune(r)
					fmt.Fprintf(b, `\u%04x\u%04x`, a, c)
				}
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return nil
}
func policyFloat(f float64) (string, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", policyError("non-finite JSON number")
	}
	format := byte('f')
	if f != 0 && (math.Abs(f) < 1e-4 || math.Abs(f) >= 1e16) {
		format = 'e'
	}
	s := strconv.FormatFloat(f, format, -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return s, nil
}
func policyEncode(b *bytes.Buffer, v reflect.Value, depth int) error {
	if depth > 128 {
		return policyError("JSON nesting exceeds bound")
	}
	if !v.IsValid() {
		b.WriteString("null")
		return nil
	}
	if v.Kind() == reflect.Interface {
		if v.IsNil() {
			b.WriteString("null")
			return nil
		}
		return policyEncode(b, v.Elem(), depth+1)
	}
	if v.Type() == reflect.TypeOf(json.Number("")) {
		n := v.Interface().(json.Number)
		s := string(n)
		if !json.Valid([]byte(s)) || s == "" {
			return policyError("malformed JSON number")
		}
		if !strings.ContainsAny(s, ".eE") {
			i, ok := new(big.Int).SetString(s, 10)
			if !ok {
				return policyError("malformed JSON number")
			}
			b.WriteString(i.String())
			return nil
		}
		f, e := strconv.ParseFloat(s, 64)
		if e != nil {
			return policyError("invalid JSON number")
		}
		s, e = policyFloat(f)
		if e != nil {
			return e
		}
		b.WriteString(s)
		return nil
	}
	switch v.Kind() {
	case reflect.Bool:
		b.WriteString(strconv.FormatBool(v.Bool()))
	case reflect.String:
		return policyQuote(b, v.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		b.WriteString(strconv.FormatInt(v.Int(), 10))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		b.WriteString(strconv.FormatUint(v.Uint(), 10))
	case reflect.Float32, reflect.Float64:
		s, e := policyFloat(v.Float())
		if e != nil {
			return e
		}
		b.WriteString(s)
	case reflect.Map:
		if v.IsNil() {
			b.WriteString("null")
			return nil
		}
		if v.Type().Key().Kind() != reflect.String {
			return policyError("JSON object keys must be strings")
		}
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if e := policyQuote(b, k.String()); e != nil {
				return e
			}
			b.WriteByte(':')
			if e := policyEncode(b, v.MapIndex(k), depth+1); e != nil {
				return e
			}
		}
		b.WriteByte('}')
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			b.WriteString("null")
			return nil
		}
		b.WriteByte('[')
		for i := 0; i < v.Len(); i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			if e := policyEncode(b, v.Index(i), depth+1); e != nil {
				return e
			}
		}
		b.WriteByte(']')
	default:
		return policyError("unsupported JSON value")
	}
	return nil
}

type policyKey struct {
	tenant, organization, id string
	version                  int64
}
type policyHead struct{ tenant, organization, id string }
type policyRevocation struct{ tenant, organization, ref string }

// Registry is a synthetic-only, append-only local registry. Approval callbacks
// must verify exact-version approval and current authority, never just strings.
// It does not provide production durability or final-disclosure revision fencing.
type Registry struct {
	mu       sync.RWMutex
	versions map[policyKey][]byte
	heads    map[policyHead]int64
	revoked  map[policyRevocation]bool
	verify   func(string, string, time.Time) bool
}

func NewRegistry(verifier func(string, string, time.Time) bool) (*Registry, error) {
	if verifier == nil {
		return nil, policyError("approval verifier required")
	}
	return &Registry{versions: map[policyKey][]byte{}, heads: map[policyHead]int64{}, revoked: map[policyRevocation]bool{}, verify: verifier}, nil
}
func policyVerify(fn func(string, string, time.Time) bool, ref, digest string, now time.Time) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return fn != nil && fn(ref, digest, now)
}
func (r *Registry) Adopt(input Policy, now time.Time) (string, error) {
	if r == nil || r.verify == nil {
		return "", policyError("approval verifier required")
	}
	p, e := policyCopy(input)
	if e != nil {
		return "", e
	}
	if e = ValidatePolicy(p); e != nil {
		return "", e
	}
	version, _ := policyVersion(p["version"])
	k := policyKey{p["tenant"].(string), p["organization"].(string), p["id"].(string), version}
	h := policyHead{k.tenant, k.organization, k.id}
	r.mu.RLock()
	_, exists := r.versions[k]
	head := r.heads[h]
	r.mu.RUnlock()
	if exists {
		return "", policyError("immutable policy version")
	}
	if version != head+1 {
		return "", policyError("sequential policy version required")
	}
	digest, e := Fingerprint(p)
	if e != nil {
		return "", e
	}
	// Call external trusted code outside the mutex; atomically recheck the head
	// before committing so concurrent adoptions cannot overwrite a version.
	if !policyVerify(r.verify, p["approval_ref"].(string), digest, now) {
		return "", policyError("approval unverified")
	}
	data, e := policyCanonical(p)
	if e != nil {
		return "", e
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.versions[k]; ok {
		return "", policyError("immutable policy version")
	}
	if version != r.heads[h]+1 {
		return "", policyError("sequential policy version required")
	}
	r.versions[k] = data
	r.heads[h] = version
	return k.id + "@" + strconv.FormatInt(version, 10), nil
}

// Revoke is for the trusted internal policy service, never a public request route.
func (r *Registry) Revoke(tenant, organization, ref string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.revoked == nil {
		r.revoked = map[policyRevocation]bool{}
	}
	r.revoked[policyRevocation{tenant, organization, ref}] = true
}
func (r *Registry) Resolve(tenant, organization, ref string, now time.Time) (Policy, error) {
	if r == nil || r.verify == nil {
		return nil, policyError("approval verifier required")
	}
	id, v, ok := strings.Cut(ref, "@")
	if i := strings.LastIndex(ref, "@"); i >= 0 {
		id, v, ok = ref[:i], ref[i+1:], true
	}
	version, e := strconv.ParseInt(v, 10, 64)
	if !ok || e != nil || version <= 0 || strconv.FormatInt(version, 10) != v {
		return nil, policyError("invalid policy reference")
	}
	k := policyKey{tenant, organization, id, version}
	h := policyHead{tenant, organization, id}
	rev := policyRevocation{tenant, organization, ref}
	r.mu.RLock()
	data, exists := r.versions[k]
	revoked := r.revoked[rev]
	head := r.heads[h]
	r.mu.RUnlock()
	if revoked {
		return nil, policyError("policy revoked")
	}
	if !exists {
		return nil, policyError("unknown policy")
	}
	if head != version {
		return nil, policyError("policy superseded")
	}
	p, e := policyDecode(data)
	if e != nil {
		return nil, e
	}
	start, e1 := policyInstant(p["valid_from"])
	end, e2 := policyInstant(p["valid_until"])
	review, e3 := policyInstant(p["review_due"])
	if errors.Join(e1, e2, e3) != nil || now.Before(start) || !now.Before(end) {
		return nil, policyError("policy outside validity")
	}
	if !now.Before(review) {
		return nil, policyError("policy review overdue")
	}
	digest, e := Fingerprint(p)
	if e != nil {
		return nil, e
	}
	if !policyVerify(r.verify, p["approval_ref"].(string), digest, now) {
		return nil, policyError("current approval invalid")
	}
	// Catch revocation/supersession performed during the verifier callback.
	r.mu.RLock()
	revoked = r.revoked[rev]
	head = r.heads[h]
	r.mu.RUnlock()
	if revoked || head != version {
		return nil, policyError("policy revoked or superseded")
	}
	return p, nil
}
