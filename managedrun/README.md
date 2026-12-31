# managedrun — 관리 실행 도메인 코어 0.1

AgentO 설계 초안 v0.2(`reference/agent_orchestrator_design_draft_v0_2.md`)의 첫 수직 단면(§18.3)이다. 승인된 계획을 worker에게 나눠 맡기고, 실제 검증과 독립 리뷰를 거친 결과만 직렬로 통합한 뒤, 사용자의 최종 승인을 받아 로컬 브랜치에 적용하는 흐름을 AO와 분리된 Go 모듈로 구현했다. AO에 붙이는 adapter·서비스·API·화면은 AO 체크아웃(`upstream/agent-orchestrator`) 쪽 변경으로 있고, 이 저장소에는 `upstream/patches/`의 누적 patch로 남는다(6절).

- 모듈 경로: `github.com/aoagents/agent-orchestrator/managedrun` (AO 저장소 루트의 `managedrun/`에 두는 것을 전제로 한다)
- 의존: Go 표준 라이브러리만. 외부 모듈 없음
- 요구 환경: Go 1.24 이상, **git 2.40 이상**(`merge-tree --write-tree --merge-base`). Windows는 Git for Windows 2.40 이상
- 설계 문서: `rd/` (REQ → IF → UF → 시험 대응은 `rd/uf_if_coverage_review.md`, 수용 시험 대응은 `rd/evaluation_plan.md`, 진척은 `rd/progress.md`, 지금 상태와 다음 일은 `rd/HANDOFF.md`)

## 1. 흐름

```
CreateRun ─ 계획 검사(plan.Lint, 기준 commit의 submodule·LFS 점검) ─ PlanProposed
ApprovePlan ─ digest·request revision·정책 버전 결박 ─ PlanApproved
Step 반복(engine.RunUntilQuiescent)
  재조정 → (기록 전에 끝난 적용 기록) → 기준선 검증 → (구독 한도 재개) → (적용) → 통합 검증
  → (통합 실패 처리: 귀속 → 이전 버전으로 되돌림) → 통합 → 라우팅 → (계약 결함 후속) → stale 재오픈
  → 예약 → 태스크 진행 → 최종 패키지
  태스크 진행: 작업 공간 → 세션 환경·push 차단 확인·감시 설정 기준 기록 → worker 시작 → 보고 대기
             → (수리 전송. 회전·인계는 새 세션이라 환경·확인·기준을 다시)
             → 감시 설정 비교·push 차단 재확인 → 후보 고정·게이트 → 검증
             → 리뷰(리뷰어 세션도 같은 환경, 리뷰 뒤 비교) → 채택
ApproveApply ─ 최종 패키지 digest·대상 SHA 결박 ─ ApplyApproved
Step 반복 ─ ref 무결성 → 적용 효과(A1/A2/A3) ─ ApplyCompleted 또는 ApplyFailed
```

상태는 저장하지 않고 사실(fact) 목록에서 매번 도출한다(`fact.Derive`). git ref 갱신·작업 공간 생성·worker 시작·적용 같은 바깥 효과는 의도 → 실행 → 완료 순서로 기록하고, 재시작하면 재조정기가 판정한다(`effect`). 사실을 둘 이상 남기는 처리는 빠진 사실을 사실만 보고 알아내는 단계로 나눴다. 그래서 어느 지점에서 프로세스가 죽어도 같은 저장소로 새 `Controller`를 만들면 이어서 진행한다. 전이가 저장소 오류가 아닌 오류로 끝나면 Step은 그 태스크(또는 Run)를 보류로 기록하고, 소유자의 결정을 기다린다.

## 2. 패키지

| 패키지 | 역할 | 주요 API | UF |
|---|---|---|---|
| `digest` | RFC 8785(JCS) 정규화와 SHA-256 digest | `Canonicalize`, `Of`, `OfBytes` | UF-01 |
| `pathglob` | `**`·`*`·`?` 경로 패턴, 정확한 중첩 계산 | `Validate`, `Match`, `Overlap`, `OverlapAny` | UF-02 |
| `plan` | 계획 스키마 v2 해석·검사·그래프·digest | `Parse`, `Lint`, `NewGraph`, `Digest` | UF-03~08 |
| `fact` | 사실 타입·기록 모듈·저장소·상태 도출 | `New`, `MemStore`, `Derive` | UF-09~11 |
| `budget` | 사실에서 계산하는 예산 원장 | `Compute`, `Ledger` | UF-13 |
| `sched` | Ready 태스크 선택과 기준 SHA | `Select` | UF-12 |
| `quota` | 태스크를 맡을 수 있는 worker를 구독에 남은 비율과 리셋 시각으로 견주는 순수 규칙(B23, CL-165). 값은 host가 읽어서 주고, `engine`은 host가 정한 방식에 따라 그 답을 기록만 하거나(`shadow`) 그 답대로 배정한다(`quota_pace`, CL-168) | `Rank`, `Pair`, `Settings`, `Ranking`, `Supply`, `Passes` | — |
| `effect` | EffectRecord와 재조정기 | `MemStore`, `Reconciler`, `RefProber`, `WorkspaceProber` | UF-14 |
| `envguard` | worker·리뷰어·검증 환경 정리, push 차단과 그 확인, 감시 대상 git 설정 읽기(세션 기준) | `WorkerEnv`, `Verify`, `RunPreflight`, `CheckPushBlocked`, `EnvPrefix`, `Redact` | UF-15 |
| `gitx` | git 실행 port와 연산(ref CAS, merge-tree, 후보 고정 등), 안전 인자(hook·fsmonitor 끔, 일반 push 차단) | `Runner`, `ExecRunner`, `SafeArgs`, `SecretVars`, `WithoutRepoVars`, `FreezeCandidate`, `MergeOnto`, `CheckRefs` | UF-16, 17, 29, 31 |
| `gate` | 후보 게이트(범위·보호 경로·skip 표식·비밀·크기·빌드 출력) | `Evaluate`, `DefaultPolicy` | UF-18 |
| `testresult` | JUnit 해석과 기준선 비교 | `ParseJUnit`, `Compare` | UF-19, 20 |
| `validate` | 실제 명령 실행, 시간 초과 시 프로세스 트리 종료, flaky 재실행, 판정, 재사용(다시 쓸 수 있는 검증은 host의 자리나 메모리를 기다리지 않는다: `Runner.Reuse`). 프로세스 생성 함수는 바꿀 수 있다(AO daemon: 창 숨김) | `Runner.Run`, `ReuseKey`, `PrepareTree`, `KillTree`, `SetCommandFactory` | UF-21, 22 |
| `review` | 리뷰 triage(인용 대조), 사후 무결성, 이의 상태, 리뷰어 지시문과 결과 해석. 지시문은 Run이 고정한 지침의 글을 독립 절로 싣는다(CL-122) | `Triage`, `CheckIntegrity`, `RenderBrief`, `ParseResult` | UF-23 |
| `clireview` | 리뷰어 port: binding별 CLI를 snapshot 작업 트리에서 관리 환경으로 한 번 실행(Claude `-p` 읽기 도구 허용·쓰기 거부, Codex `exec --sandbox read-only`, Antigravity `--mode plan --sandbox`와 표준 입력), 시간 초과 시 프로세스 트리 종료. 답에 결과가 없으면 Claude는 같은 대화를 한 번 이어 묻는다(CL-197) | `Reviewer`, `Planner`, `Claude`, `Codex`, `Agy` | UF-23(B15b) |
| `desktop` | 코딩 CLI가 사용자의 브라우저와 데스크톱에 닿는 도구의 이름(Codex 플러그인·MCP 서버, Claude Code 거절 규칙, 브라우저 명령). 관리 실행의 worker·리뷰어·계획 에이전트는 이것 없이 시작하고, 그래도 부른 것은 호출 기록에서 찾는다(CL-189) | `CodexOff`, `ClaudeTools`, `Words`, `Tool` | |
| `semeval` | 의미 평가기 어댑터(근거 설계 AO-DEV-001 10장, P0 밖). 내부 요청·기록 계약과 두 backend. `CLI`(기본): Claude Code CLI를 구독 로그인으로, 빈 임시 폴더에서, 도구를 끄고 출력 schema를 강제해 한 번 실행한다. 라벨만 받고 확률은 없다. 실행이 스스로 보고한 값(도구·MCP·plugin·인증 출처·CLI 버전·모델)을 확인하고, 어긋나면 답을 버린다. 구독 한도·로그인 만료에서 API 키로 넘어가지 않는다. `Local`(선택): 이 PC의 Ollama `POST /v1/systemone`을 loopback으로만 부르고, 보내기 전 요청 검사와 받은 뒤 응답 검증을 한다. 확률 분포를 받는다. 엔진은 아직 어느 쪽도 부르지 않는다. 시험은 가짜 프로세스(시험 바이너리 자신)와 loopback의 가짜 서버로 한다. 실제 호출 시험은 `AO_SEMEVAL_LIVE_CLI=1`(구독 사용량을 씀)과 `AO_SEMEVAL_LIVE=1`(Ollama)일 때만 돈다 | `NewCLI`, `NewLocal`, `CLI.Evaluate`, `Local.Evaluate` | — |
| `semeval/evalset` | 의미 평가기의 평가 세트와 채점(설계 18.1). `testdata/screening-v0.jsonl`은 8유형 × 8건 = 64건(한국어 원문 32, 영어 원문 32, 최소 변형 쌍 32묶음, 개발 32·보정 16·held-out 16). 라벨은 사례를 만든 방식으로 정했고 모델의 답으로 정하지 않았다. `Score`는 일치율·유형별·언어별·혼동표·macro-F1·잘못된 수용 비율·쌍 일치와, 분포가 있는 backend에 한해 Brier를 낸다. 세트를 돌리는 시험은 `AO_SEMEVAL_EVALSET=local` 또는 `cli`일 때만 돈다(기본 분할 dev) | `Load`, `Check`, `Score` | — |
| `planner` | 요청 패키지 검사, 계획 에이전트 지시문(결정적), 응답 해석, 소유자 값으로 계획 조립(B18). 계획 에이전트가 스스로 고른 것은 `owner_decisions`로 받는다(CL-204) | `Request.Normalize`, `RenderBrief`, `ParseProposal`, `Assemble` | — |
| `hostcap` | host 메모리 측정: 지금 쓸 수 있는 물리 메모리와 commit 여유. 측정값으로 새 worker·검증을 시작해도 되는지 정하는 것은 `engine`이다(B17, CL-65~69) | `System`, `Fixed`, `Snapshot` | — |
| `guidance` | 지침 스냅숏: 문서별 hash·본문·전체 digest, 크기 상한에서 자르기, 스냅숏 사이에 바뀐 문서 찾기(CL-86) | `Build`, `Changed` | — |
| `router` | 실패 분류·서명·경로 결정·RepairBrief·인계 결정. 다른 태스크가 남긴 문제(CL-190), 자기가 남긴 문제(CL-196), 소유자의 메모(CL-201)와 도중에 정한 것(CL-205), 앞 태스크에서 정한 것(CL-203)을 작업 지시에 싣는 절도 여기 있다 | `Classify`, `Decide`, `BuildRepairBrief`, `WritePassedOn`, `WriteOpenIssues`, `WriteNotes`, `WriteDecided`, `DecideHandoff` | UF-24~28 |
| `manifest` | 통합 매니페스트(squash + trailer), 재구성, 계약 digest | `Integrator.Append/Remove/Replace/Rebase`, `ContractDigest` | UF-30, 32 |
| `finalpkg` | 최종 패키지와 위험 요약. 패키지는 계획 digest와, 지침이 있으면 그 일을 한 지침 스냅숏의 digest를 담는다(CL-121). worker가 남긴 문제와 리뷰가 찾은 다른 태스크의 결함도 담는다(CL-187, CL-188). 남긴 문제가 가리킨 파일을 그 뒤 다른 태스크가 바꿨으면 그렇게 적는다(CL-191). 승인한 리뷰의 가벼운 지적도 담는다(CL-195). worker가 소유자가 정할 것이라고 적은 것은 남긴 문제와 따로 맨 앞에 둔다(CL-198) | `Build`, `Verify`, `Render` | UF-33 |
| `apply` | 적용 모드 A1/A2/A3, 사전·사후 점검, 잠금 탐침, 재시작 뒤 사후 대조 | `Applier.Apply`, `Applier.Recheck` | UF-34 |
| `engine` | Controller(명령, Step), port 정의(`SessionRotator`: 새 세션이 새 작업 트리를 받는 worker, `TurnPoller`: turn을 기다리지 않고 보는 worker) | `New`, `CreateRun`, `ProposePlan`, `ApprovePlan`, `GrantBudget`, `ApproveScopeExtension`, `ResolveHold`, `ReopenTask`, `Cancel`, `ApproveApply`, `ResolveEffect`, `ReviseRequest`, `AnswerClarification`, `DraftPlan`, `RepinGuidance`, `Cleanup`, `Projection`, `Step`, `RunUntilQuiescent`, `RunUntilSettled`. `Deps.AsyncChecks`를 켜면 검증이, `Deps.AsyncReviews`를 켜면 리뷰어 호출이 Step 밖에서 돈다(`ChecksRunning`, `WaitChecks`, `Drain`은 둘 다 덮는다, CL-128, CL-130). `Deps.RunValidations`는 한 Run이 한꺼번에 돌리는 백그라운드 검증의 수다(기본 하나, 검증마다 자기 pool 작업 트리, CL-134). `Activities`는 지금 도는 것의 종류·태스크·검증 profile·시작 시각이다(사실이 아닌 관찰, 화면 표시용, CL-131, CL-134). `Deps.ChecksStarted`·`ChecksDone`은 그 시작·끝을, `Deps.WaitsChanged`는 `HostWaits`의 생김·끝·이유 바뀜을 host에 알린다(AO의 변경 스트림, CL-132, CL-133). 승인된 Run의 계획 이행과 거두기는 `ProposePlan`·`ApprovePlan`으로 한다(CL-97, CL-103). 승인된 Run의 `DraftPlan`은 그 새 버전의 초안이다: Run의 기준과 설정을 지키고, 에이전트는 통합 결과를 읽으며 brief에 태스크마다 어디까지 왔는지가 실린다(CL-136). 승인 전 Run의 `ProposePlan`에 `RequestReason`을 주면 소유자의 답으로 오른 요청 개정을 같은 명령으로 Run에 남긴다(CL-137) | UF-35~37 |
| `storetest` | 저장소 계약 시험(사실·효과·receipt). 메모리 저장소와 AO SQLite 저장소가 같은 계약을 통과한다 | `Facts`, `Effects`, `Receipts`, `NewClock` | UF-09, 14, 37 |
| `internal/gittest` | 시험용 격리 git 저장소, 안전 인자 없는 runner(worker 자신의 git 흉내) | `New`, `Runner`, `PlainRunner` | — |

패키지 의존 그래프는 `rd/if_decomposition.md` 1절에 있다(`go list`로 확인).

## 3. 시험 실행 (Windows 명령 프롬프트)

시험은 임시 디렉터리에 git 저장소를 만들어 실제 git 명령으로 돌린다. 네트워크는 쓰지 않는다. 사용자 git 설정은 읽지 않는다(`GIT_CONFIG_GLOBAL`을 빈 파일로, `GIT_CONFIG_NOSYSTEM=1`).

```bat
cd /d K:\01.workspace\AI_workspace\agentO\managedrun
set GOTOOLCHAIN=local
go version
git --version
go vet ./...
go test ./...
```

한 번에 확인하고 로그를 남기려면(버전 확인, vet, 전체 시험, 그리고 Windows에서 처음 도는 경로 — 프로세스 트리 종료, 파일 잠금, CRLF, 긴 경로, push 차단과 감시 설정, 보고서 인코딩 — 의 시험을 `-v`로 다시 실행해 `scripts\verify_windows.log`에 기록):

```bat
cd /d K:\01.workspace\AI_workspace\agentO\managedrun
scripts\verify_windows.cmd
```

AO v0.14.7을 받아 AO가 정한 Go 1.27.1로 빌드하고, AO CI의 Windows 시험과 AO 작업 공간 안의 managedrun 빌드를 확인하려면(B00, 로그는 `scripts\b00_ao_windows.log`, 받는 위치는 `agentO\upstream\agent-orchestrator`):

```bat
cd /d K:\01.workspace\AI_workspace\agentO\managedrun
scripts\b00_ao_windows.cmd
```

AO 체크아웃에서 B15a·B15b(세션 port, 회전, 단일 prompter)를 확인하려면(로그는 `scripts\b15a_verify_windows.log`, `scripts\b15b_verify_windows.log`):

```bat
cd /d K:\01.workspace\AI_workspace\agentO\managedrun
scripts\b15a_verify_windows.cmd
scripts\b15b_verify_windows.cmd
scripts\b16_verify_windows.cmd
```

같은 방식의 스크립트가 b17·b18·b19·b24·b36까지 있다(`scripts\b<번호>_verify_windows.cmd`, 로그는 같은 이름의 `.log`). 그 뒤의 AO patch는 스크립트를 따로 만들지 않고 바뀐 패키지의 시험을 직접 돌려 `rd/evaluation_plan.md` 6.x에 적는다. 누적 patch 전체는 Git Bash에서 `scripts/package_check.sh <기준 commit> <확인한 tree의 commit>`으로 확인한다: 기준 commit에 patch를 순서대로 적용해 확인한 tree와 같은지 보고, `ao.exe`를 빌드하고, 서비스·HTTP 시험을 돌린다(약 10분).

AO v0.16.2 기준(브랜치 `v0.16.2`)의 전체 회귀는 하나로 한다. 작업 트리와 의존성을 `%TEMP%\ao-regress-v0162`에 스스로 만들고, 실패한 시험은 손대지 않은 v0.16.2에서도 돌려 견준다(CL-200):

```bat
cd /d K:\01.workspace\AI_workspace\agentO\managedrun
scripts\v0162_verify_windows.cmd
```

v0.14.7에서 쓰던 데이터 폴더가 v0.16.2에서 그대로 열리는지는 사본으로 확인한다. 폴더는 읽기만 하고, 구독과 바깥 연결을 쓰지 않는다(기본 폴더 `%USERPROFILE%\.ao-t27`):

```bat
scripts\v0162_db_check_windows.cmd
```

관리 실행 전체 흐름(E2E)만 자세히 보려면:

```bat
go test -count=1 -v -run "TestE2E" ./engine
```

race detector는 Windows에서 cgo와 C 컴파일러(gcc, 예: MinGW-w64)가 있어야 한다.

```bat
set CGO_ENABLED=1
go test -race ./...
```

형식 검사(출력이 없으면 통과):

```bat
gofmt -l .
```

Windows에서는 git 프로세스 시작이 느려(백신 실시간 검사 등) 전체 시험이 Linux보다 수십 배 오래 걸릴 수 있다. 실측 PC에서 `engine` 패키지가 Go 기본 제한(10분)을 넘겼으므로 `go test`에 `-timeout 90m`을 준다(`verify_windows.cmd`는 이미 준다). 2026-12-08에는 `engine` 패키지 하나가 두 번의 실행에서 16분 28초와 17분 43초 걸렸다. `validate`의 시간 초과 시험(`TestRunTimeoutKillsProcess`)은 검사의 시간 상한 1초 안에 손자 프로세스가 떠서 자기 pid를 적어야 해서, 다른 무거운 시험을 함께 돌리면 실패할 수 있다. 그때는 `go test -count=1 ./validate`로 따로 돌려 본다.

`go version`이 1.24보다 낮거나 `git --version`이 2.40보다 낮으면 시험이 실패한다. git이 낮으면 `CreateRun`이 `gitx.ErrGitTooOld`로 거부한다.

## 4. 검증 상태 (2026-12-08)

값의 정본은 `rd/evaluation_plan.md`(6.x)와 `rd/progress.md`다. 여기에는 지금 값과 이 모듈을 처음 만들 때의 기록을 둔다.

| 항목 | 결과 |
|---|---|
| Windows 전체 시험(사용자 PC, Go 1.27.0, git 2.53.0.windows.1, 2026-12-08): `go test ./... -count=1 -cover -timeout 60m` | 통과. 패키지 26개 가운데 시험이 있는 25개 모두(`internal/gittest`는 시험용 도우미라 시험 파일이 없다). `engine` 988.3초, 패키지 시간 합 1428초. 기록은 `rd/evaluation_plan.md` 6.63 |
| `Test` 함수 | 420개(시험 도우미 `TestHelperProcess` 3개 제외. 위 실행 때는 399개였고 b53과 b54에서 1개씩, 12-10에 `validate`의 Windows 전용 3개와 남은 검증 작업 트리 정리의 4개(`validate` 2, `engine` 2), 12-11에 백그라운드 검증의 6개(`engine`), 12-15에 백그라운드 리뷰의 6개(`engine`)가 늘었다). Windows 전용 4개, POSIX 전용 2개(FIFO). Windows에서는 셸을 쓰는 3개와, 환경 변수가 있어야 도는 실제 호출 시험 3개(`AO_SEMEVAL_LIVE`, `AO_SEMEVAL_LIVE_CLI`, `AO_SEMEVAL_EVALSET`)를 건너뛴다. `engine`의 시험 파일은 35개 |
| 문장 coverage(같은 실행) | 65.5%(`fact`) ~ 100.0%(`guidance`). `engine` 85.1% |
| AO와 함께 | AO v0.14.7 위의 patch 45개(b01 … b55). `scripts/package_check.sh`가 기준 commit에 patch를 순서대로 적용해 확인한 tree와 같은지 보고, `ao.exe`를 빌드하고, 서비스·HTTP 시험을 돌린다(12-11 통과, `rd/evaluation_plan.md` 6.71) |
| 실제 실행 | B12 실측 12회(실제 Codex worker, 실제 Claude 리뷰어. 1차는 계획 승인부터 로컬 적용까지: `rd/evaluation_plan.md` 6.7. 12차는 6.56. 절차는 `rd/b12_runbook.md`) |
| 수용 시험 | 96개 가운데 통과 75, 부분 17, 후속 3, AO 1(`rd/evaluation_plan.md` 5절). P0 진척 95%(`rd/progress.md`) |
| 다시 하지 않은 것 | Linux 실행, `go test -race`, `GOOS=darwin go vet`은 B15b(11-12) 뒤 다시 하지 않았다. 그 뒤에 더한 시험은 Windows에서만 돌렸다 |

이전 기록(이 모듈을 처음 만들 때부터 B16까지):

| 날짜 | 항목 | 결과 |
|---|---|---|
| B15b 전 | Linux, Go 1.24.7, git 2.43.0: `go vet`, `go test ./...`, `go test -race ./...`, `gofmt -l`. `GOOS=windows`·`GOOS=darwin` `go vet` | 통과. `Test` 함수 245개(시험 도우미 2개 제외) |
| B15b 전 | 독립 리뷰 3건(제어 로직, git·이식성, 그 수정에 대한 집중 리뷰) | 결함 32건(10 + 13 + 9)과 경미 항목. 모두 회귀 시험을 만들고 고쳤다. 막지 못하고 감지만 하는 것은 7절(`rd/uf_if_coverage_review.md` 6·7절) |
| 2026-10-30 | Windows 실제 실행(사용자 PC): `scripts\verify_windows.cmd` | 통과. 18개 패키지 전체와 Windows 경로 시험 28개. race 검사는 하지 않았다(`rd/evaluation_plan.md` 6.1절) |
| 2026-10-30 ~ 11-12 | AO backend와 함께 빌드·시험(사용자 PC, Go 1.27.1) | B00(10-30), B01(10-31), B15a(11-12 통과, 6.4절), B15b(11-12, 실패 1 미해결: AO의 100ms 기한 시험 하나가 스크립트의 부하 아래에서만 실패, 6.5절). `Test` 함수 252개 |
| 2026-11-13 | B16: `scripts\b16_verify_windows.cmd` | 실패 0(6.6절). `Test` 함수 254개 |

engine 시험(32개 파일)은 fake worker·fake reviewer를 쓰지만 git, 검증 명령 실행, JUnit 해석, 통합, 적용은 모두 실제로 한다. 검증 명령은 시험 바이너리 자신(`TestHelperProcess`)이 `src/*.txt`의 `a+b=c` 줄을 검사해 JUnit을 쓰는 방식이다. `recovery_test.go`와 `review_fixes_test.go`는 git 명령 직후나 사실 기록 직전에 프로세스를 멈추는 runner·저장소로 장애를 주입하고, 같은 저장소 위에 새 Controller를 만들어 재시작을 흉내 낸다. `review_fixes_test.go`의 시험은 리뷰 지적(C1~C10)마다 하나씩이고, 고치기 전 코드에서 실패하는 것을 확인했다. 처음의 여덟 파일(`e2e`, `scenarios`, `routing`, `recovery`, `commands`, `review_fixes`, `push_guard`, `portability`) 뒤에 기능마다 파일이 더해졌다: 계획 이행(`migrate`), daemon이 멈추는 도중의 처리(`stopping`), 통합 충돌 해결(`conflict`), 대상 이동 뒤 재구성(`rebase`), 정리(`cleanup`), 지침(`guidance`, `repin`), 정책(`policy`), 대기열(`queue`), host 게이트(`host`), 한도 인계(`handoff`), 회전(`rotation`), 재시작 뒤 적용 대조(`recheck`), 잃은 receipt(`receipt_lost`), 계획 에이전트(`draft`) 등.

## 5. 사용 예 (Go)

```go
c, err := engine.New(engine.Deps{
	Facts: factStore, Effects: effectStore, Receipts: receiptStore, // AO에서는 SQLite 구현
	Git: gitx.ExecRunner{}, Repo: repoDir, DataDir: dataDir,
	Worker: worker, Reviewer: reviewer, // AO adapter가 구현하는 port
	Profiles: map[string]validate.Profile{"native": nativeProfile},
	RulesDigest: rulesDigest, ReviewerBinding: "review-cli",
})
run, report, err := c.CreateRun(ctx, principal, engine.CreateRunInput{ProjectID: "proj", Plan: planJSON, Requirements: reqs})
// report.Errors가 있으면 승인할 수 없다. 고친 계획은 ProposePlan으로 다시 낸다.
pr, _ := c.Projection(ctx, run)
_, err = c.ApprovePlan(ctx, principal, engine.ApprovePlanCmd{ID: cmdID, RunID: run, PlanDigest: pr.Run.PlanDigest,
	RequestRevision: pr.Run.RequestRevision, OwnerPolicyVersion: pr.Run.OwnerPolicyVersion})
pr, err = c.RunUntilQuiescent(ctx, run, 1000) // 사람의 결정이 필요한 곳에서 멈춘다
// pr.Run.Phase, pr.Run.WaitReason, pr.Run.AllowedActions를 보고 다음 명령을 고른다.
```

`Deps.AsyncChecks`나 `Deps.AsyncReviews`를 켠 controller에서는 `RunUntilQuiescent`가 검증·리뷰를 기다리지 않고 돌아온다(host가 `Deps.ChecksDone`이나 자기 주기로 다시 부른다). 끝 상태가 필요하면 `RunUntilSettled`를 쓴다.

`principal`은 서버가 인증한 주체다. 명령 본문에서 받지 않는다. 명령 `ID`가 같으면 저장된 결과를 돌려주고, 같은 ID에 다른 내용이면 `ErrReceiptConflict`다. 저장소 오류로 실패한 명령은 같은 ID로 다시 보내면 된다(이미 기록된 사실은 다시 쓰지 않는다).

`Deps.WorkerEnv`·`Deps.ValidationEnv`는 기본 환경(nil이면 `os.Environ()`)이고, 그 위에 관리 overlay(키·토큰 변수 공백, 프롬프트 없음, `GIT_CONFIG_PARAMETERS` 비움, git credential helper 목록 초기화, `gc.auto=0`, push 차단, Windows 긴 경로)가 항상 씌워진다. 검증 명령도 worker가 쓴 코드를 돌리기 때문에 같은 overlay를 쓴다. 검사에 꼭 필요한 변수는 validation profile의 `Env`에 둔다. 리뷰어(`ReviewRequest.Env`)와 회전·인계로 여는 새 세션(`WorkerRequest.Env`)에도 같은 방식으로 만든 환경을 넘긴다. 세션마다 감시 대상 git 설정의 기준을 사실(`AttemptStarted`·`RepairSent`의 `PushGuard`)에 남기는데, 원격 URL의 사용자 정보는 가린 줄과 digest만 남긴다.

## 6. AO 쪽 구현 (port와 접점)

아래는 AO에 붙이며 구현한 것이다. 코드는 AO 체크아웃에 있고 `upstream/patches/`의 patch 45개(b01 … b55)가 그 기록이다. 이 표는 처음 붙인 단계(B01, B15a·B15b, B16)를 적은 것이고, 그 뒤에 더한 것은 표 아래에 설계 문서로 가리킨다.

| port / 저장소 | AO 쪽 구현 | 접점 |
|---|---|---|
| `fact.Store`, `effect.Store`, `engine.ReceiptStore` | **B01에서 구현**: AO `backend/internal/storage/sqlite/store/managedrun_store.go`(`Store.ManagedRunFacts`·`ManagedRunEffects`·`ManagedRunReceipts`), 마이그레이션 `20261030071709410_managedrun_ledger.sql`(사실 표는 수정·삭제를 거부하는 트리거), 질의 `queries/managedrun.sql`. `storetest`의 계약과 엔진 시나리오(`TestManagedRunEngineOnSQLite`)를 Linux와 Windows(사용자 PC)에서 통과한다. 생성 코드는 sqlc v1.31.1 출력. patch는 `agentO\upstream\patches\b01_managedrun_sqlite.patch`, 확인 스크립트는 `scripts\b01_verify_windows.cmd`. 변경 알림: 사실의 변경은 AO `change_log` 대신 AO 서비스 안의 허브가 모은다(CL-132), worker 세션의 변화는 AO의 CDC `session_updated`로 받아 turn이 열린 Run을 바로 Step한다(b76, CL-155). 남은 것: 한 명령의 사실과 receipt를 한 트랜잭션으로(지금은 사실의 명령 ID로 재시도를 멱등하게 만든다) | SEAM-08 |
| `gitx.Runner` | `internal/process` `CommandContext`(backend lint가 `exec.Command`를 금지). `gitx.ExecRunner`처럼 모든 명령 앞에 `gitx.SafeArgs`(hook·fsmonitor 끔, 일반 push 차단 — git이 실행하는 filter·driver에도 넘어간다)를 붙이고, `gitx.SecretVars`를 비우고, 상속된 `GIT_DIR` 등을 뺀다(`gitx.WithoutRepoVars`) | SEAM-09 |
| `engine.Workspace` | **B15a에서 구현**: AO `backend/internal/adapters/managedrunsession`. 기준 SHA에 `ao/mr/<attempt>` 브랜치를 먼저 만들고 `Branch`로 Chat 세션 spawn(프롬프트 없음, `ClientRequestID` = `managedrun:ws:<attempt>`). 경로는 Create 결과(만들기 전 `Path`는 ""). 첫 지시 전 작업 트리에 무시 규칙 밖의 변경(AO hook 파일 등)이 있으면 거부. 회전·인계(B15b)는 `Rotate`: 미커밋 상태를 `refs/managedrun/rotate/<attempt>/<seq>` commit으로 잡고, 옛 작업 트리를 비워 세션을 끝내 브랜치를 풀고, 같은 브랜치에 새 세션(`managedrun:ws:<attempt>:r<seq>`)을 띄워 되살린다(CL-54). `Remove`(B19)는 작업 트리를 HEAD로 비우고 세션을 끝내 작업 트리를 지운다. attempt 브랜치와 Run의 ref는 건드리지 않고, 브랜치는 엔진의 정리가 정한다(CL-78, CL-119) | SEAM-01, SEAM-05 |
| `engine.Worker`, `engine.RequestWorker`, `engine.SessionRotator` | **B15a·B15b에서 구현**(같은 패키지): `Send` = `SendSemantic`(clientMessageID = `WorkerRequest.RequestID`: 시작은 `start:<attempt>`, 수리는 `<attempt>:<seq>`), `Delivered`·`WaitRequest` = 그 요청 ID의 turn, 완료 보고는 마지막 assistant 메시지에서 `ParseCompletionReport`, `State` = gone/busy/blocked/idle. 모두 attempt의 현재 세션(가장 큰 회전 ref의 세션)으로. 세션 환경은 `Overlay`(session manager `EnvOverlay`)가 AO의 모든 환경 계산에 씌운다: 관리 overlay + `GIT_ALLOW_PROTOCOL=ao-managed-none`(git 전송 전부 거부). 이 adapter는 `WorkerRequest.Env`를 쓰지 않는다. 다른 worker 구현에서 `Env`는 daemon 환경을 담으므로 저장·기록하지 않는다 | SEAM-01, SEAM-03, SEAM-12 |
| `engine.Reviewer` | **B15b**: `clireview.Reviewer`(managedrun). AO 세션이 아니라 엔진의 snapshot 작업 트리에서 CLI를 한 번 실행한다(CL-55). **B16**: 소유자 설정의 `reviewers`로 daemon이 만든다. 리뷰어가 여럿이면(`Deps.ReviewerOrder`) 엔진이 리뷰마다 하나를 고른다(CL-180, `engine/reviewer.go`) | SEAM-04 |
| 단일 prompter | **B15b**: 관리 세션에 turn을 만드는 입력은 엔진 표시(`domain.WithManagedRunEngine`, adapter의 `AOSessions.Send`만 붙인다)가 있어야 한다. session manager `send`·`SendSemantic`, Chat 서비스의 보내기·steer·대기열·다시 시도·편집·되돌리기·fork·branch·곁가지·자동 재개, 인터페이스 전환이 거부하고 HTTP는 409 `MANAGED_RUN_SESSION`. 승인·입력 요청 답과 중단은 허용(CL-56) | SEAM-03 |
| daemon 배선 | **B15b**: `startSession`이 `EnvOverlay`(`managedrunsession.Overlay`)를 등록. `AOSessions`·`AOConversations` wrapper. **B16**: `service/managedrun`(프로젝트별 Controller, Run마다 실행 루프, AO 시작 재조정 뒤 시작), `daemon/managedrun_wiring.go`. 설정은 `<AO_DATA_DIR>/managedrun/config.json`(CL-58) | SEAM-01, SEAM-11 |
| `gitx.Runner`(daemon) | **B16**: `managedrunsession.ProcessGit`(AO `process`, `ExecRunner`와 같은 규칙). 검증 명령·리뷰 CLI도 `validate.SetCommandFactory(process.CommandContext)`로(CL-61) | SEAM-09 |
| 상태 노출·명령 API | **B16**: `/api/v1/managed-runs`(목록, 생성, 조회 — 도출된 state·wait_reason·allowed_actions·blocked_reasons와 결정 대기 목록, 명령 envelope). 명령은 loopback만(CL-59). OpenAPI는 생성기로 | SEAM-06, SEAM-07 |
| 결정 요청 알림 | **B16**: AO 세션이 있는 결정을 needs_input 알림으로 보낸다(CL-60). 태스크 보류는 그 태스크의 세션에, Run의 적용 승인·보류는 그 Run의 첫 태스크 세션에. 작업자가 소유자에게 남긴 것은 적힌 때 그 태스크의 세션에 물음을 담아 보낸다(CL-205, `answer_decision`으로 답한다). 이 알림은 관리 실행 서비스만 닫는다: AO가 세션의 상태를 보고 닫지 않으며, daemon이 시작할 때 서비스가 열린 것을 이어받는다(CL-206). 결정은 아니지만 worker의 명령 하나가 오래 돌 때도 그 세션에 한 번 알린다(CL-207). 세션 없는 결정(계획 승인, 계획 새 버전 승인)은 AO 알림 표에 넣지 않고, Run 목록의 `decisions`와 사이드바의 기다리는 Run 수, OS 알림으로 알린다(b51, CL-118) | SEAM-10 |
| 재조정 순서 | daemon 시작 때 AO 재조정 뒤에 managedrun 재조정 | SEAM-11 |
| 상태 노출 | 관리 실행 상태를 별도 필드로(`pkg/contract`의 switch는 그대로) | SEAM-06, SEAM-07 |

그 뒤에 더한 것(설계 문서는 `rd/`):

| 단계 | 내용 | 문서 |
|---|---|---|
| B17 | host 동시성·메모리 게이트 | `b17_host_capacity_design.md` |
| B18 | 계획 에이전트(`engine.DraftPlan`, `/api/v1/managed-run-plans`) | `b18_plan_agent_design.md` |
| B19 | 끝난 Run의 정리(`cleanup_run`: 작업 트리, attempt 브랜치, 검증용 작업 트리) | `b19_cleanup_design.md` |
| B10 | 화면(Run 목록·상세, 승인·결정, 계획 요청, 근거 보기, 정리 결과) | `b10_ui_design.md` |
| B11 | 원격 권한·재연결 계약(기본 OFF, 원격 승인 불가. 관리 세션에 닿는 AO 기존 경로도 같은 grant를 따르고 원격 변경은 받지 않는다: CL-145) | `b11_remote_contract_design.md` |
| B09 | 실행 중 계획 이행(AT45), 통합 충돌 해결 worker(CL-104), 지침 재고정(CL-117) | `at45_plan_migration_design.md`, `clarification_log.md` |
| B15 | worker 읽기 격리 검토(F12), 권한 상승 막기(F14), sandbox 밖에서 허용받은 것의 기록(F15, CL-116) | `f12_worker_read_isolation.md`, `f14_escalation_review.md` |

모듈 연결: backend가 managedrun을 import하는 시점에 `backend/go.mod`에 `require github.com/aoagents/agent-orchestrator/managedrun v0.0.0`과 `replace github.com/aoagents/agent-orchestrator/managedrun => ../managedrun`, `go.work`에 `./managedrun`, CI(`.github/workflows/go.yml`, `cli-e2e.yml`)의 경로 필터와 fmt/vet/test/lint 작업, `test/cli/Dockerfile`의 COPY를 추가한다. go.mod의 `go 1.24`는 AO의 1.27.1 이하라 그대로 둘 수 있다.

## 7. 알려진 한계 (0.1, 행은 2026-12-17에 코드와 대조)

| 항목 | 지금 동작 | 후속 |
|---|---|---|
| 병렬 실행 | `TurnPoller` worker(AO 세션)면 독립 태스크의 turn이 함께 돈다(B16). `Deps.AsyncChecks`를 켜면(AO daemon은 켠다) 검증이 Step 밖에서 돌아, 검사가 도는 동안 명령·같은 프로젝트의 다른 Run·같은 Run의 다른 태스크가 기다리지 않는다(CL-128). 한 Run의 검증은 `Deps.RunValidations`개까지 함께 돈다(기본 하나, AO daemon은 host의 `max_validations`): 서로 다른 태스크의 후보 검증, 계획의 서로 다른 profile의 기준선, 이미 도는 후보 옆의 통합·최종 검증. 검증마다 자기 pool 작업 트리(`validation/pool/<run>`, `<run>+2`, …)를 쓴다(CL-134). 통합 검증이 백그라운드로 도는 동안 일하는 태스크는 채택까지 나아가고, 통합·라우팅·다시 열기·예약·최종화는 그 결과를 기다린다(CL-135). 통합 검증이 host 용량을 기다리는 동안에도 태스크는 나아가되(예약된 시작, turn 보고, 후보 고정, 채택), 그 Run은 host에 그 용량을 다툴 것을 묻지 않는다: 태스크의 재개·검증·리뷰는 그 통합 검증 뒤에서 기다린다(run 범위 대기 `integration_first`, CL-139). 게이트가 거절마다 기다리는 자원을 알리므로, 통합 검증이 검증 슬롯만 기다릴 때는 재개·리뷰가 host에 직접 묻고 후보 검증만 기다린다(CL-144). 그동안 준비된 태스크의 시작은 그 검증의 결과를 기다리는 것으로 보인다(run 범위 대기 `integration_pending`. 검증이 host를 기다리면 그 자원도 적는다, B12 F57, CL-182). 한 저장소의 작업 트리 더하기·지우기·나열은 이 프로세스에서 하나씩 한다(`gitx.LockWorktrees`: git이 다른 git이 쓰는 중인 작업 트리의 관리 폴더를 읽다 죽으므로. AO 세션 어댑터도 세션 생성·끝내기를 그 안에서, CL-135). `Deps.AsyncReviews`를 켜면(AO daemon은 켠다) 리뷰어 호출도 Step 밖에서 돈다(CL-130): 준비와 기록은 Step 안, 한 Run의 리뷰도 한 번에 하나 | 한 Run 안의 리뷰 병렬, 같은 프로젝트의 여러 Run 리뷰의 동시 수 상한 |
| 통합 충돌(F-MERGE) | 채택된 변경이 통합 tip에 처음 덧붙을 때 충돌하면 그 태스크의 새 attempt가 tip 위에서 충돌을 푼다(Run당 기본 3회, integration 예산). 해결 결과는 gate·검증·리뷰를 다시 지난다(2026-11-28, CL-104) | 재작업한 항목의 교체 충돌, 대상 이동 뒤 재구성 충돌은 보류 |
| 구독 한도(F-QUOTA) | 계정 회로를 열고 태스크를 `wait_quota`로 보류한다. 알린 재개 시각이 지나면(호출자가 Step을 다시 부를 때) 회로를 닫고 같은 Attempt로 이어 간다. 재개 시각이 없거나 이미 지났으면 소유자의 retry가 회로를 닫는다. 같은 태스크가 한도로 세 번 연달아 멈추면 보류. 재개 시각이 30분(`QuotaWaitLimit`) 안이 아니면 태스크의 다른 허용 binding으로 인계한다(2026-11-19, CL-84): 같은 Attempt·브랜치에서 새 세션, 저장 안 된 작업은 따라간다. 유료 binding, 한도에 걸린 binding, 리뷰어 binding(리뷰가 다른 provider여야 할 때), CLI가 준비되지 않았다고 알려진 binding(AO의 CLI 준비 상태, b28)은 대상이 아니고 태스크당 1회(예산 `handoff`) | 준비 상태를 아직 모르는(`unknown`) binding으로도 인계한다(시도해 본다) |
| 리뷰 이의·재리뷰 | worker 보고의 `contract_concerns`가 지적 ID를 가리키면 F-DISPUTE → 그 지적만 재리뷰 1회(B12 F10, 2026-11-16). worker가 다른 지적을 고쳤으면 새 후보로 고정·검증하고 그 delta 리뷰가 이의도 판정한다(`review.JudgeDisputed`, CL-194). 재리뷰가 판정한 지적(UNRESOLVED·RESOLVED)은 뒤의 리뷰가 새 ID로 다시 내도 같은 파일·같은 인용문이면 그 판정을 유지한다(`review.CarrySettled`, CL-89). 쓸 수 없는 리뷰(리뷰어 오류, 작업 공간 변경)는 F-REVIEW-VOID → 같은 후보를 한 번 더 리뷰, 두 번째면 보류(CL-88) | 인용문이 없는 지적의 재발 |
| code 의존 소비자의 stale | 생산자 재채택 때 contract 소비자만 stale. code 소비자는 통합 검증으로만 확인 | 규칙 추가 |
| 프로젝트 동시성(D22) | 같은 (project, target_ref)의 두 번째 Run은 `CreateRunInput.Queue`가 있으면 줄을 서고(단계 `queued`) 만든 순서대로 차례가 온다. 차례 때 대상이 계획의 기준에서 움직였으면 계획을 다시 제안해야 한다(CL-91). `Queue`가 없으면 `TargetBusyError{ActiveRun}`로 거부 | 차례 때 계획 에이전트 자동 재계획은 하지 않음 |
| 실행 중 계획 변경(§7.5 이행) | 승인된 Run에 `ProposePlan`을 보내면 새 계획 버전(이행 제안)이 되고, 미리보기 digest를 붙인 `ApprovePlan`으로 승인한다. 바꿀 수 있는 것은 태스크·artifact·limits·request revision뿐이다. 제안 동안 영향받는 태스크는 멈추고, 승인 뒤 안전 지점에서 옛 작업을 끊고 다시 한다. 효력 계획을 다시 제안하면 제안을 거둔다(2026-11-28, CL-97~103, `rd/at45_plan_migration_design.md`). 계획 에이전트가 소유자의 의견으로 실행 중 Run의 새 버전(이행안)을 만들 수도 있다(2026-12-16, b63, CL-136) | base·정책·검증·적용 경로를 바꾸는 변경은 새 Run으로 |
| 취소 | 새 예약·효과를 막고 Run을 cancelled로. 도는 검증 검사는 그 자리에서 멈춘다(CL-128). 작업 공간은 지우지 않는다(증거 ref 보존): 정리(`cleanup_run`, B19)가 지운다 | — |
| 정리(B19) | `Controller.Cleanup`: 적용·취소된 Run의 attempt 작업 트리를 지운다. dry-run, 스냅숏에 없는 변경은 남기거나(`keep`) `refs/ao/runs/<run>/preserved/<attempt>`로 보존 뒤 삭제(`preserve`), 도는 세션은 남김. 작업 트리가 없는 attempt의 브랜치(`ao/mr/<attempt>`)는 자기 커밋이 없으면 지우고, 있으면 남기거나 `refs/ao/runs/<run>/branches/<attempt>`로 보존 뒤 삭제. Run의 검증용 작업 트리(`validation/pool/<run>`, 검증이 함께 돌았으면 `<run>+2`, … 모두)도 지운다(12-08, CL-119, CL-134). 도중에 죽은 검증이 남긴 일회용 작업 트리(`validation/ws/<run>/<검증 ID>`)와 임시 폴더도 지우고 한 줄씩 보고한다: 같은 Run의 다음 검증 직전에도 지운다(12-10, CL-126). 사실 `WorkspacesCleaned`. AO 명령 `cleanup_run`, 드라이버 `b12.ps1 cleanup` | 검증 로그의 보존 기간, 오래된 Run의 자동 정리 |
| 경로 비교 | 대소문자 무시만(`IgnoreCase`). NFC 정규화 없음 | NFC |
| 재시작 뒤 적용 | 적용은 끝났는데 기록 전에 멈춘 경우, 다시 시작하면 완료로 기록하면서 결과를 지금 있는 것으로 다시 대조한다(`apply.Applier.Recheck`, 아무것도 바꾸지 않음). 어긋나면 `verified: false`와 어긋난 점을 남긴다(2026-11-19, CL-93) | 적용 전에 더러웠던 작업 트리 파일은 판정하지 않고 목록에만 남긴다 |
| 통합·최종 검증 실패 | 통합 검증의 새 실패는 그 버전이 바꾼 태스크에 귀속하고 매니페스트를 이전 버전으로 되돌린다. 귀속할 수 없거나 blocked면 Run 보류, retry는 같은 버전을 다시 검증. 대상 이동 뒤 재구성한 버전(6.42)이 실패하면 재구성을 되돌리고 Run은 옛 기준에 남는다 | 여러 항목이 함께 일으킨 실패의 분석 |
| 검증 명령의 남은 자식 프로세스 | POSIX는 검사가 끝나면 프로세스 그룹을 끝낸다. Windows는 검사마다 Job Object(kill-on-close)에 넣고 검사가 끝나면 Job으로 끝낸다(PID로 죽이지 않는다, 2026-11-19). 검사는 정지 상태로 만들어 Job에 넣은 뒤에 재개하므로 검사가 띄우는 자식은 모두 Job 안이다(재개하지 못한 검사는 끝내고 `error`로, 2026-12-17, CL-140). Job을 만들지 못하면 시간 초과 때만 `taskkill /T /F` | worker 세션 프로세스의 같은 처리(AO) |
| push 차단 | URL 재작성과 git credential helper 초기화로 막고, 관리 실행 자신의 git에도 일반 차단을 넣는다. 새 세션(시작·회전·인계·리뷰어)마다 원격이 막히는지 확인하고, 감시 대상 git 설정(push 대상, git이 실행하는 filter·driver·helper 등의 키, `info/attributes`, hook, 옛 원격 파일)의 기준을 기록해 turn·리뷰 뒤 더해진 줄이 있으면 git 명령 전에 보류한다(더해진 것이 원격 url뿐이고 일반 차단이 막으면 통과). 그 보류를 retry하면 세션을 회전해 새 기준을 만든다. worker가 한 turn 안에서 설정을 바꾸고 바로 push하면 turn 뒤에 감지만 한다(HTTPS는 자격 정보가 없어 대개 실패). 원격 URL의 토큰은 환경·사실에 넣지 않는다. worker 명령 안의 `git -c`·환경 재설정, `send-pack`, SSH 키(ssh-agent), `gh` keyring 토큰의 API 게시, 같은 사용자 권한으로 하는 의도적 우회(PATH에 원격 helper 프로그램 두기 등)는 막지 못한다. helper 초기화 때문에 worker가 private 저장소를 HTTPS로 받는 것(부분 clone의 지연 fetch 포함)도 막히고, pushurl로 시작하는 다른 URL의 fetch도 막힌다 | 전송 제한을 선택 사항으로(OQ-08), 게시 CLI 거부 규칙(AO). 비동기 worker의 turn이 도는 동안은 Step마다 처음에 감시 대상 설정을 비교한다(CL-57) |
| 공유 `.git`의 hook·설정 | 관리 실행 자신의 git은 hook·fsmonitor를 쓰지 않는다. worker가 turn·리뷰 중에 기본 hook 디렉터리에 더한 hook, 감시 대상 키, `info/attributes`는 감지해 보류한다. `core.hooksPath`가 원래 가리키던 다른 디렉터리의 내용과 사용자 전역 설정 파일의 변경은 감지하지 않는다 | CLI 권한 프로필(OQ-09) |
| AO `cloud` 모듈 | `cloud`는 작업 공간 밖에서(자기 폴더만 빌드 컨텍스트로) 빌드하고 backend를 고정 버전의 원격 replace로 받는다. 그 버전은 managedrun을 쓰지 않아 지금은 문제가 없지만, managedrun을 쓰는 backend로 고정을 옮기면 `managedrun v0.0.0-00010101000000-000000000000`를 받을 수 없으므로 cloud에도 require·replace(또는 managedrun 공개 버전)가 필요하다(B01 리뷰) | AO 연결을 올릴 때 |
| clean filter | 후보는 게이트가 읽은 바이트를 `git add`와 같은 변환으로 저장한다. filter(LFS 등)가 바꾼 저장 내용 자체는 검사하지 않는다 | — |
| submodule | 관리 작업 트리는 submodule을 checkout하지 않는다(폴더가 빈다). 계획 검사가 경고하고(`W-SUBMODULE`) submodule 안의 쓰기 범위를 거부한다(`E-SUBMODULE`). 그 폴더에 쓴 것과 gitlink 변경은 후보에서 제외(중첩 저장소)로 보인다(CL-146) | 로컬 `.git/modules`에서 checkout |
| Git LFS·긴 경로 | LFS는 git-lfs, 저장소의 lfs filter, 기준 commit의 객체가 이 PC에 있으면 된다(후보·대상에는 포인터, 작업 트리에는 내용). 하나라도 없으면 계획 오류 `E-LFS`이고 초안은 계획 에이전트를 돌리지 않는다. 긴 경로는 Windows에서 `core.longpaths`로 된다. 260자를 넘는 경로를 받지 못하는 검증 도구는 그 도구의 한계로 남는다(CL-146) | LFS 객체를 대신 받기(소유자 몫) |
| 불명 효과 | `recovering`에서 멈추고 `ResolveEffect`(done/not_done)를 기다린다 | — |
| 회전(AO) | 미커밋 상태 가운데 무시 규칙 밖의 파일만 새 작업 트리로 옮긴다. 빌드 출력 같은 무시된 파일은 옮기지 않는다. 작업 트리 경로가 바뀐다(`RepairSent.Workspace`) | — |
| CLI 리뷰어 | `clireview`의 기본 명령(Claude `-p` 허용·거부 목록, Codex `exec --sandbox read-only`)가운데 Claude는 B12 실측에서 실제 `claude -p`로 리뷰했다(1차는 `rd/evaluation_plan.md` 6.7). Codex 리뷰어 명령은 22차 실측에서 실제로 두 번 리뷰했다(6.136). 모델과 추론 강도를 받으면 명령에 넣고(CL-184), 비면 그 CLI의 설정을 따른다. 무엇으로 시켰는지는 `Deps.ReviewerModel`이 알려 `ReviewCompleted`와 최종 패키지에 남는다. Antigravity는 명령을 부르면 턴이 끝나므로(F65) 변경 내용을 지시문에 넣는다(`Command.NoCommands`, CL-183). 고친 뒤의 실제 `agy` 리뷰 셋과 계획 하나는 제대로 끝났다(`rd/evaluation_plan.md` 6.135, 6.136). CLI가 쓰기를 막지 못해도 엔진이 리뷰 뒤 snapshot·설정을 비교해 리뷰를 무효로 한다 | Codex 리뷰어의 실측, 실제 리뷰어 오류에서의 재리뷰 확인 |
| daemon 안의 관리 실행 | 서비스·API(B16), 계획 에이전트(B18: `engine.DraftPlan`, `/api/v1/managed-run-plans`), 화면(B10: Run 목록·상세, 승인·결정(적용 승인은 패키지의 방식이나 결과 브랜치만인 A3 중 고름: 2026-12-17, CL-141), 계획 요청, 변경 내용·근거·지침 보기 — `rd/b10_ui_design.md`), Run 단위 결정 알림(적용 승인·Run 보류), 세션 없는 결정(계획 승인·계획 새 버전 승인)의 알림(b51, CL-118: Run 목록의 `decisions`, 사이드바의 수, OS 알림), 계획 요청의 질문 알림(b60, CL-133), 답을 기다리는 worker 요청의 표시(b65, CL-138)가 있다. 화면은 관리 실행 변경 스트림(`GET /api/v1/managed-run-events`, b59·b60, CL-132·CL-133)의 신호를 받으면 바로 다시 읽고, 5초 폴링도 함께 둔다 | 실제 앱에서 OS 알림 확인, AO 알림 창의 이력(세션 없는 종류는 AO 표에 넣지 않는다) |
| 검증 시간 | 검사의 시간과 1초를 넘는 시험(JUnit의 `time`·`file`, 검사마다 여덟 개까지)을 결과에 남긴다. 계획 에이전트는 지난번 한 번의 시간을(`DraftInput.EarlierRuns`), worker는 시작한 곳의 시간을 듣는다. Run이 최종 검증을 5초 이상이면서 5분의 1 이상 느리게 하면 최종 패키지의 `slower_checks`가 태스크와 시험을 댄다(`engine/checktime.go`, CL-208). 시간 때문에 멈추거나 고치게 하지 않는다 | — |
| 시간 | 세션·검증 시간은 worker가 보고한 값과 측정값의 합. 도는 turn은 태스크의 남은 `agent_minutes`에서 멈춘다(`engine/turnlimit.go`, CL-166): turn 멈춤 → 1분 뒤 agent 멈춤 → 보류. 소유자의 답을 기다리는 시간은 세지 않는다 | 센 시간은 메모리에만 있다: daemon을 다시 띄우면 도는 turn을 처음부터 센다 |
| 결정의 주체 | 엔진은 `Principal`을 그대로 믿는다. AO daemon은 소유자 증명이 있는 요청의 결정만 엔진에 넘긴다(`internal/ownerproof`, CL-167). 검사의 환경에서는 daemon의 위치 변수(`AO_DATA_DIR`, `AO_RUN_FILE`, `AO_PORT`)를 비운다 | 같은 OS 사용자의 프로그램이 키 파일·DB를 직접 읽고 고치는 것은 막지 못한다: worker와 검사를 다른 사용자나 sandbox로 돌리기 |

## 8. 실행 원칙

- 원격 push, 외부 게시, 방화벽·터널·공개 endpoint 생성은 하지 않는다. worker·리뷰어 환경은 `pushInsteadOf`로 모든 push를 막고 git credential helper를 비우며 그 결과를 확인하고(`envguard`), 유료 API 키 변수를 비운다. 검증 명령도 같은 환경으로 돌고, 관리 실행 자신의 git도 같은 일반 차단으로 돈다.
- 유료 API로 자동 전환하지 않는다(계획 검사 E-PAID-API, 인계 결정에서 유료 binding 제외).
- 계획 승인과 최종 적용 승인 없이는 worker 배정도, 대상 브랜치 변경도 없다(`TestE2ENoApprovalNoDispatch`, `TestE2ESingleTaskToApply`).
