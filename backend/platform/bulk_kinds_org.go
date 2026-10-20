// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: bulk imports for organisation set-up screens — people and
// access, contractor sites (contracts), registrations and licences, and a
// consultant's client list. Each row is checked by the owning workstream's
// validator (checkRoleAndLocations, normaliseContract, normaliseEntity,
// normaliseEngagement, the onboarding registration keys) and saved through
// its repository method.

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"interim-registers/workforce"
)

func init() {
	registerBulkKind(bulkMembersKind())
	registerBulkKind(bulkContractsKind())
	registerBulkKind(bulkRegistrationsKind())
	registerBulkKind(bulkClientsKind())
}

// ---------- people and access ----------

func bulkMembersKind() *bulkKind {
	return &bulkKind{ID: "members", Title: "People and access", Screen: "People and access", Cap: "access.manage", ReadCap: "access.manage", Sheet: "Members",
		MaxRows: 500,
		Cols: []bulkCol{
			{Name: "Email", Req: true, Help: "Sign-in email; the row's key.", Example: "new.preparer@records.example"},
			{Name: "Name", Req: true, Help: "Full name (new members; an existing member's name is not changed here).", Example: "Synthetic Preparer"},
			{Name: "Role", Req: true, Help: "Role id as listed on People and access, e.g. company_preparer, location_user, auditor.", Example: "location_user"},
			{Name: "Locations", Help: "Location codes or names separated by ; — only for a location user.", Example: "PNQ01"},
			{Name: "Initial Password", Help: fmt.Sprintf("New members only, %d to %d characters; share it privately. Ignored for existing members: upload never changes a password.", minPasswordLen, maxPasswordLen), Example: "synthetic-start-2026"},
		},
		Notes: []string{"Existing members are matched by email; their role and locations are updated. Members are not removed by upload.",
			"The organisation keeps at least one administrator: a file that would remove the last one is refused."},
		Plan: planBulkMembers}
}

func planBulkMembers(c *bulkCtx) error {
	s, a := c.s, c.a
	users, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list members: %w", err)
	}
	byEmail := map[string]User{}
	for _, u := range users {
		byEmail[strings.ToLower(u.Email)] = u
	}
	locs, locNames, err := s.bulkLocations(a)
	if err != nil {
		return err
	}
	namesOf := func(ids []string) string {
		var out []string
		for _, id := range ids {
			out = append(out, locNames[id])
		}
		return strings.Join(out, ";")
	}
	finalAdmin := map[string]bool{} // user id or new email -> admin after the file
	for _, u := range users {
		d, _ := effectiveRole(u, a.Org.Kind)
		finalAdmin[u.ID] = d.Admin
	}
	var lastAdminRows []bulkRow
	err = c.each(func(r bulkRow) {
		email, ok := normaliseEmail(r.get("Email"))
		if !ok {
			c.fail(r, r.get("Email"), "a valid email is required")
			return
		}
		if !c.claim(r, email) {
			return
		}
		role := strings.TrimSpace(r.get("Role"))
		var locIDs []string
		for _, v := range bulkSplit(r.get("Locations")) {
			id, msg := c.location(locs, v)
			if msg != "" {
				c.fail(r, email, msg)
				return
			}
			locIDs = append(locIDs, id)
		}
		clean, e := s.checkRoleAndLocations(a, role, locIDs)
		if e != nil {
			c.fail(r, email, e.Msg)
			return
		}
		pw := r.get("Initial Password")
		cur, exists := byEmail[email]
		if !exists {
			name, ok := cleanText(r.get("Name"), 120)
			if !ok || name == "" {
				c.fail(r, email, "name is required (max 120 characters)")
				return
			}
			if utf8.RuneCountInString(pw) < minPasswordLen || len(pw) > maxPasswordLen {
				c.fail(r, email, fmt.Sprintf("a new member needs an Initial Password of %d to %d characters", minPasswordLen, maxPasswordLen))
				return
			}
			if _, err := s.repo.UserByEmail(email); err == nil {
				c.fail(r, email, "an account with this email already exists in another organisation")
				return
			}
			finalAdmin["new:"+email] = roleTable[role].Admin
			u := User{OrgID: a.Org.ID, Name: name, Email: email, Role: role, LocationIDs: clean}
			c.change(r, email, true, []string{"role: " + role}, func(tx Repository) error {
				// argon2id runs only at commit, never for the preview
				ph, err := hashPassword(pw)
				if err != nil {
					return fmt.Errorf("hash password: %w", err)
				}
				u.ID, u.PasswordHash, u.CreatedAt = newID("usr_"), ph, s.now()
				if err := tx.PutUser(u); err != nil {
					if errors.Is(err, ErrConflict) {
						return errf(409, "email_taken", "%s was registered meanwhile", email)
					}
					return err
				}
				return nil
			})
			return
		}
		d, _ := effectiveRole(cur, a.Org.Kind)
		curRole := d.ID
		if curRole == "" {
			curRole = cur.Role
		}
		changes := bulkDiff("role", curRole, role, "locations", namesOf(cur.LocationIDs), namesOf(clean))
		if len(changes) == 0 {
			c.unchanged(r, email)
			return
		}
		finalAdmin[cur.ID] = roleTable[role].Admin
		if d.Admin && !roleTable[role].Admin {
			lastAdminRows = append(lastAdminRows, r)
		}
		u := cur
		u.Role, u.LocationIDs = role, clean
		c.change(r, email, false, changes, func(tx Repository) error { return tx.PutUser(u) })
	})
	if err != nil {
		return err
	}
	admins := 0
	for _, v := range finalAdmin {
		if v {
			admins++
		}
	}
	if admins == 0 {
		for _, r := range lastAdminRows {
			c.markError(r, "the organisation must keep at least one administrator")
		}
	}
	return nil
}

// markError turns an already planned row into an error (a rule that needs
// the whole file, such as the last administrator).
func (c *bulkCtx) markError(r bulkRow, msg string) {
	for i := range c.res {
		if c.res[i].Row == r.N {
			c.res[i].Action, c.res[i].Changes = "error", nil
			c.res[i].Messages = append(c.res[i].Messages, msg)
		}
	}
}

// ---------- contractor sites ----------

func bulkContractsKind() *bulkKind {
	return &bulkKind{ID: "contracts", Title: "Contractor sites", Screen: "Client sites (CTR01)", Cap: "contract.write", ReadCap: "contract.read", Sheet: "Contracts",
		OrgKinds: []string{"contractor"}, MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Location Code", Req: true, Help: "Your site (location code or name).", Example: "PNQ01"},
			{Name: "Work Order", Req: true, Help: "Work order number; with the site it is the row's key.", Example: "SYN-WO-2026-01"},
			{Name: "Principal Employer Name", Req: true, Example: "Synthetic Principal Employer Ltd"},
			{Name: "Principal Employer Address", Req: true, Example: "Synthetic address: 9 Demo Park, Pune"},
			{Name: "Nature of Work", Example: "Housekeeping"},
			{Name: "Start Date", Req: true, Help: "YYYY-MM-DD", Example: "2026-04-01"},
			{Name: "End Date", Req: true, Help: "YYYY-MM-DD", Example: "2027-03-31"},
			{Name: "Headcount Cap", Req: true, Help: "Maximum workers under the contract (CLRA licence).", Example: "40"},
			{Name: "CLRA Licence", Example: "SYN-CLRA-1101"},
			{Name: "PE Registration", Example: ""},
			{Name: "BOCW Registration", Example: ""},
			{Name: "ISMW Licence", Example: ""},
		},
		Notes: []string{"Saving a contract writes the principal employer and licence onto the site, as the single-item form does."},
		Plan:  planBulkContracts}
}

func planBulkContracts(c *bulkCtx) error {
	s, a := c.s, c.a
	existing, err := s.repo.ListContracts(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list contracts: %w", err)
	}
	byKey := map[string]Contract{}
	for _, x := range existing {
		byKey[x.LocationID+"|"+strings.ToUpper(x.WorkOrder)] = x
	}
	locs, _, err := s.bulkLocations(a)
	if err != nil {
		return err
	}
	emp, err := s.defaultEntity(a.Org.ID)
	if err != nil {
		return fmt.Errorf("employer entity: %w", err)
	}
	return c.each(func(r bulkRow) {
		key := r.get("Location Code") + " / " + r.get("Work Order")
		locID, msg := c.location(locs, r.get("Location Code"))
		if msg != "" {
			c.fail(r, key, msg)
			return
		}
		if !c.claim(r, locID+"|"+r.get("Work Order")) {
			return
		}
		capN, err := strconv.Atoi(strings.TrimSpace(r.get("Headcount Cap")))
		if err != nil {
			c.fail(r, key, "Headcount Cap must be a whole number")
			return
		}
		in := contractInput{LocationID: locID, WorkOrder: r.get("Work Order"), PrincipalEmployerName: r.get("Principal Employer Name"),
			PrincipalEmployerAddress: r.get("Principal Employer Address"), NatureOfWork: r.get("Nature of Work"), StartDate: r.get("Start Date"),
			EndDate: r.get("End Date"), HeadcountCap: capN, Licences: map[string]string{"clra_licence": r.get("CLRA Licence"),
				"pe_registration": r.get("PE Registration"), "bocw_registration": r.get("BOCW Registration"), "ismw_licence": r.get("ISMW Licence")}}
		base := byKey[locID+"|"+strings.ToUpper(strings.TrimSpace(in.WorkOrder))]
		nc, loc, errs := s.normaliseContract(a, in, base)
		if len(errs) > 0 {
			c.fail(r, key, errs...)
			return
		}
		changes := bulkContractDiff(base, nc)
		if base.ID != "" && len(changes) == 0 {
			c.unchanged(r, key)
			return
		}
		now := s.now()
		expect := base.Version
		if base.ID == "" {
			nc.ID, nc.OrgID, nc.Version, nc.CreatedAt, nc.EmployerEntityID = newID("ctr_"), a.Org.ID, 1, now, emp.ID
		} else {
			nc.Version = base.Version + 1
		}
		nc.UpdatedAt = now
		site := *loc
		c.change(r, key, base.ID == "", changes, func(tx Repository) error {
			// a later row for the same site sees the site as an earlier row left it
			if cur, err := tx.Location(a.Org.ID, site.ID); err == nil {
				site = cur
			}
			synced := contractSyncSite(site, nc, emp)
			return tx.PutContract(nc, &synced, expect)
		})
	})
}

func bulkContractDiff(a, b Contract) []string {
	lic := func(m map[string]string) string {
		var out []string
		for _, k := range sortedKeys(m) {
			out = append(out, k+"="+m[k])
		}
		return strings.Join(out, ";")
	}
	return bulkDiff("principal_employer_name", a.PrincipalEmployerName, b.PrincipalEmployerName,
		"principal_employer_address", a.PrincipalEmployerAddress, b.PrincipalEmployerAddress,
		"nature_of_work", a.NatureOfWork, b.NatureOfWork, "start_date", a.StartDate, b.StartDate, "end_date", a.EndDate, b.EndDate,
		"headcount_cap", strconv.Itoa(a.HeadcountCap), strconv.Itoa(b.HeadcountCap), "licences", lic(a.Licences), lic(b.Licences))
}

// ---------- registrations and licences ----------

func bulkRegistrationsKind() *bulkKind {
	return &bulkKind{ID: "registrations", Title: "Registrations and licences", Screen: "Locations", Cap: "location.manage", ReadCap: "location.read", Sheet: "Registrations",
		MaxRows: 20000,
		Cols: []bulkCol{
			{Name: "Location Code", Req: true, Help: "An existing location (code or name).", Example: "PNQ01"},
			{Name: "Registration Key", Req: true, Help: "One of: " + strings.Join(registrationKeys, ", "), Example: "factory_licence"},
			{Name: "Number", Req: true, Help: "Registration or licence number (max 80 characters).", Example: "SYN-MH-FAC-0002"},
			{Name: "Valid To", Help: "Expiry date, YYYY-MM-DD; renewals appear on the compliance calendar.", Example: "2027-12-31"},
		},
		Notes: []string{"Only the registrations in the file change; others on the location stay as they are. To add locations, use the onboarding workbook."},
		Plan:  planBulkRegistrations}
}

func planBulkRegistrations(c *bulkCtx) error {
	s, a := c.s, c.a
	locs, err := s.repo.ListLocations(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list locations: %w", err)
	}
	profs, err := s.repo.LocationProfiles(a.Org.ID)
	if err != nil {
		return fmt.Errorf("location profiles: %w", err)
	}
	byID := map[string]workforce.Location{}
	for _, l := range locs {
		byID[l.ID] = l
	}
	keys, _, err := s.bulkLocations(a)
	if err != nil {
		return err
	}
	// one planned location per site; rows for the same site edit it together
	type site struct {
		l  workforce.Location
		p  LocationProfile
		on bool
	}
	sites := map[string]*site{}
	var order []string
	err = c.each(func(r bulkRow) {
		key := r.get("Location Code") + " / " + strings.ToLower(r.get("Registration Key"))
		locID, msg := c.location(keys, r.get("Location Code"))
		if msg != "" {
			c.fail(r, key, msg)
			return
		}
		rk := strings.ToLower(strings.TrimSpace(r.get("Registration Key")))
		if !contains(registrationKeys, rk) {
			c.fail(r, key, "unknown registration key "+quote(rk)+"; allowed: "+strings.Join(registrationKeys, ", "))
			return
		}
		if !c.claim(r, locID+"|"+rk) {
			return
		}
		num, ok := cleanText(r.get("Number"), 80)
		if !ok || num == "" {
			c.fail(r, key, "registration number must be plain text (max 80 characters)")
			return
		}
		validTo := r.get("Valid To")
		if validTo != "" && !validDate(validTo) {
			c.fail(r, key, "Valid To must be a date YYYY-MM-DD")
			return
		}
		st, ok := sites[locID]
		if !ok {
			l := byID[locID]
			p := profs[locID]
			l.Registrations = cloneStrMap(l.Registrations)
			p.RegValidTo = cloneStrMap(p.RegValidTo)
			st = &site{l: l, p: p}
			sites[locID] = st
		}
		changes := bulkDiff(rk, st.l.Registrations[rk], num, rk+" valid to", st.p.RegValidTo[rk], validTo)
		if len(changes) == 0 {
			c.unchanged(r, key)
			return
		}
		st.l.Registrations[rk] = num
		if validTo == "" {
			delete(st.p.RegValidTo, rk)
		} else {
			st.p.RegValidTo[rk] = validTo
		}
		var apply func(tx Repository) error
		if !st.on {
			st.on = true
			order = append(order, locID)
			apply = func(tx Repository) error {
				p := st.p
				p.OrgID, p.LocationID, p.UpdatedAt = a.Org.ID, locID, s.now()
				if p.Jurisdiction.Status == "" {
					p.Jurisdiction.Status = "unmapped"
				}
				return tx.ApplyOnboardingPlan(OnboardingPlan{OrgID: a.Org.ID, Locations: []workforce.Location{st.l}, Profiles: []LocationProfile{p}})
			}
		} else {
			apply = func(Repository) error { return nil } // saved with the site's first row
		}
		c.change(r, key, false, changes, apply)
	})
	_ = order
	return err
}

func cloneStrMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// ---------- consultant client list ----------

func bulkClientsKind() *bulkKind {
	return &bulkKind{ID: "clients", Title: "Client list", Screen: "Clients (CON01)", Cap: "client.manage", ReadCap: "client.read", Sheet: "Clients",
		OrgKinds: []string{"consultant"}, MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Client Code", Req: true, Help: "Your short code for the client; the row's key.", Example: "SYNCL01"},
			{Name: "Client Name", Req: true, Help: "Legal name.", Example: "Synthetic Client Industries Pvt Ltd"},
			{Name: "Legal Form", Help: "e.g. private_limited, llp, partnership, proprietorship.", Example: "private_limited"},
			{Name: "PAN", Help: "Stored masked (last 4 only).", Example: ""},
			{Name: "GSTIN", Example: ""},
			{Name: "State", Example: "Maharashtra"},
			{Name: "Industry", Example: "manufacturing"},
			{Name: "Address", Example: "Synthetic address: 4 Demo Lane, Mumbai"},
			{Name: "Services", Help: "Engagement services separated by ;: " + strings.Join(engagementServices, ", "), Example: "registers;returns"},
			{Name: "Engagement Start", Help: "YYYY-MM-DD; needed when Services is filled.", Example: "2026-04-01"},
			{Name: "Engagement End", Help: "YYYY-MM-DD", Example: ""},
			{Name: "Scope", Example: "Monthly registers for two sites"},
			{Name: "Preparer Email", Help: "A consultant administrator or preparer of your organisation.", Example: ""},
			{Name: "Reviewer Email", Help: "A different person: administrator, reviewer or client approver.", Example: ""},
			{Name: "Contact Name", Example: "Synthetic Contact"},
			{Name: "Contact Email", Example: "contact@client.example"},
			{Name: "Contact Phone", Example: ""},
		},
		Notes: []string{"Clients are matched by Client Code; an existing client's details and engagement are updated."},
		Plan:  planBulkClients}
}

func planBulkClients(c *bulkCtx) error {
	s, a := c.s, c.a
	ents, _, err := s.orgEntities(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list entities: %w", err)
	}
	byCode := map[string]Entity{}
	for _, e := range ents {
		if e.Code != "" {
			byCode[strings.ToUpper(e.Code)] = e
		}
	}
	engs, err := s.repo.ListEngagements(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list engagements: %w", err)
	}
	engBy := map[string]Engagement{}
	for _, e := range engs {
		engBy[e.EntityID] = e
	}
	members, _, err := s.memberRefs(a.Org.ID, a.Org.Kind)
	if err != nil {
		return fmt.Errorf("members: %w", err)
	}
	memberByEmail := map[string]string{}
	for id, m := range members {
		memberByEmail[strings.ToLower(m.Email)] = id
	}
	return c.each(func(r bulkRow) {
		code := strings.ToUpper(strings.TrimSpace(r.get("Client Code")))
		if code == "" {
			c.fail(r, "", "Client Code is required")
			return
		}
		if !c.claim(r, code) {
			return
		}
		base, exists := byCode[code]
		if exists && base.Kind != "client" {
			c.fail(r, code, "code "+code+" belongs to an entity that is not a client")
			return
		}
		in := entityInput{Kind: "client", Code: code, Name: r.get("Client Name"), LegalForm: strings.ToLower(r.get("Legal Form")), PAN: r.get("PAN"),
			GSTIN: r.get("GSTIN"), State: r.get("State"), Industry: r.get("Industry"), Address: r.get("Address")}
		if exists {
			in.PANMasked = base.PANMasked
			in.CommonName, in.CIN, in.GroupName, in.ParentEntityID = base.CommonName, base.CIN, base.GroupName, base.ParentEntityID
		}
		ent, errs := s.normaliseEntity(a, in, base)
		var eng Engagement
		wantEng := r.get("Services") != "" || r.get("Engagement Start") != ""
		if wantEng {
			ei := engagementInput{Scope: r.get("Scope"), Services: bulkSplit(strings.ToLower(r.get("Services"))), StartDate: r.get("Engagement Start"), EndDate: r.get("Engagement End")}
			for col, dst := range map[string]*string{"Preparer Email": &ei.PreparerID, "Reviewer Email": &ei.ReviewerID} {
				if v := strings.ToLower(strings.TrimSpace(r.get(col))); v != "" {
					id, ok := memberByEmail[v]
					if !ok {
						errs = append(errs, col+" "+quote(v)+" is not a member of your organisation")
						continue
					}
					*dst = id
				}
			}
			if n := r.get("Contact Name"); n != "" {
				ei.Contacts = []ClientContact{{Name: n, Email: r.get("Contact Email"), Phone: r.get("Contact Phone")}}
			}
			var e2 []string
			eng, e2 = s.normaliseEngagement(a, ei, members)
			errs = append(errs, e2...)
		}
		if len(errs) > 0 {
			c.fail(r, code, errs...)
			return
		}
		entChanges := diffEntity(base, ent)
		oldEng, hadEng := engBy[base.ID]
		var engChanges []FieldChange
		if wantEng {
			cmp := eng
			if hadEng {
				cmp.Version, cmp.CreatedAt = oldEng.Version, oldEng.CreatedAt
			}
			engChanges = diffEngagement(oldEng, cmp, members)
		}
		if exists && len(entChanges) == 0 && len(engChanges) == 0 {
			c.unchanged(r, code)
			return
		}
		var shown []string
		for _, ch := range append(append([]FieldChange{}, entChanges...), engChanges...) {
			shown = append(shown, bulkDiff(ch.Field, fmt.Sprint(ch.From), fmt.Sprint(ch.To))...)
		}
		sort.Strings(shown)
		now := s.now()
		expect := 0
		if exists {
			ent.Version, expect = base.Version+1, base.Version
		} else {
			ent.ID, ent.OrgID, ent.Version, ent.CreatedAt = newID("ent_"), a.Org.ID, 1, now
		}
		ent.UpdatedAt = now
		action := "updated"
		if !exists {
			action = "created"
		}
		c.change(r, code, !exists, shown, func(tx Repository) error {
			if len(entChanges) > 0 || !exists {
				ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: ent.Version, Action: action, Changes: entChanges,
					Note: "Bulk upload " + c.jobID, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
				if err := tx.PutEntity(ent, ch, expect); err != nil {
					return err
				}
			}
			if len(engChanges) == 0 {
				return nil
			}
			e := eng
			e.OrgID, e.EntityID, e.UpdatedAt, e.UpdatedBy, e.Version, e.CreatedAt = a.Org.ID, ent.ID, now, a.User.ID, 1, now
			ev := 0
			if hadEng {
				e.Version, e.CreatedAt, ev = oldEng.Version+1, oldEng.CreatedAt, oldEng.Version
			}
			ech := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: e.Version, Action: "engagement_updated", Changes: engChanges,
				Note: "Bulk upload " + c.jobID, ActorID: a.User.ID, ActorName: a.User.Name, At: now}
			return tx.PutEngagement(e, ech, ev)
		})
	})
}
