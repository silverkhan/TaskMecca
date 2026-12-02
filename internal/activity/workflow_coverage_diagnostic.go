package activity

import (
	"sort"
	"time"
)

// These are read-only accounting dimensions. State evidence is never an
// instrumentation success or a substitute for closed Activity.
type WorkflowParticipation struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Basis  string    `json:"basis"`
	Status string    `json:"status"`
}
type WorkflowCoverageDiagnostic struct {
	Scope                    string                    `json:"scope"`
	StateCoveredMillis       int64                     `json:"state_covered_ms"`
	UnaccountedStateMillis   int64                     `json:"unaccounted_state_ms"`
	ClosedActivityWallMillis int64                     `json:"closed_activity_wall_ms"`
	InstrumentationStatus    string                    `json:"instrumentation_status"`
	Findings                 []WorkflowRecoveryFinding `json:"findings"`
}
type WorkflowRecoveryFinding struct {
	TaskID                 string                `json:"task_id"`
	ActorID                string                `json:"actor_id,omitempty"`
	AttemptID              string                `json:"attempt_id,omitempty"`
	OperationID            string                `json:"operation_id,omitempty"`
	Start                  time.Time             `json:"start"`
	End                    time.Time             `json:"end"`
	Status                 string                `json:"status"`
	LastSuccessfulBoundary *time.Time            `json:"last_successful_boundary,omitempty"`
	Cause                  string                `json:"cause"`
	Owner                  string                `json:"owner"`
	ResumeCondition        string                `json:"resume_condition"`
	Evidence               []WorkflowGapEvidence `json:"evidence"`
}

func participationGap(start, end time.Time, status string) WorkflowGap {
	return WorkflowGap{Start: start, End: end, Kind: "participation_boundary", Status: status, Evidence: []WorkflowGapEvidence{{Source: "participation_bounds", ObservedAt: start, Reason: "Outside observed participation bounds; absence or inactivity is not established"}}}
}
func workflowClipMeasurement(m *Measurement, in WorkflowInput, events []Event, axis WorkflowAxis) {
	m.RawAgentTimeMillis = in.Summary.AgentTimeMillis
	if axis.Start == nil || axis.End == nil {
		return
	}
	segments := []Segment{}
	for _, s := range in.Summary.Segments {
		// A closed zero-length Activity is measured evidence, even at either
		// task boundary. It contributes no time, but must not become absence.
		// Keep clipInterval strict for positive intervals and state coverage.
		if s.StartedAt.Equal(s.EndedAt) && !s.StartedAt.Before(*axis.Start) && !s.EndedAt.After(*axis.End) {
			s.DurationMillis = 0
			segments = append(segments, s)
			continue
		}
		if x, ok := clipInterval(s.StartedAt, s.EndedAt, *axis.Start, *axis.End); ok {
			s.StartedAt = x.start
			s.EndedAt = x.end
			s.DurationMillis = x.end.Sub(x.start).Milliseconds()
			segments = append(segments, s)
		}
	}
	m.Activity = metric(events, segments, func(Role, Type) bool { return true })
	m.Worker = metric(events, segments, func(r Role, _ Type) bool { return r == RoleWorker })
	m.Controller = metric(events, segments, func(r Role, _ Type) bool { return r == RoleController || r == RoleSubController })
	m.Registrar = metric(events, segments, func(r Role, _ Type) bool { return r == RoleRegistrar })
	m.Review = metric(events, segments, func(r Role, t Type) bool {
		return r == RoleReviewer || t == ControllerReview || t == ControllerReReview
	})
	m.Tests = metric(events, segments, workflowTestType)
	m.AgentTimeMillis = 0
	for _, s := range segments {
		m.AgentTimeMillis += s.DurationMillis
	}
	m.OutsideTaskMillis = m.RawAgentTimeMillis - m.AgentTimeMillis
}

func workflowTestType(_ Role, typ Type) bool {
	return typ == TargetedTest || typ == FullRegression || typ == BuildCheck
}

// Derive verification timing from projected measured intervals, where source
// identity, round membership and conflicting operation spans are resolved.
func workflowMeasureTests(w *Workflow) {
	if w.Axis.Start == nil || w.Axis.End == nil || w.Measurement.Status == "conflict" {
		return
	}
	type actor struct{ role, id string }
	type bucket map[actor]map[timingInterval]bool
	add := func(b bucket, a actor, span timingInterval) {
		if b[a] == nil {
			b[a] = map[timingInterval]bool{}
		}
		b[a][span] = true
	}
	summarize := func(b bucket) MeasuredMetric {
		out := MeasuredMetric{Status: "observed"}
		var ms int64
		for _, ranges := range b {
			spans := make([]timingInterval, 0, len(ranges))
			for span := range ranges {
				spans = append(spans, span)
			}
			out.SegmentCount += len(spans)
			ms += unionDuration(spans)
		}
		out.Millis = &ms
		return out
	}
	const unknown = -1
	total := bucket{}
	byRole := map[string]bucket{}
	byRound := map[int]bucket{}
	byRoundRole := map[int]map[string]bucket{}
	for _, row := range w.Rows {
		a := actor{row.Role, row.AgentID}
		for _, v := range row.Intervals {
			if !v.Measured || v.End == nil || !workflowTestType(Role(row.Role), Type(v.Type)) {
				continue
			}
			span, ok := clipInterval(v.Start, *v.End, *w.Axis.Start, *w.Axis.End)
			if !ok {
				if !v.Start.Equal(*v.End) || v.Start.Before(*w.Axis.Start) || v.Start.After(*w.Axis.End) {
					continue
				}
				span = timingInterval{v.Start, *v.End}
			}
			round := unknown
			if v.Round != nil {
				round = *v.Round
			}
			if byRole[row.Role] == nil {
				byRole[row.Role] = bucket{}
			}
			if byRound[round] == nil {
				byRound[round] = bucket{}
				byRoundRole[round] = map[string]bucket{}
			}
			if byRoundRole[round][row.Role] == nil {
				byRoundRole[round][row.Role] = bucket{}
			}
			add(total, a, span)
			add(byRole[row.Role], a, span)
			add(byRound[round], a, span)
			add(byRoundRole[round][row.Role], a, span)
		}
	}
	if len(total) == 0 {
		return
	}
	m := &w.Measurement
	computed := summarize(total)
	computed.EventCount = m.Tests.EventCount
	m.Tests = computed
	m.TestTimingByRole = make(map[string]MeasuredMetric, len(byRole))
	for role, b := range byRole {
		m.TestTimingByRole[role] = summarize(b)
	}
	numbers := make([]int, 0, len(byRound))
	for round := range byRound {
		numbers = append(numbers, round)
	}
	sort.Ints(numbers)
	m.TestTimingByRound = make([]WorkflowRoundTestTiming, 0, len(numbers))
	for _, round := range numbers {
		entry := WorkflowRoundTestTiming{Total: summarize(byRound[round]), Roles: map[string]MeasuredMetric{}}
		if round != unknown {
			entry.Round = &round
		}
		for role, b := range byRoundRole[round] {
			entry.Roles[role] = summarize(b)
		}
		m.TestTimingByRound = append(m.TestTimingByRound, entry)
	}
}

// Keep the historical Activity-only calculation when there are no new,
// task-attributed operation pairs. For mixed sources, union time per actor
// before counting agent time and union all actors for task wall time.
func workflowIncludeMeasuredOperations(w *Workflow, segments []Segment) {
	axis := w.Axis
	if axis.ElapsedMillis == nil || w.Measurement.Status == "conflict" {
		return
	}
	m := &w.Measurement
	type bucket struct {
		actors map[string][]timingInterval
		count  int
	}
	buckets := map[*MeasuredMetric]*bucket{}
	rawActors := map[string][]timingInterval{}
	wall := []timingInterval{}
	add := func(role Role, typ Type, agent string, start, end time.Time) {
		key := string(role) + "\x00" + agent
		if end.After(start) {
			rawActors[key] = append(rawActors[key], timingInterval{start, end})
		}
		v, ok := clipInterval(start, end, *axis.Start, *axis.End)
		if !ok {
			return
		}
		wall = append(wall, v)
		metrics := []*MeasuredMetric{&m.Activity}
		switch role {
		case RoleWorker:
			metrics = append(metrics, &m.Worker)
		case RoleRegistrar:
			metrics = append(metrics, &m.Registrar)
		case RoleController, RoleSubController:
			metrics = append(metrics, &m.Controller)
		}
		if role == RoleReviewer || typ == ControllerReview || typ == ControllerReReview {
			metrics = append(metrics, &m.Review)
		}
		for _, metric := range metrics {
			if buckets[metric] == nil {
				buckets[metric] = &bucket{actors: map[string][]timingInterval{}}
			}
			entry := buckets[metric]
			entry.actors[key] = append(entry.actors[key], v)
			entry.count++
		}
	}
	for _, row := range w.Rows {
		for _, v := range row.Intervals {
			if v.Measured && v.MeasurementScope != "" && v.End != nil {
				add(Role(row.Role), Type(v.Type), v.SessionID, v.Start, *v.End)
			}
		}
	}
	if len(wall) == 0 {
		return
	}
	for _, s := range segments {
		add(s.Role, s.Type, s.AgentID, s.StartedAt, s.EndedAt)
	}
	for metric, entry := range buckets {
		var ms int64
		for _, spans := range entry.actors {
			ms += unionDuration(spans)
		}
		metric.Millis = &ms
		metric.Status = "observed"
		metric.SegmentCount = entry.count
	}
	m.AgentTimeMillis = *m.Activity.Millis
	m.RawAgentTimeMillis = 0
	for _, spans := range rawActors {
		m.RawAgentTimeMillis += unionDuration(spans)
	}
	m.OutsideTaskMillis = m.RawAgentTimeMillis - m.AgentTimeMillis
	m.ObservedWallMillis = unionDuration(wall)
	unknown := *axis.ElapsedMillis - m.ObservedWallMillis
	m.UnmeasuredMillis = &unknown
	m.Status = "observed"
	if unknown > 0 {
		m.Status = "partial"
	}
	if *axis.ElapsedMillis > 0 {
		pct := float64(m.ObservedWallMillis) * 100 / float64(*axis.ElapsedMillis)
		m.CoveragePercent = &pct
	}
	w.Unmeasured = []WorkflowGap{}
	cursor := *axis.Start
	for _, span := range wall {
		if span.start.After(cursor) {
			w.Unmeasured = append(w.Unmeasured, WorkflowGap{Start: cursor, End: span.start, Kind: "activity_unmeasured"})
		}
		if span.end.After(cursor) {
			cursor = span.end
		}
	}
	if cursor.Before(*axis.End) {
		w.Unmeasured = append(w.Unmeasured, WorkflowGap{Start: cursor, End: *axis.End, Kind: "activity_unmeasured"})
	}
}
func workflowDiagnoseCoverage(w *Workflow) {
	d := WorkflowCoverageDiagnostic{Scope: "task_axis_state_evidence_separate_from_closed_activity", ClosedActivityWallMillis: w.Measurement.ObservedWallMillis, InstrumentationStatus: "not_established", Findings: []WorkflowRecoveryFinding{}}
	for i := range w.Rows {
		workflowRowMeasurement(&w.Rows[i], w.Axis)
	}
	if w.Axis.Start == nil || w.Axis.End == nil || w.Axis.ElapsedMillis == nil {
		w.Coverage = d
		return
	}
	known := []timingInterval{}
	for _, r := range w.Rows {
		for _, v := range r.Intervals {
			if v.End != nil && (v.Measured || v.Kind == "operation_execution") {
				if x, ok := clipInterval(v.Start, *v.End, *w.Axis.Start, *w.Axis.End); ok {
					known = append(known, x)
				}
			}
		}
	}
	for _, g := range w.Unmeasured {
		if g.Status == "confirmed_wait" || g.Status == "native_observed" {
			if x, ok := clipInterval(g.Start, g.End, *w.Axis.Start, *w.Axis.End); ok {
				known = append(known, x)
			}
		}
	}
	// Explicit operation waits keep their own meaning and provenance. They
	// cover state only, never measured phase Activity; overlaps are unioned.
	for _, role := range w.Reporting.Roles {
		if role.ExecutionCoverage == nil {
			continue
		}
		for _, item := range role.ExecutionCoverage.Items {
			if item.Category == "evidenced_wait" && item.Boundary != nil && item.Boundary.Wait.Evidenced() && item.End != nil {
				if x, ok := clipInterval(item.Start, *item.End, *w.Axis.Start, *w.Axis.End); ok {
					known = append(known, x)
				}
			}
		}
	}
	sort.Slice(known, func(i, j int) bool { return known[i].start.Before(known[j].start) })
	d.StateCoveredMillis = unionDuration(known)
	d.UnaccountedStateMillis = *w.Axis.ElapsedMillis - d.StateCoveredMillis
	if d.UnaccountedStateMillis < 0 {
		d.UnaccountedStateMillis = 0
	}
	// Findings retain sub-millisecond boundaries, including historical 491.949ms.
	for _, r := range w.Rows {
		for _, g := range r.Gaps {
			if g.Status == "before_participation" || g.Status == "after_participation" || g.Status == "confirmed_wait" {
				continue
			}
			f := WorkflowRecoveryFinding{TaskID: w.TaskID, ActorID: r.AgentID, Start: g.Start, End: g.End, Status: g.Status, Cause: "unknown", Owner: r.Role, ResumeCondition: "Report the next actual phase with exact task/actor/attempt; retry acknowledged collection failure without backfilling historical Activity", Evidence: g.Evidence}
			for _, e := range g.Evidence {
				if e.AttemptID != "" {
					f.AttemptID = e.AttemptID
				}
				if g.Status == "collection_failed" && e.Source != "activity_ledger" {
					f.Cause = e.Reason
				}
			}
			for _, v := range r.Intervals {
				if v.End != nil && !v.End.After(g.Start) && (f.LastSuccessfulBoundary == nil || v.End.After(*f.LastSuccessfulBoundary)) {
					at := *v.End
					f.LastSuccessfulBoundary = &at
				}
			}
			d.Findings = append(d.Findings, f)
		}
	}
	// Task gaps may precede every known actor. Keep them explicit and unattributed.
	for _, g := range w.Unmeasured {
		if g.Status == "unmeasured" || g.Status == "collection_failed" {
			d.Findings = append(d.Findings, WorkflowRecoveryFinding{TaskID: w.TaskID, Start: g.Start, End: g.End, Status: g.Status, Cause: "unknown", Owner: "controller", ResumeCondition: "Collect exact source/actor boundary; historical cause remains unknown until demonstrated", Evidence: g.Evidence})
		}
	}
	w.Coverage = d
}

func workflowRowMeasurement(row *WorkflowRow, axis WorkflowAxis) {
	reasons := map[string]bool{}
	intervals := []timingInterval{}
	measured := false
	verifiedSession := row.SessionIdentity != nil && row.SessionIdentity.Status == "verified"
	for _, v := range row.Intervals {
		switch {
		case v.Measured && v.End != nil:
			measured = true
			if v.MeasurementScope == "registration_item" || axis.Start == nil || axis.End == nil {
				// Registration can start before the task lifecycle clock exists.
				intervals = append(intervals, timingInterval{v.Start, *v.End})
			} else if x, ok := clipInterval(v.Start, *v.End, *axis.Start, *axis.End); ok {
				intervals = append(intervals, x)
			}
		case v.MeasurementScope == "registration_batch":
			reasons["shared_batch_operation"] = true
			verifiedSession = true
		case v.Kind == "operation_unreported" || v.Kind == "activity_unreported" || (v.End == nil && (v.Kind == "operation_execution" || v.Kind == "activity_open")):
			reasons["missing_end"] = true
		case v.MeasurementIssue != "":
			reasons[v.MeasurementIssue] = true
		case v.Kind == "operation_execution":
			reasons["operation_unattributed"] = true
		case v.Scope == PhaseParticipation:
			reasons["phase_participation_only"] = true
		case v.Kind == "native_observed":
			reasons["native_observation_only"] = true
		}
	}
	for _, fact := range row.RoleFacts {
		if fact.AttemptID == "" {
			reasons["execution_unlinked"] = true
		}
	}
	if !measured && len(row.RoleFacts) > 0 && !verifiedSession {
		reasons["session_unlinked"] = true
	}
	for _, gap := range row.Gaps {
		switch gap.Status {
		case "collection_failed":
			reasons["collection_failed"] = true
		case "unmeasured", "native_observed":
			if measured {
				reasons["partially_measured"] = true
			}
		}
	}
	if !measured && len(row.Intervals) == 0 && len(row.RoleFacts) > 0 {
		reasons["facts_only"] = true
	}
	if !measured && len(reasons) == 0 {
		return
	}
	coverage := &WorkflowActivityMeasurement{Status: "unmeasured", Reasons: []string{}}
	if measured {
		ms := unionDuration(intervals)
		row.ObservedActivityMillis = &ms
		coverage.Status = "measured"
		if len(reasons) > 0 {
			coverage.Status = "partial"
		}
	}
	for reason := range reasons {
		coverage.Reasons = append(coverage.Reasons, reason)
	}
	sort.Strings(coverage.Reasons)
	row.ActivityMeasurement = coverage
}
