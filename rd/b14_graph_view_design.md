# B14-V 설계안 — 지식 그래프 뷰

문서 버전: 0.1.1 (제안)
작성일: 2026-12-14 (KST)
상태: **제안. 전체 채택은 사용자 결정 전이다.** 정해진 것: OQ-V3(앱 안 편집기를 V2에 넣는다, 2026-12-14 사용자 결정). 이 문서의 KV·AT·OQ 번호는 가칭이다. 채택할 때 CL·AT 번호를 확정한다(B14 본문이 AT97~AT112를 가칭으로 쓰므로 이 문서는 AT113부터 쓴다).

**입력**
- `rd/b14_second_brain_design.md` 0.2.0: 지식 폴더, 노트 스키마, 그래프 노드·간선, 고르기, 사실, 명령
- `rd/b10_ui_design.md`: 관리 실행 화면의 결정. 엔진이 준 값만 쓰고, 동작은 `allowed_actions`만, 확인 대화상자, UUID 명령 ID를 쓴다
- AO `DESIGN.md`: 상태 색의 의미, 색만으로 뜻을 전하지 않기, 모션, 접근성, 반패턴
- 초안 v0.2 §15: 투영과 명령, 같은 값을 보는 클라이언트(AT70)
- 2026-12-14 사용자 결정: "옵시디언은 사용하지 않는다"

## 1. 목적과 범위

Obsidian을 쓰지 않으므로, 사람이 AgentO의 지식을 보고 판단하고 고치는 도구를 AgentO 화면 안에 둔다. Obsidian 그래프 뷰는 모든 노트를 한 화면에 흩어 놓는 방식이다. 이 뷰는 그렇게 하지 않고, 사람이 실제로 묻는 질문에 답하는 데서 시작한다.

| ID | 사람의 질문 | 답하는 곳 |
|---|---|---|
| Q1 | 이 Run(Attempt)에 어떤 지식이 **왜** 들어갔나? 왜 그 노트는 빠졌나? | Run 모드(3.3), Run 상세 "Knowledge used" 구역(7) |
| Q2 | 내가 판단할 지식은 무엇인가? (candidate, 재검증 필요, 충돌) | 받은함(4.2), 사이드바 수 |
| Q3 | 이 파일·검사·실패 서명에 대해 무엇을 알고 있나? | 프로젝트 모드에서 코드 노드를 초점으로 둔 그래프(3.2) |
| Q4 | 이 노트는 어디서 왔고, 지금도 맞나? 무엇과 이어지나? | 노트 상세(inspector, 5) |
| Q5 | 지식 전체가 건강한가? | 머리줄의 요약 한 줄(4.1) |

**범위 안**
- 전역 화면 `/knowledge`: 프로젝트 모드와 Run 모드
- 초점 이웃 그래프(세 열 배치)와 같은 내용의 표 보기
- 받은함, 검색, 필터
- 노트 상세(inspector)와 소유자 판단 버튼
- Run 상세의 "Knowledge used" 구역
- 앱 안 편집기(V2)
- 투영 API의 모양(daemon 쪽 AO patch)

**범위 밖**
- 모든 노트를 한 번에 그리는 "별자리" 그래프. 수백 개 노드가 엉킨 그림은 Q1~Q5에 답하지 못한다.
- 물리 시뮬레이션(force) 배치, 3D, 노드를 끌어 옮기기
- 새 그래프 라이브러리 의존 추가. AO 프런트에 이미 있는 React, SVG, `@tanstack/react-virtual`, `react-resizable-panels`, `react-markdown`, CodeMirror만 쓴다.
- 모바일 화면, 원격 host의 지식

## 2. 결정(제안)

| ID(가칭) | 결정 | 이유 |
|---|---|---|
| KV-01 | 진입점은 사이드바의 전역 항목 "Knowledge"(경로 `/knowledge`, "Managed runs" 아래)와 머리줄의 프로젝트 선택이다. Run 상세에서 들어오면 `?project=&run=&attempt=`로 Run 모드가 열린다 | B10과 같은 이유. 프로젝트별 메뉴는 사이드바와 상단바를 함께 고쳐야 한다 |
| KV-02 | 화면은 AO shell의 center와 inspector를 그대로 쓴다. center는 왼쪽 목록 판(받은함·검색·필터, 크기 조절)과 그래프로 나뉜다. inspector에는 노트 상세가 들어간다 | DESIGN §3. inspector는 접혀도 그래프를 읽을 수 있어야 한다 |
| KV-03 | 그래프는 **초점 이웃**만 그린다. 초점 하나에서 2단계(기본)까지, 노드 60개·간선 200개가 상한이다. 넘는 것은 "(부모, 간선 종류)"별 묶음 줄("+12 more · relates")로 접는다 | Q1~Q4는 모두 "어떤 것 주변"의 질문이다. 상한이 있어야 배치와 읽기가 예측 가능하다 |
| KV-04 | 상태, 검증, anchor 일치, 점수, 이유, 허용 동작은 모두 daemon 투영에서 온다. 화면은 상태를 추론하지 않고 점수를 다시 계산하지 않는다. 화면이 계산하는 것은 좌표뿐이다 | B10 결정, 초안 §15, AT70 |
| KV-05 | 배치는 **세 열 배치**다. 코드(Path·Check·Signature·Req) → 지식(노트) → 오른쪽 열(프로젝트 모드는 근거 Run, Run 모드는 노트를 받은 Attempt). 열 안의 순서는 정해진 정렬 규칙(6.1)을 따르는 순수 함수다 | 지식 노트는 늘 "어떤 코드에 대한 것"이고 "어떤 근거에서 왔다". 왼쪽에서 오른쪽으로 읽힌다. 가로 글자라 이름이 겹치지 않는다. 방사형 배치는 2단계부터 이름이 겹치고, 결정성이 약하다 |
| KV-06 | 노드는 HTML 버튼(고정 줄 높이 28px)으로, 간선은 그 위에 겹친 SVG 한 장으로 그린다. 좌표는 (열, 줄 번호)와 컨테이너 폭으로만 계산한다. DOM을 재지 않는다 | 초점·키보드·스크린리더는 버튼이 낫다. 재지 않는 좌표라야 jsdom 시험에서 같은 값이 나온다 |
| KV-07 | 색은 상태에만 쓰고, 늘 모양과 이름을 함께 준다(6.3). 노트 종류는 아이콘으로 구분하고 색은 쓰지 않는다 | DESIGN §5·§13: 색은 드물고 의미가 있어야 하며, 색만으로 뜻을 전하지 않는다 |
| KV-08 | Run 모드는 노트를 고른 **이유 경로**(씨앗 → 거친 노드 → 노트)를 강조하고 점수 분해를 보인다. 값은 `KnowledgeInjected` 사실에 남은 것을 그대로 쓴다. 예산·상한 때문에 빠진 상위 노트(최대 5개)도 이유와 함께 보인다 | Q1. 사람이 "왜 들어갔나"와 "왜 안 들어갔나"를 다시 계산 없이 본다(B14 7.1) |
| KV-09 | Run 모드의 그래프는 그 Run의 **고정본** 기준이다. 지금 지식 폴더와 다르면 머리줄에 "Pinned knowledge differs from the folder: n notes"와 재고정 동작(투영이 허용할 때만)을 보인다 | B14 KD-06. 지침 재고정 화면(b50)과 같은 방식 |
| KV-10 | 노트 본문은 신뢰하지 않는 글로 그린다. `react-markdown`과 `remark-gfm`만 쓰고, raw HTML(`rehype-raw`)·이미지·임베드는 그리지 않는다(대체 글과 경로만 보인다). 링크는 AO 채팅 렌더러처럼 `urlTransform`으로 거른다. `[[ID]]`는 작은 remark 플러그인이 앱 안 이동 링크로 바꾸고, 해석되지 않으면 경고 모양으로 보인다. 외부 URL은 AO의 외부 열기 확인을 거친다 | B14 KD-11. AO `ChatMarkdown`·`MarkdownFileView`가 이미 이 원칙을 쓴다(`rehype-raw` 의도적 제외) |
| KV-11 | 판단 버튼은 노트 투영의 `allowed_actions`에 있는 것만 보인다(accept, reject, confirm, retire, promote, repin, edit). 모두 확인 대화상자를 거치고, 화면에 보인 `expected_revision`과 클릭마다 새 UUID 명령 ID를 보낸다. 거부되면 대화상자 안에 이유를 보인다 | B10 결정 그대로. 본 것과 다른 것을 승인하지 않게 한다 |
| KV-12 | (V2, **2026-12-14 사용자 결정**) 앱 안 편집기는 AO에 이미 있는 CodeMirror Markdown이다. 본문과 사람 필드만 고치고, 기계 필드는 읽기 전용으로 보인다. 저장은 `knowledge_edit` 명령이다. revision이 바뀌었으면 저장하지 않고 두 본문의 차이를 보인다 | B14 KD-13. Obsidian 대신 사람이 쓰는 길. 쓰는 곳은 기록 서비스 하나다 |
| KV-13 | 갱신 규칙: 화면을 열 때, 창이 다시 보일 때(`readWhenShown`), 명령 뒤에 읽고, 그 밖에는 30초마다 읽는다. Run 모드의 주입 목록은 Run 상세의 5초 조회에 붙인다. 갱신 중에는 이전 그림을 두고 머리줄에만 진행 표시를 한다. 초점이 사라지면 "This node is no longer in the index"를 보이고 자리를 지킨다 | 지식은 주로 Run 끝에 바뀐다. DESIGN §12: 깜빡임과 갑작스러운 재배치를 피한다 |
| KV-14 | 사이드바 "Knowledge" 줄 옆에 소유자 판단 대기 수(candidate + 재검증 필요 + 충돌)를 보인다. OS 알림은 내지 않는다 | b51의 "Managed runs" 수와 같은 자리. 지식 판단은 Run을 멈추지 않으므로 급하지 않다 |
| KV-15 | 그래프와 같은 내용을 표 보기로 바꿔 볼 수 있다(노드, 종류, 상태, 단계, 경유 간선, 점수). 키보드만으로 노드 사이를 오가고 초점을 바꿀 수 있다(6.4) | DESIGN §12. 그래프는 보조 표현이다 |
| KV-16 | 텔레메트리 경로 템플릿은 `/knowledge`다. 노트 ID, 제목, 경로, 프로젝트 이름을 오류 보고에 싣지 않는다. 초점과 Run은 검색 매개변수로 두고, 보고에서 지운다 | B10의 `ROUTE_TEMPLATES`·`RESOURCE_SEGMENTS`와 같은 목적. 노트 제목에 코드나 고객 정보가 들어갈 수 있다 |

## 3. 화면

### 3.1 전체 배치(프로젝트 모드)

```text
+------------+---------------------+------------------------------------------------------+---------------------------+
| Sidebar    | Knowledge  sample v   142 notes, 3 need you, 5 stale   [Graph|Table] [/]                               |
|            +---------------------+------------------------------------------------------+---------------------------|
| Runs     2 | Needs you (3)       | Code             Knowledge          Evidence         | [L] L-sample-0007         |
| Knowl.   3 | o L-sample-0012  C  |                                                      | pytest collection fails   |
|            | ! F-sample-0002  S  | tests/                                               | lesson, active, verified  |
|            | x D-sample-0004  X  |   conftest.py --+   +----------------+               |                           |
|            | ------------------  | pytest ---------+-->| L-sample-0007  |--> run-5d96   | Needs you: none           |
|            | Filters             | pytest/collect/ |   | L-sample-0003  |               | Body  Sources  Anchors    |
|            | type: all           |   ImportError ---+   | H-sample-tests |--> run-2eaa  | Relations  Received       |
|            | status: active+     |                     +----------------+               | File  projects/sample/..  |
|            | depth: 1 [2]        |                                                      |                           |
+------------+---------------------+------------------------------------------------------+---------------------------+
```

- 머리줄: 프로젝트 선택, 요약 한 줄(Q5, 숫자 타일 대신 글 한 줄), 보기 전환, 검색. 요약의 각 수는 받은함의 해당 필터로 가는 링크다.
- 왼쪽 판: 받은함(4.2), 검색 결과, 필터(종류, 상태, 범위 project·global, 단계 1·2, 간선 종류). 목록은 가상 스크롤이다.
- 그래프: 세 열, 초점은 한 줄 위에 두고 선택 표시를 한다. 열 머리말은 "Code", "Knowledge", "Evidence"다.
- 초점이 없을 때(처음 열 때): 그래프 자리에 "Start from a note, a file or a check"와 검색 칸, 연결이 많은 허브와 경로 10개를 목록으로 보인다. 가짜 그림은 그리지 않는다.

### 3.2 프로젝트 모드의 초점 종류

| 초점 | 1단계 | 2단계 | 쓰임 |
|---|---|---|---|
| 노트 | anchor(Path·Check), 서명, 관계 노트, 근거 Run | 같은 anchor·서명을 가진 다른 노트 | Q4 |
| Path | 그 경로(와 하위 경로)를 anchor로 가진 노트 | 그 노트들의 관계 노트, 근거 Run | Q3 "이 파일에 대해 무엇을 아나" |
| Check·Signature | 그 검사·서명을 가진 노트(교훈) | 고친 경로(anchor), 근거 Run | Q3 "이 실패를 전에 봤나" |
| Run | 그 Run이 만든 노트(`KnowledgeCandidateRecorded`) | 그 노트들의 anchor | "이 Run에서 무엇을 배웠나" |

Path는 코드 열 안에서 디렉터리 들여쓰기로 보인다(`contains` 간선은 선이 아니라 들여쓰기다).

### 3.3 Run 모드

```text
+---------------------+--------------------------------------------------+----------------------------+
| Knowledge  run-5d960acc4bb8  pinned sha256:3f2a9c1e  [Differs: 2 notes] [Pin again]                 |
+---------------------+--------------------------------------------------+----------------------------+
| Attempts            | Seeds            Knowledge        Received by    | Why this note              |
| T01 worker r1    3  |                                                  | seed   tests/conftest.py   |
| T01 worker r2    4  | tests/conftest.py => H-sample-tests              | path   conftest.py >       |
| T03 worker r1    2  |                      => L-sample-0007 => T01 r2  |   H-sample-tests > L-0007  |
| planner          5  | pytest/collect/ImportError ===> L-0007           | graph 0.62   bm25 0.31     |
|                     | check pytest ---> F-sample-0002 ---> T01 r1      | status x1   role x1        |
| Left out (budget)   |                                                  | total 0.50   rank 2 of 7   |
| L-sample-0009 0.21  |                                                  | included 1.1 KB of 4 KB    |
+---------------------+--------------------------------------------------+----------------------------+
```

- 왼쪽 판: 그 Run의 Attempt 목록(태스크, 역할, 수정 라운드, 받은 노트 수)과 계획 에이전트. 하나를 고르면 그 Attempt에 들어간 노트와 이유 경로만 강조하고 나머지는 흐리게 한다.
- 왼쪽 열 머리말은 "Seeds"다. 씨앗은 그 Attempt의 write_scope 경로, 검사, 실패 서명, 요구 ID다.
- 오른쪽 열 머리말은 "Received by"다. 간선은 "받음"을 뜻한다.
- "Left out" 목록: 예산이나 상한 때문에 빠진 상위 노트와 점수, 빠진 이유(예산, 상태 배수 0, 역할 종류 제외)를 보인다.
- 고정본이 지금 지식 폴더와 다르면 머리줄에 배너와 재고정 버튼(허용될 때만, 확인 창에 영향 목록)을 보인다. 재고정 확인 문구와 영향 목록은 지침 재고정(b50)과 같은 모양이다.

## 4. 목록과 머리줄

### 4.1 요약 한 줄(Q5)

`142 notes · 3 need you · 5 stale · 2 broken links · index 12-14 10:03`

- 값은 요약 투영에서 온다. 0인 항목은 뺀다.
- 색인이 다시 만들어지는 중이면 "Rebuilding index…"와 진행 표시를 한다. 지식 폴더를 읽지 못하면(경로 없음, 권한) 이유와 설정 위치를 보인다.

### 4.2 받은함(Q2)

| 묶음 | 들어가는 것 | 줄에 보이는 것 |
|---|---|---|
| Candidates | LLM 글이 든 후보, 주입 의심으로 낮춘 후보(B14 6.2-5) | 종류 아이콘, ID, 제목, 출처 Run, 낮춘 이유 |
| Needs revalidation | anchor blob이 바뀐 노트(AT75) | 바뀐 anchor 수, 마지막 확인 날짜 |
| Conflicts | `contradicts` 관계, 사람과 기계 필드가 겹친 CAS 충돌(B14 6.3) | 상대 노트, 충돌 필드 |
| Broken links | 해석되지 않거나 모호한 `[[ID]]` | 링크 글, 후보 수 |

줄을 고르면 그 노트가 초점이 되고 inspector가 열린다. 묶음 안의 순서는 오래된 것부터다(투영의 정렬).

## 5. 노트 상세(inspector)

| 구역 | 내용 |
|---|---|
| 머리 | 종류 아이콘, ID, 제목, 상태(모양과 글), 범위, 검증("Ledger evidence", "Not verified", "Written by owner") |
| 판단 | 판단이 필요하면 맨 위에 둔다. 이유(LLM 글, 주입 의심 문구 위치, 바뀐 anchor의 이전·현재 blob, 충돌 상대)와 허용된 버튼 |
| 본문 | KV-10 규칙으로 그린다. "Observed"(원장에서 만든 부분)와 "Inferred — not verified" 절을 구분해 보인다 |
| 근거 | 출처 Run과 원장 seq, 사실 이름. Run을 누르면 관리 실행 화면의 그 Run으로 간다 |
| Anchors | 경로·검사마다 기록 blob, 현재 blob, same/changed/missing 표시. 기준은 "target main@abc1234"처럼 보인다 |
| 관계 | supersedes 사슬(이전 → 이후), fixed_by, contradicts, relates, 깨진 링크 |
| 받은 기록 | 이 노트를 받은 Attempt 수와 최근 5개(Run 링크). 채택률 같은 인과처럼 읽힐 수치는 보이지 않는다(OQ-V5) |
| 파일 | 지식 폴더 안의 상대 경로(복사 버튼), revision(sha 앞 7자), 마지막 수정 시각. 편집기 열기 버튼은 없다(외부 앱을 열지 않음) |

## 6. 그래프 그리기 규칙

### 6.1 배치(순수 함수, 화면)

`layoutKnowledgeGraph(graph, width) -> { rows, edges }`

1. 노드의 열을 종류로 정한다. Path·Check·Signature·Req는 코드 열, 노트는 지식 열, Run·Attempt는 오른쪽 열이다.
2. 열 안의 순서는 다음 정렬을 따른다. 키가 고정이라, 노드가 더해져도 기존 노드끼리의 순서는 바뀌지 않는다(끼어들기만 생긴다).
   - 지식 열과 오른쪽 열: 초점 → 단계(1, 2) → 노트 종류(lesson, fact, decision, interface, hub, run 요약) → ID
   - 코드 열: 종류(Path, Check, Signature, Req) 순으로 묶는다. Path는 경로 문자열 순(트리 순서)이며, 초점이어도 트리 자리에 둔다. 나머지는 단계 → ID
3. Path는 트리로 펼친다. 부모 디렉터리는 그래프에 있을 때만 줄을 갖고, 들여쓰기는 디렉터리 깊이당 12px이다.
4. 줄 높이는 28px, 열 사이 간격은 열 너비 비율(28% · 44% · 28%)로 정한다. y = 머리말 높이 + 줄 번호 × 28.
5. 열을 건너는 간선은 3차 베지어 곡선으로, 왼쪽 노드의 오른쪽 끝에서 오른쪽 노드의 왼쪽 끝으로 그린다. 같은 지식 열 안의 노트 사이 간선(supersedes, fixed_by, contradicts, relates)은 지식 열 오른쪽 안쪽 48px 홈에 그린 호다. 줄 거리에 비례해 12~44px 튀어나온다.
6. 묶음 줄은 묶인 노드가 갈 열의 끝에 두고 부모 이름을 함께 쓴다("+12 more · relates of L-sample-0007"). 펼치면 그 자리에 노드가 들어간다.

같은 입력이면 같은 좌표가 나온다(AT113). 화면 폭이 바뀌면 x만 다시 계산한다. 이 규칙을 샘플 데이터로 돌려 보는 목업은 `rd/mockups/b14_graph_view_mockup.html`이다.

### 6.2 상한과 묶음(daemon, 결정적)

`knowledge.Subgraph(index, focus, depth, filters, limits)`(managedrun/knowledge, 표준 라이브러리만)

1. 초점에서 간선 양방향으로 너비 우선 탐색을 한다.
2. 단계마다 이웃을 다음 순서로 정렬한다.
   1. 간선 종류 순서(anchors, signature, supersedes, fixed_by, contradicts, relates, source)
   2. 가중 내림차순
   3. ID
3. (부모, 간선 종류)마다 8개, 전체 60개까지 넣는다. 나머지는 묶음 `{parent, kind, count, first_refs[3]}`이다.
4. 묶음 펼치기는 `expand=<parent>:<kind>`로 그 묶음의 상한만 올린다(최대 40).
5. `supersedes`로 대체된 노트와 `retired`는 필터에서 켜거나 초점이 그 사슬에 있을 때만 넣는다.
6. 간선은 들어간 노드 사이의 것만 돌려준다. 응답에 색인 버전과 `truncated`를 싣는다.

### 6.3 시각 표현

| 대상 | 표현 | 색(AO 토큰) |
|---|---|---|
| active | 기본 글자, 상태 칸 비움 | 없음 |
| needs_revalidation | 상태 칸에 갱신 아이콘, 이름 "Needs revalidation" | `--color-status-in-review` |
| candidate | 점선 테두리, 속 빈 점, 이름 "Candidate" | `--color-status-needs-you` |
| retired·대체됨 | 흐린 글자와 취소선, 대체됨이면 이후 노트로 가는 화살표 | muted |
| 깨진 링크 | 경고 아이콘, 점선 | muted |
| 초점 | 선택 표시(AO의 선택 단서), 굵은 글자 | 포커스 링 토큰 |
| `anchors` 간선 | 실선 1px | muted 선 |
| `signature` 간선 | 실선 1.5px | muted 선 |
| `relates` 간선 | 점선 1px | muted 선 |
| `supersedes` 간선 | 실선과 화살표 | muted 선 |
| `fixed_by` 간선 | 파선과 화살표 | muted 선 |
| `contradicts` 간선 | 파선 | `--color-status-needs-you` |
| Run 모드 이유 경로 | 강조 선 2px. 나머지는 불투명도 0.35 | `--color-status-working` |

- 노트 종류 아이콘(lucide, 예시)은 다음과 같다. 모든 아이콘은 접근 가능한 이름을 갖는다.
  - lesson `Lightbulb`, decision `Scale`, fact `Info`, interface `Plug`, hub `Waypoints`, run 요약 `History`
  - 코드 노드: Path `FileCode`·`Folder`, Check `ListChecks`, Signature `Fingerprint`, Req `Target`
- 노드 위에 올리거나 초점을 주면 그 노드의 간선만 강조하고 나머지를 흐리게 한다. 아무것도 움직이지 않는다.
- 범례는 머리줄의 작은 버튼에서 연다(늘 펼쳐 두지 않는다).
- 모션: 초점을 바꿀 때 좌표 애니메이션은 없다. 흐림 전환만 120ms이고, 축소 모션 설정이면 즉시 바뀐다.

### 6.4 키보드

| 키 | 동작 |
|---|---|
| ↑ / ↓ | 같은 열에서 위·아래 노드 |
| ← / → | 지금 노드와 이어진, 왼쪽·오른쪽 열의 첫 노드(간선 정렬 순서) |
| Enter | 그 노드를 초점으로 |
| Space | inspector에 상세 열기 |
| Backspace | 이전 초점으로(초점 기록) |
| / | 검색 칸 |

## 7. Run 상세와의 연결(B10 구역 추가)

- Run 상세에 "Knowledge used" 구역을 둔다.
  - 고정본 한 줄: "Pinned knowledge sha256:… (n notes)". b53의 지침 스냅숏 줄과 같은 모양이다.
  - Attempt마다 받은 노트 수와 재검증 필요 노트 수를 보인다.
  - "Open in knowledge graph"를 누르면 Run 모드로 간다.
- 고정본이 지식 폴더와 다르면 지침 구역(b50)처럼 바뀐 노트 목록과 재고정 버튼을 보인다(`allowed_actions`의 `repin_knowledge`).
- 최종 패키지의 위험 요약 아래에 "Made with knowledge pin sha256:…" 한 줄을 둔다. 지식을 쓰지 않은 Run에는 줄이 없다.

## 8. 데이터 계약(투영 API, 제안)

모두 `/api/v1` 아래다. AO의 API 계약 변경 절차를 따라 OpenAPI와 `schema.ts`를 다시 만든다.

| 경로 | 내용 |
|---|---|
| `GET /knowledge/projects/{projectId}/summary` | 켜짐 여부, 지식 폴더 상태(ok, missing, unreadable), 상태별·종류별 수, 받은함 수, 깨진 링크 수, 색인 버전과 시각 |
| `GET /knowledge/projects/{projectId}/graph?focus=&depth=&kinds=&status=&scope=&expand=` | `{focus, nodes[], edges[], collapsed[], truncated, index_version}` |
| `GET /knowledge/projects/{projectId}/notes?group=&q=&type=&status=&cursor=` | 받은함 묶음과 검색 결과(BM25 상위 50, 경로 앞부분 일치) |
| `GET /knowledge/notes/{noteId}` | frontmatter(해석본), 본문(8KB 이하), revision, 근거, anchor 상태, 관계, 받은 기록, `allowed_actions`, `blocked_reasons` |
| `GET /managed-runs/{runId}/knowledge` | 고정본(digest, 노트 수, 지금 폴더와 다른 노트), Attempt별 주입(역할, digest, 노트, 이유: 씨앗·경로·점수 분해), 빠진 상위 노트 |
| `POST /knowledge/commands` | `{command_id, kind, note_id, expected_revision, ...}`. loopback만 받는다(CL-59). **선행: P-1** |

**노드 참조 형식**
- 노드는 `note:L-sample-0007`, `path:tests/conftest.py`, `check:pytest`, `sig:pytest/collect/ImportError`, `req:REQ-006`, `run:run-5d96…`, `attempt:…`처럼 가리킨다.
- 파일 경로를 받는 경로 매개변수는 없다. 노트는 색인의 ID로만 찾는다. 그래서 지식 폴더 밖을 읽게 하는 경로 조작이 생기지 않는다.

**노드 필드**
- `ref`, `kind`, `label`, `hop`, `via`(부모와 간선 종류)
- 노트면 `{type, status, verified, scope, revision, last_verified, stale_anchors}`를 더한다.

**간선 필드**
- `from`, `to`, `kind`, `weight`, `origin`(frontmatter, body, path, ledger)

## 9. 구성(예상)

| 단위 | 위치 | 내용 |
|---|---|---|
| 부분 그래프·노트 투영 | `managedrun/knowledge`(B14 패키지) | `Subgraph`, `NoteView`, `Summary`, `RunKnowledge`. 순수 함수, 표준 라이브러리만(C-09) |
| daemon 경로 | AO patch(b5x) | 위 6개 경로, 명령 경로, OpenAPI |
| 훅 | `frontend/src/renderer/hooks/useKnowledge.ts` | `useKnowledgeSummary`, `useKnowledgeGraph`, `useKnowledgeNotes`, `useKnowledgeNote`, `useRunKnowledge`, `useKnowledgeCommand` |
| 화면 | `frontend/src/renderer/components/knowledge/` | `KnowledgeView`, `KnowledgeGraph`, `knowledgeLayout.ts`(순수 배치), `KnowledgeInbox`, `KnowledgeInspector`, `KnowledgeNoteBody`(+`[[ID]]` remark 플러그인), `RunKnowledgeSection`, (V2) `KnowledgeEditor` |
| 경로·껍데기 | `_shell.knowledge.tsx`, `routeTree.gen.ts`, `Sidebar.tsx`, `ShellTopbar.tsx`, `api-client.ts` | B10과 같은 자리 |
| 번역 | `i18n/*.json` 8개 언어 | 문자열 약 80개 |
| 시험 | `knowledgeLayout.test.ts`, `KnowledgeView.test.tsx`, `KnowledgeNoteBody.test.tsx`, Go 시험 | 10절 |

## 10. 단계

B14의 K 단계와 맞춘다.

| 단계 | 내용 | 함께 가는 B14 단계 | 끝나는 기준 |
|---|---|---|---|
| V0 읽기 | 프로젝트 모드 그래프·표·검색·노트 상세, Run 모드(이유 경로, 빠진 노트), Run 상세 구역. 편집은 텍스트 편집기 | K0 | AT113~AT121 |
| V1 판단 | 받은함 묶음, 판단 버튼(accept, reject, confirm, retire), 사이드바 수. **선행: P-1** | K1 | AT117, AT122 |
| V2 편집·노후화 | anchor 비교 표시, 재고정, 앱 안 편집기와 새 노트 | K2 | AT123 |
| V3 전역 | 전역 범위 보기, 승격 대화상자(반출 정책 결과 미리 보기), 임베딩 점수 표시 | K3 | AT124 |

## 11. 시험(제안 번호)

| ID | 시험 | 층 |
|---|---|---|
| AT113 | 같은 그래프와 폭이면 배치 함수가 같은 좌표를 낸다. 노드 하나를 더하면 기존 노드끼리의 순서는 그대로다 | L1(화면) |
| AT114 | 상한을 넘으면 (부모, 종류)별 묶음으로 접히고 수가 맞다. 같은 색인이면 `Subgraph` 결과가 같다 | L1(Go) |
| AT115 | 모든 노드가 종류와 상태를 담은 접근 가능한 이름을 갖는다. 상태가 색만으로 구분되지 않는다 | L1(화면) |
| AT116 | 노트 본문의 HTML, 스크립트, 이미지, `javascript:` 링크가 그려지거나 실행되지 않는다. `[[ID]]`는 앱 안 이동이 되고, 모르는 링크는 경고 모양이다 | L1(화면) |
| AT117 | 판단 버튼은 `allowed_actions`에 있는 것만 보인다. 명령은 화면에 보인 `expected_revision`과 새 UUID를 보낸다. revision이 바뀌어 거부되면 대화상자에 이유가 보인다 | L1(화면) |
| AT118 | Run 모드의 경로·점수 분해·빠진 노트가 `KnowledgeInjected` 사실 값과 같다(화면이 다시 계산하지 않음, AT70 방식) | L2 |
| AT119 | 갱신 때 초점이 유지된다. 초점이 사라지면 안내가 보이고 자리를 지킨다. 창이 다시 보이면 바로 읽는다 | L1(화면) |
| AT120 | 키보드만으로 노드 이동, 초점 변경, 상세 열기가 된다. 축소 모션 설정이면 전환 애니메이션이 없다 | L1(화면) |
| AT121 | 텔레메트리에 노트 ID·제목·경로·프로젝트 이름이 실리지 않는다 | L1(화면) |
| AT122 | 실제 daemon에 붙인 화면에서 받은함 → 판단 → 원장 사실 → 화면 갱신이 왕복한다 | L3 |
| AT123 | (V2) 편집 저장은 기계 필드를 바꾸지 않는다. 동시에 텍스트 편집기로 고친 경우 저장하지 않고 차이를 보인다 | L2 |
| AT124 | (V3) 승격 대화상자가 반출 정책 위반을 보이고, 위반이면 버튼이 없다 | L1(화면) |

번역 8개 언어의 완전성은 AO의 기존 번역 시험이 덮는다.

## 12. 미결

| ID(가칭) | 미결 | 기본안 |
|---|---|---|
| OQ-V1 | 진입점을 전역 화면 하나로 할지, 프로젝트별 메뉴에도 둘지 | 전역 하나(KV-01). 프로젝트별 메뉴는 B10과 함께 후속 |
| OQ-V2 | 세 열 배치 하나로 충분한지, 방사형 "지도" 보기를 더할지 | 세 열 하나. 실측에서 길 찾기가 불편하면 더한다 |
| OQ-V3 | 앱 안 편집기(V2)를 둘지, 텍스트 편집기만 둘지 | **결정됨(2026-12-14 사용자): V2에 넣는다**(KV-12). 텍스트 편집기로 직접 고치는 길도 그대로 둔다 |
| OQ-V4 | 받은함에 OS 알림을 낼지 | 내지 않는다(KV-14) |
| OQ-V5 | "받은 기록"에 채택률 같은 수치를 보일지 | 보이지 않는다. 받은 것과 채택의 인과처럼 읽힌다 |
| OQ-V6 | `KnowledgeInjected`에 빠진 상위 노트를 남기는 비용(사실 크기) | 최대 5개, 노트 ID·점수·이유만(B14 0.2.0 7.1에 반영). 실측에서 사실 크기를 본다 |

## 13. Obsidian 그래프 뷰와 비교

| 항목 | Obsidian 그래프 뷰 | 이 설계 |
|---|---|---|
| 범위 | 볼트 전체 또는 현재 노트 주변 | 초점 이웃, 상한과 묶음 |
| 배치 | 물리 시뮬레이션(매번 조금씩 다름) | 세 열 순수 함수(같은 입력이면 같은 좌표) |
| 간선 | 타입 없는 링크 | 타입별 선 모양, 가중, 출처(frontmatter, 본문, 경로, 원장) |
| 상태 | 없음(태그로 흉내) | active, candidate, 재검증, 대체, 충돌. 투영 값 그대로 |
| 질문 | "무엇이 이어져 있나" | Q1~Q5. 특히 Run별 "왜 들어갔나, 왜 빠졌나" |
| 동작 | 노트 열기 | 판단 명령(확인, 예상 revision, UUID), V2 편집 |
| 안전 | 플러그인·HTML 실행 가능 | 본문은 신뢰하지 않는 글, 실행 없음 |
