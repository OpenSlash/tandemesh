# Gitea / Forgejo

Works with any Gitea or Forgejo server, including Codeberg.

1. Enter the server address, such as `https://codeberg.org`.
2. On the server, create a token under **Settings → Applications** with read and write access
   to issues and repositories, and paste it.
3. Pick the repositories that sync into the current workspace.

Tandemesh registers a signed webhook on each repository you bind, so new issues and comments
arrive at once when the server can reach your plane.
