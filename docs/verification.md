# Recorded local verification

These results were recorded in the README during earlier development and are preserved here as historical evidence. Counts describe the suites at the time of each run; they are not current test totals or a claim about remote CI status. Editing this document does not rerun the checks.

For reproducible commands and prerequisites, see the [development guide](development.md#tests-and-builds). The [CI workflow](../.github/workflows/ci.yml) defines automated verification.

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
