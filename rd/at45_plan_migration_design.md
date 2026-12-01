# AT45 계획 이행 설계 (B09, IF-14)

기준: 2026-11-28. 초안 7.5 "계획 이행(C05)", 3절 C05 변경 요청, 부록 AT45.
결정: `clarification_log.md` CL-97 ~ CL-102.

## 1. 하는 것 / 하지 않는 것

하는 것
- 승인되어 실행 중인 Run에 새 계획 버전을 제안하고, 이행 미리보기를 보여 주고, 미리보기까지 승인받아 적용한다.
- AT45: 미변경 태스크 승계, 변경 태스크의 실행 중 Attempt 채택 불가, 제거 태스크 결과는 매니페스트에서 제외.

하지 않는 것(후속)
- 계획 에이전트가 실행 중 Run의 이행안을 만드는 경로(AO `planning.go`는 지금 승인 전 Run만 재계획한다, CL-95).
- 화면(B10)의 이행 미리보기·승인 버튼. 지금은 API·`b12.ps1`로. (2026-12-01, b45: 미리보기 구역과 새 버전 전용 승인 버튼을 화면에 넣었다. 제안·거두기는 여전히 API·`b12.ps1`.)
- turn 도중 세션 강제 정지(포트 없음). turn 끝까지 기다린다(CL-100).
- base·정책·검증·통합·적용 설정의 변경(새 Run, CL-98).

## 2. 흐름

```text
running Run (계획 v1 효력)
  └─ propose_plan(v2)           → PlanProposed{migration: 미리보기}   계획 라운드 1
       투영: run.migration{state: proposed, preview, preview_digest}
       (Run은 v1로 계속하되 preview.paused 태스크는 새 일을 하지 않음 — CL-103.
        미리보기는 load마다 지금 Run으로 다시 계산하지만 멈춤 덕에 바뀌지 않음)
  └─ (거두기) propose_plan(v1 = 효력 계획) → PlanProposed{withdraw}  계획 라운드 아님, 멈춤 풀림
  └─ approve_plan(v2 digest, migration_digest)  → MigrationApproved{preview}
       Step: 새 예약·통합·고정 없음. 영향 태스크의 열린 turn만 기다림(run.migration.waiting)
  └─ 안전 지점(열린 turn 없음, 또는 세션 입력 대기·없음)
       → ManifestRebuilt{removed, migration: v2}  (영향 항목 제거, 충돌 항목도 제거)
       → PlanMigrated{reset, removed, new}          v2 효력
  └─ 이후 보통 Run: 변경·stale·신규 태스크 실행 → 통합 → 최종 검증 → 새 패키지 → 적용 승인
```

## 3. 미리보기 (`fact.MigrationPreview`)

| 필드 | 의미 | 계산 |
|---|---|---|
| carried | attempt·결과·근거를 그대로 이어 감 | 정의 digest 같음, stale 아님 |
| changed | 새 정의로 다시 시작 | 정의 digest 다름 (`plan.TaskDigest`: limits 제외, artifact 정의 포함) |
| removed | Run에서 빠짐 | 옛 계획에만 |
| new | 의존이 풀리면 시작 | 새 계획에만 |
| stale | 결과를 버리고 다시 함 | 승계 중 code·contract 의존(전이, `plan.Affects`)으로 changed에 닿고 작업이 있는 것 |
| stop | 끝나는 attempt(`task/attempt`) | changed·removed·stale 중 현재 attempt가 있고 그 attempt가 채택되지 않은 것(채택된 것은 manifest_remove로만, F20) |
| manifest_remove | 매니페스트에서 빠지는 항목 | changed·removed·stale의 통합 항목 |
| paused | 제안 동안 새 일을 하지 않는 태스크(CL-103) | changed ∪ removed ∪ 변경 태스크에 code·contract로 닿는 승계 태스크. 두 계획만으로 정해짐 |

승인 명령은 `preview_digest`(= digest of preview)를 담는다. Run이 그 사이 움직여 stale·stop·manifest_remove가 달라지면 승인은 `stale_precondition`.

## 4. 사실과 투영

- `PlanProposed.migration` (계획 검사 모듈): 승인된 Run의 새 버전. 투영의 `run.plan_digest`는 바꾸지 않는다.
- `MigrationApproved` (승인 모듈): 승인된 미리보기.
- `ManifestRebuilt.migration` (통합 모듈): 이행을 위한 재구성 버전 표시.
- `PlanMigrated` (Run 모듈): 새 버전 효력. 투영은 `reset` 태스크를 attempt 없는 대기로 되돌리고, 최종 패키지를 비운다(패키지가 계획 digest를 담음, CL-102).
- 효력 계획 선택(`engine.plansOf`): 승인 전 = 마지막 제안, 승인 뒤 = 처음 승인한 버전 또는 마지막 `PlanMigrated`의 버전. 그 뒤의 제안이 대기 중 이행.
- `run.migration`: `{state, plan_digest, approvable, request_revision, preview, preview_digest, waiting}`. `run.migrations`: 지나간 이행 기록.
- 허용 동작: 제안된 이행이 승인 가능하면 `approve_plan`이 더해진다. 승인된 이행이 끝나기 전에는 `approve_apply`가 빠진다.

## 5. 시험 (`engine/migrate_test.go`, `plan/migrate_test.go`)

| 시험 | 확인 |
|---|---|
| `TestE2EPlanMigrationCarriesChangesRemovesAdds` | AT45 본체: 적용 승인 대기 중 이행. T01 승계(같은 attempt, 세션 1회), T02 변경 재실행, T03 제거(매니페스트·패키지·적용 결과에 없음), T04 신규 실행. 승인 전엔 옛 패키지도 승인 가능, 승인 뒤엔 적용 승인 거부. 새 패키지의 계획 digest = 새 버전. 적용 결과 확인 |
| `TestE2EPlanMigrationStaleDependents` | code 의존 소비자는 stale로 재실행, 독립 태스크는 승계. 소비자는 새 생산자 결과 위에서 다시 시작 |
| `TestE2EPlanMigrationWaitsForOpenTurn` | 열린 turn(폴링 worker)을 기다림(`waiting`, 대기 사유), turn 보고는 기록, 옛 attempt의 고정·채택 없음, 새 attempt 채택 |
| `TestPlanMigrationCommands` | 실행 설정 변경·같은 계획 거부(`invalid_command`), 틀린 미리보기 digest(`stale_precondition`), 계획 라운드 상한(`budget`), 뒤 제안이 앞 제안 대체, 적용 승인으로 제안 소멸, 그 뒤 제안 거부(`invalid_state`) |
| `TestE2EPlanMigrationCrashRecovers` | `PlanMigrated` 직전·재구성 ref 이동 직후 daemon 중단 → 재시작 뒤 이행 완료, `PlanMigrated` 1건 |
| `TestDiffPlans*`, `TestAffectsFollowsCodeAndContractOnly` | 분류, artifact 변경의 전파, 실행 설정 변경 거부, order 의존 제외 |
| `TestE2EPlanMigrationProposalHoldsAffectedWork` | 제안 동안 paused 태스크는 예약되지 않고(`plan_migration_proposed`) 나머지는 통합까지, 미리보기 digest 불변, 그 digest로 승인, 어떤 태스크도 두 번 하지 않음(F19) |
| `TestPlanMigrationWithdraw` | 효력 계획 재제안으로 거두기, 계획 라운드를 쓰지 않음, 멈춘 태스크가 이어 감 |
| `TestE2EPlanMigrationProposalLetsAnOpenTurnReport` | 제안 동안 paused 태스크의 열린 turn은 보고만 기록, 고정·채택 없음, digest 불변 |

9차 실측(6.44)에서 찾은 F19(도는 Run에서 미리보기가 바뀌어 승인 거부, v1 작업 낭비)와 F20(채택된 attempt가 "끝낼 attempt"에 나옴)을 CL-103으로 고쳤다(6.45).
