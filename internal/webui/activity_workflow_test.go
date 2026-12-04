package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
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
	for _, f := range []struct {
		kind string
		at   time.Time
	}{{"registered", start}, {"completed", end}} {
		_, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{
			EventID: f.kind, TaskID: "B-1", Kind: f.kind, Actor: "/root/controller/snorlax",
			EvidenceSource: "worker_report", OccurredAt: f.at.Format(time.RFC3339Nano),
		}, now.Add(-time.Second))
		if err != nil {
			t.Fatal(err)
		}
	}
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
