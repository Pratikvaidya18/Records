// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Named HRMS / payroll adapter shells: Keka, Darwinbox, greytHR, Zoho People,
// SAP SuccessFactors and Oracle HCM Cloud. Each is the REST JSON engine with
// a vendor preset: base address pattern, authentication, endpoints and a
// starting field map. Endpoints are marked
//
//	public_docs_unverified  taken from the vendor's public developer
//	                        documentation as Records understands it; not yet
//	                        exercised against a real tenant
//	needs_vendor_api_spec   not publicly documented (or not to the level a
//	                        pull needs); the adapter refuses to pull it until
//	                        the endpoint is supplied in resources_override
//
// Nothing here has been called against a vendor: every adapter is tested
// against local fakes only. Going live needs the client's API access and the
// vendor's specification (docs/project/CONNECTORS.md).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type vendorShell struct {
	id, name, vendor, docs string
	baseURL                string // default, with {tenant}
	auth                   restAuth
	resources              map[string]restResource
	fieldMap               map[string]map[string]string
	notes                  []string
}

func (v vendorShell) ID() string   { return v.id }
func (v vendorShell) Kind() string { return "hrms" }
func (v vendorShell) Info() ConnectorInfo {
	var eps []ConnEP
	for _, r := range connResources {
		res, ok := v.resources[r]
		if !ok {
			eps = append(eps, ConnEP{Resource: r, DocsStatus: "needs_vendor_api_spec", Note: "no endpoint known"})
			continue
		}
		eps = append(eps, ConnEP{Resource: r, Method: connOr(res.Method, "GET"), Path: res.Path, DocsStatus: res.DocsStatus})
	}
	return ConnectorInfo{ID: v.id, Kind: "hrms", Name: v.name, Vendor: v.vendor, Category: "vendor", Status: "shell",
		StatusLabel: "Adapter shell — tested against fakes; needs the client's API access", Docs: v.docs,
		Summary: "Pulls employees, attendance and payroll from " + v.vendor + " into the same intake as uploads.", Endpoints: eps, Notes: v.notes}
}
func (v vendorShell) Resources() []string { return connResources }
func (v vendorShell) DefaultFieldMap() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, r := range connResources {
		m := connIdentityMap(r)
		for src, tgt := range v.fieldMap[r] {
			m[src] = tgt
		}
		out[r] = m
	}
	return out
}

func (v vendorShell) Schema() []ConnField {
	f := []ConnField{
		{Key: "tenant", Label: "Tenant / company sub-domain", Kind: "text", Help: "Replaces {tenant} in the addresses."},
		{Key: "base_url", Label: "API base address", Kind: "text", Default: v.baseURL, Help: "From the vendor's API settings for this client."},
		{Key: "resources_override", Label: "Endpoint overrides (JSON)", Kind: "json",
			Help: "Per resource, the endpoint from the vendor's API specification; replaces the preset (same shape as the REST JSON connector)."},
	}
	switch v.auth.Kind {
	case "oauth2_cc":
		f = append(f, ConnField{Key: "client_id", Label: "Client id", Kind: "text", Required: true},
			ConnField{Key: "token_url", Label: "Token address", Kind: "text", Default: v.auth.TokenURL},
			ConnField{Key: "client_secret", Label: "Client secret", Kind: "secret_ref", Required: true})
		if v.id == "keka" {
			f = append(f, ConnField{Key: "api_key", Label: "API key", Kind: "secret_ref", Required: true})
		}
	case "basic":
		f = append(f, ConnField{Key: "username", Label: "API user", Kind: "text", Required: true},
			ConnField{Key: "password", Label: "API password", Kind: "secret_ref", Required: true})
	case "header", "bearer":
		f = append(f, ConnField{Key: "token", Label: "API key / token", Kind: "secret_ref", Required: true})
	}
	return f
}

func (v vendorShell) open(rc *connRun) (*restClient, map[string]restResource, error) {
	base := strings.ReplaceAll(rc.setting("base_url"), "{tenant}", rc.setting("tenant"))
	if strings.Contains(base, "{") {
		return nil, nil, errors.New("set the tenant or a complete base address")
	}
	auth := v.auth
	if auth.Extra != nil {
		ex := map[string]string{}
		for k, val := range auth.Extra {
			ex[k] = strings.ReplaceAll(val, "{tenant}", rc.setting("tenant"))
		}
		auth.Extra = ex
	}
	cl, err := newRestClient(rc, base, auth)
	if err != nil {
		return nil, nil, err
	}
	res := map[string]restResource{}
	for k, r := range v.resources {
		res[k] = r
	}
	if raw := rc.setting("resources_override"); raw != "" {
		var over map[string]restResource
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&over); err != nil {
			return nil, nil, fmt.Errorf("endpoint overrides: %w", err)
		}
		for k, r := range over {
			r.DocsStatus = "client_supplied"
			res[k] = r
		}
	}
	return cl, res, nil
}

func (v vendorShell) Test(ctx context.Context, rc *connRun) ConnTestResult {
	return restTest(ctx, rc, func() (*restClient, map[string]restResource, error) { return v.open(rc) })
}

func (v vendorShell) Pull(ctx context.Context, rc *connRun, resource, cursor string) (ConnPull, error) {
	cl, res, err := v.open(rc)
	if err != nil {
		return ConnPull{}, err
	}
	r, ok := res[resource]
	if !ok || r.DocsStatus == "needs_vendor_api_spec" {
		return ConnPull{}, fmt.Errorf("%s %s: needs the vendor's API specification; add the endpoint in the endpoint overrides", v.vendor, resource)
	}
	return cl.pull(ctx, r, cursor)
}

const (
	docsUnverified = "public_docs_unverified"
	docsNeedsSpec  = "needs_vendor_api_spec"
)

func vendorShells() []vendorShell {
	return []vendorShell{
		{id: "keka", name: "Keka HR", vendor: "Keka", docs: "https://developers.keka.com",
			baseURL: "https://{tenant}.keka.com/api/v1",
			auth:    restAuth{Kind: "oauth2_cc", TokenURL: "https://login.keka.com/connect/token", GrantType: "kekaapi", Scope: "kekaapi"},
			resources: map[string]restResource{
				"employees":  {Path: "/hris/employees", ItemsPath: "data", Paging: "page", PageParam: "pageNumber", SizeParam: "pageSize", PageSize: 100, TotalPath: "totalRecords", DocsStatus: docsUnverified},
				"attendance": {Path: "/time/attendance", ItemsPath: "data", Paging: "page", PageParam: "pageNumber", SizeParam: "pageSize", PageSize: 100, DocsStatus: docsUnverified},
				"payroll":    {Path: "/payroll/salaries", ItemsPath: "data", DocsStatus: docsNeedsSpec},
			},
			fieldMap: map[string]map[string]string{
				"employees":  {"employeeNumber": "employee_code", "displayName": "name", "dateOfBirth": "dob", "joiningDate": "doj", "exitDate": "dol", "jobTitle.title": "designation", "department.title": "department"},
				"attendance": {"employeeNumber": "employee_code"},
			},
			notes: []string{"OAuth2 client credentials with the kekaapi grant, client id, client secret and API key (public developer documentation).",
				"Payroll register data needs the vendor's specification for this client's Keka payroll module."}},
		{id: "darwinbox", name: "Darwinbox", vendor: "Darwinbox", docs: "Tenant-specific API documentation from Darwinbox",
			baseURL: "https://{tenant}.darwinbox.in",
			auth:    restAuth{Kind: "basic"},
			resources: map[string]restResource{
				"employees":  {Path: "/masterapi/employee", Method: "POST", ItemsPath: "employee_data", DocsStatus: docsNeedsSpec},
				"attendance": {Path: "/attendanceDataApi/daily", Method: "POST", ItemsPath: "attendance_data", DocsStatus: docsNeedsSpec},
				"payroll":    {Path: "", DocsStatus: docsNeedsSpec},
			},
			fieldMap: map[string]map[string]string{"employees": {"employee_id": "employee_code", "full_name": "name", "date_of_joining": "doj"}},
			notes:    []string{"Darwinbox issues API documentation, an API key and dataset keys per tenant; endpoints here are placeholders until that specification is supplied."}},
		{id: "greythr", name: "greytHR", vendor: "Greytip (greytHR)", docs: "https://api.greythr.com",
			baseURL: "https://api.greythr.com",
			auth:    restAuth{Kind: "oauth2_cc", TokenURL: "https://{tenant}.greythr.com/uas/v1/oauth2/client-token", Extra: map[string]string{"x-greythr-domain": "{tenant}.greythr.com"}},
			resources: map[string]restResource{
				"employees":  {Path: "/employee/v2/employees", ItemsPath: "data", Paging: "page", PageParam: "page", SizeParam: "size", PageSize: 100, DocsStatus: docsUnverified},
				"attendance": {Path: "/attendance/v2/employee/swipes", ItemsPath: "data", DocsStatus: docsNeedsSpec},
				"payroll":    {Path: "/payroll/v2/salary-statement", ItemsPath: "data", DocsStatus: docsNeedsSpec},
			},
			fieldMap: map[string]map[string]string{"employees": {"employeeNo": "employee_code", "name": "name", "dateOfJoin": "doj", "leavingDate": "dol", "gender": "gender"}},
			notes:    []string{"Access token from the tenant's client-token endpoint; requests carry the x-greythr-domain header (public API documentation)."}},
		{id: "zoho_people", name: "Zoho People", vendor: "Zoho", docs: "https://www.zoho.com/people/api/overview.html",
			baseURL: "https://people.zoho.in/people/api",
			auth:    restAuth{Kind: "bearer"},
			resources: map[string]restResource{
				"employees":  {Path: "/forms/employee/getRecords", ItemsPath: "response.result", Paging: "offset", PageParam: "sIndex", SizeParam: "limit", PageSize: 200, FirstPage: 1, DocsStatus: docsUnverified},
				"attendance": {Path: "/attendance/getUserReport", ItemsPath: "result", DocsStatus: docsUnverified},
				"payroll":    {Path: "", DocsStatus: docsNeedsSpec},
			},
			fieldMap: map[string]map[string]string{"employees": {"EmployeeID": "employee_code", "FirstName": "name", "Date_of_birth": "dob", "Dateofjoining": "doj", "Designation": "designation", "Department": "department"}},
			notes: []string{"Zoho OAuth access tokens are obtained with a refresh token outside Records; give the current access token by reference.",
				"Payroll lives in Zoho Payroll, a separate product: needs its API specification."}},
		{id: "successfactors", name: "SAP SuccessFactors", vendor: "SAP", docs: "https://api.sap.com/package/SuccessFactorsFoundation",
			baseURL: "https://{tenant}/odata/v2",
			auth:    restAuth{Kind: "basic"},
			resources: map[string]restResource{
				"employees":  {Path: "/EmpEmployment", ItemsPath: "d.results", Paging: "next_link", NextLinkPath: "d.__next", SizeParam: "$top", PageSize: 500, Query: map[string]string{"$format": "json", "$expand": "personNav"}, DocsStatus: docsUnverified},
				"attendance": {Path: "/EmployeeTime", ItemsPath: "d.results", Paging: "next_link", NextLinkPath: "d.__next", SizeParam: "$top", PageSize: 500, Query: map[string]string{"$format": "json"}, DocsStatus: docsUnverified},
				"payroll":    {Path: "", DocsStatus: docsNeedsSpec},
			},
			fieldMap: map[string]map[string]string{"employees": {"userId": "employee_code", "personNav.displayName": "name", "startDate": "doj", "endDate": "dol"}},
			notes: []string{"OData v2 on the tenant's API server ({tenant} is the API host); production should use OAuth2 SAML bearer, which needs the client's SAML setup.",
				"Payroll results live in Employee Central Payroll: needs its specification."}},
		{id: "oracle_hcm", name: "Oracle HCM Cloud", vendor: "Oracle", docs: "https://docs.oracle.com/en/cloud/saas/human-resources/",
			baseURL: "https://{tenant}/hcmRestApi/resources/11.13.18.05",
			auth:    restAuth{Kind: "basic"},
			resources: map[string]restResource{
				"employees":  {Path: "/workers", ItemsPath: "items", Paging: "offset", PageParam: "offset", SizeParam: "limit", PageSize: 200, DocsStatus: docsUnverified},
				"attendance": {Path: "", DocsStatus: docsNeedsSpec},
				"payroll":    {Path: "", DocsStatus: docsNeedsSpec},
			},
			fieldMap: map[string]map[string]string{"employees": {"PersonNumber": "employee_code", "DisplayName": "name", "DateOfBirth": "dob"}},
			notes:    []string{"REST resources on the tenant's HCM host ({tenant}); time and payroll resources depend on the client's modules and need the specification."}},
	}
}

func init() {
	for _, v := range vendorShells() {
		registerConnector(v)
	}
}
