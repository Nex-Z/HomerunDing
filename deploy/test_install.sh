#!/bin/bash
# CI only. Run inside the extracted package, against the disposable job database.
set -euo pipefail
test "${GITHUB_ACTIONS:-}" = true
test "$PGHOST" = 127.0.0.1
umask 077
createdb homerunding
python tools/setup_db.py
# No vendor account or protocol secrets in CI. Exercise the signed-out installation.
printf '%s\n' '{"appId":"test","appkey":"test","md5Key":"test","APP_SECRET":"test","X_Application_Id":"test"}' > .local/android.json
mkdir -p releases/first
install -m 755 homerunding releases/first/homerunding
mv .local data
cp deploy/compose.yaml .
export LAN_IP=127.0.0.1 APP_UID="$(id -u)" APP_GID="$(id -g)" RELEASE=first
export COMPOSE_PROJECT_NAME="install-${GITHUB_RUN_ID}-${GITHUB_RUN_ATTEMPT}"
./homerunding -config data -init-https "$LAN_IP"
./homerunding -config data -verify-store
trap 'docker compose down' EXIT
docker compose up -d --wait --wait-timeout 90
test "$(curl --noproxy '*' --cacert data/cert.pem -sS -o /dev/null -w '%{http_code}' https://127.0.0.1:8788/)" = 401
docker compose exec -T app /app -config /data -check-panel "$LAN_IP"
docker compose exec -T app /app -config /data -check-https "$LAN_IP"
