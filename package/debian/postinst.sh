#!/bin/sh
set -e

if [ "$1" = "configure" ]; then
	# Add user and group
	if ! getent group frankenphp >/dev/null; then
		groupadd --system frankenphp
	fi
	if ! getent passwd frankenphp >/dev/null; then
		useradd --system \
			--gid frankenphp \
			--create-home \
			--home-dir /var/lib/frankenphp \
			--shell /usr/sbin/nologin \
			--comment "FrankenPHP web server" \
			frankenphp
	fi
	if getent group www-data >/dev/null; then
		usermod -aG www-data frankenphp
	fi

	# a purge can remove the home dir.
	if [ -z "$2" ] || [ ! -d /var/lib/frankenphp ]; then
		mkdir -p /var/lib/frankenphp
		chown frankenphp:frankenphp /var/lib/frankenphp
	fi

	if [ -z "$2" ]; then
		/usr/bin/frankenphp install-package-ca || echo 'warning: FrankenPHP local CA enrollment failed. While FrankenPHP is running, run `sudo frankenphp trust` once to install it.' >&2
	fi

	# Add log directory with correct permissions
	if [ ! -d /var/log/frankenphp ]; then
		mkdir -p /var/log/frankenphp
		chown -R frankenphp:frankenphp /var/log/frankenphp
	fi
fi

if [ "$1" = "configure" ] || [ "$1" = "abort-upgrade" ] || [ "$1" = "abort-deconfigure" ] || [ "$1" = "abort-remove" ]; then
	# This will only remove masks created by d-s-h on package removal.
	deb-systemd-helper unmask frankenphp.service >/dev/null || true

	# was-enabled defaults to true, so new installations run enable.
	if deb-systemd-helper --quiet was-enabled frankenphp.service; then
		# Enables the unit on first installation, creates new
		# symlinks on upgrades if the unit file has changed.
		deb-systemd-helper enable frankenphp.service >/dev/null || true
		if [ "$1" = configure ] && [ -z "$2" ]; then
			deb-systemd-invoke start frankenphp.service >/dev/null || true
		fi
	else
		# Update the statefile to add new symlinks (if any), which need to be
		# cleaned up on purge. Also remove old symlinks.
		deb-systemd-helper update-state frankenphp.service >/dev/null || true
	fi

	# Restart only if it was already started
	if [ -d /run/systemd/system ]; then
		systemctl --system daemon-reload >/dev/null || true
		if [ "$1" = configure ] && [ -n "$2" ]; then
			deb-systemd-invoke try-restart frankenphp.service >/dev/null || true
		fi
	fi
fi

if command -v setcap >/dev/null 2>&1; then
	setcap cap_net_bind_service=+ep /usr/bin/frankenphp || true
fi
