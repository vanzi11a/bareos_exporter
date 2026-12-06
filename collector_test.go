package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

var errFake = errors.New("fake catalog error")

// fakeCatalog returns canned data. A nil *LastJob means "no matching job".
type fakeCatalog struct {
	jobs    []JobInfo
	jobsErr error

	last, lastSuccessful, lastSuccessfulFull       *LastJob
	lastConsolidation, lastSuccessfulConsolidation *LastJob
	lastErr, lastConsolidationErr                  error

	states    []string
	statesErr error

	pools    []PoolInfo
	poolsErr error

	queue    []QueueState
	queueErr error

	active    []ActiveJob
	activeErr error
}

func (f *fakeCatalog) JobList() ([]JobInfo, error)                  { return f.jobs, f.jobsErr }
func (f *fakeCatalog) LastJob(*JobInfo) (*LastJob, error)           { return f.last, f.lastErr }
func (f *fakeCatalog) LastSuccessfulJob(*JobInfo) (*LastJob, error) { return f.lastSuccessful, nil }
func (f *fakeCatalog) LastSuccessfulFullJob(*JobInfo) (*LastJob, error) {
	return f.lastSuccessfulFull, nil
}

func (f *fakeCatalog) LastConsolidation(*JobInfo) (*LastJob, error) {
	return f.lastConsolidation, f.lastConsolidationErr
}

func (f *fakeCatalog) LastSuccessfulConsolidation(*JobInfo) (*LastJob, error) {
	return f.lastSuccessfulConsolidation, nil
}
func (f *fakeCatalog) JobStates() ([]string, error)       { return f.states, f.statesErr }
func (f *fakeCatalog) PoolInfo() ([]PoolInfo, error)      { return f.pools, f.poolsErr }
func (f *fakeCatalog) QueueStates() ([]QueueState, error) { return f.queue, f.queueErr }
func (f *fakeCatalog) ActiveJobs() ([]ActiveJob, error)   { return f.active, f.activeErr }

func testJob() JobInfo {
	return JobInfo{
		JobType:    "B",
		JobName:    "job1",
		ClientName: "c1-fd",
		JobLookup:  JobLookup{FileSetName: "fs1", clientId: 1},
		TotalCount: 3,
		TotalBytes: 300,
		TotalFiles: 30,
	}
}

func lastJob(status string, bytes int64, start, end int64) *LastJob {
	return &LastJob{
		JobStatus:    status,
		JobBytes:     bytes,
		JobFiles:     bytes / 10,
		JobErrors:    0,
		JobStartDate: time.Unix(start, 0),
		JobEndDate:   time.Unix(end, 0),
	}
}

func TestCollectorJobMetrics(t *testing.T) {
	fake := &fakeCatalog{
		jobs:           []JobInfo{testJob()},
		last:           lastJob("E", 50, 1000, 1100),
		lastSuccessful: lastJob("T", 200, 500, 600),
		// lastSuccessfulFull, lastSuccessfulConsolidation: no job -> not exported
		lastConsolidationErr: errFake, // error -> selector skipped, the rest still emitted
		states:               []string{"T", "E"},
	}

	expected := `
# HELP bareos_jobs_run Total backup jobs for jobname
# TYPE bareos_jobs_run counter
bareos_jobs_run{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B"} 3
# HELP bareos_bytes_saved Total bytes saved for during all jobs combined
# TYPE bareos_bytes_saved counter
bareos_bytes_saved{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B"} 300
# HELP bareos_files_saved Total files saved for during all jobs combined
# TYPE bareos_files_saved counter
bareos_files_saved{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B"} 30
# HELP bareos_last_job_bytes_saved Bytes saved during last backup
# TYPE bareos_last_job_bytes_saved counter
bareos_last_job_bytes_saved{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last"} 50
bareos_last_job_bytes_saved{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful"} 200
# HELP bareos_last_job_files_saved Files saved during last job
# TYPE bareos_last_job_files_saved counter
bareos_last_job_files_saved{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last"} 5
bareos_last_job_files_saved{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful"} 20
# HELP bareos_last_job_errors Errors occurred during last job
# TYPE bareos_last_job_errors counter
bareos_last_job_errors{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last"} 0
bareos_last_job_errors{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful"} 0
# HELP bareos_last_job_start_unix_timestamp Execution start timestamp of last job
# TYPE bareos_last_job_start_unix_timestamp counter
bareos_last_job_start_unix_timestamp{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last"} 1000
bareos_last_job_start_unix_timestamp{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful"} 500
# HELP bareos_last_job_end_unix_timestamp Execution end timestamp of last job
# TYPE bareos_last_job_end_unix_timestamp counter
bareos_last_job_end_unix_timestamp{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last"} 1100
bareos_last_job_end_unix_timestamp{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful"} 600
# HELP bareos_last_job_status Status of the last job
# TYPE bareos_last_job_status counter
bareos_last_job_status{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last",status="E"} 1
bareos_last_job_status{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last",status="T"} 0
bareos_last_job_status{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful",status="E"} 0
bareos_last_job_status{client="c1-fd",fileset="fs1",jobname="job1",jobtype="B",last_selector="last_successful",status="T"} 1
`
	err := testutil.CollectAndCompare(bareosCollector(fake), strings.NewReader(expected),
		"bareos_jobs_run", "bareos_bytes_saved", "bareos_files_saved",
		"bareos_last_job_bytes_saved", "bareos_last_job_files_saved", "bareos_last_job_errors",
		"bareos_last_job_start_unix_timestamp", "bareos_last_job_end_unix_timestamp", "bareos_last_job_status")
	if err != nil {
		t.Error(err)
	}
}

func TestCollectorJobStatesErrorKeepsOtherLastJobMetrics(t *testing.T) {
	fake := &fakeCatalog{
		jobs:      []JobInfo{testJob()},
		last:      lastJob("T", 50, 1000, 1100),
		statesErr: errFake,
	}
	c := bareosCollector(fake)
	if n := testutil.CollectAndCount(c, "bareos_last_job_status"); n != 0 {
		t.Errorf("bareos_last_job_status: got %d series, want 0", n)
	}
	if n := testutil.CollectAndCount(c, "bareos_last_job_bytes_saved"); n != 1 {
		t.Errorf("bareos_last_job_bytes_saved: got %d series, want 1", n)
	}
}

func TestCollectorPoolAndQueueMetrics(t *testing.T) {
	fake := &fakeCatalog{
		jobsErr: errFake, // job metrics are skipped, the other groups are still emitted
		pools: []PoolInfo{
			{Name: "Pool1", Volumes: 2, Bytes: 100, Prunable: false, Expired: true},
		},
		queue: []QueueState{{State: "running", Jobs: 1}, {State: "waiting", Jobs: 0}},
		active: []ActiveJob{
			{JobName: "job1", ClientName: "c1-fd", State: "running", AgeSeconds: 60},
		},
	}

	expected := `
# HELP bareos_pool_bytes Total bytes saved in a pool
# TYPE bareos_pool_bytes counter
bareos_pool_bytes{expired="true",pool="Pool1",prunable="false"} 100
# HELP bareos_pool_volumes Total volumes in a pool
# TYPE bareos_pool_volumes counter
bareos_pool_volumes{expired="true",pool="Pool1",prunable="false"} 2
# HELP bareos_queue_jobs Jobs queued in the director (waiting) or started (running), from the catalog
# TYPE bareos_queue_jobs gauge
bareos_queue_jobs{state="running"} 1
bareos_queue_jobs{state="waiting"} 0
# HELP bareos_active_job_age_seconds Time a job spends waiting (since its schedule time) or running (since its start time)
# TYPE bareos_active_job_age_seconds gauge
bareos_active_job_age_seconds{client="c1-fd",jobname="job1",state="running"} 60
`
	c := bareosCollector(fake)
	err := testutil.CollectAndCompare(c, strings.NewReader(expected),
		"bareos_pool_bytes", "bareos_pool_volumes", "bareos_queue_jobs", "bareos_active_job_age_seconds")
	if err != nil {
		t.Error(err)
	}
	if n := testutil.CollectAndCount(c, "bareos_jobs_run"); n != 0 {
		t.Errorf("bareos_jobs_run: got %d series, want 0", n)
	}
}

func TestCollectorAllErrors(t *testing.T) {
	fake := &fakeCatalog{
		jobsErr:   errFake,
		poolsErr:  errFake,
		queueErr:  errFake,
		activeErr: errFake,
	}
	if n := testutil.CollectAndCount(bareosCollector(fake)); n != 0 {
		t.Errorf("got %d series, want 0", n)
	}
}
