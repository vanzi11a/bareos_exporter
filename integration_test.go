//go:build integration

package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// Integration tests run the real queries against a PostgreSQL catalog seeded
// with development/postgres/*.sql (the same fixtures docker compose uses).
//
//	go test -tags integration ./...
//
// BAREOS_TEST_PG_IMAGE selects the PostgreSQL image (default postgres:17).

// The server and the connection use a non-UTC zone, like a director outside UTC:
// Bareos stores local times without a zone and the exporter must read them in that zone.
const testTimezone = "Asia/Tokyo"

// Fixture times are relative to the init time; allow for container start-up and test duration.
const timeTolerance = 3 * time.Minute

var testDSN string

func TestMain(m *testing.M) {
	os.Exit(runIntegration(m))
}

func runIntegration(m *testing.M) int {
	ctx := context.Background()

	image := os.Getenv("BAREOS_TEST_PG_IMAGE")
	if image == "" {
		image = "postgres:17"
	}

	scripts, err := filepath.Glob("development/postgres/*.sql")
	if err != nil || len(scripts) == 0 {
		fmt.Fprintln(os.Stderr, "no init scripts found:", err)
		return 1
	}
	sort.Strings(scripts)

	ctr, err := postgres.Run(ctx, image,
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.WithDatabase("bareos"),
		postgres.WithOrderedInitScripts(scripts...),
		testcontainers.WithCmdArgs("-c", "timezone="+testTimezone),
		postgres.BasicWaitStrategies(),
	)
	defer func() {
		if err := testcontainers.TerminateContainer(ctr); err != nil {
			fmt.Fprintln(os.Stderr, "terminate container:", err)
		}
	}()
	if err != nil {
		fmt.Fprintln(os.Stderr, "start postgres:", err)
		return 1
	}

	testDSN, err = ctr.ConnectionString(ctx, "sslmode=disable", "timezone="+testTimezone)
	if err != nil {
		fmt.Fprintln(os.Stderr, "connection string:", err)
		return 1
	}

	return m.Run()
}

func openTestConnection(t *testing.T, jobDiscoveryDays int) *Connection {
	t.Helper()
	conn, err := GetConnection("pgx", testDSN, jobDiscoveryDays)
	if err != nil {
		t.Fatalf("GetConnection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func findJob(t *testing.T, jobs []JobInfo, name, fileset string) *JobInfo {
	t.Helper()
	for i := range jobs {
		if jobs[i].JobName == name && jobs[i].FileSetName == fileset {
			return &jobs[i]
		}
	}
	t.Fatalf("job %q (fileset %q) not in job list", name, fileset)
	return nil
}

func assertTimeNear(t *testing.T, what string, got time.Time, want time.Time) {
	t.Helper()
	if d := got.Sub(want); math.Abs(float64(d)) > float64(timeTolerance) {
		t.Errorf("%s = %v, want %v (off by %v)", what, got, want, d)
	}
}

func jobKeys(jobs []JobInfo) []string {
	keys := make([]string, 0, len(jobs))
	for _, j := range jobs {
		keys = append(keys, fmt.Sprintf("%s/%s/%s/%s", j.JobName, j.JobType, j.ClientName, j.FileSetName))
	}
	sort.Strings(keys)
	return keys
}

func TestJobList(t *testing.T) {
	tests := []struct {
		days int
		want []string
	}{
		{20, []string{
			"Consolidate/O/c2-fd/",
			"c1-fs1/B/c1-fd/FileSet1",
			"c1-fs2/B/c1-fd/FileSet2",
			"c1-fsx/B/c1-fd/FileSet2",
			"c1-fsx/B/c1-fd/FileSet3",
			"c2-ai/B/c2-fd/FileSet3",
			"c2-fs1/B/c2-fd/FileSet1",
			"c2-run/B/c2-fd/FileSet3",
			"c2-sel/B/c2-fd/FileSet3",
			"cx-fsx/B/c1-fd/FileSetX",
		}},
		// Jobs scheduled last 11+ days ago (c1-fs1, c1-fs2, c2-fs1) drop out
		{7, []string{
			"Consolidate/O/c2-fd/",
			"c1-fsx/B/c1-fd/FileSet2",
			"c1-fsx/B/c1-fd/FileSet3",
			"c2-ai/B/c2-fd/FileSet3",
			"c2-run/B/c2-fd/FileSet3",
			"c2-sel/B/c2-fd/FileSet3",
			"cx-fsx/B/c1-fd/FileSetX",
		}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d days", tt.days), func(t *testing.T) {
			jobs, err := openTestConnection(t, tt.days).JobList()
			if err != nil {
				t.Fatal(err)
			}
			if got := jobKeys(jobs); strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("JobList() =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestJobListTotals(t *testing.T) {
	jobs, err := openTestConnection(t, 20).JobList()
	if err != nil {
		t.Fatal(err)
	}

	sel := findJob(t, jobs, "c2-sel", "FileSet3")
	if sel.TotalCount != 5 || sel.TotalBytes != 1250 || sel.TotalFiles != 125 {
		t.Errorf("c2-sel totals = %d jobs, %d bytes, %d files; want 5, 1250, 125", sel.TotalCount, sel.TotalBytes, sel.TotalFiles)
	}

	// issue 10: two filesets with the same name (different md5) are one group
	if x := findJob(t, jobs, "cx-fsx", "FileSetX"); x.TotalCount != 2 {
		t.Errorf("cx-fsx count = %d, want 2", x.TotalCount)
	}
}

func TestLastJobSelectors(t *testing.T) {
	conn := openTestConnection(t, 20)
	jobs, err := conn.JobList()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	day := 24 * time.Hour

	type want struct {
		status     string
		bytes      int64
		errors     int64
		start, end time.Time
	}
	tests := []struct {
		job, fileset, selector string
		lookup                 func(*JobInfo) (*LastJob, error)
		want                   *want // nil: no job
	}{
		// last skips the queued (C) job and the canceled job that never started
		{"c2-sel", "FileSet3", "last", conn.LastJob, &want{"E", 50, 3, now.Add(-day), now.Add(-day + time.Hour)}},
		{"c2-sel", "FileSet3", "last_successful", conn.LastSuccessfulJob, &want{"T", 200, 0, now.Add(-2 * day), now.Add(-2*day + time.Hour)}},
		{"c2-sel", "FileSet3", "last_successful_full", conn.LastSuccessfulFullJob, &want{"T", 1000, 0, now.Add(-3 * day), now.Add(-3*day + time.Hour)}},
		{"c2-sel", "FileSet3", "last_consolidation", conn.LastConsolidation, nil},
		{"c2-sel", "FileSet3", "last_successful_consolidation", conn.LastSuccessfulConsolidation, nil},

		// running job: no EndTime, reported as now
		{"c2-run", "FileSet3", "last", conn.LastJob, &want{"R", 10, 0, now.Add(-2 * time.Hour), now}},
		{"c2-run", "FileSet3", "last_successful", conn.LastSuccessfulJob, nil},

		// consolidations
		{"c2-ai", "FileSet3", "last", conn.LastJob, &want{"R", 0, 0, now.Add(-time.Hour), now}},
		// backdated successful VirtualFull ties with c2-ai.2 on StartTime, higher JobId wins
		{"c2-ai", "FileSet3", "last_successful", conn.LastSuccessfulJob, &want{"T", 5000, 0, now.Add(-4 * day), now.Add(-4*day + time.Hour)}},
		{"c2-ai", "FileSet3", "last_successful_full", conn.LastSuccessfulFullJob, &want{"T", 5000, 0, now.Add(-4 * day), now.Add(-4*day + time.Hour)}},
		{"c2-ai", "FileSet3", "last_consolidation", conn.LastConsolidation, &want{"R", 0, 0, now.Add(-time.Hour), now}},
		// reported with SchedTime/RealEndTime instead of the backdated Start/EndTime
		{"c2-ai", "FileSet3", "last_successful_consolidation", conn.LastSuccessfulConsolidation, &want{"T", 5000, 0, now.Add(-2 * day), now.Add(-2*day + 30*time.Minute)}},

		// job without a fileset
		{"Consolidate", "", "last", conn.LastJob, &want{"T", 0, 0, now.Add(-2 * day), now.Add(-2*day + time.Minute)}},
	}
	for _, tt := range tests {
		t.Run(tt.job+"/"+tt.selector, func(t *testing.T) {
			got, err := tt.lookup(findJob(t, jobs, tt.job, tt.fileset))
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("got %+v, want no job", got)
				}
				return
			}
			if got == nil {
				t.Fatal("got no job")
			}
			if got.JobStatus != tt.want.status || got.JobBytes != tt.want.bytes || got.JobErrors != tt.want.errors {
				t.Errorf("got status %q, %d bytes, %d errors; want %q, %d, %d",
					got.JobStatus, got.JobBytes, got.JobErrors, tt.want.status, tt.want.bytes, tt.want.errors)
			}
			assertTimeNear(t, "start", got.JobStartDate, tt.want.start)
			assertTimeNear(t, "end", got.JobEndDate, tt.want.end)
		})
	}
}

func TestJobStates(t *testing.T) {
	states, err := openTestConnection(t, 20).JobStates()
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 26 {
		t.Errorf("got %d job states, want 26: %v", len(states), states)
	}
}

func TestPoolInfo(t *testing.T) {
	pools, err := openTestConnection(t, 20).PoolInfo()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, p := range pools {
		got[fmt.Sprintf("%s prunable=%t expired=%t", p.Name, p.Prunable, p.Expired)] = p.Volumes
	}
	// Pool1-0100 (issue 9) has never been written: not expired
	want := map[string]int64{
		"Pool1 prunable=false expired=false": 1,
		"Pool1 prunable=false expired=true":  3,
		"Pool1 prunable=true expired=false":  2,
		"Pool1 prunable=true expired=true":   0,
		"Pool2 prunable=false expired=false": 1,
		"Pool2 prunable=false expired=true":  3,
		"Pool2 prunable=true expired=false":  0,
		"Pool2 prunable=true expired=true":   0,
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("PoolInfo() volumes =\n%v\nwant\n%v", got, want)
	}
}

func TestQueueStates(t *testing.T) {
	states, err := openTestConnection(t, 20).QueueStates()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, s := range states {
		got[s.State] = s.Jobs
	}
	if want := map[string]int64{"waiting": 1, "running": 2}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("QueueStates() = %v, want %v", got, want)
	}
}

func TestActiveJobs(t *testing.T) {
	jobs, err := openTestConnection(t, 20).ActiveJobs()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, j := range jobs {
		got[j.JobName+"/"+j.ClientName+"/"+j.State] = j.AgeSeconds
	}
	want := map[string]time.Duration{
		"c2-sel/c2-fd/waiting": time.Hour,
		"c2-run/c2-fd/running": 2 * time.Hour,
		"c2-ai/c2-fd/running":  time.Hour,
	}
	if len(got) != len(want) {
		t.Fatalf("ActiveJobs() = %v, want keys of %v", got, want)
	}
	for key, age := range want {
		gotAge, ok := got[key]
		if !ok {
			t.Errorf("ActiveJobs() missing %s: %v", key, got)
			continue
		}
		if d := time.Duration(gotAge)*time.Second - age; math.Abs(float64(d)) > float64(timeTolerance) {
			t.Errorf("%s age = %ds, want ~%v", key, gotAge, age)
		}
	}
}

func TestCollectorAgainstCatalog(t *testing.T) {
	c := bareosCollector(openTestConnection(t, 20))

	expected := `
# HELP bareos_queue_jobs Jobs queued in the director (waiting) or started (running), from the catalog
# TYPE bareos_queue_jobs gauge
bareos_queue_jobs{state="running"} 2
bareos_queue_jobs{state="waiting"} 1
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(expected), "bareos_queue_jobs"); err != nil {
		t.Error(err)
	}

	// 10 job groups
	if n := testutil.CollectAndCount(c, "bareos_jobs_run"); n != 10 {
		t.Errorf("bareos_jobs_run: got %d series, want 10", n)
	}
	// one-hot over 26 states for each exported selector
	selectors := testutil.CollectAndCount(c, "bareos_last_job_bytes_saved")
	if n := testutil.CollectAndCount(c, "bareos_last_job_status"); n != selectors*26 {
		t.Errorf("bareos_last_job_status: got %d series, want %d", n, selectors*26)
	}
	if n := testutil.CollectAndCount(c, "bareos_pool_volumes"); n != 8 {
		t.Errorf("bareos_pool_volumes: got %d series, want 8", n)
	}
}
