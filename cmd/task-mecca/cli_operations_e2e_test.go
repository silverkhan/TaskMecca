package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/handoff"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

func qaContract(t *testing.T,args ...string)(int,[]byte,string){
	t.Helper()
	var stdout,stderr bytes.Buffer
	code:=runContractCLI(args,&stdout,&stderr)
	return code,stdout.Bytes(),stderr.String()
}

func TestAgentOperationalE2E_RegistrationApprovalAndProtection(t *testing.T){
	t.Setenv("TASK_MECCA_HOME",t.TempDir())
	project:=t.TempDir()
	if err:=os.MkdirAll(filepath.Join(project,"_task_mecca"),0755);err!=nil{t.Fatal(err)}
	if _,err:=backlog.TagDefine(project,"area:cli-qa-fixture","Fixture backend scope","");err!=nil{t.Fatal(err)}
	tasks:=[]contractTask{}
	for i:=1;i<=6;i++{
		key:=fmt.Sprintf("linear:QA-%d",i)
		item:=contractTask{
			Key:key,Title:fmt.Sprintf("검증 작업 %d",i),Kind:"defined",
			Goal:fmt.Sprintf("원본 요구사항 %d를 보존한다",i),
			AcceptanceCriteria:[]string{"등록 ID·출처·선행관계를 검증한다","등록 이력을 추적한다"},
			SourceURL:fmt.Sprintf("https://linear.app/aiden7/issue/QA-%d",i),
			SourceLabel:fmt.Sprintf("QA-%d",i),
			SourceText:fmt.Sprintf("# 원본 QA-%d\n요건 전문 변경 금지",i),
			Tags:[]string{"area:cli-qa-fixture"},
		}
		if i>1{item.DependsOn=[]string{fmt.Sprintf("linear:QA-%d",i-1)}}
		tasks=append(tasks,item)
	}
	manifest:=contractManifest{SchemaVersion:1,Tasks:tasks}
	manifestBytes,err:=json.Marshal(manifest)
	if err!=nil{t.Fatal(err)}
	input:=filepath.Join(t.TempDir(),"manifest.json")
	if err:=os.WriteFile(input,manifestBytes,0600);err!=nil{t.Fatal(err)}
	common:=[]string{"--project",project,"--input",input,"--request-id","qa-six-item-batch","--json"}
	code,_,stderr:=qaContract(t,"validate","--input",input,"--json")
	if code!=0{t.Fatalf("manifest validation failed: %s",stderr)}
	code,preview,stderr:=qaContract(t,"preview","--input",input,"--json")
	if code!=0{t.Fatalf("preview failed: %s",stderr)}
	var previewResult contractResult
	if err:=json.Unmarshal(preview,&previewResult);err!=nil{t.Fatal(err)}
	if len(previewResult.Documents)!=6||previewResult.Written{t.Fatalf("preview unexpectedly wrote or dropped tasks: %+v",previewResult)}
	code,raw,stderr:=qaContract(t,append([]string{"plan"},common...)...)
	if code!=0{t.Fatalf("plan failed: %s",stderr)}
	var plan batchPlan
	if err:=json.Unmarshal(raw,&plan);err!=nil{t.Fatal(err)}
	if len(plan.Tasks)!=6||plan.Tasks[0].ID!="B-1"||plan.Tasks[5].ID!="B-6"{t.Fatalf("ID mapping unexpected: %+v",plan)}
	if _,err:=os.Stat(batchJournalPath(project,plan.RequestID));!os.IsNotExist(err){t.Fatal("read-only plan wrote journal")}
	apply:=append(append([]string{"apply"},common...),"--expect-plan",plan.PlanDigest,"--approve")
	code,raw,stderr=qaContract(t,apply...)
	if code!=0{t.Fatalf("batch apply failed: %s %s",stderr,string(raw))}
	var batch batchResult
	if err:=json.Unmarshal(raw,&batch);err!=nil{t.Fatal(err)}
	if batch.Status!="success"||len(batch.Tasks)!=6{t.Fatalf("registration incomplete: %+v",batch)}
	code,raw,stderr=qaContract(t,apply...)
	if code!=0{t.Fatalf("same request id retry failed: %s",stderr)}
	records,err:=backlog.Catalog(project,"")
	if err!=nil||len(records)!=6{t.Fatalf("catalog failed: %v %d",err,len(records))}
	events,err:=backlog.ReadLifecycleTransitions(project)
	if err!=nil||len(events.Events)!=6{t.Fatalf("duplicate or missing registration events: %v %d",err,len(events.Events))}
	for i,record:=range records{
		for _,section:=range []string{"### 목표","### 수용 기준","## 원천 전문 (변경 금지)","area:cli-qa-fixture"}{
			if !strings.Contains(record.RawMarkdown,section){t.Fatalf("task %d missing %s",i,section)}
		}
		if i>0 && !strings.Contains(record.RawMarkdown,fmt.Sprintf("- 선행: B-%d",i)){t.Fatalf("missing dependency on task %d",i)}
	}
	// Registration and runtime authorization are separate; no grant is inferred.
	status,err:=projectContractDecision(project,"B-1")
	if err!=nil||status.ExecutionAuthorized{t.Fatalf("registration must not approve execution: %+v %v",status,err)}
	code,_,_ = decisionInvoke(t,"record","--project",project,"--task","B-1","--event-id","qa-user-approval","--kind","execution_approved","--actor","/root","--evidence","test-confirmation","--json")
	if code==0{t.Fatal("decision recorded without explicit user-confirmed attestation")}
	code,approved,stderr:=decisionInvoke(t,"record","--project",project,"--task","B-1","--event-id","qa-user-approval","--kind","execution_approved","--actor","/root","--evidence","test-confirmation","--user-confirmed","--json")
	if code!=0||!approved.ExecutionAuthorized{t.Fatalf("explicit approval not projected: %d %+v %s",code,approved,stderr)}
	// Protected baseline after registration is an explicit checked snapshot,
	// not a claim that Runtime/Web or any external files were verified.
	protectedBefore,err:=captureProjectProtection(project)
	if err!=nil{t.Fatal(err)}
	if len(protectedBefore.Items)<7{t.Fatalf("expected tasks, lifecycle/tags in protected scope, got %d",len(protectedBefore.Items))}
	protectedAfter,err:=captureProjectProtection(project)
	if err!=nil{t.Fatal(err)}
	proof:=verifyProtection(protectedBefore,protectedAfter)
	if !proof.Checked||proof.Status!="verified"||len(proof.Changed)>0{t.Fatalf("protected files not verified: %+v",proof)}
}

func TestAgentOperationalE2E_ReadOnlyRuntimeCommands(t *testing.T){
	project:=t.TempDir()
	if err:=os.MkdirAll(filepath.Join(project,"_task_mecca"),0755);err!=nil{t.Fatal(err)}
	var queryOut,queryErr bytes.Buffer
	code:=runRuntimeQueryCLI([]string{"--project",project,"--agent-id","missing-id","--limit","2","--json"},&queryOut,&queryErr)
	if code!=0{t.Fatalf("empty runtime query must remain a valid no-observation: %s",queryErr.String())}
	var reply runtimeQueryResponse
	if err:=json.Unmarshal(queryOut.Bytes(),&reply);err!=nil||reply.Status!="not_found"||reply.Count!=0{t.Fatalf("empty runtime interpreted as current run: %+v %v",reply,err)}
	var diagOut,diagErr bytes.Buffer
	code=runRuntimeDiagnoseCLI([]string{"--project",project,"--provider","codex","--agent-id","missing-id","--json"},&diagOut,&diagErr)
	if code!=0{t.Fatalf("read-only diagnosis failed: %s",diagErr.String())}
	var report runtimeDiagnostic
	if err:=json.Unmarshal(diagOut.Bytes(),&report);err!=nil{t.Fatal(err)}
	if report.NativeOperationAttempted||report.ReconciliationPerformed||len(report.Attempts)!=0{t.Fatalf("diagnostic fabricated runtime execution: %+v",report)}
}

func TestAgentOperationalE2E_ContractFieldReplays(t *testing.T) {
	for _, kinds := range [][]string{{"simple"}, {"defined"}, {"simple", "defined"}} {
		t.Run(strings.Join(kinds, "-"), func(t *testing.T) {
			t.Setenv("TASK_MECCA_HOME", t.TempDir())
			project := t.TempDir()
			if err := os.Mkdir(filepath.Join(project, "_task_mecca"), 0755); err != nil {
				t.Fatal(err)
			}
			manifest := contractManifest{SchemaVersion: 1}
			for _, kind := range kinds {
				task := contractTask{
					Key: "fixture:" + kind, Title: "계약 " + kind + " - 상태·결과: 등록 전 검토", Kind: kind,
					Goal: "목표 🎯\n\n- 다음 줄", AcceptanceCriteria: []string{"첫 기준", "**두 번째**"},
					Background: "배경", Requirements: "요구사항\n> 예시", Constraints: "원본 보존\n- 덮어쓰기 금지",
					SourceLabel: "출처", SourceURL: "https://example.com/fixture",
					SourceText: "# 제목\r\n## 섹션\n- 목록\n> 기존 인용\n\n끝 🚀\n",
					Summary:    "요약 - 상태·결과: 등록 전 검토", RegisteredBy: "등록자",
					RolePolicy: &rolepolicy.Policy{SchemaVersion: 1},
				}
				manifest.Tasks = append(manifest.Tasks, task)
			}
			if len(kinds) == 2 {
				manifest.Tasks[1].DependsOn = []string{manifest.Tasks[0].Key}
			}
			raw, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.WriteFile(input, raw, 0600); err != nil {
				t.Fatal(err)
			}
			invoke := func(action string, args ...string) []byte {
				t.Helper()
				code, out, stderr := qaContract(t, append([]string{action}, args...)...)
				if code != 0 {
					t.Fatalf("%s failed (%d): %s %s", action, code, out, stderr)
				}
				return out
			}
			invoke("validate", "--input", input, "--json")
			var preview contractResult
			if err := json.Unmarshal(invoke("preview", "--input", input, "--json"), &preview); err != nil ||
				len(preview.Documents) != len(kinds) || preview.Written {
				t.Fatalf("preview: %+v %v", preview, err)
			}
			code, _, message := qaContract(t, "preview", "--input", input, "--approve", "--json")
			if code != 2 || !strings.Contains(message, "flag provided but not defined") {
				t.Fatalf("unsupported flag classified incorrectly: %d %s", code, message)
			}
			common := []string{"--project", project, "--input", input, "--request-id", "field-preservation", "--json"}
			var plan batchPlan
			if err := json.Unmarshal(invoke("plan", common...), &plan); err != nil || len(plan.Tasks) != len(kinds) || plan.Written {
				t.Fatalf("plan: %+v %v", plan, err)
			}
			applyArgs := append(append([]string{}, common...), "--expect-plan", plan.PlanDigest, "--approve")
			var first batchResult
			if err := json.Unmarshal(invoke("apply", applyArgs...), &first); err != nil || !first.Written ||
				len(first.Tasks) != len(kinds) {
				t.Fatalf("first apply: %+v %v", first, err)
			}
			snapshot := func(path string) []byte {
				t.Helper()
				body, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return body
			}
			documents := make([][]byte, len(kinds))
			for i, task := range manifest.Tasks {
				planned, registered := plan.Tasks[i], first.Tasks[i]
				documents[i] = snapshot(registered.File)
				canonical := string(documents[i])
				for _, field := range []string{
					"### 목표\n\n" + task.Goal, "### 배경 및 문제\n\n" + task.Background,
					"### 요구사항\n\n" + task.Requirements, "### 제약 및 보존 조건\n\n" + task.Constraints,
					"- [ ] 첫 기준\n- [ ] **두 번째**", "> # 제목\r\n> ## 섹션\n> - 목록\n> > 기존 인용\n> \n> 끝 🚀\n> \n",
					"- 목적: " + task.Summary, "- 등록자: " + task.RegisteredBy,
					"- 출처: [출처](<https://example.com/fixture>)",
				} {
					if !strings.Contains(preview.Documents[i].Markdown, field) || !strings.Contains(canonical, field) {
						t.Fatalf("%s field omitted or changed: %q", task.Kind, field)
					}
				}
				if !strings.HasPrefix(canonical, "# "+planned.ID+" "+task.Title+"\n") ||
					!strings.Contains(canonical, "- 외부키: "+task.Key+"\n") ||
					preview.Documents[i].SourceSHA256 != contractSourceDigest(task.SourceText) ||
					planned.SourceSHA256 != preview.Documents[i].SourceSHA256 ||
					planned.ContentSHA256 != hashBatchBytes(documents[i]) {
					t.Fatalf("%s registration identity or digest differs", task.Kind)
				}
				policy, err := rolepolicy.Parse(canonical)
				if err != nil || policy == nil || policy.SchemaVersion != 1 {
					t.Fatalf("%s role policy lost: %+v %v", task.Kind, policy, err)
				}
			}
			if len(kinds) == 2 && (!strings.Contains(preview.Documents[1].Markdown, "미연결 외부 키 [fixture:simple]") ||
				!strings.Contains(string(documents[1]), "- 선행: "+plan.Tasks[0].ID+"\n")) {
				t.Fatal("dependency did not resolve from external key to planned ID")
			}
			before, err := backlog.ReadLifecycleTransitions(project)
			if err != nil || len(before.Events) != len(kinds) {
				t.Fatalf("initial lifecycle: %+v %v", before, err)
			}
			for i, planned := range plan.Tasks {
				if before.Events[i].EventID != planned.EventID {
					t.Fatalf("lifecycle ID differs from plan for %s", planned.ID)
				}
			}
			id := first.Tasks[0].ID
			status, err := projectContractDecision(project, id)
			if err != nil || status.ExecutionAuthorized {
				t.Fatalf("registration granted approval: %+v %v", status, err)
			}
			code, approved, stderr := decisionInvoke(t, "record", "--project", project, "--task", id,
				"--event-id", "field-approval", "--kind", "execution_approved", "--actor", "/root",
				"--evidence", "fixture approval", "--user-confirmed", "--json")
			if code != 0 || !approved.ExecutionAuthorized {
				t.Fatalf("fixture approval failed: %d %+v %s", code, approved, stderr)
			}
			beforeApproval, err := projectContractDecision(project, id)
			if err != nil || !beforeApproval.ExecutionAuthorized {
				t.Fatalf("fixture approval readback: %v", err)
			}
			journal := snapshot(batchJournalPath(project, plan.RequestID))
			approval := snapshot(decisionPath(project, "field-approval"))
			var replay batchResult
			if err := json.Unmarshal(invoke("apply", applyArgs...), &replay); err != nil || replay.Written ||
				replay.PlanDigest != plan.PlanDigest || len(replay.Tasks) != len(first.Tasks) {
				t.Fatalf("replay: %+v %v", replay, err)
			}
			for i, row := range replay.Tasks {
				if row.ID != first.Tasks[i].ID || !row.Registered || !row.LifecycleRecorded ||
					!bytes.Equal(documents[i], snapshot(row.File)) {
					t.Fatalf("replay changed registration for %+v", row)
				}
			}
			after, err := backlog.ReadLifecycleTransitions(project)
			if err != nil || !reflect.DeepEqual(before.Events, after.Events) ||
				!bytes.Equal(journal, snapshot(batchJournalPath(project, plan.RequestID))) {
				t.Fatalf("replay changed lifecycle or plan journal: %v", err)
			}
			status, err = projectContractDecision(project, id)
			if err != nil || !status.ExecutionAuthorized || status.ApprovalEventID != beforeApproval.ApprovalEventID ||
				status.EffectiveSHA256 != beforeApproval.EffectiveSHA256 ||
				!reflect.DeepEqual(beforeApproval.Events, status.Events) ||
				!bytes.Equal(approval, snapshot(decisionPath(project, "field-approval"))) {
				t.Fatalf("replay changed approval: %+v %v", status, err)
			}
		})
	}
}

func TestAgentOperationalE2E_DispatchReceiptIsAppendOnly(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	project := t.TempDir()
	folder := filepath.Join(project, "_task_mecca", "data", "backlog")
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "000001.A-1.item-test.todo.md"), []byte(
		"# A-1 Fixture\n\n## 작업 정의\n\n### 목표\n\nFixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(-time.Minute)
	for _, event := range []runtimeobs.ExecutionEvent{
		{EventKind: "state", ObservedAt: now.Format(time.RFC3339Nano), AttemptID: "fixture-controller",
			Provider: "codex", SessionID: "fixture-session", RuntimeAgentID: "fixture-agent", State: runtimeobs.StateRunning,
			EvidenceSource: runtimeobs.EvidenceHook, ObservationQuality: runtimeobs.QualityObserved},
		{EventKind: "binding", ObservedAt: now.Add(time.Second).Format(time.RFC3339Nano), AttemptID: "fixture-controller",
			TaskID: "A-1", AgentPath: "/root/controller", BindingSource: "fixture",
			EvidenceSource: runtimeobs.EvidenceManualBinding, ObservationQuality: runtimeobs.QualityAuthoritative},
	} {
		if err := runtimeobs.AppendExecutionEvent(project, event); err != nil {
			t.Fatal(err)
		}
	}
	prepared, err := handoff.Prepare(handoff.PrepareRequest{
		Project: project, TaskID: "A-1", EventType: handoff.EventRegistrationReady, SourceAgentPath: "/root/registrar",
		TargetAgentPath: "/root/controller", TargetAttemptID: "fixture-controller", ExecutionAuthorized: true,
	}, now.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	mark := func(evidence string) (int, string) {
		var out, stderr bytes.Buffer
		code := handoff.RunCLI([]string{
			"mark", prepared.HandoffID, "--project", project, "--step", "dispatch", "--result", "ok",
			"--evidence", evidence, "--json",
		}, &out, &stderr)
		return code, out.String() + stderr.String()
	}
	if code, output := mark("fixture delivery"); code != 0 {
		t.Fatalf("initial dispatch: %d %s", code, output)
	}
	before, found, err := handoff.Inspect(project, prepared.HandoffID, time.Now().UTC())
	if !found || err != nil {
		t.Fatalf("inspect first dispatch: %v", err)
	}
	code, output := mark("fixture delivery")
	var duplicate struct {
		Duplicate bool
	}
	if err := json.Unmarshal([]byte(output), &duplicate); code != 0 || err != nil || !duplicate.Duplicate {
		t.Fatalf("same receipt should be idempotent: %d %s", code, output)
	}
	if code, output := mark("different fixture delivery"); code == 0 ||
		!strings.Contains(output, "step dispatch already recorded as ok") {
		t.Fatalf("conflicting receipt should be rejected: %d %s", code, output)
	}
	after, found, err := handoff.Inspect(project, prepared.HandoffID, time.Now().UTC())
	if !found || err != nil || !reflect.DeepEqual(before.Steps, after.Steps) {
		t.Fatalf("dispatch receipt changed: %v", err)
	}
}

func TestAgentOperationalE2E_LegacyPlanEvidence(t *testing.T) {
	for _, scenario := range []struct {
		name           string
		alreadyApplied bool
		headingField   string
	}{
		{name: "pending"},
		{name: "applied", alreadyApplied: true},
		{name: "applied with heading in summary", alreadyApplied: true, headingField: "summary"},
		{name: "applied with heading in registrant", alreadyApplied: true, headingField: "registered_by"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Setenv("TASK_MECCA_HOME", t.TempDir())
			project := t.TempDir()
			if err := os.Mkdir(filepath.Join(project, "_task_mecca"), 0755); err != nil {
				t.Fatal(err)
			}
			task := contractTask{
				Key: "fixture:legacy", Title: "과거 계약", Kind: "simple", Goal: "목표",
				AcceptanceCriteria: []string{"보존"}, Constraints: "예전 정본에서는 누락",
			}
			const headingValue = "기존 값\n\n### 보존된 제목\n"
			switch scenario.headingField {
			case "summary":
				task.Kind = "defined"
				task.Summary = headingValue
			case "registered_by":
				task.Kind = "defined"
				task.RegisteredBy = headingValue
			}
			manifest := contractManifest{SchemaVersion: 1, Tasks: []contractTask{task}}
			raw, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.WriteFile(input, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if scenario.headingField != "" {
				code, primary, diagnostic := qaContract(t, "plan", "--project", project, "--input", input, "--request-id", "fresh", "--json")
				var validation contractResult
				decodeErr := json.Unmarshal(primary, &validation)
				if code != 2 || decodeErr != nil || len(validation.Findings) != 1 ||
					validation.Findings[0].Code != "HEADING_COLLISION" ||
					validation.Findings[0].Path != "tasks[0]."+scenario.headingField {
					t.Fatalf("new registration must enforce current heading rules: code=%d result=%+v %v %s", code, validation, decodeErr, diagnostic)
				}
			}

			const request = "fixture-legacy"
			plan, err := makeContractBatchPlan(project, "B", request, manifest, hashBatchBytes(raw))
			if err != nil {
				t.Fatal(err)
			}
			item := &plan.Tasks[0]
			legacy := renderLegacyRegisteredContract(task, item.ID, item.DependsOn)
			item.ContentSHA256 = hashBatchBytes([]byte(legacy))
			item.RegistrationSHA256, err = batchRegistrationDigest(legacy, item.ID, task.Key)
			if err != nil {
				t.Fatal(err)
			}
			plan.PlanDigest = batchPlanDigest(plan)
			if err := writeBatchPlan(batchJournalPath(project, request), plan); err != nil {
				t.Fatal(err)
			}
			if scenario.alreadyApplied {
				if err := os.MkdirAll(plan.Folder, 0755); err != nil {
					t.Fatal(err)
				}
				if err := registerPendingBatchItem(plan, *item, batchRegistrationFact(*item, request, nil, nil), []byte(legacy)); err != nil {
					t.Fatal(err)
				}
			}
			code, primary, diagnostic := qaContract(t, "apply", "--project", project, "--input", input, "--request-id",
				request, "--expect-plan", plan.PlanDigest, "--approve", "--json")
			var result batchResult
			if err := json.Unmarshal(primary, &result); err != nil || result.Written || len(result.Tasks) != 1 {
				t.Fatalf("replay: code=%d result=%+v err=%v %s", code, result, err, diagnostic)
			}

			actual, readErr := os.ReadFile(item.Path)
			if scenario.alreadyApplied {
				if code != 0 || result.Status != "success" || !result.Tasks[0].LifecycleRecorded ||
					readErr != nil || string(actual) != legacy {
					t.Fatal("legacy registered evidence was rejected or rewritten")
				}
			} else if code != 3 || result.Status != "unknown" || !os.IsNotExist(readErr) {
				t.Fatal("pending legacy plan should reconcile without writing known-lossy bytes")
			}
		})
	}
}
