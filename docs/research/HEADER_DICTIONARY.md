# Records header dictionary

Owner request: research how payrolls across India label allowances, deductions, attendance and identity
columns, and give the column mapper a large dictionary of them, including short forms, misspellings and
regional terms.

- Data: `backend/platform/ownerref/records_header_dictionary.v1.json` (version `records-header-dictionary-v1`,
  provenance `records_research_unverified`).
- Source tables: `tools/header_dictionary/source/*.txt`, one block per concept, written to be read.
- Generator: `python3 -I tools/header_dictionary/build.py` rebuilds the JSON from the source tables, and
  `--check` fails when the JSON is stale. Given the same sources it writes the same bytes. The JSON records
  the sha256 of the sources.
- Mapper: `backend/platform/records_dictionary.go`, wired into `mappingView` in `mapping_v2.go`.
- View: `GET /api/v2/mapping/records-dictionary` and the "Records header dictionary" card on the RUN06
  synonyms tab (`frontend/src/v2/components/mapping/RecordsDictionary.vue`).

## Method

1. **Concepts first.** Each payroll concept (HRA, VDA, attendance bonus, professional tax, loss-of-pay
   days, UAN and so on) is one block with:
   - the Records field it maps to, taken from `mappingTargets()`;
   - its kind (earning, deduction, attendance, identity or other);
   - a public basis;
   - an optional note;
   - where the law is clear, a Code on Wages s.2(y) treatment hint, written as a hint.

   When Records has no field for a concept, it maps to the nearest generic field (`earn_other_allowance`,
   `earn_incentive`, `deduct_other`) and keeps its own concept id, for example `earn.cca`, `earn.lta`,
   `ded.loan`, `ded.nps` and `ded.union`. No field is invented.
2. **Labels per concept.** The labels come from:
   - wording in the statutory registers: Form II register of wages under the Ease of Compliance Rules,
     2017, Minimum Wages Form X, CLRA Form XVII, and Form C under the Payment of Bonus Act;
   - allowance names in central and State government pay orders, in Hindi and in regional languages
     (e.g. *Mahangai Bhatta*, *Makan Kiraya Bhatta*, *Nagar Pratikar Bhatta*, *Tutti Bhatya*,
     *Agavilaipadi*, *Karuvu Bhatyam*, *Kshamabatha*, *Mahargha Bhata*);
   - EPFO, ESIC and income-tax terms;
   - the names of the State professional tax and labour welfare fund levies;
   - column styles that recur in Indian payroll and HRMS exports: `Amt`, `Ded`, `EE`/`ER`, `Alw`,
     `Op Bal`/`Cl Bal`, `No.`, dotted acronyms.

   Each label carries a language and script tag (en, hi, mr, gu, ta, te, kn, ml, bn, pa, or; Latin or
   native script) and a confidence:
   - HIGH: a statutory or standard term;
   - MEDIUM: a common variant, transliteration or misspelling;
   - LOW: a plausible regional form that has not been checked against a primary source.
3. **Expansion flags.** A short flag on a source line expands each label in one deterministic way. The
   flags are never combined:
   - `X`: the dotted acronym (`HRA` becomes `H.R.A.`);
   - `A`: the forms of "allowance" (Allowances, Allow, Alw, and the misspelling Allowence);
   - `M`: `Amt` and `Amount`;
   - `D`: Deduction, Ded, Recovery and the prefix "Less";
   - `C` and `E`: employee-share and employer-share forms;
   - `Y` and `H`: day-count and hour forms;
   - `P`: the plural;
   - `N`: number forms;
   - `V`: emits only the variants, because the bare label belongs to another concept.

   `{STATE}`/`{CODE}` variables expand the professional tax and LWF names per State. `{L}` variables
   expand the leave-account names.
4. **Collisions.** Some labels normalise to the same `mapLabel` key but name different fields. If both
   labels were written by hand, the build fails, and the label has to become one ambiguous concept with
   candidates (for example *Special*, *OT*, *Kharchi*, *W/O*, *ML*, *Tax*, *Rent*, *Category*, *CTC*,
   *Present Days*). If an expanded variant collides with a hand-written label, the variant is dropped
   (12 were dropped).
5. **Employer costs are kept apart.** Employer PF/EPS/EDLI/admin charges, employer ESI, employer LWF,
   employer NPS, gratuity provisions and CTC are all ambiguous entries, and the note on each says to
   leave the column unused. None of them is ever mapped to an employee deduction.

## Proposal precedence

```
template > org synonym > canonical > owner dictionary > records dictionary > curated aliases > none
```

- **Ambiguous entry.** The proposal has status `ambiguous`, with source `records_dictionary`, its
  candidates and the rationale "… is ambiguous — choose". No field is picked.
- **Unambiguous entry.** The proposal has status `proposed`, with the concept, the research confidence
  and "research, unverified" in the rationale. The score is 0.8, 0.65 or 0.45 for HIGH, MEDIUM or LOW,
  which keeps it below the owner dictionary.
- **Agreement with a curated alias.** If a curated alias already names the same field, the existing
  curated suggestion stays as it is. The Records dictionary decides a header only when the curated list
  does not cover it or disagrees with it.
- **Deterministic fallback.** A header with no exact match is tried once more on an order-insensitive
  key. To build the key:
  - forms of allowance, deduction, recovery, employee, contribution, number and hours are folded
    together;
  - amount and currency words and fillers ("of", "and") are dropped;
  - plurals are folded;
  - "over time" becomes "overtime".

  If every entry on that key names the same field, it is proposed with 0.1 less confidence. If the
  entries disagree, the proposal is ambiguous. There is no statistics, no ML and no network call.

A mapped field says nothing about statutory treatment. Every hint ends "(hint, verify)" and is shown
only in the dictionary view.

## Counts (version v1)

| | Entries |
|---|---|
| Total distinct normalised labels | 21,001 |
| Concepts | 227 |
| Ambiguous labels | 2,086 |

| Kind | Entries |
|---|---|
| Earnings | 7,497 |
| Deductions | 5,777 |
| Attendance and leave | 2,780 |
| Identity | 2,573 |
| Other (totals, rates, period, payment) | 2,374 |

| Language | Entries | | Script | Entries |
|---|---|---|---|---|
| English | 17,771 | | Latin | 19,262 |
| Hindi | 2,171 | | Devanagari | 1,069 |
| Marathi | 316 | | Gujarati | 196 |
| Gujarati | 211 | | Tamil | 125 |
| Tamil | 142 | | Kannada | 102 |
| Kannada | 113 | | Telugu | 99 |
| Telugu | 109 | | Bengali | 90 |
| Bengali | 101 | | Malayalam | 63 |
| Malayalam | 72 | | Gurmukhi | 8 |
| Punjabi | 8 | | Odia | 8 |
| Odia | 8 | | | |

By confidence: HIGH 15,183; MEDIUM 5,686; LOW 153. The JSON `counts` block is authoritative.

## Sources

The research uses public law and portals only. No client file was opened (decision D-018).

- Code on Wages, 2019, s.2(y) (inclusions, exclusions (a) to (k), and the 50% add-back proviso), with
  ss.14, 16, 18, 19 and 43 — India Code, https://www.indiacode.nic.in. Commentary checked:
  https://www.taxmann.com/post/blog/definition-of-wages-section-2y-code-on-wages-50-percent-rule/,
  https://ssrana.in/articles/understanding-the-50-wage-rule-under-the-code-on-wages-2019-a-cap-on-exclusions-not-a-ceiling-on-wages/
- Payment of Wages Act, 1936, ss.7 to 10 (permitted deductions, fines, damage or loss); Factories Act,
  1948, ss.52, 54, 59 and 79; Maternity Benefit Act, 1961; Payment of Bonus Act, 1965 Form C;
  Inter-State Migrant Workmen Act, 1979; Apprentices Act, 1961 — India Code.
- Ease of Compliance to Maintain Registers under various Labour Laws Rules, 2017: Form I (employees),
  Form II (wages), Form IV/V (overtime, muster roll), deductions and advances — https://labour.gov.in.
  Minimum-wage and VDA notifications — https://clc.gov.in.
- EPFO (UAN, member ID, EPS, EDLI, admin charges) — https://www.epfindia.gov.in. ESIC (IP number,
  contribution rates) — https://www.esic.gov.in.
- Income-tax Act ss.10(5), 10(13A), 10(10AA), 192 and Rule 2BB — https://incometaxindia.gov.in.
- Central government allowance names (CCA, CEA, LTC, SCA, transport allowance, the Hindi pay terms) —
  Department of Expenditure, https://doe.gov.in. National Pension System — https://www.pfrda.org.in.
- State professional tax and Labour Welfare Fund Acts, for the names of the levying States.
- "Common usage": spellings and abbreviations that recur in Indian payroll and HRMS exports. These are
  generic patterns, not tied to any product.

## Known limits

- **Unverified research.** The confidence values are judgements. Regional-script and transliterated
  terms, especially those marked LOW, have not been checked by native speakers. Some Odia and Punjabi
  entries are minimal.
- **Expanded variants.** A large share of the entries are mechanical variants of a hand-written
  label (amount suffixes, allowance spellings, State-name forms). They are genuine column styles, but
  not every combination has been seen in a real file.
- **Concepts without a field.** These concepts share the generic fields `earn_other_allowance`,
  `earn_incentive` and `deduct_other`, with their own concept id:
  - CCA, LTA, uniform, shift, hardship, commission, gratuity, notice pay, loans, NPS, union fees;
  - loss-of-pay days, which are ambiguous between other leave and days payable;
  - employer contributions, which are ambiguous and to be left unused.

  Proper fields would need input-template changes.
- **Treatment hints.** The s.2(y) hints cover only well-established cases: basic, DA, retaining
  allowance, HRA, conveyance, overtime, commission, statutory bonus, gratuity, retrenchment and ex
  gratia, and employer PF. Washing and tool allowances are marked "not settled".
- **Ambiguity is deliberate.** Labels such as *Special*, *Allowance*, *Other*, *OT*, *Kharchi*, *Tax*,
  *Days*, *Hours*, *Category*, *Status* and *Rent* always ask the user, even when a single file's
  context would make the meaning clear.
- **Day columns.** The day columns `1` to `31` map to the muster-roll days `d1` to `d31`. A file that
  uses bare numbers for something else gets these as proposals to reject.

## Learned synonyms and governed promotion

Choices made by hand on convert are learned as org synonyms. Each one is scoped to the client entity
when a consultant works in a client, and each one can be edited, forgotten and its history read. A
label and field pair learned by enough organisations (default 3) joins the shared dictionary only
after a platform reviewer approves it. It then carries the provenance "promoted from tenant usage,
reviewed by <user>" and proposes as a `records_dictionary` match. The rules are in
`docs/project/CONTRACTS_PHASE2.md` (workstream S notes) and `backend/platform/mapping_learning.go`.

## Live-regression corrections (PG-L04)

Real registers showed proposals that were wrong. These labels now ask the user instead of proposing a field:
- **VPF and voluntary PF:** never the statutory employee share; leave unused or record as an other deduction.
- **Cost centre and profit centre:** an accounting code, not the department.
- **Gratuity, notice-period payments, held salary and every reimbursement:** not wages, and not monthly
  allowances. Reimbursements are collected in `source/12_reimbursements.txt`.

"ELWF" now maps to the employee LWF. Synthetic cases for each are in `TestRecordsDictHeaderSamples`.

Second round of PG-L04 fixes:
- **Loans:** Records has no loan field, so a loan asks the user to choose between other deduction and
  advance recovery.
- **Transport recovery:** asks before it is recorded as an other deduction.
- **"State":** asks, with home state as the only candidate field. The work state comes from the
  location master.
- **"LOP/LWP" columns:** now recognised, and they ask.
- **Run-together export headers:** forms such as `NETGROSSTOTAL`, `TOTALDEDUCTION` and `NETPAY` now
  map to the gross, total deductions and net paid fields.
- **Two headers for one field:** when two columns propose the same field, the header that names the
  field most directly is proposed and the other asks. "Location" beats "Site", and "Total Paid Days"
  beats "Pay Days". Otherwise a strictly stronger source wins. Equal candidates stay a conflict for
  the user (`conflictKeeper` in `mapping_v2.go`).
