package webui

import (
	stdcontext "context"
	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
	"testing"
	"time"
)

// Run this with the two read-model source files only; no Handler/server or
// service-control test helpers are compiled or executed.
func TestActivityWorkflowReadPendingSnapshotAndTerminalCache(t *testing.T) {
	for _, initial := range []runtimeobs.CanonicalState{runtimeobs.StateRunning, runtimeobs.StateWaitingUser} {
		t.Run(string(initial), func(t *testing.T) {
			project := t.TempDir()
			now := time.Now().UTC()
			start := now.Add(-time.Minute)
			event := runtimeobs.ExecutionEvent{EventID: "start", EventKind: "state", AttemptID: "attempt", RuntimeAgentID: "native", SessionID: "session", Provider: "codex", ObservedAt: start.Format(time.RFC3339Nano), State: initial, EvidenceSource: runtimeobs.EvidenceHook, ObservationQuality: runtimeobs.QualityObserved}
			if err := runtimeobs.AppendExecutionEvent(project, event); err != nil {
				t.Fatal(err)
			}
			if _, err := runtimeobs.BindAttempt(project, "attempt", "T", "/root/controller/w", "dispatch", "", map[string]string{"assignment_id": "assignment"}, start); err != nil {
				t.Fatal(err)
			}
			facts := []activity.LifecycleFact{{EventID: "s", TaskID: "T", Kind: "started", Actor: "/root/controller/w", AttemptID: "attempt", AssignmentID: "assignment", OccurredAt: start}}
			read := func() activity.Workflow {
				return readActivityWorkflow(project, "T", nil, activity.Summarize("T", nil), facts)
			}
			first := read()
			// Advance read-time durations without changing persisted evidence.
			time.Sleep(10 * time.Millisecond)
			again := read()
			if !first.ComputedAt.Equal(again.ComputedAt) {
				t.Fatal("unchanged sources not cached")
			}
			if first.Snapshot["trust"] != "pending" {
				t.Fatalf("unexpected control snapshot %+v", first.Snapshot)
			}
			event.EventID = "end"
			event.Terminal = true
			event.State = runtimeobs.StateCompleted
			event.ObservedAt = now.Add(-time.Second).Format(time.RFC3339Nano)
			if err := runtimeobs.AppendExecutionEvent(project, event); err != nil {
				t.Fatal(err)
			}
			terminal := read()
			if terminal.Current.Phase != "execution_ended" || terminal.Rows[0].Intervals[0].EndEvidenceSource != runtimeobs.EvidenceHook {
				t.Fatalf("terminal hidden by pending snapshot/cache %+v", terminal)
			}
			if terminal.ComputedAt.Equal(first.ComputedAt) {
				t.Fatal("terminal did not invalidate response cache")
			}
			// Later live evidence on the same attempt cannot reuse the terminal response.
			event.EventID = "resume"
			event.Terminal = false
			event.State = runtimeobs.StateRunning
			event.ObservedAt = now.Format(time.RFC3339Nano)
			if err := runtimeobs.AppendExecutionEvent(project, event); err != nil {
				t.Fatal(err)
			}
			resumed := read()
			if resumed.Current.Phase == "execution_ended" || resumed.Rows[0].Intervals[0].End != nil {
				t.Fatalf("stale terminal survived resume %+v", resumed)
			}
		})
	}
}

func TestActivityWorkflowSettlesMeasurementAtOfficialCompletion(t *testing.T) {
	project := t.TempDir()
	start := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	completed := start.Add(10 * time.Second)
	confirmed := completed.Add(time.Second)
	const task = "A-116"
	facts := []activity.LifecycleFact{
		{EventID: "registration", TaskID: task, Kind: "registered", OccurredAt: start, RecordedAt: start},
		{EventID: "completion", TaskID: task, Kind: "completed", OccurredAt: completed, RecordedAt: confirmed},
	}
	sourceStart, sourceEnd := start.Add(time.Second), start.Add(3*time.Second)
	first := runtimeobs.OperationBoundary{
		Key: "start", Kind: "start", OperationID: "t3-tool:late-ack", Provider: "codex", NativeID: "review-native",
		AttemptID: "review-attempt", ThreadID: "thread", NativeRunID: "run", NativeAttemptID: "native-attempt",
		NativeItemID: "regular-test", ActorPath: "/root/controller/reviewer", Role: "reviewer", TaskIDs: []string{task},
		RelatedID: runtimeobs.T3ReviewPolicyReferencePrefix + "review-attempt", SourceAt: &sourceStart,
		Source: runtimeobs.T3ActivitySource, MeasurementScope: "task", Evidence: "provider interval", Explanation: "Run tests",
	}
	last := first
	last.Key, last.Kind, last.SourceAt = "end", "end", &sourceEnd
	rows := []runtimeobs.OperationBoundary{first, last}
	for i, row := range rows {
		var err error
		rows[i], err = runtimeobs.PrepareOperationBoundary(row, completed)
		if err != nil {
			t.Fatal(err)
		}
	}
	recordACK := func(row runtimeobs.OperationBoundary, at time.Time) {
		t.Helper()
		if _, err := runtimeobs.RecordCollectionReceipt(project, runtimeobs.BoundaryCollectionReceipt(row, "ack", "", at)); err != nil {
			t.Fatal(err)
		}
	}
	recordACK(rows[0], completed)
	read := func(cutoff time.Time) activity.Workflow {
		return readActivityWorkflowFrom(stdcontext.Background(), project, task, nil, activity.Summary{}, facts, rows, nil, cutoff, nil)
	}
	before := read(confirmed.Add(time.Second))
	recordACK(rows[1], confirmed.Add(2*time.Second))
	after := read(confirmed.Add(time.Minute))
	if before.Axis.Open || after.Axis.Open || !after.Axis.End.Equal(completed) ||
		before.Measurement.ObservedWallMillis != 0 || after.Measurement.ObservedWallMillis != 0 ||
		after.Snapshot["measurement_confirmed_at"] != confirmed {
		t.Fatalf("late ACK changed settled workflow: before=%+v after=%+v", before.Measurement, after.Measurement)
	}
	receipts, err := runtimeobs.ReadCollectionReceipts(project)
	if err != nil || len(receipts) != 2 {
		t.Fatalf("late original ACK must remain in the outbox: %v, len=%d", err, len(receipts))
	}
	reopen := confirmed.Add(3 * time.Second)
	facts = append(facts, activity.LifecycleFact{EventID: "resume", TaskID: task, Kind: "resumed", OccurredAt: reopen, RecordedAt: reopen})
	reopened := read(confirmed.Add(2 * time.Minute))
	if !reopened.Axis.Open || reopened.Measurement.ObservedWallMillis != 2000 {
		t.Fatalf("reopened workflow lost live observation: %+v, %+v", reopened.Axis, reopened.Measurement)
	}
}

func TestActivityReadPayloadExcludesLateReviewFromSettledSummary(t *testing.T) {
	project := t.TempDir()
	const task = "A-116"
	start := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	closed := start.Add(2 * time.Minute)
	facts := []activity.LifecycleFact{
		{EventID: "registered", TaskID: task, Kind: "registered", OccurredAt: start, RecordedAt: start},
		{EventID: "completed", TaskID: task, Kind: "completed", OccurredAt: closed, RecordedAt: closed},
	}
	late := activity.Event{
		EventID: "late-review", TaskID: task, Role: activity.RoleController, Action: activity.Stop,
		Type: activity.ControllerReview, ReviewOutcome: "accepted", OccurredAt: closed.Add(-time.Second),
		RecordedAt: closed.Add(time.Second),
	}
	payload := activityReadPayload(stdcontext.Background(), project, task, []activity.Event{late}, facts, 0, closed.Add(time.Minute), nil)
	if got := payload["review_report"].(activity.ReviewReport).Accepted; got != 0 {
		t.Fatalf("late review changed settled report: accepted=%d", got)
	}
	if got := payload["events"].([]activity.Event); len(got) != 1 || got[0].EventID != late.EventID {
		t.Fatalf("late evidence disappeared from raw events: %+v", got)
	}
}
