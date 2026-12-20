# Feishu Docs

Agents read Feishu (Lark) documents and wiki pages by their links, and cite them. Tandemesh
never writes to Feishu.

Feishu lets only a signed-in person search, so agents do not search Feishu: paste a document's
link into a task or a comment, or give it to the agent, and it is read.

1. In the Feishu developer console (<https://open.feishu.cn/app>, or
   <https://open.larksuite.com/app> for Lark), create a custom app.
2. Under **Permissions & Scopes**, add `docx:document:readonly` and `wiki:wiki:readonly`, and
   publish a version of the app.
3. Share each document, or each wiki space, with the app: the document's **Share** menu, or the
   wiki space's **Settings → Members**, then add the app.
4. Connect here with the app's **App ID** and **App Secret**. For Lark, or a private
   deployment, set the API base URL under advanced settings, such as
   `https://open.larksuite.com`.

New-style documents (docx) and wiki pages that hold one are read as text. Sheets, Bases and
older documents are not.
