#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
PACKAGE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
RELEASE_ID=$(cat "$PACKAGE/RELEASE_ID")
[[ "$RELEASE_ID" =~ ^[0-9]{8}T[0-9]{6}Z$ ]] || exit 1
ORIGINAL=/home/ubuntu/atelyam
PYTHON=/home/ubuntu/venv/bin/python
RELEASE=/home/ubuntu/atelyam-releases/$RELEASE_ID
BACKUP=/home/ubuntu/atelyam-backups/$RELEASE_ID
DROPIN=/etc/systemd/system/atelyam.service.d/90-release.conf
NGINX_SITE=$(readlink -f /etc/nginx/sites-enabled/atelyam)
[[ $(id -un) == ubuntu && $(uname -m) == x86_64 ]] || { echo 'Run as ubuntu on the production x86_64 server.'; exit 1; }
exec 9>/home/ubuntu/.atelyam-deploy.lock
flock -n 9 || { echo 'Another deployment is running.'; exit 1; }
cd "$PACKAGE"
sha256sum --check --quiet SHA256SUMS
[[ ! -e "$BACKUP/COMPLETE" ]] || { echo "Already installed: $RELEASE_ID"; exit 0; }
[[ ! -e "$BACKUP" && ! -e "$RELEASE" ]] || { echo 'Partial deployment exists. Inspect its log and rollback before retrying with a new release ID.'; exit 1; }
sudo -n true
[[ $(sudo systemctl show atelyam -p WorkingDirectory --value) == "$ORIGINAL" ]] || { echo 'Unexpected active release; inspect before applying.'; exit 1; }
[[ ! -e "$DROPIN" && ! -e /etc/systemd/system/atelyam-api.service && ! -e /etc/atelyam/api.env ]] || { echo 'Existing deployment configuration found; do not overwrite it.'; exit 1; }
[[ -x "$PYTHON" && -f "$ORIGINAL/app/settings.py" && -f "$ORIGINAL/notifications/atelyam.json" ]] || exit 1
[[ $(df -Pk /home/ubuntu | awk 'NR==2 {print $4}') -gt 900000 ]] || { echo 'At least 900 MB free space is required for backups and staging.'; exit 1; }
sudo nginx -t
if sudo ss -ltn | awk '{print $4}' | grep -Eq ':8080$'; then
  echo 'Port 8080 is already in use. Nothing changed.'; exit 1
fi
mkdir -p "$BACKUP"
mkdir -p /home/ubuntu/atelyam-releases
chmod 755 /home/ubuntu/atelyam-releases
mkdir -m 755 "$RELEASE"
cp -R "$PACKAGE/backend" "$PACKAGE/bin" "$PACKAGE/admin" "$RELEASE/"
find "$RELEASE" -type d -exec chmod 755 {} +
find "$RELEASE" -type f -exec chmod 644 {} +
chmod 755 "$RELEASE/bin/atelyam-api"
sudo -u www-data test -r "$RELEASE/admin/index.html"
cp "$ORIGINAL/app/settings.py" "$RELEASE/backend/app/settings.py"
chmod 600 "$RELEASE/backend/app/settings.py"
ln -s "$ORIGINAL/media" "$RELEASE/backend/media"
ln -s "$ORIGINAL/static" "$RELEASE/backend/static"
ln -s "$ORIGINAL/notifications/atelyam.json" "$RELEASE/backend/notifications/atelyam.json"
cat > "$RELEASE/backend/app/deploy_settings.py" <<'PY'
from .settings import *
DEBUG = False
ALLOWED_HOSTS = list(set(ALLOWED_HOSTS + ['216.250.11.255', 'localhost', '127.0.0.1']))
MEDIA_ROOT = '/home/ubuntu/atelyam/media'
STATIC_ROOT = '/home/ubuntu/atelyam/static'
PUSH_NOTIFICATIONS_SETTINGS = dict(PUSH_NOTIFICATIONS_SETTINGS, FCM_CREDENTIAL_FILE='/home/ubuntu/atelyam/notifications/atelyam.json')
SECURE_PROXY_SSL_HEADER = ('HTTP_X_FORWARDED_PROTO', 'https')
CSRF_TRUSTED_ORIGINS = list(set(globals().get('CSRF_TRUSTED_ORIGINS', []) + ['https://216.250.11.255']))
PY
export DJANGO_SETTINGS_MODULE=app.deploy_settings PYTHONDONTWRITEBYTECODE=1
cd "$RELEASE/backend"
"$PYTHON" manage.py check
"$PYTHON" manage.py migrate --plan > "$BACKUP/migration-plan.txt"
"$PYTHON" "$PACKAGE/server_data.py" go-env "$BACKUP/api.env"
sudo systemctl cat atelyam --no-pager > "$BACKUP/atelyam.service.txt"
sudo tar -czf "$BACKUP/nginx-config.tar.gz" -C /etc nginx
sudo chown ubuntu:ubuntu "$BACKUP/nginx-config.tar.gz"
chmod 600 "$BACKUP/nginx-config.tar.gz"
sudo cp "$NGINX_SITE" "$BACKUP/atelyam.nginx.conf"
printf '%s\n' "$NGINX_SITE" > "$BACKUP/nginx-site-path.txt"

stopped=0
dropin_written=0
api_written=0
nginx_written=0
recover() {
  status=$?
  if [[ "$status" == 0 ]]; then status=1; fi
  trap - ERR INT TERM
  echo "Deployment stopped (status $status). Backup: $BACKUP"
  if (( api_written )); then sudo systemctl disable --now atelyam-api || true; fi
  if (( dropin_written )); then sudo rm -f "$DROPIN"; fi
  if (( nginx_written )); then
    sudo cp "$BACKUP/atelyam.nginx.conf" "$NGINX_SITE"
    sudo nginx -t && sudo systemctl reload nginx
  fi
  sudo systemctl daemon-reload
  if (( stopped )); then sudo systemctl start atelyam.socket atelyam.service || true; fi
  echo 'Original Django service restored. Additive database changes and every backup retained; no database restore was performed.'
  exit "$status"
}
trap recover ERR INT TERM

# Stop both writer and socket activation during the consistent backup/migration.
stopped=1
sudo systemctl stop atelyam.socket atelyam.service
sudo -u postgres pg_dump -Fc --no-owner --no-acl fason > "$BACKUP/fason.dump"
pg_restore --list "$BACKUP/fason.dump" > "$BACKUP/fason.dump.list"
test -s "$BACKUP/fason.dump.list"
pg_restore --file=/dev/null "$BACKUP/fason.dump"
tar --exclude='__pycache__' --exclude='*.pyc' -czf "$BACKUP/original-code-and-media.tar.gz" -C /home/ubuntu atelyam
"$PYTHON" "$PACKAGE/server_data.py" snapshot "$BACKUP/before.json"
"$PYTHON" manage.py migrate --noinput
for migration in "$PACKAGE"/sql/*.sql; do
  "$PYTHON" "$PACKAGE/server_data.py" sql "$migration"
done
"$PYTHON" "$PACKAGE/server_data.py" verify "$BACKUP/before.json" | tee "$BACKUP/preservation-result.txt"

# New filenames are immutable; existing uploads and old logos are never replaced.
for image in "$PACKAGE"/media/category/*.png; do
  destination="$ORIGINAL/media/category/$(basename "$image")"
  if [[ -e "$destination" ]]; then cmp "$image" "$destination"; else install -m 644 "$image" "$destination"; fi
done
"$PYTHON" "$PACKAGE/server_data.py" icons "$PACKAGE/category-images.json" "$BACKUP/category-images-before.json"

# DEBUG=False must not break media URLs used by installed mobile versions.
nginx_written=1
sudo python3 - "$NGINX_SITE" <<'PY'
import re, sys
from pathlib import Path
path = Path(sys.argv[1])
text = path.read_text()
if not re.search(r'location\s+(?:\^~\s+)?/media/', text):
    if text.count('server {') != 1:
        raise SystemExit('Unexpected legacy nginx configuration')
    text = text.replace('server {', 'server {\n    location ^~ /media/ {\n        alias /home/ubuntu/atelyam/media/;\n    }', 1)
    path.write_text(text)
PY
sudo nginx -t
sudo systemctl reload nginx

sudo install -d -m 755 /etc/systemd/system/atelyam.service.d
dropin_written=1
sudo tee "$DROPIN" >/dev/null <<EOF
[Service]
WorkingDirectory=$RELEASE/backend
Environment=DJANGO_SETTINGS_MODULE=app.deploy_settings
Environment=PYTHONDONTWRITEBYTECODE=1
EOF
sudo install -d -m 750 -o root -g ubuntu /etc/atelyam
sudo install -m 600 -o root -g root "$BACKUP/api.env" /etc/atelyam/api.env
api_written=1
sudo tee /etc/systemd/system/atelyam-api.service >/dev/null <<EOF
[Unit]
Description=Atelyam admin and SMS API
After=network-online.target postgresql.service
Wants=network-online.target
[Service]
User=ubuntu
Group=www-data
WorkingDirectory=$RELEASE
EnvironmentFile=/etc/atelyam/api.env
ExecStart=$RELEASE/bin/atelyam-api
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=$ORIGINAL/media
UMask=0022
[Install]
WantedBy=multi-user.target
EOF
sudo systemctl daemon-reload
sudo systemctl start atelyam.socket atelyam.service
sudo systemctl enable --now atelyam-api
curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 http://127.0.0.1:8080/health
curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 -H 'Host: 216.250.11.255' http://127.0.0.1:7000/mobile/cats/ > "$BACKUP/cats-after.json"
"$PYTHON" -c 'import json,sys; data=json.load(open(sys.argv[1])); assert data; print("Legacy mobile categories: OK")' "$BACKUP/cats-after.json"
curl --fail --silent --show-error -H 'Host: 216.250.11.255' http://127.0.0.1:7000/media/category/atelyam-fashion-house-a860ac728c0b.png > /dev/null
[[ $(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/api/admin/me) == 401 ]]
sudo install -d -m 755 /var/www
[[ ! -e /var/www/atelyam-admin ]] || { echo 'Admin document root already exists'; false; }
sudo ln -s "$RELEASE/admin" /var/www/atelyam-admin
sha256sum "$BACKUP/fason.dump" "$BACKUP/original-code-and-media.tar.gz" > "$BACKUP/BACKUP_SHA256SUMS"
date -u +%FT%TZ > "$BACKUP/COMPLETE"
trap - ERR INT TERM
printf '\nBackend installed. Backup: %s\nNext: bash %s/enable-https.sh\n' "$BACKUP" "$PACKAGE"
