#!/usr/bin/env bash
set -euo pipefail
umask 077
cd /opt/gestor-estudo
read -r -p 'Endereço Gmail ou Google Workspace remetente: ' email
email=${email//$'\r'/}
if [[ ! "$email" =~ ^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$ ]]; then
    echo 'Endereço inválido.' >&2; exit 1
fi
read -r -s -p 'Senha de app do Google (não será exibida): ' senha
echo
senha=${senha// /}
senha=${senha//$'\r'/}
if [[ ! "$senha" =~ ^[A-Za-z0-9]{16}$ ]]; then
    echo 'Informe a senha de app de 16 caracteres.' >&2; exit 1
fi
novo=$(mktemp /opt/gestor-estudo/.env.XXXXXXXX)
trap 'rm -f "$novo"' EXIT
grep -vE '^GESTOR_SMTP_(HOST|PORTA|USUARIO|SENHA|REMETENTE)=' .env > "$novo" || true
printf 'GESTOR_SMTP_HOST=smtp.gmail.com\nGESTOR_SMTP_PORTA=587\nGESTOR_SMTP_USUARIO=%s\nGESTOR_SMTP_SENHA=%s\nGESTOR_SMTP_REMETENTE=%s\n' "$email" "$senha" "$email" >> "$novo"
chmod 600 "$novo"
mv "$novo" .env
trap - EXIT
unset senha
docker compose config --quiet
docker compose up -d --no-deps app
echo 'Configuração aplicada somente ao Gestor.'
