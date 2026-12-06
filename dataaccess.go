package main

import (
	"database/sql"
	"fmt"
	"time"

	log "github.com/sirupsen/logrus"
)

// Connection to database, and database specific queries
type Connection struct {
	db               *sql.DB
	queries          *sqlQueries
	jobDiscoveryDays int
}

type sqlQueries struct {
	JobList               string
	LastJob               string
	LastSuccessfulJob     string
	LastSuccessfulFullJob string
	// Consolidation runs as a VirtualFull job under the name of the consolidated job:
	// level f while running or when it failed, level F once it succeeded. Bareos then
	// backdates StartTime/EndTime to the newest consolidated job, so a successful one is
	// recognised by StartTime < SchedTime, and SchedTime/RealEndTime are reported instead.
	LastConsolidation           string
	LastSuccessfulConsolidation string
	PoolInfo                    string
	JobStates                   string
	QueueStates                 string
	ActiveJobs                  string
}

var queries map[string]*sqlQueries = map[string]*sqlQueries{
	"mysql": {
		JobList:                     "SELECT j.Name, j.Type, j.ClientId, COALESCE(c.Name, ''), COALESCE(f.FileSet, ''), COUNT(*), SUM(j.JobBytes), SUM(j.JobFiles) FROM Job j LEFT JOIN Client c ON c.ClientId = j.ClientId LEFT JOIN FileSet f ON f.FileSetId = j.FileSetId GROUP BY j.Name, j.Type, j.ClientId, c.Name, f.FileSet HAVING MAX(j.SchedTime) >= ?",
		LastJob:                     "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.StartTime, COALESCE(j.EndTime, NOW()) FROM Job j LEFT JOIN FileSet f ON f.FileSetId = j.FileSetId WHERE j.Name = ? AND j.ClientId = ? AND COALESCE(f.FileSet, '') = ? AND j.JobStatus <> 'C' ORDER BY j.StartTime IS NULL, j.StartTime DESC, j.JobId DESC LIMIT 1",
		LastSuccessfulJob:           "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.StartTime, COALESCE(j.EndTime, NOW()) FROM Job j LEFT JOIN FileSet f ON f.FileSetId = j.FileSetId WHERE j.Name = ? AND j.ClientId = ? AND COALESCE(f.FileSet, '') = ? AND j.JobStatus <> 'C' AND j.JobStatus IN('T', 'W') ORDER BY j.StartTime IS NULL, j.StartTime DESC, j.JobId DESC LIMIT 1",
		LastSuccessfulFullJob:       "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.StartTime, COALESCE(j.EndTime, NOW()) FROM Job j LEFT JOIN FileSet f ON f.FileSetId = j.FileSetId WHERE j.Name = ? AND j.ClientId = ? AND COALESCE(f.FileSet, '') = ? AND j.JobStatus <> 'C' AND j.JobStatus IN('T', 'W') AND j.Level = 'F' ORDER BY j.StartTime IS NULL, j.StartTime DESC, j.JobId DESC LIMIT 1",
		LastConsolidation:           "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.SchedTime, COALESCE(j.RealEndTime, NOW()) FROM Job j LEFT JOIN FileSet f ON f.FileSetId = j.FileSetId WHERE j.Name = ? AND j.ClientId = ? AND COALESCE(f.FileSet, '') = ? AND j.JobStatus <> 'C' AND (j.Level = 'f' OR (j.Level = 'F' AND j.StartTime < j.SchedTime)) ORDER BY j.SchedTime DESC, j.JobId DESC LIMIT 1",
		LastSuccessfulConsolidation: "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.SchedTime, COALESCE(j.RealEndTime, NOW()) FROM Job j LEFT JOIN FileSet f ON f.FileSetId = j.FileSetId WHERE j.Name = ? AND j.ClientId = ? AND COALESCE(f.FileSet, '') = ? AND j.JobStatus <> 'C' AND (j.Level = 'f' OR (j.Level = 'F' AND j.StartTime < j.SchedTime)) AND j.JobStatus IN('T', 'W') ORDER BY j.SchedTime DESC, j.JobId DESC LIMIT 1",
		PoolInfo:                    "SELECT p.name, sum(m.volbytes) AS bytes, count(*) AS volumes, CASE WHEN m.mediaid NOT IN (SELECT DISTINCT MediaId FROM JobMedia) THEN 1 ELSE 0 END AS prunable, COALESCE(TIMESTAMPADD(SECOND, m.volretention, m.lastwritten) < NOW(), false) AS expired FROM Media m LEFT JOIN Pool p ON m.poolid = p.poolid GROUP BY p.name, prunable, expired",
		JobStates:                   "SELECT JobStatus FROM Status",
		QueueStates:                 "SELECT s.state, COUNT(j.JobId) FROM (SELECT 'C' AS code, 'waiting' AS state UNION ALL SELECT 'R', 'running') s LEFT JOIN Job j ON j.JobStatus = s.code GROUP BY s.state",
		ActiveJobs:                  "SELECT j.Name, COALESCE(c.Name, ''), CASE j.JobStatus WHEN 'C' THEN 'waiting' ELSE 'running' END AS state, TIMESTAMPDIFF(SECOND, MIN(CASE j.JobStatus WHEN 'C' THEN j.SchedTime ELSE j.StartTime END), NOW()) FROM Job j LEFT JOIN Client c ON c.ClientId = j.ClientId WHERE j.JobStatus IN ('C', 'R') GROUP BY 1, 2, 3",
	},
	"pgx": {
		JobList:                     "SELECT j.Name, j.Type, j.ClientId, COALESCE(c.Name, ''), COALESCE(f.FileSet, ''), COUNT(*), SUM(j.JobBytes), SUM(j.JobFiles) FROM job j LEFT JOIN client c ON c.ClientId = j.ClientId LEFT JOIN fileset f ON f.FileSetId = j.FileSetId  GROUP BY j.Name, j.Type, j.ClientId, c.Name, f.FileSet HAVING MAX(j.SchedTime) >= $1",
		LastJob:                     "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.StartTime::timestamptz, COALESCE(j.EndTime::timestamptz, NOW()) FROM job j LEFT JOIN fileset f ON f.FileSetId = j.FileSetId WHERE j.Name = $1 AND j.ClientId = $2 AND COALESCE(f.FileSet, '') = $3 AND j.JobStatus <> 'C' ORDER BY j.StartTime IS NULL, j.StartTime DESC, j.JobId DESC LIMIT 1",
		LastSuccessfulJob:           "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.StartTime::timestamptz, COALESCE(j.EndTime::timestamptz, NOW()) FROM job j LEFT JOIN fileset f ON f.FileSetId = j.FileSetId WHERE j.Name = $1 AND j.ClientId = $2 AND COALESCE(f.FileSet, '') = $3 AND j.JobStatus <> 'C' AND j.JobStatus IN('T', 'W') ORDER BY j.StartTime IS NULL, j.StartTime DESC, j.JobId DESC LIMIT 1",
		LastSuccessfulFullJob:       "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.StartTime::timestamptz, COALESCE(j.EndTime::timestamptz, NOW()) FROM job j LEFT JOIN fileset f ON f.FileSetId = j.FileSetId WHERE j.Name = $1 AND j.ClientId = $2 AND COALESCE(f.FileSet, '') = $3 AND j.JobStatus <> 'C' AND j.JobStatus IN('T', 'W') AND j.Level = 'F' ORDER BY j.StartTime IS NULL, j.StartTime DESC, j.JobId DESC LIMIT 1",
		LastConsolidation:           "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.SchedTime::timestamptz, COALESCE(j.RealEndTime::timestamptz, NOW()) FROM job j LEFT JOIN fileset f ON f.FileSetId = j.FileSetId WHERE j.Name = $1 AND j.ClientId = $2 AND COALESCE(f.FileSet, '') = $3 AND j.JobStatus <> 'C' AND (j.Level = 'f' OR (j.Level = 'F' AND j.StartTime < j.SchedTime)) ORDER BY j.SchedTime DESC, j.JobId DESC LIMIT 1",
		LastSuccessfulConsolidation: "SELECT j.JobStatus, j.JobBytes, j.JobFiles, j.JobErrors, j.SchedTime::timestamptz, COALESCE(j.RealEndTime::timestamptz, NOW()) FROM job j LEFT JOIN fileset f ON f.FileSetId = j.FileSetId WHERE j.Name = $1 AND j.ClientId = $2 AND COALESCE(f.FileSet, '') = $3 AND j.JobStatus <> 'C' AND (j.Level = 'f' OR (j.Level = 'F' AND j.StartTime < j.SchedTime)) AND j.JobStatus IN('T', 'W') ORDER BY j.SchedTime DESC, j.JobId DESC LIMIT 1",
		PoolInfo:                    "SELECT p.name, sum(m.volbytes) AS bytes, count(m) AS volumes, (not exists(select * from jobmedia jm where jm.mediaid = m.mediaid)) AS prunable, COALESCE((m.lastwritten + (m.volretention * interval '1s')) < NOW(), false) as expired FROM media m LEFT JOIN pool p ON m.poolid = p.poolid GROUP BY p.name, prunable, expired",
		JobStates:                   "SELECT JobStatus FROM status",
		QueueStates:                 "SELECT s.state, COUNT(j.JobId) FROM (VALUES ('C', 'waiting'), ('R', 'running')) AS s(code, state) LEFT JOIN job j ON j.JobStatus = s.code GROUP BY s.state",
		ActiveJobs:                  "SELECT j.Name, COALESCE(c.Name, ''), CASE j.JobStatus WHEN 'C' THEN 'waiting' ELSE 'running' END AS state, EXTRACT(EPOCH FROM NOW() - MIN(CASE j.JobStatus WHEN 'C' THEN j.SchedTime ELSE j.StartTime END)::timestamptz)::bigint FROM job j LEFT JOIN client c ON c.ClientId = j.ClientId WHERE j.JobStatus IN ('C', 'R') GROUP BY 1, 2, 3",
	},
}

// GetConnection opens a new db connection
func GetConnection(databaseType string, connectionString string, jobDiscoveryDays int) (*Connection, error) {
	selectedQueries := queries[databaseType]

	if selectedQueries == nil {
		return nil, fmt.Errorf("Unknown database type %s", databaseType)
	}

	db, err := sql.Open(databaseType, connectionString)

	if err != nil {
		return nil, err
	}

	err = db.Ping()
	if err != nil {
		return nil, err
	}

	return &Connection{
		db:               db,
		queries:          selectedQueries,
		jobDiscoveryDays: jobDiscoveryDays,
	}, nil
}

func (connection Connection) JobList() ([]JobInfo, error) {
	date := time.Now().AddDate(0, 0, -connection.jobDiscoveryDays).Format("2006-01-02")
	results, err := connection.execQuery(connection.queries.JobList, date)

	if err != nil {
		return nil, err
	}

	defer results.Close()

	var jobs []JobInfo

	for results.Next() {
		var jobInfo JobInfo
		err = results.Scan(&jobInfo.JobName, &jobInfo.JobType, &jobInfo.clientId, &jobInfo.ClientName, &jobInfo.FileSetName, &jobInfo.TotalCount, &jobInfo.TotalBytes, &jobInfo.TotalFiles)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, jobInfo)
	}

	return jobs, nil
}

func (connection Connection) execQuery(query string, args ...interface{}) (*sql.Rows, error) {
	results, err := connection.db.Query(query, args...)
	if err != nil {
		log.WithFields(log.Fields{
			"query": query,
			"args":  args,
		}).Error(err)
	}
	return results, err
}

func (connection Connection) execJobLookupQuery(query string, lookup *JobInfo) (*sql.Rows, error) {
	return connection.execQuery(query, lookup.JobName, lookup.clientId, lookup.FileSetName)
}

func (connection Connection) execLastJobLookupQuery(query string, lookup *JobInfo) (*LastJob, error) {
	results, err := connection.execJobLookupQuery(query, lookup)
	if err != nil {
		return nil, err
	}
	defer results.Close()

	if !results.Next() {
		return nil, results.Err()
	}

	var lastJob LastJob
	var startDate, endDate sql.NullTime
	err = results.Scan(&lastJob.JobStatus, &lastJob.JobBytes, &lastJob.JobFiles, &lastJob.JobErrors, &startDate, &endDate)
	if err != nil {
		return nil, err
	}
	// A job canceled before it started has no StartTime
	lastJob.JobStartDate = startDate.Time
	lastJob.JobEndDate = endDate.Time

	return &lastJob, nil
}

// LastJob returns metrics for latest executed server backup
func (connection Connection) LastJob(lookup *JobInfo) (*LastJob, error) {
	return connection.execLastJobLookupQuery(connection.queries.LastJob, lookup)
}

// LastSuccessfulJob returns metrics for latest successfully executed server backup
func (connection Connection) LastSuccessfulJob(lookup *JobInfo) (*LastJob, error) {
	return connection.execLastJobLookupQuery(connection.queries.LastSuccessfulJob, lookup)
}

// LastSuccessfulFullJob returns metrics for latest successfully executed server backup with level Full
func (connection Connection) LastSuccessfulFullJob(lookup *JobInfo) (*LastJob, error) {
	return connection.execLastJobLookupQuery(connection.queries.LastSuccessfulFullJob, lookup)
}

// LastConsolidation returns metrics for the latest consolidation (VirtualFull) of an always incremental job
func (connection Connection) LastConsolidation(lookup *JobInfo) (*LastJob, error) {
	return connection.execLastJobLookupQuery(connection.queries.LastConsolidation, lookup)
}

// LastSuccessfulConsolidation returns metrics for the latest successful consolidation (VirtualFull)
func (connection Connection) LastSuccessfulConsolidation(lookup *JobInfo) (*LastJob, error) {
	return connection.execLastJobLookupQuery(connection.queries.LastSuccessfulConsolidation, lookup)
}

func (connection Connection) JobStates() ([]string, error) {
	results, err := connection.execQuery(connection.queries.JobStates)

	if err != nil {
		return nil, err
	}

	defer results.Close()

	var states []string

	for results.Next() {
		var state string
		err = results.Scan(&state)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}

	return states, nil
}

type poolInfoState struct {
	Prunable bool
	Expired  bool
}

func (connection Connection) PoolInfo() ([]PoolInfo, error) {
	results, err := connection.execQuery(connection.queries.PoolInfo)
	if err != nil {
		return nil, err
	}
	defer results.Close()

	var poolInfoList []PoolInfo
	for results.Next() {
		var poolInfo PoolInfo
		err = results.Scan(&poolInfo.Name, &poolInfo.Bytes, &poolInfo.Volumes, &poolInfo.Prunable, &poolInfo.Expired)
		if err != nil {
			return nil, err
		}
		poolInfoList = append(poolInfoList, poolInfo)
	}

	return fillMissingPoolStates(poolInfoList), nil
}

// fillMissingPoolStates adds empty entries so that every pool has all four
// prunable/expired combinations.
func fillMissingPoolStates(poolInfoList []PoolInfo) []PoolInfo {
	poolInfoStates := make(map[string][]poolInfoState)
	for _, poolInfo := range poolInfoList {
		poolInfoStates[poolInfo.Name] = append(poolInfoStates[poolInfo.Name], poolInfoState{
			Prunable: poolInfo.Prunable,
			Expired:  poolInfo.Expired,
		})
	}

	for poolName, states := range poolInfoStates {
		missingStates := createMissingStates(states)
		for _, missingState := range missingStates {
			poolInfoList = append(poolInfoList, PoolInfo{
				Name:     poolName,
				Prunable: missingState.Prunable,
				Expired:  missingState.Expired,
				Volumes:  0,
				Bytes:    0,
			})
		}
	}

	return poolInfoList
}

var allPoolInfoStates []poolInfoState = []poolInfoState{
	{
		Prunable: false,
		Expired:  false,
	},
	{
		Prunable: true,
		Expired:  false,
	},
	{
		Prunable: false,
		Expired:  true,
	},
	{
		Prunable: true,
		Expired:  true,
	},
}

func createMissingStates(lst []poolInfoState) []poolInfoState {
	var missingStates []poolInfoState
	for _, infoState := range allPoolInfoStates {
		if !hasState(lst, infoState) {
			missingStates = append(missingStates, infoState)
		}
	}
	return missingStates
}

func hasState(lst []poolInfoState, itm poolInfoState) bool {
	for _, i := range lst {
		if i.Prunable == itm.Prunable && i.Expired == itm.Expired {
			return true
		}
	}
	return false
}

// QueueStates returns the number of queued (waiting) and running jobs.
// The catalog only knows C (record created, job queued) and R (started); the
// waiting reasons (max jobs, media, storage...) exist in the director's memory only.
func (connection Connection) QueueStates() ([]QueueState, error) {
	results, err := connection.execQuery(connection.queries.QueueStates)
	if err != nil {
		return nil, err
	}
	defer results.Close()

	var states []QueueState
	for results.Next() {
		var state QueueState
		if err = results.Scan(&state.State, &state.Jobs); err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, results.Err()
}

// ActiveJobs returns waiting and running jobs with the time spent in that state:
// since the schedule time for waiting jobs, since the start time for running ones.
func (connection Connection) ActiveJobs() ([]ActiveJob, error) {
	results, err := connection.execQuery(connection.queries.ActiveJobs)
	if err != nil {
		return nil, err
	}
	defer results.Close()

	var jobs []ActiveJob
	for results.Next() {
		var job ActiveJob
		if err = results.Scan(&job.JobName, &job.ClientName, &job.State, &job.AgeSeconds); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, results.Err()
}

// Close the database connection
func (connection Connection) Close() error {
	return connection.db.Close()
}
