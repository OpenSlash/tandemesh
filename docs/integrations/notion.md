# Notion

Agents search Notion and read the pages they cite. A Notion link pasted in a task or a comment
is read before the run starts. Tandemesh never writes to Notion.

- **OAuth**: the first time, the dialog walks you through creating a public integration
  (<https://www.notion.so/profile/integrations>). When you authorize, choose the pages it
  may read.
- **Integration secret**: create an internal integration there, paste its secret, and share
  the pages agents may read with it (page menu → **Connections**).
