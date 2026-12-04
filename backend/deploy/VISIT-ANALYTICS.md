# Visit analytics

Production admin: http://216.250.11.255:7000/#analytics

The updated customer app records detail-screen openings for products, businesses,
product categories (`Hashtags`) and business types (`CategoryTitle`). List-card
impressions, searches and every individual tap are not part of these visit metrics.
Existing product counters and older mobile endpoints keep their previous behavior.

## Counts

- `visits`: number of screen openings. Reopening counts again; delivery retries do not.
- `visitors`: distinct random app installation IDs in the selected period. The ID
  stays the same when a guest signs in, and uses no hardware identifier. Another
  device or a reinstall counts separately. Authenticated legacy events without an
  installation ID fall back to the account ID.
- `guestVisitors`: installations with at least one anonymous visit in the period.
- `users`: distinct authenticated accounts. A guest's later sign-in does not change
  their previous events. Guest and account counts may overlap and must not be added.

Date ranges use Asia/Ashgabat (UTC+5), include both endpoints and allow up to 366
days. Daily unique counts must not be summed for a period. Search, tabs, sort and
pagination affect rankings, while overview cards and the chart cover all kinds.
The panel has a manual refresh button. Old aggregate product views cannot be
backfilled into distinct visitor histories; collection starts with the updated app.

## Delivery and access

`POST /mobile/visits/` accepts batches of 1–50 validated events. Guests must supply
a UUID installation ID. Authenticated identity comes from JWT, never a payload user
ID. Only published/active targets are counted. UUID event IDs deduplicate retries;
invalid batches fail atomically, and expired or unavailable targets are ignored.

The mobile queue keeps up to 500 events for seven days. It retries on foreground
heartbeats and resume. Guest events remain anonymous after sign-in; authenticated
events are not sent as a different account. Queue batches are scoped to the API
server. Requests have an eight-second timeout and do not follow redirects.

`GET /api/admin/analytics/visits` requires an active admin session. Its aggregate
response contains no visitor IDs, phone numbers or individual customer records.
Guests can submit analytics, so these counters measure activity, not verified people.

## Compatibility and deployment

Migrations 0020 and 0021 add the visit table and nullable guest identity. They do
not replace the existing database or alter customer/product records. Authenticated
clients without `visitor_id` remain compatible. Existing OTP dispatch is unchanged.

`deploy-visit-analytics.sh` installs a checksummed allowlist package against verified
base-file hashes. It takes and validates a full PostgreSQL backup first, checks
preserved record IDs, applies only the allowed additive migrations, gracefully
reloads Django, restarts the Go API and atomically switches the admin HTML.
Hashed assets from the previous panel remain available for already-open browsers.
The deployment includes old mobile endpoint and service health checks.

On failure it restores backed-up models, routes, ingestion code, API binary and
admin HTML. It retains the database, migrations and newly collected data. Never
reverse the migrations or restore an old database merely to roll back code.

Final deployment: `20261129T081454Z`.
Server backup: `/home/ubuntu/atelyam-backups/visit-analytics-20261129T081454Z`.
Mac backup: `.local/output/deploy/production-visits-backup-20261129T081454Z`.

## Verification, 29 November 2026

- Django: 11 tests, including guest identity, authenticated compatibility,
  malformed batches, retry deduplication, legacy product counters and app activity.
- Go: full tests plus isolated PostgreSQL integration fixtures for UTC+5 boundaries,
  period-wide distinct counts, guest-to-account transitions, ranking and pagination.
- Flutter: seven tests covering delivery retries, persistent guest identity,
  account/server isolation, concurrent queue writes, expiry and existing category UI.
  Analysis of changed tracker files passed.
- Admin: TypeScript/Vite build and browser checks for counts, visitor sorting,
  tabs, pagination, search, language switching and 390px layout passed.
- Physical Android, direct production connection: one business type, one shop,
  the same product opened twice, and one product category produced **5 visits,
  1 unique visitor, 1 guest visitor, 0 signed-in accounts**. Authenticated production
  admin API results matched database aggregates for all four kinds. Verification
  sessions were removed immediately after the read checks.
- All previous 1,425 users, 1,415 accounts, 1,079 products, 107 businesses,
  11 business categories and 13 product categories remained. The OTP monitoring
  service on the Android device remained active.

The customer app installed on Android is a debug test build pointing at production.
Release signing is unavailable locally because `mobile/app/android/key.properties` is
missing. No store release was published and no signing credentials were replaced.
