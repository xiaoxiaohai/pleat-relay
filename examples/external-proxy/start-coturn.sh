#!/bin/sh
set -eu
umask 077

# Resolve the current files on every TLS reload, including rotated Certbot symlinks.
for file in "${TURN_CERT_FILE:?}" "${TURN_KEY_FILE:?}"; do
    [ -r "$file" ] && [ -s "$file" ] || { echo "Unreadable TLS file: $file" >&2; exit 1; }
done
case "${PLEAT_PUBLIC_DOMAIN:?}" in *[!a-zA-Z0-9.-]*) exit 1;; esac
case "${PLEAT_PUBLIC_IP:?}" in *[!0-9.]*) exit 1;; esac
case "${PLEAT_TURN_MAX_BPS:?}" in *[!0-9]*) exit 1;; esac

dir=/tmp/turn-tls
mkdir -p "$dir"
ln -sf "$TURN_CERT_FILE" "$dir/server.crt"
ln -sf "$TURN_KEY_FILE" "$dir/server.key"
# Keep the shared key out of the process list and the generated config in tmpfs.
secret=$(cat /run/secrets/turn_secret)
case "$secret" in *[!0-9a-fA-F]*) exit 1;; esac
[ "${#secret}" -eq 64 ] || { echo "Invalid TURN secret" >&2; exit 1; }
{
    sed '/^no-loopback-peers$/d' /etc/coturn/pleat.template
    printf 'realm=%s\nexternal-ip=%s\nmax-bps=%s\nstatic-auth-secret=%s\n' \
        "$PLEAT_PUBLIC_DOMAIN" "$PLEAT_PUBLIC_IP" "$PLEAT_TURN_MAX_BPS" "$secret"
} > "$dir/turnserver.conf"
exec turnserver -c "$dir/turnserver.conf"
