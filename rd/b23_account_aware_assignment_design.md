# B23 설계 — 계정·모델 상태를 보고 배정하기

문서 버전: 0.1.1 (제안. S0만 구현)
작성일: 2026-12-21 (KST)
입력: 2026-12-21 사용자 요청 셋. ① 연결된 Codex·Claude·Antigravity 계정의 모델 상태를 반영해 에이전트를 구성하는지 확인. ② "이 계정은 사용량이 많이 남았고 곧 리셋되니 먼저 쓰자" 같은 판단이 들어갈 수 있는지 검토. ③ **세 계정을 모두 쓸 수 있는 것을 전제로 한다.**
관련: REQ-011·REQ-045(`requirements.md`), CL-84(한도에서의 인계), `b17_host_capacity_design.md`, `b18_plan_agent_design.md`, `../review_docs/three_structures_review_2026-12-15.md` 3.3절과 D-5, 결정 CL-158
0.1.1에서 바뀐 것: S0(F35 고침)을 구현했다(CL-159, AO patch b79, `evaluation_plan.md` 6.109). 7절의 고침 3은 "기다린다"에서 "보류한다"로 바뀌었다.
번호: 결정 AQ-01~AQ-12, 시험 T-AQ1~T-AQ18, 열린 질문 OQ-AQ1~OQ-AQ6. P0 밖이다(1절의 F35 고침만 P0의 바로잡기).

## 0. 요약

- 지금은 계획에 적힌 **첫 번째 worker**가 늘 일을 받는다. 계정 상태는 한도에 걸린 **뒤에만** 쓴다.
- 앞으로는 태스크를 배정하는 순간에, 승인된 후보 가운데 **그냥 두면 가장 많이 버려질 사용량**을 가진 계정부터 쓴다. 정해진 규칙이 고르고, 고른 이유의 값을 사실로 남긴다. LLM은 고르지 않는다.
- 세 CLI 모두 남은 사용량을 프롬프트 없이 읽을 수 있다(2절에서 확인). Antigravity는 AO에 연결 코드가 있지만 지금 설치된 버전과 맞지 않아 이어 주는 작업이 필요하다(8절).
- 먼저 고칠 것이 있었다. 리뷰어가 worker와 다른 회사인지를 **이름만** 비교했다(F35, 7절). 세 계정을 섞어 쓰면 바로 드러나는 결함이라 S0으로 먼저 고쳤다.

## 1. 목적과 범위

1. **실행 후보.** 소유자가 worker·리뷰어마다 CLI, 계정, 모델, 추론 강도를 정한다.
2. **상태 읽기.** 후보마다 로그인, 남은 사용량, 리셋 시각을 읽어 화면에 보인다.
3. **배정 규칙.** 새 attempt를 예약할 때 상태를 보고 후보 하나를 고른다. 한도에 걸린 뒤의 인계도 같은 순위를 쓴다.
4. **리뷰어 고르기.** worker를 만든 모델 회사와 다른 회사의 리뷰어를 고른다.
5. **Antigravity 연결.** worker, 리뷰어, 계획 에이전트로 쓸 수 있게 한다.

범위 밖:
- 한 attempt가 도는 중에 계정이나 모델을 바꾸는 일. 한도에 걸린 때의 인계(CL-84)만 그대로 둔다.
- 유료 API로의 전환(D09 그대로). 구독을 넘는 추가 과금도 같은 것으로 본다(AQ-09).
- 태스크의 질을 재서 모델을 자동으로 고르는 일. 소유자가 후보마다 맡길 위험도를 정한다(AQ-05).
- AO의 일반 오케스트레이터 세션(`ao spawn`)에 사용량을 알려 주는 일. 원본 AO의 지시문과 CLI를 바꿔야 한다(OQ-AQ6).

## 2. 확인한 사실 (2026-12-21)

세 CLI의 한도는 이 PC에서 실제로 읽었다. 프롬프트를 보내지 않았고, 읽은 값(계정의 사용량)은 이 문서에 적지 않는다. 코드 경로는 엔진이 `managedrun/`, AO가 `upstream/agent-orchestrator/backend/internal/` 아래다.

### 2.1 지금의 배정

| 사실 | 근거 | 설계 영향 |
|---|---|---|
| worker는 태스크의 `allowed_bindings` 첫째, 없으면 계획의 첫째다 | `managedrun/sched/select.go:104`, `plan/types.go` `Plan.Binding` | 고르는 자리는 여기 하나다. 대기 이유를 만드는 `fact/derive.go:1097`도 같은 함수를 쓴다 |
| 예약 사실에 binding과 이유 칸이 있다 | `fact/payload.go:187` `DispatchReserved` | 고른 근거를 여기에 더한다 |
| 한도 회로의 키는 계정이 아니라 binding 이름이다 | `fact/derive.go:891` | 한 계정을 쓰는 후보가 둘이면 하나만 막힌다. REQ-045("그 계정의 새 배정을 멈춘다")와 다르다 |
| 인계 대상은 계획 순서의 첫 후보다 | `router/handoff.go`, `engine/task.go:801` | 같은 순위 함수로 바꾼다 |
| worker 세션을 띄울 때 권한 모드만 넘긴다. 모델도 계정도 넘기지 않는다 | `adapters/managedrunsession/session.go:193` | AO의 spawn에는 `AgentConfig`의 모델·추론 강도와 `AgentAccountID`가 이미 있다. 넘기기만 하면 된다 |
| 계획 에이전트는 binding 이름만 받고, 비우면 기본 binding 하나가 들어간다 | `planner/planner.go:278`, `b18_plan_agent_design.md` | 후보가 하나뿐이면 고를 것이 없다. 기본값을 후보 목록으로 바꾼다(AQ-10) |
| Codex worker만 sandbox 안에 묶인다 | `service/managedrun/unmanaged.go:62` `ConfinedHarness` | Claude와 Antigravity worker는 사용자 권한으로 돈다(9절) |

### 2.2 세 계정에서 읽을 수 있는 것

| | Codex | Claude | Antigravity(`agy` 1.6.1) |
|---|---|---|---|
| 읽는 방법 | app-server `account/rateLimits/read` | stream-json `get_usage` 요청 | `agy usage --json` |
| AO가 이미 읽나 | 예(`adapters/agentaccount/codex.go`) | 예(`adapters/agentaccount/claude.go`) | **아니오** |
| 걸린 시간(1회) | 1.4초 | 1.1초 | 재지 않음(40초 제한 안에 끝남) |
| 한도 창 | 이 계정은 주간 하나. AO는 5시간 창도 받는다 | 5시간, 주간, 모델별 주간 | 5시간과 주간이 **모델 묶음마다** 하나씩 |
| 리셋 시각 | 있음 | 있음 | 쓰기 시작한 창에만 있음. 쓰지 않은 묶음에는 없다 |
| 모델 목록 | AO의 모델 목록 | AO의 모델 목록 | `agy models`(AO가 이미 읽는다) |
| 로그인 확인 | AO가 확인 | AO가 확인 | `agy login --status`가 있다(끝 코드 0). AO는 쓰지 않는다 |
| 계정 여러 개 | AO가 지원 | AO가 지원 | AO가 지원하지 않음. 이 PC의 로그인 하나 |

- AO는 읽은 값을 5분 동안 다시 쓴다(`service/agentaccounts/service.go:27`). 세 방법 모두 프롬프트를 보내지 않는다(`agy`의 응답에는 쓴 토큰이 0으로 나온다).
- `agy usage --json`의 모양: `command.data.groups[]`에 `name`, `description`, `buckets[]{id, window("weekly"|"5h"), remaining_fraction, reset_time}`. 묶음은 둘이다. `gemini-*`(Gemini 모델)와 `3p-*`(Claude·GPT 모델).
- **Antigravity에는 Claude 모델도 있다**(`claude-opus-5-5-*`, `claude-sonnet-5-5-*`). CLI의 이름만으로는 모델 회사를 알 수 없다(7절).

### 2.3 Antigravity 연결의 지금 상태

| 사실 | 근거 | 결과 |
|---|---|---|
| 관리 worker는 AO의 Chat 방식으로 돈다. AO는 따로 배포되는 `agy_acp_server`를 찾는다 | `adapters/chatdriver/agyacp/resolve.go` | 이 PC에는 없다. **지금 `agy`를 worker로 적으면 세션이 뜨지 않는다** |
| 설치된 `agy` 1.6.1에는 `agy acp`가 들어 있다. 실제로 handshake가 됐다 | handshake만 보냄. 세션도 프롬프트도 없음 | 이것으로 띄울 수 있다 |
| 그 서버가 알리는 이름은 `Antigravity ACP Server`, 버전은 1.6.1이다. AO는 `antigravity-acp`만 받는다 | `agyacp/version.go:12` | 이름 검사를 넓혀야 한다 |
| AO는 `agy`가 설치돼 있으면 로그인된 것으로 본다 | `adapters/agent/agy/auth.go:12` | 준비 상태가 늘 `ready`다. `agy login --status`로 바꾼다 |
| AO의 `auto`는 Antigravity의 `yolo`(모든 도구를 묻지 않고 실행)가 된다 | `agyacp/driver.go:129` | 관리 worker에는 쓰지 않는다(8절) |
| 관리 실행이 비우는 키 목록에 Google 것이 없다 | `envguard/env.go:40` | `GEMINI_API_KEY` 같은 키가 있으면 유료 API로 돌 수 있다. 더해야 한다 |
| CLI에 비대화 실행(`-p`), `--sandbox`, `--mode`(accept-edits, auto, plan), `--effort`, `--json-schema`가 있다 | `agy --help` | 리뷰어·계획 에이전트로 띄울 옵션은 있다. 실제로 도는지는 재지 않았다 |

12-15 검토는 Antigravity를 worker로 배정하지 않는 것으로 봤다. 그때의 이유 가운데 권한 모드가 둘뿐이라는 것은 1.6.1에서 달라졌다. 비-TTY 동작은 `usage`·`models`·`acp`만 확인했고, 약관은 확인하지 않았다. 이 문서는 사용자의 전제(③)를 따른다.

## 3. 결정 요약

| ID | 결정 | 이유 |
|---|---|---|
| AQ-01 | 고르는 때는 계획할 때가 아니라 **새 attempt를 예약할 때**다 | 사용량은 분 단위로 바뀐다. 계획의 승인과 실행 사이에 값이 낡는다 |
| AQ-02 | 정해진 규칙이 고른다. LLM은 고르지 않는다 | 같은 입력에 같은 답이 나와야 시험할 수 있고, 이유를 값으로 남길 수 있다 |
| AQ-03 | 승인된 계획의 `allowed_bindings` 안에서만 고른다 | 승인의 뜻이 바뀌지 않는다. 다시 승인받지 않아도 된다 |
| AQ-04 | 순위는 `남은 비율 ÷ 리셋까지 남은 시간의 비율`이다 | 요금제 크기가 다른 계정끼리도 "그냥 두면 버려질 정도"로 견줄 수 있다 |
| AQ-05 | 후보마다 맡길 수 있는 가장 높은 위험도(`max_risk`)를 소유자가 정한다 | 사용량이 남는다는 이유로 어려운 일이 약한 모델로 가지 않게 한다 |
| AQ-06 | 회로와 동시 실행 수는 binding 이름이 아니라 **한도 묶음**으로 센다 | 한 계정을 여러 후보가 함께 쓴다. Antigravity는 한 계정에 묶음이 둘이다 |
| AQ-07 | 리뷰어의 독립은 **모델 회사**로 판단한다. 모르면 다르다고 하지 않는다 | F35. Antigravity로 도는 Claude 모델도 Claude다 |
| AQ-08 | 사용자가 직접 쓸 몫을 남긴다. 리셋이 가까울수록 줄인다 | 소유자도 같은 계정을 쓴다. 곧 리셋될 몫까지 남길 필요는 없다 |
| AQ-09 | 추가 과금이 켜진 계정은 남길 몫을 줄이지 않는다. Codex의 한도 초기화권은 자동으로 쓰지 않는다 | D09. 한도를 넘으면 돈이 든다. 초기화권은 소유자의 것이다 |
| AQ-10 | 계획 에이전트가 후보를 비우면 `plan_defaults.worker_bindings` **목록**이 들어간다 | 후보가 둘 이상이어야 고를 수 있다 |
| AQ-11 | 처음에는 **골랐을 곳을 기록만** 한다(`shadow`). 켜는 것은 소유자가 한다 | 실제 배정을 바꾸기 전에 규칙의 답을 본다 |
| AQ-12 | 상태를 읽지 못해도 배정은 멈추지 않는다. 그 후보를 뒤로 보낸다 | 읽기 실패가 Run을 세우면 안 된다 |

## 4. 소유자 설정

`<AO_DATA_DIR>/managedrun/config.json`. 값이 문자열 하나인 지금 형식(`"worker-codex": "codex"`)은 그대로 읽는다.

```json
{
  "worker_bindings": {
    "codex-main":  { "cli": "codex", "effort": "high" },
    "claude-main": { "cli": "claude-code", "model": "claude-opus-5-5", "effort": "high" },
    "agy-gemini":  { "cli": "agy", "model": "gemini-4-neon-high", "max_risk": "medium" }
  },
  "reviewers": {
    "review-claude": { "kind": "claude", "model": "claude-opus-5-5" },
    "review-codex":  { "kind": "codex" },
    "review-agy":    { "kind": "agy", "model": "gemini-4-neon-high" }
  },
  "reviewer_order": ["review-claude", "review-codex", "review-agy"],
  "plan_defaults": { "worker_bindings": ["codex-main", "claude-main", "agy-gemini"] },
  "assignment": {
    "mode": "shadow",
    "weekly_reserve_percent": 10,
    "short_reserve_percent": 20,
    "switch_margin_percent": 20,
    "stale_after_minutes": 15
  }
}
```

| 칸 | 뜻 | 비었을 때 |
|---|---|---|
| `cli` | AO의 harness. 관리 worker가 확인한 것만 받는다: `codex`, `claude-code`, `agy` | 오류 |
| `account` | AO 계정 ID. Codex·Claude만 | AO의 기본 계정 |
| `model`, `effort` | 세션에 넘기는 값 | CLI의 기본값. `agy`는 `model`이 필수다 |
| `vendor` | 모델 회사: `openai`, `anthropic`, `google` | `codex`는 openai, `claude-code`는 anthropic. `agy`는 모델 이름의 앞부분으로 정하고, 모르는 이름이면 오류 |
| `max_risk` | 맡길 수 있는 가장 높은 태스크 위험도 | `high` |
| `assignment.mode` | `fixed`(지금 동작), `shadow`(기록만), `quota_pace`(규칙으로 배정) | `fixed` |

설정은 저장소 밖에 있어 worker가 바꿀 수 없다(CL-58). 계정은 ID로만 적고 이메일은 적지 않는다.

## 5. 상태 읽기

- **한도 묶음 키:** `<cli>/<계정 ID>/<묶음>`. 예: `codex/device-codex/codex`, `claude-code/device-claude/all`, `agy/device-agy/gemini`, `agy/device-agy/3p`. 후보의 모델이 묶음을 정한다. Claude의 모델별 주간 창은 그 모델을 쓰는 후보에게만 더해진다.
- **값:** 창마다 길이(분), 남은 비율(0~1), 리셋 시각(없을 수 있음), 읽은 시각. AO의 `AgentAccountLimitWindow`에는 창의 길이가 없으므로 서비스가 창 ID로 채운다. 모르는 창은 쓰지 않는다.
- **누가 읽나:** Codex·Claude는 AO의 `agentaccounts.List`를 읽는다. Antigravity는 관리 실행 서비스 안의 작은 읽기 전용 어댑터가 `agy --no-server usage --json`을 부른다. AO의 계정 표는 `claude`와 `codex`만 받으므로(`0210_agent_accounts.sql`) 이 단계에서는 원본의 표를 바꾸지 않는다.
- **언제:** 배정할 태스크가 있는 Run이 있을 때만, 5분에 한 번, **Step 밖에서** 읽는다. Step은 마지막 값만 본다. 읽기는 45초에서 끊는다.
- **낡음:** `stale_after_minutes`를 넘긴 값은 모르는 것으로 다룬다. 읽은 뒤 그 묶음이 한도에 걸렸으면 회로가 우선이다.

## 6. 배정 규칙

순수 함수 `quota.Rank(후보, 태스크 위험도, 상태, 지금)`이 순위와 이유를 돌려준다. 태스크의 순서(임계 경로, 위험도, 계획 순서)는 바꾸지 않는다.

**1단계. 뺀다.**

| 순서 | 빼는 후보 | 이유 코드 |
|---|---|---|
| 1 | CLI가 준비되지 않음 | `not_ready` |
| 2 | 유료 | `paid` |
| 3 | 한도 묶음의 회로가 열림 | `quota` |
| 4 | 태스크의 위험도가 `max_risk`보다 높음 | `risk` |
| 5 | 묶음의 동시 실행 상한에 닿음 | `account_capacity` |
| 6 | 24시간 이하의 창에서 남은 비율이 남길 몫 이하 | `short_reserve` |
| 7 | 24시간을 넘는 창에서 남은 비율이 남길 몫 이하 | `long_reserve` |

남길 몫 = 설정값 × 리셋까지 남은 시간의 비율. 추가 과금이 켜진 계정은 설정값 그대로다(AQ-09).

**2단계. 점수를 매긴다.** 24시간을 넘는 창마다 아래 값을 구하고 가장 작은 것을 쓴다.

```text
시간 비율 = (리셋 시각 - 지금) ÷ 창의 길이      0.02~1로 자른다. 리셋 시각이 없으면 1
점수      = 남은 비율 ÷ 시간 비율
```

1보다 크면 고르게 쓸 때보다 많이 남았다는 뜻이고, 그만큼 리셋 때 버려진다. 1보다 작으면 아껴야 한다.

**3단계. 고른다.** 점수가 가장 큰 후보를 고른다. 가장 큰 점수와의 차이가 `switch_margin_percent` 안인 후보가 여럿이면 계획의 순서를 따른다(값이 조금 흔들릴 때마다 바뀌지 않게). 상태를 모르는 후보는 점수가 있는 후보 뒤에 선다. 남은 후보가 없으면 태스크는 기다리고, 가장 이른 리셋 시각을 대기 이유에 보인다.

예시(지어낸 값, 남길 몫 10%):

| 후보 | 주간 남음 | 리셋까지 | 시간 비율 | 남길 몫 | 점수 | 결과 |
|---|---|---|---|---|---|---|
| A | 70% | 24시간 | 0.143 | 1.4% | 4.90 | 첫째 |
| B | 8% | 3시간 | 0.020 | 0.2% | 4.00 | 둘째(A와 20% 안이라 계획 순서가 앞서면 첫째) |
| C | 100% | 없음(쓰지 않은 창) | 1 | 10% | 1.00 | 셋째 |
| D | 50% | 120시간 | 0.714 | 7.1% | 0.70 | 넷째 |
| E | 5% | 100시간 | 0.595 | 6.0% | - | 뺌(`long_reserve`) |

**태스크가 쓰는 양.** 태스크 하나가 한도를 몇 % 쓰는지는 모른다. 처음에는 0으로 두고, attempt의 시작과 끝에 읽은 값의 차이를 관측으로 남긴다. 소유자가 그 사이에 쓴 양이 섞이므로 이 값은 상한이다. 묶음마다 5번 이상 모이면 그 중앙값을 남은 비율에서 먼저 뺀다(진행 중인 attempt 수만큼).

## 7. 리뷰어와 독립 (F35)

**결함(고치기 전).** 독립을 이름으로만 봤다.
- `engine/integrate.go`: 리뷰어 이름이 worker 이름과 다르면 최종 패키지에 `different_provider`로 적는다. 시험 설정의 `worker-claude`와 `review-claude`는 이름이 달라서 같은 Claude인데도 그렇게 적힌다.
- `router/handoff.go`: 다른 회사의 리뷰를 요구하는 태스크(`provider_must_differ`)를 `worker-claude`로 넘기는 것을 막지 못한다. 규칙 함수를 그 이름들로 직접 불러 `handoff → worker-claude`를 확인했다(2026-12-21).
- 리뷰 정책 `different_provider`는 계획 검사와 최종 패키지의 표시에만 쓰인다. 리뷰를 시작할 때 막는 곳이 없다.

지금까지 실측한 worker는 모두 Codex이고 리뷰어는 Claude라서 드러나지 않았다.

**고침(S0, 구현됨: CL-159, b79).**
1. 엔진은 binding마다 모델 회사를 받는다(`Deps.Vendors`). 모르는 회사는 "다르다고 할 수 없음"으로 다룬다. AO 서비스는 `codex`를 openai, `claude-code`를 anthropic, `gemini`를 google로 넘긴다. 여러 회사의 모델을 돌리는 CLI(`agy` 등)는 모델 설정이 생기는 S1까지 "모름"이다.
2. 최종 패키지의 `review_independence`는 회사가 다를 때만 `different_provider`다. worker와 리뷰어의 이름과 회사를 함께 적는다. 인계된 attempt는 일한 worker를 모두 견준다. 이 값은 리뷰를 시작할 때 `ReviewCompleted`에 남긴 것을 쓴다.
3. 다른 회사를 요구하는 태스크(정책 `different_provider`나 `provider_must_differ`)는 회사가 다른 리뷰어가 있을 때만 리뷰를 시작한다. 없으면 `reviewer independence`로 **보류**한다. 소유자가 설정을 고치고 retry하면 worker를 다시 부르지 않고 리뷰만 다시 시작한다. 계획 제안 때 이미 알 수 있으면 검사가 `E-REVIEW-POLICY` 오류를 낸다.
4. 인계에서도 회사로 견준다.

**리뷰어 고르기(S5).** worker가 정해진 뒤 `reviewer_order`에서 회사가 다른 것을 먼저 찾고, 그 안에서 6절의 규칙으로 고른다. 회사가 다른 리뷰어가 없고 태스크가 요구하지 않으면 같은 회사의 다른 세션으로 리뷰하고 `independent_session`으로 적는다. 쓴 리뷰어는 `ReviewCompleted`에 남긴다.

## 8. Antigravity 연결

| 단계 | 할 일 |
|---|---|
| 띄우기 | `agy_acp_server`를 찾지 못하면 `agy acp`로 띄운다. 이름 `Antigravity ACP Server`는 1.6.1 이상만 받는다 |
| 준비 상태 | `agy login --status`의 끝 코드로 정한다 |
| 권한 | 관리 worker는 `accept-edits`(Antigravity의 `auto_edit`)로만 돈다. `auto`는 AO에서 `yolo`가 되므로 설정 검사에서 거부한다. 서버가 자동 검토 모드를 알리면(`autoReview`) 그때 다시 정한다(OQ-AQ2) |
| 묻는 요청 | 지금처럼 Run 화면에 "답을 기다리는 요청"으로 보인다(b65). 승인 요청과 답은 Run의 메모와 최종 패키지에 남는다(b49) |
| 키 | `GEMINI_API_KEY`, `GOOGLE_API_KEY`, `GOOGLE_APPLICATION_CREDENTIALS`, `GOOGLE_CLOUD_PROJECT`를 비우는 목록에 더한다. 값이 비어 있어도 구독 로그인이 되는지 확인한다 |
| 리뷰어·계획 | `agy -p`를 `--mode plan --sandbox --no-server --model … --output-format json`으로 띄운다. 비-TTY에서 멈춘다는 보고가 있으므로 실제로 돌려 본 뒤에 연다 |
| 정리 | turn이 끝난 뒤와 취소 뒤에 남는 프로세스가 없는지 본다(공유 서버를 띄우지 않는지 포함) |

세션을 여는 것과 `agy -p`는 구독을 쓰므로 실측은 사용자에게 묻고 한다.

## 9. 사실, 조회, 화면, 경계

**사실.** `DispatchReserved`에 칸을 더한다. 옛 사실에는 없으므로 비어 있으면 지금처럼 읽는다.

```text
quota_key, vendor, model, effort
choice { mode, score, window, remaining, resets_at, read_at,
         others[] { binding, score | excluded } }
```

회로는 `quota_key`로 열고 닫는다(없으면 binding 이름). 재생할 때는 다시 고르지 않고 사실을 읽는다.

**조회.** `GET /managed-run-readiness`의 binding마다 `model`, `vendor`, `windows[]`, `readAt`, `extraUsage`, `resetCredits`를 더한다. 원격 허가가 있는 호출자에게는 창의 값만 준다. 이메일은 어디에도 넣지 않는다.

**화면.**
- 계획 승인: 태스크마다 후보 목록과 "지금이라면 고를 곳"을 보인다. 실제 배정은 달라질 수 있다고 적는다.
- Run: 태스크에 쓴 CLI·모델과 이유를 한 줄로 보인다. 예: "주간 70% 남음, 24시간 뒤 리셋. 다음 후보 claude-main(50%, 120시간)". 문장은 화면이 값으로 만든다(8개 언어).
- 준비 상태 구역: 후보마다 창의 남은 비율과 리셋 시각. Codex의 초기화권이 있으면 장수를 보이기만 한다.

**경계.**
- **격리.** Codex worker만 sandbox 안에 묶인다. Claude와 Antigravity worker는 사용자 권한으로 돌고, 승인 화면의 후보 옆에 그렇게 적는다. 이것을 받아들이지 않는 프로젝트는 그 후보를 설정에 넣지 않으면 된다.
- **약관.** 구독 로그인을 다른 도구가 무인으로 부르는 것, 같은 회사의 계정을 여러 개 돌려 쓰는 것이 각 회사의 약관에 맞는지는 확인하지 않았다. 사용자의 전제로 둔다. 이 설계의 기본은 회사마다 계정 하나다.
- **원본 AO.** 계정 표와 오케스트레이터 지시문은 바꾸지 않는다.

## 10. 단계

| 단계 | 내용 | 구독 사용 | 끝난 것으로 보는 기준 |
|---|---|---|---|
| S0 | F35 고침(7절의 1~4) | 없음 | T-AQ1~T-AQ4 |
| S1 | 실행 후보 설정, 모델·계정을 세션에 넘기기, 승인 화면의 후보 표시. 배정은 `fixed` | 없음 | T-AQ5~T-AQ7 |
| S2 | Antigravity worker 연결(띄우기, 준비 상태, 권한, 키) | 시험만 할 때는 없음 | T-AQ8~T-AQ10 |
| S3 | 상태 읽기 셋, 화면, `shadow` 기록 | 없음 | T-AQ11, T-AQ12 |
| S4 | `quota_pace` 배정, 한도 묶음 회로, 인계 순위 | 없음 | T-AQ13~T-AQ16 |
| S5 | 리뷰어 고르기, Antigravity 리뷰어·계획 에이전트 | 실제 호출은 묻고 한다 | T-AQ17 |
| S6 | 실측: 세 계정이 모두 후보인 Run 하나 | **있음. 묻고 한다** | T-AQ18 |

S0은 나머지와 따로 가치가 있다. S6 전에 Claude worker의 첫 실측(B12의 남은 일)이 필요하고, S6이 그것을 겸할 수 있다.

## 11. 시험

| ID | 내용 |
|---|---|
| T-AQ1 | `worker-claude` + `review-claude`: 최종 패키지가 `independent_session` |
| T-AQ2 | 같은 이름들로 `provider_must_differ` 태스크의 인계가 `worker-claude`로 가지 않음 |
| T-AQ3 | Antigravity의 Claude 모델 + Claude 리뷰어: 같은 회사로 봄 |
| T-AQ4 | 다른 회사를 요구하는데 리뷰어가 없음: 계획 검사가 거부하고, 이미 승인된 계획이면 리뷰를 시작하지 않고 보류함. 회사를 모르는 binding도 같음 |
| T-AQ5 | 옛 설정(문자열 하나)을 그대로 읽고 동작이 같음 |
| T-AQ6 | 모델·추론 강도·계정이 AO의 spawn 요청과 회전·인계로 뜬 세션에 들어감 |
| T-AQ7 | 모델이 없는 `agy`, 모르는 회사, `agy` + `auto`는 설정 오류 |
| T-AQ8 | `agy acp`의 handshake: 새 이름과 1.6.1을 받고, 낮은 버전과 다른 이름은 거부 |
| T-AQ9 | 로그인 확인의 끝 코드 0·1과 실행 실패가 `ready`·`not_ready`·`unknown`이 됨 |
| T-AQ10 | worker 환경에서 Google 키 넷이 빔 |
| T-AQ11 | 세 CLI의 응답 견본에서 창·묶음·리셋 시각을 읽음. 리셋 시각 없음, 모르는 창, 깨진 JSON 포함 |
| T-AQ12 | `shadow`: 배정은 `fixed`와 같고 골랐을 곳이 사실에 남음 |
| T-AQ13 | 6절의 예시 표를 그대로 재현. 빼는 이유 일곱, 여유 폭, 모르는 상태의 순서, 남길 몫의 줄어듦과 추가 과금의 예외 |
| T-AQ14 | 한 묶음을 쓰는 후보 둘 가운데 하나가 한도에 걸리면 둘 다 막힘. Antigravity의 다른 묶음은 막히지 않음 |
| T-AQ15 | 읽기 실패·지연이 Step을 막지 않음. 재시작 뒤 재생이 다시 고르지 않음 |
| T-AQ16 | 모두 빠지면 가장 이른 리셋 시각과 함께 기다리고, 리셋 뒤 이어짐 |
| T-AQ17 | worker의 회사에 따라 리뷰어가 바뀜. 쓴 리뷰어가 사실과 최종 패키지에 남음 |
| T-AQ18 | 실제 daemon: 세 후보의 상태가 화면에 보이고, 태스크 둘 이상이 규칙이 고른 곳으로 가고, 이유의 값이 그때 읽은 값과 같음 |

S0의 결과(6.109): T-AQ1, T-AQ2, T-AQ4는 엔진과 서비스 시험으로 통과했다. T-AQ3은 `agy`를 "모름"으로 다루는 것까지만 확인했다(모델 이름으로 회사를 아는 것은 S1).

## 12. 열린 질문

| ID | 질문 | 정하기 전의 동작 |
|---|---|---|
| OQ-AQ1 | 남길 몫의 기본값(주간 10%, 5시간 20%)이 맞나. 소유자가 평소에 쓰는 양에 달렸다 | 제안값. `shadow` 기록을 보고 고친다 |
| OQ-AQ2 | `agy acp`가 어떤 모드를 알리나. 자동 검토 모드를 AO의 `auto`로 쓸 수 있나 | `accept-edits`만. 세션을 열어야 알 수 있어 아직 보지 않았다 |
| OQ-AQ3 | Antigravity가 구독 한도를 넘으면 멈추나, 추가 과금을 하나 | 추가 과금이 켜진 것처럼 남길 몫을 줄이지 않는다 |
| OQ-AQ4 | Codex의 구매 크레딧이 있는 계정을 어떻게 알리나. AO가 읽는 값에는 없다 | 소유자가 `paid_bindings`에 적는다 |
| OQ-AQ5 | 이 후보 구성을 프리셋(D-6)과 어떻게 합치나 | 따로 둔다 |
| OQ-AQ6 | AO의 일반 오케스트레이터에게도 사용량을 알려 줄까 | 하지 않는다(원본 변경) |
