# B19 — 끝난 Run의 작업 트리 정리

문서 버전: 0.2.0
작성일: 2026-11-19 (KST), 갱신 2026-12-08(6절: attempt 브랜치와 검증용 작업 트리, CL-119)
근거: 초안 v0.2 §13.3(정리 전 보존), AT20, `clarification_log.md` CL-78·CL-119, `b12_runbook.md` 16절

## 1. 목적과 범위

실측을 거듭하면 attempt마다 작업 트리와 세션이 남는다. 7차 실측에서는 통합이 끝난 Codex 세션 2개가 약 830 MB를 쥔 채 떠 있었다. 끝난 Run의 작업 트리를 소유자 명령으로 지운다. 지워도 증거(스냅숏, 통합·적용 ref)는 남아야 하고, 어디에도 저장되지 않은 변경은 잃지 않아야 한다.

범위 밖: 오래된 Run의 자동 정리, 진행 중인 Run의 부분 정리. 검증용 작업 트리(`<data>/managedrun/<project>/validation/pool/<run>`)와 attempt 브랜치(`ao/mr/<attempt>`)는 처음에는 범위 밖이었고 2026-12-08에 넣었다(6절).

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
| 건드리지 않는 것 | 대상 저장소의 작업 트리와 브랜치, `refs/ao/runs/<run>/*`. attempt 브랜치는 6절의 조건에서만 지운다 |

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
- ~~검증용 작업 트리와 attempt 브랜치는 남는다.~~ 2026-12-08에 넣었다(6절).
- 화면에서의 정리는 없다(B10). 지금은 드라이버나 API로만 한다.
- HTTP 계층의 응답 `cleanup` 필드만 따로 보는 시험은 없다(서비스 시험과 실제 daemon으로 확인).

## 6. attempt 브랜치와 검증용 작업 트리 (2026-12-08, CL-119, b52)

12차 실측의 대상 저장소에는 정리 뒤에도 attempt 브랜치 7개와 검증용 작업 트리 1개가 남아 있었다. 같은 명령 `cleanup_run`이 함께 정리한다. 이미 정리한 Run에 다시 보내면 남은 것을 지운다.

| 항목 | 결정 |
|---|---|
| 언제 브랜치를 보나 | 그 attempt의 작업 트리가 없을 때(이번 정리가 지웠거나 이미 없음). 작업 트리를 남기면 브랜치도 그대로 |
| 지우는 브랜치 | 자기 것이 없는 브랜치: 끝이 attempt의 기준 커밋이거나, 끝의 tree가 마지막 스냅숏의 tree이거나, 기준 위의 커밋이 모두 `refs/ao/runs/<run>/*`에서 닿는다 |
| 자기 커밋이 있는 브랜치 | 기본 `keep`: 남기고 이유를 보인다. `preserve`: `refs/ao/runs/<run>/branches/<attempt>`에 끝을 남긴 뒤 지운다 |
| 체크아웃된 브랜치 | 다른 작업 트리에 체크아웃돼 있으면 무엇을 골랐든 남긴다. 디렉터리가 없는 등록 항목은 체크아웃으로 치지 않는다 |
| 지우는 방법 | `update-ref -d <ref> <본 값>`: 본 뒤에 움직였으면 남긴다 |
| 검증용 작업 트리 | `validation/pool/<run>`을 `git worktree remove --force`로 지운다. 검증 로그(`validation/logs`)는 남긴다. 지우지 못하면 남기고 이유를 보인다 |
| dry-run | 같은 판단을 하고 `would_remove`·`kept`·`gone`만 돌려준다 |
| 기록 | 항목의 `branch`, `branch_action`, `branch_reason`, `branch_ref`·`branch_commit`. 검증용 작업 트리는 `validation`(경로, 한 일, 이유)에 따로 |

구성: `managedrun/engine/cleanup.go`(`cleanupBranch`, `branchHeld`, `cleanupValidation`), `managedrun/fact`(`CleanupItem`의 브랜치 칸, `CleanupTree`, `WorkspacesCleanedPayload.Validation`), `managedrun/validate`(`Runner.PoolDir`, `RemovePool`), AO `service/managedrun`(`LastCleanup.Validation`), 화면의 정리 결과(브랜치 줄, 검증용 작업 트리 줄, 남긴 브랜치 목록)와 확인 문구, 드라이버 `cleanup` 출력. patch `upstream/patches/b52_managedrun_cleanup_branches_validation.patch`.

시험: `TestCleanupRemovesSavedWorkTrees`(브랜치·검증용 작업 트리의 dry-run과 삭제, worker가 commit한 브랜치도 스냅숏과 같은 내용이면 삭제, 등록된 작업 트리가 대상 하나만 남음, 반복·재정리), `TestCleanupKeepsOrPreservesABranchOfItsOwn`(남긴 작업 트리의 브랜치는 보지 않음, 자기 커밋이 있는 브랜치는 남김, 체크아웃된 브랜치는 남김, `preserve`는 ref로 옮기고 삭제), AO `TestServiceRunsFromCreateToApplied`·`TestServiceRunsOnSQLiteLedger`(명령과 기록), 화면 시험 2건. 결과는 `evaluation_plan.md` 6.62.

도중에 죽은 검증이 남긴 일회용 작업 트리와 임시 폴더는 12-10부터 Run별 폴더(`validation/ws/<Run>/<검증 ID>`, `validation/tmp/<Run>/<검증 ID>`)에 있어 정리가 함께 지우고 한 줄씩 보고한다(CL-126). 같은 Run의 다음 검증 직전에도 지운다.

한계: 검증 로그와 리뷰 폴더는 남는다. 옛 자리(`validation/ws/<검증 ID>`)에 남아 있던 것은 찾지 않는다. AO에서 끝난 세션을 되살릴 때 브랜치가 없는 경우의 동작은 확인하지 않았다.
