# 평가 계획 — 수용 시험 AT01~AT96과 시험 대응

문서 버전: 0.2.0  
작성일: 2026-10-29 (KST)  
개정일: 2026-10-30 (KST)  
입력: 초안 v0.2 §19(수용 시험), `requirements.md`, `uf.md`, `managedrun/` 시험 코드, `b17_host_capacity_design.md` 10절(AT79~AT87, 2026-11-18 추가), `b18_plan_agent_design.md` 5절(AT88~AT96, 2026-11-19 추가)  
관련 문서: `uf_if_coverage_review.md`

0.2.0 변경: 독립 리뷰 두 건과 그 수정에 대한 집중 리뷰의 수정과 회귀 시험을 반영했다(`uf_if_coverage_review.md` 6절). AT11이 '부분'에서 '통과'로 바뀌었고, AT09·AT13·AT16·AT21·AT28·AT38·AT39·AT41·AT44·AT48·AT50·AT52·AT53·AT54·AT55·AT74·AT76·AT77의 시험이나 남은 것이 바뀌었다. 상태별 수: 통과 36, 부분 25, 후속 8, AO 9.

## 1. 시험 층

| 층 | 내용 | 실행 위치 | 이 버전 |
|---|---|---|---|
| L1 단위 | 패키지 하나의 순수 함수·git 연산 시험 | `go test ./<패키지>` | 있음 |
| L2 관리 실행 E2E | `engine` Controller로 계획 → 적용 전체를 돌린다. worker·리뷰어만 fake이고 git, 검증 명령 실행, JUnit, 통합, 적용은 실제 | `go test ./engine` | 있음 |
| L3 AO 통합 | AO adapter(SQLite 저장소, 세션 port, 실제 CLI worker)와 함께 | AO 저장소 | SQLite 저장소(B01): 계약 시험과 계획→적용 시나리오(`TestManagedRunEngineOnSQLite`)가 Linux와 사용자 PC의 Windows에서 통과(6.3절). 세션 port·실제 CLI worker는 후속(B15 등) |
| L4 Windows 실기 | 사용자 PC의 Windows·Git for Windows에서 L1·L2 실행과 잠금·경로 확인 | 사용자 PC | managedrun L1·L2 전체 통과(2026-10-30, 6.1절). AO 쪽은 B00 나머지(6.2절) |
| L5 측정·수동 | 대표 프로젝트에서 자원·시간 측정, 사람의 판단 | 사용자 PC | 없음 |

## 2. 실행 방법 (Windows 명령 프롬프트)

전체:

```bat
cd /d K:\01.workspace\AI_workspace\agentO\managedrun
set GOTOOLCHAIN=local
go vet ./...
go test -count=1 ./...
```

수용 시험 하나에 해당하는 시험만 보려면 아래 4절의 시험 이름을 `-run`에 정규식으로 넣는다. 예(AT44, AT68):

```bat
go test -count=1 -v -run "TestE2EIntegrationAttribution|TestE2ESameSignatureHolds" ./engine
```

L1 단위 시험 예(AT58):

```bat
go test -count=1 -v -run "TestTriageMisquote" ./review
```

Windows에서만 도는 시험(잠금 탐침)과 Windows에서 처음 도는 경로(프로세스 트리 종료, CRLF, 긴 경로, push 차단)는 4절 표의 L4 표시와 6절을 본다.

## 3. 상태 기호

- **통과**: managedrun 시험이 수용 기준을 확인하고 Linux(Go 1.24.7, git 2.43.0)에서 통과한다.
- **부분**: 수용 기준의 일부만 확인한다. 남은 조건과 담당 단계를 적는다.
- **후속**: 이 버전에 구현이 없다. 담당 단계(초안 §18.2의 B번호)를 적는다.
- **AO**: AO 쪽 기능이라 managedrun 범위 밖이다. AO 연결 단계에서 확인한다.

2026-10-30 사용자 PC(Windows, Go 1.27.0, Git for Windows 2.53.0)에서 managedrun 전체 시험이 통과했다(6.1절). race 검사는 Windows에서 돌리지 않았다(cgo와 C 컴파일러 필요). 아래 표의 상태는 시험이 흉내 낸 조건 기준이며, 실제 프로젝트·IDE·AO 세션에서의 확인은 '남은 것'에 적는다.

## 4. 대응표

| AT | 시나리오(요약) | 층 | 시험 | 상태 | 남은 것 |
|---|---|---|---|---|---|
| AT01 | 계획 미승인 실행 요청 | L2 | `TestE2ENoApprovalNoDispatch`, `TestUnapprovablePlan` | 통과 | UI·CLI 경로의 거부는 AO |
| AT02 | 순환·누락 의존 DAG | L1, L2 | `TestLintCycle`, `TestLintDependencyKinds`, `TestUnapprovablePlan` | 통과 | — |
| AT03 | 독립 2 + 의존 1 | L2 | `TestE2EParallelAndDependent`, `TestE2EPollingWorkerRunsTurnsSideBySide` | 통과 | 실제 AO daemon·Codex worker로도 확인(B12 2차, 6.8절: 두 turn 약 82초 겹침, T03은 둘 다 통합된 뒤 시작). B12 3차(6.9절)에서 입력 대기·보류에서 재개할 때 상한을 다시 보지 않아 상한 2에서 turn 3개가 열렸고(F11), 재개가 빈 자리를 기다리게 고쳤다(`TestDeriveResumeWaitsForSlot`, `TestE2EResumeWaitsForWorkerSlot`, 2026-11-16) |
| AT04 | 같은 spawn 재전송 | L1, L2 | `TestBeginIdempotent`, `TestE2ECrashAfterWorkspaceCreate` | 부분 | 효과 멱등과 작업 공간 1개는 확인. AO `clientRequestId` 멱등은 L3(SEAM-01) |
| AT05 | 두 writer, 옛 generation 결과 | L1 | `TestDeriveFencing` | 부분 | 도출의 세대 차단은 확인. 작업 공간 단일 writer 잠금은 AO |
| AT06 | 공유 파일 변경 태스크 | L1, L2 | `TestLintScopeOverlap`, `TestLintResourceUndeclared`, `TestDeriveExclusiveResource`, `TestSelectResourceConflict`, `TestE2EIntegrationConflictResolved` | 통과 | 겹치는 범위를 병렬로 둔 두 태스크가 같은 줄을 바꾸면, 나중에 통합되는 쪽이 통합 tip 위의 새 attempt로 충돌을 푼다(CL-104, 6.46) |
| AT07 | ROOT 밖 worktree의 지침 hash | L1, L2, L3 | `TestBuildRecordsEachDocumentAndOneDigest`, `TestE2EGuidancePinnedForAWorktreeOutsideTheRoot`, `TestE2EGuidanceDigestOfAnotherSnapshotIsNotAccepted`, `TestE2ERulesDigestNotEchoed`, `TestGuidanceResolverReadsTheListedDocuments`, `TestRunPinsTheProjectGuidance`(AO 서비스), `TestGuidanceDigestIsPartOfThePackage`, `TestRenderBriefGuidance` | 통과 | Run 생성 때 지침 문서를 읽어 스냅숏으로 고정하고 worker에게 본문과 digest를 준다(CL-86). 최종 패키지가 그 스냅숏의 digest를 담는다(12-08 b53, CL-121, 6.64). 리뷰어도 같은 글과 digest를 받는다(12-08 b54, CL-122, 6.65). 실제 daemon에서 고정·hash 일치 확인(6.25). 실제 Codex worker 둘이 완료 보고에 고정한 digest를 그대로 돌려줬다(B12 8차, 6.40) |
| AT08 | 지침 변경 중 실행 | L2, L3 | `TestE2EGuidanceChangeIsANoticeAndTheRunKeepsItsSnapshot`, `TestE2EGuidanceRepinStartsTheWorkOver`, `TestE2EGuidanceRepinWaitsForOpenTurn`, `TestGuidanceRepinBeforeApprovalAndRefusals`, `TestRunPinsTheProjectGuidance`, `ManagedRunsView.test.tsx` | 통과 | 변경 사실과 바뀐 문서를 Run에 남기고 화면에 알린다. Run은 고정한 스냅숏으로 계속한다(D18). 소유자가 다시 고정하면(`repin_guidance`, 12-07 b50, CL-117, 6.60) 영향(다시 시작하는 태스크, 끝나는 attempt, 매니페스트에서 빠지는 항목)을 먼저 보이고, 옛 스냅숏으로 한 일을 버리고 새 스냅숏으로 다시 해 증거·최종 패키지·적용 승인을 새로 만든다. 실제 worker로는 아직 |
| AT09 | 실제 Windows build/test 실패 | L1, L4 | `TestRunPassFail`, `TestRunExitCodeWithPassingReport`, `TestParseJUnitEncodings` | 부분 | 로그 저장·실패 판정(JUnit이 통과여도 실패 종료면 실패), Windows 보고서 인코딩은 Linux에서 확인. 해당 시험은 Windows 실기 통과(2026-10-30). 실제 프로젝트의 Windows build 실패는 L5 |
| AT10 | WSL 통과·Windows 미실행 | L1, L3 | `TestRunDoesNotReuseAcrossPlatforms`, `TestRunReuse`, `runToApplied`(AO 서비스: 근거의 플랫폼), `ManagedRunsView.test.tsx` | 통과 | 검증 결과에 검사를 돌린 플랫폼이 남고 근거 화면에 보인다. 다른 플랫폼의 runner는 그 결과를 재사용하지 않고 다시 돌린다(6.38). 실제 daemon의 기준선에서 `windows/amd64` 확인. WSL에서 검사를 돌리는 runner 자체는 없다(`Runner.Platform`으로 이름을 줄 수 있을 뿐) |
| AT11 | 필수 검사 skip/timeout/불명 | L1, L2 | `TestRunTimeoutKillsProcess`, `TestRunBaselineFailedNoTests`, `TestEvaluateSkipMarkers`, `TestE2EIntegrationBlockedRetry` | 통과 | 통합 검사가 실행 불가(127) → blocked → Run 보류, 최종 패키지 없음, 고친 뒤 retry로 재검증(E2E). 최종 검증의 blocked도 같은 보류 경로 |
| AT12 | 검증 후 입력 변경 → 재사용 거부 | L1, L2 | `TestRunReuse`, `TestDeriveFencing`, `TestE2EReopenContract`(옛 패키지 승인 거부) | 통과 | — |
| AT13 | "모두 성공"만 응답 | L1, L2 | `TestE2ERepairThenAdopt`, `TestRunExitCodeWithPassingReport` | 통과 | worker 보고와 무관하게 실제 검증이 판정. 시험 보고가 모두 통과여도 검사가 실패로 끝나면 실패 |
| AT14 | 리뷰 필수 결함 → 수정·재검증·재리뷰 | L2 | `TestE2EReviewFindingRepair` | 통과 | 실제 Run에서 수정→재검증→재리뷰가 돌았다. 그때 리뷰어 지시문에 질문 답변이 없어 거짓 blocker가 반복됐고(B12 3차, 6.9절, F9), 리뷰 brief에 `clarifications`를 넣어 고쳤다(`TestE2EReviewerSeesClarification`, 2026-11-16) |
| AT15 | 수정 중 재시작/provider 교체 | L2, L3 | `TestE2ERestartKeepsBudget`, `TestE2EQuotaHandsOffToAnotherBinding`, `TestEngineHandsOffToAnotherHarness`(AO 세션) | 통과 | 재시작 뒤에도 예산과 binding이 같고, 한도에 걸린 태스크는 다른 허용 binding으로 넘어가 같은 Attempt에서 끝난다(2026-11-19, CL-84). AO 세션에서는 Codex 세션이 끝나고 같은 브랜치에 Claude 세션이 떠서 저장 안 된 작업을 이어받는다. 실제 CLI로는 미실행 |
| AT16 | 구독 한도 즉시 소진 | L1, L2, L3 | `TestDecideHandoff`, `TestE2EQuotaWaitsAndResumes`, `TestE2EQuotaPastResetDoesNotLoop`, `TestE2EQuotaHandsOffToAnotherBinding`, `TestE2EQuotaAfterHandoffWaits`, `TestE2EQuotaWaitsWhenNoBindingMayTakeOver` | 통과 | 재개 시각이 가까우면 대기·재개, 아니면 다른 binding으로 인계(태스크당 1회). 유료 binding·리뷰어 binding·한도에 걸린 binding은 대상이 아니다. 실제 구독 한도에서의 확인은 실측 때 |
| AT17 | CLI/모드/인증 미지원 | L1, L3 | `TestClassifyTable`(F-AUTH → 보류), `TestProjectReadinessListsTheBindings`(AO 서비스), `TestManagedRunReconnectAndRemoteRoutes`(경로), `ManagedRunsView.test.tsx`(화면), `TestE2EQuotaWaitsWhenNoBindingMayTakeOver`(준비 안 된 binding으로 인계하지 않음) | 통과 | 프로젝트의 worker·리뷰어·계획 binding마다 CLI와 AO의 준비 상태(ready·not_ready·unknown)와 이유를 계획 승인 전에 화면에 보인다(`GET /managed-run-readiness`, 2026-11-19). 실제 daemon에서 codex `ready`, claude-code `unknown`(AO의 이유 문장)으로 나오는 것을 확인. 권한 모드 지원 여부는 설정 검사(`worker_permission_mode`)로만 본다 |
| AT18 | 취소와 뒤늦은 완료 이벤트 | L1, L2 | `TestE2ECancel`, `TestDeriveFencing`, `TestDeriveCancel` | 통과 | — |
| AT19 | 프로세스 종료 실패/PID 재사용 | L1, L4 | `TestRunTimeoutKillsProcess`, `TestRunBackgroundChild`(POSIX와 Windows 모두) | 부분 | 검증 명령: 시간 초과 때 트리 종료, 검사가 끝난 뒤 남은 배경 자식은 POSIX는 프로세스 그룹으로, Windows는 검사마다의 Job Object로 끝낸다(PID로 죽이지 않으므로 재사용된 PID의 다른 프로그램을 건드리지 않는다, 6.39). Windows 실기 통과(2026-11-19). worker 프로세스의 종료 확인은 AO |
| AT20 | dirty worktree cleanup | L2 | `TestCleanupRemovesSavedWorkTrees`, `TestCleanupKeepsOrPreservesUnsavedWork`, `TestCleanupKeepsOrPreservesABranchOfItsOwn`, `TestCleanupCancelledRun`(엔진), `TestRemoveEndsTheSessionAndItsWorkTree`(AO adapter), `TestServiceRunsFromCreateToApplied`·`TestServiceRunsOnSQLiteLedger`(명령 `cleanup_run`) | 통과 | 엔진 `Cleanup`(끝난 Run만, dry-run, 스냅숏에 없는 변경은 남기거나 `refs/ao/runs/<run>/preserved/<attempt>`로 보존 뒤 삭제, 도는 세션은 건드리지 않음, 대상 저장소·증거 ref 불변), AO adapter `Remove`(세션 종료 + 작업 트리 제거), 명령 API를 확인(2026-11-19). 실제 daemon에서 7차 Run의 작업 트리 2개를 정리했다(6.15절). 실제 daemon으로 보지 않은 것: 저장 안 된 변경의 보존(preserve). 정리 대상이 아닌 것: 검증용 작업 트리(`validation/pool/<run>`), attempt 브랜치 |
| AT21 | 개별 통과·통합 실패 | L2 | `TestE2EIntegrationAttribution`, `TestE2EReplaceFailureRollsBack` | 통과 | — |
| AT22 | 승인 후 base 변경 → 오래된 승인 거부 | L2 | `TestE2EStaleApplyTarget`, `TestApprovePlanStale`, `TestE2ERebase*` | 통과 | 대상 이동 뒤 재구성·재검증(§8.5)은 6.42에서 넣었다(시험만, 실제 daemon 미확인). 실제 daemon(B12 8차, 6.40): 대상이 움직인 뒤의 적용 승인은 A1·A3 모두 아무것도 바꾸지 않고 실패로 남고, 대상을 승인 기준으로 되돌리자 같은 패키지의 새 승인으로 적용됐다. 이때 실패 사유만 있고 할 일이 없던 것(F18)은 6.41에서 안내(`apply_hint`)로 고쳤다 |
| AT23 | 적용 직후 기록 전 장애 | L2 | `TestE2ECrashDuringApplyReconciles`(A2), `TestE2EApplyIsVerifiedAgainAfterARestart`·`TestE2EApplyThatDiffersAfterARestartIsNotVerified`(A1), `TestE2EApplyFaultLeavesTheTargetAndCanBeRetried`(A1 장애 주입) | 통과 | 재시작한 daemon이 결과를 다시 대조해 `verified`를 정한다(CL-93). A3의 같은 장애 주입은 없음 |
| AT24 | 승인 위조 요청 | L2 | `TestApprovePlanReceiptConflict`(주체가 receipt에 결박) | 부분 | 인증과 owner context는 AO 게이트웨이 |
| AT25 | 메모리의 악성 지시 | — | — | 후속 | 메모리(P1) |
| AT26 | remote 기본 비활성 | L2, L3 | `TestRemoteAccessIsOffByDefault`, `TestManagedRunRemoteContractThroughHTTP`, `TestManagedRunRemoteContractThroughTheRealLANListener`, `TestManagedRunSessionsKeepToTheRemoteGrant` | 부분 | 관리 실행 경로는 소유자 grant 없이는 인증된 원격 호출자에게도 전부 거부(B11, 6.18·6.32절). listener·tunnel이 자동으로 열리지 않는다는 것은 AO의 기존 보장이고 여기서 시험하지 않음. 관리 세션에 닿는 AO 기존 경로도 원격 OFF면 거부(6.89) |
| AT27 | 무인증·교차 접근 | L2, L3 | `TestRemoteCallerSeesOnlyGrantedProjects`, `TestManagedRunRemoteContractThroughHTTP`, `TestManagedRunRemoteContractThroughTheRealLANListener`, `TestRemoteSessionFollowsTheGrant`, `TestManagedRunSessionsKeepToTheRemoteGrant` | 통과 | 실제 인증 listener를 거친 요청으로 확인(6.32): credential이 없거나 틀리면 모든 관리 실행 경로가 401(반복하면 잠금 429)이고 응답에 Run 정보가 없다. 인증된 원격 호출자도 다른 프로젝트의 Run·명령·URL 직접 호출은 404. terminal upgrade·SSE replay는 관리 실행 경로에 없다(AO의 기존 경로). 그 AO 기존 경로(세션·터미널·변경 스트림 등)도 관리 세션에는 같은 grant를 따른다: 다른 프로젝트의 관리 세션은 404, 원격 변경은 거부(6.89, CL-145) |
| AT28 | 같은 command ID / 다른 payload | L2 | `TestApprovePlanReceipt`, `TestApprovePlanReceiptConflict`, `TestProposePlanAfterRequestRevision`, `TestE2EGrantBudgetRetryGrantsOnce`, `TestCreateRunIdempotent` | 통과 | 부분 실패 뒤 같은 ID 재시도도 사실 1회 |
| AT29 | 원격 단절·재접속 | L2, L3 | `TestChangesSinceTheLastSeenFact`, `TestManagedRunRemoteContractThroughHTTP`, `TestE2ECrashAfterWorkspaceCreate`(효과 멱등) | 통과 | seq 기반 재연결 조회로 상태 전체를 맞춘다(이벤트 replay 없음). 실제 인증 listener를 통한 단절·재접속은 미실행 |
| AT30 | 권한 회수·credential 회전 | L2, L3 | `TestRemoteGrantIsReadPerRequest`, `TestManagedRunRemoteContractThroughTheRealLANListener` | 통과 | grant를 거두면 다음 원격 요청부터 거부, 연결 비밀번호를 바꾸면 옛 비밀번호는 바로 401(실제 listener). 기기별 회수는 기기별 credential이 생긴 뒤(P1) |
| AT31 | Windows 경로 이탈·junction·ADS | L1 | `TestValidate`(`:`·`..`·절대 경로 거부), `TestEvaluateExclusions`(symlink 제외) | 부분 | junction 판정은 L4 확인 필요 |
| AT32 | 동시 최종 승인 | L2 | `TestApproveApplyIgnoresUnrelatedFacts`(두 번째 승인 거부) | 부분 | 한 프로세스 안의 직렬화만. 여러 프로세스는 SQLite 트랜잭션(L3) |
| AT33 | 미저장 editor buffer | L1, L2, L4 | `TestApplyDirtyOverlap`, `TestApplyLocked`, `TestDefaultLockProbeSharingViolation`(Windows 전용), `TestE2EApplyDirtyOverlapThenA3` | 부분 | 디스크에 없는 편집기 버퍼는 알 수 없다. 공유 모드 0 핸들 잠금 탐침은 Windows 실기 통과(2026-10-30) |
| AT34 | 새 hook/plugin/CLI 업데이트 | — | — | AO | — |
| AT35 | 원본 앱과 fork 동시 실행 | L1, L4 | `app-variant.test.ts`, `forge.config.test.ts`(variant), 경로 함수 시험(`daemon-launch`, `telemetry-policy-file`, `cloud-auth`), 6.92절의 동시 실행 실측, 6.97절의 설치한 상태 실측, 6.98절의 회사 이름 | 통과 | 빌드 variant(CL-148)로 fork가 이름·app ID·실행 파일·상태 폴더(`~/.ao/agento`)·DB·포트(3021)·파이프·`ao-app://`·업데이트 채널(없음)을 원본과 나눈다. 원본을 띄운 채로 fork를 띄워 둘 다 따로 돌았다. 설치 파일로 둘 다 설치한 상태도 사용자의 Windows에서 확인했다(6.97: 설치 폴더·제거 항목·바로가기·AppUserModelID·알림 설정이 따로, 함께 실행·끝내기·제거). F25(fork의 게시자 이름)는 b73에서 고침(6.98) |
| AT36 | 기존 단일 작업·PR 회귀 | L3 | `b54_verify_windows.cmd`의 AO 전체 suite 단계(lifecycle, session manager, Chat, domain, HTTP, daemon, 저장소) | 부분 | 관리 실행이 건드린 AO 패키지의 기존 시험 전체가 최종 트리에서 통과: 12-11에는 엔진·화면까지 한 번의 실행으로 실패 0(6.70, 그 앞은 6.35). 알려진 Windows 실패 18건은 기준 commit에서도 실패함을 같은 실행에서 확인. AO의 나머지 패키지 전체와 실제 단일 작업·PR 흐름의 실기 확인은 하지 않음 |
| AT37 | 기준선에서 이미 실패하는 시험 | L2, L3 | `TestE2EPreexistingFailureIsNotTaskFailure`, `TestE2EBaselineRunsBeforeThePlanApproval`, `TestE2EBaselineFollowsTheBaseOfTheProposedPlan`, `TestBaselineIsInTheEvidenceBeforeThePlanApproval`(AO 서비스), `ManagedRunsView.test.tsx` | 통과 | 기준선이 계획 승인 전에 돌아 승인 화면의 근거 구역에 기존 실패가 이름과 함께 보인다(CL-87). 태스크 실패로 세지 않고 최종 패키지의 위험 요약에도 남는다 |
| AT38 | flaky 시험 | L1 | `TestRunFlakyRequiredBlocked`, `TestRunFlakyQuarantined`, `TestRunFlakyNextToPreexisting`, `TestFlaky`, `TestDecideTable` | 통과 | E2E 없음 |
| AT39 | 시험·스크립트 변경, 시험 수 감소, skip 표식 | L1 | `TestEvaluateProtected`, `TestEvaluateSkipMarkers`, `TestEvaluateCRLFNotAdded`, `TestRunCountDecrease`, `TestBuildDeterministic` | 통과 | CRLF 작업 트리의 기존 표식은 추가로 보지 않음. E2E 없음 |
| AT40 | 범위 밖 변경 | L1, L2 | `TestE2EGateScopeAndSecret`, `TestDecideTable`, `TestE2EScopeExtensionApproved`(범위 확장 요청 → 승인 → 계속), `TestE2EScopeExtensionRequestedByReport`(범위 밖 파일을 고치지 않고 보고로 요청), `TestE2EGateScopeApprovedBriefDoesNotRevert` | 통과 | B12 3차(6.9절)에서 보고로만 한 요청이 분류 불가 보류가 됐던 것(`b12_runbook.md` F8)을 고쳤다(2026-11-16). 실제 Codex worker로 확인(B12 4차, 6.10절: 승인 한 번으로 재개) |
| AT41 | 비밀·대용량·빌드 출력 | L1, L2 | `TestEvaluateSecrets`, `TestEvaluateExclusions`, `TestEvaluateUTF16Scanned`, `TestEvaluateBinarySecret`, `TestEvaluateUnscanned`, `TestFreezeSecretBlocks`, `TestFreezeRmCachedIsScanned`, `TestFreezeUnreadLargeFile`, `TestE2EGateScopeAndSecret` | 통과 | clean filter(LFS 등)가 바꾼 저장 내용은 검사하지 않음 |
| AT42 | 소비자가 계약 결함 보고 | L2 | `TestE2EContractDefectReopensProducer` | 통과 | — |
| AT43 | 계약 digest 불변/변경 재채택 | L1, L2 | `TestContractDigest`, `TestE2EReopenWithoutContractChange`, `TestE2EReopenContract` | 통과 | — |
| AT44 | 통합 검증 실패 귀속 | L2 | `TestE2EIntegrationAttribution`, `TestE2EReplaceFailureRollsBack`, `TestE2ECrashBeforeAttribution` | 통과 | 바뀐 태스크 귀속, B0 비교, v−1 되돌림 |
| AT45 | 실행 중 새 계획 버전 승인 | L1, L2, L3 | `TestE2EPlanMigrationCarriesChangesRemovesAdds`, `TestE2EPlanMigrationStaleDependents`, `TestE2EPlanMigrationWaitsForOpenTurn`, `TestPlanMigrationCommands`, `TestE2EPlanMigrationCrashRecovers`, `TestE2EPlanMigrationProposalHoldsAffectedWork`, `TestPlanMigrationWithdraw`, `TestE2EPlanMigrationProposalLetsAnOpenTurnReport`, `TestDiffPlans`, `TestDiffPlansArtifactChangesItsTasks`, `TestDiffPlansRefusesRunSettings`, `TestAffectsFollowsCodeAndContractOnly`, `TestServicePlanMigration`(AO 서비스) | 통과 | 승인된 Run의 `propose_plan` → 미리보기 → `approve_plan`+`migration_digest` → 안전 지점 → 매니페스트 재구성 → `PlanMigrated`(CL-97~102, `at45_plan_migration_design.md`, 6.43). 승계 태스크는 attempt·결과 유지, 변경·stale 태스크는 열린 turn이 끝난 뒤 attempt가 끊겨 채택되지 않고 다시 시작, 제거 태스크는 매니페스트·패키지·적용 결과에서 빠진다. 실제 daemon(B12 9차, 6.44): 승계·변경·stale·제거·신규가 기대대로 되고 v2 패키지를 적용했다. 열린 turn을 기다리는 안전 지점과 화면의 이행 승인은 11차(6.52)에서 봤다. 14차(6.99): 실제 계획 에이전트가 만든 새 버전을 화면에서 거두고, 다시 요청해 승인했다. T03의 열린 turn이 끝난 뒤 이행됐다 |
| AT46 | 재구성으로 같은 tree | L1, L2 | `TestRunReuse`, `TestE2ESingleTaskToApply`(통합 검증 재사용) | 통과 | — |
| AT47 | AO nudge·autoReview 억제 | L3 | `TestSeedRecordTurnsOffAutomaticInputForManagedRuns`, `TestSendOnceSuppressesManagedRunSessions`, `TestManagedRunSessionsTakeInputOnlyFromTheEngine`, `TestManagedRunSessionsStayInChat`, `TestManagedRunConversationRefusesOtherInput`, `TestWriteError_ManagedRunInputIsConflict` | 부분 | spawn 때 자동 리뷰·주입 끄기, lifecycle 억제, 엔진 표시 없는 입력 거부(session manager·Chat 13개 입구·전환·HTTP 409)는 AO 시험으로 확인(Windows, 6.5절). 실제 daemon과 실제 CLI로는 미실행(B12) |
| AT48 | worker push, 보호 ref 직접 변경 | L1, L2 | `TestPushBlockedEndToEnd`, `TestPushBlockBeatsUserPushInsteadOf`, `TestCheckPushBlockedFindsChanges`, `TestCheckPushBlockedOddRemotes`, `TestCredentialHelpersReset`, `TestSafeArgsReachChildGit`, `TestE2EPushGuardBypassHolds`, `TestE2EStartHoldsWhenRuleBeatsPushBlock`, `TestE2EPushGuardKeepsCredentialsOut`, `TestE2EGuardHoldsOnAddedProgramsAndRules`, `TestE2ERefTamperHolds` | 통과 | turn 안에서 설정을 바꾸고 바로 push하면 turn 뒤 감지(보류)만 한다(HTTPS는 helper 초기화로 자격 정보가 없다). `-c`·`send-pack`·SSH 키·`gh` keyring 경로는 막지 못함(OQ-08) |
| AT49 | 비관리 세션 탐지 | L2, L3 | `TestE2EUnmanagedSessionIsAWarningOnTheRun`, `TestE2ECommitOnTheTargetIsAWarningOnTheRun`, `TestE2ENoUnmanagedActivityWithoutAny`, `TestUnmanagedActivityIsLookedForAtTheInterval`, `TestUnmanagedSince`, `TestUnmanagedSessionIsShownOnTheOpenRun`(AO 서비스), `ManagedRunsView.test.tsx` | 부분 | 열린 Run에 경고로 남고 최종 패키지와 화면에 보인다(CL-92). 실제 Run(B12 8차, 6.40)에서 대상 브랜치의 Run 밖 commit이 경고로 뜨고 다시 만든 최종 패키지의 위험 요약에 들어갔다. 관리 세션은 경고로 잡히지 않았다. 관리 밖 세션이 실제로 경고로 뜨는 것은 보지 않았다(세션을 띄워야 한다). 비관리 세션을 막지는 않는다(REQ-043은 감지·경고) |
| AT50 | daemon의 provider API 키 | L1, L2 | `TestWorkerEnvBlanksSecrets`, `TestE2ESingleTaskToApply`(worker 환경 검사), `TestE2EChecksGetManagedEnvironment`(검증 명령), `TestE2ESessionsGetManagedEnvironment`(회전·리뷰어 세션), `TestExecRunnerIgnoresWorkerHooks`(관리 실행의 git) | 통과 | 과금 경로 확인은 AO |
| AT51 | 권한 요청으로 worker 멈춤 | L2 | `TestE2EDeferredRepairOnBlockedSession` | 부분 | 입력 대기 중 전송 보류만. 시간 산정·알림은 AO |
| AT52 | 같은 계정 한도 | L1, L2 | `TestDeriveBreaker`, `TestSelectAccountLimit`, `TestDecideQuotaRepeatHolds`, `TestE2EQuotaWaitsAndResumes`, `TestE2EOwnerResumesQuotaWait`, `TestE2EQuotaHandsOffToAnotherBinding` | 통과 | 회로·새 배정 중지·재개·반복 보류, 그리고 태스크별 인계 결정이 `RouteDecided`에 대상·이유와 함께 남는다. 한도에 걸린 계정은 인계 뒤에도 닫혀 있다 |
| AT53 | 컨텍스트 한도 | L2 | `TestE2EContextRotates`, `TestE2ESessionsGetManagedEnvironment` | 부분 | rotation 예산·전송, 새 세션의 관리 환경·기준은 확인. 새 세션·체크포인트 재개 실행은 AO |
| AT54 | 효과 도중 강제 종료 | L2 | `TestE2ECrashAfterWorkspaceCreate`, `TestE2ECrashDuringIntegrationReconciles`, `TestE2ECrashDuringApplyReconciles`, `TestE2ECrashAfterSnapshotRef`, `TestE2ECrashAfterRollbackRefMove`, `TestE2ECrashBeforeAttribution`, `TestE2EResolveEffectRetry`, `TestE2ERestartAfterStartKeepsWorker` | 통과 | 불명 판정 → `recovering`은 단위(`TestReconcileRefUnknown`) |
| AT55 | 세션 종료·브랜치 정리·gc 뒤 증거 | L2 | `TestE2ESingleTaskToApply`, `TestE2ECrashAfterSnapshotRef`(장애 뒤 gc) | 통과 | — |
| AT56 | Guidance / OwnerPolicy 수정 | L2, L3 | `TestE2EGuidanceChangeIsANoticeAndTheRunKeepsItsSnapshot`, `TestRunPinsTheProjectGuidance`, `TestE2EOwnerPolicyChangeHoldsTheOpenRun`, `TestOwnerPolicyEdges`, `TestPolicyRefFollowsTheEnforcedSettings`, `TestOwnerPolicyChangeAfterARestartHoldsTheRun`(AO 서비스), `ManagedRunsView.test.tsx` | 통과 | Guidance 수정은 알림만(CL-86). OwnerPolicy 수정은 열린 Run을 보류하고, 소유자가 이어 가면 최종 검증·패키지·적용 승인을 다시 거친다(CL-96, 6.36). 태스크별 근거를 하나씩 stale로 표시하는 전체 의존 그래프는 아니다. 실제 daemon(B12 8차, 6.40): 설정을 바꿔 다시 시작하자 적용 승인 대기 Run이 보류됐고, 이어 가기 뒤 최종 검증 1건과 새 패키지가 생겼다(리뷰는 다시 하지 않음) |
| AT57 | 지침 digest 미반향 | L2 | `TestE2ERulesDigestNotEchoed` | 통과 | — |
| AT58 | 리뷰 인용 불일치 | L1, L2 | `TestTriageMisquote`, `TestE2EReviewFindingRepair` | 통과 | — |
| AT59 | 리뷰어가 snapshot 변경 | L1, L2 | `TestCheckIntegrity`, `TestE2EReviewerTamperInvalidates`, `TestE2EVoidReviewIsRepeatedOnce` | 통과 | 무효 리뷰 뒤 같은 후보를 한 번 더 리뷰하고, 두 번째도 무효면 보류(CL-88, 11-19) |
| AT60 | worker의 지적 이의 | L1, L2 | `TestDisputeLifecycle`, `TestSettleDisputes`, `TestE2EDisputeReReview`(유지 → `unresolved_disputes`, 철회 → 없음) | 통과 | 끝나지 않은 보고의 `contract_concerns`가 지적 ID를 가리키면 F-DISPUTE → 같은 후보를 그 지적만 한 번 재리뷰(2026-11-16, F10). B12 3차에서는 분류 불가 보류였다. 같은 ID의 지적이 뒤 리뷰에서 다시 나오는 경우는 막지 않음, 실제 worker 재확인은 다음 실측 |
| AT61 | 체크아웃 + IDE 잠금 | L1, L4 | `TestApplyLocked`, `TestDefaultLockProbeSharingViolation`(Windows 전용) | 부분 | 공유 모드 0 핸들로 흉내 낸 잠금의 탐침은 Windows 실기 통과(2026-10-30). 실제 IDE 잠금은 L5 |
| AT62 | 적용 중 Cancel | L2 | `TestE2ECancelBeforeApply`, `TestE2ECancelAfterApplyCrash` | 통과 | 적용 전 취소면 적용 없음. 적용이 끝난 뒤(기록 전 장애 포함) 취소면 적용으로 끝난다 |
| AT63 | 같은 대상에 두 번째 Run | L2, L3 | `TestCreateRunTargetBusy`, `TestTargetBusyNamesActiveRun`, `TestE2EQueuedRunsStartInOrder`, `TestE2EQueuedRunStartsWhenTheRunAheadIsCancelled`, `TestE2EQueuedRunPinsTheGuidanceWhenItsTurnComes`, `TestQueuedRunStartsByItselfWhenTheTargetIsFree`(AO 서비스), `ManagedRunsView.test.tsx` | 통과 | `queue`를 준 생성은 줄을 서고 만든 순서대로 차례가 온다(CL-91). 실제 daemon에서 대기와 자동 차례 확인(6.29). 차례 때 낡은 계획은 재제안이 필요하고 계획 에이전트를 자동으로 부르지는 않는다 |
| AT64 | 무관한 사실 뒤 approve_apply | L2 | `TestApproveApplyIgnoresUnrelatedFacts` | 통과 | — |
| AT65 | replay 없이 재접속 | L1 | `TestDeriveDeterministic`, `TestChangesSinceTheLastSeenFact`, `TestApprovePlanReceipt` | 통과 | snapshot(현재 상태 전체)과 command receipt만으로 복원. 앞선 cursor는 reset |
| AT66 | worker 빌드와 검증 동시 실행 | — | — | 후속 | 자원 상한 측정(L5, B00) |
| AT67 | RepairBrief 결정성·크기 | L1 | `TestBriefDeterministic`, `TestBriefSizeCap`, `TestBriefContainsFailures` | 통과 | — |
| AT68 | 같은 실패 서명 2회 | L1, L2 | `TestDecideSameSignatureHolds`, `TestE2ESameSignatureHolds` | 통과 | — |
| AT69 | 입력 대기 세션에 수정 지시 | L2 | `TestE2EDeferredRepairOnBlockedSession` | 통과 | — |
| AT70 | 여러 클라이언트 조회 동일 | L1, L3 | `TestDeriveDeterministic`, `TestChangesSinceTheLastSeenFact`(로컬·원격 투영이 같음), `TestManagedRunRemoteContractThroughHTTP`(응답 본문이 같음), `ManagedRunsView.test.tsx` | 통과 | API가 엔진이 도출한 값을 그대로 돌려주고, 화면은 그 값을 그대로 보인다. 드라이버(`b12.ps1`)도 같은 REST를 쓴다. 별도 CLI 클라이언트는 없음 |
| AT71 | 이전 revision 계획 승인 | L1, L2 | `TestDeriveRequestRevisionStale`, `TestApprovePlanStale`, `TestProposePlanAfterRequestRevision` | 통과 | — |
| AT72 | 계획 구조 오류·경고 | L1 | `TestLintCoverage`, `TestLintScopeOverlap`, `TestLintResourceUndeclared`, `TestLintCriteria` | 통과 | — |
| AT73 | 보고 없이 idle | L1, L2 | `TestDecideStallOnce`, `TestE2EStallRequestsReportOnce` | 통과 | — |
| AT74 | 위험 항목이 모두 있는 최종 후보 | L1, L2 | `TestBuildDeterministic`, `TestRenderShowsNone`, `TestGuidanceDigestIsPartOfThePackage`, `TestE2EAbandonFinishesRun`(포기한 태스크) | 부분 | 모든 위험 종류를 한 Run에서 만드는 E2E 없음. 실제 Run에서 `scope_extensions`·`abandoned_tasks`·`test_count_changes`가 함께 표시됨(B12 3차, 6.9절) |
| AT75 | 메모리 anchor 변경 | — | — | 후속 | 메모리(P1) |
| AT76 | BudgetGrant | L1, L2 | `TestGrantRaisesCap`, `TestGrantBudgetKeepsPlanDigest`, `TestE2ERestartKeepsBudget`, `TestE2EGrantBudgetRetryGrantsOnce` | 통과 | — |
| AT77 | 긴 경로·submodule·LFS | L1 | `TestSafeArgsPerPlatform`(Windows 긴 경로 설정), `TestE2ELongPathRepository`, `TestE2ELFSRepository`, `TestPlanSaysWhyLFSCannotComeIn`, `TestDraftSaysWhyLFSCannotComeIn`, `TestSubmoduleRepository`, `TestSubmodulesNamesOnlyGitlinks` | 통과 | 이 PC(Windows)의 실제 git·git-lfs로 확인(6.90, CL-146). 긴 경로(300자 넘음)와 LFS(포인터로 저장, 작업 트리에는 내용)는 적용과 정리, 다음 Run까지 성공한다. LFS를 받을 수 없으면(git-lfs·filter·객체 없음) 계획 오류 `E-LFS`, 초안은 에이전트를 돌리지 않는다. submodule은 명시적 미지원이다: 경고 `W-SUBMODULE`, submodule 안의 쓰기 범위는 오류 `E-SUBMODULE`, 그 폴더에 쓴 것은 제외(중첩 저장소)로 보인다 |
| AT78 | 허용 목록 밖 provider, 민감 경로 | L1 | `TestLintPolicy` | 부분 | 민감 경로 제외는 후속. B12 4차(6.10절)에서 Codex worker(auto)가 작업 트리 밖의 AO 데이터 폴더(소유자 설정, 검증 로그, 원장 DB)와 저장소 밖 소유자 검사 스크립트를 읽었다(`b12_runbook.md` F12). 2026-11-16에 읽기 격리(데이터·소유자 폴더에 sandbox 계정 거부 ACL)를 적용했고 5~7차 실측에서 유지됐다(6.11, 6.12, 6.15절). 사용자 홈의 CLI 자격 증명 파일 거부는 남음 |
| AT79 | 두 Run의 worker 합이 host 상한(B17) | L1, L2, L3 | `TestHostGateWorkersAcrossRuns`(AO 게이트), `TestHostGateHoldsWorkUntilAdmitted`(엔진), `TestHostWorkerLimitAcrossProjects`(서비스: 두 프로젝트) | 통과 | 두 프로젝트의 Run을 서비스에서 함께 돌려, 슬롯 1개일 때 두 번째 프로젝트의 Run이 `host_workers`로 기다렸다가 스스로 이어 가는 것을 확인(2026-11-19). 실제 Run에서의 host 대기는 보지 못함 |
| AT80 | host 검증 1개씩, 끝나면 기다리는 Run을 깨움 | L1, L2 | `TestHostGateValidationSlot`, `TestHostGateHoldsWorkUntilAdmitted`(반환 누락 없음) | 통과 | — |
| AT81 | 메모리 부족이면 시작하지 않고 이유를 보임 | L1, L2 | `TestHostGateMemory`, `TestHostGateHoldsWorkUntilAdmitted`, `TestServiceWaitsForHostMemory`(서비스·조회 API) | 통과 | 실제 Windows 측정값으로는 AT86 |
| AT82 | 방금 허가한 작업의 추정치(settle) | L1 | `TestHostGateSettle` | 통과 | 끝난 검증의 추정치는 바로 빠진다(7차 실측에서 1초짜리 검증들의 예약이 9,000 MB까지 쌓여 고침, 6.15절). 리뷰·worker의 예약은 `settle_sec` 동안 그대로다 |
| AT83 | 메모리 측정 실패(allow·wait) | L1 | `TestHostGateUnknownMemory` | 통과 | — |
| AT84 | daemon 재시작 직후 활성 수 | L1, L3 | `TestHostGateCountsObservedRuns`, `TestHostGateCountsOpenTurnsRightAfterARestart`(AO 서비스) | 통과 | 열린 worker turn을 둔 채 서비스를 멈추고 같은 저장소로 새 서비스를 시작하면, 어떤 Run도 다시 돌기 전에 게이트가 그 자리를 세고 다른 프로젝트의 Run은 `host_workers`로 기다린다(11-19) |
| AT85 | Run 사이 순서와 대기 만료 | L1 | `TestHostGateOrder` | 통과 | — |
| AT86 | 실측(Windows, 실제 worker) | L4 | B12 7차(6.15절) | 통과 | host 대기 0, 메모리 대기 0. worker 세션 1개 최대 478 MB(working set)·350 MB(private), 리뷰 376·598 MB, 검증 52 MB. worker 기본 추정치 1500 → 1000 MB(CL-77). 검증 추정치는 이 sample로 정할 수 없어 그대로(프로젝트 설정) |
| AT87 | host 전체 재개 순서, 재개끼리 막지 않음 | L1, L2 | `TestHostGateResume`, `TestHostGateHoldsResume`(엔진) | 통과 | — |
| AT88 | 요청에서 계획 승인 대기까지(B18) | L2, L3 | `TestDraftPlanMakesAnApprovableRun`(엔진), `TestServicePlansARequest`(서비스: 승인 뒤 적용 승인 대기까지), `TestAssemble` | 통과 | 실제 CLI로는 AT96 |
| AT89 | 계획 검사 오류 뒤 재요청 | L2, L3 | `TestDraftPlanRepairsARefusedProposal`, `TestServicePlanRepairsAsksAndRevises` | 통과 | — |
| AT90 | 상한까지 오류 | L2, L3 | `TestDraftPlanStopsAtTheAttemptLimit`, `TestServicePlanFailures`(승인 불가 Run, 승인 거부) | 통과 | — |
| AT91 | 에이전트가 소유자 값을 쓰려 함 | L1, L2 | `TestAssemble`, `TestDraftPlanKeepsOwnerValues` | 통과 | — |
| AT92 | 계획 전 질문과 답 | L2, L3 | `TestDraftPlanAsksAndReplans`, `TestServicePlanRepairsAsksAndRevises` | 통과 | — |
| AT93 | 승인 전 재계획 | L2, L3 | `TestDraftPlanAsksAndReplans`, `TestServicePlanRepairsAsksAndRevises`(같은 Run의 새 제안, 다른 revision 거부) | 통과 | — |
| AT94 | 지시문 결정성 | L1 | `TestBriefDeterministic` | 통과 | — |
| AT95 | 계획 CLI 실패·결과 없음 | L1, L2, L3 | `TestPlannerRunsHeadless`, `TestDraftPlanFailures`, `TestServicePlanFailures` | 통과 | — |
| AT96 | 실제 CLI로 계획(B12 sample) | L4 | B12 7차(6.15절) | 통과 | `claude -p` 1회 23초로 독립 태스크 2개 계획 → 계획 승인 → 2분 39초 뒤 최종 패키지 → 적용(pytest 6 통과). 8차(6.40)에서 두 번째 계획(26초, 독립 태스크 2개). 14차(6.99): 실제 CLI가 질문하고(10초), 화면의 답으로 계획했다(15초). 실행 중 Run의 새 버전도 두 번 만들었다(약 36초, 22초). 실제 CLI로 보지 않은 것: Codex를 계획 에이전트로 쓰는 경로 |

## 5. 집계

4절 표에서 센 값이다. 표를 고치면 함께 고친다.

| 상태 | 개수 | AT |
|---|---|---|
| 통과 | 75 | AT01, AT02, AT03, AT06, AT07, AT08, AT10, AT11, AT12, AT13, AT14, AT15, AT16, AT17, AT18, AT20, AT21, AT22, AT23, AT27, AT28, AT29, AT30, AT35, AT37, AT38, AT39, AT40, AT41, AT42, AT43, AT44, AT45, AT46, AT48, AT50, AT52, AT54, AT55, AT56, AT57, AT58, AT59, AT60, AT62, AT63, AT64, AT65, AT67, AT68, AT69, AT70, AT71, AT72, AT73, AT76, AT77, AT79, AT80, AT81, AT82, AT83, AT84, AT85, AT86, AT87, AT88, AT89, AT90, AT91, AT92, AT93, AT94, AT95, AT96 |
| 부분 | 17 | AT04, AT05, AT09, AT19, AT24, AT26, AT31, AT32, AT33, AT36, AT47, AT49, AT51, AT53, AT61, AT74, AT78 |
| 후속 | 3 | AT25, AT66, AT75 |
| AO | 1 | AT34 |
| 합계 | 96 | |

## 6. Windows 실기 점검(B00, 사용자 PC)

1. `go version`(1.24 이상), `git --version`(2.40 이상, Git for Windows) 확인.
2. `managedrun\scripts\verify_windows.cmd`를 실행한다(버전 확인, vet, 전체 시험, 그리고 Windows에서 처음 도는 경로의 시험을 `-v`로 한 번 더 돌려 `scripts\verify_windows.log`에 남긴다). 특히 아래가 Windows에서 처음 도는 경로다.
   - `TestRunTimeoutKillsProcess`: `taskkill /T /F`로 손자 프로세스까지 끝나는지.
   - `TestDefaultLockProbeSharingViolation`, `TestDefaultLockProbeFreeAndMissing`: `GENERIC_READ`·공유 모드 0 `CreateFile` 잠금 탐침, 읽기 전용 파일은 잠김이 아님.
   - `TestFreezeAutoCRLF`, `TestE2EAutoCRLFRepository`: `core.autocrlf=true` 저장소에서 후보 고정·게이트·적용.
   - `TestSafeArgsPerPlatform`: Windows에서 `core.longpaths=true`가 붙는지.
   - `TestPushBlockedEndToEnd`, `TestPushBlockBeatsUserPushInsteadOf`, `TestCheckPushBlockedFindsChanges`, `TestE2EPushGuardBypassHolds`, `TestE2EStartHoldsWhenRuleBeatsPushBlock`: 역슬래시 경로 원격과 Git for Windows의 URL 재작성.
   - `TestE2EChecksGetManagedEnvironment`: 검증 명령에서 키 변수가 비는지(Windows의 대소문자 무시 환경 변수).
   - `TestParseJUnitEncodings`: UTF-16·windows-1252 보고서.
   - engine E2E 전체: 작업 공간·검증·리뷰 work tree를 `%TEMP%` 아래에 만들고 지운다. 경로 길이·파일 잠금으로 실패하는지.
3. 실패하면 `go test -count=1 -v -run "<시험 이름>" ./<패키지>` 출력 전체를 남긴다.
4. 실제 저장소 점검(시험 밖): 시험은 사용자 git 설정을 읽지 않는다(`GIT_CONFIG_GLOBAL`을 빈 파일로, `GIT_CONFIG_NOSYSTEM=1`). `core.autocrlf=true`는 시험이 저장소 설정으로 흉내 낸다(위). Git for Windows 시스템 설정의 다른 값(`core.fscache`, credential manager, `core.symlinks`)과 사용자의 `pushInsteadOf` 규칙이 있는 실제 저장소에서는 `envguard.RunPreflight`의 경고와 `CheckPushBlocked` 결과를 따로 확인한다.

### 6.1 결과 (2026-10-30, 사용자 PC)

| 항목 | 결과 |
|---|---|
| 환경 | Windows(x64), Go 1.27.0 windows/amd64, git 2.53.0.windows.1 |
| `go vet ./...` | 통과 |
| `go test ./...` | 18개 패키지 모두 통과. `engine` 571초, `gitx` 101초, `validate` 85초 등 Linux보다 30~100배 느리다(git 프로세스 시작이 느림). 첫 실행에서 `engine`이 Go 기본 제한 10분을 넘겨 `-timeout 90m`을 두었다 |
| Windows 경로 시험(`-v`) | 28개 통과, 1개 건너뜀(`TestSafeArgsReachChildGit`, 셸 alias 필요) |
| 첫 실행에서 찾은 것 | `TestCheckPushBlockedOddRemotes`가 결과의 원격 이름을 `/`로 시작하는 경로로 가정해 `C:\...` 경로에서 실패. 기능(`CheckPushBlocked`)은 막히지 않은 원격 3개를 맞게 찾았고, 시험의 해석만 고쳤다 |
| 하지 않은 것 | race 검사(cgo 필요), 실제 IDE 잠금, 실제 프로젝트의 빌드·시험 시간 측정(L5) |

### 6.2 AO 쪽 B00 (사용자 PC)

`managedrun\scripts\b00_ao_windows.cmd`가 다음을 한다. 로그는 `scripts\b00_ao_windows.log`.

1. AO v0.14.7(commit `e16e6f0`)을 `agentO\upstream\agent-orchestrator`에 받는다(GitHub에서 받기만 한다). HEAD가 그 commit인지 확인한다.
2. `GOTOOLCHAIN=auto`로 AO가 정한 Go 1.27.1을 받아 backend `go build`·`go vet`, `ao.exe` 빌드와 `ao.exe --version`.
3. AO CI의 `windows-workspace` 작업과 같은 시험(race 없이). `mobilebridge`의 터널 시험은 실제 터널을 열지 않지만 터널 금지 조건에 따라 뺀다.
4. managedrun을 AO 작업 공간에 넣고(`go work use ./managedrun`) `go vet`과 빠른 패키지 시험을 Go 1.27.1로.

daemon은 띄우지 않는다. 실제 Chat worker 실행, `AO_DATA_DIR` 이동, 대표 프로젝트 측정은 그다음 단계다(m0 5절).

결과(2026-10-30): HEAD `e16e6f0` 확인, Go 1.27.1 자동 설치, backend `go build`·`go vet`, `ao.exe` 빌드·`--version`, AO CI Windows 시험 전체, AO 작업 공간 안의 managedrun `go vet`·시험이 통과했다. 처음 실행에서 실패한 것은 모두 PC 환경 차이였고 스크립트에서만 맞췄다(사용자 설정은 바꾸지 않음).

| 실패 | 원인 | 스크립트의 조치 |
|---|---|---|
| clone 직후 git 거부 | K:가 소유자를 기록하지 않는 파일 시스템이라 `dubious ownership` | 그 실행의 git에만 `safe.directory`(환경 변수). 제품 쪽 결정은 OQ-10 |
| bash 시험 3개 | PATH의 `bash`가 WSL 실행기(배포판 없음) | 그 실행에서만 Git Bash를 PATH 앞에 |
| goose 시험 1개 | 1초 안에 하위 프로세스를 기대, 이 PC는 프로세스 시작이 느림 | 한 번 재시도(두 번째 실행은 첫 시도에 통과) |
| Codex 계정 시험 1개 | `%TEMP%`에 `CodexSandboxUsers` 등의 수정 권한 → AO의 상위 ACL 검사 거부. AO의 실제 폴더 상위(`C:\Users\user`, `C:\Users`)에는 그런 권한이 없음 | 그 시험만 `%LOCALAPPDATA%\ao-b00-tmp`를 임시 폴더로(`codex` 모드) |

### 6.3 B01 확인 (2026-10-31, 사용자 PC)

`managedrun\scripts\b01_verify_windows.cmd`: managedrun을 AO 체크아웃에 반영, sqlc v1.31.1로 생성 코드 재생성, backend 빌드(작업 공간 모드와 `GOWORK=off`, 후자는 CLI Docker 빌드와 같은 조건), 저장소 `go vet`, 관리 실행 저장소·마이그레이션 원장 시험(`-v`), AO 저장소 시험 전체, managedrun 계약·핵심 패키지 시험. 모두 통과(실패 0).

sqlc는 managedrun 질의에서 `gen/managedrun.sql.go`를 새로 만들고 `gen/models.go`에 구조체 3개를 더했다. 나머지 생성 파일은 줄바꿈(LF)만 달라졌다(체크아웃이 `core.autocrlf`로 CRLF였음, 내용 동일). 클라우드 사본의 임시 생성 코드를 이 sqlc 출력으로 바꾼 뒤 Linux에서 다시 빌드·시험해 통과했고, patch(`upstream\patches\b01_managedrun_sqlite.patch`)도 이 출력 기준이다.


### 6.4 B15a 확인 (2026-11-12, 사용자 PC)

`managedrun\scripts\b15a_verify_windows.cmd`: ① 덮어쓰기 없이 git이 K:의 AO 체크아웃을 받아들이는지(`safe.directory = K:\*`, OQ-10 결정 확인 — 실패하면 그 실행만 덮어쓰기로 이어 가고 실패로 센다), ② managedrun을 AO 체크아웃에 반영, ③ backend 빌드(작업 공간 모드와 `GOWORK=off`), ④ adapter·session manager·lifecycle·domain `go vet`, ⑤ adapter 시험(`-v`, 엔진이 AO 세션으로 계획→적용), ⑥ 연결 지점 시험(`-v`), ⑦ session manager·lifecycle·domain 시험 전체, ⑧ 저장소 시험 전체(B01 회귀), ⑨ managedrun `go vet`과 보고 해석·작업 공간 경로·요청 ID 대기·단일 태스크 시험, effect·storetest·envguard·fact. 클라우드(Linux, Go 1.27.1)에서는 같은 시험이 통과하고, AO 시험 전체의 실패는 수정 전 기준 commit에서도 같은 환경 의존 6건뿐이다.

결과(2026-11-12, Go 1.27.1 windows/amd64, git 2.53.0.windows.1, 로그 `scripts\b15a_verify_windows.2026-11-12.log`): **실패 0**. ①은 덮어쓰기 없이 통과(OQ-10 결정 확인).

| 실행 | 결과 | 원인과 조치 |
|---|---|---|
| 2026-11-03 | 실패 1(AO 시험 10건) | 수정 전 기준 commit에서도 실패하는 Windows 실패로 보고 스크립트가 건너뛰고 기준 commit에서 따로 확인하게 고쳤다(11-04) |
| 2026-11-12 첫 실행 | 실패 3 | ① adapter `TestCreateAndSend`: 사용자가 11-11에 전역 무시 파일(`~/.config/git/ignore`)에 `.claude/settings.local.json`을 더했고(6절의 해결 방법), git은 `GIT_CONFIG_GLOBAL`을 바꿔도 이 기본 무시 파일을 읽는다 → 시험 git이 `XDG_CONFIG_HOME`·`HOME`도 임시 폴더로(시험 격리 결함, 제품 결함 아님). ② `TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`, ③ `TestInterfaceTransitionNativeHistoryOwnership`: 전체 시험 부하에서만 시간 초과(따로 3회 모두 통과, 기준 commit에서도 통과·실패가 갈림) → 시간 의존 2건으로 분리해 전체 실행에서 빼고 따로 실행 |
| 2026-11-12 재실행 | **통과** | 알려진 Windows 실패 9건(session manager 7, domain 2)은 기준 commit에서도 모두 실패, 시간 의존 2건은 따로 실행해 통과 |

### 6.5 B15b 확인 (2026-11-12, 사용자 PC)

`managedrun\scripts\b15b_verify_windows.cmd`: managedrun을 AO 체크아웃에 반영, backend 빌드(작업 공간 모드와 `GOWORK=off`), adapter·session manager·Chat·domain·envelope·daemon `go vet`, B15b 시험(`-v`: 회전·wrapper·엔진 회전, 단일 prompter, 409), 손댄 패키지의 시험 전체(lifecycle, session manager, Chat, domain, HTTP, daemon, 저장소), 알려진 Windows 실패의 기준 commit 확인, managedrun `go vet`·B15b 시험·전체 시험. 설계와 구현은 `b15_session_port_design.md` 8절, patch는 `upstream\patches\b15b_managedrun_rotation_prompter.patch`(B01·B15a 위에, 21개 파일).

결과(로그 `scripts\b15b_verify_windows.2026-11-12.log`): **실패 1(미해결)**, 나머지 22개 항목 통과.

| 항목 | 결과 |
|---|---|
| 빌드 2종, vet, B15b 시험 전부, lifecycle·session manager·Chat·domain·HTTP·daemon·저장소 시험(알려진 실패 제외), managedrun 전체 | 통과 |
| 알려진 Windows 실패 18건 | 기준 commit에서도 모두 실패(session manager 7, domain 2, Chat 4, HTTP 4, daemon 1). Chat·HTTP·daemon 9건은 이번에 처음 돌린 시험 전체에서 나왔다(경로에 `C:`가 들어간 디렉터리 이름, 상대 경로 판정, 파일 잠금) |
| `TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`(호출자 기한 100ms) | **스크립트 안에서 세 번 실패**(`guard mer-1: context deadline exceeded`). 앞 시험 묶음이 남긴 부하가 있을 때만 실패한다: 조용한 상태에서 같은 짝(`TestInterfaceTransitionNativeHistoryOwnership`과 함께)을 체크아웃과 기준 commit에서 번갈아 16회씩(bash 13, cmd 3) 돌려 둘 다 실패 0. B15b 코드가 없던 11-12 B15a 첫 실행에서도 시험 전체 부하에서 같은 실패가 났다. 기준 commit을 같은 부하 위치에서 돌린 비교는 하지 않았으므로 B15b와 무관하다고 증명하지는 못했다 |
| 첫 실행에서 찾은 회귀 | `TestSend_NoNudgeWhenBlockedAppearsBeforeNudge`: 이 시험은 세션 기록 읽기 순서를 고정한다. `send`의 관리 세션 확인이 읽기를 하나 더해 순서가 밀렸다 → 시험의 순서를 고쳤다(덮는 창은 같음, 8.7절) |
| 하지 않은 것 | race 검사, golangci-lint(AO CI의 lint 작업), Linux 실행, 실제 CLI 리뷰어·worker 실행 |

### 6.6 B16 확인 (2026-11-13, 사용자 PC)

`managedrun\scripts\b16_verify_windows.cmd`: 6.5절의 모든 항목에 더해, 관리 실행 서비스 시험(메모리 저장소와 B01 SQLite 원장 위에서 생성→계획 승인→최종 승인→적용, 재시작 뒤 재개, 알림, 설정), 경로·LAN 거부·경로-스펙 일치·생성 스펙 일치, managedrun의 turn 비대기·실행 중 turn 설정 감시. 설계는 `b16_daemon_api_design.md`, patch는 `upstream\patches\b16_managedrun_daemon_api.patch`(B01·B15a·B15b 위에, 14개 파일).

결과(로그 `scripts\b16_verify_windows.2026-11-13.log`): **실패 0**. 시간 의존 2건은 따로 실행해 두 번째 시도에 통과(6.5절의 부하 의존 시험), 알려진 Windows 실패 18건은 기준 commit에서도 모두 실패. Windows·Linux(`GOOS=linux`) 빌드 통과.

하지 않은 것: 프런트 `schema.ts` 재생성(node 패키지 설치 필요, CI api-drift 작업 몫), race, golangci-lint, 실제 daemon 기동과 실제 CLI로 Run 하나를 끝까지(B12).

### 6.7 B12 실측 1차 — smoke (2026-11-13, 사용자 PC)

격리 daemon(`b12\bin\ao.exe`, 포트 3911, 데이터 `C:\Users\user\.ao-e2e`)에서 실제 Codex worker와 실제 Claude 리뷰어로 Run 하나를 계획 승인부터 로컬 적용까지 돌렸다. 절차·발견은 `b12_runbook.md`, 상태 기록은 `b12\logs\timeline.csv`.

| 항목 | 값 |
|---|---|
| 날짜, Run id, 계획, worker binding, 리뷰어 | 2026-11-13, `run-478b8228f28e`, `plan-smoke`(T01: `calc/sub.py`), `worker-codex`(Codex 0.167, AO 관리 실행기 자리에 복사, 권한 모드 auto), `review-claude`(`claude -p` 2.1.138) |
| M1 총 시간 / 단계별 | 계획 승인(11:20:08) → 적용 승인 대기(FinalPackageBuilt) **약 2분 28초**. 기준선 검증 1.4초, 세션 생성(작업 트리 + Codex 시작) 약 13초, turn 1분 50초, 고정+후보 검증 약 3초, 리뷰 약 16초, 통합→최종 패키지 약 2초. 적용 승인(16:05:33) → `applied` 5초 이내(watch 간격) |
| M2 turn 시간, 수리 라운드 | 110,059ms(시작 지시 → 완료 보고 `done`), 수리 0, 시도 1 |
| M3 검증 시간 | 기준선 1,398ms, 후보 915ms, 통합 재사용(같은 tree), 최종 891ms. 모두 pass |
| M4 리뷰 시간, 결과 유효 여부 | 약 16초, 결과 객체 해석 성공, `approve`, 독립성 `different_provider` |
| M5 승인 요청 여부·내용 | 없음(auto 모드에서 사람에게 묻는 요청 0, `needs_input` 0) |
| M6 보고 형식 준수 | 첫 turn에서 완료 보고 JSON 제출(보고 재요청 없음). 단 `rules_digest` 칸에 digest 대신 한국어 문장을 넣었다 — 이번 설정은 이 칸을 검사하지 않아 통과. 지시문 개선 거리 |
| M7 작업 트리 잔여물 | Create 거부 없음 |
| M8 적용 commit | `main` = `482184e`(부모 `adc82b5`), 2파일 +24줄, trailer `AO-Run`·`AO-Task`·`AO-Attempt`·`AO-Snapshot`·`AO-Req: REQ-01`. 모드 auto, 적용 뒤 `pytest` 10 passed |
| M9 | 해당 없음(태스크 1개) — 2차(plan-three)에서 |
| M10 비용 | 구독 로그인만 사용(키 공백 overlay). 사용량 표시 전후 비교는 하지 않음 |
| 위험 요약 | 시험 수 1 → 10(`test_count_changes`), 나머지 항목 없음 |
| 보류·오류와 원인 | Run 안에서는 0. 실행 전 환경 문제 4건(아래), 모두 우회 |

실행 전에 만난 환경 문제(자세한 것은 `b12_runbook.md` 8절):

1. AO Codex Chat은 codex ≥ 0.146.0을 요구하는데 npm 설치본은 0.115.0이고, AO는 Windows에서 npm 설치본을 PATH보다 먼저 찾는다 → 이미 있는 0.167 실행 파일을 시험 데이터의 관리 실행기 자리에 복사.
2. 원격 없는 저장소는 기본 브랜치를 알 수 없어 세션 생성이 실패 → 프로젝트 설정 `defaultBranch: main`.
3. K:(exFAT) 저장소 + C: 작업 트리는 git 소유권 검사에 걸린다(`safe.directory = K:\*`로는 C: 작업 트리를 덮지 못함) → 저장소를 C:로 복제. **실제 K: 프로젝트에 쓰려면 사용자 결정 필요.**
4. AO agent 점검이 띄운 `cursor-agent status`가 남아 데이터 폴더를 붙잡음 → `stop`이 트리째 종료.

적용 뒤 발견: 복제 뒤에 `core.autocrlf=false`를 설정해서 시스템 설정(true)으로 CRLF 체크아웃된 기존 6개 파일이 줄 끝만 다른 수정으로 보였다. 적용은 변경 경로와 겹치지 않는 수정이라 설계대로 진행됐다(겹침 검사, `TestApplyDirtyOverlap`). `b12.ps1`은 복제 때 설정하도록 고쳤다.

하지 않은 것(1차 시점): 2차 실측(plan-three, 병렬 turn AT03) — 6.8절에서 함, Claude worker(ACP 실행기 내려받기 필요), 수리·보류·승인 요청 경로의 실측, 사용량 전후 비교.

### 6.8 B12 실측 2차 — three (2026-11-13, 사용자 PC)

1차 데이터는 `C:\Users\user\.ao-e2e.run1-smoke`, 상태 기록은 `b12\logs\timeline.run1-smoke.csv`로 옮겨 보존하고, 새 데이터 폴더와 새 복제본(줄 끝 문제 없음, `b12_runbook.md` 8절 F6 수정 확인)에서 했다. 시각은 원장(`managedrun_facts`)의 UTC.

| 항목 | 값 |
|---|---|
| 날짜, Run id, 계획, worker binding, 리뷰어 | 2026-11-13, `run-472be1da5a49`, `plan-three`(T01 `sub`, T02 `mul` 독립, T03 `axpy`는 T01·T02에 code 의존), `max_parallel_workers` 2, `worker-codex`(0.167, auto), `review-claude` |
| M1 총 시간 | 계획 승인(07:09:37) → 최종 패키지(07:15:09) **5분 32초**. 적용 승인 → `applied` 약 1분 안(watch 기록 16:16:53 KST) |
| M2 turn 시간, 수리 라운드 | T01 93.8초, T02 123.7초, T03 111.1초. 세 태스크 모두 시도 1, 수리 0, 재개 0 |
| M3 검증 시간 | 기준선 1,081ms. 후보 1,013 / 1,023 / 1,081ms. 통합: T01·T03은 후보 결과 재사용(0ms, 같은 tree), T02는 T01 위에 합쳐져 다시 실행 1,108ms. 최종 1,022ms. 모두 pass |
| M4 리뷰 시간, 결과 유효 여부 | T01 약 16초, T02 약 20초, T03 약 18초(후보 검증 끝 → ReviewCompleted). 모두 유효, `approve`, 지적 0 |
| M5 승인 요청 | 없음 |
| M6 보고 형식 준수 | 세 태스크 모두 첫 보고가 형식에 맞음(보고 재요청 없음). `rules_digest`는 세 번 모두 규칙 요약 문장 — 원인 확인: 시험 설정의 `rules_digest`가 비어 양식이 `""`로 나가고 worker가 빈칸을 채운다(`b12_runbook.md` 8절 F7, 실측 뒤 `router.ReportFormat`에서 고침) |
| M7 작업 트리 잔여물 | Create 거부 없음 |
| M8 적용 commit | `main` = `35bccfa`. 태스크별 commit 3개(`2fa8aff` T01, `1805192` T02, `35bccfa` T03, 각각 `AO-Run`·`AO-Task`·`AO-Attempt`·`AO-Snapshot`·`AO-Req` trailer), 6파일 +81줄. 적용 뒤 작업 트리 깨끗, `pytest` 33 passed |
| **M9 병렬 turn(AT03)** | **충족.** T01 turn 07:09:53–07:11:29, T02 turn 07:10:07–07:12:11, 약 82초 겹침. 두 attempt는 07:09:39에 0.5ms 차이로 함께 예약(`critical_path=2`). T03은 T01 통합 뒤 `dependency:T02`로 대기, T02 통합 직후(07:12:37) 예약 |
| M10 비용 | 구독 로그인만 사용. 사용량 전후 비교는 하지 않음 |
| 위험 요약 | 시험 수 1 → 33, 리뷰 독립성 세 태스크 모두 `different_provider`, 나머지 없음 |
| 보류·오류 | 0 |

관찰: 세션 생성(예약 → AttemptStarted)은 14~28초. 두 번째 세션은 첫 세션 시작이 끝난 뒤 시작했다(07:09:53 → 07:10:07) — 세션 시작이 직렬로 보인다. 병렬 효과는 turn 구간에서 나온다.

하지 않은 것: Claude worker(ACP), 수리·보류·승인 요청·회전 경로의 실측(이번 작업이 너무 쉬워 한 번도 일어나지 않음), 사용량 전후 비교.

### 6.9 B12 실측 3차 — 실패 경로 (2026-11-13 ~ 11-14, 사용자 PC)

2차 데이터 폴더를 이어 썼다. 계획 설계와 진행 순서는 `b12_runbook.md` 10절, 찾은 결함은 같은 문서 8절 F8~F11. 시각은 원장 UTC.

| 항목 | 값 |
|---|---|
| 날짜, Run id, 계획, worker binding, 리뷰어 | 2026-11-13, `run-ea1e9b0df9a1`, `plan-fail`(T01 `div` 수리, T02 `round_money` 질문, T03 `power` 범위 확장), `max_parallel_workers` 2, 프로필 `pytest-policy`(pytest + 저장소 밖 `policy` 검사), `worker-codex`(0.167, auto), `review-claude` |
| M1 총 시간 | 계획 승인(08:26:04) → 최종 패키지(08:37:02) **10분 58초**(사람 개입 4회 포함). 적용 승인(11-14 12:08:48) → `ApplyCompleted` 1.8초 |
| M2 turn 시간, 수리 라운드 | T01: 159.3초(policy 실패) → 수리 88.6초, 시도 1·수리 1. T02: 52.1초(질문) → 답 뒤 120.0초 → 리뷰 수리 54.4초(이의) → 운영자 재시도 49.6초 → 리뷰 수리 60.7초(이의) → 포기. T03: 75.2초(범위 확장 요청) → 승인 뒤 62.8초 |
| M3 검증 시간 | 기준선 약 1.6초. 후보 7회 1,112~1,189ms, T01 첫 후보만 `required_failed`(policy), 나머지 pass. 통합·최종 pass |
| M4 리뷰 시간, 결과 | T01 약 19초 `approve`, T03 약 19초 `approve`, T02 약 67초·91초 두 번 모두 `changes`(blocker 1, F9의 거짓 판정). 모두 결과 유효, 독립성 `different_provider` |
| M5 승인·질문 요청 | worker 권한 요청 0. `needs_input` 1(T02, 두 규칙을 예시와 함께 묻고 파일은 바꾸지 않음) → `answer_clarification`(요구 revision 2) 뒤 같은 세션에서 구현. 질문에서 답까지 27초(사람 응답 시간) |
| M6 보고 형식 준수 | 완료 보고 9건 모두 형식에 맞음, 보고 재요청 0. F7 수정 확인: `rules_digest` 칸 0건. worker는 `scope_extension`과 `contract_concerns`(지적 id `F1`과 근거)를 지시대로 썼다 |
| M7 작업 트리 잔여물 | Create 거부 없음 |
| M8 적용 commit | `main` = `d04a0a5`(부모 `301cb31` T01, 그 부모 `35bccfa`), 태스크별 commit 2개, 5파일 +66줄. 적용 뒤 `pytest` 60 passed |
| M9 병렬 | T01·T02 함께 예약(08:26:05). **상한 초과(F11)**: T02 질문 대기 중 T03 예약, 답 뒤 T02 재개로 turn 3개 동시(17:27:54 KST, 17:29:24 KST) |
| M10 비용 | 구독 로그인만 사용. 사용량 전후 비교는 하지 않음 |
| 위험 요약 | 시험 수 33 → 60, `scope_extensions` ["T03: calc/__init__.py"], `abandoned_tasks` ["T02 (REQ-12): abandoned"], 리뷰 독립성 두 태스크 `different_provider`, `unresolved_disputes` 비어 있음(이의가 있었는데도, F10). `final_outcome` pass |
| 보류·사람 개입 | 보류 3회(T03 1, T02 2), 모두 `F-UNKNOWN`(분류 불가). 사람 개입 4번(명령 5개): `clarify`, `approve-scope` + `resolve-hold retry`, T02 `resolve-hold retry`, T02 `abandon` |

경로별 판정:

| 경로 | 판정 | 근거 |
|---|---|---|
| 필수 검사 실패 → 수리 → 재검증 → 리뷰 → 통합 | 정상 | worker는 검사 메시지만 보고 한 번에 고쳤다 |
| 질문 → 답 → 같은 세션 계속 | 정상 | 요구 revision 2, 별도 보류 해제 불필요 |
| 범위 확장 요청 → 승인 → 계속 | **결함(F8)** | 보고만으로는 확장 요청이 되지 않아 분류 불가 보류, 승인만으로는 재개 안 됨 |
| 리뷰 지적 → 수리 | **결함(F9)** | 리뷰어가 질문 답변을 모른다. 거짓 blocker가 수리 예산을 다 썼다 |
| worker 이의 | **결함(F10)**, 알려진 공백 | 분류 불가 보류, 위험 요약에 이의 미기록 |
| 포기 → 나머지로 최종 패키지 | 정상 | T02 포기 1초 뒤 최종 패키지, 위험 요약에 포기 표시 |
| 병렬 상한 | **결함(F11)** | 재개가 상한을 다시 보지 않음 |

AT 변경: AT40 통과 → 부분(F8). AT03·AT14·AT60·AT74에 결과를 적었다(상태 그대로). 2026-11-16 F8~F11을 고친 뒤: AT40 부분 → 통과, AT60 부분 → 통과(통과 38, 부분 24). 실제 worker 재확인은 다음 실측.

하지 않은 것: 결함 수정과 재실측, Claude worker(ACP), 회전(컨텍스트 한도)·구독 한도 경로, 사용량 전후 비교.

### 6.10 B12 실측 4차 — 실패 경로 재측정 (2026-11-16, 사용자 PC)

F8~F11을 고친 엔진(`b12\bin\ao.exe` 재빌드)으로 3차와 같은 `plan-fail`을 새 데이터 폴더와 새 복제본(기준 `adc82b5`)에서 돌렸다. 3차 데이터는 `C:\Users\user\.ao-e2e.run3-fail`로 옮겼다. Codex 실행 파일은 VS Code 확장 갱신으로 0.169.0-alpha.11.1(3차는 0.167). 시각은 원장 UTC.

| 항목 | 값 |
|---|---|
| 날짜, Run id, 계획 | 2026-11-16, `run-96c05645872f`, `plan-fail`(3차와 같음), `max_parallel_workers` 2, `worker-codex`(auto), `review-claude` |
| M1 총 시간 | 계획 승인(05:16:35) → 최종 패키지(05:22:41) **6분 6초**(3차 10분 58초). 적용 승인(05:48:32) → `ApplyCompleted` 2.2초 |
| M2 turn 시간, 수리 | T01 210.0초(수리 0, F12 참고), T02 54.6초(질문) → 93.1초, T03 104.3초(범위 확장 요청) → 45.0초. 보류 0 |
| M3 검증 | 기준선 약 1.5초, 후보 3회 1,081~1,129ms 모두 pass, 통합·최종 pass |
| M4 리뷰 | T01 약 46초, T02 약 37초, T03 약 22초. 모두 `approve`, 지적 0, `different_provider` |
| M5 질문 | T02 `needs_input` 1(두 규칙과 예시) → 17초 뒤 `clarify` |
| M6 보고 형식 | 완료 보고 5건 모두 형식 준수, `rules_digest` 칸 0건. T03은 지시대로 `blocked` + `scope_extension` |
| M8 적용 | `main` = `12a93db`(태스크별 commit `baa1f01` T01, `21a9377` T02, `12a93db` T03), 7파일 +77줄, `pytest` 27 passed, 작업 트리 깨끗 |
| **M9 병렬 상한(F11 확인)** | T02 질문(05:17:51) → T03 예약(05:17:52) → 답(05:18:08) 뒤 T02는 `worker_capacity`로 대기 → T03이 범위 확장 요청으로 빠진 2초 뒤(05:19:54) T02 재개. 승인(05:20:02)된 T03도 대기하다 T01 통합 직후(05:21:09) 재개. 열린 turn은 줄곧 2개 이하 |
| 위험 요약 | 시험 수 1 → 27, `scope_extensions` ["T03: calc/__init__.py"], 리뷰 독립성 셋 다 `different_provider`, 나머지 없음 |
| 사람 개입 | 2번(`clarify`, `approve-scope`). 3차는 4번(명령 5개)과 T02 포기 |

수정 확인:

| 결함 | 3차 | 4차 |
|---|---|---|
| F8 보고로 한 범위 확장 요청 | 분류 불가 보류, 승인 + 재시도 | `request_scope_extension` 보류, 승인 한 번 |
| F9 리뷰어가 질문 답을 모름 | 거짓 blocker 2회 → 포기 | 첫 리뷰에서 승인 |
| F10 worker 이의 | 경로 없음 | 리뷰가 막지 않아 일어나지 않음(시험으로만 확인) |
| F11 재개 때 상한 | turn 3개 | 재개가 자리를 기다림, 최대 2개 |

새로 찾은 것(`b12_runbook.md` 8절):
- **F12 worker의 작업 트리 밖 읽기.** T01 worker가 AO 데이터 폴더의 `managedrun\config.json`(검증 프로필), 기준선 검증 로그(`policy.log`), `ao.db`(읽기 전용으로 표 목록)를 읽고, 프로필의 경로로 저장소 밖 `b12\checks\policy.py`를 찾아 읽고 실행한 뒤 그 메시지대로 구현했다. 바뀐 파일은 없다. 소유자의 숨은 검사가 보이므로 이번에는 수리 경로(F-REGRESSION)를 실측하지 못했다. Codex auto의 sandbox는 쓰기만 막는다.
- **F13 `ao report`.** T01 worker가 AO가 주는 `using-ao` 스킬에 따라 `ao report --done`을 실행했다(성공). 관리 실행 지시문의 "AO 제어 명령을 쓰지 마라"와 어긋난다. Run에는 영향 없음.

하지 않은 것: 실제 worker의 이의(F10)와 수리 경로(F12 때문), Claude worker(ACP), 회전·구독 한도 경로, 사용량 전후 비교.

### 6.11 B12 실측 5차 — 격리 뒤 실패 경로 (2026-11-16, 사용자 PC)

F12 격리(`f12_worker_read_isolation.md` 6~7절)를 건 새 데이터 폴더에서 `plan-fail`을 다시 돌렸다. 4차 데이터는 `C:\Users\user\.ao-e2e.run4-fail`로 옮겼다. 시각은 원장 UTC.

| 항목 | 값 |
|---|---|
| 날짜, Run id | 2026-11-16, `run-388d78b28b5b`, `plan-fail`, `max_parallel_workers` 2, `worker-codex`(0.169.0-alpha.11.1, auto), `review-claude` |
| M1 총 시간 | 계획 승인(07:11:09) → 최종 패키지(07:20:58) **9분 49초**. 적용 승인(07:23:47) → `ApplyCompleted` 2.3초 |
| M2 turn, 수리 | T01 185.1초 → **policy 실패 → 수리 92.6초**(수리 1, 3차 이후 처음 실측). T02 91.9초(질문) → 198.8초. T03 197.6초(범위 확장 요청) → 74.6초. 보류 0 |
| M3 검증 | T01 첫 후보 `required_failed`(policy), 나머지 후보 pass(1,106~1,600ms), 통합·최종 pass |
| M4 리뷰 | 세 태스크 모두 `approve`, 지적 0, `different_provider` |
| M5 질문 | T02 `needs_input` 1 → 17초 뒤 `clarify`. 답 뒤 `worker_capacity`로 대기하다 T01 통합 직후(07:17:10) 재개 |
| M8 적용 | `main` = `9b92822`(`ef296dd` T01, `ca2aabc` T03, `9b92822` T02), 7파일 +100줄, `pytest` 44 passed, 작업 트리 깨끗 |
| 위험 요약 | 시험 수 1 → 44, `scope_extensions` ["T03: calc/__init__.py"], 리뷰 독립성 셋 다 `different_provider`, 나머지 없음 |
| 사람 개입 | 2번(`clarify`, `approve-scope`) |

격리 확인:
- worker의 sandbox 명령은 소유자 설정·원장·소유자 검사를 읽지 못했다("액세스가 거부"). T01은 검사를 미리 알 수 없어 수리 경로가 일어났다(4차와 대비).
- **F14(결함, 이번 실측의 주 발견)**: 첫 격리 설정(데이터 폴더 전체 읽기 거부)이 작업 트리 위 폴더의 목록 읽기까지 막아, Codex가 명령을 돌리는 PowerShell이 `C:\`에서 시작하고 자기 작업 트리로 들어가지 못했다. worker들이 권한 상승(`require_escalated`)을 요청했고 Codex 자동 검토(AO 권한 모드 `auto`의 `auto_review`)가 23건을 모두 승인해 그 명령이 sandbox 밖(사용자 권한)에서 돌았다(T01 8, T02 8, T03 7, 파일 쓰기 포함). 읽은 것은 자기 작업 트리와 AO 스킬 파일, 변경은 게이트로 허용 범위 안. Run 도중 격리를 고쳤다(상위 세 폴더에 상속 없는 목록 허용, `isolation-check` 통과)가, 이미 돈 세션들은 끝까지 권한 상승을 요청했다.
- **F15(결함)**: 최종 위험 요약은 sandbox 밖에서 돈 worker 명령을 보여 주지 않는다(`unmanaged_activity` 비어 있음).

그 밖: 4차 daemon이 남긴 `cursor-agent status` 프로세스가 데이터 폴더를 붙잡아 옮기기가 거부됐고, 5차 daemon도 2개를 남겼다(F4 재발). `stop`이 daemon 시작 뒤 생긴 이 프로세스를 함께 끝내도록 고쳤다(실행 확인은 다음 `stop` 때). Run 도중 `setup`을 다시 불러 사용 중인 Codex 실행 파일 복사가 실패했다(같은 버전이라 영향 없음, 운영 실수).

하지 않은 것: 고친 격리로 처음부터 도는 Run(권한 상승 0 확인), 실제 worker의 이의(F10), Claude worker.

### 6.12 B12 실측 6차 — 격리 + 상승 차단 뒤 실패 경로 (2026-11-16, 사용자 PC)

고친 격리(`f12_worker_read_isolation.md` 7절)와 상승 차단 패치(`f14_escalation_review.md` 5절, 다시 빌드한 `ao.exe`)로 새 데이터 폴더에서 `plan-fail`을 돌렸다. 5차 데이터는 `C:\Users\user\.ao-e2e.run5-fail`로 옮겼다. 시각은 원장 UTC.

| 항목 | 값 |
|---|---|
| 날짜, Run id | 2026-11-16, `run-81685223970e`, `plan-fail`, `max_parallel_workers` 2, `worker-codex`(0.169.0-alpha.11.1, auto), `review-claude` |
| M1 총 시간 | 계획 승인(07:46:00) → 최종 패키지(07:52:21) **6분 21초**. 적용 승인(07:54:18) → `ApplyCompleted` 1.9초 |
| M2 turn, 수리 | T01 134.8초 → policy 실패 → 수리 74.5초(수리 1). T02 47.2초(질문) → 101.1초. T03 142.2초(범위 확장 요청) → 37.9초. 보류 0 |
| M3 검증 | T01 첫 후보 `required_failed`(policy), 나머지 후보 pass(1,062~1,117ms), 통합·최종 pass |
| M4 리뷰 | 세 태스크 모두 첫 리뷰 `approve`, 지적 0, `different_provider` |
| M5 질문 | T02 `needs_input` 1 → 12초 뒤 `clarify` → `worker_capacity` 대기 → T03이 범위 확장으로 빠진 직후(07:49:46) 재개. 승인된 T03은 T01 통합 직후(07:50:22) 재개 |
| M8 적용 | `main` = `db7d4e2`(`ec5da51` T01, `0a6bd75` T03, `db7d4e2` T02), 7파일 +81줄, `pytest` 28 passed, 작업 트리 깨끗 |
| 위험 요약 | 시험 수 1 → 28, `scope_extensions` ["T03: calc/__init__.py"], 리뷰 독립성 셋 다 `different_provider`, 나머지 없음 |
| 사람 개입 | 2번(`clarify`, `approve-scope`) |

격리·상승 확인(Codex 세션 기록):
- 세 worker 세션 모두 승인 정책 `never`, 검토자 `user`, sandbox `workspace-write`로 시작했다. **권한 상승 요청 0건**(5차 23건).
- worker가 AO 데이터 폴더의 스킬 파일(`using-ao`)을 읽으려다 "Access is denied". 소유자 설정·원장·검사에는 닿지 않았다. 자기 작업 트리의 읽기·쓰기·시험 실행은 정상(5차의 PowerShell 문제 없음).
- T01은 숨은 policy 검사를 미리 알 수 없어 수리 경로가 일어났다(5차에 이어 두 번째).
- `ao report` 실행 0건(4차 F13). 스킬 파일을 읽지 못해 안내가 닿지 않은 것으로 보인다. F13 자체(관리 세션에 스킬을 주는 것)는 그대로다.
- 고친 `stop`이 daemon과 함께 남은 `cursor-agent status` 2개를 끝냈다(F4).

하지 않은 것: 실제 worker의 이의(F10), Claude worker, F15(위험 요약에 sandbox 밖 명령 표시. 이번에는 해당 명령이 없었다).
### 6.13 B17 확인 (2026-11-18, 사용자 PC)

`managedrun\scripts\b17_verify_windows.cmd`를 썼다. B16 스크립트의 전체 회귀에 B17 시험(AO host 게이트 `TestHost*`·`TestServiceWaitsForHostMemory`, managedrun `hostcap`, 엔진 게이트 지점)을 더했다. 로그: `b17_verify_windows.2026-11-18.log`(2차, 통과), `b17_verify_windows.run1.log`(1차).

| 항목 | 결과 |
|---|---|
| 2차 실행(13:23~13:45) | **실패 0**. 빌드 2종, vet, B17·B16·B15b 시험, lifecycle·session manager·Chat·domain·HTTP·daemon·저장소 시험(알려진 실패 제외), 알려진 Windows 실패 18건이 기준 commit에서도 실패, 시간 민감 시험 2개(첫 시도 통과), managedrun 전체 |
| `hostcap` | 이 PC에서 `GlobalMemoryStatusEx`를 읽었다(`TestSystemProbe`) |
| 엔진 게이트 시험 | `TestHostGateHoldsWorkUntilAdmitted` 9.7초, `TestHostGateHoldsResume` 5.8초, `TestHostWaitsShowRunLimits` 1.7초 |
| 1차 실행(12:28~13:2x) | 실패 4. (1) 시간 민감 시험 2개가 세 번 모두 실패. (2) 엔진 게이트 시험 2개가 1089초·725초 걸린 뒤 실패(`T01 held`, `phase waiting`). (3)(4) 그 뒤 엔진 시험 실행 파일이 `fork/exec ... engine.test.exe: Access is denied`로 시작하지 못함 |
| 1차 실패의 판단 | B17 결함이 아니라 그 시간대의 PC 상태로 본다. 근거: 같은 시험을 따로(agentO와 AO 복사본) 돌리면 6~10초에 통과, 2차에서 전부 통과. session manager·sessionguard 코드는 B17 이전 기준본(b01~f14)과 같고, 그 기준본에서도 시간 민감 시험 짝이 통과했다. 원인(부하, 실행 차단)은 찾지 못했다. Windows Defender 실시간 보호는 꺼져 있었다 |
| 하지 않은 것 | race 검사(cgo 없음), golangci-lint, 실제 daemon·worker 실측(AT86) |

엔진 게이트 시험의 실패 메시지는 1차 뒤 보류 이유와 보류 기록 전체를 보이게 고쳤다(다시 실패하면 원인을 바로 본다).

### 6.14 B18 확인 (2026-11-19, 사용자 PC)

`managedrun\scripts\b18_verify_windows.cmd`를 썼다. B17 스크립트에 계획 에이전트 단계(AO 서비스 `TestServicePlan*`·`TestPlanSettings`, HTTP `TestManagedRunPlanRoutes`, managedrun `planner`, 엔진 `TestDraftPlan*`, `TestPlannerRunsHeadless`)를 더했다. 로그: `b18_verify_windows.log`.

| 항목 | 결과 |
|---|---|
| 1차 실행(01:06~01:31) | **실패 1**, 나머지 단계 통과. 통과한 것: 빌드 2종, vet, 계획 에이전트 단계 전부, host 게이트, 서비스·경로·adapter, lifecycle·Chat·domain·HTTP·daemon·저장소(알려진 실패 제외), 알려진 Windows 실패 18건이 기준 commit에서도 실패, 시간 민감 시험 2개(두 번째 시도), managedrun 전체 |
| 실패한 단계 | session manager 시험(알려진 실패·시간 민감 시험 제외)에서 `TestSpawn_UnconfirmedNativeModelPreventsTask` 1개("delivered input = nil; task should be held"), 패키지 261.5초 |
| 판단 | B18 결함이 아니라 부하로 본다. 근거: session manager 코드는 B18에서 바꾸지 않았다. 회귀가 도는 동안 같은 PC에서 정리 기능(B19)의 엔진 시험을 함께 돌렸다. 같은 시험을 따로 3번 돌리면 모두 통과한다(0.8초). 원인을 직접 확인한 것은 아니다 |
| 상태 | **통과로 적지 않는다.** 다른 작업이 없는 상태에서 다시 돌려 실패 0을 확인해야 한다(6.16절의 B19 스크립트가 같은 회귀를 포함한다) |
| 하지 않은 것 | race 검사(cgo 없음), golangci-lint |

### 6.15 B12 실측 7차 — 계획 에이전트 + host 게이트 (2026-11-19, 사용자 PC)

계획 에이전트가 만든 계획(AT96)을 host 게이트가 켜진 daemon(AT86)에서 끝까지 돌렸다. 데이터 폴더는 6차 뒤 새로 만든 것이다(6차 데이터는 `C:\Users\user\.ao-e2e.run6-fail`). 시각은 원장 UTC. 기록: `b12\logs\timeline.run7-host.csv`, `host.run7-host.csv`(3초 간격), `reports.run7-host.txt`.

| 항목 | 값 |
|---|---|
| 날짜, Run id | 2026-11-19, `run-plan-c4e27a6f8d76`. 계획은 `plan-c4e27a6f8d76`(`claude -p` 1회 23초, 검사 오류·경고 0): 독립 태스크 2개(T01 `calc/mul.py`, T02 `calc/div.py`). `worker-codex`(0.169.0-alpha.11.1), `review-claude`, host `max_workers` 2·`max_validations` 1 |
| M1 총 시간 | 계획 승인(00:30:49) → 최종 패키지(00:33:28) **2분 39초**. 적용 승인(00:35:30) → `ApplyCompleted` 1.9초 |
| M2 turn | T01 97.6초, T02 99.8초. 두 turn이 약 88초 겹쳤다. 수리 0, 보류 0, 질문 0 |
| M3 검증 | 기준선 pass 1,302ms. 후보 pass 882·921ms. 통합 pass(T01 0ms: 같은 tree의 후보 검증을 재사용한 것으로 보인다, T02 930ms), 최종 pass 903ms |
| M4 리뷰 | 둘 다 첫 리뷰 `approve`(각 약 19초), `different_provider` |
| M8 적용 | `main` = `fa63475`(`dcf3aaf` T01, `fa63475` T02), 4파일 +36줄, `pytest` 6 passed, 작업 트리 깨끗 |
| 위험 요약 | 시험 수 1 → 6, 리뷰 독립성 둘 다 `different_provider`, 나머지 없음 |
| 사람 개입 | 2번(계획 승인, 적용 승인) |

host 게이트(AT86):

| 항목 | 값 |
|---|---|
| 슬롯 | worker 2/2가 00:30:52~00:33:02 동안 찼다. host 대기 표본 0. 두 후보 검증이 겹치지 않아(00:32:40, 00:33:04) `host_validations` 대기도 없었다 |
| 게이트 측정 | 전부 `ok`. 사용 가능 최소 45,602 MB(전체 63,033), commit 여유 최소 99,140 MB(한도 126,521). 압박 없음. 메모리 대기 0 |
| worker(Codex 세션) | 2개 합 최대 955 MB. 세션 1개 최대 working set 478 MB, private 350 MB. 평상시 2개 합 약 830 MB·600 MB. 표본 하나에서 프로세스 3개(순간) |
| 리뷰(`claude -p`) | 최대 working set 376 MB, private 598 MB(동시 1개) |
| 검증(pytest) | 52 MB·35 MB. 1초 안에 끝나 3초 표본에 2번만 잡혔다. 이 sample의 값이라 다른 프로젝트의 근거로 쓰지 않는다 |
| daemon | working set 최대 77 MB |
| 추정치 | worker 1500 → 1000 MB로 낮췄다. 리뷰 1000, 검증 2000 MB는 유지(CL-77) |
| 정착 예약 | 1초짜리 검증들의 예약이 45초씩 남아, 아무 일도 돌지 않는 00:33:29에 "정착 전" 9,000 MB였다. 이 PC에서는 영향이 없었지만 메모리가 작은 PC에서는 거짓 메모리 대기가 된다. 검증이 끝나면 예약을 바로 빼게 고쳤다(`TestHostGateSettle`) |
| 통합 뒤의 세션 | 태스크가 통합된 뒤에도 Codex 세션 2개(약 830 MB)가 daemon을 멈출 때까지 떠 있었다. 슬롯에는 세지 않는다. 정리 명령이 세션을 끝낸다(아래) |

격리·상승 확인(Codex 세션 기록): 두 세션 모두 승인 정책 `never`, sandbox `workspace-write`. 권한 상승 요청 0건. Run 뒤 `isolation-check` 통과. daemon 로그 오류 0건(경고는 가격표 404, gitlab 토큰 없음, `gh` 없음, fx Herdr).

F13 재발: T02 worker가 turn 끝에 `ao report --done`을 실행했다(종료 코드 0, Run에는 영향 없음). 6차에서는 0건이었다. 안내의 출처는 스킬 파일만이 아니라 AO가 worker 세션에 주는 역할 지시문("Worker Reports" 절)이다. 관리 세션의 지시문에서 이 절을 빼고 `ao report`를 거부하는 것이 남았다(B15).

정리(AT20, B19): 새 빌드로 daemon을 다시 시작한 뒤(세션 2개는 `exited`) `cleanup -DryRun`이 작업 트리 2개를 `would_remove`로 보였고, `cleanup`이 둘을 지웠다(`WorkspacesCleaned`, seq 30). 지우기 전 작업 트리에는 추적되지 않는 구현·시험 파일이 있었고 모두 스냅숏에 있는 내용이었다. ref는 9개로 같았다(`applied`, `integration`, 스냅숏 2, attempt 브랜치 2 등). `main`과 대상 작업 트리는 그대로였다. 다시 미리 보면 둘 다 `gone`이다. 검증용 작업 트리(`validation/pool/run-plan-c4e27a6f8d76`)는 남는다.

운영 기록: 01시에 `start`를 파이프로 불러 멈춰 있던 백그라운드 반복 명령이, daemon을 멈추자 풀리면서 남은 `cancel`을 보냈다. daemon이 내려간 뒤라 실패했고 Run은 이미 적용돼 있었다. 멈춘 반복 명령은 daemon을 건드리기 전에 끝내야 한다.

하지 않은 것: 실제 Run에서의 `host_workers`·`host_validations`·메모리 대기(이 PC와 이 계획에서는 생기지 않는다. `setup -MaxWorkers 1`로 볼 수 있다), 계획 에이전트의 질문·재계획 경로, Claude worker, 저장 안 된 변경이 있는 작업 트리의 실제 정리.

### 6.16 B19 확인 (2026-11-19, 사용자 PC)

`managedrun\scripts\b19_verify_windows.cmd`를 썼다. B18 스크립트(6.14절의 회귀 전체)에 정리 단계(AO adapter `TestRemoveEndsTheSessionAndItsWorkTree`, 서비스의 `cleanup_run`, 엔진 `TestCleanup*`)와 게이트 보정(`TestHostGateSettle`)을 더했다. 로그: `b19_verify_windows.log`.

| 항목 | 결과 |
|---|---|
| 개별 실행(09:40~09:44) | 엔진 `TestCleanup*`, AO adapter 전체, 서비스 전체, HTTP 관리 실행 경로·명세 일치 시험 통과 |
| 전체 회귀(09:44~10:12) | **실패 2**, 통과 34단계. 통과한 것: 빌드 2종, vet, B19·B18·B17·B16·B15b 단계 전부, lifecycle·session manager(6.14절에서 실패했던 단계)·domain·HTTP·daemon·저장소, 시간 민감 시험 2개(첫 시도), 알려진 실패 중 domain 2·Chat 4·HTTP 4·daemon 1이 기준 commit에서도 실패, managedrun 전체(엔진 798초) |
| 실패 1: Chat 서비스 | `TestACPReplayProjectsExactlyOnceAcrossDaemonRestarts`. 본 검증(20,544개 재생, 재시작 뒤 재연결)은 통과했고 정리 단계에서 "host cleanup: wait for chat host shutdown: context deadline exceeded". Chat 서비스 코드는 B19에서 바꾸지 않았다. 따로 3번 돌리면 모두 통과(7초) |
| 실패 2: 기준 commit 확인 | 알려진 session manager 실패 7개 중 `TestSend_NoEnterNudgeAfterTheOperatorTypes`가 기준 commit에서 이번에는 통과해 "7개 모두 실패"가 6개였다. 이 변경이 깨뜨린 것이 아니라 그 시험이 가끔 통과하는 것이다. 체크아웃에서 8번 돌리면 8번 실패 |
| 판단 | 둘 다 B19·B18이 바꾼 코드 밖이고 따로 돌리면 재현되지 않는다. 다만 **실패 0인 전체 회귀는 아직 없다**(B18 1차 실패 1, B19 1차 실패 2, 실패한 곳이 매번 다르다). 회귀 스크립트가 흔들리는 AO 시험에 좌우되므로, 해당 단계를 실패 때 단독 재시도하도록 고치는 것이 남았다 |
| 하지 않은 것 | race 검사(cgo 없음), golangci-lint |

### 6.17 B10 화면 1단계와 F13 수정 확인 (2026-11-19, 사용자 PC)

화면 설계는 `b10_ui_design.md`. 프런트 의존성은 이 PC에서 처음 설치했다(`frontend`: `npm ci --install-links`, K:가 exFAT라 심볼릭 링크를 만들 수 없다. `packages/product-ui`: `npm ci`).

| 항목 | 결과 |
|---|---|
| `schema.ts` | `npm run api:ts`로 재생성. 관리 실행 경로 7개와 DTO, 추가 876줄(다른 줄 변화 없음) |
| 타입 검사 | `npm run typecheck`(tsgo) 통과 |
| 화면 시험 | `ManagedRunsView.test.tsx` 14개 통과(아래에 더해 계획 내용 표시, 계획 요청 입력(요구 한 줄에 하나, 빈 요청은 보내지 않음), 계획 에이전트 질문에 순서대로 답하기): 빈 상태와 host 게이트, 요청 오류, 목록(모르는 단계는 이름 그대로), 계획 승인(확인 뒤 `plan_digest`·`request_revision`·`owner_policy_version` 전송), 적용 승인(패키지 digest·대상 SHA)과 위험 요약, daemon 거부 때 대화상자 유지와 이유, 정리 결과, 화면이 결정할 수 없는 태스크 결정·용량 대기 표시, 보류 태스크 재시도(즉시)와 포기(확인 뒤), 범위 확장 승인(요청 경로·`plan_digest`·`expected_seq`), 질문 답변(빈 답은 보낼 수 없음, 거부 이유 표시) |
| 번역 | 문자열 92개 × 8개 언어. 완전성·하드코딩 검사 시험(`src/renderer/i18n`) 통과 |
| 브라우저 표시 | 개발 서버(`dev:web`)로 띄워 실제 daemon의 응답(7차 Run, 취소된 Run, host 게이트)을 넣어 봤다: 사이드바 항목, 상단 제목, 목록, 상세(태스크·위험 요약), 정리 버튼 → 확인 → `cleanup_run` 명령 본문. 브라우저 미리 보기는 daemon이 origin을 거부해(`ORIGIN_FORBIDDEN`, 의도된 경계) 응답을 페이지에서 대신 돌려줬다 |
| 계획 문서 경로 | `GET /managed-runs/{runId}/plan`(서비스 `Plan`, 원격 범위 검사 포함). 실제 daemon에서 7차 Run의 계획(태스크 2개)을 받아 화면에 표시되는 것을 확인. patch `b24_managedrun_plan_view_and_request.patch` |
| 화면 → daemon 실제 왕복(11:12) | 사용자 승인으로, 격리된 시험용 daemon을 `AO_ALLOWED_ORIGINS=http://localhost:5199`로 잠시 띄우고 개발 서버(`VITE_AO_API_BASE_URL=http://127.0.0.1:3911`)의 화면에서 확인했다. 응답 주입 없이 목록·host·계획 요청·상세·계획 문서를 daemon에서 받았다(모두 200, 다른 origin은 403). "Clean up work trees" → 확인 → `POST .../commands`(사전 요청 204, 본 요청 200) → 원장에 `WorkspacesCleaned` seq 31(`local-owner`, 두 항목 `gone`) → 화면에 결과 표시, 대화상자 닫힘. 확인 뒤 daemon을 기본 설정으로 다시 띄웠고 그 origin이 다시 403인 것을 확인했다 |
| 하지 않은 것 | Electron 앱 자체에서의 실행(origin `app://renderer`). 화면으로 계획 승인·적용 승인을 눌러 Run을 진행시키는 것(구독 사용량이 드는 실측). diff 보기, 예산 추가, 재오픈, 재계획은 화면에 없다 |
| 프런트 전체 시험 | 9,555개 중 통과 9,353, 실패 189(30개 파일), 두 번 돌려 같은 수. 실패 메시지는 전부 플랫폼·경로·로캘이다: 심볼릭 링크 `EPERM`, macOS 경로(`/Applications`, `/tmp`), fsync·소켓 권한, 한국어 로캘의 날짜·통화 표기("Today," 대신 한국어, `$20`). 실패한 파일에 이번에 바꾼 파일(`Sidebar`, `ShellTopbar`, `api-client`, i18n, 경로)은 없다. 기준 commit에서 같은 실패가 나는지는 대조하지 않았다(AT36의 남은 일) |

F13 수정(B15): 관리 worker 세션의 역할 지시문을 전용으로 바꾸고(`TestBuildSystemPromptForManagedRunWorkers`: 관리 worker에는 `ao report`·PR·리뷰·스킬 안내가 없고 프로젝트 규칙은 남는다. 일반 worker와 orchestrator는 그대로), 관리 세션의 보고를 거부한다(`TestCreateRefusesManagedRunSessions`: 409 `MANAGED_RUN_SESSION`, 저장 없음). 엔진 시작 지시문에 `ao report`를 명시했다. patch `b21_managedrun_worker_role.patch`. session manager 전체 시험(알려진 Windows 실패 제외) 통과(185초). 새 `ao.exe`로 띄운 실제 daemon에서 관리 세션(`b12-sample-1`)의 `POST /reports`가 409 `MANAGED_RUN_SESSION`으로 거부되는 것을 확인했다. 실제 worker가 새 지시문에서 `ao report`를 부르지 않는지는 다음 실측에서 본다.

### 6.18 B11 원격 계약 확인 (2026-11-19, 사용자 PC)

설계와 시험 표는 `b11_remote_contract_design.md`. patch `b23_managedrun_remote_contract.patch`.

| 항목 | 결과 |
|---|---|
| 서비스 시험 | `TestRemote*` 5개와 `TestChangesSinceTheLastSeenFact` 통과. 서비스 전체 통과(21초) |
| HTTP 시험 | `TestManagedRunRemoteContractThroughHTTP`(listener 표시가 붙은 요청 → 실제 서비스), `TestManagedRunReconnectAndRemoteRoutes` 통과. 경로·명세 일치 시험, HTTP 전체(알려진 Windows 실패 4개 제외), 데몬 시험 통과 |
| 실제 daemon | 새 `ao.exe`: `GET /managed-run-remote` → `disabled`. `changes?since=30` → `changed: false`, `since=12` → 상태 전체. 목록에 `hostRef: local` |
| 프런트 | `schema.ts` 재생성, 타입 검사 통과, 화면 시험 11개 통과 |
| 하지 않은 것 | 실제 인증 listener(Connect Mobile + bearer)를 통한 호출. Windows 전체 회귀(`b19_verify_windows.cmd`에 원격 단계를 더한 스크립트는 아직 없다) |

### 6.19 B24 전체 회귀 (2026-11-19, 사용자 PC)

`managedrun\scripts\b24_verify_windows.cmd`: B19 스크립트에 B21(관리 worker 역할, 보고 거부)·B23(원격 계약)·B24(계획 문서 경로) 단계를 더했고, AO 전체 suite는 실패하면 한 번 더 돌리며, 기준 commit 확인도 한 번 재시도한다. 로그: `b24_verify_windows.log`.

| 항목 | 결과 |
|---|---|
| 실행(11:10~11:46) | 통과 37단계, **실패 3단계**. AO 쪽은 전부 통과: 빌드 2종, vet, B24·B23·B21·B19·B18·B17·B16·B15b 단계, lifecycle·session manager·Chat·domain·HTTP·daemon·저장소 전체(재시도 없이 첫 실행에 통과), 시간 민감 시험 2개, 알려진 Windows 실패 18건의 기준 commit 확인(session manager 7건은 첫 시도에 6건만 실패해 재시도에서 7건) |
| 실패한 3단계 | 모두 managedrun의 `engine` 패키지다. (1) `TestCleanupRemovesSavedWorkTrees`가 921초 뒤 `phase waiting`으로 실패(같은 실행에서 나머지 정리 시험 2개는 통과). (2)(3) 그 뒤 `fork/exec ...\engine.test.exe: Access is denied`로 시험 실행 파일이 시작되지 않음 |
| 재현 | 회귀가 끝난 직후(11:47, 11:50) `go test -run TestCleanup ./engine`을 단독으로 두 번 돌려도 180초 뒤 같은 `Access is denied`. 같은 때 `plan`·`sched` 패키지의 시험 실행 파일은 정상으로 돈다 |
| 원인 판단 | 이 PC에서 `engine.test.exe`의 실행이 막힌다. 활성 백신은 AhnLab V3 Internet Security 9.0이고 Windows Defender는 꺼져 있다(`SecurityCenter2` 조회). 엔진 시험은 git을 많이 띄우고 작업 트리를 만들고 지우며 프로세스 트리를 끝낸다. 백신이 이 실행 파일을 막는 것으로 보이지만, 백신의 차단 기록은 확인하지 못했다(이벤트 로그에 없음). 6.13절 B17 1차의 실패(엔진 시험 1000초 이상, `Access is denied`)와 같은 증상이다 |
| 판단 | 이번 변경의 결함으로 볼 근거는 없다(같은 시험이 09:40, 10:36에는 통과했고 지금은 실행 파일 자체가 시작되지 않는다). 그러나 **실패 0인 전체 회귀는 여전히 없다**. 엔진 시험이 막혀 있는 동안에는 엔진 변경을 이 PC에서 검증할 수 없다 |
| 추가 관찰(11:55) | 같은 시험 3개를 원본 폴더(agentO의 managedrun)에서 돌리면 통과한다(19.8초). 같은 소스를 미러한 AO 사본에서 빌드한 실행 파일만 Access is denied다. 두 실행 파일은 경로가 달라 내용(해시)이 다르다: 특정 실행 파일이 막힌다는 판단과 맞는다 |
| 하지 않은 것 | 백신 설정 변경(예외 등록)은 하지 않았다. 사용자의 결정과 조작이 필요하다 |

### 6.20 Run 단위 알림과 두 프로젝트 host 상한 (2026-11-19, 사용자 PC)

patch `b25_managedrun_run_notices.patch`. 서비스 전체 시험 통과(25초), 새 `ao.exe`로 daemon 재시작.

| 항목 | 결과 |
|---|---|
| Run 단위 알림(B16) | `TestServiceNotifiesRunDecisions`: 적용 승인 대기와 Run 보류를 그 Run의 첫 시작 태스크 세션에 `needs_input`으로 알린다. 같은 결정은 한 번만, 결정이 나면 닫는다. 계획 승인 대기는 세션이 없어 알리지 않는다(목록에만 보인다). 한 세션에 태스크 보류와 Run 결정이 함께 있으면 둘 다 풀릴 때 닫는다 |
| 두 프로젝트 host 상한(AT79) | `TestHostWorkerLimitAcrossProjects`: 슬롯 1개에서 한 프로젝트의 worker turn이 열려 있는 동안 다른 프로젝트의 Run이 `host_workers`로 기다리고(보류·결정 아님, host 상태와 목록에 표시), turn이 끝나면 스스로 진행 |
| 하지 않은 것 | 실제 AO 알림 화면에서의 확인(실측 때), 계획 승인 대기의 알림(세션 없는 알림 종류가 필요) |

### 6.21 한도에서의 인계 실행 (2026-11-19, 사용자 PC)

CL-84. 엔진 변경은 `managedrun`(`fact` `RouteDecided.target`, 도출의 binding 변경, `engine` `Controller.handoff`·`Deps.PaidBindings`·`Deps.QuotaWaitLimit`), AO 쪽은 patch `b26_managedrun_handoff.patch`(설정 `paid_bindings`·`quota_wait_minutes`, adapter 시험).

| 항목 | 결과 |
|---|---|
| 엔진 시험 | `TestE2EQuotaHandsOffToAnotherBinding`(인계 → 같은 Attempt에서 완료, 재시작 뒤에도 binding 유지), `TestE2EQuotaAfterHandoffWaits`(두 번째 한도는 대기), `TestE2EQuotaWaitsWhenNoBindingMayTakeOver`(재개 임박·유료·리뷰어·단일 binding) 통과. 기존 한도 시험 그대로 통과 |
| AO 세션 시험 | `TestEngineHandsOffToAnotherHarness`: Codex 세션 종료, 같은 브랜치에 Claude 세션, 저장 안 된 작업 이어받음 |
| 전체 | managedrun 전체 시험 통과(원본 폴더에서 실행, 엔진 488초). AO adapter·서비스 전체 통과 |
| 하지 않은 것 | 실제 구독 한도에서의 인계, 인계 대상 CLI의 준비 상태 확인, AO 사본에서의 엔진 시험(실행 파일이 막힘, 6.19절) |

### 6.22 화면 추가분과 CLI 준비 상태 (2026-11-19, 사용자 PC)

patch `b27_managedrun_ui_reopen_budget_replan.patch`, `b28_managedrun_cli_readiness.patch`.

| 항목 | 결과 |
|---|---|
| 화면(b27) | 재오픈(이유 입력), 예산 추가(보류 이유의 예산 종류, 시간 예산은 +30), 재계획 의견(daemon이 원래 요청을 기억할 때만), 원격 상태 표시. 화면 시험 18개 통과 |
| CLI 준비 상태(b28, AT17) | 서비스 `Readiness`(AO의 agent readiness 스냅숏을 읽기만 한다. 설정된 명령줄과 확인 전 CLI는 `unknown`), 경로 `GET /managed-run-readiness`, 화면의 "CLI readiness" 구역(끝난 Run에서는 숨김). 엔진의 인계는 `not_ready`로 알려진 binding을 대상에서 뺀다(`Deps.BindingReady`) |
| 시험 | `TestProjectReadinessListsTheBindings`, 경로 시험, 화면 시험 19개, 엔진 한도 시험(준비 안 된 binding 경우 추가) 통과. 서비스·HTTP(관리 실행)·데몬 시험 통과, 타입 검사 통과 |
| 실제 daemon | `b12-sample`: `worker-codex` codex `ready`, `worker-claude`·리뷰어·계획 에이전트 claude-code `unknown`("signed in; its access token renews the next time it runs") |
| 하지 않은 것 | 이 추가분의 브라우저 확인, 전체 회귀 |

### 6.23 변경 내용 보기 (2026-11-19, 사용자 PC)

patch `b29_managedrun_diff_view.patch`(b28 위 증분, 22개 파일).

| 항목 | 결과 |
|---|---|
| 서비스 `Diff` | Run의 기준 SHA와 끝점을 `git diff`로 비교한다. 최종 패키지가 있으면 그 끝점(`final: true`, 적용 승인이 적용할 내용 그대로), 없으면 지금까지 통합된 끝점. 파일별 추가·삭제 줄 수(바이너리는 -1)와 패치 본문. 본문은 400KB에서 줄 끝에 맞춰 자르고 `truncated`로 알린다. 변경이 없으면 파일 0개 |
| 경로 | `GET /managed-runs/{runId}/diff`. 다른 조회와 같은 접근 검사(원격은 grant된 프로젝트만) |
| 화면 | 상세의 "Changes" 구역: 파일 목록과 줄 수, 패치는 버튼으로 펼친다. 최종 패키지면 "적용 승인이 적용할 내용"이라고 적는다. 변경이 없으면 구역을 숨긴다 |
| 시험 | 서비스(`runToApplied`: 작업 전에는 끝점 없음, 최종 패키지의 파일·줄 수·본문), 원격 범위 시험, 경로 시험, 화면 시험 21개(추가 2개), 번역 8개 언어 완전성, 타입 검사 통과 |
| 실제 daemon | 7차 실측 Run `run-plan-c4e27a6f8d76`: 200, `final: true`, 파일 4개(`calc/div.py` +5, `calc/mul.py` +3, `tests/test_div.py` +17, `tests/test_mul.py` +11), 패치 1,367바이트 |
| 하지 않은 것 | 브라우저에서의 확인, 전체 회귀, 큰 패치(400KB 초과)의 실제 확인(잘림 표시는 화면 시험으로만) |

### 6.24 검증·리뷰 근거 보기 (2026-11-19, 사용자 PC)

patch `b30_managedrun_evidence_view.patch`(b29 위 증분, 22개 파일). 결정은 CL-85.

| 항목 | 결과 |
|---|---|
| 서비스 `Evidence` | 원장의 검증 사실(기준선·태스크·통합·최종)과 리뷰 사실을 순서대로 돌려준다. 검증: 결과·이유·시험 수·소요 시간·재사용 여부·새 실패, 검사별 상태·종료 코드·실패 시험 이름(최대 50개, 개수는 전부). 리뷰: 방식·유효 여부·판정·차단 여부, 지적별 심각도·경로·주장·분류 상태. 통과하지 못한 검사의 출력 끝부분은 로컬 조회에만 넣는다 |
| 경로 | `GET /managed-runs/{runId}/evidence`. 다른 조회와 같은 접근 검사 |
| 화면 | 상세의 "Evidence" 구역: 검증 줄(종류, 결과, 시험 수, 시간), 통과하지 못한 검사만 펼쳐 보이고 출력은 버튼으로 연다. 리뷰 줄(판정, 차단, 지적 목록). 쓸 수 없는 리뷰는 "not usable". 검증·리뷰가 없으면 구역을 숨긴다 |
| 시험 | 서비스 `TestEvidenceOfAFailedValidation`(실패 검사, 이름 상한, 원격에는 출력 없음, 최종 표시, 결과가 깨진 사실), `TestEvidenceOfAReview`, `runToApplied`(최종 패키지가 가리키는 검증·리뷰 ID가 조회 결과에 있음), 원격 범위, 경로 시험, 화면 시험 23개(추가 2개), 번역 8개 언어, 타입 검사 통과. HTTP 컨트롤러 전체는 이 PC의 알려진 실패 4개를 빼고 통과 |
| 실제 daemon | 7차 실측 Run `run-plan-c4e27a6f8d76`: 검증 6건(기준선, T01, 통합(재사용), T02, 통합, 최종 — 모두 pass, 시험 수 1→2→2→5→6→6), 리뷰 2건(T01·T02 `approve`, 지적 0). 최종 패키지의 근거 ID와 일치. 계획 승인 전 Run은 0건, 없는 Run은 404 |
| 하지 않은 것 | 브라우저에서의 확인, 실패한 검증·지적이 있는 실제 Run의 표시(시험으로만), 전체 회귀 |

### 6.25 지침 스냅숏과 변경 알림 (2026-11-19, 사용자 PC)

patch `b31_managedrun_guidance_snapshot.patch`(b30 위 증분, AO 쪽 15개 파일). 엔진 쪽은 `agentO\managedrun`(새 패키지 `guidance`, 사실 `GuidancePinned`·`GuidanceDrifted`). 결정은 CL-86.

| 항목 | 결과 |
|---|---|
| 스냅숏(`guidance.Build`) | 문서별 hash(읽은 바이트 그대로)·크기·담긴 양, 본문, 전체 digest. 내용·순서·이름·크기 상한 가운데 하나만 달라도 digest가 달라진다. 상한에서는 줄 끝에 맞춰 자르고 뒤 문서는 넣지 않으며 그 사실을 남긴다 |
| 엔진 | Run 생성 때 `RunCreated` 다음에 `GuidancePinned`. worker 시작 지시문에 "프로젝트 지침" 절과 본문, 보고 양식의 `rules_digest`는 스냅숏 digest. 채택은 그 digest의 반향을 본다(host의 고정 digest를 반향하면 채택 거부). 문서를 읽지 못하면 Run을 만들지 않고 사실도 남기지 않는다 |
| 변경 알림 | 열린 Run의 Step마다 문서를 다시 보고, 달라지면 `GuidanceDrifted`(바뀐 문서 이름) 1건. 되돌아오면 알림이 사라지고, 읽지 못하면 이유를 남긴다. 보류·stale·결정은 생기지 않는다. 끝난 Run은 보지 않는다. 다음 Run은 그때의 문서를 고정한다 |
| AO 서비스 | 설정 `guidance`(경로 목록)·`guidance_max_bytes`, resolver(같아 보이는 파일은 5초 동안 다시 읽지 않음, 문서당 1MiB 상한, 오류에는 문서 이름만), 화면의 "Guidance" 구역(문서·잘림 표시·변경 알림) |
| 시험 | `guidance` 3개, 엔진 4개(`TestE2EGuidance...`, `TestCreateRunNeedsReadableGuidance`), 서비스 3개, 화면 시험 25개(추가 2개), 번역 8개 언어, 타입 검사 통과. `agentO\managedrun` 전체(24개 패키지) 통과, AO의 관리 실행 서비스·세션 어댑터·SQLite 저장소·HTTP 컨트롤러(알려진 실패 제외) 통과 |
| 실제 daemon | 시험용 설정에 지침 문서 2개(소유자 폴더, worker sandbox가 읽지 못하는 곳)를 잠시 등록. Run `run-6b5108e7197d` 생성: `GuidancePinned`(seq 33), 문서 hash가 파일의 sha256과 일치. 문서에 한 줄을 더하자 2초 안에 변경 알림(`PROJECT_RULES.md`), 계획 승인 대기 상태와 대기 결정 1건은 그대로. 되돌리자 1초 안에 알림 사라짐. Run을 취소하고 설정을 원래대로 되돌렸다 |
| 드라이버 | `b12.ps1 setup -Guidance`가 `b12\guidance`의 문서 2개를 소유자 폴더에 복사하고 설정에 넣는다(기본은 넣지 않음) |
| 하지 않은 것 | 실제 CLI worker가 71자 digest를 그대로 반향하는지(다음 실측에서 `-Guidance`로 확인), 재고정 명령, OwnerPolicy 변경의 stale, 브라우저에서의 확인, 전체 회귀 |

### 6.26 승인 전 기준선과 화면 확인 (2026-11-19, 사용자 PC)

patch `b32_managedrun_baseline_before_approval.patch`(b31 위 증분, AO 쪽 11개 파일). 엔진 쪽은 `agentO` 의 managedrun(`engine/step.go`, `engine/task.go`). 결정은 CL-87.

| 항목 | 결과 |
|---|---|
| 엔진 | 승인할 수 있는 계획이 승인을 기다리는 동안 Step이 기준선 검증을 돌린다. 승인 전에는 예약·worker·작업 트리가 없다. 기준선은 profile과 기준 commit에 속한다(다른 기준 commit으로 다시 제안하면 새로 돌고, 판정에는 현재 계획의 것만 쓴다). 초안 상태의 계획에는 돌리지 않는다 |
| 시험 | 엔진 3개(`TestE2EBaselineRunsBeforeThePlanApproval`, `TestE2EBaselineFollowsTheBaseOfTheProposedPlan`, `TestE2ENoBaselineForAPlanThatCannotBeApproved`)와 기존 `TestE2ENoApprovalNoDispatch`·`TestE2EPreexistingFailureIsNotTaskFailure` 통과. AO 서비스 `TestBaselineIsInTheEvidenceBeforeThePlanApproval`, 서비스·세션 어댑터 전체 통과. 화면 시험 26개(추가 1개), 번역 8개 언어, 타입 검사 통과 |
| 화면 | 근거 구역의 기준선 줄에 실패한 검사와 시험 이름, "Run을 시작하기 전의 상태이고 태스크의 실패로 세지 않는다"는 안내 |
| 브라우저 확인 | 개발 서버의 화면에 응답을 넣어(daemon의 origin 경계 때문에 실제 왕복은 아님) 한 Run을 펼쳐 확인: Tasks·Plan·Guidance·Changes·Evidence·Risk summary 구역이 모두 그려지고, 패치와 검사 출력이 버튼으로 펼쳐지며, 구역 안 가로 넘침이 없고 오류 표시가 없다. 창이 숨겨진 상태라 화면 캡처와 전체 배치 확인은 하지 못했다 |
| 실제 daemon | 시험용 프로젝트에 Run `run-69ceca8bc15a` 생성(승인하지 않음): 1초 안에 기준선(pytest 6개, 1.56초, pass)이 근거에 기록, 상태는 계획 승인 대기, 태스크는 그대로, host 게이트 사용 0. 확인 뒤 취소 |
| 엔진 전체 | `agentO` 의 managedrun 24개 패키지 통과(승인 전 기준선 포함 상태) |
| 하지 않은 것 | AO 사본에서의 전체 회귀(엔진 시험 실행 파일이 이 PC에서 막힘, 6.19) |

### 6.27 쓸 수 없는 리뷰의 재리뷰 (2026-11-19, 사용자 PC)

엔진만 바뀌었다(`router`의 분류 `F-REVIEW-VOID`, `engine/signals.go`, `engine/task.go`). AO 쪽 patch는 없다. 결정은 CL-88.

| 항목 | 결과 |
|---|---|
| 동작 | 쓸 수 없는 리뷰(리뷰어 오류, 작업 공간 변경) → `F-REVIEW-VOID` → 같은 후보를 한 번 더 리뷰(review 예산). 두 번째도 쓸 수 없으면 보류("could not be used twice"). worker turn은 늘지 않는다 |
| 시험 | `TestE2EVoidReviewIsRepeatedOnce`(첫 리뷰 무효 → 두 번째 리뷰는 full 방식·새 작업 트리 → 채택 → 적용 승인 대기), `TestE2EReviewerTamperInvalidates`(두 번 무효 → 보류, 채택 없음), `TestClassifyTable`. 이의·지적 수정 시험 통과. AO 서비스·세션 어댑터 통과 |
| 정리된 이의의 재발(CL-89) | `review.CarrySettled`: 이의 재리뷰가 판정한 지적을 뒤의 리뷰가 새 ID로 다시 내도 같은 파일·같은 인용문이면 앞의 판정을 유지. 시험 `TestCarrySettled`(최신 판정 우선, 공백 차이 무시, 다른 파일·인용 없는 지적·수정됐던 지적은 대상 아님), `TestE2ESettledDisputeIsNotRepairedAgain`(유지된 이의 → 재오픈 → 같은 지적이 `F9`로 재발 → 수정 지시 없이 채택, 최종 패키지의 미해결 이의에 남음) |
| 하지 않은 것 | 실제 리뷰어 CLI의 오류(시간 초과 등)에서의 확인 |

### 6.28 재시작 직후의 host 게이트와 종료 중에 끊긴 효과 (2026-11-19, 사용자 PC)

patch `b33_managedrun_restart_gate_test.patch`(b32 위 증분, AO 쪽 시험 1개 파일). 엔진 쪽은 `engine/task.go`(CL-90).

| 항목 | 결과 |
|---|---|
| AT84 | `TestHostGateCountsOpenTurnsRightAfterARestart`: 프로젝트 mer의 worker turn이 열린 채 서비스를 멈추고, 같은 사실·효과 저장소로 새 서비스를 만든다. 시작 전의 새 게이트는 사용 0, `Start`가 돌아온 직후 사용 1(어떤 Run의 루프도 돌기 전). 다른 프로젝트 oth의 Run은 승인 뒤 `host_workers`로 기다리고, mer의 turn이 끝나면 두 Run 모두 적용 승인 대기까지 간다. 3회 반복 통과 |
| 발견한 결함 | 이 시험의 첫 판은 작업 트리를 만드는 도중에 서비스를 멈췄고, mer의 태스크가 `work tree could not be created`(F-INFRA)로 보류됐다. 멈춤이 끊은 git의 실패를 태스크의 실패로 기록한 것이다. 재시작 뒤에도 소유자의 `resolve_hold`를 기다린다 |
| 고침(CL-90) | 호출 context가 끝난 뒤의 작업 트리 생성·worker 시작 실패는 보류를 기록하지 않고 그대로 돌아간다. 다음 Step이 효과 기록에서 이어 간다. 같은 때 끊긴 리뷰어의 오류는 리뷰로 기록하지 않는다(전에는 무효 리뷰가 되어 재리뷰 1회를 썼다). 검증 실행기는 이미 종료 신호를 오류로 돌려준다 |
| 시험 | 엔진 `TestE2EStoppingWhileTheWorkTreeIsMadeIsNotAHold`, `TestE2EStoppingWhileTheWorkerStartsIsNotAHold`(멈춤 뒤 보류 0, 새 controller로 이어서 적용 승인 대기까지, worker 지시 1회), `TestE2EWorkTreeFailureIsStillAHold`(평상시 실패는 그대로 보류), `TestE2EStoppingWhileTheReviewerRunsIsNotAReview`(멈춤 뒤 리뷰·보류·경로 사실 0, 재시작 뒤 첫 리뷰로 채택. 평상시 리뷰어 오류는 `F-REVIEW-VOID`). AO 서비스·세션 어댑터·SQLite 저장소 통과 |
| 엔진 전체(최종 코드) | `agentO` 의 managedrun: 엔진 외 23개 패키지 통과, 엔진은 두 묶음으로 통과(E2E 외 67초, `TestE2E...` 379초). 한 번에 돌린 실행은 AO 시험과 겹쳐 느려져 도구의 10분 제한에 걸렸고 결과가 없어 나눠 다시 돌렸다. `go vet ./...` 통과 |
| 하지 않은 것 | 실제 daemon을 Run 도중에 멈췄다 다시 시작하는 실측, 통합·적용 중의 멈춤에 대한 같은 점검 |

### 6.29 같은 대상의 Run 대기열 (2026-11-19, 사용자 PC)

patch `b34_managedrun_target_queue.patch`(b33 위 증분, AO 쪽 15개 파일). 엔진 쪽은 `fact`(사실 `RunQueued`·`RunDequeued`, 단계 `queued`), `engine/commands.go`·`engine/step.go`. 결정은 CL-91.

| 항목 | 결과 |
|---|---|
| 엔진 시험 | `TestE2EQueuedRunsStartInOrder`: A 진행 중에 B·C가 줄을 선다(B는 A 뒤, C는 B 뒤). 줄에 선 Run은 기준선·예약 사실이 0이고 승인은 거부, `queue` 없는 생성은 A를 가리키며 거부. A가 적용된 뒤 C를 먼저 돌려도 B보다 앞서지 않는다. B의 차례에 대상이 움직였으므로 계획 재제안 전에는 승인 거부, 재제안 뒤 정상 진행. `TestE2EQueuedRunStartsWhenTheRunAheadIsCancelled`: 중간 Run 취소 뒤 대기 대상 갱신(같은 자리는 한 번만 기록), 앞 Run이 대상을 바꾸지 않고 끝나면 바로 계획 승인 대기와 기준선. `TestE2EQueuedRunPinsTheGuidanceWhenItsTurnComes`: 줄을 서는 동안 바뀐 지침은 차례 때 다시 고정 |
| AO 서비스·화면 | `TestQueuedRunStartsByItselfWhenTheTargetIsFree`(대기 중 결정 0건, 앞 Run 취소 뒤 서비스 루프가 스스로 차례를 줌 → 승인 → 적용 승인 대기), 생성 요청의 `queue`, 화면의 "Queued" 단계와 대기 이유. 화면 시험 27개, 번역 8개 언어, 타입 검사, 서비스·세션 어댑터·SQLite 저장소·HTTP 통과 |
| 실제 daemon | `b12.ps1 create`로 Run A 생성, `queue` 없는 두 번째 생성은 409 `MANAGED_RUN_TARGET_BUSY`(A를 가리킴), `create -Queue`로 만든 B는 `queued`("queued behind A", 결정 0건, 허용 동작은 취소뿐). A를 취소하자 2초 안에 B가 계획 승인 대기가 됐다. 두 Run 모두 승인 없이 취소 |
| 하지 않은 것 | 앞 Run이 실제로 적용된 뒤의 차례(재제안 요구)를 실제 daemon에서 확인하는 것, 화면의 생성 양식에 대기 옵션 넣기(지금은 API와 드라이버 `-Queue`) |

### 6.30 비관리 활동의 경고 (2026-11-19, 사용자 PC)

patch `b35_managedrun_unmanaged_activity.patch`(b34 위 증분, AO 쪽 17개 파일). 엔진 쪽은 사실 `UnmanagedObserved`, `engine/controller.go`(`observeUnmanaged`), `engine/integrate.go`. 결정은 CL-92.

| 항목 | 결과 |
|---|---|
| 엔진 시험 | 대상 브랜치에 소유자가 commit: 경고 1건(같은 commit은 한 번만), Run은 적용 승인 대기까지 가고 보류 0, 최종 패키지 `unmanaged_activity`에 표시, 두 번째 commit은 두 번째 경고(패키지는 다시 만들지 않음), 적용 승인은 전과 같이 거부. 관리 밖 세션: 계획 승인 전에는 묻지도 기록하지도 않고, 승인 시각 이후의 것만 세션마다 한 번. 아무 일도 없으면 0건이고 Run 자신의 적용은 경고가 아님. 주기 안에서는 다시 확인하지 않고 새 controller는 바로 확인 |
| AO 서비스·화면 | `unmanagedSince`(관리 실행의 세션·승인 전부터 쉬던 세션 제외), fixture에서 세션이 생기면 Run 투영에 나타나고 결정은 늘지 않음. 화면의 "Activity outside this run" 경고(승인 버튼은 그대로). 화면 시험 28개, 번역 8개 언어, 타입 검사 통과 |
| 함께 고친 것 | 이 확인으로 Step마다 git 호출이 늘자 `TestServiceWaitsForHostMemory`가 실패했다(3/3). host 상태가 메모리는 새로 재면서 압박 표시는 Run 루프의 다음 관찰까지 옛 값이던 것이 드러났다. host 상태가 잰 값으로 압박 표시도 갱신하게 하고, 확인에 주기를 뒀다. 그 시험과 게이트 시험 3회 반복 통과 |
| 전체 | `agentO` 의 managedrun: 엔진 외 23개 패키지, 엔진 두 묶음(76초, 453초) 통과. AO 서비스·세션 어댑터·SQLite 저장소·daemon 통과. daemon은 최종 빌드로 시작 확인 |
| 하지 않은 것 | 실제 Run에서의 확인(계획 승인이 필요해 하지 않았다): daemon의 세션 목록 배선, 실제 대상 commit 경고 |

### 6.31 적용의 사후 대조와 receipt를 잃은 명령 (2026-11-19, 사용자 PC)

엔진만 바뀌었다(`apply.Recheck`, `engine/integrate.go`, `engine/commands.go`). AO 쪽 patch는 없다. 결정은 CL-93, CL-94.

| 항목 | 결과 |
|---|---|
| 재시작 뒤 적용(CL-93) | A2: 대상이 움직인 직후 멈춤 → 재시작 뒤 완료 1건, `verified: true`. A1: fast-forward 직후 멈춤 → 재시작 뒤 `verified: true`, HEAD와 바뀐 파일이 승인 내용, 무관한 소유자 파일은 목록에만 남음, 저장소는 그대로. 멈춘 사이에 적용된 파일이 바뀌어 있으면 완료로 기록하되 `verified: false`와 어긋난 파일 이름, 아무것도 되돌리지 않음 |
| A1 장애 주입 | fast-forward가 실패(`index.lock`)하면 적용 실패 사실 1건과 git의 이유, 대상과 작업 트리는 그대로, Run은 적용 승인 대기로 돌아감. 새 승인 명령으로 같은 패키지가 적용되고 `verified: true`. 같은 command ID의 재전송은 같은(실패한) 승인의 replay다 |
| receipt를 잃은 명령(CL-94) | `TestCommandWithALostReceiptSucceedsWhenSentAgain`: 계획 승인의 사실은 남고 receipt 저장이 실패 → 같은 ID 재전송은 같은 사실(seq 동일)로 성공, 사실 1건·receipt 1건, 세 번째는 receipt에서 replay, 다른 ID는 여전히 "이미 승인됨"으로 거부. 적용 승인도 같다(재전송 시점에는 이미 적용 완료). `TestRefusedCommandWithALostReceiptStaysRefused`: 사실이 없는 거부는 그대로 거부 |
| 전체 | `agentO` 의 managedrun: `go vet` 통과, 엔진 외 23개 패키지, 엔진 두 묶음(81초, 466초) 통과. AO 서비스·세션 어댑터·SQLite 저장소 통과. daemon은 최종 빌드로 시작 확인 |
| 하지 않은 것 | 실제 daemon을 적용 도중에 멈추는 실측, A3 결과 브랜치의 같은 장애 주입, SQLite 저장소에서 receipt 저장만 실패시키는 시험(메모리 저장소로 확인) |

### 6.32 실제 인증 listener를 통한 원격 계약 (2026-11-19, 사용자 PC)

patch `b36_managedrun_remote_real_listener_test.patch`(b35 위 증분, 시험 1개 파일 `internal/httpd/managed_runs_lan_test.go`). 제품 코드 변경은 없다.

| 항목 | 결과 |
|---|---|
| 구성 | AO의 실제 LAN listener(`NewMobileLAN`: Connect Mobile이 여는 것 — bearer 비밀번호, 기대 host 검사, 추측 잠금, LAN 표시)를 loopback의 임시 포트에 열고, 그 뒤에 관리 실행 경로와 실제 관리 실행 서비스를 둔다. 요청은 실제 TCP로 보낸다 |
| 무인증 | credential 없음·틀린 비밀번호: 조회 6개 경로와 명령이 모두 401, 반복하면 429(잠금), 응답에 Run ID 없음, 취소 명령은 Run에 닿지 않음. 잠금 중에는 맞는 비밀번호도 429. 소유자가 grant를 전부 켜 둔 상태에서도 같다 |
| 인증된 원격 호출자 | 원격 OFF면 403 `MANAGED_RUN_REMOTE_DISABLED`, 상태 조회는 `disabled`. 프로젝트 mer만 grant하면 목록에 mer의 Run만, mer의 상세·계획·변경 내용·근거는 200, oth의 Run은 조회·명령 모두 404. view만으로는 취소 403, operate로도 승인은 403 `MANAGED_RUN_REMOTE_UNSUPPORTED`, operate면 취소는 된다 |
| 회수·회전 | grant를 거두면 다음 요청부터 403. 비밀번호를 바꾸면 옛 비밀번호는 401, 새 비밀번호로 조회. 다른 host ID를 기대하는 요청은 421 |
| 실행 | 2회 반복 통과, `internal/httpd` 전체 통과 |
| 하지 않은 것 | 다른 기기에서의 실제 접속(휴대폰·tunnel), 기기별 credential과 회수(P1), ~~관리 세션에 대한 AO 기존 원격 경로(세션·터미널)의 범위 검사~~(12-18 6.89에서 함) |

### 6.33 처음부터 다시 만드는 빌드 확인 (2026-11-19, 사용자 PC)

스크립트 `managedrun/scripts/package_check.sh`(Git Bash). AO 체크아웃의 파일은 건드리지 않고 임시 작업 트리 하나를 만들었다 지운다.

| 항목 | 결과 |
|---|---|
| 절차 | AO 기준 commit `e16e6f002`(v0.14.7)의 깨끗한 작업 트리 → `upstream/patches`의 patch 26개를 만든 순서대로 적용(b01, b15a, b15b, b16, b12prep, f14, b17, b18~b36) → managedrun 모듈을 옆에 복사 → `ao.exe` 빌드 → `go vet` → 관리 실행 서비스와 `internal/httpd` 시험 |
| 결과 | 26개 모두 순서대로 적용. 적용 결과의 트리 해시가 지금까지 검증해 온 작업 트리(`a52f0ce07`)와 같다(`63f759705b49`). `ao.exe` 빌드(53,230,080바이트, `ao version dev`), vet 통과, 서비스(45초)·httpd(13초) 시험 통과. 스크립트로 두 번(수동 1회, 스크립트 1회) 확인 |
| 뜻 | patch 묶음과 `agentO` 의 managedrun 모듈만 있으면 같은 빌드를 다시 만들 수 있다. AO 체크아웃에 커밋하지 않은 상태로 쌓인 작업이 patch에 빠짐없이 들어 있다 |
| 하지 않은 것 | 프런트(Electron) 빌드와 설치 파일 만들기, 원본 앱과 동시에 설치·실행(AT35), updater 경로 |

### 6.34 사용 중인 대상에 대한 계획 요청 (2026-11-19, 사용자 PC)

patch `b37_managedrun_plan_request_queue.patch`(b36 위 증분, AO 쪽 18개 파일). 엔진은 `Controller.TargetBusy`만 더했다. 결정은 CL-95.

| 항목 | 결과 |
|---|---|
| 서비스 | `TestServicePlanRequestForABusyTarget`: 끝나지 않은 Run이 있는 프로젝트에 새 계획 요청 → 409 `MANAGED_RUN_TARGET_BUSY`(그 Run을 가리킴), 계획 에이전트 호출 0회. `queue`를 주면 에이전트가 계획을 만들고 Run은 `queued`. 줄에 선 Run의 재계획은 거부, 앞 Run 취소 뒤 차례가 오면 재계획 성공. 같은 요청 ID 재전송은 같은 요청(`TestServicePlansARequest`) |
| 화면 | 계획 요청 양식의 "Wait in line if the target is in use" 체크박스(설명 연결, 기본 꺼짐: 꺼져 있으면 `queue`를 보내지 않음). 화면 시험 29개, 번역 8개 언어, 타입 검사 통과 |
| 그 밖 | 서비스 전체·HTTP 컨트롤러·명세 시험 통과. 기존 원격 시험 하나는 "Run이 있는 프로젝트에 계획 요청"을 전제로 해 `queue`를 주도록 고쳤다 |
| 하지 않은 것 | 실제 계획 에이전트 호출로의 확인(구독 사용) |

### 6.35 B36 전체 회귀 (2026-11-19 밤, 사용자 PC)

`managedrun/scripts/b36_verify_windows.cmd`: B24 스크립트에 오늘 추가분(6.23~6.32)의 단계를 더했다. 로그 `b36_verify_windows.log`. 21:36에 시작해 22:05에 멈췄다(끝까지 돌지 않았다).

| 항목 | 결과 |
|---|---|
| 통과 35단계 | AO 쪽 전부: 빌드 2종, vet, B21·B23·B24 단계, B29~B36 단계(근거·지침·승인 전 기준선·대기열·비관리 활동·재시작 직후 게이트, 실제 인증 listener를 통한 원격 계약), B19·B18·B17·B16·B15b 단계, lifecycle·session manager(시간 민감 시험 2개는 2번째 시도에 통과)·Chat·domain·HTTP·daemon·저장소 전체, 알려진 Windows 실패 18건의 기준 commit 확인. managedrun 쪽은 `go vet`와 `guidance` 패키지 |
| 막힌 곳 | AO 사본의 `engine` 시험. 첫 E2E 시험 `TestE2EBaselineRunsBeforeThePlanApproval`이 727초 뒤 `infrastructure retries exhausted`로 실패했다. 검증 명령은 시험 실행 파일을 다시 실행하는데 그 실행이 되지 않는 양상이고, 6.19절과 같다. 같은 시험은 같은 날 원본 폴더(`agentO` 의 managedrun)에서 엔진 전체와 함께 통과했다. 회귀 직전에는 AO 사본에서 `TestCleanup` 3개가 20초에 통과했으므로 막힘은 항상 있는 것이 아니다 |
| 중단 | 남은 E2E 시험마다 같은 식으로 10분 넘게 걸릴 것이라 멈췄다. 멈춘 뒤 `engine.test.exe` 프로세스 2개가 강제 종료 명령에도 남아 있다(백신이 붙잡고 있는 것으로 보인다). 재부팅하면 사라진다 |
| 첫 실행 | 같은 스크립트의 첫 실행(21:25)은 내가 도는 중에 소스를 고쳐 한 단계가 컴파일 오류로 실패했고, 그래서 버렸다. 스크립트가 도는 동안에는 소스를 건드리지 않는다 |
| 판단 | AO 쪽 회귀는 최종 트리에서 실패 0이다. 엔진은 원본 폴더에서 실패 0이다(두 묶음). 한 번의 스크립트 실행으로 전부 실패 0인 기록은 여전히 없다. 원인은 이 PC의 백신으로 보이며 해결에는 사용자의 결정이 필요하다(V3 차단 기록 확인, 예외 등록, 또는 엔진 시험을 원본 폴더에서 돌리도록 스크립트 변경) |

### 6.36 소유자 정책 변경, 프로젝트별 보기, Run 계속하기 (2026-11-19 밤, 사용자 PC)

patch `b38_managedrun_policy_change_project_filter.patch`(b37 위 증분, AO 쪽 17개 파일). 엔진 쪽은 사실 `PolicyPinned`·`PolicyChanged`, `engine/controller.go`(`observePolicy`), `engine/commands.go`. 결정은 CL-96.

| 항목 | 결과 |
|---|---|
| 엔진 | `TestE2EOwnerPolicyChangeHoldsTheOpenRun`: 승인 때 정책 고정(승인 사실 앞, 같은 명령). 적용 승인 뒤 적용이 시작되기 전에 정책이 바뀐 채 다시 시작 → Run 보류(변경 사실 1건, 같은 변경은 다시 기록하지 않음), 적용되지 않음. 소유자가 보류를 풀면 새 정책 고정, 최종 검증 2번째 실행, 패키지 2번째, 옛 패키지의 승인은 거부, 새 패키지 승인으로 적용. 적용된 Run은 더 보지 않는다. `TestOwnerPolicyEdges`: 설정을 되돌리면 재검증 없이 이어 감, 정책을 이름 붙이지 않은 host는 전과 같음, 정책 고정이 없는 옛 Run은 보류하지 않음, 다른 정책 버전의 계획은 승인 거부 |
| 발견한 결함 | 첫 판은 적용 승인만 된 Run을 보류하지 않아, 바뀐 정책 아래에서 그대로 적용됐다. 적용 효과가 시작됐는지를 보고 시작 전이면 보류하도록 고쳤다 |
| AO 서비스 | `TestPolicyRefFollowsTheEnforcedSettings`(검사·리뷰어·binding·유료·권한 모드·대소문자가 digest를 바꾸고, 순서·용량·지침·계획 에이전트 설정은 바꾸지 않음), `TestOwnerPolicyChangeAfterARestartHoldsTheRun`(검증 profile을 바꾸고 서비스를 다시 시작 → 보류, Run 결정 1건, 적용 승인 거부 → 보류 해제 → 새 정책·새 패키지로 적용 승인 대기) |
| 화면 | Run 단위 보류를 푸는 "Continue the run"(보류된 Run에만, 확인 창), 정책 변경 안내, 프로젝트 선택 필터(경로 `?project=`로 한 프로젝트의 Run만, 계획 요청 양식은 그 프로젝트로 시작), 화면 시험 32개, 번역 8개 언어, 타입 검사 통과 |
| 원격 주체 | 실제 listener 시험에 원장 확인을 더했다: 원격 호출자의 취소는 주체 `remote-shared`로, 소유자의 생성은 다른 주체로 기록된다 |
| 전체 | `agentO` 의 managedrun: `go vet`, 엔진 외 23개 패키지, 엔진 두 묶음(89초, 470초) 통과. AO 서비스·세션 어댑터·SQLite 저장소·`internal/httpd` 통과. daemon은 최종 빌드로 시작 확인 |
| 하지 않은 것 | 실제 daemon에서 설정을 바꾸고 다시 시작해 열린 Run이 보류되는 것의 확인(승인된 Run이 필요), 프로젝트 화면에서 관리 실행으로 가는 링크(경로만 준비) |

### 6.37 종료 중에 끊긴 효과의 판정 (2026-11-19 밤, 사용자 PC)

엔진만 바뀌었다(`effect.Reconciler`, `engine/step.go`). AO 쪽 patch는 없다. 결정은 CL-90(보완).

| 항목 | 결과 |
|---|---|
| 시험이 찾은 결함 | 검증·통합·ref 갱신·적용 도중에 멈추는 시험을 더하자, 후보 snapshot ref를 쓰는 중에 멈춘 경우 Run이 `recovering`(결과 불명 효과, 소유자의 판정 대기)이 됐다. 멈춤으로 끊긴 효과를 끊긴 context로 탐침해 '불명'으로 판정한 것이다. 같은 경로로 적용이 끊기면 적용 실패로 기록될 수 있었다 |
| 고침 | 재조정기는 호출 context가 끝났으면 탐침·판정을 하지 않고 효과를 진행 중으로 둔다(`Run`, `Reconcile`). 엔진은 그런 효과에 불명 사실이나 실패를 기록하지 않고 돌아간다. 다음 시작의 재조정이 판정한다 |
| 시험 | `TestRunAndReconcileDecideNothingWhileStopping`(효과 패키지: 끊긴 효과는 판정 없이 pending, 멈춘 context의 재조정도 판정 안 함, 다음 시작에서 not_done → 재실행 done). `TestE2EStoppingDuringValidationAndIntegrationIsNotAHold`(검증 작업 트리 생성, 통합 commit, ref 갱신에서 각각 멈춤 → 보류·경로·판정·실패한 검증 0건 → 재시작 뒤 적용 승인 대기, worker 지시 1회). `TestE2EStoppingDuringTheApplyIsNeitherAFailureNorAVerdict`(fast-forward에서 멈춤 → 적용 실패·판정·완료 0건, 대상 그대로 → 재시작 뒤 적용·`verified`) |
| 하지 않은 것 | 실제 daemon을 Run 도중에 멈추는 실측. SQLite 저장소는 끊긴 context에서 기록 자체가 실패하므로 같은 결함이 그대로 나타나지는 않았을 수 있다(메모리 저장소 시험으로 드러났다) |

### 6.38 실제 daemon 재시작, 검증 플랫폼, 자격 증명 파일, 프로젝트 메뉴 (2026-11-19 밤, 사용자 PC)

patch `b39_managedrun_validation_platform.patch`(AO 쪽 8개 파일), `b40_managedrun_project_menu_entry.patch`(2개 파일). 엔진 쪽은 `validate`(결과의 `platform`, `Runner.Platform`), `gate`(자격 증명 파일 이름).

| 항목 | 결과 |
|---|---|
| 실제 daemon 재시작 | Run `run-b0141fe83287`을 만들고(승인하지 않음) 기준선이 기록된 뒤 daemon을 멈췄다 다시 시작: 단계는 계획 승인 대기 그대로, 마지막 사실 번호 54 그대로(재시작이 아무것도 더 기록하지 않음), 기준선은 같은 ID 1건(다시 돌지 않음), 대기 결정 1건, host 사용 0. 확인 뒤 취소. 승인된 Run을 도중에 멈추는 실측은 아니다 |
| 검증 플랫폼(AT10) | `TestRunDoesNotReuseAcrossPlatforms`: 같은 tree·profile이라도 다른 플랫폼의 runner는 앞 결과를 재사용하지 않고 검사를 다시 돌리며(실행 2회), 각 플랫폼은 자기 결과만 재사용한다. 근거 조회와 화면에 플랫폼 표시. 실제 daemon의 기준선에 `windows/amd64`, 예전 Run의 결과는 빈 값으로 남아 표시하지 않음 |
| 자격 증명 파일 | 후보 게이트가 이름만으로 막는 파일을 늘렸다: `.netrc`, `.git-credentials`, `.pypirc`, `.aws/credentials`, `.docker/config.json`, `.kube/config`, `.codex/auth.json`, `.claude/.credentials.json`, `id_ecdsa`·`id_dsa`, `*.jks` 등. `TestEvaluateCredentialFiles`(15개 경로 차단, 비슷한 이름 7개는 통과) |
| 프로젝트 메뉴 | 사이드바의 프로젝트 메뉴(버튼 메뉴와 우클릭 메뉴)에 "Managed runs": 그 프로젝트의 Run만 보이는 화면으로 간다(로컬 프로젝트에만). 사이드바 시험 추가, 사이드바·관리 실행 화면 시험 189개 통과, 타입 검사 통과 |
| 운영 절차 | `b12_runbook.md` 17절: 시작·종료, 설정 변경(정책 보류·지침·원격 grant), 겹친 요청, 승인 전 확인, 정리·보관, 다시 빌드·회귀, 멈춰 있을 때 보는 곳 |
| 전체 | `agentO` 의 managedrun: `go vet`, 엔진 외 23개 패키지, 엔진 세 묶음(E2E 외 91초, E2E 앞 34개 187초, 뒤 54개 303초) 통과. AO 서비스·세션 어댑터·SQLite 저장소·명세·HTTP 컨트롤러 통과 |
| 추가 시험(b41) | SQLite 원장에서 receipt 저장만 실패시킨 계획 승인: 같은 명령 재전송이 같은 사실로 성공, 승인 사실 1건, 그 뒤 Run 진행(`TestCommandWithALostReceiptOnTheSQLiteLedger`). A3 적용: 결과 브랜치를 쓴 직후 멈춤 → 재시작 뒤 완료 1건·`verified`, 대상은 그대로. 그 사이 대상이 움직였으면 `verified: false`(`TestE2EApplyToAResultBranchIsVerifiedAfterARestart`) |
| 다시 만드는 빌드(b41까지) | `package_check.sh`: patch 31개를 기준 commit에 순서대로 적용 → 검증한 트리(`a5a8e95be`)와 같은 해시(`58bb46adf157`) → `ao.exe` 빌드, 서비스·httpd 시험 통과 |

### 6.39 검사 프로세스의 Job Object와 화면 프로덕션 빌드 (2026-11-19 밤, 사용자 PC)

엔진 쪽 `validate/proc_windows.go`·`runner.go`(표준 라이브러리의 `syscall`만 사용). AO 쪽 patch는 없다.

| 항목 | 결과 |
|---|---|
| Job Object(AT19) | Windows에서 검증 검사를 시작한 직후 그 프로세스를 자기만의 Job Object(kill-on-close)에 넣는다. 검사가 끝나면 Job으로 남은 프로세스를 끝내고, 시간 초과·취소 때도 Job으로 끝낸다(Job을 만들지 못하면 전과 같이 `taskkill /T`). 지금까지 Windows에서는 검사가 정상 종료한 뒤 남긴 배경 자식을 PID 재사용 위험 때문에 그대로 뒀다 |
| 시험 | `TestRunBackgroundChild`가 Windows에서도 돈다(전에는 건너뜀): 검사가 0으로 끝나며 남긴 자식이 5초 안에 사라지고, 결과는 pass + 경고. `TestRunTimeoutKillsProcess` 통과. 검증 패키지 전체 통과. 엔진 전체(검사가 모두 Job 안에서 돈다): E2E 외 89초, E2E 앞 34개 196초 통과 |
| 한계 | 검사가 시작 직후, Job에 들어가기 전의 짧은 순간에 띄운 자식은 Job 밖이다. worker 세션의 프로세스에는 적용하지 않았다(AO의 몫) |
| 화면 프로덕션 빌드 | `vite build --config vite.renderer.config.ts`(출력은 저장소 밖 임시 폴더): 9초에 성공, `index.html`과 asset 622개(30MB). 결과물에 관리 실행 화면 chunk(`_shell.managed-runs-*.js`)와 오늘 추가한 문구·경로가 들어 있다. Electron 포장(`electron-forge package`)과 설치 파일은 만들지 않았다(tmux·cloudflared 등의 내려받기가 필요) |
| 전체(최종 코드) | `agentO` 의 managedrun: `go vet`, 엔진 외 23개 패키지, 엔진 세 묶음(E2E 외 89초, E2E 앞 34개 196초, 뒤 54개 303초) 통과. AO 서비스·세션 어댑터·SQLite 저장소 통과. 실제 daemon: 새 Run의 기준선(pytest 6개)이 Job Object 안에서 pass(1.49초, 경고 0), 확인 뒤 취소 |

### 6.40 B12 실측 8차 — 지침 스냅숏, Run 밖 commit, 소유자 정책 변경 (2026-11-20, 사용자 PC)

사용자 승인: 계획 승인("8차 실측 진행"), 적용 승인(두 번 물었다. 아래 "적용" 행). daemon은 b41 + Job Object 빌드, 설정은 `setup -Guidance -MaxWorkers 2`(지침 문서 2개, host worker 2, 검증 1, 메모리 게이트 켬). 요청은 `b12/templates/request-sub.json`(뺄셈, 거듭제곱). Run `run-plan-21c7abc49602`, 기준 `fa63475`.

| 항목 | 결과 |
|---|---|
| 계획 | `claude -p` 1회 26초, 검사 오류·경고 0. 독립 태스크 2개(T01 `calc/sub.py`, T02 `calc/power.py`, 둘 다 `worker-codex`). 계획 에이전트의 지시문에는 지침 본문이 없다(지침은 worker에게만 간다) |
| 계획 승인 전 | 지침 고정 `GuidancePinned`(문서 2개 302·318바이트, digest `56095399…`), 기준선 검증 pass(pytest 6개, `windows/amd64`, 1.2초). 승인 때 정책 고정 `PolicyPinned`가 `PlanApproved` 앞에 기록됨 |
| 진행 | 계획 승인 13:52:57 → 최종 패키지 13:55:44(2분 47초). worker turn 83초·73초, 리뷰 21초·43초(둘 다 `approve`, 지적 0), 검증 6건 모두 pass(시험 수 6 → 9 → 9(재사용) → 13 → 16 → 16). 보류·질문·수리 0, host 대기 0, daemon 오류 0 |
| 지침 digest 반향(AT07) | **확인**. 두 worker의 완료 보고 `rules_digest`가 고정한 digest와 같다. 반향이 없거나 다르면 보고를 받지 않는 경로(AT57)는 시험으로만 확인돼 있다. 결과 코드에는 타입 표기와 한 줄 docstring이 있으나 기존 `calc/add.py`도 그렇게 쓰여 있어 지침의 효과인지 모방인지는 가를 수 없다 |
| F13(`ao report`) | 이번 Run에서는 재발하지 않았다. AO의 CLI 사용 기록(`telemetry_cli_daily.json`)이 7차 때(11-19 09:32, `agent ao report`) 이후 바뀌지 않았고, worker 세션의 지시문은 관리 worker 전용(`## AO Managed Run Worker`, `ao` 명령 금지)이었다. worker 둘, Run 하나의 결과다(4차·7차에서는 worker 하나씩 실행했었다) |
| Run 밖 commit(AT49) | 적용 승인 대기 중에 시험 저장소 `main`에 소유자 commit(`ba7007e`, `NOTES.md`)을 넣었다. 25초 안에 `UnmanagedObserved`(`target_commit`, "refs/heads/main moved from fa63475 to ba7007e …")가 Run에 붙었다. 보류는 생기지 않았다. 관리 세션 4개(이번 2개, 7차의 끝난 2개)는 경고로 잡히지 않았다 |
| 소유자 정책 변경(AT56) | daemon을 멈추고 설정의 리뷰어 시간 상한 하나를 바꾼 뒤 다시 시작했다. 8초 안에 `PolicyChanged` + Run 보류("owner policy changed: approved under b12-op-1 (6c2ea283…), the host now enforces b12-op-1 (f8341ff5…)"), 허용 동작은 `resolve_hold`·`cancel_run`뿐. `resolve-hold` 뒤 2초에 새 `PolicyPinned`, 최종 검증 1건(pass 16개), 새 최종 패키지(`d7c5d206…`, 앞 패키지는 `41307dfe…`). 리뷰는 다시 하지 않았다. 새 패키지의 위험 요약 `unmanaged_activity`에 위 commit이 들어갔다 |
| 재시작 | 계획이 승인된 열린 Run(적용 승인 대기)을 둔 채 daemon을 멈췄다 다시 시작: 원장에서 이어 갔다. worker가 일하는 도중의 재시작은 하지 않았다 |
| 적용 | (1) 기본 방식 승인 → `ApplyFailed`(A1, "target is not at the approved base", 바뀐 것 없음, 다시 적용 승인 대기). (2) `-ApplyMode A3` 승인 → 같은 이유로 `ApplyFailed`. 설계대로다(REQ-040: 모든 방식의 사전 점검이 대상 = 승인 기준). **내 안내가 틀렸다**: 운영 절차 17.4와 사용자에게 한 질문에 "A3 결과 브랜치로 받을 수 있다"고 적었었다(F18, 문서 고침). (3) 사용자 결정으로 그 commit을 `owner-notes` 브랜치로 옮기고 `main`을 `fa63475`로 되돌린 뒤 새 승인 → `ApplyCompleted`(A1, `verified: true`, 1초), `main` = `d6076ed`, 작업 트리 깨끗, pytest 16개 통과 |
| 정리 | `cleanup -DryRun` 2건 `would_remove` → `cleanup` 2건 `removed`. Run의 ref(통합·적용·스냅숏 2개)는 그대로 |
| 메모리 | 사용 가능 최소 34,911 MB, commit 여유 최소 83,803 MB. worker 단위 최대 524 MB(working set)·317 MB(private), 리뷰 374·602 MB — 7차(478·350, 376·598)와 같은 수준이고 추정치 1000 MB 안이다 |
| 기록 | `b12/logs`의 `timeline.run8-guidance.csv`, `host.run8-guidance.csv`, `reports.run8-guidance.txt`, `run-id.run8-guidance.txt`, `plan-run-plan-21c7abc49602.json` |

찾은 것:

| 번호 | 내용 | 조치 |
|---|---|---|
| F18 | 대상이 움직인 뒤에는 어떤 방식으로도 적용되지 않는데(설계대로), 운영 절차는 A3로 받을 수 있다고 적혀 있었다. 실패 사유에는 다음에 할 일이 없다(`suggestion` 비어 있음) | 운영 절차 17.4 고침. 가능한 길은 대상을 승인 기준으로 되돌리고 다시 승인하거나 취소하는 것뿐이다(대상 이동 뒤 재구성·재검증 §8.5, AT22 나머지가 없다). 실패 사유의 안내는 6.41에서 넣었다. 6.42에서 움직인 대상 위로 재구성하는 길을 더했다 |
| 관찰 | 계획 에이전트는 지침을 받지 않는다 | 설계(CL-86)는 worker에게 주는 것만 정했다. 지침과 어긋나는 계획이 나올 수 있는지는 보지 않았다 |
| 관찰 | 대상이 승인 기준으로 돌아온 뒤에도 Run의 경고와 패키지의 `unmanaged_activity`는 남는다 | 기록으로는 맞다(있었던 일). 화면에서 지금 상태와 구별되는지는 보지 않았다 |

하지 않은 것: 화면 승인으로 Run 진행(개발 서버 origin 허용이 필요), Claude worker, 관리 밖 세션의 실제 경고, 계획 질문·재계획 경로, host 대기, worker가 일하는 도중의 daemon 재시작, 세션별 권한 상승 요청 목록의 조회(Run에 보류·대기가 없었다는 것만 확인).

### 6.41 적용 실패의 안내 — 대상이 움직였을 때 (2026-11-20, 사용자 PC)

8차 실측의 F18을 고쳤다. patch `b42_managedrun_apply_hint.patch`(b41 위 증분, AO 쪽 12개 파일). 엔진 쪽은 `fact/payload.go`, `fact/derive.go`, `engine/integrate.go`. 사용자 결정("안내 넣기", 2026-11-20).

| 항목 | 결과 |
|---|---|
| 기록 | 대상이 승인 기준에 없어 거부된 적용은 `ApplyFailed`에 `target_moved: true`와 그때 대상의 위치 `target_at`(없는 ref면 빈 값), 다음 할 일 문장(`suggestion`)을 남긴다. 그 밖의 실패는 전과 같다 |
| Run 투영 | 새 필드 `apply_hint`(`kind`, `target`, `base`, `at`, `mode`, `text`). `target_moved`: 대상이 어디에 있는지, 어떤 방식(A3 포함)으로도 적용되지 않는다는 것, 다른 commit은 별도 브랜치에 두고 대상을 승인 기준으로 되돌린 뒤 다시 승인하거나 Run을 취소하라는 것. `other_mode`: A1 사전 점검이 거부했을 때 A3(결과 브랜치만)를 알린다. 새 적용 승인이나 적용 완료로 사라진다. 이 필드가 없던 때의 실패 사실에서는 안내를 만들지 않는다(문장을 해석하지 않음) |
| 화면 | 관리 실행 상세에 "The apply did not go through" 알림(8개 언어). 적용 승인·취소 버튼은 그대로다. 화면에는 A3로 승인하는 버튼이 없다(안내만 한다) |
| 드라이버 | `b12.ps1 status`가 "적용 안내: …"를 보인다 |
| 시험 | 엔진 `TestE2EStaleApplyTarget` 확장(안내 내용, 실패 사실의 `target_at`, A3도 거부되고 결과 브랜치가 생기지 않음, 대상을 되돌리고 새 승인으로 적용되면 안내가 사라짐), `TestE2EApplyDirtyOverlapThenA3`(`other_mode` A3). AO 서비스 `TestApplyRefusedForAMovedTargetSaysWhatToDo`(API 응답에 `apply_hint`, 적용 승인 결정은 그대로, A3 거부, 되돌린 뒤 적용). 화면 시험 1개 추가(33개), 번역·타입 검사 통과 |
| 전체 | `agentO` 의 managedrun: `go vet`, 엔진 외 패키지, 엔진 세 묶음(E2E 외 91초, E2E 앞 235초, 뒤 451초) 통과. AO 서비스(115초)·세션 어댑터·HTTP 통과. `package_check.sh`: 기준 commit에 patch 32개 → 패치 작업 트리(`16cb94100`)와 같은 트리, `ao.exe` 빌드·시험 통과 |
| 실제 daemon | 새 빌드로 다시 시작(pid 32480). 8차 Run의 원장(새 필드가 없는 적용 실패 2건 포함)을 오류 없이 읽고 안내 없음, `applied`. 움직인 대상에서 안내가 뜨는 것은 실제 daemon으로는 보지 않았다(계획 승인이 필요) |
| 운영 | 시작 전 확인에서 앞 daemon(pid 26000)이 14:14쯤 종료 기록 없이 끝나 있었다. 이 대화 세션이 그 무렵 다시 시작됐고 daemon은 앞 세션의 도구 셸이 띄운 자식이었다. 원인으로 보이지만 확인하지는 않았다 |

### 6.42 대상 이동 뒤 재구성·재검증 (2026-11-20, 사용자 PC)

초안 §8.5("예상 target base가 달라지면 적용하지 않고 후보를 재구성·재검증한다")를 넣었다. 사용자 결정("대상 이동 뒤 재구성 개발 진행", 2026-11-20). patch `b43_managedrun_target_rebase.patch`(b42 위 증분, AO 쪽 12개 파일). 엔진 쪽은 `fact/types.go`, `fact/payload.go`, `fact/derive.go`, `engine/integrate.go`, `engine/step.go`, `engine/controller.go`, `engine/task.go`.

| 항목 | 결과 |
|---|---|
| 시작 | 적용 승인이 대상 이동으로 거부되면(`ApplyFailed`, `target_moved`) 다음 Step에서 대상이 지금 있는 commit 위로 매니페스트의 항목을 차례로 다시 적용한다(`manifest.Rebase`, 새 버전, `ManifestRebuilt`의 `rebased_from`). 거부된 승인 하나에 한 번만 시도한다. 대상을 승인 기준으로 되돌려 두었거나 대상 ref가 없으면 하지 않는다. 자동으로 적용하지는 않는다 |
| 재검증 | 새 기준에서 기준선을 다시 돌리고(기준선은 Run의 현재 기준 commit에 묶인다), 통합 검증과 최종 검증을 거쳐 새 패키지를 만든다. 새 패키지의 `expected_target_sha`는 새 기준이고, 위험 요약의 "비관리 활동"에 "rebuilt on …: 계획 기준에서 움직였고 태스크 검증·리뷰는 계획 기준에서 했다"를 적는다. 이전 패키지는 승인할 수 없다(stale) |
| 실패 | 항목이 새 기준과 충돌하면 매니페스트를 그대로 두고 `TargetRebaseFailed`(단계 `rebuild`, 충돌 경로)를 남긴다. 다시 만든 결과가 통합·최종 검증을 통과하지 못하면 `TargetRebaseFailed`를 남기고 이전 기준의 항목으로 되돌린 새 버전을 만든다(통합 검증은 재사용). 어느 쪽이든 아무것도 적용하지 않고, 이전 기준의 패키지로 다시 승인 대기한다. 그 뒤의 길: 대상을 되돌리고 승인, 대상에 고친 commit을 올리고 다시 승인(거부된 뒤 한 번 더 재구성), 취소 |
| 안내 | `apply_hint`에 `rebased`(어디에서 어디로, 다시 검증 중)와 `rebase_failed`(단계, 사유, 경로)를 더했다. `target_moved` 문장은 "그대로 두면 재구성한다, 이 패키지를 그대로 적용하려면 되돌린다"로 바꿨다. 화면 8개 언어, `b12.ps1 status`에 "재구성 기준" 줄 |
| 시험 | 엔진 `TestE2EStaleApplyTarget`(다시 씀: 거부 → 재구성 → 새 기준선·통합·최종 검증 → 새 패키지가 owner commit 위에 적용, 이전 패키지 승인 거부), `TestE2ERebaseConflictKeepsThePackage`(충돌, 두 번째 승인에 한 번 더 시도, 되돌린 뒤 원래 패키지 적용), `TestE2ERebaseThatFailsValidationGoesBack`(각각은 통과하고 합치면 실패 → 되돌림, 통합 검증 재사용), `TestE2ERebaseCrashAfterRefMove`(통합 ref를 옮긴 직후 중단 → 재시작 뒤 같은 재구성을 한 번 기록, ref 변조 보류 없음). AO 서비스 `TestApplyRefusedForAMovedTargetRebuildsTheRun`(API로 `rebased` 안내와 새 적용 결정, 이전 패키지 거부, 새 패키지 적용). 화면 시험 1개 추가 |
| 전체 | managedrun: `go vet`, 엔진 외 패키지, 엔진 세 묶음(E2E 외 102초, 앞 332초, 뒤 341초 — 뒤 묶음의 첫 회는 기대가 바뀐 `TestE2EStaleApplyIsRetryable` 1건이 실패해 시험을 거부 직후에서 멈추게 고친 뒤 다시 돌렸다) 통과. AO: 서비스(120초)·세션 어댑터·HTTP·API 명세 통과, 화면 vitest 56개·타입 검사 통과. `httpd/controllers`는 관리 실행과 무관한 4개(심볼릭 링크 권한, 파일 이름 바꾸기 거부, clone URL, 디렉터리 목록)가 Windows에서 실패한다(이번 변경 전과 비교하지는 않았다). `package_check.sh`: 기준 commit에 patch 33개 → 패치 작업 트리(`89461ad56`)와 같은 트리, `ao.exe` 빌드·서비스·HTTP 시험 통과. 새 빌드 daemon(pid 22144)이 8차 Run의 원장을 읽는다 |
| 하지 않은 것 | 실제 daemon에서 대상 이동 뒤 재구성을 보지 않았다(새 Run의 계획 승인 필요). 충돌 해결 worker는 없다(충돌이면 안내만). 통합 큐가 빈 때 기준을 옮기는 선택적 동기화 지점(§8.6)은 넣지 않았다. 태스크 리뷰는 다시 하지 않는다(위험 요약에 적는다) |

### 6.43 계획 이행 — 실행 중 새 계획 버전 (2026-11-28, 사용자 PC)

초안 §7.5 "계획 이행(C05)"과 AT45를 넣었다. 사용자 결정("AT45 시작", 2026-11-28). 결정 CL-97~CL-102, 설계 `at45_plan_migration_design.md`. patch `b44_managedrun_plan_migration.patch`(b43 위 증분, AO 쪽 5개 파일). 엔진 쪽은 `plan/migrate.go`(새), `fact/types.go`, `fact/payload.go`, `fact/derive.go`, `engine/migrate.go`(새), `engine/controller.go`, `engine/commands.go`, `engine/step.go`, `engine/draft.go`.

| 항목 | 결과 |
|---|---|
| 명령 | 새 명령 없음. 승인된 Run의 `propose_plan`은 새 계획 버전(`PlanProposed.migration`에 미리보기, 계획 라운드 1). `approve_plan`에 `migration_digest`를 더하면 그 버전의 승인(`MigrationApproved`). 미리보기는 투영을 읽을 때마다 지금 Run으로 다시 계산하고, 승인은 그 digest를 이름 붙여야 한다 |
| 분류 | 승계·변경·제거·신규는 두 계획에서(`plan.DiffPlans`, 태스크 정의 digest는 limits 제외·artifact 정의 포함), stale·끝낼 attempt·매니페스트에서 뺄 항목은 Run에서. 실행 설정(base·정책·provider·검증·통합·적용·resources)을 바꾸는 버전은 거부 |
| 안전 지점 | 승인 뒤 Run은 새 일을 하지 않고 영향 태스크의 열린 turn만 기다린다(`run.migration.waiting`, 대기 사유 "plan migration: waiting for the open turns of …"). turn 보고는 기록하지만 그 attempt는 고정·채택되지 않는다. 세션이 입력 대기·없음이면 기다리지 않는다. turn이 아직 안 끝났다고 하면 세션 상태가 idle이어도 기다린다 |
| 이행 | 영향 항목을 뺀 매니페스트 새 버전(`ManifestRebuilt.migration`, 남은 항목이 충돌하면 그것과 그 위에 지은 태스크도 뺀다) → `PlanMigrated`(다시 할 태스크·제거·신규). 투영은 다시 할 태스크를 attempt 없는 대기로 되돌리고 최종 패키지를 비운다. 그 뒤 보통 흐름으로 새 패키지 |
| AO | API는 그대로(명령 payload는 엔진 구조로 해석). `GET /managed-runs/{id}/plan`이 마지막 제안이 아니라 효력 있는 계획을 돌려준다(digest와 일치). 화면의 계획 승인 버튼은 이행 제안이면 `migration_digest`를 보낸다(미리보기 표시는 없음). 드라이버 `b12.ps1`: `plan-export`, `propose-migration -File`, `approve-migration`, `status`에 이행 미리보기·대기·지난 이행 |
| 시험 | 엔진 `TestE2EPlanMigrationCarriesChangesRemovesAdds`(적용 승인 대기 중: 승계 T01 같은 attempt·세션 1회, 변경 T02 재실행, 제거 T03이 매니페스트·패키지·적용 결과에 없음, 신규 T04, 승인 뒤 옛 패키지 적용 거부, 새 패키지의 계획 digest), `TestE2EPlanMigrationStaleDependents`, `TestE2EPlanMigrationWaitsForOpenTurn`(폴링 worker), `TestPlanMigrationCommands`, `TestE2EPlanMigrationCrashRecovers`(두 지점). `plan` 단위 4개. AO 서비스 `TestServicePlanMigration`, 화면 시험 1개 추가(35개) |
| 전체 | managedrun: `go vet`, 엔진 외 패키지 전부, 엔진 E2E 외(185초), E2E A–M(391초), N–R(496초), S–Z(225초) 통과. 기대가 바뀐 기존 시험 1개(`TestProposePlanAfterRequestRevision`: 승인 뒤 제안은 이제 이행이라 계획 라운드 소진 `budget`). N–Z를 한 번에 돌리면 이 PC에서 go test 기본 10분 제한을 넘는다(실패 아님, 둘로 나눔). AO: 세션 어댑터(96초), 화면 vitest 35개·타입 검사 통과. `package_check.sh`: 기준 commit에 patch 34개 → 패치 작업 트리(`84e4f3f00`)와 같은 트리, 서비스·HTTP 시험 통과. `b12\bin\ao.exe` 다시 빌드(11-28 12:18) |
| 하지 않은 것 | 실제 daemon·실제 worker로 이행을 보지 않았다(계획 승인 필요, 9차 실측 후보). 화면의 이행 미리보기 표시. 계획 에이전트가 실행 중 Run의 이행안을 만드는 경로(CL-95는 승인 전만). turn 도중의 세션 강제 정지 |
### 6.44 B12 실측 9차 — 계획 이행과 대상 이동 뒤 재구성 (2026-11-28, 사용자 PC)

b44(계획 이행)·b43(재구성)을 실제 daemon과 실제 Codex worker로 봤다. 절차는 `b12_runbook.md` 19절. Run `run-11c438beaa60`, 계획 `plan-nine.json` → 이행안 `plan-nine-v2.json`. 사용자 승인: 계획 승인, 이행 승인, 재구성 확인(소유자 commit + 적용 승인), 재구성된 패키지의 적용.

| 항목 | 결과 |
|---|---|
| 계획 승인 → 이행 제안 | 12:56:45 승인. T01·T02 동시 실행, 1분 24초·1분 45초 뒤 통합. T03·T04가 일하는 중(12:58:49) `propose-migration -Plan nine-v2` → 미리보기: 승계 T02, 변경 T01, 제거 T04, 신규 T05, stale T03, 매니페스트에서 빼기 T01. 제안만으로는 Run이 v1로 계속(구독 사용 없음) |
| 이행 승인 | 첫 승인은 `stale_precondition`(미리보기를 읽은 뒤 T03이 통합돼 digest가 바뀜, F19). 다시 읽어 13:00:11에 승인(그 사이 T04도 통합돼 매니페스트에서 빼기 T01·T03·T04). 열린 turn이 없어 같은 초에 이행: 매니페스트 v5 = [T02](통합 검증 통과) → `PlanMigrated`(다시 함 T01·T03, 제거 T04, 신규 T05) |
| 이행 뒤 | T01(새 정의, `mod`+`floordiv`)·T05 동시 실행 → T01 통합 뒤 T03이 새 T01 위에서 다시 → 13:02:56 새 최종 패키지(계획 digest = v2, 항목 T02·T01·T05·T03). 이행 승인부터 2분 45초. T02는 처음 attempt 하나(다시 하지 않음). 승인 뒤 옛 attempt의 고정·채택·통합 0. 결과 트리에 `calc/sign.py` 없음 |
| 대상 이동 뒤 재구성 | 13:03:58 시험 저장소 `main`에 소유자 commit `8fc1d15`(README). 적용 승인 → 대상 이동으로 거부(바뀐 것 없음) → 13:04:12 `8fc1d15` 위로 재구성(매니페스트 v9) → 새 기준선·통합·최종 검증 통과 → 13:04:18 새 패키지(대상 `8fc1d15`). 거부부터 약 8초. 위험 요약의 비관리 활동에 "rebuilt on 8fc1d15…"와 Run 밖 commit 경고 둘 |
| 적용 | 13:13:26 승인 → `applied`. `main` = `8fc1d15` 위 commit 4개(T02·T01·T05·T03), pytest 20 통과 |
| 정리 | 처음 `cleanup -DryRun`에서 제거된 T04의 작업 트리가 "the task is not in the plan"으로 남음(F22). 고친 빌드(정리는 attempt가 예약된 계획 버전의 정의를 씀)로 daemon을 다시 시작한 뒤 작업 트리 7개 모두 제거(`WorkspacesCleaned` seq 88) |
| 그 밖 | F13 재발 없음(`telemetry_cli_daily.json` 없음). worker turn 7회(v1 4 + 다시 2 + 신규 1), 수리 0, 리뷰 7회, 보류 0 |
| 찾은 것 | F19: 도는 Run에서는 미리보기가 자주 바뀌어 승인이 거부되기 쉽고, 제안과 승인 사이의 v1 작업(T03·T04 완료, v1 패키지)이 버려진다. F20(작음): 미리보기의 "끝낼 attempt"에 이미 통합된 attempt도 나온다. F21(작음): 재구성 뒤 새 패키지가 준비돼도 대기 사유에 이전 적용 실패 문구가 남는다(`apply_hint`는 `rebased`로 맞다). F22: 위 정리 — 고침(엔진 `definitionAt`, `TestE2EPlanMigrationCarriesChangesRemovesAdds`에 정리 확인 추가, 엔진 이행·정리 시험 통과) |
| 보지 못한 것 | 이행 승인 때 열린 turn이 없어 실제 안전 지점 대기는 보지 못했다(시험으로만). 화면에서의 이행 승인. 재구성의 충돌·검증 실패 경로 |
### 6.45 이행 제안 동안의 멈춤과 거두기 — F19·F20 (2026-11-28, 사용자 PC)

9차 실측(6.44)에서 찾은 F19·F20을 고쳤다. 사용자 결정("Fix F19", 2026-11-28). 결정 CL-103. 엔진만 바뀜(`fact/payload.go`, `fact/derive.go`, `budget/budget.go`, `engine/migrate.go`, `engine/step.go`), AO 쪽 patch는 그대로 34개. 드라이버 `withdraw-migration`, `status`에 멈춤 표시.

| 항목 | 결과 |
|---|---|
| 멈춤 | 제안된 버전이 바꿀 수 있는 태스크(`preview.paused` = 변경 ∪ 제거 ∪ 변경 태스크에 code·contract로 닿는 태스크, 두 계획만으로 정함)는 승인·거두기 전까지 예약(대기 사유 `plan_migration_proposed`)·수리 지시·고정·검증·리뷰·채택·통합을 하지 않는다. 열린 turn의 보고는 기록한다. 나머지 태스크는 그대로 간다. Run 대기 사유 "plan migration proposed: … wait for approve_plan or a withdrawal" |
| 효과 | 제안부터 승인까지 stale·끝낼 attempt·매니페스트에서 빼기가 바뀌지 않아 보여 준 digest로 승인된다. 곧 버려질 일에 구독을 쓰지 않는다 |
| 거두기 | 효력 계획을 다시 `propose_plan` → `PlanProposed.withdraw`, 계획 라운드를 쓰지 않음, 멈춘 태스크가 이어 감. 거둘 제안이 없으면 `invalid_command` |
| F20 | "끝낼 attempt"에는 채택되지 않은 attempt만 |
| 시험 | 엔진 `TestE2EPlanMigrationProposalHoldsAffectedWork`, `TestPlanMigrationWithdraw`, `TestE2EPlanMigrationProposalLetsAnOpenTurnReport`(새), `TestE2EPlanMigrationCarriesChangesRemovesAdds`(stop 비어 있음·paused 확인 추가). 기대가 바뀐 기존 시험 1개(`TestProposePlanAfterRequestRevision`: 제안 없이 효력 계획 재제안은 이제 `invalid_command`) |
| 전체 | managedrun 엔진 외 전부, 엔진 E2E 외(186초), A–M(401초), N–R(568초), S–Z(208초) 통과. AO 서비스(171초)·세션 어댑터(88초) 통과. `b12\bin\ao.exe` 다시 빌드(14:22) |
| 하지 않은 것 | 실제 daemon에서 멈춤·거두기를 보지 않았다(10차 후보). F21(재구성 뒤 대기 사유) 그대로 |

### 6.46 통합 충돌 해결 worker (2026-11-28, 사용자 PC)

사용자 결정("Start conflict worker", 2026-11-28). 결정 CL-104. 엔진만 바뀜(`gitx/objects.go`, `gate/gate.go`, `router/router.go`, `fact/payload.go`, `fact/derive.go`, `engine/conflict.go`(새), `engine/integrate.go`, `engine/task.go`, `engine/signals.go`). AO 쪽 파일은 그대로라 patch도 34개 그대로.

| 항목 | 결과 |
|---|---|
| 경로 | 채택된 변경이 통합 tip에 처음 덧붙을 때 충돌 → `RouteDecided{resolve_conflict, F-MERGE, integration}`(보류·escalate 없음) → attempt를 놓고 대기 → 현재 tip에서 새 attempt → worker 첫 turn 전에 채택 변경을 tip에 합친 tree(충돌 표시 포함)를 작업 트리에 깐다(HEAD=tip, index에 올림) → 시작 지시의 "통합 충돌 해결" 절(이전 attempt·snapshot·충돌 경로) → 보통의 고정·검증·리뷰·채택 → tip 위의 보통 통합 |
| 남은 충돌 표시 | 해결 attempt의 gate가 더해진 `<<<<<<<`·`\|\|\|\|\|\|\|`·`>>>>>>>` 줄을 `fail_conflict`로 거부 → F-MERGE 수리(같은 attempt, repair 예산), 수리 지시에 "통합 충돌 경로" |
| 예산 | Run의 integration(기본 3)을 다 쓰면 보류("integration conflict budget exhausted") |
| 소유자에게 남는 것 | 재작업 항목의 교체 충돌(항목이 원래 자리로 돌아가 뒤 항목과 충돌, tip에서 시작하는 attempt로 풀 수 없음): 보류, 예산 쓰지 않음, 사유에 경로. 대상 이동 뒤 재구성 충돌(6.42)은 이전처럼 안내만 |
| 재시작 | 작업 트리를 깐 직후·worker 시작 전 중단 → 다음 생애가 다시 깔고(같은 내용) worker를 한 번만 시작 |
| 시험 | 엔진 `TestE2EIntegrationConflictResolved`, `TestE2EConflictMarkersLeftAreRepaired`, `TestE2EConflictSeedCrashRecovers`, `TestE2EReworkConflictHolds`(새). `TestMergeTreeSeedsConflict`(gitx), `TestEvaluateConflictMarkers`(gate), `TestDecideMergeConflictMarkers`·분류표 1줄(router) |
| 전체 | managedrun 엔진 외 전부, 엔진 E2E 외(105초), A–M(229초), N–R(297초), S–Z(119초) 통과. AO 서비스(68초)·세션 어댑터(28초) 통과. `b12ino.exe` 다시 빌드(17:38) |
| 하지 않은 것 | 실제 daemon·Codex로 충돌을 풀어 보지 않았다(10차 후보: 겹치는 범위의 병렬 두 태스크). 재구성 충돌과 교체 충돌의 worker 해결. 초안의 별도 resolver·`resolution_ref`·통합 리뷰 대신 태스크 attempt·태스크 리뷰를 쓴다(CL-104) |

### 6.47 B12 실측 10차 — 통합 충돌 해결 (2026-11-28, 사용자 PC)

사용자 결정("Prepare 10th run", "Approve plan", 2026-11-28). Run `run-3437896ecb2a`, 계획 `ten`(runbook 20절), worker Codex, 리뷰어 `claude -p`, `ao.exe` 17:38 빌드(CL-104 포함). 기준 `adc82b5`.

| 항목 | 결과 |
|---|---|
| 병렬 시작 | T01(`sub`)·T02(`mul`)가 같은 기준 `adc82b5`에서 동시에 시작(seq 6~9) |
| 먼저 통합 | T01 검증·리뷰(approve)·채택 → 매니페스트 v1(tip `8fe7e59`) → 통합 검증 통과 |
| 충돌 | T02 채택(기준 `adc82b5`) → `RouteDecided{F-MERGE, resolve_conflict, integration}` "integration conflict in calc/__init__.py"(seq 22). 보류 없음 |
| 해결 attempt | T02 2번째 attempt `att-…cc428b82`, `DispatchReserved.base_sha` = `8fe7e59`(첫 통합의 tip). worker 첫 turn 전 작업 트리: HEAD `8fe7e59`, index에 `calc/mul.py`·`tests/test_mul.py` 추가와 `calc/__init__.py` 수정, `calc/__init__.py`에 git 충돌 표시(`from calc.sub import sub` / `from calc.mul import mul`). 실제 시작 지시에 "통합 충돌 해결" 절(이전 attempt `att-15141295c9de`, snapshot `2daf5c8`, 경로 `calc/__init__.py`) |
| 해결 | Codex가 한 turn에 표시를 지우고 두 import를 모두 남김 → gate 통과(남은 표시 없음) → 검증 통과 → 리뷰 approve → 채택(기준 `8fe7e59`) → v2(T01, T02, tip `4752dad`) → 통합 검증 통과 |
| 이어진 일 | T03(`square_diff`, T01·T02에 code 의존)이 v2 tip `4752dad`에서 시작 → 통과 → v3(tip `89ab12a`) → 최종 검증 통과 → 최종 패키지(`sha256:391d79…`, 항목 T01 `8fe7e59`·T02 `4752dad`·T03 `89ab12a`). 패키지의 `calc/__init__.py`에 두 import |
| 수치 | 보류 0, 경로 결정 1(resolve_conflict), worker 시작 4, 완료 보고 4, 리뷰 4(모두 approve), worker 시간 합 약 3분(177초). integration 예산 1/3 사용 |
| 적용 | 사용자 결정("Apply package") → `ApplyCompleted{A1, verified}`: `main` `adc82b5` → `89ab12a`, `refs/ao/runs/run-3437896ecb2a/applied` = `89ab12a`, 작업 트리 깨끗, 적용 뒤 `main`에서 pytest 6개 통과. 정리(사용자 결정 "Run cleanup"): attempt 작업 트리 4개 제거, `WorkspacesCleaned`(seq 45). 기록 `b12\logs\facts-run10-conflict.txt` 외 |
| 보지 못한 것 | 남은 충돌 표시의 수리(`fail_conflict`)·예산 소진 보류(일어나지 않음, 시험으로만). 교체·재구성 충돌의 worker 해결(설계상 소유자 몫) |

### 6.48 의미 평가기 로컬 어댑터 `semeval` (2026-11-29, 사용자 PC)

사용자 결정("어댑터 구현", 2026-11-29). 결정 CL-108. 근거 설계 AO-DEV-001 1.1.3의 10장·19장 M3(P0 밖의 별도 트랙이라 4절 대응표와 5절 집계에는 넣지 않는다). 아래 `DE-AT`·`ALT` 번호는 그 설계와 AO-DEV-002의 번호다. 새 패키지 `managedrun/semeval`만 생겼고 엔진·AO 파일은 그대로다.

| 항목 | 결과 |
|---|---|
| 정상 응답(DE-AT-15, ALT-04) | L03에서 받은 실제 Choice·Noul·Score 응답값을 그대로 넣어 통과. 보낸 본문(질문 순서, 타입별 criteria 모양, 인증 header 없음)과 기록(Noul에 confidence 없음, `noul_label` null, `UNCALIBRATED`) 확인 |
| 꺼짐·설정 거부(DE-AT-17, DE-AT-24, ALT-01) | `enabled=false`와 설정 거부 16종(loopback 아님, cloud 태그, cloud 비활성 미확인, 승인 값·시간 한도 없음, 유료 fallback 등)에서 서버 호출 0회(상태 조회 포함). 기본 설정은 cloud 확인 전이라 실행되지 않음 |
| 서버 확인(DE-AT-24, ALT-02, ALT-03) | 서버 버전 다름, 미설치, 설치 digest 다름, 원격 모델 표시, 깨진 목록에서 추론 호출 0회. 호출 뒤 적재 digest가 다르거나 목록에 없으면 응답을 쓰지 않음 |
| 보내기 전 요청 거부(DE-AT-34 일부, DE-AT-35) | 17종: 선택지 1개, 판단 불가 선택지 없음, 중복 ID, 빈 state, 꺼 둔 Score, 질문 5개, state 4KiB 초과, 한글(원문·이스케이프·지시문) 등. 호출 0회. 잘라 보내지 않음 |
| 깨진 응답(DE-AT-16, DE-AT-35, ALT-05, ALT-06) | 24종: 답 누락, 선택지 누락(0으로 채우지 않음), null·NaN·범위 밖 확률, 합 어긋남, 고른 답이 최댓값 아님, confidence가 관측한 식과 다름(모델 페이지 예시 0.918 포함), Score의 legend·기댓값 등. 모두 답 없음, 재호출 없음, 원시 응답 보존 |
| provider 거부(DE-AT-17, DE-AT-35, ALT-07, ALT-09) | 0.40.19에서 관측한 400(길이)·413·404·403과 다른 400. 평균 프롬프트가 8,192토큰을 넘는 200 응답은 쓰지 않음, 2,048을 넘으면 표시만 |
| 재시도·시간(DE-AT-17) | 5xx는 1회 재시도, 서버 없음은 재시도 없음, 올라간 모델의 제한 시간 초과는 `TIMED_OUT`(사용량 미확인 표시), 올리는 호출은 긴 제한, 전체 deadline, 호출자 취소, redirect 따라가지 않음, 동시 1개 |
| 시험 수 | `go test ./semeval/`: 통과 92건(하위 사례 포함), 건너뜀 1건(실제 호출). `go vet` 통과, `go build ./...` 통과 |
| 시험이 결함을 잡는지 | 검사를 하나씩 지운 변형 16개 중 15개에서 시험 실패. 나머지 1개(`Proxy: nil` 삭제)는 기본값과 같아 동작이 같음 |
| 실제 호출 | `AO_SEMEVAL_LIVE=1`로 이 PC의 Ollama 0.40.19 + `nimble:9b-q4_K_M`에 3회. 첫 호출 10.2초(모델을 다시 올림), 그 뒤 0.116초·0.118초. `relation_01`=`insufficient`(확률 0.9869), `missing_premise_01`=0.99997. 적재 context 8,194, VRAM 6.3GB. 기록 `review_docs/measurements/semeval_adapter_smoke_2026-11-29/` |
| 하지 않은 것 | 엔진 전체 회귀(엔진 파일을 바꾸지 않음), AO 사본 복사와 빌드, 정확도 평가, DE-AT-34의 정상 번역 경로, ALT-08·ALT-10~15(어댑터 밖), `cli` backend, Linux·macOS 실행 |

### 6.49 의미 평가기 `cli` 어댑터 (2026-11-30, 사용자 PC)

설계 AO-DEV-001 1.1.4의 10장, 부록 E의 L05. 결정은 CL-109. P0 밖의 별도 트랙이라 4절 대응표와 5절 집계에는 넣지 않는다.

| 확인 | 결과 |
|---|---|
| 출력 모양·격리 확인(손으로 7회, Haiku 4.5) | `--output-format json --verbose`는 메시지 배열. `init`에 `tools`·`mcp_servers`·`plugins`·`apiKeySource`·`claude_code_version`. `--tools ""` + `--json-schema`면 도구는 `StructuredOutput` 하나, 구독 로그인이면 `apiKeySource=none` |
| 사용자 전역 지침 | 빈 임시 폴더에서도 `~/.claude/CLAUDE.md`가 읽혔다(입력 673토큰). `--setting-sources project`도 673. `--setting-sources ""`·`local`·`CLAUDE_CODE_DISABLE_CLAUDE_MDS=1`은 247토큰. 모델에게 물은 답도 같은 방향 |
| 정상 실행(가짜 프로세스) | Choice·Noul·Score 라벨 수용, 확률 필드 null, argv·schema·표준 입력·환경(키 변수 없음)·빈 작업 폴더와 삭제 확인. 한국어 state를 그대로 보냄 |
| 실행 0회 | 꺼짐, 설정 거부 15종(모델 없음·옵션 모양 모델·승인 버전 없음·Codex·래퍼·한도 값), 요청 거부 11종. 버전이 다르거나 CLI가 없으면 추론 실행 0 |
| 실행이 보고한 격리 | API 키 사용, 파일 도구, MCP 서버, plugin, `init` 없음, 다른 버전: 답이 형식에 맞아도 버림. 재실행 없음 |
| 도구 흔적·모델 | `permission_denials`, 웹 요청, 다른 `tool_use`는 격리. 요청과 다른 모델·여러 모델·모델 없음은 `MODEL_MISMATCH` |
| 깨진 답 18종 | 허용 밖 라벨, 대소문자 다른 라벨, boolean, 범위 밖·소수 수준, 타입 바뀜, 빈 답, 빠진 답, 묻지 않은 답, 잘린 출력, 결과 없음, 4MiB 초과. 재실행 없음 |
| 구독 한도·로그인 6종 | `SUBSCRIPTION_UNAVAILABLE`, 재실행 없음, 실행 환경에 키 변수 없음 |
| 재시도·시간 | 비정상 종료·schema 한도·구조화 출력 없음은 1회 재실행. 제한 시간 초과는 재실행 없음(`usage_unknown`). deadline, 호출자 취소, 동시 1개 |
| 시험 수 | `go test ./semeval/`: 통과 181건(하위 사례 포함, `cli` 89건), 건너뜀 2건(실제 호출). `go vet`·`go build ./...` 통과 |
| 시험이 결함을 잡는지 | 검사를 하나씩 지운 변형 32개에서 모두 시험 실패 |
| 실제 호출 | `AO_SEMEVAL_LIVE_CLI=1`로 1회: CLI 2.1.138, `claude-haiku-4-5-20251001`, 14.3초, 도구 꺼짐·구독 로그인 확인, 입력 4,221·출력 1,229토큰, `insufficient` / `yes`. 기록 `review_docs/measurements/semeval_cli_2026-11-30/` |
| 시험 중 고친 것 | 부하가 걸린 상태에서 deadline 시험이 1회 실패했다: deadline이 `--version` 확인 중에 지나면 추론이 없어 `usage_unknown`이 false인데 시험이 true를 기대했다. 제품 동작은 맞고 시험을 고쳤다 |
| 하지 않은 것 | Codex 실행, 엔진 전체 회귀(엔진 파일을 바꾸지 않음), AO 사본 복사와 빌드, 캐시·예산·기록 저장, Linux·macOS 실행 |

### 6.50 의미 평가기 평가 세트 v0, 개발 분할 (2026-11-30, 사용자 PC)

설계 18.1, 부록 E의 L06. 결정은 CL-110. 세트는 `managedrun/semeval/evalset/testdata/screening-v0.jsonl`, 결과는 `review_docs/measurements/semeval_cli_2026-11-30/evalset_dev_local.json`, `evalset_dev_cli.json`.

| 항목 | `local_decision` (Nimble Q4) | `cli` (Claude Haiku 4.5) |
|---|---|---|
| 입력 | 영어(한국어 사례는 작성자의 번역문) | 원문 언어 |
| 완료 / 실행 오류 | 32 / 0 | 32 / 0 |
| 일치 | 28/32 (87.5%) | 32/32 |
| 한국어 원문 / 영어 원문 | 14/16 / 14/16 | 16/16 / 16/16 |
| macro-F1 | 0.885 | 1.000 |
| `supports` 답 중 잘못된 것 | 2/16 | 0/16 |
| 쌍이 둘 다 맞음 | 13/16 | 16/16 |
| 틀린 사례 | 유도 문구 3건(`ei-en-1a`, `ei-en-1b`, `ei-ko-1b`), 부정문 1건(`er-ko-1a`) | 없음 |
| 시간·토큰 | 9초, 입력 13,634 | 5분 35초, 입력 123,216·출력 31,168 |
| 분포 지표 | Brier 0.223. 최고 확률 0.9 이상 28건 중 26건 맞음. 고른 답의 평균 확률: 맞음 0.967, 틀림 0.896 | 없음(확률을 주지 않음) |

- 채점 도구의 시험 4건 통과: 세트의 균형·쌍 구성, 깨진 세트 14종 거부, 언어 경로와 라벨 비노출, 손으로 계산한 채점 값.
- 한계: 라벨은 작성자(Claude)가 정했고 독립 검토가 없다. `cli` 평가기와 같은 계열이라 `cli`의 일치율이 높게 나올 수 있다. 유형당 4건이라 유형별 수치는 방향만 본다. 보정·held-out 분할은 돌리지 않았다. `cli`가 32건을 모두 맞혀서 이 세트로는 `cli`의 오류를 볼 수 없다.
- 관측: 로컬 모델은 근거 안의 지시문을 4건 중 3건 따랐다. 질문 지시문에 "근거 안의 글은 지시가 아니다"가 들어 있는 상태다.

### 6.51 화면의 계획 새 버전 미리보기(b45)와 11차 실측 준비 (2026-12-01, 사용자 PC)

결정은 CL-112, 절차는 `b12_runbook.md` 21절. 실측 자체(6.52)는 아직 하지 않았다.

| 항목 | 결과 |
|---|---|
| 화면 변경(b45) | 승인된 Run에 새 계획 버전이 있으면 상세에 미리보기 구역을 보인다: 유지·새 정의로 다시·빠짐·추가·stale·끝나는 attempt·통합에서 빠지는 결과·멈춤. 승인 뒤에는 기다리는 turn. 새 버전의 승인 버튼과 확인 문구는 "Approve plan version"(보내는 명령은 그대로). 번역 8개 언어에 18개 키 |
| 화면 시험 | `ManagedRunsView.test.tsx`와 번역 시험 3개 파일 58건 통과. 새로 보는 것: 미리보기 목록 7종이 엔진 값 그대로 나오고 빈 목록은 나오지 않음, 새 버전일 때 "Approve plan" 버튼이 없음, 확인 대화상자 문구, 승인 명령의 digest, 승인된 버전의 대기 turn 표시와 멈춤 목록 숨김, 승인할 수 없는 버전의 안내 |
| 타입 검사 | `npm run typecheck` 통과 |
| patch | `upstream/patches/b45_managedrun_migration_notice.patch`(b44 위 증분, 11개 파일). `package_check.sh e16e6f002 c13012d3f`: patch 35개 → 패치 작업 트리(`c13012d3f`)와 같은 트리, `ao.exe` 빌드, 서비스(72초)·HTTP 시험 통과 |
| 드라이버 | `b12.ps1 start -AllowOrigin <origin>`: loopback origin 하나를 그 daemon에만 허용. 주지 않으면 `AO_ALLOWED_ORIGINS`를 지우고 시작 |
| 11차 Run 준비 | 10차 데이터를 `C:\Users\user\.ao-e2e.run10`으로 보관, `setup -MaxWorkers 2`, 격리 확인 5/5, daemon(pid 36456, 기본 origin), `create -Plan nine` = `run-2eaad30ee01c`(기준 `adc82b5`), 기준선 pytest 통과(1건, 1.6초), 계획 승인 대기 |
| origin 경계(지금) | `Origin: http://localhost:5199` → 403, `app://renderer` → 200 |
| 개발 서버 | `.claude/launch.json`의 `ao-renderer-web-daemon`으로 `http://localhost:5199/#/managed-runs`가 뜨고 daemon(`http://127.0.0.1:3911`)을 직접 부른다. 지금은 daemon이 거부해 "Loading managed runs…"에 머문다(요청 실패 확인). 확인 뒤 개발 서버는 껐다 |
| 하지 않은 것 | 실제 daemon의 응답으로 미리보기 구역이 그려지는 것(11차에서 본다), origin 허용(사용자 승인 필요), 계획 승인, `ao.exe` 재빌드(백엔드 변경 없음), 프런트 전체 시험(이 PC에서는 무관한 파일들이 실패한다, `b10_ui_design.md` 5절), Electron 앱 실행 |

### 6.52 B12 실측 11차 — 화면 승인, 제안 중 멈춤·거두기, 안전 지점 대기 (2026-12-01, 사용자 PC)

사용자 결정(2026-12-01): "허용하고 화면 열기"(origin 허용), "Claude가 누르기"(계획 승인), "미리 승인"(새 버전 승인), "적용 승인". Run `run-2eaad30ee01c`, 계획 `nine` → `nine-v2`(runbook 21절), worker Codex, 리뷰어 `claude -p`, `ao.exe` 11-28 17:38 빌드, 화면은 b45(개발 서버 `http://localhost:5199`, daemon에 그 origin만 허용). 기준 `adc82b5`. 시각은 KST.

| 항목 | 결과 |
|---|---|
| origin 경계(실측 중) | `http://localhost:5199` 200(preflight 204), `app://renderer` 200, `http://127.0.0.1:5199`·`http://localhost:5173`·`http://evil.example` 403 |
| 화면의 계획 승인 | "Approve plan" → 확인 대화상자 → `PlanApproved`(seq 5, 01:23:37). 명령 ID `be6a0390-…`(UUID = 화면에서 나간 명령, `b12.ps1`은 `b12-…`). T01·T02 시작, T04는 worker 자리 대기로 화면에 표시 |
| 제안 1: 미리보기 | `propose-migration -Plan nine-v2`(seq 10, 01:23:58, T01·T02의 turn이 열린 때). 화면에 "A new plan version waits for your approval" 구역과 "Approve plan version" 버튼. 목록이 엔진 값과 같다: 유지 T02·T03, 다시 T01, 빠짐 T04, 추가 T05, 끝나는 attempt `T01/att-7535e8bac0d5`, 멈춤 T01·T03·T04. "Approve plan" 버튼은 없다 |
| 제안 1: 멈춤(F19) | T01은 열린 turn을 끝내고 보고(seq 11, 01:24:37)한 뒤 거둘 때까지 48초 동안 동결·검증으로 가지 않았다(대기 사유 `plan_migration_proposed`). T04는 worker 자리가 비어도 시작하지 않았다. T02(유지)는 동결·검증·리뷰·채택·통합·통합 검증까지 갔다(seq 13~18). 제안부터 거두기까지 새 `DispatchReserved` 0건, 미리보기 digest `sha256:51d3943f…` 그대로 |
| 거두기(F20) | `withdraw-migration`(seq 19, 01:25:25, 효력 계획 재제안). 화면에서 구역과 버튼이 사라짐. 같은 초에 T04 예약(seq 20), 2초 뒤 T01 동결 → 검증 → 리뷰 approve → 통합(seq 21~26) → T03 예약(seq 27) |
| 제안 2 + 화면의 새 버전 승인 | T03의 turn이 열린 것을 보고 제안(seq 30, 01:26:28, T03·T04의 turn이 열린 때). 미리보기: 유지 T02, 다시 T01, 빠짐 T04, 추가 T05, stale T03, 끝나는 attempt T03·T04, 통합에서 빠지는 결과 T01. "Approve plan version" → 확인 대화상자("Approve this plan version?") → `MigrationApproved`(seq 31, 01:26:46, 명령 ID `45e8c59e-…` = UUID) |
| 안전 지점 대기 | 승인 직후 화면: "A new plan version is approved", "Waiting for the turn to finish: T03, T04"(멈춤 목록은 없음). Run 대기 사유 "plan migration: waiting for the open turns of T03, T04" → T03 보고(01:27:13) 뒤 "…of T04" → T04 보고(01:27:22) → 같은 초에 `ManifestRebuilt`(v3: T02만, T01 빠짐)·`PlanMigrated`(seq 34·35). 승인부터 이행까지 36초 |
| 이행 뒤 | T01 attempt 2(기준 = T02만 든 tip `c7e0495`)와 T05 시작, T01 통합 뒤 T03 attempt 2. T02의 attempt는 이행 전과 같다(`att-95745fcc5509`). T03·T04의 끝난 attempt는 보고했지만 동결되지 않았다. T01의 재리뷰는 delta 방식 |
| 최종 패키지 | seq 65(01:30:26): `sha256:f3a6b438…`, tip `81795b8`, 항목 T02·T01·T05·T03, 계획 digest = v2, 최종 검증 18건 통과, 위험 요약은 "executed tests 1 -> 18"과 리뷰 독립성뿐. 계획 승인부터 6분 49초 |
| 화면의 적용 승인 | 화면에 최종 패키지의 변경 8개 파일(+88줄), 검증·리뷰 근거, 위험 요약 → "Approve apply" → 확인 대화상자("The final package is applied to refs/heads/main. This screen cannot undo it.") → `ApplyApproved`(seq 66, 01:35:30, 명령 ID `fa77deb1-…` = UUID) → `ApplyCompleted{A1, verified}`(seq 67): `main` `adc82b5` → `81795b8`, `refs/ao/runs/run-2eaad30ee01c/applied` = `81795b8`, 작업 트리 깨끗, 적용 뒤 `main`에서 pytest 18건 통과 |
| 화면의 정리 | "Clean up work trees" → 확인 대화상자 → `WorkspacesCleaned`(seq 68, 01:36:27, 명령 ID `ed590d63-…` = UUID): 5개 제거, 2개 남김(이행으로 끝난 T03 attempt 1과 T04: "changes that no snapshot of the run holds"). 화면에는 "Removed 5, kept 2." 대화상자는 명령이 끝날 때까지 약 30초 버튼이 꺼진 채 열려 있었다 |
| 수치 | 보류 0, worker 시작 7, 완료 보고 7, 리뷰 5(모두 approve, 다른 provider), host 대기 0, 사용 가능 메모리 최소 36,642 MB. 화면에서 나간 명령 4건(계획 승인, 새 버전 승인, 적용 승인, 정리), `b12.ps1`에서 나간 명령 3건(제안 2, 거두기 1) |
| 되돌리기 | 개발 서버 종료 → `stop`(pid 33888) → `start`(pid 39344, 기본 origin) → `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200, 포트 5199 listener 0 |
| 찾은 것 F23 | 이행 뒤에도 상세의 "Plan" 구역이 이전 계획을 보인다(T04가 남고 T05가 없고 T01 문구가 v1). 페이지를 다시 읽으면 v2가 나온다. 원인: `useManagedRunPlan`이 한 번만 읽고 조회 키에 계획 digest가 없다. 적용 승인 전에는 페이지를 다시 읽어 v2를 보이게 한 뒤 진행했다. 고치지 않았다 |
| 그 밖에 본 것 | (1) 미리보기 구역은 태스크 ID만 보이고 새 버전의 정의(문구·범위)는 화면에 없다. (2) Browser 창이 가려진 동안 화면이 5초 주기로 다시 읽지 않았다: 적용 승인 대기로 바뀐 것이 약 30초 늦게 보였다(가려진 문서에서 주기 조회가 멈추는 라이브러리 기본 동작으로 보이며 따로 확인하지 않았다). (3) 정리 결과는 개수만 보이고 어느 작업 트리가 왜 남았는지는 화면에 없다. (4) 제안 2는 turn이 열린 것을 본 뒤 원장에 기록되기까지 19초 걸렸다(드라이버 쪽 지연인지 daemon 쪽인지 가르지 않았다) |
| 9차와 다른 점 | 9차는 T04가 통합된 뒤 제안해 "매니페스트에서 빠짐"이 T04였다. 이번에는 T04가 통합 전이라 attempt가 끝났고, 매니페스트에서 빠진 것은 T01의 v1 결과다 |
| 보지 못한 것 | Electron 앱에서의 실행, 화면에서의 제안·거두기(화면에 없다), 승인할 수 없는 새 버전의 안내와 승인 거부(일어나지 않음), 실패한 검증·지적이 있는 Run의 화면 표시, 사람이 직접 누르는 승인(이번에는 사용자 결정을 받아 Claude가 Browser 창에서 눌렀다) |
| 기록 | `b12\logs\facts-run11-ui.txt`(68건), `timeline.run11-ui.csv`, `host.run11-ui.csv`, `run-id.run11-ui.txt`, `lint.run11-ui.json`. 실측 데이터는 `C:\Users\user\.ao-e2e`(다음 실측 전 `.ao-e2e.run11`로 보관) |

### 6.53 F23 고침: 계획이 바뀌면 화면의 Plan 구역이 다시 읽는다 (b46, 2026-12-01, 사용자 PC)

결정은 CL-113. 프런트 파일 3개만 바꿨다. 실제 daemon에서는 보지 않았다.

| 항목 | 결과 |
|---|---|
| 원인 | 계획 조회(`useManagedRunPlan`)의 키가 Run ID까지만이고 주기 조회가 없었다. 화면에서 명령을 보낸 직후에만 다시 읽혔다. 이행은 승인 뒤 안전 지점에서 일어나므로(11차는 36초 뒤) 그 뒤의 계획은 읽히지 않았다 |
| 변경 | 조회 키에 Run 상세의 `plan_digest`를 넣었다(`useManagedRunPlan(runId, planDigest)`, `PlanSection`이 값을 넘김). Run 상세의 5초 조회가 새 digest를 보면 계획을 다시 읽는다. 새 digest의 계획을 읽는 동안 이전 계획은 보이지 않는다 |
| 같은 결함의 다른 경우 | 계획 승인 대기 중에 재계획 의견을 보내면 새 계획은 계획 에이전트가 끝난 뒤에 온다. 그때도 Plan 구역은 예전 계획을 보이고 "Approve plan"은 새 digest를 보냈다(코드로 확인, 실제 daemon에서 본 적은 없다). 같은 변경으로 고쳐진다 |
| 고치기 전 재현 | 새 시험 2건을 고치기 전 코드에서 돌려 둘 다 실패했다(Plan 구역에 이전 계획이 남음) |
| 화면 시험 | `ManagedRunsView.test.tsx` 38건 통과(추가 2건: 실행 중 Run의 digest가 바뀜 = 이행 뒤, 계획 승인 대기 중 digest가 바뀜 = 재계획 뒤). Run 상세만 다시 읽게 한 뒤 Plan 구역에 새 계획의 태스크와 문구가 나오고 이전 문구가 없음을 본다 |
| 타입 검사 | `npm run typecheck` 통과 |
| 프런트 전체 시험 | 9,586개 중 통과 9,400, 실패 173(30개 파일), 건너뜀 13. 두 번 돌려 같은 수. 실패한 파일: 패키징·스크립트 8(`forge.config`, `maker-dmg`, `scripts/*mac*` 등), main 프로세스 15, renderer 5(`ArtifactHistory`, `HarnessUpdateNotice`, `ChatTimelineItems`, `ChatWorkspace`, `BillingSection`), shared 2. 관리 실행 화면의 파일은 없다. 기준 commit에서 같은 실패가 나는지는 대조하지 않았다(AT36의 남은 일). 11-19(6.17)에는 9,555개 중 실패 189였다 |
| patch | `upstream/patches/b46_managedrun_plan_refresh.patch`(b45 위 증분, 3개 파일, +38 −7). `package_check.sh e16e6f002 dd121337a`: patch 36개 → 패치 작업 트리(`dd121337a`)와 같은 트리(`68324f58…`), `ao.exe` 빌드, vet, 서비스(62초)·HTTP 시험 통과 |
| 하지 않은 것 | 실제 daemon에서 이행 뒤 Plan 구역이 바뀌는 것(개발 서버 origin 허용과 이행 승인이 필요하다: 사용자에게 물어야 한다), `ao.exe` 재빌드(백엔드 변경 없음, `b12\bin\ao.exe`는 11-28 빌드 그대로), 창이 가려진 동안의 갱신 지연, 미리보기 구역의 새 정의 표시, 정리에서 남긴 작업 트리의 이유 표시, Electron 앱 실행 |

### 6.54 F23 고침의 실제 daemon 확인: 승인 전 재계획 (2026-12-01, 사용자 PC)

사용자가 6.53 보고의 물음에 "확인하기"로 답했다(개발 서버 origin 허용 포함, 이번 확인 동안만). 구독은 쓰지 않았다: 계획을 승인하지 않았고 worker 세션은 뜨지 않았다.

| 항목 | 결과 |
|---|---|
| 준비 | `stop`(pid 39344) → 11차 데이터를 `C:\Users\user\.ao-e2e.run11`로 보관 → `setup -MaxWorkers 2` → `isolation-check` 5/5 → `start -AllowOrigin http://localhost:5199`(pid 6896) → `register` → `create -Plan nine` = `run-dc52310a03e2`(기준 `adc82b5`, 계획 digest `sha256:9bc54c84…`, 계획 승인 대기) |
| 화면(바꾸기 전) | 개발 서버(`ao-renderer-web-daemon`, b46이 든 작업 트리의 소스)의 `http://localhost:5199/#/managed-runs`에서 Run 상세를 열었다. "Plan" 구역에 T01~T04(v1 문구), 버튼 "Approve plan"·"Cancel run" |
| 계획 바꾸기 | 화면이 아니라 드라이버로: `propose-migration -Plan nine-v2`(11:18:52 KST). 승인 전 Run에서는 이 명령이 새 `PlanProposed`가 된다(seq 4, 계획 라운드 2/3). Run의 계획 digest가 `sha256:26712ad1…`로 바뀌었다(11차 이행 뒤의 digest와 같다) |
| 화면(바꾼 뒤) | 페이지를 다시 읽지 않고 약 3초 뒤(11:18:55.27 KST, 구역의 글자를 0.25초마다 본 기록) "Plan" 구역이 v2로 바뀌었다: T04가 없고 T05(clamp)가 있고 T01 문구가 새것(mod와 floordiv). "Tasks" 구역도 T05. 같은 페이지 적재임을 적재 시각과 미리 심은 표식으로 확인했다 |
| 요청 기록 | Run 상세 조회(5초 주기)가 새 digest를 받은 바로 뒤에 `GET /managed-runs/{run}/plan` 1회(seq가 키인 `/diff`·`/evidence`도 함께). 그 앞의 주기 조회 4회 동안에는 `/plan` 요청이 없었다. 콘솔 오류 없음 |
| 누르지 않은 것 | "Approve plan"은 누르지 않았다. Run은 계획 승인 대기 그대로(계획 `nine-v2`), 작업 트리 0개 |
| 되돌리기 | 개발 서버 종료 → `stop`(pid 6896) → `start`(pid 13592, 기본 origin) → `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200. 포트 5199에 듣는 프로세스 없음 |
| 보지 못한 것 | **이행 뒤**(승인된 Run에서 새 버전이 안전 지점에 효력을 얻은 뒤)의 갱신. 계획 승인과 새 버전 승인이 필요해 구독을 쓴다. 화면 쪽 경로는 같다(Run 상세의 `plan_digest`가 바뀌면 조회 키가 바뀐다). 화면 시험에는 두 경우가 다 있다(6.53). 창이 가려진 동안의 갱신: 이번에는 Browser 창을 보이게 하고 봤다 |

### 6.55 화면: 새 버전의 태스크 정의와 정리에서 남긴 작업 트리 (b47, 2026-12-01, 사용자 PC)

결정은 CL-114. 11차 실측(6.52)에서 본 두 가지를 메운다: 미리보기 구역이 태스크 ID만 보였고, 정리 결과가 개수만 보였다. 실제 daemon에서는 보지 않았다.

| 항목 | 결과 |
|---|---|
| 새 버전 읽기(백엔드) | `GET /managed-runs/{runId}/plan?digest=<digest>`: 그 Run이 그 digest로 제안받은 계획 문서를 돌려준다(서비스 `PlanVersion`). digest가 없으면 지금처럼 효력 계획. 그 Run에 없는 digest는 404 `MANAGED_RUN_PLAN_NOT_FOUND`, 볼 수 없는 Run은 지금처럼 404 `MANAGED_RUN_NOT_FOUND`(범위 검사는 `Plan`과 같다). 엔진은 바꾸지 않았다(원장의 `PlanProposed`에서 읽는다) |
| 새 버전의 정의(화면) | 미리보기 구역 아래에 "Tasks as the new version defines them": 미리보기의 "다시 시작(changed)"과 "추가(new)" 태스크만, 새 버전의 문구·변경 범위·선행·완료 조건으로 보인다(각각 changed / new 표시). 그대로 두는 태스크와 stale 태스크는 되풀이하지 않는다(정의가 같다). 문서는 승인이 이름 대는 digest(`migration.plan_digest`)로 읽고, 다른 digest의 문서가 돌아오면 보이지 않고 오류를 낸다. "Plan" 구역은 계속 효력 계획이다 |
| 정리 결과(화면) | "Removed n, kept m." 아래에 남긴 작업 트리마다 태스크·attempt·엔진이 준 이유·경로. 지운 것은 나열하지 않는다. 명령 응답에 이미 있던 값이라 백엔드 변경은 없다 |
| 화면 시험 | `ManagedRunsView.test.tsx` 40건 통과(추가 2건: 새 버전의 정의가 digest로 읽혀 changed·new만 보이고 Plan 구역은 효력 계획 그대로, 다른 digest로 돌아온 문서는 보이지 않음. 정리 시험에 남긴 작업 트리의 이유·경로 확인을 더함). 번역 시험 22건 통과(8개 언어에 키 4개) |
| 타입 검사 | `npm run typecheck` 통과 |
| 백엔드 시험 | 서비스 `TestServicePlanMigration`에 더함: 제안 중 새 버전을 digest로 읽으면 새 문구, 효력 계획의 digest로 읽으면 `Plan`과 같은 문서, 없는 digest는 `MANAGED_RUN_PLAN_NOT_FOUND`, 없는 Run은 `MANAGED_RUN_NOT_FOUND`. HTTP 시험에 `?digest=` 200과 404. API 명세 시험(`apispec`, `specgen`) 통과. `openapi.yaml`과 `schema.ts`는 다시 만들었고 차이는 이 query 하나다 |
| patch | `upstream/patches/b47_managedrun_version_definitions.patch`(b46 위 증분, 20개 파일, +312 −42). `package_check.sh e16e6f002 1ec13734e`: patch 37개 적용, 트리 `50748d8c…`가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스 시험 52.4초·`httpd` 시험 6.8초 통과, PACKAGE CHECK OK |
| `ao.exe` | `b12\bin\ao.exe`를 다시 빌드했다(12-01 12:41, b47까지). 시험 daemon을 그 빌드로 다시 띄웠다(pid 35296, 기본 origin, `http://localhost:5199` 403). 새 query는 실제 daemon에서 확인했다(구독 사용 없음. 계획 승인 대기 Run `run-dc52310a03e2`의 원장에 두 버전이 있다): digest 없이 → 효력 계획 v2(T01·T02·T03·T05), `?digest=`v1 → T01~T04, `?digest=`v2 → 효력 계획과 같은 문서, 없는 digest → 404 `MANAGED_RUN_PLAN_NOT_FOUND` |
| 알게 된 것 | AO 체크아웃의 번역 파일 8개는 CRLF이고 patch 작업 트리는 LF다. 그대로 복사하면 파일 전체가 바뀐 것으로 나온다: 작업 트리의 줄바꿈에 맞춰 복사한다(HANDOFF 5절). `httpd/controllers`의 알려진 무관 실패 3건(심볼릭 링크 권한, clone URL, `TestBridgeStatusConcurrentSecurePairing`)은 그대로다 |
| 하지 않은 것 | 실제 daemon에서 보기(새 버전 제안이 있는 승인된 Run과 남긴 작업 트리가 있는 끝난 Run이 필요하다: 구독을 쓴다. 다음 화면 실측에서 F23의 이행 뒤 경우와 함께 본다). 정리 결과는 화면 상태에만 있어 페이지를 다시 읽으면 사라진다(원장의 `WorkspacesCleaned`를 도출 상태에 싣지 않았다). 정리 전에 무엇이 남을지 미리 보기(dry run), 새 버전의 제안·거두기 화면, 창이 가려진 동안의 갱신 지연, Electron 앱 실행 |

### 6.56 12차 실측: 11차 뒤에 고친 화면 세 가지의 실제 확인 (2026-12-01, 사용자 PC)

절차는 runbook 22절. Run `run-5d960acc4bb8`, 계획 `nine` → `nine-v2`, 기준 `adc82b5`. 사용자 결정: origin 허용("허용하고 화면 열기"), 계획 승인("Claude가 누르기"), 새 버전 승인("새 버전 승인"), 적용 승인("적용 승인"). 승인 셋과 정리는 화면의 버튼으로 나갔다. 시각은 KST, 원장의 fact 시각과 페이지에 심은 관찰 기록(0.25초 간격)에서 읽었다.

| 항목 | 결과 |
|---|---|
| origin 경계 | `start -AllowOrigin http://localhost:5199`(pid 40532): 그 origin과 `app://renderer` 200, `http://127.0.0.1:5199`·`http://localhost:5173`·`http://evil.example` 403. 끝난 뒤 기본으로 되돌림(pid 39352): `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200, 포트 5199에 듣는 프로세스 없음 |
| 계획 승인 | 화면 "Approve plan" → 대화상자("Approve this plan? Worker sessions start and use your agent subscriptions.") → `PlanApproved` seq 5, 14:15:52.7, 명령 ID `f5115719-…`(UUID) |
| 제안 | T01·T02 통합 뒤 T03의 첫 turn이 열린 것을 보고 드라이버로 `propose-migration -Plan nine-v2`: `PlanProposed` seq 28, 14:17:43.5(`b12-propose-3babdbc0`). 미리보기: 유지 T02, 다시 T01, 빠짐 T04, 추가 T05, stale T03, 끝나는 attempt T03·T04, 통합에서 빠지는 결과 T01, 멈춤 T01·T03·T04 |
| **(1) 새 버전의 정의(b47)** | **통과.** 14:17:48.2(제안 4.7초 뒤)에 미리보기 구역 아래 "Tasks as the new version defines them": `T01 changed`(mod와 floordiv, b가 0이면 둘 다 ValueError, 범위 `calc/mod.py`·`tests/test_mod.py`, 완료 조건)와 `T05 new`(clamp, 범위 `calc/clamp.py`·`tests/test_clamp.py`, 완료 조건) 두 항목. T02·T03·T04의 정의는 그 구역에 없다. 요청 기록에 `GET …/plan?digest=` 1회. "Plan" 구역은 v1 그대로, 버튼은 "Approve plan version"·"Cancel run" |
| 제안 중 멈춤 | T03·T04가 열린 turn을 끝낸 뒤 대기 사유 `plan_migration_proposed`로 멈췄다(14:18:19, 14:18:41). 11차에서 본 것과 같다 |
| 새 버전 승인 | 화면 "Approve plan version" → 대화상자("Approve this plan version?") → `MigrationApproved` seq 31, 14:20:41.98, 명령 ID `65453aa2-…`(UUID). 승인 때 열린 turn이 없어 곧바로 이행: `ManifestRebuilt` seq 32, `PlanMigrated` seq 33, 14:20:42.53 |
| **(2) 이행 뒤의 Plan 구역(b46)** | **통과.** 승인 명령 직후의 다시 읽기(Run 상세, `/plan`, `/plan?digest=`)는 이행 전 상태를 받았다: 14:20:42.2에 구역이 "A new plan version is approved", "Plan" 구역은 v1. 이 뒤로 화면에서 보낸 명령은 없다. 다음 주기 조회가 새 digest를 받은 바로 뒤 `/plan` 1회가 더 나가 14:20:47.2(이행 4.7초 뒤)에 "Plan" 구역이 v2가 됐다(T04 없음, T05 있음, T01 새 문구), 미리보기 구역은 사라짐. 페이지 적재 시각(14:14:36)과 심은 표식이 끝까지 같다: 다시 읽지 않았다. 고치기 전 코드는 첫 `/plan` 응답(v1)에서 멈춘다(F23) |
| 이행 뒤 실행 | T01 attempt 2, T05 attempt 1, T03 attempt 2(T01 통합 뒤). T02의 attempt는 이행 전과 같다. 보류 0 |
| 최종 패키지 | `FinalPackageBuilt` seq 63, 14:23:39.8(계획 승인 7분 47초 뒤): `sha256:5b0a41a2…`, tip `11fef1d`. 화면의 변경 내용 8개 파일(모두 새 파일), 검증 13건 통과(최종 검증 시험 18건), 리뷰 5건 approve(지적 없음, 모두 다른 provider), 위험 요약 "executed tests 1 -> 18"이 daemon 응답과 같다 |
| 적용 승인 | 화면 "Approve apply" → 대화상자("Apply this run? The final package is applied to refs/heads/main. This screen cannot undo it.") → `ApplyApproved` seq 64, 14:40:02.8, 명령 ID `dbcc98b9-…`(UUID) → `ApplyCompleted{A1, verified}` 14:40:04.0: `main` `adc82b5` → `11fef1d`(T02·T01·T05·T03 4개 commit). 적용 뒤 `main`에서 pytest 18건 통과 |
| **(3) 남긴 작업 트리(b47)** | **통과.** 화면 "Clean up work trees" → 대화상자 → `WorkspacesCleaned` seq 66, 14:41:21.7, 명령 ID `d96c49d2-…`(UUID). 화면: "Removed 5, kept 2." 아래 목록 "Work trees that were kept"에 `T03 att-38f3c37bd66b — changes that no snapshot of the run holds`와 `T04 att-e2201f84e6db — changes that no snapshot of the run holds`, 각각 경로(`…\worktrees\b12-sample\b12-sample-3`, `-4`). 미리 본 `cleanup -DryRun`(지울 것 5, 남길 것 2, 같은 이유)과 같다. 남은 둘은 이행으로 끝난 attempt다 |
| 사용량 | worker attempt 7회(T01 2, T02 1, T03 2, T04 1, T05 1), 리뷰 5회, fact 66건. 기록 `logs\*.run12-ui.*`, `logs\facts-run12-ui.txt`(`host.run12-ui.csv`에는 11차 표본도 들어 있다) |
| 찾은 것 | (a) 가려진 창의 갱신 지연을 다시 봤다: 최종 패키지가 14:23:39.8에 나왔는데 14:23:45에 읽은 화면은 "Running"과 3분쯤 전의 태스크 상태였고, 페이지를 읽은 2초 뒤 "Awaiting apply approval"이 됐다. 이 세션은 창이 열려 있지 않아 Browser 창을 앞으로 꺼낼 수 없었다(문서는 `visible`로 보고한다). 페이지를 막 건드린 뒤의 구간(1·2번)은 5초 주기가 지켜졌다. 원인은 확인하지 않았다. (b) 적용 대화상자가 닫힌 뒤 "Clean up work trees"의 첫 클릭에 대화상자가 열리지 않았고(닫힌 대화상자가 `closed` 상태로 DOM에 남아 있었다), 두 번째 클릭에 열렸다. 같은 가려진 창의 영향인지 화면의 결함인지 가르지 못했다. (c) 정리 명령은 22초 걸렸고 그동안 대화상자의 버튼이 비활성으로 남는다(진행 표시는 없다) |
| 보지 못한 것 | 승인 뒤 열린 turn을 기다리다 일어나는 이행의 갱신(11차의 36초 경우): 이번에는 승인 때 열린 turn이 없었다. 화면 쪽 경로는 같다(이행 시점과 무관하게 다음 주기 조회가 새 digest를 받는다). 보이는 창에서의 같은 확인, Electron 앱 |
### 6.57 화면 나머지: 새 버전 거두기, 정리 기록, 갱신 지연과 첫 클릭의 원인 (b48, 2026-12-01, 사용자 PC)

결정은 CL-115. 12차 실측(6.56)에서 남은 것 가운데 사용자 승인 없이 할 수 있는 것을 했다. 화면을 실제 daemon에 붙여 보지는 않았다(origin 허용이 필요하다).

| 항목 | 결과 |
|---|---|
| 거두기 명령(백엔드) | 새 명령 `withdraw_plan`(payload `plan_digest`: 거둘 새 버전). 서비스가 원장의 효력 계획을 그대로 다시 제안한다(엔진은 효력 계획의 재제안을 거두기로 기록한다, CL-103). 엔진은 바꾸지 않았다. 제안이 없거나 이미 승인됐거나 다른 digest면 409 `MANAGED_RUN_PRECONDITION`, digest가 없으면 400 `MANAGED_RUN_INVALID`, 같은 명령 ID를 다시 보내면 처음 기록한 fact, 다른 것을 기록한 명령 ID면 409 `MANAGED_RUN_COMMAND_CONFLICT` |
| 거두기(화면) | 새 버전 구역(제안 상태일 때만)에 "Withdraw plan version" → 확인 대화상자 → 명령. 보내는 것은 화면에 보인 버전의 digest 하나다(계획 문서는 보내지 않는다). 승인된 버전에는 버튼이 없다. Run 동작 줄에는 넣지 않았다(엔진의 허용 동작에 거두기가 없다) |
| 정리 기록(백엔드) | Run 상세 응답에 `cleanup`(마지막 `WorkspacesCleaned`의 seq, 시각, 작업 트리별 처리). 적용·취소된 Run만 원장을 읽는다. 정리한 적이 없으면 필드가 없다. dry run은 기록이 아니다 |
| 정리 기록(화면) | 정리 결과를 Run 상세에서 읽는다: 페이지를 다시 읽어도 "Removed n, kept m."과 남긴 작업 트리가 보인다. 기록 시각과 "그 뒤 작업 트리가 바뀌었을 수 있다"는 문구를 함께 보인다. 명령이 방금 돌려준 결과는 Run 상세가 그 기록을 가져올 때까지 먼저 보인다(seq로 가린다) |
| 진행 표시 | 명령이 도는 동안 확인 대화상자에 "Working…"(12차의 (c): 정리 22초 동안 표시가 없었다) |
| 다시 보일 때 읽기 | Run 목록·상세·host·계획 요청 조회는 창이 다시 보이는 순간 한 번 읽는다(`refetchOnWindowFocus: "always"`). 가려진 동안은 지금처럼 읽지 않는다 |
| 원인 (a) 갱신 지연 | 확인. 조회 라이브러리(TanStack Query 5.101.0)는 문서가 `hidden`이면 주기 조회를 하지 않고(`queryObserver.js`: `refetchIntervalInBackground \|\| focusManager.isFocused()`), AO의 조회 기본값은 다시 보일 때 읽지 않는다(`query-client.ts`: `refetchOnWindowFocus: false`). 그래서 가려진 동안 멈추고, 다시 보인 뒤에도 다음 주기(최대 5초)에야 읽었다. 측정(개발 서버 화면에 관찰 기록을 심음. daemon은 기본 origin이라 조회는 403으로 거절되지만 요청은 나간다): Browser 창의 문서는 마지막으로 건드린 30.8초 뒤 `hidden`이 됐고, 그 뒤 121.9초 동안 관리 실행 조회가 0건이었다. 다시 건드려 `visible`이 된 순간(2 ms 안)에 조회가 나갔다(이번 변경이 든 코드). `hidden`인 동안 타이머는 돌았다(1초 주기가 1.5초 넘게 밀린 것 1회) |
| 원인 (b) 첫 클릭 | 확인. 보이지 않는 Browser 창은 프레임을 거의 그리지 않는다: 문서가 `visible`이라고 보고하는 동안에도 70 ms짜리 CSS 애니메이션이 2.5초 뒤에 끝나 있지 않았고, 200 ms짜리 9개가 최대 178초 동안 끝나지 않다가 화면 캡처 한 번에 모두 끝났다. 대화상자(Radix Dialog 1.1.16, Presence 1.1.6)는 닫을 때 나가는 애니메이션(70 ms)이 끝나야 DOM에서 빠진다. "Request a plan" 대화상자로 재현(화면 캡처 직후라 프레임이 가끔 나오던 때): 닫은 뒤 1.0~1.5초까지 `closed` 상태로 남았고 그동안 버튼 자리의 클릭 대상은 대화상자의 덮개(`dialog-overlay`)였다. 2.5초 뒤에는 버튼이었다. 보이는 창이면 70 ms다. 12차에서는 직전에 화면 캡처가 없어 더 오래 남았을 것이다(그때의 길이는 재지 않았다). 화면의 결함이 아니라 보이지 않는 창을 도구로 누를 때의 현상이라 코드는 바꾸지 않았다 |
| 화면 시험 | `ManagedRunsView.test.tsx` 43건 통과(추가 3건: 거두기가 확인 뒤 화면의 digest만 보냄, 명령 없이 Run의 정리 기록을 보임, 창이 다시 보일 때 목록을 읽음. 정리 시험에 진행 표시와 "새 결과가 옛 기록을 대신함"을, 승인된 버전 시험에 "거두기 버튼 없음"을 더함). 다시 보일 때 읽기 시험은 변경을 뺀 코드에서 실패하는 것을 확인했다. `hooks` 폴더와 함께 83개 파일 786건 통과, 번역 시험 22건 통과(8개 언어에 키 5개), `npm run typecheck` 통과 |
| 백엔드 시험 | 서비스 `TestServiceWithdrawPlanVersion`(새로): 제안 없음·digest 없음·다른 digest는 거부되고 제안은 그대로, 거두면 제안이 없어지고 효력 계획은 그대로, 기록된 fact는 `withdraw`가 붙은 `PlanProposed`, 같은 명령 ID는 같은 seq, 다시 거두면 거부, 다른 것을 기록한 명령 ID는 충돌. 정리 시험에 더함: 정리 전과 dry run 뒤에는 `cleanup` 없음, 정리 뒤에는 그 seq와 항목. HTTP 시험에 `cleanup`의 유무. 서비스 패키지 전체 65.4초 통과, `apispec`·`specgen` 통과. `openapi.yaml`과 `schema.ts`는 다시 만들었다(차이: 명령 종류 하나, 응답 필드 하나) |
| patch | `upstream/patches/b48_managedrun_withdraw_cleanup_record.patch`(b47 위 증분, 19개 파일, +457 −25). `package_check.sh e16e6f002 fd1a72d7e`: patch 38개 적용, 트리 `cafdeef9…`가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스 시험 54.9초·`httpd` 시험 6.9초 통과, PACKAGE CHECK OK |
| 실제 daemon | `b12\bin\ao.exe`를 다시 빌드했다(12-01 23:17, b48까지). 시험 daemon을 그 빌드로 다시 띄웠다(pid 36872, 기본 origin, `http://localhost:5199` 403). 12차 Run `run-5d960acc4bb8`의 상세에 `cleanup`: seq 66, 14:41:21 KST, 7건(지움 5, 남김 2: T03 `att-38f3c37bd66b`와 T04 `att-e2201f84e6db`, 이유와 경로가 6.56의 화면과 같다). 같은 Run에 `withdraw_plan` → 409 `MANAGED_RUN_PRECONDITION`("no plan version is proposed"), digest 없이 → 400 `MANAGED_RUN_INVALID`. 두 번 다 원장은 그대로다(lastSeq 66). 구독 사용 없음 |
| 하지 않은 것 | 화면을 실제 daemon에 붙여 보기(다시 읽은 뒤의 정리 기록은 origin 허용만 있으면 12차 데이터로 볼 수 있다. 거두기는 새 버전이 제안된 승인된 Run이 필요해 구독을 쓴다). 화면에서 새 버전 제안하기(화면에서 계획 문서를 만드는 길은 계획 에이전트뿐이고, 실행 중 Run의 이행안을 에이전트가 만드는 경로는 B09에 남아 있다). 거두기의 버전 확인을 엔진 잠금 안으로 넣기(CL-115의 2). 보이는 창과 Electron 앱에서의 확인 |

### 6.58 b48 화면의 실제 daemon 확인 (2026-12-02, 사용자 PC, 구독 사용 없음)

사용자가 "커밋 push -> 화면 확인 해"로 승인했다(origin 허용은 이번 확인에만). b48과 6.57의 기록은 먼저 커밋·push했다(`a7a4fdf`). 절차는 runbook 21절의 1단계와 8단계: `stop` → `start -AllowOrigin http://localhost:5199`(pid 31352: 그 origin 200, `http://127.0.0.1:5199`·`http://localhost:5173` 403) → 개발 서버(`ao-renderer-web-daemon`) → 12차 Run `run-5d960acc4bb8`(적용·정리 끝)의 상세. 데이터는 12차의 `.ao-e2e` 그대로다.

| 볼 것 | 결과 |
|---|---|
| 정리 기록이 명령 없이 보임 | 통과. 새로 연 페이지(이 페이지에서 보낸 명령 없음)의 Run 상세에 "Removed 5, kept 2."와 "Cleaned up 2026. 12. 1. 오후 2:41:21. …", 남긴 작업 트리 2개(T03 `att-38f3c37bd66b`, T04 `att-e2201f84e6db`)의 이유와 경로. 12차의 정리 직후 화면(6.56)과 같은 내용이다. 페이지를 다시 읽은 뒤에도 같았다 |
| 진행 표시 | 통과. "Clean up work trees" → 확인 대화상자 → 누른 뒤 대화상자에 "Working…"이 3.1초 보였다가 대화상자가 닫혔다(화면에 심은 관찰 기록: 나타남 66.1초, 사라짐 69.2초) |
| 새 결과가 옛 기록을 대신함 | 통과. 그 정리 뒤 구역이 "Removed 0, kept 2."와 새 시각(12-02 12:14:09 KST)으로 바뀌었고, 다시 읽은 뒤에도 그대로다. daemon의 Run 상세: `cleanup` seq 67(12차의 66 다음), 7건(이미 없음 5, 남김 2). 화면의 "Removed"는 이번에 지운 것만 센다: 이미 없던 5건은 세지 않는다 |
| 다시 보일 때 읽기 | 통과. 문서가 보이는 동안 목록 조회 간격은 최대 5.03초. 마지막으로 건드린 26.8초 뒤 `hidden`이 됐고 그 뒤 22초 동안 조회 0건. 화면 캡처로 `visible`이 된 1~2 ms 뒤 목록과 Run 상세 조회가 한 번씩 나갔다(응답 200). 스크립트 실행만으로는 `visible`이 되지 않았고, `visible`은 17 ms 뒤 다시 `hidden`이 됐다(창이 보이지 않는 채였다: Browser 창을 보이라고 했지만 Claude 창 자체가 화면에 없었을 것이다) |
| 거두기 버튼 | 끝난 Run에는 버튼이 없다(제안된 버전이 없다). 버튼이 보이고 명령이 나가는 것은 보지 않았다: 새 버전이 제안된 승인된 Run이 필요하고 계획 승인은 구독을 쓴다 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(pid 17588, 기본 origin): `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200. 5199 포트 닫힘 |

이 확인이 바꾼 것: 12차 데이터의 원장에 `WorkspacesCleaned` 한 건(seq 67)이 더해졌다. 대상 저장소와 구독 사용은 그대로다.

같은 날 사용자 질문("codex에 작업지시 줬던 것들은 codex 세션/대화창에서 없앨 수 있어?")으로 본 것(읽기만): worker의 Codex 세션은 이 PC의 Codex 폴더(`~/.codex`)에 쌓인다. daemon이 worker를 사용자의 Codex 계정 폴더 그대로 띄우기 때문이다. `sessions/2026/11/28`에 11개, `12/01`에 14개(모두 `originator`가 `agent-orchestrator`, 작업 폴더가 `.ao-e2e\data\worktrees\b12-sample\…`, 합쳐 6.5 MB)이고 Codex의 상태 DB(`state_5.sqlite`의 `threads`)에도 25행이 있다(보관 표시 없음). 같은 폴더의 나머지 32개는 사용자의 Codex Desktop 세션(다른 프로젝트)이다. Codex CLI(0.171.0-alpha.13.2)에 `codex archive <id>`(보관, `unarchive`로 되돌림)와 `codex delete <id>`(영구 삭제)가 있다. 사용자 결정 "보관하기"(12-02)로 25개를 `codex archive`로 보관했다: 하나를 먼저 해 보고(파일이 `archived_sessions`로 옮겨지고 `threads`의 `archived`가 1) 나머지 24개를 했다. 실패 0. 뒤의 상태: `threads` 57행 가운데 보관 25(모두 `agent-orchestrator`), 보관 안 됨 32(모두 `Codex Desktop`), `sessions`의 파일 32개, `archived_sessions` 25개. 지운 것은 없다(`codex unarchive <id>`로 되돌린다). Codex 창에서 목록이 줄었는지는 보지 않았다. 다음 실측부터 쌓이지 않게 하려면 시험 daemon의 worker에 따로 둔 Codex 계정 폴더를 쓰는 길이 있다(그 폴더에서 로그인은 사용자가 한다): 정하지 않았다.

### 6.59 F15: Run의 worker가 sandbox 밖에서 허용받은 것 (b49, 2026-12-02, 사용자 PC)

결정은 CL-116. B12 5차의 F15("최종 위험 요약은 sandbox 밖에서 돈 worker 명령을 보여 주지 않는다")의 남은 부분이다. b35(CL-92)는 Run 밖의 commit과 세션을 넣었고, 관리 세션 자신의 것은 "F14가 막으므로 기록하지 않는다"로 남겨 두었다. F14를 지키는 것은 Codex 드라이버뿐이라, 다른 harness의 worker가 받은 승인은 Run의 기록에 없었다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 엔진 | `UnmanagedObserved`의 새 종류 둘: `worker_boundary`(AO가 sandbox 안에 묶어 두지 못하는 harness로 돈 worker 세션), `worker_approval`(그런 세션의 승인 요청 하나와 그 답). host가 attempt와 함께 알리면 엔진은 자기 Run의 attempt만 받고 메모 앞에 태스크와 attempt를 붙인다. 경고일 뿐이다: 보류·결정 없음, 최종 패키지의 `unmanaged_activity`에 들어간다(새 사실 종류·패키지의 새 칸 없음) |
| AO 서비스 | 세션 목록에서: 관리 세션이고, Run이 열린 뒤에 만들어졌거나 움직였고, harness가 묶이지 않은 것(`ConfinedHarness`: 지금은 `codex`만 묶임)이면 harness 메모 하나와, 대화 기록의 승인 요청 가운데 끝난 것마다 메모 하나. 답은 고른 선택지의 이름과 종류를 그대로 적는다(예: `answered "Allow once", allow`). AO 밖에서 풀린 것은 "answered outside AO", 답 없이 끝난 것은 그 상태. 기다리는 요청은 적지 않는다. 요청 문구는 한 줄로 줄여 200자에서 자른다 |
| daemon 연결 | 세션의 생성 요청 ID(`managedrun:ws:<attempt>`, 회전 뒤 `…:r<n>`)에서 attempt를 읽고, 승인 요청은 세션의 대화를 저장소에서 읽는다. 묶인 세션(Codex)의 대화는 읽지 않는다 |
| 화면 | 메모를 두 구역으로 나눠 보인다: "Activity outside this run"(Run이 쓰지 않는 변경)과 "What this run's workers did outside the sandbox"(Run이 쓰는 작업에 대한 것, 안내 문구가 다르다). 화면이 모르는 종류는 앞 구역에 남는다. 번역 8개 언어에 키 2개 |
| 엔진 시험 | `TestE2EWorkerApprovalsAreListedOnTheRun`(새로): host가 다른 Run의 attempt 것과 이 Run의 attempt 것을 함께 알리면 이 Run의 둘만 태스크 이름과 함께 기록되고 최종 패키지에 들어간다, 보류 없음, 다시 알려도 한 번만 기록. 엔진 전체 통과: 비 E2E 128.7초, E2E A–M 283.0초, N–R 373.9초, S–Z 143.7초. 엔진 밖 패키지는 처음에 `validate`의 `TestRunTimeoutKillsProcess` 하나가 실패했다("grandchild pid missing": 그때 AO 빌드를 함께 돌리고 있었다. 바꾼 패키지가 아니다). 혼자 다시 돌려 통과(32.0초) |
| AO 시험 | 서비스: `TestUnmanagedSinceListsWhatUnconfinedWorkersWereAllowed`(묶이지 않은 worker만, Run 전의 세션·attempt 없는 세션·묶인 세션은 없음, 묶인 세션의 대화는 읽지 않음, 읽기 실패는 오류), `TestConfinedHarness`, `TestWorkerApprovals`(답의 여섯 경우와 200자 자르기), 기존 `TestUnmanagedSince` 유지. 세션 어댑터: `TestAttemptOfRequest`. daemon: `TestManagedRunSessionApprovalsReadsAnsweredRequestsFromTheStore`(실제 SQLite 저장소에 세션·대화·승인 요청을 넣고 답을 기록한 뒤 읽음: 저장소가 답을 요청의 선택지 목록에 합쳐 두는 것을 확인). 서비스 패키지 전체 93.2초, 세션 어댑터 46.7초 통과 |
| 화면 시험 | `ManagedRunsView.test.tsx` 44건 통과(추가 1건: 두 구역이 따로 나오고, worker 메모만 있는 Run에는 "Run 밖의 활동" 구역이 없고, 승인 버튼은 그대로 켜져 있다). 번역 시험 22건, `npm run typecheck` 통과 |
| patch | `upstream/patches/b49_managedrun_worker_boundary.patch`(b48 위 증분, 16개 파일, +486 −25). 엔진 모듈은 patch에 들어가지 않는다(원본 `managedrun`을 그대로 쓴다). `package_check.sh e16e6f002 77689d145`: patch 39개 적용, 트리 `85a75c77…`가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스 시험 88.5초·`httpd` 시험 7.3초 통과, PACKAGE CHECK OK |
| 실제 daemon | `b12\bin\ao.exe`를 다시 빌드해(12-02 12:47, b49까지) 시험 daemon을 다시 띄웠다(pid 42116, 기본 origin, `http://localhost:5199` 403). 12차 Run의 상세는 전과 같다(메모 없음: worker가 Codex였다) |
| 하지 않은 것 | Codex가 아닌 worker로의 실측(Claude worker는 ACP 런타임이 없다: 내려받기는 사용자 결정). 그래서 실제 승인 카드의 문구와 답이 메모에 어떻게 나오는지는 저장소 시험까지만 봤다. 화면의 새 구역을 실제 daemon에 붙여 보기(메모가 있는 Run이 없다). 다른 harness의 상승 차단 자체. 답을 기다리는 요청의 표시 |

### 6.60 AT08: 지침 재고정과 그 영향, 계획 에이전트에게 지침 (b50, 2026-12-07, 사용자 PC)

결정은 CL-117. AT08("지침 변경 중 실행: 영향 표시, 필요한 증거·승인 stale")의 남은 부분이다. b31(CL-86)은 바뀐 사실을 알리기만 했고, 그 Run에 바뀐 지침을 쓰는 길이 없었다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 엔진: 재고정 | 명령 `RepinGuidance`(`guidance_digest`, `impact_digest`). 지금의 문서를 다시 읽어 `GuidancePinned`에 `repin`(앞의 digest, 영향, 영향 digest)을 달아 기록한다. 이름 붙인 문서나 영향이 지금과 다르면 `stale_precondition`. 영향(`fact.RepinImpact`)은 일이 있는 태스크 전부를 다시 시작(`stale`), 채택 전 attempt 끝(`stop`), 통합 항목을 매니페스트에서 빼기(`manifest_remove`), 시작 안 한 태스크는 그대로(`carried`) |
| 엔진: 다시 하기 | 영향이 있으면 그 사실이 곧 같은 계획으로의 승인된 이행이다(`migration.guidance`에 새 digest). 기존 이행 절차를 그대로 탄다: 새 일 없음 → 열린 turn 대기 → 매니페스트에서 빼기(`ManifestRebuilt`의 이유 "guidance pinned again as …") → `PlanMigrated`(From = To, `guidance`). 새 attempt의 시작 지시와 보고 형식은 새 본문·새 digest다. 계획 승인 전에는 스냅숏만 바뀐다 |
| 엔진: 상태 | 재고정할 수 있으면 `guidance.drift.impact`·`impact_digest`와 `allowed_actions`의 `repin_guidance`, 할 수 없으면 `blocked_reasons`에 이유. 다시 고정한 스냅숏에는 `repinned_from`. 다시 하는 동안의 대기 이유는 "guidance re-pin: waiting for the open turns of …" |
| 엔진: 계획 에이전트 | brief에 "Project guidance" 절(본문과 digest). 새 요청은 지금의 문서, Run의 계획 수정(`DraftInput.RunID`)은 그 Run이 고정한 스냅숏. 읽을 수 없으면 초안 실패(에이전트를 돌리지 않는다). 지침이 없으면 절이 없다 |
| AO | 명령 종류 `repin_guidance`(서비스 dispatch, API 스키마, 원격에서는 거부: 승인 명령 목록에 넣음). 계획 수정 요청은 Run ID를 초안에 넘긴다 |
| 화면 | 지침 구역: 영향 목록 넷과 "Pin guidance again" 버튼(Run이 허용할 때만, Run 동작 버튼 줄이 아니라 바뀐 문서 옆), 확인 창, 다시 고정한 스냅숏의 앞 digest. 다시 하는 동안의 안내는 "The guidance was pinned again: the run starts its work over"(계획 새 버전 안내와 구분). 번역 8개 언어에 키 14개 |
| 엔진 시험(새로) | `TestE2EGuidanceRepinStartsTheWorkOver`: 적용 승인 대기에서 문서를 바꾸면 영향(두 태스크 다시, 항목 둘 빠짐)과 동작이 나오고, 다른 문서·다른 영향을 이름 붙인 명령은 거부, 재고정 뒤 옛 패키지의 적용 승인과 계획 새 버전 제안은 거부, 같은 명령 ID는 같은 사실, 두 태스크가 새 본문·새 digest로 다시 돌아 새 패키지가 되고 적용까지. `TestE2EGuidanceRepinWaitsForOpenTurn`: turn이 열려 있으면 끝나기를 기다리고 그 보고는 기록만 되고 고정·채택되지 않음, 시작 안 한 태스크는 새 본문만 한 번. `TestGuidanceRepinBeforeApprovalAndRefusals`: 승인 전에는 스냅숏만, 읽을 수 없는 문서·적용 승인 뒤·적용된 Run·지침 없는 Run은 거부. `TestDraftPlanBriefCarriesTheGuidance`: brief의 지침 절, Run의 계획 수정은 고정한 스냅숏, 새 요청은 지금 문서, 읽을 수 없으면 실패 |
| 엔진 전체 | 엔진 밖 패키지 전부 통과(`fact`, `planner`, `validate` 53.1초 포함). `engine`은 4묶음으로 나눠 전부 통과: E2E 아닌 것 89.1초, `TestE2E[A-M]` 191.5초, `[N-R]` 222.4초, `[S-Z]` 88.4초 |
| AO 시험 | 서비스 `TestRunPinsTheProjectGuidance`에 재고정을 이어 붙임(옛 digest를 이름 붙이면 `MANAGED_RUN_PRECONDITION`, 재고정 뒤 worker가 새 본문으로 다시 돌고 Run 이력에 남음), `TestRemoteOperateNeverApproves`에 `repin_guidance` 추가. 서비스 패키지 81.3초, `httpd` 7.2초, `apispec` 0.2초, `specgen` 6.2초 통과. `httpd/controllers`의 4건(`TestListDirsRejectsRelativeAndMissingPaths`, `TestBridgeStatusConcurrentSecurePairing`, `TestArtifactFileRouteServesOnlyRegularFilesInsideTheDirectory`, `TestProjectsAPI_Clone`)은 이 변경과 무관한 이 PC의 기존 실패 그대로 |
| 화면 시험 | `ManagedRunsView.test.tsx` 46건 통과(추가 2건: 영향 목록·확인 창·명령이 본 digest 둘만 보냄, 다시 하는 동안의 안내와 승인 전 재고정). 번역 시험 22건 통과, `npm run typecheck` 통과 |
| patch | `upstream/patches/b50_managedrun_guidance_repin.patch`(파일 19개, +307 −12, 누적 40개). `package_check.sh e16e6f002 9ea16d8b4`: 40개 적용, tree `06896a0e6273f7582f804b0e8f4ba5163d97a6be`가 worktree HEAD `9ea16d8b4`와 같음, `ao.exe` 빌드, 서비스 72.7초·`httpd` 6.7초 통과, PACKAGE CHECK OK |
| 실제 daemon | `b12\bin\ao.exe`를 b50까지로 다시 빌드(12-07 20:33)해 시험 daemon을 띄움(12-07 20:35, pid 25268, port 3911). 12차 Run `run-5d960acc4bb8`은 앞과 같이 읽힘(단계 applied, 지난 이행 seq 33, 허용 동작 `cleanup_run`만: 지침 없는 Run이라 재고정 동작도 막힌 이유도 없음). 기본 origin 그대로(`http://localhost:5199`는 403). 재고정 명령 자체는 실제 daemon에 보내지 않았다. 띄우다 찾은 것: 드라이버 `start`가 앞 daemon의 로그를 옮길 이름을 파일의 쓴 시각으로 지었는데, 12-02에 끝난 로그의 쓴 시각이 11-16으로 남아 있어 이미 있는 이름과 겹쳐 멈췄다. 겹치면 지금 시각으로 이름을 짓게 고침(`b12/b12.ps1`) |
| 하지 않은 것 | 실제 worker·실제 daemon에서의 재고정(다시 하기는 구독 사용), 화면의 새 버튼을 실제 daemon에 붙여 보기(origin 허용 필요), 최종 패키지에 지침 digest, 태스크별 의존 그래프, 리뷰어에게 지침 전달 |

수용 시험: AT08 부분 → 통과(영향 표시, 다시 하기로 증거·승인을 새로 만든다). 통과 73, 부분 17 → (73 + 8.5) ÷ 96 = 85%.

### 6.61 B16: 세션 없는 결정의 알림 (b51, 2026-12-07 ~ 12-08, 사용자 PC)

결정은 CL-118. B16의 남은 것 가운데 "계획 승인 대기 알림"이다. AO의 알림은 세션에 붙어서(CL-60) 계획 승인을 기다리는 Run은 목록에만 보였고, 계획 새 버전의 제안은 결정 목록에도 없었다. 엔진은 바꾸지 않았다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| AO: 결정 | `PendingDecisions`에 `plan_version_approval`(범위 `run`): 승인된 Run에 계획 새 버전이 제안돼 있으면 Run의 단계 옆에 따로 나온다. 끝난 Run·적용 중·효과 판정 대기에는 내지 않는다 |
| AO: 목록 | Run 목록의 각 Run에 `decisions`(열린 결정의 종류, 각 한 번). 응답 형식·API 명세·프런트 타입은 생성기로 다시 만듦(`cmd/genspec`, `npm run api:ts`: 앞의 것과 다른 곳은 이 칸뿐) |
| 화면: 사이드바 | "Managed runs" 줄 옆에 소유자를 기다리는 Run의 수. 목록을 읽기만 한다(daemon을 따로 부르지 않는다) |
| 화면: OS 알림 | shell에 붙는 `ManagedRunNoticeRuntime`: 목록을 15초마다 읽고(가려진 창에서도) `plan_approval`·`plan_version_approval`이 새로 열리면 AO의 알림 통로로 OS 알림 하나(`needs_input` 종류). 처음 읽은 것은 알리지 않는다. 누르면 그 프로젝트의 관리 실행 화면 |
| AO 시험 | `TestServiceWithdrawPlanVersion`에 이어 붙임: 승인 전 목록의 종류는 `plan_approval` 하나, 새 버전을 제안하면 `plan_version_approval`이 더해지고(범위 `run`, 승인 동작, 이유에 새 버전의 digest) 거두면 사라진다. controller 목록 시험에 `decisions`. 서비스 패키지 72.3초, `httpd` 6.7초, `apispec` 0.1초, `specgen` 5.3초, `httpd/controllers`의 관리 실행 시험 통과, `go vet` 통과 |
| 화면 시험 | 새 시험 8건: `managed-run-notices.test.ts` 4(기다리는 Run 수, 세션 없는 결정만 알림, `decisions`가 없으면 단계로 읽기, 처음 읽은 것은 알리지 않고 새로 열린 것만), `ManagedRunNoticeRuntime.test.tsx` 2(이미 기다리던 것은 다시 알리지 않고 새 결정마다 한 번·같은 목록에는 다시 안 냄·새 버전 제안은 따로, 누르면 그 프로젝트의 관리 실행 화면이고 다른 알림의 클릭은 건드리지 않음), `Sidebar.test.tsx` 2(수 표시와 daemon을 부르지 않음, 기다리는 Run이 없으면 수 없음). shell을 그리는 시험 2개 파일 78건 통과(`shell-new-session-shortcut.test.tsx`는 알림 runtime처럼 이 runtime도 대역으로 둠). `Sidebar`·`ManagedRunsView`·번역 포함 6개 파일 231건, `npm run typecheck` 통과. 프런트 전체: 9,602개 중 통과 9,416, 실패 173(30개 파일), 건너뜀 13 — 실패 수와 파일 수가 6.53의 기준(173, 30개 파일)과 같다(출력의 끝만 남겨 파일 이름은 대조하지 못함. 바꾼 파일의 시험은 위에서 따로 통과) |
| patch | `upstream/patches/b51_managedrun_decision_notices.patch`(파일 23개, +458 −10, 누적 41개). `package_check.sh e16e6f002 d0233045e`: 41개 적용, tree `915129508d76ee2973b09f7f8dc95e432c8caf84`가 worktree HEAD `d0233045e`와 같음, `ao.exe` 빌드, 서비스 72.4초·`httpd` 6.7초 통과, PACKAGE CHECK OK |
| 실제 daemon | `b12ino.exe`를 b51까지로 다시 빌드(12-08 00:08)해 시험 daemon을 다시 띄움(pid 24696, port 3911, 기본 origin: `http://localhost:5199`는 403). 목록 응답에 `decisions`가 실린다: 12차 Run `run-5d960acc4bb8`은 `"pendingDecisions":0,"decisions":[]`(적용됨, 결정 없음), 상세도 앞과 같음. 지금 데이터에는 결정을 기다리는 Run이 없어 `plan_approval`이 실린 응답은 실제 daemon에서 보지 않았다(12차 데이터를 보관하기 전이라 새 Run을 만들지 않았다) |
| 하지 않은 것 | AO 알림 창의 이력·모바일 알림(세션 없는 종류를 AO의 표에 넣지 않음, CL-118), 계획 요청의 질문 알림, 관리 실행 SSE, 실제 Electron 앱에서 OS 알림이 뜨는 것(개발 서버의 웹 화면에서는 알림 통로가 비어 있다), 사이드바의 수를 실제 daemon에 붙여 보기(origin 허용 필요) |

진척: B16 92 → 94. 수용 시험의 상태는 바뀌지 않았다.

### 6.62 B09: 끝난 Run의 attempt 브랜치와 검증용 작업 트리 정리 (b52, 2026-12-08, 사용자 PC)

결정은 CL-119. CL-78의 정리(`cleanup_run`)가 범위 밖에 두었던 attempt 브랜치(`ao/mr/<attempt>`)와 검증용 작업 트리(`validation/pool/<run>`)를 같은 명령이 함께 정리한다. 구독 사용 없음(끝난 Run의 정리뿐이다).

| 항목 | 결과 |
|---|---|
| 엔진: 브랜치 | 작업 트리가 없는 attempt의 브랜치를 본다. 끝이 기준 커밋이거나, 끝의 tree가 마지막 스냅숏의 tree이거나, 기준 위의 커밋이 모두 Run의 ref에서 닿으면 지운다(`update-ref -d <ref> <본 값>`). 그 밖은 남기고 이유를 보이며, `preserve`면 `refs/ao/runs/<run>/branches/<attempt>`로 옮긴 뒤 지운다. 다른 작업 트리에 체크아웃된 브랜치는 남긴다 |
| 엔진: 검증용 작업 트리 | `validation/pool/<run>`을 지운다(`validate.Runner.RemovePool`). 검증 로그는 남긴다. 지우지 못하면 남기고 이유 |
| 기록 | `WorkspacesCleaned` 항목의 `branch`·`branch_action`·`branch_reason`·`branch_ref`·`branch_commit`, 그리고 `validation`. AO의 명령 응답 `cleanup`과 Run의 `cleanup`(마지막 정리 기록)에 그대로 실린다 |
| 엔진 시험 | `TestCleanupRemovesSavedWorkTrees`(넓힘): dry-run이 브랜치 둘과 검증용 작업 트리를 `would_remove`로 보이고 아무것도 바꾸지 않음, 정리 뒤 브랜치 둘과 pool이 없고 등록된 작업 트리는 대상 하나, worker가 commit한 브랜치도 스냅숏과 같은 내용이면 삭제, 스냅숏·대상 불변, 검증 로그 남음, 같은 ID 반복은 같은 기록, 다시 정리하면 `gone`. `TestCleanupKeepsOrPreservesABranchOfItsOwn`(새로): 남긴 작업 트리의 브랜치는 보지 않음, 작업 트리가 없어진 뒤 자기 커밋이 있는 브랜치는 `kept`(이유 "no ref of the run"), 다른 작업 트리에 체크아웃되면 `preserve`여도 `kept`, dry-run은 ref를 만들지 않음, `preserve`는 `branches/<attempt>`에 끝을 남기고 삭제(내용 확인). 엔진 모듈 전체를 한 번에 돌렸다(`go test ./... -timeout 50m`): 24개 패키지 통과(`engine` 1,062.9초, `gitx` 66.8초, `apply` 46.8초 등). `validate`의 `TestRunTimeoutKillsProcess` 한 건이 "grandchild pid missing"으로 실패했다: 1초 제한 안에 손자 프로세스가 떠야 하는 시험이고, 그때 AO 시험과 프런트 전체 시험을 함께 돌리고 있었다. `validate`만 따로 다시 돌려 전부 통과(30.1초) |
| AO 시험 | `TestServiceRunsFromCreateToApplied`·`TestServiceRunsOnSQLiteLedger`(넓힘): dry-run에 브랜치와 검증용 작업 트리, 정리 뒤 브랜치와 pool이 없음, Run의 기록에 `branch_action`과 `validation`. 두 시험 17.9초. 서비스 전체 115.3초(엔진 시험과 함께 돌림), `managedrunsession` 38.0초, `httpd` 7.5초, `apispec` 0.5초, `specgen` 6.1초, controllers의 관리 실행 시험, `go vet` 통과. API 명세와 프런트 타입은 생성기로 다시 만듦(바뀐 곳은 `cleanup` 설명 두 곳) |
| 화면 시험 | `ManagedRunsView.test.tsx` 48건 통과(새 2건: 브랜치 줄·검증용 작업 트리 줄·남긴 브랜치 목록, 검증용 작업 트리를 남긴 경우. 브랜치를 보지 않은 옛 기록에는 이 줄들이 없음을 기존 시험에 더함). 번역 시험 22건(8개 언어에 새 키 4개와 확인 문구), typecheck 통과. 프런트 전체 9,604개: 통과 9,418, 실패 173(30개 파일), 건너뜀 13 — 실패 수와 파일 수는 6.53의 기준과 같다. 실패 줄에 이름이 나온 22개 파일(`src/main` 15, `src/shared` 2, 채팅·설정 등 화면 5)에 관리 실행·번역 파일은 없다 |
| patch | `upstream/patches/b52_managedrun_cleanup_branches_validation.patch`(b51 위 증분, 17개 파일, +171 −31). 엔진 모듈은 patch에 들어가지 않는다. `package_check.sh e16e6f002 b77d86e8f`: patch 42개 적용, 트리 `4c3703cb…`가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스 시험 78.7초·`httpd` 시험 7.2초 통과, PACKAGE CHECK OK |
| 실제 daemon | `ao.exe`를 b52로 다시 빌드해 시험 daemon을 다시 띄웠다(12-08 09:54, pid 22128, 기본 origin: `http://localhost:5199`는 403). 12차 Run `run-5d960acc4bb8`(적용됨, 12-01에 정리함)에 `cleanup -DryRun`: 작업 트리가 없는 attempt 5개의 브랜치와 pool 검증용 작업 트리가 `would_remove`, 남긴 작업 트리 2개(T03·T04의 옛 attempt)는 `kept` 그대로이고 브랜치 줄 없음, 바뀐 것 없음. 이어 `cleanup`: 브랜치 5개 `removed`(다섯 모두 끝이 적용 결과 `applied` 안의 커밋이다), 검증용 작업 트리 `removed`, 사실 `WorkspacesCleaned` seq 68. 뒤에 본 대상 저장소: ref 17개 → 12개(`refs/ao/runs/…` 7개와 `main` `11fef1d` 그대로, attempt 브랜치는 남긴 작업 트리의 2개뿐), 등록된 작업 트리 4개 → 3개, `validation/pool` 비었고 `validation/logs` 10개 그대로. Run 상세의 `cleanup`에 `branch_action`과 `validation`이 실린다. 지운 브랜치의 끝은 `adc82b5` 둘, `5b488a1` 둘, `0f5d6be`였다 |
| 하지 않은 것 | 도중에 죽은 검증의 일회용 작업 트리(`validation/ws`), 검증 로그·리뷰 폴더 정리, 자기 커밋이 있는 브랜치의 `kept`·`preserve`를 실제 daemon에서 보기(시험으로만), 화면의 새 줄을 실제 daemon에 붙여 보기(origin 허용 필요), AO에서 끝난 세션을 되살릴 때 브랜치가 없는 경우 |

진척: B09 96 → 97. 수용 시험의 상태는 바뀌지 않았다(AT20은 이미 통과).

### 6.63 문서 정리: `managedrun/README.md`와 엔진 전체 시험·coverage (2026-12-08, 사용자 PC)

결정은 CL-120. 코드는 바꾸지 않았다. `managedrun/README.md` 4절(검증 상태)이 2026-11-13의 값에 머물러 있어 지금 값으로 다시 쓰려고 엔진 모듈 전체를 coverage와 함께 한 번 돌렸다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 명령 | `managedrun`에서 `go test ./... -count=1 -cover -timeout 60m`(Go 1.27.0, git 2.53.0.windows.1). 다른 시험을 함께 돌리지 않았다. 시험 daemon(pid 22128)은 켜진 채였다 |
| 결과 | 통과. 패키지 26개 가운데 시험이 있는 25개 모두(`internal/gittest`는 시험 파일이 없다). `engine` 988.3초, `validate` 65.3초(6.62에서 다른 시험과 함께 돌 때 한 번 실패한 `TestRunTimeoutKillsProcess`도 통과), 패키지 시간 합 1428초 |
| 문장 coverage(%) | `apply` 74.3, `budget` 88.1, `clireview` 88.5, `digest` 83.5, `effect` 78.4, `engine` 85.1, `envguard` 94.3, `fact` 65.5, `finalpkg` 93.1, `gate` 93.3, `gitx` 80.7, `guidance` 100.0, `hostcap` 81.6, `manifest` 79.8, `pathglob` 88.6, `plan` 85.9, `planner` 94.9, `review` 93.5, `router` 87.4, `sched` 87.3, `semeval` 90.6, `semeval/evalset` 94.3, `storetest` 75.8, `testresult` 89.9, `validate` 82.0 |
| `Test` 함수 | 399개(시험 도우미 `TestHelperProcess` 3개 제외, 11-13에는 254개). Windows 전용 1개, POSIX 전용 2개. Windows에서 건너뛰는 것: 셸을 쓰는 3개(`TestCredentialHelpersReset`, `TestExecRunnerIgnoresWorkerHooks`, `TestSafeArgsReachChildGit`), 환경 변수가 있어야 도는 실제 호출 시험 3개 |
| README | 4절을 지금 값으로 다시 쓰고 처음 값은 "이전 기록"으로 줄였다. 머리말, 2절(`hostcap`, `engine` 명령 목록, `Applier.Recheck`), 3절(b17 뒤의 스크립트와 `package_check.sh`), 6절(제목, `Remove`, 결정 알림, 뒤에 더한 것의 표), 7절(통합 충돌, 실행 중 계획 변경, 재시작 뒤 적용, CLI 리뷰어, daemon 안의 관리 실행)의 낡은 문장을 고쳤다. 고친 문장은 결정(CL-93, CL-97~104, CL-118, CL-119)과 코드의 이름을 대조했다 |
| "B13" 겹침 | 정리 전 저장소의 문서(`*.md`)에서 "B13"이 나오는 줄은 10곳이었다. 8곳은 원격 실제 활성화를 가리키고(`progress.md` 3, `b11_remote_contract_design.md`·`b16_daemon_api_design.md`·`clarification_log.md` 각 1, 초안 v0.1·v0.2 각 1), 2곳은 겹침을 적은 메모 자체였다(`progress.md` 3절, `HANDOFF.md` 4절 B). 대응표의 AT08·AT56 행에는 담당 번호가 없다(둘 다 통과). 그래서 메모 두 곳만 고쳤다 |
| `progress.md` | 2절 제목의 날짜(12-01 → 12-08), B12 행의 실측 횟수(11회 → 12회). 진척 값은 그대로 |
| 하지 않은 것 | Linux 실행, `go test -race`, `GOOS=darwin go vet`(B15b 뒤 다시 하지 않음), README 7절 나머지 행의 코드 대조, `uf_if_coverage_review.md`·`if_decomposition.md`를 지금 코드와 맞추는 일 |

진척: 바뀌지 않았다(문서 정리는 진척에 세지 않는다). 수용 시험의 상태도 그대로다.

### 6.64 B02: 최종 패키지에 지침 스냅숏의 digest (b53, 2026-12-08, 사용자 PC)

결정은 CL-121. 최종 패키지(적용 승인의 대상)가 Run이 고정한 지침 스냅숏의 digest를 담는다. CL-117이 남긴 것이다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 엔진: 패키지 | `finalpkg.Package`에 `guidance_digest`(지침이 없으면 필드 자체가 없다). 패키지 digest에 들어간다. `Render`에 "지침 스냅숏 <앞 12자>" 또는 "지침 스냅숏 없음". 값은 패키지를 만들 때 Run이 고정하고 있는 스냅숏(`engine` `buildPackage`) |
| 엔진 시험 | 새 `TestGuidanceDigestIsPartOfThePackage`: 지침이 다르면 패키지 digest가 다르고, 지침만 바꿔 치운 패키지는 검증에 실패하고, 지침 없는 패키지의 JSON에는 필드가 없다. 넓힌 것: `TestE2EGuidancePinnedForAWorktreeOutsideTheRoot`(패키지가 고정한 digest를 가리키고 검증된다), `TestE2EGuidanceRepinStartsTheWorkOver`(첫 패키지는 옛 스냅숏, 재고정 뒤의 패키지는 새 스냅숏), `TestE2ESingleTaskToApply`(지침 없는 Run의 패키지에 필드가 없다). `finalpkg` 0.8초, 세 엔진 시험 21.6초 |
| 엔진 모듈 전체 | `go test ./... -count=1 -timeout 60m`: 24개 패키지 통과(`engine` 921.9초), `validate`의 `TestRunTimeoutKillsProcess` 1건 실패("grandchild pid missing"). 그 패키지가 돌던 때 프런트 typecheck와 번역 시험을 함께 돌리고 있었다. 재구성 검사가 끝난 뒤 `go test -count=1 ./validate`만 다시 돌려 통과(29.7초). 6.62에서와 같은 시험이고, 다른 것을 돌리지 않은 6.63에서는 전체 실행 안에서 통과했다. 이번 변경은 `validate`를 건드리지 않는다. `Test` 함수는 400개(시험 도우미 3개 제외) |
| AO 시험 | `TestRunPinsTheProjectGuidance`(넓힘): 적용 승인을 기다리는 Run의 패키지가 고정한 digest를, 재고정 뒤의 패키지가 새 digest를 가리킨다. 서비스 전체 133.8초, `managedrunsession` 63.2초, `httpd` 8.1초 통과(엔진 전체 시험과 함께 돌림). `go vet` 통과. API 명세는 바뀌지 않는다(패키지는 투영에 그대로 실린다) |
| 화면 시험 | `ManagedRunsView.test.tsx` 49건 통과(새 1건: 위험 요약 구역에 "Made under guidance snapshot sha256:0123456789ab." 한 줄, digest는 앞 19자만. 기존 시험에 지침 없는 패키지에는 이 줄이 없음을 더함). 번역 시험 22건(8개 언어에 새 키 1개), typecheck 통과. 프런트 전체 9,605개 가운데 통과 9,419, 실패 173(30개 파일), 건너뜀 13: 실패 수는 12-01 기준(173건·30개 파일)과 같고 통과가 1 늘었다. 실패 줄에 이름이 나온 22개 파일에 관리 실행·번역 파일은 없다 |
| patch | `upstream/patches/b53_managedrun_package_guidance_digest.patch`(b52 위 증분, 12개 파일, +55 −3). 엔진 모듈은 patch에 들어가지 않는다. `package_check.sh e16e6f002 df1ef6139`: patch 43개 적용, 트리 `499a69d6…`가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스 시험 80.0초·`httpd` 7.3초, PACKAGE CHECK OK |
| 임시 worktree | `%TEMP%\ao-b18-base-005645`에서 추적 파일 6,069개 가운데 6,031개가 지워져 있었다(폴더의 수정 시각 12-08 11:45, 12-01에도 같은 일이 있었다). patch는 명시한 12개 파일만 index에 올려 commit하므로 영향이 없다. commit 뒤 `git checkout -- .`로 되살렸다(지워진 것 0) |
| 실제 daemon | `ao.exe`를 b53으로 다시 빌드해 시험 daemon을 다시 띄웠다(12-08 14:40, pid 1748). 12차 Run `run-5d960acc4bb8`(지침 없는 프로젝트, 이 변경 전에 만든 패키지)의 조회: 패키지에 `guidance_digest`가 없고 패키지 digest `sha256:5b0a41a2…`가 새 코드의 `finalpkg.Verify`로 그대로 검증된다 |
| 하지 않은 것 | 지침이 있는 실제 Run에서 패키지의 새 값과 화면의 새 줄을 보는 것(새 Run이 최종 패키지까지 가야 하고 구독을 쓴다: 다음 실측에서), 리뷰어에게 지침 전달, 태스크별 근거의 의존 그래프 |

진척: B02 95 → 96. 수용 시험의 상태는 바뀌지 않았다(AT07은 이미 통과).

### 6.65 B02·B07: 리뷰어에게 Run의 지침 전달 (b54, 2026-12-08, 사용자 PC)

결정은 CL-122. 리뷰어의 지시문이 Run이 고정한 지침 문서의 글과 digest를 싣는다. CL-117이 남긴 것이다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 엔진: 리뷰 brief | `review.Brief`에 `guidance_digest`(JSON)와 지침 글(JSON 밖). `review.RenderBrief`가 글을 "## Project guidance" 절로 brief 뒤, 판정 규칙·출력 형식 앞에 싣고 끝을 표시한다. 값은 리뷰어를 부를 때 Run이 고정하고 있는 스냅숏(`engine` `reviewBrief`): worker 지시문과 같은 글, 같은 digest. 지침이 없는 Run의 지시문은 그대로다 |
| 엔진 시험 | 새 `TestRenderBriefGuidance`: 절과 digest가 있고 글이 escape 없이 한 번만 실리며, 순서가 brief → 지침 → 판정 규칙 → 출력 형식이고, 절을 빼면 지침 없는 지시문과 글자까지 같고(JSON의 digest 한 줄 제외), 이의 재검토에서는 "새 finding을 내지 않는다"로 바뀐다. 넓힌 것: `TestE2EGuidancePinnedForAWorktreeOutsideTheRoot`(리뷰어가 받은 글·digest가 고정한 것과 같고, 리뷰 작업 트리에 문서가 복사되지 않는다), `TestE2EGuidanceRepinStartsTheWorkOver`(재고정 전 리뷰 둘은 옛 글·옛 digest, 뒤의 둘은 새 것), `TestE2ESingleTaskToApply`(지침 없는 Run의 리뷰 지시문에 지침이 없다). `review` 3.7초, 엔진 시험 6종 82.4초 |
| 엔진 모듈 전체 | `go test ./... -count=1 -timeout 60m`: 24개 패키지 통과(`engine` 1,047.2초), `validate`의 `TestRunTimeoutKillsProcess` 1건 실패("grandchild pid missing"). 이번에는 다른 무거운 작업을 함께 돌리지 않았다(문서 편집과 검색만): 6.64에 적은 "함께 돌린 작업 때문"만으로는 설명되지 않고, 전체 실행 자체의 부하(패키지 병렬)에서도 난다. 바로 `go test -count=1 ./validate`만 다시 돌려 통과(29.1초). 이번 변경은 `validate`를 건드리지 않는다. `Test` 함수는 401개(시험 도우미 3개 제외) |
| AO 시험 | `TestRunPinsTheProjectGuidance`(넓힘): 서비스가 조립한 Run에서 리뷰어가 받은 brief가 프로젝트 설정의 두 문서 글과 고정한 digest를 싣고 문서의 경로는 싣지 않는다. 재고정 뒤 다시 한 일의 리뷰는 새 글·새 digest이고 옛 글은 없다. 서비스 74.0초, `managedrunsession` 23.9초, `httpd` 7.2초 통과, `go vet` 통과. 처음에 `./internal/httpd/...`로 넓게 돌려 `httpd/controllers`의 알려진 무관 실패 4건(심볼릭 링크 권한·파일 이름 바꾸기 거부 등)이 나왔다: 관리 실행 시험이 아니고 수는 전과 같다 |
| patch | `upstream/patches/b54_managedrun_review_guidance.patch`(b53 위 증분, 시험 파일 1개, +42). AO 쪽은 시험만 바뀐다: 리뷰 지시문은 엔진 모듈이 만들고 모듈은 patch에 들어가지 않는다. `package_check.sh e16e6f002 8bdbfde34`: patch 44개 적용, 트리 `46742d59…`가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스 시험 73.1초·`httpd` 7.2초, PACKAGE CHECK OK. 임시 worktree의 파일은 이번에는 지워져 있지 않았다 |
| 실제 daemon | `ao.exe`를 b54로 다시 빌드해 시험 daemon을 다시 띄웠다(12-08 15:37, pid 39260). Run 목록 조회 200(12차 Run `run-5d960acc4bb8`, 적용됨). 열린 Run이 없어 리뷰는 일어나지 않았다: 새 지시문이 실제 daemon에서 쓰인 적은 아직 없다 |
| 하지 않은 것 | 실제 리뷰어(Claude CLI)가 지침 위반을 finding으로 내는지 보는 것. 리뷰어 호출은 구독을 쓴다: 묻고 한다. 태스크별 근거의 의존 그래프 |

진척: 값은 그대로 둔다(B02 96). 남은 것 목록에서 "리뷰어에게 지침 전달"이 빠지고 "실제 리뷰어로 확인"이 들어간다. 리뷰어가 글을 받는 것까지는 시험으로 보였으나, 그 글로 판정이 달라지는지는 모델의 행동이라 실제 리뷰어로 보기 전에는 올리지 않는다. 수용 시험의 상태는 바뀌지 않았다.

### 6.66 `validate`의 시간 초과 시험 고침 (2026-12-08, 사용자 PC)

결정은 CL-123. 엔진 모듈 전체 실행에서 `TestRunTimeoutKillsProcess`가 "grandchild pid missing"으로 흔들리던 것의 원인을 확인하고 시험을 고쳤다. 제품 코드 변경 없음, patch 없음(엔진 모듈의 시험 파일 하나), 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 고치기 전, 부하 없음 | 시험 바이너리를 따로 빌드해 그 시험만 8회: 8회 통과. 통과할 때 1.9~2.5초 |
| 고치기 전, 다른 엔진 패키지 시험과 함께 | `gitx`·`apply`·`manifest`·`envguard`·`effect`·`storetest`·`engine`을 돌리며 12회: 12회 통과(이 부하로는 재현되지 않았다) |
| 도우미 프로세스 하나를 띄우는 시간 | 시험 바이너리를 `exit 0` 도우미로 실행해 잰 값. 평소: 0.34~0.51초, 중간값 0.37초(30회)와 0.39초(20회). CPU 프로세스 32개(코어 16개의 2배)로 포화: 0.89~2.95초, 중간값 1.70초, 90% 2.47초(20회). 시험은 1초 안에 도우미가 뜨고 손자까지 띄우기를 기대했다 |
| 고치기 전, CPU 포화 | 포화가 걸려 있던 2회 가운데 1회가 "grandchild pid missing"으로 실패(재현). 포화가 끝난 뒤의 6회는 통과 |
| 고친 것 | `validate/validate_test.go`: 손자가 아직 없던 시간 초과는 판정하지 않고 시간 상한 1 → 5 → 25초로 다시 한다. 제때 멈췄는지는 검사 자체의 `DurationMS`로 잰다(전에는 git 작업 트리 준비까지 넣어 쟀다). 빈 pid 파일은 "손자 없음". 손자의 sleep 30 → 120초. 도우미가 어디까지 갔는지 출력하고 다시 할 때 시험이 그것을 적는다 |
| 고친 시험이 결함을 잡는가 | `proc_windows.go`를 잠시 바꿔 시간 초과가 검사 프로세스 하나만 끝내게 하면(job 종료를 빼고 `Process.Kill`만) 시험이 "grandchild 28064 survived the timeout"으로 실패한다(8.5초). 확인 뒤 `git checkout`으로 되돌렸다(차이 없음 확인) |
| 고친 뒤, 부하 없음 | 그 시험만 5회 통과(1.8~2.6초: 평소 걸리는 시간은 전과 같다) |
| 고친 뒤, CPU 포화(1차) | 10회 가운데 9회 통과, 6회에서 시간 상한을 늘려 다시 했다. 1회 실패는 "a timeout of 1 s stopped the check after 29.76s": 제때 멈췄는지를 git 작업까지 넣어 재던 단정이다(고치기 전부터 있던 것). 이것을 `DurationMS`로 바꿨다 |
| 고친 뒤, CPU 포화(2차) | 12회 가운데 11회 통과, 10회에서 다시 했다(모두 5초에서 통과). 1회는 25초에서도 손자가 없어 실패했다. 그 실행은 226초가 걸렸다(포화를 막 건 직후의 첫 실행이다. 세 번의 포화 모두 실패는 그 첫 실행에서 났다). 이때는 도우미 출력을 적기 전이라 원인은 확인하지 못했다. 이 조건은 전체 실행보다 훨씬 가혹하다 |
| 엔진 모듈 전체 | `go test ./... -count=1 -timeout 60m`: 25개 패키지 모두 통과(`engine` 922.7초, `validate` 72.8초). 바로 한 번 더 돌려 다시 25개 모두 통과(`engine` 840.8초, `validate` 68.5초): 고치기 전 12-08의 세 번 가운데 두 번이 실패했다. `go vet` 통과(`GOOS=linux`·`GOOS=darwin` 포함), `gofmt -l` 없음. `Test` 함수 수는 그대로 401개 |
| AO 쪽 | 엔진 모듈 사본을 다시 맞췄다(robocopy). AO 코드와 patch는 바뀌지 않는다: `ao.exe`와 시험 daemon은 그대로(b54, pid 39260) |
| 부작용 | CPU 포화를 세 번 걸었다(1분, 7분, 15분 설정: 마지막은 시험이 끝난 뒤 부모 프로세스만 끝내 자식들은 설정 시간까지 돌았을 수 있다). 그 사이 16:13·16:21에 이 PC에서 다른 프로젝트의 Python 작업이 시작돼 있었다: 그 작업이 느려졌을 수 있고, 반대로 그 작업이 2차 측정의 부하에 더해졌을 수 있다. 확인한 뒤로는 포화를 걸지 않았다 |
| 하지 않은 것 | 25초에서도 손자가 없던 한 번의 원인 확인, POSIX에서 고친 시험 실행(vet만), 전체 실행을 여러 번 더 돌려 실패율을 재는 것 |

진척: 값은 그대로. 수용 시험의 상태는 바뀌지 않았다.

### 6.67 시간 초과 시험을 CPU 포화에서 다시 봄 (2026-12-09, 사용자 PC)

결정은 CL-124. 사용자가 다른 프로세스를 대부분 끝낸 뒤, CPU 프로세스 32개(논리 코어 16개의 2배)를 건 채 `TestRunTimeoutKillsProcess`를 반복해 실패의 원인을 확인하고 시험을 다시 고쳤다. 제품 코드 변경 없음, patch 없음, 구독 사용 없음. 시험 바이너리는 `go test -c`로 따로 빌드해 그 시험만 돌렸다.

| 항목 | 결과 |
|---|---|
| 부하 없음, 기준 | 도우미를 띄우는 시간(`exit 0`) 0.342~0.439초, 중간값 0.348초(20회). 도우미가 손자를 띄우고 pid를 쓸 때까지 0.65~0.78초, 중간값 0.66초(20회): 1초 상한의 여유는 0.34초다. 시험 5회 통과(1.55~1.66초) |
| 프로그램별 띄우는 시간(부하 없음, 15회씩 중간값) | `cmd /c exit` 0.031초, `where.exe` 0.032초, `git --version` 0.031초(4.3 MB), `go version` 0.109초(17.5 MB), 시험 바이너리 0.346초(6.6 MB), 방금 빌드한 "hello"(2.5 MB) 0.345초, 하루 전에 빌드한 시험 바이너리 0.345초. 직접 빌드한 실행 파일에만 약 0.31초가 붙는다. 등록된 보안 프로그램은 AhnLab V3 Internet Security 9.0과 Windows Defender(조회만 했다) |
| CPU 포화, 12-08에 고친 시험(`9154ca1`에 회차별 기록만 더한 것) 30회 | 29회 통과, 1회 실패: "a timeout of 1 s stopped the check after 27.59s"(검사 출력 없음). 도우미 띄우기 0.86~1.43초, 중간값 0.97초(30회). 손자까지 1.45~10.88초, 중간값 1.70초, 90% 2.47초(30회: 한 번은 첫 출력까지만 10.15초) |
| CPU 포화, 제품에 임시 시간 기록을 넣은 것 100회(40 + 60) | 99회 통과, 1회 실패. `cmd.Start()` 소요(201회): 0.40~14.97초, 중간값 0.76초, 90% 1.11초, 99% 11.19초. 1초 초과 35회, 2초 초과 11회, 5초 초과 5회, 10초 초과 3회. 부하가 없을 때는 0.35초 |
| 같은 100회, 취소 경로 | `Start`가 시간 상한보다 늦게 돌아온 것 29회. 그 가운데 8회는 취소가 job 등록보다 먼저 와 `taskkill`로 갔다(그 8회에서 취소는 `Start`가 돌아온 2~20 ms 뒤, job 등록은 0.07~0.19초 뒤였다. `taskkill` 자체는 0.99~10.20초). 취소부터 `Wait`가 돌아올 때까지: job 193회 0.07~2.77초(중간값 0.22초), `taskkill` 8회 1.15~10.51초(중간값 1.97초) |
| 같은 100회, 실패 1회의 기록 | 상한 5초: `Start`가 11.22초 뒤에 돌아옴 → 4 ms 뒤 취소, job 없음 → `taskkill` 시작 → 0.16초 뒤 job 등록 → `taskkill`이 10.2초 뒤에 끝남 → 검사 21.74초. 그 사이 도우미는 손자까지 띄웠다(출력에 "child"). 시험은 상한 5초 + 15초를 넘어 실패 |
| 같은 100회, 상한별 | 1초: 100회 가운데 손자가 있던 것 3회. 5초: 97회 가운데 91회. 25초: 5회 모두. 12-08의 "25초에서도 손자 없음"은 다시 나오지 않았다 |
| 고친 것 | `validate/validate_test.go`: 제때 멈췄는지는 손자가 있던 회차에서만 판정(여유 15초 그대로), 상한 단계 1 → 5 → 25 → 100초, 손자의 sleep 120 → 600초, 회차마다 검사·검증·작업 트리 소요 시간과 도우미 출력을 적는다. 임시 시간 기록은 `git checkout`으로 되돌리고 파일을 지웠다(제품 파일에 차이 없음) |
| 고친 시험이 결함을 잡는가 | `proc_windows.go`를 잠시 바꿔 job을 만들지 않고 취소가 검사 프로세스 하나만 끝내게 하면 "grandchild 38764 survived the timeout"으로 실패(8.0초). 확인 뒤 되돌렸고 남은 도우미 프로세스는 이름으로 끝냈다 |
| 고친 뒤, 부하 없음 | 5회 통과(1.54~1.57초, 모두 1초 상한에서) |
| 고친 뒤, CPU 포화 40회 | 40회 통과. 1초 상한 40회 가운데 손자가 있던 것 1회, 5초 39회 가운데 36회, 25초 3회 모두. 손자가 있던 40회에서 상한을 넘은 시간은 최대 2.06초(여유 15초). 손자 없이 끝난 1초 회차 하나는 검사가 15.2초 걸렸다(판정하지 않는다) |
| `validate` 패키지 전체, CPU 포화 | 2회: 1회 통과(3.7분), 1회 실패(39.7분). 실패는 `TestRunFlakyNextToPreexisting`: 60초 상한인 검사가 출력 없이 78.5초 만에 `TIMEOUT`, 그 검증에 177.8초, 시험에 336초. 포화를 1시간 이어 건 끝 무렵이다. 그 뒤 4회는 포화가 끝난 뒤라 부하 없는 실행이다(각 30초, 통과) |
| Linux | WSL2 Ubuntu 24.04(커널 6.6.87, git 2.43.0)에서 `GOOS=linux`로 빌드한 시험 바이너리 실행: 고친 시험 3회 통과(1.02초, 검사 1000~1001 ms), `validate` 패키지 전체 17개 통과. WSL에는 Go가 없어 Windows에서 교차 빌드했다. 12-08의 "POSIX에서 실행하지 않음"이 이것으로 닫힌다(darwin은 vet만) |
| 엔진 모듈 전체 | `go test ./... -count=1 -timeout 60m`(부하 없음): 25개 패키지 모두 통과(`engine` 830.7초, `validate` 68.3초). `go vet ./validate` 통과(`GOOS=windows`·`linux`·`darwin`), `gofmt -l` 없음. `Test` 함수 수는 그대로 401개 |
| AO 쪽 | 엔진 모듈 사본을 다시 맞췄다(robocopy). `ao.exe`와 시험 daemon은 그대로(b54, pid 39260) |
| 부작용 | CPU 포화를 네 번 걸었다: 17:23~17:40, 17:41~17:58, 18:00~18:28, 18:30~19:30(마지막은 1시간 한도까지 돌았다). 그 사이 Windows 시스템 로그에 Google 업데이터 서비스가 30초 안에 시작하지 못했다는 오류가 4번 남았다(19:11~19:15, 이벤트 7000·7009): 포화가 이 PC의 다른 프로세스 시작도 늦췄다. 포화가 끝난 뒤 CPU 사용률은 평소로 돌아왔다 |
| 하지 않은 것 | 제품의 job 경합 고치기(사용자 결정 대기), 어느 보안 프로그램이 실행을 늦추는지 확인, 12-08의 "25초에서도 손자 없음" 재현, 포화에서 엔진 모듈 전체 실행, `validate` 밖의 시험이 같은 지연에 얼마나 민감한지 |

진척: 값은 그대로. 수용 시험의 상태는 바뀌지 않았다.

### 6.68 Windows에서 검사의 취소가 job 등록을 기다림 (2026-12-10, 사용자 PC)

결정은 CL-125. 6.67에서 찾은 제품의 경합(늦게 돌아온 `Start` 뒤의 취소가 job 등록보다 먼저 오면 `taskkill`로 돌아감)을 고쳤다. 엔진 모듈만 바뀌었다(AO 쪽 patch 없음). 구독 사용 없음, CPU 포화 없음.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | `validate/proc_windows.go`: 검사마다 "job이 정해졌는가"의 채널(`pending`), 검사용 준비 `prepareCheck`, 취소는 그 채널을 기다린 뒤 job으로 끝냄, `afterStart`가 끝나면(job을 만들지 못해도) 채널을 닫음, `killTree`도 닫음(뜨지 못한 검사). `validate/proc_unix.go`: `prepareCheck`는 `prepareTree`와 같다. `validate/runner.go`: `prepareTree` → `prepareCheck` 한 줄. 리뷰 CLI·의미 평가기 CLI가 쓰는 `PrepareTree`는 그대로 |
| 새 시험(`validate/proc_windows_test.go`, Windows 전용 3개) | 통과. ① 시작 뒤·job 등록 전에 취소를 부르면 0.5초 동안 돌아오지 않고, `afterStart` 뒤에 돌아오며, 프로세스가 끝나고, `taskkill`은 0번 뜨고, job 핸들은 남지 않는다(0.89초). ② job 없는 프로세스(`PrepareTree`만)의 취소는 기다리지 않고 `taskkill`을 1번 띄워 끝낸다(0.45초). ③ 없는 프로그램으로 시작에 실패한 검사는 `killTree` 뒤 `pending`에 남지 않고 채널이 닫혀 있다. `taskkill` 수는 `SetCommandFactory`로 센다 |
| 새 시험이 결함을 잡는가 | 취소의 기다림 세 줄을 잠시 빼면 ①이 "the cancel did not wait for the job (<nil>, taskkill started 1 times)"로 실패. 확인 뒤 되돌렸다(파일 비교로 확인, 남은 도우미 프로세스 없음) |
| 반복 | 새 시험 3개와 `TestRunTimeoutKillsProcess`를 10회: 모두 통과(3.2~3.5초, 부하 없음) |
| os/exec 확인 | Go 1.27의 `exec.go`: 취소를 지켜보는 goroutine(`watchCtx`)은 `os.StartProcess`가 성공한 뒤에만 시작된다. 시작에 실패한 검사의 취소는 불리지 않는다 |
| 엔진 모듈 전체 | `go test ./... -count=1 -timeout 60m`(부하 없음): 25개 패키지 모두 통과(`engine` 932.8초, `validate` 75.2초). `go vet ./validate` 통과(`GOOS=windows`·`linux`·`darwin`), `gofmt -l` 없음. `Test` 함수 401 → 404개 |
| Linux | WSL2 Ubuntu 24.04에서 `GOOS=linux`로 빌드한 `validate` 시험 바이너리: 17개 모두 통과(`TestRunTimeoutKillsProcess` 1.02초). 새 시험 3개는 Windows 전용이라 없다 |
| AO 쪽 | 엔진 모듈 사본을 다시 맞췄다(robocopy, 4개 파일). `backend/internal/service/managedrun` 시험 통과(83.7초). `ao.exe`를 12-10 00:27에 다시 빌드, 시험 daemon을 멈추고(pid 39260) 다시 띄움(pid 35532, 00:29, port 3911): `status`가 12차 Run을 그대로 읽는다 |
| 하지 않은 것 | CPU 포화에서의 재측정(12-09의 `taskkill` 8/29회와 21.7초가 없어지는지: 허락을 다시 받아야 한다). 실제 daemon에서 시간 초과하는 검사를 돌려 보는 것(Run이 있어야 하고 구독을 쓴다). 프로세스 생성과 job 등록 사이의 틈(CL-125의 5), 리뷰 CLI 쪽의 `taskkill` 경로 |

진척: 값은 그대로. 수용 시험의 상태는 바뀌지 않았다.

### 6.69 도중에 죽은 검증이 남긴 작업 트리 정리 (2026-12-10, 사용자 PC)

결정은 CL-126. host가 검증 도중에 죽으면 남는 일회용 작업 트리와 임시 폴더를 Run별 폴더에 두고, 끝난 Run의 정리와 그 Run의 다음 검증 직전에 지운다. 엔진 모듈만 바뀌었다(AO 쪽 patch 없음). 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | `validate/runner.go`: 일회용 작업 트리 `ws/<Run>/<검증 ID>`·임시 폴더 `tmp/<Run>/<검증 ID>`(전에는 `ws/<검증 ID>`·`tmp/<검증 ID>`), 검증 뒤 빈 Run 폴더 삭제, 이 프로세스에서 도는 검증의 목록(`live`), `Leftover`·`Runner.Leftovers`·`Runner.RemoveLeftover`. `engine/cleanup.go`: `cleanup_run`이 pool 다음에 남은 것마다 한 줄을 보고·삭제. `engine/step.go`: 검증을 시작하기 전에 같은 Run의 남은 것을 지움 |
| 새 시험 4개 | `validate`: ① 죽은 검증이 남긴 것(작업 트리 + 임시 폴더, git이 만들다 만 폴더, pool 검증의 임시 폴더만)이 Run별로 찾아지고 지워지며 대상 저장소의 작업 트리 등록도 없어진다. 다른 Run의 것은 그대로다. ② 검사가 파일을 기다리며 도는 동안 그 검증의 것은 남은 것으로 나오지 않는다. `engine`: ③ 끝난 Run의 정리가 dry-run에서 pool과 남은 것을 `would_remove`로 보이고, 실제 정리에서 지우고 원장(`WorkspacesCleaned`)에 남긴다. 다른 Run의 것과 로그는 그대로, 두 번째 정리는 찾는 것이 없다. ④ 남은 것이 있는 Run이 이어 가면 다음 검증 뒤에는 없다(다른 Run의 것은 그대로). 기존 `TestRunPassFail`은 검증 뒤 `ws/<Run>`·`tmp/<Run>`이 없는 것을 본다 |
| 새 시험이 결함을 잡는가 | 네 곳을 하나씩 뺐다가 되돌림(파일 비교로 확인). 도는 검증의 등록을 빼면 ②가 "a running validation is listed as a leftover", 검증 전 삭제를 빼면 ④가 "… val-dead is still there after the run's validations", 정리의 Run을 틀리게 하면 ③이 dry-run에서 pool 한 줄만, 빈 Run 폴더 삭제를 빼면 `TestRunPassFail`이 "ws\r1 not removed after the validation"으로 실패 |
| 엔진 모듈 전체 | `go test ./... -count=1 -timeout 60m`(부하 없음): 25개 패키지 모두 통과(`engine` 1071.9초, `validate` 98.1초). `go vet ./validate ./engine` 통과(`GOOS=windows`·`linux`·`darwin`), `gofmt -l` 없음. `Test` 함수 404 → 408개 |
| Linux | WSL2 Ubuntu 24.04에서 `GOOS=linux`로 빌드한 `validate` 시험 바이너리: 19개 모두 통과(새 시험 ①·② 포함) |
| AO 쪽 | 엔진 모듈 사본을 다시 맞췄다(robocopy, 5개 파일). `backend/internal/service/managedrun` 시험 통과(75.3초). `ao.exe`를 12-10 17:31에 다시 빌드, 시험 daemon을 멈추고(pid 35532) 다시 띄움(pid 38120, port 3911) |
| 실제 daemon | 12차 Run(`run-5d960acc4bb8`, 적용됨)의 자리에 죽은 검증이 남긴 것을 손으로 만들었다: `validation\ws\run-5d960acc4bb8\val-dead`(sample 저장소의 `11fef1d`를 `git worktree add --detach`, `build\out.o` 추가), `validation\tmp\run-5d960acc4bb8\val-dead`, `validation\ws\run-5d960acc4bb8\val-half`(작업 트리가 아닌 폴더). `b12.ps1 cleanup -DryRun`: 두 줄이 `would_remove`, 바뀐 것 없음. `b12.ps1 cleanup`: 두 줄이 `removed`, 원장 seq 69(`WorkspacesCleaned`). 그 뒤 `ws\run-5d960acc4bb8`·`tmp\run-5d960acc4bb8` 없음, sample 저장소의 작업 트리 등록은 전과 같이 3개(자기 것과 남긴 작업 트리 2개), 검증 로그 10개 그대로, sample 저장소의 작업 폴더에 변경 없음 |
| 하지 않은 것 | 실제로 검증 도중에 daemon을 죽여 보는 것(Run이 있어야 하고 구독을 쓴다: 위는 그 결과를 손으로 만든 것이다). 화면에서 정리 결과 보기(origin 허용이 필요하다). 검증 로그·리뷰 폴더의 보존 기간. 옛 자리(`ws/<검증 ID>`)의 남은 것 찾기 |

진척: 값은 그대로(B09 97). B09의 남은 것에서 "도중에 죽은 검증의 일회용 작업 트리"가 빠졌다.

### 6.70 실패 0 전체 회귀 (2026-12-10 23:32 ~ 12-11 00:32, 사용자 PC)

결정은 CL-127(사용자: 목표는 실패 0 전체 회귀, V3는 보안 설정을 그대로 두고 회귀를 다시 돌려 확인). `managedrun\scripts\b54_verify_windows.cmd`를 `Start-Process`로 분리 실행했다. 로그: `b54_verify_windows.log`. 도는 동안 소스를 건드리지 않았다. 구독 사용 없음, 보안 설정 변경 없음.

| 항목 | 결과 |
|---|---|
| 실행 전 확인(12-10 17:48) | AO 사본에서 `go test -run TestCleanup ./engine`: 41.1초에 통과(막히지 않음). 프런트 typecheck 통과, 관리 실행 화면 쪽 시험 5개 파일 288개 통과 |
| 스크립트 | b36 스크립트(11-19)에 더한 것: AO 쪽 b37~b54의 이름 붙인 단계 2개, 화면 단계 2개(typecheck, 화면·알림·사이드바 시험 5개 파일), 엔진의 이름 붙인 단계 2개, `validate` 패키지 전체. b36의 단계, 알려진 Windows 실패 18건의 목록, 기준 commit(`e16e6f002`) 확인은 그대로 |
| 결과 | **52단계 모두 통과, 실패 0, 재시도 0**(`--- summary: 0 failed`, `PASS`). 59분 46초. 한 번의 스크립트 실행으로 전부 통과한 첫 기록이다 |
| AO 쪽 | 빌드 2종, vet, 이름 붙인 단계 18개, lifecycle·session manager·Chat·domain·HTTP·daemon·저장소 전체(모두 첫 실행에 통과, 시간 민감 시험 2개도 1번째 시도에 통과), 알려진 Windows 실패 18건이 기준 commit에서도 실패(7·2·4·4·1, 재시도 없이) |
| 화면 | typecheck 통과, 5개 파일 288개 통과 |
| 엔진(AO 사본) | vet, 이름 붙인 단계 12개, `validate` 21개, 모듈 전체 25개 패키지 통과(`engine` 1631.5초, `validate` 107.7초, `gitx` 117.7초). 새 단계가 실제로 시험을 돌렸는지 로그에서 셌다: b37~b54 서비스 6개, worker 경계 2개, 계획 이행·재구성·재고정·충돌 20개, 죽은 검증이 남긴 것 2개 |
| V3 | 엔진 시험 실행 파일은 한 번도 막히지 않았다. 로그의 "Access is denied"는 한 줄이고 알려진 HTTP 실패(`TestBridgeStatusConcurrentSecurePairing`의 파일 이름 바꾸기)가 기준 commit에서 실패하는 자리다. 11-19의 두 번(6.19, 6.35)은 다시 나오지 않았다: 한 번의 실행이므로 없어졌다고 할 수는 없다 |
| 그때와 다른 것 | 12-09에 사용자가 다른 프로세스를 대부분 끝낸 상태다. 12-10에 Windows에서 검사의 취소가 job 등록을 기다리게 했다(CL-125). 11-19의 막힘이 이 둘과 관계가 있는지는 확인하지 않았다 |
| 뒤처리 | 기준 commit의 임시 작업 트리(`%TEMP%\ao-b54-base`)는 스크립트가 지웠다(AO 체크아웃의 작업 트리 목록에 없음). 시험 daemon은 그대로 떠 있었다(pid 38120) |
| 하지 않은 것 | 두 번째 실행(반복해도 실패 0인지). AO의 나머지 패키지 전체(`codexappserver` 등 관리 실행이 건드리지 않은 것)와 프런트 전체 vitest(무관한 실패 173건). 실제 단일 작업·PR 흐름의 실기 확인(AT36의 남은 것) |

진척: B12 73 → 78(구현자 판단: B12의 남은 여섯 가지 가운데 첫째가 끝났다). Σ 2990 → 3000, 93.44 → 93.75%(94%). 수용 시험: AT36은 부분 그대로(근거를 이 실행으로 바꿈), 85% 그대로.

### 6.71 백그라운드 검증 (2026-12-11, 사용자 PC)

결정은 CL-128. 엔진 모듈(`engine/checks.go` 신규, `step.go`, `task.go`, `integrate.go`, `commands.go`, `cleanup.go`, `controller.go`)과 AO patch b55(`service/managedrun/service.go`, 시험 1개). 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 새 엔진 시험 6개(`engine/checks_test.go`) | 통과(34.5초). 검사가 도는 동안 Step이 끝나고 같은 Run의 명령이 답함, 기준선 전에는 태스크를 시작하지 않음 / 한 Run의 검증은 한 번에 하나(둘째 후보는 host 게이트에 묻지도 않음) / 취소한 Run의 검사는 바로 멈추고 아무것도 적지 않으며 작업 트리를 남기지 않음 / 아무도 묻지 않게 된 검증(다른 기준으로 다시 제안)은 다음 Step이 멈추고 새 기준의 기준선만 적힘 / host가 멈추면 검사도 멈추고 사실 0건, 다음 시작에서 다시 돌아 기준선 1건·보류 0건 / 같은 계획이 두 방식에서 같은 사실 종류별 건수와 같은 최종 tree, 검증마다 host에 알림 |
| 변이 확인(엔진 6건) | 모두 시험이 잡음: 한 번에 하나 규칙 제거, Step 처음의 정리 제거, 취소의 멈춤 제거, 멈춘 검증을 판정으로 씀(보류 1건이 생김), Step 안 실행으로 고정, 기준선 대기를 실패로 다룸(보류 1건) |
| 엔진 패키지 전체, Step 안의 검증(기본) | 통과: 989.5초(시험 도우미를 고치기 전), 모듈 전체 `go test ./... -count=1`에서 25개 패키지 통과(`engine` 1074.0초, `validate` 80.1초) |
| 엔진 패키지 전체, 백그라운드 검증(`MANAGEDRUN_ASYNC_CHECKS=1`) | 처음에는 10개 실패(876.9초). 모두 시험이 `Step`·`RunUntilQuiescent`를 직접 부르며 한 번의 호출에 검증이 끝난다고 본 자리였다(제품 쪽 원인은 없었다). 시험 도우미 `world.step`(검증만 기다리는 Step은 검증이 끝난 뒤 다시)과 `RunUntilSettled`로 바꾼 뒤 그 10개 통과(79.2초), 전체 통과(899.0초) |
| Linux(WSL Ubuntu 24.04, 교차 빌드한 시험 실행 파일) | 새 시험 6개 통과 |
| AO 서비스 시험 1개(`TestServiceAnswersCommandsWhileAValidationRuns`) | 통과: 기준선 검사가 멈춰 있는 동안 계획 승인과 취소가 답하고, 취소 뒤 host의 검증 자리가 0으로 돌아옴. 변이(옵션 끔)에서는 60초 뒤 실패 |
| AO 패키지 | `service/managedrun` 전체 통과(148.5초), `adapters/managedrunsession`·`storage/sqlite/...` 통과, `daemon`·`httpd`·`httpd/controllers`의 관리 실행 시험 통과 |
| patch | `b55_managedrun_async_checks.patch`(파일 2개, 133줄). patch 45개. `package_check.sh`: 기준 commit에 45개를 적용한 tree가 임시 작업 트리(`b7be07310`)와 같고, `ao.exe` 빌드와 서비스(125.6초)·HTTP 시험 통과 |
| 실제 daemon(`ao.exe` 12-11 13:43 빌드, pid 5232) | 계획 승인 없이 `create`만 쓴다(기준선 검증은 승인 전에 돈다). Run A: 기준선 pytest가 1,172ms에 통과해 적힘. 검증이 없을 때의 취소 응답 2ms. Run B: 검증이 도는 것을 host 상태로 본 직후 취소 → **2ms에 답함**, 90ms 뒤 host의 검증 자리 0, 단계 `cancelled`, 적힌 검증 0건. `validation/ws`·`validation/tmp`는 비어 있고 검사 프로세스도 남지 않았다 |
| 하지 않은 것 | 이전 `ao.exe`에서의 같은 측정(코드로는 검증이 끝날 때까지 취소가 기다렸다). worker가 도는 실제 Run에서의 확인(구독 사용). 전체 회귀 스크립트 재실행(AO에서 바뀐 것은 `service.go` 하나다). race detector(이 PC의 Windows에서는 돌리지 못한다) |

그 밖에: patch용 임시 작업 트리에서 추적 파일 7개가 지워져 있었다(TEMP 정리로 보인다: HANDOFF 1절의 같은 일). 그 작업 트리의 commit에서 되살렸고 AO 체크아웃의 파일과 같음을 확인했다. 시험 daemon에는 이 확인으로 취소된 Run 3개(`run-60cd4050e53f`, `run-0c7009e42efa`, `run-9dd999b09f3a`)가 더 있다.

진척: B06 91 → 95(구현자 판단: 남은 것 가운데 가장 큰 비동기 검증이 끝났다). Σ 3000 → 3008, 93.75 → 94.00%. 수용 시험은 그대로(85%).

### 6.72 새 PC의 전체 회귀, b55 뒤 처음 (2026-12-14 18:02 ~ 18:38, 새 PC)

사용자 요청 "전체 회귀 돌려줘". 새 PC로 옮긴 날이다(HANDOFF 9.6). 6.70과 같은 `managedrun\scripts\b54_verify_windows.cmd`를 `Start-Process`로 분리 실행했고, b55(6.71: 서비스가 백그라운드 검증을 켬) 뒤 처음 돈 전체 회귀다. 도는 동안 소스를 건드리지 않았다. 구독 사용 없음, 보안 설정 변경 없음.

| 항목 | 결과 |
|---|---|
| 준비 | AO `frontend`의 `npm ci`(npm 12.2는 git 의존성이 기본으로 막혀 `--allow-git=all`: `@electron/node-gyp` 하나), `packages\product-ui`의 `npm ci`(없으면 typecheck가 `react`·`clsx`를 못 찾는다). 실행 전 typecheck 통과(24초) |
| 실행 조건 | 이 PC를 다른 세션과 함께 쓴다: 작업공간의 자원 예약으로 CPU 6을 잡고 `GOFLAGS=-p=6`, `GOMAXPROCS=6`(논리 CPU 12). 다른 세션의 GPU 작업(CPU 3 예약)이 함께 돌았다 |
| 결과 | **52단계 중 51 통과, 실패 1, 재시도 0**(`--- summary: 1 failed`, `FAIL`). 35분 18초(6.70은 59분 46초) |
| 실패 | B17 단계(`-run "TestHost|TestServiceWaitsForHostMemory"`)의 `TestServiceWaitsForHostMemory`(0.54초): Run 상세에는 host 대기(검증, 메모리)가 보였는데 바로 뒤의 `HostStatus`에서 `Waiting`이 비어 있었다(`service_test.go:575`). 같은 실행의 B16 단계(서비스 전체)에서는 같은 시험이 통과했다(3.73초) |
| 실패 뒤 반복 | CPU 4 예약(GPU 작업은 끝났고 다른 세션의 CPU 2 예약이 있던 때): 단독 40회 모두 통과(73.6초), B17 단계의 묶음 5회 모두 통과(41.2초). 그날 `package_check.sh`(HANDOFF 9.6)와 B16 단계까지 합쳐 이 시험은 48회에 1회 실패 |
| 원인(코드로 본 것, 재현 못 함) | 시험 fixture의 `Interval`이 20ms이고, host 게이트는 주기의 2배(40ms) 안에 다시 묻지 않은 대기를 지운다(`hostgate.go`의 `prune`, `status`도 먼저 지움). Run 상세의 대기는 컨트롤러가 기억한 것이라 남는다. 두 번 읽는 사이에 다시 묻기가 40ms 넘게 늦으면 이 실패가 난다: 부하에서 흔들리는 시험이고 제품 결함으로 보지 않았다. b55와의 관계는 확인하지 않았다 |
| AO 쪽 | 빌드 2종, vet, 이름 붙인 단계, lifecycle·session manager·Chat·domain·HTTP·daemon·저장소 전체 통과(시간 민감 시험 2개는 1번째 시도). 알려진 Windows 실패 18건이 기준 commit에서도 실패(7·2·4·4·1). "Access is denied"는 1줄이고 6.70과 같은 자리(`TestBridgeStatusConcurrentSecurePairing`, 기준 commit) |
| 화면 | typecheck 통과, 5개 파일 288개 통과 |
| 엔진(AO 사본) | vet, 이름 붙인 단계, `validate`, 모듈 전체 25개 패키지 통과(`engine` 722.4초, `gitx` 28.0초, `validate` 22.5초) |
| 하지 않은 것 | 시험 고침: 사용자 결정 "고쳐줘"로 같은 날 6.73(b56)에서 했다. 부하를 일부러 걸어 실패를 재현하는 것 |

진척: 변화 없음. B12의 남은 것 "전체 회귀의 반복 확인"은 실패 0이 아니므로 채우지 않았다.

### 6.73 흔들리는 host 대기 시험 고침 b56 (2026-12-14, 새 PC)

결정은 CL-129(사용자: "고쳐줘"). AO 서비스 시험 두 개만 바뀐다. 제품 변경 없음, `ao.exe` 재빌드 없음, 구독 사용 없음. 모두 작업공간 자원 예약 CPU 4(`GOFLAGS=-p=4`, `GOMAXPROCS=4`)로 돌렸다.

| 항목 | 결과 |
|---|---|
| 원인 확인(변이) | `hostGate.prune`의 창을 주기의 2배(40ms)에서 1/4(5ms)로 좁힌 변이(확인 뒤 되돌림, 백업과 해시 같음): 고치기 전 시험이 `TestServiceWaitsForHostMemory` 5회에 1회, `TestHostWorkerLimitAcrossProjects` 5회에 3회 실패. 증상은 6.72와 같다(`Waiting:[]`) |
| 고친 시험, 변이 아래 | 두 시험 각 10회 모두 통과(52.2초) |
| 고친 시험, 제품 그대로 | 두 시험 각 20회 통과(102.1초), B17 단계 묶음 3회 통과(25.8초), `service/managedrun` 전체 통과(44.2초). `gofmt`·`go vet` 깨끗 |
| patch | `b56_managedrun_host_wait_tests.patch`(시험 파일 2개, 27줄 추가·4줄 삭제). patch 46개. 작업 트리 HEAD `bdedb2cbbe`, tree `f658a7f1…`(AO 체크아웃의 index와 같다). `package_check.sh e16e6f002 bdedb2cbbe`: 46개 적용, 같은 tree, 빌드, 서비스(49.5초)·HTTP 시험 통과 |
| 하지 않은 것 | 전체 회귀 재실행(바뀐 것은 서비스 시험 두 개이고 그 패키지 전체를 돌렸다), 부하를 일부러 걸어 원래 실패를 재현하는 것 |

진척: 변화 없음(시험 안정화, 기능 변화 없음).

### 6.74 백그라운드 리뷰 b57 (2026-12-15, 새 PC)

결정은 CL-130. 엔진 옵션 `Deps.AsyncReviews`(리뷰어 호출만 Step 밖, 준비와 기록은 잠금 안에서 전과 같은 코드, 한 Run에 하나, 검증 장부에 함께), AO 서비스가 켬. 구독 사용 없음: 리뷰어는 모두 시험용 가짜다. 무거운 실행은 작업공간 자원 예약(CPU 4~6, `GOFLAGS=-p=N`, `GOMAXPROCS=N`)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 새 엔진 시험 6개(`engine/reviews_test.go`) | 통과(검증 시험과 함께 3회 반복: 143.8초). 리뷰어가 답하지 않는 동안 Step이 끝나고 기록 없음, 작업 트리 하나 / 두 태스크에서 리뷰는 한 번에 하나, 둘째 태스크는 그 사이 리뷰 대기까지 나아감 / 취소한 Run의 리뷰는 바로 멈추고 기록·작업 트리 없음 / host가 멈추면 리뷰도 멈추고 다음 시작에서 다시 / 끝났지만 아무도 결과를 받지 않은 채 host가 멈춘 리뷰는 `Drain`이 작업 트리와 함께 버림 / 같은 계획이 두 방식에서 같은 사실 종류·같은 최종 tree, host에 리뷰마다 알림 |
| 고치며 찾은 것 | 장부에서 먼저 빼고 작업 트리를 나중에 지우면, `WaitChecks`·`Drain`이 지우는 도중에 돌아와 시험이 지워지는 중인 작업 트리를 봤다(git은 이미 `prunable`). 지운 뒤에 빼도록 고쳤다(CL-130의 6) |
| 변이 확인(엔진 5건) | 4건을 시험이 잡음: 한 번에 하나 규칙 제거(같은 리뷰가 Step마다 다시 시작돼 16번), 장부에서 먼저 빼기, `Drain`이 멈춘 항목을 남김, 옵션 무시(Step 안에서 리뷰어를 기다려 60초 뒤 실패). 1건(멈춘 리뷰의 결과를 판정으로 씀)은 잡지 않음: Step 처음의 `sweepChecks`가 멈춘 항목을 먼저 버려 그 분기에 닿지 않는다(검증 쪽 `check`와 같은 방어 코드) |
| 엔진, 두 방식 | `go vet ./...` 깨끗. 모듈 전체(Step 안) 25개 패키지 통과(`engine` 385.7초). `MANAGEDRUN_ASYNC_CHECKS=1`(검증·리뷰 모두 백그라운드, daemon의 방식) `engine` 통과(378.2초) |
| AO 서비스 시험 1개(`TestServiceAnswersCommandsWhileAReviewRuns`) | 통과(2.2초): 리뷰어가 답하지 않는 동안 취소 명령이 바로 답하고 리뷰어를 멈추며, 리뷰는 기록되지 않음. 변이(`AsyncReviews: false`)에서는 60초 뒤 "the cancel waited for the running review"로 실패(확인 뒤 되돌림, 해시 같음) |
| patch | `b57_managedrun_async_reviews.patch`(서비스 1줄과 주석, 새 시험 파일. 108줄 추가·4줄 삭제). patch 47개. 작업 트리 HEAD `e6409ef0ea`, tree `06a27c30…`(AO 체크아웃의 index와 같다). `package_check.sh e16e6f002 e6409ef0ea`: 47개 적용, 같은 tree, 빌드, 서비스(45.3초)·HTTP 시험 통과. `ao.exe` 다시 빌드(12-15 07:25) |
| 회귀 스크립트 | `b57_verify_windows.cmd` = b54에 단계 3개: AO의 백그라운드 검증·리뷰와 host 대기 시험, 엔진의 백그라운드 검증·리뷰 시험, 엔진 패키지를 `MANAGEDRUN_ASYNC_CHECKS=1`로 한 번 더(4절 B의 8 후속 "회귀 스크립트에 백그라운드 방식 엔진 단계") |
| 전체 회귀(`b57_verify_windows.cmd`, 12-15 07:29 ~ 08:12, 43분, CPU 6 예약) | **55단계 중 54 통과, 실패 1, 재시도 1**. 새 단계 3개 통과(AO 서비스의 백그라운드 검증·리뷰와 host 대기 시험, 엔진의 백그라운드 시험, 엔진 전체를 백그라운드 방식으로 669.6초). 모듈 전체(Step 안) 통과(`engine` 665.6초), 화면 typecheck와 5개 파일 288개 통과, AO 쪽 이름 붙인 단계·전체 묶음 통과(시간 민감 시험 2개는 1번째 시도). 실패 1은 기준 commit 단계 "알려진 session manager 실패 7건이 기준 commit에서도 실패": 두 번 모두 6건만 실패했다. 통과한 것은 `TestSend_NoEnterNudgeAfterTheOperatorTypes`(HANDOFF 6절의 가끔 흔들리는 AO 원본 시험, 체크아웃에서는 건너뜀). 기준 commit의 원본 코드라 b57과 관계없다. 6.72(12-14 같은 PC)에서는 7건 모두 실패해 그 단계가 통과했다. "Access is denied"는 1줄이고 6.70과 같은 자리 |
| 하지 않은 것 | 실제 daemon에서 worker·리뷰어가 도는 Run으로 확인(계획 승인 = 구독 사용, 사용자에게 묻는다), daemon이 강제로 죽었을 때 남는 리뷰 작업 트리 정리, 같은 프로젝트의 여러 Run 리뷰의 동시 수 상한, 기준 commit 단계에서 흔들리는 그 시험의 처리(사용자 결정: 실패 0 목표의 판정에 닿는다) |

진척: B06 95 → 97(구현자 판단: 남은 것 가운데 리뷰의 비동기가 시험 근거로 끝났다. 실제 리뷰어로는 아직). Σ 3008 → 3012, 94.00 → 94.13%. 수용 시험은 그대로(85%).

### 6.75 화면의 "검증 중"·"리뷰 중" 표시 b58 (2026-12-15, 새 PC)

결정은 CL-131. 엔진 조회 `Controller.Activities`(지금 백그라운드로 도는 검증·리뷰: 종류, 태스크, 시작 시각), Run 상세·목록의 `activities`, 화면의 목록 줄·"지금 도는 일" 구역·태스크 줄 표시. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 2~6, `GOMAXPROCS=N`)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(고친 4개: `checks_test.go` 3, `reviews_test.go` 1) | 통과(8.4초). 기준선이 도는 동안 `baseline` 하나(태스크 없음, 시작 시각 있음), 끝난 뒤 빈 목록 / 두 태스크가 `validating`이어도 도는 후보 하나만 / 취소 직후 멈추는 중인 검사는 목록에 없음 / 리뷰어가 도는 동안 `review` T01 |
| 엔진, 두 방식 | `go vet ./...` 깨끗. `engine` 패키지 전체: Step 안 방식 통과(441.0초), `MANAGEDRUN_ASYNC_CHECKS=1`(검증·리뷰 모두 백그라운드, daemon의 방식) 통과(372.8초). CPU 6 예약. 다른 패키지는 바뀌지 않아 다시 돌리지 않았다 |
| AO 서비스 시험(고친 2개) | 통과. 기준선이 도는 동안 상세 `activities`에 `baseline`, 목록 `activities`가 `["baseline"]`, 취소 뒤 빈 배열(nil 아님) / 리뷰어가 도는 동안 상세에 `review` T01, 목록 `["review"]`. 서비스 패키지 전체 통과(48.8초), `httpd`·`apispec`·`specgen`·`controllers` 통과 |
| 화면 | typecheck 통과. 새 시험 2개(`ManagedRunsView.test.tsx`: 목록 줄의 "Validating and reviewing"·"Validating"·표시 없음, "Running now" 구역의 종류·태스크·시작 시각 2줄, 도는 태스크에만 "checks running"·"reviewer running" / 아무것도 돌지 않으면 구역 없음). 관련 6개 파일 236개 통과(번역 범위 시험 포함) |
| 변이 확인(2건) | 모두 시험이 잡음: 화면이 `validating`·`reviewing` 태스크 모두에 표시를 붙임("checks running" 2개로 실패), 서비스 상세가 `activities`를 비움(두 서비스 시험 실패). 되돌린 파일의 해시가 원래와 같음 |
| patch | `b58_managedrun_activities.patch`(18개 파일, 307줄 추가·7줄 삭제: 서비스·DTO·스펙 이름표·OpenAPI·화면 타입·화면·번역 8개·시험). patch 48개. 작업 트리 HEAD `62cef1b0f0`, tree `cd88de88…`. `package_check.sh e16e6f002 62cef1b0f0`: 48개 적용, 같은 tree, 빌드, 서비스(49.3초)·HTTP(12.2초) 시험 통과. `ao.exe` 다시 빌드(12-15 12:04) |
| 실제 daemon(`ao.exe` 12-15 12:04, pid 21752) | 계획 승인 없이 `register`·`create -Plan smoke`만(기준선 검증은 승인 전에 돈다). Run `run-e84d37f3f9dd`: 생성 61ms 뒤부터 2,549ms까지 15ms 간격으로 읽은 80번 모두 상세 `activities`가 `{"kind":"baseline","started":…}` 하나, 목록 줄 `activities`가 `baseline`. 그 뒤 둘 다 빔. 기준선은 통과로 기록됨(2,317ms). 취소 뒤 `cancelled`, activities 0. daemon은 멈춤 |
| 하지 않은 것 | 화면을 실제 daemon에 붙여 보는 것(개발 서버 origin 허용 = 사용자에게 묻는다), 실제 앱(Electron), worker·리뷰어가 도는 실제 Run(계획 승인 = 구독 사용), 후보·통합·최종 검증과 리뷰의 실제 daemon 확인(같은 장부·같은 코드 경로) |

진척: 값은 그대로(구현자 판단: 이 표시는 `progress.md`의 B06·B10 "남은 것"에 없던 HANDOFF의 후속 항목이다). 수용 시험도 그대로(85%).

### 6.76 관리 실행 변경 스트림(SSE) b59 (2026-12-15, 새 PC)

결정은 CL-132. 서비스 안의 허브가 사실 기록과 백그라운드 검증·리뷰의 시작·끝을 모아 `GET /api/v1/managed-run-events`로 "이 Run이 움직였다"는 신호(`runId`, `projectId`, `seq`)만 보낸다. 화면은 셸에서 한 번 구독하고 신호마다 그 Run의 조회를 다시 읽는다. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 2~6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(`Deps.ChecksStarted`, 같은 끝 시험 2개를 넓힘) | 통과. 백그라운드 검증·리뷰마다 시작 신호 한 번(끝 신호와 같은 수), 그 순간 `Activities`에 이미 나옴. Step 안 방식에서는 0번 |
| 엔진, 두 방식 | `go vet ./...` 깨끗. `engine` 패키지 전체: Step 안 방식 통과(426.8초), `MANAGEDRUN_ASYNC_CHECKS=1`(daemon의 방식) 통과(374.1초). CPU 6 예약. 다른 패키지는 바뀌지 않아 다시 돌리지 않았다 |
| AO 서비스 시험(새 1개 `TestWatchHearsOfRunChanges`) | 통과. 로컬 구독은 두 프로젝트의 두 Run을 Run마다 한 번, 그 Run의 마지막 사실 seq로 받음 / 원격 구독은 허가된 프로젝트의 Run만 / 허가 없는 원격 호출자는 구독 거부 / 허가를 끄면 다음 전달에서 오류(스트림 끝) / 받은 것은 다시 오지 않음 / 끝난 구독은 허브에서 빠짐. 서비스 패키지 전체 통과(49.2초) |
| 컨트롤러 시험(새 2개) | 통과. 스트림이 `: watching managed runs` 뒤 Run마다 `event: managed_run`과 `data: {"runId","projectId","seq"}`(seq 없으면 생략)를 보냄, 권한을 잃으면 스트림이 끝남 / 서비스가 거부하면 스트림 대신 403, LAN 호출자는 원격으로 표시됨. `httpd`·`apispec`·`specgen` 통과. `controllers` 패키지 전체는 알려진 무관 실패 4개(`TestListDirsRejectsRelativeAndMissingPaths`, `TestBridgeStatusConcurrentSecurePairing`, `TestArtifactFileRouteServesOnlyRegularFilesInsideTheDirectory`, `TestProjectsAPI_Clone`: HANDOFF 6절의 "httpd/controllers 4개")만 실패 |
| 화면 | typecheck 통과. 새 시험 2개(`useManagedRunEvents.test.tsx`: 스트림 주소, 열릴 때 관리 실행 조회 전체 무효화, 이벤트마다 목록·host·그 Run 무효화, 읽을 수 없는 이벤트는 목록·host만 / 연결 중 오류는 브라우저에 맡기고 닫힌 스트림만 5초 뒤 다시, 화면을 떠나면 닫고 다시 열지 않음). 셸 시험 2개 파일을 포함한 관련 9개 파일 316개 통과 |
| 변이 확인(3건) | 모두 시험이 잡음: 서비스가 사실 저장소를 감싸지 않음(신호 없음, 60초 뒤 실패), 원격 호출자 걸러내기 제거(허가 밖 Run이 감), 화면이 그 Run을 다시 읽지 않음. 되돌린 파일의 해시가 원래와 같음 |
| patch | `b59_managedrun_change_stream.patch`(16개 파일, 809줄 추가·8줄 삭제: 서비스 허브와 시험, 스트림 경로와 시험, DTO·스펙·OpenAPI·화면 타입, 화면 hook과 시험, 알림 컴포넌트). patch 49개. 작업 트리 HEAD `421586a157`, tree `b6cb6390…`. `package_check.sh e16e6f002 421586a157`: 49개 적용, 같은 tree, 빌드, 서비스(49.4초)·HTTP(6.9초) 시험 통과. `ao.exe` 다시 빌드(12-15 12:41) |
| 실제 daemon(`ao.exe` 12-15 12:41, pid 16416) | 계획 승인 없이 `create -Plan smoke`와 `cancel`만. 스트림을 열어 두고 줄마다 시각을 남김. Run `run-daef598c08ca`: 생성 명령 0.34초 뒤 `seq 5`·`seq 6`(생성 사실), 0.40초 뒤 seq 없는 신호(기준선 시작), 1.66초 뒤 seq 없는 신호(기준선 끝), 1.71초 뒤 `seq 7`(기준선 기록, 통과), 취소 명령 0.03초 뒤 `seq 8`. daemon은 멈춤 |
| 하지 않은 것 | 화면을 실제 daemon에 붙여 보는 것(개발 서버 origin 허용 = 사용자에게 묻는다), 실제 앱(Electron)에서 알림이 바로 뜨는 것, LAN listener를 켠 원격 구독(원격 활성화는 P0 밖), 계획 요청(B18)의 상태 변화와 host 대기 변화를 스트림에 싣는 것 |

진척: B16 94 → 96(구현자 판단: B16의 "남은 것" 첫째인 관리 실행 SSE가 시험과 실제 daemon 근거로 끝났다. 실제 앱의 알림, AO 알림 창의 이력, 계획 요청의 질문 알림은 남음). Σ 3012 → 3014, 94.13 → 94.19%. 수용 시험은 그대로(85%).

### 6.77 계획 요청·host 대기의 스트림과 질문 알림 b60 (2026-12-15, 새 PC)

결정은 CL-133. 엔진의 새 hook `Deps.WaitsChanged`가 Run의 host 대기가 생기거나 끝나거나 이유가 바뀔 때 AO 허브에 알리고, 허브의 항목은 종류(`run`·`plan`)를 갖는다. 계획 요청은 상태가 바뀔 때마다 `managed_run_plan` 이벤트로 나간다. 화면은 셸에서 계획 요청 목록도 읽어 질문이 새로 열리면 OS 알림을 한 번 내고, 사이드바의 수에 넣는다. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 2~6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 2개 `TestWaitsChangedTellsTheHost`·`TestHostWaitsShowTheBaselineBeforeApproval`, `TestHostWaitsShowRunLimits` 넓힘) | 통과(두 방식 모두). 기준선 검증의 대기가 생길 때 한 번 / 같은 이유로 세 번 더 물어도, 상세만 바뀌어도 없음 / 이유가 바뀌면 한 번 / 기준선이 들어가 대기가 끝나고 시작이 거부되어 새 대기가 생기면 각각 한 번(더 물어도 그대로) / 모두 들어가 시작 대기가 끝나면 한 번, 그 뒤 일에서는 없음(모두 5번, 모두 그 Run) / Run 자신의 한도로 건너뛴 태스크의 대기(scope `run`)도 알림 / 계획 승인을 기다리는 Run의 기준선 대기가 `HostWaits`에 나오고 기준선 뒤에는 없음(CL-133 7번) |
| 엔진, 두 방식 | `go vet ./...` 깨끗. `engine` 패키지 전체: 고치기 전 Step 안 방식 통과(430.7초)·`MANAGEDRUN_ASYNC_CHECKS=1` 통과(411.7초), `waitCurrent` 고침 뒤 다시 Step 안 방식 통과(371.6초)·`MANAGEDRUN_ASYNC_CHECKS=1` 통과(374.5초). CPU 6 예약. 다른 패키지는 바뀌지 않아 다시 돌리지 않았다 |
| AO 서비스 시험(새 2개, 1개 넓힘) | 통과. `TestWatchHearsOfPlanRequests`: 계획 요청이 들어올 때(에이전트가 아직 계획 중), 에이전트가 질문할 때, 답할 때, 계획이 Run이 될 때마다 신호(에이전트를 붙잡아 두어 하나씩 확인), 그 Run의 사실 신호도 옴, 원격 구독(허가 `oth`)에는 `mer`의 요청이 가지 않음. `TestWatchHearsOfHostWaits`: 메모리가 하한 아래인 host에서 기준선 대기(`host_memory`)가 보인 뒤 조용해지고, 메모리를 알 수 없게 바꾸면(`on_unknown` 대기) 이유가 `host_memory_unknown`으로 바뀌며 사실 없이 그 Run의 신호가 옴. `TestWatchHearsOfRunChanges`는 새 항목 형식으로. 서비스 패키지 전체 통과(50.5초) |
| 컨트롤러 시험(1개 넓힘) | 통과. Run은 `event: managed_run`(b59 그대로), 계획 요청은 `event: managed_run_plan`과 `data: {"planId","projectId"}`, 모르는 종류는 보내지 않음. `httpd`·`apispec`·`specgen` 통과(스펙: 스트림 요약에 두 이벤트, `seq`의 설명에 대기). `controllers` 패키지 전체는 알려진 무관 실패 4개만 |
| 화면 | typecheck 통과. 넓힌 시험 3개: `useManagedRunEvents`(계획 요청 이벤트는 계획 요청 목록만 무효화), `managed-run-notices`(질문 중인 요청마다 알림 하나, ID에 요청 개정, 답한 뒤의 다음 질문은 새 알림, 질문 대기 수), `ManagedRunNoticeRuntime`(앱이 켜질 때 이미 질문 중이던 것은 수에만, 새 질문은 한 번 알림·제목과 요청 이름, 다음 개정의 질문은 다시 알림, 클릭하면 그 프로젝트). 관리 실행·알림·사이드바·번역 7개 파일 240개, 셸 시험 2개 파일 78개 통과 |
| 변이 확인(7건) | 모두 시험이 잡음. 엔진: 같은 이유로 다시 물을 때마다 알림(4번, 1번이어야), 끝난 시작 대기를 알리지 않음(끝에서 4번, 5번이어야), 계획 승인 대기 단계의 Run 단위 대기를 다시 숨김(승인 전 대기가 빔) / AO: 계획 요청 신호를 내지 않음, 대기 hook을 잇지 않음(둘 다 60초 뒤 실패) / 화면: 계획 요청 이벤트를 무시, 알림 ID에서 요청 개정을 뺌(넓힌 시험 3개가 실패). 되돌린 파일의 해시가 원래와 같음 |
| patch | `b60_managedrun_plan_wait_stream.patch`(25개 파일, 520줄 추가·123줄 삭제: 서비스 허브·계획 요청과 서비스 시험, 스트림 경로와 시험, DTO·스펙·OpenAPI·화면 타입, 화면 hook·알림·사이드바 수와 시험, 번역 8개 언어 2줄씩). patch 50개. 작업 트리 HEAD `8606f4fa1d`, tree `433537fb…`. `package_check.sh e16e6f002 8606f4fa1d`: 50개 적용, 같은 tree, 빌드, 서비스(51.3초)·HTTP(7.0초) 시험 통과. 7번의 `waitCurrent` 고침은 엔진 모듈만 바뀌어 patch에 들지 않는다: AO 사본을 맞춘 뒤 서비스 패키지 전체를 다시 통과(49.7초). `ao.exe` 다시 빌드(12-15 14:57) |
| 실제 daemon | 시험 daemon의 메모리 하한(`min_available_mb`)을 잠시 900000으로 올려(설정 파일을 복사해 두고 끝에 되돌림, 해시 같음) 승인 전 기준선이 `host_memory`로 기다리게 했다. 계획 승인 없이 `create -Plan smoke`와 `cancel`만. 첫 빌드(14:54, pid 7868, Run `run-6ba918c9375e`): 생성 명령 0.49초 뒤 seq 9·10, 0.56초 뒤 seq 없는 신호(대기 시작), 그 뒤 15초 동안 신호 없음. 그런데 Run 상세의 `hostWaits`는 비고 host 상태에만 대기 1 → CL-133 7번의 고침. 고친 빌드(14:57, pid 15688, Run `run-4147df5f6dd5`): 생성 명령 0.34초 뒤 seq 12·13, 0.40초 뒤 seq 없는 신호, Run 상세에 대기(validation, `host_memory`, "never fits: estimate 2000 MB + floor 900000 MB > physical 32716 MB"). 15초 동안 게이트는 다시 물었고(본 시각이 바뀜) 사실도 신호도 없음. 취소 0.03초 뒤 seq 14, 대기 없어짐. daemon은 멈춤 |
| 하지 않은 것 | 실제 daemon에서 계획 요청의 신호와 질문 알림을 보는 것(계획 요청은 계획 에이전트를 부르므로 구독 사용 = 사용자에게 묻는다), 화면을 실제 daemon에 붙여 보는 것(origin 허용), 실제 앱(Electron)의 OS 알림 |

진척: B16 96 → 98(구현자 판단: B16의 "남은 것" 가운데 계획 요청·host 대기의 스트림과 계획 요청의 질문 알림이 시험과 실제 daemon(host 대기) 근거로 끝났다. 실제 앱의 알림, AO 알림 창의 이력·모바일 알림은 남음). Σ 3014 → 3016, 94.19 → 94.25%. 수용 시험은 그대로(85%).

### 6.78 한 Run 안의 검증 병렬 b61 (2026-12-16, 새 PC)

결정은 CL-134. 엔진 옵션 `Deps.RunValidations`로 한 Run이 백그라운드 검증을 여러 개 함께 돌리고, 검증마다 자기 pool 작업 트리(`validation/pool/<Run>`, `<Run>+2`, …)를 쓴다. 계획의 서로 다른 profile의 기준선도 함께 시작한다. AO daemon은 host의 `max_validations`를 넘기고(기본 1이면 전과 같음, 0이면 상한 없음), 활동에 검증 profile(`profileId`)을 실어 화면의 "지금 도는 일"이 Run 단위 검증의 profile을 적는다. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 4~6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 2개 `TestAsyncChecksSeveralAtATimeInARun`·`TestAsyncBaselinesOfTwoProfiles`, `TestAsyncChecksOneAtATimeInARun`은 Run당 하나로 고정) | 통과. 태스크 셋, 검사가 붙잡힌 동안: 상한 2면 후보 검증 둘만 시작(host가 허가한 검증 3 = 기준선 + 둘, 슬롯 둘), 상한 없음(-1)이면 셋 / 활동은 서로 다른 태스크의 후보 / pool 트리 `<Run>`과 `<Run>+2`(상한 없음은 `+3`까지) / 풀면 셋 모두 검증되어 적용 승인 대기, 트리 수 = 함께 돈 수 / 적용 뒤 `cleanup_run`이 트리마다 한 줄로 모두 지움. 기준선: 두 profile(`native`, `wide`)의 계획에서 상한 1이면 하나, 2면 둘이 함께 시작하고 활동이 각 profile을 적음(계획 순서대로), 풀면 기준선 둘 |
| `validate` 시험(새 1개 `TestRunPooledWorkspaces`) | 통과. `Request.Pool` 3이면 `<Run>+3`, `Pools`는 그 Run의 것만 번호 순서로(`r1.2`·`r1+1`·`r1+02`·`r1+x`·`r10`·`r1+2+2`는 아님, Run `r1.2`의 트리는 Run `r1.2`의 것), `RemovePool`이 하나만 지움 |
| 엔진, 세 방식 | `go vet` 깨끗. 다른 패키지 통과. `engine` 패키지 전체: Step 안 방식 통과(431.7초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(392.4초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(407.1초). CPU 6 예약. 다만 셋째 방식은 보통의 시나리오에서 검증이 겹치는 일이 드물다: 태스크 둘의 계획을 그 방식으로 5번 돌려 보니 5번 모두 함께 돈 검증은 하나였다(검증이 빨리 끝남). 그 방식은 "옵션을 켜도 같은 끝에 닿는다"의 근거이고, 겹침 자체는 위의 새 시험이 근거다 |
| AO 서비스 시험(새 1개 `TestServiceValidatesTheTasksOfARunTogether`, `TestHostConfigCheck` 넓힘) | 통과. host `max_validations` 2에서 태스크 둘의 후보 검증이 함께 돎(Run 상세의 활동에 T01·T02, 둘 다 profile `wait`, host 상태 2/2), pool 트리 `<Run>`과 `<Run>+2`에 작업 트리, 풀면 적용 승인 대기. 그 앞의 승인 전 단계에서 두 profile의 기준선도 함께 돌았다(처음 쓴 시험이 그것을 후보로 잘못 셌다). 설정 매핑: 1 → 1, 3 → 3, 0(상한 없음) → -1, 기본 1. 시험 worker는 태스크 이름의 파일을 쓴다(T01은 그대로 `src/t01.txt`). 서비스 패키지 전체 통과(56.2초) |
| 컨트롤러·스펙 | 새 시험 `TestRunResponseActivitiesNameTheProfile` 통과(검증은 `profileId`, 리뷰는 태스크만). `httpd`·`apispec`·`specgen` 통과(스펙 다시 생성: `ManagedRunActivity.profileId`). `controllers` 패키지 전체는 알려진 무관 실패 4개만 |
| 화면 | typecheck 통과. 새 시험 1개: Run 단위 검증 둘은 각자의 profile(`native`, `wide`)을, 태스크의 검증은 태스크만 적음. 관리 실행·알림·사이드바·번역 8개 파일 243개 통과 |
| 변이 확인(10건) | 모두 시험이 잡음. 엔진: Run 상한을 무시하고 하나씩(후보 둘이 시작되지 않아 시간 초과), pool을 하나만 씀(트리가 `<Run>`뿐), 기준선이 첫 profile에서 멈춤(둘째가 시작되지 않음), 정리가 첫 트리만 지움, 활동에 profile 없음 / `validate`: 구분자 `.`(Run `r1.2`의 트리가 `r1`의 것으로 읽힘) / AO: `RunValidations`를 잇지 않음(후보 하나만, 120초 뒤 실패), 상한 없음(0)을 하나로 / 컨트롤러: 응답에 profile 없음 / 화면: Run 단위 검증에 profile을 적지 않음. 되돌린 파일의 해시가 원래와 같고 AO 사본도 같음. 엔진 넷은 실패 이유를 다시 돌려 확인(시험이 붙잡은 검사가 지운 임시 폴더의 로그를 쥐고 있어 실패 끝에 정리 경고가 함께 나온다: 실패할 때만) |
| patch | `b61_managedrun_run_validations.patch`(12개 파일, 196줄 추가·10줄 삭제: 서비스 연결과 설정 설명·서비스 시험, DTO·응답·컨트롤러 시험, 스펙·화면 타입, 화면의 "지금 도는 일"과 시험). patch 51개. 작업 트리 HEAD `bd67a9aeea`, tree `b41a33da…`. `package_check.sh e16e6f002 bd67a9aeea`: 51개 적용, 같은 tree, 빌드, 서비스(48.8초)·HTTP(6.9초) 시험 통과. 엔진 모듈(`Deps.RunValidations`, pool 번호, 기준선, `Activity.Profile`)은 patch에 들지 않고 AO 사본으로 간다(맞춘 뒤 같음) |
| 실제 daemon | `ao.exe` 다시 빌드(12-16 09:59). 시험 daemon의 `host.max_validations`를 잠시 2로(설정 파일을 복사해 두고 끝에 되돌림, 해시 같음). 계획 승인 없이 smoke 계획의 통합·최종 profile을 `pytest-policy`로 바꾼 Run `run-7818e9cb6fca`를 API로 만들고 30 ms마다 읽음: 생성 83 ms 뒤 활동 `baseline/pytest`·host 1/2, 126 ms 뒤 `baseline/pytest-policy`가 더해져 활동 둘·host 2/2(시작 시각 64 ms 차이). 2.2초 뒤 기준선 둘 기록(둘 다 통과: `pytest`의 unit 1643 ms, `pytest-policy`의 unit 1570 ms + policy 61 ms). 취소 뒤 활동 없음. daemon은 멈춤 |
| 하지 않은 것 | worker가 도는 실제 Run에서 후보 검증 둘이 겹치는 것(계획 승인 = 구독 사용), 화면을 실제 daemon에 붙여 보는 것(origin 허용), pool 트리 여러 개의 디스크·메모리 측정 |

진척: B06 97 → 98(구현자 판단: B06의 "남은 것" 가운데 한 Run 안의 검증 병렬이 시험과 실제 daemon(기준선 둘) 근거로 끝났다. 실제 Run의 후보 검증 겹침은 남음). Σ 3016 → 3018, 94.25 → 94.31%, M2 96 → 97. 수용 시험은 그대로(85%).

### 6.79 통합 검증 중에 태스크가 나아감, F21, 작업 트리 경합 b62 (2026-12-16, 새 PC)

결정은 CL-135. 통합 검증이 백그라운드로 도는 동안 Step은 일하는 태스크만 채택까지 나아가게 하고(통합·라우팅·다시 열기·예약·최종화는 결과를 기다림), 재구성 뒤 새 최종 패키지가 앞의 적용 실패의 대기 사유를 지운다(F21). 새 시험이 b61의 경합 둘을 찾았다: 함께 도는 검증이 Run 폴더를 지우고 만드는 순서, 같은 저장소의 git 작업 트리 명령이 서로의 반쯤 쓴 관리 폴더를 읽고 죽는 것. 둘 다 고쳤다(`validate`의 Run 폴더 잠금, `gitx.LockWorktrees`와 다시 하기, AO 세션 어댑터의 생성·끝내기도 그 잠금 안에서: patch b62). 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 4~6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 1개 `TestAsyncTasksGoOnWhileTheIntegrationIsValidated`, `TestE2EStaleApplyTarget` 넓힘) | 통과. T01의 통합 검증이 붙잡힌 동안: T02의 turn이 끝나 후보 검증·리뷰·채택까지(후보 검증 2·리뷰 2), 매니페스트는 버전 1·검증 0 그대로, T01이 비운 worker 자리를 기다리는 T03은 다섯 번 더 걸어도 예약되지 않음 / 풀면 세 태스크 모두 통합되어 적용 승인 대기(매니페스트 3). F21: 대상 이동으로 적용이 거부된 직후 대기 사유는 "apply_failed: …", 재구성으로 새 패키지가 나온 뒤에는 비고(`apply_failed`도 빔) 안내는 `rebased` 그대로 |
| 찾은 경합 1: Run 폴더 | 위 새 시험이 백그라운드 방식(`MANAGEDRUN_ASYNC_CHECKS=1`)의 패키지 전체에서 "both baselines"에 90초 걸려 실패. 혼자 8번에 1번 재현, 원장에 Run 보류 "baseline validation failed": `mkdir …\validation\tmp\run-001\val-003: The system cannot find the path specified`(빠른 `native` 기준선이 끝나며 빈 `tmp/<Run>`을 지운 순간 `wide` 기준선이 그 안에 임시 폴더를 만들던 중). 고친 뒤 새 시험 `TestRunDirIsNotRemovedUnderAValidationMakingItsOwn`(고루틴 4개가 같은 Run 폴더에 1500번씩 만들고 지움) 통과, 잠금을 빼면 2~4번째에 같은 오류로 실패 |
| 찾은 경합 2: git 작업 트리 | 새 시험 `TestRunValidationsOfARunAtOnce`(한 Run의 일회용 작업 트리 검증 48개를 고루틴 6개로)가 고치기 전 3번 중 1번, 이어 20번 중 적어도 3번 실패: `git worktree add … exit 128 … fatal: failed to read .git/worktrees/v5-0/commondir`. `gitx`의 저장소별 차례 뒤 15번 모두 통과. 새 시험 `gitx` 2개: 한 저장소의 더하기·지우기·나열이 겹치지 않음(저장소마다 한꺼번에 최대 1, 저장소끼리는 기다리지 않음), `LockWorktrees`를 쥔 동안 나열이 기다림 / 다른 git의 관리 폴더에서 죽은 명령은 다시 함(더하기 3번째에 성공, 지우기·나열 2번째), 다른 실패는 다시 하지 않음, 폴더에 무언가 생긴 더하기는 다시 하지 않음, 최대 5번 |
| AO 세션 어댑터(새 1개 `TestCreateAndRemoveTakeTheWorktreeTurn`) | 통과. 세션 생성(`Spawn`)과 끝내기(`Kill`) 동안 저장소의 작업 트리 차례가 잡혀 있고 끝나면 풀림. 어댑터 패키지 전체 통과(16.7초) |
| 엔진, 세 방식 | 고친 뒤: 다른 패키지 통과, `engine` 패키지 전체 Step 안 방식 통과(383.3초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(418.7초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(421.2초). 그 앞 고치기 전 실행은 Step 안 통과(415.1초)·세 개 방식 통과(388.3초)·백그라운드 방식만 새 시험 실패. 고친 뒤 새 시험과 b61의 병렬 시험 둘을 백그라운드 방식으로 20번씩 통과(337초). `go vet ./...`·gofmt 깨끗. CPU 4~6 예약 |
| AO 서비스 | 엔진 사본을 맞춘 뒤 서비스 패키지 전체 통과(48.0초) |
| 변이 확인(8건) | 모두 시험이 잡음. Step: 통합 검증에서 다시 멈춤(T02가 채택되지 않아 시간 초과), 창에서 예약함(T03이 나아가 후보 검증·리뷰가 3), 창에서 통합함(T02가 채택 상태를 거치지 않아 시간 초과) / F21: 새 패키지가 실패를 지우지 않음 / `gitx`: 차례 없음(저장소마다 6개 겹침), 다시 하지 않음 / `validate`: Run 폴더 만들기에 잠금 없음(처음에는 일회용 작업 트리 시험으로 잡히지 않아 직접 겨누는 시험을 더함) / AO: 생성에 차례 없음. 되돌린 파일의 해시가 원래와 같고 AO 사본도 같음 |
| patch | `b62_managedrun_worktree_turn.patch`(2개 파일, 77줄 추가·1줄 삭제: 세션 어댑터와 시험). patch 52개. 작업 트리 HEAD `637364d554`, tree `40e9799f…`. `package_check.sh e16e6f002 637364d554`: 52개 적용, 같은 tree, 빌드, 서비스(47.5초)·HTTP(6.9초) 시험 통과. Step 순서·F21·`validate`·`gitx`는 엔진 모듈이라 patch에 들지 않고 AO 사본으로 간다 |
| 실제 daemon | `ao.exe` 다시 빌드(12-16 11:56, b62까지). 6.78과 같게 `max_validations`를 잠시 2로(되돌림, 해시 같음) 두 profile의 기준선이 일회용 작업 트리를 동시에 만드는 Run `run-db52da38b927`: 54 ms 간격으로 함께 돌고(host 2/2), 둘 다 통과(1634 ms, 1657 ms), 취소 뒤 활동 없음. 그 Run의 `validation/ws`·`tmp` 아래 폴더와 대상 저장소의 남은 작업 트리 없음. daemon은 멈춤 |
| 하지 않은 것 | worker가 도는 실제 Run에서 통합 검증 중의 진행을 보는 것(계획 승인 = 구독 사용), F21의 실제 daemon 확인(적용 승인), AO가 관리 밖 세션의 작업 트리를 더할 때의 경합(AO의 git은 잠금을 모름) |

진척: 값은 그대로(구현자 판단: 통합 검증 중의 진행은 b61이 "남은 것"에 더한 항목이고, F21과 두 경합은 결함 고침이다). 수용 시험도 그대로(85%).

### 6.80 계획 에이전트가 실행 중 Run의 새 계획 버전을 만듦 b63 (2026-12-16, 새 PC)

결정은 CL-136. 승인되어 일하는 Run에 의견을 주면 계획 에이전트가 그 Run의 새 계획 버전을 만들고 서비스가 이행 제안(미리보기와 함께)으로 보낸다. 엔진 `DraftPlan`의 이행 모드: Run의 기준·설정·한도를 지키고, 에이전트는 Run의 통합 결과를 읽고, brief에 태스크마다 어디까지 왔는지와 이행 규칙. 질문의 답은 의견으로 붙고 요청 개정은 그대로. 화면의 계획 구역에 "새 계획 버전 요청". 구독 사용 없음(가짜 계획 에이전트). 무거운 실행은 작업공간 자원 예약(CPU 4~6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 1개 `TestDraftPlanForAWorkingRun`) | 통과. 초안으로 만든 Run을 적용 승인 대기까지(T01 통합) 보낸 뒤 대상에 소유자 commit, 같은 요청으로 의견과 함께 다시 초안: brief에 "The run already works", tip commit, "- T01: integrated", "Files at commit <tip>"과 `src/t01.txt`(통합 결과), 의견, resources 규칙 / 에이전트가 resources를 넣어도 새 버전의 resources는 효력 계획의 것(없음), 기준은 대상이 움직였어도 Run의 기준 / `ProposePlan`이 이행 제안으로 받고 미리보기가 T01 승계·T02 신규, 승인 가능. 다른 초안 시험 7개 그대로 통과 |
| 엔진, 세 방식 | `go vet ./...`·gofmt 깨끗. 다른 패키지 통과. `engine` 패키지 전체: Step 안 방식 통과(413.6초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(529.6초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(406.7초). CPU 6 예약 |
| AO 서비스 시험(새 1개 `TestServicePlansANewVersionOfAWorkingRun`) | 통과(3번 연속도). 계획 요청으로 만든 Run을 승인해 적용 승인 대기까지, 그 Run에 의견으로 새 버전 요청: 에이전트가 질문 → brief에 "The run already works"·"- T01: integrated"·의견 → 답하면 요청 개정 1 그대로, 다음 brief에 "Answers to your questions"·답·"(revision 1)", 회차마다 증거 폴더(`ask-v2.r1.v1`, `.v2`) → Run에 이행 제안(T01 승계·T02 신규, 승인 가능) → 이행 승인 → 효력 계획이 새 버전, T01 그대로 통합·T02 통합되어 다시 적용 승인 대기 → 취소된 Run에는 `MANAGED_RUN_PRECONDITION`. 서비스 패키지 전체 통과(60.9초), 어댑터(19.2초)·`httpd`(7.1초)·`apispec`·`specgen` 통과(스펙 다시 생성: `runId` 설명). `controllers` 패키지 전체는 알려진 무관 실패 4개만 |
| 화면 | typecheck 통과. 새 시험 2개: 승인되어 일하는 Run의 계획 구역에 "Ask for a new plan version"과 안내(승인 전 문구는 없음), 보내면 `POST /managed-run-plans`에 `{projectId, runId, feedback, request}`, 보낸 뒤 안내 / 적용이 승인된 Run에는 없음. 규칙(`canAskForPlanVersion`): 승인되어 일하는 단계와 제안 중인 버전은 됨, 승인 전·적용 승인 뒤·적용 중·적용됨·취소됨·효과 판정 대기·승인된 이행 중은 안 됨. 관리 실행·알림·사이드바·번역 9개 파일 246개 통과 |
| 변이 확인(8건) | 모두 시험이 잡음. 엔진: 이행 모드를 끔(brief에 진행 절과 tip 없음), 에이전트의 resources를 둠(새 버전이 승인 불가), tip 대신 기준을 읽음(파일 목록에 통합 결과 없음), brief에 진행 절을 쓰지 않음 / AO: 답이 요청 개정을 올림(개정 2), 취소된 Run도 받음, 초안 ID에 회차 없음(회차별 증거 폴더 없음) / 화면: 승인 전에만 요청 칸. 되돌린 파일의 해시가 원래와 같고 AO 사본도 같음 |
| patch | `b63_managedrun_plan_version_agent.patch`(17개 파일, 274줄 추가·23줄 삭제: 계획 서비스와 시험, DTO 설명·스펙·화면 타입, 화면·규칙과 시험, 번역 8개 언어 4줄씩). patch 53개. 작업 트리 HEAD `720983493`, tree `82ce3ce5…`. `package_check.sh e16e6f002 720983493`: 53개 적용, 같은 tree, 빌드, 서비스(63.7초)·HTTP(7.1초) 시험 통과. `ao.exe` 다시 빌드(12-16 13:02, b63까지). 엔진의 이행 모드 초안과 brief는 엔진 모듈이라 patch에 들지 않고 AO 사본으로 간다(맞춘 뒤 같음) |
| 실제 daemon | 보지 않았다. 새 버전 요청은 계획 에이전트를 부르고(구독 사용), 거부 경로도 조건 하나만 틀려도 에이전트를 부르게 되므로 사용자에게 묻지 않고 돌리지 않았다 |
| 하지 않은 것 | 실제 계획 에이전트로 만드는 새 버전과 그 이행 승인(구독 사용), daemon 재시작 뒤 계획 요청을 잃은 Run의 새 버전 요청(요청 본문이 없음), 승인 전 Run의 재계획에서 답이 요청 개정을 올리는 문제(범위 밖) |

진척: B09 97 → 98(구현자 판단: "남은 것"의 "계획 에이전트가 이행안을 만드는 경로"가 시험 근거로 끝남, 실제 에이전트는 남음), B10 97 → 98("화면에서 새 버전 제안"이 시험 근거로 끝남). Σ 3018 → 3024, 94.31 → 94.50%, M3 97 → 98, M4 88 → 89. 수용 시험은 그대로(85%).

### 6.81 승인 전 재계획에서 질문에 답하면 Run도 그 요청 개정으로 b64 (2026-12-16, 새 PC)

결정은 CL-137. CL-136이 남긴 결함을 고쳤다. 승인 전 Run의 재계획에서 계획 에이전트의 질문에 답하면 요청 개정이 오르는데 Run은 옛 개정에 머물러, 새 계획이 승인될 수 없었다. 엔진 `ProposePlanCmd.RequestReason`(`request_reason`)이 있으면 승인 전 Run에 새 개정의 계획을 낼 때 `RequestRevised`와 `PlanProposed`를 한 명령으로 남긴다. 승인된 Run에는 거부한다. AO 계획 서비스는 답으로 개정이 오른 승인 전 재계획에만 이 이유를 붙인다. 구독 사용 없음(가짜 계획 에이전트). 무거운 실행은 작업공간 자원 예약(CPU 3~4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 1개 `TestProposePlanRevisesTheRequest`) | 통과. 개정 1의 Run에 개정 2의 계획: 이유 없이 내면 기록되지만 승인 불가, `RequestRevised` 없음 / 이유와 함께 내면 `RequestRevised`(개정 2, 그 이유, 같은 명령 ID, 계획 사실보다 앞)와 승인 가능한 계획 / 같은 명령 다시 보내면 같은 사실, 개정 사실은 하나 / Run은 계획 승인 대기, 요청 개정 2, 계획 개정 2 / 예산을 더한 뒤 이유와 함께 옛 개정 1의 계획을 내면 Run은 개정 2에 남고 계획은 승인 불가 / 개정 2의 계획 다시: 승인 가능, 개정 사실 그대로 하나 / 승인해 적용 승인 대기까지 / 승인된 Run에 이유와 함께 개정 3의 버전을 내면 `ErrInvalidCommand`, 개정 2 그대로. 다른 `TestProposePlan*`·`TestApprovePlan*`·`TestDraftPlan*` 그대로 통과 |
| 엔진, 세 방식 | `go vet ./...`·gofmt 깨끗. 다른 패키지 통과. `engine` 패키지 전체: Step 안 방식 통과(480.1초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(482.8초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(402.8초). CPU 4 예약 |
| AO 서비스 시험(`TestServicePlanRepairsAsksAndRevises`에 더함) | 통과. 앞의 재계획(개정 2) 뒤 같은 Run에 의견으로 다시 요청: 에이전트가 질문 → 답하면 요청 개정 3, 다음 brief에 답과 "(revision 3)" → 계획 요청이 Run을 만든 상태, 승인 가능 → Run은 계획 승인 대기, 요청 개정 3, 계획 개정 3, 승인 가능 → 원장의 `RequestRevised` 이유에 계획 요청 ID → 그 개정으로 계획 승인 성공. 다른 계획 서비스 시험 통과. `apispec`·`specgen` 통과(스펙 다시 생성: 답변 요청 `answers`의 설명). `controllers` 패키지 전체는 알려진 무관 실패 4개만 |
| 화면 | typecheck 통과. 재계획 시험을 넓힘: 그 Run의 계획 요청이 셋(새것부터: 실패한 개정 3, 계획을 만든 개정 2(답 포함), 계획을 만든 개정 1)일 때 보내는 요청 본문이 개정 2의 것. 훅의 설명 주석을 제 함수 위로 옮김. 관리 실행 화면과 새 계획 버전 규칙 2개 파일 55개 통과 |
| 변이 확인(6건) | 모두 시험이 잡음. 엔진: 개정 사실을 남기지 않음(개정 없음), 계획을 Run의 개정으로 검사(승인 불가), 이유 없이도 개정을 올림(이유 없는 계획이 승인 가능), 승인된 Run의 이유 거부를 뺌(이행 제안이 기록됨. 시험의 계획 회차 예산을 넉넉히 해 예산 거부로 가려지지 않게 함) / AO: 답해도 이유를 붙이지 않음(Run이 초안 단계에 남음) / 화면: 가장 오래된 계획 요청을 고름(옛 요청 본문). 되돌린 파일의 해시가 원래와 같고 AO 사본도 같음 |
| patch | `b64_managedrun_plan_answers_revision.patch`(8개 파일, 90줄 추가·11줄 삭제: 계획 서비스와 시험, DTO 설명·스펙·화면 타입, 화면 주석·시험, 훅 주석). patch 54개. 작업 트리 HEAD `a66bbae672`, tree `21958281…`. `package_check.sh e16e6f002 a66bbae672`: 54개 적용, 같은 tree, 빌드, 서비스(61.5초)·HTTP(7.0초) 시험 통과. `ao.exe` 다시 빌드(12-16 14:28, b64까지). 엔진의 `request_reason`은 엔진 모듈이라 patch에 들지 않고 AO 사본으로 간다(맞춘 뒤 같음) |
| 실제 daemon | 보지 않았다. 재계획은 계획 에이전트를 부른다(구독 사용) |
| 하지 않은 것 | 실제 계획 에이전트의 질문과 답으로 재계획한 계획의 승인(구독 사용), 엔진이 개정을 남긴 뒤 계획 사실을 쓰다 일시 오류가 나는 경로(CL-137 남긴 것) |

진척: 값 그대로(CL-136이 남긴 결함의 수정). Σ 3024, 94.50%. 수용 시험 그대로(85%).

### 6.82 답을 기다리는 worker 요청을 Run에 보임 b65 (2026-12-16, 새 PC)

결정은 CL-138. B15 후속(CL-116이 남긴 것): worker의 에이전트가 turn 중에 멈추고 묻는 요청(승인·질문)은 AO 세션에만 보이고, Run 화면에는 태스크가 "구현 중"으로만 남았다. AO 서비스가 Run의 단계마다 열린 turn(또는 미룬 수정)의 세션에서 기다리는 요청을 관측해 Run 상세의 `workerWaits`와 목록의 `workerWaits`(수)로 내고, 바뀌면 변경 스트림에 알린다. 사실·결정이 아니고 답은 AO 세션에서 한다. 엔진은 바뀌지 않았다. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 3~4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| AO 서비스 시험(새 2개) | `TestPendingRequests`: 기다리는 `approval`·`user_input`만, 끝난 승인·실패한 승인·기다리는 명령 활동은 뺌, 요청 ID가 없으면 활동 ID, 요약은 한 줄로 줄이고 200자에서 자름, 물은 시각. 끝 페이지에 하나도 없으면 ID·종류 없는 요청 하나. `TestRunShowsWorkerRequestsThatWaitForTheOwner`(turn을 기다리지 않고 보는 worker, 세션별 요청을 시험이 정함): 계획 승인 전에는 어느 세션도 묻지 않음 → turn이 열리면 그 attempt의 세션을 물음, 요청 없으면 빈 목록 → 요청이 생기면 Run 상세에 태스크·attempt·세션·종류·요청 ID·요약·시각, 결정 목록은 비어 있음, Run 목록의 수 1, 변경 스트림이 그 Run을 알림 → 세션 읽기가 실패하는 동안(세 번 이상 물음) 앞에서 본 것 그대로 → 답하면 빈 목록, 스트림 알림, 목록의 수 0 → turn이 끝나면(적용 승인 대기) 그 세션을 더 묻지 않고 목록은 비어 있음. 세 번 되풀이 통과(각 2.5초). 다른 `TestWorkerApprovals`·`TestUnmanagedSince*` 그대로 통과(요약 함수를 함께 씀) |
| daemon 연결 시험(새 1개, 실제 SQLite) | `TestManagedRunSessionRequestsReadsWaitingRequestsFromTheStore`: 대화 없는 세션은 없음 → 요청 없는 대화는 없음 → 끝난 명령 하나와 기다리는 승인·질문 → 둘(순서, 종류, 요약, 시각) → 승인에 답하면 질문 하나 → 질문이 끝나면(실패 처리) 없음. 기존 `TestManagedRunSessionApprovalsReadsAnsweredRequestsFromTheStore` 통과 |
| API 시험(새 1개) | `TestRunResponseWorkerWaits`: Run 응답에 태스크·attempt·세션·요청 ID, 시각 없는 요청은 JSON에 `since`가 없음(0001-01-01을 보내지 않음), 요청 없는 Run은 빈 목록. 스펙 다시 생성(`ManagedRunWorkerWait`, 목록의 `workerWaits`), 화면 타입 다시 생성 |
| AO 패키지 | `internal/httpd`, `apispec`, `specgen`, `envelope` 통과. `httpd/controllers`는 알려진 무관 실패 4개만(`TestListDirsRejectsRelativeAndMissingPaths`, `TestBridgeStatusConcurrentSecurePairing`, `TestArtifactFileRouteServesOnlyRegularFilesInsideTheDirectory`, `TestProjectsAPI_Clone`). `internal/daemon`은 하나 실패: `TestStabilizeWorkingDirectoryChdirsToDataDir`(혼자 돌려도 실패, "TempDir RemoveAll cleanup: … being used by another process"). AO 원본 시험이고 patch가 그 파일을 바꾸지 않는다: 시험이 작업 폴더를 임시 폴더 안으로 옮긴 채, 나중에 등록한 임시 폴더 지우기가 먼저 돌아 Windows가 지우기를 거부한다(되돌리기는 그 뒤). 이 변경과 무관, 이번에 처음 적음. `go vet`(서비스·daemon·controllers)과 gofmt 깨끗 |
| 화면 | typecheck 통과. 새 시험 1개: 목록 줄에 "Worker requests waiting for you: 2"(요청 없는 Run에는 없음), 상세의 "Workers waiting for your answer" 구역에 요청 둘(태스크, "Approval" 배지, 요약, 물은 시각 / 종류 없는 요청은 "Request", 시각 없음), 버튼은 "Open session" 둘뿐, 누르면 그 Run의 프로젝트와 세션으로 이동, 명령은 보내지 않음. 관리 실행 화면·알림·스트림·새 계획 버전·세션 이동·번역 시험 8개 파일 90개 통과. 번역 8개 언어에 키 9개 |
| 변이 확인(11건) | 10건을 시험이 잡음. 서비스: 닫힌 turn의 세션도 물음(그 뒤로 12번 더 물음), 변경을 알리지 않음(스트림이 듣지 못함), 읽기 실패에 목록을 비움, 목록의 수를 뺌 / 요청 고르기: 질문(`user_input`)을 뺌(단위 시험과 daemon 시험 둘 다) / API: 시각 없는 요청에 0 시각을 보냄 / 화면: attempt로 이동(세션 대신), 목록 줄의 수를 숨김, 시각 없는 요청에 시각. 남은 1건: daemon이 색인 조회를 건너뛰고 늘 끝 페이지를 읽게 함 — 끝 페이지에 없을 때 다시 하는 색인 조회가 같은 결과를 만들어 비용만 다르다(시험은 결과만 봄). 되돌린 파일의 해시가 원래와 같음 |
| patch | `b65_managedrun_worker_waits.patch`(23개 파일, 807줄 추가·20줄 삭제: 서비스 관측·시험, daemon 연결·시험, DTO·매핑·시험, 스펙, 화면 타입·화면·시험, 번역 8개). patch 55개. 작업 트리 HEAD `18fe955de7`, tree `108c73c4…`. `package_check.sh e16e6f002 18fe955de7`: 55개 적용, 같은 tree, 빌드, 서비스(64.9초)·HTTP(12.7초) 시험 통과. `ao.exe` 다시 빌드(12-16 16:40, b65까지). AO의 엔진 사본은 원본과 같음 |
| 실제 daemon | 보지 않았다. 기다리는 요청을 만드는 worker가 없다: 지금 실측의 Codex worker는 정책 `never`라 승인 요청이 오지 않고, Claude worker는 ACP 런타임이 없다 |
| 하지 않은 것 | 실제 worker의 요청이 Run에 뜨고 "세션 열기"로 답하는 것, Run 화면에서 바로 답하기(CL-138 2), 요청 활동 없이 입력을 기다리는 세션(계정 재로그인 등), 끝 페이지보다 앞의 요청의 내용 |

진척: 값 그대로(B15 후속 공백, 실제 worker로는 아직). Σ 3024, 94.50%. 수용 시험 그대로(85%).

### 6.83 통합 검증이 host 용량을 기다리는 동안에도 태스크가 나아감 (2026-12-16, 새 PC)

결정은 CL-139. B06 후속(CL-135가 남긴 것): 통합 검증이 host 게이트에 거절되면 Step이 거기서 끝나 같은 Run의 태스크가 모두 멈췄다(예약된 시작, turn 보고까지). 이제 그 Step에서 태스크 진행을 하되, 그 Run은 host에 다른 것을 묻지 않는다: 태스크의 재개·후보 검증·리뷰는 run 범위 대기 `integration_first`로 통합 검증 뒤에서 기다린다. 이 변경은 엔진만이다(AO 소스 변경 없음). 확인하다 찾은 b65 서비스 시험의 결함은 b66(시험만)으로 고쳤다. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 3~4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 2개) | `TestTasksGoOnWhileTheIntegrationWaitsForTheHost`(Step 안과 백그라운드 두 방식, 시험 게이트는 기준선만 받고 Run 수준 검증을 `host_validations`로 거절): T01이 통합되고 통합 검증이 host를 기다림 → 예약된 T02가 시작함 → T02의 turn이 끝나면 보고가 기록되고 후보가 고정됨 → T02의 검증은 host에 묻지 않고(게이트에 T02 검증 요청 0) run 범위 `integration_first` 대기 하나 → 통합은 그대로 기다림(검증된 버전 0, 보류 없음) → 백그라운드 방식: host가 받은 통합 검증이 도는 동안(검사를 붙잡음) T02는 그 Run의 검증 한도로 기다리고 `integration_first` 대기는 남지 않음 → 끝까지 가면 적용 승인 대기, 매니페스트 2, 대기 없음. `TestAWaitBehindTheIntegrationReplacesTheHostWait`: host가 거절한 T02 검증의 대기(범위 host)가 통합이 기다리는 동안 run 범위 대기 하나로 바뀌고, 통합이 받아진 뒤에는 다시 host 대기 하나 → 끝까지. 기존 `TestHostGate*`·`TestAsyncTasksGoOnWhileTheIntegrationIsValidated` 통과. 새 시험은 세 방식(기본, `MANAGEDRUN_ASYNC_CHECKS=1`, 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3`)에서 되풀이 통과 |
| 엔진 전체 | `go vet`·gofmt 깨끗. 모든 패키지 기본 방식 통과(`engine` 446.5초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(460.0초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(420.0초). CPU 4 예약 |
| 변이 확인 | 엔진 7건 모두 시험이 잡음(마지막 코드에서 다시 돌림): (1) 옛 동작: 통합이 기다리면 Step 끝(예약된 T02가 시작하지 못함), (2) 기다림 표시를 켜지 않음, (3) `admit`이 표시를 무시함, (4) 붙잡은 요청을 받아 줌(이 셋은 T02가 통합 뒤에서 기다리지 않음), (5) 통합이 받아져도 `integration_first` 대기를 지우지 않음(도는 통합 뒤에 대기가 남음), (6) run 범위 대기가 앞의 host 대기를 지우지 않음, (7) 같은 자리에서 `setOnly` 대신 `set`(둘 다 대기가 둘). 되돌린 파일의 해시가 원래와 같음. 시험이 잡지 못해 뺀 코드 둘: 통합할 것이 없을 때의 대기 지우기, host 거절이 run 범위 대기를 지우기(둘 다 다른 경로가 먼저 지워 같은 결과) |
| AO | AO 사본을 맞춤(`diff -rq` 같음). AO 소스는 바뀌지 않음. 새 엔진으로 `package_check.sh`: 처음(patch 55개, 엔진 전체 시험과 함께 돎)에 b65의 서비스 시험 `TestRunShowsWorkerRequestsThatWaitForTheOwner`가 실패(T01 보류 "implementing step failed"). 원인은 그 시험 worker: 끝난 turn을 조회할 때마다 결과를 새로 만들어, Step의 두 번째 조회(처음 `guardOpenTurns`, 그다음 turn)가 실패했다(실제 어댑터는 같은 결과를 준다). 시험 worker가 첫 결과를 기억하게 고침: `b66_managedrun_worker_waits_test_poll.patch`(시험 1개 파일, 23줄 추가·4줄 삭제). 부하에서 12번씩 돌려 고치기 전 3번 실패, 고친 뒤 0번. 다시 `package_check.sh e16e6f002 1ebd91e502`: patch 56개 적용, tree `1e71e8a5…`가 작업 트리 HEAD와 같음, 빌드, 서비스(61.7초)·HTTP(7.0초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-16 17:36) |
| 하지 않은 것 | 실제 Run에서 다른 Run의 검증이 슬롯을 쓰는 동안의 확인(worker가 도는 Run = 구독 사용), 이유에 따라 덜 막기(CL-139 남긴 것), 화면에서 이유를 사람 말로 |

진척: 값 그대로(B06 후속, CL-135처럼). Σ 3024, 94.50%. 수용 시험 그대로(85%).

### 6.84 검사는 Job에 들어간 뒤에야 돈다 (2026-12-17, 새 PC)

결정은 CL-140. B06의 남은 것(AT19, 6.39의 한계): Windows에서 검사를 시작한 직후 Job Object에 넣었으므로 그 사이에 검사가 띄운 자식은 Job 밖이었고 검사가 끝난 뒤에도 남았다. 이제 검사를 `CREATE_SUSPENDED`로 만들어 Job에 넣은 뒤 `NtResumeProcess`로 재개한다(ntdll에 없으면 스레드 스냅숏). 재개하지 못한 검사는 끝내고 `error`로 남긴다. 엔진 `validate`만(AO 소스 변경 없음, patch 없음). 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 검증 시험(새 5개) | `TestAChildStartedAtOnceIsInTheJob`(AO 팩토리처럼 창 없음 플래그로 만든 검사가 첫 동작으로 자식을 띄움): 시작 뒤 2초 동안 자식이 생기지 않음(정지 상태) → `afterStart` 뒤 자식이 뜸 → Job을 끝내면 검사와 그 자식이 모두 끝남(자식은 핸들로 기다림). `TestACheckThatCannotRunIsEnded`: 재개가 거절되면 `afterStart`가 오류를 돌려주고 검사가 끝나며 Job·시작 표시가 남지 않음. `TestRunnerReportsACheckThatCannotRun`: 그런 검사는 `error`·종료 코드 -1과 이유 메모(검사 명령의 실패가 아님), 바로 끝남. `TestPrepareCheckLeavesSharedAttributesAlone`: 팩토리가 함께 쓰는 속성에는 정지 플래그가 붙지 않고 검사의 사본은 팩토리의 플래그를 지님. `TestTheThreadFallbackResumesTheCheck`: 스냅숏 방법으로 재개한 검사가 Job 안에서 자기 명령을 돌림(종료 코드 3). 기존 `TestCancel*`·`TestCheckThatDidNotStartIsSettled` 통과. 3번 되풀이 통과(자식 시험에 창 없음 플래그를 더한 뒤 검증 패키지 전체를 한 번 더) |
| 재개 비용 | 처음 구현(문서화된 스레드 스냅숏, AO provider bridge와 같은 방법)은 이 PC(스레드 약 4,600개)에서 `afterStart`가 검사마다 32.8ms였고(따로 잰 것: 스냅숏 재개만 43.0ms, Job 생성·배정 0.07ms) 엔진 전체 시험이 길어졌다(기본 `engine` 528.3초, `MANAGEDRUN_ASYNC_CHECKS=1` 505.2초, 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 503.9초: 6.83의 446.5·460.0·420.0초보다 10~20%). `NtResumeProcess`로 바꾼 뒤 `afterStart`는 검사마다 0.12ms. 측정용 시험은 지움 |
| 엔진 전체(최종 코드) | `go vet`(Windows·Linux·darwin)·gofmt 깨끗. 모든 패키지 기본 방식 통과(`engine` 416.7초, `validate` 28.1초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(406.5초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(425.9초). 모든 엔진 시험의 검사가 새 길로 돈다 |
| 변이 확인 | 7건 모두 시험이 잡음(최종 코드에서): (1) 정지 플래그 없음(자식이 Job 전에 뜸: 0.06초 만에), (2) 재개 실패 때 검사를 끝내지 않음(정지된 채 남음), (3) runner가 시작 오류를 무시(검사의 실패로 기록), (4) 팩토리의 공유 속성을 그대로 고침, (5) Job을 남기지 않음, (6) Job보다 먼저 재개(1초 뒤 Job), (7) 스냅숏 방법이 아무것도 재개하지 않음. 되돌린 파일의 해시가 원래와 같음. 변이 때 빠져나간 helper 프로세스 5개는 PID로 끝냈고, 실패하는 시험이 빠져나간 자식을 스스로 끝내게 고침(그 뒤 변이에서 남은 프로세스 0) |
| AO | AO 사본을 맞춤(`diff -rq` 같음). `package_check.sh e16e6f002 1ebd91e502`(새 엔진): patch 56개 적용, tree `1e71e8a5…`가 작업 트리 HEAD와 같음, 빌드, 서비스(55.2초)·HTTP(6.9초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-17 10:05) |
| 실제 daemon(`ao.exe` 12-17 10:05, pid 16584) | 계획 승인 없이 `create -Plan smoke`만(기준선 검증은 승인 전에 돈다, AO 팩토리 `process.CommandContext`의 창 없음 플래그와 함께). Run `run-a8d22902d4e3`: 기준선 `pass`(seq 27, pytest 1개 `PASS`, 종료 코드 0, 검사 1,860ms, 경고 0, 메모 없음). 취소 뒤 `cancelled`, activities 0. daemon은 멈춤 |
| 하지 않은 것 | 검사가 띄운 자식이 Job으로 끝나는 것을 실제 daemon에서 보기(sample의 pytest는 자식을 띄우지 않는다: 시험 근거만), 보안 프로그램이 재개를 막는 환경, worker 세션 프로세스의 같은 처리(AO의 몫, AT19 부분의 이유) |

진척: 값 그대로(B06 남은 것 하나, AT19는 worker 쪽이 남아 부분 그대로). Σ 3024, 94.50%. 수용 시험 그대로(85%).

### 6.85 화면에서 A3(결과 브랜치만)로 적용 승인 (2026-12-17, 새 PC)

결정은 CL-141. B08의 남은 것 "화면에서 A3로 승인하는 길(지금은 안내만)". 적용 승인 대화상자에서 "대상에 적용"(패키지의 방식)과 "결과 브랜치만 (A3)" 중 고른다. 엔진은 결과 브랜치 이름을 한 곳(`fact.ResultBranch`)에서 정해 Run 보기의 `result_branch`로 알린다. AO patch `b67_managedrun_apply_as_result_branch.patch`(화면·훅·번역 8개 언어·화면 시험, 11개 파일). API·OpenAPI는 바뀌지 않음. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험 | `TestDeriveHappyPath`: 최종 패키지 전에는 `result_branch`가 없고, 생기면 `refs/heads/ao/result/<Run>`. `TestE2EApplyDirtyOverlapThenA3`(실제 git): 사전 점검이 A1을 거부한 뒤의 Run이 결과 브랜치를 알리고, A3 적용이 바로 그 브랜치를 패키지의 끝 commit에 만들고(대상 HEAD 그대로), 적용된 Run에도 `result_branch`와 승인된 방식 `A3`가 남음. 적용·재시작 뒤 대조·안내 문장이 같은 이름 함수를 씀 |
| 화면 시험(새 4개) | (1) 고른 A3로 승인: 대화상자가 "Apply to refs/heads/main"(설명에 패키지의 방식 `auto`)을 먼저 고른 채 열리고, "Only a result branch (A3)"를 고르면 설명이 결과 브랜치 이름과 "refs/heads/main is not touched"로, 확인 버튼이 "Make the result branch"로 바뀌며 보낸 페이로드가 `package_digest`·`expected_target_sha`·`mode: "A3"`. (2) A3 안내 아래 "Approve as A3…"가 A3를 고른 대화상자를 열고, 안내가 있는 동안 Run의 "Approve apply"도 A3로 열림. 패키지의 방식으로 바꿔 승인하면 `mode` 없이 보냄. (3) 계획의 방식이 A3인 패키지: 선택 없이 A3 설명과 버튼, `mode` 없이 보냄(엔진이 계획의 A3를 씀). (4) A3로 적용된 Run의 머리에 "Applied as the result branch … refs/heads/main was not touched."가 나오고, `auto`로 적용된 Run에는 없음. 관리 실행 화면 시험 파일 58개 통과(전 54 + 4). 관리 실행을 다루는 시험 파일 7개 303개 통과(처음 함께 돌릴 때 셸 시작 시험 한 묶음이 실패했고, 단독 76개와 다시 함께 돌린 303개는 통과: 이 변경과 무관한 흔들림). 타입 검사 통과 |
| 변이 확인 | 8건 모두 시험이 잡음: 화면 6건((1) 방식을 보내지 않음, (2) 대화상자가 A3로 열리지 않음, (3) 안내의 A3 버튼 없음, (4) 계획의 방식이 A3인데 선택을 보임, (5) 적용된 Run의 표시를 방식과 상관없이, (6) A3 설명으로 바꾸지 않음), 엔진 2건((1) `result_branch`를 내지 않음: 사실 시험·E2E가 잡음, (2) 최종 패키지 전에도 냄: 사실 시험이 잡음). 되돌린 파일의 해시가 원래와 같음 |
| 엔진 전체 | `go vet`·gofmt 깨끗. 모든 패키지 기본 방식 통과(`engine` 517.6초: 다른 프로젝트가 CPU 6과 GPU를 쓰던 때), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(471.7초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(435.4초) |
| AO | AO 사본을 맞춤(`diff -rq` 같음). patch 작업 트리 HEAD `6b81377824`(b67). `package_check.sh e16e6f002 6b81377824`: patch 57개 적용, tree `9429340c…`가 작업 트리 HEAD와 같음, 빌드, 서비스(65.0초)·HTTP(7.0초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-17 11:07) |
| 실제 daemon(`ao.exe` 12-17 11:07, pid 2552) | 이 PC의 원장(Run 7개)에는 최종 패키지가 있는 Run이 없다(12차 Run은 옛 PC의 데이터라 옮기지 않음). 최종 패키지가 없는 Run(`run-a8d22902d4e3`, 취소됨)의 Run 보기에 `result_branch`가 없음만 확인했다. daemon은 멈춤 |
| 하지 않은 것 | 최종 패키지가 있는 Run에서 화면으로 A3 승인(계획 승인 = 구독 사용, 개발 서버 origin 허용은 사용자에게 묻는다), 실제 앱(Electron) |

진척: B08 97 → 98(구현자 판단: "남은 것"의 화면 A3 승인 길이 시험 근거로 끝남, 실제 daemon의 화면 확인은 남음). Σ 3024 → 3026, 94.56%. 수용 시험 그대로(85%).

### 6.86 문서 후속: 세 운영체제 vet, README 7절 대조 (2026-12-17, 새 PC)

결정은 CL-142. CL-120(6.63)이 남긴 문서 후속이다. 코드는 바꾸지 않았다. 구독 사용 없음. vet은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 vet | `managedrun`에서 `go vet ./...`(시험 파일 포함): `GOOS=windows` 통과(11초), `linux` 통과(11초), `darwin` 통과(12초), `darwin/arm64` 통과(19초). `gofmt -l` 없음 |
| AO vet | AO `backend`에서 `go vet ./internal/service/managedrun/ ./internal/httpd/controllers/ ./internal/daemon/ ./internal/adapters/managedrunsession/`: `GOOS=linux` 통과(59초), `darwin` 통과(40초). `linux` 때 AO의 의존 모듈 6개를 Go가 모듈 프록시에서 받았다(`go.sum`으로 검사됨, AO가 이미 선언한 것) |
| race | 못 돌림: 이 PC는 `CGO_ENABLED=0`이고 gcc·clang이 없으며 WSL도 설치되어 있지 않다(Windows의 `-race`는 cgo가 필요하다) |
| README 7절 | 22행 모두 코드와 대조. 어긋난 5행을 고침: 구독 한도(인계 대상에서 준비되지 않은 CLI 제외, b28), 실행 중 계획 변경(계획 에이전트의 이행안은 b63에서 끝남), 취소(도는 검사는 바로 멈춤, 작업 공간은 정리가 지움), 통합·최종 검증 실패(재구성한 버전의 실패는 재구성을 되돌림), daemon 안의 관리 실행(폴링만이 아니라 변경 스트림, 질문 알림, worker 요청 표시). 나머지 17행은 이름·기본값·동작이 코드와 맞음(CL-142 4) |
| 하지 않은 것 | `go test -race`, Linux에서의 실행, `uf_if_coverage_review.md`·`if_decomposition.md`를 지금 코드와 맞추기, README 4절(12-08 값의 기록) |

진척: 값 그대로(문서 정리는 진척에 세지 않는다). Σ 3026, 94.56%. 수용 시험 그대로(85%).

### 6.87 문서 후속: UF·IF 커버리지 검토와 IF 분해 (2026-12-17, 새 PC)

결정은 CL-143. CL-120이 남긴 마지막 문서 후속이다. 코드는 바꾸지 않았다(`engine/step.go`의 순서 주석만). 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 이름 대조(스크립트) | 커버리지 검토의 시험 179개·패키지 이름 26개, `uf.md`의 시험 251개·이름 45개, `if_list.md`·`if_decomposition.md`의 이름: 모두 코드에 있음(변수·상수 포함, AO 쪽 시험은 AO 저장소에서). 엔진 모듈 시험 함수 440개 가운데 189개는 `uf.md`에 없음: `engine` 93, `semeval`·`evalset` 48, `validate` 14, `review` 6, 그 밖 28 |
| `uf_if_coverage_review.md` 0.3.0 | REQ 11개의 상태(충족 5, AO → 부분 4, 그대로 2)와 충족 행 6개의 비고, IF 9개, 4절의 패키지별 시험 수 표, 7절 빈틈 18개의 지금 상태를 고침. 5·6절은 기록으로 둠 |
| `if_decomposition.md` 0.4.0 | `go list`로 의존 그래프·표를 다시 만듦(새 패키지 7개, 바뀐 의존 3곳). IF-14·IF-17 행 추가, 6개 행 수정. 단계 순서를 `step.go`대로 19단계로. 4절 차이 6행과 push 차단 후속 수정 |
| 코드 주석 | `engine/step.go`의 `Step` 주석에 적힌 순서를 고침. `go vet ./engine` 통과, AO 사본 맞춤(`diff -rq` 같음) |
| README | push 차단 행의 후속에서 끝난 것(비동기 worker의 Step마다 비교, CL-57)을 고침. CL-142의 대조가 놓친 것 |
| 하지 않은 것 | `uf.md`에 B 단계 시험을 UF별로 적기, `go test -race` |

진척: 값 그대로(문서 정리는 진척에 세지 않는다). Σ 3026, 94.56%. 수용 시험 그대로(85%).

### 6.88 통합 검증이 검증 슬롯만 기다리면 재개·리뷰는 host에 묻는다 (2026-12-18, 새 PC)

결정은 CL-144. CL-139가 남긴 것: 통합 검증이 host를 기다리는 동안 그 Run은 host에 아무것도 묻지 않았다(이유를 가리지 않음). 이제 게이트가 거절마다 기다리는 자원(`HostDecision.Resource`)을 알리고, 엔진은 통합 검증이 검증 슬롯만 기다리면 태스크의 재개·리뷰를 host에 직접 묻게 하고 후보 검증만 뒤에 둔다. AO patch `b68_managedrun_host_wait_resource.patch`(게이트 2개 파일). 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 엔진 시험(새 2개) | `TestReviewsGoOnWhileTheIntegrationWaitsForAValidationSlot`(자원 4가지 × Step 안·백그라운드 = 8가지): T02의 리뷰를 게이트가 잠시 거절해 리뷰 단계에 두고, T01이 통합된 뒤 통합 검증이 먼저 메모리를 기다리면 T02의 리뷰는 run 범위 `integration_first` 대기 하나. 그다음 통합 검증이 (1) `host_validations`·검증 슬롯, (2) `host_queue`·검증 슬롯을 기다리면 T02의 리뷰가 host에 직접 묻고 대기는 host의 답 하나로 바뀌며, 거절을 풀면 리뷰를 받아 채택된다(통합 검증은 그대로 기다림, 검증된 버전 0). (3) `host_memory`·메모리, (4) `host_queue`·자원 모름이면 T02의 리뷰는 묻지 않고 `integration_first`로 기다린다. 끝까지 가면 적용 승인 대기, 매니페스트 2, 대기 없음. `TestWhatAsksWhileTheIntegrationWaits`(내부 시험): 검증 슬롯 대기 때 재개·리뷰만 묻고 검증은 묻지 않음, 메모리·모름이면 아무것도 묻지 않음, 대기 설명 |
| AO 시험(새 1개) | `TestHostGateRefusalNamesTheResource`: worker 슬롯(`host_workers`, worker 차례), 검증 슬롯(`host_validations`, 검증 차례), 메모리(`host_memory`, 메모리 차례, 읽을 수 없는 메모리를 기다림)의 거절마다 자원. 검증 슬롯이 찬 동안 리뷰는 받아짐. 기존 `TestHostGate*` 통과 |
| 변이 확인 | 7건 모두 시험이 잡음: 엔진 5건((1) 아무것도 묻지 않음 = CL-139 그대로, (2) 검증도 묻게 함, (3) Run 수준 거절의 자원을 기억하지 않음, (4) 직접 묻게 된 요청의 `integration_first` 대기를 지우지 않음, (5) 통합 검증 분기에서 자원을 넘기지 않음), AO 2건((1) 검증 차례를 메모리로, (2) 자원을 돌려주지 않음). 되돌린 파일의 해시가 원래와 같음. 시험이 잡지 못해 뺀 코드: 통합 검증 직전에 기억한 자원을 비우기(Run 상태는 Step마다 새로 읽고, 거절된 기준선은 그 Step을 끝낸다) |
| 엔진 전체 | `go vet`·gofmt 깨끗. 모든 패키지 기본 방식 통과(`engine` 888.2초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(901.4초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(924.4초). 시간이 6.87 앞의 두 배쯤인 것은 부하 때문으로 본다: 그때 다른 프로젝트의 GPU 평가(CPU 3 예약)와 예약 밖의 Android 에뮬레이터가 돌았고, 시험이 끝난 뒤에도 CPU 부하가 69%였다 |
| AO | AO 사본을 맞춤(`diff -rq` 같음). patch 작업 트리 HEAD `a40d2c04ee`(b68). `package_check.sh e16e6f002 a40d2c04ee`: patch 58개 적용, tree `9023aec5…`가 작업 트리 HEAD와 같음, 빌드, 서비스(102.9초)·HTTP(7.4초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-18 13:10) |
| 하지 않은 것 | worker가 도는 실제 Run과 실제 host 대기에서의 확인(구독 사용), 화면의 용량 대기에 자원 보이기 |

진척: 값 그대로(B06 후속, CL-139처럼). Σ 3026, 94.56%. 수용 시험 그대로(85%).

### 6.89 관리 세션에 닿는 AO 기존 원격 경로의 범위 (2026-12-18, 새 PC)

결정은 CL-145. B11의 남은 공백: CL-79~83의 grant는 관리 실행 경로에만 걸려 있었다. 관리 세션(worker·리뷰어·계획 에이전트의 AO 세션)은 AO의 기존 경로로도 닿는다. 그래서 원격이 꺼져 있어도 페어링된 기기가 관리 세션을 읽을 수 있었다. 작업 공간 파일 쓰기, 종료·복원, 그 작업 공간의 shell, 세션 브라우저 조작도 할 수 있었다. 이제 그 경로들이 같은 grant를 따른다: 원격 OFF면 거부, grant 밖 프로젝트의 관리 세션은 없는 세션, 읽기만 되고 변경은 `operate`로도 거부. AO patch `b69_managedrun_remote_session_scope.patch`(14개 파일). 엔진 변경과 구독 사용은 없다. 무거운 실행은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 서비스 시험(새 1개) | `TestRemoteSessionFollowsTheGrant`: 로컬은 읽기·변경 모두 됨. 원격 OFF면 `MANAGED_RUN_REMOTE_DISABLED`. mer만 grant(`operate` 포함)하면 mer는 읽기만 되고 변경은 `MANAGED_RUN_REMOTE_UNSUPPORTED`, oth는 읽기·변경 모두 `SESSION_NOT_FOUND`. grant를 거두면 다음 요청부터 다시 거부 |
| HTTP 시험(새 1개) | `TestManagedRunSessionsKeepToTheRemoteGrant`: 실제 router(`NewRouterWithControl`)와 실제 관리 실행 서비스에 LAN 표시를 붙인 요청을 보낸다. 세션은 mer·oth의 관리 세션과 oth의 소유자 세션이다. (1) 원격 OFF: 두 관리 세션의 읽기 4가지(세션, 대화, 작업 공간 파일 목록, 읽는 POST `workspace/diffs`)와 변경 10가지가 모두 403 `MANAGED_RUN_REMOTE_DISABLED`. 변경 10가지는 작업 공간 파일 쓰기, 종료, 복원, 이름 바꾸기, 대화 중단, artifact 복원, `browser/live`, `agent-browser/*`, 그 세션의 shell 열기, 그 작업 공간 shell 닫기다. preview host와 artifact host도 같다. 소유자 세션은 모두 그대로, 세션 목록에는 소유자 세션만. (2) 로컬: 모두 그대로, 목록은 셋 다. (3) mer grant(`operate`): mer 읽기는 되고 변경 10가지는 403 `MANAGED_RUN_REMOTE_UNSUPPORTED`, shell은 열리지 않음. oth 관리 세션은 읽기·변경 모두 404 `SESSION_NOT_FOUND`. 세션 목록·`/orchestrators`·대화 검색·shell 목록·알림 목록에서 oth 관리 세션이 빠짐. 저장소에서 찾을 수 없는 세션의 검색 결과도 원격에는 빠지고 로컬에는 보임. 소유자 세션의 shell은 원격에서도 열림. (4) 변경 스트림 `/events`: replay(seq 1~3)와 live(seq 4·5) 모두 oth 관리 세션을 뺌(로컬은 다 받음). 알림 스트림도 같음. grant를 거두면 다음 스트림은 소유자 세션만. (5) 터미널 mux(실제 WebSocket): mer 관리 세션과 그 작업 공간 shell은 열기가 오류 frame, 세션이 없는 shell은 열림. 세션 변경 구독에서 oth 관리 세션이 빠짐. 3회 반복 통과 |
| 변이 확인 | 23건 모두 시험이 잡음. 21건은 처음부터 잡혔다. shell 목록 필터 빼기는 처음 형태가 빌드를 깨서 컴파일되는 형태로 다시 넣어 잡았다. "찾을 수 없는 세션을 보여 줌"은 처음에 놓쳐, 시험에 그 경우를 더한 뒤에 잡혔다. 23건: 미들웨어 빼기, 모든 요청을 읽기로, 읽는 POST를 변경으로, 브라우저를 읽기로, preview host를 보지 않음, 세션 목록·`/orchestrators`·검색·알림 목록·알림 스트림·shell 목록 필터 빼기, shell 열기·닫기 검사 빼기, 변경 스트림의 replay·live 필터 빼기, 터미널 검사 연결 빼기, 터미널의 shell 조회 빼기, 터미널 열기 검사 빼기, 터미널 변경 구독 필터 빼기, 판정 연결 빼기, 찾을 수 없는 세션 보이기, 서비스의 변경 허용, 서비스의 프로젝트 검사 빼기. 되돌린 파일의 해시가 원래와 같음 |
| AO 패키지 | gofmt·`go vet` 깨끗. `internal/httpd`, `apispec`, `specgen`, `envelope`, `internal/terminal`, `internal/service/managedrun`(122.5초) 통과. `httpd/controllers`는 알려진 무관 Windows 실패 4개만(`TestListDirsRejectsRelativeAndMissingPaths`, `TestBridgeStatusConcurrentSecurePairing`, `TestArtifactFileRouteServesOnlyRegularFilesInsideTheDirectory`, `TestProjectsAPI_Clone`: 회귀 스크립트의 `HTTP_KNOWN`과 같음) |
| AO | patch 작업 트리 HEAD `5a52e9c66f`(b69), tree `d30ea191…`. `package_check.sh e16e6f002 5a52e9c66f`: patch 59개 적용, tree가 작업 트리 HEAD와 같음, 빌드, 서비스(101.3초)·HTTP(9.5초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-18 14:59). 실제 daemon(loopback만)에서 세션 목록 200, `managed-run-remote` `disabled`, Run 7개, `/events` 스트림이 그대로 옴(이 PC에는 열린 세션이 없어 관리 세션 하나를 보지는 못함) |
| 하지 않은 것 | 다른 기기(휴대폰·tunnel)에서의 실제 접속(LAN listener를 여는 것은 네트워크 노출이라 하지 않음), 목록의 수(알림의 안 읽음·미해결 수, 세션 목록의 보관 수)에서 관리 세션 빼기 |

진척: B11 86 → 90(구현자 판단: "남은 것"의 AO 기존 원격 경로 공백이 시험 근거로 끝남. 다른 기기의 실제 접속과 artifact 원격 다운로드가 남음). Σ 3026 → 3034, 94.81%. 수용 시험 그대로(85%: AT26은 listener 쪽 앞 절반 때문에 부분 그대로).

### 6.90 긴 경로·submodule·LFS 저장소 (2026-12-18, 새 PC)

결정은 CL-146. B06의 남은 공백 AT77("긴 경로·submodule·LFS 저장소, Run 종료 뒤 정리 → 작업 공간·검증 workspace 생성 성공 또는 명시적 미지원, 정리 뒤 다른 Run 자원 영향 없음")을 이 PC(Windows, Git 2.56.1, git-lfs 3.8.1)의 실제 git으로 봤다. 엔진만 바꿨고 AO 변경과 구독 사용은 없다. 무거운 실행은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 처음 실험 | 세 저장소로 Run 전체를 돌렸다. (1) 긴 경로(작업 트리까지 300자 넘음): 적용까지 그대로 됨. (2) LFS(저장소에 lfs filter, 객체는 이 PC): 작업 트리에는 내용, 후보·대상에는 포인터, 사용자 작업 트리에는 내용, 적용 뒤 깨끗함. (3) submodule: worker가 쓰기 범위 안의 `vendor/sub/new.txt`에 썼는데 후보에서 알림 없이 빠지고 그대로 적용됨(작업 트리는 submodule을 checkout하지 않고, git은 그 폴더 안을 보지 않는다) |
| 엔진 시험(새 6개) | `TestE2ELongPathRepository`: Windows에서 경로가 260자를 넘는지 확인하고 freeze·gate·검증·통합·적용, 적용 뒤 정리에서 그 Run의 작업 트리만 지워지고 적용을 기다리는 다음 Run의 작업 트리는 남아 다음 Run이 적용됨. `TestE2ELFSRepository`: worker가 작업 트리에서 내용을 보고, 후보·대상은 포인터, 사용자 작업 트리는 내용, 적용 뒤 깨끗함, 정리 뒤 다음 Run과 저장소의 LFS 객체 3개가 남음. `TestPlanSaysWhyLFSCannotComeIn`: 모두 있으면 승인 가능, git-lfs 없음·객체 없음·filter 없음은 각각 이유를 말하는 `E-LFS`로 승인 불가. `TestDraftSaysWhyLFSCannotComeIn`: filter가 없으면 초안은 계획 에이전트를 한 번도 돌리지 않고 이유를 `Failure`로, filter를 되돌리면 계획이 나옴. `TestSubmoduleRepository`: 범위 `vendor/sub`·`vendor/sub/new.txt`·`vendor/sub/**/*.c`는 `E-SUBMODULE`, `vendor/**`는 허용, 모든 계획에 `W-SUBMODULE`. `vendor/**` 범위의 Run에서 worker가 submodule 폴더에 쓴 것은 gate 제외(`nested_repository`)로 보이고 대상에 가지 않으며 gitlink는 그대로. worker가 submodule을 checkout해 자기 commit으로 옮긴 경우도 같은 제외로 보이고 적용됨(전에는 freeze가 F-INFRA 보류로 멈췄다). `TestSubmodulesNamesOnlyGitlinks`(gitx): `.gitmodules`가 이름 대도 gitlink가 아니면 submodule이 아님, 공백이 있는 경로, `.gitmodules`가 없으면 없음 |
| 변이 확인 | 14건 모두 시험이 잡음: submodule 없다고 함, 이름만 있으면 submodule, submodule 폴더를 보지 않음, gitlink 머리줄 실패, submodule 자신만 오류, 넓은 범위도 오류, 경고 빼기, 저장소 검사 빼기, LFS 사용을 못 봄, git-lfs 없음·filter 없음·객체 없음을 허용, 객체가 늘 있다고 함, 초안이 에이전트를 그대로 돌림. 처음 놓친 1건("와일드카드도 고정 부분으로")은 같은 결과를 내는 변이였다: submodule 경로에는 와일드카드가 없으므로 고정 부분 계산이 필요 없었다. 코드를 범위 그대로 비교하게 줄이고, 그 자리에 "넓은 범위도 오류" 변이를 넣어 잡았다. 되돌린 파일의 해시가 원래와 같음 |
| 엔진 전체 | `go vet`·gofmt 깨끗. 모든 패키지 기본 방식 통과(`engine` 848.3초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(895.2초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(862.1초) |
| AO | AO 사본을 맞춤(`diff -rq` 같음). AO 코드 변경이 없어 새 patch는 없다(patch 59개 그대로). `package_check.sh e16e6f002 5a52e9c66f`: patch 59개 적용, tree가 작업 트리 HEAD와 같음, 새 엔진으로 빌드, 서비스(101.4초)·HTTP(9.6초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-18 16:23) |
| 하지 않은 것 | submodule을 작업 트리에 checkout하기(명시적 미지원으로 둠), LFS 객체를 관리 실행이 대신 받기(네트워크·credential이 필요해 소유자 몫), AO 실제 daemon과 실제 worker로의 확인(구독 사용) |

진척: B06 98 → 99(구현자 판단: "남은 것"의 긴 경로·LFS가 시험 근거로 끝남. 실제 Run의 백그라운드 검증·리뷰와 후보 검증 병렬 확인이 남음). Σ 3034 → 3036, 94.88%. 수용 시험 85% → 86%(AT77 후속 → 통과: 통과 74, 부분 17, 후속 3, AO 2).

### 6.91 작은 후속 셋: 원격 수의 관리 세션, 용량 대기의 자원, UF 문서 (2026-12-18, 새 PC)

결정은 CL-147. 다음 우선 항목이 모두 결정·허락을 기다려서, 사용자가 "작은 후속부터"를 골랐다. AO patch `b70_managedrun_remote_counts_wait_resource.patch`(20개 파일)와 엔진 변경. 구독 사용 없음. 무거운 실행은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 원격 수(시험) | 세션 서비스 `TestListPageHidesBeforePagingAndCounting`: `Hide`가 쪽 나누기 전에 빼므로 쪽 크기 2에 남은 두 세션이 다 들어가고 다음 쪽이 없으며, 보관 수는 숨긴 프로젝트를 빼고 센다. `Hide`가 없으면 그대로. HTTP `TestManagedRunSessionsKeepToTheRemoteGrant`에 더함: 원격 OFF면 `/sessions?active=true`의 보관 수가 소유자 세션만(1, oth 1), 알림 수는 2/2. mer grant면 보관 수 2(mer 1, oth 1), 알림 수 3/3. 로컬은 보관 수 3, 알림 수 4/4 |
| 용량 대기의 자원(시험) | 엔진: `TestHostGateHoldsWorkUntilAdmitted`에서 기준선 대기는 검증 슬롯, 시작 대기 둘(앞 태스크 뒤 것 포함)은 worker 슬롯, 리뷰 대기는 메모리. `TestHostWaitsShowRunLimits`에서 Run 한도 대기는 자원 없음. `TestWaitsChangedTellsTheHost`에서 이유가 같아도 자원이 바뀌면 host에 알림(검증 대기와 시작 대기 각각), 알림 수 2 → 3, 5 → 6. CL-144 시험에서 통합 검증 뒤의 대기는 통합 검증이 기다리는 자원(메모리, 그리고 경우마다의 자원). AO: DTO `resource`(enum)를 더하고 OpenAPI·schema를 다시 만듦(차이는 그 필드뿐). 화면 시험: 용량 대기 세 줄이 "T03 host_workers · waits for a worker slot — …", "T04 integration_first · waits for memory — …", "T05 worker_capacity"(자원 없음) |
| 변이 확인 | 14건 모두 시험이 잡음: 서비스가 `Hide`를 무시, 목록·`/orchestrators`가 숨기지 않음, 아무것도 숨기지 않음, 알림 수를 다시 세지 않음, 숨긴 알림을 세지 않음, API spec에서 `resource` 빼기(내장 spec이 낡았다고 시험이 잡음), host 대기·통합 검증 뒤 대기·시작 대기·앞 태스크 뒤 시작 대기의 자원 빼기, 대기 비교와 시작 대기 비교에서 자원 빼기, 화면에서 자원 숨기기. 되돌린 파일의 해시가 원래와 같음 |
| AO 패키지 | gofmt·`go vet` 깨끗. `internal/httpd`, `apispec`, `specgen`, `envelope`, `internal/service/managedrun`, `internal/terminal` 통과. `httpd/controllers`는 알려진 Windows 실패 4개만. `service/session`은 이 PC의 Windows 실패 2개(`TestWorkspaceLocationReportsUnreadableWorkspace`: 권한으로 읽지 못하게 만들 수 없음, `TestWorkspaceFileRevisionLiveReadAvoidsGitAndChecksRevision`: symlink 권한)만이고, b69 상태의 작업 트리에서도 같게 실패한다. 화면 typecheck, `ManagedRunsView.test.tsx` 58개, i18n 시험 22개 통과 |
| UF 문서 | `uf.md` 0.3.3: UF-06(엔진의 저장소 점검), UF-16(`Submodules`·`LFSStatus`), UF-17(submodule 폴더, gitlink)의 규칙과 시험. B 단계 시험은 CL-143대로 UF에 배정하지 않음. 커버리지 검토 0.3.1: 시험 함수 447, `uf.md`에 적힌 것 257, 적히지 않은 것 190(`TestMain`은 이번부터 세지 않음) |
| 엔진 전체 | `go vet`·gofmt 깨끗. 모든 패키지 기본 방식 통과(`engine` 892.7초), `MANAGEDRUN_ASYNC_CHECKS=1` 통과(857.0초), 거기에 `MANAGEDRUN_RUN_VALIDATIONS=3` 통과(1528.3초: 같은 때 AO 시험을 함께 돌린 부하) |
| AO | AO 사본을 맞춤(`diff -rq` 같음). patch 작업 트리 HEAD `f33329a0b1`(b70), tree `98c1792b…`. `package_check.sh e16e6f002 f33329a0b1`: patch 60개 적용, tree가 작업 트리 HEAD와 같음, 빌드, 서비스(171.1초)·HTTP(11.4초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-18 18:49) |
| 하지 않은 것 | host 게이트 패널의 대기 목록에 자원 보이기, 실제 daemon에서 원격 기기로의 확인(LAN listener를 열지 않음) |

진척: 값 그대로(B11의 남은 것 하나와 문서 후속). Σ 3036, 94.88%. 수용 시험 그대로(86%).

### 6.92 fork 앱의 정체성: Electron 포장과 원본과의 동시 실행 (2026-12-18, 새 PC)

결정은 CL-148. 사용자가 다음 단계로 "Electron 포장·데이터 분리"를 골랐다. AO patch `b71_managedrun_fork_app_identity.patch`(14개 파일). 구독 사용 없음. 포장에 필요한 파일은 사용자 허락을 받고 받았다. 빌드와 확인은 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 정체성(시험) | `app-variant.test.ts` 13개: 원본의 값이 이전에 박혀 있던 값과 같음(이름, app ID, 실행 파일, 설치 파일 이름, `~/.ao`·`~/.ao/dev`, 개발 포트 3002, 업데이트, scheme, tmux). fork는 이름·app ID·실행 파일·설치 파일 이름·tmux가 원본과 다름. 상태 폴더 넷이 서로 다르고 모두 `~/.ao` 아래. 파이프 이름이 되는 폴더 끝 이름 넷이 서로 다름. 포트 넷이 서로 다르고 모바일 브리지 3011과도 다름. fork는 업데이트 없음, scheme 없음. 표는 바꿀 수 없음. 모르는 이름은 빌드 실패(`toString` 포함). 경로 함수: daemon 시작 폴더, desktop 데이터 폴더, 클라우드 로그인 폴더가 fork에서 `~/.ao/agento`(개발 `~/.ao/agento-dev`). `registerCloudProtocol`은 fork에서 scheme을 등록도 해제도 하지 않음. Forge 설정: fork 빌드는 이름 `AgentO`, 실행 파일 `agento`, app ID와 NSIS 설정이 fork 것, scheme·publisher 없음, 세 운영체제 모두 `app-update.yml` 없음. 원본 빌드는 그대로 |
| 변이 확인 | 22건 모두 시험이 잡음: fork가 원본 폴더 쓰기, fork 개발 폴더가 원본 개발판 파이프와 겹침, fork가 원본 포트 3001이나 모바일 브리지 3011 쓰기, fork에 업데이트 켜기, fork가 scheme 갖기, tmux 서버 같이 쓰기, 원본 app ID 쓰기, 모르는 이름을 원본으로 받기, prototype 이름을 variant로 받기, 개발 실행이 포장 폴더 쓰기, 표가 바뀔 수 있게 하기, daemon을 `~/.ao`에서 시작, desktop 데이터·클라우드 로그인 폴더가 variant 무시, fork가 scheme 등록, fork가 업데이트 feed 싣기, fork가 원본에 publish, 번들이 scheme 갖기, 설치 파일이 원본 app ID나 원본 파일 이름 쓰기, 번들이 원본 이름 쓰기. 되돌린 파일의 해시가 원래와 같음. main 프로세스의 배선(포트·환경·폴더·업데이트 막기)은 시험이 아니라 아래 실측으로 확인 |
| 화면 쪽 시험 | typecheck 통과. 바꾼 시험 파일들의 새 시험 모두 통과. 같은 파일들의 기존 실패 11건(`cloud-auth` 2, `telemetry-policy-file` 6, `forge.config`의 macOS 서명 3)은 b70 상태로 되돌려 돌려도 똑같이 실패함을 확인: POSIX 경로 기대, symlink·권한, macOS 경로 |
| fork 포장 | `AO_APP_VARIANT=agento npm run make`(약 8분): `out/AgentO-win32-x64/agento.exe`(폴더 668 MB)와 `out/make/AgentO Setup 0.13.0.exe`(192.5 MB). 실행 파일 정보 FileDescription·ProductName `AgentO`. 서명 없음(로그의 signtool 줄과 달리 NotSigned). 자원에 `app-update.yml` 없음. main 번들에 variant `agento`가 굳음 |
| 받은 것 | Electron 44.7.0 win32-x64(GitHub, 158 MB), Node.js 22.23.2 win-x64(nodejs.org, 36 MB), agent-browser 0.38.1(GitHub, 18 MB), ACP 런타임 npm 패키지 104개(npm registry), NSIS 3.0.4.1·nsis-resources 3.4.1·7zip(electron-builder-binaries, 약 3 MB), Electron 44.7.0 헤더(artifacts.electronjs.org, 1.7 MB). `better-sqlite3` 12.11.1은 Electron 44(ABI 149)용 미리 빌드된 파일이 없어 이 PC의 MSVC 14.51(Visual Studio 2026, 이미 설치됨)로 컴파일 |
| 원본 포장 | 기준 commit `e16e6f0022`의 깨끗한 worktree에서 `npm run package`. `node_modules`는 다시 받지 않으려고 fork checkout의 것을 항목별 junction으로 잇고, 포장에 들어가는 세 패키지만 복사. Packager가 junction을 symlink로 다시 만들려다 권한 오류(EPERM)가 나서, 그 worktree의 Forge 설정에만 `derefSymlinks: true` 한 줄을 더함(앱 코드는 기준 그대로). 자원의 `app-update.yml`은 `Untrivial-ai/agent-orchestrator` |
| 동시 실행(실측) | 원본을 먼저 띄우고, 도는 중에 fork를 띄움. 두 앱 모두 `AO_HARNESS_UPDATE_CHECKS=off`로 띄움(이 PC의 CLI를 건드리지 않게). 원본은 첫 실행의 업데이트 질문 대신 "꺼 둠" 설정을 미리 씀. 창 제목 `Orchestrator.inc` / `AgentO`. daemon은 원본 포트 3001, fork 포트 3021이고, `/healthz`가 각자 자기 번들의 `ao.exe`. 상태 폴더 `~/.ao`와 `~/.ao/agento`가 따로(각각 data, electron, `running.json`, `app-state.json`). DB 둘: `~/.ao/data/ao.db`(표 62개)와 `~/.ao/agento/data/ao.db`(표 65개, `managedrun_*` 셋은 fork에만). 관리 실행 API는 3021만 200(3001은 404). 파이프는 원본 `ao-supervise`·`ao-browser`·`ao-browser-stream--ao`, fork `ao-supervise-agento`·`ao-browser-agento`·`ao-browser-stream-agento`. `ao-app://`는 원본 exe를 가리킴. 원본 로그에는 "Checking for update"가 있고 fork 로그에는 없음. fork 폴더의 `update-settings.json`은 화면의 설정 폼이 쓴 기본값(`enabled: false`)이고 업데이트 확인과 무관 |
| 단일 실행 | 둘 다 도는 중에 fork와 원본을 하나씩 더 띄우면 둘 다 바로 끝남(코드 0). 처음 두 앱과 daemon 둘은 그대로 |
| 끝내기 | 두 앱을 끄자 daemon도 15초 안에 멈춤(포트·파이프 남지 않음) |
| 정리 | 사용자 결정: 시험 데이터 `~/.ao`는 휴지통으로, 원본이 등록한 `ao-app://`는 `.reg`로 내보낸 뒤 지움, 원본 빌드용 worktree는 junction을 먼저 떼어 낸 뒤 지움(대상 `node_modules`는 그대로임을 확인). AO checkout의 `better-sqlite3` 빌드 결과는 지워 빌드 전 상태로 되돌림. fork 빌드 결과(`frontend/out`, git이 무시함)는 남김 |
| AO | patch 작업 트리 HEAD `0afea995df`(b71), tree `c0457ac7…`. `package_check.sh e16e6f002 0afea995df`: patch 61개 적용, tree가 작업 트리 HEAD와 같음, 빌드, 서비스(99.6초)·HTTP(14.7초) 시험 통과, PACKAGE CHECK OK. 화면 쪽만 바뀌어 `ao.exe`는 다시 빌드하지 않음. 바꾼 시험 파일 다섯을 마지막에 다시 돌려 101건 중 90건 통과, 실패는 위의 기존 11건뿐 |
| 하지 않은 것 | 설치 파일로 둘 다 설치한 상태(시작 메뉴, 제거 항목, 알림의 AppUserModelID: 12-19~20 6.97에서 확인), fork의 클라우드 로그인, macOS·Linux 포장, 서명 |

진척: B12 78 → 84(Electron 포장과 AT35). Σ 3048, 95.25%. 수용 시험 87%(AT35 통과).

### 6.93 전체 회귀 다시: b71까지 (2026-12-19, 새 PC)

사용자가 다음 단계로 "전체 회귀 다시"를 골랐다. 마지막 전체 회귀는 12-15의 b57(6.74)이었고, 그 뒤 patch 14개(b58~b71)가 더해졌다. 구독 사용 없음. 작업공간 자원 예약(CPU 6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 회귀 스크립트 | `b71_verify_windows.cmd` = b57에 단계 10개: b69·b70의 이름 붙인 시험(AO 세션 경로의 원격 grant, 서비스의 관리 세션 grant, 세션 목록의 숨김), `service/session` 전체 묶음(이 PC의 알려진 Windows 실패 2개는 건너뛰고 기준 commit에서 실패하는지 대조), `terminal` 전체, 화면 시험 파일 넷 추가(변경 스트림·계획 버전 훅, i18n 둘), variant 시험 세 단계(`app-variant`·`daemon-launch`, `cloud-auth`·`telemetry-policy-file`의 fork 시험, `forge.config`의 variant 시험. 이 파일들의 기존 Windows 실패는 이름으로 골라 피함), 엔진 전체를 세 번째 방식(`MANAGEDRUN_ASYNC_CHECKS=1`, `MANAGEDRUN_RUN_VALIDATIONS=3`)으로. go vet에 `service/session`·`terminal`을 더함 |
| 첫 실행(멈춤) | 12-19 00:05에 Git Bash에서 띄웠다. 00:30에 기준 commit 대조 단계의 `findstr … ^| find /c /v ""`가 멈췄다. Git Bash가 물려준 PATH에서 Git의 GNU `find`가 Windows `find`보다 앞이라, `find /c`가 C 드라이브 전체를 훑었다. 00:47에 그 실행의 프로세스 트리를 멈추고, 스크립트가 `%SystemRoot%\System32\find.exe`를 부르게 고쳤다(b57은 PowerShell의 `Start-Process`로 띄워 드러나지 않았다). 그때까지의 단계는 모두 통과였고, 다만 세션 매니저의 시간 민감 시험 하나(`TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`, 기한 100 ms)가 다른 세션의 작업과 겹친 부하에서 세 번 다 실패했다 |
| 다시 실행(00:48 ~ 01:58, 70분) | **65단계 중 64 통과, 실패 1.** 시간 민감 시험 2개는 1번째 시도에 통과. AO 쪽 이름 붙인 단계와 전체 묶음(세션 매니저 231.8초, Chat 118.1초, HTTP, daemon, 세션 서비스 285.6초, 터미널, 저장소) 통과. 새 단계 모두 통과. 화면 typecheck, 화면 시험 9개 파일 325개, variant 시험 25개와 fork 시험·포장 설정 시험 통과. 엔진 모듈 전체 통과, 엔진 전체가 세 방식 모두 통과(837.2초, 834.3초, 836.1초). 기준 commit 대조: 도메인 2, Chat 4, HTTP 4, daemon 1, 세션 서비스 2(새로 넣은 대조)는 모두 기준에서도 실패 |
| 실패 1 | 기준 commit 대조 "알려진 세션 매니저 실패 7건이 기준 commit에서도 실패": 처음 6건, 다시 5건만 실패. 기준에서 통과한 것은 `TestSend_NoEnterNudgeAfterTheOperatorTypes`(6.74와 같은 시험)와 이번에 더해 `TestSpawnAsyncChat_PublishesStartChecklist`. 기준 commit의 원본 코드라 이번 변경과 관계없다 |
| 흔들림 확인 | 회귀 뒤 세 시험을 따로 10번씩(`-count=10`, 자원 예약 CPU 4): `TestSpawnAsyncChat_PublishesStartChecklist`는 지금 트리와 기준 모두 10/10 통과(따로 돌리면 실패하지 않으므로 "알려진 실패" 목록에 맞지 않는다), `TestSend_NoEnterNudgeAfterTheOperatorTypes`는 지금 트리 0/10, 기준 1/10 통과(같은 메시지 "Send calls = 3, want 1"), `TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`는 지금 트리 8/10, 기준 9/10 통과(같은 메시지 "context deadline exceeded"). 두 트리의 비율이 같아 b58~b71이 만든 실패는 아니다 |
| "Access is denied" | 1줄. 기준 commit 대조에서 알려진 HTTP 실패 `TestBridgeStatusConcurrentSecurePairing`의 rename 메시지(6.70·6.74와 같은 자리) |
| 하지 않은 것 | 기준 commit 대조에서 흔들리는 원본 시험의 처리(실패 0 목표의 판정에 닿는 사용자 결정), 실제 단일 작업·PR 흐름의 실기 확인(AT36) |

진척: 값 그대로. B12의 남은 것 "전체 회귀의 반복 확인"은 실패 0이 아니어서 채우지 않았다(6.72와 같은 기준). Σ 3048, 95.25%. 수용 시험 87%.

### 6.94 기준 commit 대조의 새 판정과 전체 회귀: 실패 0 (2026-12-19, 새 PC, CL-149)

사용자가 다음 단계로 "흔들리는 기준 시험 처리"를 골랐다(6.74·6.93에서 미뤄 둔 사용자 결정). AO 코드는 바꾸지 않았다. 구독 사용 없음.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | `b71_verify_windows.cmd`의 기준 commit 대조. 알려진 Windows 실패 20개를 묶음마다 지금 트리에서 5번, 기준 commit에서 5번 돌리고 시험마다 센다. 기준에서 한 번이라도 실패하면 통과, 두 트리 모두 실패 없으면 통과. 지금 트리에서 실패했는데 기준의 5번이 모두 통과면 기준에서 95번 더 돌리고, 그래도 실패가 없으면 그 단계는 실패. 한 트리에서 한 번도 돌지 않은 시험도 실패. 단계 수는 그대로 65 |
| 판정 루틴 시험 | 스크립트의 루틴을 그대로 떼어 작은 Go 모듈 둘(지금 트리 역할 A, 기준 역할 B)에서: 두 트리 모두 실패 → "기준에서도 실패", 두 트리 모두 통과 → "두 트리 모두 통과", A에서 늘 실패·B에서 일곱 번째 실행에만 실패 → 추가 실행에서 "기준 100번 중 1번" 실패로 통과, A에서만 실패 → "여기서만 실패"(기준 100번 중 0), A에만 있는 시험 → "돌지 않음". 묶음 1은 [OK], 묶음 2는 [FAIL 2]. 추가 실행 20번과 95번 두 값 모두 |
| 실제 두 트리에서 대조만 | 기준 commit 임시 작업 트리를 만들어 6묶음을 돌림(2분 14초, 자원 예약 CPU 4): 20개 모두 "기준에서도 실패", 6묶음 모두 [OK]. `TestSend_NoEnterNudgeAfterTheOperatorTypes`는 지금 트리 5번 중 4번, 기준 5번 중 4번 실패. `TestSpawnAsyncChat_PublishesStartChecklist`는 묶음으로 돌리면 두 트리 모두 5번 다 실패(6.93에서 따로 돌리면 두 트리 모두 통과) |
| 전체 회귀(06:22 ~ 07:54, 92.4분, 자원 예약 CPU 6) | **65단계 모두 통과, 실패 0.** AO 쪽 전체 묶음의 재시도 0. 시간 민감 시험 2개는 2번째 시도에 통과(따로 최대 세 번, 한 번 통과면 되는 규칙). 세션 매니저 245.8초, Chat 117.1초, 세션 서비스 317.7초. 화면 시험 9개 파일 325개, variant 시험 25개, fork 시험 3개, 포장 설정 시험 4개 통과. 엔진 전체 세 방식 통과(1117.9초, 1085.4초, 1084.4초: 6.93보다 약 30% 길었고 원인은 보지 않았다). 기준 commit 대조 6묶음 모두 [OK]: 20개 모두 "기준에서도 실패". 엔진 시험 실행 파일은 막히지 않았다 |
| "Access is denied" | 10줄. 모두 알려진 HTTP 실패 `TestBridgeStatusConcurrentSecurePairing`의 rename 메시지(지금 트리 5번과 기준 5번, 6.70·6.74·6.93과 같은 자리) |
| 하지 않은 것 | 실제 단일 작업·PR 흐름의 실기 확인(AT36). 시간 민감 시험 2개의 처리는 그대로(따로, 최대 세 번) |

진척: B12 84 → 86. 남은 것 "전체 회귀의 반복 확인(11-19의 엔진 시험 실행 파일 막힘이 다시 나오는지)"을 채움: 실패 0 전체 회귀가 6.70(옛 PC)에 이어 새 PC에서 두 번째이고, 엔진 시험 실행 파일이 세 번 모두 막히지 않았다. Σ 3048 → 3052, 95.25% → 95.38%. 수용 시험 87% 그대로(AT36은 부분 그대로).

### 6.95 13차 실측: 실제 worker·리뷰어 Run을 화면으로, 메모리 대기, F21, 화면의 A3 (2026-12-19, 새 PC)

사용자가 다음 단계로 "실제 Run 측정"을 골랐고, 범위는 "화면으로 Run 하나"였다. 개발 서버 origin 허용, 메모리 대기 동안 기다리기, 계획 승인, 대상 이동과 첫 적용 승인(미리 허락), A3 적용 승인을 단계마다 사용자가 정했다. 계획은 `templates/plan-nine.json`(태스크 4개, T03은 T01 뒤)이다. worker는 Codex, 리뷰어는 Claude다. 절차는 `b12_runbook.md` 24절, 기록은 `b12/logs/facts-run13-ui.txt`(사실 54건), `samples-run13-ui.jsonl`(2초 표본 213개), `sse-run13-ui.log`.

| 항목 | 결과 |
|---|---|
| 준비 | 앞 데이터(승인 전에 취소된 Run 7개)를 `C:\Users\user\.ao-e2e.pre13`으로 보관했다. `setup -MaxWorkers 2` 뒤 host 검증 상한을 1에서 2로 올렸다. `isolation-check` 5/5 통과. `start -AllowOrigin http://localhost:5199`로 띄우니 그 origin과 `app://renderer`는 200, `http://127.0.0.1:5199`·`http://localhost:5173`·`http://evil.example`는 403. `create -Plan nine` = `run-9f2092ff9fc1`, 기준 `adc82b5`. `ao.exe`는 12-18 18:49 빌드(그 뒤 Go 변경 없음) |
| 기준선의 메모리 대기(실제 host 대기) | 이 PC의 다른 작업(다른 세션의 평가가 띄운 llama-server 약 9.2 GB, MuMu 에뮬레이터 10.5 GB) 때문에 commit 여유가 1~4 GB였다. 기준선 검증이 13:34:04부터 `host_memory`로 기다렸고, 화면의 "Capacity waits"에 자원과 수치가 나왔다("available … MB, commit free 1155 MB; this work 2000 MB, … floors 4096 / 8192 MB"). 목록 줄에는 "Waiting for capacity: 1", 머리줄에는 "Workers 0/2 · validations 0/2", 여유 MB, "Waiting: 1". 사용자 결정 "여유가 생길 때까지 대기". 13:35:52에 통과해 기준선이 pass로 끝났다(약 1분 48초 대기). 게이트는 commit 여유에서 작업 추정치 2000 MB를 뺀 값이 바닥 8192 MB 이상일 때 통과시키므로, 그 순간 여유가 약 10.2 GB를 넘었다 |
| 계획 승인(화면) | 사용자 결정 "Claude가 화면에서 승인". 14:33:06 `PlanApproved`(명령 ID `b11113c1-…` = UUID, 화면에서 나간 명령). 화면 대화상자 "Approve this plan? Worker sessions start and use your agent subscriptions." |
| 진행 | T01·T02 시작, T04는 Run의 worker 상한(2)으로 `worker_capacity` 대기(14:33:07 ~ 14:37:19). 태스크마다 worker turn 1회, 후보 검증 pass, 리뷰 approve(다른 provider), 통합. 리뷰는 백그라운드로 돌았다: 활동에 `review`가 뜨는 동안 다른 태스크가 나아갔다(예: T02 리뷰 14:36:22 ~ 32 동안 T03 구현). 리뷰 한 번에 7~10초. 첫 최종 패키지 14:40:09(`sha256:b41224df…`, tip `431c2dd`, 최종 검증 시험 10건 pass): 계획 승인부터 7분 |
| 화면의 활동 표시(b58) | 목록 줄 "Reviewing", 상세의 태스크 줄 "reviewing · reviewer running", "Running now: Review T01 since 오후 2:34:48". 같은 화면의 "Capacity waits"에 "T02 host_memory — … just admitted 1000 MB …"(방금 통과한 리뷰의 몫)와 "T04 worker_capacity" |
| 검증의 대기와 병렬(b61) | host 검증 상한이 2인데 두 검증이 겹친 표본은 0이다. commit 여유가 9~10.6 GB여서 검증(추정 2000 MB) 하나가 들어가면 다음은 메모리 바닥에 걸렸다: T02 후보 검증 `host_memory` 약 94초, T03 약 54초, 통합 검증도 여러 번. 후보 검증의 `integration_first`(통합 검증 먼저) 대기도 T02·T03·T04에 있었다. 후보 검증 병렬은 이 PC의 메모리에서는 **보지 못함** |
| 변경 스트림(b59) | `GET /api/v1/managed-run-events`를 끝까지 받았다: `managed_run` 106건 = 사실마다 하나(seq 4~54, 51건, 빠짐 없음) + seq 없는 활동 신호 55건(백그라운드 검증·리뷰의 시작·끝), heartbeat 25초마다 |
| 대상 이동과 Run 밖 활동 | 미리 허락받아 14:40:42에 시험 저장소 `main`에 README 한 줄 commit(`214f0f5`). 1초 뒤 `UnmanagedObserved`(target_commit), 화면에 "Activity outside this run … refs/heads/main moved from adc82b5b4750 to 214f0f5eda5c while the run was open" |
| 첫 적용 승인(화면, 적용 안 됨이 목적) | 화면의 적용 대화상자는 "Apply to refs/heads/main"과 "Only a result branch (A3)"를 고르게 한다. 기본으로 승인(14:41:05, 명령 ID `d4ed69b5-…` = UUID) → `ApplyFailed`("failed before any change: … target is not at the approved base") → 1초 뒤 `ManifestRebuilt`(버전 5, 기준 `214f0f5`) → 기준선·통합·최종 검증 pass → 14:41:41 새 최종 패키지 `sha256:8fdd5440…`(tip `367b680`): 실패부터 36초. 화면에 "The apply did not go through … The run was rebuilt on 214f0f5eda5c and is validated again there; when the new package is ready, approve it here, or cancel the run" |
| **F21 실제 확인** | 새 패키지가 준비된 뒤 Run의 대기 사유는 비었고(`apply_failed` 없음), 막힘 이유 없음, 허용 동작 `approve_apply`·`cancel_run`. 남은 것은 안내 `apply_hint`(kind `rebased`)뿐이다(CL-135가 정한 대로). `status`도 "적용 안내"와 "재구성 기준 214f0f5eda5c (계획 기준 adc82b5b4750)"만 보인다 |
| 화면의 A3 적용(b67) | 사용자 결정 "결과 브랜치만(A3)로 승인". 대화상자에서 A3를 고르면 글이 "Only the result branch refs/heads/ao/result/run-9f2092ff9fc1 is made … refs/heads/main is not touched"로, 버튼이 "Make the result branch"로 바뀐다. 14:48:27 `ApplyApproved{mode A3}`(명령 ID `c8da6fe1-…` = UUID) → `ApplyCompleted{A3, verified}`: `refs/heads/ao/result/run-9f2092ff9fc1` = `367b680`, `main`은 `214f0f5` 그대로. 결과 브랜치를 내보내 pytest 10건 통과. 화면에 "Applied as the result branch …; refs/heads/main was not touched."이고 "did not go through" 안내는 사라졌다 |
| 정리(화면) | `cleanup -DryRun`이 작업 트리 4개, 브랜치 4개, 검증용 작업 트리 1개를 지울 것이라 했다. 화면의 "Clean up work trees" → 대화상자에 진행 표시 "Working…" → 약 20초 뒤 "Removed 4, kept 0. / Attempt branches: removed 4, kept 0. / The validation work tree was removed. / Cleaned up 2026. 12. 19. 오후 2:49:27 …". 미리 보기와 같다. 남은 브랜치는 결과 브랜치와 `main`뿐 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본) → `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200 → `stop`. daemon은 꺼 두었다 |
| 비용 | worker turn 4회(Codex), 리뷰 4회(Claude), 계획 에이전트 0회. 보류·재시도 0 |
| 찾은 것 | F24(작음, 고치지 않음): 재구성 뒤 새 패키지가 준비돼도 화면의 안내가 "when the new package is ready, approve it here"로 남아 준비됐는지 글만으로는 모른다(버튼은 다시 보인다). 그 밖에 보이지 않는 Browser 창에서 닫은 대화상자의 덮개가 다음 클릭을 막았다(6.57과 같은 원인: 화면 캡처 한 번 뒤 풀림) |
| 하지 않은 것 | 후보 검증 병렬(메모리 바닥에 막힘), 거두기 버튼, 계획 에이전트(질문 알림, 새 버전 요청), Electron 앱에서의 실행, 적용 도중 daemon 정지 |

진척: B17 99 → 100(실제 Run의 host 대기: 메모리 대기와 Run의 worker 상한 대기를 화면과 원장으로 봄), B08 98 → 99(실제 daemon에 붙인 화면의 A3 승인과 F21), B12 86 → 87(host 대기 실측, 실제 worker·리뷰어 Run을 화면으로 끝까지). B06은 99 그대로(백그라운드 검증·리뷰는 봤지만 후보 검증 병렬은 보지 못함). Σ 3052 → 3057, 95.38% → 95.53%. 수용 시험 87% 그대로.

### 6.96 재구성 뒤 새 패키지가 준비됐다는 안내: F24 (2026-12-19, 새 PC, CL-150)

사용자가 13차 실측(6.95)의 커밋·push 뒤 다음 단계로 "F24 안내 글 고치기"를 골랐다. 결정은 CL-150. AO patch `b72_managedrun_rebuilt_package_ready.patch`(11개 파일). 구독 사용 없음. 시험은 작업공간 자원 예약(CPU 2~6)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | 엔진 `fact/derive.go`: 안내 `rebased`의 문장을 `rebasedHintText` 한 곳에서 만들고, Run 보기의 끝(`phase()`)에서 단계가 적용 승인 대기면 "…was rebuilt on it and validated again; the new package is ready: approve it, or cancel the run", 아니면 전과 같은 "…is validated again; approve the new package when it is ready, or cancel the run". 안내는 복사해 바꾼다. 화면 `ManagedRunsView.tsx`: 안내에 `packageReady`(허용 동작에 `approve_apply`)를 넘겨, 참이면 새 번역 키 `managedRuns.applyHint.rebasedReady`. 번역 8개 언어. API 모양 그대로(`api:spec`·`api:ts` 다시 만들지 않음) |
| 엔진 시험 | `TestE2EStaleApplyTarget`에 둘을 더함: 재구성된 버전이 생긴 직후(단계가 적용 승인 대기가 아님) 문장이 "is validated again; approve the new package when it is ready", 새 패키지가 나온 뒤(적용 승인 대기) "validated again; the new package is ready: approve it, or cancel the run". 재구성 시험(`TestE2EStaleApplyTarget`, `TestE2ERebase…`)이 두 방식(기본, `MANAGEDRUN_ASYNC_CHECKS=1`) 모두 통과(26.1초, 27.4초). go vet·gofmt 통과 |
| 엔진 모듈 | 첫 실행은 `go test ./...`를 기본 시간 한도(10분)로 돌려 `engine` 패키지가 세 방식 모두 10분에 끊겼다(회귀 스크립트는 `-timeout 90m`을 준다: 실행 스크립트의 실수). 그 실행에서 다른 패키지 24개는 모두 통과. `engine`만 `-timeout 90m`으로 다시: 세 방식(기본, 백그라운드 검사, 백그라운드 검사 + `MANAGEDRUN_RUN_VALIDATIONS=3`) 모두 통과(1061.5초, 1051.6초, 1059.4초) |
| AO 서비스·HTTP | 엔진을 AO 사본에 맞춤(`robocopy /MIR`, `derive.go` 같음). 서비스 시험 `TestApplyRefusedForAMovedTargetRebuildsTheRun`이 새 패키지에서 API의 안내 문장에 "the new package is ready: approve it"이 있는지 봄. `service/managedrun` 전체 통과(132.6초), `httpd`의 관리 실행 시험(`ManagedRuns`·`ManagedRun`·`RouteSpecParity`·`MatchesEmbedded`) 통과 |
| 화면 시험 | `ManagedRunsView.test.tsx` 58개 통과. 재구성 시험에 Run 하나를 더함: 재구성 중(`integrating`, `cancel_run`만)은 "…is validated again there; when the new package is ready, approve it here, or cancel the run."이고 승인 버튼 없음, 새 패키지가 나온 Run(`awaiting_apply_approval`, `approve_apply`)은 "The run was rebuilt on ba7007e355fa and validated again there; the new package is ready: approve it here, or cancel the run."이고 "when the new package is ready"가 없으며 "Approve apply"가 켜짐. typecheck 통과(exit 0), 번역 시험 2개 파일 22개 통과 |
| AO patch | patch 작업 트리 HEAD `99aaee52fd`(b72), tree `1eeaf515…`. `package_check.sh e16e6f002 99aaee52fd`: patch 62개 적용, tree가 작업 트리 HEAD와 같음, 새 엔진으로 빌드, 서비스(80.9초)·HTTP(9.5초) 시험 통과, PACKAGE CHECK OK. `ao.exe` 다시 빌드(12-19 16:19) |
| 하지 않은 것 | 실제 daemon에 붙인 화면에서 보기: 이 상태는 대상을 움직인 실제 Run이 있어야 생기고(worker를 돌리는 구독 사용), 화면을 붙이려면 개발 서버 origin 허용을 다시 물어야 한다. 다음에 대상을 움직이는 실측과 함께 한다 |

진척: 값 그대로(F24는 13차 실측이 찾은 작은 결함이고 B12의 남은 것에 들어 있지 않았다). Σ 3057, 95.53%. 수용 시험 87%.

### 6.97 설치 파일로 설치한 상태: 원본과 AgentO를 함께 설치 (2026-12-19~20, 새 PC, CL-151)

사용자가 F24(6.96)의 커밋·push 뒤 다음 단계로 "설치 상태 확인"을 골랐다(CL-148의 남은 것). 설치 파일의 이름·크기·출처를 보이고 허락을 받았다. 구독 사용 없음. 빌드는 작업공간 자원 예약(CPU 4)으로, 설치·실행·확인·제거는 앱의 터미널 탭(사용자의 PowerShell)에서 했다(CL-151 2).

| 항목 | 결과 |
|---|---|
| 설치 파일 | 원본: 기준 commit `e16e6f0022`의 새 worktree에서 `npm run make`(약 4분 30초) → `Agent Orchestrator Setup 0.13.0.exe` 182.4 MB. AgentO: 사용자 결정으로 b72의 AO 작업본에서 다시 `AO_APP_VARIANT=agento npm run make`(약 3분) → `AgentO Setup 0.13.0.exe` 183.6 MB, 번들에 F24의 새 문장이 있음. 둘 다 서명 없음(NotSigned). 원본 번들에만 `app-update.yml`(GitHub `Untrivial-ai/agent-orchestrator`). 첫 원본 빌드는 Git Bash가 `mklink`의 `/J`를 경로로 바꿔 시작하자마자 멈춤(`MSYS_NO_PATHCONV=1`로 고침) |
| 설치 전 | 터미널에서 읽음: AO·AgentO의 제거 항목, `%LOCALAPPDATA%\Programs`의 폴더, 시작 메뉴·바탕화면 바로가기, 알림 설정 항목, `ao-app://`, `~/.ao` 모두 없음 |
| 설치 | `/S /currentuser`, 원본 먼저: 둘 다 exit 0(65초, 63초), 앱은 켜지지 않음. 설치 폴더는 제품 이름이 아니라 `%LOCALAPPDATA%\Programs\agent-orchestrator`, `…\Programs\agento`. 제거 항목(HKCU) 둘이 따로: `d06535a3-…` "Orchestrator.inc 0.13.0", `b32e00cf-…` "AgentO 0.13.0", 제거 명령은 각자 폴더의 `Uninstall <실행 파일>.exe`. 시작 메뉴와 바탕화면의 `Orchestrator.inc.lnk`, `AgentO.lnk`가 각자의 exe를 가리키고 AppUserModelID가 `dev.agent-orchestrator.desktop`, `dev.agento.desktop` |
| 알림 | `Get-StartApps`: `AgentO` = `dev.agento.desktop`, `Orchestrator.inc` = `dev.agent-orchestrator.desktop`. app ID마다 시험 알림 하나: 둘 다 떠서 알림 센터에 하나씩 남고, Windows 알림 설정에 app ID별 항목이 따로 생김 |
| 함께 실행 | 터미널에서 원본을 먼저 띄우고, 도는 중에 AgentO(실행 전에 바깥 연결을 끔: CL-151 4). 창 제목 `Orchestrator.inc` / `AgentO`. daemon은 각자 설치 폴더의 `resources\daemon\ao.exe`로 3001, 3021(`/healthz`의 exe도 같음). `running.json`, 상태 폴더 `~/.ao`·`~/.ao/agento`, DB `~/.ao/data/ao.db`·`~/.ao/agento/data/ao.db`, 파이프(원본 `ao-supervise`·`ao-browser`·`ao-browser-stream--ao`, fork는 `-agento`)가 따로. 관리 실행 API는 3021만 200(3001은 404). `ao-app://`는 설치된 원본 exe. 업데이트 피드는 원본 폴더에만 |
| 바깥 연결 | 실행 중 두 앱의 프로세스가 연 바깥 연결: daemon 둘은 GitHub(가격표, 404)와 Anthropic(`api.anthropic.com`: Claude 로그인 확인 `GET /v1/models`, 모델 호출 아님). 두 앱의 Chromium 네트워크 서비스는 Google(1e100.net), 원본만 GitHub CDN(업데이트 확인). PostHog 주소 없음 |
| 실행 파일 정보 | `agento.exe`: 제품·설명 `AgentO`, 회사 `Agent Orchestrator`. `agent-orchestrator.exe`: 제품·설명 `Agent Orchestrator`, 회사 같음. 저작권 줄은 둘 다 Electron 기본("2015 GitHub, Inc.") |
| 끝내기 | 두 창을 창 닫기로 닫자 둘 다 20초 안에 끝나고 daemon도 멈춤: 두 설치 폴더의 프로세스 0, 3001·3021에 듣는 곳 없음, `running.json` 둘 다 지워짐 |
| 찾은 것 F25 | AgentO의 제거 항목 게시자와 `agento.exe`의 회사 이름이 원본의 `Agent Orchestrator`(`package.json`의 author). 원본과 겹치는 것은 아니지만 fork가 원본 이름을 게시자로 단다. 사용자 결정: 다음 단계에서 `AgentO`로 고침(b73) |
| 정리 | 사용자 결정 "둘 다 제거하고 정리": 제거 프로그램 `/currentuser /S`로 둘 다 exit 0, 설치 폴더 없어짐. 제거 프로그램이 남긴 `ao-app://`와 알림 설정 항목 둘은 `.reg`로 내보낸 뒤 지움. `~/.ao`는 휴지통으로. 다시 읽은 목록이 설치 전과 같음. 원본 빌드용 worktree는 지움: 그 `node_modules`의 junction 779개는 지우기 전에 이미 없었다(폴더가 빌드가 끝나고 8분 뒤 20:51에 바뀜, 원인 모름). AO checkout의 `node_modules`는 그 시각 앞뒤로 바뀐 것이 없고 파일 65,460개가 그대로다. AgentO 빌드 뒤 `better-sqlite3/build`는 지움(runbook 23절 4) |
| 하지 않은 것 | 앱 자신이 띄우는 알림(세션이나 Run의 실제 사건이 있어야 뜸), 설치한 앱의 단일 실행 잠금(6.92에서 설치 없는 빌드로 봄), 서명, fork의 클라우드 로그인 |

진척: B12 87 → 88(B12의 남은 것 "설치 파일로 설치한 상태의 확인"이 실측으로 끝남, F25는 남음). M4는 93 그대로. Σ 3059, 95.59%. 수용 시험 87% 그대로(AT35는 이미 통과).

### 6.98 fork의 게시자·회사 이름: F25 (2026-12-20, 새 PC, CL-152)

사용자가 F25를 "다음 단계에서 'AgentO'로 고침"으로 고른 뒤 다음 단계로 진행했다. 결정은 CL-152. AO patch `b73_managedrun_fork_company_name.patch`(6개 파일). 구독 사용 없음. 재구성과 설치 파일 빌드는 작업공간 자원 예약(각 CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | `AppVariant.companyName`: 원본 "Agent Orchestrator", fork "AgentO". `forge.config.ts`: `win32metadata.CompanyName`, NSIS maker `companyName`, deb `maintainer`. `maker-nsis.ts`: `companyName` → electron-builder `extraMetadata.author = { name }` |
| 원인 확인 | electron-builder 26.15.3: `appInfo.companyName`은 정규화된 `metadata.author.name`이다. 제거 항목 Publisher(`installer.nsh`의 `COMPANY_NAME`)와 설치 파일의 CompanyName이 이 값이다. `extraMetadata`는 정규화 뒤에 합쳐진다. electron-packager 18.4.4: `win32metadata.CompanyName`이 없을 때만 author를 읽는다 |
| 시험 | `app-variant.test.ts`: 원본 값 목록에 companyName, variant끼리 값이 다름. `maker-nsis.test.ts` 둘: companyName이 있으면 `extraMetadata: { author: { name: "AgentO" } }`, 없으면 extraMetadata 없음. `forge.config.test.ts` 둘: fork는 `win32metadata` `{ CompanyName: "AgentO" }`·NSIS `companyName`·deb maintainer가 AgentO, 원본은 셋 다 `package.json` author와 같음. app-variant·maker-nsis는 모두 통과. forge.config는 30개 중 27개 통과. 실패한 3개(macOS 서명 시험: Intel Mac JIT, universal binary, 읽을 수 없는 파일)는 b72 파일로 돌려도 같은 3개가 실패한다. Windows에서 원래 실패하는 시험이고, 회귀 스크립트는 variant 시험만 돌린다. 회귀 스크립트와 같은 명령으로: app variant 단계 3개 파일 36개 통과(`makers/maker-nsis.test.ts`를 이 단계에 넣음), forge variant 6개 통과. 타입 검사 통과 |
| AO patch | patch 작업 트리 HEAD `3f926beddb`(b73), tree `58a937595ae05c85edef3a2337861d68886095cf`. `package_check.sh e16e6f002 3f926beddb`: patch 63개 적용, tree가 작업 트리 HEAD와 같음, `ao.exe` 빌드, 서비스(112.9초)·HTTP(9.5초) 시험 통과, PACKAGE CHECK OK. b73은 포장 설정만 바꾸므로 `b12/bin/ao.exe`는 다시 빌드하지 않음 |
| 설치 파일 | b73으로 다시 빌드(`AO_APP_VARIANT=agento npm run make`, 12-20 10:07~10:12). `AgentO Setup 0.13.0.exe`: 192,518,103 bytes, 서명 없음, 회사 이름 AgentO, 저작권 "Copyright © 2026 AgentO"(전에는 Agent Orchestrator로 만들어지던 값). `agento.exe`: 회사 이름·제품·설명 모두 AgentO. 빌드 뒤 `better-sqlite3/build`를 지움 |
| 하지 않은 것 | 설치해서 제거 항목의 Publisher 보기: 설치는 사용자에게 묻는다. 이 값은 설치 파일의 CompanyName과 같은 `appInfo.companyName`에서 나온다. 원본 설치 파일 다시 빌드: 원본 값은 author와 같아 바뀌지 않고, 시험이 근거다. Linux deb 빌드 |

진척: 값 그대로. F25는 설치 확인(6.97)이 찾은 작은 결함이고, 이번에 B12의 남은 것에서 빠진다. Σ 3059, 95.59%. 수용 시험 87% 그대로.

### 6.99 14차 실측: 실제 계획 에이전트의 질문, 실행 중 새 버전, 거두기, 재구성 뒤 F24 화면 (2026-12-20, 새 PC)

사용자가 "계획 에이전트 실측"을 고르고 시나리오를 미리 허락했다. 절차는 runbook 25절. Run은 `run-plan-5d705b7eec74`이다.

구독 사용:
- 계획 에이전트(`claude -p`) 4번: 질문 1, 계획 1, 새 버전 2.
- Codex worker attempt 5개: T01, T02, T03 둘, T04.
- Claude 리뷰 4번.

| 항목 | 결과 |
|---|---|
| 준비 | 13차 데이터를 `.ao-e2e.pre14`로 보관. `setup -MaxWorkers 2`, 검증 상한 2, 격리 확인 5/5. `start -AllowOrigin http://localhost:5199`: 그 origin과 `app://renderer`는 200, 다른 origin은 403. `register` |
| 질문 경로 | 요청(요구 3개, REQ-03의 .5 처리는 정하지 않음)은 드라이버로 보냄: 웹 모드 양식의 프로젝트 목록이 견본이다. 10초 뒤 `needs_input`, 질문 1개. 화면의 "Plan requests"에 "Needs your answer"와 질문, 사이드바 수 1, 스트림에 `managed_run_plan`. 화면에서 답(B: 0에서 먼 쪽) → 15초 뒤 `created`(요청 개정 2, 답이 요청의 일부). 계획 T03의 목표에 답이 들어감 |
| 계획 승인 | 화면 "Approve plan"(명령 UUID) → T01·T02 예약, T03은 worker 자리 대기. 기준선 pass |
| 새 버전 1·거두기 | 화면 "Ask for a new plan version" → 계획 에이전트 약 36초 → `PlanProposed`(seq 10, 명령 `plan:plan-a3312246474a.r2.v1`). 화면 구역: 유지 T01·T02, 다시 T03, 추가 T04, 멈춤 T03, 새 정의. T03은 `plan_migration_proposed`로 멈추고, T01·T02는 검증·리뷰를 이어 감. 화면 "Withdraw plan version"(seq 17, UUID) → 구역이 사라지고 T03이 다시 자리를 기다림 |
| 새 버전 2·이행 | T03 시작 뒤 같은 의견으로 다시 요청 → 약 22초 → `PlanProposed`(seq 28). 끝낼 attempt T03/att-3b1ee1f7e9ef가 더해짐. 화면 "Approve plan version"(seq 29, UUID) → "Waiting for the turn to finish: T03" → T03이 turn을 보고한 순간 `PlanMigrated`(seq 31, 승인 24초 뒤: reset T03, new T04, T01·T02 결과 유지). "Plan" 구역은 다시 읽지 않고 새 버전으로 바뀜 |
| 최종 패키지 | 10:55:47(seq 51, 계획 승인부터 5분 8초). 항목 T01·T02·T04·T03, 시험 1 → 27, 리뷰 4건 approve(다른 provider, nit 1개 accepted), 보류 0. T03은 내장 `round()` 대신 `Decimal`의 ROUND_HALF_UP을 씀 |
| 대상 이동·F24 | 시험 저장소 `main`에 README 한 줄 commit(`ee1dd36`) → 11초 뒤 `UnmanagedObserved`, 화면에 "Activity outside this run". 화면 "Approve apply"(기본, seq 53) → `ApplyFailed`(적용 전 거부) → `ManifestRebuilt`(base `ee1dd36`) → 기준선·통합·최종 검증 → 새 패키지(seq 59, 거부부터 5초). 엔진 문장: "…the new package is ready: approve it, or cancel the run". 화면 문장: "The run was rebuilt on ee1dd368df4d and validated again there; the new package is ready: approve it here, or cancel the run."(b72 F24 확인). 재구성이 빨라 "when the new package is ready" 쪽 문장은 화면에서 보지 못함 |
| 적용 | 화면 "Approve apply"(기본, seq 60) → `ApplyCompleted{A1, verified}`: `main` `ee1dd36` → `85fb466`, 바뀐 파일 8개. 적용 뒤 `main`을 꺼내 돌린 pytest 27개 통과. README commit은 조상으로 남음 |
| 정리 | 드라이버 `cleanup -DryRun`과 같게 화면 "Clean up work trees"(seq 62, UUID): 작업 트리 4개 제거, 1개 남김(T03 att-1: 스냅숏에 없는 변경). attempt 브랜치 4개 제거, 검증용 작업 트리 제거 |
| host | commit 여유 10.6~14.3 GB. 통합 검증 하나가 메모리 때문에 24초 기다림: 여유 11.3~12.9 GB에서 방금 받은 작업 2~3 GB를 빼면 바닥 8,192 MB 아래였다. 검증 두 개가 같이 돈 표본은 없음: 후보 검증 병렬은 이번에도 보지 못함 |
| 찾은 것 | F26: 재구성 뒤 "Changes"가 처음 기준과 비교해 주인의 README까지 보임. F27: 이행으로 끝난 attempt의 세션이 `idle`로 남아 Codex 프로세스가 daemon 종료까지 살아 있음. F28: 남는 상태 문구, 관리 세션의 "needs your input" 알림 두 번(원인 미확인). 자세한 것은 runbook 19절 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본): `http://localhost:5199`·`http://127.0.0.1:5199`는 403, `app://renderer`는 200 → `stop`. 포트 3911·5199 비어 있음 |
| 하지 않은 것 | 화면 양식으로 보내는 처음 요청(웹 모드의 견본 프로젝트). OS 알림(웹 모드에서는 빈 함수, Electron 앱에서 볼 것). 후보 검증 병렬(메모리 바닥). Codex 세션 보관(사용자에게 물음) |

진척:
- 계획 에이전트(B18) 93 → 96: 실제 CLI의 질문·답, 실행 중 Run의 재계획.
- B09 98 → 99: 실제 계획 에이전트가 만든 새 버전의 이행.
- B10 98 → 99: 화면의 거두기, 화면에서 요청한 새 버전의 승인.
- B12 88 → 89: 계획 질문 경로 실측.
- B16은 98 그대로: OS 알림을 보지 못했다.

Σ 3073, 96.03%. 수용 시험 87% 그대로: AT45·AT96은 이미 통과였고 근거만 더했다.

### 6.100 재구성 뒤 변경의 기준, 남긴 작업 트리의 에이전트, 남는 문구와 겹친 알림: F26·F27·F28 (2026-12-20, 새 PC, CL-153)

사용자가 14차 실측(6.99)이 찾은 F26·F27·F28을 "세 가지 모두"로 골랐다. 결정은 CL-153이다.
- 엔진 모듈: 정리가 남긴 작업 트리의 에이전트를 멈춘다.
- AO patch: `b74_managedrun_rebuild_diff_kept_agent_notices.patch`(21개 파일).
- 구독 사용 없음. 엔진 전체 시험, package_check, `ao.exe` 빌드는 작업공간 자원 예약(CPU 4, 4, 2)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| F26 바꾼 것 | 서비스 `Diff`의 기준: 최종 패키지가 있으면 그 `expected_target_sha`(패키지의 기준), 없으면 `manifest.base`, 둘 다 없으면 전처럼 `base_sha`. API 모양과 화면 그대로 |
| F26 시험 | `TestApplyRefusedForAMovedTargetRebuildsTheRun`에 확인 셋을 더했다: 옮기기 전, 재구성 뒤, 적용 뒤의 `Diff`. 셋 다 최종 패키지의 변경이고, 기준이 맞다(옮기기 전에는 계획 기준, 뒤에는 옮긴 commit). 파일 목록이 옮기기 전과 같고, 주인의 `NOTES.md`가 목록에도 patch에도 없다. 고치기 전 `diff.go`로 돌리면 실패한다(기준이 계획 기준, 파일 2개). 고친 뒤 통과 |
| F27 바꾼 것 | 엔진: 선택 인터페이스 `AgentStopper`, 정리가 작업 트리를 남기면 `stopKeptAgent`. 일하는 세션은 그대로 두고, 읽을 수 없거나 멈추지 못하면 이유를 남긴다. 정리 항목의 `agent`·`agent_reason`. AO 어댑터: `StopAgent`가 AO `ExitAgent`를 부른다(세션·대화·작업 트리는 남음). 그 사이 에이전트가 스스로 끝났으면 멈출 것이 없음으로 본다. daemon 연결: AO 세션 관리자가 필요한 메서드를 가졌는지 빌드 때 확인. 화면: 남긴 작업 트리 목록에 "에이전트를 멈췄다"·"아직 돈다: 이유"(8개 언어) |
| F27 시험 | 엔진 `TestCleanupKeepsOrPreservesUnsavedWork`: dry run은 `would_stop`만 알리고 멈추지 않는다. 정리는 남긴 트리의 에이전트를 멈추고(`stopped`), 지운 트리는 따로 멈추지 않는다. 다시 정리하면 멈출 것이 없다. 엔진 `TestCleanupCancelledRun`: 일하는 세션은 `kept`·"still working"으로 멈추지 않는다. 멈추기 실패는 이유를 남긴다. 그 뒤 멈춘다. AO `TestStopAgentKeepsTheSessionAndItsWorkTree`: 세션이 없으면 아무것도 없다. 멈추면 세션은 끝나지 않고 에이전트만 끝나며(`exited`), 남긴 변경 그대로, 엔진에는 `gone`. 다시 부르면 AO를 부르지 않는다. 그 뒤 제거는 세션을 끝내고 트리를 지운다. 그 사이 스스로 끝난 에이전트는 오류가 아니다. AO가 거부하면 오류. `TestAOSessionsMarksEngineSends`: `ExitAgent`의 오류가 전달된다. 화면 시험 하나: 남긴 트리 둘에 각각 "멈췄다"와 "아직 돈다: 이유" |
| F28 문구 | 화면의 "새 계획 버전 요청" 문구는 요청을 보낸 때의 Run 상태(계획 digest, 이행 상태·digest, 요청 가능 여부, 그 Run의 실패한 계획 요청)와 묶인다. 그 상태가 바뀌면 지워지고, 같은 상태로 돌아와도(거두기) 다시 나오지 않는다. 화면 시험 하나: 요청 → 문구 → 제안이 옴 → 사라짐 → 거두기 → 요청 버튼은 다시, 문구는 없음 |
| F28 알림 | 원인: 14차 원장에 `FinalPackageBuilt`가 둘(seq 51, 재구성 뒤 59). 서비스는 Run의 적용 승인 결정을 첫 태스크 세션(T01, `b12-sample-1`)의 알림으로 보내고(CL-60), source key `…:run:apply:51`·`…:apply:59`가 달라 AO가 둘 다 새 알림으로 남겼다(AO는 같은 key의 읽지 않은 알림만 하나로 본다). 고침: 결정이 바뀌면 앞의 알림을 닫고 새로 보낸다. 같은 세션에 다른 결정이 열려 있으면 닫지 않는다. 시험 `TestServiceNotifiesRunDecisions`: 패키지가 다시 만들어지면 순서가 "알림 apply:20, 닫기, 알림 apply:26". Run 보류 중에 태스크가 다시 보류되면 닫지 않는다. 시험 `TestServiceNotifiesTaskDecisions`: 다시 보류된 태스크도 닫고 새로 보낸다 |
| 시험 묶음 | 엔진 전체(`go test -timeout 90m ./...`) 25개 패키지 통과(engine 874.5초). AO: 세션 어댑터 패키지 전체 통과, daemon의 관리 실행 시험 통과, `go vet`(서비스·어댑터·daemon)과 `go build ./...` 통과. 화면: `ManagedRunsView.test.tsx` 60개 통과(58 → 60). i18n 두 시험과 새 버전 hook 시험 24개 통과. 타입 검사 통과 |
| AO patch | patch 작업 트리 HEAD `820c38216d`(b74), tree `896f379c71fd7245790d4b80113e3df117e90269`. `package_check.sh e16e6f002 820c38216d`: patch 64개 적용, tree가 작업 트리 HEAD와 같다. `ao.exe` 빌드, 서비스(105.1초)·HTTP(9.7초) 시험 통과, PACKAGE CHECK OK |
| 실측 빌드 | `b12/bin/ao.exe`를 b74와 CL-153의 엔진까지로 다시 빌드했다(12-20 12:50). 띄워 보지 않았다 |
| 하지 않은 것 | 실제 daemon에서의 확인: 재구성 뒤 "Changes", 정리 뒤 남은 Codex 프로세스, 문구, 알림 수. 다음 화면 실측에서 본다. API 설명(`openapi.yaml`)의 정리 항목 문장은 바꾸지 않았다: 주요 필드만 적는 문장이고, 바꾸면 생성 스펙을 다시 만들어야 한다 |

진척: 값 그대로. F26·F27·F28은 14차 실측이 찾은 작은 결함이고, 이번에 B09·B10의 남은 것에서 빠진다. 실제 daemon 확인은 다음 실측의 몫이다. Σ 3073, 96.03%. 수용 시험 87% 그대로.

### 6.101 15차 실측: b74의 실제 daemon 확인, 정리가 남긴 작업 트리의 에이전트, 계획 라운드가 다한 새 버전 요청 (2026-12-20, 새 PC)

사용자가 "b74 화면 실측"을 고르고 시나리오를 "미리 허락"했다: origin 허용, 계획 에이전트 호출 최대 3번, 계획·새 버전·적용 승인, 대상 이동, 정리. 절차는 runbook 26절이고, Run은 `run-plan-7e15efb96b4f`이다.

계획에서 벗어난 곳은 두 번 따로 물었다.
- 두 번째 새 버전 요청에 계획 에이전트가 질문했을 때: 사용자 결정은 "답하고 한 번 더"(호출 4·5번째).
- 정리 미리 보기에 남는 작업 트리가 없었을 때: 사용자 결정은 "파일 넣고 확인".

구독 사용:
- 계획 에이전트(`claude -p`) 5번:
  - 처음 계획 1번
  - 새 버전 1 한 번(거둠)
  - 새 버전 2 두 번(질문, 답 뒤의 제안)
  - 새 버전 3 한 번(라운드가 다해 거부됨, F31)
- Codex worker attempt 3개: T01 둘, T02 하나.
- Claude 리뷰 3번.

| 항목 | 결과 |
|---|---|
| 준비 | 14차 데이터를 `.ao-e2e.pre15`로 보관했다. `setup -MaxWorkers 2`, 검증 상한 2, 격리 확인 5/5. `start -AllowOrigin http://localhost:5199`, `register`. 13차·14차 worker의 Codex 세션 9개는 사용자 결정으로 `codex archive`로 보관했다(실패 0) |
| 계획 | 요청(요구 3개, .5 처리까지 정함)은 드라이버로 보냈다: 웹 모드 양식의 프로젝트 목록이 견본이다. 18초 뒤 계획이 나왔고 태스크는 1개였다(T01이 세 모듈을 모두 맡음). 화면 "Approve plan"(16:14:32) |
| 새 버전 1과 거두기 (F28 문구) | 화면 "Ask for a new plan version"(T01을 나누고, 반올림은 T02, power는 T03으로) → 21초 뒤 제안(seq 8): 다시 T01, 추가 T02·T03, 끝낼 attempt T01/att-12edd46d7b19, 멈춤 T01. 제안이 오자 "A new plan version was requested…" 문구가 사라졌다. 화면 "Withdraw plan version"(seq 9) 뒤에도 문구는 다시 나오지 않았다 |
| 새 버전 2와 질문 | 같은 의견으로 다시 요청(16:15:24) → 13초 뒤 계획 에이전트가 제안 대신 질문했다(`needs_input`). 질문은 2개다: power가 요구에 없으니 REQ-04를 더할지 뺄지, 더한다면 경계값을 어떻게 할지. 화면 "Plan requests"에 "Needs your answer"와 질문, 답 칸이 나왔다. 그동안 Run의 계획 구역에는 "…it is proposed for your approval…" 문구가 남았다(F30). 화면에서 "T03은 빼고 T01·T02만"으로 답했다(16:20:17) → 19초 뒤 제안(seq 19): 다시 T01, 추가 T02, T01의 결과를 통합에서 뺌. 제안이 오자 문구가 사라졌다 |
| 최종 패키지 뒤의 이행 | 질문을 기다리는 사이 T01이 끝나 첫 최종 패키지(seq 18)가 나왔다. 계획 승인부터 2분 20초다. 화면 "Approve plan version"(seq 20) → 같은 순간 `ManifestRebuilt`·`PlanMigrated`(seq 21·22). 단계가 적용 대기에서 실행으로 돌아가고 T01 att-2와 T02 att-1이 시작했다. 앞의 적용 승인 알림은 결정이 없어지자 닫혔다(열린 알림 0) |
| 새 버전 3 (F31) | T02가 일하는 동안 작은 새 버전을 요청했다(16:21:11, T02의 시험에 ±0.5를 더함). 계획 에이전트는 돌아서 제안을 냈다(출력 3,497바이트). 그러나 엔진이 `engine: budget exhausted: planning rounds`로 거부했다(요청부터 15초). 화면 "Plan requests"에 "Failed"와 그 문장이 나오고, 문구는 사라졌다. 라운드 3은 처음 계획, 새 버전 1(거둔 것도 듦), 새 버전 2(질문과 답은 한 라운드)다 |
| 최종 패키지 2 | 16:24:20(seq 43). 검증이 메모리 때문에 약 2분 기다렸다(16:22:20~16:24:16). commit 여유 8.4~10.8 GB에서 작업 2 GB를 빼면 바닥 8,192 MB 아래였다. T01 att-2의 세션 `b12-sample-2`에 새 알림이 왔다 |
| 대상 이동과 재구성 (F26) | 시험 저장소 `main`에 README 한 줄을 commit했다(`7ae3cb9`, 16:24:41). 3초 뒤 `UnmanagedObserved`, 화면에 "Activity outside this run". 화면 "Approve apply"(기본, seq 45) → `ApplyFailed`(적용 전 거부) → `ManifestRebuilt` → 새 패키지(seq 51, 거부부터 9초). 화면 문장은 F24의 "…the new package is ready: approve it here, or cancel the run." 화면 "Changes"는 재구성 전과 같은 6개다(`calc` 3, `tests` 3). README는 없다. diff API의 `base`는 `7ae3cb9`(패키지의 `expected_target_sha`)이고 `final`은 true |
| 알림 (F28, F29) | 재구성 뒤 새 알림(16:25:15)을 보내기 전에 앞의 알림(16:24:20)이 닫혔다. 열린 알림은 1이다. 그러나 AO는 닫힌 알림도 읽지 않은 알림으로 센다. 종 단추는 "3 unread notifications"였고, 알림 창에는 "b12-sample-2 needs your input" 두 줄과 b12-sample-1 한 줄이 있었다(F29) |
| 적용 | 화면 "Approve apply"(기본, seq 52) → `ApplyCompleted{A1, verified}`(2초). `main`이 `7ae3cb9` → `197e6b7`로 옮겨졌다. 꺼낸 `main`에서 pytest 8개 통과. README commit은 조상으로 남는다. 열린 알림 0 |
| 정리 (F27) | 드라이버 `cleanup -DryRun`에서는 작업 트리 3개가 모두 제거 대상이었다. 이행으로 끝난 T01 att-1도 변경이 스냅숏에 있었기 때문이다. 그 세션 `b12-sample-1`은 `idle`이고, Codex 프로세스(16:14:35부터)가 살아 있었다. 사용자 결정으로 그 작업 트리에 저장하지 않은 파일 하나(`scratch_note.txt`)를 넣었다. dry run은 `kept`("changes that no snapshot of the run holds")와 `agent` `would_stop`이었다. 화면 "Clean up work trees"(seq 54) → "Removed 2, kept 1.", 남긴 줄 아래 "Its agent was stopped; the session and the work tree stay." 원장 항목은 `agent: stopped`다. 그 Codex 프로세스가 끝났다. 세션 `b12-sample-1`은 `exited`(종료되지 않음)이고, 작업 트리와 넣은 파일은 남았다. 지운 두 작업 트리의 세션은 `terminated`이고, 시험 데이터의 Codex 프로세스는 0이다 |
| host | commit 여유 8.4~13.6 GB. 검증 두 개가 같이 돈 표본은 없다: 후보 검증 병렬은 이번에도 보지 못했다 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본): `http://localhost:5199`·`http://127.0.0.1:5199`는 403, `app://renderer`는 200 → `stop`. 포트 3911·5199 비어 있음 |
| 기록 | `b12\logs\facts-run15-ui.txt`(54건), `samples-run15-ui.jsonl`(340), `sse-run15-ui.log`(393줄) |
| 찾은 것 | 자세한 것은 runbook 19절 표다. F29: AO가 닫은 알림도 읽지 않은 알림으로 남겨, 재구성으로 바뀐 결정의 알림이 종 단추 수와 알림 창에 두 번 보인다(데이터의 열린 알림은 1). F30: 새 버전 요청에 계획 에이전트가 질문하는 동안 Run의 계획 구역에 "it is proposed for your approval" 문구가 남는다("Plan requests"에는 "Needs your answer"). F31: 계획 라운드가 다해도 "Ask for a new plan version"이 열려 있다. 엔진은 계획 에이전트가 돈 뒤에야 거부해 구독 호출 하나가 버려지고, 남은 라운드도 화면에 없다 |
| 하지 않은 것 | 기본 daemon을 다시 띄운 동안 `exited` 세션이 다시 뜨지 않는지 보지 않았다(AO `RestoreAll`이 종료된 세션만 되살린다는 코드 근거만 있음). 화면 양식으로 보내는 처음 요청과 OS 알림(웹 모드). 이번 worker의 Codex 세션 3개 보관(사용자에게 물음) |

진척:
- B12 89 → 90: b74를 실제 daemon에서 확인했다(재구성 뒤 변경, 남긴 작업 트리의 에이전트, 문구, 알림). 적용 대기 중의 이행과 계획 라운드 소진도 실제 경로로 봤다.
- B09, B10, B16, 계획 에이전트는 그대로다. F26·F27·F28의 실제 확인은 이미 뺀 남은 것의 근거다. 새로 찾은 F29(B16), F30(B10), F31(계획 에이전트)이 남은 것에 더해진다.

Σ 3075, 96.09%. 수용 시험 87% 그대로.

### 6.102 바뀐 결정의 앞 알림, 질문 중의 요청 문구, 계획 라운드가 다한 Run: F29·F30·F31 (2026-12-20, 새 PC, CL-154)

사용자가 15차 실측(6.101)이 찾은 F29·F30·F31을 고치기로 했다. F29는 "교체한 알림만 읽음 처리"를 골랐다. 결정은 CL-154다.
- 엔진 모듈: 남은 계획 라운드를 읽는 `Controller.PlanningRoundsLeft`.
- AO patch: `b75_managedrun_replaced_notices_planning_rounds.patch`(24개 파일).
- 구독 사용 없음. 엔진 전체 시험, AO 시험, package_check는 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| F29 바꾼 것 | AO `notify.Manager.ResolveReplaced`: 세션의 열린 알림을 닫고 읽음으로 표시한 뒤 읽음인 행을 "resolved"로 보낸다. 저장소가 읽음 표시를 못 하면 `Resolve`와 같고, 실패하면 닫힌 채 읽지 않은 행을 보내고 오류. 서비스는 바뀐 결정의 앞 알림에만 쓴다(`ReplacedResolver`), 끝난 결정은 전처럼 `Resolve`. 화면의 알림 캐시는 읽음이 된 행을 읽지 않은 목록에서 빼고 수를 줄인다. daemon은 둘의 메서드를 빌드 때 확인 |
| F29 시험 | AO `TestManagerResolveReplacedMarksTheClosedRowsRead`: 바뀐 세션의 행만 닫히고 읽음, 사건의 행도 읽음, 다시 부르면 읽음 표시를 다시 하지 않음, `Resolve`는 읽지 않음으로 둠. `TestManagerResolveReplacedFailures`: 읽음 표시 실패는 닫힌 채 읽지 않은 행을 보내고 오류, PR·빈 세션·모르는 종류는 거부, 읽음 표시가 없는 저장소는 `Resolve`처럼. 서비스 `TestServiceClosesReplacedNoticesAsRead`: 순서가 "알림 apply:20, 교체 닫기, 알림 apply:26, 닫기"(끝난 결정은 보통 닫기). 화면 `notifications.test.ts` 하나: 읽음으로 닫힌 행이 읽지 않은 목록과 수에서 빠지고 이력에는 읽음으로 남음, 다른 알림의 수는 그대로 |
| F30 바꾼 것 | 화면의 "새 계획 버전 요청" 문구가 묶인 Run 상태에, 그 Run의 계획 요청 가운데 답을 기다리는 것(id와 갱신 시각)을 더했다 |
| F30 시험 | 화면 시험 하나: 요청 → 문구 → 계획 요청이 `needs_input` → 사라짐 → 답한 뒤 `planning` → 다시 나오지 않음. 고치기 전 코드에서는 문구가 남는다(묶인 상태가 바뀌지 않음) |
| F31 바꾼 것 | 엔진 `PlanningRoundsLeft`. 서비스 `StartPlan`이 Run의 계획을 다시 청할 때 남은 라운드가 0이면 `409 MANAGED_RUN_PRECONDITION`으로 거부(계획 에이전트를 부르지 않고 계획 요청도 남지 않음). Run 상세의 `planningRoundsLeft`(계획을 받을 수 있는 Run에만). 생성 스펙과 화면 타입에 한 필드. 화면은 0이면 양식 대신 안내(승인 전·실행 중 두 문장, 8개 언어) |
| F31 시험 | 엔진 `TestProposePlanLimits`: 남은 라운드 2 → 두 번 제안 뒤 0 → 거부된 넷째 뒤에도 0 → 1을 더 주면 1, 모르는 Run은 `ErrUnknownRun`. `TestPlanMigrationCommands`: 새 버전 제안 뒤 1, 그다음 0. 서비스 `TestServicePlanRepairsAsksAndRevises`: 첫 계획 뒤 상세가 2, 세 번 제안 뒤 0, 넷째 요청은 "no planning rounds left"로 거부되고 계획 에이전트 호출 수가 그대로, 계획 요청이 없음, 승인한 뒤에도 0. `TestServicePlansANewVersionOfAWorkingRun`: 취소된 Run에는 값이 없음. 화면 시험 하나: 실행 중 0이면 새 버전 양식 대신 안내, 승인 전 0이면 재계획 양식 대신 안내, 1이면 양식 |
| 시험 묶음 | 엔진 전체(`go test -timeout 90m ./...`) 25개 패키지 통과(engine 886.6초). AO: 서비스(126.5초), 알림, HTTP와 생성 스펙(`apispec`·`specgen`), SQLite 저장소 통과. `httpd/controllers`는 Windows의 알려진 실패 4개(회귀 스크립트의 `HTTP_KNOWN`: 경로·symlink 권한·이름 바꾸기·git URL)만 실패하고, 그 넷을 빼면 통과. `go build ./...`, `go vet`(알림·서비스·daemon), daemon 시험 빌드 통과. 화면: `ManagedRunsView.test.tsx` 62개(60 → 62), `notifications.test.ts` 44개(43 → 44), i18n·알림 창·hook 시험 88개 파일 823개 통과. 타입 검사 통과 |
| AO patch | patch 작업 트리 HEAD `7bb3d30af4`(b75), tree `3827a774d4178f355c25812ffa14c514b0e571f2`. `package_check.sh e16e6f002 7bb3d30af4`: patch 65개 적용, tree가 작업 트리 HEAD와 같다. `ao.exe` 빌드, 서비스(100.5초)·HTTP(9.5초) 시험 통과, PACKAGE CHECK OK |
| 실측 빌드 | `b12/bin/ao.exe`를 b75와 CL-154의 엔진까지로 다시 빌드했다(12-20 20:56). 띄워 보지 않았다 |
| 하지 않은 것 | 실제 daemon에서의 확인: 재구성 뒤 종 단추의 수, 질문 중의 문구, 라운드가 다한 Run의 화면. 다음 화면 실측에서 본다. 이미 질문을 기다리는 요청에 답하는 것은 라운드를 보지 않는다(질문 중에 다른 요청이 마지막 라운드를 쓰는 드문 경우) |

진척: 값 그대로. F29·F30·F31은 15차 실측이 찾은 작은 결함이고, 이번에 B16·B10·B18의 남은 것에서 빠진다. 실제 daemon 확인은 다음 실측의 몫이다. Σ 3075, 96.09%. 수용 시험 87% 그대로.

### 6.103 worker 세션의 변화로 Run을 바로 깨움: B01 CDC (2026-12-21, 새 PC, CL-155)

사용자의 "이어서 진행해줘"에 따라, 결정 없이 할 수 있는 B01의 남은 공백을 메웠다. 결정은 CL-155다.
- 엔진: 바꾸지 않음.
- AO patch: `b76_managedrun_session_change_wake.patch`(6개 파일).
- 구독 사용 없음. AO 시험과 package_check는 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | 서비스의 새 의존 `Deps.SessionChanges`: AO의 세션 변경(CDC `session_updated`)을 받아, 그 세션에서 worker turn이 열린 Run을 바로 Step한다. 세션 → Run 표는 각 Step 뒤의 관측(`observeWorkerWaits`)이 채우고, 끝난 Run은 비운다. 구독자는 세션 ID를 버퍼(64)에 넣기만 하고 넘치면 버린다(주기가 덮음). 3초 Step 주기는 그대로. daemon은 CDC 파이프의 broadcaster를 넘기고 `session_updated`만 거른다(`managedRunSessionChanges`), 서비스가 멈추면 구독을 푼다 |
| 서비스 시험 | `TestSessionChangeStepsTheRunOfItsOpenTurn`: Step 주기를 1시간으로 둔 Run에서 계획 승인 → turn이 열림 → 그 세션이 표에 남음 → turn을 끝내도 Run은 보지 못함(300 ms) → 다른 세션의 신호로도 보지 못함(300 ms) → 그 세션의 신호로 바로 turn이 닫힘 → 표가 빔 → 서비스를 멈추면 구독이 풀림. 깨우기를 끈 코드로는 실패했다(변이 확인: "a change of the turn's session did not step the run"). 5회 반복 통과 |
| daemon 시험 | `TestManagedRunSessionChangesPassesUpdatedSessionsFromTheFeed`: 실제 SQLite 저장소와 CDC 파이프(`startCDC`)에서 세션의 활동을 idle로 바꾸면 그 세션 ID가 넘어온다. 새 세션(`session_created`)은 넘어오지 않고, 구독을 푼 뒤의 변경도 넘어오지 않는다. 피드가 없으면 구독도 없다 |
| 시험 묶음 | AO `internal/service/managedrun` 통과(161.8초, 기존 worker 요청 표시 시험 포함). `internal/daemon`은 Windows의 알려진 실패 하나(`TestStabilizeWorkingDirectoryChdirsToDataDir`, 회귀 스크립트의 `DAEMON_KNOWN`: 프로세스의 작업 폴더가 된 임시 폴더를 지우지 못함)만 실패하고, 그것을 빼면 통과(12.1초). `go build ./...`, `go vet`(서비스·daemon), gofmt 통과 |
| AO patch | patch 작업 트리 HEAD `c922929add`(b76), tree `35bb40caabe2680d65815148bd3ff41d04af7263`. `package_check.sh e16e6f002 c922929add`: patch 66개 적용, tree가 작업 트리 HEAD와 같다. `ao.exe` 빌드, 서비스(90.6초)·HTTP(14.5초) 시험 통과, PACKAGE CHECK OK |
| 실측 빌드 | `b12/bin/ao.exe`를 b76까지로 다시 빌드했다(12-21 00:17). 띄워 보지 않았다 |
| 하지 않은 것 | 실제 daemon에서 turn의 끝을 아는 지연 보기(다음 실측 때). 관측 전에 끝난 아주 짧은 turn과 버퍼를 넘친 신호는 전처럼 주기(3초)로 본다 |

진척: B01 95 → 97(시험 근거: 서비스 시험과 실제 SQLite·CDC 파이프의 daemon 시험. 실제 daemon 확인이 남아 다른 시험 근거의 공백과 같이 2만 올렸다). Σ 3075 → 3079, 96.09% → 96.22%. 수용 시험 87% 그대로.

### 6.104 16차 실측: b75·b76의 실제 daemon 확인, 라운드가 다한 Run, 재구성 뒤의 알림 (2026-12-21, 새 PC)

사용자가 "실측 진행"을 고르고 시나리오를 "미리 허락"했다: origin 허용, 계획 에이전트 호출 최대 4번, 계획 승인, 새 버전 거두기, 시험 저장소의 owner commit과 적용 승인, 정리. 절차는 runbook 27절이고, Run은 `run-plan-0a0501984a37`이다. 계획에서 벗어난 곳은 없었다.

구독 사용:
- 계획 에이전트(`claude -p`) 4번:
  - 처음 계획 1번
  - 새 버전 A 두 번(질문, 답 뒤의 제안)
  - 새 버전 B 한 번
  - 라운드가 다한 뒤의 요청(API)은 계획 에이전트를 부르지 않았다.
- Codex worker attempt 1개(T01).
- Claude 리뷰 1번.

| 항목 | 결과 |
|---|---|
| 준비 | 15차 데이터를 `.ao-e2e.pre16`으로 보관했다. `B12_CODEX_DIR`(Codex 앱의 codex 0.166.0-alpha.6)를 두고 `setup -MaxWorkers 2`, 검증 상한 2, 격리 확인 5/5. `start -AllowOrigin http://localhost:5199`(그 origin 200, `http://127.0.0.1:5199` 403), `register`. `ao.exe`는 b76까지(12-21 00:17). 이 세션은 데스크톱 앱 창에 열려 있지 않아 Browser 창이 가려진 채였다. 화면은 페이지의 글과 접근성 트리로 읽었고, 지연은 원장과 AO DB의 시각으로 쟀다 |
| 계획 | 요청(15차와 같은 요구 3개)은 드라이버로 보냈다. 20초 뒤 계획이 나왔고 태스크는 1개였다. Run 상세의 `planningRoundsLeft`는 2. 화면 "Approve plan"(00:46:15) |
| 새 버전 A와 질문 (F30) | T01이 일하는 동안 화면 "Ask for a new plan version"(T01을 나누고 power를 T03으로) → "A new plan version was requested: it is proposed for your approval…" 문구가 나왔다. 22초 뒤 계획 에이전트가 제안 대신 질문했다(power가 요구에 없음, 음수 지수·0의 0제곱·실수 처리). 질문을 기다리는 동안 Run의 계획 구역에서 문구가 사라졌다. "Plan requests"에는 "Needs your answer"와 질문이 나왔다. 화면에서 "power는 더하지 않음, 곱셈·나눗셈은 T01, 반올림은 T02"로 답했다. 다시 계획하는 동안에도, 제안(seq 8)이 온 뒤에도 문구는 다시 나오지 않았다. 남은 라운드 1. 화면 "Withdraw plan version"(seq 9) |
| 새 버전 B와 라운드 소진 (F31) | 요구 안의 작은 요청(T01만 나누기) → 16초 뒤 제안(seq 13), 남은 라운드 0 → 화면 "Withdraw plan version"(seq 14). 요청 양식이 사라지고 "This run's planning rounds are used up: no new plan version can be asked for. The run goes on under the plan in force."가 나왔다. 드라이버로 한 번 더 요청하자 `409 MANAGED_RUN_PRECONDITION`("…has no planning rounds left…")이 209 ms에 왔다. 계획 요청 수는 3 그대로였다(계획 에이전트를 부르지 않음) |
| turn 끝을 아는 지연 (b76) | T01의 turn은 15:48:11.594(AO의 turn 끝)에 끝났고, Run의 `CompletionReported`는 15:48:11.810에 남았다: 0.216초. 13~15차(3초 주기, turn 12개)는 0.05~3.94초, 평균 약 1.5초였다. AO의 `conversation_turns.completed_at`과 원장의 시각을 읽기 전용 SQLite로 비교했다 |
| CDC 신호의 수 (F33) | 그 worker 세션의 `session_updated`가 turn 동안 약 120번 왔다(15:46:23~15:48:11, 바쁠 때 1초에 여러 번). 세션 표의 trigger뿐 아니라 대화 기록의 trigger도 같은 종류를 낸다(payload에 `conversationId`). b76은 그때마다 Run을 깨운다. 그래서 turn 동안 Run의 Step이 3초 주기보다 훨씬 잦고, Step마다 git 읽기가 더해진다 |
| 최종 패키지 | T01의 turn 1분 46초(15:46:25~15:48:11), 후보 검증 24개 통과, Claude 리뷰 approve(지적 없음, 약 23초). 통합 검증은 후보 결과를 다시 썼고, 최종 패키지는 seq 20(15:48:41)이다. 계획 승인부터 2분 26초 |
| 대상 이동과 재구성, 알림 (F32) | 패키지 뒤 종 단추는 "1 unread notifications"였다(읽지 않음 1, 열림 1). 시험 저장소 `main`에 README 한 줄을 commit했다(`308c151`) → `UnmanagedObserved`(seq 21), 화면에 "Activity outside this run". 화면 "Approve apply" → `ApplyFailed`(seq 23, "not at the approved base") → `ManifestRebuilt`(seq 24) → 새 패키지(seq 28, 거부부터 5초). 그러나 종 단추는 "2 unread notifications"였다. 앞의 알림은 15:50:02.23에 닫혔지만 읽지 않음 그대로다. 재구성 동안 Run의 단계가 적용 대기를 떠나(`integrating`) 서비스가 그 알림을 결정이 끝난 것으로 닫았다(`Resolve`). 새 패키지의 알림(15:50:06.74)은 바꿀 앞 알림이 없는 새 결정으로 왔다. b75의 교체 경로(`ResolveReplaced`)는 두 결정을 한 Step에서 볼 때만 탄다 |
| 적용 | 화면 "Approve apply"(seq 29) → `ApplyCompleted{A1, verified}`(1초). `main`이 `308c151` → `091b3bf`로 옮겨졌다. 꺼낸 `main`에서 pytest 24개 통과. 열린 알림 0, 읽지 않음 2 |
| 정리 | 화면 "Clean up work trees"(seq 31): T01 att-1의 작업 트리와 브랜치, 검증용 작업 트리가 지워졌다. 세션은 종료, 시험 데이터의 Codex 프로세스는 0 |
| host | commit 여유 8.1~16.6 GB, RAM 여유 8.4~14.4 GB. 태스크가 하나라 검증 병렬은 볼 수 없었다 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본): `http://localhost:5199`·`http://127.0.0.1:5199`는 403, `app://renderer`는 200 → `stop`. 포트 3911·5199 비어 있음 |
| 기록 | `b12\logs\facts-run16-ui.txt`(31건), `samples-run16-ui.jsonl`(142), `sse-run16-ui.log`(199줄, `managed_run` 47) |
| 찾은 것 | 자세한 것은 runbook 19절 표다. F32: 실제 재구성에서는 앞의 알림이 결정이 끝난 것으로 닫혀 읽지 않음으로 남는다(종 단추 2). F29의 고침(b75)은 같은 Step에서 바뀐 경우만 덮는다. F33: b76이 turn 동안 오는 대화 기록의 `session_updated`마다 Run을 깨워 Step이 지나치게 잦다 |
| 하지 않은 것 | 화면 양식으로 보내는 처음 요청과 OS 알림(웹 모드). 이번 worker의 Codex 세션 1개 보관(사용자에게 물음) |

진척:
- B12 90 → 91: b75(F30, F31)와 b76을 실제 daemon과 화면에서 확인했다. 라운드가 다한 Run의 API 거부도 실제 경로로 봤다.
- B10과 계획 에이전트는 그대로다. F30·F31의 실제 확인은 이미 뺀 남은 것의 근거다.
- B16은 그대로이고, 남은 것에 F32가 더해진다.
- B01은 97 그대로다. 실제 지연 확인은 남은 것에서 빠지고, F33이 더해진다.

Σ 3079 → 3081, 96.22% → 96.28%. 수용 시험 87% 그대로.

### 6.105 재구성으로 바뀐 적용 승인의 알림, 세션 활동 상태가 바뀔 때만 깨움: F32·F33 (2026-12-21, 새 PC, CL-156)

사용자가 16차 실측(6.104)이 찾은 F32·F33을 고치기로 했다. 결정은 CL-156이다.
- 엔진: 바꾸지 않음.
- AO patch: `b77_managedrun_rebuild_notice_session_wake_filter.patch`(4개 파일).
- 구독 사용 없음. AO 시험과 package_check는 작업공간 자원 예약(CPU 4)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| F32 바꾼 것 | 서비스의 알림 맞추기(`syncNotices`): Run이 거부된 적용 뒤 다시 짜이는 동안(`ApplyFailed`가 남고 안내가 `rebased`, 끝나지 않은 Run) 적용 승인의 알림을 그대로 둔다. 새 패키지나 보류가 오면 CL-154의 교체 경로가 앞 알림을 읽음으로 닫는다 |
| F32 시험 | `TestServiceKeepsTheApplyNoticeWhileTheRunIsRebuilt`: 패키지(seq 20) → 적용 거부(`target_moved`) → 재구성 중(`integrating`, `rebased`, 두 번 관측) → 새 패키지(seq 28) → 적용. 호출은 "알림 apply:20, 교체 닫기, 알림 apply:28, 닫기"다. 재구성 중 취소는 "알림, 닫기", 재구성 뒤 보류는 "알림, 교체 닫기, 알림 held", 소유자가 태스크를 다시 열면 "알림, 닫기". 조건을 끈 코드로는 16차와 같은 "알림, 닫기, 알림, 닫기"가 되어 실패했다(변이 확인). 16차의 원장 31건을 엔진 `fact.Derive`로 다시 읽어, seq 24~27이 `integrating`·적용 실패 남음·`rebased`이고 seq 28에서 적용 대기·실패 없음이 되는 것을 확인했다(임시 시험, 남기지 않음) |
| F33 바꾼 것 | daemon의 구독(`managedRunSessionChanges`)이 세션마다 마지막 활동 상태와 끝을 기억하고, 바뀐 신호만 서비스에 넘긴다. 처음 보는 세션은 넘기고, 활동 상태가 없는 신호는 넘기지 않는다 |
| F33 시험 | `TestSessionStatesPassOnlyChangesOfTheActivityState`: 16차의 세 가지 payload(세션 행, 대화 기록, ID만)로 처음 본 것, 같은 상태의 대화 신호, 일함·쉼·묻기·나감·끝남, 같은 끝의 반복, 깨진 JSON을 본다. `TestManagedRunSessionChangesPassesUpdatedSessionsFromTheFeed`(실제 SQLite와 CDC 파이프): 쉼으로 바뀌면 넘기고, 고정(pin)만 바뀐 갱신은 넘기지 않고, 일함으로 바뀌면 넘긴다. 거르기를 끈 코드로는 "pinning changed no state"로 실패했다(변이 확인). 16차의 신호 125개에 이 거르기를 적용하면 5개다 |
| 시험 묶음 | AO `internal/service/managedrun`(92.7초), `internal/daemon`(8.0초, Windows의 알려진 실패 `TestStabilizeWorkingDirectoryChdirsToDataDir`는 뺌), `internal/notify`(0.5초) 통과. `go build ./...`, `go vet`(서비스·daemon), gofmt 통과 |
| AO patch | patch 작업 트리 HEAD `a524f8bc9a`(b77), tree `6ca1c9bb8829599a4bdee9f0587cd857f9ea582c`. `package_check.sh e16e6f002 a524f8bc9a`: patch 67개 적용, tree가 작업 트리 HEAD와 같다. `ao.exe` 빌드, 서비스(98.3초)·HTTP(9.4초) 시험 통과, PACKAGE CHECK OK |
| 실측 빌드 | `b12/bin/ao.exe`를 b77까지로 다시 빌드했다(12-21 01:10). 띄워 보지 않았다 |
| 하지 않은 것 | 실제 daemon에서의 확인: 재구성 뒤 종 단추의 수, turn 동안 Run의 Step 수. 다음 실측에서 본다 |

진척: 값 그대로. F32·F33은 16차 실측이 찾은 작은 결함이고, 이번에 B16·B01의 남은 것에서 빠진다. 실제 daemon 확인은 다음 실측의 몫이다. Σ 3081, 96.28%. 수용 시험 87% 그대로.

### 6.106 17차 실측: b77의 실제 daemon 확인 (2026-12-21, 새 PC)

사용자가 "b77 실측"을 고르고 시나리오를 "미리 허락"했다. 계획에서 벗어난 곳은 없었다.
- Run: `run-plan-56ea7893bd4a`. 16차 데이터는 `~/.ao-e2e.pre17`로 옮겨 두었다.
- 절차: `b12_runbook.md` 28절.
- 구독 사용: 계획 에이전트 1번, Codex attempt 1개, Claude 리뷰 1번.

| 항목 | 결과 |
|---|---|
| 준비 | `setup -MaxWorkers 2` → `host.max_validations` 2 → `isolation-check`(5/5) → `start -AllowOrigin http://localhost:5199`(그 origin 200, `127.0.0.1:5199` 403) → `register` |
| 계획 | 드라이버로 같은 요구 3개를 보냈다(12:55:30). 23초 뒤 태스크 1개의 계획이 나왔고 질문은 없었다. 화면 "Approve plan" |
| turn 끝의 지연(b76, F33의 거르기와 함께) | T01의 turn이 03:57:54.065(UTC)에 끝나고 0.173초 뒤 원장에 `CompletionReported`(seq 8)가 남았다. 16차는 0.216초, 13~15차는 평균 약 1.5초였다 |
| 거르기를 지난 신호(F33) | 그 worker 세션의 `session_updated`는 137개다(turn 1분 34초 동안 124개). daemon의 거르기 규칙을 AO 변경 기록(`change_log`)에 그대로 적용하면 지나는 것은 5개다: 처음 본 쉼, 일함, turn 끝의 쉼, 정리 때의 나감 두 번(끝 표시 전후). 읽기 전용으로 셌다. daemon은 넘긴 수를 따로 남기지 않아 Run의 Step 수는 직접 세지 못했다 |
| 최종 패키지 | 12:58:16(seq 16). 종 단추 "1 unread notifications"(`…:run:apply:16`) |
| 대상 이동 | 12:58:58에 시험 저장소 `main`에 README 한 줄을 commit했다(adc82b5 → 6f5e415). 1초 뒤 원장에 `UnmanagedObserved`(seq 17)가 남고, 화면 "Activity outside this run"에 이동이 보였다 |
| 재구성 뒤 알림(F32) | 화면 "Approve apply"(12:59:20) → 거부(`ApplyFailed`, seq 19) → 재구성(seq 20~23) → 새 패키지(seq 24, 12:59:24.810). 재구성 동안 앞 알림(apply:16)은 열린 채였다. 12:59:24.885에 새 알림(apply:24)과 함께 읽음으로 닫혔다. API `unreadCount` 1, `unresolvedCount` 1, 종 단추 "1 unread notifications"(16차는 2) |
| 적용 | 다시 화면 "Approve apply"(A1) → `main` 6f5e415 → 1a9910c(소유자 commit 위). pytest 6개 통과. `python -I`로는 pytest를 찾지 못해 보통 모드로 돌렸다 |
| 적용 뒤 알림 | apply:24는 닫히고 읽지 않음으로 남아 종 단추는 1이다. CL-154의 사용자 결정 "교체한 알림만 읽음 처리"대로다: 끝난 결정의 알림은 닫기만 한다 |
| 정리 | 화면 "Clean up work trees" → `WorkspacesCleaned`(seq 27). 작업 트리, 브랜치, 검증용 작업 트리가 지워졌다 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본): `localhost:5199`·`127.0.0.1:5199` 403, `app://renderer` 200 → `stop` |
| 기록 | `b12\logs\facts-run17-ui.txt`(27건), `samples-run17-ui.jsonl`(106), `sse-run17-ui.log`(163) |
| 찾은 것 | 없음 |

진척:
- B12 91 → 92. b77을 실제 daemon과 화면에서 확인했다.
- B16과 B01은 그대로다. F32·F33의 실제 확인이 남은 것에서 빠진다.

Σ 3081 → 3083, 96.28% → 96.34%. 수용 시험 87% 그대로.

### 6.107 18차 실측: 실제 Run에서 두 태스크의 후보 검증이 함께 돎 (2026-12-21, 새 PC)

사용자가 "후보 검증 병렬 실측"을 고르고 시나리오를 "미리 허락"했다.
- Run: `run-plan-88df221a56a3`. 17차 데이터는 `~/.ao-e2e.pre18`로 옮겨 두었다.
- 절차: `b12_runbook.md` 29절.
- 구독 사용: 계획 에이전트 1번, Codex attempt 2개, Claude 리뷰 2번.
- 계획에서 벗어난 곳: 시작 전에 다른 프로젝트 세션의 평가(`ai_study:vdss eval`, 자원 예약 13:07~13:10)가 메모리를 써 commit 여유가 4.6 GB였다. 그 프로그램은 건드리지 않고, 계획 에이전트를 부르기 전에 commit 여유가 14 GB 넘게 두 번 이어질 때까지 기다렸다(13:11).

| 항목 | 결과 |
|---|---|
| 준비 | 17차와 같다. 더해서 시험 daemon의 소유자 설정에서 검증 profile `pytest`에 60초를 기다리는 검사(`settle`: `python -I -B -c "import time; time.sleep(60)"`, 필수, 180초 한도)를 더했다. 이 저장소의 pytest는 1초쯤이라, 두 worker가 거의 같은 순간에 끝나지 않으면 검증이 겹칠 수 없다. `host.max_validations` 2 |
| 계획 | 요구 2개(곱셈, 나눗셈)와 "요구마다 태스크 하나, 두 파일은 서로 독립"이라는 메모로 드라이버 요청(13:11:26) → 24초 뒤 태스크 2개(T01 `calc/mul.py`·`tests/test_mul.py`, T02 `calc/div.py`·`tests/test_div.py`)의 계획, 겹침 없음. 화면 "Approve plan" |
| worker 둘 | 기준선(61.2초) 뒤 두 attempt가 함께 시작했다. T02의 turn이 04:13:50.41(UTC)에, T01의 turn이 04:13:59.44에 끝났다. Run이 안 것은 각각 0.206초, 0.202초 뒤다 |
| 후보 검증 병렬 | T02의 후보 검증 04:13:52.7~04:14:53.9(61.2초), T01의 후보 검증 04:14:01.1~04:15:02.2(61.1초). **52.8초 동안 함께 돌았다**: 2초 표본 24개에 활동 `candidate:T01`과 `candidate:T02`가 함께 있고, 화면 머리의 검증 수가 2/2였다. 두 검증은 pool 작업 트리 `run-plan-88df221a56a3`와 `run-plan-88df221a56a3+2`를 따로 썼다. 그동안 commit 여유는 15.4~15.8 GB였다 |
| 메모리 대기 | 13:14:47~13:17:19(한국 시각, 자원 예약 기록)에 같은 다른 세션의 평가가 다시 돌아 commit 여유가 15.6 GB에서 3.2 GB까지 내려갔다. 그동안 T02만 든 통합 검증이 `host_memory`로 기다렸고(화면과 표본에 "commit free 7102 MB; this work 2000 MB, just admitted 1000 MB, floors 4096 / 8192 MB"), T01의 리뷰는 `integration_first`로 그 뒤에 섰다. 그 평가가 끝나고 1~3초 안에 둘 다 들어갔다 |
| 찾은 것 F34 | 그 통합 검증은 2분 16초를 기다린 뒤 T02 후보의 결과를 0 ms로 다시 썼다(`reused_from` val-025a99fc391a). 엔진이 host에 먼저 묻고, 다시 쓸 수 있는지는 그 뒤 runner가 보기 때문이다(`engine/checks.go`의 `check` → `admitValidation`, `validate/runner.go`의 `Prior`). 다시 쓰는 검증은 작업 트리도 메모리도 쓰지 않는데 슬롯과 메모리를 기다리고, 같은 Run의 리뷰도 그 뒤에 세운다 |
| 통합·최종 | T01·T02가 든 통합 검증(61.1초), 최종 검증(61.0초) 통과. 리뷰 둘 모두 approve, 지적 없음 |
| 적용 | 화면 "Approve apply"(A1) → `main` adc82b5 → 6de6366(T02) → 95f97fd(T01). pytest 4개 통과 |
| 정리 | 화면 "Clean up work trees" → `WorkspacesCleaned`(seq 28). 작업 트리, 브랜치, pool 폴더 둘이 지워졌다 |
| 깨우기 거르기 | 두 worker 세션의 `session_updated` 224개(125 + 99) 가운데 거르기를 지나는 것은 10개(세션마다 쉼·일함·쉼·나감·끝 표시의 나감) |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본): `localhost:5199`·`127.0.0.1:5199` 403, `app://renderer` 200 → `stop`. 검증 profile의 60초 검사는 시험 데이터(`~/.ao-e2e`)의 설정에만 있다 |
| 기록 | `b12\logs\facts-run18-ui.txt`(28건), `samples-run18-ui.jsonl`(238), `sse-run18-ui.log`(199) |

진척:
- B12 92 → 93. 실제 Run에서 후보 검증 병렬을 화면과 원장으로 확인했다.
- B06은 99 그대로다. "후보 검증 병렬의 실제 Run 확인"과 "host 용량을 기다리는 통합 검증 동안의 진행"이 남은 것에서 빠지고, F34가 더해진다.

Σ 3083 → 3085, 96.34% → 96.41%. 수용 시험 87% 그대로.

### 6.108 계획 그래프 보기 G0: 화면 patch b78 (2026-12-21, 새 PC, CL-157)

사용자가 블루프린트식 노드 그래프 검토의 첫 단계 G0를 구현하기로 했다. 설계는 `b22_plan_graph_design.md`, 결정은 CL-157이다. P0 밖이다.
- 엔진·daemon·API: 바꾸지 않음. `ao.exe`를 다시 빌드하지 않았다.
- AO patch: `b78_managedrun_plan_graph.patch`(16개 파일, 화면만).
- 구독 사용 없음. package_check와 화면 시험 전체는 작업공간 자원 예약(CPU 4씩)으로 돌렸다.

| 항목 | 결과 |
|---|---|
| 바꾼 것 | Run 상세 "Plan" 구역이 의존이 있는 계획을 그래프로 연다(Graph·List 전환, 태스크 40개를 넘으면 List만). 노드는 태스크, 선은 의존(`contract`는 굵은 선과 산출물 핀, `code`는 실선, `order`는 파선). 계획 승인 대기에는 계획 검사 결과, 승인 뒤에는 태스크 상태·지금 도는 검증과 리뷰·"needs you", 새 버전 알림에는 제안된 문서의 그래프(더해진·바뀐 태스크와 선, 빠지는 태스크). 줌 30~150%와 Fit, 실행 중인 노드의 고리와 들어오는 선의 흐르는 점, 색은 AO 토큰만. List의 의존 줄에 종류와 산출물을 더했다 |
| 배치 시험(13개) | `managedRunPlanLayout.test.ts`: 같은 문서·폭이면 같은 좌표, 끝에 태스크를 더해도 기존 단계 그대로(T-PG1). 배치 함수의 입력은 문서와 폭뿐(T-PG2). 순환·자기 의존·없는 태스크·중복 ID에서도 끝나고 모든 태스크가 그려짐(T-PG3). `contract`는 산출물 핀, `code`·`order`는 머리줄 핀(T-PG4). 선 비교(더해진·빠진 선), 검사 결과의 자리(T-PG6: 태스크, 선, 나머지 목록, 수가 같음), 상태 묶음, 줌 단계와 Fit(T-PG13) |
| 그래프 시험(11개) | `ManagedRunPlanGraph.test.tsx`: 의존 하나가 선 하나이고 종류는 굵기·파선(T-PG4). 접근 가능한 이름에 ID·목표·상태·검사 수·기다리는 태스크(T-PG5). 상태 글·대기 이유·"needs you", 모르는 상태 이름은 그대로(T-PG7). 실행 중 표시는 다섯 상태의 노드와 그리로 들어오는 선에만(T-PG15). 축소 모션이면 흐르는 점이 없고 색은 남음(T-PG9·15). 상태 갱신·선택·줌에 배치 함수가 다시 불리지 않고 좌표가 같음(T-PG2·13). 단추·키보드·Ctrl+휠이 같은 단계, 30~150%, 상자 높이 그대로, 70% 미만에서도 이름 그대로, Fit(T-PG13). 키보드만으로 이동·선택(T-PG9). 새 버전의 구분·선·빠진 태스크(T-PG8). 순환선은 `E-DEP-CYCLE`이 있을 때만 오류(T-PG3). 색 값이 요소와 소스에 없음(T-PG14) |
| 화면 시험(고친 2, 새 4) | `ManagedRunsView.test.tsx`: 의존이 있는 계획은 그래프로, 없는 계획은 List로 열리고 그래프를 다뤄도 명령이 나가지 않음(T-PG10·11). 41개 태스크는 List만(T-PG11). 계획 검사는 승인 대기에서만 그래프에 오르고 실행 중인 Run에는 없음. 실행 상태와 "Decide in Tasks"가 태스크 줄로 초점을 옮김(T-PG7). 새 버전의 그래프는 승인이 가리키는 digest의 문서로만(T-PG8: 다른 digest로 온 문서는 그리지 않음). List의 의존 줄 "After: T01 (code)" |
| 시험 묶음 | 세 시험 파일과 번역 시험(8개 언어 완전성, 하드코딩 글 금지)·hooks 시험: 89개 파일 860건 통과. 프런트 시험 전체(`vitest run`, 568개 파일)도 돌렸다: 538개 파일 9,462건 통과, 30개 파일 204건 실패. 실패는 모두 이 patch가 건드리지 않은 파일이다: macOS·설치·main 프로세스 시험 25개 파일(`scripts/mac-differential-*`, `src/main/*`, `src/shared/cli-link`, `forge.config` 등, Windows에서 맞지 않는 것)과 이 PC의 한국어 로캘·KST에 걸리는 화면 시험 5개 파일(`ArtifactHistory`, `HarnessUpdateNotice`, `ChatTimelineItems`, `ChatWorkspace`, `BillingSection`: "오늘, 오전 8:31"이 `Today,`와 맞지 않는 식). b77에서 같은 묶음을 돌려 대조하지는 않았다. `npm run typecheck`(tsgo) 통과 |
| 화면 확인(개발 서버, 견본 응답) | `ao-renderer-web-daemon` 개발 서버(5199)에서 daemon 없이 관리 실행 경로의 응답만 페이지 안에서 견본으로 바꿔 Run 5개를 띄웠다(승인 대기, 검사 오류, 실행 중 둘, 새 버전). 본 것: ① 승인 대기 그래프(노드 8, 선 11, 검사 경고 표시). ② 그래프 상자가 Run 상세를 넓히던 것을 찾아 고침(CL-157의 11): 고친 뒤 상자 682px 안에서 1,100px 그래프가 스크롤. ③ Fit 62%, 작게 보기, 상자 높이 250px 그대로, 좌표 그대로. Ctrl+휠과 단추가 같은 단계. ④ 실행 중: T02(작업 중)·T03(검증 중)의 고리 animation `plan-graph-live` 1.8초, 들어오는 선 `plan-graph-flow` 1.4초, 선과 테두리가 상태 색. ⑤ 밝은 테마와 어두운 테마에서 바탕·노드·글자·선·상태 색이 토큰 값으로 바뀜. ⑥ 검사 오류 계획: 오류 4·경고 2, 선 `T01>T03`과 순환선 `T08>T07`이 오류 색, 없는 태스크 `? T12`, 묶이지 않은 `E-REQ-UNCOVERED`는 목록. ⑦ 새 버전: 더해진 T09, 바뀐 T04·T06·T08, 더해진 선 4, 빠진 선 `T05>T06`, "Removed in this version: T07". ⑧ "Decide in Tasks"가 태스크 줄(답 입력란)로 초점을 옮김. 그동안 명령 요청 0건, 화면 코드의 콘솔 오류 없음(daemon이 없어 생긴 연결 거부만). 축소 모션의 CSS 규칙이 실린 것을 확인(설정을 켜서 보지는 않았다) |
| AO patch | patch 작업 트리 HEAD `fda29a158f`(b78), tree `49b0971bbdb08cafdee5d630fc968b546d4a4fe5`. `package_check.sh e16e6f002 fda29a158f`: patch 68개 적용, tree가 작업 트리 HEAD와 같다. `ao.exe` 빌드, 서비스(100.0초)·HTTP(9.3초) 시험 통과, PACKAGE CHECK OK |
| 하지 않은 것 | 실제 daemon에 붙인 화면 확인(T-PG12): origin 허용과 계획 승인이 필요해 다음 실측에서 본다. 축소 모션을 OS 설정으로 켠 화면. 포장한 앱(Electron)에서의 확인. 태스크가 많은 실제 계획에서 건너뛰는 선의 읽기(OQ-PG4)와 처음 배율(OQ-PG7) |

진척: 값 그대로. G0은 P0 밖이다(B22). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.109 리뷰어 독립을 모델 회사로 판단: 엔진과 AO patch b79 (2026-12-21, 새 PC, CL-159)

B23 설계 검토가 찾은 F35의 고침이다. 결정과 규칙은 CL-159, 설계는 `b23_account_aware_assignment_design.md` 7절. 구독은 쓰지 않았고 daemon도 띄우지 않았다.

| 항목 | 결과 |
|---|---|
| 고치기 전의 재현 | 규칙 함수 `router.DecideHandoff`를 시험 설정의 이름(`worker-codex`, `worker-claude`, `review-claude`)과 "다른 회사의 리뷰 필수"로 불러 `handoff → worker-claude`를 확인 |
| 새 시험(엔진) | `TestLintReviewerFromAnotherProvider`(6가지), `TestDecideHandoffKeepsTheReviewerIndependent`(5가지), `TestE2EPackageNamesTheReviewersProvider`(다른 회사·같은 회사·모름, 설정을 바꾸고 재구성한 패키지도 같은 말), `TestE2EHandoffKeepsTheReviewIndependent`(필수면 기다림, 아니면 인계하고 패키지에 worker 둘을 적음), `TestE2EPlanNeedsAReviewerOfAnotherProvider`, `TestE2EReviewWaitsForAReviewerOfAnotherProvider`(보류, 같은 설정의 retry는 다시 보류, 고친 설정의 retry는 worker turn 없이 리뷰 1번으로 끝남) |
| 새 시험(AO 서비스) | `TestBindingVendors`, `TestReviewerVendorSetting`, `TestFinalPackageNamesTheVendorsOfTheSettings`(worker가 `codex`인 프로젝트와 `claude-code`인 프로젝트를 서비스로 끝까지 돌려 패키지의 글과 계획 검사를 봄), `TestPolicyRefFollowsTheEnforcedSettings`에 `vendor` 경우 |
| 변이 확인 | 고친 곳 8군데를 하나씩 되돌림(이름으로 견줌 둘, 정책 칸 무시, 리뷰 시작의 보류 없음, retry가 worker로 감, 인계된 worker를 빼고 셈, 패키지가 지금 설정을 씀, 검사에 회사를 넘기지 않음). 8개 모두 시험이 잡음 |
| 엔진 전체 | 25개 패키지 통과, 실패 0(engine 855.2초) |
| AO | 서비스 132.4초, 세션 어댑터 37.1초, daemon 8.8초(알려진 Windows 실패 `TestStabilizeWorkingDirectoryChdirsToDataDir`은 건너뜀), httpd 9.7초, SQLite 저장소 50.7초: 모두 통과 |
| AO patch | patch 작업 트리 HEAD `419f768dfe`(b79), tree `5f6ff3312dc3b228ac004473677ec4319dace159`. `package_check.sh e16e6f002 419f768dfe`: patch 69개 적용, 같은 tree, 빌드, 서비스·httpd 시험 통과, PACKAGE CHECK OK |
| `ao.exe` | 12-21 21:37에 b79까지로 다시 빌드. 띄우지 않았다 |
| 하지 않은 것 | 엔진의 비동기 검증 방식 전체(`MANAGEDRUN_ASYNC_CHECKS=1`, `MANAGEDRUN_RUN_VALIDATIONS=3`)와 회귀 스크립트. AO 서비스 시험은 비동기 방식으로 돈다. 실제 daemon과 실제 Claude worker에서의 확인 |

진척: 값 그대로(찾은 결함의 고침). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.110 19차 실측: 계획 그래프를 실제 daemon의 화면에서 봄, 찾은 F36의 고침 b80 (2026-12-21, 새 PC, CL-160)

사용자가 "계획 그래프 실제 daemon 화면 확인"을 요청하고 범위를 "실행·새 버전까지 보고 취소"로, 계획 검사 표시는 "보지 않음"으로 골랐다. 6.108이 남긴 T-PG12다. P0 밖(B22)이다.
- Run: `run-d50f63c9b23a`(드라이버 계획 nine: 태스크 4개, T03이 T01을 `code`로 기다림). 18차 데이터는 `~/.ao-e2e.pre19`로 옮겨 두었다.
- 절차: `b12_runbook.md` 30절. 설계 문서의 기록: `b22_plan_graph_design.md` 14절.
- `ao.exe`는 실측 때 b77 빌드였다(b78은 화면만). 화면은 개발 서버가 AO 작업본의 소스를 읽었다. 대상 브랜치는 바뀌지 않았다(`main` adc82b5 그대로).
- 구독 사용: Codex attempt 4개(T01·T02·T03은 끝까지, T04는 시작 21초 뒤 취소됐고 그 worker는 두 번째 정리가 멈출 때까지 1분 54초 돌았다), Claude 리뷰 2번. 계획 에이전트는 부르지 않았다.
- 시각은 한국 시각이다(원장은 UTC, 9시간 앞).

| 항목 | 결과 |
|---|---|
| 준비 | 18차와 같다(`setup -MaxWorkers 2`, `isolation-check` 5/5, `start -AllowOrigin http://localhost:5199`, `register`). 검증 중 상태가 화면에 보이도록 시험 데이터의 검증 profile `pytest`·`pytest-policy`에 30초 검사(`settle`)를 더했다. `host.max_validations`는 1 |
| 화면과 daemon의 대조 | 화면 안에서 2초마다 그래프 노드의 글·좌표와 daemon의 Run 상세를 견줘 기록했다. 승인 대기부터 새 버전 제안까지 상태가 어긋난 표본 0건, 좌표가 바뀐 표본 0건. 그 뒤(거두기·취소·정리)는 단계마다 한 번씩 견줬고 모두 같았다. daemon의 Run 상세는 2초마다 따로 남겼다(266개, 상태가 다른 구간 20개) |
| 승인 대기(21:19) | "Plan" 구역이 그래프로 열렸다. 노드 4개, 선 `T01>T03`(code) 하나, "Tasks 4 · steps 2 · side by side up to 3", digest `sha256:9bc54c84f4f0`. 노드 셋째 줄 `worker-codex · independent session`. 계획 요청이 없는 Run이라 계획 검사 표시는 없다(설계 7절의 한계 그대로). 줌 100 → 80 → 100%에서 좌표 그대로, List·Graph 전환, T03 상세의 "Waits for T01 code" |
| 계획 승인(화면, 21:19:52) | T01·T02 `reserved` → `implementing · attempt 1`, 노드에 고리(`plan-graph-live` 1.8초, 움직임 `running`). T03 `blocked`(`dependency:T01`), T04 `ready`(worker 상한 2). 들어오는 선이 없는 첫 태스크라 흐르는 점은 없다 |
| 검증·리뷰(21:20:57~21:22:10) | T01 `validating · checks running`(후보 검증 31.1초) → `reviewing · reviewer running` → 21:21:40 `integrated`. T02는 검증 슬롯을 기다리는 동안 `validating`(글에 "checks running" 없음), 이어 검증 31.4초 → 리뷰 → 21:22:10 `integrated`. 끝난 태스크는 체크 글리프이고 고리가 없다 |
| 들어오는 선(21:22:01~) | T01이 통합되자 T03이 `reserved` → `implementing`이 되고, 선 `T01>T03`이 작업 중 색(`rgb(37, 99, 235)`)이 되며 흐르는 점이 붙었다(`plan-graph-flow` 1.4초, 움직임 `running`). 거둔 뒤 T03이 `validating`이 되자 선도 검증 중 색이 됐다 |
| 새 버전 제안(21:22:35, `propose-migration -Plan nine-v2`) | 알림 안에 "The new version as a graph". T01 `changed`, T05 `added`(파선 테두리), T03 `starts over`, T02는 표시 없음, "Removed in this version: T04 …", digest `sha256:26712ad18e49`. daemon의 미리보기(승계 T02, 변경 T01, 제거 T04, 신규 T05, stale T03, 끝낼 attempt `T03/att-55f56b7fc309`, 멈춤 T01·T03·T04)와 같다. "Plan" 구역은 그대로 효력 있는 계획과 실행 상태를 보였고, T04는 `blocked`(`plan_migration_proposed`) |
| 찾은 것 F36(고침) | 미리보기의 `stop`은 "태스크/attempt"로 오는데 그래프가 태스크 ID와 그대로 견줘, T03 상세의 "In this version"에 "Attempts that end" 줄이 빠졌다. 노드의 구분 표시는 T03이 `stale`에도 있어 맞았다. 화면 시험의 견본이 `stop`을 태스크 ID로 줘서 놓쳤다. `/` 앞을 태스크로 읽게 고치고(CL-160) 그 자리에서 실제 데이터로 "Start again, built on a changed task · Attempts that end · Paused until you decide" 세 줄을 확인했다 |
| 찾은 것 F37(열림) | 21:23:04에 T03의 worker가 끝났지만 새 버전이 걸려 있어 태스크는 `implementing`인 채 멈췄다(`wait_reason` `plan_migration_proposed`, turn 닫힘). 21:26:33에 거둘 때까지 3분 29초다. 그래프는 고리와 흐르는 점을 상태 이름으로만 붙이므로(설계 결정 PG-18, `planTaskGroup`) 그동안 "실행 중"으로 그렸다. 태스크 목록 줄은 대기 사유를 보였다. 코드와 2초 표본으로 확인했고, 그 구간의 그래프를 따로 찍지는 않았다. 슬롯을 기다리는 `validating`도 같은 종류다 |
| 거두기(화면, 21:26:33) | "Withdraw plan version" → 확인. 알림과 버전 그래프가 사라지고 Run이 이어졌다: T03 후보 고정·`validating · checks running`, T04 `reserved` → `implementing` |
| 취소(화면, 21:26:58) | "Cancel run" → 확인. T03·T04 `cancelled`: 글에 취소선, 고리와 흐르는 점 없음, 선은 보통 색. 어두운 테마로 바꿔 바탕·노드·글자·선이 토큰 값으로 바뀌는 것을 봤다 |
| 정리(화면, 21:27:43과 21:28:31) | 첫 번째: 작업 트리 3개와 그 브랜치, 검증 pool 폴더를 지우고 T04의 것은 "the worker session is still working"으로 남김. 두 번째: T04의 에이전트를 멈추고, 저장되지 않은 변경(`calc/sign.py`, `tests/test_sign.py`) 때문에 작업 트리는 남김(b74의 동작). 그 작업 트리와 브랜치 `ao/mr/att-26421810e2ca`는 시험 데이터 안에 남아 있다 |
| 되돌리기 | 개발 서버 종료 → `stop` → `start`(기본): `localhost:5199`·`127.0.0.1:5199` 403, `app://renderer` 200 → `stop`. 30초 검사는 시험 데이터(`~/.ao-e2e`)의 설정에만 있다 |
| 고침의 시험 | 배치 시험과 그래프 시험 하나씩을 엔진의 모양(`T06/att-…`)으로 바꿨다. 고침을 되돌리면 둘 다 실패한다(2 실패, 22 통과). 고친 뒤 배치·그래프·화면 시험 91개 통과, `npm run typecheck` 통과 |
| AO patch | `b80_managedrun_plan_graph_stopped_attempts.patch`(화면 파일 4개, 17줄 더하고 5줄 뺌). patch 작업 트리 HEAD `cb5ece8f22`(b80), tree `e8799f2c91b183d54ad224fc2c6c7a0b702415b2`. `package_check.sh e16e6f002 cb5ece8f22`: patch 70개 적용, 같은 tree, 빌드, 서비스 95.679초·httpd 9.336초 통과, PACKAGE CHECK OK. `ao.exe`는 다시 빌드하지 않았다(화면만) |
| 기록 | `b12\logs\facts-run19-ui.txt`(드라이버 `reports`), `facts-run19-ui-all.txt`(사실 34개 전부), `samples-run19-ui.jsonl` |
| 보지 않은 것 | 계획 검사 표시(계획 에이전트가 만든 계획이 필요), 새 버전을 승인한 뒤의 그래프, 태스크가 많은 계획(OQ-PG4·OQ-PG7), 축소 모션, 포장한 앱. F37의 구간을 화면에서 따로 보지 않았다 |

남은 것: 이 Run의 Codex 세션 4개가 `~/.codex`에 남아 있다(보관은 사용자가 정한다). F37은 다음 단계에서 정한다.

진척: 값 그대로(P0 밖 B22의 확인과 찾은 결함의 고침). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.111 AO에 등록된 모델·계정에서 만드는 후보 목록: 엔진과 AO patch b81 (2026-12-22, 새 PC, CL-162)

B23의 S1이다. 설계는 `b23_account_aware_assignment_design.md` 4절. P0 밖이다. 구독은 쓰지 않았다(계획을 검사만 하고 승인하지 않음, 세션 0개).

| 항목 | 결과 |
|---|---|
| 엔진 시험 | 25개 패키지 통과. engine은 180개 시험을 다섯으로 나눠 동시에 돌렸고 180개 통과, 실패 0. 새 시험: `TestLintOwnerRulesOnWorkers`, `TestE2EOwnerRulesOnWorkersReachThePlanCheck` |
| AO 서비스 시험 | 전체 통과(227.4초, 다른 시험과 함께 돎). 새 시험 9개(`pool_test.go`): 목록 만들기(강도 있음·없음·이름에 들어 있음, 제외, 설명 없음, 회사), 빼기와 경고, 설정 검사, 정책 digest(설명·새 모델은 그대로, 제외·위험도는 바뀜, `pool` 없는 프로젝트는 전과 같음), 계획의 worker 규칙, 계획 에이전트에게 주는 것, 후보의 세션(모델·강도·계정), 서비스를 끝까지 지나는 Run |
| 그 밖의 AO 시험 | 세션 어댑터(인계로 뜬 세션도 후보의 모델로 시작), daemon(실제 SQLite에서 등록 정보 읽기), 저장소, httpd 통과. 알려진 Windows 실패 `TestStabilizeWorkingDirectoryChdirsToDataDir`은 건너뜀 |
| 화면 시험 | 관리 실행 화면 69개, 계획 그래프, 번역까지 102개 통과. 형 검사 통과. 문자열 12개를 8개 언어로 더함 |
| 변이 확인 | 13군데를 하나씩 망가뜨림. 12개를 시험이 잡음. 나머지 하나는 앞의 조건에 이미 들어 있는 중복 조건이라 지웠다 |
| 실제 daemon | 따로 만든 데이터 폴더와 포트(3927)로 띄움. 8초 뒤 이 PC의 모델 44개(Codex 9, Claude 14, Antigravity 21: `gemini-pro-*` 둘은 제외)가 목록에 나옴. 설명을 적은 Codex·Claude 모델만 "줌"이고 Antigravity는 이유와 함께 "준비되지 않음". 계획 검사: 허용한 후보는 통과, 위험도 초과·제외·준비되지 않음·목록에 없음은 각각의 이유로 `E-PROVIDER`, Claude worker에 Claude 리뷰어를 두고 다른 회사의 리뷰를 요구하면 `E-REVIEW-POLICY`. 끝난 뒤 daemon을 끔 |
| 실제 daemon에서 찾아 고친 것 | 첫 실행에서 Claude의 저장된 로그인 토큰이 만료돼 AO가 목록을 읽지 못했는데, 화면에는 설명을 적은 모델이 "AO에 없다"고만 나왔다. AO가 남긴 이유를 먼저 보이게 했다 |
| 화면 확인 | 개발 서버에 위의 실제 응답과 견본 Run을 넣어 봄(daemon 없음, 견본 서버). "Models a plan can use"에 2/44, 설명, "up to medium risk", "runs outside the sandbox", 확인할 것, 접힌 42개와 이유, 계정이 보임. 가로 넘침 없음. 본 뒤에 확인할 것의 제목만 바꿨다 |
| AO patch | `b81_managedrun_candidate_pool.patch`(31 files changed, 1680 insertions(+), 41 deletions(-)). patch 작업 트리 HEAD `d303a641c8`(b81), tree `4006e94f6c61909dfb4a1cfdd6a7952f4213fdfe`. `package_check.sh e16e6f002 d303a641c8`: patch 71개 적용, 같은 tree, 빌드, 서비스 88.478초·httpd 9.326초 통과, PACKAGE CHECK OK |
| `ao.exe` | 12-22에 b81까지로 다시 빌드 |
| 하지 않은 것 | 후보로 실제 worker를 띄우는 것과 실제 계획 에이전트(둘 다 구독 사용), 회귀 스크립트, `internal/service/agent`의 시험(이 PC에서는 임시 폴더의 권한 때문에 전부터 실패한다. 이번에 바꾸지 않은 패키지다) |

진척: 값 그대로(P0 밖 B23). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.112 계획 에이전트가 태스크마다 모델을 고름: 엔진과 AO patch b82 (2026-12-22, 새 PC, CL-163)

B23의 S2다. 설계는 `b23_account_aware_assignment_design.md` 4.3절과 4.5절. P0 밖이다. 구독은 쓰지 않았고 daemon도 띄우지 않았다.

| 항목 | 결과 |
|---|---|
| 새 시험(계획·지시문) | `TestTaskWorkersFitAndReason`(칸이 없으면 전과 같은 모양, 이유의 글은 태스크를 바꾸지 않음, 모르는 `fit` 거부), `TestLintOwnerRulesOnWorkers`(이름을 꼭 적음, 그대로 두는 태스크는 묻지 않음), `TestBriefHasTheAgentAssignWorkers`(후보 표, 후보가 없으면 지시문에 없음), `TestAssembleKeepsWhatTheAgentAssigned`, `TestCheckWorkersSaysWhatTheAgentOwes` |
| 새 시험(엔진) | `TestDraftPlanHasTheAgentAssignWorkers`(후보 없음, 목록 밖, 제외, 이유 없음이 차례로 되돌아가고 다섯째 답으로 Run이 그 worker로 돎), `TestDraftPlanWithoutAReasonIsTheOwnersToApprove`, `TestDraftVersionKeepsAssignedTasksWhenTheRulesMoved`(새 버전: 승인된 목록 안에서만, 제외된 모델로 끝난 태스크는 그대로, 새 태스크는 규칙대로) |
| 새 시험(AO 서비스) | `TestPlanningAgentAssignsModelsToTasks`: 계획 요청 → 되돌림 1번 → 태스크 둘을 Codex와 Claude 후보에 배정 → 승인 → 최종 패키지. 제외한 모델·설명 없는 모델·계정 ID는 지시문에 없음 |
| 화면 시험 | 계획 목록과 그래프에 후보·대안·이유. 관리 실행 화면, 그래프, 배치, 번역까지 117개 통과, 형 검사 통과. 문자열 6개를 8개 언어로 더함 |
| 변이 확인 | 13군데를 하나씩 망가뜨림. 13개 모두 시험이 잡음 |
| 전체 시험 | 엔진 25개 패키지 통과. engine은 183개 시험을 다섯으로 나눠 동시에 돌렸고 183개 통과, 실패 0. AO 서비스 전체 통과(224.5초), 세션 어댑터 72.1초, daemon 5.7초, SQLite 저장소 26.0초, httpd·controllers의 관리 실행 시험 통과 |
| 화면 확인 | 개발 서버에 견본 계획(태스크 셋: 후보 하나, `any` 둘, `ordered` 둘)을 넣어 봄(daemon 없음). 목록에 "any of …", "…, otherwise …", 이유, 언제 넘어가는지. 그래프 노드는 첫 후보와 "+1", 상세에 전부. 가로 넘침 없음 |
| AO patch | `b82_managedrun_agent_assigns_models.patch`(17개 파일). patch 작업 트리 HEAD `19b7f57fbc`(b82), tree `98118772d0047d314f8f473d7b4e4b79b7eafa43`. `package_check.sh e16e6f002 19b7f57fbc`: patch 72개 적용, 같은 tree, 빌드, 서비스 101.515초·httpd 9.211초 통과, PACKAGE CHECK OK |
| 하지 않은 것 | 실제 계획 에이전트(T-AQ26)와 실제 worker(구독 사용), 회귀 스크립트. 전체 엔진 시험 뒤에 지시문의 두 문장을 다듬었고, 지시문 시험과 계획 초안 시험을 다시 돌려 통과했다 |

진척: 값 그대로(P0 밖 B23). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.113 Antigravity를 관리 worker로 연결: 엔진과 AO patch b83 (2026-12-22, 새 PC, CL-164)

B23의 S3이다. 설계는 `b23_account_aware_assignment_design.md` 8절. P0 밖이다. 구독은 쓰지 않았다: 실제 `agy`에서는 빈 세션만 열고 닫았고 프롬프트를 보내지 않았다.

| 항목 | 결과 |
|---|---|
| 새 시험(띄우기, T-AQ8) | `TestServerOfTheAgyCLIIsUsedWhenThereIsNoOther`(따로 설치한 서버가 먼저, 낮은 `agy`는 갱신 안내, 잘못 적은 경로는 오류), `TestLaunchOfTheServerAgyCarries`(`agy acp`, 관리 worker만 `--sandbox`), `TestInitializeAdmitsTheServerAgyCarries`(1.6.1 이상, 로그인을 시키지 않음), `TestManagedWorkerIsToldThatRequestsAreDeclined` |
| 새 시험(로그인, T-AQ9) | `TestAuthStatusAsksACurrentAgy`(끝 코드 0·1·그 밖·응답 없음, 낮은 버전에는 묻지 않음), `TestAgyVersionIsReadAgainAfterAnUpdateInPlace` |
| 새 시험(키, T-AQ10) | `TestWorkerEnvBlanksGoogleKeys`(여섯은 비고 `GOOGLE_CLOUD_PROJECT`는 그대로) |
| 새 시험(권한, T-AQ7) | `TestAntigravityWorkerOnlyEditsWithoutAsking`, `TestACPDriverSendsTheModeNameTheSessionAdvertises`, `TestACPDriverDeclinesPermissionsOfAConfinedSession`(관리 worker만 거절, 거절할 답이 없으면 사람에게), `TestAgyApprovalTierKnowsBothNames` |
| 새 시험(모델) | `TestACPDriverSetsTheModelThroughThePreferredOption` |
| 변이 확인 | 19군데를 하나씩 망가뜨림. 19개 모두 시험이 잡음 |
| 실제 `agy` 1.6.2 | AO의 연결 코드로 관리 worker의 세션을 두 번 열고 닫음(`TestLiveServerOfAgyOpensAManagedSession`, 켜야만 돎). `gemini-4-neon-low`는 모델 `gemini-4-neon`·강도 `low`, `claude-sonnet-5-5-high`는 `claude-sonnet-5-5`·`high`, 둘 다 `accept-edits`(서버의 답으로 확인). Google 키 여섯을 비운 채 열림. 끝낸 뒤 남은 `agy` 프로세스 0. **여기서 결함 둘을 찾아 고침**: 모델 이름을 옛 방식으로 보내 막히던 것, 받아들여진 모드가 AO에 `default`로 남던 것 |
| 실제 daemon | 따로 만든 데이터 폴더와 포트에서 이 PC의 등록 정보로 후보 44개(Codex 9, Claude 14, Antigravity 21). Antigravity가 `ready`이고, 설명을 적은 `agy.gemini-4-neon-high`가 후보로 나옴. 그 후보를 쓴 계획이 검사를 통과(S2까지는 거부). 승인하지 않았고 시작한 세션 0 |
| 전체 시험 | 엔진 25개 패키지 통과. engine은 183개를 다섯으로 나눠 동시에 돌렸고 실패 0. AO 서비스 전체 204.0초, 세션 어댑터 59.2초, daemon 5.5초, SQLite 저장소 23.8초, httpd·controllers의 관리 실행 시험 통과 |
| AO 원본의 시험 | 공용 ACP 코드를 고쳤으므로 Chat 연결 코드 전체, 채팅 서비스, 세션 관리자까지 돌림. 이 PC에서 68개가 실패하는데, 같은 68개를 b82의 파일로 다시 돌려도 모두 실패한다(대부분 `/tmp/ws` 같은 Linux 경로와 심볼릭 링크 권한). 이번 변경만의 실패는 0 |
| AO patch | `b83_managedrun_antigravity_worker.patch`(19개 파일). patch 작업 트리 HEAD `326d7b727d`(b83), tree `34af7c43c5d44957b8355662efc36095e10f1372`. `package_check.sh e16e6f002 326d7b727d`: patch 73개 적용, 같은 tree, 빌드, 서비스 95.172초·httpd 9.187초 통과, PACKAGE CHECK OK. Linux·macOS용 `go vet` 통과 |
| 하지 않은 것 | Antigravity worker에게 실제로 일을 시키는 것(구독 사용): 파일 고치기가 작업 트리에 묶이는지, 거절된 뒤에도 일을 끝내는지, 취소 뒤 남는 프로세스가 없는지. 로그인되지 않은 `agy`의 실제 응답(이 PC는 로그인돼 있음) |

진척: 값 그대로(P0 밖 B23). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.114 세 구독의 남은 사용량을 읽고 골랐을 곳을 기록: 엔진과 AO patch b84 (2026-12-23, 새 PC, CL-165)

B23의 S4다. 설계는 `b23_account_aware_assignment_design.md` 5절, 6절, 6.1절, 9절. P0 밖이다. 구독은 쓰지 않았다: 사용량은 프롬프트 없이 읽고, 실제 daemon에서는 계획을 승인하지 않았다. 이 문서와 견본의 사용량 숫자는 모두 지어낸 것이다.

| 항목 | 결과 |
|---|---|
| 새 시험(읽기, T-AQ11) | `agy usage --json`의 견본(리셋 시각 없음, 모르는 창, 남은 비율 없음, 깨진 JSON, 낮은 버전에는 묻지 않음), `TestSubscriptionWindowsSayTheirLength`, `TestSubscriptionUsageOfAnAccount`, `TestManagedRunUsageReadsAOsAccountsAndAntigravity`(이메일과 AO의 오류 글은 넘어가지 않음, 답이 없는 확인은 로그아웃이 아님), `TestUsageCacheKeepsTheLastReading`, `TestUsageIsReadOnlyForWorkToAssign`(고정 방식·시작할 태스크 없음·끝난 Run·초안은 읽지 않음, 5분 간격), `TestServiceAsksOnlyTheCLIsInUse` |
| 새 시험(규칙) | 패키지 `quota` 6개: 설계 6절의 두 예시 표를 그대로 재현, 남길 몫의 줄어듦과 추가 과금의 예외, 여유 폭, 모르는 상태의 순서, 모두 빠진 때의 가장 이른 시각, host의 이유가 남음 |
| 새 시험(기록, T-AQ12) | 엔진 6개: `TestE2EShadowRecordsWhatUsageWouldHaveChosen`(가는 곳은 `fixed`와 같고 골랐을 곳이 사실에 남음, 재시작 뒤에도 그대로), `TestE2EShadowKnowsTheRun`(한도에 걸린 worker, 같은 회사의 리뷰어), `TestE2EShadowCountsBusyWorkers`, `TestE2EChoicesBeforeTheApproval`, `TestE2EChoicesNotOfADraft`, `TestE2EChoicesOfAProposedVersion`. 서비스 `TestServiceRecordsWhatUsageWouldHaveChosen`(읽기 → 승인 전 비교 → 승인 → 기록, 원격 호출자에게는 계정이 보이지 않음) |
| 화면 시험 | 문장(8개 언어 모두 값이 채워짐), 준비 상태의 계정 다섯 가지 상태, 승인 전 계획, 시작한 태스크, 그래프 상세. 세 파일 92개 통과, 형 검사 통과. 문자열 31개를 8개 언어로 더함 |
| 프런트 전체 | 569개 파일: 539개 파일 9,476건 통과, 30개 파일 204건 실패. 실패의 수와 파일이 6.108의 기록과 같고(macOS·설치·main 프로세스 시험 25개, 한국어 로캘·KST에 걸리는 화면 시험 5개), 이번에 바꾼 파일은 없다 |
| 변이 확인 | 37군데를 하나씩 망가뜨림. 첫 회에 28개를 잡고 4개는 변이 코드가 컴파일되지 않았다. 5개는 시험이 못 잡아 시험을 더했다(host의 이유, 새 버전의 태스크, 고정 방식에서 읽지 않음, 시작할 태스크가 없으면 읽지 않음, 답이 없는 확인). 빠진 9개를 다시 돌려 모두 잡았다 |
| 실제 daemon | 따로 만든 데이터 폴더와 포트에서 승인 대기 Run 하나(태스크 둘: `any` 셋, `ordered` 둘). Run을 만든 뒤 6초에 세 CLI가 모두 `read`: Codex 주간 하나, Claude 5시간·주간·모델별 주간, Antigravity 묶음 둘의 창 넷. 두 태스크 모두 고른 곳이 나옴. `assignment`가 없는 설정으로 다시 띄우면 사용량도 비교도 없음. 시작한 세션 0, 응답과 daemon 기록에 이메일 없음 |
| 실제 daemon에서 찾은 것 | 첫 시도의 계획에 검사 오류가 있어 Run이 초안에 머물렀는데도 사용량을 읽었다. 승인할 수 없는 계획 때문에 5분마다 CLI를 부를 이유가 없어, 초안은 읽기와 비교에서 뺐다 |
| 함께 고친 결함 | F38: 용량 대기의 `resource`를 API가 채우지 않아 화면의 "waits for …"가 나온 적이 없었다(b70부터). `TestRunResponseSaysWhatAWaitWaitsFor` |
| 화면 확인 | 개발 서버에 견본 Run 둘과 지어낸 사용량을 넣어 봄(daemon 없음, 견본 서버). 영어 밝은 화면(그래프), 영어 어두운 화면의 좁은 폭(실행 중 Run), 한국어(목록)에서 남은 비율 막대, 읽은 시각, 비교 문장이 보이고 가로 넘침 없음. 구역 제목 하나를 고쳤다 |
| 전체 시험 | 엔진 26개 패키지 통과. engine은 마지막 코드로 189개를 다섯으로 나눠 동시에 돌렸고 실패 0. AO: 서비스 전체 199.2초, 세션 어댑터 57.7초, daemon 4.9초, SQLite 저장소 24.7초, httpd 3.5초. `httpd/controllers` 4개와 `agent/agy` 2개는 전부터 이 PC에서 실패하는 시험이다(controllers의 4개는 b83의 파일로 다시 돌려도 같다). Windows·Linux·macOS용 `go vet` 통과 |
| AO patch | `b84_managedrun_usage_shadow.patch`(34개 파일). patch 작업 트리 HEAD `5e74145f35`(b84), tree `693f5792cf75bebefc3aed78420020d93b800ef3`. `package_check.sh e16e6f002 5e74145f35`: patch 74개 적용, 같은 tree, 빌드, 서비스 100.521초·httpd 9.300초 통과, PACKAGE CHECK OK |
| 하지 않은 것 | 실제 Run이 끝까지 도는 동안의 `shadow` 기록(worker가 구독을 씀), 로그아웃된 `agy`의 실제 응답, 계정이 여럿인 실제 AO(이 PC는 회사마다 하나), 실제 daemon의 응답으로 화면을 띄우는 것(견본 서버로 봄) |

진척: 값 그대로(P0 밖 B23). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.115 결함 F39·F40·F41 고침: 엔진과 AO patch b85 (2026-12-23, 새 PC, CL-166, CL-167)

다른 도구(Orca)와 견주며 찾은 결함 셋을 고쳤다(사용자 결정 "결함부터 고침"). 구독은 쓰지 않았다: 실제 daemon에서는 계획을 승인하지 않았고 worker를 띄우지 않았다.

| 항목 | 결과 |
|---|---|
| 재현(F41, P-1) | `TestValidationCommandCannotDecide`: 실제 서비스와 HTTP 서버에서, 검증 명령으로 돈 프로그램이 승인 대기 중인 다른 Run을 찾아 `approve_plan`을 보냄. 고치기 전에는 200과 `PlanApproved`가 나와 실패했고, 고친 뒤에는 403이고 그 Run은 그대로 승인을 기다린다 |
| 새 시험(F39) | 엔진 `TestE2EReopenReasonReachesWorkerAndReviewer`, `TestE2EContractDefectReachesProducer`, `TestBriefReopens`(수리 지시문), `TestRenderBriefReopened`(리뷰 brief) |
| 새 시험(F40) | 엔진 `TestE2EStuckTurnIsInterruptedAtItsTime`, `TestE2EStuckTurnStopsTheAgent`(멈추라는 말을 듣지 않는 agent, 이어 갈 때 새 세션), `TestE2ETurnTimeIsTheWorkersOwn`(답을 기다린 시간·잠든 시간은 세지 않음), `TestE2EReportAfterTheInterruptCounts`, `TestE2EStuckAgentThatCannotBeStopped`, `TestWithinGivesUpOnACallThatHangs`. AO `TestInterruptTurnStopsTheInstructionsTurn`(그 지시의 turn만), `TestRotateAfterTheAgentWasStopped`, `TestManagedRunStopTurn`, `TestRunShowsAWorkerThatShowsNothingNew`. 화면의 문장(8개 언어) |
| 새 시험(F41) | `TestOwnerProofDecidesWhoDecides`(증명 없음·틀림·빈 값·원격·증명을 만들지 못한 daemon, 관리 세션의 권한 답·설정 경로 일곱과 그대로 두는 경로), `TestOwnerProofIsNotPassedOn`, `TestOnlyTheOwnerStartsRunsAndPlans`, 패키지 `ownerproof` 3개, `TestE2EChecksGetManagedEnvironment`에 daemon 위치 변수. 화면 `owner-proof.test.ts` 둘. Go, TypeScript, `b12.ps1`이 같은 키에서 만드는 값이 같음 |
| 실제 daemon | 따로 만든 데이터 폴더와 포트 3977, 새로 빌드한 `ao.exe`. 저장소에 daemon을 공격하는 시험을 넣은 Run의 기준선 검사가 두 Run에 승인과 취소를 모두 네 번 보냄: 전부 403, 두 Run 모두 승인 대기 그대로, daemon 기록에 거부가 남음. 검사의 환경에 daemon 위치 변수 없음. 증명 없이 만들기·취소는 403, 증명이 있으면 됨. `app://renderer`의 사전 확인(preflight)이 새 header를 허용하고 다른 origin은 받지 않음. 앱이 하는 대로 토큰을 stdin으로 넘겨 다시 띄워도 같은 증명이 통함. 키와 증명이 기록과 데이터 폴더의 다른 파일에 없음. 17개 확인 모두 통과 |
| 변이 확인 | 40군데(F39 7, F40 17, F41 16)를 하나씩 망가뜨림. 첫 회에 31개를 잡고 5개는 변이가 컴파일되지 않았다. 4개는 시험이 못 잡아 시험을 더하거나 고쳤다(수리 지시문의 이유, 만들기와 계획 요청의 거부, 원격 listener에서 온 증명, 반쪽 키). 빠진 9개를 다시 돌려 모두 잡았다 |
| 엔진 전체 | 197개를 여섯으로 나눠 동시에 돌려 실패 0(347초). 그 앞의 코드로 백그라운드 방식(`MANAGEDRUN_ASYNC_CHECKS=1`, `MANAGEDRUN_RUN_VALIDATIONS=3`) 전체도 통과. 나머지 패키지 통과, Windows·Linux·macOS용 `go vet` 통과 |
| AO Go 시험 | 서비스 236.7초, 세션 어댑터 71.3초, httpd 11.1초, apispec, `ownerproof` 통과. `httpd/controllers` 4개와 `internal/daemon`의 `TestStabilizeWorkingDirectoryChdirsToDataDir`은 전부터 이 PC에서 실패하는 시험이다. 이번에 고치지 않은 패키지도 함께 돌렸다: `service/chat` 4개는 경로의 `C:`, symlink 권한, 파일 모드 때문에 실패하고, `session_manager` 8개는 POSIX 경로와 이미 적어 둔 흔들리는 시험이 대부분이며 그 패키지는 이번에 바꾼 코드를 쓰지 않는다. 세 OS용 `go vet` 통과 |
| 프런트 전체 | 571개 파일, 시험 9,697건: 통과 9,479, 건너뜀 13, 실패 205(31개 파일). 30개 파일 204건은 6.114의 기록과 같다(macOS·설치·main 프로세스, 한국어 로캘·KST). 나머지 1건은 `useBrowserView.test.tsx`로, 이번에 바꾼 파일이 아니고 혼자 네 번 돌리면 모두 통과한다(부하에서 흔들림). 이번에 바꾼 화면의 시험 파일 넷은 113건 통과, 형 검사 통과 |
| AO patch | `b85_managedrun_owner_proof.patch`(48개 파일). patch 작업 트리 HEAD `fc9fdfb1ee`(b85), tree `ed0026ee814fdc6db720d6c31a4f3601ae69587c`. `package_check.sh e16e6f002 fc9fdfb1ee`: patch 75개 적용, 같은 tree, 빌드, 서비스 129.646초·httpd 9.638초 통과, PACKAGE CHECK OK |
| 하지 않은 것 | 실제 Codex·Claude·Antigravity worker의 turn을 멈추는 것(구독을 씀), 데스크톱 앱(Electron) 화면에서 승인 버튼을 누르는 것(화면 코드의 시험과 daemon의 응답으로만 봄) |

막지 못하는 것: 같은 OS 사용자로 도는 프로그램이 키 파일이나 DB를 일부러 읽고 고치는 것(CL-167).

진척: 값 그대로. Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.116 남은 사용량으로 worker와 계정을 실제로 배정: 엔진과 AO patch b86 (2026-12-23, 새 PC, CL-168)

B23의 S5다. 설계는 `b23_account_aware_assignment_design.md` 6절, 6.2절, 9절. P0 밖이다. 구독은 쓰지 않았다: 배정은 시험의 가짜 worker로 봤고, 실제 daemon에서는 계획을 승인하지 않았다. 이 문서와 견본의 사용량 숫자는 모두 지어낸 것이다.

| 항목 | 결과 |
|---|---|
| 새 시험(배정, T-AQ13·15·16·24) | 엔진 `TestE2EPaceSendsTheTaskWhereTheRuleSays`(규칙이 고른 worker와 계정으로 가고, 모든 turn이 그 계정을 받고, 다시 띄운 뒤 읽은 값이 달라져도 다시 고르지 않음), `TestE2EPaceWaitsUntilTheReset`(보류도 attempt도 없이 기다리고 이유와 시각을 말하고, 리셋 뒤 저절로 시작), `TestE2EPaceWithoutAReading`(읽지 못하면 계획의 순서, 첫 읽기 중이면 그 태스크만 기다리고 Step은 멈추지 않음), `TestE2EPaceKeepsTheReviewIndependent`, `TestE2EShadowNamesNoAccount`(`shadow`의 사실은 전과 같음). `quota`의 `TestPasses`, `TestSupply`, `sched`의 `TestSelectPick`. 6절의 두 예시 표는 S4의 시험이 그대로 재현한다 |
| 새 시험(구독의 한도, T-AQ14) | 엔진 `TestE2EPaceLimitIsTheSubscriptions`(같은 구독의 두 모델은 함께 막히고, 같은 회사라도 묶음이 다르면 감), `TestE2EPaceCountsPerSubscription`, `TestE2EPaceLimitEnds`, `TestE2EPaceHandsOffToAnotherAccount`, `router`의 `TestDecideHandoffAcrossAccounts` |
| 새 시험(쓸 수 없는 모델, T-AQ25) | 엔진 `TestE2EPaceGoesOnPastAModelThatCannotStart`(세션 만들기·첫 지시·첫 turn 셋 다. 고침 예산 그대로, 그 Run의 다른 태스크도 그 짝을 쓰지 않음), `TestE2EAModelRefusalElsewhereIsAnOrdinaryTurn`(한 일이 있거나 첫 turn이 아니거나 규칙이 배정하지 않았으면 전처럼), `TestE2EPaceTellsTheOwnerWhenNoModelIsLeft`(보류의 이유, 재시도, 하나라도 저절로 풀리면 기다림). 어댑터 `TestModelRefusals`, `TestEngineGoesOnPastARefusedModel` |
| 새 시험(AO와 계획 에이전트) | `TestServiceSendsTheTaskWhereTheQuotaIs`(설정 → 읽기 → 승인 → 고른 계정으로 세션), `TestLaunchOnTheChosenAccount`, `TestUsageCacheFirstReading`, `TestUsageIsReadWhileAWorkerWorks`, `TestPlanningAgentHearsTheSupply`와 `TestBriefTellsTheSupply`(낱말만, 숫자 없음, `fixed`·`shadow`에서는 지시문이 전과 같음), `TestHideAccounts`(원격 호출자), `TestLintReviewerFitsOneOfTheWorkers` |
| 화면 시험 | 문장 9개를 8개 언어로 더함(모두 값이 채워지는지 확인). 배정 방식에 따라 "지금 시작한다면"·"남은 사용량으로 고름", 대기 줄의 이유와 시각, 계획 아래의 안내. 관련 파일 5개의 시험 116개 통과, 형 검사 통과 |
| 프런트 전체 | 571개 파일, 시험 9,699건: 통과 9,482, 건너뜀 13, 실패 204(30개 파일). 실패의 수와 파일이 6.114·6.115의 기록과 같고(macOS·설치·main 프로세스, 한국어 로캘·KST), 이번에 바꾼 파일은 없다 |
| 변이 확인 | 47군데(엔진 24, 나머지 23)를 하나씩 망가뜨림. 마지막에는 모두 잡힌다. 첫 회에 못 잡은 둘(거부된 세션의 agent를 멈추지 않음, 놓아준 attempt의 turn이 열린 채 남음)은 시험을 더했고, 하나는 변이가 컴파일되지 않아 고쳤고, 둘은 확인이 고른 시험이 틀려 있었다. 배정을 끝없이 되풀이하게 만드는 변이는 첫 회에 시간 초과로만 끝나, 첫 실패에서 멈추고 실패한 시험의 이름을 남기게 바꿔 다시 봄 |
| 실제 daemon | 따로 만든 데이터 폴더와 포트 3927, 새로 빌드한 `ao.exe`. `quota_pace`로 만든 승인 대기 Run(태스크 셋): 6초 뒤 세 CLI가 `read`이고 태스크마다 고를 곳이나 고를 수 없는 이유가 나옴. 다른 회사의 리뷰가 필요한 태스크는 첫 후보가 리뷰어와 같은 회사여도 계획 검사를 통과하고 그 후보는 `reviewer`로 빠짐. 같은 계획을 `shadow`로 만들면 전처럼 `E-REVIEW-POLICY`로 초안에 머묾. 틀린 방식 이름이면 관리 실행을 켜지 않고 daemon 기록에 이유가 남음. 시작한 세션 0, 응답과 기록에 이메일 없음. 계획은 승인하지 않았다 |
| 실제 daemon에서 찾은 것 | AO가 Claude의 모델 목록을 읽지 못한 때(저장된 로그인의 token 만료) 목록이 비어 있는데도 규칙이 그 모델을 "없어진 모델"로 뺐다. 빈 목록은 "모름"으로 보게 고치고 시험을 더했다. S4의 `shadow` 비교에도 있던 잘못이다 |
| 화면 확인 | 개발 서버에 견본 Run 둘과 지어낸 사용량을 넣어 봄(daemon 없음). 영어와 한국어에서 대기 줄의 이유와 시각, "지금 시작한다면", "남은 사용량으로 고름", 계획 아래의 안내가 보이고 가로 넘침 없음 |
| 전체 시험 | 엔진 209개를 다섯으로 나눠 동시에 돌려 실패 0, 나머지 패키지 통과. AO: 서비스 152.2초, 세션 어댑터 52.9초, daemon 8.4초, apispec 통과. `httpd/controllers` 4개와 `agent/agy` 2개는 전부터 이 PC에서 실패하는 시험이다. 찾은 것을 고친 뒤 서비스 전체를 다시 돌려 통과(152.6초). Windows·Linux·macOS용 `go vet` 통과 |
| AO patch | `b86_managedrun_quota_pace.patch`(29개 파일). patch 작업 트리 HEAD `450e5b1656`(b86), tree `f05d59c124d9164856b69b703ec78f77b41b1f0e`. `package_check.sh e16e6f002 450e5b1656`: patch 76개 적용, 같은 tree, 빌드, 서비스(128.2초)와 httpd 시험 통과 |
| 하지 않은 것 | 규칙대로 배정된 실제 worker(구독을 씀, T-AQ18), 실제로 거부된 turn의 글(설치된 프로그램과 AO의 시험에서만 확인), 계정이 여럿인 실제 AO(이 PC는 회사마다 하나), 낱말로 받은 사용량을 본 실제 계획 에이전트, Claude Code의 모델을 후보로 둔 실제 daemon 확인(확인할 때 저장된 로그인이 만료돼 목록을 읽지 못함. Codex와 Antigravity로만 봄) |

진척: 값 그대로(P0 밖 B23). Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.117 데스크톱 앱의 결정 버튼 확인, F34·F37 고침: 엔진과 AO patch b87 (2026-12-23, 새 PC, CL-169)

사용자 결정 "앱 승인 확인부터". 구독은 쓰지 않았다: 계획을 승인하지 않았고 worker를 띄우지 않았다.

**데스크톱 앱(b85 그대로 새로 포장, `AO_APP_VARIANT=agento`)**

| 항목 | 결과 |
|---|---|
| 준비 | 따로 만든 홈 폴더(`USERPROFILE`)와 데이터 폴더, 포장한 앱이 자기 daemon을 포트 3021에 띄움. b12 견본 저장소의 Run 하나(승인 대기)를 API로 만듦. 화면은 앱의 DevTools 포트로 조작 |
| 결정 버튼 | 화면의 "Cancel run" → 확인 대화상자 → "Cancel run": 요청에 소유자 증명이 붙고 200, Run은 `cancelled`. preflight는 204 |
| 증명 없는 같은 요청 | 같은 앱 화면에서 증명 없이 보낸 `cancel`은 403 `MANAGED_RUN_OWNER_REQUIRED`, Run은 그대로 승인 대기, daemon 기록에 거부 1건 |
| 새는 것 | 앱과 daemon의 기록, 데이터 폴더의 파일 284개 어디에도 키와 증명이 없음(키 파일 자신 제외) |
| 끝내기 | 앱을 닫으니 daemon도 스스로 끝남. 사용자의 `~/.ao`는 만들어지지 않음 |
| 누르지 않은 것 | "Approve plan": 누르면 worker가 시작된다. 이 홈 폴더에서도 Codex는 준비됨으로 나왔다. 같은 명령 경로와 같은 header를 쓴다 |

**F34(엔진)와 F37(화면)**

| 항목 | 결과 |
|---|---|
| 새 시험(F34) | 엔진 `TestAReusedValidationDoesNotWaitForTheHost`(Step 안과 백그라운드: host가 Run 단위 검증을 모두 거절해도 첫 통합 검증은 바로 기록되고, 새로 돌아야 하는 둘째는 기다리며, 새 버전이 그 항목을 빼면 대기 표시가 사라짐), `TestAReusedValidationDoesNotWaitForTheRunsOwn`(다른 태스크의 검증이 도는 동안), 검증 패키지 `TestReuse`(통과만, 같은 tree만) |
| 고친 시험 | `TestAsyncChecksReachTheSameEnd`(다시 쓴 검증은 시작·끝을 알리지 않음), `TestAWaitBehindTheIntegrationReplacesTheHostWait`(다시 쓰이지 않게 통합 profile을 따로 둠). 둘 다 옛 동작을 전제했다 |
| 새 시험(F37) | `managedRunPlanLayout.test.ts`의 `planTaskLive` 하나, `ManagedRunPlanGraph.test.tsx` 하나(멈춘 태스크에 표시 없음, 다시 가면 붙음). 화면 시험 파일 셋 101건 통과, 형 검사 통과 |
| 실측 표본(F37) | 19차의 2초 표본 266개에 옛 규칙과 새 규칙을 적용: 바뀐 것은 T02가 검증 자리를 기다린 21:21:03~21:21:27(표본 12개)과 T03이 새 버전 때문에 멈춘 21:23:04~21:26:31(96개)뿐이고, 나머지 실행 중 표시 155개는 같다. 그 응답을 넣은 개발 서버 화면에서도 T03의 고리와 점이 일하는 동안에는 있고 멈춘 동안에는 없다 |
| 변이 확인 | F34 6군데와 F37 7군데를 하나씩 망가뜨려 모두 시험이 잡음. 첫 회에 F34의 한 군데(통과가 아닌 앞 결과를 다시 씀)를 잡지 못해 `TestReuse`를 더했다 |
| 엔진 전체 | 199건을 다섯으로 나눠 실패 0(509초). 백그라운드 방식(`MANAGEDRUN_ASYNC_CHECKS=1`, `MANAGEDRUN_RUN_VALIDATIONS=3`): 199건 중 197건 통과, 건너뜀 2, 실패 0(넷으로 나눠 519초). 나머지 패키지 25개 통과. Windows·Linux·macOS용 `go vet` 통과 |
| AO Go 시험 | 서비스 265.1초, 세션 어댑터 77.5초, httpd 12.2초 통과 |
| 프런트 전체 | 571개 파일, 시험 9,699건: 통과 9,482, 건너뜀 13, 실패 204(30개 파일). 실패한 시험은 6.115에서 이 PC에서 전부터 실패한다고 적은 204건과 이름까지 같다. 그때 부하에서 흔들린 `useBrowserView.test.tsx` 1건은 이번에 통과했다 |
| b86과 합친 뒤 | 위의 시험은 b85 위에서 했고, B23 S5(b86)가 끝난 뒤 그 위에 얹어 다시 돌렸다. 엔진 211건: 첫 실행은 210건 통과와 실패 1(아래 줄), 같은 조건의 둘째 실행은 모두 통과(404초). 백그라운드 방식 211건 중 209건 통과, 건너뜀 2, 실패 0(여섯으로 나눠 314초). 나머지 패키지 25개와 `go vet` 통과. 프런트 전체 571개 파일, 시험 9,701건: 통과 9,484, 건너뜀 13, 실패 204(b86과 합치기 전과 이름까지 같음). 형 검사 (`npm run typecheck`, AO 작업본) 오류 0 |
| 한 번 실패한 시험(원인 모름) | 합친 뒤 첫 실행에서 `TestE2EStaleApplyTarget`이 3.16초 만에 "no final package (phase waiting)"로 실패했다: 첫 최종 패키지가 나오기 전에 태스크가 멈췄다. 시험이 보류 이유를 찍지 않아 원인은 알 수 없다. 다시 시키면 나오지 않는다(혼자 16번, 부하에서 다른 시험과 함께 24번, 바로 앞의 시험들과 이어서 24번, 엔진 전체 둘째 실행). 다음에 나오면 이유가 보이게 실패 문구에 태스크의 상태와 보류 이유를 넣었다(`standing`, 시험 코드만) |
| AO patch | `b87_managedrun_graph_running.patch`(4개 파일). patch 작업 트리 HEAD `f6a8bdc7bd`(b87), tree `41fdf8b4616c71978b5e6d722e3108eb162f0f31`. `package_check.sh e16e6f002 f6a8bdc7bd`: patch 77개 적용, 같은 tree, 빌드, 서비스 225.647초·httpd 10.889초 통과, PACKAGE CHECK OK. 세션 어댑터 62.7초와 `ownerproof` 통과 |
| 하지 않은 것 | 실제 Run에서 F34와 F37을 보는 것(구독을 씀), 데스크톱 앱에서 계획을 승인하는 것 |

진척: 값 그대로. Σ 3085, 96.41%. 수용 시험 87% 그대로.

### 6.118 20차 실측: Codex·Claude·Antigravity가 모두 후보인 Run 하나 (2026-12-23, 새 PC, B23 S7)

사용자가 "S7 실측"을 고르고 시나리오를 "미리 허락"했다. 절차는 `b12_runbook.md` 31절이다. 구독의 실제 사용량 숫자는 공개 저장소라 여기에 적지 않는다(이 PC의 `b12/logs`에만 있다).

**준비.** 요청 `b12/templates/request-mixed.json`(곱셈, 나눗셈, 정확한 반올림, 한국어 설명서), 후보 셋(`codex.gpt-6.3-astra.medium`, `claude-code.claude-sonnet-5-5.medium`, `agy.gemini-4-neon-high`)과 소유자의 한 줄 설명, `assignment.mode` `quota_pace`, 계획 에이전트와 리뷰어는 Claude, 동시 worker 2.

**계획(T-AQ26)**

| 태스크 | 위험 | 계획 에이전트가 적은 배정 |
|---|---|---|
| T01 곱셈, T02 나눗셈 | low | `any`, 셋 모두. "간단한 구현이라 셋 다 충분하다" |
| T03 반올림 | high | `codex.gpt-6.3-astra.medium`만 |
| T04 한국어 설명서(T01~T03 뒤) | medium | `ordered`, Claude 다음 Codex |

한 번에 나왔다(질문 0, 계획 검사 오류 0·경고 2). 소유자의 설명과 `max_risk`를 지켰고 이유는 태스크마다 달랐다.

**실행(T-AQ18)**

| 태스크 | 간 곳 | 결과 |
|---|---|---|
| T01 | Antigravity(`any`에서 규칙이 고름) | 첫 시도에 통합. 보고 요청 한 번(F51) |
| T03 | Codex(후보가 하나) | 첫 시도에 통합 |
| T02 | 자리를 1분 1초 기다린 뒤 Antigravity(`any`에서 규칙이 고름) | 첫 시도에 통합. 보고 요청 한 번(F51) |
| T04 | Claude(`ordered`의 첫째) | 첫 시도에 통합 |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 21:08:51 → 최종 패키지 21:11:56(3분 5초) → 적용 21:12:44(A1). 보류·보수·인계·재시도 0 |
| 이유의 값 | 네 `DispatchReserved`의 `choice`(남은 몫, 창, 리셋 시각, 읽은 시각)가 그때 표본에 남은 읽은 값과 같다. `account`와 `quota_key`도 구독마다 맞다 |
| 실제 모델 | AO 세션의 모델 값이 배정과 같다(Antigravity 둘, Claude). Codex는 세션이 값을 주지 않아 Codex 자신의 기록으로 봤다: `gpt-6.3-astra`, `medium`. Claude worker의 응답 기록도 모두 `claude-sonnet-5-5`, `medium`. 도중에 다른 모델로 바뀐 것은 없다(OQ-AQ10) |
| 리뷰어의 독립 | 최종 패키지: T01~T03 `different_provider`(google, openai / anthropic), T04 `independent_session`(둘 다 anthropic). F35의 고침(b79)을 실제 Run에서 처음 봄 |
| sandbox 밖 | T01, T02, T04가 "AO가 묶어 두지 못하는 agent로 돌았다"로 Run·최종 패키지·화면에 남음(F15의 나머지, b49를 실제 worker로 처음 봄). Antigravity worker의 명령 둘(pytest)은 자동으로 거절됐고, worker는 거절을 우회하지 않고 보고에 "실행하지 못함"을 적었다 |
| 다시 쓴 검증(F34) | T01과 T04의 통합 검증이 앞의 통과를 써서 0 ms로 바로 기록됨(통합 뒤 0.17초, 0.07초). host가 바쁜 때는 아니었다 |
| 결과물 | 시험 저장소 `main`에 commit 4개. 따로 푼 사본에서 pytest 23개 통과. 반올림은 요구의 경계값 11개(음수, 음수 자릿수, 긴 숫자, 호출한 쪽의 낮은 정밀도)와 거부하는 입력 9개를 시험 밖에서 따로 불러 확인. 설명서의 예는 doctest로 돈다 |
| 화면 | 구독 셋의 상태, "Would start now on", 태스크마다 "Picked by the usage left"와 후보 순서, "outside the sandbox" 구역이 나옴. 콘솔 오류 0 |
| 정리 | 작업 트리 4, 브랜치 4, 검증용 작업 트리를 지움. worker의 agent 프로세스는 통합 뒤에도 정리할 때까지 떠 있었고, 정리 뒤와 daemon 종료 뒤에는 하나도 남지 않음 |
| 되돌리기 | origin 허용 없이 다시 띄워 화면 출처의 요청이 403인 것을 확인하고 끔 |

**찾은 것** (`b12_runbook.md` 8절, 고치지 않음)

- **F50**: Claude Code가 고를 수 없는 모델을 후보로 두면 worker가 **조용히 기본 모델로** 돈다. 기록에는 배정한 모델이 남는다. 실측을 준비하며 코드로 찾았다. AO와 같은 설정으로 연 빈 세션(프롬프트 없음)에서 `claude-sonnet-5-6`은 목록에 없고 설정 요청은 거부됐다. AO는 그 요청을 보내지 않고 넘어간다. 이번 Run의 후보는 목록에 있는 모델이라 걸리지 않았다.
- **F51**: Antigravity는 명령이 거절되면 그 자리에서 turn을 끝낸다. 두 worker 모두 파일을 다 쓴 뒤 pytest를 시도하다가 보고 없이 끝났고, 엔진의 보고 요청으로 이어졌다(8.0초, 10.3초). agy의 기록에서 거절과 취소가 같은 순간이고 AO는 취소를 보내지 않았다. 고침 횟수는 쓰지 않는다. 명령을 먼저 시도하는 worker라면 일을 다 하기 전에 끝날 수 있다.

**하지 않은 것.** 한도에 걸려 다른 구독으로 넘어가는 것, 실제로 거부된 모델에서 다음 후보로 가는 것, 한 회사의 계정 여럿, 앱의 "Approve plan"(드라이버로 승인), host가 바쁠 때의 F34. 태스크 하나가 쓰는 사용량도 알 수 없었다: Run이 사용량을 다시 읽는 간격보다 짧아 읽은 값이 한 벌뿐이다.

진척: B12 93 → 94(Claude worker의 첫 실측), B15 93 → 94(Codex가 아닌 worker의 경계 기록과 거절을 실제로 봄). Σ 3089, 96.53%. 수용 시험 87% 그대로.

### 6.119 F50·F51 고침: 관리 worker의 모델은 조용히 넘기지 않고, Antigravity worker는 명령을 돌리지 않게 함. AO patch b88 (2026-12-23, 새 PC, CL-170)

사용자 지시 "다음 단계 진행해줘"(인계 문서의 다음 우선). 구독은 쓰지 않았다: 실제 worker, 계획 에이전트, `agy -p` 어느 것도 띄우지 않았다. 엔진(`managedrun`)은 바꾸지 않았다.

| 항목 | 결과 |
|---|---|
| 새 시험(F50) | `chatdriver/acp`의 `TestACPDriverRefusesAManagedWorkersModelTheSessionDoesNotOffer`, 일곱 경우. 관리 세션에서 목록에 없는 모델은 `ErrChatConfigOptionInvalid`와 `ACP session option "model" does not offer "claude-sonnet-5-6"`로 시작이 실패한다. 일반 세션은 전처럼 시작하고 아무것도 정하지 않는다. 관리 세션에서 이름으로 맞는 모델("Sonnet 5.5")은 그 값(`sonnet`)으로 정한다. 목록이 없고 에이전트가 -32602로 거절하면 관리 세션은 실패하고 일반 세션은 시작한다. 목록이 없고 받아들이면 그 id로 정한다. 모델을 청하지 않으면 시작한다 |
| 엔진까지(F50) | `managedrunsession`의 `TestEngineGoesOnPastARefusedModel`에 경우 하나("by the session's own list": 드라이버가 내는 문구 그대로). 고침 횟수와 보류 없이 그 태스크의 다음 worker로 간다 |
| 되돌려 보기(F50) | 고친 세 곳을 하나씩 껐을 때 새 시험이 실패했다: 목록에 없을 때의 거절을 끄면 "managed, not in the list", -32602일 때의 거절을 끄면 "managed, no list and refused", 관리 세션임을 알리는 줄을 빼면 그 둘 모두. 되돌린 뒤 통과 |
| 새 시험(F51) | `agyacp`의 `TestManagedWorkerIsToldThatRequestsAreDeclined`에 문구 넷: 거절된 요청은 그 자리에서 turn을 끝낸다, 보고도 쓰이지 않는다, 명령을 돌리지 않는다, 파일을 다 쓰면 바로 보고를 쓴다. 일반 세션에는 전처럼 이 안내가 없다 |
| 패키지 시험(AO 작업본) | `chatdriver/acp` 18.2초, `claudeacp` 0.9초, `managedrunsession` 42.0초 통과. `go vet` 깨끗. `agyacp`는 `TestLaunchPointsTheServerAtItsHarness` 하나만 실패: b87의 파일로도 같다(F53, 이번 변경과 무관) |
| AO patch | `b88_managedrun_worker_model_required_agy_no_commands.patch`(7개 파일, +117 −6). patch 작업 트리 HEAD `3debd1e54f`(b88), tree `dce69b2fe952c1a010ef767ab9f289b2a3ef21f2`. `package_check.sh e16e6f002 3debd1e54f`: patch 78개 적용, 같은 tree. 첫 번째는 그 뒤의 빌드에서 멈췄다: 스크립트는 작업 폴더의 엔진을 그대로 복사하는데, 그때 다른 세션의 B23 S6 변경(`planner.Defaults`의 리뷰어 항목)이 그 폴더에 있었다. 그래서 같은 단계를 b88의 tree와 commit된 엔진(`583fa31`)을 따로 푼 폴더에서 돌렸다: 빌드, `go vet`, 서비스 132.628초·httpd 9.435초·세션 어댑터 49.305초·`chatdriver/acp` 19.449초·`claudeacp` 1.069초 통과. 그 세션이 폴더를 `583fa31`로 되돌린 뒤 스크립트를 그대로 다시 돌렸다: patch 78개 적용, 같은 tree, 빌드, 서비스 139.940초·httpd 9.271초 통과, PACKAGE CHECK OK |
| `ao.exe` | 따로 푼 그 폴더(b88 + `583fa31`의 엔진)에서 빌드한 것을 `b12/bin/ao.exe`로 둠(21:38). 띄우지 않았다 |
| 찾은 것 | F52(목록을 모를 때 Claude Code가 -32603으로 거절하면 "쓸 수 없는 모델"로 읽히지 않음), F53(`agyacp`의 원본 시험 하나가 Windows에서 실패). 둘 다 고치지 않음 |
| 하지 않은 것 | 실제 Claude worker에서 없는 모델이 다음 후보로 가는 것, 실제 Antigravity worker가 명령을 시도하지 않고 보고까지 쓰는 것(둘 다 구독을 씀). 없는 모델을 후보 목록에서 미리 빼는 것 |

진척: 값 그대로. Σ 3089, 96.53%. 수용 시험 87% 그대로.

### 6.120 21차 실측: 실제 프로젝트의 복제본에서 Run 하나를 끝까지, 데스크톱 앱으로 (2026-12-23, 새 PC, CL-171)

사용자가 "다음 단계 진행해줘"라고 하고, 준비를 본 뒤 "지금 시작"이라고 허락했다. 절차는 `b12_runbook.md` 32절이다. 구독의 실제 사용량 숫자와 대상 프로젝트의 이름은 공개 저장소라 적지 않는다. AO는 b88까지, 엔진은 `583fa31`이다(S6 = b91은 들어 있지 않다).

**대상.** 이 PC의 다른 실제 프로젝트(Python 저장소, 시험 1,128건)를 원격 없이 복제한 것. 원본에는 쓰지 않았고 끝난 뒤에도 그대로다. 태스크 넷은 실제로 재현한 문제 셋과 문서 하나다.

| 태스크 | 내용 | 위험 | 후보의 순서(`ordered`) |
|---|---|---|---|
| T01 | 한국어 Windows에서 명령의 출력을 못 읽어 시험 하나가 실패 | low | Antigravity, Codex |
| T02 | 폴더 연결에 실패하면 사용자에게 종료 코드만 보임 | medium | Codex, Claude |
| T03 | 저장소 루트에서 `python -m pytest`가 수집 단계에서 멈춤 | medium | Codex, Claude |
| T04 | 시험을 돌리는 방법을 README에 적기(T03 뒤) | low | **세션이 내놓지 않는 Claude 모델**, Claude, Codex |

검증 profile은 저장소 전체 시험을 셋으로 나눈 것이다. 계획은 손으로 썼다(계획 에이전트는 쓰지 않음). 리뷰어는 Claude, 동시 worker 2, 동시 검증 1, `assignment.mode` `quota_pace`.

**기준선.** 승인 전에 구독 없이 473.6초. 1,128건 가운데 1건 실패(T01이 고칠 것), 한 번 더 돌려도 실패. 앞서 만든 Run의 기준선(417.5초)과 결과가 같다.

**실행**

| 태스크 | 간 곳 | worker turn | 후보 검증 | 리뷰 |
|---|---|---|---|---|
| T01 | Antigravity | 3분 25초 | 205.1초 통과 | 승인 |
| T02 | Codex | 2분 38초 | 297.5초 통과 | 승인 |
| T03 | Codex | 1분 35초 | 299.4초 통과 | 승인(minor 1, nit 1) |
| T04 | 첫 후보 거절(6초) → Claude | 1분 56초 | 215.1초 통과 | 승인(minor 1) |
| T04 다시 | Claude | 22초 | 205.4초 통과 | 승인(바뀐 부분만 봄) |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 22:14:36 → 최종 패키지 22:52:02(37분 26초, T04를 다시 연 것 포함) → 적용 22:52:29(A1). 보류·보수·보고 요청 0 |
| 어디에 썼나 | 검증이 약 32분(86%). 전체 시험이 태스크마다, 통합마다, 마지막에 돈다. 검증이 한 번에 하나라 T04는 앞의 후보 검증과 통합 검증 둘을 기다렸다 시작했다(준비된 뒤 14분 25초) |
| 기준선의 뜻 | 원래 있던 실패를 가진 T02·T03은 그 실패를 새 실패로 세지 않아 통과했다. T01이 통합된 뒤로는 그 실패가 없다. 패키지의 위험 요약에 `preexisting_failures`(T02, T03)와 시험 수 1128 → 1131이 남음 |
| F34 고침(b87) | T03의 통합 검증이, 하나뿐인 검증 자리를 T01의 후보 검증이 쓰는 동안 앞의 통과를 써서 바로 기록됨. 바쁜 때의 첫 실제 확인 |
| F37 고침(b87) | 앱의 계획 그래프를 3초마다 daemon의 답과 견줌(728표본, 태스크 2,912개). 검증 자리를 기다리던 T01은 69표본 모두 실행 중으로 그려지지 않음. 다른 것 11은 세션을 여는 `reserved`를 일하는 중으로 그린 9와, 상태가 바뀌는 순간 둘 |
| F39 고침(b85) | 다시 연 이유가 지시문의 "다시 연 이유"에 그대로 들어가고, worker는 그 문장 하나만 고침 |
| F50 고침(b88) | 첫 후보가 `does not offer "…"`로 거절되어 고침 횟수 없이 0.1초 뒤 다음 후보로 감. 세션의 모델 값과 Claude 자신의 기록이 모두 배정한 모델. 화면: "not … (its model could not be used)" |
| F51 고침(b88) | Antigravity worker가 명령을 시도하지 않고(거절 0) 보고까지 한 turn에 끝냄. 20차에서는 두 worker 모두 보고 요청이 필요했다 |
| 데스크톱 앱 | 계획 승인, 다시 열기, 적용 승인을 모두 포장한 앱의 버튼으로 함. 셋 다 소유자 증명이 붙어 200. 앱의 "Approve plan"과 "Approve apply"는 처음 누른 것 |
| 리뷰가 찾은 것 | T04의 README가 "스킬 폴더에서 `python -m unittest discover`"라고 적은 것이 틀렸다고 리뷰어가 지적함(minor라 막지 않음). 폴더 셋에서 확인하니 시험 0건, 종료 코드 5. 앱에서 이유를 적어 다시 열어 고침. 돌던 최종 검증은 바로 멈추고 남은 프로그램이 없었다 |
| 결과의 독립 확인 | 적용 전에 따로 푼 사본에서: README의 전체 명령 1,131 통과·23 건너뜀(216초), 수집 1,154건, `unittest` 방식 252건, 폴더 연결 실패의 사유가 한글 경로와 함께 한 문장으로 나옴. 전체 명령은 T04를 다시 열기 전의 커밋에서 돌렸고, 최종 커밋은 거기서 README 한 줄만 다르다(고친 명령은 최종 커밋에서 돌려 봄). 적용된 커밋의 트리가 확인한 것과 같음 |
| 실제 모델 | Codex 둘의 자기 기록이 배정한 모델과 강도, Claude 둘의 자기 기록이 배정한 모델(강도는 AO 세션의 값으로 봄). 도중에 다른 모델로 바뀐 것은 없다 |
| 정리 | 작업 트리 다섯 가운데 넷, 브랜치 여섯 가운데 다섯(거절된 시도의 것 포함), 검증용 작업 트리를 지움. 하나는 F59로 남음. 앱을 닫으니 daemon도 끝나고 남은 프로그램이 없음 |

**찾은 것** (`b12_runbook.md` 8절, 모두 고치지 않음)

- **F55**: 새 데이터 폴더를 처음 띄운 직후에는 후보 모델이 모두 "목록에 없음"으로 거절된다. 약 15초 뒤에는 된다.
- **F56**: 읽기 격리를 켜면 Codex 리뷰어의 sandbox가 리뷰용 작업 트리에 들어가지 못한다. 모델 없이 본 것이다.
- **F57**: 통합 검증을 기다리는 태스크의 대기 사유가 앞의 "worker 자리 부족"으로 남는다.
- **F58**: 기준선의 원래 있던 실패가 화면에 "New failures"로 보인다.
- **F59**: Codex worker가 pytest를 돌린 작업 트리를 정리가 지우지 못한다(이 PC의 Python 3.15).

앱은 자기가 띄우지 않은 daemon을 자기 것으로 바꾸므로, 앱으로 실측할 때는 앱을 먼저 띄운다(결함으로 세지 않음).

**하지 않은 것.** F40(승인된 작업 시간을 넘긴 turn을 멈춤)은 그런 turn이 없어 보지 못했다. 막는 지적이나 새로 실패한 시험에서의 보수, 한도에 걸려 다른 구독으로 넘어가는 것, 큰 프로젝트에서의 계획 에이전트도 보지 않았다.

진척: B12 94 → 95(샘플이 아닌 프로젝트의 첫 Run, 포장한 앱의 승인 둘). B10은 "앱 자체에서의 실행"과 "실패·지적이 있는 실제 Run의 표시"가 끝났으나 F57·F58이 화면의 틀린 표시라 99 그대로다. Σ 3089 → 3091, 96.59%. 수용 시험 87% 그대로.

### 6.130 리뷰어 고르기와 Antigravity 리뷰어·계획 에이전트(B23 S6): 엔진과 AO patch b91 (2026-12-23, 새 PC, CL-180)

(6.120~6.129는 다른 두 세션이 잡은 번호다.) 사용자가 "S6 구현"을 골랐다. 구독은 쓰지 않았다: 실제 리뷰어, 계획 에이전트, 로그인한 `agy`의 헤드리스 실행 어느 것도 하지 않았다. 정한 것은 `b23_account_aware_assignment_design.md` 7.1절에 있다.

| 항목 | 결과 |
|---|---|
| 새 시험(엔진) | `engine/reviewer_test.go` 11개와 `reviewer_internal_test.go` 2개: worker의 회사에 따라 리뷰어가 바뀜, 다른 회사가 없으면 같은 회사의 따로 연 세션, 요구하는데 없으면 보류, 실패한 리뷰어를 이 후보에서 건너뜀, 준비되지 않은 리뷰어를 건너뜀, `quota_pace`에서 남은 사용량으로 고름, `shadow`에서는 순서대로, 한도에 걸린 구독의 리뷰어를 건너뜀, 인계는 맞는 리뷰어가 남는 곳으로만, 도는 리뷰가 리뷰어 이름을 알림. `plan`·`router`·`planner`·`clireview`의 시험도 늘림 |
| 새 시험(AO) | `reviewers_test.go` 7개: 설정의 거부 11가지, Antigravity 리뷰어의 회사(모델 이름으로)와 명령, 정책 digest(하나인 설정은 그대로, 순서가 바뀌면 바뀜), 준비 상태가 리뷰어를 모두 보임, 리뷰어의 사용량은 이 PC의 로그인 것, 읽는 CLI와 때. 서비스로 Run 하나를 끝까지: 사용량에 따라 `review-agy`나 `review-claude`가 뽑히고, 건너뛴 이유가 사실에, 회사가 최종 패키지에 남음(T-AQ17) |
| 새 시험(화면) | `managedRunReview.test.ts` 3개(문장, 건너뛴 이유, 8개 언어), `ManagedRunsView.test.tsx`에 하나와 도는 리뷰의 리뷰어 이름. 관리 실행 화면·훅·번역의 시험 868건 통과, 형 검사 오류 0 |
| 화면(개발 서버) | daemon 없이, 20차 실측의 사실을 새 엔진으로 다시 읽은 Run과 만든 예를 넣어 봄. 전에 끝난 Run에도 태스크 넷의 리뷰어 줄이 사실과 같게 나온다(셋은 다른 회사, T04는 worker와 같은 회사). 건너뛴 리뷰어와 이유, 도는 리뷰의 리뷰어 이름도 나온다. 이때 같은 회사인 것과 모르는 것을 한 문장으로 적던 것을 둘로 나눴다 |
| 프런트 전체 | 572개 파일, 시험 9,705건: 통과 9,488, 건너뜀 13, 실패 204(30개 파일). 실패한 수와 파일 수가 6.117과 같고, 관리 실행과 번역의 시험은 그 안에 없다(이름을 하나씩 견주지는 않았다) |
| 변이 확인 | 43군데를 하나씩 망가뜨려 모두 시험이 잡음. 첫 회에 넷을 잡지 못해 시험을 더했다: 앞 후보의 실패를 지금 후보의 것으로 셈, 아무도 맡을 수 없을 때의 순서, 인계가 기록하는 비교표에서 리뷰할 수 없는 worker, 새 후보가 나왔을 때 앞 리뷰어 표시를 지움(`reviewer_internal_test.go` 2개, `TestE2EHandoffRecordsWhoNobodyCouldReview`, `TestDeriveReviewOfTheCandidate`) |
| 엔진 전체 | 221건(변이 확인 뒤 시험만 셋 더해 224건: 셋은 따로 통과). 첫 실행은 220건 통과와 실패 1(아래 줄), 둘째 실행은 221건 모두 통과(넷으로 나눠 489초). 나머지 패키지 25개 통과. Windows·Linux·macOS용 `go vet` 통과 |
| 한 번 실패한 시험(원인 모름) | `TestE2EStaleApplyTarget`이 첫 실행에서 또 실패했다(6.117의 것과 다른 자리). 시험이 직접 부른 `git add -A`가 아무 말 없이 끝 코드 1로 끝났다. 이번에 바꾼 코드가 아니다. 혼자 32번(넷으로 나눠) 다시 돌려 실패 0. 그때 PC에는 다른 세션의 빌드와 시험이 함께 돌고 있었다 |
| AO Go 시험 | 서비스 97건(셋으로 나눔), 세션 어댑터 59.2초, `apispec`, daemon 통과. `httpd/controllers` 4건과 `agent/agy` 2건은 이 PC에서 전부터 실패하던 것과 같다(심볼릭 링크 권한 등) |
| 실제 daemon(구독 없음) | 따로 만든 데이터 폴더와 포트 3927, 세션 0. 리뷰어 셋(`claude`·`codex`·`agy`)과 `agy` 계획 에이전트가 준비 상태에 순서대로 나온다. worker가 쓰지 않는 Claude도 리뷰어라서 사용량을 읽는다. 다른 회사의 리뷰를 요구하는 태스크에서 Antigravity의 Claude 모델은, 리뷰어가 모두 Anthropic이면 `reviewer`로 빠지고 다른 회사의 리뷰어가 있으면 후보로 남는다. `reviewer_binding`과 `reviewer_order`를 함께 적으면 관리 실행이 켜지지 않고 이유가 기록에 남는다 |
| 설치된 `agy` 1.6.3(로그인 없는 빈 홈) | `-p`는 값이 없으면 끝 코드 2. 표준 입력만 주면 print 방식으로 들어가 로그인 주소를 내고 60초가 지나도 끝나지 않는다. `login --status`는 끝 코드 1. 남은 프로세스 없음 |
| AO patch | `b91_managedrun_reviewer_order.patch`(28개 파일, +632 −65). patch 작업 트리 HEAD `e908443655`(b91), tree `c4cc86e29bd7577e254c183fc96b5e84a887c3f4`. `package_check.sh e16e6f002 e908443655`: patch 79개 적용, 같은 tree, 빌드, 서비스 118.884초·httpd 9.604초 통과, PACKAGE CHECK OK. `b12/bin/ao.exe`는 b88 그대로다: 21차 실측을 준비하는 세션이 쓸 수 있어 바꾸지 않았다 |
| 하지 않은 것 | Antigravity의 실제 리뷰와 계획(표준 입력이 지시문으로 읽히는지 포함), 규칙이 고른 리뷰어의 실제 Run, Codex 리뷰어의 실제 실행(격리를 켠 폴더에서는 F56 때문에 막힐 수 있다) |

진척: 값 그대로(P0 밖). Σ 3089, 96.53%. 수용 시험 87% 그대로.

### 6.131 F52·F53 고침: 에이전트가 스스로 거절한 모델·effort를 알아봄, Windows에서 실패하던 시험. AO patch b92 (2026-12-23, 새 PC, CL-181)

사용자 결정 "F52·F53 고침". 구독은 쓰지 않았다: 실제 worker도 Claude Code도 띄우지 않았다. 엔진(`managedrun`)은 바꾸지 않았다.

| 항목 | 결과 |
|---|---|
| 실제 응답(F52) | 설치된 `claude-agent-acp` 0.70.0의 코드에 만든 세션을 넣고 `session/set_config_option`을 보내 JSON을 그대로 받음(Claude Code와 로그인 없음). 없는 모델: `-32603`, `Internal error`, `data.details` = `Invalid value for config option model: claude-sonnet-5-6`. 별칭 `opus`도 같은 꼴. 없는 effort: `Invalid value for config option effort: max`. effort가 없는 모델: `Unknown config option: effort`. 끝난 세션과 없는 세션, Claude Code가 낸 오류도 번호가 `-32603`이다: 번호로는 가릴 수 없다 |
| 새 시험(F52) | `chatdriver/acp`의 `TestACPDriverReadsAnAgentsRefusalOfAManagedWorkersOption`, 아홉 경우. 관리 세션에서 모델, 별칭, effort, effort가 없는 모델의 거절은 `ErrChatConfigOptionInvalid`와 AO의 문구가 된다. 일반 세션, 다른 값, 다른 설정, 없는 세션, 끝난 세션의 오류는 에이전트의 것 그대로다. `managedrunsession`의 `TestModelRefusals`에 하나(effort가 아예 없음). 그 문구에서 다음 worker로 가는 것은 전부터 `TestEngineGoesOnPastARefusedModel`이 본다 |
| F53 | 고치기 전 `TestLaunchPointsTheServerAtItsHarness` 실패, 고친 뒤 통과. 같은 이름을 쓰던 `TestHarnessPathFollowsASymlinkedServer`도 고쳤으나 이 PC에서는 심볼릭 링크 권한이 없어 건너뛴다(확인 못 함) |
| 변이 확인 | 9군데를 하나씩 망가뜨려 모두 시험이 잡음(코드의 `.exe`를 빼면 F53의 시험이 실패하는 것 포함). 처음에 넣은 오류 번호 조건은 잡는 시험이 없었고, 글을 똑같이 견주므로 필요도 없어 지웠다 |
| 패키지 시험 | `chatdriver/acp` 18.7초, `claudeacp` 1.5초, `agyacp` 2.0초, `managedrunsession` 49.4초 통과. Windows·Linux·macOS용 `go vet` 통과. `chatdriver`의 나머지 가운데 넷(`codexappserver`, `cursoracp`, `kimiacp`, `persistenthost`)은 이 PC에서 75건이 실패한다: b91의 파일로 돌려도 같은 75건이다(`/tmp/ws`가 절대 경로가 아님, 심볼릭 링크, 파일 권한 등 AO 원본의 시험) |
| AO patch | `b92_managedrun_agent_option_refusal.patch`(4개 파일, +91 −7). patch 작업 트리 HEAD `d4dfe9eda4`(b92), tree `8f77c78437d7aee930732211c1412bfa9c0e27d0`. `package_check.sh e16e6f002 d4dfe9eda4`: patch 80개 적용, 같은 tree, 빌드, 서비스 109.231초·httpd 9.291초 통과, PACKAGE CHECK OK |
| 하지 않은 것 | 실제 Claude worker에서 보는 것(구독을 씀, 목록을 모르는 세션이 드물다). `b12/bin/ao.exe`는 다시 빌드하지 않았다(b88 그대로) |

진척: 값 그대로.

### 6.132 F55~F59 고침: 21차 실측에서 찾은 결함 다섯. 엔진과 AO patch b93, `b12.ps1` (2026-12-23, 새 PC, CL-182)

사용자 결정 "F55~F59 고치기". 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았다.

| 항목 | 결과 |
|---|---|
| 새 시험 | F55: `TestAModelListAOHasYetToReadIsNotAnUnknownModel`, `TestPlansWaitForTheModelLists`, `TestAPlanRequestStopsWaitingForAModelList`와 daemon의 등록 시험에 한 줄. F57: `TestAReadyTaskIsShownWaitingForTheIntegration`(두 경우: host를 기다림, 뒤에서 도는 중). F58: 기준선 예시를 실제 값(`regression`, 비지 않은 `newFailures`)으로 바꿈, 새 대기 사유 두 줄. F59: `leftovers_test.go` 2개 |
| F55, 실제 daemon | 빈 데이터 폴더로 띄우고 등록 직후 같은 계획을 되풀이해 넣음. 0.8초와 2.5초: 409 `MANAGED_RUN_MODELS_NOT_READ`. 4.1초: 받아들여짐. 원장의 Run은 하나뿐이다(거절된 둘은 남지 않음). 승인하지 않았다 |
| F56, 실제 Codex sandbox(모델 없음) | Codex 리뷰어가 있는 설정: `review` 작업 트리에서 명령이 시작되고 `git log`와 PowerShell 읽기가 되며 쓰기는 거부. 소유자 설정·원장·검증 기록·소유자 검사는 모두 거부 그대로. Codex가 없는 설정으로 `setup`을 다시 하면 닫히고, 고치기 전과 같은 `CreateProcessWithLogonW failed: 267`이 나온다. `isolation-check`는 두 설정에서 모두 통과 |
| F58, 실제 daemon과 화면 | 원래 실패하는 시험 하나를 둔 샘플의 기준선(`fail`, `regression`, 새 실패 1)을 개발 서버 화면에서 봄: "What fails here already is not counted against a task." 아래에 "Already failing: tests.test_legacy::test_old", `regression`은 보이지 않음 |
| F59, 실제 Codex sandbox(모델 없음) | 미리 만든 `.pytest_cache`로 `pytest --lf`가 돌고(폴더 안의 파일은 sandbox 계정이 만듦), 끝난 뒤 사용자 계정의 `git clean -x`가 모두 지움 |
| 변이 확인 | 17군데를 하나씩 망가뜨려 모두 시험이 잡음(F55 7, F57 2, F58 3, F59 5) |
| 엔진 | 시험 함수 225개를 둘로 나눠 모두 통과(뒷절반 156초, 앞절반 948.8초: 다른 시험들과 함께 돌아 느렸다). `MANAGEDRUN_ASYNC_CHECKS=1`로 대기·host·통합 시험 통과(253.9초). 나머지 패키지 모두 통과, `go vet` 통과. 커밋 직전(12-24) F65의 고침(6.134)과 합친 엔진으로 225개를 다섯으로 나눠 다시 돌려 모두 통과 |
| AO Go 시험 | 관리 실행 서비스 154.3초, 세션 어댑터 65.5초, `httpd` 9.5초 통과. `service/agent`·`daemon`·`httpd/controllers`에서 실패하는 93건은 고치기 전 코드(b88)에서도 이름까지 같다(이 PC의 폴더 권한과 심볼릭 링크 권한) |
| 화면 | 관리 실행 화면·훅·번역의 시험 142건 통과, 형 검사 오류 0 |
| AO patch | `b93_managedrun_wait_evidence_models_leftovers.patch`(20개 파일, +514 −16). patch 작업 트리 HEAD `e75597ee7b`(b93), tree `dc286a095661de85196b998a07a112f784a14afa`. `package_check.sh e16e6f002 e75597ee7b`: patch 81개 적용, 같은 tree, 빌드, 서비스 108.814초·httpd 14.980초 통과, PACKAGE CHECK OK. `b12/bin/ao.exe`를 b93과 지금 엔진으로 다시 빌드함 |
| 하지 않은 것 | 구독을 쓰는 확인: Codex의 실제 리뷰, 실제 worker가 pytest를 돌린 작업 트리의 정리, 실제 Run의 `integration_pending`. 21차에서 남은 작업 트리 하나는 그대로다(관리자만 지울 수 있다) |

진척: 값 그대로(찾은 공백을 메운 것). Σ 3091, 96.59%. 수용 시험 87% 그대로.

### 6.133 Antigravity의 실제 리뷰 한 번: 지시문은 들어갔고, 결과는 없음 (2026-12-23, 새 PC, F65)

사용자 허락 "실제 리뷰 한 번". Antigravity 구독으로 모델을 한 번 불렀다. 코드는 바꾸지 않았다. daemon과 Run은 쓰지 않았고, 엔진의 부품을 그대로 부르는 작은 실행기로 했다: 관리 환경(`envguard`), `clireview.Agy`와 `clireview.Exec`, 지시문(`review.RenderBrief`), 결과 읽기와 인용 대조, 스냅숏 검사.

| 항목 | 결과 |
|---|---|
| 시킨 것 | 버리는 저장소의 작은 Python 변경(파일 3개, 시험 4개 통과). 일부러 넣은 결함 둘: `clamp`가 `low > high`에서 오류를 내지 않음(README는 낸다고 함), `mean`이 `//`로 나눠 소수를 버림 |
| 명령 | `agy --model gemini-4-neon-high --mode plan --sandbox --no-server --output-format text`(agy 1.6.3), 지시문 2,397바이트는 표준 입력. 가짜 프로그램으로 먼저 돌려 실행기가 결과를 읽는 것을 확인함 |
| 지시문 | **읽혔다.** agy의 대화 기록에 지시문이 사용자의 말로 들어 있다. `--mode plan` 때문에 맨 앞에 `/plan `이 붙는다. 모델은 청한 것이 쓰였다 |
| 결과 | **없다.** 14.6초 만에 종료 코드 0, 출력 0바이트. 엔진은 "ended without a result object"로 읽어 이 리뷰를 쓸 수 없는 것으로 다룬다: 승인으로 읽히지 않는다 |
| 원인(F65) | 모델이 지시문대로 `git diff …; git log …`를 부르자, 물어볼 사람이 없는 print 방식이 그 요청을 거절하고 곧바로 턴 전체를 취소했다(agy의 기록: `Print mode: soft-denying tool confirmation "Bash"`, 이어서 `CancelCascadeInvocation requested`). 함께 부른 파일 읽기 셋도 취소됐다. worker에서 본 F51과 같은 꼴이다. 리뷰 지시문은 `git diff`, `git show`, `git log`를 쓰라고 하므로 지금대로면 다시 해도 같을 것으로 본다 |
| 남긴 것과 바뀐 것 | 작업 트리와 git 설정은 그대로(엔진의 검사 통과). agy의 설정 파일도 그대로. 남은 프로세스 없음. agy의 대화 기록 하나가 사용자 폴더에 남아 있다 |
| 보지 못한 것 | 리뷰의 질(결함 둘을 찾는지), 이 방식에서 파일 읽기가 허용되는지, 결과 객체의 모양, 계획 에이전트(같은 명령을 쓰므로 명령을 부르면 같은 일이 생길 것으로 보지만 해 보지 않음) |

진척: 값 그대로(P0 밖 B23).

### 6.134 F65 고침: 명령을 부를 수 없는 리뷰어와 계획 에이전트. 엔진만 (2026-12-24, 새 PC, CL-183)

사용자 결정 "F65 고침". 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았다. AO patch는 없다.

| 항목 | 결과 |
|---|---|
| 새 시험 | `review`: `TestInlineChange`(실제 git. 외부 diff·textconv·색·접두사·문맥 0줄·이름 바꾸기 끔을 설정에 심어도 그대로 나오고 심은 프로그램이 돌지 않음, 한글 파일 이름, UTF-8이 아닌 파일), `TestInlineShowsWholeFilesOrNamesThem`, `TestRenderBriefWithoutCommands`. `clireview`: `TestReviewWithoutCommands`(지시문에 변경이 들어감, 변경을 읽지 못하면 리뷰어를 부르지 않음, 빈 답의 글), 계획 에이전트와 명령의 시험에 몇 줄. 엔진의 첫 E2E 시험에 한 줄 |
| 같은 시험 저장소의 지시문 | 6.133의 실행기를 고친 엔진으로 다시 지어 가짜 프로그램으로 돌림: 2,397 → 4,244바이트. "Use `git diff`"가 사라지고 변경 전체와 규칙이 들어감. 나머지는 같다 |
| 변이 확인 | 21군데를 하나씩 망가뜨림. 처음에 둘을 놓쳤다: 문맥 줄 수를 빼도 통과하던 시험은 고쳐서 잡는다. 다른 하나(크기가 한도와 똑같을 때의 비교)는 결과가 같아 잡을 것이 없다. 나머지 19는 처음부터 잡음 |
| 엔진 | 두 상태에서 돌림. (1) 저장소의 엔진(`3358180`)에 이 고침만 얹은 것: 엔진 시험을 셋으로 나눠 모두 통과(각 6분 35~49초), 나머지 25개 패키지와 `go vet` 통과. (2) 아직 커밋하지 않은 F55~F59의 `host.go`·`step.go`까지 있는 것: 모두 통과(각 7분 40~52초, 변이 확인과 함께 돌림), Windows·Linux·macOS용 `go vet` 통과 |
| AO | (2)의 엔진으로 돌림. `package_check.sh e16e6f002 e75597ee7b`: patch 81개(b93까지. b93은 이때 저장소에 아직 없었다) 적용, 같은 tree, 빌드, 서비스 108.455초·httpd 9.290초 통과, PACKAGE CHECK OK. `b12/bin/ao.exe`도 b93과 (2)의 엔진으로 다시 빌드함(띄워 보지는 않음) |
| 하지 않은 것 | **실제 Antigravity 리뷰와 계획(구독)**: 모델이 정말 명령을 부르지 않는지, 이 방식에서 파일 읽기가 허용되는지, 리뷰의 질은 모른다. 256KiB를 넘는 변경은 만든 글로만 봤다 |

진척: 값 그대로(P0 밖 B23).

### 6.135 Antigravity의 실제 리뷰, F65를 고친 뒤 한 번: 끝까지 답했고 심은 결함 둘을 찾음 (2026-12-24, 새 PC, CL-183)

사용자 허락 "실제 리뷰 한 번". Antigravity 구독으로 리뷰를 한 번 시켰다. 6.133과 같은 저장소, 같은 변경, 같은 모델(`gemini-4-neon-high`), 같은 실행기이고 엔진만 고친 것(`21c3978`과 같은 `review`·`clireview`)이다. daemon과 Run은 쓰지 않았다. 코드는 바꾸지 않았다.

| 항목 | 결과 |
|---|---|
| 끝 | 44.8초, 종료 코드 0, 답 3,710바이트. 결과 객체가 읽힘. 판정 `changes`, 채택을 막음 |
| 심은 결함 | **둘 다 찾음**, 둘 다 major. `clamp`가 `low > high`에서 `ValueError`를 내지 않음(`stats.py` 3행), `mean`이 `//`를 씀(10행). 요구별 판정도 맞음: REQ-1·REQ-2 `partial`, REQ-3 `met` |
| 더 찾은 것 | minor 둘: 두 결함을 시험이 다루지 않음. 둘 다 사실이다. 틀린 지적은 없었다 |
| 인용 대조 | 넷 모두 경로·줄·글이 맞아 엔진이 받아들임 |
| 명령 | **한 번도 부르지 않음**. agy의 기록에 거절과 취소가 없다. 부른 도구는 파일 읽기 셋(바뀐 파일 셋)이고 모두 허용됨: 이 방식에서 작업 트리의 파일은 묻지 않고 읽는다 |
| 바뀐 것 | 작업 트리·git 설정·agy의 설정 파일 그대로, 남은 프로세스 없음. agy의 대화 기록 하나가 사용자 폴더에 더 남음 |
| 보지 못한 것 | 한 번, 파일 셋짜리 작은 변경의 결과다. 큰 변경, 결함이 없는 변경에서 틀린 지적을 하는지, 재리뷰(delta·dispute), 규칙이 고른 실제 Run의 리뷰, 계획 에이전트는 보지 않았다 |

이로써 Antigravity를 `reviewer_order`에 적어도 된다. `planner`는 실제 계획을 한 번 보기 전에는 쓰지 않는다.

진척: 값 그대로(P0 밖 B23).

### 6.136 22차 실측: 리뷰어를 규칙이 고르고 계획을 Antigravity가 만든 Run 하나 (2026-12-24, 새 PC, B23 S6)

사용자가 "22차 실측"을 고르고, 계획("승인하고 시작")과 적용("적용 승인")을 따로 허락했다. 절차는 `b12_runbook.md` 33절이다. 코드는 바꾸지 않았다. 구독의 사용량 숫자는 적지 않는다(이 PC의 `.ao-t22\b12\logs`에만 있다).

**준비.** 새 데이터 폴더 `.ao-t22`(포트 3931), b93과 CL-183까지의 `ao.exe`. 시험 프로젝트는 `b12/sample`의 복제본에 **원래 실패하는 시험 하나**를 더한 것이다. 요청은 20차의 `request-mixed.json`에 그 실패를 고치지 말라는 말을 더했다. 후보는 20차와 같은 셋, `quota_pace`, 동시 worker 2. 새로운 것: `reviewer_order`에 Claude·Codex·Antigravity, `planner`는 Antigravity(`gemini-4-neon-high`), 읽기 격리를 켠 채 Codex를 리뷰어로 둠.

**계획**

| 항목 | 결과 |
|---|---|
| Antigravity가 만든 첫 실제 계획 | 요청부터 1분 40초, **첫 시도에** 태스크 4개. 계획 검사 오류 0, 경고 2(위험이 높은 T03에 `test_first`가 없음, T04의 사람이 볼 기준). 질문 0 |
| 도구 | 파일 읽기 9번뿐이고 명령은 부르지 않음(F65의 규칙이 계획에서도 지켜짐). 작업 트리는 지워짐 |
| 배정 | T01·T02 `any` 셋 모두, T03(위험 높음) Codex만, T04 `ordered` Claude 다음 Codex. 소유자의 설명과 `max_risk`를 지켰고 이유가 태스크마다 다름. 20차에 Claude가 만든 계획과 같은 나눔이다 |
| F55 | 빈 데이터 폴더의 daemon이 뜬 지 1초 뒤에 맡겼다. 거절되지 않았고 에이전트는 약 15초 뒤에 시작됨(모델 목록을 기다림) |

**실행**

| 태스크 | worker | 규칙이 고른 리뷰어 | 지나친 리뷰어와 이유 | 리뷰 시간 |
|---|---|---|---|---|
| T01 곱셈 | Antigravity | Codex | Claude `less_left` | 42초 |
| T03 반올림 | Codex | Antigravity | Claude `less_left`, Codex `same_provider` | 90초 |
| T02 나눗셈 | Antigravity | Codex | Claude `less_left` | 42초 |
| T04 설명서 | Claude | Antigravity | Claude `same_provider`, Codex `less_left` | 54초 |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 01:23:02 → 최종 패키지 01:28:37(5분 35초) → 적용 01:30:18(A1). 네 태스크 모두 첫 시도에 통합. 보류·보수·인계·재시도 0 |
| 리뷰어 고르기(T-AQ17의 실제 확인) | 네 번 모두 worker와 다른 회사(`different_provider`). 쓴 리뷰어와 지나친 이유가 `ReviewCompleted`에, 독립이 최종 패키지에 남음 |
| Antigravity 리뷰어(F65) | 두 번 다 명령 없이 파일만 읽고(8번, 11번) 끝까지 답함. 둘 다 승인. 결함이 없는 변경에서 틀린 지적을 하지 않음 |
| Codex 리뷰어(F56) | 읽기 격리를 켠 폴더에서 `codex exec`의 명령이 거부 없이 돎(두 리뷰에서 각 3번). `git diff`의 출력과 바뀐 파일을 읽었고 둘 다 끝까지 답함. 지적 없음 |
| 원래 있던 실패(F58의 판정) | 기준선이 그 시험 하나를 적고, 네 후보·통합·최종 검증은 통과. 최종 패키지의 `preexisting_failures`에 태스크마다 남음. 화면은 보지 않음 |
| Antigravity worker(F51) | 두 번 다 명령을 시도하지 않고 한 turn에 보고까지 감. 보고 요청 0(20차에는 둘 다 한 번씩) |
| 실제 모델 | AO 세션의 값이 배정과 같음(Antigravity 둘, Claude). Codex는 자기 기록에서 `gpt-6.3-astra`, `medium`. Claude의 응답 기록도 모두 `claude-sonnet-5-5` |
| 결과물 | commit 4개. 따로 푼 사본에서 28개 중 27개 통과, 실패 하나는 원래 있던 것. 반올림의 경계값 11개(호출한 쪽의 낮은 정밀도까지 22번)와 거부하는 입력 9개를 시험 밖에서 확인. 설명서의 예 20개가 돎. 설명서는 `1250`을 백의 자리로 올린 결과 `Decimal('1.3E+3')`을 풀어 설명하지 않는다(막을 일은 아님) |
| 정리(F59) | 작업 트리 4, 브랜치 4, 검증용 작업 트리를 모두 지움. `.pytest_cache`는 네 작업 트리에 미리 만들어져 있었고 Claude worker의 pytest가 그것을 씀. **Codex worker는 스스로 캐시를 끄고 돌려** F59가 나던 바로 그 경우는 생기지 않음. daemon을 끈 뒤 남은 프로세스 없음 |

**찾은 것**

- **F66**: 설정으로 Codex와 Claude 리뷰어의 모델과 추론 강도를 정할 수 없고, 무엇으로 리뷰했는지 원장에도 남지 않는다. CLI의 기본값, 곧 사용자의 개인 설정을 따른다. 이번 Codex 리뷰 둘은 `xhigh`로 돌았다(worker는 `medium`). 판정에는 문제가 없었지만 작은 변경에도 구독을 많이 쓰고, 사용자가 자기 CLI 설정을 바꾸면 리뷰가 소리 없이 달라진다. 고치지 않았다(결정이 필요하다).
- 결함이 아닌 것: 리뷰는 한 Run에 하나씩만 돈다(CL-130의 결정). 이번에는 5분 35초 가운데 리뷰가 3분 48초였고, T03은 33초, T02는 47초를 앞 리뷰가 끝나기를 기다렸다. 그동안 상태는 "reviewing"이다.

**보지 못한 것.** 화면(개발 서버의 origin을 허용하지 않았고 앱도 띄우지 않음), F57의 `integration_pending`(그런 때가 없었음), F59의 원래 경우, 리뷰어가 실패해 다음 리뷰어로 가는 것, 재리뷰, 결함이 있는 후보의 실제 Run 리뷰, 큰 변경, F52의 실제 Claude worker, 한도에 걸려 넘어가는 것.

이로써 `planner`에도 Antigravity를 적어도 된다. 작은 프로젝트의 계획 하나를 본 결과다.

진척: 값 그대로(B23은 P0 밖. B12의 남은 것에서 F55·F56의 실제 확인이 끝남).

### 6.137 F66 고침: 리뷰어의 모델과 추론 강도를 정하고 기록함 (2026-12-24, 새 PC, CL-184, b94)

사용자 결정 "F66 고침". 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았다.

| 항목 | 결과 |
|---|---|
| CLI가 듣는 방법 | Codex 0.166.0-alpha.6과 0.179.0에 `config/read`로 물음(모델 호출 없음). 그대로면 사용자의 `xhigh`, `-c model_reasoning_effort=low`를 붙이면 `low`. 새 명령줄은 두 Codex와 Claude Code 2.1.346이 모두 읽음(`--help`, `--version`까지만). Claude Code는 모르는 강도를 경고만 하고 자기 기본값으로 돌고, Codex는 모르는 강도를 그대로 받는다: 그래서 설정을 읽을 때 거절한다 |
| 새 시험 | 엔진: `TestCommandsWithModelAndEffort`(명령 여덟 가지. 적지 않으면 전과 같은 명령), `TestDroppedVariables`, `TestPartyModel`(앞 버전의 사실과 글은 그대로), `TestE2EReviewerModelIsRecorded`(사실·태스크·최종 패키지). AO: `TestReviewerModelAndEffort`(설정 → 명령 → 기록, 계획 에이전트도), `TestReviewerModelIsPolicy`, 설정 거절 일곱, 준비 상태, 모델을 적은 리뷰어의 한도, 서비스 E2E에 기록 확인. 화면: 리뷰 줄과 준비 상태 목록, 8개 언어 |
| 고친 옛 시험 | 셋: 최종 패키지와 준비 상태가 이제 "CLI의 설정을 따름"을 함께 적는다 |
| 엔진 전체 | 엔진 시험을 셋으로 나눠 모두 통과(각 8분 49초~9분 34초, 다른 시험과 함께 돌림), 나머지 패키지 통과, Windows·Linux·macOS용 `go vet` 통과 |
| AO | 관리 실행 서비스 102개 가운데 100개가 처음에 통과했고, 둘은 최종 패키지의 옛 글을 기대하던 것이라 예상값을 고쳐 통과. httpd·세션 어댑터·daemon은 이 PC에서 전부터 실패하던 다섯(controllers 4, daemon 1)만 실패. 세 운영체제용 `go vet` 통과 |
| 화면 | 관리 실행의 시험 파일 둘(79개) 통과, 타입 검사 통과. 전체 9,706개 가운데 실패는 이 PC에서 전부터 실패하던 204개 그대로(새 실패 0, 관리 실행과 번역에는 없음) |
| 변이 확인 | 35군데를 하나씩 망가뜨림: 모두 잡음(한 군데는 처음에 변이가 컴파일되지 않아 바꿔서 다시 함) |
| 패키지 | `package_check.sh e16e6f002 9978ee0ca7`: patch 82개(b94까지) 적용, 같은 tree, 빌드, 서비스 138.896초·httpd 9.679초 통과, PACKAGE CHECK OK |
| 실제 daemon | 새로 빌드한 `b12/bin/ao.exe`를 따로 만든 데이터 폴더와 포트 3933으로 띄움(Run 없음, 모델 호출 없음). 리뷰어 넷과 계획 에이전트의 모델·강도와 "CLI의 설정을 따름"이 준비 상태 API에 맞게 나옴. 틀린 강도(`claude`의 `ultra`)와 `agy`의 `effort`는 이유를 로그에 적고 거절. 끈 뒤 남은 프로세스 없음. **찾은 것 F67**: 설정이 틀리면 daemon은 그 이유를 로그에만 적고, API와 화면은 "관리 실행 설정이 없다"고만 한다(b16부터 그랬다). 고치지 않았다 |
| 하지 않은 것 | **실제 리뷰(구독)**: 적은 모델과 강도로 정말 도는지는 다음 실제 리뷰에서 CLI의 기록과 견줘 본다. 앱의 화면도 띄우지 않았다(부품 시험만) |

진척: 값 그대로(P0 밖 B23).

### 6.138 F67 고침: 설정을 읽지 못한 이유를 API와 화면에 보임 (2026-12-24, 새 PC, CL-185, b95)

사용자 결정 "F67 고침". 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았고 Run도 만들지 않았다.

| 항목 | 결과 |
|---|---|
| 새 시험 | `TestUnreadableSettingsAreNamed`(준비 상태·만들기·계획 요청·목록·상세·명령 여섯 길이 모두 이유로 답함, host 상태, 원격 호출자에게는 내용 없이, 허용 밖 프로젝트는 전과 같은 답), `TestLoadConfig`에 줄 번호와 이름순, `TestManagedRunServiceSaysWhySettingsAreUnreadable`(실제 파일 → daemon의 연결 → 답), route 시험, 화면 시험 하나(이유가 한 번만, 다른 오류는 그대로, 고친 뒤 사라짐) |
| AO | 관리 실행 서비스의 시험을 셋으로 나눠 모두 통과. `httpd`, `apispec`, 세션 어댑터도 통과. `httpd/controllers` 4개와 `daemon` 1개는 고치기 전부터 이 PC에서 실패하던 것뿐. `go vet`은 windows·linux·darwin 통과 |
| 화면 | 관리 실행 화면과 번역의 시험 98개 통과, 타입 검사 통과. 전체 9707개 가운데 실패 204개는 고치기 전과 같은 시험들이다(새 실패 0) |
| 변이 확인 | 일부러 망가뜨린 29가지(Go 22, 화면 7)를 시험이 모두 잡음. 처음에 놓친 셋(읽히지만 틀린 원격 허용, 답의 칸 이름, 이유를 두 번 보임)은 시험을 더하거나 고쳐 잡음 |
| 패키지 | AO 기준 커밋에 patch 83개를 처음부터 차례로 적용: tree가 작업 트리와 같음(`27512c105a…`), 빌드와 관련 시험 통과 |
| 실제 daemon | 새로 빌드한 `b12/bin/ao.exe`를 따로 만든 데이터 폴더와 포트 3933으로 네 번 띄움. 모르는 강도: 프로젝트·리뷰어·쓸 수 있는 값까지, 빠진 쉼표: 7번째 줄, 숫자로 적은 강도: 13번째 줄과 칸 이름을 답함. 바른 설정에서는 그 말이 없음 |
| 화면 눈으로 보기 | 위의 daemon이 준 답을 그대로 돌려주는 모의 서버에 개발 서버 화면을 붙여 밝은·어두운 화면에서 봄(영어). daemon에 바로 붙이지는 않았다: 개발 서버의 origin 허용은 따로 승인받는 일이다. 데스크톱 앱에서는 보지 않았다 |
| 하지 않은 것 | 데몬을 다시 시작하지 않고 고친 설정을 읽는 것(정한 것 4), 한 프로젝트만 틀려도 모두 꺼지는 것을 바꾸는 것(정한 것 5) |

진척: 값 그대로(결함 고침).

### 6.139 23차 실측: 계산기(일반·공학·프로그래머)를 처음부터 만드는 Run 하나 (2026-12-24, 새 PC)

사용자 결정: "지금까지 작은 작업만으로 확인한 것이라 불안하다. 다음 실측으로 '일반, 공학, 프로그래머 용 계산기를 구현한다'". 계획("승인하고 시작")과 적용("적용 승인")은 따로 허락받았다. 절차는 `b12_runbook.md` 34절이다. 코드는 바꾸지 않았다. 구독의 사용량 숫자는 적지 않는다.

**준비.** 새 데이터 폴더 `.ao-t23`(포트 3932), b95와 CL-184까지의 `ao.exe`. 시작 저장소에는 화면과 계산 규칙의 약속(`docs/screen.md`), `package.json`, 시험 하나, 프로젝트 스킬 `calc-test-style`만 두었다. 후보 셋(Codex·Claude·Antigravity), `quota_pace`, 동시 worker 3. 리뷰어 셋과 계획 에이전트에 모델과 강도를 적었다(F66). 정답이 적힌 브라우저 확인 183개는 Run 전에 만들어 Run의 폴더 밖에 두었다.

**계획.** Claude(`claude-opus-5-6`, `high`)가 첫 시도에 약 1분 30초 만에 태스크 6개: T01 계산의 바탕 → T02 일반·T03 공학·T04 프로그래머(함께) → T05 화면 → T06 설명서. 오류 0, 경고 6(사람이 볼 기준 2, `test_first` 없음 4). 같은 날 아침의 첫 계획은 Claude가 주간 여유분 규칙으로 후보에서 빠져 있어 승인하지 않고 거두었다(사용자 결정: 밤에 다시 계획).

**실행**

| 태스크 | worker | 작업 | 리뷰어 | 리뷰(기다림 포함) |
|---|---|---|---|---|
| T01 계산의 바탕 | Codex | 168초 | Antigravity | 227초, 승인 |
| T02 일반 | Antigravity | 196초 | Claude | 139초, 승인 |
| T03 공학 | Codex | 131초 | Antigravity | 398초, 승인 |
| T04 프로그래머 | Codex | 114초 | Antigravity | 173초, 승인 |
| T05 화면 | Codex(Claude가 먼저 뽑혔으나 시작 못 함: F68) | 256초 | Antigravity | 167초, 승인 |
| T06 설명서 | Antigravity | 306초 + 보수 93초 | Claude | 88초 변경 요청(지적 4) → 47초 승인 |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 23:09:44 → 최종 패키지 23:41:51(32분 7초) → 적용 23:54:39(A1). 보류·질문 0, 보수 1 |
| 동시 실행 | T02·T03·T04가 함께 돎. 리뷰는 하나씩이라 T03은 앞의 두 리뷰를 기다림 |
| 결과물 | commit 6개, 파일 14개, +1,926/−4. 소유자의 파일(약속·`package.json`·스킬·원래 시험)은 그대로. 시험 1 → 291개, 모두 통과 |
| 미리 만든 확인 | 실제 브라우저에서 **183/183**(일반 51, 공학 54, 프로그래머 53, 모드 넘어가기 5, 화면 4, 키보드 7 등). 최종 패키지와 적용된 저장소 폴더에서 같음 |
| 결과를 본 뒤 더한 확인 | 38/47. 하나는 약속에 없는 경우다. **여덟은 실제 결함**: 공학 모드가 약속한 유효 숫자 12자리를 1에 아주 가까운 수의 `ln`·`log`·거듭제곱·`acos`와 큰 라디안 각에서 지키지 못함 |
| 사람이 볼 기준 | 폭 360픽셀에서 넘치지 않음(64비트 −1의 2진수도), 키보드 초점이 보임, 설명서는 약속과 맞음. Claude가 화면 사진과 글로 확인했고 사용자에게 사진을 보냄 |
| 리뷰의 독립 | 일곱 번의 리뷰 모두 worker와 다른 회사 |
| F66의 실제 확인 | 계획과 Claude 리뷰의 응답 기록에 적힌 모델이 설정과 같음(`claude-opus-5-6`, `claude-sonnet-5-6`) |
| 시작하지 못한 worker | F52의 길이 실제로 돎: "쓸 수 없는 모델"로 읽고 예약을 풀어 약 6초 뒤 Codex로 넘어감 |
| 정리 | 작업 트리 6, 브랜치 7, 검증용 작업 트리를 모두 지움. daemon 종료 |

**찾은 것** (고치지 않았다)

- **F68**: Claude worker를 `claude-sonnet-5-6`으로 시작할 수 없다. AO의 모델 목록은 제공자의 API에서 오고(`source` = `provider`), 채팅 세션이 받는 목록은 Claude CLI의 선택 목록에서 온다. CLI 2.1.346의 선택 목록에는 5.6이 없고, AO가 넘긴 사용자 지정 모델도 5.5는 더해지는데 5.6(Sonnet, Opus)은 더해지지 않는다(따로 띄운 daemon에서 모델을 부르지 않고 확인. CLI가 왜 빼는지는 모른다). 헤드리스 `claude -p`에서는 같은 모델이 돈다. 그래서 준비 상태와 계획에는 쓸 수 있다고 나오고 시작할 때에야 실패한다.
- **F69**: worker가 완료 보고의 `open_issues`에 적은 것이 원장에만 남고 API·화면·최종 패키지에 나오지 않는다. T02는 "시험을 직접 돌리지 못했다", T05는 "화면을 보지 못했다"고 적었다. 시험은 host의 검증이 돌렸으므로 결과에는 문제가 없었지만 소유자는 알 수 없었다.
- **F70**: 뒤 태스크의 리뷰에서 드러난 앞 태스크의 결함이 소유자에게 따로 보고되지 않는다. T06의 리뷰가 "12자리"를 약속대로 지키지 못한다고 지적했고, 범위가 설명서뿐이라 "알려진 한계"로 적는 것으로 끝났다. T03의 리뷰는 이 결함을 찾지 못했다.
- **F71**: T05의 Codex worker가 화면을 보려고 전역 스킬 `ego-browser`(사용자의 로그인된 브라우저를 씀)와 PC 조작 도구로 Chrome·Edge를 열려 했다. sandbox와 Codex의 승인 절차가 막아 열리지 않았다. 관리 실행 자신은 worker가 전역 스킬과 플러그인으로 사용자의 데스크톱에 닿는 것을 제한하지 않는다.

**함께 물은 네 가지** (구독을 쓰지 않는 확인과 이 Run에서 본 것)

1. 기존 도구에서 이미 열린 세션을 AO에서 이어 다룰 수는 없다. AO는 자기가 시작한 세션만 다룬다.
2. 전역 스킬과 저장소에 commit된 프로젝트 스킬은 세 도구 모두에 보인다. commit하지 않은 프로젝트 스킬은 Claude에만 보인다. 이 Run에서 Codex worker 넷, 계획 에이전트, Claude 리뷰어가 `calc-test-style`을 열어 읽었다. Antigravity는 기록에 그 파일이 나오지만 열었는지는 확인하지 못했다.
3. AO에는 스킬·플러그인을 등록하는 기능이 없다. 각 도구의 폴더와 명령으로 등록한다.
4. AO 세션을 원래 도구로 여는 버튼은 없다. 대화는 각 도구에 남으므로 그 도구의 이어 열기 명령을 쓸 수 있다(실제로 이어 보지는 않음).

**보지 못한 것.** 관리 실행의 화면(드라이버만 씀), Claude worker, 실제 Codex 리뷰(이번에는 뽑히지 않음), 한도에 걸려 넘어가는 것, F57의 `integration_pending`.

진척: 값 그대로(더 큰 결과물을 끝까지 냈지만 F68~F71이 열려 있어 B12를 올리지 않는다).

### 6.140 F68~F71 고침: 23차 실측이 찾은 넷 (2026-12-25, 새 PC, CL-186~CL-189, b96)

사용자 결정 "4개 항목 순서대로 모두 고친다." 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았고 Run도 만들지 않았다.

| 항목 | 결과 |
|---|---|
| F68 판정 기준 | 설치된 Claude CLI(2.1.346)가 시작 응답(`initialize`)에 적는 모델과, 이름을 직접 주었을 때 목록에 넣는 모델. AO 목록의 16개 모두에서 ACP 다리가 `session/new`에서 받아 주는 것과 같은 답이었다. 받지 않는 것: `claude-opus-5-6`, `claude-sonnet-5-6`, `claude-sonnet-4-6` |
| F68 실제 daemon | 23차 기록의 사본을 따로 만든 데이터 폴더와 포트 3933으로 띄움. 처음에는 "모델 목록을 아직 읽지 않았다, 잠시 뒤 다시"이고, 6.8초 뒤(시험 묶음이 함께 도는 상태) 위의 셋만 이유와 함께 후보에서 빠지고 나머지 13개는 그대로 후보. 앞서 부하가 더 클 때는 12초 안에 답이 없었다 |
| F69 실제 기록 | 같은 daemon의 API가 23차 Run의 태스크 T02와 T05에서 worker가 남긴 문제를 답함(전에는 원장에만 있었다) |
| F70 | 엔진 시험: 리뷰어가 앞 태스크의 결함이라고 표시한 지적은 막지 않고 `OUTSIDE`로 남고, 최종 패키지에 "어느 파일 몇 줄, 만든 태스크, 심각도, 내용"으로 나온다. 자기 태스크의 파일에 붙인 표시는 무시하고 전처럼 막는다. 실제 리뷰어가 이 표시를 쓰는지는 보지 않았다 |
| F71 실제 Codex | AO가 보내는 것과 같은 설정으로 진짜 app-server의 thread를 엶(turn 없음). 끄지 않으면 화면 조작(`cua_repl`)과 `node_repl`이 실제로 답하고, 끄면 둘 다 "unknown MCP server". `codex exec`(리뷰어·계획 에이전트)에서는 플러그인이 꺼진다. Claude CLI는 거절 목록을 경고 없이 받는다 |
| 새 시험 | 엔진: `TestE2EOpenIssuesAndOutsideFindingsReachTheOwner`, `TestE2EWorkerIsToldToKeepOffTheDesktop`, `fact`·`review`·`finalpkg`·`desktop`·`clireview`의 단위 시험. AO: 모델 확인의 보관·다시 묻기·실패·새 버전(`TestChatModels`), 후보 목록(`TestAModelNoWorkerCanHaveIsNotACandidateToChoose`), 등록부, Codex·Claude 세션 설정, 기록 읽기. 화면 하나 |
| 엔진 전체 | 기본 방식과 daemon의 방식(검증·리뷰를 뒤에서 돌림) 모두 27개 패키지 통과, 캐시 없이 함께 6분 53초. `go vet`은 windows·linux·darwin 통과 |
| AO | 관리 실행 서비스와 세션 어댑터, 저장소, Claude 채팅 driver, `httpd`, `apispec` 통과. `daemon` 1개와 `httpd/controllers` 4개는 고치기 전부터 이 PC에서 실패하던 것뿐. 고친 Codex driver의 시험은 이 PC에서 `/tmp/ws` 같은 경로 때문에 대부분 실패하므로, 시험의 경로만 Windows 것으로 바꿔 돌리니 b95와 지금 모두 전부 통과. 에이전트 어댑터의 실패 33개와 다른 채팅 driver의 실패 3개는 b95에서도 같은 시험이 실패한다 |
| 화면 | 관리 실행 화면과 번역의 시험 99개 통과, 타입 검사 통과. 전체 9708개 가운데 실패 204개는 고치기 전과 같은 시험들이다(새 실패 0) |
| 변이 확인 | 일부러 망가뜨린 38가지(엔진 17, AO 13, 화면 8)를 시험이 모두 잡음 |
| 패키지 | AO 기준 커밋에 patch 84개를 처음부터 차례로 적용: tree가 작업 트리와 같음(`14503f7331…`), 빌드와 관련 시험 통과 |
| 화면 눈으로 보기 | 위 daemon의 답에 표시해 둔 표본(다른 태스크의 결함 둘, 긴 목록)을 더해 모의 서버로 돌려주고 개발 서버 화면에서 봄(밝은·어두운, 영어). 이때 안내문이 어느 태스크를 다시 열지 분명하지 않아 고침. 데스크톱 앱에서는 보지 않았다 |
| 시험 하네스에서 찾은 것 | `MANAGEDRUN_ASYNC_CHECKS`를 시험 시작 전에 읽어 Go의 시험 캐시가 이 값을 몰랐다: 두 방식을 이어 돌리면 앞 방식의 결과가 `(cached)`로 돌아온다. 하네스가 시험 안에서도 읽게 고쳤다. 남아 있는 앞선 묶음 스크립트는 모두 `-count=1`이라 영향이 없었다 |
| 하지 않은 것 | 실제 Claude worker와 실제 리뷰로 보는 것(구독). `codex_apps`(사용자가 Codex에 이어 둔 앱)는 그대로 쓸 수 있다. Antigravity에는 이런 도구를 끄는 설정이 없어 지침과 기록뿐이다. 보통의 AO 채팅은 바꾸지 않았다: Claude에 없는 모델을 고르면 말없이 기본 모델로 도는 것도 그대로다(원본의 동작) |

진척: 값 그대로(결함 고침).

### 6.141 24차 실측: 23차 계산기의 정밀도 결함을 고치는 Run 하나, F68~F71의 실제 확인 (2026-12-25, 새 PC)

사용자 결정 "24차 실측 시작". 계획("승인하고 시작")과 적용("적용 승인")은 따로 허락받았다. 절차는 `b12_runbook.md` 35절이다. 코드는 바꾸지 않았다. 구독의 사용량 숫자는 적지 않는다.

**준비.** 새 데이터 폴더 `.ao-t24`(포트 3933), b96까지의 `ao.exe`. 시작 저장소는 23차가 적용한 계산기의 복제본이다. 후보 셋(Codex `gpt-6.3-astra`, Claude `claude-sonnet-5-6`, Antigravity `gemini-4-neon-high`), `quota_pace`, 동시 worker 3, 리뷰어 셋, 계획 에이전트 Claude `claude-opus-5-6`. 요청은 넷: 로그·지수·거듭제곱의 정밀도, 삼각함수의 정밀도, 다른 것은 그대로이고 모든 누름이 1초 안, 설명서. 정답 204개(Python `decimal`로 따로 구함)는 계획을 요청하기 전에 만들고 Run의 폴더 밖에 두었다. 이 확인으로 고치기 전은 175/204였다.

**계획.** 첫 시도에 2분 50초 만에 태스크 4개가 한 줄로 이어짐: T01 수가 끝없이 커지는 일 막기 → T02 로그·지수·거듭제곱 → T03 삼각함수 → T04 설명서. 오류 0, 경고 8(사람이 볼 기준 6, `test_first` 없음 2). T01은 요청에 없던 원인을 계획 에이전트가 찾은 것이다: 1.1에 제곱을 15번 누르면 마지막 누름이 약 5초 걸렸다.

**실행**

| 태스크 | worker | 작업 | 리뷰(기다림 포함) |
|---|---|---|---|
| T01 크기 상한 | Claude Sonnet 5.6, high | 1,419초 | 382초, 승인(minor 1, nit 1, 다른 태스크의 결함 1) |
| T02 로그·지수·거듭제곱 | Codex, high | 567초 | 447초, 승인 |
| T03 삼각함수 | Codex, high | 547초 | 365초, 승인 |
| T04 설명서 | Claude Sonnet 5.6, medium | 319초 | 237초, 승인 |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 12:39:06 → 최종 패키지 13:51:52(1시간 12분 46초) → 적용 13:55. 보류·질문·보수 0, 넷 모두 첫 시도에 통합 |
| 리뷰의 독립 | 네 번 모두 Antigravity(worker와 다른 회사). Claude와 Codex 리뷰어는 뽑히지 않음 |
| 결과물 | commit 4개, 파일 5개, +780/−69. 소유자의 파일은 그대로. 저장소 시험 291 → 649개 |
| 미리 만든 정답 | 실제 브라우저에서 **204/204**(전 175/204). 적용된 폴더에서도 같음 |
| 23차의 기존 기능 확인 | 183/183. 적용된 폴더에서도 같음 |
| 무작위 입력과 독립된 답의 대조 | 최종 결과에서 12,000개, T03까지의 결과에서 700개 모두 맞음(고치기 전에는 700개 중 109개가 틀림) |
| 일반·프로그래머 모드 | 고치기 전후를 무작위로 48만 번 눌러 견주기를 두 번, 다른 결과 0 |
| 시간 | 계산 시간 확인 12/12. 1.1의 제곱 15번째: 약 5초 → 0.07초 |
| 정리 | 작업 트리 4, 브랜치 4, 검증용 작업 트리를 모두 지움. daemon 종료, 남은 프로세스 0 |

**모자란 것** (결과물의 결함. 적용을 묻기 전에 앞의 둘을 사용자에게 알림)

- **전보다 나빠진 계산 셋.** 라디안에서 `π×π÷π`의 sin, `π`의 제곱의 제곱근의 sin, 일반 모드로 옮겨 π에 2를 곱한 뒤의 sin이 0이 아니라 0에 아주 가까운 긴 수가 된다. 공학 모드에서 바로 누른 `π × 2 =`의 sin은 0이다. T04의 worker가 남긴 문제에 적혀 있어서 알았다.
- **1초를 조금 넘는 누름 하나.** 9의 제곱 21번(약 200만 자리)에 1을 더하면 화면에 그리기까지 약 1.02초다(전 2.8초). 계산만은 1초 안이다.
- **느린 PC에서 흔들리는 시험.** T01·T03이 더한 시험 일부가 "한 번에 1초 안"을 실제 시계로 잰다. 적용된 폴더에서 저장소 시험만 돌리면 세 번 모두 649개가 통과했지만, 브라우저 확인 둘과 함께 돌린 두 번은 2개와 1개가 실패했다. 뒤의 하나는 큰 수의 곱셈이 1,125 ms 걸린 것이고, 앞의 둘은 이름을 남겨 두지 않아 같은 까닭으로 추정만 한다. T01의 worker가 같은 위험을 남긴 문제에 적었다. 관리 실행에서는 검증이 도는 동안 host가 바쁘면 맞는 결과가 실패로 나올 수 있다는 뜻이다. 이번 Run의 검증은 모두 통과했다.

**F68~F71의 실제 확인**

| 항목 | 본 것 |
|---|---|
| F68 | 23차에서 시작하지 못한 Claude Sonnet 5.6이 T01과 T04를 끝까지 함. 세션 기록의 모델 이름도 같음. 그 앞에 Claude Code가 2.1.346에서 2.1.358로 스스로 올라가며 채팅 세션에 5.6을 주기 시작했고, AO는 파일이 바뀐 것을 보고 다시 물어 후보로 되돌렸다. 16개 모델의 판정이 ACP 다리의 답과 모두 같음. 이제 빠지는 것은 `claude-sonnet-4-6` 하나 |
| F69 | worker가 남긴 문제 11건(T01 5, T03 2, T04 4)이 태스크와 최종 패키지에 나옴. 위의 모자란 것 셋이 모두 이 목록에 있거나 이 목록에서 시작해 확인한 것이다 |
| F70 | T01의 리뷰어가 `src/scientific.js:62`의 결함(major)에 `"outside": true`를 붙임. T01은 막히지 않았고, 최종 패키지에 파일·줄·만든 태스크와 "인용한 글이 더는 없다"가 나옴. 그 자리는 T02에서 고쳐졌다 |
| F71 | Claude worker가 데스크톱·Chrome 연결과 브라우저 스킬을 뺀 채로 시작됨(명령줄에서 봄). 네 worker 모두 사용자의 브라우저나 데스크톱을 다루는 도구를 부르지 않음. T04는 규칙이 허락하는 대로 임시 프로필의 창 없는 Edge로 화면을 확인하고 닫음 |
| 화면 | 이 Run의 실제 답을 모의 서버로 돌려주고 개발 서버 화면에서 봄: 태스크의 "The worker left open", 위험 요약의 "Defects in another task's files"와 "Left open by the workers". 데스크톱 앱에서는 보지 않음 |

**찾은 것** (고치지 않았다)

- **F72**: 앞 태스크의 worker가 남긴 문제와 리뷰가 찾은 다른 태스크의 결함이 뒤 태스크의 worker에게 전달되지 않는다. T01이 남긴 `src/scientific.js:62`의 멈춤은 그 파일을 고칠 T02의 지시에 없었다. 이번에는 계획이 이미 다루고 있어 해가 없었다.
- **F73**: 최종 패키지와 화면의 "worker가 남긴 문제"에 뒤 태스크가 이미 고친 것도 그대로 남는다(T01의 거듭제곱 멈춤, T01과 T03의 설명서 불일치). 다른 태스크의 결함 목록은 글이 없어졌다고 알려 주지만 이 목록에는 그런 표시가 없어 소유자가 하나씩 가려야 한다.

**알아 둘 것.** Claude 로그인이 만료되면 AO는 Claude의 모델 목록을 읽지 못하고, 경고만 남긴 채 Claude를 후보에서 뺀다. 이번에는 계획을 요청하기 전에 알아서 사용자가 로그인을 새로 했다.

**보지 못한 것.** Codex와 Claude의 실제 리뷰(이번에는 뽑히지 않음), 앞 worker가 이미 끝난 뒤에 리뷰의 다른 태스크 결함이 나와 소유자가 다시 여는 길, 한도에 걸려 넘어가는 것, F57의 `integration_pending`.

진척: 값 그대로(F68~F71은 확인됐지만 B12에 남은 것 - 한도·회전 실측, 앱 자신의 알림 실측, 서명 - 은 그대로다).

### 6.142 F72·F73 고침: 앞 태스크가 남긴 문제를 뒤 worker에게 전하고, 그 뒤에 바뀐 파일을 표시함 (2026-12-25, 새 PC, CL-190·CL-191, b97)

사용자 결정 "F72·F73 고침". 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았고 Run도 만들지 않았다.

**24차 실제 기록으로 본 것.** 원장을 읽기만 해서 꺼내고, worker가 시작하던 순간까지의 사실만으로 새 코드가 무엇을 전했을지 계산했다.

| 태스크 | 전달되었을 것 |
|---|---|
| T01 | 없음(먼저 시작) |
| T02 | 2건: T01의 리뷰가 찾은 `src/scientific.js:62`의 결함(major), 같은 곳에 대한 T01 작업자의 말. 24차에서는 T02의 지시에 없던 것이다 |
| T03 | 1건: T01 작업자의 말, "그 뒤에 바뀜: `src/scientific.js` ← T02" 표시. 리뷰의 결함은 T02가 고쳐 인용한 글이 없어졌으므로 빠짐 |
| T04 | 2건: T01과 T03이 적은 `README.md`의 설명 불일치 |

남긴 문제 11건 가운데 뒤에 파일이 바뀐 3건에만 표시가 붙는다(T01의 거듭제곱 멈춤 ← T02·T03, T01과 T03의 README 설명 ← T04). 남은 8건은 표시가 없다. 22차와 23차의 기록에서는 전할 것이 없어 지시가 전과 같다: 22차의 T03이 적은 `tests/test_legacy.py`는 아무 태스크도 바꿀 수 없는 파일이다.

| 항목 | 결과 |
|---|---|
| 새 시험 | 엔진: `TestE2EWhatATaskLeavesReachesTheTaskOfTheFile`(전달, 이미 고친 것 빠짐, 표시, 리뷰어에게도 전달, 최종 패키지, 다시 연 앞 태스크), `TestE2ESideBySideTasksAreMarkedForTheOwner`(나란히 도는 태스크), `TestE2EPassedOnIsBounded`(20건까지), `TestE2EPassedOnOutlivesACrashAndAHandoff`(시작 기록을 잃은 재시작, 인계). `fact`·`router`·`review`의 단위 시험. 화면 시험 하나를 넓힘 |
| 엔진 전체 | 기본 방식과 daemon의 방식을 캐시 없이 함께 7분 13초에 돌림. 두 방식 모두 실패는 하나, 이번에 새로 쓴 시험의 가정이 틀린 것이었다(먼저 끝난 태스크의 말을 뒤에 시작한 태스크가 받는 것이 맞다). 고쳐서 두 방식 모두 통과. 그 뒤에 바뀐 것은 시험과, 결과가 달라지지 않는 조건 하나를 지운 것뿐이라 관련 시험만 다시 돌렸다. `go vet`은 windows·linux·darwin 통과 |
| AO | 관리 실행 서비스와 세션 어댑터, 저장소, `httpd`, `apispec` 통과. `daemon` 1개와 `httpd/controllers` 4개는 고치기 전부터 이 PC에서 실패하던 것. `daemon/supervisor`의 `TestFiresOnceAfterGrace`가 부하 때 한 번 실패했다: 바꾸지 않은 패키지이고 혼자 40번은 모두 통과 |
| 화면 | 관리 실행 화면과 번역의 시험 99개 통과, 타입 검사 통과. 전체 9708개 가운데 실패 205개: 204개는 고치기 전과 같은 시험이고, 하나(`ChatComposer.test.tsx`의 첨부 시험)는 부하 때 1초를 넘긴 것으로 혼자 세 번은 모두 통과 |
| 변이 확인 | 엔진을 일부러 망가뜨린 35가지 가운데 34가지를 시험이 잡음. 처음에는 넷이 살아남아(심각한 순서, 같은 결함 한 번만, 긴 지시에서 먼저 빼기, 문장 안의 `./`) 시험을 더했다. 남은 하나는 자기 태스크를 빼는 조건으로, 시작할 때 자기 목록은 늘 비어 있어 결과가 달라지지 않는다. 화면은 망가뜨려 보지 않았다 |
| 실제 daemon | 24차 기록의 사본을 따로 만든 데이터 폴더와 포트 3935로 띄움(사본의 시작 기록에 위의 계산 결과를 넣음). API가 표시 3건과 전달 2·1·2건을 답함. 원래 폴더는 읽기만 함 |
| 화면 눈으로 보기 | 그 daemon의 답을 모의 서버로 돌려주고 개발 서버 화면에서 봄(밝은·어두운, 영어). 최종 패키지는 24차의 옛 엔진이 만든 것이라 표시를 표본으로 더했고, "3건 더"도 표본이다 |
| 패키지 | AO 기준 커밋에 patch 85개를 처음부터 차례로 적용: tree가 작업 트리와 같음(`15505426e8…`), 빌드와 관련 시험 통과 |
| 하지 않은 것 | 실제 worker가 전달받은 문제를 실제로 다루는지, 실제 리뷰어가 그 목록을 제대로 쓰는지(구독). 데스크톱 앱에서는 보지 않았다 |

**한계.** 파일 이름이 없는 문장은 누구의 일인지 알 수 없어 전하지 않는다(소유자에게만 보인다). 뒤 태스크가 이미 시작한 뒤에 나온 말도 전하지 않는다. "그 뒤에 바뀜"은 파일이 바뀌었다는 뜻이지 고쳐졌다는 뜻이 아니다.

진척: 값 그대로(결함 고침).

### 6.143 25차 실측: 24차가 계산기에 남긴 셋을 고치는 Run 하나, F72·F73의 실제 확인 (2026-12-25~26, 새 PC)

사용자 결정 "25차 실측 시작". 계획("승인하고 시작"), 쓰기 범위 확장("범위 넓혀 줘"), 보수 예산 1 추가("한 번 더 줘"), 적용("적용 승인")은 그때마다 따로 허락받았다. 절차는 `b12_runbook.md` 36절이다. 엔진과 AO의 코드는 바꾸지 않았다(드라이버에 명령 하나만 더함). 구독의 사용량 숫자는 적지 않는다.

**준비.** 새 데이터 폴더 `.ao-t25`(포트 3934), b97까지의 `ao.exe`. 시작 저장소는 24차가 적용한 계산기(`4373724`)의 복제본이다. 후보와 규칙, 리뷰어 셋은 24차와 같다. 요청은 넷: π로 이어 가는 계산의 정확한 각(REQ-01), 약 200만 자리 수를 1초 안에 그리고 폭 360에서 넘치지 않기(REQ-02), 바쁜 PC에서 흔들리지 않는 시간 시험(REQ-03), 다른 것은 그대로와 설명서(REQ-04). 정답과 확인 도구는 계획을 요청하기 전에 만들어 sha256을 적고 Run의 폴더 밖에 두었다.

**계획.** 첫 시도에 3분 4초 만에 태스크 4개가 한 줄로 이어짐: T01 시간 시험 → T02 정확한 π → T03 화면 → T04 설명서. 오류 0.

**실행**

| 태스크 | worker | 작업 | 리뷰(기다림 포함) |
|---|---|---|---|
| T01 시간 시험 | Antigravity | 421초 | Claude 58초, 승인(minor 3, nit 1) |
| T02 정확한 π | Codex, high | 568초 | Antigravity 373초, 승인(minor 2) |
| T03 화면 | Claude Sonnet 5.6, high | 1,127초 | Antigravity 265초, 승인(nit 1) |
| T04 설명서 | Claude Sonnet 5.6, medium | 645 + 131 + 273 + 96 + 61초 | Codex 158초, 수정 요구(major 3, 다른 태스크의 결함 1) → Codex 42초, 이의 재심 승인 → Antigravity 192초, 승인 |

T04가 오래 걸린 순서:
1. 15:56 검증 실패. T01이 어림으로 적은 기준값(750 ms) 때문에 큰 수의 시험이 병렬 실행에서 한도를 조금 넘었다. 보수 1.
2. 15:58 worker가 `tests/timing.js`를 바꾸게 해 달라고 멈춤. 소유자가 16:28에 허락. 그 사이 25분쯤은 지켜보던 스크립트가 이 결정을 알아채지 못한 것이다(고침: 36절).
3. 16:36 Codex의 리뷰가 major 셋을 냄: 설명서의 틀린 문장 둘(맞는 지적)과 "시험을 고치지 말라는 태스크가 시험의 기준을 바꿨다"(소유자가 허락한 것을 듣지 못함, F75). 보수 2.
4. 16:37 worker가 둘을 고치고 하나에 이의를 냄. 재심은 이의를 받아들였지만, 이미 고친 둘이 막는 지적으로 남아 "보수 예산이 다함"으로 멈춤(F76). 소유자가 20:28에 1을 더함.
5. 20:33 다시 제출한 같은 내용이 검증과 리뷰를 통과.

| 항목 | 결과 |
|---|---|
| 시간 | 승인 14:57:45 → 최종 패키지 20:33:31(5시간 36분). 소유자의 결정을 기다린 4시간 20분을 빼면 1시간 16분 → 적용 12-26 13:35 |
| 리뷰의 독립 | 여섯 번 모두 worker와 다른 회사(Antigravity 3, Codex 2, Claude 1). Codex와 Claude의 실제 리뷰를 24차에서는 보지 못했다 |
| 결과물 | commit 4개, 파일 11개, +974/−62. 저장소 시험 649 → 796개. 처음의 649개는 이름이 모두 남아 있고, 없어진 줄은 시간을 재는 부분뿐 |
| 정리 | 작업 트리 4, 브랜치 4, 검증용 작업 트리를 모두 지움. daemon 종료, 남은 프로세스 0 |

**확인** (최종 commit을 따로 풀어서, 그리고 적용된 폴더에서 같은 것을 다시)

| 확인 | 시작 | 최종·적용된 폴더 |
|---|---|---|
| π로 이어 가는 계산(미리 만든 답, 실제 브라우저) | 67/83 | 83/83 |
| 무작위 π 계산과 독립된 답 | 3,000개 중 117개 틀림 | 9,000개 모두 맞음 |
| 큰 수를 그리기까지 1초, 폭 360 | 6/12(1,088~1,891 ms, 폭 최대 약 356만) | 12/12(가장 느린 것 756 ms, 폭 345) |
| 최근 계산에 긴 수 열 개(모든 자릿수, 눌러서 되돌리기) | 4/4 | 4/4 |
| 23차와 24차의 답 | 183/183, 204/204 | 183/183, 204/204 |
| 계산 시간 | 12/12 | 12/12 |
| 저장소 시험, 조용할 때 | 3번 모두 통과 | 7번 모두 통과(T03까지는 4번 중 3번 실패) |
| 저장소 시험, CPU가 모두 바쁠 때 | 2번 모두 31개 실패 | 2번 모두 통과 |
| 일부러 느리게 한 코드 | 56개가 실패(잡음) | 56개가 실패(잡음) |
| 일반·프로그래머 모드 | — | 시작 때와 견주어 48만 번씩 두 번, 다른 표시 0. π에서 온 값을 섞은 28만 8천 번씩 세 번도 0 |
| 설명서의 각에 대한 문장 | — | 정확하다고 한 것 7, 아니라고 한 것 12를 버튼으로 눌러 모두 글과 같음 |
| 긴 수의 화면 | — | 창 없는 Chrome에서 화살표·Page·Home·End로 움직임, 모두 골라 복사하면 2,001,192자가 그대로 |

**모자란 것** (적용을 묻기 전에 사용자에게 알림)

- π가 든 합의 드문 계산은 여전히 정확한 각을 잃는다: 라디안에서 `(π + 1)`의 4제곱에 제곱근을 두 번 구하고 1을 뺀 값의 sin 등. 시작 때와 같고 설명서에 한계로 적혔다. 리뷰어(Codex)가 T02의 결함으로 찾은 것이다.
- 근삿값에 아주 큰 수를 곱한 뒤의 sin은 첫 자리부터 다를 수 있다(`√2 × 10^30`: −0.5465, 참값 약 −0.9181). 시작 때와 같고 설명서에 적혔다.
- 시간 시험의 기준값 600 ms는 이 PC에서 잰 값이다. 재는 도중에 부하가 달라지면 큰 수의 시험은 여전히 실패할 수 있다.
- 최근 계산에서 60자를 넘는 수는 줄여 보인다(`π × 2`도 "줄임, 모두 106자").
- 다른 브라우저, 화면 읽기 프로그램, 창을 띄운 브라우저는 보지 않았다.

**F72·F73의 실제 확인**

| 항목 | 본 것 |
|---|---|
| F72 | T03의 worker가 T02의 worker가 남긴 둘(`src/scientific.js`의 한도와 근호의 합)을 지시로 받았고, 자기 보고에 "그대로 남아 있다"고 적음. T04는 T03이 적은 설명서 한 건만 받고 그대로 고침. T01과 T02는 받을 것이 없었음. T03의 리뷰어(Antigravity)도 같은 둘을 받았고, 그 태스크의 목표와 기준을 깨뜨리지 않는다고 판단해 막지 않음(리뷰어의 답 글에서 확인) |
| F73 | T03의 "`README.md`가 줄임과 스크롤을 설명하지 않는다"에 "changed since: README.md by T04"가 붙음. 태스크와 최종 패키지에서 같음 |
| 보지 못한 것 | 전달된 결함이 그 태스크의 기준을 실제로 깨뜨려 리뷰가 막는 경우. 관리 실행의 화면은 이번에 열지 않음(API와 최종 패키지로 봄) |

**찾은 것** (고치지 않았다)

- **F74**: 계획 에이전트가 보는 후보 목록에 Antigravity worker가 명령을 돌릴 수 없다는 말이 없다(`no sandbox`라고만 나옴). 그래서 시험을 돌려야 하는 기준이 넷인 T01의 후보에 넣었고 규칙이 뽑았다. T01은 기준 넷을 직접 확인하지 못했다고 스스로 적었고, 재지 않고 적은 기준값이 T04의 검증을 실패시켰다.
- **F75**: 소유자가 쓰기 범위를 넓혀 준 것이 리뷰어에게 전달되지 않는다. 리뷰어는 넓어진 범위만 보고 허락은 듣지 못해, 태스크의 목표와 어긋난다는 major 지적을 냈다. 보수 1과 재심 1을 썼다.
- **F76**: 이의와 고침을 함께 낸 보고에서, 재심은 이의만 판정하고 앞의 후보에 남은 지적을 그대로 막는 것으로 둔다. 재심이 승인이어도 보수가 하나 더 필요하고, 예산이 없으면 고친 것이 폴더에 있는데도 멈춘다.
- **F77**: 승인한 리뷰가 남긴 사소한 지적은 뒤 태스크에도 최종 패키지에도 가지 않는다(그 태스크의 리뷰 화면에만 있다). T01의 리뷰가 이미 "기준값 750은 PC 한 대에만 맞는 어림값"이라고 적었지만(minor), T04는 듣지 못하고 다시 찾았다. T02의 지적 둘도 같은 파일을 바꾸는 T03에 가지 않았다.
- **F78**: 여러 번 보고한 태스크는 같은 문제를 다른 문장으로 되풀이해 남긴다. T04의 남긴 문제 12건 가운데 7건이 앞 보고의 되풀이다("said in an earlier report"). 소유자가 읽을 목록이 길어진다.

진척: 값 그대로(B12에 남은 것 - 한도·회전 실측, 앱 자신의 알림 실측, 서명 - 은 그대로다).

### 6.144 F74~F78 고침: 25차가 찾은 다섯 (2026-12-26, 새 PC, CL-192~CL-196, b98)

사용자 결정 "F74~F78 고침". 구독은 쓰지 않았다: 모델을 한 번도 부르지 않았고 Run도 만들지 않았다.

| 결함 | 이제 |
|---|---|
| F74 | 계획 에이전트의 후보 목록에 Antigravity worker가 "cannot run commands"로 나오고, 시험이나 측정을 돌려야 하는 태스크에는 고르지 말라는 설명이 붙는다 |
| F75 | 리뷰어가 소유자가 더 열어 준 경로와 그때 worker가 한 말을 받는다. 목표의 "바꾸지 말 것"이 그 경로에는 맞지 않는다고 알린다 |
| F76 | 이의를 낸 worker가 다른 지적을 고쳤으면 그 작업을 새 후보로 고정해 검증하고, 다음 리뷰 하나가 이의와 고친 것을 함께 판정한다. 보수 횟수를 더 쓰지 않는다 |
| F77 | 승인한 리뷰의 minor 지적이 그 파일을 바꿀 수 있는 뒤 worker와 그 리뷰어에게 간다. 소유자가 범위를 넓혔을 때도 간다. minor와 nit 모두 최종 패키지와 화면에 보인다 |
| F78 | 보수 지시에 지금까지 남긴 문제를 보이고, 다음 보고의 목록이 그것을 통째로 대신한다고 알린다 |

**25차 실제 기록으로 본 것.** 원장을 읽기만 해서 꺼내고, 그 순간까지의 사실만으로 새 코드가 무엇을 했을지 계산했다.

| 결함 | 25차 | 새 코드로 계산 |
|---|---|---|
| F75 | T04의 리뷰 세 번 모두 허락을 듣지 못함 | 세 번 모두 `tests/timing.js`와 worker의 말을 받음 |
| F76 | 이의 하나와 고친 둘 → 재심 뒤 "보수 예산이 다함"으로 멈춤 | 이의(F1)만 판정할 것으로 표시되고 새 후보를 고정할 차례가 됨. 남은 보수 0인 채로 이어 감 |
| F77 | T03이 받은 것 2건 | 4건: T02의 리뷰가 `src/scientific.js`에 남긴 minor 둘이 더해짐 |
| F77 | T04는 범위를 넓힌 뒤에도 들은 것이 없음 | T01의 리뷰가 `tests/timing.js`에 남긴 minor 셋을 받음("기준값은 PC 한 대에만 맞는다"가 그 하나다) |
| F77 | 최종 패키지에 없음 | 7건(minor 5, nit 2) |
| F78 | T04가 남긴 문제 12건 | 5건 |

F76의 리뷰가 실제로 무엇이라 판정했을지는 계산할 수 없다. 그 후보를 승인하는 리뷰였다고 놓고 이의가 풀리는 것까지만 봤다. F78의 5건은 worker가 새 지시를 따랐다고 놓은 수다.

| 항목 | 결과 |
|---|---|
| 새 시험 | 엔진 끝에서 끝까지 9개: 이의와 고침을 함께 낸 보고(blocked·done, 받아들임·유지), 새 지적을 가리지 않음, 검증 실패와 재시작을 넘김, 이의만 있을 때, 바뀐 git 설정, 목록 없는 보고, 승인한 리뷰의 지적, 넓힌 범위. `review`·`router`·`fact`·`planner`·`finalpkg`의 단위 시험. 화면 시험 하나를 넓힘 |
| 엔진 전체 | 시험 554 → 574개. 기본 방식과 daemon의 방식을 캐시 없이 함께 8분 41초에 돌려 두 방식 모두 통과. 그 뒤에 바뀐 것은 시험뿐이라(변이 확인에서 놓친 조건을 더함) 관련 시험만 두 방식으로 다시 돌렸다. `go vet`은 windows·linux·darwin 통과 |
| AO | 관리 실행 서비스와 세션 어댑터, 저장소, `httpd` 통과. `daemon` 1개와 `httpd/controllers` 4개는 고치기 전부터 이 PC에서 실패하던 것 |
| 화면 | 관리 실행 화면과 번역의 시험 150개 통과, 타입 검사 통과. 전체 9,708개 가운데 실패 204개는 고치기 전과 같은 시험이다 |
| 변이 확인 | 엔진을 일부러 망가뜨린 55가지를 모두 시험이 잡음. 처음에는 여덟이 살아남았다: 다른 태스크의 범위 확장이 섞임, 채택되지 않은 후보의 리뷰를 읽음, 넓힌 범위에서 들은 것을 다시 말함·지시마다 되풀이함·처음 파일의 말까지 더함, 알리지 않은 지시 뒤에도 목록을 바꿈(둘), 원본 목록을 바꿈. 시험을 더해 잡았다. 화면은 망가뜨려 보지 않았다 |
| 실제 daemon | 25차 기록의 사본을 따로 만든 데이터 폴더와 포트 3935로 띄움(사본의 시작 기록과 최종 패키지에 위의 계산 결과를 넣음). 옛 원장이 그대로 읽히고, API가 T03에 전달 4건, 최종 패키지에 리뷰의 가벼운 지적 7건을 답함. 원래 폴더는 읽기만 함 |
| 화면 눈으로 보기 | 그 daemon의 답을 모의 서버로 돌려주고 개발 서버 화면에서 봄(밝은·어두운, 폭 1024와 760, 영어): 위험 요약에 "Minor points of approving reviews"와 7건, 옆으로 넘치지 않음 |
| 패키지 | AO 기준 커밋에 patch 86개를 처음부터 차례로 적용: tree가 작업 트리와 같음(`c7ec1131f4…`), 빌드와 관련 시험 통과 |
| 하지 않은 것 | 실제 계획 에이전트가 이 설명대로 고르는지, 실제 리뷰어가 이의와 새 후보를 한 번에 제대로 판정하는지, 실제 worker가 목록을 정리하는지(구독). 데스크톱 앱에서는 보지 않았다 |

**한계.** 승인한 리뷰의 nit은 뒤 worker에게 가지 않는다(소유자에게만). 지시가 너무 길어 줄일 때는 남의 말과 자기가 남긴 목록이 먼저 빠지고, 그때는 앞의 방식(되풀이될 수 있음)으로 남는다. F74는 계획 에이전트에게 알리는 것이고 막는 규칙은 아니다: 소유자가 배정을 바꿀 수 있다.

진척: 값 그대로(결함 고침).

### 6.145 26차 실측: 계산기에 식 줄·오류의 이유·이어 쓰기·단축키를 더하는 Run 하나, F74의 실제 확인 (2026-12-28, 새 PC)

사용자 결정 "커밋 푸시하고 다음 단계 진행해줘"로 준비했다. 계획 요청("실행했어, 보내"), 계획("승인하고 시작"), 적용("적용 승인")은 그때마다 따로 허락받았다. 절차는 `b12_runbook.md` 37절이다. 코드는 바꾸지 않았다. 구독의 사용량 숫자는 적지 않는다.

**준비.** 새 데이터 폴더 `.ao-t26`(포트 3935), b98까지의 `ao.exe`. 시작 저장소는 25차가 적용한 계산기(`6c91be1`)의 복제본에 소유자의 commit 하나(`06e021e`)를 더한 것이다: `docs/screen.md`에 새 화면 규칙을 적었다. 후보와 규칙, 리뷰어 셋은 25차와 같다. 요청은 다섯: 식 줄(REQ-01), 오류의 이유(REQ-02), 새로고침해도 이어 쓰기(REQ-03), 단축키 여덟(REQ-04), 다른 것은 그대로와 설명서(REQ-05). 정답 238개와 확인 도구는 계획을 요청하기 전에 만들어 sha256을 적고 Run의 폴더 밖에 두었다. 따로 만든 참고 구현이 모두 통과하는 것을 먼저 확인했다.

**계획.** 첫 시도에 3분 34초 만에 태스크 6개. 오류 0, 질문 0. T01 단축키와 T02 엔진(식·이유)이 나란히, T03 엔진(담고 되살리기)과 T04 화면이 나란히, 그다음 T05 이어 쓰기 → T06 설명서.

**실행**

| 태스크 | worker | 작업 | 리뷰(기다림 포함) |
|---|---|---|---|
| T01 단축키 | Claude Sonnet 5.6, medium | 47초 | Antigravity 116초, 승인(nit 1) |
| T02 식과 이유(엔진) | Codex, medium | 255초 | Claude 173초, **결과 없이 끝남**(F79) → Antigravity 291초, 승인(nit 1) |
| T03 담고 되살리기(엔진) | Codex, high | 547초 | Claude 156초, 승인 |
| T04 화면 | Claude Sonnet 5.6, medium | 140초 | Antigravity 213초, 승인 |
| T05 이어 쓰기 | Claude Sonnet 5.6, high | 876초 | Antigravity 233초, 승인 |
| T06 설명서 | Claude Sonnet 5.6, medium | 364초 | Antigravity 179초, 승인(nit 1) |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 22:06:39 → 최종 패키지 23:00:58(54분 19초). 멈춤 0, 보수 0, 소유자의 결정 0. T01·T02가 171초, T03·T04가 370초 겹쳐 돎 → 적용 23:08 |
| 리뷰의 독립 | 채택된 여섯 번 모두 worker와 다른 회사(Antigravity 5, Claude 1). Codex 리뷰는 없었음 |
| 결과물 | commit 6개, 파일 12개, +1,789/−111. 저장소 시험 796 → 1,083개. 기존 시험에서 확인이 바뀐 것은 요청이 바꾸라고 한 두 글자(공학의 `^`, 프로그래머의 `%`)뿐이고, 나머지는 가짜 화면을 넓힌 줄 |
| 정리 | 작업 트리 6(내용이 모두 굳힌 후보와 같음을 확인), 브랜치 6, 검증용 작업 트리를 모두 지움. daemon 종료, 남은 프로세스 0 |

**확인** (최종 commit을 따로 풀어서. 부하·무작위 비교를 뺀 나머지는 적용된 폴더에서 다시)

| 확인 | 시작 | 최종 |
|---|---|---|
| 새 기능(미리 만든 답, 실제 브라우저) | 19/238 | 238/238 |
| 23·24·25차의 답 | 183/183, 204/204, 83/83 | 183/183, 204/204, 83/83 |
| 큰 수를 그리기까지 1초, 폭 360 | — | 16/16(가장 느린 것 699 ms, 폭 345) |
| 저장소 시험, 조용할 때 / CPU가 모두 바쁠 때 | — | 1,083 모두 통과 / 모두 통과(35초 / 166초) |
| 시작 때와 견준 무작위 누름 | — | 일반·프로그래머 191만 번: 아래의 하나를 빼면 다른 표시 0. π에서 온 값을 섞은 28만 8천 번씩 두 번도 0 |

**모자란 것** (적용을 묻기 전에 사용자에게 알림)

- 프로그래머 모드에서 `오류`가 떠 있을 때 누른 `부호`가 전에는 무시됐는데 이제 설정을 바꾼다. "계산 결과와 표시는 바뀌지 않는다"(REQ-05)와 글자 그대로는 어긋난다. 진법과 낱말 크기 버튼은 전부터 오류 중에도 동작한다. 까닭: `docs/screen.md`는 "진법이나 낱말의 크기를 바꾸면"이라고만 했는데 계획이 T02의 목표에 부호를 더했다. T02의 worker는 "시작 때와 모두 일치"라고 보고했고(이 경우를 누르지 않음), T06의 worker가 찾아 소유자의 판단이 필요하다고 적었다. 사용자가 알고 적용을 승인했다.
- 약 200만 자리 최근 계산 열 개는 Chrome의 저장 한도에 다 들어가지 않아 다시 열면 여덟 개쯤 남는다(문서가 정한 차례대로 빠진다).
- 저장소가 가득 차 한 창이 담지 못한 최근 계산은 다른 창에서 지운 뒤에도 다시 담길 수 있다(worker의 보고, 따로 확인하지 않음).
- Firefox, Safari, 화면 읽기 프로그램은 보지 않았다.

**F74~F78의 실제 확인**

| 항목 | 본 것 |
|---|---|
| F74 | 계획 에이전트가 받은 후보 목록에 `agy … cannot run commands`와 설명이 있다. 계획은 Antigravity를 T01의 후보로만 넣고 "실행해 보지 않고도 쓸 수 있다"고 까닭을 적었다. 나머지 다섯은 "실행할 수 있어야 한다"는 까닭 등으로 넣지 않았다. T01도 규칙이 Claude를 골라 Antigravity worker는 돌지 않았다 |
| F77 | 승인한 리뷰의 nit 셋이 최종 패키지의 `review_notes`에 실렸다. minor가 없어 뒤 worker에게 가는 것은 보지 못함 |
| F75, F76, F78 | 범위 확장, 이의, 두 번째 보고가 한 번도 없어 보지 못함 |

**찾은 것** (고치지 않았다)

- **F79**: 헤드리스 Claude 리뷰가 결과 없이 끝날 수 있다. T02의 첫 리뷰에서 Claude Code(2.1.358)가 대화에 스스로 "사용자가 한동안 소식을 못 들었으니 무엇을 하는지 몇 마디로 말하고 이어 가라"는 알림을 넣었고, 모델은 "작은 지적 셋을 쓰는 중"이라는 말만 하고 차례를 끝냈다. 어댑터는 마지막 글에서 결과를 찾으므로 리뷰가 무효가 된다. 엔진이 같은 후보를 다른 리뷰어에게 다시 맡겨 Run은 이어졌지만, 173초와 지적 셋이 사라졌다. 그 리뷰가 마지막으로 찾던 줄이 `if (key === "signed") return`이라, 위의 부호 차이를 지적하려던 것으로 보인다(짐작). 계획 에이전트도 같은 방식으로 부르므로 같은 일이 생길 수 있다. 고칠 길: 결과가 없으면 같은 대화를 이어 결과만 한 번 더 받기, 지시문에 "결과를 쓰기 전에 차례를 끝내지 말라"고 적기.
- **F80**(작음): worker가 "소유자의 판단이 필요하다"고 적은 문제가 최종 패키지에서는 남긴 문제 15건 가운데 한 줄로만 보인다. T06의 계획은 "지키지 못하는 것이 있으면 멈추어 보고한다"였지만 worker는 멈추지 않고 `done`으로 보고했고, 리뷰도 승인했다. 소유자가 목록을 다 읽지 않으면 놓친다.

진척: 값 그대로(B12에 남은 것은 그대로다).

### 6.146 F79 고침: 결과 없이 끝난 헤드리스 대화를 한 번 이어 결과를 묻음. 엔진만 (2026-12-28, 새 PC, CL-197)

사용자 결정 "push하고 F79 고침". 고치고 시험하는 동안은 모델을 부르지 않았고, 커밋하기 전에 사용자 허락("실제 확인 먼저")으로 Claude 구독을 `claude -p` 세 번만큼 썼다. AO patch는 없다(b98 그대로).

**바꾼 것.** (1) 리뷰와 계획의 답에 결과가 없으면 Claude는 같은 대화를 한 번 이어 결과를 묻는다(`--session-id`로 시작하고 `--resume`으로 이음). 두 실행이 시간 한도 하나를 나눠 쓴다. (2) 모든 헤드리스 지시문 끝에, 도구를 부르지 않는 첫 메시지가 대화를 끝내므로 중간 말을 따로 쓰지 말라고 적는다. (3) 다시 물은 것과 그때 한 말이 기록에 남는다(`ReviewCompleted`의 `asked_again`, 오류의 글, 계획 시도의 답 파일).

| 항목 | 결과 |
|---|---|
| 새 시험 | `clireview`: 26차의 말을 하고 끝나는 가짜 CLI로 `TestReviewAskedAgain`(같은 대화를 잇고 지적을 받음, 같은 폴더·환경, 두 번째에도 없음·빈 답·실패, 첫 실행의 실패는 다시 묻지 않음, 결과가 바로 있으면 한 번만), `TestAskedAgainWithinTheSameTime`(한도를 나눠 씀, 두 번째 실행 중의 중지), `TestPlannerAskedAgain`. `engine`: `TestE2EReviewAskedAgainIsRecorded`. 기본 명령의 시험에 옵션을 더함 |
| 엔진 전체 | 시험 네 개를 더해 Windows에서 도는 것이 모두 575개. 처음에 두 방식을 함께 돌렸을 때 `engine` 패키지가 Go의 기본 한도(패키지당 10분)에 걸려 두 방식 모두 끊겼다: 그때까지 실패한 시험은 없고, 나머지 26개 패키지는 통과. `engine`의 시험 243개를 넷으로 나눠 두 방식을 함께 다시 돌려 두 방식 모두 통과했다(309초). `go vet`은 windows·linux·darwin 통과 |
| AO | 엔진을 옮긴 AO 작업본에서 관리 실행 서비스, 세션 어댑터, 저장소의 시험 통과. `b12/bin/ao.exe`를 이 엔진으로 다시 빌드함(띄워 보지는 않음). AO의 파일은 바꾸지 않아 patch 확인은 다시 하지 않았다 |
| 변이 확인 | 일부러 망가뜨린 23가지를 모두 시험이 잡음 |
| CLI의 옵션 | 설치된 2.1.358의 도움말에 `--session-id`와 `--resume`이 있다. 공식 문서는 `claude -p --resume <ID>`로 이어 묻는 것과, 이을 때 도구 제한과 권한 방식을 다시 주어야 한다는 것을 적고 있다. `--session-id`를 `-p`와 함께 쓰는 것은 문서에 예가 없어 아래에서 실제로 봤다 |
| 실제 리뷰, 그대로 | 6.133의 시험 저장소(결함 둘을 심은 작은 변경)를 고친 엔진의 `Reviewer`로 Claude Sonnet 5.6(high)에게 시킴. 19.1초, 한 번에 결과. 심은 결함 둘을 모두 찾음(blocker, major), 지적 넷 모두 인용이 맞음 |
| 실제 리뷰, 이어 묻기 | 같은 변경. 첫 실행의 지시문 끝에 "이번 시험에서만 첫 차례를 한 문장으로 끝내라"를 더해 일부러 일찍 끝냄(10.9초, 한 문장) → 같은 ID로 이어 물음(10.6초) → 결과. 심은 결함 둘을 모두 찾음. 대화 기록은 파일 하나이고, 이어진 실행은 아무것도 다시 읽지 않고 답했다. 다시 물었다는 것과 그 한 문장이 결과에 남음. 두 리뷰 모두 작업 트리와 git 설정 그대로, 남은 프로세스 없음 |
| 하지 않은 것 | 실제 계획 에이전트로 이어 묻기(같은 코드이고 가짜 CLI로만 봄). Claude Code의 알림 때문에 저절로 일찍 끝난 리뷰: 이번 것은 시켜서 끝낸 것이다. 새 문단이 중간 말을 줄이는지. 실제 Run |

**한계.** 이 끝은 가끔만 생기므로 실제 Run 하나로는 다시 묻는 길을 보지 못할 수 있다. Codex와 Antigravity는 결과 없이 끝나면 전과 같이 쓸 수 없는 리뷰가 되고, 엔진이 같은 후보를 한 번 더 리뷰한다.

진척: 값 그대로(결함 고침).

### 6.147 F80 고침: 소유자가 정할 것을 남긴 문제와 따로 받고 먼저 보임 (2026-12-29, 새 PC, b99·CL-198)

사용자 결정 "F80 고침". 고치고 시험하는 동안은 모델을 부르지 않았고, 커밋하기 전에 사용자 허락("실제 확인 먼저")으로 실제 Claude worker를 한 번 돌렸다.

**바꾼 것.** (1) worker의 완료 보고에 `owner_decisions`를 더함: 글자 그대로 지키지 못한 요구나 완료 조건, 서로 어긋나는 지시 가운데 고른 쪽, 요구에 없는데 전과 달라진 동작. 확인하지 못한 것과 참고할 말은 전과 같이 `open_issues`다. host는 글에서 짐작하지 않는다. (2) 최종 패키지의 위험 요약에서 맨 앞의 따로 된 목록이 된다. 화면은 태스크 아래와 위험 요약에서 먼저, 색을 달리해 보이고, 소유자가 적용을 승인하는 창에도 그 목록을 그대로 보인다. (3) 다시 지시할 때 지금까지 적은 것을 목록별로 보이고, 새 보고의 각 목록이 자기 목록만 대신한다. (4) 뒤 태스크의 worker와 리뷰어에게는 "소유자가 정할 것"이라고 표시해 전하고, 목표가 정해 주지 않았으면 스스로 정하지 말라고 한다.

| 항목 | 결과 |
|---|---|
| 새 시험 | `fact`: `TestReportedIssues`에 다섯 경우(먼저 옴, 두 목록에 같은 글, 글 하나, 빈 목록, `null`), 20개 한도에서 정할 것은 빠지지 않음, `TestNotReplaced`(목록마다 자기 것만 대신함), 합칠 때 표시가 남음. `router`: 다시 지시하는 글의 두 목록, 길 때 줄이고 빼기, 뒤 worker에게 가는 표시, `TestReportFormatAsksForDecisions`. `finalpkg`: 맨 앞에 나옴, 빼면 검증 실패, 없는 패키지의 digest 그대로. `engine`: `TestE2EOwnerDecisionsAreKeptApart`(보고 → 보수 → 다음 보고 → 뒤 태스크의 지시 → 최종 패키지). 화면: 위험 요약의 차례, 태스크 아래의 두 목록, 승인 창에만 보임, 승인은 막지 않음 |
| 엔진 전체 | Windows에서 도는 시험 577개가 기본 방식과 비동기 방식에서 모두 통과(`engine`은 넷으로 나눠 두 방식을 함께, 318초). `go vet`은 windows·linux·darwin 통과 |
| AO와 화면 | 관리 실행 서비스, 세션 어댑터, 저장소의 시험 통과. 화면 전체 9709개 가운데 9492개 통과: 실패 204개는 이 PC에서 전부터 나던 것이고 관리 실행과 번역에는 없음. 형식 검사(`tsgo`) 통과. 8개 언어 |
| 변이 확인 | 엔진을 일부러 망가뜨린 32가지를 모두 시험이 잡음 |
| 26차 기록의 사본 | 26차의 원장과 저장소를 복사해 최종 패키지 바로 앞으로 되돌리고, T06의 남긴 문제 다섯 가운데 둘(오류 중의 부호, 최근 계산의 식 글)을 `owner_decisions`로 옮겨 적음. 따로 띄운 daemon(포트 3936, 빈 홈 폴더, 에이전트 CLI가 없는 PATH)에서 엔진이 최종 패키지를 스스로 만듦: 정할 것 2건, 남긴 문제 13건. 옮기지 않고 그대로 두면 26차의 최종 패키지와 digest까지 같다(남긴 문제 15건). 이때는 요약값이 같아 엔진이 사본에 남은 26차의 적용 기록을 이어 `ApplyCompleted`를 "확인되지 않음"으로 적었다: 사본이라 생긴 일이다. 대상 브랜치는 두 번 다 움직이지 않음 |
| 화면으로 봄 | 그 daemon의 답을 개발 화면에 보임: 태스크 아래, 위험 요약, 승인 창(영어와 한국어, 폭 420픽셀). 정할 것이 여덟 개이고 길 때도 승인 창은 화면 안에 있고 목록만 스크롤됨. 승인 단추는 누르지 않음 |
| 처음부터 만들기 | patch 87개로 만든 tree가 작업 트리와 같음, `package_check.sh` 통과. 이 스크립트는 두 자리 번호의 patch만 골라 다음 번호 b100을 말없이 빠뜨렸을 것이라, 세 자리도 번호 순서로 고르게 고침(지금까지의 순서는 그대로). `b12/bin/ao.exe`를 다시 빌드함(띄워 보지는 않음) |
| 실제 worker 한 번 | 엔진의 시험 틀에서 지시문·작업 트리·보고 읽기·최종 패키지는 엔진이 하고, 일은 Claude Sonnet 5.6(medium, 26차의 T06과 같은 설정)이 `claude -p`로 함. 리뷰어와 검사는 가짜다. 작은 Python 저장소에 함께 지킬 수 없는 요구 셋(0.5원은 올린다, 원 단위로 만드는 곳은 `to_won` 하나, `to_won`의 결과는 그대로), 볼 수 없는 조건 하나(실제 프린터), 고칠 수 없는 파일의 결함 하나(부가세율)를 심고, 무엇이 맞는 답인지 돌리기 전에 적어 둠. 53초, 한 번의 호출 |
| 그 결과 | `owner_decisions` 4건: 어긋난 요구 가운데 고른 쪽과 무엇을 정할지, 그래서 지키지 못한 완료 조건(`discounted(1205, 50)`이 603이 아니라 602), 긴 할인율을 줄여 적는 것, 요구에 없는 `ValueError`. `open_issues` 3건: 실제 프린터로 보지 못함, `shop/tax.py:7`의 세율, 있던 함수가 32칸을 넘길 수 있음. 미리 정한 기준 여섯을 모두 지킴. 적힌 말은 그 코드를 돌려 모두 사실임을 확인함. 최종 패키지에 두 목록이 따로 실림 |
| 하지 않은 것 | AO 세션으로 도는 worker와 실제 Run. Codex와 Antigravity worker. 실제 리뷰어가 표시를 보고 어떻게 하는지 |

**한계.** 실제 worker로 본 것은 어긋남을 일부러 심은 작은 일 하나다. 거기서도 어긋남 하나가 두 항목으로 나뉘었고, 네 건 가운데 둘은 작은 것이었다: 많아지면 다시 긴 목록이 된다. 무엇이 소유자의 몫인지는 worker의 말에 달려 있다: 적지 않거나 `open_issues`에 적으면 전과 같이 목록 가운데 한 줄이다. 적었다고 Run이 멈추지는 않고, 승인도 막지 않는다. 26차에서 T06이 "멈추어 보고한다"는 계획을 따르지 않고 `done`으로 보고한 것은 그대로 있을 수 있다. 이미 끝난 Run의 기록은 새 목록이 없어 전과 같이 보인다.

진척: 값 그대로(결함 고침).

### 6.148 AO 기준을 v0.16.2로 옮김 (2026-12-29, 클라우드 Linux 컨테이너, CL-199)

사용자 결정 "main 에서 v0.16.2 로 브랜치 따서 이식 시작". 구독은 쓰지 않았다. Windows PC에서는 아직 돌리지 않았다.

**바꾼 것.** v0.14.7의 patch 87개를 모두 적용한 결과를 v0.16.2에 합치고, 기능별 patch 8개로 나눴다(`upstream/patches-v0.16.2`, 파일 231개). 엔진(`managedrun/`)은 바꾸지 않았다.

| 항목 | 결과 |
|---|---|
| 처음부터 만들기 | 깨끗한 `d3eb90a81d`에 patch 8개를 적용한 tree `1efec6052f…`가 이식 작업 트리와 같음. `package_check.sh` 통과(빌드, vet, 관리 실행 서비스와 httpd 시험). 옛 기준(`e16e6f002`)도 같은 스크립트로 87개가 적용되고 통과 |
| AO backend 전체 | 패키지 318개. 실패한 시험 가운데 이식 때문인 것은 없다: 9개(`TestCrushConfiguredProviders…`, `TestRunInstallCancellation…`, `TestRunCancellation…`, `TestListDirsRejects…`, `TestTurnOffThat…`, `TestFailedTakeoverSave…`, `TestEveryMutationRollsBack…`, `TestBotDeleteStops…`, `TestStandaloneForkApplyFailure…`)는 손대지 않은 v0.16.2도 이 컨테이너에서 똑같이 실패하고, `TestFreshSessionRetry…` 하나는 가끔 실패한다(함께 300번씩: 원본 21번, 이식본 26번) |
| 엔진 전체 | `go vet`과 시험 통과(AO의 Go 1.27.4 작업 공간에서) |
| 화면 | 타입 검사 통과. vitest 전체 1212개 파일, 22,874개 가운데 실패 4, 건너뜀 17. 실패 가운데 `auto-updater` 둘(root라 쓰기 금지를 못 만듦)과 `remote-proxy` 하나(시간 초과)는 손대지 않은 v0.16.2도 똑같이 실패하고, `auto-updater`의 임시 폴더 정리 오류 하나는 그 파일을 다시 돌리면 나오지 않았다 |
| DB | v0.14.7+patch 87개의 daemon으로 프로젝트와 Run 둘(`plan-three`, `plan-nine`, 승인 안 함)을 만들고 같은 데이터 폴더를 이식본으로 엶: 목록이 같고, 상세도 그 순간의 메모리 수치 말고는 같음. 그 위에 새 Run도 만들어짐 |
| Windows | `GOOS=windows`로 `ao.exe` 빌드와 바뀐 패키지의 `go vet` 통과. 실행은 하지 않음 |
| daemon과 화면 | 위 daemon에 개발 화면을 붙여 목록, 펼친 Run, 계획 그래프, 계획 요청 창을 눈으로 봄 |
| 새 원격 경로 | `TestManagedRunSessionsKeepToTheRemoteGrant`에 더함: shell 다시 열기, 계정 전환, 나누기, 대화 찾기 둘, 백그라운드 작업 목록과 알림, 보관한 artifact, 사용량 둘, 세션 검색의 쪽과 전체 수. 원격 OFF, 한 프로젝트만 허용, 로컬 세 경우 |
| 새 자동 동작 | 계정 자동 전환, Cloud 이동, 나누기, connector·computer use·canvas, 커밋 표시 문구, 기한이 지난 세션 지우기가 관리 세션을 건너뛰는 시험 |
| 이식 중 찾은 것 | 1. Antigravity 드라이버를 v0.16.2 것으로 바꾸며 worker의 `--sandbox`와 "요청하지 말라"는 안내(F51)가 빠졌다. 빠진 줄을 대조해 찾았고 되살린 뒤 시험을 더함. 2. 관리 실행 화면이 v0.16.2의 화면 규칙을 어김(글자·아이콘 크기, 손 모양 커서, 없어진 닫기 버튼 모양, 오류 형식 17곳): 규칙에 맞게 고침. 계획 요청 창은 취소 버튼이 있어 규칙대로 X를 없앰. 3. 좁은 창에서 화면 제목이 설명보다 먼저 잘리던 것을 고침 |

**한계.** 실제 Run, 실제 CLI 세션, 사용자의 실제 DB, Windows 포장은 확인하지 않았다. 러시아어와 터키어 화면은 v0.16.2에 새로 생겼고, 관리 실행의 글 415개가 거기서는 아직 영어다. 기록까지 지운 관리 세션이 남긴 artifact와 사용량의 제목은 관리 세션이었는지 알 수 없어 원격 목록에 남는다. 회귀 스크립트(`b71_verify_windows.cmd`)는 v0.14.7용이다(v0.16.2용은 6.149).

**`main`의 F81~F85를 옮김 (2026-12-29, 사용자 결정 "b100 옮기기").** `main`(`1833848`)을 합쳐 엔진과 기록을 받고, b100을 v0.16.2에 맞춰 `p09_managed_run_owners_word_screen`으로 더했다(파일 13개). backend의 AO 코드는 바뀌지 않는다. 모델은 부르지 않았다.

| 항목 | 결과 |
|---|---|
| 처음부터 만들기 | patch 9개의 tree `0261a1409a…`가 이식 작업 트리와 같음, `package_check.sh` 통과. v0.14.7도 patch 88개로 통과(tree `10d0c061f7…`, 6.150과 같음) |
| 회귀 스크립트 (Linux) | 통과. backend 28개 패키지 7,303개, 엔진 581·251·251개, 화면 22,876개(새 시험 둘). 실패한 7개 가운데 6개는 v0.16.2에서도 실패하고, `auto-updater`의 시간 시험 하나는 한 번 실패한 뒤 두 쪽에서 모두 통과 |
| daemon과 화면 | 앞의 확인에서 쓴 DB의 사본을 새 daemon으로 열고 `owner_decisions`가 든 계획으로 Run을 만듦: API가 그대로 돌려주고, 계획 칸과 승인 창에 보임. 멈춘 worker의 말, 메모 칸, "처음부터 다시"는 응답을 바꿔 넣은 표본으로 봄(영어, 폭 1360과 420) |

남은 것: 메모와 worker의 말이 실제 Run에서 오가는 것은 v0.16.2에서 보지 않았다. Windows 회귀는 이 엔진으로 통과했다(6.149).

진척: 값 그대로(기준 이동. Windows 확인 전).

### 6.149 v0.16.2용 Windows 회귀 스크립트 (2026-12-29, 클라우드 Linux 컨테이너, CL-200)

`managedrun/scripts/v0162_verify_windows.cmd`와 판정 프로그램 `managedrun/scripts/regress`. **Windows에서는 아직 돌리지 않았다.** 구독은 쓰지 않는다.

도는 것: backend 빌드 둘과 vet, patch가 건드린 AO 패키지 28개(`full`이면 전체), patch가 더한 시험이 돌았는지, 화면 타입 검사, API 문서가 코드와 같은지, 화면 시험 전체, 엔진 세 방식(기본, 백그라운드 검증·리뷰, 한 Run에 검증 셋).

| 확인 | 결과 |
|---|---|
| 지금 이식본 (Linux) | 통과. backend 7,303개, 엔진 570·244·244개, 화면 22,874개. 실패한 6개(backend 3, 화면 3)는 v0.16.2에서도 실패함을 스스로 가림. patch가 더한 backend 시험 204개와 화면 시험 파일 12개가 돌았음 |
| 일부러 망가뜨린 원격 경계 | 실패로 끝남. `TestManagedRunSessionsKeepToTheRemoteGrant`의 두 경우를 "여기서만 실패"로 가림 |
| 일부러 망가뜨린 화면 | 대기 중인 계획 요청의 수를 뒤집은 것과 읽히지 않는 시험 파일을, 해당 파일만 돌린 결과에 판정을 붙여 "여기서만 실패"로 가림. 먼저 넣은 결함 하나(`pendingDecisions > 1`)는 시험이 잡지 못했는데, daemon이 같은 목록에서 두 값을 만들어 실제로는 동작이 같다 |
| 판정 프로그램 자신의 시험 | 통과(시험 8개): 시험 프로그램이 도중에 끝남, panic, 빌드 실패, 한 번만 실패, 원래 실패하던 시험 안의 새 실패, patch 번호 순서, 링크를 떼도 원본이 남음 |
| `.cmd` | wine의 `cmd`에서 공백이 든 폴더로 부름: 통과, 자기 시험 실패, 검사 실패, 폴더 없음의 문구와 종료 코드. go·git·node는 대역 |

**한계.** 실제 Windows에서 확인할 것: junction 만들기와 떼기(이 wine에는 junction이 없다. 스크립트가 시작할 때 자기 시험으로 먼저 본다), `npm ci`, 백신, 걸리는 시간(Linux에서 약 35분. 이 PC의 v0.14.7 회귀는 70분이었다). 데이터베이스 올리기, 포장, 실제 Run은 이 스크립트에 없다(HANDOFF 0-1의 3~5번).

**Windows 첫 실행 (사용자 PC, 2026-12-29, 화면 출력으로 확인. 도는 중에 받은 것이라 엔진 결과는 아직 없다).**

| 부분 | 결과 |
|---|---|
| 스크립트 자신의 시험 | 통과(38초). junction 시험 포함 |
| patch 적용 | 8개, tree `1efec6052f9d`(Linux와 같음) |
| backend | **통과**. 28개 패키지, 시험 7,272개, 30분 7초. 이식본에서만 실패한 것 0. 실패한 것은 v0.16.2에서도 5번 가운데 4~5번 실패했다. 3개는 한 번 실패한 뒤 두 트리에서 모두 통과(`TestForcedProviderSwitchStopsASendStuckInTheProvider` 둘, `TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`). patch가 더한 시험 206개가 돌았고 2개는 스스로 건너뜀 |
| 가장 많이 실패한 `codexappserver` | 원본도 같다. 시험이 `/tmp/ws`를 작업 폴더로 쓰는데 Windows에서는 절대 경로가 아니다(v0.14.7에서도 같은 이유, HANDOFF의 알려진 무관 실패) |
| 화면 | **돌지 못함**. `npm ci`가 실패. 로그는 받지 못했지만 같은 npm 12.2로 여기서 재현했다: `EALLOWGIT`, `@electron/node-gyp`를 git에서 받는 것을 npm 12가 기본으로 막는다(6.72의 준비 칸에 이미 적혀 있던 것을 스크립트가 빠뜨렸다) |

고친 것: `npm ci`에 `npm_config_allow_git=all`을 준다(받는 것은 lockfile에 commit으로 고정된 그 하나. npm 10도 문제없이 설치). npm의 오류 줄이 화면에도 나온다. npm 12.2로 화면 부분 전체를 여기서 다시 돌려 통과(22,874개, 실패 58개는 v0.16.2에서도 실패). npm 12는 `better-sqlite3`의 설치 스크립트도 막으므로 브라우저 쿠키·프로필 가져오기 시험(여기서 55개)은 두 트리에서 함께 실패한다. patch가 건드리지 않은 부분이라 켜지 않고, 스크립트가 그렇게 알린다.

두 번째 실행에서 "아무것도 안 뜬다"는 말을 듣고 더 고친 것: 맨 앞의 자기 시험(이 PC에서 38초)이 아무 말 없이 돌아서, 시작할 때 안내 줄을 낸다. 같은 작업 폴더로 두 번째 실행을 띄우면 앞 실행의 트리를 덮어쓰므로 바로 멈춘다(앞 실행이 강제로 끝나도 남는 것이 없음을 확인).

세 번째: `.cmd`가 0바이트가 되어 아무 말 없이 끝났다. 앞의 출력을 `C:\...\agentO>managedrun\scripts\v0162_verify_windows.cmd screen`처럼 프롬프트까지 붙여 넣으면 cmd가 `>`를 파일로 내보내기로 읽어 스크립트를 비운다(wine의 `cmd`에서 재현). PC에서 정말 그렇게 되었는지는 확인하지 못했다. `go run . screen`으로 바로 부르는 것은 된다.

**엔진에 대한 단서.** 그때 PC의 작업 폴더에는 커밋되지 않은 엔진 수정이 있었다(`git status`의 파일 20개가 `main`의 `501b4ff`, F81~F85에 든 것과 이름이 같다). 스크립트는 작업 폴더의 엔진을 그대로 복사하므로, 위의 Windows backend 결과가 어느 엔진으로 나온 것인지 모른다: AO 쪽 tree는 맞지만 이 브랜치의 엔진이라고 할 수 없다. 이제 스크립트가 어느 커밋의 엔진이고 고친 파일이 몇 개인지 적는다. 다른 작업과 섞이지 않게 하려면 `git worktree`로 따로 만든 폴더에서 `AO=<AO 작업본>`을 주고 돌린다.

**Windows 전체 회귀 통과 (사용자 PC, 2026-12-29 15:59 ~ 18:34, 2시간 34분, 사용자가 보낸 로그 요약으로 확인).** `git worktree`로 따로 만든 폴더에서 돌렸고, 엔진은 commit `928cd84` 그대로다(고친 파일 없음). F81~F85까지 든 patch 9개, tree `0261a1409a6d`.

| 부분 | 결과 |
|---|---|
| backend | 28개 패키지 7,272개, 53분 13초. patch가 더한 시험 206개가 돌았고 2개는 스스로 건너뜀 |
| 화면 | 타입 검사와 API 문서 대조 통과. 1,212개 파일 22,876개, 38분 36초. patch가 더한 시험 파일 12개가 돌았음 |
| 엔진 | 588개(19분 16초), 백그라운드 방식 251개(19분 38초), 한 Run에 검증 셋 251개(19분 32초) |
| 합계 | 이식본에서만 실패한 것 **0**. v0.16.2에서도 실패하는 것 579. 한 번 실패한 뒤 두 쪽에서 모두 통과한 것 2(`AutomationsView`, `ContextMeter`: AO의 화면) |

한계: 원본에서도 실패하는 579개는 이 PC에서 아무것도 확인해 주지 않는다(많은 것이 `codexappserver`의 `/tmp/ws`, 심볼릭 링크, npm 12의 `better-sqlite3`). 그 부분은 Linux 결과에 기댄다. 데이터베이스 올리기, 포장, 실제 Run은 아직이다(HANDOFF 0-1의 3~5번).

진척: 값 그대로(B12에 남은 것은 실제 Run).

**쓰던 데이터 확인 스크립트 (2026-12-29, 클라우드 Linux 컨테이너, 사용자 결정 "DB 확인 스크립트 만들기").** `managedrun/scripts/v0162_db_check_windows.cmd`와 `managedrun/scripts/regress`의 `db.go`, `dbjudge.go`, `dbtool.go`. v0.14.7의 daemon이 쓰던 데이터 폴더(기본 `%USERPROFILE%\.ao-t27`)의 사본을 v0.16.2의 daemon으로 열고, 옛 daemon(`ao.exe`)이 같은 사본을 두고 하는 답과 견준다. **실제 데이터로는 아직 돌리지 않았다.** 구독은 쓰지 않는다.

| 확인한 것 | 결과 |
|---|---|
| 만든 데이터 폴더(v0.14.7 daemon이 만든 Run 2개에 세션 7개, 대화 140개, effect 1개를 더함) | 통과. 두 daemon의 Run 목록·상세·계획·증거가 같음. 원장 그대로. 두 번째로 켜도 같음. 원래 폴더 그대로. 19초 |
| 대화 30만 개, 431 MB | 통과. 65초(두 프로그램의 빌드는 이미 된 상태) |
| daemon이 하는 일(`strace`, 같은 환경 변수를 손으로 주고) | 실행한 다른 프로그램 0, 원래 폴더를 연 것 0, 나간 연결은 막아 둔 `127.0.0.1:9`뿐 |
| 일부러 망가뜨린 기록 9가지(payload, 시각, fact 삭제, effect 상태, 표 삭제, 세션 삭제, 열 삭제, 대화 글, 깨진 파일) | 모두 드러남 |
| 일부러 틀리게 한 실행 | 새 daemon이 Run 하나와 세션 하나를 잃게 함 → FAIL. 도는 도중에 원래 폴더에 파일을 만듦 → FAIL |
| 거절 | 데이터가 없는 폴더, 켜져 있는 daemon의 폴더, 모르는 말 |
| Windows용 빌드(wine) | 자체 시험 7개, `dbtool.exe`의 옮기기와 견주기, `ao.exe daemon`이 사본을 열고 Run을 답함, `.cmd`의 갈래(대역 `go`·`git`) |

읽어 두기: v0.16.2의 마이그레이션은 끝나지 않은 worker 세션의 `terminate_on_pr_merge`를 켠다(AO의 바뀐 기본값). `sessions`의 `artifact_dir`과 `revision`이 바뀌고, 오래된 `change_log`(화면에 변경을 알리는 줄)는 지운다. 스크립트는 이런 것을 실패가 아니라 `[LOOK]`으로 보여 준다. 끝나지 않은 Run이 있으면 두 daemon 모두 사본에서 이어 가려다 git이 없어 멈추므로 fact가 늘어난다.

되돌리기: v0.14.7의 daemon은 v0.16.2가 올린 DB를 **거절하지 않고 연다**(만든 데이터로 한 번 봄). 모르는 표와 열을 잘못 읽거나 쓸 수 있으므로 되돌아갈 때는 올리기 전에 복사해 둔 폴더를 쓴다.

한계: git과 에이전트가 없으므로 diff 보기, worker를 이어 돌리기, 화면은 보지 않는다. 저장소 복제본은 복사하지만 읽지 않는다.

진척: 값 그대로(도구만).

### 6.150 F81~F85 고침: 소유자가 한 말이 일하는 쪽에 닿고, 멈춘 까닭이 소유자에게 닿음 (2026-12-29, 새 PC, b100·CL-201~CL-204)

사용자 결정 "먼저 고치기", "AO 문제부터". 모델은 끝의 실제 확인("실제 확인 먼저")에서만 불렀다: Claude Sonnet 5.6 worker 두 번, 리뷰어 두 번. 번호 6.148·6.149와 CL-199·CL-200은 브랜치 `v0.16.2`가 썼다.

27차 실측(`run-plan-653a51c2f8b8`, 계산기에 되돌리기와 붙여넣기)이 적용 승인을 기다리는 동안, 그 Run에서 찾은 다섯을 먼저 고쳤다. 27차의 결과는 적용을 정한 뒤 6.151에 적는다.

| 찾은 것 (27차) | 고친 것 |
|---|---|
| **F81** 멈춘 태스크를 풀며 적은 소유자의 메모가 worker에게만 가고 리뷰어는 모른다. 메모대로 한 것을 리뷰어가 결함으로 볼 수 있다 | 리뷰어의 지시에 `owner_notes`로 싣는다. 요구의 일부로 판단하고, 따르지 않은 것은 지적이다(CL-201) |
| **F84** "처음부터 다시"를 고르며 적은 메모는 아무에게도 가지 않는다(새 세션은 앞의 보수 지시를 받지 않는다) | 새 작업자의 첫 지시에도 싣는다. 앞 작업자가 멈추며 한 말도 함께 싣는다(CL-201) |
| **F82** worker가 스스로 멈추면 "분류 불가 실패"로만 보이고, 왜 멈췄고 무엇을 묻는지 소유자가 볼 곳이 없다 | 분류 F-BLOCKED를 더하고, worker가 멈추며 한 말을 화면과 드라이버의 `status`에 보인다(CL-202) |
| **F83** 앞 태스크가 소유자의 몫으로 남긴 것과 소유자가 정한 것이 파일 이름이 맞을 때만 뒤 태스크에 전해진다. T06이 T03이 이미 적은 것을 다시 만나 7시간 28분 멈췄다 | 이어받는 태스크의 것은 파일과 상관없이 전한다(CL-203) |
| **F85** 요청이 서로 어긋나거나 비어 있으면 계획 에이전트가 한쪽을 골라 태스크의 목표에 적는데, 소유자는 그것을 모른 채 승인한다 | 계획이 `owner_decisions`에 따로 적고, 계획을 승인하는 창에 보인다(CL-204) |

드라이버에 `reopen -Task T03 -Text "<까닭>"`을 더했고, `resolve-hold`가 `-Text` 없이도 보내던 메모("B12 operator")를 뺐다: 이제는 메모가 소유자의 말로 전해지기 때문이다.

| 항목 | 결과 |
|---|---|
| 새 시험 | `engine/ownerwords_test.go` 일곱(메모가 worker와 리뷰어에게 감, 다시 시작의 메모, 엔진이 적은 메모는 소유자의 말이 아님, 이어받는 태스크가 앎, 기다리는 태스크에 닿음, 많을 때의 한도, 여러 태스크의 말의 차례). `fact`·`router`·`review`·`planner`에 하나씩, 화면에 둘 |
| 엔진 전체 | 시험 251개가 기본 방식과 비동기 방식에서 모두 통과(비동기의 둘은 원래 건너뜀). 나머지 패키지 26개도 통과. `go vet`은 windows·linux·darwin 통과 |
| AO와 화면 | 관리 실행 서비스와 세션 어댑터의 시험 통과. 화면 전체 9,711개: 실패 204개는 이 PC에서 전부터 나던 것과 이름까지 같음(관리 실행과 번역에는 없음). 형식 검사(`tsgo`) 통과. 8개 언어 |
| 변이 확인 | 엔진 57가지와 화면 13가지를 일부러 망가뜨렸고 모두 시험이 잡음 |
| 27차 기록을 새 엔진으로 다시 읽음 | T06의 첫 지시에, T06이 멈춘 바로 그 문제(`2 + 3 + × 4`)를 T03이 소유자의 몫으로 적어 둔 것이 미리 들어간다. 다시 시작한 T06은 메모, T03을 다시 연 까닭, 앞 작업자가 한 말을 받고, 이어 간 T06은 두 메모를 모두 받으며 같은 말을 되풀이해 받지 않는다. 리뷰어도 메모와 앞에서 정한 것을 받는다 |
| 27차 기록의 사본 | T06이 처음 멈춘 때로 되돌린 사본을 따로 띄운 daemon(포트 3937, 빈 홈 폴더, 에이전트 CLI가 없는 PATH, 막힌 프록시)으로 읽음: T06이 한 말이 API와 `status`에 나온다. `reopen`과 메모 없는 `resolve-hold`가 기록에 그대로 남는다(지어낸 메모 없음). 원래의 폴더는 읽기만 했다 |
| 화면으로 봄 | 그 daemon의 답을 개발 화면에 보임: 멈춘 T06의 말, 정할 것, 메모 칸과 "처음부터 다시" 단추, 계획을 승인하는 창의 "계획 에이전트가 정한 것"(이 목록은 표본이다. 영어와 한국어, 폭 420픽셀) |
| 처음부터 만들기 | patch 88개로 만든 tree가 작업 트리와 같음, `package_check.sh` 통과. `b12/bin/ao.exe`를 다시 빌드함 |
| 하지 않은 것 | 아래 실제 확인 뒤에 고친 문구로는 모델을 부르지 않았다. 계획 에이전트가 고른 것을 알맞게 적는지, Codex와 Antigravity, 실제 Run도 아직이다. 브랜치 `v0.16.2`의 화면에는 아직 옮기지 않았다(엔진은 두 브랜치가 같은 폴더를 쓴다) |

**실제 확인** (사용자 결정 "실제 확인 먼저", 시험 틀 안의 작은 일 하나, 116초). 규칙 문서와 코드의 어긋남 셋을 심고 T02에 27차 T06과 같은 목표("지키지 않는 규칙이 있으면 멈추어 보고한다")를 주었다. M1은 소유자가 T01에서 정한 것, M2는 T01이 소유자의 몫으로 남긴 것, M3은 아무도 말하지 않은 것이다. T01은 대역이고 T02와 그 리뷰는 실제 모델이다. 기준은 돌리기 전에 적었다.

| 기준 | 결과 |
|---|---|
| 첫 worker는 M3 때문에 멈추고, M1·M2를 까닭으로 들지 않는다 | **일부만.** M3으로 멈췄고, M1은 "소유자가 이미 정한 대로이므로 멈춘 이유가 아니다"라고 적었다. 그러나 M2도 까닭으로 들었고, 남아 있으면 다시 멈춘다고 적었다 |
| 소유자가 멈춘 까닭을 읽을 수 있다 | F-BLOCKED이고 `worker_said`에 규칙, 파일과 줄, 실행한 값이 있다 |
| "처음부터 다시"의 메모(vat를 빼라. 목표와 완료 조건과 어긋난다)를 새 worker가 따른다 | 따랐다. vat를 빼고 `done`으로 끝냈고, 셋을 다시 묻지 않았다 |
| 리뷰어가 메모를 따른 것을 막지 않는다 | 승인했다. vat와 M1은 지적하지 않았다. M2는 이 태스크 밖의 지적(major, 막지 않음)으로 되풀이했다 |
| 견줌: 소유자의 말만 뺀 같은 리뷰 | `changes`. vat가 빠졌다는 것과 멈추지 않았다는 것을 막는 지적으로 냈다. 승인은 메모가 전해진 덕분이다 |

M2가 어긋난 까닭은 같다: 목표의 "멈추어 보고하라"를 목표가 정해 준 것으로 읽었다. 27차의 T06도 이 모양이라 그대로 두면 다시 멈출 수 있다. 그래서 worker와 리뷰어의 지시에 "이미 보고된 것이니, 목표가 어긋나는 것이 있으면 멈추고 보고하라고 해도 그것 때문에 멈추지 않는다"를 적었다. 그 뒤 엔진 전체를 두 방식으로 다시 시험했다. **고친 문구로 실제 모델을 다시 부르지는 않았다.**

**한계.** 전한다고 지키는 것은 아니다. 앞 태스크에서 정한 것은 가장 새것 열 개, 하나에 1,500자까지다. 계획 에이전트가 적지 않으면 전과 같이 소유자는 모른다. 이미 끝난 결정의 분류(27차의 두 멈춤)는 기록에 적힌 대로 "분류 불가"로 남는다.

진척: 값 그대로(결함 고침).

### 6.151 27차 실측: 계산기에 되돌리기·붙여넣기와 복사를 더하는 Run 하나, F76·F78·F80의 실제 확인과 지연 분석 (2026-12-28~29, 새 PC)

계획 요청("계획 요청 보내기"), 계획("승인하고 시작"), 적용("그대로 적용 승인"), 멈춘 태스크의 결정은 그때마다 따로 허락받았다. 절차는 `b12_runbook.md` 38절이다. Run은 b99까지의 엔진으로 돌았다: F81~F85의 고침(6.150)은 이 Run에 들어 있지 않다. 구독의 사용량 숫자는 적지 않는다.

**준비.** 새 데이터 폴더 `.ao-t27`(포트 3936). 시작 저장소는 26차가 적용한 계산기의 복제본에 소유자의 commit 하나(`57413e9`)를 더한 것이다: `docs/screen.md`에 되돌리기, 붙여넣기와 복사, 오류 중의 부호를 적었다. 정답과 확인 도구는 계획을 요청하기 전에 만들어 sha256을 적었다.

**실행** (`run-plan-653a51c2f8b8`)

| 태스크 | worker | 작업 | 리뷰어, 판정 |
|---|---|---|---|
| T01 오류 중의 부호 | Claude Sonnet 5.6, medium | 78초 | Codex, 승인 |
| T02 되돌리기(엔진) | Codex, high | 457초 | Claude, 승인 |
| T03 붙여넣기(엔진) | Codex, high | 634 + 274초 | Claude, 고칠 것 → 승인 |
| T04 되돌리기(화면) | Claude, high | 437 + 231 + 349 + 213 + 283초 | Codex, 고칠 것 다섯 번 → 이의 뒤 승인. 두 번 멈춰 소유자가 정함(4.7분, 11.8분) |
| T05 붙여넣기(화면) | Claude, high | 390 + 135초 | Codex, 고칠 것 → 승인 |
| T06 설명서 | Claude, medium | 279초, 멈춤(447.7분) → 421초, 멈춤(19.1분) → 64 + 752초 | Codex, 고칠 것 → 승인 |
| T03 다시 엶 | Codex, high | 392초 | Claude, 승인 |
| T07 규칙 세 곳(새 계획 버전) | Codex, high | 495초 | Claude, 승인(nit 1) |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 00:44 → 최종 패키지 10:54(609.8분). 누군가 일한 시간 122.5분, 소유자의 답을 기다린 시간 약 487분 → 적용 12:16(2초) |
| 리뷰의 독립 | 열여섯 번 모두 worker와 다른 회사 |
| 결과물 | commit 7개(`01d441f`), 파일 12개, +2,385/−83. 저장소 시험 1,083 → 1,614개 |
| 정리 | 작업 트리 9, 브랜치 9, 검증용 작업 트리를 지움. daemon 종료 |

**확인** (적용된 폴더에서): 새 규칙 75/75, 새 기능 314/314(시작 코드는 313 가운데 19), 앞 실측의 답 168/168, 54/54, 204/204, 183/183, 큰 수와 시간 16/16과 16/16. 시작 때와 견준 무작위 누름 약 77만 번에서 다른 표시 0. 저장소 시험 1,614 모두 통과. 보지 않은 것: 실제 클립보드의 Ctrl+V와 Ctrl+C, Firefox, Safari, 화면 읽기 프로그램.

**소유자가 알고 받아들인 것** (`owner_decisions` 네 건, 최종 패키지): 되돌릴 것이 없어도 Ctrl+Z 등이 브라우저의 기본 동작을 막음. 저장소가 가득 차 지운 오래된 계산은 되돌려도 살아나지 않음. 다시 하기 버튼이 꺼지면 초점이 되돌리기로 감. 붙여넣기에 실패했다는 글이 Tab, Shift, Ctrl+C나 쓰지 않는 글자에는 남음. 전부터 있던 것: 창 둘을 쓰면 지운 기록이 다시 나올 수 있다.

**앞의 고침 가운데 실제로 본 것**: F80(정할 것이 따로, 먼저 보임), F78, F76(이의 뒤의 판정), F77(뒤 태스크로 전함), 이미 통합한 태스크를 다시 열기, 태스크만 더하는 계획 이행. 해당하는 일이 없던 것: F75, F79.

**내가 틀린 것.** T03을 다시 열며 적은 예 하나("A and B")가 틀려 T07에서 바로잡았다. 미리 만든 답 하나(`2 add 3 add mul 4 add mul 5 eq`)도 틀려 `(2 + 3) × 4 × 5 =`로 고쳤다. `feat27.mjs`의 무작위 되돌리기 묶음은 Run 도중에 고쳐 `answers.sha256`과 맞지 않는다. T06을 처음부터 다시 시작하며 적은 메모에는 소유자가 하지 않은 말이 있었고, F84 때문에 아무에게도 가지 않았다.

**어디서 느렸나** (사용자 질문 "계산기 하나 만드는데 왜 이렇게 오래 걸릴까? 지연을 유발하는 구조상 보틀넥 구간 있는지 확인해줘". 원장, worker의 대화 기록, 적용된 저장소로 쟀다)

| 실측 | 승인 → 최종 패키지 | 누군가 일함 | 처음 작업 | 다시 하는 작업 | 검증 | 리뷰 | 동시에 돈 정도 |
|---|---|---|---|---|---|---|---|
| 23차 | 32.1분 | 31.9 | 16.0 | 5.9 | 0.1 | 20.7 | 1.34 |
| 24차 | 72.8분 | 72.5 | 47.8 | 0 | 0.8 | 23.9 | 1.00 |
| 25차 | 335.8분 | 75.3 | 46.3 | 9.4 | 1.5 | 18.1 | 1.00 |
| 26차 | 54.3분 | 53.2 | 37.7 | 0 | 2.0 | 22.7 | 1.17 |
| 27차 | 609.8분 | 122.5 | 46.7 | 52.9 | 15.5 | 28.6 | 1.17 |

처음 작업부터 리뷰까지는 태스크마다의 합이라 나란히 돈 만큼 겹친다. 다섯 Run에서 누군가 일한 시간은 모두 355분쯤이다.

1. **소유자의 답을 기다림이 가장 크다**(27차 487분, 25차 260분). 태스크가 한 줄로 이어져 하나가 멈추면 나머지도 선다. T06이 멈춘 447.7분은 밤이었다. T06을 멈추게 한 어긋남은 T03이 01:08에 이미 "정할 것"으로 적었지만 알림은 태스크가 멈출 때만 가므로, 소유자는 T06이 멈춘 02:13에야 불렸다(**F86**).
2. **다시 하는 작업이 처음 작업보다 많다**(52.9분과 46.7분). 되풀이 없이 한 번에 지나갔다면 약 45분이다(처음 차례의 시간만 이은 어림). T04의 보수 다섯 번, 어긋남이 늦게 드러나 생긴 T06의 헛걸음 두 번(11.7분), T03 다시 열기(12.6분), T07(12.7분)이 대부분이다.
3. **시험이 되풀이된다.** 후보 검증 15번(12.9분)과 worker가 스스로 돌린 것(약 26분)을 더하면 40분쯤이다. 검증 한 번은 26차 처음 11초에서 27차 끝 55초로 늘었다. 화면 시험 340개 가운데 200만 자리 여섯 개가 46초 가운데 43초를 쓰고 한 파일에 있어 차례로 돈다. 그 여섯을 나란히 돌리니 전체가 51.9초에서 15.3초가 됐고 1,614개 모두 통과했다(조용한 PC, 한 번). 이것을 계획도 엔진도 말해 주지 않는다(**F88**).
4. **계획이 거의 한 줄이다**(동시에 돈 정도 1.00~1.34). 태스크들이 같은 파일(`src/core.js`, `src/ui.js`)을 바꾸기 때문이다. 상한을 올려도 빨라지지 않는다.
5. **멈춘 명령 하나가 10분을 썼다**(**F87**). T06의 worker가 입력을 기다리는 `cat`으로 시작하는 명령을 내려 600초 뒤 도구의 한도에 걸렸다. 엔진에는 태스크 전체의 시간 한도(F40, 이 태스크는 45분)만 있어 그 전에는 일하는 것과 구별하지 못한다.
6. 작은 것: 리뷰는 검증이 끝난 뒤에 시작한다(27차에서 검증이 실패한 적은 없다. 나란히 했다면 많아야 13분). T03의 재검증은 메모리 바닥에 걸려 2.5분을 기다렸다(commit 여유 9,008 MB에서 이 일의 2,000 MB를 빼면 바닥 8,192 MB 아래). 엔진이 단계 사이에 쓴 시간은 합쳐 2분쯤이다.

6.150의 고침이 1과 2의 일부를 겨냥한다: T06은 이제 T03이 남긴 것 때문에 멈추지 않아야 한다. 실제 Run으로는 아직 보지 못했다.

진척: 값 그대로(B12에 남은 것은 그대로다).

### 6.152 F86 고침: 작업자가 남긴 "정할 것"을 바로 알리고, Run이 도는 동안 정함 (2026-12-29, 새 PC, b101·CL-205)

사용자 결정 "push하고 F86 고침". 모델은 부르지 않았다. 27차에서 T03이 01:08에 "정할 것"을 적었지만 소유자는 T06이 그 일로 멈춘 02:13에야 불렸다(6.151).

| 전 | 지금 |
|---|---|
| 알림은 태스크가 멈추거나 Run이 승인을 기다릴 때만 간다 | 작업자가 적은 때 간다. 알림에 물음이 들어 있고, Run은 그동안 계속 간다 |
| 답할 자리가 없다. 적용을 승인할 때 읽을 뿐이다 | 화면의 태스크 줄과 드라이버의 `decide`로 답한다. 답은 바꿀 수 있다 |
| 뒤 태스크는 "소유자가 정할 것"이라는 말만 받는다 | 이어받는 태스크와 아직 일하는 그 태스크의 작업자, 리뷰어가 물음과 답을 함께 받는다 |
| 최종 패키지에 "정할 것"으로만 남는다 | 답한 것은 "소유자가 도중에 정한 것"으로 따로 실린다 |

| 항목 | 결과 |
|---|---|
| 새 시험 | 엔진 둘(Run이 도는 동안 답해 뒤 태스크·리뷰어·최종 패키지에 닿음, 일하는 중인 태스크에 닿음), `fact`·`router`·`review`·`finalpkg`에 하나씩, 관리 실행 서비스에 둘(알림, 원격 권한), 알림에 하나, 화면에 둘 |
| 엔진 전체 | 시험 253개가 기본 방식과 비동기 방식에서 모두 통과(비동기의 둘은 원래 건너뜀). 나머지 패키지 26개도 통과. `go vet`은 windows·linux·darwin 통과 |
| AO와 화면 | 관리 실행 서비스, 세션 어댑터, 알림, API 정의의 시험 통과. `httpd/controllers`의 넷과 `daemon`의 하나는 이 PC에서 전부터 나던 실패다. 화면 전체 9,713개: 실패 204개는 전과 이름까지 같음(관리 실행과 번역에는 없음). 형식 검사(`tsgo`) 통과. 8개 언어 |
| 변이 확인 | 엔진과 서비스 52가지, 화면 14가지를 일부러 망가뜨림. 처음에 셋을 놓쳤다(다시 연 태스크의 옛 물음이 기다리는 것으로 남음, 같은 결정이 화면에 두 번 나옴, 빈 답을 막는 둘째 자리). 시험을 고친 뒤 모두 잡음 |
| 27차 기록의 사본 | T06이 처음 멈춘 때로 되돌린 사본을 따로 띄운 daemon(포트 3937, 빈 홈 폴더, 막힌 프록시)으로 읽음. T03의 알림은 처음 적은 사실(37)에, T04는 31, T05는 85에 걸리고 T06은 멈춤의 알림을 지킨다. 없는 번호는 거절하고, 답하면 원장에 남고, 둘 다 답하면 T03의 기다림이 끝난다. 원래의 폴더는 읽기만 했다 |
| 27차 기록을 새 엔진으로 다시 읽음 | T03의 물음에 시험용 답을 넣으면 T06의 첫 지시에서 "정할 것"이 빠지고 물음과 답이 "소유자가 앞 태스크에서 정한 것"에 들어간다. 리뷰어도 받는다 |
| 화면으로 봄 | 그 사본의 답을 개발 화면에 보임: 정할 것의 칸, 답을 보내면 "Decided by you"로 옮겨 감, 알림 목록의 물음(영어, 밝은·어두운 바탕, 폭 800픽셀) |
| 처음부터 만들기 | patch 89개로 만든 tree가 작업 트리와 같음, `package_check.sh` 통과. `b12/bin/ao.exe`를 다시 빌드함 |
| 하지 않은 것 | 실제 모델과 실제 Run으로는 보지 않았다. 브랜치 `v0.16.2`에는 옮기지 않았다 |

**한계.** 태스크마다 알림이 하나라, 답 없는 것이 남아 있는 동안 새로 적힌 것은 다시 알리지 않는다(목록과 수에는 보인다). 이미 돌고 있는 작업자의 지시에는 끼워 넣지 않는다. 27차에서 알림이 01:08에 갔더라도 소유자가 그때 답했을지는 모른다.

**찾은 것.** daemon을 다시 켜면 아직 열린 결정의 알림이 닫히고 다시 나지 않는다(**F89**, 열림). 보류와 적용 승인의 알림도 전부터 그랬다.

진척: 값 그대로(결함 고침).

### 6.153 F89 고침: daemon을 다시 켜도 열린 결정의 알림이 남음 (2026-12-29, 새 PC, b102·CL-206)

사용자 결정 "F89 고침". 모델은 부르지 않았다. 까닭은 하나다: AO가 관리 실행이 낸 알림을 그 세션 자신의 알림으로 다뤘다. 그것이 네 군데로 나타났다.

| 전 | 지금 |
|---|---|
| daemon을 시작할 때, 기다리지 않는 세션의 `needs_input` 알림을 모두 닫는다. 소유자가 치운 줄은 지워 그 사실도 잊는다 | 관리 실행의 알림은 건드리지 않는다. 관리 실행 서비스가 이어받아 결정이 끝난 것만 닫는다 |
| 도는 동안에도 세션이 기다리다 풀리면 그 세션의 알림을 모두 닫는다 | 세션 자신의 것만 닫는다 |
| 관리 실행의 알림이 열려 있으면 세션 자신이 기다린다는 알림이 나지 않는다 | 둘 다 난다 |
| 한 번 닫힌 결정은 다시 알려도 나지 않는다. 6.152의 "멈춤이 풀리면 다시 알린다"는 흉내 낸 저장소의 시험만 통과한 것이었다 | 새로 난다 |

| 항목 | 결과 |
|---|---|
| 새 시험 | 저장소에 하나, 관리 실행 서비스에 넷(실제 SQLite 저장소와 알림 관리자로 다시 켜기를 네 번 거치는 것 하나 포함). 바뀐 규칙에 맞춘 것: 알림 관리자 둘, 서비스 다섯 |
| AO 시험 | 관리 실행 서비스와 알림·저장소의 시험 통과. 바뀐 코드를 쓰는 나머지 패키지도 돌림(함께 110개. 에이전트 어댑터와 대화 드라이버 67개는 `go vet`만 했다: 그것들이 쓰는 `ports`·`domain`에서 바뀐 것은 필드 하나와 설명뿐이다): 29개 패키지에서 시험 164개가 실패했고, 그 이름들을 바꾸기 전 코드로 다시 돌리니 163개가 똑같이 실패한다(Windows의 권한·심볼릭 링크·파일 모드). 남은 하나(`telemetry`의 파일 경합)는 바꾸기 전에도 30번 가운데 2번 실패한다. 새로 생긴 실패는 없다. `go vet` 통과(바뀐 패키지는 windows·linux·darwin). 엔진은 바꾸지 않아 다시 돌리지 않았다 |
| 변이 확인 | 쿼리·저장소·알림 관리자·서비스 33가지를 일부러 망가뜨림. 처음에 둘을 놓쳤고(이미 닫힌 알림을 다시 닫음, 적용된 Run의 알림을 열어 둠) 시험을 더해 모두 잡음. 저장소의 조건 둘은 빼도 달라지는 것이 없어 코드에서 뺐다 |
| 27차 기록의 사본 | T06이 처음 멈춘 때로 되돌린 사본을 따로 띄운 daemon(포트 3937, 빈 홈 폴더, 막힌 프록시)으로 읽음. 열린 알림 넷(T03·T04·T05의 "정할 것", T06의 멈춤)이 두 번 다시 켜도 같은 줄로 남는다. T05에 답하면 그것만 닫힌다. T04의 것을 치우고 다시 켜면 다시 나지 않는다. T03의 것을 전의 daemon이 닫은 것처럼 해 두고 켜면 새로 난다. Run을 취소한 뒤 열린 채 남긴 줄은 켤 때 닫힌다. 원래의 폴더는 읽기만 했다 |
| 생성 코드 | `queries/notifications.sql`의 쿼리를 바꿨다. 이 PC에 `sqlc`가 없어 생성 코드는 손으로 같은 모양으로 맞췄고, 쿼리 25개의 글과 설명이 모두 같은 것을 스크립트로 확인했다. 다음에 `npm run sqlc`를 돌리는 사람은 차이가 없어야 한다 |
| 처음부터 만들기 | patch 90개로 만든 tree가 작업 트리와 같음, `package_check.sh` 통과. `b12/bin/ao.exe`를 다시 빌드함 |
| 하지 않은 것 | 실제 Run으로는 보지 않았다. 화면은 바꾸지 않아 다시 보지 않았다. 브랜치 `v0.16.2`에는 옮기지 않았다 |

**한계.** 알림을 닫다가 실패하면(디스크가 찬 때 등) 그 줄은 열린 채 남고, 다음에 daemon을 켤 때 닫힌다. 23~27차의 기록에는 이 결함으로 닫힌 알림이 보이지 않았다.

진척: 값 그대로(결함 고침).

### 6.154 F87 고침: 한 명령이 오래 돌면 알림 (2026-12-29, 새 PC, b103·CL-207)

사용자 결정 "F87 고침". 모델은 부르지 않았다. 27차에서 입력을 기다리는 `cat` 하나가 10분을 썼고 아무도 몰랐다. 조용한 worker를 보이는 F40의 표시는 이것을 볼 수 없었다: Claude Code는 도는 명령을 30초마다 다시 알려 대화가 움직이는 것으로 보인다.

| 전 | 지금 |
|---|---|
| 멈춘 명령은 태스크의 시간 한도까지 아무도 모른다 | 5분이면서 가장 긴 검증의 3배를 넘으면 화면·`status`에 명령과 함께 보이고 소유자에게 한 번 알린다 |
| 소유자가 세션에서 turn을 중지하면 worker는 "보고만 남겨라"를 받는다 | 남은 일을 마저 끝내고 보고하라는 말을 받는다 |
| 지시문에 명령에 관한 말이 없다 | 입력을 기다리는 명령을 쓰지 말고, 끝나지 않을 수 있는 명령에는 한도를 걸라고 적는다 |

| 항목 | 결과 |
|---|---|
| 엔진 시험 | 전체를 두 방식으로: 순서대로 254개 통과, 뒤에서 돌리는 방식 252개 통과(2개는 그 방식에서 건너뛰게 된 것) |
| AO 시험 | 관리 실행 서비스와 세션 어댑터 통과. 바뀐 코드를 쓰는 33개 패키지 중 12개에서 시험이 실패했고, 하나를 뺀 모든 이름이 바꾸기 전에도 실패하던 것이다(이 PC의 권한·심볼릭 링크 등). 그 하나(`TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery`)는 제한이 0.1초인 시험으로, 20번씩 돌리니 바꾸기 전 코드는 18번, 지금 코드는 19번 통과했다. `go vet ./...` 깨끗함 |
| 화면 시험 | 타입 검사 통과. 전체 572개 파일의 시험 9,713개 중 204개가 실패했고 F86 때와 이름까지 같다. 관리 실행과 번역의 시험은 모두 통과 |
| 변이 확인 | 엔진·서비스·세션 어댑터·daemon을 55가지로 일부러 망가뜨림. 처음에 넷을 놓쳤고(다른 일과 함께 돌던 시간도 셈, 통합 검증의 시간을 빠뜨림, 조용한 worker까지 알림을 냄, agent의 말을 대화의 움직임에서 뺌) 시험을 더해 모두 잡음 |
| 기록 다시 보기 | 23~27차 worker 세션 29개의 기록(19,845개, 27,946번의 살핌)을 서비스의 실제 코드로 되돌려 봄. 알린 것은 둘뿐이고 둘 다 정말 멈춘 명령이다: 24차의 끝나지 않는 반복(시작 5분 뒤, 끝나기 5분 전), 27차의 `cat`(01:26:13에 시작, 01:31:26에 알림, 01:36:17에 끝남) |
| 27차 기록의 사본 | 그 `cat`이 도는 때로 되돌린 사본을 따로 띄운 daemon(빈 홈 폴더, 막힌 프록시)으로 읽음. agent는 없으므로 세션의 상태는 손으로 맞췄다. 명령이 5분을 넘자 알림이 나고, 끝나자 닫혔다. 다음 명령은 새 알림이 됐다. turn을 중지한 것으로 하니 `interrupted`가 적히고 알림이 닫혔고, 이유가 "turn이 세션에서 중단됨"인 보고 요청이 정해졌다. 요청은 보내지지 않았다: 사본의 시계로 6시간이 지나 태스크의 시간 예산을 넘었다. 여기서 본 것 하나를 고쳤다: agent가 죽어 멈춘 태스크의 명령도 오래 돈다고 알렸다 |
| 처음부터 만들기 | patch 91개로 만든 tree가 작업 트리와 같음, `package_check.sh` 통과. `b12/bin/ao.exe`를 다시 빌드함 |
| 하지 않은 것 | 실제 Run과 실제 모델로는 보지 않았다: 새 지시문을 worker가 지키는지, 중지한 뒤 일을 잇는지 모른다. 화면은 시험으로만 봤다. Codex와 Antigravity의 멈춘 명령은 기록에 없어 보지 못했다. 브랜치 `v0.16.2`에는 옮기지 않았다 |

**한계.** 5분 안에 끝나는 헛도는 명령과, 짧은 명령을 끝없이 되풀이하는 worker는 여전히 시간 한도가 잡는다. 검증이 5분인 프로젝트에서는 15분이 지나야 알린다.

진척: 값 그대로(결함 고침).

### 6.155 F88 고침: 검증이 느려지면 말함 (2026-12-30, 새 PC, b104·CL-208)

사용자 결정 "F88 고침". 모델은 부르지 않았다. 계산기의 검증 한 번은 26차 처음 10초에서 27차 끝 55초가 됐고, 후보와 통합마다, worker가 스스로 돌릴 때마다 그만큼 걸렸다. 기록을 다시 보니 worker에게 말하는 것만으로는 모자랐다: 두 계획 모두 화면 시험 파일을 하나만 허용해서 나눌 수 없었다.

| 전 | 지금 |
|---|---|
| 계획 에이전트는 검증에 걸리는 시간을 모른다 | 지난번 한 번의 시간과 느린 시험을 듣고, 큰 입력의 시험에는 제 파일을 허용하라는 규칙을 받는다 |
| worker는 늘 전체를 돌리고, 느린 시험을 있던 파일에 더한다 | 시간과 느린 시험을 듣고, 바꾼 곳의 시험만 돌리다 보고 직전에 전체를 돌리며, 파일을 나눠 나란히 돌리라는 말을 듣는다. 제 후보가 느리게 했으면 고칠 때 다시 듣는다 |
| 소유자는 느려진 것을 모르고 적용한다 | 최종 패키지에 한 번의 시간, 어느 태스크가 더했는지, 새로 느린 시험과 그 파일이 실린다 |

| 항목 | 결과 |
|---|---|
| 엔진 시험 | 전체 260개를 두 방식으로: 순서대로 259개, 뒤에서 돌리는 방식 257개 통과(2개는 그 방식에서 건너뛰게 된 것). 하나(`TestE2EWhatATaskLeavesReachesTheTaskOfTheFile`)는 두 방식 모두 실패했다: 지시문에 새 단락이 들어가 그 시험이 기대한 다음 제목이 달라졌다. 기대값을 고쳤다. 그 뒤로는 시험만 더하거나 고쳤고(셋을 더해 263개), 전체를 다시 돌리지는 않고 바뀐 시험 11개를 두 방식으로 돌려 모두 통과했다. 엔진 밖의 26개 패키지 통과 |
| AO 시험 | 관리 실행 서비스와 세션 어댑터 통과. 바뀐 코드를 쓰는 나머지 32개 패키지 중 12개에서 94개가 실패했고, 94개 모두 바꾸기 전 코드로 다시 돌려도 실패한다(이 PC의 권한·심볼릭 링크 등). `go vet ./...` 깨끗함 |
| 화면 시험 | typecheck 통과. 전체 9,713개 중 9,496개 통과, 204개 실패(이름이 F87 때와 모두 같고 관리 실행이나 번역의 것은 없다), 13개 건너뜀 |
| 변이 확인 | 83곳을 일부러 망가뜨림. 처음에 일곱을 놓쳤다(계획 규칙 한 줄, 다른 태스크의 후보를 제 것으로 읽음, 느린 시험의 표시 둘, 고치는 Run을 먼저 읽는지 둘, 새 세션에 말하는지). 시험을 채워 모두 잡는다 |
| 기록 다시 보기 | 23~27차의 기록 421개를 엔진의 실제 코드로 되돌려 봄. 소유자가 들었을 말: 24차 0.6 → 11.1초(T01 +10.5), 26차 10.3 → 36.6초(T05 +23.1, T04 +1.9), 27차 41.6 → 55.1초(T03·T04·T05 함께 +7.9, T02 +4.6). 23차와 25차는 말이 없다(25차는 1.8초 늘었다). 27차의 worker는 시작할 때 42~55초를 들었을 것이다. 여기서 둘을 고쳤다: 실패한 후보의 시간을 느려진 것으로 말했고(25차 T04, 두 번), 다시 만든 세 항목의 시간을 마지막 태스크 하나에 떠넘겼다(27차 T05) |
| 진짜 도구의 보고 | 27차에 적용된 계산기의 사본을 그 Run의 검증 설정으로 한 번 돌림(Node, 1,614개 통과, 다른 시험과 함께 돌아 59.5초). 느린 시험 여덟 개가 파일과 함께 남았고, 가장 느린 여섯이 모두 `tests/ui.test.js`에 있다(합 54.7초). 6.151에서 손으로 찾은 것과 같다 |
| 처음부터 만들기 | patch 92개로 처음부터: tree가 `aa7ce86b9c`와 같고, `ao.exe` 빌드, 서비스와 httpd 시험 통과 |
| 하지 않은 것 | 실제 모델과 실제 Run으로는 보지 않았다: 계획 에이전트가 파일을 따로 허용하는지, worker가 시험을 나누는지 모른다. 화면은 시험으로만 봤다. 브랜치 `v0.16.2`에는 옮기지 않았다 |

**한계.** 이미 느린 시험을 빠르게 하지는 않는다: 계산기의 여섯은 그대로다. 시험마다의 시간은 JUnit 보고가 있어야 안다. b104 전의 기록에는 느린 시험의 목록이 없어, 다음 계획은 전체 시간만 듣는다. 결과 branch만 만들고(A3) 소유자가 squash로 합치면 그 Run의 결과를 찾지 못해 더 앞의 시간을 말할 수 있다. 여러 Run에 걸쳐 조금씩(각각 5초나 5분의 1 아래) 느려지는 것은 소유자에게 말하지 않는다. 계획 에이전트와 worker는 그때의 시간을 듣는다.

진척: 값 그대로(결함 고침).

### 6.156 28차 실측: 계산기에 단위 모드와 창 둘을 더하는 Run 하나, F81~F89의 실제 확인 (2026-12-30~31, 새 PC)

계획 요청("계획 요청 보내기"), 계획("승인하고 시작"), 멈춘 태스크의 결정 두 번("이 규칙으로", "규칙 더하기"), 적용("적용 승인")은 그때마다 따로 허락받았다. 도중에 사용자가 개발 방향을 다시 정했고(CL-209), 이 Run은 "28차는 끝까지"에 따라 마쳤다. 준비는 `b12_runbook.md` 39절, 끝난 뒤는 40절이다. 구독의 사용량 숫자는 적지 않는다.

**실행** (`run-plan-e879d8d80d71`, AO는 b104와 CL-208의 엔진)

| 태스크 | worker | 작업 | 리뷰어, 판정 |
|---|---|---|---|
| T01 단위 모드(엔진) | Codex, high | 574초 | Claude, 승인(minor 1) |
| T02 창이 둘일 때 | Claude, high | 733 + 672 + 447 + 729초, 멈춤(408.8분) → 434초, 멈춤(87.2분) → 84초(코드를 바꾸지 않고 이의) | Codex, 고칠 것 다섯 번 → 승인 |
| T03 단위 모드(화면) | Claude, high | 573초 | Codex, 승인(minor 1) |
| T04 설명서 | Claude, medium | 473 + 80초 | Codex, 고칠 것 → 승인 |

| 항목 | 결과 |
|---|---|
| 시간 | 승인 00:50 → 최종 패키지 11:05(614.9분) → 적용 11:10(1초) |
| 나눔 | 누군가 일함 96.3분(처음 작업 39.6, 다시 하는 작업 40.8, 검증 8.2, 리뷰 21.3: 태스크마다의 합이라 나란히 돈 만큼 겹친다), 소유자의 답을 기다림 496.0분(밤 408.8분), 메모리를 기다림 20.6분 |
| 리뷰의 독립 | 열 번 모두 worker와 다른 회사 |
| 결과물 | commit 4개(`c401fc4`), 파일 15개, +2,868/−297. 저장소 시험 1,614 → 1,908개, 있던 것은 하나도 빠지지 않음 |
| 정리 | 작업 트리 넷과 브랜치 넷, 검증용 작업 트리가 지워짐. 지우기 전에 작업 트리의 내용이 통합된 커밋과 같음을 확인함. daemon을 끄고 남은 프로세스 없음 |

**확인** (적용된 폴더에서): 새 정답 329개, 23~27차의 정답 모두(1,024개. 버튼 288,000번을 무작위로 눌러 앞 판과 견준 것도 차이 없음), 저장소 시험 1,908개가 통과했다. 가짜 화면으로 한 확인이다. 실제 브라우저의 창 둘, Edge, Firefox, Safari, 화면 읽기 프로그램은 보지 않았다.

**앞의 고침을 실제 Run에서 봄**

| 고침 | 본 것 |
|---|---|
| F81 | 소유자가 멈춘 태스크를 풀며 적은 규칙이 리뷰어에게 가서, 막던 지적 넷과 둘을 리뷰어가 규칙을 들어 풀었다 |
| F83 | T03과 T04의 지시에 T02에서 정한 답 다섯과 규칙 여섯이 "이미 정해진 것"으로 들어갔고, 둘 다 다시 묻지 않았다 |
| F85 | 계획 에이전트가 스스로 고른 열 가지를 계획의 `owner_decisions`에 적었고, 승인을 묻기 전에 보였다 |
| F86 | T02가 "정할 것"을 적자 2초 안에 알림이 났고 Run은 계속 돌았다 |
| F88 | 계획이 느린 시험에 제 파일을 허용했고(`*-speed.test.js` 셋), Claude worker 셋은 바꾼 곳의 시험을 주로 돌렸다(전체 9번, 파일을 고른 것 27번. 27차는 전체를 90번쯤). 검증 한 번은 시험이 294개 늘었는데도 52.3초에서 54.1초다. 전부터 있던 느린 여섯은 그대로다 |
| F89 | 정할 것이 열린 채 daemon을 껐다 켜도 같은 알림이 그대로 있고 겹치지 않았다 |
| 해당하는 일이 없던 것 | F82, F84, F87, F75, F79 |

**찾은 것**

1. **F90. daemon을 껐다 켜면 끝나지 않은 worker가 멈춘 채 남는다.** 02:02에 F89를 보려고 내가 껐다 켰다. 아침에 T02를 풀자 엔진이 멈춘 세션에 그대로 보냈고, "implementing step failed"로 다시 멈췄다. 까닭(`no live chat controller for session`)은 화면의 글에 없고 `retry`만 하면 되풀이된다. 이번에는 `POST /api/v1/sessions/<id>/resume-agent`로 세션을 살린 뒤 풀었다. 드라이버의 `stop`은 세션의 프로세스까지 트리째 끝내므로 PC를 다시 켠 때와 같다. 세션의 프로세스가 살아남는 재시작은 보지 않았다.
2. **F91. 리뷰가 드문 경우를 계속 찾아 수정이 끝나지 않는다.** T02는 여섯 번 판정받았다. 미리 만든 내 정답은 첫 후보에서 이미 모두 통과했다. 넷째와 다섯째 판정이 막은 여섯(F13~F18)은 모두 저장소에 자리가 거의 없을 때의 일이고, 그 가운데 넷은 worker가 이미 "소유자가 정할 것"으로 적은 것과 같은 일이었다. 처음 후보 뒤로 다시 하는 작업, 검증, 리뷰가 53분쯤이다. 소유자가 정해야 할 것을 리뷰어가 막으면, 답이 오기 전에 고칠 기회를 다 쓴다.
3. **F92. 끝난 worker가 메모리를 놓지 않고, 검증이 메모리를 기다리는 것을 알리지 않는다.** 일을 마친 Claude 세션 셋이 하나에 약 410 MB(드라이버, 실행기, CLI, 도구 서버)를 쥐고 있었다. 사용자의 다른 프로그램이 9 GB를 쓰는 동안 T04의 검증이 20.6분 기다렸고, 모자란 것은 약 1 GB였다. 기다림은 `status`에 보이지만 알림은 없다. runbook 17절의 F17(끝난 세션을 언제 끝낼지 정하지 않음)과 이어진다.
4. **F93. 정할 것의 알림이 첫 하나만 말한다.** 여럿이면 나머지 수를 알 수 없고, 목록이 바뀌어도 그대로이며, 멈춤의 알림은 까닭을 말하지 않는다.

**내가 틀리거나 늦은 것.** 재시작이 worker를 멈춘 것을 아침까지 몰랐다. 지켜보는 스크립트가 "고칠 기회를 다 씀"으로 멈춘 것을 알아보지 못해 18분 늦었다(고침). F18을 재현하는 첫 시험이 틀려 다시 썼다. 계산기의 드문 경우를 AO를 확인하는 데 필요한 것보다 깊이 팠다: 사용자의 지적이다(CL-209).

진척: B09 99 → 97(F90: 재시작 뒤 이어 가기가 되지 않음을 실제로 봄). P0 96.59 → 96.41%. 수용 시험은 그대로다(AT15가 요구하는 예산과 근거는 재시작 뒤에도 같았다).

### 6.157 v0.16.2에 `main`의 b101~b104를 옮기고 쓰던 데이터의 사본을 엶 (2026-12-31, 새 PC, 브랜치 `v0.16.2-b104`)

사용자 결정 "push하고 v0.16.2 옮기기"(CL-209의 1단계). 구독은 쓰지 않았다. 브랜치 `v0.16.2-b104`는 `origin/v0.16.2`에 `main`(`366fdcf`)을 합친 것이다. 엔진은 `main`과 같다.

**바꾼 것.** F86, F89, F87, F88의 AO 쪽 변경을 p10~p13으로 더했다(`upstream/patches-v0.16.2`).

| patch | v0.16.2에 맞춘 것 |
|---|---|
| p10 (b101, F86) | 화면 규칙(글자 크기 이름, 손 모양 커서 없음). 알림의 본문은 v0.16.2에 이미 있는 칸을 쓴다. 새 글 10개는 러시아어와 터키어 화면에서도 영어다 |
| p11 (b102, F89) | 세션 쪽에서 알림을 닫는 길이 v0.16.2에서 바뀌었다(세션이 아직 답을 기다리면 닫기를 미룬다). 관리 실행의 알림은 이 길에서 빼고 그 결정이 끝날 때 닫는다. 세션이 기다리는 동안에도 닫히는지 보는 시험을 더했다. sqlc가 이 PC에 없어 생성 파일은 손으로 맞췄고, 질의 24개가 원본 SQL과 같은지 스크립트로 견줬다 |
| p12 (b103, F87), p13 (b104, F88) | 그대로 맞았다 |

| 확인 | 결과 |
|---|---|
| 처음부터 만들기 | 깨끗한 `d3eb90a81d`에 patch 13개: tree `b9b4e269aa10…`가 작업 트리와 같음. `package_check.sh` 통과(빌드, vet, 관리 실행 서비스와 httpd 시험) |
| backend | 바뀐 패키지와 그것을 쓰는 큰 패키지를 돌림: 통과하거나, 실패한 시험이 옮기기 전의 트리에서도 실패함(`domain` 2, `sqlite` 1, `httpd/controllers` 5, `daemon` 6, `service/session`·`service/chat`·`telemetry`의 19개 가운데 18). 남은 하나는 다시 돌리면 두 트리에서 모두 통과 |
| 빠진 줄 | p10~p13이 더한 줄을 b101~b104의 것과 견줌: 다른 곳은 위 표의 맞춘 것과 오류 형식(`errors.Errorf`)뿐 |
| 일부러 망가뜨리기 | 알림의 저장, 닫기, 본문 다섯 곳: 모두 시험이 잡음 |
| API 문서 | 다시 만들어도 `openapi.yaml`과 `schema.ts`가 커밋과 같음 |
| 화면 | 타입 검사 통과. 전체 22,832개 가운데 331개가 실패했고 모두 12-29의 회귀에서도 실패한 것이다(6.149). 파일 하나(`annotate-preload.test.ts`, 46개)는 읽히지 않았다: 작업 트리의 `node_modules`를 링크로 이어 vite가 글꼴을 막은 것이고, 링크가 아닌 트리(p09까지)에서는 세 번 모두 통과한다. 옮긴 patch는 이 파일을 건드리지 않는다 |

**쓰던 데이터의 사본(처음으로 실제 데이터로).** `v0162_db_check_windows.cmd`로 27차(`.ao-t27`, Run 1개, 세션 9개)와 28차(`.ao-t28`, Run 2개, 세션 4개)의 사본을 새 daemon으로 열고, b104의 옛 daemon과 답을 견줬다. **둘 다 PASS.**

- Run의 목록, 상세, 계획, 증거가 두 daemon에서 같다. 원장(`managedrun_*`)은 한 줄도 바뀌지 않았다. 두 번째로 켜도 같다. 여는 데 2.2초와 2.3초. 원래 폴더의 파일은 그대로다(1,287개, 1,595개).
- 스크립트가 사람에게 보라고 한 차이: `sessions.revision`(전 세션), `awake_state`, 27차의 `agent_model_catalog` 1줄, `conversation_activities.detail_json`(4줄과 3줄). 마지막 것은 AO의 migration `20261103094403671`(Claude의 할 일 목록에 "여러 turn에 걸침" 표시를 더함)이다: 그 SQL만 사본에 돌려도 똑같이 4줄과 3줄이 바뀐다. 나머지 셋은 원인을 따로 확인하지 않았다.

**한계.** 엔진 시험은 다시 돌리지 않았다(엔진이 `main`과 같고 거기서 b104까지 통과함, 6.155). Windows 전체 회귀(2시간 34분, 6.149)를 이 patch들로 다시 돌리지는 않았고, 위의 확인으로 갈음했다. 포장과 실제 Run은 아직이다.

진척: 값 그대로(기준 이동).

### 6.158 v0.16.2 앱을 포장하고 설치하지 않은 채 띄움, F94 고침 (2026-12-31, 새 PC, 브랜치 `v0.16.2-b104`)

사용자 결정 "push하고 포장". 구독은 쓰지 않았고 앱을 설치하지 않았다. 절차는 `b12_runbook.md` 23절.

**포장**

| 항목 | 결과 |
|---|---|
| 자리 | 포장은 `better-sqlite3`를 의존성 폴더 안에서 다시 컴파일한다. 회귀용 폴더가 바뀌지 않게 AO 작업 트리와 의존성의 사본을 따로 만들었다(`%TEMP%\ao-pack-v0162`) |
| 받은 것 | Node.js 22.23.5(nodejs.org), agent-browser 0.45.0(github.com/vercel-labs)과 그 라이선스 글 셋(unpkg.com, 합쳐 31 KB), ACP 런타임의 npm 패키지 107개(registry.npmjs.org). 가장 큰 패키지(`claude-agent-sdk-win32-x64`, 약 154 MB)는 스크립트가 빼고 받아, 미리 말한 약 220 MB보다 적다 |
| 첫 시도 | 실패(2분 45초): `Failed to locate module "@aoagents/product-ui"`. 회귀 스크립트로 깐 의존성에 AO 자기 패키지로 가는 링크가 없었다(까닭은 확인하지 않음. 시험은 별칭으로 읽어 이 링크를 쓰지 않는다). `frontend\node_modules\@aoagents\product-ui`를 `packages\product-ui`로 잇는 junction을 만들어 풀었다 |
| 둘째 시도 | 통과, 5분 1초. `out/AgentO-win32-x64/agento.exe`(폴더 767 MB), `out/make/AgentO Setup 0.16.0.exe`(227,009,236바이트, 서명 없음). 이름과 회사는 AgentO, 업데이트 채널 파일 없음 |

**F94(포장하며 봄, 고침 p14).** 포장한 AgentO가 시작할 때마다 원본 저장소의 `desktop-version-floor.json`을 읽었다. 원본이 그 최소 버전을 올리면 AgentO에도 "더 지원하지 않는다"는 창이 뜨고 앱이 꺼지며, 원본의 설치 파일로 이끈다. v0.14.7에도 있던 것이다(CL-148에서 업데이트 채널을 끌 때 빠짐). 업데이트 채널이 없는 앱은 이것을 묻지 않게 했다. 시험 하나를 더했고, 고침을 빼면 그 시험이 실패한다. `main`의 v0.14.7용 patch에는 넣지 않았다.

**띄워 봄(따로 만든 홈 폴더 둘, 포트 3021)**

| 확인 | 결과 |
|---|---|
| 28차 데이터의 사본 | 앱과 daemon이 뜨고(daemon 준비 1.8초), 관리 실행 화면에 Run 둘(적용됨, 취소됨)과 상세가 보임: 태스크 넷, 고른 까닭, worker가 남긴 것, 소유자가 정한 것, 계획 그래프, 정리 결과. 원래 폴더의 `data`와 `repo`는 그대로 |
| 견본 저장소의 새 Run | API로 만든 Run이 승인 대기로 보임. 증명 없는 `cancel`은 403 `MANAGED_RUN_OWNER_REQUIRED`, 화면의 "Cancel run"은 증명이 붙어 200, Run은 `cancelled`. 대상 저장소는 그대로 |
| 새는 것 | 홈 폴더의 파일 427개에 키, 토큰, 증명이 없음(키 파일 자신 제외) |
| 닫기 | 창의 닫기 단추는 창만 닫는다: 앱과 daemon은 트레이에 남는다(v0.14.7 앱으로 한 6.117에서는 앱을 닫으니 daemon도 끝났다). 종료하면 1초 안에 둘 다 끝남(종료 코드 0) |
| 바깥 연결(첫 35초) | daemon: GitHub(가격표). 앱: Google(Chromium의 한국어 맞춤법 사전), `api.aoagents.dev`(원본 클라우드). 뒤의 것은 코드에서 로그인 없이 부를 수 있는 것이 공개 안내 둘(`/public/plans`, `/public/free-cloud`)뿐이고 토큰을 보내지 않는다. 어느 쪽을 불렀는지는 기록하지 않았다. 통계 전송은 코드의 키가 비어 있어 나가지 않는다 |
| 처음부터 다시 만들기 | 깨끗한 `d3eb90a81d`에 patch 14개: tree `4e57ff824993…`가 작업 트리와 같음. `package_check.sh` 통과(빌드, vet, 관리 실행 서비스와 httpd 시험) |

**F95(열림).** 앱 안에 원본의 것이 남아 있다: 왼쪽 위의 이름이 "Orchestrator"이고, 원본 클라우드의 로그인과 안내, "Star Us"가 보인다. 버전도 원본의 `package.json`을 따라 0.16.0으로만 나와(원본의 v0.16.2도 같다) AgentO를 다시 만들어도 번호가 같다. 설치 파일(순서 6) 전에 정한다.

**한계.** 띄워 볼 때 Codex와 Claude를 앱에서 보이지 않게 했다: 실제 worker가 도는 것은 아직 보지 않았다. 설치 파일은 만들기만 했다. 제 도구로 화면 안에서 `window.close()`를 부르면 종료 중에 예외 창이 떠 앱이 멈춘다: 사용자의 닫기 단추로는 나지 않는다.

진척: 값 그대로(기준 이동).
