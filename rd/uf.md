# UF 블록 — managedrun 0.1

문서 버전: 0.3.3  
작성일: 2026-10-29 (KST)  
개정일: 2026-12-18 (KST)  
입력: `if_decomposition.md`, `requirements.md`  
다음 문서: `uf_if_coverage_review.md`, `evaluation_plan.md`

0.2.0 변경: 구현을 끝낸 뒤 위치(함수 이름·서명), 규칙, 시험 이름을 코드와 다시 맞췄다. 바뀐 곳은 UF-04, UF-09~UF-12, UF-14, UF-15, UF-23, UF-25, UF-26, UF-35~UF-37이다.

0.3.0 변경: 독립 리뷰 세 건(제어 로직 10건, git·이식성 13건과 경미 항목, 그 수정에 대한 집중 리뷰 9건)의 수정을 반영했다. 바뀐 규칙은 UF-04, UF-09~UF-11, UF-13~UF-19, UF-21, UF-23, UF-25, UF-29, UF-33~UF-36에 있다. 지적 목록과 조치는 `uf_if_coverage_review.md` 6절. 시험 칸에 코드의 시험 함수 240개를 모두 배정했다(도우미 `TestHelperProcess` 제외).

0.3.1 변경: 저장소 계약 시험 `storetest`(UF-09, UF-14, UF-37)를 더했다. AO SQLite 저장소(B01, SEAM-08)가 메모리 저장소와 같은 계약을 통과하는지 이 시험으로 확인한다. 시험 칸에 코드의 시험 함수 242개를 모두 배정했다(`storetest.Engine` 시나리오 포함).

0.3.2 변경: AO 세션 연결(B15a)에 맞춰 UF-36에 규칙 8(작업 공간 경로는 Create 뒤에 정해질 수 있다, 재조정 때 경로를 다시 묻는다), 규칙 9(글로 남은 완료 보고 해석 `ParseCompletionReport`), 규칙 10(`RequestWorker`: 전달로 판단하는 시작, 요청 ID로 하는 대기)을 더했다. 독립 리뷰의 지적을 반영했다(`b15_session_port_design.md` 7절, CL-50~52). 시험 칸에 코드의 시험 함수 245개를 모두 배정했다.

0.3.3 변경(2026-12-18): 긴 경로·submodule·LFS 저장소(CL-146, AT77)에 맞춰 바꿨다. UF-06에 엔진의 저장소 점검(규칙 5), UF-16에 `Submodules`·`LFSStatus`, UF-17 규칙 1·2에 submodule 폴더와 gitlink를 더했다. B 단계 기능의 시험은 CL-143대로 UF에 배정하지 않는다(CL-147): AO 연결, 계획 에이전트, host 게이트, 계획 이행, 정리, 비동기 검증·리뷰, 원격은 UF 블록이 없는 기능이다. 기능과 시험의 대응은 `evaluation_plan.md` 4절·6.x가 정본이다.

UF는 한 패키지 안에서 시험할 수 있는 단위 기능이다. 블록마다 위치(패키지·함수), 연결 IF·REQ, 입력·출력, 규칙, 오류, 결정성, 시험을 둔다. 시험 칸의 이름은 `managedrun` 안의 Go 시험 함수다.

공통 규칙:

- 시각은 주입한 clock(UTC)만 쓴다. ID는 주입한 `NewID`로 만든다.
- 오류는 패키지 sentinel(`errors.Is`로 비교)과 구조화된 결과로 낸다. 문자열 비교에 기대지 않는다.
- git은 `gitx.Runner` port로만 실행한다. 읽기 명령은 `--no-optional-locks`로 worker의 index를 건드리지 않는다.
- worker는 작업 트리가 공유하는 git 설정·hook·attributes를 쓸 수 있다. 그래서 관리 실행의 git 명령은 hook·fsmonitor 없이, push를 막은 채(`gitx.SafeArgs`), 키·토큰 변수를 비운 채(`gitx.SecretVars`) 돈다(UF-16). 검증 명령과 리뷰어 세션도 worker와 같은 환경 overlay로 돈다(UF-36). 세션마다 감시 대상 git 설정의 기준을 기록하고, turn·리뷰 뒤에 더해진 줄이 있으면 보류한다(UF-15, UF-36).

---

## 기반

### UF-01 JCS 정규화와 digest
- 위치: `digest.Canonicalize(v any) ([]byte, error)`, `digest.Of(v any) (Digest, error)`, `digest.OfBytes([]byte) Digest`
- 연결: IF-03, IF-04, IF-13 · REQ-006, REQ-029, REQ-038
- 입력: JSON으로 직렬화할 수 있는 Go 값 또는 JSON 바이트열(`json.RawMessage`)
- 출력: RFC 8785 정규 바이트열, `sha256:<64 hex>`
- 규칙:
  1. 값을 `encoding/json`으로 직렬화한 뒤 `UseNumber`로 다시 읽어 일반 트리로 만든다.
  2. 객체 키는 UTF-16 code unit 순서로 정렬하고 공백을 넣지 않는다.
  3. 문자열은 `"`, `\`, U+0000~U+001F만 escape한다(`\b \t \n \f \r`, 나머지는 `\u00xx` 소문자). 그 밖의 문자는 UTF-8 그대로 쓴다. 잘못된 UTF-8은 오류다.
  4. 숫자는 IEEE 754 double로 해석해 ECMAScript `Number.prototype.toString` 규칙으로 쓴다(`-0`→`0`, 1e21 이상은 지수 표기).
- 오류: `ErrInvalidUTF8`, `ErrNonFinite`
- 결정성: 같은 의미의 입력(키 순서·공백·숫자 표기 차이)은 같은 바이트열
- 시험: `TestCanonicalizeRFC8785Examples`, `TestNumberFormatting`, `TestKeyOrderUTF16`, `TestOfStableAcrossKeyOrder`, `TestCanonicalizeErrors`

### UF-02 경로 glob
- 위치: `pathglob.Validate(p string) error`, `pathglob.Match(p, path string, fold bool) bool`, `pathglob.Overlap(a, b string, fold bool) bool`
- 연결: IF-03, IF-06 · REQ-004, REQ-018
- 규칙:
  1. 패턴은 `/`로 나눈 세그먼트다. `**` 세그먼트는 0개 이상의 세그먼트, `*`는 세그먼트 안의 임의 문자열, `?`는 한 글자다.
  2. 유효하지 않은 패턴: 빈 문자열, `/`로 시작, `\` 포함, `:` 포함(드라이브), 빈 세그먼트, `.`·`..` 세그먼트, 세그먼트 일부로 쓴 `**`.
  3. `Overlap`은 두 패턴이 함께 매칭하는 경로가 하나라도 있는지를 세그먼트 단위 동적 계획법으로 정확히 계산한다. 세그먼트끼리의 중첩은 `*`·`?`를 가진 두 문자열 패턴의 교집합이 비어 있지 않은지로 계산한다.
  4. `fold`면 소문자로 바꿔 비교한다.
- 오류: `ErrInvalidPattern`
- 시험: `TestValidate`, `TestMatch`, `TestOverlap`, `TestOverlapAgreesWithMatch`(무작위 패턴 쌍으로 `Overlap`과 `Match` 대조)

## 계획

### UF-03 계획 해석
- 위치: `plan.Parse(data []byte) (*Plan, error)`
- 연결: IF-03 · REQ-001
- 규칙: `DisallowUnknownFields`로 해석한다. JSON 값 하나 뒤에 다른 토큰이 있으면 오류다. `schema_version`은 `managed-run/v2-proposal`이어야 한다.
- 오류: `*plan.ParseError{Code: "E-SCHEMA", Field, Msg}`(`errors.Is(err, plan.ErrSchema)`)
- 시험: `TestParseExample`(초안 §15.3 예시 파일), `TestParseRejectsUnknownField`, `TestParseRejectsTrailingData`, `TestParseRejectsVersion`

### UF-04 계획 구조 검사
- 위치: `plan.Lint(p *Plan, req Requirements, opt LintOptions) Report`(구조 규칙)
- 연결: IF-03 · REQ-002
- 규칙(코드는 초안 §15.3):
  1. E-SCHEMA: `project_id`, `request.package_id`, `request.revision>0`, `policy.owner_policy_version`, `base.target_ref`, `base.expected_target_sha`, 태스크 1개 이상, 태스크 `id`·`goal` 누락. `risk`가 low/medium/high가 아님. `validation.flaky_required_check`가 `blocked`·빈 값이 아님. `integration.queue`가 `serial`이 아님(P0). `apply.mode`가 auto/A1/A2/A3·빈 값이 아님. `final_workspace_class`가 clean/pooled·빈 값이 아님.
  2. E-ID-DUP: 태스크·산출물·완료 조건 ID 중복. 태스크·산출물 ID는 ref 이름과 경로에 들어가므로 `plan.ValidID`(1~64자, ASCII 영숫자와 `._-`, `..` 없음, `.`·`.lock`으로 끝나지 않음)를 지켜야 하고, 어기면 E-SCHEMA다(0.3.0).
  3. E-DEP-MISSING: 없는 태스크·산출물 참조, 산출물의 producer가 없는 태스크.
  4. E-DEP-KIND: 종류가 contract/code/order가 아님, contract에 artifact 없음, artifact의 producer ≠ 간선 상류, contract가 아닌 간선에 artifact, producer의 `produces`에 그 산출물이 없음.
  5. E-DEP-CYCLE: DFS로 찾은 순환(자기 의존 포함). 메시지에 순환 경로.
  6. E-CRITERIA-MISSING, E-VERIFY-MISSING(verify 종류 없음·잘못됨, auto인데 check 없음), E-VALIDATION-MISSING.
  7. E-PATH: write_scope, 자원 경로, 산출물 경로, 보호 경로 허용 목록의 패턴 검사(UF-02).
  8. E-LIMIT: 전체·태스크 상한이 음수(0이나 생략은 §11.3 기본값), 태스크 수 > max_tasks(기본 12), 계정별 동시성 0 이하.
- 결정성: 오류·경고는 (코드, 위치, 메시지) 순으로 정렬한다.
- 시험: `TestLintCycle`, `TestLintDependencyKinds`, `TestLintPaths`, `TestLintCriteria`, `TestLintLimits`, `TestLintExampleClean`, `TestLintBaseClean`, `TestValidID`, `TestLintRejectsUnsafeIDs`

### UF-05 요구 커버리지
- 위치: `plan.Lint`(커버리지 규칙)
- 연결: IF-01, IF-03 · REQ-003
- 규칙: `req.IDs`가 비어 있지 않으면 E-REQ-UNKNOWN, E-REQ-UNCOVERED를 낸다. `Report.Coverage`는 요구 ID → 태스크 ID 목록(정렬). 요구 집합이 같고 범위가 겹치는 태스크 쌍은 W-REDUNDANT.
- 시험: `TestLintCoverage`, `TestLintRedundant`

### UF-06 범위·자원 검사
- 위치: `plan.Lint`(범위 규칙), `plan.Graph`(도달 관계)
- 연결: IF-03 · REQ-004
- 규칙:
  1. 병렬 가능 = 의존 그래프에서 어느 쪽도 다른 쪽에 도달하지 않음.
  2. 병렬 가능한 쌍의 패턴이 하나라도 겹치면 W-SCOPE-OVERLAP(`Report.Overlaps`에 쌍과 패턴).
  3. 자원 R의 경로와 겹치는 범위를 가진 병렬 가능한 두 태스크가 둘 다 R을 선언하지 않았으면 E-RESOURCE-UNDECLARED.
  4. 선언한 자원이 `resources`에 없으면 E-RESOURCE-UNKNOWN. `**`(또는 `**/*`) 범위는 W-SCOPE-BROAD.
  5. 엔진의 저장소 점검(0.3.3, `engine.checkRepo`, 계획 검사마다): 기준 commit에 submodule(UF-16)이 있으면 W-SUBMODULE(관리 작업 트리는 그 폴더를 비워 두고 그 안의 변경을 옮기지 않는다). 쓰기 범위가 submodule 경로이거나 그 아래 경로로 시작하면 E-SUBMODULE. 기준 commit이 LFS를 쓰는데(UF-16) git-lfs, 저장소의 lfs filter, 이 PC의 객체 가운데 하나라도 없으면 E-LFS(무엇이 왜 없는지). 계획 에이전트의 초안은 LFS 문제면 에이전트를 돌리지 않고 이유를 돌려준다.
- 시험: `TestLintScopeOverlap`, `TestLintResourceUndeclared`, `TestLintResourceDeclaredBoth`, `TestLintIgnoreCase`, `TestGraphCriticalPath`, `TestSubmoduleRepository`, `TestPlanSaysWhyLFSCannotComeIn`, `TestDraftSaysWhyLFSCannotComeIn`

### UF-07 정책 검사와 권고
- 위치: `plan.Lint`(정책 규칙)
- 연결: IF-03 · REQ-005
- 규칙: E-PAID-API, E-PUBLISH, E-PROVIDER(허용 목록 비어 있음, 태스크 binding ⊄ 허용 목록, 계정별 동시성 키 ⊄ 허용 목록), E-REVIEW-POLICY. W-TESTFIRST, W-MANUAL. `CritiqueRequired` = 태스크 ≥ 3 또는 위험 high 존재. `RiskSummary`는 위험 등급별 태스크, manual 완료 조건, test_first 태스크.
- 시험: `TestLintPolicy`, `TestLintAdvisories`

### UF-08 계획 digest
- 위치: `plan.Digest(p *Plan) (digest.Digest, error)`
- 연결: IF-04 · REQ-006
- 규칙: 해석한 구조체를 다시 직렬화해(`omitempty`) UF-01로 digest를 만든다. 빈 배열과 생략은 같은 의미다.
- 시험: `TestDigestIgnoresFormatting`, `TestDigestChangesWithMeaning`

## 사실과 도출

### UF-09 사실 저장소
- 위치: `fact.Store` 인터페이스(`Append`, `List`), `fact.MemStore`
- 연결: IF-04, IF-18 · REQ-008, REQ-047
- 입력: `Fact{RunID, Type, Module, TaskID, AttemptID, Principal, Cause, Payload}`
- 규칙:
  1. `Type`마다 기록 모듈이 하나다(`fact.Owner(Type) (Module, bool)`, `fact.New(runID, type, payload)`가 소유 모듈을 채운다). 다른 모듈이면 `ErrNotOwner`.
  2. 알 수 없는 Type은 `ErrUnknownType`. RunID가 비면 `ErrInvalidFact`.
  3. seq는 저장소 전체에서 1부터 단조 증가한다. 시각은 주입 clock의 UTC.
  4. `List(runID, after)`는 seq > after인 사실을 seq 순으로 준다. runID가 비면 모든 Run.
  5. 소유자 명령이 남기는 사실은 `Command`에 명령 ID를 담는다. 같은 명령을 다시 실행할 때 이미 기록된 사실을 알아보는 데 쓴다(UF-35, 0.3.0).
  6. 저장 구현의 계약은 `storetest.Facts`가 정한다: 위 규칙, payload를 바이트 그대로 보존(빈 payload는 `{}`), 시각은 나노초까지 UTC, 거부된 Append는 아무것도 남기지 않음, 동시 Append의 seq는 서로 다름. 메모리 저장소와 AO SQLite 저장소(SEAM-08, `managedrun_facts`, 수정·삭제를 거부하는 트리거)가 같은 계약을 통과한다(0.3.1).
- 시험: `TestAppendOwnership`, `TestAppendSeqMonotonic`, `TestListAfter`, `TestMemStoresMeetContract`

| 사실 | 기록 모듈 |
|---|---|
| RunCreated, CancelRequested | gateway |
| RequestRevised | intake |
| PlanProposed | plancheck |
| PlanApproved, BudgetGranted, HoldResolved, ApplyApproved, ScopeExtensionApproved | approval |
| DispatchReserved, AdoptionDecided, RouteDecided, TaskReopened, StaleMarked, HoldRaised, RepairDeferred, FinalPackageBuilt | run |
| AttemptStarted, CompletionReported, RepairSent | session |
| ReservationReleased, EffectResolved | recovery |
| CandidateFrozen | candidate |
| BaselineCompleted, ValidationCompleted, IntegrationValidated | validator |
| ReviewCompleted | review |
| IntegrationItemApplied, ManifestRebuilt | integration |
| ApplyCompleted, ApplyFailed | apply |
| ProviderLimited | limits |

### UF-10 태스크 상태 도출
- 위치: `fact.Derive(facts []Fact, p *plan.Plan) Projection`
- 연결: IF-18, IF-12 · REQ-008, REQ-010
- 규칙(사실을 seq 순으로 재생):
  1. 승인 전 모든 태스크는 `pending`. 최신 계획 digest의 `PlanApproved` 뒤에는 '대기'로 둔다.
  2. 세대 차단: attempt에 묶인 사실(`ReservationReleased`, `AttemptStarted`, `RepairSent`, `RepairDeferred`, `CompletionReported`, `CandidateFrozen`, `ValidationCompleted`, `ReviewCompleted`, `AdoptionDecided`)은 `AttemptID`가 태스크의 현재 attempt와 같을 때만 반영한다. 검증·리뷰는 snapshot commit도 같아야 한다.
  3. `DispatchReserved` → `reserved`(새 attempt), `ReservationReleased` → 대기, `AttemptStarted` → `implementing`(turn 열림).
  4. `CompletionReported{status: done, signal 없음}` → `implementing`(고정 대기), 그 밖 → `routing`.
  5. `CandidateFrozen{outcome: pass}` → `validating`(초안 상태도의 Frozen→Validating을 한 사실로 접는다), 그 밖 → `routing`.
  6. `ValidationCompleted{outcome: pass}` → `reviewing`, 그 밖 → `routing`.
  7. `ReviewCompleted{valid, blocking:false}` → `reviewing`(채택 대기, ReviewOK), 그 밖 → `routing`.
  8. `AdoptionDecided{adopt}` → `adopted`(채택 순서 = 사실 seq), 거부 → `routing`.
  9. `RouteDecided{action}`: repair·request_report·rotate·handoff → `implementing`(수리 대기), retry_validation → `validating`, re_review → `reviewing`, clarify → `waiting_input`, reopen → 대기(attempt 해제), resolve_conflict → 대기(attempt 해제, 채택은 남김: 다음 attempt가 그것을 tip 위에서 푼다, CL-104), reopen_producer → `held`(`waiting_producer:<생산자>`), 그 밖(hold·wait_quota·request_scope_extension) → `held`.
  10. `HoldRaised`(태스크) → `held`. `HoldResolved`: retry → attempt와 작업 공간이 있으면 같은 attempt로 `implementing`(수리 대기. 보류 이유가 `push guard`로 시작하면 수리 대신 세션 회전: 지금 설정으로 만든 새 환경과 새 기준이 필요하다, 0.3.0), 없으면 대기 / restart → 대기(attempt 해제) / abandon → 지금 매니페스트에 통합돼 있으면 `integrated`(재작업만 버린다), 아니면 `cancelled` + `Abandoned`. 태스크 없는 `HoldRaised`·`HoldResolved`는 Run 보류를 걸고 푼다. Run 보류의 retry는, 현재 매니페스트 버전의 통합 검증이 통과하지 못했고 어느 태스크에도 귀속되지 않았으면 그 버전을 다시 검증하게 한다(`ValidatedVersion`을 하나 내림, 0.3.0).
  11. `IntegrationItemApplied` → `integrated`. `ManifestRebuilt`: 매니페스트를 그 사실의 버전으로 바꾼다(재구성, 통합 실패 뒤 되돌림). Removed 태스크 → 대기, Replaced 태스크 → `integrated`. `TaskReopened` → 대기(bucket이 reopen이면 재오픈 수 +1, 포기 표시 해제), `StaleMarked` → `stale`.
  12. `ScopeExtensionApproved` → 태스크의 `ApprovedScope`에 경로를 더한다(attempt와 무관, 새 attempt에도 유지). `CancelRequested` → 통합되지 않은 태스크는 `cancelled`. `EffectResolved{unknown}`은 Run의 미결 효과 목록에 넣고, 같은 효과의 다른 판정이 오면 뺀다.
  13. 재생이 끝난 뒤, 포기한 태스크에 의존하는 '대기' 태스크도 포기(`cancelled` + `Abandoned`, 이유 `dependency abandoned: <태스크>`)로 바꾼다(연쇄). 남은 '대기' 태스크를 Ready 또는 Blocked로 나눈다. Blocked 이유: `baseline`(기준선 미완료), `run_held`, `dependency:<태스크>`(REQ-010: 상류가 지금 `integrated`이고 매니페스트 항목에 있어야 한다 — 재오픈해 재작업 중이면 아니다. code는 그 버전이 통합 검증을 통과해야 하고, contract·order는 통합으로 충분), `resource:<자원>(<태스크>)`(예약~채택 상태의 다른 태스크가 쥠), `quota:<binding>`(계정 회로 limited).
- 결정성: 사실과 계획이 같으면 투영 JSON이 같다.
- 시험: `TestDeriveHappyPath`, `TestDeriveRoutingBetweenFacts`, `TestDeriveDependencyKinds`, `TestDeriveExclusiveResource`, `TestDeriveDeterministic`, `TestDeriveCancel`, `TestDeriveFencing`, `TestDeriveRebuildRemovesItem`, `TestDeriveRequestRevisionStale`, engine `TestE2EAbandonFinishesRun`

### UF-11 Run 단계와 허용 동작
- 위치: `fact.Derive`(Run 부분)
- 연결: IF-18 · REQ-009, REQ-045
- 규칙:
  - 단계(위에서부터 먼저 맞는 것): Run 없음 → `draft`, 적용 완료 → `applied`, 취소 → `cancelled`, 미결 효과 → `recovering`, Run 보류 → `held`, 미승인 → `awaiting_plan_approval`(검사 통과, 계획의 요청 revision = 현재 revision) 또는 `draft`, 적용 승인 + 현재 최종 패키지 → `applying`, 현재 최종 패키지 + 모든 태스크가 통합 또는 포기이고 통합된 태스크가 하나 이상 → `awaiting_apply_approval`, 활성 태스크(ready·reserved·implementing·validating·reviewing·routing) 있음 → `running`, 채택 대기·미검증 매니페스트 버전 → `integrating`, 모든 태스크가 포기 → `waiting`(`all tasks abandoned`), 그 밖 → `waiting`(첫 대기 태스크와 이유).
  - '현재 최종 패키지' = 최종 패키지의 tip이 현재 매니페스트 tip과 같음. 매니페스트가 바뀌면 이전 패키지로는 승인할 수 없다.
  - Run 허용 동작: `awaiting_plan_approval` → approve_plan·cancel_run, `awaiting_apply_approval` → approve_apply·cancel_run, `held` → resolve_hold(retry만)·cancel_run, `recovering` → resolve_effect·cancel_run, `applied`·`cancelled` → 없음, 그 밖 → cancel_run. 막힌 동작은 `blocked_reasons`에 이유(계획 없음, 검사 오류, 요청 revision 불일치, 최종 패키지 미준비, 보류 이유, 미결 효과).
  - 태스크 허용 동작: held → resolve_hold·grant_budget, waiting_input → answer_clarification, adopted·integrated → reopen_task, 포기(`cancelled` + `Abandoned`) → reopen_task. Run이 적용 중·적용됨·취소면 reopen_task를 빼고, 명령도 거부한다(0.3.0).
  - 계정 회로: `ProviderLimited{account, state, reset_at}`의 최신 값. 현재 attempt의 `CompletionReported{signal: quota, reset_at}`도 그 태스크 binding의 회로를 연다(0.3.0: 신호와 회로를 한 사실로). limited이고 재개 시각이 있으면 `BreakerResetAt`에 둔다.
- 시험: `TestDerivePhases`, `TestDeriveAllowedActions`, `TestDeriveBreaker`

### UF-12 선택과 기준 SHA
- 위치: `sched.Select(p *plan.Plan, proj fact.Projection, led budget.Ledger, pick Pick) Result` (`Result{Selected []Selection{TaskID, BaseSHA, Binding, Reason}, Skipped []Skip}`)
- 연결: IF-05, IF-12, IF-15 · REQ-010, REQ-011, REQ-035
- 규칙:
  1. 용량 = max_parallel_workers − 활성(reserved·implementing·validating·reviewing·routing) 수.
  2. 계정: 태스크 binding(역할의 첫 binding, 없으면 계획의 첫 binding)의 활성 수가 계정 상한 이상이거나 회로가 limited면 건너뛴다.
  3. 정렬: 남은 임계 경로 길이(하류 최장 경로 노드 수) 내림차순 → 위험 high 우선 → 계획 순서.
  4. 같은 라운드에서 배타 자원이 겹치는 두 번째 태스크는 고르지 않는다.
  5. Run의 agent 시간 잔여가 없으면 고르지 않는다.
  6. 기준 SHA = 투영의 현재 매니페스트 tip(없으면 계획의 expected_target_sha).
  7. `pick`이 있으면(`quota_pace`, CL-168) 2 대신 나머지 한도를 모두 지난 태스크마다 `pick`이 binding을 주거나 기다릴 이유를 준다. 없으면 전과 같다.
- 결정성: 같은 입력 → 같은 선택과 이유 문자열
- 시험: `TestSelectPriority`, `TestSelectCapacity`, `TestSelectAccountLimit`, `TestSelectResourceConflict`, `TestSelectBaseIsTip`, `TestSelectPick`

### UF-13 예산 계산
- 위치: `budget.Compute(facts []fact.Fact, p *plan.Plan) Ledger`, `Ledger.Remaining(task, bucket)`, `Ledger.RunRemaining(bucket)`
- 연결: IF-10 · REQ-031, REQ-032
- 규칙:
  - 버킷: repair, review, reopen, infra_retry, integration, planning, rotation, handoff, analysis, agent_minutes, validation_minutes.
  - 소비: `RouteDecided.bucket`, `TaskReopened.bucket`(비어 있지 않을 때) 1건당 1, `PlanProposed` 1건당 planning 1(Run, 첫 제안 포함), `CompletionReported.duration_ms` 합 → agent 분, `ValidationCompleted`·`IntegrationValidated`·`BaselineCompleted`의 duration 합 → validation 분(Run). review 버킷은 이의에 따른 재리뷰(`RouteDecided{re_review}`)만 센다. 후보마다 따라오는 일반 리뷰는 repair 라운드가 묶는다(0.3.0, 이전에는 `ReviewCompleted`마다 셌다).
  - 상한: 태스크(repair=limits.repair_rounds 또는 2, reopen=limits.reopen 또는 1, review 3, infra_retry 2, rotation 2, handoff 1, analysis 1, agent_minutes=limits.agent_minutes 또는 60), Run(agent_minutes, validation_minutes, integration=max_integration_rounds, planning=max_planning_rounds).
  - `BudgetGranted{task?, bucket, delta}`는 상한에 더한다.
  - 집행(engine, 0.3.0): validation_minutes는 검증(기준선 제외)을 시작하기 전에 Run 잔여가 0이면 Run을 `budget_exhausted:validation_minutes`로 보류한다. agent_minutes는 예약(UF-12)과 수리 전송 전에 본다(태스크 잔여 0 → 태스크 보류 `budget_exhausted:agent_minutes`). 도는 turn도 태스크 잔여로 묶는다(CL-166, `engine/turnlimit.go`): 다 쓰면 turn을 멈추고, 1분 안에 끝나지 않으면 agent를 멈추고, `CompletionReported{stopped}`를 남긴다. 한 번 볼 때 더하는 시간은 1분까지, 소유자의 답을 기다리는 동안은 더하지 않는다. planning은 `ProposePlan`, 나머지는 경로 결정(UF-25)이 본다. 이 보류만 `GrantBudget`이 푼다.
- 시험: `TestComputeFromFacts`, `TestComputeSurvivesRestart`, `TestGrantRaisesCap`, `TestDefaults`, `TestPlanningRounds`

## 부작용과 환경

### UF-14 EffectRecord와 재조정기
- 위치: `effect.Store`(`Begin`, `Complete`, `Pending`, `Get`, `List`), `effect.MemStore`, `effect.Reconciler`(`Reconcile`, `Run`), `effect.RefProber`, `effect.WorkspaceProber`, `effect.LatestDone`
- 연결: IF-16 · REQ-013
- 규칙:
  1. `Begin`은 의도를 기록한다. 같은 IdemKey가 not_done이면 의도로 되돌려 다시 시도하게 하고(가장 최근 시도로 순서를 옮긴다), 그 밖의 상태면 기존 기록과 `ErrExists`를 돌려준다.
  2. `Reconciler.Run(rec, fn)`: 같은 키가 done이면 fn을 부르지 않고 done 기록을 돌려준다. fn이 오류로 끝나면 즉시 probe해 done/not_done/unknown을 정한다(오류를 냈어도 probe가 done이면 done). 단 fn이 `effect.ErrNotDone`을 감싼 오류(아무것도 바꾸기 전에 거부된 전제)를 내면 probe 없이 not_done이다. 적용의 사전 점검·대상 이동·모드 거부가 여기에 해당해, 같은 승인으로 다시 시도할 수 있다.
  3. `Reconcile`은 의도만 남은 효과를 종류별 probe로 판정한다. ref 갱신: 현재 값 = New → done, ref 없음이고 Old 없음 또는 현재 값 = Old → not_done, 그 밖 → unknown. 작업 공간 생성: 디렉터리 없음 → not_done, HEAD = New인 work tree → done, 그 밖 → unknown. probe가 없거나 오류면 unknown.
  4. unknown은 재실행하지 않는다. engine이 `EffectResolved{status: unknown}`을 기록하고 Run이 `recovering`이 된다. 소유자가 `ResolveEffect`(done | not_done)로 판정한다. engine은 판정 사실을 먼저 기록하고 효과 저장소를 나중에 바꾼다. 둘 사이에 실패해도 효과가 unknown으로 남아 같은 명령으로 다시 판정할 수 있다(0.3.0).
  5. ref 무결성 검사(UF-31)는 `List`와 `LatestDone`으로 '끝났지만 사실이 아직 없는' ref 효과를 허용한다(대상 ref의 가장 최근 done 효과의 New와 실제 값이 같을 때만).
  6. 효과가 이미 done이면 사실은 그 효과가 만든 값을 쓴다: 후보 고정은 snapshot ref가 가리키는 commit을 다시 쓰고(tree가 같을 때, 다르면 F-INTEGRITY 보류), worker 시작은 그 효과의 `Meta`에 남긴 설정 기준(push guard)을 `AttemptStarted`에 기록한다. 시작 효과가 이미 done이면(시작한 뒤 사실 전에 멈춤) 새 시작 전 확인을 하지 않고 그 기준으로 바로 기록한다: 확인이 실패해 두 번째 worker를 띄우면 첫 worker가 버려진다. 그 사이의 설정 변경은 turn 뒤 비교가 찾는다(0.3.0).
- 저장 구현의 계약은 `storetest.Effects`: 키나 종류가 없으면 거부, 새 기록은 intent(ID가 없으면 생성하되 명시 ID가 이미 쓴 번호는 건너뜀, 다른 키가 가진 명시 ID는 거부하고 덮어쓰지 않음), 있는 키는 intent·done·unknown이면 `ErrExists`와 기존 기록, not_done이면 새 기대로 재설정되고(종류·Run·키는 유지) `List`의 맨 뒤로, 같은 키의 동시 Begin은 하나만 만든다, `Pending`은 ID 순(생성 순서와 다름), 모든 결과의 시각은 UTC. 메모리 저장소와 AO SQLite 저장소(`managedrun_effects`)가 같은 계약을 통과한다(0.3.1).
- 시험: `TestMemStoresMeetContract`, `TestBeginIdempotent`, `TestReconcileRefNotDone`, `TestReconcileRefDone`, `TestReconcileRefUnknown`, `TestRunProbesOnFailure`, `TestWorkspaceProber`, `TestListOrderAndLatestDone`, engine `TestE2ECrashDuringIntegrationReconciles`, `TestE2ECrashAfterWorkspaceCreate`, `TestE2ECrashDuringApplyReconciles`, `TestE2EStaleApplyIsRetryable`, `TestE2ECrashAfterSnapshotRef`, `TestE2ECrashAfterRollbackRefMove`, `TestE2ECrashBeforeAttribution`, `TestE2EResolveEffectRetry`, `TestE2ERestartAfterStartKeepsWorker`, `TestE2EWorkspacePathFromCreate`(경로 없는 작업 공간 효과), `TestE2ERequestWorkerStartAndWait`(전달로 판단하는 시작 효과)

### UF-15 worker 환경과 push 차단
- 위치: `envguard.WorkerEnv(base []string, opt Options) []string`, `envguard.Verify(env []string) []Violation`, `envguard.RunPreflight(ctx, r gitx.Runner, dir string) (Preflight, error)`, `Preflight.Options()`·`Lines()`·`Digest()`, `envguard.Entry`, `envguard.WatchedKeys`, `envguard.EnvPrefix`, `envguard.Redact`, `envguard.CheckPushBlocked(ctx, r gitx.Runner, dir string, env []string) ([]string, error)`
- 연결: IF-02, IF-05 · REQ-016
- 규칙:
  1. 비울 변수(대소문자 무시): `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY`, `CODEX_API_KEY`, `GH_TOKEN`, `GITHUB_TOKEN` + 옵션. 값을 빈 문자열로 덮는다(AO overlay와 같은 방식). 저장소를 가리키는 변수(`GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE` 등, `gitx.WithoutRepoVars`)는 뺀다: worker는 자기 작업 트리에서 돈다.
  2. 넣을 변수: `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=Never`, `GIT_CONFIG_PARAMETERS=`(빈 값: 부모 git의 `-c` 설정은 아래 항목보다 뒤에 읽혀 helper를 되살릴 수 있다).
  3. `GIT_CONFIG_COUNT`가 이미 있으면 기존 항목 뒤에 이어 붙인다: `gc.auto=0`, `credential.helper=`(빈 값: 시스템·사용자·저장소 설정의 helper 목록을 비운다. 초안 §8.4. HTTPS push·fetch에 저장된 자격 정보가 쓰이지 않는다), Windows면 `core.longpaths=true`, `url.ao-push-blocked::.pushInsteadOf`(빈 접두어, `https://`, `http://`, `ssh://`, `git://`, `git@`, `file://`, `/`), 원격 url마다 그 URL 전체를 접두어로 한 `pushInsteadOf`(0.3.0), 명시 pushurl마다 `url.ao-push-blocked::.insteadOf <pushurl>`(이 규칙은 접두어로 맞으므로 그 pushurl로 시작하는 URL의 fetch도 막는다). git은 가장 긴 접두어 규칙을 쓰므로, 사용자가 둔 더 짧은 `pushInsteadOf`(예: https로 받고 SSH로 push)가 차단을 이기지 못한다(A-08). URL에 사용자 정보가 있으면 환경에는 비밀번호 앞까지만 넣는다(`EnvPrefix`: `https://user:`. 그래도 그 URL과 맞고, 비밀번호 없이 쓴 사용자 규칙보다 길다). 사용자 정보에 비밀번호 부분이 없으면(사용자 이름이 토큰일 수 있다) 정확한 규칙을 두지 않는다: 원격 url은 일반 규칙이 막고, pushurl은 시작 전 확인이 막히지 않음을 찾아 보류한다. 그래서 환경 변수를 출력하는 검사가 있어도 토큰이 로그·사실에 남지 않는다.
  4. `Verify`: 비울 변수가 값을 가짐, `GIT_TERMINAL_PROMPT≠0`, `GIT_CONFIG_PARAMETERS`가 값을 가짐, 빈 접두어 pushInsteadOf 없음, `gc.auto≠0`, helper 초기화 없음(또는 초기화 뒤 다시 더한 helper)을 위반으로 낸다. engine은 세션·검증 환경마다 부르고 위반이면 보류한다.
  5. `RunPreflight`: dir에서 git이 보는 감시 대상 설정(`WatchedKeys`)을 출처와 함께 읽는다(`config --show-scope -z --get-regexp`, include·worktree 설정 포함, 읽는 프로세스의 `-c`·환경 설정인 command scope는 뺀다): push가 가는 곳(`remote.*.url|pushurl`, `url.*.(push)insteadof`)과 git이 스스로 실행하는 프로그램(`filter.*.clean|smudge|process`, `merge.*.driver`, `diff.*.command|textconv`, `diff.external`, `core.attributesfile|hookspath|fsmonitor|sshcommand|gitproxy|askpass`, credential helper, gpg 프로그램, `include.path`, `includeif.*.path`). 여기에 git 디렉터리의 `info/attributes`, 기본 hook 디렉터리의 hook(git이 넣어 두는 `.sample` 제외 — 관리 실행의 git은 hook을 실행하지 않지만 사용자가 나중에 실행하는 git은 실행한다), 옛 원격 파일(`remotes/`, `branches/` — `git remote`가 나열하지 않지만 push에 쓰인다)의 digest를 더한다(`Files`, 일반 파일이 아니면 그 종류를 적는다, 1 MiB까지). 여기서 원격 url(`RemoteURLs`)·명시 pushurl(`PushURLs`) 목록, 옛 원격 이름(`Legacy`), 재작성 규칙을 만든다. 경고는 `pushInsteadOf` 규칙에만 낸다(명령줄에 직접 쓴 URL로 push하면 차단을 이길 수 있다). `insteadOf`는 `pushInsteadOf`가 걸린 push에 쓰이지 않는다. 값에 토큰이 있을 수 있으므로 원래 값은 환경을 만드는 데만 쓰고, 기록·표시에는 `Lines()`를 `Redact`(URL의 사용자 정보를 `***`로)로 가린 것과 digest만 쓴다.
  6. `CheckPushBlocked`: 그 환경으로 원격마다 `remote get-url --push --all -- <이름>`(pushurl·insteadOf·pushInsteadOf를 모두 적용한 결과)을 묻고 `ao-push-blocked::`로 바뀌지 않은 URL을 `"<원격> <URL>"`(가린 값)로 낸다. 원격은 `git remote`가 출력한 이름 그대로(공백이 있거나 `-`로 시작해도) 쓰고, 옛 원격 파일의 이름을 더한다. 세션의 작업 트리에서 돌려 worktree별 설정도 본다. engine은 새 세션(worker 시작, 회전·인계, 리뷰) 전에 부르고(이기는 규칙이 있으면 보류), turn·리뷰 뒤의 비교(UF-36 규칙 5)에서도 쓴다.
  7. 막지 못하는 것(감지만 하거나 못 함): worker가 같은 turn 안에서 pushurl·규칙·옛 원격 파일을 넣고 바로 push한 경우(turn 뒤에 감지. HTTPS는 helper 초기화로 자격 정보가 없어 대개 실패), 명령줄 URL과 사용자 `pushInsteadOf`, worker 명령 안의 `git -c`·환경 변수 재설정(helper도 되살릴 수 있다), URL 재작성을 쓰지 않는 `send-pack`, SSH 키(ssh-agent), git helper 밖의 토큰 저장소(`gh`의 keyring 토큰으로 하는 API 게시). 변수를 비워도 이것들은 남는다. 게시 CLI는 CLI 권한 규칙으로 막는다(초안 §8.4, AO 몫). 같은 OS 사용자 권한의 의도적 우회(예: PATH에 `git-remote-ao-push-blocked` 실행 파일을 두어 차단 URL을 가로채기)도 막지 못한다(초안 §8.4 host_trusted).
- 시험: `TestWorkerEnvBlanksSecrets`, `TestWorkerEnvAppendsGitConfig`, `TestVerify`, `TestCredentialHelpersReset`, `TestPushBlockedEndToEnd`(실제 git), `TestPushBlockBeatsUserPushInsteadOf`, `TestCheckPushBlockedFindsChanges`, `TestCheckPushBlockedOddRemotes`, `TestPreflightRedactsAndDigests`, `TestPreflightWatchesPrograms`, `TestEnvPrefix`, engine `TestE2EPushGuardBypassHolds`, `TestE2EStartHoldsWhenRuleBeatsPushBlock`, `TestE2EPushGuardKeepsCredentialsOut`, `TestE2EGuardHoldsOnAddedProgramsAndRules`, `TestE2EAddedRemoteBlockedByGenericRules`, `TestE2ESessionsGetManagedEnvironment`

### UF-16 git 실행 port와 버전 확인
- 위치: `gitx.Runner`, `gitx.ExecRunner`, `gitx.CheckVersion(ctx, r, min string) (Version, error)`
- 연결: IF-02, IF-19 · REQ-033
- 규칙: `Cmd{Dir, Args, Env, Stdin, OK []int}`. 허용하지 않은 0이 아닌 종료는 `*gitx.ExitError{Code, Stderr}`. 기본 환경에 `GIT_TERMINAL_PROMPT=0`, `GCM_INTERACTIVE=Never`, `LC_ALL=C`. 버전은 `git version 2.45.1.windows.1` 형식도 읽는다. 2.40 미만은 `ErrGitTooOld`. `ExecRunner`는(0.3.0) 모든 명령 앞에 `gitx.SafeArgs`를 붙인다: `-c core.fsmonitor=false`, `-c core.hooksPath=<있을 수 없는 경로>`(POSIX는 `/dev/null`, Windows는 실행 중인 실행 파일 아래 — 상대 경로가 되는 `NUL`이 아니다), Windows는 `-c core.longpaths=true`, 그리고 일반 push 차단 규칙(`url.ao-push-blocked::.pushInsteadOf`, UF-15 규칙 3의 일반 접두어). git은 `-c` 설정을 자신이 실행하는 프로그램에 넘기므로(`GIT_CONFIG_PARAMETERS`) filter나 merge driver 안의 git push도 막힌다. 상속 환경에서 저장소 변수를 빼고(`WithoutRepoVars`), `gitx.SecretVars`를 비운다. worker가 쓴 hook·fsmonitor가 관리 실행 프로세스에서 돌지 않고, worker가 설정한 filter는 키를 보지 못한다. credential helper는 비우지 않는다(부분 클론의 누락 객체 받기에 필요할 수 있다). AO adapter의 Runner(`internal/process`)도 같은 인자와 변수를 써야 한다. 저장소 특성(0.3.3): `Submodules(rev)`는 rev의 `.gitmodules`가 이름 대는 경로 가운데 tree에서 gitlink(160000)인 것(작업 트리의 `.gitmodules`는 worker가 고칠 수 있어 쓰지 않는다). `LFSStatus(rev)`는 rev의 속성 파일에 `filter=lfs`가 있는지, `git lfs`가 도는지, 저장소에 lfs filter가 설정됐는지, rev의 LFS 객체가 `git lfs env`의 저장 폴더에 있는지(`lfs ls-files --long`의 oid로 파일만 본다. `lfs fsck`는 모든 객체를 해시하고 깨진 객체를 옮기므로 쓰지 않는다).
- 시험: `TestParseVersion`, `TestCheckVersion`, `TestExecRunnerExitError`, `TestExecRunnerDropsRepoVars`, `TestExecRunnerIgnoresWorkerHooks`, `TestSafeArgsPerPlatform`, `TestSafeArgsReachChildGit`, `TestSubmodulesNamesOnlyGitlinks`, `TestE2ELongPathRepository`, `TestE2ELFSRepository`

## 후보와 게이트

### UF-17 후보 고정
- 위치: `gitx.FreezeCandidate(ctx, r Runner, in FreezeInput) (FreezeResult, error)`
- 연결: IF-06 · REQ-017, REQ-020
- 입력: 작업 공간 경로, 기준 SHA, 게이트 평가 함수, commit 메시지, 작성자·시각, 임시 디렉터리, 읽기 상한(`ReadLimit`, 기본 8 MiB), worker의 guard 환경(`Env`)
- 규칙:
  1. 바뀐 경로 = `git diff --name-status -z --no-renames <base> --`(worker commit·staged·미커밋) ∪ `git ls-files --others --exclude-standard -z`(무시되지 않은 미추적). `git rm --cached`로 index에서만 뺀 파일(작업 트리에 있고 무시되지 않음)은 삭제가 아니라 수정으로 본다. 작업 트리는 submodule을 checkout하지 않고 git은 그 폴더 안을 보지 않으므로, 기준의 submodule(UF-16) 폴더가 비어 있지 않으면 그 submodule의 변경으로 센다(0.3.3): 디렉터리라 게이트가 `nested_repository`로 제외하고 후보에 들어가지 않는다.
  2. 경로마다 기준·새 내용을 읽는다(기준은 `cat-file --batch`. gitlink는 `<oid> submodule` 머리줄이며 읽을 내용이 없다 — 0.3.3, 전에는 이것이 고정을 멈췄다, 새 내용은 작업 공간 파일을 `ReadLimit`까지). 상한보다 큰 파일은 `Unread`(게이트가 막는다). 삭제는 작업 트리를 보지 않는다. symlink·크기·mode는 `Lstat`(POSIX는 실행 비트, Windows는 기준 mode 유지 — `indexMode`).
  3. 게이트(UF-18)가 정한 포함 경로만 임시 index(`GIT_INDEX_FILE`)에 반영한다: `read-tree <base>` → 삭제는 `update-index --force-remove -z --stdin` → 나머지는 게이트가 읽은 바로 그 바이트를 `hash-object -w --stdin --path=<경로>`로 저장하고(`git add`와 같은 변환: `core.autocrlf`, filter) `update-index -z --index-info`로 넣는다. 작업 트리를 다시 읽지 않으므로 게이트가 보지 않은 내용은 후보에 들어가지 않는다. 삭제를 먼저 해서 파일↔디렉터리 교체도 된다(0.3.0, 이전에는 `update-index --add --remove`가 파일을 다시 읽었다).
  4. 비밀이 있으면 commit을 만들지 않는다(`Outcome=blocked_secret`).
  5. `write-tree` → `commit-tree -p <base>`(작성자·시각 고정) → 후보 commit. engine은 turn을 닫은 완료 보고의 시각을 쓴다: 같은 작업 트리를 다시 고정하면(장애 뒤) 같은 commit이다. ref 갱신은 engine이 효과로 한다.
  6. worker의 HEAD·index·브랜치는 바꾸지 않는다. 명령은 `FreezeInput.Env`와 `-c core.fsmonitor=false`로 돈다.
  7. `rev-parse --is-inside-work-tree`의 출력이 `true`가 아니면 `ErrNotAWorktree`. 기준 SHA와 같은 이름의 파일이 있어도 `--`로 경로와 구분한다.
- 오류: git 실행 오류, `ErrNotAWorktree`
- 시험: `TestFreezeCommittedAndUncommitted`, `TestFreezeExcludesAndKeepsWorkerState`, `TestFreezeSecretBlocks`, `TestFreezeDeletion`, `TestFreezeRmCachedIsScanned`, `TestFreezeIgnoredRemoval`, `TestFreezeFileDirectorySwap`, `TestFreezeFileNamedLikeBase`, `TestFreezeUnreadLargeFile`, `TestFreezeAutoCRLF`, `TestIndexMode`, `TestSubmoduleRepository`(submodule 폴더에 쓴 것과 worker가 옮긴 gitlink), `TestE2ELFSRepository`(clean filter로 포인터 저장)

### UF-18 게이트 평가
- 위치: `gate.Evaluate(changes []Change, pol Policy, sc Scope) Result`, `gate.DefaultPolicy()`
- 연결: IF-06 · REQ-018~REQ-020
- 규칙(경로마다 순서대로):
  0. 미추적 중첩 저장소·submodule(디렉터리) → 제외 `nested_repository`.
  1. AO 관리 파일(`AlwaysExclude`) → 제외 `ao_managed`.
  2. symlink → 제외 `symlink`.
  3. 미추적 빌드 출력 → 제외 `build_output`. 기본 목록에 `**/bin/**`는 없다(npm·Rails는 `bin/`에 소스를 둔다. .NET·Java 배치는 소유자가 더한다, 0.3.0).
  4. 새 파일이 크기 상한 초과 → 제외 `too_large`.
  5. 비밀 파일 이름 또는 추가된 줄의 비밀 패턴 → `Secrets`. 텍스트는 UTF-8(BOM 제거) 또는 BOM이 있는 UTF-16을 풀어 읽는다(PowerShell 5.1의 기본 출력). 이진 파일은 원시 바이트에서 기준에 없던 비밀 패턴을 찾는다(0.3.0).
  6. 범위 밖 → `ScopeViolations`(후보에는 포함, 채택 불가). engine이 넘기는 범위는 계획의 write_scope ∪ 승인된 범위 확장(D11).
  7. 보호 경로 → 허용 목록에 있으면 `protected_allowed` 표시, 아니면 `protected_path`.
  8. 추가된 줄의 skip·ignore 표식 → `skip_marker`.
  9. 읽지 못한 파일(UF-17의 `Unread`) → `unscanned`(검사하지 못했으므로 막는다, 0.3.0).
  - '추가된 줄' = 새 내용의 줄 가운데 기준 내용에 없는 줄. 줄 끝의 `\r`은 떼고 비교한다: 작업 트리가 CRLF(`core.autocrlf=true`)이고 기준이 LF여도 기존 줄을 추가로 보지 않는다(0.3.0).
  - 결과: blocked_secret > fail_integrity(`protected_path`, `skip_marker`, `unscanned`) > fail_scope > pass. 이진 파일(앞 8000바이트에 NUL, UTF-16 제외)은 줄 검사를 건너뛴다.
- 시험: `TestEvaluateScope`, `TestEvaluateProtected`, `TestEvaluateSkipMarkers`, `TestEvaluateSecrets`, `TestEvaluateExclusions`, `TestOutcomePrecedence`, `TestEvaluateCRLFNotAdded`, `TestEvaluateUTF16Scanned`, `TestEvaluateBinarySecret`, `TestEvaluateUnscanned`

## 검증

### UF-19 JUnit 해석
- 위치: `testresult.ParseJUnit(r io.Reader) ([]Case, error)`
- 연결: IF-07 · REQ-022
- 규칙: `testsuites`·`testsuite` 루트와 중첩을 읽는다. ID = `classname::name`(classname이 없으면 suite 이름). failure·error → failed, skipped → skipped, 그 밖 → passed. 같은 ID가 여럿이면 failed > passed > skipped로 합친다. 메시지는 첫 줄 200자. 인코딩: UTF-8(BOM 허용), UTF-16(BOM 또는 UTF-16으로 쓴 `<?`), 선언된 ISO-8859-1·windows-1252·US-ASCII를 읽는다. BOM(또는 UTF-16 `<?`)이 있으면 그것이 인코딩을 정하고, 선언은 다시 변환하지 않는다. 그 밖의 선언은 오류다(0.3.0).
- 시험: `TestParseJUnitVariants`, `TestParseJUnitDuplicates`, `TestParseJUnitEncodings`

### UF-20 기준선 비교
- 위치: `testresult.Compare(baseline, candidate []Case) Diff`
- 연결: IF-07 · REQ-019, REQ-022
- 규칙: new = 후보 실패 ∧ (기준선 통과 ∨ 기준선 없음), preexisting = 둘 다 실패, fixed = 기준선 실패 ∧ 후보 통과, removed = 기준선에 있고 후보에 없음. 실행 수 = passed + failed. 후보 실행 수 < 기준선 실행 수면 `CountDecreased`.
- 시험: `TestCompare`, `TestCompareCountDecrease`, `TestFlaky`(`testresult.Flaky`: 첫 실행 실패 ∧ 재실행 통과)

### UF-21 검증 실행
- 위치: `validate.Runner.Run(ctx, Request) (Result, error)`
- 연결: IF-07, IF-12, IF-13 · REQ-019, REQ-021~REQ-023
- 규칙:
  1. 작업 공간: clean은 `worktree add --detach` 새 디렉터리, pooled는 같은 디렉터리를 `checkout -f --detach` + `clean -ffd`(무시 파일 유지).
  2. 검사마다 argv를 셸 없이 실행한다. 환경 = 기본(`Request.Env`, engine은 worker와 같은 overlay를 씌운 값 — UF-36) + profile + 검사 env + 검증별 `TEMP`/`TMP`/`TMPDIR`. 제한 시간을 넘으면 프로세스 그룹(Windows는 `taskkill /T /F`)을 끝내고 TIMEOUT. 시작 불가·127은 ERROR. 검사가 끝나면 POSIX는 남은 프로세스 그룹을 끝낸다(백그라운드로 띄운 서버 등). Windows는 PID 재사용 위험 때문에 끝난 뒤에는 하지 않는다(Job Object는 후속). 종료 코드 0인데 백그라운드 자식이 출력을 쥐고 있어 기다림이 끊기면(`ErrWaitDelay`) PASS + 메모(0.3.0).
  3. 로그는 `<root>/logs/<validation>/<check>.log`. JUnit 경로(glob)를 읽는다. 보고서는 일반 파일만 읽는다(FIFO·장치로 가는 링크는 막히거나 끝없이 읽힐 수 있다): `Lstat`으로 확인하고, 막히지 않게 열고(POSIX `O_NONBLOCK`), 64 MiB까지만 읽는다. 그 밖의 파일, 상한을 넘는 보고서, 해석하지 못한 보고서는 건너뛰고 경고로 남긴다(0.3.0).
  4. 실패(FAIL) 검사는 같은 작업 공간에서 재실행(초깃값 1회). 결과가 바뀌면 flaky. 시험 단위 결과가 있으면 매 재실행을 첫 실행과 비교해, 첫 실행에서 실패하고 어느 재실행에서 통과한 시험이 flaky 시험이다(0.3.0, 이전에는 마지막 두 실행만 비교했다).
  5. 판정(우선순위 순): 필수 검사 TIMEOUT/ERROR → blocked(infra). 실행 수 감소 → fail(integrity). new 실패 → fail(regression)(기준선이 있으면 시험 단위 비교, 없으면 실패 시험 전부가 new). 필수 검사 flaky(격리 목록 밖) → blocked(flaky). 실패를 설명하는 실패 시험이 없는 필수 검사의 실패 종료(커버리지 문턱, 시험 뒤 lint, 보고서를 쓴 뒤 충돌 등)는, 기준선의 그 검사도 같은 식으로 실패하면 blocked(baseline), 아니면 fail(required_failed)(0.3.0, 이전에는 JUnit이 모두 통과면 종료 코드를 무시했다). preexisting만이면 pass. 필수가 아닌 검사의 실패는 경고.
  - 호출자가 ctx를 취소하면 결과 대신 오류를 낸다(0.3.0).
  6. 결과에 profile digest, 환경 fingerprint, 재사용 키(tree·profile·환경·등급의 digest), 소요 시간을 담는다. clean 작업 공간은 끝나면 지운다.
- 오류: 작업 공간 생성 실패(`ErrWorkspace`). 검사 실패는 오류가 아니라 결과다.
- 시험: `TestRunPassFail`, `TestRunTimeoutKillsProcess`, `TestRunFlakyRequiredBlocked`, `TestRunFlakyQuarantined`, `TestRunBaselineDiff`, `TestRunCountDecrease`, `TestRunBaselineFailedNoTests`, `TestRunPooledWorkspace`, `TestRunExitCodeWithPassingReport`, `TestRunFlakyNextToPreexisting`, `TestRunBackgroundChild`(POSIX), `TestRunCancelledByCaller`, `TestRunUnparsedReportWarns`, `TestReadReportsOddFiles`(POSIX)

### UF-22 검증 재사용
- 위치: `validate.Runner.Run`(Request.Prior), `validate.ReuseKey`
- 연결: IF-07 · REQ-024
- 규칙: Request.Prior에 같은 재사용 키의 pass 결과가 있으면 실행하지 않고 그 결과를 `ReusedFrom`과 함께 돌려준다. fail·blocked는 재사용하지 않는다.
- 시험: `TestRunReuse`

## 리뷰

### UF-23 triage와 사후 무결성
- 위치: `review.Triage(ctx, r gitx.Runner, repo, commit string, res Result) (Triaged, error)`, `review.CheckIntegrity(ctx, r gitx.Runner, workspace, commit string) error`, `review.Dispute`, `review.Rereview`, `Triaged.Recompute`
- 연결: IF-08 · REQ-025, REQ-026
- 규칙:
  1. path·line·quote가 모두 있는 지적은 그 commit의 파일을 `cat-file --batch`로 읽어, line 앞뒤 `LineTolerance`(2)줄 안에 공백을 정규화한 인용이 있는지 본다. 없거나 파일이 snapshot에 없으면 REJECTED_MISQUOTE. 리뷰어가 준 경로는 먼저 `\`→`/`, 앞의 `./` 제거로 정리하고, 절대 경로·드라이브(`:`)·`..`·제어 문자가 있으면 읽지 않고 REJECTED_MISQUOTE로 둔다(0.3.0: 공백·줄바꿈이 든 경로가 `cat-file --batch` 출력을 어긋나게 해 리뷰 단계가 실패하던 문제).
  2. 위치·인용이 없는 blocker/major는 UNVERIFIABLE(수정 대상 아님). 그 밖의 minor·nit는 참고로 수용(ACCEPTED). 알 수 없는 심각도는 minor로 본다.
  3. 수용된 blocker/major가 있으면 `Blocking`.
  4. `CheckIntegrity`: 작업 공간 HEAD = commit이고 `status --porcelain`(미추적 포함, 무시 파일 제외)이 비어야 한다. 아니면 `ErrTampered`.
  5. 처분 상태: ACCEPTED, REJECTED_MISQUOTE, UNVERIFIABLE, DISPUTED, UNRESOLVED, RESOLVED. `Dispute`는 ACCEPTED만 DISPUTED로, `Rereview(upheld)`는 DISPUTED를 UNRESOLVED(유지, 최종 패키지에 표시) 또는 RESOLVED로 옮긴다. `Recompute`가 Blocking을 다시 계산한다.
  6. 0.1에서 engine은 1~4만 썼다. 2026-11-16(B12 F10)부터 engine이 이의를 쓴다: 끝나지 않은 worker 보고의 `contract_concerns`가 현재 후보의 마지막 리뷰에서 받아들여진 blocker·major 지적 ID를 가리키면 F-DISPUTE(`re_review`, review 예산) → `ModeDispute` 재리뷰(그 지적만, 새 지적은 보지 않음) → `SettleDisputes`(같은 ID로 다시 내면 `Upheld` → UNRESOLVED, 아니면 RESOLVED). brief에는 `clarifications`(질문·답·요구 revision)도 들어간다(F9).
  7. 리뷰어도 worker가 쓴 코드를 읽는 agent 세션이다: engine은 `ReviewRequest.Env`에 worker와 같은 overlay를 넣고, 리뷰 전에 push 차단을 확인하고, 리뷰 뒤 감시 대상 설정에 더해진 줄이 있으면 리뷰를 무효로 하고 태스크를 보류한다(UF-36 규칙 5, 0.3.0).
- 시험: `TestTriageMisquote`, `TestTriageWhitespaceTolerant`, `TestTriageUnverifiable`, `TestTriageReviewerPaths`, `TestReadBlobs`, `TestReadBlobsOddNames`, `TestCheckIntegrity`, `TestDisputeLifecycle`, engine `TestE2EReviewFindingRepair`, `TestE2EReviewerTamperInvalidates`

## 라우팅

### UF-24 실패 분류
- 위치: `router.Classify(s Signal) Class`
- 연결: IF-10 · REQ-027
- 규칙: engine이 원인 사실을 신호로 바꾼다(`engine.signal`). 완료 보고가 done이 아니고 `contract_concerns`에 이 태스크가 contract 간선으로 쓰는 산출물이 있으면 계약 신호(생산자 포함)다. 분류: 게이트(blocked_secret·fail_integrity → F-INTEGRITY, fail_scope → F-SCOPE), 검증(무결성 → F-INTEGRITY, infra → F-INFRA, flaky → F-FLAKY, baseline → F-PREEXISTING, regression → F-REGRESSION), 통합 검증 → F-INTEG, 충돌 → F-MERGE, 리뷰 차단 → F-REVIEW, 리뷰 무효 → F-UNKNOWN, 이의 → F-DISPUTE, 계약 → F-CONTRACT, 요구 → F-SPEC, provider(quota/context/auth) → F-QUOTA/F-CONTEXT/F-AUTH, 보고 없음·무진행·엔진이 멈춘 turn → F-STALL, 위에 들지 않는 `blocked` 보고 → F-BLOCKED(CL-202), 그 밖 → F-UNKNOWN.
- 시험: `TestClassifyTable`

### UF-25 경로 결정
- 위치: `router.Decide(s Signal, c Class, led budget.Ledger, history []fact.Route) Decision`(history = 태스크의 이전 경로 결정, 투영의 `TaskView.Routes`)
- 연결: IF-10 · REQ-027, REQ-028, REQ-031
- 규칙(초안 §10.5 표):

| 분류 | 행동 | 버킷 | 보류 조건 |
|---|---|---|---|
| F-REGRESSION, F-REVIEW, F-SCOPE | repair | repair | 직전 실패와 같은 서명, repair 잔여 0 |
| F-SCOPE + 범위 확장 요청 | request_scope_extension | — | 항상(승인 대기) |
| F-INFRA | retry_validation | infra_retry | infra_retry 잔여 0 |
| F-FLAKY, F-PREEXISTING, F-INTEGRITY, F-AUTH, F-BLOCKED, F-UNKNOWN | hold | — | 항상 |
| F-DISPUTE | re_review | review | review 잔여 0 |
| F-REVIEW-VOID | re_review | review | 같은 후보의 두 번째 무효 리뷰, review 잔여 0 |
| F-CONTRACT | reopen_producer | reopen(생산자) | 생산자 reopen 잔여 0 |
| F-SPEC | clarify | — | — |
| F-MERGE | resolve_conflict(처음 통합의 충돌). 해결 attempt의 남은 충돌 표시(gate `fail_conflict`)는 repair | integration (표시: repair) | integration 잔여 0, 재작업 항목의 교체 충돌(CL-104) |
| F-INTEG | reopen | repair | repair 잔여 0 |
| F-QUOTA | wait_quota | — | UF-28 결정. 같은 태스크의 경로가 F-QUOTA로 세 번 연달아 나오면 hold(0.3.0: 예산을 쓰지 않는 반복 방지) |
| F-CONTEXT | rotate | rotation | rotation 잔여 0 |
| F-STALL | request_report(1회) | — | 두 번째부터. 엔진이 시간을 다 쓴 turn을 멈춘 것이면 바로 `budget_exhausted:agent_minutes`(CL-166) |

- 결정성: 같은 입력 → 같은 결정. 결정에 서명과 이유를 담는다.
- 시험: `TestDecideTable`, `TestDecideSameSignatureHolds`, `TestDecideBudgetExhaustedHolds`, `TestDecideStallOnce`, `TestDecideQuotaRepeatHolds`

### UF-26 실패 서명
- 위치: `router.Signature(s Signal, c Class) digest.Digest`
- 연결: IF-10 · REQ-028
- 규칙: (분류, 신호 종류, 실패 검사 ID, new 시험 ID, 정규화한 실패 메시지, 수용된 지적의 path·정규화한 claim, 범위 위반 경로, 충돌 경로, provider, 게이트 결과)를 목록마다 정렬해 digest. 메시지 정규화 순서: ISO 시각 → `<time>`, 절대 디렉터리 접두어 → `<path>/`, `0x` 16진·7자 이상 16진·숫자 → `#`, 연속 공백 1칸. 시험 ID와 경로는 정규화하지 않는다(다른 줄·다른 시험의 실패는 다른 서명).
- 시험: `TestSignatureIgnoresLineNumbers`, `TestSignatureDiffersByTest`

### UF-27 RepairBrief
- 위치: `router.BuildRepairBrief(in BriefInput) Brief`
- 연결: IF-10 · REQ-029
- 규칙: 절 순서 고정(분류·라운드 / 목표·완료 조건 / 범위 제약 / 새 실패 시험 / 실패 검사 로그 발췌 / 수용된 지적 / 범위 위반 / 남은 예산 / 보고 형식). 목록은 ID 정렬. 16 KiB를 넘으면 로그 발췌 → 메시지 → minor 지적 순으로 줄이고 '일부 생략' 줄을 넣는다. UTF-8 경계를 지킨다.
- 시험: `TestBriefDeterministic`, `TestBriefSizeCap`, `TestBriefContainsFailures`

### UF-28 인계 결정
- 위치: `router.DecideHandoff(in HandoffInput) HandoffDecision`
- 연결: IF-15 · REQ-045
- 규칙: F-CONTEXT → rotation 잔여가 있으면 rotate. F-AUTH → hold. F-QUOTA → 재개 시각이 대기 한도 안이면 wait, 아니면 handoff 잔여와 준비된 다른 binding(유료 API binding 제외, 리뷰어 독립성 유지: 다른 회사의 리뷰를 요구하는 태스크는, 지금까지 일한 worker와 그 binding 모두와 회사가 다르다고 아는 리뷰어가 하나라도 남는 곳만, CL-159·CL-180)이 있으면 handoff, 재개 시각을 알면 wait, 그 밖 hold. 입력과 결정 이유를 결과에 담는다. 후보에 계정이 있으면(`quota_pace`, CL-168) 준 순서대로 보고, 같은 binding의 다른 계정도 후보이며, 빠진 후보의 이유를 함께 적는다.
- 시험: `TestDecideHandoff`, `TestDecideHandoffAcrossAccounts`

## 통합

### UF-29 git 통합 연산
- 위치: `gitx.MergeOnto`, `gitx.CommitTree`, `gitx.UpdateRef`, `gitx.ResolveRef`, `gitx.PatchID`, `gitx.TreeOf`, `gitx.ListTree`, `gitx.WorktreeAdd/Remove/List`
- 연결: IF-11, IF-13 · REQ-033
- 규칙: `merge-tree --write-tree -z --name-only --merge-base=<b> <onto> <commit>` 종료 0 → tree, 1 → 충돌 경로(`*ConflictError`). `UpdateRef`는 이전 값을 반드시 준다(없으면 zero ID, object format 길이에 맞춤). CAS 실패는 `ErrRefMismatch`. patch-id는 `diff-tree -p` 출력을 `patch-id --stable`에 넣어 계산한다. `WorktreeRemove`는 저장소 전체 `worktree prune`을 하지 않는다(잠시 안 보이는 사용자 work tree의 등록을 지우지 않게, 0.3.0). `status --porcelain=v1 -z`의 이름 바꾸기는 X·Y 어느 칸의 R·C든 원래 경로를 함께 읽는다(`add -N` 뒤 작업 트리 rename).
- 시험: `TestMergeOntoClean`, `TestMergeOntoConflict`, `TestUpdateRefCAS`, `TestPatchIDStable`, `TestWorktreeListAndStatus`, `TestStatusWorktreeRename`, `TestWorktreeRemoveKeepsOthers`

### UF-30 매니페스트
- 위치: `manifest.Integrator.Append/Remove/Replace/Rebase`, `manifest.Message`
- 연결: IF-11, IF-12 · REQ-033, REQ-034, REQ-037
- 규칙:
  1. Append: 항목의 SnapshotBase = 현재 tip이면 후보 tree를 그대로, 아니면 3-way(merge-base = SnapshotBase)로 tree를 만들고 tip을 부모로 commit한다. version+1.
  2. Remove/Replace/Rebase: base에서 항목을 차례로 다시 적용해 새 버전을 만든다.
  3. commit 메시지는 목표 한 줄 + 빈 줄 + trailer(`AO-Run`, `AO-Task`, `AO-Attempt`, `AO-Snapshot`, `AO-Req`). 작성자·시각은 항목의 채택 시각으로 고정한다.
  4. 충돌은 매니페스트를 바꾸지 않고 `*ConflictError`.
- 시험: `TestAppendTwoIndependent`, `TestAppendConflict`, `TestRemoveRebuilds`, `TestReplaceRebuilds`, `TestRebuildReproducible`, `TestTrailers`

### UF-31 ref 무결성
- 위치: `gitx.CheckRefs(ctx, r, repo, prefix string, expected map[string]string) ([]Mismatch, error)`
- 연결: IF-11, IF-13 · REQ-036
- 규칙: prefix 아래 실제 ref 목록과 기대값을 비교한다. 값이 다름, 기대에 없는 ref, 기대했는데 없음을 모두 낸다. engine의 기대값은 사실에서 계산한다(`CandidateFrozen`의 snapshot ref, 최신 매니페스트의 integration ref, `ApplyCompleted`의 applied ref). 불일치 가운데 그 ref의 가장 최근 done 효과(UF-14)의 New와 같은 값은 사실 기록 직전에 멈춘 전이로 보고 허용한다. 남은 불일치가 있으면 Run을 `ref_tampered`로 보류한다. 소유자가 ref를 되돌리고 `ResolveHold`를 보내면 다음 점검부터 이어 간다.
- 시험: `TestCheckRefs`, engine `TestE2ERefTamperHolds`, `TestE2ECrashDuringIntegrationReconciles`

### UF-32 계약 digest
- 위치: `manifest.ContractDigest(ctx, r, repo, commit string, patterns []string, fold bool) (digest.Digest, error)`
- 연결: IF-12 · REQ-037
- 규칙: commit의 전체 파일 목록(`ls-tree -r -z`)에서 패턴과 맞는 (경로, mode, blob ID)를 경로 순으로 digest한다.
- 시험: `TestContractDigest`

## 최종 승인과 적용

### UF-33 최종 패키지
- 위치: `finalpkg.Build(in Input) (Package, error)`, `finalpkg.Render(p Package) string`
- 연결: IF-13 · REQ-038
- 규칙: 위험 요약 항목 순서 고정(보호 경로 변경, 시험 수 변화, skip 표식, 미해결 이의, flaky, 기존 실패, manual 완료 조건, 범위 확장, 비관리 활동, 재사용 검증, 리뷰 독립성, 포기한 태스크 — 12개). '포기한 태스크(미전달 요구)'는 `<태스크> (<요구 ID>): <이유>`로 전달되지 않는 요구를 밝힌다(0.3.0). 각 목록은 정렬하고 비면 빈 목록(Render에서 '없음'). digest는 `Digest` 필드를 뺀 패키지의 UF-01 digest.
- 시험: `TestBuildDeterministic`, `TestRenderShowsNone`

### UF-34 적용
- 위치: `apply.Applier.Apply(ctx, Request) (Result, error)`
- 연결: IF-13 · REQ-040, REQ-041
- 규칙:
  1. 대상 현재 값 ≠ ExpectedOld → `ErrStalePrecondition`(변경 없음).
  2. 모드: auto는 `worktree list --porcelain`에서 대상 브랜치가 체크아웃된 작업 트리를 찾으면 A1, 없으면 A2. A2를 지정했는데 체크아웃돼 있으면 거부하고 A1을 제안한다.
  3. A1 사전 점검: 작업 트리 HEAD = ExpectedOld, `status --porcelain`의 dirty 경로 ∩ 변경 경로 = ∅, 결과가 새로 더하는 경로가 작업 트리에 이미 있지 않음(무시 파일 포함, 0.3.0), 변경 경로 잠금 탐침 통과. 실패하면 `ErrPrecheck`와 A3 제안.
  4. 실행: A1 `merge --ff-only --no-overwrite-ignore <new>`(사용자의 무시 파일을 덮지 않음, 0.3.0), A2 `update-ref <target> <new> <old>`, A3 `update-ref <result-branch> <new> <zero>`.
  5. 사후 대조: 대상(또는 결과 브랜치) = new, A1은 `diff --name-only -z <new>`(pathspec 없이)와 변경 경로의 교집합 = ∅(경로를 glob으로 읽거나 명령줄 길이 한도에 걸리지 않게, 0.3.0), 사용자 dirty 집합 불변. 실패해도 자동 reset하지 않는다.
  6. 잠금 탐침: 심볼릭 링크는 따라가지 않는다(git은 링크 자체를 바꾼다). Windows는 `GENERIC_READ`·공유 모드 0으로 `CreateFile`(읽기 전용 파일을 잠김으로 보지 않음, 긴 경로는 `\\?\` 접두어). POSIX에는 강제 잠금이 없고 git은 파일을 지우고 새로 만들어 바꾸므로, 일반 파일이 아니면(FIFO·장치) 열지 않고 거부하고, 쓰기로 열어 보아 권한(mode) 때문에만 안 되면 통과, immutable처럼 그 밖의 이유(EPERM)면 잠김으로 본다(0.3.0).
- 시험: `TestApplyA1`, `TestApplyA2`, `TestApplyA3`, `TestApplyStaleTarget`, `TestApplyDirtyOverlap`, `TestApplyLocked`, `TestApplyAutoRejectsA2WhenCheckedOut`, `TestApplyIgnoredFileInTheWay`, `TestApplyGlobLikePaths`, `TestDefaultLockProbeFreeAndMissing`, `TestDefaultLockProbeFIFO`(POSIX), `TestDefaultLockProbeSharingViolation`(Windows 전용)

## Run 제어

### UF-35 명령과 receipt
- 위치: `engine.Controller`의 `CreateRun`, `ProposePlan`, `ApprovePlan`, `ReviseRequest`, `GrantBudget`, `ApproveScopeExtension`, `ResolveHold`, `AnswerClarification`, `ReopenTask`, `Cancel`, `ApproveApply`, `ResolveEffect`, `engine.ReceiptStore`
- 연결: IF-04, IF-13 · REQ-006, REQ-007, REQ-012, REQ-014, REQ-032, REQ-039, REQ-041, REQ-044
- 규칙:
  1. 명령마다 구조체(`ApprovePlanCmd` 등)가 있고 `ID`는 JSON에서 빠진다. `principal`은 서버의 인증 문맥이 넘기며 payload에서 받지 않는다. receipt digest = `{kind, principal, payload}`의 UF-01 digest(payload에 run_id 포함).
  2. 같은 ID·같은 digest → 저장된 결과(성공은 같은 사실, 실패는 같은 sentinel 오류). 같은 ID·다른 digest(내용이나 principal이 다름) → `ErrReceiptConflict`. ID가 비면 `ErrInvalidCommand`.
  2a. 명령이 남기는 사실에는 명령 ID(`Fact.Command`)를 담는다. 같은 ID로 다시 실행되면(사실 일부를 쓴 뒤 실패, 사실을 쓰고 receipt 저장에 실패) 이미 있는 (종류, 태스크) 사실은 다시 쓰지 않는다(`recordCmd`). 그래서 두 사실을 쓰는 명령(GrantBudget = `BudgetGranted` + `HoldResolved`, 회로를 닫는 ResolveHold)도 재시도에서 두 번 기록하지 않는다(0.3.0).
  3. 실패 receipt는 sentinel 코드(stale_precondition, not_approvable, invalid_state, budget, invalid_command)로 저장한다. 그 밖의 오류(저장소·git 오류)는 저장하지 않아 같은 ID로 다시 시도할 수 있다.
  4. 전제: ApprovePlan(plan digest·request revision·정책 버전이 최신 PlanProposed와 같고, 계획이 그 revision용이며 승인 가능), ApproveApply(Run이 `awaiting_apply_approval`이고 패키지 digest·expected target SHA가 현재 최종 패키지와 같음; 그 뒤의 무관한 사실은 상관없음), GrantBudget(plan digest, 알려진 버킷, delta > 0; 예산 소진으로 보류된 태스크나 그 버킷으로 보류된 Run만 retry로 푼다 — 다른 이유의 보류는 그대로), ResolveHold·ReopenTask(`expected_seq`가 있으면 태스크의 마지막 사실 seq와 같음), ResolveHold(Run 보류는 retry만; 멈추려면 cancel_run), ReopenTask(adopted·integrated·포기, reopen 잔여, Run이 취소·적용 승인·적용되지 않음), AnswerClarification(전제를 모두 확인한 뒤에 기록: 오래된 답은 아무것도 남기지 않는다).
  5. CreateRun: git ≥ 2.40, 기준 SHA가 commit이고 target ref가 그 SHA에 있음(아니면 `ErrBadBase`), 같은 (project, target_ref)에 적용·취소되지 않은 Run이 없음(`*TargetBusyError{ActiveRun}`, `errors.Is(err, ErrTargetBusy)`; 대기열은 AO adapter). 거부되면 사실을 남기지 않는다. 검사 오류가 있는 계획도 기록하되 승인할 수 없다. `RunID`를 주면 `plan.ValidID`를 지켜야 하고, 같은 RunID로 다시 부르면 기존 Run을 돌려준다(`RunCreated`만 남기고 멈춘 생성은 `PlanProposed`를 채워 끝낸다, 0.3.0).
  6. ProposePlan: 승인 전 Run에 새 `PlanProposed`를 남긴다(계획 라운드 1 소비, `max_planning_rounds` 초과면 `ErrBudget`). 같은 target ref, 현재 request revision으로 검사한다. 계획 해석 오류·`ErrBadBase`는 `ErrInvalidCommand`로 receipt에 남는다. 승인된 Run에는 새 계획 버전(계획 이행, 0.3.3, AT45, CL-97~102): Run의 base를 그대로 가져야 하고(대상의 지금 위치는 보지 않는다), 태스크·artifact·limits·request revision만 바뀔 수 있으며(`plan.DiffPlans`, 그 밖은 `ErrInvalidCommand`), 효력 계획과 같으면 `ErrInvalidCommand`. 적용 승인 뒤·승인된 이행이 진행 중이면 `ErrInvalidState`. `PlanProposed.migration`에 미리보기를 남긴다. ApprovePlan은 승인된 Run에서 제안된 버전의 승인이다: plan digest·revision·정책 버전과 함께 `migration_digest`가 지금 Run에서 계산한 미리보기 digest와 같아야 한다(`MigrationApproved`). 승인되면 Step은 다른 일을 하지 않고 `migrate`만 한다: 영향 태스크의 열린 turn을 기다리고(입력 대기·세션 없음이면 기다리지 않음), 매니페스트에서 영향 항목을 빼 재구성하고(`ManifestRebuilt.migration`), `PlanMigrated`를 남긴다. 승인 전(제안 중)에는 `preview.paused` 태스크가 예약·수리·고정·검증·리뷰·채택·통합되지 않는다(열린 turn의 보고만, CL-103). 효력 계획을 다시 제안하면 제안을 거둔다(`PlanProposed.withdraw`, 계획 라운드 아님).
  7. ResolveHold: `wait_quota`로 보류된 태스크를 retry하면 그 계정 회로를 닫는다(소유자가 계정이 다시 쓸 수 있다고 판단).
  8. ApproveScopeExtension: 현재 plan digest(승인됨), 유효한 경로 패턴, 통합·취소되지 않은 태스크, `expected_seq`. plan digest는 바뀌지 않는다. `request_scope_extension`으로 보류된 태스크는 같은 attempt로 이어 가고, 다음 후보부터 확장된 범위로 게이트한다. 최종 패키지의 '범위 확장'에 `<태스크>: <경로>`로 나온다.
  9. ResolveEffect: `EffectResolved`를 먼저 기록하고 효과 저장소를 바꾼다(UF-14 규칙 4).
- 시험: `TestApprovePlanStale`, `TestApprovePlanReceipt`, `TestApprovePlanReceiptConflict`, `TestUnapprovablePlan`, `TestApproveApplyIgnoresUnrelatedFacts`, `TestApproveApplyBeforePackage`, `TestCreateRunTargetBusy`, `TestTargetBusyNamesActiveRun`, `TestCreateRunBadBase`, `TestGrantBudgetKeepsPlanDigest`, `TestResolveHoldPreconditions`, `TestProposePlanAfterRequestRevision`, `TestProposePlanLimits`, `TestCreateRunIdempotent`, `TestAnswerClarificationStaleRecordsNothing`, `TestReopenRefusedAfterApproveOrCancel`, `TestPlanMigrationCommands`, engine `TestE2EPlanMigrationCarriesChangesRemovesAdds`, `TestE2EPlanMigrationStaleDependents`, `TestE2EPlanMigrationWaitsForOpenTurn`, `TestE2EPlanMigrationCrashRecovers`, `TestE2EScopeExtensionApproved`, `TestE2EGrantBudgetRetryGrantsOnce`, `TestE2EResolveEffectRetry`

### UF-36 단계 실행
- 위치: `engine.Controller.Step(ctx, runID) (bool, error)`, `RunUntilQuiescent(ctx, runID, max int) (fact.Projection, error)`, port `Workspace`·`Worker`·`Reviewer`
- 연결: IF-05~IF-13, IF-16 · REQ-007~REQ-041 중 engine 항목
- 규칙: `if_decomposition.md` 3절 순서. 전이마다 사실을 기록한 뒤에만 다음 전이로 간다. 효과(작업 공간, ref 갱신, worker 시작, 적용)는 UF-14 프로토콜을 따른다. 채택은 같은 snapshot의 고정·검증·리뷰 사실이 모두 있을 때만 한다. 입력 대기 세션에는 수정 지시를 보내지 않는다. 0.3.0에서 정한 것:
  1. 여러 사실로 이어지는 전이는 사실만 보고 남은 부분을 다시 계산할 수 있게 나눈다. 실패한 통합 검증의 처리(`settleIntegration`), 생산자 재오픈이 빠진 계약 결함 경로(`reopenWaitedProducers`)는 별도 단계이고, 완료 보고는 한도 신호와 재개 시각까지 한 사실(`CompletionReported`)에 담는다. 그래서 두 사실 사이의 장애도 재시작 뒤 이어진다.
  2. 통합 검증의 실패는 그 버전이 실제로 바꾼 태스크에 귀속한다(덧붙인 항목, 또는 Replace한 항목 — `changedTask`). 비교 기준은 Run 기준선(B0)이다. 앞 버전의 결과와 비교하면 항목을 뺀 버전의 시험 수가 줄어 무결성 실패로 오판한다. 귀속되면 경로를 결정하고(원인 = 그 검증 사실), 매니페스트를 바꾸기 전 버전(v−1)의 내용으로 되돌린다(`ManifestRebuilt`, 그 내용은 통과했으므로 검증을 재사용). 귀속할 수 없거나 blocked면 Run을 보류하고, 그 보류의 retry는 같은 버전을 다시 검증한다.
  3. 전이의 오류 가운데 저장소 오류가 아닌 것(작업 트리가 사라짐, git·검증 실패, worker 전송 실패 등)은 그 태스크(또는 Run)의 보류(F-INFRA, 오류를 detail에)로 바꾼다. 저장소 오류만 호출자에게 돌려준다.
  4. 구독 한도: 계정 회로의 재개 시각이 지나면 회로를 닫고 `wait_quota` 태스크를 같은 Attempt로 이어 간다(시간 경과는 호출자가 Step을 다시 부를 때 반영된다). 지금보다 늦지 않은 재개 시각은 버린다.
  5. 환경과 설정 기준: 새 agent 세션(worker 시작, 회전·인계 지시, 리뷰)마다 지금 설정으로 환경을 만들고 `Verify`와 push 차단 확인을 거친다(`sessionEnv`, 실패면 보류 `push guard: the push block does not hold for a new session`). worker 세션은 감시 대상 설정의 기준(줄마다 digest와 가린 줄, 자격 정보 없음)을 `AttemptStarted.PushGuard` 또는 `RepairSent.PushGuard`(회전·인계)에 남긴다. turn이 끝나면 후보 고정의 어떤 git 명령보다 먼저 그 기준과 비교한다: 기준이 없으면 보류(`no baseline recorded`), 더해진 줄이 있으면 보류(`git configuration added during the turn`, detail은 가린 줄). 단 더해진 것이 원격 url뿐이고 일반 차단 규칙만으로 막히면(소유자가 원격을 더한 경우 등) 통과한다 — 세션의 환경은 그 규칙을 모두 가진다. 지워진 줄은 push 경로를 열 수 없으므로 보지 않는다. 리뷰는 리뷰 전후로 같은 비교를 해 더해진 줄이 있으면 리뷰를 무효로 하고 보류한다. 이 보류들을 retry하면 세션을 회전한다(UF-10 규칙 10): 실행 중인 세션의 환경은 바꿀 수 없기 때문이다. 후보 고정의 git 명령과 모든 검증 명령은 worker와 같은 overlay를 씌운 환경으로 돈다(`Deps.WorkerEnv`·`Deps.ValidationEnv`가 기본값, overlay는 항상 적용). 검사에 키가 꼭 필요하면 소유자가 profile의 env에 둔다.
  6. 후보 고정의 commit 시각은 turn을 닫은 완료 보고의 시각이다. snapshot ref 효과가 이미 done이면 그 ref의 commit을 쓴다(UF-14 규칙 6).
  7. 포기한 태스크는 완료를 막지 않는다(UF-11). 최종 패키지의 위험 요약에 나온다(UF-33).
  8. 작업 공간의 경로는 만들기 전에는 없을 수 있다(0.3.2, B15). `Workspace.Path(spec)`가 빈 값이면 `Create`가 돌려준 경로를 쓰고, 그것도 비면 `Path`를 한 번 더 묻는다. 끝내 비면 오류(F-INFRA 보류)다. AO 세션은 Create(세션 생성) 뒤에야 작업 트리 경로가 정해지기 때문이다. 경로 없이 기록된 작업 공간 효과(target "")를 재조정할 때는 `Path`를 다시 물어 그 작업 트리로 판단한다(UF-14 규칙의 `WorkspaceProber`, 경로가 없으면 not_done). `WorkspaceSpec.Binding`은 시작할 worker의 binding이다.
  9. 실제 worker는 완료 보고를 글로 남긴다(0.3.2, B15). `ParseCompletionReport(text)`는 글의 마지막 256 KiB에서 최상위 JSON 객체를 차례로 읽어, status가 done·blocked·needs_input인 마지막 객체를 보고로 본다(산문·코드 울타리는 허용, 다른 JSON 안의 객체는 보지 않는다 — CL-52). 보고가 없으면 status none이다. 원문 보고는 압축한 JSON으로 `Report`에 남는다.
  10. 세션이 첫 지시 전에 있는 worker(AO 세션)는 `RequestWorker`를 구현한다(0.3.2, CL-51). 그러면 시작 효과의 재조정은 `Delivered(attempt, "start:<attempt>")`로 판단하고, 전달되지 않았으면 예약을 풀지 않고 같은 Attempt가 시작을 다시 보낸다. turn 대기는 `WaitRequest(attempt, TaskView.TurnRequest)`로 그 지시의 turn만 본다. `TurnRequest`는 `AttemptStarted`에서 `start:<attempt>`, `RepairSent`의 `RequestID`에서 온다.
- 시험: `TestE2ESingleTaskToApply`, `TestE2EParallelAndDependent`, `TestE2ERepairThenAdopt`, `TestE2ESameSignatureHolds`, `TestE2EIntegrationAttribution`, `TestE2ERestartKeepsBudget`, `TestE2ENoApprovalNoDispatch`, `TestE2ECancel`, `TestE2EDeferredRepairOnBlockedSession`, `TestE2ERefTamperHolds`, `TestE2EReopenContract`, `TestE2EPreexistingFailureIsNotTaskFailure`, `TestE2EReviewFindingRepair`, `TestE2EGateScopeAndSecret`, `TestE2ERulesDigestNotEchoed`, `TestE2EStaleApplyTarget`, `TestE2EApplyDirtyOverlapThenA3`, `TestE2ECrashDuringIntegrationReconciles`, `TestE2ECrashAfterWorkspaceCreate`, `TestE2ECrashDuringApplyReconciles`, `TestE2ECancelBeforeApply`, `TestE2ECancelAfterApplyCrash`, `TestE2EStaleApplyIsRetryable`, `TestE2EStallRequestsReportOnce`, `TestE2EQuotaWaitsAndResumes`, `TestE2EOwnerResumesQuotaWait`, `TestE2EContextRotates`, `TestE2EReviewerTamperInvalidates`, `TestE2EContractDefectReopensProducer`, `TestE2EReopenWithoutContractChange`, `TestE2EScopeExtensionApproved`, `TestE2EIntegrationBlockedRetry`, `TestE2EReplaceFailureRollsBack`, `TestE2ECrashBeforeAttribution`, `TestE2ECrashAfterRollbackRefMove`, `TestE2ECrashAfterSnapshotRef`, `TestE2EAbandonFinishesRun`, `TestE2EQuotaPastResetDoesNotLoop`, `TestE2EStepErrorHoldsTask`, `TestE2EAutoCRLFRepository`, `TestE2EPushGuardBypassHolds`, `TestE2EStartHoldsWhenRuleBeatsPushBlock`, `TestE2EPushGuardKeepsCredentialsOut`, `TestE2EChecksGetManagedEnvironment`, `TestE2EGuardHoldsOnAddedProgramsAndRules`, `TestE2EAddedRemoteBlockedByGenericRules`, `TestE2ESessionsGetManagedEnvironment`, `TestE2ERestartAfterStartKeepsWorker`, `TestE2EWorkspacePathFromCreate`, `TestE2ERequestWorkerStartAndWait`, `TestParseCompletionReport`, `TestMemStoresRunEngine`(`storetest.Engine`: 계획에서 적용까지, 중간에 Controller 재시작 — 재시작 뒤 투영이 같고, 재전송한 명령은 다시 기록하지 않으며, intent로 남은 효과가 없다. AO SQLite 저장소도 같은 시나리오를 돈다)

### UF-37 receipt 저장소
- 위치: `engine.ReceiptStore`, `engine.MemReceipts`
- 연결: IF-04 · REQ-014
- 규칙: `Get(id) (Receipt, bool, error)`, `Put(Receipt{ID, Digest, Result, Code, Msg})`. 같은 ID에 다른 digest로 Put하면 `ErrReceiptConflict`. 실패 receipt는 Code·Msg로 오류를 되살린다(`errors.Is`로 sentinel 비교 가능).
- 저장 구현의 계약은 `storetest.Receipts`: 없는 ID는 `ok=false`, 같은 digest의 Put은 결과를 바꾸고 다른 digest는 `ErrReceiptConflict`이며 저장된 것을 바꾸지 않는다(0.3.1).
- 시험: UF-35 시험에 포함, `TestMemStoresMeetContract`
