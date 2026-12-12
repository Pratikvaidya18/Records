package statutory

import (
	"math/big"
	"sort"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// skillLabel prints a skill category code as the words registers use
// ("semi_skilled" -> "Semi-skilled"); unknown values print as supplied.
func skillLabel(k string) string {
	switch k {
	case "unskilled":
		return "Unskilled"
	case "semi_skilled":
		return "Semi-skilled"
	case "skilled":
		return "Skilled"
	case "highly_skilled":
		return "Highly skilled"
	}
	return k
}

// categoryOrder is the print order of skill categories in category registers.
var categoryOrder = map[string]int{"unskilled": 0, "semi_skilled": 1, "skilled": 2, "highly_skilled": 3}

// buildCategoryRows fills a category register (Equal Remuneration Form D):
// one row per skill category. Counts come from the members' gender; every
// other column prints the members' common value, the range "min – max" when
// numeric values differ, or the distinct values when text differs. A column
// is blank (a missing fact) when any member's value is not supplied, so a
// partial figure is never printed. Totals are not computed: the columns are
// rates and counts per category, not amounts payable.
func buildCategoryRows(m *docModel, res *resolver, members []rowCtx, unknown map[string]bool,
	addMissing func(col, binding, emp, reason string)) {
	groups := map[string][]rowCtx{}
	var keys []string
	for _, rc := range members {
		k := ""
		if rc.emp != nil {
			k = rc.emp.SkillCategory
		}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], rc)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		oi, iok := categoryOrder[keys[i]]
		oj, jok := categoryOrder[keys[j]]
		switch {
		case keys[i] == "" || keys[j] == "":
			return keys[j] == "" && keys[i] != ""
		case iok && jok:
			return oi < oj
		case iok != jok:
			return iok
		}
		return keys[i] < keys[j]
	})
	for i := range m.Money {
		m.Money[i] = false
	}
	for gi, k := range keys {
		g := groups[k]
		row := make([]string, len(m.Columns))
		ref := "category:" + k
		for j, c := range m.Columns {
			if unknown[c.Binding] {
				continue
			}
			var v string
			switch c.Binding {
			case "calc.serial":
				v = strconv.Itoa(gi + 1)
			case "calc.count_men", "calc.count_women":
				var emps []workforce.Employee
				for _, rc := range g {
					if rc.emp != nil {
						emps = append(emps, *rc.emp)
					}
				}
				gender := "M"
				if c.Binding == "calc.count_women" {
					gender = "F"
				}
				v = countGender(emps, nil, gender)
			default:
				var vals []string
				st := resOK
				for _, rc := range g {
					rc.serial = gi + 1
					x, s := res.cell(c.Binding, rc)
					st = s
					if s != resOK {
						break
					}
					if x == "" {
						vals = nil
						break
					}
					vals = append(vals, x)
				}
				if st != resOK {
					continue
				}
				v = summarise(vals)
			}
			row[j] = v
			if v == "" && c.Binding != "" {
				addMissing(colName(c), c.Binding, ref, "value_not_supplied")
			}
		}
		m.Rows = append(m.Rows, row)
		m.RowRef = append(m.RowRef, ref)
	}
}

// summarise reduces one column's member values to a single printed value.
func summarise(vals []string) string {
	if len(vals) == 0 {
		return ""
	}
	distinct := []string{}
	seen := map[string]bool{}
	numeric := true
	for _, v := range vals {
		if !seen[v] {
			seen[v] = true
			distinct = append(distinct, v)
		}
		numeric = numeric && isNumeric(v)
	}
	if len(distinct) == 1 {
		return distinct[0]
	}
	if numeric {
		lo, hi := distinct[0], distinct[0]
		for _, v := range distinct[1:] {
			if cmpDecimal(v, lo) < 0 {
				lo = v
			}
			if cmpDecimal(v, hi) > 0 {
				hi = v
			}
		}
		return lo + " – " + hi
	}
	sort.Strings(distinct)
	return strings.Join(distinct, "; ")
}

func cmpDecimal(a, b string) int {
	x, _ := new(big.Rat).SetString(a)
	y, _ := new(big.Rat).SetString(b)
	return x.Cmp(y)
}
