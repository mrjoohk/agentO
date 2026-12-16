# AgentO 인계 문서 (새 세션은 이것부터 읽는다)

기준: 2026-12-16 갱신(오후). 같은 날 새 PC(`C:\Users\user\AI_workspace\agentO`, NTFS)로 옮겼다: 결과와 새 PC에서 다른 점은 9.6. 그 뒤 새 PC에서 전체 회귀 51/52(6.72), 그 실패인 흔들리는 AO 서비스 시험을 b56으로 고침(시험만, CL-129, 6.73). 12-15에 백그라운드 리뷰(b57, CL-130, 6.74: `Deps.AsyncReviews`, 리뷰어 호출만 Step 밖, 한 Run에 하나, AO daemon은 켬. 실제 리뷰어로는 아직)와 새 회귀 스크립트 `b57_verify_windows.cmd`(55단계 중 54: 실패 1은 기준 commit에서 흔들린 AO 원본 시험). 같은 날 화면의 "검증 중"·"리뷰 중" 표시(b58, CL-131, 6.75: 엔진 `Controller.Activities`, Run 상세·목록의 `activities`, 화면의 목록 줄·"지금 도는 일" 구역·태스크 줄. 실제 daemon에서 승인 전 기준선 검증 중의 `activities`까지 확인). 이어서 관리 실행 변경 스트림(b59, CL-132, 6.76: `GET /api/v1/managed-run-events`가 사실 기록과 백그라운드 검증·리뷰의 시작·끝마다 Run 신호만 보내고, 화면은 셸에서 구독해 바로 다시 읽음. 실제 daemon에서 생성·기준선·취소의 신호까지 확인. B16 94 → 96). 이어서 계획 요청과 host 대기의 변화를 스트림에, 계획 요청의 질문 알림(b60, CL-133, 6.77: 엔진 hook `Deps.WaitsChanged`, 허브 항목의 종류 `run`·`plan`, 이벤트 `managed_run_plan`, 셸의 질문 OS 알림과 사이드바의 수. 실제 daemon 확인에서 찾은 승인 전 기준선의 대기 표시도 고침(`waitCurrent`). B16 96 → 98). 12-16에 한 Run 안의 검증 병렬(b61, CL-134, 6.78: 엔진 옵션 `Deps.RunValidations`, 검증마다 자기 pool 작업 트리 `pool/<Run>`·`<Run>+2`…, 계획의 서로 다른 profile의 기준선도 함께, AO는 host의 `max_validations`를 넘김(기본 1이면 전과 같음), 활동에 검증 profile. 실제 daemon에서 두 profile의 기준선이 함께 돎. B06 97 → 98). 이어서 통합 검증 중에 태스크가 나아감과 F21(CL-135, 6.79: 통합 검증이 백그라운드로 도는 동안 일하는 태스크는 채택까지 나아가고 통합·라우팅·다시 열기·예약·최종화는 결과를 기다림, 재구성 뒤 새 최종 패키지가 앞의 적용 실패의 대기 사유를 지움. 그 시험이 b61의 경합 둘을 찾아 고침: 함께 도는 검증의 Run 폴더 순서, 같은 저장소의 git 작업 트리 명령을 프로세스 안에서 하나씩(`gitx.LockWorktrees`, AO 세션 어댑터도: patch b62). 진척 값 그대로). 이어서 계획 에이전트가 실행 중 Run의 새 계획 버전을 만듦(b63, CL-136, 6.80: 승인된 Run에 의견을 주면 에이전트가 Run의 기준·설정을 지킨 새 버전을 만들어 이행 제안으로, 에이전트는 통합 결과를 읽고 brief에 태스크 진행, 질문의 답은 의견으로, 화면의 "새 계획 버전 요청". 실제 에이전트로는 아직: 구독 사용. B09 97 → 98, B10 97 → 98). 이어서 승인 전 재계획에서 질문에 답하면 Run도 그 요청 개정으로(b64, CL-137, 6.81: 엔진 `propose_plan`의 `request_reason`이 요청 개정과 새 계획을 한 명령으로 남겨 새 계획이 승인 가능, 서비스는 답으로 개정이 오른 승인 전 재계획에만 붙임. 진척 값 그대로). 이어서 답을 기다리는 worker 요청을 Run에 보임(b65, CL-138, 6.82: worker의 에이전트가 turn 중에 멈추고 묻는 승인·질문을 AO 서비스가 열린 turn의 세션에서 관측해 Run 상세의 `workerWaits`와 목록의 수로, 바뀌면 스트림에 알림. 사실·결정이 아니고 답은 AO 세션에서: 화면의 "세션 열기". 엔진 변경 없음. 진척 값 그대로). 이어서 통합 검증이 host 용량을 기다리는 동안에도 태스크가 나아감(CL-139, 6.83: 그 Step에서 태스크 진행을 하되 그 Run은 host에 다른 것을 묻지 않아, 태스크의 재개·검증·리뷰는 run 범위 대기 `integration_first`로 통합 검증 뒤에서 기다린다. 엔진만. 그 확인에서 b65 시험의 흔들림을 찾아 b66으로 고침: 시험 worker의 turn 조회가 한 Step의 두 번째 조회에서 실패했다, 시험만. 진척 값 그대로). 다른 PC에서 이어 갈 준비를 했다(12-14): 9절 "새 PC 준비 체크리스트"를 먼저 읽는다. 클라우드 세션의 문서 브랜치(`claude/quirky-bardeen-mkajxb`: OPCT 분석과 B14 제안 문서·목업, 코드 변경 없음)를 main에 합쳤다. 마지막 개발 작업은 2026-12-11 백그라운드 검증(b55, CL-128, 6.71: 사용자 결정으로 다음 목표는 수치 없이 **기능 공백 계속**. 첫 항목으로 엔진 옵션 `Deps.AsyncChecks`를 넣어 검증이 Step 밖에서 돌고, AO daemon은 켠다. 한 Run에 하나, 취소·불필요해진 검증은 멈춤, daemon 종료 때 멈추고 다시 돎. 엔진 전체가 두 방식 모두 통과, 실제 daemon에서 검증 중 취소가 2ms에 답함. 리뷰 CLI는 아직 Step 안에서 돈다). 그 앞은 2026-12-11 실패 0 전체 회귀(`0af28e3`으로 커밋·push. 사용자 결정 CL-127: 목표는 실패 0 전체 회귀, V3는 보안 설정을 그대로 두고 회귀를 다시 돌려 확인. 새 스크립트 `managedrun/scripts/b54_verify_windows.cmd`가 12-10 23:32 ~ 12-11 00:32에 52단계 모두 통과, 재시도 0: 한 번의 실행으로 실패 0인 첫 기록. AO 사본의 엔진 시험 실행 파일은 막히지 않았다. 6.70). 그 앞은 CL-126의 커밋·push(`d1650d3`)와 2026-12-10 도중에 죽은 검증이 남긴 작업 트리 정리(일회용 검증 작업 트리와 임시 폴더를 Run별 폴더 `validation/ws/<Run>/<검증 ID>`·`validation/tmp/<Run>/<검증 ID>`에 두고, 끝난 Run의 `cleanup_run`과 그 Run의 다음 검증 직전에 남은 것을 지운다. 엔진 모듈만 바뀌고 AO patch는 없다, `ao.exe` 재빌드, 실제 daemon에서 손으로 만든 남은 것을 정리 명령으로 지움. CL-126, 6.69). 그 앞은 CL-125의 커밋·push(`d506d54`)와 같은 날 Windows에서 검사의 취소가 job 등록을 기다리게 한 것(12-09에 찾은 제품의 경합을 고침: `validate/proc_windows.go`, 순서를 직접 만드는 시험 3개. 엔진 모듈만 바뀌고 AO patch는 없다, `ao.exe` 재빌드. CPU 포화에서 다시 재지는 않았다. CL-125, 6.68). 그 앞은 12-09 시험 수정의 커밋·push(`44a36de`)와 2026-12-09 시간 초과 시험을 CPU 포화에서 다시 본 것(실패의 원인은 프로세스 생성 `Start` 지연: 부하 없이 0.35초, 포화에서 최대 15초. Windows에서는 늦게 돌아온 `Start` 뒤의 취소가 job 등록보다 먼저 오면 `taskkill`로 돌아가 더 늦어진다: 제품의 경합이고 그날은 고치지 않았다: 12-10에 고침. 시험은 손자가 있던 회차에서만 "제때"를 판정하고 상한 단계를 1 → 5 → 25 → 100초로 둔다. 제품·patch 변경 없음. CL-124, 6.67). 그 앞은 12-08 `validate`의 시간 초과 시험 고침(커밋 `9154ca1`: `TestRunTimeoutKillsProcess`가 전체 실행에서 흔들리던 것: 시험이 1초 안에 도우미가 손자 프로세스까지 띄우기를 기대했다. 손자가 없던 시간 초과는 상한을 1 → 5 → 25초로 늘려 다시 한다. 제품·patch 변경 없음. CL-123, 6.66). 그 앞은 b54의 커밋·push(`a6401c1`)와 같은 날의 리뷰어에게 Run의 지침 전달(b54: 리뷰 지시문이 worker가 받은 것과 같은 지침의 글과 digest를 독립 절로 싣는다, 지침 없는 Run의 지시문은 그대로, 재고정 뒤의 리뷰는 새 글. AO 쪽은 시험만 바뀜. CL-122, 6.65. 시험까지: 실제 리뷰어로는 보지 않았다). 그 앞은 b53의 커밋·push(`8e927b5`)와 같은 날의 최종 패키지에 지침 스냅숏의 digest(b53: 패키지가 `guidance_digest`를 담고 패키지 digest에 들어가 적용 승인이 지침에도 결박된다, 지침 없는 프로젝트의 패키지는 그대로, 화면의 위험 요약 아래 한 줄. CL-121, 6.64. 시험과, 실제 daemon에서 옛 패키지가 그대로 검증되는 것까지: 지침이 있는 실제 Run으로는 보지 않았다). 그 앞은 문서 정리의 커밋·push(`fecd33f`)와 같은 날의 문서 정리(`managedrun/README.md`를 지금 상태로 맞춤, "B13" 겹침 메모 지움, `progress.md`의 낡은 두 곳. 코드 변경 없음, CL-120, 6.63). 그 앞은 b52의 커밋·push(`758e87b`)와 같은 날의 끝난 Run의 attempt 브랜치와 검증용 작업 트리 정리(b52: `cleanup_run`이 작업 트리가 없는 attempt의 브랜치를 자기 커밋이 없으면 지우고 있으면 남기거나 ref로 옮긴 뒤 지운다, Run의 pool 검증용 작업 트리도 지운다. CL-119, 6.62. 시험과 실제 daemon의 12차 Run 정리까지 확인). 그 앞은 b51의 커밋·push(`725a970`)와 같은 날의 세션 없는 결정의 알림(b51: Run 목록의 `decisions`, 계획 새 버전 제안이 결정 목록에, 사이드바의 기다리는 Run 수, 계획 승인·새 버전 승인 대기의 OS 알림. AO의 알림 표는 바꾸지 않음, CL-118, 6.61. 시험 근거와 실제 daemon의 목록 확인까지: 실제 앱에서 알림이 뜨는 것은 보지 않았다). 그 앞은 b50의 커밋·push(`81890c1`)와 2026-12-07 지침 재고정(b50: 소유자 명령 `repin_guidance`가 영향을 먼저 보이고 옛 스냅숏으로 한 일을 새 스냅숏으로 다시 한다, 계획 에이전트 brief에 지침, 화면의 영향 목록과 버튼, CL-117, 6.60. 시험 근거만: 실제 Run으로는 보지 않았다). 그 앞은 b49의 커밋·push(`5d33cc8`)와 2026-12-02 F15의 나머지(b49: Run의 worker가 sandbox 밖에서 허용받은 것을 Run과 최종 패키지에 남기고 화면에서 따로 보임, CL-116, 6.59. 시험 근거만: 지금 실측의 worker는 Codex라 메모가 생기지 않는다). 그 앞은 같은 날 b48 화면의 실제 daemon 확인(6.58: 다시 읽은 뒤의 정리 기록, 진행 표시, 다시 보일 때 읽기를 12차 데이터로 봄. 거두기 버튼은 구독을 써야 해서 보지 않음)과 b48의 커밋·push(`a7a4fdf`). 그 앞은 2026-12-01 화면 나머지(b48: 새 버전 거두기 명령과 버튼, 정리 기록을 Run 상세에 싣기, 창이 다시 보일 때 읽기, 12차에서 본 갱신 지연·첫 클릭의 원인 확인, CL-115, 6.57. 시험 근거와 실제 daemon의 API 확인까지이고 화면을 실제 daemon에 붙여 보지는 않았다). 그 앞은 같은 날 12차 실측(화면: b46의 이행 뒤 경우와 b47의 두 가지를 실제 daemon에서 확인, 6.56, runbook 22절). 그 앞은 같은 날 화면 나머지(b47: 새 버전의 태스크 정의와 정리에서 남긴 작업 트리의 이유, CL-114, 6.55, 시험 근거만). 그 앞은 같은 날 커밋·push(11-28 뒤의 것을 `4cdae12`까지, b47은 그 다음 commit. 커밋·push는 사용자가 말할 때 한다: 공개 저장소라 push 전에 비밀값 검사), F23 고침(b46: 화면의 계획 조회를 계획 digest에 묶음, CL-113, 6.53)과 그 실제 daemon 확인(승인 전 재계획의 경우, 6.54). 그 앞은 같은 날 11차 실측(화면 승인, 6.52, runbook 21절)과 그 준비인 b45(화면의 계획 새 버전 미리보기, CL-112, 6.51). 그 앞은 2026-11-28 b44(계획 이행 AT45), 9차 실측, F19·F20 고침(CL-103, 6.45), 통합 충돌 해결 worker(CL-104, 6.46), 10차 실측(6.47), 그리고 P0 밖의 의미 평가기 트랙(11-28 ~ 11-30).
보고는 한국어. 개발 보고 끝에는 `PROJECT_RULES.md`의 진척 블록(20칸 막대)을 붙인다.

## 0. 30초 요약

- 무엇: AO(Agent Orchestrator) v0.14.7 위에 "관리 실행(managed run)"을 얹는다. 승인된 계획 → worker(Codex)에게 태스크 분배 → 실제 검증 + 독립 리뷰(`claude -p`) → 사용자 승인 뒤 로컬 대상 브랜치에 적용.
- 진척: P0 **94.50%** (Σ 3024/3200, 가중 32), 수용 시험 **85%** (통과 73 · 부분 17 · 후속 4 · AO 2). 정본 `rd/progress.md`.
- 사용자 목표(11-19): P0 90% → 달성. 다음 목표는 아직 사용자가 정하지 않았다. 11-28에 사용자가 "AT45 시작"을 골라 계획 이행을 넣고(b44), 9차 실측으로 확인했다.
- 실측(B12 real run) 12회 완료. 마지막 12차 = run-5d960acc4bb8(화면 승인, 계획 `nine` → `nine-v2`, 11차 뒤에 고친 화면 세 가지 확인), 적용 main=11fef1d(adc82b5 위 4개), 6.56. 11차 = run-2eaad30ee01c(화면 승인, 계획 `nine` → `nine-v2`), 적용 main=81795b8(adc82b5 위 4개), 6.52. 10차 = run-3437896ecb2a(통합 충돌 해결, 계획 `ten`), 적용 main=89ab12a(adc82b5 위 3개). 11차 데이터는 `C:\Users\user\.ao-e2e.run11`, 10차는 `.ao-e2e.run10`, 9차는 `.ao-e2e.run9`, 7·8차는 `.ao-e2e.run7-8`.
- **11차 실측은 끝났다**(12-01, 6.52): Run `run-2eaad30ee01c`(계획 `nine` → `nine-v2`)을 화면의 버튼(계획 승인, 새 버전 승인, 적용 승인, 정리)으로 적용까지 보냈다. 제안 중 멈춤·거두기·열린 turn을 기다리는 대기를 모두 봤다. 승인은 사용자 결정을 받아 Claude가 Browser 창에서 눌렀다. origin은 기본으로 되돌렸다. 찾은 것 **F23**: 이행 뒤 화면의 "Plan" 구역이 이전 계획을 보인다(`useManagedRunPlan`이 한 번만 읽고 조회 키에 계획 digest가 없다). 같은 날 고쳤다(b46, CL-113, 6.53: 조회 키에 Run의 계획 digest를 넣음, 화면 시험 2건. 승인 전 재계획 뒤의 같은 어긋남도 함께 고쳐짐). 실제 daemon에서는 **승인 전 재계획의 경우만 봤다**(6.54: 계획 승인 대기 Run `run-dc52310a03e2`에 드라이버로 새 계획을 제안하자 화면의 Plan 구역이 다시 읽지 않고 약 3초 뒤 바뀜, 구독 사용 없음). **이행 뒤의 경우는 아직 안 봤다**(계획 승인과 새 버전 승인이 필요). 다시 화면 실측을 하려면 origin 허용을 다시 묻는다(12-01의 두 번의 허용은 각각 11차와 이 확인 동안만).
- 시험 daemon: **꺼져 있다**. `ao.exe`는 12-16 17:36에 b66과 CL-139의 엔진까지로 다시 빌드했다(띄워 보지 않음: 통합 검증의 host 대기 중 진행은 worker가 도는 Run이 있어야 보인다. 그 앞 16:40 빌드가 b65까지: b65도 띄워 보지 않음, 기다리는 요청을 만드는 worker가 없다. Codex worker는 정책 `never`, Claude worker는 ACP 런타임 없음. 그 앞 14:28 빌드가 b64까지, 13:02 빌드가 b63까지. b63·b64는 띄워 보지 않음: 새 버전 요청과 재계획은 계획 에이전트를 부른다). 그 앞 11:56 빌드(b62까지)로 띄워(pid 11644) b62를 확인하고 멈췄다(그 앞 09:59 빌드 pid 17108로 b61 확인). 두 확인 동안만 설정의 `host.max_validations`를 2로 올렸다가 되돌렸다(해시 같음). 확인용 Run `run-7818e9cb6fca`·`run-db52da38b927`(두 profile의 기준선 통과 뒤 취소)이 더해졌고 `b12\logs\run-id.txt`는 뒤의 것을 가리킨다. 그 앞은 12-15 14:57 빌드(b60까지, `waitCurrent` 고침 포함)로 띄워(pid 15688) b60을 확인하고 멈췄다(그 앞 14:54 빌드 pid 7868로 승인 전 대기 표시의 빈틈을 찾음, 12:41 빌드로 b59 확인 pid 16416, 12:04 빌드로 b58 확인 pid 21752). b60 확인 동안만 설정(`C:\Users\user\.ao-e2e\data\managedrun\config.json`)의 메모리 하한을 900000 MB로 올렸다가 되돌렸다(해시 같음). 새 PC의 원장에는 확인용 Run 넷(`run-e84d37f3f9dd`, `run-daef598c08ca`: 기준선 통과 뒤 취소, `run-6ba918c9375e`, `run-4147df5f6dd5`: 기준선의 host 대기 중 취소)이 있고, 프로젝트 `b12-sample`이 등록돼 있다(`b12\logs\run-id.txt`는 마지막 것). 그 앞(12-14 확인: 12-11 13:44에 띄운 pid 5232가 세션과 함께 끝났다. 다시 띄우려면 `b12\b12.ps1 start`). 마지막으로 뜬 것은 12-11 13:44, pid 5232, port 3911, 기본 origin, 이 세션의 PowerShell에서 띄운 것이다. `ao.exe`는 12-11 13:43에 다시 빌드: b55까지의 AO에 CL-128까지의 엔진 모듈, 6.71. 검증은 백그라운드로 돈다. 12차 Run `run-5d960acc4bb8`은 그대로이고 `b12\logs\run-id.txt`도 그것을 가리킨다. 6.71의 확인으로 취소된 Run 3개가 더 있다: `run-60cd4050e53f`, `run-0c7009e42efa`, `run-9dd999b09f3a`. 그 앞의 빌드는 12-10 17:31(CL-126, pid 38120, 6.69: 12차 Run의 원장은 seq 69), 12-10 00:27(CL-125, pid 35532, 6.68). 그 앞의 daemon은 12-10 00:27에 멈췄다(12-08 15:37, pid 39260, port 3911, 기본 origin(`http://localhost:5199`는 403 확인), 이 세션의 PowerShell에서 띄움 → 세션이 끝나면 함께 죽을 수 있다: 12-02의 daemon(pid 42116)은 그날 15:01에 종료 신호를 받고 깨끗이 끝나 있었다). `ao.exe`는 12-08 15:37에 b54까지로 다시 빌드했다(b54: 리뷰 지시문에 지침, 6.65. 그 앞 14:40의 b53 빌드: 최종 패키지에 지침 digest. 12차 Run의 옛 패키지가 그대로 읽히고 새 코드로 검증됨, 6.64. 그 앞 09:54의 b52 빌드: `cleanup_run`이 attempt 브랜치와 검증용 작업 트리도 정리. 실제 daemon에서 12차 Run을 다시 정리해 확인, 6.62: 대상 저장소 `repo\sample`에는 이제 남긴 작업 트리 2개의 브랜치만 있고 pool 검증용 작업 트리는 없다. 재고정 명령(b50)은 실제 daemon에 보내지 않았다). 드라이버 `start`는 앞 로그를 옮길 이름이 겹치면 지금 시각으로 짓는다(12-07 고침). **12차 실측은 끝났다**(12-01, 6.56): Run `run-5d960acc4bb8`은 적용·정리까지 끝났다(남긴 작업 트리 2개. 12-08에 다시 정리해 브랜치 5개와 검증용 작업 트리를 지웠다, 원장 seq 68). 찾은 것: 가려진 Browser 창에서 화면 갱신이 늦고(11차에 이어 다시), 닫힌 대화상자 뒤 첫 클릭이 먹지 않았다(원인 미확인). 다시 화면 실측을 하려면 origin 허용을 다시 묻는다. `ao.exe`는 12-01 12:41에 다시 빌드했다(b47까지: b47이 백엔드에 `/plan?digest=`를 더했다. 실제 daemon에서 그 query를 확인, 6.55). 그 뒤 12-01 23:17에 b48까지로 다시 빌드했다(`withdraw_plan` 명령과 Run 상세의 `cleanup`. 실제 daemon에서 12차 Run의 정리 기록과 거두기 거부를 확인, 6.57).

## 1. 어디에 무엇이 있나

| 무엇 | 위치 | 메모 |
|---|---|---|
| 도메인 엔진(Go, 표준 라이브러리만) | `managedrun/` (원본) | 패키지: engine, planner, router, review, validate, apply, finalpkg, guidance, hostcap, sched, fact, … 그리고 `semeval`(의미 평가기 어댑터: `cli`와 `local_decision`)과 `semeval/evalset`(평가 세트·채점). 둘 다 P0 밖, 엔진이 부르지 않음, AO 사본에는 아직 없음 |
| AO 체크아웃 | `upstream/agent-orchestrator` | detached `e16e6f002`, **모든 AO 변경이 커밋 안 된 상태로 들어 있음**. 여기서 `git reset`/`rm`/`checkout .` 금지 |
| AO 변경 기록 | `upstream/patches/*.patch` (56개, 순서대로 누적) | b01 → b15a → b15b → b16 → b12prep → f14 → b17 → b18 … b66 |
| AO 쪽 managedrun 사본 | `upstream/agent-orchestrator/managedrun` | 원본의 `robocopy /MIR` 사본. patch에는 안 들어감 |
| patch 작업용 임시 worktree | `%TEMP%\ao-b18-base-005645` (새 PC: `%TEMP%\ao-pkg-check-20261214-164315`, HEAD `1ebd91e502` = b66, tree `1e71e8a5af30aa55a5a6f59760f048ab9653793d`, 9.6. 그 안의 엔진 사본 `managedrun/`은 옛 것이라 그 자리에서는 빌드되지 않는다: 빌드·시험은 AO 작업본에서) | commit 이력 baseline, b18 … b55 (HEAD `b7be07310`, tree `3b492684ce3ee3df0ca167a5952ae8a42fdced29`: 12-14에 클라우드 세션이 깨끗한 Linux에서 GitHub만으로 다시 만든 tree와 같다). 이름과 commit 해시는 이 PC의 것이다: 다른 PC에서는 tree 해시로 맞춘다(9절). 12-11에도 추적 파일 7개가 지워져 있어 `git checkout HEAD -- <파일>`로 되살렸다(작업 전에 `git ls-files -d`로 확인할 것). git은 `-c safe.directory=*` 필요. **TEMP 정리 시 사라질 수 있음** → 사라지면 `package_check.sh`로 재구성. 12-01에는 폴더는 남고 파일 6,059개만 지워져 있었다: `git -c core.autocrlf=false restore .`로 되살렸다. 12-08 14:21에도 6,031개가 지워져 있었다(폴더의 수정 시각 11:45): b53을 commit한 뒤 `git -c core.autocrlf=false checkout -- .`로 되살렸다. 지워져 있어도 patch는 명시한 파일만 commit하므로 맞게 나온다 |
| 재빌드 검증 | `managedrun/scripts/package_check.sh` | 깨끗한 e16e6f002 + patch 56개 + 모듈 사본 → 임시 worktree와 같은 트리 해시, ao.exe 빌드. 임시 폴더 빌드는 `-buildvcs=false` |
| 실측 드라이버 | `b12/b12.ps1`, 빌드 `b12/bin/ao.exe`(새 PC 12-16 17:36, b66과 CL-139 엔진까지. 그 앞 16:40 b65까지, 14:28 b64까지, 13:02 b63까지, 11:56 b62까지, 09:59 b61까지, 12-15 14:57 b60까지, 12:41 b59까지, 12:04 b58까지, 07:25 b57까지. 옛 PC의 마지막은 12-11 13:43, b55까지: 0절의 daemon 줄) | 명령: setup(-Guidance, -MaxWorkers), start(-AllowOrigin: 화면 승인 실측용, 쓸 때마다 사용자에게 묻는다), stop, status, watch, plan-request/plan-status/plan-answer, create(-Plan smoke/three/fail/nine, -Queue), approve-plan, plan-export, propose-migration -File/-Plan nine-v2, approve-migration, withdraw-migration, approve-apply(-ApplyMode A1/A2/A3), resolve-hold, clarify, approve-scope, cleanup, host, host-summary, isolation-check, reports |
| 실측 데이터 | `C:\Users\user\.ao-e2e` (포트 3911) | 12차 데이터(적용·정리까지 끝난 Run `run-5d960acc4bb8`, 남긴 작업 트리 2개)가 여기 있음 → **다음 실측 전 `Rename-Item`으로 보관**(.ao-e2e.run12). run1/3/4/5/6, run7-8, run9, run10, run11(남긴 작업 트리 2개 포함), f23-check(승인하지 않은 Run `run-dc52310a03e2`)는 보관됨 |
| 샘플 대상 repo | `C:\Users\user\.ao-e2e\repo\sample` | 11차 결과. main=81795b8 (10차 결과는 `.ao-e2e.run10` 안의 clone) |
| 회귀 스크립트 | `managedrun/scripts/b57_verify_windows.cmd`(최신, b54에 백그라운드 검증·리뷰 단계와 엔진의 백그라운드 방식 전체를 더함. 12-15 새 PC에서 55단계 중 54, 43분: 6.74). 그 앞 `b54_verify_windows.cmd`(12-11에 52단계 실패 0: 6.70. 12-14 새 PC에서 51/52, 35분: 6.72), 약 45~60분 | `Start-Process`로 분리 실행, 로그는 옆 `.log` |

## 2. 문서 지도 (`rd/`)

- `progress.md` — 진척 정본(항목별 %, 남은 것, 우선순위, 변경 이력). 진척 바뀌면 먼저 이걸 고친다.
- `evaluation_plan.md` — AT 대응표(4절), 집계(5절), 실기·실측 기록(6.x; 최신 6.40 8차, 6.41 F18 안내, 6.42 재구성, 6.43 계획 이행, 6.44 9차, 6.45 F19·F20, 6.46 통합 충돌 해결, 6.47 10차, 6.48 의미 평가기 로컬 어댑터, 6.49 `cli` 어댑터, 6.50 평가 세트 개발 분할, 6.51 화면의 새 버전 미리보기와 11차 준비, 6.52 11차 실측, 6.53 F23 고침, 6.54 F23 고침의 실제 daemon 확인, 6.55 화면의 새 버전 정의와 남긴 작업 트리, 6.56 12차 실측, 6.57 화면 나머지 b48, 6.58 b48 화면의 실제 daemon 확인, 6.59 F15의 나머지 b49, 6.60 지침 재고정 b50, 6.61 세션 없는 결정의 알림 b51, 6.62 attempt 브랜치·검증용 작업 트리 정리 b52, 6.63 문서 정리와 엔진 전체 시험·coverage, 6.64 최종 패키지에 지침 digest b53, 6.65 리뷰어에게 지침 b54, 6.66 `validate` 시간 초과 시험 고침, 6.67 그 시험을 CPU 포화에서 다시 봄, 6.68 Windows에서 검사의 취소가 job 등록을 기다림, 6.69 도중에 죽은 검증이 남긴 작업 트리 정리, 6.70 실패 0 전체 회귀, 6.71 백그라운드 검증, 6.72 새 PC의 전체 회귀, 6.73 host 대기 시험 고침 b56, 6.74 백그라운드 리뷰 b57, 6.75 화면의 "검증 중"·"리뷰 중" 표시 b58, 6.76 관리 실행 변경 스트림 b59, 6.77 계획 요청·host 대기의 스트림과 질문 알림 b60, 6.78 한 Run 안의 검증 병렬 b61, 6.79 통합 검증 중에 태스크가 나아감·F21·작업 트리 경합 b62, 6.80 계획 에이전트의 새 계획 버전 b63, 6.81 승인 전 재계획의 답과 요청 개정 b64, 6.82 답을 기다리는 worker 요청 b65, 6.83 통합 검증의 host 대기 중 진행). 다음은 6.84.
- `b12_runbook.md` — 실측 절차. 8절 결함 F1~F18, 17절 운영 절차, 18절 8차 실측, 19절 9차(F19~F22), 20절 10차, 21절 11차(화면 승인, 끝남).
- `clarification_log.md` — 결정 CL-01..CL-128, 미결 OQ. 새 결정은 CL-140부터. CL-139는 통합 검증이 host 용량을 기다리는 동안에도 태스크가 나아감(엔진: 그 Step의 `runState.integrationFirst`, `admit`이 태스크의 요청을 묻지 않고 run 범위 대기 `integration_first`로, 이유를 가리지 않음, 태스크마다 대기 하나, 통합 검증이 받아지면 그 대기를 지움, 기준선·최종 검증은 그대로, AO 변경 없음). CL-138은 답을 기다리는 worker 요청을 Run에 보임(b65: 사실·결정이 아닌 관측 `workerWaits`, 답은 AO 세션에서·화면은 잇기만, 열린 turn이나 미룬 수정의 지금 attempt 세션만, harness 가리지 않음, 저장소 색인 조회 뒤 끝 페이지만, 끝 페이지에 없으면 ID 없는 요청 하나, 바뀌면 스트림, 읽기 실패는 앞의 것 유지, 요약은 CL-116과 같은 한 줄 200자). CL-137은 승인 전 재계획에서 질문에 답하면 Run도 그 요청 개정으로(b64: `ProposePlanCmd.RequestReason`이 `RequestRevised`와 `PlanProposed`를 한 명령으로 남김, 거부는 사실 전, 승인된 Run에는 거부, 서비스는 답으로 개정이 오른 승인 전 재계획에만 붙임). CL-136은 계획 에이전트가 실행 중 Run의 새 계획 버전을 만듦(b63: 승인된 Run의 `runId`로 계획 요청 → `DraftPlan` 이행 모드 → `ProposePlan` 이행 제안, Run의 기준·설정·한도를 덮어씀, 통합 결과의 tip을 읽음, brief의 "The run already works", 답은 의견으로·개정 그대로·초안 ID에 회차, 화면의 요청 칸). CL-135는 통합 검증 중에 태스크가 나아감과 F21과 작업 트리 경합(검증이 백그라운드로 돌면 Step은 `advanceTasks`만, 통합·라우팅·다시 열기·예약·최종화는 결과를 기다림, host 용량을 기다리는 검증은 그대로 멈춤, `FinalPackageBuilt`가 `ApplyFailed`를 지움, 검증 폴더 만들기와 빈 Run 폴더 지우기를 한 잠금 아래에서, `gitx`가 저장소마다 작업 트리 명령을 하나씩·밖의 git과 겹쳐 죽으면 다시, AO 세션 어댑터의 `Spawn`·`Kill`도 그 잠금 안에서: patch b62). CL-134는 한 Run 안의 검증 병렬(b61: 엔진 옵션 `Deps.RunValidations`, 기본 하나·음수는 상한 없음, 검증마다 자기 pool 트리 `<Run>+n`(`+`는 Run ID에 쓸 수 없는 문자), 기준선은 다음 profile로 감, AO는 host `max_validations`를 그대로, 리뷰는 그대로 하나, 활동에 profile). CL-133은 계획 요청과 host 대기의 변화를 스트림에, 계획 요청의 질문 알림(b60: 대기는 엔진 hook `Deps.WaitsChanged`로 생김·끝·이유 바뀜만 알리고 상세만 바뀐 것은 알리지 않음, 허브 항목에 종류 `run`·`plan`, 이벤트 `managed_run_plan`, 알림 ID에 요청 개정, 사이드바의 수에 질문을 기다리는 요청). CL-132는 관리 실행 변경 스트림(b59: 신호만, `change_log` 대신 서비스 안의 허브, 사실 기록과 검증·리뷰의 시작·끝, Run마다 합침, 원격은 허가된 프로젝트만, 재생 없음, 주기 조회는 그대로). CL-131은 화면의 "검증 중"·"리뷰 중" 표시(b58: 엔진 `Activities`는 관찰이지 사실이 아님, 끝나서 기록을 기다리는 것과 멈추는 중인 것은 빼고, 목록에는 종류만, 태스크 줄 표시는 도는 것에만). CL-130은 백그라운드 리뷰(b57: `Deps.AsyncReviews`, 리뷰어 호출만 Step 밖, 준비와 기록은 잠금 안, 한 Run에 하나, 검증 장부에 함께, 작업 트리는 지운 뒤 장부에서 뺌, AO daemon은 켬). CL-129는 흔들리는 host 대기 시험 고침(b56: 시험만, 제품의 대기 지우기는 그대로). CL-128은 다음 목표(사용자: 수치 없이 기능 공백 계속)와 그 첫 항목인 백그라운드 검증(`Deps.AsyncChecks`: 기본 끔, AO daemon은 켬, 한 Run에 하나, 순서는 그대로, 결과는 메모리에만, 필요 없어진 검증은 멈춤, 리뷰는 그대로 동기). CL-127은 다음 목표와 V3 처리(사용자: 목표는 실패 0 전체 회귀, V3는 보안 설정을 그대로 두고 회귀를 다시 돌려 확인. 새 스크립트는 b36에 단계를 더한 것, 프런트는 관리 실행 화면 쪽 5개 파일만, 엔진은 AO 사본에서). CL-126은 도중에 죽은 검증이 남긴 작업 트리 정리(일회용 작업 트리·임시 폴더를 Run별 폴더에, 도는 검증의 것은 남은 것이 아님, `cleanup_run`은 보고·기록하고 다음 검증 직전의 삭제는 기록 없이, 죽은 검증의 로그는 남김, 옛 자리의 것은 찾지 않음). CL-125는 Windows에서 검사의 취소가 job 등록을 기다리게 한 것(검사마다 채널 하나, 기다림에 상한 없음, `PrepareTree`만 쓰는 리뷰 CLI 쪽은 그대로 `taskkill`, 시간 상한을 프로세스 생성 전부터 재는 것과 생성·job 등록 사이의 틈은 그대로). CL-124는 시간 초과 시험을 CPU 포화에서 다시 본 것(원인은 프로세스 생성 지연, "제때"는 손자가 있던 회차에서만, 상한 단계 100초까지, 제품의 job 경합은 고치지 않고 올림). CL-123은 `validate`의 시간 초과 시험 고침(손자가 없던 시간 초과는 판정하지 않고 상한을 늘려 다시, 제때 멈춤은 검사의 `DurationMS`로). CL-122는 리뷰어에게 Run의 지침 전달(b54: 글은 지시문의 독립 절, JSON에는 digest만, 순서는 brief → 지침 → 판정 규칙 → 출력 형식, 문서와 brief가 어긋나면 brief, 이의 재검토에서는 새 finding 없음). CL-121은 최종 패키지에 지침 스냅숏의 digest(b53: 필드 하나, 패키지 digest에 포함, 지침 없으면 필드 없음, drift는 넣지 않음). CL-120은 문서 정리(`managedrun/README.md`를 지금 상태로, "B13" 겹침 메모 지움: 코드 변경 없음). CL-119는 끝난 Run의 attempt 브랜치와 검증용 작업 트리 정리(b52: 새 명령 없이 `cleanup_run`이 함께, 자기 커밋이 없는 브랜치만 지우고 나머지는 남기거나 `preserve`로 ref에 옮김). CL-118은 세션 없는 결정의 알림(b51: AO의 알림 표에 세션 없는 종류를 더하지 않고 Run 목록의 `decisions`로 알린다 — 사이드바의 수와 OS 알림). CL-117은 지침 재고정(b50: 일이 있는 태스크 전부를 새 스냅숏으로 다시, 재고정의 사실이 같은 계획으로의 승인된 이행, 원격 불가, 계획 에이전트 brief에 지침). CL-116은 F15의 나머지(b49: worker가 sandbox 밖에서 허용받은 것을 `UnmanagedObserved`의 새 종류로 남김). CL-113은 F23 고침(계획 조회를 계획 digest에 묶음), CL-114는 새 버전을 승인이 이름 대는 digest의 문서로 보이는 것(b47). CL-115는 화면 나머지(b48: 거두기는 서비스가 원장의 효력 계획을 다시 제안, 정리 기록은 Run 상세에). CL-111은 IDE 형태 GUI의 착수 시점 검토 의견이고, 사용자가 12-01에 "11차 실측 준비"를 골랐다(CL-112). CL-112~CL-115의 사용자 결정 칸(1절)은 문서 끝이 아니라 2절 앞이다: 새 결정도 거기에 넣는다.
- `../review_docs/AO_Evidence_Verification_Typed_Evaluator_Detailed_Design_v1_1.md` — 근거 기반 결정·검증 확장 설계(P0 밖의 별도 트랙. 구현된 것은 평가기 어댑터 `managedrun/semeval`과 평가 세트 `managedrun/semeval/evalset`뿐이다). 부록 F가 `managedrun` 대응표다. v1.0(Jev 기준 원본)은 같은 폴더에 그대로 둔다. Jev는 유료 API라서 뺐고(CL-105), 의미 평가기는 구독 CLI(기본) + 이 PC의 Ollama가 돌리는 Nimble 9B(선택, 확률 분포)다(CL-106). 2026-11-29에 이 PC에 Ollama 0.40.19와 `nimble:9b-q4_K_M`을 설치해 실측했다(설계 1.1.2, 지금 설계는 1.1.4)(CL-107: confidence 식이 문서와 다름, 토큰 계산, 시간 한도). 원시 결과는 `../review_docs/measurements/ollama_nimble_q4_2026-11-29/`. 같은 날 로컬 backend 어댑터를 `managedrun/semeval`에 만들었다(CL-108, 설계 1.1.3, 6.48): 가짜 서버 시험 통과, 이 PC의 실제 호출 확인(`go test ./semeval/`, 실제 호출은 `AO_SEMEVAL_LIVE=1`). 엔진·AO와는 연결하지 않았고 AO 사본에 복사하지 않았다(다음 `robocopy /MIR` 때 함께 간다). 2026-11-30에 `cli` backend(Claude Code CLI, 구독 로그인, 도구 꺼짐, 출력 schema 강제)를 같은 패키지에 만들었다(CL-109, 설계 1.1.4, 6.49): 가짜 프로세스 시험 통과, 실제 호출은 `AO_SEMEVAL_LIVE_CLI=1`(구독 사용량을 씀). 승인한 CLI 버전은 2.1.138이며 CLI가 바뀌면 격리 확인(설계 10.10)을 다시 하고 `approved_cli_version`을 고친다. 평가 세트 v0 64건과 채점 도구는 `managedrun/semeval/evalset`에 있다(CL-110, 6.50): 개발 분할 32건에서 로컬 28/32, `cli` 32/32. 라벨은 작성자가 정했고 사용자 검토가 없다. 로컬 모델은 근거 안의 유도 문구를 4건 중 3건 따랐다. 세트 실행은 `AO_SEMEVAL_EVALSET=local|cli`. 번역·캐시·예산·기록 저장·Codex는 없다. Ollama 앱은 이 세션의 셸에서 직접 띄우면 서버가 안 올라온다: 탐색기로 시작 바로가기를 열거나 `ollama serve`를 쓴다. 근거 조사는 같은 폴더의 `AO_Jev_Free_Alternatives_Research_2026-11-28.md`.
- 단계 설계: `at45_plan_migration_design.md`(계획 이행), `b15_session_port_design.md`, `b16_daemon_api_design.md`, `b17_host_capacity_design.md`, `b18_plan_agent_design.md`, `b19_cleanup_design.md`, `b10_ui_design.md`, `b11_remote_contract_design.md`, `f12_worker_read_isolation.md`, `f14_escalation_review.md`.
- 원 설계 초안: `reference/agent_orchestrator_design_draft_v0_2.md` (백로그 §18, P0 완료 정의 §20.1, 재구성 §8.5, 기준 동기화 §8.6).
- 요구·분해: `requirements.md`, `if_list.md`, `uf.md`, `uf_if_coverage_review.md`.
- 제안(사용자 결정 전, 12-14에 클라우드 세션이 씀): `../review_docs/OPCT_MultiAgent_Analysis_2026-12-11.md`(OPCT 멀티 에이전트 앱 분석과 AgentO에 가져올 것, AO-DEV-003), `b14_second_brain_design.md`(0.2.1: Markdown 지식 폴더와 지식 그래프), `b14_graph_view_design.md`(0.1.1: 지식 그래프 뷰. 정해진 것은 "앱 안 편집기는 V2에" 하나), `mockups/b14_graph_view_mockup.html`(샘플 데이터로 도는 화면 목업). 채택하면 결정은 CL-129부터, 시험은 AT97부터.
- 제안(사용자 결정 전, 12-15): 메모리와 요청을 세 기능으로 나눔(제2의 뇌 / Run 안 작업 기억 = 원장 / 요청 채널). `b14_knowledge_access_design.md`(0.2.0: 소유자 세션이 MCP로 지식 폴더를 읽고 후보를 냄), `b20_request_channel_design.md`(0.1.0, 번호 가칭: 요청 채널과 다른 provider로의 위임. 새 자식 생성과 자기 자식에게만 후속, 깊이 1, 비동기, 계획 지정·재량 허용량), `../review_docs/three_structures_review_2026-12-15.md`(독립 검증·범용 오케스트레이션·개인 대시보드 세 구조 검토. 7절 프리셋: D-6 결정 = 기본 + 독립 검증 두 개. 8절 다중 PC pull 구조: D-2(C-05 개정 동의)·D-9(본인 PC만) 결정. 나머지 결정 대기), `b21_multi_pc_design.md`(0.2.0, 번호 가칭: 어느 PC든 서버. D-10 N1부터·D-11 프로젝트 home·D-12 수동 인수와 인수 순위·D-13 허용 서버 fleet 전체 결정, 수동 인계와 세대, fleet 상호 TLS, 노드가 자원 판정. 먼저 할 일은 검증 profile digest의 PC 독립화(N0)). CL-129는 이미 쓰였으니 채택 때 번호를 다시 잡는다.

## 3. 항목별 상태 (2026-11-28, 가중 · 진척 · 남은 것)

| 항목 | 가중 | % | 남은 것 |
|---|---|---|---|
| B00 조사 | 1 | 100 | — |
| B01 사실·도출 | 2 | 95 | CDC trigger(`session_updated`) |
| B02 규칙·계획 스키마 | 2 | 96 | 재고정과 패키지의 지침 digest의 실제 Run 확인, 태스크별 근거 의존 stale, 실제 리뷰어가 지침 위반을 잡는지 확인 |
| 계획 에이전트(B18) | 2 | 93 | 질문·재계획의 실제 CLI 확인, 화면에서 보낸 계획 요청의 실제 실행 |
| B03 승인·명령 경계 | 1 | 95 | 기기별 주체(P1) |
| B04 dispatcher·예산 | 2 | 92 | 자원 상한 측정(AT66), 대기열 차례의 실측 |
| B05 worktree·통합 | 2 | 99 | 재구성의 충돌·검증 실패 경로 실측, 교체·재구성 충돌의 worker 해결, §8.6 선택적 기준 동기화 |
| B06 검증 runner | 2 | 98 | 실제 Run에서의 백그라운드 검증·리뷰와 후보 검증 병렬의 확인(구독 사용), host 용량을 기다리는 통합 검증 동안의 진행, 긴 경로·LFS(AT77) |
| B07 리뷰 | 2 | 95 | 실제 리뷰어 오류에서 재리뷰, 통합 리뷰 실측 |
| B08 적용 | 2 | 97 | 적용 도중 daemon 정지 실측, 화면의 A3 승인 길 |
| B09 라우터·복구·정리 | 3 | 98 | 실제 계획 에이전트로 만드는 새 버전(구독 사용), 승인할 수 없는 새 버전·승인 거부의 실측, worker 작업 중 daemon 재시작 실측, 실제 한도 인계, AT75, 남은 충돌 표시 수리의 실측, 검증 로그의 보존 기간, 검증 도중 daemon 정지의 실측 |
| B10 UI | 3 | 98 | Electron 앱 실행, 거두기 버튼의 실제 daemon 확인(구독 사용. b48의 나머지는 6.58에서 봄), 화면에서 요청한 새 버전의 실측(구독 사용), 실패 검증·지적 있는 Run 표시. 화면 승인으로 Run을 끝까지 보내는 실측은 11차에서 끝남 |
| B11 원격 계약 | 2 | 86 | 다른 기기 실접속, AO 기존 원격 경로의 관리 세션 범위 검사, artifact 원격 다운로드 |
| B12 수용·패키징 | 2 | 78 | 전체 회귀의 반복 확인(실패 0은 12-11에 한 번: 6.70. 12-14 새 PC에서 51/52, 흔들리는 서비스 시험 1건: 6.72), Claude worker(ACP), 한도·회전 실측, host 대기·계획 질문 실측, Electron 포장, updater·데이터 분리(AT35) |
| B15 실행 경계 | 2 | 93 | 관리 밖 세션 실경고, 다른 provider 상승 차단(그 worker가 허용받은 것은 b49부터 Run에 남는다: Codex가 아닌 worker로의 실측은 아직), 사용자 프로필 자격 증명 파일 격리 |
| B16 API·알림 | 1 | 96 | 계획 요청·host 대기 변화의 스트림, AO 알림 창의 이력에는 없음, 실제 앱에서 알림 확인 |
| B17 host 게이트 | 1 | 99 | 실제 Run의 host 대기 |

## 4. 다음 개발 방향 (권장 순서)

진척 숫자를 가장 많이 올리는 것은 "실측"(사용자 승인 필요)이고, 승인 없이 할 수 있는 것은 "기능 공백"이다. 둘을 섞어 진행한다.

### A. 사용자 결정이 먼저 필요한 것 (세션 시작 시 물어볼 것)
1. ~~다음 목표 설정~~: 12-10 사용자 결정 "실패 0 전체 회귀"(CL-127). 12-11에 이뤘다(6.70). 그 다음 목표는 12-11 사용자 결정 **"기능 공백 계속"**(수치 목표 없음, CL-128): 4절 B를 위에서부터 이어 간다.
2. ~~V3 백신 결정~~: 12-10 사용자 결정 "보안 설정은 그대로 두고 회귀를 다시 돌려 확인"(CL-127). 12-11의 전체 회귀(약 60분)에서 AO 사본의 `engine.test.exe`는 막히지 않았다(6.70). 11-19의 두 번(6.19, 6.35: "Access is denied")이 다시 나오면 그때의 기록으로 다시 묻는다. 그때의 선택지: 엔진 시험을 원본 폴더에서 돌리기 / 사용자가 V3 예외 등록 / 사용자가 V3 차단 기록 확인. **AV 설정은 절대 직접 바꾸지 않는다.**
3. ~~12차 실측(화면)~~: 끝남(12-01, 6.56, runbook 22절). 11차 뒤에 고친 화면 세 가지를 실제 daemon에서 봤다(b46의 이행 뒤 경우, b47의 새 버전 정의, b47의 남긴 작업 트리 이유: 11차처럼 `nine` → `nine-v2` 이행과 정리까지 가면 셋 다 나온다). 화면 나머지(새 버전의 정의 보기, 정리에서 남긴 작업 트리의 이유)는 b47에서 만들었다(6.55). F23(b46, 6.53)은 승인 전 재계획(6.54)과 이행 뒤(6.56) 두 경우 모두 실제 daemon에서 봤다. 11차 실측은 끝났다(6.52). 다음 실측의 후보는 아래다(9~11차에서 안 본 것 포함). 화면 실측이면 origin 허용 → 화면의 승인마다 사용자에게 묻는다:
   - b48 화면의 실제 확인: 정리 기록·진행 표시·다시 보일 때 읽기는 12-02에 봤다(6.58, 12차 데이터의 원장에 정리 한 건 seq 67이 더해졌다). 남은 것은 거두기 버튼: 새 버전이 제안된 승인된 Run이 필요하다(계획 승인 = 구독 사용). 다음 화면 실측에서 제안 → 거두기 → 다시 제안 → 승인 순서로 함께 본다.
   - worker의 Codex 세션(6.58): 실측 worker의 세션 25개(11-28에 11, 12-01에 14)가 사용자의 `~/.codex`에 쌓여 Codex 대화 목록에 나온다. 사용자 결정 "보관하기"로 12-02에 25개를 `codex archive <id>`로 보관했다(`~/.codex/archived_sessions`, `codex unarchive <id>`로 되돌림. 영구 삭제 `codex delete`는 하지 않았다). 다음 실측의 worker 세션은 다시 쌓인다: 실측 뒤 같은 방법으로 보관할지 묻는다(시작한 쪽이 `agent-orchestrator`이고 작업 폴더가 `.ao-e2e` 아래인 것만). 같은 폴더의 다른 32개는 사용자의 세션이다(손대지 않는다).
   - 대상 이동 뒤 재구성(b43)을 실제 daemon에서: 계획 승인 → 적용 대기 중 sample main에 소유자 commit → approve-apply 거부 → 자동 재구성 → 새 패키지 → 재승인 적용.
   - 화면(UI)에서 승인 버튼으로 Run 진행 (개발 서버 origin을 시험 daemon에 허용해야 함 → **매번 사용자 승인**, 11-19 승인은 1회용이었음).
   - 관리 밖 세션 경고(AT49 나머지), F13 재발 여부(`ao report` 없음), host 대기.
   - 계획 이행의 안전 지점 대기: 영향 태스크의 turn이 열린 채로 `approve-migration`(9차는 승인 때 열린 turn이 없었다). 화면에서 이행 승인. **approve-migration도 구독 사용을 늘리므로 매번 묻는다.**
   - 재구성의 충돌 경로(소유자 commit이 Run 결과와 같은 파일을 고침).
   - ~~통합 충돌 해결(CL-104)~~: 10차(11-28, 6.47)에서 확인. Codex가 한 turn에 풀었다. 남은 충돌 표시 수리 경로는 실측에서 일어나지 않았다.
4. Claude worker(ACP 런타임 다운로드 필요) 실측 여부.

### B. 승인 없이 진행 가능한 기능 공백 (우선순위 순)
1. ~~B09 계획 이행 AT45~~ — 11-28 끝남(b44, 6.43, 9차 6.44). 후속: F19·F20은 11-28 고침(CL-103, 6.45, 실측 미확인), ~~F21(재구성 뒤 대기 사유 표시)~~(12-16 고침: CL-135, 6.79, 시험 근거), 화면의 이행 미리보기 표시(B10), ~~계획 에이전트가 실행 중 Run의 이행안을 만드는 경로~~(12-16 끝남: b63, CL-136, 6.80, 실제 에이전트로는 아직), ~~승인 전 재계획에서 답이 요청 개정을 올려 새 계획을 승인할 수 없는 문제~~(12-16 고침: b64, CL-137, 6.81).
2. ~~B05/B09 통합 충돌 해결 worker~~ — 11-28 끝남(CL-104, 6.46, 실측 미확인): 처음 통합(append)의 충돌만 새 attempt로 푼다. 후속: 재작업 항목의 교체 충돌(항목이 원래 자리로 돌아가 뒤 항목과 충돌)과 대상 이동 뒤 재구성 충돌은 아직 보류·안내만.
3. ~~B15 F15~~ — 12-02 끝남(b49, CL-116, 6.59, 실측 미확인): 묶이지 않은 harness의 worker 세션과 그 승인 요청·답을 Run의 메모와 최종 패키지에 남긴다. 후속: 다른 harness의 상승 차단 자체, ~~답을 기다리는 요청의 표시~~(12-16 고침: b65, CL-138, 6.82, 시험 근거). 다른 드라이버가 상승 차단을 넣으면 AO 서비스의 `ConfinedHarness`를 함께 고친다.
4. ~~B02 지침 재고정·영향 계산(AT08), 계획 에이전트 brief에 지침~~ — 12-07 끝남(b50, CL-117, 6.60, 실측 미확인). 후속: ~~최종 패키지에 지침 digest~~(12-08 끝남: b53, CL-121, 6.64), ~~리뷰어에게 지침 전달~~(12-08 끝남: b54, CL-122, 6.65, 실제 리뷰어로는 미확인), 태스크별 의존 그래프(지금은 일이 있는 태스크 전부를 다시 한다).
5. ~~B16 계획 승인 대기 알림~~ — 12-08 끝남(b51, CL-118, 6.61: 세션 없는 종류를 AO 표에 넣지 않고 목록의 `decisions` + 사이드바의 수 + OS 알림). 후속: ~~관리 실행 SSE~~(12-15 끝남: b59, CL-132, 6.76, 실제 daemon의 신호까지), ~~계획 요청과 host 대기의 변화를 스트림에~~·~~계획 요청의 질문 알림~~(12-15 끝남: b60, CL-133, 6.77), 실제 앱에서 알림 확인, 실제 계획 에이전트의 질문으로 알림 확인(구독 사용).
6. ~~B09 검증용 worktree·attempt 브랜치 정리~~ — 12-08 끝남(b52, CL-119, 6.62: `cleanup_run`이 함께 정리, 실제 daemon에서 12차 Run의 브랜치 5개와 검증용 작업 트리를 지움). 후속: ~~도중에 죽은 검증의 일회용 작업 트리~~(12-10 끝남: CL-126, 6.69, 실제 daemon의 정리 명령까지. 검증 도중에 daemon을 죽여 보는 실측은 아직), 검증 로그의 보존 기간, 자기 커밋이 있는 브랜치의 `kept`·`preserve` 실측.
7. ~~문서 정리(진척 미반영)~~ — 12-08 끝남(CL-120, 6.63: `managedrun/README.md`를 지금 상태로 — 4절 검증 상태와 머리말·2·3·6·7절의 낡은 문장. AT08·AT56 담당 "B13" 겹침은 이미 남아 있지 않아 메모만 지움). 후속: Linux·race·`GOOS=darwin` vet 재실행, README 7절 나머지 행의 코드 대조, `uf_if_coverage_review.md`·`if_decomposition.md`를 지금 코드와 맞추기.
8. ~~B06 비동기 검증~~ — 12-11 끝남(b55, CL-128, 6.71: `Deps.AsyncChecks`, AO daemon은 켬. 실제 daemon에서 기준선 검증 중의 취소까지). 후속: ~~리뷰 CLI의 비동기~~(12-15 끝남: b57, CL-130, 6.74. 시험 근거만, 실제 리뷰어로는 아직), ~~한 Run 안의 검증 병렬~~(12-16 끝남: b61, CL-134, 6.78, 실제 daemon의 두 기준선까지), ~~통합 검증 중에 태스크가 나아가는 것~~(12-16 끝남: CL-135, 6.79), ~~host 용량을 기다리는 통합 검증 동안의 진행~~(12-16 끝남: CL-139, 6.83, 시험 근거. 이유에 따라 덜 막기는 남음), 한 Run 안의 리뷰 병렬, ~~화면의 "검증 중"·"리뷰 중" 표시~~(12-15 끝남: b58, CL-131, 6.75, 실제 daemon의 기준선까지), ~~회귀 스크립트에 `MANAGEDRUN_ASYNC_CHECKS=1` 엔진 단계~~(12-15: `b57_verify_windows.cmd`), worker가 도는 실제 Run에서의 확인(검증·리뷰 모두, 구독 사용).

## 5. 작업 절차 (새 패치 하나를 만드는 법)

1. 엔진 변경은 `agentO\managedrun`(원본)에서 하고 시험한다.
2. `robocopy <agentO>\managedrun <AO>\managedrun /MIR`로 AO 사본에 맞춘다.
3. AO 쪽 변경은 `upstream\agent-orchestrator`에서 하고, 바뀐 파일을 **명시적 목록으로** 임시 worktree에 복사 → commit `b47: ...` → 직전 commit 대비 diff를 `git diff HEAD~1 HEAD --output=upstream/patches/b47_managedrun_<이름>.patch`로 저장(PowerShell 5.1 `Set-Content`에는 utf8NoBOM이 없다). 다음 번호는 b67. **줄바꿈**: AO 체크아웃의 번역 파일(`frontend/src/renderer/i18n/*.json`)은 CRLF이고 임시 worktree는 LF다. 그대로 복사하면 파일 전체가 바뀐 것으로 나오므로 worktree HEAD의 줄바꿈에 맞춰 복사한다(b47에서 겪음, `git diff --stat`으로 확인). API를 바꾸면 AO 루트의 `npm run api:spec` 뒤 `npm --prefix frontend run api:ts`(루트의 `api:ts`는 이 PC에서 실행 파일을 못 찾는다). (`git status`는 untracked `service/managedrun` 디렉터리를 한 줄로 보여 주므로 status 기반 루프는 파일을 놓친다.)
4. `package_check.sh e16e6f002 <worktree HEAD>`로 patch 56개 재구성 해시 일치 확인(Git Bash, 백그라운드로, 12-01에 약 10분).
5. ao.exe 재빌드: AO `backend`에서 `GOTOOLCHAIN=auto go build -o <agentO>\b12\bin\ao.exe ./cmd/ao`. 프런트는 `frontend`에서 typecheck + 해당 vitest.
6. 결정은 `clarification_log.md`(CL-120~), 시험·실측은 `evaluation_plan.md` 6.63~, 진척 바뀌면 `progress.md` 표·합계·마일스톤·이력.

## 6. 함정 모음 (반드시 지킬 것)

- **승인 경계**: approve-plan(구독 사용량 시작)과 approve-apply(대상 브랜치 변경)는 매번 사용자에게 묻는다. 원격 push·외부 게시·방화벽 변경 금지.
- 적용 경로를 사용자에게 말하기 전에 **코드를 확인**한다(F18: A3로 될 거라 잘못 안내한 적 있음).
- 시험 daemon은 PowerShell 도구에서 띄우면 세션과 함께 죽는다 → 세션 시작 시 `b12.ps1 status`로 확인하고 필요하면 `start`.
- daemon이 도는 중에 `b12.ps1 setup` 금지. `b12.ps1 stop`을 `2>&1`과 함께 부르지 말 것(중단되어 daemon이 남음). 파이프로 묶인 백그라운드 루프가 남아 있으면 daemon 건드리기 전에 정리(대기 중이던 `cancel`이 발사된 적 있음).
- 회귀 스크립트가 도는 동안 AO·모듈 소스 수정 금지(중간 수정으로 한 번 망침). 죽일 때 `taskkill /PID <cmd pid> /T /F`.
- 엔진 시험은 도구 10분 제한 때문에 나눠 돌린다(다른 무거운 작업 없이): 비엔진 패키지 / `go test ./engine/ -skip '^TestE2E'`(~185s) / `-run '^TestE2E[A-M]'`(~390s) / `-run '^TestE2E[N-R]'`(~500s) / `-run '^TestE2E[S-Z]'`(~230s). 11-28 이 PC에서는 11-20의 약 2배가 걸렸다: N–Z를 한 번에 돌리면 go test 기본 10분 제한에 걸린다. 긴 묶음은 `-timeout 40m`과 백그라운드로.
- 엔진 시험은 두 방식이 있다(CL-128, CL-130): 기본은 Step 안의 검증·리뷰, `MANAGEDRUN_ASYNC_CHECKS=1`이면 패키지의 모든 시험이 백그라운드 검증·리뷰로 돈다(daemon의 방식). 12-11에 전체가 각각 989초·899초. 시험에서 Step을 직접 돌릴 때는 `w.c.Step`이 아니라 도우미 `w.step`을, 끝 상태는 `w.settle`(`RunUntilSettled`)을 쓴다: 안 그러면 백그라운드 방식에서 검증을 기다리지 않고 지나간다.
- K:는 exFAT: 심볼릭 링크 없음(npm은 `npm ci --install-links`, `packages\product-ui`는 별도 `npm ci`), git 소유권 문제(`safe.directory`), ACL 보호 불가. AO 데이터는 그래서 C:에 둔다.
- 임시 worktree는 `-c core.autocrlf=false`로 만든다(LF patch).
- bash heredoc은 `\\`를 `\`로 접는다 → 백슬래시 든 Go/py/.cmd는 Write/Edit 도구로 쓴다(Python 생성 시 raw string).
- 사용자 전역 git ignore가 `.claude/settings.local.json`을 무시 → 시험은 XDG_CONFIG_HOME/HOME 격리.
- 알려진 무관 실패: AO `codexappserver` 52개(POSIX 경로), `httpd/controllers` 4개, `internal/daemon`의 `TestStabilizeWorkingDirectoryChdirsToDataDir` 1개(12-16에 처음 적음: Windows에서 작업 폴더인 임시 폴더를 지우지 못함, 6.82), 프런트 vitest 173/9586(12-01, 30개 파일: mac 패키징 스크립트·main 프로세스·chat·결제. 11-19에는 189/9555. 심볼릭·mac 경로·한국어 로캘), 가끔 흔들리는 `TestACPReplayProjectsExactlyOnceAcrossDaemonRestarts`, `TestSend_NoEnterNudgeAfterTheOperatorTypes`, `TestSpawn_UnconfirmedNativeModelPreventsTask`. 우리 쪽 시험 가운데 AO 서비스의 `TestServiceWaitsForHostMemory`가 부하에서 드물게 실패했다(12-14 새 PC에서 48회에 1회, 6.72: fixture 주기 20ms, host 게이트가 40ms 안에 다시 묻지 않은 대기를 지운다). 같은 날 b56에서 고쳤다(CL-129, 6.73: host 상태를 대기가 보일 때까지 다시 읽는다. 같은 꼴의 `TestHostWorkerLimitAcrossProjects`도). `validate`의 `TestRunTimeoutKillsProcess`는 12-08에 고쳤다(CL-123, 6.66: 전체 실행에서 "grandchild pid missing"으로 흔들리던 것. 시험이 1초 안에 도우미가 손자까지 띄우기를 기대했고, 도우미 하나를 띄우는 데 평소 0.37초·CPU 포화 때 1.7초가 걸린다). 12-09에 CPU 포화에서 다시 봤다(CL-124, 6.67): 남은 실패는 프로세스 생성(`Start`)이 10초 넘게 걸릴 때 Windows의 취소가 job 등록보다 먼저 와 `taskkill`로 돌아가는 경우다(포화 100회에 1회, "a timeout of N s stopped the running check after …"). 제품의 경합이고 12-10에 고쳤다(CL-125, 6.68: 취소가 job 등록을 기다린다. 포화에서 다시 재지는 않았으므로 이 실패가 없어진 것을 본 것은 아니다). 시험 로그의 "timeout of N s: the check ran … ms, … output …" 줄에 회차마다 걸린 시간과 도우미가 어디까지 갔는지 나온다. 포화가 아주 길면 60초 상한인 다른 `validate` 시험도 시간 초과로 실패할 수 있다(프로세스 하나를 만드는 데 1분 이상).
- 격리(F12/F14): b12 setup이 `C:\Users\user\.ao-e2e\data`·`owner`에 CodexSandboxUsers 읽기 거부 ACL을 건다(목록 권한은 조상에 허용). `isolation-check`로 확인. Codex worker는 approval=never + workspace-write로 고정(f14 patch).
- 사용자 프로필의 `~/.codex/auth.json`, `~/.claude/.credentials.json` 거부는 아직 사용자 결정 미정.
- 보이지 않는 Browser 창으로 화면을 다룰 때(6.57): 마지막으로 건드린 30초쯤 뒤 문서가 `hidden`이 되어 화면의 주기 조회가 멈춘다(b48부터는 다시 건드리는 순간 읽는다). 프레임을 거의 그리지 않아 닫힌 대화상자의 덮개가 1초 넘게 남아 다음 클릭을 받는다: 대화상자를 닫은 뒤 다음 버튼을 누르기 전에 화면 캡처를 한 번 한다. 개발 서버가 떠 있는 동안 프런트 소스를 고치면 페이지가 다시 읽혀 심어 둔 관찰 기록이 사라진다.

## 7. 새 세션 시작 체크리스트

0. 다른 PC에서 처음이면 9절부터.
1. 이 문서 → `rd/progress.md` 2·3절 → 해야 할 일 관련 설계 문서만 읽는다.
2. `Test-Path $env:TEMP\ao-pkg-check-20261214-164315` (새 PC의 이름, 9.6. 없으면 `KEEP=1 package_check.sh`로 다시 만든다: 9.3의 8번).
3. `b12\b12.ps1 status` (daemon 상태). 실측 예정이면 `.ao-e2e`를 먼저 보관.
4. 사용자에게 4.A의 결정 사항 중 필요한 것을 묻고, 4.B에서 다음 작업을 고른다.

## 8. 진척 블록 (현재)

```text
진척 (설계 P0 대비, rd/progress.md 2026-12-16)
P0 전체   [███████████████████░]  95%  (그대로, 94.50%)
수용 시험 [█████████████████░░░]  85%  통과 73 · 부분 17 · 후속 4 · AO 2
이번 변경: 진척 값 그대로 (통합 검증이 host 용량을 기다리는 동안에도 태스크가 나아감 CL-139: B06 후속, 엔진만)
다음 우선: 4절 B의 남은 공백 가운데 승인 없이 할 수 있는 것(문서 후속: race·`GOOS=darwin` vet 재실행과 README 7절 대조) → 사용자 결정·설계가 먼저인 것(한 Run 안의 리뷰 병렬: CL-130이 구독 CLI가 한 Run에서 여럿 뜨지 않게 하나로 둠, 태스크별 지침 의존: CL-117의 D18을 바꿈, 재작업 교체 충돌의 worker 해결: CL-104의 이유로 따로 설계) → 회귀의 기준 commit 단계에서 흔들리는 AO 원본 시험 처리(6.74, 사용자 결정) → 사용자 결정·허락이 필요한 것(실제 계획 에이전트로 새 계획 버전과 그 이행 승인, worker·리뷰어가 도는 실제 Run으로 백그라운드 검증·리뷰·후보 검증 병렬과 화면 표시·스트림 확인, F21의 실제 확인, 실제 계획 에이전트의 질문 알림, 다음 화면 실측에 거두기·재고정 버튼·사이드바의 수·정리 결과의 새 줄 포함) → 4절 B의 후속(CL-125를 CPU 포화에서 다시 재기: 허락을 받아서, 실제 리뷰어로 지침 위반 확인: 구독 사용, 검증 로그의 보존 기간: 사용자 결정)
```

## 9. 새 PC 준비 체크리스트 (2026-12-14)

GitHub의 main(`https://github.com/mrjoohk/agentO`)만 받아 다른 PC에서 이어 갈 때의 순서다. 12-14에 클라우드 세션이 깨끗한 Linux 컨테이너에서 GitHub만으로 다시 만들어 봤다: patch 45개가 `e16e6f002`에 깨끗하게 적용되고 tree가 `3b492684…`, Linux·Windows 빌드 통과, managedrun 시험 410개(Linux), AO `service/managedrun` 51개·`httpd` 140개(Electron 전용 3개는 건너뜀), 프런트 typecheck와 vitest 288개 통과. Windows의 새 PC에서 아래 순서 전체를 돌려 본 적은 아직 없다.

### 9.1 main에 있는 것과 없는 것

| 구분 | 무엇 | 새 PC에서 |
|---|---|---|
| main에 있음 | `managedrun/`(엔진 모듈과 스크립트), `upstream/patches/`(56개), `rd/`, `review_docs/`, `b12/b12.ps1`·`templates`·`checks`·`guidance` | clone으로 온다 |
| 없음(다시 만든다) | `upstream/agent-orchestrator`(AO 작업본), `b12/bin/ao.exe` | 9.3의 2~4 |
| 없음(파일로 옮긴다) | `b12/sample`(실측 대상의 원본 저장소, commit 하나 `adc82b5`) | 이 PC에서 만든 bundle `b12-sample.bundle`(1,071바이트)을 옮겨 `git clone b12-sample.bundle b12/sample` |
| 없음(없어도 개발은 된다) | 실측 데이터 `%USERPROFILE%\.ao-e2e`와 보관본 `.ao-e2e.run*`·`.ao-e2e.f23-check`(10개), 회귀·검증 로그(`managedrun/scripts/*.log`, `b12/logs`), `upstream/ao-vendor`(B01 때의 준비물, 지금 빌드에는 쓰지 않는다) | 12차 원장 같은 증거가 필요하면 사용자가 압축해 직접 옮긴다. 요약은 `evaluation_plan.md` 6.x에 있다 |
| 없음(옮기지 않는다) | Claude·Codex 로그인 정보, F12의 ACL, Claude Code의 프로젝트 메모리 | 로그인은 새로 하고, ACL은 `b12.ps1 setup`이 다시 건다. 메모리가 없어도 이 문서가 시작점이다 |

### 9.2 도구 (괄호는 12-14 이 PC의 버전)

- Go(1.27.0. AO `backend/go.mod`가 1.27.1을 요구하므로 `GOTOOLCHAIN=auto`로 빌드한다. 모듈 자체는 `go 1.24`)
- Git for Windows와 Git Bash(2.53.0: `package_check.sh`와 patch 작업에 쓴다)
- Node와 npm(v24.14.0, 11.11.0: 화면 작업과 프런트 시험)
- Python과 pytest(3.14.3: 실측 대상의 검증 명령이 `python -m pytest`)
- Windows PowerShell 5.1(`b12.ps1`)
- Claude Code CLI(2.1.138), 로그인된 상태: 계획 에이전트와 리뷰어
- Codex CLI, 로그인된 상태: VS Code 확장 `openai.chatgpt-*`의 것을 쓰거나 `B12_CODEX_DIR`로 폴더를 가리킨다. Codex 설정에 `[windows] sandbox = "elevated"`가 있어야 한다. 그 sandbox를 한 번도 쓰지 않아 `CodexSandboxUsers` 그룹이 없으면 `b12.ps1 setup`이 격리(ACL)를 건너뛴다고만 알리고 지나간다(`b12.ps1`의 `Set-SandboxIsolation`): setup 뒤 `isolation-check`로 확인한다
- Ollama는 선택(의미 평가기의 로컬 어댑터 실제 호출 시험에만)

### 9.3 순서

1. `git clone -c core.autocrlf=false https://github.com/mrjoohk/agentO.git`. 아래의 `<agentO>`는 그 폴더다. Git for Windows의 기본(시스템 `core.autocrlf=true`)으로 받으면 LF 파일이 CRLF로 풀려 patch가 하나도 적용되지 않는다(9.6). 이미 받았으면 그 안에서 `git config core.autocrlf false` 뒤 `git rm -r --cached -q .`와 `git reset -q --hard HEAD`로 다시 쓴다(`git checkout-index -f`는 같다고 보는 파일을 다시 쓰지 않는다).
2. AO 작업본: `git clone -c core.autocrlf=false https://github.com/Untrivial-ai/agent-orchestrator.git <agentO>\upstream\agent-orchestrator` 뒤 그 안에서 `git checkout --detach e16e6f002`(v0.14.7).
3. patch 56개(b66까지)를 순서대로 적용한다(Git Bash, AO 작업본 안에서). 순서는 `managedrun/scripts/package_check.sh`의 `ORDER`와 같다: 번호 없는 7개(b01, b15a, b15b, b16, b12prep, f14, b17) 뒤 b18부터 이름순. 12-14에 이 PC의 임시 작업 트리에서 그대로 돌려 tree 해시가 맞는 것을 봤다.

   ```bash
   P=../patches
   ORDER="b01_managedrun_sqlite b15a_managedrun_session_port b15b_managedrun_rotation_prompter b16_managedrun_daemon_api b12prep_worker_permission_mode f14_managedrun_no_escalation b17_managedrun_host_capacity"
   ORDER="$ORDER $(ls $P | grep -E '^b(1[89]|[2-9][0-9])_' | sed 's/\.patch$//' | sort)"
   for p in $ORDER; do git -c core.autocrlf=false -c core.safecrlf=false apply --index "$P/$p.patch" || break; done
   git write-tree   # b66까지: 1e71e8a5af30aa55a5a6f59760f048ab9653793d (b65까지 108c73c4…, b64까지 21958281…, b63까지 82ce3ce5…, b62까지 40e9799f…, b61까지 b41a33da…, b60까지 433537fb…, b59까지 b6cb6390…, b58까지 cd88de88…, b57까지 06a27c30…, b56까지 f658a7f1…, b55까지 3b492684…)
   ```

   적용한 것은 커밋하지 않고 둔다(이 PC와 같은 모습: 1절의 "AO 체크아웃" 줄). 그 뒤 AO 작업본에서 `git reset`/`rm`/`checkout .`은 하지 않는다.
4. 모듈 사본과 빌드: `robocopy <agentO>\managedrun <agentO>\upstream\agent-orchestrator\managedrun /MIR /XF *.log`(종료 코드 1은 정상) 뒤 AO `backend`에서 `GOTOOLCHAIN=auto go build -o <agentO>\b12\bin\ao.exe ./cmd/ao`.
5. 확인: `<agentO>\managedrun`에서 `go vet ./...`와 `go test ./... -count=1 -timeout 60m`(이 PC에서 약 25분, `engine`이 대부분). daemon의 방식으로도 보려면 `MANAGEDRUN_ASYNC_CHECKS=1 go test ./engine/ -count=1 -timeout 60m`. 그 다음 Git Bash에서 `managedrun/scripts/package_check.sh`(기준 commit에서 다시 만들어 빌드·시험).
6. 화면 작업과 전체 회귀(`b54_verify_windows.cmd`의 프런트 단계) 때: AO `frontend`에서 `npm ci` 뒤 `packages\product-ui`에서도 `npm ci`, 그 다음 `frontend`에서 `npm run typecheck`. `product-ui`는 NTFS에서도 따로 설치해야 한다(junction으로 연결되지만 그 안의 `react`·`clsx` 등을 못 찾는다: 9.6). npm 12부터 git 의존성 받기가 기본으로 막혀 있어(`allow-git=none`) `frontend`의 `npm ci`는 `--allow-git=all`이 필요하다: lock의 git 의존성은 `@electron/node-gyp`(github.com/electron, 고정 commit) 하나다. 6절의 `npm ci --install-links`는 exFAT 드라이브(옛 PC의 K:)일 때의 일이다.
7. 실측 환경: `b12/sample`을 bundle에서 되살린 뒤(`git clone -c core.autocrlf=false <bundle> b12/sample`) `b12\b12.ps1 setup` → `start` → `status`. VS Code의 `openai.chatgpt-*` 확장이 없는 PC에서는 Codex 앱의 `%LOCALAPPDATA%\OpenAI\Codex\bin\<해시>`(codex.exe와 sandbox 도우미가 한 폴더에 있다)를 `$env:B12_CODEX_DIR`로 setup·start 때마다 준다. npm `@openai/codex`의 `vendor\...\bin`은 sandbox 도우미가 `codex-resources`에 따로 있어 맞지 않는다. 새 PC에는 `b12\logs\run-id.txt`가 없어 `status`는 "Run이 없다. 먼저 create."로 끝난다: daemon은 `Invoke-RestMethod http://127.0.0.1:3911/healthz`로 본다. setup이 `%USERPROFILE%\.ao-e2e`를 새로 만들고 sample을 그 안에 clone한다. 새 PC의 원장은 비어 있다(12차까지의 Run은 이 PC의 데이터에 있다).
8. patch를 새로 만들 때 쓰는 임시 작업 트리는 새 PC에 없다. `KEEP=1 managedrun/scripts/package_check.sh`가 patch마다 commit 하나인 작업 트리를 `%TEMP%\ao-pkg-check-<날짜>`에 남긴다: 그것을 5절의 임시 worktree로 쓴다. commit 해시는 PC마다 다르고 tree(b59까지 `b6cb6390…`)가 같다. 7절 2번의 이름 `ao-b18-base-005645`는 이 PC의 것이다.

### 9.4 문서의 경로와 고정값

- 문서의 `K:\01.workspace\AI_workspace\agentO`는 이 PC의 저장소 위치, `C:\Users\user`는 이 PC의 사용자 프로필이다. README·이 문서·runbook에 23곳쯤 있다: 새 PC의 값으로 읽는다(고쳐 쓰지 않았다).
- 6절의 exFAT 항목(심볼릭 링크, `safe.directory`, ACL 불가, AO 데이터를 C:에 두는 이유)은 저장소를 exFAT 드라이브에 둘 때만 해당한다.
- `b12.ps1`의 포트 3911과 프로젝트 ID `b12-sample`은 스크립트에 고정돼 있다.
- 보안 프로그램: 이 PC에서는 AhnLab V3가 AO 사본의 엔진 시험 실행 파일을 두 번 막았다(11-19). 새 PC에서 "Access is denied"가 나오면 4.A의 2번을 본다. 보안 설정은 사용자만 바꾼다.

### 9.5 이 PC에 남는 것 (12-14)

- git: 작업 트리는 깨끗하고 stash·로컬 전용 브랜치·push 안 된 commit이 없다.
- `b12-sample.bundle`: 저장소 밖 `K:\01.workspace\AI_workspace\agentO-transfer\`에 만들었다(공개 저장소라 main에 넣지 않는다).
- 9.1의 "없음" 줄 전부. 실측 데이터와 보관본은 사용자가 필요할 때 직접 옮긴다.

### 9.6 새 PC 이관 결과 (2026-12-14)

위 순서를 새 PC(저장소 `C:\Users\user\AI_workspace\agentO`, NTFS. 사용자 프로필은 같은 `C:\Users\user`)에서 처음 돌렸다. 이 PC에서는 6절의 exFAT 항목이 해당하지 않는다.

- 받기: main을 `78ff63c`까지 fast-forward. 이관 묶음 `agentO-transfer-2026-12-14.zip`(파일 2,544개, 259MB)은 저장소 밖 `C:\Users\user\AI_workspace\agentO-transfer\`에 풀었고 zip도 그 옆에 두었다. `ao-e2e`·`logs`는 증거로만 두고 `%USERPROFILE%\.ao-e2e`나 `b12\logs`로 옮기지 않았다(옛 PC의 경로, 옛 `run-id.txt`는 새 원장에 없는 Run을 가리킨다). Claude 메모는 이 PC의 경로로 고쳐 옮겼다(원본은 같은 폴더의 `claude-memory`).
- 찾은 것: Git for Windows의 시스템 설정 `core.autocrlf=true` 때문에 clone이 LF 파일 331개(patch 45개와 `.sh` 포함)를 CRLF로 풀어 b01부터 patch가 적용되지 않았다. 저장소 로컬 `core.autocrlf=false` 뒤 다시 써서 고쳤다(9.3의 1번에 반영). `b12/sample`도 같게 했다.
- AO 작업본: `-c core.autocrlf=false`로 clone, `e16e6f002`, patch 45개를 커밋 없이 적용, tree `3b492684…` 일치. robocopy 뒤 `b12/bin/ao.exe` 빌드(Go 1.27.4, 83초).
- 확인: `managedrun`에서 `go vet ./...` 깨끗, `go test ./... -count=1 -timeout 60m` 25개 패키지 모두 통과(engine 566초, 전체 약 10분. 기본 방식만: `MANAGEDRUN_ASYNC_CHECKS=1`은 돌리지 않았다). `KEEP=1 package_check.sh` 통과(6분: patch마다 commit 45개, tree 일치, 빌드, AO `service/managedrun`·`httpd` 시험 ok). 남긴 작업 트리 `%TEMP%\ao-pkg-check-20261214-164315`(HEAD `60e3114b66`)가 이 PC의 5절 임시 worktree다(1절의 `ao-b18-base-005645` 자리).
- 도구: Go 1.27.4(winget), Python 3.15.0과 pytest 9.2.0(`pip --user`), Node 24.22·npm 12.2, Claude Code CLI 2.1.346(`~/.local/bin`, 사용자 PATH에 더함), Codex CLI 0.177.4(npm, ChatGPT 로그인됨), Codex 앱의 codex 0.166.0-alpha.6(b12가 쓰는 것, 9.3의 7번). Ollama는 없다.
- 실측 환경: `b12.ps1 setup`(B12_CODEX_DIR = Codex 앱 bin) → `isolation-check` 5개 모두 OK → `start`, healthz ok, Run 목록 빈 것 확인 → `stop`. daemon은 꺼 두었다. 새 원장은 비어 있다.
- Claude Code CLI는 같은 날 사용자가 로그인했다(`claude auth status`: claude.ai 구독 로그인. 계획 에이전트·리뷰어가 쓴다).
- 남은 것: 의미 평가기 `cli` 어댑터의 승인 버전은 2.1.138이므로 2.1.346으로 실제 호출하기 전에 격리 확인(설계 10.10)을 다시 한다.
- 전체 회귀(같은 날 18:02 ~ 18:38, `evaluation_plan.md` 6.72): 프런트 설치(9.3의 6번) 뒤 `b54_verify_windows.cmd`를 CPU 6 예약으로 돌려 52단계 중 51 통과, 35분. 실패 1은 AO 서비스의 `TestServiceWaitsForHostMemory`(부하에서 흔들림: 같은 실행의 다른 단계와 뒤의 45회 반복에서는 통과). 사용자 결정 "고쳐줘"로 같은 날 b56에서 시험을 고쳤다(CL-129, 6.73).
- 이 PC는 다른 세션·프로젝트와 함께 쓴다: 1분 넘는 무거운 작업(엔진 전체 시험, 회귀, `package_check.sh`)은 작업공간의 자원 예약(resource-lease)을 거친다. 위의 `go test`는 그것을 알기 전에 예약 없이 돌렸고, `package_check.sh`는 CPU 4 예약(`GOFLAGS=-p=4`)으로 돌렸다.
