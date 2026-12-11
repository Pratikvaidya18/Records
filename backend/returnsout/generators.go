package returnsout

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// The table of generated returns (rule key → format, generator kind, state,
// period labels) is data in generators.v1.json rather than a Go switch, so
// pointing another state's rule key at an existing generator is a data edit.

//go:embed generators.v1.json
var generatorsJSON []byte

// GeneratorSpec is one row of generators.v1.json.
type GeneratorSpec struct {
	RuleKey string `json:"rule_key"`
	Format  string `json:"format"`
	Kind    string `json:"kind"` // ecr | esic | lwf | pt
	State   string `json:"state,omitempty"`
	// PeriodLabels names a return period by its month ("06", "12"); the
	// year is appended. Other months use the plain period text.
	PeriodLabels map[string]string `json:"period_labels,omitempty"`
}

var generatorKinds = map[string]bool{"ecr": true, "esic": true, "lwf": true, "pt": true}

// ParseGenerators reads and checks a generators table.
func ParseGenerators(b []byte) (map[string]GeneratorSpec, error) {
	var t struct {
		Version    int             `json:"version"`
		Note       string          `json:"note"`
		Generators []GeneratorSpec `json:"generators"`
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, fmt.Errorf("returnsout: generators: %w", err)
	}
	if t.Version != 1 || len(t.Generators) == 0 {
		return nil, fmt.Errorf("returnsout: generators: version 1 with rows required")
	}
	out := map[string]GeneratorSpec{}
	for _, g := range t.Generators {
		if g.RuleKey == "" || g.Format == "" || !generatorKinds[g.Kind] {
			return nil, fmt.Errorf("returnsout: generators: bad row %+v", g)
		}
		if (g.Kind == "lwf" || g.Kind == "pt") && g.State == "" {
			return nil, fmt.Errorf("returnsout: generators: %s needs a state", g.RuleKey)
		}
		if _, dup := out[g.RuleKey]; dup {
			return nil, fmt.Errorf("returnsout: generators: %s listed twice", g.RuleKey)
		}
		out[g.RuleKey] = g
	}
	return out, nil
}

// generatorByRule is the embedded table.
var generatorByRule = func() map[string]GeneratorSpec {
	m, err := ParseGenerators(generatorsJSON)
	if err != nil {
		panic(err)
	}
	return m
}()
