// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"testing"
	"time"

	"interim-registers/workforce"
)

// rcScaleDataset is the converted form of U's synthetic 250-column register
// (platform/mapping_scale_test.go): identity, designation, days worked,
// basic, the 240 allowance heads summed into one earning, gross, total
// deductions and net, one month; joining date, attendance, payment date and
// skill are not in the register.
func rcScaleDataset(n int, locs []workforce.Location) workforce.Dataset {
	emps := make([]workforce.Employee, n)
	months := make([]workforce.MonthRecord, n)
	for i := 0; i < n; i++ {
		code := fmt.Sprintf("E%06d", i+1)
		loc := locs[i%len(locs)].ID
		emps[i] = workforce.Employee{Code: code, Name: "Synthetic Employee " + code, Designation: "Operator", LocationID: loc, Gender: "M"}
		basic := 15000 + i%9000
		allow := 6000 + i%5000
		gross := basic + allow
		if i%50 == 0 {
			gross += 100 // a planted gross mismatch every 50th employee
		}
		months[i] = workforce.MonthRecord{EmployeeCode: code, LocationID: loc, Period: "2026-09", DaysWorked: "26", DaysPayable: "30",
			Earnings: map[string]string{"basic": fmt.Sprintf("%d.00", basic), "other_allowance": fmt.Sprintf("%d.00", allow)},
			Gross:    fmt.Sprintf("%d.00", gross), TotalDeduct: "1800.00", NetPaid: fmt.Sprintf("%d.00", gross-1800), Source: "upload:scale row " + fmt.Sprint(i+2)}
	}
	return workforce.Dataset{ID: "ds-scale", Origin: "upload", Periods: []string{"2026-09"}, Employees: emps, Months: months}
}

func rcScaleLocations() []workforce.Location {
	var out []workforce.Location
	for i, st := range []string{"Karnataka", "Maharashtra", "Tamil Nadu", "Haryana", "Telangana", "Gujarat", "Delhi", "West Bengal"} {
		out = append(out, workforce.Location{ID: fmt.Sprintf("L%d", i+1), Name: "Synthetic site " + st, State: st, City: "Synthetic city", EstablishmentTypes: []string{"shop"}})
	}
	return out
}

// rcHeapPeak samples the heap in use until stop is called.
func rcHeapPeak() (stop func() uint64) {
	done := make(chan struct{})
	res := make(chan uint64, 1)
	go func() {
		var peak uint64
		var ms runtime.MemStats
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			runtime.ReadMemStats(&ms)
			if ms.HeapInuse > peak {
				peak = ms.HeapInuse
			}
			select {
			case <-done:
				res <- peak
				return
			case <-tick.C:
			}
		}
	}()
	return func() uint64 { close(done); return <-res }
}

func TestValidateScale100k(t *testing.T) {
	if testing.Short() || os.Getenv("RECORDS_SCALE_TESTS") != "1" {
		t.Skip("load test: set RECORDS_SCALE_TESTS=1")
	}
	locs := rcScaleLocations()
	d := rcScaleDataset(100_000, locs)
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	t.Logf("dataset in memory: %d MB", ms.HeapInuse>>20)
	e := eng_(t)
	// With the reference run, its report (members cleared) is kept only as a
	// hash so the streaming run is measured without it in memory.
	refHash, refMembers := "", -1
	if os.Getenv("RECORDS_SCALE_UNCHUNKED") == "1" {
		stop := rcHeapPeak()
		start := time.Now()
		rep := GroupFindings(e.Validate(d, locs, []string{"2026-09"}, workforce.TierFree), d, FindingGroupMin)
		peak := stop()
		t.Logf("unchunked (Validate + GroupFindings): %s, peak heap %d MB, %d findings (%d before grouping)", time.Since(start).Round(time.Millisecond), peak>>20, len(rep.Findings), rep.FindingsBeforeGrouping)
		refMembers = 0
		for i := range rep.Findings {
			refMembers += len(rep.Findings[i].Members)
			rep.Findings[i].Members = nil
		}
		refHash = rcHash(t, rep)
		rep = workforce.ValidationReport{}
		runtime.GC()
	}
	spill, err := os.CreateTemp(t.TempDir(), "spill-*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer spill.Close()
	stop := rcHeapPeak()
	start := time.Now()
	rep, err := e.ValidateGrouped(d, locs, []string{"2026-09"}, workforce.TierFree, workforce.GroupOptions{Min: FindingGroupMin, Spill: spill})
	peak := stop()
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&ms)
	t.Logf("live after (report held): %d MB; register blocks %d, stop-run %d", ms.HeapInuse>>20, len(rep.RegisterBlocks), len(rep.StopRunBy))
	fi, _ := spill.Stat()
	t.Logf("streaming (ValidateGrouped): %s, peak heap %d MB, %d findings (%d before grouping), spill %d MB", time.Since(start).Round(time.Millisecond), peak>>20, len(rep.Findings), rep.FindingsBeforeGrouping, fi.Size()>>20)
	if refHash != "" {
		if got := rcHash(t, rep); got != refHash {
			t.Errorf("streaming report hash %s differs from the unchunked %s", got, refHash)
		}
		if rows := rcSpillLines(t, spill); rows != refMembers {
			t.Errorf("spill holds %d member rows, unchunked report %d", rows, refMembers)
		}
		t.Logf("identical to unchunked: report hash %s, %d member rows", refHash[:16], refMembers)
	}
	if budget := uint64(1500) << 20; peak > budget {
		t.Errorf("peak heap %d MB over the 1.5 GB budget", peak>>20)
	}
}

// rcSpillLines counts the spill rows that are members of a grouped finding.
func rcSpillLines(t *testing.T, f *os.File) int {
	t.Helper()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("rewind spill: %v", err)
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	n := 0
	for sc.Scan() {
		var row SpillRow
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			t.Fatalf("decode spill row: %v", err)
		}
		if row.Group != "" {
			n++
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read spill: %v", err)
	}
	return n
}
