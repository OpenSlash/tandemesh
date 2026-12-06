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
