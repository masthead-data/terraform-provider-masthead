<!-- markdownlint-disable MD024 -->
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

### Changed

### Deprecated

### Removed

### Fixed

- **`masthead_data_scan` create waits for the scan table's rows**: a create no longer fails when the scan table is still empty, for example because a `google_bigquery_job` in the same apply returns before its rows land. While the API answers that the table returned no rows, the create dry-runs the scan again every 30 seconds for up to 30 minutes, then fails with the last error. Any other error still fails at once.

### Security

## [0.4.1] - 2026-12-03

### Fixed

- **`masthead_data_scan` create waits for the scan table's rows**: when the create's dry run fails because the table has no rows yet (for example, a backfill `google_bigquery_job` in the same apply hasn't committed), the provider retries every 30 s for up to 30 min instead of failing the first apply. Any other error still fails at once.

### Changed

- Dependency updates, including `go.opentelemetry.io/otel` v1.47.0.

## [0.4.0] - 2026-12-02

### Added

- **`masthead_data_scan` resource**: manages Masthead data scans through `/clientApi/data-scans`. A create dry-runs the scan first, so contract errors fail the apply before anything is created. `name`, `table`, `schedule`, `schedule_timezone`, `frequency` and `type` force replacement (the API resets history when they change); `description`, `process_delay_hours`, `active`, `severity` and `labels` update in place. The periods come from `schedule` (a five-field cron or `@daily` and the like, in `schedule_timezone`, default UTC) or `frequency`, its UTC shorthand: set one of them; both are read back. `type` is `ANALYSIS` (the default, a learned range) or `ANALYSIS_WITH_THRESHOLD` (limits from each row's `lower_threshold` / `upper_threshold`); `severity` is `P1`-`P5` and applies to new incidents. Import by scan ID.
- **`masthead_data_scan` data source**: reads a data scan by `id` or by `name`.

## [0.3.0] - 2026-08-14

### Added

- **Plan-Time Asset Validation**: Added plan-time validation for data assets via backend dry-run validate endpoint during `terraform plan` on `masthead_data_product` resources
- **Configurable Request Timeout**: Added `request_timeout_seconds` provider configuration parameter to configure HTTP request timeout (default 60s)
- **Thread-Safe In-Memory Cache**: Implemented thread-safe in-memory caching and bulk warm-up for data domains and data products in the provider client to minimize redundant API roundtrips

### Changed

- **Set Semantics for Data Assets**: Switched `data_assets` on `masthead_data_product` from list to set nested attribute semantics (`Attributes Set`) to prevent spurious plan diffs caused by non-deterministic server ordering
- **Asset Normalization**: Normalized empty table string to null for `DATASET` assets to ensure stable state
- **Aggregated Diagnostics**: Plan-time validation errors are now aggregated into unified diagnostic messages instead of per-asset duplicate blocks

### Fixed

- **Empty Payload False Success**: Reject HTTP 200 responses containing empty `{"value": null}` payloads to prevent state corruption from masked upstream timeouts
- **Domain List Pagination**: Fixed domain listing to pass `limit` alongside `page` parameter to ensure all pages are properly fetched
- **Single-Attempt Cache Warm-Up**: Fixed cache warm-up to attempt bulk fetch at most once, preventing continuous redundant fallback list calls on API failures
- **Structured API Error Parsing**: Extract and surface detailed structured errors from API error responses with a fallback to raw body

## [0.2.1] - 2025-04-10

### Fixed

- Minor data products improvements and manual release workflow trigger

## [0.2.0] - 2025-04-10

### Added

- Added `masthead_data_product` resource and data source
- Added `masthead_data_domain` resource and data source

## [0.1.0] - 2025-03-20

### Added

- Initial release of `terraform-provider-masthead`
- Added `masthead_user` resource and data source

[Unreleased]: https://github.com/masthead-data/terraform-provider-masthead/compare/v0.4.1...HEAD
[0.4.1]: https://github.com/masthead-data/terraform-provider-masthead/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/masthead-data/terraform-provider-masthead/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/masthead-data/terraform-provider-masthead/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/masthead-data/terraform-provider-masthead/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/masthead-data/terraform-provider-masthead/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/masthead-data/terraform-provider-masthead/releases/tag/v0.1.0
