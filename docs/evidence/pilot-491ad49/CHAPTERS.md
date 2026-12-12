| Time | Chapter |
|---|---|
| 00:00 | Title and build identifier |
| 00:05 | PJ-01: Standalone Records landing page (development preview, not a production site) |
| 00:10 | PJ-01: A client-format CSV is uploaded. The original bytes are hashed and every row and column is kept as evidence |
| 00:13 | PJ-01: Suggestions come from canonical labels and curated aliases. Each one needs review and none is saved automatically |
| 00:17 | PJ-01: Manual decision: "DA" → dearness allowance and "Other Allowances" → other cash allowances. The label alone does not decide this |
| 00:20 | PJ-01: Mandatory data-quality checks ran with exact decimal arithmetic. They are data checks only, not statutory compliance |
| 00:23 | PJ-01: Preview total 91562.75 matches the hand-worked expected value |
| 00:28 | PJ-01: Establishment and contractor facts not in the payroll file are entered explicitly. Currency and scale are declared, never assumed |
| 00:34 | PJ-01: The renderer produced an immutable version with SHA-256 hashes. It is labelled legally unqualified |
| 00:40 | PJ-01: The generated PDF itself, served from the stored, hash-checked bytes. Page 1 states its draft status |
| 00:44 | PJ-01: Form XVII rows as in the source: days 26 / 24 / 25, daily rates 1000.00 / 750.50 / 1400.00, DA 2000.00 / 1500.00 / 3500.00 |
| 00:51 | PJ-01: Total deductions 2025.00 / 2473.16 / 2000.00 and net paid 27975.00 / 19089.59 / 38000.00 match the hand-worked expected values |
| 00:56 | PJ-01: Reopened from run history: version 1 and its hashes are loaded back from the API |
| 01:00 | PJ-01: Review is recorded against this exact version. The label is self-entered: trusted identity arrives in Wave C |
| 01:03 | PJ-01: Run history keeps the run, its source revision and its reviewed output version |
| 01:12 | PJ-02: Missing-data path: the same file, but employee E102 has a blank DA cell |
| 01:17 | PJ-02: Before any output details are entered, readiness shows that the Form XVII draft is blocked: E102 has no dearness allowance |
| 01:22 | PJ-02: The Form XVII draft is blocked: E102 dearness allowance is missing. A blank is never treated as zero and no file is produced |
