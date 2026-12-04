#!/usr/bin/env python3
"""Register an existing SMS-device key hash against the same existing admin."""
import json
import os
from pathlib import Path
import re
import sys

sys.path.insert(0, os.getcwd())
os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'app.deploy_settings')
import django
django.setup()
from django.db import connection, transaction

data = json.loads(Path(sys.argv[1]).read_text())
assert re.fullmatch(r'[a-f0-9]{64}', data['token_sha256'])
assert 0 < len(data['label']) <= 80
with transaction.atomic(), connection.cursor() as cursor:
    cursor.execute('SELECT id FROM auth_user WHERE username=%s AND is_active AND is_staff AND is_superuser', [data['actor_username']])
    administrator = cursor.fetchone()
    if administrator is None:
        raise SystemExit('The existing device administrator does not match an active production administrator.')
    cursor.execute("INSERT INTO atelyam_sms_device_tokens(label,actor_user_id,token_hash) VALUES(%s,%s,decode(%s,'hex')) ON CONFLICT(token_hash) DO NOTHING", [data['label'], administrator[0], data['token_sha256']])
    cursor.execute("SELECT id,actor_user_id,revoked_at FROM atelyam_sms_device_tokens WHERE token_hash=decode(%s,'hex')", [data['token_sha256']])
    row = cursor.fetchone()
    if row is None or row[1] != administrator[0] or row[2] is not None:
        raise ValueError('Existing device key is revoked or has a different administrator.')
print('Existing SMS phone paired with production; device record:', row[0])
