# Task Mecca 협업 규약

새 작업의 기본 흐름은 [루트 직접 작업](SESSION_GUIDE.md)입니다. 이 문서의 Registrar·Controller·Worker 절차는 기존 관리형 과제의 해석과 복구에 사용합니다.

## 공통 실행 체크리스트

Worker의 수동 운영원장 쓰기 금지와 승인된 CLI preflight ephemeral probe/cache·runtime hook 자동 관측 예외를 구분한다. 실패/unknown durable report 보존 경로와 cleanup 전 회수는 공통 절차를 따른다.

[EXECUTION_PROTOCOL.md](EXECUTION_PROTOCOL.md)의 단일 절차를 따른다. 원본 canonical backlog/runtime의 운영 writer는 Controller다. Worker는 원본·사본 원장을 쓰거나 monitor에 등록하지 않고 실제 착수·대기·완료 및 transport 근거를 Controller에 보고한다. 원본 상태 기록은 dev 통합과 별개이며 merge까지 미루지 않는다. 배정 gate, exact native Controller 전달/재개, race·중복 처리 및 restart/finalization 체크리스트를 모두 적용한다. Root ACK/wake는 완료 조건이 아니며 CLI가 자동 통지·재개·turn 종료를 강제한다고 주장하지 않는다.

## Root 대화와 Controller 완료의 분리

실행 승인 등록 뒤 Registrar는 prepared Controller identity에 직접 `registration_ready`를 전달한다. Root는 인계 확인 후 즉시 사용자-facing 대화로 복귀하고, 완료 결과·응답·polling을 기다리거나 운영 중계자가 되지 않는다. Controller는 Worker DONE/BLOCKED를 직접 받아 검증, backlog/lifecycle 확정, 외부 원천 반영을 독립적으로 마친다. Root 통지는 선택적 best-effort이며 `root-reported` 실패·미실행은 완료를 막지 않는다. 사용자 판단이 필요할 때만 Controller가 durable hold와 구체적 재개 조건을 남긴다.

## Git worktree 통합 절차

Controller는 지정 원본 canonical backlog/runtime을 운영 writer로 즉시 갱신한다. Worker 구현 worktree의 사본 원장 생성·수정·monitor 등록은 금지한다. 원본 상태 기록과 지정 dev 통합은 별개다. [공통 절차](EXECUTION_PROTOCOL.md)에 따라 canonical root, 원래 repository/workspace, integration branch/base SHA, Worker worktree/branch와 scope를 기록한다. Controller가 최신 target·dirty·다른 writer를 점검하고 직렬 merge, local dev ancestry, 설치 sync와 안전 cleanup까지 완료한다. 사용자 미커밋·untracked·ignored 및 원본 데이터를 보존한다.

Task Mecca는 **Markdown backlog + Git lifecycle**을 durable source of truth로 사용한다. standalone `task-mecca` runtime은
원장을 읽고 검증하고 scheduling snapshot과 **local read-only Web UI**를 제공한다. agent 생성·메시지·대기는
Codex/Claude 등 현재 런타임의 협업 기능이 담당한다.

백로그 형식은 [`_template.md`](_template.md), 시작 절차는 [`SESSION_GUIDE.md`](SESSION_GUIDE.md), 역할은
[`roles/root.md`](roles/root.md), [`roles/registrar.md`](roles/registrar.md),
[`roles/controller.md`](roles/controller.md), [`roles/worker.md`](roles/worker.md)가 정의한다.

## 사용자 언어 우선 원칙

Task Mecca에서 사용자가 읽는 자연어는 **사용자가 실제로 소통에 쓰는 언어와 용어 감각**을 기준으로 한다. 사용자가
태스크 내용을 이해하기 위해 내부 Agent의 영어 표현을 다시 해석하거나 번역해야 하는 인지 전환을 만들지 않는다.

- Root 대화, 백로그 제목·핵심 요약·작업 정의·요건 정의, 상태·결과·확인 요청 등 사용자가 읽는 모든 문장에 적용한다.
- 정확한 식별자, 명령어, 경로, 코드 심볼, 제품명, 널리 쓰이는 전문용어는 의미 전달에 도움이 되면 원문을 유지할 수 있다.
- 영문 용어를 남기더라도 그 주변의 수식 관계·어순·설명은 사용자 언어에서 자연스러운 문장으로 구성한다.
- framework 내부 문서의 영문 축약 표현이나 Agent 운영 용어를 사용자 문체의 예시로 그대로 모방하지 않는다.
- 고정 번역표나 언어별 규칙으로 치환하지 않는다. 문맥과 사용자가 이미 쓰는 표현을 바탕으로 의미를 보존해 자연스럽게 재서술한다.

예를 들어 한국어 대화에서는 “canonical Archive 원본인지 확인한다”보다 “`Archive`의 공식 원본인지 확인한다”처럼
표현한다. 이 예시는 단어 치환 규칙이 아니라 **사용자 언어의 문법이 문장을 지배해야 한다는 원칙**을 설명한다.

## 외부 이슈와 연결된 작업

Linear, GitHub Issue 등 연결된 업무 항목에서 시작된 태스크는 **외부 원천 연결 작업(Source-linked Task)**다. Task Mecca는 외부 이슈 관리 시스템을
복제하지 않고, 해당 항목을 작업의 출처 추적 정보와 협업 반영 지점으로 연결한다.

권장 흐름:

```text
External issue
→ Root가 연결된 도구/MCP로 원문과 현재 상태를 읽음
→ 사용자와 필요한 범위·설계·수용 기준을 논의
→ Root가 등록 전 중요한 합의를 원천 이슈에 반영
→ 백로그에 출처 + Task Mecca 실행 계약 등록
→ Controller / Worker 실행
→ Controller가 실제 상태 전환과 완료 결과를 원천 이슈에 직접 반영
```

등록 이후의 운영 반영이 Root의 재호출에 의존하지 않는 것이 핵심이다. Codex처럼 subagent가 사용자-facing Root 세션을
다시 깨울 수 없는 런타임에서도 Controller가 연결된 도구를 사용할 수 있으면 외부 상태와 완료 결과를 독립적으로 마무리한다.

백로그 `출처`의 권장 형식:

```markdown
- 출처: [Linear · ENG-123](https://linear.app/.../ENG-123/...)
- 출처: [GitHub · owner/repo#84](https://github.com/owner/repo/issues/84)
```

공식 Web URL을 알 수 있으면 Markdown 링크를 사용한다. 이 링크는 Markdown 자체에서도 열 수 있고 Web UI에서는
외부 원본 링크로 표시되어 새 탭에서 열린다. 운영체제/브라우저가 해당 서비스의 URL을 앱에 연결해 둔 경우 그 연결을 사용할 수 있다.
서비스별 비표준 앱 전용 링크 방식을 Task Mecca가 하드코딩하지 않는다.

외부 원천 연결 작업에서 책임은 다음처럼 나눈다.

- 외부 이슈: 사람과 조직이 공유하는 업무 원천 및 협업 창구
- Task Mecca 백로그: Agent가 실행하는 현재의 확정 작업 계약과 lifecycle 원장
- Root: 외부 원천 읽기, 사용자와의 의미적 합의, 등록 전/활성 대화 중 중요한 결정 반영
- Registrar: `출처`를 손실 없이 등록
- Controller: 등록 이후 외부 원천의 **단일 운영 writer**. 실제 lifecycle 상태, 차단 사유, 완료 결과·검증·PR/커밋 근거를 직접 반영
- Worker: canonical backlog 계약을 수행하고 외부 반영에 필요한 구현·검증 근거를 Controller에 보고. 외부 시스템은 직접 수정하지 않음

등록 뒤 외부 원천이 바뀌어도 Task Mecca 계약을 자동 덮어쓰지 않는다. Controller가 외부 반영 과정에서 현재 계약과 충돌하는
변경을 발견하고 그 차이가 구현·수용 기준 판단에 영향을 주면 임의로 합치지 않는다. 사용자 판단이 필요하면 작업을 `hold`로 전환하고
`확인·후속`에 차이, 필요한 결정, 재개 조건을 durable하게 기록한다. Root를 즉시 다시 깨울 수 없는 런타임에서는 다음 Root 대화가
이 정보를 읽고 사용자와 재합의한다.

Task Mecca의 매 내부 step을 외부 이슈에 쓰지 않고, 중요한 합의·실질적 차단·실제 상태 전환·완료처럼 협업 가치가 있는 사건만 반영한다.
여러 Worker가 같은 원천 이슈에 동시에 쓰지 않도록 운영 write-back은 Controller가 직렬화한다.

외부 status 이름은 Linear/GitHub/프로젝트마다 다를 수 있으므로 `todo = Todo` 같은 전역 고정 매핑을 만들지 않는다.
Controller는 연결된 시스템이 제공하는 현재 workflow/status를 확인해 `doing`, 의미 있는 `hold`, `done`과 의미적으로 대응되는 상태를
선택한다. 적합한 상태가 없으면 기존 상태를 유지하고 코멘트로 의미를 전달할 수 있다. Controller에서 연결된 도구를 사용할 수 없거나
쓰기 권한이 없으면 canonical backlog 상태는 그대로 진행하고, `확인·후속`에 남은 외부 반영을 기록한다.

## 실행 방식과 Root 역방향 통신

Root가 확인·선택한 **A/B/C/D** 실행 모드는 독립적인 Root 세션 ID에 영속 연결된다. A = 기존 서브에이전트, B = 서브에이전트 + Root 통신, C = 독립 세션 + Root 통신, D = 독립 세션 (Root 통신 없음). 같은 Root 재개 시 `task-mecca orchestration status`로 선택을 복원하고, 지원 능력이 바뀌면 사용자와 재확인한다. 역할·인계 계약·단일 canonical writer는 실행 방식에 관계없이 동일하다.

Registrar/Worker는 본래대로 Controller에 직접 인계하고, Worker가 사용자 판단이 필요한 문제를 발견하면 먼저 Controller에 보고한다. Controller만 canonical hold(user)·원인·재개조건을 기록한 뒤 `orchestration notify`로 정확한 Root 대상과 기존 handoff 기록을 준비한다. B/C에서 Root 통신 능력이 실제 확인되고 target이 정확하게 bound되었을 때만 native message/resume을 시도한다. A/D 또는 기능 미확인 시 다음 Root 대화에서 영속 대기 건을 회수한다. API 전송 성공은 사용자 승인·읽음·wake 성공이 아니다.

독립 세션명은 같은 그룹의 `DMMDD_NN_` 접두어를 사용하되 display 명칭을 native transport identity로 사용하지 않는다. `orchestration` CLI는 메시지 송신·세션 생성 없이 결정 및 Handoff 준비만 담당한다.

## 1. 역할과 canonical flow

```text
사용자
  ↕
/root                         Task Definition Owner / 사용자-facing
  ├─ /root/registrar         lossless registration
  └─ /root/controller        scheduling / orchestration
       ├─ /root/controller/kkobugi
       ├─ /root/controller/pairi
       └─ ...                bounded implementation workers
```

사용자 기원 작업은 두 lane을 사용한다.

```text
User request
→ Root classification
   ├─ Simple Task  → 작업 정의(목표 + 수용 기준) → Registrar
   └─ Defined Task → clarification → 요건 정의서 → User confirmation → Registrar
→ Controller가 worker 배정
→ Worker가 backlog 원문을 직접 읽고 구현
→ Controller가 수용 기준별 검증 후 done/archive
```

Simple Task는 작은 작업이라는 이유만으로 정하는 것이 아니라 **추가 해석 없이 바로 검증 가능한가**로 판단한다. 애매하면 Defined Task로 승격한다.

등록 이후 Root는 routine scheduling과 구현 완료를 기다리는 polling으로 사용자 대화를 막지 않는다.

### 이벤트 기반 인계

실행까지 승인된 작업은 등록 이후 Root의 다음 사용자 턴을 기다리지 않는다. Root는 Registrar를 실행하기 전에 재사용 가능한 `/root/controller`의 정확한 runtime identity를 확보하고 Registrar에 함께 전달한다. 이후:

- Registrar는 등록·검증 성공 후 `task-mecca handoff prepare`로 `registration_ready` 이벤트를 만들고 Controller에 직접 전달한다.
- Worker는 DONE/BLOCKED 보고 시 `worker_done`/`worker_blocked` 이벤트를 만들고 Controller에 직접 전달한다.
- 대상 Controller가 `running`이면 현재 turn에 message를 전달하고, `completed`이며 runtime이 resume을 지원하면 **새 turn 직전 fresh Full Access preflight** 후 같은 identity를 재개한다.
- `target_missing`, `target_ambiguous`, user-cancelled, permission failure를 성공 인계로 기록하지 않는다.
- `task-mecca handoff`는 transport를 직접 실행하지 않는다. 실제 `send_message` / `followup_task` / Claude `SendMessage`는 현재 Agent runtime이 수행하고, Task Mecca는 target resolution·계약 snapshot·claim·결과 evidence를 원장화한다.
- handoff evidence는 `_task_mecca/.runtime/handoffs/events.jsonl`의 ephemeral append-only journal에 남긴다. canonical 작업 계약과 결과는 계속 backlog/Git 원장이 기준이다.
- `task-mecca handoff capability show <provider> --json`으로 현재 capability baseline/evidence를 확인한다. runtime smoke test로 확인한 결과는 `task-mecca handoff capability record <provider> <capability> <supported|unsupported|unknown> --evidence <근거> --json`으로 기록하며, 저장된 runtime evidence가 builtin baseline보다 우선한다.
- Root/Worker가 다음 단계를 깨우기 위해 polling하거나 heartbeat를 반복하는 구조는 사용하지 않는다.

Runtime observability가 없어 exact target identity를 안전하게 확인할 수 없으면 autonomous handoff가 가능한 것처럼 가장하지 않는다. 그 경우 현재 Root turn에서 Controller 인계까지 완료하는 기존 fallback을 사용하고 제한을 명시한다.

## 2. Subagent 실행 전 effective Full Access gate

Task Mecca는 **권한이 부족한 상태에서 worker를 먼저 띄워 보고 실패를 관찰하는 방식**을 사용하지 않는다.
새 세션에서 실행형 작업 요청을 인지하면 Root는 긴 요구사항 정제나 subagent 생성보다 먼저 다음 gate를 실행한다.

```bash
task-mecca preflight --require-full-access --json
```

`access.orchestration_ready == true`일 때만 위임을 시작한다. `restricted` 또는 `unknown`이면:

- Registrar/Controller/worker를 새로 실행하지 않는다.
- todo를 doing으로 바꾸거나 Agent를 claim하지 않는다.
- 사용자에게 Codex의 Full Access 활성화를 권한다.
- 사용자가 권한을 변경했다고 알려오면 같은 effective preflight를 다시 실행한다.

preflight는 config 문자열만 신뢰하지 않는다. 알려진 `CODEX_SANDBOX` runtime marker와 workspace/Git metadata/subprocess/
outside-workspace write probe를 함께 사용한다. 알 수 없는 marker 값은 자동으로 restricted로 단정하지 않고 effective probe 결과와
함께 판단한다. 성공 결과는 `.runtime/access_preflight.json`에 ephemeral cache로 저장하며 Git 원장에 넣지 않는다. 이 cache는 Web UI에서
마지막 관측 상태와 확인 시각을 보여주는 용도일 뿐 dispatch 승인이 아니다. 오래된 성공값은 경고/`unknown`으로 강등하지 않고
중립적으로 표시하며, **실제 subagent dispatch 직전에 active preflight를 자동 재실행**한다.

Codex에서 network access는 filesystem sandbox mode와 별개일 수 있다. `CODEX_SANDBOX_NETWORK_DISABLED`가
관측되면 별도로 표시하고, 네트워크가 필요한 작업에서 추가 확인한다.

단순 질의나 설계 논의처럼 subagent 실행이 전혀 필요 없는 대화를 이 gate 때문에 막지는 않는다.

## 3. 작업 계약 — Simple / Defined

신규 작업은 두 종류의 canonical contract 중 하나를 사용한다.

### Simple Task

- 추가 해석 없이 결과·범위·완료 기준이 명확한 bounded 작업에 사용한다.
- `## 작업 정의` 아래 `### 목표`, `### 수용 기준`만 기록한다.
- 사용자 원 요청 자체가 충분한 계약이면 별도 요건정의서와 사용자 재확인을 요구하지 않는다.
- Registrar는 Simple을 임의로 Defined로 부풀리지 않는다.

### Defined Task

- 의미·범위·설계·사용자 선택·작업 분해·별도 수용기준 합의가 필요하면 사용한다.
- Root가 사용자와 필요한 만큼 명확히 만들고 `## 요건 정의서`를 작성한다.
- 사용자 확인 후에만 등록한다.
- Registrar는 확정 요건을 요약·재작성·축소·확대하지 않는다.

### 공통

- `## 작업 정의`와 `## 요건 정의서`는 각각 해당 task의 canonical contract다.
- 작업 분해가 필요하면 Registrar가 아니라 Root가 결정한다.
- Controller의 dispatch 설명은 backlog contract를 대체하지 않는다.
- Worker는 backlog 파일을 직접 읽고 `### 수용 기준`을 완료 기준으로 삼는다.
- Simple Task 수행 중 사용자 판단이 필요한 숨겨진 요구가 발견되면 Root에 올려 Defined Task 수준으로 재정의한다.
- 구현 중 새로 발견된 독립 문제는 기존 완료 조건에 누적하지 않고 별도 후속 후보로 다룬다.
- 새 사용자 선택이 필요한 경우 Controller는 Root에 `USER_DECISION_REQUIRED`를 올린다.

내부 발견 작업도 같은 분류 규칙을 사용한다. 명확하고 bounded하면 Simple, 제품 의사결정이 필요하면 Defined다.

## Project taxonomy / Tags

작업 태그는 `_task_mecca/data/tags/registry.json`의 project-owned taxonomy와 backlog의 `Tags` metadata를 사용한다.
신규 backlog item은 등록 전에 태그 분류를 기본적으로 수행한다. Agent는 `task-mecca tags resolve/search`로 기존 canonical/alias를 먼저 탐색하고,
같은 의미가 없으면 신규 canonical tag를 define한 뒤 사용할 수 있다. `Tags: -`는 taxonomy 탐색 후 실제 분류 가치가 없는 경우에만 허용한다.
기존 active 태그 assign/remove와 의미가 명확한 신규 tag define은 자율 처리할 수 있지만 rename/merge/retire 같은 taxonomy 구조 변경은 영향 범위를 사용자에게 알리고 승인 후 실행한다.
상태·dependency·Agent assignment를 태그로 중복 표현하지 않는다. 전체 명령과 정책은 `TAGS.md`를 따른다.

## 사람용 backlog projection

신규 backlog는 canonical contract와 별도로 `## 핵심 요약`을 가진다. 이 section은 Web UI의 첫 화면 projection이며
계약·수용 기준·검증 근거를 대체하지 않는다. 제목/요약/상세의 작성 규칙과 상태별 갱신 예시는
`HUMAN_READABLE_BACKLOG.md`를 따른다.

- 등록: 목적·예정 변경·완료 조건의 의미
- 진행: 현재 단계·남은 일·차단 요인
- 완료: 실제 변경·검증 판정·남은 후속
- 사용자 판단/실패/중요 미검증은 요약에 숨기지 않음

상세 section은 접기 자체를 기본값으로 삼지 않는다.

- 내용이 길거나 복합적이어서 전체 의미를 먼저 전달할 가치가 있을 때만 첫 부분에 `> 요약: ...`을 선택적으로 기록한다.
- 이 문장은 본문 도입부의 축약이 아니라 section 전체를 관통하는 의미 요약이어야 한다.
- 요약이 있으면 Web UI는 요약을 계속 보이게 둔 채 상세 본문만 접거나 펼친다.
- 요약이 없으면 Web UI는 접기/펼치기 요소 없이 본문을 바로 보여준다.
- 짧거나 이미 명확한 section에는 요약을 억지로 만들지 않는다.
- 기존 backlog에 표식이 없다는 이유로 일괄 보완하지 않는다.

Web 상세 화면은 `핵심 요약 → 관련 작업 → 운영·실행 근거 → Lifecycle → 작업 본문/결과/검증` 순서로
현재 맥락을 먼저 보여주는 것을 기본 정보 계층으로 삼는다.

## 4. 백로그 schema v2

신규 프로젝트의 canonical ledger는 `_task_mecca/data/backlog/`다. Installer는 project data를 만들지 않으며, 첫 작업을 등록하는 Registrar가 필요할 때 생성한다.

```text
_task_mecca/
  data/
    backlog/
      000143.A-143.local-web-ui.todo.md
      archive/2026-09/000142.A-142.previous.done.md
```

기존 프로젝트의 `backlog`, `backlog_b`, `backlog_*` 등 **backlog로 시작하는 ledger 이름은 읽기/운영 호환**한다. 새 ledger를 만들 때는 변형 이름을 새로 만들지 않고 canonical `data/backlog`를 사용한다.

`data/` 아래는 project-owned durable data 영역이다. Agent가 작업 과정에서 별도 감사·측정·테스트 증적을 보존할 필요가 있으면 `data/` 아래에 생성할 수 있지만, Task Mecca는 `audits`, `measurements`, `tests` 같은 하위 이름 자체를 표준으로 강제하지 않는다.

파일명:

```text
<6자리 정렬키>.<ID>.<slug>.<todo|doing|hold|done>.md
```

상태의 durable source는 파일명이다. legacy 4자리 파일과 기존 flat 본문은 읽기 호환한다.

신규 본문은 공통 section에 더해 contract section 하나를 선택한다.

Simple Task:

```text
# ID 제목
## 작업 개요
## 작업 정의
### 목표
### 수용 기준
## 실행 정보
## 작업 노트
## 결과
## 검증
```

Defined Task:

```text
# ID 제목
## 작업 개요
## 요건 정의서
### 배경 및 문제
### 목표
### 요구사항
### 범위
#### 포함
#### 제외
### 수용 기준
### 제약 및 보존 조건
## 실행 정보
## 작업 노트
## 결과
## 검증
```

두 contract를 한 항목에 동시에 넣지 않는다. 비교·매핑·상태별 동작은 필요할 때 Markdown table을 사용한다. 표 사용 자체를 강제하지 않는다.

### 작업 개요

- `등록자`: `user` 또는 발견 agent canonical path
- `출처`: 외부 이슈에서 시작된 경우 `[서비스 · 식별자](공식 Web URL)`, 직접 요청이면 `-`
- `Agent`: active doing의 현재 담당자. todo/hold는 `-`
- `변경범위`: active doing의 쓰기 범위. 읽기 전용이면 `읽기 전용`
- `선행`: 이 항목의 원래 수용을 직접 막는 ID만
- `연관`: 비차단 후속·맥락·continuity용 ID

### 실행 정보

dual-lane schema v2는 실제로 얻기 어려운 model/effort 추적을 제거한다.

- `RuntimeProvider`: 관측 가능한 provider, 아니면 `unknown`
- `Dispatch상태`: 관측 가능한 dispatch 상태, 아니면 `unknown`
- `실행근거`: 실행 상태를 뒷받침하는 근거
- `Fallback근거`: 실제 fallback이 관측된 경우만 기록

추측으로 채우지 않는다. legacy의 과거 model/effort 필드는 읽기만 하고 신규 항목에는 만들지 않는다.

### Hold

- `대기`: 직접 사유
- `대기유형`: `external` / `user` / `dependency` / `internal`
- `재개조건`: 해제 사건
- `대기근거`: 현재 판단 근거

내부에서 실행 가능한 구현·통합·검증이 남으면 doing이다. stale 경고 자체는 hold 전환 이유가 아니다.

## 5. 상태와 lifecycle

| 상태 | 의미 |
| --- | --- |
| `todo` | 등록됐지만 현재 미배정 |
| `doing` | 특정 Agent와 변경범위로 실행 중 |
| `hold` | 선점 해제 후 실제 외부/사용자/명시 dependency 등을 기다림 |
| `done` | 원래 수용 기준과 결과·검증을 확인했고 archive됨 |

Git의 상태 전환 commit이 lifecycle 시점의 durable 원장이다. Markdown 본문에 등록/착수/완료 시각을 중복
기록하지 않는다.

Web UI와 JSON snapshot은 Git history로 다음을 계산한다.

- Registered / Started / Hold / Resumed / Completed timeline
- Queue Time: 등록 → 최초 doing
- Active Time: 모든 doing 구간의 누적
- Wait Time: 모든 hold 구간의 누적
- Lead Time: 등록 → 완료, 미완료면 현재까지

진행 중 Active/Lead 표시는 브라우저가 기준 시각에서 실시간 증가시키므로 timer 때문에 backlog/Git을
주기적으로 수정하지 않는다.

## 6. Liveness와 Needs Attention

Lifecycle과 worker liveness는 별개다.

```text
Lifecycle: 이 작업이 얼마나 오래 걸렸는가
Activity : worker가 최근 관측되었는가
```

Web UI health:

- `Active`: 최근 runtime heartbeat가 있음
- `Runtime unknown`: runtime registry가 없거나 생존 여부를 확정할 수 없음
- `Quiet`: 설정된 경고 시간보다 오래 observable activity가 없음
- `Stale`: 더 긴 임계값 동안 activity 없음
- `Worker missing`: runtime registry가 존재하는데 doing의 assigned worker가 registry에 없음

`stale != dead`. UI 경고는 advisory이며 자동 todo/hold/done 전환이나 자동 재배정 근거가 아니다.
Controller가 실제 runtime 상태와 작업 특성을 확인한다.

기본 임계값:

```text
TASK_MECCA_STALE_WARN_SECONDS=1800
TASK_MECCA_STALE_CRITICAL_SECONDS=3600
```

### 선택적 runtime registry

`.runtime/agents/*.json`을 ephemeral heartbeat registry로 사용할 수 있다.

```json
{
  "agent": "/root/controller/kkobugi",
  "task_id": "A-143",
  "heartbeat_at": "2026-09-17T13:00:00+09:00",
  "state": "working"
}
```

`.runtime/`은 Git 원장이 아니며 version control에 넣지 않는다. 가능하면 orchestration/runtime layer가
heartbeat를 갱신하고 LLM worker가 heartbeat 유지 작업을 반복하지 않는다.

## 7. Registrar

기본 절차:

```text
preflight
→ ensure-backlog
→ search
→ 필요한 inspect
→ next-id --allow-empty
→ todo 생성
→ inspect
→ doctor
→ ID 반환
```

`ensure-backlog`는 기존 ledger를 우선 사용하고, 아무 ledger도 없을 때만 `_task_mecca/data/backlog/`를 생성한다.

중복/병합 판단이 필요하면 임의 병합하지 않고 `REGISTRATION_CONFLICT`로 Root에 돌린다. todo는 미배정으로
시작한다.

## 8. Controller scheduling

Scheduling 결론 전에는 fresh `coordinate --json`과 실제 live agent 상태를 확인한다. worker를 실제 dispatch하기 직전에는
과거 cache를 신뢰하지 않고 active Full Access preflight를 자동 재실행한다. 권한 확인 전에 `doing + Agent` claim을 만들지 않는다.

- 강한 continuity가 있고 idle/reusable worker가 있으면 우선 재사용한다.
- 서로 독립인 ready와 여유 슬롯이 있으면 첫 worker 배정 후 기다리지 말고 같은 pass에서 가능한 슬롯을 채운다.
- 변경범위가 겹치거나 선행이 미완료면 병렬화하지 않는다.
- dispatch 직전 exact task를 다시 inspect한다.
- Worker DONE/BLOCKED마다 fresh state로 재조율한다.
- `doing + runtime completed`, `doing + worker missing`, `doing + user wait` 조합은 **continuity gap**이다. `coordinate --json`의 `recovery_queue`를 일반 ready보다 먼저 확인하고 finalize, confirmed fresh turn/reassignment, 또는 `hold(user)` + Root escalation 중 하나로 해소한다.
- continuity gap의 worker는 live implementation slot을 점유한 것으로 계산하지 않는다. 남은 slot은 실제 live worker 기준으로 계산한다.
- recovery dispatch는 fresh Full Access preflight와 live agent 상태 재확인 후에만 수행한다.
- `recovery.uncommitted_changes`가 있으면 기존 변경을 보존·검토한 뒤 finalize/reassignment한다.
- Worker의 자기 자신 대상 follow-up은 새 turn 생성이 확인되지 않으면 continuity로 인정하지 않는다.

Controller가 바꿀 수 있는 것은 worker, 병렬화, 구현 순서, 변경범위, 재배정 같은 실행 방법이다. 확정된
요구사항·수용기준·비범위는 바꿀 수 없다.

## 8-A. Handoff 경쟁 안전성

handoff는 같은 ID를 재사용해 send/claim/dispatch 결과를 기록한다. 대상이 running이면 message, completed이면 capability·identity 확인 뒤 fresh preflight 후 resume을 시도한다. send/resume 결과가 불확실하거나 stale이면 중복 dispatch 대신 `hold`에 실패 근거와 재개 조건을 남긴다. Root 통지와 UI 관측은 handoff 성공의 대체 근거가 아니다.

## 9. Worker identity

Worker 이름은 현재 task가 아니라 재사용되는 identity다. 신규 worker는 `task-mecca worker-name`이 제공하는
정본 포켓몬 pool을 사용한다.

```text
/root/controller/kkobugi
/root/controller/pairi
/root/controller/isanghaessi
```

- 신규: `agent <new-path> --new --json`
- 기존 재사용: `agent <existing-path> --json`
- allocator: `worker-name --used <live path> --json`

기존 old alias는 재사용/충돌검사용 호환으로 보존하고 과거 archive를 rename/backfill하지 않는다.

## 10. 공유 checkout 안전성

여러 worker가 같은 checkout을 공유할 수 있다.

- 병렬 쓰기는 겹치지 않는 파일/디렉터리 범위만 허용한다.
- 같은 파일을 만질 가능성이 있으면 한 worker만 쓴다.
- Worker는 다른 agent나 사용자의 기존 변경을 되돌리지 않는다.
- `변경범위`는 현재 doing claim에만 속한다.

## 11. 완료와 검증

Worker의 DONE 선언만으로 완료하지 않는다. Controller가 해당 task의 원래 수용 기준 각각과 실제 결과·테스트 근거를
대조한다. 여러 기준이면 `## 검증`에 다음처럼 Markdown table을 사용할 수 있다.

```markdown
| 수용 기준 | 결과 | 검증 근거 |
| --- | --- | --- |
| AC-1 | PASS | `pytest ...` |
| AC-2 | PASS | 실제 UI 확인 |
```

기준을 충족한 항목은 전체 queue가 남아 있어도 즉시 done/archive한다.

## 12. Local Web UI

사람용 기본 인터페이스는 terminal TUI가 아니라 local read-only Web UI다.

```bash
task-mecca
# 또는
task-mecca web
```

기본 주소는 `http://127.0.0.1:8765`다. 포트가 사용 중이면 인접 포트를 선택한다.

주요 기능:

- 상태별 목록과 full-text 검색
- Simple Task 작업 정의 / Defined Task 요건 정의를 구분한 contract-first 상세 화면
- Markdown heading/table/checklist/code 렌더링
- 선행/연관/Agent/변경범위
- lifecycle timeline과 live duration
- Needs Attention / doctor issues
- effective Full Access / Restricted / Unknown 전역 표시
- Raw Markdown 확인
- URL `/tasks/<ID>` 직접 접근
- 외부 원천 연결 작업의 외부 이슈 식별자와 클릭 가능한 원본 링크
- Light/Dark system theme

Web UI는 projection/view다. backlog를 직접 수정하지 않는다. `monitor`는 호환 alias이며 interactive 사용 시
Web UI를 열고 `--json`/`--once`는 기존 automation-friendly snapshot 출력을 유지한다.

## 13. 주요 CLI

```text
preflight      backlog + effective Full Access/dispatch gate
search         후보 검색
inspect        한 항목 상세 구조
next-id        다음 ID
ready          착수 가능한 todo
workload       Agent별 durable workload
coordinate     controller용 fresh scheduling snapshot
audit          상태별 필수 필드
check          문서 링크/dependency
doctor         종합 진단
status         hot set
web            local read-only Web UI
monitor        Web UI 호환 alias / JSON snapshot
```

## 관리 세션 이름: dispatch·resume 필수 절차

새 세션과 기존 세션 resume/reuse 모두 [공식 세션 이름 적용과 확인](EXECUTION_PROTOCOL.md#공식-세션-이름-적용과-확인-필수)을 따른다. native dispatch 전에 `orchestration session-name plan`의 생성 이름·지원 확인·before/after/resume 지시를 실제 Agent prompt에 넣고, T3 생성은 `delegate_task.title`에 생성 이름을 그대로 쓴다. 실제 실행 세션은 exact native ID를 확인한 뒤 `session-name apply`와 fresh `session-name verify`를 수행한다. T3는 exact current thread를 공식 도구로 별도 재조회하고, 필요할 때만 update 후 다시 읽는다. 동일 세션 resume는 group/role/Worker/G를 보존한다. provider receipt와 실제 T3 tool readback이 누락되면 완료라고 보고하지 않는다. caller JSON·API ack·작업 제목은 적용/검증 증거가 아니며, 실패·미지원·미검증은 Controller에 직접 보고한다. 이름은 표시 metadata이고 runtime/attempt/claim/handoff 신원·권한을 대체하지 않는다.

## T3 환경의 Root 표시 이름 수집 (A-75)

Root 표시 이름은 공식 native 이름을 먼저 사용하고, 이름이 비어 있으면 정확한 native 세션·T3 thread·프로젝트 연결을 검증한 T3 제목을 사용한다. 둘 다 확인되지 않으면 기존 기본 이름을 표시한다. T3 제목의 출처는 `t3_title`이며 native 이름으로 기록하거나 두 이름을 자동 동기화하지 않는다. 사용자 Root를 자동으로 rename하지 않는다.

Codex는 공식 `thread/read`를 exact native ID와 `includeTurns=false`로 조회한다. 설치된 공식 스키마의 실제 필드를 확인하며 `preview`, 첫 프롬프트, native SQLite의 title은 표시 이름 후보로 사용하지 않는다. Codex 0.168.0은 nullable `name`을 제공하고 `title`은 제공하지 않는다. native 조회 실패·미지원·ID 불일치를 빈 이름의 성공으로 취급하지 않는다.

T3 수집은 기존 읽기 전용 구조화 관측 경로를 사용한다. 프로젝트 workspace 경로와 thread 소유권, native ID, 최신 run/attempt의 연결을 검증하고 살아 있는 T3 owner를 확인한다. 연결이 없거나 모호하거나 다른 프로젝트이면 제목을 사용하지 않는다. 제목과 연결은 검증 전후 다시 읽으며 변경 중이면 다음 갱신까지 확인 필요로 처리한다. caller JSON이나 전달받은 제목만으로 검증 성공을 주장하지 않는다. 구조화 저장소가 미지원이면 우회 SQL이나 transcript 추출을 추가하지 않는다.

이름·제목의 변경, 삭제, 빈 값도 갱신 결과다. 성공 결과는 최대 30초, 조회 불가는 10초 간격으로 재조회하며 이전 이름을 계속 유지하지 않는다. `display_name_status`와 `display_name_checked_at`으로 확인 상태와 조회 시점을 구분한다. 표시 metadata는 attempt/assignment/claim/권한/liveness의 근거가 아니며 기존 판정을 변경하지 않는다. 관측은 SQLite/JSONL 수동 수정, native/T3 rename, 운영 설치와 별개다.

## 제품 구현 역할과 독립 검수

Worker 제품 구현은 기존 실행 승인으로 진행한다. Controller의 운영 원장 기록·배정·통합·최종 수용은 운영 책임이며 제품 구현 예외가 아니다. Controller 제품 구현은 구조화된 소유자·실제 실행 workspace·방식·범위·예외 사유/근거·제한 정책 승인 및 실제 별도 검수자 신원이 확인될 때만 허용한다. 생성 실패·슬롯 부족·worktree 제약이나 “Controller 직접 구현” 문구는 예외 승인 근거가 아니다. 미확정 예외는 사유와 재개 조건을 보존한다.

같은 native agent의 다른 역할/turn 또는 Activity `review_accepted`는 자기 검수다. 독립 검수는 실제 다른 bound native 신원·정확한 task·완전한 검수 대상 소스 해시·실제 최종 검수 결과/보고서 근거를 확인한다. 검수 뒤 제품 소스가 바뀌면 재검수하고, Controller는 별도 결과로 원본 최종 수용을 기록한다. 지원되지 않는 수동·레거시 편집까지 전면 차단되었다고 주장하지 않는다.

구조화 정책은 기존 contract supplement/decision, START, handoff 및 acceptance/applied gate에서 같은 공통 판정을 사용한다. 설정된 completion handoff에는 실제 `--source-worktree`를 포함한다. `contract role-policy check|snapshot`과 실제 Reviewer 보고 형식은 [제품 구현 역할 정책](../../../../docs/implementation-role-policy.md)을 따른다. Worker는 원본 decision/handoff/lifecycle을 쓰지 않고 자신의 실제 Activity와 직접 완료 보고만 남긴다.

## T3 managed 역할 생성 · 공통 경계

T3의 새 Controller/Worker/Registrar/검수 목적 세션은 shared도 실제 `delegate_task`로 생성한다. 구현 Worker는 `isolation=worktree`, 공유 작업은 `isolation=shared`와 현재 schema 지원을 확인한다. native `spawn_agent`·provider/model/settings/mode 우회는 금지한다. 저장된 정확 Root group과 A/B 의미를 보존하고, 지원되는 독립 managed 경로가 없는 C/D는 이유·담당자·재개조건과 함께 차단한다. 비T3와 기존 이력은 보존하며 과거 native 세션을 T3 연결로 소급 표시하지 않는다.

생성자는 Root와 별개다. Controller가 만든 child의 예상 부모는 실제 Controller T3 ID다. 공식 `t3_thread_read`와 `t3_thread_list`에서 반환된 정확 child ID·프로젝트·subagent 관계·공식 생성 역할 이름·workspace를 대조한다. 한 도구가 부모를 생략하면 다른 공식 도구의 명시적 근거를 확인하고, 둘 다 없으면 unknown이다. provider-native ID는 지원되는 독립 native 조회로 별도 연결하며 title/임의 UUID/caller JSON/Root ID로 대체하지 않는다. 검수 목적은 실제 공식 Worker identity와 분리하며 지원되지 않는 Reviewer 표시 이름을 만들지 않는다.

생성 성공 후 연결 미확인은 `created_tracking_unverified`다. 같은 receipt·assignment로 기존 조회/수집/인계 복구를 재개하고 재생성하지 않는다. request/prepared/created/linked/START/claimed/accepted는 별도 근거다. CLI는 MCP를 호출하지 않으며 typed HostAdapter/fixture는 실제 bridge가 아니다. 지원되는 Task Mecca 결정·host 경계는 검사할 수 있지만 외부 임의 도구 호출 전체를 기술적으로 강제한다고 주장하지 않는다. 상세 입력·검증은 저장소 `docs/orchestration-execution-modes.md`를 따른다.

## 현재 작업 재개·완료 근거 (A-79)
Controller 시작/재개 시 exact native 현재 attempt와 원래 인계를 관측한 뒤 `handoff context ORIGINAL_HANDOFF --project CANONICAL --target-attempt CURRENT --json` 및 기존 `coordinate.recovery_queue`를 확인한다. 이 읽기 전용 snapshot의 task·계약/AC·실측 phase·현재 attempt·원래 handoff·알려진 보고/변경/검증 근거를 대조한다. 과거 다른 작업은 reference이며 현재 완료 근거가 아니다.
새 `worker_done`/`completion_report`는 실제 Worker/assignment·소스와 `TASK_MECCA_REPORT` 선언이 있는 durable report의 hash를 담은 `--context-file`을 사용한다. Controller만 기존 prepare/claim/acceptance/applied를 기록하며 각 gate는 적용되는 task의 근거를 재확인한다. 다중 작업은 각 대상의 근거를 따로 확인한다. A78 실제 별도 native 검수와 기존 승인·fresh Full Access gate는 그대로 유지하며 정상 Worker에 사용자 재승인을 추가하지 않는다.
회차 종료·배정 준비는 실제 구현 START·검수·완료가 아니다. 누락은 실측 단계의 collection gap으로 보존하고 기존 Controller recovery/transport로 회수한다. 원래 오류·보고·task·attempt 및 담당/남은 단계/재개조건을 보존한다. 자동 wake·기술적 crash 원인·Root ACK를 가정하지 않고 과거 phase를 합성하지 않는다. 상세 JSON/재시도 계약은 `docs/task-completion-context.md`를 따른다. Worker는 보고 후보를 구현 worktree에 만들고 직접 전달하며 canonical 운영원장을 쓰지 않는다.
