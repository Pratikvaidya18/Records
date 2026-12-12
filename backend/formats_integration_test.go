package main

import (
	"encoding/xml"
	"interim-registers/decimal"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFormatUpgradeBlocksCachedDerivationsKeepsArtifacts(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	b := outputFixture(t)
	b.Tables = fixture("100.00", "monthly").Tables
	b.Tables[0].FileName = "old.XLSX"
	b.Preview = &Preview{NumericPolicy: decimal.Version}
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "export.csv", 409},
		{"POST", "preview", 422},
		{"POST", "outputs", 422},
		{"GET", "outputs/1/download.pdf", 200},
		{"GET", "outputs/1/download.xlsx", 200},
		{"GET", "outputs/1/manifest", 200},
	} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(tc.method, "/api/batches/batch1/"+tc.path+"?client_id=demo", strings.NewReader(`{"acknowledge_warnings":true}`)))
		if w.Code != tc.want {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
		if tc.want == 422 && !strings.Contains(w.Body.String(), "SOURCE_FORMAT_METADATA_REQUIRED") {
			t.Fatalf("missing understandable reimport blocker: %s", w.Body.String())
		}
	}
}

func TestFormatXMLLeadingBOMOnly(t *testing.T) {
	doc := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"></worksheet>`
	for _, tc := range []struct {
		raw      string
		accepted bool
	}{
		{"\ufeff" + doc, true},
		{"\ufeff\ufeff" + doc, false},
		{doc + "\ufeff", false},
	} {
		var v struct{ XMLName xml.Name }
		err := decodeBoundedXML(strings.NewReader(tc.raw), &v)
		if (err == nil) != tc.accepted {
			t.Fatalf("accepted=%v, error=%v", tc.accepted, err)
		}
	}
}
