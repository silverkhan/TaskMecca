//go:build go1.25

package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/synctest"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/backlog"
)

func TestActivityHTTPFoldsLifecycleAtRequestClock(t *testing.T) {
	project := t.TempDir()
	registerWebFixture(t, project)
	t.Setenv("TASK_MECCA_PREVIEW_MODE", "1")
	const task = "B-1"
	base := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	for _, f := range []struct {
		kind               string
		occurred, recorded time.Duration
	}{
		{"registered", 0, 0},
		{"started", time.Second, time.Second},
		{"completed", 3 * time.Second, 4 * time.Second},
		{"resumed", 5 * time.Second, 5 * time.Second},
	} {
		_, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{
			EventID: f.kind, TaskID: task, Kind: f.kind, Actor: "/root/controller/worker",
			EvidenceSource: "worker_report", OccurredAt: base.Add(f.occurred).Format(time.RFC3339Nano),
		}, base.Add(f.recorded))
		if err != nil {
			t.Fatal(err)
		}
	}
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/activity?" + url.Values{"project": {project}, "task": {task}}.Encode()
	for i, tc := range []struct {
		offset time.Duration
		open   bool
		phase  string
		end    time.Duration
	}{
		{2 * time.Second, true, "implementation", 2 * time.Second},
		{4 * time.Second, false, "completed", 3 * time.Second},
		{5 * time.Second, true, "implementation", 5 * time.Second},
		{3 * time.Second, true, "implementation", 3 * time.Second},
		{4 * time.Second, false, "completed", 3 * time.Second},
		{5 * time.Second, true, "implementation", 5 * time.Second},
	} {
		t.Run(fmt.Sprintf("%d-%s", i, tc.offset), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				now := base.Add(tc.offset)
				time.Sleep(now.Sub(time.Now()))
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
				var body struct {
					Workflow  activity.Workflow
					Lifecycle activity.LifecycleCoverage `json:"lifecycle_coverage"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != 200 {
					t.Fatalf("HTTP %d: %v %s", response.Code, err, response.Body.String())
				}
				axis := body.Workflow.Axis
				if axis.Open != tc.open || axis.End == nil || !axis.End.Equal(base.Add(tc.end)) ||
					body.Workflow.Current.Phase != tc.phase || (body.Lifecycle.CompletedAt == nil) != tc.open {
					t.Fatalf("phase=%s axis=%+v lifecycle=%+v", body.Workflow.Current.Phase, axis, body.Lifecycle)
				}
			})
		})
	}
}
