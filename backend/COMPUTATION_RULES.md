# Register computation rules

The registers print what the client's data says. Where a column is a
computation over that data (days counted from day marks, a leave balance
carried through the year), the rule and its parameters are recorded here and
in `workforce/rules/computation.v1.json`. Parameters are data: change them in
the JSON, with the source. A rule whose source is not verified is not applied.

| Rule | Code | Parameters | Source / status |
|---|---|---|---|
| Half-day counting | `workforce.DayHalves`, `HalfDayRule` | `half_day.worked_halves` 1, `paid_leave_halves` 1, `unmarked_paid_halves` 0 | Record-keeping convention |
| Wage-row day counts (26.5) | `workforce.halfDays` | x or x.5 days are read; other fractions are not read | — |
| Earned leave (annual leave with wages) | `workforce.FillEarnedLeave` | `annual_leave[]`: 1 day per 20 days worked (adolescent 1 per 15), 180 qualifying days, joiner ¼ of the remaining days, carry forward 30, credit at year end | OSH&WC Code 2020 s.32(1), official Gazette text (verified) |

## Half days

A day marked `HD` counts as half a day worked. Its other half is paid when the
Leave sheet names a paid leave type for that day (`leave_half_day`), and is
unpaid otherwise. Days worked and days payable are counted in half days and
printed as `24.5`, never truncated. A wage row of `26.5` days worked is read as
26.5; fitting the muster to it marks one half day rather than a whole absence.

## Earned leave (OSH&WC Code s.32)

For a location whose establishment type is in the rule's `applies_to`
(factories), and for calendar years from `from_year` (2026; 2025 straddles the
Code's commencement and the Factories Act conditions are not encoded):

- **Opening** of a month: the supplied `leave_opening`; else the previous
  month's closing; else 0 in the month of joining; else, for January, the
  previous December's supplied closing capped at the carry-forward maximum
  (s.32(1)(vii)(a); leave refused under (vii)(b) has no cap and is not tracked,
  so supply the opening when it applies).
- **Earned**: the supplied `leave_earned`; else, with `credit: year_end`, 0
  until December, and in December one day per 20 days worked in the year
  (fractions dropped) when the year qualifies: 180 days counting work, earned
  leave taken and maternity leave (counted, not earning, s.32(1)(iii)), or for a
  worker who joined after 1 January, work on one quarter of the days remaining
  in the year (s.32(1)(v)). Adolescents (under 18 on 1 January when the date of
  birth is known) earn one day per 15. `credit: monthly` (an employer practice,
  not the statute) credits the change in whole days each month.
- **Closing**: the supplied `leave_closing`; else opening + earned − earned
  leave taken (Leave sheet days, or day marks with half days as 0.5).

Every month of the year up to the register's month must be present (or be
before the date of joining); otherwise the account is left blank. A month with
any of the three figures supplied is left exactly as supplied.

The computation runs in the register generation path (`statutory.prepareWith`,
used by previews, bundles and returns) on a copy of the months, so the
register editor and downloaded registers print the same figures. The
validation rules (LEAVE002-005) still check only supplied figures.

Not yet encoded (needs a verified source before it becomes a parameter):
encashment at year end and on discharge (s.32(1)(vi), (viii), (ix)), below-
ground mine rate, state rules extending s.32 to other establishments, the
Factories Act s.79 conditions for pre-Code years, and state S&E leave.

## Leads not yet verified (not encoded)

Overtime cap per quarter and rounding, the 1/26 daily-rate divisor, the bonus
eligibility and calculation ceilings under the Code on Social Security
notifications, and the Code on Wages s.2(y) 50% add-back are recorded in
`docs` as leads and will be added here only with an official source.
