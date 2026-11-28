# M0 확인 결과 — AO v0.14.7 소스 기준

문서 버전: 0.1.0  
작성일: 2026-10-29 (KST)  
대상: OrchestratorInc/agent-orchestrator 태그 v0.14.7, commit `e16e6f002213131036762c7e045580ae6d69a99e` (원격 태그와 일치 확인)  
연결 문서: `reference/agent_orchestrator_design_draft_v0_2.md` §3·§17, `review_docs/agent_orchestrator_design_v0_1_workflow_review.md` 4장

## 확인 방법과 한계

- 소스와 저장소 문서를 읽어 확인했다. 네 영역(이벤트·원격·인증 / lifecycle·리뷰 / 세션·환경·모드 / 저장소·코드 관례)을 나눠 조사하고, 설계에 큰 영향을 주는 주장은 원문 줄을 직접 다시 대조했다(표의 '직접 대조' 열).
- **빌드·실행은 하지 않았다.** AO는 Go 1.27.1을 요구하는데(`go.work:1`), 이 작업 환경에서는 Go 모듈 프록시(proxy.golang.org)가 정책상 차단되어 toolchain과 의존 모듈을 받을 수 없었다. Windows 실행 확인도 하지 않았다.
- 경로는 저장소 루트 기준이다. `B/` = `backend/internal/`.

## 1. 요약

| # | 확인 항목 | 결과 | 핵심 근거 | 직접 대조 | 설계 반영 |
|---|---|---|---|---|---|
| 1 | SSE 재연결 replay | **있음.** `after=<seq>`·`Last-Event-ID`로 `change_log`를 다시 보낸다. payload는 부분 정보(무효화 힌트), 보존 7일 또는 10만 행을 넘은 cursor는 공백을 알리지 않고 건너뛴다. 전역 스트림 | `B/httpd/events.go:168-183`, `B/cdc/retention.go:12,22` | ✓ | §14.2·§14.4: 이벤트는 무효화 신호, 재연결 때 snapshot 재조회. 관리 실행 사실은 자체 seq로 공백 판정 |
| 2 | 원격 host | '원격'은 다른 기계의 AO daemon 전체(self-hosted remote, tunnel)이며 원격 worker 실행은 아니다. 세션에 host 필드 없음. daemon 단위 id `h_<uuid>`만 있음. `cloud/`는 별도 호스팅 control plane | `docs/self-hosted-remote.md:3-4`, `B/mobilebridge/identity.go:43-57`, `B/domain/session.go:267` | — | §14: HostRef는 관리 실행 모델에 새로 둔다. 원격 실행은 신규 범위 |
| 3 | 호출자 주체 | **없음.** loopback은 무인증(브라우저 Origin 검사만). LAN·tunnel은 페어링 비밀번호 또는 계정 토큰(계정의 모든 기기 공유) 중 하나. spawn·send·approve·merge가 그 비밀로 원격 가능. 기기별 토큰은 계획 단계 | `B/httpd/auth.go:302-318`, `B/httpd/controllers/mobile.go:849-896`, `docs/adr/0003-unauthenticated-identity-probe.md:20` | — | D26 유지: 원격 approve unsupported. 로컬 owner 승인 경로는 신규 |
| 4 | 명령 멱등성 | 경로별. spawn·delegate는 `clientRequestId`(세션 행에 unique 저장, 다른 요청이면 409), Chat은 `clientMessageId`. `/send`·승인 resolve에는 키 없음. 범용 receipt 없음 | `B/session_manager/manager.go:1610-1617`, `B/storage/sqlite/migrations/0172_client_task_requests.sql:3-6` | — | 관리 spawn은 `clientRequestId`=Attempt ID로 멱등 처리. CommandReceipt는 신규 |
| 5 | 정확한 기준 SHA로 worktree 생성 | **불가.** `SpawnConfig`에 `Branch`는 있으나 SHA·base 필드 없음. 기본은 `defaultBranch`(fetch 후). 기존 로컬 브랜치를 주면 그대로 체크아웃 | `B/ports/session.go`(SpawnConfig), `B/adapters/workspace/gitworktree/commands.go:34-48`, `workspace.go:1579-1597` | ✓(필드) | §17.1 접점 SEAM-01: 관리 실행이 `refs/heads/ao/mr/<attempt>`를 기준 SHA에 만든 뒤 `Branch`로 spawn(추론, 실측 필요) 또는 SpawnConfig에 `BaseSHA` 추가 |
| 6 | worktree 위치 | `<DataDir>/worktrees/<project>/<session>`, DataDir = `$AO_DATA_DIR` 또는 `~/.ao/data`. **AO_DATA_DIR로 이동 가능** | `B/config/config.go:700-720`, `workspace.go:2178-2187` | ✓ | D23 실현 가능: AO_DATA_DIR을 저장소 드라이브의 짧은 경로로 |
| 7 | agent 환경 | **daemon 전체 환경 상속.** 정리는 AO 관리 계정 세션에서만(자격 변수 공백 처리). 프로젝트 env는 overlay, 빈 값 허용 | `B/config/config.go:546-552`, `B/adapters/agentaccount/claude.go:36-67`, `B/domain/projectconfig.go:228-241` | ✓ | §11.2: 관리 세션 overlay로 API 키·게시 토큰 공백 처리, AT50로 실측 |
| 8 | publish 통제 | 프롬프트 지시뿐. worker 프롬프트는 이슈 작업에서 push·PR을 지시하지만 "자격·원격·권한만으로 게시를 허가하지 않는다, local-only 지시가 우선"도 있음. 기술적 차단 없음 | `B/session_manager/prompt.go:65,71,128-129,285` | — | §8.4 push 차단(프로세스 범위 git 설정) + 관리 worker 프롬프트에 local-only 명시 |
| 9 | 모드와 신호 | Chat 드라이버 16종(claude-code는 claude-agent-acp, codex는 app-server). 구조화 이벤트 `turn.completed`, `approval.requested`, `input.requested`, `usage`, `account.rateLimits` 등. 승인 resolve HTTP 경로 있음 | `B/adapters/chatdriver/registry/registry.go:85-127`, `B/ports/chat.go:946-1015` | — | §11.1: 관리 worker는 Chat 기본 |
| 10 | 권한 모드 | `approvalMode` = default / accept-edits / auto / bypass-permissions(빈 값 = auto). **Codex는 default와 bypass가 모두 `--dangerously-bypass-approvals-and-sandbox`**. 비bypass TUI worker는 권한 대화에서 무기한 blocked 가능 | `backend/pkg/agentruntime/command.go:185-208`, `B/adapters/agent/claudecode/hooks.go:37-42` | ✓ | §11.1: Codex default 금지, 권한 요청은 사용자에게(P0), 자동 결정은 P1 |
| 11 | 작업 공간에 쓰는 파일 | Claude: `.claude/settings.local.json`(hook 12개) + 자기 무시 `.claude/.gitignore`. 첨부는 공용 `info/exclude`에 추가. **원본 저장소에 `extensions.worktreeConfig=true` 설정** | `B/adapters/agent/claudecode/hooks.go:11-74`, `workspace.go:2065-2080` | ✓(worktreeConfig) | §10.1 후보 고정에서 AO 관리 파일 제외. worktree 단위 git 설정 사용 가능 |
| 12 | provider 전환 | **있음.** `POST /sessions/{id}/provider-switch`. 같은 세션·worktree·branch 유지, AO 기록으로 만든 인계 노트를 새 스레드에 넣음. idle에서만. native 맥락·실행 중 도구 호출은 이전 안 됨 | `B/httpd/controllers/conversations.go:156`, `B/session_manager/provider_switch_tui.go:14-187`, `B/service/chat/handoff_note.go:125-200` | ✓(경로) | §12.3: idle이면 재사용 + HandoffPackage 보강, 아니면 체크포인트에서 새 작업 공간 |
| 13 | Windows 프로세스 트리 | TUI(ConPTY)는 Job Object 없음, host와 직속 자식만 종료. Chat provider host는 Job Object(KILL_ON_JOB_CLOSE) + `taskkill /T /F` | `B/adapters/runtime/conpty/runtime.go:262-315`, `B/adapters/chatdriver/persistenthost/child_windows.go:20-112` | — | §11.1: Windows 관리 worker는 Chat 기본 |
| 14 | 자동 재프롬프트 경로 | lifecycle의 모든 nudge(CI 실패·리뷰 댓글·변경 요청·병합 충돌)는 `lifecycle.Manager.sendOnce` 한 곳을 지난다. 세션 단위 스위치는 CI·리뷰만, 병합 충돌은 없음. spawn은 둘 다 true로 고정 | `B/lifecycle/reactions.go:929-995`, `B/session_manager/manager.go:5721-5723` | ✓ | §17.1 접점 SEAM-03: 관리 세션이면 sendOnce에서 억제·라우터 전달(`sendOnceSuppressed`, nil error) |
| 15 | 그 밖의 자동 입력 | orchestrator의 `ao send` 중계, worker 보고, Chat 사용량 한도 자동 재개(턴 단위 옵트인), 오래된 harness의 idle 재시작, 전송 뒤 Enter 재입력 | `B/session_manager/prompt.go:230`, `B/service/chat/usage_limit.go:44-46`, `B/session_manager/tui_version_refresh.go:24-32` | — | 관리 세션: orchestrator 없음, 사용량 자동 재개 끔, 버전 재시작은 보류 조건에 포함 |
| 16 | autoReview | 프로젝트 기본값이 spawn 때 복사. 세션 단위 끄기 `PUT /sessions/{id}/auto-review`. PR 필수 | `B/autoreview/coordinator.go:122-150,240-257`, `B/httpd/controllers/sessions.go:261` | — | 관리 세션 spawn 직후 끔(또는 spawn 인자 추가) |
| 17 | AO 리뷰의 로컬 후보 지원 | **불가.** 추적 중인 PR 필수, 대상은 PR head, 결과는 PR 댓글로 전달. reviewer는 worker의 작업 공간에서 실행되고 읽기 전용은 프롬프트 규칙 | `B/review/review.go:337-339`, `B/review/planner.go:44-61`, `B/review/prompt.go:47-55` | — | §10.3: 관리 실행 리뷰는 자체 수행, 별도 snapshot 작업 공간 + 사후 무결성 |
| 18 | blocked 세션 규칙 | 아키텍처 원칙이며 `sessionguard`가 집행: 자동 전송은 blocked 세션에 입력하지 않는다 | `B/domain/activity.go:11-16`, `B/sessionguard/guard.go:138-156,342-356` | ✓ | §10.5 전송 조건 |
| 19 | 알림 | 6종(needs_input 등). 새 종류는 상수·enrich·CHECK 제약 재구성 migration·DTO·OpenAPI·프런트 수정이 필요. needs_input 외에는 PR URL 요구 | `B/domain/notification.go:11-43`, `B/notify/enrich.go:23-25` | — | §16 알림: P0는 needs_input 계열 재사용, 새 종류는 B16 |
| 20 | 상태 도출 | `pkg/contract`의 고정 switch. 확장 지점 없음. 별도 도출 필드를 붙이는 선례: `SessionStatusReadiness` 선택 인터페이스 | `backend/pkg/contract/status.go:107-137`, `B/service/session/service.go:1540-1545` | — | 관리 실행 상태는 별도 필드로 붙이고 contract는 건드리지 않음 |

## 2. 저장소·코드 관례 (관리 실행 모듈이 따를 것)

- **도메인 스타일:** ID와 enum은 별도 string 타입, enum은 `Valid()`. 시간은 주입한 UTC clock. 오류는 패키지 sentinel + `Validate()`. ID는 주입한 `NewID func() string` + 접두어(표준 라이브러리 선례: `crypto/rand` + hex). 의존성은 `Deps` 구조체 + `New(Deps)`. 시험은 같은 패키지의 손으로 쓴 fake, 표준 `testing`만 사용(testify 미사용). (`B/domain/session.go:8-17`, `B/service/automation/service.go:21-61`, `B/lifecycle/manager_test.go:23-55`)
- **영속화(후속 adapter):** goose migration(`YYYYMMDDHHMMSSsss_name.sql`, `npm run migration:create`) + `shippedMigrations` 등록, 영역별 sqlc query 파일, `writeMu` + `inTx`. CDC는 DB trigger만, 새 이벤트 종류 대신 기존 `session_updated`에 `kind` 필드(전체 change_log 재구성 회피). 낙관적 동시성은 DB가 관리하는 `revision`. (`0078_session_interface_transitions.sql:55-86`, `0144_session_revision.sql`)
- **git:** 공용 git helper는 없고 `internal/process`의 `CommandContext`가 공용 primitive다. backend lint(forbidigo)는 그 밖의 `exec.Command`를 금지한다. git 환경은 `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=Never`. 임시 `GIT_INDEX_FILE` → write-tree → commit-tree → update-ref로 `refs/ao/preserved/<session>`을 만드는 선례가 있다. `update-ref -d <ref> <old>` CAS 삭제 선례. patch-id·trailer 사용 없음. (`B/adapters/workspace/gitworktree/workspace.go:1033-1159,2320-2343`, `backend/.golangci.yml:85-88`)
  - 관리 실행 모듈은 git 실행을 `GitRunner` 포트로 받고, 단독 시험용 os/exec 구현을 둔다. AO 통합 때는 backend adapter가 `internal/process`로 구현한다.
  - ref namespace는 기존 `refs/ao/preserved`, `refs/ao/pr`과 겹치지 않게 `refs/ao/runs/<run>/…`를 쓴다.
- **시작 재조정:** 장기 연산은 phase enum을 가진 saga 행 + '활성 1개' 부분 unique index로 모델링하고 daemon 시작 때 복구한다(`ReconcileStartupSafety`, `ReconcileBackground`). (`B/daemon/daemon.go:851-864,1118-1150`, `B/session_manager/manager.go:4186-4280`)
- **기존 개념 부재:** 계획·태스크 DAG·예산·승인 워크플로 모델은 없다. 표시용 `ConversationPlan`, PR merge의 `ExpectedHeadSHA`, 리뷰 `ReviewRun`이 가장 가까운 개념이다.
- **lint:** revive `exported`(공개 심볼 doc comment 필수), govet, errorlint, gosec, gocritic, goimports local prefix `github.com/aoagents/agent-orchestrator`.

## 3. 모듈 배치 조건

- `go.work`는 `./backend`, `./cloud`만 쓴다. 루트에 `./managedrun`을 두는 것 자체는 충돌이 없다.
- 모듈 경로 `github.com/aoagents/agent-orchestrator/managedrun`. go 버전은 go.work(1.27.1) 이하. 이 환경에서 빌드하려고 `go 1.24`로 둔다.
- Go `internal` 규칙 때문에 managedrun은 `backend/internal/*`를 import할 수 없다. 자체 ID 타입을 두고, AO 쪽 adapter가 둘을 잇는다.
- backend가 managedrun을 import하는 시점부터: backend/go.mod에 `require … v0.0.0` + `replace … => ../managedrun`, `test/cli/Dockerfile`에 COPY 추가, CI(`.github/workflows/go.yml`, `cli-e2e.yml`)의 경로 필터와 fmt/vet/test/lint 작업에 managedrun 추가.
- 디렉터리 이름으로 `dist/ out/ build/ bin/ vendor/`를 쓰지 않는다(루트 .gitignore).

## 4. 검토 문서(4장) 판정의 정정

| 검토 문서의 판정 | M0 결과 |
|---|---|
| SSE cursor/replay: 불일치 의심 | replay는 있다(`after`·`Last-Event-ID`). 다만 payload가 부분 정보이고 보존 기간 초과 시 공백을 알리지 않는다. 설계 결론(이벤트는 무효화 신호, 재연결 때 snapshot)은 그대로 유효하다 |
| 세션 중 다른 provider 전환: 확인 못 함 | 있다(`provider-switch`). idle에서만, 같은 작업 공간 유지, 인계 노트로 맥락 전달 |
| 원격 host: 미확인 | '원격'은 다른 기계의 daemon 전체다. 원격 worker 실행 기능은 없다 |
| worktree 위치 설정: 미확인 | `AO_DATA_DIR`로 이동한다 |

## 5. 남은 M0 항목

| 항목 | 이유 | 담당 |
|---|---|---|
| Go 1.27.1로 AO backend 빌드·시험 | 2026-10-30 사용자 PC(`b00_ao_windows.cmd`): v0.14.7 commit 확인, Go 1.27.1 자동 설치, backend `go build`·`go vet`, `ao.exe` 빌드, managedrun을 AO 작업 공간에 넣어 `go vet`·빠른 시험 통과. AO CI의 Windows 시험(`windows-workspace`, race 없이, 터널 시험 제외)은 시험 환경을 CI와 맞춘 뒤(아래 세 항목) 모두 통과 | 완료(B00). 로그: `managedrun\scripts\b00_ao_windows.log`, `b00_ao_windows.codex.log` |
| PC의 `bash`가 WSL 실행기 | PATH에서 `C:\Windows\System32\bash.exe`(WSL, 배포판 없음)가 Git Bash보다 먼저 잡혀 AO의 bash 시험 3개가 실패. 검증 profile이나 worker가 `bash`를 부르면 같은 일이 생긴다 | 스크립트는 그 실행에서만 Git Bash를 앞에 둔다. 검증 profile은 bash 경로를 명시해야 한다(B06) |
| 프로세스 시작이 느림 | git·시험 프로세스 시작이 Linux보다 수십 배 느리다(managedrun `engine` 571초). 1초 안에 하위 프로세스를 기대하는 AO 시험 1개가 실패 | 시간 상한 수치(D19)와 worker 시작 대기에 반영(B00 측정) |
| Codex 계정 폴더의 상위 ACL | AO는 Codex 계정 폴더의 상위 폴더에 다른 주체의 쓰기 권한이 있으면 거부한다. 이 PC의 `%TEMP%`(`C:\Users\user\AppData\Local\Temp`)에는 `CodexSandboxUsers`와 SID 두 개의 수정(M) 권한이 있다(Codex CLI의 Windows 샌드박스가 넣은 것으로 보임). 그래서 임시 폴더를 쓰는 AO 시험 1개가 실패한다. AO가 실제로 쓰는 `%USERPROFILE%\.ao`·`.codex`의 상위(`C:\Users\user`, `C:\Users`)에는 그런 쓰기 권한이 없다 | `%TEMP%` 권한은 바꾸지 않는다. 그 시험만 `%LOCALAPPDATA%\ao-b00-tmp`를 임시 폴더로 써서 재실행(`b00_ao_windows.cmd codex`). 관리 실행이 Codex worker를 쓸 때 실제 계정 폴더로 다시 확인(B00 나머지) |
| Windows에서 Chat 관리 worker 실행, 권한 모드별 동작, 환경 overlay의 빈 값 덮기 실측 | 실행 환경 없음 | B00, AT50·AT51 |
| 기준 SHA에 만든 로컬 브랜치로 spawn하는 우회 방법 실측 | 코드 읽기 기반 추론 | B05 |
| 대표 프로젝트의 빌드·시험 시간, 시험 결과 형식 | 측정 필요(D19 수치) | B00 |
| `AO_DATA_DIR`을 저장소 드라이브로 옮겼을 때의 동작(데이터·worktree 동시 이동, 기존 데이터) | 실측 필요 | B00 |
| 관리 세션 표시 속성(세션 라벨) 추가 방식 | `SessionRecord`·`SpawnConfig`에 라벨 없음, migration 필요 | B15 |
| 소유자를 기록하지 않는 드라이브(K:)의 저장소 | 2026-10-30 실측: git이 `dubious ownership`으로 거부. `b00_ao_windows.cmd`는 그 실행의 git에만 `safe.directory`(환경 변수, 전역 설정 변경 없음)를 준다. 제품 쪽 결정은 `clarification_log.md` OQ-10 | B00·B01 |
