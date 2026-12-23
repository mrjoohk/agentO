# IF → UF 분해

문서 버전: 0.4.0  
작성일: 2026-10-29 (KST)  
개정일: 2026-10-30, 2026-12-17 (KST)  
입력: `if_list.md`  
다음 문서: `uf.md`

0.4.0(2026-12-17): 1절의 패키지 그래프, 2절의 IF 행, 3절의 단계 순서, 4절의 차이를 그날의 코드에 맞췄다(CL-143). B 단계(AO 연결, 계획 에이전트, host 게이트, 계획 이행, 정리, 비동기 검증·리뷰)에서 더한 것은 UF로 다시 나누지 않았다: 그 근거는 `evaluation_plan.md` 4절·6.x에 있다.

## 1. managedrun 패키지 구조

관리 실행 도메인 코어는 저장소 루트의 별도 Go 모듈 `managedrun/`(표준 라이브러리 전용)이다. 패키지 의존은 아래 방향으로만 흐른다. 위쪽 패키지는 아래쪽을 import하지 않는다. 아래 그래프는 `go list -f '{{.ImportPath}}:{{range .Imports}} {{.}}{{end}}' ./...`의 결과와 대조해 맞춘 것이다(처음 2026-10-30, 다시 2026-12-17: 그 사이 `clireview`·`guidance`·`hostcap`·`planner`·`semeval`·`semeval/evalset`·`storetest`가 생기고, `fact`가 `guidance`를, `review`가 `digest`를, `engine`이 `guidance`·`planner`를 더 쓴다).

~~~mermaid
flowchart TD
    clireview["clireview<br/>CLI 리뷰어(Reviewer port 구현)"]
    storetest["storetest<br/>저장소 계약 시험"]
    engine["engine<br/>Controller · 명령 · 단계 실행 · port"]
    semeval["semeval<br/>의미 평가기(P0 밖)"]
    evalset["semeval/evalset"]
    finalpkg["finalpkg"]
    apply["apply"]
    manifest["manifest"]
    validate["validate"]
    review["review"]
    router["router"]
    sched["sched"]
    budget["budget"]
    fact["fact<br/>사실 · 소유 · 도출"]
    quota["quota<br/>사용량으로 견주는 규칙(B23)"]
    planner["planner<br/>계획 에이전트 요청·brief"]
    guidance["guidance"]
    gate["gate"]
    testresult["testresult"]
    effect["effect"]
    envguard["envguard"]
    gitx["gitx<br/>Runner port · git 연산"]
    plan["plan"]
    pathglob["pathglob"]
    digest["digest<br/>JCS · SHA-256"]
    hostcap["hostcap<br/>host 메모리 측정(AO가 씀)"]

    clireview --> engine & review & validate
    storetest --> engine & effect & fact & plan & review & validate & digest
    evalset --> semeval
    semeval --> validate & digest
    engine --> finalpkg & apply & manifest & validate & review & router & sched & budget & fact & quota & planner & guidance & gate & effect & envguard & gitx & plan & pathglob & digest
    finalpkg --> digest
    apply --> gitx
    manifest --> gitx & digest & pathglob
    validate --> gitx & testresult & digest & pathglob
    review --> gitx & digest
    router --> budget & digest & fact & plan
    sched --> fact & plan & budget
    budget --> fact & plan
    fact --> plan & guidance & quota & digest
    planner --> plan & digest & quota
    guidance --> digest
    gate --> pathglob
    effect --> gitx
    envguard --> gitx & digest
    plan --> pathglob & digest
~~~

| 패키지 | 직접 의존(모듈 내부) |
|---|---|
| `digest`, `pathglob`, `gitx`, `testresult`, `hostcap`, `quota` | 없음 |
| `guidance` | `digest` |
| `plan` | `digest`, `pathglob` |
| `planner` | `digest`, `plan`, `quota` |
| `fact` | `digest`, `guidance`, `plan`, `quota` |
| `budget` | `fact`, `plan` |
| `sched` | `budget`, `fact`, `plan` |
| `router` | `budget`, `digest`, `fact`, `plan` |
| `gate` | `pathglob` |
| `effect`, `apply` | `gitx` |
| `review`, `envguard` | `digest`, `gitx` |
| `manifest` | `digest`, `gitx`, `pathglob` |
| `validate` | `digest`, `gitx`, `pathglob`, `testresult` |
| `finalpkg` | `digest` |
| `engine` | 위 패키지 가운데 `hostcap`을 뺀 전부(`testresult`는 `validate`를 통해 간접) |
| `clireview` | `engine`, `review`, `validate` |
| `semeval` / `semeval/evalset` | `digest`, `validate` / `semeval` |
| `storetest`(AO 저장소가 쓰는 계약 시험) | `digest`, `effect`, `engine`, `fact`, `internal/gittest`, `plan`, `review`, `validate` |
| `internal/gittest`(테스트 전용) | `gitx` |

AO backend의 adapter가 `engine`의 port(`Workspace`, `Worker`(`TurnPoller` 포함), `Reviewer`, `HostGate`)와 `gitx.Runner`를 구현하고, `fact.Store`·`effect.Store`·`engine.ReceiptStore`를 SQLite로 구현한다(B01, B15a·b, B16, B17). AO 서비스는 `hostcap`(host 메모리), `planner`(계획 에이전트), `clireview`(CLI 리뷰어)를 직접 쓴다.

## 2. IF별 분해

| IF | 단계 | UF |
|---|---|---|
| IF-01 | 요구 ID 집합 대조. 계획 에이전트의 요청은 `planner.Request`(B18) | UF-05 |
| IF-02 | git 버전 확인, push 차단 사전 점검 | UF-16, UF-15 |
| IF-03 | 해석 → 구조 검사 → 커버리지 → 범위·자원 → 정책 → digest | UF-03, UF-04, UF-05, UF-06, UF-07, UF-08 (UF-01, UF-02 사용) |
| IF-04 | 명령 receipt → 전제 대조 → 사실 기록 | UF-37, UF-35, UF-09 |
| IF-05 | 도출 → 선택 → 예약 사실 → 효과 의도 → 작업 공간 → 감시 대상 설정 읽기 → worker 환경(검사) → push 차단 확인 → worker 시작(세션 기준 기록) | UF-10, UF-12, UF-09, UF-14, UF-15, UF-36 |
| IF-06 | 보고 수신 → 감시 대상 설정을 세션 기준과 비교(더해진 줄이면 보류) → push 차단 재확인 → 변경 수집 → 게이트 → 임시 index 고정(게이트가 읽은 바이트) → ref 보존 | UF-15, UF-17, UF-18, UF-36 |
| IF-07 | host 게이트 허락 → 재사용 확인 → snapshot 작업 공간(Run의 pool 작업 트리) → 명령 실행(Windows는 정지 상태로 만들어 Job에 넣은 뒤 재개) → JUnit → 재실행(flaky) → 기준선 비교 → 판정. `Deps.AsyncChecks`면 실행은 Step 밖, 기록은 Step 안(CL-128), 한 Run에 `Deps.RunValidations`개까지(CL-134) | UF-22, UF-21, UF-19, UF-20 |
| IF-08 | snapshot 작업 공간 → 리뷰어 세션 환경·push 차단 확인 → 리뷰 port → 감시 대상 설정 비교 → triage → 사후 무결성. 이의(F-DISPUTE)는 그 지적만 재리뷰. `Deps.AsyncReviews`면 리뷰어 호출만 Step 밖(CL-130) | UF-15, UF-23, UF-36 |
| IF-09 | 세 결과의 snapshot 일치 확인 → 채택 사실 | UF-36 |
| IF-10 | 분류 → 서명 → 예산 → 경로 결정 → 브리프 → 전송 조건 | UF-24, UF-26, UF-13, UF-25, UF-27, UF-36 |
| IF-11 | ref 무결성 → 3-way 적용 → squash commit → CAS 갱신 → 사실 | UF-31, UF-29, UF-30 |
| IF-12 | 통합 검증(B0 비교) → 바뀐 태스크에 귀속 → 경로 결정 → 이전 버전으로 되돌림 / 계약 digest 비교 | UF-21, UF-30, UF-32, UF-36 |
| IF-13 | 최종 검증 → 패키지 → 승인 전제 대조 → 적용 모드(A3면 결과 브랜치) → 사전 점검 → 실행 → 사후 대조. 대상이 움직였으면 새 대상 위에 재구성·재검증(6.42) | UF-21, UF-33, UF-35, UF-34 |
| IF-14 | 이행 제안(승인된 Run의 `ProposePlan`, 계획 에이전트의 이행안 b63) → 미리보기 digest → 승인(`migration_digest`) → 안전 지점(새 일 멈춤, 영향받는 열린 turn 대기) → 매니페스트 재구성 → `PlanMigrated`(AT45, CL-97~103) | UF-35, UF-36 |
| IF-15 | 신호 → 계정 회로 → 대기 또는 인계 결정·실행(CL-84) | UF-28, UF-11, UF-12 |
| IF-16 | 효과 의도·완료 → 재조정 | UF-14 |
| IF-17 | 메모리: 없음(P1, B14) | — |
| IF-18 | 사실 → 태스크 상태 → Run 단계·허용 동작 | UF-10, UF-11 |
| IF-19 | port 정의(`Workspace`, `Worker`·`TurnPoller`, `Reviewer`, `HostGate`) | UF-36(port), AO adapter |

## 3. 단계 실행 순서 (engine.Step)

한 번의 `Step`은 도출 결과를 보고 아래 순서로 '사실을 하나 이상 만드는 전이' 하나를 수행한다. 각 전이는 사실을 기록한 뒤에만 다음 전이로 넘어가므로, 어느 지점에서 멈춰도 재시작 때 도출만으로 이어서 할 수 있다(효과는 재조정기가 먼저 판정한다). 사실을 둘 이상 남기는 처리는 두 번째 사실이 없는 상태를 사실에서 알아볼 수 있게 별도 단계로 나눴다(12·13, 15의 계약 결함 후속, 0.3.0). 아래 순서는 `managedrun/engine/step.go`의 실제 순서다(0.4.0에서 2026-12-17의 코드로 다시 맞춤).

전이가 저장소 오류가 아닌 오류로 끝나면(작업 트리가 사라짐, git·검증 실패, worker 전송 실패 등) Step은 그 오류를 돌려주지 않고 해당 태스크의 보류(태스크 진행 중이면) 또는 Run 보류로 기록한다(F-INFRA, 오류는 detail). 같은 오류가 Step마다 반복되며 Run이 '진행 중'으로 멈춰 보이지 않게 하려는 것이다. 저장소 오류와 호출자의 취소만 그대로 돌려준다(0.3.0).

1. 백그라운드 검증·리뷰 정리(`sweepChecks`): 그 Run이 더는 묻지 않는 검증·리뷰(취소, 후보 교체, 매니페스트 이동, 리뷰를 떠난 태스크)를 멈추고 끝난 것을 잊는다. 사실은 남기지 않는다(CL-128).
2. 재조정: 의도(intent)만 남은 효과를 probe로 판정해 `EffectResolved`를 기록한다. 작업 공간·worker 시작이 not_done이면 `ReservationReleased`를 기록한다. unknown이 하나라도 있으면 Run 단계가 `recovering`이 되어 다음 Step부터 멈춘다(`ResolveEffect` 명령으로 소유자가 판정).
3. 끝난 적용 기록: 현재 최종 패키지의 적용 효과가 done인데 `ApplyCompleted`가 없으면(기록 전 장애) 단계와 관계없이 먼저 기록한다. 결과는 지금 있는 것으로 다시 대조한다(`apply.Applier.Recheck`, CL-93). 대상이 이미 바뀌었으므로 그 뒤의 취소·보류가 적용을 되돌린 것처럼 보이면 안 된다(REQ-012).
4. 관측: 지침 문서가 고정한 스냅숏과 달라졌으면 알림(`observeGuidance`, Run은 스냅숏을 지킨다), host의 소유자 정책이 승인 때와 다르면 열린 Run 보류(`observePolicy`), Run 밖 활동이면 경고(`observeUnmanaged`, CL-92). 각각 바뀐 것이 있을 때 사실 하나.
5. 단계: `queued`면 차례를 본다(`dequeue`: 먼저 만든 같은 대상의 Run이 남아 있지 않으면 차례, 대상이 계획의 기준에서 움직였으면 계획을 다시 제안해야 한다, CL-91). `applied`, `cancelled`, `recovering`, `held`, `draft`면 아무것도 하지 않는다. 취소는 이 단계에서 새 예약·효과를 막는다. `awaiting_plan_approval`이면 기준선만 돈다(승인 전 기준선, CL-87).
6. 열린 turn 점검(`guardOpenTurns`, CL-57): `TurnPoller` worker의 도는 turn마다 그 작업 트리의 감시 대상 git 설정을 세션 기준과 비교해, 더해진 줄이 있으면 이 Step의 git 명령 전에 Run을 보류한다.
7. 기준선: 계획에 쓰인 검증 프로파일마다 기준 SHA에서 기준선 검증을 한다(재구성 뒤에는 대상이 옮겨 간 commit에서도). 기록은 하나씩, 백그라운드면 다음 프로파일의 것도 함께 돈다(CL-134).
8. 계획 이행(`migrate`): 승인된 이행이 있으면 안전 지점 절차를 한다: 새 일 없이 영향받는 태스크의 열린 turn이 끝나기를 기다리고, 영향받는 항목을 매니페스트에서 빼고, `PlanMigrated`(CL-100). 제안만 된 이행은 영향받는 태스크를 멈춘다(`paused`, CL-103).
9. 계정 회로 재개: 알린 재개 시각이 지난 계정 회로를 닫고, `wait_quota`로 보류된 태스크를 같은 Attempt로 이어 간다. 회로의 이름은 태스크의 `LimitKey`(규칙이 고른 묶음, 없으면 binding)다(CL-168).
10. 적용: `applying` 단계면 ref 무결성 확인 → 적용 효과(A1·A2·A3) → `ApplyCompleted`/`ApplyFailed`.
11. 대상 이동 뒤 재구성(`rebaseOnMovedTarget`): `awaiting_apply_approval`에서 적용이 대상 이동으로 거부됐으면 대상이 있는 commit 위에 항목을 차례로 다시 쌓는다. 그 결과는 기준선·통합·최종 검증을 다시 지나 새 최종 패키지가 된다(6.42).
12. 통합 검증: 매니페스트 버전이 검증된 버전보다 크면 통합 검증을 한다. 비교 기준은 Run 기준선(B0)이고, 새 실패는 그 버전이 바꾼 태스크(`changedTask`: 덧붙이거나 Replace한 항목)에 귀속해 `IntegrationValidated.attributed_to`에 남긴다. 이 단계는 검증 사실 하나만 기록한다. 검증이 백그라운드로 돌거나(CL-135) host 용량을 기다리면(CL-139) 이 Step은 아래 18의 태스크 진행만 한다. host를 기다리는 동안 그 Run의 태스크는 host에 다른 것을 묻지 않는다(run 범위 대기 `integration_first`).
13. 통합 실패 처리(`settleIntegration`): 현재 버전의 통합 검증이 통과하지 못했으면, 재구성한 버전이면 재구성을 되돌린다. 아니면 귀속된 태스크가 있을 때 (a) 그 검증 사실을 원인으로 한 `RouteDecided`가 없으면 경로를 결정하고, (b) 있으면 매니페스트를 바꾸기 전 버전(v−1)의 내용으로 되돌린다(integration ref CAS 효과 → `ManifestRebuilt`, 새 태스크였으면 Removed). 귀속할 태스크가 없거나 blocked면 Run을 보류한다(그 보류의 retry는 같은 버전을 다시 검증). 각 부분은 사실을 먼저 보고 하므로 장애 뒤 다시 돌면 빠진 부분만 한다.
14. 통합: 채택된 항목이 있으면 채택 순서대로 하나를 통합한다(ref 무결성 확인 → Append 또는 Replace → 계약 소비자 stale 표시 → CAS 갱신 효과 → 사실). stale 표시를 ref 이동보다 먼저 해서, 그 사이 장애가 나도 표시가 사라지지 않는다. 처음 덧붙일 때 충돌하면 그 태스크의 새 attempt가 tip 위에서 푼다(CL-104).
15. 라우팅: `routing` 상태 태스크의 경로를 결정한다(구독 한도면 대기 또는 인계, CL-84). 이어서 계약 결함 후속(`reopenWaitedProducers`): `waiting_producer:<P>`로 보류된 소비자의 경로 뒤에 P의 `TaskReopened`가 없으면(두 사실 사이 장애) P를 다시 연다.
16. stale 후속: `stale` 태스크를 `TaskReopened`로 다시 연다.
17. 예약: `sched.Select`가 고른 태스크를 host 게이트가 worker 시작을 받으면 `DispatchReserved`로 예약한다(B17). `quota_pace`면 다른 한도를 모두 지난 태스크마다 규칙(`quota.Rank`)이 worker와 계정을 고르고, 맡을 수 없으면 이유와 시각을 대기로 남긴다. 쓸 수 있는 모델이 하나도 없으면 태스크를 보류한다(CL-168).
18. 진행: 태스크별로 다음 전이를 하나 수행한다(작업 공간 → 세션 환경·push 차단 확인·기준 기록 → worker 시작 → 보고 대기(`TurnPoller`면 한 번 보고 다음 태스크로) → 수리 전송(회전·인계는 새 세션이라 환경·확인·기준을 다시) → 감시 대상 설정 비교·push 차단 재확인 → 고정 → 검증 → 리뷰(리뷰어 세션 환경, 리뷰 뒤 비교) → 채택). 재개·검증·리뷰는 host 게이트를 거친다. 수리 전송 전에 agent_minutes, 검증 전에 validation_minutes 잔여를 본다. push guard 보류의 retry는 회전으로 이어진다.
19. 최종: 모든 태스크가 통합 또는 포기이고 통합된 태스크가 하나 이상이며 마지막 매니페스트 버전이 통합 검증을 통과하면 최종 검증과 최종 패키지를 만든다.

ref 무결성 확인(`checkRefs`)은 통합과 적용 직전에 한다. 사실에서 계산한 기대값과 다르면 Run을 `ref_tampered`로 보류한다. 단, 가장 최근에 완료된 ref 효과가 가리키는 값과 같으면 '효과는 끝났지만 사실 기록 전에 멈춘' 경우이므로 통과시키고, 같은 멱등 키로 다시 실행되는 전이가 사실을 기록한다(AT54, `TestE2ECrashDuringIntegrationReconciles`).

## 4. 구현과 설계의 차이 (0.2.0에서 확인, 0.3.0·0.4.0에서 갱신)

| 항목 | 설계 | 구현(2026-12-17) | 후속 |
|---|---|---|---|
| 병렬 실행 | 독립 태스크 동시 실행 | `TurnPoller` worker(AO 세션)면 독립 태스크의 turn이 함께 돈다(B16, CL-57). 검증과 리뷰어 호출도 Step 밖에서 돌고(CL-128, CL-130), 한 Run의 검증은 여러 개가 함께 돈다(CL-134). 실제 daemon·Codex worker로 두 turn이 겹침(B12 2차) | 한 Run 안의 리뷰 병렬, 통합 검증이 host를 기다리는 이유에 따라 덜 막기 |
| F-MERGE | 충돌 해결 worker | 처음 통합(append)의 충돌은 그 태스크의 새 attempt가 tip 위에서 푼다(CL-104). 재작업 항목의 교체 충돌과 대상 이동 뒤 재구성 충돌은 보류 | 교체·재구성 충돌의 해결 worker(설계가 먼저) |
| F-QUOTA 인계 | `DecideHandoff`로 인계 | 재개 시각이 30분 안이면 대기, 아니면 태스크의 다른 허용 binding으로 인계(태스크당 1회, CL-84). `quota_pace`면 규칙의 순서로, 같은 binding의 다른 계정으로도(CL-168) | 실제 한도에서의 인계 실측 |
| 코드 의존 소비자 | 생산자 재채택 때 stale | 통합 검증으로만 확인 | stale 규칙 추가 |
| 리뷰 이의·재리뷰 | `Dispute`, `Rereview`, `SettleDisputes` | engine 연결(2026-11-16, B12 F10): worker 보고의 이의 → F-DISPUTE → dispute 모드 재리뷰 1회 | 뒤 리뷰에서 같은 지적 재발 억제 |
| 취소 정리 | 작업 공간 정리 | 취소는 정리하지 않는다(증거 ref는 남김). 끝난 Run의 `cleanup_run`이 attempt 작업 트리·브랜치·검증 작업 트리를 지운다(B19, CL-119·CL-126) | 검증 로그의 보존 기간, 오래된 Run의 자동 정리 |
| 경로 정규화 | NFC 비교(§10.4) | 대소문자만(`IgnoreCase`) | NFC 추가 |
| 재시작 후 적용 | 사후 대조 | 끝난 적용은 결과를 지금 있는 것으로 다시 대조해 기록한다(`apply.Applier.Recheck`, CL-93). 어긋나면 `verified: false` | 적용 전에 더러웠던 작업 트리 파일의 판정 |
| 검증 명령의 남은 프로세스 | 검사가 끝나면 프로세스 트리 정리 | POSIX는 프로세스 그룹을 끝낸다. Windows는 검사마다 Job Object(kill-on-close)에 넣고 Job으로 끝낸다(2026-11-19). 검사는 정지 상태로 만들어 Job에 넣은 뒤에 재개한다(CL-140) | worker 세션 프로세스의 같은 처리(AO) |
| push 차단 | push 불가 | URL 재작성과 credential helper 초기화로 막고, 관리 실행 자신의 git에도 일반 차단을 `-c`로 넣는다. 새 세션(시작·회전·인계·리뷰어)마다 `remote get-url --push`로 확인하고, 감시 대상 설정(push 대상, git이 실행하는 프로그램 키, `info/attributes`, hook, 옛 원격 파일)의 기준을 기록해 turn·리뷰 뒤 더해진 줄이면 보류한다. turn 안에서 설정을 바꾸고 바로 push하면 turn 뒤에 감지만 한다. worker 명령의 `-c`·환경 재설정, `send-pack`, SSH 키와 `gh` keyring 토큰은 남는다 | 전송 허용 목록(`protocol.allow`)을 선택 사항으로(OQ-08), 게시 CLI 거부 규칙(AO). 비동기 worker의 Step 시작마다 비교는 했다(CL-57) |
| 포기(abandon) | 초안에 규칙 없음 | 통합된 태스크는 통합 유지(재작업만 버림), 아니면 포기 표시와 의존 태스크 연쇄 포기. 통합된 태스크가 하나 이상이면 Run을 끝낼 수 있고, 최종 패키지에 '포기한 태스크(미전달 요구)'로 나온다. 포기한 태스크는 재오픈할 수 있다 | 초안 §7.5에 반영(CL-37) |
