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
The macOS app is signed and notarized by Apple. The Windows installer is not code-signed yet, so
SmartScreen may warn on first launch: choose **More info** → **Run anyway**.

After that the app updates itself.

## Choose where the plane runs

The first launch offers two ways in:

- **Start on this computer:** for personal use; works offline. Other machines can join over your
  LAN or Tailscale.
- **Connect to a plane that is already running:** on a LAN server or in the cloud, for machines on
  other networks and for teams. Enter its address and credential.

You can change this later; see [Where the plane runs](plane.md).

## Make sure an agent can run

Open **Machines** and select your computer. **Runtime support** lists the agent CLIs found on it:

- **Ready:** runs can use it.
- **ACP adapter missing:** the CLI is installed but the adapter Tandemesh talks to is not. Install
  it from the **Agents** tab with one click.
- **Cannot start:** the CLI is there but exits at once; the reason is shown (for example a Node.js
  version that is too old).

Most agents also need you to sign in once in their own CLI (for example `claude auth login` or
`codex login`). Claude Code and Codex show **not signed in** here until you do; sign in, then
choose **Check now**. Other CLIs do not say, so nothing is shown for them.

## Run a first task

Until something has run, **Tasks** shows these steps, ticks off what is ready and offers the
next one. Signing in and connecting a platform can be skipped. Close it if you do not need it;
**Settings → About → Show the first-run guide** brings it back.

1. **Agents → New agent:** pick a runtime that is ready, give it a name and optional
   instructions.
2. **Tasks → New task:** describe the work, choose your agent under **Who does it**, then
   **Create and start**. Or connect a tracker under **Integrations** to see its issues, and
   assign one to your agent.
3. The run appears on the task with its live output, and asks you before sensitive tool calls
   when approvals are on.
4. The task's **Activity** keeps everything in one timeline: what the agents did and answered,
   and comments made in Tandemesh or on the task's platform. Switch between oldest and newest
   first at its top. A comment stays in Tandemesh. Type `@` and pick an agent to have it act on
   the comment: it goes on in the session where it did the earlier work, so it still knows what
   it found. For a task from a platform, tick **Also post to …** to post the comment there too.
   **Open in …** beside the source opens the original task on its platform.
   Images in a task or its comments show where the panel can load them. An image that needs
   a sign-in on the platform, such as an upload to Plane, shows as **Image · view on …**,
   which opens the task there.
   A run that changed code shows how much beside its status, such as **3 files +42 −7**; click it
   to read the diff. Click a line to comment on it, then **Send to Agent** to have the agent that
   made the change address the comments. Under an opened run you can also archive its worktree,
   then delete it from the machine.

In the task list, **Status** is the task's state on its platform, and **Execution** is where the
agents are: what the task waits on you for, or the machine it runs on and for how long. When the
last run ended well it says **To review** until you mark the task done, its platform closes it, or
an agent works on it again. Click it to go there. The task then shows what changed on top: mark it
done, or write what to change and **Send back to redo**, and the agent goes on in the session where it did
the work; after a group, the member who made the changes goes on in the group's folder. If the work is
already in a pull request, the new changes are pushed to it when the agent finishes, never by force.
When the agent says there was nothing to do, the task shows **Skipped** instead; when it says a
person should take it, the task waits in **Needs you** as **Handed back** with its reason. Both
are closed or sent back the same way (see [What came of a task run](mcp.md#what-came-of-a-task-run)).
They are not pushed once it is merged or closed. When a group
finished but its work could not be pushed, the task says **Needs you · Not published** and shows the
same panel. **Columns** chooses what the list shows, such as labels or the latest comment. In a narrow
window the columns fold into a second line under each title. When a
platform has tasks from several projects, **Source** lists each project under it, so you can
show one; a saved view keeps the source and project too.

The workspace menu at the top left chooses what the pages show: one workspace, or **All
workspaces**. Automations and agent instructions belong to one workspace each.

The button at the top left, or ⌘B (Ctrl+B on Windows), hides the sidebar to give the page more room.
While it is hidden, a dot on the button says something waits in the Inbox.

**Settings → Appearance** can list the workspaces in the sidebar instead, each folding open to its
own pages.

**Inbox** in the sidebar gathers what is yours across workspaces: **Needs you**, **My tasks** and
**Notifications**. Its number adds up what waits on you and your unread tasks. **My tasks** opens
on the tasks assigned to you; turn off **Only mine** to triage everyone's.

**Assignee** shows everyone who has the task: the person responsible, as a round face, and the
agent or group working on it in Tandemesh, as a square. Hover a face for the name. Filter it by
**Me** (assigned to you here or on the platform), **Unassigned** (no one at all), or one agent or
group.

On a task's page, and in the side panel, **Assign…** changes either. **Me** makes you the person
responsible: on the platform, through your linked account, or here for a task you created. An
agent or group replaces the one working on it.

The column beside a task holds its properties: status, assignee, labels and the platform's fields,
then its parent, subtasks and dependencies, attachments, and notes for the agent. **Task info** at
the end folds open to its source, ids, runs and tokens. In a narrow window the column moves below
the page, and the status sits under the title.

A task you created can be deleted from its page, with its notes, comments, decisions and group
runs; its runs stay in the history. A task synced from a tracker is closed there instead.

### Work through a list from the keyboard

In **Needs you**, **My tasks** and the **Tasks** list, press J and K to move and Enter to open.
Then, on the marked row:

| Key | My tasks | Tasks | Needs you |
| --- | --- | --- | --- |
| E | Clear | Mark done | Dismiss a failed run |
| H | Later | | |

Clearing, moving and marking done show a message for a few seconds; **Undo**, or Z, takes the
step back. For a task from a tracker, undoing sends its earlier status there again. Keys do
nothing while you type or while a dialog or side panel is open.

A finished task opened from **Needs you** leads to the next: mark it done (or press E) or send it
back, and the next task to review opens. After the last one you are back in the list.

In **Tasks**, the bar filters by what agents are doing; **Filter** holds status, assignee, source,
type and label. Filters in use show below it, each with a button to remove it.

## Connect your platforms

**Integrations** connects the trackers your tasks come from (GitHub, GitLab, Jira, Linear and
others), the chat where approval cards go (Slack, Feishu and others), and docs agents may
read. For GitHub, the **GitHub App** way is the quickest: click **Create on GitHub**, confirm,
and pick the repositories to sync.

See [Platforms](integrations.md) for what each platform supports and its setup steps.

## When a run needs you

While agents are at work, their faces sit in the top bar beside the workspace switcher, for
every workspace: an arc turns around each one at work, and one waiting for approval glows
amber. Click them for the list, grouped into waiting for you, running and queued. A running
agent shows the last thing it said or did; an approval can be granted or denied right there;
each row opens the run's task, switching workspace if needed. Nothing shows while no agent
runs.

Agents often run with nobody watching. **Inbox → Needs you** lists everything waiting on
you, oldest first: tool calls to approve, questions an agent asked, group plans to approve,
groups that stopped without finishing, failed runs you have not looked at, runs that lost
their machine and will start over, and last, tasks an agent handed back to you and tasks an
agent finished that are **To review**. A
tool call is approved or denied right there, with its command and risk shown; every other item
says what to do and has a button that opens the place to do it. A failed run you have read can be
dismissed. Work to review opens its task, where you mark it done or send it back; it leaves the
list then, or when the task's platform closes it. A plan to approve opens its task at
**Waiting for your decision**, pinned above the rest of the page. A failed run inside a group is
not listed on its own: the group stops and lists one item on its task. The mobile app has the same list under
**Inbox → Needs you**.

Each item except work to review is posted once to your connected chat. Repeated failures of one automation stay a
single item that counts them ("failed 5 times in a row"), and the automation's next success
closes it. Dismissing the failure in **Needs you** acknowledges it.

You can also tell an agent something while it works, such as "use the other file": write in its
chat, or in the box under the timeline of its run, under **Runs & usage**. It
takes the message at its next step, without starting over, and the timeline says once it has it.
Codex and Claude Code take messages this way. In a chat with any other agent, or when the turn
ends first, your message starts the next turn; on a task's run the timeline says it was not
delivered. The machine must run the same Tandemesh version as the plane or a later one.

**Inbox → Notifications** tells you about work that is done: a group's result, a task an agent finished,
and an automation that ran, or for a scheduled one, that works again after failing. Chats are not
announced. A dot on **Inbox** shows that some are unread when nothing else waits. Opening one, or marking it read, moves
it out of **Unread**; **All** keeps the history. The desktop app can also
[alert you through the system](plane.md#system-alerts).

When a group takes on a task, its lead first judges what it is: an investigation, a bug or a
feature. An investigation the lead can do alone ends there, with its conclusion on the task. A
feature waits at the lead's plan: it shows up here, and on the task you **Approve** it or
**Send back to redo**, which has the lead plan again with what you wrote. Text you type before
approving goes with the approval (**Approve with note**): the members and the reviewer work to it,
and the plan is not redone. To talk the plan through first, **Discuss with the lead** opens a chat
with the lead that already has the task and the plan; the lead answers and reads the code but
changes nothing. While the plan waits, the chat says so at its top with a way back to the
decision; **Take the last reply back to decide** puts the lead's last answer in the box, to
approve with or send back. Members start
only after an approval. When the task names a repository, the members work in one worktree, so the reviewer
reads the implementer's changes and a second round builds on the first. When the next member's
agent runs on another machine, the machine with the work commits it and pushes the branch, and
the member continues from that branch there; parts of one step that span machines then run one
after another. A member whose agent may run anywhere works on the machine that has the work.
The commits pushed this way end up in the pull request. The repository is cloned once into `~/.tandemesh/repos/` on the machine
(a GitHub `owner/name` goes through `gh`, so it uses your sign-in), and the worktree lives under
`~/.tandemesh/` on a `tandemesh/…` branch. When the flow ends with work done and its last step
opens a pull request, as the default does, Tandemesh commits what is left, pushes the
branch and opens a **draft** pull request, linked on the task. The pull request is titled after the
task and described by the group's summary, or by the one member's report when only one did the
work. If a pull request for the branch is already open, it is linked as it is. You review and merge
it; Tandemesh never merges. This needs `gh` signed in on that machine (`glab` for GitLab, a saved Git sign-in for
[Gitea and Forgejo](integrations/gitea.md#branches-and-pull-requests)) and push access to the
repository. An issue started without naming a
repository uses the one it was filed in, unless the workspace has a folder. A task with no repository
works in the workspace's folder in place and is not published.

Besides discussing a plan, you can talk to the lead at any point: **Chat with the lead** on the group's card on the
task (or under **Assignee** on the phone) opens one chat per group run, while it works or after it
ended. The lead reads the task, each step so far with what its agent said, and the decision waiting
on you; each later message brings what changed since its last answer. It answers and reads the code
but changes nothing. To ask one member, reply on that member's run instead. Under the chat, the
lead's last reply can go back into the work: while the group works, **Add the last reply as a team
note**, which the members read in their next step; once the run ended, **Start again with the last
reply** hands the task to the group again with that text as its first note. You can edit the text
first.

Before there is a task, you can work something out with the group first: **Chat** on a group's card
or page opens a new chat with its lead, in a repository you pick or none. The lead knows its team and
does whatever you ask, changing code included. When you are ready, **Hand to the group** under the
chat turns the result into a task: the form starts from the lead's last reply (ask it for a handoff
and it writes a title line, then the goal, approach, scope and how to check it). Confirming creates a
local task, assigns it to the group and starts it; the plan waits for you as usual, and the chat
becomes that run's chat with the lead. The group starts from the repository's base branch: changes
left in the chat's own worktree do not come along.

A group works in that order unless you give it a **Flow** of its own on its page, drawn as a
graph above its steps. Steps run from top to bottom:

- An **agent step** is done by a role (lead, implementer, reviewer), taken by the member with
  that role, or by a member you pick. It may change files or only read. Its result can split the
  work into parts and say what kind of task it is, check the work and send it back with what
  must change (at most five rounds), or sum up the parts. A step can be limited to some kinds of
  task, for example a step for bugs that writes a failing test before the fix.
- A **person step** waits for you to approve, or to send the flow back to an earlier agent step.
- The last step can **open a draft pull request** and **comment the result on the tracker**.
  With neither, the changes stay in the worktree on the machine for you to check and push.

Only a person or a check sends the flow back, a bounded number of times, so a flow always ends.
Every save is checked, and a role no member has is an error unless only a review uses it; that
review is then skipped. If a review still asks for changes after its last round, the group stops
as failed, publishes nothing and shows up in **Needs you**. Running tasks keep the flow they
started with; **Use default** goes back to the built-in order.

**Draft from charter** turns the saved charter into a flow. The assistant drafts it when it works
in the group's workspace, otherwise the group's lead. The draft gets the same checks; one that
fails goes back with the problems, up to three attempts. It lands in the editor with the
drafter's notes and is not used until you save it.

An automation can go to a group instead of an agent (**Who does it**). The group works through
its flow, so it needs a task: an event that comes with one, such as a labelled issue, hands that
task over with the automation's prompt as a note. A schedule, or an event without a task, hands
over the automation's own task, whose description is the prompt; when the group is still on it,
the next run is skipped.

**Workspace instructions** (**Agents → Instructions**) are plain text every agent in the
workspace reads before a task, alone or in a group: language, commit and PR rules, safety limits.
Who does what belongs in a group's charter. A line that starts with `!` is a hard rule nothing may
override, in whatever language it is written; anything else is a default that a group's charter and
an agent's own instructions win over. Instructions saved before this mark existed got it on the
lines that said *must*, *never*, 必须 or 禁止. Repository files such as `AGENTS.md` still apply.

**Skills** belong to the workspace: every enabled skill on the Skills page is available to every
agent there, with nothing to attach. A run lists the skills by name and description and saves each
as files; the agent opens only the ones that fit the task, so adding skills does not
lengthen every prompt. Under **Skills → Marketplace**, add GitHub
repositories that hold `SKILL.md` files and install skills from them. A skill brings its
whole folder, up to 20 MB, and agents may run the scripts in it: read a skill before you install it.
**Create with the assistant** has the [assistant](mcp.md) write one, files included. It stays off until
you have read it and turned it on. Skills in the
repository (`.agents/skills`, `.tandemesh/skills`) and in `~/.tandemesh/skills` on the machine are
listed too; a workspace skill wins over a local one with the same name.

**Stopping and deleting a workspace.** On the Workspace page, **Stop** hides a workspace and
pauses its syncing, webhooks and automations; everything in it is kept. Stopped workspaces are
listed under **Stopped**, where **Restore** brings one back and **Delete…** removes it for good:
the dialog counts what goes with it and asks for the workspace's name. Deleting removes the
workspace's tasks, runs, agents, groups, automations, project bindings and skills from
Tandemesh. Issues, pull requests and comments on the platforms are untouched, connections and
machines stay, and an agent also used by another workspace moves there. Worktree folders on
machines are not removed. The default workspace and the last open one cannot be stopped, and a
workspace with runs under way cannot be stopped or deleted.

**Sharing a workspace (experimental).** Someone with their own Tandemesh can look into one of your workspaces
without an account on your plane. In **Workspace settings → Guests**, choose **Invite someone**,
say what they may do and how long access lasts, and pick the address they will use, then send them the link privately.
In their desktop app they open the Workspace page, choose **Join a workspace** and paste it; the
workspace then appears in their sidebar under **Shared with me**. The link works once, within
7 days, and opening it in a browser does nothing.

Guests see the workspace's tasks, comments, agent transcripts and code changes. With **View only**
they cannot change anything. With **View and use agents** they can also have the workspace's agents
work on tasks, talk with an agent about a task or in a new session, and stop the agents they started:

- The agent runs on your machine, so this needs Codex or Claude Code there, set up with an API key. A
  personal [subscription](security.md#model-accounts-and-subscriptions) is never used for guests.
- Their agents are [isolated](#isolating-tasks-experimental), even when the workspace does not isolate
  your own, unless you turn that off (see below). They do not get your personal instructions, skills or the agent's environment
  variables, and commit as `Tandemesh`, not under your name.
- A task needs a repository. One agent works for a guest at a time, with up to 20 runs and 100
  chat messages in 24 hours.
- **Chat** opens a conversation in a new worktree of the task's repository, never in your own
  folders. Its agent stops after 10 minutes without a message, and the next one starts it again. You
  see it under **Direct** with the guest's name; guests never see your conversations or terminals.
- **New session** on the workspace's page needs no task. Its agent works in the workspace's folder, so set
  one under **Workspace settings** first; guests cannot start sessions without it. The agent can
  read everything in that folder. If it is a Git repository, the agent works in a new worktree of it; if not, it
  changes the files there. A folder that is only a part of a repository cannot be used.
- **Isolate their agents** in the invitation is on. Turn it off only for someone you would let use your
  computer: their agents then work as you, and can read and change every file you can, including SSH keys
  and saved logins. They use your own agent settings, commit under your name, and need no workspace
  folder for a new session. If an agent asks before a step, you approve it. The machine still has to
  be ready for isolation, and a workspace that isolates its tasks isolates guests too. To change it
  later, remove the guest and invite them again.
- Nothing is published for them: no comment, no push, no pull request. You see who started the work,
  review it and publish it yourself.

Know the risks before you invite someone:

- Sharing is new, and may change or fail. Do not use it for confidential work yet.
- Guests can read and copy everything in the workspace, including keys or passwords that appear in
  transcripts or code. Invite only people you would show all of it to.
- Guests who use agents spend your API credit, and the sandbox is experimental. Review what their
  agents changed before you run it.
- **Remove access** ends it at once and stops the agents they started, but cannot take back what was already seen.
- Whoever opens the link first can use it. Send it privately, and remove an invitation you did not
  mean to send.

The other computer has to reach your plane:

- **The internet** (easiest): in **Settings → Plane** of the desktop app, turn on **Tailscale (built in)**, sign
  in, then turn on **Let guests join over the internet**. If your Tailscale network does not allow
  Funnel yet, the page links to where you allow it once. Guests need no Tailscale app or account.
  See [Let guests in over the internet](plane.md#let-guests-in-over-the-internet).
- **Tailscale**: they need the Tailscale app. If they use another Tailscale account, also share the
  plane's device with them from the Tailscale admin console.
- **A public address**: must be `https://`; see [Where the plane runs](plane.md).
- **The local network**: works while you are both on it.

An item belongs to whoever started the run, or for automation runs to whoever created the
automation. Runs and automations created before this feature belong to everyone in the
workspace.

`GET /api/v1/attention` returns the same list for scripts.

### Isolating tasks (experimental)

**Workspace settings → Isolate tasks** runs a workspace's tasks inside a sandbox. It is off until you
turn it on, and applies to tasks started afterwards. An isolated agent:

- works in its own copy of the repository. Its commits and changes come back to the task's worktree
  when it stops, and you review, push and open pull requests as usual. A task with no repository
  works on the workspace's folder, where it can change files but not commit. On a Mac it works
  directly there. On Linux and Windows it works in a copy, and its files come back when it stops:
  - such a folder can hold up to 2 GB, unless it is a Git repository;
  - in a Git repository the agent does not see files that Git ignores, nor other repositories inside it;
  - isolated tasks in the same folder take turns;
  - if you change the folder while the agent works, the task fails and says where its result is kept;
- cannot read the rest of your home folder, such as SSH keys, other projects and Tandemesh's own
  data, nor other volumes or programs listening on this computer;
- reaches only its model and the sites you list, one per line. Add your package registry if the
  repository's setup script or the task installs packages.

The first isolated task on a machine downloads the sandbox,
[sandbox-runtime](https://github.com/anthropics/sandbox-runtime), from npm.

It needs a Mac, [Linux](#isolation-on-linux) or [Windows](#isolation-on-windows) with Node.js 22.12 or later and one of these agents set up on that machine:

- Codex with an API key (`codex login --with-api-key`) or a provider of your own in its `config.toml`;
- Claude Code with an API key or a gateway: `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN`, and
  `ANTHROPIC_BASE_URL` for a gateway, in the `env` of its `settings.json` or in agentd's environment.
  `apiKeyHelper`, Bedrock, Vertex and Foundry do not work isolated.

ChatGPT and Claude subscriptions do not work isolated, see
[Model accounts and subscriptions](security.md#model-accounts-and-subscriptions). The key stays outside the sandbox: agentd adds it to the agent's model
requests, and to nothing else. A key set only in the agent's environment variables in Tandemesh is
not enough, and neither is a key the agent keeps in the system keychain. The agent gets your model
settings, global `AGENTS.md` or `CLAUDE.md` and skills, but not your MCP servers, plugins or hooks. The
settings page lists which machines and agents are ready. A
task that cannot be isolated fails and says why; it never runs without the sandbox instead.

Know the limits before you rely on it:

- It is new, and may change, fail or have gaps. Do not count on it against people you do not trust.
- Tasks for other agents fail while it is on. The assistant and terminals are not isolated. A Direct
  conversation is only when you [choose so](machines.md#direct-conversations) as you start it.
- The agent never gets your login, but commands it runs can use your model quota. It holds the
  environment variables set for it and the task's code, and can send them to its model and any site
  it may reach. The model's own service may also search or fetch the web for it.
- It does not ask before running commands, and has no MCP tools. In a repository it does not get
  ignored files such as `.env`; in a workspace folder it reads everything there.
- If you change the task's worktree while the agent works, its result is not merged: the task fails and
  says where the result is kept. Copy files from there, but do not run git or programs in it.
- Read the code it returns before you run it: that happens outside the sandbox.

#### Isolation on Linux

The machine needs an x86-64 or ARM64 processor and three packages, on Debian and Ubuntu:

```bash
sudo apt install bubblewrap socat ripgrep
```

Ubuntu 24.04 and later also keep programs from making the user namespaces a sandbox is built from. If
the settings page says that this Linux restricts them, allow them:

```bash
echo kernel.apparmor_restrict_unprivileged_userns=0 | sudo tee /etc/sysctl.d/60-tandemesh.conf
sudo sysctl --system
# only if /etc/apparmor.d/bwrap-userns-restrict exists:
sudo ln -s /etc/apparmor.d/bwrap-userns-restrict /etc/apparmor.d/disable/
sudo apparmor_parser -R /etc/apparmor.d/bwrap-userns-restrict
```

This lifts a protection of Ubuntu's for every program on the machine, not only for Tandemesh. Restart
agentd afterwards, so that it checks again.

#### Isolation on Windows

The machine needs [Git for Windows](https://git-scm.com/download/win) and a setup, once. The settings
page shows the command to run there. It ends in `setup-isolation`:

```powershell
tandemesh-agentd setup-isolation
```

Windows asks for an administrator's consent. The setup adds a local account, `srt-sandbox`, which
isolated agents run as, a group for it, and firewall rules that apply to that account only. Then check
the machine again under **Machines**.

The sandbox is less tight there than on macOS and Linux, and its authors call it an alpha:

- Agents cannot read your user folder, but can read files elsewhere that every account on the computer
  may read, for example in a folder made directly on `C:\`.
- A program made to do so can reach other programs listening on this computer.
- An isolated agent can read the copies other isolated agents work in, not change them.
- Tools that use Windows' own TLS cannot reach any site, such as `Invoke-WebRequest`, `winget` and
  `dotnet restore`.

To remove the account and the rules, run this in the folder `.tandemesh\sandbox\<version>` of your user
folder: `npx srt windows-uninstall`.

### From the command line

The `tandemesh` CLI does the same from a terminal or a CI job. Point it at the plane with
`TANDEMESH_PLANE_URL` and, when the plane asks for one, a token in `TANDEMESH_TOKEN`.

```bash
tandemesh attention --mine                  # what is waiting on you
tandemesh approve apr_01...                 # or: tandemesh deny apr_01...
tandemesh answer q_01... "use the staging database"
tandemesh send ses_01... "also update the changelog"
tandemesh events run_01... --follow         # add --json for one event per line
tandemesh capture run_01...                 # last message, changed files, pull requests
```

`tandemesh wait <run>` blocks until the run ends, and `tandemesh run ... --wait` starts a run and
then waits for it. `--until attention` also returns as soon as the run needs you, and
`--timeout 30m` bounds the wait. A dropped connection is resumed where it left off. The exit code
tells a script what happened:

| Code | Meaning |
|---|---|
| 0 | succeeded |
| 1 | failed |
| 2 | cancelled |
| 3 | needs attention (with `--until attention`) |
| 124 | timed out |
| 64 | wrong arguments |
| 69 | the plane refused the request, for example an unknown run |

Next: [connect more machines](machines.md), or let an [AI assistant operate Tandemesh](mcp.md)
for you.
