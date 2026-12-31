#!/bin/sh
# Starts the plane and a mock agentd next to it, then tops up the demo data.
set -eu
export TANDEMESH_LISTEN=":${PORT:-8080}"
plane_url="http://127.0.0.1:${PORT:-8080}"

/app/tandemesh-plane &
plane=$!
trap 'kill "$plane" "${agentd:-}" 2>/dev/null' TERM INT

until curl -fs "$plane_url/healthz" >/dev/null; do sleep 0.2; done
export PLANE_URL="$plane_url"
/app/seed.sh prune || echo "seed: prune failed" >&2

rm -f /tmp/agentd.json # its machine was just deleted
# -idle 0: a run waiting for the reviewer's approval must not be handed back.
# -concurrency: two runs always wait for approval, and the reviewer's own must start.
/app/tandemesh-agentd -plane "$plane_url" -name "Build server" -labels os=linux \
  -agents demo -runner mock -terminal=false -idle 0 -concurrency 6 -state /tmp/agentd.json &
agentd=$!

/app/seed.sh || echo "seed: failed; the plane keeps running" >&2
# Approvals expire after 15 minutes; keep two waiting for whoever opens the app.
while sleep 60; do /app/seed.sh top-up || true; done &
wait "$plane"
