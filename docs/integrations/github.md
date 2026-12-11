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
or cancelled when it was closed as not planned. Open pull requests are tasks too (see
[Pull requests](#pull-requests)).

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

Each open pull request of a bound repository is a task, listed with its issues; the **Type**
filter on the Tasks page shows one or the other. It follows GitHub: merged is done, closed
without merging is cancelled. Changing its status in Tandemesh never closes or merges it there.
Pull requests closed before the repository was bound are not imported; one opened and merged since
is, however quickly, and so is an older one that starts an automation. The 100 most recently
updated are watched.

A pull request for another task is its subtask, folded under it in the list: the task whose run
made the branch, or else the only issue it mentions. Set another parent on the task's page.

New pull requests start no agent, whatever the assignment rules say; assign them yourself, or
[run an agent on pull requests](#run-an-agent-on-pull-requests).

Work on a pull request happens on its own branch. Say what to do when you start it, such as "fix
the failing test"; without that the agent reviews it and changes nothing. A group's changes are
pushed to the same pull request when it finishes, and its report is commented there; a single agent
pushes its own. Pull requests from forks, and closed ones, are only read: nothing is pushed.

### Merge

An open pull request's task shows whether it can be merged: conflicts, checks and reviews. **Ask
the agent to check** has the assigned agent, or the group's reviewer, read the change, run the
tests and say whether it is ready. **Merge** asks you to confirm, and names the automations it
will start, such as a deployment. A draft is marked ready first. Agents cannot merge through
Tandemesh; what GitHub requires of a merge still applies. Merging uses your own GitHub account when
you connected one, and the repository's connection otherwise, which needs write access.

When a pull request is linked to a task, Tandemesh can comment the task link on it: turn on
**Backlink** for the repository in the GitHub details.

### Run an agent on pull requests

An event automation with the trigger **Pull request** starts its agent on the pull
requests of a bound repository: when one opens, for each push to it, and when it is merged. The
agent is told the repository, number, head commit and merge commit. **Pull request merged** waits for the merge; use it to deploy. The other triggers, **Any
event** included, are about issues.

**Value** narrows it: comma-separated words, such as `deploy, 部署`. A pull request counts when one
of them is its label or a whole word in its title; adding the label later counts too. Empty means
every pull request.

- Each commit starts one run. Reverting a label and adding it again does not start another.
- Pull requests already there when the automation first sees the repository, or that change while
  it is off, start nothing until their next push or merge. Changing the value starts over.
- Drafts, pull requests closed without merging, and pull requests from forks whose author is not a
  member or collaborator never start one.
- A plane that GitHub cannot reach checks once a minute.
