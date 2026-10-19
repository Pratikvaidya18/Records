# Onboarding at scale: 10,000 locations

Test: `backend/platform/onboarding_import_test.go` `TestOnboardingImportAtScaleAndEmployeesAcrossManyLocations`
(10,000 synthetic locations; `-short` runs 1,000). Run it with
`cd backend && RECORDS_SCALE_REPORT=/tmp/scale.txt go test ./platform -run TestOnboardingImportAtScale -count=1`.

## What the test does

- Builds one onboarding workbook with 10,000 location rows across all 36 states and union territories, mixed
  establishment types (shop/commercial, factory, factory + contractor_site, bocw_site, ismw + contractor_site,
  plantation, mine, motor_transport, beedi_cigar, other, commercial + contractor_site), every seventh location with
  the Central Government as appropriate government, ISMW home states, and one contractor per contractor site
  (Contractors sheet).
- Validates it as a background import job (`POST /onboarding/imports`, polling `GET /onboarding/imports/{id}`),
  then commits it in one store write (`POST /onboarding/imports/{id}/commit`).
- Reads the first page (500) of the company's locations (`GET /entities/{id}/locations`).
- Uploads the same workbook again: every row is an update (upsert by location code), none is new.
- Resolves applicability for every location for one month with the real compliance engine and format library
  (`compliance.Resolve`, 701 formats).
- Uploads a payroll workbook (Employees and Monthly sheets) whose 1,000 employees span 500 of the locations,
  matched by location code.

## Results

Reference container: 4 vCPU (Intel Xeon 2.10 GHz), 15 GB RAM, JSON FileStore, shared with other workstreams'
test and screenshot runs at the time, so timings vary between runs.

| Run | Validate 10,000 rows | Commit | First page of locations (500) | Re-validate (all updates) | Resolve 1 month (49,949 rows) | Payroll upload, 1,000 employees over 500 locations |
|---|---|---|---|---|---|---|
| 1 | 0.69 s | 0.32 s | 237 ms | 0.93 s | 0.37 s | 0.33 s |
| 2 | 0.54 s | 0.13 s | 104 ms | 0.68 s | 0.57 s | 0.42 s |
| 3 | 1.39 s | 0.25 s | 119 ms | 0.80 s | 0.42 s | 0.51 s |
| 4 | 0.55 s | 0.16 s | 97 ms | 0.67 s (all unchanged) | 0.28 s | 0.29 s |

Against `ENGINEERING_STANDARDS.md` §4 budgets:

- Upload and parse a 1,000-employee workbook ≤ 4 s: met (0.33 to 0.51 s, with 500 locations).
- List API (paginated) ≤ 200 ms p95: met in two of three runs (104 ms, 119 ms); 237 ms in the run with the
  heaviest concurrent load. The list builds rows only for the requested page; the remaining cost is reading the
  whole organisation from the JSON FileStore, which the PostgreSQL storage of phase 3 replaces with an indexed,
  keyset-paginated query.
- Full validation of 1,000 employees ≤ 3 s is a workstream F measurement; applicability for 10,000 locations
  (the input to it) takes under 0.6 s.

## Limits and behaviour

- Workbook: 25 MB, 20,000 location rows, 200 contractors per location; the XLSX reader's part, cell and
  zip-bomb caps stay in force. Formula cells are refused by the reader.
- Validation runs as a background job (two at a time per server) with progress every 500 rows and a 10-minute
  deadline; nothing is written until the person commits a plan with no problems. A plan waits 30 minutes.
- Every problem is reported by sheet, row and column; the CSV error report (`GET /onboarding/imports/{id}/errors.csv`)
  holds all of them, with formula-like cells neutralised.
- Re-uploading a file is idempotent: rows upsert by company code and location code, existing locations keep
  their id, jurisdiction decisions, aliases and worker assignments.
- `GET /locations` pages (limit up to 500, cursor `after`) and filters by search, state, establishment type,
  company and zone; `fields=id` returns every matching id for "select all matching". With 10,000 locations a
  page of 100 took 41 ms and a filtered search 38 ms (run 4 below). Every screen that lists or picks
  locations uses it (`components/LocationPicker.vue`); the work context answers with counts when an
  organisation has more than 500 locations.
- Re-uploading a file is "no change": identical rows are counted as unchanged and not written (PG-20).
- Import jobs (status, counts, first errors) are stored with the state, and the validated plan and error
  report beside it, so a restart keeps a ready plan committable for its 30 minutes; a job interrupted while
  checking or saving is reported as failed (a commit is one atomic write).

## Crowded store (PG-21)

`TestLocationBulkWritesOnACrowdedStore` fills the store with 30,000 locations of six other organisations,
then uploads 1,000 locations (legacy CL-LOC-02 file) and imports a 10,000-location workbook:

| Run | Other locations in the store | Upload 1,000 | Import 10,000 (validate + commit) |
|---|---|---|---|
| 1 | 30,000 | 0.55 s | 1.13 s |

Before the fix every new row was compared with every stored location (and every stored code), so the same
upload took 9 to 13 s and 10,000 rows exceeded the 120 s write timeout. Both paths now build one name/code
index per organisation and save once.
