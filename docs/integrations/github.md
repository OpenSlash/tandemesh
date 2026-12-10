# GitHub

**Integrations → GitHub → Connect** offers three ways.

## GitHub App (recommended)

Tandemesh connects through a GitHub App you own.

1. The first time, click **Create on GitHub**. GitHub opens with the app filled in; confirm
   it. The app's keys are stored encrypted on your plane.
2. Choose your account or an organization and the repositories to install it on.
3. Back in Tandemesh, pick which of the installed repositories sync into the current
   workspace. Nothing is bound until you do; the rest can be picked from other workspaces
   later.

A bound repository syncs all its issues, open and closed; a closed issue's task shows as done,
or cancelled when it was closed as not planned. Pull requests are not tasks: they are linked to
the tasks they mention (see [Pull requests](#pull-requests)).

When a group works an issue, its lead judges what the issue is and labels it `bug`, `feature` or
`investigation` (GitHub creates a missing label). A read-only binding is never labelled.

When the group finishes, it comments once on the issue: an investigation's conclusion, or the
draft pull request with its report, or that it changed no code. A failed group and a plan waiting
for approval are not commented. Turn **Group results** off for a repository in the GitHub details
to stop these comments; they are also skipped when an automation already writes results back.

**Install on GitHub** adds more organizations or repositories. GitHub manages the app's
permissions and its tokens renew themselves. A plane that GitHub cannot reach (one on your
computer) syncs on a schedule instead of receiving webhooks.

Server deployments can configure the app with `TANDEMESH_GITHUB_APP_ID`,
`TANDEMESH_GITHUB_APP_SLUG`, `TANDEMESH_GITHUB_APP_PRIVATE_KEY` and
`TANDEMESH_GITHUB_APP_WEBHOOK_SECRET` instead.

## OAuth

OAuth links your own GitHub account rather than syncing repositories: Tandemesh then comments
as you and knows which issues are assigned to you. Once the GitHub App exists it signs you in
too; without it, the dialog walks you through registering an OAuth app. With the GitHub App,
link your account under **Link my GitHub account** in the GitHub details.

## Access token

Works everywhere, including GitHub Enterprise Server (set the API address under the advanced
section). Create a fine-grained token for the repositories to sync with **Issues** and **Pull
requests** read and write and **Contents** read, or a classic token with the `repo` scope, and
paste it.

## Pull requests

When a pull request is linked to a task, Tandemesh can comment the task link on it: turn on
**Backlink** for the repository in the GitHub details.
