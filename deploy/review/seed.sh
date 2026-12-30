#!/bin/sh
# Fills a fresh review plane with sample workspaces, agents and runs, and keeps
# two runs waiting for approval.
#   seed.sh prune    on start, before agentd: a start after the service slept
#                    finds the previous agentd and its runs gone; drop them
#   seed.sh          then: sample data on a fresh plane, and approvals
#   seed.sh top-up   later: approvals only, as they expire or get decided
set -eu
: "${PLANE_URL:?}" "${TANDEMESH_LOCAL_TOKEN:?}"

api() {
  method=$1 path=$2
  shift 2
  curl -fsS -X "$method" -H "Authorization: Bearer $TANDEMESH_LOCAL_TOKEN" \
    -H "Content-Type: application/json" "$PLANE_URL/api/v1$path" "$@"
}

agent_id() { api GET "/agents?workspace=all" | jq -r --arg n "$1" '.items[] | select(.name == $n) | .id' | head -n 1; }

run() { # workspace id, agent id, issue id, prompt
  api POST /runs -d "$(jq -n --arg ws "$1" --arg a "$2" --arg id "$3" --arg p "$4" \
    '{workspaceId: $ws, agentId: $a, work: {provider: "github", type: "issue", id: $id}, prompt: $p}')" >/dev/null
}

active() { api GET "/runs?workspace=all&status=$1" | jq -r '.items[].id'; }

top_up() {
  coder=$(agent_id "Code helper")
  waiting=$(api GET /approvals | jq '[.items[] | select(.status == "pending")] | length')
  while [ "$waiting" -lt 2 ]; do
    case $(( $(date +%s) % 2 )) in
      0) run ws_default "$coder" "acme/api#142" "Fix the flaky checkout test" ;;
      *) run ws_default "$coder" "acme/api#145" "Clean up unused feature flags" ;;
    esac
    waiting=$((waiting + 1))
    sleep 1
  done
}

case ${1:-} in
top-up)
  top_up
  exit
  ;;
prune)
  for status in queued leased preparing running waiting_approval; do
    active "$status" | while read -r id; do
      api POST "/runs/$id/cancel" -d '{}' >/dev/null || true
    done
  done
  # The plane marks a machine offline 45 seconds after its last heartbeat and
  # deletes only offline ones. After a real sleep that has long passed.
  for _ in $(seq 70); do
    [ "$(api GET /machines | jq '[.items[] | select(.status == "online")] | length')" = 0 ] && break
    sleep 1
  done
  api GET /machines | jq -r '.items[].id' | while read -r id; do
    api DELETE "/machines/$id" >/dev/null || echo "seed: machine $id stays" >&2
  done
  exit
  ;;
esac

# The agents only pretend to work, so none carries a real product's name. An
# older database still has such names.
api GET "/agents?workspace=all" | jq -c '.items[] | select(.backend == "claude" or .backend == "codex")' |
  while read -r agent; do
    api PUT "/agents/$(printf %s "$agent" | jq -r .id)" -d "$(printf %s "$agent" | jq -c '{
      name: ({"Claude Code": "Code helper", "Codex": "Upkeep helper"}[.name] // .name),
      backend: "demo", instructions, tools, workspaceIds}')" >/dev/null
  done

if [ -z "$(agent_id "Code helper")" ]; then
  api PATCH /workspaces/ws_default -d '{"name": "Acme API"}' >/dev/null
  mobile=$(api POST /workspaces -d '{"name": "Acme Mobile"}' | jq -r .id)

  api POST /agents -d '{"name": "Code helper", "backend": "demo", "workspaceIds": ["ws_default"],
    "instructions": "Fix bugs and open draft pull requests.", "tools": {"approval": {"ask": ["bash"]}}}' >/dev/null
  api POST /agents -d '{"name": "Upkeep helper", "backend": "demo", "workspaceIds": ["ws_default"],
    "instructions": "Keep dependencies and CI healthy."}' >/dev/null
  api POST /agents -d "$(jq -n --arg ws "$mobile" '{name: "Release helper", backend: "demo", workspaceIds: [$ws],
    instructions: "Prepare release notes and version bumps."}')" >/dev/null

  upkeep=$(agent_id "Upkeep helper")
  helper=$(agent_id "Release helper")
  run ws_default "$upkeep" "acme/api#128" "Update the Go toolchain to the latest patch release"
  run ws_default "$upkeep" "acme/api#131" "Add retries with backoff to webhook delivery"
  run "$mobile" "$helper" "acme/mobile#57" "Draft release notes for version 2.4"
  # Let the mock finish them, so they show as succeeded.
  for _ in $(seq 60); do
    [ -z "$(active queued)$(active leased)$(active running)" ] && break
    sleep 0.5
  done
  # Finished work is done on the tracker too; a few tasks wait for an agent.
  api GET "/tasks?workspace=all" | jq -r '.items[] | select(.succeededRuns > 0 and .activeRuns == 0) | .id' | while read -r id; do
    api PATCH "/tasks/$id" -d '{"status": "done"}' >/dev/null
  done
  for title in "Add rate limiting to the public API" "Write the v3 migration guide"; do
    api POST /tasks -d "$(jq -n --arg t "$title" '{workspaceId: "ws_default", title: $t}')" >/dev/null
  done
fi

top_up
echo "seed: done"
