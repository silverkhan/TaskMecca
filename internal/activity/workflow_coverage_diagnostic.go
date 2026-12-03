package activity

import (
	"sort"
	"strings"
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

// Use corroborated session identity for every measurement source. A raw
// reporter string is never used to join different verified sessions.
func workflowMeasurementActor(row WorkflowRow) string {
	if s := row.SessionIdentity; s != nil && s.Status == "verified" {
		return row.Role + "\x00session\x00" + s.Provider + "\x00" + s.NativeID
	}
	if strings.HasPrefix(row.ID, "operation|") {
		return row.Role + "\x00" + row.ID
	}
	return row.Role + "\x00reporter\x00" + row.AgentID
}

const workflowUnknownRound = -1

type verificationRoundSpan struct {
	timingInterval
	round int
}

type verificationRoundEvidence struct {
	row, interval int
	verificationRoundSpan
}

func verificationRoundNumber(round *int) int {
	if round == nil {
		return workflowUnknownRound
	}
	return *round
}

func verificationRoundPointer(round int) *int {
	if round == workflowUnknownRound {
		return nil
	}
	return &round
}

// Attribute half-open spans to the common round of their active evidence.
// Equal-time endpoints are applied together, so adjacency never creates a conflict.
func workflowPartitionVerificationRounds(evidence []verificationRoundEvidence) []verificationRoundSpan {
	type endpoint struct {
		at           time.Time
		round, delta int
	}
	points := make([]endpoint, 0, len(evidence)*2)
	for _, e := range evidence {
		points = append(points, endpoint{e.start, e.round, 1}, endpoint{e.end, e.round, -1})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].at.Before(points[j].at) })
	active := map[int]int{}
	var spans []verificationRoundSpan
	for i := 0; i < len(points); {
		at := points[i].at
		for i < len(points) && points[i].at.Equal(at) {
			p := points[i]
			active[p.round] += p.delta
			if active[p.round] == 0 {
				delete(active, p.round)
			}
			i++
		}
		if i == len(points) || len(active) == 0 {
			continue
		}
		round := workflowUnknownRound
		if len(active) == 1 {
			for n := range active {
				round = n
			}
		}
		end := points[i].at
		if n := len(spans); n > 0 && spans[n-1].round == round && spans[n-1].end.Equal(at) {
			spans[n-1].end = end
		} else {
			spans = append(spans, verificationRoundSpan{timingInterval{at, end}, round})
		}
	}
	return spans
}

// Use the same partitions for the time subtotals and the filtered intervals.
// Full evidence remains on the parent interval, even when only part is
// attributable to a round.
func workflowResolveTestRounds(w *Workflow) map[string][]verificationRoundSpan {
	byActor := map[string][]verificationRoundEvidence{}
	for i, row := range w.Rows {
		for j, v := range row.Intervals {
			if !workflowMeasuredTest(row, v) || !v.End.After(v.Start) {
				continue
			}
			round := verificationRoundNumber(v.Round)
			for _, r := range w.Rounds {
				if r.Number > 0 && r.StartedAt.After(v.Start) && r.StartedAt.Before(*v.End) {
					round = workflowUnknownRound
					break
				}
			}
			actor := workflowMeasurementActor(row)
			byActor[actor] = append(byActor[actor], verificationRoundEvidence{i, j, verificationRoundSpan{timingInterval{v.Start, *v.End}, round}})
		}
	}
	partitions := make(map[string][]verificationRoundSpan, len(byActor))
	changed := make([]bool, len(w.Rows))
	for actor, evidence := range byActor {
		spans := workflowPartitionVerificationRounds(evidence)
		partitions[actor] = spans
		for _, e := range evidence {
			first := sort.Search(len(spans), func(i int) bool { return spans[i].end.After(e.start) })
			v := &w.Rows[e.row].Intervals[e.interval]
			if !spans[first].end.Before(e.end) {
				if n := spans[first].round; verificationRoundNumber(v.Round) != n {
					v.Round = verificationRoundPointer(n)
					v.RoundStatus = roundStatus(v.Round)
					changed[e.row] = true
				}
				continue
			}
			v.RoundStatus = "multiple"
			for _, span := range spans[first:] {
				part, ok := clipInterval(span.start, span.end, e.start, e.end)
				if !ok {
					break
				}
				v.RoundSpans = append(v.RoundSpans, WorkflowIntervalRoundSpan{
					Start: part.start, End: part.end, Round: verificationRoundPointer(span.round),
					DurationMillis: part.end.Sub(e.start).Milliseconds() - part.start.Sub(e.start).Milliseconds(),
				})
			}
			changed[e.row] = true
		}
	}
	for i, rebuild := range changed {
		if !rebuild {
			continue
		}
		row := &w.Rows[i]
		row.Rounds = nil
		for _, v := range row.Intervals {
			if len(v.RoundSpans) == 0 {
				row.Rounds = workflowAppendRound(row.Rounds, v.Round, v.RoundStatus)
			}
			for _, part := range v.RoundSpans {
				row.Rounds = workflowAppendRound(row.Rounds, part.Round, roundStatus(part.Round))
			}
		}
		for _, f := range row.RoleFacts {
			row.Rounds = workflowAppendRound(row.Rounds, f.Round, f.RoundStatus)
		}
		row.Round, row.RoundStatus = row.Rounds[0].Round, row.Rounds[0].Status
		if len(row.Rounds) > 1 {
			row.Round, row.RoundStatus = nil, "multiple"
		}
	}
	return partitions
}

func workflowMeasuredTest(row WorkflowRow, v WorkflowInterval) bool {
	return v.Measured && v.End != nil && workflowTestType(Role(row.Role), Type(v.Type))
}

func workflowClipMeasuredSpan(start, end time.Time, axis WorkflowAxis) (timingInterval, bool) {
	if start.Equal(end) && !start.Before(*axis.Start) && !start.After(*axis.End) {
		return timingInterval{start.UTC(), end.UTC()}, true
	}
	span, ok := clipInterval(start, end, *axis.Start, *axis.End)
	return timingInterval{span.start.UTC(), span.end.UTC()}, ok
}

type workflowMeasuredSpans map[string]map[timingInterval]struct{}

func (b workflowMeasuredSpans) add(actor string, span timingInterval) {
	if b[actor] == nil {
		b[actor] = map[timingInterval]struct{}{}
	}
	b[actor][span] = struct{}{}
}

func (b workflowMeasuredSpans) metric(events int) MeasuredMetric {
	out := MeasuredMetric{Status: "observed", EventCount: events}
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

// Derive verification timing from projected measured intervals, where source
// identity, round membership and conflicting operation spans are resolved.
func workflowMeasureTests(w *Workflow) {
	partitions := workflowResolveTestRounds(w)
	if w.Axis.Start == nil || w.Axis.End == nil || w.Measurement.Status == "conflict" {
		return
	}
	total := workflowMeasuredSpans{}
	byRole := map[string]workflowMeasuredSpans{}
	byRound := map[int]*WorkflowRoundTestTiming{}
	addRound := func(round int, role string, millis int64) {
		entry := byRound[round]
		if entry == nil {
			entry = &WorkflowRoundTestTiming{Round: verificationRoundPointer(round), Roles: map[string]MeasuredMetric{}}
			byRound[round] = entry
		}
		add := func(m MeasuredMetric) MeasuredMetric {
			if m.Millis == nil {
				m.Millis = new(int64)
			}
			*m.Millis += millis
			m.SegmentCount++
			m.Status = "observed"
			return m
		}
		entry.Total = add(entry.Total)
		entry.Roles[role] = add(entry.Roles[role])
	}
	type zeroMeasurement struct {
		actor string
		at    time.Time
		round int
	}
	zero := map[zeroMeasurement]bool{}
	actorRoles := map[string]string{}
	for _, row := range w.Rows {
		a := workflowMeasurementActor(row)
		actorRoles[a] = row.Role
		for _, v := range row.Intervals {
			if !workflowMeasuredTest(row, v) {
				continue
			}
			span, ok := workflowClipMeasuredSpan(v.Start, *v.End, w.Axis)
			if !ok {
				continue
			}
			if byRole[row.Role] == nil {
				byRole[row.Role] = workflowMeasuredSpans{}
			}
			total.add(a, span)
			byRole[row.Role].add(a, span)
			if !span.end.After(span.start) {
				point := zeroMeasurement{a, span.start, verificationRoundNumber(v.Round)}
				if !zero[point] {
					addRound(point.round, row.Role, 0)
					zero[point] = true
				}
			}
		}
	}
	for actor, spans := range partitions {
		var componentStart, previousEnd time.Time
		for _, v := range spans {
			span, ok := workflowClipMeasuredSpan(v.start, v.end, w.Axis)
			if !ok {
				continue
			}
			if !span.start.Equal(previousEnd) {
				componentStart = span.start
			}
			// Use the same truncation as the total for each continuous
			// measured range. Independently rounded pieces could lose time.
			ms := span.end.Sub(componentStart).Milliseconds() - span.start.Sub(componentStart).Milliseconds()
			addRound(v.round, actorRoles[actor], ms)
			previousEnd = span.end
		}
	}
	if len(total) == 0 {
		return
	}
	m := &w.Measurement
	m.Tests = total.metric(m.Tests.EventCount)
	m.TestTimingByRole = make(map[string]MeasuredMetric, len(byRole))
	for role, b := range byRole {
		m.TestTimingByRole[role] = b.metric(0)
	}
	numbers := make([]int, 0, len(byRound))
	for round := range byRound {
		numbers = append(numbers, round)
	}
	sort.Ints(numbers)
	m.TestTimingByRound = make([]WorkflowRoundTestTiming, 0, len(numbers))
	for _, round := range numbers {
		m.TestTimingByRound = append(m.TestTimingByRound, *byRound[round])
	}
}

// Preserve historical Activity-only calculations where there is no verified
// session or measured operation. Otherwise use the same actor and ranges as
// the projected rows, including reported Activity and observed operations.
func workflowIncludeMeasuredOperations(w *Workflow) {
	axis := w.Axis
	if axis.ElapsedMillis == nil || w.Measurement.Status == "conflict" {
		return
	}
	m := &w.Measurement
	buckets := map[*MeasuredMetric]workflowMeasuredSpans{}
	rawActors := map[string][]timingInterval{}
	wall := []timingInterval{}
	add := func(role Role, typ Type, key string, start, end time.Time) {
		if end.After(start) {
			rawActors[key] = append(rawActors[key], timingInterval{start, end})
		}
		v, ok := workflowClipMeasuredSpan(start, end, axis)
		if !ok {
			return
		}
		if v.end.After(v.start) {
			wall = append(wall, v)
		}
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
				buckets[metric] = workflowMeasuredSpans{}
			}
			buckets[metric].add(key, v)
		}
	}
	qualified := false
	for _, row := range w.Rows {
		verified := row.SessionIdentity != nil && row.SessionIdentity.Status == "verified"
		actor := workflowMeasurementActor(row)
		for _, v := range row.Intervals {
			if v.Measured && v.End != nil {
				qualified = qualified || verified || v.MeasurementScope != ""
				add(Role(row.Role), Type(v.Type), actor, v.Start, *v.End)
			}
		}
	}
	if !qualified || len(buckets) == 0 {
		return
	}
	for metric, spans := range buckets {
		*metric = spans.metric(metric.EventCount)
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
		case v.PhaseStatus != "":
			reasons[v.PhaseStatus] = true
		case v.Kind == "operation_unreported":
			reasons["missing_terminal_report"] = true
		case v.End == nil && v.Kind == "operation_execution":
			reasons["phase_end_unverified"] = true
		case v.MeasurementIssue != "":
			reasons[v.MeasurementIssue] = true
		case v.Kind == "operation_execution":
			reasons["operation_unattributed"] = true
		case v.Scope == PhaseParticipation:
			reasons["phase_participation_only"] = true
		case v.Kind == "native_observed":
			reasons["native_observation_only"] = true
		case v.Kind == "execution_report":
			reasons["execution_report_only"] = true
		case v.Kind == "handoff_review":
			reasons["review_report_only"] = true
		}
	}
	for _, fact := range row.RoleFacts {
		if (fact.Kind == "assigned" && fact.AuthorAttemptID == "") || (fact.Kind != "assigned" && fact.AttemptID == "") {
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
