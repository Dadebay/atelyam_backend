#!/usr/bin/env bash
set -Eeuo pipefail
PACKAGE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
RELEASE_ID=$(cat "$PACKAGE/RELEASE_ID")
BACKUP=/home/ubuntu/atelyam-backups/$RELEASE_ID
[[ -f "$BACKUP/COMPLETE" && -e /var/www/atelyam-admin/index.html ]] || { echo 'Complete install.sh first.'; exit 1; }
[[ ! -e /etc/nginx/sites-enabled/atelyam-https ]] || { echo 'HTTPS site already exists; inspect it before retrying.'; exit 1; }
sudo nginx -t
# Existing port-80 site keeps serving the old web application. Only an ACME
# challenge subdirectory is added to its already configured document root.
install -d -m 755 /home/ubuntu/web/.well-known /home/ubuntu/web/.well-known/acme-challenge
printf 'atelyam-acme-ready\n' > /home/ubuntu/web/.well-known/acme-challenge/atelyam-preflight
chmod 644 /home/ubuntu/web/.well-known/acme-challenge/atelyam-preflight
[[ $(curl --fail --silent http://216.250.11.255/.well-known/acme-challenge/atelyam-preflight) == atelyam-acme-ready ]]
if [[ ! -x /opt/atelyam-certbot/bin/certbot ]]; then
  sudo python3 -m venv /opt/atelyam-certbot
  sudo /opt/atelyam-certbot/bin/pip install --no-cache-dir 'certbot==5.4.0'
fi
sudo /opt/atelyam-certbot/bin/certbot certonly --non-interactive --agree-tos --register-unsafely-without-email \
  --preferred-profile shortlived --webroot --webroot-path /home/ubuntu/web --ip-address 216.250.11.255
sudo test -s /etc/letsencrypt/live/216.250.11.255/fullchain.pem
sudo tee /etc/nginx/sites-available/atelyam-https >/dev/null <<'NGINX'
server {
    listen 443 ssl;
    server_name 216.250.11.255;
    ssl_certificate /etc/letsencrypt/live/216.250.11.255/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/216.250.11.255/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    root /var/www/atelyam-admin;
    index index.html;
    client_max_body_size 30m;
    add_header X-Content-Type-Options nosniff always;
    add_header Referrer-Policy same-origin always;
    location /api/admin/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 90s;
    }
    location = /health { proxy_pass http://127.0.0.1:8080; }
    location = /mobile/sms/ { return 404; }
    location = /mobile/uzsms/ { return 404; }
    location /mobile/ {
        proxy_pass http://unix:/run/atelyam.sock;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Real-IP $remote_addr;
    }
    location /notifications/ {
        proxy_pass http://unix:/run/atelyam.sock;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
    }
    location ^~ /media/ {
        alias /home/ubuntu/atelyam/media/;
        expires 1h;
    }
    location /assets/ { try_files $uri =404; expires 1y; }
    location = /index.html { add_header Cache-Control 'no-cache'; }
    location / { try_files $uri /index.html; }
}
NGINX
sudo ln -s /etc/nginx/sites-available/atelyam-https /etc/nginx/sites-enabled/atelyam-https
if ! sudo nginx -t; then
  sudo unlink /etc/nginx/sites-enabled/atelyam-https
  exit 1
fi
sudo systemctl reload nginx
sudo install -d -m 755 /etc/letsencrypt/renewal-hooks/deploy
sudo tee /etc/letsencrypt/renewal-hooks/deploy/atelyam-nginx >/dev/null <<'HOOK'
#!/bin/sh
set -e
/usr/sbin/nginx -t
/bin/systemctl reload nginx
HOOK
sudo chmod 755 /etc/letsencrypt/renewal-hooks/deploy/atelyam-nginx
sudo tee /etc/systemd/system/atelyam-certbot.service >/dev/null <<'SERVICE'
[Unit]
Description=Renew Atelyam IP TLS certificate
[Service]
Type=oneshot
ExecStart=/opt/atelyam-certbot/bin/certbot renew --quiet
SERVICE
sudo tee /etc/systemd/system/atelyam-certbot.timer >/dev/null <<'TIMER'
[Unit]
Description=Hourly renewal check for short-lived Atelyam certificate
[Timer]
OnCalendar=hourly
RandomizedDelaySec=300
Persistent=true
[Install]
WantedBy=timers.target
TIMER
sudo systemctl daemon-reload
sudo systemctl enable --now atelyam-certbot.timer
curl --fail --silent --show-error https://216.250.11.255/health
[[ $(curl -s -o /dev/null -w '%{http_code}' https://216.250.11.255/api/admin/me) == 401 ]]
curl --fail --silent --show-error https://216.250.11.255/ > "$BACKUP/admin-index-after.html"
echo 'Admin and API available at https://216.250.11.255. TLS renewal timer enabled.'
