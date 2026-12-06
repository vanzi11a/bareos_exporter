package main

import (
	"github.com/prometheus/client_golang/prometheus"

	log "github.com/sirupsen/logrus"
	"strconv"
)

type bareosMetrics struct {
	TotalJobs             *prometheus.Desc
	TotalFiles            *prometheus.Desc
	TotalBytes            *prometheus.Desc
	LastJobBytes          *prometheus.Desc
	LastJobFiles          *prometheus.Desc
	LastJobErrors         *prometheus.Desc
	LastJobStartTimestamp *prometheus.Desc
	LastJobEndTimestamp   *prometheus.Desc
	LastJobStatus         *prometheus.Desc

	PoolBytes   *prometheus.Desc
	PoolVolumes *prometheus.Desc

	QueueJobs    *prometheus.Desc
	ActiveJobAge *prometheus.Desc

	connection catalog
}

// catalog is the data the collector reads from the Bareos catalog; implemented by Connection.
type catalog interface {
	JobList() ([]JobInfo, error)
	LastJob(lookup *JobInfo) (*LastJob, error)
	LastSuccessfulJob(lookup *JobInfo) (*LastJob, error)
	LastSuccessfulFullJob(lookup *JobInfo) (*LastJob, error)
	LastConsolidation(lookup *JobInfo) (*LastJob, error)
	LastSuccessfulConsolidation(lookup *JobInfo) (*LastJob, error)
	JobStates() ([]string, error)
	PoolInfo() ([]PoolInfo, error)
	QueueStates() ([]QueueState, error)
	ActiveJobs() ([]ActiveJob, error)
}

type jobLabels []string

var jobInfoLabelNames = jobLabels{"jobname", "jobtype", "client", "fileset"}

func (jobInfo JobInfo) toLabels() jobLabels {
	return jobLabels{jobInfo.JobName, string(jobInfo.JobType), jobInfo.ClientName, jobInfo.FileSetName}
}

func (s jobLabels) newAppend(label string) jobLabels {
	cpy := make(jobLabels, len(s), len(s)+1)
	copy(cpy, s)
	cpy = append(cpy, label)
	return cpy
}

var jobInfoAndWhichLabelNames = jobInfoLabelNames.newAppend("last_selector")

var poolInfoLabelNames = jobLabels{"pool", "prunable", "expired"}

func (poolInfo PoolInfo) toLabels() jobLabels {
	return jobLabels{poolInfo.Name, strconv.FormatBool(poolInfo.Prunable), strconv.FormatBool(poolInfo.Expired)}
}

func bareosCollector(conn catalog) *bareosMetrics {
	return &bareosMetrics{
		TotalJobs: prometheus.NewDesc("bareos_jobs_run",
			"Total backup jobs for jobname",
			jobInfoLabelNames, nil,
		),
		TotalFiles: prometheus.NewDesc("bareos_files_saved",
			"Total files saved for during all jobs combined",
			jobInfoLabelNames, nil,
		),
		TotalBytes: prometheus.NewDesc("bareos_bytes_saved",
			"Total bytes saved for during all jobs combined",
			jobInfoLabelNames, nil,
		),
		LastJobBytes: prometheus.NewDesc("bareos_last_job_bytes_saved",
			"Bytes saved during last backup",
			jobInfoAndWhichLabelNames, nil,
		),
		LastJobFiles: prometheus.NewDesc("bareos_last_job_files_saved",
			"Files saved during last job",
			jobInfoAndWhichLabelNames, nil,
		),
		LastJobErrors: prometheus.NewDesc("bareos_last_job_errors",
			"Errors occurred during last job",
			jobInfoAndWhichLabelNames, nil,
		),
		LastJobStartTimestamp: prometheus.NewDesc("bareos_last_job_start_unix_timestamp",
			"Execution start timestamp of last job",
			jobInfoAndWhichLabelNames, nil,
		),
		LastJobEndTimestamp: prometheus.NewDesc("bareos_last_job_end_unix_timestamp",
			"Execution end timestamp of last job",
			jobInfoAndWhichLabelNames, nil,
		),
		LastJobStatus: prometheus.NewDesc("bareos_last_job_status",
			"Status of the last job",
			jobInfoAndWhichLabelNames.newAppend("status"), nil,
		),
		PoolBytes: prometheus.NewDesc("bareos_pool_bytes",
			"Total bytes saved in a pool",
			poolInfoLabelNames, nil,
		),
		PoolVolumes: prometheus.NewDesc("bareos_pool_volumes",
			"Total volumes in a pool",
			poolInfoLabelNames, nil,
		),
		QueueJobs: prometheus.NewDesc("bareos_queue_jobs",
			"Jobs queued in the director (waiting) or started (running), from the catalog",
			[]string{"state"}, nil,
		),
		ActiveJobAge: prometheus.NewDesc("bareos_active_job_age_seconds",
			"Time a job spends waiting (since its schedule time) or running (since its start time)",
			[]string{"jobname", "client", "state"}, nil,
		),
		connection: conn,
	}
}

func (collector *bareosMetrics) Describe(ch chan<- *prometheus.Desc) {
	ch <- collector.TotalJobs
	ch <- collector.TotalFiles
	ch <- collector.TotalBytes

	ch <- collector.LastJobBytes
	ch <- collector.LastJobFiles
	ch <- collector.LastJobErrors
	ch <- collector.LastJobStartTimestamp
	ch <- collector.LastJobEndTimestamp
	ch <- collector.LastJobStatus

	ch <- collector.PoolBytes
	ch <- collector.PoolVolumes

	ch <- collector.QueueJobs
	ch <- collector.ActiveJobAge
}

func (collector *bareosMetrics) Collect(ch chan<- prometheus.Metric) {

	var jobs, jobsErr = collector.connection.JobList()

	if jobsErr != nil {
		log.WithFields(log.Fields{
			"method": "JobList",
		}).Error(jobsErr)
	} else {

		for _, jobInfo := range jobs {
			ch <- prometheus.MustNewConstMetric(collector.TotalJobs, prometheus.CounterValue, float64(jobInfo.TotalCount), jobInfo.toLabels()...)
			ch <- prometheus.MustNewConstMetric(collector.TotalBytes, prometheus.CounterValue, float64(jobInfo.TotalBytes), jobInfo.toLabels()...)
			ch <- prometheus.MustNewConstMetric(collector.TotalFiles, prometheus.CounterValue, float64(jobInfo.TotalFiles), jobInfo.toLabels()...)

			lastJob, lastJobErr := collector.connection.LastJob(&jobInfo)
			lastSuccessfulJob, lastSuccessfulJobErr := collector.connection.LastSuccessfulJob(&jobInfo)
			lastSuccessfulFullJob, lastSuccessfulFullJobErr := collector.connection.LastSuccessfulFullJob(&jobInfo)

			if lastJobErr != nil {
				log.WithFields(log.Fields{
					"job":    jobInfo,
					"method": "LastJob",
				}).Error(lastJobErr)
			} else {
				collector.collectLastJob(ch, jobInfo, lastJob, "last")
			}

			if lastSuccessfulJobErr != nil {
				log.WithFields(log.Fields{
					"job":    jobInfo,
					"method": "LastSuccessfulJob",
				}).Error(lastSuccessfulJobErr)
			} else {
				collector.collectLastJob(ch, jobInfo, lastSuccessfulJob, "last_successful")
			}

			if lastSuccessfulFullJobErr != nil {
				log.WithFields(log.Fields{
					"job":    jobInfo,
					"method": "LastSuccessfulFullJob",
				}).Error(lastSuccessfulFullJobErr)
			} else {
				collector.collectLastJob(ch, jobInfo, lastSuccessfulFullJob, "last_successful_full")
			}

			for _, selector := range []struct {
				label  string
				lookup func(*JobInfo) (*LastJob, error)
			}{
				{"last_consolidation", collector.connection.LastConsolidation},
				{"last_successful_consolidation", collector.connection.LastSuccessfulConsolidation},
			} {
				if job, err := selector.lookup(&jobInfo); err != nil {
					log.WithFields(log.Fields{
						"job":    jobInfo,
						"method": selector.label,
					}).Error(err)
				} else {
					collector.collectLastJob(ch, jobInfo, job, selector.label)
				}
			}
		}
	}

	var poolInfoList, poolInfoErr = collector.connection.PoolInfo()

	if poolInfoErr != nil {
		log.WithFields(log.Fields{
			"method": "PoolInfo",
		}).Error(poolInfoErr)
	} else {

		for _, poolInfo := range poolInfoList {
			ch <- prometheus.MustNewConstMetric(collector.PoolBytes, prometheus.CounterValue, float64(poolInfo.Bytes), poolInfo.toLabels()...)
			ch <- prometheus.MustNewConstMetric(collector.PoolVolumes, prometheus.CounterValue, float64(poolInfo.Volumes), poolInfo.toLabels()...)
		}
	}

	if queueStates, err := collector.connection.QueueStates(); err != nil {
		log.WithFields(log.Fields{
			"method": "QueueStates",
		}).Error(err)
	} else {
		for _, state := range queueStates {
			ch <- prometheus.MustNewConstMetric(collector.QueueJobs, prometheus.GaugeValue, float64(state.Jobs), state.State)
		}
	}

	if activeJobs, err := collector.connection.ActiveJobs(); err != nil {
		log.WithFields(log.Fields{
			"method": "ActiveJobs",
		}).Error(err)
	} else {
		for _, job := range activeJobs {
			ch <- prometheus.MustNewConstMetric(collector.ActiveJobAge, prometheus.GaugeValue, float64(job.AgeSeconds), job.JobName, job.ClientName, job.State)
		}
	}
}

func (collector *bareosMetrics) collectLastJob(ch chan<- prometheus.Metric, jobInfo JobInfo, lastJob *LastJob, whichLabel string) {
	if lastJob == nil {
		return
	}

	labels := jobInfo.toLabels().newAppend(whichLabel)

	ch <- prometheus.MustNewConstMetric(collector.LastJobBytes, prometheus.CounterValue, float64(lastJob.JobBytes), labels...)
	ch <- prometheus.MustNewConstMetric(collector.LastJobFiles, prometheus.CounterValue, float64(lastJob.JobFiles), labels...)
	ch <- prometheus.MustNewConstMetric(collector.LastJobErrors, prometheus.CounterValue, float64(lastJob.JobErrors), labels...)
	ch <- prometheus.MustNewConstMetric(collector.LastJobStartTimestamp, prometheus.CounterValue, float64(lastJob.JobStartDate.Unix()), labels...)
	ch <- prometheus.MustNewConstMetric(collector.LastJobEndTimestamp, prometheus.CounterValue, float64(lastJob.JobEndDate.Unix()), labels...)

	var bareosTerminationStates, bareosTerminationStatesErr = collector.connection.JobStates()

	if bareosTerminationStatesErr != nil {
		log.WithFields(log.Fields{
			"job":    jobInfo,
			"method": "JobStates",
		}).Error(bareosTerminationStatesErr)
	} else {
		for _, terminationState := range bareosTerminationStates {
			var state = float64(0)
			if lastJob != nil {
				if terminationState == lastJob.JobStatus {
					state = 1
				}
			}

			ch <- prometheus.MustNewConstMetric(collector.LastJobStatus, prometheus.CounterValue, state, labels.newAppend(terminationState)...)

		}
	}
}
