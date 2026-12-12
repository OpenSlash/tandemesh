#!/bin/sh
# Restores the database from Cloud Storage, then runs the plane under
# Litestream, which replicates every change and syncs once more on shutdown.
set -eu
mkdir -p /data
litestream restore -if-replica-exists -if-db-not-exists "$TANDEMESH_DB_PATH"
exec litestream replicate -exec /app/start.sh
