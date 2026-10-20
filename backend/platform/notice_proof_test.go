// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"mime/multipart"
	"strings"
	"testing"
	"time"
)

// proofJPEG is a synthetic photo with an EXIF block holding a camera make
// (must be stripped) and DateTimeOriginal (kept as the capture date).
func proofJPEG(t *testing.T, w, h int, taken string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 120, 255})
		}
	}
	var enc bytes.Buffer
	if err := jpeg.Encode(&enc, img, &jpeg.Options{Quality: 70}); err != nil {
		t.Fatal(err)
	}
	// TIFF (little endian): IFD0 {Make, ExifIFD} → ExifIFD {DateTimeOriginal}
	le := binary.LittleEndian
	var tf bytes.Buffer
	tf.WriteString("II")
	_ = binary.Write(&tf, le, uint16(42))
	_ = binary.Write(&tf, le, uint32(8))
	make := "SecretCam\x00"
	ifd0 := uint32(8)
	exifIFD := ifd0 + 2 + 2*12 + 4
	makeOff := exifIFD + 2 + 12 + 4
	dateOff := makeOff + uint32(len(make))
	entry := func(tag, typ uint16, count, val uint32) {
		_ = binary.Write(&tf, le, tag)
		_ = binary.Write(&tf, le, typ)
		_ = binary.Write(&tf, le, count)
		_ = binary.Write(&tf, le, val)
	}
	_ = binary.Write(&tf, le, uint16(2))
	entry(0x010F, 2, uint32(len(make)), makeOff)
	entry(0x8769, 4, 1, exifIFD)
	_ = binary.Write(&tf, le, uint32(0))
	_ = binary.Write(&tf, le, uint16(1))
	entry(0x9003, 2, 20, dateOff)
	_ = binary.Write(&tf, le, uint32(0))
	tf.WriteString(make)
	tf.WriteString(taken + "\x00")
	app1 := append([]byte("Exif\x00\x00"), tf.Bytes()...)
	var out bytes.Buffer
	out.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(app1)+2))
	out.Write(app1)
	out.Write(enc.Bytes()[2:])
	return out.Bytes()
}

func proofUpload(c *client, fields map[string]string, name string, data []byte) resp {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	return c.raw("POST", "/notices/proofs", &body, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func proofCover(t *testing.T, c *client, loc, item string) map[string]any {
	t.Helper()
	cov := c.do("GET", "/notices/proofs/coverage?location_id="+loc, nil).json(t)
	for _, it := range cov["locations"].([]any)[0].(map[string]any)["items"].([]any) {
		m := it.(map[string]any)
		if m["item_id"] == item {
			return m
		}
	}
	t.Fatalf("notice %s not in coverage %v", item, cov)
	return nil
}

func TestNoticeProofUploadReviewCoverageAndExpiry(t *testing.T) {
	e := seeded(t)
	withNotices(t, e)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	prep := e.login(personaEmail("preparer"), DemoPassword)
	blr := demoLocIDs(t, admin)["Bengaluru HQ office"]

	cov := admin.do("GET", "/notices/proofs/coverage?location_id="+blr, nil).json(t)
	if p := cov["policy"].(map[string]any); p["cycle_days"].(float64) != 365 || p["reminder_days"].(float64) != 30 {
		t.Fatalf("policy from the settings registry: %v", p)
	}
	items := cov["locations"].([]any)[0].(map[string]any)["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no applicable notices")
	}
	item := items[0].(map[string]any)
	itemID := item["item_id"].(string)
	if item["status"] != "missing" {
		t.Fatalf("before upload: %v", item["status"])
	}
	// the compliance calendar carries the missing proof as a notice item
	cal := admin.do("GET", "/alerts/calendar?from=2026-10&to=2026-10&kind=notice", nil)
	if !strings.Contains(string(cal.Body), "nproof:"+blr+":"+itemID) {
		t.Fatalf("calendar has no display-proof item: %d %.400s", cal.Status, cal.Body)
	}

	// only JPG and PNG, checked by content
	bExpect(t, proofUpload(prep, map[string]string{"location_id": blr, "item_id": itemID}, "proof.pdf", []byte("%PDF-1.4 x")), 422, "rejected_file")
	bExpect(t, proofUpload(prep, map[string]string{"location_id": blr, "item_id": itemID}, "proof.jpg", []byte("not a jpeg")), 422, "rejected_file")
	bExpect(t, proofUpload(prep, map[string]string{"location_id": blr, "item_id": "NOPE"}, "p.jpg", proofJPEG(t, 40, 30, "2026:10:01 09:30:00")), 422, "validation_failed")

	photo := proofJPEG(t, 2000, 1000, "2026:10:01 09:30:00")
	up := bExpect(t, proofUpload(prep, map[string]string{"location_id": blr, "item_id": itemID}, "notice.jpeg", photo), 201, "")
	id := up["id"].(string)
	if up["captured_at"] != "2026-10-01" || up["displayed_on"] != "2026-10-01" || up["width"].(float64) != 1600 || up["height"].(float64) != 800 || up["status"] != "pending" {
		t.Fatalf("upload %v", up)
	}
	ph := admin.do("GET", "/notices/proofs/"+id+"/photo", nil)
	if ph.Status != 200 || bytes.Contains(ph.Body, []byte("Exif")) || bytes.Contains(ph.Body, []byte("SecretCam")) {
		t.Fatalf("stored photo must carry no metadata: %d", ph.Status)
	}
	if _, err := jpeg.Decode(bytes.NewReader(ph.Body)); err != nil {
		t.Fatalf("stored photo: %v", err)
	}
	if c := proofCover(t, admin, blr, itemID); c["status"] != "pending_review" {
		t.Fatalf("after upload: %v", c["status"])
	}

	// review: preparer cannot, a reason is needed to reject, the uploader cannot review
	bExpect(t, prep.do("POST", "/notices/proofs/"+id+"/review", map[string]any{"decision": "accept"}), 403, "forbidden")
	bExpect(t, admin.do("POST", "/notices/proofs/"+id+"/review", map[string]any{"decision": "reject"}), 422, "reason_required")
	bExpect(t, admin.do("POST", "/notices/proofs/"+id+"/review", map[string]any{"decision": "reject", "note": "Notice is cut off at the bottom"}), 200, "")
	if c := proofCover(t, admin, blr, itemID); c["status"] != "rejected" || !strings.Contains(c["reason"].(string), "cut off") {
		t.Fatalf("after rejection: %v", c)
	}
	bExpect(t, admin.do("POST", "/notices/proofs/"+id+"/review", map[string]any{"decision": "accept"}), 409, "already_reviewed")
	e.clock.Advance(time.Minute)
	own := bExpect(t, proofUpload(admin, map[string]string{"location_id": blr, "item_id": itemID, "displayed_on": "2026-10-02"}, "n.jpg", proofJPEG(t, 64, 48, "2026:10:02 09:30:00")), 201, "")
	bExpect(t, admin.do("POST", "/notices/proofs/"+own["id"].(string)+"/review", map[string]any{"decision": "accept"}), 403, "maker_checker")

	e.clock.Advance(time.Minute)
	up2 := bExpect(t, proofUpload(prep, map[string]string{"location_id": blr, "item_id": itemID, "displayed_on": "2026-10-03"}, "n2.jpg", proofJPEG(t, 64, 48, "2026:10:03 09:30:00")), 201, "")
	bExpect(t, admin.do("POST", "/notices/proofs/"+up2["id"].(string)+"/review", map[string]any{"decision": "accept", "note": "clear"}), 200, "")
	c := proofCover(t, admin, blr, itemID)
	if c["status"] != "proven" || c["expires_on"] != "2027-10-03" {
		t.Fatalf("accepted: %v", c)
	}
	// expiring inside the reminder window, expired after the cycle
	e.clock.Advance(time.Duration(365-20) * 24 * time.Hour)
	admin = e.login(personaEmail("company_admin"), DemoPassword) // sessions expire across the jump
	if c := proofCover(t, admin, blr, itemID); c["status"] != "expiring" {
		t.Fatalf("near expiry: %v", c["status"])
	}
	e.clock.Advance(30 * 24 * time.Hour)
	admin = e.login(personaEmail("company_admin"), DemoPassword)
	if c := proofCover(t, admin, blr, itemID); c["status"] != "expired" {
		t.Fatalf("after the cycle: %v", c["status"])
	}

	// accepted photographs are an annexure of inspection packs
	ds := admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)[0].(map[string]any)["id"].(string)
	r := admin.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-08", "inspection": "labour", "location_ids": []string{blr}})
	if r.Status != 202 {
		t.Fatalf("inspection pack %d %s", r.Status, r.Body)
	}
	bid := r.json(t)["id"].(string)
	admin.waitBundle(bid)
	data, err := e.srv.arts.Get("bundles/" + bid + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	found := false
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "annexure/display-proof/") && strings.HasSuffix(f.Name, ".jpg") {
			found = true
		}
	}
	if !found {
		t.Fatal("inspection pack has no display-proof annexure")
	}
	// another org sees nothing
	other := e.client().mustRegister("proof.other@example.test")
	if r := other.do("GET", "/notices/proofs/"+id+"/photo", nil); r.Status != 404 {
		t.Fatalf("cross-org photo: %d", r.Status)
	}
}

func TestNoticeProofStatusRenewalOnChange(t *testing.T) {
	pol := noticeProofPolicy{CycleDays: 365, ReminderDays: 30}
	need := noticeProofNeed{ItemID: "MW", Fingerprint: "new-rates"}
	acc := NoticeProof{ID: "p1", Status: "accepted", DisplayedOn: "2026-04-01", Fingerprint: "old-rates"}
	if c := noticeProofStatus(need, []NoticeProof{acc}, "2026-10-20", pol); c.Status != "renewal_needed" {
		t.Fatalf("changed content: %v", c.Status)
	}
	acc.Fingerprint = "new-rates"
	if c := noticeProofStatus(need, []NoticeProof{acc}, "2026-10-20", pol); c.Status != "proven" || c.ExpiresOn != "2027-04-01" {
		t.Fatalf("unchanged: %+v", c)
	}
	acc.UploadedAt = time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	pending := NoticeProof{ID: "p2", Status: "pending", UploadedAt: time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)}
	acc.Fingerprint = "old-rates"
	if c := noticeProofStatus(need, []NoticeProof{pending, acc}, "2026-10-20", pol); c.Status != "pending_review" {
		t.Fatalf("replacement awaiting review: %v", c.Status)
	}
	if noticeExifDate([]byte{0xFF, 0xD8, 0xFF, 0xD9}) != "" {
		t.Fatal("exif date from an empty jpeg")
	}
}
