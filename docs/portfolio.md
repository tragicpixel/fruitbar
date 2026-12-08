# Fruitbar: a CRUD portfolio walkthrough

Fruitbar is a small Go, React, and PostgreSQL application for managing products, user accounts, and orders. It demonstrates the work around a CRUD form: validating input, enforcing permissions, preserving relationships, handling conflicting edits, and proving that saved changes survive a reload.

[Watch the demo (1:11)](demo/fruitbar-demo.mp4) · [Run locally](../README.md#run-the-demo) · [API contract](openapi.yaml)

[![Demo preview: search the product catalog](demo/poster.jpg)](demo/fruitbar-demo.mp4)

The video is silent, with captions below the app. A [text transcript](demo/transcript.md) and [WebVTT captions](demo/captions.vtt) are also included.

## Architecture

```mermaid
flowchart LR
    Browser[Browser: React UI]
    subgraph Docker[Docker Compose]
        N[nginx: static files and API proxy]
        U[Users API: Go]
        P[Products API: Go]
        O[Orders API: Go]
        M[One-shot migrator]
        D[(Shared PostgreSQL)]
        N -->|/api/users| U
        N -->|/api/products| P
        N -->|/api/orders| O
        U --> D
        P --> D
        O --> D
        M -->|Versioned SQL| D
        M -. Successful exit before startup .-> U
        M -. Successful exit before startup .-> P
        M -. Successful exit before startup .-> O
    end
    Browser -->|HTTP: localhost:3000| N
```

The browser uses one origin; nginx routes requests to three Go processes. All three share one database. This retains the original service layout and keeps deployment understandable, although a single Go process would also suit this scale. Compose waits for PostgreSQL health, runs migrations, then starts the APIs. Migrations use checksums, an advisory lock, and a transaction to preserve existing data and reject incompatible history. See the [Compose configuration](../docker-compose.yml) and [migrator](../pkg/migrate/migrate.go).

## Decisions worth inspecting

- **Permissions belong on the server.** Admins manage products and users; admins and employees manage all orders; customers can access only their own orders. Passwords are bcrypt hashed, and API responses omit them. There is no public registration flow.
- **Orders own their saved prices.** The server reads catalog prices, stores line-price snapshots, and calculates totals using integer cents with tax rounded once. Editing an existing order preserves those saved prices. Clients submit product IDs and quantities rather than trusted totals. Order and item writes share a transaction; referenced products and users cannot be deleted. See [order persistence](../pkg/repository/order/order_repository_postgres_gorm.go) and [total calculations](../pkg/models/order.go).
- **Stale forms cannot silently overwrite changes.** Updates carry the last-read record version. A mismatch returns a specific conflict response without applying the write. The editor keeps the draft and asks before reloading the latest record; it does not attempt automatic merging. See the [shared editor hook](../fruitbar-ui/src/components/shared/useRecordEditor.js).
- **Lists and forms support everyday use.** Name search, filters, allowlisted sorting, and pagination run against the full matching dataset. Applied list options stay in the URL. Forms associate errors with controls and focus the first invalid field.

## Demo sequence

1. Log in as admin; create a uniquely named product at $1.25.
2. Search for it, edit its stock, and reload to verify persistence.
3. Create an order with two units: the server returns $2.63 including the demo's 5% tax. Change the quantity to three and reload to verify the $3.94 total.
4. Delete the demo order, then its product. Existing sample records remain intact.

## Scope and verification

Payments are cash/mock only. Stock is an editable attribute, not a reservation system. Deletes are permanent; fulfillment and audit history are outside this demo's scope.

Go tests cover validation, authorization, database transactions, migrations, and conflicting writes. React tests cover form behavior. [Chromium tests](../fruitbar-ui/e2e) exercise the running Docker application, including persisted CRUD, conflicting edits, keyboard behavior, and cleanup after lost responses. Database tests use isolated schemas; browser cleanup targets only its own records. Run instructions and verification details are in the [README](../README.md#tests-and-builds).

## Refresh the recording

Start the Docker demo using the README, then run the following with Node.js 24.15+ (or 26+) and FFmpeg with the `libass` filter on your PATH:

```sh
cd fruitbar-ui
npm ci
npx playwright install chromium
npm run demo:record
```

The [recording script](../fruitbar-ui/demo/record.mjs) targets `http://127.0.0.1:3000` using the documented demo admin. It creates temporary records and reuses the browser suite's cleanup, including recovery after a lost response. Only a successful journey and cleanup replace the files in `docs/demo`. Raw footage stays in ignored `fruitbar-ui/test-results/portfolio`. The recording is opt-in and separate from CI; it does not change application behavior. `FFMPEG_PATH` can point to an FFmpeg executable outside PATH. Relative paths are resolved from the command's working directory (`fruitbar-ui` when using `npm run demo:record`).

The normal test suites cover executable paths across working directories and a failed product reload that leaves stock at its default zero. The recording must receive a successful response and verify the loaded editor before accepting that value as persisted.
