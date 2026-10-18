# E2E pilot fixtures (synthetic)

All names, codes, sites and amounts are invented. The rates and deduction
amounts are illustrative arithmetic only. They are **not** statutory PF/ESI
rates, ceilings or minimum wages, and must not be read as legal parameters.

- `pilot-clra-2026-09.csv`: three employees, one with a Kannada name. Client-style
  headers: some match curated aliases (Emp Code, Worker Name, Basic Pay,
  Overtime Pay, Gross Pay, Net Pay), and two need a manual mapping decision
  (`DA` → dearness allowance, `Other Allowances` → other cash allowances).
  Each row reconciles: total wages = basic + DA + overtime + other cash
  allowances; total deductions = PF + ESI + fines + damage/loss + other;
  net = total wages − total deductions.
- `pilot-clra-2026-09-missing-da.csv`: the same file with E102's DA left blank,
  used for the missing-data path. Blank must stay missing, never become zero.

The independent expected values are in `expected-pilot-clra-2026-09.json`.
They were worked out by hand from the rows above, not by calling the
application.
