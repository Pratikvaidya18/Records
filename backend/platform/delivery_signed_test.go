// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"interim-registers/signing"
)

func (c *client) handSignFile(t *testing.T, bundleID string, n int, name string, scan []byte, signatory string) resp {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(scan)
	_ = mw.WriteField("signatory", signatory)
	_ = mw.Close()
	return c.raw("POST", "/bundles/"+bundleID+"/items/"+itoa(n)+"/hand-signed", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

// D-025: a bundle delivered after signing carries the signed registers (PAdES
// for digital, the uploaded scan for hand-signed ones) and a manifest; the
// approval stays bound to the approved version and records the signed pack.
func TestDeliveryCarriesSignedRegistersAndManifest(t *testing.T) {
	enforceSignatures(t)
	e, c := statutoryFakeEnv(t)
	ds, pune := dsAndLocation(t, c, "Pune plant")
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "location_ids": []string{pune}})
	id := r.json(t)["id"].(string)
	waitBundleDone(t, c, id)
	bundle := c.do("GET", "/bundles/"+id, nil).json(t)
	approvedZip := bundle["zip_sha256"].(string)
	itemSHA, itemPath := map[int]string{}, map[int]string{}
	for _, x := range bundle["items"].([]any) {
		it := x.(map[string]any)
		if it["status"] == "done" {
			n := int(it["n"].(float64))
			itemSHA[n], itemPath[n] = it["pdf_sha256"].(string), it["pdf_path"].(string)
		}
	}
	if len(itemSHA) < 2 {
		t.Fatalf("need at least two registers, have %d", len(itemSHA))
	}

	// approved by a different member, before anything is signed
	revID := c.do("POST", "/members", map[string]any{"email": "signed-delivery-rev@example.com", "name": "Ravi Reviewer (synthetic)", "role": "reviewer", "initial_password": "signed-delivery-2026"}).json(t)["id"].(string)
	rev := e.login("signed-delivery-rev@example.com", "signed-delivery-2026")
	ap := c.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": id, "reviewer_id": revID})
	if ap.Status != http.StatusCreated {
		t.Fatalf("approval request %d %s", ap.Status, ap.Body)
	}
	apID := ap.json(t)["id"].(string)
	if d := rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "Registers checked"}); d.Status != http.StatusOK {
		t.Fatalf("approve %d %s", d.Status, d.Body)
	}
	approvedHash := c.do("GET", "/approvals/"+apID, nil).json(t)["version_hash"].(string)
	ext := map[string]any{"kind": "external", "name": "Client HR (synthetic)"}
	if l := c.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": id, "recipient": ext}); l.Status != http.StatusConflict || !strings.Contains(string(l.Body), "unsigned_registers") {
		t.Fatalf("delivery of an unsigned pack: %d %s", l.Status, l.Body)
	}

	// every register signed digitally, then register 1 signed again by hand (the later copy wins)
	empDocSigner = func() signing.Signer { return empDocTestSigner(t) }
	var v SignedBundleVersion
	sr := c.do("POST", "/bundles/"+id+"/sign", map[string]any{})
	_ = json.Unmarshal(sr.Body, &v)
	if sr.Status != http.StatusOK || v.Signed != len(itemSHA) {
		t.Fatalf("sign: %d %s", sr.Status, sr.Body)
	}
	e.clock.Advance(time.Minute)
	scan := append([]byte("\x89PNG\r\n\x1a\n"), []byte("SYNTHETIC scan of the signed pages of register 1")...)
	if h := c.handSignFile(t, id, 1, "register-1.png", scan, "Asha Rao (synthetic)"); h.Status != http.StatusCreated {
		t.Fatalf("hand-signed: %d %s", h.Status, h.Body)
	}

	// signing did not touch the approval
	apv := c.do("GET", "/approvals/"+apID, nil).json(t)
	if apv["status"] != "approved" || apv["state"] != "approved" || apv["version_hash"] != approvedHash {
		t.Fatalf("approval after signing %v", apv)
	}

	lk := c.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": id, "recipient": ext})
	if lk.Status != http.StatusCreated {
		t.Fatalf("link: %d %s", lk.Status, lk.Body)
	}
	link := lk.json(t)
	packSHA, _ := link["artefact_sha256"].(string)
	if link["signed_pack"] != true || len(packSHA) != 64 || packSHA == approvedZip || link["version_hash"] != approvedHash || link["approval_id"] != apID {
		t.Fatalf("link %v", link)
	}
	tok := link["token"].(string)
	anon := e.client()
	info := anon.do("GET", "/shared/"+tok, nil).json(t)
	if info["artefact_sha256"] != packSHA || info["approved_sha256"] != approvedZip || info["signed_pack"] != true || !strings.HasSuffix(info["file_name"].(string), "-signed.zip") {
		t.Fatalf("shared info %v", info)
	}
	d := anon.do("GET", "/shared/"+tok+"/download", nil)
	if d.Status != http.StatusOK || sha256Hex(d.Body) != packSHA || d.Header.Get("X-Content-SHA256") != packSHA || d.Header.Get("X-Approved-SHA256") != approvedZip ||
		!strings.Contains(d.Header.Get("Content-Disposition"), "-signed.zip") {
		t.Fatalf("download %d sha %s headers %v", d.Status, sha256Hex(d.Body), d.Header)
	}

	files, err := zipFiles(d.Body)
	if err != nil {
		t.Fatal(err)
	}
	var man SignedManifest
	if err := json.Unmarshal(files[signedManifestName], &man); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if man.Bundle != id || man.Approved.ApprovalID != apID || man.Approved.VersionHash != approvedHash || man.Approved.ZipSHA256 != approvedZip ||
		man.Digital != len(itemSHA)-1 || man.Hand != 1 || man.Unsigned != 0 || len(man.Registers) != len(itemSHA) {
		t.Fatalf("manifest %+v", man)
	}
	for _, m := range man.Registers {
		f := files[m.Path]
		if f == nil || sha256Hex(f) != m.SHA256 || m.ApprovedSHA256 != itemSHA[m.N] || m.SignedAt == nil || m.Signatory == "" || m.Capacity == "" {
			t.Errorf("register %d in the manifest %+v (file present %v)", m.N, m, f != nil)
			continue
		}
		switch m.Signature {
		case "hand":
			if m.N != 1 || !bytes.Equal(f, scan) || m.Signatory != "Asha Rao (synthetic)" || !strings.HasPrefix(m.Format, "scan") {
				t.Errorf("hand-signed register %+v", m)
			}
			if _, kept := files[itemPath[1]]; kept {
				t.Errorf("the unsigned render of register 1 is still in the pack")
			}
		case "digital":
			rep := signing.VerifyPDF(f)
			if !rep.AllValid || m.Format != "PAdES (ETSI.CAdES.detached)" || m.SignedVersion != 1 || !m.TestOnly || m.Path != itemPath[m.N] {
				t.Errorf("digital register %+v verify %+v", m, rep)
			}
			if sha256Hex(f) == itemSHA[m.N] {
				t.Errorf("register %d delivered unsigned", m.N)
			}
		default:
			t.Errorf("register %d signature %q", m.N, m.Signature)
		}
	}
	// the bundle's other files travel unchanged
	orig, _ := e.srv.arts.Get("bundles/" + id + ".zip")
	of, _ := zipFiles(orig)
	registerPDF := map[string]bool{}
	for _, p := range itemPath {
		registerPDF[p] = true
	}
	for name, data := range of {
		if registerPDF[name] {
			continue
		}
		if !bytes.Equal(files[name], data) {
			t.Errorf("bundle file %s not carried unchanged", name)
		}
	}

	// the receipt names the signed pack; the approval records it against the approved hash
	rc := c.do("GET", "/delivery/receipts?link_id="+link["id"].(string), nil).json(t)["receipts"].([]any)
	if len(rc) != 1 || rc[0].(map[string]any)["artefact_sha256"] != packSHA {
		t.Fatalf("receipts %v", rc)
	}
	apv = c.do("GET", "/approvals/"+apID, nil).json(t)
	cp, _ := apv["signed_copies"].([]any)
	if apv["status"] != "approved" || apv["version_hash"] != approvedHash || len(cp) != 1 ||
		cp[0].(map[string]any)["sha256"] != packSHA || cp[0].(map[string]any)["link_id"] != link["id"] || cp[0].(map[string]any)["hand"] != float64(1) {
		t.Fatalf("approval signed copies %v", apv)
	}

	// a later signing does not change what an existing link serves
	e.clock.Advance(time.Minute)
	if sr := c.do("POST", "/bundles/"+id+"/sign", map[string]any{}); sr.Status != http.StatusOK {
		t.Fatalf("second signing %d", sr.Status)
	}
	if d2 := anon.do("GET", "/shared/"+tok+"/download", nil); d2.Status != http.StatusOK || sha256Hex(d2.Body) != packSHA {
		t.Fatalf("link changed after re-signing: %d", d2.Status)
	}
	// a tampered stored pack is refused, not served
	p, _ := e.srv.deliveryPackPath(c.org, id, packSHA)
	if err := os.WriteFile(p, append(d.Body, 0), 0o600); err != nil {
		t.Fatal(err)
	}
	if d3 := anon.do("GET", "/shared/"+tok+"/download", nil); d3.Status != http.StatusInternalServerError || !strings.Contains(string(d3.Body), "integrity") {
		t.Fatalf("tampered pack served: %d %s", d3.Status, d3.Body)
	}
}

// Without any signature (enforcement relaxed to warn) the approved ZIP itself is delivered.
func TestDeliveryWithoutSignaturesServesApprovedZip(t *testing.T) {
	e, c := statutoryFakeEnv(t)
	ds, pune := dsAndLocation(t, c, "Pune plant")
	id := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "location_ids": []string{pune}}).json(t)["id"].(string)
	waitBundleDone(t, c, id)
	zipSHA := c.do("GET", "/bundles/"+id, nil).json(t)["zip_sha256"].(string)
	revID := c.do("POST", "/members", map[string]any{"email": "unsigned-delivery-rev@example.com", "name": "R", "role": "reviewer", "initial_password": "unsigned-delivery-2026"}).json(t)["id"].(string)
	rev := e.login("unsigned-delivery-rev@example.com", "unsigned-delivery-2026")
	apID := c.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": id, "reviewer_id": revID}).json(t)["id"].(string)
	if d := rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "ok"}); d.Status != http.StatusOK {
		t.Fatalf("approve %d", d.Status)
	}
	link := c.do("POST", "/delivery/links", map[string]any{"subject_type": "bundle", "subject_id": id, "recipient": map[string]any{"kind": "external", "name": "X"}}).json(t)
	if link["signed_pack"] != false || link["artefact_sha256"] != "" {
		t.Fatalf("link %v", link)
	}
	d := e.client().do("GET", "/shared/"+link["token"].(string)+"/download", nil)
	if d.Status != http.StatusOK || sha256Hex(d.Body) != zipSHA || d.Header.Get("X-Approved-SHA256") != "" {
		t.Fatalf("download %d", d.Status)
	}
}
