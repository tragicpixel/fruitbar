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

A database deadline returns HTTP 504 with `error.kind: "timeout"`, including during authentication. It does not invalidate the session. Disconnected/canceled callers receive no attempted error body. The client keeps its draft and does not automatically retry writes. A write might have committed before its response was lost, so a timeout alone does not prove that nothing was saved. Order creation has the recovery flow below; check saved state before retrying other writes.

## Session invalidation

Every JWT includes the account's `AuthVersion` at login. All three APIs compare it with the current account's internal `auth_version` on each protected request, alongside the existing signature, expiry, role, and account-existence checks. A mismatch returns HTTP 401, and the browser clears the session and shows login on its next protected request. Requests already authorized before an account change may finish; this is request-time invalidation, not cancellation of in-flight work.

A nonblank password reset or an actual role change advances the session revision once in the same transaction as the user update. Resetting to the same password still invalidates sessions. Changing a role away and back never revives an old token. Name-only edits, unchanged roles, and blank passwords preserve sessions; rejected, stale, or rolled-back updates do not revoke them. New logins use the current credentials and session revision. This revision is separate from the public record `version` used for edit/delete conflicts, is omitted from user/account responses, and cannot be set through the API.

Migration `0004_auth_versions.sql` initializes existing accounts at session revision 1 without changing their credentials or other records. Tokens issued before this release lack `AuthVersion` and are rejected: everyone must sign in again after upgrading. Stop the old API processes before migration and restart all three with the new code so no old writer can bypass invalidation. With the existing local Docker database running:

```sh
docker compose build migrate orders-api products-api users-api fruitbar-ui
docker compose stop orders-api products-api users-api
docker compose run --no-deps --rm migrate
docker compose up -d --wait --no-deps orders-api products-api users-api
docker compose up -d --wait --no-deps fruitbar-ui
```

## Version-checked updates and deletes

Users, products, and orders return a `version` with each record. Send that last-read value in the body of a PUT, or in the query string of a DELETE: `DELETE /api/orders?id=42&version=3`. Every delete requires exactly one `version` parameter containing an integer from 1 through 9007199254740991. Missing, repeated, or invalid versions return HTTP 400; clients using the old ID-only delete contract must first read the record and include its version.

The repository compares the supplied version with the stored version while holding the record's row lock inside the delete transaction. A stale delete returns HTTP 409 with `error.kind: "edit_conflict"`, preserving the record, its order items, and any order-creation ledger entry. Permission checks, customer ownership, protected references, and the admin self-deletion restriction still apply. A missing record returns HTTP 404 when the request is otherwise valid and permitted.

The editor keeps its draft on conflict and disables update/delete until **Reload latest** succeeds. Reloading a dirty draft requires confirmation; deleting afterward requires a separate confirmation using the newly loaded version. Do not automatically fetch the latest version and retry a user's rejected delete: they must review the changed record first.

## Retrying order creation

The order editor sends a fresh UUID in `Idempotency-Key` for each new submission. After an uncertain result, such as a network failure, server error, or unusable success response, it retains the original key and payload, freezes the form, and offers **Retry original order**. Retrying recovers the original saved order or creates it if the first transaction never committed. Recovery opens the current saved record, including its latest version, so subsequent changes use the normal update/conflict flow.

The pending submission lives in memory for that editor session. Leaving, reloading, or explicitly discarding it loses the browser's recovery information; check the orders list before starting another order. No write is retried automatically. A definite validation failure before any uncertain result keeps the form editable. HTML, empty, and malformed API error responses produce a service-error message instead of exposing a JSON parser error or proxy markup.

API clients opt in by supplying exactly one `Idempotency-Key` header containing 1–128 ASCII letters, digits, dots, underscores, colons, or hyphens; a random UUID is recommended. The key is scoped to the authenticated account, not the selected order owner. Reuse it only for the same submission. Owner defaults are resolved before hashing, and item ordering does not affect the hash. Catalog prices and server tax configuration are excluded because they are server-derived values.

The `order_creations` ledger and order/items commit in the same PostgreSQL transaction. Its unique account/key pair coordinates concurrent requests across API instances. Successful creation and replay both return HTTP 201. Changed input with an already-used key returns 409 with `error.kind: "idempotency_conflict"`; a deleted original returns 409 with `error.kind: "idempotency_unavailable"`. Customer replays still require current ownership. Requests without a key retain legacy creation behavior and are not protected against duplicates.

Keys have no automatic expiry in this demo. Order deletion keeps a tombstone so an old retry cannot recreate it; deleting the actor account removes its ledger entries. Entries store a request hash and order reference, not request bodies or credentials. Browser-test cleanup removes its orders and products but intentionally leaves these tombstones. A future retention policy must define a retry window before expiring keys.

## Schema migrations

Versioned SQL lives in [database/migrations](../database/migrations). `0001_initial.sql` creates and seeds an empty database. `0002_record_versions.sql` adds a version column to existing users, products, and orders, starting every record at 1 while preserving its other values and references. `0003_order_idempotency.sql` adds the order-creation ledger without changing existing orders. `0004_auth_versions.sql` adds the internal user session revision; follow the [session invalidation rollout](#session-invalidation) when upgrading a running instance.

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

The suite uses the documented demo accounts and the real APIs and database. The CRUD journey creates a product, creates and edits an order, reloads both records to verify persistence and totals, deletes them through the UI, and logs out. Other tests cover stale edits in separate browser sessions, keyboard navigation, associated field errors, and scrollable tables at a 320px viewport. Separate two-session delete journeys cover products, orders, and users: canceled confirmation sends no delete, a stale version preserves both the newer saved record and the local draft, and reloading permits a newly confirmed delete with the current version.

Order workflow tests cover employee account selection by name, persistence of the selected owner, and the customer's fixed account. Draft checks exercise canceled navigation, browser history, reset, native reload warnings, and logout, along with failed saves and navigation after successful saves.

Session tests use disposable accounts and separate admin/customer browser sessions. They verify that password resets require a new login, old credentials fail, current credentials recover access, and changing a role away and back cannot restore an old session. Saving an unchanged role and blank password keeps the current session. Seeded demo credentials and roles are never changed by these tests.

Cleanup regressions let a product or order POST commit, then drop its response before the browser receives it. An independent check verifies that teardown removes those records and preserves similarly named products and unrelated orders. Cleanup records creation requests before waiting for responses; missing IDs are recovered using the exact unique product name or the order's owner and run-specific product. Browser fixtures also track uniquely named test users. Cleanup reads each run-owned record and sends its current version when deleting; a conflicting delete fails cleanup rather than bypassing the version check. Recovery and deletion are bounded; unresolved writes fail the test.

Order-list regressions exercise named account filtering, invalid owner IDs in bookmarked URLs, clearing picker state, and restoring selection after reload or navigation. Customers see their own account names without a staff account filter. Form regressions also cover clearing stale password-mismatch errors after either field changes. A recording regression checks that a failed product reload cannot be mistaken for a persisted zero stock value.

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
