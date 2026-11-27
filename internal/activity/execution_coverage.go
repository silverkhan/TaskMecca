package activity

import (
	"fmt"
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
	CollectionReceipt *runtimeobs.CollectionReceipt `json:"collection_receipt,omitempty"`
	ActorID           string                        `json:"actor_id,omitempty"`
	HandoffID         string                        `json:"handoff_id,omitempty"`
	ID                string                        `json:"id"`
	Category          string                        `json:"category"`
	Role              string                        `json:"role"`
	NativeID          string                        `json:"native_id,omitempty"`
	AttemptID         string                        `json:"attempt_id,omitempty"`
	OperationID       string                        `json:"operation_id,omitempty"`
	TaskIDs           []string                      `json:"task_ids,omitempty"`
	Scope             string                        `json:"scope,omitempty"`
	Start             time.Time                     `json:"start"`
	End               *time.Time                    `json:"end,omitempty"`
	DurationMillis    *int64                        `json:"duration_ms,omitempty"`
	Reason            string                        `json:"reason"`
	Boundary          *runtimeobs.OperationBoundary `json:"boundary,omitempty"`
}

func operationKey(b runtimeobs.OperationBoundary) string {
	return strings.Join([]string{b.Provider, b.NativeID, b.AttemptID, b.OperationID}, "\x00")
}

func BuildExecutionCoverage(task string, rows []runtimeobs.OperationBoundary, w Workflow, readErr error) ExecutionCoverage {
	out := ExecutionCoverage{Version: 1, Items: []ExecutionCoverageItem{}, CollectionErrors: []string{}, Allocation: "operation_wall_time_once; task links are associations, never per-task exclusive time"}
	if readErr != nil {
		out.CollectionErrors = append(out.CollectionErrors, readErr.Error())
	}
	links := map[string]map[string]bool{}
	roles := map[string]string{}
	for _, b := range rows {
		k := operationKey(b)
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
	sorted := append([]runtimeobs.OperationBoundary(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ObservedAt.Before(sorted[j].ObservedAt) })
	starts := map[string]int{}
	phases := map[string]int{}
	waits := map[string]int{}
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
		item := ExecutionCoverageItem{ID: b.ID, Role: role, NativeID: b.NativeID, AttemptID: b.AttemptID, OperationID: b.OperationID, TaskIDs: taskIDs, Start: b.ObservedAt, Reason: b.Evidence, Boundary: &copy, Category: "observation_handoff"}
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
				end := b.ObservedAt
				out.Items[i].End = &end
				ms := end.Sub(out.Items[i].Start).Milliseconds()
				out.Items[i].DurationMillis = &ms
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
			waits[k+"\x00"+b.Key] = len(out.Items)
			waits[k+"\x00"+b.ID] = len(out.Items)
		case "resume":
			if i, ok := waits[k+"\x00"+b.RelatedID]; ok && out.Items[i].End == nil {
				end := b.ObservedAt
				out.Items[i].End = &end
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

func ReadExecutionCoverage(project, task string, w Workflow) ExecutionCoverage {
	rows, err := runtimeobs.ReadOperationBoundaries(project)
	out := BuildExecutionCoverage(task, rows, w, err)
	receipts, readErr := runtimeobs.ReadCollectionReceipts(project)
	if readErr != nil {
		out.CollectionErrors = append(out.CollectionErrors, readErr.Error())
		out.Items = append(out.Items, ExecutionCoverageItem{ID: "collection-outbox-read", Category: "collection_failure", Role: "unknown", Reason: readErr.Error(), Scope: "collection_delivery"})
	}
	links := map[string]map[string]bool{}
	operationLinks := map[string]map[string]bool{}
	latest := map[string]string{}
	resolved := map[string]time.Time{}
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
	for _, r := range receipts {
		latest[r.Key] = r.Status
		if r.Status == "ack" || r.Status == "failed" {
			resolved[r.Key] = r.At
		}
	}
	for _, r := range receipts {
		requestObservation := r.Status == "pending" && r.Boundary == nil && r.Activity == nil
		if r.Status == "ack" || (r.Status == "pending" && latest[r.Key] != "pending" && !requestObservation) {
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
			if end, ok := resolved[r.Key]; ok {
				item.End = &end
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
			if latest[r.Key] == "ack" {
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
	detail := ReadExecutionCoverage(project, task, w)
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
	workflowGapEvidence(input, &w)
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

// Operation wall time is visible once per exact native/attempt/operation. It
// remains a shared task association, never confirmed Activity or task allocation.
func workflowAttachOperationIntervals(w *Workflow, detail ExecutionCoverage) {
	w.Rows = append([]WorkflowRow(nil), w.Rows...)
	for i := range w.Rows {
		w.Rows[i].Intervals = append([]WorkflowInterval(nil), w.Rows[i].Intervals...)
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
		w.Rows[index].Intervals = append(w.Rows[index].Intervals, v)
	}
}
