#!/usr/bin/env bash
# Update the running release in place: view milestones, business rejection, admin
# removal, inactive audience, OTP reminder and waiting codes. No product import.
set -Eeuo pipefail
umask 077
PACKAGE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
ID=$(cat "$PACKAGE/RELEASE_ID")
[[ "$ID" =~ ^[0-9]{8}T[0-9]{6}Z$ ]]
BACKUP=/home/ubuntu/atelyam-backups/update-$ID
PYTHON=/home/ubuntu/venv/bin/python
CHANGED=(mobile/models.py mobile/views.py)
ADDED=(mobile/view_milestones.py mobile/migrations/0022_account_view_milestone.py)
exec 9>/home/ubuntu/.atelyam-deploy.lock
flock -n 9
cd "$PACKAGE"
sha256sum --check --quiet SHA256SUMS
CURRENT=$(dirname "$(systemctl show atelyam -p WorkingDirectory --value)")
[[ "$CURRENT" == /home/ubuntu/atelyam-releases/* ]]
[[ $(readlink -f /var/www/atelyam-admin) == "$CURRENT/admin" ]]
if [[ -f "$BACKUP/COMPLETE" ]]; then echo 'Already installed.'; exit 0; fi
[[ ! -e "$BACKUP" ]] || { echo "Earlier attempt found: $BACKUP. Inspect it first."; exit 1; }
(cd "$CURRENT"; sha256sum --check --quiet "$PACKAGE/EXPECTED_BASE_SHA256") || { echo 'Live code differs from the expected base. Nothing changed.'; exit 1; }
"$PYTHON" -c 'import django; assert django.VERSION >= (5, 0), django.VERSION'
[[ $(df -Pk /home/ubuntu | awk 'NR==2 {print $4}') -gt 300000 ]] || { echo 'At least 300 MB free space is required.'; exit 1; }
sudo -n true

export DJANGO_SETTINGS_MODULE=app.deploy_settings PYTHONDONTWRITEBYTECODE=1
mkdir -p "$BACKUP/mobile"
for file in "${CHANGED[@]}"; do cp -a "$CURRENT/backend/$file" "$BACKUP/$file"; done
cp -a "$CURRENT/bin/atelyam-api" "$BACKUP/atelyam-api"
cp -a "$CURRENT/admin/index.html" "$BACKUP/admin-index.html"
cd "$CURRENT/backend"
"$PYTHON" "$PACKAGE/visit-data-check.py" backup "$BACKUP"

# The new column has a database default, so the previous code keeps working with it.
restore_code() {
  for file in "${CHANGED[@]}"; do cp "$BACKUP/$file" "$CURRENT/backend/$file"; done
  install -m 755 "$BACKUP/atelyam-api" "$CURRENT/bin/atelyam-api.rollback"
  mv "$CURRENT/bin/atelyam-api.rollback" "$CURRENT/bin/atelyam-api"
  cp "$BACKUP/admin-index.html" "$CURRENT/admin/index.html"
  sudo systemctl kill --kill-who=main -s HUP atelyam
  sudo systemctl restart atelyam-api
  echo "Previous application code restored. Database kept. Backup: $BACKUP"
}
recover() { code=$?; trap - ERR INT TERM; restore_code; (( code != 0 )) || code=1; exit "$code"; }
trap recover ERR INT TERM

for file in "${ADDED[@]}" "${CHANGED[@]}"; do
  install -m 644 "$PACKAGE/backend/$file" "$CURRENT/backend/$file.next"
  mv "$CURRENT/backend/$file.next" "$CURRENT/backend/$file"
done
"$PYTHON" manage.py check
"$PYTHON" "$PACKAGE/visit-data-check.py" migrate "$BACKUP" 0022_account_view_milestone
"$PYTHON" "$PACKAGE/server_data.py" sql "$PACKAGE/sql/0009_inactive_audience.sql"
sudo systemctl kill --kill-who=main -s HUP atelyam

install -m 755 "$PACKAGE/bin/atelyam-api" "$CURRENT/bin/atelyam-api.next"
mv "$CURRENT/bin/atelyam-api.next" "$CURRENT/bin/atelyam-api"
sudo systemctl restart atelyam-api
curl --fail --silent --show-error --retry 8 --retry-all-errors --retry-delay 1 http://127.0.0.1:7000/health
[[ $(curl --silent -o /dev/null -w '%{http_code}' http://127.0.0.1:7000/api/admin/push/audiences) == 401 ]]
[[ $(curl --silent -o /dev/null -w '%{http_code}' http://127.0.0.1:7000/api/admin/sms/otps) == 401 ]]
sleep 5
for endpoint in cats banners hashtags getPopular; do
  curl --fail --silent --show-error "http://127.0.0.1:7000/mobile/$endpoint/" > /dev/null
done
# Keep old hashed assets for already-open panels, then switch index.html atomically.
cp -a "$PACKAGE/admin/assets/." "$CURRENT/admin/assets/"
install -m 644 "$PACKAGE/admin/index.html" "$CURRENT/admin/index.html.next"
mv "$CURRENT/admin/index.html.next" "$CURRENT/admin/index.html"
curl --fail --silent http://127.0.0.1:7000/ | cmp - "$PACKAGE/admin/index.html"
sudo systemctl is-active atelyam atelyam-api nginx
date -u +%FT%TZ > "$BACKUP/COMPLETE"
trap - ERR INT TERM
echo "Update deployed. Backup: $BACKUP"
