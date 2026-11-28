# B19 — 끝난 Run의 작업 트리 정리

문서 버전: 0.1.0
작성일: 2026-11-19 (KST)
근거: 초안 v0.2 §13.3(정리 전 보존), AT20, `clarification_log.md` CL-78, `b12_runbook.md` 16절

## 1. 목적과 범위

실측을 거듭하면 attempt마다 작업 트리와 세션이 남는다. 7차 실측에서는 통합이 끝난 Codex 세션 2개가 약 830 MB를 쥔 채 떠 있었다. 끝난 Run의 작업 트리를 소유자 명령으로 지운다. 지워도 증거(스냅숏, 통합·적용 ref)는 남아야 하고, 어디에도 저장되지 않은 변경은 잃지 않아야 한다.

범위 밖: 검증용 작업 트리(`<data>/managedrun/<project>/validation/pool/<run>`), attempt 브랜치(`ao/mr/<attempt>`), 오래된 Run의 자동 정리, 진행 중인 Run의 부분 정리.

## 2. 결정 (CL-78)

| 항목 | 결정 |
|---|---|
| 대상 | 단계가 `applied` 또는 `cancelled`인 Run만. 그 밖에는 `ErrInvalidState`(API 409 `MANAGED_RUN_PRECONDITION`) |
| 무엇을 지우나 | 그 Run의 attempt 작업 트리(시작된 것만). AO에서는 그 attempt의 세션을 끝내고 작업 트리를 지운다 |
| 저장 여부 판단 | 지우기 전에 후보 동결과 같은 방식(같은 게이트)으로 작업 트리를 다시 읽는다. 변경이 없거나 그 tree가 attempt의 마지막 스냅숏 tree와 같으면 저장된 것이다 |
| 저장 안 된 변경 | 기본 `keep`: 작업 트리를 남기고 이유를 보인다. `preserve`: `refs/ao/runs/<run>/preserved/<attempt>`에 커밋으로 남긴 뒤 지운다 |
| 게이트가 뺀 파일 | 빌드 출력·대용량처럼 게이트가 제외한 파일만 남았으면 작업 트리와 함께 지운다. 비밀 패턴에 걸린 파일이 있으면 커밋하지 않고 작업 트리를 남긴다 |
| 도는 세션 | worker 세션이 `busy`면 남긴다(취소된 Run에서 turn이 아직 돌 수 있다) |
| dry-run | 같은 판단을 하고 결과만 돌려준다. 사실·ref·파일을 바꾸지 않는다 |
| 기록 | 사실 `WorkspacesCleaned`(항목별 `removed`·`kept`·`gone`, 이유, 보존 ref). 같은 command ID의 반복은 같은 사실과 같은 보고 |
| 허용 동작 | 끝난 Run의 `allowed_actions`는 `cleanup_run` 하나다 |
| 건드리지 않는 것 | 대상 저장소의 작업 트리와 브랜치, `refs/ao/runs/<run>/*`, attempt 브랜치 |

## 3. 구성

| 위치 | 내용 |
|---|---|
| `managedrun/engine/cleanup.go` | `Controller.Cleanup(ctx, principal, CleanupCmd{RunID, DryRun, Dirty}) (fact.Fact, CleanupReport, error)` |
| `managedrun/fact` | `WorkspacesCleaned`, `CleanupItem`, `ActionCleanupRun` |
| `managedrun/engine/ports.go` | `WorkspaceInfo.AttemptID`(정리가 `Remove`에 넘긴다) |
| AO `adapters/managedrunsession` | `Adapter.Remove`: 살아 있는 세션이면 작업 트리를 HEAD로 비우고(`reset --hard`, `clean -fdx`) 세션을 끝낸다. 디렉터리가 남으면 `git worktree remove --force`. 세션의 작업 트리가 아닌 경로는 거부. 반복 가능 |
| AO `service/managedrun` | 명령 `cleanup_run`, 응답 `cleanup`(`dry_run`, `items`) |
| HTTP | `POST /api/v1/managed-runs/{runId}/commands`의 `type`에 `cleanup_run`, 응답 `cleanup`. loopback만(CL-59) |
| 드라이버 | `b12.ps1 cleanup [-DryRun] [-Preserve]` |
| patch | `upstream/patches/b19_managedrun_cleanup_host_tuning.patch`(b18 위 증분, 10개 파일. CL-77의 게이트 보정 포함) |

작업 트리를 비우는 이유: AO는 세션을 끝낼 때 변경이 있는 작업 트리를 남긴다. 엔진이 이미 저장을 확인했으므로 adapter가 비운 뒤 끝낸다.

## 4. 시험과 결과 (2026-11-19)

| 시험 | 확인한 것 |
|---|---|
| `TestCleanupRemovesSavedWorkTrees` | 끝나지 않은 Run 거부, dry-run이 아무것도 바꾸지 않음, 저장된 작업 트리 삭제, 대상·스냅숏 불변, 같은 ID 반복, 다시 하면 `gone` |
| `TestCleanupKeepsOrPreservesUnsavedWork` | 스냅숏 뒤의 변경은 `kept`, `preserve`면 ref에 남기고 삭제, 빌드 출력만 있는 작업 트리는 삭제 |
| `TestCleanupCancelledRun` | 취소된 Run, 도는 세션은 `kept`, 그 뒤 `preserve` |
| `TestRemoveEndsTheSessionAndItsWorkTree`(AO) | 세션 종료 + 삭제, attempt 없는 요청·다른 경로 거부, 브랜치 유지, 반복, 세션이 먼저 끝나 남은 디렉터리 삭제 |
| `TestServiceRunsFromCreateToApplied`, `TestServiceRunsOnSQLiteLedger`(AO) | 적용 전 거부(409), dry-run(사실 없음), 정리, 같은 ID 반복. 메모리 원장과 SQLite 원장 |
| 실제 daemon(B12 7차) | dry-run 2건 `would_remove` → 정리 2건 `removed`, ref 9개 그대로, `main` 그대로, 다시 보면 `gone` |

Windows 전체 회귀: `managedrun\scripts\b19_verify_windows.cmd`(`evaluation_plan.md` 6.16절).

## 5. 한계

- 실제 daemon에서 본 것은 저장된 작업 트리의 삭제뿐이다. `preserve`와 `kept`는 시험으로만 확인했다.
- 검증용 작업 트리와 attempt 브랜치는 남는다.
- 화면에서의 정리는 없다(B10). 지금은 드라이버나 API로만 한다.
- HTTP 계층의 응답 `cleanup` 필드만 따로 보는 시험은 없다(서비스 시험과 실제 daemon으로 확인).
