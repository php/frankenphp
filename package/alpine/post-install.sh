#!/bin/sh

if ! getent group frankenphp >/dev/null; then
	addgroup -S frankenphp
fi

if ! getent passwd frankenphp >/dev/null; then
	adduser -S -h /var/lib/frankenphp -s /sbin/nologin -G frankenphp -g "FrankenPHP web server" frankenphp
fi

mkdir -p /var/lib/frankenphp
chown frankenphp:frankenphp /var/lib/frankenphp
chmod 755 /var/lib/frankenphp

# allow binding to privileged ports
if command -v setcap >/dev/null 2>&1; then
	setcap cap_net_bind_service=+ep /usr/bin/frankenphp || true
fi

if [ -z "$2" ]; then
	/usr/bin/frankenphp install-package-ca || echo 'warning: FrankenPHP local CA enrollment failed. While FrankenPHP is running, run "sudo frankenphp trust" once to install it.' >&2
fi

if [ -z "$2" ] && command -v rc-update >/dev/null 2>&1; then
	rc-update add frankenphp default
	rc-service frankenphp start
fi

exit 0
