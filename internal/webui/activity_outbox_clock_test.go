//go:build go1.25

package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

func TestActivityHTTPCollectionFailureRespectsRequestClock(t *testing.T) {
	project := t.TempDir()
	registerWebFixture(t, project)
	start := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	_, err := backlog.RecordLifecycleTransition(project, backlog.LifecycleTransition{
		EventID: "registered", Kind: "registered", TaskID: "B-1", Actor: "/root/registrar",
		OccurredAt: start.Format(time.RFC3339Nano), EvidenceSource: "worker_report",
	}, start)
	if err != nil {
		t.Fatal(err)
	}
	failureAt := start.Add(30 * time.Minute)
	_, err = runtimeobs.RecordCollectionReceipt(project, runtimeobs.CollectionReceipt{
		Key: "activity:B-1:future-test", At: failureAt, Status: "failed",
		Error: "activity actor identity is not verified: runtime assignment mismatch", Owner: "worker",
		ResumeCondition: "Retry exact key",
		Activity: &runtimeobs.CollectionActivity{
			Role: "worker", TaskID: "B-1", AgentID: "fixture-worker", AttemptID: "fixture-run",
			EventID: "future-test", PayloadSHA256: strings.Repeat("a", 64),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := Handler(project, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		at           time.Time
		wantFailures int
	}{
		{"cold-before", failureAt.Add(-time.Microsecond), 0},
		{"equal", failureAt, 1},
		{"warm-after", failureAt.Add(time.Microsecond), 1},
		{"warm-back-before", failureAt.Add(-time.Microsecond), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				time.Sleep(tc.at.Sub(time.Now()))
				recorder := httptest.NewRecorder()
				path := "/api/activity?" + url.Values{"project": {project}, "task": {"B-1"}}.Encode()
				handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
				if recorder.Code != http.StatusOK {
					t.Fatalf("HTTP %d: %s", recorder.Code, recorder.Body.String())
				}
				var payload struct{ Workflow activity.Workflow }
				if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
					t.Fatal(err)
				}
				failures := 0
				for _, role := range payload.Workflow.Reporting.Roles {
					if role.ExecutionCoverage == nil {
						continue
					}
					for _, item := range role.ExecutionCoverage.Items {
						if item.Category != "collection_failure" {
							continue
						}
						failures++
						if role.Role != "worker" || !item.Start.Equal(failureAt) {
							t.Fatalf("wrong collection failure: %+v", item)
						}
					}
				}
				if failures != tc.wantFailures {
					t.Fatalf("visible failures = %d, want %d", failures, tc.wantFailures)
				}
			})
		})
	}
}
