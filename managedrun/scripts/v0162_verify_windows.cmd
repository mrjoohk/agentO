@echo off
rem Full check of AgentO on AO v0.16.2 on this PC. The work is done by the Go
rem program in the regress folder next to this file; its main.go says how.
rem
rem   v0162_verify_windows.cmd            touched AO packages, desktop app, engine
rem   v0162_verify_windows.cmd full       every AO backend package
rem   v0162_verify_windows.cmd engine     one part only: go, screen or engine
rem   v0162_verify_windows.cmd clean      remove the work trees it made
rem
rem It makes its own work trees under %TEMP%\ao-regress-v0162 and leaves the
rem files of upstream\agent-orchestrator alone. Never pushes, starts no daemon
rem and no agent. Log: v0162_verify_windows.log next to this file.
setlocal EnableExtensions
if not exist "%~dp0regress\main.go" goto :nofolder
cd /d "%~dp0regress"
where go >nul 2>&1
if errorlevel 1 goto :nogo
where git >nul 2>&1
if errorlevel 1 goto :nogit
where node >nul 2>&1
if errorlevel 1 goto :nonode
set "GOTOOLCHAIN=auto"
set "GOWORK=off"
set "GOFLAGS=-buildvcs=false"
rem Its own tests first, among them that taking a link away leaves what it
rem points to: a program that fails them must not touch the work trees.
echo checking the script itself first; this prints nothing for about a minute ...
go test -count=1 .
if errorlevel 1 goto :selftest
go run . %*
if errorlevel 1 goto :failed
echo log: %~dp0v0162_verify_windows.log
exit /b 0
:failed
echo FAIL - log: %~dp0v0162_verify_windows.log
exit /b 1
:nogo
echo go is not on PATH
exit /b 1
:nogit
echo git is not on PATH
exit /b 1
:nonode
echo node is not on PATH
exit /b 1
:nofolder
echo the regress folder is not next to this file
exit /b 1
:selftest
echo FAIL - the check failed its own tests, nothing else ran
exit /b 1
