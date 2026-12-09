package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/worklog"
)

func TestWorkerNotesRecoverRegistrationWithoutDuplicateAndProjectResult(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	project := t.TempDir()
	invoke := func(input string, args ...string) (int, []byte, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		code := runWorkCLI(append(args, "--project", project), strings.NewReader(input), &out, &stderr)
		return code, out.Bytes(), stderr.String()
	}
	post := func(id, kind, text string) []byte {
		t.Helper()
		code, out, errText := invoke("", "note", "--key", "request-1", "--event-id", id, "--kind", kind, "--text", text)
		if code != 0 {
			t.Fatalf("note returned %d: %s", code, errText)
		}
		return out
	}

	post("started", "start", "")
	post("finished", "finish", "tests passed")
	if code, _, _ := invoke("{}", "register"); code == 0 {
		t.Fatal("registration with no tasks succeeded")
	}
	manifest := `{"schema_version":1,"tasks":[{"key":"request-1","title":"Fix the message","kind":"simple","goal":"Correct the failed save message","acceptance_criteria":["test passes"],"constraints":"Retain existing behavior"}]}`
	for i := 0; i < 2; i++ {
		code, body, errText := invoke(manifest, "register", "--prefix", "A")
		var result batchResult
		if err := json.Unmarshal(body, &result); code != 0 || err != nil || result.Status != "success" || len(result.Tasks) != 1 ||
			result.Tasks[0].ID != "A-1" || result.Written != (i == 0) {
			t.Fatalf("register %d: %d %s %s (%v)", i, code, body, errText, err)
		}
	}
	if code, _, _ := invoke(strings.Replace(manifest, "test passes", "different result", 1), "register", "--prefix", "A"); code == 0 {
		t.Fatal("same key accepted conflicting manifest")
	}
	post("finished", "finish", "tests passed")
	if code, _, _ := invoke("", "note", "--key", "request-1", "--event-id", "finished", "--kind", "finish", "--text", "different"); code == 0 {
		t.Fatal("same event accepted conflicting body")
	}
	record, err := worklog.ForTask(project, "A-1")
	if err != nil || !record.OwnsLifecycle || len(record.Notes) != 2 {
		t.Fatalf("linked notes %+v: %v", record, err)
	}
	if code, _, errText := invoke("", "attach", "--task", "A-1", "--key", "another-key"); code == 0 {
		t.Fatalf("attach replaced existing link: %s", errText)
	}
	list, err := backlog.BacklogPage(project, "", 1, 20, []string{"done"}, nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	items, ok := list["items"].([]map[string]any)
	if !ok || len(items) != 1 || items[0]["business_state"] != "done" {
		t.Fatalf("done list did not include the Worker record: %+v", list)
	}

	task, err := backlog.TaskContent(project, filepath.Join(project, "_task_mecca", "data", "backlog"), "A-1")
	if err != nil || task["state"] != "done" || task["file_state"] != "todo" || task["work_record"] != true {
		t.Fatalf("projected task %+v: %v", task, err)
	}
}

func TestWorkerNotesAttachDoesNotReplaceExistingTaskState(t *testing.T) {
	project, input := batchFixture(t)
	code, body, problem := batchInvoke(t, "plan", "--project", project, "--input", input, "--request-id", "legacy-task", "--json")
	var plan batchPlan
	if err := json.Unmarshal(body, &plan); code != 0 || err != nil {
		t.Fatalf("plan %d: %s %v", code, problem, err)
	}
	code, _, problem = batchInvoke(t, "apply", "--project", project, "--input", input, "--request-id", "legacy-task", "--expect-plan", plan.PlanDigest, "--approve", "--json")
	if code != 0 {
		t.Fatalf("apply %d: %s", code, problem)
	}
	for i := 0; i < 2; i++ {
		if err := attachWork(project, plan.Tasks[0].ID, "notes-for-existing", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := worklog.Append(project, "notes-for-existing", worklog.Note{ID: "finished", Kind: "finish"}); err != nil {
		t.Fatal(err)
	}
	record, err := worklog.ForTask(project, plan.Tasks[0].ID)
	if err != nil || record.OwnsLifecycle || len(record.Notes) != 1 {
		t.Fatalf("existing task notes: %+v %v", record, err)
	}
	task, err := backlog.TaskContent(project, "", plan.Tasks[0].ID)
	if err != nil || task["state"] == "done" || task["work_record"] == true {
		t.Fatalf("attach changed managed state: %+v %v", task, err)
	}
}

func TestDirectRootRecordsKeepTwoSessionsAndTypesSeparate(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	project := t.TempDir()
	invoke := func(input string, args ...string) []byte {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := runWorkCLI(append(args, "--project", project), strings.NewReader(input), &out, &stderr); code != 0 {
			t.Fatalf("work %v: %s", args, stderr.String())
		}
		return out.Bytes()
	}
	for _, pair := range [][2]string{{"root-a", "native-a"}, {"root-b", "native-b"}} {
		key, session := pair[0], pair[1]
		invoke("", "note", "--key", key, "--event-id", "start", "--kind", "start", "--session", session)
		manifest := `{"schema_version":1,"tasks":[{"key":"` + key + `","title":"Direct work","kind":"simple","goal":"Record work","acceptance_criteria":["recorded"]}]}`
		if key == "root-b" {
			manifest = strings.Replace(manifest, `"acceptance_criteria"`, `"related":["B-1"],"acceptance_criteria"`, 1)
		}
		first := invoke(manifest, "register", "--session", session)
		second := invoke(manifest, "register", "--session", session)
		var old, replay batchResult
		if json.Unmarshal(first, &old) != nil || json.Unmarshal(second, &replay) != nil || old.Tasks[0].ID != replay.Tasks[0].ID || replay.Written {
			t.Fatalf("registration replay: %s / %s", first, second)
		}
		if key == "root-b" {
			content, err := backlog.TaskContent(project, "", old.Tasks[0].ID)
			if err != nil || !strings.Contains(content["raw_markdown"].(string), "- 연관: B-1") {
				t.Fatalf("related backlog ID not preserved: %+v %v", content, err)
			}
		}
		invoke("", "note", "--key", key, "--event-id", "research-start", "--kind", "phase-start", "--type", "research", "--span", "research", "--session", session)
		invoke("", "note", "--key", key, "--event-id", "research-end", "--kind", "phase-end", "--type", "research", "--span", "research", "--session", session)
		record, err := worklog.ForTask(project, old.Tasks[0].ID)
		if err != nil || record.Actor != "/root" || record.Session != session || len(record.Notes) != 3 || record.Notes[2].Type != "research" {
			t.Fatalf("unexpected link and notes: %+v %v", record, err)
		}
	}
	tasks, err := worklog.RootTasks(project)
	if err != nil || len(tasks) != 2 || tasks[0].Session != "native-a" || tasks[1].Session != "native-b" {
		t.Fatalf("unexpected work overview: %+v %v", tasks, err)
	}
	invoke("", "note", "--key", "root-a", "--event-id", "finish", "--kind", "finish", "--session", "native-a")
	tasks, err = worklog.RootTasks(project)
	if err != nil || len(tasks) != 1 || tasks[0].Session != "native-b" {
		t.Fatalf("finishing one Root affected another: %+v %v", tasks, err)
	}
}

func TestLegacyWorkRegistrationRetriesWithOriginalWorkerAuthor(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	project := t.TempDir()
	task := contractTask{Key: "legacy-worker", Title: "Legacy worker", Kind: "simple", Goal: "Preserve worker replay", AcceptanceCriteria: []string{"No duplicate registration"}, RegisteredBy: "/root/worker"}
	manifest := contractManifest{SchemaVersion: 1, Tasks: []contractTask{task}}
	original, err := registerWork(project, "B", "", manifest, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil || original.Status != "success" {
		t.Fatalf("legacy register %+v: %v", original, err)
	}
	manifest.Tasks[0].RegisteredBy = ""
	retry, err := registerWork(project, "B", "", manifest, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil || retry.Status != "success" || retry.Written || retry.Tasks[0].ID != original.Tasks[0].ID {
		t.Fatalf("legacy replay %+v: %v", retry, err)
	}
}

func TestLegacyCoordinationEntryLeavesHistoryReadsAvailable(t *testing.T) {
	for _, args := range [][]string{{"flow", "next"}, {"subcontroller", "decide"}, {"handoff", "PREPARE"}, {"orchestration", "configure"}} {
		if !usesLegacyCoordination(args) {
			t.Errorf("expected explicit legacy entry for %v", args)
		}
	}
	for _, args := range [][]string{{"work", "note"}, {"handoff", "show"}, {"handoff", "inspect"}, {"runtime", "query"}, {"orchestration", "status"}} {
		if usesLegacyCoordination(args) {
			t.Errorf("expected direct read or recording entry for %v", args)
		}
	}
}
