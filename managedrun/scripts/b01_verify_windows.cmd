@echo off
rem B01: on the PC's AO checkout (made by b00_ao_windows.cmd), bring managedrun
rem in (robocopy from agentO\managedrun), regenerate sqlc output for the new
rem managed run queries (sqlc v1.31.1, as "npm run sqlc"), then build, vet and
rem test the SQLite managed run stores, the migration ledger and managedrun.
rem The B01 source files are placed in the checkout beforehand. Never pushes.
rem Log: b01_verify_windows.log next to this file.
setlocal EnableExtensions
set "HERE=%~dp0"
for %%I in ("%HERE%..") do set "MR=%%~fI"
for %%I in ("%HERE%..\..") do set "AGENTO=%%~fI"
set "AO=%AGENTO%\upstream\agent-orchestrator"
set "LOG=%HERE%b01_verify_windows.log"
set "GOTOOLCHAIN=auto"
set "T=-count=1 -timeout 60m"
set "HOST_GIT_CONFIG_COUNT=%GIT_CONFIG_COUNT%"
set "AO_FWD=%AO:\=/%"
set "GIT_CONFIG_COUNT=1"
set "GIT_CONFIG_KEY_0=safe.directory"
set "GIT_CONFIG_VALUE_0=%AO_FWD%"
set FAILS=0
echo [b01 verify] %DATE% %TIME% > "%LOG%"
if not "%HOST_GIT_CONFIG_COUNT%"=="" (echo GIT_CONFIG_COUNT was already set in this window; run from a new cmd window >> "%LOG%" & goto :fail)
if not exist "%AO%\backend\internal\storage\sqlite\queries\managedrun.sql" (echo B01 sources are not in %AO% >> "%LOG%" & goto :fail)

echo --- managedrun into the AO checkout >> "%LOG%"
robocopy "%MR%" "%AO%\managedrun" /MIR /XF *.log /NFL /NDL /NJH /NJS /NP >> "%LOG%" 2>&1
if errorlevel 8 goto :fail
git -C "%AO%" status --short >> "%LOG%" 2>&1

pushd "%AO%\backend" || goto :fail
go version >> "%LOG%" 2>&1 || goto :failpop
echo --- sqlc generate >> "%LOG%"
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "sqlc generate"
git -C "%AO%" status --short -- backend/internal/storage/sqlite/gen >> "%LOG%" 2>&1
echo --- build and vet >> "%LOG%"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build"
rem The CLI Docker build copies backend and managedrun only, without go.work.
set "GOWORK=off"
go build ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "backend go build without go.work, as the Docker build"
set "GOWORK="
go vet ./internal/storage/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "go vet storage"
echo --- managed run store, migration ledger and storage tests >> "%LOG%"
go test %T% -v -run "ManagedRun|TestMigrationVersionLedger" ./internal/storage/sqlite/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managed run stores and migration ledger"
go test %T% ./internal/storage/... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "all storage tests"
popd

echo --- managedrun in the AO workspace >> "%LOG%"
pushd "%AO%\managedrun" || goto :fail
go vet ./... >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun go vet"
go test %T% ./storetest ./fact ./effect ./digest ./plan >> "%LOG%" 2>&1
call :mark %ERRORLEVEL% "managedrun store contract and core packages"
popd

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
