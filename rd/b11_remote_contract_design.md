# B11 — 원격 권한·재연결 계약

문서 버전: 0.2.0
작성일: 2026-11-19 (KST), 2026-12-18 8절(CL-145)
근거: 초안 v0.2 §14(원격 접속을 위한 현재 구현 범위), D07·D26, AT26·27·29·30·65·70, `clarification_log.md` CL-59·CL-79~83

## 1. 목적과 범위

원격을 지금 개통하지 않는다(B13, P0 밖). P0에서 할 일은 초안 14.2의 "개통 준비"다: 원격 요청이 로컬과 같은 서비스 경로로 들어오고, 권한·범위·재연결 계약이 실제 코드와 시험으로 있는 것.

이 문서가 정하는 것:
- 원격 호출자가 관리 실행에 닿는 조건(기본 OFF, 소유자의 grant).
- 원격 호출자가 볼 수 있는 범위(프로젝트)와 할 수 있는 일(조회, 조작, 승인 불가).
- 재연결할 때 상태를 맞추는 방법(이벤트 replay 없이).

하지 않는 것(P0 밖 또는 AO의 영역):
- 인증된 listener 자체(Connect Mobile, tunnel)의 개통·인증·기기 관리. AO v0.14.7의 기능을 그대로 쓴다.
- 기기별 주체와 기기별 회수(P1, 초안 14.3). 지금은 페어링된 모든 기기가 한 주체다.
- 원격 승인(D26: unsupported).
- 관리 실행 artifact의 원격 다운로드(그런 API가 아직 없다).

## 2. 원격 호출자란

AO의 인증된 listener로 들어온 요청이다. HTTP 계층이 요청이 도착한 listener로 판정한다(`requestscope.IsLAN`). 요청 본문이나 헤더가 스스로 밝히는 값은 쓰지 않는다. 컨트롤러가 이 표시를 `managedrunsvc.WithRemoteCaller`로 서비스에 넘기고, 판단은 전부 서비스가 한다(컨트롤러마다 다른 판단이 생기지 않게).

loopback의 무인증 listener로 들어온 요청은 로컬 소유자다(초안 14.1: 외부에 프록시하지 않는다).

## 3. 결정

| 번호 | 결정 | 이유 |
|---|---|---|
| CL-79 | 원격 접근은 기본 OFF. 소유자 설정(`<AO_DATA_DIR>/managedrun/config.json`)의 `remote.enabled`가 참일 때만 열린다. 꺼져 있으면 관리 실행의 모든 경로가 원격 호출자에게 403 `MANAGED_RUN_REMOTE_DISABLED`. `GET /managed-run-remote`만 상태와 이유를 답한다 | 초안 14.2 "네트워크 노출: 기본 OFF임을 확인하는 시험", AT26. 이전(CL-59)에는 원격 조회가 모든 프로젝트에 열려 있었다 |
| CL-80 | grant는 프로젝트 목록과 기능으로 이뤄진다. `view`(켜면 기본): 허용 프로젝트의 Run·계획 요청·host 대기 조회. `operate`: 요청 제출, 취소, 보류 해제, 질문 답변, 정리. 허용 밖 프로젝트의 Run·계획 요청은 원격 호출자에게 없는 것으로 답한다(404). host 게이트의 한도·메모리는 host 값이라 보이고, 대기 목록은 허용 프로젝트 것만 | 초안 14.3 "인증 성공을 모든 프로젝트의 권한으로 취급하지 않는다", AT27. 존재 여부도 알리지 않는다 |
| CL-81 | 승인류 명령은 grant와 무관하게 원격에서 거부한다(403 `MANAGED_RUN_REMOTE_UNSUPPORTED`): 계획 승인, 적용 승인, 범위 확장 승인, 예산 추가, 불명 효과 판정. 설정에 `approve` 기능을 쓰면 설정 읽기가 실패한다 | D26. 페어링 비밀은 모든 기기가 공유해서 승인한 기기를 가릴 수 없다. 범위·예산은 권한 확대라 승인과 같이 다룬다(초안 12.x "별도 동작 승인") |
| CL-82 | 원격 명령의 주체는 `remote-shared`로 기록한다(로컬은 `local-owner`). grant는 원격 요청마다 설정 파일에서 다시 읽는다: 프로젝트나 grant를 거두면 다음 요청부터 거부된다. 읽을 수 없는 grant는 없는 것으로 본다 | 초안 14.3 "서버가 정한 주체", AT30. 관리 실행에는 오래 열려 있는 스트림이 없어 요청 단위 재평가로 충분하다 |
| CL-83 | 재연결은 `GET /managed-runs/{runId}/changes?since=<seq>`. 클라이언트가 본 마지막 사실 seq와 같으면 `changed: false`만, 다르면 현재 상태 전체(`detail`)를 준다. seq가 원장보다 앞서면 `reset: true`. 이벤트를 다시 보내지 않는다 | 초안 14.4, AT29·AT65. 상태는 원장에서 도출하므로 얼마나 끊겼든 한 번의 조회로 맞는다. 응답을 못 받은 명령은 같은 command ID로 다시 보내면 첫 결과가 온다(AT28, 기존) |
| — | Run 요약·상세에 `hostRef`("local")를 넣었다 | 초안 14.2 host 식별. Run은 원장을 가진 host에서 돈다 |

## 4. 설정

```json
{
  "projects": { "...": {} },
  "remote": {
    "enabled": true,
    "projects": ["my-project"],
    "capabilities": ["view", "operate"]
  }
}
```

`remote`가 없으면 OFF다. 실측 드라이버(`b12.ps1 setup`)는 이 블록을 쓰지 않는다.

## 5. 구성 (AO)

| 위치 | 내용 |
|---|---|
| `service/managedrun/remote.go` | `RemoteConfig`(검사), `WithRemoteCaller`·`IsRemoteCaller`, `access`(호출자와 grant), `RemoteStatus`, `Changes` |
| `service/managedrun/api.go`, `planning.go` | 모든 공개 메서드가 `access`를 거친다. 명령은 `access.command(type)`, 주체는 `access.principal()` |
| `service/managedrun/config.go`, `service.go` | 설정 `remote`, `Deps.RemoteGrant`(요청마다 읽기) |
| `daemon/managedrun_wiring.go` | grant를 설정 파일에서 다시 읽는 함수 연결 |
| `httpd/controllers/managed_runs.go` | `callerContext`(listener 표시 → 서비스), `GET /managed-runs/{runId}/changes`, `GET /managed-run-remote`. 이전의 컨트롤러 단 거부(`refuseLAN`)는 없앴다 |
| OpenAPI, `frontend/src/api/schema.ts` | 재생성 |
| patch | `upstream/patches/b23_managedrun_remote_contract.patch`(b22 위 증분, 17개 파일) |

## 6. 시험과 결과 (2026-11-19)

| 시험 | 확인한 것 | AT |
|---|---|---|
| `TestRemoteAccessIsOffByDefault` | grant가 없으면 원격 호출자의 10개 호출 전부 거부, 상태는 disabled와 이유, 거부된 명령은 Run을 바꾸지 않음, 로컬은 그대로 | AT26 |
| `TestRemoteCallerSeesOnlyGrantedProjects` | 허용 프로젝트의 Run만 목록에, 다른 프로젝트의 Run 조회·재연결·명령은 404, 계획 요청도 같음, view만으로는 취소·생성·계획 요청·답변 불가 | AT27 |
| `TestRemoteOperateNeverApproves` | operate가 있어도 승인류 5종 거부, 로컬 승인은 됨, 원격 취소는 `remote-shared` 주체로 기록 | D26 |
| `TestRemoteGrantIsReadPerRequest` | 프로젝트를 거두면 404, grant를 거두면 403, 읽을 수 없는 grant는 403 | AT30 |
| `TestChangesSinceTheLastSeenFact` | 변화 없으면 `changed: false`, 승인 뒤 상태 전체, 로컬과 원격의 투영이 바이트 단위로 같음, 앞선 seq는 reset, 음수·없는 Run 거부 | AT29, AT65, AT70 |
| `TestRemoteSettings` | `approve`·모르는 기능·빈 프로젝트 거부, 설정 파일 읽기 | — |
| `TestManagedRunRemoteContractThroughHTTP` | listener 표시가 붙은 HTTP 요청이 실제 서비스까지 가는 통합 시험: 기본 거부, grant 뒤 허용 프로젝트만, 다른 프로젝트 Run의 URL 직접 호출 404, 원격 승인 거부, 재연결, grant 회수 | AT26, AT27, AT29 |
| `TestManagedRunReconnectAndRemoteRoutes` | 경로의 입력 검사와 응답 형식, 호출자 표시 전달 | — |

서비스 전체, HTTP 전체(알려진 Windows 실패 제외), 데몬 시험 통과. 새 `ao.exe`의 실제 daemon에서 `GET /managed-run-remote`가 `disabled`, `changes?since=30`이 `changed: false`, `since=12`가 상태 전체를 돌려주는 것을 확인했다.

## 7. 한계

- 실제 인증 listener(Connect Mobile을 켜고 bearer로 호출)를 통한 왕복은 해 보지 않았다. 시험은 listener 표시를 붙인 요청으로 한다(초안 14.2의 "loopback 시험").
- listener 자체가 기본으로 열리지 않는다는 것(AT26의 앞 절반)과 인증(AT27의 "무인증")은 AO의 기존 보장이고 여기서 시험하지 않았다.
- 주체는 기기별이 아니다. 기기 하나만 막을 수 없고, grant를 거두면 모든 원격 기기가 함께 막힌다.
- ~~관리 세션에 대한 AO의 기존 원격 경로(터미널 접속, 세션 조회, SSE)는 이 계약 밖이다.~~ 2026-12-18 8절(CL-145): 그 경로들도 이 grant를 따른다.
- 계획 요청을 원격에서 내면(`operate`) 그 Run을 만드는 주체는 지금 로컬 주체로 기록된다(계획 작업에 호출자 주체를 싣지 않았다).
- 화면에 원격 상태 표시가 없다.

## 8. 관리 세션에 대한 AO 기존 경로 (2026-12-18, CL-145)

7절의 한계 하나를 없앴다. 관리 세션(worker·리뷰어·계획 에이전트의 AO 세션)은 AO의 기존 세션 경로로도 닿는다. 그 경로가 원격 호출자에게 3절의 grant를 따르게 했다. 전에는 원격 접근이 꺼져 있어도 페어링된 기기가 관리 세션을 읽을 수 있었다. 작업 공간 파일 쓰기, 종료, 그 작업 공간의 shell 같은 변경도 할 수 있었다.

| 원격 호출자가 관리 세션에 | 원격 OFF | grant 밖 프로젝트 | grant 안 |
|---|---|---|---|
| 읽기(GET·HEAD, 읽는 POST 2개) | 403 `MANAGED_RUN_REMOTE_DISABLED` | 404 `SESSION_NOT_FOUND`(없는 세션과 같은 답) | 됨 |
| 변경(그 밖의 메서드, 세션 브라우저, shell·터미널 접속) | 403 `MANAGED_RUN_REMOTE_DISABLED` | 404 `SESSION_NOT_FOUND` | 403 `MANAGED_RUN_REMOTE_UNSUPPORTED`(`operate`로도) |
| 목록·검색·알림·스트림 | 빠짐 | 빠짐 | 보임 |

변경은 `operate`로도 안 된다. Run 옆에서 한 변경은 원장에 없기 때문이다. 원격에서 Run을 바꾸는 길은 Run의 명령(3절)뿐이다. 관리 세션이 아닌 세션과 로컬 호출자는 바뀌지 않는다.

| 위치 (AO) | 내용 |
|---|---|
| `service/managedrun/remote.go` | `RemoteSession(projectID, change)`: 판정 한 곳 |
| `httpd/controllers/managed_session_remote.go` | `RemoteManagedSessions`: `Decide`·`DecideID`(경로), `Visibility`(목록·스트림: 세션이 관리 세션인지는 한 번 찾고, grant는 항목마다 다시 읽음, 찾을 수 없으면 보이지 않음) |
| `httpd/managed_session_remote.go` | 미들웨어(경로 `/api/v1/sessions/{id}/…`·`/api/v1/orchestrators/{id}`, preview·artifact host), 읽기와 변경의 구분, 터미널 mux 연결 |
| 세션·대화 검색·알림·shell 컨트롤러, `httpd/events.go` | 목록·스트림 필터, shell 열기·이름 바꾸기·닫기 검사 |
| `terminal/manager.go` | `SetRemoteGuard`: 원격 연결의 터미널 열기 검사와 세션 변경 구독 필터(broadcaster 밖의 연결별 goroutine) |
| patch | `upstream/patches/b69_managedrun_remote_session_scope.patch` |

시험: `TestRemoteSessionFollowsTheGrant`(서비스), `TestManagedRunSessionsKeepToTheRemoteGrant`(실제 router와 실제 관리 실행 서비스, LAN 표시 요청: 경로·preview host·목록·검색·알림 목록과 스트림·shell·변경 스트림의 replay와 live·터미널 mux). 결과는 `evaluation_plan.md` 6.89.

남은 한계:
- ~~목록의 수(알림의 안 읽음·미해결 수, 세션 목록의 보관 수)에는 관리 세션이 그대로 들어간다.~~ 2026-12-18 CL-147: 세션 목록은 서비스가 쪽 나누기와 보관 수 세기 전에 숨기고(`ListFilter.Hide`), 알림 수는 원격 호출자에게 다시 센다(100개씩 20쪽까지).
- AO의 일반 원격 기능은 관리 세션을 가리키지 않아 이 계약 밖이다: 프로젝트 범위 shell, 폴더 이름 조회(`/fs/dirs`).
