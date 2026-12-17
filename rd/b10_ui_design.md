# B10 — 관리 실행 화면 (1단계: 목록·상세·Run 승인)

문서 버전: 0.1.0
작성일: 2026-11-19 (KST)
근거: 초안 v0.2 §15(투영·명령), §18 B10, `b16_daemon_api_design.md`, AO `DESIGN.md`, AO `AGENTS.md`(API 계약 변경 절차)

## 1. 목적과 범위

지금까지 관리 실행은 PowerShell 드라이버(`b12.ps1`)로만 조작했다. AO 데스크톱 화면에서 Run을 보고 Run 단위 승인을 할 수 있게 한다.

1단계(이 문서):
- 전역 화면 "Managed runs"(사이드바 상단 항목, 경로 `/managed-runs`).
- Run 목록: ID, 프로젝트, 단계, 결정 대기 수, 용량 대기 수. 5초 간격 조회.
- host 게이트 요약(worker·검증 슬롯, 사용 가능 메모리, 대기 수, 압박).
- Run 상세(행을 펼침): 대상 ref, 대기·보류 이유, 태스크(상태·turn·시도·이유), 태스크 결정 대기, 용량 대기, 위험 요약(값이 있는 항목만), 지금 할 수 없는 것(`blocked_reasons`).
- Run 동작 버튼: 계획 승인, 적용 승인, 취소, 작업 트리 정리. 엔진이 준 `allowed_actions`에 있는 것만 보인다. 모두 확인 대화상자를 거친다.

태스크 결정(같은 날 추가, patch b22): 태스크 줄에서 보류 재시도·포기(포기는 확인 뒤), 범위 확장 승인(요청한 경로를 보이고 `plan_digest`와 함께), worker 질문 답변. 엔진이 그 태스크에 `resolve_hold`·`answer_clarification`을 허용할 때만 보이고, 모두 태스크의 `last_seq`를 `expected_seq`로 보낸다.

하지 않는 것:
- 예산 추가와 재오픈. 줄에서 결정할 수 없는 결정은 목록으로 보이고 "이 화면에서는 아직 못 한다"고 적는다.
- 계획 요청(요구 입력 → 계획 에이전트)과 질문 답변. 드라이버 `plan-request`·`plan-answer`를 쓴다.
- diff 보기, 리뷰·검증 근거 열람.
- Run 단위 알림(B16), 프로젝트별 진입점, 원격 host의 프로젝트.

## 2. 결정

| 항목 | 결정 | 이유 |
|---|---|---|
| 진입점 | 전역 화면 하나(Automations·Artifacts 옆) | 프로젝트별 메뉴는 `Sidebar`의 두 메뉴와 상단바 분기를 함께 고쳐야 한다. Run 목록 API는 프로젝트 필터 없이도 된다 |
| 상태 표시 | 화면은 엔진이 도출한 `phase`·`allowed_actions`·`blocked_reasons`만 쓴다. 화면이 상태를 추론하지 않는다 | 초안 §15(클라이언트가 같은 값을 본다, AT70) |
| 승인의 전제 | 계획 승인은 본 계획의 `plan_digest`·`request_revision`·`owner_policy_version`을, 적용 승인은 본 최종 패키지의 `digest`·`expected_target_sha`를 보낸다 | 본 것과 다른 것을 승인하지 않게(REQ-006, AT22·AT71). 거부되면 대화상자에 이유를 보인다 |
| command ID | 클릭마다 `crypto.randomUUID()` | 같은 요청의 재전송은 HTTP 계층이 하지 않는다. 사용자가 다시 누르면 새 명령이다 |
| 갱신 | 5초 폴링 | 관리 실행 SSE 이벤트가 없다(B16 잔여). 알림용 목록 읽기는 shell이 15초마다(b51) |
| 모르는 단계 | 번역이 없는 `phase`는 daemon이 준 이름 그대로 | daemon이 먼저 올라가도 화면이 깨지지 않게 |
| 태스크 상태·위험 항목 이름 | 번역하지 않고 mono로 보인다 | 엔진 식별자다. 1단계에서 문자열 수를 줄인다 |
| 텔레메트리 | 새 경로를 `ROUTE_TEMPLATES`와 `RESOURCE_SEGMENTS`에 넣었다 | Run·계획 ID가 오류 보고에 그대로 나가지 않게 |

## 3. 구성 (AO `frontend/`)

| 파일 | 내용 |
|---|---|
| `src/api/schema.ts` | OpenAPI에서 다시 생성(관리 실행 경로 7개와 DTO) |
| `src/renderer/hooks/useManagedRuns.ts` | `useManagedRuns`, `useManagedRun`, `useManagedRunHost`, `useManagedRunCommand`, `commandForAction`, 투영의 좁은 타입 |
| `src/renderer/components/ManagedRunsView.tsx` | 화면 |
| `src/renderer/routes/_shell.managed-runs.tsx`, `routeTree.gen.ts` | 경로(생성 파일 포함) |
| `src/renderer/components/Sidebar.tsx`, `ShellTopbar.tsx` | 사이드바 항목, 상단바 제목 |
| `src/renderer/lib/api-client.ts` | 경로 서식 |
| `src/renderer/i18n/*.json` | 문자열 57개 × 8개 언어 |
| `src/renderer/components/ManagedRunsView.test.tsx` | 시험 8개 |

Electron main, preload, daemon은 바꾸지 않았다.

## 4. 개발 환경 메모 (이 PC)

- K:(exFAT)는 심볼릭 링크를 만들 수 없어 `npm ci`가 `@aoagents/product-ui`(`file:` 의존) 연결에서 실패한다. `npm ci --install-links`로 설치했다. 프런트는 별칭으로 `packages/product-ui/src`를 직접 읽으므로 타입 검사·시험에는 영향이 없다. 그 패키지의 의존성은 `packages/product-ui`에서 `npm ci`로 따로 설치한다(AO CI와 같다).
- `schema.ts`는 `frontend`에서 `npm run api:ts`로 만들었다(설치된 openapi-typescript 7.13.0. AO 루트 스크립트는 7.4.4를 고정한다. 생성 결과의 차이는 추가분 876줄뿐이었다).
- 브라우저로 화면만 볼 때: `AO_DEV_API_TARGET=http://127.0.0.1:3911`로 `npm run dev:web`(`.claude/launch.json`의 `ao-renderer-web`).

## 5. 결과 (2026-11-19)

`evaluation_plan.md` 6.17절에 표가 있다. 요약:

- 타입 검사 통과, 화면 시험 11개 통과, 번역 완전성 시험 통과.
- 실제 daemon의 응답으로 브라우저에서 목록·상세·위험 요약·정리 명령 본문을 확인했다.
- patch: `upstream/patches/b20_managedrun_ui_runs_view.patch`(b19 위 증분, 17개 파일. `schema.ts`와 `routeTree.gen.ts` 포함), `b22_managedrun_ui_task_decisions.patch`(b21 위 증분, 11개 파일).
- 화면 → daemon 실제 왕복: 사용자 승인으로 시험용 daemon에 개발 서버 origin만 잠시 허용해 확인했다(목록·상세·계획 문서 조회, 정리 명령이 원장 seq 31로 기록). 확인 뒤 되돌렸다. 브라우저 미리 보기는 평소에는 daemon의 origin 경계에 막힌다.
- 확인하지 못한 것: Electron 앱 자체에서의 실행, 화면의 승인 버튼으로 Run을 진행시키는 실측.
- 2026-11-19 추가(b29~b32): 상세에 변경 내용(Changes), 검증·리뷰 근거(Evidence), 고정된 지침과 변경 알림(Guidance) 구역. 승인 전 기준선의 기존 실패는 근거 구역에 안내와 함께 보인다. 화면 시험 26개, 번역 8개 언어, 타입 검사 통과. 개발 서버 화면에 응답을 넣어 브라우저에서 여섯 구역이 그려지고 패치·검사 출력이 펼쳐지는 것을 확인했다(실제 daemon 왕복은 아님, 창이 숨겨져 화면 캡처는 못 함). 결과 표는 `evaluation_plan.md` 6.23~6.26절.
- 이 PC의 프런트 전체 시험은 플랫폼·로캘 때문에 30개 파일이 실패한다(이번 변경과 무관한 파일들). 기준 commit과의 대조는 하지 않았다.
- 2026-12-01 추가(b45, CL-112): 승인된 Run에 계획 새 버전이 제안되면 상세에 미리보기 구역(유지·다시 시작·빠짐·추가·stale·끝나는 attempt·통합에서 빠지는 결과·멈춤)을 보이고, 승인 뒤에는 기다리는 turn을 보인다. 새 버전의 승인 버튼과 확인 문구는 처음 계획 승인과 다르다("Approve plan version"). 화면 시험 58건(3개 파일), 번역 8개 언어, 타입 검사 통과(`evaluation_plan.md` 6.51). 새 버전의 제안·거두기는 화면에 없다.
- 2026-12-01 11차 실측(`evaluation_plan.md` 6.52): 계획 승인·새 버전 승인·적용 승인·정리를 화면의 버튼으로 내 Run을 적용까지 보냈고(원장의 명령 ID가 UUID), 미리보기 구역과 대기 turn 표시가 실제 daemon 응답으로 그려졌다. 찾은 것: F23(이행 뒤 "Plan" 구역이 이전 계획을 보인다: `useManagedRunPlan`이 한 번만 읽는다), 미리보기에 새 버전의 정의가 없음, 정리 결과가 개수뿐임, 창이 가려진 동안 주기 조회가 멈춤.
- 2026-12-01 F23 고침(b46, CL-113, `evaluation_plan.md` 6.53): 계획 조회(`useManagedRunPlan`)의 키에 Run이 가리키는 계획 digest를 넣었다. Run 상세의 5초 조회가 새 digest를 보면 "Plan" 구역이 그 계획을 다시 읽는다. 새 계획을 읽는 동안 이전 계획은 보이지 않는다(승인 버튼이 보내는 digest와 화면의 계획이 어긋나지 않게). 승인 전 재계획에서도 같은 어긋남이 있었고 함께 고쳐졌다. 화면 시험 2건 추가(38건). 실제 daemon에서는 승인 전 재계획의 경우를 봤다(12-01, `evaluation_plan.md` 6.54: 계획 승인 대기 Run에 화면 밖에서 새 계획을 제안하자 "Plan" 구역이 다시 읽지 않고 약 3초 뒤 바뀌었고, 그때 `/plan` 요청이 1회 나갔다). 이행 뒤의 경우는 아직 보지 않았다.
- 2026-12-01 추가(b47, CL-114, `evaluation_plan.md` 6.55): 새 버전 미리보기 구역 아래에 그 버전이 바꾸거나 더하는 태스크의 정의(문구·변경 범위·선행·완료 조건, changed / new 표시). 문서는 승인이 이름 대는 digest로 읽는다(`GET /managed-runs/{runId}/plan?digest=`, 훅 `useManagedRunPlanVersion`). 돌아온 문서의 digest가 다르면 보이지 않는다. 계획 한 태스크의 표시는 `PlanTaskItem`으로 뽑아 "Plan" 구역과 같이 쓴다. 정리 결과는 `CleanupResult`: 개수 아래에 남긴 작업 트리마다 태스크·attempt·이유·경로. 화면 시험 40건. 실제 daemon에서는 아직 보지 않았다. 정리 결과는 화면 상태에만 있어 다시 읽으면 사라진다.
- 2026-12-01 12차 실측(`evaluation_plan.md` 6.56): b46과 b47을 실제 daemon에서 확인했다. 제안 4.7초 뒤 정의 구역에 T01(changed)·T05(new), 이행 4.7초 뒤 "Plan" 구역이 다시 읽지 않고 v2, 정리 결과에 남긴 작업 트리 2개의 이유와 경로. 찾은 것: Browser 창이 가려진 채 한동안 건드리지 않으면 주기 조회가 멈춘다(최종 패키지가 화면에 수 분 늦게, 페이지를 읽자 2초 뒤 갱신). 닫힌 대화상자가 `closed` 상태로 남아 있을 때 다음 동작 버튼의 첫 클릭에 대화상자가 열리지 않았다(둘 다 원인 미확인). 정리 명령이 도는 22초 동안 대화상자에 진행 표시가 없다.
- 2026-12-02 추가(b49, CL-116, `evaluation_plan.md` 6.59): Run의 메모를 두 구역으로 나눠 보인다. "Activity outside this run"은 Run이 쓰지 않는 변경(대상 브랜치의 Run 밖 commit, 관리 밖 세션)이고, "What this run's workers did outside the sandbox"는 Run이 쓰는 작업에 대한 것(묶이지 않은 harness의 worker, 그 승인 요청과 답: 종류 `worker_boundary`, `worker_approval`)이다. 화면이 모르는 종류는 앞 구역에 남는다.
- 2026-12-07 추가(b50, CL-117, `evaluation_plan.md` 6.60): 지침 구역에 재고정을 넣었다. 문서가 바뀌었고 Run이 허용할 때(`allowed_actions`의 `repin_guidance`) 영향 목록(다시 시작 `stale`, 끝나는 attempt `stop`, 버리는 결과 `manifest_remove`, 아직 시작 안 함 `carried`)과 "Pin guidance again" 버튼이 나온다. 버튼은 Run 동작 줄이 아니라 바뀐 문서 옆에 있고, 확인 창을 거친다(구독 사용량이 다시 들고 적용 승인을 다시 받는다고 말한다). 명령은 화면에 보인 문서 digest와 영향 digest만 보낸다. 시작한 태스크가 없으면 목록 없이 "본문만 바뀐다"고 말한다. 다시 하는 동안의 안내 구역은 계획 새 버전의 것을 쓰되 제목과 문구가 다르다("The guidance was pinned again: the run starts its work over"). 다시 고정한 스냅숏에는 앞의 digest가 보인다. 실제 daemon에 붙여 보지는 않았다.
- 2026-12-08 추가(b51, CL-118, `evaluation_plan.md` 6.61): 세션 없는 결정의 알림. 사이드바의 "Managed runs" 줄 옆에 소유자를 기다리는 Run의 수가 나온다(결정이 하나라도 열린 Run, Artifacts 줄의 수와 같은 자리). shell에 붙는 `ManagedRunNoticeRuntime`이 Run 목록을 15초마다 읽고(가려진 창에서도), 계획 승인 대기와 계획 새 버전 승인 대기가 새로 열리면 AO의 알림 통로로 OS 알림을 한 번 낸다(창을 보고 있으면 뜨지 않는다: AO의 규칙). 누르면 그 프로젝트의 관리 실행 화면으로 간다. 처음 읽은 것은 알리지 않는다. 적용 승인·보류는 세션의 AO 알림이 이미 가므로 OS 알림을 또 내지 않는다. AO 알림 창(종 모양)의 이력에는 남지 않는다. 실제 앱에서 알림이 뜨는 것은 보지 않았다(개발 서버의 웹 화면에는 알림 통로가 없다).
- 2026-12-08 추가(b53, CL-121, `evaluation_plan.md` 6.64): 위험 요약 구역 아래에 그 패키지의 일을 한 지침 스냅숏을 한 줄로 보인다("Made under guidance snapshot sha256:…" digest 앞 19자). 패키지에 `guidance_digest`가 없으면(지침 없는 프로젝트, 이 변경 전의 패키지) 줄이 없다. 문서가 그 뒤 바뀌었는지는 지침 구역이 보인다.
- 2026-12-08 추가(b52, CL-119, `evaluation_plan.md` 6.62): 정리 결과에 attempt 브랜치 줄("Attempt branches: removed n, kept m")과 검증용 작업 트리 줄이 더해졌다. 남긴 브랜치는 이유와 브랜치 이름으로 따로 나온다("Branches that were kept"). 브랜치를 보지 않은 옛 기록에는 이 줄들이 없다. 정리 확인 문구는 지운 작업 트리의 브랜치와 검증용 작업 트리도 함께 지운다고 말한다. 시험으로만 봤다(실제 daemon에 붙인 화면에서는 보지 않았다).
- 2026-12-16 추가(b65, CL-138, `evaluation_plan.md` 6.82): Run 상세의 작업 목록 위에 "Workers waiting for your answer" 구역이 나온다. worker의 에이전트가 turn 중에 멈추고 묻는 요청(승인·질문)마다 태스크, 종류 배지(Approval·Question, 알 수 없으면 Request), 한 줄 요약, 물은 시각, "Open session" 버튼(그 worker의 AO 세션으로 간다: 답은 거기서 한다). Run 목록 줄에는 "Worker requests waiting for you: n"(결정 수 아래, 용량 대기 위). 관측이라 결정 목록·Run 동작 버튼은 바뀌지 않는다.
- 2026-12-17 추가(b67, CL-141, `evaluation_plan.md` 6.85): 적용 승인 대화상자에서 방식을 고른다. 최종 패키지의 방식이 A3가 아니면 "대상에 적용"(패키지의 방식)과 "결과 브랜치만 (A3)" 두 선택이 있고, 설명과 확인 버튼("결과 브랜치 만들기")이 고른 것을 따른다. 엔진이 알려 주는 `result_branch`를 보인다. 사전 점검이 A3를 안내한 뒤면 A3가 먼저 골라져 있고, 그 안내 아래 "A3로 승인…" 버튼이 같은 대화상자를 연다. A3로 적용된 Run의 상세 머리에 결과 브랜치와 "대상은 건드리지 않음"이 나온다. 번역 8개 언어. 화면 시험 근거(실제 daemon에 붙여 보지 않음: 최종 패키지가 있는 Run은 계획 승인이 필요하다).
- 2026-12-01 추가(b48, CL-115, `evaluation_plan.md` 6.57): 새 버전 구역에 "Withdraw plan version"(제안 상태일 때만, 확인 뒤 명령 `withdraw_plan`에 그 버전의 digest만 보낸다. 효력 계획의 재제안은 daemon이 원장에서 한다). 정리 결과는 Run 상세의 `cleanup`(마지막 정리의 기록)에서 읽어 다시 읽은 뒤에도 보이고, 기록 시각을 함께 보인다. 명령이 도는 동안 확인 대화상자에 진행 표시. 목록·상세·host·계획 요청 조회는 창이 다시 보일 때 바로 읽는다(`useManagedRuns.ts`의 `readWhenShown`). 화면 시험 43건. 12차의 두 현상은 원인을 확인했다: 문서가 `hidden`이면 조회 라이브러리가 주기 조회를 멈추고(Browser 창은 건드린 30초쯤 뒤 `hidden`), 보이지 않는 창은 프레임을 그리지 않아 닫힌 대화상자의 덮개가 남아 클릭을 받는다. 화면을 실제 daemon에 붙여 보지는 않았다. 화면에서 새 버전을 제안하는 길은 없다.

## 6. 2단계에서 할 것

1. (일부 끝남) 화면 → daemon 왕복은 개발 서버 origin으로 확인. 남은 것: Electron 개발 실행, (승인 버튼으로 진행시키는 실측은 11차에서 끝남, `b12_runbook.md` 21절).
2. (끝남, b22) 태스크 결정: 보류 해제, 질문 답변, 범위 확장 승인. 남은 것: 예산 추가(`grant_budget`), 재오픈(`reopen_task`).
3. (끝남, b24·b27·b29) 계획 요청 입력(요구 한 줄에 하나)과 계획 에이전트의 질문 답변, 계획 내용(태스크 목표·변경 범위·선행·완료 조건) 보기, 재계획 의견(b27), 변경 내용 보기(b29: 파일별 줄 수와 패치, 최종 패키지면 적용 승인이 적용할 내용), 검증·리뷰 근거 보기(b30: 원장의 검증·리뷰를 그대로, 통과하지 못한 검사와 지적만 펼쳐 보인다. CL-85).
4. Run 단위 알림(B16)과 SSE로 갱신.
