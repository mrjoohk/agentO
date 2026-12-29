@echo off
rem Opens a copy of a data folder of the AO v0.14.7 daemon with the v0.16.2 one
rem and says whether anything of it is gone or different. The work is done by
rem the Go program in the regress folder next to this file; see its db.go.
rem
rem   v0162_db_check_windows.cmd                 the folder %USERPROFILE%\.ao-t27
rem   v0162_db_check_windows.cmd "C:\some folder"  another one with data\ao.db
rem   v0162_db_check_windows.cmd keep            leave the opened copy in %TEMP%
rem
rem The folder is only read. The daemons run on a copy under
rem %TEMP%\ao-regress-v0162\db, with an empty home folder and without git, an
rem agent program or a way to the network. Nothing is pushed.
rem Log: v0162_db_check_windows.log next to this file.
setlocal EnableExtensions
if not exist "%~dp0regress\db.go" goto :nofolder
cd /d "%~dp0regress"
where go >nul 2>&1
if errorlevel 1 goto :nogo
where git >nul 2>&1
if errorlevel 1 goto :nogit
set "GOTOOLCHAIN=auto"
set "GOWORK=off"
set "GOFLAGS=-buildvcs=false"
echo checking the script itself first ...
go test -count=1 -run TestDB .
if errorlevel 1 goto :selftest
go run . db %*
if errorlevel 1 goto :failed
echo log: %~dp0v0162_db_check_windows.log
exit /b 0
:failed
echo FAIL - log: %~dp0v0162_db_check_windows.log
exit /b 1
:nogo
echo go is not on PATH
exit /b 1
:nogit
echo git is not on PATH
exit /b 1
:nofolder
echo the regress folder is not next to this file
exit /b 1
:selftest
echo FAIL - the check failed its own tests, nothing else ran
exit /b 1
