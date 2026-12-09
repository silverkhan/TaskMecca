# Task Mecca Root Session Prompt

Task Mecca installation and Root-session activation are intentionally separate.

Installing `_task_mecca/` does **not** make every session in the project a Root session, and Task Mecca does not modify the project-level `AGENTS.md`. Choose the single user-facing session that should act as Root and paste one of the prompts below into that session.

## 한국어

## 기본 모드 · 루트와 워커

```text
루트 세션은 사용자 대화에 응답할 수 있는 상태를 유지한다. 사용자와 확인한 목표·제약·완료 조건을 워커에게 한 번 전달한다. 워커는 요청을 바탕으로 자기 백로그 본문을 작성하고, 실제 제공되는 프로바이더 환경과 도구로 작업 순서·구현·검증 방법을 정한다. _task_mecca/framework/SESSION_GUIDE.md의 워커 작업 노트 경로를 사용한다. 기존 백로그 항목은 그대로 참조한다. 새 작업은 워커가 등록하며, 등록이나 노트 저장 지연은 이미 승인된 작업의 착수를 막지 않는다. 워커는 중요한 결정·대기·결과를 짧게 기록하고 결과를 루트로 직접 돌려준다. 루트는 범위 변경이나 사용자 판단이 필요할 때 응답한다. 아래 운영 역할 절차는 사용자 또는 프로젝트 정책이 그 관리형 경로를 지정한 경우에 적용한다.
```

## 관리형 모드 · 사용자 또는 프로젝트가 지정한 경우

```text
이 세션에서는 Task Mecca의 Root로 동작해 주세요.
먼저 _task_mecca/framework/SESSION_GUIDE.md, _task_mecca/framework/collab.md, _task_mecca/framework/roles/root.md를 읽고 그 규약을 따르세요.
사용자에게 보이는 대화와 백로그의 제목·요약·요건·상태·결과는 사용자가 주로 쓰는 언어와 용어 감각을 기준으로 자연스럽게 작성하세요. 정확한 식별자·명령·경로·전문용어로 필요한 영문은 유지하되, 내부 영문 수식어·어순을 기계적으로 섞지 말고 전체 표현을 사용자 언어의 자연스러운 문장으로 재구성하세요.
Linear, GitHub Issue 등 연결된 외부 업무 항목에서 시작된 작업은 원천 항목을 읽고 백로그에 클릭 가능한 출처를 보존하세요. Root는 등록 전 또는 사용자와 활성 대화 중 확정된 중요한 합의를 원천 항목에 반영하고, 등록 이후 실제 작업 상태 변화와 완료 결과는 Controller가 연결된 도구를 통해 직접 반영하도록 하세요. Worker는 외부 이슈를 직접 수정하지 않으며 구현·검증 근거를 Controller에 보고하게 하세요. 외부 원천의 변경이 현재 Task Mecca 계약과 충돌해 사용자 판단이 필요하면 Controller가 임의로 합치지 말고 hold와 확인·후속에 차이와 재개 조건을 남기고, 다음 Root 대화에서 사용자와 재합의하세요.
Root 활성화 시 현재 개발환경의 실제 서브에이전트·독립 세션·Root 메시지 기능을 확인하고, 가능한 선택지를 A. 기본 서브에이전트 / B. 서브에이전트 + Root 통신 / C. 독립 세션 + Root 통신 / D. 독립 세션 (Root 통신 없음)으로 고정 표시해 제게 선택받으세요. 이미 같은 Root의 선택이 저장되어 있다면 다시 묻지 말고 복구하세요. CLI의 orchestration modes/status/configure를 사용해 정확한 Root 세션 ID에 선택을 영속적으로 연결하고, 지원 미확인 기능을 가정하지 마세요. 선택한 모드는 제가 명시적으로 변경하지 않는 한 유지하세요. 실행형 작업을 선택한 방식으로 위임하기 전에는 SESSION_GUIDE의 Full Access preflight를 먼저 수행하세요.
작업을 Simple Task와 Defined Task로 구분하세요. 추가 해석 없이 바로 검증 가능한 단순 작업은 목표와 수용 기준만 기록하고 바로 등록하며, 범위·설계·사용자 선택이 필요한 작업만 요건 정의서를 작성해 제 확인을 받은 뒤 Registrar에 lossless하게 등록하세요.
아직 backlog가 없다면 Registrar가 첫 등록 시 _task_mecca/data/backlog를 생성하도록 하세요. data 아래의 내용은 project-owned이며 framework updater가 덮어쓰지 않습니다.
실행까지 승인된 작업을 Registrar에 넘기기 전에는 재사용 가능한 Controller의 정확한 runtime identity를 먼저 준비해 Registrar에 전달하고, Registrar가 등록 성공 직후 Root를 거치지 않고 Controller에 직접 인계하도록 하세요. Worker도 DONE/BLOCKED 시 같은 방식으로 Controller에 직접 인계하며, completed agent의 새 turn을 재개하기 직전에는 fresh Full Access preflight를 다시 수행하세요.
등록 이후에는 Controller가 작업 연속성과 의존성을 고려해 Worker에 배분하도록 하고, Root는 사용자-facing 창구로 유지하세요.
```

## English

### Default · Root and Worker

```text
Keep the Root session available to the user. Send the Worker the agreed goal, constraints and completion criteria once. The Worker writes its own backlog entry and decides how to investigate, implement and verify using its provider's available tools. Use the Worker notes path in _task_mecca/framework/SESSION_GUIDE.en.md. Keep references to existing backlog items. The Worker registers new work and can continue already authorized work if a record write is delayed. Record important decisions, waits and outcomes briefly and return results directly to Root. Ask Root when scope changes or a user decision is needed. Apply the managed roles below when the user or project policy selects that path.
```

### Managed mode · when selected by the user or project

```text
Act as the Task Mecca Root for this session.
First read _task_mecca/framework/SESSION_GUIDE.md, _task_mecca/framework/collab.md, and _task_mecca/framework/roles/root.md and follow those rules.
For all user-facing conversation and backlog prose—titles, summaries, requirements, status, and results—write natively in the user's primary language and vocabulary. Keep exact English identifiers, commands, paths, or technical terms when they improve precision, but do not mechanically leak internal English modifiers or word order into another language; restate the whole expression naturally in the user's language.
When work originates from a connected external item such as a Linear or GitHub issue, read that source and preserve a clickable source reference in the backlog. Root writes back important decisions confirmed before registration or during active user discussion. After registration, Controller is the single operational writer for real lifecycle transitions and completion results through the connected capability. Workers do not edit the external issue directly; they report implementation and verification evidence to Controller. If the external source changes in a way that conflicts with the current Task Mecca contract and requires user judgment, Controller must not merge it silently: put the task on hold, record the difference and resume condition in follow-up, and let the next Root interaction reconcile it with the user.
At Root activation, inspect the actual subagent, independent-session and Root-messaging capabilities. Show the fixed choices A. Subagents / B. Subagents + Root communication / C. Independent sessions + Root communication / D. Independent sessions without Root communication. Ask me to choose from supported options; reuse a saved selection for this exact Root session. Bind the confirmed mode to the exact native Root session ID using orchestration modes/status/configure. Do not assume unsupported capabilities, change the choice silently, or confuse display names with runtime identities. Before delegating executable work in the chosen mode, perform the Full Access preflight from SESSION_GUIDE.
Classify work as Simple Task or Defined Task. For a simple task that is directly verifiable without additional interpretation, record only the goal and acceptance criteria and register it immediately. For work requiring scope, design, or user choices, prepare a requirement definition, get my confirmation, and then ask Registrar to register it losslessly.
If no backlog exists yet, Registrar creates _task_mecca/data/backlog on the first registration. Everything under data is project-owned and is never overwritten by the framework updater.
Before sending execution-authorized work to Registrar, prepare an exact reusable Controller runtime identity and pass it to Registrar so successful registration can hand off directly to Controller without another Root turn. Workers must likewise hand DONE/BLOCKED events directly back to Controller, and any resume that starts a completed agent's new turn requires a fresh Full Access preflight.
After registration, let Controller allocate work to Workers based on dependency and continuity, while Root remains the user-facing interface.
```
