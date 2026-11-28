# Delta round [n] 처분표 — [변경 한 줄] ([요청 ID])

- 일시: YYYY-MM-DD HH:MM / 회차: [n] / 검토: [관점별 n기 | 고침 확인(비독립)]
- 보고 파일: [round<n>_<관점>.md 경로 목록]
- 앞 회차 처분표: [경로 | 없음] — D5 재발 대조를 마친 뒤 이 회차를 띄웠는가: [예 | 첫 회차]

| ID | 심각도 | 요지 | 처분 | 근거(계약·관측·인용·측정) | 시험·변이 | 대장 | 재발 |
|---|---|---|---|---|---|---|---|
| D1-①-01 | HIGH | [한 줄] | FIXED | [고친 곳 file:line] | [시험 이름 / 변이 ID] | F-xxx | NEW |
| D1-①-N01 | 메모 | [한 줄] | ACCEPTED-AS-DESIGN | [주장에 맞는 계약·예제 또는 대표 측정·조건·한계] | N/A(사유) | D-xxx 또는 N/A(대장 미사용) | — |
| D1-②-02 | MEDIUM | [한 줄] | DEFERRED | [영향 · 비차단 사유 · 해제 조건] | N/A(사유) | F-xxx(deferred) 또는 N/A | NEW |
| D2-①-01 | MEDIUM | [한 줄] | FIXED | … | … | F-xxx | RECURRING(D1-①-N01) |

- 처분: FIXED · DEFERRED(영향·사유·해제 조건) · ACCEPTED-AS-DESIGN(주장에 맞는 근거 필수) ·
  REJECTED-MISQUOTE / REJECTED-JUSTIFIED / REJECTED-TRIVIAL (기각 근거는 `reference/triage_protocol.md`)
- 재발: NEW · RECURRING(앞 회차 ID) — RECURRING 은 대장 notes 에도 앞 회차 ID 를 적는다.
- 메인이 공유 처분표·대장을 쓴다. worker는 인용 대조·검증 결과를 읽기 전용으로 반환할 수 있다.
- 무관한 시험·대장 필드는 N/A와 이유를 적는다. 근거가 부족한 항목을 채택·해소로 기록하지 않는다. 필요한 입력이 미수락이면 관련 작업만 보류하고 독립 작업은 계속한다.
- INFO는 다음 관련 checkpoint 처리 기본이다. 필수 기준 실패·권한·데이터 위험은 표기와 별개로 즉시 메인에게 라우팅한다. WARN도 해당 위험이 없을 때 영향·사유·해제 조건을 기록해 비차단 보류할 수 있다.

## 판단 근거
- [채택·기각·보류의 핵심 근거 요약]
