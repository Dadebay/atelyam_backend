#!/bin/bash
set -euo pipefail

server_target='ubuntu@216.250.11.255'
socket_path="$HOME/.ssh/atelyam-deploy.sock"

if ssh -S "$socket_path" -O check "$server_target" 2>/dev/null; then
  printf '\nSunucu baglantisi zaten acik.\n'
  exit 0
fi

bind_options=()
if /sbin/ifconfig en13 2>/dev/null | /usr/bin/grep -q 'inet '; then
  bind_options=(-B en13)
fi

printf 'Sunucu SSH parolasini Terminale girin; parola kaydedilmez.\n'
ssh "${bind_options[@]}" -M -S "$socket_path" \
  -o ControlPersist=3600 -o StrictHostKeyChecking=yes \
  -o ConnectTimeout=15 -fN "$server_target"
ssh -S "$socket_path" -O check "$server_target"
printf '\nBaglanti hazir. Codex sohbetine baglandim yazabilirsiniz.\n'
