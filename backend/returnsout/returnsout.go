// Package returnsout generates statutory return files from a workforce
// dataset: the EPF ECR 2.0 upload text file, the ESIC monthly contribution
// upload sheet and Karnataka/Maharashtra professional tax statements.
//
// Prepared from your data for upload; Records does not file returns. Verify
// on the portal before submission.
//
// Every amount is computed with exact decimal arithmetic (math/big.Rat via
// the compliance package helpers) from the effective-dated parameters in
// compliance/params.v1.json. A fact that is not supplied is never written as
// zero: the member's line is withheld and the reason is listed. Every field
// rule carries a source and a provenance status (see FieldRules).
package returnsout

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// Version is recorded in each result.
const Version = "returnsout-1.0"

// Generator implements workforce.ReturnGenerator.
type Generator struct {
	eng  *compliance.Engine
	reg  *compliance.Registry
	rend workforce.Renderer // statements (PT); may be nil when only uploads are needed
	cfg  Config
}

var _ workforce.ReturnGenerator = (*Generator)(nil)

// New returns a generator over the compliance engine's parameters. rend
// renders the PT statement PDF/XLSX in the statutory register style.
// cfg locates the owner's return templates (formats/returns_karma_v0.9).
func New(eng *compliance.Engine, rend workforce.Renderer, cfg Config) *Generator {
	return &Generator{eng: eng, reg: eng.Registry(), rend: rend, cfg: cfg}
}

// RuleKey finds the calendar rule an item id was computed from.
func (g *Generator) RuleKey(item workforce.ReturnDue) (string, bool) {
	for _, k := range compliance.DueRuleKeys() {
		if compliance.ReturnID(k, item.LocationID, item.Period) == item.ID {
			return k, true
		}
	}
	return "", false
}

// Supports reports whether a rule has a generated format.
func (g *Generator) Supports(ruleKey string) bool { return true }

// SupportedRules lists the rule keys with a generated format.
func SupportedRules() []string {
	out := make([]string, 0, len(generatorByRule))
	for k := range generatorByRule {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Generate computes the output for one return instance.
func (g *Generator) Generate(ctx context.Context, req workforce.ReturnOutputRequest) (*workforce.ReturnOutputResult, error) {
	spec, specific := generatorByRule[req.RuleKey]
	first, last, dim, ok := compliance.PeriodBounds(req.Return.Period)
	if !ok {
		return nil, &workforce.ReturnRequestError{Code: "invalid_period", Msg: "period must be YYYY-MM"}
	}
	if req.Location.ID == "" || req.Location.ID != req.Return.LocationID {
		return nil, &workforce.ReturnRequestError{Code: "invalid_location", Msg: "the request location does not match the return item"}
	}
	c := &run{g: g, req: req, first: first, last: last, dim: dim, emps: map[string]*workforce.Employee{}, seenParam: map[string]bool{}, ids: map[string]int{}}
	for i := range req.Dataset.Employees {
		e := &req.Dataset.Employees[i]
		if _, dup := c.emps[e.Code]; !dup && e.Code != "" {
			c.emps[e.Code] = e
		}
	}
	for i := range req.Dataset.Months {
		m := &req.Dataset.Months[i]
		if m.LocationID == req.Location.ID && m.Period == req.Return.Period {
			c.recs = append(c.recs, m)
		}
	}
	sort.SliceStable(c.recs, func(a, b int) bool { return c.recs[a].EmployeeCode < c.recs[b].EmployeeCode })
	fmtName := spec.Format
	if fmtName == "" {
		fmtName = "return_statement"
	}
	c.res = &workforce.ReturnOutputResult{Format: fmtName, FormatVersion: Version,
		Files: []workforce.ReturnOutputFile{}, Lines: []workforce.ReturnMemberLine{}, Findings: []workforce.Finding{},
		FieldRules: []workforce.ReturnFieldRule{}, Parameters: []workforce.ParamUse{}, Totals: map[string]string{},
		Note: workforce.ReturnOutputNote}
	if len(c.recs) == 0 {
		c.finding("RET_NO_RECORDS", "error", true, "", "", "", "month records for this location and period",
			fmt.Sprintf("The dataset has no month records for %s in %s; nothing was generated.", req.Location.Name, req.Return.Period), engineering("Records needs the month records of the return's location and wage period."))
	}
	var err error
	switch spec.Kind {
	case "ecr":
		err = c.ecr(ctx)
	case "esic":
		err = c.esic(ctx)
	case "lwf":
		err = c.lwf(ctx, spec)
	case "pt":
		err = c.pt(ctx, spec.State)
	default:
		if !specific {
			err = c.statement(ctx)
		}
	}
	if err != nil {
		return nil, err
	}
	c.finish()
	return c.res, nil
}

// ---------- shared run state ----------

type run struct {
	g             *Generator
	req           workforce.ReturnOutputRequest
	first, last   string
	dim           int
	emps          map[string]*workforce.Employee
	recs          []*workforce.MonthRecord
	res           *workforce.ReturnOutputResult
	seenParam     map[string]bool
	ids           map[string]int
	warnedDataset map[string]bool
}

func engineering(note string) workforce.Provenance {
	return workforce.Provenance{Source: "Records engineering default (" + Version + ")", Status: "engineering_default", Note: note}
}

func (c *run) finding(check, sev string, blocking bool, emp, field, observed, expected, msg string, rule workforce.Provenance) {
	f := workforce.Finding{Tier: "output", Check: check, Severity: sev, Blocking: blocking, Employee: emp,
		LocationID: c.req.Location.ID, Period: c.req.Return.Period, Field: field, Observed: observed, Expected: expected,
		Message: msg, Rule: rule}
	base := strings.Join([]string{check, f.Period, f.LocationID, emp, field}, ":")
	c.ids[base]++
	f.ID = base
	if n := c.ids[base]; n > 1 {
		f.ID = fmt.Sprintf("%s#%d", base, n)
	}
	c.res.Findings = append(c.res.Findings, f)
}

// datasetWarning records a dataset-level assumption once.
func (c *run) datasetWarning(key, check, field, msg string, rule workforce.Provenance) {
	if c.warnedDataset == nil {
		c.warnedDataset = map[string]bool{}
	}
	if c.warnedDataset[key] {
		return
	}
	c.warnedDataset[key] = true
	c.finding(check, "warning", false, "", field, "", "", msg, rule)
}

func (c *run) use(p compliance.Param) {
	u := p.Use()
	k := u.Key + "@" + u.EffectiveFrom
	if !c.seenParam[k] {
		c.seenParam[k] = true
		c.res.Parameters = append(c.res.Parameters, u)
	}
}

func (c *run) rule(field, rule string, prov workforce.Provenance) {
	c.res.FieldRules = append(c.res.FieldRules, workforce.ReturnFieldRule{Field: field, Rule: rule, Provenance: prov})
}

func (c *run) finish() {
	switch {
	case len(c.res.Files) == 0:
		c.res.Status = "blocked"
		// A blocked result always names a blocking reason the user can act
		// on (AI-T-01, sweep 2bcae11: the ESI return came back blocked with
		// only informational findings).
		blocking := false
		for _, f := range c.res.Findings {
			blocking = blocking || f.Blocking
		}
		if !blocking {
			c.finding("RET_NO_FILE", "error", true, "", "", "", "at least one line to file",
				"No file was produced: no employee line qualified for this return in the period, and no other check blocked it. Check the employees and month records for this location and period.", engineering(""))
		}
	default:
		c.res.Status = "ready"
		for _, f := range c.res.Findings {
			if f.Severity != "info" {
				c.res.Status = "ready_with_warnings"
				break
			}
		}
	}
}

func (c *run) addFile(name, ctype, kind, variant, desc string, lines int, data []byte) {
	c.res.Files = append(c.res.Files, workforce.ReturnOutputFile{Name: name, ContentType: ctype, Size: len(data),
		SHA256: sha256Hex(data), Kind: kind, Variant: variant, Lines: lines, Description: desc, Data: data})
}

// ---------- helpers ----------

var nonSlug = regexp.MustCompile(`[^A-Za-z0-9]+`)

// slug makes a short ASCII file-name part from a location name.
func slug(s string) string {
	out := strings.Trim(nonSlug.ReplaceAllString(s, "-"), "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	if out == "" {
		out = "location"
	}
	return out
}

func dec(s string) (*big.Rat, bool, error) { return compliance.ParseDec(s) }

func intStr(r *big.Rat) string { return compliance.RoundHalfUp(r, 0).FloatString(0) }

func isWhole(r *big.Rat) bool { return r.IsInt() }

// dmy formats YYYY-MM-DD as DD/MM/YYYY.
func dmy(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return ""
	}
	return t.Format("02/01/2006")
}

func validDate(d string) bool { _, err := time.Parse("2006-01-02", d); return err == nil }

// hasKey reports whether any record carries a non-blank value for key in
// the map chosen by pick.
func hasKey(recs []*workforce.MonthRecord, pick func(*workforce.MonthRecord) map[string]string, key string) bool {
	for _, r := range recs {
		if strings.TrimSpace(pick(r)[key]) != "" {
			return true
		}
	}
	return false
}

func earnings(m *workforce.MonthRecord) map[string]string   { return m.Earnings }
func deductions(m *workforce.MonthRecord) map[string]string { return m.Deductions }
