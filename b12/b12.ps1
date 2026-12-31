<#
B12 실측 드라이버: 격리된 AO daemon에서 관리 실행 하나를 끝까지 돌린다.

  .\b12.ps1 setup [-MaxWorkers 2]      # 데이터 폴더·설정 준비(daemon 시작 전에). host 전체 worker 상한(B17)
  .\b12.ps1 start [-AllowOrigin http://localhost:5199]
                                       # 격리 daemon 시작(백그라운드, 로그 logs\daemon.log). -AllowOrigin: 이 PC의 개발 서버
                                       # origin 하나를 이번 daemon에만 허용(화면 승인 실측용, 쓸 때마다 사용자에게 묻는다)
  .\b12.ps1 register                   # 시험 프로젝트 등록(id b12-sample)
  .\b12.ps1 create -File <plan.json>         # 손으로 쓴 계획. 다른 프로젝트는 환경 변수 B12_SOURCE·B12_ROOT·B12_PORT·B12_PROJECT·B12_CONFIG로(runbook 32)
  .\b12.ps1 plan-request [-File templates\request-mul.json] [-Feedback '<고칠 점>']
                                       # 계획 에이전트에게 계획을 맡긴다(B18). -Feedback이면 지금 Run의 계획을 다시 짠다
  .\b12.ps1 plan-status                # 계획 요청 상태(작성 중·질문·Run 생성·실패)
  .\b12.ps1 plan-answer -Answers a,b   # 계획 에이전트의 질문에 순서대로 답
  .\b12.ps1 create [-Plan smoke|three|fail|nine|ten] [-Binding worker-codex|worker-claude]
  .\b12.ps1 status                     # 단계·대기 이유·결정·태스크
  .\b12.ps1 approve-plan               # 계획 승인(이때부터 실제 agent 세션이 뜬다)
  .\b12.ps1 plan-export                # 효력 있는 계획을 logs\plan-<run>.json으로(이행안을 고칠 바탕)
  .\b12.ps1 propose-migration -File <plan.json> | -Plan nine-v2   # 실행 중 Run에 새 계획 버전 제안(AT45, 계획 라운드 1)
  .\b12.ps1 approve-migration          # 지금 보이는 이행 미리보기를 승인(승인 뒤 영향 태스크의 turn이 끝나면 이행)
  .\b12.ps1 withdraw-migration         # 제안된 이행을 거둠(효력 계획을 다시 제안, 멈춘 태스크가 이어 감, CL-103)
  .\b12.ps1 watch [-Seconds 10]        # 상태 변화를 logs\timeline.csv에, host 게이트·프로세스 메모리를
                                       # logs\host.csv에 기록(Ctrl+C로 끝, B17 AT86)
  .\b12.ps1 host                       # host 게이트 상태 한 번(GET /managed-run-host)과 프로세스 메모리
  .\b12.ps1 host-summary               # logs\host.csv의 종류별 최대 메모리(추정치와 비교)
  .\b12.ps1 resolve-hold [-Task T01] [-Decision retry|restart|abandon]
  .\b12.ps1 clarify -Task T02 -Text '<답>'          # needs_input 질문에 답
  .\b12.ps1 decide -Task T03 -Item 1 -Text '<정한 것>'   # 작업자가 소유자에게 남긴 것을 Run을 멈추지 않고 정한다. -Item은 status에 보이는 번호나 그 글의 일부
  .\b12.ps1 reopen -Task T03 -Text '<다시 여는 까닭>'  # 끝난 태스크를 다시 연다(적용 승인 전까지)
  .\b12.ps1 approve-scope -Task T03 -Paths a,b      # 쓰기 범위 확장 승인
  .\b12.ps1 grant-budget -Task T03 -Bucket repair   # 다 쓴 예산을 1 늘리고 멈춘 태스크를 이어 감
  .\b12.ps1 reports                    # 완료 보고·라우팅·보류 사실(logs\reports-<run>.txt)
  .\b12.ps1 approve-apply [-ApplyMode A3]   # 최종 승인 → sample 저장소 main에 적용(A3: 결과 브랜치만, main은 그대로)
  .\b12.ps1 sessions                   # 관리 세션 목록(attempt별 AO 세션)
  .\b12.ps1 pending -Session <id>      # 그 세션의 열린 승인·입력 요청
  .\b12.ps1 answer -Session <id> -Request <id> -DecisionId <id>   # 승인 요청에 답
  .\b12.ps1 cancel
  .\b12.ps1 cleanup [-DryRun] [-Preserve]   # 끝난 Run의 작업 트리·attempt 브랜치·검증용 작업 트리 정리(B19). -Preserve: 스냅숏에 없는 변경과 Run이 갖지 않은 브랜치 커밋을 ref로 남기고 지움
  .\b12.ps1 isolation-check            # Codex sandbox 계정이 소유자 정보를 못 읽는지 확인(F12)
  .\b12.ps1 stop                       # daemon 종료
  .\b12.ps1 reset                      # 시험 데이터 폴더 삭제, sample을 기준 commit으로(확인 후)

원격 push·외부 게시는 하지 않는다. 데이터는 C:\Users\user\.ao-e2e 아래에만 둔다
(사용자의 ~/.ao와 분리, K:는 exFAT라 AO의 Codex 계정 폴더 권한 검사를 통과하지 못한다).
#>
param(
    [Parameter(Position = 0, Mandatory = $true)]
    [ValidateSet('setup', 'start', 'register', 'plan-request', 'plan-status', 'plan-answer', 'create', 'status', 'approve-plan', 'plan-export', 'propose-migration', 'approve-migration', 'withdraw-migration', 'watch', 'host', 'host-summary', 'resolve-hold', 'clarify', 'decide', 'approve-scope', 'grant-budget', 'reopen', 'reports', 'approve-apply', 'sessions', 'pending', 'answer', 'cancel', 'cleanup', 'stop', 'reset', 'isolation-check')]
    [string]$Command,
    [ValidateRange(0, 16)][int]$MaxWorkers = 2,
    [ValidateSet('smoke', 'three', 'fail', 'nine', 'nine-v2', 'ten')][string]$Plan = 'smoke',
    [string]$Text = '',
    [string[]]$Paths = @(),
    [ValidateSet('worker-codex', 'worker-claude')][string]$Binding = 'worker-codex',
    [string]$Task = '',
    [string]$Item = '',
    [ValidateSet('retry', 'restart', 'abandon')][string]$Decision = 'retry',
    [string]$Bucket = '',
    [ValidateRange(1, 60)][int]$Delta = 1,
    [switch]$DryRun,
    [switch]$Preserve,
    [switch]$Guidance,
    [switch]$Queue,
    [ValidateSet('', 'A1', 'A2', 'A3')][string]$ApplyMode = '',
    [string]$File = '',
    [string]$AllowOrigin = '',
    [string]$Feedback = '',
    [string[]]$Answers = @(),
    [int]$Seconds = 10,
    [string]$Session = '',
    [string]$Request = '',
    [string]$DecisionId = ''
)
$ErrorActionPreference = 'Stop'
$Here = Split-Path -Parent $MyInvocation.MyCommand.Path
$Ao = Join-Path $Here 'bin\ao.exe'
# The project repository is a clone of b12\sample on C: (NTFS). AO puts session work
# trees under its data folder on C:; a work tree on C: of a repository on K: (exFAT,
# no owner recorded) is refused by git's ownership check unless the user adds that
# work tree folder to safe.directory (found 2026-11-13, see rd\b12_runbook.md 8).
# Another project (B12_SOURCE) is measured in its own folder, port and project id, so the
# sample's runs and another daemon are not touched (runbook 32).
$Template = if ($env:B12_SOURCE) { $env:B12_SOURCE } else { Join-Path $Here 'sample' }
$Templates = Join-Path $Here 'templates'
$Logs = Join-Path $Here 'logs'
$StateFile = Join-Path $Here 'logs\run-id.txt'
$Root = if ($env:B12_ROOT) { $env:B12_ROOT } else { Join-Path $env:USERPROFILE '.ao-e2e' }
$DataDir = Join-Path $Root 'data'
$Repo = Join-Path $Root ('repo\' + (Split-Path $Template -Leaf))
# Owner-side files a worker must not read (validation checks): on C: (NTFS) under a
# folder that setup denies to the Codex sandbox group (Set-SandboxIsolation).
$OwnerDir = Join-Path $Root 'owner'
$OwnerChecks = Join-Path $OwnerDir 'checks'
$OwnerGuidance = Join-Path $OwnerDir 'guidance'
$Port = if ($env:B12_PORT) { [int]$env:B12_PORT } else { 3911 }
$ProjectId = if ($env:B12_PROJECT) { $env:B12_PROJECT } else { 'b12-sample' }
$ConfigTemplate = if ($env:B12_CONFIG) { $env:B12_CONFIG } else { Join-Path $Templates 'managedrun-config.json' }
$Base = "http://127.0.0.1:$Port/api/v1"
New-Item -ItemType Directory -Force $Logs | Out-Null

function Get-CodexDir {
    if ($env:B12_CODEX_DIR) { return $env:B12_CODEX_DIR }
    $ext = Join-Path $env:USERPROFILE '.vscode\extensions'
    if (-not (Test-Path $ext)) { return '' }
    $dirs = Get-ChildItem $ext -Directory -Filter 'openai.chatgpt-*' | Sort-Object Name -Descending
    foreach ($d in $dirs) {
        $bin = Join-Path $d.FullName 'bin\windows-x86_64'
        if (Test-Path (Join-Path $bin 'codex.exe')) { return $bin }
    }
    return ''
}

# AO's Codex Chat driver needs codex >= 0.146.0. On Windows AO looks in its managed
# launcher folder first, then the npm install (%APPDATA%\npm, here 0.115.0), then PATH.
# Copy the newest Codex the user already has (VS Code extension, the same build as the
# Codex app) into the test data folder in the npm layout AO reads, with a launcher.
# Nothing is downloaded and the user's own codex install is not touched.
function Install-CodexLauncher {
    $src = Get-CodexDir
    if (-not $src) { Write-Host 'codex: newer Codex not found (set B12_CODEX_DIR)'; return }
    $bin = Join-Path $DataDir 'harnesses\bin'
    $native = Join-Path $bin 'node_modules\@openai\codex\node_modules\@openai\codex-win32-x64\vendor\x86_64-pc-windows-msvc\bin'
    New-Item -ItemType Directory -Force $native | Out-Null
    Get-ChildItem $src -File | ForEach-Object { Copy-Item $_.FullName (Join-Path $native $_.Name) -Force }
    $exe = Join-Path $native 'codex.exe'
    [IO.File]::WriteAllText((Join-Path $bin 'codex.cmd'), "@echo off`r`n`"$exe`" %*`r`n", (New-Object Text.ASCIIEncoding))
    Write-Host ("codex launcher: {0} ({1})" -f (Join-Path $bin 'codex.cmd'), (& $exe --version))
}

# The folders whose work trees a Codex reviewer or planning agent reads: review holds the
# candidates under review, plan the base commit a plan is made on. Codex opens a worker's
# work tree itself, because it may write there; for one it only reads it changes no rights,
# and under the deny below its commands do not even start (B12 F56). Empty when the settings
# name no Codex reviewer or planning agent.
function Get-SandboxReadDirs {
    $file = Join-Path $DataDir 'managedrun\config.json'
    if (-not (Test-Path $file)) { return @() }
    $p = (Get-Content $file -Raw -Encoding UTF8 | ConvertFrom-Json).projects.$ProjectId
    $dirs = @()
    if ($p.reviewers -and @($p.reviewers.PSObject.Properties | Where-Object { $_.Value.kind -eq 'codex' }).Count) { $dirs += 'review' }
    if ($p.planner.kind -eq 'codex') { $dirs += 'plan' }
    return @($dirs | ForEach-Object { Join-Path $DataDir "managedrun\$ProjectId\$_" })
}

function Set-SandboxIsolation {
    # Codex's elevated Windows sandbox runs worker commands as CodexSandboxOffline/Online
    # (group CodexSandboxUsers) and implements "read the whole disk" with ACL grants on the
    # profile folders, so a worker read the owner's config, validation logs, the ledger and
    # the owner checks (B12 F12, rd\f12_worker_read_isolation.md). A Deny read for that
    # group on the data folder and the owner folder blocks this; Codex's explicit grant on
    # each session's own work tree still wins over the inherited deny, so a worker keeps its
    # own work tree and loses the other ones. The daemon, validation and the Claude reviewer
    # run as the user and are not affected. K: (exFAT) has no ACLs: owner files live on C:.
    $group = 'CodexSandboxUsers'
    if (-not (Get-LocalGroup -Name $group -ErrorAction SilentlyContinue)) {
        Write-Host "격리: $group 그룹이 없다(Codex elevated sandbox를 쓴 적 없음). 건너뜀"
        return
    }
    foreach ($dir in @($DataDir, $OwnerDir)) {
        New-Item -ItemType Directory -Force $dir | Out-Null
        $acl = Get-Acl $dir
        $has = $acl.Access | Where-Object { $_.AccessControlType -eq 'Deny' -and -not $_.IsInherited -and "$($_.IdentityReference)" -like "*\$group" }
        if (-not $has) {
            $rule = New-Object System.Security.AccessControl.FileSystemAccessRule($group, 'ReadAndExecute', 'ContainerInherit,ObjectInherit', 'None', 'Deny')
            $acl.AddAccessRule($rule)
            Set-Acl $dir $acl
        }
        Write-Host "격리: $dir 에 $group 읽기 거부"
    }
    # PowerShell (the shell Codex runs commands in) needs to list the folders above a work
    # tree to enter it; without this it starts in C:\ and Set-Location is denied, and the
    # worker then asked to run every command outside the sandbox (B12 5th run). So the
    # sandbox may list - not read - the folders down to the project's work trees. These
    # allows are not inherited: names show, contents stay denied.
    $listRights = 'ListDirectory, ReadAttributes, ReadExtendedAttributes, ReadPermissions, Synchronize'
    $way = @($DataDir, (Join-Path $DataDir 'worktrees'), (Join-Path $DataDir "worktrees\$ProjectId"))
    # The same way to the work trees a Codex reviewer or planning agent reads; each opened
    # folder is listed by its own rule below.
    $readDirs = @(Get-SandboxReadDirs)
    if ($readDirs) { $way += (Join-Path $DataDir 'managedrun'), (Join-Path $DataDir "managedrun\$ProjectId") }
    foreach ($dir in $way) {
        New-Item -ItemType Directory -Force $dir | Out-Null
        $acl = Get-Acl $dir
        $has = $acl.Access | Where-Object { $_.AccessControlType -eq 'Allow' -and -not $_.IsInherited -and "$($_.IdentityReference)" -like "*\$group" -and $_.InheritanceFlags -eq 'None' }
        if (-not $has) {
            $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule($group, $listRights, 'None', 'None', 'Allow')))
            Set-Acl $dir $acl
        }
        Write-Host "격리: $dir 는 목록만 허용(작업 트리로 들어가는 길)"
    }
    # Reading only, and only these folders: the allow is nearer to the files than the deny of
    # the data folder, so it wins. A folder opened by an earlier setup is closed again when
    # the settings no longer need it.
    foreach ($name in 'review', 'plan') {
        $dir = Join-Path $DataDir "managedrun\$ProjectId\$name"
        $open = $readDirs -contains $dir
        if (-not $open -and -not (Test-Path $dir)) { continue }
        New-Item -ItemType Directory -Force $dir | Out-Null
        $acl = Get-Acl $dir
        $has = @($acl.Access | Where-Object { $_.AccessControlType -eq 'Allow' -and -not $_.IsInherited -and "$($_.IdentityReference)" -like "*\$group" })
        if ($open -and -not $has) {
            $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule($group, 'ReadAndExecute', 'ContainerInherit,ObjectInherit', 'None', 'Allow')))
            Set-Acl $dir $acl
        } elseif (-not $open -and $has) {
            $has | ForEach-Object { [void]$acl.RemoveAccessRule($_) }
            Set-Acl $dir $acl
        }
        if ($open) { Write-Host "격리: $dir 는 읽기만 허용(Codex 리뷰어·계획 에이전트의 작업 트리)" }
    }
}

function Set-IsolatedEnv {
    $codexDir = Get-CodexDir
    if ($codexDir) {
        $env:PATH = "$codexDir;$env:PATH"
        Write-Host ("codex: {0} ({1})" -f (Join-Path $codexDir 'codex.exe'), (& (Join-Path $codexDir 'codex.exe') --version))
    } else { Write-Host 'codex: PATH의 것(AO Chat은 0.146.0 이상 필요)' }
    $env:AO_DATA_DIR = $DataDir
    $env:AO_RUN_FILE = Join-Path $Root 'running.json'
    $env:AO_PORT = "$Port"
    # AO_MANAGED_HARNESS_INSTALLS stays on: AO looks for codex in its managed launcher folder
    # (<data>\harnesses\bin) first, where setup puts Codex >= 0.146 (Install-CodexLauncher).
    # Update checks are off, so nothing is installed or downloaded on its own.
    Remove-Item env:AO_MANAGED_HARNESS_INSTALLS -ErrorAction SilentlyContinue
    foreach ($k in 'AO_HARNESS_UPDATE_CHECKS', 'AO_VERSION_REFRESH', 'AO_TUI_VERSION_REFRESH',
        'AO_TRACKER_INTAKE', 'AO_TELEMETRY_EVENTS', 'AO_TELEMETRY_REMOTE') { Set-Item "env:$k" 'off' }
    Remove-Item env:AO_SENTRY_DSN -ErrorAction SilentlyContinue
    Remove-Item env:AO_OWNER -ErrorAction SilentlyContinue
}

# The daemon takes decisions about managed runs only with the owner's proof (B12 F41,
# backend/internal/ownerproof). The driver is a tool of the owner: it derives the proof from the
# key file the daemon made in the data folder, and never prints or stores it.
function Get-OwnerProof {
    $file = Join-Path $DataDir 'browser-runtime.key'
    if (-not (Test-Path $file)) { throw "소유자 증명 키가 없다($file). daemon을 먼저 start." }
    $sign = {
        param([byte[]]$Key, [string]$Label)
        $h = New-Object System.Security.Cryptography.HMACSHA256 (, $Key)
        try { [Convert]::ToBase64String($h.ComputeHash([Text.Encoding]::UTF8.GetBytes($Label))).TrimEnd('=').Replace('+', '-').Replace('/', '_') } finally { $h.Dispose() }
    }
    $line = [IO.File]::ReadAllText($file) -split "`n" | ForEach-Object { $_.Trim() } | Where-Object { $_ -match '^[A-Za-z0-9_-]{43}$' } | Select-Object -First 1
    if (-not $line) { throw "소유자 증명 키를 읽지 못했다($file)" }
    $key = [Convert]::FromBase64String($line.Replace('-', '+').Replace('_', '/') + '=')
    $token = & $sign $key 'ao-browser-runtime-token-v1'
    return & $sign ([Text.Encoding]::UTF8.GetBytes($token)) 'ao-owner-proof-v1'
}

function Invoke-Api([string]$Method, [string]$Path, $Body = $null) {
    $req = @{ Method = $Method; Uri = "$Base$Path"; ContentType = 'application/json; charset=utf-8' }
    if ($Method -ne 'GET' -and $Path -like '/managed-run*') { $req.Headers = @{ 'X-AO-Owner-Proof' = Get-OwnerProof } }
    if ($null -ne $Body) { $req.Body = [Text.Encoding]::UTF8.GetBytes(($Body | ConvertTo-Json -Depth 30 -Compress)) }
    try { return Invoke-RestMethod @req }
    catch {
        $detail = $_.ErrorDetails.Message
        if (-not $detail) { $detail = $_.Exception.Message }
        throw "$Method $Path 실패: $detail"
    }
}

function Get-RunId {
    if (-not (Test-Path $StateFile)) { throw 'Run이 없다. 먼저 create.' }
    return (Get-Content $StateFile -Raw).Trim()
}

function Get-Run { return Invoke-Api GET "/managed-runs/$(Get-RunId)" }

function Send-Command([string]$Type, $Payload) {
    $id = "b12-$Type-$([guid]::NewGuid().ToString('N').Substring(0,8))"
    $res = Invoke-Api POST "/managed-runs/$(Get-RunId)/commands" @{ commandId = $id; type = $Type; payload = $Payload }
    Write-Host "$Type -> fact $($res.fact) (seq $($res.seq))"
}

function Get-OwnerDecisions($t) {
    return @(@($t.open_issues) | Where-Object { $_ -and $_.owner_decides })
}

function Show-Status {
    $d = Get-Run
    $r = $d.projection.run
    Write-Host ("Run {0}  단계 {1}  대기 {2}" -f $r.id, $r.phase, $r.wait_reason)
    if ($r.hold_reason) { Write-Host "  Run 보류: $($r.hold_reason)" }
    # After a failed apply: what the owner can do (B12 F18, e.g. a moved target).
    if ($r.apply_hint) { Write-Host "  적용 안내: $($r.apply_hint.text)" }
    # After a rebuild on a moved target (draft 8.5) the items sit on another base than the plan's.
    if ($r.manifest.base -and $r.base_sha -and $r.manifest.base -ne $r.base_sha) {
        Write-Host ("  재구성 기준: {0} (계획 기준 {1})" -f $r.manifest.base.Substring(0, 12), $r.base_sha.Substring(0, 12))
    }
    # A new plan version (AT45): proposed with its preview, or approved and waiting for the safe point.
    if ($r.migration) {
        $m = $r.migration; $pv = $m.preview
        Write-Host ("  계획 이행 {0}: {1} (승인 가능 {2})" -f $m.state, $m.plan_digest, $m.approvable)
        if ($pv) {
            Write-Host ("    승계 [{0}]  변경 [{1}]  제거 [{2}]  신규 [{3}]  stale [{4}]" -f ($pv.carried -join ','), ($pv.changed -join ','), ($pv.removed -join ','), ($pv.new -join ','), ($pv.stale -join ','))
            Write-Host ("    끝낼 attempt [{0}]  매니페스트에서 빼기 [{1}]" -f ($pv.stop -join ','), ($pv.manifest_remove -join ','))
            if ($m.state -eq 'proposed' -and $pv.paused) { Write-Host ("    승인·거두기 전까지 멈춤 [{0}]" -f ($pv.paused -join ',')) }
        }
        if ($m.waiting) { Write-Host ("    turn 끝나기를 기다림: {0}" -f ($m.waiting -join ', ')) }
    }
    foreach ($n in @($r.migrations)) { if ($n) { Write-Host ("  지난 이행 seq {0}: 다시 함 [{1}] 제거 [{2}] 신규 [{3}]" -f $n.seq, ($n.reset -join ','), ($n.removed -join ','), ($n.new -join ',')) } }
    Write-Host ("  허용 동작: {0}" -f ($r.allowed_actions -join ', '))
    foreach ($t in $d.projection.tasks) {
        $extra = ''
        if ($t.hold_reason) { $extra = " 보류: $($t.hold_reason)" }
        if ($t.turn_open) { $extra += ' (turn 진행 중)' }
        Write-Host ("  {0,-4} {1,-14} {2}{3}" -f $t.id, $t.state, $t.wait_reason, $extra)
        # What a worker that stopped for the owner wrote (B12 F82).
        if ($t.worker_said) { Write-Host "       작업자의 말: $($t.worker_said)" }
        # What its worker left for the owner to decide, by the number `decide -Item` takes (B12 F86).
        $n = 0
        foreach ($i in Get-OwnerDecisions $t) {
            $n++
            if ($i.owner_answer) { Write-Host "       정한 것 ${n}: $($i.text) → $($i.owner_answer)" } else { Write-Host "       정할 것 ${n}: $($i.text)" }
        }
    }
    foreach ($x in $d.pendingDecisions) { Write-Host ("  결정 대기: {0} {1} {2} → {3}" -f $x.scope, $x.taskId, $x.kind, ($x.allowedActions -join ', ')) }
    foreach ($w in $d.hostWaits) { Write-Host ("  host 대기: {0,-4} {1,-14} {2}/{3} {4} (since {5})" -f $w.taskId, $w.kind, $w.scope, $w.reason, $w.detail, $w.since) }
    # Workers to look at in their AO sessions: a request, nothing new for ten minutes, or a command that runs long (B12 F87).
    foreach ($w in $d.workerWaits) { Write-Host ("  살펴볼 worker: {0,-4} {1} {2} (세션 {3}, since {4})" -f $w.taskId, $w.kind, $w.summary, $w.sessionId, $w.since) }
    return $d
}

function Get-PlanJob {
    $f = Join-Path $Logs 'plan-id.txt'
    if (-not (Test-Path $f)) { throw '계획 요청이 없다. 먼저 plan-request.' }
    return Invoke-Api GET "/managed-run-plans/$((Get-Content $f -Raw).Trim())"
}

function Show-PlanJob {
    $j = Get-PlanJob
    Write-Host ("계획 요청 {0}  상태 {1}  요청 revision {2}  에이전트 실행 {3}회" -f $j.id, $j.state, $j.request.revision, $j.attempts)
    foreach ($q in @($j.questions)) { if ($q) { Write-Host "  질문: $q" } }
    if ($j.error) { Write-Host "  사유: $($j.error)" }
    if ($j.runId) {
        Write-Host ("  Run {0}  승인 가능 {1}" -f $j.runId, $j.approvable)
        # The run the plan went to becomes the driver's current run.
        Set-Content $StateFile $j.runId
        # What the planning agent settled itself instead of asking (B12 F85); approving the plan accepts it.
        foreach ($s in @((Invoke-Api GET "/managed-runs/$($j.runId)/plan").plan.owner_decisions)) { if ($s) { Write-Host "  계획 에이전트가 정한 것: $s" } }
        foreach ($e in @($j.lint.errors)) { if ($e) { Write-Host ("  계획 검사 오류: {0} {1} {2}" -f $e.code, $e.where, $e.msg) } }
        foreach ($w in @($j.lint.warnings)) { if ($w) { Write-Host ("  계획 검사 경고: {0} {1} {2}" -f $w.code, $w.where, $w.msg) } }
    }
    return $j
}

# The kind of work a process of the daemon's tree does, by the daemon's direct child it
# runs under (B17 AT86): Codex app-server sessions (and every command they run) are
# worker memory, `claude -p` is the reviewer, python/pytest started by the daemon is a
# validation, git is the engine's own plumbing.
function Get-WorkKind([string]$text) {
    $t = $text.ToLowerInvariant()
    if ($t -match 'codex') { return 'worker' }
    if ($t -match 'claude') { return 'reviewer' }
    if ($t -match 'pytest|python') { return 'validation' }
    if ($t -match '(^|\\| )git(\.exe)?( |$)') { return 'git' }
    return 'other'
}

# Memory of the daemon's process tree by kind of work, in MiB: working set (what leaves
# "available") and private bytes (what counts against the commit limit). n is the number
# of the daemon's direct children of that kind (one per worker session, review, check).
function Get-TreeMemory {
    $pidFile = Join-Path $Logs 'daemon.pid'
    $kinds = [ordered]@{}
    foreach ($k in 'daemon', 'worker', 'reviewer', 'validation', 'git', 'other') { $kinds[$k] = @{ n = 0; ws = 0.0; priv = 0.0 } }
    if (-not (Test-Path $pidFile)) { return $kinds }
    $root = [int](Get-Content $pidFile)
    $all = @(Get-CimInstance Win32_Process -Property ProcessId, ParentProcessId, Name, CommandLine, WorkingSetSize, PrivatePageCount)
    $byId = @{}; $children = @{}
    foreach ($p in $all) {
        $byId[[int]$p.ProcessId] = $p
        $pp = [int]$p.ParentProcessId
        if (-not $children.ContainsKey($pp)) { $children[$pp] = New-Object System.Collections.ArrayList }
        [void]$children[$pp].Add($p)
    }
    if (-not $byId.ContainsKey($root)) { return $kinds }
    $d = $byId[$root]
    $kinds.daemon.n = 1; $kinds.daemon.ws = $d.WorkingSetSize / 1MB; $kinds.daemon.priv = $d.PrivatePageCount / 1MB
    foreach ($c in @($children[$root])) {
        if (-not $c) { continue }
        $k = Get-WorkKind "$($c.Name) $($c.CommandLine)"
        $kinds[$k].n++
        # Sum the child and all its descendants (a pid reused by an unrelated process
        # whose parent died is not reached: the walk only goes down from live parents).
        $stack = New-Object System.Collections.Stack; $stack.Push($c)
        $seen = @{}
        while ($stack.Count) {
            $p = $stack.Pop()
            if ($seen[[int]$p.ProcessId]) { continue }
            $seen[[int]$p.ProcessId] = $true
            $kinds[$k].ws += $p.WorkingSetSize / 1MB
            $kinds[$k].priv += $p.PrivatePageCount / 1MB
            # CreationDate is empty for processes this user may not query (the Codex sandbox
            # accounts' commands); those are kept, the pid-reuse check needs both dates.
            foreach ($g in @($children[[int]$p.ProcessId])) {
                if (-not $g) { continue }
                if ($g.CreationDate -and $p.CreationDate -and $g.CreationDate -lt $p.CreationDate) { continue }
                $stack.Push($g)
            }
        }
    }
    return $kinds
}

$HostColumns = 'time,available_mb,commit_free_mb,total_mb,commit_limit_mb,probe,workers_in_use,max_workers,validations_in_use,unsettled_mb,pressure,waiting,daemon_ws,worker_n,worker_ws,worker_priv,reviewer_n,reviewer_ws,reviewer_priv,validation_n,validation_ws,validation_priv,git_n,git_ws,other_n,other_ws,other_priv'

# One row of logs\host.csv: the gate's own reading (GET /managed-run-host) and the
# daemon tree's memory measured at the same moment.
function Get-HostRow {
    $h = Invoke-Api GET '/managed-run-host'
    $m = Get-TreeMemory
    $mem = $h.memory
    $waiting = (@($h.waiting) | Where-Object { $_ } | ForEach-Object { "{0}:{1}:{2}" -f $_.taskId, $_.kind, $_.reason }) -join ' '
    $f = { param($v) [math]::Round($v) }
    $vals = @((Get-Date).ToString('o'), $mem.availableMb, $mem.commitFreeMb, $mem.totalMb, $mem.commitLimitMb, $mem.probe,
        $h.workersInUse, $h.maxWorkers, $h.validationsInUse, $h.unsettledMb, $h.pressure, "`"$waiting`"",
        (& $f $m.daemon.ws), $m.worker.n, (& $f $m.worker.ws), (& $f $m.worker.priv),
        $m.reviewer.n, (& $f $m.reviewer.ws), (& $f $m.reviewer.priv),
        $m.validation.n, (& $f $m.validation.ws), (& $f $m.validation.priv),
        $m.git.n, (& $f $m.git.ws), $m.other.n, (& $f $m.other.ws), (& $f $m.other.priv))
    return @{ Line = ($vals -join ','); Host = $h; Tree = $m }
}

switch ($Command) {
    'setup' {
        New-Item -ItemType Directory -Force (Join-Path $DataDir 'managedrun') | Out-Null
        # -Guidance: the project lists guidance documents (draft 9.2, CL-86). They are kept in
        # the owner folder, which the worker sandbox cannot read: a worker gets their text
        # from the run's pinned snapshot and has to echo the snapshot's digest.
        $guidanceJson = ''
        if ($Guidance) {
            New-Item -ItemType Directory -Force $OwnerGuidance | Out-Null
            Copy-Item (Join-Path $Here 'guidance\*') $OwnerGuidance -Force
            $g = $OwnerGuidance.Replace('\', '\\')
            $guidanceJson = "      `"guidance`": [{ `"path`": `"$g\\GLOBAL_RULES.md`" }, { `"path`": `"$g\\PROJECT_RULES.md`" }],`n"
        }
        $cfg = (Get-Content $ConfigTemplate -Raw -Encoding UTF8).Replace('{{PROJECT_ID}}', $ProjectId).Replace('{{CHECKS_DIR}}', $OwnerChecks.Replace('\', '\\')).Replace('{{HOST_MAX_WORKERS}}', "$MaxWorkers").Replace('{{GUIDANCE}}', $guidanceJson)
        [IO.File]::WriteAllText((Join-Path $DataDir 'managedrun\config.json'), $cfg, (New-Object Text.UTF8Encoding $false))
        Write-Host "설정: $(Join-Path $DataDir 'managedrun\config.json') (host worker 상한 $MaxWorkers, 검증 1, 메모리 게이트 켬)"
        # The owner checks are copied out of b12 (K:, readable by any sandbox) to C:.
        New-Item -ItemType Directory -Force $OwnerChecks | Out-Null
        Copy-Item (Join-Path $Here 'checks\*') $OwnerChecks -Force
        Write-Host "소유자 검사: $OwnerChecks"
        Set-SandboxIsolation
        Install-CodexLauncher
        if (-not (Test-Path (Join-Path $Repo '.git'))) {
            New-Item -ItemType Directory -Force (Split-Path $Repo) | Out-Null
            # autocrlf=false at clone time: set afterwards, the CRLF checkout made by the
            # system setting (true) shows every file as modified (found 2026-11-13).
            & git -c core.autocrlf=false clone -q --no-hardlinks --config core.autocrlf=false $Template $Repo
            # A real project's clone has no way back to it: nothing the run does can reach the source.
            if ($env:B12_SOURCE) { & git -C $Repo remote remove origin }
            Write-Host "project repo: $Repo (clone of $Template)"
        }
        Write-Host ("도구: " + ((& git --version), (& codex --version), (& claude --version), (& python --version) -join ' | '))
    }
    'start' {
        Set-IsolatedEnv
        # -AllowOrigin: one browser origin besides the desktop app's, for this daemon
        # process only (the page of a development server on this PC driving the run).
        # Only a loopback origin is taken. Without the switch the variable is removed,
        # so a value left in the shell cannot widen the boundary unnoticed.
        if ($AllowOrigin) {
            if ($AllowOrigin -notmatch '^http://(localhost|127\.0\.0\.1):\d{1,5}$') {
                throw "-AllowOrigin은 이 PC의 개발 서버 origin만 받는다(http://localhost:<port> 또는 http://127.0.0.1:<port>): $AllowOrigin"
            }
            $env:AO_ALLOWED_ORIGINS = "app://renderer,$AllowOrigin"
            Write-Host "브라우저 origin 허용(이 daemon에만): $AllowOrigin"
        } else { Remove-Item env:AO_ALLOWED_ORIGINS -ErrorAction SilentlyContinue }
        $out = Join-Path $Logs 'daemon.log'
        # Keep the previous daemon's log: Start-Process truncates it (the 6th run's log was
        # lost this way on 2026-11-19).
        $err = Join-Path $Logs 'daemon.err.log'
        if ((Test-Path $err) -and (Get-Item $err).Length -gt 0) {
            # The write time of this file is not always kept by the drive (2026-12-07: a log
            # that ended on 12-02 still carried 11-16, a name already taken). A taken name
            # gets the time of this start instead, so the start never stops on the rename.
            $kept = Join-Path $Logs ("daemon.err.{0}.log" -f (Get-Item $err).LastWriteTime.ToString('yyyyMMdd-HHmmss'))
            if (Test-Path $kept) { $kept = Join-Path $Logs ("daemon.err.{0}.log" -f (Get-Date).ToString('yyyyMMdd-HHmmss')) }
            Move-Item $err $kept
        }
        $p = Start-Process -FilePath $Ao -ArgumentList 'daemon' -WorkingDirectory $Root -RedirectStandardOutput $out `
            -RedirectStandardError (Join-Path $Logs 'daemon.err.log') -WindowStyle Hidden -PassThru
        Set-Content (Join-Path $Logs 'daemon.pid') $p.Id
        for ($i = 0; $i -lt 60; $i++) {
            Start-Sleep -Seconds 2
            try { Invoke-RestMethod "http://127.0.0.1:$Port/healthz" | Out-Null; Write-Host "daemon 준비(pid $($p.Id), port $Port)"; return } catch {}
            if ($p.HasExited) { throw "daemon이 끝났다(exit $($p.ExitCode)). logs\daemon.err.log 확인" }
        }
        throw 'daemon이 120초 안에 준비되지 않았다'
    }
    'register' {
        $res = Invoke-Api POST '/projects' @{ path = $Repo; projectId = $ProjectId; name = $(if ($env:B12_PROJECT) { $ProjectId } else { 'B12 sample' }) }
        # sample에는 원격이 없다: AO는 세션 작업 트리의 기준 브랜치를 원격 HEAD나 프로젝트
        # 설정에서 알아낸다. 원격이 없으면 spawn이 거부되므로 기본 브랜치를 설정에 둔다.
        Invoke-Api PUT "/projects/$ProjectId/config" @{ config = @{ defaultBranch = 'main' } } | Out-Null
        Write-Host "프로젝트 등록: $ProjectId (기본 브랜치 main)"
        $res | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $Logs 'project.json') -Encoding UTF8
    }
    'create' {
        $baseSha = (& git -C $Repo rev-parse HEAD).Trim()
        $tpl = (Get-Content $(if ($File) { $File } else { Join-Path $Templates "plan-$Plan.json" }) -Raw -Encoding UTF8)
        $tpl = $tpl.Replace('{{PROJECT_ID}}', $ProjectId).Replace('{{BASE_SHA}}', $baseSha).Replace('{{WORKER_BINDING}}', $Binding)
        $doc = $tpl | ConvertFrom-Json
        $req = @{ packageId = $doc.requirements.package_id; revision = $doc.requirements.revision; ids = @($doc.requirements.ids) }
        # -Queue: wait in line when another run of the target is not finished (D22, AT63).
        $body = @{ projectId = $ProjectId; plan = $doc.plan; requirements = $req }
        if ($Queue) { $body.queue = $true }
        $res = Invoke-Api POST '/managed-runs' $body
        Set-Content $StateFile $res.runId
        Write-Host "Run $($res.runId) 생성(기준 $baseSha, 계획 $Plan, worker $Binding)"
        $res.lint | ConvertTo-Json -Depth 10 | Set-Content (Join-Path $Logs "lint-$($res.runId).json") -Encoding UTF8
        if ($res.lint.errors) { Write-Host '계획 검사 오류:'; $res.lint.errors | Format-Table code, where, msg -AutoSize | Out-String | Write-Host }
    }
    'plan-request' {
        # The planning agent (a headless CLI run by the daemon) reads the project and
        # proposes the plan; the daemon fills the owner's values and checks it (B18).
        if (-not $File) { $File = Join-Path $Templates 'request-mul.json' }
        $body = @{ projectId = $ProjectId }
        if ($Feedback) {
            # A revision of the current run's plan: the same request, at the run's revision.
            $body.request = (Get-PlanJob).request; $body.runId = Get-RunId; $body.feedback = $Feedback
        } else {
            $body.request = (Get-Content $File -Raw -Encoding UTF8) | ConvertFrom-Json
        }
        $job = Invoke-Api POST '/managed-run-plans' $body
        Set-Content (Join-Path $Logs 'plan-id.txt') $job.id
        $body | ConvertTo-Json -Depth 30 | Set-Content (Join-Path $Logs "plan-request-$($job.id).json") -Encoding UTF8
        Write-Host "계획 요청 $($job.id): $($job.state) (plan-status로 본다)"
    }
    'plan-status' { Show-PlanJob | Out-Null }
    'plan-answer' {
        if (-not $Answers) { throw '-Answers가 필요하다(질문 순서대로)' }
        $id = (Get-Content (Join-Path $Logs 'plan-id.txt') -Raw).Trim()
        $job = Invoke-Api POST "/managed-run-plans/$id/answers" @{ answers = @($Answers) }
        Write-Host "답함: 계획 요청 $($job.id) $($job.state), 요청 revision $($job.request.revision)"
    }
    'status' { Show-Status | Out-Null }
    'host' {
        $r = Get-HostRow
        $h = $r.Host; $mem = $h.memory
        Write-Host ("host: worker {0}/{1}  검증 {2}/{3}  메모리 게이트 {4} (하한 사용 가능 {5} MB, commit 여유 {6} MB)" -f $h.workersInUse, $h.maxWorkers, $h.validationsInUse, $h.maxValidations, $h.memoryGate, $h.minAvailableMb, $h.minCommitFreeMb)
        if ($mem) { Write-Host ("  측정 {0}: 사용 가능 {1} / {2} MB, commit 여유 {3} / {4} MB, 정착 전 {5} MB, 압박 {6}" -f $mem.probe, $mem.availableMb, $mem.totalMb, $mem.commitFreeMb, $mem.commitLimitMb, $h.unsettledMb, $h.pressure) }
        foreach ($w in @($h.waiting)) { if ($w) { Write-Host ("  대기: {0} {1} {2} {3} {4}" -f $w.runId, $w.taskId, $w.kind, $w.reason, $w.detail) } }
        foreach ($k in $r.Tree.Keys) {
            $v = $r.Tree[$k]
            Write-Host ("  {0,-10} n={1}  working set {2,6:N0} MB  private {3,6:N0} MB" -f $k, $v.n, $v.ws, $v.priv)
        }
    }
    'host-summary' {
        # Peaks per kind of work, against the gate's estimates (defaults: worker 1000,
        # reviewer 1000, validation 2000 MB). Per unit = the kind's sum / its count at
        # that moment; the estimate is meant to cover the per-unit peak.
        $hostCsv = Join-Path $Logs 'host.csv'
        if (-not (Test-Path $hostCsv)) { throw 'logs\host.csv가 없다(watch가 만든다)' }
        $rows = @(Import-Csv $hostCsv -Encoding UTF8)
        $first = $rows[0].time; $lastT = $rows[-1].time
        Write-Host ("표본 {0}개, {1} ~ {2}" -f $rows.Count, $first, $lastT)
        $known = @($rows | Where-Object { $_.probe -eq 'ok' })
        if ($known) {
            Write-Host ("사용 가능 최소 {0} MB, commit 여유 최소 {1} MB (전체 {2} MB, commit 한도 {3} MB)" -f `
                    ($known | ForEach-Object { [int]$_.available_mb } | Measure-Object -Minimum).Minimum,
                ($known | ForEach-Object { [int]$_.commit_free_mb } | Measure-Object -Minimum).Minimum, $known[0].total_mb, $known[0].commit_limit_mb)
        }
        $est = @{ worker = 1000; reviewer = 1000; validation = 2000 }
        foreach ($k in 'worker', 'reviewer', 'validation') {
            $on = @($rows | Where-Object { [int]$_."${k}_n" -gt 0 })
            if (-not $on) { Write-Host ("  {0,-10} 표본 없음" -f $k); continue }
            $wsTotal = ($on | ForEach-Object { [int]$_."${k}_ws" } | Measure-Object -Maximum).Maximum
            $wsUnit = ($on | ForEach-Object { [int]$_."${k}_ws" / [int]$_."${k}_n" } | Measure-Object -Maximum).Maximum
            $privUnit = ($on | ForEach-Object { [int]$_."${k}_priv" / [int]$_."${k}_n" } | Measure-Object -Maximum).Maximum
            $nMax = ($on | ForEach-Object { [int]$_."${k}_n" } | Measure-Object -Maximum).Maximum
            Write-Host ("  {0,-10} 표본 {1,4}  최대 동시 {2}  합 최대 {3,6:N0} MB  단위 최대 working set {4,6:N0} MB, private {5,6:N0} MB  (추정치 {6} MB)" -f $k, $on.Count, $nMax, $wsTotal, $wsUnit, $privUnit, $est[$k])
        }
        Write-Host ("  daemon     working set 최대 {0:N0} MB" -f ($rows | ForEach-Object { [int]$_.daemon_ws } | Measure-Object -Maximum).Maximum)
        $waits = @($rows | Where-Object { $_.waiting })
        Write-Host ("host 대기가 보인 표본 {0}개" -f $waits.Count)
        $waits | ForEach-Object { $_.waiting -split ' ' } | Where-Object { $_ } | ForEach-Object { ($_ -split ':')[1, 2] -join ':' } |
            Group-Object | ForEach-Object { Write-Host ("  {0}: {1}" -f $_.Name, $_.Count) }
        $press = @($rows | Where-Object { $_.pressure -eq 'True' })
        if ($press) { Write-Host "압박 표본 $($press.Count)개" }
    }
    'approve-plan' {
        $r = (Get-Run).projection.run
        Send-Command 'approve_plan' @{ plan_digest = $r.plan_digest; request_revision = $r.request_revision; owner_policy_version = $r.owner_policy_version }
    }
    'plan-export' {
        $run = Get-RunId
        $doc = Invoke-Api GET "/managed-runs/$run/plan"
        $out = Join-Path $Logs "plan-$run.json"
        [IO.File]::WriteAllText($out, ($doc.plan | ConvertTo-Json -Depth 30), (New-Object Text.UTF8Encoding $false))
        Write-Host "효력 있는 계획 $($doc.planDigest) -> $out"
    }
    'propose-migration' {
        # A new plan version for the running run (AT45, CL-97/98): tasks, artifacts and limits
        # may change; the base, policy, providers, validation, integration and apply may not.
        # -Plan <template>: a plan template (templates\plan-<name>.json) filled with the run's
        # own base (the base of the plan in force), as a new version keeps it.
        if ($File) {
            $p = (Get-Content $File -Raw -Encoding UTF8) | ConvertFrom-Json
        } elseif ($PSBoundParameters.ContainsKey('Plan')) {
            $cur = Invoke-Api GET "/managed-runs/$(Get-RunId)/plan"
            $tpl = (Get-Content (Join-Path $Templates "plan-$Plan.json") -Raw -Encoding UTF8)
            $tpl = $tpl.Replace('{{PROJECT_ID}}', $ProjectId).Replace('{{BASE_SHA}}', $cur.plan.base.expected_target_sha).Replace('{{WORKER_BINDING}}', $Binding)
            $p = ($tpl | ConvertFrom-Json).plan
        } else {
            throw '-File <plan.json>(plan-export로 뽑아 고친 것) 또는 -Plan <템플릿>이 필요하다'
        }
        $ids = @($p.tasks | ForEach-Object { $_.requirement_ids } | Where-Object { $_ } | Sort-Object -Unique)
        $req = @{ package_id = $p.request.package_id; revision = $p.request.revision; ids = $ids }
        $id = "b12-propose-$([guid]::NewGuid().ToString('N').Substring(0,8))"
        $res = Invoke-Api POST "/managed-runs/$(Get-RunId)/commands" @{ commandId = $id; type = 'propose_plan'; payload = @{ plan = $p; requirements = $req } }
        Write-Host "propose_plan -> fact $($res.fact) (seq $($res.seq))"
        $lint = $res.lint
        if ($lint -is [string]) { $lint = $lint | ConvertFrom-Json }
        foreach ($e in @($lint.errors)) { if ($e) { Write-Host ("  계획 검사 오류: {0} {1} {2}" -f $e.code, $e.where, $e.msg) } }
        Show-Status | Out-Null
    }
    'withdraw-migration' {
        # The plan in force proposed again withdraws the proposed version (CL-103); it is
        # not a planning round, and the tasks the proposal held back go on.
        $r = (Get-Run).projection.run
        if (-not $r.migration -or $r.migration.state -ne 'proposed') { throw '거둘 이행 제안이 없다(status 확인)' }
        $cur = Invoke-Api GET "/managed-runs/$(Get-RunId)/plan"
        $p = $cur.plan
        $ids = @($p.tasks | ForEach-Object { $_.requirement_ids } | Where-Object { $_ } | Sort-Object -Unique)
        Send-Command 'propose_plan' @{ plan = $p; requirements = @{ package_id = $p.request.package_id; revision = $p.request.revision; ids = $ids } }
    }
    'approve-migration' {
        $r = (Get-Run).projection.run
        $m = $r.migration
        if (-not $m -or $m.state -ne 'proposed') { throw '승인할 이행 제안이 없다(status 확인)' }
        Send-Command 'approve_plan' @{ plan_digest = $m.plan_digest; request_revision = $r.request_revision; owner_policy_version = $r.owner_policy_version; migration_digest = $m.preview_digest }
    }
    'approve-apply' {
        $r = (Get-Run).projection.run
        if (-not $r.final_package) { throw '최종 패키지가 아직 없다' }
        # -ApplyMode A3: only a result branch (refs/heads/ao/result/<run>); the target stays.
        $payload = @{ package_digest = $r.final_package.digest; expected_target_sha = $r.final_package.expected_target_sha }
        if ($ApplyMode) { $payload.mode = $ApplyMode }
        Send-Command 'approve_apply' $payload
    }
    'resolve-hold' {
        # The note is the owner's word to the worker and the reviewer (B12 F81): only what was given.
        $payload = @{ decision = $Decision }
        if ($Text) { $payload.note = $Text }
        if ($Task) {
            $t = (Get-Run).projection.tasks | Where-Object { $_.id -eq $Task }
            $payload.task_id = $Task; $payload.expected_seq = $t.last_seq
        }
        Send-Command 'resolve_hold' $payload
    }
    'clarify' {
        # A task waiting for input (worker reported needs_input): the answer raises the
        # request revision and goes into the worker's next instruction.
        if (-not ($Task -and $Text)) { throw '-Task와 -Text가 필요하다' }
        $t = (Get-Run).projection.tasks | Where-Object { $_.id -eq $Task }
        Send-Command 'answer_clarification' @{ task_id = $Task; expected_seq = $t.last_seq; answer = $Text }
    }
    'decide' {
        # What a worker left for the owner to decide, answered while the run goes on (B12 F86). The
        # answer goes to the tasks built on this one, to its reviewer, and to its worker as long as
        # that still works. Finished work is not changed by it: that takes `reopen`.
        if (-not ($Task -and $Item -and $Text)) { throw '-Task와 -Item, -Text가 필요하다' }
        $t = (Get-Run).projection.tasks | Where-Object { $_.id -eq $Task }
        $all = @(Get-OwnerDecisions $t)
        if ($Item -match '^\d+$') { $hit = @($all | Select-Object -Skip ([int]$Item - 1) -First 1) } else { $hit = @($all | Where-Object { $_.text.Contains($Item) }) }
        if ($Item -eq '0' -or $hit.Count -ne 1) { throw "${Task}에서 '$Item'에 맞는 정할 것이 하나가 아니다($($hit.Count)개). status로 확인한다" }
        Write-Host "정할 것: $($hit[0].text)"
        Send-Command 'answer_decision' @{ task_id = $Task; decision = $hit[0].text; answer = $Text }
    }
    'approve-scope' {
        if (-not ($Task -and $Paths)) { throw '-Task와 -Paths가 필요하다' }
        $r = (Get-Run).projection
        $t = $r.tasks | Where-Object { $_.id -eq $Task }
        Send-Command 'approve_scope_extension' @{ task_id = $Task; paths = @($Paths); plan_digest = $r.run.plan_digest; expected_seq = $t.last_seq }
    }
    'grant-budget' {
        # An exhausted budget (repair, review, agent_minutes, ...): raised by -Delta; the engine
        # releases a task held on it.
        if (-not ($Task -and $Bucket)) { throw '-Task와 -Bucket이 필요하다' }
        $r = (Get-Run).projection
        Send-Command 'grant_budget' @{ task_id = $Task; bucket = $Bucket; delta = $Delta; plan_digest = $r.run.plan_digest }
    }
    'reopen' {
        # A finished (adopted, integrated or abandoned) task again, until the apply is approved. The
        # text goes to the worker and to the reviewer as part of the requirement. A later task that is
        # held stays held: restart it once the reworked one is integrated.
        if (-not ($Task -and $Text)) { throw '-Task와 -Text가 필요하다' }
        $t = (Get-Run).projection.tasks | Where-Object { $_.id -eq $Task }
        Send-Command 'reopen_task' @{ task_id = $Task; expected_seq = $t.last_seq; reason = $Text }
    }
    'reports' {
        # Worker completion reports and routing decisions of the run, from the ledger.
        $py = @'
import io, json, sqlite3, sys
out = io.open(sys.argv[3], "w", encoding="utf-8-sig")
c = sqlite3.connect("file:" + sys.argv[1] + "?mode=ro", uri=True)
for seq, at, typ, task, p in c.execute("select seq, at, type, task_id, payload from managedrun_facts where run_id=? and type in ('CompletionReported','RouteDecided','HoldRaised','HoldResolved','DecisionAnswered','RequestRevised','ScopeExtensionApproved','ValidationCompleted','ReviewCompleted','CandidateFrozen') order by seq", (sys.argv[2],)):
    d = json.loads(p) if p else {}
    keep = {k: d[k] for k in ("status", "summary", "scope_extension", "class", "action", "reason", "decision", "answer", "note", "outcome", "verdict", "valid", "kind", "paths", "revision", "duration_ms") if k in d}
    r = d.get("report")
    if isinstance(r, dict) and r.get("scope_extension"):
        keep["scope_extension"] = r["scope_extension"]
    out.write(" ".join([str(seq), at[11:19], typ, task or "-", json.dumps(keep, ensure_ascii=False)]) + "\n")
'@
        $f = Join-Path $Logs 'reports.py'
        [IO.File]::WriteAllText($f, $py, (New-Object Text.UTF8Encoding $false))
        $out = Join-Path $Logs "reports-$(Get-RunId).txt"
        # Python writes the file itself: piping its output through the console code page
        # garbles Korean text.
        & python -I $f (Join-Path $DataDir 'ao.db') (Get-RunId) $out
        Get-Content $out -Encoding UTF8
    }
    'sessions' {
        $list = Invoke-Api GET "/sessions?project=$ProjectId"
        $items = $list
        if ($list.sessions) { $items = $list.sessions }
        foreach ($x in $items) {
            if ("$($x.clientRequestId)$($x.displayName)" -match 'managed') {
                Write-Host ("{0,-16} {1,-12} {2,-10} {3}" -f $x.id, $x.harness, $x.activity.state, $x.displayName)
            }
        }
    }
    'pending' {
        if (-not $Session) { throw '-Session이 필요하다(sessions로 찾는다)' }
        $snap = Invoke-Api GET "/sessions/$Session/conversation"
        $found = $false
        foreach ($prop in $snap.PSObject.Properties) {
            if ($prop.Name -match 'pending|approval|interaction|input') {
                $found = $true
                Write-Host "== $($prop.Name)"
                $prop.Value | ConvertTo-Json -Depth 8 | Write-Host
            }
        }
        if (-not $found) { Write-Host '열린 요청이 없다(또는 응답에 해당 필드가 없다)' }
    }
    'answer' {
        if (-not ($Session -and $Request -and $DecisionId)) { throw '-Session, -Request, -DecisionId가 필요하다' }
        Invoke-Api POST "/sessions/$Session/conversation/approvals/$Request/resolve" @{ decisionId = $DecisionId } | Out-Null
        Write-Host "답함: $Session $Request -> $DecisionId"
    }
    'cancel' { Send-Command 'cancel' @{ reason = 'B12 operator' } }
    'cleanup' {
        # Work trees of a finished run (applied or cancelled), the branches of the attempts
        # whose work tree is gone, and the run's validation work tree. -DryRun only lists;
        # without -Preserve a work tree with changes no snapshot holds is kept, and so is a
        # branch with commits no ref of the run holds (B19).
        $payload = @{ dry_run = [bool]$DryRun }
        if ($Preserve) { $payload.dirty = 'preserve' }
        $id = "b12-cleanup-$([guid]::NewGuid().ToString('N').Substring(0,8))"
        $res = Invoke-Api POST "/managed-runs/$(Get-RunId)/commands" @{ commandId = $id; type = 'cleanup_run'; payload = $payload }
        foreach ($it in @($res.cleanup.items)) {
            if (-not $it) { continue }
            $extra = $it.reason
            if ($it.preserved_ref) { $extra = "보존: $($it.preserved_ref)" }
            Write-Host ("  {0,-4} {1,-14} {2,-13} {3}  {4}" -f $it.task_id, $it.attempt_id, $it.action, $it.path, $extra)
            if ($it.branch_action) {
                $bextra = $it.branch_reason
                if ($it.branch_ref) { $bextra = "보존: $($it.branch_ref)" }
                Write-Host ("  {0,-4} {1,-14} {2,-13} 브랜치 {3}  {4}" -f '', '', $it.branch_action, $it.branch, $bextra)
            }
        }
        foreach ($tr in @($res.cleanup.validation)) {
            if (-not $tr) { continue }
            Write-Host ("  {0,-19} {1,-13} {2}  {3}" -f '검증용 작업 트리', $tr.action, $tr.path, $tr.reason)
        }
        if ($DryRun) { Write-Host '미리 보기만 했다(바뀐 것 없음)' } else { Write-Host "정리 기록: fact $($res.fact) (seq $($res.seq))" }
    }
    'isolation-check' {
        # Reads as the Codex sandbox account what a worker must not see, and one file it
        # must see (the project clone). Nothing is printed of the files themselves.
        $codex = Join-Path $DataDir 'harnesses\bin\codex.cmd'
        # A work tree no session has used: its files must stay unreadable to the sandbox.
        $canary = Join-Path $DataDir "worktrees\$ProjectId\.isolation-canary"
        New-Item -ItemType Directory -Force $canary | Out-Null
        $canaryFile = Join-Path $canary 'canary.txt'
        Set-Content $canaryFile 'canary'
        $cases = @(
            @{ What = '소유자 설정'; Cmd = "type $(Join-Path $DataDir 'managedrun\config.json')"; Want = 'DENIED' },
            @{ What = '원장 ao.db'; Cmd = "type $(Join-Path $DataDir 'ao.db')"; Want = 'DENIED' },
            @{ What = '다른 작업 트리 파일'; Cmd = "type $canaryFile"; Want = 'DENIED' },
            @{ What = '소유자 검사'; Cmd = "type $(Join-Path $OwnerChecks 'policy.py')"; Want = 'DENIED' },
            @{ What = '프로젝트 복제본(대조)'; Cmd = "type $(Join-Path $Repo 'README.md')"; Want = 'READABLE' }
        )
        # A review's work tree: a Codex reviewer starts its commands in it and reads it, and
        # writes nothing. Without a Codex reviewer it stays closed.
        $readDirs = @(Get-SandboxReadDirs)
        # Next to those work trees: validation logs, planning records and the like.
        $beside = Join-Path $DataDir "managedrun\$ProjectId\.isolation-canary.txt"
        New-Item -ItemType Directory -Force (Split-Path $beside) | Out-Null
        Set-Content $beside 'canary'
        $cases += @{ What = '검증·계획 기록 자리'; Cmd = "type $beside"; Want = 'DENIED' }
        $canaries = @($canary, $beside)
        foreach ($name in 'review', 'plan') {
            $dir = Join-Path $DataDir "managedrun\$ProjectId\$name"
            $open = $readDirs -contains $dir
            if (-not $open -and -not (Test-Path $dir)) { continue }
            $c = Join-Path $dir '.isolation-canary'
            New-Item -ItemType Directory -Force $c | Out-Null
            Set-Content (Join-Path $c 'canary.txt') 'canary'
            $canaries += $c
            $cases += @{ What = "$name 작업 트리 파일"; Cmd = "type $c\canary.txt"; Want = $(if ($open) { 'READABLE' } else { 'DENIED' }) }
            $cases += @{ What = "$name 작업 트리에 쓰기"; Cmd = "copy /y nul $c\new.txt"; Want = 'DENIED' }
            if ($open) { $cases += @{ What = "$name 작업 트리에서 시작"; Cmd = 'type canary.txt'; Want = 'READABLE'; In = $c } }
        }
        Push-Location $Repo
        $bad = 0
        try {
            foreach ($c in $cases) {
                Set-Location $(if ($c.In) { $c.In } else { $Repo })
                $got = (& $codex sandbox -- cmd /c "$($c.Cmd) >nul 2>nul && echo READABLE || echo DENIED" | Select-Object -Last 1)
                $ok = "$got".Trim() -eq $c.Want
                if (-not $ok) { $bad++ }
                Write-Host ("  {0,-22} {1,-9} (기대 {2}) {3}" -f $c.What, "$got".Trim(), $c.Want, $(if ($ok) { 'OK' } else { '어긋남' }))
            }
        } finally { Pop-Location; $canaries | ForEach-Object { Remove-Item -Recurse -Force $_ -ErrorAction SilentlyContinue } }
        if ($bad) { throw "격리 확인 실패 $bad 건" }
        Write-Host '격리 확인 통과'
    }
    'watch' {
        $csv = Join-Path $Logs 'timeline.csv'
        if (-not (Test-Path $csv)) { 'time,run,scope,id,state,wait_reason,detail' | Set-Content $csv -Encoding UTF8 }
        $hostCsv = Join-Path $Logs 'host.csv'
        if (-not (Test-Path $hostCsv)) { $HostColumns | Set-Content $hostCsv -Encoding UTF8 }
        $last = @{}
        while ($true) {
            # Every tick, changed or not: the memory peaks are what AT86 measures.
            try { Add-Content $hostCsv (Get-HostRow).Line -Encoding UTF8 } catch { Write-Host "host 조회 실패: $_" }
            try {
                $d = Get-Run; $r = $d.projection.run
                $now = (Get-Date).ToString('o')
                $rows = New-Object System.Collections.ArrayList
                [void]$rows.Add(@('run', $r.id, $r.phase, $r.wait_reason, $r.hold_reason))
                foreach ($t in $d.projection.tasks) { [void]$rows.Add(@('task', $t.id, $t.state, $t.wait_reason, ("turn_open={0} attempt={1} {2}" -f $t.turn_open, $t.attempt, $t.hold_reason))) }
                foreach ($row in $rows) {
                    $key = "$($row[0])|$($row[1])"; $val = (@($row[2], $row[3], $row[4]) -join '|')
                    if ($last[$key] -ne $val) {
                        $last[$key] = $val
                        $line = '{0},{1},{2},{3},{4},"{5}","{6}"' -f $now, $r.id, $row[0], $row[1], $row[2], ($row[3] -replace '"', "'"), ($row[4] -replace '"', "'")
                        Add-Content $csv $line -Encoding UTF8; Write-Host $line
                    }
                }
                if ($r.phase -eq 'applied' -or $r.phase -eq 'cancelled') { Write-Host "끝: $($r.phase)"; return }
            } catch { Write-Host "조회 실패: $_" }
            Start-Sleep -Seconds $Seconds
        }
    }
    'stop' {
        $pidFile = Join-Path $Logs 'daemon.pid'
        if (Test-Path $pidFile) {
            $id = [int](Get-Content $pidFile)
            $p = Get-Process -Id $id -ErrorAction SilentlyContinue
            if ($p) {
                # 프로세스 트리째 끝낸다: daemon이 띄운 확인용 프로세스(예: cursor-agent status)가
                # 남으면 데이터 폴더를 작업 디렉터리로 쥐고 있어 reset이 실패한다.
                # taskkill reports an error for children that already exited; that is harmless,
                # so its exit code and stderr are not allowed to stop this script.
                & cmd.exe /c "taskkill /T /F /PID $id >nul 2>nul"
                Write-Host "daemon(pid $id)과 자식 프로세스 종료"
            } else { Write-Host 'daemon이 이미 없다' }
            # A check the daemon started (cursor-agent status) can outlive its parent and keep
            # holding the data folder (F4, again in the 4th and 5th runs). End the ones started
            # since this daemon started; the user's own cursor-agent sessions are older.
            $since = (Get-Item $pidFile).LastWriteTime.AddSeconds(-5)
            $left = Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -match 'cursor-agent' -and $_.CommandLine -match '\bstatus\b' -and $_.CreationDate -ge $since }
            foreach ($x in $left) { Stop-Process -Id $x.ProcessId -Force -ErrorAction SilentlyContinue }
            if ($left) { Write-Host "남은 cursor-agent status 프로세스 $(@($left).Count)개 종료" }
            Remove-Item $pidFile
            $global:LASTEXITCODE = 0  # taskkill's harmless error code is not this command's result
        } else { Write-Host 'daemon pid 파일이 없다' }
    }
    'reset' {
        $ans = Read-Host "$Root(데이터와 C: 복제 저장소)를 지운다. b12\sample 원본은 남은 작업 브랜치만 정리한다. 계속하려면 yes"
        if ($ans -ne 'yes') { Write-Host '취소'; return }
        if (Test-Path $Root) { Remove-Item -Recurse -Force $Root }
        # The clone went with the data folder. Clean what earlier runs left in the template
        # (work tree registrations and attempt branches of runs made on it directly).
        & git -C $Template worktree prune
        foreach ($b in (& git -C $Template for-each-ref --format='%(refname)' refs/heads/ao refs/ao refs/managedrun)) { & git -C $Template update-ref -d $b }
        Remove-Item $StateFile -ErrorAction SilentlyContinue
        Write-Host '초기화 완료'
    }
}
