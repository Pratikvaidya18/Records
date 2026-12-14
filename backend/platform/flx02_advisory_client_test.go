package platform

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// useAdvisoryChromium points the HTML printer at a local Chromium when the
// engine is not configured, so the advisory PDF text can be read back.
func useAdvisoryChromium(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	chrome := os.Getenv("RECORDS_CHROMIUM_PATH")
	if chrome == "" {
		for _, c := range []string{"/home/box/.cache/puppeteer/chrome-headless-shell/linux-158.0.8127.88/chrome-headless-shell-linux64/chrome-headless-shell", "/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"} {
			if _, err := os.Stat(c); err == nil {
				chrome = c
				break
			}
		}
	}
	if chrome == "" {
		t.Skip("no Chromium for the advisory PDF")
	}
	if os.Getenv("RECORDS_CHROMIUM_SHA256") == "" || os.Getenv("RECORDS_CHROMIUM_PATH") == "" {
		f, err := os.Open(chrome)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		t.Setenv("RECORDS_CHROMIUM_SHA256", hex.EncodeToString(h.Sum(nil)))
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	t.Setenv("RECORDS_CHROMIUM_NO_SANDBOX", "acknowledged-controlled-html")
	// A desktop DISPLAY makes headless Chromium wait instead of printing.
	for _, k := range []string{"DISPLAY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"} {
		if v, ok := os.LookupEnv(k); ok {
			os.Unsetenv(k)
			k, v := k, v
			t.Cleanup(func() { os.Setenv(k, v) })
		}
	}
}

func pdfText(t *testing.T, pdf []byte) string {
	t.Helper()
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("not a PDF: %.80q", pdf)
	}
	path := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", "-layout", path, "-").Output()
	if err != nil {
		t.Fatalf("pdftotext: %v", err)
	}
	return string(out)
}

// FLX-02: the bundle advisory names the client / establishment on the cover
// and in the running header, lists the locations covered, and names the
// location of each finding. The consultant organisation stays "prepared by".
// The bundle README names the establishment and the locations too.
func TestFLX02AdvisoryNamesClientAndLocations(t *testing.T) {
	useAdvisoryChromium(t)
	e := newGovEnv(t)
	const client = "Flexability HR Solutions Pvt Ltd"
	c := e.client().registerKind("flx02-desk@example.com", "consultant")
	c.openDownloads()
	u, err := e.srv.repo.UserByEmail("flx02-desk@example.com")
	if err != nil {
		t.Fatal(err)
	}
	org := u.OrgID
	ent := orgMustStatus(t, c.do("POST", "/entities", map[string]any{"name": client, "code": "FLX"}), 201, "create client")["id"].(string)
	locs := []workforce.Location{
		{ID: "loc-flx02-blr-" + org, OrgID: org, EntityID: ent, Name: "Bangalore Site", State: "Karnataka", City: "Bengaluru", PIN: "560001", EstablishmentTypes: []string{"contractor_site"}, Address: "Site 1"},
		{ID: "loc-flx02-pun-" + org, OrgID: org, EntityID: ent, Name: "Pune Site", State: "Maharashtra", City: "Pune", PIN: "411001", EstablishmentTypes: []string{"contractor_site"}, Address: "Site 2"},
	}
	for _, l := range locs {
		if err := e.srv.repo.PutLocation(l); err != nil {
			t.Fatal(err)
		}
	}
	ds := "ds-flx02-" + org
	month := func(code, loc string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, LocationID: loc, Period: "2026-09", DaysWorked: "26", DaysPayable: "30",
			RateOfWages: "600.00", Gross: "15600.00", TotalDeduct: "0.00", NetPaid: "15600.00"}
	}
	if err := e.srv.repo.PutDataset(workforce.Dataset{ID: ds, OrgID: org, Name: "September", Origin: "upload", Periods: []string{"2026-09"},
		Employees: []workforce.Employee{
			{Code: "001", Name: "Asha Kulkarni", LocationID: locs[0].ID, DOJ: "2024-04-01", Gender: "F", Designation: "Fitter"},
			{Code: "002", Name: "Bilal Shaikh", LocationID: locs[1].ID, DOJ: "2023-01-10", Gender: "M", Designation: "Welder"},
		},
		Months: []workforce.MonthRecord{month("001", locs[0].ID), month("002", locs[1].ID)},
	}); err != nil {
		t.Fatal(err)
	}
	orgMustStatus(t, c.do("PUT", "/me/context", map[string]any{"entity_id": ent}), 200, "choose client")
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09"})
	if r.Status != http.StatusAccepted {
		t.Fatalf("bundle %d %.300s", r.Status, r.Body)
	}
	id0 := r.json(t)["id"].(string)
	var b map[string]any
	for deadline := time.Now().Add(5 * time.Minute); ; time.Sleep(200 * time.Millisecond) {
		b = c.do("GET", "/bundles/"+id0, nil).json(t)
		st, _ := b["status"].(string)
		if st == "done" || st == "partial" || st == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bundle %s did not finish", id0)
		}
	}
	id := b["id"].(string)

	adv := c.do("GET", "/bundles/"+id+"/advisory.pdf", nil)
	if adv.Status != http.StatusOK {
		t.Fatalf("advisory %d %.300s", adv.Status, adv.Body)
	}
	txt := pdfText(t, adv.Body)
	orgName := "Synthetic consultant flx02-desk@example.com"
	if n := strings.Count(txt, client); n < 3 {
		t.Errorf("client name %q appears %d times in the advisory; want it on the cover and in the running header\n%s", client, n, txt[:min(len(txt), 3000)])
	}
	if !strings.Contains(txt, "Establishment: "+client) {
		t.Errorf("cover does not name the establishment\n%s", txt[:min(len(txt), 3000)])
	}
	if !strings.Contains(txt, "Prepared by Karma Management Global Consulting Solutions") {
		t.Error("running header lost the prepared-by line")
	}
	if !strings.Contains(txt, "Locations covered (2)") {
		t.Errorf("advisory does not list the locations covered\n%s", txt[:min(len(txt), 3000)])
	}
	for _, l := range locs {
		if !strings.Contains(txt, l.Name) {
			t.Errorf("location %q not named in the advisory", l.Name)
		}
	}
	// The consultant org is not printed as if it were the client.
	for _, line := range strings.Split(txt, "\n") {
		if strings.Contains(line, orgName+" · wage period") {
			t.Errorf("meta line still names the consultant org as the client: %q", line)
		}
	}

	zb := c.do("GET", "/bundles/"+id+"/download.zip", nil).Body
	zr, err := zip.NewReader(bytes.NewReader(zb), int64(len(zb)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	readme := ""
	for _, f := range zr.File {
		if f.Name == "README.txt" {
			rc, _ := f.Open()
			raw, _ := io.ReadAll(rc)
			rc.Close()
			readme = string(raw)
		}
	}
	if !strings.Contains(readme, "Establishment: "+client) || !strings.Contains(readme, "Locations covered (2)") ||
		!strings.Contains(readme, "Bangalore Site") || !strings.Contains(readme, "Pune Site") {
		t.Errorf("README does not name the establishment and locations:\n%s", readme)
	}
}
