package library

// Gazette corrections (14 Dec 2026). Two Karma pack sheets of final, in-force
// state sets do not belong in an employer's register set, as the official
// Gazette text shows. They stay in the library as reference copies
// (preferred = false, so Resolve lists them only when a request names them)
// and the reason is recorded on the entry.
//
//   - Ladakh Code on Wages "Form I" register of wages (10 columns, headings
//     Column1..Column7): the Code on Wages (Ladakh) Rules, 2026 (S.O. 231,
//     Ladakh Gazette Extraordinary SG-LD-E-04082026-1787, 03-08-2026), rule
//     42(1), prescribe Form I as the Employee Register (36 items), Form IV as
//     the register of wages, overtime, advances, fines and deductions for
//     damage and loss, and Form IX as the attendance register-cum-muster roll.
//     No Ladakh form is a 10-column wages register numbered Form I. The
//     Ladakh Form I employee register and Form IV wages register stay in use.
//   - Mizoram OSH&WC Form II register of establishment: the Mizoram
//     Occupational Safety, Health and Working Conditions Rules, 2026
//     (No. B-11011/12/2026-LESDE dated 12-08-2026, Mizoram Gazette
//     Extraordinary Issue No. 674 dated 13-08-2026), rule 4(7) and 4(8), say
//     the registering officer maintains the register of establishments in
//     Form-II. It is not a register the employer keeps; rule 32(1) lists the
//     employer's registers (Form XII wages and deductions, XIII accidents,
//     XIV leave with wages, XV adolescent workers, XVI muster roll).

type gazetteCorrection struct {
	id, state, act, form, reason string
}

var gazetteCorrections = []gazetteCorrection{
	{
		id: "karma-lc-ladakh-code-wages-i-register-of-wages-overtie-fine-deduction", state: "Ladakh", act: "code_wages", form: "Form I",
		reason: "Not a Ladakh form: Code on Wages (Ladakh) Rules, 2026 (S.O. 231, Ladakh Gazette Extraordinary SG-LD-E-04082026-1787 dated 03-08-2026), rule 42(1), prescribe Form I as the Employee Register, Form IV as the register of wages, overtime, advances, fines and deductions for damage and loss, and Form IX as the attendance register-cum-muster roll; this 10-column wages sheet numbered Form I is not among them",
	},
	{
		id: "karma-lc-mizoram-code-oshwc-ii-register-of-establishment", state: "Mizoram", act: "code_oshwc", form: "Form II",
		reason: "Not an employer's register: Mizoram Occupational Safety, Health and Working Conditions Rules, 2026 (No. B-11011/12/2026-LESDE dated 12-08-2026, Mizoram Gazette Extraordinary Issue No. 674 dated 13-08-2026), rule 4(7)-(8), have the registering officer maintain the register of establishments in Form-II; the registers the employer maintains are listed in rule 32(1)",
	},
}

func (c *Catalogue) applyGazetteCorrections() error {
	no := false
	for _, g := range gazetteCorrections {
		i, ok := c.byID[g.id]
		if !ok {
			continue // a later catalogue may drop the sheet
		}
		e := c.entries[i]
		if e.State != g.state || e.ActCode != g.act || e.FormCode != g.form {
			return &correctionError{g.id}
		}
		e.Preferred = &no
		e.Notes = append(append([]string(nil), e.Notes...), "Gazette correction (14 Dec 2026), not offered as an employer's register: "+g.reason)
		c.entries[i] = e
	}
	return nil
}

type correctionError struct{ id string }

func (e *correctionError) Error() string {
	return "library: gazette correction " + e.id + ": the entry is not the expected state, Code and form"
}
