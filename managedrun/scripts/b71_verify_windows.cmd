@echo off
rem B58-B71 on top of B57: activities, the change stream, plan and host wait
rem streams, validations side by side in a run, the work tree lock, the plan
rem agent's new versions for a running run, answers that revise the request,
rem worker requests waiting for an answer, apply as the result branch only,
rem the resource a capacity wait waits for, the remote grant on AO's own
rem session routes and counts, and the fork's app identity (evaluation_plan
rem 6.75-6.92). Added here: the full suites of the session service (two known
rem Windows failures, checked at the base commit like the others) and the
rem terminal manager, the screen's stream and plan version hooks, the i18n
rem tests, the app variant tests, and the engine a third time with three
rem validations at once in a run (MANAGEDRUN_RUN_VALIDATIONS=3).
rem Since 2026-12-19 the known failures are checked one by one, in this tree
rem and at the base commit. Some of them fail only part of the time on this
rem PC, at the base commit as well (evaluation_plan 6.93), so each runs five
rem times in each tree. A test that fails here must fail at least once at the
rem base commit, which gets 95 more runs when its first five pass; a test that
rem passes in both trees is not broken by the change either (6.94).
rem B55-B57 on top of B54: validations and reviews in the background of the
rem controller (the service turns both on) and the host wait tests that read
rem the host status until it lists the waiter. The engine package runs a
rem second time with validations and reviews in the background, as the daemon
rem runs it (MANAGEDRUN_ASYNC_CHECKS=1; evaluation_plan 6.71-6.74).
rem B37-B54 and the engine changes of 2026-12-10 on top of B36: moved target
rem rebuild, plan migration and withdraw, worker boundary notes, guidance
rem re-pin, decision notices, cleanup of branches and validation work trees,
rem guidance digest in the final package and in the review brief, the Windows
rem cancel/job order and the leftovers of a validation that did not end
rem (evaluation_plan 6.42-6.69). The managed run screen is checked too: type
rem check and the tests of the screen, the notices and the sidebar.
rem The engine tests run from the AO checkout's copy of the module, where an
rem earlier full run had its test binary refused (evaluation_plan 6.19, 6.35).
rem B29-B36 on top of B24: run diff and evidence views, guidance snapshot,
rem baseline before the plan approval, void review retry, settled disputes,
rem effects cut off by a stopping daemon, target queue, unmanaged activity,
rem apply recheck after a restart, lost receipts, and the remote contract
rem through the real authenticated listener (evaluation_plan 6.23-6.32).
rem B20-B24 (managed run screen, managed worker role, remote contract, plan
rem document route) on top of B19. A full AO suite that fails is run once more
rem before it counts: three earlier runs each failed in a different AO test
rem that passed alone (evaluation_plan 6.13, 6.14, 6.16).
rem B19 (cleanup of a finished run's work trees, host gate tuning after the 7th
rem B12 run) on top of B18 (plan agent) and B17: the same full regression as b16_verify_windows.cmd on the PC's AO
rem checkout (B01, B15a, B15b, B16, B12 prep and F14 in it), plus what B17
rem added: the host gate of the managed run service (host-wide worker and
rem validation limits, memory gate, order across runs, host status route),
rem the engine's gate points and the hostcap memory probe (it reads this PC).
rem The full suites of the touched AO packages run too. AO's own suite has
rem tests that fail on Windows before any change: nine in the session manager
rem and domain (b15a_verify_windows.cmd), and nine in the Chat service, HTTP
rem and daemon packages (found 2026-11-12). They are skipped in the checkout
rem and run at the base commit in a temporary work tree under %TEMP%, where
rem each must fail too, or pass in both trees. Two session manager tests depend on timing and fail
rem only under load on a slow PC, at the base commit as well; they run alone,
rem up to three times. Never pushes.
rem Log: b71_verify_windows.log next to this file.
setlocal EnableExtensions
set "HERE=%~dp0"
for %%I in ("%HERE%..") do set "MR=%%~fI"
for %%I in ("%HERE%..\..") do set "AGENTO=%%~fI"
set "AO=%AGENTO%\upstream\agent-orchestrator"
set "LOG=%HERE%b71_verify_windows.log"
set "GOTOOLCHAIN=auto"
set "T=-count=1 -timeout 90m"
set "SM_KNOWN=^(TestSpawnAsyncChat_PublishesStartChecklist|TestChatStartsPassTheAOToolServerWithOnlyDaemonCoordinates|TestInterfaceTransitionReservedTranscriptRequiresUntouchedTerminal|TestSpawn_DefaultsBranchUnderDevNamespaceForDevDataDir|TestSpawnAndRestore_PrependsResolvedBinaryAndNodeDirsToRuntimePATH|TestSpawn_DoesNotAddNodeRuntimeForNativeBinary|TestSend_NoEnterNudgeAfterTheOperatorTypes)$"
set "SM_TIMING=^(TestInterfaceTransitionNativeHistoryOwnership|TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery)$"
set "CHAT_KNOWN=^(TestHandoffHistoryFilesPointAtAgentsAOHasNoAnswersFor|TestHandoffHistoryFilesSkipChatsOlderThanTheSession|TestRecordReportedArtifactSkipsWhatItCannotShow|TestSaveRenderAsArtifactWritesTheServedPage)$"
set "HTTP_KNOWN=^(TestListDirsRejectsRelativeAndMissingPaths|TestBridgeStatusConcurrentSecurePairing|TestArtifactFileRouteServesOnlyRegularFilesInsideTheDirectory|TestProjectsAPI_Clone)$"
set "DAEMON_KNOWN=^(TestStabilizeWorkingDirectoryChdirsToDataDir)$"
set "AO_SHA=e16e6f002213131036762c7e045580ae6d69a99e"
set "BASEWT=%TEMP%\ao-b71-base"
set "KN=5"
set "KN4=95"
set "DOM_KNOWN=^(TestBuildHandoffNoteStaysUnderTheCapAndKeepsTheLatestTurn|TestHandoffNoteKeepsArtifactsWithinTheByteCap)$"
set "SESS_KNOWN=^(TestWorkspaceLocationReportsUnreadableWorkspace|TestWorkspaceFileRevisionLiveReadAvoidsGitAndChecksRevision)$"
set FAILS=0
echo [b71 verify] %DATE% %TIME% > "%LOG%"
if not "%GIT_CONFIG_COUNT%"=="" (echo GIT_CONFIG_COUNT was already set in this window; run from a new cmd window >> "%LOG%" & goto :fail)
if not exist "%AO%\backend\internal\service\managedrun\hostgate.go" (echo B17 sources are not in %AO% >> "%LOG%" & goto :fail)

echo --- managedrun into the AO checkout >> "%LOG%"
robocopy "%MR%" "%AO%\managedrun" /MIR /XF *.log /NFL /NDL /NJH /NJS /NP >> "%LOG%" 2>&1
if errorlevel 8 goto :fail
git -C "%AO%" status --short >> "%LOG%" 2>&1

pushd "%AO%\backend" || goto :fail
go version >> "%LOG%" 2>&1 || goto :failpop
echo --- build and vet >> "%LOG%"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build"
set "GOWORK=off"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build without go.work, as the Docker build"
set "GOWORK="
go vet ./internal/adapters/managedrunsession/... ./internal/session_manager/... ./internal/service/chat/... ./internal/service/managedrun/... ./internal/domain/... ./internal/httpd/... ./internal/daemon/... ./internal/service/session/... ./internal/terminal/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "go vet adapter, session manager, chat, managed run service, domain, HTTP, daemon, session service, terminal"
echo --- B21 B23 B24 tests >> "%LOG%"
if not exist "%AO%\backend\internal\service\managedrun\remote.go" (echo B23 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestRemote|TestChangesSince" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "remote contract in the service: off by default, project scope, no remote approval, grant read per request, reconnect"
go test %T% -v -run "TestManagedRunRemoteContractThroughHTTP|TestManagedRunReconnectAndRemoteRoutes|TestManagedRunsRoutes|TestManagedRunPlanRoutes" ./internal/httpd/controllers/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "remote contract through HTTP into the real service, reconnect, remote status and plan document routes"
go test %T% -v -run "TestBuildSystemPromptForManagedRunWorkers" ./internal/session_manager/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run worker role: no ao report, PR or review workflow in the standing prompt"
go test %T% -v ./internal/service/report/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "reports: a managed run session is refused"
echo --- B29-B36 tests >> "%LOG%"
if not exist "%AO%\backend\internal\service\managedrun\evidence.go" (echo B30 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestEvidence|TestBaselineIsInTheEvidence|TestGuidance|TestProjectConfigGuidance|TestRunPinsTheProjectGuidance|TestQueuedRun|TestUnmanaged|TestHostGateCountsOpenTurnsRightAfterARestart" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "evidence, guidance snapshot, baseline before approval, target queue, unmanaged activity, host gate after a restart"
go test %T% -v -run "TestManagedRunRemoteContractThroughTheRealLANListener" ./internal/httpd/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "remote contract through the real authenticated listener: no credential, scope, no approval, grant taken back, password rotation"
echo --- B37-B54 tests >> "%LOG%"
if not exist "%AO%\backend\internal\service\managedrun\migration_test.go" (echo B44 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestApplyRefusedForAMovedTargetRebuildsTheRun|TestServicePlanMigration|TestServiceWithdrawPlanVersion|TestUnmanagedSinceListsWhatUnconfinedWorkersWereAllowed|TestConfinedHarness|TestWorkerApprovals" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "service: moved target rebuilds the run, plan migration and withdraw, what unconfined workers were allowed"
go test %T% -v -run "TestAttemptOfRequest|TestManagedRunSessionApprovalsReadsAnsweredRequestsFromTheStore" ./internal/adapters/managedrunsession/... ./internal/daemon/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "worker boundary: the attempt of a request, answered approvals read from the store"
echo --- B55-B57 tests >> "%LOG%"
if not exist "%AO%\backend\internal\service\managedrun\async_reviews_test.go" (echo B57 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestServiceAnswersCommandsWhileAValidationRuns|TestServiceAnswersCommandsWhileAReviewRuns|TestServiceWaitsForHostMemory|TestHostWorkerLimitAcrossProjects" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "service: a command is answered while a validation or a review runs, host waits in the host status"
echo --- B58-B70 tests >> "%LOG%"
if not exist "%AO%\backend\internal\httpd\managed_session_remote.go" (echo B69 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestManagedRunSessionsKeepToTheRemoteGrant" ./internal/httpd/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "AO's own session routes, lists, counts, search, notifications, shells, events and terminals keep to the remote grant"
go test %T% -v -run "TestRemoteSession" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "service: a managed session follows the remote grant"
go test %T% -v -run "TestListPageHidesBeforePagingAndCounting" ./internal/service/session/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "session list hides before paging and counting"
echo --- B19 tests >> "%LOG%"
if not exist "%AO%\backend\internal\adapters\managedrunsession\remove_test.go" (echo B19 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestRemoveEndsTheSessionAndItsWorkTree" ./internal/adapters/managedrunsession/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "cleanup adapter: ends the session and removes its work tree, repeat, kept directory"
go test %T% -v -run "TestServiceRunsFromCreateToApplied|TestServiceRunsOnSQLiteLedger|TestHostGateSettle" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "cleanup command in the service on both ledgers, a finished validation frees its memory"
echo --- B18 tests >> "%LOG%"
if not exist "%AO%\backend\internal\service\managedrun\planning.go" (echo B18 sources are not in %AO% >> "%LOG%" & goto :fail)
go test %T% -v -run "TestServicePlan|TestPlanSettings" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "plan agent service: request to run, repair, questions, revision, failures, settings"
go test %T% -v -run "TestManagedRunPlanRoutes|TestManagedRunsNotImplementedWithoutService" ./internal/httpd/controllers/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "plan request routes: loopback-only start and answer, LAN read"
echo --- B17 tests >> "%LOG%"
go test %T% -v -run "TestHost|TestServiceWaitsForHostMemory" ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "host gate: workers across runs, validation slot, memory, settle, unknown memory, observed runs, order, resume, settings, service wait"
echo --- B16 tests >> "%LOG%"
go test %T% -v ./internal/service/managedrun/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run service: create to applied (memory and SQLite ledger), restart, notifications, settings"
go test %T% -v -run "ManagedRuns|RouteSpecParity|MatchesEmbedded" ./internal/httpd/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run routes, LAN refusal, route and spec parity, generated spec"
echo --- B15b tests >> "%LOG%"
go test %T% -v ./internal/adapters/managedrunsession/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run session adapter: rotation, wrappers, engine on AO sessions"
go test %T% -v -run "ManagedRun|EnvOverlay" ./internal/session_manager/... ./internal/lifecycle/... ./internal/service/chat/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "single prompter in the session manager and the Chat service"
go test %T% -v -run "ManagedRunInput" ./internal/httpd/envelope/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run input is a 409 MANAGED_RUN_SESSION"
echo --- full suites of the touched packages >> "%LOG%"
go test %T% ./internal/lifecycle/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "all lifecycle tests"
rem The timing tests first, on a quiet machine: right after the full session
rem manager suite its background cleanups load the PC for about a minute.
call :timing
call :suite "session manager tests except the known Windows failures and the timing tests" "%SM_KNOWN%|%SM_TIMING%" ./internal/session_manager/...
call :suite "Chat service tests except the known Windows failures" "%CHAT_KNOWN%" ./internal/service/chat/...
call :suite "domain tests except the known Windows failures" "%DOM_KNOWN%" ./internal/domain/...
call :suite "HTTP tests except the known Windows failures" "%HTTP_KNOWN%" ./internal/httpd/...
call :suite "daemon tests except the known Windows failure" "%DAEMON_KNOWN%" ./internal/daemon/...
go test %T% ./internal/storage/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "all storage tests, B01"
call :suite "session service tests except the known Windows failures" "%SESS_KNOWN%" ./internal/service/session/...
go test %T% ./internal/terminal/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "all terminal manager tests"
popd

echo --- managed run screen >> "%LOG%"
pushd "%AO%\frontend" || goto :fail
call npm run typecheck >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "frontend type check"
call npx vitest run --config vite.renderer.config.ts src/renderer/components/ManagedRunsView.test.tsx src/renderer/components/ManagedRunNoticeRuntime.test.tsx src/renderer/components/Sidebar.test.tsx src/renderer/lib/managed-run-notices.test.ts src/renderer/test/shell-new-session-shortcut.test.tsx src/renderer/hooks/useManagedRunEvents.test.tsx src/renderer/hooks/useManagedRuns.plan-version.test.ts src/renderer/i18n/instance.test.ts src/renderer/i18n/renderer-coverage.test.ts >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run screen, run notices, sidebar count, shell shortcut, change stream and plan version hooks, i18n"
call npx vitest run --config vite.renderer.config.ts src/shared/app-variant.test.ts src/shared/daemon-launch.test.ts makers/maker-nsis.test.ts >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "app variant: the fork's identity apart from upstream, daemon start folder, installer company name"
rem These files have tests that fail on Windows before any change (POSIX
rem paths, symlinks, macOS paths; evaluation_plan 6.92): only the variant
rem tests run here.
call npx vitest run --config vite.renderer.config.ts src/main/cloud-auth.test.ts src/main/telemetry-policy-file.test.ts -t "AgentO fork" >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "the fork's sign-in and daemon data folders, no ao-app claim"
call npx vitest run --config vite.renderer.config.ts forge.config.test.ts -t "the app variant a build carries" >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "packaging config of both variants: names, app id, company name, no update feed or release publisher for the fork"
popd

echo --- the known Windows failures at the base commit %AO_SHA% >> "%LOG%"
if exist "%BASEWT%" git -C "%AO%" worktree remove --force "%BASEWT%" >> "%LOG%" 2>&1
git -C "%AO%" worktree add --detach "%BASEWT%" %AO_SHA% >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "temporary work tree at the base commit"
if not exist "%BASEWT%\backend" goto :nobase
call :atboth "%SM_KNOWN%" ./internal/session_manager/ sm "the 7 known session manager failures fail at the base commit too, or pass in both trees"
call :atboth "%DOM_KNOWN%" ./internal/domain/ dom "the 2 known domain failures fail at the base commit too, or pass in both trees"
call :atboth "%CHAT_KNOWN%" ./internal/service/chat/ chat "the 4 known Chat service failures fail at the base commit too, or pass in both trees"
call :atboth "%HTTP_KNOWN%" ./internal/httpd/controllers/ http "the 4 known HTTP failures fail at the base commit too, or pass in both trees"
call :atboth "%DAEMON_KNOWN%" ./internal/daemon/ daemon "the known daemon failure fails at the base commit too, or passes in both trees"
call :atboth "%SESS_KNOWN%" ./internal/service/session/ sess "the 2 known session service failures fail at the base commit too, or pass in both trees"
git -C "%AO%" worktree remove --force "%BASEWT%" >> "%LOG%" 2>&1
:nobase

echo --- managedrun >> "%LOG%"
pushd "%AO%\managedrun" || goto :fail
gofmt -l . >> "%LOG%" 2>&1
go vet ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun go vet"
go test %T% -v ./guidance >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "guidance snapshot: per-document hash, one digest, size budget, changed documents"
go test %T% -v -run "TestE2EGuidance|TestCreateRunNeedsReadableGuidance|TestE2EBaseline|TestE2ENoBaseline|TestE2EQueued|Unmanaged|TestE2ECommitOnTheTarget|TestE2EStopping|TestE2EWorkTreeFailure|TestE2EVoidReview|TestE2EReviewerTamper|TestE2ESettledDispute|TestE2EApply|LostReceipt" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine: guidance pin and notice, baseline before approval, queue, unmanaged activity, stopping daemon, void review, settled dispute, apply recheck and fault, lost receipt"
go test %T% -v -run "TestCarrySettled" ./review >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "review: a settled dispute stays settled"
go test %T% -v -run "TestCleanup" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine cleanup: saved work trees removed, unsaved kept or preserved, cancelled run, busy session"
go test %T% -v ./planner >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "planner: request checks, deterministic brief, proposal parser, plan assembly"
go test %T% -v -run "TestDraftPlan" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine draft plan: approvable run, repair, attempt limit, owner values, questions and revision, failures"
go test %T% -v -run "TestPlannerRunsHeadless" ./clireview >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "headless CLI planner"
go test %T% -v ./hostcap >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "hostcap: GlobalMemoryStatusEx reads this PC, meminfo parsing, fixed probe"
go test %T% -v -run "TestHostGate|TestHostWaits" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine host gate points: baseline, starts, reviews, resume, run-limit waits"
go test %T% -v -run "TestE2ERotation|TestE2EPollingWorker|TestE2EConfigAddedDuringOpenTurn|TestParseResult|TestRenderBrief|TestReview|TestDefaultCommands" ./engine ./review ./clireview >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun turn polling, open-turn git guard, rotation port, review brief and result, headless CLI reviewer"
go test %T% -v -run "TestE2EPlanMigration|TestPlanMigration|TestE2ERebase|TestE2EGuidanceRepin|TestGuidanceRepin|TestE2EIntegrationConflict|TestE2EConflict|TestE2EReworkConflict" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine: plan migration, rebuild on a moved target, guidance re-pin, integration conflict worker"
go test %T% -v -run "TestCleanupRemovesWhatADeadValidationLeft|TestNextValidationRemovesWhatADeadOneLeft" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine: what a validation that did not end left behind is removed"
go test %T% -v ./validate >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "validate: timeout ends the tree, cancel waits for the job, leftovers by run"
go test %T% -v -run "TestAsyncCheck|TestAsyncReview" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine: validations and reviews in the background, one at a time in a run, stopped with the run or the host"
go test %T% ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun all tests"
set "MANAGEDRUN_ASYNC_CHECKS=1"
go test %T% ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine all tests with validations and reviews in the background, as the daemon"
set "MANAGEDRUN_RUN_VALIDATIONS=3"
go test %T% ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "engine all tests in the background with three validations at once in a run"
set "MANAGEDRUN_RUN_VALIDATIONS="
set "MANAGEDRUN_ASYNC_CHECKS="
popd

echo --- summary: %FAILS% failed >> "%LOG%"
findstr /b /l /c:"[OK]" /c:"[FAIL" "%LOG%"
if not "%FAILS%"=="0" goto :fail
echo PASS >> "%LOG%"
echo PASS - log: %LOG%
exit /b 0

:timing
rem Timing tests: alone, up to three attempts; one pass is enough.
set "TRY=1"
:timingloop
go test %T% -v -run "%SM_TIMING%" ./internal/session_manager/ >> "%LOG%" 2>&1
if not errorlevel 1 goto :timingok
if %TRY% GEQ 3 goto :timingfail
set /a TRY+=1
goto :timingloop
:timingok
>> "%LOG%" echo [OK] the 2 timing tests of the session manager, run alone (attempt %TRY%)
exit /b 0
:timingfail
set /a FAILS+=1
>> "%LOG%" echo [FAIL] the 2 timing tests of the session manager failed three times run alone
exit /b 0

:atboth
rem %1 pattern, %2 package, %3 log tag, %4 label. Each known test runs %KN%
rem times in this tree and %KN% times at the base commit. A test that fails
rem here and never at the base commit counts against the change, and so does
rem a test that did not run in one of the trees.
set "NAMES=%~1"
set "NAMES=%NAMES:^=%"
set "NAMES=%NAMES:(=%"
set "NAMES=%NAMES:)=%"
set "NAMES=%NAMES:$=%"
set "NAMES=%NAMES:|= %"
pushd "%AO%\backend"
go test -count=%KN% -timeout 30m -v -run %1 %2 > "%HERE%b71_here_%~3.log" 2>&1
popd
pushd "%BASEWT%\backend"
go test -count=%KN% -timeout 30m -v -run %1 %2 > "%HERE%b71_base_%~3.log" 2>&1
popd
type "%HERE%b71_here_%~3.log" >> "%LOG%"
type "%HERE%b71_base_%~3.log" >> "%LOG%"
set "BAD=0"
for %%T in (%NAMES%) do call :atbothone %%T %2 %~3
if not "%BAD%"=="0" goto :atbothfail
>> "%LOG%" echo [OK] %~4
exit /b 0
:atbothfail
set /a FAILS+=1
>> "%LOG%" echo [FAIL %BAD% of them] %~4
exit /b 0

:atbothone
rem %1 test, %2 package, %3 log tag.
call :countrun "--- FAIL: %1 (" "%HERE%b71_here_%3.log" HF
call :countrun "--- PASS: %1 (" "%HERE%b71_here_%3.log" HP
call :countrun "--- FAIL: %1 (" "%HERE%b71_base_%3.log" BF
call :countrun "--- PASS: %1 (" "%HERE%b71_base_%3.log" BP
set /a HN=HF+HP
set /a BN=BF+BP
if "%HN%"=="0" goto :atbothmissing
if "%BN%"=="0" goto :atbothmissing
if not "%BF%"=="0" goto :atbothpre
if "%HF%"=="0" goto :atbothpass
rem It failed here and passed its first runs at the base commit: more runs
rem there before it counts against the change.
pushd "%BASEWT%\backend"
go test -count=%KN4% -timeout 30m -v -run "^%1$" %2 > "%HERE%b71_base_%3_more.log" 2>&1
popd
type "%HERE%b71_base_%3_more.log" >> "%LOG%"
call :countrun "--- FAIL: %1 (" "%HERE%b71_base_%3_more.log" BF2
call :countrun "--- PASS: %1 (" "%HERE%b71_base_%3_more.log" BP2
set /a BF+=BF2
set /a BN+=BF2+BP2
if not "%BF2%"=="0" goto :atbothpre
set /a BAD+=1
>> "%LOG%" echo [fails only here] %1: %HF% of %HN% runs failed here, none of %BN% at the base commit
exit /b 0
:atbothpre
>> "%LOG%" echo [fails at the base commit too] %1: %HF% of %HN% runs failed here, %BF% of %BN% at the base commit
exit /b 0
:atbothpass
>> "%LOG%" echo [passes in both trees] %1: %HP% of %HN% runs passed here, %BP% of %BN% at the base commit
exit /b 0
:atbothmissing
set /a BAD+=1
>> "%LOG%" echo [did not run] %1: %HN% runs here, %BN% at the base commit
exit /b 0

:countrun
rem %1 line start, %2 file, %3 variable: how many lines of %2 start with %1.
rem Windows find by its path: started from Git Bash, PATH has GNU find first,
rem and "find /c" then walks the whole C: drive.
set "%3=0"
for /f %%N in ('findstr /b /l /c:%1 %2 ^| %SystemRoot%\System32\find.exe /c /v ""') do set "%3=%%N"
exit /b 0

:suite
rem %1 label, %2 skip pattern, %3 package. A full AO suite that fails is run
rem once more; both results are in the log.
go test %T% -skip %2 %3 >> "%LOG%" 2>&1
if not errorlevel 1 goto :suiteok
>> "%LOG%" echo [RETRY] %~1
go test %T% -skip %2 %3 >> "%LOG%" 2>&1
if not errorlevel 1 goto :suiteok2
set /a FAILS+=1
>> "%LOG%" echo [FAIL twice] %~1
exit /b 0
:suiteok
>> "%LOG%" echo [OK] %~1
exit /b 0
:suiteok2
>> "%LOG%" echo [OK] %~1 - second run, the first failed
exit /b 0

:mark
rem No parenthesised block here: a ")" in a label would end it.
if not "%~1"=="0" goto :markfail
>> "%LOG%" echo [OK] %~2
exit /b 0
:markfail
set /a FAILS+=1
>> "%LOG%" echo [FAIL %~1] %~2
exit /b 0

:failpop
popd
:fail
echo FAIL >> "%LOG%"
echo FAIL - log: %LOG%
exit /b 1
