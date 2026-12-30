<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>Run coding agents on your own machines, driven by the tools your team already uses.</strong>
</p>

<p align="center">
  <b>English</b> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a>
</p>

<p align="center">
  <a href="https://tandemesh.com/">Website</a> ·
  <a href="https://tandemesh.com/download/">Download</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="Latest version"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="Work from several machines comes into one task list; approving from a phone sets an agent going." width="900">
</p>

The whole film, 45 seconds with sound:

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

---

Tandemesh is an **open-source, self-hosted orchestrator for coding agents**. It turns issues from
GitHub, GitLab, Gitea, Jira and Linear into work for Claude Code, Codex, Gemini CLI and other agents
running on your own machines. They work in separate Git worktrees and ask for your approval before the
commands you choose. Results come back as comments, and a group's finished work as a draft pull
request. Tandemesh never merges.

Your issue tracker stays the source of truth. Tandemesh keeps a local projection for scheduling
and records how work was executed: runs, events, approvals and artifacts. There is no
Tandemesh cloud: agents work in your repositories, on machines you control, and send code only where
the agent's own model provider and the services you connect need it.

## Runs on the computers you already have

Connect any macOS, Linux or Windows computer with one command, then send it work from the desktop app,
the web panel or your phone. Claude Code, Codex and other agents run there, with that computer's own
tools and sign-ins. See [Machines](docs/machines.md).

| | |
|---|---|
| **Your computers** | macOS, Linux and Windows, one or several |
| **Agents** | [25 built in](docs/machines.md), such as Claude Code, Codex and Gemini CLI, and any other that speaks ACP |
| **Work starts from** | an issue, a label, a comment, or by hand |
| **Follow it on** | desktop, web or phone |
| **Results** | a comment on the issue, and a draft pull request from a group |

## What you can do with it

### See all the work in one list

Issues from GitHub, Jira, Linear, GitLab and others, side by side: which agent has each one, on which
machine, and which ones need you.

<p align="center">
  <img src="docs/images/tasks.webp" alt="Task list with issues from Jira, GitHub, Linear and GitLab, each with its status, machine and agent." width="900">
</p>

### Review what an agent finished

Read what it did and open the changes. Mark it done, or say what to change and the same agent goes on
where it left off.

<p align="center">
  <img src="docs/images/review.webp" alt="A finished task waiting for review, with the agent's summary, the changed files and the task's properties." width="900">
</p>

### Work on any machine directly

Open a terminal or a chat on a connected machine, with the folder's files and Git changes beside it.

<p align="center">
  <img src="docs/images/direct.webp" alt="A terminal on a connected machine running tests, with the folder's files and a source file beside it." width="900">
</p>

### Approve from your phone

When an agent wants to run something sensitive it stops and asks. Answer from wherever you are.

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="The mobile app asking to approve or deny a command an agent wants to run." width="280">
</p>

## Why Tandemesh

- **Local-first.** Agents run on your laptop, workstation or build box, with your toolchain and
  your repositories. No hosted sandbox required.
- **Bring your own agent.** Any [ACP](https://agentclientprotocol.com)-compatible agent works,
  and 25 are built in, including Claude Code, Codex, Gemini CLI, Cursor Agent, Qwen Code,
  OpenCode, GitHub Copilot CLI and DeepSeek.
- **Humans stay in control.** Risky tool calls wait for approval, every run is recorded, and
  Tandemesh opens draft PRs. It never merges.
- **Fits your workflow.** Trigger runs from issues, comments and webhooks; let a group of agents
  plan, work and review together; follow progress from desktop, web or phone.
- **Or talk to an agent directly.** Open a chat or a terminal on any of your machines, from your desk
  or your phone.

## How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="Issues and comments from your team's tools reach the plane, which desktop, web and mobile connect to; it sends runs to agentd on each of your machines, which starts the coding agents." width="900">
  </picture>
</p>

The plane schedules and records; it never executes agent code. Each machine runs agentd, a small
daemon that owns the workspace, the agent process, Git and the filesystem.

## Features

- **Sources and write-back:** GitHub, GitLab, Gitea/Forgejo, Gitee, Jira, Linear, Notion, Outline,
  Slack, Outlook, Feishu, Feishu Docs and Plane; approval cards and reminders also go to Discord,
  Telegram, Microsoft Teams, DingTalk and WeCom. More platforms plug in as separate programs
  ([plugins](docs/plugins.md)). See [platforms](docs/integrations.md).
- **Agents:** built-in ACP backends, custom ACP commands, an ACP Registry browser and managed
  installers (binary, `npx`, `uvx`).
- **Direct:** chat with an agent or open a terminal on any connected machine, with the folder's files
  and Git changes beside it. Split terminals, name them, and keep several open in tabs or a list
  ([guide](docs/machines.md#direct-conversations)).
- **Groups:** agents that share a task: one plans, members work, another reviews and sends work
  back, and a person confirms where you ask for it.
- **Review:** finished work waits for you with its changes on top. Mark it done, or send it back and
  the agent continues; if there is an open pull request, the new changes are pushed to it.
- **Unattended runs:** skip work items by label or keyword before an agent starts, and try a run again
  later when its model fails.
- **Isolation:** one Git worktree per run, cleaned up automatically.
- **Approvals:** pause on sensitive tool calls and approve from any client.
- **AI tools:** an [MCP endpoint](docs/mcp.md) lets Claude Code, Codex and
  other assistants set up workspaces, agents and automations, and move tasks forward.
- **Remote access:** the plane can join your [Tailscale](https://tailscale.com) or Headscale network
  itself, and so can the mobile app; neither needs the Tailscale app ([guide](docs/plane.md)).
- **Clients:**
  - **Web** control panel.
  - **Desktop** app for Windows and macOS that runs everything locally, with tray and autostart.
  - **Mobile** app for Android, iOS and HarmonyOS to follow sessions, review diffs and approve on
    the go ([guide](docs/mobile.md)).
- **Storage:** SQLite, in one file; PostgreSQL if you prefer (see [`.env.example`](.env.example)).

## Quick start

You need Go 1.27.4+, Node 20+ with pnpm, and at least one agent CLI with an ACP adapter (for example
Claude Code with `claude-agent-acp`).

```bash
git clone https://github.com/OpenSlash/tandemesh.git
cd tandemesh

# 1. control plane on :8080
go run ./cmd/tandemesh-plane

# 2. second terminal: register this machine as an execution host
go run ./cmd/tandemesh-agentd -name dev-1 -runner acp -workdir ~/tandemesh-work

# 3. third terminal: web UI
cd web && pnpm install && pnpm dev
```

Open <http://127.0.0.1:5173>, create a task and assign it to an agent.

Prefer a single app? The [desktop client](apps/desktop/README.md) starts the plane and
the daemon for you. Download it from [Releases](https://github.com/OpenSlash/tandemesh/releases/latest):
`Tandemesh.dmg` for macOS (Apple silicon and Intel) or `Tandemesh-Setup-amd64.exe` for Windows.
The macOS app is signed and notarized by Apple. The Windows installer is not code-signed yet, so
SmartScreen may warn on first launch: choose **More info** → **Run anyway**.

After that the app updates itself.

## AI tools (MCP)

The plane serves the [Model Context Protocol](https://modelcontextprotocol.io) at `/api/v1/mcp`,
so Claude Code, Codex or another assistant can set Tandemesh up and move work forward for you,
with exactly your permissions. See [AI tools (MCP)](docs/mcp.md) for the setup.

## Documentation

User guides live in [`docs/`](docs/README.md): [getting started](docs/getting-started.md),
[where the plane runs](docs/plane.md), [platforms](docs/integrations.md), [machines](docs/machines.md),
[mobile app](docs/mobile.md), [plugins](docs/plugins.md), [AI tools](docs/mcp.md) and
[best practices](docs/best-practices.md).

## Configuration

Common settings (see [`.env.example`](.env.example) for all of them):

| Variable | Default | Purpose |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | HTTP listen address |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | SQLite file |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token` (loopback only) | token machines use to register |
| `TANDEMESH_MASTER_KEY` | empty (loopback only) | encrypts stored credentials |
| `TANDEMESH_LOCAL_TOKEN` | empty | require a bearer token for browser and API traffic |
| `TANDEMESH_WORKSPACE` | `on` | a Git worktree per run; with `off`, tasks with a repository fail |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | repository cache and run workspaces |

> **Security:** run the plane on loopback or a trusted private network such as Tailscale, never
> directly on the internet. Listening beyond loopback requires `TANDEMESH_JOIN_TOKEN` and
> `TANDEMESH_MASTER_KEY`; each machine then gets its own token at registration.
> See [Security](docs/security.md).

## Status

Tandemesh 0.1 is for one person running agents on one or more of their machines. Team deployment
is not ready yet, and the API may change before 1.0. See the [roadmap](ROADMAP.md).

By design, Tandemesh does **not** include accounts or seat management, a model gateway or billing,
or auto-merge.

## The name

**Tandemesh = tandem + mesh**, two words sharing the *m* in the middle.

- **Tandem**: linked one after another, and working together. People and agents are joined on the
  same job: one plans, others do the work, another reviews, a person decides.
- **Mesh**: a net of connected nodes, with the work spread across it instead of kept in one place. Your
  laptop, workstation and build box are its nodes; agents run on each of them, next to your code.

Together: a **collaborative network**, a mesh of machines and agents that works as one team. The mesh
connects them; the tandem gets them working together.

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for setup, checks, the pull
request workflow and commit conventions, and [AGENTS.md](AGENTS.md) for repository boundaries.
Use the [issue forms](https://github.com/OpenSlash/tandemesh/issues/new/choose) for bugs and
feature requests. By participating, you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md).

## License

Tandemesh is licensed under [Apache-2.0](LICENSE). You may use, modify and distribute it,
including commercially and in self-hosted deployments, as long as you keep the license and
[NOTICE](NOTICE).
