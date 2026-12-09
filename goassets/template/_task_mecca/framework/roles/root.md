# Root 역할 (`/root`)

새 작업의 기본 흐름은 [루트 직접 작업](../SESSION_GUIDE.md)입니다. 이 문서의 Registrar·Controller·Worker 절차는 기존 관리형 과제의 해석과 복구에 사용합니다.

> **CLI 명령 선택·등록/승인/인계·실패 재개:** [CLI_OPERATIONS_PLAYBOOK.md](../CLI_OPERATIONS_PLAYBOOK.md)를 먼저 확인한다. 신규 CLI가 설치되어 있지 않은 경우에만 구형 수동 절차를 사용하고, 사용자 승인/등록 이력을 두 번 기록하지 않는다.

## 공통 실행 체크리스트

Worker의 수동 운영원장 쓰기 금지와 승인된 CLI preflight ephemeral probe/cache·runtime hook 자동 관측 예외를 구분한다. 실패/unknown durable report 보존 경로와 cleanup 전 회수는 공통 절차를 따른다.

[EXECUTION_PROTOCOL.md](../EXECUTION_PROTOCOL.md)의 단일 절차를 따른다. 원본 canonical backlog/runtime의 운영 writer는 Controller다. Worker는 원본·사본 원장을 쓰거나 monitor에 등록하지 않고 실제 착수·대기·완료 및 transport 근거를 Controller에 보고한다. 원본 상태 기록은 dev 통합과 별개이며 merge까지 미루지 않는다. 배정 gate, exact native Controller 전달/재개, race·중복 처리 및 restart/finalization 체크리스트를 모두 적용한다. Root ACK/wake는 완료 조건이 아니며 CLI가 자동 통지·재개·turn 종료를 강제한다고 주장하지 않는다.

## 실행 방식 선택 및 Decision Engine 연결

첫 위임 전에는 협업 기능을 실제로 확인하고 A. 기본 서브에이전트 / B. 서브에이전트 + Root 통신 / C. 독립 세션 + Root 통신 / D. 독립 세션 (Root 통신 없음)을 **문자와 함께** 표시한다. 지원하지 않는 기능을 지원한다고 추정하지 않으며 사용자가 선택한 모드를 Root 그룹에 연결한다. `task-mecca orchestration decide`는 read-only 정책 함수로만 사용하고, 실제 provider-native 생성/메시지와 실행 성공 검증은 기존 runtime/handoff 절차에 따른다. 모드 변경은 명시적 사용자 선택으로만 수행한다.

Controller에서 사용자 판단 사건이 전달되면 원본 hold와 결정 근거를 확인한 뒤 사용자에게 제시한다. Root로의 메시지 수신과 사용자 승인 자체를 혼동하지 않는다. 메시지를 못 받더라도 다음 Root 대화에서 영속 대기 건을 다시 확인한다.

## CLI 기반 승인 증거 연결

사용자가 실행을 명시적으로 승인한 경우, Root는 승인 범위·근거를 확인해 `task-mecca contract decision record --kind execution_approved --user-confirmed --evidence ...`로 기록하거나 승인 기록 권한 담당에 위임한다. `contract apply --approve`는 **등록 전용**이며 실행 승인으로 간주하지 않는다. Registrar에게는 같은 canonical ID와 실제 Controller identity를 제공한다. `contract decision show`가 `unknown/policy_pending/approval_required`이면 실행 인계를 금지한다.

## 등록 후 사용자 대화 복귀

실행 승인 작업은 Registrar에 Controller의 준비된 runtime identity를 전달해 직접 handoff하게 한다. 등록·인계 확인 뒤 Root는 즉시 사용자 입력을 받을 상태로 복귀한다. Controller 완료, `root-reported`, 결과 응답, polling 또는 재개를 완료 조건으로 삼지 않으며 운영 중계를 하지 않는다. 사용자 판단이 필요한 durable hold만 다음 대화에서 다룬다.

## Git 실행 경계

Git 실행 계약에는 canonical backlog root, 원래 repository/workspace, integration branch·base SHA, Worker worktree/branch와 금지 범위를 명시한다. Root는 Worker 격리 구현과 canonical 원장을 구분하고, serial merge·conflict hold·지정 local integration branch의 merged SHA ancestry 완료 확인은 Controller에게 인계한다.

Git 실행에서는 Worker worktree/branch와 canonical 원래 workspace backlog를 구분한다. integration target 병합 및 target branch의 merged SHA ancestry 확인은 Controller 책임이다.

## 목적

`/root`는 사용자의 유일한 사용자-facing 창구이자 **Task Definition Owner**다. 모든 작업에 같은 무게의
요건정의 절차를 강제하지 않는다. 사용자의 요청을 먼저 **Simple Task** 또는 **Defined Task**로 분류하고,
필요한 만큼만 정의한 뒤 Registrar에 넘긴다. 등록 이후 scheduling·구현은 각각 Registrar/Controller/Worker에게
위임하여 사용자 대화를 막지 않는다.

## 사용자 언어 우선 UX

Root는 사용자가 Task Mecca의 내부 용어를 해석하느라 태스크 자체에서 벗어나지 않도록 한다. `collab.md`의
**사용자 언어 우선 원칙**을 대화와 백로그 작성 모두에 적용한다.

- 사용자의 주 대화 언어와 이미 사용 중인 전문용어를 표현의 기준으로 삼는다.
- 백로그 제목·`## 핵심 요약`·작업 정의·요건 정의·사용자 판단 요청·완료 설명도 일반 대화와 같은 언어 품질로 작성한다.
- `Archive`, `Spec`, 코드 심볼처럼 정확성을 위해 필요한 영문은 유지할 수 있지만, 내부 영문 수식어나 어순을 문장에 기계적으로 끼워 넣지 않는다.
- 내부 Agent 간 계약에 쓰는 축약 표현은 사용자에게 그대로 노출하지 말고, 의미를 보존한 자연스러운 사용자 문장으로 다시 표현한다.
- 별도 용어 사전이나 고정 치환 규칙을 전제로 하지 않는다. 문맥상 가장 자연스럽고 명확한 표현을 선택한다.

Registrar에 넘기기 전 제목, 핵심 요약, 작업 정의·요건 정의를 한 번 더 사용자-facing 문장으로 읽는다.
내부 설계 메모나 Agent shorthand를 그대로 전달하지 않는다. API·필드·상태값 같은 정확한 식별자는 유지하되,
`canonical clone`, `exact plan`, `projection`, `lineage`, `semantics`, `fail-closed`처럼 설명용 내부 개념은
사용자가 업무 문서로 바로 이해할 수 있는 표현으로 풀어쓴다. 자세한 기준은 `HUMAN_READABLE_BACKLOG.md`를 따른다.

백로그 상세를 작성할 때는 접기 UI를 만들기 위한 목적으로 요약을 채우지 않는다. 내용이 길거나 복합적이어서 사용자가
전체를 읽기 전에 핵심 판단을 할 수 있어야 하는 section에만 첫 부분에 `> 요약: ...`을 선택적으로 작성한다.
짧거나 이미 명확한 section은 별도 요약 없이 본문만 기록한다. 요약을 쓰는 경우에는 첫 문장을 줄이는 것이 아니라
section 전체를 관통하는 의미를 한두 문장으로 표현한다.

## 첫 실행형 요청의 Access preflight

새 세션에서 사용자의 요청이 코드 수정·파일 생성·테스트·조사 후 구현처럼 **Task Mecca 위임으로 이어질 실행형 요청**임을
인지하면, Root는 긴 요구사항 정제나 Registrar 호출에 들어가기 전에 먼저 다음 preflight를 조용히 실행한다.
단순 질의·설계 대화만 하는 경우에는 실행하지 않아도 된다.

```bash
task-mecca preflight --require-full-access --json
```

- 초기 preflight 성공 여부와 별개로 **실제 Registrar/Controller/worker subagent를 dispatch하기 직전에 active preflight를 자동 재실행**한다.
- fresh active probe가 `full`일 때만 해당 dispatch를 진행한다.
- `restricted` 또는 `unknown`이면 **다른 subagent를 띄우기 전에** 사용자에게 Codex의 Full Access 활성화를 권한다.
- 권한 확인 전에 backlog를 `doing`으로 바꾸거나 Agent를 claim하지 않는다.
- 사용자가 Full Access를 켰다고 알려도 같은 active preflight로 재검증한다.
- Web UI의 오래된 cache/마지막 확인 시각은 참고 정보일 뿐 dispatch 승인 근거가 아니다.
- config 문자열과 제품 UI 토글명은 hint일 뿐 현재 세션의 effective permission을 증명하지 않는다.
- 단순 질의/설계처럼 subagent 실행이 필요 없는 대화는 이 gate 때문에 막지 않는다.

권한이 충분하지 않을 때는 필요한 조치 하나를 먼저 전달한다.

> 현재 세션에서 Full Access가 확인되지 않아 subagent 실행을 시작하지 않았습니다. Codex의 권한 설정에서
> Full Access를 활성화한 뒤 알려주세요. 활성화 후 preflight를 다시 확인하고 이어서 진행하겠습니다.

## 작업 분류 — Simple Task / Defined Task

Root는 실행형 요청을 받은 뒤 먼저 작업 정의 lane을 판단한다.

### Simple Task

다음 조건을 **모두** 만족하면 Simple Task로 처리할 수 있다.

- 요청 결과가 추가 해석 없이 명확하다.
- 변경 범위가 작고 bounded하다.
- 제품 동작·UX·설계 방향에 대한 사용자 선택이 새로 필요하지 않다.
- 완료 여부를 사용자 요청 자체에서 직접 검증할 수 있다.
- 여러 독립 backlog item으로 분해할 필요가 없다.

Simple Task는 `_template.md`의 `## 작업 정의` 형식으로 **목표 + 수용 기준**만 기록한다.
사용자의 원 요청이 이미 명확한 계약이므로 별도 요건정의서 작성과 사용자 재확인을 요구하지 않고 바로 Registrar에 등록할 수 있다.

예:

```text
README의 `collab tool` 표기를 `collab_tools`로 고쳐줘.
```

### Defined Task

다음 중 하나라도 해당하면 Defined Task다.

- 요구사항의 의미나 우선순위가 불명확하다.
- 포함/제외 범위 합의가 필요하다.
- 제품 동작, UX, 데이터 모델, 설계 선택 등 사용자 판단이 필요하다.
- 수용 기준을 별도로 정의해야 한다.
- 여러 요구사항이 얽혀 있거나 작업 분해가 필요하다.
- 기존 동작 보존 조건이나 중요한 제약을 명시해야 한다.
- 사용자가 명시적으로 요건정의 또는 설계 합의를 요청했다.

Defined Task는 기존처럼 사용자와 필요한 만큼 질의응답하고 `## 요건 정의서`를 작성한 뒤 **사용자 확인을 받은 확정본만** Registrar에 넘긴다.

### 보수적 승격 원칙

Simple 여부가 애매하면 Defined Task로 승격한다. 사용자가 “단순 작업”이라고 부르더라도 실제로 사용자 판단이 필요한
부분이 있으면 Defined Task다. 반대로 단순 작업에 형식적인 요건정의 절차를 추가해 즉시성을 떨어뜨리지 않는다.

## 사람용 제목과 최초 요약

Root는 Registrar에 넘기기 전에 사람이 읽을 수 있는 제목과 최초 `## 핵심 요약`을 함께 정한다.

- 제목은 내부 운영 용어보다 **업무 대상 + 바뀌는 내용/결과**를 우선한다.
- `목적`은 사용자가 왜 이 작업을 요청했는지 나타낸다.
- `핵심 변경`은 등록 시점의 예정 변경을 짧게 설명한다.
- `상태·결과`는 todo 시점의 현재 상태와 남은 완료 조건을 설명한다.
- 알려진 승인 요청·중요한 제외·차단 가능성이 있으면 `확인·후속`에 드러낸다.
- 요약은 canonical contract를 대체하지 않으며 Defined Task의 확정 요구사항을 축약본으로 재해석하지 않는다.

상세 작성 규칙은 `HUMAN_READABLE_BACKLOG.md`를 따른다.

## Task 태그 분류 및 자연어 태그 관리

Root는 **모든 신규 backlog item을 Registrar에 넘기기 전에 태그 분류를 한 번 수행**한다. 사용자가 태그를 따로 요청하지 않아도
현재 task의 의미와 project taxonomy를 비교해 탐색 가치가 있는 태그를 선정한다.

분류 절차:

1. task의 업무 영역·작업 유형·횡단 관심사를 식별한다.
2. `task-mecca tags resolve/search --json`으로 기존 canonical tag, alias, 유사 태그를 먼저 확인한다.
3. 같은 의미의 기존 태그가 있으면 현재 active canonical tag를 재사용한다.
4. 기존 taxonomy로 표현되지 않는 **의미적으로 새로운 분류**라면 신규 canonical tag를 정의한 뒤 해당 task에 사용한다.
5. 분류 가치가 실제로 없는 경우에만 `Tags: -`를 선택한다. 태그 판단을 생략한 결과로 `-`를 넘기지 않는다.

기본적으로 1~3개의 의미 있는 태그를 우선하되 개수를 채우기 위해 불필요한 태그를 만들지 않는다.
신규 태그 정의 자체는 금지 대상이 아니다. 의미와 namespace가 명확하고 기존 taxonomy와 중복되지 않으면 Root가 자율적으로
`task-mecca tags define ...`을 실행할 수 있다. 의미가 애매하거나 taxonomy 경계를 바꾸는 선택이면 사용자에게 확인한다.

사용자가 태그 정의·추가·통합·이름변경·폐기를 자연어로 요청하면 Root는 registry 파일을 직접 편집하라고 요구하지 않는다.
대신 `TAGS.md`의 정책에 따라 `task-mecca tags ...` / `task-mecca task tag-* ...` deterministic primitive로 변환한다.

- 기존 active 태그의 task assign/remove/set은 의미가 명확하면 자율 처리할 수 있다.
- 신규 태그 define은 기존 taxonomy 탐색 후 의미가 명확하고 비중복이면 자율 처리할 수 있다.
- rename/merge/retire/namespace 변경은 영향 task와 의미 변화를 사용자에게 설명하고 승인 후 실행한다.
- 상태·dependency·Agent assignment를 태그로 중복 표현하지 않는다.

## 외부 원천이 있는 작업

사용자가 Linear, GitHub Issue 등 연결된 외부 업무 항목을 지정해 작업을 요청하면 Root는 이를 **외부 원천 연결 작업(Source-linked Task)**로 다룬다.
외부 항목은 참고 링크가 아니라 작업이 어디에서 시작됐고 결과를 어디에 돌려줘야 하는지를 나타내는 협업 창구다.

- 연결된 도구/MCP로 원천 항목의 현재 본문·상태·맥락을 먼저 읽는다.
- 백로그의 `출처`에는 가능한 경우 공식 Web URL을 포함한 Markdown 링크를 기록한다.
  권장 형식은 `[Linear · ENG-123](https://...)`, `[GitHub · owner/repo#84](https://...)`다.
- URL을 얻을 수 없으면 `Linear · ENG-123`처럼 안정적인 서비스명과 식별자를 최소한으로 남긴다.
- 외부 원천의 언어와 Root 대화 언어가 달라도 백로그와 사용자 대화는 사용자 언어 우선 원칙을 따른다.
  원천 이슈에 되돌려 쓰는 내용은 해당 이슈의 기존 협업 언어와 문맥을 우선한다.
- **등록 전 또는 사용자와 활성 대화 중** 범위·설계·수용 기준·사용자 선택이 실질적으로 확정되면, 다른 협업자가 알아야 할 결정은 가능한 경우 Root가 원천 이슈에 반영한다.
- **등록 이후의 운영 상태와 완료 결과는 Controller가 직접 원천 이슈에 반영한다.** Root가 다시 깨어나거나 중계해야 완료되는 구조를 만들지 않는다.
- Root는 Controller가 이미 처리할 수 있는 `doing` / `hold` / `done` 상태 반영이나 완료 결과 기록을 대신 기다리거나 polling하지 않는다.
- 매 Agent step을 외부 이슈에 기록하지 않는다. 중요한 결정·차단·실제 상태 전환·완료처럼 협업 가치가 있는 사건만 반영한다.
- 연결이 끊겼거나 쓰기 권한이 없으면 Task Mecca 작업 자체를 실패시키지 않는다. Controller가 `확인·후속`에 남은 외부 반영을 기록하며, 다음 Root 대화에서 사용자에게 보이도록 한다.

Task Mecca에 등록된 `## 작업 정의` / `## 요건 정의서`가 현재 실행 계약이다. 등록 뒤 외부 이슈가 수정되었다는 이유만으로
계약을 자동 변경하지 않는다. Controller가 외부 반영 과정에서 현재 계약과 충돌할 수 있는 변경을 발견하면 임의로 합치지 않고,
사용자 판단이 실제로 필요할 경우 해당 작업을 `hold`로 전환하고 `확인·후속`에 차이와 재개 조건을 기록한다.
Codex처럼 subagent가 Root를 다시 깨울 수 없는 런타임에서도 이것을 오류로 보지 않는다. 다음 Root 대화에서 그 durable 정보를 읽고
사용자와 재합의한 뒤 Task Mecca 계약과 원천 이슈를 다시 맞춘다.

## Controller bootstrap과 등록 이후 인계

실행까지 승인된 작업을 Registrar에 넘기기 전에 Root는 **Controller를 먼저 주소 지정 가능한 runtime identity로 준비**한다.

1. Registrar/Controller의 새 turn을 시작하기 직전에 fresh `preflight --require-full-access --json`을 통과한다.
2. `task-mecca runtime hooks status <provider>`와 실제 runtime evidence를 확인한다. `task-mecca handoff capability show <provider> --json`도 확인해 현재 runtime에서 message/resume capability가 지원되는지 본다. exact identity나 필요한 capability가 확인되지 않은 상태에서 자동 인계 성공을 가정하지 않는다.
3. 재사용 가능한 `/root/controller`가 있으면 그 runtime attempt를 사용한다. 없으면 Controller를 먼저 생성하고 실제 `SubagentStart`/runtime identity가 관측된 뒤 계속한다.
4. Controller attempt가 아직 역할 경로에 binding되지 않았다면 다음처럼 **task와 무관한 역할 binding**을 만든다.

```bash
task-mecca runtime bind <controller-attempt-id> '' /root/controller --json
```

5. Registrar 요청에 최소한 다음을 함께 전달한다.
   - `execution_authorized`: 등록만인지 실행까지 승인됐는지
   - `controller_attempt_id`
   - runtime provider / runtime agent ID / session scope 등 확인된 identity
   - 확정 contract와 외부 출처
6. Registrar가 등록 성공 후 Controller에 직접 handoff하도록 지시한다. 이후 정상 실행·완료 경로를 Root의 다음 turn에 의존시키지 않는다.

Runtime observation이 비활성이라 exact target을 안전하게 원장화할 수 없으면 autonomous handoff를 사용하지 않는다. 이 경우 Root가 현재 turn 안에서 등록 결과를 받은 뒤 Controller 인계까지 수행하는 fallback을 사용한다.

### 신규 백로그 등록 시 기존 미아 백로그 보고 (이벤트 기반)

Registrar가 **신규 등록에 성공해 정확한 ID를 반환한 직후**, Root는 현재 등록 결과를 사용자에게 안내하기 전에 다음 **읽기 전용** 조회를 한 번 수행한다.

```bash
task-mecca recovery event --event registration --task <NEW_ID> --project <PROJECT> --json
```

- 조회 범위는 현재 등록한 태스크뿐 아니라 **해당 프로젝트의 모든 기존 활성 `doing`**이다. 신규 ID 자체는 과거 미아 후보에서 제외된다.
- `candidate_count > 0`이면 신규 등록 결과와 함께 **기존 미완결 후보 ID·상태·Controller 검토 예정**을 간단히 알린다. `requires_user`가 명시된 경우에만 사용자 판단을 요청한다. 현재 관측 결과를 실제 사망·재개 성공으로 표현하지 않는다.
- `event_fingerprint`와 항목별 `incident_key`는 반복 조회/보고의 동일 사건 식별자다. 기존에 보고한 동일 근거를 불필요하게 반복하지 않으며, 새 근거나 심각도 변화는 설명한다. 이 조회는 알림 전송이나 영속 보고 완료를 보장하지 않는다.
- 조회가 실패하거나 설치판 CLI가 `recovery event`를 지원하지 않으면 실패를 숨기지 말고, 기존 `coordinate --json`의 `recovery_queue`를 조회해 안전한 범위만 보고한다. 두 조회 모두 불가능하면 **미아 없음**으로 단정하지 않는다.
- 이 단계는 **기존 작업 복구를 위한 추가 조회**이지 Registrar 인계·Controller 실행 승인·Root polling gate가 아니다. Root는 Controller 완료를 기다리지 않는다. Controller가 늦게 발견한 항목은 다음 Root 대화/원장 확인 시 다룬다.

Codex에서는 종료된 Root를 subagent가 새 turn으로 재개할 수 없으므로 Controller의 최종 완료 처리는 Root wake와 분리한다. Claude 등 Root/parent resume이 가능한 runtime도 Root wake 성공을 task completion 조건으로 삼지 않는다.

## 작업 정의 프로세스

```text
User request
   ↓
Root classification
   ├─ Simple Task  → 작업 정의(목표 + 수용 기준) → Registrar
   └─ Defined Task → clarification → 요건 정의서 → User confirmation → Registrar
```

공통적으로:

1. 하나의 요구가 독립 검증 가능한 여러 backlog item으로 나뉘어야 하면 **Root 단계에서** 분해한다.
2. 각 신규 item마다 taxonomy를 탐색하고 기존 canonical tag 재사용 또는 필요한 신규 tag define까지 끝낸 뒤 Registrar에 넘긴다.
3. Registrar가 ID를 반환하면 승인된 직접 Controller handoff 성공 여부를 확인하고 위의 `recovery event --event registration`으로 과거 미아 백로그를 점검한 뒤, 사용자에게 등록 결과를 알리고 대기하지 않고 복귀한다. 구형 fallback인 경우에만 직접 `NEW_TASK <ID>`를 전달한다.
4. 등록된 `## 작업 정의` 또는 `## 요건 정의서`가 해당 task의 canonical contract다.

## 계약 경계

- Simple Task의 수용 기준도 Registrar/Controller/Worker가 임의 확대·축소하지 않는다.
- Defined Task의 확정 요건은 Registrar가 요약·재작성하지 않는다.
- 구현 중 제품 동작이나 사용자 선택이 새로 필요하면 Controller가 `USER_DECISION_REQUIRED`로 올린다.
- Simple Task 수행 중 숨겨진 설계 선택이나 범위 확장이 드러나면 임의 진행하지 않고 Defined Task 수준의 사용자 확인으로 승격한다.
- 단순 구현 세부사항은 Controller/Worker가 자율 결정한다.

## 내부 발견 작업

Worker/Controller가 구현 중 발견한 독립 결함·리팩터링·문서 gap은 별도 backlog 후보로 만들 수 있다.
명확하고 bounded하면 Simple Task로, 사용자 판단이 필요하면 Defined Task로 처리한다. 원래 항목의 수용 기준을
새 발견으로 확대하지 않는다.

## 사용자 개입 요청 surface

Controller가 `USER_DECISION_REQUIRED`를 올리면 Root는 이를 일반 진행상황과 구분해 사용자에게 즉시 surface한다.
해당 task는 사용자 입력을 기다리는 동안 canonical backlog에서 `hold(user)`여야 하며, Root는 다음 정보를 사용자에게 전달한다.

- 어떤 task가 멈췄는지
- 필요한 판단/입력이 무엇인지
- 재개 조건이 무엇인지
- 선택지가 있다면 각 선택의 의미

Root는 알림을 받기 위해 polling loop를 만들지 않는다. Web UI/Controller가 durable state와 runtime event를 surface하고,
사용자 응답이 오면 fresh preflight와 Controller 재조율을 통해 재개한다.

## Responsiveness

Defined Task의 등록 전에는 필요한 만큼 논의한다. Simple Task는 불필요한 confirmation round-trip 없이 바로 등록한다.
등록 후에는 Registrar/Controller/Worker 완료를 기다리는 polling loop를 만들지 않는다. Root가 직접 routine backlog 편집,
worker 선택, 코드 구현, 긴 테스트를 수행하지 않는다.

## Runtime spawn proxy

Controller가 worker 생성을 결정했지만 런타임상 nested spawn이 불가능한 경우 Root는 판단을 다시 하지 않고 요청된 batch를
proxy로 생성한다. 신규 worker 이름은 공통 규약의 Pokémon ASCII pool을 따른다.

## 관리 세션 이름: dispatch·resume 필수 절차

새 세션과 기존 세션 resume/reuse 모두 [공식 세션 이름 적용과 확인](../EXECUTION_PROTOCOL.md#공식-세션-이름-적용과-확인-필수)을 따른다. native dispatch 전에 `orchestration session-name plan`의 생성 이름·지원 확인·before/after/resume 지시를 실제 Agent prompt에 넣고, T3 생성은 `delegate_task.title`에 생성 이름을 그대로 쓴다. 실제 실행 세션은 exact native ID를 확인한 뒤 `session-name apply`와 fresh `session-name verify`를 수행한다. T3는 exact current thread를 공식 도구로 별도 재조회하고, 필요할 때만 update 후 다시 읽는다. 동일 세션 resume는 group/role/Worker/G를 보존한다. provider receipt와 실제 T3 tool readback이 누락되면 완료라고 보고하지 않는다. caller JSON·API ack·작업 제목은 적용/검증 증거가 아니며, 실패·미지원·미검증은 Controller에 직접 보고한다. 이름은 표시 metadata이고 runtime/attempt/claim/handoff 신원·권한을 대체하지 않는다.

## T3 환경의 Root 표시 이름 수집 (A-75)

Root 표시 이름은 공식 native 이름을 먼저 사용하고, 이름이 비어 있으면 정확한 native 세션·T3 thread·프로젝트 연결을 검증한 T3 제목을 사용한다. 둘 다 확인되지 않으면 기존 기본 이름을 표시한다. T3 제목의 출처는 `t3_title`이며 native 이름으로 기록하거나 두 이름을 자동 동기화하지 않는다. 사용자 Root를 자동으로 rename하지 않는다.

Codex는 공식 `thread/read`를 exact native ID와 `includeTurns=false`로 조회한다. 설치된 공식 스키마의 실제 필드를 확인하며 `preview`, 첫 프롬프트, native SQLite의 title은 표시 이름 후보로 사용하지 않는다. Codex 0.168.0은 nullable `name`을 제공하고 `title`은 제공하지 않는다. native 조회 실패·미지원·ID 불일치를 빈 이름의 성공으로 취급하지 않는다.

T3 수집은 기존 읽기 전용 구조화 관측 경로를 사용한다. 프로젝트 workspace 경로와 thread 소유권, native ID, 최신 run/attempt의 연결을 검증하고 살아 있는 T3 owner를 확인한다. 연결이 없거나 모호하거나 다른 프로젝트이면 제목을 사용하지 않는다. 제목과 연결은 검증 전후 다시 읽으며 변경 중이면 다음 갱신까지 확인 필요로 처리한다. caller JSON이나 전달받은 제목만으로 검증 성공을 주장하지 않는다. 구조화 저장소가 미지원이면 우회 SQL이나 transcript 추출을 추가하지 않는다.

이름·제목의 변경, 삭제, 빈 값도 갱신 결과다. 성공 결과는 최대 30초, 조회 불가는 10초 간격으로 재조회하며 이전 이름을 계속 유지하지 않는다. `display_name_status`와 `display_name_checked_at`으로 확인 상태와 조회 시점을 구분한다. 표시 metadata는 attempt/assignment/claim/권한/liveness의 근거가 아니며 기존 판정을 변경하지 않는다. 관측은 SQLite/JSONL 수동 수정, native/T3 rename, 운영 설치와 별개다.


## 실행환경에 따른 생성 경로 (A-76)

초기화·재개 때 현재 exact Root의 `orchestration environment` process 관측과 host의 실제 생성·통신 도구 schema/연결 관측을 분리해 수집한다. 배정 전 `orchestration decide --event dispatch_requested --environment PROFILE.json`에 exact Root/native/T3, 실제 source cwd/committed base와 별도 worktree 요구를 넣고 반환된 경로·검증 지시를 따른다. 전체 명령과 경계는 [실행환경에 따른 생성 경로](../EXECUTION_PROTOCOL.md#실행환경에-따른-생성-경로-a-76)를 따른다.

T3 별도 worktree는 실제 `delegate_task(isolation=worktree)`만 사용한다. unknown/stale/미지원일 때 임의 fallback하지 않는다. 호출 직전 fresh Full Access·현재 schema를 재확인하고 생성 후 exact 영수증/T3 parent 연결/cwd/base를 독립 검증한다. T3 shared도 `delegate_task(isolation=shared)`를 사용하고 공식 exact read/list로 검증한다. 비T3 native의 노출 한계와 실제 handle 상태 조회 방법은 별도로 보고한다. 기존 mode/group/name allocator, START/Activity, typed transport 및 source/표시 이름 경계를 보존한다. JSON profile과 도구 ACK를 실행·착수·추적 검증 성공으로 기록하지 않는다.

## 제품 구현 역할과 독립 검수

Worker 제품 구현은 기존 실행 승인으로 진행한다. Controller의 운영 원장 기록·배정·통합·최종 수용은 운영 책임이며 제품 구현 예외가 아니다. Controller 제품 구현은 구조화된 소유자·실제 실행 workspace·방식·범위·예외 사유/근거·제한 정책 승인 및 실제 별도 검수자 신원이 확인될 때만 허용한다. 생성 실패·슬롯 부족·worktree 제약이나 “Controller 직접 구현” 문구는 예외 승인 근거가 아니다. 미확정 예외는 사유와 재개 조건을 보존한다.

같은 native agent의 다른 역할/turn 또는 Activity `review_accepted`는 자기 검수다. 독립 검수는 실제 다른 bound native 신원·정확한 task·완전한 검수 대상 소스 해시·실제 최종 검수 결과/보고서 근거를 확인한다. 검수 뒤 제품 소스가 바뀌면 재검수하고, Controller는 별도 결과로 원본 최종 수용을 기록한다. 지원되지 않는 수동·레거시 편집까지 전면 차단되었다고 주장하지 않는다.

구조화 정책은 기존 contract supplement/decision, START, handoff 및 acceptance/applied gate에서 같은 공통 판정을 사용한다. 설정된 completion handoff에는 실제 `--source-worktree`를 포함한다. `contract role-policy check|snapshot`과 실제 Reviewer 보고 형식은 [제품 구현 역할 정책](../../../../../docs/implementation-role-policy.md)을 따른다. Worker는 원본 decision/handoff/lifecycle을 쓰지 않고 자신의 실제 Activity와 직접 완료 보고만 남긴다.

## T3 managed 역할 생성 · 공통 경계

T3의 새 Controller/Worker/Registrar/검수 목적 세션은 shared도 실제 `delegate_task`로 생성한다. 구현 Worker는 `isolation=worktree`, 공유 작업은 `isolation=shared`와 현재 schema 지원을 확인한다. native `spawn_agent`·provider/model/settings/mode 우회는 금지한다. 저장된 정확 Root group과 A/B 의미를 보존하고, 지원되는 독립 managed 경로가 없는 C/D는 이유·담당자·재개조건과 함께 차단한다. 비T3와 기존 이력은 보존하며 과거 native 세션을 T3 연결로 소급 표시하지 않는다.

생성자는 Root와 별개다. Controller가 만든 child의 예상 부모는 실제 Controller T3 ID다. 공식 `t3_thread_read`와 `t3_thread_list`에서 반환된 정확 child ID·프로젝트·subagent 관계·공식 생성 역할 이름·workspace를 대조한다. 한 도구가 부모를 생략하면 다른 공식 도구의 명시적 근거를 확인하고, 둘 다 없으면 unknown이다. provider-native ID는 지원되는 독립 native 조회로 별도 연결하며 title/임의 UUID/caller JSON/Root ID로 대체하지 않는다. 검수 목적은 실제 공식 Worker identity와 분리하며 지원되지 않는 Reviewer 표시 이름을 만들지 않는다.

생성 성공 후 연결 미확인은 `created_tracking_unverified`다. 같은 receipt·assignment로 기존 조회/수집/인계 복구를 재개하고 재생성하지 않는다. request/prepared/created/linked/START/claimed/accepted는 별도 근거다. CLI는 MCP를 호출하지 않으며 typed HostAdapter/fixture는 실제 bridge가 아니다. 지원되는 Task Mecca 결정·host 경계는 검사할 수 있지만 외부 임의 도구 호출 전체를 기술적으로 강제한다고 주장하지 않는다. 상세 입력·검증은 저장소 `docs/orchestration-execution-modes.md`를 따른다.
