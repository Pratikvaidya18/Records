package platform

import "testing"

// A mapping upload, like the dataset upload, needs the privacy-notice
// checkbox for the current notice version; the consent is recorded on the
// uploader (staging df35729: the mapping route asked for none).
func TestMappingUploadNeedsPrivacyConsent(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("mapconsent@example.com")
	a.sample()
	csv := "Emp No,Employee Name,Branch,Salary Month,Gross Salary,Total Deductions,Net Pay\nCF001,Meera Iyer,Bengaluru HQ office,2026-09,28000.00,2400.00,25600.00\n"
	for _, c := range []struct {
		fields map[string]string
		code   string
	}{
		{map[string]string{"consent": "false"}, "consent_required"},
		{map[string]string{"consent": "true", "notice_version": "old"}, "notice_outdated"},
	} {
		r := a.mapUpload("client.csv", []byte(csv), c.fields)
		if r.Status != 400 || r.json(t)["code"] != c.code {
			t.Fatalf("%v: %d %s", c.fields, r.Status, r.Body)
		}
	}
	if r := a.mapUpload("client.csv", []byte(csv), nil); r.Status != 201 {
		t.Fatalf("with consent: %d %s", r.Status, r.Body)
	}
	u, err := e.srv.repo.UserByEmail("mapconsent@example.com")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range u.Consents {
		if c.Purpose == consentPurposeUpload && c.NoticeVersion == PrivacyNoticeVersion {
			found = true
		}
	}
	if !found {
		t.Fatalf("consent not recorded: %+v", u.Consents)
	}
}
