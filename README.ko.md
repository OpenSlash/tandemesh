<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="design/logo/kit/svg/tandemesh-lockup-horizontal-paper.svg">
    <img src="design/logo/kit/svg/tandemesh-lockup-horizontal-ink.svg" alt="Tandemesh" height="56">
  </picture>
</p>

<p align="center">
  <strong>코딩 에이전트를 내 머신에서 실행하고, 팀이 이미 쓰는 도구로 움직이세요.</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a> ·
  <b>한국어</b> ·
  <a href="README.fr.md">Français</a> ·
  <a href="README.de.md">Deutsch</a>
</p>

<p align="center">
  <a href="https://tandemesh.com/ko/">웹사이트</a> ·
  <a href="https://tandemesh.com/ko/download/">다운로드</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/go-1.27.4%2B-00ADD8" alt="Go 1.27.4+">
  <a href="https://github.com/OpenSlash/tandemesh/releases"><img src="https://img.shields.io/github/v/release/OpenSlash/tandemesh?include_prereleases" alt="최신 버전"></a>
  <a href="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml"><img src="https://github.com/OpenSlash/tandemesh/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
</p>

<p align="center">
  <img src="docs/images/tour.webp" alt="여러 머신의 작업이 하나의 작업 목록에 모이고, 휴대폰에서 승인하면 에이전트가 일을 시작해요." width="900">
</p>

전체 영상, 45초, 소리 있음:

https://github.com/user-attachments/assets/223208d0-f97a-4f33-bea2-920ae33dee5d

> 이 문서는 [English README](README.md)의 번역이에요. 내용이 다르면 영어판을 기준으로 해요. 문서는 현재 영어로만 제공돼요.

---

Tandemesh는 **오픈소스 셀프 호스팅 코딩 에이전트 오케스트레이터**예요. GitHub, GitLab, Gitea, Jira, Linear의 이슈를
내 머신에서 실행되는 Claude Code, Codex, Gemini CLI 같은 에이전트에게 넘겨요. 에이전트는 각각 분리된 Git worktree에서 일하고,
내가 지정한 명령을 실행하기 전에는 승인을 요청해요. 결과는 댓글로 다시 기록되고, 그룹이 끝낸 작업은 초안 PR이 돼요.
Tandemesh는 절대 병합하지 않아요.

이슈 트래커가 언제나 유일한 기준이에요. Tandemesh는 스케줄링을 위한 로컬 사본만 두고, 작업이 어떻게 실행됐는지(실행, 이벤트, 승인, 산출물)를 기록해요.
Tandemesh 클라우드는 없어요. 에이전트는 내가 관리하는 머신에서 내 저장소로 일하고, 코드는 에이전트의 모델 제공자와 내가 연결한 서비스로만 전송돼요.

## 이미 가지고 있는 컴퓨터에서 실행돼요

macOS, Linux, Windows 컴퓨터를 명령 하나로 연결하고, 데스크톱 앱이나 웹 패널, 휴대폰에서 작업을 보내세요.
Claude Code, Codex 같은 에이전트가 그 컴퓨터의 도구와 로그인 상태를 그대로 써서 거기서 실행돼요. 자세한 내용은 [머신](docs/machines.md)을 참고하세요.

| | |
|---|---|
| **내 컴퓨터** | macOS, Linux, Windows. 한 대든 여러 대든 |
| **에이전트** | Claude Code, Codex, Gemini CLI 등 [25종 기본 제공](docs/machines.md), ACP를 지원하는 다른 에이전트도 가능 |
| **작업의 시작** | 이슈, 라벨, 댓글 또는 직접 시작 |
| **진행 확인** | 데스크톱, 웹, 휴대폰 |
| **결과** | 이슈에 남는 댓글, 그리고 그룹이 여는 초안 PR |

## 무엇을 할 수 있나요

### 모든 작업을 한 목록에서 보기

GitHub, Jira, Linear, GitLab 등의 이슈를 나란히 보여 줘요. 어느 에이전트가 어느 머신에서 맡고 있는지, 무엇이 나를 기다리는지 알 수 있어요.

<p align="center">
  <img src="docs/images/tasks.webp" alt="Jira, GitHub, Linear, GitLab의 이슈와 각각의 상태, 머신, 에이전트를 보여 주는 작업 목록." width="900">
</p>

### 에이전트가 끝낸 작업 검토하기

무엇을 했는지 읽고 변경 사항을 열어 보세요. 괜찮으면 완료로 표시하고, 고칠 점을 적으면 같은 에이전트가 이어서 진행해요.

<p align="center">
  <img src="docs/images/review.webp" alt="검토를 기다리는 작업. 에이전트의 요약, 변경된 파일, 작업 속성이 보여요." width="900">
</p>

### 어느 머신에서든 직접 작업하기

연결된 머신에서 터미널이나 대화를 열고, 폴더의 파일과 Git 변경 사항을 옆에서 볼 수 있어요.

<p align="center">
  <img src="docs/images/direct.webp" alt="연결된 머신에서 테스트를 실행하는 터미널과 그 옆의 파일 목록, 소스 파일." width="900">
</p>

### 휴대폰으로 승인하기

에이전트는 민감한 작업을 실행하기 전에 멈추고 물어봐요. 어디서든 답할 수 있어요.

<p align="center">
  <img src="docs/images/phone-approval.webp" alt="에이전트가 실행하려는 명령을 승인할지 묻는 모바일 앱." width="280">
</p>

## 왜 Tandemesh인가요

- **로컬 우선.** 에이전트가 내 노트북, 워크스테이션, 빌드 머신에서 내 도구와 저장소로 실행돼요. 호스팅 샌드박스가 필요 없어요.
- **원하는 에이전트를 그대로.** [ACP](https://agentclientprotocol.com)를 지원하는 에이전트라면 무엇이든 쓸 수 있어요. Claude Code, Codex,
  Gemini CLI, Cursor Agent, Qwen Code, OpenCode, GitHub Copilot CLI, DeepSeek 등 25종은 기본으로 들어 있어요.
- **결정은 사람이.** 위험한 도구 호출은 승인을 기다리고, 모든 실행이 기록돼요. Tandemesh는 초안 PR만 열고 병합은 하지 않아요.
- **지금의 워크플로에 맞춰서.** 이슈, 댓글, webhook으로 실행을 시작하고, 에이전트 그룹이 함께 계획하고 작업하고 리뷰하게 할 수 있어요. 진행 상황은 데스크톱, 웹, 휴대폰에서 확인해요.
- **에이전트와 직접 대화할 수도 있어요.** 컴퓨터에서든 휴대폰에서든 어느 머신의 대화나 터미널이든 열 수 있어요.

## 작동 방식

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/architecture-dark.svg">
    <img src="docs/images/architecture-light.svg" alt="팀 도구의 이슈와 댓글이 plane에 도착하고, 데스크톱, 웹, 모바일이 plane에 연결돼요. plane은 각 머신의 agentd로 실행을 보내고, agentd가 코딩 에이전트를 시작해요." width="900">
  </picture>
</p>

plane은 스케줄링과 기록을 맡고, 에이전트 코드를 실행하지 않아요. 각 머신에서는 agentd라는 작은 데몬이 워크스페이스, 에이전트 프로세스, Git, 파일 시스템을 관리해요.

## 기능

- **가져오기와 다시 쓰기:** GitHub, GitLab, Gitea/Forgejo, Gitee, Jira, Linear, Notion, Outline, Slack, Outlook, Feishu,
  Feishu Docs, Plane. 승인 카드와 알림은 Discord, Telegram, Microsoft Teams, DingTalk, WeCom으로도 보낼 수 있어요.
  다른 플랫폼은 별도 프로그램으로 연결해요([플러그인](docs/plugins.md)). [플랫폼](docs/integrations.md)을 참고하세요.
- **에이전트:** 기본 제공 ACP 백엔드, 사용자 지정 ACP 명령, ACP Registry 브라우저, 관리형 설치(바이너리, `npx`, `uvx`).
- **다이렉트:** 연결된 어느 머신에서든 에이전트와 대화하거나 터미널을 열고, 폴더의 파일과 Git 변경 사항을 옆에서 볼 수 있어요.
  터미널은 분할하고 이름을 붙일 수 있고, 여러 대화와 터미널을 탭이나 목록으로 오갈 수 있어요([가이드](docs/machines.md#direct-conversations)).
- **그룹:** 여러 에이전트가 하나의 작업을 함께 맡아요. 하나가 계획하고, 멤버가 작업하고, 다른 하나가 리뷰해서 되돌려 보내며, 원하는 단계에서는 사람이 확인해요.
- **검토:** 끝난 작업은 변경 사항을 맨 위에 보여 주며 확인을 기다려요. 완료로 표시하거나, 되돌려 보내 에이전트가 이어서 고치게 할 수 있어요.
  열려 있는 PR이 있으면 새 변경 사항을 그 PR에 푸시해요.
- **무인 실행:** 라벨이나 키워드에 맞는 작업 항목은 에이전트를 시작하지 않고 건너뛰고, 모델이 실패하면 나중에 자동으로 다시 시도해요.
- **격리:** 실행마다 Git worktree를 하나씩 쓰고, 끝나면 자동으로 정리해요.
- **승인:** 민감한 도구 호출에서 멈추고, 어느 클라이언트에서든 승인할 수 있어요.
- **AI 도구:** [MCP 엔드포인트](docs/mcp.md)로 Claude Code, Codex 같은 어시스턴트가 워크스페이스, 에이전트, 자동화를 설정하고 작업을 진행할 수 있어요.
- **원격 접속:** plane이 직접 [Tailscale](https://tailscale.com)이나 Headscale 네트워크에 참여할 수 있고, 모바일 앱도 마찬가지예요.
  둘 다 Tailscale 앱이 필요 없어요([가이드](docs/plane.md)).
- **클라이언트:**
  - **웹** 제어판.
  - Windows와 macOS용 **데스크톱** 앱. 모든 구성 요소를 로컬에서 실행하고, 트레이와 자동 시작을 지원해요.
  - Android, iOS, HarmonyOS용 **모바일** 앱. 이동 중에도 세션을 확인하고 diff를 리뷰하고 승인할 수 있어요([가이드](docs/mobile.md)).
- **저장소:** SQLite, 파일 하나. PostgreSQL도 쓸 수 있어요([`.env.example`](.env.example) 참고).

## 빠른 시작

Go 1.27.4 이상, Node 20 이상과 pnpm, 그리고 ACP 어댑터가 있는 에이전트 CLI가 하나 이상 필요해요(예: Claude Code와
`claude-agent-acp`).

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

<http://127.0.0.1:5173>을 열고 작업을 만들어 에이전트에게 할당하세요.

앱 하나로 끝내고 싶다면 [데스크톱 클라이언트](apps/desktop/README.md)가 plane과 데몬을 대신 시작해요.
[Releases](https://github.com/OpenSlash/tandemesh/releases/latest)에서 내려받으세요. macOS(Apple 실리콘과 Intel)는
`Tandemesh.dmg`, Windows는 `Tandemesh-Setup-amd64.exe`예요. macOS 앱은 Apple의 서명과 공증을 받았어요. Windows 설치 프로그램은 아직 코드 서명이 되어 있지 않아서
처음 실행할 때 SmartScreen이 경고할 수 있어요. **추가 정보** → **실행**을 선택하세요.

그다음부터는 앱이 스스로 업데이트해요.

## AI 도구(MCP)

plane은 `/api/v1/mcp`에서 [Model Context Protocol](https://modelcontextprotocol.io)을 제공해요.
Claude Code, Codex 같은 어시스턴트가 나와 똑같은 권한으로 Tandemesh를 설정하고 작업을 진행할 수 있어요. 설정 방법은 [AI 도구(MCP)](docs/mcp.md)를 참고하세요.

## 문서

사용자 가이드는 [`docs/`](docs/README.md)(영어)에 있어요: [시작하기](docs/getting-started.md), [plane 실행 위치](docs/plane.md),
[플랫폼](docs/integrations.md), [머신](docs/machines.md), [모바일 앱](docs/mobile.md), [플러그인](docs/plugins.md),
[AI 도구](docs/mcp.md), [모범 사례](docs/best-practices.md).

## 설정

자주 쓰는 설정(전체 목록은 [`.env.example`](.env.example) 참고):

| 변수 | 기본값 | 용도 |
|---|---|---|
| `TANDEMESH_LISTEN` | `127.0.0.1:8080` | HTTP 수신 주소 |
| `TANDEMESH_DB_PATH` | `tandemesh.db` | SQLite 파일 |
| `TANDEMESH_JOIN_TOKEN` | `dev-join-token`(루프백 전용) | 머신 등록에 쓰는 토큰 |
| `TANDEMESH_MASTER_KEY` | 비어 있음(루프백 전용) | 저장된 자격 증명 암호화 |
| `TANDEMESH_LOCAL_TOKEN` | 비어 있음 | 브라우저와 API 요청에 bearer 토큰 요구 |
| `TANDEMESH_WORKSPACE` | `on` | 실행마다 Git worktree 준비. `off`이면 저장소가 있는 작업은 실패 |
| `TANDEMESH_DATA_DIR` | `~/.tandemesh` | 저장소 캐시와 실행 워크스페이스 |

> **보안:** plane은 루프백이나 Tailscale 같은 신뢰할 수 있는 사설 네트워크에서 실행하고, 인터넷에 직접 노출하지 마세요.
> 루프백 밖에서 수신하려면 `TANDEMESH_JOIN_TOKEN`과 `TANDEMESH_MASTER_KEY`가 필요해요. 이후 각 머신은 등록할 때 자기 토큰을 받아요.
> [보안](docs/security.md)을 참고하세요.

## 상태

Tandemesh 0.1은 한 사람이 자신의 머신 한 대 이상에서 에이전트를 실행하는 용도예요. 팀 배포는 아직 준비되지 않았고, 1.0 전까지 API가 바뀔 수 있어요. [로드맵](ROADMAP.md)을 참고하세요.

설계상 Tandemesh에는 계정이나 좌석 관리, 모델 게이트웨이나 과금, 자동 병합이 **없어요**.

## 이름의 뜻

**Tandemesh = tandem + mesh**. 두 단어가 가운데 *m*을 함께 써요.

- **Tandem: 나란히 이어져 함께 일하는 것.** 사람과 에이전트가 같은 일로 이어져요. 누군가는 계획하고, 누군가는 작업하고, 누군가는 리뷰하고, 결정은 사람이 해요.
- **Mesh: 그물 구조.** 마디가 서로 이어져 있고, 작업은 한곳에 모이지 않고 곳곳에 나뉘어요. 노트북, 워크스테이션, 빌드 머신이 마디가 되고, 에이전트는 각 머신에서 코드 바로 곁에서 실행돼요.

합치면 **협업 네트워크**, 그물처럼 이어진 협업 시스템이에요. Mesh가 머신과 에이전트를 잇고, Tandem이 함께 일하게 해요.

## 기여하기

기여를 환영해요. 환경 설정, 검사, 풀 리퀘스트 흐름, 커밋 규칙은 [CONTRIBUTING.md](CONTRIBUTING.md)를, 저장소 경계는 [AGENTS.md](AGENTS.md)를 읽어 주세요.
버그와 기능 요청은 [이슈 양식](https://github.com/OpenSlash/tandemesh/issues/new/choose)을 사용하세요. 참여하면
[행동 강령](CODE_OF_CONDUCT.md)을 따르는 데 동의하는 것으로 봐요.

## 라이선스

Tandemesh는 [Apache-2.0](LICENSE) 라이선스예요. 라이선스와 [NOTICE](NOTICE)를 유지하면 상업적 용도와 자체 호스팅을 포함해
자유롭게 사용, 수정, 배포할 수 있어요.
