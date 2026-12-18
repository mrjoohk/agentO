# UF·IF 커버리지 검토 — managedrun 0.1

문서 버전: 0.3.1  
작성일: 2026-10-29 (KST)  
개정일: 2026-10-30, 2026-12-17, 2026-12-18 (KST)  
입력: `requirements.md`(REQ-001~050), `if_list.md`(IF-01~19), `uf.md`(UF-01~37), `managedrun/` 코드와 시험, 독립 리뷰 2건과 그 수정에 대한 집중 리뷰(6절)  
관련 문서: `evaluation_plan.md`(수용 시험 대응)

0.3.0(2026-12-17): 2·3절의 상태와 비고, 4절의 시험 수, 7절을 그날의 코드에 맞췄다(CL-143). 5·6절은 0.1·0.2 때의 기록이라 그대로 둔다. 수용 시험마다의 지금 상태는 `evaluation_plan.md` 4절이 정본이고, 이 문서의 REQ 상태는 그 표와 코드에서 다시 매겼다.

## 1. 방법

1. REQ → IF는 `if_list.md`의 '관련 REQ', REQ → UF는 `uf.md`의 '연결'에서 뽑았다(스크립트로 추출).
2. UF → 시험은 `uf.md`의 '시험' 칸이다. 문서에 적힌 시험 이름과 코드의 `func Test…`를 스크립트로 양방향 대조했다: 문서의 이름은 모두 코드에 있고, 코드의 시험 함수 245개(도우미 `TestHelperProcess` 제외)는 모두 어느 UF에 적혀 있다.
3. 문서에 적힌 패키지 함수 이름(`pkg.Func`)도 코드의 공개 이름과 대조했다.
4. 상태는 '이 버전의 managedrun이 요구를 만족하는가'로 매겼다. 시험은 Linux에서 race 검사까지, 사용자 PC의 Windows에서 race 없이 전체를 실행했다(2026-10-30, `evaluation_plan.md` 6.1절).
5. 0.2.0: 구현을 모르는 리뷰어 두 명이 제어 로직과 git·이식성을 따로 검토했다. 그 수정(환경·push 차단)을 또 다른 리뷰어가 집중 검토했다. 찾은 결함마다 실패하는 시험을 먼저 만들고 고쳤다(6절). 고친 뒤 Linux에서 `go test -race`가 통과한다(시험 함수 245개 가운데 Windows 전용 1개는 Linux에서 빌드되지 않는다).
6. 0.3.0: 이 문서와 `uf.md`·`if_list.md`·`if_decomposition.md`에 적힌 시험 이름과 패키지 이름을 코드와 스크립트로 다시 대조했다. 이름은 모두 코드에 있다(이 문서의 시험 179개 가운데 AO 쪽 시험도 AO 저장소에 있다). 엔진 모듈의 시험 함수는 440개로 늘었고, 그 가운데 189개는 `uf.md`의 어느 UF에도 적혀 있지 않다(4절). 상태는 `evaluation_plan.md` 4절의 수용 시험과 코드로 다시 매겼다. race는 이번에 돌리지 못했다(이 PC에 C 컴파일러·WSL이 없다, CL-142).

상태 기호: **충족** = managedrun이 요구를 구현하고 시험이 수용 기준을 확인한다. **부분** = 일부만. **AO** = AO adapter 몫. **후속** = 이 버전에 없음.

## 2. REQ 커버리지

| REQ | 요약 | IF | UF | 대표 시험 | 상태 | 비고 |
|---|---|---|---|---|---|---|
| REQ-001 | 계획 스키마 엄격 해석 | IF-03 | UF-03 | `TestParseExample`, `TestParseRejectsUnknownField`, `TestParseRejectsTrailingData` | 충족 | — |
| REQ-002 | 계획 구조 검사 | IF-03 | UF-04 | `TestLintCycle`, `TestLintDependencyKinds`, `TestLintLimits`, `TestUnapprovablePlan` | 충족 | — |
| REQ-003 | 요구 커버리지 | IF-01, IF-03 | UF-05 | `TestLintCoverage`, `TestLintRedundant` | 충족 | RequestPackage 전체 모델은 AO |
| REQ-004 | 범위·자원 검사 | IF-03 | UF-02, UF-06 | `TestOverlap`, `TestLintScopeOverlap`, `TestLintResourceUndeclared` | 충족 | — |
| REQ-005 | 정책 검사와 권고 | IF-03 | UF-07 | `TestLintPolicy`, `TestLintAdvisories` | 충족 | — |
| REQ-006 | 계획 승인 결박 | IF-01, IF-04 | UF-01, UF-08, UF-35 | `TestApprovePlanStale`, `TestDigestIgnoresFormatting`, `TestProposePlanAfterRequestRevision` | 충족 | 주체 인증은 AO 게이트웨이 |
| REQ-007 | 승인 없는 실행 거부 | IF-04, IF-05 | UF-35, UF-36 | `TestE2ENoApprovalNoDispatch` | 충족 | — |
| REQ-008 | 사실 기반 상태, 단일 기록 모듈 | IF-09, IF-18 | UF-09, UF-10 | `TestAppendOwnership`, `TestDeriveDeterministic`, `TestDeriveRoutingBetweenFacts` | 충족 | 기록 모듈 검사는 저장소가 `Module` 값을 보는 수준. 한 프로세스의 engine이 `fact.New`로 소유 모듈을 채운다 |
| REQ-009 | 허용 동작·차단 사유 | IF-18 | UF-11 | `TestDerivePhases`, `TestDeriveAllowedActions`, `TestE2EAbandonFinishesRun`, `TestReopenRefusedAfterApproveOrCancel` | 충족 | Run 보류·미결 효과에도 해제 명령을 표시. 포기 태스크의 재오픈, '모두 포기' 대기 이유, 적용 중 재오픈 제외(6절 C7·C10) |
| REQ-010 | Ready 도출 | IF-05, IF-12 | UF-10, UF-12 | `TestDeriveDependencyKinds`, `TestE2EParallelAndDependent` | 충족 | — |
| REQ-011 | 선택 순서·동시성 상한 | IF-05 | UF-12 | `TestSelectPriority`, `TestSelectCapacity`, `TestSelectAccountLimit` | 충족 | 실제 동시 실행은 `TurnPoller` worker(AO 세션)로 한다(B16, CL-57). 실제 daemon·Codex worker로 두 turn이 겹침(AT03) |
| REQ-012 | 취소와 임계 효과 | IF-04 | UF-35, UF-36 | `TestE2ECancel`, `TestE2ECancelBeforeApply`, `TestE2ECancelAfterApplyCrash` | 충족 | 취소는 작업 공간을 지우지 않는다. 정리는 끝난 Run의 `cleanup_run`(B19, AT20). 도는 검증 검사는 취소 때 바로 멈춘다(CL-128) |
| REQ-013 | EffectRecord와 재조정 | IF-05, IF-16 | UF-14 | `TestE2ECrashAfterWorkspaceCreate`, `TestE2ECrashDuringIntegrationReconciles`, `TestE2ECrashDuringApplyReconciles`, `TestE2ECrashAfterSnapshotRef`, `TestE2ECrashAfterRollbackRefMove`, `TestE2ECrashBeforeAttribution`, `TestE2EResolveEffectRetry` | 충족 | 두 사실 사이 장애의 후속을 사실에서 다시 계산(6절 C3~C5) |
| REQ-014 | 명령 receipt | IF-04 | UF-35, UF-37 | `TestApprovePlanReceipt`, `TestApprovePlanReceiptConflict`, `TestE2EGrantBudgetRetryGrantsOnce`, `TestCreateRunIdempotent`, `TestAnswerClarificationStaleRecordsNothing` | 충족 | 사실에 명령 ID를 담아 부분 실패 뒤 재시도도 1회(6절 C6). 사실과 receipt는 한 트랜잭션이 아니다: receipt를 잃은 명령을 다시 보내면 원장의 그 명령 ID의 사실로 성공을 돌려주고 receipt를 남긴다(CL-94) |
| REQ-015 | 정확한 기준 SHA 작업 공간 | IF-05 | UF-36 | `TestE2EParallelAndDependent`, `TestE2ECrashAfterWorkspaceCreate` | 충족 | 단독 구현(`GitWorkspaces`). AO 경로(SEAM-01·05)는 기준 SHA에 attempt 브랜치를 먼저 만들고(이미 있으면 같은 SHA인지 확인) 그 브랜치로 세션을 띄운다(B15a 세션 어댑터 `ensureBranch`, OQ-01의 방법). 실제 daemon·Codex worker 실측(B12)에서 쓰였다 |
| REQ-016 | worker 환경·push 차단 | IF-02, IF-05, IF-19 | UF-15, UF-16 | `TestPushBlockedEndToEnd`, `TestPushBlockBeatsUserPushInsteadOf`, `TestCheckPushBlockedFindsChanges`, `TestCheckPushBlockedOddRemotes`, `TestCredentialHelpersReset`, `TestPreflightRedactsAndDigests`, `TestPreflightWatchesPrograms`, `TestWorkerEnvBlanksSecrets`, `TestSafeArgsReachChildGit`, `TestE2EPushGuardBypassHolds`, `TestE2EPushGuardKeepsCredentialsOut`, `TestE2EGuardHoldsOnAddedProgramsAndRules`, `TestE2ESessionsGetManagedEnvironment`, `TestE2ERestartAfterStartKeepsWorker`, `TestE2EStartHoldsWhenRuleBeatsPushBlock`, `TestE2EChecksGetManagedEnvironment`, `TestExecRunnerIgnoresWorkerHooks` | 충족 | 검증 명령·관리 실행의 git에도 적용(6절 G5·G13). git credential helper 초기화(초안 §8.4, 구현에서 빠져 있던 것을 추가). 새 세션(회전·인계·리뷰어)마다 환경·확인·기준, 감시 대상 설정·attributes·hook이 더해지면 보류, retry는 세션 회전(6.3절 R1~R4·R7, CL-47). turn 안의 설정 변경 + 즉시 push, `-c`·`send-pack`·SSH 키·`gh` keyring 경로는 감지만 하거나 막지 못함(CL-44, OQ-08). Windows 실측 B00 |
| REQ-017 | 후보 고정 | IF-06 | UF-17 | `TestFreezeCommittedAndUncommitted`, `TestFreezeExcludesAndKeepsWorkerState`, `TestFreezeRmCachedIsScanned`, `TestFreezeFileDirectorySwap`, `TestFreezeAutoCRLF`, `TestE2ESingleTaskToApply`(gc 뒤 증거), `TestE2ECrashAfterSnapshotRef` | 충족 | 게이트가 읽은 바이트만 후보에(6절 G1) |
| REQ-018 | 범위 게이트 | IF-06 | UF-02, UF-18 | `TestEvaluateScope`, `TestE2EGateScopeAndSecret`, `TestE2EScopeExtensionApproved` | 충족 | 범위 확장 승인(D11) 포함 |
| REQ-019 | 무결성 게이트 | IF-06, IF-07 | UF-18, UF-20, UF-21 | `TestEvaluateProtected`, `TestEvaluateSkipMarkers`, `TestEvaluateCRLFNotAdded`, `TestEvaluateUnscanned`, `TestRunCountDecrease` | 충족 | CRLF 작업 트리에서 기존 줄을 추가로 보지 않음(6절 G3). E2E는 비밀 경로만 |
| REQ-020 | 비밀·대용량·빌드 출력 | IF-06 | UF-17, UF-18 | `TestEvaluateSecrets`, `TestEvaluateExclusions`, `TestEvaluateUTF16Scanned`, `TestEvaluateBinarySecret`, `TestFreezeSecretBlocks`, `TestFreezeUnreadLargeFile` | 충족 | 읽지 못한 큰 파일은 막음, UTF-16·이진도 검사(6절 G2). clean filter가 바꾼 결과는 검사하지 않음(7절) |
| REQ-021 | 실제 명령 실행과 결박 | IF-07, IF-09 | UF-21 | `TestRunPassFail`, `TestRunTimeoutKillsProcess`, `TestRunExitCodeWithPassingReport`, `TestRunBackgroundChild`, `TestRunCancelledByCaller`, `TestE2ERepairThenAdopt` | 충족 | 실패 종료는 JUnit과 무관하게 판정에 반영(6절 G4). Windows는 검사마다 Job Object(2026-11-19, 6.39), 검사는 Job에 들어간 뒤에야 돈다(2026-12-17, CL-140). worker 세션 프로세스는 AO 몫(AT19 부분) |
| REQ-022 | 기준선 차이 판정 | IF-07 | UF-19~21 | `TestCompare`, `TestRunBaselineDiff`, `TestE2EPreexistingFailureIsNotTaskFailure` | 충족 | 기준선은 계획 승인 전에 돌고 승인 화면의 근거 구역에 기존 실패가 보인다(CL-87, AT37) |
| REQ-023 | 불안정 시험 | IF-07 | UF-21 | `TestRunFlakyRequiredBlocked`, `TestRunFlakyQuarantined`, `TestRunFlakyNextToPreexisting`, `TestFlaky` | 충족 | 재실행을 첫 실행과 비교(6절 G4) |
| REQ-024 | 검증 재사용 | IF-07 | UF-22 | `TestRunReuse`, `TestE2ESingleTaskToApply` | 충족 | — |
| REQ-025 | 리뷰 입력·triage·사후 무결성 | IF-08 | UF-23 | `TestTriageMisquote`, `TestTriageReviewerPaths`, `TestCheckIntegrity`, `TestE2EReviewFindingRepair`, `TestE2EReviewerTamperInvalidates` | 충족 | 리뷰어 경로 정리(6절 G9) |
| REQ-026 | 이의 | IF-08 | UF-23 | `TestDisputeLifecycle` | 충족 | 보고의 `contract_concerns` → F-DISPUTE → 그 지적만 재리뷰 1회, 유지되면 최종 패키지의 `unresolved_disputes`(AT60, 2026-11-16) |
| REQ-027 | 실패 분류와 경로 | IF-10 | UF-24, UF-25 | `TestClassifyTable`, `TestDecideTable`, `TestE2EContractDefectReopensProducer` | 충족 | F-MERGE: 처음 통합(append)의 충돌은 새 attempt가 푼다(CL-104). 재작업 항목의 교체 충돌과 대상 이동 뒤 재구성 충돌은 보류 |
| REQ-028 | 실패 서명·반복 보류 | IF-10 | UF-25, UF-26 | `TestSignatureDiffersByTest`, `TestE2ESameSignatureHolds` | 충족 | — |
| REQ-029 | RepairBrief | IF-10 | UF-27 | `TestBriefDeterministic`, `TestBriefSizeCap`, `TestE2ERepairThenAdopt` | 충족 | — |
| REQ-030 | 입력 대기 세션 전송 보류 | IF-10 | UF-36 | `TestE2EDeferredRepairOnBlockedSession` | 충족 | 세션 상태 신호는 AO(SEAM-03) |
| REQ-031 | 사실에서 계산하는 예산 | IF-10 | UF-13 | `TestComputeSurvivesRestart`, `TestE2ERestartKeepsBudget`, `TestPlanningRounds`, `TestE2EQuotaPastResetDoesNotLoop` | 충족 | 시간 상한 집행, review 버킷 의미 정리(6절 C8·C10) |
| REQ-032 | BudgetGrant | IF-04 | UF-13, UF-35 | `TestGrantRaisesCap`, `TestGrantBudgetKeepsPlanDigest`, `TestE2EGrantBudgetRetryGrantsOnce` | 충족 | 예산 소진 보류만 푼다 |
| REQ-033 | 매니페스트·직렬 큐 | IF-02, IF-11 | UF-16, UF-29, UF-30 | `TestAppendTwoIndependent`, `TestTrailers`, `TestE2EParallelAndDependent` | 충족 | — |
| REQ-034 | 통합 실패 귀속·재구성 | IF-12 | UF-30, UF-36 | `TestRemoveRebuilds`, `TestE2EIntegrationAttribution`, `TestE2EReplaceFailureRollsBack`, `TestE2EIntegrationBlockedRetry`, `TestE2ECrashBeforeAttribution` | 충족 | 바뀐 태스크 귀속, B0 비교, v−1 되돌림, blocked 재검증(6절 C1~C3) |
| REQ-035 | 하류 시작 기준점 | IF-12 | UF-12 | `TestSelectBaseIsTip`, `TestE2EParallelAndDependent` | 충족 | — |
| REQ-036 | ref 무결성 감시 | IF-11 | UF-31 | `TestCheckRefs`, `TestE2ERefTamperHolds`, `TestE2ECrashAfterRollbackRefMove` | 충족 | 기록 전 장애로 남은 ref 이동은 허용 |
| REQ-037 | 재오픈과 계약 digest | IF-12 | UF-30, UF-32 | `TestContractDigest`, `TestE2EReopenContract`, `TestE2EReopenWithoutContractChange` | 충족 | code 의존 소비자의 stale은 통합 검증으로만 |
| REQ-038 | 최종 패키지·위험 요약 | IF-13 | UF-33 | `TestBuildDeterministic`, `TestRenderShowsNone`, `TestE2EAbandonFinishesRun` | 충족 | '포기한 태스크(미전달 요구)' 추가. 모든 위험 종류를 한 Run에 담는 E2E는 없음 |
| REQ-039 | 적용 승인 결박 | IF-13 | UF-35 | `TestApproveApplyIgnoresUnrelatedFacts`, `TestApproveApplyBeforePackage` | 충족 | — |
| REQ-040 | 적용 모드·사전·사후 점검 | IF-13 | UF-34 | `TestApplyA1`~`A3`, `TestApplyDirtyOverlap`, `TestApplyIgnoredFileInTheWay`, `TestApplyGlobLikePaths`, `TestE2EApplyDirtyOverlapThenA3`, `TestE2EAutoCRLFRepository` | 충족 | 무시 파일 보호, pathspec 없는 사후 대조(6절 G7·G8). Windows 잠금 탐침 실측 B00 |
| REQ-041 | 오래된 승인 거부 | IF-13 | UF-34, UF-35 | `TestE2EStaleApplyTarget`, `TestE2EStaleApplyIsRetryable`, `TestE2ERebase*` | 충족 | 대상 이동 뒤 재구성·재검증(§8.5)은 2026-11-20에 넣었다(evaluation_plan 6.42) |
| REQ-042 | 단일 prompter | IF-19 | — | — | 부분 | AO patch로 넣음(SEAM-03: `sendOnce` 억제, 자동 리뷰·주입 끄기, 엔진 표시 없는 입력 거부). AO 시험 통과, 실제 daemon·CLI로는 미확인(AT47) |
| REQ-043 | 비관리 활동 탐지 | IF-19 | — | — | 부분 | 열린 Run에 비관리 세션·대상 브랜치 직접 commit을 경고로 남기고 최종 패키지·화면에 보인다(CL-92, AT49). 실제 관리 밖 세션의 경고는 미확인 |
| REQ-044 | 프로젝트 동시성 | IF-04 | UF-35 | `TestCreateRunTargetBusy`, `TestTargetBusyNamesActiveRun` | 충족 | `CreateRunInput.Queue`면 줄을 서고 만든 순서대로 차례가 온다, 없으면 `TargetBusyError{ActiveRun}`(CL-91, AT63, 실제 daemon 6.29) |
| REQ-045 | 계정 회로·인계 결정 | IF-15 | UF-11, UF-25, UF-28 | `TestDecideHandoff`, `TestDecideQuotaRepeatHolds`, `TestE2EQuotaWaitsAndResumes`, `TestE2EQuotaPastResetDoesNotLoop`, `TestE2EContextRotates` | 충족 | 회로·새 배정 중지·재개·반복 보류에 더해 다른 binding으로의 인계와 태스크별 인계 결정 사실(`RouteDecided`의 대상·이유)이 있다(CL-84, AT16·AT52). 인계 뒤 새 세션의 체크포인트 재개는 실측 전(AT53) |
| REQ-046 | 결정 요청 알림 | IF-19 | — | — | 부분 | Run 단위 결정 알림(B16, CL-60), 세션 없는 결정 알림(b51, CL-118), 계획 요청의 질문 알림(b60, CL-133), 변경 스트림(b59, CL-132), 답을 기다리는 worker 요청 표시(b65, CL-138). 입력 대기 시간 산정과 실제 앱의 알림 확인은 남음(AT51) |
| REQ-047 | replay 없는 재연결 | IF-18 | UF-09 | `TestListAfter`, `TestDeriveDeterministic` | 충족 | seq 이후 조회와 snapshot·receipt만으로 복원, 앞선 cursor는 reset(AT65·AT29). 실제 인증 listener를 통한 단절·재접속은 미실행 |
| REQ-048 | 원격 기본 OFF | IF-19 | — | — | 부분 | 관리 실행 경로는 소유자 grant 없이 원격 호출자에게 모두 거부, 원격 승인은 불가(B11, CL-79~83, AT27 통과). listener·tunnel이 자동으로 열리지 않는 것은 AO의 기존 보장이고 시험하지 않음(AT26) |
| REQ-049 | 메모리 노후화 | IF-17 | — | — | 후속 | P1(B14, AT75) |
| REQ-050 | 기존 AO 동작 보존 | IF-19 | — | — | 부분 | 관리 실행이 건드린 AO 패키지의 기존 시험 전체가 최종 트리에서 통과(6.70). 나머지 AO 패키지와 실제 단일 작업·PR 흐름은 미확인(AT36) |

집계(위 표에서 센 값):

| 상태 | 개수 | REQ |
|---|---|---|
| 충족 | 39 | 001~014, 016~025, 027~041 |
| 부분 | 5 | 015, 026, 044~045, 047 |
| AO | 5 | 042~043, 046, 048, 050 |
| 후속 | 1 | 049 |
| 합계 | 50 | |

## 3. IF 커버리지

| IF | 경계 | 구현 | UF | 상태 |
|---|---|---|---|---|
| IF-01 | 접수 → 계획 | 요구 ID·revision(`plan.Requirements`, `ReviseRequest`), 계획 에이전트의 요청(`planner.Request`, B18) | UF-05 | 충족(요청 화면과 계획 요청 경로는 AO) |
| IF-02 | 사전 점검 → 계획 | `gitx.CheckVersion`, `envguard.RunPreflight`, `envguard.CheckPushBlocked`, 계획 에이전트 brief(`planner.Brief`, B18) | UF-15, UF-16 | 충족 |
| IF-03 | 계획 → 검증 | `plan.Parse`, `Lint`, `Digest` | UF-02~08 | 충족 |
| IF-04 | 명령 → Run 제어 | `engine` 명령 전부, receipt | UF-35, UF-37 | 충족 |
| IF-05 | 배정 → 작업 공간·worker | `sched.Select`, `engine.start`, port `Workspace`·`Worker`, AO 세션 어댑터(B15a) | UF-12, UF-14, UF-15, UF-36 | 충족 |
| IF-06 | worker → 후보 고정 | push 차단 재확인, `gitx.FreezeCandidate`(게이트가 읽은 바이트), `gate.Evaluate`, 계약 결함 보고 | UF-15, UF-17, UF-18 | 충족 |
| IF-07 | 후보 → 검증 | `validate.Runner` | UF-19~22 | 충족 |
| IF-08 | 후보·검증 → 리뷰 | port `Reviewer`(AO 세션·CLI 리뷰어 `clireview`), `review.Triage`, `CheckIntegrity`, 이의 재리뷰(F-DISPUTE) | UF-23 | 충족(이의·재심 연결: AT60) |
| IF-09 | 게이트 결과 → 채택 | `engine.adopt` | UF-36 | 충족 |
| IF-10 | 실패 → 라우터 → worker | `router`, `engine.route`·`sendRepair` | UF-24~27 | 충족 |
| IF-11 | 채택 → 통합 | `manifest.Integrator`, `engine.integrate`, 통합 충돌 해결 attempt(CL-104) | UF-29~31 | 충족(처음 통합의 충돌만 해결 worker. 교체·재구성 충돌은 보류) |
| IF-12 | 통합 → 하류 기준점 | `fact.Derive`, `sched.Select`, `engine.settleIntegration`(귀속·되돌림) | UF-10, UF-12, UF-30, UF-32, UF-36 | 충족 |
| IF-13 | 통합 → 승인 → 적용 | `finalpkg`, `ApproveApply`, `apply.Applier` | UF-33~35 | 충족 |
| IF-14 | 변경 요청 → 계획 이행 | 승인 전 `ProposePlan`, 승인된 Run의 이행 제안·미리보기·안전 지점·`PlanMigrated`(AT45, CL-97~103), 계획 에이전트의 이행안(b63, CL-136) | — | 충족(실제 계획 에이전트의 이행안은 실측 전) |
| IF-15 | provider 신호 → 한도·인계 | 회로, `resumeAfterQuota`, `router.DecideHandoff`와 인계 실행(CL-84) | UF-11, UF-28 | 충족(실제 한도에서의 인계는 실측 전) |
| IF-16 | 효과 ↔ 재조정기 | `effect`, `engine.reconcile`, `ResolveEffect` | UF-14 | 충족 |
| IF-17 | 메모리 | 없음 | — | 후속(P1, B14) |
| IF-18 | 원장 → 투영 | `fact.Derive`, `Store.List(after)` | UF-09~11 | 충족 |
| IF-19 | 관리 실행 ↔ AO | AO 쪽 `managedrunsession`(Workspace·Worker·EnvOverlay, B15a), 리뷰어·회전(B15b), daemon 연결·API·화면(B16, B10) | UF-36 | 충족(Claude worker의 ACP 실행은 미확인) |

## 4. UF → 시험

0.2.0(2026-10-30) 때는 모든 UF에 시험이 있고, 코드의 시험 함수 245개가 모두 어느 UF에 배정됐다. UF-37(receipt 저장소)은 UF-35의 명령 시험이 함께 확인한다. UF별 시험 이름은 `uf.md`에 있다. 한 시험이 여러 UF에 적히기도 해서 아래 합은 245보다 크다. 아래 첫 표는 그때의 수다.

| 묶음 | UF | `uf.md`에 적힌 단위 시험 수 | `uf.md`에 적힌 engine 시험 수 |
|---|---|---|---|
| 기반 | UF-01, UF-02 | 9 | 0 |
| 계획 | UF-03~08 | 24 | 0 |
| 사실·도출·선택·예산 | UF-09~13 | 26 | 1 |
| 부작용·환경 | UF-14~16 | 26 | 17 |
| 후보·게이트 | UF-17, UF-18 | 21 | 0 |
| 검증 | UF-19~22 | 21 | 0 |
| 리뷰 | UF-23 | 8 | 2 |
| 라우팅 | UF-24~28 | 12 | 0 |
| 통합 | UF-29~32 | 15 | 2 |
| 최종·적용 | UF-33, UF-34 | 14 | 0 |
| Run 제어 | UF-35~37 | 2 | 69 |

engine 시험(E2E·명령)은 주로 UF-35·UF-36에 모아 적었고, 특정 규칙을 확인하는 것은 그 UF에도 적었다(예: `TestE2EPushGuardBypassHolds`는 UF-15와 UF-36). 실제로는 여러 UF를 함께 지난다(예: `TestE2EIntegrationAttribution`은 UF-21, UF-25, UF-30을 함께 확인한다).

0.3.0(2026-12-17): 엔진 모듈의 시험 함수는 440개다(도우미 `TestHelperProcess` 제외). `uf.md`에 적힌 시험 251개는 모두 코드에 있지만, 그 뒤에 더한 189개는 어느 UF에도 적혀 있지 않다. UF 설계(`uf.md`)를 늘린 것이 아니라 B 단계(AO 연결, 계획 에이전트, host 게이트, 계획 이행, 정리, 비동기 검증 등)에서 더한 기능의 시험이라서다. 그 기능과 시험의 대응은 `evaluation_plan.md` 4절(수용 시험)과 6.x(단계별 확인)에 있다. `semeval`은 P0 밖 트랙(의미 평가기)이다.

| 패키지 | 시험 함수 | `uf.md`에 적힌 것 | 적히지 않은 것 |
|---|---|---|---|
| `apply` | 12 | 12 | 0 |
| `budget` | 5 | 5 | 0 |
| `clireview` | 4 | 0 | 4 |
| `digest` | 5 | 5 | 0 |
| `effect` | 8 | 7 | 1 |
| `engine` | 174 | 79 | 95 |
| `envguard` | 11 | 11 | 0 |
| `fact` | 16 | 15 | 1 |
| `finalpkg` | 3 | 2 | 1 |
| `gate` | 12 | 10 | 2 |
| `gitx` | 32 | 29 | 3 |
| `guidance` | 3 | 0 | 3 |
| `hostcap` | 3 | 0 | 3 |
| `manifest` | 7 | 7 | 0 |
| `pathglob` | 4 | 4 | 0 |
| `plan` | 28 | 24 | 4 |
| `planner` | 5 | 1 | 4 |
| `review` | 12 | 6 | 6 |
| `router` | 14 | 12 | 2 |
| `sched` | 5 | 5 | 0 |
| `semeval` | 42 | 0 | 42 |
| `semeval/evalset` | 5 | 0 | 5 |
| `storetest` | 2 | 2 | 0 |
| `testresult` | 6 | 6 | 0 |
| `validate` | 29 | 15 | 14 |
| 합계 | 447 | 257 | 190 |

2026-12-18(0.3.1)에 다시 셌다: CL-144가 engine 시험 2개를, CL-146(긴 경로·submodule·LFS)이 engine 시험 5개와 gitx 시험 1개를 더했고, CL-146의 6개를 `uf.md` 0.3.3의 UF-06·16·17에 적었다. `semeval`의 `TestMain`은 시험 함수가 아니어서 이번부터 세지 않는다(43 → 42). B 단계 시험을 UF에 배정하지 않는 것은 CL-143 그대로다(CL-147).

## 5. 구현 직후 자체 검토에서 찾아 고친 것 (0.1.0)

| # | 찾은 것 | 영향 | 조치 | 시험 |
|---|---|---|---|---|
| 1 | 승인 전 Run에 새 계획을 낼 방법이 없었다. 요청 revision이 바뀌면 Run이 draft에 갇혔다 | REQ-006 흐름이 끝나지 않음 | `ProposePlan` 명령 추가(계획 라운드 예산 소비) | `TestProposePlanAfterRequestRevision`, `TestProposePlanLimits` |
| 2 | 효과가 끝나고 사실 기록 전에 죽으면, 재시작 뒤 ref 무결성 검사가 그 ref 이동을 변조로 보고 Run을 보류했다 | AT54 재조정이 보류로 끝남 | 가장 최근 done ref 효과의 값은 허용(`effect.List`, `LatestDone`) | `TestE2ECrashDuringIntegrationReconciles` |
| 3 | 적용 전제가 거부(대상 이동·dirty·모드)되면 효과가 unknown으로 남았다 | 같은 승인 재시도 불가 | `effect.ErrNotDone`: 아무것도 바꾸기 전 거부는 not_done | `TestE2EStaleApplyIsRetryable` |
| 4 | 적용이 끝난 뒤 기록 전 장애가 나고 그 사이 취소가 오면, 대상은 바뀌었는데 Run이 cancelled로 끝났다 | REQ-012 위반 | 재조정 직후 끝난 적용을 먼저 기록 | `TestE2ECancelAfterApplyCrash`(수정 전 실패 확인) |
| 5 | 계약 결함 보고(`contract_concerns`)를 F-CONTRACT로 바꾸는 경로가 없었다 | AT42 불가 | 보고 형식에 구조를 정하고 신호로 연결 | `TestE2EContractDefectReopensProducer` |
| 6 | 범위 확장 승인(D11, P0) 명령이 없었다 | 확장 요청이 보류에서 끝남 | `ScopeExtensionApproved` 사실과 `ApproveScopeExtension` 명령, 게이트 범위·최종 패키지 반영 | `TestE2EScopeExtensionApproved` |
| 7 | 구독 한도 회로가 한 번 열리면 닫을 방법이 없었다 | 같은 계정 태스크가 영구 대기 | 재개 시각 경과 시 자동 재개, 소유자 retry가 회로를 닫음 | `TestE2EQuotaWaitsAndResumes`, `TestE2EOwnerResumesQuotaWait` |
| 8 | Run 보류·미결 효과 상태에서 허용 동작에 해제 명령이 없었다 | 클라이언트가 다음 동작을 모름 | `resolve_hold`, `resolve_effect` 표시 | `TestDeriveAllowedActions` |
| 9 | 한도 신호 때 `ProviderLimited`를 두 번 기록했다 | 사실 중복 | 신호를 받을 때 한 번만 | `TestE2EQuotaWaitsAndResumes` |
| 10 | 시간 초과 트리 종료와 잠금 탐침의 Windows 시험이 없었다(건너뛰기) | Windows에서 미검증 | Windows 전용 시험 추가(생존 판정·공유 위반) | `TestRunTimeoutKillsProcess`, `TestDefaultLockProbeSharingViolation` |
| 11 | 같은 대상의 두 번째 Run 오류가 활성 Run을 알려 주지 않았다 | 대기열 구현 불가 | `TargetBusyError{ActiveRun}` | `TestTargetBusyNamesActiveRun` |
| 12 | 문서의 이름·서명이 코드와 달랐다(`envguard.Preflight`, `Worker.Run/Start`, `sched.Select` 반환, `router.Decide` 인자, 리뷰 상태 OPEN 등) | 문서 신뢰도 | `uf.md`, `if_list.md`, `if_decomposition.md` 0.2.0 | 이름 대조 스크립트 |

## 6. 독립 리뷰에서 찾아 고친 것 (0.2.0)

구현 뒤, 구현에 참여하지 않은 리뷰어 두 명이 서로 모르게 코드를 검토했다. 리뷰어는 지적마다 실패하는 시험(복사본에서)이나 재현 절차를 붙였다. 아래 '시험'은 그 지적을 고친 뒤 원래 코드에서 실패하던 것을 확인한 회귀 시험이다. 결정한 규칙은 `clarification_log.md` CL-35~CL-46.

### 6.1 제어 로직(engine, fact, effect, budget, sched, router) — 10건

| # | 찾은 것 | 영향 | 조치 | 시험 |
|---|---|---|---|---|
| C1 | 통합 검증이 blocked(infra·flaky·기준선)로 Run을 보류한 뒤 `ResolveHold(retry)`를 해도 다시 검증하지 않았다 | Run이 '통합 중'으로 영구 정지(flaky 통합 검사로 정상 사용 중에도 발생) | Run 보류의 retry가 그 버전을 다시 검증하게 도출(`ValidatedVersion` −1) | `TestE2EIntegrationBlockedRetry` |
| C2 | Replace 뒤의 통합 실패를 '마지막 항목'에 귀속했고, 앞 통과 결과와 비교해 항목을 뺀 버전의 시험 수 감소를 무결성 실패로 봤다 | 바뀌지 않은 태스크가 비난받고 항목이 차례로 빠져 매니페스트가 비었다 | 그 버전이 바꾼 태스크에 귀속, B0 기준선과 비교, v−1로 되돌림 | `TestE2EReplaceFailureRollsBack` |
| C3 | 사실을 둘 이상 남기는 전이(통합 실패 → 귀속, 되돌림 ref 이동 → 재구성 사실, 계약 결함 경로 → 생산자 재오픈, 완료 보고 → 한도 사실, 통합 → stale 표시) 사이 장애가 재시작 뒤 이어지지 않았다 | Run이 이유 없이 멈추거나 `recovering`·`ref_tampered`에서 빠져나오지 못함 | 후속을 사실에서 다시 계산하는 단계로 분리(`settleIntegration`, `reopenWaitedProducers`), 한도 신호를 완료 보고에 합침, stale 표시를 ref 이동 앞으로 | `TestE2ECrashBeforeAttribution`, `TestE2ECrashAfterRollbackRefMove` |
| C4 | snapshot ref를 쓴 뒤 장애가 나면 다시 고정할 때 새 commit을 만들어(현재 시각) 사실과 ref가 달라졌다 | 채택된 snapshot이 gc로 사라질 수 있음(AT55 위반) | commit 시각 = turn을 닫은 보고의 시각, ref 효과가 done이면 그 commit을 씀(tree가 다르면 보류) | `TestE2ECrashAfterSnapshotRef` |
| C5 | `ResolveEffect`가 효과 저장소를 먼저 바꾸고 사실을 나중에 썼다 | 사실 기록이 실패하면 효과가 영구히 판정 불가 | 사실을 먼저 기록 | `TestE2EResolveEffectRetry` |
| C6 | 명령과 receipt가 원자적이지 않아, 부분 실패 뒤 같은 ID로 재시도하면 사실을 두 번 썼다 | `GrantBudget` 한 번에 예산이 두 번 늘어남, 오래된 답이 사실을 남김 | 사실에 명령 ID를 담고 재실행 때 건너뜀, 전제 검사를 기록 전에 | `TestE2EGrantBudgetRetryGrantsOnce`, `TestAnswerClarificationStaleRecordsNothing`, `TestCreateRunIdempotent` |
| C7 | 포기한 태스크가 Run을 끝낼 수 없게 막았고 대기 이유·허용 동작이 없었다 | Run이 끝나지 않음 | 포기 규칙 정의(CL-37): 통합 유지 또는 포기 표시·연쇄, 끝낼 수 있음, 위험 요약 표시, 재오픈 허용 | `TestE2EAbandonFinishesRun` |
| C8 | 지난 재개 시각의 한도 신호가 예산 없이 한도 대기 → 재개를 반복했다 | 300 Step에 수리 지시 60회 | 지난 재개 시각 버림, 같은 태스크의 F-QUOTA 경로 3회 연속이면 보류 | `TestE2EQuotaPastResetDoesNotLoop`, `TestDecideQuotaRepeatHolds` |
| C9 | 전이의 영구 오류(작업 트리 삭제 등)가 사실로 남지 않고 Step마다 반복됐다 | '진행 중'인데 아무 기록 없음 | 저장소 오류가 아니면 태스크·Run 보류(F-INFRA) | `TestE2EStepErrorHoldsTask` |
| C10 | 경미 항목: validation_minutes Run 상한·agent_minutes(수리 때) 미집행, review 버킷이 일반 리뷰까지 셈, `GrantBudget`이 아무 보류나 풂, 적용 중에도 reopen 표시, 취소된 Run에 `ReopenTask` 기록, 수리 지시의 요청 ID가 전송마다 고유하지 않음, 약한 시험 단언 | 상한이 의미 없음, 상태와 명령 불일치 | 상한 집행과 `budget_exhausted:<버킷>` 보류, review = 재리뷰만, 예산 보류만 해제, reopen 제외·거부, `RequestID` = `<attempt>:<seq>`, 단언 수정 | `TestReopenRefusedAfterApproveOrCancel`, `TestPlanningRounds`, `TestDeriveAllowedActions` |

리뷰어가 확인하고 맞다고 본 것: attempt 세대 차단(검증·리뷰의 snapshot 일치 포함), 단계 우선순위와 끝난 적용의 선기록, Append/Replace commit의 결정성, 작업 공간·worker 시작 효과와 예약 해제, 단일 사실 명령의 receipt 재생·충돌, `sched.Select`의 용량·계정·배타 자원·기준 SHA, router의 예산 확인과 stall 1회 규칙, `budget.Compute`의 1회 집계, 모든 명령과 Step을 덮는 mutex(경합 없음).

### 6.2 git·이식성(gitx, validate, apply, gate, review, envguard, testresult) — 13건과 경미 항목

| # | 찾은 것 | 영향 | 조치 | 시험 |
|---|---|---|---|---|
| G1 | 게이트가 검사한 바이트와 commit이 저장하는 바이트가 달랐다(`update-index --add`가 작업 트리를 다시 읽음) | `git rm --cached` 뒤의 비밀이 게이트 통과 후 후보에 들어감. Windows 대소문자 rename에서 두 파일이 다 들어감 | 검사한 바이트를 `hash-object --stdin --path`로 저장, 삭제는 `--force-remove` | `TestFreezeRmCachedIsScanned`, `TestFreezeIgnoredRemoval` |
| G2 | 읽기 상한(2 MiB)을 넘거나 UTF-16인 파일은 비밀 검사 없이 통과했다 | 3.4 MB 파일·UTF-16 파일 속 키 통과 | 상한 8 MiB, 넘으면 `unscanned`로 막음, UTF-16 풀어서 검사, 이진은 원시 바이트 검사 | `TestFreezeUnreadLargeFile`, `TestEvaluateUnscanned`, `TestEvaluateUTF16Scanned`, `TestEvaluateBinarySecret` |
| G3 | `core.autocrlf=true`(Git for Windows 기본)에서 모든 줄이 '추가된 줄'이 됐다 | 기존 skip 표식·가짜 키가 무결성 실패·비밀 차단으로 오판 | 줄 끝 `\r`을 떼고 비교 | `TestEvaluateCRLFNotAdded`, `TestFreezeAutoCRLF`, `TestE2EAutoCRLFRepository` |
| G4 | JUnit이 있으면 종료 코드를 무시했고, 기존 실패 옆의 flaky 회귀를 놓쳤고, 재실행이 여럿이면 마지막 두 번만 비교했다 | 커버리지 문턱·lint 실패가 통과로 | 실패 시험 없는 실패 종료 = required_failed, 첫 실행과 비교 | `TestRunExitCodeWithPassingReport`, `TestRunFlakyNextToPreexisting` |
| G5 | 검증이 worker가 쓴 시험을 원래 환경(키 포함)으로 돌렸고, worker가 설정한 fsmonitor hook·filter가 관리 실행 프로세스에서 키를 봤다 | 유료 API 과금 가능(초안 금지 조건), 키 노출 | 검증에 같은 overlay, 관리 실행 git은 hook·fsmonitor 끔·키 공백, 후보 고정은 worker 환경으로 | `TestE2EChecksGetManagedEnvironment`, `TestExecRunnerIgnoresWorkerHooks` |
| G6 | 종료 코드 0인 검사의 백그라운드 자식이 출력을 쥐면 ERROR(infra)가 됐고, 프로세스가 남았다 | 정상 통과가 blocked, Windows에서 파일 잠금 | `ErrWaitDelay` + 0 = PASS + 메모, POSIX는 검사 뒤 프로세스 그룹 종료 | `TestRunBackgroundChild` |
| G7 | A1이 사용자의 무시 파일을 말없이 덮었다 | 사용자 로컬 설정 소실, `Verified=true` | `--no-overwrite-ignore`, 결과가 더하는 경로의 기존 파일 사전 점검 | `TestApplyIgnoredFileInTheWay` |
| G8 | A1 사후 대조가 변경 경로를 pathspec으로 넘겼다 | `[id].tsx` 같은 이름이 glob으로 해석돼 대상 이동 뒤 실패, Windows 명령줄 길이 한도 | pathspec 없이 비교하고 Go에서 교집합 | `TestApplyGlobLikePaths` |
| G9 | 리뷰어가 준 경로(공백·줄바꿈·역슬래시)가 triage를 실패시키거나 정상 지적을 인용 불일치로 만들었다 | 리뷰 단계 실패 | 경로 정리와 검사, `cat-file --batch` missing 줄을 뒤에서 해석 | `TestTriageReviewerPaths`, `TestReadBlobsOddNames` |
| G10 | status 해석기가 X칸만 rename으로 봤다 | `add -N` 뒤 rename에서 A1 겹침 검사 누락 | X·Y 모두 확인 | `TestStatusWorktreeRename` |
| G11 | 파일↔디렉터리 교체가 후보 고정을 실패시켰다 | 고정 불가 | 삭제 먼저, `--index-info` | `TestFreezeFileDirectorySwap` |
| G12 | `WorktreeRemove`가 저장소 전체 `worktree prune`을 했다 | 잠시 안 보이는 사용자 work tree 등록 삭제 | prune 제거 | `TestWorktreeRemoveKeepsOthers` |
| G13 | turn 중에 worker가 넣은 pushurl, 사용자의 더 긴 `pushInsteadOf`가 push 차단을 이겼다. 초안 §8.4의 credential helper 초기화가 구현에 없었다(문서 대조에서 추가로 찾음) | 임의 push 가능(초안 금지 조건) | 원격 URL 전체 접두어 규칙, helper 초기화, 시작 전·turn 뒤 `remote get-url --push --all` 확인과 보류(기록에는 push 설정의 digest와 가린 줄만 — URL 속 토큰을 사실에 남기지 않음). 남는 우회는 문서화 | `TestPushBlockBeatsUserPushInsteadOf`, `TestCheckPushBlockedFindsChanges`, `TestCredentialHelpersReset`, `TestPreflightRedactsAndDigests`, `TestE2EPushGuardBypassHolds`, `TestE2EStartHoldsWhenRuleBeatsPushBlock`, `TestE2EPushGuardKeepsCredentialsOut` |
| G14 | 경미 항목: 기준 SHA와 같은 이름의 파일로 `diff`가 모호, 호출자 취소가 결과로 둔갑, 해석 실패 보고서를 말없이 건너뜀·windows-1252/UTF-16 보고서 불가, 기본 `**/bin/**` 제외, 상속된 `GIT_DIR` 등, Windows 잠금 탐침의 긴 경로·읽기 전용 오판, 긴 경로 설정, `--is-inside-work-tree` 출력 미확인 | 드문 실패·오판 | `--` 구분, 취소는 오류, 경고와 인코딩 지원, `bin/` 제거, 저장소 변수 제거, `GENERIC_READ`·`\\?\`, Windows `core.longpaths=true`, 출력 확인 | `TestFreezeFileNamedLikeBase`, `TestRunCancelledByCaller`, `TestRunUnparsedReportWarns`, `TestParseJUnitEncodings`, `TestExecRunnerDropsRepoVars`, `TestSafeArgsPerPlatform`, `TestDefaultLockProbeFreeAndMissing` |

리뷰어가 확인하고 맞다고 본 것: JCS 숫자 표기(무작위 double 20만 개를 Node `JSON.stringify`와 대조)와 문자열·키 순서, `pathglob.Overlap`(무작위 패턴 쌍 4만 개를 전수 탐색과 대조해 거짓 음성 없음), ref CAS의 zero ID(sha1·sha256), `merge-tree` 종료 코드와 `-z` 해석, patch-id(`--full-index`), 임시 index가 worker의 index·HEAD를 건드리지 않음, A2/A3 CAS와 '실패했지만 결과는 적용됨' 처리, BOM 있는 JUnit, Windows의 빈 `GIT_CONFIG_VALUE_n`과 대소문자 무시 환경 변수 덮어쓰기, `commit-tree`가 `commit.gpgSign`을 무시해 commit ID가 재현됨.

### 6.3 수정에 대한 집중 리뷰(envguard, gitx runner, engine의 시작·고정·리뷰, 보고서 읽기, JUnit) — 9건과 경미 항목

6.1·6.2의 수정 가운데 환경과 push 차단 코드를 또 다른 리뷰어가 집중 검토했다. 앞 방식(push 설정만 보고, 기록으로 worker의 차단을 다시 만들어 확인)을 감시 대상 설정의 줄 단위 기준으로 바꿨다(CL-47~CL-49).

| # | 찾은 것 | 영향 | 조치 | 시험 |
|---|---|---|---|---|
| R1 | worker가 공유 `.git`에 넣은 filter(`info/attributes` + `filter.*.smudge`)나 merge driver가 관리 실행 자신의 git(검증 checkout, 리뷰 worktree, 적용 merge, merge-tree)에서 push 차단 없이 돌았다. turn 뒤 확인은 이 키를 보지 않았다 | 세션 밖에서, 세션이 끝난 뒤에도 push 가능 | 관리 실행의 git에 일반 push 차단을 `-c`로(실행하는 프로그램에 넘어감), 프로그램 키·attributes·hook을 감시 대상에 넣고 더해지면 보류 | `TestSafeArgsReachChildGit`, `TestPreflightWatchesPrograms`, `TestE2EGuardHoldsOnAddedProgramsAndRules` |
| R2 | `CheckPushBlocked`가 원격 이름의 공백을 잘랐다(`" "`, `"origin "`) | 그 원격으로의 push가 확인을 통과 | 출력 그대로, `get-url -- <이름>`, 설정은 `-z`로 해석 | `TestCheckPushBlockedOddRemotes` |
| R3 | worker가 더한 `pushInsteadOf` 규칙과 옛 원격 파일(`.git/remotes`)을 turn 뒤 확인이 놓쳤다 | push가 기록된 원격 밖으로 | 규칙 추가는 보류, 옛 원격 파일을 감시하고 확인에 포함 | `TestCheckPushBlockedOddRemotes`, `TestE2EGuardHoldsOnAddedProgramsAndRules` |
| R4 | 컨텍스트 회전의 새 세션과 리뷰어 세션이 관리 환경 없이 시작됐다 | 리뷰어에게 provider 키(과금), push 가능 | 새 세션마다 환경·확인·기준(`sessionEnv`), `ReviewRequest.Env`, 리뷰 전후 비교 | `TestE2ESessionsGetManagedEnvironment` |
| R5 | 보고서 64 MiB 상한을 FIFO·`/dev/zero` 링크가 우회했다 | Step이 영구히 멈춤 | 일반 파일만, 막히지 않게 열고, `LimitReader` | `TestReadReportsOddFiles` |
| R6 | 원격 URL의 토큰이 검증 명령 환경(`GIT_CONFIG_VALUE_n`)에 들어가 로그 꼬리로 사실에 남을 수 있었다 | 비밀이 원장에 | 비밀번호 앞까지만 환경에(`EnvPrefix`) | `TestPreflightRedactsAndDigests`, `TestEnvPrefix` |
| R7 | 사용자 이름만 있는 URL(`ssh://git@…`)과 호스트의 `GIT_CONFIG_*`가 기록을 '불완전'으로 만들어, 소유자가 원격을 더해도 보류되고 retry로 풀리지 않았다 | 거짓 보류 | 기준을 줄 단위로, command scope 제외, 더해진 줄만 보고 일반 규칙이 막는 원격 url은 통과, retry는 세션 회전으로 새 기준 | `TestE2EAddedRemoteBlockedByGenericRules`, `TestE2EPushGuardBypassHolds` |
| R8 | 시작 효과 뒤 사실 전에 멈추면, 재시작의 시작 전 확인이 실패해 두 번째 worker를 띄우고 첫 worker를 버릴 수 있었다 | worker 고아 | done 시작 효과는 그 기준으로 바로 기록 | `TestE2ERestartAfterStartKeepsWorker` |
| R9 | BOM과 다른 인코딩 선언이 함께 있으면 두 번 변환했다 | 시험 이름 깨짐 | BOM이 이기면 선언은 무시 | `TestParseJUnitEncodings` |
| R10 | 경미: `GIT_CONFIG_PARAMETERS`의 helper가 초기화 뒤에 읽혀 살아남음, 기준 없는 세션은 확인을 건너뜀, Windows `core.hooksPath=NUL`이 상대 경로, POSIX 잠금 탐침이 링크를 따라가고 FIFO에서 멈추며 immutable 파일을 놓침, pushurl용 `insteadOf`가 접두어라 비슷한 URL의 fetch도 막음 | 드문 우회·멈춤 | 비우기와 `Verify`, 기준 없으면 보류, 있을 수 없는 hook 경로, 탐침 재작성, 마지막 것은 문서화(UF-15 규칙 3) | `TestVerify`, `TestSafeArgsPerPlatform`, `TestDefaultLockProbeFIFO`, `TestDefaultLockProbeFreeAndMissing` |

리뷰어가 확인하고 맞다고 본 것: 대소문자 무시 공백 처리와 호스트 `GIT_CONFIG_COUNT` 뒤에 잇기, 정확한 URL 규칙이 짧은 사용자 규칙을 이기고 동률은 시작에서 보류되는 것, `credential.helper=`가 설정 파일의 일반·URL별 helper를 모두 비우는 것, 원격 이름의 점·대소문자, `Redact`의 `@`·IPv6·`%40`·`url.<base>` 처리, 재시작 뒤 저장된 기준 재사용, `SafeArgs`가 worktree add·checkout·merge·hash-object를 깨지 않는 것, JUnit UTF-16 경계(홀수 길이, 외톨이 대리 문자) 2만 개 무작위 입력에서 panic 없음.

### 6.4 B01(AO SQLite 저장소)에 대한 독립 리뷰 — 결함 없음, 위험 2건·계약 빈틈 5가지

리뷰어가 AO 쪽 마이그레이션·질의·저장소·시험과 `storetest`를 검토하고, 사본에서 시험을 만들어 확인했다. 엔진이 관찰할 수 있는 결함은 없었다.

| # | 찾은 것 | 조치 | 시험 |
|---|---|---|---|
| S1 | SQLite `json_valid`(중첩 깊이 1000)가 `encoding/json`(10000)보다 엄격해, 깊은 payload가 `fact.ErrInvalidFact`가 아닌 CHECK 오류로 거부됐다 | CHECK 위반을 `fact.ErrInvalidFact`로 감쌈 | `TestManagedRunFactTooDeepIsInvalid`(AO) |
| S2 | 메모리 저장소가 다른 키가 가진 명시 ID로 Begin하면 기존 기록을 덮어썼다(참조 구현의 버그). SQLite는 일반 UNIQUE 오류 | 두 저장소 모두 명시 ID 충돌은 거부, 생성 ID는 쓰인 번호를 건너뜀 | `storetest` `BeginRecordsIntent`, `GeneratedIDsSkipExplicitOnes`(고치기 전 코드에서 실패 확인) |
| S3 | 엔진 시나리오의 재시작이 DB를 다시 열지 않았다 | `Stores.Reopen`: AO 시험은 DB를 닫고 디스크에서 다시 연다. 실행 도중과 적용 승인 전 두 번 | `TestManagedRunEngineOnSQLite`(AO), `TestMemStoresRunEngine` |
| S4 | 계약에 같은 키의 동시 Begin, ID 순서와 생성 순서의 구분, 재시도 뒤 종류·Run·키 유지, Complete·Pending·List 결과의 UTC가 없었다 | 계약에 추가 | `storetest` `ConcurrentBeginSameKey`, `PendingAndList`, `RetryAfterNotDone`, `CompleteAndGet` |
| S5 | AO `cloud` 모듈은 작업 공간 밖에서 빌드하므로, managedrun을 쓰는 backend로 고정을 옮기면 managedrun을 받지 못한다 | 문서화(README 7절) | — |

리뷰어가 확인하고 맞다고 본 것: seq 단조 증가와 재시작 뒤 유지, payload 바이트 보존(잘못된 UTF-8 포함), TIMESTAMP 왕복의 나노초·UTC, Begin·재시도·순서, 영수증 교체·충돌, `errors.Is`, 읽기 풀이 쓰기 직후 값을 봄(WAL), goose Down·Up, 마이그레이션 원장, 임시 생성 코드와 질의의 일치, `GOWORK=off` 빌드에서 `../managedrun` 해석, Docker·CI 연결. Meta 빈 맵이 SQLite에서 nil로 오는 차이와 receipt Result가 JSON이 아니면 SQLite만 거부하는 차이는 엔진이 관찰하지 않는다(엔진은 `json.Marshal` 결과만 쓴다).

### 6.5 B15a(AO 세션 port)에 대한 독립 리뷰 — 높음 2건, 중간 6건, 낮음 3건

리뷰어가 AO 쪽 adapter·핵심 연결 지점과 managedrun의 port 계약을 검토하고, 엔진을 직접 돌려 두 건을 재현했다. 지적과 조치 전체는 `b15_session_port_design.md` 7절, 결정은 `clarification_log.md` CL-50~52.

| # | 찾은 것 | 조치 | 시험 |
|---|---|---|---|
| P1 | (높음) 세션이 Create에서 생기므로 거부·미전송 시작이 '시작됨'으로 재조정되고 대기가 끝나지 않았다(재현) | `engine.RequestWorker.Delivered`로 판단, 같은 Attempt가 다시 보냄 | `TestE2ERequestWorkerStartAndWait`(거부·전달 전 장애) |
| P2 | (높음) AO 동기 spawn은 경로를 기록하기 전에 환경을 만들어, 작업 트리를 읽는 overlay가 모든 관리 세션을 '불완전'으로 표시하고 지시를 거부했다 | overlay가 작업 트리·설정을 읽지 않고 `GIT_ALLOW_PROTOCOL`로 전송을 모두 막음, 전송 거부 제거 | `TestOverlay`, `TestManagedEnvRefusesTransports`, `TestEngineRunsOnAOSessions`(가짜 AO가 실제 순서) |
| P3 | 완료 보고 해석이 다른 JSON 안의 객체를 보고로 읽었다(재현) | 최상위 객체만 | `TestParseCompletionReport` |
| P4 | 재시작 뒤 대기가 최신 turn(사람이 친 turn일 수 있음)을 읽었다 | 요청 ID로만 대기(`TaskView.TurnRequest`, `RepairSent.RequestID`) | `TestWaitReadsReportAndQuota`, `TestE2ERequestWorkerStartAndWait` |
| P5 | 경로 없는 작업 공간 효과의 재조정이 Attempt를 버리고 세션을 남겼다 | 재조정 때 `Path`를 다시 물음 | `TestE2EWorkspacePathFromCreate`(Create 안의 장애) |
| P6 | overlay 표시가 재시작에 사라지고 배경 작업에 덮였다 | 표시를 없앰(결정적 overlay) | `TestOverlay` |
| P7 | 대기가 세션 종료를 보지 않았다, `sendOnce` 억제가 읽기 오류에 열렸다, 브랜치 경합·worker commit 뒤 재생성 거부 | 각각 고침 | `TestWaitReadsReportAndQuota`, `TestSendOnceFailsClosedOnUnreadableSession`, `TestCreateAndSend` |

리뷰어가 확인하고 맞다고 본 것: overlay의 키 공백이 `processenv.Merge` 뒤에도 남음, `UpdateRef` CAS, `seedRecord`의 자동 입력 끄기, `AutoReview`가 `seedRecord`에서만 읽힘, Windows 키 표기 유지.

## 7. 남은 빈틈

0.2.0 때 남은 빈틈이다. 마지막 칸은 0.3.0(2026-12-17)의 상태로 고쳤다: 닫힌 것은 "충족"과 그 근거, 남은 것은 담당이나 이유.

| 빈틈 | 관련 | 담당 단계 |
|---|---|---|
| 이의·재심 흐름의 engine 명령 | REQ-026, AT60 | 충족(2026-11-16, F-DISPUTE 재리뷰, AT60) |
| 다른 binding 인계 실행과 인계 결정 사실 | REQ-045, AT16, AT52 | 충족(2026-11-19, CL-84, AT16·AT52). 실제 한도에서의 인계는 실측 전 |
| 통합 충돌 해결 worker | REQ-027(F-MERGE) | 처음 통합(append)의 충돌은 충족(2026-11-28, CL-104). 재작업 항목의 교체 충돌과 대상 이동 뒤 재구성 충돌은 보류(설계가 먼저) |
| 계획 이행(승인 뒤 새 계획 버전) | IF-14, AT45 | 충족(2026-11-28, b44, CL-97~103, AT45). 계획 에이전트의 이행안(2026-12-16, b63, CL-136) |
| 대상 이동 뒤 매니페스트 rebase·재검증 | REQ-041, §8.5 | 충족(2026-11-20, 시험: `TestE2EStaleApplyTarget`, `TestE2ERebase*`). 실제 daemon 미확인, 충돌 해결 worker와 §8.6 선택적 동기화 지점은 없음 |
| 프로젝트 대기열 | REQ-044, AT63 | 충족(엔진 `CreateRunInput.Queue`, CL-91, AT63, 실제 daemon 6.29) |
| code 의존 소비자 stale | REQ-037 | 후속(규칙 추가: README 7절) |
| 취소 뒤 작업 공간 정리 | AT20 | 충족(B19 `cleanup_run`, CL-119·CL-126, AT20) |
| 경로 NFC 정규화 | 초안 §10.4 | 후속 |
| 기준선을 계획 화면에 표시(승인 전 기준선) | AT37 | 충족(CL-87, AT37) |
| 실제 동시 worker 실행 | AT03 | 충족(`TurnPoller`, CL-57, 실제 daemon·Codex worker: B12 2차, AT03) |
| Windows에서 검사가 끝난 뒤 남은 자식 프로세스 정리(Job Object) | REQ-021, AT19 | 충족(2026-11-19, 6.39). 시작 직후 띄운 자식도 Job 안(2026-12-17, CL-140). worker 세션 프로세스는 AO 몫(AT19 부분) |
| push 차단의 남은 우회: turn 안의 설정 변경 + 즉시 push(감지만), worker 명령의 `-c`·환경 재설정, `send-pack`, SSH 키, `gh` keyring 토큰의 API 게시 | REQ-016, AT48 | OQ-08(더 강한 차단 선택 사항), 게시 CLI 거부 규칙은 AO |
| worker 대기가 비동기가 되면(AO 연결) 한 worker의 turn 중에 다른 태스크의 검증 checkout이 그 worker가 막 넣은 filter를 실행할 수 있다(그 git에는 push 차단이 있고 키는 비어 있다). 지금은 `Worker.Wait`가 turn 동안 Step을 붙잡아 이 틈이 없다 | REQ-016 | 충족(CL-57: 도는 turn이 있으면 Step마다 처음에 그 작업 트리의 감시 대상 설정을 세션 기준과 비교해 더해진 줄이 있으면 Run 보류, `TestE2EConfigAddedDuringOpenTurnHoldsRun`) |
| 사용자가 나중에 실행하는 git이 worker가 공유 `.git`에 남긴 것을 실행: 기본 hook 디렉터리의 hook, 감시 대상 키, `info/attributes`는 더해지면 보류한다. `core.hooksPath`가 원래 가리키던 다른 디렉터리의 내용과 사용자 전역 설정 파일의 변경은 감지하지 않는다 | REQ-016 | OQ-09, AO 연결 때 CLI 권한 프로필 |
| clean filter(LFS 등)가 바꾼 저장 내용은 게이트가 검사하지 않는다(게이트는 filter 전 바이트를 검사) | REQ-020 | 후속 |
| 사실과 receipt를 한 트랜잭션으로 | REQ-014 | 한 트랜잭션은 아니다: receipt를 잃은 명령의 재전송을 원장의 사실로 성공시킨다(CL-94, `TestCommandWithALostReceiptSucceedsWhenSentAgain`) |
| AO와 함께 Windows에서 빌드·실행(Chat worker, `AO_DATA_DIR`) | 전반 | 충족(B00, B12 실측 12회, `package_check.sh`) |
