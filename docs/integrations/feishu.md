# Feishu

Feishu (Lark) receives approval cards and reminders, through an app bot or a custom bot.

## App bot (recommended)

An app bot's cards can be approved in place and updated with the outcome.

1. In the Feishu developer console, create a custom app with the bot capability and add the
   bot to the group.
2. Enter the app's **App ID** and **App Secret** and the group's **Chat ID** (`oc_…`).
3. For Approve and Deny to work in Feishu: under **Events & Callbacks → Callback
   configuration**, choose to receive callbacks through a persistent connection and add
   `card.action.trigger`. Save this after connecting in Tandemesh, because Feishu checks that
   the connection is up.

The connection then shows **Card buttons live**.

## Custom bot

In the group, add a custom bot and paste its webhook address. Its buttons open links to
Tandemesh, which work only where your browser can reach it, and its cards are not updated.
