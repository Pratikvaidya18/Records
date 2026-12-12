# Register formats without confirmed worker data

`unfilled-registers.csv` lists every catalogue register format that does not
print the synthetic workers' data, or prints it with more than 40% of its
columns unbound. It is generated, not edited by hand:

    cd backend && RECORDS_FILL_DUMP=/tmp/fill.tsv go test ./statutory -run TestCatalogueFillDump -count=1
    python3 tools/catalogue/unfilled_csv.py /tmp/fill.tsv docs/project/catalogue/unfilled-registers.csv

Add `RECORDS_FILL_PDF=<dir>` (and a configured PDF engine) to check the
printed PDFs with pdftotext instead of the HTML; `RECORDS_FILL_IDS="id id"`
limits the run.

Columns: `cause` is one of

- **binding missing**: a worker-level column (name, code, dates, amounts) has
  no data field bound.
- **layout incomplete**: the source sheet lost its column headings (Column 1,
  Column 2 ...), has no columns, or does not render. These need the official
  form before they can be bound; they are not guessed.
- **source data insufficient**: an establishment-level register (union,
  inspection, standing orders, agreements, cess) or an event register whose
  event data the dataset does not carry.
- **name-in-header false negative**: the worker name is a header field (leave
  book, card); these count as printed.

`applicable_now` / `priority` (owner steering, 9 Dec 2026: Labour Codes
first, then registers that stay in force outside the Codes):

- A1 Labour Code central rules; A2 state Labour Code rules (final, or status
  not recorded); A3 state rules still draft. Draft-only state sheets are not
  enabled.
- B state Acts and statutes not subsumed by the Codes (Shops and
  Establishments, apprentices, child labour).
- C formats under Acts subsumed by a Labour Code (factories, CLRA, minimum
  wages, payment of wages, bonus, maternity, ...): needed for periods before
  21 Nov 2025. The repeal sections (CoW s.69, SS s.164, OSH s.143, IR s.104)
  are recorded as leads, not verified citations.
