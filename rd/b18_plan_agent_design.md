# B18 계획 에이전트 — 요청에서 계획 제안까지

문서 버전: 0.1.0
작성일: 2026-11-19 (KST)
입력: 초안 v0.2 §1.2(1~4단계), §6 C01·C09, §7.1~§7.2, §15.3(계획 스키마 v2), `b16_daemon_api_design.md`, `progress.md`(번호 없는 P0 항목 "계획 에이전트")

## 1. 목적과 범위

지금은 사람이 계획 JSON을 써서 `POST /managed-runs`에 낸다. B18은 요구(RequestPackage)를 받아 계획 에이전트가 태스크 DAG를 제안하고, daemon이 계획 검사를 통과한 계획으로 Run을 만들어 계획 승인 대기까지 가게 한다.

범위 안:
- 요청 접수(RequestPackage, revision), 결정적 PlannerBrief, 계획 에이전트 1회 실행(headless CLI), 결과 해석, daemon이 정하는 칸 채우기, 계획 검사, 오류가 있으면 고쳐 달라는 재요청(상한까지).
- 계획 에이전트의 질문(C09의 계획 전 명확화)과 답.
- 승인 전 Run의 계획을 사용자 의견으로 다시 짜기(재계획).
- 조회·요청 API, B12 드라이버 명령.

범위 밖(후속):
- 실행 중 계획 변경(AT45, B09).
- 승인 전 기준선 검증을 계획 화면에 보이기(AT37).
- 화면(B10).

## 2. 결정

| ID | 결정 | 이유 |
|---|---|---|
| CL-70 | 계획 작성은 원장에 사실을 남기지 않는 준비 작업이다. 원장은 지금처럼 `RunCreated`·`PlanProposed`에서 시작한다. 진행 상태(작성 중·질문·실패)는 daemon 메모리의 작업(job)이고, 지시문과 응답은 데이터 폴더의 파일로 남긴다 | C-01(두 번째 원장 금지). 계획이 없으면 Run이 없고, 작성 중 daemon이 죽으면 다시 요청하면 된다(같은 요청 ID면 같은 작업) |
| CL-71 | 계획 에이전트는 리뷰어와 같은 방식의 headless CLI 1회 실행이다(Claude `-p` 읽기 도구만, Codex `exec` 읽기 전용 sandbox). 기준 SHA의 분리된 작업 트리에서, 관리 환경으로 돈다 | CL-55와 같은 근거. AO 세션을 만들지 않아 단일 prompter·세션 수명과 얽히지 않는다 |
| CL-72 | 에이전트는 계획의 일부만 쓴다: `tasks`, `resources`, `artifacts`. 나머지(스키마 버전, 프로젝트, 요청, 정책 버전, 기준 SHA, 게시 금지, 허용 binding, 상한, 통합·최종 profile, 적용 모드)는 daemon이 소유자 설정에서 채운다. 태스크의 빈 칸(worker binding, 검증 profile, 리뷰 정책)도 기본값으로 채운다 | 소유자가 정할 값을 에이전트가 바꾸지 못하게 한다(C-02, C-04). 에이전트가 틀릴 수 있는 칸을 줄인다 |
| CL-73 | 계획 검사(스키마·lint) 오류가 있으면 같은 지시문에 직전 제안과 오류 목록을 붙여 다시 실행한다. 상한은 설정 `planner.max_attempts`(기본 3). 상한에서도 오류가 남으면, 해석되는 계획이면 Run을 만들어 오류와 함께 보이고(승인 불가), 해석도 안 되면 작업 실패로 끝낸다 | 사용자가 무엇이 틀렸는지 보고 의견을 줄 수 있어야 한다 |
| CL-74 | 에이전트가 계획 대신 질문을 내면 작업은 `needs_input`으로 멈춘다. 답하면 요청 revision을 1 올리고 질문·답을 지시문에 넣어 다시 실행한다 | C09. 답은 요구의 일부가 되므로 revision이 바뀐다(REQ: request revision) |
| CL-75 | 재계획: 승인 전 Run에 사용자 의견을 주면 직전 계획과 의견을 붙여 다시 실행하고, 결과를 그 Run의 `propose_plan`으로 낸다(계획 라운드 1 소비) | 기존 명령과 상한(`max_planning_rounds`)을 그대로 쓴다 |
| CL-76 | 요청·답·재계획은 loopback에서만 받는다. 조회는 LAN에서도 된다 | CL-59와 같다 |

## 3. 자료

### 3.1 RequestPackage

```json
{
  "package_id": "calc-sub",
  "revision": 1,
  "title": "빼기 함수",
  "requirements": [
    {"id": "REQ-01", "text": "calc.sub(a, b)는 a - b를 돌려준다", "acceptance": ["pytest가 새 시험과 함께 통과"], "risk": "low"}
  ],
  "notes": "기존 add와 같은 형식"
}
```

검사: `package_id`와 요구 ID는 계획 ID 규칙(`plan.ValidID`), 요구 1개 이상, ID 중복 없음, 글 비지 않음, `risk`는 low·medium·high 또는 빈 값. revision이 0이면 1.

### 3.2 PlannerBrief

결정적 문서다(같은 입력이면 같은 바이트, digest를 작업에 기록).

- 요청: 제목, 요구(ID·글·수용 기준·위험), 메모, 질문과 답.
- 프로젝트 사실: 대상 ref와 기준 SHA, worker binding 목록, 검증 profile과 검사 ID 목록, 기본 profile, 병렬 상한·태스크 수 상한, 경로 대소문자 무시 여부.
- 저장소 파일 목록(기준 SHA의 추적 파일, 정렬, 400개까지. 넘으면 생략 수를 적는다).
- 직전 제안과 계획 검사 오류, 사용자 의견(있을 때).
- 규칙: 태스크는 검증 가능한 결과 하나, 요구 ID 모두 배정, `write_scope`는 저장소 상대 glob, 병렬 태스크의 범위는 겹치지 않게, 의존은 `contract`·`code`·`order`, 완료 조건마다 `verify`, 작은 요청은 태스크 하나.
- 출력 형식: 마지막에 JSON 객체 하나. `{"plan": {"tasks": [...], "resources": {...}, "artifacts": [...]}}` 또는 `{"questions": ["..."]}`.

### 3.3 결과 해석

출력에서 `plan` 또는 `questions` 키가 있는 마지막 JSON 객체를 쓴다(리뷰 결과 해석과 같은 방식). `plan` 안의 모르는 칸은 오류로 되돌린다.

### 3.4 daemon이 채우는 값

| 칸 | 값 |
|---|---|
| `schema_version`, `project_id`, `request`, `base` | 고정값, 요청, 대상 ref의 현재 SHA |
| `policy.owner_policy_version` | 설정 `plan_defaults.owner_policy_version`(기본 `local-1`) |
| `publication` | 둘 다 false |
| `providers.allowed_bindings` | worker binding 전체 + 리뷰어 binding |
| `limits` | 설정 `plan_defaults.limits`(없으면 엔진 기본값) |
| `integration.*_profile_id` | 설정 `plan_defaults.integration_profile_id`·`final_profile_id`(없으면 기본 검증 profile) |
| `apply.mode` | `auto` |
| 태스크 `role.allowed_bindings` | 비었으면 기본 worker binding |
| 태스크 `validation_profile_id` | 비었으면 기본 검증 profile |
| 태스크 `review.policy` | 비었으면 `independent_session` |

기본 worker binding은 `plan_defaults.worker_binding`, 없으면 이름순 첫 binding이다. 기본 검증 profile은 `plan_defaults.validation_profile_id`, 없으면 profile이 하나일 때 그것이다(둘 이상이고 설정이 없으면 계획 요청을 거부한다).

## 4. 구성

| 위치 | 내용 |
|---|---|
| `managedrun/planner` | `Request`·검사, `Defaults`, `Brief`·`RenderBrief`, `ParseProposal`, `Assemble`(daemon 값 채우기) |
| `managedrun/engine` | port `Planner`, `Deps.Planner`·`PlannerBinding`, `Controller.DraftPlan`(작업 트리 → 환경 → 실행 → 해석 → 채우기 → 계획 검사 → 재요청) |
| `managedrun/clireview` | `Planner`(같은 CLI 실행기), 실행 부분을 `Exec`로 공용화 |
| AO `service/managedrun` | 설정 `planner`·`plan_defaults`, 작업 관리(`planning.go`), `StartPlan`·`GetPlan`·`AnswerPlan` |
| AO `httpd` | `POST /managed-run-plans`, `GET /managed-run-plans/{id}`, `POST /managed-run-plans/{id}/answers` |
| `b12/b12.ps1` | `plan-request`, `plan-status`, `plan-answer` |

`DraftPlan`은 사실을 쓰지 않고 Controller 잠금도 잡지 않는다(CLI 실행이 길다). 계획 검사는 `CreateRun`과 같은 함수를 쓴다.

작업 상태: `planning` → `needs_input` | `created`(Run ID) | `failed`(이유). 작업 ID는 요청의 `requestId`(없으면 생성). 같은 ID의 요청은 같은 작업을 돌려준다.

증거 파일: `<data>/managedrun/<project>/planning/<job>/attempt-<n>.brief.md`, `attempt-<n>.out.txt`.

## 5. 시험

| AT | 시나리오 | 기대 |
|---|---|---|
| AT88 | 요구 1개 요청, 에이전트가 태스크 1개 제안 | Run이 `awaiting_plan_approval`, 계획에 daemon 값이 채워짐, 요구가 배정됨 |
| AT89 | 첫 제안에 계획 검사 오류(요구 미배정) | 오류를 붙여 재요청, 두 번째 제안으로 Run 생성 |
| AT90 | 상한까지 오류 | 해석되는 계획이면 승인 불가 Run과 오류, 아니면 작업 실패. 승인 없이는 실행 없음 |
| AT91 | 에이전트가 소유자 값(게시 허용, 유료 API, 다른 binding)을 쓰려 함 | 모르는 칸은 오류로 되돌리고, daemon 값이 이긴다 |
| AT92 | 에이전트가 질문 | 작업 `needs_input`, 답 뒤 revision 2로 다시 실행, 지시문에 질문·답 |
| AT93 | 승인 전 Run에 의견으로 재계획 | `propose_plan` 1회, 계획 라운드 소비, 직전 계획·의견이 지시문에 |
| AT94 | 같은 입력으로 지시문 두 번 | 같은 digest |
| AT95 | 계획 CLI가 실패·시간 초과·결과 없음 | 작업 실패와 이유, Run 없음 |
| AT96 | 실제 CLI로 계획(B12 sample) | 실측. 계획 승인 대기까지 |

## 6. 한계

- 계획 에이전트 실행은 host 게이트(B17)를 거치지 않는다(메모리 검사 없음).
- 작업은 daemon 재시작에 남지 않는다.
- 에이전트가 읽기 전용을 어기는지는 CLI 권한 설정에 기댄다. 분리된 작업 트리라 사용자 체크아웃은 바뀌지 않고, 작업 트리는 실행 뒤 지운다.

## 7. 구현 결과 (2026-11-19)

| 항목 | 결과 |
|---|---|
| managedrun | `planner`(요청 검사, 지시문, 결과 해석, 계획 조립), `engine/draft.go`(`Planner` port, `Deps.Planner`·`PlannerBinding`, `Controller.DraftPlan`), `clireview`(`Planner`, 실행부 `Exec` 공용화) |
| AO | `service/managedrun/planning.go`(`StartPlan`·`GetPlan`·`ListPlans`·`AnswerPlan`), 설정 `planner`·`plan_defaults`, HTTP `GET·POST /managed-run-plans`, `GET /managed-run-plans/{planId}`, `POST /managed-run-plans/{planId}/answers`, OpenAPI 재생성 |
| patch | `upstream/patches/b18_managedrun_plan_agent.patch`(b17 위 증분, 10개 파일). 기준 커밋에 b01~b17을 적용한 작업 트리에서 만들었다 |
| 드라이버 | `b12.ps1 plan-request [-File] [-Feedback]`, `plan-status`, `plan-answer`. 설정 서식에 `planner`(claude)와 `plan_defaults`, 요청 예 `templates/request-mul.json` |
| 시험 | `planner` 5개, 엔진 `TestDraftPlan*` 6개, `TestPlannerRunsHeadless`, AO `TestServicePlan*` 3개·`TestPlanSettings`·`TestManagedRunPlanRoutes`. 대응은 `evaluation_plan.md` AT88~AT96 |
| 실제 CLI(AT96 일부) | 2026-11-19 01:03, 격리 daemon에서 `plan-request`(요구 2개). `claude -p` 1회, 23초, 계획 검사 오류·경고 0. 독립 태스크 2개(T01 mul, T02 div)를 제안했고 `run-plan-c4e27a6f8d76`이 계획 승인 대기가 됐다. 계획용 작업 트리는 남지 않았다 |
| 계획의 실행(AT96) | 2026-11-19 09:30, 그 계획을 승인해 끝까지 돌렸다(B12 7차, `evaluation_plan.md` 6.15절). 두 태스크가 함께 돌아 2분 39초 뒤 최종 패키지, 수리·보류·질문 0, 리뷰 둘 다 승인, 적용 뒤 pytest 6 통과 |
| 하지 않은 것 | 질문·재계획 경로의 실제 CLI 확인, Codex를 계획 에이전트로 쓰는 경로의 실측 |
| Windows 전체 회귀 | `b18_verify_windows.cmd` 1차(01:06~01:31)는 실패 1(session manager의 `TestSpawn_UnconfirmedNativeModelPreventsTask`, B18이 바꾸지 않은 코드, 따로 돌리면 통과). 부하로 보지만 통과로 적지 않는다. 다시 돌려야 한다(`evaluation_plan.md` 6.14) |

설계와 달라진 점:
- 작업 목록 조회 `GET /managed-run-plans`를 더했다(daemon 재시작 전까지의 작업을 보기 위해).
- 계획이 만든 Run의 ID는 `run-<작업 ID>`다(같은 요청 ID의 재시도가 같은 Run이 되게).
- 증거 폴더는 `planning/<작업 ID>.r<요청 revision>`이다(답 뒤 다시 실행한 기록이 앞 기록을 덮지 않게).
