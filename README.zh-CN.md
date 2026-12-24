<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>在你自己的机器上运行编码 Agent，由团队已在用的工具驱动。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <b>简体中文</b> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="最新版本"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="多台机器上的工作汇入同一个任务列表；在手机上批准后，Agent 开始工作。" width="900">
</p>

完整影片，45 秒，有声音：

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

> 本文是 [English README](README.md) 的翻译，如有出入以英文版为准。文档目前只有英文版。

---

Tandemesh 是一个**本地优先的 Agent 执行平面**。它从 GitHub、Jira、Linear 等系统接收工作，交给运行在你机器上的 Claude Code、Codex、Gemini CLI 等编码 Agent，再把结果以评论和草稿 PR 的形式写回去。

你的任务系统始终是唯一的事实来源。Tandemesh 只保留一份本地投影用于调度，并记录工作是如何执行的：运行、事件、审批和产物。你的代码和凭据留在你掌控的机器上。

## 为什么选择 Tandemesh

- **本地优先。** Agent 运行在你的笔记本、工作站或构建机上，使用你的工具链和仓库，不需要托管沙箱。
- **自带 Agent。** 任何兼容 [ACP](https://agentclientprotocol.com) 的 Agent 都可以接入，包括 Claude Code、Codex、Gemini CLI、Cursor Agent、Qwen Code、OpenCode 和 DeepSeek。
- **人始终掌控。** 有风险的工具调用会等待审批，每次运行都有记录，Tandemesh 只开草稿 PR，从不合并。
- **融入现有流程。** 从 issue、评论和 webhook 触发运行；让一组 Agent 一起规划、执行和评审；在桌面端、网页或手机上跟进进度。
- **也可以直接和 Agent 对话。** 在电脑或手机上，打开任意一台机器上的会话或终端。

## 工作原理

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="团队工具里的 issue 和评论到达 plane，桌面端、网页和移动端都连接到 plane；plane 把运行派发给每台机器上的 agentd，由 agentd 启动编码 Agent。" width="900">
  </picture>
</p>

plane 负责调度和记录，从不执行 Agent 代码。每台机器运行 agentd，这是一个小型守护进程，负责工作区、Agent 进程、Git 和文件系统。

## 功能

- **来源与写回：** GitHub、GitLab、Gitea/Forgejo、Gitee、Jira、Linear、Notion、Outline、Slack、Outlook、飞书、飞书文档和 Plane；审批卡片和提醒还可以发到 Discord、Telegram、Microsoft Teams、钉钉和企业微信。更多平台可以作为独立程序接入（[插件](docs/plugins.md)）。参见[平台](docs/integrations.md)。
- **Agent：** 内置 ACP 后端、自定义 ACP 命令、ACP Registry 浏览器，以及托管安装（二进制、`npx`、`uvx`）。
- **直连：** 在任意已连接的机器上和 Agent 对话或打开终端，旁边就能查看文件夹里的文件和 Git 变更。终端可以分屏、命名，多个会话和终端可以用标签或列表切换（[指南](docs/machines.md#direct-conversations)）。
- **小组：** 多个 Agent 共同处理一个任务：一个负责规划，成员执行，另一个评审并退回修改，在你需要的环节由人确认。
- **验收：** 做完的任务等你验收，变更显示在最上方。可以标记完成，也可以退回让 Agent 继续修改；如果已有未关闭的 PR，新的变更会推送到这个 PR。
- **无人值守：** 按标签或关键词跳过工单，不启动 Agent；模型出错时，稍后自动重试。
- **隔离：** 每次运行使用独立的 Git worktree，结束后自动清理（agentd 需加 `-workspace`，桌面端默认开启）。
- **审批：** 敏感的工具调用会暂停，可以在任意客户端批准。
- **AI 工具：** [MCP 端点](docs/mcp.md)让 Claude Code、Codex 等助理可以设置工作区、Agent 和自动化，并推进任务。
- **远程访问：** plane 可以自己加入你的 [Tailscale](https://tailscale.com) 或 Headscale 网络，移动端也可以，都不需要安装 Tailscale 应用（[指南](docs/plane.md)）。
- **客户端：**
  - **网页**控制面板。
  - **桌面端**，支持 Windows 和 macOS，在本地运行全部组件，带托盘和开机自启。
  - **移动端**，支持 Android、iOS 和 HarmonyOS，随时跟进会话、查看 diff 和审批（[指南](docs/mobile.md)）。
- **存储：** SQLite，单个文件；也可以使用 PostgreSQL（见 [`.env.example`](.env.example)）。

## 快速开始

你需要 Go 1.27.4+、Node 20+ 和 pnpm，以及至少一个带 ACP 适配器的 Agent CLI（例如 Claude Code 加 `claude-agent-acp`）。

```bash
git clone https://github.com/OpenSlash/tandemesh.git
cd tandemesh

# 1. control plane on :8080
go run ./cmd/tandemesh-plane

# 2. second terminal: register this machine as an execution host
go run ./cmd/tandemesh-agentd -name dev-1 -runner acp -workdir ~/tandemesh-work -workspace

# 3. third terminal: web UI
cd web && pnpm install && pnpm dev
```

打开 <http://127.0.0.1:5173>，创建一个任务并指派给 Agent。

更想要一个应用就搞定？[桌面端](apps/desktop/README.md)会替你启动 plane 和守护进程。从 [Releases](https://github.com/OpenSlash/tandemesh/releases/latest) 下载：macOS（Apple 芯片和 Intel）用 `Tandemesh.dmg`，Windows 用 `Tandemesh-Setup-amd64.exe`。macOS 应用已经过 Apple 签名和公证。Windows 安装程序暂未进行代码签名，首次启动时 SmartScreen 可能会提示：选择**更多信息** → **仍要运行**。

之后应用会自动更新。

## AI 工具（MCP）

plane 在 `/api/v1/mcp` 提供 [Model Context Protocol](https://modelcontextprotocol.io) 服务，Claude Code、Codex 或其他助理可以用与你完全相同的权限替你设置 Tandemesh、推进工作。设置方法见 [AI 工具（MCP）](docs/mcp.md)。

## 文档

用户指南在 [`docs/`](docs/README.md)（英文）：[入门](docs/getting-started.md)、[plane 运行在哪里](docs/plane.md)、[平台](docs/integrations.md)、[机器](docs/machines.md)、[移动端](docs/mobile.md)、[插件](docs/plugins.md)、[AI 工具](docs/mcp.md)和[最佳实践](docs/best-practices.md)。

## 配置

常用设置（全部设置见 [`.env.example`](.env.example)）：

| 变量 | 默认值 | 用途 |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | HTTP 监听地址 |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | SQLite 文件 |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token`（仅限本机回环） | 机器注册时使用的令牌 |
| `TANDEMESH_MASTER_KEY` | 空（仅限本机回环） | 加密存储的凭据 |
| `TANDEMESH_LOCAL_TOKEN` | 空 | 浏览器和 API 请求需要 bearer 令牌 |
| `TANDEMESH_WORKSPACE` | `off` | 设为 `on` 时为每次运行准备一个 Git worktree |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | 仓库缓存和运行工作区 |

> **安全：** 让 plane 运行在本机回环或可信的私有网络（例如 Tailscale）上，不要直接暴露到公网。监听本机回环以外的地址时必须设置 `TANDEMESH_JOIN_TOKEN` 和 `TANDEMESH_MASTER_KEY`；之后每台机器在注册时会获得自己的令牌。参见[安全](docs/security.md)。

## 状态

Tandemesh 0.1 面向一个人在自己的一台或多台机器上运行 Agent。团队部署尚未就绪，1.0 之前 API 可能会变化。参见[路线图](ROADMAP.md)。

按照设计，Tandemesh **不包含**账号或席位管理、模型网关或计费，也不会自动合并。

## 参与贡献

欢迎贡献。环境搭建、检查、PR 流程和提交规范见 [CONTRIBUTING.md](CONTRIBUTING.md)，仓库边界见 [AGENTS.md](AGENTS.md)。报告 bug 和提出功能请求请使用 [issue 表单](https://github.com/OpenSlash/tandemesh/issues/new/choose)。参与本项目即表示你同意遵守 [行为准则](CODE_OF_CONDUCT.md)。

## 许可证

Tandemesh 采用 [Apache-2.0](LICENSE) 许可证。你可以使用、修改和分发它，包括商业用途和自托管部署，只需保留许可证和 [NOTICE](NOTICE)。
