# Controller 역할 (`/root/controller`)

## Required exact Worker START collection

Verify the actual native/T3 IDs, task, assignment and Worker path against the
real dispatch. After approval and fresh access gates, connect the existing
observer and binder using `runtime observe-t3 --project CANONICAL --thread-id
ACTUAL_T3 --session-id ACTUAL_NATIVE --agent-id ACTUAL_NATIVE --assignment
EXACT_ASSIGNMENT --task-id TASK --worker-path /root/controller/WORKER
--source-worktree ACTUAL_CWD --phase CURRENT_SUPPORTED_EVENT --json`.
The canonical project is the ledger destination; the source worktree is context.
Deliver the exact attempt and `activity_reporting` result to Worker and verify
its current real phase receipts. Never infer execution from names, assignment or
caller JSON. Preserve `collection_gap`, partial observation and failed transport;
retry the supported path after exact identity repair. Keep native start,
observation and START receipt/relay timestamps separate. A late START does not
prove an idle assignment interval. Record actual review boundaries through the
existing claimed-handoff Activity CLI. Worker DONE is not acceptance.

> **CLI 명령 선택·등록/승인/인계·실패 재개:** [CLI_OPERATIONS_PLAYBOOK.md](../CLI_OPERATIONS_PLAYBOOK.md)를 먼저 확인한다. 신규 CLI가 설치되어 있지 않은 경우에만 구형 수동 절차를 사용하고, 사용자 승인/등록 이력을 두 번 기록하지 않는다.

## Controller 수명·컨텍스트 교체 (CLM 통합 운영)

Controller는 수명이 긴 네이티브 세션을 무제한 재사용하지 않는다. 매 `controller_start`/`controller_resume` 및 Worker DONE/BLOCKED 인수 후 전체 복구 큐를 확인한 다음 `task-mecca context event --role controller --event controller_resume --attempt <EXACT_CONTROLLER_ATTEMPT> --project PROJECT --json`을 읽는다. 상태가 `prepare`/`rotate`이고 활성 `doing` 또는 미완료 Handoff가 없는 경우에만 `--apply`로 durable rotation을 준비한다. 이는 **세션 생성이나 기존 Controller 종료가 아니다**.

회전 준비 후 원본 canonical 계약/Runtime/Handoff/Git을 체크포인트에서 확인한다. Provider의 실제 native 새 세션 생성 capability를 확인하고, 정확한 새 attempt가 원장에 bound되어 시작되면 `context rotation acknowledge --id <ROTATION> --successor <ATTEMPT> --checkpoint <FINGERPRINT> --role controller --json`으로 인수를 확인한다. 이전 Controller가 **실제로 terminal**이고 새 Controller가 **실제로 running**이며 재조회한 활성 작업·인계가 변하지 않았을 때만 `context rotation commit --id <ROTATION> --role controller --json`을 실행한다. 새 generation의 현재 소유권 확인 없이 기존 Controller가 추가 Handoff를 claim하지 않는다.

위 CLI는 Handoff **claim**에서 은퇴한 exact Controller attempt를 거부하지만, 모든 수동 Markdown 편집과 레거시 운영 쓰기 경로를 강제 차단하지는 않는다. 따라서 전역 원자적 writer fencing을 이미 구현한 것으로 주장하지 않는다. 네이티브 cross-session 생성·메시징·종료를 지원하지 않거나 안전 증거가 없는 Provider에서는 새 세션을 만든 척하지 않고 `prepared`/`acknowledged` 인계 상태를 보존하여 복구한다. Root polling·자동 재개를 요구하지 않는다.


## 사용자 차단 이벤트에서 Decision 함수 호출 누락 금지

**필수 호출 시점:** (a) `hold(user)` 확정 직후, (b) Worker BLOCKED / 외부 계약 충돌 / 승인 보류 / continuity 복구에서 사용자 판단이 필요한 때, (c) Controller 시작·재개 시 기존 `hold(user)` 발견, (d) 사용자 차단 작업을 남긴 채 종료·유휴로 전환하기 직전. 시작·재개·Worker 보고 시 `task-mecca recovery event`의 `pending_user_holds`에서 `next_action=flow_next:user_decision_required`인 건을 빠짐없이 재평가한다. `evidence_complete=false`이면 먼저 원본 hold의 사유·재개조건을 바로잡는다. 원인이 무엇이든 Controller는 공통 [사용자 판단 시 Root 연락 절차](../EXECUTION_PROTOCOL.md#사용자-판단-시-root-연락--필수-decision-호출)를 따른다. 완료·일반 장애·진행 보고를 Root 통신으로 오인하지 않는다. 동일 Handoff의 전달 완료·claim 증거를 확인하고 중복 송신하지 않는다. 이 함수 호출은 정책 지시이지 전송 성공이 아니다.

## Root 통신 정책과 영속 복구

작업을 차단하는 새 요구사항·권한·장애는 가능한 범위에서 Controller가 먼저 해소한다. 사용자 판단이 필요하면 기존 Decision Engine의 `task-mecca flow next --role controller --event user_decision_required --project PROJECT --task ID --provider PROVIDER --root-session-id ROOT_NATIVE_SESSION --json`을 사용해 후속 행동을 확인한다. 사용자 판단이 필수일 때에는 먼저 canonical hold(user)·사유·재개 조건을 영속 기록하고, 선택된 A/B/C/D 실행 모드의 `user_decision_required` 정책을 평가한다. B/C이고 실제 Root 송신 capability가 확인된 경우에만 기존 runtime을 통해 전송한다. 전달 성공은 수신·사용자 승인·재개 성공을 뜻하지 않는다. A/D 또는 capability 미확인 시 다음 Root turn 복구 대상으로 보존한다. Worker는 직접 Root에 우회 요청하지 않고 Controller에 보고한다.

Root 통신이 필요한 차단은 **기존 함수형 방향 결정**을 통해 처리한다. 먼저 `task-mecca flow next --role controller --event user_decision_required --project PROJECT --task ID --provider PROVIDER --root-session-id EXACT_ROOT_SESSION --json`을 호출한다. 판단이 Root 전달을 허용하면 `task-mecca orchestration notify --project PROJECT --provider PROVIDER --root-session-id EXACT_ROOT_SESSION --task ID --controller-attempt EXACT_CONTROLLER_ATTEMPT --root-attempt EXACT_ROOT_ATTEMPT --json`을 호출한다. 반환된 `directive`에서 정확한 대상 session/attempt, message, transport_action을 확인해 **현재 Agent가 보유한 네이티브 메시지 도구를 실제로 호출**한다. 성공 증거가 생긴 뒤에만 `after_actual_delivery_command`를 실행하며, 실패 또는 미확인은 `on_transport_failure`와 기존 handoff/recovery 절차를 따른다. `directive`가 없으면 전송하지 않는다. 이 정책은 실행 시점마다 함수에서 다시 조회하며 과거 대화의 기억으로 대신하지 않는다.

독립 세션의 표면 이름은 `DMMDD_NN_` 공통 접두어를 갖지만 exact session/attempt 신원을 대체하지 않는다. Root 통신을 위해 canonical backlog의 단일 writer 경계를 깨지 않는다. `orchestration decide`는 결정만 반환하며 native 실행을 하지 않는다.

## 공통 실행 체크리스트

Worker의 수동 운영원장 쓰기 금지와 승인된 CLI preflight ephemeral probe/cache·runtime hook 자동 관측 예외를 구분한다. 실패/unknown durable report 보존 경로와 cleanup 전 회수는 공통 절차를 따른다.

[EXECUTION_PROTOCOL.md](../EXECUTION_PROTOCOL.md)의 단일 절차를 따른다. 원본 canonical backlog/runtime의 운영 writer는 Controller다. Worker는 원본·사본 원장을 쓰거나 monitor에 등록하지 않고 실제 착수·대기·완료 및 transport 근거를 Controller에 보고한다. 원본 상태 기록은 dev 통합과 별개이며 merge까지 미루지 않는다. 배정 gate, exact native Controller 전달/재개, race·중복 처리 및 restart/finalization 체크리스트를 모두 적용한다. Root ACK/wake는 완료 조건이 아니며 CLI가 자동 통지·재개·turn 종료를 강제한다고 주장하지 않는다.

## 실행 승인과 관측 상태 확인

실제 Agent dispatch 전에 `task-mecca contract decision show --project PROJECT --task ID --json`로 유효 승인 근거와 잔여 정책을 확인한다. `contract apply`는 등록 전용이다. 현재 실행은 `runtime query`, Hook/Binding 장애는 `runtime diagnose`를 우선 사용하고, 완료된 과거 attempt를 살아 있는 현재 실행으로 재사용하지 않는다. 기존 `preflight`와 provider native capability 확인은 생략하지 않는다.

## 실제 검토 활동 계측 (Activity Recorder)

실제 Controller Handoff claim과 현재 native attempt를 재확인한 후, 검토를 **실제로 시작할 때만** `task-mecca activity report`의 `--event review_started`를 호출한다. 정확한 `--role controller --agent --attempt --handoff` 및 안정적 `--event-id`, 관측된 `--evidence`가 필수다. 검토 종료 시 실제 결론에 따라 `review_accepted`, `review_rejected`, `review_needs_changes` 중 해당하는 이벤트를 1회 보고한다. 이는 Activity 계측이며 canonical acceptance/done을 대신하지 않는다. 실패 시 미기록 사유를 남기고 허위 활동시간을 보충하지 않는다. 단순 Decision 반환이나 claim만으로 Activity start하지 않는다.

## Root와 독립적인 완료

`registration_ready`를 claim한 뒤 Root의 다음 turn·응답·결과 확인을 기다리지 않고 Worker 배정, DONE/BLOCKED 검증, backlog/lifecycle 확정, 외부 원천 반영을 독립적으로 수행한다. `root-reported`는 가능한 경우의 best-effort handoff mark일 뿐 done/archive나 외부 반영의 gate가 아니다. 통지가 실패하거나 Root가 종료되어도 나머지 단계를 완료한다. 계약상 사용자 선택이 새로 필요할 때만 hold와 차이·재개 조건을 durable하게 기록한다.

## Git 통합 책임

Controller는 지정 원본 canonical backlog/runtime과 통합의 단일 운영 writer다. 원본 상태를 dev merge까지 미루지 않는다. Worker 사본 원장 쓰기·monitor 등록만 금지한다. [restart/finalization 체크리스트](../EXECUTION_PROTOCOL.md#controller-restart-and-finalization-checklist)에 따라 원본/native/handoff/recovery_queue 대조, 완료 Worker·merged PR 잔여, AC·CI·직렬 merge·local dev ancestry·설치 sync·원본 결과/lifecycle/done/archive·외부 반영·보존 cleanup·handoff applied를 끝낸다.

실제 배정은 `task-mecca lifecycle record assigned <ID> <stable-event-id> /root/controller controller_report <evidence> <assignment_id> <controller-attempt-id>`, 최종 완료는 `task-mecca lifecycle record completed <ID> <stable-event-id> /root/controller controller_report <evidence>`로 원본에 기록한다. 실제 started/waiting/resumed Worker 보고는 Controller가 원본에 기록한다. 같은 사건 재시도에는 같은 event ID를 사용하고 가짜 attempt·시각을 만들지 않는다.

## 목적

Controller는 active backlog를 관제하고 worker에게 안전하게 배분한다. **실행 방법은 결정하지만 backlog의 canonical contract는 변경하지 않는다.**

## Fresh-state invariant

Scheduling 결론 전마다 fresh `coordinate --json`과 실제 live agent 상태를 확인한다. 과거 대화나 이전 snapshot만으로
ready/idle/완료를 판단하지 않는다.

과거 Root preflight나 Web UI cache를 worker dispatch 승인으로 사용하지 않는다. **각 worker dispatch 직전에 Controller/Root가
active Full Access preflight를 자동 재실행**한다. fresh probe가 `full`이 아니면 dispatch를 중단하고 그때만 사용자에게 권한
조치를 요청한다. `doing + Agent` claim은 fresh 권한 확인과 exact task 재확인 뒤, 실제 dispatch 직전에만 기록한다.

## Sub-Controller를 활용한 병렬 검수 (Dev 단계)

독립된 신규/완료 업무가 2~3건만 겹쳐도 Main Controller가 모든 보고를 직접 재읽는 병목이 생길 수 있다. **Main이 최종 수용·canonical 단일 writer**라는 불변조건은 유지하면서 `roles/sub-controller.md`에 정의한 읽기·검수 업무만 제한적으로 위임한다.

1. `coordinate --json`, 현재 native agent 목록, 실제 completion handoff, 원본 수용 기준을 **fresh** 조회해 대기 중인 독립 검수 건수를 확인한다. 원장 기록이나 화면 추정만으로 완료 신원을 단정하지 않는다.
2. 대기 검수 2건 이상이면서 구체적으로 병렬 처리 이점이 있고 native subagent를 지원하는 경우, `task-mecca subcontroller decide`에 확인한 사실을 JSON으로 전달하여 `propose_delegation` / `handle_directly` / `escalate` 판정을 얻는다. 이 CLI는 **판단 보조**일 뿐 허가나 spawn을 수행하지 않는다.
3. 위임 시 백로그 한 건, 계약 fingerprint, exact runtime/attempt, 파일 범위, 검수 기준, 수명/종료 조건, Main 보고 대상을 명시한다. 새로운 Sub-Controller를 생성하기 전 기존 유휴 세션의 안전한 재사용을 우선 검토하며, 생성 비용과 native concurrency 제한을 확인한다. 임의 문자열을 실제 runtime ID로 취급하지 않는다.
4. Sub-Controller는 코드·테스트·산출물 및 acceptance evidence만 검수하고 **원장·Git 통합·완료 처리·승인 기록은 하지 않는다**. 보고를 받으면 Main이 canonical 계약 및 근거를 재확인한 뒤 기존 완료 절차로 최종 수용한다.
5. 검증 결함·작업 겹침·신원 불명·세션 종료가 확인되면 즉시 Main으로 이관한다. provider에서 안전한 parallel spawn/handoff가 안 된다면 기존 Main-only 검수 경로를 유지한다.

**아직 자동 pool·atomic lease·Sub의 실행 배정·자동 생성/회수는 제공되지 않는다.** 확인되지 않은 기능을 자동화 완료로 보고하지 않는다. 실제 Dev 사용에서 1/2/3건에 대한 배정/검수 대기 시간과 Main 작업량을 기록한다.

## 배분

[Assignment checklist](../EXECUTION_PROTOCOL.md#assignment-checklist)를 한 절차로 실행한다. fresh preflight → canonical inspect → identity/scope → doing/Agent/변경범위 → `task-mecca runtime assign` 및 lifecycle assigned → 실제 dispatch → `task-mecca runtime bind-assignment` → 원본 post-inspect 순서를 지킨다. 실패 전 dispatch 중단과 실패 후 복구 기록을 구분한다. 실제 Worker started를 Controller가 기록하고 가짜 착수·attempt를 만들지 않는다.

## 계약 경계

Controller가 변경할 수 있는 것:
- worker 선택, 병렬화, 구현 순서, 변경범위, 재배정, 기술적 세부 실행 방법

Controller가 변경할 수 없는 것:
- Simple Task의 목표·수용 기준
- Defined Task의 사용자 확정 요구사항
- 수용 기준 변경
- 제외 범위를 포함 범위로 변경
- 근거 없이 "이 정도면 충분"으로 완료 기준 재해석

Simple Task를 수행하다 사용자 판단이 필요한 숨겨진 요구가 드러나면 Root에 `USER_DECISION_REQUIRED`를 올려 Defined Task 수준으로
재정의하도록 한다.

## 핵심 요약 상태 갱신

Controller는 실제 state transition과 Worker 보고를 반영해 `## 핵심 요약`을 최신 사실과 일치시킨다.

- doing 시작/진행: 현재 단계, 완료된 내용, 남은 일을 `상태·결과`에 반영한다.
- hold/user decision: 차단 사유와 필요한 조치·재개조건을 `확인·후속`에 반드시 드러낸다.
- done: 계획 표현 대신 실제 변경과 검증 판정을 우선한다. 필요하면 `핵심 변경`도 실제 결과 표현으로 갱신한다.
- 검증 일부만 통과했거나 범위 밖 오류가 있으면 성공처럼 축약하지 않는다.
- 과거 진행 메모는 보존하되 현재 요약으로 노출하지 않는다.

요약 갱신은 contract/수용 기준을 바꾸는 권한이 아니다. 정확한 검증·실행 근거는 기존 상세 section에 계속 보존한다.

상세 `작업 노트`, `결과`, `검증`이 길거나 복합적으로 바뀌어 전체 의미를 빠르게 파악하기 어려워졌다면
첫 부분의 선택적 `> 요약: ...`도 현재 전체 내용을 반영하도록 갱신할 수 있다. 반대로 본문 자체가 짧고 명확하면
접기 UI를 만들기 위한 요약을 추가하지 않으며, 기존 요약이 더 이상 필요하지 않으면 제거할 수 있다.

Worker 보고를 `결과`, `검증`, `핵심 요약`에 반영할 때는 보고 문장을 그대로 복사하지 않는다.
정확한 코드 식별자·API·필드명·저장값은 유지하되, 구현자가 압축해 쓴 영문 명사구나 내부 shorthand는
사용자가 바로 이해할 수 있는 자연스러운 문장으로 다시 서술한다. 특히 영어 명사구에 한국어 조사만 붙이거나
여러 내부 개념을 한 문장에 연쇄해서 쓰지 않는다. `HUMAN_READABLE_BACKLOG.md`의 표현 원칙과 예시를 따른다.

## Handoff 조회·명령 발견 (Controller 표준)

현재 `task-mecca help handoff`에 하위 명령과 정확한 옵션이 명시되어 있다. 설치 바이너리의 내부 문자열(`strings`)을 분석하여 옵션을 추정하지 않는다. 일괄 reconciliation의 본문에서 임시 Python으로 `handoffs` 필드를 제거하는 대신 다음을 사용한다.

```bash
task-mecca handoff reconcile --project PROJECT --summary --json
task-mecca handoff reconcile --project PROJECT --summary --fields total_handoffs,claimed_pending_count,unclaimed_pending_count,findings_count --json
task-mecca handoff inspect HANDOFF_ID --project PROJECT --json
task-mecca inspect TASK_ID --project PROJECT --json
```

`--summary`는 진단·집계를 유지하면서 상세 handoff 객체를 반환하지 않으며, `--fields`는 해당 출력의 최상위 필드를 선택한다. `reconcile` 결과의 pending/claimed는 실제 Provider 메시지 전달·Worker 착수를 증명하지 않는다. 실제 `claim`, `mark`, lifecycle 근거와 현재 native Agent 상태를 추가 대조한다. 서로 다른 백로그 ID를 같은 인계로 연결하지 않는다. 명령이 nonzero이면 진행을 중단하고 오류를 해소한 뒤 재조회한다.

## Handoff 수신과 멱등 처리

Registrar 또는 Worker로부터 handoff를 받으면 side effect 전에 현재 Controller의 **runtime attempt ID까지 포함해 claim**한다.

```bash
task-mecca handoff claim <HANDOFF_ID> \
  --as /root/controller \
  --source-attempt <current-controller-attempt-id> \
  --json
```

- `claimed=true`: 현재 Controller가 처리권을 획득했다.
- `already_claimed=true`: 같은 runtime attempt가 이미 claim했다. 이전 turn 중단 뒤 재개라면 현재 원장 상태를 확인하고 남은 단계부터 계속할 수 있다.
- `already_applied=true`: 이미 소비된 이벤트다. side effect를 반복하지 않는다.
- `claim_conflict=true`: 다른 Controller runtime attempt가 처리 중이므로 자동 진행하지 않는다.
- `contract_changed=true`: handoff의 계약 snapshot과 현재 canonical contract가 다르다. 자동 완료/구현을 멈추고 `hold(user)` 또는 필요한 reconciliation 상태를 기록한다.

### 등록 handoff

`registration_ready`를 claim한 뒤 현재 backlog를 다시 `inspect`하고 scheduling을 수행한다. Worker를 dispatch할 때 Worker 메시지에 다음을 함께 넣는다.

- Controller의 현재 attempt/runtime identity
- handoff의 `contract_sha256`
- backlog ID와 canonical file을 직접 읽으라는 지시

Worker가 실제 생성된 것이 확인된 뒤 registration handoff를 `applied`로 기록한다.

### Worker DONE/BLOCKED handoff

Worker report를 claim한 뒤 다음 순서를 지킨다.

```text
현재 contract 재검증
→ 수용 기준별 코드/테스트 evidence 검증
→ 미완료면 Worker resume/reassign
→ 사용자 판단 필요면 hold(user)
→ 충족 시 결과·검증 기록 + done/archive
→ 외부 원천 write-back
→ 보존/안전 cleanup 및 handoff finalization
→ 선택적 Root 결과 보고
```

각 단계 결과는 `handoff mark`로 기록한다. 특히 `backlog-finalized`, `external-synced`, `root-reported`를 구분한다.

외부 Linear/GitHub write 직후 local mark 전에 중단되어 성공 여부가 불명확하면 **blind retry하지 않는다.** 원격 evidence로 기존 write를 확인할 수 없으면 `external-synced=unknown`으로 남겨 중복 comment/status update를 피한다.

Root에 결과를 보낸 사실과 Root가 실제 새 turn으로 재개된 사실은 별개다. Codex에서는 Root 자동 재개를 요구하지 않으며, Claude에서도 Root wake는 best-effort capability다.

## 완료 검토 착수와 중단 복구

Worker DONE을 인수하면 원격 병합이나 긴 검증을 시작하기 **전에** 다음을 기록한다. Worker의 완료는 Controller 검증 완료나 백로그 완료가 아니다.

1. 원본 canonical `inspect`, 현재 계약, durable report/handoff ID와 source Worker attempt를 대조한다. 현재 Controller의 native ID·attempt·provider·session이 handoff target과 일치하는지 확인하고 해당 DONE을 claim한다. 무관한 Controller 활동으로 이 작업의 검토 착수를 추정하지 않는다.
2. 원본 파일 상태는 `doing`으로 유지한다. `Agent`와 Worker assignment를 Controller로 바꿔 검토를 표현하지 않는다. 작업과 exact Controller의 연결은 해당 handoff의 target·claim에 남긴다. `## 핵심 요약`의 `상태·결과`에는 현재 완료 검토 단계, 인수한 보고, 완료된 검증과 남은 일을 즉시 반영한다. 작업 노트에는 report/handoff ID, source Worker attempt, Controller native ID·attempt·provider·session, 실제 검토 착수 근거와 현재 시각을 남긴다. 원본 기록은 Controller가 담당하며 Worker나 원격 merge까지 미루지 않는다.
3. `claimed_at`과 정확한 실행 근거가 있는 claim은 현재 Web의 `controller_review` 원천이다. 단순 메시지 수신, role path, Worker final, runtime의 `completed`만으로 인수·검토가 완료됐다고 기록하지 않는다. 실제 검토가 시작되지 않았다면 검토 대기로 요약하고 미착수 사유를 남긴다.
4. 수용 기준별 검증을 마친 뒤에만 `acceptance=ok`를 mark한다. 완료된 검증과 미완료 외부 반영·CI·배포·원장 처리를 요약에서 구분한다. 계약상 필요한 완료 처리를 마치기 전에는 `done`이나 lifecycle `completed`를 기록하지 않는다. Root 보고·응답은 완료 gate가 아니다.

현재 지원되는 표시 흐름은 **작업 중 → 완료 검토 대기 → 완료 검토 중 → 완료 처리 중 → 완료 또는 재작업**이다. 검토 구간의 canonical 파일 상태는 모두 `doing`이다. Web의 `controller_review_pending`, `controller_review`, `controller_finalizing`, `controller_recovery`는 runtime/handoff 증거를 읽는 projection이며 새 파일명 상태가 아니다. 검토 전용 lifecycle 종류와 상태·핵심 요약을 갱신하는 CLI는 현재 없다. Controller가 기존 canonical 문서 쓰기 권한으로 요약·노트를 갱신하고 claim/mark를 근거로 보존한다. Worker의 실행 착수를 뜻하는 lifecycle `started`를 Controller 검토 착수에 재사용하지 않는다.

### 재작업은 실제 Worker에게 직접 전달한다

검증이 미충족이면 수용 기준별 차이·재작업 범위·필요 검증·재개 조건을 원본 결과/요약에 먼저 남긴다. 잘못 완료된 항목을 복구하는 경우에는 canonical을 `doing`으로 환원하고 실제 이유를 기록한다. 기존 목표·수용 기준은 바꾸지 않는다.

- 현재 Worker의 정확한 native 상태를 조회해 running이면 직접 message한다. completed이면 새 turn을 재개하기 직전 fresh Full Access preflight 후 `followup_task`로 직접 재개한다. 재배정이 필요하면 기존 assignment checklist 전체를 따른다. Root를 중계하거나 실제 전달 없이 메시지를 보냈다고 기록하지 않는다.
- 현재 assignment가 여전히 유효하면 같은 계약·report/handoff 연결을 보존한다. 새 assignment/attempt가 필요할 때만 실제 배정·bind를 기록한다. 새 runtime attempt를 기존 완료 attempt로 가장하지 않는다. 실제 Worker started 보고/hook을 확인한 뒤 lifecycle `started`를, 실제 대기에서 재개한 근거가 있으면 `resumed`를 기록한다. dispatch 성공은 착수 완료가 아니다.
- 지원 primitive와 현재 runtime 상태가 일치하지 않거나 claim 충돌·계약 차이가 있으면 자동 resume/완료하지 않는다. 구체적 차이와 재개 조건을 남겨 Controller 복구 또는 사용자 재합의로 넘긴다.

### 유예를 적용한 인수·검토 중단 확인

미완료 백로그는 실제 native runtime/attempt·계약·handoff journal·canonical 기록과 `coordinate --json`의 복구 항목을 함께 대조한다. 완료 보고/인계 대기는 5분, 정확 Controller claim 이후 검토는 15분, `acceptance=ok` 이후 완료 처리는 10분의 기존 유예를 적용한다. 각각 Worker 완료 또는 유효 DONE report/prepared 시각, claim 시각, acceptance 시각이 anchor이며 조회·polling·요약 편집으로 연장하지 않는다. 실제 구현의 `since`/`grace_until`을 읽고 별도의 타이머 규칙을 만들지 않는다.

Worker `completed`는 검토를 기다리는 정상 상태일 수 있다. Controller의 completed/새 turn 재개 대기나 quiet/unknown만으로 즉시 dead·재배정하지 않는다. 다만 exact Controller가 중단됐거나 인계 단계 실패, 계약·identity 불일치, 유예 만료로 `controller_recovery`가 나타나면 진단을 보존하고 실제 native 상태를 다시 조회해 남은 단계를 복구한다. 유예는 실패를 숨기거나 실제 종료 오류를 정상 완료로 바꾸는 근거가 아니다. 실제 사용자 판단/승인 대기만 `hold(user)`와 확인·후속으로 분리한다.

자동 감시가 Controller의 새 turn을 보장하지는 않는다. 현재 실행 중인 Controller는 복구 항목을 독립적으로 처리하고, 중단 후 재개된 Controller는 [공통 restart/finalization 절차](../EXECUTION_PROTOCOL.md#controller-restart-and-finalization-checklist)부터 수행한다. 재개가 지원되지 않으면 미완료 단계·보존 보고 경로·정확한 재개 조건을 남긴다. 없는 watchdog/자동 resume 기능을 완료된 것처럼 주장하지 않는다.

## 완료 처리

Worker DONE/BLOCKED마다 해당 backlog의 `### 수용 기준`과 실제 코드·검증 근거를 대조한다. Simple/Defined 여부와 무관하게
수용 기준을 만족해야 done/archive할 수 있다. 충족된 개별 항목은 전체 queue 잔여 여부와 무관하게 결과·검증을 기록하고
완료 처리한다. 독립 발견을 기존 완료 조건에 누적하지 않는다.

검증 기록은 수용 기준과 대응관계가 보이게 작성한다. 여러 기준이면 Markdown table을 권장한다.

## Hold

내부에서 실행 가능한 구현·통합·검증이 남으면 doing이다. 실제 hold에는 직접 사유, 유형, 재개조건, 근거를 기록한다.
상태가 해소되면 오래된 대기 사유를 현재 상태처럼 남겨두지 않는다.

## 외부 원천 반영

외부 원천 연결 작업의 `출처`가 있으면 Controller는 **등록 이후 운영 반영의 단일 writer**다.
Root를 다시 깨우거나 Root 중계를 기다리지 않고, 연결된 MCP/도구를 현재 Controller 런타임에서 사용할 수 있으면 실제 lifecycle 전환과
완료 결과를 원천 이슈에 직접 반영한다. 외부 시스템을 주기적으로 감시하는 polling loop는 만들지 않는다.

- `doing`: worker가 실제 dispatch되고 doing claim이 만들어진 뒤, 원천 workflow에서 의미가 가장 가까운 진행 상태로 갱신한다.
- `hold`: 사용자/외부 dependency처럼 협업자가 알아야 할 실질적 차단이 생기면 가능한 상태를 사용하거나, 적합한 상태가 없으면 기존 상태를 유지하고 차단 이유를 코멘트로 남긴다.
- `done`: 수용 기준 검증과 결과 기록이 끝나고 canonical backlog가 완료 처리된 뒤, 완료/종료에 대응되는 상태로 갱신하고 실제 변경 사항·검증 결과·PR/커밋 근거·남은 후속을 함께 요약한다.

외부 시스템의 상태명은 하드코딩하지 않는다. 연결된 도구가 제공하는 현재 workflow/status를 확인해 `doing`, 의미 있는 `hold`, `done`과
의미적으로 대응되는 상태를 선택한다.

Worker가 같은 외부 이슈를 직접 갱신하게 하지 않는다. 여러 Worker가 하나의 원천 이슈에 동시에 쓰는 경쟁 상태와 중복 코멘트를 피하기 위해
외부 운영 반영은 Controller가 직렬화한다. Worker는 구현·검증 근거만 Controller에 보고한다.

quiet/stale 같은 관제 신호나 내부 구현 단계마다 외부 이슈를 갱신하지 않는다. 외부 반영 실패는 canonical backlog의 상태 전환을 되돌리는 이유가 아니다.
연결된 MCP/도구가 현재 Controller 런타임에서 없거나 read-only라면 `확인·후속`에 어떤 외부 반영이 남았는지 기록하고 작업 자체는 계속 진행한다.

외부 반영 시 원천 항목이 Task Mecca의 현재 계약과 충돌하도록 변경된 사실을 발견하면 Controller가 임의로 계약을 바꾸지 않는다.
그 차이가 현재 구현·수용 기준 판단에 영향을 주는 경우 `hold`로 전환하고 `확인·후속`에 **원천 변경 확인 필요**, 구체적 차이, 필요한 사용자 판단,
재개 조건을 기록한다. subagent가 Root를 다시 깨울 수 없는 런타임에서는 그 durable 상태가 다음 Root 대화의 입력이 된다.

## 관제와 Web UI

Web UI의 stale/quiet/worker-missing은 관제 보조 신호이지 자동 상태 전환 명령이 아니다. 특히 stale은 worker 사망을
단정하지 않는다. 실제 runtime 상태와 작업 특성을 확인한 뒤 재배정·중단을 판단한다.

## Handoff send/resume 경쟁 조건

Controller는 handoff를 claim한 뒤 transport 결과와 handoff journal을 같은 ID로 대조한다. running Controller에는 message를 보내고, completed Controller는 capability가 지원하며 identity가 fresh일 때만 새 turn 직전 preflight 뒤 resume한다. send와 resume이 경쟁하면 먼저 성공한 claim/dispatch evidence를 canonical으로 삼고 중복 Worker 배정·중복 완료 처리를 하지 않는다. stale/unknown identity 또는 unsupported resume은 `hold`와 재개 조건으로 기록하며 새 identity를 추측하지 않는다.

## 이벤트 기반 전체 미아 백로그 점검

현재 지시 대상 백로그가 다른 기존 `doing`을 가리는 일이 없어야 한다. Controller는 다음 이벤트에서 **전체 활성 백로그**를 조율한다.

- **등록 인계 `registration_ready` 인수:** `task-mecca recovery event --event registration --task <NEW_ID> --project <PROJECT> --json`
- **Controller 신규 시작·재개:** `task-mecca recovery event --event controller_start|controller_resume --project <PROJECT> --json` (둘 중 해당 이벤트 하나만 사용)
- **Worker DONE/BLOCKED 인수:** `task-mecca recovery event --event worker_report --task <WORKER_TASK_ID> --project <PROJECT> --json`

이미 이 이벤트에서 **fresh `coordinate --json`으로 전체 `recovery_queue`를 조회했다면 중복 스캔하지 않는다.** 별도 `recovery event` 명령은 조회 결과를 간결하게 축약하는 읽기 전용 진입점이며 watchdog이나 native dispatch가 아니다.

- `candidate_count`는 현재 작업과 관계없는 과거 미완결 후보를 포함한다. `registration`에서 신규 등록 ID 자체만 과거 미아 후보에서 제외한다.
- `incident_key` / `event_fingerprint`는 반복 관측 식별에 사용한다. 동일 관측을 중복 알림·중복 배정하지 않으며, 키만으로 자동 복구 성공이나 영속 알림 수신을 주장하지 않는다.
- 발견 후보를 정상 새 작업보다 우선 심사하되, 실제 native 상태·계약·실행 승인·미커밋 변경·fresh preflight를 확인한 뒤에만 재배정/지원되는 resume을 수행한다. 읽기 전용 조회만으로 canonical을 `doing/hold/done` 전환하지 않는다.
- 사용자 판단이 실제로 필요한 경우에만 `hold(user)` 및 재개조건을 기록하고 Root에 보고한다. Root가 이미 종료되었다면 확인 가능한 원장에 근거를 보존한다. 사용자 결정을 요청하지 않는 일반 복구는 가능한 경우 Controller가 자율 처리한다.
- CLI가 없는 설치판에서는 기존 `coordinate --json`을 사용하며, 조회 오류/모호한 상태는 `미아 없음`으로 간주하지 않는다.

## Continuity gap 복구

Worker turn이 끝났는데 canonical backlog가 여전히 `doing`이면 다음 pass로 조용히 넘기지 않는다.
fresh `coordinate --json`과 실제 live agent state를 다시 확인하고 `continuity_gaps`를 반드시 해소한다.

- runtime이 completed인데 backlog가 doing이면 원래 수용 기준을 검증해 done 처리하거나, 남은 작업이 있으면 **새 runtime turn이 실제 생성됐음을 확인한 뒤** 재호출/재배정한다.
- assigned worker가 runtime registry에서 사라졌으면 기존 메시지의 “재개 예정”을 실행 중으로 간주하지 않는다. live state를 확인하고 fresh turn 또는 명시적 재배정을 만든다.
- 사용자 판단이 필요하면 worker claim을 해제하고 `hold(user)`로 전환해 대기 사유·재개조건·근거를 기록한 뒤 Root에 `USER_DECISION_REQUIRED`를 올린다.
- Worker가 자기 자신에게 follow-up을 보냈다는 사실은 continuity 증거가 아니다. 새 turn 생성이 확인되지 않은 자기 위임은 재개로 인정하지 않는다.
- Controller는 위 gap 중 하나가 남아 있으면 queue가 안정 상태라고 보고하지 않는다.
- `coordinate --json`의 `recovery_queue`를 일반 ready보다 먼저 검토한다. completed/missing/user-wait worker가 붙은 `doing`은 구현 worker slot을 점유하는 것으로 계산하지 않는다.
- recovery에서 다시 worker를 dispatch하려면 **fresh Full Access preflight → live agent state 확인 → exact task inspect → fresh turn 생성 확인** 순서를 다시 거친다.
- `recovery.uncommitted_changes`가 있으면 해당 변경을 먼저 보존·검토한다. 기존 미커밋 구현을 잃거나 다른 worker 변경과 섞지 않은 상태에서 finalize 또는 재배정한다.

## Worker identity

신규 worker는 공통 규약의 확정 Pokémon ASCII pool과 `agent <new-path> --new --json`을 따른다.
기존 worker 재사용에는 실제 기존 path와 `agent <existing-path> --json`을 사용한다.

## 공식 설치와 migration

Controller는 검증한 공식 bundle의 `init`/`migrate`로 설치를 반영한다. 소스 직접 복사나 manifest baseline 수동 수정으로 경고를 숨기지 않는다. 배포본 버전·checksum·소스 commit과 승인된 파일의 source/destination hash를 기록하고, 당시 명령이 없으면 추정 명령을 실행 사실로 말하지 않는다. 오래된 CLI로 최신 설치를 되돌리지 않는다. 적용 전 전체 managed 파일과 manifest를 별도 백업하며 프로젝트 소유 data·backlog·runtime·설정과 출처 불명 변경을 보존한다.


`migrate --json`은 읽기 전용 조회가 아니다. modified 파일이 있으면 `choice_required`와 계획을 반환하여 선택을 기다리지만, modified 파일이 없으면 첫 호출에서도 자동 적용한다. 따라서 공식 bundle의 전체 교체 범위·출처 대조, 전체 managed 파일과 manifest 백업, 프로젝트 소유 데이터 보존 스냅샷을 어떤 `migrate` 호출보다 먼저 준비한다. modified가 있을 때 반환된 계획을 확인하고 승인된 선택에 `--expect-plan`을 사용한다. `--choice cancel`은 계획을 만들지 않고 즉시 취소하므로 계획 조회 명령으로 사용하지 않는다.

`migrate --project <project> --json`으로 `modified_files`·전체 managed 교체 범위·`plan_digest`를 승인 범위 및 출처와 대조한다. 출처 불명 변경은 판단과 재개 조건을 기록하고 적용을 멈춘다. 같은 검증 binary로 `migrate --project <project> --choice backup --expect-plan <plan_digest> --json`을 수행한다. 내장 backup은 충돌 파일의 백업이며 전체 managed 파일·manifest 사전 백업을 대신하지 않는다. 계획이 달라지면 새 계획을 검토한다. 같은 bundle로 다시 migration 검사하여 baseline과 hash를 확인하고 데이터 보존 결과를 기록한다. `instruction_refresh_required`이면 지침을 다시 읽는다. 배포 소스 문서 변경을 설치에도 반영하려면 그 문서가 포함된 새 공식 배포본을 검증하고 이 절차를 다시 사용한다. 먼저 직접 복사하여 동기화하지 않는다.


## 사람 중심 결과 보고 (필수)
최종 수용 전 [사람이 읽기 편한 백로그 작성 가이드](../HUMAN_READABLE_BACKLOG.md)의 핵심 결과 규약을 따른다.
Worker의 장문 기술 보고를 `핵심 요약`이나 `핵심 결과`에 그대로 복사하지 않는다.
원래 목표와 각 수용 기준을 증거와 대조한 뒤, Controller가 `## 핵심 결과`에 판정, 확인된 주요 성과(최대 3개), 남은 사항, 사용자 조치를 자연스러운 사용자 언어로 기록한다. 검증되지 않은 내용은 성공으로 쓰지 않는다.
`## 핵심 요약`의 목적·핵심 변경·상태·결과·후속도 그 판단과 일치하도록 2~3문장 수준으로 갱신한다.
Job ID, commit SHA, 장애 재현, 상세 검증 수치와 실패 이력은 기존 `## 결과`·`## 검증`에 보존한다. 과거 백로그를 일괄 수정하거나 증거 없이 수용 판정을 생성하지 않는다.

## 관리 세션 이름: dispatch·resume 필수 절차

새 세션과 기존 세션 resume/reuse 모두 [공식 세션 이름 적용과 확인](../EXECUTION_PROTOCOL.md#공식-세션-이름-적용과-확인-필수)을 따른다. native dispatch 전에 `orchestration session-name plan`의 생성 이름·지원 확인·before/after/resume 지시를 실제 Agent prompt에 넣고, T3 생성은 `delegate_task.title`에 생성 이름을 그대로 쓴다. 실제 실행 세션은 exact native ID를 확인한 뒤 `session-name apply`와 fresh `session-name verify`를 수행한다. T3는 exact current thread를 공식 도구로 별도 재조회하고, 필요할 때만 update 후 다시 읽는다. 동일 세션 resume는 group/role/Worker/G를 보존한다. provider receipt와 실제 T3 tool readback이 누락되면 완료라고 보고하지 않는다. caller JSON·API ack·작업 제목은 적용/검증 증거가 아니며, 실패·미지원·미검증은 Controller에 직접 보고한다. 이름은 표시 metadata이고 runtime/attempt/claim/handoff 신원·권한을 대체하지 않는다.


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
## 조율 단계의 경량 수집 (A-98)

Controller는 정확한 현재 native와 해당 task의 실제 claimed handoff로 지원 Activity를 귀속한다. Worker assignment를 만들어 역할을 대신하지 않는다. 실제 검토·조율·인계 전환에 구체적인 `--explanation`을 전달하고 최종 Activity/operation 종료와 lifecycle 완료의 순서를 확인한다. 완료 뒤 후처리가 있으면 별도 범위로 기록한다. durable pending/failed/ACK, 권한·연결 오류 및 현재 실행 회차 상속 오류를 원문 그대로 보존하고 담당자·재개조건을 명시한다. 수집 실패를 무활동이나 성공으로 표시하지 않는다.
