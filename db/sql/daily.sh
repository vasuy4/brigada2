#!/bin/sh
set -u

while sleep 86400; do
    if psql -X -v ON_ERROR_STOP=1 -h club1 -f /lab/sync_reference.sql &&
       psql -X -v ON_ERROR_STOP=1 -h club2 -f /lab/sync_reference.sql &&
       psql -X -v ON_ERROR_STOP=1 -h office -f /lab/sync_daily.sql; then
        date -Iseconds
    else
        echo 'Daily synchronization failed' >&2
    fi
done
