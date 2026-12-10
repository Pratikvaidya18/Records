package platform

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"
)

func (c *client) uploadForTab(client, filename string, data []byte) resp {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("consent", "true")
	_ = mw.WriteField("notice_version", PrivacyNoticeVersion)
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/datasets/upload", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf, clientHeader: client})
}

// A site name that exists only under another client must not link the
// upload to that client's site (which answered 403 out_of_scope, shown as
// "not allowed to upload"); it is reported as a row error naming the cause.
func TestUploadNamingAnotherClientsSiteIsARowErrorNotForbidden(t *testing.T) {
	e, textiles, retail := consultantClients(t)
	adm := e.login(ConsultantDemoPersonas[0].Email, DemoPassword)
	orgMustStatus(t, adm.doTab(textiles, "POST", "/locations", map[string]any{"name": "Shared Name Office", "state": "Maharashtra", "city": "Mumbai",
		"establishment_types": []string{"commercial"}}), 201, "textiles site")
	csv := "employee_code,location_name,period,gross,total_deductions,net_paid\nQ1,Shared Name Office,2026-11,15000,0,15000\n"
	r := adm.uploadForTab(retail, "m.csv", []byte(csv))
	if r.Status != 422 || !strings.Contains(string(r.Body), "place of another client") {
		t.Fatalf("upload in retail naming a textiles site: %d %s", r.Status, r.Body)
	}
	if r := adm.uploadForTab(textiles, "m.csv", []byte(csv)); r.Status != 201 {
		t.Fatalf("upload in textiles: %d %s", r.Status, r.Body)
	}
}
