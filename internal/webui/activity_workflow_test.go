package webui

import (
	"bufio"
	stdcontext "context"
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
	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
	"github.com/silverkhan/TaskMecca/internal/worklog"
)

func TestActivityWorkflowHTTPPreservesFullAxisMissingMetricsAndReadOnlyProjection(t *testing.T) {
	project := t.TempDir()
	registerWebFixture(t, project)
	start := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	for i, kind := range []string{"registered", "started", "completed"} {
		_, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{EventID: kind, TaskID: "B-1", Kind: kind, Actor: "/root/controller/pairi", EvidenceSource: "worker_report", OccurredAt: start.Add(time.Duration(i) * 30 * time.Minute).Format(time.RFC3339Nano)}, start)
		if err != nil {
			t.Fatal(err)
		}
	}
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/activity?"+url.Values{"project": {project}, "task": {"B-1"}}.Encode(), nil))
	if response.Code != 200 {
		t.Fatalf("%d %s", response.Code, response.Body.String())
	}
	var payload struct {
		Workflow activity.Workflow `json:"workflow"`
	}
	if err = json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	w := payload.Workflow
	if w.Axis.ElapsedMillis == nil || *w.Axis.ElapsedMillis != 60*60000 || w.Measurement.Tests.Millis != nil || w.Measurement.Controller.Millis != nil || w.Reporting.ExecutionsWithoutActivity != 1 {
		t.Fatalf("bad workflow: %+v", w)
	}
	if _, err = os.Stat(filepath.Join(project, "_task_mecca", ".runtime", "execution", "events.jsonl")); !os.IsNotExist(err) {
		t.Fatal("read unexpectedly created runtime evidence")
	}
	snapshot, available := backlog.ReadLifecycleProjection(project, "", "B-1")
	if available {
		t.Fatalf("Activity read reconciled Control Tower: %v", snapshot)
	}
}

func TestActivityWorkflowCachesUnchangedSourcesWithoutRuntimeReconcile(t *testing.T) {
	project := t.TempDir()
	now := time.Now().UTC()
	facts := []activity.LifecycleFact{{EventID: "r", TaskID: "B-1", Kind: "registered", OccurredAt: now.Add(-time.Minute)}}
	first := readActivityWorkflow(project, "B-1", nil, activity.Summarize("B-1", nil), facts)
	second := readActivityWorkflow(project, "B-1", nil, activity.Summarize("B-1", nil), facts)
	if !first.ComputedAt.Equal(second.ComputedAt) {
		t.Fatal("unchanged workflow recomputed on every read")
	}
	rows := []activity.Event{{EventID: "new", TaskID: "B-1", Action: activity.Start, Role: activity.RoleWorker, AgentID: "w", RuntimeAttemptID: "a", Type: activity.Implementation, OccurredAt: now}}
	changed := readActivityWorkflow(project, "B-1", rows, activity.Summarize("B-1", rows), facts)
	if changed.Measurement.Activity.EventCount != 1 {
		t.Fatal("changed source hidden by cache")
	}
}

func TestActivityWorkflowHTTPShowsAcknowledgedT3ToolDuration(t *testing.T) {
	project := t.TempDir()
	registerWebFixture(t, project)
	now := time.Now().UTC()
	start, end := now.Add(-5*time.Second), now.Add(-3*time.Second)
	record := func(kind string, occurred, recorded time.Time) {
		t.Helper()
		if _, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{
			EventID: kind, TaskID: "B-1", Kind: kind, Actor: "/root/controller/snorlax",
			EvidenceSource: "worker_report", OccurredAt: occurred.Format(time.RFC3339Nano),
		}, recorded); err != nil {
			t.Fatal(err)
		}
	}
	record("registered", start, now.Add(-time.Second))
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	first := runtimeobs.OperationBoundary{Key: "start", Kind: "start", OperationID: "t3-tool:fixture", Provider: "codex",
		NativeID: "native-reviewer", AttemptID: "review-attempt", ThreadID: "thread", NativeRunID: "run",
		NativeAttemptID: "native-attempt", NativeItemID: "actual-tool", ActorPath: "/root/controller/snorlax",
		Role: "reviewer", TaskIDs: []string{"B-1"}, AssignmentID: "review-assignment", SourceAt: &start,
		Source: runtimeobs.T3ActivitySource, MeasurementScope: "task", Evidence: "T3 provider tool start and completion",
		Explanation: "Inspect Git source"}
	last := first
	last.Key, last.Kind, last.SourceAt = "end", "end", &end
	if _, _, err := runtimeobs.AppendOperationBoundary(project, first, now); err != nil {
		t.Fatal(err)
	}
	read := func() activity.Workflow {
		t.Helper()
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/activity?"+url.Values{"project": {project}, "task": {"B-1"}}.Encode(), nil)
		handler.ServeHTTP(response, request)
		var value struct{ Workflow activity.Workflow }
		if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || response.Code != http.StatusOK {
			t.Fatalf("HTTP %d: %v", response.Code, err)
		}
		return value.Workflow
	}
	if w := read(); w.Measurement.ObservedWallMillis != 0 {
		t.Fatalf("partial provider pair measured: %+v", w.Measurement)
	}
	if _, _, err := runtimeobs.AppendOperationBoundary(project, last, now); err != nil {
		t.Fatal(err)
	}
	record("completed", end, time.Now().UTC())
	// The first HTTP request populated the project lifecycle cache.
	activityLifeCache.Lock()
	delete(activityLifeCache.projects, project)
	activityLifeCache.Unlock()
	w := read()
	if w.Measurement.ObservedWallMillis != 2000 || w.Measurement.UnmeasuredMillis == nil || *w.Measurement.UnmeasuredMillis != 0 {
		t.Fatalf("exact task axis should be fully measured: %+v", w.Measurement)
	}
	for _, row := range w.Rows {
		for _, interval := range row.Intervals {
			if row.Role == "reviewer" && interval.EndEvidenceSource == runtimeobs.T3ActivitySource &&
				interval.Measured && interval.Start.Equal(start) && interval.End.Equal(end) {
				return
			}
		}
	}
	t.Fatal("reviewer source interval missing")
}

func TestActivityWorkflowHTTPCollectsOrdinaryProjectlessT3Receipts(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 unavailable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".t3", "userdata")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	registerWebFixture(t, project)
	owner := exec.Command("sqlite3", filepath.Join(dir, "server-owner.sqlite"))
	input, err := owner.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = input.Close(); _ = owner.Wait() })
	fmt.Fprintln(input, "BEGIN EXCLUSIVE; SELECT 'ready';")
	scan := bufio.NewScanner(output)
	if !scan.Scan() || scan.Text() != "ready" {
		t.Fatal("fixture has no T3 owner lock")
	}
	db := filepath.Join(dir, "statev2.sqlite")
	sql := func(query string) {
		t.Helper()
		if output, err := exec.Command("sqlite3", db, query).CombinedOutput(); err != nil {
			t.Fatalf("fixture source: %s: %v", output, err)
		}
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	sql(`CREATE TABLE projection_projects(project_id TEXT, workspace_root TEXT, deleted_at TEXT, archived_at TEXT);
	    CREATE TABLE orchestration_v2_projection_threads(thread_id TEXT, project_id TEXT, deleted_at TEXT, archived_at TEXT);
	    CREATE TABLE orchestration_v2_projection_runs(thread_id TEXT, run_id TEXT, provider TEXT, status TEXT, completed_at TEXT, ordinal INTEGER, provider_thread_id TEXT);
	    CREATE TABLE orchestration_v2_projection_run_attempts(thread_id TEXT, run_id TEXT, attempt_id TEXT, status TEXT, payload_json TEXT, attempt_ordinal INTEGER, provider_thread_id TEXT, provider TEXT);
	    CREATE TABLE orchestration_v2_projection_provider_threads(provider_thread_id TEXT, thread_id TEXT, driver TEXT, status TEXT);
	    CREATE TABLE orchestration_v2_projection_provider_turns(provider_turn_id TEXT, thread_id TEXT, provider_thread_id TEXT, run_attempt_id TEXT, started_at TEXT, completed_at TEXT, status TEXT);
	    CREATE TABLE orchestration_v2_projection_turn_items(run_id TEXT, thread_id TEXT, provider_thread_id TEXT, provider_turn_id TEXT, ordinal INTEGER, type TEXT, status TEXT, payload_json TEXT);
	    INSERT INTO projection_projects VALUES('owned-project',` + quote(project) + `,NULL,NULL);`)
	base := time.Now().UTC().Truncate(time.Second).Add(-10 * time.Second)
	at := func(seconds int) time.Time { return base.Add(time.Duration(seconds) * time.Second) }
	stamp := func(seconds int) string { return quote(at(seconds).Format(time.RFC3339Nano)) }
	const task = "B-1"
	record := func(kind string, occurred, recorded time.Time) {
		t.Helper()
		if _, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{
			EventID: kind, TaskID: task, Kind: kind, Actor: "/root/controller/pairi",
			EvidenceSource: "worker_report", OccurredAt: occurred.Format(time.RFC3339Nano),
		}, recorded); err != nil {
			t.Fatal(err)
		}
	}
	record("registered", at(3), at(6))
	backlogDir := filepath.Join(project, "_task_mecca", "data", "backlog")
	if err := os.MkdirAll(backlogDir, 0700); err != nil {
		t.Fatal(err)
	}
	v := "# B-1 provider capture\n\n## 요건 정의서\n\n```task-mecca-role-policy\n" +
		`{"schema_version":1,"implementation_owner":{"role":"worker","agent_path":"/root/controller/pairi","native_id":"worker-native"},"review_owner":{"role":"worker","agent_path":"/root/controller/snorlax","native_id":"reviewer-native"}}` +
		"\n```\n\n## 실행 정보\n"
	if err := os.WriteFile(filepath.Join(backlogDir, "000001.B-1.fixture.todo.md"), []byte(v), 0600); err != nil {
		t.Fatal(err)
	}
	actors := []struct {
		role, path, native string
	}{{"worker", "/root/controller/pairi", "worker-native"}, {"reviewer", "/root/controller/snorlax", "reviewer-native"}}
	bound := make(map[string]runtimeobs.Attempt)
	for _, actor := range actors {
		thread, run, attempt := "thread-"+actor.native, "run-"+actor.native, "attempt-"+actor.native
		provider, turn := "provider-"+actor.native, "turn-"+actor.native
		command := "/bin/zsh -lc 'git status --short'"
		status, exitCode := "completed", 0
		if actor.role == "worker" {
			command = "/bin/zsh -lc 'node --test private-fixture-name.test.cjs'"
			status, exitCode = "failed", 1
		}
		sql(fmt.Sprintf(`
		 INSERT INTO orchestration_v2_projection_threads VALUES(%[1]s,'owned-project',NULL,NULL);
		 INSERT INTO orchestration_v2_projection_runs VALUES(%[1]s,%[2]s,'codex','running',NULL,1,%[3]s);
		 INSERT INTO orchestration_v2_projection_provider_threads VALUES(%[3]s,%[1]s,'codex','active');
		 INSERT INTO orchestration_v2_projection_run_attempts VALUES(%[1]s,%[2]s,%[4]s,'running',
		     json_object('nativeThreadId',%[5]s,'startedAt',%[6]s,'startedModes',json_object('runtimeMode','full-access')),1,%[3]s,'codex');
		 INSERT INTO orchestration_v2_projection_provider_turns VALUES(%[7]s,%[1]s,%[3]s,%[4]s,%[6]s,NULL,'running');
		 INSERT INTO orchestration_v2_projection_turn_items VALUES(%[2]s,%[1]s,%[3]s,%[7]s,1,'command_execution',%[11]s,
		    json_object('input',%[10]s,'exitCode',%[12]d,'startedAt',%[8]s,'completedAt',%[9]s,'nativeItemRef',
		     json_object('driver','codex','strength','strong','nativeId',%[5]s)));
		`, quote(thread), quote(run), quote(provider), quote(attempt), quote(actor.native), stamp(0), quote(turn), stamp(3), stamp(5), quote(command), quote(status), exitCode))
		if actor.role == "worker" {
			editStart := quote(at(3).Add(946 * time.Millisecond).Format(time.RFC3339Nano))
			editEnd := quote(at(3).Add(948 * time.Millisecond).Format(time.RFC3339Nano))
			sql(fmt.Sprintf(`
			 INSERT INTO orchestration_v2_projection_turn_items VALUES(%s,%s,%s,%s,2,'file_change','completed',
			   json_object('startedAt',%s,'completedAt',%s,'nativeItemRef',
			   json_object('driver','codex','strength','strong','nativeId','worker-edit'),
			   'fileName','private-edit-name.go','diffStr','private-edit-diff','changes',json_array('private-edit-change')));
			`, quote(run), quote(thread), quote(provider), quote(turn), editStart, editEnd))
		}
		sel := runtimeobs.T3Selector{ThreadID: thread, SessionID: actor.native, RuntimeAgentID: actor.native}
		observed, receipt, err := runtimeobs.ObserveT3Execution(project, sel, at(1))
		if err != nil || receipt.CanonicalProject != "" {
			t.Fatalf("%s ordinary observation %v: %+v", actor.role, err, receipt)
		}
		assignment := "assignment-" + actor.native
		if _, err := runtimeobs.RecordAssignment(project, assignment, task, actor.path, at(1)); err != nil {
			t.Fatal(err)
		}
		got, err := runtimeobs.BindRuntimeAgentForAssignment(project, assignment, actor.native, "", at(2))
		if err != nil || got.AttemptID != observed.AttemptID || got.NativeReceipt == nil || *got.NativeReceipt != receipt {
			t.Fatalf("%s ordinary binding %v: %+v", actor.role, err, got)
		}
		bound[actor.role] = got
	}
	if failures := collectT3ProjectActivity(stdcontext.Background(), project, at(2), time.Now().UTC(), runtimeobs.CollectT3Activity); len(failures) != 0 {
		t.Fatalf("default monitor source failures: %v", failures)
	}
	record("completed", at(5), time.Now().UTC())
	receipts, err := runtimeobs.ReadCollectionReceipts(project)
	if err != nil {
		t.Fatal(err)
	}
	acks := make(map[string]int)
	for _, receipt := range receipts {
		if b := receipt.Boundary; b != nil && b.Source == runtimeobs.T3ActivitySource && receipt.Status == "ack" {
			acks[b.Role]++
		}
	}
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/activity?"+url.Values{"project": {project}, "task": {task}}.Encode(), nil))
	if strings.Contains(response.Body.String(), "private-fixture-name") || strings.Contains(response.Body.String(), "/bin/zsh") ||
		strings.Contains(response.Body.String(), "private-edit-") {
		t.Fatal("ordinary tool details exposed raw command or edit data")
	}
	var value struct{ Workflow activity.Workflow }
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil || response.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %v", response.Code, err)
	}
	roles := make(map[string]int)
	edits := 0
	descriptions := map[string]string{"worker": "Run JavaScript verification", "reviewer": "Inspect Git source"}
	for _, row := range value.Workflow.Rows {
		for _, interval := range row.Intervals {
			if row.Role == "worker" && interval.EndEvidenceSource == runtimeobs.T3ActivitySource && interval.Measured &&
				interval.Explanation == "Edit files" && interval.AttemptID == bound["worker"].AttemptID &&
				interval.Start.Equal(at(3).Add(946*time.Millisecond)) && interval.End.Equal(at(3).Add(948*time.Millisecond)) {
				edits++
			}
			if interval.EndEvidenceSource == runtimeobs.T3ActivitySource && interval.Measured &&
				interval.Start.Equal(at(3)) && interval.End.Equal(at(5)) {
				a := bound[row.Role]
				if interval.AttemptID != a.AttemptID || interval.AssignmentID != a.BindingEvidence["assignment_id"] ||
					interval.SessionID != a.SessionID || interval.Explanation != descriptions[row.Role] {
					t.Fatalf("wrong workflow episode or description for %s: %+v", row.Role, interval)
				}
				roles[row.Role]++
			}
		}
	}
	if acks["worker"] != 4 || acks["reviewer"] != 2 || roles["worker"] != 1 || roles["reviewer"] != 1 || edits != 1 ||
		value.Workflow.Measurement.ObservedWallMillis != 2000 {
		t.Fatalf("default monitor did not produce both exact role intervals: ACKs=%v measured=%v edits=%d wall=%d", acks, roles, edits, value.Workflow.Measurement.ObservedWallMillis)
	}
}

func TestWorkerNotesProjectReportedGanttWithoutInventingActivity(t *testing.T) {
	project := t.TempDir()
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	registerWebFixture(t, project)
	for _, kind := range []string{"start", "wait", "resume", "finish"} {
		if _, err := worklog.Append(project, "isolated-run", worklog.Note{ID: kind, Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	if err := worklog.Link(project, "B-1", worklog.TaskRecord{Key: "isolated-run", OwnsLifecycle: true}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{
		EventID: "later-registration", TaskID: "B-1", Kind: "registered",
		Actor: "/root/worker", EvidenceSource: "worker_report",
	}, now); err != nil {
		t.Fatal(err)
	}
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/activity?"+url.Values{"project": {project}, "task": {"B-1"}}.Encode(), nil))
	var payload struct {
		Workflow activity.Workflow `json:"workflow"`
		Notes []worklog.Note `json:"work_notes"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); response.Code != 200 || err != nil {
		t.Fatalf("response %d: %s %v", response.Code, response.Body, err)
	}
	w := payload.Workflow
	if len(payload.Notes) != 4 || w.Axis.Open || w.Axis.Start == nil || w.Axis.End == nil ||
		!w.Axis.Start.Equal(payload.Notes[0].At) || !w.Axis.End.Equal(payload.Notes[3].At) ||
		w.Measurement.Activity.Millis != nil || w.Current.Phase != "completed" {
		t.Fatalf("unexpected Worker note projection: axis=%+v measurement=%+v current=%+v notes=%+v", w.Axis, w.Measurement, w.Current, payload.Notes)
	}
}

func TestDirectRootHTTPUsesExactNotesAndKeepsUnmeasuredTime(t *testing.T) {
	project := t.TempDir()
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	registerWebFixture(t, project)
	if err := worklog.Link(project, "B-1", worklog.TaskRecord{Key: "root-a", OwnsLifecycle: true, Actor: "/root", Session: "native-a"}); err != nil {
		t.Fatal(err)
	}
	appendNote := func(id, kind, workType, span string) worklog.Note {
		t.Helper()
		note, err := worklog.Append(project, "root-a", worklog.Note{ID: id, Kind: kind, Type: workType, Span: span, Session: "native-a"})
		if err != nil {
			t.Fatal(err)
		}
		return note
	}
	start := appendNote("start", "start", "", "")
	appendNote("prepare", "phase-start", "research", "plan")
	appendNote("prepared", "phase-end", "research", "plan")
	finish := appendNote("finish", "finish", "", "")
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/activity?"+url.Values{"project": {project}, "task": {"B-1"}}.Encode(), nil))
	var body struct {
		Actor string `json:"work_actor"`
		Session string `json:"work_session"`
		Notes []worklog.Note `json:"work_notes"`
		Workflow activity.Workflow `json:"workflow"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); response.Code != http.StatusOK || err != nil {
		t.Fatalf("HTTP %d: %s (%v)", response.Code, response.Body, err)
	}
	w := body.Workflow
	if body.Actor != "/root" || body.Session != "native-a" || len(body.Notes) != 4 || w.Axis.Start == nil || w.Axis.End == nil || !w.Axis.Start.Equal(start.At) ||
		!w.Axis.End.Equal(finish.At) || w.Axis.Open || w.Axis.Basis != "root_reported_start" || w.Measurement.Activity.Millis != nil {
		t.Fatalf("unexpected Root Activity payload: %+v", body)
	}
}
