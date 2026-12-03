# Where the plane runs

The plane holds your setup (workspaces, agents, integrations, automations, workflows, tasks) and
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
and use the plane computer's Tailscale address, or run the plane on a server.

## Move to another plane

**Settings → Plane → Move** switches this desktop to another plane. When you leave the plane on
this computer you can bring its data along:

- **Move this computer's data to the remote plane** copies the setup: workspaces, agents,
  integrations and their credentials, automations, workflows, skills and tasks.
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
- SQLite is the default. For teams, `docker compose --profile postgres up` and point
  `TANDEMESH_DB_PATH` at Postgres.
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
setting and [SECURITY.md](../SECURITY.md) before exposing anything.
