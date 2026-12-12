package platform

import (
	"net/http"
	"net/mail"
	"strings"
	"time"
)

const defaultApproverEmail = "pratik@karmamgmt.com"

type collectionAccount struct {
	BeneficiaryName string    `json:"beneficiary_name"`
	BankName        string    `json:"bank_name"`
	AccountNo       string    `json:"account_no"`
	IFSC            string    `json:"ifsc"`
	Branch          string    `json:"branch,omitempty"`
	ApproverEmail   string    `json:"approver_email"`
	UpdatedBy       string    `json:"updated_by"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type remittance struct {
	ID        string     `json:"id"`
	OrgID     string     `json:"org_id"`
	InvoiceID string     `json:"invoice_id"`
	Method    string     `json:"method"`
	Reference string     `json:"reference"`
	Amount    string     `json:"amount"`
	Status    string     `json:"status"`
	Approver  string     `json:"approver_email"`
	AdvisedAt time.Time  `json:"advised_at"`
	DecidedBy string     `json:"decided_by,omitempty"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
}

type mailOutboxItem struct {
	ID        string    `json:"id"`
	To        string    `json:"to"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func validIFSC(s string) bool {
	if len(s) != 11 {
		return false
	}
	for i, c := range s {
		switch {
		case i < 4 && (c < 'A' || c > 'Z'):
			return false
		case i == 4 && c != '0':
			return false
		case i > 4 && !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')):
			return false
		}
	}
	return true
}

func validAccountNo(s string) bool {
	if len(s) < 9 || len(s) > 18 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (s *Server) collectionAccount() (collectionAccount, bool) {
	var a collectionAccount
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) {
		if st.Collection != nil {
			a, ok = *st.Collection, true
		}
	})
	return a, ok
}

// GET /billing/payments/collection-account — the details a customer pays into.
func (s *Server) handleGetCollectionAccount(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	a, ok := s.collectionAccount()
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false})
		return nil
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": true, "account": a})
	return nil
}

// PUT /admin/billing/collection-account — platform administrators only.
func (s *Server) handlePutCollectionAccount(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var in collectionAccount
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	f := map[string]string{}
	name, ok := cleanText(in.BeneficiaryName, 120)
	if !ok {
		f["beneficiary_name"] = "The account name, up to 120 characters."
	}
	bank, ok := cleanText(in.BankName, 120)
	if !ok {
		f["bank_name"] = "The bank name, up to 120 characters."
	}
	in.IFSC = strings.ToUpper(strings.TrimSpace(in.IFSC))
	if !validIFSC(in.IFSC) {
		f["ifsc"] = "An 11-character IFSC, such as HDFC0001234."
	}
	in.AccountNo = strings.TrimSpace(in.AccountNo)
	if !validAccountNo(in.AccountNo) {
		f["account_no"] = "The account number, 9 to 18 digits."
	}
	email := strings.TrimSpace(in.ApproverEmail)
	if email == "" {
		email = defaultApproverEmail
	}
	if _, err := mail.ParseAddress(email); err != nil || strings.ContainsAny(email, "\r\n") {
		f["approver_email"] = "A single approver email address."
	}
	if len(f) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": f}}
	}
	branch, _ := cleanText(in.Branch, 120)
	now := s.now()
	saved := collectionAccount{BeneficiaryName: name, BankName: bank, AccountNo: in.AccountNo, IFSC: in.IFSC, Branch: branch, ApproverEmail: email, UpdatedBy: a.User.Email, UpdatedAt: now}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		st.Collection = &saved
		return nil
	}); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "billing.collection_account_updated", "karma", "collection account updated by "+a.User.Email)
	writeJSON(w, http.StatusOK, map[string]any{"account": saved})
	return nil
}

// POST /billing/payments/remittance — tell Karma a cheque or RTGS is on the way.
// Nothing is credited. The approver is emailed.
func (s *Server) handleAdviseRemittance(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	acct, ok := s.collectionAccount()
	if !ok {
		return errf(http.StatusUnprocessableEntity, "collection_account_not_configured", "Karma's bank account is not configured yet. Ask a system administrator.")
	}
	var in struct {
		InvoiceID string `json:"invoice_id"`
		Method    string `json:"method"`
		Reference string `json:"reference"`
		Amount    string `json:"amount"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Method = strings.ToLower(strings.TrimSpace(in.Method))
	f := map[string]string{}
	if in.Method != "cheque" && in.Method != "rtgs" && in.Method != "neft" {
		f["method"] = "cheque, rtgs or neft."
	}
	ref, rok := cleanText(in.Reference, 40)
	if !rok || len(ref) < 4 {
		f["reference"] = "The cheque number or UTR, 4 to 40 characters."
	}
	if len(f) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": f}}
	}
	var inv *CreditInvoice
	_ = s.repo.AdminRead(func(st *adminState) {
		inv = creditFindInvoice(&st.Credits, a.Org.ID, in.InvoiceID)
	})
	if inv == nil {
		return errNotFoundAPI
	}
	if inv.Status != "unpaid" {
		return errf(http.StatusConflict, "not_unpaid", "invoice %s is %s", inv.Number, inv.Status)
	}
	if in.Amount != inv.Total {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "amount_mismatch", Msg: "the amount must equal the invoice total",
			Extra: map[string]any{"fields": map[string]string{"amount": "Expected " + inv.Total}}}
	}
	now := s.now()
	rm := remittance{ID: newID("rmt_"), OrgID: a.Org.ID, InvoiceID: inv.ID, Method: in.Method, Reference: ref, Amount: inv.Total, Status: "advised", Approver: acct.ApproverEmail, AdvisedAt: now}
	mailItem := mailOutboxItem{ID: newID("mail_"), To: acct.ApproverEmail, Subject: "Payment advice " + inv.Number, Status: "queued", CreatedAt: now,
		Body: a.Org.Name + " advised a " + in.Method + " of ₹" + inv.Total + " for invoice " + inv.Number + ". Reference " + ref + ". Nothing is credited until you approve it."}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		st.Remittances[rm.ID] = rm
		st.MailOutbox = append(st.MailOutbox, mailItem)
		return nil
	}); err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "payment.remittance_advised", rm.ID, in.Method+" "+ref+" for "+inv.Number)
	writeJSON(w, http.StatusCreated, map[string]any{"remittance": rm, "approver_email": acct.ApproverEmail, "email_status": "queued"})
	return nil
}

// POST /admin/billing/remittances/{id}/decide {decision: approve|reject}
func (s *Server) handleDecideRemittance(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var in struct {
		Decision string `json:"decision"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Decision != "approve" && in.Decision != "reject" {
		return errf(http.StatusUnprocessableEntity, "invalid_decision", "decision must be approve or reject")
	}
	now := s.now()
	var planID string
	_ = s.repo.AdminRead(func(st *adminState) {
		if x, ok := st.Remittances[p["id"]]; ok {
			if found := creditFindInvoice(&st.Credits, x.OrgID, x.InvoiceID); found != nil {
				planID = found.PlanID
			}
		}
	})
	plan := s.creditPlanByID(planID)
	var rm remittance
	var inv CreditInvoice
	var aerr *apiError
	err := s.repo.AdminMutate(func(st *adminState) error {
		x, ok := st.Remittances[p["id"]]
		if !ok {
			aerr = errNotFoundAPI
			return errNoChange
		}
		if x.Status != "advised" {
			aerr = errf(http.StatusConflict, "already_decided", "this advice is already %s", x.Status)
			return errNoChange
		}
		x.DecidedBy = a.User.Email
		x.DecidedAt = &now
		if in.Decision == "reject" {
			x.Status = "rejected"
			st.Remittances[x.ID] = x
			rm = x
			return nil
		}
		found := creditFindInvoice(&st.Credits, x.OrgID, x.InvoiceID)
		if found == nil || found.Status != "unpaid" || found.Total != x.Amount {
			aerr = errf(http.StatusConflict, "not_unpaid", "the invoice is no longer waiting for this payment")
			return errNoChange
		}
		plan := plan
		_, receipt := creditNextNumber(&st.Credits, found.Seller, now)
		found.Status = "paid"
		found.Payment = Payment{ID: newID("pay_"), Method: x.Method, Status: "received", Amount: found.Total, At: now, ReceiptNo: receipt, ProviderRef: x.Reference}
		invs := st.Credits.Invoices[x.OrgID]
		for i := range invs {
			if invs[i].ID == found.ID {
				invs[i] = *found
			}
		}
		st.Credits.Invoices[x.OrgID] = invs
		creditApply(&st.Credits, x.OrgID, *found, plan, now, a.User.Email)
		x.Status = "approved"
		st.Remittances[x.ID] = x
		rm, inv = x, *found
		return nil
	})
	if aerr != nil {
		return aerr
	}
	if err != nil {
		return repoErr(err)
	}
	s.auditSystem(rm.OrgID, "payment.remittance_"+rm.Status, rm.ID, "decided by "+a.User.Email)
	if rm.Status == "approved" {
		s.notifyPaid(rm.OrgID, inv, rm.Method)
	}
	writeJSON(w, http.StatusOK, map[string]any{"remittance": rm})
	return nil
}
