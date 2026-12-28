# Roadmap and progress

Status: **2026-12-08**

Legend: ✅ done · 🟡 partial · ⬜ planned · ⛔ blocked

## Snapshot

| Milestone | Theme | Done | Partial | Planned | Status |
|---|---|---|---|---|---|
| M0 | single-host loop | 13 | 1 | 0 | 🟡 core works, integration gaps |
| M1 | multi-machine and trust | 8 | 1 | 0 | 🟡 transport and trust landed |
| M2 | more sources and plugins | 16 | 0 | 0 | ✅ |
| M3 | team deployment | 2 | 1 | 2 | ⬜ |
| M4 | unattended operation | 11 | 1 | 0 | 🟡 provider matrix resume scenario left |
| M5 | reach without setup (embedded Tailscale) | 8 | 0 | 0 | ✅ plane, desktop (local and remote), agentd, iOS, Android and HarmonyOS |

Progress is counted in tasks, not effort. A task is done when the acceptance criteria in
the design specification are met and covered by a test or a documented manual check.

## M0 — single-host loop

| # | Task | Status | Evidence | Remaining |
|---|---|---|---|---|
| 1 | domain types, schema, repository | ✅ | `internal/domain`, `internal/store` | — |
| 2 | REST API and OpenAPI contract | ✅ | `internal/api`, `api/openapi.yaml`, cursor pages in `internal/store/page.go` | — |
| 3 | GitHub webhook (verify, normalize, dedupe) | ✅ | `internal/integration/github`, commit `156eb46` | — |
| 4 | policy engine and bindings | ✅ | `internal/policy`, comment + rule triggers | — |
| 5 | scheduler, leases, watchdog | ✅ | `internal/scheduler` | — |
| 6 | daemon transport | ✅ | `/ws` push, `internal/hub` | — |
| 7 | workspace and worktree per run | ✅ | `internal/workspace`, commit `41670b7` | retention policy |
| 8 | ACP client and one real backend | 🟡 | `internal/agent/acp.go`, commit `27b6e2a` | real CLI e2e |
| 9 | event stream, SSE, run board | ✅ | `internal/api`, `web/` | — |
| 10 | comment and link write-back | ✅ | `internal/writeback`, GitHub comment | attach/transition execution |
| 11 | Slack notifications and approvals | ✅ | `internal/integration/slack`, signed links | Feishu cards too |
| 12 | mock agent and e2e | ✅ | `internal/agent/mock.go` | — |
| 13 | compose, docs, quick start | ✅ | `deploy/`, `README.md` | — |
| 14 | task-first workspace | ✅ | inbox + sync, board, filters, teams, commands | — |
| 15 | organization, workspaces, groups | ✅ | multiple orgs, switcher, workspaces, members, auth | — |
| 16 | inbox states and my tasks | ✅ | inbox/later/cleared, read tracking, assignee view | — |
| 17 | icon rail and grouped sidebar | ✅ | rail, workspace switcher, unread badges | saved views |
| 18 | human task activity | ✅ | `task_events`, merged timeline | — |
| 19 | saved views | ✅ | `saved_views`, selector, rename/delete | — |
| 20 | iterations | ✅ | iterations, assignment, filter, counts, burndown | — |
| 21 | global search | ✅ | `/search`, ⌘K palette | — |
| 22 | task activity pagination | ✅ | limit/offset, load older | — |
| 23 | task comments | ✅ | `task_comments`, latest comment column | — |
| 25 | task relations | ✅ | parent/children, dependencies, cycle checks | — |
| 24 | group team launch | ✅ | `/tasks/{id}/team` with groupId | templates |
| 26 | workspace-scoped agents/bindings | ✅ | `workspace_id`, scoped lists, validation | — |
| 27 | workspace-scoped automations | ✅ | `workspace_id`, scoped lists, agent validation | — |
| 28 | skills | ✅ | workspace skills, CRUD, read on demand (M4-17) | file sync |
| 29 | English/Chinese i18n | ✅ | i18n provider, shell/pages/settings translated | — |
| 30 | light/dark theme | ✅ | theme provider, Settings appearance | — |
| 31 | machine runtimes | ✅ | daemon CLI detection, machines page, agent availability warning | install flow |
| 32 | agent-machine binding | ✅ | agent.machine_id, scheduler affinity, UI selector | tags |
| 33 | runtime install guide | ✅ | `/runtimes`, install commands, ACP detection | one-click install |
| 34 | DeepSeek-backed ACP | ✅ | launcher, env mapping, real ACP run | token usage |
| 35 | Codex + DeepSeek | ✅ | codex CLI 0.166.0, custom provider verified | ACP adapter |
| 36 | run token usage | ✅ | tokens reported over ACP, usage page | agents that report none |
| 37 | machine reconnect | ✅ | stable machine identity by name | — |
| 38 | machine takeover | ✅ | reassign agents, requeue runs, UI | cross-org |
| 39 | end-to-end flow | ✅ | pull → dispatch → ACP → writeback verified | provider matrix |
| 40 | Plane integration | ✅ | cloud/self-hosted API, pull, comments, webhooks | — |
| 42 | Plane state mapping | ✅ | state picker, per-connection webhook secret | — |
| 41 | web connection wizard | ✅ | named connections, sync/delete, webhook URL | — |
| 43 | GitHub OAuth | ✅ | code flow, signed state, binding | app credentials |
| 44 | connection records | ✅ | status, per-connection credentials, reconnect, health loop | — |
| 45 | real Plane e2e | ✅ | AIVIDEO-76 run + comment writeback | labels/assignees |
| 46 | Plane comment automations during polling | ✅ | [#1](https://github.com/OpenSlash/tandemesh/issues/1), `TestPlanePollingDispatchesNewCommentsOnUnchangedWorkItem` | — |

## M1 — multi-machine and trust

| # | Task | Status | Evidence | Remaining |
|---|---|---|---|---|
| 1 | runner seam | ✅ | `internal/agent/runner.go`, commit `7897f3f` | — |
| 2 | ACP runner over stdio | ✅ | `internal/agent/acp.go` | terminal requests |
| 3 | per-run worktree | ✅ | `internal/workspace` | cleanup policy |
| 4 | WSS hub with resume | ✅ | `internal/hub`, `internal/api/ws.go` | — |
| 5 | fence enforcement on write paths | ✅ | `store.CheckFence`, event/finish endpoints | — |
| 6 | approvals (tool policy, signed callbacks) | ✅ | `internal/agent/acp.go`, `codexapproval.go` (`TestCodexApprovalWorks`), expiry in scheduler | escalation |
| 7 | write-back outbox with conflict handling | ✅ | `internal/writeback`, attach/transition | revision check |
| 8 | audit trail and metrics | ✅ | `audit_log`, `/metrics` | OTel traces |
| 9 | encrypted credential vault | ✅ | `internal/credentials`, AES-256-GCM | OAuth refresh |

## M2 — more sources and plugins

| # | Task | Status |
|---|---|---|
| 1 | Jira task source (OAuth, webhooks, transitions) | ✅ | `internal/integration/jira` |
| 2 | Linear task source | ✅ | `internal/integration/linear`, webhook + comments |
| 3 | Notion context source (read-only, citations) | ✅ | `internal/integration/notion`, `/context/*` |
| 4 | Skills from git repositories | ✅ | `internal/skills`, prompt injection |
| 5 | MCP configuration injection | ✅ | `internal/agent` session/new, scheduler |
| 6 | gRPC plugin protocol | ✅ | `internal/plugin`, `pkg/plugin` |
| 7 | Slack chat + approval cards | ✅ | `internal/integration/slack`, signed links |
| 8 | Postgres adapter | ✅ | `internal/store/pgdriver`, `TANDEMESH_DB_PATH=postgres://` |
| 9 | Feishu notifier + approval cards | ✅ | `internal/integration/feishu` |
| 10 | Cron automations | ✅ | `internal/automation`, `/automations` |
| 11 | Outline wiki source + email kind | ✅ | `internal/integration/outline` |
| 12 | integration contract + conformance kit | ✅ | `pkg/integration`, `pkg/integration/conformance` |
| 13 | Gitea/Forgejo and Gitee task sources | ✅ | `internal/integration/gitea`, `internal/integration/gitee` |
| 14 | send-only chat (Discord, Telegram, Teams, DingTalk, WeCom) | ✅ | `pkg/integration/sendonly` |
| 15 | out-of-process integration plugins | ✅ | `pkg/integration/remote`, `examples/webhook-plugin` |
| 16 | per-platform docs, generated platform table | ✅ | `docs/integrations.md`, `internal/integration/builtin/docs_test.go` |
| 17 | documents for task runs: search_docs/fetch_doc, linked docs in the prompt, per-workspace sources | ✅ | `internal/api/context.go`, `internal/mcp/tools_docs.go` |
| 18 | Feishu Docs source (read by link) | ✅ | `internal/integration/feishudocs` |
| 19 | write agent results back to document platforms | 🟡 | `internal/api/doc_write.go`, Outline and Notion | Feishu |

## M3 — team deployment

| # | Task | Status |
|---|---|---|
| 1 | OIDC/SSO | ✅ | `/auth/*`, session cookie, dev header switch | — |
| 2 | multi-tenancy | ⬜ |
| 2a | guests in a shared workspace (experimental): invite, join from the desktop app, view tasks and results | 🟡 |
| 2b | isolated tasks (experimental): Codex and Claude Code in a sandbox on macOS, Linux and Windows, per workspace | 🟡 |
| 2c | guests use agents (experimental): always isolated, API key only, the owner publishes | 🟡 |
| 2d | guests join over the internet (experimental): Tailscale Funnel, guest API only | 🟡 |
| 2e | isolated Direct conversations (experimental): a sandbox per chat, its work returned each turn | 🟡 |
| 2f | guests in Direct (experimental): talk with an isolated agent about a task, or in the workspace's folder | 🟡 |
| 3 | run variants and comparison | removed | unused; send work back, or start another agent on the task |
| 4 | hosted edition | ⬜ |
| 5 | usage reporting (tokens only; no cost or budgets) | ✅ | `internal/store/usage.go`, usage page | — |
| 6 | Wails v3 desktop shell (service + shell scaffold) | 🟡 |

## M4 — unattended operation

Design: ADR 0003 (private notes). Ships in the order attention, CLI, resume, security docs.

| # | Task | Status | Evidence | Gaps |
|---|---|---|---|---|
| 1 | derived attention on runs and sessions, `GET /attention` | ✅ | `internal/store/attention.go`, `internal/api/attention.go` | |
| 2 | attention fan-out to chat, web rail and mobile badge | ✅ | `openAttention`, `AnnounceRequeued`, Needs you rail, mobile Needs you list, finished work to review; `TestRequeuedRunsAreAnnounced`, `TestFinishedWorkWaitsForReview` | |
| 3 | CLI `wait / events / answer / approve / attention / capture` | ✅ | `cmd/tandemesh/attend.go`, exit codes in `docs/getting-started.md` | `capture` lists task pull requests only, not session PRs |
| 4 | run resume columns, captured from `agent.session.started` | ✅ | `internal/store/resume.go`; worktree path read from `worktrees` | |
| 5 | scheduler affinity: planned vs lost, `resumeGrace` | ✅ | `TestLostRunWaitsForItsMachineThenStartsFresh`, `TestInterruptedRunWaitsUntilItsMachineReturns` | grace is plane-wide; a per-agent or per-automation override is not planned until someone needs it |
| 6 | agentd and plane graceful stop, interrupt route, startup reconcile | ✅ | `cmd/tandemesh-agentd/drain.go`, `TestKilledAgentdResumesRunAfterRestart`, `TestStoppedAgentdHandsRunBack` | |
| 7 | `loadSession` capability probe and resume scenario in the provider matrix | 🟡 | `TestACPResumeNeedsLoadSession`, `TestProbeReportsLoadSession`; machine page shows resumes / no resume; `resume:never` opt-out | the provider matrix (M0-39) does not exist yet, so no real-CLI kill-and-resume run |
| 8 | system sleep notice on macOS, Windows and Linux | ✅ | `cmd/tandemesh-agentd/sleep_*.go`, `TestSleepHandsRunBackAndWakeResumesIt` | the standalone macOS agentd is built without cgo and cannot hear the notice; not yet tried on a real Windows or Linux sleep |
| 9 | `docs/security.md` and outbound-call audit | ✅ | `docs/security.md`; plane commands owner/admin only and never from an assistant; agents and plane commands lose `TANDEMESH_` settings | the desktop update check has no off switch |
| 9a | Direct ACP mode, select and boolean settings | 🟡 | `TestACPSelectionPipe`, `TestACPSelectionRouting` | requires an agent-bridge release with session settings and real provider acceptance |
| 10 | terminal program status (OSC 7501): badge, needs-you item and notification when a program waits | ✅ | `internal/termstatus`, `TestTerminalProgramStatus`, `TestBlockedTerminalNeedsAttention`; `docs/machines.md` | only programs that emit OSC 7501; tmux drops it |
| 11 | terminals in Direct: open in a chosen folder, list and reopen, side terminal for conversations | ✅ | `web/src/pages/conversations.tsx`; `docs/machines.md` | session terminals stay with their session |
| 11a | Direct folder status and per-file Git patches on the execution machine | 🟡 | `TestFolderChangesScopedStages`, `TestDirectChangesOnSessionMachine` | client rollout and device checks |
| 11b | Optional Git worktree for a new Direct chat | 🟡 | `TestDirectWorktreeIsolation`, `TestDirectWorktreeBinding` | device acceptance; retained until manually removed |
| 12 | terminals that outlive agentd: a resident PTY host keeps shells running across agentd restarts and desktop updates, agentd reattaches | ✅ | ADR 0008, `internal/ptyhost`; `TestATerminalOutlivesAgentd`, `TestAGoneHostIsStartedAgain`, `TestARealHostKeepsARealShell` | a reboot ends shells; see 25 for reopening |
| 12a | Direct tool activity, plans and test commands | 🟡 | `TestDirectActivityPipe`, `TestDirectActivityReplay` | native tool events available; ACP plans and Codex exit codes require a bridge update |
| 13 | group triage: the lead judges investigation, bug or feature, labels it, and features wait for a person's approval | ✅ | `TestParsePlanReadsTheKind`, `TestFeaturePlanWaitsForConfirmation`, `TestInvestigationEndsAtThePlan` | labels only on GitHub and GitLab |
| 14 | group members share one worktree per task | ✅ | `scheduler.GroupWorktree`, `TestMembersShareTheGroupWorktree` | members on another machine get their own |
| 15 | per-group flow: checked steps, editor, runs keep their flow | ✅ | `internal/domain/group_flow.go`, `TestGroupFollowsItsOwnFlow`, `TestGroupFlowAPIChecksBeforeSaving` | |
| 16 | charter drafts the flow: a model proposes, the checks judge, a person saves | ✅ | `internal/api/group_flow_draft.go`, `TestCharterDraftsAFlowTheChecksAccept` | drafts live in memory and are lost on restart |
| 17 | skills on demand: runs list every enabled workspace skill and the agent reads the ones it needs; agents no longer pick skills | ✅ | `skills.Catalog`, `TestRunsGetTheirWorkspaceEnabledSkills`, `TestRunSkillsListsWorkspaceSkillsFirst` | relies on the agent opening the file; no record of which skills it read |
| 18 | workspace instructions: plain text every agent reads; hard rules rank first, then charter, agent, workspace defaults | ✅ | `TestPromptCarriesInstructionsNotSkills`, `TestCharterMentionsRenderAsNames` | ranking is stated in the prompt, not enforced |
| 19 | a group's finished work becomes a draft pull request: commit, push and open from the machine, link on the task | ✅ | `internal/api/group_publish.go`, `TestFinishedGroupWorkOpensADraftPullRequest`, `TestInvestigationPublishesNothing` | needs `gh` or `glab` signed in on the machine, or a saved Git sign-in for Gitea and Forgejo |
| 20 | a review still asking for changes after its last round fails the group and tells a person, instead of finishing | ✅ | `TestGroupFollowsItsOwnFlow` | |
| 21 | a run whose agent goes quiet (no output, no tool or person pending) for 5 minutes is handed back and continues its session | ✅ | `internal/agent/idle.go`, `TestACPEndsAQuietTurn`, `TestQuietAgentRunIsTriedAgain` | counts against `TANDEMESH_MAX_ATTEMPTS`; ACP runners only |
| 22 | a finished group comments its result on the tracker issue once: conclusion, draft pull request or no change; per-repository opt-out | ✅ | `internal/api/group_comment.go`, `TestGroupResultIsCommentedOnce` | skipped when an automation writes results back |
| 23 | delete a task created in Tandemesh; its runs stay, unlinked | ✅ | `TestDeleteLocalTask` | synced tasks are closed in their tracker |
| 24 | group members on different machines work on one branch: the machine with the work pushes it, the next member continues from it | ✅ | `internal/api/group_handoff.go`, `TestMemberOnAnotherMachineContinuesFromTheBranch`, `TestHandedOverWorkMovesBetweenMachines` | parts of one step that span machines run one after another; needs push access on each machine |
| 25 | terminal shells outlive agentd restarts, upgrades and desktop relaunches; quitting keeps them and asks when programs run; an ended terminal reopens in place and resumes Codex or Claude Code; archiving a conversation closes its idle terminal | ✅ | `internal/ptyhost`, `cmd/tandemesh-agentd/terminal_host.go`, `TestATerminalOutlivesAgentd`, `TestReattachResumesAtTheOffset`, `TestReopenedTerminalKeepsItsOutputAndResumesItsAgent`, `internal/termcli` | Windows built but not yet run on a Windows machine; resuming Claude Code not yet tried with the real program |
| 25a | Multi-device terminal control | 🟡 | `TestTerminalHandover`, `TestTerminalDisconnectReleasesControl`, `TestTerminalReplayPrecedesLiveOutput` | cross-device acceptance |
| 25b | Retry unconfirmed terminal output across plane outages | 🟡 | `TestTerminalOutputReceiptAcrossTransports`, `TestTerminalOutputRetriesUntilStored` | combined release and device acceptance |
| 26 | automations start on GitHub pull requests: opened, pushed to, merged | ✅ | `internal/api/pull_request_events.go`, `TestPollingStartsARunForEachChange`, `TestWebhookAndPollStartOneRun` | — |
| 27 | pull requests are tasks: list, state, subtasks of their issue (GitHub, GitLab) | 🟡 | `internal/api/pull_request_tasks.go`, `TestOpenPullRequestsBecomeTasks` | next: Gitea and Gitee |
| 28 | work assigned on a pull request happens on its own branch; forks are only read | 🟡 | `internal/api/pull_request_work.go`, `TestAgentWorksOnThePullRequestsBranch`, `TestGroupPushesToThePullRequest`, `TestGroupOnlyReadsAFork` | not run against a real GitLab |
| 29 | merge a pull request: readiness from the platform, a check by an agent, merged by a person | ✅ | `internal/api/pull_request_merge.go`, `TestPersonMergesWhatTheyLookedAt`, `TestAgentChecksReadiness` | not run against a real GitLab |
| 30 | flows, phase 1: generic steps (agent, person, publish; slots; free, verdict, parts, gather) and group runs stepped by them | ✅ | `internal/domain/flow.go`, `TestGroupFlowConvertsBackUnchanged`, `TestFlowValidation`; every group prompt unchanged | design: ADR 0011 (private notes); phase 2 below |
| 31 | flows, phase 2: a group's own flow edited and drawn in generic steps, drafted from the charter by the assistant; the pull request and the tracker comment optional; automations go to an agent or a group | ✅ | `internal/api/group_flow.go`, `internal/api/group_flow_draft.go`, `TestGroupOwnFlowRunsLikeTheFlowItCameFrom`, `TestGroupOwnFlowCanKeepTheWorkLocal`, `TestGroupWithoutAReviewerPassesTheReview`, `TestCharterDraftsAFlowTheChecksAccept`, `TestScheduledAutomationHandsItsTaskToAGroup`, `TestEventAutomationHandsTheEventToAGroup`; group prompts unchanged | flows belong to groups: one agent follows its prompt in one session; drafts live in memory; groups saved before keep their old flow until saved again |
| 32 | Direct conversation transport selection and binding | 🟡 | `TestDirectTransportSelection`, `TestDirectTransportBinding` | real provider compatibility matrix |
| 35 | Foreground screen-awake options for mobile terminals and Direct | 🟡 | `apps/mobile/__tests__/keepAwake.test.tsx`, `docs/mobile.md` | physical device checks pending |
| 34 | Mobile terminal view on HarmonyOS API 20+ | 🟡 | `apps/mobile/__tests__/terminal.test.ts`, `docs/mobile.md` | device acceptance pending |
| 36 | tell an agent something while its run works: it joins the turn, and a chat goes on with what came too late | 🟡 | `internal/agent/steer.go`, `internal/api/run_messages.go`, `TestMessageToAWorkingAgent`, `TestChatGoesOnWithWhatTheAgentDidNotTake`; accepted with Codex | Claude Code on Windows; Direct chats queue instead |
| 37 | a failed run says what went wrong and what to do; only failures that pass by themselves are tried again | ✅ | `internal/agent/acp.go` (`turnErrorSigns`), `TestTurnErrorCode`, `TestFailuresThatAreNotTriedAgain`, `web/tests/failure.test.mjs` | agents report model failures as text only; new wordings fall back to "stopped with an error" |
| 38 | preview of a dev server on the machine, inside the control panel | 🟡 | `internal/api/previews.go`, `cmd/tandemesh-agentd/preview.go`, `internal/ports`, `TestPreviewCarriesADevServer`, `TestPreviewPagesMayNotUseThePlane` | phones not tried on a device. Not behind a reverse proxy, Funnel or the desktop's own Tailscale node; port discovery on Windows not tried on a real machine |
| 36 | Collapsible terminal list on foldables and tablets | 🟡 | `apps/mobile/__tests__/terminalSidebar.test.tsx`, `docs/mobile.md` | physical fold and unfold pending |
| 47 | point at an element in a preview and have the agent change it | 🟡 | `internal/api/preview_pick.go`, `preview_pick.js`, `TestPreviewPagesGetThePickScript`, `TestPagePolicyAllowsThePickScript`, `web/tests/preview.test.mjs`, `apps/mobile/__tests__/devPreview.test.tsx`; React and Vue pages tried in a browser, with Codex | phones not tried on a device |

## M5 — reach without setup (embedded Tailscale)

Design: ADR 0004 (private notes). Each part runs its own userspace tailnet node (`tsnet`), so no
Tailscale app, admin rights or system VPN slot is needed. Tailscale is only the transport; tokens
are unchanged.

| # | Task | Status | Evidence | Gaps |
|---|---|---|---|---|
| 1 | plane node, `GET /tailscale`, pairing hosts, console card | ✅ | `internal/tailnet`, `TestTailscaleStatusOff`, `TestPairingHostsSkipLANWhenLoopback`; manual (with the desktop switch): signed in to a real tailnet and reached the plane from a phone over it; a node waiting for login contacts only the control server | |
| 2 | desktop switch; plane listens on loopback when the node is on | ✅ | `apps/desktop/planeruntime.go` `setTailscale`, `TestListenAddr`; manual: switch on → loopback listener and `needs_login`, off → LAN listener again | |
| 3 | agentd joins through its own node (`-tailscale`, auth key) | ✅ | `cmd/tandemesh-agentd/tailscale.go`, `tailnet.Join`/`Forward`, `TestForwardCarriesConnections`, `TestTailnetTarget`; installers and Connect machine carry the flags; manual against Tailscale's test control server: registered, ran a job and kept its machine across a restart, all over the tailnet | an HTTPS plane URL is refused; the PowerShell installer is not run yet |
| 4 | iOS app node (gomobile, chosen over TailscaleKit so Android shares it) | ✅ | `pkg/mobiletailnet`, `apps/mobile/ios/Tailnet`, `apps/mobile/src/lib/tailnet.ts`, `__tests__/tailnet.test.ts`; manual on the iOS simulator against Tailscale's test control server: joined, and the app's connection probe reached the plane through the node; on a real iPhone 12 mini against Tailscale's control server: signed in, paired with the desktop plane over its tailnet address while the Tailscale app was offline, and reconnected after an app restart | no background behaviour; plain HTTP only; optional in builds (needs gomobile) |
| 5 | Android app node (gomobile, Kotlin native module) | ✅ | `scripts/build-mobile-tailnet.sh android`, `apps/mobile/android/app/src/tailnet`, `TestSandboxEnv`; manual on a real Android 11 phone against Tailscale's control server: signed in, joined the tailnet, paired with the desktop plane over its tailnet address and resumed with the saved login after an app restart. `net.Interfaces` worked, so no interface getter from Kotlin was needed | Wi-Fi to mobile data switch not run; no background behaviour; plain HTTP only; optional in builds (needs gomobile and an NDK) |
| 6 | HarmonyOS app node (Go `GOOS=openharmony` from OpenSlash/openharmony-go, unpatched Tailscale 1.106.4, RNOH C++ TurboModule) | ✅ | `scripts/build-ohos-tailnet.sh`, `apps/mobile/harmony/tailnet`, `TestSandboxEnv`; manual on a real HarmonyOS phone against Tailscale's control server: signed in, joined the tailnet, paired with the desktop plane by QR code (system scanner), reached it over its tailnet address, resumed with the saved login after an app restart, and kept working across Wi-Fi and mobile data. The node sets its own cache and temp dirs, does not bind sockets to an interface (the sandbox denies SO_MARK and `/proc/net/route`), and logs to hilog | arm64 only; no background behaviour; plain HTTP only |
| 7 | desktop on another network joins a remote plane through its own node; its agentd shares the node through the desktop's forwarder (`-plane-via`) | ✅ | `apps/desktop/tailnet.go`, `TestTailnetTarget`, `TestProbeWaitsForTailnetSignIn`, `TestRemoteTailscaleBeforeChoiceSavesNothing`; `docs/plane.md`; manual: a MacBook Air signed in from the plane form, switched to the plane's tailnet address and its agentd came online through the desktop's forwarder | app restart without a new sign-in not yet run; plain HTTP only |
| 8 | connect command waits for the machine: agentd reports progress (`agentd-progress.json`), `tandemesh-agentd wait` shows the Tailscale sign-in link or why the plane is not reached, both installers run it | ✅ | `cmd/tandemesh-agentd/progress.go`, `TestWaitShowsSignInThenConnects`, `TestAwaitTailnetPassesOnTheSignInLink`; manual: on a MacBook Air a standalone agentd with `-tailscale` showed the sign-in link through `wait`, which ended with "Connected" once the device was approved; against an unreachable plane it said so once and gave up with a hint; the rc.9 curl installer on the Air did the same end to end. A second agentd next to the desktop's joins as `<host>-2` instead of merging into it (`TestSecondAgentdOnTheSameHostGetsItsOwnMachine`); `uninstall` also removes the progress file and the Tailscale node; on rc.10 the Air's curl installer fetched rc.10 and joined as `guochenxiadeMacBook-Air-2` beside the desktop's machine | the PowerShell change is not run |

## Proposals (after the milestones)

Not scheduled. Each needs its ADR accepted before work starts.

| # | Proposal | Design | Notes |
|---|---|---|---|
| 1 | push notifications to the mobile app: the plane sends encrypted Web Push; a relay (`cmd/tandemesh-push`) forwards to APNs, FCM, Android vendor channels and HarmonyOS Push Kit; UnifiedPush without a relay | ADR 0007 (proposed, deferred) | until then: chat integrations and the in-app list |

## Next two weeks

| Week | Work | Outcome |
|---|---|---|
| 1 | WSS hub with lease resume; fence checks on event and finish endpoints (done) | daemons survive restarts; stale writes rejected |
| 1 | bindings and agents API + console (done) | configure sources without editing code |
| 2 | approvals in Slack (done) | `git push` can require a human |
| 2 | write-back outbox + GitHub comments | run results land back on the issue |

## Constraints and risks

| Item | Impact | Mitigation |
|---|---|---|
| Application Control blocks rebuilt daemon binaries on the dev host | local daemon e2e must use `go run` or a signed binary | CI on Linux; document the workaround |
| SQLite single writer | contention above ~100 concurrent runs | batch event writes; Postgres at M2 |
| Connector maintenance | long-term cost | three official adapters, plugin SDK |

## How to update this file

- Change a status in the same pull request that changes the behaviour.
- Link the commit or file that proves the status.
- Do not mark a task done without a test or a documented manual check.
- Keep the snapshot table consistent with the per-milestone tables.

- Direct work overview and pending approvals across devices (`TestWorkSnapshotScoped`, `TestDirectPermissionReplay`); device acceptance pending.
- Direct follow-ups: persistent, controller-managed FIFO with explicit handling of uncertain delivery (`TestDirectQueueRestart`, `TestDirectQueueAfterDetach`); device acceptance pending.
- Desktop system alerts: notifications, sound and icon badge for what needs a person, optionally for finished work (`TestAlertsFollowThePlane`, `TestTrackerTellsOnlyWhatIsNew`); Windows and Linux acceptance pending.
