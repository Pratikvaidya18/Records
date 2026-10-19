# Product walkthrough evidence — build e21f62c (2026-10-19)

`records-product-walkthrough.mp4` (8:35, 1440×900, H.264, 67 chapters in `CHAPTERS.md`) is a Playwright screen
recording of the real application while the journey tests ran against the real Go API, compliance engine,
Chromium statutory renderer and LibreOffice notices engine. Synthetic demo company only; payments are TEST MODE;
no output is legally certified; Records does not file returns. No audio.

| ID | Journey | Result |
|---|---|---|
| PR-01 | ComplyMgmt.ai Records landing, coverage, pricing | pass |
| PR-02 | Register, onboard, location, demo company | pass |
| PR-03 | Workspace overview, dataset, library, format detail | pass |
| PR-04 | Validation tiers, test-mode Platinum, min wage, EPF ceiling 15k→25k (17 Sep 2026), Wage Code restructuring | pass |
| PR-05 | Labour inspection pack (Labour Code era: Central fallback + continuing S&E), preview, register PDF; PF pack across periods; zone | pass |
| PR-06 | Upload with error → corrected → validate → South-zone bundle | pass |
| PR-07 | Another organisation cannot open the bundle (404) | pass |
| PR-08 | Returns calendar with sources, filing evidence, generated PF ECR file | pass |
| PR-09 | People and access | pass |
| PR-10 | Auditor read-only; location user sees one location | pass |
| PR-11 | MySpace chat (rule-based NLP): returns, applicability → confirm → progress, missing facts, PF ceiling, right-rail and menu clicks into the chat | pass |
| PR-12 | Display notices and abstracts per location (notice data, applicability, multilingual pack) | pass |
| PJ-01/02 | Classic mapping pilot (Form XVII; blank DA blocks output) | pass |

Same commit, fresh data (`*.txt`): Go vet clean and all packages pass (two proxy-dependent root tests skipped as
in the runbook); vitest 618 pass, 1 known failure (G14 evidence bridge not in the handover); independent bundle
verifier 109/109; independent notices verifier PASS (22 PDF, 16 DOCX).

Screens still marked Unavailable in this build are being built in phase 2 (docs/project/CONTRACTS_PHASE2.md).
