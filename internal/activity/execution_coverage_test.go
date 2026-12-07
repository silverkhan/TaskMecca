package activity

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/handoffjournal"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

func TestMeasuredOperationRequiresAnExactPair(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	start := runtimeobs.OperationBoundary{
		ID: "start", Kind: "start", OperationID: "work", Provider: "codex",
		NativeID: "native", AttemptID: "attempt", ThreadID: "thread", Role: "worker",
		TaskIDs: []string{"A-1"}, ObservedAt: now, Source: "current_native_boundary",
		MeasurementScope: "task", AssignmentID: "assignment",
	}
	end := start
	end.ID, end.Kind, end.ObservedAt = "end", "end", now.Add(3*time.Second)
	other := end
	other.AttemptID = "retry-attempt"
	wait := start
	wait.ID, wait.Kind, wait.ObservedAt = "wait", "wait", now.Add(time.Second)
	foreign := end
	foreign.TaskIDs = []string{"A-2"}
	for name, tc := range map[string]struct {
		rows []runtimeobs.OperationBoundary
		want string
	}{
		"pair and retransmission": {[]runtimeobs.OperationBoundary{start, start, end, end}, "task"},
		"missing END":             {[]runtimeobs.OperationBoundary{start}, ""},
		"retry END":               {[]runtimeobs.OperationBoundary{start, other}, ""},
		"other task END":          {[]runtimeobs.OperationBoundary{start, foreign}, ""},
		"explicit wait":           {[]runtimeobs.OperationBoundary{start, wait, end}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			detail := BuildExecutionCoverage("A-1", tc.rows, Workflow{}, nil)
			if got := detail.Items[0].MeasurementScope; got != tc.want {
				t.Fatalf("measurement scope: %q, want %q (%+v)", got, tc.want, detail.Items)
			}
			if tc.want != "" && (len(detail.Items) != 2 || *detail.Items[0].DurationMillis != 3000 || detail.Items[0].EndBoundaryID != "end") {
				t.Fatalf("incorrect closed pair or retry allocation: %+v", detail.Items)
			}
		})
	}
}

func TestOperationRoundRequiresCorroboratedAttemptAndTime(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return now.Add(time.Duration(sec) * time.Second) }
	initial, rework := 0, 1
	rounds := []WorkRound{{Number: 0, StartedAt: at(1)}, {Number: 1, StartedAt: at(10)}}
	b := runtimeobs.OperationBoundary{Role: "worker", Provider: "codex", NativeID: "native",
		AttemptID: "attempt", ThreadID: "thread", AssignmentID: "assignment"}
	attempt := WorkflowSessionAttempt{AttemptID: b.AttemptID, ThreadID: b.ThreadID, RuntimeAgentID: b.NativeID,
		AssignmentID: b.AssignmentID, Rounds: []WorkflowRoundScope{{Round: &initial}}}
	for _, tc := range []struct {
		name       string
		start, end int
		attempts   []WorkflowSessionAttempt
		change     func(*runtimeobs.OperationBoundary)
		want       *int
	}{
		{"initial", 0, 10, []WorkflowSessionAttempt{attempt}, nil, &initial},
		{"spans rounds", 5, 11, []WorkflowSessionAttempt{attempt}, nil, nil},
		{"missing attempt", 1, 3, nil, nil, nil},
		{"duplicate attempt", 1, 3, []WorkflowSessionAttempt{attempt, attempt}, nil, nil},
		{"different assignment", 1, 3, []WorkflowSessionAttempt{attempt}, func(b *runtimeobs.OperationBoundary) { b.AssignmentID = "other" }, nil},
		{"different thread", 1, 3, []WorkflowSessionAttempt{attempt}, func(b *runtimeobs.OperationBoundary) { b.ThreadID = "other" }, nil},
		{"time cannot assign another round", 10, 11, []WorkflowSessionAttempt{attempt}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := b
			b.ObservedAt = at(tc.start)
			if tc.change != nil {
				tc.change(&b)
			}
			row := WorkflowRow{Role: "worker", SessionIdentity: &WorkflowSessionIdentity{
				Status: "verified", Provider: "codex", NativeID: "native", Attempts: tc.attempts}}
			if got := workflowOperationRound(rounds, row, b, at(tc.end)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got round %v, want %v", got, tc.want)
			}
		})
	}
	b.ObservedAt = at(11)
	attempt.Rounds = append(attempt.Rounds, WorkflowRoundScope{Round: &rework})
	row := WorkflowRow{Role: "worker", SessionIdentity: &WorkflowSessionIdentity{
		Status: "verified", Provider: "codex", NativeID: "native", Attempts: []WorkflowSessionAttempt{attempt}}}
	if got := workflowOperationRound(rounds, row, b, at(12)); got == nil || *got != rework {
		t.Fatal("operation within a corroborated rework round was not classified")
	}
}

func TestMeasuredOperationDoesNotAllocateConcurrentOtherTask(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	rows := []runtimeobs.OperationBoundary{
		{ID: "a1", Kind: "start", OperationID: "a", TaskIDs: []string{"A-1"}, ObservedAt: now},
		{ID: "a2", Kind: "end", OperationID: "a", TaskIDs: []string{"A-1"}, ObservedAt: now.Add(5 * time.Second)},
		{ID: "b1", Kind: "start", OperationID: "b", TaskIDs: []string{"A-2"}, ObservedAt: now.Add(time.Second)},
		{ID: "b2", Kind: "end", OperationID: "b", TaskIDs: []string{"A-2"}, ObservedAt: now.Add(2 * time.Second)},
	}
	for i := range rows {
		b := &rows[i]
		b.Role, b.Provider, b.NativeID, b.ThreadID, b.AttemptID = "registrar", "codex", "native", "thread", "attempt"
		b.MeasurementScope, b.Source = "task", "current_native_boundary"
	}
	for _, task := range []string{"A-1", "A-2"} {
		out := BuildExecutionCoverage(task, rows, Workflow{}, nil)
		if len(out.Items) != 2 || out.Items[0].MeasurementScope != "" || out.Items[0].MeasurementIssue != "cross_task_overlap" {
			t.Fatalf("task %s: cross-task overlapping work must stay unattributed: %+v", task, out.Items)
		}
	}
}

func TestMeasuredOperationWithUnboundedOtherTask(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	start := runtimeobs.OperationBoundary{ID: "start", Kind: "start", OperationID: "closed", TaskIDs: []string{"A-1"},
		ObservedAt: now, Role: "registrar", Provider: "codex", NativeID: "native", ThreadID: "thread",
		AttemptID: "attempt", Source: "current_native_boundary", MeasurementScope: "task"}
	end := start
	end.ID, end.Kind, end.ObservedAt = "end", "end", now.Add(5*time.Second)
	for _, tc := range []struct {
		name, task, attempt string
		offset              time.Duration
		ambiguous           bool
	}{
		{"other task starts inside", "A-2", "attempt", time.Second, true},
		{"earlier other task still open", "A-2", "attempt", -time.Second, true},
		{"other task starts at endpoint", "A-2", "attempt", 5 * time.Second, false},
		{"other task starts after endpoint", "A-2", "attempt", 6 * time.Second, false},
		{"nested operation on same task", "A-1", "attempt", time.Second, false},
		{"different episode", "A-2", "different", time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := start
			open.ID, open.OperationID, open.TaskIDs, open.AttemptID = "open", "open", []string{tc.task}, tc.attempt
			open.ObservedAt = now.Add(tc.offset)
			rows := []runtimeobs.OperationBoundary{start, end, open}
			got := BuildExecutionCoverage("A-1", rows, Workflow{}, nil)
			found := false
			for _, item := range got.Items {
				if item.ID != start.ID {
					continue
				}
				found = true
				if item.End == nil || !item.End.Equal(end.ObservedAt) ||
					(item.MeasurementScope == "task") == tc.ambiguous || (item.MeasurementIssue == "cross_task_overlap") != tc.ambiguous {
					t.Fatalf("closed interval endpoint or attribution changed: %+v", item)
				}
			}
			if !found {
				t.Fatal("closed interval disappeared")
			}
			other := BuildExecutionCoverage(tc.task, rows, Workflow{}, nil)
			for _, item := range other.Items {
				if item.ID == open.ID && (item.End != nil || item.Category != "open_start" || item.MeasurementScope != "") {
					t.Fatalf("open endpoint must remain unmeasured: %+v", item)
				}
			}
		})
	}
}

func TestMeasuredOperationCollisionPreservesEachTaskStart(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	boundary := func(operation, key, kind, task string, sec int) runtimeobs.OperationBoundary {
		b, err := runtimeobs.PrepareOperationBoundary(runtimeobs.OperationBoundary{
			OperationID: operation, Key: key, Kind: kind, TaskIDs: []string{task}, Provider: "codex",
			NativeID: "registrar", ThreadID: "thread", AttemptID: "attempt", Role: "registrar",
			Source: "current_native_boundary", MeasurementScope: "task", Evidence: "operation fixture",
		}, now.Add(time.Duration(sec)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := boundary("collision", "start-first", "start", "A-1", 0)
	later := boundary("collision", "start-later", "start", "A-2", 4)
	before := boundary("before", "start", "start", "A-1", 1)
	beforeEnd := boundary("before", "end", "end", "A-1", 4)
	after := boundary("after", "start", "start", "A-1", 5)
	afterEnd := boundary("after", "end", "end", "A-1", 7)
	other := boundary("other", "start", "start", "A-2", 0)
	otherEnd := boundary("other", "end", "end", "A-2", 1)
	for _, tc := range []struct {
		name string
		ends []runtimeobs.OperationBoundary
	}{
		{name: "missing END"},
		{name: "mismatched END", ends: []runtimeobs.OperationBoundary{boundary("collision", "end", "end", "A-3", 6)}},
		{name: "one matching END", ends: []runtimeobs.OperationBoundary{boundary("collision", "end", "end", "A-2", 6)}},
		{name: "multiple ENDs", ends: []runtimeobs.OperationBoundary{
			boundary("collision", "end-first", "end", "A-1", 6),
			boundary("collision", "end-later", "end", "A-2", 8),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := append([]runtimeobs.OperationBoundary{first, later, later, before, beforeEnd, after, afterEnd, other, otherEnd}, tc.ends...)
			for _, reverse := range []bool{false, true} {
				if reverse {
					slices.Reverse(rows)
				}
				for _, want := range []struct {
					start, end runtimeobs.OperationBoundary
					conflict   bool
				}{{before, beforeEnd, false}, {after, afterEnd, true}, {other, otherEnd, true}} {
					detail := BuildExecutionCoverage(want.start.TaskIDs[0], rows, Workflow{}, nil)
					var got *ExecutionCoverageItem
					for i := range detail.Items {
						if detail.Items[i].ID == want.start.ID {
							got = &detail.Items[i]
							break
						}
					}
					if got == nil || !got.Start.Equal(want.start.ObservedAt) || got.End == nil || !got.End.Equal(want.end.ObservedAt) ||
						(got.MeasurementScope == "task") == want.conflict || (got.MeasurementIssue == "cross_task_overlap") != want.conflict {
						t.Fatalf("reverse=%t %s: incorrect bounds or attribution: %+v", reverse, want.start.OperationID, got)
					}
				}
				detail := BuildExecutionCoverage("A-2", rows, Workflow{}, nil)
				count := 0
				for _, item := range detail.Items {
					if item.ID == later.ID {
						count++
						if item.Boundary == nil || !reflect.DeepEqual(*item.Boundary, later) || item.End != nil || item.MeasurementScope != "" {
							t.Fatalf("colliding raw START was changed or measured: %+v", item)
						}
					}
				}
				if count != 1 {
					t.Fatalf("colliding raw START counted %d times", count)
				}
			}
		})
	}
}

func TestRegistrationClaimsParticipateInCrossTaskOverlap(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, scope, task string
		end               int
		linked, sameActor bool
		conflict          bool
	}{
		{"linked other item", "registration_item", "B-2", 5, true, true, true},
		{"shared batch", "registration_batch", "B-1", 5, true, true, true},
		{"open linked item", "registration_item", "B-2", -1, true, true, true},
		{"open shared batch", "registration_batch", "B-2", -1, true, true, true},
		{"same task", "registration_item", "B-1", 5, true, true, false},
		{"other actor", "registration_item", "B-2", 5, true, false, false},
		{"no verified task link", "registration_item", "B-2", 5, false, true, false},
		{"end meets start", "registration_item", "B-2", 1, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			appendBoundary := func(b runtimeobs.OperationBoundary, seconds int) {
				b.Provider, b.Role, b.AttemptID, b.Evidence = "codex", "registrar", "attempt", "fixture evidence"
				if _, _, err := runtimeobs.AppendOperationBoundary(project, b, now.Add(time.Duration(seconds)*time.Second)); err != nil {
					t.Fatal(err)
				}
			}
			work := runtimeobs.OperationBoundary{OperationID: "work", Key: "start", Kind: "start", NativeID: "native", ThreadID: "thread",
				Source: "current_native_boundary", MeasurementScope: "task", TaskIDs: []string{"B-1"}}
			appendBoundary(work, 1)
			work.Key, work.Kind = "end", "end"
			appendBoundary(work, 8)
			reg := runtimeobs.OperationBoundary{OperationID: "apply", Key: "start", Kind: "start", NativeID: "native", ThreadID: "thread",
				Source: "registration_apply", RequestID: "request"}
			if !tc.sameActor {
				reg.NativeID, reg.ThreadID = "other", "other-thread"
			}
			appendBoundary(reg, 0)
			if tc.linked {
				link := reg
				link.Kind, link.Key, link.MeasurementScope = "task_link", "link", tc.scope
				link.TaskIDs = []string{tc.task}
				if tc.scope == "registration_batch" {
					link.TaskIDs = append(link.TaskIDs, "B-3")
				}
				for _, taskID := range link.TaskIDs {
					link.RegistrationItems = append(link.RegistrationItems, runtimeobs.RegistrationItem{TaskID: taskID, Key: taskID, EventID: "event-" + taskID})
				}
				appendBoundary(link, 1)
			}
			if tc.end >= 0 {
				reg.Key, reg.Kind = "end", "end"
				appendBoundary(reg, tc.end)
			}

			detail := ReadExecutionCoverage(project, "", Workflow{})
			check := func(operation, scope string, conflict bool, end int) {
				t.Helper()
				for _, item := range detail.Items {
					if item.OperationID != operation || item.Boundary == nil || item.Boundary.Kind != "start" {
						continue
					}
					if item.MeasurementScope != scope || (item.MeasurementIssue == "cross_task_overlap") != conflict ||
						(end < 0) != (item.End == nil) || end >= 0 && !item.End.Equal(now.Add(time.Duration(end)*time.Second)) {
						t.Fatalf("wrong projected %s evidence: %+v", operation, item)
					}
					return
				}
				t.Fatalf("missing %s START", operation)
			}
			workScope := "task"
			if tc.conflict {
				workScope = ""
			}
			check("work", workScope, tc.conflict, 8)
			regScope := tc.scope
			itemConflict := tc.scope == "registration_item" && tc.end >= 0 && tc.conflict
			if !tc.linked || tc.end < 0 || itemConflict {
				regScope = ""
			}
			check("apply", regScope, itemConflict, tc.end)
			end := now.Add(9 * time.Second)
			elapsed := end.Sub(now).Milliseconds()
			for _, task := range []string{"B-1", tc.task} {
				w := AttachExecutionCoverage(project, task, Workflow{TaskID: task,
					Axis: WorkflowAxis{Start: &now, End: &end, ElapsedMillis: &elapsed}}, WorkflowInput{TaskID: task})
				if tc.conflict && w.Measurement.ObservedWallMillis != 0 {
					t.Fatalf("conflicting or shared time became exclusive on %s: %d", task, w.Measurement.ObservedWallMillis)
				}
				if !tc.conflict && task == "B-1" && w.Measurement.ObservedWallMillis < 7000 {
					t.Fatalf("verified time lost on %s: %d", task, w.Measurement.ObservedWallMillis)
				}
			}
		})
	}
}

func TestPhaseReportsKeepParticipationWithoutReplacingLegacyTiming(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	start := Event{TaskID: "A-1", EventID: "a", Role: RoleWorker, Type: Implementation, Action: Start, AgentID: "native",
		RuntimeAttemptID: "attempt", Confidence: Inferred, PhaseEvent: "implementation_started", OccurredAt: now}
	end := start
	end.EventID, end.Action, end.PhaseEvent, end.OccurredAt = "b", Stop, "worker_completed", now.Add(10*time.Second)
	rows := []Event{start, end}
	if s := SummarizeWithOperationSources("A-1", rows, nil); s.ObservedWallMillis != 10000 || len(s.Participation) != 0 {
		t.Fatalf("legacy duration changed: %+v", s)
	}
	boundary := runtimeobs.OperationBoundary{Kind: "start", Role: "worker", NativeID: "native", AttemptID: "attempt",
		TaskIDs: []string{"A-1"}, MeasurementScope: "task"}
	if s := SummarizeWithOperationSources("A-1", rows, []runtimeobs.OperationBoundary{boundary}); s.ObservedWallMillis != 0 || len(s.Participation) != 1 || s.Participation[0].DurationMillis != 10000 {
		t.Fatalf("legacy reports in exact instrumented attempt must be participation: %+v", s)
	}
	boundary.AttemptID = "foreign"
	if s := SummarizeWithOperationSources("A-1", rows, []runtimeobs.OperationBoundary{boundary}); s.ObservedWallMillis != 10000 {
		t.Fatal("a different episode cannot change legacy timing")
	}
	rows[1].TimingBasis = PhaseParticipation
	if s := Summarize("A-1", rows); s.ObservedWallMillis != 0 || len(s.Participation) != 1 {
		t.Fatalf("new typed participation must be unmeasured even without explicit operation: %+v", s)
	}
}

func TestMeasuredRoleWorkCombinesSourcesWithoutOverlap(t *testing.T) {
	start := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	at := func(sec int) time.Time { return start.Add(time.Duration(sec) * time.Second) }
	end, operationEnd, registrationEnd := at(10), at(7), at(2)
	elapsed := int64(10000)
	axis := WorkflowAxis{Start: &start, End: &end, ElapsedMillis: &elapsed}
	w := Workflow{Axis: axis, Rows: []WorkflowRow{
		{Role: "worker", AgentID: "worker", Intervals: []WorkflowInterval{
			{Start: at(4), End: &operationEnd, Measured: true, MeasurementScope: "task", SessionID: "worker"},
			{Start: at(1), End: &operationEnd, Measured: true},
		}},
		{Role: "registrar", AgentID: "registrar", Intervals: []WorkflowInterval{
			{Start: at(-1), End: &registrationEnd, Measured: true, MeasurementScope: "registration_item", SessionID: "registrar"},
			{Start: at(-2), End: &registrationEnd, MeasurementScope: "registration_batch"},
		}},
	}}
	workflowIncludeMeasuredOperations(&w)
	workflowDiagnoseCoverage(&w)
	if m := w.Measurement; m.ObservedWallMillis != 7000 || m.AgentTimeMillis != 8000 || m.OutsideTaskMillis != 1000 {
		t.Fatalf("incorrect wall, agent or outside-task totals: %+v", m)
	}
	if got := *w.Rows[0].ObservedActivityMillis; got != 6000 {
		t.Fatalf("overlapping Worker evidence counted twice: %d", got)
	}
	if got := *w.Rows[1].ObservedActivityMillis; got != 3000 {
		t.Fatalf("shared batch charged to Registrar row or pre-registration time lost: %d", got)
	}
}

func TestA98CoverageRetainsRecoveredFailureAndSeparatesPostTask(t *testing.T) {
	p := t.TempDir()
	now := time.Now().UTC()
	end := now.Add(-time.Minute)
	b := runtimeobs.OperationBoundary{Key: "start", OperationID: "op", RequestID: "request", Provider: "codex", NativeID: "native", AttemptID: "attempt", Role: "registrar", Kind: "start", Source: "fixture", Evidence: "original", TaskIDs: []string{"T"}}
	b, err := runtimeobs.PrepareOperationBoundary(b, now)
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"pending", "failed", "ack"} {
		problem := ""
		if status == "failed" {
			problem = "original write failure"
		}
		if _, err := runtimeobs.RecordCollectionReceipt(p, runtimeobs.BoundaryCollectionReceipt(b, status, problem, now.Add(time.Duration(i)*time.Microsecond))); err != nil {
			t.Fatal(err)
		}
	}
	coverage := ReadExecutionCoverage(p, "T", Workflow{ComputedAt: now.Add(time.Second), Axis: WorkflowAxis{End: &end}, Rows: []WorkflowRow{}})
	if len(coverage.Items) != 1 || coverage.Items[0].Category != "collection_failure" || coverage.Items[0].Scope != "after_task_completion" || coverage.Items[0].DurationMillis != nil {
		t.Fatal("failure hidden or measured", coverage)
	}
	if coverage.Items[0].CollectionReceipt.Error != "original write failure" {
		t.Fatal("original failure erased")
	}
}

func TestA98UnassociatedRequestsCannotLeakAcrossTasks(t *testing.T) {
	p := t.TempDir()
	now := time.Now().UTC()
	for _, task := range []string{"T", "OTHER"} {
		b := runtimeobs.OperationBoundary{Key: "link", OperationID: task, Provider: "codex", NativeID: task, AttemptID: task, Role: "worker", Kind: "task_link", Source: "fixture", Evidence: "exact operation", TaskIDs: []string{task}}
		if _, _, err := runtimeobs.AppendOperationBoundary(p, b, now); err != nil {
			t.Fatal(err)
		}
		b.Key = "missing"
		b.Kind = "phase"
		b.TaskIDs = nil
		b, err := runtimeobs.PrepareOperationBoundary(b, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := runtimeobs.RecordCollectionReceipt(p, runtimeobs.BoundaryCollectionReceipt(b, "pending", "", now)); err != nil {
			t.Fatal(err)
		}
	}
	coverage := ReadExecutionCoverage(p, "T", Workflow{})
	for _, item := range coverage.Items {
		if item.NativeID == "OTHER" {
			t.Fatal("empty request ID joined unrelated task", item)
		}
	}
	found := false
	for _, item := range coverage.Items {
		if item.Category == "collection_pending" && item.NativeID == "T" {
			found = true
		}
	}
	if !found {
		t.Fatal("exact operation association lost", coverage)
	}
}

func TestA98ActivityCrossingTaskEndKeepsExplicitScopeAndOriginalDuration(t *testing.T) {
	now := time.Now().UTC()
	start := now.Add(-2 * time.Minute)
	end := now.Add(-time.Minute)
	ms := int64(120000)
	w := Workflow{Axis: WorkflowAxis{Start: &start, End: &end}, Rows: []WorkflowRow{{Role: "worker", AgentID: "native", Intervals: []WorkflowInterval{{ID: "phase", Kind: "activity", Start: start, End: &now, Measured: true, DurationMillis: &ms}}}}}
	got := ReadExecutionCoverage(t.TempDir(), "T", w)
	if len(got.Items) != 1 || got.Items[0].Scope != "crosses_task_completion" || *got.Items[0].DurationMillis != ms {
		t.Fatal("post-task boundary hidden or original duration rewritten", got)
	}
	if *w.Rows[0].Intervals[0].DurationMillis != ms || !w.Axis.End.Equal(end) {
		t.Fatal("source axis/activity mutated")
	}
}

func TestExecutionCoverageBatchAllocationAndConcurrentWait(t *testing.T) {
	now := time.Date(2026, 11, 19, 7, 0, 0, 0, time.UTC)
	b := func(key, kind string, sec int) runtimeobs.OperationBoundary {
		return runtimeobs.OperationBoundary{ID: key, Key: key, Kind: kind, OperationID: "batch", Provider: "codex", NativeID: "registrar", AttemptID: "round-1", Role: "registrar", ObservedAt: now.Add(time.Duration(sec) * time.Second), Evidence: "fixture"}
	}
	start := b("s", "start", 0)
	link := b("link", "task_link", 2)
	link.TaskIDs = []string{"A-1", "A-2"}
	wait := b("w", "wait", 3)
	wait.Wait = &runtimeobs.BoundaryWait{Scope: "task_next_stage", Reason: "review", ExpectedEvent: "report", NextOwner: "reviewer", LastEvidence: "request", ResumeCondition: "accept"}
	other := b("w", "wait", 4)
	other.NativeID = "worker"
	other.AttemptID = "round-2"
	other.TaskIDs = []string{"A-1", "A-2"}
	other.Wait = &runtimeobs.BoundaryWait{Scope: "actor"}
	resume := b("r", "resume", 5)
	resume.RelatedID = "w"
	end := b("e", "end", 10)
	rows := []runtimeobs.OperationBoundary{start, link, wait, other, resume, end}
	a := BuildExecutionCoverage("A-1", rows, Workflow{}, nil)
	b2 := BuildExecutionCoverage("A-2", rows, Workflow{}, nil)
	if len(a.Items) != 6 || len(b2.Items) != 6 {
		t.Fatalf("late links lost: %d %d", len(a.Items), len(b2.Items))
	}
	if a.Items[0].Category != "closed_operation" || *a.Items[0].DurationMillis != 10000 || len(a.Items[0].TaskIDs) != 2 {
		t.Fatalf("shared duration %+v", a.Items[0])
	}
	if a.Items[2].Scope != "task_next_stage" || *a.Items[2].DurationMillis != 2000 {
		t.Fatal("wrong wait scope/duration")
	}
	// A separate native/round does not inherit the batch association or resume.
	if a.Items[3].Category == "evidenced_wait" {
		t.Fatal("unknown wait made measured")
	}
}

func TestExecutionCoverageActualHandoffDeliveryAndFailureClassification(t *testing.T) {
	now := time.Now().UTC()
	earlier := now.Add(-time.Second)
	w := SummarizeWorkflow(WorkflowInput{TaskID: "A-1", Now: now, Summary: Summarize("A-1", nil), Handoffs: map[string]handoffjournal.Handoff{"h": {HandoffID: "h", TaskID: "A-1", SourceAgentPath: "/root/registrar", SourceAttemptID: "registrar-attempt", PreparedAt: earlier.Format(time.RFC3339Nano), DeliveryStatus: "dispatch_ok", Steps: map[string]handoffjournal.StepState{"dispatch": {Result: "ok", ObservedAt: now.Format(time.RFC3339Nano), Evidence: "actual supported delivery"}}}}, CollectionFailures: []WorkflowCollectionFailure{{ID: "failed", TaskID: "A-1", Role: "worker", AgentID: "worker-native", At: now, Source: "actual_failure", Reason: "original collector error"}}})
	d := BuildExecutionCoverage("A-1", nil, w, nil)
	delivery, failure := false, false
	for _, item := range d.Items {
		if item.HandoffID == "h" && item.Reason == "actual supported delivery" {
			delivery = true
			if item.NativeID != "" || item.ActorID != "/root/registrar" || !item.Start.Equal(now) {
				t.Fatal("handoff actor path became native identity or timestamp moved")
			}
		}
		if item.Category == "collection_failure" && item.Reason == "original collector error" {
			failure = true
		}
	}
	if !delivery || !failure {
		t.Fatalf("delivery=%v failure=%v %+v", delivery, failure, d.Items)
	}
}

func TestExecutionCoverageDetailFixtureAndCacheIsolation(t *testing.T) {
	p := t.TempDir()
	now := time.Date(2026, 11, 19, 7, 0, 0, 0, time.UTC)
	base := runtimeobs.OperationBoundary{RequestID: "fixture-batch", OperationID: "fixture-op", Provider: "codex", NativeID: "fixture-registrar", AttemptID: "fixture-round-1", Role: "registrar", Source: "isolated_fixture", Evidence: "synthetic fixture; not actual maintenance"}
	appendAt := func(key, kind string, second int, ids []string) {
		b := base
		b.Key = key
		b.Kind = kind
		b.TaskIDs = ids
		if _, _, err := runtimeobs.AppendOperationBoundary(p, b, now.Add(time.Duration(second)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	appendAt("start", "start", 0, nil)
	appendAt("validation", "phase", 1, nil)
	appendAt("apply", "phase", 3, nil)
	appendAt("tasks", "task_link", 5, []string{"A-1", "A-2"})
	w := Workflow{TaskID: "A-1", Reporting: ReportingCoverage{Roles: []RoleReportingCoverage{{Role: "registrar", Status: "not_recorded"}}}}
	one := AttachExecutionCoverage(p, "A-1", w, WorkflowInput{TaskID: "A-1", Now: w.ComputedAt})
	if w.Reporting.Roles[0].ExecutionCoverage != nil {
		t.Fatal("shared cache mutated")
	}
	appendAt("end", "end", 8, nil)
	two := AttachExecutionCoverage(p, "A-1", w, WorkflowInput{TaskID: "A-1", Now: w.ComputedAt})
	if len(one.Reporting.Roles[0].ExecutionCoverage.Items) == len(two.Reporting.Roles[0].ExecutionCoverage.Items) {
		t.Fatal("persisted boundary change hidden by workflow cache")
	}
	d := two.Reporting.Roles[0].ExecutionCoverage
	if d.Items[1].Category != "closed_phase" || d.Items[2].Category != "closed_phase" {
		t.Fatalf("phases %+v", d.Items)
	}
	if target := os.Getenv("A93_DETAIL_FIXTURE"); target != "" {
		raw, err := json.MarshalIndent(two, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(target, append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExecutionCoverageReadFailureOriginalAxisAndOpen(t *testing.T) {
	now := time.Now().UTC()
	w := Workflow{Axis: WorkflowAxis{}, Rows: []WorkflowRow{{Role: "worker", AgentID: "native", Intervals: []WorkflowInterval{{ID: "open", Kind: "activity", Start: now}}}}}
	before, _ := json.Marshal(w.Axis)
	detail := BuildExecutionCoverage("A-1", nil, w, errors.New("original unreadable evidence"))
	after, _ := json.Marshal(w.Axis)
	if !reflect.DeepEqual(before, after) || len(detail.CollectionErrors) != 1 || detail.Items[0].Category != "open_start" || detail.Items[0].DurationMillis != nil {
		t.Fatalf("%+v", detail)
	}
}

func TestExecutionCoverageUnknownWaitAndNoBackfill(t *testing.T) {
	now := time.Now().UTC()
	rows := []runtimeobs.OperationBoundary{{ID: "end", Key: "end", Kind: "end", OperationID: "op", NativeID: "native", AttemptID: "a", Role: "registrar", TaskIDs: []string{"A-1"}, ObservedAt: now}, {ID: "wait", Key: "wait", Kind: "wait", OperationID: "op", NativeID: "native", AttemptID: "a", Role: "registrar", ObservedAt: now, Wait: &runtimeobs.BoundaryWait{Scope: "actor"}}}
	d := BuildExecutionCoverage("A-1", rows, Workflow{}, nil)
	if d.Items[0].Category != "collection_failure" || d.Items[1].Category != "unknown" || d.Items[1].DurationMillis != nil {
		t.Fatalf("%+v", d)
	}
}

func TestA100OperationVisibleOnceSharedAndNeverMeasured(t *testing.T) {
	start := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	end := start.Add(584 * time.Millisecond)
	b := runtimeobs.OperationBoundary{ID: "start", Provider: "codex", NativeID: "native", AttemptID: "run", OperationID: "op", Role: "registrar", Kind: "start", Source: "fixture", Evidence: "exact", TaskIDs: []string{"A", "B"}, ObservedAt: start, Explanation: "등록 확인", ExplanationLanguage: "ko", ExplanationOrigin: "written"}
	finish := b
	finish.ID = "end"
	finish.Kind = "end"
	finish.ObservedAt = end
	w := Workflow{TaskID: "A"}
	d := BuildExecutionCoverage("A", []runtimeobs.OperationBoundary{b, finish}, w, nil)
	workflowAttachOperationIntervals(&w, d)
	if len(w.Rows) != 1 || len(w.Rows[0].Intervals) != 1 {
		t.Fatal(w.Rows)
	}
	v := w.Rows[0].Intervals[0]
	if v.Measured || v.DurationMillis != nil || v.Kind != "operation_execution" || v.ExplanationOrigin != "written" || !v.End.Equal(end) {
		t.Fatal(v)
	}
	foreign := w
	foreign.TaskID = "foreign"
	foreign.Rows = nil
	workflowAttachOperationIntervals(&foreign, d)
	if len(foreign.Rows) != 0 {
		t.Fatal("foreign operation linked")
	}
	open := Workflow{TaskID: "A"}
	workflowAttachOperationIntervals(&open, BuildExecutionCoverage("A", []runtimeobs.OperationBoundary{b}, open, nil))
	if len(open.Rows) != 1 || open.Rows[0].Intervals[0].End != nil {
		t.Fatal("open hidden or closed", open)
	}
}

func TestA100ParallelOperationsStateUnionNotActivity(t *testing.T) {
	start := a100at(0)
	end := a100at(10)
	elapsed := int64(10000)
	rows := []runtimeobs.OperationBoundary{}
	for _, op := range []string{"one", "two"} {
		b := runtimeobs.OperationBoundary{ID: op + "s", Provider: "codex", NativeID: "native", AttemptID: "run", OperationID: op, Role: "registrar", Kind: "start", Source: "fixture", Evidence: "actual boundary", TaskIDs: []string{"T", "other"}, ObservedAt: start}
		e := b
		e.ID = op + "e"
		e.Kind = "end"
		e.ObservedAt = end
		rows = append(rows, b, e)
	}
	w := Workflow{TaskID: "T", Axis: WorkflowAxis{Start: &start, End: &end, ElapsedMillis: &elapsed}}
	workflowAttachOperationIntervals(&w, BuildExecutionCoverage("T", rows, w, nil))
	workflowDiagnoseCoverage(&w)
	if w.Coverage.StateCoveredMillis != 10000 || w.Coverage.UnaccountedStateMillis != 0 || w.Coverage.ClosedActivityWallMillis != 0 || w.Measurement.AgentTimeMillis != 0 {
		t.Fatal("parallel/shared operation became exclusive Activity", w.Coverage)
	}
}

func TestA102InterruptedOperationNativeBoundIsNotReportedStop(t *testing.T) {
	start := time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	b := runtimeobs.OperationBoundary{ID: "old-start", Provider: "codex", NativeID: "native", AttemptID: "old", OperationID: "op", Role: "controller", Kind: "start", Source: "actual", TaskIDs: []string{"FIXTURE-1"}, ObservedAt: start}
	w := Workflow{TaskID: "FIXTURE-1", RuntimeTiming: RuntimeTiming{Intervals: []RuntimeTimingInterval{{AttemptID: "old", SessionID: "native", NativeCompletedAt: &end}}}}
	d := BuildExecutionCoverage(w.TaskID, []runtimeobs.OperationBoundary{b}, w, nil)
	workflowAttachOperationIntervals(&w, d)
	v := w.Rows[0].Intervals[0]
	if v.Kind != "operation_unreported" || v.End == nil || !v.End.Equal(end) || v.Measured || v.DurationMillis != nil || v.EndEvidence != "native_terminal_operation_end_unreported" {
		t.Fatalf("%+v", v)
	}
	if d.Items[0].End != nil || b.Kind != "start" {
		t.Fatal("native end fabricated an operation END")
	}
}

func TestA102NativeResumeIsPointAndDoesNotCloseHistoricalWait(t *testing.T) {
	start := time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	fresh := end.Add(time.Second)
	row := WorkflowRow{Role: "registrar", SessionIdentity: &WorkflowSessionIdentity{Status: "verified", Provider: "codex", NativeID: "native", Attempts: []WorkflowSessionAttempt{{AttemptID: "old", AssignmentID: "assignment"}, {AttemptID: "new", AssignmentID: "assignment"}}}}
	w := Workflow{TaskID: "FIXTURE-1", Rows: []WorkflowRow{row}, RuntimeTiming: RuntimeTiming{Intervals: []RuntimeTimingInterval{{AttemptID: "old", SessionID: "native", ThreadID: "thread", NativeStartedAt: start, NativeCompletedAt: &end}, {AttemptID: "new", SessionID: "native", ThreadID: "thread", NativeStartedAt: fresh}}}}
	wait := runtimeobs.OperationBoundary{ID: "old-wait", Key: "old-wait", Kind: "wait", Provider: "codex", NativeID: "native", AttemptID: "old", ThreadID: "thread", Role: "registrar", OperationID: "op", TaskIDs: []string{w.TaskID}, ObservedAt: start, Wait: &runtimeobs.BoundaryWait{Scope: "actor", Reason: "actual ACK", ExpectedEvent: "handoff", NextOwner: "controller", LastEvidence: "registration ACK", ResumeCondition: "current controller"}}
	resume := wait
	resume.ID = "new-resume"
	resume.Key = "new-resume"
	resume.Kind = "resume"
	resume.AttemptID = "new"
	resume.PreviousAttemptID = "old"
	resume.RelatedID = wait.ID
	resume.ObservedAt = fresh.Add(time.Second)
	resume.SourceAt = &end
	resume.Wait = nil
	for _, invalid := range []bool{false, true} {
		candidate := w
		candidate.Rows = append([]WorkflowRow(nil), w.Rows...)
		if invalid {
			identity := *row.SessionIdentity
			identity.Attempts = append([]WorkflowSessionAttempt(nil), identity.Attempts...)
			identity.Attempts[1].AssignmentID = "other"
			candidate.Rows[0].SessionIdentity = &identity
		}
		d := BuildExecutionCoverage(w.TaskID, []runtimeobs.OperationBoundary{wait, resume}, candidate, nil)
		category := "native_resume"
		if invalid {
			category = "native_resume_unverified"
		}
		if d.Items[0].End != nil || d.Items[1].Category != category || d.Items[1].DurationMillis != nil {
			t.Fatalf("%+v", d.Items)
		}
	}
}

func TestA102CurrentReportedWaitRequiresOwnLiveACKAndPreservesMeasurements(t *testing.T) {
	start := a100at(0)
	now := a100at(10)
	waitAt := a100at(5)
	for _, kind := range []string{"valid", "missing_ack", "incomplete", "foreign_native", "terminal", "new_phase", "new_resume", "open_activity", "new_actor_activity", "completed", "review"} {
		t.Run(kind, func(t *testing.T) {
			b := runtimeobs.OperationBoundary{ID: "wait", Provider: "codex", NativeID: "native", AttemptID: "current", Role: "worker", Kind: "wait", ObservedAt: waitAt, Source: "current_native_boundary", Explanation: "실제 owner 확인을 기다립니다.", ExplanationLanguage: "ko", Wait: &runtimeobs.BoundaryWait{Scope: "actor", Reason: "owner ACK pending", ExpectedEvent: "owner ACK", NextOwner: "/root/controller", LastEvidence: "actual context refusal", ResumeCondition: "actual owner metadata"}}
			w := Workflow{TaskID: "FIXTURE-1", ComputedAt: now, Current: WorkflowCurrent{Phase: "implementation"}, Measurement: Measurement{ObservedWallMillis: 1234}, Rows: []WorkflowRow{{Role: "worker", SessionIdentity: &WorkflowSessionIdentity{Status: "verified", Provider: "codex", NativeID: "native", Attempts: []WorkflowSessionAttempt{{AttemptID: "current", AssignmentID: "assignment"}}}, Intervals: []WorkflowInterval{}}}, RuntimeTiming: RuntimeTiming{Intervals: []RuntimeTimingInterval{{AttemptID: "current", SessionID: "native", NativeStartedAt: start}}}}
			item := ExecutionCoverageItem{Category: "evidenced_wait", ACKStatus: "ack", Start: waitAt, TaskIDs: []string{w.TaskID}, Boundary: &b}
			d := ExecutionCoverage{Items: []ExecutionCoverageItem{item}}
			switch kind {
			case "missing_ack":
				d.Items[0].ACKStatus = "pending"
			case "incomplete":
				b.Wait.LastEvidence = ""
			case "foreign_native":
				b.NativeID = "foreign"
			case "terminal":
				w.RuntimeTiming.Intervals[0].NativeCompletedAt = &waitAt
			case "new_phase", "new_resume":
				next := b
				next.Wait = nil
				next.ObservedAt = a100at(6)
				next.Kind = "phase"
				if kind == "new_resume" {
					next.Kind = "resume"
				}
				d.Items = append(d.Items, ExecutionCoverageItem{Boundary: &next})
			case "open_activity":
				w.Rows[0].Intervals = append(w.Rows[0].Intervals, WorkflowInterval{Kind: "activity_open", AttemptID: "current", Start: a100at(2)})
			case "new_actor_activity":
				w.Rows[0].Intervals = append(w.Rows[0].Intervals, WorkflowInterval{Kind: "activity_open", AttemptID: "other", Start: a100at(6)})
			case "completed":
				w.Current.Phase = "completed"
			case "review":
				w.Current.Phase = "controller_review"
			}
			before, _ := json.Marshal(w.Rows)
			workflowAttachReportedWait(&w, d)
			after, _ := json.Marshal(w.Rows)
			if (w.Current.ReportedWait != nil) != (kind == "valid") {
				t.Fatalf("%s: %+v", kind, w.Current)
			}
			if w.Measurement.ObservedWallMillis != 1234 || string(before) != string(after) || d.Items[0].End != nil {
				t.Fatal("current wait fabricated duration or changed source")
			}
			if kind == "valid" {
				if w.Current.Phase != "reported_wait" || w.Current.NextOwner != "/root/controller" || !w.Current.ReportedWait.ObservedAt.Equal(waitAt) {
					t.Fatal(w.Current)
				}
				d.Items[0].End = &now
				workflowAttachReportedWait(&w, d)
				if w.Current.ReportedWait != nil || w.Current.Phase == "reported_wait" {
					t.Fatal("closed wait remained current")
				}
			}
		})
	}
}

func TestB5WorkflowJoinsRegistrarOperationToExactHandoffActor(t *testing.T) {
	_, at := workflowFixture()
	end := at(2)
	w := Workflow{TaskID: "T", Rows: []WorkflowRow{
		{ID: "registrar-path", Role: "registrar", AgentID: "/root/registrar", RoleFacts: []WorkflowRoleFact{{ID: "prepared", Source: "handoff_journal", AttemptID: "exact-one"}}},
	}}
	items := []ExecutionCoverageItem{
		{Role: "registrar", NativeID: "one", AttemptID: "exact-one", OperationID: "registration", TaskIDs: []string{"T"}, Category: "closed_operation", Start: at(1), End: &end, Boundary: &runtimeobs.OperationBoundary{Provider: "codex"}},
		{Role: "registrar", NativeID: "one", AttemptID: "resumed-one", OperationID: "second", TaskIDs: []string{"T"}, Category: "open_start", Start: at(3), Boundary: &runtimeobs.OperationBoundary{Provider: "codex"}},
		{Role: "registrar", NativeID: "two", AttemptID: "exact-two", OperationID: "registration", TaskIDs: []string{"T"}, Category: "open_start", Start: at(1), Boundary: &runtimeobs.OperationBoundary{Provider: "codex"}},
	}
	workflowAttachOperationIntervals(&w, ExecutionCoverage{Items: items})
	if len(w.Rows) != 2 || w.Rows[0].AgentID != "one" || len(w.Rows[0].RoleFacts) != 1 || len(w.Rows[0].Intervals) != 2 ||
		w.Rows[1].AgentID != "two" || len(w.Rows[1].RoleFacts) != 0 || len(w.Rows[1].Intervals) != 1 {
		t.Fatalf("registrar operation rows = %+v", w.Rows)
	}
	for _, row := range w.Rows {
		for _, v := range row.Intervals {
			if v.Measured || v.DurationMillis != nil {
				t.Fatalf("operation counted as Activity: %+v", v)
			}
		}
	}
}

func TestExecutionCoverageUsesReceiptClockBeforeAttribution(t *testing.T) {
	project := t.TempDir()
	base := time.Date(2026, 12, 2, 23, 0, 0, 0, time.UTC)
	start := runtimeobs.OperationBoundary{
		Key: "start", OperationID: "op", Provider: "codex", Role: "worker", NativeID: "native", AttemptID: "attempt",
		ThreadID: "thread", Kind: "start", Phase: "targeted_test", Source: "current_native_boundary",
		TaskIDs: []string{"T"}, AssignmentID: "assignment", MeasurementScope: "task", Evidence: "test",
	}
	end := start
	end.Key, end.Kind = "end", "end"
	for i, b := range []*runtimeobs.OperationBoundary{&start, &end} {
		row, err := runtimeobs.PrepareOperationBoundary(*b, base.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
		*b = row
	}
	ack := end.ObservedAt.Add(10 * time.Millisecond)
	failed := ack.Add(time.Second)
	record := func(r runtimeobs.CollectionReceipt) {
		t.Helper()
		if _, err := runtimeobs.RecordCollectionReceipt(project, r); err != nil {
			t.Fatal(err)
		}
	}
	record(runtimeobs.BoundaryCollectionReceipt(start, "ack", "", base))
	record(runtimeobs.BoundaryCollectionReceipt(end, "pending", "", end.ObservedAt))
	receipt := runtimeobs.BoundaryCollectionReceipt(end, "ack", "", ack)
	record(receipt)
	record(receipt) // Exact duplicate delivery leaves one proof.
	record(runtimeobs.BoundaryCollectionReceipt(end, "failed", "later append failed", failed))
	// Same-time opposing states are ambiguous regardless of file order.
	record(runtimeobs.BoundaryCollectionReceipt(end, "ack", "", failed))
	retry := end
	retry.ObservedAt = failed.Add(time.Second)
	record(runtimeobs.BoundaryCollectionReceipt(retry, "pending", "", retry.ObservedAt))
	record(runtimeobs.BoundaryCollectionReceipt(end, "ack", "", retry.ObservedAt.Add(time.Millisecond)))

	for _, tc := range []struct {
		label    string
		now      time.Time
		measured bool
		failures int
	}{
		{"pre-ack", ack.Add(-time.Nanosecond), false, 0},
		{"equal-ack", ack, true, 0},
		{"conflicting", failed, false, 1},
		{"pending-retry", retry.ObservedAt, false, 1},
		{"exact-ack-retry", retry.ObservedAt.Add(time.Millisecond), true, 1},
		{"reverse-to-pre-ack", ack.Add(-time.Nanosecond), false, 0},
	} {
		t.Run(tc.label, func(t *testing.T) {
			records, err := runtimeobs.ReadCollectionReceiptsAsOf(project, tc.now)
			got := readExecutionCoverage("T", Workflow{}, []runtimeobs.OperationBoundary{start, end}, nil, records, err, tc.now)
			failures, measured := 0, false
			for _, item := range got.Items {
				if item.Category == "collection_failure" {
					failures++
				}
				if item.MeasurementScope == "task" {
					measured = true
					if item.DurationMillis == nil || *item.DurationMillis != 1000 {
						t.Fatalf("receipt latency changed operation duration: %+v", item)
					}
				}
			}
			if failures != tc.failures || measured != tc.measured {
				t.Fatalf("failures=%d measured=%v: %+v", failures, measured, got)
			}
		})
	}

	// A syntactically valid receipt for a different boundary payload must
	// never satisfy its key, even at a later observation time.
	wrong := end
	wrong.AssignmentID = "other-assignment"
	foreignAt := retry.ObservedAt.Add(time.Second)
	record(runtimeobs.BoundaryCollectionReceipt(wrong, "ack", "", foreignAt))
	receipts, err := runtimeobs.ReadCollectionReceiptsAsOf(project, foreignAt)
	got := readExecutionCoverage("T", Workflow{}, []runtimeobs.OperationBoundary{start, end}, nil, receipts, err, foreignAt)
	for _, item := range got.Items {
		if item.MeasurementScope == "task" {
			t.Fatal("incompatible acknowledgment verified", item)
		}
	}
}

func TestT3ActivityPairUsesProviderTimeAndBothAcknowledgments(t *testing.T) {
	base := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	start, end := base.Add(time.Second), base.Add(3*time.Second)
	firstObserved, lastObserved := base.Add(6*time.Second), base.Add(7*time.Second)
	ackAt := base.Add(8 * time.Second)
	first := runtimeobs.OperationBoundary{ID: "provider-start", Key: "start", Kind: "start", OperationID: "t3-tool:test",
		Provider: "codex", NativeID: "native", AttemptID: "attempt", ThreadID: "thread", NativeRunID: "run",
		NativeAttemptID: "native-attempt", NativeItemID: "tool", ActorPath: "/root/controller/snorlax",
		Role: "reviewer", TaskIDs: []string{"A-112"}, AssignmentID: "review-assignment",
		ObservedAt: firstObserved, SourceAt: &start, Source: runtimeobs.T3ActivitySource, MeasurementScope: "task"}
	last := first
	last.ID, last.Kind, last.Key, last.ObservedAt, last.SourceAt = "provider-end", "end", "end", lastObserved, &end
	rows := []runtimeobs.OperationBoundary{first, last}
	receipts := []runtimeobs.CollectionReceipt{
		{ID: "a", Key: "boundary:" + first.ID, Status: "ack", At: firstObserved, Boundary: &first},
		{ID: "b", Key: "boundary:" + last.ID, Status: "ack", At: ackAt, Boundary: &last},
	}
	for _, tc := range []struct {
		cutoff time.Time
		want   string
	}{
		{ackAt.Add(-time.Nanosecond), ""},
		{ackAt, "task"},
	} {
		eligible := []runtimeobs.CollectionReceipt{receipts[0]}
		if !receipts[1].At.After(tc.cutoff) {
			eligible = receipts
		}
		detail := readExecutionCoverage("A-112", Workflow{}, rows, nil, eligible, nil, tc.cutoff)
		item := detail.Items[0]
		if item.MeasurementScope != tc.want {
			t.Fatalf("cutoff %v: got %q, want %q (%+v)", tc.cutoff, item.MeasurementScope, tc.want, item)
		}
		if tc.want != "" && (!item.Start.Equal(start) || !item.End.Equal(end) || *item.DurationMillis != 2000) {
			t.Fatalf("provider endpoints must determine duration: %+v", item)
		}
	}
	for _, change := range []func(*runtimeobs.OperationBoundary){
		func(b *runtimeobs.OperationBoundary) { b.NativeRunID = "retry" },
		func(b *runtimeobs.OperationBoundary) { b.ActorPath = "/root/controller/pairi" },
		func(b *runtimeobs.OperationBoundary) { b.AssignmentID = "author-assignment" },
		func(b *runtimeobs.OperationBoundary) { b.TaskIDs = []string{"A-113"} },
	} {
		wrong := last
		change(&wrong)
		view := BuildExecutionCoverage("A-112", []runtimeobs.OperationBoundary{first, wrong}, Workflow{}, nil)
		if view.Items[0].MeasurementScope != "" {
			t.Fatal("mismatched provider evidence measured")
		}
	}
}

func TestExecutionCoverageRequiresAcknowledgedWaitAndResume(t *testing.T) {
	start := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	wait := runtimeobs.OperationBoundary{ID: "wait-boundary", Key: "wait", Kind: "wait", Provider: "codex",
		NativeID: "native", AttemptID: "attempt", ThreadID: "thread", Role: "worker", OperationID: "op",
		TaskIDs: []string{"A-116"}, ObservedAt: start, Wait: &runtimeobs.BoundaryWait{Scope: "actor",
			Reason: "Awaiting independent result", ExpectedEvent: "review", NextOwner: "reviewer",
			LastEvidence: "handoff acknowledged", ResumeCondition: "Receive review result"}}
	resume := wait
	resume.ID, resume.Key, resume.Kind, resume.Wait = "resume-boundary", "resume", "resume", nil
	resume.RelatedID, resume.ObservedAt = wait.ID, start.Add(time.Second)
	acks := []runtimeobs.CollectionReceipt{
		{ID: "wait-ack", Key: "boundary:" + wait.ID, Status: "ack", At: wait.ObservedAt, Boundary: &wait},
		{ID: "resume-ack", Key: "boundary:" + resume.ID, Status: "ack", At: resume.ObservedAt, Boundary: &resume},
	}
	for _, tc := range []struct {
		acked int
		want  string
	}{{0, "unknown"}, {1, "unknown"}, {2, "evidenced_wait"}} {
		items := readExecutionCoverage("A-116", Workflow{}, []runtimeobs.OperationBoundary{wait, resume}, nil,
			acks[:tc.acked], nil, resume.ObservedAt).Items
		if len(items) == 0 || items[0].Category != tc.want || (items[0].DurationMillis != nil) != (tc.acked == 2) {
			t.Fatalf("%d ACKs gave %+v, want %s", tc.acked, items, tc.want)
		}
	}
}

func TestHandoffCompletedSwitchIsNotControllerStop(t *testing.T) {
	start := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	controller := Event{TaskID: "A-116", AgentID: "controller", RuntimeAttemptID: "controller-run",
		Role: RoleController, Type: Handoff, EventID: "handoff-start", Action: Start,
		OccurredAt: start, TimingBasis: PhaseParticipation}
	switched := controller
	switched.EventID, switched.Type, switched.Action = "handoff-switch", Other, Switch
	switched.PhaseEvent, switched.OccurredAt = "handoff_completed", start.Add(time.Second)
	summary := Summarize("A-116", []Event{controller, switched})
	if summary.OpenActivities != 1 || summary.ObservedWallMillis != 0 || len(summary.Participation) != 1 ||
		!summary.Participation[0].EndedAt.Equal(switched.OccurredAt) {
		t.Fatalf("handoff switch should leave Controller phase open: %+v", summary)
	}
	stop := switched
	stop.EventID, stop.Action, stop.PhaseEvent = "controller-stop", Stop, "phase_completed"
	stop.OccurredAt = start.Add(2 * time.Second)
	summary = Summarize("A-116", []Event{controller, switched, stop})
	if summary.OpenActivities != 0 || len(summary.Participation) != 2 ||
		!summary.Participation[1].EndedAt.Equal(stop.OccurredAt) {
		t.Fatalf("only the actual stop should end Controller participation: %+v", summary)
	}
}
