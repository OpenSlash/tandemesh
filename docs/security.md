# Security

What each part of Tandemesh holds, what talks to what, what it sends out, and where its limits
are. To report a vulnerability, see [SECURITY.md](../SECURITY.md).

## What runs where

- **The plane** holds execution records: runs, events, machines, agents, approvals, the audit
  log, and the credentials you connect, encrypted. It does not run agents. The one thing it
  does run is shell commands that you write yourself: automation prechecks
  (see [Commands on the plane](#commands-on-the-plane)).
  Its SQLite database also keeps transcripts, command output, terminal output and up to 1 MB of
  the diff of each run. These hold pieces of your code and are **not encrypted**, and they stay
  until you [choose how long to keep them](plane.md#how-much-the-plane-keeps). The content of received webhooks is dropped after seven days. Keep the plane on a computer you trust with your code, with
  disk encryption on.
- **agentd** runs on each machine. It holds your code, the worktrees and the agent processes.
  Agents run there as the user agentd runs as.
- **The desktop app** starts a plane and an agentd on your computer and shows the console.

## Network paths

| From | To | Authentication |
|---|---|---|
| Browser, desktop, CLI | plane | the local token (desktop, `TANDEMESH_LOCAL_TOKEN`) or the admin password (public profile) |
| Phone | plane | a per-device token from pairing, stored hashed |
| agentd | plane | the join token once, then the machine's own token, stored hashed |
| Your platforms | plane | webhooks, with the signature checked when a webhook secret is set |
| Plane | your platforms | the credentials you connected |

agentd only connects out, over a WebSocket or HTTP long polling. The plane never connects to a
machine, so machines need no open ports. Use an `https://` plane address and the traffic is
encrypted with TLS.

## Defaults and secrets

- A plane listening only on loopback (`127.0.0.1`) accepts the development join token and
  works without a master key. Credentials are then encrypted with a development key that is in the
  public source code, so set `TANDEMESH_MASTER_KEY` there too before you connect real accounts.
  The desktop app does this for you. To listen on any other address it needs a real
  `TANDEMESH_JOIN_TOKEN` and a `TANDEMESH_MASTER_KEY`, or it refuses to start.
- The public profile (`TANDEMESH_PROFILE=public`), for a plane on the internet, also requires
  `TANDEMESH_AUTH=basic`, `TANDEMESH_ADMIN_PASSWORD` and an `https://` `TANDEMESH_PUBLIC_URL`.
  See [Where the plane runs](plane.md#run-a-plane-on-a-server).
- The desktop app generates its own local token, join token and master key when first
  installed, and keeps them in its data directory. Its plane accepts connections from your local
  network so a phone can pair, and every request needs the local token. Set `TANDEMESH_LAN=0`
  to keep it on loopback.
- Sharing a workspace is experimental. A guest invited to one workspace gets a credential that only reads that workspace's tasks,
  comments, transcripts and code changes; every other route refuses it. If you let them use agents,
  it also starts runs and conversations, and reads and stops its own. They are isolated unless you turn that off in the
  invitation; without the sandbox an agent has all of your own access to the computer. These use an API key, never a ChatGPT
  or Claude subscription, and publish nothing. **Let guests join over the internet** (off by default) puts only
  these guest routes on a public address, with a limit on requests. The plane stores only its
  hash. The guest's desktop app keeps it in a file only their user can read (`shared.json` in its
  data directory), and does not hand it to the app's pages.
- Credentials are encrypted with AES-256-GCM using a key derived from the master key. The API
  never returns them. Without the master key they cannot be read again, so back it up together
  with the database.
- Agents, and commands on the plane, do not inherit any `TANDEMESH_` setting. Tokens and the
  master key stay out of their environment.

## What limits agents

- **Approvals.** An agent can be set to ask before sensitive tool calls. The question shows
  under **Needs you** with the command and its risk, to approve or deny there, on your phone and
  in chat, and the run waits up to 24 hours for your answer; after that it counts as a no. The
  wait does not use up the run's time, but the run keeps its place on the machine. Codex goes on
  meanwhile with what does not depend on your answer, and runs the command once you approve it. A
  tool on the agent's list is matched by its name or by a part of its command, so `push` covers
  `git push`. A part of a command is a reminder, not
  a wall: a script or an unusual spelling gets past it. List **Bash** to be asked about every
  command. Codex reads files and fetches pages in the shell, so with **Read** or **WebFetch** on
  the list it asks before every command too. A Codex run that cannot be made to ask fails with
  `E_APPROVALS` instead of going on without you; update the Codex adapter under **Machines**
  then. Isolated runs have no approvals.
- **No merges.** Tandemesh never merges a pull request. It opens one when you ask, from a
  session's git panel, or when a group finishes its work and the last step of its flow says so, as
  the default does. It always opens it as a draft. An agent can still run `git` and `gh` itself,
  within its tool permissions and approvals.
- **Untrusted content.** Tickets, documents and messages are passed to agents as quoted
  material to work on, not as instructions to Tandemesh. Documents from Notion, Outline and
  Feishu reach an agent fenced as outside material, with their source and link.
- **Document access.** A task run reads documents only through a token for its own
  workspace, which reaches the document tools and nothing else on the plane. Each document
  connection reads with its own credential; one bound to a workspace serves only that
  workspace.
- **Document writes.** Agents write only to connections you give a place to write, and only
  add documents or sections; nothing is replaced or removed. A run's write waits for your
  approval unless you turn that off for the connection.
- **Isolation (experimental, off by default).** A workspace can run its agents in a sandbox of the
  operating system, so that they change only their own copy of the work and reach only their model
  and the sites you allow. See [Isolating tasks](getting-started.md#isolating-tasks-experimental)
  for what it covers and what it does not.
- **Signed updates.** agentd upgrades and desktop updates are installed only if they carry the
  release key's signature, wherever they were downloaded from.

## Commands on the plane

Automation prechecks run as shell commands on the plane's host, as the user the plane runs as. They are not sandboxed. So:

- only a workspace owner or admin can add or change one;
- an assistant cannot, even acting for an owner, because it reads untrusted content and could
  be talked into it;
- they run without the plane's `TANDEMESH_` settings, but they can read anything that user can,
  including the plane's data directory. The desktop app keeps its master key there.

## Outbound connections

Tandemesh has no telemetry, analytics or crash reporting. It sends nothing to its authors. The
only connections to the project are downloads of its releases from GitHub, listed below. This
is every outbound connection it makes:

| Destination | From | When |
|---|---|---|
| Platforms you connect (GitHub, Jira, Linear, Slack and the rest) | plane | syncing, registering webhooks, write-back, notifications, OAuth sign-in and token refresh |
| Your repositories' git host | agentd, plane | clone, fetch and push for runs; pull request status and creation when you ask |
| `cdn.agentclientprotocol.com` (ACP Registry) | plane | when you browse agents to install, and to fetch an agent icon the first time it is shown |
| Agent downloads: registry URLs, npm, PyPI | agentd | when you install an agent, and when an agent started through `npx` or `uvx` first runs |
| `github.com/OpenSlash/tandemesh` releases | agentd | when you upgrade a machine (`TANDEMESH_AGENTD_RELEASE_URL` points elsewhere) |
| `github.com/OpenSlash/tandemesh` releases | desktop app | update check 10 seconds after launch and every 6 hours (`TANDEMESH_UPDATE_URL` points elsewhere) |
| Tailscale's control server (or your `TANDEMESH_TAILSCALE_CONTROL_URL`) and DERP relays, then your tailnet's devices | plane | only with `TANDEMESH_TAILSCALE=on`; no logs are sent to Tailscale |
| Your skill catalog and GitHub repositories | plane | only after you add a repository or set `TANDEMESH_SKILL_MARKET_URL`, when you open the skill market |

The install commands the console shows download from GitHub when you run them.

The agents themselves (Claude Code, Codex and others) talk to their model providers and may
send their own telemetry. Tandemesh does not control that; use each agent's own settings.

## Model accounts and subscriptions

Tandemesh is not affiliated with OpenAI or Anthropic. It has no model account of its own, resells
nothing and offers no sign-in to ChatGPT or Claude: each agent uses the account you set up with it on
its machine, and its provider bills you.

- **Isolated agents and guests' agents use an API key or a gateway only.** There agentd adds the
  login to model requests from outside the sandbox. It never does that with a ChatGPT or Claude
  subscription; such a run fails and says why. That also holds for a guest's agents you let work without
  the sandbox: agentd checks the account before it starts them.
- **Agents that are not isolated** sign in by themselves, with whatever you set up. Tandemesh
  checks whether they are signed in, but does not use that login itself or pass it on. An API key is the safe choice for Claude Code: Anthropic asks products built
  on its Agent SDK, as the adapter that connects Claude Code is, to use one. Whether your subscription
  covers this use is for its provider to say.
- **Do not share a personal subscription**, for example by running other people's tasks with it yourself.

You are responsible for keeping to your provider's terms. See Anthropic's
[rules for Claude Code](https://code.claude.com/docs/en/legal-and-compliance) and
[Agent SDK](https://code.claude.com/docs/en/agent-sdk/overview), and OpenAI's
[terms of use](https://openai.com/policies/row-terms-of-use/).

## Known limits

- Tandemesh is pre-1.0. The open-source plane has a single account and is not a hardened
  multi-tenant service.
- Unless a workspace isolates its tasks, agents are not sandboxed by Tandemesh. They can do whatever
  the user agentd runs as can do; approvals are the control. Run agentd as a dedicated user, or in a VM or container, if that is
  too much.
- Isolation is new and may have gaps. The assistant and terminals are never isolated, and
  Direct conversations only when you choose so. Do not count on it against people you do not trust.
- Agents from the ACP Registry, and the adapters that connect them, are third-party software.
  Review them before installing.
- An assistant reaches the plane's tools with the rights of the user who opened its session,
  apart from saving commands that run on the plane.
- The desktop update check cannot be turned off, only pointed at another address.
- The macOS app is signed with a Developer ID and notarized; the Windows installer is not
  code-signed yet. Updates are checked against the release key either way.
- The standalone macOS agentd cannot hear system sleep, so a sleeping machine counts as lost
  (see [Machines](machines.md#when-a-machine-stops-mid-run)).
