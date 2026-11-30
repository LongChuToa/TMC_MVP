#!/bin/sh
set -eu

if [ -n "${TMC_CONFIG_FILE:-}" ]; then
    set -a
    . "$TMC_CONFIG_FILE"
    set +a
fi

exec "$@"
