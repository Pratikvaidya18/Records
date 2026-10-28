// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"errors"
	"net/http"
	"strings"
)

// Payroll handoffs. Each product can later supply a file or an API pull.
// None is connected. A connected flag must not be set until that product's
// export has been mapped onto the wages calculate fields and tried with
// synthetic rows. Records does not store that product's credentials here.

// PayrollSource is one HRMS or payroll product Records may later read from.
type PayrollSource struct {
	ID     string
	Name   string
	Status string
}

const payrollNotConnected = "not_connected"

// payrollHandoffFields is what every source must be able to supply before
// a row can be sent to POST /restructure/calculate. Amounts are annual rupees.
var payrollHandoffFields = []string{
	"employee_code",
	"gross_annual_rupees or basic_annual_rupees",
	"ctc_annual_rupees",
	"net_annual_rupees",
	"pincode",
	"state_code",
	"skill_category",
	"scheduled_employment",
	"effective_date",
}

// PayrollHandoffs is the source list. Status is not_connected for every row.
func PayrollHandoffs() []PayrollSource {
	return []PayrollSource{
		{ID: "keka", Name: "Keka", Status: payrollNotConnected},
		{ID: "greythr", Name: "greytHR", Status: payrollNotConnected},
		{ID: "opportune", Name: "Opportune", Status: payrollNotConnected},
		{ID: "osource", Name: "Osource", Status: payrollNotConnected},
		{ID: "darwinbox", Name: "Darwinbox", Status: payrollNotConnected},
		{ID: "razorpay_payroll", Name: "Razorpay Payroll", Status: payrollNotConnected},
		{ID: "hrone", Name: "HROne", Status: payrollNotConnected},
		{ID: "zoho_payroll", Name: "Zoho Payroll", Status: payrollNotConnected},
		{ID: "sumhr", Name: "SumHR", Status: payrollNotConnected},
		{ID: "factohr", Name: "factoHR", Status: payrollNotConnected},
		{ID: "pocket_hrms", Name: "Pocket HRMS", Status: payrollNotConnected},
		{ID: "peoplestrong", Name: "PeopleStrong", Status: payrollNotConnected},
		{ID: "sap_successfactors", Name: "SAP SuccessFactors", Status: payrollNotConnected},
		{ID: "workday", Name: "Workday", Status: payrollNotConnected},
		{ID: "adp", Name: "ADP", Status: payrollNotConnected},
	}
}

// payrollConnection is a vendor link. The secret itself is not a column.
// SecretRef names a secret held outside this record.
type payrollConnection struct {
	Vendor    string `json:"vendor"`
	Status    string `json:"status,omitempty"`
	SecretRef string `json:"secret_ref,omitempty"`
}

var errPayrollRawSecret = errors.New("payroll connection must not include a secret, token, or password")

// acceptPayrollConnection keeps vendor and secret_ref only.
// A body field named secret, token, or password is rejected and nothing is stored.
func acceptPayrollConnection(body map[string]any) (payrollConnection, error) {
	if len(body) == 0 {
		return payrollConnection{}, errors.New("payroll connection body is empty")
	}
	for k := range body {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "secret", "token", "password":
			return payrollConnection{}, errPayrollRawSecret
		}
	}
	vendor, _ := body["vendor"].(string)
	vendor = strings.TrimSpace(vendor)
	if vendor == "" {
		return payrollConnection{}, errors.New("vendor is required")
	}
	ref, _ := body["secret_ref"].(string)
	status, _ := body["status"].(string)
	status = strings.TrimSpace(status)
	if status == "" {
		status = payrollNotConnected
	}
	return payrollConnection{Vendor: vendor, Status: status, SecretRef: strings.TrimSpace(ref)}, nil
}

func (s *Server) registerPayrollRoutes(rt *router) {
	rt.addCap("GET", "/payroll/sources", "workspace.read", s.handlePayrollSources)
	rt.addCap("POST", "/payroll/connections", "organization.manage", s.handleSavePayrollConnection)
}

func (s *Server) handlePayrollSources(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var saved []payrollConnection
	_ = s.repo.AdminRead(func(st *adminState) {
		saved = append([]payrollConnection(nil), st.Payroll[a.Org.ID]...)
	})
	if saved == nil {
		saved = []payrollConnection{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sources": PayrollHandoffs(),
		"saved":   saved,
		"note":    "No payroll product is connected. A saved link stays draft and does not hold a password.",
	})
	return nil
}

func (s *Server) handleSavePayrollConnection(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var body map[string]any
	if e := decodeJSON(r, &body); e != nil {
		return e
	}
	conn, err := acceptPayrollConnection(body)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_connection", "%s", err.Error())
	}
	if strings.EqualFold(conn.Status, "active") {
		return errf(http.StatusUnprocessableEntity, "not_live", "This payroll link is not live. Records will not mark it active or store a password.")
	}
	if conn.Status != "disabled" {
		conn.Status = "draft"
	}
	if conn.SecretRef == "" {
		conn.SecretRef = "external:not-configured"
	}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		if st.Payroll == nil {
			st.Payroll = map[string][]payrollConnection{}
		}
		rows := st.Payroll[a.Org.ID]
		replaced := false
		for i := range rows {
			if strings.EqualFold(rows[i].Vendor, conn.Vendor) {
				rows[i] = conn
				replaced = true
			}
		}
		if !replaced {
			rows = append(rows, conn)
		}
		st.Payroll[a.Org.ID] = rows
		return nil
	}); err != nil {
		return repoErr(err)
	}
	if fs, ok := s.repo.(*FileStore); ok {
		fs.journalPayroll(r.Context(), a.Org.ID, conn)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"vendor": conn.Vendor, "status": conn.Status, "live": false})
	return nil
}
