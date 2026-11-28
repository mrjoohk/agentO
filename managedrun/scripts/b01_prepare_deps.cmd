@echo off
rem B01 prep: export the Go modules the AO workspace needs into one folder
rem (go work vendor -o), so the cloud workspace can build AO without network
rem access to the Go module proxy, and warm the sqlc generator AO uses.
rem Reads the AO checkout made by b00_ao_windows.cmd; changes nothing in it.
rem Writes agentO\upstream\ao-vendor and b01_prepare_deps.log next to this file.
setlocal EnableExtensions
set "HERE=%~dp0"
for %%I in ("%HERE%..\..") do set "AGENTO=%%~fI"
set "AO=%AGENTO%\upstream\agent-orchestrator"
set "OUT=%AGENTO%\upstream\ao-vendor"
set "LOG=%HERE%b01_prepare_deps.log"
set "GOTOOLCHAIN=auto"
set "HOST_GIT_CONFIG_COUNT=%GIT_CONFIG_COUNT%"
set "AO_FWD=%AO:\=/%"
set "GIT_CONFIG_COUNT=1"
set "GIT_CONFIG_KEY_0=safe.directory"
set "GIT_CONFIG_VALUE_0=%AO_FWD%"
echo [b01 deps] %DATE% %TIME% > "%LOG%"
if not "%HOST_GIT_CONFIG_COUNT%"=="" (echo GIT_CONFIG_COUNT was already set in this window; run from a new cmd window >> "%LOG%" & goto :fail)
if not exist "%AO%\go.work" (echo no AO checkout at %AO%; run b00_ao_windows.cmd first >> "%LOG%" & goto :fail)
pushd "%AO%" || goto :fail
go version >> "%LOG%" 2>&1 || goto :failpop
echo --- go.work >> "%LOG%"
type go.work >> "%LOG%"
echo --- vendor >> "%LOG%"
if exist "%OUT%" rd /s /q "%OUT%"
go work vendor -o "%OUT%" >> "%LOG%" 2>&1 || goto :failpop
echo [OK] vendor written to %OUT%>> "%LOG%"
echo --- sqlc >> "%LOG%"
pushd backend || goto :failpop
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 version >> "%LOG%" 2>&1 || (popd & goto :failpop)
echo [OK] sqlc v1.31.1 runs>> "%LOG%"
popd
popd
echo PASS >> "%LOG%"
echo PASS - log: %LOG%
exit /b 0

:failpop
popd
:fail
echo FAIL >> "%LOG%"
echo FAIL - log: %LOG%
exit /b 1
