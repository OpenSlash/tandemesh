# Gitea / Forgejo

Works with any Gitea or Forgejo server, including Codeberg.

1. Enter the server address, such as `https://codeberg.org`.
2. On the server, create a token under **Settings → Applications** and paste it. It needs read and
   write access to **issue** and **repository**, and read access to **user** and **organization**,
   which list the repositories you can pick.
3. Pick the repositories that sync into the current workspace.

Issues sync every five minutes by default. A plane with a public HTTPS address, or with
[Funnel](../integrations.md) on, can have new issues and comments arrive at once: open the
connection's details and choose **Advanced → Register webhook**. Tandemesh adds a signed webhook to
each repository you bound. By default these servers do not call private addresses; to
allow them, set this in the server's `app.ini`:

```ini
[webhook]
ALLOWED_HOST_LIST = private
```

## Branches and pull requests

The machine that runs an agent clones and pushes with its own Git sign-in, not with the token above.
Agents run without anyone to type a password, so save one there first: an SSH key, or a Git
credential helper. For a repository cloned over HTTP(S), sign in with your user name and a token.

Finished work opens as a draft pull request, through the server's API with the sign-in Git has saved
for that server. That token needs read and write access to **repository**. Gitea and Forgejo mark
a draft by its title, so it starts with `WIP:`; remove that when it is ready. For a
repository cloned over SSH, save a sign-in for the server's `https://` address as well. Without one
the branch is still pushed, and you open the pull request yourself.
