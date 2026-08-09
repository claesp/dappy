#!/bin/sh
set -eu

mkdir -p /var/lib/dappy
chown dappy:dappy /var/lib/dappy
chmod 0700 /var/lib/dappy

if [ -n "${DAPPY_TLS_SOURCE_DIR:-}" ]; then
	mkdir -p /run/dappy
	cp "$DAPPY_TLS_SOURCE_DIR/tls.key" /run/dappy/tls.key
	cp "$DAPPY_TLS_SOURCE_DIR/tls.crt" /run/dappy/tls.crt
	chown -R dappy:dappy /run/dappy
	chmod 0700 /run/dappy
	chmod 0600 /run/dappy/tls.key
	chmod 0644 /run/dappy/tls.crt
fi

exec su-exec dappy:dappy dappy
