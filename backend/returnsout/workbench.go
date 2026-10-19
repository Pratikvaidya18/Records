// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package returnsout

// RET02 return workbench: annual and half-yearly returns prepared field by
// field from the owner's templates (Karma Returns Pack, formats/
// returns_karma_v0.9). The field schema (workbench_schema.v1.json) is read
// from the templates at build time by workbench_schema_gen.py and embedded
// here; the platform shows those fields, prefills them from workspace data
// and validates them, and FillWorkbench writes the user's final values into
// the owner's template with openpyxl (workbench_fill.py): every value is
// text (data_type "s"), never a formula.
//
// Prepared from your data; Records does not file returns.

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed workbench_schema.v1.json
var workbenchSchemaJSON []byte

//go:embed workbench_fill.py
var workbenchHelper []byte

// WBField is one entry cell of a form.
type WBField struct {
	ID             string `json:"id"`
	Cell           string `json:"cell"`
	Label          string `json:"label"`
	Line           string `json:"line"`
	Column         string `json:"column"`
	Section        string `json:"section"`
	Kind           string `json:"kind"` // text | number | date | year | yesno
	Required       bool   `json:"required"`
	OptionalReason string `json:"optional_reason,omitempty"`
	Hint           string `json:"hint,omitempty"`
	Group          string `json:"group,omitempty"`
	Mode           string `json:"mode,omitempty"`    // "inline": written after the printed text in its own cell
	Printed        string `json:"printed,omitempty"` // the printed text of an inline cell
}

// WBColumn is one column of a repeatable table.
type WBColumn struct {
	Col      int    `json:"col"`
	Letter   string `json:"letter"`
	Label    string `json:"label"`
	Kind     string `json:"kind"` // serial | text | number | date | yesno
	Required bool   `json:"required"`
}

// WBTable is a repeatable table filled from StartRow.
type WBTable struct {
	ID             string     `json:"id"`
	StartRow       int        `json:"start_row"`
	Capacity       int        `json:"capacity"`
	Title          string     `json:"title"`
	Section        string     `json:"section"`
	Columns        []WBColumn `json:"columns"`
	OptionalReason string     `json:"optional_reason,omitempty"`
}

// WBCheck is an arithmetic check between fields (Total = sum of parts).
type WBCheck struct {
	Kind  string   `json:"kind"`
	Total string   `json:"total"`
	Parts []string `json:"parts"`
}

// WBForm is one return form of the workbench.
type WBForm struct {
	ID                string    `json:"id"`
	Supported         bool      `json:"supported"`
	UnsupportedReason string    `json:"unsupported_reason"`
	Path              string    `json:"path"`
	SHA256            string    `json:"sha256"`
	Form              string    `json:"form"`
	Title             string    `json:"title"`
	Frequency         string    `json:"frequency"`
	FiledBy           string    `json:"filed_by"`
	PackRow           string    `json:"pack_row"`
	Reference         string    `json:"reference"`
	Applicable        string    `json:"applicable"`
	Due               string    `json:"due"`
	Mode              string    `json:"mode"`
	Status            string    `json:"status"`
	Fields            []WBField `json:"fields"`
	Tables            []WBTable `json:"tables"`
	Checks            []WBCheck `json:"checks"`
	Notes             []string  `json:"notes"`
}

type wbSchema struct {
	Version string   `json:"version"`
	Forms   []WBForm `json:"forms"`
}

var wbForms = func() map[string]WBForm {
	var s wbSchema
	if err := json.Unmarshal(workbenchSchemaJSON, &s); err != nil {
		panic("returnsout: workbench_schema.v1.json: " + err.Error())
	}
	m := map[string]WBForm{}
	for _, f := range s.Forms {
		m[f.ID] = f
	}
	return m
}()

// WorkbenchSchema is the embedded field schema (JSON) for the platform.
func (g *Generator) WorkbenchSchema() []byte { return workbenchSchemaJSON }

// WorkbenchForm returns one form of the schema.
func WorkbenchForm(id string) (WBForm, bool) { f, ok := wbForms[id]; return f, ok }

// WorkbenchFormIDs lists the forms in the schema, sorted.
func WorkbenchFormIDs() []string {
	out := make([]string, 0, len(wbForms))
	for id := range wbForms {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

var dotRun = regexp.MustCompile(`\s*(?:[.…]{3,}|…+|-{4,})\s*`)

// InlineText is the text written into an inline cell: the printed text with
// its first run of dots replaced by the value, or the value appended after
// a printed label that ends with a colon.
func InlineText(printed, value string) string {
	if loc := dotRun.FindStringIndex(printed); loc != nil {
		return strings.TrimSpace(printed[:loc[0]]) + " " + value + " " + strings.TrimSpace(dotRun.ReplaceAllString(printed[loc[1]:], " "))
	}
	return strings.TrimSpace(printed) + " " + value
}

type wbCell struct {
	Cell  string `json:"cell"`
	Value string `json:"value"`
}

type wbTableReq struct {
	StartRow int        `json:"start_row"`
	Columns  []int      `json:"columns"`
	Rows     [][]string `json:"rows"`
}

// WorkbenchCells turns field values and table rows into the helper's cell
// and table writes. Empty values leave the template cell as printed;
// serial columns left empty are numbered 1..n.
func WorkbenchCells(form WBForm, values map[string]string, tables map[string][][]string) ([]wbCell, []wbTableReq) {
	cells := []wbCell{}
	for _, f := range form.Fields {
		v := strings.TrimSpace(values[f.ID])
		if v == "" {
			continue
		}
		if f.Mode == "inline" {
			v = strings.TrimSpace(InlineText(f.Printed, v))
		}
		cells = append(cells, wbCell{Cell: f.Cell, Value: v})
	}
	var treq []wbTableReq
	for _, t := range form.Tables {
		rows := tables[t.ID]
		if len(rows) == 0 {
			continue
		}
		tr := wbTableReq{StartRow: t.StartRow}
		for _, c := range t.Columns {
			tr.Columns = append(tr.Columns, c.Col)
		}
		for i, row := range rows {
			out := make([]string, len(t.Columns))
			for j, c := range t.Columns {
				if j < len(row) {
					out[j] = strings.TrimSpace(row[j])
				}
				if c.Kind == "serial" && out[j] == "" {
					out[j] = strconv.Itoa(i + 1)
				}
			}
			tr.Rows = append(tr.Rows, out)
		}
		treq = append(treq, tr)
	}
	return cells, treq
}

// FillWorkbench writes the values into the owner's template of formID and
// returns the workbook and the template's sha256. The template must match
// both its manifest entry and the schema it was read into.
func (g *Generator) FillWorkbench(ctx context.Context, formID string, values map[string]string, tables map[string][][]string, preparedAt time.Time) ([]byte, string, error) {
	form, ok := wbForms[formID]
	if !ok {
		return nil, "", fmt.Errorf("returnsout: unknown workbench form %q", formID)
	}
	if !form.Supported {
		return nil, "", fmt.Errorf("returnsout: %s cannot be filled: %s", formID, form.UnsupportedReason)
	}
	tmpl, sha, err := g.templateBytes(tmplSpec{ID: form.ID, Path: form.Path, Title: form.Title})
	if errors.Is(err, errNoTemplates) {
		return nil, "", ErrTemplatesUnavailable
	}
	if err != nil {
		return nil, "", err
	}
	if sha != form.SHA256 {
		return nil, "", fmt.Errorf("returnsout: template %s changed since the workbench schema was built; rebuild it with workbench_schema_gen.py", formID)
	}
	cells, treq := WorkbenchCells(form, values, tables)
	if preparedAt.IsZero() {
		preparedAt = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	in, err := json.Marshal(map[string]any{"prepared_at": preparedAt.UTC().Format("2006-01-02T15:04:05Z"), "cells": cells, "tables": treq})
	if err != nil {
		return nil, "", err
	}
	out, err := g.runHelper(ctx, workbenchHelper, "workbench_fill.py", tmpl, in, formID)
	return out, sha, err
}

// ErrTemplatesUnavailable: the owner templates are not configured in this build.
var ErrTemplatesUnavailable = errors.New("returnsout: owner templates are not configured in this build")

func (g *Generator) runHelper(ctx context.Context, helper []byte, name string, tmpl, req []byte, what string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "records-workbench-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for n, data := range map[string][]byte{name: helper, "template.xlsx": tmpl, "request.json": req} {
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o600); err != nil {
			return nil, err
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
	cmd := exec.CommandContext(ctx, python, "-I", filepath.Join(dir, name), dir)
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
			return nil, fmt.Errorf("returnsout: python3 with openpyxl is required to fill %s", what)
		}
		return nil, fmt.Errorf("returnsout: filling %s: %w: %.600s", what, err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "out.xlsx"))
	if err != nil {
		return nil, fmt.Errorf("returnsout: filling %s: no workbook produced", what)
	}
	return b, nil
}

//go:embed returns_reference.v1.json
var returnsReferenceJSON []byte

// ReturnsReference is the owner's returns universe and logic (Engine
// Repository RETURNS_MASTER / RETURNS_LOGIC and the PanIndia Returns Universe
// checklists), encoded by tools/returns_reference/convert_reference.py.
// Provenance: owner_supplied_unverified.
func (g *Generator) ReturnsReference() []byte { return returnsReferenceJSON }
