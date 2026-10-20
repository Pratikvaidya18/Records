// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package pdfdoc

import (
	"bytes"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func TestParseAndExtractPages(t *testing.T) {
	src := SimplePDF([][]string{{"Page one (A)"}, {"Page two \\ B"}, {"Page three C"}})
	d, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := d.PageRefs()
	if err != nil || len(refs) != 3 {
		t.Fatalf("pages %v %v", refs, err)
	}
	w, h, err := d.MediaBox(refs[0])
	if err != nil || w < 595 || h < 841 {
		t.Fatalf("mediabox %v %v %v", w, h, err)
	}
	one, err := ExtractPages(src, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	d1, err := Parse(one)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := d1.PageRefs(); len(r) != 1 {
		t.Fatalf("extracted %d pages", len(r))
	}
	if !bytes.Contains(one, []byte(`(Page two \\ B)`)) || bytes.Contains(one, []byte("Page one")) {
		t.Error("wrong page content extracted")
	}
	if _, err := ExtractPages(src, []int{3}); err == nil {
		t.Error("out-of-range page accepted")
	}
	if path, err := exec.LookPath("pdfinfo"); err == nil {
		cmd := exec.Command(path, "-")
		cmd.Stdin = bytes.NewReader(one)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "Pages:           1") {
			t.Errorf("pdfinfo: %v %s", err, out)
		}
	}
}

func TestIncrementalUpdateChainsXref(t *testing.T) {
	src := SimplePDF([][]string{{"x"}})
	d, _ := Parse(src)
	out := d.AppendIncremental(map[int][]byte{d.Size: Bytes(Dict{"Note": String("added")})})
	d2, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	v, err := d2.Object(d.Size)
	if err != nil || string(v.(Dict)["Note"].(String)) != "added" {
		t.Fatalf("new object %v %v", v, err)
	}
	if r, err := d2.PageRefs(); err != nil || len(r) != 1 {
		t.Fatal("old objects not reachable through /Prev")
	}
	if !bytes.HasPrefix(out, src) {
		t.Error("incremental update rewrote the original bytes")
	}
}

func TestRejectsXrefStreamsAndJunk(t *testing.T) {
	if _, err := Parse([]byte("not a pdf")); err == nil {
		t.Error("junk accepted")
	}
	x := []byte("%PDF-1.7\n1 0 obj\n<</Type/XRef/Size 1/Length 0>>\nstream\n\nendstream\nendobj\nstartxref\n9\n%%EOF\n")
	if _, err := Parse(x); !errors.Is(err, ErrUnsupported) {
		t.Errorf("xref stream: %v", err)
	}
	deep := []byte("%PDF-1.7\n1 0 obj\n" + strings.Repeat("[", 400) + "\nendobj\nxref\n0 2\n0000000000 65535 f\r\n0000000009 00000 n\r\ntrailer\n<</Size 2/Root 1 0 R>>\nstartxref\n")
	deep = append(deep, []byte(strconv.Itoa(bytes.Index(deep, []byte("xref\n")))+"\n%%EOF\n")...)
	d, err := Parse(deep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Object(1); err == nil {
		t.Error("deep nesting accepted")
	}
}
