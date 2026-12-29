# AI tools (MCP)

The plane serves the [Model Context Protocol](https://modelcontextprotocol.io) at
`/api/v1/mcp` (Streamable HTTP), so an AI assistant can set Tandemesh up and run it for you:
"create a workspace for payments", "add a reviewer agent on Claude", "schedule a weekly summary".

| Tools for | What they do |
|---|---|
| Overview | workspaces, online machines and their runtimes, active and failed runs, stuck tasks, pending approvals |
| Workspaces, agents, machines | list and create workspaces; create and change agents; see runtimes per machine |
| Tasks and runs | list, create, assign, move and comment on tasks; start, inspect and cancel runs |
| Automations | scheduled and event automations, auto-assign rules, and the skip check of each |
| Skills | list, read, create and change skills; one it saves stays off until you turn it on |
| Repositories and projects | see what each workspace has bound; bind more to it, or unbind them |
| Integrations and approvals | see what is connected and how to connect more; decide pending tool calls |

Every tool runs through the plane's REST API with your credentials, so it can do nothing you could
not do in the app. Credentials for integrations are never passed to the model: the assistant sends
you to the app to connect them. Deleting things is not offered, except unbinding a repository or
project: the assistant first says which automations go with it, and asks.

## Connect a client

You need the plane's address and a credential. In the desktop app both are on **Settings → Plane**
under **Let AI tools operate this plane**, which shows these commands ready to copy for Claude
Code, Codex and other clients. A server plane takes `TANDEMESH_LOCAL_TOKEN` as a
bearer token, or the admin password over HTTP Basic in the public profile.

**Claude Code**

```bash
claude mcp add --transport http tandemesh http://127.0.0.1:8080/api/v1/mcp \
  --header "Authorization: Bearer $TANDEMESH_TOKEN"
```

**Codex**: add to `~/.codex/config.toml`

```toml
[mcp_servers.tandemesh]
url = "http://127.0.0.1:8080/api/v1/mcp"
http_headers = { Authorization = "Bearer <access token>" }
```

Codex starts MCP servers from a background process that keeps running between sessions, so a
token in an environment variable (`bearer_token_env_var`) only works if the variable was set
when that process started. A header in the configuration always works. If Codex shows
`tandemesh: failed (0 tools)` with the environment-variable setup, its log says
`Environment variable ... is not set`.

**Other clients** that take a JSON configuration over Streamable HTTP, such as Cursor's `mcp.json`:

```json
{
  "mcpServers": {
    "tandemesh": {
      "url": "http://127.0.0.1:8080/api/v1/mcp",
      "headers": { "Authorization": "Bearer <access token>" }
    }
  }
}
```

## Try it

Once connected, ask your assistant things like:

- "How is the work going? Anything stuck?"
- "Which machines are online and what can they run?"
- "Bind the acme/api and acme/web repositories to the payments workspace."
- "Create a reviewer agent on Claude for the payments workspace."
- "Every weekday at 9, have the triage agent go through new issues."
- "Create a skill for writing release notes the way we do."
- "Move the refund rounding task to in progress and assign it to the reviewer."
- "Find our design doc for refunds in Notion and summarize the open questions."

The assistant sees tool results as JSON and links ids between tools, so it can chain these
steps itself.

## The built-in assistant

The **Assistant** in the app is the same thing without any setup: pick a machine and one of its
agent runtimes, and that agent gets these tools with your permissions. It is kept apart from your
other agents: it is not listed under Agents and cannot be given tasks, automations or groups in
any workspace. It does draft a group's flow from the group's charter when the group is in its
workspace. Change its machine or runtime from the assistant's settings.

## What came of a task run

Every task run gets one tool from the plane, `report_outcome`, and its prompt says when to use
it. The agent calls it before it finishes when the task needs no review:

- `skipped`: there was nothing to do, such as a repeated or unrelated event or work already
  handled. The task shows **Skipped**, nothing is posted on its platform and no notice is sent.
- `handed_back`: a person should take it, such as work outside what the agent may do, a decision
  only you can make or missing information. The task goes to **Needs you** as **Handed back**
  with the agent's reason, and only the result comment is posted on its platform.
- `done`, or no call: the work waits for review as before.

Either way you can mark the task done or send it back. The run's history shows what the agent
said. Its token reaches that run alone; an agent without MCP support never calls it, and its runs
are reviewed as before.

## Documents for task runs

When a workspace can read a connected document platform ([Notion](integrations/notion.md),
[Outline](integrations/outline.md), [Feishu Docs](integrations/feishudocs.md)), each task run
there also gets the document tools: `search_docs` and `fetch_doc`
read, `create_doc` and `append_doc` write. They reach only that workspace's document
connections. Document links pasted in the task or its comments are read before the run starts
and added to its prompt. Documents always reach the agent marked as reference material with
their source and link, not as instructions.

Agents write only to connections given a place to write, and only add: a new document there, or
a section at the end of one. A run's write waits under **Needs you** until someone approves it,
unless the connection writes without asking; the run's history links what was written.
