// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Phase 2, workstream A demo seed (synthetic-only mode): a consultant tenant
// with three client entities and a contractor tenant with two contracts at
// principal employers' sites. Payroll data reuses the demo company's
// synthetic pattern (sample.go) remapped to each tenant's own locations.
// Every name, number and identifier is invented. Idempotent per tenant: a
// tenant is skipped when its administrator persona already exists.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	consultantDemoOrgName = "Synthetic Advisory LLP"
	contractorDemoOrgName = "Synthetic Facility Services"
)

// ConsultantDemoPersonas and ContractorDemoPersonas: the first is the
// tenant administrator. Password: DemoPassword.
var ConsultantDemoPersonas = []DemoPersona{
	{Email: "consultant.demo@records.example", Name: "Chitra Consultant (synthetic)", Role: "consultant_admin"},
	{Email: "consultant.preparer.demo@records.example", Name: "Kiran Preparer (synthetic)", Role: "consultant_preparer"},
}

var ContractorDemoPersonas = []DemoPersona{
	{Email: "contractor.demo@records.example", Name: "Charan Contractor (synthetic)", Role: "contractor_admin"},
	{Email: "contractor.preparer.demo@records.example", Name: "Priti Preparer (synthetic)", Role: "contractor_preparer"},
}

// seedOrgDemo seeds both tenants (called from SeedDemo).
func (s *Server) seedOrgDemo() error {
	if err := s.seedConsultantDemo(); err != nil {
		return fmt.Errorf("seed consultant demo tenant: %w", err)
	}
	if err := s.seedContractorDemo(); err != nil {
		return fmt.Errorf("seed contractor demo tenant: %w", err)
	}
	return nil
}

// seedTenant creates the org, its administrator, the default entity and
// the other personas; it returns nil org when the tenant already exists.
func (s *Server) seedTenant(name, kind string, people []DemoPersona) (*workforce.Org, map[string]User, error) {
	if _, err := s.repo.UserByEmail(people[0].Email); err == nil {
		return nil, nil, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, nil, err
	}
	ph, err := hashPassword(DemoPassword)
	if err != nil {
		return nil, nil, err
	}
	now := s.now()
	org := workforce.Org{ID: newID("org_"), Name: name, Kind: kind, CreatedAt: now}
	users := map[string]User{}
	for i, p := range people {
		pw := ph
		if p.Password != "" {
			pw, err = hashPassword(p.Password)
			if err != nil {
				return nil, nil, err
			}
		}
		u := User{ID: newID("usr_"), OrgID: org.ID, Name: p.Name, Email: p.Email, PasswordHash: pw, CreatedAt: now.Add(demoOffset(i)), Role: p.Role}
		if i == 0 {
			sub := Subscription{OrgID: org.ID, Status: "trial", TrialTier: workforce.TierFree, BundleLimit: trialBundleCap, CreatedAt: now}
			if err := s.repo.CreateAccount(u, org, sub); err != nil {
				return nil, nil, err
			}
		} else if err := s.repo.PutUser(u); err != nil {
			return nil, nil, err
		}
		users[p.Role] = u
	}
	if _, err := s.repo.EnsureDefaultEntity(org, now); err != nil {
		return nil, nil, err
	}
	return &org, users, nil
}

// orgSeedRemappedDataset builds the demo payroll with the demo locations named
// in m moved to the given location ids; other demo locations are dropped.
func orgSeedRemappedDataset(orgID, name string, m map[string]string, now time.Time) workforce.Dataset {
	locIDs := map[string]string{}
	var keep []workforce.Location
	for _, l := range demoLocations {
		if id, ok := m[l.Name]; ok {
			locIDs[l.Name] = id
			keep = append(keep, workforce.Location{ID: id})
		} else {
			locIDs[l.Name] = "unused:" + l.Name
		}
	}
	ds := filterDataset(buildDemoDataset(locIDs).ds, keep, nil)
	ds.ID, ds.OrgID, ds.Name, ds.CreatedAt = newID("ds_"), orgID, name, now
	return ds
}

func (s *Server) seedEntity(orgID string, e Entity, actor User) (Entity, error) {
	now := s.now()
	e.ID, e.OrgID, e.Version, e.CreatedAt, e.UpdatedAt = newID("ent_"), orgID, 1, now, now
	if e.Status == "" {
		e.Status = "active"
	}
	if e.Registrations == nil {
		e.Registrations = map[string]string{}
	}
	ch := EntityChange{ID: newID("ech_"), OrgID: orgID, EntityID: e.ID, Version: 1, Action: "created", Changes: diffEntity(Entity{}, e),
		Note: "Synthetic demo seed", ActorID: actor.ID, ActorName: actor.Name, At: now}
	return e, s.repo.PutEntity(e, ch, 0)
}

// seedSalesDesk adds the showcase consultant. A consultant administrator
// sees every client of the firm, which is the desk used to walk a buyer
// through more than one company. Idempotent.
func (s *Server) seedSalesDesk() error {
	admin, err := s.repo.UserByEmail(ConsultantDemoPersonas[0].Email)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := s.repo.UserByEmail("sales@karmamgmt.com"); err == nil {
		return nil
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	ph, err := hashPassword(ShowcasePassword)
	if err != nil {
		return err
	}
	u := User{ID: newID("usr_"), OrgID: admin.OrgID, Name: "Karma sales desk", Email: "sales@karmamgmt.com", PasswordHash: ph, CreatedAt: s.now(), Role: "consultant_admin"}
	return s.repo.PutUser(u)
}

func (s *Server) seedConsultantDemo() error {
	org, users, err := s.seedTenant(consultantDemoOrgName, "consultant", ConsultantDemoPersonas)
	if err != nil {
		return err
	}
	if err := s.seedSalesDesk(); err != nil {
		return err
	}
	if org == nil {
		return nil
	}
	admin, prep := users["consultant_admin"], users["consultant_preparer"]
	now := s.now()
	type client struct {
		ent   Entity
		locs  []workforce.Location
		from  map[string]string // demo location name -> client location name
		eng   *Engagement
		label string
	}
	clients := []client{
		{ent: Entity{Kind: "client", Name: "Synthetic Textiles Pvt Ltd", Code: "STX01", CommonName: "Synthetic Textiles", LegalForm: "private_limited", PANMasked: entityMaskPAN("AAACS1234T"),
			CIN: "U17110TN2015PTC000001", GroupName: "Synthetic Textiles group", Address: "Synthetic address: 4 Demo Mill Road, Tiruppur", State: "Tamil Nadu",
			Industry: "Knitted garments", Registrations: map[string]string{"pf_code": "SYN-TN-PF-1001", "esi_code": "SYN-TN-ESI-1001", "factory_licence": "SYN-TN-FAC-1001"}},
			locs: []workforce.Location{
				{Name: "Tiruppur knitting unit", Address: "Synthetic address: 4 Demo Mill Road", State: "Tamil Nadu", City: "Tiruppur", Zone: "South", PIN: "641604",
					EstablishmentTypes: []string{"factory"}, NatureOfWork: "Knitting and garment assembly", Headcount: 9, ManagerName: "Demo Unit Head (synthetic)",
					Registrations: map[string]string{"factory_licence": "SYN-TN-FAC-1001", "pf_code": "SYN-TN-PF-1001", "esi_code": "SYN-TN-ESI-1001"}},
				{Name: "Coimbatore head office", Address: "Synthetic address: 22 Demo Avenue, RS Puram", State: "Tamil Nadu", City: "Coimbatore", Zone: "South", PIN: "641002",
					EstablishmentTypes: []string{"shop", "commercial"}, Headcount: 8, ManagerName: "Demo Office Manager (synthetic)",
					Registrations: map[string]string{"se": "SYN-TN-SE-1002", "pf_code": "SYN-TN-PF-1001"}},
			},
			from:  map[string]string{"Pune plant": "Tiruppur knitting unit", "Bengaluru HQ office": "Coimbatore head office"},
			label: "Synthetic Textiles Pvt Ltd — synthetic payroll (demo pattern)",
			eng: &Engagement{Scope: "Monthly statutory registers, PF and ESI returns and display notices for both Tamil Nadu establishments.",
				Services: []string{"registers", "returns", "notices"}, StartDate: "2026-04-01", EndDate: "2027-03-31",
				Contacts:   []ClientContact{{Name: "Meena Iyer (synthetic)", Role: "HR manager", Email: "hr@textiles.synthetic.example"}},
				PreparerID: prep.ID, ReviewerID: admin.ID}},
		{ent: Entity{Kind: "client", Name: "Synthetic Retail Ltd", Code: "SRL01", CommonName: "Synthetic Retail", LegalForm: "public_limited", PANMasked: entityMaskPAN("AAACR5678R"),
			CIN: "L52100MH2010PLC000002", Address: "Synthetic address: 9 Demo Market Lane, Mumbai", State: "Maharashtra", Industry: "Retail stores",
			Registrations: map[string]string{"pf_code": "SYN-MH-PF-2001", "esi_code": "SYN-MH-ESI-2001"}},
			locs: []workforce.Location{
				{Name: "Mumbai flagship store", Address: "Synthetic address: 9 Demo Market Lane, Fort", State: "Maharashtra", City: "Mumbai", Zone: "West", PIN: "400001",
					EstablishmentTypes: []string{"shop", "commercial"}, Headcount: 4, ManagerName: "Demo Store Manager (synthetic)",
					Registrations: map[string]string{"se": "SYN-MH-SE-2001", "pf_code": "SYN-MH-PF-2001"}},
				{Name: "Thane distribution warehouse", Address: "Synthetic address: Unit 3, Demo Logistics Park, Bhiwandi Road", State: "Maharashtra", City: "Thane", Zone: "West", PIN: "400601",
					EstablishmentTypes: []string{"commercial"}, Headcount: 7, ManagerName: "Demo Warehouse Lead (synthetic)",
					Registrations: map[string]string{"se": "SYN-MH-SE-2002", "pf_code": "SYN-MH-PF-2001", "esi_code": "SYN-MH-ESI-2001"}},
			},
			from:  map[string]string{"Gurugram sales office": "Mumbai flagship store", "Chennai contractor site": "Thane distribution warehouse"},
			label: "Synthetic Retail Ltd — synthetic payroll (demo pattern)",
			eng: &Engagement{Scope: "Registers and inspection packs for the Maharashtra stores and warehouse.",
				Services: []string{"registers", "inspection_packs"}, StartDate: "2026-07-01", EndDate: "2027-06-30",
				Contacts:   []ClientContact{{Name: "Rohan Desai (synthetic)", Role: "Store operations", Phone: "+91 00000 00002"}},
				PreparerID: admin.ID}},
		{ent: Entity{Kind: "client", Name: "Synthetic Software Services LLP", Code: "SSS01", LegalForm: "llp", Address: "Synthetic address: Tower B, Demo Tech Park, Hyderabad",
			State: "Telangana", Industry: "Software services", Registrations: map[string]string{"pf_code": "SYN-TG-PF-3001"}},
			locs: []workforce.Location{
				{Name: "Hyderabad tech park office", Address: "Synthetic address: Tower B, Demo Tech Park, Madhapur", State: "Telangana", City: "Hyderabad", Zone: "South", PIN: "500081",
					EstablishmentTypes: []string{"commercial"}, Headcount: 0, Registrations: map[string]string{"se": "SYN-TG-SE-3001"}},
			},
			eng: &Engagement{Scope: "Annual registers review (engagement ended; renewal pending).", Services: []string{"registers"},
				StartDate: "2025-04-01", EndDate: "2026-03-31", PreparerID: admin.ID}},
	}
	members, _, err := s.memberRefs(org.ID, org.Kind)
	if err != nil {
		return err
	}
	for i, c := range clients {
		ent, err := s.seedEntity(org.ID, c.ent, admin)
		if err != nil {
			return err
		}
		ids := map[string]string{}
		for _, l := range c.locs {
			l.ID, l.OrgID, l.EntityID = newID("loc_"), org.ID, ent.ID
			if err := s.repo.PutLocation(l); err != nil {
				return err
			}
			if err := s.seedLocProfile(l, fmt.Sprintf("%s-L%d", ent.Code, len(ids)+1)); err != nil {
				return err
			}
			ids[l.Name] = l.ID
		}
		if len(c.from) > 0 {
			m := map[string]string{}
			for demo, mine := range c.from {
				m[demo] = ids[mine]
			}
			if err := s.repo.PutDataset(orgSeedRemappedDataset(org.ID, c.label, m, now.Add(demoOffset(i)))); err != nil {
				return err
			}
		}
		if c.eng != nil {
			e := *c.eng
			e.OrgID, e.EntityID, e.Version, e.CreatedAt, e.UpdatedAt, e.UpdatedBy = org.ID, ent.ID, 1, now, now, admin.ID
			ch := EntityChange{ID: newID("ech_"), OrgID: org.ID, EntityID: ent.ID, Version: 1, Action: "engagement_updated",
				Changes: diffEngagement(Engagement{}, e, members), Note: "Synthetic demo seed", ActorID: admin.ID, ActorName: admin.Name, At: now}
			if err := s.repo.PutEngagement(e, ch, 0); err != nil {
				return err
			}
		}
		if i == 0 {
			if err := s.seedDoc(ent, "profile", complianceProfile{IndustryTags: []string{"textiles", "manufacturing"}, AGDefault: "derived",
				ScenarioFlags: []string{}, HeadcountCurrent: orgSeedIntP(17), HeadcountPeak: orgSeedIntP(22), WomenPresent: "Y", WomenCount: orgSeedIntP(6),
				WageBands: []wageBand{}, Notes: "Synthetic demo profile"}, admin); err != nil {
				return err
			}
			if err := s.seedDoc(ent, "policies", companyPolicies{Default: policyRow{CompanyCode: ent.Code, WagePaymentDueDay: orgSeedIntP(7), WeeklyOffPattern: "Sunday",
				OTRateMultiplier: orgSeedFloatP(2), LeaveEncashmentMode: "SeparationOnly", RoundingPolicy: "Nearest rupee", LeaveCLDays: orgSeedFloatP(8), LeaveSLDays: orgSeedFloatP(7), LeaveELDays: orgSeedFloatP(15)},
				Overrides: []policyRow{{CompanyCode: ent.Code, EstablishmentCode: "STX01-L1", WagePaymentDueDay: orgSeedIntP(7), WeeklyOffPattern: "Rotational",
					OTRateMultiplier: orgSeedFloatP(2), Notes: "Knitting unit runs a rotational weekly off (synthetic)"}}}, admin); err != nil {
				return err
			}
			ack := now.Add(time.Hour)
			h := Handoff{ID: newID("hof_"), OrgID: org.ID, EntityID: ent.ID, FromUserID: admin.ID, FromName: admin.Name, ToUserID: prep.ID, ToName: prep.Name,
				Subject: "source_data", Note: "September 2026 payroll received from the client (synthetic). Please map and validate before generating registers.",
				Status: "acknowledged", CreatedAt: now, AcknowledgedAt: &ack}
			if err := s.repo.PutHandoff(h); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) seedContractorDemo() error {
	org, users, err := s.seedTenant(contractorDemoOrgName, "contractor", ContractorDemoPersonas)
	if err != nil || org == nil {
		return err
	}
	admin := users["contractor_admin"]
	now := s.now()
	emp, err := s.defaultEntity(org.ID)
	if err != nil {
		return err
	}
	next := emp
	next.Code, next.CommonName = "SFS01", "Synthetic Facility"
	next.LegalForm, next.Address, next.State, next.Industry = "llp", "Synthetic address: 15 Demo Service Road, Pune", "Maharashtra", "Facility management services"
	next.Registrations = map[string]string{"pf_code": "SYN-MH-PF-5001", "esi_code": "SYN-MH-ESI-5001", "lwf_registration": "SYN-MH-LWF-5001"}
	next.Version, next.UpdatedAt = emp.Version+1, now
	if err := s.repo.PutEntity(next, EntityChange{ID: newID("ech_"), OrgID: org.ID, EntityID: emp.ID, Version: next.Version, Action: "updated",
		Changes: diffEntity(emp, next), Note: "Synthetic demo seed", ActorID: admin.ID, ActorName: admin.Name, At: now}, emp.Version); err != nil {
		return err
	}
	sites := []workforce.Location{
		{Name: "Chakan client site", Address: "Synthetic address: Plot 9, Demo MIDC, Chakan", State: "Maharashtra", City: "Pune", Zone: "West", PIN: "410501",
			EstablishmentTypes: []string{"contractor_site"}, Headcount: 9, ManagerName: "Demo Site Supervisor (synthetic)",
			Registrations: map[string]string{"pf_code": "SYN-MH-PF-5001", "esi_code": "SYN-MH-ESI-5001"}},
		{Name: "Guindy client site", Address: "Synthetic address: 3 Demo Industrial Estate, Guindy", State: "Tamil Nadu", City: "Chennai", Zone: "South", PIN: "600032",
			EstablishmentTypes: []string{"contractor_site"}, Headcount: 7, ManagerName: "Demo Site Lead (synthetic)",
			Registrations: map[string]string{"pf_code": "SYN-MH-PF-5001"}},
	}
	ids := map[string]string{}
	for i := range sites {
		sites[i].ID, sites[i].OrgID, sites[i].EntityID = newID("loc_"), org.ID, next.ID
		if err := s.repo.PutLocation(sites[i]); err != nil {
			return err
		}
		if err := s.seedLocProfile(sites[i], fmt.Sprintf("SFS-S%d", i+1)); err != nil {
			return err
		}
		ids[sites[i].Name] = sites[i].ID
	}
	ds := orgSeedRemappedDataset(org.ID, contractorDemoOrgName+" — synthetic payroll (demo pattern)",
		map[string]string{"Pune plant": ids["Chakan client site"], "Chennai contractor site": ids["Guindy client site"]}, now)
	if err := s.repo.PutDataset(ds); err != nil {
		return err
	}
	contracts := []Contract{
		{PrincipalEmployerName: "Synthetic Auto Components Ltd", PrincipalEmployerAddress: "Synthetic address: Plot 9, Demo MIDC, Chakan, Pune 410501",
			LocationID: ids["Chakan client site"], WorkOrder: "WO/SYN/2026/014", NatureOfWork: "Housekeeping and canteen services",
			StartDate: "2026-04-01", EndDate: "2027-03-31", Licences: map[string]string{"clra_licence": "SYN-MH-CLRA-1101", "pe_registration": "SYN-MH-CLRA-RC-77"}, HeadcountCap: 6},
		{PrincipalEmployerName: "Synthetic Pharma Industries Ltd", PrincipalEmployerAddress: "Synthetic address: 3 Demo Industrial Estate, Guindy, Chennai 600032",
			LocationID: ids["Guindy client site"], WorkOrder: "WO/SYN/2026/027", NatureOfWork: "Security and material handling",
			StartDate: "2026-01-01", EndDate: "2026-12-31", Licences: map[string]string{"clra_licence": "SYN-TN-CLRA-2202"}, HeadcountCap: 5},
	}
	for i, c := range contracts {
		c.ID, c.OrgID, c.EmployerEntityID, c.Version, c.CreatedAt, c.UpdatedAt = newID("ctr_"), org.ID, next.ID, 1, now.Add(demoOffset(i)), now
		site := contractSyncSite(sites[i], c, next)
		if err := s.repo.PutContract(c, &site, 0); err != nil {
			return err
		}
		// assign the first workers at the site for Aug-Sep 2026
		var add []Assignment
		n := c.HeadcountCap - 1
		for _, e := range ds.Employees {
			if e.LocationID != c.LocationID || len(add) >= n {
				continue
			}
			add = append(add, Assignment{ID: newID("asg_"), OrgID: org.ID, ContractID: c.ID, LocationID: c.LocationID, EmployeeCode: e.Code,
				EmployeeName: e.Name, PeriodFrom: "2026-08", PeriodTo: "2026-09", CreatedBy: admin.ID, CreatedAt: now})
		}
		if err := s.repo.AddAssignments(org.ID, add, func([]Assignment) error { return nil }); err != nil {
			return err
		}
	}
	return nil
}

// seedLocProfile gives a seeded location its code and onboarding profile.
func (s *Server) seedLocProfile(l workforce.Location, code string) error {
	p := LocationProfile{OrgID: l.OrgID, LocationID: l.ID, Code: code, District: l.City, ScenarioTags: []string{},
		Jurisdiction: Jurisdiction{Status: "unmapped"}, UpdatedAt: s.now()}
	switch {
	case contains(l.EstablishmentTypes, "factory"):
		p.ActivityType, p.Establishment = "factory", "factory"
	case contains(l.EstablishmentTypes, "contractor_site"):
		p.ActivityType, p.Establishment, p.ScenarioTags = "project", "other", []string{"contractor"}
	case strings.Contains(strings.ToLower(l.Name), "warehouse"):
		p.ActivityType, p.Establishment = "warehouse", "se"
	case strings.Contains(strings.ToLower(l.Name), "store"):
		p.ActivityType, p.Establishment = "store", "se"
	default:
		p.ActivityType, p.Establishment = "office", "se"
	}
	return s.repo.PutLocationProfile(p)
}

// seedDoc stores one onboarding document for a seeded entity.
func (s *Server) seedDoc(e Entity, kind string, v any, actor User) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	now := s.now()
	return s.repo.PutEntityDoc(EntityDoc{OrgID: e.OrgID, EntityID: e.ID, Kind: kind, Data: data, Version: 1, UpdatedAt: now, UpdatedBy: actor.Name},
		EntityChange{ID: newID("ech_"), OrgID: e.OrgID, EntityID: e.ID, Version: e.Version, Action: kind + "_updated",
			Changes: onboardingDiffDocs(kind, nil, data), Note: "Synthetic demo seed", ActorID: actor.ID, ActorName: actor.Name, At: now}, 0)
}

func orgSeedIntP(v int) *int           { return &v }
func orgSeedFloatP(v float64) *float64 { return &v }
