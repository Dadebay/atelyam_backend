#!/usr/bin/env python3
"""Package an explicit allow-list; no local database, credentials or user uploads."""
import hashlib
import json
from pathlib import Path
import shutil
import tarfile
from datetime import datetime, timezone

root = Path(__file__).resolve().parents[2]
release_id = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%SZ')
name = 'atelyam-release-' + release_id
target = root / '.local/output/deploy' / name
target.mkdir(parents=True)

def copy(source, destination):
    destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(source, destination)

for package in ('app', 'mobile', 'notifications'):
    for source in (root / 'backend' / package).rglob('*.py'):
        if source.name == 'settings.py' or source.name.startswith('test') or '__pycache__' in source.parts:
            continue
        copy(source, target / 'backend' / source.relative_to(root / 'backend'))
copy(root / 'backend/manage.py', target / 'backend/manage.py')
copy(root / '.local/output/deploy/build/bin/atelyam-api', target / 'bin/atelyam-api')
shutil.copytree(root / 'admin/dist', target / 'admin')
shutil.copytree(root / 'backend/db/migrations', target / 'sql')
manifest = root / 'backend/deploy/category-images.json'
copy(manifest, target / 'category-images.json')
for relative in json.loads(manifest.read_text()).values():
    copy(root / 'backend/media' / relative, target / 'media' / relative)
for source in (root / 'backend/deploy').iterdir():
    if source.is_file() and source.name != 'build_release.py':
        copy(source, target / source.name)
(target / 'RELEASE_ID').write_text(release_id + '\n')
for path in target.rglob('*'):
    if path.is_dir():
        path.chmod(0o755)
    elif path.suffix == '.sh' or path.name == 'atelyam-api':
        path.chmod(0o755)
    else:
        path.chmod(0o644)
hashes = []
for path in sorted(target.rglob('*')):
    if path.is_file():
        hashes.append(hashlib.sha256(path.read_bytes()).hexdigest() + '  ' + str(path.relative_to(target)))
(target / 'SHA256SUMS').write_text('\n'.join(hashes) + '\n')
archive = target.with_suffix('.tar.gz')
with tarfile.open(archive, 'w:gz') as tar:
    tar.add(target, arcname=name)
checksum = hashlib.sha256(archive.read_bytes()).hexdigest()
archive.with_suffix(archive.suffix + '.sha256').write_text(checksum + '  ' + archive.name + '\n')
print(json.dumps({'archive': str(archive), 'bytes': archive.stat().st_size, 'sha256': checksum}, indent=2))
