# Core Engineering 스킬

## 스킬 개요

문제 정의부터 단위기능(UF) 도출, 검증 계획까지의 설계 프로세스를 제공합니다. 요청에 필요한 단계만 선택하고 이미 수락된 산출물은 재사용합니다. 작은 수정·문서화에 전체 REQ→IF→UF 파이프라인을 새로 요구하지 않습니다.

## 언제 사용하는가

- 새로운 기능이나 모듈 개발을 시작할 때
- 요구사항이 불명확하거나 이해관계자 간 의견이 불일치할 때
- 시스템 아키텍처 설계 또는 리팩토링 시
- 테스트 및 검증 전략을 수립해야 할 때
- 후속 스킬에 필요한 설계 입력이나 수락 기준을 보완할 때

## 입력

- 문제 설명 또는 기능 요청
- 기존 요구사항 문서 (보유 시)
- 이해관계자 입력 및 제약 조건
- 기술적/비기능적 제약사항

## 출력물

| 단계 | 파일 | 설명 |
|:---:|---|---|
| 1 | `problem_statement.md` | 문제 배경, 발생 맥락, 영향 범위 기술 |
| 2 | `clarification_log.md` | 모호성 해결을 위한 Q&A 목록 |
| 3 | `assumptions_and_constraints.md` | 제약 조건, 경계 조건, 가정 기록 |
| 4 | `requirements.md` | 기능/비기능 요구사항 (REQ 블록 형식) |
| 5 | `if_list.md` | 통합기능(IF) 목록 및 시스템 경계 다이어그램 |
| 6 | `if_decomposition.md` | IF별 서브기능 분해 및 의존성 그래프 |
| 7 | `uf.md` | 단위기능(UF) 상세 정의 (I/O 컨트랙트 포함) |
| 8 | `evaluation_plan.md` | 테스트 계획, 커버리지 목표, 회귀 임계값 |
| 8 | `evidence_pack/` | 증거 팩 디렉토리 구조 제안 |

## 슬래시 명령 예시

### 1. 문제 정의에서 요구사항까지 (Stage 1-4)
```
/core-engineering
"실시간 이미지 처리 파이프라인에서 프레임 드롭이 발생하고 있다.
Stage 1~4를 수행하여 problem_statement.md, clarification_log.md,
assumptions_and_constraints.md, requirements.md를 작성하라.
REQ 블록에는 수치 수락 기준(Given/When/Then + 임계값)을 포함하라."
```

### 2. IF 도출에서 UF 분해까지 (Stage 5-7)
```
/core-engineering
"requirements.md를 입력으로, Stage 5~7을 수행하라.
통합기능(IF) 목록과 IF→UF 분해 결과를 작성하고,
각 UF 블록에 I/O 컨트랙트와 검증 계획을 포함하라."
```

### 3. 검증 계획 수립 (Stage 8)
```
/core-engineering
"uf.md를 기반으로 Stage 8을 수행하라.
unit/integration/e2e 테스트 계획과 evidence_pack/ 구조를 제안하라.
회귀 임계값을 수치로 명시하라."
```

### 4. 최소 차이(Minimal Diff) 리팩토링
```
/core-engineering
"src/pipeline/processor.py의 중복 할당을 제거하라.
동작은 변경하지 말고, 패치(diff) 형식으로만 출력하라.
출력이 동일함을 보장하는 단위 테스트를 추가하라."
```

## 다른 스킬과의 연결

- **uf-chain-validator**: Stage 7 완료 후 UF 체인 검증
- **uf-if-debug-mapper**: Stage 6~7 완료 후 디버그 맵 생성
- **ci-evidence-automation**: Stage 8 완료 후 증거 팩 자동화
- **agent-orchestration**: 전 단계에서 에이전트 역할 분담

### 전형적인 플로우
다음은 전체 설계를 선택했을 때의 의존 관계 예시입니다. 후속 작업은 필요한 선행 산출물이 수락된 뒤 시작하며, 같은 단계의 독립 항목은 병렬 실행할 수 있습니다. 메인이 공유 정본·대장을 쓰고 파일별 writer 한 명과 메인 포함 런타임 한도를 지킵니다.

1. core-engineering: Stage 1~8 완료 → 설계 산출물 생성
2. uf-chain-validator: UF 간 의존성 검증
3. uf-if-debug-mapper: 디버그 매핑 및 추적성 확보
4. ci-evidence-automation: 자동화된 증거 팩 생성

## 8단계 설계 프로세스 상세

### Stage 1 — 문제 정의 (Problem Definition)
문제의 배경과 발생 맥락을 1~3문장으로 명확히 기술하고, 영향 범위를 파악합니다.

### Stage 2 — 문제 검토 & 명확화 (Problem Review & Clarification)
모호한 용어, 경계 조건, 이해관계자 요구사항을 명확히 합니다. Q&A 형태로 기록하여 추후 참조할 수 있도록 합니다.

### Stage 3 — 문제 상세화 (Problem Elaboration)
제약 조건 (성능, 메모리, 정확도), 경계 조건 (입력 범위, 극단값), 가정 (명시적 기록, 나중에 검증)을 정의합니다.

### Stage 4 — 요구사항 도출 (Requirements Elicitation)
기능 요구사항과 비기능 요구사항을 REQ 블록 형식으로 작성합니다. 각 요구사항은 테스트 가능한 수락 기준을 포함해야 합니다.

**REQ 블록 구조:**
- ID: 고유 식별자 (REQ-001, REQ-002, ...)
- Context: 배경 및 동기
- Inputs/Outputs: 타입과 해당하는 단위·범위 명시, 해당 없으면 N/A와 이유
- Constraints: 성능, 메모리, 정확도 등
- Acceptance Criteria: 관측 가능한 Given/When/Then 결과; 정량 목표는 수치 임계값, 그 외 참·거짓·형식·집합 조건
- Tests: 단위/통합/E2E 테스트 계획
- Evidence: 증거 아티팩트 경로

### Stage 5 — 통합기능(IF) 도출 (Integration Function Identification)
시스템 경계를 정의하고, 외부 인터페이스 (API, HW 인터페이스)를 명시합니다. 각 IF에 대해 입력·출력·제약·연관 REQ를 기술합니다.

### Stage 6 — 통합기능 분해 (IF Decomposition)
각 IF를 서브기능으로 분해하여 의존성 그래프를 작성합니다. 분해 기준은 단일 책임 원칙(SRP)과 테스트 가능성입니다.

### Stage 7 — 단위기능(UF) 도출 (Unit Function Definition)
각 UF를 UF 블록 형식으로 정의합니다. I/O 컨트랙트에 타입과 관련 제약을 명시하고, 단위·형태(shape)·좌표계가 무관하면 N/A와 이유를 적습니다. 관련 엣지 케이스 및 실패 모드를 나열합니다.

**UF 블록 구조:**
- UF-ID: 고유 식별자 (UF-001, UF-002, ...)
- Parent IF: 상위 IF 참조
- Goal: 단일 책임을 한 줄로 기술
- I/O Contract: 입력/출력 형식, 단위, 범위
- Algorithm Summary: 핵심 알고리즘 1~3줄
- Edge Cases: 극단값, null, overflow 등
- Verification Plan: 테스트 명령, 커버리지 목표
- Evidence Pack Fields: 수집할 메타데이터

### Stage 8 — 검증 & 증거 계획 (Verification & Evidence Planning)
변경 동작과 위험에 맞는 단위/통합/E2E 검사를 선택하고 기존 검사를 재사용합니다. 재사용할 증거 팩이 필요하면 구조를 정의하며, 작은 변경은 기존 검사 로그나 직접 확인 기록으로 검증할 수 있습니다. 정량 목표에는 수치 임계값을 설정합니다.

## 핵심 개념

### REQ 블록 (Requirements Block)
기능 요구사항 또는 비기능 요구사항을 체계적으로 정의하는 템플릿입니다. 각 REQ는 반드시 테스트 가능한 수락 기준을 포함해야 합니다.

**예시:**
```
- ID: REQ-001
- Context: 이미지 파이프라인의 프레임 드롭 현상을 해결하기 위함
- Inputs: 카메라 프레임 (720p, 30fps)
- Outputs: 처리된 프레임 (720p, 30fps)
- Constraints: 지연 시간 <= 33ms (95th percentile)
- Acceptance Criteria: Given 연속 30초 스트림, When 처리 실행, Then 프레임 드롭 < 1%
- Tests: unit, integration, e2e
- Evidence: reports/performance.csv, evidence_pack/runs.yaml
```

### IF 블록 (Integration Function Block)
시스템 인터페이스를 정의하는 템플릿입니다. Producer와 Consumer 간의 계약을 명시합니다.

### UF 블록 (Unit Function Block)
개별 기능 단위를 정의하는 템플릿입니다. I/O 컨트랙트를 명시적으로 정의하여 통합과 테스트를 용이하게 합니다.

## 실행 규칙

1. **테스트 가능성**: 수락 기준은 관측·검증 가능해야 합니다. 정량 목표는 수치로, 그 외는 참·거짓·형식·집합 조건으로 표현합니다.
2. **I/O 명시성**: 타입과 관련 제약을 명시합니다. 무관한 단위·형태·좌표계·범위는 N/A와 이유를 적고 값을 만들어 채우지 않습니다.
3. **토큰 절약**: 파일 경로와 심볼 참조를 우선; 대용량 코드 블록 금지
4. **증거 기반**: 수락·성능·정확도에 영향을 주는 주장에는 검사·관측·출처 등 관련 근거가 필요합니다. 측정 조건·단위를 보존하며 일상적인 설명마다 별도 artifact를 만들지는 않습니다.
5. **가정 명시**: 정확성·범위·위험에 영향을 주는 가정과 검증 시점을 기록하고, 검증한 사실과 구별합니다.
6. **산출물 위치**: 사용자 지정과 기존 정본 위치를 우선합니다. 위치가 없는 신규 프로젝트에만 설계 `rd/`, 보고서 `reports/`를 선택형 기본값으로 사용합니다.
7. **설계 갈림길**: 불확실성·영향·비용에 비례해 후보를 비교합니다. 모든 선택에 harness·변이 검사를 일괄 요구하지 않습니다.
8. **실행 의존성**: 필요한 선행 산출물의 수락 조건을 만족한 작업만 시작합니다. 독립 항목은 같은 단계에서도 병렬 실행할 수 있으며, 메인이 파일별 단일 writer·공유 정본과 대장·메인 포함 전체 런타임 한도를 조정합니다.
9. **기존 통제**: 프로젝트의 필수 승인·검증·스키마·증거 요건을 유지합니다. 이 기본값으로 기존 통제를 소급 완화하지 않습니다.

## 설계 갈림길 규칙

설계 갈림길 = 합리적인 규칙·알고리즘이 둘 이상이고 실제 입력에서 득실이 갈리는 곳(넘칠 때 너비 나누기, 어느 하한을 지킬지,
반올림, 대체 경로 등). 후보별 구현에 투자하기 전에 중요한 불확실성을 줄입니다.

1. **범위 확인**: 최적화·일반화는 승인된 요청 안에서 수행합니다. 중요한 선택은 기존 결정 체계에, 작고 되돌릴 수 있는 선택은 짧은 근거로 남깁니다.
2. **비례적 비교**: 위험이 낮으면 논리·기존 시험·작은 예제로 비교합니다. 알고리즘 득실·성능·정확도 주장이나 재작업 비용이 크면 작은 비교 도구를 만듭니다. 실제 입력에 좌우되는 결과는 대표 데이터를 우선하고, 없으면 적절한 합성·불변식 검사와 한계를 밝힙니다. 보호된 데이터 접근 권한을 새로 만들지 않습니다.
3. **선택형 병렬 탐침**: 독립 후보의 위임 이점이 있을 때만 메인이 준비된 작업·가용 슬롯으로 인원을 정합니다. 메인 포함 한도를 지키고 각 worker는 고유 탐침 폴더만 쓰며 공유 정본은 읽기 전용입니다.
4. **근거로 결정**: 수락 기준에 중요한 속성을 비교하고 정량 속성은 수치로 확인합니다. 선택·근거·남은 불확실성을 기록하고 기존 탐색 시험을 재사용합니다. 추가 시험·변이·검토는 위험과 기존 필수 게이트에 맞춥니다.
5. **검토 메모 처분**: 메인이 주장의 성격에 맞는 근거로 판단합니다. 경험적 득실은 가능한 대표 측정, 논리·형식 선택은 계약 인용·직접 확인·작은 예제로 뒷받침할 수 있습니다(`fresh-eyes-auditor` Delta D4).

## 설계 프로세스 요약표

| Stage | 단계명 | 담당 스킬 | 주요 출력물 |
|:---:|---|---|---|
| 1 | 문제 정의 | core-engineering | problem_statement.md |
| 2 | 문제 명확화 | core-engineering | clarification_log.md |
| 3 | 상세화 | core-engineering | assumptions_and_constraints.md |
| 4 | 요구사항 도출 | core-engineering | requirements.md (REQ 블록) |
| 5 | IF 도출 | core-engineering | if_list.md |
| 6 | IF 분해 | core-engineering | if_decomposition.md |
| 7 | UF 도출 | core-engineering | uf.md (UF 블록) |
| 8 | 검증 계획 | core-engineering + ci-evidence-automation | evaluation_plan.md, evidence_pack/ |

## 품질 검증 체크리스트

- [ ] 요구사항에 관측 가능한 수락 기준이 있고 정량 목표는 수치, 그 외는 참·거짓·형식·집합 조건을 사용하는가?
- [ ] I/O 컨트랙트에 타입과 관련 제약이 있으며, 무관한 필드는 N/A와 이유로 구분했는가?
- [ ] 모든 가정(Assumption)이 명시적으로 기록되어 있는가?
- [ ] UF-ID와 IF-ID의 연결 관계가 명확한가?
- [ ] 중요한 수락·성능·정확도 주장에 관련 근거가 있고 미검증 가정은 구별되는가?
- [ ] 선행 수락 조건·파일별 단일 writer·전체 런타임 한도와 기존 필수 통제를 지켰는가?
