# Fruitbar

Fruitbar is a full-stack order-management application built with Go, React, and PostgreSQL. It manages fruit products, accounts, and orders with role-based access, transactional updates, and protection against conflicting edits.

[Watch the captioned demo (1:11)](docs/demo/fruitbar-demo.mp4) · [Architecture and design decisions](docs/portfolio.md) · [API contract](docs/openapi.yaml) · [Video transcript](docs/demo/transcript.md)

![Product catalog with search, sorting, and pagination](docs/screenshots/products.jpg)

## Engineering highlights

- **Server-enforced permissions:** admins manage accounts and products; admins and employees manage all orders; customers can access only their own orders. Password resets and role changes invalidate the account's existing sessions.
- **Consistent order data:** order and item writes share a transaction. Saved line prices survive catalog price changes, totals are calculated in integer cents, and referenced accounts and products cannot be deleted.
- **Draft protection:** version checks reject stale updates and deletes, and unsaved edits prompt before navigation, reset, reload, or logout. Failed writes preserve the draft.
- **Safe order retries:** after a lost creation response, the editor retries the original submission with the same key. PostgreSQL prevents duplicate orders, including concurrent retries.
- **Usable forms and lists:** orders show account names, with a searchable account picker for staff filtering. Applied filters, sorting, and pagination run against the full dataset and stay in the URL. Forms associate errors with controls and focus the first invalid field.
- **Verification across layers:** Go unit and PostgreSQL integration tests, React component tests, HTTP smoke checks, and Chromium journeys through the running Docker application.

## Run the demo

Requires Docker with Compose and Node.js 24.15+ within the 24.x release line, or Node.js 26+.

```sh
node scripts/setup-env.mjs
docker compose up --build -d --wait
```

Open **http://localhost:3000**. An empty database receives four products, one sample order, and these demo accounts:

| Username | Password | Access |
| --- | --- | --- |
| admin | DemoAdmin1! | Manage users, products, and all orders |
| employee | DemoEmployee1! | Read products and manage all orders |
| customer | DemoCustomer1! | Read products and manage their own orders |

The setup helper creates an ignored `.env` with random database credentials and a JWT secret, preserving any existing file. Compose applies migrations before starting the APIs. See [.env.example](.env.example) for configuration keys.

Stop with `docker compose down`; data remains in the `fruitbar-demo-v2` volume. Existing databases are preserved, and incompatible schemas are rejected. See [database setup and migrations](docs/development.md#schema-migrations) for upgrade details.

## Try it

1. Log in as admin, create a product, and find it using search. Edit its stock to zero and reload to confirm persistence.
2. Create an order, choose its account by name, change quantities, and save. Reload to check the server-calculated total, then delete the order and its now-unreferenced product.
3. Log in as customer to explore access to that account's orders.
4. Open the same product in two browser sessions. Save in one, then save in the other to see the stale-edit warning and preserved draft.

The [walkthrough](docs/portfolio.md) explains these behaviors and includes an order-editor screenshot.

## Local development

Requires Go 1.26+, the Node.js version above, and PostgreSQL. The following uses the provided PostgreSQL 17 container. Stop the full Docker demo first with `docker compose down` if it is already using port 3000.

```sh
node scripts/setup-env.mjs
docker compose up -d --wait sqldb
cd fruitbar-ui
npm ci
cd ..
node scripts/dev.mjs
```

The script builds the Go APIs, applies migrations, and starts the APIs and Vite on port 3000. Ctrl+C stops those processes. See the [development guide](docs/development.md) for database configuration and maintenance.

## Tests and builds

```sh
go vet -mod=mod ./...
go test -mod=mod ./...
cd fruitbar-ui
npm ci
npm test
npm run build
```

Set `FRUITBAR_TEST_DATABASE_URL` to run PostgreSQL integration tests; they are explicitly skipped without it. [Testing instructions](docs/development.md#tests-and-builds) cover isolated test schemas, HTTP smoke checks, and browser tests.

[GitHub Actions](.github/workflows/ci.yml) is configured to run Go checks with PostgreSQL, frontend tests and build, and a fresh Docker demo with smoke and Chromium checks. [Recorded local verification](docs/verification.md) documents earlier runs.

## Architecture and scope

React uses one browser origin, with Vite or nginx forwarding API requests to three Go processes sharing PostgreSQL. This retains the original service layout; a single Go process would also suit this scale. The [architecture walkthrough](docs/portfolio.md#architecture) explains the tradeoffs.

Payments are simulated, stock is manually edited, and deletes are permanent. Payment processing, inventory reservations, fulfillment, and public registration are outside this demo's scope.
