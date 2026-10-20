// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Bulk loading of contractor documents through workstream U's framework
// (template, preview, commit). A row states one checklist item of one
// engagement and month — validity, payment date and amount, headcount,
// reference — as the single upload form does; the proof file is uploaded
// on the portal afterwards and until then the item is marked "proof file
// not uploaded yet". PF and ESI challans are not accepted here: their
// amounts come only from the ECR and ESIC files (ccompliance_statfiles.go).

import (
	"fmt"
	"strconv"
	"strings"
)

func init() { registerBulkKind(ccBulkDocsKind()) }

func ccBulkDocsKind() *bulkKind {
	return &bulkKind{ID: "contractor_documents", Title: "Contractor documents", Screen: "Contractor portal (CTR06)", Cap: "cc.portal", ReadCap: "cc.read", Sheet: "Documents",
		OrgKinds: []string{"contractor"}, MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Work Order", Req: true, Help: "The engagement's work order; with the period and item it is the row's key.", Example: "SYN-WO-2026-01"},
			{Name: "Period", Req: true, Help: "Wage month YYYY-MM.", Example: "2026-09"},
			{Name: "Item", Req: true, Help: "registers, wage_proof, pt_proof, lwf_proof, clra_licence, bocw_registration, ismw_licence, insurance_policy or headcount.", Example: "wage_proof"},
			{Name: "Amount", Help: "Rupees; for wage, PT and LWF proofs.", Example: "90000.00"},
			{Name: "Payment Date", Help: "YYYY-MM-DD; for wage, PT and LWF proofs.", Example: "2026-10-06"},
			{Name: "Valid From", Help: "YYYY-MM-DD; licences, registrations and policies."},
			{Name: "Valid To", Help: "YYYY-MM-DD; licences, registrations and policies."},
			{Name: "Headcount", Help: "Workers deployed (headcount) or the licence's worker limit (clra_licence)."},
			{Name: "Reference", Help: "UTR, licence, registration or policy number.", Example: "SYN-UTR-1"},
			{Name: "Notes"},
		},
		Notes: []string{"Rows record the details only; upload each proof file on the portal. PF and ESI challans are read from the ECR and ESIC files and cannot be loaded here."},
		Plan:  planCCBulkDocs}
}

func planCCBulkDocs(c *bulkCtx) error {
	s, a := c.s, c.a
	cs, err := s.repo.ListContracts(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list contracts: %w", err)
	}
	byWO := map[string][]Contract{}
	for _, x := range s.ccVisible(a, cs) {
		byWO[strings.ToUpper(strings.TrimSpace(x.WorkOrder))] = append(byWO[strings.ToUpper(strings.TrimSpace(x.WorkOrder))], x)
	}
	docs, err := s.ccDocuments(a.Org.ID, "")
	if err != nil {
		return fmt.Errorf("list documents: %w", err)
	}
	set := s.ccSettingsFor(a.Org.ID)
	return c.each(func(r bulkRow) {
		wo, period, key := r.get("Work Order"), r.get("Period"), strings.ToLower(r.get("Item"))
		rowKey := wo + " / " + period + " / " + key
		matches := byWO[strings.ToUpper(wo)]
		switch {
		case len(matches) == 0:
			c.fail(r, rowKey, "Work Order is not one of your engagements")
			return
		case len(matches) > 1:
			c.fail(r, rowKey, "Work Order is used by more than one engagement; upload these on the portal")
			return
		case !validPeriod(period):
			c.fail(r, rowKey, "Period must be YYYY-MM")
			return
		case ccStatPart[key] != "":
			c.fail(r, rowKey, "PF and ESI challans are read from the ECR and ESIC files; upload them on the portal")
			return
		}
		ct := matches[0]
		var it *CCChecklistItem
		for i := range set.Checklist {
			if set.Checklist[i].Key == key {
				it = &set.Checklist[i]
			}
		}
		if it == nil || !it.Enabled || !ccApplies(*it, ct) {
			c.fail(r, rowKey, "Item is not on this engagement's checklist")
			return
		}
		if !ccActive(ct, period) {
			c.fail(r, rowKey, "the engagement does not run in "+period)
			return
		}
		if !c.claim(r, ct.ID+"|"+period+"|"+key) {
			return
		}
		doc := CCDocument{OrgID: a.Org.ID, ContractID: ct.ID, Period: period, ItemKey: key, Review: "pending", StatementOnly: true,
			Amount: r.get("Amount"), PaidOn: r.get("Payment Date"), ValidFrom: r.get("Valid From"), ValidTo: r.get("Valid To"), Reference: r.get("Reference"), Notes: r.get("Notes")}
		var errs []string
		switch it.Fields {
		case "amount_paid":
			if p, err := parseMoney(doc.Amount); err != nil || p <= 0 {
				errs = append(errs, "Amount is required (rupees, up to 2 decimals)")
			}
			if !validDate(doc.PaidOn) {
				errs = append(errs, "Payment Date is required (YYYY-MM-DD)")
			}
		case "validity":
			if !validDate(doc.ValidTo) || (doc.ValidFrom != "" && !validDate(doc.ValidFrom)) || (doc.ValidFrom != "" && doc.ValidFrom > doc.ValidTo) {
				errs = append(errs, "Valid To is required and Valid From optional (YYYY-MM-DD, from not after to)")
			}
		}
		if h := r.get("Headcount"); h != "" {
			n, err := strconv.Atoi(h)
			if err != nil || n < 1 || n > 100000 {
				errs = append(errs, "Headcount must be a whole number from 1 to 100000")
			}
			doc.Headcount = n
		} else if it.Fields == "headcount" {
			errs = append(errs, "Headcount is required")
		}
		for _, f := range []*string{&doc.Reference, &doc.Notes} {
			if v, ok := cleanText(*f, 1000); ok {
				*f = v
			} else {
				errs = append(errs, "Reference and Notes must be plain text")
			}
		}
		if len(errs) > 0 {
			c.fail(r, rowKey, errs...)
			return
		}
		var cur *CCDocument
		for i := range docs {
			if docs[i].ContractID == ct.ID && docs[i].Period == period && docs[i].ItemKey == key {
				cur = &docs[i]
			}
		}
		if cur != nil && !cur.StatementOnly {
			c.fail(r, rowKey, "a file for this item is already on record; replace it on the portal")
			return
		}
		if cur != nil && cur.Amount == doc.Amount && cur.PaidOn == doc.PaidOn && cur.ValidFrom == doc.ValidFrom && cur.ValidTo == doc.ValidTo &&
			cur.Headcount == doc.Headcount && cur.Reference == doc.Reference && cur.Notes == doc.Notes {
			c.unchanged(r, rowKey)
			return
		}
		changes := []string{it.Label + " for " + period + " (details; proof file to follow)"}
		c.change(r, rowKey, cur == nil, changes, func(Repository) error {
			st, err := s.ccStore()
			if err != nil {
				return err
			}
			d := doc
			d.ID, d.UploadedBy, d.UploadedAt, d.FileName = newID("ccd_"), a.User.Name+" (bulk)", s.now(), ""
			return st.mutate(func(x *ccState) error {
				d.Version = 1
				for id, o := range x.Documents {
					if o.OrgID == d.OrgID && o.ContractID == d.ContractID && o.ItemKey == d.ItemKey && o.Period == d.Period {
						if o.Version >= d.Version {
							d.Version = o.Version + 1
						}
						if !o.Superseded {
							o.Superseded = true
							x.Documents[id] = o
						}
					}
				}
				x.Documents[d.ID] = d
				return nil
			})
		})
	})
}
