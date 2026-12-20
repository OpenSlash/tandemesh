# Notion

Agents search Notion and read the pages they cite. A Notion link pasted in a task or a comment
is read before the run starts.

- **OAuth**: the first time, the dialog walks you through creating a public integration
  (<https://www.notion.so/profile/integrations>). When you authorize, choose the pages it
  may read.
- **Integration secret**: create an internal integration there, paste its secret, and share
  the pages agents may read with it (page menu → **Connections**).

## Letting agents write

Agents write to Notion only where you say. Under **Integrations → Notion → Edit**, set **Where
agents write** to a page's link: agents create new pages under it, and may add sections at the
end of pages the integration can reach. They never change or remove what is already written.

Each write waits under **Needs you** until someone approves it, unless you turn on **Write
without asking**. The integration needs the **Insert content** capability (in its settings on
<https://www.notion.so/profile/integrations>), and the page must be shared with it.
