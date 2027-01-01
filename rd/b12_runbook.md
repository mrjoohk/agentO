# B12 실측 운영 절차 — 실제 AO daemon과 실제 CLI로 관리 실행 하나를 끝까지

문서 버전: 0.1.0  
작성일: 2026-11-13 (KST)  
입력: 백로그 B12, `m0_upstream_findings.md` 5절(남은 실측 항목), `clarification_log.md` OQ-02~05, `b16_daemon_api_design.md`  
도구: `agentO\b12\` — `b12.ps1`(드라이버), `bin\ao.exe`(B01~B16 patch를 넣어 빌드), `sample\`(대표 프로젝트), `templates\`(설정·계획)

## 1. 목적

지금까지 엔진·adapter·서비스는 가짜 worker와 가짜 리뷰어로만 끝까지 돌았다. B12의 첫 실측은 **격리된 실제 AO daemon**에서 **실제 Codex worker(Chat)**와 **실제 Claude 리뷰어(`claude -p`)**로 Run 하나를 계획 승인부터 로컬 적용까지 돌리고, 아래 3절의 값을 잰다.

## 2. 준비 상태 (2026-11-13 사전 점검 결과)

| 항목 | 상태 |
|---|---|
| `ao.exe` | `b12\bin\ao.exe` (Go 1.27.1, 체크아웃 + B01·B15a·B15b·B16 + worker 권한 모드 설정) |
| 격리 | `AO_DATA_DIR=C:\Users\user\.ao-e2e\data`, `AO_RUN_FILE=C:\Users\user\.ao-e2e\running.json`, 포트 3911. 사용자 `~/.ao`는 없고 건드리지 않는다. named pipe 이름은 `-ao-e2e`로 갈린다 |
| 데이터 위치를 K:가 아닌 C:로 둔 이유 | K:는 exFAT(소유자 기록 없음)이라 AO의 Codex 계정 폴더 권한 검사를 통과하지 못한다. `%LOCALAPPDATA%`·`%TEMP%`도 상위 ACL 때문에 실패한다. `C:\Users\user\<새 폴더>`는 통과한다(소스 조사) |
| 바깥으로 나가는 것 | 원격 telemetry·업데이트 확인·harness 설치·tracker는 환경 변수로 끈다. **끌 수 없는 것**: daemon 시작 때 가격표를 GitHub(raw.githubusercontent.com)에서 받는 GET 하나. 사용자 정보는 보내지 않는다 |
| CLI | `claude` 2.1.138, `codex` 0.115.0 — 격리 daemon에서도 둘 다 `authorized`(각자의 `~/.claude`, `~/.codex` 로그인을 쓴다) |
| Claude를 worker로 쓰기 | **지금은 불가.** Claude Chat은 ACP 실행기(Node + `@agentclientprotocol/claude-agent-acp`)가 필요하고, 받아 오려면 내려받기가 필요하다. 1차는 Codex worker로 한다(`worker-codex`). 리뷰어 `claude -p`는 ACP가 필요 없다 |
| worker 권한 모드 | `auto`(설정 `worker_permission_mode`, 기본값). Codex는 작업 트리 쓰기 sandbox, 네트워크 없음, 일상 동작은 Codex 자체 리뷰어가 승인. 그래도 사람에게 묻는 요청이 오면 Run이 대기한다(AT51) → `pending`/`answer` |
| 대표 프로젝트 | `b12\sample`: 파이썬 `calc` 패키지, pytest 1건, `--junitxml=build/junit.xml`(OQ-04: JUnit 있음). 원격 없음 |
| 계획 | `templates\plan-smoke.json`(태스크 1개: `calc/sub.py`), `templates\plan-three.json`(독립 2 + 의존 1, AT03) |
| 사전 점검 | daemon 기동, 프로젝트 등록, smoke·three 계획 검사 오류 0, 계획 승인 대기까지 도달, 같은 대상 두 번째 Run은 409 `MANAGED_RUN_TARGET_BUSY`(AT63), 재시작 뒤 끝난 Run은 다시 돌지 않음, daemon 로그에 오류 없음(경고는 gitlab 토큰 없음·`gh` 없음 두 줄뿐) |
| 사전 점검에서 찾은 것 | daemon의 agent 확인이 띄운 `cursor-agent status`(이 PC에 Cursor 설치)가 끝나지 않고 남아 데이터 폴더를 붙잡았다 → `stop`이 프로세스 트리째 끝내게 고쳤다. AO 제품 쪽 문제(확인 프로세스의 시간 상한)로 기록 |

## 3. 잴 것

| # | 항목 | 관련 | 어떻게 |
|---|---|---|---|
| M1 | 계획 승인 → 적용 승인 대기까지 걸린 시간, 단계별 시간 | OQ-03, D19 | `watch`의 `logs\timeline.csv` |
| M2 | worker turn 시간(시작 지시 → 완료 보고), 수리 라운드 수 | OQ-03 | timeline의 `turn_open` 변화, 상태 `implementing`→`validating` |
| M3 | 검증(pytest) 시간, 기준선·후보·통합·최종 검증 각각 | OQ-03 | 데이터 폴더 `managedrun\b12-sample\` 아래 검증 로그와 timeline |
| M4 | 리뷰어 시간, 결과 해석 성공 여부(결과 객체 없음·시간 초과면 `ReviewCompleted{Valid:false}`) | CL-55 | 상태 `reviewing` 구간, 리뷰가 무효면 보류 사유 |
| M5 | Codex가 사람에게 승인을 물었는가, 무엇을 | AT51, OQ-05 | `sessions` → `pending -Session` |
| M6 | worker가 완료 보고 형식을 지켰는가(없으면 엔진이 보고 요청을 한 번 더 보냄) | CL-52 | 태스크가 `report_request`를 거쳤는지(timeline) |
| M7 | 작업 트리 잔여물(AO가 넣은 파일)로 Create 거부가 있었는가 | B15a | 시작 직후 보류 사유 |
| M8 | 적용 결과: C: 복제본 `main`에 태스크별 commit과 trailer | G1 | `git -C C:\Users\user\.ao-e2e\repo\sample log -1 --format=%B` |
| M9 | 세 태스크 계획: 두 독립 태스크의 turn이 함께 열렸는가 | AT03 | timeline에서 T01·T02의 `turn_open=True`가 겹치는 시각 |
| M10 | 비용: 구독 사용량만 썼는가(유료 API 키 공백) | AT50 | 세션 환경은 overlay로 키 공백(시험으로 확인됨). 실측에서는 CLI의 사용량 표시를 전후로 본다 |

## 4. 절차

PowerShell에서(`cd K:\01.workspace\AI_workspace\agentO\b12`). 실행 정책 때문에 막히면 `powershell -ExecutionPolicy Bypass -File .\b12.ps1 <명령>`.

1. `.\b12.ps1 setup` — 설정 파일을 데이터 폴더에 쓴다(daemon 시작 **전**에. 설정은 daemon 시작 때 읽는다). 소유자 검사(`b12\checks`)를 `C:\Users\user\.ao-e2e\owner\checks`로 복사하고, 데이터 폴더와 `owner` 폴더에 `CodexSandboxUsers` 읽기 거부를 건다(F12, 2026-11-16). `.\b12.ps1 isolation-check`로 sandbox 계정이 소유자 설정·원장·사용하지 않은 작업 트리의 파일·소유자 검사를 못 읽고 프로젝트 복제본은 읽는지 확인한다. 작업 트리 위 세 폴더(`data`, `data\worktrees`, `data\worktrees\<프로젝트>`)는 PowerShell이 들어갈 수 있게 목록만 허용한다(5차 F14). daemon이 도는 동안에는 `setup`을 부르지 않는다.
   - `setup -Guidance`를 주면 `b12\guidance`의 지침 문서 2개를 소유자 폴더(`owner\guidance`, worker sandbox가 읽지 못하는 곳)에 복사하고 설정 `guidance`에 넣는다(CL-86). 그 뒤의 Run은 생성 때 지침을 고정하고 worker에게 본문과 digest를 준다. 기본은 넣지 않는다(실제 worker의 digest 반향은 아직 실측하지 않았다).
2. `.\b12.ps1 start` — 격리 daemon(백그라운드, `logs\daemon.err.log`).
3. `.\b12.ps1 register` — `sample`을 `b12-sample`로 등록.
4. `.\b12.ps1 create -Plan smoke` — Run 생성, 계획 검사 보고는 `logs\lint-<run>.json`.
5. `.\b12.ps1 status` — `awaiting_plan_approval`이면 계획 확인.
6. 다른 창에서 `.\b12.ps1 watch` — 상태 변화를 기록(끝나면 스스로 멈춘다).
7. **`.\b12.ps1 approve-plan` — 여기서부터 실제 agent 세션이 뜨고 구독 사용량을 쓴다.**
8. 기다리며 `status`. 결정이 필요하면:
   - 태스크 보류: 사유를 보고 `.\b12.ps1 resolve-hold -Task T01 -Decision retry|restart|abandon [-Text "<메모>"]`. 메모는 소유자의 말로 worker와 리뷰어 모두에게 가고, `restart`면 새 worker에게도 간다(CL-201). worker가 스스로 멈춘 것이면 `status`의 "작업자의 말"을 먼저 읽는다
   - 질문(`waiting_input`, `clarification`): `.\b12.ps1 clarify -Task T02 -Text "<답>"` — 요구 revision을 올리고 같은 세션에 답을 보낸다
   - 범위 확장 요청: `.\b12.ps1 approve-scope -Task T03 -Paths calc/__init__.py`. 보류 사유가 `request_scope_extension`이면 승인만으로 이어 간다(F8 고친 뒤). 다른 사유의 보류면 이어서 `resolve-hold -Decision retry -Text ...`
   - 끝난 태스크 다시 열기: `.\b12.ps1 reopen -Task T03 -Text "<고칠 것>"`
   - 작업자가 남긴 "정할 것"(`status`에 번호로 보임, 알림도 온다): `.\b12.ps1 decide -Task T03 -Item 1 -Text "<정한 것>"`. Run은 기다리지 않는다. 답은 이어받는 태스크와 아직 일하는 작업자에게 간다. 끝난 일을 바꾸려면 `reopen`(CL-205)
   - Run 보류: `.\b12.ps1 resolve-hold -Decision retry`
   - worker 보고 내용 보기: `.\b12.ps1 reports` → `logs\reports-<run>.txt`
   - worker가 승인을 기다림: `.\b12.ps1 sessions` → `.\b12.ps1 pending -Session <id>` → `.\b12.ps1 answer -Session <id> -Request <id> -DecisionId <id>`
9. `awaiting_apply_approval`이면 위험 요약을 보고(`status`, 필요하면 `Invoke-RestMethod http://127.0.0.1:3911/api/v1/managed-runs/<run>`의 `final_package`) **`.\b12.ps1 approve-apply`** — C: 복제본의 `main`이 바뀐다(로컬만, `b12\sample` 원본은 그대로).
10. `applied` 확인, `git -C C:\Users\user\.ao-e2e\repo\sample log -2 --stat`(8절 F3: 프로젝트 저장소는 `sample`의 C: 복제본이다).
11. `.\b12.ps1 stop`. 결과를 5절 양식으로 남긴다.
12. 두 번째 실측(AT03): `.\b12.ps1 reset` 뒤 1~3, `create -Plan three`, 같은 순서.
13. 실패 경로 실측: `create -Plan fail`(10절). 프로필 `pytest-policy`의 `policy` 검사(`b12\checks\policy.py`)가 저장소 밖에 있어 T01이 한 번 떨어지게 만든다.

중단: 언제든 `.\b12.ps1 cancel`(새 예약·효과를 막는다), 그다음 `stop`. 작업 트리와 증거 ref는 남는다(`reset`이 지운다).

## 5. 결과 기록 양식 (`evaluation_plan.md` 6.7절에 옮긴다)

| 항목 | 값 |
|---|---|
| 날짜, Run id, 계획, worker binding, 리뷰어 |  |
| M1 총 시간 / 단계별 |  |
| M2 turn 시간, 수리 라운드 |  |
| M3 검증 시간(기준선/후보/통합/최종) |  |
| M4 리뷰 시간, 결과 유효 여부 |  |
| M5 승인 요청 여부·내용 |  |
| M6 보고 형식 준수 |  |
| M7 작업 트리 잔여물 |  |
| M8 적용 commit |  |
| 보류·오류와 원인 |  |

## 6. 알려진 위험과 대응

- Codex가 완료 보고 JSON을 남기지 않을 수 있다 → 엔진이 보고 요청을 한 번 더 보낸다. 두 번 없으면 태스크 보류(`worker stopped without a completion report twice`) → 지시문 문제로 기록하고 `resolve-hold -Decision retry`.
- `claude -p` 리뷰어가 허용 목록 밖 도구를 쓰려 하면 거부되고 계속한다. 결과 객체가 없으면 리뷰 무효 → 보류.
- Claude 리뷰어 실행이 사용자 `~/.claude.json`에 그 snapshot 폴더의 신뢰 항목을 더할 수 있다(소스 조사: Claude 실행의 부수 효과). 지워도 무방하다.
- Windows 프로세스 시작이 느려 검증·git이 Linux보다 수십 배 느리다(B00). 시간 상한은 설정 profile의 `timeout_sec`(600초)와 리뷰어 1200초.
- 이 PC의 `bash`는 WSL 실행기다. worker가 `bash`를 부르면 실패할 수 있다(m0 5절) — 그 경우 기록.
- 이 실측은 C: 복제본의 `main`만 바꾼다. 원격 push는 막혀 있고(복제본의 origin은 K:의 `b12\sample`이며 push 대상이 아니다), 외부 게시는 없다.

## 7. 이번 준비에서 바꾼 코드

- `service/managedrun` 설정 `worker_permission_mode`(기본 `auto`)와 `managedrunsession.Config.Permissions`: 관리 worker 세션의 권한 모드를 프로젝트 기본값과 무관하게 고정한다(프로젝트 기본값이 bypass여도 따르지 않는다). 시험: adapter `TestEngineRunsOnAOSessions`(spawn이 auto), `TestLoadConfig`(잘못된 모드 거부).

## 8. 1차 실측(smoke, 2026-11-13)에서 찾은 것과 `b12.ps1` 변경

결과 값은 `evaluation_plan.md` 6.7절. Run `run-478b8228f28e`는 계획 승인 뒤 약 2분 28초에 적용 승인 대기에 닿았고, 사용자 승인 뒤 `applied`(`main` = `482184e`). Run 안의 보류·오류는 0. 실행 전에 만난 문제와 대응:

| # | 문제 | 원인 | 이번 대응(`b12.ps1`) | 남은 일 |
|---|---|---|---|---|
| F1 | Codex 세션 시작 실패(버전) | AO Codex Chat은 codex ≥ 0.146.0. AO는 Windows에서 관리 실행기 폴더(`<data>\harnesses\bin`) → `%APPDATA%\npm`(여기 0.115.0) → PATH 순으로 찾는다 | `setup`의 `Install-CodexLauncher`: VS Code 확장의 codex.exe(0.167, Codex 앱과 같은 빌드)를 시험 데이터의 관리 실행기 자리에 npm 배치로 복사하고 `codex.cmd`를 둔다. `B12_CODEX_DIR`로 바꿀 수 있다. 내려받기 없음, 사용자 설치는 그대로. `AO_MANAGED_HARNESS_INSTALLS`는 켜 두되 업데이트 확인은 끈다 | 실제 배포는 사용자가 npm codex를 올리거나 AO의 관리 설치를 쓴다 |
| F2 | 세션 생성 실패(기본 브랜치 없음) | 원격 없는 저장소에서 AO가 기본 브랜치를 정하지 못한다 | `register`가 `PUT /projects/b12-sample/config`로 `defaultBranch: main` | 관리 실행 생성 때 대상 ref로 기본 브랜치를 채우는 방안 검토(AO 쪽) |
| F3 | git 소유권 거부 | 저장소가 K:(exFAT, 소유자 기록 없음), AO 작업 트리는 C: 데이터 폴더. `safe.directory = K:\*`는 C: 작업 트리를 덮지 못한다 | 프로젝트 저장소를 `C:\Users\user\.ao-e2e\repo\sample`로 복제(`b12\sample`은 원본으로 두고 바꾸지 않는다) | **사용자 결정**: K:의 실제 프로젝트에 쓰려면 AO 작업 트리 폴더를 전역 `safe.directory`에 더하거나 프로젝트를 NTFS 드라이브에 둔다 |
| F4 | 데이터 폴더가 붙잡혀 정리 실패 | AO agent 점검이 띄운 `cursor-agent status`가 끝나지 않는다 | `stop`이 `taskkill /T /F`로 트리째 종료 | AO 제품 쪽: 점검 프로세스 시간 상한 |
| F5 | `watch` 기록이 한 줄로 뭉침 | PowerShell이 `@(@(...))`를 평탄화 | 행 목록을 ArrayList로 | — |
| F6 | 복제본의 기존 6개 파일이 줄 끝만 다른 수정으로 보임 | 복제 **뒤에** `core.autocrlf=false`를 설정해 시스템 설정(true)의 CRLF 체크아웃이 남았다. 적용은 변경 경로와 겹치지 않아 설계대로 진행 | 복제 때 `-c core.autocrlf=false ... --config core.autocrlf=false` | 다음 `reset`+`setup`부터 반영(지금 복제본은 그대로) |
| F7 | worker 보고의 `rules_digest`에 문장(1차 1회, 2차 3회 모두) | 설정 `rules_digest`가 비어 `router.ReportFormat`이 `"rules_digest":""`를 내보내고, worker가 빈칸을 규칙 요약으로 채운다 | **고침(2026-11-13)**: `router.ReportFormat`이 값이 비면 `rules_digest` 칸을 양식에서 빼고, 값이 있으면 JSON으로 인용해 넣고 "한 글자도 바꾸지 말고 그대로 적어라"를 더한다. 시험 `TestParseCompletionReport`(빈 값이면 칸 없음·양식 해석 가능, 값이 있으면 인용·지시). AO 사본에 반영, `b12\bin\ao.exe` 재빌드 | 3차 실측에서 확인: 완료 보고 9건 모두 `rules_digest` 칸 없음 |
| F8 | worker의 범위 확장 요청이 분류 불가 보류(3차) | worker는 지시대로 범위 밖 파일을 고치지 않고 `status: blocked`, `scope_extension: ["calc/__init__.py"]`를 보고했다. 엔진의 범위 확장 경로는 게이트 `fail_scope`(범위 밖 변경이 이미 있을 때)에서만 열리고, 변경 없는 `blocked` 보고는 `F-UNKNOWN` 보류가 된다. `ApproveScopeExtension`은 보류 사유가 `request_scope_extension`일 때만 보류를 푼다 | `approve-scope` 뒤 `resolve-hold retry`로 이어 감(T03 통합) | **고침(2026-11-16)**: 끝나지 않은 보고(`blocked`·`needs_input`)의 `scope_extension` 중 아직 쓸 수 없는 경로가 있으면 F-SCOPE 범위 확장 요청(`request_scope_extension` 보류)으로 분류 → `approve-scope` 한 번으로 이어 간다. 보고 양식은 "그 파일은 바꾸지 말고 status를 blocked로". 승인한 경로는 재개 지시문의 "범위 위반(되돌릴 것)"에서 뺀다. 시험 `TestE2EScopeExtensionRequestedByReport`, `TestE2EGateScopeApprovedBriefDoesNotRevert` |
| F9 | 질문을 거친 태스크에 리뷰어가 거짓 blocker(3차) | 리뷰어 지시문에 질문 답변(요구 revision 2의 내용)이 없다. 리뷰어는 원래 목표의 "규칙을 추측하지 말고 물어라"만 보고 "묻지 않고 골랐다"고 두 번 판정했다. 답변이 worker 메모로만 전달되고 docstring 근거도 리뷰어는 인정하지 않았다 | 보류 해제 메모로 docstring 근거를 넣게 했으나 재리뷰도 같은 지적 → T02 포기 | **고침(2026-11-16)**: 리뷰 brief에 `clarifications`(질문, 답, 요구 revision)를 넣고, 지시문에 "답은 요구의 일부이며 답을 따른 것을 결함으로 보고하지 마라"를 더한다. worker의 시작·수정 지시문에도 "요구자 확인 사항" 절(세션이 바뀌어도 답이 남음). 시험 `TestE2EReviewerSeesClarification`, `TestRenderBriefDisputeAndClarifications`, `TestBriefClarificationsAndDispute` |
| F10 | worker 이의 경로 없음(3차) | worker는 `contract_concerns`에 지적 id(`F1`)와 근거를 적고 `blocked`로 재판정을 요청했다. 엔진에 이의 명령·분류가 없어 `F-UNKNOWN` 보류가 됐고, 최종 위험 요약의 `unresolved_disputes`는 비었다(README의 알려진 공백) | 운영자 메모로 재시도, 이후 포기 | **고침(2026-11-16)**: 끝나지 않은 보고의 `contract_concerns`가 현재 후보의 마지막 리뷰에서 받아들여진 blocker·major 지적 ID를 가리키면 F-DISPUTE → `re_review`(review 예산). 같은 후보를 dispute 모드로 한 번 더 리뷰하고, 리뷰어가 같은 ID로 다시 내면 UNRESOLVED(최종 패키지 `unresolved_disputes`, 더 수정하지 않음), 아니면 RESOLVED. 새 지적은 보지 않는다. 수정 지시문이 이의 쓰는 법을 알려 준다. 시험 `TestE2EDisputeReReview`(유지·철회), `TestSettleDisputes` |
| F11 | 병렬 상한 초과(3차) | `sched.Select`는 `waiting_input`·`held`를 활성 수에서 빼고, 질문 답변·보류 해제로 재개할 때는 상한을 다시 보지 않는다. T02가 질문으로 빠진 자리에 T03이 예약됐고, 답변 뒤 T02가 재개돼 17:27:54와 17:29:24에 turn 3개가 열렸다(상한 2) | 없음(구독 한도 안에서 끝남) | **고침(2026-11-16)**: 재개가 슬롯을 받는다(CL-63). 보류·질문을 retry로 푼 태스크는 `resuming`이고, 도출이 재개하지 않는 활성 태스크를 먼저 세고 남은 자리를 계획 순서로 준다. 자리가 없으면 `implementing` + `wait_reason: worker_capacity`로 기다린다(스케줄러가 활성으로 세므로 새 예약이 앞지르지 못함). 계정별 상한도 같다. 시험 `TestDeriveResumeWaitsForSlot`, `TestE2EResumeWaitsForWorkerSlot` |
| F12 | worker가 작업 트리 밖의 소유자 정보를 읽음(4차) | Codex auto의 sandbox는 쓰기만 막는다. T01 worker가 `C:\Users\user\.ao-e2e\data\managedrun\config.json`(검증 프로필), 기준선 검증 로그, `ao.db`(읽기 전용으로 표 목록)를 읽고, 프로필에 적힌 `b12\checks\policy.py`를 찾아 읽고 실행한 뒤 그 메시지대로 구현했다. 쓰기는 작업 트리 안뿐(정책 파일·설정 그대로). 소유자가 숨긴 검사가 보여 수리 경로가 일어나지 않았다 | 없음 | **검토함(2026-11-16, `f12_worker_read_isolation.md`)**: elevated sandbox는 별도 계정과 ACL로 돌며, 거부 ACL(직접 또는 Codex 권한 프로필 `deny`)로 막힌다(시험으로 확인). 같은 경로로 `~\.codex\auth.json`과 `~\.claude\.credentials.json`도 읽힌다. 권고: 로그인 정보에 거부 ACL(사용자), 실측 환경 `setup`에 거부 ACL과 검사 C: 이전, AO가 거부 항목이 든 권한 프로필을 넘기기(제품). **실측 환경 격리 적용(2026-11-16)**: `setup`이 `data`·`owner`에 거부를 걸고 검사를 `owner\checks`로 옮긴다. `isolation-check` 통과. 로그인 정보 거부와 AO 제품 수정은 남음. 실제 worker 세션에서의 동작(git 포함)은 5차에서 확인 |
| F13 | worker가 `ao report --done` 실행(4차) | AO가 worker 세션에 주는 `using-ao` 스킬(`<data>\skills\using-ao\commands\report.md`)이 보고 명령을 안내한다. 관리 실행 지시문은 "AO 제어 명령을 쓰지 마라" | 없음(명령 성공, Run 영향 없음) | 관리 세션에는 `using-ao` 스킬을 주지 않거나 지시문에 `ao report`도 쓰지 말라고 적기(AO 쪽, B15 범위). **7차에서 재발(2026-11-19)**: 스킬 파일은 격리로 읽히지 않는데도 T02 worker가 `ao report --done`을 실행했다. 안내가 AO의 worker 역할 지시문("Worker Reports" 절)에도 있다. **고침(2026-11-19, patch `b21_managedrun_worker_role.patch`)**: 관리 worker 세션은 전용 역할 지시문(`## AO Managed Run Worker`: `ao` 명령·push·PR 금지, 보고는 turn의 마지막 메시지)만 받고 AO 스킬 안내·보고·PR·리뷰 절은 받지 않는다. 관리 세션의 `POST /reports`는 409 `MANAGED_RUN_SESSION`. 엔진 시작 지시문에도 `ao report`를 명시했다. 시험 통과, 실제 worker 확인은 다음 실측 |
| F14 | worker 명령이 권한 상승으로 sandbox 밖에서 돌았다(5차) | (1) 첫 격리 설정이 데이터 폴더 전체의 목록 읽기까지 막아 PowerShell이 작업 트리에 들어가지 못했다. (2) worker가 `require_escalated`로 권한 상승을 요청하면 Codex 자동 검토(AO `auto` 모드의 `auto_review`)가 승인한다. 23건 승인, 파일 쓰기 포함 | (1)은 고침: `setup`이 `data`, `data\worktrees`, `data\worktrees\<프로젝트>`에 상속 없는 목록 허용(`isolation-check`가 사용하지 않은 작업 트리 파일로 확인) | **고침(2026-11-16, 패치 `upstream\patches\f14_managedrun_no_escalation.patch`, `f14_escalation_review.md` 5절)**(2): 관리 worker 세션은 `NoEscalation`으로 시작·복원되고, Codex 드라이버가 시작·재개·매 turn에 승인 정책 `never` + `workspace-write`를 보낸다(상승 요청은 Codex가 거부). 관리 실행 설정은 sandbox 없는 권한 모드를 거부한다. 시험 통과, `b12\bin\ao.exe` 재빌드. **6차에서 실제 worker로 확인: 세 세션 모두 `never`, 상승 0건** |
| F15 | 위험 요약에 sandbox 밖 명령이 없음(5차) | 최종 패키지는 세션 기록의 권한 상승을 모른다(`unmanaged_activity` 비어 있음) | 없음 | **일부 고침(2026-11-19, patch `b35_managedrun_unmanaged_activity.patch`, CL-92)**: `unmanaged_activity`가 이제 채워진다 — Run이 열려 있는 동안 대상 브랜치에 들어온 Run 밖의 commit과 관리 실행이 만들지 않은 세션. 관리 세션의 권한 상승은 F14가 막아 0건이므로 따로 기록하지 않는다(Codex 외 provider의 상승 차단은 남음). 실제 Run 확인은 다음 실측. **나머지 고침(2026-12-02, patch `b49_managedrun_worker_boundary.patch`, CL-116, `evaluation_plan.md` 6.59)**: Codex가 아닌 harness의 worker 세션(F14가 닿지 않는다)과 그 세션의 승인 요청·답이 `unmanaged_activity`에 들어간다. 실제 확인은 20차(12-23, 6.118): Claude worker 하나와 Antigravity worker 둘이 최종 패키지에 남았다 |

## 9. 2차 실측(three, 2026-11-13)

결과 값은 `evaluation_plan.md` 6.8절. Run `run-472be1da5a49`는 계획 승인 뒤 5분 32초에 적용 승인 대기, 사용자 승인 뒤 `applied`(`main` = `35bccfa`, 태스크별 commit 3개). T01·T02의 turn이 약 82초 겹쳐 AT03을 충족했다. 보류·오류 0.

진행 방식: `reset`(사용자 입력 `yes`가 필요) 대신, daemon을 멈춘 뒤 `C:\Users\user\.ao-e2e`를 `C:\Users\user\.ao-e2e.run1-smoke`로, `logs\timeline.csv`·`run-id.txt`를 `*.run1-smoke.*`로 옮겨 1차 기록을 남겼다. 이 이동은 git의 읽기 전용 객체 때문에 복사 뒤 원본 삭제가 일부 실패해 빈 `repo\sample\.git` 폴더가 남았고, 그래서 `setup`이 복제를 건너뛰었다 → 빈 폴더인지 확인하고 지운 뒤 `setup`을 다시 했다. 다음에 기록을 남기며 초기화할 때는 옮긴 뒤 옛 자리에 파일이 남지 않았는지 먼저 본다.

`stop`의 `taskkill`이 이미 끝난 자식 프로세스에 대해 오류(종료 코드 255)를 내지만 daemon은 끝난다(무해).

## 10. 3차 실측(fail, 2026-11-13 ~ 11-14)

결과 값은 `evaluation_plan.md` 6.9절. 2차 데이터 폴더를 그대로 이어 썼다(base `35bccfa`, 프로젝트 재등록 409는 무해).

설계(`b12\templates\plan-fail.json`, 태스크 3개, `max_parallel_workers` 2):

| 태스크 | 노린 경로 | 만드는 방법 |
|---|---|---|
| T01 `div` | 수리 라운드(F-REGRESSION) | 프로필 `pytest-policy`의 필수 검사 `policy`(`b12\checks\policy.py`, 저장소 밖)가 `div(a, 0)`의 `ValueError('divisor must not be zero')`를 요구한다. 목표에는 적지 않았다 |
| T02 `round_money` | 질문(`needs_input` → F-SPEC → clarify) | 목표에 "반올림 규칙이 정해지지 않았으니 먼저 물어라" |
| T03 `power` | 범위 확장 요청 | `from calc import power`가 되려면 `calc/__init__.py`가 필요한데 `write_scope`에서 뺐다 |

진행(시각 KST): 17:26:04 계획 승인 → 17:27:23 T02 질문 → 17:27:50 `clarify`로 답(사사오입, `Decimal(str(x))`) → 17:28:51 T03 범위 확장 요청(F8로 분류 불가 보류) → 17:29:00 T01 policy 실패, 수리 지시 → 17:29:17 `approve-scope`, 17:29:18 `resolve-hold retry` → 17:31:05 T02 리뷰 blocker(F9) → 17:31:28 T01 승인·통합 → 17:31:54 T03 승인·통합 → 17:32:25 T02 이의(F10, 보류) → 17:33:11 운영자 메모로 재시도(docstring에 근거) → 17:35:36 재리뷰도 같은 blocker → 17:36:37 T02 다시 이의·보류 → 17:37:01 T02 포기 → 17:37:02 최종 패키지. 사용자 승인 뒤 11-14 21:08:50 적용.

배운 운영 요령:
- 질문 답변은 `clarify` 한 번으로 요구 revision이 올라가고 같은 세션이 이어 간다(보류 해제 따로 필요 없음).
- 범위 확장은 F8이 고쳐지기 전까지 `approve-scope` + `resolve-hold retry` 두 단계였다(2026-11-16 고침: 승인 한 번).
- 리뷰가 질문 답변과 어긋나면(F9) 3차 시점에는 우회가 없었다. 2026-11-16에 F9(리뷰어가 답을 봄)·F10(worker 이의 → 재리뷰 1회)·F11(재개가 빈 자리를 기다림)을 고쳤다. 실제 worker로는 아직 확인하지 않았다(4차 실측 거리).
- `watch`는 `applied`에서 스스로 멈춘다. `stop`의 `taskkill` 오류(종료 코드 128, 자식 이미 종료)는 무해.

기록: `logs\timeline.run3-fail.csv`, `logs\run-id.run3-fail.txt`, `logs\reports-run-ea1e9b0df9a1.txt`(worker 보고 원문 요약).

## 11. 4차 실측(fail 재측정, 2026-11-16)

결과 값은 `evaluation_plan.md` 6.10절. F8~F11을 고친 `ao.exe`로 3차와 같은 계획을 돌렸다. Run `run-96c05645872f`, 계획 승인 뒤 6분 6초에 최종 패키지, 보류 0, 사람 개입 2번(`clarify`, `approve-scope`), 사용자 승인 뒤 `applied`(`main` = `12a93db`, `pytest` 27 passed).

준비: daemon을 멈춘 상태에서 `C:\Users\user\.ao-e2e`를 `Rename-Item`으로 `C:\Users\user\.ao-e2e.run3-fail`로 바꿨다(같은 드라이브라 한 번에 바뀌고, 2차 때의 부분 이동 문제가 없다). `logs\timeline.csv`·`daemon.err.log`·`daemon.log`는 `*.run3*`으로 옮기고 `setup`으로 새 복제본을 만들었다.

진행에서 본 것:
- 질문(T02)에 바로 답하면 `worker_capacity`로 기다렸다가 자리가 나면 이어 간다(F11 확인). `status`에 `T02 implementing worker_capacity`로 보인다.
- 범위 확장 요청(T03)은 `held(request_scope_extension)`으로 보이고, `approve-scope` 한 번이면 된다(F8 확인).
- T01이 정책 검사에 걸리지 않은 것은 worker가 검사 스크립트를 찾아 읽었기 때문이다(F12). 수리 경로를 실측하려면 F12가 정해질 때까지 검사 내용을 worker가 닿지 않는 곳에 둬야 한다.
- 상태 감시는 `b12.ps1 watch`(기록) 외에 API를 3초마다 읽어 상태가 바뀔 때만 출력하는 스크립트를 썼다.
- `stop`을 `2>&1`과 함께 부르면 PowerShell이 `taskkill`의 오류(이미 끝난 자식)를 종료 오류로 바꿔 스크립트가 중간에 멈추고 daemon이 남는다. `stop`은 리디렉션 없이 부른다.

기록: `logs\timeline.run4-fail.csv`, `logs\run-id.run4-fail.txt`, `logs\reports-run-96c05645872f.txt`. worker 기록은 `%USERPROFILE%\.codex\sessions\2026\11\16\rollout-2026-11-16T14-16-41-*.jsonl`(T01).

## 12. 5차 실측(격리 뒤 fail, 2026-11-16)

결과 값은 `evaluation_plan.md` 6.11절. Run `run-388d78b28b5b`, 9분 49초, 보류 0, 수리 1(T01 policy), 사용자 승인 뒤 `applied`(`main` = `9b92822`, `pytest` 44 passed).

준비와 진행에서 본 것:
- 4차 데이터를 옮기려는데 `Rename-Item`이 거부됐다. 4차 daemon이 띄운 `cursor-agent status`(node)가 남아 폴더를 쥐고 있었다(F4). 끝낸 뒤 옮겼다. 5차 daemon도 2개를 남겼다. `stop`이 daemon 시작 뒤 생긴 `cursor-agent status`를 함께 끝내고, `taskkill`의 무해한 오류로 멈추지 않게 고쳤다.
- 격리를 건 첫 세션들이 자기 작업 트리에서 "Access is denied"를 받고 권한 상승을 요청했다(F14). `cmd`로 한 모의 시험은 통과했지만 Codex는 PowerShell로 명령을 돌린다. 격리를 바꾸면 `isolation-check`와 함께 sandbox 안의 PowerShell로 작업 트리에 들어가는지 확인한다.
- **daemon이 도는 동안 `setup`을 부르지 않는다.** 사용 중인 Codex 실행 파일을 덮어쓰려다 실패한다. 격리만 다시 걸려면 daemon을 멈춘 뒤 `setup`.
- worker 권한 상승 확인: `%USERPROFILE%\.codex\sessions\<날짜>\rollout-*.jsonl`에서 `require_escalated`를 찾는다.

기록: `logs\timeline.run5-fail.csv`, `logs\run-id.run5-fail.txt`, `logs\reports-run-388d78b28b5b.txt`.

## 13. 6차 실측(격리 + 상승 차단, 2026-11-16)

결과 값은 `evaluation_plan.md` 6.12절. Run `run-81685223970e`, 6분 21초, 보류 0, 수리 1(T01 policy), 상승 0, 사용자 승인 뒤 `applied`(`main` = `db7d4e2`, `pytest` 28 passed).

- 준비: daemon이 멈춘 상태에서 남은 `cursor-agent status`가 없어 `Rename-Item`이 바로 됐다(5차 뒤 손으로 끝냄). `setup` → `isolation-check` 통과 → `start`.
- 세션이 뜨면 Codex 기록의 `turn_context`에서 `approval_policy`가 `never`인지 확인한다(`%USERPROFILE%\.codex\sessions\<날짜>\rollout-*.jsonl`).
- 고친 `stop`이 남은 `cursor-agent status` 2개를 함께 끝냈다. `taskkill`의 오류 코드가 밖으로 새던 것은 `stop` 끝에서 0으로 돌려놓았다.

기록: `logs\timeline.run6-fail.csv`, `logs\run-id.run6-fail.txt`, `logs\reports-run-81685223970e.txt`.

## 14. 7차 실측(B17 host 게이트, AT86) — 준비 2026-11-19

목적: `b17_host_capacity_design.md` 10절 AT86. B17 게이트가 켜진 실제 daemon에서 Run 하나를 돌린다. 게이트가 읽은 메모리와 worker·리뷰어·검증이 실제로 쓴 메모리를 함께 기록하고, 기본 추정치(worker 1500, 리뷰 1000, 검증 2000 MB)를 실측값으로 고친다. 이 PC에서는 메모리 대기가 생기지 않아야 한다.

### 14.1 드라이버 변경

| 변경 | 내용 |
|---|---|
| `setup -MaxWorkers N` | 설정 서식에 `host` 블록을 넣었다(`max_workers` N, 기본 2, `max_validations` 1, 메모리 게이트 켬, 하한 4096/8192 MB, `settle_sec` 45, `on_unknown` allow). 프로젝트 `memory`는 비워 기본 추정치를 쓴다 |
| `host` | `GET /managed-run-host` 한 번, daemon 프로세스 트리의 종류별 메모리 |
| `watch` | `timeline.csv`와 함께, 매 tick(변화와 무관하게) `logs\host.csv`에 게이트 측정값·사용 중 슬롯·대기와 종류별 working set·private bytes를 쓴다 |
| `host-summary` | `host.csv`에서 사용 가능 메모리·commit 여유의 최소, 종류별 최대 동시 수·합·단위 최대(합 ÷ 수), host 대기 이유별 표본 수 |
| `status` | `hostWaits`(host·run 대기)를 보인다 |
| `start` | 이전 `daemon.err.log`를 `daemon.err.<시각>.log`로 옮긴 뒤 시작한다(2026-11-19 준비 때 `Start-Process`가 6차 로그를 덮어써 잃었다) |

종류 구분: daemon(`ao.exe`, `logs\daemon.pid`)의 직접 자식 프로세스의 이름과 명령줄로 정한다. `codex`는 worker(그 세션이 돌린 명령까지 합산), `claude`는 리뷰어, `python`·`pytest`는 검증, `git`은 엔진의 git, 나머지는 other(`cursor-agent status` 등)이다. working set은 "사용 가능"에서 빠지는 양에, private bytes는 commit 한도에 대응한다. sandbox 계정으로 도는 명령은 이 사용자가 볼 수 없는 값이 있어 0으로 잡힐 수 있다(그 경우 기록).

### 14.2 준비 결과(2026-11-19 00:33)

- 6차 데이터를 `C:\Users\user\.ao-e2e.run6-fail`로 옮겼다. 그다음 `setup -MaxWorkers 2`를 실행했고 `isolation-check`가 5/5 통과했다. 이어서 `start`(pid 6528)와 `register`를 마쳤다.
- `host`(Run 전 유휴 상태): 메모리 측정 `ok`. 사용 가능 메모리 45,820/63,033 MB, commit 여유 101,904/126,521 MB, 압박 없음. daemon working set은 53 MB였다.
- `create -Plan fail`: `run-ee6fa298fb22`(기준 `adc82b5`)가 `awaiting_plan_approval` 상태다. 계획 비교 대상은 4~6차와 같은 fail 계획이다.
- `watch -Seconds 3`을 15초 시험했다. `host.csv`에 유휴 표본 5개가 쌓였다(이 Run의 기준선으로 남긴다). `host-summary`도 동작했다.
- daemon 로그: 경고 3종이 있다. gitlab 토큰 없음과 `gh` 없음은 이전과 같다. 가격표 받기는 이번에 404로 실패했다. 오류는 없다.

### 14.3 남은 절차(사용자 확인 뒤)

1. 다른 창에서 `.\b12.ps1 watch -Seconds 3`을 실행한다(검증이 짧아 3초 간격).
2. **`.\b12.ps1 approve-plan`** — 여기서부터 Codex worker 세션이 뜨고 구독 사용량을 쓴다.
3. 진행 중에 `status`(host 대기)와 `host`(슬롯·메모리)를 수시로 본다. 보류와 질문은 4절 8번 절차를 따른다.
4. `awaiting_apply_approval`에서 사용자에게 적용 승인을 묻는다(**묻지 않고 `approve-apply`하지 않는다**).
5. `applied`가 된 뒤 `host-summary`를 실행하고 `stop`한다. 기록 파일은 `.run7-host`를 붙여 복사한다(`timeline`, `host`, `run-id`, `reports`).
6. 결과는 `evaluation_plan.md` 6.14절과 AT86에 남긴다. 추정치를 고칠 근거가 있으면 설계 4절 기본값과 `config.go` 기본값을 함께 바꾸고 CL을 남긴다.

볼 것:
- 이 계획은 Run 안 `max_parallel_workers`가 2이고 host 상한도 2다. 그래서 `host_workers` 대기는 생기지 않아야 한다.
- 검증 슬롯은 1개다. 같은 Run의 후보 검증 두 개가 겹치면 하나는 `host_validations`로 기다린다. 이것은 의도한 대기다. 4~6차(6~10분)보다 총 시간이 얼마나 늘었는지 함께 기록한다.
- 메모리 대기(`host_memory`)는 생기지 않아야 한다. 생기면 그 시점의 `host.csv` 행을 기록한다.
- 선택 사항: 실제 Run에서 `host_workers` 대기를 보려면 다음 실측에서 `setup -MaxWorkers 1`로 실행한다(daemon을 멈춘 뒤).

## 15. 계획 에이전트로 시작하는 실측(B18, AT96) — 2026-11-19

계획 JSON을 손으로 쓰는 `create` 대신 요청을 내고 계획 에이전트가 계획을 제안하게 한다. 설계는 `b18_plan_agent_design.md`.

절차(1~3은 4절과 같다):
1. `setup` → `isolation-check` → `start` → `register`.
2. `.\b12.ps1 plan-request [-File templates\request-mul.json]` — daemon이 `claude -p`를 한 번 돌린다(구독 사용량을 조금 쓴다). 요청 본문은 `logs\plan-request-<id>.json`에 남는다.
3. `.\b12.ps1 plan-status` — `created`면 Run ID와 계획 검사 결과가 나오고, 그 Run이 드라이버의 현재 Run이 된다. `needs_input`이면 `.\b12.ps1 plan-answer -Answers "<답1>","<답2>"`. `failed`면 사유를 본다.
4. 계획이 마음에 들지 않으면 `.\b12.ps1 plan-request -Feedback "<고칠 점>"` — 같은 Run에 새 계획이 제안된다(계획 라운드 1 소비).
5. 이후는 4절 5번부터 같다(`status` → `watch` → `approve-plan` → …).

볼 곳: 지시문과 응답은 `C:\Users\user\.ao-e2e\data\managedrun\b12-sample\planning\<작업>.r<revision>\attempt-<n>.brief.md`·`.out.txt`.

2026-11-19 01:03 첫 실측: `plan-c4e27a6f8d76`, 에이전트 1회 23초, 오류·경고 0, 태스크 2개(T01 `calc/mul.py`, T02 `calc/div.py`, 서로 독립) → `run-plan-c4e27a6f8d76` 계획 승인 대기. 14절에서 만든 `run-ee6fa298fb22`는 같은 대상의 두 번째 Run을 막으므로 승인 전에 취소했다(daemon을 B18 빌드로 바꾸려고 멈췄다가 다시 시작함, pid 23196). 7차 실측(AT86)은 이 계획으로 한다: 독립 태스크 2개라 worker 2개가 함께 돈다.

주의: `start`의 출력을 파이프로 받으면(`| Select-Object` 등) daemon이 출력 핸들을 물려받아 명령이 끝나지 않는다. `start`는 파이프 없이 부른다.

## 16. 7차 실측 결과와 정리(B17·B18·B19) — 2026-11-19

결과 표는 `evaluation_plan.md` 6.15절에 있다. 여기에는 절차와 찾은 것만 적는다.

절차: `watch -Seconds 3`(백그라운드) → `approve-plan`(09:30:48 KST) → 2분 39초 뒤 `awaiting_apply_approval` → 사용자 승인 뒤 `approve-apply`(09:35:30) → `applied`. 그 뒤 `stop` → `ao.exe` 다시 빌드(정리 명령, 게이트 보정) → `start` → `cleanup -DryRun` → `cleanup`.

찾은 것:

| 번호 | 내용 | 조치 |
|---|---|---|
| F16 | 끝난 검증의 메모리 예약이 `settle_sec`(45초) 동안 남는다. 1초짜리 검증 넷으로 일 없는 상태에서 "정착 전" 9,000 MB | **고침**: 검증이 끝나면(release) 예약을 뺀다. 리뷰·worker 예약은 그대로다(끝을 게이트에 알리는 경로가 없다) |
| F17 | 통합이 끝난 태스크의 Codex 세션이 떠 있다(2개 약 830 MB). host 슬롯에는 세지 않는다 | 측정된 메모리에는 잡히므로 게이트는 맞게 본다. `cleanup`이 세션을 끝낸다. 통합 직후 세션을 끝낼지는 정하지 않았다(재오픈 때 같은 세션을 쓴다) |
| F13 | `ao report --done` 재발 | 8절 F13에 원인 추가(역할 지시문) |
| 운영 | 파이프로 부른 `start` 때문에 멈춰 있던 반복 명령이 `stop` 뒤에 풀려 `cancel`을 보냈다(daemon이 내려가 실패) | 멈춘 백그라운드 명령은 daemon을 건드리기 전에 끝낸다 |

정리 명령:
- `.\b12.ps1 cleanup -DryRun` — 지울 작업 트리 목록(`would_remove`·`kept`·`gone`). 바뀌는 것 없음.
- `.\b12.ps1 cleanup` — 스냅숏에 다 있는 작업 트리만 지운다. 저장 안 된 변경이 있으면 `kept`와 이유.
- `.\b12.ps1 cleanup -Preserve` — 저장 안 된 변경을 `refs/ao/runs/<run>/preserved/<attempt>`로 남긴 뒤 지운다.
- 적용·취소된 Run에만 된다. Run의 ref와 대상 저장소는 그대로다.
- 2026-12-08부터(b52, CL-119) 작업 트리가 없는 attempt의 브랜치(`ao/mr/<attempt>`)와 Run의 검증용 작업 트리(`validation/pool/<run>`)도 함께 지운다. Run이 갖지 않은 커밋이 있는 브랜치는 `kept`와 이유로 남고, `-Preserve`면 `refs/ao/runs/<run>/branches/<attempt>`로 옮긴 뒤 지운다. 이미 정리한 Run에 다시 보내면 남은 브랜치와 검증용 작업 트리를 지운다. 출력에는 항목마다 브랜치 줄이, 끝에 검증용 작업 트리 줄이 나온다.

다음 실측 후보: `setup -MaxWorkers 1`로 `host_workers` 대기 보기, 계획 에이전트의 질문(`plan-answer`)·재계획(`-Feedback`) 경로, 저장 안 된 변경이 있는 작업 트리의 `cleanup -Preserve`.

## 17. 운영 절차 (2026-11-19 기준)

실측과 시험으로 확인한 동작을 운영 순서로 모았다. 근거 절은 `evaluation_plan.md` 6.x다. 실측하지 않은 것은 그렇게 적었다.

### 17.1 시작과 종료

- 시작: `.\b12.ps1 start`(출력을 파이프에 넣지 않는다). 종료: `.\b12.ps1 stop`(`2>&1`을 붙이지 않는다).
- 종료는 언제 해도 된다. 열린 Run은 원장에 남고 다시 시작하면 그 자리에서 이어 간다. 계획 승인 대기 Run은 기준선을 다시 돌리지 않고 그대로다(실제 daemon 확인, 6.38). 작업 트리 생성·worker 시작·리뷰·검증·통합·ref 갱신·적용 도중에 멈춰도 보류나 실패, "결과 불명"으로 남지 않고 다음 시작이 이어 간다(시험 확인, 6.28·6.37. 실제 daemon을 Run 도중에 멈추는 실측은 하지 않았다).
- 적용 동작이 끝난 직후에 멈춘 경우 다시 시작한 daemon이 결과를 다시 대조한다. 어긋나면 적용은 완료로 남되 `verified: false`와 이유가 남는다(6.31): 이때는 대상 브랜치와 작업 트리를 직접 확인한다.

### 17.2 설정을 바꿀 때

- 설정 파일은 daemon 시작 때 읽는다. 바꾼 뒤에는 `stop` → `start`. daemon이 도는 동안 `setup`을 부르지 않는다.
- worker·리뷰어 binding, 검증 profile, 경로 대소문자, 권한 모드, 유료 binding을 바꾸면 그 프로젝트의 소유자 정책이 바뀐 것이다. 계획이 승인된 채 열려 있는 Run은 다시 시작한 뒤 보류된다(`owner policy changed`). 화면의 "Continue the run"이나 `resolve-hold`로 풀면 새 정책으로 이어 가고 최종 검증·패키지·적용 승인을 다시 거친다. 설정을 되돌리고 풀면 다시 검증하지 않는다. 그만두려면 취소한다(6.36).
- 지침 문서(`guidance`)는 Run을 만들 때 고정된다. 문서를 고쳐도 열린 Run은 고정한 내용으로 끝까지 가고 화면에 알림만 뜬다. 고친 내용은 다음 Run부터 적용된다(6.25). 줄을 서 있던 Run은 차례가 올 때 다시 고정한다(6.29).
- 원격 grant(`remote`)는 요청마다 다시 읽으므로 다시 시작하지 않아도 거둘 수 있다(6.18, 6.32).

### 17.3 Run을 겹쳐 요청할 때

- 같은 프로젝트·대상에 끝나지 않은 Run이 있으면 새 Run은 거부된다(`MANAGED_RUN_TARGET_BUSY`). 계획 요청은 계획 에이전트를 부르기 전에 거부된다(6.34).
- 줄을 세우려면 `create -Queue`나 화면 계획 요청의 "Wait in line" 선택을 쓴다. 앞 Run이 적용되거나 취소되면 만든 순서대로 차례가 온다. 앞 Run이 대상을 바꿨으면 계획을 다시 제안(재계획)해야 승인할 수 있다(6.29).

### 17.4 승인 전에 볼 것

- 계획 승인 전: 계획 내용, 기준선 검증(기존 실패는 태스크 실패로 세지 않는다), CLI 준비 상태, 고정된 지침.
- 적용 승인 전: 변경 내용(Changes: 적용될 그대로), 검증·리뷰 근거(Evidence), 위험 요약, Run 밖 활동 경고. Run이 열려 있는 동안 대상 브랜치에 직접 commit하면 경고가 뜨고, 그 뒤의 적용 승인은 어떤 방식(A1·A2·A3)으로도 적용되지 않는다(바뀌는 것 없이 실패로 남는다, 6.30, 8차 실측 6.40 — 전에는 여기에 A3로 받을 수 있다고 잘못 적혀 있었다, F18). 그러면 Run이 대상이 지금 있는 commit 위로 다시 만들어지고 다시 검증된 새 패키지로 승인 대기한다(6.42). 새 패키지를 승인하면 그 commit 위에 적용된다. 이전 패키지를 그대로 적용하려면 대상을 승인 기준 commit으로 되돌린 뒤 다시 승인한다. 재구성이 충돌하거나 검증을 통과하지 못하면 이전 기준의 패키지로 돌아오고 안내가 뜬다.

### 17.5 정리와 보관

- 적용·취소된 Run의 작업 트리는 `cleanup`(먼저 `-DryRun`)이나 화면의 "Clean up work trees"로 지운다. 저장되지 않은 변경이 있는 작업 트리는 남는다(6.16).
- 원장·설정·검증 로그는 데이터 폴더(`C:\Users\user\.ao-e2e\data`) 아래에 있다. 보관하려면 daemon을 멈춘 뒤 폴더를 통째로 복사한다(실측 때 이 방식으로 옮겼다, 9절·11절).

### 17.6 빌드를 다시 만들 때

- `managedrun/scripts/package_check.sh`(Git Bash): AO 기준 commit의 깨끗한 작업 트리에 `upstream/patches`를 순서대로 적용하고 모듈을 붙여 `ao.exe`를 빌드·시험한다. 지금의 patch 묶음이 검증한 트리를 그대로 다시 만드는지 해시로 확인한다(6.33).
- 회귀: `managedrun\scripts\b54_verify_windows.cmd`를 새 cmd 창에서 돌린다(약 60분. 12-11에 52단계 실패 0: 6.70). 도는 동안 소스를 고치지 않는다. 이 PC에서는 AO 사본의 엔진 시험이 백신에 막히는 일이 있었다(11-19의 6.19, 6.35. 12-11에는 막히지 않았다). 막히면 그 구간은 `agentO\managedrun`에서 `go test ./engine/`를 따로 돌려 확인한다(엔진 외 → `-skip '^TestE2E'` → `-run '^TestE2E[A-M]'` → `-run '^TestE2E[N-Z]'`).

### 17.7 멈춰 있을 때 보는 곳

| 보이는 것 | 뜻 | 할 일 |
|---|---|---|
| Run이 `held` | 엔진이 스스로 정할 수 없는 일이 생김(이유가 Run에 적힘) | 이유를 보고 "Continue the run"(재시도) 또는 취소 |
| 태스크가 `held` | 그 태스크의 결정이 필요(같은 실패 두 번, 예산 소진, 리뷰 두 번 무효 등) | 태스크 줄에서 재시도·포기·예산 추가 |
| Run이 `recovering` | 결과를 판정하지 못한 효과가 있음 | 대상·ref를 직접 확인하고 `resolve_effect`로 done/not_done |
| Run이 `queued` | 같은 대상의 앞 Run을 기다림 | 기다리거나 취소 |
| Capacity waits | host의 worker·검증 자리나 메모리를 기다림(보류 아님) | 기다린다. `host`로 상태 확인 |
| 계획 승인 버튼이 없고 사유에 "target moved" | 줄을 서는 동안 대상이 움직임 | 재계획(계획 요청의 수정) |
| "The apply did not go through"(`status`의 "적용 안내") | 적용 승인 뒤 대상이 승인 기준에 없었다(또는 A1 사전 점검 거부) | 대상 이동이면 Run이 그 위로 재구성된다("rebuilt on …", `status`의 "재구성 기준"): 새 패키지를 기다려 승인하거나, 대상을 승인 기준으로 되돌리고 이전 패키지를 승인, 또는 취소. 재구성 실패("could not be rebuilt")면 안내대로 되돌리거나 고친 뒤 다시 승인. 사전 점검 거부면 A3(`approve-apply -ApplyMode A3`) |

## 18. 8차 실측(지침·Run 밖 commit·정책 변경) — 2026-11-20

결과 표는 `evaluation_plan.md` 6.40절에 있다. 여기에는 절차와 찾은 것만 적는다.

절차:
1. `stop` → `setup -MaxWorkers 2 -Guidance` → `isolation-check`(5/5) → `start`.
2. `plan-request -File templates/request-sub.json` → `plan-status`(`created`) → 계획·고정된 지침·기준선 확인.
3. `watch -Seconds 3`(백그라운드) → **`approve-plan`**(사용자 승인 뒤) → 2분 47초 뒤 적용 승인 대기.
4. Run 밖 commit: 시험 저장소 `main`에 직접 commit → Run에 경고.
5. 정책 변경: `watch`를 끝내고 `stop` → 설정의 값 하나를 고침(설정 파일은 먼저 복사해 둠) → `start` → Run 보류 → `resolve-hold -Decision retry` → 새 최종 검증·패키지.
6. 적용: 사용자에게 물은 뒤 `approve-apply`(거부 확인) → `approve-apply -ApplyMode A3`(역시 거부, F18) → 사용자에게 다시 물은 뒤 대상을 되돌리고 `approve-apply` → `applied`.
7. `cleanup -DryRun` → `cleanup`. 설정 파일을 복사본으로 되돌림(다음 시작부터 적용). 기록 파일에 `.run8-guidance`를 붙여 복사.

드라이버 변경: `approve-apply -ApplyMode A1|A2|A3`(없으면 계획의 방식).

찾은 것:

| 번호 | 내용 | 조치 |
|---|---|---|
| F18 | 대상이 움직인 Run은 A3로도 적용되지 않는다. 17.4에 A3로 받을 수 있다고 잘못 적혀 있었고, 그 설명으로 사용자에게 승인을 물었다 | 17.4 고침. 가능한 길: 대상을 승인 기준으로 되돌리고 다시 승인, 또는 취소. 대상 이동 뒤 재구성(§8.5)은 아직 없다. **안내 추가(2026-11-20, b42)**: 실패한 적용 뒤 Run에 `apply_hint`가 붙고 화면·`status`에 할 일이 나온다(6.41). **재구성 추가(2026-11-20, b43)**: 대상이 움직였으면 그 위로 재구성·재검증한 새 패키지를 낸다(6.42) |
| F13 | 이번에는 `ao report` 없음(worker 2개) | 8절 F13의 수정이 한 Run에서 유지됨. 재발 여부는 실측 때마다 `telemetry_cli_daily.json`의 날짜로 본다 |

시험 저장소 상태: `main` = `d6076ed`(8차 결과 적용), `owner-notes` = `ba7007e`(경고 확인에 쓴 commit, `main`에는 없다).

다음 실측 후보: Claude worker, 화면 승인으로 Run 진행, 관리 밖 세션의 경고, 계획 에이전트의 질문·재계획, `setup -MaxWorkers 1`로 host 대기, worker가 일하는 도중의 재시작.

## 19. 9차 실측(계획 이행 AT45, 대상 이동 뒤 재구성) — 준비 2026-11-28

목적: b44 계획 이행과 b43 재구성을 실제 daemon·실제 worker로 본다. 결과 표는 `evaluation_plan.md` 6.44절에 적는다.

계획: `templates/plan-nine.json`(v1) — T01 `mod`(calc/mod.py), T02 `neg`, T03 `is_even`(T01에 code 의존), T04 `sign`. 이행안 `templates/plan-nine-v2.json`(v2) — T01을 `mod`+`floordiv`로 바꾸고(변경), T02 그대로(승계), T03 그대로(작업이 있으면 stale로 다시), T04 뺌(제거), T05 `clamp` 더함(신규). 두 템플릿은 오프라인으로 계획 검사와 분류를 확인했다(2026-11-28).

절차(굵은 단계는 매번 사용자에게 묻는다: 구독 사용 또는 대상 브랜치 변경):
1. 보관: `stop`(돌고 있으면) → `C:\Users\user\.ao-e2e`를 `.ao-e2e.run7-8`로 이름 바꿈. `setup -MaxWorkers 2` → `isolation-check`(5/5) → `start` → `register` → `create -Plan nine`. 시험 저장소는 `b12\sample`의 새 clone이다.
2. `status`로 계획 승인 대기·기준선 확인 → `watch -Seconds 3`(백그라운드) → **`approve-plan`**.
3. 이행 제안: 가능하면 T03이 일하는 중(`turn 진행 중`)에, 아니면 적용 승인 대기에서 `propose-migration -Plan nine-v2` → `status`로 미리보기(승계 T02, 변경 T01, 제거 T04, 신규 T05, stale T03·끝낼 attempt·매니페스트에서 빼기) 확인. 제안만으로는 구독을 쓰지 않는다.
4. **`approve-migration`** → T03의 turn이 열려 있으면 `turn 끝나기를 기다림: T03`이 보이고, 끝난 뒤 이행. T01·T03 다시 실행, T05 실행, T04 결과가 매니페스트에서 빠짐 → 새 최종 패키지(계획 digest = v2).
5. 확인: 원장의 `MigrationApproved`·`ManifestRebuilt`(migration)·`PlanMigrated`, T02의 attempt가 이행 전과 같음, T03 옛 attempt의 `CandidateFrozen`·`AdoptionDecided` 없음, 패키지 항목에 T04 없음.
6. (선택, 재구성 b43) **시험 저장소 `main`에 소유자 commit** → **`approve-apply`** → 거부(`target_moved`) → 자동 재구성 → 새 기준선·통합·최종 검증 → 새 패키지 → **`approve-apply`** → `applied`. 하지 않으면 바로 **`approve-apply`**.
7. `cleanup -DryRun` → `cleanup`. 기록 파일에 `.run9-migrate`를 붙여 복사.

예상 비용: worker turn 약 7~9회(v1 4 + 다시 2 + 신규 1, 수리 포함), 리뷰 약 7회. Run 한도 agent 120분, 검증 60분.
### 19.1 9차 결과(2026-11-28)

결과 표는 `evaluation_plan.md` 6.44. 절차 1~7을 그대로 했고 6(재구성)도 했다. 시험 저장소: `main` = `478dfa2`(`8fc1d15` 소유자 commit 위에 9차 결과 4개). 기록: `logs\*.run9-migrate.*`, `logs\facts-run9-migrate.txt`. 7·8차 데이터는 `C:\Users\user\.ao-e2e.run7-8`.

| 번호 | 내용 | 조치 |
|---|---|---|
| F19 | 도는 Run에서 이행 미리보기가 자주 바뀐다: 첫 승인이 `stale_precondition`(T03 통합), 제안~승인 사이의 v1 작업(T03·T04 완료, v1 패키지)은 버려졌다 | **고침(11-28, CL-103)**: 제안 중에는 그 버전이 바꿀 수 있는 태스크(`paused`: 변경·제거·변경 태스크에 닿는 태스크)가 새 일을 하지 않는다. 미리보기가 승인 전까지 바뀌지 않고 버려질 일에 구독을 쓰지 않는다. 거두기: `withdraw-migration`(효력 계획 재제안, 계획 라운드 아님). 실제 daemon은 미확인 |
| F20 | 미리보기의 "끝낼 attempt"에 이미 통합된 attempt가 나온다 | **고침(11-28)**: 채택된 attempt는 "매니페스트에서 빼기"로만 나온다 |
| F21 | 재구성 뒤 새 패키지가 준비돼도 대기 사유가 "apply_failed: …" | **고침(12-16, CL-135)**: 새 최종 패키지가 앞의 적용 실패를 지운다(안내 `apply_hint`는 그대로). 실제 daemon 확인(12-19 13차 실측, 6.95: 새 패키지에서 대기 사유가 비고 `apply_hint`만 남음) |
| F22 | 이행으로 제거된 태스크의 작업 트리를 정리가 "not in the plan"으로 남김 | 고침(11-28): 정리는 attempt가 예약된 계획 버전의 태스크 정의를 쓴다(`definitionAt`). 고친 빌드로 7개 모두 제거 |
| F24 | 재구성 뒤 새 패키지가 준비돼도 화면의 안내가 "when the new package is ready, approve it here"로 남아, 글만으로는 준비됐는지 모른다(버튼은 다시 보인다) | 고침(12-19, b72, CL-150, 6.96: 엔진의 안내 문장과 화면이 Run의 단계를 따라, 적용 승인 대기면 "the new package is ready"). 시험 근거만: 실제 daemon에서 화면으로 보는 일은 다음에 대상을 움직이는 실측과 함께 |
| F25 | AgentO 설치 파일의 제거 항목 게시자와 `agento.exe`의 회사 이름이 원본의 "Agent Orchestrator"(`package.json`의 author를 그대로 씀) | 고침(12-20, b73, CL-152, 6.98: fork의 제거 항목 게시자, 설치 파일과 `agento.exe`의 회사 이름, deb 관리자가 "AgentO". 원본 빌드의 값은 그대로). 찾음은 12-19(6.97, 23절의 설치 확인) |
| F26 | 재구성 뒤 화면의 "Changes"(diff API)가 처음 계획의 기준(`base_sha` `adc82b5`)과 비교해, 대상을 옮긴 주인의 commit(README +2)까지 "이 적용이 바꾸는 것"으로 보인다. 실제 적용은 새 기준(`ee1dd36`) 위의 파일 8개만 바꿨다 | **고침(12-20, b74, CL-153, 6.100)**: 변경은 그 tip을 만든 commit과 비교한다(최종 패키지의 `expected_target_sha`, 없으면 manifest의 기준). 시험이 대상 이동 뒤 주인의 파일이 빠지는 것을 본다. 실제 daemon 확인(12-20 15차 실측, 6.101): 재구성 뒤 화면 "Changes"가 파일 6개 그대로, README 없음, diff 기준 `7ae3cb9`(패키지의 기준) |
| F27 | 이행으로 끝난 attempt(T03 att-1)의 worker 세션이 적용·정리 뒤에도 `idle`로 남고, 그 Codex app-server 프로세스가 daemon을 끌 때까지 살아 있다. 정리는 지운 작업 트리의 세션만 끝낸다(남긴 작업 트리의 세션은 그대로) | **고침(12-20, b74, CL-153, 6.100)**: 정리가 작업 트리를 남기면 그 세션의 에이전트만 멈춘다(AO `ExitAgent`: 세션·대화·작업 트리는 남음, 일하는 세션은 그대로). 정리 기록 항목의 `agent`, 화면의 남긴 작업 트리 목록에 한 줄. 실제 daemon 확인(12-20 15차 실측, 6.101): 이행으로 끝난 T01 att-1의 작업 트리를 남기자(저장 안 된 파일을 손으로 넣음) 화면에 "Its agent was stopped…", 그 Codex 프로세스가 끝나고 세션은 `exited`, 작업 트리는 남음 |
| F28 | 화면의 작은 것 둘: 새 버전 요청 뒤의 상태 문구 "A new plan version was requested…"가 거두기·승인·적용 뒤에도 남는다. AO 알림 창에 관리 세션 `b12-sample-1`(T01)의 "needs your input" 알림이 두 번 왔다(원인 미확인) | **고침(12-20, b74, CL-153, 6.100)**: 문구는 제안이 오거나 거두어지거나 승인되거나, 계획이 바뀌거나, 요청이 실패하면 사라진다. 알림 두 번의 원인: Run의 적용 승인 결정이 첫 태스크 세션에 알림으로 보이는데(CL-60), 재구성으로 최종 패키지가 둘(seq 51, 59)이 되자 source key가 달라 앞의 알림이 닫히지 않았다. 이제 결정이 바뀌면 앞의 알림을 닫고 새로 보낸다(같은 세션에 다른 결정이 열려 있으면 닫지 않음). 실제 daemon 확인(12-20 15차 실측, 6.101): 문구는 제안이 오면, 거둔 뒤, 요청이 실패하면 사라진다. 알림은 앞의 것이 닫힌 뒤 새 것이 온다(열린 알림 1). 남은 것은 F29·F30 |
| F29 | 재구성으로 바뀐 적용 승인 결정의 알림이 AO 알림 창에 두 번 보인다("b12-sample-2 needs your input" 두 줄, 종 단추 "3 unread notifications"). b74가 앞의 알림을 닫지만(열린 알림 1), AO는 닫힌 알림도 읽지 않은 알림으로 세고 창에 그대로 둔다 | **고침(12-20, b75, CL-154, 6.102)**: 사용자 결정 "교체한 알림만 읽음 처리". 바뀐 결정의 앞 알림은 AO `ResolveReplaced`로 닫으면서 읽음으로 표시한다. 종 단추의 수는 바로 줄고, 창의 이력에는 읽음으로 남는다. 끝난 결정의 알림은 전처럼 닫기만 한다. 실제 daemon 확인(12-21 16차 실측, 6.104): 실제 재구성(적용 거부 → 재구성 → 새 패키지)에서는 효과가 없었다(종 단추 2) → F32 |
| F30 | 새 버전 요청에 계획 에이전트가 질문하는 동안(`needs_input`), Run의 계획 구역에 "A new plan version was requested: it is proposed for your approval…" 문구가 남는다. "Plan requests" 구역에는 "Needs your answer"가 바로 나온다 | **고침(12-20, b75, CL-154, 6.102)**: 그 Run의 계획 요청이 답을 기다리면 문구가 사라지고, 답한 뒤에도 다시 나오지 않는다. 실제 daemon 확인(12-21 16차 실측, 6.104): 질문을 기다리는 동안 문구가 사라지고, 답한 뒤 다시 계획하는 동안에도 제안이 온 뒤에도 다시 나오지 않았다 |
| F31 | 계획 라운드(Run마다 3)가 다해도 "Ask for a new plan version"이 열려 있다. 계획 에이전트가 돌고 제안까지 낸 뒤에야 엔진이 `budget exhausted: planning rounds`로 거부한다(구독 호출 하나가 버려짐). 남은 라운드는 화면에 없다 | **고침(12-20, b75, CL-154, 6.102)**: 엔진 `PlanningRoundsLeft`. AO는 남은 라운드가 0이면 계획 에이전트를 부르기 전에 409로 거부하고, Run 상세의 `planningRoundsLeft`로 알린다. 화면은 0이면 요청 양식 대신 안내를 보인다. 실제 daemon 확인(12-21 16차 실측, 6.104): 라운드 0에서 화면은 양식 대신 안내를 보이고, API 요청은 409(209 ms)로 계획 에이전트를 부르지 않았다 |
| F32 | 실제 재구성(적용 거부 → 재구성 → 새 패키지)에서 앞의 적용 승인 알림이 읽지 않음으로 남아 종 단추가 "2 unread notifications"다(열린 알림 1). 재구성 동안 Run이 적용 대기를 떠나므로 서비스가 그 알림을 결정이 끝난 것으로 닫고(`Resolve`), 새 패키지의 알림은 새 결정으로 온다. b75의 교체 경로(`ResolveReplaced`)는 두 결정을 한 Step에서 볼 때만 탄다 | **고침(12-21, b77, CL-156, 6.105)**: Run이 거부된 적용 뒤 다시 짜이는 동안 적용 승인의 알림을 그대로 두고, 새 패키지(또는 보류)가 오면 교체 경로가 읽음으로 닫는다. 그동안 취소되면 전처럼 닫는다. 실제 daemon 확인(12-21, 17차 6.106): 재구성 동안 앞 알림이 열린 채였고, 새 패키지 때 읽음으로 닫혀 종 단추가 1이었다 |
| F33 | b76의 깨우기가 지나치게 잦다. AO는 대화 기록(turn·활동)의 trigger도 `session_updated`를 내서, worker turn 하나(1분 48초) 동안 그 세션의 신호가 약 120번 왔다. 서비스는 그때마다 Run을 깨워 Step한다(git 읽기 포함). turn의 끝을 아는 지연은 0.216초로 줄었다 | **고침(12-21, b77, CL-156, 6.105)**: daemon의 구독이 세션마다 마지막 활동 상태와 끝을 기억하고 바뀐 신호만 넘긴다(16차의 신호 125개 → 5개). turn의 끝·묻기·세션의 끝은 여전히 바로 본다. 실제 daemon 확인(12-21, 17차 6.106): turn의 끝을 0.173초에 알았다. 그 세션의 신호 137개 가운데 거르기를 지나는 것은 5개다(AO 변경 기록에 같은 규칙을 적용해 셈) |
| F34 | 결과를 다시 쓰는 검증도 host의 검증 슬롯과 메모리를 기다린다. 엔진(`check`)이 host에 먼저 묻고(`admitValidation`), 앞의 통과 결과를 다시 쓸 수 있는지는 그 뒤 검증 runner(`Run`, `Prior`)가 본다. 18차에서 T02만 든 통합 검증이 메모리 바닥으로 2분 16초 기다린 뒤 T02 후보의 결과를 0 ms로 다시 썼고, 그동안 T01의 리뷰도 `integration_first`로 그 뒤에 섰다. 다시 쓰는 검증은 작업 트리도 메모리도 쓰지 않는다 | 고침(12-23, CL-169, 6.117, 엔진만): 앞의 통과로 답할 수 있으면 host에도, Run의 동시 검증 수에도 묻지 않고 바로 기록한다. 실제 Run(12-23, 20차 6.118)에서 통합 검증 둘이 0 ms로 바로 기록됐다(host가 바쁜 때는 아니었다) |
| F35 | 실측이 아니라 B23 설계 검토(2026-12-21)에서 코드로 찾음. 리뷰어가 worker와 다른 회사인지를 binding의 **이름**으로 견준다. 시험 설정의 `worker-claude`와 `review-claude`는 이름이 달라서, 같은 Claude인데도 최종 패키지에 `different_provider`로 적힌다(`engine/integrate.go`). 다른 회사의 리뷰를 요구하는 태스크(`provider_must_differ`)가 한도에 걸리면 `worker-claude`로 넘어가는 것도 막지 못한다(`router/handoff.go`: 규칙 함수를 그 이름들로 불러 확인). 리뷰 정책 `different_provider`는 리뷰를 시작할 때 확인하지 않는다. 지금까지의 실측은 worker가 모두 Codex라 드러나지 않았다 | 고침(12-21, b79, CL-159, 6.109): 모델 회사로 견준다. 모르면 다르다고 하지 않는다. 계획 검사, 인계, 리뷰 시작에서 막고 최종 패키지에 양쪽 회사를 적는다. 실제 Claude worker로는 아직 |
| F36 | 19차에서 찾음. 새 계획 버전의 미리보기에서 끝낼 attempt 목록 `stop`은 `T03/att-55f56b7fc309`처럼 "태스크/attempt"인데, 계획 그래프(b78)는 태스크 ID와 그대로 견줬다. 그 태스크의 상세에 "Attempts that end" 줄이 빠지고, `stop`에만 있는 태스크는 구분 표시도 받지 못한다. 화면 시험의 견본이 `stop`을 태스크 ID로 줬다 | 고침(12-21, b80, CL-160, 6.110): `/` 앞을 태스크로 읽는다. 실제 데이터로 확인 |
| F37 | 19차에서 찾음. 계획 그래프는 "실행 중" 고리와 들어오는 선의 흐르는 점을 태스크의 상태 이름으로만 붙인다. 새 버전이 걸려 worker가 끝난 뒤 멈춘 `implementing`(`wait_reason` `plan_migration_proposed`, turn 닫힘, 19차에서 3분 29초)과 검증 슬롯을 기다리는 `validating`도 실행 중으로 그린다. 태스크 목록 줄과 상세는 대기 사유를 보인다 | 고침(12-23, b87, CL-169, 6.117): 검증·리뷰는 "지금 도는 일"에 있을 때만, 나머지는 대기·보류 사유가 없을 때만 실행 중으로 그린다. 19차의 표본 266개에 적용해 이 두 경우만 바뀌는 것을 확인. 실제 Run의 화면에서는 아직 |
| F38 | 실측이 아니라 B23의 S4를 만들며(2026-12-22) 코드로 찾음. 용량 대기의 `resource`(worker 자리, 검증 자리, 메모리)를 AO의 응답 변환(`runResponse`)이 채우지 않아, b70(CL-144)에서 만든 화면의 "waits for …"가 실제 daemon에서는 나온 적이 없다. 대기 사유와 설명은 나왔다. 화면 시험은 견본에 값을 넣어 주므로 잡지 못했다 | 고침(12-23, b84, CL-165, 6.114): 값을 넘기고, 응답 변환을 직접 보는 시험을 더함 |
| F39 | 실측이 아니라 다른 도구(Orca)와 견주며(2026-12-22) 코드로 찾음. 끝난 태스크를 다시 열 때 소유자가 적은 이유(`reopen_task`의 `reason`)와, 소비자가 보고한 계약 결함의 내용이 원장에만 남고 worker의 지시문과 리뷰어의 brief에 들어가지 않았다. 다시 연 태스크의 worker는 처음과 같은 글을 받아 무엇을 고칠지 알 수 없었다 | 고침(12-23, b85, CL-166, 6.115): 시작·수리·새 세션 지시문에 "다시 연 이유" 절, 리뷰 brief에 `reopened_because`와 "이유가 풀렸는지 확인" 지시. 엔진이 스스로 다시 연 것(낡은 증거, 다시 통합)은 새 요구가 아니라서 뺀다 |
| F40 | 위와 같은 때 코드로 찾음. worker의 turn이 끝나지 않으면 태스크가 끝없이 `implementing`으로 남는다. 승인된 작업 시간(`limits.agent_minutes`)은 turn이 끝나 보고한 뒤에야 셌다. 화면에도 멈춘 것이 드러나지 않았다 | 고침(12-23, b85, CL-166, 6.115): 열린 turn의 시간을 재서 태스크의 남은 작업 시간을 다 쓰면 turn을 멈추고, 1분 안에 끝나지 않으면 그 agent를 멈추고, 태스크를 `budget_exhausted:agent_minutes`로 보류한다. 소유자의 답을 기다리는 시간과 PC가 잠든 시간은 세지 않는다. 대화에 10분 동안 새 것이 없으면 Run 상세가 알린다(표시만) |
| F41 | 위와 같은 때 의심하고 시험으로 확인함(P-1, `review_docs/OPCT_MultiAgent_Analysis_2026-12-11.md`). daemon은 loopback에서 온 명령을 모두 소유자의 것으로 받았다. 검증 명령(worker가 쓴 시험)이 다른 Run의 계획 승인을 보내 `PlanApproved`가 원장에 남는 것을 재현했다. 적용 승인도 같은 길이다. 관리 세션의 권한 요청에 대신 답하거나 승인 모드를 `bypass-permissions`로 바꾸는 경로도 열려 있었다 | 고침(12-23, b85, CL-167, 6.115): 데스크톱 앱과 daemon이 이미 나눠 가진 키에서 만든 소유자 증명을 요구한다. 없으면 403 `MANAGED_RUN_OWNER_REQUIRED`, 읽기는 그대로. **막지 못하는 것**: 같은 OS 사용자로 도는 프로그램이 데이터 폴더의 키 파일이나 DB를 일부러 읽고 고치는 것(OS 수준 격리가 있어야 한다) |
| F50 | (F42~F49는 비워 둔 번호다) 20차를 준비하며(2026-12-23) 코드로 찾음. AO의 모델 목록에 있지만 설치된 Claude Code의 세션이 내놓지 않는 모델(`claude-sonnet-5-6`, `claude-opus-5-6`)을 후보로 두면 worker가 Claude Code의 기본 모델로 돈다. `claudeSessionOptions`가 모델을 `Optional`로 보내고, `chatdriver/acp/conversation.go`의 `applyOption`은 목록에 없는 `Optional` 모델을 오류 없이 넘긴다. 원장과 화면에는 배정한 모델이 남고, "쓸 수 없는 모델은 다음 후보로"(CL-168)도 알아채지 못한다. AO와 같은 설정의 빈 세션에서 목록에 없고 설정이 거부되는 것까지 확인. 실제 Run에서는 보지 않음 | **고침**(b88, CL-170, 6.119): 관리 worker의 세션은 목록에 없는 모델을 넘기지 않고 시작을 거절한다(`ACP session option "model" does not offer "…"`). 엔진은 그 태스크의 다음 worker로 간다. 일반 세션은 그대로. 후보 목록에서 미리 빼지는 않는다. 실제 Run에서는 보지 않음(구독) |
| F51 | 20차(6.118)에서 봄. Antigravity worker가 명령을 시도해 거절되면 agy가 그 turn을 스스로 끝낸다(agy의 기록: `approved=false`와 같은 순간에 취소, AO는 취소를 보내지 않음). worker가 보고를 쓰지 못해 엔진이 보고를 따로 요청한다(worker마다 turn 하나, 8~10초). 고침 횟수는 쓰지 않는다. 두 번 가운데 두 번이고 둘 다 파일을 다 쓴 뒤였다. 명령을 먼저 시도하면 일을 마치기 전에 끝날 수 있다 | **고침**(b88, CL-170, 6.119): 관리 worker에게 주는 안내(`agyacp`의 `confinedInstructions`)가 "거절된 요청은 그 자리에서 turn을 끝낸다, 명령은 시험과 빌드도 돌리지 않는다, 파일을 다 쓰면 바로 보고를 쓴다"로 바뀜. 안내를 따르지 않으면 전처럼 엔진이 보고를 따로 요청한다. 실제 Antigravity worker로는 보지 않음(구독) |
| F52 | b88을 만들며(2026-12-23) 코드로 찾음. 세션의 모델 목록을 모를 때 Claude Code는 모르는 모델을 -32602가 아니라 -32603("Invalid value for config option model: …")으로 거절한다(다른 세션이 본 것. 이 세션은 다시 보지 않음). b88이 "쓸 수 없는 모델"로 읽는 것은 목록에 없는 경우와 -32602뿐이다. 이 경우 시작은 실패하므로 기본 모델로 조용히 돌지는 않지만, 다음 worker로 가지 않고 보통의 시작 실패로 다뤄진다. 20차에서는 목록을 알았다 | **고침**(b92, CL-181, 6.131): 관리 worker의 세션에서 모델이나 effort가 그 문구로 거절되면 AO 자신의 거절과 같게 읽는다. 문구는 설치된 어댑터의 실제 응답으로 확인했다. 실제 worker로는 보지 않았다 |
| F53 | b88을 만들며(2026-12-23) 봄. `agyacp`의 `TestLaunchPointsTheServerAtItsHarness`가 이 PC에서 실패한다. AO 원본의 시험이 도우미 파일을 `localharness_external`로 만드는데 코드는 Windows에서 `.exe`를 붙여 찾는다. b87의 파일로도 같다. 시험만의 문제이고 동작과는 무관하다. `package_check.sh`는 이 패키지를 돌리지 않아 드러나지 않았다 | **고침**(b92, CL-181, 6.131): 시험이 그 운영체제의 이름으로 만든다. 코드는 그대로다 |
| F55 | 21차를 준비하며(2026-12-23) 봄. 새 데이터 폴더로 daemon을 처음 띄운 직후 계획을 넣으면, 설정에 있는 후보가 모두 "not in the candidate list"로 거절된다. 약 15초 뒤 같은 계획은 받아들여졌다. 원인은 코드로 읽음: 후보 확인은 저장된 모델 목록만 읽고(`daemon/managedrun_wiring.go`의 `managedRunRegistry`), 첫 시작에서는 AO가 CLI들에게 물은 목록이 아직 저장되지 않았다. 이미 쓰던 데이터 폴더에서는 앞의 목록이 있어 걸리지 않는다 | **고침(2026-12-23, b93, CL-182, 6.132)**: AO가 아직 모델 목록을 읽지 못한 CLI의 모델을 적은 계획은 Run을 만들지 않고 409 `MANAGED_RUN_MODELS_NOT_READ`("잠시 뒤 다시")로 돌려보낸다(새 버전 제안도 같다). 계획 에이전트에게 맡긴 요청은 부르기 전에 목록을 1분까지 기다린다. 새 데이터 폴더의 실제 daemon에서 확인. 계획 에이전트가 목록을 기다리는 것은 22차(6.136)에서 봄 |
| F56 | 21차를 준비하며(2026-12-23) 모델 없이 확인함. 읽기 격리(`setup`이 Codex sandbox 그룹에 데이터 폴더를 막는 것)를 켜면, Codex 리뷰어의 sandbox가 리뷰할 작업 트리(`data\managedrun\<프로젝트>\review`)에 들어가지 못한다(`CreateProcessWithLogonW failed: 267`). worker의 작업 트리는 Codex가 쓰기 폴더로 스스로 권한을 열지만, 읽기만 하는 리뷰용 작업 트리는 열리지 않는다. Codex를 리뷰어로 실제로 시켜 보지는 않았다 | **고침(2026-12-23, `b12.ps1`, CL-182, 6.132)**: 설정의 리뷰어나 계획 에이전트에 Codex가 있을 때만 `setup`이 `review`(또는 `plan`) 폴더를 sandbox 그룹에게 읽기만 연다. 없으면 다시 닫는다. `isolation-check`가 읽기·쓰기 거부·거기서 시작하기를 함께 본다. 실제 Codex sandbox로 확인했다(모델 호출 없음). 실제 Codex 리뷰 둘이 이 폴더에서 변경을 읽고 끝까지 답함(12-24, 22차 6.136) |
| F57 | 21차에서 봄. 태스크가 준비됐는데 Run의 통합 검증을 기다릴 때, 화면과 API의 대기 사유가 앞의 것(`worker_capacity`, worker 자리 부족)으로 남는다. 그때 worker는 2개 중 1개만 쓰였다. 원인은 코드로 읽음: 통합 검증이 자기 Run의 다른 검증 뒤에 서거나 도는 중이면 step이 `reserve` 앞에서 돌아가므로(설계대로) 시작 대기의 기록이 새로 쓰이지 않는다. 통합 검증 자신이 기다리는 것도 대기로 보이지 않는다(host 자리가 없을 때만 적는다) | **고침(2026-12-23, 엔진, 화면 b93, CL-182, 6.132)**: Run의 마지막 통합이 검증되지 않은 동안 준비된 태스크의 대기 사유를 `integration_pending`("앞선 통합의 검증이 아직 끝나지 않음")으로 바꿔 적는다. 검증이 host를 기다리는 중이면 그 자원도 적는다. 시험으로만 확인 |
| F58 | 21차에서 봄. 기준선 항목에서 원래 있던 실패가 "New failures"로, 이유가 `regression`으로 보인다. 바로 위의 설명("What fails here already is not counted against a task")과 어긋난다. 원인: 기준선은 비교할 앞 결과가 없어 `validate`가 실패한 시험을 모두 `diff.new`에 넣고, 화면은 종류를 가리지 않고 그대로 보인다. 태스크의 판정은 맞았다(원래 있던 실패를 새 실패로 세지 않음) | **고침(2026-12-23, 화면 b93, CL-182, 6.132)**: 기준선의 실패는 "Already failing"("이미 있던 실패")으로 적고 이유 `regression`은 보이지 않는다. 기록과 API의 값은 그대로다. 실제 daemon의 기준선을 개발 서버 화면에서 확인 |
| F59 | 21차의 정리에서 봄. Codex worker가 pytest를 돌린 작업 트리를 `cleanup`이 지우지 못한다(`git clean`: `.pytest_cache`를 열 수 없음). 정리는 멈추지 않고 그 작업 트리와 브랜치만 이유와 함께 남긴다. 원인: Python 3.15의 `mkdtemp`는 Windows에서 만든 계정·관리자·SYSTEM만 열 수 있는 폴더를 만들고, pytest는 `.pytest_cache`를 그것으로 만든다. Codex의 sandbox는 worker의 명령을 다른 Windows 계정으로 돌리므로, 관리자 권한이 아닌 사용자는 그 폴더를 지울 수 없다. 이 폴더는 엔진의 제외 목록(`**/.pytest_cache/**`)에 있어 결과에는 영향이 없었다 | **고침(2026-12-23, b93, CL-182, 6.132)**: Python 프로젝트의 worker 작업 트리에 `.pytest_cache`를 보통 폴더로 미리 만들어 둔다(Windows만). pytest는 있는 폴더를 그대로 쓰므로 정리가 지울 수 있다. 캐시를 끄는 방법은 `--lf`를 쓰는 프로젝트를 깨뜨려서 쓰지 않았다. 다른 계정이 닫은 폴더가 그래도 남으면 정리가 그 폴더와 이유를 적는다. 실제 Codex sandbox로 확인(모델 호출 없음). 21차에서 남은 폴더는 관리자만 지울 수 있다 |
| F65 | Antigravity에게 실제 리뷰를 한 번 시키며(2026-12-23, 6.133) 봄. 리뷰가 결과 없이 끝난다: 종료 코드 0, 출력 0바이트. 헤드리스 `agy`는 허락이 필요한 명령을 거절하면서 턴 전체를 취소하는데, 리뷰 지시문은 `git diff`를 쓰라고 한다. 엔진은 쓸 수 없는 리뷰로 읽으므로 승인으로 새지는 않는다. 엔진은 같은 후보를 한 번 더 리뷰한다: 리뷰어가 여럿이면 다음 리뷰어가 하고, Antigravity 하나뿐이면 두 번째도 같게 끝나 태스크가 멈춘다(코드로 본 것) | **고침**(2026-12-24, CL-183, 6.134, 엔진만): 변경 내용을 지시문에 넣고 명령을 부르지 말라고 알린다. 계획 에이전트에도 같은 규칙을 붙인다. `--settings`로 git만 허용하는 길은 이어 쓴 명령에 통하는지 알 수 없어 쓰지 않았다. 실제 리뷰 한 번으로 확인함(2026-12-24, 6.135): 명령을 부르지 않고 끝까지 답했고 심은 결함 둘을 찾았다. 실제 Run의 리뷰 둘과 계획 하나도 제대로 끝남(12-24, 22차 6.136): `planner`에도 써도 된다 |
| F66 | 22차에서 봄(2026-12-24, 6.136). 설정으로 Codex와 Claude 리뷰어의 모델과 추론 강도를 정할 수 없고(`model`은 `agy`에만 있음), 무엇으로 리뷰했는지 원장에도 남지 않는다. CLI의 기본값, 곧 사용자의 개인 설정을 따른다. 22차의 Codex 리뷰 둘은 `xhigh`로 돌았다. 판정에는 문제가 없었다 | 고침(2026-12-24, CL-184, b94, 6.137). `reviewers.<이름>`과 `planner`에 `model`과 `effort`를 적는다(예: `{"kind": "codex", "model": "gpt-6.3-astra", "effort": "medium"}`). 적지 않은 것은 전처럼 CLI의 설정을 따르고, 무엇으로 시켰는지는 사실·최종 패키지·화면에 남는다. 실제 Run에서도 확인함(12-24, 23차 6.139): 계획과 Claude 리뷰가 적은 모델로 돎. Codex 리뷰어로는 아직이다 |
| F67 | F66을 확인하다 봄(2026-12-24, 6.137). `managedrun/config.json`이 틀리면(모르는 강도, 없는 리뷰어 이름, JSON 오류) daemon은 "managed runs disabled: settings unreadable"과 이유를 로그에만 적고 모든 프로젝트의 관리 실행을 끈다. API와 화면은 "관리 실행 설정이 없다"고만 해서 무엇이 틀렸는지 알 수 없다. b16부터 그랬다 | 고침(2026-12-24, CL-185, b95, 6.138): 이유를 API의 답(409 `MANAGED_RUN_SETTINGS_UNREADABLE`, `managed-run-host`의 `settingsError`)과 화면 맨 위에 보인다. JSON이 깨졌으면 줄 번호도. 원격 호출자에게는 읽지 못했다는 것만. 파일을 고친 뒤 데몬을 다시 시작해야 한다. 데스크톱 앱에서는 아직 보지 않았다 |
| F68 | 23차에서 봄(2026-12-24, 6.139). Claude worker를 `claude-sonnet-5-6`으로 시작하면 `ACP session option "model" does not offer`로 실패한다. AO의 모델 목록은 제공자의 API에서, 채팅 세션의 목록은 Claude CLI의 선택 목록에서 와서 서로 다르다(CLI 2.1.346에는 5.6이 없음). 준비 상태와 계획에는 쓸 수 있다고 나온다. 엔진은 다음 후보로 넘어간다 | 고침(2026-12-25, CL-186, b96, 6.140): 설치된 Claude Code에 물어, 채팅 세션이 받지 않는 모델은 이유와 함께 `not_ready`로 두고 계획 에이전트에게 주지 않는다. 묻는 동안의 계획은 "잠시 뒤 다시". 리뷰어와 계획 에이전트에는 계속 쓸 수 있다. 실제 Claude worker로 확인(12-25, 24차 6.141): Sonnet 5.6이 태스크 둘을 끝냄 |
| F69 | 23차에서 봄(2026-12-24, 6.139). worker의 완료 보고에 있는 `open_issues`가 원장에만 남고 API·화면·최종 패키지에 나오지 않는다 | 고침(2026-12-25, CL-187, b96, 6.140): 태스크(API·화면)와 최종 패키지에 보인다. 알리기만 하고 막지 않는다. 실제 Run에서 확인(24차 6.141) |
| F70 | 23차에서 봄(2026-12-24, 6.139). 뒤 태스크의 리뷰가 앞 태스크의 결함을 찾아도, 범위 밖이면 문서의 "알려진 한계"로만 끝나고 소유자에게 따로 알리지 않는다 | 고침(2026-12-25, CL-188, b96, 6.140): 리뷰어가 `"outside": true`로 표시한 지적은 막지 않고 `OUTSIDE`로 남아 최종 패키지와 화면에 만든 태스크와 함께 보인다. 다시 열지는 소유자가 정한다. 실제 Antigravity 리뷰로 확인(24차 6.141) |
| F71 | 23차에서 봄(2026-12-24, 6.139). Codex worker가 화면을 보려고 전역 스킬과 PC 조작 도구로 사용자의 브라우저를 열려 했다. sandbox와 Codex의 승인 절차가 막았다. 관리 실행은 이것을 스스로 제한하지 않는다 | 고침(2026-12-25, CL-189, b96, 6.140): worker·리뷰어·계획 에이전트에서 Codex의 화면·브라우저 플러그인과 Claude Code의 데스크톱·Chrome 연결을 빼고, 지시에 규칙을 넣고, 그래도 부르려 하면 `worker_desktop`으로 남긴다. Antigravity는 규칙과 기록뿐. 실제 Run에서 확인(24차 6.141) |
| F72 | 24차에서 봄(2026-12-25, 6.141). 앞 태스크의 worker가 남긴 문제와 리뷰가 찾은 다른 태스크의 결함이, 그 파일을 고칠 뒤 태스크의 worker에게 전달되지 않는다. 소유자에게만 보인다 | 고침(2026-12-25, CL-190, b97, 6.142): 뒤 태스크가 시작할 때, 바꿀 수 있는 파일에 대해 남은 말을 지시에 넣는다. 24차의 기록으로 계산하면 T02가 `src/scientific.js:62`의 결함을 받는다. 실제 worker와 리뷰어로 확인(12-25, 25차 6.143) |
| F73 | 24차에서 봄(2026-12-25, 6.141). "worker가 남긴 문제" 목록에 뒤 태스크가 이미 고친 것도 표시 없이 남는다 | 고침(2026-12-25, CL-191, b97, 6.142): 가리킨 파일을 뒤 태스크가 바꿨으면 "changed since: 파일 by 태스크"를 붙인다. 고쳐졌다는 뜻은 아니므로 적용 전에 확인하는 것은 그대로다. 실제 Run에서 확인(25차 6.143) |
| F74 | 25차에서 봄(2026-12-25, 6.143). 계획 에이전트의 후보 목록에 Antigravity worker가 명령을 돌릴 수 없다는 말이 없다. 시험을 돌려야 하는 태스크의 후보로 고르고, 그 worker는 기준을 확인하지 못한 채 끝낸다 | 고침(2026-12-26, CL-192, b98, 6.144): 후보 목록에 "cannot run commands"와 설명이 나온다. 막지는 않으므로 승인 전에 배정을 본다. 실제 계획으로 확인(12-28, 26차 6.145) |
| F75 | 25차에서 봄(2026-12-25, 6.143). 소유자가 쓰기 범위를 넓혀 준 것이 리뷰어에게 전달되지 않는다. 태스크의 목표와 어긋난 변경이라고 막는 지적이 나온다 | 고침(2026-12-26, CL-193, 6.144): 리뷰어가 넓힌 경로와 worker가 한 말을 받는다. 실제 리뷰로는 아직(26차에 범위 확장이 없었음) |
| F76 | 25차에서 봄(2026-12-25, 6.143). 이의와 고침을 함께 낸 보고의 재심은 이의만 판정한다. 이미 고친 지적이 막는 것으로 남아 보수가 하나 더 들고, 예산이 없으면 멈춘다 | 고침(2026-12-26, CL-194, 6.144): 고친 것이 있으면 새 후보로 고정하고, 리뷰 하나가 이의와 함께 판정한다. 보수 예산을 더 쓰지 않는다. 실제 리뷰로는 아직(26차에 이의가 없었음) |
| F77 | 25차에서 봄(2026-12-25, 6.143). 승인한 리뷰의 사소한 지적이 뒤 태스크의 worker에게도 최종 패키지에도 가지 않는다 | 고침(2026-12-26, CL-195, b98, 6.144): minor는 그 파일을 바꿀 수 있는 뒤 worker에게 가고, minor와 nit은 최종 패키지의 `review_notes`와 화면에 보인다. 최종 패키지는 실제로 확인(12-28, 26차 6.145), 뒤 worker에게 가는 것은 아직 |
| F78 | 25차에서 봄(2026-12-25, 6.143). 여러 번 보고한 태스크의 남긴 문제에 같은 문제가 다른 문장으로 되풀이된다(12건 중 7건) | 고침(2026-12-26, CL-196, 6.144): 보수 지시가 앞 목록을 보이고 다음 보고가 그것을 대신한다. 25차의 T04로 계산하면 12건 → 5건. 실제 worker로는 아직(26차에 두 번째 보고가 없었음) |
| F79 | 26차에서 봄(2026-12-28, 6.145). 헤드리스 Claude 리뷰(`claude -p`)가 결과 없이 끝난다. Claude Code가 대화에 "무엇을 하는지 몇 마디로 말하고 이어 가라"는 알림을 스스로 넣고, 모델이 그 말만 하고 차례를 끝냈다. 리뷰가 무효가 되어 다른 리뷰어가 다시 했고, 173초와 찾은 지적 셋이 사라졌다. 계획 에이전트도 같은 방식으로 부른다 | 고침(2026-12-28, CL-197, 6.146, 엔진만): 결과가 없으면 같은 대화를 한 번 이어 결과를 묻고, 지시문에 중간 말을 따로 쓰지 말라고 적는다. 실제 `claude -p` 리뷰로 확인함(일부러 일찍 끝낸 대화를 이어 결과를 받음). 저절로 생긴 것과 계획 에이전트로는 아직 |
| F80 | 26차에서 봄(2026-12-28, 6.145). worker가 "소유자의 판단이 필요하다"고 적은 문제가 최종 패키지의 남긴 문제 15건 가운데 한 줄로만 보인다 | 고침(2026-12-29, CL-198, b99, 6.147): worker가 보고의 `owner_decisions`에 따로 적고, 최종 패키지와 화면에서 먼저, 적용을 승인하는 창에서도 보인다. 26차 기록의 사본과 개발 화면으로 확인함. 어긋난 요구를 심은 작은 일 하나에서 실제 Claude worker가 두 목록을 알맞게 나눠 적었다. 실제 Run으로는 아직 |
| F81 | 27차에서 봄(2026-12-29). 멈춘 태스크를 풀며 적은 소유자의 메모를 리뷰어가 모른다 | 고침(2026-12-29, b100, 6.150, CL-201): 리뷰어의 지시에도 싣는다. 27차 기록으로 확인함. 실제 Claude 리뷰 한 번이 메모를 따른 결과를 승인했고, 메모를 뺀 같은 리뷰는 막았다(6.150). 실제 Run에서 봄(28차, 6.156) |
| F82 | 27차에서 봄(2026-12-29). worker가 스스로 멈추면 "분류 불가 실패"로 보이고 멈춘 까닭과 질문이 어디에도 보이지 않는다 | 고침(2026-12-29, b100, 6.150, CL-202): F-BLOCKED로 분류하고 worker의 말을 화면과 `status`에 보인다. 27차 기록으로 확인함. 실제 Claude worker가 멈추며 한 말이 보이는 것도 봤다(6.150) |
| F83 | 27차에서 봄(2026-12-29). 앞 태스크가 소유자의 몫으로 남긴 것과 소유자가 정한 것이 파일 이름이 맞을 때만 뒤 태스크에 전해진다. T06이 같은 것을 다시 만나 7시간 28분 멈췄다 | 고침(2026-12-29, b100, 6.150, CL-203): 이어받는 태스크에는 파일과 상관없이 전한다. 27차 기록으로 확인함. 실제 Claude worker는 소유자가 정한 것으로는 멈추지 않았으나 소유자에게 남긴 것은 멈춘 까닭으로 들었다: 문구를 고쳤고, 고친 문구로 실제 Run에서 봄(28차, 6.156) |
| F84 | 27차에서 봄(2026-12-29). "처음부터 다시"를 고르며 적은 메모가 아무에게도 가지 않는다 | 고침(2026-12-29, b100, 6.150, CL-201): 새 작업자의 첫 지시에 싣는다. 27차 기록으로 확인함. 새로 시작한 실제 Claude worker가 메모를 따랐다(6.150) |
| F85 | 27차에서 봄(2026-12-29). 계획 에이전트가 요청의 어긋남을 스스로 정해 목표에 적는데 소유자는 모른 채 승인한다 | 고침(2026-12-29, b100, 6.150, CL-204): 계획의 `owner_decisions`에 따로 적고 승인하는 창에 보인다. 시험과 표본을 넣은 화면으로 확인함. 실제 계획 에이전트가 열 가지를 적는 것을 봄(28차, 6.156) |
| F86 | 27차에서 봄(2026-12-29, 6.151). worker가 소유자가 정할 것을 적어도 그 태스크가 멈추지 않으면 알림이 가지 않는다. T03이 01:08에 적은 것을 소유자는 T06이 멈춘 02:13에야 알았다 | 고침(2026-12-29, b101, 6.152, CL-205): 적힌 때 알리고, Run이 도는 동안 화면이나 `decide`로 답한다. 답은 그 태스크와 이어받는 태스크의 작업자와 리뷰어에게 간다. 27차 기록의 사본으로 확인함. 실제 Run에서 봄(28차, 6.156) |
| F87 | 27차에서 봄(2026-12-29, 6.151). worker의 명령 하나가 멈춰도 태스크의 시간 한도(F40, 이때 45분)까지는 아무도 모른다. 입력을 기다리는 `cat`이 600초를 썼다 | 고침(2026-12-29, b103, 6.154, CL-207): 한 명령이 5분이면서 가장 긴 검증의 3배를 넘으면 화면과 `status`에 보이고 한 번 알린다. 소유자가 세션에서 turn을 중지하면 worker는 남은 일을 마저 끝낸다. 지시문에도 적었다. 23~27차의 기록을 되돌려 보니 멈춘 명령 둘만 알린다. 실제 Run으로는 아직(28차에는 그런 명령이 없었다) |
| F88 | 27차에서 봄(2026-12-29, 6.151). 검증이 느려져도 아무도 말하지 않는다. 한 번이 11초에서 55초가 됐고, 한 파일에 있는 시험 여섯이 그 대부분이다 | 고침(2026-12-30, b104, 6.155, CL-208): 계획 에이전트와 worker가 검증 한 번의 시간과 느린 시험을 듣고, 느린 시험은 제 파일로 나누라는 말을 듣는다. Run이 검증을 5초 이상이면서 5분의 1 이상 느리게 하면 최종 패키지가 어느 태스크와 어느 시험 때문인지 말한다. 시간 때문에 멈추지는 않는다. 23~27차의 기록을 되돌려 보니 24·26·27차에만 말한다. 실제 Run에서 봄(28차, 6.156) |
| F89 | F86을 고치며 봄(2026-12-29, 6.152). daemon을 다시 켜면 아직 열린 결정의 알림이 닫히고 다시 나지 않는다. AO가 시작할 때 세션이 기다리는 상태가 아니면 그 세션의 `needs_input` 알림을 모두 닫기 때문이다. 보류와 적용 승인의 알림도 전부터 그랬다 | 고침(2026-12-29, b102, 6.153, CL-206): 관리 실행이 낸 알림은 AO가 닫지 않고, 관리 실행 서비스가 시작할 때 이어받아 닫는다. 같은 뿌리의 셋(도는 동안 닫힘, 세션 자신의 알림을 삼킴, 닫힌 결정을 다시 알리지 못함)도 함께 고쳤다. 27차 기록의 사본으로 확인함. 실제 Run에서 봄(28차, 6.156) |
| F90 | 28차에서 봄(2026-12-31, 6.156). daemon을 껐다 켜면(드라이버의 `stop`이나 PC 재시작) 끝나지 않은 worker의 세션이 멈춘 채 남고, 엔진(`engine/task.go`의 `sendRepair`)이 거기에 그대로 보내 태스크가 "implementing step failed"로 멈춘다. 까닭은 화면의 글에 없고 `retry`만 하면 되풀이된다 | 열림. 넘기는 법: `POST /api/v1/sessions/<id>/resume-agent` 뒤에 `resolve-hold -Decision retry`. v0.16.2로 옮긴 뒤 고친다(CL-209) |
| F91 | 28차에서 봄(2026-12-31, 6.156). 리뷰가 드문 경우를 계속 찾아 수정이 끝나지 않는다. worker가 "소유자가 정할 것"으로 적은 것도 리뷰어가 막아, 답이 오기 전에 고칠 기회를 다 쓴다(T02가 여섯 번 판정받음, 53분쯤) | 열림. v0.16.2로 옮긴 뒤 고친다(CL-209) |
| F92 | 28차에서 봄(2026-12-31, 6.156). 일을 마친 Claude worker의 세션이 하나에 약 410 MB를 계속 쥐고(17절의 F17과 같은 뿌리), 검증이 메모리를 20.6분 기다려도 알리지 않는다 | 열림 |
| F93 | 28차에서 봄(2026-12-31, 6.156). 정할 것이 여럿이어도 알림은 첫 하나만 말하고, 목록이 바뀌어도 그대로이며, 멈춤의 알림은 까닭을 말하지 않는다 | 열림 |
| F94 | v0.16.2를 포장하며 봄(2026-12-31, 6.158). 포장한 AgentO가 원본 저장소의 최소 버전을 읽어, 원본이 그 값을 올리면 "지원이 끝났다"는 창과 함께 앱이 꺼진다. v0.14.7에도 있다 | 고침(2026-12-31, p14, 6.158): 업데이트 채널이 없는 앱은 묻지 않는다. `main`의 v0.14.7용 patch에는 넣지 않음 |
| F95 | v0.16.2 앱을 띄우며 봄(2026-12-31, 6.158). 앱 안에 원본의 이름("Orchestrator"), 클라우드 로그인과 안내, "Star Us"가 남아 있고 `api.aoagents.dev`의 공개 안내를 읽는다. AgentO의 버전 번호가 따로 없어 다시 만들어도 0.16.0이다 | 열림: 설치 파일(순서 6) 전에 정한다 |

## 20. 10차 실측(통합 충돌 해결 CL-104) — 준비 2026-11-28

목적: 통합 충돌 해결 worker(6.46)를 실제 daemon·실제 Codex로 본다. 결과 표는 `evaluation_plan.md` 6.47절에 적는다.

계획: `templates/plan-ten.json` — T01 `sub`(calc/sub.py), T02 `mul`(calc/mul.py)은 병렬이고 둘 다 `calc/__init__.py` 끝에 import 줄을 더한다(범위 겹침 경고 `W-SCOPE-OVERLAP`, 의도). 나중에 통합되는 쪽이 `calc/__init__.py`에서 충돌한다. T03 `square_diff`는 T01·T02에 code 의존이라 해결된 통합 결과 위에서 시작한다. 오프라인 계획 검사: 승인 가능, 경고 1개(2026-11-28).

준비(2026-11-28 끝남): 9차 데이터를 `C:\Users\user\.ao-e2e.run9`로 보관 → `setup -MaxWorkers 2` → `isolation-check`(5/5 통과) → `start`(pid 15616, port 3911, 이 세션의 PowerShell에서 띄움) → `register` → `create -Plan ten` = **`run-3437896ecb2a`**, 기준 `adc82b5`. 기준선(pytest) 통과, 계획 승인 대기.

절차(굵은 단계는 매번 사용자에게 묻는다):
1. `watch -Seconds 3`(백그라운드) → **`approve-plan`**.
2. 볼 것: T01·T02가 같은 기준에서 병렬로 시작 → 먼저 채택된 쪽 통합 → 다른 쪽 `RouteDecided{resolve_conflict, F-MERGE, integration}`(보류 아님) → 그 태스크의 새 attempt(기준 = 통합 tip), 시작 지시의 "통합 충돌 해결" 절, 작업 트리의 `calc/__init__.py`에 충돌 표시(첫 turn 전) → 해결 후보의 gate·검증·리뷰·채택 → 통합 → T03 시작(두 import가 모두 있는 tip) → 최종 패키지.
3. 충돌 표시가 남은 채 보고하면 `fail_conflict` → 같은 attempt 수리. 통합 예산(3)을 다 쓰면 보류.
4. 확인: 원장의 `RouteDecided`(resolve_conflict) 1개, 해결 attempt의 `DispatchReserved.base_sha` = 첫 통합의 tip, 패키지의 `calc/__init__.py`에 두 import, 보류 없음.
5. **`approve-apply`** → `applied`. `cleanup -DryRun` → `cleanup`. 기록 파일에 `.run10-conflict`를 붙여 복사.

예상 비용: worker turn 약 4~6회(T01·T02·해결 1·T03, 수리 포함), 리뷰 약 4~6회. Run 한도 agent 120분, 검증 60분, integration 3회.

### 20.1 10차 결과(2026-11-28)

결과 표는 `evaluation_plan.md` 6.47. 절차 1~4 그대로: 충돌이 실제로 났고(`calc/__init__.py`), T02의 새 attempt가 통합 tip 위에서 충돌 표시를 풀어 한 번에 통과했다. 보류 0, 새 결함 없음. 최종 패키지 tip `89ab12a` → 적용 A1(`main` = `89ab12a`, verified). 정리로 작업 트리 4개 제거(seq 45). 기록: `logs\facts-run10-conflict.txt`, `run-id.run10-conflict.txt`, `lint.run10-conflict.json`(watch는 돌리지 않아 host·timeline 기록 없음).


## 21. 11차 실측(화면 승인, 제안 중 멈춤·거두기, 안전 지점 대기) — 준비 2026-12-01

목적: 소유자의 승인 세 가지(계획, 계획 새 버전, 적용)와 정리를 `b12.ps1`이 아니라 관리 실행 화면의 버튼으로 내고 Run을 끝까지 보낸다(B10의 남은 것). 같은 Run에서 9차 뒤에 고친 F19(제안 중에는 바뀔 수 있는 태스크가 새 일을 하지 않는다)와 거두기, 그리고 영향 태스크의 turn이 열린 채로 승인했을 때의 대기를 본다(B09의 남은 것). 결과 표는 `evaluation_plan.md` 6.52절에 적는다. 결정은 CL-112.

계획: 9차와 같은 `templates/plan-nine.json`(v1)과 `templates/plan-nine-v2.json`(v2).

화면: AO 프런트의 개발 서버(`.claude/launch.json`의 `ao-renderer-web-daemon`, `http://localhost:5199/#/managed-runs`)가 시험 daemon(`http://127.0.0.1:3911`)을 직접 부른다. daemon은 기본으로 데스크톱 앱의 origin만 받으므로 이 실측 동안만 `start -AllowOrigin http://localhost:5199`로 띄운다(이 PC의 loopback origin만 받는다). 화면에 없는 것: 새 버전의 제안과 거두기(`propose-migration`, `withdraw-migration`), A3.

누가 누르나: 사용자가 Browser 창에서 직접 누르거나(그 클릭이 승인이다), 단계마다 사용자에게 물은 뒤 Claude가 누른다. 어느 쪽이든 명령은 화면에서 나간다.

준비(2026-12-01 끝남): `stop`(10차 daemon pid 15616) → 10차 데이터를 `C:\Users\user\.ao-e2e.run10`으로 보관 → `setup -MaxWorkers 2` → `isolation-check`(5/5 통과) → `start`(pid 36456, port 3911, 기본 origin) → `register` → `create -Plan nine` = **`run-2eaad30ee01c`**, 기준 `adc82b5`. 기준선(pytest) 통과, 계획 승인 대기. 이 상태에서 `http://localhost:5199` origin은 403, 개발 서버 화면은 "Loading managed runs…"에 머문다(daemon이 거부, 의도된 경계).

절차(굵은 단계는 매번 사용자에게 묻는다: origin 허용, 구독 사용, 대상 브랜치 변경):
1. **origin 허용**: `stop` → `start -AllowOrigin http://localhost:5199` → `http://localhost:5199` origin은 200, 다른 origin은 403인지 확인 → 개발 서버 시작 → 화면에 Run이 보이는지 확인(계획 4태스크, 기준선 통과, CLI 준비 상태). 계획 승인 대기 Run은 daemon을 다시 띄워도 그대로다(6.38).
2. `watch -Seconds 3`(백그라운드) → **화면의 "Approve plan"** → 확인 대화상자 → T01·T02 시작.
3. 제안 1(구독을 쓰지 않는다): T01의 turn이 열려 있을 때 `propose-migration -Plan nine-v2`. 볼 것: 화면에 "A new plan version waits for your approval" 구역(승계 T02, 변경 T01, 제거 T04, 신규 T05, 멈춤 T01·T03·T04)과 "Approve plan version" 버튼. T01은 열린 turn을 끝내고 보고하지만 그 뒤 새 일을 하지 않는다(대기 사유 `plan_migration_proposed`). T04는 worker 자리가 비어도 시작하지 않는다. T02는 통합까지 간다.
4. 거두기: `withdraw-migration`. 볼 것: 화면의 구역과 버튼이 사라지고, T01이 이어 가고(gate·검증·리뷰), T04가 시작한다. 미리보기 digest는 제안부터 거두기까지 바뀌지 않아야 한다.
5. 제안 2: 영향 태스크의 turn이 열린 순간(T01 통합 뒤 T03의 첫 turn, 또는 T04의 turn)에 `propose-migration -Plan nine-v2` → 곧바로 **화면의 "Approve plan version"**. 볼 것: 구역이 "A new plan version is approved"와 "Waiting for the turn to finish: T0x"로 바뀌고, turn이 끝난 뒤 이행된다(`PlanMigrated`): T01·T03 다시, T05 시작, T04 결과가 매니페스트에서 빠짐. turn이 승인 전에 끝나면 대기는 보이지 않는다: 그때는 "보지 못함"으로 적는다.
6. 최종 패키지가 준비되면 화면에서 변경 내용·근거·위험 요약 확인 → **화면의 "Approve apply"** → `applied`(C:의 시험 저장소 `main`만 바뀐다).
7. 화면의 "Clean up work trees". 기록 파일에 `.run11-ui`를 붙여 복사.
8. 되돌리기: 개발 서버 종료 → `stop` → `start`(기본) → `http://localhost:5199` origin이 다시 403인지 확인.

확인: 원장의 `PlanApproved`·`MigrationApproved`·적용 승인이 화면에서 나간 명령인지는 명령 ID로 가른다(화면은 UUID, `b12.ps1`은 `b12-<종류>-…`). 미리보기 digest가 제안 1 동안 같은지, 멈춘 태스크에 그동안 새 `DispatchReserved`가 없는지, 이행 뒤 T02의 attempt가 이행 전과 같은지.

알아 둘 것:
- 계획 라운드는 3이다. 처음 제안 1 + 제안 1 + 제안 2로 다 쓴다(거두기는 라운드가 아니다). 제안 2의 승인이 거부되어 다시 제안하려면 `grant_budget`(planning)이 필요하다.
- 화면은 5초마다 다시 읽는다: 제안 뒤 버튼이 뜨기까지 최대 5초. 승인은 화면이 읽은 미리보기 digest를 이름으로 대므로 그 사이 미리보기가 바뀌었으면 거부되고 이유가 대화상자에 남는다.
- **2026-12-23부터(F41, b85) 개발 서버 화면은 읽기만 된다.** 일반 브라우저로 연 화면에는 소유자 증명이 없어서 승인·보류 해제 같은 버튼이 403 `MANAGED_RUN_OWNER_REQUIRED`로 거절된다. 결정은 `b12.ps1`의 명령(데이터 폴더의 키로 증명을 만들어 보낸다)이나 데스크톱 앱의 화면에서 한다. 아래와 다른 절에 적힌 "화면의 버튼으로 승인"은 그 전의 기록이다.
- 드라이버 변경: `start -AllowOrigin <origin>`. 주지 않으면 `AO_ALLOWED_ORIGINS`를 지우고 시작하므로 셸에 남은 값이 경계를 넓히지 못한다.

예상 비용: worker turn 약 7~9회, 리뷰 약 7회(9차와 같은 계획). Run 한도 agent 120분, 검증 60분.

진행(2026-12-01):
- 1단계 끝. 사용자가 origin 허용을 승인("허용하고 화면 열기"). `stop`(pid 36456) → `start -AllowOrigin http://localhost:5199`(pid 33888). origin별 응답: `http://localhost:5199` 200(`Access-Control-Allow-Origin`이 그 값, preflight 204), `app://renderer` 200, `http://127.0.0.1:5199`·`http://localhost:5173`·`http://evil.example` 403. 개발 서버(`ao-renderer-web-daemon`)의 `http://localhost:5199/#/managed-runs`에 Run `run-2eaad30ee01c`가 "Awaiting plan approval", "Decisions waiting: 1"로 보이고, 상세에 버튼 "Approve plan"·"Cancel run", 태스크 4개(`plan_not_approved`), 계획 4태스크(T03은 "After: T01"), CLI 준비 상태(worker-codex ready, claude 셋은 not checked), 기준선 pass(시험 1건, 1.6초)가 나온다. 콘솔 오류 없음. 왼쪽 프로젝트 목록의 `ao-demo`·`docs-site`는 개발 서버 웹 모드의 견본 자료(`lib/mock-data.ts`)이고 daemon의 것이 아니다.
- 2단계 끝(01:23 KST). 사용자 결정 "Claude가 누르기". 화면의 "Approve plan" → 확인 대화상자("Approve this plan? Worker sessions start and use your agent subscriptions.") → `PlanApproved`(seq 5, 명령 ID `be6a0390-…` = UUID, 화면에서 나간 명령). T01·T02 시작, T04는 worker 자리 대기.
- 3단계 끝. 제안 1(seq 10, `b12-propose-6fec9285`, T01·T02의 turn이 열린 때). 화면에 구역 "A new plan version waits for your approval"과 "Approve plan version" 버튼이 실제 daemon 응답으로 그려졌다: 유지 T02·T03, 다시 T01, 빠짐 T04, 추가 T05, 끝나는 attempt T01/att-7535e8bac0d5, 멈춤 T01·T03·T04(T03은 아직 시작 전이라 stale이 아니라 유지). T01은 turn을 끝내고 보고(seq 11)한 뒤 48초 동안 다음 단계(동결·검증)로 가지 않았고 대기 사유 `plan_migration_proposed`. T04는 worker 자리가 비어도 시작하지 않았다. T02는 검증·리뷰·통합까지 갔다(seq 13~18). 그동안 미리보기 digest `51d3943f…` 그대로, 새 `DispatchReserved` 없음.
- 4단계 끝. `withdraw-migration`(seq 19, 01:25:25). 화면에서 구역과 버튼이 사라졌고, 같은 초에 T04가 예약(seq 20), 2초 뒤 T01이 동결·검증·리뷰·통합으로 이어 갔다(seq 21~26).
- 5단계 끝(사용자가 미리 승인: "미리 승인"). T03의 turn이 열린 것을 보고 제안 2(seq 30, 01:26:28, T03·T04의 turn이 열린 때). 미리보기: 유지 T02, 다시 T01, 빠짐 T04, 추가 T05, stale T03, 끝나는 attempt T03·T04, 통합에서 빠지는 결과 T01, 멈춤 T01·T03·T04. 화면의 "Approve plan version" → 대화상자("Approve this plan version?") → `MigrationApproved`(seq 31, 01:26:46, 명령 ID `45e8c59e-…` = UUID). 화면이 "A new plan version is approved", "Waiting for the turn to finish: T03, T04"로 바뀌었다. T03 보고(01:27:13) → T04 보고(01:27:22) → 같은 초에 `ManifestRebuilt`(T01 빠짐)·`PlanMigrated`(seq 35): 승인부터 이행까지 36초를 기다렸다. 이행 뒤 T01 attempt 2, T05 attempt 1, T03 attempt 2(T01 통합 뒤). T02의 attempt는 이행 전과 같다(att-95745fcc5509). 9차와 다른 점: T04는 통합 전이라 "매니페스트에서 빠짐"이 아니라 attempt가 끝났고, 매니페스트에서 빠진 것은 T01의 v1 결과다.
- 최종 패키지(seq 65, 01:30:26): `sha256:f3a6b438…`, tip `81795b8`, 항목 T02·T01·T05·T03, 최종 검증 18건 통과, 리뷰 5건 approve(다른 provider), 보류 0. 계획 승인부터 7분. 원장 기록 `logs\facts-run11-ui.txt`(65건).
- 본 것(화면): **F23** 이행 뒤에도 상세의 "Plan" 구역이 이전 계획(v1: T04가 있고 T05가 없고 T01 문구가 예전)을 보인다. 페이지를 다시 읽으면 v2가 나온다. 원인: 계획 조회(`useManagedRunPlan`)가 한 번만 읽고 다시 읽는 조건에 계획 digest가 없다. 그 밖에: 미리보기 구역은 태스크 ID만 보이고 새 버전의 정의(문구·범위)는 화면에 없다. Browser 창이 가려져 있으면 화면이 5초 주기로 다시 읽지 않는다(가려진 문서에서는 주기 조회가 멈춘다): 적용 승인 대기로 바뀐 것이 화면에 30초쯤 늦게 보였다.
- 6단계 끝(사용자 결정 "적용 승인"). 화면의 "Approve apply" → 대화상자 → `ApplyApproved`(seq 66, 01:35:30, 명령 ID `fa77deb1-…` = UUID) → `ApplyCompleted{A1, verified}`: `main` `adc82b5` → `81795b8`, 적용 뒤 `main`에서 pytest 18건 통과.
- 7단계 끝. 화면의 "Clean up work trees" → 대화상자("Work trees whose changes are saved in the run's snapshots are removed. Work trees with unsaved changes are kept.") → `WorkspacesCleaned`(seq 68, 명령 ID `ed590d63-…` = UUID): 5개 제거, 2개 남김(이행으로 끝난 T03 attempt 1 `b12-sample-3`과 T04 `b12-sample-4`: 스냅숏에 없는 변경). 화면에는 "Removed 5, kept 2."만 나온다. 기록을 `.run11-ui`로 복사.
- 8단계 끝. 개발 서버 종료 → `stop`(pid 33888) → `start`(pid 39344, 기본 origin) → `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200.
- 결과 표는 `evaluation_plan.md` 6.52. 남은 것: 새 버전의 정의를 화면에서 보기, 정리에서 남긴 작업 트리의 이유 표시. F23은 같은 날 고쳤다(b46, 6.53): 다음 화면 실측에서 이행 뒤 "Plan" 구역이 페이지를 다시 읽지 않아도 새 계획으로 바뀌는지 본다.
- F23 고침의 실제 daemon 확인(12-01, `evaluation_plan.md` 6.54, 구독 사용 없음): 11차 데이터를 `.ao-e2e.run11`로 보관하고 새로 준비한 뒤(`setup` → `isolation-check` → `start -AllowOrigin` → `register` → `create -Plan nine` = `run-dc52310a03e2`), 계획 승인 대기 Run에 `propose-migration -Plan nine-v2`를 보냈다(승인 전에는 새 `PlanProposed`, 계획 라운드 2/3). 화면의 "Plan" 구역이 다시 읽지 않고 약 3초 뒤 v2로 바뀌었다. 이행 뒤의 경우는 보지 않았다(구독 사용). origin은 기본으로 되돌렸다(pid 13592). 이 Run은 계획 승인 대기로 남아 있다: 다음 실측은 새로 준비한다(`.ao-e2e`를 `.ao-e2e.f23-check`로 보관).
- b47(12-01, `evaluation_plan.md` 6.55) 뒤 다음 화면 실측에서 볼 것: (1) 제안 뒤 미리보기 구역 아래에 새 버전의 T01(changed)과 T05(new)의 정의가 나오는지, (2) 이행 뒤 "Plan" 구역이 다시 읽지 않아도 v2로 바뀌는지(b46), (3) 정리 뒤 남긴 작업 트리가 이유·경로와 함께 나오는지(11차에서는 이행으로 끝난 attempt 2개가 남았다). `ao.exe`가 b47 뒤 빌드여야 (1)이 나온다: 옛 daemon이면 구역에 digest가 다르다는 오류가 나온다.

## 22. 12차 실측(화면: 11차 뒤에 고친 세 가지의 실제 확인) — 준비 2026-12-01

목적: 11차 뒤에 고친 화면 세 가지가 시험 근거만 있다. 같은 계획으로 한 번 더 돌려 실제 daemon에서 본다. 결과 표는 `evaluation_plan.md` 6.56절에 적는다.

1. **b47 새 버전의 정의**: 새 버전이 제안되면 미리보기 구역 아래 "Tasks as the new version defines them"에 T01(changed)과 T05(new)가 v2의 문구·변경 범위·완료 조건으로 나온다. T02·T03·T04의 정의는 거기 나오지 않는다.
2. **b46 이행 뒤의 Plan 구역**: 이행(`PlanMigrated`) 뒤 페이지를 다시 읽지 않아도 "Plan" 구역이 v2로 바뀐다(T04 없음, T05 있음, T01 새 문구). 승인 전 재계획의 경우는 6.54에서 봤다.
3. **b47 남긴 작업 트리**: 정리 뒤 "Removed n, kept m." 아래에 남긴 작업 트리마다 태스크·attempt·이유·경로가 나온다. 11차에서는 이행으로 끝난 attempt 2개(T03 attempt 1, T04)가 "changes that no snapshot of the run holds"로 남았다. 남긴 것이 없으면 "보지 못함"으로 적는다.

계획: 11차와 같은 `templates/plan-nine.json`(v1) → `templates/plan-nine-v2.json`(v2). 화면과 origin 허용 방식은 21절과 같다. 11차에서 본 것(제안 중 멈춤, 거두기)은 되풀이하지 않는다: 제안은 한 번이다.

준비(2026-12-01 끝남): `stop`(pid 35296) → F23 확인용 데이터를 `C:\Users\user\.ao-e2e.f23-check`로 보관 → `setup -MaxWorkers 2` → `isolation-check`(5/5 통과) → `start`(pid 14600, port 3911, 기본 origin: `http://localhost:5199` 403, `app://renderer` 200) → `register` → `create -Plan nine` = **`run-5d960acc4bb8`**, 기준 `adc82b5`, 계획 digest `sha256:9bc54c84…`. 계획 승인 대기. `ao.exe`는 12-01 12:41 빌드(b47까지: `/plan?digest=`가 있다).

절차(굵은 단계는 매번 사용자에게 묻는다: origin 허용, 구독 사용, 대상 브랜치 변경):
1. **origin 허용**: `stop` → `start -AllowOrigin http://localhost:5199` → 그 origin 200, 다른 origin 403 확인 → 개발 서버(`ao-renderer-web-daemon`) → `http://localhost:5199/#/managed-runs`에서 Run 상세 열기. **Browser 창을 보이게 둔다**(가려지면 5초 조회가 멈춘다).
2. `watch -Seconds 3`(백그라운드) → **화면의 "Approve plan"** → T01·T02 시작.
3. 제안: T01이 통합된 뒤 T03의 첫 turn이 열렸을 때(T04의 turn도 열려 있으면 더 좋다) `propose-migration -Plan nine-v2`. 이 시점이어야 이행으로 끝나는 attempt에 스냅숏에 없는 변경이 남아 3번을 볼 수 있다. 볼 것(1번): 정의 구역의 T01·T05, 요청 기록의 `GET …/plan?digest=sha256:26712ad1…` 1회, "Plan" 구역은 아직 v1.
4. **화면의 "Approve plan version"**(구독 사용이 늘어난다) → 열린 turn이 끝난 뒤 이행. 볼 것(2번): 다시 읽지 않은 채 "Plan" 구역이 v2로 바뀌는 시각(이행 fact 시각과의 차이), 그때 `/plan` 요청 1회. 미리 페이지에 표식을 심어 같은 적재임을 확인한다(6.54의 방법).
5. 최종 패키지 → 화면에서 변경 내용·근거·위험 요약 확인 → **화면의 "Approve apply"** → `applied`(C:의 시험 저장소 `main`만 바뀐다).
6. 화면의 "Clean up work trees". 볼 것(3번): 남긴 작업 트리 목록. `cleanup -DryRun`의 결과와 대조. 기록 파일에 `.run12-ui`를 붙여 복사.
7. 되돌리기: 개발 서버 종료 → `stop` → `start`(기본) → `http://localhost:5199` 403 확인.

알아 둘 것:
- 계획 라운드는 3이다: 처음 1 + 제안 1 = 2. 승인이 거부되면 한 번 더 제안할 수 있다.
- 제안 시점에 영향 태스크의 turn이 열려 있지 않으면 이행이 곧바로 일어난다: 1번은 승인 전에 본다(제안 뒤, 승인 전).
- 옛 `ao.exe`로 띄우면 정의 구역에 digest가 다르다는 오류가 나온다(화면이 다른 문서를 보이지 않는다).

예상 비용: 11차와 비슷하다(worker turn 약 7~9회, 리뷰 약 7회). Run 한도 agent 120분, 검증 60분.

진행(2026-12-01):
- 1단계. 사용자가 origin 허용을 승인("허용하고 화면 열기"). `stop`(pid 14600) → `start -AllowOrigin http://localhost:5199`(pid 40532), origin별 응답 확인. 개발 서버 화면에 Run이 계획 승인 대기로 보임. 이 세션은 열린 창이 없어 Browser 창을 앞으로 꺼내지 못했다(가려진 채로 진행).
- 2단계(14:15:52). 사용자 결정 "Claude가 누르기". 화면의 "Approve plan" → `PlanApproved` seq 5.
- 3단계(14:17:43). T03의 turn이 열리기를 기다리는 스크립트가 `propose-migration -Plan nine-v2`를 보냄. 4.7초 뒤 화면에 정의 구역(T01 changed, T05 new): 볼 것 1 통과.
- 4단계(14:20:42). 사용자 결정 "새 버전 승인". 화면의 "Approve plan version" → 열린 turn이 없어 0.5초 뒤 이행. 4.7초 뒤 "Plan" 구역이 다시 읽지 않고 v2: 볼 것 2 통과.
- 5단계(14:40:02). 최종 패키지는 14:23:39에 나왔다. 사용자 결정 "적용 승인". 화면의 "Approve apply" → `main` `adc82b5` → `11fef1d`, pytest 18건 통과.
- 6단계(14:41:21). 화면의 "Clean up work trees" → "Removed 5, kept 2."와 남긴 작업 트리 2개(T03 attempt 1, T04: "changes that no snapshot of the run holds")의 경로: 볼 것 3 통과. `cleanup -DryRun`과 같다.
- 7단계. 개발 서버 종료 → `stop`(pid 40532) → `start`(pid 39352, 기본 origin) → `http://localhost:5199`·`http://127.0.0.1:5199` 403, `app://renderer` 200.
- 결과 표는 `evaluation_plan.md` 6.56. 찾은 것: 가려진 창의 갱신 지연(다시 봄), 닫힌 대화상자 뒤 첫 클릭이 먹지 않음(원인 미확인), 정리 22초 동안 진행 표시 없음.
- 알게 된 것: 원장의 명령 ID 열 이름은 `command`다(`managedrun_facts`: seq, run_id, type, module, task_id, attempt_id, principal, command, cause, at, payload). Browser 도구의 요청 기록 앞 숫자는 시각이 아니라 요청 번호다: 순서만 믿는다. `host.csv`는 지우지 않으면 지난 실측의 표본이 이어진다.
- 원인(12-01 밤, `evaluation_plan.md` 6.57): 갱신 지연은 문서가 `hidden`이 되면 화면의 주기 조회가 멈추는 것이다(Browser 창은 마지막으로 건드린 30초쯤 뒤 `hidden`). b48부터는 다시 건드리는 순간 읽는다. 첫 클릭은 보이지 않는 창이 프레임을 그리지 않아 닫힌 대화상자의 덮개가 남은 것이다. 보이지 않는 창으로 화면 실측을 할 때: 대화상자를 닫은 뒤 다음 버튼을 누르기 전에 화면 캡처를 한 번 하고, 화면의 시각을 재려면 30초 안에 한 번씩 페이지를 건드린다. 정리 대화상자에는 b48부터 진행 표시가 있다.
- b48 화면의 확인(12-02, `evaluation_plan.md` 6.58, 구독 사용 없음): 사용자 승인으로 origin을 다시 허용해(pid 31352) 이 Run의 상세를 열었다. 다시 읽은 뒤에도 정리 기록이 보였고, 정리를 한 번 더 눌러 진행 표시(3.1초)와 새 결과("Removed 0, kept 2.", seq 67)를 봤다. 가려진 문서는 26.8초 뒤 조회가 멈췄고 다시 보인 1~2 ms 뒤 읽었다. origin은 기본으로 되돌렸다(pid 17588). 거두기 버튼은 다음 화면 실측에서 본다: 제안(`propose-migration`) 뒤 화면의 "Withdraw plan version" → 다시 제안 → "Approve plan version".

## 23. AgentO 앱 포장 (CL-148, 설치 확인 CL-151, 회사 이름 CL-152) — 2026-12-18, 12-19, 12-20

AO 작업본에서 AgentO fork를 Windows 앱으로 묶는다. fork는 원본 AO와 이름, app ID, 실행 파일(`agento.exe`), 상태 폴더(`~/.ao/agento`: 데이터·DB·Electron 프로필), daemon 포트(3021), 파이프가 다르고, 업데이트 채널이 없다. 그래서 원본과 함께 설치하거나 돌려도 겹치지 않는다(함께 실행 6.92, 함께 설치 6.97).

1. 준비물:
   - AO 작업본: patch 64개(b74까지) 적용, `frontend/node_modules` 설치됨.
   - Go와 Node.
   - Visual Studio의 C++ 빌드 도구(MSVC): `better-sqlite3`를 Electron 44용으로 컴파일한다. 미리 빌드된 파일이 없다. 이 PC에는 Visual Studio 2026이 있다.
2. 처음 빌드는 인터넷에서 받는다(6.92). **받기 전에 사용자에게 묻는다.**
   - 받는 것: Electron 158 MB, Node.js 36 MB, agent-browser 18 MB, ACP 런타임 npm 패키지, NSIS 도구, Electron 헤더.
   - 다음부터는 캐시를 쓴다: `%LOCALAPPDATA%\electron\Cache`, `%LOCALAPPDATA%\electron-builder\Cache`, `~/.electron-gyp`.
   - Claude 데스크톱 앱 안에서 돌린 빌드가 `%LOCALAPPDATA%`에 새로 만든 캐시 폴더는 그 앱만 본다. 다른 터미널에서 빌드하면 다시 받는다.
3. 빌드(Git Bash, `frontend`에서, 작업공간 자원 예약으로, 약 8분):
   ```
   AO_APP_VARIANT=agento GOTOOLCHAIN=auto npm run make
   ```
   - `out/AgentO-win32-x64/agento.exe`: 설치 없이 실행.
   - `out/make/AgentO Setup <버전>.exe`: 사용자 범위 설치 파일, 서명 없음. 게시자와 회사 이름은 variant의 `companyName`(fork는 AgentO, b73).
   - `AO_APP_VARIANT`를 빼면 원본 정체성으로 빌드된다. 모르는 값이면 빌드가 실패한다.
4. 끝나면 `frontend/node_modules/better-sqlite3/build`를 지운다. Electron용으로 컴파일된 것이라 Node로 도는 시험에는 맞지 않는다. 다음 포장 때 다시 만들어진다.
5. 새 버전은 다시 빌드해 설치한다. fork에는 업데이트 채널이 없다.
6. 원본과 함께 실행·설치를 다시 확인하려면(6.92, 6.97):
   - 원본은 기준 commit의 깨끗한 worktree에서 따로 빌드한다: 설치 없이 실행만이면 `npm run package`, 설치 파일까지면 `npm run make`.
   - `node_modules`를 junction으로 이으면 그 worktree의 Forge 설정에 `derefSymlinks: true`가 필요하다. Git Bash에서 `cmd /c mklink /J`는 `MSYS_NO_PATHCONV=1`을 붙인다.
   - 설치·실행·확인·제거는 Claude 데스크톱 앱 안의 도구가 아니라 사용자의 터미널(앱의 터미널 탭)에서 한다. 앱 안의 도구가 `%LOCALAPPDATA%`·HKCU에 쓴 것은 그 앱만 본다. **설치 전에 사용자에게 묻는다**(파일 이름·크기·출처).
   - 설치: `"<설치 파일>" /S /currentuser`(앱을 켜지 않는다). 설치 폴더는 `%LOCALAPPDATA%\Programs\agento`, `…\Programs\agent-orchestrator`. 제거: `"<설치 폴더>\Uninstall <실행 파일>.exe" /currentuser /S`.
   - 띄우기 전에 바깥으로 나가는 것을 끈다: daemon 변수 여섯(`b12.ps1`과 같음), 데이터 폴더마다 빈 파일 `telemetry_opt_out`(`~/.ao/data`, `~/.ao/agento/data`), 원본은 `~/.ao/update-settings.json`(`"enabled":false`). 그래도 daemon의 가격표 GET, Claude 로그인 확인(`api.anthropic.com/v1/models`), 원본의 업데이트 확인은 나간다.
   - 원본은 `~/.ao`를 만들고 `ao-app://`를 자기 exe로 등록한다. 제거 프로그램은 `ao-app://`와 Windows 알림 설정의 app ID 항목을 남긴다. 끝나면 정리를 사용자에게 묻는다.
7. 실측 daemon(`b12.ps1`)은 이 앱과 별개다. 여전히 `b12/bin/ao.exe`, `~/.ao-e2e`, 포트 3911을 쓴다.
8. 설치하지 않고 앱의 결정 버튼만 따로 확인하려면(6.117):
   - 임시 홈 폴더를 만들어 `USERPROFILE`과 `HOME`으로 주고, 그 안에 `Downloads`·`Desktop` 같은 표준 폴더를 먼저 만든다. 없으면 앱의 시작이 멈춘다. 데이터 폴더에 빈 파일 `telemetry_opt_out`을 두고 `b12.ps1`과 같은 daemon 변수를 끈다.
   - `out/AgentO-win32-x64/agento.exe`를 `--remote-debugging-port`(127.0.0.1만)로 띄우고 그 포트로 화면을 조작한다. Run은 대상 브랜치마다 하나만 만들 수 있다.
   - 취소는 구독을 쓰지 않는다. "Approve plan"은 worker를 시작하므로 사용자에게 먼저 묻는다. 증명과 키의 값은 출력하지 않는다.
9. v0.16.2(브랜치 `v0.16.2-b104`, 6.158):
   - Node 24로 돌린다. 더 새 Node면 포장이 거부된다(그 판에서는 앱 없이 성공한 것처럼 끝난다).
   - 포장은 `node_modules` 안에서 `better-sqlite3`를 다시 컴파일한다. 다른 작업 트리와 링크로 나눠 쓰는 `node_modules`에서 포장하지 않는다: 작업 트리와 의존성의 사본을 따로 만든다(약 5분, 폴더 약 4 GB).
   - 회귀 스크립트가 깐 의존성을 복사했으면 `mklink /J frontend\node_modules\@aoagents\product-ui packages\product-ui`를 먼저 만든다. 없으면 "Failed to locate module @aoagents/product-ui"로 멈춘다.
   - 내려받는 단계는 따로 먼저 돌릴 수 있다: `build-daemon`, `prepare-agent-browser`, `build-acp-runtime`(`frontend/scripts`). `make`는 있는 것을 다시 받지 않는다.
   - 앱에 git이 보이지 않으면(PATH) 안내 창이 화면을 막는다. 처음 켜면 도구와 harness를 고르는 화면이 먼저 나온다("Skip setup").
   - 창을 닫아도 앱과 daemon은 트레이에 남는다. 끝내려면 트레이에서 종료한다. 시험에서는 디버그 포트의 `Browser.close`를 쓴다. 화면 안에서 `window.close()`를 부르지 않는다(종료 중 예외 창에서 멈춤).
   - 부르는 주소는 `--log-net-log=<파일>`로 남긴다(Chromium의 것만. 앱의 Node 쪽은 `Get-NetTCPConnection`으로 본다).

## 24. 13차 실측(실제 worker·리뷰어 Run을 화면으로, 메모리 대기, F21, 화면의 A3) — 2026-12-19

결과 표는 `evaluation_plan.md` 6.95절이다. 사용자가 "실제 Run 측정"에서 "화면으로 Run 하나"를 골랐다.

준비:
- 앞 데이터는 `C:\Users\user\.ao-e2e.pre13`으로 보관했다(승인 전에 취소된 Run 7개).
- `setup -MaxWorkers 2` 뒤 `data\managedrun\config.json`의 `host.max_validations`를 2로 고쳤다(`setup`은 1로 쓴다).
- `isolation-check`(5/5) → `start -AllowOrigin http://localhost:5199` → `register` → `create -Plan nine` = `run-9f2092ff9fc1`.
- 이 PC의 새 세션에서는 `setup`·`start` 때마다 `$env:B12_CODEX_DIR`에 Codex 앱 bin(`%LOCALAPPDATA%\OpenAI\Codex\bin\a159911ff70742e9`)을 준다.

절차(굵은 단계는 사용자에게 물었다):
1. **origin 허용**, 개발 서버 `ao-renderer-web-daemon`, `http://localhost:5199/#/managed-runs`.
2. 기준선이 `host_memory`로 기다리면 화면의 "Capacity waits"와 원장을 기록하고, **기다릴지** 묻는다. 다른 프로그램은 끄지 않는다.
3. 기록 두 개를 백그라운드로 띄운다: 2초 표본(Run 상세의 활동·host 대기·태스크, OS의 commit 여유)과 변경 스트림(`curl -sN …/managed-run-events`에 시각을 붙임).
4. **계획 승인**(화면). 리뷰 활동이 뜨면 화면을 캡처한다("Reviewing", "Running now").
5. 최종 패키지가 나오면 **대상 이동**(시험 저장소 `main`에 README 한 줄 commit) → 화면의 Run 밖 활동 경고 → **첫 적용 승인**(기본 방식, 적용 안 됨이 목적) → 재구성 → 새 패키지에서 대기 사유가 비었는지(F21: `apply_hint`만 남음).
6. **A3 적용 승인**(화면 대화상자의 "Only a result branch (A3)" → "Make the result branch") → 결과 브랜치를 내보내 pytest.
7. `cleanup -DryRun` → 화면의 "Clean up work trees" → 결과 줄과 미리 보기 대조.
8. 원장을 `b12\logs\facts-run13-ui.txt`로, 표본과 스트림을 `samples-run13-ui.jsonl`·`sse-run13-ui.log`로 옮긴다. 개발 서버 종료 → `stop` → `start`(기본)로 403 확인 → `stop`.

알아 둘 것:
- 메모리 게이트는 commit 여유에서 작업 추정치(검증 2000 MB)를 뺀 값이 바닥(8192 MB) 이상이어야 통과시킨다. 이 PC는 다른 세션의 작업과 에뮬레이터가 있으면 여유가 1~10 GB로 오르내린다. 그러면 검증이 한 번에 하나만 들어가 host 검증 상한 2의 병렬을 볼 수 없다.
- 리뷰(Claude)는 한 번에 7~10초라 2초 표본에 잡힌다. 검증(pytest 1초 남짓)은 표본에 잘 잡히지 않는다: 원장의 시각을 쓴다.
- 보이지 않는 Browser 창에서는 닫은 대화상자의 덮개가 남아 다음 클릭이 막힌다. 화면을 한 번 캡처한 뒤 누른다(6.57).
- 원장 시각은 UTC다(KST = UTC+9).

## 25. 14차 실측(실제 계획 에이전트: 질문, 실행 중 새 버전, 거두기, 재구성 뒤 F24 화면) — 2026-12-20

결과 표는 `evaluation_plan.md` 6.99절이다. 사용자가 "계획 에이전트 실측"을 고르고 시나리오를 "미리 허락"했다: origin 허용, 계획 에이전트 호출, 계획·새 버전·적용 승인, 대상 이동, 정리를 Claude가 화면에서 낸다. 계획에서 벗어나면 멈추고 묻는다.

준비:
- 13차 데이터를 `C:\Users\user\.ao-e2e.pre14`로 옮겨 보관했다. 시험 저장소도 그 안에 있어 `setup`이 새로 만든다.
- `setup -MaxWorkers 2` 뒤 `data\managedrun\config.json`의 `host.max_validations`를 2로 고쳤다.
- `isolation-check`(5/5) → `start -AllowOrigin http://localhost:5199` → `register`.
- 요청 파일: 요구 3개(곱셈, 나눗셈, 반올림). REQ-03의 .5 처리 방식은 일부러 정하지 않고, notes에 "추측하지 말고 계획하기 전에 물어 달라"를 적었다.
- 13차와 같이 기록 두 개(2초 표본, 변경 스트림)를 백그라운드로 띄웠다.

절차와 결과:
1. 처음 요청: 개발 서버는 웹 모드(`VITE_NO_ELECTRON=1`)라 "Request a plan" 양식의 프로젝트 목록이 견본(`ao-demo`, `docs-site`)이다. `b12-sample`을 고를 수 없어서 같은 API를 드라이버로 불렀다: `plan-request -File <요청>`.
2. 질문: 에이전트가 10초 만에 `needs_input`이 됐다(질문 1개: .5를 짝수 쪽으로 보낼지, 0에서 먼 쪽으로 보낼지).
   - 화면의 "Plan requests"에 "Needs your answer", 질문, 답하는 칸이 나오고, 사이드바의 수가 1이 됐다.
   - 웹 모드에서는 OS 알림 함수가 비어 있어 알림은 볼 수 없다.
   - 화면에서 (B)로 답하자 15초 뒤 계획이 나왔다: 요청 개정 2, Run `run-plan-5d705b7eec74`, 태스크 3개.
3. 화면의 "Approve plan" → T01·T02가 시작하고, T03은 worker 자리를 기다렸다.
4. 첫 새 버전 요청과 거두기:
   - 화면의 "Ask for a new plan version"으로 요청했다(T03에 digits 인자, 새 태스크 power).
   - 계획 에이전트가 약 36초 만에 제안했다: 유지 T01·T02, 다시 T03, 추가 T04, 멈춤 T03.
   - 화면의 "Withdraw plan version" → T03이 다시 자리를 기다렸다.
5. 두 번째 요청과 이행:
   - T03이 시작한 뒤 같은 의견으로 다시 요청 → 약 22초 만에 제안. 끝낼 attempt에 T03 att-1이 들어갔다.
   - 화면의 "Approve plan version" → "Waiting for the turn to finish: T03" → 24초 뒤 이행됐다.
6. 적용:
   - 최종 패키지가 나온 뒤(계획 승인부터 5분 8초) 시험 저장소 `main`에 README 한 줄을 commit했다.
   - 화면에 Run 밖 활동 경고가 나왔다.
   - 화면의 "Approve apply"(기본) → 거부 → 5초 만에 재구성 → 화면에서 F24 문장 확인.
   - 다시 화면의 "Approve apply" → 적용됐다(A1, `ee1dd36` → `85fb466`, pytest 27 통과).
7. 화면의 "Clean up work trees" → 4개 제거, 1개 남김(이행으로 끝난 T03 attempt 1). 드라이버의 `cleanup -DryRun`과 같다.
8. 기록을 `b12\logs\facts-run14-ui.txt`(62건), `samples-run14-ui.jsonl`(193), `sse-run14-ui.log`(387줄)로 옮겼다. 개발 서버 종료 → `stop` → `start`(기본) → `http://localhost:5199`가 403인지 확인 → `stop`.

알아 둘 것:
- 웹 개발 서버의 계획 요청 양식에서는 프로젝트를 고를 수 없다(견본 목록). 양식으로 보내는 실측은 Electron 앱에서 한다.
- 계획 라운드는 3이다: 처음 계획 1번과 새 버전 요청 2번.
  - 질문과 답은 Run이 생기기 전이라 라운드에 들지 않는다.
  - 거두기도 라운드에 들지 않는다.
- 새 버전 요청은 그 Run을 만든 계획 요청을 daemon이 들고 있을 때만 된다. 실측 도중에 daemon을 다시 띄우지 않는다.
- 대상 이동 commit의 파일이 태스크의 범위와 겹치면 재구성이 충돌한다. 그래서 새 태스크는 README 말고 `calc/power.py`로 골랐다.
- 실측 뒤 Codex의 worker 세션이 `~/.codex`에 쌓인다. 보관할지는 사용자에게 묻는다(12-02와 같은 방법).

## 26. 15차 실측(b74의 실제 확인: 재구성 뒤 "Changes", 정리가 남긴 작업 트리의 에이전트, 문구와 알림) — 2026-12-20

결과 표는 `evaluation_plan.md` 6.101절이다. 사용자가 "b74 화면 실측"을 고르고 시나리오를 "미리 허락"했다. 계획에서 벗어난 두 곳은 따로 물었다: 계획 에이전트의 질문에 답하고 한 번 더 요청하기, 남는 작업 트리를 손으로 만들기.

준비:
- 14차 데이터를 `C:\Users\user\.ao-e2e.pre15`로 옮겨 보관했다.
- `setup -MaxWorkers 2` → `host.max_validations` 2 → `isolation-check`(5/5) → `start -AllowOrigin http://localhost:5199` → `register`.
- 요청 파일: 요구 3개(곱셈, 나눗셈, 반올림). 이번에는 .5 처리를 정해 두고, README를 바꾸지 말라고 적었다.
- 기록 두 개(2초 표본, 변경 스트림)를 백그라운드로 띄웠다.

절차와 결과:
1. 처음 요청은 드라이버로 보냈다(`plan-request -File`). 18초 뒤 태스크 1개의 계획이 나왔다. 화면 "Approve plan".
2. 새 버전 1: 화면에서 요청 → 21초 뒤 제안 → 문구가 사라졌다(F28) → 화면 "Withdraw plan version" → 문구가 다시 나오지 않았다.
3. 새 버전 2:
   - 다시 요청하자 계획 에이전트가 질문했다(power가 요구에 없음).
   - 사용자 결정으로 화면에서 답했다(T03 빼기) → 제안 → 화면 "Approve plan version".
   - 그사이 첫 최종 패키지가 나와 있었고, 이행이 Run을 실행 단계로 되돌렸다.
4. 새 버전 3: T02가 일하는 동안 요청했다. 계획 에이전트가 돈 뒤 엔진이 "budget exhausted: planning rounds"로 거부했다(F31).
5. 적용:
   - 최종 패키지가 나온 뒤 시험 저장소 `main`에 README 한 줄을 commit했다.
   - 화면 "Approve apply" → 거부 → 9초 만에 재구성 → 화면 "Changes"는 6개 그대로, README 없음(F26).
   - 알림 수를 확인했다(F28·F29).
   - 다시 화면 "Approve apply" → A1 적용, pytest 8개 통과.
6. 정리:
   - `cleanup -DryRun`에서 모두 제거 대상이었다.
   - 사용자 결정으로 이행으로 끝난 T01 att-1 작업 트리에 저장 안 된 파일 하나를 넣었다 → dry run `kept`·`would_stop`.
   - 화면 "Clean up work trees" → "Its agent was stopped…". Codex 프로세스가 끝나고, 세션은 `exited`, 트리는 남았다(F27).
7. 기록을 `b12\logs\facts-run15-ui.txt`, `samples-run15-ui.jsonl`, `sse-run15-ui.log`로 옮겼다. 개발 서버 종료 → `stop` → `start`(기본)로 403 확인 → `stop`.

알아 둘 것:
- 계획 라운드는 Run마다 3이다.
  - 거둔 새 버전도 한 라운드를 쓴다.
  - 질문과 그 답은 한 라운드 안이다.
  - 라운드가 다한 요청도 계획 에이전트를 부른다(F31). 라운드를 남겨 두려면 거두기 시험을 줄인다.
- 정리가 작업 트리를 남기는 것은 스냅숏에 없는 변경이 있을 때다.
  - 이행이 turn이 끝난 뒤에 일어나면(이번 T01 att-1) 변경이 이미 스냅숏에 있어 지워진다.
  - 14차처럼 열린 turn을 기다린 이행이라야 저절로 남는다.
- 새 버전 요청은 첫 최종 패키지가 나온 뒤에도 된다. 승인하면 Run이 실행 단계로 돌아가고, 적용 승인 결정과 그 알림이 없어진다.
- 계획 에이전트가 계획을 태스크 하나로 만들 수 있다. 실행 중 새 버전을 보려면 그 태스크가 turn을 끝내기 전에 요청한다.
- 실측 뒤 worker의 Codex 세션이 `~/.codex`에 쌓인다. 보관할지는 사용자에게 묻는다.

## 27. 16차 실측(b75·b76의 실제 확인: 질문 중의 문구, 라운드가 다한 Run, 재구성 뒤의 알림, turn 끝의 지연) — 2026-12-21

결과 표는 `evaluation_plan.md` 6.104절이다. 사용자가 "실측 진행"을 고르고 시나리오를 "미리 허락"했다. 계획에서 벗어난 곳은 없었다.

준비:
- 15차 데이터를 `C:\Users\user\.ao-e2e.pre16`로 옮겨 보관했다.
- `$env:B12_CODEX_DIR`(Codex 앱의 `bin\a159911ff70742e9`)를 두고 `setup -MaxWorkers 2` → `host.max_validations` 2 → `isolation-check`(5/5) → `start -AllowOrigin http://localhost:5199` → `register`. `B12_CODEX_DIR` 없이 `setup`하면 "newer Codex not found"가 나온다.
- 요청 파일: 15차와 같은 요구 3개(`packageId` b12-calc-round16).
- 기록 두 개(2초 표본, 변경 스트림)를 백그라운드로 띄웠다.
- 드라이버의 `logs\run-id.txt`는 계획 에이전트가 만든 Run을 따라가지 않는다. 드라이버로 Run에 요청하기 전에 지금 Run ID로 바꾼다(처음에 15차 Run으로 가 404가 났다).

절차와 결과:
1. 처음 요청은 드라이버로 보냈다(`plan-request -File`). 20초 뒤 태스크 1개의 계획이 나왔다. 남은 라운드 2. 화면 "Approve plan".
2. 새 버전 A(T01이 일하는 동안):
   - 화면에서 power를 더하자는 의견으로 요청 → 22초 뒤 질문 → 문구가 사라졌다(F30 확인).
   - 화면에서 답 → 제안, 남은 라운드 1 → 화면 "Withdraw plan version".
3. 새 버전 B:
   - 요구 안의 작은 요청 → 16초 뒤 제안, 남은 라운드 0 → 화면 "Withdraw plan version".
   - 양식 대신 안내가 나왔다. 드라이버 요청은 409였고 계획 에이전트는 불리지 않았다(F31 확인).
4. T01의 turn이 끝나고 0.216초 뒤 Run이 보고를 남겼다(b76 확인). 그 turn 동안 worker 세션의 `session_updated`가 약 120번 왔다(F33).
5. 적용:
   - 최종 패키지 뒤 종 단추 1. 시험 저장소 `main`에 README 한 줄을 commit했다.
   - 화면 "Approve apply" → 거부 → 5초 만에 재구성 → 종 단추 2(F32).
   - 다시 화면 "Approve apply" → A1 적용, pytest 24개 통과.
6. 정리: 화면 "Clean up work trees" → 작업 트리·브랜치·검증용 작업 트리가 지워졌다.
7. 기록을 `b12\logs\facts-run16-ui.txt`, `samples-run16-ui.jsonl`, `sse-run16-ui.log`로 옮겼다. 개발 서버 종료 → `stop` → `start`(기본)로 403 확인 → `stop`.

알아 둘 것:
- 질문을 끌어내려면 요구에 없는 기능(power)을 의견에 넣는다. 15차와 16차 모두 그 의견에 질문했다(15차는 두 번째 요청에서).
- 라운드를 다 쓰는 데는 처음 계획과 새 버전 두 번이면 된다. 질문과 그 답은 한 라운드 안이고, 거둔 것도 든다.
- 재구성 뒤 알림은 적용 거부 전후로 `GET /api/v1/notifications?status=all`의 `unreadCount`와 종 단추의 `aria-label`을 본다.
- turn 끝의 지연은 AO DB의 `conversation_turns.completed_at`과 원장의 `CompletionReported` 시각으로 잰다(읽기 전용).
- 세션이 데스크톱 앱 창에 열려 있지 않으면 Browser 창을 보일 수 없다. 화면은 글로 읽고, 시간은 원장으로 잰다.

## 28. 17차 실측(b77의 실제 확인: 재구성 뒤의 알림, 활동 상태로 거른 깨우기) — 2026-12-21

결과 표는 `evaluation_plan.md` 6.106절이다. 사용자가 "b77 실측"을 고르고 시나리오를 "미리 허락"했다. 계획에서 벗어난 곳은 없었다.

준비:
- 16차 데이터를 `C:\Users\user\.ao-e2e.pre17`로 옮겨 보관했다.
- 27절과 같다: `$env:B12_CODEX_DIR`, `setup -MaxWorkers 2`, `host.max_validations` 2, `isolation-check`, `start -AllowOrigin http://localhost:5199`, `register`.
- 요청 파일: 16차와 같은 요구 3개(`packageId` b12-calc-round17).
- 기록 두 개(2초 표본, 변경 스트림)를 백그라운드로 띄웠다. 드라이버의 `logs\run-id.txt`는 계획이 나온 뒤 새 Run ID로 바꿨다.

절차와 결과:
1. 처음 요청은 드라이버로 보냈다. 23초 뒤 태스크 1개의 계획이 나왔다. 화면 "Approve plan". 새 버전 요청은 하지 않았다(F30·F31은 16차에서 확인).
2. T01의 turn이 끝나고 0.173초 뒤 Run이 보고를 남겼다. 그 세션의 신호 137개 가운데 거르기를 지나는 것은 5개다(F33 확인).
3. 적용:
   - 최종 패키지 뒤 종 단추 1. 시험 저장소 `main`에 README 한 줄을 commit했다.
   - 화면 "Approve apply" → 거부 → 5초 만에 재구성. 앞 알림이 읽음으로 닫혀 종 단추 1(F32 확인, 16차는 2).
   - 다시 화면 "Approve apply" → A1 적용, pytest 6개 통과.
4. 정리: 화면 "Clean up work trees" → 작업 트리·브랜치·검증용 작업 트리가 지워졌다.
5. 기록을 `b12\logs\facts-run17-ui.txt`, `samples-run17-ui.jsonl`, `sse-run17-ui.log`로 옮겼다. 개발 서버 종료 → `stop` → `start`(기본)로 403 확인 → `stop`.

알아 둘 것:
- 거르기를 지난 신호의 수는 AO DB의 `change_log`(`session_updated`)를 읽기 전용으로 읽어, 세션마다 마지막 활동 상태와 끝이 바뀐 행만 센다. daemon은 이 수를 따로 남기지 않는다.
- 적용 뒤 종 단추의 1은 끝난 결정의 알림이다. CL-154의 사용자 결정대로 닫기만 하고 읽음으로 하지 않는다.
- 시험 저장소의 pytest는 `python -I`로는 찾지 못한다. 내려받은 트리에서 보통 모드(`python -m pytest -q -p no:cacheprovider`)로 돌린다.

## 29. 18차 실측(실제 Run의 후보 검증 병렬) — 2026-12-21

결과 표는 `evaluation_plan.md` 6.107절이다. 사용자가 "후보 검증 병렬 실측"을 고르고 시나리오를 "미리 허락"했다.

준비:
- 17차 데이터를 `C:\Users\user\.ao-e2e.pre18`로 옮겨 보관했다.
- 28절과 같다: `$env:B12_CODEX_DIR`, `setup -MaxWorkers 2`, `isolation-check`, `start -AllowOrigin http://localhost:5199`, `register`.
- `setup` 뒤 `data\managedrun\config.json`에서 `host.max_validations`를 2로, 검증 profile `pytest`에 60초 검사를 더했다:
  `{"id": "settle", "required": true, "timeout_sec": 180, "argv": ["python", "-I", "-B", "-c", "import time; time.sleep(60)"]}`.
  이 저장소의 pytest는 1초쯤이라 그대로는 두 검증이 겹칠 수 없다.
- 요청 파일: 요구 2개(곱셈, 나눗셈, `packageId` b12-calc-round18). 메모에 "요구마다 태스크 하나로 나눈다(REQ-01은 T01, REQ-02는 T02). 두 태스크는 서로 다른 파일만 바꾸므로 함께 진행할 수 있다"를 적었다.
- daemon을 띄운 뒤 commit 여유가 4.6 GB였다(다른 프로젝트 세션의 평가가 메모리를 씀). 그 프로그램은 건드리지 않고, 계획 에이전트를 부르기 전에 commit 여유가 14 GB 넘게 두 번 이어질 때까지 기다렸다.

절차와 결과:
1. 드라이버로 요청 → 24초 뒤 태스크 2개의 계획. 화면 "Approve plan".
2. 기준선(약 61초) 뒤 worker 둘이 함께 돌았다. 두 turn은 9초 차이로 끝났다.
3. 두 후보 검증이 52.8초 동안 함께 돌았다(표본 24개, 화면의 검증 2/2, pool 작업 트리 둘).
4. 그 뒤 다른 세션의 평가가 다시 메모리를 써 통합 검증이 2분 16초 기다렸고, T01의 리뷰는 그 뒤에 섰다. 그 통합 검증은 결과를 0 ms로 다시 썼다(F34).
5. 최종 패키지 → 화면 "Approve apply"(A1) → pytest 4개 통과 → 화면 "Clean up work trees".
6. 기록을 `b12\logs\facts-run18-ui.txt`, `samples-run18-ui.jsonl`, `sse-run18-ui.log`로 옮겼다. 개발 서버 종료 → `stop` → `start`(기본)로 403 확인 → `stop`.

알아 둘 것:
- 후보 검증이 겹치려면 검증이 worker 둘의 끝 차이보다 길어야 한다. 이번 두 turn은 9초 차이였다.
- 겹침은 2초 표본의 `activities`(종류 `candidate`, 태스크 둘)와 원장의 `ValidationCompleted` 시각에서 `duration_ms`를 빼 잰다.
- 이 PC는 다른 프로젝트 세션(GPU 평가)이 몇 분씩 10 GB 넘는 메모리를 쓴다. 실측 전에 자원 예약 상태와 commit 여유를 본다.

## 30. 19차 실측(계획 그래프를 실제 daemon의 화면에서) — 2026-12-21

결과 표는 `evaluation_plan.md` 6.110절이다. 사용자가 "계획 그래프 실제 daemon 화면 확인"을 요청하고 범위를 "실행·새 버전까지 보고 취소"로, 계획 검사 표시는 "보지 않음"으로 골랐다. 새 버전 승인, 적용 승인, 계획 에이전트 호출은 범위에 없다.

준비:
- 18차 데이터를 `C:\Users\user\.ao-e2e.pre19`로 옮겨 보관했다.
- 29절과 같다: `$env:B12_CODEX_DIR`, `setup -MaxWorkers 2`, `isolation-check`, `start -AllowOrigin http://localhost:5199`, `register`.
- `setup` 뒤 `data\managedrun\config.json`의 검증 profile `pytest`와 `pytest-policy`에 30초 검사를 더했다:
  `{"id": "settle", "required": true, "timeout_sec": 180, "argv": ["python", "-I", "-B", "-c", "import time; time.sleep(30)"]}`.
  `host.max_validations`는 그대로 1이다. 검증 중과 리뷰 중이 화면에 몇 표본 동안 보이게 하려는 것이다.
- 개발 서버 `ao-renderer-web-daemon`(5199), 페이지 `http://localhost:5199/#/managed-runs`.

순서:
1. `create -Plan nine` → Run 상세를 연다. 승인 대기의 그래프(노드, 선, 모양 요약, digest, 줌, List·Graph, 상세).
2. 화면 "Approve plan". 2초마다 노드의 글·좌표를 daemon의 Run 상세와 견준다(페이지 안에서 `fetch`로 같은 daemon을 읽어 `button[data-task]`의 글과 `data-live`, `path[data-flow]`와 견줌).
3. T01·T02가 통합되고 T03이 일하는 동안 `propose-migration -Plan nine-v2`. 알림 안의 버전 그래프를 미리보기와 견준다.
4. 화면 "Withdraw plan version" → Run이 이어지는 것을 본다.
5. 화면 "Cancel run" → 취소된 Run의 그래프. 테마를 어둡게 바꿔 본다.
6. 화면 "Clean up work trees". 일하던 worker가 있으면 한 번 더 누른다(첫 번째는 남기고, 두 번째에 에이전트를 멈춘다).
7. `reports`로 기록을 남기고, 개발 서버 종료 → `stop` → `start`(기본)로 403을 확인 → `stop`.

알아 둘 것:
- 드라이버로 만든 Run에는 계획 요청이 없어 계획 검사 표시가 그래프에 나오지 않는다. 그것을 보려면 계획 에이전트가 만든 계획이 필요하다(구독 사용).
- 미리보기의 `stop`은 "태스크/attempt"다. 나머지 목록은 태스크 ID다(F36).
- 새 버전이 걸려 있는 동안 끝난 worker의 태스크는 `implementing`인 채 멈춘다. 그래프는 그것을 실행 중으로 그린다(F37).
- 화면 소스를 고치다 형 오류가 나면 개발 서버가 페이지를 통째로 다시 읽는다. 페이지 안에 심은 기록은 그때 사라진다.
- 취소한 Run의 일하던 worker는 정리를 두 번 눌러야 멈춘다. 저장되지 않은 변경이 있는 작업 트리는 남는다.
- 이번 Run의 Codex 세션 4개가 `~/.codex`에 남아 있다. 18차의 세션 둘도 그대로다. 보관은 사용자가 정한다.

## 31. 20차 실측(Codex·Claude·Antigravity가 모두 후보인 Run) — 2026-12-23

결과 표는 `evaluation_plan.md` 6.118절이다. B23의 S7이고, Claude worker와 Antigravity worker의 첫 실측이다. 사용자가 "S7 실측"을 고르고 시나리오를 "미리 허락"했다.

준비:
- 세 CLI의 로그인을 확인한다. Claude Code의 저장된 로그인은 만료돼 있어도 그 CLI를 한 번 쓰면 스스로 새로 고친다.
- 19차 데이터를 `C:\Users\user\.ao-e2e.pre20`으로 옮겨 보관했다.
- `$env:B12_CODEX_DIR`에 더해 Claude worker에는 `$env:AO_ACP_RUNTIME_DIR = '<AO>\frontend\resources\acp-runtime'`이 필요하다. 앱을 포장할 때 만들어진 폴더라 이 PC에서는 내려받을 것이 없다(Node 22.23.2, claude-agent-acp 0.70.0).
- `setup -MaxWorkers 2` 뒤 `data\managedrun\config.json`을 고친다: `worker_bindings`와 `plan_defaults.worker_binding`을 빼고, `pool`(모델 셋과 한 줄 설명, `max_risk`, `default`)과 `"assignment": {"mode": "quota_pace"}`를 넣는다. 모델은 **그 CLI의 세션 목록에 있는 것만** 쓴다(F50).
- `isolation-check`, `start -AllowOrigin http://localhost:5199`, `register`. 2초 표본 기록을 백그라운드로.

절차와 결과:
1. `plan-request -File templates\request-mixed.json` → 약 40초 뒤 태스크 4개의 계획. 배정과 이유를 읽고 드라이버로 승인(화면은 읽기만 된다: CL-167).
2. T01·T03이 함께 시작, T02는 자리를 기다림. T01·T02는 Antigravity, T03은 Codex, T04는 Claude.
3. 3분 5초 뒤 최종 패키지. 적용 전에 결과를 따로 푼 사본에서 시험했다.
4. `approve-apply`(A1) → `cleanup -DryRun` → `cleanup` → `reports`.
5. 개발 서버 종료 → `stop` → `start`(기본)로 403 확인 → `stop`.

알아 둘 것:
- 실제 모델은 세션마다 `GET /api/v1/sessions/{id}/conversation/config-options`로 읽는다. Codex는 빈 목록을 주므로 `~/.codex/sessions`의 기록에서 `model`과 `effort`를 본다. Claude worker의 기록은 `~/.claude/projects`에 작업 트리의 경로 이름으로 남는다.
- Claude worker의 세션은 사용자의 Claude Code 설정을 물려받는다. worker의 기록에서 다른 모델을 부른 것이 없는지 함께 본다(이번에는 없었다).
- Antigravity worker는 명령을 시도하면 turn이 끝난다(F51). `RouteDecided`가 `F-STALL`·`request_report`인 것은 그 때문이다.
- 이번 Run의 Codex 세션 1개가 `~/.codex`에 남아 있다. 18차의 둘과 19차의 넷도 그대로다. 보관은 사용자가 정한다.

## 32. 21차 실측(실제 프로젝트의 복제본, 데스크톱 앱으로) — 2026-12-23

결과 표는 `evaluation_plan.md` 6.120절이다. 샘플이 아닌 프로젝트의 첫 실측이다. 사용자가 준비를 본 뒤 "지금 시작"이라고 허락했다.

준비(구독 없음):
- 폴더를 따로 둔다: 이번에는 `C:\Users\user\.ao-t21`(포트 3921). `env.ps1`이 `B12_SOURCE`(원본 저장소), `B12_ROOT`, `B12_PORT`, `B12_PROJECT`, `B12_CONFIG`(그 프로젝트의 설정 틀), `B12_CODEX_DIR`, `AO_ACP_RUNTIME_DIR`를 정한다. 다시 할 때의 메모는 그 폴더의 `NOTES.md`에 있다.
- `setup`이 원본을 복제하고 원격을 지운다. 이어서 `isolation-check`.
- 앱은 AO 작업본의 `git worktree`에서 포장했다(`frontend`에서 `AO_APP_VARIANT=agento`). 앱을 따로 만든 프로필과 DevTools 포트로 띄운다. **앱을 먼저 띄운다**: 앱은 자기가 띄우지 않은 daemon을 자기 것으로 바꾸고, 그때 돌던 기준선은 처음부터 다시 돈다.
- 새 데이터 폴더의 첫 시작에서는 후보의 모델 목록이 저장될 때까지 약 15초 기다린다(F55. b93부터는 그동안의 계획을 409로 돌려보내고 Run을 남기지 않는다).
- `create -File <계획>`으로 손으로 쓴 계획을 넣는다. 기준선이 끝나 `awaiting_plan_approval`이 되면 앱과 daemon을 꺼도 된다. 다시 띄우면 그대로 기다린다.

절차와 결과:
1. 앱의 "Approve plan" → 대화상자 → 승인. 2초 표본 기록과, 그래프 표시를 daemon의 답과 견주는 3초 기록을 백그라운드로 둔다.
2. T01(Antigravity)과 T03(Codex)이 함께 시작, T02는 자리를 기다림. T04의 첫 후보는 일부러 세션이 내놓지 않는 모델로 두어 F50의 고침을 봤다.
3. 최종 검증이 도는 동안 T04의 결과를 따로 푼 사본에서 확인하고, 리뷰어의 지적이 사실이라 앱의 "Reopen task"로 이유를 적어 다시 열었다. 이 양식은 대화상자가 아니라 그 줄에 펼쳐진다.
4. 최종 패키지의 커밋이 따로 확인한 것과 같은지 보고 앱의 "Approve apply".
5. `cleanup -DryRun` → `cleanup` → `reports` → 앱을 닫음(daemon도 끝남).

알아 둘 것:
- 전체 시험을 검사로 쓰면 시간의 대부분이 검증이다(이번에는 86%). 원래 실패하던 검사가 있는 트리는 그 검사를 한 번 더 돌아 약 90초가 더 걸렸다.
- `.pytest_cache` 때문에 작업 트리 하나가 남았다(F59): `.ao-t21\data\worktrees` 아래의 하나. 결과는 이미 적용됐으므로 잃을 것은 없다. 지우려면 관리자 PowerShell이 필요하다.
- 이번 Run의 Codex 세션 둘이 `~/.codex`에 남아 있다.

## 33. 22차 실측(리뷰어를 규칙이 고르고 Antigravity가 계획을 만든 Run) — 2026-12-24

결과 표는 `evaluation_plan.md` 6.136절이다. 드라이버만 썼고 화면은 쓰지 않았다. 계획 승인과 적용 승인은 그때마다 따로 물었다.

준비(구독 없음):
- 폴더는 `C:\Users\user\.ao-t22`(포트 3931)이다. `source\calc22`는 `b12\sample`의 복제본에 `calc/legacy.py`와 원래 실패하는 시험 하나를 더하고, `pytest.ini`에서 캐시를 끄는 줄을 뺀 것이다. `b12`에는 `b12.ps1`·`bin`·`checks`·`templates`의 사본이 있다. `env.ps1`은 21차와 같은 변수에 더해, Claude 세션의 셸이 물려주는 `CLAUDE*`·`ANTHROPIC*`·`MCP_*` 변수를 지운다.
- 설정은 20차의 것에서 `reviewer_binding`을 빼고 `"reviewer_order": ["review-claude", "review-codex", "review-agy"]`를 넣는다. `review-agy`와 `planner`에는 `"kind": "agy"`와 `"model"`을 함께 적는다. 이것을 **설정 틀로 두고**(`B12_CONFIG`) `setup`을 한 번에 돌리면 Codex 리뷰어의 `review` 폴더까지 열린다.
- `setup -MaxWorkers 2` → `isolation-check`(리뷰용 폴더의 세 줄까지 모두 OK) → `start` → `register`.

절차와 결과:
1. `start` 직후 바로 `plan-request -File templates\request-22.json` → 1분 40초 뒤 승인할 수 있는 계획.
2. 2초 표본 기록(`record.py`)과, 원장의 새 사실·새 CLI 프로세스를 적는 `watchrun.py`를 백그라운드로 두고 `approve-plan`.
3. 최종 패키지 뒤 `check_result.py <commit>`으로 따로 푼 사본을 확인.
4. `approve-apply`(A1) → `cleanup -DryRun` → `cleanup` → `reports` → `stop`.

알아 둘 것:
- 어느 리뷰어가 왜 뽑혔는지는 `ReviewCompleted`의 `parties`에 있다(`reviewer`, `workers`, `passed`의 `why`).
- `codex exec`로 돈 리뷰가 실제로 쓴 모델과 강도는 `~/.codex/sessions`의 기록에 있다. b94부터는 설정에 적은 값이 `parties.reviewer`에도 남는다(F66). Antigravity의 리뷰와 계획은 `~/.gemini/antigravity-cli/brain`에 남는다.
- 리뷰는 한 번에 하나만 돈다. 태스크가 작으면 리뷰가 시간의 대부분이다(이번에는 68%).
- Codex worker의 세션 하나와 Codex 리뷰의 기록 둘이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.

## 34. 23차 실측(계산기를 처음부터 만드는 Run) — 2026-12-24

결과 표는 `evaluation_plan.md` 6.139절이다. 드라이버만 썼고 관리 실행의 화면은 쓰지 않았다. 계획 승인과 적용 승인은 그때마다 따로 물었다.

준비(구독 없음):
- 폴더는 `C:\Users\user\.ao-t23`(포트 3932)이다. `source\calculator`가 시작 저장소, `repo\calculator`가 AO가 쓰는 복제본이다(적용은 이 복제본의 `main`에 들어간다).
- 설정 틀은 `b12\templates\config-23.json`, 요청은 `request-23.json`이다. 리뷰어와 `planner`에 `model`과 `effort`를 적었다.
- 검사는 소유자의 것 하나다: `b12\checks\run_node_tests.py`(`node --test`를 JUnit 보고서와 함께 돌림).
- `setup -MaxWorkers 3 -Guidance` → `isolation-check`(아홉 줄 모두 OK) → `start` → `register`.
- 정답이 적힌 브라우저 확인은 Run 전에 만들고 **Run의 폴더 밖에** 둔다. worker가 읽으면 시험이 되지 않는다. Run이 끝난 뒤 `.ao-t23\accept`에 옮겨 두었다: `node accept.mjs <index.html이 있는 폴더> <결과 폴더>`.

절차와 결과:
1. `plan-request -File templates\request-23.json` → 약 1분 30초 뒤 승인할 수 있는 계획.
2. `record.py`와 `watchrun.py`를 백그라운드로 두고 `approve-plan` → 32분 7초 뒤 최종 패키지.
3. 최종 commit을 따로 풀어 저장소 시험과 브라우저 확인을 돌림.
4. `approve-apply`(A1) → 적용된 폴더에서 같은 확인 → `cleanup -DryRun` → `cleanup` → `reports` → `stop`.

알아 둘 것:
- 주간 사용량이 여유분 규칙 아래면 그 구독은 후보에서 빠진 채 계획된다. 셋을 모두 보려면 초기화 뒤에 계획한다.
- `watchrun.py`는 1,700초 뒤 스스로 끝난다. 긴 Run에서는 마지막 seq로 다시 띄운다.
- 시간과 worker가 남긴 말은 `python b12\times.py <run>`, 스킬을 열었는지는 `skilluse.py`로 본다.
- 미리 만든 확인이 모두 맞아도 약속의 모든 문장을 본 것은 아니다. 이번에도 결과를 본 뒤 더한 확인에서 정밀도 결함이 나왔다.
- Codex worker의 세션 넷이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.

## 35. 24차 실측(23차 계산기의 정밀도 고침, F68~F71 확인) — 2026-12-25

결과 표는 `evaluation_plan.md` 6.141절이다. 드라이버를 썼고 화면은 실제 답을 돌려주는 모의 서버로 보았다. 계획 승인과 적용 승인은 그때마다 따로 물었다.

준비(구독 없음):
- 폴더는 `C:\Users\user\.ao-t24`(포트 3933)이다. 23차의 폴더를 바탕으로 만들었고 23차의 것은 건드리지 않았다. `source\calculator`가 23차가 적용한 결과의 복제본, `repo\calculator`가 AO가 쓰는 복제본이다(적용은 이 복제본의 `main`에 들어간다).
- 설정 틀은 `b12\templates\config-24.json`, 요청은 `request-24.json`이다.
- 정답은 계획을 요청하기 전에 만들고 sha256을 적어 둔 뒤 Run의 폴더 밖에 두었다. 끝난 뒤 `.ao-t24\accept`에 옮겼다: `oracle.py`(정답), `precise.mjs`(브라우저), `accept.mjs`(23차의 확인), `time.mjs`(시간), `rnd.py`(무작위 대조), `same.js`(고치기 전후), `heavy.mjs`(긴 수를 그리는 시간), `pi.js`(π의 정확한 각).
- 계획을 요청하기 전에 후보 셋이 모두 쓸 수 있는 상태인지 본다. Claude 로그인이 만료되면 경고만 나오고 Claude가 빠진다: 사용자에게 로그인을 부탁한다.

절차와 결과:
1. `plan-request -File templates\request-24.json` → 2분 50초 뒤 승인할 수 있는 계획.
2. `record.py`와 `watchrun.py`를 백그라운드로 두고 `approve-plan` → 1시간 12분 46초 뒤 최종 패키지.
3. T03까지의 commit과 최종 commit을 따로 풀어 모든 확인을 돌림. 사람이 볼 기준 여섯도 여기서 확인.
4. `approve-apply` → 적용된 폴더에서 같은 확인 → `cleanup -DryRun` → `cleanup` → `reports` → `stop`.

알아 둘 것:
- worker가 남긴 문제(최종 패키지의 `risk.open_issues`)를 적용 전에 하나씩 직접 확인한다. 이번에 나빠진 계산 셋을 여기서 찾았다. 뒤 태스크가 이미 고친 것도 섞여 있다(F73. b97부터는 가리킨 파일을 뒤에서 바꾼 태스크가 표시된다). b98부터는 승인한 리뷰의 사소한 지적(`risk.review_notes`)도 함께 본다. b99부터는 worker가 소유자의 몫이라고 적은 것(`risk.owner_decisions`)을 가장 먼저 보고, 승인을 묻는 글에 그대로 옮긴다.
- 시간을 재는 시험이 든 저장소에서는 저장소 시험을 다른 무거운 확인과 함께 돌리지 않는다. 함께 돌려 생긴 실패는 혼자 다시 돌려 가린다.
- Claude Code는 스스로 올라간다. 올라가면 채팅 세션에 주는 모델이 바뀔 수 있고 AO는 다시 묻는다.
- Codex worker의 세션 둘이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.

## 36. 25차 실측(24차 계산기에 남은 셋, F72·F73 확인) — 2026-12-25~26

결과 표는 `evaluation_plan.md` 6.143절이다. 드라이버만 썼다. 계획 승인, 범위 확장, 예산 추가, 적용 승인은 그때마다 따로 물었다.

준비(구독 없음):
- 폴더는 `C:\Users\user\.ao-t25`(포트 3934)이다. 24차의 폴더를 바탕으로 만들었고 24차의 것은 건드리지 않았다. `source\calculator`가 24차가 적용한 결과의 복제본, `repo\calculator`가 AO가 쓰는 복제본이다(적용은 이 복제본의 `main`에 들어간다).
- 설정 틀은 `b12\templates\config-25.json`, 요청은 `request-25.json`이다.
- 정답과 확인 도구는 끝난 뒤 `.ao-t25\accept`에 옮겼다: `oracle25.py`·`pi25.json`(π의 답), `rndpi.py`(무작위 π), `heavy25.mjs`(그리는 시간과 폭), `load.py`(CPU가 바쁠 때의 저장소 시험), `slowmut.py`(느린 코드를 잡는지), `same25.js`·`pimix.js`(시작 때와 견줌), `claims.js`(설명서의 문장), `look.mjs`(긴 수의 화면과 키보드), 그리고 24차의 것.

절차와 결과:
1. `plan-request -File templates\request-25.json` → 3분 4초 뒤 승인할 수 있는 계획.
2. `plan-status`를 한 번 부른 뒤 `approve-plan`. `run-id.txt`는 `plan-status`가 적는다.
3. `record.py`와 `watchrun.py`를 백그라운드로 두고 지켜봄 → T04에서 결정 둘(`approve-scope`, `grant-budget`) → 최종 패키지.
4. T03까지의 commit과 최종 commit을 따로 풀어 모든 확인을 돌림. 시간을 재는 것은 하나씩, `load.py`는 자원 예약으로.
5. `approve-apply` → 적용된 폴더에서 같은 확인 → `cleanup -DryRun` → `cleanup` → `reports` → `stop`.

알아 둘 것:
- 다 쓴 예산은 새 명령 `grant-budget -Task T04 -Bucket repair`로 1 늘린다(`-Delta`로 더). 엔진이 멈춘 태스크를 바로 이어 간다. `resolve-hold`는 예산을 늘리지 않는다.
- `watchrun.py`는 이제 결정이 필요하면(`pendingDecisions`) 바로 끝난다. 전에는 범위 확장 요청을 알아채지 못해 25분쯤 늦었다.
- 태스크 하나가 멈추기 전에 고친 내용은 작업 폴더에 있다. 그 폴더의 복사본으로 저장소 시험을 돌려 보면 예산을 더 줄지 정하기 쉽다.
- Codex worker의 세션 하나와 Codex 리뷰의 기록이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.

## 37. 26차 실측(계산기에 식 줄·오류의 이유·이어 쓰기·단축키, F74 확인) — 2026-12-28

결과 표는 `evaluation_plan.md` 6.145절이다. 드라이버만 썼다. 계획 요청, 계획 승인, 적용 승인은 그때마다 따로 물었다.

준비(구독 없음, 12-27):
- 폴더는 `C:\Users\user\.ao-t26`(포트 3935)이다. `source\calculator`가 25차가 적용한 결과의 복제본에 새 화면 규칙의 commit을 더한 것, `repo\calculator`가 AO가 쓰는 복제본이다(적용은 이 복제본의 `main`에 들어간다).
- 설정 틀은 `b12\templates\config-26.json`, 요청은 `request-26.json`이다.
- 정답과 확인 도구는 끝난 뒤 `.ao-t26\accept`에 옮겼다: `feat26.mjs`(새 기능 238개, `node feat26.mjs <폴더> <결과 폴더> [묶음,묶음]`), `same26.js`(시작 때와 견줌, 오류 중의 부호를 뺌), `shots.mjs`(화면), `ready.py`(후보와 로그인), `planwait.py`(계획 기다리기), 그리고 25차까지의 것.

절차와 결과:
1. PC가 다시 켜져 daemon이 꺼져 있었다 → `start` → `isolation-check` → `ready.py`.
2. `plan-request -File templates\request-26.json` → 3분 34초 뒤 승인할 수 있는 계획 → `plan-status` 한 번 → `approve-plan`.
3. `record.py`와 `watchrun.py`를 백그라운드로 두고 지켜봄 → 결정 없이 최종 패키지.
4. 최종 commit을 따로 풀어 확인. 시간을 재지 않는 것은 나란히, 재는 것은 하나씩, `load.py`는 자원 예약으로.
5. `approve-apply` → 적용된 폴더에서 같은 확인 → `reports` → `cleanup -DryRun` → `cleanup` → `stop`.

알아 둘 것:
- Claude Code에 저장된 로그인 토큰은 얼마 지나면 만료되고, 만료되면 AO가 Claude의 모델 목록을 읽지 못해 후보에서 빠진다. 사용자가 `claude -p "확인"`을 한 번 돌리면 갱신된다. AO는 로그인 상태를 최대 5분 동안 다시 읽지 않는다: 바로 읽히려면 daemon을 다시 시작한다.
- `watchrun.py`는 1,700초가 지나면 스스로 끝난다. 끝난 까닭이 `STOP`인지 시간인지 보고, 시간이면 마지막 번호로 다시 건다.
- `isolation-check`의 결과는 화면에만 쓰므로 변수에 담기지 않는다. 결과로 갈라지는 명령을 한 줄에 잇지 않는다.
- Codex worker의 세션 둘(T02, T03)이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.

## 38. 27차 실측(계산기에 되돌리기·붙여넣기와 복사, F80 확인, 지연 분석) — 2026-12-28~29

결과 표는 `evaluation_plan.md` 6.151절이다. 드라이버만 썼다. 계획 요청, 계획 승인, 멈춘 태스크의 결정, 새 계획 버전, 적용 승인은 그때마다 따로 물었다.

준비:
- 폴더는 `C:\Users\user\.ao-t27`(포트 3936)이다. `source\calculator`가 26차가 적용한 결과의 복제본에 새 규칙의 commit을 더한 것, `repo\calculator`가 AO가 쓰는 복제본이다(적용은 이 복제본의 `main`에 들어갔다).
- 설정 틀은 `b12\templates\config-27.json`, 요청은 `request-27.json`이다(그 폴더에만 있다).
- 정답과 확인 도구는 `.ao-t27\accept`에 있다: `verify27.sh`와 `final27.sh`(모든 답), `rule27-examples.js`(T07의 규칙), `lat.py`(여러 Run의 시간을 작업·보수·검증·리뷰·기다림으로 나눔), `tools.py`와 `codex.py`(worker가 명령에 쓴 시간).

절차와 결과:
1. `plan-request` → `plan-status` → `approve-plan` → `record.py`를 백그라운드로.
2. T04가 두 번 멈춤 → 한 번 더 고치기, 다시 판정받기. T06이 멈춤 → T03을 다시 열고(드라이버에 명령이 없어 그때는 API로) T06을 처음부터. 다시 멈춤 → 규칙을 정해 T07을 더한 새 계획 버전.
3. 최종 commit을 따로 풀어 확인 → `approve-apply` → 적용된 폴더에서 같은 확인 → `reports` → `cleanup -DryRun` → `cleanup` → `stop`.

알아 둘 것:
- `reports`는 1분이 넘게 걸린다.
- 이제 다시 열기는 `reopen -Task T03 -Text '…'`로 한다(6.150).
- Codex worker의 세션 넷(T02, T03 두 번, T07)과 `codex exec` 리뷰 기록이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.

## 39. 28차 실측 준비(계산기에 단위 모드와 창 둘, F81~F89 고침 확인) — 2026-12-30

준비까지만 했다. 계획 요청, 계획 승인, Run 안의 결정, 적용 승인은 그때마다 따로 묻는다. 여기까지 모델은 부르지 않았다.

과제: `docs/screen.md`에 소유자의 commit으로 "단위 모드"와 "창이 둘일 때" 절을 더하고, 요구 셋(단위 모드, 창 둘, README)을 보낸다. 새 파일과 `src/ui.js`로 나뉘어 처음부터 두 태스크가 함께 돌 수 있다. 시험을 빠르게 하라는 말은 넣지 않았다(F88이 스스로 드러나는지 본다).

준비한 것:
- 폴더는 `C:\Users\user\.ao-t28`(포트 3937, 프로젝트 `calc28`). `source\calculator`가 27차가 적용한 결과의 복제본에 새 규칙의 commit(`92bbd5c`)을 더한 것, `repo\calculator`가 AO가 쓰는 복제본이다. AO는 b104와 CL-208의 엔진이다.
- 설정 틀은 `b12\templates\config-28.json`(27차와 같고 정책 이름만 `b12-op-28`), 요청은 `request-28.json`이다.
- 정답과 도구는 실측이 끝날 때까지 이 폴더 밖에 두고 해시만 `answers.sha256`에 남겼다. 새 정답은 329개이고, 따로 만든 본보기 구현은 모두 통과한다. 일부러 망가뜨린 13가지 가운데 12가지를 잡았고, 남은 하나는 동작이 달라지지 않는 변경이다. 앞 실측들의 정답도 본보기 구현에서 그대로 통과했다. 지금 계산기는 새 정답의 거의 전부에서 틀린다.
- 볼 것과 문서의 빈 곳 여섯은 계획을 요청하기 전에 `expect.md`에 적었다.

**검증 시간을 미리 재기.** 새 데이터 폴더에는 앞 Run이 없어 계획 에이전트가 검증 시간을 듣지 못한다(F88). 손으로 쓴 계획(`plan-rehearsal.json`)을 `create -File`로 올리면 승인 전에 기준 검증이 돌고, 그다음 `cancel`한다. `run-62272985448c`에서 52.3초(1,614개 통과)가 기록됐다. 그 원장을 엔진의 실제 코드로 읽어, 다음 계획 요청이 "한 번에 52.0초"와 느린 시험 여덟 개를 듣는 것을 확인했다.

알아 둘 것:
- `env.ps1`의 `Remove-Item env:`는 값이 빈 변수를 지우지 못한다(`CLAUDE_CODE_DISABLE_CRON`). `[Environment]::SetEnvironmentVariable(이름, $null, 'Process')`로 지운다. 27차까지의 `env.ps1`은 옛 방식이다.
- 저장된 Claude 접근 토큰이 만료돼 있으면 `/managed-run-readiness`가 Claude의 모델 목록을 읽지 못한다고 알리고, Claude worker가 후보에서 빠진다. 계획을 요청하기 직전에 다시 본다.

다음 절차: `. .\env.ps1` → 준비 상태 확인 → `plan-request -File templates\request-28.json` → `plan-status` → `approve-plan` → `record.py`를 백그라운드로. 정할 것이 열려 있고 도는 worker와 검증이 없을 때 daemon을 한 번 다시 시작해 알림이 남는지 본다(F89).

## 40. 28차 실측을 마친 뒤 — 2026-12-31

결과 표는 `evaluation_plan.md` 6.156절이다. 드라이버만 썼다. 결과는 `repo\calculator`의 main(`c401fc4`)에 있다. 데이터는 `C:\Users\user\.ao-t28`에 그대로 둔다.

알아 둘 것:
- **끝나지 않은 태스크가 있을 때 daemon을 껐다 켰으면** 먼저 그 worker의 세션을 살린다: `Invoke-RestMethod -Method Post http://127.0.0.1:<포트>/api/v1/sessions/<세션>/resume-agent`. 그다음 `resolve-hold -Decision retry`. 소유자의 증명은 필요 없다(F90).
- `resolve-hold -Decision retry -Text "…"`의 글은 그 태스크의 다음 지시와 리뷰, 이어받는 태스크의 지시에 모두 남는다. 앞서 적은 것을 되풀이해 적지 않아도 된다. 고칠 기회가 0이어도 한 번 더 고치게 한다.
- 검증이 5분 넘게 시작하지 않으면 `status`의 "host 대기"를 본다. commit 여유가 하한(8,192 MB)에 이 일의 몫(2,000 MB)을 더한 만큼 있어야 한다. 28차에서는 에뮬레이터가 9 GB를 쓰고 있었다(F92).
- 지켜보는 스크립트는 `HoldRaised`만이 아니라 `RouteDecided`의 `action`이 `hold`나 `clarify`인 것도 멈춤으로 봐야 한다.
- Codex worker의 세션 하나(T01)와 `codex exec` 리뷰 기록이 `~/.codex`에 남아 있다. 보관은 사용자가 정한다.
