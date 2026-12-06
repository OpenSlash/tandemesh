# Integration plugins

Tandemesh can connect to platforms it does not ship with through plugins: separate programs
that the plane starts and talks to. A plugin adds a platform to **Integrations** like the
built-in ones, with its own connect form.

## Install a plugin

Put the plugin's executable in the plane's plugin directory and restart the plane (or the
desktop app). The directory is `plugins` next to the plane's database:

- **Desktop app on macOS:** `~/Library/Application Support/Tandemesh/plugins`
- **Desktop app on Windows:** `%APPDATA%\Tandemesh\plugins`
- **Server:** next to `TANDEMESH_DB_PATH`, or wherever `TANDEMESH_PLUGIN_DIR` points.

Every executable in the directory is started with the plane (on Windows, every `.exe`). The
plane's log says `plugin loaded` with the platform's ID, or why a plugin did not start. A
plugin whose platform ID is already taken is skipped. If a plugin stops, the plane starts it
again; its platform reports errors in the meantime.

## What a plugin can see

A plugin runs with the same rights as the plane, so install only plugins you trust. It
receives a connection's credentials with each request and does not see the database or other
connections. Webhooks and OAuth sign-in still arrive at the plane, which passes them on.

Approval cards from a chat plugin work like the built-in ones, including buttons that answer
over a long connection when the plugin holds one.

## Try one

The repository includes an example plugin that posts approval cards and reminders as JSON to
any HTTP endpoint:

```bash
go build -o ~/Library/Application\ Support/Tandemesh/plugins/webhook ./examples/webhook-plugin
```

After a restart, **Integrations** lists **Generic webhook** under chat platforms.

To write a plugin, see [CONTRIBUTING.md](../CONTRIBUTING.md#out-of-process-plugins).
