# F12 worker 읽기 격리 검토

작성일: 2026-11-16 (KST)  
대상: B12 4차 실측에서 찾은 F12(`b12_runbook.md` 8절). 관리 worker(Codex)가 작업 트리 밖의 소유자 정보를 읽었다.  
범위: 사용자 PC(Windows 11, Codex 0.169.0-alpha.11.1, `[windows] sandbox = "elevated"`). 시험은 `C:\Users\user\.ao-e2e\acltest`에 만든 시험 폴더에서 했고, 끝난 뒤 지웠다.

## 1. 확인한 사실

### 1.1 AO가 Codex에 주는 권한

- AO의 Codex 어댑터는 권한 모드 `auto`를 승인 `on-request` + sandbox `workspace-write`(turn에는 `sandboxPolicy: {type: workspaceWrite}`)로 넘긴다(`backend/internal/adapters/chatdriver/codexappserver/driver.go` 678행 근처, `conversation.go` 416~439행).
- Codex는 이것을 권한 프로필로 바꾼다. 4차 T01 세션 기록의 `permission_profile`:
  - 파일 시스템 루트 **읽기**
  - 작업 트리, `%TEMP%`, `/tmp` **쓰기**
  - 네트워크 제한
- 그래서 "작업 트리 밖은 읽기만"이고, 읽기 제한은 없다.

### 1.2 Windows elevated sandbox의 동작

- 명령은 별도 로컬 계정 `CodexSandboxOffline`/`CodexSandboxOnline`(그룹 `CodexSandboxUsers`)으로 돈다. `whoami` 결과는 `desktop-ccpd2ti\codexsandboxoffline`.
- "루트 읽기"는 ACL로 구현된다. Codex가 사용자 폴더의 하위 폴더마다(`Documents`, `Desktop`, `AppData`, `.codex`, `.claude`, `.ao-e2e` 등) `CodexSandboxUsers`에 `ReadAndExecute` 허용을 직접 건다. 사용자 폴더 자체(`C:\Users\user`)와 그 바로 아래 파일(`.gitconfig`, `.claude.json`)에는 걸지 않는다.
- 작업 트리에는 세션마다 `Modify` 허용을 직접 건다. 이 허용은 세션이 끝나도 남는다.
- K:는 ACL이 없는 파일 시스템(exFAT)이라 모든 파일을 누구나 읽는다.

### 1.3 sandbox 계정이 읽을 수 있는 것 (내용은 출력하지 않고 읽힘만 확인)

| 경로 | 결과 | 의미 |
|---|---|---|
| `~\.codex\auth.json` | 읽힘 | Codex 로그인 정보 |
| `~\.claude\.credentials.json` | 읽힘 | Claude Code 로그인 정보 |
| `~\.ao-e2e\data\ao.db` | 읽힘 | 관리 실행 원장(모든 Run의 사실, 소유자 메모, 리뷰 지적) |
| `~\.ao-e2e\data\managedrun\config.json` | 읽힘 | 소유자 설정(검증 프로필과 검사 경로) |
| `~\.ao-e2e\data\managedrun\<프로젝트>\validation\logs\` | 읽힘(4차 T01이 실제로 읽음) | 기준선·후보·통합 검증 로그 |
| `~\.ao-e2e\data\worktrees\<다른 태스크>` | 읽힘 | 병렬 태스크의 진행 중 작업 |
| `K:\...` 전체 | 읽힘 | 소유자 검사 스크립트, 다른 프로젝트 |
| `~\.gitconfig`, `~\.claude.json` | 막힘 | 사용자 폴더 바로 아래 파일 |

네트워크는 막혀 있다. 하지만 worker가 읽은 내용은 모델 대화(공급자 쪽)로 들어간다. 그래서 로그인 정보가 읽힌다는 것은 노출 경로다. 4차의 worker는 로그인 정보를 읽지 않았고, 소유자 설정·검증 로그·원장·검사 스크립트만 읽었다.

### 1.4 막는 방법이 실제로 동작하는지

시험 폴더로 확인한 것:

1. **직접 거부 ACL**: `CodexSandboxUsers`에 `ReadAndExecute` 거부(하위 상속)를 건 폴더는 sandbox에서 "액세스가 거부되었습니다". 상위에서 상속된 허용보다 거부가 이긴다.
2. **Codex 권한 프로필의 `deny`**: `config.toml` 형식 `permissions.<이름>.filesystem = {":root"="read", "<경로>"="deny", "<경로>"="write"}` + `default_permissions="<이름>"`. sandbox에서 그 경로가 막혔다.
   - 구현은 1과 같은 거부 ACL이다(`Read` 거부 2개).
   - 세션이 끝나도 남아서, 프로필 없이 실행한 다음 명령도 막혔다.
3. **상위 거부 + 자기 작업 트리**: 작업 트리들의 상위 폴더에 읽기 거부를 걸었다. 세션 프로필이 한 작업 트리에 쓰기를 주면, Codex가 그 폴더에 거는 명시적 `Modify` 허용이 상속된 거부보다 앞선다.
   - 자기 작업 트리는 읽기·쓰기가 된다.
   - 다른 작업 트리는 막힌다.
   - 다만 쓰기 허용이 세션 뒤에도 남으므로, 한 번 쓰인 작업 트리는 이후 세션에서도 읽힌다.
4. **관리 정책**: Codex는 `%ProgramData%\OpenAI\Codex\requirements.toml`(또는 레지스트리 `SOFTWARE\Policies\OpenAI\Codex\RequirementsPath`)의 `[permissions.filesystem] deny_read`를 모든 세션에 강제한다. 세션 설정으로 바꿀 수 없다. 관리자 권한이 필요한 시스템 설정이라 이번에는 시험하지 않았다.

## 2. 방안 비교

| 방안 | 막는 것 | 장점 | 한계 | 할 일 |
|---|---|---|---|---|
| A. 실측 환경에 거부 ACL | AO 데이터 폴더의 `managedrun\`, `ao.db*`, `worktrees\`(자기 것 제외), C:로 옮긴 소유자 검사 폴더 | 지금 바로 되고 시험으로 확인됨. AO·Codex를 고치지 않는다. 검증은 사용자 계정으로 돌아 영향 없음 | Codex elevated sandbox에만 해당. 데이터 폴더를 새로 만들 때마다 걸어야 함. 한 번 쓰인 작업 트리는 계속 읽힘. K:(exFAT)의 파일은 막을 수 없음 | `b12.ps1 setup`에 `icacls` 단계 추가. 검사 스크립트를 `C:\Users\user\.ao-e2e\owner\checks`로 옮김 |
| B. 로그인 정보에 거부 ACL | `~\.codex\auth.json`, `~\.claude\.credentials.json` | 노출 경로가 가장 큰 곳을 막는다. sandbox 명령은 이 파일을 쓸 일이 없다 | 사용자 보안 설정 변경이라 사용자가 직접 결정·실행. Codex 갱신이 ACL을 다시 쓸지는 확인 필요 | 사용자가 `icacls`로 거부 추가(명령은 5절) |
| C. AO가 권한 프로필을 넘김 | AO 데이터 폴더, 소유자가 등록한 경로, 다른 작업 트리, 로그인 정보 | 제품 차원의 해결. 사용자 설정 없이 관리 세션마다 적용 | AO Codex 어댑터 수정(현재 예전 형식 `workspace-write`만 보냄). 앱 서버 프로토콜 확인 필요. Codex 버전 의존 | AO 쪽 작업(B15 범위). `permissionProfile` 지원 확인 → 관리 세션에 거부 항목이 든 프로필 |
| D. 관리 정책 `deny_read` | 위 경로 전부, 이 PC의 모든 Codex 세션 | 세션이 바꿀 수 없다 | 관리자 권한의 시스템 설정. 사용자의 다른 Codex 사용에도 적용 | 사용자 결정 |
| E. 별도 OS 계정의 daemon | AO 데이터 전체 | 가장 강함 | 설치·운영이 무겁다. worker가 같은 계정 아래 돌면 효과 없음 | 배포 설계 때 |
| F. 알려진 한계로 둠 | 없음 | 비용 없음 | "숨은 검사"는 실측 수단이 못 되고, 로그인 정보 노출 경로가 남는다 | 문서화만 |

## 3. 권고

1. **B를 바로**(사용자가 직접): 로그인 정보 두 파일에 sandbox 그룹 읽기 거부. 이번 검토에서 가장 큰 위험이고, AO와 무관하게 이 PC의 모든 Codex sandbox 명령에 해당한다.
2. **A를 B12 실측 환경에**: `setup`이 데이터 폴더의 `managedrun\`, `ao.db`·`-wal`·`-shm`, `worktrees\`에 `CodexSandboxUsers` 읽기 거부를 건다. 소유자 검사는 C:의 `owner\checks`로 옮겨 같은 거부를 건다. 그러면 수리 경로 실측(5차)이 다시 의미가 있다. 걸린 거부는 `setup` 출력과 런북에 남긴다.
3. **C를 제품 과제로**: AO가 관리 worker 세션에 거부 항목이 든 권한 프로필을 넘긴다. 대상은 데이터 폴더, 소유자 검사 경로, 다른 작업 트리, 알려진 로그인 정보 경로다. 지금의 예전 형식 sandbox 설정은 읽기를 제한할 수 없다.
4. D와 E는 배포 형태가 정해질 때 다시 본다.

Claude worker(ACP)는 아직 쓰지 않았다. Claude Code의 Windows sandbox는 다른 구조라 따로 확인해야 한다.

## 4. 남는 한계

- 한 번 쓰인 작업 트리는 Codex가 건 쓰기 허용이 남아 이후 세션에서도 읽힌다. 실측 사이에 데이터 폴더를 새로 만들면 문제없다.
- K: 같은 ACL 없는 드라이브의 파일은 어떤 방법으로도 sandbox 읽기를 막지 못한다. 소유자 정보는 NTFS에 둔다.
- 거부 ACL은 sandbox 명령에만 해당한다. Codex 에이전트 프로세스 자체(사용자 계정)는 자기 로그인 정보를 읽는다. 이것은 정상 동작이고 모델 대화로 보내지 않는다.

## 5. 사용자가 실행할 명령 (B, 결정 뒤)

로그인 정보 파일에 sandbox 그룹 읽기 거부를 더한다. 기존 권한은 바꾸지 않는다.

```bat
icacls "%USERPROFILE%\.codex\auth.json" /deny "CodexSandboxUsers:(R)"
icacls "%USERPROFILE%\.claude\.credentials.json" /deny "CodexSandboxUsers:(R)"
```

되돌리기: `icacls "<파일>" /remove:d CodexSandboxUsers`. 적용 뒤 Codex로 평소 작업이 되는지 확인한다(Codex 에이전트 프로세스는 sandbox 계정이 아니라 영향이 없을 것으로 본다. 시험은 하지 않았다).

## 6. 실측 환경 적용 (권고 A, 2026-11-16)

`b12.ps1`에 넣은 것:
- `setup`: `b12\checks`를 `C:\Users\user\.ao-e2e\owner\checks`로 복사한다. 설정의 검사 경로(`{{CHECKS_DIR}}`)를 그곳으로 쓴다. `data`와 `owner` 폴더에 `CodexSandboxUsers` `ReadAndExecute` 거부(하위 상속)를 건다(`Set-SandboxIsolation`, 이미 있으면 그대로, 그룹이 없으면 건너뜀).
- `isolation-check`: Codex sandbox 계정으로 다음을 읽어 본다. 파일 내용은 출력하지 않는다.
  - 소유자 설정, `ao.db`, `worktrees` 목록, 소유자 검사 → 거부 기대
  - 프로젝트 복제본 `README.md` → 읽힘 기대

결과(4차 데이터 폴더에 적용): `isolation-check` 5건 모두 기대대로. 세션과 같은 조건의 모의 시험(거부된 `data\worktrees` 아래 새 폴더에 쓰기를 주는 프로필):
- 자기 폴더의 읽기·쓰기, `python` 실행은 됐다.
- 소유자 설정과 원장은 막혔다.
- 4차 때 쓰인 작업 트리(`b12-sample-1`)는 Codex가 남긴 쓰기 허용 때문에 여전히 읽혔다(4절의 한계). 실측마다 새 데이터 폴더를 쓰면 문제없다.
- 모의 시험의 `git`은 sandbox 계정이 저장소 소유자와 달라 "dubious ownership"으로 실패했다. 거부를 걸지 않은 복제본에서도 같았고, 4차 실제 세션 기록에는 이 오류가 없다. 실제 세션은 AO가 넘기는 git 환경을 쓰므로 격리와 무관한 차이로 보지만, 실제 worker 세션으로는 아직 확인하지 않았다(5차 실측).

남은 것: 로그인 정보 두 파일의 거부(사용자 결정, 5절 명령), AO 제품 수정(권고 C), Claude worker 확인.

## 7. 5차 실측에서 찾은 것과 고친 것 (2026-11-16)

- 6절의 모의 시험은 `cmd`로만 했다. 실제 Codex는 명령을 PowerShell로 돌린다. 데이터 폴더 전체 읽기 거부는 작업 트리 위 폴더의 목록 읽기까지 막아, PowerShell이 `C:\`에서 시작하고 `Set-Location`이 거부됐다. 재현하고 고쳤다.
  - `data`, `data\worktrees`, `data\worktrees\<프로젝트>`에 `CodexSandboxUsers` 목록 허용(`ListDirectory, ReadAttributes, ReadExtendedAttributes, ReadPermissions`, 상속 없음)을 더했다.
  - 이름은 보이고 내용은 막힌다.
  - sandbox PowerShell이 작업 트리에서 정상으로 돌았고, `isolation-check`(사용하지 않은 작업 트리의 파일로 확인)를 통과했다.
- 그사이 worker들은 권한 상승을 요청했고 Codex 자동 검토가 23건을 모두 승인해 sandbox 밖에서 명령이 돌았다(`b12_runbook.md` F14). 읽기 거부는 sandbox 안의 명령에만 해당하므로, **권한 상승이 자동 승인되는 한 격리는 우회된다.** 권고 C(AO가 권한 프로필을 넘김)와 함께 관리 worker의 권한 상승을 막는 결정이 필요하다(AO 권한 모드 `auto` → Codex 승인 정책).