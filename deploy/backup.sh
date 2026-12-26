#!/usr/bin/env bash
# Executar como root na VM Ubuntu com Docker Engine.
set -euo pipefail
umask 077
: "${RESTIC_REPOSITORY:?Defina o repositório externo}"
: "${RESTIC_PASSWORD_FILE:?Defina o arquivo da senha do backup}"
volume=$(docker volume inspect gestor_dados --format '{{.Mountpoint}}')
test -s "$volume/gestor.db"
snapshot=$(mktemp -d)
trap 'rm -f "$snapshot/gestor.db"; rmdir "$snapshot"' EXIT
sqlite3 -readonly "$volume/gestor.db" ".timeout 30000" ".backup '$snapshot/gestor.db'"
test "$(sqlite3 -readonly "$snapshot/gestor.db" 'PRAGMA integrity_check;')" = ok
test -z "$(sqlite3 -readonly "$snapshot/gestor.db" 'PRAGMA foreign_key_check;')"
restic backup --stdin --stdin-filename gestor.db < "$snapshot/gestor.db"
