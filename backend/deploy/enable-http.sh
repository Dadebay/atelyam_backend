#!/usr/bin/env bash
# The deployment owner explicitly chose IP-only HTTP on the existing port 7000.
set -Eeuo pipefail
umask 077
PACKAGE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
RELEASE_ID=$(cat "$PACKAGE/RELEASE_ID")
BACKUP=/home/ubuntu/atelyam-backups/$RELEASE_ID
[[ -f "$BACKUP/COMPLETE" && -e /var/www/atelyam-admin/index.html ]]
SITE=$(readlink -f /etc/nginx/sites-enabled/atelyam)
if [[ -e "$BACKUP/before-http.nginx.conf" ]]; then
  # Retry only after a previous failed attempt restored both originals exactly.
  sudo cmp "$SITE" "$BACKUP/before-http.nginx.conf"
  sudo cmp /etc/atelyam/api.env "$BACKUP/before-http.api.env"
else
  sudo cp "$SITE" "$BACKUP/before-http.nginx.conf"
  sudo cp /etc/atelyam/api.env "$BACKUP/before-http.api.env"
fi
recover() {
  status=$?
  trap - ERR INT TERM
  sudo cp "$BACKUP/before-http.nginx.conf" "$SITE"
  sudo cp "$BACKUP/before-http.api.env" /etc/atelyam/api.env
  sudo nginx -t && sudo systemctl reload nginx
  sudo systemctl restart atelyam-api
  exit "${status:-1}"
}
trap recover ERR INT TERM
sudo python3 - "$SITE" <<'PY'
from pathlib import Path
import sys

path = Path(sys.argv[1])
text = path.read_text()
assert text.count('server {') == 1 and 'listen 7000;' in text
assert 'location /api/admin/' not in text
routes = '''server {
    # Atelyam Studio on the existing IP/HTTP port; legacy Django routes remain.
    client_max_body_size 30m;
    location = / {
        root /var/www/atelyam-admin;
        try_files /index.html =404;
        add_header Cache-Control "no-store";
    }
    location /assets/ {
        root /var/www/atelyam-admin;
        try_files $uri =404;
    }
    location ~ ^/(logo-(dark|light)\\.png|gilroy-(regular|medium|semibold|bold)\\.ttf)$ {
        root /var/www/atelyam-admin;
        try_files $uri =404;
    }
    location /api/admin/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 90s;
    }
    location = /health { proxy_pass http://127.0.0.1:8080; }
'''
path.write_text(text.replace('server {', routes, 1))
env = Path('/etc/atelyam/api.env')
lines = env.read_text().splitlines()
assert sum(line.startswith('ADMIN_COOKIE_SECURE=') for line in lines) == 1
env.write_text('\n'.join('ADMIN_COOKIE_SECURE=0' if line.startswith('ADMIN_COOKIE_SECURE=') else line for line in lines) + '\n')
PY
sudo nginx -t
sudo systemctl restart atelyam-api
sudo systemctl reload nginx
curl --fail --silent --show-error --retry 5 --retry-all-errors --retry-delay 1 -H 'Host: 216.250.11.255' http://127.0.0.1:7000/health
[[ $(curl --silent -o /dev/null -w '%{http_code}' http://127.0.0.1:7000/api/admin/me) == 401 ]]
curl --fail --silent --show-error http://127.0.0.1:7000/ > "$BACKUP/http-admin-index.html"
for endpoint in cats banners hashtags getPopular; do
  curl --fail --silent --show-error "http://127.0.0.1:7000/mobile/$endpoint/" > /dev/null
done
curl --fail --silent --show-error http://127.0.0.1:7000/logo-dark.png > /dev/null
curl --fail --silent --show-error http://127.0.0.1:7000/media/category/atelyam-fashion-house-a860ac728c0b.png > /dev/null
date -u +%FT%TZ > "$BACKUP/HTTP_ENABLED"
trap - ERR INT TERM
echo 'Admin and SMS API available at http://216.250.11.255:7000. HTTP is unencrypted.'
