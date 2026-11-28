# AgentO 인계 문서 (새 세션은 이것부터 읽는다)

기준: 2026-11-28 갱신. 마지막 작업은 2026-11-28 b44(계획 이행 AT45)와 9차 실측(계획 이행·재구성, F22 고침).
보고는 한국어. 개발 보고 끝에는 `PROJECT_RULES.md`의 진척 블록(20칸 막대)을 붙인다.

## 0. 30초 요약

- 무엇: AO(Agent Orchestrator) v0.14.7 위에 "관리 실행(managed run)"을 얹는다. 승인된 계획 → worker(Codex)에게 태스크 분배 → 실제 검증 + 독립 리뷰(`claude -p`) → 사용자 승인 뒤 로컬 대상 브랜치에 적용.
- 진척: P0 **91.63%** (Σ 2932/3200, 가중 32), 수용 시험 **84%** (통과 72 · 부분 18 · 후속 4 · AO 2). 정본 `rd/progress.md`.
- 사용자 목표(11-19): P0 90% → 달성. 다음 목표는 아직 사용자가 정하지 않았다. 11-28에 사용자가 "AT45 시작"을 골라 계획 이행을 넣고(b44), 9차 실측으로 확인했다.
- 실측(B12 real run) 9회 완료. 마지막 9차 = run-11c438beaa60(계획 이행 + 재구성), 적용 main=478dfa2(소유자 commit 8fc1d15 위). 7·8차 데이터는 `C:\Users\user\.ao-e2e.run7-8`.
- 시험 daemon: 9차 뒤 pid 38652로 떠 있을 수 있다(이 세션의 PowerShell에서 띄워 세션과 함께 죽는다). 새 세션은 `b12.ps1 status`로 확인.

## 1. 어디에 무엇이 있나

| 무엇 | 위치 | 메모 |
|---|---|---|
| 도메인 엔진(Go, 표준 라이브러리만) | `managedrun/` (원본) | 패키지: engine, planner, router, review, validate, apply, finalpkg, guidance, hostcap, sched, fact, … |
| AO 체크아웃 | `upstream/agent-orchestrator` | detached `e16e6f002`, **모든 AO 변경이 커밋 안 된 상태로 들어 있음**. 여기서 `git reset`/`rm`/`checkout .` 금지 |
| AO 변경 기록 | `upstream/patches/*.patch` (34개, 순서대로 누적) | b01 → b15a → b15b → b16 → b12prep → f14 → b17 → b18 … b44 |
| AO 쪽 managedrun 사본 | `upstream/agent-orchestrator/managedrun` | 원본의 `robocopy /MIR` 사본. patch에는 안 들어감 |
| patch 작업용 임시 worktree | `%TEMP%\ao-b18-base-005645` | commit 이력 baseline, b18 … b44 (HEAD `84e4f3f00`). git은 `-c safe.directory=*` 필요. **TEMP 정리 시 사라질 수 있음** → 사라지면 `package_check.sh`로 재구성 |
| 재빌드 검증 | `managedrun/scripts/package_check.sh` | 깨끗한 e16e6f002 + patch 33개 + 모듈 사본 → 임시 worktree와 같은 트리 해시, ao.exe 빌드. 임시 폴더 빌드는 `-buildvcs=false` |
| 실측 드라이버 | `b12/b12.ps1`, 빌드 `b12/bin/ao.exe`(11-28 13:18, b44 + F22 정리 고침) | 명령: setup(-Guidance, -MaxWorkers), start, stop, status, watch, plan-request/plan-status/plan-answer, create(-Queue), approve-plan, plan-export, propose-migration -File, approve-migration, approve-apply(-ApplyMode A1/A2/A3), resolve-hold, clarify, approve-scope, cleanup, host, host-summary, isolation-check, reports |
| 실측 데이터 | `C:\Users\user\.ao-e2e` (포트 3911) | 9차 데이터가 여기 있음 → **다음 실측 전 `Rename-Item`으로 보관**(.ao-e2e.run9 등). run1/3/4/5/6, run7-8은 이미 보관됨 |
| 샘플 대상 repo | `C:\Users\user\.ao-e2e\repo\sample` | 9차 새 clone. main=478dfa2(adc82b5 → 소유자 commit 8fc1d15 → 9차 결과 4개) |
| 회귀 스크립트 | `managedrun/scripts/b36_verify_windows.cmd`(최신), 약 45분 | `Start-Process`로 분리 실행, 로그는 옆 `.log` |

## 2. 문서 지도 (`rd/`)

- `progress.md` — 진척 정본(항목별 %, 남은 것, 우선순위, 변경 이력). 진척 바뀌면 먼저 이걸 고친다.
- `evaluation_plan.md` — AT 대응표(4절), 집계(5절), 실기·실측 기록(6.x; 최신 6.40 8차, 6.41 F18 안내, 6.42 재구성, 6.43 계획 이행, 6.44 9차).
- `b12_runbook.md` — 실측 절차. 8절 결함 F1~F18, 17절 운영 절차, 18절 8차 실측, 19절 9차(F19~F22).
- `clarification_log.md` — 결정 CL-01..CL-102, 미결 OQ. 새 결정은 CL-103부터.
- 단계 설계: `at45_plan_migration_design.md`(계획 이행), `b15_session_port_design.md`, `b16_daemon_api_design.md`, `b17_host_capacity_design.md`, `b18_plan_agent_design.md`, `b19_cleanup_design.md`, `b10_ui_design.md`, `b11_remote_contract_design.md`, `f12_worker_read_isolation.md`, `f14_escalation_review.md`.
- 원 설계 초안: `reference/agent_orchestrator_design_draft_v0_2.md` (백로그 §18, P0 완료 정의 §20.1, 재구성 §8.5, 기준 동기화 §8.6).
- 요구·분해: `requirements.md`, `if_list.md`, `uf.md`, `uf_if_coverage_review.md`.

## 3. 항목별 상태 (2026-11-28, 가중 · 진척 · 남은 것)

| 항목 | 가중 | % | 남은 것 |
|---|---|---|---|
| B00 조사 | 1 | 100 | — |
| B01 사실·도출 | 2 | 95 | CDC trigger(`session_updated`) |
| B02 규칙·계획 스키마 | 2 | 91 | 지침 재고정·영향 계산(AT08), 태스크별 근거 의존 stale, 계획 에이전트에 지침 전달 |
| 계획 에이전트(B18) | 2 | 93 | 질문·재계획의 실제 CLI 확인, 화면에서 보낸 계획 요청의 실제 실행 |
| B03 승인·명령 경계 | 1 | 95 | 기기별 주체(P1) |
| B04 dispatcher·예산 | 2 | 92 | 자원 상한 측정(AT66), 대기열 차례의 실측 |
| B05 worktree·통합 | 2 | 98 | 재구성의 충돌·검증 실패 경로 실측, 충돌 해결 worker, §8.6 선택적 기준 동기화 |
| B06 검증 runner | 2 | 91 | 비동기 검증, 긴 경로·LFS(AT77) |
| B07 리뷰 | 2 | 95 | 실제 리뷰어 오류에서 재리뷰, 통합 리뷰 실측 |
| B08 적용 | 2 | 97 | 적용 도중 daemon 정지 실측, 화면의 A3 승인 길 |
| B09 라우터·복구·정리 | 3 | 92 | 이행의 실제 안전 지점 대기·화면 승인, 이행 미리보기 F19·F20, 계획 에이전트의 이행안, worker 작업 중 daemon 재시작 실측, 실제 한도 인계, AT75, 통합 충돌 worker, 검증용 worktree·attempt 브랜치 정리 |
| B10 UI | 3 | 90 | Electron 앱 실행, **화면 승인으로 Run 진행 실측**, 실패 검증·지적 있는 Run 표시 |
| B11 원격 계약 | 2 | 86 | 다른 기기 실접속, AO 기존 원격 경로의 관리 세션 범위 검사, artifact 원격 다운로드 |
| B12 수용·패키징 | 2 | 71 | **실패 0 전체 회귀**(V3 차단), Claude worker(ACP), 한도·회전 실측, host 대기·계획 질문 실측, Electron 포장, updater·데이터 분리(AT35) |
| B15 실행 경계 | 2 | 91 | 관리 밖 세션 실경고, 다른 provider 상승 차단, F15(위험 요약에 sandbox 밖 명령), 사용자 프로필 자격 증명 파일 격리 |
| B16 API·알림 | 1 | 92 | 계획 승인 대기 알림, SSE(지금 5초 폴링) |
| B17 host 게이트 | 1 | 99 | 실제 Run의 host 대기 |

## 4. 다음 개발 방향 (권장 순서)

진척 숫자를 가장 많이 올리는 것은 "실측"(사용자 승인 필요)이고, 승인 없이 할 수 있는 것은 "기능 공백"이다. 둘을 섞어 진행한다.

### A. 사용자 결정이 먼저 필요한 것 (세션 시작 시 물어볼 것)
1. **다음 목표 설정** (95%? 특정 마감?).
2. **V3 백신 결정**: AhnLab V3가 AO 사본 빌드의 `engine.test.exe`를 막는다("Access is denied", 경로 해시가 다른 바이너리만). 실패 0 전체 회귀(B12, AT36)가 이것 때문에 없다. 선택지: Go 빌드 temp 폴더 예외 등록 / V3 탐지 로그 확인. **AV 설정은 절대 직접 바꾸지 않는다.**
3. **10차 실측 승인** (approve-plan, approve-apply 각각 묻기). 9차(11-28)에서 계획 이행과 대상 이동 뒤 재구성은 확인했다(6.44). 10차 후보(9차에서 안 본 것 포함):
   - 대상 이동 뒤 재구성(b43)을 실제 daemon에서: 계획 승인 → 적용 대기 중 sample main에 소유자 commit → approve-apply 거부 → 자동 재구성 → 새 패키지 → 재승인 적용.
   - 화면(UI)에서 승인 버튼으로 Run 진행 (개발 서버 origin을 시험 daemon에 허용해야 함 → **매번 사용자 승인**, 11-19 승인은 1회용이었음).
   - 관리 밖 세션 경고(AT49 나머지), F13 재발 여부(`ao report` 없음), host 대기.
   - 계획 이행의 안전 지점 대기: 영향 태스크의 turn이 열린 채로 `approve-migration`(9차는 승인 때 열린 turn이 없었다). 화면에서 이행 승인. **approve-migration도 구독 사용을 늘리므로 매번 묻는다.**
   - 재구성의 충돌 경로(소유자 commit이 Run 결과와 같은 파일을 고침).
4. Claude worker(ACP 런타임 다운로드 필요) 실측 여부.

### B. 승인 없이 진행 가능한 기능 공백 (우선순위 순)
1. ~~B09 계획 이행 AT45~~ — 11-28 끝남(b44, 6.43, 9차 6.44). 후속: 9차에서 찾은 F19(도는 Run에서 미리보기가 자주 바뀜 → 제안 중 영향 태스크 멈춤 검토), F20·F21(표시), 화면의 이행 미리보기 표시(B10), 계획 에이전트가 실행 중 Run의 이행안을 만드는 경로(AO `planning.go`, CL-95 확장).
2. **B05/B09 통합 충돌 해결 worker** — 재구성(TargetRebaseFailed)이나 통합 충돌 시 worker에게 충돌 해결 태스크를 주는 경로. 지금은 실패 안내 후 되돌림만.
3. **B15 F15** — 위험 요약에 sandbox 밖 명령 표시. 작은 항목.
4. **B02 지침 재고정·영향 계산(AT08)**, 계획 에이전트 brief에 지침 포함.
5. **B16 계획 승인 대기 알림**(세션 없는 알림 종류).
6. B09 검증용 worktree·attempt 브랜치 정리.
7. 문서 정리(진척 미반영): `managedrun/README.md` 4절이 11-13에 멈춤, AT08·AT56 담당 "B13" 번호 겹침.

## 5. 작업 절차 (새 패치 하나를 만드는 법)

1. 엔진 변경은 `agentO\managedrun`(원본)에서 하고 시험한다.
2. `robocopy <agentO>\managedrun <AO>\managedrun /MIR`로 AO 사본에 맞춘다.
3. AO 쪽 변경은 `upstream\agent-orchestrator`에서 하고, 바뀐 파일을 **명시적 목록으로** 임시 worktree에 복사 → commit `b45: ...` → 직전 commit 대비 diff를 `git diff HEAD~1 HEAD --output=upstream/patches/b45_managedrun_<이름>.patch`로 저장(PowerShell 5.1 `Set-Content`에는 utf8NoBOM이 없다). (`git status`는 untracked `service/managedrun` 디렉터리를 한 줄로 보여 주므로 status 기반 루프는 파일을 놓친다.)
4. `package_check.sh e16e6f002 <worktree HEAD>`로 patch 35개 재구성 해시 일치 확인(Git Bash, 백그라운드로).
5. ao.exe 재빌드: AO `backend`에서 `GOTOOLCHAIN=auto go build -o K:\01.workspace\AI_workspace\agentO\b12\bin\ao.exe ./cmd/ao`. 프런트는 `frontend`에서 typecheck + 해당 vitest.
6. 결정은 `clarification_log.md`(CL-103~), 시험·실측은 `evaluation_plan.md` 6.44~, 진척 바뀌면 `progress.md` 표·합계·마일스톤·이력.

## 6. 함정 모음 (반드시 지킬 것)

- **승인 경계**: approve-plan(구독 사용량 시작)과 approve-apply(대상 브랜치 변경)는 매번 사용자에게 묻는다. 원격 push·외부 게시·방화벽 변경 금지.
- 적용 경로를 사용자에게 말하기 전에 **코드를 확인**한다(F18: A3로 될 거라 잘못 안내한 적 있음).
- 시험 daemon은 PowerShell 도구에서 띄우면 세션과 함께 죽는다 → 세션 시작 시 `b12.ps1 status`로 확인하고 필요하면 `start`.
- daemon이 도는 중에 `b12.ps1 setup` 금지. `b12.ps1 stop`을 `2>&1`과 함께 부르지 말 것(중단되어 daemon이 남음). 파이프로 묶인 백그라운드 루프가 남아 있으면 daemon 건드리기 전에 정리(대기 중이던 `cancel`이 발사된 적 있음).
- 회귀 스크립트가 도는 동안 AO·모듈 소스 수정 금지(중간 수정으로 한 번 망침). 죽일 때 `taskkill /PID <cmd pid> /T /F`.
- 엔진 시험은 도구 10분 제한 때문에 나눠 돌린다(다른 무거운 작업 없이): 비엔진 패키지 / `go test ./engine/ -skip '^TestE2E'`(~185s) / `-run '^TestE2E[A-M]'`(~390s) / `-run '^TestE2E[N-R]'`(~500s) / `-run '^TestE2E[S-Z]'`(~230s). 11-28 이 PC에서는 11-20의 약 2배가 걸렸다: N–Z를 한 번에 돌리면 go test 기본 10분 제한에 걸린다. 긴 묶음은 `-timeout 40m`과 백그라운드로.
- K:는 exFAT: 심볼릭 링크 없음(npm은 `npm ci --install-links`, `packages\product-ui`는 별도 `npm ci`), git 소유권 문제(`safe.directory`), ACL 보호 불가. AO 데이터는 그래서 C:에 둔다.
- 임시 worktree는 `-c core.autocrlf=false`로 만든다(LF patch).
- bash heredoc은 `\\`를 `\`로 접는다 → 백슬래시 든 Go/py/.cmd는 Write/Edit 도구로 쓴다(Python 생성 시 raw string).
- 사용자 전역 git ignore가 `.claude/settings.local.json`을 무시 → 시험은 XDG_CONFIG_HOME/HOME 격리.
- 알려진 무관 실패: AO `codexappserver` 52개(POSIX 경로), `httpd/controllers` 4개, 프런트 vitest 189/9555(심볼릭·mac 경로·한국어 로캘), 가끔 흔들리는 `TestACPReplayProjectsExactlyOnceAcrossDaemonRestarts`, `TestSend_NoEnterNudgeAfterTheOperatorTypes`, `TestSpawn_UnconfirmedNativeModelPreventsTask`.
- 격리(F12/F14): b12 setup이 `C:\Users\user\.ao-e2e\data`·`owner`에 CodexSandboxUsers 읽기 거부 ACL을 건다(목록 권한은 조상에 허용). `isolation-check`로 확인. Codex worker는 approval=never + workspace-write로 고정(f14 patch).
- 사용자 프로필의 `~/.codex/auth.json`, `~/.claude/.credentials.json` 거부는 아직 사용자 결정 미정.

## 7. 새 세션 시작 체크리스트

1. 이 문서 → `rd/progress.md` 2·3절 → 해야 할 일 관련 설계 문서만 읽는다.
2. `Test-Path $env:TEMP\ao-b18-base-005645` (없으면 `package_check.sh` 방식으로 재구성).
3. `b12\b12.ps1 status` (daemon 상태). 실측 예정이면 `.ao-e2e`를 먼저 보관.
4. 사용자에게 4.A의 결정 사항 중 필요한 것을 묻고, 4.B에서 다음 작업을 고른다.

## 8. 진척 블록 (현재)

```text
진척 (설계 P0 대비, rd/progress.md 2026-11-28)
P0 전체   [██████████████████░░]  92%  (+1, 91.34 → 91.63%)
수용 시험 [█████████████████░░░]  84%  통과 72 · 부분 18 · 후속 4 · AO 2
이번 변경: 9차 실측(계획 이행·재구성 실제 확인), B09 91→92, B05 97→98, B12 69→71, F22 고침
다음 우선: 목표 재설정·V3 결정 → F19 이행 미리보기 안정화 → 통합 충돌 해결 worker → 10차 실측(화면 승인·안전 지점 대기)
```
