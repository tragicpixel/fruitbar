# Fruitbar

Fruitbar is a small CRUD portfolio project: manage fruit products, user accounts, and orders using Go, React, and PostgreSQL.

The focus is straightforward data entry with tested authorization, validation, and database behavior. Payments are simulated. Stock is an editable product attribute, not an inventory reservation system.

## Portfolio walkthrough

[Architecture and design decisions](docs/portfolio.md) · [Watch the captioned demo](docs/demo/fruitbar-demo.mp4) · [Video transcript](docs/demo/transcript.md)

The short recording follows a real product and order through creation, search, updates, reloads, and deletion against the Docker app. The walkthrough explains the choices behind those flows and the project's deliberately small scope.

## Run the demo

Requires Docker with Compose and Node.js 24.15+ (or 26+) for the configuration helper.

```sh
node scripts/setup-env.mjs
docker compose up --build -d --wait
```

Open **http://localhost:3000**. Compose runs the migration command before the APIs start. An empty database receives four products, one sample order, and these demo accounts:

| Username | Password | Access |
| --- | --- | --- |
| admin | DemoAdmin1! | Manage users, products, and all orders |
| employee | DemoEmployee1! | Read products and manage all orders |
| customer | DemoCustomer1! | Read products and manage their own orders |

The setup helper creates an ignored `.env` with random database credentials and a JWT secret; it never overwrites an existing file. See [.env.example](.env.example) for the configuration keys.

Stop with `docker compose down`. Database data remains in the `fruitbar-demo-v2` volume. This volume is separate from the original project's `sqldb-data` volume. Migrations upgrade the current demo database in place. The incompatible original 2022 schema is rejected with an error; it is never erased or silently adopted.

## Try the CRUD flows

1. Log in as admin and create a product and a customer account.
2. Edit the product, including changing its stock to zero; reload to confirm persistence.
3. Create an order, add/remove products, change quantities, and save it.
4. Log in as the customer and view/create/edit/delete only that customer's orders.
5. Delete an order, then delete any now-unreferenced test product or user.

Product and user lists can be searched by name. Users can also be filtered by role; admins and employees can filter orders by owner ID. Select a sort field and direction, then choose **Apply filters**. **Clear filters** restores the default list. Filters, sort order, and page size stay in the URL and apply to all matching records, including later pages.

Forms show errors next to the affected fields and focus the first invalid control. Keyboard focus is visible, table headings identify columns and rows, and narrow screens keep wide tables inside keyboard-scrollable regions.

To try conflicting edits, open the same product in two browser sessions. Save a change in one, then try saving from the other. The second save is rejected and its draft remains visible. **Reload latest** asks before discarding the draft; review the latest values before saving again. The same check applies to users and orders, including partial API updates.

Deleting a product or user referenced by an order returns a conflict instead of silently destroying order history. An admin cannot delete their own account. User management is admin-only; there is no public sign-up flow.

![Product list with name search and sorting](docs/screenshots/products.jpg)

![Order editor running from the Docker stack, showing saved line prices and the server-calculated total](docs/screenshots/order.jpg)

## Local development

Requires Go 1.26+, Node.js 24.15+ (or 26+), and a fresh PostgreSQL 14+ database. The provided Compose database uses PostgreSQL 17.

```sh
node scripts/setup-env.mjs
docker compose up -d --wait sqldb
cd fruitbar-ui
npm ci
cd ..
node scripts/dev.mjs
```

The development script reads `.env`, applies pending migrations, builds and starts the three Go APIs, and starts Vite on port 3000. Ctrl+C stops the processes it started. The database remains running until stopped separately.

For a local PostgreSQL installation instead of Docker, create an empty database and set the matching connection values in `.env`, then run `node scripts/dev.mjs`. The migration command initializes it. Runtime services only check the schema; they never drop or recreate tables.

### Schema migrations

Versioned SQL lives in [database/migrations](database/migrations). `0001_initial.sql` creates and seeds an empty database. `0002_record_versions.sql` adds a version column to existing users, products, and orders, starting every record at 1 while preserving its other values and references.

The migrator records applied versions and checksums in `schema_migrations`, serializes concurrent runs with a PostgreSQL advisory lock, and commits pending migrations together in a transaction. An error rolls the transaction back. Repeated runs do nothing; changed or unknown applied migrations are rejected. The supported demo schema from before migrations is validated and registered as version 1 without rerunning seed inserts.

Before writing migration history, the migrator checks that visible Fruitbar tables and history resolve to the intended schema. An ambiguous `search_path` or temporary table shadowing a Fruitbar relation is rejected. Set the database role's `search_path` to the intended persistent schema before retrying. Legacy adoption also verifies the stored CHECK expressions and rejects changed or additional predicates; renamed constraints and formatting changes are accepted.

Compose runs migrations automatically on startup. To apply them explicitly:

```sh
docker compose run --build --rm migrate
```

For a host process with `FRUITBAR_DB_*` environment variables already set, use `go run -mod=mod ./cmd/migrate`. Add the next numbered SQL file for future changes; do not edit an applied migration. Migrations only move forward. Back up data before making your own schema changes.

## Tests and builds

```sh
go vet -mod=mod ./...
go test -mod=mod ./...
cd fruitbar-ui
npm test
npm run build
```

Alternatively, `make test` runs backend and frontend checks, and `make build` compiles the APIs and builds the UI after `npm ci`.

PostgreSQL integration tests run when `FRUITBAR_TEST_DATABASE_URL` is set to a PostgreSQL connection URL. They create unique schemas and remove only those schemas afterward. Use a dedicated test database with permission to create schemas.

PowerShell example:

```powershell
$env:FRUITBAR_TEST_DATABASE_URL='postgres://testuser:testpassword@localhost:5432/fruitbar_test?sslmode=disable'
go test -mod=mod ./...
```

Without that variable, database tests are explicitly skipped. Unit tests still run. Tests cover authorization, invalid requests, JWT validation, password handling, zero-value updates, transactional rollback, pricing, pagination, and browser CRUD interactions.

[GitHub Actions](.github/workflows/ci.yml) runs Go vet/tests with PostgreSQL, frontend tests/build, and a fresh Compose startup with HTTP health, CRUD smoke checks, and the Chromium tests below. The browser report and screenshots are retained for seven days. No coverage percentage or successful remote CI run is claimed here.

With the Compose stack running, `node scripts/smoke-test.mjs` checks the packaged app through nginx: seeded logins, CRUD persistence, totals, permissions, and protected references. It creates uniquely named test records and deletes only those records afterward. It requires the documented demo accounts. Set `FRUITBAR_SMOKE_BASE_URL` to test a different local address.

### Browser tests

With the Docker demo running, install the browser test dependencies and run the Chromium suite:

```sh
cd fruitbar-ui
npm ci
npx playwright install chromium
npm run test:e2e
```

The CRUD journey logs in through the UI, creates a uniquely named product, creates and edits an order, reloads both records to verify persistence and totals, deletes the order and product through the UI, and logs out. It uses the documented admin demo account and the real APIs and database, with no mocked requests.

Two cleanup regressions let a product or order POST commit to the real database, then drop its response before the browser receives it. An independent check verifies that teardown removes those records and preserves similarly named products and unrelated orders. Cleanup records creation requests before waiting for their responses; missing IDs are recovered using the exact unique product name or the order's owner and run-specific product. Recovery and deletion are bounded, and unresolved writes fail the test instead of silently passing cleanup.

The suite also checks stale edits in two separate browser sessions and keyboard navigation, associated field errors, and scrollable tables at a 320px viewport.

Form regressions exercise incomplete numeric Owner ID input in a real browser, confirm that an intentionally empty field still clears the filter, and verify that correcting either password field removes stale mismatch errors.

Verification after the accessibility, migration, conflict, and review fixes passed on December 8, 2026: Go vet and the full Go suite with PostgreSQL, 49 frontend tests, the production build, 49 HTTP smoke checks, and all seven Chromium tests. The existing Docker database's four table row counts and data checksums matched before and after migration, a second migration run, and the test suites. Migration integration tests also cover fresh setup, rollback, concurrent runs, preservation of existing records and ID sequences, ambiguous schema paths, temporary table shadows, and changed or additional CHECK predicates.

The default target is `http://127.0.0.1:3000`; set `FRUITBAR_E2E_BASE_URL` to use another demo instance. `make test-e2e` runs the same suite once dependencies are installed. Unit tests remain separate under `npm test`.

Open the local report with `npx playwright show-report` from `fruitbar-ui`. Reports and screenshots are generated in ignored `playwright-report/` and `test-results/` directories. The setup follows the [Playwright CI guide](https://playwright.dev/docs/ci).

Local Docker verification on December 8, 2026 passed: all five images built and containers became healthy, and the smoke test passed 45 HTTP checks, including search, filtering, sorting, and pagination. The APIs reported 503 while PostgreSQL was stopped and recovered to 200 after restart. A disposable record survived `docker compose down` followed by `docker compose up`; all test records were removed afterward. Browser checks confirmed login, direct order-link reload, and logout with no console errors. After rebuilding with the search-validation and Unicode fixes, 12 targeted search checks and a real Unicode-account login/reload passed. The complete Chromium CRUD journey also passed, including a separate deliberate-failure check that verified cleanup of its product and order. Both dropped-response regressions failed against the original cleanup and passed after the fix; the full three-test browser suite passed against Docker.

## API and design

[OpenAPI contract](docs/openapi.yaml) describes all routes. Browser requests use `/api/users`, `/api/products`, and `/api/orders`; Vite or nginx forwards them to the relevant Go service. The three APIs share one PostgreSQL database. This preserves the original service layout without adding infrastructure.

- Admins manage users/products. Employees manage orders. Customers are restricted to their own orders, including paginated queries.
- Passwords are bcrypt hashed and omitted from API responses. Blank passwords on account updates preserve the existing hash.
- JWTs require a runtime secret, expire after 24 hours by default, and validate algorithm, issuer, and claims. Deleted accounts or changed roles invalidate existing tokens. The browser clears its token on logout or an unauthorized response.
- Orders accept product IDs, quantities, an owner, and cash/mock payment. The server owns the 5% demo tax rate and all totals. Calculations sum integer cents and round tax once; saved line prices are retained when editing an existing order.
- Order and item writes are transactional. Foreign keys and application checks protect references. Deletes are permanent; there is no undelete subsystem.
- Updates reject unsupported fields, preserve intentional zero values, and return the stored record. Validation errors are JSON responses rather than panics.
- Users, products, and orders return a `version`. Every PUT must include the version last read; a mismatch returns HTTP 409 with `error.kind: "edit_conflict"` without writing anything. Successful updates increment the version inside the same transaction. Deletes retain their existing permission/reference rules.
- API lists support name search, resource-specific filters, and allowlisted sorting with a stable ID tie-break. The UI uses offset pagination with next/previous controls and filtered totals from `Content-Range`; legacy ID cursors remain available for API clients and catalog loading.
- Go services use structured logs, request deadlines, graceful shutdown, and database readiness endpoints. Logs exclude passwords, tokens, and card details.
- Container images separate build tools from runtime. The browser and API use the same origin. Compose exposes the demo only on localhost.

The code is organized into `cmd` entry points, `pkg/service` routing, `pkg/handler` HTTP behavior, `pkg/models` validation, `pkg/repository` persistence, and `fruitbar-ui/src` browser code.

## Scope and remaining options

This is a local CRUD demo, not a payment or fulfillment platform. It does not implement real payment processing, stock reservations, audit history, rate limiting, soft deletion, public registration, or configurable permissions. Those are optional product decisions rather than prerequisites for this sample. A single Go binary could replace the three processes if deployment simplicity becomes more useful than demonstrating their separation.
