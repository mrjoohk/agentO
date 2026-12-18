# B17 설계 — host 전체 동시 실행 상한과 메모리 게이트

문서 버전: 0.2.0  
작성일: 2026-11-18 (KST)  
개정: 0.2.0 구현 반영(2026-11-18, 12절)  
입력: 외부 설계안 `Multi_Project_Distributed_Execution_Design.html` v0.3 검토(2026-11-18, 슬라이드 09·10), 초안 v0.2 §11.3(제안 기본값·자원 임대)·§2.3(분산 스케줄러 선행 개발 안 함)·§15.2(사실과 도출), `b16_daemon_api_design.md` 4절, managedrun·AO 소스(2026-11-18)  
관련: 결정 CL-65~CL-69, 열린 질문 OQ-11, 시험 AT79~AT87

## 1. 목적과 범위

외부 설계안 검토의 결론은 "두 PC 분산 배정기는 채택하지 않고, 메모리를 보고 배정하는 방식은 단일 PC에서 먼저 받아들인다"였다. B17은 그 부분만 다룬다.

1. **host 전체 상한.** 지금 동시 실행 상한(`limits.max_parallel_workers`, 계정별 상한)은 Run 하나 안에서만 센다. 프로젝트별 Controller가 각자 Run을 돌리므로, Run 둘이면 worker 4개, 검증 2개가 함께 돌 수 있다. 초안 §11.3의 "전체 2", "동시 무거운 build/test 1"을 host 단위로 집행한다.
2. **메모리 게이트.** 새 worker 시작, 재개, 검증, 리뷰를 시작하기 직전에 Windows의 가용 물리 메모리와 커밋 여유를 확인한다. 부족하면 시작하지 않고 대기 사유를 보인다.
3. **대기 사유 노출.** host 때문에 기다리는 태스크를 조회 API가 보여 준다.

범위 밖:
- 다른 PC로 배정하는 일(원격 검증 실행기는 후속 P1/P2, 11절).
- 실행 중인 작업을 메모리 압박 때문에 끊거나 멈추는 일(선점). 이 버전은 새 시작만 막는다.
- worker가 자기 turn 안에서 돌리는 빌드·시험의 메모리 제한(Job Object 상한은 후속, 11절).
- 화면(B10). 조회 API에만 넣는다.

## 2. 확인한 사실 (2026-11-18)

| 사실 | 근거 | 설계 영향 |
|---|---|---|
| 예약은 `sched.Select`가 Run 하나의 투영만 보고 정한다. 상한은 계획의 `MaxParallelWorkers`(기본 2)와 `MaxConcurrentPerAccount` | `managedrun/sched/select.go:46-140`, `plan/types.go:105-137` | host 전체 수는 Select 밖에서 줘야 한다 |
| 활성으로 세는 상태: reserved, implementing, validating, reviewing, routing. 재개 대기(F11)도 implementing이라 센다 | `sched/select.go:34-41`, `fact/derive.go:723-755` | host 전체 worker 수도 같은 정의로 센다(정의를 둘로 만들지 않는다) |
| 검증은 Step 안에서 동기로 돈다. 호출 지점은 기준선, 후보, 통합, 최종 4곳이고 모두 `runChecks`를 지난다 | `engine/step.go:389, 598`, `engine/task.go:473`, `engine/integrate.go:183, 358` | 검증 슬롯은 호출 동안만 쥐는 메모리 내 세마포어로 정확히 셀 수 있다 |
| 리뷰어 CLI(`claude -p` 등)도 Step 안에서 동기로 돈다 | `engine/task.go:485-530` | 리뷰는 메모리 게이트만 적용한다(슬롯 없음, CL-67) |
| `validate.Profile`의 digest는 구조체 전체다. 기준선·재사용 키·승인 결박이 이 digest를 쓴다 | `validate/profile.go:71-81` | 메모리 추정치를 Profile에 넣으면 기존 승인과 재사용이 깨진다 → 별도 설정(CL-66) |
| 도출은 사실과 계획만의 순수 함수다. 준비(ready) 태스크가 스케줄러에서 밀린 이유(`worker_capacity` 등)는 지금도 `wait_reason`에 나오지 않는다(재개 대기만 나옴) | `fact/derive.go:676-695`, `sched/select.go` Skip | host 관찰값은 사실이 아니라 조회 응답의 별도 필드로 보인다(CL-68) |
| 서비스는 프로젝트마다 Controller, Run마다 goroutine 하나를 돌린다. 설정은 `<AO_DATA_DIR>/managedrun/config.json`, daemon 시작 때 읽는다 | `service/managedrun/service.go`, `config.go` | host 게이트는 서비스가 하나 만들어 모든 Controller에 같은 것을 준다 |
| Chat provider host는 daemon 재시작 뒤에도 산다 | 초안 §11.1, M0 13 | 재시작 직후의 worker 수는 메모리 카운터가 아니라 사실에서 다시 센다 |
| 사용자 PC(이 세션의 PC) 실측: 물리 63,033 MB, 여유 45,431 MB, 커밋 한도 126,521 MB, 커밋 여유 102,117 MB. 페이지 파일은 시스템 관리(C:, 0/0) | `Win32_OperatingSystem`, `Win32_PageFileSetting` (2026-11-18) | 이 PC는 지금 메모리 압박이 없다. 기본 임계값은 이 PC를 막지 않아야 한다. "PC1 응답 없음"이 이 PC의 일인지는 미확인(OQ-11) |
| 시스템 관리 페이지 파일은 커밋 한도가 필요할 때 늘어난다 | Windows 메모리 관리 동작 | 측정한 커밋 여유는 하한(보수적)이다. 그대로 쓴다 |

## 3. 결정 요약

| ID | 결정 | 이유 |
|---|---|---|
| CL-65 | host 게이트는 서비스가 하나 소유하고 엔진에는 port(`engine.HostGate`)로 준다. nil이면 지금 동작 그대로 | C-01(두 번째 원장 금지): 게이트는 사실을 기록하지 않고 수를 사실에서 센다. 기존 엔진 시험을 바꾸지 않는다 |
| CL-66 | 상한과 메모리 추정치는 소유자 설정 `config.json`의 `host`와 프로젝트별 `memory`에 둔다. 계획·`validate.Profile`에는 넣지 않는다 | 계획 digest와 Profile digest가 바뀌면 승인과 검증 재사용이 무효가 된다. host 자원은 PC 소유자의 사실이지 계획의 내용이 아니다(외부 설계안의 "저장소를 바꿔도 장치 권한은 넓어지지 않는다"와 같은 원칙) |
| CL-67 | 게이트 대상: worker 시작·재개(슬롯 + 메모리), 검증 4종(검증 슬롯 + 메모리), 리뷰(메모리만). 수정 지시(같은 세션의 다음 turn)는 대상 아님 | 수정 turn은 이미 슬롯을 쥔 세션이다. 리뷰어는 계획 상한에 들지 않았고, 슬롯을 주면 리뷰가 worker 시작과 경쟁해 진행이 멈출 수 있다 |
| CL-68 | host 대기는 사실로 남기지 않는다. 조회 응답에 `host_wait`(태스크·Run)와 host 상태 조회를 더하고, 도출된 `state`·`wait_reason`은 바꾸지 않는다 | 메모리는 몇 초마다 바뀌는 관찰값이라 사실로 남기면 사실 수가 늘고(A-06) 재생 결과가 측정 시점에 묶인다. 도출 함수를 순수하게 둔다(§15.2, AT70) |
| CL-69 | 메모리를 읽지 못하면(`probe: unknown`) 기본은 슬롯 상한만 적용하고 경고한다(`on_unknown: "allow"`). `"wait"`로 바꿀 수 있다 | 측정 실패로 관리 실행 전체가 멈추면 안 된다. 슬롯 상한은 그대로 남는다 |

## 4. 소유자 설정

`<AO_DATA_DIR>/managedrun/config.json`에 최상위 `host`를 더하고, 프로젝트별로 `memory`를 더한다. 둘 다 없으면 3절의 기본값을 쓴다.

```json
{
  "host": {
    "max_workers": 2,
    "max_validations": 1,
    "memory": {
      "enabled": true,
      "min_available_mb": 4096,
      "min_commit_free_mb": 8192,
      "settle_sec": 45,
      "on_unknown": "allow",
      "default_worker_mb": 1000,
      "default_review_mb": 1000,
      "default_validation_mb": 2000
    }
  },
  "projects": {
    "<project-id>": {
      "memory": {
        "workers": {"worker-cli": 1500},
        "reviewer_mb": 1000,
        "validation_profiles": {"native": 3000}
      }
    }
  }
}
```

| 항목 | 뜻 | 기본 |
|---|---|---|
| `max_workers` | host 전체에서 활성인 worker 태스크 수(5.1). 생략하면 기본값, 0이면 host 상한 없음(구현은 `*int`) | 2 (초안 §11.3 "전체 2") |
| `max_validations` | host 전체에서 동시에 도는 검증 수. 생략·0의 뜻은 위와 같음 | 1 (초안 §11.3 "검증 실행기 1") |
| `min_available_mb` | 시작 뒤에도 남아야 하는 가용 물리 메모리 | 4096 |
| `min_commit_free_mb` | 시작 뒤에도 남아야 하는 커밋 여유 | 8192 |
| `settle_sec` | 방금 허가한 작업이 아직 측정값에 드러나지 않았다고 보는 시간. 그동안은 그 작업의 추정치를 측정값에서 뺀다. 검증은 끝나면(release) 바로 뺄셈에서 빠진다(2026-11-19, AT86) | 45 |
| `default_*_mb` | 프로젝트 설정에 추정치가 없을 때 쓰는 값 | 1000 / 1000 / 2000 (worker는 2026-11-19까지 1500, CL-77) |

검사(`check`): 음수 거부, `on_unknown`은 `allow`·`wait`만, 프로젝트 `memory.workers`의 키는 그 프로젝트 `worker_bindings`에, `validation_profiles`의 키는 그 프로젝트 `validation_profiles`에 있어야 한다. worker·리뷰 기본 추정치는 7차 B12 실측(13절)에 맞춘 값이고, 검증 추정치는 프로젝트마다 달라 초깃값 그대로다(프로젝트 `validation_profiles`로 정한다).

계획의 `max_parallel_workers`는 그대로 Run 안의 상한이다. 실제로 쓰는 값은 두 상한을 함께 만족하는 쪽이다.

## 5. 수 세기와 측정

### 5.1 worker 슬롯: 사실에서 센다

서비스는 Run마다 마지막으로 안 수 `counts[run] = {Active, ResumesPending}`를 든다.

- `Active`: 2절의 활성 태스크 수(`sched.Active(state)`를 내보내 같이 쓴다).
- `ResumesPending`: 그중 재개 지시를 아직 보내지 않은 태스크(implementing + `RepairPending` + `Resuming`). 보류가 풀리면 도출이 곧바로 활성으로 세므로, host 기준으로는 아직 슬롯을 받지 않은 것으로 따로 센다.
- host worker 수 = Σ(`Active − ResumesPending`).

갱신 시점:
1. **요청 때.** 엔진은 요청마다 자기 Run의 수를 실어 보낸다(`HostRequest.Run`). 그 Run의 투영(`st.proj`)에서 세고, 같은 `reserve` 호출 안에서 이미 허가받은 예약 수를 `Active`에 더한다. 서비스는 이 값으로 `counts[run]`을 바꾼다. 그래서 요청한 Run 자신의 수는 늘 최신이다.
2. **허가 때.** 시작이면 `Active`를 1 올리고, 재개면 `ResumesPending`을 1 내린다. 다음 요청이나 투영 갱신이 정확한 값으로 덮는다. 기록에 실패한 허가는 그때까지 많이 세어질 뿐(보수적) 새지 않는다.
3. **루프가 투영을 받을 때.** `RunUntilQuiescent` 결과로 덮는다.

다른 Run의 값은 몇 초 늦을 수 있다. 늦은 값에는 끝난 태스크가 남아 있을 수는 있어도(많이 셈) 허가된 시작이 빠지지는 않는다(2번). 그래서 상한을 넘지 않는다.

daemon 시작(`Start`): 끝나지 않은 Run의 투영을 **루프를 띄우기 전에** 모두 계산해 `counts`를 채운다. 그래야 재시작 직후 살아 있는 Chat 세션을 세기 전에 새 예약이 나가지 않는다.

### 5.2 검증 슬롯: 호출 동안만

검증은 Step 안의 동기 호출이다. `runChecks` 앞에서 얻고 끝나면(오류 포함) 돌려준다. daemon이 죽으면 검증 프로세스도 다시 시작되지 않으므로(효과 재조정 몫) 메모리 내 세마포어로 충분하다.

### 5.3 메모리 측정

새 패키지 `managedrun/hostcap`(표준 라이브러리만, C-09):

| OS | 방법 | 값 |
|---|---|---|
| Windows | `syscall.NewLazyDLL("kernel32.dll")`의 `GlobalMemoryStatusEx` | `AvailPhys`, `TotalPageFile`(커밋 한도), `AvailPageFile`(커밋 여유) |
| Linux | `/proc/meminfo` | `MemAvailable`, `CommitLimit`, `Committed_AS`(시험·CI용) |
| 그 밖 | — | `unknown` |

측정은 허가를 판단할 때마다 한다(호출 비용 수 μs, 캐시 없음). `Snapshot{AvailableMB, CommitLimitMB, CommitFreeMB, MeasuredAt, Probe}`를 돌려준다. 시험은 `Probe` interface를 가짜로 바꾼다.

## 6. 허가 규칙

### 6.1 port

```go
// engine 패키지
type WorkKind string // "worker_start", "worker_resume", "validation", "review"

type RunCount struct{ Active, ResumesPending int } // 5.1

type HostRequest struct {
    RunID, ProjectID, TaskID string
    Kind      WorkKind
    Binding   string   // worker·리뷰어 binding
    ProfileID string   // 검증
    Run       RunCount // 요청한 Run의 지금 수
}

type HostDecision struct {
    OK      bool
    Reason  string // host_workers, host_validations, host_memory, host_memory_unknown, host_queue
    Detail  string // 예: "available 3120 MB < need 1500 + floor 4096"
    Release func() // 검증: 끝나면 호출. 그 밖: nil
}

type HostGate interface {
    Admit(ctx context.Context, req HostRequest) HostDecision
}
```

`engine.Deps.Host`가 nil이면 모든 요청을 허가한다(지금 동작).

### 6.2 판정 순서 (서비스의 구현, 한 mutex 안에서)

0. `counts[req.RunID] = req.Run`(5.1의 1번).
1. **대기열 순서(6.4).** 다른 Run의 더 오래 기다린 요청이 있고 같은 자원이 모자라면 `host_queue`. 그리고 host 어디에든 기다리는 재개가 있으면 새 `worker_start`는 `host_queue`다. Run 안에서 재개가 새 예약에 밀리지 않게 한 규칙(CL-63)을 host 전체로 넓힌 것이다.
2. **슬롯.** `worker_start`·`worker_resume`: host worker 수(5.1) ≥ `max_workers`면 `host_workers`. `validation`: 사용 중 ≥ `max_validations`면 `host_validations`.
3. **메모리**(`enabled`일 때):
   - `need` = 프로젝트 설정의 추정치, 없으면 기본값.
   - `unsettled` = `settle_sec` 안에 허가한 작업들의 추정치 합.
   - `AvailableMB − unsettled − need ≥ min_available_mb` 이고 `CommitFreeMB − unsettled − need ≥ min_commit_free_mb`이면 통과. 아니면 `host_memory`.
   - 측정 실패: `on_unknown`이 `allow`면 통과(로그 경고, 상태에 `probe: unknown`), `wait`면 `host_memory_unknown`.
4. 허가: 슬롯·`pending`·`unsettled` 기록을 같은 mutex 안에서 갱신하고 돌려준다.

한 요청이 일반 상한보다 큰 추정치를 가져 PC가 비어 있어도 영원히 통과하지 못하는 경우(`need + floor > 물리 전체`)는 `host_memory`에 `Detail: "never fits"`로 표시한다. 자동으로 상한을 낮추지 않는다. 소유자가 추정치나 임계값을 고친다.

### 6.3 엔진 호출 지점

| 지점 | 종류 | 거부되면 |
|---|---|---|
| `reserve`: `sched.Select`가 고른 태스크를 Select의 순서대로(임계 경로 → 위험 → 계획 순서) | `worker_start` | 그 태스크부터 이번 Step의 예약을 멈춘다(뒤 태스크가 앞지르지 않음). 진행 없음 |
| `advance`의 `sendRepair` 직전, 태스크가 `Resuming`이고 `WaitCapacity`가 아닐 때(F11) | `worker_resume` | 진행 없음. 계획 상한의 `WaitCapacity` 판정이 먼저다. `Resuming`이 아닌 수정 지시는 묻지 않는다 |
| 기준선·후보·통합·최종 검증 앞(`runChecks`를 부르는 4곳) | `validation` | 진행 없음. 다음 주기에 다시 |
| `review` 앞 | `review` | 진행 없음 |

"진행 없음"은 지금의 `(false, nil)`이다. Run 루프는 `Interval`(3초)마다 다시 Step을 돌리므로 별도 깨우기가 필요 없다. 슬롯이 풀리면(다른 Run의 투영 갱신, 검증 `Release`) 서비스가 기다리는 Run을 `wake`해 3초를 기다리지 않게 한다.

### 6.4 Run 사이의 순서

- 거부된 요청은 서비스의 대기 목록에 `(run, task, kind)` → 처음 거부된 시각으로 남는다.
- 판정 1단계: 같은 종류의 자원(worker 슬롯, 검증 슬롯, 메모리)을 기다리는 **다른 Run**의 더 오래된 요청이 있고, 그 요청이 지금 들어갈 수 없는 상태면 새 요청도 `host_queue`로 거부한다. 오래된 요청이 다음 주기에 먼저 들어가게 하기 위해서다.
- 대기 항목은 그 Run이 `2 × Interval` 동안 다시 묻지 않으면 지운다(Run이 보류·취소돼 더는 원하지 않음).
- 같은 Run 안의 순서는 지금처럼 `sched.Select`(임계 경로 → 위험 → 계획 순서)가 정한다.
- 우선순위·프로젝트별 가중치는 두지 않는다. 대기열이 실제로 길어지는 것이 확인되면 그때 정한다.

### 6.5 실행 중 압박

이미 시작한 작업은 끊지 않는다. Step마다 측정값이 `min_available_mb`의 절반 아래로 떨어지면 `host` 상태에 `pressure: true`와 시각을 남기고 로그에 경고한다. 새 시작은 6.2의 규칙으로 이미 막힌다.

## 7. 조회 API (CL-68)

- `GET /api/v1/managed-runs/{runId}`: `projection` 옆에 `hostWaits: [{taskId?, kind, scope, reason, detail?, resource?, since, seen}]`. `resource`(2026-12-18, CL-147)는 그 대기가 기다리는 자원(`worker_slots`, `validation_slots`, `memory`)으로 게이트의 답에서 온다. 통합 검증 뒤의 대기는 통합 검증이 기다리는 자원이고, Run 자신의 한도에는 없다. `taskId`가 없으면 Run 단위 검증(기준선·통합·최종)이다. 도출 결과(`projection` 안의 `state`, `wait_reason`, `allowed_actions`, `blocked_reasons`)는 바꾸지 않는다. 엔진은 대기를 메모리에 들고 있다가, 읽을 때 태스크의 지금 도출 상태와 맞는 것만 돌려준다(시작 대기는 ready, 재개는 재개 대기 중, 검증은 validating, 리뷰는 reviewing; Run 단위는 Run이 보류·종료가 아닐 때).
- `GET /api/v1/managed-runs`의 요약에 `hostWaits` 개수.
- 새 경로 `GET /api/v1/managed-run-host`: `{maxWorkers, workersInUse, maxValidations, validationsInUse, memoryGate, minAvailableMb, minCommitFreeMb, memory?: {availableMb, totalMb, commitLimitMb, commitFreeMb, measuredAt, probe, error?}, unsettledMb, pressure, pressureAt?, waiting: [{runId, taskId?, kind, reason, detail?, since}]}`. `{runId}` 경로와 겹치지 않게 별도 이름으로 둔다. 조회만이라 LAN에서도 받는다(CL-59의 조회 규칙).
- 스펙: B16과 같은 방식(`go generate ./internal/httpd/apispec/...`, `TestRouteSpecParity`). 프런트 `schema.ts`는 B10과 함께.

준비 태스크가 계획 상한 때문에 밀린 이유(`worker_capacity`, `account_capacity:*`, `resource:*`, `quota:*`, 예산 소진)도 같은 `hostWaits`에 `scope: "run"`으로 함께 보인다. 지금은 아무 데도 나오지 않는 정보다. 엔진이 매 예약 단계에서 `Select`의 Skip으로 Run별 시작 대기를 새로 쓴다(이어지는 대기는 `since`를 유지).

## 8. 재시작·장애

| 상황 | 동작 |
|---|---|
| daemon 재시작 | 5.1대로 투영을 먼저 채운 뒤 루프 시작. 검증 슬롯·대기 목록·`unsettled`는 비어서 시작한다. 살아 있는 Chat 세션의 메모리는 측정값에 이미 들어 있다 |
| 허가 뒤 예약 기록 실패 | 허가 때 올린 `counts`는 그 Run의 다음 요청이나 투영 갱신이 정확한 값으로 덮는다. 그때까지는 많이 셀 뿐 슬롯이 새지 않는다 |
| 검증 오류 | `runChecks`가 돌아오면(오류 포함) `Release`를 부른다. `Release`는 한 번만 효과가 있다 |
| 측정 실패가 계속됨 | CL-69. `host` 상태 `probe: unknown`과 마지막 오류 |
| 설정 오류 | `LoadConfig`가 실패하면 daemon의 관리 실행 서비스가 지금처럼 시작하지 않는다(B16 동작) |
| Run 취소·적용 | 투영 갱신으로 활성 수가 줄고 대기 항목은 6.4의 만료로 지워진다 |

예산: host 대기는 실행 구간이 아니므로 agent·validation 시간에 들지 않는다(초안 §11.3의 "실행 전 대기열" 제외 규칙). 72시간 장기 대기 만료는 사람의 결정을 기다릴 때의 규칙이라 host 대기에는 적용하지 않는다.

## 9. 구현 단위

| 위치 | 변경 |
|---|---|
| `managedrun/hostcap` (신규) | `Probe`, `Snapshot`, Windows·Linux 측정, 가짜 Probe |
| `managedrun/sched` | `Active` 내보내기. Select 자체는 그대로 |
| `managedrun/engine` | `host.go`(신규: `HostGate` port, `RunCount`·`CountRun`, 대기 기록 `HostWaits`, `errHostWait`), `Deps.Host`, 6.3의 지점(예약·재개·검증 4곳·리뷰). 거부는 `errHostWait`로 돌려 Step이 보류 없이 "진행 없음"으로 끝낸다. 태스크 루프는 그 태스크만 건너뛴다 |
| AO `service/managedrun/config.go` | `HostConfig`, `ProjectConfig.Memory`, 검사 |
| AO `service/managedrun/hostgate.go` (신규) | 6.2~6.5 구현, `counts`·대기 목록·`unsettled`, 슬롯이 풀릴 때 `wake` |
| AO `service/managedrun/service.go` | 루프가 받은 투영으로 `counts` 갱신, `Start`에서 투영 선계산, Controller에 게이트 주입 |
| AO `service/managedrun/api.go`, httpd 컨트롤러, apispec | 7절 |
| `managedrun` → AO 복사 | 지금처럼 robocopy `/MIR`, `ao.exe` 다시 빌드 |
| AO 패치 | `upstream/patches/b17_managedrun_host_capacity.patch`(b01→b15a→b15b→b16→b12prep→f14 위의 증분, 11개 파일) |

AO 핵심 파일(SEAM) 변경은 없다. 바뀌는 AO 파일은 B16이 만든 `service/managedrun`과 그 HTTP 경로뿐이다.

## 10. 시험

| ID | 시나리오 | 방법 | 판정 |
|---|---|---|---|
| AT79 | 두 프로젝트 Run이 각각 준비 태스크 2개, `max_workers` 2 | 서비스 시험, 가짜 Agents | 활성 worker 합이 어느 순간에도 2 이하. 밀린 태스크에 `host_wait.reason = host_workers` |
| AT80 | 두 Run의 검증이 동시에 필요, `max_validations` 1 | 서비스 시험, 느린 가짜 검증 | 검증이 겹치지 않는다. 끝나면 다른 Run이 3초를 기다리지 않고 깨어난다 |
| AT81 | 가짜 Probe가 여유 부족을 보고 | 엔진·서비스 시험 | 예약·검증·리뷰가 시작되지 않고 `host_memory`와 숫자가 보인다. 여유가 돌아오면 이어 간다 |
| AT82 | 연달아 허가(settle) | 가짜 Probe 값 고정 | `settle_sec` 안의 두 번째 허가는 첫 허가의 추정치를 빼고 판단한다 |
| AT83 | 측정 실패 | `on_unknown` allow·wait 각각 | allow: 슬롯 상한만 적용, `probe: unknown`. wait: `host_memory_unknown`로 대기 |
| AT84 | daemon 재시작 직후 | 활성 태스크 2개가 있는 Run 사실로 서비스 시작 | 루프 시작 전 투영이 채워지고, 새 예약이 나가지 않는다 |
| AT85 | Run 사이 순서 | Run A가 먼저 거부되고 Run B가 나중에 요청 | 자리가 나면 A가 먼저 받는다. A가 보류되면 2×Interval 뒤 B가 받는다 |
| AT86 | 실측 | B12 실행 1회(Windows, 실제 Codex worker) | `managed-run-host` 값 기록, worker·리뷰어·검증의 실제 피크(작업 관리자 또는 `Get-Process` 합)로 기본 추정치 갱신. 이 PC에서 대기가 생기지 않아야 한다 |
| AT87 | host 전체 재개 | Run A의 보류 태스크가 retry로 풀림, Run B가 슬롯 1개를 쓰는 중, `max_workers` 2 | A의 재개가 B의 새 예약보다 먼저 슬롯을 받는다. 재개 둘이 서로를 세어 둘 다 멈추는 일이 없다 |

회귀: managedrun 전체 시험, AO `service/managedrun`·httpd 시험, `TestRouteSpecParity`, `b1x_verify_windows.cmd`.

## 11. 한계와 후속

- **worker 자기 빌드.** worker가 turn 안에서 돌리는 빌드·시험은 게이트 밖이다. 추정치(`workers`)에 포함해 잡는 수밖에 없다. Chat provider host의 Job Object에 메모리 상한을 거는 일은 B15의 남은 항목(초안 B15 "Job Object 상한")이다.
- **검증 피크 측정.** 검증을 Job Object 안에서 돌리면 `PeakJobMemoryUsed`로 실제 피크를 기록해 추정치를 제안할 수 있다. Windows의 남은 자식 정리(AT19 후속, CL-43)와 같은 작업이라 함께 한다.
- **메모리 외 자원.** CPU·GPU·디스크는 계획의 `exclusive_resources`(Run 안)만 있다. host 전체 자원 임대(초안 §11.3 "자원 임대")는 실제 필요가 생기면 같은 게이트에 종류를 더한다.
- **다른 PC.** 원격 검증 실행기(검증 port 뒤 HostRef, git bundle 전달, 같은 envguard)와 AO 원격 daemon 경로는 P1/P2. 이 게이트의 `HostRequest`에 host를 더하는 방식으로 확장한다.
- **"PC1 응답 없음"의 원인.** 측정 전에는 이 기능이 그 문제를 푼다고 말할 수 없다(OQ-11).

## 12. 구현 결과 (2026-11-18)

| 항목 | 결과 |
|---|---|
| managedrun | `hostcap` 패키지(Windows `GlobalMemoryStatusEx`, Linux `/proc/meminfo`, 그 밖 unknown, `Fixed`), `sched.Active`, 엔진 `host.go`와 호출 지점. Host가 nil이면 지금과 같다(기존 엔진 시험 전체 통과) |
| AO 서비스 | `config.go`(`host`, 프로젝트 `memory`, 검사), `hostgate.go`(6.2~6.5), `service.go`(게이트 주입, 루프의 `observe`, `Start`의 투영 선계산), `api.go`(`hostWaits`, `HostStatus`) |
| HTTP | `GET /api/v1/managed-run-host`, `hostWaits` DTO, OpenAPI 재생성(`getManagedRunHost`), 스펙 일치 시험 통과 |
| 시험 | 엔진 `TestHostGateHoldsWorkUntilAdmitted`, `TestHostGateHoldsResume`, `TestHostWaitsShowRunLimits`. AO `TestHostGate*`(8개), `TestHostConfigCheck`, `TestServiceWaitsForHostMemory`. 기존 서비스 시험은 고정 Probe로 이 PC의 메모리에 묶이지 않게 했다. 대응은 `evaluation_plan.md` AT79~AT87 |
| 빌드 | `go build ./...`, `b12\bin\ao.exe` 다시 빌드(2026-11-18 12:06) |
| Windows 전체 회귀 | `managedrun\scripts\b17_verify_windows.cmd` 2차 실행 실패 0(2026-11-18 13:23~13:45). 1차의 실패 4건은 그 시간대의 PC 상태로 판단(`evaluation_plan.md` 6.13) |
| 하지 않은 것 | race 검사(Windows에 cgo 없음), 두 프로젝트를 서비스에서 함께 돌리는 시험(AT79 부분), 실제 daemon·worker로의 실측(AT86), 프런트 `schema.ts` |

설계와 달라진 점:
- 조회 응답: 태스크마다 `host_wait` 필드를 붙이지 않고 `RunDetail.hostWaits` 목록으로 냈다. 투영 JSON(`projection`)을 그대로 두기 위해서다.
- 세기: 5.1의 `counts` 방식 그대로. 요청에 실린 Run의 수가 그 Run의 값을 덮는다.
- 메모리 압박(6.5): Run 루프가 투영을 받을 때마다 확인한다(Run이 없으면 확인하지 않음).

## 13. 실측 결과 (AT86, 2026-11-19)

B12 7차 실측(`evaluation_plan.md` 6.15절, `b12_runbook.md` 16절). 독립 태스크 2개짜리 Run을 host `max_workers` 2, `max_validations` 1, 메모리 게이트를 켠 daemon에서 돌렸다.

| 항목 | 결과 |
|---|---|
| 대기 | host 대기 0(worker 슬롯은 2/2까지 찼다), 메모리 대기 0, 압박 없음 |
| 게이트 측정 | 전부 `ok`. 사용 가능 최소 45,602 / 63,033 MB, commit 여유 최소 99,140 / 126,521 MB |
| 실제 사용 | Codex worker 세션 1개 최대 478 MB(working set)·350 MB(private). `claude -p` 리뷰 376·598 MB. pytest 검증 52·35 MB. daemon 77 MB |
| 추정치 | worker 1500 → 1000 MB. 리뷰 1000, 검증 2000 MB 유지(CL-77) |
| 고친 것 | 끝난 검증의 정착 예약을 바로 뺀다(`releaseValidation`). 실측에서 1초짜리 검증 넷의 예약이 9,000 MB까지 쌓였다 |
| 남은 것 | 실제 Run에서의 `host_workers`·`host_validations`·`host_memory` 대기는 보지 못했다(시험으로만 확인). 리뷰·worker의 정착 예약은 끝나도 `settle_sec` 동안 남는다. 통합이 끝난 세션(2개 약 830 MB)은 슬롯에 세지 않는다(측정값에는 잡힌다) |

sandbox 계정으로 도는 worker 명령의 메모리는 이 사용자에게 0으로 보일 수 있어, worker 값은 실제보다 작을 수 있다. 그래서 실측의 약 2배를 남겼다.
