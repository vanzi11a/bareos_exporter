# bareos_exporter

[![Go Report Card](https://goreportcard.com/badge/github.com/roock/bareos_exporter)](https://goreportcard.com/report/github.com/roock/bareos_exporter)

[Prometheus](https://github.com/prometheus) exporter for [bareos](https://github.com/bareos) data recovery system

## [`Dockerfile`](./Dockerfile)

## Usage with [docker](https://hub.docker.com/r/vierbergenlnars/bareos_exporter)

1. Create a file containing your mysql password and mount it inside `/bareos_exporter/pw/auth`
2. **(optional)** [Overwrite](https://docs.docker.com/engine/reference/run/#env-environment-variables) default args using ENV variables
3. Run docker image as follows

```bash
docker run --name bareos_exporter -p 9625:9625 -d ghcr.io/roock/bareos_exporter:latest -dbtype mysql -dsn mysql://user:password@host/dbname
```

## Metrics

### Aggregated metrics for all jobs

These metrics are aggregated across all jobs with the same name, type, client and fileset that are in the catalog.

Metrics:

* `bareos_jobs_run`: Total number of jobs that have run with the parameters from the labels
* `bareos_files_saved`: Total number of files saved during all backups with the parameters from the labels
* `bareos_bytes_saved`: Toal number of bytes saved during all backups with the parameters from the labels

Labels:

* `jobname`: Name of the job
* `jobtype`: Type indication of the job (`B` is backup, `O` is consolidate, `R` is restore)
* `client`: Name of the client of the job
* `fileset`: Name of the fileset of the job

### Metrics for the latest job

These metrics are for the latest job with the same name, type, client and fileset.

The `whichjob` label indicates what criterium was used to select the latest job.

Metrics:

* `bareos_last_job_bytes_saved`: Number of bytes saved during the latest job
* `bareos_last_job_files_saved`: Number of files saved during the latest job
* `bareos_last_job_errors`: Number of errors that occured during the latest job
* `bareos_last_job_start_unix_timestamp`: Timestamp of the start time of the latest job
* `bareos_last_job_end_unix_timestamp`: Timestamp of the end time of the latest job
* `bareos_last_job_status`: Current status of the latest job. This is a binary metric (0 or 1) The value will be 1 only for the `status` label that currently applies for the job

Labels:

* `jobname`: Name of the job
* `jobtype`: Type indication of the job (`B` is backup, `O` is consolidate, `R` is restore)
* `client`: Name of the client of the job
* `fileset`: Name of the fileset of the job
* `last_selector`: Selector used for determining the last job
  * `last`: The started job with the highest start time (queued jobs are reported by the queue metrics below)
  * `last_successful`: The job with the highest start time that terminated succesfully
  * `last_successful_full`: The job with the highest start time that terminated succesfully and is a full backup
  * `last_consolidation`: The latest consolidation (VirtualFull started by a Consolidate job) of an always incremental job, successful or not
  * `last_successful_consolidation`: The latest consolidation that terminated succesfully

For the consolidation selectors, the start and end timestamps are the real schedule and end times of the
VirtualFull: Bareos backdates the start and end time of a successful VirtualFull to those of the newest
consolidated job. Jobs that were never consolidated have no consolidation metrics.

A selector with no matching job (e.g. a job that never had a successful full backup) is not exported.
Jobs without a fileset (consolidate, restore) are reported with `fileset=""`.

### Metrics for the job queue

The catalog only knows that a job is queued (status `C`, record created) or started (status `R`).
Why a job waits (maximum concurrent jobs, priorities, a volume to mount...) is kept in the director's
memory only, and a job blocked after it started, e.g. waiting for a new volume, stays `R`.

Metrics:

* `bareos_queue_jobs`: Number of jobs per `state`: `waiting` (queued, not started yet) or `running`. Both states are always exported.
* `bareos_active_job_age_seconds`: Time a job spends in its `state`: since its schedule time when `waiting`, since its start time when `running`

Labels of `bareos_active_job_age_seconds`:

* `jobname`: Name of the job
* `client`: Name of the client of the job
* `state`: `waiting` or `running`

### Metrics for pools

These metrics are aggregates for all volumes in a pool

Metrics:

* `bareos_pool_bytes`: Number of bytes stored in a pool
* `bareos_pool_volumes`: Number of volumes stored in a pool

Labels:

* `pool`: The pool which the volumes are member of
* `prunable`: `true` or `false` depending on whether there are still jobs referencing the counted volumes
* `expired`: `true` or `false` depending on whether the volume has expired or not

## Flags

| Name               | Description                                                                                                                                            | Default       |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------- |
| port               | Bareos exporter port                                                                                                                                   | `9625`        |
| endpoint           | Bareos exporter endpoint.                                                                                                                              | `/metrics`    |
| dbtype             | Database type (`mysql` or `pgx` for PostgreSQL)                                                                                                        | `pgx`         |
| dsn                | Data source name understood by [go-sql-driver/mysql] or [jakec/pgx]                                                                                    | `postgres://` |
| job-discovery-days | Number of days to look in the history to discover active jobs. Only jobs that have last run this number of days will be considered for data reporting. | 7             |

## Time zone

Bareos stores times in the director's local time without a time zone. With PostgreSQL, set the
director's time zone on the connection, or the timestamps and ages will be off by its UTC offset:

```
-dsn 'postgres://user:password@host/bareos?timezone=Europe/Moscow'
```

## TODO

* [ ] Write some tests.
