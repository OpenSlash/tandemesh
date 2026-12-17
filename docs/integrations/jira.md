# Jira

Works with Jira Cloud.

- **OAuth**: the first time, the dialog walks you through creating an OAuth 2.0 app in the
  Atlassian developer console (<https://developer.atlassian.com/console/myapps/>).
- **Access token**: enter your Jira site URL, your account email and an API token created
  under your Atlassian account's **Security → API tokens**.

Then pick the projects that sync into the current workspace. Status changes use the
project's own workflow: Tandemesh picks an allowed transition to the state it is asked for.

Tandemesh registers a webhook for issue and comment events when Jira can reach your plane.
Jira may only allow this for an OAuth app; otherwise changes arrive with the regular sync
(every five minutes by default).

Jira's webhook registration cannot send a signing secret. If you enter a webhook secret
when connecting, configure the same secret on the Jira side; otherwise deliveries are
rejected when webhook secrets are required (the public profile requires one by default).
