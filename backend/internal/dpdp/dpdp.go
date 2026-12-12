// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package dpdp holds the pure Digital Personal Data Protection Act 2023
// controls of the Records platform: the organisation retention/erasure
// policy model and its bounds, one-way subject references, erasure
// pseudonyms and confirmation phrases, and employee-master anonymisation.
//
// It has no HTTP, storage or authorisation code (backend/platform keeps the
// routes, the capability checks and the audit log) and must never import
// backend/platform. It is the first extracted piece of the "tenant"
// bounded module's privacy controls (docs/architecture/layer2-modular-plan.md).
package dpdp

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	MinRetentionDays     = 1095 // three years: the statutory register floor
	MaxRetentionDays     = 3650
	DefaultRetentionDays = 1825
	ErasureAnonymize     = "anonymize"
	// MaxEmployeeCodeLen bounds an employee code named in a subject request.
	MaxEmployeeCodeLen = 64
)

// Policy is one organisation's declared DPDP policy.
type Policy struct {
	OrgID                 string     `json:"org_id"`
	PayrollRetentionDays  int        `json:"payroll_retention_days"`
	RegisterRetentionDays int        `json:"register_retention_days"`
	ErasureMode           string     `json:"erasure_mode"`
	DPOEmail              string     `json:"dpo_email"`
	UpdatedBy             string     `json:"updated_by,omitempty"`
	UpdatedAt             *time.Time `json:"updated_at,omitempty"`
}

// DefaultPolicy is the policy of an organisation that has not set one.
func DefaultPolicy(orgID string) Policy {
	return Policy{OrgID: orgID, PayrollRetentionDays: DefaultRetentionDays, RegisterRetentionDays: DefaultRetentionDays, ErasureMode: ErasureAnonymize}
}

// RetentionDaysProblem returns the field message for a retention period
// outside [MinRetentionDays, MaxRetentionDays], or "" when it is allowed.
func RetentionDaysProblem(days int) string {
	if days < MinRetentionDays || days > MaxRetentionDays {
		return "Must be between " + strconv.Itoa(MinRetentionDays) + " and " + strconv.Itoa(MaxRetentionDays) + " days (statutory registers are kept at least three years)."
	}
	return ""
}

// ValidErasureMode reports whether mode (case and space insensitive) is a
// supported erasure mode.
func ValidErasureMode(mode string) bool {
	return strings.ToLower(strings.TrimSpace(mode)) == ErasureAnonymize
}

// SubjectRef is a one-way reference to a person for the audit log.
func SubjectRef(orgID, code string) string {
	h := sha256.Sum256([]byte("records-dpdp-subject:" + orgID + "|" + code))
	return "dsr_" + hex.EncodeToString(h[:6])
}

// Pseudonym is the employee code an erased person is given, derived from
// the subject reference so the same person always maps to the same value.
func Pseudonym(subjectRef string) string {
	return "ERASED-" + strings.TrimPrefix(subjectRef, "dsr_")
}

// ErasureConfirmation is the phrase a caller must type to erase code.
func ErasureConfirmation(code string) string { return "ERASE " + code }

// CleanEmployeeCode trims an employee code and reports whether it is
// acceptable in a subject request (non-empty, at most MaxEmployeeCodeLen
// bytes, no control whitespace).
func CleanEmployeeCode(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > MaxEmployeeCodeLen || strings.ContainsAny(v, "\r\n\t") {
		return "", false
	}
	return v, true
}

// DatasetHolds reports whether the dataset has the employee in its master
// or in any wage row.
func DatasetHolds(d workforce.Dataset, code string) bool {
	for _, e := range d.Employees {
		if e.Code == code {
			return true
		}
	}
	for _, m := range d.Months {
		if m.EmployeeCode == code {
			return true
		}
	}
	return false
}

// EmployeeKeep are the master fields erasure keeps: none identifies the
// person; the registers need them to classify the wage rows.
var EmployeeKeep = map[string]bool{"Gender": true, "DOJ": true, "DOL": true, "Designation": true, "Department": true,
	"SkillCategory": true, "Nature": true, "EngagedVia": true, "Contractor": true, "LocationID": true, "WeeklyOffDay": true,
	"NatureOfWork": true, "PayScale": true, "PensionScheme": true, "FnFStatus": true, "GratuityFormsFiled": true,
	"GratuityFormsFiledDate": true, "Nationality": true, "EducationLevel": true}

// AnonymizeEmployee blanks every personal field of the master (every string
// field not in EmployeeKeep, so a field added later is erased by default).
func AnonymizeEmployee(e workforce.Employee, pseudo string) workforce.Employee {
	v := reflect.ValueOf(&e).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := v.Field(i)
		if f.Kind() == reflect.String && f.CanSet() && !EmployeeKeep[t.Field(i).Name] {
			f.SetString("")
		}
	}
	e.Code, e.Name = pseudo, "Erased employee "+pseudo
	return e
}
