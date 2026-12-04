# Release preparation evidence — 2026-11-29

Production was inspected read-only. No production code or data was changed
during package preparation; the live backup is taken by install.sh immediately
before migration.

Observed production baseline: PostgreSQL 15, Django 5.2.7, database `fason`,
1,423 auth users, 1,415 accounts, 103 businesses and 1,079 products.
Applied legacy migrations: mobile through 0010, notifications through 0001.
The existing Django service, media paths and nginx listeners were inspected.

Completed local checks:

- React production build passed.
- Linux amd64 static Go binary built successfully; Go unit tests passed.
- Restored the original November 8 database dump to a separate disposable local
  database; no existing development or production database was replaced.
- Applied all pending Django migrations and all eight Go SQL files to that copy.
- Compared every original row using every original column across 30 tables:
  exact preservation passed. Product/business ownership and index checks passed.
- Go database integration tests against the migrated copy passed, including SMS
  read endpoints, OTP queue transaction/rollback and notification audience queries.
- All 17 Django mobile/notification tests passed in their separate test database.
- Deployment shell syntax and Python compilation passed.

Production checks still required after transfer: fresh backup verification,
preservation comparison against live data, process and API health, existing media,
TLS/certificate renewal, administrator sign-in and one real device login/SMS test.
No real SMS or push notification was sent by this preparation workflow.
