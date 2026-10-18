package main

import cp "interim-registers/internal/collectionplan"

const collectionAdapterVersion = "synthetic-collection-adapter-v3"
const collectionSemanticVersion = "canonical-schema-v1"

var collectionLimitations = []string{
	"SYNTHETIC CATALOG ONLY: the example requirements are invented for workflow testing, not statutory obligations or commercial products.",
	"Legal applicability, the complete obligation universe, legal qualification and production entitlement decisions are unavailable. No output is authorized by this plan.",
	"Readiness describes only the reviewed monthly rows in this uploaded source snapshot; workforce-population completeness is not established.",
	"Daily aggregation, unresolved source authority and incomplete identities remain unverified. Source headers and reusable mapping templates are not evidence of populated values.",
	"Missing-data CSV is a review request, not an import instruction. Explicit manual responses can fill only current missing/unmapped non-identity fields on one reviewed monthly source row; invalid/conflicting or multi-source repairs remain unsupported.",
	"Client namespaces are local synthetic-development isolation, not authenticated tenant access. The protected application handler does not expose these routes.",
}

type collectionPackDescription struct {
	Pin       cp.Pin   `json:"pin"`
	Label     string   `json:"label"`
	Registers []cp.Pin `json:"registers"`
}
type collectionRegisterDescription struct {
	Pin   cp.Pin `json:"pin"`
	Label string `json:"label"`
}

// This catalog is intentionally compiled into the synthetic-only legacy adapter.
// There is no client-controlled catalog, legal rule, assessment or entitlement.
// Replacing this with legal content requires a separately reviewed server repository.
func syntheticCollectionCatalog() cp.Catalog {
	pin := func(id string) cp.Pin { return cp.Pin{ID: id, Version: "1.0.0"} }
	cat := cp.Catalog{Pin: pin("synthetic-input-catalog"), TestOnly: true}
	for _, f := range []struct{ id, meaning, kind, unit string }{
		{"employee_id", "Explicit source employee identifier", "string", "opaque"},
		{"employee_name", "Explicit source employee display name", "string", "text"},
		{"establishment", "Explicit source establishment identifier", "string", "opaque"},
		{"period", "Explicit selected reporting month", "string", "YYYY-MM"},
		{"gross_wages", "Reviewed source gross wages; not statutory total wages", "decimal", "declared-currency"},
		{"currency", "Explicit monetary source currency declaration", "string", "ISO-4217-code"},
		{"money_scale", "Explicit settled-money decimal scale", "string", "decimal-places"},
		{"attendance_days", "Explicit monthly attendance day quantity", "decimal", "days"},
		{"leave_days", "Explicit monthly leave day quantity", "decimal", "days"},
		{"designation", "Explicit source designation; synthetic unknown-applicability example", "string", "text"},
	} {
		cat.Fields = append(cat.Fields, cp.FieldDefinition{ID: f.id, SemanticVersion: collectionSemanticVersion, Meaning: f.meaning, ValueType: f.kind, Unit: f.unit})
	}
	cat.Grains = []cp.GrainDefinition{{ID: "monthly", JoinFieldIDs: []string{"employee_id", "establishment", "period"}}}
	for _, r := range []struct {
		id     string
		fields []string
	}{
		{"synthetic-payroll-register", []string{"employee_name", "gross_wages", "currency", "money_scale"}},
		{"synthetic-attendance-register", []string{"attendance_days"}},
		{"synthetic-leave-register", []string{"leave_days"}},
		{"synthetic-undetermined-register", []string{"designation"}},
	} {
		cat.Registers = append(cat.Registers, cp.Register{Pin: pin(r.id), LawID: "synthetic-example-no-law", Jurisdiction: "synthetic-only-no-jurisdiction", Clauses: []cp.Clause{{ID: "example-required-inputs", GrainID: "monthly", Mode: cp.AllOf, FieldIDs: r.fields}}})
	}
	for _, p := range []struct {
		id   string
		regs []string
	}{
		{"synthetic-payroll", []string{"synthetic-payroll-register"}},
		{"synthetic-attendance", []string{"synthetic-attendance-register"}},
		{"synthetic-leave", []string{"synthetic-leave-register"}},
		{"synthetic-combined", []string{"synthetic-payroll-register", "synthetic-attendance-register", "synthetic-leave-register"}},
		{"synthetic-undetermined", []string{"synthetic-undetermined-register"}},
	} {
		pack := cp.Pack{Pin: pin(p.id)}
		for _, id := range p.regs {
			pack.Registers = append(pack.Registers, pin(id))
		}
		cat.Packs = append(cat.Packs, pack)
	}
	return cat
}
func collectionCatalogDescription() any {
	cat := syntheticCollectionCatalog()
	labels := map[string]string{"synthetic-payroll": "Synthetic payroll inputs", "synthetic-attendance": "Synthetic attendance inputs", "synthetic-leave": "Synthetic leave inputs", "synthetic-combined": "Synthetic combined inputs", "synthetic-undetermined": "Synthetic applicability-unknown example"}
	packs := []collectionPackDescription{}
	for _, p := range cat.Packs {
		packs = append(packs, collectionPackDescription{p.Pin, labels[p.Pin.ID], p.Registers})
	}
	registers := []collectionRegisterDescription{}
	for _, r := range cat.Registers {
		registers = append(registers, collectionRegisterDescription{r.Pin, r.Pin.ID})
	}
	return struct {
		Catalog     cp.Pin                          `json:"catalog"`
		TestOnly    bool                            `json:"test_only"`
		Label       string                          `json:"label"`
		Packs       []collectionPackDescription     `json:"packs"`
		Registers   []collectionRegisterDescription `json:"registers"`
		Limitations []string                        `json:"limitations"`
	}{cat.Pin, true, "Synthetic, unqualified input-planning examples", packs, registers, collectionLimitations}
}
