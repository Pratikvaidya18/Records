// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The platform state (fileState) as entity rows. Every map of the state
// becomes one row per entry: top-level maps under their JSON name
// ("users", "bundles"), maps inside a workstream's section under
// "<section>.<field>" ("service.cases", "gov.layouts"). Other values are one
// row each under key "". The decomposition is derived from the Go types by
// reflection, so a workstream adding a map to its state needs no storage
// change; JSON round trip guarantees the rebuilt state equals the saved one.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

type statePlan struct {
	top map[string]reflect.Kind            // top-level json name → kind
	sub map[string]map[string]reflect.Kind // struct section → field json name → kind
}

var fileStatePlan = buildStatePlan()

func jsonName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "-" || !f.IsExported() {
		return ""
	}
	n := strings.Split(tag, ",")[0]
	if n == "" {
		n = f.Name
	}
	return n
}

func buildStatePlan() statePlan {
	p := statePlan{top: map[string]reflect.Kind{}, sub: map[string]map[string]reflect.Kind{}}
	t := reflect.TypeOf(fileState{})
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		n := jsonName(f)
		if n == "" {
			continue
		}
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		p.top[n] = ft.Kind()
		if ft.Kind() == reflect.Struct {
			m := map[string]reflect.Kind{}
			for j := 0; j < ft.NumField(); j++ {
				sf := ft.Field(j)
				if sn := jsonName(sf); sn != "" && !sf.Anonymous {
					k := sf.Type.Kind()
					if k == reflect.Pointer {
						k = sf.Type.Elem().Kind()
					}
					m[sn] = k
				}
			}
			p.sub[n] = m
		}
	}
	return p
}

// stateRows decomposes the state into rows keyed "section\x00key".
func stateRows(st *fileState) (map[string]pgRow, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, err
	}
	out := map[string]pgRow{}
	add := func(section, key string, body json.RawMessage) {
		org := jsonOrg(body)
		if org == "" && strings.HasPrefix(key, "org_") {
			org = strings.SplitN(key, "|", 2)[0]
		}
		out[section+"\x00"+key] = pgRow{section: section, key: key, org: org, body: body, sha: sha256Hex(body)}
	}
	addMap := func(section string, body json.RawMessage) error {
		if string(body) == "null" {
			add(section, "", body)
			return nil
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(body, &m); err != nil {
			return fmt.Errorf("state %s: %w", section, err)
		}
		// an empty map is kept as a marker row so it round-trips as {}
		add(section, "", json.RawMessage(`{}`))
		for k, v := range m {
			if k == "" {
				return fmt.Errorf("state %s: empty map key", section)
			}
			add(section, k, v)
		}
		return nil
	}
	for name, body := range top {
		switch fileStatePlan.top[name] {
		case reflect.Map:
			if err := addMap(name, body); err != nil {
				return nil, err
			}
		case reflect.Struct:
			if string(body) == "null" {
				add(name, "", body)
				continue
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(body, &fields); err != nil {
				return nil, fmt.Errorf("state %s: %w", name, err)
			}
			for fn, fb := range fields {
				sec := name + "." + fn
				if fileStatePlan.sub[name][fn] == reflect.Map {
					if err := addMap(sec, fb); err != nil {
						return nil, err
					}
				} else {
					add(sec, "", fb)
				}
			}
		default:
			add(name, "", body)
		}
	}
	return out, nil
}

// stateFromRows rebuilds the state JSON from rows and decodes it.
func stateFromRows(rows []pgRow, st *fileState) error {
	type node struct {
		self json.RawMessage
		kids map[string]json.RawMessage
	}
	secs := map[string]*node{}
	for _, r := range rows {
		n := secs[r.section]
		if n == nil {
			n = &node{kids: map[string]json.RawMessage{}}
			secs[r.section] = n
		}
		if r.key == "" {
			n.self = r.body
		} else {
			n.kids[r.key] = r.body
		}
	}
	value := func(sec string, isMap bool) (json.RawMessage, error) {
		n := secs[sec]
		if !isMap {
			return n.self, nil
		}
		if string(n.self) == "null" && len(n.kids) == 0 {
			return n.self, nil
		}
		return json.Marshal(n.kids)
	}
	top := map[string]json.RawMessage{}
	structs := map[string]map[string]json.RawMessage{}
	names := make([]string, 0, len(secs))
	for s := range secs {
		names = append(names, s)
	}
	sort.Strings(names)
	for _, sec := range names {
		head, field, nested := strings.Cut(sec, ".")
		if !nested {
			v, err := value(sec, fileStatePlan.top[head] == reflect.Map)
			if err != nil {
				return err
			}
			top[head] = v
			continue
		}
		if structs[head] == nil {
			structs[head] = map[string]json.RawMessage{}
		}
		v, err := value(sec, fileStatePlan.sub[head][field] == reflect.Map)
		if err != nil {
			return err
		}
		structs[head][field] = v
	}
	for head, fields := range structs {
		b, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		top[head] = b
	}
	b, err := json.Marshal(top)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, st)
}

// openPGFileStore loads the state of fs's namespace from PostgreSQL.
func openPGFileStore(fs *FileStore, pg *pgDocs) (*FileStore, error) {
	rows, err := pg.loadEntities()
	if err != nil {
		return nil, fmt.Errorf("platform: load state from postgres: %w", err)
	}
	fs.pg, fs.saved = pg, map[string]string{}
	if len(rows) == 0 {
		fs.st.Version = 1
	} else if err := stateFromRows(rows, &fs.st); err != nil {
		return nil, fmt.Errorf("platform: rebuild state from postgres: %w", err)
	}
	for _, r := range rows {
		fs.saved[r.section+"\x00"+r.key] = r.sha
	}
	fs.initMaps()
	return fs, nil
}

// persistPG writes the rows that changed since the last save, in one
// transaction. Caller holds f.mu (write).
func (f *FileStore) persistPG() error {
	rows, err := stateRows(&f.st)
	if err != nil {
		return err
	}
	var up []pgRow
	for k, r := range rows {
		if f.saved[k] != r.sha {
			up = append(up, r)
		}
	}
	var del [][2]string
	for k := range f.saved {
		if _, ok := rows[k]; !ok {
			sec, key, _ := strings.Cut(k, "\x00")
			del = append(del, [2]string{sec, key})
		}
	}
	if err := f.pg.saveEntities(up, del); err != nil {
		return fmt.Errorf("platform: save state to postgres: %w", err)
	}
	for _, r := range up {
		f.saved[r.section+"\x00"+r.key] = r.sha
	}
	for _, k := range del {
		delete(f.saved, k[0]+"\x00"+k[1])
	}
	return nil
}
