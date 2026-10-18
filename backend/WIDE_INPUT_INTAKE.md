> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Bounded wide-input intake development increment

Date: 2026-10-18. This additive copy is a synthetic-development implementation,
not a production/private-source admission service or statutory qualification.
The frozen restored source, Ubuntu, repositories, deployed services and public
sites were not changed. The 331 supplied reference columns are a field library;
they are never a mandatory 331-field client form or automatic canonical mapping.

## Actual application flow

1. POST /api/intakes/discover with the existing multipart client_id, explicit
   period YYYY-MM and files. Discovery creates no canonical batch.
2. Inspect every sheet and select headers/data by physical ordinals. Every source
   nonempty cell must be selected or explicitly excluded with a reason. Duplicate
   and blank labels remain distinct column_N keys. The existing reviewed 2–3-row
   header composition path stays explicit; no fill-right/down or label inference.
3. POST /api/intakes/{id}/confirm with unchanged file/grid/sheet hash bindings,
   version and selected ranges. This creates raw structured tables, preserving
   original source bytes, filename, detected packaging, source/grid/sheet hashes,
   physical source rows and columns, exact headers and unapproved mappings.
4. PUT /api/batches/{id}/mapping with expected_revision and reviewed canonical
   bindings/grain. Unmapped source columns remain stored raw. No source column is
   silently assigned to the existing 28 canonical concepts.
5. POST /api/batches/{id}/validate. Existing exact-decimal, identity, duplicate,
   name, source-unit, period and daily/monthly checks remain separate from source
   retention and mapping approval. Historical source months stay explicit.

Discovery responses now expose intake.limits.max_columns, sheet.column_count,
sheet.source_kind and a raw_cells map for the preview rows. The existing paging
route also returns raw_cells for its requested physical row interval. A table's
source_columns retains exact labels/ordinals/raw header coordinates; raw_cells
retains source cells by physical row:column key, including raw header cells.

A raw cell records cell_type, raw_value, lexical_value, presence and has_value.
For XLSX, raw_value is the exact XML v text, including a shared-string index;
lexical_value resolves string tables/runs without numeric/date coercion. Missing
map entries are absent physical cells, distinct from explicit blank cells, empty
strings, numeric zero and boolean false. For CSV, original field spelling is
retained without type inference and raw_lexeme additionally retains quoting,
escaped quotes and embedded CRLF. Header and data positions are unchanged.
The immutable original uploaded bytes retain complete XML/CSV packaging,
non-data metadata, formatting/rich-text details and physical blank rows that do
not become fabricated employee records. This is semantic-grid/raw-cell retention,
not byte-identical reserialization of an arbitrary workbook.

## Reference templates with no data

An operator can explicitly select template_only=true, header_row=1,
first_data_row=2, last_data_row=1 and the exact column range. Equivalent reviewed
multi-row header structure can be selected. This preserves schema with zero data
rows and sets all-template batches to template_review_required. Any populated
cell below the selected header within those columns rejects template-only,
even if a lower row was otherwise marked excluded. Template-only tables cannot
approve processing mappings. Validation always returns blocking TEMPLATE_NO_DATA
and no canonical employees. This is reference-schema review, never data-ready.

## Resource and security bounds

- Default and hard maximum physical width: 512 columns. It covers all supplied
  19/68/118/126-column reference schemas with headroom, while staying far below
  Excel's unrestricted worksheet width. RECORDS_INTAKE_MAX_COLUMNS may lower it
  to 1–512. Invalid configuration fails startup; requests cannot override it.
- Existing upload guards: 1–12 files, 8 MiB/file, 20 MiB multipart/request;
  development retained raw uploads remain bounded at 64 MiB, 100 active intakes
  and 20 per client namespace. These namespaces are not authentication.
- At most 24 workbook sheets, 20,001 physical rows/sheet (header plus up to
  20,000 records), 250,000 expanded grid cells/source and per complete intake,
  50,000 physical rows/intake and 1,000,000 retained source-grid cells globally.
- At most 100,000 explicit XLSX format/raw cell entries, 16 MiB expanded source
  text, 16 MiB format-evidence text, 16 MiB/ZIP part, 64 MiB expanded ZIP and
  1,024 ZIP entries. Sparse coordinate expansion and shared-string amplification
  are checked before appending/retaining the expanded grid.
- At most 100 selected tables and 1,000,000 selected range cells across the whole
  intake. Blank padded areas cannot multiply this per source to evade the bound.
- Existing XML byte/token/depth/attribute, duplicate coordinate, row/style,
  duplicate ZIP part, macro, external-link/relationship, embedded-object and
  formula rejection guards remain. No formulas or cached results are executed.

## Packaging and tightly scoped Excel metadata compatibility

Content signatures take precedence within supported .csv/.xlsx/.xls filenames:
OOXML ZIP content goes through the same guarded XLSX parser even when mislabeled
.csv or .xls. Original filename and detected source_kind are both retained.
Macro-enabled extensions remain rejected. OLE/BIFF binary XLS is explicitly
unsupported, not silently converted. Fake XLSX text content is rejected.

The four unmodified supplied templates include non-data Office extension
metadata. The XML validator now narrowly permits:
- root mc:Ignorable attribute (it grants no permission to ignore arbitrary data);
- workbook/mc:AlternateContent/mc:Choice Requires=x15 containing only x15ac:absPath;
- x14 slicerStyles and x15 timelineStyles defaults in styleSheet/extLst/ext;
- x14ac knownFonts on fonts and dyDescent on row/sheetFormatPr.

Only those precise namespaces/paths/attributes are allowed. The absPath is never
opened or followed. Original bytes preserve these metadata; they are not used
for values, units, currency, identity or calculations. Unknown or semantic
extensions, nested semantic fallback content, foreign cell/style attributes,
DTDs and external relationships still fail closed. mc:Ignorable is not a bypass.

## Verified evidence and compatibility

The local verified compiler is
go (Go 1.27.2); use GOTOOLCHAIN=local,
GOCACHE=<operator-local-path> and -buildvcs=false for this
extracted copy. /usr/bin/go is unrelated. No renderer dependency was upgraded.

Focused positive-allowlist regression: 89 root-package tests pass, including
all four actual unmodified blank templates, all 331 headers, 118/126/512-column
synthetic sources, explicit blank schema, metadata anti-bypass, CSV lexical
preservation, existing header/profile/format/discovery and mapping revisions.
go vet passes and the application binary builds. Exact command/event log is in
../evidence/backend-positive-intake-tests.jsonl. Independent QA uses actual
packages with sanitized synthetic rows and reports separately.

Old persisted source hashes remain compatible when new raw/source-kind fields
are absent (hash fields are omitted). Existing source bytes and historical
artifacts are never rewritten. Newly discovered sources use
header-selection-v3-raw and bind raw-cell evidence into hashes. Existing profile
review and output validation gates remain; new raw data is not retroactively
fabricated for old stored batches.

## Remaining real-client input gaps

- Legacy binary XLS/BIFF is not admitted. The actual EI CTC binary XLS is still
  outside this parser, despite successful separate audit inspection.
- Formula-bearing actual workbooks remain rejected. The EI attendance workbook
  contains 18,312 formulas, so this increment does not establish acceptance of
  that workbook. Asking users to strip formulas is not the completed product
  workflow. The next adapter should preserve formula text, saved cache, source
  cell/type/style/epoch and dependencies without evaluating anything; require
  explicit cache-evidence/review state and block missing/stale/unresolved/external
  dependencies. It must never silently trust caches or convert formula totals
  into employee facts. That adapter is not implemented here.
- Excel serial dates, month-plus-year construction, wide day-series to dated
  attendance and payroll component unpivot require separately reviewed transforms
  with raw lineage. Current ISO text period/date and unit gates are unchanged.
- Row/column-inherited styles and unknown semantic Office extensions still require
  separate bounded support. Merged geometry is not interpreted or filled.
- Pack-specific required-field union, applicability decisions, missing-field
  collection and legal register qualification are separate from retaining the
  reference field library. Raw retention alone does not establish legal meaning.
