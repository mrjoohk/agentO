# PROJECT_RULES.md — AgentO

## 목적과 환경

- 대상·목적: AO(Agent Orchestrator) 위에 관리 실행을 만든다. 기준은 `main`이 v0.14.7, 브랜치 `v0.16.2`가 v0.16.2다(CL-199). 승인된 계획을 worker에게 나눠 맡기고, 실제 검증과 독립 리뷰를 거친 결과만 사용자 승인 뒤 로컬에 적용한다.
- 주요 입력·정본
  - 설계: `reference/agent_orchestrator_design_draft_v0_2.md`(백로그 §18.2, P0 완료 정의 §20.1). 단계별 설계는 `rd/*_design.md`.
  - 요구·분해: `rd/requirements.md`, `rd/if_list.md`, `rd/uf.md`.
  - 결정: `rd/clarification_log.md`(CL·OQ). 제약: `rd/assumptions_and_constraints.md`(C-01~C-11).
  - 시험 대응: `rd/evaluation_plan.md`.
  - 진척: `rd/progress.md`.
  - 실측 절차: `rd/b12_runbook.md`.
- 코드
  - 도메인 코어: `managedrun/`(Go 표준 라이브러리만).
  - AO 체크아웃: `upstream/agent-orchestrator`. AO 변경은 patch로 남긴다: v0.16.2용은 `upstream/patches-v0.16.2`, v0.14.7용은 `upstream/patches`. managedrun은 AO 사본에 `robocopy /MIR`로 맞춘다.
- 실행 환경·검사: Windows 11 사용자 PC, Go 1.27.4(v0.14.7은 1.27.1), Git for Windows. 단계별 회귀는 `managedrun\scripts\b1x_verify_windows.cmd`이고 약 40분 걸린다. 실측 드라이버는 `b12\b12.ps1`이다.

## 작업 운영

- workflow_mode: lightweight
- 보고는 한국어로 한다.
- 필수 승인 경계
  - B12 실측의 `approve-plan`(구독 사용량 시작)과 `approve-apply`(대상 브랜치 변경)는 사용자에게 먼저 묻는다.
  - 이 프로젝트 저장소는 작업 단위로 커밋해 `https://github.com/mrjoohk/agentO`(public, `main`)에 push한다(2026-11-28 사용자 지시). 바이너리·로그·AO 체크아웃·vendor·`b12/sample`은 `.gitignore`로 제외하고, push 전에 비밀정보를 확인한다.
  - 그 밖의 원격 push(AO upstream, 실측 대상 저장소 포함), 외부 게시, 방화벽 변경은 하지 않는다(C-04, C-05).

## 진척 보고

개발 작업(설계·구현·시험·실측)을 보고할 때 마지막에 진척 블록을 붙인다. 설계 전체(P0) 대비 현재 구현 상태를 프로그레스바로 보인다. 질문에 답만 하거나 문서만 읽은 보고에는 붙이지 않는다.

1. 정본은 `rd/progress.md`다. 작업 결과로 항목 진척이 바뀌면 보고 전에 그 표, 합계, 마일스톤 표, 변경 이력을 먼저 고친다. 계산 방법과 진척 기준은 그 문서 1절을 따른다.
2. 진척은 시험·실측 근거가 생겼을 때만 올린다. 코드 파일이 생긴 것만으로는 올리지 않는다. 결함이 드러나 수용 기준을 다시 못 채우면 내린다.
3. 형식: 막대는 20칸(█ 채움, ░ 빈칸)이고, 칸 수는 진척 ÷ 5를 반올림한 값이다. 지난 보고 대비 변화를 괄호에 적는다.

```text
진척 (설계 P0 대비, rd/progress.md 2026-11-19)
P0 전체   [████████████░░░░░░░░]  62%  (+0)
수용 시험 [█████████████░░░░░░░]  66%  통과 44 · 부분 26 · 후속 9 · AO 8
이번 변경: B17 90% → 90% (AT86 준비, 실측 전)
다음 우선: AT86 실측 → 계획 에이전트 → B10 UI 최소판
```

4. "이번 변경"에는 진척이 바뀐 항목만 적는다. 바뀐 항목이 없으면 "변화 없음"과 그 이유를 쓴다(예: 시험 전, 실측 전).
5. "다음 우선"은 `rd/progress.md`의 남은 것과 우선순위에서 다음 1~3개를 적는다.
