// Command archcheck reports import-rule violations (see arch.rules).
// Report-only: exits 0 unless -strict is given.
//
//	cd backend && go run ./tools/archcheck [-rules tools/archcheck/arch.rules] [-strict]
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

type rule struct {
	from, to []string
	line     int
	text     string
}

type pkg struct {
	ImportPath                         string
	Imports, TestImports, XTestImports []string
}

func parseRules(path string) ([]rule, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []rule
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if !strings.HasPrefix(l, "deny ") || !strings.Contains(l, "->") {
			return nil, fmt.Errorf("%s:%d: expected 'deny A -> B'", path, n)
		}
		parts := strings.SplitN(strings.TrimPrefix(l, "deny "), "->", 2)
		out = append(out, rule{strings.Split(strings.TrimSpace(parts[0]), "|"), strings.Split(strings.TrimSpace(parts[1]), "|"), n, l})
	}
	return out, sc.Err()
}

func rel(mod, p string) string {
	if p == mod {
		return "."
	}
	return strings.TrimPrefix(p, mod+"/")
}

func match(pats []string, p string) bool {
	for _, x := range pats {
		if x == p || (x == "*" && !strings.HasPrefix(p, "std:")) || (x == "std:*" && strings.HasPrefix(p, "std:")) {
			return true
		}
	}
	return false
}

func main() {
	rulesPath := flag.String("rules", "tools/archcheck/arch.rules", "rules file")
	strict := flag.Bool("strict", false, "exit 1 when there are violations")
	flag.Parse()
	rules, err := parseRules(*rulesPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	modOut, err := exec.Command("go", "list", "-m").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "go list -m:", err)
		os.Exit(2)
	}
	mod := strings.TrimSpace(string(modOut))
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "go list:", err)
		os.Exit(2)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	type viol struct {
		rule, from, to string
		test           bool
	}
	var vs []viol
	edges := 0
	for dec.More() {
		var p pkg
		if err := dec.Decode(&p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		from := rel(mod, p.ImportPath)
		check := func(imports []string, test bool) {
			for _, imp := range imports {
				var to string
				switch {
				case imp == mod || strings.HasPrefix(imp, mod+"/"):
					to = rel(mod, imp)
				case !strings.Contains(strings.SplitN(imp, "/", 2)[0], "."):
					to = "std:" + imp
				default:
					continue // third-party
				}
				edges++
				for _, r := range rules {
					if match(r.from, from) && match(r.to, to) {
						vs = append(vs, viol{r.text, from, to, test})
					}
				}
			}
		}
		check(p.Imports, false)
		check(append(append([]string{}, p.TestImports...), p.XTestImports...), true)
	}
	sort.Slice(vs, func(i, j int) bool {
		if vs[i].rule != vs[j].rule {
			return vs[i].rule < vs[j].rule
		}
		return vs[i].from+vs[i].to < vs[j].from+vs[j].to
	})
	last := ""
	for _, v := range vs {
		if v.rule != last {
			fmt.Printf("\nRULE %s\n", v.rule)
			last = v.rule
		}
		t := ""
		if v.test {
			t = " (test import)"
		}
		fmt.Printf("  %s imports %s%s\n", v.from, v.to, t)
	}
	fmt.Printf("\narchcheck: %d rules, %d internal/std import edges checked, %d violations (report-only=%v)\n", len(rules), edges, len(vs), !*strict)
	if *strict && len(vs) > 0 {
		os.Exit(1)
	}
}
