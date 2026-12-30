<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>在你自己的機器上執行編碼 Agent，由團隊已在使用的工具驅動。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <b>繁體中文</b> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a>
</p>

<p align="center">
  <a href="https://tandemesh.com/zh-hant/">官網</a> ·
  <a href="https://tandemesh.com/zh-hant/download/">下載</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="最新版本"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="多台機器上的工作匯入同一個任務清單；在手機上核准後，Agent 開始工作。" width="900">
</p>

完整影片，45 秒，有聲音：

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

> 本文是 [English README](README.md) 的翻譯，如有出入以英文版為準。文件目前只有英文版。

---

Tandemesh 是一個**開源、自架的編碼 Agent 編排工具**。它把 GitHub、GitLab、Gitea、Jira、Linear 上的 issue 交給在你自己機器上執行的 Claude Code、Codex、Gemini CLI 等 Agent 處理。Agent 在各自獨立的 Git worktree 裡工作，執行你指定的指令前會先請你核准。結果以留言寫回，Agent 群組完成的工作會成為草稿 PR。Tandemesh 從不自動合併。

你的任務系統始終是唯一的事實來源。Tandemesh 只保留一份本機投影用於排程，並記錄工作是如何執行的：執行、事件、核准和產出物。Tandemesh 沒有雲端服務：Agent 在你掌控的機器上、在你自己的儲存庫裡工作，程式碼只會傳給 Agent 自己的模型服務商和你連接的服務。

## 在你現有的電腦上執行

用一條指令接入任何一台 macOS、Linux 或 Windows 電腦，然後從桌面應用程式、Web 面板或手機把任務派給它。Claude Code、Codex 等 Agent 就在那台電腦上執行，使用它自己的工具和登入狀態。詳見[機器](docs/machines.md)。

| | |
|---|---|
| **你的電腦** | macOS、Linux 和 Windows，一台或多台 |
| **Agent** | [內建 19 種](docs/machines.md)，如 Claude Code、Codex、Gemini CLI，也可接入其他支援 ACP 的 Agent |
| **從哪裡開始** | issue、標籤、留言，或手動啟動 |
| **在哪裡跟進** | 桌面、Web 或手機 |
| **結果** | 寫回 issue 的留言，以及 Agent 群組提交的草稿 PR |

## 它能做什麼

### 在一個清單裡看到所有工作

GitHub、Jira、Linear、GitLab 等系統的工單放在一起：每個任務由哪個 Agent 處理、在哪台機器上、哪些在等你，一目瞭然。

<p align="center">
  <img src="docs/images/tasks.webp" alt="任務清單，包含來自 Jira、GitHub、Linear 和 GitLab 的工單，以及各自的狀態、機器和 Agent。" width="900">
</p>

### 驗收 Agent 完成的工作

查看它做了什麼，開啟變更。沒問題就標記完成；要修改就寫下意見，同一個 Agent 會接著做。

<p align="center">
  <img src="docs/images/review.webp" alt="一個等待驗收的任務，包含 Agent 的總結、變更的檔案和任務屬性。" width="900">
</p>

### 直接在任何機器上工作

在已連線的機器上開啟終端或對話，旁邊就是資料夾裡的檔案和 Git 變更。

<p align="center">
  <img src="docs/images/direct.webp" alt="在已連線的機器上執行測試的終端，旁邊是檔案清單和原始檔。" width="900">
</p>

### 用手機核准

Agent 要執行敏感操作時會停下來詢問，你在哪裡都可以答覆。

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="行動版詢問是否核准 Agent 要執行的指令。" width="280">
</p>

## 為什麼選擇 Tandemesh

- **本機優先。** Agent 在你的筆電、工作站或建置機上執行，使用你的工具鏈和儲存庫，不需要託管沙箱。
- **自備 Agent。** 任何相容 [ACP](https://agentclientprotocol.com) 的 Agent 都可以接入，其中 19 種已內建，包括 Claude Code、Codex、Gemini CLI、Cursor Agent、Qwen Code、OpenCode、GitHub Copilot CLI 和 DeepSeek。
- **人始終掌控。** 有風險的工具呼叫會等待核准，每次執行都有記錄，Tandemesh 只開草稿 PR，從不合併。
- **融入現有流程。** 從 issue、留言和 webhook 觸發執行；讓一組 Agent 一起規劃、執行和評審；在桌面版、網頁或手機上追蹤進度。
- **也可以直接和 Agent 對話。** 在電腦或手機上，開啟任何一台機器上的對話或終端。

## 運作方式

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="團隊工具裡的 issue 和留言到達 plane，桌面版、網頁和行動版都連線到 plane；plane 把執行派送給每台機器上的 agentd，由 agentd 啟動編碼 Agent。" width="900">
  </picture>
</p>

plane 負責排程和記錄，從不執行 Agent 程式碼。每台機器執行 agentd，這是一個小型常駐程式，負責工作區、Agent 程序、Git 和檔案系統。

## 功能

- **來源與寫回：** GitHub、GitLab、Gitea/Forgejo、Gitee、Jira、Linear、Notion、Outline、Slack、Outlook、飛書、飛書文件和 Plane；核准卡片和提醒還可以發到 Discord、Telegram、Microsoft Teams、釘釘和企業微信。更多平台可以作為獨立程式接入（[外掛](docs/plugins.md)）。參見[平台](docs/integrations.md)。
- **Agent：** 內建 ACP 後端、自訂 ACP 指令、ACP Registry 瀏覽器，以及託管安裝（二進位檔、`npx`、`uvx`）。
- **直連：** 在任何已連線的機器上和 Agent 對話或開啟終端，旁邊就能檢視資料夾裡的檔案和 Git 變更。終端可以分割畫面、命名，多個對話和終端可以用分頁或清單切換（[指南](docs/machines.md#direct-conversations)）。
- **小組：** 多個 Agent 共同處理一個任務：一個負責規劃，成員執行，另一個評審並退回修改，在你需要的環節由人確認。
- **驗收：** 完成的任務等你驗收，變更顯示在最上方。可以標記完成，也可以退回讓 Agent 繼續修改；如果已有未關閉的 PR，新的變更會推送到這個 PR。
- **無人值守：** 依標籤或關鍵字跳過工單，不啟動 Agent；模型出錯時，稍後自動重試。
- **隔離：** 每次執行使用獨立的 Git worktree，結束後自動清理。
- **核准：** 敏感的工具呼叫會暫停，可以在任何用戶端核准。
- **AI 工具：** [MCP 端點](docs/mcp.md)讓 Claude Code、Codex 等助理可以設定工作區、Agent 和自動化，並推進任務。
- **遠端存取：** plane 可以自己加入你的 [Tailscale](https://tailscale.com) 或 Headscale 網路，行動版也可以，都不需要安裝 Tailscale 應用程式（[指南](docs/plane.md)）。
- **用戶端：**
  - **網頁**控制台。
  - **桌面版**，支援 Windows 和 macOS，在本機執行全部元件，附系統匣圖示和開機自動啟動。
  - **行動版**，支援 Android、iOS 和 HarmonyOS，隨時追蹤工作階段、檢視 diff 和核准（[指南](docs/mobile.md)）。
- **儲存：** SQLite，單一檔案；也可以使用 PostgreSQL（見 [`.env.example`](.env.example)）。

## 快速開始

你需要 Go 1.27.4+、Node 20+ 和 pnpm，以及至少一個附 ACP 轉接器的 Agent CLI（例如 Claude Code 搭配 `claude-agent-acp`）。

```bash
git clone https://github.com/OpenSlash/tandemesh.git
cd tandemesh

# 1. control plane on :8080
go run ./cmd/tandemesh-plane

# 2. second terminal: register this machine as an execution host
go run ./cmd/tandemesh-agentd -name dev-1 -runner acp -workdir ~/tandemesh-work

# 3. third terminal: web UI
cd web && pnpm install && pnpm dev
```

開啟 <http://127.0.0.1:5173>，建立一個任務並指派給 Agent。

想用一個應用程式就搞定？[桌面版](apps/desktop/README.md)會替你啟動 plane 和常駐程式。從 [Releases](https://github.com/OpenSlash/tandemesh/releases/latest) 下載：macOS（Apple 晶片和 Intel）用 `Tandemesh.dmg`，Windows 用 `Tandemesh-Setup-amd64.exe`。macOS 應用程式已經過 Apple 簽署和公證。Windows 安裝程式尚未進行程式碼簽署，第一次啟動時 SmartScreen 可能會警告：選擇**其他資訊** → **仍要執行**。

之後應用程式會自動更新。

## AI 工具（MCP）

plane 在 `/api/v1/mcp` 提供 [Model Context Protocol](https://modelcontextprotocol.io) 服務，Claude Code、Codex 或其他助理可以用和你完全相同的權限替你設定 Tandemesh、推進工作。設定方法見 [AI 工具（MCP）](docs/mcp.md)。

## 文件

使用指南在 [`docs/`](docs/README.md)（英文）：[入門](docs/getting-started.md)、[plane 在哪裡執行](docs/plane.md)、[平台](docs/integrations.md)、[機器](docs/machines.md)、[行動版](docs/mobile.md)、[外掛](docs/plugins.md)、[AI 工具](docs/mcp.md)和[最佳實務](docs/best-practices.md)。

## 設定

常用設定（全部設定見 [`.env.example`](.env.example)）：

| 變數 | 預設值 | 用途 |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | HTTP 監聽位址 |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | SQLite 檔案 |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token`（僅限本機迴路） | 機器註冊時使用的權杖 |
| `TANDEMESH_MASTER_KEY` | 空（僅限本機迴路） | 加密儲存的憑證 |
| `TANDEMESH_LOCAL_TOKEN` | 空 | 瀏覽器和 API 請求需要 bearer 權杖 |
| `TANDEMESH_WORKSPACE` | `on` | 為每次執行準備一個 Git worktree；設為 `off` 時，帶有儲存庫的任務會失敗 |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | 儲存庫快取和執行工作區 |

> **安全性：** 讓 plane 在本機迴路或可信任的私人網路（例如 Tailscale）上執行，不要直接暴露在網際網路上。監聽本機迴路以外的位址時必須設定 `TANDEMESH_JOIN_TOKEN` 和 `TANDEMESH_MASTER_KEY`；之後每台機器在註冊時會取得自己的權杖。參見[安全性](docs/security.md)。

## 狀態

Tandemesh 0.1 適用於一個人在自己的一台或多台機器上執行 Agent。團隊部署尚未就緒，1.0 之前 API 可能會變動。參見[路線圖](ROADMAP.md)。

依照設計，Tandemesh **不包含**帳號或席次管理、模型閘道或計費，也不會自動合併。

## 名字的含義

**Tandemesh = tandem + mesh**，兩個詞共用中間的 *m*。

- **Tandem：串聯，協同。** 前後相連，共同工作。人和 Agent 連在同一件事上：有的規劃，有的執行，有的評審，最後由人決定。
- **Mesh：網狀結構。** 節點彼此相連，工作分散在各處，而不是集中在一個地方。你的筆電、工作站和建置機就是節點，Agent 在每台機器上執行，緊鄰你的程式碼。

合起來就是**協同網路**，一個網狀協作系統：Mesh 把機器和 Agent 連起來，Tandem 讓它們一起工作。

## 參與貢獻

歡迎貢獻。環境設定、檢查、PR 流程和提交規範見 [CONTRIBUTING.md](CONTRIBUTING.md)，儲存庫邊界見 [AGENTS.md](AGENTS.md)。回報 bug 和提出功能請求請使用 [issue 表單](https://github.com/OpenSlash/tandemesh/issues/new/choose)。參與本專案即表示你同意遵守 [行為準則](CODE_OF_CONDUCT.md)。

## 授權

Tandemesh 採用 [Apache-2.0](LICENSE) 授權。你可以使用、修改和散布它，包括商業用途和自行架設的部署，只需保留授權條款和 [NOTICE](NOTICE)。
