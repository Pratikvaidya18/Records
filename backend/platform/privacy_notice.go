package platform

import (
	"net/http"
	"strings"
)

// PrivacyNoticeVersion names the privacy notice shown on sign-up and on the
// dataset upload screen (frontend/src/v2/privacyNotice.js). Change both
// together when the wording changes; a request that names another version is
// refused so the stored consent always points at the text the person saw.
const PrivacyNoticeVersion = "records-privacy-notice-2026-12-v1"

const (
	consentPurposeAccount = "account"              // sign-up: the user's own account data
	consentPurposeUpload  = "employee_data_upload" // dataset upload: employee data supplied by the employer
)

// requirePrivacyConsent refuses a request without the consent checkbox or
// with a notice version other than the current one.
func requirePrivacyConsent(accepted bool, version string) *apiError {
	if !accepted {
		return errf(http.StatusBadRequest, "consent_required", "read the privacy notice and tick the box to continue")
	}
	if strings.TrimSpace(version) != PrivacyNoticeVersion {
		return errf(http.StatusBadRequest, "notice_outdated", "the privacy notice has changed; reload the page, read it and tick the box again")
	}
	return nil
}

// recordConsent stores one consent on the user's own record, once per
// purpose and notice version.
func (s *Server) recordConsent(userID, purpose, version string) error {
	u, err := s.repo.UserByID(userID)
	if err != nil {
		return err
	}
	for _, c := range u.Consents {
		if c.Purpose == purpose && c.NoticeVersion == version && c.WithdrawnAt == nil {
			return nil
		}
	}
	u.Consents = append(u.Consents, UserConsent{Purpose: purpose, Law: "dpdp", GrantedAt: s.now(), NoticeVersion: version})
	return s.repo.PutUser(u)
}
