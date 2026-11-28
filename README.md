# 프로젝트 시작 팩

기본은 가벼운 작업 흐름이다. 사용자 요청을 완료하는 데 필요한 지침만 읽고, 추적·감사 체계는 해당 프로젝트에서 필요할 때 선택한다.

## 시작

1. 새 프로젝트에는 AGENTS.md, GLOBAL_RULES.md와 링크 대상인 policies/TRACEABILITY.md를 함께 복사한다. 정책 파일은 tracked가 필요할 때만 읽는다. 기존 프로젝트에는 필요한 지침을 기존 파일에 병합하며 덮어쓰지 않는다.
2. 프로젝트 사실을 지속적으로 공유할 필요가 있으면 PROJECT_RULES.template.md를 채워 PROJECT_RULES.md로 저장한다. 모든 항목을 채우기 위한 질문부터 시작하지 않는다.
3. 작은 작업은 메인이 직접 수행한다. 독립 태스크가 유용하면 서브에이전트를 사용하고, 메인이 공유 파일·통합·검증을 책임진다.
4. 버전 관리·검사 명령은 프로젝트 환경에 맞게 사용한다. 작업을 시작하기 위해 자동으로 git init이나 새 채팅을 만들지 않는다.

## 포함된 스킬 배포본

새 프로젝트에는 숨김 폴더를 포함한 이 팩의 내용을 복사한다. `.claude/skills/`와 `.agents/skills/`에 각각 21개 스킬을 포함한다. engineering_pipeline 15개, agent_orchestration 2개에 repo-doc-writer·cursor-task-formatter·code-reviewer·project-summarizer를 연결했다. 도메인 감사와 Office·제안서 스킬은 필요할 때 라이브러리 설치기로 추가한다.

두 폴더는 라이브러리 정본에서 만든 배포본이다. 라이브러리의 `scripts/build_project_template.py`로 갱신하고 `--check`로 누락·차이를 확인한다. `skills-manifest.json`에는 소스 경로와 텍스트 줄바꿈을 정규화한 SHA-256이 있다. 배포본의 사용자 수정·추가 파일은 자동으로 지우지 않는다. 이미 사용하는 프로젝트에는 전체 팩을 덮어쓰지 말고 필요한 지침을 병합하거나 설치기의 충돌 검사를 이용한다.

스킬은 필요한 태스크에서만 읽는다. 전체 설계 파이프라인과 추적 규약을 매 요청마다 실행하지 않는다. 도구 사용 권한은 현재 런타임과 태스크 범위를 따른다.

## 선택형 추적 모드

감사 근거·요청 이력이 필요한 프로젝트는 workflow_mode: tracked 또는 기존 필수 규약을 사용한다. 이때만 [TRACEABILITY.md](policies/TRACEABILITY.md)를 읽고 아래 도구를 설치한다.

| 자료 | 용도 |
|---|---|
| graph/edges.csv | 발견·결정·매핑의 빈 대장 |
| graph/checks_config.template.json | 실제 프로젝트에 맞춰 채울 검사 예제 |
| tools/graph_checks.py | 설정된 무결성 검사 |
| [tools/ledger_query.py](tools/ledger_query.md) | 기본 open·지정 ID·관련 항목만 읽기 전용 조회 |
| logs/files.jsonl, logs/prompts.jsonl | 기존 v2 호환 append-only 로그 |
| tools/worklog/ | 로그 스키마·검증기 |

검사 설정은 실제 경로로 채우거나 사용하지 않는 검사를 제거한 뒤 graph/checks_config.json으로 저장한다. 로그는 메인이 작업 단위로 모아 기록하고 마감 시 한 번 검증한다. known_open 등록은 결함 해결이나 전체 품질 통과를 뜻하지 않는다.

```powershell
python -B tools/ledger_query.py
python -B tools/ledger_query.py --id F-001 --related --format md
```

조회는 ID 발급·대장 수정을 하지 않는다. 도구 내부에서는 CSV 전체를 검증하고 해시를 계산하지만, 에이전트에는 필터·페이지 결과만 전달한다. 페이지 사이 원본 해시가 바뀌면 다시 조회한다.

## 선택형 UF 뷰

`uf.md`가 정본이며 `uf_split/`은 요청이나 프로젝트 규약이 선택했을 때만 생성한다. 필요하면 설치된 uf-designer의 `scripts/uf_views.py rd/uf.md`를 사용한다. 생성 뷰가 있으면 `--check`로 원본·뷰·소유권 메타데이터의 무결성을 확인한다. 일반 작업에서 뷰가 없으면 SKIP이며, 프로젝트가 필수로 지정한 경우만 `--check --required`를 사용한다. 자세한 계약은 설치된 uf-designer의 `references/uf_views.md`를 따른다.

기존 빈 디렉터리·로그는 선택형 시작 자원으로 유지한다. 모든 프로젝트가 이를 복사하거나 사용해야 하는 것은 아니다. rd/, reports/, review_docs/, output_docs/는 새 문서를 만들 때의 관례이며 사용자 지정·기존 정본을 옮기는 근거가 아니다.
