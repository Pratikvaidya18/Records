package workforce

import "strings"

// EmployeeIndex finds an employee master record by employee code within the
// client (legal entity) of the place the record is for. Codes such as "001"
// repeat across a consultant's clients, so a code alone is not an identity:
// a pay row of one client never matches another client's employee.
//
// A place is known by its location id, or by its name when no other
// location of the organisation shares that name. An employee's client is
// the client of their location; it is unknown when the location is blank,
// not one of the organisation's, or not yet in a client (blank entity id,
// which older data reads as the default client).
type EmployeeIndex struct {
	byCode   map[string][]*Employee
	entityOf map[string]string // location id, or lower-case unique name -> entity id
}

// NewEmployeeIndex indexes emps; locs are the organisation's locations.
func NewEmployeeIndex(emps []Employee, locs []Location) *EmployeeIndex {
	x := &EmployeeIndex{byCode: map[string][]*Employee{}, entityOf: map[string]string{}}
	names := map[string]map[string]bool{}
	for _, l := range locs {
		if l.EntityID == "" {
			continue
		}
		if l.ID != "" {
			x.entityOf[l.ID] = l.EntityID
		}
		if n := strings.ToLower(strings.TrimSpace(l.Name)); n != "" {
			if names[n] == nil {
				names[n] = map[string]bool{}
			}
			names[n][l.EntityID] = true
		}
	}
	for n, ents := range names {
		if _, isID := x.entityOf[n]; isID || len(ents) != 1 {
			continue // a name two clients share does not tell the client
		}
		for e := range ents {
			x.entityOf[n] = e
		}
	}
	for i := range emps {
		if c := emps[i].Code; c != "" {
			x.byCode[c] = append(x.byCode[c], &emps[i])
		}
	}
	return x
}

// ClientOf returns the client (entity id) of a place, and whether it is known.
func (x *EmployeeIndex) ClientOf(location string) (string, bool) {
	location = strings.TrimSpace(location)
	if location == "" {
		return "", false
	}
	if e, ok := x.entityOf[location]; ok {
		return e, true
	}
	e, ok := x.entityOf[strings.ToLower(location)]
	return e, ok
}

// Find returns the employee with code for a record at location, or nil.
// Employees of another known client are never returned. Among the rest it
// prefers the same location, then the same client. When the record's client
// is unknown and the code belongs to people of different clients, it returns
// nil rather than guess.
func (x *EmployeeIndex) Find(code, location string) *Employee {
	cands := x.byCode[code]
	if len(cands) == 0 {
		return nil
	}
	if len(cands) == 1 {
		e := cands[0]
		if rc, ok := x.ClientOf(location); ok {
			if ec, known := x.ClientOf(e.LocationID); known && ec != rc {
				return nil
			}
		}
		return e
	}
	rc, rKnown := x.ClientOf(location)
	var same, client, unknown []*Employee
	clients := map[string]bool{}
	for _, e := range cands {
		ec, known := x.ClientOf(e.LocationID)
		if rKnown && known && ec != rc {
			continue
		}
		if known {
			clients[ec] = true
		}
		switch {
		case strings.TrimSpace(e.LocationID) == strings.TrimSpace(location):
			same = append(same, e)
		case known:
			client = append(client, e)
		default:
			unknown = append(unknown, e)
		}
	}
	switch {
	case len(same) > 0:
		return same[0]
	case !rKnown && len(clients) > 1:
		return nil
	case len(client) > 0:
		return client[0]
	case len(unknown) > 0:
		return unknown[0]
	}
	return nil
}

// SameClient reports whether an employee may appear on a register or return
// of a place: not when both clients are known and differ.
func (x *EmployeeIndex) SameClient(e Employee, location string) bool {
	rc, ok := x.ClientOf(location)
	if !ok {
		return true
	}
	ec, known := x.ClientOf(e.LocationID)
	return !known || ec == rc
}
