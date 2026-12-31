# Mobile app

The mobile app for Android, iOS and HarmonyOS lets you follow sessions, review diffs and answer
approvals away from your desk. It talks to your plane directly; nothing goes through a
Tandemesh server.

## Install

**Android**: download `Tandemesh-android.apk` from the
[latest release](https://github.com/OpenSlash/tandemesh/releases/latest) on the phone and open
it; allow installing apps from your browser or file manager when Android asks. The APK runs on
64-bit ARM phones (arm64), which covers current Android phones, not on x86 emulators.

## Pair a phone

The app works with Tandemesh on your computer, so install that first from
[tandemesh.com/download](https://tandemesh.com/download/). The pairing screen shows the same address.

On Android and HarmonyOS the app first shows what it does with your data, and starts once you agree.
The privacy policy stays available on the pairing screen and under **Settings → Privacy policy**.

1. On the desktop or in the web panel open **Settings → Mobile devices** and choose
   **Generate code**. The code is valid for five minutes and works once.
2. In the app choose **Scan pairing QR code** and point the camera at the code. When the camera
   cannot scan it, choose **Enter address and code** and type the address and code shown under
   the QR code, or paste the pairing link into the address field.

A plane that others must pair with without your desktop, such as a temporary plane for app
store review, can take a fixed code instead: set `TANDEMESH_MOBILE_PAIRING_CODE` to at least
eight characters, for example `REVW-2026`. That code never expires and pairs any number of
phones, so share it only for as long as the plane runs, and remove it afterwards. Paired phones
appear under **Settings → Mobile devices**, where you can revoke them.

The QR code carries every address the plane can be reached at: its LAN addresses, a Tailscale
address when the computer is on a tailnet, and the configured public URL if there is one. The
app keeps all of them.

The phone must be able to reach one of those addresses: the same Wi-Fi as the computer, the
same tailnet, or a public URL. On iOS, allow **Local Network** access when the app asks, or
turn it on later in **Settings → Privacy & Security → Local Network**.

### Over Tailscale without the Tailscale app

When the plane runs its [built-in Tailscale node](plane.md#reach-the-plane-over-tailscale-without-the-tailscale-app),
the iOS, Android and HarmonyOS apps can join the tailnet themselves, with no Tailscale app and no VPN:

1. On the pairing screen choose **Connect over Tailscale**, or later open **Settings →
   Tailscale (built in)**, and choose **Turn on**. For Headscale, enter its URL first.
2. Choose **Sign in to Tailscale** and approve the phone in the browser. The card then says
   **On the tailnet**.
3. Pair as usual. The plane's tailnet address in the QR code is now reachable.

The node starts with the app and keeps its identity, so it is the same device on your tailnet
after a restart. It carries only the app's own connections to plane addresses on the tailnet,
over plain HTTP; nothing else on the phone uses it. **Turn off** stops it; the Tailscale app
keeps working for those addresses as before.

Builds from source include the node only when it was built first; otherwise the card does
not appear. iOS: `scripts/build-mobile-tailnet.sh` (needs Go and gomobile). Android:
`scripts/build-mobile-tailnet.sh android` (also needs `ANDROID_HOME` with an NDK). HarmonyOS:
`scripts/build-ohos-tailnet.sh` (needs Go built from
[openharmony-go](https://github.com/OpenSlash/openharmony-go) and DevEco Studio;
arm64 devices only, not the emulator).

Without the built-in node, install a Tailscale client on the phone instead, sign it in to the
same tailnet, and pair as usual. Tailscale publishes no HarmonyOS client; the community ones
are third-party apps that hold your device's tailnet key, so pick one you trust.

## Staying connected

When the app starts it tries every saved address at once and uses the first that answers, so
moving between home, office and Tailscale needs no setup. Each address gets about six seconds.

If none answers, the app shows **Cannot reach the desktop** with three ways forward:

- **Retry**, after waking the computer or starting the desktop app;
- pick another saved address, or type a new one such as `http://192.168.1.20:8080`;
- **Pair again**, for example after the plane moved to another computer.

If the connection drops while you use the app, a strip at the top says that it is reconnecting and
when the content was last updated. You can keep reading and moving between pages already loaded;
buttons that ask the plane for something, such as approving or sending, rest until it answers. The
app retries every 5 seconds. Tap the strip to retry at once or to pick another address.

### What the phone keeps

The app keeps the last content it showed, so pages open at once and can be read while the plane is
away, also right after the app starts. It covers the inbox, tasks, runs, agent chats,
notifications, agents and machines, up to about 3 MB; the oldest goes first. Diffs, files,
terminals and Direct chats are not kept. The plane stays the source: its next answer replaces what
is shown, and nothing you do offline is stored to be sent later.

The copy lives in the app's private storage and is deleted when you unpair, pair again or the
pairing is no longer valid.

If the phone cannot read its saved pairing when the app starts, the app shows **Cannot read the
saved pairing**. The pairing is usually still there: choose **Retry** before you pair again.

**Settings → Addresses** in the app lists the saved addresses. Tap one to switch to it, or add
a new one.

## Inbox

The **Inbox** tab gathers what is yours across every workspace, so it shows no workspace
switcher. It has two views:

- **Needs you** lists what waits on you, oldest first, with the reason: an approval, a question,
  a group's plan, a failed run you have not looked at, a run that lost its machine, and last,
  tasks an agent handed back to you, with its reason, and tasks an agent finished that are
  **To review**. The badge on the tab counts them. Open one to
  act on it: approve or deny the tool call, answer the question, mark the failure as seen, or
  see what changed and mark the task done or send it back. Once nothing waits on it, it leaves
  the list.
  Marking a task done or sending it back returns you to it.
- **My tasks** lists everyone's tasks, as on the web with **Only mine** off. Unread tasks have a
  bold title, read ones a grey title. Swipe a task left to move it to **Later** or **Cleared**, or
  back to **To sort**.

A task's row also says where agents are with it, such as **Running**, **To review** or
**Skipped**, when the agent found nothing to do.

## Tasks and runs

The **Tasks** tab has two views for the current workspace:

- **Tasks** lists the workspace's tasks.
- **Runs** lists the workspace's runs, newest first. Filter by status, or choose **Needs you**
  for the runs waiting on you.

On a task, **Start agent** runs an agent on it: pick the agent, and optionally a repository and
extra instructions. The task also lists its runs, comments and linked pull requests; tap a pull
request to open it in the browser.

On a run you can view its changes, open the issue or ticket it works on, cancel it while it
runs, or retry it once it failed or was cancelled; the retry opens as a new run. Its timeline
is the one the web shows: the agent's replies, its tool calls folded between them (tap to open
them and their output), its plan, and what happened to the run. While the run is in progress the
timeline updates every few seconds, and you can tell the agent something in the box below it.
Once it ends, its result is shown on top.

In a chat with an agent of a workspace you can write while it works; it takes the message at its
next step, or as the next turn if it cannot.

## Workspaces

The **Tasks** and **Agents** tabs follow the current workspace, shown at the top left; tap it
to switch. **Inbox**, **Direct** and **Assistant** span every workspace and do not show it.

## Agents

The **Agents** tab has two views for the current workspace, as the desktop and web app has them:

- **Agents** lists the workspace's agents; open one to see its sessions or start a new one.
- **Groups** lists the workspace's groups; open one to see its members and their roles, and a
  member to see its sessions.

When a message cannot start yet, the session says what it waits for, such as a machine that is
offline. It starts by itself once that machine is back. Runs say the same, as does the web app.

Agent replies render their Markdown: headings, lists, code blocks, tables and links.

## Direct

The **Direct** tab lists live conversations with an agent on one of your machines, and the open
terminals on them, from every workspace. Leaving a conversation keeps it going. Each row shows what the session is doing: **working**, **needs approval**, **idle**,
or offline. Inside a conversation the same status shows under its title.

Tap **+** to choose an online machine and runtime. It opens in a
**Terminal** when the runtime's CLI is installed there. Select **Native** or **ACP** for a chat
instead. A missing ACP adapter does not prevent native chat. Reconnecting preserves the original protocol.

If the connection drops, the chat keeps your draft but hides live controls,
settings and queue actions. Tap **Reconnect** to refresh them, even if the
agent never stopped. Check the queue before resending an unconfirmed message.

While disconnected, a native conversation shows its recent messages read-only and adds new ones as
they are written; for Codex it also shows whether the terminal is working. The list stays at the
newest message unless you scroll up. After reconnecting, the earlier messages stay
above the new ones.

Choose a folder on that machine. The history picker shows CLI history from the same
machine, runtime and folder only; the first index refresh may take a few seconds.
For Codex it lists what `codex resume` offers there: sub-agent sessions, scripted runs and
sessions nobody wrote in are left out.
A Codex conversation that is still open in a terminal on that machine can be resumed too: both
show the same turns, either may send a message or answer an approval, and leaving the chat does
not end it in the terminal. A model or permission you change in the chat applies to both. This
needs the terminal to use Codex's shared background server, as current versions do by default;
otherwise the app asks you to close the terminal first. Isolated conversations cannot join one.
Native CLI IDs are not imported into an alternate ACP session. In a connected chat,
type `/` for commands the agent offers or `@` for files in its working folder.
While the agent works, the send button stops it; once you type, it sends your message again.

With control of a connected session, tap a setting below the message box to
review its options. ACP settings depend on the agent. On iOS, VoiceOver can
focus each option separately. Use the two-finger scrub to dismiss the picker
without changing the setting.

### The top of a chat or a terminal

Direct chats, terminals and workspace chats share one layout. **Back** on the left leaves the page
and keeps the session running. The middle shows its name and state. The **···** menu on the right
starts with **Preview** and **Changes**, followed by what only that kind of session has. A terminal
also has a button to take or release control. **End terminal** is last in its menu and asks first.

### Review folder changes

Choose **Changes** from the **···** menu of a Direct chat or a terminal. You can read changes without taking terminal control. Check the
launch directory and branch, then tap a tracked file to review staged and
unstaged edits. Tap the back arrow for the file list or the
refresh icon for a new read.

This view needs an online machine with Git and an updated agentd and plane.
It includes other people's edits in the same folder and does not follow `cd`
in a shell. Untracked files show names only. If a preview is partial, check
Git on the execution machine for the full result.

### Preview a dev server

Choose **Preview** from the **···** menu of a Direct chat, a terminal or a workspace chat. Pick a port that a program started in the session's folder listens on, or
type one, and the page opens inside the app. It stays there rather than in a browser because the
built-in Tailscale connection stops when you leave the app. Links to other sites open in your
browser. See [Preview a dev server](machines.md#preview-a-dev-server) for what an address needs.

To have the agent change something on the page, tap the pointer at the top, tap the element and write what
should change. The preview closes and the request waits in the message box, or at the cursor of the
terminal, for you to check and send.

### Keep the screen on

Choose **Settings → Keep screen on**. The default follows the system timer. You can
keep the screen on while controlling a terminal, also while a connected Direct
agent is working in its open conversation, or whenever the app is in front.
The terminal toolbar lets you override the first three choices until you give up
control. Returning as a viewer does not restore that override. Backgrounding the
app releases the request. This does not change your device settings or prevent
manual locking. Keeping the display lit increases battery use.

### Terminals on iOS, Android and HarmonyOS

Upgrade the plane before using mobile terminal control. Tap the terminal icon in
**Direct** to view existing terminals or open a shell on an online machine. Swipe
a conversation and select **Terminal** to prefill its machine and working directory.
Tap **New terminal** to start a separate shell. You can also open a waiting terminal
from **Needs You**. Machines with remote terminals turned off cannot start shells.

To run an agent CLI instead, start it under **Agent** with **Terminal** selected.
Only installed catalog CLIs offer it; an ACP adapter alone is not enough. Switching
machines resets the folder. **Reopen** never repeats a CLI command.

The list groups terminals by machine and shows active terminals before ended
ones. Programs that report waiting for input are marked **Needs input**.
Pull down to refresh. Inside a terminal, tap **Terminals** to return to the list
without stopping the process.

On tablets and unfolded phones, open a terminal from the list and tap **Show
sessions** to keep a machine-grouped list alongside it. Pull down there to refresh.
**Hide sessions** returns the width to the terminal. Narrowing the window hides
the sidebar without leaving the terminal. Switching to another session releases
the previous one and opens the selected session in view-only mode.

Existing terminals open in **View only** mode. Choose **Take control** to type and
resize the shell for your phone, or **Release control** to stop sending input. Use
**Keyboard** to show the system keyboard. On HarmonyOS the extra key row moves
above the keyboard, including on a foldable display. Swipe the row for Escape, Tab,
arrows and control keys. **Enter** stays on the right while you scroll. A− and
A+ change the font size. On Android, when the keyboard leaves little vertical
space, swipe past the extra keys to reach the terminal controls in the same row.
The compact view starts with smaller text. Its zoom is separate, so dismissing
the keyboard restores your regular font size.
On short Android screens in landscape, dismiss the keyboard to bring back the
title bar and back button. Returning from the background starts in view mode,
even if you left while the new terminal was still loading. If the same paired
plane switches between Wi-Fi and Tailscale addresses during reconnection, the
open terminal stays on screen and resumes after the last received output.
Leaving the screen disconnects the viewer; **End terminal** stops the running shell.
**Reopen** starts a new shell in the previous folder, not the original process.

Use **Compose** to type with an input method or review pasted text. **Paste**
does not add Enter. Check every line before confirming a multi-line paste: some
programs run commands at each line break. Losing control discards the draft.
**Copy output** opens a read-only snapshot of up to 500 recent screen rows;
long press to select and copy text, even while watching.

If the terminal display fails to start, tap **Retry** to load it again in view
mode. This does not start another shell. On Android, update **Android System
WebView** if the display still fails to load.

On HarmonyOS, update the app and use API 20 or later to open terminals. Earlier
versions can still use Direct conversations. If a terminal needs input, open it
from a supported device.

### Return to work

Open **Needs You** to see waiting requests. Tap a row to open the original
work. The Direct list shows each conversation's state, such as working,
waiting, completed or failed. To answer a request held by another device, take
control first. This does not interrupt the agent. The badge and list update
while the app is open; no system push service is required.

**Recent** opens the last terminal in this workspace for viewing. Wide
screens remember the sidebar preference. Returning to the list leaves the
shell running. Confirming close ends the shell; a new shell does not recover
an ended process. If the app warns that earlier output is missing, the buffer
is incomplete. **Search output** works on loaded lines even without control.
Use the arrows to step through matches, **Aa** for case and **Latest** to
return to the bottom. Search text is not sent to the shell.

## Assistant

The **Assistant** tab opens on your chat with the Tandemesh assistant, kept apart from direct
conversations and agent sessions. The clock button lists earlier chats, each named after its
first message; the pen button starts a new one. Set the assistant up first from the desktop or
web app (**Assistant** in the sidebar).

## Notifications

The bell at the top right of each tab opens the notification centre; its badge counts what is
unread, in every workspace. Notifications tell of work that is done; press one to open its task,
run, session or terminal. Those you have read are under **All**, up to the latest 200, and **Mark all
read** clears the rest. What waits on you is under **Needs you**.

## Machines and usage

**Settings** shows each machine with whether it is online and which agents are ready on it, and
the runs and tokens of the current workspace over the last 30 days. Both are read-only.

## Remove a phone

On the phone, **Settings → Unpair this device** deletes its token. On the desktop,
**Settings → Mobile devices → Revoke device** cuts the phone off at once; the app then shows
**Pairing is no longer valid** and offers to pair again. If you did not remove the phone, choose
**Retry** first: a different server at the plane's address on another network can answer like that.

The token is stored in the iOS Keychain, the Android Keystore or HarmonyOS secure storage.

## Limits

- The built-in Tailscale node runs only while the app is open, and not on Android yet.
- No push notifications yet: badges and approvals update only while the app is open. An approval
  waits 24 hours for you.
- The app does not configure Tandemesh. Platforms, machines and agents are set up on
  the desktop or in the web panel.
