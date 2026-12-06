# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

Prometheus exporter for the Bareos backup system. It reads the Bareos **catalog database** directly (PostgreSQL only — MySQL was dropped in 2.0.0, Bareos no longer supports it) — it never talks to the director. Single `main` package, module `github.com/vanzi11a/bareos_exporter/v2`, Go version from `go.mod`; lint is golangci-lint v2 (`.golangci.yml`).

## Commands

```bash
go build -o bareos_exporter .          # binary is gitignored
golangci-lint run --build-tags integration
go test ./...                           # unit tests (fake catalog, no DB)
go test -tags integration ./...         # PostgreSQL via testcontainers; needs Docker (OrbStack locally)
BAREOS_TEST_PG_IMAGE=postgres:14 go test -tags integration ./...

# Run locally against a catalog
./bareos_exporter -dsn 'postgres://user:pw@host/bareos?timezone=Europe/Moscow'
curl localhost:9625/metrics

# Release dry run
docker run --rm -v "$PWD:/src" -w /src -v /var/run/docker.sock:/var/run/docker.sock goreleaser/goreleaser release --snapshot --clean
```

Tests:
- `collector_test.go` — `bareosCollector` against `fakeCatalog` (the `catalog` interface in `collector.go`), compared with `prometheus/testutil`.
- `integration_test.go` (`//go:build integration`) — real queries on a container seeded with `development/postgres/*.sql`, server and connection in a non-UTC zone. Fixture times are relative to `NOW()` at init, so time assertions use a tolerance.
- `development/postgres/04-selectors.sql` holds the selector/consolidation/queue fixtures; `03-issue-*.sql` are reproductions of upstream issues. The same files seed the docker compose environment:

```bash
docker compose -f development/docker-compose.postgres.yml up --build -d
docker compose -f development/docker-compose.postgres.yml port bareos_exporter 9625   # find the mapped port
docker compose -f development/docker-compose.postgres.yml down -v   # -v needed to re-run init SQL
```

When adding a regression case, add the SQL to `development/postgres/` and a test in `integration_test.go`.

## Architecture

- `main.go` — flags (`-dbtype` is deprecated: `pgx` accepted, `mysql` rejected), slog setup, opens the `Connection`, registers the collector and `bareos_exporter_build_info`, serves `promhttp` and a landing page. Version info comes from ldflags into `github.com/prometheus/common/version`.
- `dataaccess.go` — `Connection` plus the `queries` struct (PostgreSQL only, driver `pgx` from `pgx/v5/stdlib`). Timestamps need `::timestamptz` casts.
- `collector.go` — `bareosMetrics` implements `prometheus.Collector` over the `catalog` interface. Everything is queried live on each scrape (no caching); errors from one query are logged and that metric group is skipped, the rest still emit.
- `types.go` — row structs. `JobLookup.clientId` is unexported on purpose (used in lookups, not as a label).
- `grafana-bareos.json` — dashboard consuming the metrics; update it if metric/label names change.

### Scrape flow

1. `JobList` groups jobs by (name, type, clientId, fileset) and keeps only groups with a `SchedTime` within `-job-discovery-days`.
2. For each group, one query per `last_selector` (`last`, `last_successful`, `last_successful_full`, `last_consolidation`, `last_successful_consolidation`) returns at most one row; no row ⇒ that selector is not exported. All share `execLastJobLookupQuery` with params (name, clientId, fileset).
3. `bareos_last_job_status` is a one-hot metric over every code in the catalog's `Status` table (re-queried per selector).
4. Pool, queue-state, and active-job queries are independent of the job list.

### Catalog semantics that the queries encode

- Fileset/client are `LEFT JOIN`ed and `COALESCE`d to `''` — consolidate/restore jobs have no fileset. Lookup queries must match with `COALESCE(f.FileSet, '') = ?`.
- `JobStatus 'C'` = queued (not started) and is excluded from "last" selectors; queued/running jobs are reported via `bareos_queue_jobs` / `bareos_active_job_age_seconds` instead. `StartTime` may be NULL (job canceled before starting) → scanned as `sql.NullTime`, ordered with `StartTime IS NULL` first-key.
- Successful = `JobStatus IN ('T','W')`.
- Consolidations are VirtualFull jobs under the consolidated job's name: level `f` while running/failed, level `F` on success with Start/EndTime **backdated** — detected via `StartTime < SchedTime`, and reported using `SchedTime`/`RealEndTime`. See the comment on `sqlQueries` in `dataaccess.go`.
- Bareos stores local times without a zone; the director's timezone must be set on the connection (`?timezone=...` in the DSN) or timestamps/ages are off by the UTC offset.

When adding or changing metrics, also update the Metrics section of `README.md`.

## CI / release

- `ci.yml` (PRs and main): golangci-lint, unit tests with `-race`, integration tests on PostgreSQL 14 and 18, `go build`, `goreleaser check`, Docker build.
- `publish-docker.yaml`: edge image `ghcr.io/<repo>:main` + `sha-…` on pushes to main, from `Dockerfile`.
- `release.yml`: release-please (`release-please-config.json`, `.release-please-manifest.json`) maintains the Release PR from conventional commits, authenticated as a GitHub App (`vars.RELEASE_APP_ID`, `secrets.RELEASE_APP_PRIVATE_KEY`) so CI runs on the Release PR; when it is merged, GoReleaser (`.goreleaser.yaml`, `goreleaser.Dockerfile`) uploads binaries and pushes release images in the same workflow.
- Commit messages must be Conventional Commits (`feat:`, `fix:`, `feat!:`/`BREAKING CHANGE:` …) — they drive the version bump.
- `dependabot.yml` updates Go modules, actions and the Docker base image weekly.
