# Getting started

## The parts

- The **plane** keeps the tasks, agents, automations and run history, and decides which machine
  runs what. It does not run agents itself.
- **agentd** runs on every machine that executes work. It starts the agent CLIs, prepares Git
  worktrees and reports back to the plane.
- The **desktop app** bundles both: on first launch it can run a plane on your computer and joins
  the computer as a machine.

## Install the desktop app

Download it from [Releases](https://github.com/OpenSlash/tandemesh/releases):
`Tandemesh.dmg` for macOS (Apple silicon and Intel) or `Tandemesh-Setup-amd64.exe` for Windows.
The builds are not notarized or code-signed yet, so the first launch needs one extra step:

- **macOS:** System Settings → Privacy & Security → **Open Anyway**, or
  `xattr -dr com.apple.quarantine /Applications/Tandemesh.app`.
- **Windows:** SmartScreen → **More info** → **Run anyway**.

After that the app updates itself.

## Choose where the plane runs

The first launch asks **Where should the plane run?**

- **On this computer:** for personal use; works offline. Other machines can join over your LAN
  or Tailscale.
- **Remote plane:** a plane on a LAN server or in the cloud, for machines on other networks and
  for teams. Enter its address and credential.

You can change this later; see [Where the plane runs](plane.md).

## Make sure an agent can run

Open **Machines** and select your computer. **Runtime support** lists the agent CLIs found on it:

- **Ready:** runs can use it.
- **ACP adapter missing:** the CLI is installed but the adapter Tandemesh talks to is not. Install
  it from the **Agents** tab with one click.
- **Cannot start:** the CLI is there but exits at once; the reason is shown (for example a Node.js
  version that is too old).

Most agents also need you to sign in once in their own CLI (for example run `claude` and log in).

## Run a first task

1. **Agents → New agent:** pick a runtime that is ready, give it a name and optional
   instructions.
2. **Tasks:** create a task, or connect a tracker under **Integrations** to see its issues.
3. Assign the task to your agent. The run appears on the task with its live output, and asks
   you before sensitive tool calls when approvals are on.

## Connect GitHub

**Integrations → GitHub → Connect** offers three ways.

- **GitHub App** (recommended): Tandemesh connects through a GitHub App you own. The first
  time, click **Create on GitHub**: GitHub opens with the app filled in, you confirm it, then
  choose your account or an organization and the repositories to install it on. The
  app's keys are stored encrypted on your plane. Back in Tandemesh, pick which of the
  installed repositories sync into the current workspace; nothing is bound until you do, and
  the rest can be picked from other workspaces later. **Install on GitHub** adds more
  organizations or repositories. A plane that GitHub cannot reach (one on your computer)
  syncs on a schedule instead of receiving webhooks.
- **OAuth** links your own GitHub account rather than syncing repositories: Tandemesh then
  comments as you and knows which issues are assigned to you. Once the GitHub App exists it
  signs you in too; without it, the dialog walks you through registering an OAuth app.
- **Access token** works everywhere, including GitHub Enterprise Server (set the API address
  under the advanced section): create a fine-grained token with Issues and Pull requests read
  and write and Contents read (a classic token needs the `repo` scope) and paste it.

However you connect, Tandemesh then asks which repositories sync into the current workspace
and syncs them right away. **Later** skips this; pick them any time from the connection's
**Bindings** in the GitHub details.

A repository syncs through one connection per workspace. Binding it through another
connection, such as installing the GitHub App where a token already syncs it, moves it to the
new connection and keeps its settings.

Server deployments can configure the GitHub App with `TANDEMESH_GITHUB_APP_ID`,
`TANDEMESH_GITHUB_APP_SLUG`, `TANDEMESH_GITHUB_APP_PRIVATE_KEY` and
`TANDEMESH_GITHUB_APP_WEBHOOK_SECRET` instead.

Other platforms that sign in with OAuth (GitLab, Jira, Linear, Slack, Notion, Outlook) ask
for their OAuth app the same way, in their connect dialog. Task platforms (GitLab, Jira,
Linear, Plane) then ask for the projects or teams to sync, as GitHub does, whether you
authorized or pasted a token. Connecting with your own token or OAuth also links that
account as yours, so your comments and assignments appear under your name; with the GitHub
App, link your account separately in the GitHub details.

Gitee connects with a private token (Settings → Private tokens, with the user_info, projects,
issues, notes, groups and hook scopes). Its webhooks are signed the same way.

Gitea and Forgejo (including Codeberg) connect with an access token: enter the server address
and create a token under **Settings → Applications** with read and write access to issues and
repositories. Tandemesh registers a signed webhook on each repository you bind, so new issues
and comments arrive at once when the server can reach your plane.

Slack posts approval cards and reminders to one channel: paste its link (channel name →
**Copy link**) or ID when connecting, or later under **Edit**, and type `/invite @Tandemesh`
in that channel. Without a channel, Slack is authorized but nothing is posted.

To approve or deny right on the card, Tandemesh holds a connection open to the chat
platform, so this works even when Tandemesh runs only on your computer:

- **Slack**: the app created from the connect dialog already has Socket Mode and
  Interactivity on. Under **Basic Information → App-Level Tokens**, generate a token with the
  `connections:write` scope and paste it (`xapp-…`) under **Edit**.
- **Feishu** (app bot): in the developer console, under **Events & Callbacks → Callback
  configuration**, choose to receive callbacks through a persistent connection and add
  `card.action.trigger`. Save it after connecting here, because Feishu checks that the
  connection is up.

The connection shows **Card buttons live** once that connection is up. Without it, the
buttons open a link to Tandemesh instead, which works only where your browser can reach it.
Whoever presses a button first decides; the card then shows the outcome.

Discord, Telegram, Microsoft Teams, DingTalk and WeCom receive approval cards and reminders
too; Tandemesh only posts to them. Connect Discord, Teams, DingTalk or WeCom with the webhook
URL of a channel or group robot, and Telegram with a bot token from @BotFather plus the chat
ID; each connect dialog says where to find them. For a DingTalk robot, choose the additional
signature (加签) security setting and paste its secret, or use the keyword `Tandemesh`.
Their buttons open the approval links, so they work only where your browser can reach
Tandemesh. Telegram does not accept buttons that link to your computer or a private address,
so for a plane on your computer the links are written into the message instead. Discord and
Telegram replace the card with the decision; the others leave it as posted.

In the desktop app these steps open in your default browser, where you are already signed in
to GitHub; when they finish, return to the app.

Next: [connect more machines](machines.md), or let an [AI assistant operate Tandemesh](mcp.md)
for you.
