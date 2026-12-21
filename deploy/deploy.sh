#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$HOME/gestor"
test -s .env
release=$(mktemp -d "$PWD/release.XXXXXXXX")
tar -xf - -C "$release"
cd "$release"
run_compose() {
  docker compose --env-file "$HOME/gestor/.env" -p gestor "$@"
}
run_compose config --quiet
run_compose build --pull app
run_compose up -d --wait --wait-timeout 120
ln -sfn "$release" "$HOME/gestor/current"
