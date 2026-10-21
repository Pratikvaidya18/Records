// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Statutory contribution files for contractor compliance (workstream Y).
// The owner's rule is that PF and ESI amounts come from the statutory files
// themselves, never from typed figures. The parsers and the per-worker
// reconciliation live in package statfiles, shared with the reconciliation
// service; this file adapts them to the contractor compliance documents.

import (
	"errors"
	"fmt"
	"math/big"

	"interim-registers/statfiles"
	"interim-registers/workforce"
)

const (
	ccFormatECR    = statfiles.FormatECR
	ccFormatESIC   = statfiles.FormatESIC
	ccStatMaxBytes = statfiles.MaxBytes
)

// CCStatMember is one member line of a statutory file. Amounts in paise.
type CCStatMember = statfiles.Member

// CCStatFile is a parsed statutory file kept on its document.
type CCStatFile = statfiles.File

func ccMaskID(id string) string { return statfiles.MaskID(id) }

// ccParseECR parses an EPFO ECR 2.0 text file.
func ccParseECR(name string, b []byte) (*CCStatFile, []string) {
	f, errs := statfiles.ParseECR(name, b)
	if f != nil {
		f.FileName = sanitizeName(name)
	}
	return f, errs
}

// ccParseESIC parses the ESIC monthly contribution file (XLSX or CSV) with
// the platform's upload checks for workbooks.
func ccParseESIC(name string, b []byte, eeRate, erRate *big.Rat, ratesAt string, lim ...xlsxLimitSet) (*CCStatFile, []string) {
	f, errs := statfiles.ParseESIC(name, b, eeRate, erRate, ratesAt, ccXLSXRows(name, lim...))
	if f != nil {
		f.FileName = sanitizeName(name)
	}
	return f, errs
}

func ccXLSXRows(name string, lim ...xlsxLimitSet) statfiles.XLSXRows {
	return func(b []byte) ([][]string, error) {
		if _, err := hDetectKind(name, b); err != nil {
			return nil, fmt.Errorf("%w: %s", statfiles.ErrRejectedUpload, err.Error())
		}
		book, err := readXLSX(b, lim...)
		if err != nil || len(book.Order) == 0 {
			return nil, errors.New("unreadable")
		}
		var rows [][]string
		for _, r := range book.Sheets[book.Order[0]] {
			var vs []string
			for _, c := range r {
				vs = append(vs, c.V)
			}
			rows = append(rows, vs)
		}
		return rows, nil
	}
}

func ccCeilRupeeShare(wagesPaise int64, ratePct *big.Rat) int64 {
	return statfiles.CeilRupeeShare(wagesPaise, ratePct)
}

// ccESIRates reads the ESI contribution rates in force on date from the
// governed parameters; ok is false when the engine does not list them.
func (s *Server) ccESIRates(date string) (ee, er *big.Rat, ok bool) {
	pl, has := s.comp.(ParamLister)
	if !has {
		return nil, nil, false
	}
	for _, p := range pl.Parameters(date) {
		r, valid := new(big.Rat).SetString(p.Value)
		if !valid {
			continue
		}
		switch p.Key {
		case "esi.employee_rate":
			ee = r
		case "esi.employer_rate":
			er = r
		}
	}
	return ee, er, ee != nil && er != nil
}

// ccReconcileStat compares a parsed file with the wage records of the
// contract's workers, per worker. It returns the problems found.
func ccReconcileStat(f *CCStatFile, label string, emps map[string]workforce.Employee, recs map[string]workforce.MonthRecord, tol int64) []string {
	return statfiles.Reconcile(f, label, emps, recs, tol)
}
