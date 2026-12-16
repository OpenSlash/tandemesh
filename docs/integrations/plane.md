# Plane

Works with Plane Cloud and self-hosted Plane.

1. Enter the address: `https://api.plane.so` for Plane Cloud, or your own server.
2. In Plane, create a personal access token under **Profile settings** (on older versions,
   the workspace's **Settings → API tokens**) and paste it.
3. Pick the workspace and projects that sync into the current workspace, and map Tandemesh's
   task states to the project's states.

Tandemesh registers a workspace webhook, scoped to the bound project, when Plane can reach
your plane. Comments Tandemesh writes carry a hidden marker, so they are not read back as new
instructions.

Plane generates the webhook signing secret and returns it only when the webhook is created;
Tandemesh stores it automatically during registration. If you register the webhook
manually, paste its secret when connecting.

To run an automation from a Plane work item comment, select the **Comment** trigger
and set the text the comment must contain, such as `/tandemesh`. Point the automation
at the connected Plane project and choose an agent or group.

Tandemesh checks for new comments during regular sync, including when the work item
itself has not changed. The default sync interval is five minutes. This works on a
local installation without an incoming webhook. When comment polling starts for a project, it imports existing comments without
starting runs. Editing an imported comment does not start a run.
