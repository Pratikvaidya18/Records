> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Bounded Records source-integrity policy

Implemented 2026-10-17. This changes the current development slice, not global payroll qualification, jurisdictional law, currency conversion or Wages activation.

## Identity and evidence
- Employee and establishment keys, domain keys and grain keys use comparable Go structs, with explicit fields. No identifier delimiter is interpreted as a boundary.
- Source identifiers are opaque: leading zeroes, case, leading/trailing spaces, interior spaces and Unicode spelling are preserved. Names never resolve identity.
- Mapped employee/establishment identifiers containing Unicode control characters (category Cc, including NUL, tab, newline, DEL and C1 controls), or invalid UTF-8, block validation before canonical joins. They are not stripped or silently repaired. Whitespace-only identifiers remain missing. Unicode format characters (Cf) are not globally prohibited because some are legitimate in source identifiers.
- File parsing retains decoded row-cell strings, including CSV whitespace. Numeric values normalize separately; numeric OOXML evidence remains attached. Original source files and existing provenance are not rewritten.
- Validation of identifiers occurs when mappings establish which columns are identities. Unknown/unmapped columns can be retained as source evidence without becoming identity keys.

## Currency and decimals
- Every accepted monetary source fact, including a zero amount and daily/piece monetary rate, must declare its own source currency. Attendance, another payroll/form table, output scope or site location cannot supply that declaration.
- Current version is `exact-decimal-dev-2-source-integrity-inr`. Explicit INR is the only supported monetary-source currency in this bounded slice. Blank and arbitrary codes block; other real currency codes also block as unsupported. This allowlist is not a global ISO/historical-currency catalogue.
- Settled money remains nonnegative exact scale 2. Existing quantities and daily/piece rates retain exact scale 6. Currency requirement on a rate does not infer its denominator, convert a quantity, change rates or qualify a payroll calculation.
- Numeric form conflicts compare parsed exact values at declared scale, so 1.0 and 1.00 are equivalent. Canonical numeric form values use fixed-scale decimal strings; source cells retain each original spelling and provenance. Textual fields remain textual. Different amounts, different/unknown currencies and excess precision still block.

## Migration and artifact boundaries
- Preview/export policy version checks reject older current previews. Revalidation produces current findings; new previews append a version. Existing preview history and prepared output bytes/manifests are retained; this change does not relabel historical artifacts as qualified.
- Every new output preparation already revalidates its source, and its new manifest records the current numeric policy and explicit-source-INR slice status. Historical downloads retain their original integrity checks.
- Previously persisted CSV cells that were already trimmed cannot recover their original decoded whitespace. Re-import original files to establish exact raw lexical evidence. No bulk data migration or historical backfill is performed.
- Preserving identifier whitespace may now keep formerly trimmed identifiers distinct. Review source identities rather than introducing implicit aliases.
- Existing persisted data with missing currency, unsupported currency or prohibited identity controls must be corrected/re-imported before new release. Never fill INR automatically.
- Global currency catalogue validity, signed corrections, multidimensional units, cross-source derivation, global identity resolution and statutory recalculation remain separate unqualified work.

## Verification
Run `GOCACHE=<operator-local-path> go test -count=1 ./...` from this backend. New tests in integrity_repair_test.go cover exact comparison, seeded key/equivalence properties, raw text persistence, currency provenance, unsupported values, rates and stale preview blocking. Fixture changes explicitly add INR where validation success is required and distinguish raw source values from normalized canonical values; they do not relax negative tests.

Historical global-deep-review characterization tests intentionally assert the old defects. Their original files and outputs are retained unchanged; they are historical evidence rather than current acceptance criteria.
