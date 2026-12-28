# 가정과 제약

문서 버전: 0.1.2  
작성일: 2026-10-29 (KST)  
개정일: 2026-10-30 (KST)  
규칙: 가정(A)은 확인 방법과 상태를 함께 적는다. 확인되면 제약(C)이나 사실로 옮기고, 틀리면 영향받는 REQ를 표시한다.

## 1. 제약

| ID | 제약 | 출처 | 영향 |
|---|---|---|---|
| C-01 | AO v0.16.2(commit `d3eb90a81d`)를 기준으로 하고(CL-199. `main`은 v0.14.7, commit `e16e6f0`), 두 번째 실행 원장·별도 오케스트레이터를 만들지 않는다 | D01, D02 | 관리 실행 사실은 AO SQLite에 같은 관례로 영속화(SEAM-08) |
| C-02 | 공식 CLI와 구독 인증을 쓰고 유료 API로 자동 전환하지 않는다. 그 밖의 외부 API는 무료인 것만 명시적 설정으로 쓴다(2026-11-28, CL-105) | D09, CL-105 | 계획 검사 E-PAID-API, worker 환경에서 API 키 공백(REQ-005, REQ-016). 무료 API는 기본 꺼짐이고 worker·리뷰어 경로에는 쓰지 않는다. 현재 설계는 외부 무료 API를 쓰지 않고 로컬 모델을 쓴다(CL-106) |
| C-03 | 사람의 주요 결정은 계획 승인과 최종 적용 승인이다 | D05 | 승인 결박(REQ-006, REQ-039) |
| C-04 | 자동 배포·임의 push 금지 | D10 | 계획 검사 E-PUBLISH, push 차단(REQ-016) |
| C-05 | 방화벽 변경·공개 endpoint·tunnel·운영 배포를 하지 않는다. 무인증 primary listener를 노출하지 않는다 | 0.1.0 §0 | 원격은 기본 OFF(REQ-048) |
| C-06 | 완료 판정은 실제 검증 증거에 의존한다 | D06 | worker 보고만으로 채택하지 않음(REQ-021) |
| C-07 | AO 핵심 파일 변경은 접점 SEAM-01~SEAM-13으로 한정한다 | 초안 §17.1, §17.3 | 도메인 로직은 managedrun과 신규 adapter에. SEAM-13(앱 정체성: Electron main의 상태 폴더·포트·업데이트·`ao-app://`, 포장 설정)은 2026-12-18 §17.3의 fork 분리 요구로 더함(CL-148) |
| C-08 | Windows 11 개인 PC, 단일 사용자 | 초안 대상 | 경로·잠금·프로세스 트리 처리(REQ-040) |
| C-09 | managedrun은 표준 라이브러리만 쓴다 | 이 작업 환경(모듈 프록시 차단), AO 의존성 최소화 | JCS·JUnit·glob을 직접 구현 |
| C-10 | managedrun은 `backend/internal/*`를 import하지 않는다 | Go internal 규칙 | 포트(GitRunner, Worker, Reviewer, Validator)로 분리 |
| C-11 | 사용자에게 주는 실행 명령은 Windows cmd 문법(`^` 줄바꿈)으로 쓴다 | 사용자 선호 | `evaluation_plan.md`의 실행 절차 |

## 2. 가정

| ID | 가정 | 확인 방법 | 상태 | 틀리면 |
|---|---|---|---|---|
| A-01 | 사용자 PC의 git은 2.40 이상이다(`merge-tree --write-tree --merge-base`) | B00에서 `git --version` | 미확인 | 통합 연산을 임시 작업 공간 cherry-pick으로 바꾸는 대체 구현 필요(REQ-033) |
| A-02 | 관리 worker로 쓸 CLI는 Windows에서 Chat 모드를 지원한다 | B00, AT51 | 미확인(소스상 claude-code·codex Chat 드라이버 있음) | 그 CLI는 관리 worker 배정에서 제외 |
| A-03 | 대표 프로젝트는 시험 결과를 JUnit XML로 낼 수 있다 | B00 | 미확인 | 검사 단위 비교만 하고 시험 단위 기준선·flaky는 표시만(REQ-022, REQ-023) |
| A-04 | 기준 SHA에 만든 로컬 브랜치로 AO spawn을 하면 그 commit에서 시작한다 | B05 실측 | 코드 읽기상 가능 | SEAM-01에 BaseSHA 인자 추가 |
| A-05 | 작업 공간·검증 snapshot을 같은 저장소의 worktree로 만들 수 있다(긴 경로 포함) | AT77 | Linux에서 확인, Windows 확인(2026-12-18, 6.90: 300자 넘는 경로가 적용·정리까지 됨. LFS는 git-lfs·filter·객체가 있을 때, submodule은 checkout하지 않음을 계획 검사가 알림, CL-146) | 짧은 경로(D23). 0.1.1: Windows에서 관리 실행의 git과 worker 환경에 `core.longpaths=true`를 두고 잠금 탐침은 `\\?\` 경로를 쓴다. Windows 실측 B00 |
| A-06 | 사실 수는 Run당 수천 건 이하라 매 도출을 전체 사실 재생으로 해도 된다 | 대표 Run 측정 | 추정 | 도출 결과 캐시 + seq 증분 |
| A-07 | 리뷰어(CLI)가 지적에 path·line·인용을 낼 수 있다 | 리뷰 프롬프트 시험 | 미확인 | 인용 검증 대신 경로 검증만(REQ-025) |
| A-08 | 사용자의 git 설정에 push 차단을 무력화하는 더 긴 `pushInsteadOf` 규칙이 없다 | 사전 점검에서 `git config --get-regexp`, 새 세션(시작·회전·인계·리뷰어)을 열기 전 `git remote get-url --push --all`, turn·리뷰 뒤 감시 대상 설정 비교 | 원격은 해소(0.1.1: 원격 URL 전체를 접두어로 한 차단 규칙, 확인 실패면 보류. 0.1.2: 규칙은 URL의 비밀번호 앞까지, turn·리뷰 중에 더해진 규칙은 보류). 명령줄 URL은 미확인 | 사전 점검 경고, 자격 증명 도우미 초기화·ref 감시로 보완(REQ-016, REQ-036). 0.1.0의 '`insteadOf`'는 잘못 짚은 것이었다: push에서 차단을 이기는 것은 더 긴 `pushInsteadOf`다 |

## 3. 용어

| 용어 | 뜻 |
|---|---|
| Run | 승인된 계획 하나의 실행 단위. (project, target_ref)당 활성 1개 |
| Task | 계획의 노드. 재오픈해도 같은 Task다 |
| Attempt | Task를 한 번 구현하는 시도. 작업 공간·세션·기준 SHA를 가진다 |
| 후보(candidate) | Attempt의 변경 전체를 기준 SHA 위의 commit 1개로 고정한 것 |
| 사실(fact) | append-only 기록. 상태는 사실에서 도출한다 |
| 효과(effect) | git ref 변경·작업 공간 생성·세션 기동·적용처럼 DB 밖의 부작용. EffectRecord로 의도와 결과를 남긴다 |
| 매니페스트 | 통합 결과를 '기준 + 항목 목록'으로 나타낸 버전 기록. 통합 ref는 그 투영이다 |
| 접점(SEAM) | AO 핵심 파일에서 관리 실행을 위해 고치는 지점 |
