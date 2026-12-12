package returnsout

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"interim-registers/workforce"
)

// Owner-supplied templates (Karma Returns Pack v0.9, copied unchanged into
// formats/returns_karma_v0.9 with SOURCE_MANIFEST.json). The output files fill
// these templates with openpyxl through the embedded helper, the same pattern
// as statutory/xlsx_fill.py: text cells are data_type "s", no formulas.

//go:embed template_fill.py
var fillHelper []byte

// Config locates the owner templates and the Python interpreter.
type Config struct {
	// TemplatesDir is formats/returns_karma_v0.9 (holding SOURCE_MANIFEST.json).
	// Empty: template-based files are not produced (a warning says so).
	TemplatesDir string
	Python       string        // default python3
	Timeout      time.Duration // per helper run, default 60s
}

type tmplSpec struct {
	ID, Path string
	Title    string
}

var (
	tmplECR1952 = tmplSpec{"K-EPF-ECR1952", "01_Return_Formats/Continuing_Acts/EPF/Central/K-EPF-ECR1952__ECR_EPFO_portal_file.xlsx", "ECR (EPFO portal file) — Karma working format"}
	tmplFormVII = tmplSpec{"C-EPF-VII", "01_Return_Formats/Continuing_Acts/EPF/Central/C-EPF-VII__Form_VII.xlsx", "Form VII Electronic Challan-cum-Return (EPF Scheme 2026)"}
	tmplESIMC   = tmplSpec{"K-ESI-MC", "01_Return_Formats/Continuing_Acts/ESI/Central/K-ESI-MC__Monthly_Contribution_ESIC_portal.xlsx", "Monthly Contribution (ESIC portal) — Karma working format"}
	tmplPTStmt  = tmplSpec{"K-PT-STMT", "01_Return_Formats/Continuing_Acts/Professional_Tax/All_PT_States/K-PT-STMT__PT_working_statement_Karma.xlsx", "PT working statement (Karma)"}
	tmplLWFStmt = tmplSpec{"K-LWF-STMT", "01_Return_Formats/Continuing_Acts/Labour_Welfare_Fund/All_LWF_States/K-LWF-STMT__LWF_contribution_statement_Karma.xlsx", "LWF contribution statement (Karma)"}
)

func templateProvenance(t tmplSpec, sha string) workforce.Provenance {
	return workforce.Provenance{
		Source: fmt.Sprintf("Owner's Karma Returns Pack v0.9 template %s (%s), formats/returns_karma_v0.9/%s, sha256 %s", t.ID, t.Title, t.Path, sha),
		Status: "owner_supplied_unverified",
		Note:   "Column structure and notes taken from the owner's template; the template itself says to check against the current portal before filing.",
	}
}

type cellVal struct {
	Cell       string `json:"cell"`
	Value      string `json:"value"`
	Numeric    bool   `json:"numeric"`
	AfterTable bool   `json:"after_table,omitempty"`
}

type tableCol struct {
	Col     int  `json:"col"`
	Numeric bool `json:"numeric"`
}

type tableReq struct {
	StartRow int        `json:"start_row"`
	Columns  []tableCol `json:"columns"`
	Rows     [][]string `json:"rows"`
}

var errNoTemplates = errors.New("owner templates not configured")

// templateBytes reads a template and checks it against SOURCE_MANIFEST.json.
func (g *Generator) templateBytes(t tmplSpec) ([]byte, string, error) {
	if g.cfg.TemplatesDir == "" {
		return nil, "", errNoTemplates
	}
	mb, err := os.ReadFile(filepath.Join(g.cfg.TemplatesDir, "SOURCE_MANIFEST.json"))
	if err != nil {
		return nil, "", fmt.Errorf("returnsout: template manifest: %w", err)
	}
	var man struct {
		Files []struct{ Path, SHA256 string } `json:"files"`
	}
	if err := json.Unmarshal(mb, &man); err != nil {
		return nil, "", fmt.Errorf("returnsout: template manifest: %w", err)
	}
	want := ""
	for _, f := range man.Files {
		if f.Path == t.Path {
			want = f.SHA256
		}
	}
	if want == "" {
		return nil, "", fmt.Errorf("returnsout: template %s is not in the manifest", t.Path)
	}
	b, err := os.ReadFile(filepath.Join(g.cfg.TemplatesDir, filepath.FromSlash(t.Path)))
	if err != nil {
		return nil, "", fmt.Errorf("returnsout: template %s: %w", t.ID, err)
	}
	if got := sha256Hex(b); got != want {
		return nil, "", fmt.Errorf("returnsout: template %s does not match its manifest sha256", t.ID)
	}
	return b, want, nil
}

// fillTemplate runs the helper and returns the filled workbook.
func (g *Generator) fillTemplate(ctx context.Context, t tmplSpec, cells []cellVal, table *tableReq, preparedAt time.Time) ([]byte, string, error) {
	tmpl, sha, err := g.templateBytes(t)
	if err != nil {
		return nil, "", err
	}
	dir, err := os.MkdirTemp("", "records-returnsout-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	if preparedAt.IsZero() {
		preparedAt = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	req := map[string]any{"sheet": "", "prepared_at": preparedAt.UTC().Format("2006-01-02T15:04:05Z"), "cells": cells, "table": table}
	in, err := json.Marshal(req)
	if err != nil {
		return nil, "", err
	}
	for name, data := range map[string][]byte{"template_fill.py": fillHelper, "template.xlsx": tmpl, "request.json": in} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return nil, "", err
		}
	}
	python := g.cfg.Python
	if python == "" {
		python = "python3"
	}
	timeout := g.cfg.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", filepath.Join(dir, "template_fill.py"), dir)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "PYTHONDONTWRITEBYTECODE=1"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "No module named 'openpyxl'") {
			return nil, "", fmt.Errorf("returnsout: python3 with openpyxl is required to fill %s", t.ID)
		}
		return nil, "", fmt.Errorf("returnsout: filling %s: %w: %.600s", t.ID, err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "out.xlsx"))
	if err != nil {
		return nil, "", fmt.Errorf("returnsout: filling %s: no workbook produced", t.ID)
	}
	return b, sha, nil
}

// templateFile fills a template and adds it as an output file. A missing
// template configuration is reported as a warning; any other failure is an error.
func (c *run) templateFile(ctx context.Context, t tmplSpec, name, kind, variant, desc string, lines int, cells []cellVal, table *tableReq) error {
	data, sha, err := c.g.fillTemplate(ctx, t, cells, table, c.req.PreparedAt)
	if errors.Is(err, errNoTemplates) {
		c.datasetWarning("tmpl:"+t.ID, "RET_TEMPLATE_UNAVAILABLE", "template", "The owner's template "+t.ID+" is not configured in this build; only the other files were produced.", engineering(""))
		return nil
	}
	if err != nil {
		return err
	}
	if !c.seenParam["tmpl:"+t.ID] {
		c.seenParam["tmpl:"+t.ID] = true
		c.rule("template "+t.ID, "Owner template filled in place (header cells, member/slab rows from the first data row; rows inserted when needed). Values are text or exact numbers; no formulas.", templateProvenance(t, sha))
	}
	c.addFile(name, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", kind, variant, desc, lines, data)
	return nil
}

func periodText(period string) string {
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return period
	}
	return t.Format("January 2006")
}
