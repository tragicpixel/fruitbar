# Demo transcript

Silent recording of the local Docker app, with captions below the browser viewport. [Watch the video](fruitbar-demo.mp4).

- **00:00 — FRUITBAR / A SIMPLE CRUD APP**: React + Go + PostgreSQL, running locally in Docker.
- **00:07 — 01 / CREATE A PRODUCT**: Add a catalog item with a price and a manual stock count.
- **00:17 — 02 / FIND IT AGAIN**: Search and sorting run on the API; the selected filters stay in the URL.
- **00:25 — 03 / SAVE AN EDIT**: Set stock to zero, save, then reload to verify it persisted.
- **00:34 — 04 / CREATE AN ORDER**: Two items at $1.25: the server saves a $2.63 total, including 5% demo tax.
- **00:45 — 05 / UPDATE AND RELOAD**: Change the quantity to three. The saved total becomes $3.94.
- **00:55 — 06 / COMPLETE THE CRUD FLOW**: Delete the demo order first, then its product. Existing records stay in place.
- **01:06 — SMALL SCOPE, THOUGHTFUL DETAILS**: See the written walkthrough for permissions, migrations, and conflicting edits.
