# Atelýam database transition

The PostgreSQL 15 dump remains the source of the existing data. These migrations
are additive and idempotent. They do not remove or rename Django tables, columns,
rows, user IDs, or media paths. The new Go admin reads the same database and keeps
its sessions and audit events in separate tables.

On a fresh Docker volume, `docker-compose.yml` runs the dump and then the four
Go admin SQL files in order. The mobile activity and product interaction tables
and device metadata are Django migrations; run `manage.py migrate` after the dump. On an
existing volume, apply the new files manually as below.

## Baseline from the local 8 November 2026 dump

| Table | Rows |
| --- | ---: |
| `auth_user` | 1,415 |
| `mobile_product` | 1,079 |
| `mobile_categoryuser` | 103 |
| `mobile_devices` | 465,000 |
| `mobile_orders` | 2 |
| `notifications_devices` | 10,498 |

The legacy product view table has 464,984 distinct `(product_id, device)` pairs.
Sixteen rows repeat a pair; no rows have been deleted. Two accounts have multiple
business records, so adding a unique constraint to `mobile_categoryuser.user_id`
would break existing data. Thirty-one stored product view counts differ from the
number of view rows, so the old counter must not be treated as an exact count.

## Business ownership repair

Run `python manage.py migrate mobile 0013` before deploying the matching mobile
API and admin API. The migration adds a nullable product-to-business link, creates
a business profile for accounts that have products but no profile, and links old
products when exactly one profile exists. For accounts with multiple profiles it
uses a unique exact name match; ambiguous products stay unlinked for manual review.
The migration never removes existing profiles or products and can be retried.

Before applying it to another database, save `mobile_categoryuser` and
`mobile_product` with `pg_dump --data-only`. Rolling back the application code
leaves the added column and repaired profiles intact; do not reverse the schema
migration unless product assignments have been exported. On the local November 8
dump, four profiles were restored from product ownership and all 1,079 products
were linked without an account mismatch. Account names alone are not enough to
recreate missing profile contact and social details.

`EXPLAIN ANALYZE` on the local dump confirmed the new composite index is used
for `(product_id, device)` lookups and the new product review index is used for
pending product ordering. A candidate index on business status was removed: with
103 rows PostgreSQL preferred a sequential scan.

## Apply locally

Run these after the database container is healthy:

```sh
docker compose exec -T db sh -lc 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < backend/db/migrations/0001_legacy_indexes.sql
docker compose exec -T db sh -lc 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < backend/db/migrations/0002_admin_foundation.sql
docker compose exec -T db sh -lc 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < backend/db/migrations/0003_targeted_push.sql
docker compose exec -T db sh -lc 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < backend/db/migrations/0004_broadcast.sql
docker compose run --rm web python manage.py migrate
```

`0001` uses PostgreSQL concurrent index creation and must not be wrapped in a
transaction. Verify all three indexes have `indisvalid = true` before use. Reapply
the file if an interrupted build left an invalid index, after dropping that
specific invalid index. `0002`, `0003`, `0004`, and Django migrations
`0011_app_session`, `0012_productinteraction`, and `notifications.0002` are
additive and transactional. Apply them before deploying the updated mobile app
or Go admin that reads app sessions and product interactions.

The old `mobile_devices` rows do not carry a dependable account identity, and
favorites were stored only on the phone. No historical per-user product views or
favorites are inferred from them. Updated app sessions create those records
under the authenticated user. `atelyam_admin_broadcasts` stores the target
audience, device count, outcome, and operator for each broadcast request.

## Rollback and later schema work

Application rollback is to stop the Go admin and continue using Django against
the same database. Leave the additive indexes, activity sessions, and admin tables
in place so usage and audit history are retained. If an index causes a measured regression, drop that index
concurrently after reviewing the query plan. Do not automatically drop admin
events or sessions.

Future schema changes must start with an inventory of retained mobile features.
The likely next candidates are explicit OTP challenge expiry and attempt limits,
transactional order totals, and an outbox for notifications. Those changes need
API compatibility and a data migration before old columns or hooks can be removed.
