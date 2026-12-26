"""Deployment checks: fresh DB backup, additive migration, existing record IDs preserved."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

sys.path.insert(0, os.getcwd())
import django
django.setup()
from django.conf import settings
from django.db import connection
from django.db.migrations.executor import MigrationExecutor

command, destination, *migration_names = sys.argv[1:]
migration_names = migration_names or ['0020_visit_event', '0021_visit_guests']
destination = Path(destination)
tables = ('auth_user', 'mobile_account', 'mobile_product', 'mobile_categoryuser', 'mobile_categorytitle', 'mobile_hashtags', 'mobile_visitevent')


def identifiers():
    with connection.cursor() as cursor:
        result = {}
        for table in tables:
            cursor.execute(f'SELECT id FROM {connection.ops.quote_name(table)} ORDER BY id')
            result[table] = [row[0] for row in cursor.fetchall()]
        return result


if command == 'backup':
    database = settings.DATABASES['default']
    environment = dict(os.environ, PGHOST=database.get('HOST') or 'localhost', PGPORT=str(database.get('PORT') or 5432),
                       PGDATABASE=database['NAME'], PGUSER=database['USER'], PGPASSWORD=database.get('PASSWORD', ''))
    archive = destination / 'before-visits.dump'
    subprocess.run(['pg_dump', '--format=custom', '--file', str(archive)], env=environment, check=True)
    subprocess.run(['pg_restore', '--file=/dev/null', str(archive)], check=True)
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    (destination / 'before-visits.dump.sha256').write_text(digest + '  before-visits.dump\n')
    before = identifiers()
    (destination / 'record-ids-before.json').write_text(json.dumps(before))
    print('Fresh database backup verified. Existing records:', {key: len(value) for key, value in before.items()})
elif command == 'migrate':
    executor = MigrationExecutor(connection)
    target = [('mobile', migration_names[-1])]
    allowed = {('mobile', name) for name in migration_names}
    plan = executor.migration_plan(target)
    if any(backwards or (migration.app_label, migration.name) not in allowed for migration, backwards in plan):
        raise SystemExit('Unexpected pending migration; deployment stopped without applying it.')
    executor.migrate(target)
    before = json.loads((destination / 'record-ids-before.json').read_text())
    after = identifiers()
    for table in tables:
        if not set(before[table]).issubset(after[table]):
            raise SystemExit('Record preservation check failed: ' + table)
    result = 'PASS: all previous user, account, product, business and category IDs remain. Applied only: ' + ', '.join(migration_names) + '.\n'
    (destination / 'preservation-result.txt').write_text(result)
    print(result.strip())
else:
    raise SystemExit('Unknown operation')
