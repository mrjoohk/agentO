# managedrun — 관리 실행 도메인 코어 0.1

AgentO 설계 초안 v0.2(`reference/agent_orchestrator_design_draft_v0_2.md`)의 첫 수직 단면(§18.3)이다. 승인된 계획을 worker에게 나눠 맡기고, 실제 검증과 독립 리뷰를 거친 결과만 직렬로 통합한 뒤, 사용자의 최종 승인을 받아 로컬 브랜치에 적용하는 흐름을 AO와 분리된 Go 모듈로 구현했다. AO에 붙이는 adapter는 아직 없다.

- 모듈 경로: `github.com/aoagents/agent-orchestrator/managedrun` (AO 저장소 루트의 `managedrun/`에 두는 것을 전제로 한다)
- 의존: Go 표준 라이브러리만. 외부 모듈 없음
- 요구 환경: Go 1.24 이상, **git 2.40 이상**(`merge-tree --write-tree --merge-base`). Windows는 Git for Windows 2.40 이상
- 설계 문서: `rd/` (REQ → IF → UF → 시험 대응은 `rd/uf_if_coverage_review.md`, 수용 시험 대응은 `rd/evaluation_plan.md`)

## 1. 흐름

```
CreateRun ─ 계획 검사(plan.Lint) ─ PlanProposed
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
| `effect` | EffectRecord와 재조정기 | `MemStore`, `Reconciler`, `RefProber`, `WorkspaceProber` | UF-14 |
| `envguard` | worker·리뷰어·검증 환경 정리, push 차단과 그 확인, 감시 대상 git 설정 읽기(세션 기준) | `WorkerEnv`, `Verify`, `RunPreflight`, `CheckPushBlocked`, `EnvPrefix`, `Redact` | UF-15 |
| `gitx` | git 실행 port와 연산(ref CAS, merge-tree, 후보 고정 등), 안전 인자(hook·fsmonitor 끔, 일반 push 차단) | `Runner`, `ExecRunner`, `SafeArgs`, `SecretVars`, `WithoutRepoVars`, `FreezeCandidate`, `MergeOnto`, `CheckRefs` | UF-16, 17, 29, 31 |
| `gate` | 후보 게이트(범위·보호 경로·skip 표식·비밀·크기·빌드 출력) | `Evaluate`, `DefaultPolicy` | UF-18 |
| `testresult` | JUnit 해석과 기준선 비교 | `ParseJUnit`, `Compare` | UF-19, 20 |
| `validate` | 실제 명령 실행, 시간 초과 시 프로세스 트리 종료, flaky 재실행, 판정, 재사용. 프로세스 생성 함수는 바꿀 수 있다(AO daemon: 창 숨김) | `Runner.Run`, `ReuseKey`, `PrepareTree`, `KillTree`, `SetCommandFactory` | UF-21, 22 |
| `review` | 리뷰 triage(인용 대조), 사후 무결성, 이의 상태, 리뷰어 지시문과 결과 해석 | `Triage`, `CheckIntegrity`, `RenderBrief`, `ParseResult` | UF-23 |
| `clireview` | 리뷰어 port: binding별 CLI를 snapshot 작업 트리에서 관리 환경으로 한 번 실행(Claude `-p` 읽기 도구 허용·쓰기 거부, Codex `exec --sandbox read-only`), 시간 초과 시 프로세스 트리 종료 | `Reviewer`, `Claude`, `Codex` | UF-23(B15b) |
| `semeval` | 의미 평가기 어댑터(근거 설계 AO-DEV-001 10장, P0 밖). 내부 요청·기록 계약과 두 backend. `CLI`(기본): Claude Code CLI를 구독 로그인으로, 빈 임시 폴더에서, 도구를 끄고 출력 schema를 강제해 한 번 실행한다. 라벨만 받고 확률은 없다. 실행이 스스로 보고한 값(도구·MCP·plugin·인증 출처·CLI 버전·모델)을 확인하고, 어긋나면 답을 버린다. 구독 한도·로그인 만료에서 API 키로 넘어가지 않는다. `Local`(선택): 이 PC의 Ollama `POST /v1/systemone`을 loopback으로만 부르고, 보내기 전 요청 검사와 받은 뒤 응답 검증을 한다. 확률 분포를 받는다. 엔진은 아직 어느 쪽도 부르지 않는다. 시험은 가짜 프로세스(시험 바이너리 자신)와 loopback의 가짜 서버로 한다. 실제 호출 시험은 `AO_SEMEVAL_LIVE_CLI=1`(구독 사용량을 씀)과 `AO_SEMEVAL_LIVE=1`(Ollama)일 때만 돈다 |
| `semeval/evalset` | 의미 평가기의 평가 세트와 채점(설계 18.1). `testdata/screening-v0.jsonl`은 8유형 × 8건 = 64건(한국어 원문 32, 영어 원문 32, 최소 변형 쌍 32묶음, 개발 32·보정 16·held-out 16). 라벨은 사례를 만든 방식으로 정했고 모델의 답으로 정하지 않았다. `Score`는 일치율·유형별·언어별·혼동표·macro-F1·잘못된 수용 비율·쌍 일치와, 분포가 있는 backend에 한해 Brier를 낸다. 세트를 돌리는 시험은 `AO_SEMEVAL_EVALSET=local` 또는 `cli`일 때만 돈다(기본 분할 dev) |
| `planner` | 요청 패키지 검사, 계획 에이전트 지시문(결정적), 응답 해석, 소유자 값으로 계획 조립(B18) | `Request.Normalize`, `RenderBrief`, `ParseProposal`, `Assemble` | — |
| `guidance` | 지침 스냅숏: 문서별 hash·본문·전체 digest, 크기 상한에서 자르기, 스냅숏 사이에 바뀐 문서 찾기(CL-86) | `Build`, `Changed` | — |
| `router` | 실패 분류·서명·경로 결정·RepairBrief·인계 결정 | `Classify`, `Decide`, `BuildRepairBrief`, `DecideHandoff` | UF-24~28 |
| `manifest` | 통합 매니페스트(squash + trailer), 재구성, 계약 digest | `Integrator.Append/Remove/Replace/Rebase`, `ContractDigest` | UF-30, 32 |
| `finalpkg` | 최종 패키지와 위험 요약 | `Build`, `Verify`, `Render` | UF-33 |
| `apply` | 적용 모드 A1/A2/A3, 사전·사후 점검, 잠금 탐침 | `Applier.Apply` | UF-34 |
| `engine` | Controller(명령, Step), port 정의(`SessionRotator`: 새 세션이 새 작업 트리를 받는 worker, `TurnPoller`: turn을 기다리지 않고 보는 worker) | `New`, `CreateRun`, `ProposePlan`, `ApprovePlan`, `GrantBudget`, `ApproveScopeExtension`, `ResolveHold`, `ReopenTask`, `Cancel`, `ApproveApply`, `ResolveEffect`, `Step`, `RunUntilQuiescent` | UF-35~37 |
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

Windows에서는 git 프로세스 시작이 느려(백신 실시간 검사 등) 전체 시험이 Linux보다 수십 배 오래 걸릴 수 있다. 실측 PC에서 `engine` 패키지가 Go 기본 제한(10분)을 넘겼으므로 `go test`에 `-timeout 90m`을 준다(`verify_windows.cmd`는 이미 준다).

`go version`이 1.24보다 낮거나 `git --version`이 2.40보다 낮으면 시험이 실패한다. git이 낮으면 `CreateRun`이 `gitx.ErrGitTooOld`로 거부한다.

## 4. 검증 상태 (2026-11-12)

| 항목 | 결과 |
|---|---|
| Linux, Go 1.24.7, git 2.43.0: `go vet`, `go test ./...`, `go test -race ./...`, `gofmt -l` | 통과. `Test` 함수 245개(시험 도우미 `TestHelperProcess` 2개 제외). Windows 전용 1개는 Linux에서 빌드되지 않는다. Windows에서는 POSIX 전용 2개가 빌드되지 않고(FIFO), 셸 스크립트를 쓰는 4개는 건너뛴다 |
| `GOOS=windows go vet ./...`, `GOOS=darwin go vet ./...` | 통과(컴파일·정적 검사만) |
| 독립 리뷰 3건(제어 로직, git·이식성, 그 수정에 대한 집중 리뷰) | 결함 32건(10 + 13 + 9)과 경미 항목. 모두 회귀 시험을 만들고 고쳤다. 막지 못하고 감지만 하는 것은 7절(`rd/uf_if_coverage_review.md` 6·7절) |
| Windows 실제 실행(사용자 PC, Go 1.27.0, git 2.53.0.windows.1): `scripts\verify_windows.cmd` | 통과(2026-10-30). 18개 패키지 전체와 Windows 경로 시험 28개. race 검사는 하지 않았다. 결과는 `rd/evaluation_plan.md` 6.1절 |
| AO backend와 함께 빌드·시험(사용자 PC, Go 1.27.1) | B00(10-30), B01(10-31), B15a(11-12 통과, `rd/evaluation_plan.md` 6.4절), B15b(11-12, 실패 1 미해결: AO의 100ms 기한 시험 하나가 스크립트의 부하 아래에서만 실패, 6.5절). 처음 이 문서를 쓸 때(클라우드)는 Go 모듈 프록시가 막혀 하지 못했다 |
| B16(사용자 PC, 2026-11-13) | `scripts\b16_verify_windows.cmd` 실패 0(`rd/evaluation_plan.md` 6.6절). managedrun `Test` 함수는 254개(시험 도우미 3개 제외) |
| B15b 추가분(managedrun) | `Test` 함수 252개(시험 도우미 3개 제외)로 늘었다. 새 시험(회전 port, 리뷰어 지시문·결과, CLI 리뷰어)은 Windows에서만 돌렸다. Linux·race·`GOOS=darwin` vet은 B15b 이후 다시 하지 않았다 |

패키지별 문장 coverage는 77.7%(effect)~93.9%(envguard)다(`go test -cover ./...`).

engine 시험(`e2e_test.go`, `scenarios_test.go`, `routing_test.go`, `recovery_test.go`, `commands_test.go`, `review_fixes_test.go`, `push_guard_test.go`, `portability_test.go`)은 fake worker·fake reviewer를 쓰지만 git, 검증 명령 실행, JUnit 해석, 통합, 적용은 모두 실제로 한다. 검증 명령은 시험 바이너리 자신(`TestHelperProcess`)이 `src/*.txt`의 `a+b=c` 줄을 검사해 JUnit을 쓰는 방식이다. `recovery_test.go`와 `review_fixes_test.go`는 git 명령 직후나 사실 기록 직전에 프로세스를 멈추는 runner·저장소로 장애를 주입하고, 같은 저장소 위에 새 Controller를 만들어 재시작을 흉내 낸다. `review_fixes_test.go`의 시험은 리뷰 지적(C1~C10)마다 하나씩이고, 고치기 전 코드에서 실패하는 것을 확인했다.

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

`principal`은 서버가 인증한 주체다. 명령 본문에서 받지 않는다. 명령 `ID`가 같으면 저장된 결과를 돌려주고, 같은 ID에 다른 내용이면 `ErrReceiptConflict`다. 저장소 오류로 실패한 명령은 같은 ID로 다시 보내면 된다(이미 기록된 사실은 다시 쓰지 않는다).

`Deps.WorkerEnv`·`Deps.ValidationEnv`는 기본 환경(nil이면 `os.Environ()`)이고, 그 위에 관리 overlay(키·토큰 변수 공백, 프롬프트 없음, `GIT_CONFIG_PARAMETERS` 비움, git credential helper 목록 초기화, `gc.auto=0`, push 차단, Windows 긴 경로)가 항상 씌워진다. 검증 명령도 worker가 쓴 코드를 돌리기 때문에 같은 overlay를 쓴다. 검사에 꼭 필요한 변수는 validation profile의 `Env`에 둔다. 리뷰어(`ReviewRequest.Env`)와 회전·인계로 여는 새 세션(`WorkerRequest.Env`)에도 같은 방식으로 만든 환경을 넘긴다. 세션마다 감시 대상 git 설정의 기준을 사실(`AttemptStarted`·`RepairSent`의 `PushGuard`)에 남기는데, 원격 URL의 사용자 정보는 가린 줄과 digest만 남긴다.

## 6. AO에 붙일 때 구현할 것

| port / 저장소 | AO 쪽 구현 | 접점 |
|---|---|---|
| `fact.Store`, `effect.Store`, `engine.ReceiptStore` | **B01에서 구현**: AO `backend/internal/storage/sqlite/store/managedrun_store.go`(`Store.ManagedRunFacts`·`ManagedRunEffects`·`ManagedRunReceipts`), 마이그레이션 `20261030071709410_managedrun_ledger.sql`(사실 표는 수정·삭제를 거부하는 트리거), 질의 `queries/managedrun.sql`. `storetest`의 계약과 엔진 시나리오(`TestManagedRunEngineOnSQLite`)를 Linux와 Windows(사용자 PC)에서 통과한다. 생성 코드는 sqlc v1.31.1 출력. patch는 `agentO\upstream\patches\b01_managedrun_sqlite.patch`, 확인 스크립트는 `scripts\b01_verify_windows.cmd`. 남은 것: CDC trigger로 `session_updated` + kind(B16), 한 명령의 사실과 receipt를 한 트랜잭션으로(지금은 사실의 명령 ID로 재시도를 멱등하게 만든다) | SEAM-08 |
| `gitx.Runner` | `internal/process` `CommandContext`(backend lint가 `exec.Command`를 금지). `gitx.ExecRunner`처럼 모든 명령 앞에 `gitx.SafeArgs`(hook·fsmonitor 끔, 일반 push 차단 — git이 실행하는 filter·driver에도 넘어간다)를 붙이고, `gitx.SecretVars`를 비우고, 상속된 `GIT_DIR` 등을 뺀다(`gitx.WithoutRepoVars`) | SEAM-09 |
| `engine.Workspace` | **B15a에서 구현**: AO `backend/internal/adapters/managedrunsession`. 기준 SHA에 `ao/mr/<attempt>` 브랜치를 먼저 만들고 `Branch`로 Chat 세션 spawn(프롬프트 없음, `ClientRequestID` = `managedrun:ws:<attempt>`). 경로는 Create 결과(만들기 전 `Path`는 ""). 첫 지시 전 작업 트리에 무시 규칙 밖의 변경(AO hook 파일 등)이 있으면 거부. 회전·인계(B15b)는 `Rotate`: 미커밋 상태를 `refs/managedrun/rotate/<attempt>/<seq>` commit으로 잡고, 옛 작업 트리를 비워 세션을 끝내 브랜치를 풀고, 같은 브랜치에 새 세션(`managedrun:ws:<attempt>:r<seq>`)을 띄워 되살린다(CL-54). `Remove`는 후속 | SEAM-01, SEAM-05 |
| `engine.Worker`, `engine.RequestWorker`, `engine.SessionRotator` | **B15a·B15b에서 구현**(같은 패키지): `Send` = `SendSemantic`(clientMessageID = `WorkerRequest.RequestID`: 시작은 `start:<attempt>`, 수리는 `<attempt>:<seq>`), `Delivered`·`WaitRequest` = 그 요청 ID의 turn, 완료 보고는 마지막 assistant 메시지에서 `ParseCompletionReport`, `State` = gone/busy/blocked/idle. 모두 attempt의 현재 세션(가장 큰 회전 ref의 세션)으로. 세션 환경은 `Overlay`(session manager `EnvOverlay`)가 AO의 모든 환경 계산에 씌운다: 관리 overlay + `GIT_ALLOW_PROTOCOL=ao-managed-none`(git 전송 전부 거부). 이 adapter는 `WorkerRequest.Env`를 쓰지 않는다. 다른 worker 구현에서 `Env`는 daemon 환경을 담으므로 저장·기록하지 않는다 | SEAM-01, SEAM-03, SEAM-12 |
| `engine.Reviewer` | **B15b**: `clireview.Reviewer`(managedrun). AO 세션이 아니라 엔진의 snapshot 작업 트리에서 CLI를 한 번 실행한다(CL-55). **B16**: 소유자 설정의 `reviewers`로 daemon이 만든다 | SEAM-04 |
| 단일 prompter | **B15b**: 관리 세션에 turn을 만드는 입력은 엔진 표시(`domain.WithManagedRunEngine`, adapter의 `AOSessions.Send`만 붙인다)가 있어야 한다. session manager `send`·`SendSemantic`, Chat 서비스의 보내기·steer·대기열·다시 시도·편집·되돌리기·fork·branch·곁가지·자동 재개, 인터페이스 전환이 거부하고 HTTP는 409 `MANAGED_RUN_SESSION`. 승인·입력 요청 답과 중단은 허용(CL-56) | SEAM-03 |
| daemon 배선 | **B15b**: `startSession`이 `EnvOverlay`(`managedrunsession.Overlay`)를 등록. `AOSessions`·`AOConversations` wrapper. **B16**: `service/managedrun`(프로젝트별 Controller, Run마다 실행 루프, AO 시작 재조정 뒤 시작), `daemon/managedrun_wiring.go`. 설정은 `<AO_DATA_DIR>/managedrun/config.json`(CL-58) | SEAM-01, SEAM-11 |
| `gitx.Runner`(daemon) | **B16**: `managedrunsession.ProcessGit`(AO `process`, `ExecRunner`와 같은 규칙). 검증 명령·리뷰 CLI도 `validate.SetCommandFactory(process.CommandContext)`로(CL-61) | SEAM-09 |
| 상태 노출·명령 API | **B16**: `/api/v1/managed-runs`(목록, 생성, 조회 — 도출된 state·wait_reason·allowed_actions·blocked_reasons와 결정 대기 목록, 명령 envelope). 명령은 loopback만(CL-59). OpenAPI는 생성기로 | SEAM-06, SEAM-07 |
| 결정 요청 알림 | **B16**: AO 세션이 있는 태스크 보류만 needs_input 알림(CL-60). Run 단위 결정은 조회 API로만 | SEAM-10 |
| 재조정 순서 | daemon 시작 때 AO 재조정 뒤에 managedrun 재조정 | SEAM-11 |
| 상태 노출 | 관리 실행 상태를 별도 필드로(`pkg/contract`의 switch는 그대로) | SEAM-06, SEAM-07 |

모듈 연결: backend가 managedrun을 import하는 시점에 `backend/go.mod`에 `require github.com/aoagents/agent-orchestrator/managedrun v0.0.0`과 `replace github.com/aoagents/agent-orchestrator/managedrun => ../managedrun`, `go.work`에 `./managedrun`, CI(`.github/workflows/go.yml`, `cli-e2e.yml`)의 경로 필터와 fmt/vet/test/lint 작업, `test/cli/Dockerfile`의 COPY를 추가한다. go.mod의 `go 1.24`는 AO의 1.27.1 이하라 그대로 둘 수 있다.

## 7. 알려진 한계 (0.1)

| 항목 | 지금 동작 | 후속 |
|---|---|---|
| 병렬 실행 | `TurnPoller` worker(AO 세션)면 독립 태스크의 turn이 함께 돈다(B16). 검증 명령과 리뷰 CLI는 아직 Step 안에서 동기로 돌아, 그동안 같은 프로젝트의 명령이 기다린다 | 검증·리뷰도 비동기로 |
| 통합 충돌(F-MERGE) | 해결 worker가 없어 보류 | 충돌 해결 worker |
| 구독 한도(F-QUOTA) | 계정 회로를 열고 태스크를 `wait_quota`로 보류한다. 알린 재개 시각이 지나면(호출자가 Step을 다시 부를 때) 회로를 닫고 같은 Attempt로 이어 간다. 재개 시각이 없거나 이미 지났으면 소유자의 retry가 회로를 닫는다. 같은 태스크가 한도로 세 번 연달아 멈추면 보류. 재개 시각이 30분(`QuotaWaitLimit`) 안이 아니면 태스크의 다른 허용 binding으로 인계한다(2026-11-19, CL-84): 같은 Attempt·브랜치에서 새 세션, 저장 안 된 작업은 따라간다. 유료 binding, 한도에 걸린 binding, 리뷰어 binding(리뷰가 다른 provider여야 할 때)은 대상이 아니고 태스크당 1회(예산 `handoff`) | 인계 대상의 준비 상태(CLI 설치·로그인) 확인 |
| 리뷰 이의·재리뷰 | worker 보고의 `contract_concerns`가 지적 ID를 가리키면 F-DISPUTE → 그 지적만 재리뷰 1회(B12 F10, 2026-11-16). 재리뷰가 판정한 지적(UNRESOLVED·RESOLVED)은 뒤의 리뷰가 새 ID로 다시 내도 같은 파일·같은 인용문이면 그 판정을 유지한다(`review.CarrySettled`, CL-89). 쓸 수 없는 리뷰(리뷰어 오류, 작업 공간 변경)는 F-REVIEW-VOID → 같은 후보를 한 번 더 리뷰, 두 번째면 보류(CL-88) | 인용문이 없는 지적의 재발 |
| code 의존 소비자의 stale | 생산자 재채택 때 contract 소비자만 stale. code 소비자는 통합 검증으로만 확인 | 규칙 추가 |
| 프로젝트 동시성(D22) | 같은 (project, target_ref)의 두 번째 Run은 `CreateRunInput.Queue`가 있으면 줄을 서고(단계 `queued`) 만든 순서대로 차례가 온다. 차례 때 대상이 계획의 기준에서 움직였으면 계획을 다시 제안해야 한다(CL-91). `Queue`가 없으면 `TargetBusyError{ActiveRun}`로 거부 | 차례 때 계획 에이전트 자동 재계획은 하지 않음 |
| 실행 중 계획 변경(§7.5 이행) | 승인 전 `ProposePlan`만. 승인 뒤 계획 변경은 거부 | 계획 이행(B09) |
| 취소 | 새 예약·효과를 막고 Run을 cancelled로. 작업 공간은 지우지 않는다(증거 ref 보존) | — |
| 정리(B19) | `Controller.Cleanup`: 적용·취소된 Run의 attempt 작업 트리를 지운다. dry-run, 스냅숏에 없는 변경은 남기거나(`keep`) `refs/ao/runs/<run>/preserved/<attempt>`로 보존 뒤 삭제(`preserve`), 도는 세션은 남김. 작업 트리가 없는 attempt의 브랜치(`ao/mr/<attempt>`)는 자기 커밋이 없으면 지우고, 있으면 남기거나 `refs/ao/runs/<run>/branches/<attempt>`로 보존 뒤 삭제. Run의 검증용 작업 트리(`validation/pool/<run>`)도 지운다(12-08, CL-119). 사실 `WorkspacesCleaned`. AO 명령 `cleanup_run`, 드라이버 `b12.ps1 cleanup` | 도중에 죽은 검증의 일회용 작업 트리(`validation/ws`), 검증 로그 정리, 오래된 Run의 자동 정리 |
| 경로 비교 | 대소문자 무시만(`IgnoreCase`). NFC 정규화 없음 | NFC |
| 재시작 뒤 적용 | 재조정으로 done 판정된 적용은 `Verified=false`로 기록 | 사후 대조 재실행 |
| 통합·최종 검증 실패 | 통합 검증의 새 실패는 그 버전이 바꾼 태스크에 귀속하고 매니페스트를 이전 버전으로 되돌린다. 귀속할 수 없거나 blocked면 Run 보류, retry는 같은 버전을 다시 검증 | 여러 항목이 함께 일으킨 실패의 분석 |
| 검증 명령의 남은 자식 프로세스 | POSIX는 검사가 끝나면 프로세스 그룹을 끝낸다. Windows는 검사마다 Job Object(kill-on-close)에 넣고 검사가 끝나면 Job으로 끝낸다(PID로 죽이지 않는다, 2026-11-19). Job을 만들지 못하면 시간 초과 때만 `taskkill /T /F` | 검사가 Job에 들어가기 직전에 띄운 자식 |
| push 차단 | URL 재작성과 git credential helper 초기화로 막고, 관리 실행 자신의 git에도 일반 차단을 넣는다. 새 세션(시작·회전·인계·리뷰어)마다 원격이 막히는지 확인하고, 감시 대상 git 설정(push 대상, git이 실행하는 filter·driver·helper 등의 키, `info/attributes`, hook, 옛 원격 파일)의 기준을 기록해 turn·리뷰 뒤 더해진 줄이 있으면 git 명령 전에 보류한다(더해진 것이 원격 url뿐이고 일반 차단이 막으면 통과). 그 보류를 retry하면 세션을 회전해 새 기준을 만든다. worker가 한 turn 안에서 설정을 바꾸고 바로 push하면 turn 뒤에 감지만 한다(HTTPS는 자격 정보가 없어 대개 실패). 원격 URL의 토큰은 환경·사실에 넣지 않는다. worker 명령 안의 `git -c`·환경 재설정, `send-pack`, SSH 키(ssh-agent), `gh` keyring 토큰의 API 게시, 같은 사용자 권한으로 하는 의도적 우회(PATH에 원격 helper 프로그램 두기 등)는 막지 못한다. helper 초기화 때문에 worker가 private 저장소를 HTTPS로 받는 것(부분 clone의 지연 fetch 포함)도 막히고, pushurl로 시작하는 다른 URL의 fetch도 막힌다 | 전송 제한을 선택 사항으로(OQ-08), 게시 CLI 거부 규칙(AO), worker 대기가 비동기가 되면 Step 시작마다 비교 |
| 공유 `.git`의 hook·설정 | 관리 실행 자신의 git은 hook·fsmonitor를 쓰지 않는다. worker가 turn·리뷰 중에 기본 hook 디렉터리에 더한 hook, 감시 대상 키, `info/attributes`는 감지해 보류한다. `core.hooksPath`가 원래 가리키던 다른 디렉터리의 내용과 사용자 전역 설정 파일의 변경은 감지하지 않는다 | CLI 권한 프로필(OQ-09) |
| AO `cloud` 모듈 | `cloud`는 작업 공간 밖에서(자기 폴더만 빌드 컨텍스트로) 빌드하고 backend를 고정 버전의 원격 replace로 받는다. 그 버전은 managedrun을 쓰지 않아 지금은 문제가 없지만, managedrun을 쓰는 backend로 고정을 옮기면 `managedrun v0.0.0-00010101000000-000000000000`를 받을 수 없으므로 cloud에도 require·replace(또는 managedrun 공개 버전)가 필요하다(B01 리뷰) | AO 연결을 올릴 때 |
| clean filter | 후보는 게이트가 읽은 바이트를 `git add`와 같은 변환으로 저장한다. filter(LFS 등)가 바꾼 저장 내용 자체는 검사하지 않는다 | — |
| 불명 효과 | `recovering`에서 멈추고 `ResolveEffect`(done/not_done)를 기다린다 | — |
| 회전(AO) | 미커밋 상태 가운데 무시 규칙 밖의 파일만 새 작업 트리로 옮긴다. 빌드 출력 같은 무시된 파일은 옮기지 않는다. 작업 트리 경로가 바뀐다(`RepairSent.Workspace`) | — |
| CLI 리뷰어 | `clireview`의 기본 명령(Claude `-p` 허용·거부 목록, Codex `exec --sandbox read-only`)은 가짜 CLI로만 시험했다. 실제 CLI가 headless에서 쓰기를 거부하는지, 결과 형식은 실측 전. 막지 못해도 엔진이 리뷰 뒤 snapshot·설정을 비교해 리뷰를 무효로 한다 | B12 실측 |
| daemon 안의 관리 실행 | 서비스·API(B16), 계획 에이전트(B18: `engine.DraftPlan`, `/api/v1/managed-run-plans`), 화면(B10: Run 목록·상세, 승인·결정, 계획 요청, 변경 내용·근거·지침 보기 — `rd/b10_ui_design.md`), Run 단위 결정 알림(적용 승인·Run 보류)이 있다. 계획 승인 대기 알림은 없다(세션 없는 알림 종류가 필요) | B12 실측, 계획 승인 알림 |
| 시간 | 세션·검증 시간은 worker가 보고한 값과 측정값의 합. 실제 벽시계 대기 규칙(§11.3)은 adapter 몫 | — |

## 8. 실행 원칙

- 원격 push, 외부 게시, 방화벽·터널·공개 endpoint 생성은 하지 않는다. worker·리뷰어 환경은 `pushInsteadOf`로 모든 push를 막고 git credential helper를 비우며 그 결과를 확인하고(`envguard`), 유료 API 키 변수를 비운다. 검증 명령도 같은 환경으로 돌고, 관리 실행 자신의 git도 같은 일반 차단으로 돈다.
- 유료 API로 자동 전환하지 않는다(계획 검사 E-PAID-API, 인계 결정에서 유료 binding 제외).
- 계획 승인과 최종 적용 승인 없이는 worker 배정도, 대상 브랜치 변경도 없다(`TestE2ENoApprovalNoDispatch`, `TestE2ESingleTaskToApply`).
