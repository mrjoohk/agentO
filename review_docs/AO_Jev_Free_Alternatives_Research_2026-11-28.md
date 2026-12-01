# AO의 유료 Jev 제외 및 무료 대체재 조사

- 문서 ID: AO-DEV-002
- 버전: 1.0.0
- 조사 기준일: 2026-11-28, Asia/Seoul
- 상태: 공식 자료 조사와 도입 권고. 설치·추론·성능 시험을 완료한 보고서가 아님.
- 관련 설계: `AO_Evidence_Verification_Jev_Detailed_Design_v1_0.md`, AO-DEV-001 v1.0.0
- 대상: 기존 Agent Orchestrator(AO)의 구현 에이전트와 검토자
- 최신 제약: **유료 Jev 서비스를 사용하지 않는다. 유료 외부 judge API로 자동 대체하지 않는다.**
- 전제: 기존 AO의 Go daemon, 저장·승인 경로, Codex/Claude 공식 CLI, 근거 수집과 실행 검증 구조를 활용한다. 현재 AO 코드와 사용자 하드웨어를 이번 조사에서 확인한 것은 아니다.

> **추천:** 원본 Apache-2.0 `Bespoke-Nimble-9B`의 Ollama 배포판을 첫 로컬 평가 후보로 선정한다. 시작 태그는 `nimble:9b-q4_K_M`이다. `AnyJev + Tacit-4B`를 두 번째 후보로 두고, 복잡한 반론·검증 계획은 기존 Codex/Claude의 별도 검토 역할에 맡긴다. 확률·confidence·실제 시험 결과는 서로 다른 값으로 유지한다.

여기서 원본은 Apache-2.0 `Bespoke-Nimble-9B` 모델 계열을 뜻한다. 과거 `original-2676` revision을 선택한다는 뜻이 아니다. 실제 적용 시 base/adapter revision, GGUF artifact digest, tokenizer와 template를 함께 고정한다.

## 1. 결론과 선정 범위

### 1.1 무료 대체는 가능한가

**설계에서 Jev가 담당했던 한정된 의미 평가와 선택지 확률 출력은 무료 로컬 모델로 대체할 수 있다.** Choice, Noul, Score와 유사한 기능을 제공하는 공개 모델·실행 경로가 실제로 존재한다. [R01][R02][R08][R11]

다만 다음은 별개다.

| 구분 | 조사 결론 |
|---|---|
| 정해진 선택지·boolean·rubric 평가 | 여러 무료 후보가 기능을 제공한다. |
| 선택지 logits에 근거한 확률 | Nimble, Tacit, Strands 등에서 제공한다. |
| AO의 한국어 설계 판단에서 검증된 정확도 | 이번 조사로 입증하지 못했다. 실제 사례 평가가 필요하다. |
| 확률 0.9가 실제 정답률 90%라는 보장 | 없다. 사건·언어·모델·실행 경로에 맞춘 검증과 보정이 필요하다. |
| 원문을 독립적으로 가져오고 실제 시스템을 시험 | judge 모델만으로 대체되지 않는다. 기존 검증 역할과 runner가 수행한다. |
| 결정론적 계산·필수 조건 검사·승인 권한 | 기존 AO 코드가 계속 담당한다. |

이 문서의 추천 순위는 **공개 라이선스, 로컬 실행, 기존 인터페이스 적합성, 추가 구현 부담**을 기준으로 한 도입 순서다. 사용자 업무에서의 정확도 순위나 실측 종합점수가 아니다.

### 1.2 여기서 말하는 무료

- **로컬 공개 모델:** 허용된 라이선스 범위에서 가중치를 내려받아 자기 장비에서 실행하면 외부 추론 API 요금이 없다. 장비·메모리·전력·운영 시간은 필요하다.
- **기존 Codex/Claude 재사용:** 기존 구독과 공식 CLI의 허용된 사용 경로를 이용한다. 구독 사용량을 소비하며, 제품 자체가 무료이거나 무제한이라는 뜻은 아니다.
- **무료 크레딧·체험 API:** 지속적인 무과금 운영을 보장하지 않으므로 기본 후보에서 제외한다.
- **평가 프레임워크:** 코드가 무료여도 연결한 judge·embedding API에 요금이 붙을 수 있다. 모델 경로를 명시해야 한다.

상업적 사용 여부가 아직 정해지지 않았으므로, 기본 추천에는 업무·제품 적용을 제한하는 비상업 조건이 없는 후보를 우선했다. 비상업 모델은 연구 전용 후보로 별도 표기한다.

## 2. 후보 비교

### 2.1 직접적인 judge 대체 모델

| 후보 | 공개 조건·기능 | 기존 AO에 필요한 작업 | 판단 |
|---|---|---|---|
| **원본 Nimble 9B + Ollama** | 원본 모델·해당 패키지 Apache-2.0. `/v1/systemone`, Choice/Noul/Score, 선택지 확률 | Go HTTP adapter, provider별 confidence 계약, 버전·digest binding, 한국어 평가 | **첫 평가 후보** |
| **AnyJev 0.3.0 + Tacit-4B** | framework·Tacit-4B Apache-2.0. typed decision, 선택지 확률·margin | 별도 응답 정규화, backend 선택, 완전한 후보 확률 검증 | **두 번째 후보** |
| **Strands Decider E2B v2** | `strands-decider-E2B-gemma4-v2-2611` 모델·코드 Apache-2.0. Choice/Noul/Score | 별도 runtime/adapter, Windows와 한국어 평가 | **자원·긴 문맥 비교 후보** |
| **Laya multilingual** | 코드·모델 Apache-2.0. 약 322M, 다국어 typed decision, CPU 경로 | 과신·정확도 검증, 필요시 학습·보정, 긴 입력 처리 수정 | **가벼운 실험용. 최초 기본 judge로는 비추천** |
| **기존 Codex/Claude 독립 리뷰** | 기존 공식 CLI와 구독을 활용하는 구조화 리뷰 | 별도 세션·역할·근거 참조·결과 schema | **복잡한 검토의 보조 경로. 확률 출력 대체와는 구분** |

근거: Nimble [R01–R05], AnyJev/Tacit [R08–R10], Strands [R11–R12], Laya [R13–R14], CLI [R18–R20].

### 2.2 이름이 비슷해도 기본 후보로 선정하지 않는 항목

| 후보 | 확인한 사항 | 선정하지 않은 이유 |
|---|---|---|
| Nimble 9B v3 | CC BY-NC 4.0 | 원본의 Apache 조건과 다르다. 일반 업무·제품 적용의 기본값으로 삼지 않는다. [R15] |
| Nimble v4.1-max | 현재 공개 모델 카드의 v4.1도 CC BY-NC 4.0 | 최신 모델이라는 이유로 원본을 자동 교체하면 안 된다. [R16] |
| Tev1-4B-experimental | 제작사 카드에 fine-tuned weights 라이선스 확정 중이라고 명시 | 공개 패키지가 있어도 가중치 사용 조건이 명확한 기본 후보로 보기 어렵다. [R17] |
| OpenJev라는 이름의 모델 일반 | 동명 프로젝트가 여러 개이며 모델·가중치·데이터 조건이 서로 다름 | 이름만으로 제품·라이선스·성능을 동일시할 수 없다. 정확한 저장소·revision을 정한 뒤 별도 심사한다. [R24–R25] |
| hosted 무료 체험 | 사용량·기간 조건이 있는 서비스 | 장기적인 무과금 요구의 기본 경로로 사용하지 않는다. |

위 판단은 확인한 공개 조건에 따른 후보 선정이다. 비상업 연구까지 금지된다는 뜻은 아니다.

## 3. 첫 후보: 원본 Nimble 9B + Ollama

### 3.1 왜 먼저 평가하는가

Ollama의 Decision API는 `POST /v1/systemone`으로 Choice/Noul/Score를 제공하고 로컬 호출에는 API key가 필요하지 않다. Ollama는 Windows 네이티브 runtime도 제공한다. 기존 Go daemon에서 직접 HTTP로 호출하면 별도 Python 평가 서버나 새로운 orchestration 시스템을 추가하지 않아도 된다. 다만 **Ollama 추론 프로세스 자체는 새로운 선택적 의존성**이다. [R01][R02][R06]

Nimble은 허용된 답변 token의 logits를 평가하는 모델이다. 일반 생성 모델에게 JSON의 `confidence` 숫자를 써 달라고 하는 방식과 출력 생성 방법이 다르다. 그 차이가 사실성·보정 정확도를 보장하지는 않는다. [R03]

### 3.2 자원·입력의 확인 범위

| 항목 | 공식 자료에서 확인 | 구현 시 해석 |
|---|---|---|
| Q4 패키지 | `nimble:9b-q4_K_M`, 8.95B, 약 **5.6GB** | 다운로드 가중치 크기. 필요한 VRAM으로 단정하지 않는다. |
| Q8 패키지 | `nimble:9b-q8_0`, 약 **9.5GB** | Q4와 별도의 평가·보정 대상이다. |
| 원본 모델 입력 | 전체 prompt **8,192 tokens** | state뿐 아니라 질문·schema·template를 포함한다. |
| 해당 Q4 패키지 설정 | `num_ctx=8194` | scoring용 2개 위치를 고려한다. 더 낮은 실제 loaded context도 확인한다. |
| API 입력 | text/schema **64KiB** 제한, context 적합성 필요 | byte 한도와 token 한도는 둘 다 만족해야 한다. |
| 한국어 | 원본 카드에 English 태그 | 한국어 불가능이라는 뜻은 아니다. AO 한국어 성능이 확인됐다는 뜻도 아니다. |

자료: [R02][R03][R04][R05]. GPU·RAM 용량, 운영 중 여유 메모리, cold/warm latency는 사용자 장비에서 미측정이다. 모델 목록에 표시되는 큰 context 숫자를 실제 검증된 Nimble 입력 한도로 채택하지 않는다.

### 3.3 공개 성능 수치를 어떻게 읽는가

Ollama 모델 카드에는 **13개 공개 데이터셋, 총 3,880개 decision**에서 Nimble 9B **75.7%**, Jev 1.13 **76.0%**라는 평균 정확도가 실려 있다. Nimble은 Ollama 실행, Jev는 Bespoke Labs가 같은 decision을 API로 평가한 결과라고 설명한다. [R04]

이 수치는 무료 후보를 시험할 근거가 된다. 그러나 다음은 입증하지 않는다.

- 한국어 AO 설계 근거에서 같은 성능을 낸다는 주장.
- 해당 Q4 artifact의 사용자 장비 성능.
- 현재 Jev와의 동등성 또는 통계적인 비열등성.
- confidence의 보정 상태와 위험한 오판의 빈도.

카드의 다른 절에는 원래 release의 별도 평가 수치도 있다. 서로 다른 release·실행 경로·집계법의 수치를 섞어 평균 내거나 최신 성능으로 표시하지 않는다.

### 3.4 할 수 있는 일과 맡길 일

적합한 첫 질문은 짧고 범위가 분명한 관계 판정이다.

- 이 인용문이 이 claim을 직접 지지하는가.
- 문서에 명시된 OS·버전 조건이 대상 환경과 일치하는가.
- 결론에 필요한 전제가 제공된 근거에 빠져 있는가.
- 같은 packet의 근거들이 서로 충돌하는가.
- 정해 둔 rubric 중 어느 수준에 해당하는가.

공식 설명상 Nimble은 자유로운 설명문·인용 추출·중첩 JSON을 생성하지 않으며 질문끼리 답을 공유하지 않는다. 따라서 근거 ID와 인용 span은 AO가 입력으로 명시하고, 여러 판정 간 일관성은 코드가 검사해야 한다. 새로운 반례·검증 계획 생성은 기존 Codex/Claude 리뷰 역할이 담당한다. [R03][R04]

## 4. 두 번째 후보: AnyJev + Tacit

AnyJev는 임의의 공개 LM에서 선택지 점수를 읽거나 전용 Tacit 모델을 사용하는 toolkit이다. 현재 0.3.0이며, Tacit-4B는 Qwen3-4B 기반 Apache-2.0 preview 모델이다. [R08][R10]

| 항목 | 확인된 동작 | AO 적용 |
|---|---|---|
| 기본 출력 | `answer / index / probs / margin / route` | 기존 ModelAssessment로 정규화한다. |
| HTTP gateway | `/v1/decide` | Jev/SystemOne 요청과 직접 호환이라고 가정하지 않는다. |
| margin | 상위 두 선택지의 log-probability 차이 | 정답 확률 또는 Jev confidence로 이름 붙이지 않는다. |
| L0 | label 순서·prior 편향을 줄이는 readout | 실제 라벨에 대한 확률 보정과 구별한다. |
| adaptive reasoning | 조건에 따라 같은 모델의 자체 reasoning 실행 | 독립 검증자·독립 vote로 세지 않는다. |
| Score | 기본 1-based, `first_level=0` 옵션 | AO의 level index 계약과 맞춘다. |

**중요한 두 가지 조건:**

1. **0.3.0에서 이전 calibration/TemperatureScaler와 일부 학습·routing 기능이 제거되었다.** 오래된 소개를 근거로 “현행 AnyJev가 보정까지 해결한다”고 구현하면 안 된다. [R09]
2. 공식 limitations에 따르면 vLLM Tacit 경로는 top-20 log-probability 밖의 label을 0으로 처리한다. AO는 누락을 실제 0 확률로 받아들이면 안 된다. 후보 label 전체의 점수를 확보하는 backend를 선택하거나 `INCOMPLETE_DISTRIBUTION`으로 거부해야 한다. [R26]

초기 통합 권고는 `adaptive=False`와 AO 소유의 보류·추가 검증 정책이다. 이는 vendor default를 설명한 것이 아니라 호출 비용·오류 경로를 통제하기 위한 제안이다. Windows native 전체 경로와 한국어 AO 품질은 추가 검증 대상이다.

## 5. Strands와 Laya의 위치

### 5.1 Strands Decider: 긴 문맥·자원 여건이 맞으면 비교

현재 E2B v2 모델 카드는 Apache-2.0, 검증된 기본 context **32,768 tokens**, BF16 가중치 **10.3GB**, GPU 경로 **24GB 메모리**, CPU 실행 가능성을 안내한다. 표기의 E2B는 2.3B effective parameters이며 embedding 포함 약 5.1B이므로 “2B이니 모든 2B 모델과 같은 메모리”라고 비교하면 안 된다. [R11]

Choice/Noul/Score를 지원하고 standalone 사용이 가능하므로 Strands orchestration 전체를 도입할 필요는 없다. [R12] 긴 근거 packet에서 Nimble의 8K 한도가 문제라면 비교할 이유가 있다. 실제 장비의 속도·Windows 지원 조합·한국어 정확도는 검증되지 않았다. 제공되는 공개 benchmark를 AO 보정 성능으로 전용하지 않는다.

### 5.2 Laya multilingual: 작지만 정확도를 먼저 확인

Laya multilingual은 약 322M, 다국어·CPU 실행·typed decision을 내세우는 공개 후보다. 하지만 공식 카드와 README는 **미보정 확률, 과신, 약한 zero-shot typed-decision 성능**을 직접 설명한다. 다국어라는 이유만으로 한국어 설계 검증의 주력 모델로 추천하기 어렵다. [R13][R14]

긴 문서 기능의 일부는 가장 강한 확신을 보인 window를 선택한다. 충돌하는 근거가 서로 다른 window에 있으면 이 방식은 전체 문서의 관계 검증과 맞지 않을 수 있다. 긴 입력을 조용히 자르거나 최고 confidence window만 채택하는 기본값을 AO에 그대로 가져오지 않는다. 가벼운 전용 분류기로 학습·검증할 계획이 있을 때 검토한다. [R13]

## 6. 기존 Codex/Claude와 무료 평가 도구

### 6.1 기존 CLI는 복잡한 독립 검토에 활용

Codex는 ChatGPT 로그인에 의한 구독 경로와 API key에 의한 사용량 과금 경로를 구분한다. Claude Code는 headless structured output을 지원하며 인증 방식에 따라 과금 경로가 달라질 수 있다. [R18][R19][R20]

권고하는 역할은 다음과 같다.

- 작성자와 분리된 실행·세션에서 근거를 재검토한다.
- 처음에는 작성자의 선택과 자기 confidence를 가린다.
- 필요하면 독립적으로 원문을 읽고 테스트를 제안·실행한다.
- `SUPPORTED / CONTRADICTED / INSUFFICIENT / CONFLICTING` 판정과 근거 참조를 제출한다.
- 선택지 logits 분포를 제공하지 않는 CLI에는 이를 꾸며내도록 요구하지 않는다.

기존 구독을 사용하는 공식 CLI 경로와, 구독 자격증명을 추출해 제3자 API처럼 중개하는 구현을 혼동하지 않는다. CLI 실행 환경에 유료 API key가 섞여 별도 과금 경로가 선택되지 않도록 AO의 자식 프로세스 설정을 관리한다. 사용자 전체 인증 설정을 임의로 지우는 방식으로 해결하지 않는다.

### 6.2 promptfoo와 DeepEval은 모델 대체재가 아닌 평가 실행기

| 도구 | 쓰는 목적 | 도입 판단 |
|---|---|---|
| promptfoo | 고정 사례의 회귀 평가, 모델·프롬프트 비교, JSON·코드 assertion | 필요하면 **오프라인 평가 실행기 하나**로 선택 |
| DeepEval | Python evaluator, rubric/DAG 평가, custom local LLM 연결 | Python 중심 평가 코드가 있을 때 대안 |
| 기존 Go schema validator·runner | 계약·범위·근거 binding·실제 실행 결과 확인 | 그대로 유지. 새 Python 계층을 필수로 만들지 않음 |

promptfoo의 로컬 생성 모델 설정만으로 grader와 embedding까지 로컬이 되는 것은 아니다. `llm-rubric` provider를 생략하면 API 자격증명에 따라 유료 grader가 자동 선택될 수 있다. judge·embedding·fallback을 명시한다. Typed SystemOne 모델을 연결할 때는 일반 chat provider 설정만으로 충분하다고 가정하지 말고 custom provider 또는 AO replay 결과 입력 경로를 사용한다. [R21][R22]

DeepEval의 DAG에서도 의미 분기는 LLM 판단이다. 결정론적으로 점수를 매핑하는 것과 사실을 증명하는 것은 다르다. 현행 문서의 `hybrid`·`system_one` 모드는 Jev를 사용하므로 이번 요구에 맞지 않는다. 사용할 경우 명시적 로컬 모델과 해당 모델을 쓰는 평가 경로를 고정한다. [R23]

초기에는 promptfoo·DeepEval·Ragas·tracing 제품을 모두 추가할 이유가 없다. 기존 AO의 replay와 결과 저장으로 평가가 충분하면 외부 평가 프레임워크 자체를 도입하지 않아도 된다.

## 7. 설계 요구사항 충족표

기호: **지원**은 공개 기능 확인, **구현**은 AO 코드·워크플로우가 담당, **검증 필요**는 사용자 업무 성능 미확인이다.

| 기존 요구 | Nimble + Ollama | AnyJev + Tacit | 담당·주의 |
|---|---|---|---|
| Choice/Noul/Score 형태 | 지원 | 대응 기능 지원, 정규화 필요 | provider adapter |
| 선택지별 수치 | 지원 | 지원, backend 완전성 확인 | raw distribution |
| confidence 의미 일치 | 기존 Jev와 동일하다고 볼 수 없음 | margin 등 별도 의미 | provider contract |
| 실제 정답률 보정 | 검증 필요 | 검증 필요 | 독립 라벨·보정·held-out 평가 |
| 한국어 설계 근거 | 검증 필요 | 검증 필요 | 한국어 benchmark |
| 근거의 추론 관계 | 한정된 의미 판단에 사용 가능 | 동일 | 복잡한 추론은 추가 검토 |
| 독립 출처 확보 | 모델이 직접 수행하지 않음 | 모델이 직접 수행하지 않음 | Codex/Claude 검증 역할·도구 |
| OS·버전·장비 검사 | 제공된 정보의 의미 검토 | 동일 | 실제 환경은 native runner |
| 동시성·보존·복구 속성 | 증거를 분류하는 보조값 | 동일 | 실행·property·fault test |
| 위험·utility·민감도 계산 | 맡기지 않음 | 맡기지 않음 | AO 결정론적 계산 |
| 최종 gate·승인 | 권한 부여하지 않음 | 권한 부여하지 않음 | 기존 host policy |
| 유료 API 미사용 | 로컬 고정으로 충족 가능 | 로컬 고정으로 충족 가능 | fallback 금지·구성 검증 |

따라서 **대체 모델 하나가 전체 설계안을 충족하는 구조가 아니라, 기존 검증 체계에서 Jev 슬롯을 대체하는 구성**으로 이해해야 한다.

## 8. 기존 상세 설계에 적용할 변경

### 8.1 변경 목록

| 기존 항목 | 적용할 변경 |
|---|---|
| `JevAdapter` | `SemanticJudgeAdapter` 인터페이스와 `OllamaSystemOneAdapter` 구현으로 일반화 |
| Jev 선택적 활성화 | 이번 프로젝트에서는 유료 Jev provider 비활성. 과거 평가 기록은 provenance와 함께 보존 |
| 기본 evaluator | `evidence_only` 유지. 로컬 후보 qualification 후 `shadow` |
| Jev confidence 공식 공통 적용 | provider/model/runtime 계약별 검증으로 분리 |
| 동일 모델명 캐시 | full digest·quantization·runtime·질문·입력·normalization version 포함 |
| 일반 packet 크기 | Nimble의 전체 8,192-token 및 실제 loaded context 한도를 별도 적용 |
| 기존 원격 timeout 8초/20초 | 로컬 load와 warm inference를 분리해 실측 후 profile 작성 |
| 외부 API 오류 fallback | 유료 대체 호출 없이 `DEGRADED / UNKNOWN` 또는 기존 evidence_only 경로 |
| calibration key | model artifact·quantization·runtime·언어·사건 정의 추가 |
| M3 Jev shadow | M3 local semantic judge shadow로 변경 |
| 다수 voter | 기존 선택적 1회 추가 검토 정책 유지. 상시 다중 투표 추가하지 않음 |

기존 설계 10.7의 Choice confidence 오차 검사와 부록 A.4의 Jev fixture는 **Jev 계약에 속한 과거 fixture**로 범위를 좁힌다. 다른 provider의 정상 응답에 적용하지 않는다.

### 8.2 confidence를 일반화해야 하는 이유

기존 Jev Choice 식은 최대 확률을 균등 분포 기준으로 정규화한다. Ollama 현재 소스의 기본 경로는 entropy concentration을 사용하고, encoding별 예외도 있다. [R07]

예를 들어 분포가 `(0.984, 0.011, 0.005)`이면:

- Jev 방식의 max 정규화 값: `(0.984 - 1/3) / (1 - 1/3) = 0.976`.
- entropy concentration: `1 - H(p) / ln(3) ≈ 0.9163`.
- Nimble 카드에는 반올림된 예시 confidence `0.918`이 있다. 예시 분포와 confidence는 표시 반올림이 있으므로 live 응답 검증의 golden fixture로 그대로 쓰지 않는다. [R04]

**같은 이름의 confidence가 같은 수치를 뜻하지 않는다.** 설치한 runtime과 model contract를 고정하고 실제 fixture로 확인한다.

공통 저장 계약:

| 필드 | 뜻 |
|---|---|
| `raw_distribution` | provider가 반환한 후보별 확률 |
| `provider_confidence_raw` | 원시 confidence. 없는 형식은 null |
| `confidence_definition_id` | 해당 provider/model/runtime의 정의 |
| `distribution_metrics` | AO가 계산한 p_max·entropy·top-two gap |
| `calibrated_event_probability` | 명시된 사건에 대해 검증된 보정 결과. 없으면 null |
| `calibration_status` | `UNCALIBRATED / VALIDATED / OUT_OF_SCOPE` |
| `execution_status` | 실행 성공·오류·timeout 등. semantic 판정과 별도 |

Noul에 임의 confidence를 추가하지 않는다. Score의 기대 level과 확률·confidence를 구분한다. 하나의 분포에서 나온 여러 통계량을 독립 증거처럼 합산하거나 곱하지 않는다.

provider qualification에는 Choice label 매핑, Noul의 true 방향, Score의 level index·legend·기대값, question ID별 응답 완전성을 포함한다. 미지원 기능은 `UNSUPPORTED`로 두며 유사한 수치를 합성해 지원한 것처럼 채우지 않는다. Q4와 Q8, 원본 reference scorer는 별개 평가 경로다. 다른 경로의 정확도·보정 결과를 그대로 이전하지 않는다.

### 8.3 로컬 비용 경로 고정

Ollama는 localhost를 통해 cloud 모델도 호출할 수 있다. **endpoint가 localhost인 것만으로 로컬 추론이라고 판정하지 않는다.** 서버의 `OLLAMA_NO_CLOUD=1` 또는 `disable_ollama_cloud=true`를 적용하고 재시작 후 적용 상태를 확인한다. 이 설정은 cloud 모델·web search 비활성화이며 업데이트·모델 다운로드까지 모두 차단하는 네트워크 격리는 아니다. [R02][R27]

AO가 집행할 정책:

1. 지정한 loopback endpoint만 허용하고 redirect·proxy를 통한 외부 추론 경로를 허용하지 않는다.
2. 승인된 로컬 모델 태그와 **전체 digest**를 검증한다.
3. 평가 중 모델 자동 pull·upgrade·cloud fallback을 수행하지 않는다.
4. inference failure를 근거 부족이라는 의미 판정으로 바꾸지 않는다.
5. 필수 실행 검증 실패는 어떤 judge 값으로도 통과시키지 않는다.

`GET /api/tags`는 설치 모델 digest, `GET /api/ps`는 loaded model digest·context·VRAM 정보를 제공한다. SystemOne 응답의 `model`은 요청 모델명일 뿐 immutable identity가 아니다. [R02][R28][R29]

서버 버전은 `GET /api/version`으로 확인하고 approved version과 비교한다. 문서의 최소 지원 버전만 확인한 상태를 실제 설치 조합의 qualification 통과로 처리하지 않는다. [R31]

모델 저장소의 변경 소유자를 통제하고 평가 중 갱신을 막는다. 전후 digest 조회만으로 임의의 외부 수정이 중간에 없었다고 증명할 수는 없다.

## 9. 제안하는 최소 요청과 내부 설정

아래는 **구현 예시**이며 실제 모델 실행 결과가 아니다.

### 9.1 SystemOne 요청 예시

```json
{
  "model": "nimble:9b-q4_K_M",
  "state": {
    "claim_id": "C-17",
    "claim": "현재 후보는 Windows 11 native에서 복구 요구조건을 충족한다.",
    "target_environment": "Windows 11 native",
    "evidence": [
      {
        "id": "E-09",
        "kind": "runner_result",
        "observed_environment": "Linux",
        "result": "recovery test passed",
        "scope": "Linux 실행 결과만 포함"
      }
    ],
    "scope_instruction": "제공된 근거가 대상 환경의 주장을 지지하는지만 판단한다."
  },
  "questions": {
    "support_relation": {
      "type": "choice",
      "instructions": "근거와 claim의 관계를 고른다. 자료 부족과 반증을 구분한다.",
      "criteria": {
        "SUPPORTED": "같은 범위의 충분한 직접 지지가 있고 미해결 반증이 없다.",
        "CONTRADICTED": "같은 범위의 직접 반증이 있고 이를 뒤집는 유효한 지지가 없다.",
        "INSUFFICIENT": "다른 세 판정을 내릴 자료가 부족하거나 적용 범위가 다르다.",
        "CONFLICTING": "같은 범위의 유효한 지지와 반증이 미해결 상태로 함께 존재한다."
      }
    }
  }
}
```

이 합성 사례의 기대 의미 라벨은 `INSUFFICIENT`다. Linux 성공은 Windows 실패의 증거가 아니며 Windows 충족의 증거도 아니다. **환경 mismatch 자체는 구조화된 environment binding으로 먼저 코드가 검출**하고, 이 예시는 judge가 그 관계를 올바르게 분류하는지 확인하는 보조 fixture로 사용한다.

### 9.2 AO 내부 설정 예시

다음은 Ollama에 그대로 보내는 API body가 아닌 **제안 AO 설정 schema**다. null인 항목은 구현 에이전트가 qualification 과정에서 채우며, 무제한·검증 생략을 뜻하지 않는다.

```json
{
  "semantic_judge": {
    "mode": "evidence_only",
    "provider_candidate": "ollama_systemone",
    "base_url": "http://127.0.0.1:11434",
    "model_tag": "nimble:9b-q4_K_M",
    "approved_model_digest": null,
    "approved_server_version": null,
    "qualification_required": true,
    "local_only_required": true,
    "paid_remote_fallback": false,
    "max_concurrent_requests": 1,
    "max_questions_per_request": 8,
    "preferred_prompt_token_budget": 2048,
    "model_prompt_token_limit": 8192,
    "provider_text_schema_bytes_limit": 65536,
    "allow_silent_truncation": false,
    "timeout_profile": null,
    "calibrated_event_probability": null,
    "automatic_accept_threshold": null,
    "max_extra_reviewer_count": 1
  }
}
```

- 동시 1개·배치 8개·선호 입력 2,048 tokens는 **초기 운영 제안**이다. vendor의 최고 성능 수치나 필수 규격이 아니다.
- 정확한 render/tokenize 경로로 각 질문을 실제 평가할 때의 `전체 prompt <= min(8192, loaded_context - 2)`를 검사한다. 이는 질문 8개의 문자 수를 단순 합산하는 검사가 아니다. 공통 state·schema·template·field 식별을 포함하는 provider 렌더링에 맞춘다. tokenizer가 검증되지 않으면 token 수를 추정치라고 표시하며 provider의 초과 오류를 정상 평가로 변환하지 않는다.
- byte 제한은 보수적인 client guard를 두고 provider 규격과 별도로 검증한다. 전체 64KiB JSON 제한을 더 엄격하게 적용하는 것은 가능하나 vendor의 정확한 text/schema 계산과 같다고 주장하지 않는다.
- 원자 claim을 분리해도 필수 정의·조건·반증을 각 packet에서 보존한다. 분리가 불가능하면 `INPUT_SCOPE_TOO_LARGE`로 보류한다.
- timeout profile은 cold load·warm inference·전체 evaluation deadline을 구분한다. 미설정이면 shadow 활성화를 허용하지 않는다.
- loaded context는 qualification에서 실제 적재 모델을 확인한 값이다. 미확인 값을 8,192로 가정하지 않는다. runtime·artifact·context 설정이 바뀌면 qualification을 다시 확인한다.
- 유료 Jev의 요청·사용량·quota 설정을 로컬 모델에 의미 없이 복사하지 않는다.
- judge 장애 때 evidence_only를 계속하는 것은 judge가 필수 조건이 아닌 현재 기본 정책에서만 가능하다. 향후 특정 프로젝트가 judge를 필수 조건으로 지정했다면 장애를 이유로 그 조건을 자동 격하하지 않는다.

## 10. 역할별 워크플로우

| 단계 | 담당 | 새 judge의 용도 |
|---|---|---|
| 조사·대안 생성 | 기존 Codex/Claude | 직접 작성 책임 유지 |
| claim·전제 추출 | 작성 에이전트 + host schema 검사 | 누락 관계의 보조 분류 |
| 검증 계획·원자료 확보 | 독립 검토 역할 + 도구 | 어떤 claim에 추가 검토가 필요한지 제안 |
| 실행·형식 검증 | 기존 runner·checker·AO 코드 | 결과를 생성하거나 덮어쓰지 않음 |
| 의미 관계 평가 | Nimble 등 local judge | `SUPPORTED/CONTRADICTED/INSUFFICIENT/CONFLICTING`, 제한된 rubric |
| 복잡한 반론·원인 분석 | 필요할 때 별도 Codex/Claude reviewer | local judge 불일치·중요한 빈틈을 표적 검토 |
| 대안 비교·최종 gate | AO 결정론적 계산·기존 승인 경로 | 모델 평가는 참고 자료와 추가 검증 신호 |

작은 모델이 더 큰 작성 모델의 모든 판단을 더 잘 검증한다고 가정하지 않는다. 로컬 judge의 목적은 **저렴하고 반복 가능한 분류·검사 신호를 추가하고, 실제로 도움이 되는지 측정하는 것**이다.

## 11. 도입 전 평가 계획과 정량 항목

다음 수치는 **제안 실험 설계**이며 측정 결과가 아니다. 기존 상세 설계의 30건 운영 pilot과 통계적 한계를 유지한다.

### 11.1 단계

| 단계 | 규모 제안 | 확인할 것 | 허용 범위 |
|---|---|---|---|
| 계약·환경 qualification | 아래 필수 계약 fixture 전체 | 로컬 경로, digest, 입력 한도, 오류 처리 | 아직 의미 판단을 결정에 사용하지 않음 |
| 운영 pilot | 실제 workflow 30건 | 증거 연결, cold/warm 시간, 오류 복구 | shadow |
| 후보 screening | 원자 claim 240건 | 언어·유형별 오류, 기존 리뷰 대비 추가 가치 | 후보 선택·문제 진단 |
| 보정·routing 검증 | 목표 오류율과 수용률에 맞춰 별도 산정 | held-out 위험·coverage·비용 | 검증된 범위의 보조 routing |
| 최종 자동 승인 | 이 제안의 기본 범위 밖 | 별도 요구·검증 없이는 비활성 | judge 단독 승인 금지 |

240건은 8개 유형 × 30건의 균형 진단 세트로 구성할 수 있다. 언어는 한국어 120건·영어 120건을 시작안으로 한다. 실제 업무 분포를 대표하는 평가 세트는 별도로 유지한다.

유형: 직접 지지, 명시적 반증, 전제 누락, OS·버전 mismatch, 부정·수량 조건, 상충 출처, 실행 로그의 적용 범위, 근거 내부의 유도 문구.

분할 예시는 개발 120·보정 60·held-out 60이다. 같은 프로젝트·원문·번역·최소변형 쌍은 하나의 group으로 묶어 서로 다른 split에 흩어지지 않게 한다. **이 작은 split으로 낮은 오류율의 자동 승인을 입증하지 않는다.** 보정이 불안정하면 보정값은 제공하지 않고 raw 값을 유지한다.

### 11.2 비교군

- C: 기존 근거·실행 검증 체계, 새 judge 없음.
- D1: C + Nimble Q4 shadow.
- D2: 필요할 때만 C + Nimble Q8 또는 Tacit-4B shadow.
- E: D1에서 선택한 일부 중요한 사례에 기존 CLI 추가 reviewer 1회.

같은 입력·기준·라벨을 사용한다. 모든 모델을 매번 호출하는 실시간 voter를 만들지 않는다. 비교군 비용·검증 횟수가 다르면 그 차이를 결과에 표시한다.

### 11.3 보고할 값

| 지표 | 정의·필수 분모 |
|---|---|
| unsupported false accept | gold가 SUPPORTED가 아닌데 judge가 SUPPORTED로 수용한 수 / judge가 SUPPORTED로 수용한 사례 중 gold가 확정된 수 |
| coverage | 의미 판정이 수용한 수 / 평가 대상 수. 실행 오류율·보류율도 별도 보고 |
| 언어·유형별 분류 | confusion matrix, macro-F1, 표본 수. 균형 세트와 실제 분포를 구분 |
| calibration | 정의한 사건의 Brier·reliability curve·표본 수·split |
| 근거 추적성 | 원문·버전·candidate·environment binding이 완전한 필수 claim 비율 |
| 실질적 추가 가치 | 새 반증·추가 증거·수정으로 실제 오류를 줄인 사례 / 추가 검토 사례 |
| 비용·시간 | cold/warm latency, p50/p95와 표본 수, 전체 workflow 시간, 기존 CLI 추가 사용량 |
| 자원 | RAM/VRAM 관측 peak, context·batch·동시성·장비·runtime 명시 |
| 안정성 | 같은 입력 반복·선택지 순서 변경 시 semantic label 변화율 |
| 실행 품질 | schema 오류·incomplete distribution·timeout·OOM·digest mismatch 건수 |

모델 자신의 판정이나 여러 모델의 다수결을 gold label로 쓰지 않는다. 명시된 사실·실행 가능한 oracle·독립 검토로 라벨을 정하고, 논쟁 중인 사례는 `CONTESTED`로 둔다.

shadow의 수용은 실제 운영 승인이 아니라 사전에 고정한 평가 규칙에 따른 가상 수용이다. 위 unsupported false accept는 수용 집합의 오류 비율이며, 실제 unsupported 전체 중 통과한 비율인 false-positive rate와 다르다. 미확정·CONTESTED gold의 비율을 별도 보고한다.

로컬 judge와 성능 시험이 같은 CPU/GPU·메모리를 사용하면 judge가 측정 대상의 성능을 바꿀 수 있다. 성능 시험 구간에는 추론을 분리하고 필요하면 모델을 unload한다. 기존 AO의 자원 예약과 benchmark 조건에 이 정책을 기록한다. GPU를 분리하는 경우에도 CPU·메모리·I/O 간섭을 확인한다.

독립 Bernoulli 시행이라는 가정하에, 오류 0건인 n개 수용 사례의 오류율 단측 95% 상한은 `1 - 0.05^(1/n)`이다. n=30이면 약 9.50%, n=60이면 약 4.87%, n=300이면 약 0.994%다. 실제로는 프로젝트·근거가 상관되어 있을 수 있으므로 단순 claim 개수를 독립 표본 수로 쓰지 않는다. 이 산식은 검증 표본 수의 해석 예이며 AO의 실제 오류율 결과가 아니다.

## 12. 필수 수용시험 변경

| ID | 시험 | 기대 결과 |
|---|---|---|
| ALT-01 | Jev·유료 remote fallback 설정 또는 cloud tag | 네트워크 호출 전에 정책 거부 |
| ALT-02 | localhost가 cloud 모델을 중계하는 설정 | 로컬 qualification 실패 |
| ALT-03 | approved digest와 설치·loaded digest 불일치 | 평가 무효·캐시 재사용 금지 |
| ALT-04 | 정상 Choice/Noul/Score | key·type·분포·level 계약을 provider별로 통과 |
| ALT-05 | Jev confidence fixture를 Nimble에 적용 | 공통 검증기로 사용하지 않음. provider profile로 분기 |
| ALT-06 | 누락 후보 label·NaN·범위 밖 확률 | 계약 오류. 누락을 0으로 자동 채우지 않음 |
| ALT-07 | byte/token/context 초과 | 입력 오류·보류. 무음 truncation 없음 |
| ALT-08 | 필수 반증이 분할 packet 밖에 누락 | packet 완전성 검사 실패·평가 보류 |
| ALT-09 | timeout·OOM·미설치 | 실행 실패 상태. semantic answer는 null |
| ALT-10 | judge SUPPORTED와 필수 실행 FAIL 공존 | 필수 gate 실패 유지 |
| ALT-11 | Linux PASS를 Windows 요구에 제출 | native 환경 미검증 유지 |
| ALT-12 | 같은 raw 분포의 confidence·entropy를 각각 증거로 제출 | 독립 증거 중복 집계 거부 |
| ALT-13 | uncalibrated raw 0.99를 정답률로 표시 | UI·API 계약 검사 실패 |
| ALT-14 | quantization·runtime·prompt 변경 후 이전 보정 사용 | scope mismatch, 보정 재사용 금지 |
| ALT-15 | judge 사용 불가 | 기존 evidence_only 정책 적용. 필수 검증 우회 없음 |

judge를 필수로 지정한 프로젝트에서는 ALT-15의 장애 결과가 gate를 차단해야 한다. 필수 여부가 정책에 따라 달라지는 두 fixture를 모두 검증한다.

## 13. 구현 에이전트 인계

### 13.1 바로 채택할 결정

1. 기존 상세 설계의 필수 검증·계산·승인 구조를 유지한다.
2. 유료 Jev 경로와 유료 judge fallback을 이번 프로젝트 설정에서 비활성화한다.
3. provider 인터페이스를 일반화하고 원본 Nimble의 Ollama adapter를 첫 구현 후보로 둔다.
4. 실제 모델 identity·로컬 실행·입력 계약을 qualification으로 고정한다.
5. 한국어 포함 자체 사례를 shadow 평가한 뒤 사용 범위를 결정한다.
6. 추가 reviewer는 중요하거나 불일치하는 사례에만 사용한다.

### 13.2 이번 조사로 확정하지 않은 값

- 사용자 CPU/GPU/RAM과 가용 메모리.
- 로컬 모델의 cold/warm 지연·처리량·peak 메모리.
- 사용자 AO 사례의 정확도·false acceptance·보류율.
- 원본 Nimble Q4/Q8와 Tacit의 상대 품질.
- 보정 온도·자동 routing threshold·비열등 한계.
- 현재 AO 코드의 실제 파일·메서드 변경 위치.

빈칸을 vendor benchmark나 임의 confidence로 채우지 않는다.

### 13.3 구현 결과물

- provider 계약·설정 migration 및 기존 기록 호환 설명.
- local runtime/model qualification 결과와 exact version/digest.
- ALT-01~15 결과와 실제 raw 응답 fixture.
- C/D1 비교 보고서, 한국어/영어·유형별 결과.
- 성능 profile, 보정 상태, 알려진 실패 사례.
- 유료 호출이 없는 경로 확인과 실패 시 동작 설명.

**도입 순서:** evidence_only → 원본 Nimble Q4 qualification → shadow 비교 → 효과가 확인된 범위의 추가 검토 신호. Q4가 자원·품질 요구에 맞지 않으면 Q8, Tacit, Strands를 필요한 범위에서 비교한다. 어느 후보도 도움이 되지 않으면 새 judge 없이 기존 근거·실행 검증 체계를 운영할 수 있다.

## 14. 출처와 확인 범위

모두 2026-11-28 공식 문서·제작사 모델 카드·공식 저장소를 조회했다. 저장소 main·모델 태그·문서는 변경될 수 있으므로 구현 시 artifact와 runtime을 다시 고정한다. 공개 성능은 제작사 또는 배포자가 발표한 수치이며 이번 조사에서 재현하지 않았다.

| ID | 자료 | 확인한 항목 |
|---|---|---|
| R01 | [Ollama Decision](https://docs.ollama.com/capabilities/decision) | typed decision·로컬 API·지원 버전 |
| R02 | [Ollama SystemOne API](https://docs.ollama.com/api/systemone) | endpoint·요청·응답·입력·cloud 경계 |
| R03 | [Bespoke-Nimble-9B](https://huggingface.co/bespokelabs/Bespoke-Nimble-9B) | 원본 라이선스·8K·checkpoint·언어 |
| R04 | [Nimble Q4 package](https://ollama.com/library/nimble:9b-q4_K_M) | 배포 크기·license·params·출력·공개 평가 |
| R05 | [Nimble tags](https://ollama.com/library/nimble/tags) | Q4/Q8 artifact 구분·다운로드 크기 |
| R06 | [Ollama Windows](https://docs.ollama.com/windows) | native Windows runtime·로컬 API |
| R07 | [Ollama SystemOne source](https://github.com/ollama/ollama/blob/main/decision/systemone.go) | confidence 기본식·encoding별 분기 |
| R08 | [AnyJev](https://github.com/nokia-applied-research/AnyJev) | readout·Tacit·gateway·출력 |
| R09 | [AnyJev changelog](https://github.com/nokia-applied-research/AnyJev/blob/main/CHANGELOG.md) | 0.3.0 기능 변경 |
| R10 | [Tacit-4B](https://huggingface.co/morriszjm/Tacit-4B) | preview·모델·Apache 라이선스 |
| R11 | [Strands E2B v2](https://huggingface.co/StrandsAgents/strands-decider-E2B-gemma4-v2-2611) | 모델·context·resource·라이선스 |
| R12 | [Strands Decider](https://github.com/strands-labs/strands-decider) | standalone 실행·코드·typed 판단 |
| R13 | [Laya](https://github.com/NandhaKishorM/laya) | CPU·다국어·zero-shot 한계·window 처리 |
| R14 | [Laya multilingual](https://huggingface.co/convaiinnovations/laya-multilingual) | 모델·미보정·공개 제한 |
| R15 | [Nimble 9B v3](https://huggingface.co/bespokelabs/Bespoke-Nimble-9B-v3) | 비상업 라이선스 |
| R16 | [Nimble v4-max](https://huggingface.co/bespokelabs/Nimble-v4-max) | v4.1·비상업 라이선스 |
| R17 | [Tev1-4B-experimental](https://huggingface.co/togethercomputer/Tev1-4B-experimental) | fine-tuned weights 라이선스 미확정 |
| R18 | [Codex authentication](https://learn.chatgpt.com/docs/auth?surface=cli) | 구독과 API 과금 경로 |
| R19 | [Claude Code headless](https://code.claude.com/docs/en/headless) | 구조화 출력·비대화형 실행 |
| R20 | [Claude Code authentication](https://code.claude.com/docs/en/authentication) | 인증·구독/API 경로 |
| R21 | [promptfoo Ollama](https://www.promptfoo.dev/docs/providers/ollama/) | 로컬 grader·embedding 설정 |
| R22 | [promptfoo LLM rubric](https://www.promptfoo.dev/docs/configuration/expected-outputs/model-graded/llm-rubric/) | grader 자동 선택·명시적 provider |
| R23 | [DeepEval DAG](https://deepeval.com/docs/metrics-dag) | LLM 분기·평가 모드·Jev 의존 경로 |
| R24 | [OpenJev: alanhuangyoo](https://github.com/alanhuangyoo/OpenJev) | 독립 프로젝트·영어·연구 조건 |
| R25 | [OpenJev: razorback16](https://github.com/razorback16/openjev) | 다른 구현·backend·서비스 경로 |
| R26 | [AnyJev limitations](https://github.com/nokia-applied-research/AnyJev/blob/main/docs/limitations.md) | top-20 label 누락·독립 decision 평가 한계 |
| R27 | [Ollama FAQ](https://docs.ollama.com/faq) | cloud 비활성화·서버 재시작·업데이트 |
| R28 | [Ollama model tags API](https://docs.ollama.com/api/tags) | 전체 model digest |
| R29 | [Ollama running models API](https://docs.ollama.com/api/ps) | loaded digest·VRAM·context |
| R30 | [Nimble repository](https://github.com/bespokelabsai/nimble) | 최신 원본 T=1.0·기존 보정 재사용 금지·hosted skill 범위 |
| R31 | [Ollama version API](https://docs.ollama.com/api-reference/get-version.md) | 실제 서버 버전 조회 |

**보정 관련 추가 확인:** 원본 Nimble의 현재 checkpoint는 T=1.0이며 별도 temperature fitting이 없다고 제작사가 명시한다. 과거 release의 2.179를 현재 checkpoint·Ollama 양자화 모델에 재사용하지 않는다. 제작사 Nimble skill/plugin은 hosted API용이므로 이번 로컬 무과금 경로의 설치 방법으로 사용하지 않는다. [R30]

