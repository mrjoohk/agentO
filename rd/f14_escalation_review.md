# F14 관리 worker의 sandbox 권한 상승 막기 검토

작성일: 2026-11-16 (KST)  
대상: B12 5차 실측의 F14(`b12_runbook.md` 8절). 관리 worker(Codex)가 권한 상승(`sandbox_permissions: "require_escalated"`)을 요청하면 Codex 자동 검토가 승인해 명령이 sandbox 밖(사용자 권한)에서 돈다. 5차에서 23건이 승인됐고 파일 쓰기도 있었다. 읽기 격리(`f12_worker_read_isolation.md`)는 sandbox 안의 명령에만 해당하므로, 상승이 자동 승인되는 한 격리는 우회된다.

## 1. 확인한 사실

### 1.1 AO의 권한 모드와 Codex 설정

`backend/internal/adapters/chatdriver/codexappserver/driver.go`의 `approvalSettings`·`approvalReviewer`(668~720행):

| AO 모드 | Codex 승인 정책 | sandbox | 상승 요청 판정 |
|---|---|---|---|
| `default`, `bypass-permissions` | `never` | `danger-full-access` | 해당 없음(sandbox 없음) |
| `accept-edits` | `on-request` | `workspace-write` | 사람(`user`) |
| `auto`(관리 worker, CL-62) | `on-request` | `workspace-write` | Codex 자동 검토(`auto_review`) |

"sandbox 안에서만, 상승 불가"(`never` + `workspace-write`)인 AO 모드는 없다. 승인 정책은 세션 시작 때와 turn마다 다시 보낸다(`conversation.go` 416~430행).

시작 설정 `ports.ChatStartConfig`에는 이미 세션별 칸(`ReadOnly`, `DisableNetwork`)이 있다. `ReadOnly`는 `never` + `read-only`로 간다.

### 1.2 Codex의 동작 (0.169.0-alpha.11.1 실행 파일)

- 승인 정책이 `never`이면 모델 지시에 "Approval policy is currently never. Do not provide the `sandbox_permissions` for any reason, commands will be rejected"가 들어간다. 실제 요청은 "approval required by policy, but AskForApproval is set to Never"로 거부된다. 즉 **`never` + `workspace-write`면 상승이 원천적으로 막힌다.**
- 승인 정책에는 세분형(`Granular`: `sandbox_approval`, `rules` 등을 따로 끔)도 있다.
- 관리 정책 파일(`%ProgramData%\OpenAI\Codex\requirements.toml`)로 다음을 기기 전체에 강제할 수 있다.
  - `allowed_approval_policies`, `allowed_approvals_reviewers`, `allowed_sandbox_modes`
  - 자동 검토 규칙(`guardian_extra_policy`)

### 1.3 실측에서 상승이 필요했는가

| 실측 | 격리 | 상승 요청 | 비고 |
|---|---|---|---|
| 4차 | 없음 | **0건**(worker 3개) | 평소 작업은 sandbox 안에서 끝남 |
| 5차 | 첫 설정이 PowerShell을 막음 | 23건, 모두 자동 승인 | 원인은 격리 결함(고침). 고친 뒤에도 이미 돈 세션은 계속 요청 |

## 2. 방안

| 방안 | 내용 | 장점 | 한계 | 할 일 |
|---|---|---|---|---|
| **A. 관리 worker는 `never` + `workspace-write`** | `ChatStartConfig`에 칸을 더하고(예: `NoEscalation`), 관리 실행 세션 경로가 켠다. Codex 드라이버가 시작과 매 turn에 `never` + `workspace-write`(검토자 `user`)를 보낸다 | 상승이 원천 차단된다. 사람을 기다리지 않는다. sandbox가 막은 명령은 실패로 모델에 돌아가고, 못 하면 worker가 `blocked`로 보고해 엔진이 보류한다 | AO 수정(드라이버, 시작 경로, 시험). Codex 전용이라 다른 공급자(Claude ACP 등)는 따로 매핑해야 함 | AO 패치(B15 계열)와 시험, 실측 1회 |
| **B. 관리 worker를 `accept-edits`로** | 설정만 바꾼다: `worker_permission_mode = "accept-edits"`. 상승 요청이 사람에게 간다(AO 승인 대기 → `b12.ps1 pending`/`answer`) | 코드 수정 없음, 지금 바로. 상승이 사람이 보는 결정이 된다(F15 일부 해소) | 상승 요청마다 Run이 사람을 기다린다. 사람이 무심코 승인하면 같은 우회. CL-62가 "accept-edits는 매 명령마다 멈춘다"고 했는데, Codex 매핑에서는 상승·규칙 요청에서만 묻는 것으로 보여 실측 확인이 필요 | 설정 템플릿 변경, 실측 1회 |
| C. 관리 정책으로 기기 전체 제한 | `requirements.toml`에서 자동 검토자나 `on-request`를 금지 | 세션이 바꿀 수 없다 | 관리자 권한의 시스템 설정. 사용자의 다른 Codex 사용에도 적용. AO `auto` 모드 세션이 실패할 수 있음 | 사용자 결정, 권하지 않음 |
| D. 자동 검토 규칙 | `guardian_extra_policy`로 "AO 작업 트리의 상승은 거부" | 설정만 | 모델 판단이라 보장이 없다. 기기 전체 설정 | 권하지 않음 |
| E. 기록만 | 상승 승인을 사실로 남기고 위험 요약에 표시(F15) | 사람이 최종 승인 때 안다 | 막지는 못한다 | A·B와 함께 보조로 |

## 3. 권고

1. **제품 해결은 A.** 관리 worker는 사람 없이 돌아야 하고, 4차처럼 정상 작업에는 상승이 필요 없다. 상승이 필요한 상황은 대부분 격리 설정이나 환경의 결함이다. 그때는 실패가 그대로 드러나 worker가 `blocked`로 보고하고 엔진이 보류하는 편이 맞다. 같은 칸을 다른 공급자 드라이버에도 매핑한다(Claude ACP는 B12에서 아직 쓰지 않음).
2. **B12 실측은 A가 들어갈 때까지 B로.** 템플릿의 `worker_permission_mode`를 `accept-edits`로 바꾸면 상승이 사람의 결정이 된다. 운영자는 원칙적으로 거부한다. 이 실측으로 Codex의 `accept-edits`가 평소 명령에서 묻지 않는지(CL-62의 전제)도 확인한다.
3. **E를 보조로.** 어느 방안이든 sandbox 밖에서 돈 명령이나 상승 요청은 사실로 남기고 최종 위험 요약의 `unmanaged_activity`에 보인다(F15).
4. C와 D는 권하지 않는다.

## 4. A의 설계 초안

- `ports.ChatStartConfig`에 `NoEscalation bool`을 더한다("sandbox 밖 실행을 요청할 수 없다"). 의미는 공급자 중립으로 둔다.
- Codex 드라이버:
  - `launchApprovalSettings`에서 sandbox가 `workspace-write`이고 `NoEscalation`이면 정책 `never`, 검토자 `user`.
  - 대화 객체에 값을 보관해, turn마다 보내는 `approvalPolicy`도 `never`로 유지한다(`conversation.go` 420행).
  - `danger-full-access` 모드에서 `NoEscalation`이면 거부한다(설정 오류). sandbox 없는 모드와는 함께 쓸 수 없다.
- 관리 실행 세션 경로(B15a의 `managedrunsession` 어댑터 → 세션 시작): 관리 worker 세션이면 `NoEscalation = true`.
- 시험:
  - 드라이버 매핑 표(`driver_test.go` 1210행 계열)에 `NoEscalation` 행
  - 매 turn 유지
  - `danger-full-access` 조합 거부
  - 관리 세션 시작 설정 확인
- 결정 기록: CL-62에 "관리 worker는 `auto`의 sandbox에 상승 불가를 더한다"를 덧붙이고(CL-64), F14·F15를 잇는다.

## 5. 구현 (권고 A, 2026-11-16)

패치: `upstream\patches\f14_managedrun_no_escalation.patch`. b12prep 위에 쌓이는 증분이고, 10개 파일에 197줄을 더하고 16줄을 뺐다. AO 체크아웃에 반영했고 `b12\bin\ao.exe`를 다시 빌드했다.

| 파일 | 변경 |
|---|---|
| `ports/chat.go`, `ports/chat_controller.go` | `ChatStartConfig`·`ChatResumeConfig`·`ChatControllerStart`에 `NoEscalation` |
| `service/chat/service.go` | 시작·재개 설정으로 전달 |
| `session_manager/chat_spawn.go` | 새 세션 시작과 복원 모두 `NoEscalation = rec.IsManagedRun()` |
| `codexappserver/driver.go` | `launchApprovalSettings`: `NoEscalation`이면 `never` + `workspace-write` + 검토자 `user`, sandbox 없는 모드면 오류. 시작·재개·fork가 provider를 띄우기 전에 확인한다 |
| `codexappserver/conversation.go` | 매 turn에 `never` + `workspaceWrite`를 다시 보낸다(turn의 권한 모드가 bypass여도 넓어지지 않는다) |
| `service/managedrun/config.go` | `worker_permission_mode`는 비어 있음(auto)·`accept-edits`·`auto`만 받는다 |

시험:
- 새 시험 3개와 확장 1개, 모두 통과(이 PC, Go 1.27.1).
  - `TestNoEscalationKeepsTheWorkspaceSandbox`: 모드별 매핑, sandbox 없는 모드 거부, 매 turn 유지
  - `TestNoEscalationThreadAndTurns`: 실제 `thread/start`·`turn/start` 프레임
  - `TestManagedRunChatSessionsMayNotEscalate`: 관리 세션만 켜지고 복원에도 유지
  - `TestLoadConfig` 확장: `default`·`bypass-permissions` 거부, `accept-edits` 허용
- 기존 시험(`TestApprovalSettingsMirrorTUIPosture`, `TestReadOnlyTurnCannotOverrideSandbox`, `TestSandboxAllowsNetworkFollowsTheCodexSandbox`)도 새 서명으로 통과.
- `codexappserver` 패키지 전체: 변경 전후 모두 같은 52개가 실패한다. 모두 시험이 POSIX 경로(`/tmp/ws`)를 써서 Windows에서 절대 경로가 아닌 기존 실패이고, 새 실패는 0. `managedrun` 서비스·`ports` 패키지 통과, 세션 관리자 관련 시험 통과, backend 빌드·vet 통과.

남은 것:
- ~~실제 Codex worker로 확인~~ → 6차 실측(`evaluation_plan.md` 6.12절)에서 확인: 세 세션 모두 `never`/`user`/`workspace-write`, 상승 0건, sandbox가 막은 읽기는 실패로 돌아오고 worker는 작업을 계속했다
- Codex 외 공급자 드라이버는 이 칸을 아직 무시한다(Claude ACP worker를 쓸 때 매핑)
- F15(sandbox 밖 명령·상승 요청을 사실로 남겨 위험 요약에 표시)
- `service/chat` 패키지 시험 전체는 돌리지 않았다(전달 두 줄만 바뀜, 빌드·vet 통과)