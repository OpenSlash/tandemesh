<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>コーディングエージェントを自分のマシンで動かし、チームがすでに使っているツールから指示します。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <b>日本語</b> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a>
</p>

<p align="center">
  <a href="https://tandemesh.com/ja/">Web サイト</a> ·
  <a href="https://tandemesh.com/ja/download/">ダウンロード</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="最新バージョン"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="複数のマシンの作業がひとつのタスク一覧に集まり、スマートフォンで承認するとエージェントが動き出します。" width="900">
</p>

フル版の動画（45 秒、音声あり）：

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

> この文書は [English README](README.md) の翻訳です。内容に違いがある場合は英語版が優先されます。ドキュメントは現在英語のみです。

---

Tandemesh は、**オープンソースでセルフホスト型の、コーディングエージェントのオーケストレーター**です。GitHub、GitLab、Gitea、Jira、Linear の issue を、あなた自身のマシンで動く Claude Code、Codex、Gemini CLI などのエージェントに渡します。エージェントは個別の Git worktree で作業し、あなたが指定したコマンドの実行前には承認を求めます。結果はコメントとして書き戻され、グループが完了した作業はドラフト PR になります。Tandemesh がマージすることはありません。

課題管理ツールが常に唯一の情報源です。Tandemesh はスケジューリング用のローカルな写しを持ち、作業がどう実行されたか（実行、イベント、承認、成果物）を記録します。Tandemesh のクラウドはありません。エージェントはあなたが管理するマシンで、あなたのリポジトリを使って動き、コードが送られるのはエージェント自身のモデル提供元と、あなたが接続したサービスだけです。

## 手持ちのコンピューターで動く

macOS、Linux、Windows のどのコンピューターも、コマンドひとつで接続できます。あとはデスクトップアプリ、Web パネル、スマートフォンから作業を送るだけです。Claude Code や Codex などのエージェントは、そのコンピューター自身のツールとサインイン状態を使って、そこで動きます。詳しくは[マシン](docs/machines.md)をご覧ください。

| | |
|---|---|
| **コンピューター** | macOS、Linux、Windows。1 台でも複数台でも |
| **エージェント** | Claude Code、Codex、Gemini CLI など [25 種類を内蔵](docs/machines.md)。そのほか ACP に対応するものも使えます |
| **作業のきっかけ** | issue、ラベル、コメント、または手動 |
| **進み具合の確認** | デスクトップ、Web、スマートフォン |
| **結果** | issue へのコメントと、グループによるドラフト PR |

## できること

### すべての作業をひとつの一覧で見る

GitHub、Jira、Linear、GitLab などの課題が並びます。どのエージェントが、どのマシンで担当しているか、どれがあなたを待っているかがわかります。

<p align="center">
  <img src="docs/images/tasks.webp" alt="Jira、GitHub、Linear、GitLab の課題と、それぞれの状態、マシン、エージェントを示すタスク一覧。" width="900">
</p>

### エージェントが終えた作業をレビューする

何をしたかを読み、変更を開きます。よければ完了に、直してほしければ内容を書くと、同じエージェントが続きから進めます。

<p align="center">
  <img src="docs/images/review.webp" alt="レビュー待ちのタスク。エージェントのまとめ、変更されたファイル、タスクのプロパティが表示されている。" width="900">
</p>

### どのマシンでも直接作業する

接続中のマシンでターミナルや会話を開き、フォルダーのファイルと Git の変更を横に表示できます。

<p align="center">
  <img src="docs/images/direct.webp" alt="接続中のマシンでテストを実行するターミナルと、その横のファイル一覧とソースファイル。" width="900">
</p>

### スマートフォンから承認する

エージェントは慎重を要する操作の前に止まって確認します。どこからでも答えられます。

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="エージェントが実行しようとするコマンドの承認を求めるモバイルアプリ。" width="280">
</p>

## Tandemesh を選ぶ理由

- **ローカルファースト。** エージェントはノート PC、ワークステーション、ビルドマシン上で、あなたのツールチェーンとリポジトリを使って動きます。ホスト型のサンドボックスは不要です。
- **好きなエージェントを使える。** [ACP](https://agentclientprotocol.com) 対応のエージェントならどれでも使えます。Claude Code、Codex、Gemini CLI、Cursor Agent、Qwen Code、OpenCode、GitHub Copilot CLI、DeepSeek など 25 種類は組み込み済みです。
- **人が主導権を持つ。** 危険なツール呼び出しは承認を待ち、すべての実行が記録されます。Tandemesh はドラフト PR を開くだけで、マージはしません。
- **今のワークフローになじむ。** issue、コメント、webhook から実行を始められます。エージェントのグループで計画・作業・レビューを分担でき、進捗はデスクトップ、Web、スマートフォンから追えます。
- **エージェントと直接やり取りできる。** PC からもスマートフォンからも、どのマシンの会話やターミナルでも開けます。

## 仕組み

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="チームのツールからの issue とコメントが plane に届き、デスクトップ、Web、モバイルが plane に接続します。plane は各マシンの agentd に実行を送り、agentd がコーディングエージェントを起動します。" width="900">
  </picture>
</p>

plane はスケジューリングと記録を担い、エージェントのコードを実行することはありません。各マシンでは agentd という小さなデーモンが動き、ワークスペース、エージェントのプロセス、Git、ファイルシステムを管理します。

## 機能

- **取り込みと書き戻し：** GitHub、GitLab、Gitea/Forgejo、Gitee、Jira、Linear、Notion、Outline、Slack、Outlook、Feishu、Feishu Docs、Plane。承認カードやリマインダーは Discord、Telegram、Microsoft Teams、DingTalk、WeCom にも送れます。ほかのプラットフォームは別プログラムとして追加できます（[プラグイン](docs/plugins.md)）。詳しくは[プラットフォーム](docs/integrations.md)を参照してください。
- **エージェント：** 組み込みの ACP バックエンド、カスタム ACP コマンド、ACP Registry ブラウザ、管理付きインストール（バイナリ、`npx`、`uvx`）。
- **ダイレクト：** 接続中のどのマシンでも、エージェントと会話したりターミナルを開いたりでき、フォルダーのファイルと Git の変更を横に表示できます。ターミナルは分割や名前付けができ、複数の会話やターミナルをタブまたは一覧で切り替えられます（[ガイド](docs/machines.md#direct-conversations)）。
- **グループ：** 複数のエージェントでひとつのタスクを担当します。ひとりが計画し、メンバーが作業し、別のひとりがレビューして差し戻し、必要な場面では人が確認します。
- **レビュー：** 終わった作業は変更点を上に表示して確認を待ちます。完了にするか、差し戻してエージェントに続けさせることができます。開いている PR があれば、新しい変更はその PR にプッシュされます。
- **無人運用：** ラベルやキーワードに合う課題はエージェントを起動せずにスキップし、モデルが失敗した実行は時間をおいて再試行します。
- **分離：** 実行ごとに Git worktree を用意し、終わると自動で片付けます。
- **承認：** 慎重を要するツール呼び出しで一時停止し、どのクライアントからでも承認できます。
- **AI ツール：** [MCP エンドポイント](docs/mcp.md)により、Claude Code や Codex などのアシスタントがワークスペース、エージェント、自動化を設定し、タスクを進められます。
- **リモートアクセス：** plane 自体が [Tailscale](https://tailscale.com) や Headscale のネットワークに参加できます。モバイルアプリも同様で、どちらも Tailscale アプリは不要です（[ガイド](docs/plane.md)）。
- **クライアント：**
  - **Web** のコントロールパネル。
  - Windows と macOS 向けの**デスクトップ**アプリ。すべてをローカルで動かし、トレイと自動起動に対応します。
  - Android、iOS、HarmonyOS 向けの**モバイル**アプリ。外出先でセッションを追い、diff を確認し、承認できます（[ガイド](docs/mobile.md)）。
- **ストレージ：** SQLite、ファイルひとつ。PostgreSQL も使えます（[`.env.example`](.env.example) を参照）。

## クイックスタート

Go 1.27.4 以上、Node 20 以上と pnpm、ACP アダプター付きのエージェント CLI が少なくともひとつ必要です（例：Claude Code と `claude-agent-acp`）。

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

<http://127.0.0.1:5173> を開き、タスクを作ってエージェントに割り当てます。

アプリひとつで済ませたい場合は、[デスクトップクライアント](apps/desktop/README.md)が plane とデーモンを起動します。[Releases](https://github.com/OpenSlash/tandemesh/releases/latest) からダウンロードしてください。macOS（Apple シリコンと Intel）は `Tandemesh.dmg`、Windows は `Tandemesh-Setup-amd64.exe` です。macOS アプリは Apple による署名と公証済みです。Windows インストーラーはまだコード署名されていないため、初回起動時に SmartScreen が警告することがあります。**詳細情報** → **実行** を選んでください。

その後はアプリが自動で更新されます。

## AI ツール（MCP）

plane は `/api/v1/mcp` で [Model Context Protocol](https://modelcontextprotocol.io) を提供します。Claude Code、Codex などのアシスタントが、あなたとまったく同じ権限で Tandemesh を設定し、作業を進められます。設定方法は [AI ツール（MCP）](docs/mcp.md)を参照してください。

## ドキュメント

ユーザーガイドは [`docs/`](docs/README.md)（英語）にあります：[はじめに](docs/getting-started.md)、[plane の実行場所](docs/plane.md)、[プラットフォーム](docs/integrations.md)、[マシン](docs/machines.md)、[モバイルアプリ](docs/mobile.md)、[プラグイン](docs/plugins.md)、[AI ツール](docs/mcp.md)、[ベストプラクティス](docs/best-practices.md)。

## 設定

よく使う設定（すべての設定は [`.env.example`](.env.example) を参照）：

| 変数 | 既定値 | 用途 |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | HTTP の待ち受けアドレス |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | SQLite ファイル |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token`（ループバックのみ） | マシンの登録に使うトークン |
| `TANDEMESH_MASTER_KEY` | 空（ループバックのみ） | 保存する認証情報を暗号化 |
| `TANDEMESH_LOCAL_TOKEN` | 空 | ブラウザと API の通信に bearer トークンを要求 |
| `TANDEMESH_WORKSPACE` | `on` | 実行ごとに Git worktree を用意。`off` ではリポジトリ付きのタスクは失敗します |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | リポジトリのキャッシュと実行用ワークスペース |

> **セキュリティ：** plane はループバックか、Tailscale のような信頼できるプライベートネットワークで動かし、インターネットに直接公開しないでください。ループバック以外で待ち受けるには `TANDEMESH_JOIN_TOKEN` と `TANDEMESH_MASTER_KEY` が必要です。各マシンには登録時に専用のトークンが発行されます。詳しくは[セキュリティ](docs/security.md)を参照してください。

## ステータス

Tandemesh 0.1 は、ひとりがひとつ以上の自分のマシンでエージェントを動かすためのものです。チームでの運用にはまだ対応しておらず、1.0 までに API が変わる可能性があります。[ロードマップ](ROADMAP.md)を参照してください。

設計上、Tandemesh にはアカウントやシート管理、モデルゲートウェイや課金、自動マージは**含まれません**。

## 名前の由来

**Tandemesh = tandem + mesh**。ふたつの単語が真ん中の *m* を共有しています。

- **Tandem：直列につながり、協力すること。** 人とエージェントがひとつの仕事でつながります。計画する、作業する、レビューする、そして最後は人が決めます。
- **Mesh：網の目の構造。** 節どうしがつながり、作業は一か所に集まらず全体に分散します。ノート PC、ワークステーション、ビルドマシンが節になり、エージェントはそれぞれのマシンで、コードのすぐそばで動きます。

合わせると**協働ネットワーク**、つまり網の目状の協働システムです。Mesh がマシンとエージェントをつなぎ、Tandem が力を合わせて働かせます。

## コントリビュート

コントリビュートを歓迎します。環境構築、チェック、プルリクエストの流れ、コミット規約は [CONTRIBUTING.md](CONTRIBUTING.md) を、リポジトリの境界は [AGENTS.md](AGENTS.md) を読んでください。バグ報告と機能リクエストには [issue フォーム](https://github.com/OpenSlash/tandemesh/issues/new/choose)を使ってください。参加することで、[行動規範](CODE_OF_CONDUCT.md)に従うことに同意したものとみなされます。

## ライセンス

Tandemesh は [Apache-2.0](LICENSE) ライセンスです。ライセンスと [NOTICE](NOTICE) を残す限り、商用利用やセルフホストを含め、自由に利用、改変、再配布できます。
