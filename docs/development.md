# Development and verification

Start with the [project README](../README.md) for the Docker demo, credentials, and a short tour. This guide covers local development, database maintenance, test suites, and updating the recording.

## Local development

Requires Go 1.26+, Node.js 24.15+ within the 24.x release line or Node.js 26+, and PostgreSQL 14+. Compose uses PostgreSQL 17; CI and Go build containers use Go 1.27.

If the full Docker demo is already running, stop it with `docker compose down` before starting local development so port 3000 is available. Its data volume is preserved.

Run from the repository root:

```sh
node scripts/setup-env.mjs
docker compose up -d --wait sqldb
cd fruitbar-ui
npm ci
cd ..
node scripts/dev.mjs
```

The setup helper creates `.env` only if it does not exist. The development script reads that file, builds the migrator and three APIs into `.tmp/bin`, applies migrations, and starts the APIs and Vite. Ctrl+C stops the processes it started; the database remains running until stopped separately.

The Compose database is available to host processes at `127.0.0.1:5433`. For a local PostgreSQL installation, create an empty database and set the matching `FRUITBAR_DB_*` values in `.env` instead. The migrator initializes it. Runtime services only check the schema; they never drop or recreate tables.

Vite proxies `/api/orders`, `/api/users`, and `/api/products` to Go services on ports 8000, 8001, and 8002. Production nginx provides the same browser URLs. See [.env.example](../.env.example), [Compose](../docker-compose.yml), and the [UI README](../fruitbar-ui/README.md).

## Request and database deadlines

Each service router gives requests an eight-second context budget before authorization. Handlers pass that context through account checks, login lookups, lists, reads, and writes. Each database repository operation derives a context capped at three seconds; an earlier caller deadline or cancellation wins. Transactional writes share that single operation budget across all statements and commit.

The budgets are defined in [service/server.go](../pkg/service/server.go) and [repository/context.go](../pkg/repository/context.go). Health checks retain their two-second database ping timeout. Startup connection handling and the migration command have separate lifecycle limits.

These are cooperative context deadlines for database work, alongside the HTTP server's connection timeouts. They do not interrupt password hashing or replace request-body socket limits. Canceled callers stop waiting queries and in-progress transactions; repository methods use GORM's `WithContext` without changing the shared connection pool.

A database deadline returns HTTP 504 with `error.kind: "timeout"`, including during authentication. It does not invalidate the session. Disconnected/canceled callers receive no attempted error body. The client keeps its draft and does not automatically retry writes. Refresh before retrying: a write might have committed before a later response read timed out, so a timeout alone does not prove that nothing was saved.

## Schema migrations

Versioned SQL lives in [database/migrations](../database/migrations). `0001_initial.sql` creates and seeds an empty database. `0002_record_versions.sql` adds a version column to existing users, products, and orders, starting every record at 1 while preserving its other values and references.

Compose runs migrations before starting the APIs. To apply them explicitly:

```sh
docker compose run --build --rm migrate
```

For a host process with `FRUITBAR_DB_*` environment variables already set, use `go run -mod=mod ./cmd/migrate`. That command does not load `.env` itself. Add the next numbered SQL file for future changes; do not edit an applied migration. Migrations only move forward. Back up data before making schema changes.

The migrator records versions and checksums in `schema_migrations`, serializes concurrent runs with a PostgreSQL advisory lock, and commits pending migrations together in a transaction. Errors roll back the transaction. Repeated runs do nothing; changed or unknown applied migrations are rejected.

The supported demo schema from before migrations is validated and registered as version 1 without rerunning seed inserts. The incompatible original 2022 schema is rejected without erasing or adopting it. Compose uses the `fruitbar-demo-v2` volume, separate from the original project's `sqldb-data` volume.

Before writing migration history, the migrator checks that visible Fruitbar tables and history resolve to the intended schema. An ambiguous `search_path` or temporary table shadowing a Fruitbar relation is rejected. Set the database role's `search_path` to the intended persistent schema before retrying. Legacy adoption also verifies stored CHECK expressions and rejects changed or additional predicates; renamed constraints and formatting changes are accepted.

## Tests and builds

From the repository root:

```sh
go vet -mod=mod ./...
go test -mod=mod ./...
go build -mod=mod ./cmd/...
cd fruitbar-ui
npm ci
npm test
npm run build
```

After `npm ci`, run Make targets from the repository root: `make test` runs backend and frontend checks, and `make build` compiles the APIs and builds the UI. Browser tests are separate from `npm test` and `make test`.

Go tests cover authorization, invalid requests, JWT validation, password handling, zero-value updates, transactional rollback, pricing, pagination, migrations, and conflicting writes. React tests cover list and form behavior, authentication, API handling, and shared editor logic.

### PostgreSQL integration tests

Set `FRUITBAR_TEST_DATABASE_URL` to a PostgreSQL connection URL. Tests create unique schemas and remove only those schemas afterward. Use a dedicated test database with permission to create schemas.

PowerShell example, from the repository root:

```powershell
$env:FRUITBAR_TEST_DATABASE_URL='postgres://testuser:testpassword@localhost:5432/fruitbar_test?sslmode=disable'
go test -mod=mod ./...
```

Without that variable, database tests are explicitly skipped. Unit tests still run. Migration integration tests cover fresh setup, rollback, concurrent runs, preservation of records and ID sequences, ambiguous schema paths, temporary table shadows, and altered CHECK predicates.

### HTTP smoke checks

With the Docker demo running, run from the repository root:

```sh
node scripts/smoke-test.mjs
```

The script checks the packaged application through nginx: seeded logins, CRUD persistence, totals, permissions, and protected references. It requires the documented demo accounts, creates uniquely named test records, and deletes only those records afterward. Set `FRUITBAR_SMOKE_BASE_URL` to use another local demo address.

### Browser tests

With the Docker demo running, run from the repository root:

```sh
cd fruitbar-ui
npm ci
npx playwright install chromium
npm run test:e2e
```

The suite uses the documented demo accounts and the real APIs and database. The CRUD journey creates a product, creates and edits an order, reloads both records to verify persistence and totals, deletes them through the UI, and logs out. Other tests cover stale edits in separate browser sessions, keyboard navigation, associated field errors, and scrollable tables at a 320px viewport.

Order workflow tests cover employee account selection by name, persistence of the selected owner, and the customer's fixed account. Draft checks exercise canceled navigation, browser history, reset, native reload warnings, and logout, along with failed saves and navigation after successful saves.

Cleanup regressions let a product or order POST commit, then drop its response before the browser receives it. An independent check verifies that teardown removes those records and preserves similarly named products and unrelated orders. Cleanup records creation requests before waiting for responses; missing IDs are recovered using the exact unique product name or the order's owner and run-specific product. Recovery and deletion are bounded; unresolved writes fail the test.

Form regressions exercise incomplete numeric Owner ID input, an intentionally empty owner filter, and clearing stale password-mismatch errors after either field changes. A recording regression checks that a failed product reload cannot be mistaken for a persisted zero stock value.

The default target is `http://127.0.0.1:3000`; set `FRUITBAR_E2E_BASE_URL` to use another demo instance. `make test-e2e` runs the same suite once dependencies and Chromium are installed.

From `fruitbar-ui`, open the report with `npx playwright show-report`. Reports and screenshots are generated in ignored `playwright-report/` and `test-results/` directories.

### Continuous integration

[GitHub Actions](../.github/workflows/ci.yml) is configured to run Go vet and tests with the race detector, coverage output, and PostgreSQL; frontend tests and a production build; and a fresh Compose startup with health, HTTP smoke, and Chromium checks. It also repeats the migration command against the initialized database. Browser reports and screenshots are retained for seven days.

[Historical local verification](verification.md) records earlier results. It is separate from the current workflow's remote run status.

## Refresh the recording

Start the Docker demo, then run the following from the repository root with FFmpeg on your PATH and built with `libass` support:

```sh
cd fruitbar-ui
npm ci
npx playwright install chromium
npm run demo:record
```

The [recording script](../fruitbar-ui/demo/record.mjs) targets `http://127.0.0.1:3000` using the documented demo admin. It creates temporary records and reuses the browser suite's cleanup, including recovery after a lost response. Only a successful journey and cleanup replace the files in `docs/demo`. Raw footage stays in ignored `fruitbar-ui/test-results/portfolio`. Recording is opt-in and separate from CI.

`FFMPEG_PATH` can point to an FFmpeg executable outside PATH. Relative paths resolve from the command's working directory (`fruitbar-ui` when using `npm run demo:record`). The unit suite covers executable paths across working directories; the browser regression checks that recording requires a successful response and a loaded editor before accepting stock as persisted.
