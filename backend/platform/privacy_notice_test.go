package platform

import (
	"bytes"
	"mime/multipart"
	"testing"
)

// Sign-up without the privacy-notice checkbox, or with a stale notice
// version, creates no account; with it, the consent is stored with the
// notice version and a timestamp.
func TestSignupRequiresPrivacyConsent(t *testing.T) {
	e := newEnv(t)
	base := func(email string) map[string]any {
		return map[string]any{"name": "Consent Test", "email": email, "password": "correct horse battery", "org_name": "Synthetic Consent Org", "org_kind": "company"}
	}
	for i, extra := range []map[string]any{
		{},
		{"consent": false, "notice_version": PrivacyNoticeVersion},
		{"consent": true},
		{"consent": true, "notice_version": "old-notice"},
	} {
		req := base("no-consent-" + string(rune('a'+i)) + "@example.test")
		for k, v := range extra {
			req[k] = v
		}
		if r := e.client().do("POST", "/auth/register", req); r.Status != 400 {
			t.Fatalf("%v: sign-up answered %d %s", extra, r.Status, r.Body)
		}
		if _, err := e.srv.repo.UserByEmail(req["email"].(string)); err == nil {
			t.Fatalf("%v: an account was created without consent", extra)
		}
	}
	req := base("with-consent@example.test")
	req["consent"], req["notice_version"] = true, PrivacyNoticeVersion
	if r := e.client().do("POST", "/auth/register", req); r.Status != 201 {
		t.Fatalf("sign-up with consent %d %s", r.Status, r.Body)
	}
	u, err := e.srv.repo.UserByEmail("with-consent@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Consents) != 1 || u.Consents[0].Purpose != consentPurposeAccount || u.Consents[0].NoticeVersion != PrivacyNoticeVersion || u.Consents[0].GrantedAt.IsZero() {
		t.Fatalf("consent not recorded: %+v", u.Consents)
	}
}

// A dataset upload without the checkbox is refused before the file is read;
// with it, the upload consent is recorded once per notice version.
func TestDatasetUploadRequiresPrivacyConsent(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("upload-consent@example.test")
	post := func(fields map[string]string) resp {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		fw, _ := mw.CreateFormFile("file", "monthly.csv")
		fw.Write([]byte("not,a,real,file\n"))
		mw.Close()
		return c.raw("POST", "/datasets/upload", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
	}
	for _, f := range []map[string]string{{}, {"consent": "false", "notice_version": PrivacyNoticeVersion}, {"consent": "true", "notice_version": "old"}} {
		r := post(f)
		if r.Status != 400 || !bytes.Contains(r.Body, []byte("consent_required")) && !bytes.Contains(r.Body, []byte("notice_outdated")) {
			t.Fatalf("%v: upload answered %d %s", f, r.Status, r.Body)
		}
	}
	countUpload := func() int {
		u, err := e.srv.repo.UserByEmail("upload-consent@example.test")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, k := range u.Consents {
			if k.Purpose == consentPurposeUpload && k.NoticeVersion == PrivacyNoticeVersion {
				n++
			}
		}
		return n
	}
	if countUpload() != 0 {
		t.Fatal("a refused upload recorded consent")
	}
	ok := map[string]string{"consent": "true", "notice_version": PrivacyNoticeVersion}
	if r := post(ok); r.Status == 400 && bytes.Contains(r.Body, []byte("consent")) {
		t.Fatalf("upload with consent refused for consent: %s", r.Body)
	}
	post(ok)
	if n := countUpload(); n != 1 {
		t.Fatalf("upload consent recorded %d times", n)
	}
}
