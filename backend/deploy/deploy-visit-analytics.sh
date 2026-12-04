#!/usr/bin/env bash
# Add visit analytics to the existing HTTP deployment without replacing customer data.
set -Eeuo pipefail
umask 077
PACKAGE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ID=$(cat "$PACKAGE/RELEASE_ID")
[[ "$ID" =~ ^[0-9]{8}T[0-9]{6}Z$ ]]
CURRENT=/home/ubuntu/atelyam-releases/20261128T190539Z
BACKUP=/home/ubuntu/atelyam-backups/visit-analytics-$ID
PYTHON=/home/ubuntu/venv/bin/python
exec 9>/home/ubuntu/.atelyam-deploy.lock
flock -n 9
cd "$PACKAGE"
sha256sum --check --quiet SHA256SUMS
[[ $(systemctl show atelyam -p WorkingDirectory --value) == "$CURRENT/backend" ]]
[[ $(readlink -f /var/www/atelyam-admin) == "$CURRENT/admin" ]]
if [[ -f "$BACKUP/COMPLETE" ]]; then
  curl --fail --silent http://127.0.0.1:7000/health
  echo 'Visit analytics already installed.'
  exit 0
fi
if [[ ! -d "$BACKUP" ]]; then
  # These hashes are the verified production base, including automatic OTP dispatch.
  (cd "$CURRENT"; sha256sum --check --quiet "$PACKAGE/EXPECTED_BASE_SHA256")
  mkdir -p "$BACKUP/mobile"
  cp -a "$CURRENT/backend/mobile/models.py" "$CURRENT/backend/mobile/urls.py" "$CURRENT/backend/mobile/visit_events.py" "$BACKUP/mobile/"
  cp -a "$CURRENT/bin/atelyam-api" "$BACKUP/atelyam-api"
  cp -a "$CURRENT/admin/index.html" "$BACKUP/admin-index.html"
  sudo sha256sum /etc/atelyam/api.env > "$BACKUP/api-env.sha256"
  cd "$CURRENT/backend"
  DJANGO_SETTINGS_MODULE=app.deploy_settings "$PYTHON" "$PACKAGE/visit-data-check.py" backup "$BACKUP"
  touch "$BACKUP/PREPARED"
fi
[[ -f "$BACKUP/PREPARED" ]]

restore_code() {
  cp "$BACKUP/mobile/models.py" "$CURRENT/backend/mobile/models.py"
  cp "$BACKUP/mobile/urls.py" "$CURRENT/backend/mobile/urls.py"
  cp "$BACKUP/mobile/visit_events.py" "$CURRENT/backend/mobile/visit_events.py"
  install -m 755 "$BACKUP/atelyam-api" "$CURRENT/bin/atelyam-api.rollback"
  mv "$CURRENT/bin/atelyam-api.rollback" "$CURRENT/bin/atelyam-api"
  cp "$BACKUP/admin-index.html" "$CURRENT/admin/index.html.rollback"
  mv "$CURRENT/admin/index.html.rollback" "$CURRENT/admin/index.html"
  sudo systemctl kill --kill-who=main -s HUP atelyam
  sudo systemctl restart atelyam-api
  echo 'Previous application code restored. Database and collected visits retained.'
}
recover() { code=$?; trap - ERR INT TERM; restore_code; (( code != 0 )) || code=1; exit "$code"; }
trap recover ERR INT TERM

for relative in mobile/models.py mobile/urls.py mobile/visit_events.py mobile/migrations/0020_visit_event.py mobile/migrations/0021_visit_guests.py; do
  install -m 644 "$PACKAGE/backend/$relative" "$CURRENT/backend/$relative.next"
  mv "$CURRENT/backend/$relative.next" "$CURRENT/backend/$relative"
done
cd "$CURRENT/backend"
DJANGO_SETTINGS_MODULE=app.deploy_settings "$PYTHON" "$PACKAGE/visit-data-check.py" migrate "$BACKUP"
sudo sha256sum --check --quiet "$BACKUP/api-env.sha256"
sudo systemctl kill --kill-who=main -s HUP atelyam

install -m 755 "$PACKAGE/bin/atelyam-api" "$CURRENT/bin/atelyam-api.next"
mv "$CURRENT/bin/atelyam-api.next" "$CURRENT/bin/atelyam-api"
sudo systemctl restart atelyam-api
curl --fail --silent --show-error --retry 8 --retry-all-errors --retry-delay 1 http://127.0.0.1:7000/health
[[ $(curl --silent -o /dev/null -w '%{http_code}' http://127.0.0.1:7000/api/admin/analytics/visits) == 401 ]]
# HUP keeps old workers serving until replacements finish booting. Wait for the new route.
ready=0
for attempt in {1..20}; do
  status=$(curl --max-time 3 --silent -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"events":[]}' http://127.0.0.1:7000/mobile/visits/) || status=000
  if [[ "$status" == 400 ]]; then ready=1; break; fi
  sleep 1
done
if [[ "$ready" != 1 ]]; then echo "New mobile route did not become ready: HTTP $status"; false; fi
for endpoint in cats banners hashtags getPopular; do
  curl --fail --silent --show-error "http://127.0.0.1:7000/mobile/$endpoint/" > /dev/null
done
# Keep old hashed assets for already-open panels, then switch index.html atomically.
cp -a "$PACKAGE/admin/assets/." "$CURRENT/admin/assets/"
install -m 644 "$PACKAGE/admin/index.html" "$CURRENT/admin/index.html.next"
mv "$CURRENT/admin/index.html.next" "$CURRENT/admin/index.html"
curl --fail --silent http://127.0.0.1:7000/ > "$BACKUP/new-admin-index.html"
cmp "$PACKAGE/admin/index.html" "$BACKUP/new-admin-index.html"
sudo systemctl is-active atelyam atelyam-api nginx
date -u +%FT%TZ > "$BACKUP/COMPLETE"
trap - ERR INT TERM
echo "Visit analytics deployed. Backup: $BACKUP"
