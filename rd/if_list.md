# IF 목록 (Integration Function 블록)

문서 버전: 0.3.0  
작성일: 2026-10-29 (KST)  
개정일: 2026-10-30 (KST)  
입력: 검토 7.3의 IFC-01~IFC-19, `requirements.md`  
다음 문서: `if_decomposition.md`

0.2.0 변경: 구현 뒤 계약 이름을 코드와 맞췄다(IF-02, IF-04~IF-06, IF-08, IF-09, IF-11, IF-16).

0.3.0 변경: 독립 리뷰 두 건의 수정을 반영했다(IF-02, IF-04~IF-08, IF-10, IF-12, IF-13, IF-15, IF-16, IF-19). 지적과 조치 목록은 `uf_if_coverage_review.md` 6절.

IF는 모듈 사이의 경계다. 블록마다 생산자·소비자, 계기, 입력·출력 계약, 실패 모드와 처리, 멱등·순서 규칙, 관련 REQ, 구현 위치를 둔다. 모듈 ID(M01~M19)는 검토 문서 3.1을 따른다. 구현 위치의 `port`는 managedrun이 정의하고 AO adapter가 구현하는 인터페이스다.

| IF | 경계 | 이 버전의 구현 |
|---|---|---|
| IF-01 | 접수 → 계획 | 요구 ID 집합과 revision만(plan.Requirements) |
| IF-02 | 사전 점검·정책 → 계획 | gitx.CheckVersion, envguard.RunPreflight |
| IF-03 | 계획 → 계획 검증 | plan.Parse, plan.Lint |
| IF-04 | 계획 검증·승인 → Run 제어 | engine.ApprovePlan |
| IF-05 | Run 제어 → 세션·작업 공간 → worker | engine(예약·시작), port Workspace·Worker |
| IF-06 | worker → 후보 고정 | port Worker(Wait → WorkerOutcome), gitx.FreezeCandidate, gate |
| IF-07 | 후보 → 검증 | validate.Runner |
| IF-08 | 후보·검증 → 리뷰 | port Reviewer, review.Triage, review.CheckIntegrity |
| IF-09 | 게이트 결과 → 채택 | engine(adopt), fact AdoptionDecided |
| IF-10 | 실패 신호 → 라우터 → worker | router.Classify/Decide/BuildRepairBrief, engine |
| IF-11 | 채택 → 통합 | manifest.Integrator |
| IF-12 | 통합 → 하류 기준점 | sched.Select(기준 SHA), fact 도출 |
| IF-13 | 통합 → 승인 → 적용 | finalpkg.Build, engine.ApproveApply, apply.Applier |
| IF-14 | 변경 요청 → 계획 이행 | 구현(0.3.3, AT45) |
| IF-15 | provider 신호 → 한도·인계 | router.DecideHandoff, fact ProviderLimited |
| IF-16 | 전 모듈 ↔ 재조정기 | effect.Store, effect.Reconciler |
| IF-17 | 메모리 | 미구현(설계만) |
| IF-18 | 원장 → 투영·알림 | fact.Derive |
| IF-19 | 관리 실행 ↔ AO 핵심 | port 정의, AO adapter(SEAM-01~SEAM-12) |

---

### IF-01 접수 → 계획 입력
- 생산자 → 소비자: 접수·명확화(M02) → 계획 에이전트(M05), 계획 검증(M06)
- 계기: 요청 원문 등록, 명확화 답변
- 입력 계약: `RequestPackage{id, revision, req_blocks[{id, statement, acceptance[]}], assumptions[], decisions[], clarification_log}`
- 출력 계약: 계획의 `request{package_id, revision}`, 계획 검사의 요구 ID 집합
- 실패 모드와 처리: revision 불일치 → 계획 승인 거부(`ErrStalePrecondition`). 미해결 고영향 모호성 → 계획 승인 불가 표시(C09)
- 멱등·순서: revision은 단조 증가. 답변마다 +1
- 관련 REQ: REQ-003, REQ-006
- 구현: `plan.Requirements{PackageID, Revision, IDs}`. RequestPackage 전체 모델과 명확화 흐름은 AO adapter 단계

### IF-02 사전 점검·정책·지침 → 계획 입력
- 생산자 → 소비자: 사전 점검(M03)·정책 resolver(M04) → 계획 에이전트(M05)
- 계기: Run 생성
- 입력 계약: `base{target_ref, sha}`, `baseline_ref`, `capability_ref`, `owner_policy_version`, `guidance_snapshot_id`
- 출력 계약: `PlannerBrief{digest}`, 사전 점검 결과(git 버전, 원격 url·pushurl, push 차단 우회 위험, 대상 ref 존재)
- 실패 모드와 처리: git 2.40 미만 → Run 시작 거부(`ErrGitTooOld`). 원격마다 URL 전체를 접두어로 한 차단 규칙을 두므로 사용자의 더 짧은 `pushInsteadOf`는 원격 push를 열지 못한다. 명령줄 URL에는 이길 수 있어 경고한다(A-08, 0.3.0). 그래도 차단이 안 되는 원격(같은 길이의 사용자 규칙 등)은 worker 시작 전 `CheckPushBlocked`가 찾아 태스크를 보류한다. 대상 ref 없음 → 거부
- 관련 REQ: REQ-016, REQ-033(git 요구)
- 구현: `gitx.CheckVersion`(`engine.CreateRun`이 호출), `envguard.RunPreflight`(worker 시작·검증마다 호출), `envguard.CheckPushBlocked`. PlannerBrief는 AO adapter 단계

### IF-03 계획 → 계획 검증
- 생산자 → 소비자: 계획 에이전트(M05) → 계획 검증(M06)
- 계기: 계획 초안 제출
- 입력 계약: 스키마 v2 JSON 바이트열, `plan.Requirements`, `plan.LintOptions{IgnoreCase}`
- 출력 계약: `*plan.Plan`, `plan.Report{Errors[], Warnings[], Coverage, Overlaps[], RiskSummary, CritiqueRequired}`, plan digest
- 실패 모드와 처리: 해석 오류 → `E-SCHEMA` 하나만 담은 Report. 구조·의미 오류 → `Approvable()=false`
- 멱등·순서: 순수 함수. 같은 입력 → 같은 Report와 digest
- 관련 REQ: REQ-001~REQ-005
- 구현: `plan.Parse`, `plan.Lint`, `plan.Digest`

### IF-04 계획 승인 → Run 실행 허가
- 생산자 → 소비자: 계획 검증(M06)·승인 서비스(M07) → Run 제어(M08)
- 계기: 사용자 승인 명령
- 입력 계약: `engine.ApprovePlanCmd{ID, RunID, PlanDigest, RequestRevision, OwnerPolicyVersion}` + principal(서버 인증 문맥에서, payload가 아님)
- 출력 계약: 사실 `PlanApproved{plan_digest, request_revision, owner_policy_version, principal}`
- 실패 모드와 처리: digest·revision·정책 불일치 → `ErrStalePrecondition`. 승인 불가 계획 → `ErrPlanNotApprovable`. 같은 command ID 다른 payload → `ErrReceiptConflict`. 사실을 일부만 쓰고 실패하거나 receipt 저장에 실패한 명령은 같은 ID로 다시 보내면 된다
- 멱등·순서: receipt로 같은 명령 1회 실행. 명령이 남기는 사실은 명령 ID(`Fact.Command`)를 가지며, 같은 ID의 재실행은 이미 있는 사실을 다시 쓰지 않는다(0.3.0)
- 관련 REQ: REQ-006, REQ-007, REQ-014. 같은 명령 경계로 들어오는 다른 소유자 명령(재계획 `ProposePlan`, 예산 `GrantBudget`, 범위 확장, 보류 해제, 재오픈, 취소)도 이 IF의 receipt·전제 규칙을 따른다: REQ-012, REQ-032, REQ-044
- 구현: `engine.Controller.ApprovePlan`(및 위 명령들, `engine/commands.go`)

### IF-05 배정 → 작업 공간·세션 → worker
- 생산자 → 소비자: Run 제어(M08) → AO 세션·작업 공간(M09) → worker(M10)
- 계기: 도출 결과에 Ready 태스크가 있고 용량이 남음
- 입력 계약: `DispatchReserved{attempt_id, n, base_sha, branch, binding, reason}`, `engine.WorkspaceSpec{RunID, TaskID, AttemptID, BaseSHA, Branch}`, `engine.WorkerRequest{RunID, TaskID, AttemptID, Workspace, Binding, Env, Kind: start, Round, Instruction}`(Instruction에 목표·완료 조건·범위·로컬 전용 규칙·지침 digest·보고 형식)
- 출력 계약: `AttemptStarted{attempt, workspace, session_ref, push_guard{config_digest, config(가린 줄), line_digests}}`. 회전·인계 지시도 새 세션이므로 `Env`를 담고, 그 기준을 `RepairSent.push_guard`에 남긴다. `WorkerRequest.Env`는 daemon 환경을 담으므로 adapter는 저장하거나 기록하지 않는다(원격 URL의 토큰은 넣지 않는다, UF-15)
- 실패 모드와 처리: 중복 생성 → 효과 키 = Attempt ID(AO에서는 `clientRequestId`, 수리 지시는 `RequestID` = `<attempt>:<지시를 부른 태스크 사실의 seq>`). 작업 공간 생성 실패 → `ReservationReleased` 뒤 F-INFRA. 재시작 중 불명 → 재조정기 판정. worker 환경이 `Verify`를 통과하지 못하거나 push가 막히지 않는 원격이 있으면 시작하지 않고 보류(`push guard: …`, 0.3.0). 시작 효과가 이미 done이면(사실 전에 멈춤) 다시 확인하지 않고 그 효과의 기준으로 `AttemptStarted`를 남긴다(두 번째 worker 방지)
- 멱등·순서: 예약 사실 → 효과 의도 → 실행 → 효과 완료 → `AttemptStarted` 순서. 효과 의도 없이 작업 공간을 만들지 않는다
- 관련 REQ: REQ-007, REQ-010, REQ-011, REQ-013, REQ-015, REQ-016
- 구현: `engine`(reserve, start), `sched.Select`, port `Workspace.Create`, port `Worker.Send`(Kind start), `envguard.RunPreflight`·`envguard.WorkerEnv`. AO: SEAM-01, SEAM-05, SEAM-12

### IF-06 worker → 후보 고정
- 생산자 → 소비자: worker(M10) → 후보 고정(M11)
- 계기: worker 실행 종료(Chat의 turn 완료, 단독 실행에서는 port 반환)
- 입력 계약: `engine.WorkerOutcome{Status(done/blocked/needs_input/none), Summary, ScopeExtension[], RulesDigest, DurationMS, Signal(quota/context/auth), ResetAt, Report(원문 JSON)}` → 사실 `CompletionReported`, 작업 공간 경로, 기준 SHA
- 출력 계약: `CandidateFrozen{attempt, seq, commit, tree, ref, changed[], excluded[{path, reason}], gate{scope[], integrity[], secrets[]}, outcome(pass/fail)}`. 후보에는 게이트가 읽은 바이트만 들어간다(UF-17)
- 실패 모드와 처리: 보고 없이 종료 → 보고 요청 1회(repair 소비 0) 뒤 보류. 범위 위반 → F-SCOPE(worker가 그 경로의 범위 확장을 요청했으면 보류 후 `ApproveScopeExtension`, 계획 digest 불변). 무결성(보호 경로, skip 표식, 읽지 못한 큰 파일) → F-INTEGRITY. 비밀 → 후보 없음, 보류. 사용하는 계약 산출물의 결함 보고(`contract_concerns`, status ≠ done) → F-CONTRACT(IF-12). worker가 turn 중에 감시 대상 설정(push가 가는 곳, git이 실행하는 filter·driver 등, `info/attributes`, 옛 원격 파일)에 줄을 더했으면 어떤 git 명령도 실행하기 전에 보류(F-INTEGRITY `push guard: git configuration added during the turn`). 일반 차단 규칙이 막는 원격 url만 더해졌으면 통과. 이 보류의 retry는 세션을 회전한다(0.3.0)
- 멱등·순서: 같은 Attempt의 n번째 고정은 ref 경로 `…/<attempt>/<n>`이 고유. 같은 작업 공간 상태 → 같은 tree. commit 시각은 turn을 닫은 보고의 시각이라 같은 작업 트리의 재고정은 같은 commit이고, ref가 이미 있으면 그 commit을 쓴다(0.3.0)
- 관련 REQ: REQ-017~REQ-020
- 구현: port `Worker.Wait`·`Worker.State`, `gitx.FreezeCandidate`, `gate.Evaluate`

### IF-07 후보 → 검증
- 생산자 → 소비자: 후보 고정(M11) → 검증 실행기(M12)
- 계기: `CandidateFrozen{outcome: pass}`, 통합 항목 반영, 최종 후보
- 입력 계약: `validate.Request{Kind(baseline/candidate/integration/final), Commit, Tree, Profile, WorkspaceClass, Baseline *Result, Env}`. engine이 넘기는 `Env`는 worker와 같은 overlay(키·토큰 공백, push 차단)를 씌운 환경이다(0.3.0)
- 출력 계약: `validate.Result{Outcome(pass/fail/blocked), Checks[{ID, Required, Status, ExitCode, Duration, LogPath, Tests[], Flaky}], Diff{New, Preexisting, Fixed}, TestCount, EnvFingerprint, ProfileDigest, ReuseKey, ReusedFrom}`
- 실패 모드와 처리: 시간 초과 → TIMEOUT(F-INFRA). 실행 불가 → ERROR(F-INFRA). flaky → 필수면 BLOCKED. 시험 수 감소 → F-INTEGRITY. 시험 단위 결과 없이 기준선도 실패 → BLOCKED. 실패 시험 없이 실패 종료 → FAIL(required_failed, 0.3.0). 호출자 취소 → 오류(결과 아님)
- 멱등·순서: 재사용 키가 같은 PASS 결과는 재사용
- 관련 REQ: REQ-019, REQ-021~REQ-024
- 구현: `validate.Runner.Run`, `testresult.ParseJUnit`, `testresult.Compare`

### IF-08 후보·검증 → 리뷰
- 생산자 → 소비자: 후보 고정(M11)·검증(M12) → 리뷰(M13)
- 계기: 후보 검증 PASS(D14)
- 입력 계약: `review.Brief{Mode(full/delta/integration), Task, Criteria, Commit, Diff, ValidationSummary, IntegrityFlags, PriorFindings}`, snapshot 작업 공간 경로
- 출력 계약: `review.Result{Verdict, PerReq, Findings[{ID, Severity, ReqID, Path, Line, Quote, Claim, Evidence}]}` → `review.Triaged{Verdict, Dispositions[{Finding, State, Reason}], Blocking}` → 사실 `ReviewCompleted{snapshot, review_id, mode, valid, blocking, verdict, triaged}`
- 실패 모드와 처리: 인용 불일치 → REJECTED_MISQUOTE. 리뷰어의 작업 공간 변경이나 리뷰어 실행 실패 → 리뷰 무효(`valid=false`, `F-REVIEW-VOID`): 같은 후보를 한 번 더 리뷰하고 두 번째도 무효면 보류(CL-88). 리뷰어가 감시 대상 git 설정에 줄을 더함 → 리뷰를 기록하지 않고 보류(`push guard: … during the review`, retry는 worker 세션 회전). `ReviewRequest.Env`는 worker와 같은 overlay(0.3.0)
- 관련 REQ: REQ-025, REQ-026
- 구현: port `Reviewer.Review`, `review.Triage`, `review.CheckIntegrity`

### IF-09 게이트 결과 → 채택
- 생산자 → 소비자: 후보 고정·검증·리뷰(M11~M13) → Run 제어(M08)
- 계기: 리뷰 완료(유효, 차단 지적 없음)
- 입력 계약: 같은 snapshot의 `CandidateFrozen`, `ValidationCompleted`, `ReviewCompleted` 사실 seq와 digest
- 출력 계약: `AdoptionDecided{attempt, snapshot, snapshot_base, tree, patch_id, rule_version, inputs_digest, adopt, reasons[], contract_digests}`
- 실패 모드와 처리: 세 결과의 snapshot이 서로 다름 → 도출에서 반영하지 않음(세대 차단). 지침 digest 미반향 → `AdoptionDecided{adopt:false}` → 보류(AT57, `TestE2ERulesDigestNotEchoed`)
- 관련 REQ: REQ-008, REQ-021
- 구현: `engine`(adopt)

### IF-10 실패 신호 → 라우터 → worker
- 생산자 → 소비자: 후보·검증·리뷰·통합·한도(M11~M14, M16) → Run 제어(M08) → worker(M10)
- 계기: 실패 사실(게이트 실패, 검증 FAIL/BLOCKED, 차단 지적, 통합 실패, provider 신호, 보고 없음)
- 입력 계약: `router.Signal{Class 후보, Task, Attempt, Validation *validate.Result, Gate, Findings[], Merge, Provider, History[]}`
- 출력 계약: `RouteDecided{class, action, bucket, signature, escalate, reason}`, `RepairBrief{text, digest, truncated}`
- 실패 모드와 처리: 오분류 → F-UNKNOWN 보류. 같은 서명 2회 → 보류. 예산 소진 → 보류(`budget_exhausted:<버킷>`, `GrantBudget`이 푼다). 같은 태스크의 F-QUOTA 경로 3회 연속 → 보류. 세션 입력 대기 → 전송 보류(`RepairDeferred`)
- 멱등·순서: 결정 함수와 브리프 생성은 순수 함수
- 관련 REQ: REQ-027~REQ-031
- 구현: `router.Classify`, `router.Decide`, `router.BuildRepairBrief`, `budget.Compute`

### IF-11 채택 → 통합
- 생산자 → 소비자: Run 제어(M08) → 통합(M14)
- 계기: 채택된 항목이 있고 통합 큐가 비어 있음(앞 항목의 통합 검증 완료)
- 입력 계약: `manifest.Item{Task, Attempt, Snapshot(commit), SnapshotBase, PatchID, Reqs[], AdoptedAt}`, 현재 `manifest.Manifest{Version, Base, Items[], Tip, Tree}`
- 출력 계약: 새 `Manifest`(version+1), `IntegrationItemApplied{version, task, commit, tip, tree}`, 통합 ref = tip
- 실패 모드와 처리: 충돌 → F-MERGE(충돌 경로), 매니페스트 불변, 해결 worker가 없어 보류. 통합 전 ref 무결성 불일치 → Run 보류(`ref_tampered`). ref CAS 실패 → 효과 probe → unknown이면 `recovering`
- 멱등·순서: 직렬. 같은 base·같은 항목 → 같은 commit(날짜 고정)
- 관련 REQ: REQ-033, REQ-036
- 구현: `manifest.Integrator.Append`, `gitx.MergeOnto`, `gitx.UpdateRef`

### IF-12 통합 → 하류 기준점
- 생산자 → 소비자: 통합(M14)·검증(M12) → Run 제어(M08)
- 계기: `IntegrationItemApplied`, `IntegrationValidated`
- 입력 계약: `IntegrationValidated{version, tip, tree, outcome, new_failures[], attributed_to}`
- 출력 계약: 하류 태스크의 Ready 도출과 예약의 기준 SHA. 새 실패 → 그 버전이 바꾼 태스크에 귀속(IF-10, REQ-034) → 매니페스트를 이전 버전 내용으로 되돌림(`ManifestRebuilt`)
- 실패 모드와 처리: 검증 전 code 간선 하류 시작 → 도출에서 차단. 재오픈해 재작업 중인 상류의 하류 → 차단(상류가 다시 통합될 때까지). stale 전파 누락 → 계약 digest 비교로 방지. 귀속 사실과 되돌림 사이 장애 → 다음 Step이 빠진 부분을 마저 한다(0.3.0). 귀속할 태스크가 없거나 blocked → Run 보류, retry는 같은 버전을 다시 검증
- 관련 REQ: REQ-010, REQ-034, REQ-035, REQ-037
- 구현: `fact.Derive`, `sched.Select`, `manifest.Integrator.Remove/Replace`

### IF-13 최종 후보 → 승인 → 적용
- 생산자 → 소비자: 통합(M14) → 승인(M07) → 적용(M15)
- 계기: 모든 태스크가 통합 또는 포기(통합 1개 이상), 마지막 매니페스트 버전 검증 PASS(최종 profile 포함). 포기한 태스크와 요구는 위험 요약에 나온다(0.3.0)
- 입력 계약: `finalpkg.Package{RunID, Base, Tip, Tree, Manifest, Evidence digest, Risk}`, 승인 명령 `{FinalPackageDigest, ExpectedTargetSHA, Mode}`
- 출력 계약: `ApplyApproved`, `ApplyCompleted{mode, pre_state, post_state, verified}` 또는 `ApplyFailed{reason, suggestion}`
- 실패 모드와 처리: target drift → `ErrStalePrecondition`. 사전 점검 실패(dirty 교집합, 결과가 더하는 경로에 이미 파일이 있음 — 무시 파일 포함, 잠금) → 변경 없이 실패, A3 제안. 사후 대조 실패 → 자동 reset 없이 보고
- 관련 REQ: REQ-038~REQ-041
- 구현: `finalpkg.Build`, `engine.Controller.ApproveApply`, `apply.Applier`

### IF-14 변경 요청 → 계획 이행
- 생산자 → 소비자: 명령 게이트웨이(M01) → 계획(M05)·승인(M07)·Run 제어(M08)
- 입력 계약: 승인된 Run에 `ProposePlanCmd{plan, requirements}`(새 계획 버전), 승인 `ApprovePlanCmd{plan_digest, request_revision, owner_policy_version, migration_digest}`
- 출력 계약: `fact.MigrationPreview{carried[], changed[], removed[], new[], stale[], stop[], manifest_remove[]}`(투영 `run.migration`), `MigrationApproved`, `ManifestRebuilt{migration}`, `PlanMigrated{reset[], removed[], new[], conflict[]}`
- 실패 모드와 처리: 실행 설정(base·정책·provider·검증·통합·적용) 변경 → `invalid_command`(CL-98). 미리보기와 다른 승인 → `stale_precondition`. 실행 중 Attempt → 열린 turn이 끝날 때까지 기다린 뒤 끊음(채택 불가, CL-100). 남은 항목의 재구성 충돌 → 그 항목과 그 위에 지은 태스크도 다시 함. 단계 사이 장애 → 사실을 보고 이어 감
- 관련 REQ: 초안 §7.5 계획 이행, C05, REQ-031(예산 승계)
- 구현: `plan.DiffPlans`, `plan.TaskDigest`, `plan.Affects`, `engine.plansOf`, `engine.migrationPreview`, `Controller.ProposePlan`/`ApprovePlan`(승인된 Run), `Controller.migrate`, `fact.Derive`(`PlanMigrated`). 설계 `at45_plan_migration_design.md`

### IF-15 provider 신호 → 한도·인계
- 생산자 → 소비자: 세션(M09)·worker(M10) → 한도·인계(M16) → Run 제어(M08)
- 입력 계약: `ProviderSignal{class(quota/context/auth), account, reset_at?}`
- 출력 계약: 회로 열기 = `CompletionReported{signal: quota, reset_at}`(신호를 받은 turn의 보고와 한 사실), 닫기 = `ProviderLimited{account, state: normal}`, `router.HandoffDecision{action(wait/handoff/rotate/hold), target_binding, reviewer_recheck, reasons}`
- 실패 모드와 처리: 같은 계정 동시 소진 → 계정 단위 회로. 인계로 리뷰어 독립성 깨짐 → 보류. 이미 지난 재개 시각 → 버림(소유자 retry로 재개). 같은 태스크의 한도 경로 3회 연속 → 보류(0.3.0)
- 관련 REQ: REQ-045
- 구현: `router.DecideHandoff`, `fact` 도출의 계정 회로 상태, `sched.Select`의 계정 제외

### IF-16 전 모듈 ↔ 재조정기
- 생산자 → 소비자: 효과를 일으키는 모든 모듈 ↔ 재조정기(M17)
- 입력 계약: `effect.Record{ID, Kind(ref_update/workspace_create/worker_start/apply), IdemKey, RunID, TaskID, Repo, Target, Old, New, Meta, Status(intent/done/not_done/unknown)}`
- 출력 계약: `effect.Outcome{ID, Kind, TaskID, Status, Detail}` → 사실 `EffectResolved`. unknown이면 Run이 `recovering`이 되고 `ResolveEffect` 명령을 기다린다
- 실패 모드와 처리: 불명 상태 재실행 금지. 탐침 실패 → unknown. 소유자 판정은 사실을 먼저, 효과 저장소를 나중에 바꾼다(둘 사이 실패 뒤에도 다시 판정 가능, 0.3.0)
- 관련 REQ: REQ-013
- 구현: `effect.Store`, `effect.Reconciler`, `effect.RefProber`, `effect.WorkspaceProber`, engine의 worker 시작·적용 probe, `engine.Controller.ResolveEffect`

### IF-17 메모리
- 입력 계약: `MemoryCandidate{text, kind, anchors[], source_refs}`, `MemoryQuery{scope, budget}`
- 출력 계약: `MemoryEntry{status, anchors_digest}`
- 관련 REQ: REQ-049 — 이 버전 미구현

### IF-18 원장 → 투영·알림
- 생산자 → 소비자: 사실 원장 → 상태 투영(M19), 명령 게이트웨이(M01)
- 입력 계약: 사실 목록(seq 순), 계획
- 출력 계약: `fact.Projection{Run{Phase, WaitReason, AllowedActions[], BlockedReasons[]}, Tasks{id → TaskView{State, WaitReason, AllowedActions[], BlockedReasons[], Attempt, BaseSHA, Counters}}, LastSeq}`
- 실패 모드와 처리: replay 공백 → seq 이후 조회(`Store.List(after)`)와 전체 재조회
- 멱등·순서: 순수 함수. 같은 사실 → 같은 투영
- 관련 REQ: REQ-008, REQ-009, REQ-047
- 구현: `fact.Derive`, `fact.Store.List`

### IF-19 관리 실행 ↔ AO 핵심
- 생산자 → 소비자: managedrun ↔ AO session manager·lifecycle·workspace·storage
- 입력 계약: `SpawnSpec{base_sha, env_profile, permission_profile, prompter=managed, auto_review=false, client_request_id=attempt}`, nudge 라우팅 hook
- 출력 계약: AO 세션 사실(시작, idle, blocked, turn 완료, provider 신호)
- 실패 모드와 처리: nudge 이중 주입 → SEAM-03에서 억제. autoReview 중복 → SEAM-04. 환경 상속 → envguard overlay(검증 명령에도). adapter의 `gitx.Runner`는 `gitx.SafeArgs`(hook·fsmonitor 끄기, push 차단)를 앞에 붙이고 `gitx.SecretVars`를 비워야 한다(worker가 쓴 hook·fsmonitor·filter가 관리 실행 프로세스에서 키를 보거나 push하지 않게, 0.3.0). 수리 지시에는 시작 때의 환경을 유지하고, 회전·인계 지시는 요청의 `Env`로 새 세션을 띄운다. 리뷰어 세션은 `ReviewRequest.Env`로 띄운다
- 관련 REQ: REQ-016, REQ-042, REQ-043, REQ-046(알림, SEAM-10), REQ-048(원격 기본 OFF), REQ-050
- 구현: managedrun의 port(`engine.Workspace`, `engine.Worker`, `engine.Reviewer`, `gitx.Runner`), AO adapter(SEAM-01~SEAM-12)
