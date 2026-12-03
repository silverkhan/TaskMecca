package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/handoffjournal"
	"github.com/silverkhan/TaskMecca/internal/maintenance"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

func TestWorkflowHTTPReviewHistoryResumesAndInvalidates(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASK_MECCA_PREVIEW_MODE", "1")
	t.Setenv("TASK_MECCA_COLLECTION_SOURCE_PROJECT", "")
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		base := []string{"-C", project, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
		out, err := exec.Command("git", append(base, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write(filepath.Join(project, "task.go"), []byte("package fixture\n"))
	git("add", "task.go")
	git("commit", "-qm", "fixture")
	commit := git("rev-parse", "HEAD")
	reviews := filepath.Join(project, "reviews")
	git("worktree", "add", "--detach", "--no-checkout", reviews, commit)

	const task, raw, count = "Z-123", "# Z-123 Workflow fixture\n", 180
	data := filepath.Join(project, "_task_mecca", "data")
	decisions := filepath.Join(data, "contract_decisions", "events")
	write(filepath.Join(data, "backlog", "000123.Z-123.fixture.doing.md"), []byte(raw))
	now := time.Now().UTC().Truncate(time.Second)
	bind := func(task, path, native, attempt string) {
		t.Helper()
		stamp := now.Add(-time.Hour).Format(time.RFC3339Nano)
		bindingAt := stamp
		if attempt == "review179-run" {
			bindingAt = now.Add(-time.Second).Format(time.RFC3339Nano)
		}
		for _, event := range []runtimeobs.ExecutionEvent{
			{EventKind: "state", ObservedAt: stamp, TurnID: "turn-" + attempt, AttemptID: attempt, Provider: "codex",
				SessionID: native, RuntimeAgentID: native, State: runtimeobs.StateRunning, EvidenceSource: runtimeobs.EvidenceHook, ObservationQuality: runtimeobs.QualityObserved},
			{EventKind: "binding", ObservedAt: bindingAt, TurnID: "turn-" + attempt, AttemptID: attempt, TaskID: task, AgentPath: path,
				BindingEvidence: map[string]string{"assignment_id": "assignment-" + attempt}, BindingSource: "explicit",
				EvidenceSource: runtimeobs.EvidenceManualBinding, ObservationQuality: runtimeobs.QualityAuthoritative},
		} {
			if err := runtimeobs.AppendExecutionEvent(project, event); err != nil {
				t.Fatal(err)
			}
		}
	}
	const workerPath = "/root/controller/worker"
	bind(task, workerPath, "worker-native", "worker-run")
	writePriorTask := func(scope string) {
		t.Helper()
		write(filepath.Join(data, "backlog", "000080.A-80.fixture.todo.md"), []byte(
			"# A-80\n\n## 요건 정의서\n"+rolepolicy.Fence+
				fmt.Sprintf(`{"schema_version":1,"method":"worker","scope":[%q],"implementation_owner":{"agent_path":"/root/controller/prior-owner"}}`, scope)+
				"\n```\n\n## 실행 정보\n"))
	}
	writePriorTask("unrelated.md")
	bind("A-80", "/root/controller/prior-owner", "review179-native", "previous-implementation")

	body := []byte("Verdict: **accepted**\nReviewed commit " + commit + "\n")
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("review%03d", i)
		path, native, attempt := "/root/controller/"+name, name+"-native", name+"-run"
		bind(task, path, native, attempt)
		dir := filepath.Join(reviews, name)
		report := filepath.Join(dir, "REPORT.md")
		digest := workflowReviewHash(body)
		write(report, body)
		write(filepath.Join(dir, "REPORT.json"), []byte(fmt.Sprintf(
			`{"task_id":%q,"reviewer_attempt":%q,"reviewer_native":%q,"source_commit":%q,"verdict":"accepted","report_sha256":%q}`,
			task, attempt, native, commit, digest)))
		policy := rolepolicy.Policy{
			SchemaVersion: 1, Method: "worker", Workspace: project, Scope: []string{"task.go"},
			Implementation: rolepolicy.Owner{Role: "worker", AgentPath: workerPath, NativeID: "worker-native"},
			Operational:    rolepolicy.Owner{Role: "controller", AgentPath: "/root/controller"},
			Reviewer:       rolepolicy.Owner{Role: "worker", AgentPath: path, NativeID: native},
			Review:         &rolepolicy.Review{AttemptID: attempt, ReportFile: report, SourceWorkspace: project, ReportSHA256: digest},
		}
		at := now.Add(time.Duration(i-count-2) * time.Second)
		for _, suffix := range []string{"", "-duplicate"} {
			id := name + suffix
			event, err := json.Marshal(map[string]any{
				"event_id": id, "task_id": task, "kind": "worker_metadata", "actor": "/root/controller",
				"evidence": "Fixture publication " + id, "base_sha256": workflowReviewHash([]byte(rolepolicy.DecisionScopeRaw(raw))),
				"recorded_at": at, "worker_metadata": policy,
			})
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(decisions, id+".json"), event)
			at = at.Add(time.Millisecond)
		}
	}
	if err := maintenance.RegisterProject(project); err != nil {
		t.Fatal(err)
	}
	handler, err := Handler(project, "", "isolated workflow")
	if err != nil {
		t.Fatal(err)
	}
	get := func() *activity.WorkflowReviewProgress {
		t.Helper()
		reply := httptest.NewRecorder()
		query := url.Values{"task": {task}, "project": {project}}
		started := time.Now()
		handler.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/api/activity?"+query.Encode(), nil))
		var payload struct {
			Workflow activity.Workflow `json:"workflow"`
		}
		if err := json.Unmarshal(reply.Body.Bytes(), &payload); err != nil || reply.Code != http.StatusOK || payload.Workflow.ReviewProgress == nil {
			t.Fatalf("activity HTTP %d (%v): %s", reply.Code, err, reply.Body.Bytes())
		}
		got := payload.Workflow.ReviewProgress
		t.Logf("HTTP %d/%d incomplete=%v %v", len(got.Reviews), got.LinkedCount, got.RefreshIncomplete, time.Since(started))
		if got.LinkedCount != count {
			t.Fatalf("duplicate links altered episode count: %d", got.LinkedCount)
		}
		return got
	}
	expire := func() { time.Sleep(2050 * time.Millisecond) }
	first := get()
	if !first.RefreshIncomplete || len(first.Reviews) == 0 || len(first.Reviews) >= count {
		t.Fatalf("first read did not expose bounded progress: %d", len(first.Reviews))
	}
	expire()
	all := get()
	if all.RefreshIncomplete || len(all.Reviews) != count || all.Reviews[0].AttemptID != "review000-run" || all.Reviews[0].DecisionID != "review000" {
		t.Fatalf("separate GET did not reach all episodes and earliest alias: %d", len(all.Reviews))
	}

	// Reuse the actual handler's warm verification state at an earlier
	// instant. The final report link existed, but its task binding did not.
	historical := now.Add(-2 * time.Second)
	bindings, err := activity.ReadWorkflowExecutions(project, task, historical)
	if err != nil {
		t.Fatal(err)
	}
	workflowResponseCache.Lock()
	warm := workflowResponseCache.items[project+"\x00"+task].reviewChecks
	workflowResponseCache.Unlock()
	for _, checks := range []workflowReviewChecks{{}, warm} {
		earlier, _ := workflowReviewProgressFrom(project, task, raw, nil, bindings, nil, historical, all, checks, false)
		if earlier.LinkedCount != count || len(earlier.Reviews) != count-1 || earlier.LatestReviewed.AttemptID != "review178-run" {
			t.Fatalf("future binding leaked into a historical projection: %d", len(earlier.Reviews))
		}
	}
	latest := all.LatestReviewed
	if latest.AttemptID != "review179-run" || !latest.AvailableAt.Equal(now.Add(-time.Second)) ||
		!latest.ResultObservedAt.Before(latest.AvailableAt) {
		t.Fatalf("publication time and availability collapsed: %+v", latest)
	}

	write(filepath.Join(decisions, "broken.json"), []byte("{"))
	for i := 0; i < 6200; i++ {
		id := fmt.Sprintf("unrelated-%04d", i)
		write(filepath.Join(decisions, id+".json"), []byte(fmt.Sprintf(`{"event_id":%q,"task_id":"Q-234","kind":"supplement"}`, id)))
	}
	expire()
	if got := get(); !got.RefreshIncomplete || len(got.Reviews) != count {
		t.Fatalf("unrelated discovery erased verified history: %d", len(got.Reviews))
	}
	if got := get(); !got.RefreshIncomplete || len(got.Reviews) != count {
		t.Fatalf("immediate retry erased verified history: %d", len(got.Reviews))
	}

	companion := filepath.Join(reviews, "review178", "REPORT.json")
	original, err := os.ReadFile(companion)
	if err != nil {
		t.Fatal(err)
	}
	write(companion, []byte(strings.Replace(string(original), `"accepted"`, `"needs_changes"`, 1)))
	writePriorTask("task.go")
	changedDecisions := map[string][]byte{}
	for _, id := range []string{"review177", "review177-duplicate"} {
		file := filepath.Join(decisions, id+".json")
		record, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		changedDecisions[file] = record
		write(file, []byte(strings.Replace(string(record), `"report_sha256":"`, `"report_sha256":"f`, 1)))
	}
	expire()
	changed := get()
	if !changed.RefreshIncomplete || len(changed.Reviews) != count-3 || changed.LatestReviewed.AttemptID != "review176-run" {
		t.Fatalf("changed report, decision or overlapping source retained a verified result: %d", len(changed.Reviews))
	}
	write(companion, original)
	writePriorTask("unrelated.md")
	for file, record := range changedDecisions {
		write(file, record)
	}
	if err := os.Remove(filepath.Join(decisions, "broken.json")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		expire()
		restored := get()
		if !restored.RefreshIncomplete && len(restored.Reviews) == count {
			return
		}
	}
	t.Fatal("restored evidence did not reverify after discovery completed")
}

func TestWorkflowResponseCacheUsesRequestClockAndEvidenceAvailability(t *testing.T) {
	at := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	entry := workflowResponseEntry{at: at, value: activity.Workflow{
		ComputedAt: at,
		ReviewProgress: &activity.WorkflowReviewProgress{
			Reviews: []activity.WorkflowReviewResult{{AvailableAt: at}},
		},
	}}
	for _, tc := range []struct {
		label string
		now   time.Time
		want  bool
	}{
		{"earlier", at.Add(-time.Nanosecond), false},
		{"equal", at, true},
		{"later", at.Add(time.Second), true},
		{"expired", at.Add(2 * time.Second), false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if entry.eligibleAt(tc.now) != tc.want {
				t.Fatalf("availability at %s: wanted cache eligibility %v", tc.now, tc.want)
			}
		})
	}
	entry.value.ReviewProgress.Reviews[0].AvailableAt = at.Add(time.Nanosecond)
	if entry.eligibleAt(at) || !entry.eligibleAt(at.Add(time.Nanosecond)) {
		t.Fatal("response reused before its review became available")
	}
}

func TestWorkflowHandoffEarlierRequestRejectsLaterSnapshot(t *testing.T) {
	project := t.TempDir()
	later := time.Now().UTC()
	earlier := later.Add(-time.Second)
	t.Cleanup(func() {
		workflowHandoffCache.Lock()
		defer workflowHandoffCache.Unlock()
		delete(workflowHandoffCache.projects, project)
	})

	future := workflowHandoffCacheEntry{at: later, checkedAt: later, records: []handoffjournal.Record{{HandoffID: "future"}}}
	flight := make(chan struct{})
	workflowHandoffCache.Lock()
	workflowHandoffCache.flights[project] = flight
	workflowHandoffCache.Unlock()

	answer := make(chan workflowHandoffCacheEntry, 1)
	go func() {
		answer <- loadWorkflowHandoffs(project, earlier)
	}()
	workflowHandoffCache.Lock()
	workflowHandoffCache.projects[project] = future
	delete(workflowHandoffCache.flights, project)
	close(flight)
	workflowHandoffCache.Unlock()

	got := <-answer
	if !got.at.Equal(earlier) || len(got.records) != 0 {
		t.Fatalf("earlier request received future handoff evidence: %+v", got)
	}
	cached := loadWorkflowHandoffs(project, later)
	if !cached.at.Equal(later) || len(cached.records) != 1 {
		t.Fatalf("earlier request replaced the forward cache: %+v", cached)
	}
}

func TestWorkflowHandoffErrorFallbackRequiresEligibleSnapshot(t *testing.T) {
	project := t.TempDir()
	// A directory at the journal path makes a journal refresh fail.
	if err := os.MkdirAll(handoffjournal.JournalPath(project), 0700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	evidence := handoffjournal.Handoff{HandoffID: "cached"}
	workflowHandoffCache.Lock()
	workflowHandoffCache.projects[project] = workflowHandoffCacheEntry{
		at: at, checkedAt: at,
		ledger:  handoffjournal.Ledger{Handoffs: map[string]handoffjournal.Handoff{"cached": evidence}},
		records: []handoffjournal.Record{{HandoffID: "cached"}},
	}
	workflowHandoffCache.Unlock()
	t.Cleanup(func() {
		workflowHandoffCache.Lock()
		defer workflowHandoffCache.Unlock()
		delete(workflowHandoffCache.projects, project)
	})
	earlier := loadWorkflowHandoffs(project, at.Add(-time.Second))
	if earlier.err == nil || len(earlier.ledger.Handoffs) != 0 || len(earlier.records) != 0 {
		t.Fatalf("error fallback leaked future payload: %+v", earlier)
	}
	later := loadWorkflowHandoffs(project, at.Add(activityLifecycleTTL))
	if later.err == nil || len(later.ledger.Handoffs) != 1 || len(later.records) != 1 || !later.at.Equal(at) {
		t.Fatalf("eligible earlier payload was unavailable as error fallback: %+v", later)
	}
}
