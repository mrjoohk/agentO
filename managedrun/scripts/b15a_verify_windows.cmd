@echo off
rem B15a: on the PC's AO checkout (with B01 already in it), check the
rem machine-wide safe.directory setting with no override, bring managedrun in
rem (robocopy from agentO\managedrun), then build, vet and test the managed run
rem session adapter (backend\internal\adapters\managedrunsession), the session
rem manager and lifecycle seams, the B01 stores and managedrun.
rem AO's own suite has nine tests that fail on Windows before any change (AO
rem says so in its CI, which therefore runs those packages only in part).
rem They are skipped in the checkout and run at the base commit in a
rem temporary work tree under %TEMP%, where each must fail too.
rem Two more depend on timing and fail only under the load of the full suite
rem on a slow PC (2026-11-12: they passed and failed at the base commit
rem alike). They are skipped in the full run and must pass run alone.
rem The B15a source files are placed in the checkout beforehand. Never pushes.
rem Log: b15a_verify_windows.log next to this file.
setlocal EnableExtensions
set "HERE=%~dp0"
for %%I in ("%HERE%..") do set "MR=%%~fI"
for %%I in ("%HERE%..\..") do set "AGENTO=%%~fI"
set "AO=%AGENTO%\upstream\agent-orchestrator"
set "LOG=%HERE%b15a_verify_windows.log"
set "GOTOOLCHAIN=auto"
set "T=-count=1 -timeout 60m"
set "AO_SHA=e16e6f002213131036762c7e045580ae6d69a99e"
set "SM_KNOWN=^(TestSpawnAsyncChat_PublishesStartChecklist|TestChatStartsPassTheAOToolServerWithOnlyDaemonCoordinates|TestInterfaceTransitionReservedTranscriptRequiresUntouchedTerminal|TestSpawn_DefaultsBranchUnderDevNamespaceForDevDataDir|TestSpawnAndRestore_PrependsResolvedBinaryAndNodeDirsToRuntimePATH|TestSpawn_DoesNotAddNodeRuntimeForNativeBinary|TestSend_NoEnterNudgeAfterTheOperatorTypes)$"
set "SM_TIMING=^(TestInterfaceTransitionNativeHistoryOwnership|TestSpawn_AfterStartPromptReservesCallerDeadlineForFallbackDelivery)$"
set "DOM_KNOWN=^(TestBuildHandoffNoteStaysUnderTheCapAndKeepsTheLatestTurn|TestHandoffNoteKeepsArtifactsWithinTheByteCap)$"
set "BASEWT=%TEMP%\ao-b15a-base"
set FAILS=0
echo [b15a verify] %DATE% %TIME% > "%LOG%"
if not "%GIT_CONFIG_COUNT%"=="" (echo GIT_CONFIG_COUNT was already set in this window; run from a new cmd window >> "%LOG%" & goto :fail)
if not exist "%AO%\backend\internal\adapters\managedrunsession\session.go" (echo B15a sources are not in %AO% >> "%LOG%" & goto :fail)
if not exist "%AO%\backend\internal\storage\sqlite\queries\managedrun.sql" (echo B01 sources are not in %AO% >> "%LOG%" & goto :fail)

echo --- safe.directory from the git configuration only, no override >> "%LOG%"
git config --show-origin --get-all safe.directory >> "%LOG%" 2>&1
git -C "%AO%" rev-parse HEAD >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "git accepts the AO checkout on K: without an override"
git -C "%AO%" rev-parse HEAD > nul 2>&1
if errorlevel 1 call :override

echo --- managedrun into the AO checkout >> "%LOG%"
robocopy "%MR%" "%AO%\managedrun" /MIR /XF *.log /NFL /NDL /NJH /NJS /NP >> "%LOG%" 2>&1
if errorlevel 8 goto :fail
git -C "%AO%" status --short >> "%LOG%" 2>&1

pushd "%AO%\backend" || goto :fail
go version >> "%LOG%" 2>&1 || goto :failpop
echo --- build and vet >> "%LOG%"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build"
rem The CLI Docker build copies backend and managedrun only, without go.work.
set "GOWORK=off"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build without go.work, as the Docker build"
set "GOWORK="
go vet ./internal/adapters/managedrunsession/... ./internal/session_manager/... ./internal/lifecycle/... ./internal/domain/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "go vet adapter, session manager, lifecycle, domain"
echo --- managed run session adapter >> "%LOG%"
go test %T% -v ./internal/adapters/managedrunsession/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run session adapter, engine on AO sessions"
echo --- seams in the session manager and lifecycle >> "%LOG%"
go test %T% -v -run "ManagedRun|EnvOverlay" ./internal/session_manager/... ./internal/lifecycle/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run seams"
echo --- session manager, lifecycle and domain without the known Windows failures >> "%LOG%"
go test %T% ./internal/lifecycle/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "all lifecycle tests"
go test %T% -skip "%SM_KNOWN%|%SM_TIMING%" ./internal/session_manager/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "session manager tests except the known Windows failures and the timing tests"
go test %T% -v -run "%SM_TIMING%" ./internal/session_manager/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "the 2 timing tests of the session manager, run alone"
go test %T% -skip "%DOM_KNOWN%" ./internal/domain/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "domain tests except the known Windows failures"
go test %T% ./internal/storage/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "all storage tests, B01"
popd

echo --- the known Windows failures at the base commit %AO_SHA% >> "%LOG%"
if exist "%BASEWT%" git -C "%AO%" worktree remove --force "%BASEWT%" >> "%LOG%" 2>&1
git -C "%AO%" worktree add --detach "%BASEWT%" %AO_SHA% >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "temporary work tree at the base commit"
if not exist "%BASEWT%\backend" goto :nobase
pushd "%BASEWT%\backend"
go test %T% -v -run "%SM_KNOWN%" ./internal/session_manager/ > "%HERE%b15a_base_sm.log" 2>&1
type "%HERE%b15a_base_sm.log" >> "%LOG%"
call :basefails "%HERE%b15a_base_sm.log" 7 "the 7 known session manager failures also fail at the base commit"
go test %T% -v -run "%DOM_KNOWN%" ./internal/domain/ > "%HERE%b15a_base_dom.log" 2>&1
type "%HERE%b15a_base_dom.log" >> "%LOG%"
call :basefails "%HERE%b15a_base_dom.log" 2 "the 2 known domain failures also fail at the base commit"
popd
git -C "%AO%" worktree remove --force "%BASEWT%" >> "%LOG%" 2>&1
:nobase

echo --- managedrun in the AO workspace >> "%LOG%"
pushd "%AO%\managedrun" || goto :fail
go vet ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun go vet"
go test %T% -v -run "TestParseCompletionReport|TestE2EWorkspacePathFromCreate|TestE2ERequestWorkerStartAndWait|TestE2ESingleTaskToApply" ./engine >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun report parsing, workspace path, request-keyed start and wait"
go test %T% ./effect ./storetest ./envguard ./fact >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun effect, store contract, envguard, fact"
popd

echo --- summary: %FAILS% failed >> "%LOG%"
findstr /b /l /c:"[OK]" /c:"[FAIL" "%LOG%"
if not "%FAILS%"=="0" goto :fail
echo PASS >> "%LOG%"
echo PASS - log: %LOG%
exit /b 0

:override
rem Keep going with a per-process override so the other results still come in.
set "AO_FWD=%AO:\=/%"
set "GIT_CONFIG_COUNT=1"
set "GIT_CONFIG_KEY_0=safe.directory"
set "GIT_CONFIG_VALUE_0=%AO_FWD%"
echo continuing with a safe.directory override for this run only >> "%LOG%"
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

:basefails
rem Counts the top-level "--- FAIL: " lines of a go test -v log: each known
rem test must fail at the base commit, or the change is what breaks it.
set "NFAIL=0"
for /f %%N in ('findstr /b /c:"--- FAIL: " "%~1" ^| find /c /v ""') do set "NFAIL=%%N"
if %NFAIL% GEQ %~2 goto :basefailsok
set /a FAILS+=1
>> "%LOG%" echo [FAIL only %NFAIL% fail at base] %~3
exit /b 0
:basefailsok
>> "%LOG%" echo [OK] %~3
exit /b 0

:failpop
popd
:fail
echo FAIL >> "%LOG%"
echo FAIL - log: %LOG%
exit /b 1
