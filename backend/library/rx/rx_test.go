// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rx

import (
	"errors"
	"strings"
	"testing"
)

type testEnv struct {
	MapEnv
	att    map[string]int
	days   int
	params map[string]string
}

func (e testEnv) CountAttendance(c string) (int, bool) {
	if e.att == nil {
		return 0, false
	}
	return e.att[c], true
}
func (e testEnv) DaysInMonth() (int, bool) { return e.days, e.days > 0 }
func (e testEnv) Param(k string) (string, bool) {
	v, ok := e.params[k]
	return v, ok
}

var env = testEnv{
	MapEnv: MapEnv{
		"earn.basic": "10000.00", "earn.da": "2500.5", "earn.hra": "", "deduct.pf": "1200",
		"month.days_worked": "26", "month.days_payable": "30", "month.gross": "abc",
		"loc.state": "Karnataka", "loc.zone": "Zone I", "emp.name": "Asha", "emp.dob": "1990-02-28",
		"emp.doj": "2024-07-01", "att.day:5": "P", "loc.headcount": "12", "rate.basic": "-3.335",
	},
	att: map[string]int{"P": 24, "A": 2}, days: 30, params: map[string]string{"sample.limit": "15000"},
}

func run(t *testing.T, src string) (Value, []Finding) {
	t.Helper()
	e, _, err := Compile(src, map[string]Type{"gross": TNumber, "label": TText})
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return Eval(e, env, map[string]Value{"gross": mustNum("12500.50"), "label": Text("X")})
}

func mustNum(s string) Value { v, _ := Num(s); return v }

func TestEval(t *testing.T) {
	cases := []struct{ src, want string }{
		{"1 + 2", "3"},
		{"1.5 + 2.25", "3.75"},
		{"earn.basic + earn.da", "12500.50"},
		{"earn.basic - deduct.pf", "8800.00"},
		{"earn.da * 2", "5001.0"},
		{"earn.basic * month.days_worked / month.days_payable", "8666.666666666667"},
		{"10 / 4", "2.5"},
		{"10.00 / 4", "2.50"},
		{"2 + 3 * 4", "14"},
		{"(2 + 3) * 4", "20"},
		{"-earn.da", "-2500.5"},
		{"--5", "5"},
		{"1 - 1.00", "0.00"},
		{"-0.4 + 0.4", "0.0"},
		{"=gross + 1", "12501.50"},
		{"sum(earn.basic, earn.da, deduct.pf)", "13700.50"},
		{"min(earn.basic, earn.da)", "2500.50"},
		{"max(1, 2.5, -3)", "2.5"},
		{"abs(rate.basic)", "3.335"},
		{"round(2.5)", "3"},
		{"round(-2.5)", "-3"},
		{"round(2.4999)", "2"},
		{"round(12500.50)", "12501"},
		{"ROUND(rate.basic, 2)", "-3.34"},
		{`round(2.5, 0, "half_even")`, "2"},
		{`round(3.5, 0, "half_even")`, "4"},
		{`round(2.01, 0, "up")`, "3"},
		{`round(2.99, 0, "down")`, "2"},
		{"floor(-2.1)", "-3"},
		{"ceil(2.1)", "3"},
		{"ceil(2.123, 2)", "2.13"},
		{"round(10 / 3, 2)", "3.33"},
		{"round(earn.basic * month.days_worked / month.days_payable)", "8667"},
		{"if(earn.basic > 5000, 1, 0)", "1"},
		{`IF(loc.state = "Maharashtra", "MH", "other")`, "other"},
		{`loc.state in ["Karnataka", "Maharashtra"]`, "true"},
		{`not (loc.state in ["Gujarat"])`, "true"},
		{"1 < 2 and 2 < 1", "false"},
		{"1 < 2 or 2 < 1", "true"},
		{"2.50 = 2.5", "true"},
		{"emp.dob < emp.doj", "true"},
		{"year(emp.doj)", "2024"},
		{"month(emp.dob)", "2"},
		{`concat(emp.name, " / ", month.days_worked)`, "Asha / 26"},
		{"upper(loc.zone)", "ZONE I"},
		{`att.day:5 = "P"`, "true"},
		{"loc.headcount >= 10", "true"},
		{`count_att("P")`, "24"},
		{`count_att("WO")`, "0"},
		{"days_in_month()", "30"},
		{`param("sample.limit")`, "15000"},
		{`param("missing.key")`, ""},
		{"coalesce(earn.hra, 0)", "0"},
		{"is_blank(earn.hra)", "true"},
		// Blank propagates (never coerced to zero), like op.*.
		{"earn.hra + 1", ""},
		{"sum(earn.basic, earn.hra)", ""},
		{"max(earn.hra, 1)", ""},
		{"earn.hra > 0", ""},
		{"if(earn.hra > 0, 1, 2)", ""},
		{"earn.hra = 0 or true", ""},
		{"round(earn.hra)", ""},
		{`concat("a", earn.hra)`, ""},
		{"earn.conveyance + 1", ""}, // fact absent from env
		{`earn.hra in [1, 2]`, ""},
	}
	for _, c := range cases {
		v, _ := run(t, c.src)
		if got := v.String(); got != c.want {
			t.Errorf("%s = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestFindings(t *testing.T) {
	for _, c := range []struct{ src, code string }{
		{"earn.basic / 0", FindDivZero},
		{"earn.basic / (deduct.pf - 1200)", FindDivZero},
		{"month.gross + 1", FindBadValue},
	} {
		v, fs := run(t, c.src)
		if !v.Blank || len(fs) != 1 || fs[0].Code != c.code {
			t.Errorf("%s: %v %+v", c.src, v, fs)
		}
	}
}

func TestCompileErrors(t *testing.T) {
	cases := []struct {
		src  string
		code string
		pos  Pos
	}{
		{"", ErrSyntax, 1},
		{"1 +", ErrSyntax, 4},
		{"(1 + 2", ErrSyntax, 1},
		{"1 + * 2", ErrSyntax, 5},
		{"earn.basic +  earn.nope", ErrBinding, 15},
		{"op.sum:earn.basic,earn.da", ErrSyntax, 7},
		{"blank_by_design", ErrBinding, 1},
		{"att.day:32", ErrBinding, 1},
		{"emp.name.x", ErrBinding, 1},
		{"system(1)", ErrFunc, 1},
		{"if(1, 2)", ErrArity, 1},
		{"1 + \"a\"", ErrType, 5},
		{"emp.name * 2", ErrType, 1},
		{"if(earn.basic, 1, 2)", ErrType, 4},
		{"if(true, 1, \"a\")", ErrType, 13},
		{"1 < 2 < 3", ErrSyntax, 7},
		{"emp.name < \"b\"", ErrType, 10},
		{"loc.state in [\"Karnataka\", 2]", ErrType, 28},
		{"loc.state in []", ErrType, 14},
		{"loc.state in \"x\"", ErrSyntax, 14},
		{"[1, 2]", ErrType, 1},
		{"round(1, 7)", ErrType, 10},
		{"round(1, earn.da)", ErrType, 10},
		{"round(1, 0, \"bankers\")", ErrType, 13},
		{"count_att(\"X\")", ErrType, 11},
		{"count_att(emp.name)", ErrType, 11},
		{"param(earn.basic)", ErrType, 7},
		{"year(emp.name)", ErrType, 6},
		{"=nope + 1", ErrRef, 1},
		{"= 1", ErrSyntax, 1},
		{"1.", ErrSyntax, 3},
		{"12abc", ErrSyntax, 3},
		{"\"open", ErrSyntax, 1},
		{"1 # 2", ErrSyntax, 3},
		{"round", ErrSyntax, 1},
		{"not 1", ErrType, 5},
		{"concat(true)", ErrType, 8},
		{"\"a\x1cb\"", ErrSyntax, 3},
	}
	for _, c := range cases {
		_, _, err := Compile(c.src, nil)
		var e *Error
		if !errors.As(err, &e) {
			t.Errorf("%q: want %s error, got %v", c.src, c.code, err)
			continue
		}
		if e.Code != c.code || e.Pos != c.pos {
			t.Errorf("%q: got %s at %d (%s), want %s at %d", c.src, e.Code, e.Pos, e.Msg, c.code, c.pos)
		}
	}
}

func TestLimits(t *testing.T) {
	long := strings.Repeat("1+", 300) + "1"
	if _, err := Parse(long); err == nil || err.(*Error).Code != ErrLimit {
		t.Fatalf("length: %v", err)
	}
	nodes := strings.Repeat("1+", 40) + "1" // 81 nodes, 81 chars
	if _, err := Parse(nodes); err == nil || err.(*Error).Code != ErrLimit {
		t.Fatalf("nodes: %v", err)
	}
	deep := strings.Repeat("(", 20) + "1" + strings.Repeat(")", 20) // parens add no nodes
	if _, err := Parse(deep); err != nil {
		t.Fatalf("parens alone should be fine: %v", err)
	}
	nest := strings.Repeat("abs(", 17) + "1" + strings.Repeat(")", 17)
	if _, err := Parse(nest); err == nil || err.(*Error).Code != ErrLimit {
		t.Fatalf("depth: %v", err)
	}
	if _, err := Parse(strings.Repeat("(", 200) + "1"); err == nil || err.(*Error).Code != ErrLimit {
		t.Fatalf("paren bomb: %v", err)
	}
	if _, err := Parse(strings.Repeat("9", 31)); err == nil || err.(*Error).Code != ErrLimit {
		t.Fatalf("long number: %v", err)
	}
	ok := strings.Repeat("abs(", 15) + "1" + strings.Repeat(")", 15)
	if e, err := Parse(ok); err != nil || e.Depth != 16 {
		t.Fatalf("depth 16 must pass: %v", err)
	}
	// Huge intermediate values are capped, not computed without bound.
	big := strings.Repeat("999999999999999999999999999999*", 12) + "9"
	if e, err := Parse(big); err == nil {
		v, fs := Eval(e, env, nil)
		if !v.Blank || len(fs) == 0 || fs[0].Code != FindOverRange {
			t.Fatalf("over range: %v %v", v, fs)
		}
	} else {
		t.Fatal(err)
	}
}

func TestProgram(t *testing.T) {
	p, err := CompileFields([]Field{
		{Name: "net", Expr: "=gross - =deductions", Round: &RupeeRounding},
		{Name: "gross", Expr: "earn.basic + earn.da"},
		{Name: "deductions", Expr: "deduct.pf * 1.005"},
		{Name: "label", Expr: `if(=net > 10000, "high", "normal")`},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Order, ",") != "deductions,gross,net,label" {
		t.Fatalf("order %v", p.Order)
	}
	vals, fs := p.Eval(env)
	if len(fs) != 0 || vals["gross"].String() != "12500.50" || vals["deductions"].String() != "1206.000" || vals["net"].String() != "11295" || vals["label"].String() != "high" {
		t.Fatalf("%v %v", vals, fs)
	}
	if p.Types["label"] != TText || p.Hash == "" {
		t.Fatal("types/hash")
	}
	// Blank keeps the checked type even when if() short-cuts.
	p2, _ := CompileFields([]Field{{Name: "x", Expr: "if(earn.hra > 0, 1, 2)"}})
	v, _ := p2.Eval(env)
	if !v["x"].Blank || v["x"].Type != TNumber {
		t.Fatalf("blank type %+v", v["x"])
	}

	bad := []struct {
		fields []Field
		code   string
		field  string
		msg    string
	}{
		{[]Field{{Name: "a", Expr: "=b + 1"}, {Name: "b", Expr: "=c"}, {Name: "c", Expr: "=a"}}, ErrCycle, "c", "a → b → c → a"},
		{[]Field{{Name: "a", Expr: "=a"}}, ErrCycle, "a", "a → a"},
		{[]Field{{Name: "a", Expr: "=zzz"}}, ErrRef, "a", "zzz"},
		{[]Field{{Name: "a", Expr: "1"}, {Name: "a", Expr: "2"}}, ErrDuplicate, "a", ""},
		{[]Field{{Name: "Bad", Expr: "1"}}, ErrName, "Bad", ""},
		{[]Field{{Name: "round", Expr: "1"}}, ErrName, "round", ""},
		{[]Field{{Name: "a", Expr: "1 +"}}, ErrSyntax, "a", ""},
		{[]Field{{Name: "a", Expr: `"x"`, Round: &RupeeRounding}}, ErrType, "a", "rounding"},
		{[]Field{{Name: "a", Expr: "1", Round: &Rounding{Places: 0, Mode: "weird"}}}, ErrType, "a", ""},
		{[]Field{{Name: "a", Expr: `"x"`}, {Name: "b", Expr: "=a + 1"}}, ErrType, "b", ""},
	}
	for i, c := range bad {
		_, err := CompileFields(c.fields)
		var e *Error
		if !errors.As(err, &e) || e.Code != c.code || e.Field != c.field || !strings.Contains(e.Msg, c.msg) {
			t.Errorf("case %d: %v", i, err)
		}
	}
	many := make([]Field, MaxFields+1)
	for i := range many {
		many[i] = Field{Name: "f" + itoa(i), Expr: "1"}
	}
	if _, err := CompileFields(many); err == nil || err.(*Error).Code != ErrLimit {
		t.Fatalf("field limit: %v", err)
	}
}

func TestFormatRoundTrip(t *testing.T) {
	for _, src := range []string{"1 + 2 * 3", `if(not loc.state in ["A", "B"], -earn.basic, =gross / 2)`, `round(sum(earn.basic, earn.da), 2, "half_even")`, `concat("a\"b\\c", emp.name)`} {
		e, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		f := Format(e.Root)
		e2, err := Parse(f)
		if err != nil || Format(e2.Root) != f {
			t.Fatalf("%s → %s: %v", src, f, err)
		}
	}
}

func TestBindingType(t *testing.T) {
	for k, want := range map[string]Type{"earn.basic": TNumber, "month.days_worked": TNumber, "loc.state": TText, "emp.dob": TDate,
		"month.payment_date": TDate, "att.day:5": TText, "calc.total_earnings": TNumber, "emp.name": TText, "loc.headcount": TNumber} {
		if got := BindingType(k); got != want {
			t.Errorf("%s: %s want %s", k, got, want)
		}
	}
}
