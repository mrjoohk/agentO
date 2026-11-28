# B15 세션 port 설계 — 관리 실행을 AO 세션에 연결

문서 버전: 0.3.0  
작성일: 2026-11-02 (KST)  
개정일: 2026-11-12 (KST) — 8절 B15b 설계(CL-53~56). 0.2.0(2026-11-02): B15a 구현과 독립 리뷰(지적 11건), CL-50~52  
입력: 초안 v0.2.1 §11·§17.1(SEAM-01~05, 11, 12), `m0_upstream_findings.md`, AO v0.14.7 소스 조사(2026-11-02), `managedrun/engine/ports.go`  
관련: `uf.md` UF-36, `if_list.md` IF-05·IF-06·IF-08·IF-19

## 1. 목적과 범위

managedrun 엔진의 port(`Workspace`, `Worker`, `Reviewer`)를 AO의 실제 세션 위에 구현한다. AO 핵심 코드는 초안이 정한 연결 지점(SEAM) 안에서만 바꾼다(C-07).

- B15a(이번): 작업 공간·worker port, 완료 보고 해석, 세션별 환경 overlay, 관리 세션의 자동 입력 억제. 시험은 가짜 의존성으로.
- B15b(다음): 리뷰어 port(읽기 전용 Chat), 회전·인계(새 세션), 관리 세션 표시 열(SEAM-02 migration), daemon 배선(SEAM-11), 실제 CLI 실행(B00 나머지).

## 2. AO에서 확인한 사실 (요지, 경로는 `backend/internal/` 기준)

| 사실 | 근거 | 설계 영향 |
|---|---|---|
| worktree 경로는 `<DataDir>/worktrees/<project>/<session>`이고 세션 ID는 `Spawn`이 행을 만든 뒤 생긴다 | `adapters/workspace/gitworktree/workspace.go:2178-2186`, `storage/sqlite/store/session_store.go:118` | 엔진은 작업 공간을 만들기 전에 경로를 알 수 없다 → 경로는 `Create` 결과로 받는다 |
| `SpawnConfig.Branch`에 이미 있는 로컬 브랜치를 주면 그 tip을 그대로 체크아웃한다 | `gitworktree/workspace.go:1588-1605`, `commands.go:34` | 기준 SHA에 `ao/mr/<attempt>` 브랜치를 먼저 만들고 `Branch`로 spawn(핵심 변경 없음) |
| `ClientRequestID`가 있으면 같은 요청의 기존 세션을 돌려준다(다른 내용이면 409) | `session_manager/manager.go:989-998` | 작업 공간 생성의 멱등 키 = `managedrun:ws:<attempt>` |
| `Prompt`가 비면 Chat controller는 뜨지만 turn을 보내지 않는다 | `session_manager/chat_spawn.go:333`, `prompt.go:51-61` | spawn(작업 공간)과 첫 지시(worker 시작)를 나눌 수 있다 |
| 세션별 환경 주입 자리가 없다. 모든 실행(spawn, 재개, 동면 해제, 버전 재시작, 인터페이스 전환)이 `runtimeEnvChecked`를 지난다. 빈 값은 상속 변수를 덮는다 | `manager.go:6268-6304`, `adapters/chatdriver/processenv/processenv.go:14-55` | 이 함수 끝에 세션 ID로 찾는 overlay resolver를 둔다(SEAM-01) |
| 동기 spawn은 작업 트리 경로를 controller가 뜬 뒤에야(`markChatControllerSpawned`) 세션 행에 기록한다. 환경은 그 전에 만든다. 같은 함수는 배경 작업(제목 등)·정리·계정 이동 확인에서도 불린다 | `chat_spawn.go:229, 262-307`, `manager.go:6802`, `chat_spawn.go:138` (리뷰) | overlay는 경로·git 설정을 읽지 않고, 부를 때마다 같은 결과를 낸다(CL-50) |
| Claude Code 계열 harness는 작업 트리에 `.claude/settings.local.json`을 쓰고, 프로젝트 postCreate 명령이 돈다. Codex는 작업 트리에 파일을 쓰지 않는다 | `adapters/agent/claudecode/hooks.go:62-80`, `codex/hooks.go:187`, `manager.go:6725` | 첫 지시 전에 남은 변경이 있으면 Create가 거부한다(경로를 알린다) |
| 후속 지시: `Manager.SendSemantic(ctx, id, message, clientMessageID)` | `manager.go:4950` | worker 지시 전송, 멱등 키 = `RequestID` |
| turn 끝은 turn 행의 종료 상태로 안다. 프로세스 안 콜백은 없다 | `service/chat/controller.go:3466-3483`, `domain/conversation.go:94` | `Wait`은 turn 행을 polling(CDC는 깨우기용) |
| 관리 표시 열이 없다 | `store/session_store.go:305, 535-557` | B15a는 `ClientRequestID` 접두어 `managedrun:`로 판별, B15b에서 열 추가 |
| 자동 입력: lifecycle `sendOnce`, spawn 때 autoReview·자동 주입 복사, 사용량 자동 재개(사용자 HTTP로만), orchestrator 중계 | `lifecycle/reactions.go:929`, `manager.go:5721-5723`, `service/chat/usage_limit.go:46,95`, `manager.go:5955-5962` | 관리 세션이면 억제(SEAM-03·04) |
| AO 리뷰는 PR이 필요하다. 리뷰 전용 Chat은 review 행에 묶인다 | `review/review.go:338`, `migrations/0149_reviewer_chat_conversations.sql:37` | 리뷰어는 B15b에서 읽기 전용 Chat 변형으로 |

검토한 대안: 세션 없이 Chat 대화를 직접 시작하면 경로·환경을 직접 줄 수 있지만, 대화 표의 scope CHECK(session/project/review)를 바꾸는 표 재구성 migration이 필요하고 관리 worker가 AO 화면에 세션으로 보이지 않는다. 초안(SEAM-01)대로 AO 세션을 쓴다.

## 3. port 대응 (B15a)

| managedrun port | AO 구현 (`backend/internal/adapters/managedrunsession`) |
|---|---|
| `Workspace.Create(spec)` | ① `managedrun:ws:<attempt>` 세션이 이미 있으면 그 작업 트리(worker가 commit했어도). ② 없으면 프로젝트 저장소에 `refs/heads/<spec.Branch>`를 `spec.BaseSHA`에 만든다(있으면 같은 SHA여야 함, 동시 생성 경합은 다시 읽어 확인). ③ `Spawn{Kind: worker, Branch, Prompt: "", RequestedMode: chat, ClientRequestID, ClientRequestHash}`. ④ 첫 turn 전 작업 트리에 무시 규칙 밖의 변경이 있으면 거부(경로 최대 10개를 오류에). ⑤ 세션의 작업 트리 경로를 돌려준다 |
| `Workspace.Path(spec)` | 그 세션이 있으면 경로, 없으면 "" |
| `Workspace.Remove(info)` | 아직 지원하지 않음(오류). 엔진은 지금 작업 공간을 지우지 않는다. 정리 효과와 함께 B15b |
| `Worker.Send(start/repair/report_request)` | 세션에 `SendSemantic(id, instruction, RequestID)`. 같은 요청 ID는 두 번 전달되지 않는다. 요청 ID가 비면 거부 |
| `Worker.Send(rotate/handoff)` | B15a는 오류(엔진이 보류). B15b |
| `RequestWorker.Delivered(attempt, requestID)` | 그 요청 ID로 시작된 turn이 있는가(`TurnForClientMessage`) |
| `RequestWorker.WaitRequest(attempt, requestID)` | 그 turn이 종료 상태가 될 때까지 polling, 그 turn의 마지막 assistant 메시지를 `engine.ParseCompletionReport`로 해석. 사용량 한도는 turn의 `UsageLimit`에서 `Signal: quota`, 재개 시각. 세션이 먼저 끝나면(terminated·exited) 오류. adapter는 기억하는 것이 없다(재시작해도 같다) |
| `Worker.Wait(attempt)` | 오류: 어느 turn이 worker의 것인지는 요청 ID로만 안다(사람·다른 자동화도 세션에 쓸 수 있다). 엔진은 `WaitRequest`를 쓴다 |
| `Worker.State(attempt)` | 종료됨·exited·세션 없음 → gone, Chat `waiting_input`·blocked 또는 열린 승인·입력 요청 → blocked, active 또는 가장 최근 turn 진행 중 → busy, 그 밖(동면 포함) → idle |

환경(`Overlay`, session manager의 `EnvOverlay`로 등록): AO가 그 세션에 만드는 모든 환경에 세션 기록만 읽고 같은 결과를 낸다. 관리 세션이면 `envguard.WorkerEnv(기반, Options{})`(키·토큰 공백, 프롬프트 없음, credential helper 초기화, `gc.auto=0`, 일반 push 차단)에 `GIT_ALLOW_PROTOCOL=ao-managed-none`과 `protocol.allow=never`를 더한다. git은 이 변수가 있으면 목록 밖의 전송을 설정·`-c`와 무관하게 거부하므로 원격 설정을 읽지 않아도 push가 막힌다(`TestManagedEnvRefusesTransports`: 저장소가 `protocol.file.allow=always`와 명시 pushurl을 가져도 거부). 세션 기록을 읽을 수 없으면 관리 세션으로 본다(닫힌 쪽 실패, 경고 기록). 엔진은 지금처럼 작업 트리를 만든 뒤 자기 환경으로 사전 점검·push 차단 확인·감시 기준 기록을 하고, turn 뒤에 비교한다. `CLAUDE_CODE_OAUTH_TOKEN`(AO가 overlay 뒤에 더하는 구독 로그인)은 공백 대상이 아니다: 구독 인증이고 유료 API 키가 아니다.

## 4. 엔진 쪽 변경 (managedrun)

1. 작업 공간 경로는 `Create`가 돌려준 경로를 쓴다. `Path(spec)`는 만들기 전에 ""일 수 있다. 경로를 모르는 작업 공간 효과(target "")를 재조정할 때는 adapter에 `Path`를 다시 묻고, 경로가 있으면 그 작업 트리로 판단한다(기준에 있으면 done → 같은 Attempt가 이어 간다). 경로가 없으면 not_done(UF-36 규칙 8, `TestE2EWorkspacePathFromCreate`).
2. `engine.RequestWorker`(선택 interface, CL-51): worker가 구현하면 시작 효과의 재조정은 `Delivered(attempt, "start:<attempt>")`로 판단하고, not_done이어도 예약을 풀지 않아 같은 Attempt가 시작을 다시 보낸다(세션을 버리지 않는다). turn 대기는 `WaitRequest(attempt, TaskView.TurnRequest)`. `TurnRequest`는 `AttemptStarted`에서 `start:<attempt>`, `RepairSent`에서 새 필드 `RequestID`(`TestE2ERequestWorkerStartAndWait`).
3. `engine.ParseCompletionReport(text) (WorkerOutcome, bool)`: 마지막 메시지의 최상위 JSON 객체 가운데 status가 done·blocked·needs_input인 마지막 것(CL-52). 코드 블록·앞뒤 글은 허용하고, 다른 JSON 안의 객체는 보지 않는다. 없으면 `Status: none`(엔진이 보고 요청을 보낸다).

## 5. AO 쪽 변경 (B15a)

| 변경 | 위치 |
|---|---|
| `Deps.EnvOverlay`(`OverlayEnv(id, env) map`), `runtimeEnvChecked`의 두 반환 경로 끝에서 적용 | `session_manager/manager.go` |
| 관리 세션 판별 `domain.ManagedRunRequestPrefix`, `SessionRecord.IsManagedRun()` | `domain/session.go` |
| spawn 때 관리 세션은 autoReview·리뷰·CI 자동 주입을 끈다 | `manager.go` `seedRecord` |
| lifecycle 자동 전송 억제(`sendOnceSuppressed`, 기록을 읽지 못해도 억제하고 오류를 돌려준다) | `lifecycle/reactions.go` `sendOnce` |
| adapter: `Workspace`·`Worker`·`RequestWorker`, `Overlay`, 첫 지시 전 잔여 변경 확인 | `adapters/managedrunsession/` (신규: `session.go`, `overlay.go`, `residue.go`) |

시험: `adapters/managedrunsession`(가짜 AO는 실제 git 작업 트리를 만들고, AO 순서대로 경로를 기록하기 전에 환경을 만든다) — `TestEngineRunsOnAOSessions`(계획→적용 전 구간을 AO 세션으로), `TestCreateAndSend`, `TestWaitReadsReportAndQuota`, `TestStateMapping`, `TestOverlay`, `TestManagedEnvRefusesTransports`. `session_manager` — `TestSeedRecordTurnsOffAutomaticInputForManagedRuns`, `TestEnvOverlayFinishesLaunchEnvironment`. `lifecycle` — `TestSendOnceSuppressesManagedRunSessions`, `TestSendOnceFailsClosedOnUnreadableSession`.

## 6. 위험과 남은 일

- 사람·orchestrator(`ao send`)·cue·은퇴 알림 같은 다른 입력은 아직 관리 세션에도 들어간다(lifecycle `sendOnce`만 억제). 대기는 요청 ID로 하므로 보고를 잘못 읽지는 않지만, 그 turn이 작업 트리를 바꿀 수 있다(단일 prompter, SEAM-03, B15b).
- Claude Code 계열 harness의 hook 파일처럼 AO가 작업 트리에 남기는 파일은 무시 규칙에 없으면 Create가 거부한다. 해결: 저장소의 `.gitignore`·`.git/info/exclude` 또는 사용자 전역 무시 파일, 또는 작업 트리에 파일을 쓰지 않는 harness(Codex). 자동 무시는 공유 `info/exclude`를 바꾸므로 하지 않았다.
- 관리 세션의 agent는 git fetch·clone을 할 수 없다(CL-50). 의존성을 git으로 받는 빌드는 검증 profile(엔진 환경)에서 돈다.
- 동면(`HibernateIdleChats`)은 turn 사이에 controller를 멈출 수 있다. 다음 전송이 깨운다. 그 사이 상태는 idle로 본다.
- `WaitRequest`는 polling이다(기본 2초). B16에서 CDC로 깨운다.
- 작업 공간을 만들다 실패해 세션 행만 남으면(경로 없음) 재조정이 not_done으로 보고 예약을 풀어, 새 Attempt가 새 세션을 만든다. 남은 행은 AO에서 지운다(정리 효과는 B15b).
- 회전·인계, 리뷰어, 표시 열, daemon 배선(`Sessions`·`Conversations`의 실제 binding 포함)은 B15b. 그 전까지 관리 실행 전체 흐름은 실제 AO daemon에서 끝까지 돌지 않는다.

## 7. B15a 독립 리뷰 (구현을 보지 않은 리뷰어, 2026-11-02)

| # | 지적 | 조치 |
|---|---|---|
| 1 | (높음) 거부·미전송 시작이 세션 존재 때문에 '시작됨'으로 재조정되고 대기가 끝나지 않음 | `RequestWorker.Delivered`로 판단, 같은 Attempt가 다시 보냄(CL-51). 엔진 시험으로 거부·장애 둘 다 확인 |
| 2 | (높음) 동기 spawn에서 경로 기록 전에 환경을 만들어 모든 관리 세션이 '불완전' → 지시 거부 | overlay가 경로·설정을 읽지 않음, 전송 거부 제거(CL-50). 가짜 AO가 실제 순서를 따름 |
| 3 | 시험 주석이 증명하지 않은 것을 주장 | 시험 재작성, 엔진 수준 시험 추가 |
| 4 | 중첩 객체를 완료 보고로 읽음 | 최상위 객체만(CL-52) |
| 5 | daemon 재시작 뒤 overlay 표시가 없어 지시 거부 | 표시 자체를 없앰 |
| 6 | 배경 작업의 환경 계산이 표시를 덮음, 실행 경로마다 git 읽기 | 결정적·읽기 없는 overlay |
| 7 | 작업 공간 효과 재조정이 Attempt를 버리고 세션을 남김 | 재조정 때 `Path`를 다시 물음 |
| 8 | 재시작 뒤 대기가 아무 turn이나 읽음 | 요청 ID로만 대기(`TurnRequest`), adapter 상태 없음 |
| 9 | 대기가 세션 종료를 보지 않음 | 세션 종료면 오류 |
| 10 | `sendOnce` 억제가 기록 읽기 오류에 열림 | 닫힌 쪽으로 |
| 11 | 브랜치 경합, worker commit 뒤 재생성 거부 | 기존 세션 먼저, 경합은 다시 읽어 확인 |

## 8. B15b 설계 (2026-11-12)

B15a 이후 남은 것 가운데, 실제 AO daemon에서 관리 실행이 끝까지 돌기 위해 반드시 필요한 것만 B15b로 묶는다. 실행 API·투영·알림(daemon 안에서 Run을 만들고 승인하는 경로)은 B16이다.

### 8.1 AO에서 새로 확인한 사실 (2026-11-12 소스 조사)

| 사실 | 근거(`backend/internal/` 기준) | 설계 영향 |
|---|---|---|
| `SpawnConfig`에 기존 디렉터리를 작업 트리로 주는 필드가 없다. 경로는 항상 `<managedRoot>/<project>/<session>` | `ports/session.go:18-93`, `gitworktree/workspace.go:2178-2187` | 리뷰어는 AO 세션이 아니라 엔진이 만든 snapshot 작업 트리에서 CLI를 직접 실행한다 |
| 두 세션이 한 브랜치를 쓸 수 없다(`ErrBranchCheckedOutElsewhere`, API 409) | `gitworktree/workspace.go:1554-1564`, `service/session/service.go:1671` | 회전은 옛 작업 트리를 비우고 세션을 끝내 브랜치를 놓아준 뒤 새 세션을 띄운다. 작업 트리 경로가 바뀐다 |
| `Kill`은 깨끗한 작업 트리만 지운다. 더러우면 작업 트리를 남기고 세션만 종료(브랜치는 계속 묶임) | `session_manager/manager.go:2630-2815`, `gitworktree/discard.go:167-176` | 회전 전에 미커밋 상태를 commit 객체로 잡아 두고 옛 작업 트리를 깨끗이 만든다 |
| `RetireForReplacement`는 orchestrator 전용(stash → force destroy), Chat controller를 따로 멈추지 않는다 | `manager.go:2817-2915` | 쓰지 않는다 |
| Chat의 읽기 전용(`ReadOnly`)은 Codex만 sandbox로 강제한다. Claude ACP Chat에는 읽기 전용 수단이 없다 | `codexappserver/driver.go:714-720`, `claudeacp/driver.go:398-425` | 리뷰어를 Chat으로 돌리지 않는다 |
| AO의 TUI 리뷰어는 Claude를 읽기 도구 허용 목록 + 쓰기 거부 목록, Codex를 `--sandbox read-only`로 띄운다. 다만 PR·`review` 행·터미널 pane이 필요하다 | `adapters/reviewer/claudecode/claudecode.go:47-75`, `reviewer/codex/codex.go:122` | 같은 허용·거부 규칙을 headless 한 번 실행(`claude -p`, `codex exec`)에 쓴다 |
| 관리 세션 판별은 이미 `client_request_id`(마이그레이션 0172)에서 도출된다(`IsManagedRun`) | `domain/session.go:512-520`, `store/session_store.go:960` | 표시 열 migration은 하지 않는다(CL-53) |
| daemon은 `EnvOverlay`를 연결하지 않는다(시험만 설정) | `daemon/lifecycle_wiring.go:309-328` | **daemon에서 관리 세션을 띄우면 overlay 없이 돈다** → B15b에서 반드시 배선 |
| adapter의 `Sessions`·`Conversations`에 맞는 메서드가 그대로는 없다(`Spawn`은 int 두 개를 더 돌려주고, 대화는 conversation ID로 찾는다) | `manager.go:1000, 2619, 4965`, `store/conversation_store.go:1139-3247` | 얇은 wrapper(`AOSessions`, `AOConversations`)를 둔다 |

### 8.2 회전·인계: 새 세션, 새 작업 트리 (CL-54)

엔진은 회전(문맥 한도, push 감시 보류의 retry)과 인계(다른 binding)를 `Worker.Send(kind=rotate|handoff)`로 보낸다. AO에서는 같은 작업 트리에 새 세션을 붙일 수 없으므로, 회전은 새 작업 트리를 만들고 엔진이 그 경로로 옮긴다.

엔진(managedrun):
- 선택 interface `engine.SessionRotator { Rotate(ctx, WorkerRequest) (WorkspaceInfo, error) }`. worker가 구현하면 `sendRepair`는 새 세션 종류에서 먼저 `Rotate`를 부르고, 받은 경로로 환경 확인(사전 점검·push 차단·감시 기준)을 하고, `RepairSent`에 `Workspace`(새 경로)를 남긴다. 도출은 그 값으로 `TaskView.Workspace`를 바꾼다. 같은 요청 ID로 다시 부르면 같은 결과(장애 뒤 재시도).
- 구현하지 않는 worker(독립 실행)는 지금처럼 같은 작업 트리에서 새 세션.

adapter(AO), 요청 ID `R` = `<attempt>:<seq>`:
1. 회전 ref `refs/managedrun/rotate/<attempt>/<seq>`가 없으면: 현재 세션의 작업 트리에서 `gitx.FreezeCandidate`(기준 = 그 작업 트리의 HEAD, 거르지 않음)로 미커밋 상태 전체(무시 규칙 밖)를 commit으로 잡고 그 ref에 CAS로 기록한다. 무시된 파일(빌드 출력 등)은 옮기지 않는다.
2. 옛 세션이 살아 있으면 작업 트리를 HEAD로 되돌리고(`reset --hard`, `clean -fd`) `Kill` — 깨끗하므로 작업 트리가 지워지고 브랜치가 풀린다.
3. `managedrun:ws:<attempt>:<R>`로 같은 브랜치에 새 세션 spawn(멱등). binding이 바뀌면(인계) 그 harness.
4. 새 작업 트리가 회전 ref의 부모(HEAD)이고 첫 turn 전이며 무시 규칙 밖의 변경이 없으면, `read-tree -m -u HEAD <capture>` 뒤 `reset -q`로 미커밋 상태를 되살린다. 이미 되살렸으면(변경이 capture와 같으면) 건너뛴다.
5. 새 경로를 돌려준다.

현재 세션 찾기(`Send`·`Delivered`·`WaitRequest`·`State`·`Path`): 회전 ref 가운데 seq가 가장 큰 것의 세션, 없으면 `managedrun:ws:<attempt>`. adapter는 여전히 상태를 갖지 않는다(git ref와 AO 기록에서 도출).

### 8.3 리뷰어 port: headless CLI 한 번 실행 (CL-55)

`managedrunsession.CLIReviewer`가 `engine.Reviewer`를 구현한다.
- 엔진이 만든 snapshot 작업 트리(`ReviewRequest.Workspace`)를 작업 디렉터리로, `ReviewRequest.Env`를 환경으로(관리 overlay, 추가로 `GIT_ALLOW_PROTOCOL`) CLI를 한 번 실행한다. AO 세션·`review` 행·PR을 쓰지 않는다.
- 명령은 binding별 argv(설정). 기본값: Claude `claude -p --output-format text --permission-mode default --allowedTools <읽기 도구> --disallowedTools <쓰기 도구>`, Codex `codex exec --sandbox read-only --skip-git-repo-check -`. 지시는 표준 입력으로.
- 지시문은 `review.RenderBrief(Brief)`(결정적, managedrun): brief JSON과 출력 형식. 결과는 `review.ParseResult(text)`: 최상위 JSON 객체 가운데 `verdict`와 `findings`가 있는 마지막 것(CL-52와 같은 규칙).
- 시간 상한(기본 20분)을 넘기면 프로세스 트리를 끝내고 오류. 오류는 엔진이 `ReviewCompleted{Valid:false}`로 남긴다.
- 쓰기는 CLI 권한으로 막고, 엔진이 리뷰 뒤 `CheckIntegrity`와 감시 설정 비교로 다시 확인한다(막지 못해도 리뷰가 무효가 된다).

### 8.4 단일 prompter (SEAM-03, CL-56)

관리 세션의 대화에 turn을 넣을 수 있는 것은 엔진뿐이다. 2026-11-12 조사로 확인한 입력 경로: `ao send`(orchestrator 중계 포함), `ao send --steer`, cue 실행, lifecycle 반응(B15a에서 억제), 보고 전달, 사용량 한도 자동 재개(사람이 켠 turn만), 데스크톱·모바일 채팅 입력(보내기, steer, 대기열 올리기, 편집, 다시 시도, 곁가지 질문), 인터페이스 전환(TUI로 바꾸면 터미널 키 입력, 전환 outbox 재생). 은퇴 알림은 orchestrator에만, automation은 새 세션만 만든다.

- 엔진 표시: context 값 `domain.WithManagedRunEngine(ctx)`. daemon의 `AOSessions.Send`만 붙인다. HTTP 요청은 만들 수 없다. `clientMessageID`는 클라이언트가 고르므로 표시로 쓰지 않는다.
- 거부 지점(관리 세션이고 엔진 표시가 없으면 `ErrManagedRunInput`):
  1. `Manager.send` 맨 앞 — `ao send`, 중계, cue, lifecycle, 전환 재생.
  2. `Manager.SendSemantic` 맨 앞 — 보고 전달 등 엔진이 아닌 semantic 전송.
  3. Chat 서비스 입구: `Service.Send`, `Steer`, `SteerOrSend`, `PromoteQueued`, `EditMessage`, `retryTurn`(수동 다시 시도와 자동 재개), `SendSideQuestion`, `SetTurnAutoResume`. 엔진 경로인 `relayChatTurn`은 그대로 둔다.
  4. `StartInterfaceTransition` — 관리 세션은 Chat에 머문다(터미널 입력 차단).
- 허용: 승인·입력 요청에 답하기, 중단(interrupt). turn을 만들지 않는다. 권한 요청은 P0에서 사람에게 올리므로(문제 정의 4절) 답할 수 있어야 한다. 엔진은 `PendingInteractions`를 blocked로 본다.
- HTTP는 409와 `MANAGED_RUN_SESSION`(사람이 이유를 알 수 있게).

### 8.5 daemon 배선 (SEAM-01, SEAM-11의 앞부분)

- `startSession`의 `sessionmanager.Deps`에 `EnvOverlay: &managedrunsession.Overlay{Sessions: ...}`.
- `managedrunsession.AOSessions`(Manager + Store), `AOConversations`(Store, 세션 → 대화 → turn) wrapper와 시험.
- 엔진 Controller를 daemon이 만들고 재조정하는 것(SEAM-11)과 HTTP 명령은 B16에서 한다: B15b까지는 daemon 안에서 Run을 시작하는 경로가 없다.

### 8.6 하지 않는 것

- 관리 세션 표시 열(CL-53).
- `Workspace.Remove`: 엔진이 아직 작업 공간을 지우지 않는다(취소 뒤 정리 효과와 함께, 후속).
- 인계 결정의 엔진 연결(`router.DecideHandoff`): adapter는 인계를 회전과 같은 방식으로 지원하지만, 엔진이 인계를 고르는 경로는 B11.

### 8.7 구현 (2026-11-12)

| 변경 | 위치 | 시험 |
|---|---|---|
| `engine.SessionRotator`, `RepairSent.Workspace`(도출이 `TaskView.Workspace`를 바꿈). 회전 뒤 새 세션 확인이 저장소 오류 아닌 오류로 끝나면 push 감시 보류(`… the rotated session could not be checked`)로 남겨 retry가 다시 회전한다(옛 작업 트리는 이미 없고 새 것은 기록 전이므로 수리로 이어 가면 안 된다) | managedrun `engine/ports.go`, `engine/task.go`, `fact/payload.go`, `fact/derive.go` | `TestE2ERotationMovesWorkTree`, `TestE2ERotationCheckFailureRotatesAgain` |
| 리뷰어 지시문·결과 해석 | managedrun `review/prompt.go` | `TestParseResultTopLevelLast`, `TestRenderBriefDeterministic` |
| headless CLI 리뷰어, 프로세스 트리 helper 공개 | managedrun `clireview/`, `validate/tree.go` | `TestReviewRunsInSnapshotWithManagedEnv`(작업 디렉터리·관리 환경·지시문), `TestReviewErrors`(결과 없음·실패·시간 초과), `TestDefaultCommands` |
| 회전(`Rotate`), 현재 세션 찾기, 회전 지시 수락 | AO `adapters/managedrunsession/rotate.go`, `session.go` | `TestRotateCarriesUncommittedWork`, `TestRotateRefusals`, `TestEngineRotatesOnAOSessions`(엔진 → adapter → 실제 git, 보류 → retry → 회전 → 적용 승인 대기) |
| daemon wrapper | AO `adapters/managedrunsession/aowiring.go` | `TestAOConversations`, `TestAOSessionsMarksEngineSends` |
| 엔진 표시·거부 오류 | AO `domain/session.go` | — |
| 단일 prompter | AO `session_manager/manager.go`(`send`, `SendSemantic`), `interface_transition.go`, `service/chat/`(13개 입구와 `refuseManagedInput`) | `TestManagedRunSessionsTakeInputOnlyFromTheEngine`, `TestManagedRunSessionsStayInChat`, `TestManagedRunConversationRefusesOtherInput` |
| HTTP 409 | AO `httpd/envelope/envelope.go` | `TestWriteError_ManagedRunInputIsConflict` |
| daemon overlay 등록 | AO `daemon/lifecycle_wiring.go` | daemon 시험 전체(회귀) |
| 시험 격리: adapter 시험 git이 사용자 기본 무시 파일을 읽지 않음 | AO `adapters/managedrunsession/session_test.go` | B15a 재실행 |

구현 중 바뀐 것:
- `WaitRequest`는 시작할 때 한 번 현재 세션을 찾는다(엔진은 turn 사이에만 회전한다). 매 polling마다 git을 부르지 않고, 문맥 종료가 git 오류로 바뀌지 않는다.
- 회전 capture commit의 시각은 고정값(2026-01-01 UTC)이다. git은 epoch 0을 날짜로 받지 않는다.
- session manager `send`의 관리 세션 확인은 세션 기록을 한 번 더 읽는다. AO 시험 `TestSend_NoNudgeWhenBlockedAppearsBeforeNudge`는 읽기 순서(4번째 읽기에서 blocked로 바뀜)를 고정해 두었으므로, 그 순서를 5번째로 고쳤다(시험이 덮는 창 — 마지막 poll 뒤, nudge 전 — 은 같다). 비관리 세션의 전송마다 SQLite 읽기 하나가 더해진다.
- Windows 시험 전체에서 AO 자체의 실패가 Chat 서비스 4, HTTP 4, daemon 1건 더 나왔다(경로에 `C:`가 들어가는 디렉터리 이름, 파일 잠금 등). 모두 수정 전 기준 commit에서도 실패한다(`b15b_verify_windows.cmd`가 기준 commit에서 확인).

남은 것(B16 이후): 엔진 Controller를 daemon에서 만들고 AO 재조정 뒤에 재조정(SEAM-11), 실행 명령 HTTP API와 투영·알림, `clireview`의 binding 설정과 실제 CLI 실측(Claude `-p`의 허용 목록이 headless에서 쓰기를 실제로 거부하는지, Codex `exec`의 출력 형식), `WaitRequest`의 CDC 깨우기.

검증(2026-11-12, 사용자 PC): `managedrun\scripts\b15b_verify_windows.cmd` — 빌드·vet·B15b 시험·손댄 패키지 시험 전체·managedrun 전체 통과, 알려진 Windows 실패 18건은 기준 commit에서도 실패. 미해결 1건: AO 시험 `TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`(100ms 기한)가 스크립트의 부하 아래에서만 실패한다(조용한 상태의 짝 비교 16회씩 체크아웃·기준 commit 모두 통과). 자세한 것은 `evaluation_plan.md` 6.5절.
