# Slack

Slack receives approval cards and reminders in one channel.

1. **Connect**: authorize with OAuth (the dialog walks you through creating the Slack app the
   first time) or paste a bot token (`xoxb-…`).
2. **Channel**: paste the channel's link (channel name → **Copy link**) or ID, when
   connecting or later under **Edit**. Then type `/invite @Tandemesh` in that channel.
   Without a channel, nothing is posted.

## Approve right in Slack

To approve or deny on the card without a public address for Tandemesh:

1. The app created from the connect dialog already has Socket Mode and Interactivity on; for
   another app, turn both on.
2. Under **Basic Information → App-Level Tokens**, generate a token with the
   `connections:write` scope.
3. Paste it (`xapp-…`) under **Edit**.

The connection then shows **Card buttons live**. Without the token, the buttons open links to
Tandemesh instead.
