# Task Mecca Session Guide

## 기본 모드 · 워커 작업 노트

루트는 합의한 목표·제약·완료 조건과 필요한 대화 참조를 워커에게 한 번 전달하고 사용자 대화를 이어갑니다. 워커는 작업 방식과 도구를 정하고 작업 본문을 직접 작성합니다. 기존에 관리형 정책이 적용된 작업은 지정된 정책을 따릅니다.

- 새 작업은 기존 계약 형식으로 항목 하나를 작성하고 `task-mecca work register --project DIR --input task.json`을 호출합니다. 파일에는 `schema_version: 1`과 `tasks` 배열을 넣습니다. 각 작업에는 `key`, `title`, `kind` (`simple` 또는 `defined`), `goal`, `acceptance_criteria`가 필요합니다. 관리형 역할 정책이 있는 작업에는 기존 `contract` 경로를 사용합니다.
- 기존 항목에는 `task-mecca work attach --project DIR --task ID --key KEY`로 메모를 연결합니다. 기존 항목의 승인 및 완료 상태는 기존 절차를 따릅니다.
- `task-mecca work note --project DIR --key KEY --event-id start --kind start`로 착수 시각을 남깁니다. 중요한 결정은 `--kind note --text "결정과 이유"`로 기록하고, 대기·재개·결과가 생기면 `wait`, `resume`, `finish` 중 해당하는 종류를 사용합니다. 읽기는 `task-mecca work show --project DIR --key KEY`입니다.
- `KEY`는 manifest와 같은 키입니다. 등록 전에 남긴 노트도 등록 시 연결됩니다. 다시 시도할 때는 같은 키, 같은 입력, 같은 이벤트 ID를 사용합니다. 한 번의 논리 사건에는 고유한 이벤트 ID를 부여합니다.
- 노트 저장은 로컬 영수증으로 확인합니다. `ack_us`는 CLI가 처리한 저장 확인 시간입니다. 노트 저장에 문제가 생기면 이미 승인된 작업은 이어가고, 같은 입력으로 기록을 복구합니다. 작업 보고 시각은 간트에 표시되며 측정된 활동 시간과 구분합니다.

아래 인계·운영 역할 절차는 **관리형 작업**에 적용합니다.


> **CLI 명령 선택·등록/승인/인계·실패 재개:** [CLI_OPERATIONS_PLAYBOOK.md](CLI_OPERATIONS_PLAYBOOK.md)를 먼저 확인한다. 신규 CLI가 설치되어 있지 않은 경우에만 구형 수동 절차를 사용하고, 사용자 승인/등록 이력을 두 번 기록하지 않는다.

## 신규 CLI 작업 선택

등록과 출처 보존은 `contract validate/plan/apply/status`, 승인·정책 보충은 `contract decision record/show`, 현재 agent/session 조회는 `runtime query`, Hook 관측 원인 조사는 `runtime diagnose`를 우선 사용한다. 쓰기/승인/실행 인계의 권한과 선후관계는 [CLI 운영 플레이북](CLI_OPERATIONS_PLAYBOOK.md)을 따른다.

## 공통 실행 체크리스트

Worker의 수동 운영원장 쓰기 금지와 승인된 CLI preflight ephemeral probe/cache·runtime hook 자동 관측 예외를 구분한다. 실패/unknown durable report 보존 경로와 cleanup 전 회수는 공통 절차를 따른다.

[EXECUTION_PROTOCOL.md](EXECUTION_PROTOCOL.md)의 단일 절차를 따른다. 원본 canonical backlog/runtime의 운영 writer는 Controller다. Worker는 원본·사본 원장을 쓰거나 monitor에 등록하지 않고 실제 착수·대기·완료 및 transport 근거를 Controller에 보고한다. 원본 상태 기록은 dev 통합과 별개이며 merge까지 미루지 않는다. 배정 gate, exact native Controller 전달/재개, race·중복 처리 및 restart/finalization 체크리스트를 모두 적용한다. Root ACK/wake는 완료 조건이 아니며 CLI가 자동 통지·재개·turn 종료를 강제한다고 주장하지 않는다.

## 등록 후 Root 복귀와 독립 완료

실행이 승인된 등록은 준비된 Controller identity로 직접 handoff한다. Root는 등록·인계가 확인되면 즉시 사용자 입력을 받을 상태로 복귀하며 Controller의 완료, 결과 통지, 응답, polling을 기다리거나 중계하지 않는다. Controller는 DONE/BLOCKED부터 검증·원장화·외부 반영까지 독립적으로 끝낸다. `root-reported`는 결과를 알릴 수 있을 때의 best-effort 기록일 뿐 완료 조건이 아니며, 통지 실패나 Root의 새 turn 부재는 done을 막지 않는다. 사용자 판단이 필요하면 Controller가 hold와 재개 조건을 durable하게 남겨 다음 Root 대화의 입력으로 삼는다.

## Git worktree integration procedure

Before dispatch, record the canonical backlog root, original repository/workspace path, integration branch and base SHA, Worker worktree/branch, and prohibited scope. The sole canonical ledger is the original workspace's `_task_mecca/data/backlog/`; copied worktree backlog/runtime must neither be edited nor registered for monitoring. Workers report commits, pushes, and evidence only. The Controller is the sole integration writer: check latest target, dirty state, and active writers before serial merging. Put conflicts or unsafe trees on hold with a resume condition. Before DONE, record ancestry evidence that the designated local integration branch in the original repository contains the merged SHA, and verify PR/CI/remote-local sync when relevant. Clean up only an exactly identified worktree while preserving uncommitted and ignored files; never delete or reset the original workspace or canonical data.

## Git worktree integration

Git Worker는 별도 worktree/branch에서 구현한다. canonical backlog는 원래 workspace의 `_task_mecca/data/backlog/` 하나만 공유하며, stale worktree 복사본이나 runtime을 감시 등록하지 않는다. Controller만 integration target을 직렬 병합하고 원래 workspace의 지정 target branch가 merged SHA를 포함하는 ancestry를 확인·기록한다.

Task Mecca의 사용자 가이드는 **사용자가 실제로 무엇을 먼저 해야 하는가**를 기준으로 시작한다.
내부 역할·권한·lifecycle 규칙은 Quick Start 뒤의 운영 규칙에서 설명한다.

# Quick Start — 사용자 사용법

## 1. 대시보드 실행

프로젝트 루트에서 다음을 실행한다.

```bash
task-mecca web
```

`task-mecca web`은 사용자 단위 singleton Web 서비스를 백그라운드로 실행하고 브라우저를 연다. 기본 포트는 `18765`이며 자동으로 다음 포트로 증가하지 않는다. 이미 Task Mecca Web이 실행 중이면 새 서버를 만들지 않고 기존 URL을 재사용한다. 기본 `--host auto`에서는 로컬 `127.0.0.1:18765`에 HTTP를 제공하고, Tailscale이 감지되면 같은 포트의 Tailscale 인터페이스에 Task Mecca가 직접 HTTPS를 제공한다. Windows/Linux에서는 로컬 Web을 먼저 즉시 사용할 수 있게 한 뒤 Tailscale HTTPS 인증서 준비를 백그라운드에서 완료하므로, 최초 인증서 발급이 오래 걸려도 로컬 Web 시작은 실패로 처리되지 않는다. 원격 주소는 `https://<machine>.<tailnet>.ts.net:18765` 형식이다. Tailscale Serve는 필요하지 않다. 필요하면 `--host <ip>` 또는 `--port <port>`로 명시할 수 있다. 대시보드는 read-only이며
backlog, Subagent Workload, lifecycle timer, Needs Attention, Full Access 상태를 보여준다.

Web 서비스 제어 명령:

```bash
task-mecca web status
task-mecca web restart
task-mecca web stop
task-mecca web logs
task-mecca web logs --follow
task-mecca web --foreground
```

백그라운드 로그와 상태는 사용자 전역 `~/.task-mecca/web/` 아래에서 관리한다. 기본 포트 `18765`가 다른 프로그램에 의해 사용 중이면 자동으로 `18766` 등으로 이동하지 않고 오류를 내며, 필요한 경우 사용자가 `--port`를 명시한다.

Tailscale 직접 HTTPS를 사용하려면 Tailscale Admin의 DNS 설정에서 MagicDNS와 HTTPS Certificates가 활성화되어 있어야 한다. Task Mecca는 발급 인증서를 `~/.task-mecca/web/tls/` 아래에 보관하고 필요할 때만 갱신한다. HTTPS 준비에 실패하면 `task-mecca web status`에서 원인을 표시한다.

대시보드는 `_task_mecca` 아래에서 백로그 원장을 자동 탐지한다. 신규 프로젝트의 canonical 위치는 `data/backlog/`이며, 기존 호환성을 위해 이름이 `backlog`로 시작하는 `data/backlog_b`, legacy `backlog_b` 같은 경로도 읽는다. canonical `data/backlog/`가 있으면 우선 선택한다. 상단 `Backlog` 선택기에서 다른 후보로 바꿀 수 있으며 수동 선택값은 브라우저에 유지된다. `Auto`를 선택하면 수동 고정을 해제하고 최근 변경 기준 자동 선택으로 돌아간다.

상단 **Language** 드롭다운에서 `한국어 / English`를 선택할 수 있다. 선택값은 브라우저에 저장되며 Task Mecca UI 문구·상태·메시지·User Manual이 선택 언어를 따른다. 사용자 작성 백로그 Markdown은 원문 그대로 유지한다. 향후 언어는 언어 레지스트리와 해당 번역/매뉴얼 파일을 추가하는 방식으로 확장한다.

`archive/YYYY-MM/*.md`는 재귀적으로 읽는다. Web UI는 상태별 메뉴를 나누지 않고 **Backlog** 한 화면으로 통합한다. 기본은 `All` 단독 선택이며 전체 상태를 `ID ↓` 순으로 페이지 단위 표시한다. 페이지 크기의 기본값은 **Auto**이며 현재 브라우저 높이, 실제 backlog 행 높이, 하단 shortcut bar 여유 공간을 기준으로 한 화면에 들어갈 행 수를 자동 결정한다. 창 크기나 sidebar 폭이 바뀌면 다시 계산하며 `Per page`에서 `10 / 20 / 50`으로 고정할 수도 있다. `Ready / Working / Hold / Blocked / Done` 버튼은 여러 개를 동시에 선택할 수 있고, 개별 필터가 하나 이상 선택되면 `All`이 해제된다. `All`을 다시 누르면 나머지 필터를 모두 해제한다. `ID ↑ / Updated newest / Updated oldest` 정렬도 지원하며, Updated는 backlog 마지막 update 시각 기준이다. 목록에서는 `↑/↓` 이동, `Enter`/`→` 상세 진입, `←`/`Esc` 복귀, `/` 검색, `PgUp/PgDn` 페이지 이동을 사용할 수 있다.

프로젝트 이동은 사이드바에 열린 순서를 기준으로 `1–9`로 직접 선택하거나 `[` 이전 / `]` 다음으로 순환한다. 양끝에서 순환하며 Hub 또는 현재 프로젝트가 열린 목록에 없으면 `]`는 첫 항목, `[`는 마지막 항목으로 진입한다. 열린 프로젝트가 없거나 현재 항목 하나뿐이면 대괄호는 화면을 바꾸지 않는다. 상세 화면에서도 이동하며 입력·편집 영역, 터미널, 한글 조합, 수정키, 확인 모달 및 사용자 확인 포커스에서는 가로채지 않는다. 아이콘 아래 왼쪽은 첫 9개 단축키 번호, 오른쪽 `!`는 기존 주의/오류 상태이며 이니셜과 분리된다.

## 협업 실행 방식 선택 (A/B/C/D)

Root는 첫 실행형 작업의 위임 준비 시 개발환경의 실제 협업 capability를 확인하고 사용자에게 다음 네 옵션을 **고정된 문자와 함께** 제시한다. 이미 유효한 선택이 이 Root 그룹에 연결되어 있으면 재질문하지 않으며, 명시적 변경 또는 환경 능력 변화 때만 재확인한다.

- **A. 기본 서브에이전트** — 기존 하위 에이전트와 durable hold 복구
- **B. 서브에이전트 + Root 통신** — 기존 하위 에이전트 유지, 필요 시 Root 통신
- **C. 독립 세션 + Root 통신** — 역할별 독립 세션과 Root 통신
- **D. 독립 세션 (Root 통신 없음)** — 독립 세션, Root는 다음 대화에서 차단 회수

모드를 무조건 추측해서 선택하지 않는다. `task-mecca orchestration modes`는 고정 A/B/C/D와 provider capability 상태를 보여주며, `orchestration configure`는 **명시적으로 확인된 선택**을 정확한 Root 세션 ID에 영속 저장한다. `orchestration decide`는 정책 판단용이며 직접 세션 생성이나 메시지 전송을 수행하지 않는다. 지원되지 않거나 미확인인 선택지는 이유를 표시한다. 세션 이름은 공통 그룹 접두어(예: `D1109_01_Controller`)를 사용하되 원래 runtime identity의 대용으로 삼지 않는다.

작업 차단 시 Controller는 먼저 canonical hold·원인·재개 조건을 기록하고 `orchestration notify`로 Root와 Controller의 정확한 runtime attempt를 검증해 기존 handoff journal에 인계를 준비한다. Native 메시지 도구가 실제 전송한 뒤 기존 `handoff mark`에 근거를 남긴다. `orchestration notify` 자체는 메시지를 보내지 않는다. 메시지 전송 성공을 사용자 인지나 승인으로 간주하지 않는다. 불가능하면 기존 다음 Root 대화 복구를 유지한다. 구체 계약: [협업 실행 모드](https://github.com/silverkhan/TaskMecca/blob/dev/docs/orchestration-execution-modes.md) (upstream 문서; 개발 반영 전에는 현재 브랜치 문서를 참고).

실행 설정 예시(미확인 capability는 먼저 실제 런타임에서 확인하고 handoff capability record에 증거를 기록해야 한다):

```bash
task-mecca orchestration modes --project . --provider codex --json
task-mecca orchestration status --project . --provider codex --root-session-id ROOT_NATIVE_ID --json
task-mecca orchestration configure --project . --provider codex --root-session-id ROOT_NATIVE_ID --mode B --confirmed --timezone Asia/Seoul --json
task-mecca orchestration name --project . --group D1109_01 --role controller --json
```

기존 Root 그룹의 선택을 변경하려면 사용자에게 다시 확인하고 `configure --change-mode --decision-evidence USER_REFERENCE`를 사용한다. 원장에 기록된 모드는 실행 capability가 사라져도 자동 변경되지 않으며, 상태 조회·복구 시 현재 capability를 다시 확인한다.
## 2. Root 세션 활성화

Task Mecca 설치와 Root 역할 부여는 의도적으로 분리한다.

```text
프로젝트에 Task Mecca가 설치되어 있음 ≠ 현재 세션이 Root임
```

Task Mecca는 프로젝트 최상위 `AGENTS.md`를 생성하거나 수정하지 않는다. Root로 사용할 **한 개의 user-facing 세션을 사용자가 직접 선택**하고 다음 파일의 한국어 프롬프트를 그 세션에 붙여넣는다.

```text
_task_mecca/ROOT_PROMPT.md
```

명시적으로 활성화한 세션만 `/root` 역할을 수행한다. 설치 직후에는 `data/`와 backlog가 없어도 정상이며, 첫 작업 등록 시 Registrar가 canonical `_task_mecca/data/backlog/`를 생성한다.

## 3. 작업 부여

별도 명령 문법은 없다. Root에게 평소처럼 **무엇을 왜 바꾸고 싶은지**, 필요한 제약이나 완료 조건과 함께 설명한다.

```text
현재 주문 처리 모듈의 재시도 로직을 개선하고 싶습니다.
최대 3회까지 exponential backoff를 적용하고, 기존 API 동작은 깨지지 않아야 합니다.
테스트까지 포함해서 진행해 주세요.
```

Root는 먼저 작업을 두 lane 중 하나로 분류한다.

- **Simple Task**: 추가 해석 없이 목표·완료조건이 명확한 bounded 작업. `## 작업 정의`에 목표와 수용 기준만 기록하고 별도 사용자 재확인 없이 바로 Registrar에 등록한다.
- **Defined Task**: 범위·설계·사용자 선택·작업 분해·별도 수용기준 합의가 필요한 작업. Root가 필요한 질문을 하고 요건 정의서를 작성한 뒤 사용자 확인을 받아 등록한다.

Simple 여부가 애매하면 Defined Task로 승격한다. 작업 크기 자체보다 **추가 해석 없이 바로 검증 가능한지**가 기준이다.

Web UI에서 백로그 상세를 열면 `Overview → Lifecycle → 작업 계약 → 실행/노트/결과/검증` 순서로 표시된다. 넓은 화면에서는 우측 floating TOC가 항상 보이고, 좁은 화면에서는 목차 아이콘으로 같은 TOC 팝오버를 열어 각 섹션을 탐색한다.

긴 요구사항이나 여러 변경사항은 Markdown 파일로 전달해도 된다.

```text
첨부한 requirements.md를 기준으로 작업해 주세요.
불명확한 부분은 등록 전에 먼저 질문해 주세요.
```

사용자는 일반적으로 다음 세 가지만 기억하면 된다.

1. **Root 활성화** — `_task_mecca/ROOT_PROMPT.md`의 프롬프트를 선택한 user-facing 세션에 1회 입력
2. **작업 부여** — 자연어 또는 Markdown으로 요구사항을 Root에게 전달
3. **대시보드** — 필요할 때 `task-mecca web` 실행

프로젝트 전역 `AGENTS.md` 연동은 Task Mecca의 기본 activation mechanism이 아니다.

---

# 운영 규칙

## 4. Root의 첫 실행 bootstrap

새 세션에서 사용자가 **실행형 작업을 처음 요청하는 즉시** Root가 다음을 수행한다. 사용자는 이 절차를 지시할 필요가 없다.

1. 현재 세션이 `ROOT_PROMPT.md`로 명시적으로 Root 활성화되었음을 전제로, 프로젝트 자체의 필수 지시가 있으면 함께 읽고 이 `SESSION_GUIDE.md`를 확인한다.
2. `_task_mecca/framework/collab.md`와 `_task_mecca/framework/roles/root.md`를 읽는다.
3. 요구사항을 길게 정제하거나 Registrar/Controller를 생성하기 전에 다음 effective access gate를 먼저 실행한다.

```bash
task-mecca preflight --require-full-access --json
```

4. `access.orchestration_ready == true`이면 요구사항 정제와 이후 Registrar/Controller/worker dispatch를 정상 진행한다.
5. `restricted`/`unknown`이면 **다른 subagent를 생성하기 전에** 사용자에게 Full Access 활성화를 먼저 요청한다.
6. Root는 config 파일의 `sandbox_mode` 문자열, 제품 UI 라벨, 사용자의 "켜져 있다"는 말만으로 gate를 통과시켜서는 안 된다.
   반드시 현재 세션에서 effective probe를 다시 실행한다.

단순 질의·설계 논의처럼 subagent 실행이 전혀 필요 없는 대화는 이 gate 때문에 막지 않는다. 그러나 실제 Task Mecca
위임 단계로 넘어가기 전에는 반드시 통과해야 한다.

### 이벤트 기반 실행 인계

실행까지 승인된 작업은 Registrar/Worker 완료 뒤 Root의 다음 대화를 기다리지 않는다.

- Root는 Registrar 실행 전에 `/root/controller`의 exact runtime identity를 준비하고 역할 경로 binding을 확인한다.
- Registrar는 등록 성공 후 `registration_ready` handoff로 Controller에 직접 message/resume한다.
- Worker는 DONE/BLOCKED 시 `worker_done`/`worker_blocked` handoff로 Controller에 직접 message/resume한다.
- 종료된 agent의 **새 turn을 시작하는 resume**는 새 subagent dispatch와 동일하게 fresh Full Access preflight를 요구한다.
- running agent에 기존 turn 메시지만 보내는 경우와 completed agent를 새 turn으로 재개하는 경우를 구분한다.
- target identity/state가 없거나 모호하면 자동 인계 성공으로 간주하지 않는다.
- `task-mecca handoff capability show <provider> --json`의 baseline/evidence를 사용하며, 실제 smoke test 결과는 `capability record`로 덮어써 provider 이름만으로 기능을 가정하지 않는다.
- 상세 명령과 역할별 책임은 `collab.md`와 `roles/*.md`를 따른다.

`_task_mecca/.runtime/handoffs/events.jsonl`은 ephemeral orchestration evidence이며 backlog/Git contract를 대체하지 않는다.

## 5. Full Access가 확인되지 않을 때

`preflight --require-full-access`는 다음 중 하나를 반환한다.

- `full`: effective filesystem access와 orchestration 필수 probe 확인
- `restricted`: 현재 sandbox 신호 또는 필수 probe 실패
- `unknown`: 안전하게 Full Access를 확정할 수 없음

`restricted` 또는 `unknown`이면 Root는 **subagent를 실행하지 않는다.** 또한 다음을 하지 않는다.

- todo → doing 전환
- Agent claim 기록
- worker 생성/재사용 dispatch
- "일단 실행해 보고 실패하면 복구" 방식의 시도

대신 사용자에게 간결하게 알린다.

> 현재 세션에서 Full Access가 확인되지 않아 subagent 실행을 시작하지 않았습니다. Codex의 권한 설정에서
> Full Access를 활성화한 뒤 알려주세요. 활성화 후 제가 preflight를 다시 확인하고 이어서 진행하겠습니다.

사용자가 활성화했다고 알려오면 **같은 preflight를 다시 실행**한다. 재검증 성공 전에는 dispatch하지 않는다.

`CODEX_SANDBOX` 같은 현재 런타임 신호는 config보다 우선한다. `~/.codex/config.toml`은 진단용 hint일 뿐
현재 세션의 effective permission을 증명하지 않는다.

Network는 filesystem Full Access와 별도 신호다. `CODEX_SANDBOX_NETWORK_DISABLED`가 관측되면 Web UI와
preflight에 표시한다. 네트워크가 필요한 작업은 그 권한도 별도로 확인한다.

## 6. 사용자 기원 작업 정의 — 두 lane

Full Access gate와 별개로 Root는 실행형 요청을 먼저 Simple Task와 Defined Task로 분류한다.

```mermaid
flowchart TD
    U[사용자 작업 요청] --> R[Root]
    R --> E{실행형 작업인가?}
    E -- 아니오 --> C[Root가 직접 답변 또는 설계 논의]
    E -- 예 --> A[Full Access preflight]
    A -->|실패| F[사용자에게 Full Access 활성화 요청]
    F --> A
    A -->|통과| K{추가 해석 없이 바로 검증 가능한가?}
    K -- 예 --> S[Simple Task: 목표 + 수용 기준]
    K -- 아니오 --> D[Defined Task: clarification + 요건 정의서]
    D --> Q[사용자 확인]
    S --> G[Registrar: lossless 등록]
    Q --> G
    G --> O[Controller: 의존성·연속성 고려]
    O --> W[Worker: 구현]
    W --> V[Controller: 수용 기준 검증]
    V -->|잔여 작업 있음| O
    V -->|완료| Z[Done: 결과 + 검증 기록]
```

### Simple Task

다음을 모두 만족하면 Simple Task로 처리할 수 있다.

- 요청 결과가 추가 해석 없이 명확하다.
- 변경 범위가 작고 bounded하다.
- 제품 동작·UX·설계 방향에 대한 새 사용자 선택이 필요하지 않다.
- 완료 여부를 사용자 요청 자체에서 직접 검증할 수 있다.
- 여러 독립 backlog item으로 분해할 필요가 없다.

Simple Task는 `## 작업 정의` 아래 `### 목표`, `### 수용 기준`만 기록한다. 사용자의 원 요청이 이미 충분한 계약이므로
형식적인 요건정의서와 사용자 confirmation round-trip을 추가하지 않는다.

### Defined Task

다음 중 하나라도 해당하면 Defined Task다.

- 요구사항 의미나 우선순위가 불명확하다.
- 포함/제외 범위 합의가 필요하다.
- 제품 동작, UX, 데이터 모델, 설계 선택 등 사용자 판단이 필요하다.
- 수용 기준을 별도로 정의해야 한다.
- 여러 요구사항이 얽혀 있거나 작업 분해가 필요하다.
- 기존 동작 보존 조건이나 중요한 제약을 명시해야 한다.
- 사용자가 명시적으로 요건정의 또는 설계 합의를 요청했다.

Defined Task는 Root가 필요한 만큼 사용자와 확인하고 `## 요건 정의서`를 작성한 뒤 사용자 확인을 받은 확정본만 등록한다.

### 공통 원칙

- 애매하면 Defined Task로 승격한다.
- Registrar는 Root가 고른 lane을 임의 변경하지 않는다.
- `## 작업 정의`와 `## 요건 정의서`는 각각 해당 task의 canonical contract다.
- Simple Task 수행 중 사용자 판단이 필요한 숨겨진 요구가 드러나면 임의 진행하지 않고 Root에 올려 Defined Task 수준으로 재정의한다.
- 작업 분해가 필요하면 Registrar가 아니라 Root가 결정한다.
- 등록 이후 Root는 backend 완료를 기다리는 polling으로 사용자 대화를 막지 않는다.

실행형 요청임이 명확한 새 세션에서는 access gate를 **초기 필수 절차**로 취급한다. 권한이 제한된 상태에서 긴 요건 논의를
먼저 끝낸 뒤 위임 직전에 처음 발견하는 흐름을 정상 경로로 삼지 않는다. 단, 권한 문제를 알린 뒤 사용자가 설계 논의만 계속하길
원하면 subagent 없이 Root 대화를 이어갈 수 있다.

## 7. Dispatch 불변조건

Root/Controller는 **worker를 실제 dispatch하기 직전에 자동으로 active preflight를 다시 실행**하고 다음을 만족해야 한다.
사용자에게 수동 preflight 실행을 요구하는 것은 자동 재검증이 실패했을 때뿐이다.

실제 전체 순서는 [공통 배정 체크리스트](EXECUTION_PROTOCOL.md#assignment-checklist)를 따른다.

```text
fresh preflight → canonical inspect → identity/scope
→ doing + Agent + change scope → runtime assign + lifecycle assigned
→ actual dispatch → exact runtime bind → canonical post-inspect
→ actual started evidence (recorded separately)
```

순서를 뒤집지 않는다. 특히 권한을 확인하기 전에 backlog를 doing으로 만들면 실제 worker 없이 작업만 진행 중으로 남을
수 있다. 같은 세션에서 앞서 Full Access가 확인되었더라도 **각 dispatch 시점의 active preflight가 최종 gate**다.

Full Access 검증 cache는 `_task_mecca/.runtime/access_preflight.json`에 저장되며 Git 원장이 아니다. cache는 Web UI에서
`마지막 확인 상태/시각`을 보여주는 관측 이력일 뿐 dispatch 권한으로 사용하지 않는다. 기본 freshness 기준(900초)이 지나도
대시보드는 과거 성공값을 `unknown`으로 강등하거나 경고 배너를 띄우지 않는다. 대신 마지막 확인 후 경과시간을 중립적으로
표시하며, 실제 dispatch 순간에 fresh active preflight가 자동 실행된다.

환경변수는 UI에서 cache가 오래되었는지 표시하는 내부 기준으로만 사용할 수 있다.

```text
TASK_MECCA_ACCESS_CACHE_SECONDS=900
```

## 8. Web UI

Web UI는 Markdown/Git 원장의 projection이며 직접 backlog를 수정하지 않는다.

- 통합 backlog, 검색, Simple Task 작업 정의 / Defined Task 요건 정의 상세
- **Subagent Workload**: Agent별 doing / downstream blocking / ready continuity와 현재 task timer·health
- 좌측 메뉴 접기/펼치기: 펼침 상태는 아이콘+메뉴명, 접힘 상태는 아이콘만 표시하며 브라우저에 선택 상태를 기억한다.
- legacy/v2 backlog 렌더링
- Markdown table/checklist
- **Mermaid diagram**: ` ```mermaid ` fenced block 자동 렌더링, source 보기/복사, Light/Dark/System 테마 연동
- **Mermaid runtime**: `web/vendor/mermaid.min.js`가 있으면 로컬 우선, 없으면 classic-script fallback (cdnjs → jsDelivr); 로딩 실패 시 원본 source 표시
- 선행/연관·execution metadata
- Git lifecycle timeline
- Queue / Active / Wait / Lead time
- Queue / Active / Wait / Lead 실시간 timer (해당 구간이 진행 중일 때)
- Queue = 등록→최초 착수, Active = doing 누적, Wait = hold 누적, Lead = 등록→완료/현재
- Git state transition commit보다 현재 backlog filename state가 앞서 있으면 provisional worktree lifecycle event로 보정하고 UI에 명시한다. 실제 commit 이후 Git event가 자동 우선한다.
- Needs Attention: quiet / stale / worker missing
- **전역 Full Access / Restricted / Unknown 표시**
- **Theme 선택**: System / Light / Dark (브라우저 localStorage에 선택 유지)
- Raw Markdown 확인
- **Backlog 자동 탐지/선택**: `backlog` 이름 우선 + 최근 변경 후보 자동 선택, 상단 선택기로 수동 변경
- **Unified Backlog**: 현재/완료 작업을 한 화면에 통합하고 `All / Ready / Working / Hold / Blocked / Done` 버튼형 다중 필터 제공
- **Archive history**: `archive/YYYY-MM/` 재귀 읽기, `ID ↓` 기본 정렬, Auto page size 기본값 및 Updated 기준 정렬 변경
- **Keyboard navigation**: `↑/↓`, `Enter/→`, `←/Esc`, `/`, `PgUp/PgDn`
- **프로젝트 직접 이동**: 숫자키 `1`–`9` 단독 입력으로 사이드바 순서의 열린 프로젝트에 이동한다. 상세 화면에서도 동작하고 접힌 사이드바에도 첫 9개 번호를 표시한다. 없는 번호는 무시하며 최근 사용 순서로 재정렬하지 않는다. 입력·터미널·편집 영역·IME 조합 및 수정키 조합은 가로채지 않는다.
- **Web Terminal**: 좌측 `OPERATIONS → Terminal`에서 현재 프로젝트 루트를 working directory로 하는 실제 PTY 셸을 연다. macOS/Linux는 사용자 셸(zsh/bash/sh), Windows는 PowerShell/pwsh/cmd를 ConPTY로 연결한다.
- **Terminal 원격 보안**: localhost에서는 항상 사용할 수 있고, Tailscale HTTPS는 신뢰된 원격 관리 경로로 간주해 별도 localhost 사전 활성화 없이 원격 Terminal을 기본 허용한다. 원격 Terminal은 Tailscale HTTPS에서만 사용할 수 있으며 일반 LAN/공인망 접속의 Terminal API는 차단한다. 필요하면 localhost 또는 Tailscale 화면에서 원격 Terminal을 OFF/ON 할 수 있다.
- **Terminal lifecycle**: 브라우저가 끊긴 세션은 5분 동안 재연결할 수 있고 이후 자동 종료한다. 같은 프로젝트에서 새 Terminal을 시작하면 기존 세션을 종료하고 교체한다. xterm.js를 사용할 수 있으면 ANSI/방향키/Ctrl+C/resize를 지원하고, 브라우저 런타임을 불러오지 못하면 기본 명령 입력 fallback을 사용한다.

Web UI 시작은 active access probe를 강제하지 않는다. 마지막 preflight 관측값과 현재 프로세스에서 직접 보이는 restriction만
참고 정보로 표시한다. backlog 열람은 막지 않으며, 실제 subagent dispatch 직전에 fresh active preflight를 수행한다.

## 9. Worker 정체/사망 대응

선택적 runtime registry는 `_task_mecca/.runtime/agents/*.json`에 두며 Git에 포함하지 않는다.

```json
{"agent":"/root/controller/kkobugi","task_id":"A-143","heartbeat_at":"2026-09-17T13:00:00+09:00","state":"working"}
```

기본 정체 임계값:

```text
TASK_MECCA_STALE_WARN_SECONDS=1800
TASK_MECCA_STALE_CRITICAL_SECONDS=3600
```

- registry가 없으면 liveness는 `Runtime unknown`이다.
- live worker가 있으나 오랫동안 활동이 없으면 `Quiet`/`Stale`로 경고한다.
- registry가 존재하는데 doing의 assigned worker가 없을 때만 `Worker missing`을 강한 경고로 표시한다.
- `stale != dead`. 경고만으로 자동 hold/done 처리하지 않는다.
- Controller는 실제 live agent 상태를 확인하고 필요하면 재배정한다.

## 10. handoff 재개 확인

최신 smoke evidence `run-c644efc406c0ceba` / turn `01a11420-7e64-7b81-85ec-197e563a16a0`는 Codex capability 판단의 근거다. completed Controller를 재개할 때는 stale identity 여부와 handoff claim 상태를 먼저 확인하고, 새 turn 직전에 fresh Full Access preflight를 실행한다. send가 이미 성공했거나 결과가 불확실하면 같은 handoff ID의 journal을 확인한다. 새 Controller/Worker를 추측해 중복 dispatch하지 않으며, unsupported·stale·unknown은 hold와 재개 조건으로 남긴다.

## 10. 세션 재개

같은 세션이나 resume에서 이미 문서를 읽었다면 매 사용자 메시지마다 bootstrap을 반복하지 않는다. 다만 다음 경우
Full Access preflight는 다시 실행한다.

- 새 subagent batch를 처음 시작할 때
- 권한 설정을 사용자가 변경한 뒤
- access cache가 stale일 때
- 이전 worker가 권한 문제로 중단된 정황이 있을 때
- runtime이 바뀌었거나 현재 permission을 확신할 수 없을 때

목표는 절차를 사용자에게 떠넘기는 것이 아니라 **Root가 조용히 안전 조건을 확인하고, 문제가 있을 때만 사용자에게
필요한 한 가지 조치를 요청하는 것**이다.

> Backlog detail TOC: wide screens show the right-side TOC rail. On narrower screens, use the floating list icon to open the same TOC; it is no longer hidden by viewport width.

### Lifecycle timing accuracy

Task Mecca keeps committed Git transitions as the durable lifecycle source, and also records the first observed uncommitted state transition in `_task_mecca/.runtime/lifecycle_observations.json`. This prevents `Active Time` or `Wait Time` from resetting when a `doing`/`hold` backlog file is edited before its lifecycle commit lands. The runtime journal is ephemeral, ignored by Git, and is replaced by Git evidence when the transition is committed.

For older completed tasks where no `doing` transition was ever committed or observed, `Active Time` and `Queue Time` are shown as `-` rather than a misleading `00:00`. `Lead Time` remains available when registration/completion timestamps are known.

## 배포 경계

파일시스템 경계도 ownership을 그대로 반영한다.

- `_task_mecca/framework/**`: Task Mecca framework 및 customizable policy/document
- `_task_mecca/data/**`: project/agent가 축적하는 durable data. migrator가 절대 덮어쓰지 않는다.
- `_task_mecca/.runtime/**`: ephemeral runtime state
- `_task_mecca/backups/**`: migrator 안전 백업
- pre-0.2 `_task_mecca/backlog*/**`: legacy project-data compatibility

Installer는 `data/`나 backlog를 미리 만들지 않는다. 첫 등록 시 Registrar가 `ensure-backlog`를 호출해 기존 ledger를 사용하거나, 없을 때만 canonical `data/backlog/`를 만든다. Agent가 audit/measurement/test evidence 같은 durable 부산물을 만들 필요가 있으면 framework와 섞지 말고 `data/` 아래에 둔다. 하위 폴더명 자체는 Task Mecca가 강제하지 않는다.

migrate는 framework만 갱신하며 감시·보관 상태와 백로그·설정·인증정보를 보존한다. 수정한 관리 파일은 upstream 변경 여부와 무관하게 목록을 보여주고 ‘새 버전으로 덮어쓰기 / 기존 수정사항을 백업하고 진행 / 취소’를 선택하게 한다. 선택 전에는 파일이나 백업을 만들지 않고 백업 실패 시 중단한다. 비TTY·에이전트는 `task-mecca migrate --json`의 exit 3 / `status: choice_required`를 사람에게 전달한 뒤 `--choice overwrite|backup|cancel`로 실행한다. 의미 기반 자동 merge는 하지 않는다. Go `init`은 최초 설치와 Web 감시 등록을 유지하며 기존 설치는 변경 없이 migrate를 안내한다. Web 열기/재시작과 migrate는 등록하지 않는다. 프로젝트 관리는 `projects add|register|unregister|archive|restore|forget` 또는 Hub에서 명시 실행한다. 보관/목록 제거는 파일을 변경하지 않으며 실제 파일 관리는 사용자 책임이다.

### 마이그레이션 후 Root 세션 재동기화

현재 실행 중인 Root 세션은 마이그레이션 전에 읽은 지침을 계속 문맥으로 가지고 있을 수 있다. 따라서 migration이 다음 운영 지침 파일군을 실제로 변경했다면 현재 Root 세션을 **재동기화해야 한다.**

- `_task_mecca/ROOT_PROMPT.md`
- `_task_mecca/framework/SESSION_GUIDE.md`
- `_task_mecca/framework/SESSION_GUIDE.en.md`
- `_task_mecca/framework/collab.md`
- `_task_mecca/framework/EXECUTION_PROTOCOL.md`
- `_task_mecca/framework/EXECUTION_PROTOCOL.en.md`
- `_task_mecca/framework/roles/*.md`

단순 Web UI/CSS/runtime 구현 변경처럼 세션 행동 규칙이 바뀌지 않은 migration에는 재동기화를 요구하지 않는다.

Web UI에서 migration을 실행하면 migrator가 실제 upstream instruction 변경 여부를 판정한다. 재동기화가 필요하면 완료 팝업에서 현재 Root 세션에 그대로 붙여넣을 수 있는 프롬프트를 제공한다. 사용자는 이 프롬프트를 복사해 **현재 Root 세션**에 전달한다. Root는 새 subagent dispatch나 새 실행 단계를 시작하기 전에 최신 `ROOT_PROMPT.md`, 현재 언어의 `SESSION_GUIDE`, `collab.md`, `roles/root.md`를 다시 읽고, 변경된 운영 규칙을 현재 세션에 재적용한 뒤 작업을 계속한다.

Root 세션 자체를 새로 만들 필요는 없다. 최신 지침 재읽기와 재적용이 완료되면 기존 세션을 계속 사용할 수 있다.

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
## 수집 실패와 재개 신원 보존 (A-98)

역할별 실제 단계 전환에서만 짧고 구체적인 한국어 `--explanation`을 기존 Activity 경로로 전달한다. 매 도구마다 기록하거나 추가 LLM·heartbeat를 만들지 않는다. native 시작·관측·START·Activity·native 완료·수집 도착은 별도 근거다. pending/failed/ACK 전달 영수증은 실행 승인이나 측정 활동이 아니다. 실패 원문·정확한 request/operation·담당자·재개조건을 보존하고 기록 없는 시간을 유휴나 측정 완료로 바꾸지 않는다. 상세 복구는 Activity Recorder 문서를 따른다.
