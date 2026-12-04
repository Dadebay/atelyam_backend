#!/bin/bash
set -euo pipefail

server_target='ubuntu@216.250.11.255'
socket_path="$HOME/.ssh/atelyam-deploy.sock"

if ssh -S "$socket_path" -O check "$server_target" 2>/dev/null; then
  printf '\nSunucu baglantisi zaten acik.\n'
  exit 0
fi

ssh_options=(-M -S "$socket_path" -o ControlPersist=3600
  -o StrictHostKeyChecking=yes -o ConnectTimeout=15 -fN)
# A non-empty array also works with macOS Bash 3.2 and `set -u`.
# Bind a connected physical interface so this server does not use the VPN route.
for interface in en13 en0; do
  if /sbin/ifconfig "$interface" 2>/dev/null | /usr/bin/grep -q 'inet '; then
    ssh_options+=(-B "$interface")
    break
  fi
done

printf 'Sunucu SSH parolasini Terminale girin; parola kaydedilmez.\n'
ssh "${ssh_options[@]}" "$server_target"
ssh -S "$socket_path" -O check "$server_target"
printf '\nBaglanti hazir. Codex sohbetine baglandim yazabilirsiniz.\n'
