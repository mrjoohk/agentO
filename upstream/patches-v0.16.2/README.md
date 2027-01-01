# AO v0.16.2용 AgentO patch

기준: OrchestratorInc/agent-orchestrator 태그 `v0.16.2`(`d3eb90a81d179d9814e5ad280face59c8a16aed4`). 결정 CL-199, 확인 `rd/evaluation_plan.md` 6.148.

v0.14.7용 patch 87개(`../patches`)의 결과를 v0.16.2에 옮기고 기능별로 다시 나눴다(p01~p08). 이 여덟에서 한 파일은 patch 하나에만 들어 있다. p09부터는 그 위에 쌓은 변경이다. 번호 순서로 모두 적용한 뒤에만 빌드된다(중간 단계는 빌드되지 않는다).

| patch | 내용 |
|---|---|
| `p01_ledger` | 관리 실행 원장: migration, 조회, 저장소, 시각 복구에서 원장을 뺌, `go.work`·`go.mod` 연결 |
| `p02_fork_identity` | AgentO 앱의 이름·데이터 폴더·updater·링크 분리와 포장 |
| `p03_chat_confinement` | worker 권한 상승 차단(Codex, Claude, Antigravity), 모델 후보와 사용량 읽기 |
| `p04_managed_session_seams` | 관리 세션에 AO 자동화와 사용자의 입력·이동·계정 전환이 닿지 않게 함 |
| `p05_managed_run_service` | 관리 실행 서비스, 세션 어댑터, 알림 |
| `p06_daemon` | daemon 연결, 소유자 증명 |
| `p07_http_api_remote_boundary` | API와 OpenAPI, 원격 호출자의 범위, 소유자만의 결정 |
| `p08_frontend` | 관리 실행 화면, 사이드바, 번역 |
| `p09_managed_run_owners_word_screen` | v0.14.7의 b100(F81~F85): 멈춘 worker의 말, 메모와 "처음부터 다시", 계획 에이전트가 정한 것을 화면에 보임 |
| `p10_managed_run_decisions_while_the_run_goes_on` | v0.14.7의 b101(F86): 정할 것이 적힌 때 알리고, Run이 도는 동안 화면에서 답함 |
| `p11_managed_run_notices_outlive_a_restart` | v0.14.7의 b102(F89): 관리 실행의 알림은 그 결정이 끝날 때만 닫힘. 세션이 아직 답을 기다려도 닫힘(v0.16.2의 세션 쪽 닫기는 그때 미룸) |
| `p12_managed_run_a_long_command_is_told` | v0.14.7의 b103(F87): 오래 도는 worker의 명령을 보이고 알림 |
| `p13_managed_run_slower_validation_is_told` | v0.14.7의 b104(F88): 검증 시간을 계획 에이전트가 듣고, 느려진 것을 최종 패키지에 보임 |
| `p14_fork_no_upstream_version_floor` | 새로 만든 것(F94): 포장한 AgentO가 원본 저장소의 최소 버전을 묻지 않음. 원본이 그 값을 올려도 "지원이 끝났다"는 창이 뜨거나 앱이 꺼지지 않는다 |

엔진(`managedrun/`)은 patch에 없다. `managedrun/scripts/package_check.sh`가 깨끗한 작업 트리에 patch를 적용하고 엔진 사본을 놓은 뒤 빌드·시험한다. 다음 변경은 `p15_`부터 위에 쌓는다.
