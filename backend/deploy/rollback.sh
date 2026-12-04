#!/usr/bin/env bash
# Application rollback only: never restore an old dump over new customer data.
set -Eeuo pipefail
PACKAGE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
RELEASE_ID=$(cat "$PACKAGE/RELEASE_ID")
[[ -d /home/ubuntu/atelyam-backups/$RELEASE_ID ]] || exit 1
BACKUP=/home/ubuntu/atelyam-backups/$RELEASE_ID
sudo systemctl disable --now atelyam-api || true
DROPIN=/etc/systemd/system/atelyam.service.d/90-release.conf
if [[ -f "$DROPIN" ]]; then
  sudo grep -Fq "/home/ubuntu/atelyam-releases/$RELEASE_ID/backend" "$DROPIN"
  sudo mv "$DROPIN" "/home/ubuntu/atelyam-backups/$RELEASE_ID/disabled-release.conf"
fi
for site in atelyam-https atelyam-admin-local; do
  if [[ -L /etc/nginx/sites-enabled/$site ]]; then
    sudo unlink "/etc/nginx/sites-enabled/$site"
  fi
done
sudo nginx -t
sudo systemctl reload nginx
if [[ -f "$BACKUP/nginx-site-path.txt" ]]; then
  NGINX_SITE=$(cat "$BACKUP/nginx-site-path.txt")
  sudo cp "$BACKUP/atelyam.nginx.conf" "$NGINX_SITE"
  sudo nginx -t
  sudo systemctl reload nginx
fi
sudo systemctl daemon-reload
sudo systemctl restart atelyam.service
curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 -H 'Host: 216.250.11.255' http://127.0.0.1:7000/mobile/cats/ >/dev/null
echo 'Original backend restored. All users, media, database additions and backups retained.'
