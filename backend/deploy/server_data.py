#!/usr/bin/env python3
"""Deployment-only checks. Reads the server's existing Django credentials."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

os.environ.setdefault('DJANGO_SETTINGS_MODULE', 'app.deploy_settings')
sys.path.insert(0, os.getcwd())
import django
django.setup()
from django.conf import settings
from django.db import connection, transaction


def quote(value):
    return connection.ops.quote_name(value)


def digest_table(table, columns, ceiling=None):
    fields = ','.join(quote(c) for c in columns)
    where = ' WHERE id <= %s' if ceiling is not None else ''
    order = 'id' if 'id' in columns else fields
    digest = hashlib.sha256()
    count = 0
    with connection.cursor() as cursor:
        cursor.execute(
            f'SELECT row_to_json(r)::text FROM (SELECT {fields} FROM {quote(table)}'
            f'{where} ORDER BY {order}) r', [ceiling] if ceiling is not None else [])
        while rows := cursor.fetchmany(2000):
            for (row,) in rows:
                digest.update(row.encode('utf-8'))
                digest.update(b'\n')
                count += 1
    return {'count': count, 'sha256': digest.hexdigest()}


def snapshot(path):
    result = {}
    with transaction.atomic():
        with connection.cursor() as cursor:
            cursor.execute('SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY')
            cursor.execute("SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE' ORDER BY table_name")
            tables = [row[0] for row in cursor.fetchall()]
            for table in tables:
                cursor.execute("SELECT column_name,data_type FROM information_schema.columns WHERE table_schema='public' AND table_name=%s ORDER BY ordinal_position", [table])
                info = cursor.fetchall()
                columns = [row[0] for row in info]
                ceiling = None
                if ('id', 'integer') in info or ('id', 'bigint') in info:
                    cursor.execute(f'SELECT COALESCE(MAX(id),0) FROM {quote(table)}')
                    ceiling = cursor.fetchone()[0]
                result[table] = {'columns': columns, 'ceiling': ceiling, **digest_table(table, columns, ceiling)}
    Path(path).write_text(json.dumps(result, indent=2))
    print('Preservation baseline:', {name: result[name]['count'] for name in ('auth_user', 'mobile_account', 'mobile_categoryuser', 'mobile_product')})


def verify(path):
    before = json.loads(Path(path).read_text())
    failures = []
    for table, expected in before.items():
        actual = digest_table(table, expected['columns'], expected['ceiling'])
        if actual != {key: expected[key] for key in ('count', 'sha256')}:
            failures.append(table)
    if failures:
        raise SystemExit('PRESERVATION CHECK FAILED: ' + ', '.join(failures))
    print(f'PASS: all original rows and original column values preserved across {len(before)} tables.')
    with connection.cursor() as cursor:
        cursor.execute('SELECT count(*) FROM mobile_product p JOIN mobile_categoryuser b ON b.id=p.business_id WHERE p.user_id<>b.user_id')
        if cursor.fetchone()[0]:
            raise SystemExit('Product/business ownership mismatch')
        cursor.execute("SELECT indexrelid::regclass::text FROM pg_index WHERE NOT indisvalid AND indexrelid::regclass::text LIKE 'atelyam_%'")
        if cursor.fetchall():
            raise SystemExit('An Atelyam index is invalid; do not continue.')
    print('PASS: product ownership and index validity.')


def sql_file(path):
    database = settings.DATABASES['default']
    environment = dict(os.environ, PGHOST=database.get('HOST') or 'localhost', PGPORT=str(database.get('PORT') or 5432),
                       PGDATABASE=database['NAME'], PGUSER=database['USER'], PGPASSWORD=database.get('PASSWORD', ''),
                       PGOPTIONS='-c lock_timeout=15000 -c statement_timeout=300000')
    subprocess.run(['psql', '-X', '-v', 'ON_ERROR_STOP=1', '-f', path], env=environment, check=True)


def go_env(path):
    database = settings.DATABASES['default']
    values = {'POSTGRES_HOST': database.get('HOST') or 'localhost', 'POSTGRES_PORT': str(database.get('PORT') or 5432),
              'POSTGRES_DB': database['NAME'], 'POSTGRES_USER': database['USER'], 'POSTGRES_PASSWORD': database.get('PASSWORD', ''),
              'LISTEN_ADDR': '127.0.0.1:8080', 'ADMIN_COOKIE_SECURE': '1', 'MEDIA_DIR': str(settings.MEDIA_ROOT),
              'FCM_CREDENTIAL_FILE': str(settings.PUSH_NOTIFICATIONS_SETTINGS['FCM_CREDENTIAL_FILE'])}
    def escaped(value):
        value = str(value)
        if '\n' in value or '\r' in value or '\x00' in value:
            raise ValueError('Unsupported environment value')
        return '"' + value.replace('\\', '\\\\').replace('"', '\\"') + '"'
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, 'w') as stream:
        stream.write('\n'.join(key + '=' + escaped(value) for key, value in values.items()) + '\n')
    print('API environment written privately; existing server credentials retained.')


def icons(manifest_path, backup_path):
    manifest = json.loads(Path(manifest_path).read_text())
    expected_names = {2: 'Modalar Öýi', 4: 'Gözellik Salony', 6: 'Gelinlikler', 7: 'Köwüşler', 8: 'Sumkalar',
                      9: 'Şaý - sepler', 10: 'Makyaž esbaplar', 12: 'Taýyn eşikler', 13: 'Matalar',
                      14: 'Tikinçilik harytlary', 15: 'Tikinçilik'}
    with transaction.atomic(), connection.cursor() as cursor:
        saved = []
        for key, image in manifest.items():
            category_id = int(key)
            cursor.execute('SELECT id,name,img FROM mobile_categorytitle WHERE id=%s FOR UPDATE', [category_id])
            row = cursor.fetchone()
            if row is None or row[1].strip() != expected_names[category_id]:
                raise ValueError(f'Category identity differs: {category_id}')
            image_path = Path(settings.MEDIA_ROOT) / image
            if not image_path.is_file() or not image.startswith('category/atelyam-'):
                raise ValueError(f'Missing category image: {category_id}')
            saved.append({'id': row[0], 'name': row[1], 'img': row[2]})
        Path(backup_path).write_text(json.dumps(saved, ensure_ascii=False, indent=2))
        for key, image in manifest.items():
            cursor.execute('UPDATE mobile_categorytitle SET img=%s WHERE id=%s', [image, int(key)])
    print('Updated 11 category image paths. Names, order, visibility and old image files retained.')


if __name__ == '__main__':
    command, *arguments = sys.argv[1:]
    {'snapshot': snapshot, 'verify': verify, 'sql': sql_file, 'go-env': go_env, 'icons': icons}[command](*arguments)
