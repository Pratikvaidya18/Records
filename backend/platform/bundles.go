package platform

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"interim-registers/workforce"
)

// bundleStatusText heads the bundle README. It is not printed on the
// registers: their page footer carries only the data warnings (anomalies,
// renamed place, omitted trainees) and the page number.
const bundleStatusText = "Prepared from client data"
const maxBundleItems = 2000

// ---------- worker pool ----------

type itemTask struct {
	bundleID string
	orgID    string
	n        int // 1-based item number
}

type jobRunner struct {
	s     *Server
	tasks chan itemTask
	quit  chan struct{}
	wg    sync.WaitGroup
	once  sync.Once
	mu    sync.Mutex // guards bundle progress read-modify-write
}

func newJobRunner(s *Server, workers int) *jobRunner {
	j := &jobRunner{s: s, tasks: make(chan itemTask), quit: make(chan struct{})}
	for i := 0; i < workers; i++ {
		j.wg.Add(1)
		go j.worker()
	}
	return j
}

func (j *jobRunner) stop() {
	j.once.Do(func() { close(j.quit) })
	j.wg.Wait()
}

func (j *jobRunner) enqueue(b Bundle) {
	j.wg.Add(1)
	go func() {
		defer j.wg.Done()
		for _, it := range b.Items {
			select {
			case j.tasks <- itemTask{bundleID: b.ID, orgID: b.OrgID, n: it.N}:
			case <-j.quit:
				return
			}
		}
	}()
}

func (j *jobRunner) worker() {
	defer j.wg.Done()
	for {
		select {
		case <-j.quit:
			return
		case t := <-j.tasks:
			j.run(t)
		}
	}
}

// update applies fn to the stored bundle under the runner lock.
func (j *jobRunner) update(orgID, id string, fn func(b *Bundle)) (Bundle, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	b, err := j.s.repo.Bundle(orgID, id)
	if err != nil {
		return b, err
	}
	b.Items = append([]BundleItem(nil), b.Items...)
	fn(&b)
	return b, j.s.repo.PutBundle(b)
}

func (j *jobRunner) run(t itemTask) {
	s := j.s
	skip := false
	b, err := j.update(t.orgID, t.bundleID, func(b *Bundle) {
		if b.Items[t.n-1].Status != "queued" { // phase 2: cancelled by operations (admin_ops.go)
			skip = true
			return
		}
		if b.Status == "queued" {
			b.Status = "running"
		}
		b.Items[t.n-1].Status = "running"
	})
	if err != nil {
		log.Printf("platform: bundle %s: %v", t.bundleID, err)
		return
	}
	if skip {
		return
	}
	it := b.Items[t.n-1]
	started := time.Now() // phase 2 Q: per-item timing (bundle_output.go)
	res, rerr := s.renderItem(b, it)
	var pdfSHA, xlsxSHA string
	if rerr == nil {
		if len(res.PDF) == 0 {
			rerr = errors.New("renderer returned an empty PDF")
		} else if pdfSHA, err = s.arts.Put(b.OrgID, itemArtifact(b.ID, it.N, "pdf"), res.PDF); err != nil {
			rerr = fmt.Errorf("storing PDF: %v", err)
		} else if len(res.XLSX) > 0 {
			if xlsxSHA, err = s.arts.Put(b.OrgID, itemArtifact(b.ID, it.N, "xlsx"), res.XLSX); err != nil {
				rerr = fmt.Errorf("storing XLSX: %v", err)
			}
		}
	}
	b, err = j.update(t.orgID, t.bundleID, func(b *Bundle) {
		x := &b.Items[t.n-1]
		if rerr != nil {
			x.Status, x.Error = "failed", truncate(rerr.Error(), 500)
			x.Blockers = opsItemBlockers(rerr) // phase 2: keep the renderer's blocker details
			b.Failed++
		} else {
			x.Status, x.Pages, x.MissingCount = "done", res.Pages, len(res.Missing)
			x.PDFSHA256, x.XLSXSHA256 = pdfSHA, xlsxSHA
			if xlsxSHA == "" {
				x.XLSXPath = ""
			}
			x.MissingByBinding = map[string]int{}
			for _, m := range res.Missing {
				k := m.Binding
				if k == "" {
					k = "(unbound) " + m.Column
				}
				x.MissingByBinding[k]++
			}
			b.Done++
		}
		quickItemOutcome(b, x, res, rerr, time.Since(started)) // phase 2 Q: blocked reason, reuse, timing (bundle_output.go)
	})
	if err != nil {
		log.Printf("platform: bundle %s: %v", t.bundleID, err)
		return
	}
	if b.Done+b.Failed == b.Total {
		s.finishBundle(b)
	}
}

func itemArtifact(bundleID string, n int, ext string) string {
	return fmt.Sprintf("bundles/%s/%d.%s", bundleID, n, ext)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// renderItem gathers the facts for one item and calls the renderer.
func (s *Server) renderItem(b Bundle, it BundleItem) (*workforce.RenderResult, error) {
	rv := s.govResolve(b.OrgID, it.FormatID, it.Period) // phase 2 D: the version effective for the wage period (also on reprints)
	entry, page := rv.Entry, rv.Page
	if !rv.OK {
		if rv.Reason == "no_version_for_period" {
			return nil, govNoVersionError(it.FormatID, it.Period, rv.Covers)
		}
		return nil, fmt.Errorf("format %s is no longer in the library", it.FormatID)
	}
	if govNoDataBindings(entry) { // phase 2 D (PG-17): blocked, not an empty register
		return nil, govNoBindingsError(entry)
	}
	warn, err := s.bundleRegisterBlock(b, it, entry) // statutory failures only; starter anomalies do not stop the register
	if err != nil {
		return nil, err
	}
	loc, err := s.repo.Location(b.OrgID, it.LocationID)
	if err != nil {
		return nil, fmt.Errorf("location no longer exists")
	}
	if loc.MergedInto != "" {
		name := loc.MergedInto
		if into, err := s.repo.Location(b.OrgID, loc.MergedInto); err == nil {
			name = into.Name
		}
		return nil, fmt.Errorf("%s is not its own establishment. Its people are on the registers of %s", loc.Name, name)
	}
	org, err := s.repo.Org(b.OrgID)
	if err != nil {
		return nil, fmt.Errorf("organisation not found")
	}
	ds, err := s.repo.Dataset(b.OrgID, b.Request.DatasetID)
	if err != nil {
		return nil, fmt.Errorf("dataset no longer exists")
	}
	also := map[string]bool{}
	var alsoIDs, alsoNames []string
	others := map[string]bool{} // the organisation's other establishments: their rows never move here
	chosen := len(b.Request.LocationIDs) == 1
	var allLocs []workforce.Location
	if all, err := s.repo.ListLocations(b.OrgID); err == nil {
		allLocs = all
		alsoIDs, alsoNames = mergedPlaceIDs(all, loc.ID)
		for _, id := range alsoIDs {
			also[id] = true
		}
		for _, n := range alsoNames {
			also[strings.ToLower(strings.TrimSpace(n))] = true
		}
		own := 0
		for _, l := range all {
			if l.MergedInto == "" {
				own++
			}
			if l.ID == loc.ID || also[l.ID] {
				continue
			}
			others[l.ID] = true
			if n := strings.ToLower(strings.TrimSpace(l.Name)); n != "" {
				others[n] = true
			}
		}
		chosen = chosen || own == 1
	}
	pick := pickPlaceRows(ds, loc, it.Period, alsoIDs, alsoNames, others, chosen)
	months, history := pick.months, pick.history
	if len(pick.fileNames) > 0 {
		if warn != "" {
			warn += " "
		}
		warn += "The file named this place " + strings.Join(pick.fileNames, ", ") + "; printed on " + loc.Name + "."
	}
	if len(months) == 0 && needsWageRows(entry) {
		return nil, noWageRowsError(ds, loc, it.Period, pick)
	}
	// Pay rows find their employee by code within this establishment's
	// client: a code such as "001" of another client is another person.
	emps := registerEmployees(ds, allLocs, loc, months, also)
	if len(months) == 0 && len(emps) == 0 {
		return nil, noWageRowsError(ds, loc, it.Period, pick)
	}
	if it.Contractor != "" { // phase 2 A: this contractor's register at the site (location_profile.go)
		loc, emps, months, history = s.contractorRenderFacts(b.OrgID, it.Contractor, loc, emps, months, history)
	}
	return s.renderItemFacts(b, it, entry, page, org, loc, emps, months, history, warn)
}

// registerEmployees picks the employee master records for one establishment's
// register: the employee of each pay row, matched by code within the
// establishment's client, or (no pay rows) the people on the place.
func registerEmployees(ds workforce.Dataset, allLocs []workforce.Location, loc workforce.Location, months []workforce.MonthRecord, also map[string]bool) []workforce.Employee {
	idx := workforce.NewEmployeeIndex(ds.Employees, allLocs)
	picked := map[*workforce.Employee]bool{}
	for _, m := range months {
		if e := idx.Find(m.EmployeeCode, loc.ID); e != nil {
			picked[e] = true
		}
	}
	name := strings.TrimSpace(loc.Name)
	for _, l := range allLocs {
		if l.ID != loc.ID && !also[l.ID] && strings.EqualFold(strings.TrimSpace(l.Name), name) {
			name = "" // another client's place of the same name: match people by id only
			break
		}
	}
	var emps []workforce.Employee
	for i := range ds.Employees {
		e := ds.Employees[i]
		onPlace := e.LocationID == loc.ID || (name != "" && strings.EqualFold(strings.TrimSpace(e.LocationID), name)) || also[e.LocationID] || also[strings.ToLower(strings.TrimSpace(e.LocationID))]
		if picked[&ds.Employees[i]] || (len(months) == 0 && onPlace && idx.SameClient(e, loc.ID)) {
			if len(months) == 0 && onPlace {
				e.LocationID = loc.ID // the renderer lists only this establishment's people
			}
			emps = append(emps, e)
		}
	}
	// Registers, cards and slips list people in employee-code order
	// (KD-2 before KD-10), not in the order of the uploaded file.
	sort.SliceStable(emps, func(i, j int) bool { return codeLess(emps[i].Code, emps[j].Code) })
	return emps
}

// codeLess orders employee codes naturally: digit runs compare as numbers.
func codeLess(a, b string) bool {
	a, b = strings.ToUpper(strings.TrimSpace(a)), strings.ToUpper(strings.TrimSpace(b))
	for a != "" && b != "" {
		da, db := digitRun(a), digitRun(b)
		if da > 0 && db > 0 {
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func digitRun(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// renderItemFacts applies the register's own filters (trainees) and renders.
func (s *Server) renderItemFacts(b Bundle, it BundleItem, entry workforce.FormatEntry, page *GovLayoutPage, org workforce.Org, loc workforce.Location,
	emps []workforce.Employee, months, history []workforce.MonthRecord, warn string) (*workforce.RenderResult, error) {
	if s.traineeExclusionOn() {
		var n int
		emps, months, history, n = omitTrainees(entry, emps, months, history)
		if n > 0 {
			if warn != "" {
				warn += " "
			}
			warn += traineeNote(n)
		}
	}
	if len(months) == 0 && len(emps) == 0 { // nobody is left to print: refuse rather than issue an empty grid
		who := "No worker"
		if it.Contractor != "" {
			who = "No worker of contractor " + it.Contractor
		}
		return nil, fmt.Errorf("%s is left for %s in %s after the register's own filters (contractor, trainees); not issued", who, loc.Name, it.Period)
	}
	if missing := payCodesWithoutEmployee(months, emps); len(missing) > 0 {
		if warn != "" {
			warn += " "
		}
		warn += missingEmployeeNote(missing)
	}
	snap := s.bundleChecks(b)
	findings, premium := snap.footerFindings()
	warn = withAdvisoryFooter(warn, findings, it.LocationID, it.Period, premium)
	warn = withIncompleteFooter(warn, snap.incomplete)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	// phase 2 Q: an unchanged item of the previous version is reused by its input hash (bundle_output.go)
	// The register footer prints data warnings only, no disclaimer.
	status := warn
	return s.renderOrReuse(govRenderPage(ctx, page), b, it, page, workforce.RenderRequest{ // phase 2 D: builder page setup
		// phase 2 A: Org is the location's legal employer (entities.go)
		Entry: entry, Org: s.employerOrg(org, loc), Location: loc, Period: it.Period, Employees: emps, Months: months, History: history,
		Watermark: s.watermarkFor(b.OrgID), Status: status, PreparedAt: s.now(), Signatory: s.signatoryFor(b.OrgID, loc),
	})
}

// monthsForRegister picks the wage rows for one establishment and month.
// A row stored under the location's name, or under an id this organisation
// no longer has, is still used when it is clearly this place. Rows for a
// different establishment are not copied onto this register.
func monthsForRegister(ds workforce.Dataset, loc workforce.Location, period string) (months, history []workforce.MonthRecord) {
	return monthsForPlaces(ds, loc, period, nil, nil)
}

// monthsForPlaces is monthsForRegister, and also the wage rows of places
// the user merged into this establishment (a client site or a remote group).
// It reads as if the user chose this establishment alone and knows of no
// other establishment; renderItem calls pickPlaceRows with both.
func monthsForPlaces(ds workforce.Dataset, loc workforce.Location, period string, alsoIDs, alsoNames []string) (months, history []workforce.MonthRecord) {
	r := pickPlaceRows(ds, loc, period, alsoIDs, alsoNames, nil, true)
	return r.months, r.history
}

// placeRows is what pickPlaceRows took for one establishment and month.
type placeRows struct {
	months, history []workforce.MonthRecord
	fileNames       []string // place names in the file that were read as this establishment
	periodRows      int      // wage rows in the file for the month, any place
	elsewhere       []string // places in the file for the month that were not taken
}

// pickPlaceRows picks the wage rows for one establishment and month.
// Rows that name this place (its id, its name, or a place merged into it)
// are always taken. Otherwise, rows whose place is not one of the
// organisation's other establishments (others: ids and lower-case names)
// are read as this place when
//   - the file has exactly one such place for the month and the user chose
//     this establishment alone (chosen), or the place is left blank; or
//   - the place text contains this establishment's name, or the reverse,
//     and no other establishment's name.
//
// Rows of another establishment are never copied onto this register. When
// two establishments share a name (two clients' "Head Office"), rows are
// matched by location id only, never by that name.
func pickPlaceRows(ds workforce.Dataset, loc workforce.Location, period string, alsoIDs, alsoNames []string, others map[string]bool, chosen bool) placeRows {
	var out placeRows
	name := strings.TrimSpace(loc.Name)
	if name != "" && others[strings.ToLower(name)] {
		// Another establishment of the org (another client's, as names are
		// unique per client) has this name too: a row naming the place
		// does not say which one, so rows are taken by id only.
		name = ""
	}
	place := func(id string) bool {
		id = strings.TrimSpace(id)
		if id == loc.ID || (name != "" && strings.EqualFold(id, name)) {
			return true
		}
		for _, x := range alsoIDs {
			if id == x {
				return true
			}
		}
		for _, n := range alsoNames {
			if n != "" && strings.EqualFold(id, n) {
				return true
			}
		}
		return false
	}
	other := func(id string) bool {
		id = strings.TrimSpace(id)
		return id != "" && (others[id] || others[strings.ToLower(id)])
	}
	var exact []workforce.MonthRecord
	ids := map[string]bool{}
	for _, m := range ds.Months {
		if m.Period != period {
			continue
		}
		out.periodRows++
		ids[strings.TrimSpace(m.LocationID)] = true
		if place(m.LocationID) {
			exact = append(exact, m)
		}
	}
	taken := map[string]bool{}
	if len(exact) == 0 && len(ids) > 0 {
		var unknown []string
		for id := range ids {
			if !other(id) {
				unknown = append(unknown, id)
			}
		}
		sort.Strings(unknown)
		if len(ids) == 1 && len(unknown) == 1 && (chosen || unknown[0] == "") {
			// One place in the file and it is none of the other
			// establishments: the user chose this one to print, so these are
			// its rows even if the file named the place differently.
			taken[unknown[0]] = true
		} else if nlow := strings.ToLower(name); len(nlow) >= 3 {
			for _, id := range unknown {
				low := strings.ToLower(id)
				if len(low) < 3 || !(strings.Contains(low, nlow) || strings.Contains(nlow, low)) {
					continue
				}
				clash := false
				for k := range others {
					if len(k) >= 3 && strings.Contains(low, k) && !strings.Contains(nlow, k) {
						clash = true // the text names another establishment too (not just a part of this one's name)
						break
					}
				}
				if !clash {
					taken[id] = true
				}
			}
		}
		for _, m := range ds.Months {
			if m.Period == period && taken[strings.TrimSpace(m.LocationID)] {
				exact = append(exact, m)
			}
		}
		for id := range taken {
			if id != "" {
				out.fileNames = append(out.fileNames, id)
			}
		}
		sort.Strings(out.fileNames)
	}
	for id := range ids {
		if !place(id) && !taken[id] {
			label := id
			if label == "" {
				label = "(blank)"
			}
			out.elsewhere = append(out.elsewhere, label)
		}
	}
	sort.Strings(out.elsewhere)
	codes := map[string]bool{}
	for _, m := range exact {
		if loc.ID != "" {
			m.LocationID = loc.ID
		}
		codes[m.EmployeeCode] = true
		out.months = append(out.months, m)
	}
	for _, m := range ds.Months {
		if m.Period != period && (place(m.LocationID) || taken[strings.TrimSpace(m.LocationID)]) && codes[m.EmployeeCode] {
			if loc.ID != "" {
				m.LocationID = loc.ID
			}
			out.history = append(out.history, m)
		}
	}
	return out
}

// needsWageRows reports whether a register prints month facts (pay,
// attendance, leave, rates). Without the month's wage rows such a register
// would print names over empty columns.
func needsWageRows(e workforce.FormatEntry) bool {
	month := func(b string) bool {
		for _, p := range []string{"month.", "att.", "day.", "day2.", "earn.", "deduct.", "leave.", "rate.",
			"calc.total_", "calc.period_wages", "calc.ot_hours_wages", "calc.basic_da", "calc.allowances"} {
			if strings.HasPrefix(b, p) {
				return true
			}
		}
		return false
	}
	for _, c := range e.Columns {
		if month(c.Binding) {
			return true
		}
	}
	return false
}

// noWageRowsError says why the month's wage rows were not found: the month
// is not in the file, or the file's rows are for other places.
func noWageRowsError(ds workforce.Dataset, loc workforce.Location, period string, pick placeRows) error {
	if pick.periodRows == 0 {
		have := ds.Periods
		if len(have) == 0 {
			seen := map[string]bool{}
			for _, m := range ds.Months {
				if !seen[m.Period] {
					seen[m.Period] = true
					have = append(have, m.Period)
				}
			}
			sort.Strings(have)
		}
		months := "none"
		if len(have) > 0 {
			months = strings.Join(have, ", ")
		}
		return fmt.Errorf("no wage rows for %s in %s: the file has no rows for that month (months in the file: %s). Choose a month that is in the file", loc.Name, period, months)
	}
	return fmt.Errorf("no wage rows for %s in %s. The file's %d row(s) for that month are for %s; choose that establishment, print this one alone, or name it in the file", loc.Name, period, pick.periodRows, strings.Join(pick.elsewhere, ", "))
}

// ---------- paths ----------

// sanitizeName makes one safe path segment: no separators, control or
// reserved characters, no leading dots, bounded length.
func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteRune('_')
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		case unicode.IsControl(r) || r == utf8.RuneError:
			// drop
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	for strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", ".")
	}
	out = strings.Trim(out, ". ")
	if utf8.RuneCountInString(out) > 100 {
		out = strings.TrimRight(string([]rune(out)[:100]), ". ")
	}
	if out == "" {
		out = "_"
	}
	return out
}

// ---------- create / finish ----------

const maxActiveBundlesPerOrg = 3

func (s *Server) handleCreateBundle(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.intakeOpen(w); e != nil { // phase 2: operations intake switch
		return e
	}
	var req workforce.BundleRequest
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	b, e := s.createBundle(w, a, req, nil) // phase 2 Q: shared with quick and saved presets (bundle_quick.go)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": b.ID, "status": b.Status, "total": b.Total, "not_rendered": len(b.Skipped)})
	return nil
}

// createBundle resolves, stores, reserves credits for and queues one bundle.
// origin is nil for a request built by hand; a quick or saved preset passes
// its selection (contractor, register kinds), which narrows the items.
func (s *Server) createBundle(w http.ResponseWriter, a *authCtx, req workforce.BundleRequest, origin *BundleOrigin) (Bundle, *apiError) {
	_, locs, e := s.checkBundleRequest(a, &req)
	if e != nil {
		return Bundle{}, e
	}
	apps, e := s.resolve(locs, req)
	if e != nil {
		return Bundle{}, e
	}
	apps = s.scopeApplyOverrides(a.Org.ID, apps)        // phase 2 H: held/excluded obligations are not rendered
	apps = s.applicabilityPerContractor(a.Org.ID, apps) // phase 2 A: one CLRA set per contractor at a site (location_profile.go)
	apps = s.quickFilterApps(a.Org.ID, apps, origin)    // phase 2 Q: a preset's contractor and register kinds (bundle_quick.go)
	locName := map[string]string{}
	for _, l := range locs {
		locName[l.ID] = l.Name
	}
	tier, _, err := s.effectiveTier(a.Org.ID)
	if err != nil {
		return Bundle{}, repoErr(err)
	}
	b := Bundle{ID: newID("bdl_"), OrgID: a.Org.ID, Status: "queued", Request: req, Tier: tier, CreatedAt: s.now(),
		Items: []BundleItem{}, Skipped: []workforce.Applicability{}}
	clients := map[string]string{} // entity id -> client short name
	locByID := map[string]workforce.Location{}
	for _, l := range locs {
		locByID[l.ID] = l
	}
	var lay []layoutIn
	for _, ap := range apps {
		if ap.State != "applicable" {
			b.Skipped = append(b.Skipped, ap)
			continue
		}
		if into := mergedTarget(locs, ap.LocationID); into != "" {
			ap.State, ap.Reason = "merged", "this place is not its own establishment; its people are on the registers of "+locName[into]
			b.Skipped = append(b.Skipped, ap)
			continue
		}
		rv := s.govResolve(a.Org.ID, ap.FormatID, ap.Period) // phase 2 D: titles and paths of the version in force for the period
		entry, ok := rv.Entry, rv.OK
		if !ok && rv.Reason == "no_version_for_period" {
			ap.State, ap.Reason = "no_version_for_period", govNoVersionError(ap.FormatID, ap.Period, rv.Covers).Error()
			b.Skipped = append(b.Skipped, ap)
			continue
		}
		if !ok {
			ap.State, ap.Reason = "format_not_supplied", "format not found in the library"
			b.Skipped = append(b.Skipped, ap)
			continue
		}
		it := BundleItem{N: len(b.Items) + 1, FormatID: ap.FormatID, LocationID: ap.LocationID, Period: ap.Period, Status: "queued",
			ActCode: entry.ActCode, FormCode: entry.FormCode, Title: entry.Title, LocationName: locName[ap.LocationID],
			Regime: s.comp.Regime(ap.Period), Contractor: ap.Contractor}
		loc := locByID[ap.LocationID]
		it.Client, it.State, it.ActName = s.bundleClientName(a.Org.ID, loc, clients), loc.State, actFolderName(entry.ActCode, entry.Act)
		lay = append(lay, layoutIn{Month: ap.Period, State: it.State, LocationID: ap.LocationID, Location: it.LocationName,
			ActCode: entry.ActCode, ActName: it.ActName, Contractor: ap.Contractor, FormCode: entry.FormCode, Title: entry.Title, FormatID: ap.FormatID})
		b.Items = append(b.Items, it)
	}
	// The zip tree: <YYYY-MM Month>/<State>/<Location>/<Act>/<NN>_<Form No> - <Register>[ (Contractor - X)].
	// Paths are fixed here, once every item is known, so the order numbers are stable.
	for i, p := range layoutBundlePaths(lay) {
		b.Items[i].PDFPath, b.Items[i].XLSXPath = p+".pdf", p+".xlsx"
	}
	b.ZipName = s.bundleZipFileName(b)
	if len(b.Items) > maxBundleItems {
		if len(b.Items) > registerRunMax {
			return Bundle{}, errf(http.StatusUnprocessableEntity, "too_many_items", "a register run is at most %d items", registerRunMax)
		}
		run, err := s.queueRegisterRun(a.Org.ID, b.Items)
		if err != nil {
			return Bundle{}, errf(http.StatusUnprocessableEntity, "register_run_failed", "%s", err.Error())
		}
		return Bundle{ID: run.ID, OrgID: a.Org.ID, Status: "queued_run", Total: run.Total, Request: req, CreatedAt: s.now()}, nil
	}
	b.Total = len(b.Items)
	if b.Total == 0 {
		b.Skipped = s.explainNothingApplicable(a.Org.ID, locs, req, b.Skipped)
		return Bundle{}, &apiError{Status: http.StatusUnprocessableEntity, Code: "no_applicable_formats",
			Msg: "no format is applicable to this request; nothing to prepare", Extra: map[string]any{"not_rendered": b.Skipped}}
	}
	s.quickStamp(&b, origin) // phase 2 Q: preset and the previous version whose unchanged items are reused (bundle_output.go)
	// One org cannot queue unbounded render work for the shared workers.
	s.bundleMu.Lock()
	active, err := s.repo.ListBundlesByStatus("queued", "running")
	if err != nil {
		s.bundleMu.Unlock()
		return Bundle{}, repoErr(err)
	}
	n := 0
	for _, x := range active {
		if x.OrgID == a.Org.ID {
			n++
		}
	}
	if n >= maxActiveBundlesPerOrg {
		s.bundleMu.Unlock()
		if w != nil { // nil for a scheduled run (bundle_saved.go)
			w.Header().Set("Retry-After", "30")
		}
		return Bundle{}, errf(http.StatusTooManyRequests, "too_many_active_bundles", "%d bundles are already being prepared; wait for one to finish", n)
	}
	err = s.repo.PutBundle(b)
	s.bundleMu.Unlock()
	if err != nil {
		return Bundle{}, repoErr(err)
	}
	if e := s.reserveCredits(a, b); e != nil { // phase 2: credit-gated generation (admin_credits.go)
		_ = s.repo.DeleteBundle(b.OrgID, b.ID)
		return Bundle{}, e
	}
	s.jobs.enqueue(b)
	return b, nil
}

// recoverInterruptedBundles marks jobs left queued/running by a restart.
func (s *Server) recoverInterruptedBundles() error {
	bs, err := s.repo.ListBundlesByStatus("queued", "running")
	if err != nil {
		return err
	}
	for _, b := range bs {
		now := s.now()
		b.Status, b.Error, b.FinishedAt = "failed", "interrupted by a server restart; create the bundle again", &now
		for i := range b.Items {
			if b.Items[i].Status == "queued" || b.Items[i].Status == "running" {
				b.Items[i].Status, b.Items[i].Error = "failed", "interrupted"
			}
		}
		if err := s.repo.PutBundle(b); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) finishBundle(b Bundle) {
	zipBytes, zerr := s.assembleZip(b)
	var sha string
	var err error
	if zerr == nil {
		sha, err = s.arts.Put(b.OrgID, "bundles/"+b.ID+".zip", zipBytes)
		zerr = err
	}
	_, err = s.jobs.update(b.OrgID, b.ID, func(x *Bundle) {
		now := s.now()
		x.FinishedAt = &now
		switch {
		case zerr != nil:
			x.Status, x.Error = "failed", "bundle archive could not be assembled: "+truncate(zerr.Error(), 300)
		case x.Done == 0 && opsAllCancelled(x): // phase 2: cancelled by operations
			x.Status = "cancelled"
		case x.Failed == 0:
			x.Status = "done"
		case x.Done == 0:
			x.Status = "failed"
		default:
			x.Status = "partial"
		}
		if zerr == nil {
			x.ZipSHA256, x.ZipSize = sha, int64(len(zipBytes))
		}
	})
	if err != nil {
		log.Printf("platform: bundle %s: %v", b.ID, err)
	}
	s.onBundleFinished(b)    // phase 2: settle credits, notify (admin_credits.go)
	s.quickBundleFinished(b) // phase 2 Q: scheduled preset notification (bundle_saved.go)
}

func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *Server) assembleZip(b Bundle) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mod := s.now()
	add := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	// rendered files
	combined := map[int][]byte{} // item n -> PDF, kept only for the optional combined location PDF
	for _, it := range b.Items {
		if it.Status != "done" {
			continue
		}
		pdf, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, it.N, "pdf"))
		if err != nil {
			return nil, err
		}
		if sha256Hex(pdf) != it.PDFSHA256 {
			return nil, fmt.Errorf("item %d PDF hash mismatch", it.N)
		}
		if b.ZipName != "" && b.Request.CombinedLocationPDF {
			combined[it.N] = pdf
		}
		if err := add(it.PDFPath, pdf); err != nil {
			return nil, err
		}
		if s.excelReleased(b.OrgID, b.ID, it.N) && it.XLSXSHA256 != "" {
			x, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, it.N, "xlsx"))
			if err != nil {
				return nil, err
			}
			if err := add(it.XLSXPath, x); err != nil {
				return nil, err
			}
		}
	}
	// index.csv
	var ic bytes.Buffer
	cw := csv.NewWriter(&ic)
	_ = cw.Write([]string{"n", "status", "location", "act_code", "period", "regime", "form_code", "title", "format_id", "pages", "missing_count", "pdf_path", "xlsx_path", "pdf_sha256", "xlsx_sha256", "error"})
	for _, it := range b.Items {
		pdfPath, xlsxPath := it.PDFPath, it.XLSXPath
		if it.Status != "done" {
			pdfPath, xlsxPath = "", ""
		} else if it.XLSXSHA256 == "" || !s.excelReleased(b.OrgID, b.ID, it.N) {
			xlsxPath = ""
		}
		// phase 2 Q: status "blocked" for a refused item (bundle_output.go)
		row := []string{strconv.Itoa(it.N), quickIndexStatus(it), it.LocationName, it.ActCode, it.Period, it.Regime, it.FormCode, it.Title, it.FormatID,
			strconv.Itoa(it.Pages), strconv.Itoa(it.MissingCount), pdfPath, xlsxPath, it.PDFSHA256, it.XLSXSHA256, it.Error}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		_ = cw.Write(row)
	}
	cw.Flush()
	if err := add("index.csv", ic.Bytes()); err != nil {
		return nil, err
	}
	// validation summary (free tier: mandatory checks, always available)
	// and, when Chromium is configured, the same summary as advisory.pdf.
	advisoryIncluded := false
	if vs, ok := s.validationSummary(b); ok {
		if err := add("validation-summary.json", vs); err != nil {
			return nil, err
		}
		pdf, err := s.bundleAdvisoryPDF(context.Background(), b, vs)
		switch {
		case err == nil:
			if err := add(bundleAdvisoryZipName, pdf); err != nil {
				return nil, err
			}
			advisoryIncluded = true
		case advisoryPrintSkipped(err):
			// The JSON remains. The advisory route can print later.
		default:
			log.Printf("platform: bundle %s advisory: %v", b.ID, err)
		}
	}
	if b.ZipName == "" { // prepared before the layout change: the old root README
		if err := add("README.txt", []byte(s.bundleReadme(b, advisoryIncluded))); err != nil {
			return nil, err
		}
	} else if err := s.addBundleRootFiles(b, advisoryIncluded, combined, add); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Server) validationSummary(b Bundle) ([]byte, bool) {
	ds, locs, e := s.scope(b.OrgID, b.Request.DatasetID, b.Request.LocationIDs, b.Request.Zones)
	if e != nil {
		return nil, false
	}
	periods := []string{}
	for _, p := range periodsBetween(b.Request.PeriodFrom, b.Request.PeriodTo) {
		if contains(ds.Periods, p) {
			periods = append(periods, p)
		}
	}
	sub := filterDataset(ds, locs, periods)
	// The same engine (with the org's validation masters) as bundleChecks,
	// so the advisory lists the findings the register footer counts.
	rep, err := safeCall(func() workforce.ValidationReport {
		return s.compFor(b.OrgID).Validate(sub, locs, periods, workforce.TierFree)
	})
	if err != nil {
		// The checks stopped. The summary and the advisory are still
		// produced and say so; the registers carry the matching footer.
		empty := workforce.ValidationReport{Tier: workforce.TierFree, Findings: []workforce.Finding{}, Unchecked: []string{"The mandatory checks stopped on an internal error and did not complete for this bundle scope."}, Parameters: []workforce.ParamUse{}}
		out, merr := json.MarshalIndent(map[string]any{"tier": "free", "incomplete": true, "note": "Mandatory (free) checks for the bundle scope at the time it was prepared. The checks did not complete.", "report": empty}, "", "  ")
		return out, merr == nil
	}
	out, err := json.MarshalIndent(map[string]any{"tier": "free", "incomplete": len(rep.Incomplete) > 0, "note": "Mandatory (free) checks for the bundle scope at the time it was prepared.", "report": rep}, "", "  ")
	return out, err == nil
}

func (s *Server) bundleReadme(b Bundle, advisoryIncluded bool, notes ...string) string {
	var sb strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&sb, format+"\n", a...) }
	org, _ := s.repo.Org(b.OrgID)
	_, ents, _ := s.effectiveTier(b.OrgID)
	p("RECORDS BUNDLE — %s", bundleStatusText)
	p("==================================================================")
	if len(ents) == 0 {
		p("TEST MODE / TRIAL: prepared without a paid entitlement (trial allowance).")
	} else {
		p("Entitlement: %s tier obtained through TEST-MODE checkout (no real payment was taken).", ents[len(ents)-1].Tier)
	}
	p("")
	p("Organisation: %s", org.Name)
	p("Bundle id:    %s", b.ID)
	p("Prepared at:  %s", s.now().Format(time.RFC3339))
	p("Dataset:      %s", b.Request.DatasetID)
	p("Period:       %s to %s", b.Request.PeriodFrom, b.Request.PeriodTo)
	scope := "all locations"
	if len(b.Request.LocationIDs) > 0 || len(b.Request.Zones) > 0 {
		scope = fmt.Sprintf("locations %v zones %v", b.Request.LocationIDs, b.Request.Zones)
	}
	p("Scope:        %s; acts %v; inspection %q; formats %v", scope, b.Request.ActCodes, b.Request.Inspection, b.Request.FormatIDs)
	p("")
	p("Regime per wage period (substantive calculations):")
	for _, per := range periodsBetween(b.Request.PeriodFrom, b.Request.PeriodTo) {
		p("  %s  %s", per, s.comp.Regime(per))
	}
	p("")
	p("Items: %d total, %d prepared, %d failed", b.Total, b.Done, b.Failed)
	for _, it := range b.Items {
		line := fmt.Sprintf("  [%d] %s — %s %s — %s — %s", it.N, it.LocationName, strings.ToUpper(it.ActCode), it.FormCode, it.Period, it.Status)
		if it.Status == "done" {
			line += fmt.Sprintf(" (%d page(s), %d missing fact(s)) %s", it.Pages, it.MissingCount, it.PDFPath)
		} else if it.Error != "" {
			line += " — error: " + it.Error
		}
		p("%s", line)
	}
	p("")
	p("Missing-fact summary (blank cells in the outputs; supply these facts to complete them):")
	agg := map[string]int{}
	for _, it := range b.Items {
		for k, v := range it.MissingByBinding {
			agg[k] += v
		}
	}
	if len(agg) == 0 {
		p("  none reported")
	}
	keys := sortedKeys(agg)
	sort.SliceStable(keys, func(i, j int) bool { return agg[keys[i]] > agg[keys[j]] })
	for _, k := range keys {
		p("  %-40s %d", k, agg[k])
	}
	p("")
	p("Not rendered (with reasons):")
	if len(b.Skipped) == 0 {
		p("  none")
	}
	for _, sk := range b.Skipped {
		p("  %s @ %s %s — %s: %s", sk.FormatID, s.locationLabel(b.OrgID, sk.LocationID), sk.Period, sk.State, sk.Reason)
	}
	s.quickReadme(p, b) // phase 2 Q: blocked items in plain words, reused items, naming (bundle_output.go)
	p("")
	p("Limitations:")
	p("  * Outputs are prepared from the client's data as supplied.")
	p("  * Blank cells are facts that were not supplied; they were never assumed or defaulted.")
	p("  * Format selection follows the catalogue and the applicability rules at preparation time; verify against the current notified forms.")
	p("  * Pre-code state forms remain in use where a state has not notified final Labour Code rules; see the reasons above.")
	p("  * validation-summary.json lists the mandatory (free) checks for this scope; higher-tier checks are not included.")
	if advisoryIncluded {
		p("  * advisory.pdf is the register advisory for those mandatory checks: the severity score, every finding with its citation, and the counts locked at a higher tier. It is printed with Chromium. It is not the premium advisory and it is not legal advice.")
	} else {
		p("  * advisory.pdf was not included because the Chromium PDF printer was not available when this archive was prepared. The mandatory checks remain in validation-summary.json. The same advisory can be downloaded from the bundle when the printer is available. It is not the premium advisory and it is not legal advice.")
	}
	p("  * index.csv lists every item with SHA-256 hashes of the files in this archive.")
	if b.ZipName != "" {
		p("")
		p("Layout:")
		p("  <YYYY-MM Month>/<State>/<Location>/<Act>/<NN>_<Form No> - <Register name>[ (Contractor - <name>)].pdf")
		p("  NN is the statutory order of the form within its Act folder. A register kept per contractor has one copy per contractor, with the same NN, ordered by contractor name.")
		p("  00_Index.xlsx and 00_Index.pdf next to the month folders list every item,")
		p("  including failed, blocked and not-applicable ones, with the path in this archive, the pages and the reason. A failed item has no PDF.")
	}
	for _, n := range notes {
		p("  * %s", n)
	}
	return sb.String()
}

func (s *Server) locationLabel(orgID, id string) string {
	if l, err := s.repo.Location(orgID, id); err == nil {
		return l.Name
	}
	return id
}

// ---------- read / download ----------

func bundleView(b Bundle) map[string]any {
	return map[string]any{"id": b.ID, "status": b.Status, "done": b.Done, "failed": b.Failed, "total": b.Total, "items": b.Items,
		"not_rendered": b.Skipped, "request": b.Request, "created_at": b.CreatedAt, "finished_at": b.FinishedAt,
		"zip_sha256": b.ZipSHA256, "zip_size": b.ZipSize, "downloaded": b.Downloaded, "error": b.Error,
		"zip_name": bundleDownloadName(b), "origin": b.Origin} // phase 2 Q: preset, previous version, reuse (bundle_output.go)
}

func (s *Server) handleListBundles(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	bs, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []map[string]any{}
	for _, b := range bs {
		if !bundleInScope(a, b) {
			continue
		}
		v := bundleView(b)
		delete(v, "items")
		delete(v, "not_rendered")
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"bundles": out})
	return nil
}

func (s *Server) handleGetBundle(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	v := bundleView(b)
	v["review_state"], v["manifest_hash"] = s.bundleReviewState(a, b), bundleManifestHash(b) // phase 2 B (approvals.go)
	// print_checklist.go (advisory only)
	v["checklist"], v["print_note"] = s.bundleChecklist(a, b), printBlankNote
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) handleBundleItemPDF(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	f := p["file"]
	if !strings.HasSuffix(f, ".pdf") {
		return errNotFoundAPI
	}
	n, err := strconv.Atoi(strings.TrimSuffix(f, ".pdf"))
	if err != nil || n < 1 || n > len(b.Items) {
		return errNotFoundAPI
	}
	it := b.Items[n-1]
	if it.Status != "done" {
		return errf(http.StatusConflict, "item_not_ready", "item %d is %s", n, it.Status)
	}
	pdf, err := s.arts.Get(b.OrgID, itemArtifact(b.ID, n, "pdf"))
	if err != nil {
		return repoErr(err)
	}
	if _, e := s.requireApprovedDownload(a, b); e != nil { // item 3: downloads gated on approval
		return e
	}
	// An item is the same watermarked PDF as in the ZIP, so it is charged
	// like the ZIP: once per bundle, after which every item and the ZIP are free.
	if e := s.chargeDownload(a, b.ID); e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="item-%d.pdf"`, n))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
	return nil
}

func (s *Server) handleDownloadBundle(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, err := s.repo.Bundle(a.Org.ID, p["id"])
	if err != nil {
		return repoErr(err)
	}
	if !bundleInScope(a, b) {
		return errNotFoundAPI
	}
	if b.ZipSHA256 == "" || (b.Status != "done" && b.Status != "partial") {
		return errf(http.StatusConflict, "bundle_not_ready", "bundle is %s; download is available when it is done or partial", b.Status)
	}
	approved, e := s.requireApprovedDownload(a, b) // phase 2 B: org setting (approvals.go)
	if e != nil {
		return e
	}
	data, err := s.arts.Get(b.OrgID, "bundles/"+b.ID+".zip")
	if err != nil {
		return repoErr(err)
	}
	if sha256Hex(data) != b.ZipSHA256 {
		return errf(http.StatusInternalServerError, "integrity", "stored bundle failed its integrity check")
	}
	if e := s.chargeDownload(a, b.ID); e != nil {
		return e
	}
	if !b.Downloaded {
		_, _ = s.jobs.update(a.Org.ID, b.ID, func(x *Bundle) { x.Downloaded = true })
	}
	s.recordMemberReceipt(a, r, "bundle", b.ID, b.ZipSHA256, approved) // phase 2 B (delivery.go)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition("attachment", bundleDownloadName(b)))
	w.Header().Set("X-Content-SHA256", b.ZipSHA256)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// chargeDownload allows the download with an active entitlement, or uses one
// trial allowance the first time a bundle is downloaded. Re-downloads of a
// charged bundle are free.
//
// Charging is a billing change, so only a caller who may create outputs can
// spend the trial allowance; a read-only role can download a bundle that is
// already charged or covered by an entitlement.
func (s *Server) chargeDownload(a *authCtx, bundleID string) *apiError {
	orgID := a.Org.ID
	s.chargeMu.Lock()
	defer s.chargeMu.Unlock()
	_, ents, err := s.effectiveTier(orgID)
	if err != nil {
		return repoErr(err)
	}
	if len(ents) > 0 {
		return nil
	}
	if s.creditsMode(orgID) { // phase 2: credits orgs pay at generation, downloads are free
		return nil
	}
	var denied, forbidden bool
	err = s.repo.UpdateSubscription(orgID, func(sub *Subscription) error {
		if contains(sub.ChargedBundles, bundleID) {
			return errNoChange
		}
		if !a.can("output.create") {
			forbidden = true
			return errNoChange
		}
		if sub.BundlesUsed >= sub.BundleLimit {
			denied = true
			return errNoChange
		}
		sub.BundlesUsed++
		sub.ChargedBundles = append(sub.ChargedBundles, bundleID)
		return nil
	})
	if err != nil && !errors.Is(err, errNoChange) {
		return repoErr(err)
	}
	if forbidden {
		return errForbidden("output.create")
	}
	if denied {
		return &apiError{Status: http.StatusPaymentRequired, Code: "trial_limit_reached",
			Msg:   "the trial allowance of bundle downloads is used up; a Basic (or higher) entitlement is required",
			Extra: map[string]any{"required_tier": workforce.TierBasic}}
	}
	return nil
}

var errNoChange = errors.New("no change")

// bundleInScope reports whether every location of the bundle is one the
// caller may see. Unscoped callers see every bundle of their org.
func bundleInScope(a *authCtx, b Bundle) bool {
	if !a.scoped() {
		return true
	}
	if len(b.Request.LocationIDs) == 0 {
		return false // an org-wide bundle
	}
	for _, id := range b.Request.LocationIDs {
		if !a.inScope(id) {
			return false
		}
	}
	for _, it := range b.Items {
		if !a.inScope(it.LocationID) {
			return false
		}
	}
	return true
}

// payCodesWithoutEmployee lists, sorted and once each, the employee codes of
// wage rows that have no entry among the employees sent to the renderer.
// Those rows still print, but without the person's details (name, father's
// name, designation, dates), so the register says which codes they are.
func payCodesWithoutEmployee(months []workforce.MonthRecord, emps []workforce.Employee) []string {
	known := map[string]bool{}
	for _, e := range emps {
		known[e.Code] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range months {
		c := m.EmployeeCode
		if known[c] || seen[c] {
			continue
		}
		seen[c] = true
		if strings.TrimSpace(c) == "" {
			c = "(blank)"
		}
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// missingEmployeeNote is the register's warning for pay rows whose employee
// code is not in the employee list; it names up to ten codes.
func missingEmployeeNote(codes []string) string {
	list := codes
	more := ""
	if len(list) > 10 {
		list, more = list[:10], fmt.Sprintf(" and %d more", len(codes)-10)
	}
	word := "code"
	if len(codes) > 1 {
		word = "codes"
	}
	return "Pay rows for employee " + word + " " + strings.Join(list, ", ") + more + " are not in the employee list; printed without their employee details."
}

// explainNothingApplicable makes sure a 422 no_applicable_formats names a
// reason for every requested format (AI-R-03, sweep 2bcae11: five formats
// came back with an empty not_rendered list). A format the resolver dropped
// without a row is explained here: not in the library, for another state
// than the selected locations, outside its validity dates, or filtered out
// by the request. With no format ids, one row says why nothing applied.
func (s *Server) explainNothingApplicable(orgID string, locs []workforce.Location, req workforce.BundleRequest, skipped []workforce.Applicability) []workforce.Applicability {
	covered := map[string]bool{}
	for _, sk := range skipped {
		covered[sk.FormatID] = true
	}
	lib := s.libFor(orgID)
	states := []string{}
	seen := map[string]bool{}
	for _, l := range locs {
		if len(req.LocationIDs) > 0 && !slices.Contains(req.LocationIDs, l.ID) {
			continue
		}
		if !seen[l.State] {
			seen[l.State] = true
			states = append(states, l.State)
		}
	}
	locID := ""
	if len(locs) > 0 {
		locID = locs[0].ID
	}
	period := req.PeriodFrom
	for _, id := range req.FormatIDs {
		if covered[id] {
			continue
		}
		covered[id] = true
		why := ""
		f, ok := lib.Get(id)
		switch {
		case !ok:
			why = "format not found in the library"
		case f.State != "Central" && !slices.Contains(states, f.State):
			why = fmt.Sprintf("format is for %s; the selected location(s) are in %s", f.State, strings.Join(states, ", "))
		case f.ValidTo != "" && f.ValidTo < req.PeriodFrom || f.ValidFrom != "" && f.ValidFrom > req.PeriodTo+"-31":
			why = fmt.Sprintf("format is valid %s to %s, outside the requested period", orDash(f.ValidFrom), orDash(f.ValidTo))
		case len(req.ActCodes) > 0 && !slices.Contains(req.ActCodes, f.ActCode):
			why = "format's act " + f.ActCode + " is not among the requested acts"
		default:
			why = "format does not apply to the selected location(s), establishment types or inspection for this period"
		}
		skipped = append(skipped, workforce.Applicability{FormatID: id, LocationID: locID, Period: period, State: "not_applicable", Reason: why})
	}
	if len(skipped) == 0 {
		skipped = append(skipped, workforce.Applicability{LocationID: locID, Period: period, State: "not_applicable",
			Reason: "no format in the library applies to the selected location(s), acts, inspection and period"})
	}
	return skipped
}
