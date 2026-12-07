package activity

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

// A detail projection, never an alternative denominator or a second Activity
// ledger. Shared operation duration must not be summed once for every task.
type ExecutionCoverage struct {
	Version          int                     `json:"version"`
	Items            []ExecutionCoverageItem `json:"items"`
	CollectionErrors []string                `json:"collection_errors"`
	Allocation       string                  `json:"allocation"`
}
type ExecutionCoverageItem struct {
	RegistrationLinkID string                        `json:"registration_link_id,omitempty"`
	MeasurementIssue   string                        `json:"measurement_issue,omitempty"`
	EndBoundaryID      string                        `json:"end_boundary_id,omitempty"`
	RegistrationItems  []runtimeobs.RegistrationItem `json:"registration_items,omitempty"`
	MeasurementScope   string                        `json:"measurement_scope,omitempty"`
	ACKStatus          string                        `json:"ack_status,omitempty"`
	CollectionReceipt  *runtimeobs.CollectionReceipt `json:"collection_receipt,omitempty"`
	ActorID            string                        `json:"actor_id,omitempty"`
	HandoffID          string                        `json:"handoff_id,omitempty"`
	ID                 string                        `json:"id"`
	Category           string                        `json:"category"`
	Role               string                        `json:"role"`
	NativeID           string                        `json:"native_id,omitempty"`
	AttemptID          string                        `json:"attempt_id,omitempty"`
	OperationID        string                        `json:"operation_id,omitempty"`
	TaskIDs            []string                      `json:"task_ids,omitempty"`
	Scope              string                        `json:"scope,omitempty"`
	Start              time.Time                     `json:"start"`
	End                *time.Time                    `json:"end,omitempty"`
	DurationMillis     *int64                        `json:"duration_ms,omitempty"`
	Reason             string                        `json:"reason"`
	Boundary           *runtimeobs.OperationBoundary `json:"boundary,omitempty"`
}

type operationIdentity struct{ provider, native, attempt, operation string }

func operationTime(b runtimeobs.OperationBoundary) time.Time {
	if b.Source == runtimeobs.T3ActivitySource && b.SourceAt != nil {
		return *b.SourceAt
	}
	return b.ObservedAt
}

func operationKey(b runtimeobs.OperationBoundary) operationIdentity {
	return operationIdentity{b.Provider, b.NativeID, b.AttemptID, b.OperationID}
}

// SummarizeWithOperationSources keeps legacy timings for episodes recorded
// before explicit task measurement. A typed report within an explicitly
// instrumented episode describes participation, even if the report predates
// the persisted timing_basis field.
func SummarizeWithOperationSources(task string, events []Event, boundaries []runtimeobs.OperationBoundary) Summary {
	type actor struct{ role, native, attempt string }
	explicit := map[actor]bool{}
	for _, b := range boundaries {
		if b.Source != runtimeobs.T3ActivitySource && b.MeasurementScope == "task" && b.Kind == "start" && len(b.TaskIDs) == 1 && b.TaskIDs[0] == task {
			explicit[actor{b.Role, b.NativeID, b.AttemptID}] = true
		}
	}
	if len(explicit) == 0 {
		return Summarize(task, events)
	}
	classified := append([]Event(nil), events...)
	for i := range classified {
		e := &classified[i]
		if e.TaskID == task && e.Confidence == Inferred && e.PhaseEvent != "" && e.RunEvidence == nil &&
			explicit[actor{string(e.Role), e.AgentID, e.RuntimeAttemptID}] {
			e.TimingBasis = PhaseParticipation
		}
	}
	return Summarize(task, classified)
}

func BuildExecutionCoverage(task string, rows []runtimeobs.OperationBoundary, w Workflow, readErr error) ExecutionCoverage {
	out := ExecutionCoverage{Version: 1, Items: []ExecutionCoverageItem{}, CollectionErrors: []string{}, Allocation: "operation_wall_time_once; task links are associations, never per-task exclusive time"}
	if readErr != nil {
		out.CollectionErrors = append(out.CollectionErrors, readErr.Error())
	}
	relevant := map[operationIdentity]bool{}
	conflicts := overlappingTaskOperations(rows, task)
	if task != "" {
		for _, b := range rows {
			for _, id := range b.TaskIDs {
				if id == task {
					relevant[operationKey(b)] = true
				}
			}
		}
	}
	type boundaryIdentity struct {
		operationIdentity
		id string
	}
	links := map[operationIdentity]map[string]bool{}
	roles := map[operationIdentity]string{}
	registrationLinks := map[operationIdentity]runtimeobs.OperationBoundary{}
	interrupted := map[operationIdentity]bool{}
	startCount := map[operationIdentity]int{}
	endCount := map[operationIdentity]int{}
	seen := map[boundaryIdentity]bool{}
	sorted := make([]runtimeobs.OperationBoundary, 0)
	for _, b := range rows {
		k := operationKey(b)
		if task != "" && !relevant[k] {
			continue
		}
		identity := boundaryIdentity{k, b.ID}
		if b.ID != "" && seen[identity] {
			continue
		}
		seen[identity] = true
		sorted = append(sorted, b)
		switch b.Kind {
		case "start":
			startCount[k]++
		case "end":
			endCount[k]++
		case "wait":
			interrupted[k] = true
		case "task_link":
			if b.MeasurementScope == "registration_item" || b.MeasurementScope == "registration_batch" {
				if _, exists := registrationLinks[k]; exists {
					interrupted[k] = true
				}
				registrationLinks[k] = b
			}
		}
		if links[k] == nil {
			links[k] = map[string]bool{}
		}
		for _, id := range b.TaskIDs {
			links[k][id] = true
		}
		if b.Role != "unknown" {
			roles[k] = b.Role
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ObservedAt.Before(sorted[j].ObservedAt) })
	starts := map[operationIdentity]int{}
	phases := map[operationIdentity]int{}
	waits := map[boundaryIdentity]int{}
	for _, b := range sorted {
		k := operationKey(b)
		if task != "" && !links[k][task] {
			continue
		}
		role := b.Role
		if role == "unknown" && roles[k] != "" {
			role = roles[k]
		}
		taskIDs := []string{}
		for id := range links[k] {
			taskIDs = append(taskIDs, id)
		}
		sort.Strings(taskIDs)
		copy := b
		item := ExecutionCoverageItem{ID: b.ID, Role: role, NativeID: b.NativeID, AttemptID: b.AttemptID, OperationID: b.OperationID, TaskIDs: taskIDs, Start: operationTime(b), Reason: b.Evidence, Boundary: &copy, Category: "observation_handoff"}
		switch b.Kind {
		case "start":
			item.Category = "open_start"
			if _, exists := starts[k]; exists {
				item.Category = "collection_failure"
				item.Reason = "duplicate operation START; original open interval retained"
			} else {
				starts[k] = len(out.Items)
			}
		case "phase":
			if i, ok := phases[k]; ok {
				end := b.ObservedAt
				out.Items[i].End = &end
				out.Items[i].Category = "closed_phase"
				ms := end.Sub(out.Items[i].Start).Milliseconds()
				out.Items[i].DurationMillis = &ms
			}
			item.Category = "open_phase"
			phases[k] = len(out.Items)
		case "end":
			if i, ok := phases[k]; ok {
				end := b.ObservedAt
				out.Items[i].End = &end
				out.Items[i].Category = "closed_phase"
				ms := end.Sub(out.Items[i].Start).Milliseconds()
				out.Items[i].DurationMillis = &ms
				delete(phases, k)
			}
			if i, ok := starts[k]; ok {
				out.Items[i].Category = "closed_operation"
				end := operationTime(b)
				out.Items[i].End = &end
				ms := end.Sub(out.Items[i].Start).Milliseconds()
				out.Items[i].DurationMillis = &ms
				if !interrupted[k] && startCount[k] == 1 && endCount[k] == 1 && end.After(out.Items[i].Start) {
					registration := registrationLinks[k]
					out.Items[i].MeasurementScope = operationMeasurement(*out.Items[i].Boundary, b, registration, taskIDs)
					if out.Items[i].MeasurementScope != "" {
						out.Items[i].EndBoundaryID = b.ID
						out.Items[i].RegistrationItems = registration.RegistrationItems
						out.Items[i].RegistrationLinkID = registration.ID
					}
					if conflicts[k] && (out.Items[i].MeasurementScope == "task" || out.Items[i].MeasurementScope == "registration_item") {
						out.Items[i].MeasurementScope = ""
						out.Items[i].MeasurementIssue = "cross_task_overlap"
					}
				}
				delete(starts, k)
			} else {
				item.Category = "collection_failure"
				item.Reason = "operation END without observed current START; no backfill"
			}
		case "wait":
			item.Category = "unknown"
			item.Reason = "unknown"
			if b.Wait != nil {
				item.Scope = b.Wait.Scope
			}
			if b.Wait.Evidenced() {
				item.Category = "evidenced_wait"
				item.Reason = b.Wait.Reason
			}
			waits[boundaryIdentity{k, b.Key}] = len(out.Items)
			waits[boundaryIdentity{k, b.ID}] = len(out.Items)
		case "resume":
			if b.PreviousAttemptID != "" {
				item.Category = "native_resume_unverified"
				item.Reason = "Historical stop remains unreported; resume source relation needs exact previous/current native and assignment evidence"
				if workflowNativeResume(w, b) {
					item.Category = "native_resume"
					item.Reason = "Same verified native/task/assignment resumed in a distinct episode; no old operation/wait END was inferred"
				}
				break
			}
			if i, ok := waits[boundaryIdentity{k, b.RelatedID}]; ok && out.Items[i].End == nil {
				end := b.ObservedAt
				out.Items[i].End = &end
				out.Items[i].EndBoundaryID = b.ID
				if out.Items[i].Category == "evidenced_wait" {
					ms := end.Sub(out.Items[i].Start).Milliseconds()
					out.Items[i].DurationMillis = &ms
				}
			} else {
				item.Category = "collection_failure"
				item.Reason = "resume has no unique matching open wait in this native operation"
			}
		case "collection_failure":
			item.Category = "collection_failure"
			item.Reason = b.Error
		}
		out.Items = append(out.Items, item)
	}
	// Existing Activity and lifecycle facts retain their original times and
	// overlap. Native/process observations cannot close these intervals.
	out.Items = append(out.Items, workflowCoverageItems(w)...)
	if readErr != nil {
		out.Items = append(out.Items, ExecutionCoverageItem{ID: "boundary-read-failure", Category: "collection_failure", Role: "unknown", Reason: readErr.Error()})
	}
	return out
}

// Concurrent claims on the same actor's time cannot be exclusively attributed
// to either task. Keep the original operation evidence visible in both views.
func overlappingTaskOperations(rows []runtimeobs.OperationBoundary, task string) map[operationIdentity]bool {
	type span struct {
		start, end *runtimeobs.OperationBoundary
		tasks      []string
		scope      string
	}
	type operation struct {
		starts []*runtimeobs.OperationBoundary
		ends   []*runtimeobs.OperationBoundary
		links  []*runtimeobs.OperationBoundary
	}
	type boundaryIdentity struct {
		operationIdentity
		id string
	}
	type actor struct{ provider, native, attempt string }
	automaticSessions := map[actor]bool{}
	operations := map[operationIdentity]*operation{}
	for _, b := range rows {
		if b.Kind == "start" && b.MeasurementScope == "task" || b.Kind == "task_link" && registrationScope(b.MeasurementScope) {
			operations[operationKey(b)] = &operation{}
			if b.Source == runtimeobs.T3ActivitySource {
				automaticSessions[actor{provider: b.Provider, native: b.NativeID}] = true
			}
		}
	}
	if len(operations) == 0 {
		return nil
	}
	seen := map[boundaryIdentity]bool{}
	for i := range rows {
		b := &rows[i]
		key := operationKey(*b)
		op := operations[key]
		if op == nil {
			continue
		}
		id := boundaryIdentity{key, b.ID}
		if b.ID != "" && seen[id] {
			continue
		}
		seen[id] = true
		switch b.Kind {
		case "start":
			op.starts = append(op.starts, b)
		case "end":
			op.ends = append(op.ends, b)
		case "task_link":
			if registrationScope(b.MeasurementScope) {
				op.links = append(op.links, b)
			}
		}
	}
	grouped := map[actor][]span{}
	for k, op := range operations {
		var end *runtimeobs.OperationBoundary
		if len(op.starts) == 1 && len(op.ends) == 1 {
			end = op.ends[0]
		}
		a := actor{provider: k.provider, native: k.native}
		if !automaticSessions[a] {
			a.attempt = k.attempt
		}
		for _, start := range op.starts {
			if start.MeasurementScope == "task" && len(start.TaskIDs) == 1 &&
				(start.Source == "current_native_boundary" || start.Source == runtimeobs.T3ActivitySource) && start.ThreadID != "" {
				v := span{start: start, tasks: start.TaskIDs, scope: "task"}
				if end != nil && !operationTime(*end).Before(operationTime(*start)) &&
					operationMeasurement(*start, *end, runtimeobs.OperationBoundary{}, v.tasks) == v.scope {
					v.end = end
				}
				if (v.end == nil && start.Source != runtimeobs.T3ActivitySource) ||
					(v.end != nil && operationTime(*v.end).After(operationTime(*start))) {
					grouped[a] = append(grouped[a], v)
				}
			}
			for _, link := range op.links {
				if !registrationClaimMatches(*start, *link, link.TaskIDs) {
					continue
				}
				v := span{start: start, tasks: link.TaskIDs, scope: link.MeasurementScope}
				if end != nil && len(op.links) == 1 &&
					operationMeasurement(*start, *end, *link, v.tasks) == v.scope {
					v.end = end
				}
				if v.end == nil || operationTime(*v.end).After(operationTime(*start)) {
					grouped[a] = append(grouped[a], v)
				}
			}
		}
	}
	out := map[operationIdentity]bool{}
	for _, spans := range grouped {
		sort.Slice(spans, func(i, j int) bool { return operationTime(*spans[i].start).Before(operationTime(*spans[j].start)) })
		for i, a := range spans {
			for _, b := range spans[i+1:] {
				if a.end != nil && !operationTime(*b.start).Before(operationTime(*a.end)) {
					break
				}
				left, right := operationKey(*a.start), operationKey(*b.start)
				if left == right || (a.scope != "registration_batch" && b.scope != "registration_batch" && a.tasks[0] == b.tasks[0]) {
					continue
				}
				if task != "" && !slices.Contains(a.tasks, task) && !slices.Contains(b.tasks, task) {
					continue
				}
				autoLeft := a.start.Source == runtimeobs.T3ActivitySource
				autoRight := b.start.Source == runtimeobs.T3ActivitySource
				if autoLeft || autoRight {
					// A new source must not invalidate an existing explicit allocation.
					if autoLeft {
						out[left] = true
					}
					if autoRight {
						out[right] = true
					}
				} else if left.attempt == right.attempt {
					out[left], out[right] = true, true
				}
			}
		}
	}
	return out
}

func registrationScope(scope string) bool {
	return scope == "registration_item" || scope == "registration_batch"
}

func registrationClaimMatches(start, link runtimeobs.OperationBoundary, tasks []string) bool {
	if start.Source != "registration_apply" || start.Role != "registrar" || start.ThreadID == "" || start.RequestID == "" ||
		link.Kind != "task_link" || !registrationScope(link.MeasurementScope) || link.Source != start.Source ||
		link.Role != start.Role || link.ThreadID != start.ThreadID || link.RequestID != start.RequestID ||
		link.ObservedAt.Before(start.ObservedAt) || len(tasks) == 0 || len(link.RegistrationItems) != len(tasks) ||
		(link.MeasurementScope == "registration_item" && len(tasks) != 1) {
		return false
	}
	for i, item := range link.RegistrationItems {
		if item.TaskID != tasks[i] || item.Key == "" || item.EventID == "" {
			return false
		}
	}
	return true
}

func operationMeasurement(start, end, registration runtimeobs.OperationBoundary, tasks []string) string {
	if start.Role != end.Role || start.ThreadID == "" || start.ThreadID != end.ThreadID {
		return ""
	}
	if start.Source == runtimeobs.T3ActivitySource || end.Source == runtimeobs.T3ActivitySource {
		if start.Source == end.Source && start.SourceAt != nil && end.SourceAt != nil &&
			end.SourceAt.After(*start.SourceAt) && start.NativeRunID != "" && start.NativeRunID == end.NativeRunID &&
			start.NativeAttemptID != "" && start.NativeAttemptID == end.NativeAttemptID &&
			start.NativeItemID != "" && start.NativeItemID == end.NativeItemID &&
			start.ActorPath != "" && start.ActorPath == end.ActorPath &&
			start.AssignmentID == end.AssignmentID && start.RelatedID == end.RelatedID &&
			(start.AssignmentID != "" || start.RelatedID != "") &&
			start.MeasurementScope == "task" && end.MeasurementScope == "task" &&
			len(tasks) == 1 && slices.Equal(start.TaskIDs, tasks) && slices.Equal(end.TaskIDs, tasks) {
			return "task"
		}
		return ""
	}

	if start.Source == "current_native_boundary" && end.Source == start.Source &&
		start.MeasurementScope == "task" && end.MeasurementScope == "task" && start.AssignmentID == end.AssignmentID && start.Phase == end.Phase && start.RelatedID == end.RelatedID && start.RecipientAttemptID == end.RecipientAttemptID &&
		start.ReviewSourceSHA256 == end.ReviewSourceSHA256 &&
		len(tasks) == 1 && len(start.TaskIDs) == 1 && len(end.TaskIDs) == 1 && start.TaskIDs[0] == tasks[0] && end.TaskIDs[0] == tasks[0] {
		return "task"
	}
	if end.Source == start.Source && start.RequestID == end.RequestID &&
		registrationClaimMatches(start, registration, tasks) && !registration.ObservedAt.After(end.ObservedAt) {
		return registration.MeasurementScope
	}
	return ""
}

// WorkflowCompletionCutoff freezes measurement evidence at the first
// recorded confirmation of the current official completion. A reopened task
// still uses the live read cutoff. Legacy facts without a recorded timestamp
// use their occurrence time.
func WorkflowCompletionCutoff(task string, facts []LifecycleFact, now time.Time) time.Time {
	completed := SummarizeLifecycle(task, facts, nil).CompletedAt
	if completed == nil {
		return now
	}
	cutoff := now
	for _, f := range facts {
		if !strings.EqualFold(f.TaskID, task) || f.EventID == "" || f.Kind != "completed" || !f.OccurredAt.Equal(*completed) {
			continue
		}
		confirmed := f.RecordedAt
		if confirmed.Before(f.OccurredAt) {
			confirmed = f.OccurredAt
		}
		if confirmed.Before(cutoff) {
			cutoff = confirmed
		}
	}
	return cutoff
}

func ReadExecutionCoverage(project, task string, w Workflow) ExecutionCoverage {
	rows, err := runtimeobs.ReadOperationBoundaries(project)
	now := w.ComputedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	receipts, receiptErr := runtimeobs.ReadCollectionReceiptsAsOf(project, now)
	return readExecutionCoverage(task, w, rows, err, receipts, receiptErr, now)
}

type collectionResolution struct {
	status            string
	at                time.Time
	ambiguous         bool
	timestampConflict bool
}

func collectionResolutions(receipts []runtimeobs.CollectionReceipt, rows []runtimeobs.OperationBoundary) map[string]collectionResolution {
	boundaries := map[string]runtimeobs.OperationBoundary{}
	for _, row := range rows {
		boundaries["boundary:"+row.ID] = row
	}
	resolutions := map[string]collectionResolution{}
	first := map[string]runtimeobs.CollectionReceipt{}
	for _, receipt := range receipts {
		key := receipt.Key
		state := resolutions[key]
		if original, exists := first[key]; exists {
			state.ambiguous = state.ambiguous || original.RequestID != receipt.RequestID ||
				!reflect.DeepEqual(original.Activity, receipt.Activity) ||
				(original.Boundary == nil) != (receipt.Boundary == nil)
		} else {
			first[key] = receipt
		}
		if row, exists := boundaries[key]; exists {
			b := receipt.Boundary
			if b == nil || receipt.RequestID != row.RequestID || receipt.At.Before(b.ObservedAt) {
				state.ambiguous = true
			} else {
				copy := *b
				if receipt.Status != "ack" {
					// A retry may propose a new observation timestamp.
					// Only the final ACK must repeat the durable source time.
					copy.ObservedAt = row.ObservedAt
				}
				state.ambiguous = state.ambiguous || !reflect.DeepEqual(copy, row)
			}
		}
		switch {
		case state.at.IsZero() || receipt.At.After(state.at):
			state.status, state.at, state.timestampConflict = receipt.Status, receipt.At, false
		case receipt.At.Equal(state.at) && receipt.Status != state.status:
			state.timestampConflict = true
		}
		resolutions[key] = state
	}
	return resolutions
}

func (r collectionResolution) statusAtCutoff() string {
	if r.ambiguous || r.timestampConflict {
		return "unverified"
	}
	return r.status
}

func readExecutionCoverage(task string, w Workflow, rows []runtimeobs.OperationBoundary, err error, records []runtimeobs.CollectionReceipt, readErr error, now time.Time) ExecutionCoverage {
	eligible := make([]runtimeobs.OperationBoundary, 0, len(rows))
	for _, b := range rows {
		if !b.ObservedAt.After(now) && (b.SourceAt == nil || !b.SourceAt.After(now)) {
			eligible = append(eligible, b)
		}
	}
	rows = eligible
	out := BuildExecutionCoverage(task, rows, w, err)
	receipts := make([]runtimeobs.CollectionReceipt, 0, len(records))
	seen := map[string]bool{}
	for _, r := range records {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		receipts = append(receipts, r)
	}
	resolutions := collectionResolutions(receipts, rows)
	ackStatus := func(key string) string {
		return resolutions[key].statusAtCutoff()
	}

	if readErr != nil {
		out.CollectionErrors = append(out.CollectionErrors, readErr.Error())
		out.Items = append(out.Items, ExecutionCoverageItem{ID: "collection-outbox-read", Category: "collection_failure", Role: "unknown", Reason: readErr.Error(), Scope: "collection_delivery"})
	}
	links := map[string]map[string]bool{}
	operationLinks := map[operationIdentity]map[string]bool{}
	for _, b := range rows {
		if b.RequestID != "" && links[b.RequestID] == nil {
			links[b.RequestID] = map[string]bool{}
		}
		key := operationKey(b)
		if operationLinks[key] == nil {
			operationLinks[key] = map[string]bool{}
		}
		for _, id := range b.TaskIDs {
			if b.RequestID != "" {
				links[b.RequestID][id] = true
			}
			operationLinks[key][id] = true
		}
	}
	for i := range out.Items {
		if b := out.Items[i].Boundary; b != nil {
			out.Items[i].ACKStatus = ackStatus("boundary:" + b.ID)
			item := &out.Items[i]
			if readErr != nil && item.ACKStatus == "ack" {
				item.ACKStatus = "unverified"
			}
			if item.Category == "evidenced_wait" && (item.ACKStatus != "ack" ||
				(item.End != nil && ackStatus("boundary:"+item.EndBoundaryID) != "ack")) {
				item.Category = "unknown"
				item.Reason = "Wait or resume ACK unverified"
				item.DurationMillis = nil
			}
			if item.MeasurementScope != "" && (item.ACKStatus != "ack" || ackStatus("boundary:"+item.EndBoundaryID) != "ack" ||
				(item.RegistrationLinkID != "" && ackStatus("boundary:"+item.RegistrationLinkID) != "ack")) {
				item.MeasurementScope = ""
				item.MeasurementIssue = "operation_ack_unverified"
			}
		}
	}
	for _, r := range receipts {
		requestObservation := r.Status == "pending" && r.Boundary == nil && r.Activity == nil
		if r.Status == "ack" || (r.Status == "pending" && ackStatus(r.Key) != "pending" && ackStatus(r.Key) != "unverified" && !requestObservation) {
			continue
		}
		if task != "" && !(r.RequestID != "" && links[r.RequestID][task]) {
			linked := r.Activity != nil && r.Activity.TaskID == task
			if r.Boundary != nil {
				linked = linked || operationLinks[operationKey(*r.Boundary)][task]
				for _, id := range r.Boundary.TaskIDs {
					if id == task {
						linked = true
					}
				}
			}
			if !linked {
				continue
			}
		}
		copy := r
		item := ExecutionCoverageItem{ID: r.ID, Category: "collection_pending", Role: "unknown", Start: r.At, Scope: "collection_delivery", CollectionReceipt: &copy, Reason: "Collection intent persisted; append/ACK unverified. This is not execution or measured Activity."}
		if requestObservation {
			item.Category = "request_observation"
			item.Scope = "request_delivery_status"
			item.OperationID = r.Key
			item.Reason = "Request preparation observed before authoritative native/task identity. Later task links are associations; delivery status is not measured work."
			if state := resolutions[r.Key]; readErr == nil && (state.statusAtCutoff() == "ack" || state.statusAtCutoff() == "failed") && !state.at.Before(r.At) {
				item.End = &state.at
			}
		}
		if r.Activity != nil {
			item.Role = r.Activity.Role
			item.ActorID = r.Activity.AgentID
			item.AttemptID = r.Activity.AttemptID
			item.TaskIDs = []string{r.Activity.TaskID}
		}
		if r.Boundary != nil {
			b := r.Boundary
			item.Role = b.Role
			item.NativeID = b.NativeID
			item.AttemptID = b.AttemptID
			item.OperationID = b.OperationID
			item.TaskIDs = append([]string(nil), b.TaskIDs...)
		}
		if r.Status == "failed" {
			item.Category = "collection_failure"
			item.Reason = r.Error
			if readErr == nil && ackStatus(r.Key) == "ack" {
				item.Scope = "collection_delivery_recovered"
				item.Reason += "; later delivery acknowledged; original failure retained"
			}
		}
		out.Items = append(out.Items, item)
	}
	for i := range out.Items {
		item := &out.Items[i]
		if w.Axis.End != nil && !w.Axis.Open && !item.Start.IsZero() && !item.Start.Before(*w.Axis.End) {
			item.Scope = "after_task_completion"
		} else if w.Axis.End != nil && !w.Axis.Open && item.End != nil && item.End.After(*w.Axis.End) {
			item.Scope = "crosses_task_completion"
		}
	}
	return out
}

// AttachExecutionCoverage preserves the A90 Workflow type and all measurement
// fields. Detail lives under reporting.roles[].execution_coverage. Copy the
// reporting slice before enrichment so shared workflow-cache values stay pure.
func AttachExecutionCoverage(project, task string, w Workflow, input WorkflowInput) Workflow {
	rows, err := runtimeobs.ReadOperationBoundaries(project)
	if input.Now.IsZero() {
		input.Now = w.ComputedAt
	}
	if input.Now.IsZero() {
		input.Now = time.Now().UTC()
	}
	receipts, receiptErr := runtimeobs.ReadCollectionReceiptsAsOf(project, input.Now)
	return AttachExecutionCoverageFrom(task, w, input, rows, err, receipts, receiptErr)
}

func AttachExecutionCoverageFrom(task string, w Workflow, input WorkflowInput, rows []runtimeobs.OperationBoundary, err error, receipts []runtimeobs.CollectionReceipt, receiptErr error) Workflow {
	detail := readExecutionCoverage(task, w, rows, err, receipts, receiptErr, input.Now)

	w.Reporting.Roles = append([]RoleReportingCoverage(nil), w.Reporting.Roles...)
	byRole := map[string][]ExecutionCoverageItem{}
	for _, item := range detail.Items {
		role := item.Role
		if role == "" {
			role = "unknown"
		}
		byRole[role] = append(byRole[role], item)
	}
	keys := []string{}
	for role := range byRole {
		keys = append(keys, role)
	}
	sort.Strings(keys)
	for _, role := range keys {
		d := detail
		d.Items = byRole[role]
		idx := -1
		for i := range w.Reporting.Roles {
			if w.Reporting.Roles[i].Role == role {
				idx = i
				break
			}
		}
		if idx < 0 {
			w.Reporting.Roles = append(w.Reporting.Roles, RoleReportingCoverage{Role: role, Status: "not_recorded"})
			idx = len(w.Reporting.Roles) - 1
		}
		w.Reporting.Roles[idx].ExecutionCoverage = &d
	}
	workflowAttachOperationIntervals(&w, detail)
	workflowIncludeMeasuredOperations(&w)
	workflowMeasureTests(&w)
	workflowGapEvidence(input, &w)
	workflowAttachReportedWait(&w, detail)
	workflowDiagnoseCoverage(&w)
	for _, key := range []string{"execution_evidence_error", "handoff_error"} {
		if cause, ok := w.Snapshot[key].(string); ok && cause != "" {
			w.Coverage.Findings = append(w.Coverage.Findings, WorkflowRecoveryFinding{TaskID: task, Start: w.ComputedAt, End: w.ComputedAt, Status: "collection_failed", Cause: cause, Owner: "controller", ResumeCondition: "Restore persisted source read and verify next actual boundary; historical gaps remain unknown", Evidence: []WorkflowGapEvidence{}})
		}
	}
	for _, item := range detail.Items {
		if item.Category == "collection_failure" || item.Category == "collection_pending" {
			end := item.Start
			if item.End != nil {
				end = *item.End
			}
			cause := "unknown"
			if item.Category == "collection_failure" {
				cause = item.Reason
			}
			actor := item.NativeID
			if actor == "" {
				actor = item.ActorID
			}
			var last *time.Time
			for _, prior := range detail.Items {
				if prior.Category == "collection_failure" || prior.Category == "collection_pending" || prior.AttemptID != item.AttemptID || prior.OperationID != item.OperationID || prior.NativeID != item.NativeID || prior.ActorID != item.ActorID {
					continue
				}
				at := prior.Start
				if prior.End != nil {
					at = *prior.End
				}
				if !at.After(item.Start) && (last == nil || at.After(*last)) {
					copy := at
					last = &copy
				}
			}
			w.Coverage.Findings = append(w.Coverage.Findings, WorkflowRecoveryFinding{TaskID: task, ActorID: actor, AttemptID: item.AttemptID, OperationID: item.OperationID, Start: item.Start, End: end, Status: item.Category, Cause: cause, Owner: item.Role, LastSuccessfulBoundary: last, ResumeCondition: "Retry exact durable collection key and verify append ACK; no historical Activity backfill", Evidence: []WorkflowGapEvidence{}})
		}
	}
	return w
}

func coverageID(role, actor, id string) string { return fmt.Sprintf("%s:%s:%s", role, actor, id) }

func workflowOperationRound(rounds []WorkRound, row WorkflowRow, b runtimeobs.OperationBoundary, end time.Time) *int {
	identity := row.SessionIdentity
	if identity == nil || identity.Status != "verified" || row.Role != b.Role ||
		identity.Provider != b.Provider || identity.NativeID != b.NativeID || b.AttemptID == "" || b.ThreadID == "" {
		return nil
	}
	var match *WorkflowSessionAttempt
	for i := range identity.Attempts {
		a := &identity.Attempts[i]
		if a.AttemptID != b.AttemptID {
			continue
		}
		if match != nil || a.RuntimeAgentID != b.NativeID || a.ThreadID != b.ThreadID ||
			b.AssignmentID != "" && a.AssignmentID != b.AssignmentID {
			return nil
		}
		match = a
	}
	if match == nil {
		return nil
	}

	// The round must be supported by both the attempt and the full operation.
	// Round zero can include registration work before the task-axis start.
	var round *int
	for _, r := range rounds {
		if r.Number > 0 && r.StartedAt.After(operationTime(b)) && r.StartedAt.Before(end) {
			return nil
		}
		if r.Number == 0 || !r.StartedAt.After(operationTime(b)) {
			if round == nil || r.Number > *round {
				round = &r.Number
			}
		}
	}
	if round == nil || len(match.Rounds) == 0 {
		return nil
	}
	supported := false
	for _, scope := range match.Rounds {
		if scope.Round == nil {
			return nil
		}
		supported = supported || *scope.Round == *round
	}
	if !supported {
		return nil
	}
	return workflowRoundCopy(round)
}

// Operation wall time is visible once per exact native/attempt/operation. It
// remains a shared task association, never confirmed Activity or task allocation.
func workflowAttachOperationIntervals(w *Workflow, detail ExecutionCoverage) {
	w.Rows = append([]WorkflowRow(nil), w.Rows...)
	for i := range w.Rows {
		w.Rows[i].Intervals = append([]WorkflowInterval(nil), w.Rows[i].Intervals...)
		w.Rows[i].RoleFacts = append([]WorkflowRoleFact(nil), w.Rows[i].RoleFacts...)
	}
	for _, item := range detail.Items {
		if item.Category != "native_resume" || item.Boundary == nil {
			continue
		}
		b := item.Boundary
		for i := range w.Rows {
			r := &w.Rows[i]
			if r.Role != item.Role || r.SessionIdentity == nil || r.SessionIdentity.Status != "verified" || r.SessionIdentity.NativeID != item.NativeID {
				continue
			}
			for _, a := range r.SessionIdentity.Attempts {
				if a.AttemptID == item.AttemptID {
					r.RoleFacts = append(r.RoleFacts, WorkflowRoleFact{ID: b.ID, Kind: "same_native_resumed", At: b.ObservedAt, Source: b.Source, SourceAt: b.SourceAt, PreviousAttemptID: b.PreviousAttemptID, AttemptID: b.AttemptID, AssignmentID: a.AssignmentID, Reason: b.Explanation + " (" + b.PreviousAttemptID + " -> " + b.AttemptID + ")", MeasurementStatus: "point_not_activity"})
				}
			}
		}
	}
	seen := map[string]bool{}
	operationActors := map[string]string{}
	for _, item := range detail.Items {
		if item.Boundary == nil || item.NativeID == "" || item.AttemptID == "" || (item.Category != "closed_operation" && item.Category != "open_start") {
			continue
		}
		key := item.Role + "|" + item.AttemptID
		actor := item.Boundary.Provider + "|" + item.NativeID
		if prior, ok := operationActors[key]; ok && prior != actor {
			operationActors[key] = ""
		} else {
			operationActors[key] = actor
		}
	}

	for _, item := range detail.Items {
		if item.Boundary == nil || item.Boundary.Provider == "" || item.NativeID == "" || item.AttemptID == "" || item.OperationID == "" || (item.Category != "closed_operation" && item.Category != "open_start") {
			continue
		}
		if item.Boundary.Source == runtimeobs.T3ActivitySource && item.MeasurementScope != "task" {
			continue
		}
		linked := false
		for _, task := range item.TaskIDs {
			if task == w.TaskID {
				linked = true
			}
		}
		if !linked {
			continue
		}
		key := item.Boundary.Provider + "|" + item.NativeID + "|" + item.AttemptID + "|" + item.OperationID
		if seen[key] {
			continue
		}
		seen[key] = true
		index, factIndex, factMatches := -1, -1, 0
		actor := item.Boundary.Provider + "|" + item.NativeID
		actorRowID := "operation|" + item.Role + "|" + actor
		for i, r := range w.Rows {
			if r.Role != item.Role {
				continue
			}
			if r.ID == actorRowID {
				index = i
				continue
			}
			if r.SessionIdentity != nil && r.SessionIdentity.Status == "verified" {
				if r.SessionIdentity.NativeID == item.NativeID && r.SessionIdentity.Provider == item.Boundary.Provider {
					index = i
				}
				continue
			}
			matched, conflicting := false, false
			for _, fact := range r.RoleFacts {
				if fact.Kind == "registered" && fact.AttemptID == item.AttemptID {
					for _, registration := range item.RegistrationItems {
						matched = matched || (registration.TaskID == w.TaskID && registration.EventID == fact.ID)
					}
				}
				if opActor, exists := operationActors[r.Role+"|"+fact.AttemptID]; exists {
					conflicting = conflicting || opActor != actor
					matched = matched || fact.AttemptID == item.AttemptID && fact.Source == "handoff_journal"
				}
			}
			if !conflicting && (r.AgentID == item.NativeID || matched) {
				factIndex = i
				factMatches++
			}
		}
		if index < 0 && factMatches == 1 {
			index = factIndex
			w.Rows[index].ID = actorRowID
			w.Rows[index].AgentID = item.NativeID
		}
		if index < 0 {
			w.Rows = append(w.Rows, WorkflowRow{ID: actorRowID, Role: item.Role, AgentID: item.NativeID, RoundStatus: "unclassified", Intervals: []WorkflowInterval{}, RoleFacts: []WorkflowRoleFact{}, Gaps: []WorkflowGap{}})
			index = len(w.Rows) - 1
		}
		b := item.Boundary
		v := WorkflowInterval{ID: "operation|" + key, Kind: "operation_execution", Type: "operation", Start: item.Start, End: item.End, Measured: false, AttemptID: item.AttemptID, OperationID: item.OperationID, Scope: item.Scope, Evidence: item.Reason, Explanation: b.Explanation, ExplanationLanguage: b.ExplanationLanguage, ExplanationOrigin: b.ExplanationOrigin}
		v.AssignmentID, v.Provider, v.SessionID = b.AssignmentID, b.Provider, b.NativeID
		v.MeasurementScope = item.MeasurementScope
		v.MeasurementIssue = item.MeasurementIssue
		if item.MeasurementScope == "task" || item.MeasurementScope == "registration_item" {
			v.Kind = "activity"
			v.Type = string(Other)
			if b.Source == runtimeobs.T3ActivitySource {
				v.Type = "activity"
				if !strings.HasPrefix(b.RelatedID, runtimeobs.T3ReviewPolicyReferencePrefix) {
					v.HandoffID = b.RelatedID
				}
				v.Evidence = b.Evidence + " · " + b.NativeItemID + " · " + b.NativeRunID + " · " + b.ID
			}
			if Type(b.Phase).Valid() {
				v.Type = b.Phase
			}
			v.Measured = true
			v.DurationMillis = item.DurationMillis
			v.EndEvidence = "observed_operation_end"
			v.EndEventID = item.EndBoundaryID
			v.EndEvidenceSource = runtimeobs.EvidenceSource(b.Source)
			row := &w.Rows[index]
			v.Round = workflowOperationRound(w.Rounds, *row, *b, *v.End)
			v.RoundStatus = roundStatus(v.Round)
			scopes := append([]WorkflowRoundScope(nil), row.Rounds...)
			if len(scopes) == 0 && row.Round != nil {
				scopes = workflowAppendRound(scopes, row.Round, row.RoundStatus)
			}
			row.Rounds = workflowAppendRound(scopes, v.Round, v.RoundStatus)
			if len(row.Rounds) > 1 {
				row.Round, row.RoundStatus = nil, "multiple"
			} else {
				row.Round, row.RoundStatus = v.Round, v.RoundStatus
			}
		}
		if item.End == nil {
			v.PhaseStatus = phaseUnverified
			for _, native := range w.RuntimeTiming.Intervals {
				if native.AttemptID == item.AttemptID && native.SessionID == item.NativeID && native.ThreadID == b.ThreadID &&
					native.NativeCompletedAt != nil && !native.NativeCompletedAt.Before(v.Start) {
					end := *native.NativeCompletedAt
					v.Kind, v.PhaseStatus = "operation_unreported", phaseMissingEnd
					v.EndEvidence = "native_terminal_operation_end_unreported"
					v.EndEvidenceSource = runtimeobs.EvidenceT3
					v.RuntimeTerminal = &WorkflowTerminalEvidence{SourceAt: &end, ObservedAt: native.ObservedAt, Source: runtimeobs.EvidenceT3}
					v.Evidence += "; native execution ended without an operation END report"
					v.End = &end
				}
			}
		}
		w.Rows[index].Intervals = append(w.Rows[index].Intervals, v)
		if item.End != nil {
			first, last := item.Start, *item.End
			if prior := w.Rows[index].Participation; prior != nil {
				if prior.Start.Before(first) {
					first = prior.Start
				}
				if prior.End.After(last) {
					last = prior.End
				}
			}
			status, basis := "bounded", "observed_bounds_with_exact_operation_task_association_shared_not_exclusive"
			if prior := w.Rows[index].Participation; prior != nil && strings.HasPrefix(prior.Status, "open_") {
				status = prior.Status
				basis = prior.Basis
			}
			w.Rows[index].Participation = &WorkflowParticipation{Start: first, End: last, Basis: basis, Status: status}
			gaps := []WorkflowGap{}
			for _, g := range w.Rows[index].Gaps {
				if g.Status == "before_participation" && g.End.After(first) {
					g.End = first
				}
				if g.Status == "after_participation" && g.Start.Before(last) {
					g.Start = last
				}
				if g.End.After(g.Start) {
					gaps = append(gaps, g)
				}
			}
			w.Rows[index].Gaps = gaps
		}
	}
}

func workflowNativeResume(w Workflow, b runtimeobs.OperationBoundary) bool {
	var old, current *RuntimeTimingInterval
	for i := range w.RuntimeTiming.Intervals {
		v := &w.RuntimeTiming.Intervals[i]
		if v.AttemptID == b.PreviousAttemptID && v.SessionID == b.NativeID {
			old = v
		}
		if v.AttemptID == b.AttemptID && v.SessionID == b.NativeID {
			current = v
		}
	}
	if b.SourceAt == nil || old == nil || current == nil || old.NativeCompletedAt == nil || !b.SourceAt.Equal(*old.NativeCompletedAt) || old.ThreadID != current.ThreadID || current.ThreadID != b.ThreadID || current.NativeStartedAt.Before(*old.NativeCompletedAt) || b.ObservedAt.Before(current.NativeStartedAt) {
		return false
	}
	for _, row := range w.Rows {
		if row.Role != b.Role || row.SessionIdentity == nil || row.SessionIdentity.Status != "verified" || row.SessionIdentity.NativeID != b.NativeID {
			continue
		}
		previousAssignment, currentAssignment := "", ""
		for _, a := range row.SessionIdentity.Attempts {
			if a.AttemptID == b.PreviousAttemptID {
				previousAssignment = a.AssignmentID
			}
			if a.AttemptID == b.AttemptID {
				currentAssignment = a.AssignmentID
			}
		}
		if previousAssignment != "" && previousAssignment == currentAssignment {
			return true
		}
	}
	return false
}

// This describes an acknowledged reported state, never idle/Activity duration.
type WorkflowReportedWait struct {
	BoundaryID          string                  `json:"boundary_id"`
	OperationID         string                  `json:"operation_id"`
	AttemptID           string                  `json:"attempt_id"`
	ObservedAt          time.Time               `json:"observed_at"`
	Source              string                  `json:"source"`
	Explanation         string                  `json:"explanation"`
	ExplanationLanguage string                  `json:"explanation_language,omitempty"`
	Wait                runtimeobs.BoundaryWait `json:"wait"`
}

func workflowAttachReportedWait(w *Workflow, detail ExecutionCoverage) {
	if w.Current.ReportedWait != nil {
		w.Current.ReportedWait = nil
		if w.Current.Phase == "reported_wait" {
			w.Current.Phase = "unknown"
			w.Current.Basis = "reported_wait_no_longer_current"
			w.Current.NextAction = "verify_execution_evidence"
		}
	}

	switch w.Current.Phase {
	case "completed", "controller_review", "independent_review", "finalizing":
		return
	}
	if w.Lifecycle.CompletedAt != nil {
		return
	}
	var selected *ExecutionCoverageItem
	for i := range detail.Items {
		item := &detail.Items[i]
		b := item.Boundary
		if item.Category != "evidenced_wait" || item.End != nil || item.ACKStatus != "ack" || b == nil || !b.Wait.Evidenced() || b.ObservedAt.After(w.ComputedAt) {
			continue
		}
		linked := false
		for _, task := range item.TaskIDs {
			if task == w.TaskID {
				linked = true
			}
		}
		if !linked {
			continue
		}
		verified := false
		for _, row := range w.Rows {
			if row.Role != b.Role || row.SessionIdentity == nil || row.SessionIdentity.Status != "verified" || row.SessionIdentity.Provider != b.Provider || row.SessionIdentity.NativeID != b.NativeID {
				continue
			}
			for _, a := range row.SessionIdentity.Attempts {
				if a.AttemptID == b.AttemptID {
					verified = true
				}
			}
		}
		current := false
		for _, native := range w.RuntimeTiming.Intervals {
			if native.SessionID == b.NativeID && native.AttemptID == b.AttemptID && native.NativeCompletedAt == nil && !native.NativeStartedAt.After(b.ObservedAt) {
				current = true
			}
			if native.SessionID == b.NativeID && native.NativeStartedAt.After(b.ObservedAt) {
				verified = false
			}
		}
		if !verified || !current {
			continue
		}
		superseded := false
		for _, later := range detail.Items {
			next := later.Boundary
			if next == nil || next.NativeID != b.NativeID || next.AttemptID != b.AttemptID || !next.ObservedAt.After(b.ObservedAt) {
				continue
			}
			switch next.Kind {
			case "start", "phase", "resume", "end", "wait", "handoff_request", "handoff_claim":
				superseded = true
			}
		}
		for _, row := range w.Rows {
			for _, v := range row.Intervals {
				if v.Kind == "activity_open" && (v.AttemptID == b.AttemptID || v.Start.After(b.ObservedAt)) {
					superseded = true
				}
			}
		}
		if superseded {
			continue
		}
		if selected == nil || selected.Start.Before(item.Start) {
			selected = item
		}
	}
	if selected == nil {
		return
	}
	b := selected.Boundary
	w.Current.Phase = "reported_wait"
	w.Current.Basis = "acknowledged_operation_wait"
	w.Current.ProcessingRole = b.Role
	w.Current.ProcessingAgent = b.NativeID
	w.Current.NextOwner = b.Wait.NextOwner
	w.Current.NextAction = "resume_reported_operation"
	w.Current.ReportedWait = &WorkflowReportedWait{BoundaryID: b.ID, OperationID: b.OperationID, AttemptID: b.AttemptID, ObservedAt: b.ObservedAt, Source: b.Source, Explanation: b.Explanation, ExplanationLanguage: b.ExplanationLanguage, Wait: *b.Wait}
}
