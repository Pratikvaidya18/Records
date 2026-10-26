// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package contract checks a service against its committed OpenAPI spec: the
// spec lists exactly the operations the service serves, and responses
// conform to the response schemas (the JSON Schema subset the specs use:
// type, required, properties, additionalProperties, items, enum, nullable,
// $ref to components.schemas).
package contract

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"interim-registers/svc"
)

// Spec is a parsed OpenAPI document.
type Spec struct {
	raw map[string]any
}

// Parse reads an OpenAPI 3 JSON document.
func Parse(b []byte) (*Spec, error) {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if v, _ := m["openapi"].(string); !strings.HasPrefix(v, "3.") {
		return nil, fmt.Errorf("not an OpenAPI 3 document")
	}
	return &Spec{raw: m}, nil
}

func (s *Spec) paths() map[string]any {
	p, _ := s.raw["paths"].(map[string]any)
	return p
}

// Routes lists "METHOD path" of the spec.
func (s *Spec) Routes() []string {
	var out []string
	for p, v := range s.paths() {
		for m := range v.(map[string]any) {
			switch m {
			case "get", "post", "put", "patch", "delete":
				out = append(out, strings.ToUpper(m)+" "+p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// ServiceRoutes lists the routes a service serves.
func ServiceRoutes(s *svc.Service) []string {
	base := "/svc/" + s.Name + "/" + s.Version
	out := []string{"GET " + base + "/openapi.json"}
	async := false
	for _, op := range s.Ops {
		out = append(out, "POST "+base+"/"+op.Name)
		async = async || op.Async
	}
	if async {
		out = append(out, "POST "+base+"/jobs", "GET "+base+"/jobs/{id}")
	}
	sort.Strings(out)
	return out
}

// CheckRoutes reports routes served but not specified, and specified but not served.
func CheckRoutes(spec *Spec, s *svc.Service) []string {
	have := map[string]bool{}
	for _, r := range ServiceRoutes(s) {
		have[r] = true
	}
	var probs []string
	for _, r := range spec.Routes() {
		if !have[r] {
			probs = append(probs, "specified but not served: "+r)
		}
		delete(have, r)
	}
	for r := range have {
		probs = append(probs, "served but not specified: "+r)
	}
	sort.Strings(probs)
	return probs
}

// ValidateResponse checks body against the schema of method path status.
func (s *Spec) ValidateResponse(method, path string, status int, body []byte) error {
	op, _ := s.paths()[path].(map[string]any)[strings.ToLower(method)].(map[string]any)
	if op == nil {
		return fmt.Errorf("%s %s is not in the spec", method, path)
	}
	resps, _ := op["responses"].(map[string]any)
	r, _ := resps[strconv.Itoa(status)].(map[string]any)
	if r == nil {
		r, _ = resps["default"].(map[string]any)
	}
	if r == nil {
		return fmt.Errorf("%s %s: status %d is not specified", method, path, status)
	}
	if r2, ok := s.resolve(r); ok {
		r = r2
	}
	content, _ := r["content"].(map[string]any)
	media, _ := content["application/json"].(map[string]any)
	schema, _ := media["schema"].(map[string]any)
	if schema == nil {
		return nil
	}
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return fmt.Errorf("response is not JSON: %v", err)
	}
	return s.validate(schema, v, "$")
}

func (s *Spec) resolve(m map[string]any) (map[string]any, bool) {
	ref, _ := m["$ref"].(string)
	if ref == "" {
		return m, false
	}
	parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
	var cur any = s.raw
	for _, p := range parts {
		cm, _ := cur.(map[string]any)
		cur = cm[p]
	}
	out, _ := cur.(map[string]any)
	return out, true
}

func (s *Spec) validate(schema map[string]any, v any, at string) error {
	for {
		r, ok := s.resolve(schema)
		if !ok {
			break
		}
		if r == nil {
			return fmt.Errorf("%s: unresolved $ref", at)
		}
		schema = r
	}
	if v == nil {
		if n, _ := schema["nullable"].(bool); n {
			return nil
		}
	}
	if enum, ok := schema["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			if e == v {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("%s: %v is not one of %v", at, v, enum)
		}
	}
	switch t, _ := schema["type"].(string); t {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: expected an object", at)
		}
		props, _ := schema["properties"].(map[string]any)
		req, _ := schema["required"].([]any)
		for _, r := range req {
			if _, ok := m[r.(string)]; !ok {
				return fmt.Errorf("%s: required property %q is missing", at, r)
			}
		}
		addl, hasAddl := schema["additionalProperties"]
		for k, x := range m {
			ps, ok := props[k].(map[string]any)
			switch {
			case ok:
				if err := s.validate(ps, x, at+"."+k); err != nil {
					return err
				}
			case hasAddl && addl == false:
				return fmt.Errorf("%s: property %q is not in the schema", at, k)
			case hasAddl:
				if am, ok := addl.(map[string]any); ok {
					if err := s.validate(am, x, at+"."+k); err != nil {
						return err
					}
				}
			}
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fmt.Errorf("%s: expected an array", at)
		}
		if items, ok := schema["items"].(map[string]any); ok {
			for i, x := range a {
				if err := s.validate(items, x, fmt.Sprintf("%s[%d]", at, i)); err != nil {
					return err
				}
			}
		}
	case "string":
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%s: expected a string", at)
		}
	case "integer":
		f, ok := v.(float64)
		if !ok || f != float64(int64(f)) {
			return fmt.Errorf("%s: expected an integer", at)
		}
	case "number":
		if _, ok := v.(float64); !ok {
			return fmt.Errorf("%s: expected a number", at)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("%s: expected a boolean", at)
		}
	}
	return nil
}
