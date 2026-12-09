package activity

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/handoffjournal"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

// Workflow is an additive read model. These observations never write Activity
// events, assign work, authorize execution or reconcile the Control Tower.
type Workflow struct {
	ReviewProgress *WorkflowReviewProgress    `json:"review_progress,omitempty"`
	Coverage       WorkflowCoverageDiagnostic `json:"coverage_diagnostic"`
	RuntimeTiming  RuntimeTiming              `json:"runtime_timing"`
	Version        int                        `json:"version"`
	TaskID         string                     `json:"task_id"`
	ComputedAt     time.Time                  `json:"computed_at"`
	Axis           WorkflowAxis               `json:"axis"`
	Lifecycle      LifecycleCoverage          `json:"lifecycle"`
	Measurement    Measurement                `json:"measurement"`
	Current        WorkflowCurrent            `json:"current"`
	Rounds         []WorkRound                `json:"rounds"`
	Rows           []WorkflowRow              `json:"rows"`
	Unmeasured     []WorkflowGap              `json:"unmeasured_intervals"`
	Reporting      ReportingCoverage          `json:"reporting"`
	Snapshot       map[string]any             `json:"control_snapshot"`
}
type WorkflowAxis struct {
	Start          *time.Time `json:"start,omitempty"`
	End            *time.Time `json:"end,omitempty"`
	Basis          string     `json:"basis"`
	BoundaryStatus string     `json:"boundary_status"`
	ElapsedMillis  *int64     `json:"elapsed_ms,omitempty"`
	Open           bool       `json:"open"`
}
type MeasuredMetric struct {
	Status       string `json:"status"`
	Millis       *int64 `json:"duration_ms,omitempty"`
	EventCount   int    `json:"event_count"`
	SegmentCount int    `json:"segment_count"`
}
type Measurement struct {
	TestTimingByRole   map[string]MeasuredMetric `json:"test_timing_by_role,omitempty"`
	TestTimingByRound  []WorkflowRoundTestTiming `json:"test_timing_by_round,omitempty"`
	RawAgentTimeMillis int64                     `json:"raw_agent_time_ms"`
	OutsideTaskMillis  int64                     `json:"outside_task_activity_ms"`
	Status             string                    `json:"status"`
	Activity           MeasuredMetric            `json:"activity"`
	Worker             MeasuredMetric            `json:"worker"`
	Controller         MeasuredMetric            `json:"controller"`
	Registrar          MeasuredMetric            `json:"registrar"`
	Review             MeasuredMetric            `json:"review"`
	Tests              MeasuredMetric            `json:"tests"`
	ObservedWallMillis int64                     `json:"observed_wall_ms"`
	AgentTimeMillis    int64                     `json:"agent_time_ms"`
	UnmeasuredMillis   *int64                    `json:"unmeasured_ms,omitempty"`
	CoveragePercent    *float64                  `json:"coverage_percent,omitempty"`
}

type WorkflowRoundTestTiming struct {
	Round *int                      `json:"round"`
	Total MeasuredMetric            `json:"total"`
	Roles map[string]MeasuredMetric `json:"roles"`
}
type WorkflowCurrent struct {
	ReportedWait       *WorkflowReportedWait `json:"reported_wait,omitempty"`
	IndependentReviews []WorkflowReviewActor `json:"independent_reviews,omitempty"`
	NextOwner          string                `json:"next_owner,omitempty"`
	Phase              string                `json:"phase"`
	Basis              string                `json:"basis"`
	PhaseStatus        string                `json:"phase_status,omitempty"`
	PhaseReportedType  string                `json:"phase_reported_type,omitempty"`
	PhaseReportedAt    *time.Time            `json:"phase_reported_at,omitempty"`
	ProcessingRole     string                `json:"processing_role,omitempty"`
	ProcessingAgent    string                `json:"processing_agent,omitempty"`
	AssignedWorker     string                `json:"assigned_worker,omitempty"`
	NextAction         string                `json:"next_action"`
	Round              *int                  `json:"round,omitempty"`
	RoundStatus        string                `json:"round_status"`
	HandoffID          string                `json:"handoff_id,omitempty"`
}
type WorkRound struct {
	Number              int       `json:"number"`
	Kind                string    `json:"kind"`
	StartedAt           time.Time `json:"started_at"`
	Basis               string    `json:"basis"`
	Reason              string    `json:"reason,omitempty"`
	RejectionEventID    string    `json:"rejection_event_id,omitempty"`
	HandoffID           string    `json:"handoff_id,omitempty"`
	PreviousRound       *int      `json:"previous_round,omitempty"`
	AssignmentIDs       []string  `json:"assignment_ids"`
	AttemptIDs          []string  `json:"attempt_ids"`
	HandoffIDs          []string  `json:"handoff_ids"`
	Commits             []string  `json:"commits"`
	VerificationResults []string  `json:"verification_results"`
}
type WorkflowNameEvidence struct {
	AttemptID string `json:"attempt_id"`
	AgentPath string `json:"agent_path"`
	Status    string `json:"status"`
}

// WorkflowRoundScope preserves the source work-round inside a session row.
// A session identity never depends on a review/rework round.
type WorkflowRoundScope struct {
	Round  *int   `json:"round"`
	Status string `json:"status"`
}
type WorkflowRow struct {
	ActivityMeasurement    *WorkflowActivityMeasurement `json:"activity_measurement,omitempty"`
	Rounds                 []WorkflowRoundScope         `json:"rounds,omitempty"`
	Participation          *WorkflowParticipation       `json:"participation,omitempty"`
	SessionDisplay         *ReviewerPresentationEntry   `json:"session_display,omitempty"`
	SessionIdentity        *WorkflowSessionIdentity     `json:"session_identity,omitempty"`
	RoleFacts              []WorkflowRoleFact           `json:"role_facts"`
	Gaps                   []WorkflowGap                `json:"gaps"`
	NameEvidence           []WorkflowNameEvidence       `json:"name_evidence,omitempty"`
	DisplayName            string                       `json:"display_name,omitempty"`
	DisplayNameSource      string                       `json:"display_name_source,omitempty"`
	ObservedActivityMillis *int64                       `json:"observed_activity_ms,omitempty"`
	ID                     string                       `json:"id"`
	Role                   string                       `json:"role"`
	AgentID                string                       `json:"agent_id"`
	Round                  *int                         `json:"round,omitempty"`
	RoundStatus            string                       `json:"round_status"`
	Intervals              []WorkflowInterval           `json:"intervals"`
}

type WorkflowActivityMeasurement struct {
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
}
type WorkflowTerminalEvidence struct {
	SourceAt   *time.Time                `json:"source_at,omitempty"`
	ObservedAt time.Time                 `json:"observed_at"`
	Source     runtimeobs.EvidenceSource `json:"source"`
}

const (
	phaseOpen        = "current_open_phase"
	phaseSwitched    = "observed_phase_switch"
	phaseReportedEnd = "reported_phase_end"
	phaseMissingEnd  = "missing_terminal_report"
	phaseUnverified  = "phase_end_unverified"
)

type WorkflowInterval struct {
	PhaseStatus         string                    `json:"phase_status,omitempty"`
	MeasurementIssue    string                    `json:"measurement_issue,omitempty"`
	MeasurementScope    string                    `json:"measurement_scope,omitempty"`
	Round               *int                      `json:"round"`
	RoundStatus         string                    `json:"round_status,omitempty"`
	ExplanationOrigin   string                    `json:"explanation_origin,omitempty"`
	OperationID         string                    `json:"operation_id,omitempty"`
	Scope               string                    `json:"scope,omitempty"`
	Purpose             string                    `json:"purpose,omitempty"`
	PurposeVerified     bool                      `json:"purpose_verified,omitempty"`
	ContractSHA256      string                    `json:"contract_sha256,omitempty"`
	TaskRevision        string                    `json:"task_revision,omitempty"`
	Provider            string                    `json:"provider,omitempty"`
	SessionID           string                    `json:"session_id,omitempty"`
	RuntimeTerminal     *WorkflowTerminalEvidence `json:"runtime_terminal,omitempty"`
	EndEvidence         string                    `json:"end_evidence,omitempty"`
	EndEventID          string                    `json:"end_event_id,omitempty"`
	EndEvidenceSource   runtimeobs.EvidenceSource `json:"end_evidence_source,omitempty"`
	ID                  string                    `json:"id"`
	Kind                string                    `json:"kind"`
	Type                string                    `json:"type"`
	Start               time.Time                 `json:"start"`
	End                 *time.Time                `json:"end,omitempty"`
	Measured            bool                      `json:"measured"`
	DurationMillis      *int64                    `json:"duration_ms,omitempty"`
	AttemptID           string                    `json:"attempt_id,omitempty"`
	AssignmentID        string                    `json:"assignment_id,omitempty"`
	HandoffID           string                    `json:"handoff_id,omitempty"`
	Evidence            string                    `json:"evidence,omitempty"`
	Explanation         string                    `json:"explanation,omitempty"`
	ExplanationLanguage string                    `json:"explanation_language,omitempty"`
	Outcome             string                    `json:"outcome,omitempty"`
	Lane                int                       `json:"lane"`

	RoundSpans []WorkflowIntervalRoundSpan `json:"round_spans,omitempty"`
}

// WorkflowIntervalRoundSpan is a round's share of an observation. The
// enclosing interval retains the complete source endpoints and duration.
type WorkflowIntervalRoundSpan struct {
	Start          time.Time `json:"start"`
	End            time.Time `json:"end"`
	Round          *int      `json:"round"`
	DurationMillis int64     `json:"duration_ms"`
}

type WorkflowGap struct {
	Start    time.Time             `json:"start"`
	End      time.Time             `json:"end"`
	Kind     string                `json:"kind"`
	Status   string                `json:"status"`
	Evidence []WorkflowGapEvidence `json:"evidence"`
}
type ReportingCoverage struct {
	IndependentReviewsObserved *int                    `json:"independent_reviews_observed,omitempty"`
	Scope                      string                  `json:"scope"`
	Roles                      []RoleReportingCoverage `json:"roles"`
	Status                     string                  `json:"status"`
	ExpectedExecutions         int                     `json:"expected_executions"`
	ExecutionsWithoutActivity  int                     `json:"executions_without_activity"`
	ExpectedReviews            int                     `json:"expected_reviews"`
	ReviewsWithoutActivity     int                     `json:"reviews_without_activity"`
	Findings                   []ReportingFinding      `json:"findings"`
}
type ReportingFinding struct {
	Role          string `json:"role,omitempty"`
	Code          string `json:"code"`
	AttemptID     string `json:"attempt_id,omitempty"`
	AssignmentID  string `json:"assignment_id,omitempty"`
	HandoffID     string `json:"handoff_id,omitempty"`
	RequiredPhase string `json:"required_phase,omitempty"`
}
type WorkflowInput struct {
	Assignments                 []runtimeobs.Assignment // read-only corroboration for Controller assignment facts
	CollectionFailures          []WorkflowCollectionFailure
	ExecutionObservations       []runtimeobs.Attempt
	TaskID                      string
	Events                      []Event
	Summary                     Summary
	Facts                       []LifecycleFact
	Handoffs                    map[string]handoffjournal.Handoff
	HandoffRecords              []handoffjournal.Record // read-only journal snapshot; never dispatch/authorization input
	OperationalControllerNative string                  // exact task policy owner; presentation proof only
	SourceProject               string
	NativeProjectReceipts       map[string]runtimeobs.T3Receipt // separate read-only host proof; never overwrites persisted receipts
	Control                     map[string]any
	Now                         time.Time
}
type reviewBoundary struct {
	at                         time.Time
	id, handoff, reason, basis string
}

func metric(events []Event, segments []Segment, accept func(Role, Type) bool) MeasuredMetric {
	out := MeasuredMetric{Status: "not_recorded"}
	for _, e := range events {
		if accept(e.Role, e.Type) {
			out.EventCount++
		}
	}
	var ms int64
	for _, s := range segments {
		if accept(s.Role, s.Type) {
			out.SegmentCount++
			ms += s.DurationMillis
		}
	}
	if out.SegmentCount > 0 {
		out.Millis = &ms
		out.Status = "observed"
	} else if out.EventCount > 0 {
		out.Status = "partial"
	}
	return out
}
func workflowTime(s string) (time.Time, bool) {
	t, e := time.Parse(time.RFC3339Nano, s)
	return t, e == nil
}
func appendUnique(values []string, s string) []string {
	if s == "" {
		return values
	}
	for _, v := range values {
		if v == s {
			return values
		}
	}
	return append(values, s)
}
func roundNumber(at time.Time, bounds []reviewBoundary, known bool) *int {
	if !known {
		return nil
	}
	n := 0
	for _, b := range bounds {
		if b.at.After(at) {
			break
		}
		n++
	}
	return &n
}
func roundStatus(n *int) string {
	if n == nil {
		return "unclassified"
	}
	if *n == 0 {
		return "initial"
	}
	return "rework"
}

func SummarizeWorkflow(in WorkflowInput) Workflow {
	if in.Now.IsZero() {
		in.Now = time.Now().UTC()
	}
	events, _ := EffectiveEvents(in.Events)
	filtered := make([]Event, 0, len(events))
	for _, e := range events {
		if e.TaskID == in.TaskID {
			filtered = append(filtered, e)
		}
	}
	events = filtered
	w := Workflow{Version: 1, TaskID: in.TaskID, ComputedAt: in.Now, Rows: []WorkflowRow{}, Rounds: []WorkRound{}, Unmeasured: []WorkflowGap{}, Snapshot: map[string]any{}, Reporting: ReportingCoverage{Status: "not_expected", Findings: []ReportingFinding{}}}
	w.Lifecycle = SummarizeLifecycle(in.TaskID, in.Facts, in.Summary.Segments)
	w.Axis = WorkflowAxis{Start: w.Lifecycle.RegisteredAt, End: w.Lifecycle.CompletedAt, Basis: "registered_completed", BoundaryStatus: "complete"}
	if w.Axis.Start == nil {
		w.Axis.Start = in.Summary.FirstObservedAt
		w.Axis.Basis = "activity_only_incomplete"
		w.Axis.BoundaryStatus = "registration_missing"
	}
	for _, fact := range in.Facts {
		if !strings.EqualFold(fact.TaskID, in.TaskID) || !IsWorkNoteSource(fact.EvidenceSource) || fact.Kind != "started" {
			continue
		}
		if w.Axis.Start == nil || fact.OccurredAt.Before(*w.Axis.Start) || (fact.EvidenceSource == RootNoteSource && w.Axis.Basis != "root_reported_start") {
			at := fact.OccurredAt
			w.Axis.Start = &at
			w.Axis.Basis = "worker_reported_start"
			if fact.EvidenceSource == RootNoteSource { w.Axis.Basis = "root_reported_start" }
			w.Axis.BoundaryStatus = "reported"
		}
	}
	if w.Axis.End == nil && w.Axis.Start != nil {
		now := in.Now
		w.Axis.End = &now
		w.Axis.Open = true
		if w.Axis.Basis != "worker_reported_start" && w.Axis.Basis != "root_reported_start" {
			w.Axis.Basis = "registered_current"
		}
		if w.Lifecycle.RegisteredAt == nil && w.Axis.Basis != "worker_reported_start" && w.Axis.Basis != "root_reported_start" {
			w.Axis.Basis = "activity_only_incomplete"
		}
	}
	if w.Axis.Start == nil {
		w.Axis.BoundaryStatus = "unknown"
		w.Axis.Basis = "unknown"
	}
	if w.Axis.Start != nil && w.Axis.End != nil {
		if w.Axis.End.Before(*w.Axis.Start) {
			w.Axis.BoundaryStatus = "conflict"
		} else {
			ms := w.Axis.End.Sub(*w.Axis.Start).Milliseconds()
			w.Axis.ElapsedMillis = &ms
		}
	}
	m := Measurement{Activity: metric(events, in.Summary.Segments, func(Role, Type) bool { return true }), Worker: metric(events, in.Summary.Segments, func(r Role, _ Type) bool { return r == RoleWorker }), Controller: metric(events, in.Summary.Segments, func(r Role, _ Type) bool { return r == RoleController || r == RoleSubController }), Registrar: metric(events, in.Summary.Segments, func(r Role, _ Type) bool { return r == RoleRegistrar }), Review: metric(events, in.Summary.Segments, func(r Role, t Type) bool {
		return r == RoleReviewer || t == ControllerReview || t == ControllerReReview
	}), Tests: metric(events, in.Summary.Segments, workflowTestType), AgentTimeMillis: in.Summary.AgentTimeMillis}
	m.Status = m.Activity.Status
	measured := []timingInterval{}
	if w.Axis.ElapsedMillis != nil {
		for _, s := range in.Summary.Segments {
			if v, ok := clipInterval(s.StartedAt, s.EndedAt, *w.Axis.Start, *w.Axis.End); ok {
				measured = append(measured, v)
			}
		}
		m.ObservedWallMillis = unionDuration(measured)
		unknown := *w.Axis.ElapsedMillis - m.ObservedWallMillis
		m.UnmeasuredMillis = &unknown
		if *w.Axis.ElapsedMillis > 0 {
			pct := float64(m.ObservedWallMillis) * 100 / float64(*w.Axis.ElapsedMillis)
			m.CoveragePercent = &pct
		}
		if m.Activity.EventCount > 0 && unknown > 0 {
			m.Status = "partial"
		}
		sort.Slice(measured, func(i, j int) bool { return measured[i].start.Before(measured[j].start) })
		cursor := *w.Axis.Start
		for _, v := range measured {
			if v.start.After(cursor) {
				w.Unmeasured = append(w.Unmeasured, WorkflowGap{Start: cursor, End: v.start, Kind: "activity_unmeasured"})
			}
			if v.end.After(cursor) {
				cursor = v.end
			}
		}
		if cursor.Before(*w.Axis.End) {
			w.Unmeasured = append(w.Unmeasured, WorkflowGap{Start: cursor, End: *w.Axis.End, Kind: "activity_unmeasured"})
		}
	}
	if in.Summary.InvalidTransitions+in.Summary.InvalidCorrections+w.Lifecycle.InvalidFacts > 0 || w.Axis.BoundaryStatus == "conflict" {
		m.Status = "conflict"
	}
	workflowClipMeasurement(&m, in, events, w.Axis)
	w.Measurement = m
	w.RuntimeTiming = summarizeRuntimeTiming(in, w.Axis, w.Lifecycle)
	boundaries := reviewBoundaries(in.TaskID, events, in.Handoffs)
	handoffs := []handoffjournal.Handoff{}
	for _, h := range in.Handoffs {
		if h.TaskID == in.TaskID {
			handoffs = append(handoffs, h)
		}
	}
	sort.Slice(handoffs, func(i, j int) bool { return handoffs[i].PreparedAt < handoffs[j].PreparedAt })
	known := w.Lifecycle.RegisteredAt != nil || len(events) > 0
	if known {
		start := in.Now
		if w.Axis.Start != nil {
			start = *w.Axis.Start
		}
		w.Rounds = append(w.Rounds, WorkRound{Number: 0, Kind: "initial", StartedAt: start, Basis: "registered_or_reported_activity", AssignmentIDs: []string{}, AttemptIDs: []string{}, HandoffIDs: []string{}, Commits: []string{}, VerificationResults: []string{}})
		for i, b := range boundaries {
			prev := i
			w.Rounds = append(w.Rounds, WorkRound{Number: i + 1, Kind: "rework", StartedAt: b.at, Basis: b.basis, Reason: b.reason, RejectionEventID: b.id, HandoffID: b.handoff, PreviousRound: &prev, AssignmentIDs: []string{}, AttemptIDs: []string{}, HandoffIDs: []string{}, Commits: []string{}, VerificationResults: []string{}})
		}
	}
	rows := map[string]*WorkflowRow{}
	add := func(role, agent string, n *int, v WorkflowInterval) {
		label := "unknown"
		if n != nil {
			label = fmt.Sprint(*n)
		}
		key := role + "|" + agent + "|" + label
		row := rows[key]
		if row == nil {
			row = &WorkflowRow{ID: key, Role: role, AgentID: agent, Round: n, RoundStatus: roundStatus(n), Intervals: []WorkflowInterval{}}
			rows[key] = row
		}
		row.Intervals = append(row.Intervals, v)
		if v.Measured && v.DurationMillis != nil {
			if row.ObservedActivityMillis == nil {
				ms := int64(0)
				row.ObservedActivityMillis = &ms
			}
			*row.ObservedActivityMillis += *v.DurationMillis
		}
		if n != nil && *n < len(w.Rounds) {
			r := &w.Rounds[*n]
			r.AttemptIDs = appendUnique(r.AttemptIDs, v.AttemptID)
			r.AssignmentIDs = appendUnique(r.AssignmentIDs, v.AssignmentID)
			r.HandoffIDs = appendUnique(r.HandoffIDs, v.HandoffID)
		}
	}
	nativeByAttempt := map[string]string{}
	eventByStart := map[string]Event{}
	reviewOutcomeByEnd := map[string]string{}
	eventByActor := map[string][]Event{}
	eventByAttempt := map[string]int{}
	eventByHandoff := map[string]int{}
	for _, e := range events {
		if e.Action == Stop && e.ReviewOutcome != "" {
			reviewOutcomeByEnd[actorKey(e)+"|"+e.OccurredAt.Format(time.RFC3339Nano)] = e.ReviewOutcome
		}
		if e.Role == RoleWorker {
			eventByAttempt[e.RuntimeAttemptID]++
			nativeByAttempt[e.RuntimeAttemptID] = e.AgentID
		}
		if e.HandoffID != "" {
			if e.Role == RoleController {
				eventByHandoff[e.HandoffID+"|"+e.RuntimeAttemptID+"|"+e.AgentID]++
			}
		}
		eventByActor[actorKey(e)] = append(eventByActor[actorKey(e)], e)
		if e.Action == Start || e.Action == Switch {
			eventByStart[actorKey(e)+"|"+e.OccurredAt.Format(time.RFC3339Nano)] = e
		}
	}
	for _, s := range in.Summary.Segments {
		n := roundNumber(s.StartedAt, boundaries, known)
		end, ms := s.EndedAt, s.DurationMillis
		v := WorkflowInterval{ID: s.AttemptID + "|" + s.StartedAt.Format(time.RFC3339Nano), Kind: "activity", Type: string(s.Type), Start: s.StartedAt, End: &end, Measured: true, DurationMillis: &ms, AttemptID: s.AttemptID, Explanation: s.Explanation, ExplanationLanguage: s.ExplanationLanguage}
		if e, ok := eventByStart[string(s.Role)+"\x00"+s.AgentID+"\x00"+s.AttemptID+"|"+s.StartedAt.Format(time.RFC3339Nano)]; ok {
			v.ID = e.EventID
			v.AssignmentID = e.AssignmentID
			v.HandoffID = e.HandoffID
			v.Evidence = e.Evidence
			v.ExplanationOrigin = e.ExplanationOrigin
			v.ContractSHA256 = e.ContractSHA256
			v.TaskRevision = e.TaskRevision
			v.Provider = e.Provider
			v.SessionID = e.SessionID
		}

		if s.RunEvidence != nil {
			v.Outcome = s.RunEvidence.Result
			if n != nil && *n < len(w.Rounds) {
				r := &w.Rounds[*n]
				r.Commits = appendUnique(r.Commits, s.RunEvidence.GitSHA)
				r.VerificationResults = appendUnique(r.VerificationResults, s.RunEvidence.Result)
			}
		}
		if outcome := reviewOutcomeByEnd[string(s.Role)+"\x00"+s.AgentID+"\x00"+s.AttemptID+"|"+s.EndedAt.Format(time.RFC3339Nano)]; outcome != "" {
			v.Outcome = outcome
		}
		add(string(s.Role), s.AgentID, n, v)
	}
	for _, s := range in.Summary.Participation {
		n := roundNumber(s.StartedAt, boundaries, known)
		end := s.EndedAt
		status := phaseReportedEnd
		if s.endAction == Switch {
			status = phaseSwitched
		}
		v := WorkflowInterval{
			ID:   "participation|" + s.AttemptID + "|" + s.StartedAt.Format(time.RFC3339Nano),
			Kind: "execution_report", Type: string(s.Type), Start: s.StartedAt, End: &end,
			AttemptID: s.AttemptID, Scope: PhaseParticipation, PhaseStatus: status,
			Evidence:    "Typed phase reports establish participation boundaries",
			Explanation: s.Explanation, ExplanationLanguage: s.ExplanationLanguage,
		}
		if e, ok := eventByStart[string(s.Role)+"\x00"+s.AgentID+"\x00"+s.AttemptID+"|"+s.StartedAt.Format(time.RFC3339Nano)]; ok {
			v.ID = e.EventID
			v.AssignmentID, v.HandoffID, v.Provider, v.SessionID = e.AssignmentID, e.HandoffID, e.Provider, e.SessionID
		}
		add(string(s.Role), s.AgentID, n, v)
	}
	lookupPhaseAttempt := workflowPhaseAttempts(in)
	lookupTerminal := workflowTerminalBoundaryLookup(in)
	terminalFor := workflowTerminalLookup(in)
	addReportedPhase := func(start Event, terminal *Event) string {
		interval := WorkflowInterval{ID: start.EventID, Kind: "activity_open", Type: string(start.Type), Start: start.OccurredAt, AttemptID: start.RuntimeAttemptID, AssignmentID: start.AssignmentID, HandoffID: start.HandoffID, Evidence: start.Evidence, Explanation: start.Explanation, ExplanationLanguage: start.ExplanationLanguage}
		interval.ExplanationOrigin = start.ExplanationOrigin
		interval.ContractSHA256 = start.ContractSHA256
		interval.TaskRevision = start.TaskRevision
		interval.Provider = start.Provider
		interval.SessionID = start.SessionID
		boundary, verified := lookupTerminal(start.RuntimeAttemptID, "", start.AgentID, start.AssignmentID, start.OccurredAt)
		attempt, exact := lookupPhaseAttempt(start)
		verified = verified && exact
		interval.Scope = start.TimingBasis
		interval.PhaseStatus = phaseUnverified
		if exact && workflowReportedPhaseCurrent(in, attempt, start) {
			interval.PhaseStatus = phaseOpen
		}
		end := boundary.completedAt
		if terminal != nil {
			end = terminal.OccurredAt
			interval.EndEventID = terminal.EventID
			// The persisted closure fixes the endpoint. Its legacy source
			// field cannot identify which provider supplied that endpoint.
			verified = verified && boundary.completedAt.Equal(end)
		}
		if terminal != nil || verified {
			// Runtime end bounds the unknown interval; it is not a measured phase end.
			interval.Kind, interval.End, interval.EndEvidence = "activity_unreported", &end, "native_terminal"
			interval.PhaseStatus = phaseMissingEnd
			if verified {
				interval.EndEvidenceSource = boundary.source
				interval.RuntimeTerminal = workflowTerminalProvenance(in, start.RuntimeAttemptID, end, boundary.source)
			}
		}
		if interval.PhaseStatus == phaseUnverified && exact && !attempt.Terminal {
			interval.Evidence = "Last reported phase; current activity and phase end are unverified"
		}
		add(string(start.Role), start.AgentID, roundNumber(start.OccurredAt, boundaries, known), interval)
		return interval.PhaseStatus
	}
	latestWorker := (*Event)(nil)
	latestOpen := (*Event)(nil)
	latestCIWait := (*Event)(nil)
	latestUnverified := (*Event)(nil)
	newer := func(e, prior *Event) bool {
		return prior == nil || e.OccurredAt.After(prior.OccurredAt) ||
			(e.OccurredAt.Equal(prior.OccurredAt) && e.EventID < prior.EventID)
	}
	for _, history := range eventByActor {
		sort.SliceStable(history, func(i, j int) bool {
			a, b := history[i], history[j]
			if !a.OccurredAt.Equal(b.OccurredAt) {
				return a.OccurredAt.Before(b.OccurredAt)
			}
			if !a.RecordedAt.Equal(b.RecordedAt) {
				return a.RecordedAt.Before(b.RecordedAt)
			}
			return a.EventID < b.EventID
		})
		var open *Event
		for i := range history {
			e := &history[i]
			switch e.Action {
			case Start:
				if open == nil {
					open = e
				}
			case Switch:
				if open != nil && compatiblePhaseReports(*open, *e) {
					open = e
				}
			case Stop, Abandon:
				if open == nil || !compatiblePhaseReports(*open, *e) {
					continue
				}
				if e.Action == Abandon && e.Source == "runtime_terminal" {
					addReportedPhase(*open, e)
				}
				open = nil
			}
		}
		if open == nil {
			continue
		}
		status := addReportedPhase(*open, nil)
		if status == phaseOpen && newer(open, latestOpen) {
			latestOpen = open
		}
		if status == phaseUnverified && newer(open, latestUnverified) {
			latestUnverified = open
		}
		if status != phaseMissingEnd && (open.PhaseEvent == "external_ci_wait_started" || strings.EqualFold(open.ProposedType, "external_ci_wait")) && newer(open, latestCIWait) {
			latestCIWait = open
		}
		if open.Role == RoleWorker && (latestWorker == nil || open.OccurredAt.After(latestWorker.OccurredAt)) {
			latestWorker = open
		}
	}

	facts := []LifecycleFact{}
	for _, f := range in.Facts {
		if f.TaskID == in.TaskID {
			facts = append(facts, f)
		}
	}
	sort.Slice(facts, func(i, j int) bool { return facts[i].OccurredAt.Before(facts[j].OccurredAt) })
	type executionBoundary struct {
		at    time.Time
		basis string
	}
	reportsByAttempt := map[string][]executionBoundary{}
	for _, h := range handoffs {
		if h.SourceAttemptID == "" || (h.EventType != handoffjournal.EventWorkerDone && h.EventType != handoffjournal.EventWorkerBlocked) {
			continue
		}
		if at, ok := workflowTime(h.PreparedAt); ok && !at.After(in.Now) {
			reportsByAttempt[h.SourceAttemptID] = append(reportsByAttempt[h.SourceAttemptID], executionBoundary{at, string(h.EventType) + "_report"})
		}
	}
	terminalByAttempt := map[string]runtimeobs.Attempt{}
	ambiguousAttempts := map[string]bool{}
	for _, a := range in.ExecutionObservations {
		if _, ok := terminalByAttempt[a.AttemptID]; ok {
			ambiguousAttempts[a.AttemptID] = true
		}
		terminalByAttempt[a.AttemptID] = a
	}
	seenExec := map[string]bool{}
	seenExecutionReports := map[string]bool{}
	for _, f := range facts {
		if f.TaskID != in.TaskID || (f.Kind != "started" && f.Kind != "resumed") {
			continue
		}
		key := f.AttemptID
		if key == "" {
			key = f.EventID
		}
		if !seenExec[key] {
			seenExec[key] = true
			executionKey := f.AttemptID
			if executionKey == "" {
				executionKey = key
			}
			if !seenExecutionReports[executionKey] {
				seenExecutionReports[executionKey] = true
				w.Reporting.ExpectedExecutions++
				if f.AttemptID == "" || eventByAttempt[f.AttemptID] == 0 {
					w.Reporting.ExecutionsWithoutActivity++
					w.Reporting.Findings = append(w.Reporting.Findings, ReportingFinding{Code: "execution_activity_missing", AttemptID: f.AttemptID, AssignmentID: f.AssignmentID, RequiredPhase: "implementation_started"})
				}
			}
		}
		var end *time.Time
		endEvidence := "unobserved"
		reports := reportsByAttempt[f.AttemptID]
		j := sort.Search(len(reports), func(j int) bool { return !reports[j].at.Before(f.OccurredAt) })
		if j < len(reports) {
			at := reports[j].at
			end = &at
			endEvidence = reports[j].basis
		}
		var endSource runtimeobs.EvidenceSource
		var terminal *WorkflowTerminalEvidence
		if at, source, ok := terminalFor(f.AttemptID, f.Actor, "", f.AssignmentID, f.OccurredAt); ok {
			terminal = workflowTerminalProvenance(in, f.AttemptID, at, source)
			if end == nil || at.Before(*end) {
				end, endEvidence, endSource = &at, "native_terminal", source
			}
		}
		// These are reported execution boundaries, not measurements of active work.
		agent := f.Actor
		role := workflowActorRole(agent)
		if native := nativeByAttempt[f.AttemptID]; native != "" {
			agent = native
		}
		add(role, agent, roundNumber(f.OccurredAt, boundaries, known), WorkflowInterval{RuntimeTerminal: terminal, ID: f.EventID, Kind: "execution_report", Type: "unclassified_execution", Start: f.OccurredAt, End: end, EndEvidence: endEvidence, EndEvidenceSource: endSource, AttemptID: f.AttemptID, AssignmentID: f.AssignmentID, Evidence: f.EvidenceSource})
	}
	// A verified bound execution can exist even when START transport/lifecycle
	// collection failed. Surface that gap without manufacturing a lifecycle fact.
	for _, a := range in.ExecutionObservations {
		if seenExecutionReports[a.AttemptID] || ambiguousAttempts[a.AttemptID] || a.TaskID != in.TaskID || a.BindingState != runtimeobs.BindingBound || !strings.HasPrefix(a.AgentPath, "/root/controller/") || strings.HasPrefix(a.AgentPath, "/root/controller/sub-") || a.RuntimeAgentID == "" || a.BindingEvidence["assignment_id"] == "" || !runtimeobs.HasObservedExecution(a) {
			continue
		}
		seenExecutionReports[a.AttemptID] = true
		w.Reporting.ExpectedExecutions++
		if eventByAttempt[a.AttemptID] == 0 {
			w.Reporting.ExecutionsWithoutActivity++
			w.Reporting.Findings = append(w.Reporting.Findings, ReportingFinding{Code: "execution_activity_missing", AttemptID: a.AttemptID, AssignmentID: a.BindingEvidence["assignment_id"], RequiredPhase: "current_actual_phase"})
		}
	}

	for _, h := range handoffs {
		claimed, ok := workflowTime(h.ClaimedAt)
		if !ok || h.ClaimedBy != "/root/controller" || (h.EventType != handoffjournal.EventWorkerDone && h.EventType != handoffjournal.EventWorkerBlocked && h.EventType != handoffjournal.EventCompletionReport) {
			continue
		}
		w.Reporting.ExpectedReviews++
		if eventByHandoff[h.HandoffID+"|"+h.ClaimedAttemptID+"|"+h.Target.RuntimeAgentID] == 0 {
			w.Reporting.ReviewsWithoutActivity++
			w.Reporting.Findings = append(w.Reporting.Findings, ReportingFinding{Code: "review_activity_missing", AttemptID: h.ClaimedAttemptID, HandoffID: h.HandoffID, RequiredPhase: "review_started"})
		}
		var end *time.Time
		outcome := ""
		if step, ok := h.Steps["acceptance"]; ok {
			if at, ok := workflowTime(step.ObservedAt); ok && !at.Before(claimed) {
				end = &at
				outcome = step.Result
			}
		}
		add("controller", h.Target.RuntimeAgentID, roundNumber(claimed, boundaries, known), WorkflowInterval{ID: h.HandoffID, Kind: "handoff_review", Type: "unclassified_review", Start: claimed, End: end, AttemptID: h.ClaimedAttemptID, HandoffID: h.HandoffID, Outcome: outcome, Evidence: "claimed_handoff"})
	}
	if w.Reporting.ExpectedExecutions+w.Reporting.ExpectedReviews > 0 {
		w.Reporting.Status = "recorded"
		if w.Reporting.ExecutionsWithoutActivity+w.Reporting.ReviewsWithoutActivity > 0 {
			w.Reporting.Status = "missing"
		}
	}
	workflowRoleFacts(in, &w, rows, add, boundaries, known, events)
	rows = workflowSessionRows(in, rows)
	for _, row := range rows {
		// Names require an exact, unambiguous task/attempt/native identity binding.
		// Never derive aliases from Activity UUIDs or unbound paths.
		name := ""
		conflict := false
		namedAttempts := map[string]bool{}
		for _, interval := range row.Intervals {
			if interval.AttemptID == "" {
				continue
			}
			a, ok := terminalByAttempt[interval.AttemptID]
			if !ok || ambiguousAttempts[interval.AttemptID] || a.TaskID != in.TaskID || a.BindingState != runtimeobs.BindingBound || a.RuntimeAgentID == "" || a.AgentPath == "" || !workflowAttemptAlias(a, row.AgentID) {
				continue
			}
			candidate := workflowReadableAgentName(a.AgentPath)
			if !namedAttempts[a.AttemptID] {
				status := "readable_bound_runtime_path"
				if candidate == "" {
					status = "opaque_or_unreadable_runtime_path_leaf"
				}
				row.NameEvidence = append(row.NameEvidence, WorkflowNameEvidence{AttemptID: a.AttemptID, AgentPath: a.AgentPath, Status: status})
				namedAttempts[a.AttemptID] = true
			}
			if candidate == "" {
				continue
			}
			if name != "" && name != candidate {
				conflict = true
			}
			name = candidate
		}
		if !conflict && name != "" {
			row.DisplayName = name
			row.DisplayNameSource = "bound_runtime_agent_path"
		}
		sort.SliceStable(row.Intervals, func(i, j int) bool { return row.Intervals[i].Start.Before(row.Intervals[j].Start) })
		lanes := []time.Time{}
		for i := range row.Intervals {
			v := &row.Intervals[i]
			lane := 0
			for lane < len(lanes) && lanes[lane].After(v.Start) {
				lane++
			}
			end := v.Start
			if v.PhaseStatus == phaseOpen {
				end = in.Now
			}
			if v.End != nil {
				end = *v.End
			}
			if lane == len(lanes) {
				lanes = append(lanes, end)
			} else {
				lanes[lane] = end
			}
			v.Lane = lane
		}
		w.Rows = append(w.Rows, *row)
	}
	sort.Slice(w.Rows, func(i, j int) bool { return w.Rows[i].ID < w.Rows[j].ID })
	w.Current = WorkflowCurrent{Phase: "unknown", Basis: "insufficient_evidence", NextAction: "verify_execution_evidence", RoundStatus: "unclassified"}
	if len(facts) > 0 {
		latest := facts[len(facts)-1]
		if latest.Kind == "registered" {
			for i := len(facts) - 2; i >= 0; i-- {
				if IsWorkNoteSource(facts[i].EvidenceSource) {
					latest = facts[i]
					break
				}
			}
		}
		w.Current.Round = roundNumber(latest.OccurredAt, boundaries, known)
		w.Current.RoundStatus = roundStatus(w.Current.Round)
		for i := len(facts) - 1; i >= 0; i-- {
			if facts[i].Kind == "started" || facts[i].Kind == "resumed" {
				w.Current.AssignedWorker = facts[i].Actor
				break
			}
		}
		switch latest.Kind {
		case "registered":
			w.Current.Phase = "queued"
			w.Current.NextAction = "assign_worker"
		case "assigned":
			w.Current.Phase = "dispatch_wait"
			w.Current.NextAction = "confirm_worker_start"
		case "started", "resumed":
			w.Current.ProcessingRole = workflowActorRole(latest.Actor)
			w.Current.Phase = "execution_observed"
			if w.Current.ProcessingRole == "worker" {
				w.Current.Phase = "implementation"
			}
			w.Current.ProcessingAgent = latest.Actor
			w.Current.NextAction = "implement_and_verify"
		case "waiting":
			w.Current.Phase = "wait_unclassified"
			w.Current.NextAction = "verify_wait_reason"
		case "completed":
			w.Current.Phase = "completed"
			w.Current.NextAction = "none"
		}
		w.Current.Basis = "reported_lifecycle"
	}
	for _, h := range handoffs {
		if h.Applied || h.ClaimedAt == "" || (h.EventType != handoffjournal.EventWorkerDone && h.EventType != handoffjournal.EventWorkerBlocked && h.EventType != handoffjournal.EventCompletionReport) {
			continue
		}
		w.Current.Phase = "controller_review"
		w.Current.ProcessingRole = "controller"
		w.Current.ProcessingAgent = h.Target.RuntimeAgentID
		w.Current.HandoffID = h.HandoffID
		w.Current.NextAction = "review_report"
		w.Current.Basis = "claimed_handoff"
		if step, ok := h.Steps["acceptance"]; ok {
			if step.Result == "ok" {
				w.Current.Phase = "finalizing"
				w.Current.NextAction = "finalize_backlog_and_external_result"
			} else if step.Result == "failed" {
				w.Current.Phase = "rework_requested"
				w.Current.NextAction = "dispatch_correction"
			}
		}
	}
	// A newer Worker start supersedes an older review outcome; it does not erase it.
	if len(facts) > 0 {
		f := facts[len(facts)-1]
		if f.Kind == "started" || f.Kind == "resumed" {
			if len(boundaries) > 0 && f.OccurredAt.After(boundaries[len(boundaries)-1].at) {
				w.Current.Phase = "rework"
				w.Current.ProcessingRole = "worker"
				w.Current.ProcessingAgent = f.Actor
				w.Current.NextAction = "implement_and_verify"
				w.Current.Basis = "reported_rework_execution"
			}
		}
	}
	if latestWorker != nil {
		_, _, ended := terminalFor(latestWorker.RuntimeAttemptID, "", latestWorker.AgentID, latestWorker.AssignmentID, latestWorker.OccurredAt)
		newer := !ended
		for _, h := range handoffs {
			if at, ok := workflowTime(h.ClaimedAt); ok && at.After(latestWorker.OccurredAt) {
				newer = false
			}
			if step, ok := h.Steps["acceptance"]; ok {
				if at, ok := workflowTime(step.ObservedAt); ok && at.After(latestWorker.OccurredAt) {
					newer = false
				}
			}
		}
		if newer {
			w.Current.Round = roundNumber(latestWorker.OccurredAt, boundaries, known)
			w.Current.RoundStatus = roundStatus(w.Current.Round)
			w.Current.Phase = "implementation"
			if w.Current.Round != nil && *w.Current.Round > 0 {
				w.Current.Phase = "rework"
			}
			w.Current.Basis = "open_reported_activity"
			w.Current.ProcessingRole = "worker"
			w.Current.ProcessingAgent = latestWorker.AgentID
			w.Current.NextAction = "implement_and_verify"
		}
	}
	if (w.Current.Phase == "implementation" || w.Current.Phase == "rework") && len(facts) > 0 {
		f := facts[len(facts)-1]
		if f.Kind == "started" || f.Kind == "resumed" {
			if _, _, ended := terminalFor(f.AttemptID, f.Actor, "", f.AssignmentID, f.OccurredAt); ended {
				w.Current.Phase, w.Current.Basis, w.Current.NextAction = "execution_ended", "native_terminal", "review_report"
				w.Current.ProcessingRole, w.Current.ProcessingAgent = "", ""
			}
		}
	}
	if snapshot, ok := in.Control["snapshot"].(map[string]any); ok {
		w.Snapshot = snapshot
	}
	if a, ok := in.Control["activity"].(map[string]any); ok {
		if review, ok := a["completion_review"].(map[string]any); ok {
			if state, ok := review["state"].(string); ok {
				switch state {
				case "needs_user":
					w.Current.Phase = "user_decision_wait"
					w.Current.NextAction = "user_decision"
				case "controller_recovery":
					w.Current.Phase = "recovery"
					w.Current.NextAction = "verify_execution_evidence"
				}
			}
		}
	}
	// Explicit wait reports can distinguish CI from user decisions. Generic waits
	// remain unclassified rather than being relabelled as a user hold.
	if latestOpen != nil && w.Current.Phase != "completed" {
		e := latestOpen
		if len(facts) == 0 || !facts[len(facts)-1].OccurredAt.After(e.OccurredAt) {
			if _, _, ended := terminalFor(e.RuntimeAttemptID, "", e.AgentID, e.AssignmentID, e.OccurredAt); !ended {
				w.Current.Phase, w.Current.Basis = string(e.Type), "open_reported_activity"
				w.Current.ProcessingRole, w.Current.ProcessingAgent = string(e.Role), e.AgentID
				w.Current.NextAction = "continue_actual_phase"
				w.Current.PhaseStatus = phaseOpen
				w.Current.PhaseReportedAt = &e.OccurredAt
				w.Current.PhaseReportedType = string(e.Type)
			}
		}
	}
	if e := latestUnverified; e != nil && w.Current.Phase == "implementation" &&
		(latestOpen == nil || newer(e, latestOpen)) && (len(facts) == 0 || !facts[len(facts)-1].OccurredAt.After(e.OccurredAt)) {
		w.Current.PhaseReportedType = string(e.Type)
		w.Current.PhaseStatus, w.Current.PhaseReportedAt = phaseUnverified, &e.OccurredAt
	}
	if latestCIWait != nil && w.Current.Phase != "completed" && (latestCIWait == latestOpen || newer(latestCIWait, latestOpen)) {
		w.Current.Phase = "external_ci_wait"
		w.Current.Basis = "explicit_activity_report"
		w.Current.NextAction = "await_ci_result"
	}

	// A closed lifecycle axis already accounts for any subsequent reopen.
	// A stale claim or cache cannot change the current state of that task.
	if w.Axis.Basis == "registered_completed" && w.Axis.BoundaryStatus == "complete" && w.Lifecycle.CompletedAt != nil {
		round := roundNumber(*w.Lifecycle.CompletedAt, boundaries, known)
		w.Current = WorkflowCurrent{Phase: "completed", Basis: "reported_lifecycle", NextAction: "none",
			AssignedWorker: w.Current.AssignedWorker, Round: round, RoundStatus: roundStatus(round)}
	}

	workflowGapEvidence(in, &w)
	workflowDiagnoseCoverage(&w)
	return w
}

// SuggestedRoundFromEvidence is shared by recording and the read model. A new
// native attempt or an activity switch never creates a rework boundary.
func SuggestedRoundFromEvidence(task string, events []Event, handoffs map[string]handoffjournal.Handoff) int {
	return len(reviewBoundaries(task, events, handoffs))
}
func reviewBoundaries(task string, events []Event, handoffs map[string]handoffjournal.Handoff) []reviewBoundary {
	events, _ = EffectiveEvents(events)
	out := []reviewBoundary{}
	seen := map[string]bool{}
	reviewed := map[string]bool{}
	for _, e := range events {
		if e.TaskID != task || (e.Role != RoleController && e.Role != RoleReviewer) || e.Action != Stop || (e.Type != ControllerReview && e.Type != ControllerReReview) || seen[e.EventID] {
			continue
		}
		seen[e.EventID] = true
		if e.HandoffID != "" {
			reviewed[e.HandoffID] = true
		}
		if e.ReviewOutcome == "rejected" || e.ReviewOutcome == "needs_changes" {
			out = append(out, reviewBoundary{e.OccurredAt, e.EventID, e.HandoffID, e.Evidence, "activity_review_outcome"})
		}
	}
	for _, h := range handoffs {
		if h.TaskID != task || reviewed[h.HandoffID] {
			continue
		}
		if step, ok := h.Steps["acceptance"]; ok && step.Result == "failed" {
			if at, ok := workflowTime(step.ObservedAt); ok {
				out = append(out, reviewBoundary{at, "", h.HandoffID, step.Evidence, "handoff_acceptance_failed"})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].at.Equal(out[j].at) {
			return out[i].id+out[i].handoff < out[j].id+out[j].handoff
		}
		return out[i].at.Before(out[j].at)
	})
	return out
}

// Exact binding proves identity, not that an opaque ID leaf is a human name.
// Reject generic ID-derived aliases without manufacturing a replacement alias.
func workflowReadableAgentName(agentPath string) string {
	parts := strings.Split(strings.Trim(agentPath, "/"), "/")
	candidate := parts[len(parts)-1]
	if candidate == "" || candidate == "root" || strings.ContainsAny(candidate, " \t\n") || len(candidate) > 32 || strings.Count(candidate, "-") >= 4 {
		return ""
	}
	lower := strings.ToLower(candidate)
	opaque := func(token string) bool {
		digits, hex := true, true
		hasDigit := false
		for _, c := range token {
			if c < '0' || c > '9' {
				digits = false
			} else {
				hasDigit = true
			}
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				hex = false
			}
		}
		return token != "" && (digits || hex && (len(token) >= 6 || len(token) >= 4 && hasDigit))
	}
	if opaque(strings.NewReplacer("-", "", "_", "", ".", "", ":", "").Replace(lower)) {
		return ""
	}
	for _, token := range strings.FieldsFunc(lower, func(c rune) bool { return c == '-' || c == '_' || c == '.' || c == ':' }) {
		if len(token) >= 4 && opaque(token) {
			return ""
		}
	}
	for _, prefix := range []string{"agent", "worker", "controller", "registrar", "run", "attempt", "session", "thread", "native", "id", "uuid"} {
		if strings.HasPrefix(lower, prefix) && opaque(strings.TrimLeft(strings.TrimPrefix(lower, prefix), "-_.:")) {
			return ""
		}
	}
	return candidate
}
