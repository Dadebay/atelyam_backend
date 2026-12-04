# Atelyam production update — 216.250.11.255

Current deployment decision (2026-11-29): the owner explicitly chose IP-only
HTTP after ACME validation was blocked by the network. Production admin and
SMS API use `http://216.250.11.255:7000`. `enable-http.sh` adds the admin/API
routes to the existing listener and allows its session cookies over HTTP;
traffic is unencrypted. Legacy mobile, Django admin and media paths stay intact.
The HTTPS instructions below are an optional future migration, not a pending
requirement for this deployment. See [PRODUCTION-STATUS.md](PRODUCTION-STATUS.md) for
the applied production state and verified backup locations.

This package updates code against the **existing live `fason` database**.
It contains no local database dump, local passwords, Firebase private keys,
customer photos, dependency directories, or mobile release build.

## Local workspace

Deployment sources live in `backend/deploy/`. From the workspace root, connect
with `bash backend/deploy/Servere-Baglan.command`. Local backups and packages
are kept in the ignored `.local/output/deploy/` directory.

After building the current Go binary at `.local/output/deploy/build/bin/atelyam-api`
and the admin UI with `npm --prefix admin run build`, run
`python3 backend/deploy/build_release.py` to prepare a package. Packaging is local;
it does not upload or install anything on the server.

## Changes

- New React admin build and Linux amd64 Go admin/SMS API.
- Updated Django code and migrations through mobile 0019 / notifications 0002.
- Eight additive Go SQL migrations. No table, customer row or media deletion.
- Eleven new category logo files; only their matching category `img` paths change.
- Existing Django credentials, SECRET_KEY/JWT signing and media directory retained.
- Existing mobile port 7000, old web ports 80/3000 and stock port 9000 retained.
- New HTTPS admin/API on 443; Go listens only on loopback 8080.

## Upload and install

Upload the archive and its `.sha256` file to `/home/ubuntu/` using a VPN-free
connection. Verify the checksum, extract it, and run as `ubuntu`:

```sh
sha256sum --check atelyam-release-RELEASE_ID.tar.gz.sha256
tar -xzf atelyam-release-RELEASE_ID.tar.gz
bash atelyam-release-RELEASE_ID/install.sh
bash atelyam-release-RELEASE_ID/enable-https.sh
```

Installation checks dependencies before pausing Django writes for backup and
migrations. It backs up the full live database, existing code/media and nginx
configuration under `/home/ubuntu/atelyam-backups/RELEASE_ID` (private access).
Every original database row is compared using its original columns before
changing logo paths. Added business profiles are allowed; original profiles
must be unchanged. Migration 0013 can add missing business profiles and link
existing products; no users, profiles or products are removed.

If migration, preservation or initial health checks fail, the script restores
the original Django service configuration. It does **not** restore the database
automatically. A partial attempt is retained for inspection rather than silently
retried. Take a new backup/release ID after resolving the failure.

HTTPS requires port 80 to remain publicly reachable for ACME and port 443 to be
allowed by the existing firewall/provider. The HTTPS script uses official
Certbot 5.4.0 and Let's Encrypt's short-lived IP certificate profile; it accepts
the CA terms and registers without an email. If `python3 -m venv` is unavailable,
install Ubuntu's `python3-venv` package first. The renewal timer checks hourly.
Reference: https://letsencrypt.org/2026/03/11/shorter-certs-certbot

## Verify before releasing the mobile update

- Check `preservation-result.txt`, backup checksums and service health.
- Open `https://216.250.11.255`, sign in with an existing administrator account.
- Confirm live user/product counts, existing media and all eleven category icons.
- Check old `/mobile/cats/`, `/mobile/banners/`, `/mobile/hashtags/` on port 7000.
- Verify `systemctl status atelyam atelyam-api nginx` and certificate renewal.
- Pair the existing SMS device separately, then run one authorized login/SMS test.
  This installer never starts a bulk SMS campaign or sends an OTP itself.
- Test existing user login on the candidate mobile build before publishing it.

## Rollback

Run `bash atelyam-release-RELEASE_ID/rollback.sh` to return to original Django
code and disable the new HTTPS/admin service. Added database schema, records,
logo files and all backups remain. Do not run `flush`, restore a local dump,
drop tables, delete media, or reverse migrations to roll back the application.
Restoring the live database from a backup requires a separate incident plan so
customer writes made after deployment are not lost.
