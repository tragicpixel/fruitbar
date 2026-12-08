# Fruitbar: architecture and design decisions

Fruitbar is a Go, React, and PostgreSQL application for managing products, user accounts, and orders. This walkthrough explains how it validates input, enforces permissions, preserves relationships, handles conflicting edits, and verifies that saved changes survive a reload.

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
- **Stale forms cannot silently overwrite or delete changes.** Updates and deletes carry the last-read record version, checked under a row lock inside the write transaction. A mismatch returns a specific conflict response without changing the record or its order items. The editor keeps the draft, disables further writes, and asks before reloading the latest record; deletion then requires a fresh confirmation. See the [shared editor hook](../fruitbar-ui/src/components/shared/useRecordEditor.js).
- **Drafts survive canceled actions.** Unsaved changes prompt before leaving a page, using browser history, resetting, or logging out. Reloading or closing the tab uses the browser's native warning when supported. Failed saves retain the draft; successful saves establish a clean baseline. Order drafts include product selections that have not yet been added as items; saving without that pending item requires confirmation.
- **Order ownership uses account names.** The orders list displays current account names, and staff use the searchable account picker to filter it or assign an order. The current selection stays available when it falls outside the search results. Applied filters keep account IDs in the URL so bookmarks survive account renames. The orders API resolves names in one batch per page; the picker lookup returns only account IDs and names. Customers see only their own orders and have no account filter; full user management remains admin-only.
- **An uncertain order creation can be recovered.** The editor retains a submission key and its original payload after a lost or unusable response. An explicit retry returns the original saved order, with its current version, instead of creating another one. A unique account/key pair and the order are committed together; changed input conflicts, and deleted orders leave tombstones. Recovery stays available while the editor is open. See [retry behavior and limits](development.md#retrying-order-creation).
- **Lists and forms support everyday use.** Name search, filters, allowlisted sorting, and pagination run against the full matching dataset. Applied list options stay in the URL. Forms associate errors with controls and focus the first invalid field.

![Order editor with a named account picker, saved line prices, and the server-calculated total](screenshots/order.jpg)

## API and runtime behavior

The [OpenAPI contract](openapi.yaml) describes the routes and payloads. The code separates `cmd` entry points, `pkg/service` routing, `pkg/handler` HTTP behavior, `pkg/models` validation, `pkg/repository` persistence, and `fruitbar-ui/src` browser code.

- JWTs require a runtime secret and expire after 24 hours by default. Each token carries a separate account session revision, checked against the database on every protected request. Password resets and actual role changes advance that revision atomically with the account update, invalidating older tokens even if a previous role is restored. Name edits, blank passwords, and unchanged roles preserve sessions. Deleted accounts also lose access; the browser clears its token on logout or an unauthorized response. See [session invalidation and rollout](development.md#session-invalidation).
- Updates reject unsupported fields, preserve intentional zero values, and return the stored record. Every PUT includes the last-read `version` in its body; every DELETE requires it in the query string. Stale versions return HTTP 409 with `error.kind: "edit_conflict"`. Successful updates increment the version in the same transaction. Deletes still enforce permissions and protected references.
- Lists use allowlisted sorting with a stable ID tie-break. The UI uses offset pagination and filtered totals from `Content-Range`; ID cursors remain available for API clients and catalog loading.
- Go services use structured logs, HTTP connection timeouts, graceful shutdown, and database readiness endpoints. Request contexts reach every database repository call: requests share an eight-second budget, and each repository operation has a three-second cap covering its whole transaction. Earlier deadlines and client cancellation take precedence.
- Container images separate build tools from runtime. Compose exposes the demo only on localhost. User management is admin-only, and an admin cannot delete their own account.

## Demo sequence

1. Log in as admin; create a uniquely named product at $1.25.
2. Search for it, edit its stock, and reload to verify persistence.
3. Create an order with two units: the server returns $2.63 including the demo's 5% tax. Change the quantity to three and reload to verify the $3.94 total.
4. Delete the demo order, then its product. Existing sample records remain intact.

## Scope and verification

Payments are cash/mock only. Stock is an editable attribute, not a reservation system. Deletes are permanent; fulfillment and audit history are outside this demo's scope.

Go tests cover validation, authorization, database transactions, migrations, and conflicting writes. React tests cover form behavior. [Chromium tests](../fruitbar-ui/e2e) exercise the running Docker application, including persisted CRUD, conflicting edits, keyboard behavior, and cleanup after lost responses. Database tests use isolated schemas; browser cleanup targets only its own records. See the [testing instructions](development.md#tests-and-builds) and [recorded local verification](verification.md).

## Refresh the recording

The [development guide](development.md#refresh-the-recording) covers prerequisites, the recording command, and cleanup of temporary demo records.
