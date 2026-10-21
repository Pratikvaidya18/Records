// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func ocrPinTesseract(t *testing.T) {
	t.Helper()
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		t.Skip("tesseract not installed")
	}
	resolved, _ := filepath.EvalSymlinks(bin)
	f, err := os.Open(resolved)
	if err != nil {
		t.Skip(err)
	}
	h := sha256.New()
	io.Copy(h, f)
	f.Close()
	t.Setenv("RECORDS_TESSERACT_PATH", resolved)
	t.Setenv("RECORDS_TESSERACT_SHA256", hex.EncodeToString(h.Sum(nil)))
}

// ocrApprove sets a sensitive platform setting through maker-checker.
func ocrApprove(t *testing.T, e *testEnv, key string, val any) {
	t.Helper()
	author := e.persona("author.demo@records.example")
	checker := e.persona("checker.demo@records.example")
	r := settingsPut(author, key, map[string]any{"scope": "platform", "value": val, "reason": "OCR test"})
	if r.Status == 200 {
		return
	}
	if r.Status != 202 {
		t.Fatalf("set %s: %d %s", key, r.Status, r.Body)
	}
	if r := checker.do("POST", "/settings/changes/"+r.json(t)["id"].(string)+"/decision", map[string]any{"decision": "approve"}); r.Status != 200 {
		t.Fatalf("approve %s: %d %s", key, r.Status, r.Body)
	}
}

func readTruth(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestOCRTableFromWords(t *testing.T) {
	w := func(line, left int, text string, conf float64) ocrWord {
		return ocrWord{Page: 1, Block: 1, Par: 1, Line: line, Left: left, Top: line * 50, W: len(text) * 20, H: 30, Conf: conf, Text: text}
	}
	words := []ocrWord{
		w(1, 0, "Emp", 96), w(1, 80, "Code", 95), w(1, 400, "Name", 97), w(1, 900, "Basic", 96),
		w(2, 0, "SYN1", 92), w(2, 400, "Asha", 91), w(2, 480, "Rao", 60), w(2, 940, "15000", 88),
		w(3, 0, "SYN2", 93), w(3, 960, "9000", 94), // blank name
	}
	rows, confs := ocrTable(words)
	if fmt.Sprint(rows) != "[[Emp Code Name Basic] [SYN1 Asha Rao 15000] [SYN2  9000]]" {
		t.Fatalf("rows %q", rows)
	}
	if confs[1][1] != 60 || confs[2][1] != -1 || confs[0][0] != 95 {
		t.Fatalf("confidences %v", confs)
	}
}

// A printed synthetic salary sheet read by the pinned Tesseract: every cell
// keeps its confidence and provenance; values match the truth.
func TestOCRPrintedScanThroughMapping(t *testing.T) {
	ocrPinTesseract(t)
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	img, err := os.ReadFile("testdata/ocr/synthetic_salary_printed.png")
	if err != nil {
		t.Fatal(err)
	}
	r := admin.uploadField("/mapping/uploads", "scan.png", img, nil)
	if r.Status >= 300 {
		t.Fatalf("scan upload: %d %s", r.Status, r.Body)
	}
	in := r.json(t)["intake"].(map[string]any)
	ocr := in["ocr"].(map[string]any)
	if in["converted_from"] != "image (OCR)" || ocr["engine"] != "tesseract" || ocr["provenance"] != "read by OCR" || ocr["mean_confidence"].(float64) < 80 {
		t.Fatalf("intake %v", in)
	}
	rec, err := e.srv.ocrLoad(admin.org, ocr["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	truth := readTruth(t, "testdata/ocr/synthetic_salary_truth.csv")
	got := map[string]string{}
	for _, c := range rec.Cells {
		if c.Confidence == nil || c.Provenance != "read by OCR" {
			t.Fatalf("cell without confidence or provenance: %+v", c)
		}
		got[fmt.Sprintf("%d|%d", c.Row, c.Col)] = c.Value
	}
	hit, total := ocrScore(truth, got)
	t.Logf("printed: %d of %d cells exact, mean confidence %.1f, %d flagged", hit, total, rec.MeanConf, rec.Flagged)
	if float64(hit)/float64(total) < 0.9 {
		t.Fatalf("accuracy %d/%d", hit, total)
	}
	if rec.UploadID != r.json(t)["id"] {
		t.Fatalf("not linked to the mapping upload: %q", rec.UploadID)
	}
}

// ocrScore compares OCR cells (row 1 = header line found) with the truth,
// aligning on the header row.
func ocrScore(truth [][]string, got map[string]string) (int, int) {
	hit, total := 0, 0
	for ri, row := range truth {
		for ci, want := range row {
			total++
			if strings.TrimSpace(got[fmt.Sprintf("%d|%d", ri+1, ci)]) == want {
				hit++
			}
		}
	}
	return hit, total
}

// The language model's values all need confirmation; such a scan cannot go
// straight to a dataset, and its mapping upload cannot be converted until a
// person confirms (and here corrects) every flagged value.
func TestOCRLanguageModelValuesNeedConfirmation(t *testing.T) {
	vlm := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req["model"] != "qwen2.5-vl-7b-instruct" || !strings.Contains(fmt.Sprint(req["messages"]), "data:image/png;base64,") {
			http.Error(w, "bad request", 400)
			return
		}
		content := "Here is the table:\n" + `{"rows": [["Emp Code", "Name", "Basic"], ["SYN1000", "Vijay Kumar", "23O56"], ["SYN1001", "Divya Patil", "11062"]]}`
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	}))
	defer vlm.Close()
	prev := ocrVLMClient
	ocrVLMClient = vlm.Client()
	t.Cleanup(func() { ocrVLMClient = prev })
	e := newGovEnv(t)
	ocrApprove(t, e, "intake.ocr_vlm_url", vlm.URL+"/v1/chat/completions")
	c := e.client().mustRegister("ocr-vlm@records.example")
	img, _ := os.ReadFile("testdata/ocr/synthetic_salary_printed.png")
	// straight to a dataset: refused, the values are unconfirmed
	r := c.uploadField("/datasets/upload", "handwritten.png", img, map[string]string{"ocr_engine": "vlm"})
	if r.Status != 422 || intakeCode(t, r) != "ocr_needs_confirmation" {
		t.Fatalf("dataset upload: %d %s", r.Status, r.Body)
	}
	r = c.uploadField("/mapping/uploads", "handwritten.png", img, map[string]string{"ocr_engine": "vlm"})
	if r.Status >= 300 {
		t.Fatalf("mapping upload: %d %s", r.Status, r.Body)
	}
	up := r.json(t)
	ocr := up["intake"].(map[string]any)["ocr"].(map[string]any)
	if ocr["engine"] != "vlm" || ocr["needs_confirmation"].(float64) != 9 || ocr["status"] != "pending" {
		t.Fatalf("ocr %v", ocr)
	}
	id := up["id"].(string)
	if r := c.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{}); r.Status != 409 || intakeCode(t, r) != "ocr_unconfirmed" {
		t.Fatalf("convert before confirmation: %d %s", r.Status, r.Body)
	}
	list := c.do("GET", "/intake/ocr?status=pending", nil).json(t)["items"].([]any)
	if len(list) != 1 {
		t.Fatalf("pending list %v", list)
	}
	rec, _ := e.srv.ocrLoad(c.org, ocr["id"].(string))
	var cells []map[string]any
	for _, x := range rec.Cells {
		v := x.Value
		if v == "23O56" {
			v = "23056" // the reviewer corrects the letter O read in a number
		}
		cells = append(cells, map[string]any{"sheet": x.Sheet, "row": x.Row, "col": x.Col, "value": v})
	}
	// a read-only member cannot confirm
	other := e.client().mustRegister("ocr-other@records.example")
	if r := other.do("POST", "/intake/ocr/"+rec.ID+"/confirm", map[string]any{"cells": cells[:1]}); r.Status != 404 {
		t.Fatalf("other org confirmed: %d", r.Status)
	}
	if r := c.do("POST", "/intake/ocr/"+rec.ID+"/confirm", map[string]any{"cells": cells[:3]}); r.Status != 200 || r.json(t)["status"] != "pending" {
		t.Fatalf("partial confirm: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{}); r.Status == 409 && intakeCode(t, r) == "ocr_unconfirmed" {
		// still blocked while some remain
	} else {
		t.Fatalf("convert with values unconfirmed: %d %s", r.Status, r.Body)
	}
	r = c.do("POST", "/intake/ocr/"+rec.ID+"/confirm", map[string]any{"cells": cells})
	if r.Status != 200 || r.json(t)["status"] != "confirmed" {
		t.Fatalf("confirm: %d %s", r.Status, r.Body)
	}
	ms, _ := e.srv.repo.MappingSession(c.org, id)
	found := false
	for _, row := range ms.Cells {
		for _, x := range row {
			if x.V == "23056" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("the correction did not reach the mapping upload")
	}
	if r := c.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{}); r.Status == 409 && intakeCode(t, r) == "ocr_unconfirmed" {
		t.Fatalf("still blocked after confirmation: %s", r.Body)
	}
}

func TestOCRUnavailableWithoutThePin(t *testing.T) {
	t.Setenv("RECORDS_TESSERACT_PATH", "")
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	img, _ := os.ReadFile("testdata/ocr/synthetic_salary_printed.png")
	r := admin.uploadField("/mapping/uploads", "scan.png", img, nil)
	if r.Status != 422 || intakeCode(t, r) != "ocr_unavailable" || !strings.Contains(string(r.Body), "RECORDS_TESSERACT_PATH") {
		t.Fatalf("no pin: %d %s", r.Status, r.Body)
	}
}

// TestOCRBenchmark reads the synthetic scans made by
// tools/ocr_bench/make_scans.py (set RECORDS_OCR_BENCH_DIR) and reports cell
// accuracy and time per variant. RECORDS_OCR_BENCH_VLM_URL (an
// OpenAI-compatible chat-completions address; RECORDS_OCR_VLM_KEY,
// RECORDS_OCR_BENCH_VLM_MODEL) adds the vision-language model.
func TestOCRBenchmark(t *testing.T) {
	dir := os.Getenv("RECORDS_OCR_BENCH_DIR")
	if dir == "" {
		t.Skip("set RECORDS_OCR_BENCH_DIR")
	}
	ocrPinTesseract(t)
	bin, _ := ocrTesseractBin()
	truths, _ := filepath.Glob(filepath.Join(dir, "*.truth.csv"))
	sort.Strings(truths)
	type agg struct {
		hit, total, silent int
		dur                time.Duration
		n                  int
	}
	res := map[string]*agg{}
	for _, tp := range truths {
		truth := readTruth(t, tp)
		base := strings.TrimSuffix(tp, ".truth.csv")
		for _, v := range []string{"printed.png", "skewed.png", "handwritten.png", "printed.pdf"} {
			data, err := os.ReadFile(base + "." + v)
			if err != nil {
				continue
			}
			kind := "image"
			if strings.HasSuffix(v, ".pdf") {
				kind = "pdf"
			}
			work := t.TempDir()
			start := time.Now()
			pages, err := ocrPages(t.Context(), work, kind, data)
			if err != nil {
				t.Fatal(err)
			}
			words, err := ocrTesseract(t.Context(), bin, work, pages[0], "eng", 1)
			if err != nil {
				t.Fatal(err)
			}
			rows, confs := ocrTable(words)
			d := time.Since(start)
			got := map[string]string{}
			for ri, row := range rows {
				for ci, x := range row {
					got[fmt.Sprintf("%d|%d", ri+1, ci)] = x
				}
			}
			hit, total := ocrScore(truth, got)
			silent := 0 // wrong values that would not be flagged for confirmation
			mean := ocrMean(confs)
			for ri, row := range truth {
				for ci, want := range row {
					if ri < len(rows) && ci < len(rows[ri]) && strings.TrimSpace(rows[ri][ci]) != want && rows[ri][ci] != "" && !ocrNeedsCheck(confs[ri][ci], mean, ocrDefaultMin) {
						silent++
					}
				}
			}
			a := res["tesseract "+v]
			if a == nil {
				a = &agg{}
				res["tesseract "+v] = a
			}
			a.hit, a.total, a.silent, a.dur, a.n = a.hit+hit, a.total+total, a.silent+silent, a.dur+d, a.n+1
			// the vision-language model, when an endpoint is given (all its values need confirmation anyway)
			if url := os.Getenv("RECORDS_OCR_BENCH_VLM_URL"); url != "" {
				img, _ := os.ReadFile(pages[0])
				model := os.Getenv("RECORDS_OCR_BENCH_VLM_MODEL")
				if model == "" {
					model = "qwen2.5-vl-7b-instruct"
				}
				start := time.Now()
				vr, err := ocrVLM(t.Context(), url, os.Getenv("RECORDS_OCR_VLM_KEY"), model, img)
				d := time.Since(start)
				got := map[string]string{}
				if err == nil {
					for ri, row := range vr {
						for ci, x := range row {
							got[fmt.Sprintf("%d|%d", ri+1, ci)] = x
						}
					}
				} else {
					t.Logf("vlm %s: %v", v, err)
				}
				hit, total := ocrScore(truth, got)
				b := res["vlm "+v]
				if b == nil {
					b = &agg{}
					res["vlm "+v] = b
				}
				b.hit, b.total, b.dur, b.n = b.hit+hit, b.total+total, b.dur+d, b.n+1
			}
		}
	}
	keys := make([]string, 0, len(res))
	for k := range res {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		a := res[k]
		t.Logf("%-28s cells exact %5.1f%% (%d/%d), wrong but not flagged %d, %.2f s per page", k, 100*float64(a.hit)/float64(a.total), a.hit, a.total, a.silent, a.dur.Seconds()/float64(a.n))
	}
}

func TestOCRLanguagePacksMustMatchTheManifest(t *testing.T) {
	ocrPinTesseract(t)
	m := filepath.Join(t.TempDir(), "tessdata.sha256")
	os.WriteFile(m, []byte("0000000000000000000000000000000000000000000000000000000000000000  eng.traineddata\n"), 0o600)
	t.Setenv("RECORDS_TESSDATA_MANIFEST", m)
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	img, _ := os.ReadFile("testdata/ocr/synthetic_salary_printed.png")
	if r := admin.uploadField("/mapping/uploads", "scan.png", img, nil); r.Status != 422 || !strings.Contains(string(r.Body), "pinned checksums") {
		t.Fatalf("tampered pack: %d %s", r.Status, r.Body)
	}
}

// K's OCR provider settings win when stored: vision mode sends every scan to
// the model with its key; "off" turns OCR off.
func TestOCRFollowsTheProviderSettings(t *testing.T) {
	ocrPinTesseract(t)
	t.Setenv("RECORDS_TEST_OCR_KEY", "k-ocr")
	var auth string
	vlm := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": `{"rows": [["Emp Code", "Basic"], ["SYN1", "100"]]}`}}}})
	}))
	defer vlm.Close()
	prev := ocrVLMClient
	ocrVLMClient = vlm.Client()
	t.Cleanup(func() { ocrVLMClient = prev })
	e := newGovEnv(t)
	author, checker := e.persona("author.demo@records.example"), e.persona("checker.demo@records.example")
	providerPut(t, author, checker, "ocr", map[string]any{"enabled": true, "mode": "vision", "fields": map[string]string{"languages": "eng", "vision_url": vlm.URL + "/v1/chat/completions", "vision_key": "env:RECORDS_TEST_OCR_KEY"}})
	c := e.client().mustRegister("ocr-provider@records.example")
	img, _ := os.ReadFile("testdata/ocr/synthetic_salary_printed.png")
	r := c.uploadField("/mapping/uploads", "scan.png", img, nil)
	if r.Status >= 300 || r.json(t)["intake"].(map[string]any)["ocr"].(map[string]any)["engine"] != "vlm" || auth != "Bearer k-ocr" {
		t.Fatalf("vision provider: %d %.300s auth=%q", r.Status, r.Body, auth)
	}
	providerPut(t, author, checker, "ocr", map[string]any{"enabled": false, "mode": "default", "fields": map[string]string{}})
	if r := c.uploadField("/mapping/uploads", "scan.png", img, nil); r.Status != 422 || !strings.Contains(string(r.Body), "turned off") {
		t.Fatalf("provider off: %d %s", r.Status, r.Body)
	}
}
