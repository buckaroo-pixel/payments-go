#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ ${SITE_ORIGIN:-} =~ ^https://[a-zA-Z0-9.-]+$ ]] || { echo "Expected HTTPS origin without a trailing slash"; exit 1; }
case "${COURSE_PAYMENT_PROVIDER:-}" in
  dev|"") ;;
  *) exit 1 ;;
esac
export PUBLIC_BASE_URL="$SITE_ORIGIN"
sf=(docker compose -p sf-private --env-file .env.example --env-file "$HOME/.config/sf-private/demo.env"
  -f infra/docker-compose.yml -f infra/compose.private.yml -f infra/compose.domain.yml)
case "$1" in
  prepare)
    bash infra/private.sh pay
    "${sf[@]}" pull gateway
    "${sf[@]}" up -d --wait --wait-timeout 180 web
    bash infra/private.sh check
    curl -fsS --max-time 30 -H "Host: ${SITE_ORIGIN#https://}" http://127.0.0.1:3310/ | grep -i StackForge >/dev/null
    ;;
  switch)
    old=$(cd .. && docker compose ps -q api)
    if [[ -n "$old" ]] && docker port "$old" 8080/tcp | grep -Fxq '127.0.0.1:8090'; then
      rollback() {
        "${sf[@]}" stop gateway || true
        docker start "$old"
      }
      trap rollback ERR
      docker stop "$old"
    fi
    "${sf[@]}" up --no-deps -d --force-recreate gateway
    curl -fsS --retry 6 --retry-all-errors --max-time 15 -H "Host: ${SITE_ORIGIN#https://}" "http://127.0.0.1:${GATEWAY_PORT:-8090}/" | grep -i StackForge >/dev/null
    bash "$PWD/infra/domain.sh" verify
    trap - ERR
    ;;
  verify)
    curl -fsS --max-time 30 "$SITE_ORIGIN/" | grep -i StackForge >/dev/null
    curl -fsS --max-time 15 "$SITE_ORIGIN/api/health" | grep -q '"ok"'
    if [[ ${COURSE_PAYMENT_PROVIDER:-} == dev ]]; then
      curl -fsS --max-time 15 "$SITE_ORIGIN/api/captcha" -o /dev/null
    fi
    ;;
  *) exit 2 ;;
esac
