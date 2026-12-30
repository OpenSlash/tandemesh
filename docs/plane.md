# Where the plane runs

The plane holds your setup (workspaces, agents, integrations, automations, tasks) and
the run history. Machines connect to it; they never need to reach each other.

| Option | Good for | Machines reach it over |
|---|---|---|
| **On this computer** (desktop app) | one person, offline use | your LAN or Tailscale |
| **Remote plane** on a LAN server | a home lab or office | the LAN or Tailscale |
| **Remote plane** in the cloud | machines on different networks, teams | the internet, over HTTPS |

## Use the plane on your computer from other desktops

On the computer that runs the plane, open **Settings → Plane**. **Let other desktops use this
plane** shows the addresses other machines can use and the access token.

On the other computer, choose **Remote plane** (on first launch, or under **Settings → Plane**)
and enter one of those addresses with the access token. Both desktops then work on the same
tasks, and each joins as its own machine.

If the computers are not on the same network, put them on [Tailscale](https://tailscale.com)
and use the plane computer's Tailscale address, let the plane join your tailnet itself (below),
or run the plane on a server.

## Reach the plane over Tailscale without the Tailscale app

The plane can join your tailnet as its own device. Nothing is installed on the computer, it does
not touch the system VPN, and it works next to the Tailscale app or another VPN.

1. In the desktop app, open **Settings → Plane** and under **Tailscale (built in)** choose
   **Turn on** (fill in a Headscale address first if you use one). The plane restarts and from
   then on listens only on this computer and the tailnet, not the LAN; `TANDEMESH_LAN=1` keeps
   the LAN too. On a server, start the plane with `TANDEMESH_TAILSCALE=on`; it also needs
   `TANDEMESH_JOIN_TOKEN` and `TANDEMESH_MASTER_KEY`, like any plane others can reach.
2. In **Settings → Plane**, under **Tailscale (built in)** choose **Sign in to Tailscale**
   and approve the device. On a server, set `TANDEMESH_TAILSCALE_AUTHKEY` instead.
3. The card shows the plane's tailnet addresses. Phones paired from now on get them too.

The card also shows the account the node is signed in to. **Sign out** takes it off that
account and shows a new sign-in link, for moving the plane to another tailnet. While Tailscale
is off you can change the control server and the **Hostname**, which names the device and its
tailnet address.

The plane answers on port 80 of its tailnet address, with the same token or password as
anywhere else. WireGuard already encrypts the traffic.

| Variable | Effect |
|---|---|
| `TANDEMESH_TAILSCALE_HOSTNAME` | device name; default `tandemesh-<computer name>` |
| `TANDEMESH_TAILSCALE_DIR` | node key and state; default `tailscale/` next to the database. Keep it private |
| `TANDEMESH_TAILSCALE_AUTHKEY` | join without a browser |
| `TANDEMESH_TAILSCALE_CONTROL_URL` | use [Headscale](https://headscale.net) or another control server |
| `TANDEMESH_TAILSCALE_FUNNEL_GUESTS=on` | open the guest API to the internet |
| `TANDEMESH_TAILSCALE_HTTPS=on` | HTTPS on port 443 with a tailnet certificate. Turn on HTTPS certificates in your tailnet first; the certificate puts the device name in public Certificate Transparency logs |

The node does not send logs to Tailscale.

### Let guests in over the internet

**Let guests join over the internet** in the same card gives the plane a public
`https://<name>.<tailnet>.ts.net` address through [Tailscale Funnel](https://tailscale.com/kb/1223/funnel),
for people you [invited to a workspace](getting-started.md). On a server, set
`TANDEMESH_TAILSCALE_FUNNEL_GUESTS=on`.

- Only the guest API answers there, and every request needs an invitation or a guest's credential.
  The console, the rest of the API and your own token do not work at that address.
- One address on the internet can make 300 requests a minute.
- Tailscale relays the traffic but cannot read it: HTTPS ends at your plane.
- The certificate puts the device name in public Certificate Transparency logs. Change the
  **Hostname** first if it should not be known.
- It works while the computer that runs the plane is on. Headscale does not offer Funnel.

### Join it from another desktop

A desktop on another network can reach that plane through a built-in node of its own, also
without the Tailscale app:

1. Choose **Remote plane** (on first launch, or under **Settings → Plane → Move**) and tick
   **Connect through built-in Tailscale**. Fill in the Headscale address first if the plane uses
   one.
2. Choose **Sign in to Tailscale** and approve the device in the same tailnet as the plane.
3. Enter the plane's `http://` tailnet address from its **Settings → Plane** page and its access
   token, then **Test connection** and **Switch**.

The desktop and its agentd share the node, so the computer is one device on the tailnet, named
`tandemesh-<computer name>`. Its state stays in `tailscale-remote/` in the app's data folder.
Only `http://` addresses work here; WireGuard already encrypts the traffic.

## Move to another plane

**Settings → Plane → Move** switches this desktop to another plane. When you leave the plane on
this computer you can bring its data along:

- **Move this computer's data to the remote plane** copies the setup: workspaces, agents,
  integrations and their credentials, automations, skills and tasks.
- **Include run and conversation history** also copies runs, sessions and conversations.

Things to know:

- Credentials leave encrypted with a one-off key and are encrypted again with the remote plane's
  own key.
- Rows that already exist on the remote plane are kept as they are, so moving twice is harmless.
- Machines are not copied: each machine joins the new plane itself (this computer does so
  automatically).
- The remote plane must run the same Tandemesh version or newer.

## Run a plane on a server

`deploy/` has a Dockerfile and a Compose file:

```bash
cd deploy
TANDEMESH_JOIN_TOKEN=$(openssl rand -hex 24) \
TANDEMESH_MASTER_KEY=$(openssl rand -hex 32) \
docker compose up -d
```

- `TANDEMESH_JOIN_TOKEN` lets machines join; `TANDEMESH_MASTER_KEY` encrypts stored
  credentials. Keep both secret and keep the master key: credentials cannot be read without it.
- `TANDEMESH_LOCAL_TOKEN` makes every browser and API request carry that token as a bearer
  token. Desktops connect with it as the credential.

Keep a plane on a private network (LAN, VPN, Tailscale). To put one on the internet, use the
public profile, which requires a password and HTTPS:

```bash
TANDEMESH_PROFILE=public
TANDEMESH_AUTH=basic
TANDEMESH_ADMIN_PASSWORD=<a long password>
TANDEMESH_PUBLIC_URL=https://tandemesh.example.com
```

Desktops connect to it with the admin password. See [`.env.example`](../.env.example) for every
setting and [Security](security.md) before exposing anything.

## How much the plane keeps

The plane records what each run's agent did, and that adds up. Two things are tidied on their own:
the content of received webhooks is dropped after seven days, and output that was streamed in small
pieces is joined a day after a run ends, without losing text.

To delete more, open **Settings → Plane → Storage** and choose 30, 90 or 180 days under **Delete
details of old runs**. It is off at first. Before you confirm, you see how many runs it affects now.

- **Deleted:** the agent's messages along the way, thoughts, plans, tool calls, their output and the
  diff. This cannot be undone. Changes that were pushed are still on your Git host.
- **Kept:** the run with its prompt, status, milestones and token usage, the final reply, what people
  wrote, questions, approvals with the commands they were for, and the audit log.
- **Skipped:** runs that wait for you, the latest run of a task that is still open, and runs whose
  session was used within the chosen time.
- **Not touched:** Direct chats, terminals, tasks, and anything on your platforms.

A SQLite database reuses the space that becomes free, but its file stays as large as it was.
**Compact database** gives the space back to the disk. The plane does not respond until that is
done, and the disk needs room for a second copy of the database. PostgreSQL does this on its own,
so the button is not shown there.

## System alerts

While its window is not in front, the desktop app tells you through the system's own notifications
what needs you, in every workspace: an approval, a question, a plan to approve, a program waiting in
a terminal, or work that failed. The window can be closed as long as the app runs in the tray. Click
an alert to open what it is about. On macOS and Linux an alert goes away once the matter is dealt with.
The app's icon shows how many items **Needs you** holds, on macOS and Windows.

**Settings → General → System alerts** turns this off, and has three more switches:

- **Sound** (on): one sound for alerts that need you or report a failure.
- **Also when work is done** (off): a finished task, a group's result, or an answer in **Direct**.
  These make no sound.
- **Show titles** (off): alerts say only what kind of thing happened, since they can appear on a
  locked screen. With this on they name the task, question or command too.

macOS asks once whether Tandemesh may send notifications. If you refused, allow it in
**System Settings → Notifications**. Focus and Do Not Disturb apply as for any app.

In a browser, **System alerts** uses the browser's notifications, only for what needs you, and only
while the page is open.

## Start at login and logs

**Settings → General → Start at login** opens the desktop app when you sign in to the computer, so
its agents can take work without you opening it. The tray menu has the same switch.

**Settings → About → Open log folder** shows what the app, its plane and its agentd wrote. The log
starts afresh once it passes 10 MB, keeping one earlier file.
