@echo off
rem B00: build and test AO v0.14.7 on Windows with the Go toolchain AO pins
rem (go.work: go 1.27.1, fetched by GOTOOLCHAIN=auto), run the tests AO's own
rem CI runs on Windows, and check that managedrun builds inside the AO Go
rem workspace. Usage: scripts\b00_ao_windows.cmd [codex] [AO checkout folder]
rem "codex" runs only the agent readiness tests (the Codex ACL check), quickly.
rem Default folder: agentO\upstream\agent-orchestrator (cloned if missing).
rem Fetches from GitHub only; never pushes, starts no daemon, opens no tunnel
rem (the mobilebridge tunnel tests are left out). Log: b00_ao_windows.log here.
setlocal EnableExtensions
rem Keep this folder now: "shift" below also shifts %0, so %~dp0 changes after it.
set "HERE=%~dp0"
for %%I in ("%HERE%..") do set "MR=%%~fI"
for %%I in ("%HERE%..\..") do set "AGENTO=%%~fI"
set "AO=%AGENTO%\upstream\agent-orchestrator"
set "MODE=all"
if /i "%~1"=="codex" (set "MODE=codex" & shift)
if not "%~1"=="" set "AO=%~f1"
set "AO_URL=https://github.com/Untrivial-ai/agent-orchestrator.git"
set "AO_SHA=e16e6f002213131036762c7e045580ae6d69a99e"
set "LOG=%HERE%b00_ao_windows.log"
set "GOTOOLCHAIN=auto"
rem K: may be a file system that records no file owner (exFAT); git then refuses
rem the checkout as "dubious ownership". Trust this one checkout for the git
rem processes of this script only (including the ones go build starts), instead
rem of changing the global git configuration.
set "AO_FWD=%AO:\=/%"
set "HOST_GIT_CONFIG_COUNT=%GIT_CONFIG_COUNT%"
set "GIT_CONFIG_COUNT=1"
set "GIT_CONFIG_KEY_0=safe.directory"
set "GIT_CONFIG_VALUE_0=%AO_FWD%"
set "T=-count=1 -timeout 60m"
set FAILS=0
echo [b00 ao] %DATE% %TIME% > "%LOG%"
echo AO checkout: %AO% >> "%LOG%"
echo git safe.directory for this run: %GIT_CONFIG_VALUE_0% >> "%LOG%"
if not "%HOST_GIT_CONFIG_COUNT%"=="" (echo GIT_CONFIG_COUNT was already set in this window; run from a new cmd window >> "%LOG%" & goto :fail)
where go >nul 2>&1 || (echo go not found on PATH >> "%LOG%" & goto :fail)
where git >nul 2>&1 || (echo git not found on PATH >> "%LOG%" & goto :fail)

echo --- source >> "%LOG%"
if not exist "%AO%\.git" (
  git clone -c core.longpaths=true --filter=blob:none --no-checkout "%AO_URL%" "%AO%" >> "%LOG%" 2>&1 || goto :fail
)
rem The base commit is reached only through the tag, not from a branch.
git -C "%AO%" fetch -q --filter=blob:none origin "refs/tags/v0.14.7:refs/tags/v0.14.7" >> "%LOG%" 2>&1
git -C "%AO%" -c core.longpaths=true checkout -q --detach %AO_SHA% >> "%LOG%" 2>&1 || goto :fail
set "HEAD_SHA="
for /f %%S in ('git -C "%AO%" rev-parse HEAD') do set "HEAD_SHA=%%S"
echo HEAD %HEAD_SHA% >> "%LOG%"
if /i not "%HEAD_SHA%"=="%AO_SHA%" (echo HEAD is not %AO_SHA% >> "%LOG%" & goto :fail)

echo --- backend toolchain >> "%LOG%"
pushd "%AO%\backend" || goto :fail
go version >> "%LOG%" 2>&1 || goto :failpop
echo mode: %MODE% >> "%LOG%"
if /i "%MODE%"=="codex" goto :codex
echo --- backend go build >> "%LOG%"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build"
echo --- backend go vet >> "%LOG%"
go vet ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go vet"
echo --- ao.exe >> "%LOG%"
go build -o "%AO%\bin\ao.exe" ./cmd/ao >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "build ao.exe"
rem --version is answered by the flag parser before any hook runs; "ao version"
rem would also post a usage event to a running AO daemon.
"%AO%\bin\ao.exe" --version >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "ao.exe --version"

echo --- AO CI windows-workspace tests, without -race >> "%LOG%"
rem AO's tests look up "bash" on PATH and expect Git Bash, as on the CI runner.
rem On some PCs C:\Windows\System32\bash.exe (the WSL launcher) comes first.
rem Put Git's bin folder first for this script only.
set "GITEXE="
for /f "delims=" %%G in ('where git') do if not defined GITEXE set "GITEXE=%%G"
for %%D in ("%GITEXE%\..\..\bin") do set "GITBIN=%%~fD"
rem No parenthesized block here: PATH can contain "(x86)".
rem git found through a shim (scoop) has no bash next to it; try the usual install.
if not exist "%GITBIN%\bash.exe" set "GITBIN=%ProgramFiles%\Git\bin"
if not exist "%GITBIN%\bash.exe" goto :nogitbash
set "PATH=%GITBIN%;%PATH%"
echo bash for the tests: %GITBIN%\bash.exe>> "%LOG%"
goto :gitbashdone
:nogitbash
echo Git Bash not found next to %GITEXE%>> "%LOG%"
:gitbashdone
go test %T% -run "Test(OpenPreservesDataDirectoryCharacters|FragmentPathsKeepDatabasesIsolated|OpenRefusesToHideLegacyDatabase|OpenPrefersExistingIntendedDatabase|DatabaseURIPreservesWindowsPaths)$" ./internal/storage/sqlite >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "sqlite path identity"
go test %T% ./internal/datadirlock/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "data-dir lock"
go test %T% -v -run "Destroy|Discard|Sweep|Kill|RunPostCreate|TaskNaming|RenameTaskBranch" ./internal/adapters/workspace/... ./internal/session_manager/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "workspace teardown and session kill"
go test %T% ./internal/adapters/chatdriver/processenv/ ./internal/agentlaunch/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "chat environment precedence"
go test %T% -run "^TestWindowsProviderJobReapsGrandchild$" ./internal/adapters/chatdriver/persistenthost/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "chat provider job cleanup"
go test %T% -run "^(TestPersistentClaudeACPHibernateAndNativeResume|TestCodexHibernateStopsAppServerAndNativeResumesThread)$" ./internal/adapters/chatdriver/acp/ ./internal/adapters/chatdriver/codexappserver/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "chat hibernate and resume"
go test %T% -run "^TestBackgroundCommandHasNoConsole$" ./internal/adapters/agent/pi ./internal/adapters/agent/omp ./internal/adapters/agent/primeagent >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "background commands have no console"
go test %T% -run "Command" ./internal/process/ ./internal/adapters/systemexec/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "subprocess commands"
go test %T% -v -run "^TestRunInstallScriptPowerShell" ./internal/adapters/systemexec/ >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "PowerShell installer runner, local test server"
go test %T% ./internal/adapters/agent/binaryutil ./internal/adapters/agent/goose >> "%LOG%" 2>&1
rem One goose test needs two child processes up within 1 second; on a PC where
rem process start is slow it can miss that. Retry once; the first result stays above.
if errorlevel 1 (echo retrying goose once >> "%LOG%" & go test %T% ./internal/adapters/agent/goose >> "%LOG%" 2>&1)
call :mark %ERRORLEVEL% "goose identity, one retry"
go test %T% -run "^TestResolveBinaryForMajorAcceptsSlowShim$" ./internal/adapters/agent/opencode >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "opencode npm shim probe"
:codex
rem AO checks that no other principal can write to any ancestor of a Codex
rem account folder. On PCs where the Codex CLI set up its Windows sandbox, the
rem user's TEMP grants Modify to CodexSandboxUsers, so test folders under TEMP
rem fail that check while AO's real folders (%USERPROFILE%\.ao, \.codex) pass.
rem Run these tests with a fresh temp folder under LOCALAPPDATA instead, and log
rem its ACL and its ancestors' ACLs (read-only). TEMP's own ACL is not changed.
set "AOTMP=%LOCALAPPDATA%\ao-b00-tmp"
if exist "%AOTMP%" rd /s /q "%AOTMP%"
mkdir "%AOTMP%"
echo --- ACL of the test temp folder and its ancestors, read-only >> "%LOG%"
set "P=%AOTMP%"
:aclloop
if "%P:~-1%"=="\" (icacls %P% >> "%LOG%" 2>&1) else (icacls "%P%" >> "%LOG%" 2>&1)
for %%A in ("%P%\..") do set "Q=%%~fA"
if /i not "%Q%"=="%P%" (set "P=%Q%" & goto :aclloop)
set "SAVE_TMP=%TMP%"
set "SAVE_TEMP=%TEMP%"
set "TMP=%AOTMP%"
set "TEMP=%AOTMP%"
go test %T% -run "^Test(FindInstalledBinary|WarmReadinessAndFindInstalled|PresslyGoose|Refresh|Probe|ReadinessCoordinator)" ./internal/service/agent >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "agent readiness and inventory, temp under LOCALAPPDATA"
set "TMP=%SAVE_TMP%"
set "TEMP=%SAVE_TEMP%"
rd /s /q "%AOTMP%"
popd
if /i "%MODE%"=="codex" goto :summary

echo --- managedrun inside the AO workspace >> "%LOG%"
robocopy "%MR%" "%AO%\managedrun" /MIR /XF verify_windows.log b00_ao_windows.log /NFL /NDL /NJH /NJS /NP >> "%LOG%" 2>&1
if errorlevel 8 goto :fail
pushd "%AO%" || goto :fail
go work use ./managedrun >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "go work use ./managedrun"
popd
pushd "%AO%\managedrun" || goto :fail
go version >> "%LOG%" 2>&1
go vet ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun go vet in AO workspace"
go test %T% ./digest ./pathglob ./plan ./fact ./budget ./sched ./router ./gate ./testresult ./finalpkg >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun fast packages in AO workspace"
popd

:summary
echo --- summary: %FAILS% failed >> "%LOG%"
findstr /b /l /c:"[OK]" /c:"[FAIL" "%LOG%"
if not "%FAILS%"=="0" goto :fail
echo PASS >> "%LOG%"
echo PASS - log: %LOG%
exit /b 0

:mark
if "%~1"=="0" (echo [OK] %~2>> "%LOG%") else (set /a FAILS+=1 & echo [FAIL %~1] %~2>> "%LOG%")
exit /b 0

:failpop
popd
:fail
echo FAIL >> "%LOG%"
echo FAIL - log: %LOG%
exit /b 1
