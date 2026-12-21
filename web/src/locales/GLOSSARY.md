# Translation glossary

Every translation of Tandemesh uses these words: the web panel (`web/src/locales`), the desktop
shell (`apps/desktop/locales`), the mobile app (`apps/mobile/src/locales`) and the website
(`src/i18n` in the website repository). When a term here does not fit a sentence, rephrase the
sentence; do not pick another word for the term.

## Rules

- **Keep as they are:** Tandemesh, agentd, worktree, ACP, MCP, the names of products and
  platforms (GitHub, Jira, Plane the issue tracker, Claude Code, Codex…), commands, file names, and placeholders such as
  `{count}`, `{brand}` and `{name}`.
- **Counts:** a message with `{count}` has a plain form, which is the `other` plural, plus a form for
  each plural category its language needs, keyed `key#one`, `key#few` and so on. English and German
  add `#one`. French adds `#one`, which also covers 0, and `#many` only where a number is a million
  or more. Japanese, Korean and Chinese need only the plain form.
- **Agent in Chinese:** always `Agent`, capitalized, never 智能体 or 代理, with a space between it
  and Chinese characters (`编码 Agent`, `Agent 小组`) but none next to punctuation. Every other
  term is translated one way throughout: 运行 everywhere, not 运行 in one place and Run in another.
- **Length:** buttons and menu entries stay short. A German or French label that runs much longer
  than the English one gets a shorter word, not a smaller font.
- **Punctuation:** Japanese and Chinese use full-width punctuation (`、。：（）`) and no space
  between CJK characters and other text, apart from the space the source already puts around
  Latin words and numbers. French puts a narrow no-break space before `: ; ! ?`.

## Tone

| Language | Address | Notes |
| --- | --- | --- |
| Japanese (ja) | です・ます | Buttons are short verbs or nouns: 保存, 承認. |
| Traditional Chinese (zh-Hant) | 你 | Taiwan wording; Hong Kong and Macau read it too. |
| Korean (ko) | 해요체 | Buttons are nouns or short verbs: 저장, 승인. |
| French (fr) | vous | Sentence case, like the English. |
| German (de) | du | Sentence case, like the English; nouns keep their capitals. Common English developer terms (Workspace, Skill, Runtime, Repository, Branch, Lead) stay English, as German developers use them. |

## Terms

| English | 简体中文 | 繁體中文 | 日本語 | 한국어 | Français | Deutsch |
| --- | --- | --- | --- | --- | --- | --- |
| agent | Agent | Agent | エージェント | 에이전트 | agent | Agent |
| plane | 控制平面 | 控制平面 | コントロールプレーン | 컨트롤 플레인 | plan de contrôle | Control Plane (die) |
| task | 任务 | 任務 | タスク | 작업 | tâche | Aufgabe |
| run (noun) | 运行 | 執行 | 実行 | 실행 | exécution | Ausführung |
| Needs you | 待我处理 | 待我處理 | 要対応 | 확인 필요 | À traiter | Wartet auf dich |
| machine | 机器 | 機器 | マシン | 머신 | machine | Maschine |
| workspace | 工作区 | 工作區 | ワークスペース | 워크스페이스 | espace de travail | Workspace |
| group (of agents) | 小组 | 小組 | グループ | 그룹 | groupe | Gruppe |
| lead (of a group) | 组长 | 組長 | リーダー | 리더 | responsable | Lead |
| charter | 章程 | 章程 | 行動指針 | 운영 지침 | charte | Leitlinien |
| hard rule | 硬性规则 | 硬性規則 | 必須ルール | 필수 규칙 | règle absolue | verbindliche Regel |
| default (instruction) | 默认做法 | 預設做法 | 既定の方針 | 기본 지침 | consigne par défaut | Standardvorgabe |
| flow | 流程 | 流程 | フロー | 플로 | flux | Ablauf |
| slot (in a flow) | 位置 | 位置 | 担当枠 | 역할 칸 | rôle | Rolle |
| implementer | 实现者 | 實作者 | 実装担当 | 구현 담당 | réalisateur | Umsetzer |
| reviewer | 评审者 | 評審者 | レビュー担当 | 리뷰 담당 | relecteur | Prüfer |
| plan (a group's, to approve) | 方案 | 方案 | プラン | 계획 | plan | Plan |
| approval | 审批 | 核准 | 承認 | 승인 | approbation | Freigabe |
| approve / deny | 批准 / 拒绝 | 核准 / 拒絕 | 承認 / 拒否 | 승인 / 거부 | approuver / refuser | freigeben / ablehnen |
| draft pull request | 草稿 PR | 草稿 PR | ドラフト PR | 초안 PR | pull request en brouillon | Draft-PR |
| session | 会话 | 工作階段 | セッション | 세션 | session | Sitzung |
| skill | 技能 | 技能 | スキル | 스킬 | compétence | Skill |
| automation | 自动化 | 自動化 | 自動化 | 자동화 | automatisation | Automatisierung |
| iteration | 迭代 | 迭代 | イテレーション | 이터레이션 | itération | Iteration |
| inbox | 收件箱 | 收件匣 | 受信トレイ | 받은편지함 | boîte de réception | Posteingang |
| notification | 通知 | 通知 | 通知 | 알림 | notification | Benachrichtigung |
| assistant | 助理 | 助理 | アシスタント | 어시스턴트 | assistant | Assistent |
| Direct | 直连 | 直連 | ダイレクト | 다이렉트 | Direct | Direkt |
| integration (provider) | 集成 | 整合 | 連携 | 연동 | intégration | Integration |
| platform (GitHub, Jira…) | 平台 | 平台 | プラットフォーム | 플랫폼 | plateforme | Plattform |
| runtime | 运行时 | 執行環境 | ランタイム | 런타임 | runtime | Runtime |
| repository | 仓库 | 儲存庫 | リポジトリ | 저장소 | dépôt | Repository |
| branch / commit | 分支 / 提交 | 分支 / 提交 | ブランチ / コミット | 브랜치 / 커밋 | branche / commit | Branch / Commit |
| settings | 设置 | 設定 | 設定 | 설정 | paramètres | Einstellungen |

## Traditional Chinese wording

Traditional Chinese is not converted character by character from Simplified: Taiwan uses other
words for many computing terms. These come up most:

| 简体 | 繁體 |
| --- | --- |
| 默认 | 預設 |
| 设置 | 設定 |
| 文件（file） | 檔案 |
| 文档（document） | 文件 |
| 文件夹 | 資料夾 |
| 软件 | 軟體 |
| 程序（program） | 程式 |
| 进程 | 程序 |
| 线程 | 執行緒 |
| 代码 | 程式碼 |
| 服务器 | 伺服器 |
| 网络 | 網路 |
| 信息 | 訊息 |
| 数据 | 資料 |
| 项目 | 專案 |
| 用户 | 使用者 |
| 账号 | 帳號 |
| 登录 | 登入 |
| 链接 | 連結 |
| 支持 | 支援 |
| 搜索 | 搜尋 |
| 菜单 | 選單 |
| 复制 / 粘贴 | 複製 / 貼上 |
| 刷新 | 重新整理 |
| 屏幕 | 螢幕 |
| 端口 | 連接埠 |
| 内存 | 記憶體 |
| 日志 | 記錄 |
