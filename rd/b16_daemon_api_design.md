# B16 설계 — daemon 안의 관리 실행, 실행 명령 API, 결정 요청 알림

문서 버전: 0.1.0  
작성일: 2026-11-13 (KST)  
입력: 초안 v0.2 §13.1·§15.4·§15.5·§16(결정 요청 알림)·§17.1(SEAM-06, 07, 09, 10, 11)·백로그 B16, `b15_session_port_design.md` 8절, AO v0.14.7 소스 조사(2026-11-13)  
관련: `uf.md` UF-35~37, `if_list.md` IF-19·IF-20, 결정 CL-57~61

## 1. 목적과 범위

B15b까지는 엔진을 daemon 안에서 만들 곳도, Run을 시작할 경로도 없었다. B16은 다음을 한다.

1. 엔진의 turn 대기를 비동기로(CL-57). daemon이 Step을 돌리는 동안 명령이 막히지 않게.
2. AO 서비스 `service/managedrun`: 프로젝트별 Controller, Run마다 도는 실행 루프, 시작 재조정 뒤 시작(SEAM-11).
3. 실행 명령 HTTP API `/api/v1/managed-runs`와 OpenAPI(SEAM-07). 조회는 도출된 `state`·`wait_reason`·`allowed_actions`·`blocked_reasons`를 그대로 돌려준다(SEAM-06, AT70).
4. 결정 요청 알림(SEAM-10): AO의 needs_input 알림 재사용.
5. git 실행 port를 AO 프로세스 경로로(SEAM-09).

범위 밖: 화면(B10), 원격 승인(D26: 미지원), 계획 에이전트(계획 작성 자체), 새 알림 종류.

## 2. AO에서 확인한 사실 (2026-11-13)

| 사실 | 근거(`backend/internal/` 기준) | 설계 영향 |
|---|---|---|
| backend는 `exec.Command`를 lint로 금지, `process.CommandContext`(Windows 창 숨김)만 허용. `gitx.Runner`의 AO 구현은 없다 | `.golangci.yml:85-107`, `process/command.go:17` | `managedrunsession.ProcessGit`: `gitx.ExecRunner`와 같은 규칙(SafeArgs, 저장소 변수 제거, DefaultEnv, 비밀 변수 공백)을 `process`로 |
| 알림 종류는 닫힌 목록(DB CHECK)이고, 알림은 세션이 있어야 한다(`session_id` FK, 제목은 생성) | `domain/notification.go:11-35, 148`, `migrations/0170…sql`, `notify/enrich.go` | 세션이 있는 결정(태스크 보류·입력 대기)만 needs_input으로 알린다. Run 단위 결정(계획 승인, 최종 승인, Run 보류)은 알림을 못 만든다 → 조회 API의 `pending_decisions`로(CL-60) |
| 배경 서비스 관례: `Start(ctx) <-chan struct{}`, 종료 때 `stop(); <-done` | `service/report/coordinator.go:74-103`, `daemon.go:650-659` | 같은 관례 |
| 시작 재조정은 listener 준비 뒤 배경 goroutine에서(`ReconcileBackground`, `ReconcileRuntime`), 끝나면 `done`을 닫는다 | `daemon.go:1129-1150` | 관리 실행 루프는 그 `done` 뒤에 시작(SEAM-11). 엔진 재조정기는 Step마다 처음에 돈다 |
| REST: 컨트롤러는 `Register(r)`, 서비스가 nil이면 `apispec.NotImplemented`. 경로와 스펙은 1:1(`TestRouteSpecParity`), 스펙 파일은 생성물(`TestBuild_MatchesEmbedded`) | `httpd/api.go`, `controllers/automations.go`, `apispec/specgen/build.go` | 같은 방식. 생성은 `go generate ./internal/httpd/apispec/...`(Go만). 프런트 `schema.ts`는 node가 필요해 CI의 api-drift 작업 몫 |
| LAN listener는 같은 router를 쓰고, LAN 요청은 `requestscope.IsLAN`으로 안다. 인증 주체 개념은 없다 | `requestscope/scope.go:17`, `controllers/cues.go:152-163` | 명령은 loopback에서만(403 `MANAGED_RUN_LOOPBACK_REQUIRED`), 주체는 `local-owner`(CL-59) |
| 프로젝트 저장소 경로와 보관 여부는 `GetProject` | `daemon/lifecycle_wiring.go:663-680` | 같은 판정(보관·경로 없음이면 거부) |

## 3. 비동기 turn 대기 (CL-57)

- 엔진 선택 interface `TurnPoller.PollRequest(attempt, request) (outcome, done, err)`. worker가 구현하면 `waitTurn`은 한 번 보고, 끝나지 않았으면 진행 없음으로 돌아간다. `advance`는 다음 태스크로 가므로 독립 태스크의 turn이 함께 돈다. AO adapter가 구현한다(`WaitRequest`의 한 번 보기를 나눔).
- 이로써 생기는 틈(B15 7절의 남은 빈틈): 한 worker의 turn 중에 Step이 다른 일(후보 고정, 검증 checkout, 통합)로 git을 돌리면 그 worker가 공유 `.git`에 막 넣은 filter·driver가 실행될 수 있다. 막음: Step마다 처음에, 아직 도는 turn(한 번 보아 끝나지 않은 것)의 작업 트리에서 감시 대상 설정을 그 세션 기준과 비교해 더해진 줄이 있으면 **Run 전체를 보류**한다(`push guard: git configuration added while a turn ran`, 세부에 태스크). 소유자가 줄을 지우고 Run을 retry하면 이어 간다. 이미 끝난 turn은 원래의 turn 뒤 확인(태스크 보류, retry 때 세션 회전)에 맡긴다.
- 남는 것: 한 Step 안의 확인과 git 명령 사이의 틈(수 초). 검증·관리 git은 push 차단과 키 공백 환경으로 돈다.
- 리뷰어 CLI는 여전히 Step 안에서 동기로 돈다(수 분). 그동안 같은 프로젝트의 명령은 기다린다(HTTP 시간 상한 안에서). 후속.
- 검증 명령은 12-11부터 Step 밖에서 돈다(CL-128, `Deps.AsyncChecks`, 6.71). 검증을 시작한 Step은 진행 없이 끝나고, 검증이 끝나면 엔진이 서비스에 알려(`ChecksDone` → `wake`) 다음 Step이 결과를 적는다. 한 Run의 검증은 한 번에 하나이고, 기준선·통합·최종 검증이 도는 동안 그 Run은 나아가지 않는다(순서는 그대로). 취소와 daemon 종료는 검사를 멈춘다: 멈춘 검증은 적지 않고 다시 돌린다.

## 4. AO 서비스 `service/managedrun`

### 4.1 설정 (CL-58)

소유자 설정 파일 `<AO_DATA_DIR>/managedrun/config.json`(저장소 밖이라 worker가 바꿀 수 없다, validate.Profile 주석의 신뢰 근거). 프로젝트별:

```json
{
  "projects": {
    "<project-id>": {
      "worker_bindings": {"worker-cli": "codex"},
      "reviewer_binding": "review-cli",
      "reviewers": {"review-cli": {"kind": "claude", "bin": "", "argv": [], "timeout_sec": 1200}},
      "validation_profiles": {"native": {"id": "native", "checks": [{"id": "unit", "argv": ["go", "test", "./..."], "required": true}]}},
      "rules_digest": "",
      "ignore_case": true
    }
  }
}
```

설정에 없는 프로젝트는 관리 실행을 쓸 수 없다(409 `MANAGED_RUN_NOT_CONFIGURED`). 설정을 읽을 수 없으면 모든 프로젝트가 409 `MANAGED_RUN_SETTINGS_UNREADABLE`과 그 이유로 답한다(b95, CL-185). 파일은 Controller를 만들 때 읽는다(바꾸면 daemon 재시작 또는 해당 프로젝트의 다음 Controller 생성 때 반영 — P0는 재시작).

### 4.2 Controller와 실행 루프

- 프로젝트마다 Controller 하나(처음 쓰일 때 만든다). 의존: 사실·효과·receipt = AO SQLite 저장소(B01), Git = `ProcessGit`, Repo = 프로젝트 경로, DataDir = `<AO_DATA_DIR>/managedrun/<project>`, Workspaces·Worker = `managedrunsession.Adapter`(B15), Reviewer = `clireview.Reviewer`, 나머지는 설정.
- Run마다 goroutine 하나: `RunUntilQuiescent`(최대 50 step) → 끝 상태가 아니면 깨움 신호나 주기(기본 3초)를 기다려 다시. 명령을 처리하면 그 Run을 깨운다. 끝 상태(applied, cancelled)면 goroutine을 끝낸다.
- 시작: AO 시작 재조정이 끝난 뒤(SEAM-11) 사실에서 끝나지 않은 Run을 찾아 루프를 띄운다. 종료: ctx 취소 후 모든 루프가 끝나기를 기다린다.
- Step 오류(저장소 오류 등)는 로그에 남기고 다음 주기에 다시.

### 4.3 알림 (CL-60)

Run 투영에서 "사람의 결정을 기다리는 태스크"(보류, 입력 대기)를 찾아, 그 Attempt에 AO 세션이 있으면 needs_input 알림을 보낸다(`SourceKey = managedrun:<run>:<task>:<마지막 사실 seq>`, 같은 결정에 한 번). 결정이 풀리면 Resolve. Run 단위 결정(계획 승인, 최종 승인, Run 보류)과 세션 없는 태스크 결정은 알림을 만들 수 없다(세션 FK) → 조회 API의 `pending_decisions`. 새 알림 종류(`required_action`)는 migration·DTO·프런트가 함께 필요해 B10과 같이.

## 5. HTTP API (CL-59)

| 방법 | 경로 | 내용 |
|---|---|---|
| GET | `/api/v1/managed-runs?projectId=` | Run 요약 목록(id, project, target, phase, wait_reason, allowed_actions, 결정 대기 수) |
| POST | `/api/v1/managed-runs` | Run 생성: `{projectId, runId?, plan, requirements}` → `{runId, lint}`. 계획 검사 오류가 있어도 Run은 만들어지고(엔진 규칙) 승인할 수 없다 |
| GET | `/api/v1/managed-runs/{runId}` | 투영 전체(Run·태스크의 state/wait_reason/allowed_actions/blocked_reasons, 매니페스트, 최종 패키지) + `pending_decisions` |
| POST | `/api/v1/managed-runs/{runId}/commands` | 명령 envelope `{commandId, type, payload}`. type: `propose_plan`, `approve_plan`, `grant_budget`, `approve_scope_extension`, `resolve_hold`, `answer_clarification`, `reopen_task`, `cancel`, `approve_apply`, `resolve_effect`. payload는 엔진 명령의 JSON 그대로(전제 digest·seq 포함) |

- 명령은 loopback에서만(LAN이면 403). 같은 `commandId`면 엔진 receipt가 처음 결과를 돌려준다.
- 엔진 오류 → HTTP: 잘못된 명령·전제 불일치 409(`MANAGED_RUN_PRECONDITION`), 대상 사용 중 409(`MANAGED_RUN_TARGET_BUSY`, 활성 Run id), receipt 충돌 409(`MANAGED_RUN_COMMAND_CONFLICT`), 없음 404, 설정 없음 409, 그 밖 500.
- 요청 크기 상한 4 MiB(계획 JSON).

## 6. 하지 않는 것과 남는 것

- 원격 승인, 화면, 계획 에이전트 실행, CLI 명령(`ao run …`)은 B10·B13 이후.
- 사실과 receipt를 한 트랜잭션으로(README 6절의 B01 남은 일): 명령 ID 멱등으로 대신하고 그대로 둔다.
- `WaitRequest`의 CDC 깨우기: 비동기 대기로 바뀌어 polling 주기(3초)가 Step 주기와 같아졌다. CDC는 후속. → 12-21 끝남(b76, CL-155): 서비스가 AO의 CDC `session_updated`를 받아 그 세션에서 worker turn이 열린 Run을 바로 Step한다(`Deps.SessionChanges`). 주기는 그대로.

## 7. 구현 (2026-11-13)

| 변경 | 위치 | 시험 |
|---|---|---|
| `engine.TurnPoller`, `waitTurn`의 한 번 보기, Step 시작의 실행 중 turn 설정 비교(Run 보류) | managedrun `engine/ports.go`, `engine/task.go`, `engine/step.go` | `TestE2EPollingWorkerRunsTurnsSideBySide`(독립 태스크 두 turn이 함께 열림), `TestE2EConfigAddedDuringOpenTurnHoldsRun` |
| `plan.Requirements` JSON 이름(`package_id`, `revision`, `ids`) | managedrun `plan/lint.go` | 기존 시험 |
| 프로세스 생성 함수 교체(`validate.SetCommandFactory`, `validate.Command`), taskkill·리뷰 CLI도 이 경로로 | managedrun `validate/tree.go`, `validate/runner.go`, `validate/proc_windows.go`, `clireview/clireview.go` | 기존 검증·리뷰어 시험 |
| `PollRequest`, `SessionID`, `ProcessGit` | AO `adapters/managedrunsession/session.go`, `processgit.go` | adapter 시험 전체, `TestEngineRotatesOnAOSessions`(끝난 turn은 turn 뒤 확인으로) |
| 서비스: 설정, Controller, 실행 루프, 시작 재조정 뒤 시작, 알림, 목록·생성·조회·명령, 오류 → API 오류 | AO `service/managedrun/` | `TestServiceRunsFromCreateToApplied`, `TestServiceRunsOnSQLiteLedger`(B01 원장), `TestServiceStartResumesUnfinishedRuns`, `TestServiceNotifiesTaskDecisions`, `TestLoadConfig` |
| REST 경로, DTO, OpenAPI(생성), LAN 거부 | AO `httpd/controllers/managed_runs.go`, `dto.go`, `httpd/api.go`, `apispec/specgen/build.go`, `apispec/openapi.yaml` | `TestManagedRunsRoutes`, `TestManagedRunsNotImplementedWithoutService`, `TestRouteSpecParity`, `TestBuild_MatchesEmbedded` |
| daemon 배선 | AO `daemon/managedrun_wiring.go`, `daemon.go` | daemon 시험 전체(회귀) |

구현 중 정한 것:
- 조회는 엔진 `Projection`을 쓴다(계획 없이 사실만 도출하면 태스크가 없고 단계가 틀린다). `Projection`은 Controller 잠금을 쓰지 않으므로 조회가 Step을 기다리지 않는다.
- 시작 때 끝난 Run을 가리는 데는 계획 없이 사실만으로 아는 `Applied`·`Cancelled`를 쓴다.
- 실행 중 turn의 설정 비교는 먼저 turn을 한 번 보고, 이미 끝난 turn은 건너뛴다(turn 뒤 확인이 태스크만 보류하고 retry 때 세션을 회전한다). 이 순서가 없으면 끝난 turn의 설정 변경도 Run 보류가 되어 회전이 일어나지 않았다(`TestEngineRotatesOnAOSessions`가 잡음).
- 프런트 `schema.ts`는 다시 만들지 않았다(`npm run api:ts`는 node 패키지 설치가 필요, CI의 api-drift 작업이 잡는다).

검증(2026-11-13, 사용자 PC): `managedrun\scripts\b16_verify_windows.cmd` 실패 0. 자세한 것은 `evaluation_plan.md` 6.6절.
