// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Holiday calendar (Settings → Holiday calendar). An organisation enters
// its holidays itself, one by one or by importing the Excel template or an
// .ics file, and the notices of each location use them.
//
// Layers. An entry belongs to the tenant and to one scope level:
//
//	global        every location of the tenant
//	state         every location in that state (Records state name)
//	client        every location of that client (legal entity)
//	establishment that one location
//
// The calendar of one location for one year is every entry that reaches it,
// and for one date the most specific level present wins (an establishment
// entry replaces a state entry on the same day).
//
// No year is written in code. The year comes from the notice data
// (calendar_year, else the notice date) or the period being prepared. The
// notices pack's per-year files are seed data: they are read for a year the
// organisation has not configured at all, and can be imported once (source
// "seed"). A year with neither gives the advisory gap "holiday calendar for
// <year> not configured"; nothing falls back to another year.
//
// Storage. With Postgres the entries are rows of
// records.holiday_calendar_entry (storage/holidays.sql, forced row security
// on records.tenant). Without a database (development, unit tests) they are
// kept in DataDir/holidays/holiday_calendar.json.
//
// Access is granular UAM: holiday_calendar.read and holiday_calendar.manage
// (defaults per role in holiday_calendar_access.v1.json; a person's ticks on
// the HOL01 / hol.manage rows override them). No handler checks a role id.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"interim-registers/notices"
	"interim-registers/workforce"
)

// HolidayEntry is one configured holiday.
type HolidayEntry struct {
	ID         string    `json:"id"`
	OrgID      string    `json:"org_id"`
	Scope      string    `json:"scope"`                 // global | state | client | establishment
	State      string    `json:"state,omitempty"`       // scope state
	ClientID   string    `json:"client_id,omitempty"`   // scope client: entity id
	LocationID string    `json:"location_id,omitempty"` // scope establishment
	Date       string    `json:"date"`                  // YYYY-MM-DD
	Name       string    `json:"name"`
	Type       string    `json:"type"`   // national | state | festival | local | restricted
	Source     string    `json:"source"` // manual | xlsx | ics | seed
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

var (
	holidayScopes  = []string{"global", "state", "client", "establishment"}
	holidayTypes   = []string{"national", "state", "festival", "local", "restricted"}
	holidaySources = []string{"manual", "xlsx", "ics", "seed"}
)

// holidayScopeRank orders the layers: higher wins on the same date.
var holidayScopeRank = map[string]int{"global": 0, "state": 1, "client": 2, "establishment": 3}

func (e HolidayEntry) year() int {
	y, _ := strconv.Atoi(e.Date[:4])
	return y
}

// dupKey identifies an entry for duplicate checks (the table's unique index).
func (e HolidayEntry) dupKey() string {
	return strings.Join([]string{e.Scope, strings.ToLower(e.State), e.ClientID, e.LocationID, e.Date, strings.ToLower(strings.TrimSpace(e.Name))}, "|")
}

type holidayFilter struct {
	Year       int
	State      string
	Scope      string
	Type       string
	ClientID   string
	LocationID string
	Q          string
}

func (f holidayFilter) match(e HolidayEntry) bool {
	if f.Year != 0 && e.year() != f.Year {
		return false
	}
	if f.State != "" && !strings.EqualFold(e.State, f.State) {
		return false
	}
	if f.Scope != "" && e.Scope != f.Scope {
		return false
	}
	if f.Type != "" && e.Type != f.Type {
		return false
	}
	if f.ClientID != "" && e.ClientID != f.ClientID {
		return false
	}
	if f.LocationID != "" && e.LocationID != f.LocationID {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(f.Q)); q != "" && !strings.Contains(strings.ToLower(e.Name), q) {
		return false
	}
	return true
}

// holidayStore persists entries. Every call is scoped to one tenant.
// insert saves all or none and returns ErrConflict when one duplicates a
// saved entry; update returns ErrConflict the same way.
type holidayStore interface {
	list(ctx context.Context, orgID string, f holidayFilter) ([]HolidayEntry, error)
	years(ctx context.Context, orgID string) ([]int, error)
	get(ctx context.Context, orgID, id string) (HolidayEntry, error)
	insert(ctx context.Context, org workforce.Org, es []HolidayEntry) error
	update(ctx context.Context, e HolidayEntry) error
	remove(ctx context.Context, orgID, id string) error
	kind() string
}

func sortHolidays(es []HolidayEntry) {
	sort.SliceStable(es, func(i, j int) bool {
		a, b := es[i], es[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Scope != b.Scope {
			return holidayScopeRank[a.Scope] < holidayScopeRank[b.Scope]
		}
		if a.State != b.State {
			return a.State < b.State
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
}

// ---------- file store (no database) ----------

type holidayFileStore struct {
	mu   sync.Mutex
	path string
	st   map[string]map[string]HolidayEntry // org → id → entry
}

func openHolidayFileStore(dir string) (*holidayFileStore, error) {
	p := filepath.Join(dir, "holidays", "holiday_calendar.json")
	h := &holidayFileStore{path: p, st: map[string]map[string]HolidayEntry{}}
	b, err := os.ReadFile(p)
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &h.st); err != nil {
			return nil, fmt.Errorf("platform: corrupt %s: %w", p, err)
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, err
	}
	return h, nil
}

func (h *holidayFileStore) kind() string { return "file" }

func (h *holidayFileStore) save() error {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(h.st)
	if err != nil {
		return err
	}
	return writeFileAtomic(h.path, b)
}

func (h *holidayFileStore) list(_ context.Context, orgID string, f holidayFilter) ([]HolidayEntry, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []HolidayEntry
	for _, e := range h.st[orgID] {
		if f.match(e) {
			out = append(out, e)
		}
	}
	sortHolidays(out)
	return out, nil
}

func (h *holidayFileStore) years(_ context.Context, orgID string) ([]int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := map[int]bool{}
	for _, e := range h.st[orgID] {
		seen[e.year()] = true
	}
	return sortedYears(seen), nil
}

func (h *holidayFileStore) get(_ context.Context, orgID, id string) (HolidayEntry, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e, ok := h.st[orgID][id]
	if !ok {
		return HolidayEntry{}, ErrNotFound
	}
	return e, nil
}

func (h *holidayFileStore) insert(_ context.Context, org workforce.Org, es []HolidayEntry) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.st[org.ID]
	if m == nil {
		m = map[string]HolidayEntry{}
	}
	keys := map[string]bool{}
	for _, e := range m {
		keys[e.dupKey()] = true
	}
	for _, e := range es {
		if keys[e.dupKey()] {
			return ErrConflict
		}
		keys[e.dupKey()] = true
	}
	prev := h.st[org.ID]
	next := map[string]HolidayEntry{}
	for k, v := range m {
		next[k] = v
	}
	for _, e := range es {
		next[e.ID] = e
	}
	h.st[org.ID] = next
	if err := h.save(); err != nil {
		h.st[org.ID] = prev
		return err
	}
	return nil
}

func (h *holidayFileStore) update(_ context.Context, e HolidayEntry) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.st[e.OrgID]
	old, ok := m[e.ID]
	if !ok {
		return ErrNotFound
	}
	for id, x := range m {
		if id != e.ID && x.dupKey() == e.dupKey() {
			return ErrConflict
		}
	}
	m[e.ID] = e
	if err := h.save(); err != nil {
		m[e.ID] = old
		return err
	}
	return nil
}

func (h *holidayFileStore) remove(_ context.Context, orgID, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.st[orgID]
	old, ok := m[id]
	if !ok {
		return ErrNotFound
	}
	delete(m, id)
	if err := h.save(); err != nil {
		m[id] = old
		return err
	}
	return nil
}

func sortedYears(seen map[int]bool) []int {
	out := []int{}
	for y := range seen {
		out = append(out, y)
	}
	sort.Ints(out)
	return out
}

// ---------- Postgres store ----------

type holidayPgStore struct{ pool *pgxpool.Pool }

func (h *holidayPgStore) kind() string { return "postgres" }

const holidayCols = `id, scope_level, coalesce(state, ''), coalesce(client_id, ''), coalesce(location_id, ''), to_char(holiday_date, 'YYYY-MM-DD'), name, holiday_type, source, created_by, created_at, updated_at`

func (h *holidayPgStore) tx(ctx context.Context, orgID string, fn func(pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, sqlSetConfig, "records.tenant", orgID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func scanHoliday(orgID string, row pgx.Row) (HolidayEntry, error) {
	e := HolidayEntry{OrgID: orgID}
	err := row.Scan(&e.ID, &e.Scope, &e.State, &e.ClientID, &e.LocationID, &e.Date, &e.Name, &e.Type, &e.Source, &e.CreatedBy, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

func (h *holidayPgStore) list(ctx context.Context, orgID string, f holidayFilter) ([]HolidayEntry, error) {
	var out []HolidayEntry
	err := h.tx(ctx, orgID, func(tx pgx.Tx) error {
		q := `SELECT ` + holidayCols + ` FROM records.holiday_calendar_entry WHERE tenant_id = $1`
		args := []any{orgID}
		if f.Year != 0 {
			args = append(args, fmt.Sprintf("%04d-01-01", f.Year), fmt.Sprintf("%04d-01-01", f.Year+1))
			q += fmt.Sprintf(` AND holiday_date >= $%d::date AND holiday_date < $%d::date`, len(args)-1, len(args))
		}
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e, err := scanHoliday(orgID, rows)
			if err != nil {
				return err
			}
			if f.match(e) {
				out = append(out, e)
			}
		}
		return rows.Err()
	})
	sortHolidays(out)
	return out, err
}

func (h *holidayPgStore) years(ctx context.Context, orgID string) ([]int, error) {
	seen := map[int]bool{}
	err := h.tx(ctx, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT extract(year FROM holiday_date)::int FROM records.holiday_calendar_entry WHERE tenant_id = $1`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var y int
			if err := rows.Scan(&y); err != nil {
				return err
			}
			seen[y] = true
		}
		return rows.Err()
	})
	return sortedYears(seen), err
}

func (h *holidayPgStore) get(ctx context.Context, orgID, id string) (HolidayEntry, error) {
	var e HolidayEntry
	err := h.tx(ctx, orgID, func(tx pgx.Tx) error {
		var err error
		e, err = scanHoliday(orgID, tx.QueryRow(ctx, `SELECT `+holidayCols+` FROM records.holiday_calendar_entry WHERE tenant_id = $1 AND id = $2`, orgID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return e, err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func uniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func (h *holidayPgStore) insert(ctx context.Context, org workforce.Org, es []HolidayEntry) error {
	err := h.tx(ctx, org.ID, func(tx pgx.Tx) error {
		kind := org.Kind
		if !tenantKindOK(kind) {
			kind = "company"
		}
		if err := ensureTenant(ctx, tx, org.ID, org.Name, kind, false); err != nil {
			return err
		}
		for _, e := range es {
			if _, err := tx.Exec(ctx, `INSERT INTO records.holiday_calendar_entry
 (tenant_id, id, scope_level, state, client_id, location_id, holiday_date, name, holiday_type, source, created_by, created_at, updated_at)
 VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10, $11, $12, $13)`,
				org.ID, e.ID, e.Scope, nullable(e.State), nullable(e.ClientID), nullable(e.LocationID), e.Date, e.Name, e.Type, e.Source, e.CreatedBy, e.CreatedAt, e.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
	if uniqueViolation(err) {
		return ErrConflict
	}
	return err
}

func (h *holidayPgStore) update(ctx context.Context, e HolidayEntry) error {
	err := h.tx(ctx, e.OrgID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE records.holiday_calendar_entry SET scope_level = $3, state = $4, client_id = $5, location_id = $6,
 holiday_date = $7::date, name = $8, holiday_type = $9, updated_at = $10 WHERE tenant_id = $1 AND id = $2`,
			e.OrgID, e.ID, e.Scope, nullable(e.State), nullable(e.ClientID), nullable(e.LocationID), e.Date, e.Name, e.Type, e.UpdatedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if uniqueViolation(err) {
		return ErrConflict
	}
	return err
}

func (h *holidayPgStore) remove(ctx context.Context, orgID, id string) error {
	return h.tx(ctx, orgID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM records.holiday_calendar_entry WHERE tenant_id = $1 AND id = $2`, orgID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ---------- runtime ----------

type holidayHolder struct {
	once  sync.Once
	store holidayStore
	err   error
	// a short per-tenant, per-year cache for notices of many locations
	mu    sync.Mutex
	cache map[string]holidayCacheEntry
}

type holidayCacheEntry struct {
	at      time.Time
	entries []HolidayEntry
}

const holidayCacheTTL = 30 * time.Second

func (s *Server) holidayStore() (holidayStore, *apiError) {
	h := &s.holidays
	h.once.Do(func() {
		if fs, ok := s.repo.(*FileStore); ok {
			if pool, ok := fs.journalPool(); ok {
				var present bool
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := pool.QueryRow(ctx, `SELECT to_regclass('records.holiday_calendar_entry') IS NOT NULL`).Scan(&present); err != nil {
					h.err = err
					return
				}
				if !present {
					h.err = errors.New("records.holiday_calendar_entry is missing: load storage/holidays.sql")
					return
				}
				h.store = &holidayPgStore{pool: pool}
				return
			}
		}
		h.store, h.err = openHolidayFileStore(s.cfg.DataDir)
	})
	if h.err != nil {
		log.Printf("platform: holiday calendar store: %v", h.err)
		return nil, storageErr(h.err)
	}
	return h.store, nil
}

func (s *Server) holidayChanged(orgID string) {
	h := &s.holidays
	h.mu.Lock()
	defer h.mu.Unlock()
	for k := range h.cache {
		if strings.HasPrefix(k, orgID+"|") {
			delete(h.cache, k)
		}
	}
}

func (s *Server) holidayYearEntries(ctx context.Context, orgID string, year int) ([]HolidayEntry, error) {
	key := orgID + "|" + strconv.Itoa(year)
	h := &s.holidays
	h.mu.Lock()
	if c, ok := h.cache[key]; ok && time.Since(c.at) < holidayCacheTTL {
		h.mu.Unlock()
		return c.entries, nil
	}
	h.mu.Unlock()
	st, e := s.holidayStore()
	if e != nil {
		return nil, e
	}
	es, err := st.list(ctx, orgID, holidayFilter{Year: year})
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	if h.cache == nil {
		h.cache = map[string]holidayCacheEntry{}
	}
	h.cache[key] = holidayCacheEntry{at: time.Now(), entries: es}
	h.mu.Unlock()
	return es, nil
}

// ---------- layering ----------

// effectiveHoliday is one holiday of a location's calendar with the entry
// (and layer) it came from.
type effectiveHoliday struct {
	Date    string `json:"date"`
	Day     string `json:"day"`
	Holiday string `json:"holiday"`
	Type    string `json:"type,omitempty"`
	Scope   string `json:"scope"`
	EntryID string `json:"entry_id,omitempty"`
}

// holidayCalendarInfo says where a location's calendar for a year came from.
type holidayCalendarInfo struct {
	Year     int                `json:"year"`
	Source   string             `json:"source"` // settings | pack | none
	Label    string             `json:"label"`
	Gap      string             `json:"gap,omitempty"`
	Holidays []effectiveHoliday `json:"holidays"`
}

func holidaySameState(a, b string) bool {
	ca, ok1 := canonicalState(a)
	cb, ok2 := canonicalState(b)
	if ok1 && ok2 {
		return ca == cb
	}
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// layerHolidays is the calendar of one location from the tenant's entries
// of one year: every entry that reaches the location, and for one date only
// the entries of the most specific level present.
func layerHolidays(entries []HolidayEntry, loc workforce.Location) []effectiveHoliday {
	best := map[string]int{}
	var reach []HolidayEntry
	for _, e := range entries {
		ok := false
		switch e.Scope {
		case "global":
			ok = true
		case "state":
			ok = holidaySameState(e.State, loc.State)
		case "client":
			ok = loc.EntityID != "" && e.ClientID == loc.EntityID
		case "establishment":
			ok = e.LocationID == loc.ID
		}
		if !ok {
			continue
		}
		reach = append(reach, e)
		if r, seen := best[e.Date]; !seen || holidayScopeRank[e.Scope] > r {
			best[e.Date] = holidayScopeRank[e.Scope]
		}
	}
	var out []effectiveHoliday
	for _, e := range reach {
		if holidayScopeRank[e.Scope] != best[e.Date] {
			continue
		}
		out = append(out, effectiveHoliday{Date: e.Date, Day: weekdayOf(e.Date), Holiday: e.Name, Type: e.Type, Scope: e.Scope, EntryID: e.ID})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Holiday < out[j].Holiday
	})
	return out
}

func weekdayOf(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return ""
	}
	return t.Weekday().String()
}

// holidayCalendarFor is the calendar a location's notices use for a year,
// resolved per location (staging F-02, 11 Dec 2026):
//
//  1. the tenant's configured entries that reach this location (its own
//     establishment entries, its client's, its state's and global ones,
//     layered by layerHolidays) when at least one does;
//  2. else the notices pack's file for that year (seed data), when the pack
//     has one — so an entry added for location A never empties location B's
//     or another client's packaged calendar;
//  3. else, when the tenant entered entries for the year that reach other
//     locations only, an empty configured calendar with the gap "holiday
//     calendar for <year> has no holidays for <state>";
//  4. else none, with the gap "holiday calendar for <year> not configured".
func (s *Server) holidayCalendarFor(ctx context.Context, orgID string, loc workforce.Location, year int) (*notices.Calendar, holidayCalendarInfo, error) {
	info := holidayCalendarInfo{Year: year, Holidays: []effectiveHoliday{}}
	if year <= 0 {
		info.Source, info.Gap = "none", notices.CalendarGapText(0)
		return nil, info, nil
	}
	entries, err := s.holidayYearEntries(ctx, orgID, year)
	if err != nil {
		return nil, info, err
	}
	var layered []effectiveHoliday
	if len(entries) > 0 {
		layered = layerHolidays(entries, loc)
	}
	settings := func(hs []effectiveHoliday) (*notices.Calendar, holidayCalendarInfo, error) {
		info.Source = "settings"
		info.Label = fmt.Sprintf("Holiday calendar %d (configured in Records)", year)
		info.Holidays = hs
		if info.Holidays == nil {
			info.Holidays = []effectiveHoliday{}
		}
		var rows []notices.CalendarHoliday
		for _, h := range hs {
			rows = append(rows, notices.CalendarHoliday{Date: h.Date, Day: h.Day, Holiday: h.Holiday})
		}
		if len(rows) == 0 {
			info.Gap = fmt.Sprintf("holiday calendar for %d has no holidays for %s", year, loc.State)
		}
		states := map[string][]notices.CalendarHoliday{loc.State: rows}
		if strings.EqualFold(loc.State, "New Delhi") {
			states["Delhi"] = rows
		}
		return &notices.Calendar{Source: "Settings → Holiday calendar", ProvenanceStatus: "entered_in_records", Label: info.Label, Year: year, States: states}, info, nil
	}
	if len(layered) > 0 {
		return settings(layered)
	}
	if g := s.noticeGen(); g != nil && g.Pack != nil {
		if c := g.Pack.CalendarFor(strconv.Itoa(year)); c != nil {
			info.Source, info.Label = "pack", c.Label
			for _, h := range c.ForState(loc.State) {
				info.Holidays = append(info.Holidays, effectiveHoliday{Date: h.Date, Day: h.Day, Holiday: h.Holiday, Scope: "pack"})
			}
			return c, info, nil
		}
	}
	if len(entries) > 0 {
		return settings(nil)
	}
	info.Source, info.Gap = "none", notices.CalendarGapText(year)
	return nil, info, nil
}

// noticeCalendarYear is the holiday-list year of a location's notices:
// from the notice data, else the year being prepared (today's).
func (s *Server) noticeCalendarYear(fields map[string]string) int {
	if y := notices.CalendarYearOf(fields); y > 0 {
		return y
	}
	return s.now().Year()
}

// ---------- validation ----------

// holidayInput is an entry as entered or imported.
type holidayInput struct {
	Date       string `json:"date"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Scope      string `json:"scope"`
	State      string `json:"state"`
	ClientID   string `json:"client_id"`
	LocationID string `json:"location_id"`
}

var holidayScopeAliases = map[string]string{
	"global": "global", "all": "global", "organisation": "global", "organization": "global", "company": "global", "tenant": "global",
	"state":  "state",
	"client": "client", "entity": "client",
	"establishment": "establishment", "location": "establishment", "site": "establishment",
}

var holidayTypeAliases = map[string]string{
	"national": "national", "state": "state", "festival": "festival", "local": "local", "restricted": "restricted",
	"optional": "restricted", "rh": "restricted", "restricted holiday": "restricted", "national holiday": "national",
	"state holiday": "state", "local holiday": "local", "festival holiday": "festival",
}

// holidayRefs resolves client and location references of one tenant.
type holidayRefs struct {
	clients   map[string]string // id / code / name (lower) → entity id
	locations map[string]workforce.Location
	byName    map[string][]workforce.Location // lower name → locations
}

func (s *Server) holidayRefs(orgID string) (*holidayRefs, error) {
	r := &holidayRefs{clients: map[string]string{}, locations: map[string]workforce.Location{}, byName: map[string][]workforce.Location{}}
	ents, err := s.repo.ListEntities(orgID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	for _, e := range ents {
		for _, k := range []string{e.ID, e.Code, e.Name, e.CommonName} {
			if k = strings.ToLower(strings.TrimSpace(k)); k != "" {
				if _, dup := r.clients[k]; !dup {
					r.clients[k] = e.ID
				}
			}
		}
	}
	locs, err := s.repo.ListLocations(orgID)
	if err != nil {
		return nil, err
	}
	for _, l := range locs {
		r.locations[l.ID] = l
		k := strings.ToLower(strings.TrimSpace(l.Name))
		r.byName[k] = append(r.byName[k], l)
	}
	return r, nil
}

// normaliseHoliday validates one entry. dateErr is a parse error the
// importer already found. The errors are plain sentences for the person.
func normaliseHoliday(in holidayInput, dateErr string, refs *holidayRefs) (HolidayEntry, []string) {
	var errs []string
	e := HolidayEntry{}
	if dateErr != "" {
		errs = append(errs, dateErr)
	} else if d, err := parseHolidayDate(in.Date, false); err != nil {
		errs = append(errs, err.Error())
	} else {
		e.Date = d
	}
	name, ok := cleanText(in.Name, 160)
	switch {
	case !ok:
		errs = append(errs, "holiday name must be plain text of at most 160 characters")
	case name == "":
		errs = append(errs, "holiday name is required")
	}
	e.Name = name
	t := strings.ToLower(strings.TrimSpace(in.Type))
	if v, ok := holidayTypeAliases[t]; ok {
		e.Type = v
	} else if t == "" {
		errs = append(errs, "type is required: one of "+strings.Join(holidayTypes, ", "))
	} else {
		errs = append(errs, fmt.Sprintf("type %q must be one of %s", in.Type, strings.Join(holidayTypes, ", ")))
	}
	sc := strings.ToLower(strings.TrimSpace(in.Scope))
	switch v, ok := holidayScopeAliases[sc]; {
	case ok:
		e.Scope = v
	case sc == "" && strings.TrimSpace(in.LocationID) != "":
		e.Scope = "establishment"
	case sc == "" && strings.TrimSpace(in.ClientID) != "":
		e.Scope = "client"
	case sc == "" && strings.TrimSpace(in.State) != "":
		e.Scope = "state"
	case sc == "":
		e.Scope = "global"
	default:
		errs = append(errs, fmt.Sprintf("scope %q must be one of %s", in.Scope, strings.Join(holidayScopes, ", ")))
	}
	switch e.Scope {
	case "state":
		st, ok := canonicalState(in.State)
		if !ok {
			if strings.TrimSpace(in.State) == "" {
				errs = append(errs, "state is required for a state holiday")
			} else {
				errs = append(errs, fmt.Sprintf("state %q is not one of the 28 states, 8 union territories or \"New Delhi\"", in.State))
			}
		}
		e.State = st
	case "client":
		ref := strings.ToLower(strings.TrimSpace(in.ClientID))
		if ref == "" {
			errs = append(errs, "client is required for a client holiday")
		} else if id, ok := refs.clients[ref]; ok {
			e.ClientID = id
		} else {
			errs = append(errs, fmt.Sprintf("client %q is not a client of this organisation", in.ClientID))
		}
	case "establishment":
		ref := strings.TrimSpace(in.LocationID)
		if ref == "" {
			errs = append(errs, "location is required for an establishment holiday")
		} else if l, ok := refs.locations[ref]; ok {
			e.LocationID = l.ID
		} else if ls := refs.byName[strings.ToLower(ref)]; len(ls) == 1 {
			e.LocationID = ls[0].ID
		} else if len(ls) > 1 {
			errs = append(errs, fmt.Sprintf("location %q matches %d locations: use the location id", in.LocationID, len(ls)))
		} else {
			errs = append(errs, fmt.Sprintf("location %q is not a location of this organisation", in.LocationID))
		}
	}
	return e, errs
}

// mayManageHoliday decides who may add, change, delete or import an entry.
//
// The test is the person's ROLE scope, not the location list of the work
// context: choosing a client narrows a.LocationIDs to that client's
// locations for every signed-in person (applyWorkContext), which made an
// administrator or vertical head "location-scoped" and refused their
// client-scope entries with 403 out_of_scope (staging F-01, 11 Dec 2026).
//
//   - A person whose role is location-scoped (location user) manages only
//     establishment entries of their own locations.
//   - Anyone else manages every scope, except that a client entry needs
//     access to that client: a consultant preparer only for the clients
//     whose engagement names them (entities.go preparerClients).
func (s *Server) mayManageHoliday(a *authCtx, e HolidayEntry) bool {
	if a.Role.Scoped {
		return e.Scope == "establishment" && a.inScope(e.LocationID)
	}
	if e.Scope == "client" && a.Role.ID == "consultant_preparer" {
		return s.preparerClients(a)[e.ClientID]
	}
	return true
}

// holidayReader returns the read test for one caller (staging F-01, Marvel/DC
// run of 12 Dec 2026). Global and state entries are the organisation's own
// and are read by everyone with holiday_calendar.read. An establishment entry
// is read only for a location in the caller's scope. A client entry is read
// only when the caller may work on that client (entityAllowed): a consultant
// preparer only for the clients whose engagement names them, a
// location-scoped role only for a client holding one of its locations, and an
// administrator or vertical head for every client. A client entry whose client
// cannot be resolved is hidden from everyone but an administrator, so a
// client id the caller has no access to is never returned. The entities are
// read once per request, not once per entry.
func (s *Server) holidayReader(a *authCtx) func(HolidayEntry) bool {
	var (
		loaded  bool
		byID    map[string]Entity
		all     []Entity
		locs    []workforce.Location
		allowed = map[string]bool{}
	)
	load := func() {
		loaded = true
		byID = map[string]Entity{}
		if es, ls, err := s.orgEntities(a.Org.ID); err == nil {
			all, locs = es, ls
			for _, e := range es {
				byID[e.ID] = e
			}
		}
	}
	clientOK := func(id string) bool {
		if v, ok := allowed[id]; ok {
			return v
		}
		if !loaded {
			load()
		}
		v := a.Role.Admin
		if e, ok := byID[id]; ok {
			v = s.entityAllowed(a, e, all, locs)
		}
		allowed[id] = v
		return v
	}
	return func(e HolidayEntry) bool {
		switch e.Scope {
		case "establishment":
			return a.inScope(e.LocationID)
		case "client":
			return clientOK(e.ClientID)
		}
		return true
	}
}

// ---------- HTTP ----------

func (s *Server) registerHolidayRoutes(rt *router) {
	rt.addCap("GET", "/holiday-calendar", "holiday_calendar.read", s.handleHolidayList)
	rt.addCap("GET", "/holiday-calendar/template.xlsx", "holiday_calendar.read", s.handleHolidayTemplate)
	rt.addCap("GET", "/holiday-calendar/effective", "holiday_calendar.read", s.handleHolidayEffective)
	rt.addCap("POST", "/holiday-calendar", "holiday_calendar.manage", s.handleHolidayCreate)
	rt.addCap("POST", "/holiday-calendar/import", "holiday_calendar.manage", s.handleHolidayImport)
	rt.addCap("POST", "/holiday-calendar/seed", "holiday_calendar.manage", s.handleHolidaySeed)
	rt.addCap("PUT", "/holiday-calendar/{id}", "holiday_calendar.manage", s.handleHolidayUpdate)
	rt.addCap("DELETE", "/holiday-calendar/{id}", "holiday_calendar.manage", s.handleHolidayDelete)
}

func (s *Server) holidayYearParam(r *http.Request) (int, *apiError) {
	v := strings.TrimSpace(r.URL.Query().Get("year"))
	if v == "" {
		return s.now().Year(), nil
	}
	y, err := strconv.Atoi(v)
	if err != nil || y < 1900 || y > 9999 {
		return 0, errf(http.StatusBadRequest, "bad_year", "year must be a four-digit year")
	}
	return y, nil
}

type holidayView struct {
	HolidayEntry
	ClientName   string `json:"client_name,omitempty"`
	LocationName string `json:"location_name,omitempty"`
}

func (s *Server) holidayViews(orgID string, es []HolidayEntry) []holidayView {
	refs, _ := s.holidayRefs(orgID)
	names := map[string]string{}
	if ents, err := s.repo.ListEntities(orgID); err == nil {
		for _, e := range ents {
			names[e.ID] = firstNonEmpty(e.CommonName, e.Name)
		}
	}
	out := []holidayView{}
	for _, e := range es {
		v := holidayView{HolidayEntry: e, ClientName: names[e.ClientID]}
		if refs != nil {
			v.LocationName = refs.locations[e.LocationID].Name
		}
		out = append(out, v)
	}
	return out
}

func (s *Server) packCalendarYears() []int {
	if g := s.noticeGen(); g != nil && g.Pack != nil {
		return g.Pack.CalendarYears()
	}
	return []int{}
}

func (s *Server) handleHolidayList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	year, e := s.holidayYearParam(r)
	if e != nil {
		return e
	}
	st, e := s.holidayStore()
	if e != nil {
		return e
	}
	q := r.URL.Query()
	yearAll, err := st.list(r.Context(), a.Org.ID, holidayFilter{Year: year})
	if err != nil {
		return storageErr(err)
	}
	f := holidayFilter{Year: year, State: q.Get("state"), Scope: q.Get("scope"), Type: q.Get("type"), ClientID: q.Get("client_id"), LocationID: q.Get("location_id"), Q: q.Get("q")}
	var shown, readable []HolidayEntry
	stateCount, scopeCount, typeCount := map[string]int{}, map[string]int{}, map[string]int{}
	visible := 0
	mayRead := s.holidayReader(a)
	for _, x := range yearAll {
		if !mayRead(x) {
			continue
		}
		readable = append(readable, x)
		visible++
		if x.State != "" {
			stateCount[x.State]++
		}
		scopeCount[x.Scope]++
		typeCount[x.Type]++
		if f.match(x) {
			shown = append(shown, x)
		}
	}
	configured, err := st.years(r.Context(), a.Org.ID)
	if err != nil {
		return storageErr(err)
	}
	packYears := s.packCalendarYears()
	all := map[int]bool{year: true, s.now().Year(): true}
	for _, y := range configured {
		all[y] = true
	}
	for _, y := range packYears {
		all[y] = true
	}
	facet := func(m map[string]int) []map[string]any {
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		out := []map[string]any{}
		for _, k := range ks {
			out = append(out, map[string]any{"value": k, "count": m[k]})
		}
		return out
	}
	yearAll = readable // what the caller may read decides the status too
	status := map[string]any{"configured": len(yearAll) > 0}
	switch {
	case len(yearAll) > 0 && containsInt(packYears, year):
		status["source"] = "settings"
		status["pack_fallback"] = true
		status["note"] = fmt.Sprintf("Notices for %d use these entries at the locations they reach; a location that no entry reaches keeps the packaged %d calendar (owner supplied, unverified).", year, year)
	case len(yearAll) > 0:
		status["source"] = "settings"
		status["note"] = fmt.Sprintf("Notices for %d use these entries at the locations they reach.", year)
	case containsInt(packYears, year):
		status["source"] = "pack"
		status["note"] = fmt.Sprintf("Nothing entered for %d yet. Notices use the packaged %d calendar (owner supplied, unverified) until you add or import entries; you can import it here as a starting point.", year, year)
	default:
		status["source"] = "none"
		status["gap"] = notices.CalendarGapText(year)
		status["note"] = fmt.Sprintf("Nothing entered for %d. Notices that use the holiday calendar print the holiday table blank and the report says \"%s\".", year, notices.CalendarGapText(year))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"year": year, "items": s.holidayViews(a.Org.ID, shown), "total": visible, "years": sortedYears(all),
		"configured_years": configured, "pack_years": packYears, "status": status,
		"facets": map[string]any{"states": facet(stateCount), "scopes": facet(scopeCount), "types": facet(typeCount)},
		"scopes": holidayScopes, "types": holidayTypes, "states": indianStates[:len(indianStates)-1],
		"can_manage": a.can("holiday_calendar.manage"), "location_scoped": a.Role.Scoped,
		"store": st.kind(),
	})
	return nil
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Server) handleHolidayEffective(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	year, e := s.holidayYearParam(r)
	if e != nil {
		return e
	}
	id := r.URL.Query().Get("location_id")
	if !a.inScope(id) {
		return errOutOfScope
	}
	loc, err := s.repo.Location(a.Org.ID, id)
	if err != nil {
		return repoErr(err)
	}
	_, info, err := s.holidayCalendarFor(r.Context(), a.Org.ID, loc, year)
	if err != nil {
		return storageErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"location_id": loc.ID, "location_name": loc.Name, "state": loc.State, "calendar": info})
	return nil
}

func (s *Server) holidayOrg(orgID string) workforce.Org {
	o, err := s.repo.Org(orgID)
	if err != nil {
		return workforce.Org{ID: orgID, Name: orgID, Kind: "company"}
	}
	return o
}

func holidayConflict() *apiError {
	return errf(http.StatusConflict, "duplicate", "this holiday is already in the calendar for that scope and date")
}

func (s *Server) handleHolidayCreate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in holidayInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	refs, err := s.holidayRefs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	ent, errs := normaliseHoliday(in, "", refs)
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid", Msg: strings.Join(errs, "; "), Extra: map[string]any{"errors": errs}}
	}
	if !s.mayManageHoliday(a, ent) {
		return errOutOfScope
	}
	st, e := s.holidayStore()
	if e != nil {
		return e
	}
	now := s.now().UTC()
	ent.ID, ent.OrgID, ent.Source, ent.CreatedBy, ent.CreatedAt, ent.UpdatedAt = newID("hol_"), a.Org.ID, "manual", a.User.Email, now, now
	if err := st.insert(r.Context(), s.holidayOrg(a.Org.ID), []HolidayEntry{ent}); err != nil {
		if errors.Is(err, ErrConflict) {
			return holidayConflict()
		}
		return storageErr(err)
	}
	s.holidayChanged(a.Org.ID)
	writeJSON(w, http.StatusCreated, s.holidayViews(a.Org.ID, []HolidayEntry{ent})[0])
	return nil
}

func (s *Server) handleHolidayUpdate(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	st, e := s.holidayStore()
	if e != nil {
		return e
	}
	old, err := st.get(r.Context(), a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !s.mayManageHoliday(a, old) {
		return errOutOfScope
	}
	var in holidayInput
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	refs, err := s.holidayRefs(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	ent, errs := normaliseHoliday(in, "", refs)
	if len(errs) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "invalid", Msg: strings.Join(errs, "; "), Extra: map[string]any{"errors": errs}}
	}
	if !s.mayManageHoliday(a, ent) {
		return errOutOfScope
	}
	ent.ID, ent.OrgID, ent.Source, ent.CreatedBy, ent.CreatedAt, ent.UpdatedAt = old.ID, old.OrgID, old.Source, old.CreatedBy, old.CreatedAt, s.now().UTC()
	if err := st.update(r.Context(), ent); err != nil {
		if errors.Is(err, ErrConflict) {
			return holidayConflict()
		}
		return repoErr(err)
	}
	s.holidayChanged(a.Org.ID)
	writeJSON(w, http.StatusOK, s.holidayViews(a.Org.ID, []HolidayEntry{ent})[0])
	return nil
}

func (s *Server) handleHolidayDelete(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	st, e := s.holidayStore()
	if e != nil {
		return e
	}
	old, err := st.get(r.Context(), a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !s.mayManageHoliday(a, old) {
		return errOutOfScope
	}
	if err := st.remove(r.Context(), a.Org.ID, old.ID); err != nil {
		return repoErr(err)
	}
	s.holidayChanged(a.Org.ID)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": old.ID})
	return nil
}

// ---------- import (preview, then commit) ----------

type holidayImportRow struct {
	Line       int      `json:"line"`
	Date       string   `json:"date"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Scope      string   `json:"scope"`
	State      string   `json:"state,omitempty"`
	ClientID   string   `json:"client_id,omitempty"`
	LocationID string   `json:"location_id,omitempty"`
	Status     string   `json:"status"` // new | duplicate | duplicate_in_file | error
	Errors     []string `json:"errors,omitempty"`
	entry      HolidayEntry
}

type holidayImportResult struct {
	Mode      string             `json:"mode"`   // preview | commit
	Format    string             `json:"format"` // xlsx | ics | seed
	File      string             `json:"file,omitempty"`
	Years     []int              `json:"years,omitempty"`
	Rows      []holidayImportRow `json:"rows"`
	Skipped   []holidaySkip      `json:"skipped"`
	Counts    map[string]int     `json:"counts"`
	Committed int                `json:"committed"`
	Message   string             `json:"message"`
}

// holidayDefaults are what the import dialog chose for rows that do not
// say (an .ics file has no type, scope or state).
type holidayDefaults struct {
	Type, Scope, State, ClientID, LocationID string
}

func (s *Server) buildHolidayImport(ctx context.Context, a *authCtx, raws []holidayRaw, def holidayDefaults, source string) (*holidayImportResult, *apiError) {
	refs, err := s.holidayRefs(a.Org.ID)
	if err != nil {
		return nil, repoErr(err)
	}
	st, e := s.holidayStore()
	if e != nil {
		return nil, e
	}
	existing, err := st.list(ctx, a.Org.ID, holidayFilter{})
	if err != nil {
		return nil, storageErr(err)
	}
	have := map[string]bool{}
	for _, x := range existing {
		have[x.dupKey()] = true
	}
	res := &holidayImportResult{Rows: []holidayImportRow{}, Skipped: []holidaySkip{}, Counts: map[string]int{"new": 0, "duplicate": 0, "duplicate_in_file": 0, "error": 0}}
	seen := map[string]bool{}
	now := s.now().UTC()
	for _, raw := range raws {
		in := holidayInput{Date: raw.Date, Name: raw.Name, Type: raw.Type, Scope: raw.Scope, State: raw.State, ClientID: raw.Client, LocationID: raw.Location}
		if strings.TrimSpace(in.Type) == "" || (source == "ics" && holidayTypeAliases[strings.ToLower(strings.TrimSpace(in.Type))] == "") {
			in.Type = def.Type
		}
		if strings.TrimSpace(in.Scope) == "" && in.State == "" && in.ClientID == "" && in.LocationID == "" {
			in.Scope, in.State, in.ClientID, in.LocationID = def.Scope, def.State, def.ClientID, def.LocationID
		}
		ent, errs := normaliseHoliday(in, raw.DateErr, refs)
		row := holidayImportRow{Line: raw.Line, Date: firstNonEmpty(ent.Date, raw.Date), Name: firstNonEmpty(ent.Name, raw.Name), Type: firstNonEmpty(ent.Type, in.Type),
			Scope: firstNonEmpty(ent.Scope, in.Scope), State: firstNonEmpty(ent.State, in.State), ClientID: firstNonEmpty(ent.ClientID, in.ClientID), LocationID: firstNonEmpty(ent.LocationID, in.LocationID)}
		if len(errs) == 0 && !s.mayManageHoliday(a, ent) {
			errs = append(errs, "outside your locations: you may add holidays only for your own establishments")
		}
		switch {
		case len(errs) > 0:
			row.Status, row.Errors = "error", errs
		case have[ent.dupKey()]:
			row.Status = "duplicate"
		case seen[ent.dupKey()]:
			row.Status = "duplicate_in_file"
		default:
			row.Status = "new"
			seen[ent.dupKey()] = true
			ent.ID, ent.OrgID, ent.Source, ent.CreatedBy, ent.CreatedAt, ent.UpdatedAt = newID("hol_"), a.Org.ID, source, a.User.Email, now, now
			row.entry = ent
		}
		res.Counts[row.Status]++
		res.Rows = append(res.Rows, row)
	}
	return res, nil
}

func (s *Server) commitHolidayImport(ctx context.Context, a *authCtx, res *holidayImportResult) *apiError {
	if res.Counts["error"] > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "import_errors",
			Msg:   fmt.Sprintf("%d row(s) have errors: fix them and import again (nothing was saved)", res.Counts["error"]),
			Extra: map[string]any{"preview": res}}
	}
	var es []HolidayEntry
	for _, r := range res.Rows {
		if r.Status == "new" {
			es = append(es, r.entry)
		}
	}
	if len(es) > 0 {
		st, e := s.holidayStore()
		if e != nil {
			return e
		}
		if err := st.insert(ctx, s.holidayOrg(a.Org.ID), es); err != nil {
			if errors.Is(err, ErrConflict) {
				return errf(http.StatusConflict, "duplicate", "the calendar changed while importing: preview the file again")
			}
			return storageErr(err)
		}
		s.holidayChanged(a.Org.ID)
	}
	res.Committed = len(es)
	return nil
}

func importMessage(res *holidayImportResult) string {
	c := res.Counts
	if res.Mode == "commit" {
		return fmt.Sprintf("%d holiday(s) added. %d already in the calendar and %d repeated in the file were skipped.", res.Committed, c["duplicate"], c["duplicate_in_file"])
	}
	return fmt.Sprintf("%d new, %d already in the calendar, %d repeated in the file, %d with errors, %d line(s) skipped.", c["new"], c["duplicate"], c["duplicate_in_file"], c["error"], len(res.Skipped))
}

func holidayYears(fromV, toV, yearV string) (int, int, error) {
	from, to := strings.TrimSpace(fromV), strings.TrimSpace(toV)
	if from == "" {
		from = strings.TrimSpace(yearV)
	}
	if to == "" {
		to = from
	}
	if from == "" {
		return 0, 0, errors.New("choose the year or years to import")
	}
	a, err1 := strconv.Atoi(from)
	b, err2 := strconv.Atoi(to)
	if err1 != nil || err2 != nil || a < 1900 || b > 9999 || b < a {
		return 0, 0, errors.New("year from and year to must be four-digit years, from not after to")
	}
	if b-a+1 > holidayMaxYears {
		return 0, 0, fmt.Errorf("import at most %d years at a time", holidayMaxYears)
	}
	return a, b, nil
}

func (s *Server) handleHolidayImport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "multipart upload with a \"file\" field expected (max 5 MB)")
	}
	f, fh, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "file missing")
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "file could not be read")
	}
	mode := r.FormValue("mode")
	if mode == "" {
		mode = "preview"
	}
	if mode != "preview" && mode != "commit" {
		return errf(http.StatusBadRequest, "bad_mode", "mode must be preview or commit")
	}
	def := holidayDefaults{Type: r.FormValue("type"), Scope: r.FormValue("scope"), State: r.FormValue("state"), ClientID: r.FormValue("client_id"), LocationID: r.FormValue("location_id")}
	var raws []holidayRaw
	var skips []holidaySkip
	format := ""
	var years []int
	switch strings.ToLower(filepath.Ext(fh.Filename)) {
	case ".xlsx":
		format = "xlsx"
		raws, skips, err = parseHolidayXLSX(data)
		if err != nil {
			return errf(http.StatusBadRequest, "bad_upload", "%v", err)
		}
	case ".ics", ".ical", ".ifb":
		format = "ics"
		from, to, yerr := holidayYears(r.FormValue("year_from"), r.FormValue("year_to"), r.FormValue("year"))
		if yerr != nil {
			return errf(http.StatusBadRequest, "bad_year", "%v", yerr)
		}
		for y := from; y <= to; y++ {
			years = append(years, y)
		}
		raws, skips, err = parseHolidayICS(data, from, to)
		if err != nil {
			return errf(http.StatusBadRequest, "bad_upload", "%v", err)
		}
	default:
		return errf(http.StatusBadRequest, "bad_upload", "upload the Excel template (.xlsx) or an iCalendar file (.ics)")
	}
	res, e := s.buildHolidayImport(r.Context(), a, raws, def, format)
	if e != nil {
		return e
	}
	res.Mode, res.Format, res.File, res.Years = mode, format, filepath.Base(fh.Filename), years
	res.Skipped = append(res.Skipped, skips...)
	if mode == "commit" {
		if e := s.commitHolidayImport(r.Context(), a, res); e != nil {
			return e
		}
	}
	res.Message = importMessage(res)
	writeJSON(w, http.StatusOK, res)
	return nil
}

// handleHolidaySeed imports the notices pack's calendar for a year (seed
// data, owner supplied and unverified) as state entries, once: entries
// already there are duplicates and skipped.
func (s *Server) handleHolidaySeed(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Year int    `json:"year"`
		Mode string `json:"mode"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Mode == "" {
		in.Mode = "preview"
	}
	if in.Mode != "preview" && in.Mode != "commit" {
		return errf(http.StatusBadRequest, "bad_mode", "mode must be preview or commit")
	}
	g := s.noticeGen()
	var cal *notices.Calendar
	if g != nil && g.Pack != nil {
		cal = g.Pack.CalendarFor(strconv.Itoa(in.Year))
	}
	if cal == nil {
		return errf(http.StatusNotFound, "no_seed", "the packaged calendars have no file for %d: enter or import that year's holidays", in.Year)
	}
	var states []string
	for k := range cal.States {
		states = append(states, k)
	}
	sort.Strings(states)
	var raws []holidayRaw
	var skips []holidaySkip
	for _, k := range states {
		st, ok := canonicalState(k)
		if !ok {
			skips = append(skips, holidaySkip{Reason: fmt.Sprintf("packaged state %q is not a Records state name: skipped", k)})
			continue
		}
		for _, h := range cal.States[k] {
			raws = append(raws, holidayRaw{Date: h.Date, Name: h.Holiday, Type: "state", Scope: "state", State: st})
		}
	}
	res, e := s.buildHolidayImport(r.Context(), a, raws, holidayDefaults{}, "seed")
	if e != nil {
		return e
	}
	res.Mode, res.Format, res.File, res.Years = in.Mode, "seed", cal.Label, []int{in.Year}
	res.Skipped = append(res.Skipped, skips...)
	if in.Mode == "commit" {
		if e := s.commitHolidayImport(r.Context(), a, res); e != nil {
			return e
		}
	}
	res.Message = importMessage(res)
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (s *Server) handleHolidayTemplate(w http.ResponseWriter, _ *http.Request, _ params, _ *authCtx) *apiError {
	lists := [][]string{{"Type", "Scope", "State"}}
	states := indianStates[:len(indianStates)-1]
	for i := 0; i < len(states) || i < len(holidayTypes) || i < len(holidayScopes); i++ {
		row := []string{"", "", ""}
		if i < len(holidayTypes) {
			row[0] = holidayTypes[i]
		}
		if i < len(holidayScopes) {
			row[1] = holidayScopes[i]
		}
		if i < len(states) {
			row[2] = states[i]
		}
		lists = append(lists, row)
	}
	sheets := []xlsxSheet{
		{Name: "Holidays", Bold: 1, Rows: [][]string{holidayTemplateHeader}, Widths: []float64{14, 36, 14, 26, 16, 22, 26}},
		{Name: "README", Bold: 1, Widths: []float64{110}, Rows: [][]string{
			{"Records holiday calendar import"},
			{"Fill one row per holiday on the Holidays sheet. Row 1 holds the column names; keep them."},
			{"Date: dd-mm-yyyy (for example 15-08-yyyy) or yyyy-mm-dd; a date cell formatted by Excel is read too."},
			{"Holiday name: as it should print on the holiday notice."},
			{"Type: national, state, festival, local or restricted."},
			{"Scope: global (every location), state (every location in State), client (every location of Client) or establishment (the one Location). Blank: state when State is filled, else global."},
			{"State: the state or union territory name (see the Lists sheet). Required for scope state."},
			{"Client: the client's code or name. Required for scope client."},
			{"Location: the location's name or id. Required for scope establishment."},
			{"For one date the most specific scope wins: an establishment row replaces a state row on that day for that location."},
			{"Upload on Settings → Holiday calendar → Import Excel. You see a preview with duplicates and errors before anything is saved."},
		}},
		{Name: "Lists", Bold: 1, Rows: lists, Widths: []float64{14, 16, 40}},
	}
	b, err := writeXLSX(sheets)
	if err != nil {
		return errf(http.StatusInternalServerError, "template_failed", "template could not be built")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="records-holiday-calendar-template.xlsx"`)
	_, _ = w.Write(b)
	return nil
}
