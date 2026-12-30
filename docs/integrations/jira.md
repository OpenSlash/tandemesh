# Jira

Works with Jira Cloud.

- **OAuth**: the first time, the dialog walks you through creating an OAuth 2.0 app in the
  Atlassian developer console (<https://developer.atlassian.com/console/myapps/>).
  Under the app's **Permissions**, add the **Jira API** with the scopes `read:jira-work`,
  `write:jira-work` and `read:jira-user`. When Atlassian asks which site to share, pick the one
  whose address you entered.
- **Access token**: enter your Jira site URL, your account email and an API token created
  under your Atlassian account's **Security → API tokens**.

Your whole Jira site then syncs into the current workspace: the unresolved issues assigned to
you, in every project. Issues have no repository of their own, so name one when you start an
agent, or set a working directory for the workspace.

Status changes use the project's own workflow: Tandemesh picks an allowed transition to the state
it is asked for. To send them to Jira, open **Workspace settings** from the workspace menu,
choose **Status mapping** beside the project and turn on **Write status changes back to the platform**. If your projects
use different workflows, choose the Jira state for each status there.

Tandemesh registers a webhook for issue and comment events when Jira can reach your plane.
Jira may only allow this for an OAuth app; otherwise changes arrive with the regular sync
(every five minutes by default).

Jira's webhook registration cannot send a signing secret. If you enter a webhook secret
when connecting, configure the same secret on the Jira side; otherwise deliveries are
rejected when webhook secrets are required (the public profile requires one by default).

Descriptions and comments are converted between Jira's formatting and Markdown in both
directions: headings, lists, bold text, links, code, quotes and tables.
