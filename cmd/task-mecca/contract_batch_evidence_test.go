package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type batchEvidenceFixture struct {
	plan     batchPlan
	manifest contractManifest
	apply    []string
	status   []string
}

func newBatchEvidenceFixture(t *testing.T, apply bool) batchEvidenceFixture {
	t.Helper()
	project, input := batchFixture(t)
	request := "registration-status-test"
	args := []string{"--project", project, "--input", input, "--request-id", request, "--json"}
	code, raw, msg := batchInvoke(t, append([]string{"plan"}, args...)...)
	var f batchEvidenceFixture
	if err := json.Unmarshal(raw, &f.plan); code != 0 || err != nil {
		t.Fatalf("plan: exit=%d %s %s (%v)", code, raw, msg, err)
	}
	if err := json.Unmarshal(batchEvidenceRead(t, input), &f.manifest); err != nil {
		t.Fatal(err)
	}
	f.apply = append(append([]string{"apply"}, args...), "--expect-plan", f.plan.PlanDigest, "--approve")
	f.status = []string{"status", "--project", project, "--request-id", request, "--json"}
	if apply {
		if got := invokeBatchEvidence(t, f.apply, 0); got.Status != "success" {
			t.Fatalf("initial apply: %+v", got)
		}
	}
	return f
}

func invokeBatchEvidence(t *testing.T, args []string, wantExit int) batchResult {
	t.Helper()
	code, raw, msg := batchInvoke(t, args...)
	var r batchResult
	if err := json.Unmarshal(raw, &r); code != wantExit || err != nil {
		t.Fatalf("exit=%d, want %d: %s %s (%v)", code, wantExit, raw, msg, err)
	}
	return r
}

func batchEvidenceRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func batchEvidenceWrite(t *testing.T, path, raw string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
}

func batchEvidenceRemove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func batchEvidenceSnapshot(t *testing.T, plan batchPlan) map[string]string {
	t.Helper()
	snapshot := map[string]string{}
	for _, root := range []string{
		plan.Folder,
		filepath.Join(plan.Project, "_task_mecca", "data", "lifecycle"),
		batchJournalPath(plan.Project, plan.RequestID),
		batchJournalPath(plan.Project, plan.RequestID) + ".items",
	} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if os.IsNotExist(err) && path == root {
				return nil
			}
			if err == nil && !entry.IsDir() {
				snapshot[path] = string(batchEvidenceRead(t, path))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return snapshot
}

func TestBatchCanonicalRegistrationFollowsOperationalChangesAndArchive(t *testing.T) {
	f := newBatchEvidenceFixture(t, true)
	item := f.plan.Tasks[0]
	raw := strings.NewReplacer(
		"- Agent: -", "- Agent: /root/controller/worker",
		"- 변경범위: -", "- 변경범위: CLI 구현",
		"- 연관: -", "- 연관: B-2",
		"- 목적: -", "- 목적: 등록 뒤 갱신한 요약",
		"- [ ] 입력은 유지한다", "- [x] 입력은 유지한다",
		"- RuntimeProvider: unknown", "- RuntimeProvider: codex",
		"- 메모: -", "- 메모: 운영 메모",
		"## 결과\n\n-", "## 핵심 결과\n\n완료 요약\n\n## 결과\n\n수행 내용",
		"## 검증\n\n-", "## 검증\n\n확인 결과",
	).Replace(string(batchEvidenceRead(t, item.Path)))
	batchEvidenceWrite(t, item.Path, raw)

	current := item.Path
	for _, step := range []struct{ state, location string }{
		{"todo", "active"}, {"doing", "active"}, {"hold", "active"}, {"done", "active"}, {"done", "archive"},
	} {
		path := strings.TrimSuffix(item.Path, ".todo.md") + "." + step.state + ".md"
		if step.location == "archive" {
			path = filepath.Join(f.plan.Folder, "archive", "2026-12", filepath.Base(path))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(current, path); err != nil {
			t.Fatal(err)
		}
		current = path
		before := batchEvidenceSnapshot(t, f.plan)
		for _, args := range [][]string{f.status, f.apply} {
			r := invokeBatchEvidence(t, args, 0)
			row := r.Tasks[0]
			if r.Status != "success" || row.File != path || row.State != step.state ||
				row.Location != step.location || !row.Registered || !row.LifecycleRecorded {
				t.Fatalf("%+v: result=%+v", step, r)
			}
		}
		if after := batchEvidenceSnapshot(t, f.plan); !reflect.DeepEqual(before, after) {
			t.Fatalf("%+v: lookup or retry changed registration evidence", step)
		}
	}
}

func TestBatchRegistrationRefusesDamagedEvidenceWithoutWriting(t *testing.T) {
	for _, tc := range []struct {
		name, problem string
		damage        func(*testing.T, batchPlan, batchTask, string)
	}{
		{"missing current item", "current canonical item is missing", func(t *testing.T, _ batchPlan, row batchTask, _ string) {
			batchEvidenceRemove(t, row.Path)
		}},
		{"missing lifecycle", "registration lifecycle event is missing", func(t *testing.T, _ batchPlan, _ batchTask, event string) {
			batchEvidenceRemove(t, filepath.Dir(event))
		}},
		{"missing file and lifecycle", "current canonical item is missing", func(t *testing.T, _ batchPlan, row batchTask, event string) {
			batchEvidenceRemove(t, row.Path)
			batchEvidenceRemove(t, filepath.Dir(event))
		}},
		{"incomplete lifecycle", "incomplete_event", func(t *testing.T, _ batchPlan, _ batchTask, event string) {
			batchEvidenceRemove(t, event)
		}},
		{"wrong lifecycle request", "wrong or duplicate registration event", func(t *testing.T, _ batchPlan, _ batchTask, event string) {
			batchEvidenceWrite(t, event, strings.Replace(string(batchEvidenceRead(t, event)), "cli-batch:registration-status-test", "cli-batch:other-request", 1))
		}},
		{"wrong lifecycle attempt", "disagrees with its original write intent", func(t *testing.T, _ batchPlan, _ batchTask, event string) {
			raw := strings.TrimSpace(string(batchEvidenceRead(t, event)))
			batchEvidenceWrite(t, event, strings.TrimSuffix(raw, "}")+`,"attempt_id":"different-attempt"}`)
		}},
		{"duplicate registration event", "wrong or duplicate registration event", func(t *testing.T, _ batchPlan, row batchTask, event string) {
			raw := strings.Replace(string(batchEvidenceRead(t, event)), row.EventID, "duplicate-event", 1)
			batchEvidenceWrite(t, filepath.Join(filepath.Dir(filepath.Dir(event)), "duplicate-event", "event.json"), raw)
		}},
		{"changed external key", "different ID or external key", func(t *testing.T, _ batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, row.Path, strings.Replace(string(batchEvidenceRead(t, row.Path)), "- 외부키: "+row.Key, "- 외부키: other-task", 1))
		}},
		{"changed contract", "contract or source differs", func(t *testing.T, _ batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, row.Path, strings.Replace(string(batchEvidenceRead(t, row.Path)), "값을 검증한다", "요구사항을 바꾼다", 1))
		}},
		{"changed source quotation", "contract or source differs", func(t *testing.T, _ batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, row.Path, strings.Replace(string(batchEvidenceRead(t, row.Path)), "> 첫 줄", "> 변조한 원천", 1))
		}},
		{"malformed document", "malformed registration document", func(t *testing.T, _ batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, row.Path, strings.Replace(string(batchEvidenceRead(t, row.Path)), "# "+row.ID+" ", "# B-99 ", 1))
		}},
		{"malformed filename", "malformed backlog candidate", func(t *testing.T, _ batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, strings.Replace(row.Path, ".todo.md", ".bad.md", 1), string(batchEvidenceRead(t, row.Path)))
		}},
		{"duplicate ID in archive", "duplicate backlog candidates", func(t *testing.T, plan batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, filepath.Join(plan.Folder, "archive", "2026-12", filepath.Base(row.Path)), string(batchEvidenceRead(t, row.Path)))
		}},
		{"duplicate external key under a different ID", "duplicate backlog candidates", func(t *testing.T, plan batchPlan, row batchTask, _ string) {
			batchEvidenceWrite(t, filepath.Join(plan.Folder, "000099.B-99.alternate.todo.md"), string(batchEvidenceRead(t, row.Path)))
		}},
		{"missing write intent", "registration write intent is missing", func(t *testing.T, plan batchPlan, row batchTask, _ string) {
			batchEvidenceRemove(t, batchIntentPath(plan, row))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newBatchEvidenceFixture(t, true)
			row := f.plan.Tasks[0]
			event := filepath.Join(f.plan.Project, "_task_mecca", "data", "lifecycle", "events", row.EventID, "event.json")
			tc.damage(t, f.plan, row, event)
			before := batchEvidenceSnapshot(t, f.plan)
			for _, test := range []struct {
				args []string
				exit int
			}{{f.status, 0}, {f.apply, 3}} {
				r := invokeBatchEvidence(t, test.args, test.exit)
				if r.Status == "success" || !strings.Contains(r.Tasks[0].Error, tc.problem) || r.NextAction != batchReconcileAction {
					t.Fatalf("damaged evidence was not diagnosed: %+v", r)
				}
			}
			if after := batchEvidenceSnapshot(t, f.plan); !reflect.DeepEqual(before, after) {
				t.Fatal("damaged registration evidence was modified")
			}
		})
	}
}

func TestBatchRegistrationResumesOnlyUnstartedItems(t *testing.T) {
	f := newBatchEvidenceFixture(t, false)
	plan := f.plan
	if err := os.MkdirAll(plan.Folder, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeBatchPlan(batchJournalPath(plan.Project, plan.RequestID), plan); err != nil {
		t.Fatal(err)
	}
	item := plan.Tasks[0]
	document := originalBatchDocument(&f.manifest, item, 0)
	if err := registerPendingBatchItem(plan, item, batchRegistrationFact(item, plan.RequestID, nil, nil), document); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(plan.Folder, "archive", "2026-12", strings.Replace(filepath.Base(item.Path), ".todo.md", ".done.md", 1))
	batchEvidenceWrite(t, archive, string(document))
	batchEvidenceRemove(t, item.Path)
	before := batchEvidenceSnapshot(t, plan)
	r := invokeBatchEvidence(t, f.status, 0)
	if r.Status != "partial" || r.NextAction != batchRetryAction || !r.Tasks[0].Registered ||
		r.Tasks[1].Registered || r.Tasks[1].LifecycleRecorded {
		t.Fatalf("unexpected interrupted batch status: %+v", r)
	}
	if after := batchEvidenceSnapshot(t, plan); !reflect.DeepEqual(before, after) {
		t.Fatal("status modified an interrupted batch")
	}
	event := filepath.Join(plan.Project, "_task_mecca", "data", "lifecycle", "events", item.EventID, "event.json")
	batchEvidenceRemove(t, filepath.Dir(event))
	r = invokeBatchEvidence(t, f.apply, 3)
	if r.NextAction != batchReconcileAction || !strings.Contains(r.Tasks[0].Error, "registration lifecycle event is missing") {
		t.Fatalf("retry bypassed missing registration evidence: %+v", r)
	}
	if _, err := os.Stat(plan.Tasks[1].Path); !os.IsNotExist(err) {
		t.Fatalf("retry wrote the unstarted item while another registration needed reconciliation: %v", err)
	}
	batchEvidenceWrite(t, event, before[event])
	r = invokeBatchEvidence(t, f.apply, 0)
	if r.Status != "success" || r.Tasks[0].File != archive || r.Tasks[1].File != plan.Tasks[1].Path {
		t.Fatalf("retry did not resume only the unstarted item: %+v", r)
	}
	after := batchEvidenceSnapshot(t, plan)
	for path, raw := range before {
		if after[path] != raw {
			t.Fatalf("retry changed prior registration evidence: %s", path)
		}
	}
	if _, exists := after[item.Path]; exists {
		t.Fatal("retry resurrected the original todo document")
	}
}

func TestBatchLegacyRegistrationUsesOnlyVerifiedOriginalEvidence(t *testing.T) {
	f := newBatchEvidenceFixture(t, true)
	plan := f.plan
	journal := batchJournalPath(plan.Project, plan.RequestID)
	for i := range plan.Tasks {
		plan.Tasks[i].RegistrationSHA256 = ""
	}
	plan.PlanDigest = batchPlanDigest(plan)
	f.apply[len(f.apply)-2] = plan.PlanDigest
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	batchEvidenceWrite(t, journal, string(raw))
	batchEvidenceRemove(t, journal+".items")

	item := plan.Tasks[0]
	archive := filepath.Join(plan.Folder, "archive", "2026-12", strings.Replace(filepath.Base(item.Path), ".todo.md", ".done.md", 1))
	doc := string(batchEvidenceRead(t, item.Path))
	batchEvidenceWrite(t, archive, doc)
	batchEvidenceRemove(t, item.Path)
	r := invokeBatchEvidence(t, f.status, 0)
	if r.Status != "success" || r.Tasks[0].File != archive {
		t.Fatalf("unchanged legacy archive: %+v", r)
	}
	batchEvidenceWrite(t, archive, strings.Replace(doc, "- [ ] 입력은 유지한다", "- [x] 입력은 유지한다", 1))
	r = invokeBatchEvidence(t, f.status, 0)
	if r.Status != "unknown" || !strings.Contains(r.Tasks[0].Error, "no verified original registration baseline") {
		t.Fatalf("unproven legacy registration: %+v", r)
	}
	manifestPath := filepath.Join(plan.Project, "_task_mecca", "data", "registration-evidence", plan.RequestID, "manifest.json")
	batchEvidenceWrite(t, manifestPath, string(batchEvidenceRead(t, f.apply[4])))
	before := batchEvidenceSnapshot(t, plan)
	for _, args := range [][]string{f.status, f.apply} {
		r = invokeBatchEvidence(t, args, 0)
		if r.Status != "success" || r.Tasks[0].File != archive || !r.Tasks[0].LifecycleRecorded {
			t.Fatalf("verified legacy archive: %+v", r)
		}
	}
	if after := batchEvidenceSnapshot(t, plan); !reflect.DeepEqual(before, after) {
		t.Fatal("legacy retry modified registration evidence")
	}
	batchEvidenceWrite(t, manifestPath, string(batchEvidenceRead(t, manifestPath))+" ")
	r = invokeBatchEvidence(t, f.status, 0)
	if r.Status != "unknown" {
		t.Fatalf("retained legacy manifest drift was accepted: %+v", r)
	}
}
