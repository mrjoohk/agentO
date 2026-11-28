# 요구사항 (REQ 블록) — 관리 실행 P0

문서 버전: 0.1.2  
작성일: 2026-10-29 (KST)  
개정일: 2026-10-30 (KST)  
입력: 초안 v0.2 §5(F01~F37), §10.5, §15.2~§15.5, 검토 7.2·7.8, `clarification_log.md`  
다음 문서: `if_list.md`

0.1.1 변경(2026-10-30): 구현 리뷰에서 나온 규칙에 맞춰 REQ-016, REQ-017, REQ-021, REQ-034, REQ-038의 요구와 수용 기준을 고쳤다(`clarification_log.md` CL-35~CL-46).

0.1.2 변경(2026-10-30): 수정에 대한 집중 리뷰에 맞춰 REQ-016의 요구와 수용 기준을 고쳤다(새 세션마다 환경·확인, 감시 대상 설정의 세션 기준, retry는 세션 회전, 관리 실행 git의 push 차단, CL-47~CL-49).

## 읽는 법

- 각 REQ는 출처(F·D·IM), 우선순위, 구현 위치, 요구, 수용 기준(Given/When/Then), 관련 시험(AT)을 가진다.
- 구현 위치의 `managedrun/<pkg>`는 이 버전에서 코드가 있는 곳이고, `AO adapter`는 AO 연결 단계(B05 이후)에서 구현할 곳이다.
- 수용 기준의 오류 코드는 초안 §15.3의 계획 검사 코드와 `managedrun`의 sentinel 오류 이름을 따른다.

## 요약

| 그룹 | REQ | 구현 위치 |
|---|---|---|
| A. 계획과 승인 | REQ-001~REQ-007 | managedrun/plan, managedrun/engine |
| B. 사실·상태·배정 | REQ-008~REQ-012 | managedrun/fact, managedrun/sched, managedrun/engine |
| C. 부작용·명령 | REQ-013~REQ-014 | managedrun/effect, managedrun/engine |
| D. 작업 공간·worker 경계 | REQ-015~REQ-016 | managedrun/gitx, managedrun/envguard, AO adapter |
| E. 후보와 게이트 | REQ-017~REQ-020 | managedrun/gitx, managedrun/gate |
| F. 검증 | REQ-021~REQ-024 | managedrun/validate, managedrun/testresult |
| G. 리뷰 | REQ-025~REQ-026 | managedrun/review |
| H. 실패 라우팅 | REQ-027~REQ-030 | managedrun/router |
| I. 예산 | REQ-031~REQ-032 | managedrun/budget |
| J. 통합 | REQ-033~REQ-037 | managedrun/manifest, managedrun/gitx, managedrun/sched |
| K. 최종 승인·적용 | REQ-038~REQ-041 | managedrun/finalpkg, managedrun/apply |
| L. AO 접점·운영 | REQ-042~REQ-050 | AO adapter(일부 managedrun) |

---

## A. 계획과 승인

### REQ-001 계획 스키마 v2의 엄격한 해석
- 출처: F07, IM-06 · 초안 §15.3
- 우선순위: P0 · 구현: managedrun/plan
- 요구: 계획은 스키마 v2로만 해석한다. 알 수 없는 필드, 다른 `schema_version`, 필수 필드 누락, JSON 뒤의 추가 데이터는 오류다.
- 수용 기준:
  - Given 초안 §15.3의 예시 JSON, When 해석하면, Then 오류 없이 해석되고 다시 직렬화해도 같은 의미 digest가 나온다.
  - Given 알 수 없는 필드가 있는 계획, When 해석하면, Then `E-SCHEMA` 오류가 필드 이름과 함께 나온다.
  - Given `schema_version`이 다른 계획, When 해석하면, Then `E-SCHEMA`.
- 관련 시험: AT02, AT72

### REQ-002 계획 구조 검사
- 출처: F07, IM-06, IM-11 · 초안 §7.4 2단계, §15.3
- 우선순위: P0 · 구현: managedrun/plan
- 요구: 의존 누락·순환·의존 종류 오류, ID 중복, 완료 조건 누락, verify 누락, 검증 profile 누락, 잘못된 경로, 잘못된 상한을 오류로 낸다. 오류가 하나라도 있으면 승인할 수 없다.
- 수용 기준:
  - Given T01→T02→T01 순환, When 검사하면, Then `E-DEP-CYCLE`이 순환 경로와 함께 나오고 `Approvable()`은 false다.
  - Given `contract` 간선인데 `artifact`가 없거나 그 산출물의 `producer`가 상류 태스크가 아님, When 검사하면, Then `E-DEP-KIND`.
  - Given write_scope에 `../x`, `/abs`, `a\b`, 빈 문자열, When 검사하면, Then 각각 `E-PATH`.
  - Given verify가 없는 완료 조건, When 검사하면, Then `E-VERIFY-MISSING`.
- 관련 시험: AT02, AT72

### REQ-003 요구 커버리지 검사
- 출처: F05, F07, IM-11, IM-12 · 초안 §7.4 3단계
- 우선순위: P0 · 구현: managedrun/plan
- 요구: 요청 패키지의 요구 ID 집합과 계획을 대조한다. 요청에 없는 요구 ID는 `E-REQ-UNKNOWN`, 어느 태스크도 다루지 않는 요구는 `E-REQ-UNCOVERED`, 같은 요구 집합과 겹치는 범위를 가진 태스크 쌍은 `W-REDUNDANT`다. 결과에 요구→태스크 커버리지 표를 담는다.
- 수용 기준:
  - Given 요구 REQ-001, REQ-002와 REQ-001만 다루는 계획, When 검사하면, Then `E-REQ-UNCOVERED(REQ-002)`.
  - Given 커버리지가 완전한 계획, When 검사하면, Then coverage 표의 모든 요구에 태스크가 1개 이상 있다.
- 관련 시험: AT72

### REQ-004 범위·자원 검사
- 출처: F07, F08, IM-06 · 초안 §7.2(배타 자원, 경로 표기)
- 우선순위: P0 · 구현: managedrun/plan, managedrun/pathglob
- 요구: 의존 관계로 순서가 정해지지 않은(병렬 가능한) 태스크 쌍을 찾는다. 두 태스크의 write_scope가 같은 경로를 만들 수 있으면 `W-SCOPE-OVERLAP`, 둘 다 같은 정의된 자원의 경로를 바꿀 수 있는데 둘 다 그 자원을 선언하지 않았으면 `E-RESOURCE-UNDECLARED`다. 정의되지 않은 자원 참조는 `E-RESOURCE-UNKNOWN`, 저장소 전체 범위(`**`)는 `W-SCOPE-BROAD`다. glob 중첩 판정은 '두 패턴이 함께 매칭하는 경로가 존재하는가'로 정확히 계산한다. 대소문자 무시 저장소는 대소문자를 무시하고 비교한다.
- 수용 기준:
  - Given 병렬 가능한 T02(`src/backend/**`)와 T03(`src/**/*.go`), When 검사하면, Then `W-SCOPE-OVERLAP(T02,T03)`.
  - Given `src/*.go`와 `src/*.ts`, When 중첩을 판정하면, Then 중첩 없음.
  - Given 자원 `dependency-lockfile{package-lock.json}`과, 그 파일을 범위에 포함하지만 자원을 선언하지 않은 병렬 태스크 2개, When 검사하면, Then `E-RESOURCE-UNDECLARED`.
- 관련 시험: AT06, AT72

### REQ-005 정책 검사와 권고
- 출처: F03, F04, F15, F25, D09, D10, D16, D25 · 초안 §15.3
- 우선순위: P0 · 구현: managedrun/plan
- 요구: `allow_paid_api_fallback=true`는 `E-PAID-API`, `allow_push` 또는 `allow_deploy`가 true면 `E-PUBLISH`, 태스크의 binding이 계획 허용 목록 밖이면 `E-PROVIDER`, 변경 태스크의 리뷰 정책이 `none`이면 `E-REVIEW-POLICY`다. 위험 high인데 `test_first`가 아니면 `W-TESTFIRST`, manual 완료 조건은 `W-MANUAL`이다. 태스크가 3개 이상이거나 위험 high가 있으면 `critique_required=true`다.
- 수용 기준:
  - Given `allow_paid_api_fallback: true`, When 검사하면, Then `E-PAID-API`이고 승인 불가.
  - Given 위험 high 태스크 1개, When 검사하면, Then `critique_required=true`이고 그 태스크에 `test_first`가 없으면 `W-TESTFIRST`.
- 관련 시험: AT16(일부), AT72, AT78(일부)

### REQ-006 계획 승인의 결박
- 출처: F14, IM-02, IM-16 · 초안 §10.4, §15.4
- 우선순위: P0 · 구현: managedrun/engine, managedrun/digest
- 요구: 계획 승인 명령은 plan digest, request revision, owner policy version을 전제로 가진다. 현재 값과 하나라도 다르면 거부한다. 승인 주체는 명령 본문이 아니라 서버가 인증한 context에서 온다.
- 수용 기준:
  - Given request revision이 3에서 4로 바뀐 뒤 revision 3 기준의 승인, When 승인하면, Then `ErrStalePrecondition`이고 `PlanApproved` 사실이 없다.
  - Given 의미 필드가 같고 공백·키 순서만 다른 계획 JSON, When digest를 계산하면, Then 같은 digest.
- 관련 시험: AT71, AT24(일부)

### REQ-007 승인 없는 실행 거부
- 출처: F05, F14 · 초안 §7.4 5단계
- 우선순위: P0 · 구현: managedrun/engine
- 요구: 현재 계획 digest에 대한 `PlanApproved`가 없으면 어떤 예약·작업 공간·세션도 만들지 않는다.
- 수용 기준:
  - Given 검사를 통과했지만 승인되지 않은 계획, When 실행 단계를 돌리면, Then `DispatchReserved` 사실과 EffectRecord가 0건이고 git ref·worktree가 생기지 않는다.
- 관련 시험: AT01

## B. 사실·상태·배정

### REQ-008 사실 기반 상태와 단일 기록 모듈
- 출처: F19, F20, IM-01 · 초안 §15.2
- 우선순위: P0 · 구현: managedrun/fact
- 요구: 상태는 저장하지 않고 append-only 사실에서 도출한다. 사실 유형마다 기록 모듈은 하나이며, 다른 모듈이 그 유형을 기록하면 거부한다. 도출은 결정적이다.
- 수용 기준:
  - Given `CandidateFrozen`을 검증 실행기 모듈 이름으로 기록, When 저장하면, Then `ErrNotOwner`.
  - Given 같은 사실 목록, When 두 번 도출하면, Then 두 결과의 정규화 JSON이 같다.
  - Given 실패 사실 뒤 `RouteDecided`가 없는 상태, When 도출하면, Then 태스크 상태는 `Routing`.
- 관련 시험: AT70

### REQ-009 허용 동작과 차단 사유
- 출처: F20, IM-16 · 초안 §15.5, §16
- 우선순위: P0 · 구현: managedrun/fact
- 요구: 도출 결과는 Run과 태스크마다 `state`, `wait_reason`, `allowed_actions`, `blocked_reasons`를 낸다. UI·CLI·원격은 이 값만 따른다.
- 수용 기준:
  - Given 승인 대기 계획, When 도출하면, Then Run의 allowed_actions에 `approve_plan`이 있고 `approve_apply`는 없다.
  - Given 보류된 태스크, When 도출하면, Then 그 태스크의 allowed_actions에 `resolve_hold`, `grant_budget`이 있고 wait_reason이 보류 사유다.
- 관련 시험: AT70

### REQ-010 Ready 도출
- 출처: F07, F08, F09, IM-06 · 초안 §7.2(의존 종류), §7.4 6단계, D13
- 우선순위: P0 · 구현: managedrun/fact(도출), managedrun/sched
- 요구: 태스크는 모든 의존의 시작 조건을 만족하고 선언한 배타 자원을 다른 태스크가 쥐고 있지 않을 때 Ready다. `contract`는 생산자 결과가 통합됨, `code`는 생산자 결과가 통합되고 그 항목을 포함한 매니페스트 버전의 통합 검증이 PASS, `order`는 생산자 결과가 통합됨이 조건이다. 배타 자원은 예약부터 통합까지 쥔다. 예약 때 기준 SHA는 그 시점의 매니페스트 tip이다.
- 수용 기준:
  - Given T01과 code 간선으로 의존하는 T02, When T01이 통합됐지만 통합 검증 전, Then T02는 Blocked(`wait_reason: dependency`).
  - Given 같은 상황에서 contract 간선, When 도출하면, Then T02는 Ready이고 예약의 기준 SHA는 T01이 들어간 tip이다.
  - Given 같은 배타 자원을 선언한 독립 태스크 2개, When 하나가 Implementing, Then 다른 하나는 Blocked(`wait_reason: resource`).
- 관련 시험: AT03, AT06

### REQ-011 선택 순서와 동시성 상한
- 출처: F08, F34, IM-06, IM-10 · 초안 §7.4 7단계, §11.3
- 우선순위: P0 · 구현: managedrun/sched
- 요구: Ready가 여럿이면 남은 임계 경로 길이 → 위험 high → 계획 순서로 고른다. 전체 동시 worker 상한과 계정별 상한을 넘겨 예약하지 않는다. 선택 결과와 근거는 예약 사실에 남는다.
- 수용 기준:
  - Given Ready 3개(임계 경로 2·1·1, 위험 low·high·low)와 동시 상한 2, When 선택하면, Then 첫째(임계 경로 2)와 둘째(위험 high)만 예약된다.
- 관련 시험: AT03

### REQ-012 취소와 임계 효과
- 출처: F16, IM-14 · 초안 §13.1, §8.5
- 우선순위: P0 · 구현: managedrun/engine
- 요구: 취소 요청은 언제나 받는다. 취소 뒤에는 새 예약·새 효과를 시작하지 않는다. 이미 시작한 임계 효과(통합 연산, 적용)는 끝까지 가거나 시작하지 않은 상태 중 하나로 끝나며 중간 상태가 없다.
- 수용 기준:
  - Given 실행 중 취소, When 실행 단계를 돌리면, Then 새 `DispatchReserved`가 없고 Run의 state는 `cancelled`.
  - Given 적용 효과가 시작된 뒤 취소, When 적용이 끝나면, Then `ApplyCompleted`가 기록되고 대상 ref는 후보이거나 기준 중 하나다.
- 관련 시험: AT18, AT62

## C. 부작용·명령

### REQ-013 EffectRecord와 재조정
- 출처: F17, F33, IM-09 · 초안 §13.2
- 우선순위: P0 · 구현: managedrun/effect
- 요구: DB 밖 부작용(ref 갱신, 작업 공간 생성, 세션 기동, 적용)은 의도(intent)를 먼저 기록하고 실행한 뒤 결과를 기록한다. 재시작 때 의도만 있는 효과는 종류별 탐침으로 done/not_done/unknown을 판정하고, unknown은 자동 재실행하지 않고 보류한다.
- 수용 기준:
  - Given ref 갱신 의도를 기록한 뒤 실행 전 중단, When 재조정하면, Then not_done.
  - Given ref 갱신 실행 뒤 결과 기록 전 중단, When 재조정하면, Then done이고 같은 갱신을 다시 하지 않는다.
  - Given ref가 기대한 이전 값도 새 값도 아님, When 재조정하면, Then unknown이고 보류 사실이 생긴다.
- 관련 시험: AT23, AT54

### REQ-014 명령 receipt
- 출처: F17, F26 · 초안 §15.4
- 우선순위: P0 · 구현: managedrun/engine
- 요구: 상태를 바꾸는 명령은 command ID와 payload digest를 receipt로 남긴다. 같은 ID·같은 payload는 처음 결과를 돌려주고 다시 실행하지 않는다. 같은 ID·다른 payload는 거부한다.
- 수용 기준:
  - Given 같은 승인 명령 두 번, When 처리하면, Then `PlanApproved`는 1건이고 두 응답이 같다.
  - Given 같은 command ID에 다른 plan digest, When 처리하면, Then `ErrReceiptConflict`.
- 관련 시험: AT04(일부), AT28

## D. 작업 공간·worker 경계

### REQ-015 정확한 기준 SHA의 작업 공간
- 출처: F09, D04 · 초안 §8.2, §8.3
- 우선순위: P0 · 구현: managedrun/gitx(단독), AO adapter(SEAM-01, SEAM-05)
- 요구: Attempt 작업 공간은 예약에 기록한 기준 SHA에서 만든다. 실행 중인 작업 공간을 뒤에서 rebase하지 않는다.
- 수용 기준:
  - Given 기준 SHA X로 예약, When 작업 공간을 만들면, Then 작업 공간 HEAD가 X이고 Attempt 브랜치가 X를 가리킨다.
- 관련 시험: AT03

### REQ-016 worker 환경 정리와 push 차단
- 출처: F15, F32, IM-08, D09, D10 · 초안 §8.4, §11.2
- 우선순위: P0 · 구현: managedrun/envguard, AO adapter(SEAM-01)
- 요구: worker 환경에서 provider API 키와 게시 토큰(`ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY`, `CODEX_API_KEY`, `GH_TOKEN`, `GITHUB_TOKEN`)을 빈 값으로 덮고, `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=Never`, `gc.auto=0`, git 자격 증명 도우미 초기화, push 차단 git 설정을 넣는다. 상속 환경에 이미 `GIT_CONFIG_COUNT`가 있으면 그 뒤에 이어 붙인다. 최종 환경을 검사해 위반을 돌려주는 함수를 둔다. 같은 환경을 검증 명령에도 쓴다. worker 시작 전과 매 turn 뒤에 모든 원격의 실제 push 대상이 차단돼 있는지 확인하고, 아니면 보류한다(0.1.1). 관리 실행 자신의 git 명령은 worker가 쓴 hook·fsmonitor를 실행하지 않고 키 변수를 보지 않는다(0.1.1). 새 세션(시작, 컨텍스트 회전, 인계, 리뷰어)마다 같은 환경을 만들어 검사·확인하고, 감시 대상 git 설정(push가 가는 곳, git이 스스로 실행하는 filter·driver·helper 등의 키, `info/attributes`, 기본 hook 디렉터리의 hook, 옛 원격 파일)의 기준을 줄마다 기록한다. turn·리뷰 뒤 기준에 없는 줄이 더해졌으면 관리 실행이 그 작업 공간에서 git 명령을 실행하기 전에 보류한다(더해진 것이 원격 url뿐이고 일반 차단이 막으면 통과). 이 보류의 retry는 세션을 회전해 새 환경과 새 기준을 만든다. 관리 실행 자신의 git에도 일반 push 차단을 넣어 git이 실행하는 프로그램 안의 push까지 막는다. 환경과 사실에는 URL의 비밀번호를 넣지 않는다(0.1.2).
- 수용 기준:
  - Given daemon 환경에 `OPENAI_API_KEY=sk-x`, When worker 환경과 검증 명령 환경을 만들면, Then 그 값이 비어 있고 검사 결과 위반이 없다.
  - Given push 차단 환경, When 로컬 경로·https·ssh·명시 pushurl 원격으로 push하면, Then 모두 실패하고 원격 ref가 바뀌지 않는다.
  - Given 사용자 설정에 원격 URL의 앞부분을 다른 곳으로 바꾸는 `pushInsteadOf`, When 그 원격으로 push하면, Then 실패한다.
  - Given worker가 turn 중에 원격에 pushurl을 넣음, When turn이 끝나면, Then 후보를 고정하지 않고 태스크가 F-INTEGRITY로 보류된다.
  - Given worker가 turn 중에 `info/attributes`와 `filter.<x>.smudge`(또는 `pushInsteadOf` 규칙)를 넣음, When turn이 끝나면, Then 관리 실행은 그 작업 공간에서 checkout·merge를 하기 전에 태스크를 보류한다(0.1.2).
  - Given push guard 보류를 소유자가 고침, When retry하면, Then 새 세션으로 회전하고 그 세션의 환경에 키가 비어 있으며 새 기준이 기록된다(0.1.2).
  - Given 리뷰어 세션, When 시작하면, Then 리뷰어 환경에도 키가 비어 있고 push가 막혀 있으며, 리뷰 중에 더해진 감시 대상 설정은 보류로 이어진다(0.1.2).
  - Given 토큰이 든 원격 URL(`https://u:tok@host/x.git`), When 환경을 만들고 기준을 기록하면, Then 환경 변수와 사실 어디에도 토큰이 없다(0.1.2).
- 관련 시험: AT48, AT50, AT53(Windows 실측은 B00)

## E. 후보와 게이트

### REQ-017 후보 고정
- 출처: F10, F19, F33, IM-07, IM-09 · 초안 §10.1, §8.2
- 우선순위: P0 · 구현: managedrun/gitx
- 요구: 후보는 기준 SHA를 부모로 하는 commit 1개다. 임시 index에 기준 tree를 읽고, 기준 대비 바뀐 경로(worker commit과 미커밋 변경, 무시되지 않은 미추적 파일) 가운데 게이트를 통과한 경로만 반영한다. 반영하는 내용은 게이트가 검사한 바이트다(작업 트리를 다시 읽지 않는다, 0.1.1). worker의 index·브랜치는 건드리지 않는다. 후보 commit은 `refs/ao/runs/<run>/snapshots/<task>/<attempt>/<n>`으로 보존하고, 제외한 경로를 기록한다. trailer `AO-Run`, `AO-Task`, `AO-Attempt`를 단다.
- 수용 기준:
  - Given worker가 일부는 commit하고 일부는 미커밋으로 남김, When 고정하면, Then 후보 tree는 둘을 모두 반영하고 worker 브랜치 HEAD는 그대로다.
  - Given 작업 공간을 지우고 `git gc --prune=now`, When 후보 ref를 조회하면, Then commit이 남아 있다.
- 관련 시험: AT12, AT55

### REQ-018 범위 게이트
- 출처: F07, F31, IM-07 · 초안 §10.1
- 우선순위: P0 · 구현: managedrun/gate
- 요구: 바뀐 경로가 write_scope ∪ 승인된 범위 확장 밖이면 F-SCOPE 신호를 낸다. AO 관리 파일(`.claude/settings.local.json` 등 설정한 목록)과 symlink는 범위 판정 전에 후보에서 제외하고 기록한다.
- 수용 기준:
  - Given write_scope `src/**`와 `docs/a.md` 변경, When 게이트를 돌리면, Then F-SCOPE에 `docs/a.md`가 있고 채택되지 않는다.
- 관련 시험: AT40

### REQ-019 무결성 게이트
- 출처: F31, IM-07 · 초안 §10.1, §10.2(신뢰 기반)
- 우선순위: P0 · 구현: managedrun/gate, managedrun/validate
- 요구: 보호 경로 변경(태스크가 허용받지 않은 것), 추가된 줄의 skip·ignore 표식, 기준선보다 줄어든 실행 시험 수는 F-INTEGRITY다. 허용받은 보호 경로 변경도 표시 대상으로 남긴다.
- 수용 기준:
  - Given 보호 경로 `scripts/validate.sh` 변경, When 게이트를 돌리면, Then F-INTEGRITY와 경로.
  - Given 시험 파일에 `t.Skip(` 줄 추가, When 게이트를 돌리면, Then F-INTEGRITY(skip 표식).
  - Given 기준선 시험 10개, 후보 실행 시험 9개, When 검증 결과를 판정하면, Then F-INTEGRITY(시험 수 감소).
- 관련 시험: AT39

### REQ-020 비밀·대용량·빌드 출력
- 출처: F03, F31, IM-07, IM-23 · 초안 §10.1
- 우선순위: P0 · 구현: managedrun/gate
- 요구: 추가·변경된 내용에 비밀 패턴이 있으면 후보를 만들지 않고 보류 신호를 낸다. 크기 상한을 넘는 파일과 빌드 출력 패턴의 미추적 파일은 후보에서 제외하고 기록한다.
- 수용 기준:
  - Given 미추적 `.env`에 `-----BEGIN PRIVATE KEY-----`, When 고정하면, Then 후보 없음, F-INTEGRITY(secret).
  - Given 6 MiB 미추적 파일(상한 5 MiB), When 고정하면, Then 후보에서 제외되고 excluded 목록에 이유와 함께 있다.
- 관련 시험: AT41

## F. 검증

### REQ-021 실제 명령 실행과 결박
- 출처: F06, F11, D06 · 초안 §10.2
- 우선순위: P0 · 구현: managedrun/validate
- 요구: 검증은 후보 commit을 체크아웃한 별도 작업 공간에서 profile의 명령을 셸 없이 argv로 실행한다. 결과는 검사별 PASS/FAIL/TIMEOUT/ERROR와 로그 경로, 후보 tree, profile digest, 환경 fingerprint에 결박된다. 필수 검사가 PASS가 아니면 전체는 FAIL 또는 BLOCKED이며, 결과를 모르면 PASS가 아니다. worker의 보고는 검증 결과가 되지 않는다.
- 수용 기준:
  - Given exit 1을 내는 필수 검사, When 검증하면, Then FAIL이고 로그가 남는다.
  - Given 제한 시간을 넘는 검사, When 검증하면, Then TIMEOUT이고 프로세스가 종료돼 있다.
  - Given worker가 '모든 시험 통과'라고 보고했지만 검사가 실패, When 채택을 판단하면, Then 채택되지 않는다.
  - Given 시험 보고는 모두 통과지만 exit 1로 끝나는 필수 검사(커버리지 문턱 등), When 검증하면, Then FAIL이다(0.1.1).
- 관련 시험: AT09, AT11, AT13

### REQ-022 기준선 차이 판정
- 출처: F31, IM-07 · 초안 §10.2(기준선)
- 우선순위: P0 · 구현: managedrun/testresult, managedrun/validate
- 요구: Run 시작 때 기준 SHA에서 기준선을 만든다. 후보 판정은 시험 단위로 new(기준선 통과·없음 → 후보 실패), preexisting(둘 다 실패), fixed(기준선 실패 → 후보 통과)로 나눈다. 시험 단위 결과가 없는 검사가 기준선과 후보 모두 실패면 BLOCKED다.
- 수용 기준:
  - Given 기준선에서 이미 실패하는 시험 A와 후보에서 새로 실패한 시험 B, When 판정하면, Then new=[B], preexisting=[A], 경로는 F-REGRESSION(B만).
  - Given 기존 실패만 있는 후보, When 판정하면, Then 태스크 실패가 아니고 최종 패키지의 기존 실패에 A가 있다.
- 관련 시험: AT37

### REQ-023 불안정 시험
- 출처: F11, F31, D15 · 초안 §10.2(불안정 시험)
- 우선순위: P0 · 구현: managedrun/validate
- 요구: 실패한 검사를 같은 snapshot에서 다시 실행한다(초깃값 1회). 결과가 바뀌면 FLAKY다. 필수 검사의 FLAKY는 BLOCKED이며, flaky 시험이 모두 격리 목록에 있으면 경고 후 통과한다. 재실행은 수정 라운드를 쓰지 않는다.
- 수용 기준:
  - Given 첫 실행 실패·재실행 통과, When 검증하면, Then FLAKY, 필수 검사면 BLOCKED, repair 소비 0.
- 관련 시험: AT38

### REQ-024 검증 재사용
- 출처: F35, IM-02 · 초안 §8.3, §10.2
- 우선순위: P0 · 구현: managedrun/validate
- 요구: 재사용 키는 (tree, profile digest, 환경 fingerprint, workspace 등급)이다. 같은 키의 PASS 결과가 있으면 다시 실행하지 않고 `reused_from`을 남긴다.
- 수용 기준:
  - Given 통합 commit tree가 이미 검증한 후보 tree와 같음, When 통합 검증하면, Then 명령을 실행하지 않고 reused_from이 그 검증이다.
- 관련 시험: AT46

## G. 리뷰

### REQ-025 독립 리뷰의 입력·triage·사후 무결성
- 출처: F12, IM-13 · 초안 §10.3
- 우선순위: P0 · 구현: managedrun/review
- 요구: 리뷰는 후보 commit의 별도 snapshot 작업 공간에서 실행한다. 지적의 path:line 인용이 그 commit의 내용과 맞지 않으면 REJECTED-MISQUOTE로 두고 수정 대상에서 뺀다. 리뷰가 끝난 뒤 그 작업 공간의 HEAD·status가 바뀌었으면 리뷰를 무효로 한다. 통과한 blocker/major만 F-REVIEW다.
- 수용 기준:
  - Given 실제 줄과 다른 인용을 가진 major 지적, When triage하면, Then REJECTED-MISQUOTE, repair 소비 0.
  - Given 리뷰 중 snapshot 작업 공간의 파일이 바뀜, When 사후 점검하면, Then 리뷰 무효.
- 관련 시험: AT14, AT58, AT59

### REQ-026 이의
- 출처: F12, IM-13 · 초안 §10.3(이의)
- 우선순위: P0 · 구현: managedrun/review(처분 상태), AO adapter(재심 세션)
- 요구: worker가 근거와 함께 지적을 거부하면 그 지적을 DISPUTED로 두고 다른 리뷰 세션 1회 재심을 요청한다. 재심 뒤에도 엇갈리면 UNRESOLVED로 최종 패키지에 표시하고 그 지적의 수정 루프를 끝낸다.
- 수용 기준:
  - Given 재심 뒤에도 엇갈린 지적, When 최종 패키지를 만들면, Then '미해결 이의'에 그 지적이 있다.
- 관련 시험: AT60

## H. 실패 라우팅

### REQ-027 실패 분류와 경로
- 출처: F28, IM-03 · 초안 §10.5
- 우선순위: P0 · 구현: managedrun/router
- 요구: 실패 신호를 §10.5 표의 분류로 나누고, 분류마다 경로(수정·재시도·보류·명확화·재오픈 등)와 차감 버킷, 사람에게 올리는 조건을 적용한다. 분류할 수 없으면 F-UNKNOWN으로 보류한다.
- 수용 기준:
  - Given 기준선 대비 새 실패, When 라우팅하면, Then F-REGRESSION, 경로 repair, 버킷 repair.
  - Given 시간 초과, When 라우팅하면, Then F-INFRA, 경로 retry, 버킷 infra_retry.
  - Given 보고 없이 idle, When 라우팅하면, Then 보고 요청 1회(repair 소비 0), 그 뒤에도 없으면 보류.
- 관련 시험: AT21, AT44, AT73

### REQ-028 실패 서명과 반복 보류
- 출처: F28, IM-03 · 초안 §10.5, §11.3
- 우선순위: P0 · 구현: managedrun/router
- 요구: 실패 서명은 분류, 실패 검사·시험 ID, 정규화한 오류 줄(숫자·경로·시각 제거), 지적 ID의 digest다. 같은 태스크에서 같은 서명이 연속 2회면 세 번째 수정 없이 보류한다.
- 수용 기준:
  - Given 같은 시험이 같은 메시지(줄 번호만 다름)로 두 라운드 연속 실패, When 라우팅하면, Then hold.
- 관련 시험: AT68

### REQ-029 RepairBrief
- 출처: F28, IM-03 · 초안 §10.5
- 우선순위: P0 · 구현: managedrun/router
- 요구: 수정 지시는 실패 분류, 실패 검사·시험과 핵심 로그 발췌, 통과한 리뷰 지적, 범위 제약, 남은 예산으로 결정적으로 만든다. 16 KiB를 넘으면 정해진 순서로 줄이고 줄였다고 표시한다. 같은 입력이면 같은 digest다.
- 수용 기준:
  - Given 같은 입력, When 두 번 만들면, Then 같은 바이트열과 digest, 크기 16 KiB 이하.
- 관련 시험: AT67

### REQ-030 입력 대기 세션 전송 보류
- 출처: F28, 아키텍처 원칙(sessionguard) · 초안 §10.5
- 우선순위: P0 · 구현: managedrun/engine, AO adapter(SEAM-03)
- 요구: worker 세션이 입력 대기(blocked)면 수정 지시를 보내지 않고 대기 사유를 남긴다. idle이 되면 보낸다.
- 수용 기준:
  - Given 권한 요청으로 멈춘 세션, When 수정 지시를 보내려 하면, Then 전송 0건, wait_reason `session_blocked`.
- 관련 시험: AT69

## I. 예산

### REQ-031 사실에서 계산하는 예산
- 출처: F15, F34, IM-10 · 초안 §11.3
- 우선순위: P0 · 구현: managedrun/budget
- 요구: 수정·리뷰·재오픈·인프라 재시도·통합·계획·회전·인계 횟수와 agent·validation 시간은 사실에서 계산한다. 별도 카운터가 없으므로 재시작·세션 교체·provider 교체로 초기화되지 않는다. 상한에 닿으면 새 시도를 하지 않고 보류한다.
- 수용 기준:
  - Given repair 2회를 쓴 태스크, When 같은 사실 저장소로 새 controller를 만들면, Then repair 잔여는 0이고 세 번째 수정 대신 보류.
- 관련 시험: AT15

### REQ-032 BudgetGrant
- 출처: F14, F34, IM-10 · 초안 §10.4
- 우선순위: P0 · 구현: managedrun/budget, managedrun/engine
- 요구: 예산 연장은 계획 digest를 바꾸지 않는 승인 사실이다. 버킷·대상·증분·결박 plan digest를 기록하며 기존 계획 승인은 유효하다.
- 수용 기준:
  - Given repair 소진으로 보류된 태스크, When repair +1을 승인하면, Then plan digest 불변, 태스크가 다시 Ready이고 잔여 1.
- 관련 시험: AT76

## J. 통합

### REQ-033 매니페스트와 직렬 큐
- 출처: F13, F29, IM-04, D12, D21 · 초안 §8.2, §8.3
- 우선순위: P0 · 구현: managedrun/manifest, managedrun/gitx
- 요구: 채택된 후보는 직렬 큐로 한 번에 하나씩 통합한다. 항목은 후보의 변경을 현재 tip에 3-way로 적용한 squash commit 1개이고 trailer `AO-Run`, `AO-Task`, `AO-Attempt`, `AO-Snapshot`, `AO-Req`를 단다. 통합 ref는 매니페스트 tip이며 CAS(`update-ref <ref> <new> <old>`)로만 바꾼다. 앞 항목의 통합 검증이 끝나야 다음 항목을 반영한다.
- 수용 기준:
  - Given 같은 base에서 시작한 독립 후보 2개, When 차례로 통합하면, Then 통합 ref의 이력은 base 위 commit 2개이고 각 commit에 trailer가 있다.
  - Given 통합 ref가 매니페스트 tip과 다름, When 다음 항목을 통합하면, Then CAS가 실패하고 F-INTEGRITY.
- 관련 시험: AT03, AT21

### REQ-034 통합 실패 귀속과 재구성
- 출처: F28, F29, F30, IM-04 · 초안 §8.3(실패 귀속)
- 우선순위: P0 · 구현: managedrun/manifest, managedrun/engine
- 요구(0.1.1 수정): 통합 검증의 새 실패(Run 기준선 대비)는 그 매니페스트 버전이 바꾼 항목(덧붙인 항목, 또는 재오픈 결과로 교체한 항목)에 귀속한다. 매니페스트를 바꾸기 전 버전의 내용으로 되돌린 새 버전을 만들고, 해당 태스크를 현재 tip 기준으로 재오픈하며, 예산은 그 태스크에서 차감한다. 귀속할 항목이 없거나 검증이 blocked면 Run을 보류하고, 그 보류의 재시도는 같은 버전을 다시 검증한다. (0.1.0은 '직전 버전 대비, 마지막 항목'이었는데, 교체가 제자리에서 일어나 원인이 아닌 항목을 비난했고 항목을 뺀 버전의 시험 수 감소를 무결성 실패로 오판했다.)
- 수용 기준:
  - Given 두 번째 항목 통합 뒤 새 실패, When 처리하면, Then 매니페스트 v(n+1)은 첫 항목만 가지고, 둘째 태스크에 경로 결정(원인 F-INTEG)과 재오픈, 그 태스크의 repair 소비 +1.
  - Given 통과한 [T01, T02]에서 T01을 재오픈해 교체한 버전이 실패, When 처리하면, Then 실패는 T01에 귀속되고 매니페스트는 교체 전 내용으로 돌아가며 T02는 그대로다.
  - Given 통합 검사가 실행 불가(blocked)로 Run 보류, When 소유자가 고친 뒤 재시도하면, Then 같은 버전을 다시 검증한다.
- 관련 시험: AT44

### REQ-035 하류 시작 기준점
- 출처: F08, F13, D13 · 초안 §7.2
- 우선순위: P0 · 구현: managedrun/sched
- 요구: REQ-010의 조건을 만족한 시점의 매니페스트 tip을 하류 Attempt의 기준 SHA로 쓴다.
- 수용 기준:
  - Given T01(통합·검증 완료)과 code 간선의 T02, When T02를 예약하면, Then 기준 SHA = T01 항목이 들어간 tip.
- 관련 시험: AT03

### REQ-036 ref 무결성 감시
- 출처: F32, IM-08 · 초안 §8.4
- 우선순위: P0 · 구현: managedrun/gitx, managedrun/engine
- 요구: 관리 실행이 소유한 ref(`refs/ao/runs/<run>/…`, Attempt 브랜치를 제외한 통합·보존 ref)의 기대값을 사실에서 계산하고, 통합 연산·적용 전 경계에서 실제 값과 대조한다. 다르면 F-INTEGRITY로 보류한다.
- 수용 기준:
  - Given 외부에서 통합 ref를 다른 commit으로 옮김, When 다음 경계에 도달하면, Then 보류와 어긋난 ref 목록.
- 관련 시험: AT48

### REQ-037 재오픈과 계약 digest
- 출처: F30, F35, IM-05, D11 · 초안 §7.5, C08
- 우선순위: P0 · 구현: managedrun/engine, managedrun/manifest
- 요구: 재오픈은 같은 계획 버전의 같은 태스크에 새 Attempt를 연다. 재채택되면 매니페스트에서 그 항목을 교체(replace)하고 재구성한다. 생산자의 계약 산출물 digest(산출물 경로들의 blob ID 목록 digest)가 같으면 contract 소비자는 stale이 아니고, 다르면 stale이다.
- 수용 기준:
  - Given 계약 경로를 바꾸지 않는 재채택, When 재구성하면, Then 소비자 stale 아님.
  - Given 계약 경로를 바꾼 재채택, When 재구성하면, Then 소비자 `StaleMarked`.
- 관련 시험: AT42, AT43

## K. 최종 승인·적용

### REQ-038 최종 패키지와 위험 요약
- 출처: F14, F20, IM-24 · 초안 §16
- 우선순위: P0 · 구현: managedrun/finalpkg
- 요구: 최종 패키지는 매니페스트 tip·tree, 항목, 증거 digest와 위험 요약(보호 경로 변경, 시험 수 변화와 skip, 미해결 이의, flaky, 기존 실패, manual 완료 조건, 범위 확장, 비관리 활동, 재사용 검증, 리뷰 독립성, 포기한 태스크와 그 요구 — 0.1.1)을 결정적 순서로 담는다. 빈 항목은 '없음'으로 둔다. 패키지 digest가 승인 대상이다.
- 수용 기준:
  - Given 위 항목이 하나씩 있는 Run, When 패키지를 두 번 만들면, Then 모든 항목이 있고 두 digest가 같다.
- 관련 시험: AT74

### REQ-039 적용 승인의 결박
- 출처: F14, IM-16 · 초안 §15.4
- 우선순위: P0 · 구현: managedrun/engine
- 요구: 적용 승인은 final package digest, expected target SHA, 적용 모드를 전제로 가진다. Run의 다른 사실이 늘어도 세 값이 같으면 수락한다.
- 수용 기준:
  - Given 패키지 생성 뒤 관련 없는 사실 추가, When 같은 digest로 승인하면, Then 수락.
- 관련 시험: AT64

### REQ-040 적용 모드와 사전·사후 점검
- 출처: F13, IM-14, D17 · 초안 §8.5
- 우선순위: P0 · 구현: managedrun/apply
- 요구: `auto`는 대상 브랜치가 어느 작업 트리에 체크아웃돼 있으면 A1(그 작업 트리에서 fast-forward), 아니면 A2(`update-ref` CAS)다. A3는 결과 브랜치만 만든다. 사전 점검: 대상 = 예상 기준, 변경 파일과 사용자 dirty 파일의 교집합 없음, 변경 파일 잠금 탐침 통과. 사후 대조: 대상 = 최종 commit, 변경 파일 내용 = 최종 tree. 실패하면 자동 reset 없이 전후 상태를 보고한다.
- 수용 기준:
  - Given 대상이 체크아웃된 저장소와 깨끗한 작업 트리, When 적용하면, Then A1, HEAD = 최종 commit, 사후 대조 통과.
  - Given 사용자가 변경 대상 파일을 수정해 둔 상태, When 적용하면, Then 사전 점검 실패, ref·파일 불변, A3 제안.
  - Given 잠금 탐침이 실패하는 파일, When 적용하면, Then 사전 점검 실패, 변경 없음.
- 관련 시험: AT61, AT23

### REQ-041 오래된 승인 거부
- 출처: F13, F14, F24 · 초안 §10.4
- 우선순위: P0 · 구현: managedrun/engine, managedrun/apply
- 요구: 승인 뒤 대상 브랜치가 움직였거나(실제 ≠ expected target SHA) 패키지 digest가 바뀌었으면 적용하지 않는다.
- 수용 기준:
  - Given 승인 뒤 사용자가 대상에 commit 추가, When 적용하면, Then `ErrStalePrecondition`, 대상 불변.
- 관련 시험: AT22

## L. AO 접점·운영

### REQ-042 단일 prompter
- 출처: F32, IM-08 · 초안 §17.1 SEAM-03, SEAM-04
- 우선순위: P0 · 구현: AO adapter
- 요구: 관리 세션에는 관리 실행만 프롬프트를 보낸다. lifecycle nudge는 `sendOnce`에서 억제하고 신호를 라우터로 넘긴다. autoReview와 Chat 사용량 자동 재개를 끈다.
- 수용 기준: Given 관리 세션에 CI 실패·리뷰 댓글·병합 충돌 조건, When lifecycle이 돌면, Then 세션 입력 0건, 라우터 신호 기록.
- 관련 시험: AT47

### REQ-043 비관리 활동 탐지
- 출처: F32, F37, IM-22 · 초안 §8.6
- 우선순위: P0 · 구현: AO adapter(SEAM-02)
- 요구: 활성 Run 프로젝트에서 Run과 연결되지 않은 세션과 대상 브랜치 직접 commit을 감지해 표시한다. 비관리 결과는 채택하지 않는다.
- 수용 기준: Given 활성 Run 프로젝트에서 `ao spawn`, When 도출하면, Then 비관리 표시, 채택 불가.
- 관련 시험: AT49

### REQ-044 프로젝트 동시성
- 출처: F37, D22 · 초안 §8.6
- 우선순위: P0 · 구현: managedrun/engine(등록), AO adapter(영속)
- 요구: (project, target_ref)당 활성 Run은 1개다. 두 번째 Run은 대기열에 들어간다.
- 수용 기준: Given 활성 Run이 있는 같은 대상, When 새 Run을 시작하면, Then `ErrTargetBusy`와 대기 순번.
- 관련 시험: AT63

### REQ-045 계정 회로차단과 인계 결정
- 출처: F15, F22, F34, IM-10 · 초안 §11.3, §12.3
- 우선순위: P0 · 구현: managedrun/router(결정 함수), AO adapter(신호)
- 요구: 구독 한도 신호는 그 계정의 새 배정을 멈춘다. 인계 결정은 진행도·남은 예산·재개 시각·대상 capability·리뷰어 독립성으로 대기·인계·회전·보류를 정하고 입력과 결정을 사실로 남긴다. 유료 API 경로는 후보가 아니다.
- 수용 기준: Given 같은 계정의 한 세션이 한도 도달, When 다음 배정, Then 그 계정 배정 0건, 태스크별 인계 결정 사실.
- 관련 시험: AT16, AT52, AT53

### REQ-046 결정 요청 알림
- 출처: F36, IM-16 · 초안 §16
- 우선순위: P0 · 구현: AO adapter(SEAM-10)
- 요구: 계획·적용 승인 대기, 보류, 명확화, 예산, 인증 만료를 알림으로 보낸다.
- 관련 시험: AT51

### REQ-047 replay에 의존하지 않는 재연결
- 출처: F26, IM-17 · 초안 §14.4
- 우선순위: P0 · 구현: managedrun/fact(changes-since), AO adapter
- 요구: 클라이언트는 snapshot과 receipt 조회만으로 상태를 복원할 수 있다. 관리 실행 사실은 seq 이후 조회를 제공하고, 보존 범위를 넘은 seq는 전체 재조회를 요구한다.
- 관련 시험: AT65, AT29

### REQ-048 원격 기본 OFF
- 출처: F26, D07, D26 · 초안 §14
- 우선순위: P0 · 구현: AO adapter
- 요구: 외부 listener·tunnel을 자동으로 열지 않는다. 원격 approve는 unsupported다.
- 관련 시험: AT26, AT27

### REQ-049 메모리 노후화
- 출처: F21, IM-18 · 초안 §12.2
- 우선순위: P0(B09) · 구현: 후속
- 요구: 메모리 항목은 anchor(path, blob)를 가지고, anchor 파일이 바뀌면 needs_revalidation으로 표시한다.
- 관련 시험: AT75

### REQ-050 기존 AO 동작 보존
- 출처: F27 · 초안 §17.1 불변식 점검표
- 우선순위: P0 · 구현: AO adapter
- 요구: 비관리 세션의 New task·PR·리뷰·nudge 동작이 바뀌지 않는다.
- 관련 시험: AT36

## 부록. F → REQ 대응

| F | REQ |
|---|---|
| F01 | REQ-015(작업 공간 경계), REQ-044 |
| F02 | REQ-006(정책·지침 버전 결박) — 지침 전달 확인은 AO adapter(SEAM-12) |
| F03 | REQ-005, REQ-020 |
| F04 | REQ-005 |
| F05 | REQ-003, REQ-007 |
| F06 | REQ-021 |
| F07 | REQ-001~REQ-004 |
| F08 | REQ-010, REQ-011, REQ-035 |
| F09 | REQ-010, REQ-015 |
| F10 | REQ-017 |
| F11 | REQ-021, REQ-023 |
| F12 | REQ-025, REQ-026 |
| F13 | REQ-033, REQ-040 |
| F14 | REQ-006, REQ-032, REQ-038, REQ-039, REQ-041 |
| F15 | REQ-016, REQ-031, REQ-045 |
| F16 | REQ-012 |
| F17 | REQ-013, REQ-014 |
| F18 | REQ-013(정리 효과) — 프로세스 트리 정리는 AO adapter |
| F19 | REQ-008, REQ-017 |
| F20 | REQ-009, REQ-038 |
| F21 | REQ-049 |
| F22 | REQ-045 |
| F23 | REQ-006(주체는 서버 context) |
| F24 | REQ-041, REQ-037 |
| F25 | REQ-005 |
| F26 | REQ-047, REQ-048 |
| F27 | REQ-050 |
| F28 | REQ-027~REQ-030 |
| F29 | REQ-033, REQ-034 |
| F30 | REQ-034, REQ-037 |
| F31 | REQ-018~REQ-023 |
| F32 | REQ-016, REQ-036, REQ-042, REQ-043 |
| F33 | REQ-013, REQ-017 |
| F34 | REQ-011, REQ-031, REQ-032 |
| F35 | REQ-024, REQ-037 |
| F36 | REQ-046 |
| F37 | REQ-043, REQ-044 |
