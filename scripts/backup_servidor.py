#!/usr/bin/env python3
"""Cópia local consistente do Gestor; não acessa os dados do Odoo."""
import datetime
import fcntl
import os
from pathlib import Path
import sqlite3
import tarfile
import tempfile

os.umask(0o077)
root = Path('/opt/gestor-estudo')
dest = Path('/var/backups/gestor-estudo')
db = Path('/var/lib/docker/volumes/gestor_estudo_dados/_data/gestor.db')
dest.mkdir(mode=0o700, parents=True, exist_ok=True)
os.chmod(dest, 0o700)
with (dest / '.lock').open('a') as lock:
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    with tempfile.TemporaryDirectory(prefix='.backup-', dir=dest) as temp:
        temp = Path(temp)
        snapshot = temp / 'gestor.db'
        with sqlite3.connect(f'file:{db}?mode=ro', uri=True, timeout=30) as source:
            with sqlite3.connect(snapshot) as target:
                source.backup(target)
                if target.execute('PRAGMA integrity_check').fetchone()[0] != 'ok':
                    raise RuntimeError('Falha na verificação de integridade do banco')
        name = 'gestor-' + datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ') + '.tar.gz'
        archive = temp / name
        with tarfile.open(archive, 'w:gz') as output:
            output.add(snapshot, arcname='gestor.db')
            output.add(root / 'compose.yaml', arcname='compose.yaml')
            output.add(root / '.env', arcname='.env')
        os.chmod(archive, 0o600)
        with tarfile.open(archive, 'r:gz') as check:
            if set(check.getnames()) != {'gestor.db', 'compose.yaml', '.env'}:
                raise RuntimeError('Arquivo de backup incompleto')
            for item in check:
                stream = check.extractfile(item)
                while stream and stream.read(1024 * 1024):
                    pass
        os.replace(archive, dest / name)
        print('Backup local concluído:', dest / name)
