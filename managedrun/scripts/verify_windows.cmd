@echo off
rem managedrun check on Windows (B00). Writes verify_windows.log next to this file.
setlocal
cd /d "%~dp0.."
set GOTOOLCHAIN=local
set LOG=%~dp0verify_windows.log
echo [managedrun verify] %DATE% %TIME% > "%LOG%"
echo --- versions >> "%LOG%"
where go >nul 2>&1 || (echo go not found on PATH. Install Go 1.24 or later, e.g. winget install --id GoLang.Go -e, then open a new cmd window. >> "%LOG%" & goto :fail)
where git >nul 2>&1 || (echo git not found on PATH. Install Git for Windows 2.40 or later, e.g. winget install --id Git.Git -e, then open a new cmd window. >> "%LOG%" & goto :fail)
go version >> "%LOG%" 2>&1 || goto :fail
git --version >> "%LOG%" 2>&1 || goto :fail
echo --- go vet >> "%LOG%"
go vet ./... >> "%LOG%" 2>&1 || goto :fail
echo --- go test (git is slow to start on some Windows PCs; this can take 30 minutes or more) >> "%LOG%"
go test -count=1 -timeout 90m ./... >> "%LOG%" 2>&1 || goto :fail
echo --- Windows-relevant tests, verbose (process tree, file locks, CRLF, long paths, push guard and watched git config, report encodings) >> "%LOG%"
go test -count=1 -timeout 90m -v -run "TestRunTimeoutKillsProcess|TestDefaultLockProbe|TestApplyA1|TestFreezeAutoCRLF|TestE2EAutoCRLFRepository|TestSafeArgs|TestWorkerEnv|TestVerify|TestEnvPrefix|TestPushBlock|TestCheckPushBlocked|TestPreflight|TestE2EPushGuard|TestE2EStartHoldsWhenRuleBeatsPushBlock|TestE2EGuardHolds|TestE2EAddedRemoteBlockedByGenericRules|TestE2ESessionsGetManagedEnvironment|TestE2ERestartAfterStartKeepsWorker|TestE2EChecksGetManagedEnvironment|TestParseJUnitEncodings" ./validate ./apply ./gitx ./envguard ./engine ./testresult >> "%LOG%" 2>&1 || goto :fail
echo PASS >> "%LOG%"
echo PASS - log: %LOG%
exit /b 0
:fail
echo FAIL >> "%LOG%"
echo FAIL - log: %LOG%
exit /b 1
