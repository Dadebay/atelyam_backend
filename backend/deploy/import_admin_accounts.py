#!/usr/bin/env python3
"""Add the four explicitly requested local admin accounts without replacing users."""
import json
import os
from pathlib import Path
import sys

sys.path.insert(0, os.getcwd())
os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'app.deploy_settings')
import django
django.setup()
from django.contrib.auth.models import User
from django.db import transaction
from django.utils.dateparse import parse_datetime

rows = json.loads(Path(sys.argv[1]).read_text())
assert {r['username'] for r in rows} == {'123', 'admin', 'atelya', 'atelyam_local_admin'}
assert len(rows) == 4
assert all(r['is_active'] and r['is_staff'] and r['is_superuser'] for r in rows)
assert all(r['password'].startswith('pbkdf2_sha256$') for r in rows)
results = []
with transaction.atomic():
    for row in rows:
        existing = User.objects.select_for_update().filter(username=row['username']).first()
        if existing is not None:
            results.append({'username': row['username'], 'action': 'preserved',
                            'password_matches_local': existing.password == row['password'],
                            'active_admin': existing.is_active and existing.is_staff,
                            'id': existing.pk})
            continue
        user = User.objects.create(
            username=row['username'], password=row['password'],
            first_name=row['first_name'], last_name=row['last_name'], email=row['email'],
            is_active=True, is_staff=True, is_superuser=True,
            date_joined=parse_datetime(row['date_joined']),
        )
        results.append({'username': user.username, 'action': 'created',
                        'password_matches_local': user.password == row['password'],
                        'active_admin': True, 'id': user.pk})
print(json.dumps(results, ensure_ascii=False, indent=2))
