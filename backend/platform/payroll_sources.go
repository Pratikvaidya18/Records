// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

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
