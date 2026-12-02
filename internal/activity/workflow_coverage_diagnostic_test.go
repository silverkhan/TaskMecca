package activity

import (
	"encoding/json"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
	"os"
	"testing"
	"time"
)

func TestWorkflowVerificationTimingByActorAndRound(t *testing.T) {
	at := a100at
	start, end := at(0), at(20)
	initial, rework := 0, 1
	interval := func(typ Type, lo, hi int, round *int) WorkflowInterval {
		end := at(hi)
		return WorkflowInterval{Type: string(typ), Start: at(lo), End: &end, Round: round, Measured: true}
	}
	test := interval(TargetedTest, 1, 6, &initial)
	open := interval(TargetedTest, 7, 9, &initial)
	open.End = nil
	rejected := interval(BuildCheck, 7, 9, &initial)
	rejected.Measured = false
	w := Workflow{Axis: WorkflowAxis{Start: &start, End: &end}, Rows: []WorkflowRow{
		{Role: "worker", AgentID: "same-worker", Intervals: []WorkflowInterval{
			test, test, interval(BuildCheck, 3, 7, &initial), interval(FullRegression, 10, 12, &rework),
			interval(TargetedTest, 16, 17, nil), interval(Implementation, 1, 20, &initial), open, rejected,
		}},
		{Role: "reviewer", AgentID: "different", Intervals: []WorkflowInterval{interval(TargetedTest, 4, 6, &initial)}},
		{Role: "controller", AgentID: "zero", Intervals: []WorkflowInterval{interval(BuildCheck, 14, 14, &rework)}},
	}}
	w.Measurement.Tests.EventCount = 3
	workflowMeasureTests(&w)
	m := w.Measurement
	assertMillis := func(metric MeasuredMetric, expected int64) {
		t.Helper()
		if metric.Millis == nil || *metric.Millis != expected {
			t.Fatalf("metric %+v, want %d ms", metric, expected)
		}
	}
	assertMillis(m.Tests, 11000)
	if m.Tests.SegmentCount != 6 || m.Tests.EventCount != 3 {
		t.Fatalf("duplicated segment or lost event count: %+v", m.Tests)
	}
	assertMillis(m.TestTimingByRole["worker"], 9000)
	assertMillis(m.TestTimingByRole["controller"], 0)
	assertMillis(m.TestTimingByRound[0].Total, 1000)
	assertMillis(m.TestTimingByRound[1].Total, 8000)
	assertMillis(m.TestTimingByRound[1].Roles["reviewer"], 2000)
	assertMillis(m.TestTimingByRound[2].Roles["controller"], 0)
	if m.TestTimingByRound[0].Round != nil || m.TestTimingByRole["registrar"].Millis != nil {
		t.Fatal("unknown round or absent role assigned a measurement")
	}
}

func TestWorkflowMeasuredTotalsUseVerifiedActorAcrossSources(t *testing.T) {
	start, end, elapsed := a100at(0), a100at(10), int64(10000)
	interval := func(lo, hi int, scope string) WorkflowInterval {
		end := a100at(hi)
		return WorkflowInterval{Type: string(TargetedTest), Start: a100at(lo), End: &end, Measured: true, MeasurementScope: scope}
	}
	session := func(native string) *WorkflowSessionIdentity {
		return &WorkflowSessionIdentity{Status: "verified", Provider: "codex", NativeID: native}
	}
	w := Workflow{Axis: WorkflowAxis{Start: &start, End: &end, ElapsedMillis: &elapsed}, Rows: []WorkflowRow{
		{Role: "worker", AgentID: "native-one", SessionIdentity: session("native-one"), Intervals: []WorkflowInterval{interval(2, 6, "task")}},
		{Role: "worker", AgentID: "/root/controller/worker", SessionIdentity: session("native-one"), Intervals: []WorkflowInterval{interval(1, 4, "")}},
		{Role: "worker", AgentID: "t3-thread-alias", SessionIdentity: session("native-one"), Intervals: []WorkflowInterval{interval(2, 6, "")}},
		{Role: "worker", AgentID: "/root/controller/worker", SessionIdentity: session("native-two"), Intervals: []WorkflowInterval{interval(2, 6, "")}},
		{Role: "worker", AgentID: "/root/controller/worker", Intervals: []WorkflowInterval{interval(3, 4, "")}},
	}}
	workflowIncludeMeasuredOperations(&w)
	workflowMeasureTests(&w)
	for _, m := range []MeasuredMetric{w.Measurement.Activity, w.Measurement.Worker, w.Measurement.Tests, w.Measurement.TestTimingByRole["worker"]} {
		if m.Millis == nil || *m.Millis != 10000 || m.SegmentCount != 4 {
			t.Fatalf("verified aliases or distinct sessions miscounted: %+v", m)
		}
	}
	if m := w.Measurement; m.ObservedWallMillis != 5000 || m.AgentTimeMillis != 10000 || m.RawAgentTimeMillis != 10000 || m.OutsideTaskMillis != 0 {
		t.Fatalf("incorrect task wall or agent totals: %+v", m)
	}
}

func TestWorkflowVerificationRoundsConserveCoverage(t *testing.T) {
	start, end := a100at(0), a100at(20)
	r0, r1, r2 := 0, 1, 2
	span := func(id string, lo, hi int, round *int) WorkflowInterval {
		end := a100at(hi)
		return WorkflowInterval{ID: id, Type: string(BuildCheck), Start: a100at(lo), End: &end, Round: round, RoundStatus: roundStatus(round), Measured: true}
	}
	for _, reversed := range []bool{false, true} {
		test := []WorkflowInterval{
			span("starts at boundary", 10, 12, &r2),
			span("ends at boundary", 8, 10, &r1),
			span("straddles", 4, 6, &r0),
			span("native observation with unknown round", 4, 6, nil),
			span("partial overlap", 6, 8, &r1),
			span("unlinked round evidence", 7, 8, nil),
		}
		if reversed {
			for i, j := 0, len(test)-1; i < j; i, j = i+1, j-1 {
				test[i], test[j] = test[j], test[i]
			}
		}
		w := Workflow{
			Axis:   WorkflowAxis{Start: &start, End: &end},
			Rounds: []WorkRound{{Number: 0, StartedAt: start}, {Number: 1, StartedAt: a100at(5)}, {Number: 2, StartedAt: a100at(10)}},
			Rows: []WorkflowRow{
				{Role: "worker", AgentID: "one", Intervals: test},
				{Role: "worker", AgentID: "two", Intervals: []WorkflowInterval{span("distinct actor", 6, 8, &r1)}},
			},
		}
		workflowMeasureTests(&w)
		for _, v := range w.Rows[0].Intervals {
			if v.ID == "partial overlap" {
				if len(v.RoundSpans) != 2 || !v.Start.Equal(a100at(6)) || !v.End.Equal(a100at(8)) ||
					v.RoundSpans[0].Round == nil || *v.RoundSpans[0].Round != r1 ||
					!v.RoundSpans[0].End.Equal(a100at(7)) || v.RoundSpans[1].Round != nil || v.RoundStatus != "multiple" {
					t.Fatalf("partial attribution lost its known prefix or evidence: %+v", v)
				}
				continue
			}
			wantUnknown := v.ID != "starts at boundary" && v.ID != "ends at boundary"
			if (v.Round == nil) != wantUnknown {
				t.Fatalf("%s round = %v; want unknown=%v", v.ID, v.Round, wantUnknown)
			}
		}
		got := w.Measurement.TestTimingByRound
		if total := w.Measurement.Tests.Millis; total == nil || *total != 10000 ||
			len(got) != 3 || got[0].Round != nil || *got[0].Total.Millis != 3000 ||
			got[1].Round == nil || *got[1].Round != r1 || *got[1].Total.Millis != 5000 ||
			got[2].Round == nil || *got[2].Round != r2 || *got[2].Total.Millis != 2000 {
			t.Fatalf("round buckets did not partition measured coverage: %+v", got)
		}
	}
}

func TestVerificationRoundPartitionUsesOnlyOverlappingEvidence(t *testing.T) {
	evidence := func(lo, hi, round int) verificationRoundEvidence {
		return verificationRoundEvidence{verificationRoundSpan: verificationRoundSpan{timingInterval{a100at(lo), a100at(hi)}, round}}
	}
	unknown := workflowUnknownRound
	for _, tc := range []struct {
		name        string
		input, want [][3]int
	}{
		{"known prefix", [][3]int{{0, 4, 0}, {3, 7, unknown}}, [][3]int{{0, 3, 0}, {3, 7, unknown}}},
		{"known suffix", [][3]int{{0, 4, unknown}, {3, 7, 1}}, [][3]int{{0, 4, unknown}, {4, 7, 1}}},
		{"containment", [][3]int{{0, 7, 0}, {2, 4, unknown}}, [][3]int{{0, 2, 0}, {2, 4, unknown}, {4, 7, 0}}},
		{"known inside unknown", [][3]int{{0, 7, unknown}, {2, 4, 1}}, [][3]int{{0, 7, unknown}}},
		{"adjacency and gap", [][3]int{{0, 2, 0}, {2, 4, 1}, {5, 6, 0}}, [][3]int{{0, 2, 0}, {2, 4, 1}, {5, 6, 0}}},
		{"chain", [][3]int{{0, 4, 0}, {3, 6, unknown}, {5, 9, 1}, {8, 11, 1}}, [][3]int{{0, 3, 0}, {3, 6, unknown}, {6, 11, 1}}},
		{"different known claims", [][3]int{{0, 4, 0}, {3, 7, 1}}, [][3]int{{0, 3, 0}, {3, 4, unknown}, {4, 7, 1}}},
		{"duplicate records", [][3]int{{0, 6, 0}, {0, 6, 0}, {0, 6, unknown}}, [][3]int{{0, 6, unknown}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for offset := range tc.input {
				var input []verificationRoundEvidence
				for i := range tc.input {
					v := tc.input[(offset+i)%len(tc.input)]
					input = append(input, evidence(v[0], v[1], v[2]))
				}
				got := workflowPartitionVerificationRounds(input)
				if len(got) != len(tc.want) {
					t.Fatalf("partition length = %d, want %d", len(got), len(tc.want))
				}
				for i, v := range tc.want {
					want := evidence(v[0], v[1], v[2]).verificationRoundSpan
					if !got[i].start.Equal(want.start) || !got[i].end.Equal(want.end) || got[i].round != want.round {
						t.Fatalf("partition[%d] = %+v, want %+v", i, got[i], want)
					}
				}
			}
		})
	}
}

func TestVerificationRoundMillisConserveSubmillisecondOverlap(t *testing.T) {
	start := a100at(0)
	end := start.Add(3 * time.Millisecond)
	bound := func(us int) time.Time { return start.Add(time.Duration(us) * time.Microsecond) }
	r0 := 0
	span := func(lo, hi int, round *int) WorkflowInterval {
		end := bound(hi)
		return WorkflowInterval{Type: string(BuildCheck), Start: bound(lo), End: &end, Round: round, Measured: true}
	}
	w := Workflow{Axis: WorkflowAxis{Start: &start, End: &end}, Rows: []WorkflowRow{
		{Role: "worker", AgentID: "one", Intervals: []WorkflowInterval{span(0, 2000, &r0), span(1500, 3000, nil)}},
	}}
	workflowMeasureTests(&w)
	got := w.Measurement.TestTimingByRound
	if *w.Measurement.Tests.Millis != 3 || len(got) != 2 || *got[0].Total.Millis != 2 || *got[1].Total.Millis != 1 {
		t.Fatalf("submillisecond split did not conserve reported time: %+v", got)
	}
}

func TestA102StateUnionAdmitsOnlyCompleteWaitEvidence(t *testing.T) {
	start, end := a100at(0), a100at(30)
	waitEnd, operationEnd := a100at(10), a100at(20)
	elapsed := int64(30000)
	for _, complete := range []bool{false, true} {
		wait := &runtimeobs.BoundaryWait{Scope: "task_next_stage", Reason: "fixture result pending", ExpectedEvent: "fixture_report", NextOwner: "controller", LastEvidence: "fixture_dispatch_ack", ResumeCondition: "actual report arrives"}
		if !complete {
			wait.LastEvidence = ""
		}
		detail := ExecutionCoverage{Items: []ExecutionCoverageItem{{Category: "evidenced_wait", Start: start, End: &waitEnd, Boundary: &runtimeobs.OperationBoundary{Wait: wait}}}}
		w := Workflow{TaskID: "fixture-state-union", Axis: WorkflowAxis{Start: &start, End: &end, ElapsedMillis: &elapsed}, Rows: []WorkflowRow{{Intervals: []WorkflowInterval{{Kind: "operation_execution", Start: a100at(5), End: &operationEnd}}}}, Unmeasured: []WorkflowGap{{Start: a100at(15), End: end, Status: "native_observed"}}, Reporting: ReportingCoverage{Roles: []RoleReportingCoverage{{Role: "controller", ExecutionCoverage: &detail}}}}
		workflowDiagnoseCoverage(&w)
		want := int64(5000)
		if complete {
			want = 0
		}
		if w.Coverage.UnaccountedStateMillis != want || w.Coverage.ClosedActivityWallMillis != 0 || w.Coverage.InstrumentationStatus != "not_established" {
			t.Fatalf("wait state fabricated Activity or double counted: complete=%v %+v", complete, w.Coverage)
		}
	}
}

func a100at(second int) time.Time { return time.Date(2026, 11, 24, 0, 0, second, 0, time.UTC) }

func TestA100MeasuredZeroWithinTaskAxisKeepsMetricEvidence(t *testing.T) {
	for _, tc := range []struct {
		name         string
		second       int
		wantMeasured bool
	}{
		{"beforeTask", -1, false},
		{"atRegistration", 0, true},
		{"insideTask", 5, true},
		{"atCompletion", 10, true},
		{"afterTask", 11, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := []Event{
				{EventID: "zero-start", TaskID: "T", Role: RoleWorker, AgentID: "worker", RuntimeAttemptID: "run", Action: Start, Type: Implementation, OccurredAt: a100at(tc.second)},
				{EventID: "zero-stop", TaskID: "T", Role: RoleWorker, AgentID: "worker", RuntimeAttemptID: "run", Action: Stop, Type: Implementation, OccurredAt: a100at(tc.second)},
			}
			summary := Summarize("T", events)
			before, _ := json.Marshal(summary)
			w := SummarizeWorkflow(WorkflowInput{TaskID: "T", Events: events, Summary: summary,
				Facts: []LifecycleFact{{EventID: "registered", TaskID: "T", Kind: "registered", OccurredAt: a100at(0)}, {EventID: "completed", TaskID: "T", Kind: "completed", OccurredAt: a100at(10)}}, Now: a100at(20)})
			for _, m := range []MeasuredMetric{w.Measurement.Activity, w.Measurement.Worker} {
				if m.EventCount != 2 || (m.Millis != nil) != tc.wantMeasured {
					t.Fatalf("zero/absence confused: %+v", m)
				}
				if tc.wantMeasured && (*m.Millis != 0 || m.SegmentCount != 1 || m.Status != "observed") {
					t.Fatalf("measured zero lost: %+v", m)
				}
				if !tc.wantMeasured && m.SegmentCount != 0 {
					t.Fatalf("outside zero measured: %+v", m)
				}
			}
			if w.Measurement.AgentTimeMillis != 0 || w.Measurement.RawAgentTimeMillis != 0 || w.Measurement.OutsideTaskMillis != 0 || w.Measurement.ObservedWallMillis != 0 {
				t.Fatal("zero fabricated duration", w.Measurement)
			}
			after, _ := json.Marshal(summary)
			if string(before) != string(after) {
				t.Fatal("raw segment mutated")
			}
		})
	}
}
func TestA100SeparateParticipationStateAndActivity(t *testing.T) {
	start, end := a100at(0), a100at(60)
	elapsed := int64(60000)
	vEnd := a100at(30)
	w := Workflow{TaskID: "A-100-fixture", Axis: WorkflowAxis{Start: &start, End: &end, ElapsedMillis: &elapsed}, Measurement: Measurement{ObservedWallMillis: 10000}, Rows: []WorkflowRow{{ID: "actor", Role: "worker", AgentID: "native", Intervals: []WorkflowInterval{{ID: "phase", Kind: "activity", Start: a100at(20), End: &vEnd, Measured: true}}, Gaps: []WorkflowGap{{Start: a100at(30), End: a100at(40), Status: "native_observed", Evidence: []WorkflowGapEvidence{{AttemptID: "run", Source: "t3"}}}}}}, Unmeasured: []WorkflowGap{{Start: start, End: a100at(20), Status: "native_observed"}, {Start: a100at(30), End: end, Status: "native_observed"}}}
	workflowDiagnoseCoverage(&w)
	if w.Coverage.StateCoveredMillis != 60000 || w.Coverage.UnaccountedStateMillis != 0 || w.Coverage.ClosedActivityWallMillis != 10000 || w.Coverage.InstrumentationStatus != "not_established" {
		t.Fatalf("dimensions collapsed: %+v", w.Coverage)
	}
	if len(w.Coverage.Findings) != 1 || w.Coverage.Findings[0].TaskID != w.TaskID || w.Coverage.Findings[0].ActorID != "native" || w.Coverage.Findings[0].Cause != "unknown" || w.Coverage.Findings[0].AttemptID != "run" || !w.Coverage.Findings[0].LastSuccessfulBoundary.Equal(vEnd) {
		t.Fatal(w.Coverage)
	}
}
func TestA100CompletionClipsWithoutErasingSource(t *testing.T) {
	start, end := a100at(0), a100at(60)
	s := Segment{TaskID: "T", Role: RoleController, StartedAt: a100at(50), EndedAt: a100at(70), DurationMillis: 20000}
	in := WorkflowInput{Summary: Summary{AgentTimeMillis: 20000, Segments: []Segment{s}}}
	m := Measurement{}
	workflowClipMeasurement(&m, in, nil, WorkflowAxis{Start: &start, End: &end})
	if m.AgentTimeMillis != 10000 || m.RawAgentTimeMillis != 20000 || m.OutsideTaskMillis != 10000 || *m.Controller.Millis != 10000 || in.Summary.Segments[0].EndedAt != a100at(70) {
		t.Fatal(m, in)
	}
}
func TestA100HistoricalFixtureBoundariesRemainExact(t *testing.T) {
	raw, err := os.ReadFile("../../tests/fixtures/workflow/b653-a96-regression-a100.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Samples []struct {
			SHA256   string   `json:"sha256"`
			Workflow Workflow `json:"workflow"`
			Summary  Summary  `json:"summary"`
		}
		A96Gaps []WorkflowGap `json:"a96_gaps"`
	}
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Samples) != 3 || len(f.A96Gaps) != 8 {
		t.Fatal("missing historical samples/gaps")
	}
	for _, s := range f.Samples {
		if len(s.SHA256) != 64 || len(s.Workflow.Rows) == 0 {
			t.Fatal("missing immutable source proof")
		}
		before := s.Workflow.Measurement.ObservedWallMillis
		workflowDiagnoseCoverage(&s.Workflow)
		if s.Workflow.Measurement.ObservedWallMillis != before || s.Workflow.Coverage.InstrumentationStatus != "not_established" {
			t.Fatal("historical relabel")
		}
	}
	a96 := f.Samples[2]
	m := a96.Workflow.Measurement
	workflowClipMeasurement(&m, WorkflowInput{Summary: a96.Summary}, nil, a96.Workflow.Axis)
	if m.RawAgentTimeMillis != 2175786 || m.OutsideTaskMillis != 67124 || m.AgentTimeMillis != 2108662 {
		t.Fatalf("A96 after-task Activity lost or counted on task axis: %+v", m)
	}
	gap := f.A96Gaps[7]
	if gap.End.Sub(gap.Start) != 491949*time.Microsecond {
		t.Fatal("short historical gap erased", gap)
	}
}
