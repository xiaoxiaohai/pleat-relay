#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
if [ ! -f .env ]; then
    cp .env.example .env
    echo "Fill in PLEAT_PUBLIC_IP and optionally PLEAT_PUBLIC_DOMAIN in .env, then run init.sh again."
    exit 0
fi
case "${1:-}" in
    --ip) ip_mode=1 ;;
    '') # Let Compose resolve .env quoting, interpolation and shell overrides.
        environment=$(docker compose -f docker-compose.ip.yml config --environment)
        ip_mode=$(printf '%s\n' "$environment" | awk -F= '/^PLEAT_PUBLIC_DOMAIN=./ {domain=1} END {print domain ? 0 : 1}')
        unset environment ;;
    *) echo "usage: ./init.sh [--ip]" >&2; exit 1 ;;
esac
if [ "$ip_mode" = 1 ]; then
    docker compose -f docker-compose.ip.yml config --quiet
else
    docker compose config --quiet
fi
mkdir -p secrets
if [ ! -f secrets/turn_secret ]; then
    tmp=$(mktemp secrets/.turn.XXXXXX)
    trap 'rm -f "$tmp"' EXIT
    openssl rand -hex 32 > "$tmp"
    chgrp 1000 "$tmp"
    chmod 0440 "$tmp"
    ln "$tmp" secrets/turn_secret
fi
chgrp 1000 secrets/turn_secret
chmod 0440 secrets/turn_secret
[ "$ip_mode" = 0 ] || exit 0
# Named volumes on a fresh Linux Docker host are root-owned.
docker compose run --rm --no-deps --user 0:0 --entrypoint sh caddy -ec \
    'mkdir -p /data/caddy /config/caddy && chown 1000:1000 /data /config /data/caddy /config/caddy && chmod 0700 /data /config /data/caddy /config/caddy'
