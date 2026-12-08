# Recorded local verification

These notes record local verification at specific stages of development. Counts describe the suites at the time of each run; they are not a claim about remote CI status. Earlier results were moved here from the README.

For reproducible commands and prerequisites, see the [development guide](development.md#tests-and-builds). The [CI workflow](../.github/workflows/ci.yml) defines automated verification.

## December 8, 2026: password and role session invalidation

- Go vet and the full Go suite passed with PostgreSQL, race detection, and coverage reporting.
- Repository, JWT, and API regressions verified atomic session-revision changes, invalidation of multiple earlier tokens across all three APIs, password resets including the same password, role changes away and back, fresh login, self-password changes, and rejection of legacy tokens. Name-only, blank-password, unchanged-role, stale, and failed updates preserve existing sessions.
- Migration tests covered fresh setup and the version-3 upgrade, constraints, default session revisions, runtime schema checks, and repeat migration. Applying migration 0004 to the local demo preserved all five existing table counts/data hashes and ID sequences; existing accounts received session revision 1.
- All 116 frontend tests and the production UI build passed. The migrator and all three API images also built; updated services became healthy after the coordinated migration/restart.
- The rebuilt Docker demo passed all 76 HTTP smoke checks and all 21 Chromium tests, including separate admin/customer sessions, password-reset login recovery, and a role change away and back before the old session's next request.
- Smoke and browser fixtures removed their temporary business records. Seeded demo credentials and roles remained unchanged; pre-upgrade browser tokens require a fresh login.

## December 8, 2026: version-checked deletes

- Go vet and the full Go suite passed with PostgreSQL, race detection, and coverage reporting.
- Handler and database regressions covered required/invalid versions, stale deletes preserving records and order items, current-version deletion, customer ownership, protected references, cancellation, and order-creation tombstones. Competing update/delete tests verified the version comparison happens after acquiring the row lock for all three record types.
- Parallel testing exposed a timestamp-only test-schema name collision. Isolated test schemas now add a random suffix; the full suite passed with that fix.
- All 116 frontend tests and the production build passed, including loaded-version requests, canceled confirmations, draft preservation, conflict controls, reload recovery, and duplicate-delete protection.
- All three API images and the UI image built and became healthy. The rebuilt local Docker demo passed all 58 HTTP smoke checks and all 19 Chromium tests, including two-session stale-delete journeys for orders, products, and users.
- Smoke and browser fixtures removed their temporary business records using verified current versions. Idempotency tombstones remain intentionally. No schema migration was required.

## December 8, 2026: named order lists and account filters

- Go vet and the full Go suite passed with PostgreSQL, race detection, and coverage reporting.
- Repository and API regressions verified current account names, one minimal account lookup per page, pagination and filtering, caller cancellation, and customer ownership restrictions. The response-only name field requires no database migration.
- All 103 frontend tests and the production build passed, including optional account selection, invalid bookmarked filters, clearing picker state, and preserving selected accounts during search.
- The rebuilt local Docker demo passed all 49 HTTP smoke checks and all 16 Chromium tests. Browser coverage includes named rows, account filtering, reload and browser-history restoration, and customer lists without staff filters.
- Desktop and 320px mobile screenshots were reviewed. Smoke and browser fixtures removed their temporary business records; idempotency tombstones remain intentionally.

## December 8, 2026: idempotent order creation and service errors

- Go vet and the full Go suite passed with PostgreSQL, race detection, and coverage reporting.
- PostgreSQL regressions verified concurrent retries produce one order, changed payloads conflict, accounts have separate key scopes, canceled/failed writes release their keys, and deleted orders cannot be recreated by replay. Replays return the current saved revision and respect current customer ownership.
- Migration tests covered fresh setup and the version-2 upgrade. The local demo's four existing table counts and data checksums matched before and after applying migration 0003.
- All 95 frontend tests and the production build passed, including retained request keys/payloads, double-submission protection, uncertain-result recovery, explicit discard, and malformed/non-JSON responses.
- The rebuilt local Docker demo passed all 49 HTTP smoke checks and all 16 Chromium tests. Browser tests committed an order, dropped its response, retried with the same key, and independently found exactly one order. HTML 502/503 cases preserved the draft and recovered after a manual retry.
- Smoke and browser fixtures removed their temporary business records. Browser-created idempotency tombstones remain intentionally so previously used keys cannot recreate deleted orders.

## December 8, 2026: request cancellation and database deadlines

- Go vet and the full Go suite passed with PostgreSQL, race detection, and coverage reporting.
- PostgreSQL tests verified caller cancellation, earlier caller deadlines, the three-second repository limit, and cancellation during account lookup.
- A transaction test canceled an order update after changing the parent and deleting its original items; the saved order and items remained unchanged, row locks were released, and a subsequent update succeeded.
- Handler and router tests verified context propagation, bounded requests, timeout responses during authentication, and cancellation before writes or token issuance.
- All three API images built and became healthy in the local Docker demo. All 49 HTTP smoke checks passed, and their disposable records were removed.

## December 8, 2026: account selection and unsaved drafts

- Go vet and the full Go suite passed with PostgreSQL, including account lookup permissions, minimal response fields, search, pagination, and token revocation.
- All 68 frontend tests passed, including account-picker loading and selection, canceled draft actions, pending-item saves, and reverted numeric values.
- The production UI and users API images built and became healthy in the local Docker demo.
- All 13 Chromium tests passed against that build, including employee account selection, customer restrictions, canceled navigation/history/reset/reload/logout, pending-item save cancellation, and failed-save draft retention.

## December 8, 2026: accessibility, migrations, and conflicting edits

Recorded checks passed:

- Go vet and the full Go suite with PostgreSQL.
- 49 frontend tests and the production build.
- 49 HTTP smoke checks and all seven Chromium tests present at that stage.
- The existing Docker database's four table row counts and data checksums matched before and after migration, a second migration run, and the test suites.

Migration integration coverage included fresh setup, rollback, concurrent runs, preservation of existing records and ID sequences, ambiguous schema paths, temporary table shadows, and changed or additional CHECK predicates.

## December 8, 2026: earlier Docker and browser checks

- All five images built, containers became healthy, and 45 HTTP smoke checks passed, including search, filtering, sorting, and pagination.
- APIs reported 503 while PostgreSQL was stopped and recovered to 200 after restart.
- A disposable record survived `docker compose down` followed by `docker compose up`; test records were removed afterward.
- Browser checks confirmed login, direct order-link reload, and logout with no console errors.
- After rebuilding with search-validation and Unicode fixes, 12 targeted search checks and a Unicode-account login/reload passed.
- The Chromium CRUD journey passed, including a deliberate-failure check that verified cleanup of its product and order.
- Both dropped-response regressions failed against the original cleanup and passed after the fix; the three-test browser suite present at that stage passed against Docker.
