# Machines

Every computer that runs agents is a machine with agentd on it. The desktop app is one already;
any other macOS, Linux or Windows computer can join without the app.

## Connect a machine

1. In Tandemesh open **Machines → Connect machine**, pick the machine's system and, if offered,
   the plane address that machine can reach.
2. Copy the command and run it on that machine as your normal user (not root or Administrator).
   It holds a one-time token that expires after 30 minutes. The command installs agentd as a
   service and waits until the machine is connected, showing any error (or a Tailscale sign-in
   link, below) on the way. Ctrl-C stops the wait, not agentd.

macOS and Linux:

```bash
curl -fsSL https://github.com/OpenSlash/tandemesh/releases/download/v<version>/install-agentd.sh |
  sh -s -- --plane http://<plane>:<port> --token mjt_... --version <version>
```

Windows (PowerShell):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -Command "& ([scriptblock]::Create((irm 'https://github.com/OpenSlash/tandemesh/releases/download/v<version>/install-agentd.ps1'))) -Plane 'http://<plane>:<port>' -Token 'mjt_...' -Version '<version>'"
```

The installer:

- downloads agentd from the GitHub release matching your plane and checks it against the
  release's checksums (on Linux with an Ed25519-capable `openssl`, also against the release
  signature);
- installs it as a service of your user, so the machine comes back after a reboot or logout:

| System | Service | Log |
|---|---|---|
| macOS | LaunchAgent `dev.tandemesh.agentd` | `~/Library/Logs/tandemesh-agentd.log` |
| Linux | systemd user unit `tandemesh-agentd` | `journalctl --user -u tandemesh-agentd` |
| Windows | logon task `Tandemesh agentd` | `%LOCALAPPDATA%\Tandemesh\agentd.log` |

On Linux it also enables lingering so agentd runs without a login; if that needs root it tells
you the command.

The token is used once. agentd keeps the machine token it gets in your user configuration
directory (`tandemesh/agentd.json`) and joins with that after every restart, as the same machine.

The machine is named after the host. If a machine of that name is still online — the desktop
app on the same computer runs its own agentd — the new one joins as `<host>-2`. If that machine
is offline, the new one takes its place, as after a reinstall that lost its token.

### Installer options

| Shell | PowerShell | Environment | Effect |
|---|---|---|---|
| `--plane URL` | `-Plane` | `TANDEMESH_PLANE_URL` | plane to join |
| `--token T` | `-Token` | `TANDEMESH_JOIN_TOKEN` | one-time join token |
| `--version X` | `-Version` | | agentd release; default the newest |
| `--release-url URL` | `-ReleaseUrl` | `TANDEMESH_RELEASE_URL` | download from a mirror |
| `--no-terminal` | `-NoTerminal` | `TANDEMESH_TERMINAL=off` | refuse remote terminals |
| `--tailscale` | `-Tailscale` | `TANDEMESH_TAILSCALE=on` | reach the plane through agentd's own Tailscale node |
| `--tailscale-authkey K` | `-TailscaleAuthKey` | `TANDEMESH_TAILSCALE_AUTHKEY` | join the tailnet without a browser; implies `--tailscale` |
| `--tailscale-control-url U` | `-TailscaleControlUrl` | `TANDEMESH_TAILSCALE_CONTROL_URL` | Headscale or another control server |

### Machines on another network

When the plane runs its [built-in Tailscale node](plane.md#reach-the-plane-over-tailscale-without-the-tailscale-app),
a machine can join over the tailnet without the Tailscale app, admin rights or a VPN. Pick the
plane's **Tailscale (built in)** address in **Connect machine**; the command then carries
`--tailscale`. agentd brings up its own node and waits until it is on the tailnet:

- with `--tailscale-authkey` it joins at once. Create a one-off key in your tailnet's admin
  console; the installer keeps it in the service definition, readable only by you.
- without one the connect command stops and shows a sign-in link; open it, approve the device, and
  the command finishes once the machine is connected.

The node keeps its identity in `tailscale-agentd/` next to `agentd.json`, so after a restart it is the
same device and the same machine. agentd reaches the plane through a forwarder on a loopback
port, which agents and live sessions on the machine use too. The plane address must be the
`http://` tailnet address.

### Machines that cannot reach GitHub

Serve the release files from a mirror with the same layout,
`<mirror>/v<version>/install-agentd.sh`, `.../tandemesh-agentd-<os>-<arch>`,
`.../agentd-checksums.txt` and `.../agentd-checksums.txt.sig`, and start the plane with
`TANDEMESH_AGENTD_RELEASE_URL=<mirror>`. Connect commands and upgrades then use the mirror.
agentd only installs upgrades whose checksums carry the release signature, so a mirror cannot
change what it installs.

## Agents on a machine

Open **Machines**, select a machine: **Runtime support** lists every agent Tandemesh knows and
its state there.

| State | Meaning |
|---|---|
| Ready | runs can use it |
| ACP adapter missing | the CLI is installed, the adapter Tandemesh talks to is not |
| Cannot start | the agent exits at once, or the CLI its adapter needs is not installed; the reason is shown |
| Not installed | neither is there |

agentd starts each ready agent once to check it really works, so a broken install (for example
a Node.js older than the agent needs) shows up here instead of failing runs.

To install, open the **Agents** tab and choose the machine:

- **Install** fetches the agent or its adapter from the ACP Registry onto that machine.
- **Install in terminal** opens that machine's terminal with the agent CLI's install command
  typed in; press Enter to run it, then sign in if the CLI asks. **Check now** picks up the
  result.

Amp and Pi need both: the adapter from the registry and their own CLI.

Agents installed by hand are found too, as long as they are on the PATH of your login shell.

These are the agents Tandemesh knows. Every day, and when the code that talks to them changes, CI
installs the newest version of each on Linux and starts it over ACP:

| Checked | Agents |
|---|---|
| a whole run: a prompt, a command it runs, its answer | Claude Code, Codex, DSH (DeepSeek), Gemini CLI, Qwen Code, OpenCode, Goose, GitHub Copilot CLI, Kimi Code, CodeBuddy Code, Kilo, Grok Build, Mistral Vibe, Pi, MiniMax Code |
| it starts and speaks ACP; a run needs its maker's login | Cursor, Qoder, Cline, Auggie, Factory Droid, Kiro, Devin, Google Antigravity, Junie, Amp |

The runs use a scripted model, so they say that the agent and Tandemesh understand each other, not
how well a model works. Codex and Claude Code are also checked natively, without ACP, on Linux,
macOS and Windows.

### Choosing a model

An agent uses its program's own default model unless you choose another. Each machine asks its
agent programs which models they offer when agentd starts and when you check its agents.

- **For an agent**, set **Model** when you create or edit it. It applies to its tasks and sessions.
- **For the assistant**, set it in the assistant's settings.
- **For one session or assistant chat**, pick it in the message box, on the web or phone. It applies
  from the next message on, to that chat only.

Without a list, as from an older agentd, the agent form takes a model ID, and chats show no choice. A run whose
agent does not offer the chosen model fails with `E_AGENT_MODEL` and names those it does. The list
comes from the agent program: your provider or gateway may still refuse one of them, and the run then
shows its answer.

## Inspect Direct changes

With Git installed on the execution machine, request `GET /api/v1/conversations/{id}/changes`
or `GET /api/v1/terminal-sessions/{id}/changes`. The result describes the saved launch folder
(home by default), not a later `cd`. Only changes under that folder are listed. They may predate
this session or come from other people and tools. `repository: false` means it is not a Git checkout.

Pass `?file=` with a URL-encoded path from `files` to view a tracked file. The two status
columns show staged changes against HEAD (the empty tree before the first commit) and unstaged
changes against the index. A dot means unchanged. Renames appear as deletion and addition.
Untracked files (`??`) are listed by name only. A missing patch can also mean the file changed
since the list was loaded. Refresh to see the latest state. The preview stops at 300 paths or
40 KiB of Git status output and 48 KiB per patch section. `truncated` marks incomplete results.
These requests never stage or commit changes. The plane relays patches without saving them in job history.

## Preview a dev server

**Preview** (the globe) in a conversation, a terminal or a workspace chat shows a web page that a dev
server on that machine serves, for example Vite on `localhost:5173`. The server can keep listening
on localhost only: the page travels over the connection the machine already has to the plane, live
updates included.

Pick one of the ports that programs started in the session's folder listen on, or type a port or an
address such as `localhost:3000/docs`. The bar above the page changes the path, reloads, narrows the
page to a phone's width and opens it in your browser.

To have the agent change something you see, press **Pick an element to change** (the pointer), click the
element and write what should change. **Add to message** puts that in the conversation's message box, with
what helps the agent find the element: the page, its text, its place in the page and, where the
development server tells, its source file. Check it, then send it. Beside a terminal the button is **Put in
terminal**: the request lands at the cursor as one line, and you press Enter.

- The plane serves each preview on a port of its own, on the same addresses as the plane. A firewall
  between you and the plane must let that port through. An address behind a reverse proxy, Tailscale
  Funnel or a container that publishes one port cannot show previews.
- A desktop app connected to a plane elsewhere opens previews in the browser. Through its own
  Tailscale node it cannot open them yet.
- A link works once, and only from the control panel. The page does not get your sign-in to the
  plane, and the plane refuses requests the page makes. Guests cannot open previews.
- To pick elements, the plane adds a small script of its own to the pages of a preview, never to your
  files, and lets a page's security policy (CSP) sent as a header allow it. A policy written in the page
  itself can still block it. What you typed into the page is not passed on.
- An element's source file is known for Vue and Svelte, and for React where its development build tells;
  a page built for production has none. Elements inside a frame from another site cannot be picked.
- A preview closes 30 minutes after its last use. A machine whose agentd runs with
  `-terminal=false` refuses previews too.
- On Windows a port counts as the session's when the program's command line names the folder;
  others are under **Other ports on this machine**.

## Remote terminal

A machine's page has **Terminal → Open terminal**: a shell on that machine, for installing
CLIs, signing in or looking into problems without ssh. Agent sessions open their terminal on
the machine that ran them, in the session's folder.

To work on a machine by hand, use **Direct → Terminal**: pick a machine and a folder for a plain
shell. To run an agent CLI in a terminal, start a direct session **in Terminal** instead (see below).
Switching machines resets the folder.
The terminal keeps running when you leave, and Direct
lists it under its machine whichever workspace is selected, next to the conversations, with what its program is doing. Click it
to get back to it; the trash button closes it. Machine terminals are listed there too. A direct
conversation's **Terminal** button opens a shell beside it, in the conversation's folder; ✕ hides
the panel and leaves the shell running. **End** stops the shell, once you have control of it.
**Files** shows the conversation's folder on its machine, read only: open folders one level at a
time and choose a file to preview it beside the list: text up to 512 KB, images up to 8 MB.
Code is highlighted by its file extension. Markdown and SVG files open rendered, with images
the Markdown points at in the folder; **Source** shows them as text. Paths that lead
outside the folder, including through links, are refused, and `.git` is not listed. Drag a
panel's edge, or the line between the list and the preview, to resize it; this device remembers
the widths. In a narrow panel the preview takes the list's place, with an arrow back to it, and in
a narrow window the panel covers the conversation.
Changed files are marked, and both **Files** and **Changes** read the folder again when the agent
finishes a turn.

A terminal has **Files** too. It shows the folder the terminal was opened in and does not follow
`cd`; use its refresh button to read the folder again. A terminal opened without choosing a folder
has none.

Shells outlive agentd. A restart, an upgrade, agentd crashing or the desktop app relaunching
to install an update leaves them running, with the programs in them; when agentd is back, the
terminal carries on and shows what was printed meanwhile. With an updated plane and
agentd, output is also retried after a plane outage using a stored receipt, so a lost
acknowledgment does not repeat the chunk. Input is not automatically resent; check the
shell before repeating a command. Each shell keeps its last 1 MiB of
output for that (16 MiB for all of a machine's shells); after a longer gap the terminal says
some output is missing. Quitting the desktop app leaves them running too; if programs run in
them, it asks first. **Settings → General → Terminals when quitting** answers that for good. Logging
out, and **Quit** in the Dock menu, do not ask.
`tandemesh-agentd stop-terminals` ends every shell, and so does a reboot. A shell keeps the environment it
started with: after an upgrade, reopen a terminal to pick up a new `PATH`.

After a reconnect, missed output appears in order before new output. Other
viewers keep receiving live output while your device catches up.

Only one connected terminal can send input or change the shell's screen size at a
time. Additional viewers see output without resizing the running program. Taking
control makes the previous controller read-only. Disconnecting releases control
without automatically promoting another viewer. If you use the HTTP input or
resize endpoint, disconnect all socket viewers first; otherwise it returns 409.

Archiving a conversation closes its terminal if the shell sits at its prompt. One still running
a program (a dev server, a build) stays open: it moves to the terminal list, marked as from an
archived conversation, until you close it.

Ended terminals stay under **Recently ended** with everything they printed; **Reopen** starts a
new shell in the same terminal and folder, below the earlier output.

If Codex or Claude Code was running in it when it ended, as after a reboot, the button says
**Resume Codex** or **Resume Claude Code**. The shell opens in the folder the agent worked in and
runs its own resume command for that conversation. Where it cannot tell which conversation was
open, such as for Codex on Windows, the agent shows its list to pick from. Options you started
the agent with, such as skipping approvals, are not used again. Other programs are not started again. This needs an
updated agentd, and does not see an agent run over ssh or inside tmux.

The machine's owner decides: agentd started with `-terminal=false` (installer: `--no-terminal`)
takes no terminals, and the plane refuses them.

### When a program in the terminal needs you

Programs that report their status to the terminal through the OSC 7501 protocol show it in
the terminal's header: working, with progress when they give one;
waiting for your approval, an answer or a sign-in; done; or failed, with their own one-line
message. A program waiting on you also appears under **Needs you** and is sent as a
notification, so you can leave the terminal and still hear about it. Answer it in the terminal
itself; Tandemesh cannot answer for the program.

The wait clears when the program moves on, exits or the shell shows its prompt again. Done and
failed stay until you open the terminal.

Nothing shows for programs that do not report their status, or when the program runs inside
tmux, which drops these reports.

## Direct conversations

**Direct** chats with an agent on the machine you pick: that machine's agentd starts the agent
in the folder you choose and relays the conversation through the plane, so the machine only
needs to reach the plane. Closing the conversation stops the agent there. Machines running an
agentd older than this feature are told to upgrade first.

**Start a Direct chat in a new Git worktree**

Select the machine and a trusted Git folder, then enable **New Git worktree** before
starting a new chat. By default Direct uses the selected folder as-is. To use an
existing checkout, pick it as the folder and leave this option off.

The machine needs an updated agentd, Git, a committed HEAD and permission to write
next to the repository. It creates a sibling `tandemesh-direct-*` folder and a
`tandemesh/direct-*` branch at that commit. If you selected a committed subfolder,
the agent starts in its counterpart. Staged, unstaged and untracked edits stay in
the original folder. This separates working files, **not** permissions: the Git
repository is shared. When several chats request new worktrees from the same
repository, the machine creates them one at a time. The chats can still run in
parallel. No merging, pushing or automatic cleanup takes place.

Reopen the chat to use its saved folder. Importing a history session cannot create
a new checkout. Closing the chat leaves both branch and worktree intact. After a
timeout or failed start, check `git worktree list` on the machine before retrying:
the checkout may already exist. Manage retained worktrees and branches with Git.

**Isolate a Direct chat (experimental)**

Enable **Isolate the agent** to run the chat's agent in the same sandbox as
[isolated tasks](getting-started.md#isolating-tasks-experimental), with the same requirements and
limits: Codex or Claude Code only, no approvals, no MCP tools, and only the sites the workspace allows. This is a
choice per chat, made when you start it; the workspace's own setting covers tasks only.

- In a Git folder the chat gets a new worktree, as above. The agent works in a copy of it, and the
  worktree gets each turn's changes when the turn ends. You can edit the worktree between turns.
  If you do so while the agent works, that turn fails and says where its result is kept.
- In another folder it reads and changes everything in it: directly on a Mac, and in a copy on Linux
  and Windows, as for [isolated tasks](getting-started.md#isolating-tasks-experimental).
- A chat unused for seven days, or as long as agentd's `-retain` says, may lose the agent's memory of it.
- A terminal you open beside the chat is your own, and not isolated.

The list holds the conversations of every workspace and shows what each is doing: working on a turn, waiting for you to approve a
tool call, or idle. Quitting the desktop app or stopping agentd stops its conversations' agents
too; open a conversation again to resume it. Chats with the Tandemesh assistant are not listed
here: they have their own **Assistant** page in the sidebar, with their history. Assistant runs stay out of the
**Runs** list too, unless they wait on you.

A chat's agent (an assistant chat or an agent session) keeps running on its machine for ten minutes
after each reply, so the next message starts at once instead of launching the agent again. It
stops sooner when the chat is stopped, when a turn fails, or when agentd quits.

On desktop and web, select **Changes** in the Direct conversation or terminal
header. In a conversation it opens beside the chat, where **Files** and
**Terminal** open too. Check the launch path and branch, then select a tracked
file to see staged and unstaged edits separately; beside a conversation, a new
file Git does not track yet shows its contents. Refresh after editing. This is a
read-only view of the folder, including changes made outside this session.

The search button in a conversation's header narrows it to the messages that contain what you type.
An agent session opens in the same frame. Its **Changes** shows the session's diff: click a line to
comment on it and send the comments to the agent, and use the upload button to commit, push and open
a draft pull request. The **…** on the branch row removes the session's worktree from its machine.

In the input box, `/` lists the agent's commands and `@` finds files in the conversation's
folder; both come from that machine. In the desktop app, when the conversation runs on this
computer, the paperclip adds files from anywhere on it through the system file chooser. The model menu lists the models the agent offers and
switches between them. In **Direct → New direct session**, choose a machine, a runtime and what to start it in:

- **Terminal**, the default, opens the runtime's own interface in a terminal. It is offered when the
  machine reports a CLI from the catalog and allows remote terminals; an ACP adapter alone does not count.
- **Native** is a chat with the installed Codex or Claude Code CLI, even if its ACP adapter is missing.
- **ACP** is a chat through a ready ACP launcher.

Isolation and a separate worktree apply to chats only. Only native chats switch permission and
sandbox modes. ACP chats offer the models their launcher reports. Reconnecting uses the original
protocol, and a failed turn is never retried on another. For Codex and Claude Code, requests that
specify a native sandbox mode cannot use ACP.

**ACP session settings:** With a compatible agentd and adapter, the Direct
composer also shows the agent's mode, select lists and on/off options. These
apply to the live session only. Read the agent's descriptions before changing
modes: they can change how the agent handles requests. Only the controlling
client can change settings. The displayed value follows the agent's confirmation;
options can change or disappear. Older builds with agent-bridge v0.1.18 keep
the model menu only. No extra setup or hooks are required.

**Upgrade and rollback:** Back up the database before upgrading and upgrade the
plane before the clients. Older planes cannot distinguish new ACP bindings for
native-capable CLIs from native sessions. If you roll back, restore the matching
pre-upgrade database backup rather than resuming those chats on an old plane.
Restoring that backup discards subsequent local execution history. While the agent works, the send button stops the turn; typing a message
instead queues it for when the turn ends.

### Reading Direct activity

A tool card shows the latest event the agent reported, not a live process check.
**Started** can remain the last known state after an interruption. **Result received**
means the tool returned without saying whether it succeeded. A plan is the agent’s
own checklist, not a list of completed file changes. On mobile, tap it to see steps.
A test command’s exit code applies to that invocation, not to individual tests.

Available details depend on the machine’s bridge. The bundled version reports
native tool blocks; ACP can show a title only. Structured plans and test command
exit codes require a bridge that forwards the original notifications. Ordinary
terminal output is not used to decide whether a test passed.

## When a machine stops mid-run

A run does not start over just because its machine went away. Once the agent has a session,
the run waits for that machine, which holds the session and the worktree, and then continues
the same session in the same worktree. The events show `run.resumed`.

- **Stopped on purpose**: `Ctrl-C`, `SIGTERM` from the service manager, or an upgrade. agentd
  gives running work 15 seconds to finish (`-drain`), then hands the rest back. They wait for
  the machine however long it is gone, and the machine takes no new work until it is back.
- **System sleep**: agentd hears the sleep notice and hands running work back before the
  computer sleeps; on wake the runs come back to it and continue. This works on macOS in the
  desktop app, on Windows, and on Linux with systemd-logind. The standalone macOS agentd and
  other systems cannot hear the notice, so there a sleeping machine counts as lost.
- **Lost**: a crash, a power cut or no network. When agentd starts again it takes its runs back
  and continues them. If the machine stays silent for 10 minutes (`TANDEMESH_RESUME_GRACE` on
  the plane), the run starts fresh on another machine and records `run.resume_skipped`.
  A run that was waiting for your approval keeps waiting while its machine is gone; if the
  approval expires first, the run is taken back and queued again.
- **Agent went quiet**: when the agent produces nothing for 5 minutes (`-idle` or
  `TANDEMESH_AGENT_IDLE` on agentd; `0` turns it off), usually because its model stopped
  answering, agentd hands the run back and it continues the same session. A running tool and a
  question or approval waiting on you do not count as quiet. The machine keeps taking work, and
  the events show `run.interrupted` with the reason `agent_idle`.

- **The model failed**: the connection broke, the service returned an error or limited the rate.
  The run waits and tries again after 1, 5, 15 and 30 minutes, continuing the same session. While
  it waits, the run shows the time of the next try; **Try now** skips the wait and **Cancel run**
  gives up. You are notified, and the result is commented on the source task, only once the run
  ends. A refused login (`E_MODEL_AUTH`), a used-up quota (`E_MODEL_QUOTA`), a conversation too
  long for the model (`E_MODEL_CONTEXT`) and a model that does not exist (`E_MODEL_NOT_FOUND`)
  fail the run at once, because waiting does not fix them. A failed run says what went wrong and
  what to do about it; **Details** has the agent's own words. Chat replies are not retried: the error
  shows in the chat and you decide.

A run that cannot continue starts fresh with its prompt, and the events say why: the agent
does not support loading a session, the session would not load, or the worktree is gone. The
machine page marks each ready agent **resumes** or **no resume**, from what the agent declares
when it starts.
Each requeue counts as an attempt (`TANDEMESH_MAX_ATTEMPTS`, default 3), so a run that keeps
taking its machine down ends as failed. Retries after a model failure do not count here. A run that lost its machine and is waiting in the
queue with no session to continue shows under **Needs you** as interrupted and is posted once to
your chat; the item closes when the run starts again. A run that will resume is not posted.

### Returning to a terminal in the control panel

Direct lists your conversations and terminals at the left. To have them as tabs
above the page instead, choose **Settings → General → Direct layout → Tabs on top**;
the choice applies to this device. Closing a tab only puts it away: the conversation
or shell keeps running. **+** starts a new conversation or terminal and lists those
without a tab, to open them again. In the desktop app ⌘1 to ⌘9 (Ctrl on
Windows) switch between tabs. Terminals in the same folder are numbered.

Right-click a tab or a list entry to rename it, end the shell, or stop or delete the
conversation; double-clicking the name also renames it. **Enter** saves and **Esc**
cancels. A name you give a terminal shows on your other browsers and desktop windows too,
and stays when you reopen it; clear it to go back to the automatic one.

**Split** shows a second
terminal below the open one: a new shell on the same machine and in the same
folder, or another open terminal. **Close split** only puts it away; its shell keeps
running. A shell takes your typing at once unless another window or device controls it;
then choose **Take control** or keep reading. Reloading restores the pair in this workspace if both still exist. Switching to other work leaves a shell running. Ending a
shell stops it; **Reopen** then starts a new one in its place.

The buttons above a conversation or terminal are icons; point at one for its name.
**Stop conversation** ends its agent on the machine and keeps the messages; sending a
message resumes it.

A gap warning means the history available to this viewer is incomplete.
**Search output** searches the loaded buffer locally; Enter and Shift+Enter
move between matches. **Aa** toggles case sensitivity and **Latest** returns
to the bottom. Search does not need control.

The Direct list labels each conversation with its latest state: working,
waiting, completed, failed or paused. The desktop app can tell you through the system
when a conversation asks for something or has answered; see
[System alerts](plane.md#system-alerts).

## Upgrade

When a machine's agentd does not match the plane's version, **Machines** says so:

- **Upgrade to <version>** (machines joined with the installer): agentd downloads the release,
  checks it, replaces itself and restarts, as the same machine. It is refused while the machine
  has runs in progress; upgrade it when they finish.
- Desktop computers: update the Tandemesh app there; its agentd comes with it.
- Otherwise (a development plane, an offline machine) the dialog gives the command to run on
  the machine again; rerunning the installer is always an upgrade.

## Manage agentd on the machine

```bash
tandemesh-agentd status      # the service, where it is in joining, and the planes it joined
tandemesh-agentd wait        # wait until it has joined, showing any Tailscale sign-in link
tandemesh-agentd logs        # follow the log
tandemesh-agentd uninstall   # remove the service, saved tokens, Tailscale node and the binary
```

On Windows run `"%LOCALAPPDATA%\Tandemesh\tandemesh-agentd.exe"` with the same commands.
After uninstalling, remove the machine on the **Hosts** page, and for a Tailscale join the device
in the Tailscale admin console.

### Direct follow-ups

On a connected Direct chat supporting the shared queue, the controlling device can
queue up to 24 messages (64 KiB each). The plane saves them with the conversation,
not on the phone. Once acknowledged, they run in order after successful turns even
if all viewers leave, provided the plane, machine and agent remain available.
Reopening a chat restores pending work; restarting the plane does not launch an agent.
Only waiting messages can be cancelled. After an interruption, failure or missing
receipt, check what ran before skipping the stopped message to continue the rest.
Skipping never stops or retries the original work. Commands that give no turn
receipt can also appear unconfirmed. A lost acknowledgement does not prove failure.

## Checking work from another device

Open **Needs You** to see outstanding Direct decisions and paused follow-ups.
Open a conversation and take control to answer. Taking control does not stop
an active turn. Answers disappear on the other connected devices; a new
viewer sees outstanding questions, not a replay of past decisions. If a queue
is paused, check what actually ran before skipping the uncertain entry.

Connection and work status are separate. A disconnected device does not mean
the task failed. An agent without a recent heartbeat (20 seconds) is marked
stale. Terminal status comes from optional program reports, not shell output;
after five minutes without an update the report becomes unknown and no longer
counts as an active request. Check the terminal itself if unsure.
