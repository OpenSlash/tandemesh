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
  <a href="https://tandemesh.com/zh/">官网</a> ·
  <a href="https://tandemesh.com/zh/download/">下载</a>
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

Tandemesh 是一个**开源、自托管的编码 Agent 编排工具**。它把 GitHub、GitLab、Gitea、Jira、Linear 上的 issue 交给运行在你自己机器上的 Claude Code、Codex、Gemini CLI 等 Agent 处理。Agent 在各自独立的 Git worktree 里工作，执行你指定的命令前会先请你审批。结果以评论写回，Agent 组完成的工作会成为草稿 PR。Tandemesh 从不自动合并。

你的任务系统始终是唯一的事实来源。Tandemesh 只保留一份本地投影用于调度，并记录工作是如何执行的：运行、事件、审批和产物。Tandemesh 没有云端服务：Agent 在你掌控的机器上、在你自己的仓库里工作，代码只会发给 Agent 自己的模型服务商和你连接的服务。

## 在你已有的电脑上运行

用一条命令接入任意一台 macOS、Linux 或 Windows 电脑，然后从桌面应用、Web 面板或手机把任务派给它。Claude Code、Codex 等 Agent 就在那台电脑上运行，使用它自己的工具和登录状态。详见[机器](docs/machines.md)。

| | |
|---|---|
| **你的电脑** | macOS、Linux 和 Windows，一台或多台 |
| **Agent** | [内置 25 种](docs/machines.md)，如 Claude Code、Codex、Gemini CLI，也可接入其他支持 ACP 的 Agent |
| **从哪里开始** | issue、标签、评论，或手动发起 |
| **在哪里跟进** | 桌面、Web 或手机 |
| **结果** | 写回 issue 的评论，以及 Agent 组提交的草稿 PR |

## 它能做什么

### 在一个列表里看到所有工作

GitHub、Jira、Linear、GitLab 等系统的工单放在一起：每个任务由哪个 Agent 处理、在哪台机器上、哪些在等你，一目了然。

<p align="center">
  <img src="docs/images/tasks.webp" alt="任务列表，包含来自 Jira、GitHub、Linear 和 GitLab 的工单，以及各自的状态、机器和 Agent。" width="900">
</p>

### 验收 Agent 做完的工作

查看它做了什么，打开变更。没问题就标记完成；要修改就写下意见，同一个 Agent 会接着做。

<p align="center">
  <img src="docs/images/review.webp" alt="一个等待验收的任务，包含 Agent 的总结、变更的文件和任务属性。" width="900">
</p>

### 直接在任意机器上工作

在已连接的机器上打开终端或对话，旁边就是文件夹里的文件和 Git 变更。

<p align="center">
  <img src="docs/images/direct.webp" alt="在已连接的机器上运行测试的终端，旁边是文件列表和源文件。" width="900">
</p>

### 用手机审批

Agent 要执行敏感操作时会停下来询问，你在哪里都可以答复。

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="移动端询问是否批准 Agent 要执行的命令。" width="280">
</p>

## 为什么选择 Tandemesh

- **本地优先。** Agent 运行在你的笔记本、工作站或构建机上，使用你的工具链和仓库，不需要托管沙箱。
- **自带 Agent。** 任何兼容 [ACP](https://agentclientprotocol.com) 的 Agent 都可以接入，其中 25 种已内置，包括 Claude Code、Codex、Gemini CLI、Cursor Agent、Qwen Code、OpenCode、GitHub Copilot CLI 和 DeepSeek。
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
- **隔离：** 每次运行使用独立的 Git worktree，结束后自动清理。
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
go run ./cmd/tandemesh-agentd -name dev-1 -runner acp -workdir ~/tandemesh-work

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
| `TANDEMESH_WORKSPACE` | `on` | 为每次运行准备一个 Git worktree；设为 `off` 时，带仓库的任务会失败 |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | 仓库缓存和运行工作区 |

> **安全：** 让 plane 运行在本机回环或可信的私有网络（例如 Tailscale）上，不要直接暴露到公网。监听本机回环以外的地址时必须设置 `TANDEMESH_JOIN_TOKEN` 和 `TANDEMESH_MASTER_KEY`；之后每台机器在注册时会获得自己的令牌。参见[安全](docs/security.md)。

## 状态

Tandemesh 0.1 面向一个人在自己的一台或多台机器上运行 Agent。团队部署尚未就绪，1.0 之前 API 可能会变化。参见[路线图](ROADMAP.md)。

按照设计，Tandemesh **不包含**账号或席位管理、模型网关或计费，也不会自动合并。

## 名字的含义

**Tandemesh = tandem + mesh**，两个词共用中间的 *m*。

- **Tandem：串联，协同。** 前后相连，共同工作。人和 Agent 连在同一件事上：有的规划，有的执行，有的评审，最后由人决定。
- **Mesh：网状结构。** 节点彼此相连，工作分散在各处，而不是集中在一个地方。你的笔记本、工作站和构建机就是节点，Agent 在每台机器上运行，紧挨着你的代码。

合起来就是**协同网络**，一个网状协作系统：Mesh 把机器和 Agent 连起来，Tandem 让它们一起工作。

## 参与贡献

欢迎贡献。环境搭建、检查、PR 流程和提交规范见 [CONTRIBUTING.md](CONTRIBUTING.md)，仓库边界见 [AGENTS.md](AGENTS.md)。报告 bug 和提出功能请求请使用 [issue 表单](https://github.com/OpenSlash/tandemesh/issues/new/choose)。参与本项目即表示你同意遵守 [行为准则](CODE_OF_CONDUCT.md)。

## 许可证

Tandemesh 采用 [Apache-2.0](LICENSE) 许可证。你可以使用、修改和分发它，包括商业用途和自托管部署，只需保留许可证和 [NOTICE](NOTICE)。
