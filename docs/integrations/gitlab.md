# GitLab

Works with GitLab.com and self-managed GitLab; for a self-managed server, set its address
under the connect dialog's advanced section.

- **OAuth**: the first time, the dialog walks you through registering an application under
  **User settings → Applications** (on GitLab.com,
  <https://gitlab.com/-/user_settings/applications>) with the `api` and `read_user` scopes.
- **Access token**: create a personal access token with the `api` scope and paste it.

Then pick the projects that sync into the current workspace. Tandemesh registers a signed
webhook on each project you bind when GitLab can reach your plane.

## Merge requests

Open merge requests are tasks, and automations can start on them, as
[on GitHub](github.md#pull-requests). Which closed ones are imported, the trigger's value, the
rules on forks and the folding under an issue are the same.
