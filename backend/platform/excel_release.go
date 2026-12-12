package platform

import (
	"net/http"
	"strconv"
	"strings"
)

// An Excel copy of a register is not part of the ordinary download.
// It is released only after a different person approves the request.

type excelRelease struct {
	ID          string `json:"id"`
	OrgID       string `json:"org_id"`
	BundleID    string `json:"bundle_id"`
	Item        int    `json:"item"`
	Status      string `json:"status"`
	RequestedBy string `json:"requested_by"`
	DecidedBy   string `json:"decided_by,omitempty"`
}

func excelKey(org, bundle string, item int) string {
	return org + "|" + bundle + "|" + strconv.Itoa(item)
}

func (s *Server) excelReleased(org, bundle string, item int) bool {
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) {
		if st.Excel == nil {
			return
		}
		r, found := st.Excel[excelKey(org, bundle, item)]
		ok = found && r.Status == "approved"
	})
	return ok
}

func (s *Server) registerExcelRoutes(rt *router) {
	rt.addCap("POST", "/excel-requests", "output.create", s.handleExcelRequest)
	rt.addCap("POST", "/excel-requests/{id}/decision", "organization.manage", s.handleExcelDecision)
}

func (s *Server) handleExcelRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req struct {
		BundleID string `json:"bundle_id"`
		Item     int    `json:"item"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	req.BundleID = strings.TrimSpace(req.BundleID)
	if req.BundleID == "" || req.Item < 1 {
		return errf(http.StatusUnprocessableEntity, "invalid_request", "Name the register bundle and the item number.")
	}
	if _, err := s.repo.Bundle(a.Org.ID, req.BundleID); err != nil {
		return repoErr(err)
	}
	row := excelRelease{ID: newID("xls_"), OrgID: a.Org.ID, BundleID: req.BundleID, Item: req.Item, Status: "requested", RequestedBy: a.User.ID}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		if st.Excel == nil {
			st.Excel = map[string]excelRelease{}
		}
		st.Excel[excelKey(row.OrgID, row.BundleID, row.Item)] = row
		return nil
	}); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": row.ID, "status": row.Status, "spreadsheet": "not released"})
	return nil
}

func (s *Server) handleExcelDecision(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	var req struct {
		Status string `json:"status"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status != "approved" && status != "refused" {
		return errf(http.StatusUnprocessableEntity, "invalid_status", "Status must be approved or refused.")
	}
	var out excelRelease
	var missing, same bool
	err := s.repo.AdminMutate(func(st *adminState) error {
		for k, row := range st.Excel {
			if row.ID != p["id"] || row.OrgID != a.Org.ID {
				continue
			}
			if row.RequestedBy == a.User.ID {
				same = true
				return nil
			}
			row.Status = status
			row.DecidedBy = a.User.ID
			st.Excel[k] = row
			out = row
			return nil
		}
		missing = true
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	if same {
		return errf(http.StatusUnprocessableEntity, "maker_checker", "The person who asked for the spreadsheet cannot approve it.")
	}
	if missing || out.ID == "" {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": out.ID, "status": out.Status})
	return nil
}
