# bareos_exporter

[![CI](https://github.com/vanzi11a/bareos_exporter/actions/workflows/ci.yml/badge.svg)](https://github.com/vanzi11a/bareos_exporter/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/vanzi11a/bareos_exporter)](https://github.com/vanzi11a/bareos_exporter/releases/latest)
[![Go Report Card](https://goreportcard.com/badge/github.com/vanzi11a/bareos_exporter)](https://goreportcard.com/report/github.com/vanzi11a/bareos_exporter)

[Prometheus](https://github.com/prometheus) exporter for the [Bareos](https://www.bareos.com) backup system.

The exporter reads the Bareos **catalog database** directly; it does not talk to the director.
Only a **PostgreSQL** catalog is supported: Bareos dropped MySQL/MariaDB, and so did this exporter
in 2.0.0. For a MySQL catalog use an older exporter, e.g. upstream [roock/bareos_exporter](https://github.com/roock/bareos_exporter).

A read-only database user is enough:

```sql
CREATE ROLE bareos_exporter LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE bareos TO bareos_exporter;
GRANT USAGE ON SCHEMA public TO bareos_exporter;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO bareos_exporter;
```

## Installation

### Binaries

Download an archive for your platform (Linux, macOS, Windows, FreeBSD; amd64, arm64, Linux armv7)
from the [releases page](https://github.com/vanzi11a/bareos_exporter/releases/latest) and verify it with `checksums.txt`.

```bash
./bareos_exporter -dsn 'postgres://bareos_exporter:password@db-host/bareos?timezone=Europe/Berlin'
curl localhost:9625/metrics
```

### Docker

Images for `linux/amd64` and `linux/arm64` are published to the GitHub Container Registry:
`ghcr.io/vanzi11a/bareos_exporter` with tags `latest`, `X`, `X.Y` and `X.Y.Z` for releases and `main` for the current development state.

```bash
docker run -d --name bareos_exporter -p 9625:9625 ghcr.io/vanzi11a/bareos_exporter:latest \
    -dsn 'postgres://bareos_exporter:password@db-host/bareos?timezone=Europe/Berlin'
```

### From source

```bash
go install github.com/vanzi11a/bareos_exporter/v2@latest
```

## Flags

| Name               | Description                                                                                                                                             | Default              |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------- |
| dsn                | PostgreSQL connection string understood by [pgx](https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib), URL or `key=value` form                            | `postgres://bareos`  |
| port               | Port to listen on                                                                                                                                       | `9625`               |
| endpoint           | Path of the metrics endpoint                                                                                                                            | `/metrics`           |
| job-discovery-days | Number of days to look in the history to discover active jobs. Only jobs that have last run this number of days will be considered for data reporting. | `7`                  |
| log-level          | `debug`, `info`, `warn` or `error`                                                                                                                      | `info`               |
| version            | Print version information and exit                                                                                                                     |                      |
| dbtype             | **Deprecated**, kept for existing setups: `pgx` is accepted and ignored, `mysql` is rejected                                                            | `pgx`                |

## Time zone

Bareos stores times in the director's local time without a time zone. Set the director's time zone on the
connection, or the timestamps and ages will be off by its UTC offset:

```
-dsn 'postgres://user:password@host/bareos?timezone=Europe/Moscow'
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

### Exporter metrics

* `bareos_exporter_build_info`: Always 1, labels `version`, `revision`, `branch`, `goversion`, `goos`, `goarch`, `tags`

### Metrics for pools

These metrics are aggregates for all volumes in a pool

Metrics:

* `bareos_pool_bytes`: Number of bytes stored in a pool
* `bareos_pool_volumes`: Number of volumes stored in a pool

Labels:

* `pool`: The pool which the volumes are member of
* `prunable`: `true` or `false` depending on whether there are still jobs referencing the counted volumes
* `expired`: `true` or `false` depending on whether the volume has expired or not

## Grafana

[`grafana-bareos.json`](grafana-bareos.json) is a dashboard for these metrics; it is also included in the release archives.

## Development

Requirements: Go (version from `go.mod`) and Docker (on macOS e.g. [OrbStack](https://orbstack.dev)).

```bash
go build -o bareos_exporter .
golangci-lint run --build-tags integration
go test ./...                       # unit tests
go test -tags integration ./...     # starts PostgreSQL in Docker, BAREOS_TEST_PG_IMAGE selects the image
```

The integration tests and the docker compose environment share the catalog fixtures in
[`development/postgres/`](development/postgres) (schema, test data and reproductions of reported issues):

```bash
docker compose -f development/docker-compose.postgres.yml up --build -d
curl "http://$(docker compose -f development/docker-compose.postgres.yml port bareos_exporter 9625)/metrics"
docker compose -f development/docker-compose.postgres.yml down -v   # -v to re-run the init SQL
```

Pull requests run lint, unit tests, integration tests on PostgreSQL 14 and 18, and the Docker build.

## Releasing

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org) (`feat:`, `fix:`, `feat!:` …).
[release-please](https://github.com/googleapis/release-please) keeps a Release PR with the next version and the
changelog up to date. Merging it tags the release; [GoReleaser](https://goreleaser.com) then attaches the binaries
and pushes the Docker images. Merge pull requests with a merge commit or a conventional squash title so that
release-please sees the change types.

## Credits

Forked from [gmueller2000privat/bareos_exporter](https://github.com/gmueller2000privat/bareos_exporter),
which builds on the work of [roock](https://github.com/roock/bareos_exporter),
[vierbergenlars](https://github.com/vierbergenlars/bareos_exporter) and
[dreyau](https://github.com/dreyau/bareos_exporter). MIT licensed, see [LICENSE](LICENSE).
