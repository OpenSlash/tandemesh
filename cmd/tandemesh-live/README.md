# Live agent sessions

`tandemesh-live` is the first Tandemesh host for agent-bridge. It owns one
agent process and exposes a symmetric protocol WebSocket:

```text
agent (Codex app-server / Claude stream-json)
        |
  internal/live.Bridge
        |
   WS /ws  <->  desktop / mobile / third-party client
```

The bridge is deliberately independent of the Tandemesh plane so it can also
run on a workstation behind Tailscale while the phone connects directly.

## Run

```bash
go run ./cmd/tandemesh-live \
  -command codex \
  -cwd D:/project/my-repo \
  -thread 01a215f6-1203-7152-bbe1-4c5d3f5a78e5 \
  -resume \
  -listen 127.0.0.1:8787
```

For a new session omit `-thread`. Use `-command claude` for Claude Code.

### ACP agents (DSH, Gemini, ...)

ACP servers run over stdio and are selected with `-transport acp`:

```bash
# DSH ACP profile
tandemesh-live -transport acp -command dsh-acp-server -cwd /repo

# resume an ACP session
tandemesh-live -transport acp -command dsh-acp-server \
  -thread <acp-session-id> -cwd /repo
```

On Windows the DSH launcher is a `.cmd`, so use `cmd.exe` explicitly:

```powershell
tandemesh-live -transport acp `
  -command cmd.exe `
  -args "/c dsh --profile acp" `
  -cwd D:\project\my-repo
```

The ACP adapter maps `session/update` chunks to text frames and bridges
`session/request_permission` to the same permission UI.

### Any interactive CLI

`-transport pty` runs any terminal CLI under a pseudo-terminal:

```bash
tandemesh-live -transport pty -command gemini -cwd /repo
```


If the session is already owned by another Codex client, Codex's app-server
rules apply: the thread must live on the same app-server. Tandemesh should own
app-server sessions it wants to share.

## Web client

The Tandemesh web console has a **Live** page (`/live`). Point it at the host:

```text
ws://100.x.y.z:8787/ws
```

and the same optional token. It renders user/assistant text, streams Codex
deltas, and offers approve/deny buttons for permission requests.

## Wire protocol

Every frame is one `agent-bridge/protocol.Message`:

```json
{"type":"input","sid":"...","payload":{"data":"continue"}}
{"type":"permission-response","payload":{"request_id":"...","decision":"approved"}}
{"type":"control","payload":{"action":"interrupt"}}
```

Server frames include `keepalive`, `turn-start`, `text`, `turn-end`,
`permission-request`, and `session-lifecycle`. `text.payload.data` is the
agent's raw stream payload; chat clients can parse it with
`agent-bridge/runtime.NewDisplayParser()`.

New clients receive the recent frame history on connect. The bridge replays at
most 500 frames; durable history belongs to the Tandemesh session store.

## Security

Bind to `127.0.0.1` by default. For a phone over Tailscale:

```bash
tandemesh-live ... -listen 100.x.y.z:8787 -token "$TANDEMESH_LIVE_TOKEN"
```

Connect with `?token=` or `Authorization: Bearer`.

## Next

- Tandemesh plane registers live hosts and proxies the WS to mobile.
- Session ownership/lease so one backend thread has one writer.
- Runtime adapters for dsh/Gemini through ACP and generic PTY.
