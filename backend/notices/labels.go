// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package notices

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

// LabelConfig is the wording of the notice labels (O-04 "F4 labels"): the
// library's origin label in the notice footer ("Text: Karma format of
// prescribed particulars; summary prepared by Karma (not an official
// abstract)"), the same label in a text status, and any wording to replace
// (for example "Unofficial translation – verify"). Defaults come from
// labels.v1.json and reproduce what printed before this was configurable.
type LabelConfig struct {
	// FooterOriginLabelPrint prints the origin label part of the notice footer
	// (default false: it is dropped, applicability and language stay).
	FooterOriginLabelPrint bool `json:"footer_origin_label_print"`
	// TextStatusOriginLabelPrint keeps the origin label in the text status of
	// the notice data and GENERATION_REPORT.csv (default false).
	TextStatusOriginLabelPrint bool `json:"text_status_origin_label_print"`
	// Replace maps wording to its replacement in the text status and the
	// notice footer; an empty replacement removes the wording.
	Replace map[string]string `json:"replace"`
}

//go:embed labels.v1.json
var labelsJSON []byte

var (
	labelMu  sync.RWMutex
	labelCfg = mustDefaultLabels()
)

func mustDefaultLabels() LabelConfig {
	c, err := ParseLabelConfig(labelsJSON, LabelConfig{})
	if err != nil {
		panic(fmt.Errorf("notices: labels.v1.json: %w", err))
	}
	return c
}

// ParseLabelConfig reads a label config over base: keys the JSON omits keep
// base's value.
func ParseLabelConfig(b []byte, base LabelConfig) (LabelConfig, error) {
	var raw struct {
		FooterOriginLabelPrint     *bool             `json:"footer_origin_label_print"`
		TextStatusOriginLabelPrint *bool             `json:"text_status_origin_label_print"`
		Replace                    map[string]string `json:"replace"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return base, err
	}
	out := base
	if raw.FooterOriginLabelPrint != nil {
		out.FooterOriginLabelPrint = *raw.FooterOriginLabelPrint
	}
	if raw.TextStatusOriginLabelPrint != nil {
		out.TextStatusOriginLabelPrint = *raw.TextStatusOriginLabelPrint
	}
	if raw.Replace != nil {
		out.Replace = raw.Replace
	}
	for k := range out.Replace {
		if strings.TrimSpace(k) == "" {
			return base, fmt.Errorf("replace: empty wording to replace")
		}
	}
	return out, nil
}

// LoadLabelConfigFile applies an override file over the defaults and makes it
// the active config. Called at start-up with RECORDS_NOTICE_LABELS_FILE.
func LoadLabelConfigFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	c, err := ParseLabelConfig(b, mustDefaultLabels())
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	SetLabelConfig(c)
	return nil
}

func init() {
	if p := os.Getenv("RECORDS_NOTICE_LABELS_FILE"); p != "" {
		if err := LoadLabelConfigFile(p); err != nil {
			panic(fmt.Errorf("notices: RECORDS_NOTICE_LABELS_FILE: %w", err))
		}
	}
}

// SetLabelConfig makes c the active label config.
func SetLabelConfig(c LabelConfig) {
	labelMu.Lock()
	labelCfg = c
	labelMu.Unlock()
}

// ActiveLabelConfig returns the active label config.
func ActiveLabelConfig() LabelConfig {
	labelMu.RLock()
	defer labelMu.RUnlock()
	return labelCfg
}

// DefaultLabelConfig is the shipped default (what prints today).
func DefaultLabelConfig() LabelConfig { return mustDefaultLabels() }

func (c LabelConfig) replace(s string) string {
	keys := make([]string, 0, len(c.Replace))
	for k := range c.Replace {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return len(keys[i]) > len(keys[j]) || len(keys[i]) == len(keys[j]) && keys[i] < keys[j]
	})
	for _, k := range keys {
		s = strings.ReplaceAll(s, k, c.Replace[k])
	}
	return s
}

// replaceInText applies Replace inside the <w:t> runs of a Word part.
func (c LabelConfig) replaceInText(s string) string {
	if len(c.Replace) == 0 {
		return s
	}
	return wTextRe.ReplaceAllStringFunc(s, func(m string) string {
		g := wTextRe.FindStringSubmatch(m)
		return g[1] + c.replace(g[2]) + g[3]
	})
}
