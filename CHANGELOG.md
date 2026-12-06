# Changelog

## [2.0.0](https://github.com/vanzi11a/bareos_exporter/compare/v1.0.0...v2.0.0) (2026-12-06)


### ⚠ BREAKING CHANGES

* MySQL/MariaDB catalogs are not supported anymore. -dbtype is deprecated: pgx/postgres is accepted and ignored, mysql fails at startup with an explanatory error.

### Features

* drop MySQL, move to Go 1.27, pgx v5 and slog ([3baca0b](https://github.com/vanzi11a/bareos_exporter/commit/3baca0bab77d2f8d44e420276f3d3e826cc5b28a))
