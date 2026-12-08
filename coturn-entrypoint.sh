#!/bin/sh
set -eu
umask 077
case "${PLEAT_TURN_TLS:-1}" in
    0) domain=${PLEAT_PUBLIC_IP:?} ;;
    1) domain=$(printf '%s' "${PLEAT_PUBLIC_DOMAIN:?}" | tr '[:upper:]' '[:lower:]') ;;
    *) echo "PLEAT_TURN_TLS must be 0 or 1" >&2; exit 1 ;;
esac
case "$domain" in *[!A-Za-z0-9.-]*|'') exit 1;; esac
case "${PLEAT_PUBLIC_IP:?}" in *[!0-9.]*) exit 1;; esac
case "${PLEAT_TURN_MAX_BPS:=20000000}" in *[!0-9]*|'') exit 1;; esac
dir=/tmp/turn-tls
mkdir -p "$dir"
conf=$dir/turnserver.conf
# 4.6.3 denies loopback by default and removed the legacy negative option.
# The template also explicitly denies the complete loopback address ranges.
sed '/^no-loopback-peers$/d' /etc/coturn/pleat.template > "$conf"
printf 'realm=%s\nexternal-ip=%s\nmax-bps=%s\n' "$domain" "$PLEAT_PUBLIC_IP" "$PLEAT_TURN_MAX_BPS" >> "$conf"
printf 'static-auth-secret=' >> "$conf"
tr -d '[:space:]' < /run/secrets/turn_secret >> "$conf"
printf '\n' >> "$conf"
if ! grep -q '^static-auth-secret=.' "$conf"; then
    echo "turn_secret is empty" >&2
    exit 1
fi

if [ "${PLEAT_TURN_TLS:-1}" = 0 ]; then
    sed -i '/^tls-listening-port=/d; /^cert=/d; /^pkey=/d' "$conf"
    echo no-tls >> "$conf"
    exec turnserver -c "$conf"
fi

sync_cert() {
    for cert in /caddy-data/caddy/certificates/*/"$domain/$domain.crt"; do
        key=${cert%.crt}.key
        [ -s "$cert" ] && [ -s "$key" ] || continue
        if ! cmp -s "$dir/server.crt" "$cert" || ! cmp -s "$dir/server.key" "$key"; then
            cp "$cert" "$dir/server.crt.new" && cp "$key" "$dir/server.key.new" || return 1
            mv "$dir/server.key.new" "$dir/server.key" && mv "$dir/server.crt.new" "$dir/server.crt" || return 1
        fi
        return 0
    done
    return 1
}
until sync_cert; do sleep 5; done
turnserver -c "$conf" &
turnpid=$!
(
    while sleep 21600; do
        before=$(sha256sum "$dir/server.crt" "$dir/server.key")
        if sync_cert && [ "$before" != "$(sha256sum "$dir/server.crt" "$dir/server.key")" ]; then
            kill -USR2 "$turnpid"
        fi
    done
) &
watcher=$!
trap 'kill "$turnpid" "$watcher" 2>/dev/null || true' TERM INT EXIT
wait "$turnpid"
