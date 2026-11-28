#!/bin/sh
set -e
# Hosts such as Railway mount the data volume as root, and Postgres won't run as root: take the volume, then run as arza.
if [ "$(id -u)" = "0" ]; then
    dir="${ARZA_DATA_DIR:-/data}"
    mkdir -p "$dir"
    if [ "$(stat -c %u "$dir")" != "$(id -u arza)" ]; then
        chown -R arza:arza "$dir"
    fi
    exec su-exec arza "$@"
fi
exec "$@"
