#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
envfile="$HOME/.config/sf-private/demo.env"
case "$1" in
  init)
    umask 077
    mkdir -p "$(dirname "$envfile")"
    if [[ ! -e "$envfile" ]]; then
      tmp=$(mktemp "$envfile.XXXXXX")
      trap 'rm -f "$tmp"' EXIT
      db=$(openssl rand -hex 32)
      cache=$(openssl rand -hex 32)
      {
        echo "POSTGRES_PASSWORD=$db"
        echo "DATABASE_URL=postgres://stackforge:$db@postgres:5432/stackforge?sslmode=disable"
        echo "REDIS_PASSWORD=$cache"
        echo "REDIS_URL=redis://:$cache@redis:6379/0"
        echo "JWT_SIGNING_SECRET=$(openssl rand -hex 32)"
        echo "NEXTAUTH_SECRET=$(openssl rand -hex 32)"
      } > "$tmp"
      mv "$tmp" "$envfile"
    fi
    ;;
  pay)
    docker compose -p sf-private-pay --env-file /dev/null -f payments/compose.yaml up -d --build --wait api publisher worker provider mailpit
    ;;
  web|core-api|start)
    sf=(docker compose -p sf-private --env-file .env.example --env-file "$envfile" -f infra/docker-compose.yml -f infra/compose.private.yml)
    if [[ "$1" == start ]]; then
      "${sf[@]}" up -d --wait --wait-timeout 180 web
    else
      "${sf[@]}" build "$1"
    fi
    ;;
  check)
    curl -fsS --retry 8 --retry-connrefused http://127.0.0.1:3310/api/health | grep -q '"ok"'
    curl -fsS -o /dev/null http://127.0.0.1:3310/login
    curl -fsS -o /dev/null http://127.0.0.1:18310/api/captcha
    docker compose -p sf-private --env-file .env.example --env-file "$envfile" -f infra/docker-compose.yml -f infra/compose.private.yml exec -T web node -e '
      fetch("http://api:8080/api/captcha").then(r => {if (!r.ok) process.exit(1)})'
    ;;
  *) exit 2 ;;
esac
