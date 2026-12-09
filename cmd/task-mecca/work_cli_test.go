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
		if err := attachWork(project, plan.Tasks[0].ID, "notes-for-existing"); err != nil {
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
