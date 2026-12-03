package webui

import (
	stdcontext "context"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

// Reuse one prefiltered execution and Activity snapshot across all linked
// reviewers. The formal gate and this display apply the same role and scope
// checks. Unrelated tasks are only inspected for a reused reviewer native.
func workflowReviewIndependence(ctx stdcontext.Context, project, task string, links []rolepolicy.WorkflowReviewLink, local []runtimeobs.Attempt, taskEvents []activity.Event, now time.Time) func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) (bool, bool) {
	ledger, err := runtimeobs.BuildLedgerAsOf(project, 0, now)
	if err == nil {
		for _, f := range ledger.Findings {
			if f.Code == "invalid_event_line" {
				return func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) (bool, bool) { return false, true }
			}
		}
	}
	if err != nil {
		return func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) (bool, bool) { return false, true }
	}
	natives := map[string]bool{}
	for _, l := range links {
		if l.Policy.Review != nil {
			natives[l.Policy.Reviewer.NativeID] = true
		}
	}
	foreign := map[string]bool{}
	attempts := make([]runtimeobs.Attempt, 0, len(local))
	for _, a := range local {
		if !workflowBindingAt(a, now).IsZero() {
			attempts = append(attempts, a)
		}
	}
	for _, a := range ledger.Attempts {
		if a.TaskID == "" || a.TaskID == task || !natives[a.SessionID] || a.BindingState != runtimeobs.BindingBound {
			continue
		}
		at, valid := time.Parse(time.RFC3339Nano, a.BindingAt)
		if valid == nil && at.After(now) {
			continue
		}
		attempts = append(attempts, a)
		foreign[a.TaskID] = true
	}
	events := taskEvents
	if len(foreign) > 0 {
		var err error
		events, err = (activity.Ledger{Project: project}).ListCached("")
		if err != nil {
			return func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) (bool, bool) { return false, true }
		}
	}
	foreign[task] = true
	index := runtimeobs.IndexImplementationHistory(attempts, workflowImplementationEvents(events, now, foreign))
	type policyRead struct {
		policy   *rolepolicy.Policy
		retained bool
		err      error
	}
	type check struct {
		independent bool
		incomplete  bool
	}
	policies := map[string]policyRead{}
	checks := map[string]check{}
	load := func(id string) policyRead {
		if read, ok := policies[id]; ok {
			return read
		}
		var read policyRead
		if read.err = ctx.Err(); read.err == nil {
			var raw string
			raw, read.err = rolepolicy.TaskMarkdown(project, id)
			if read.err == nil {
				read.policy, read.retained, read.err = rolepolicy.ReadWorkflowReviewHistoryPolicy(ctx, project, id, raw, now)
			}
		}
		policies[id] = read
		return read
	}
	return func(link rolepolicy.WorkflowReviewLink, a runtimeobs.Attempt) (bool, bool) {
		key := rolepolicy.PolicyDigest(&link.Policy) + "\x00" + a.RuntimeAgentID
		if result, seen := checks[key]; seen {
			return result.independent, result.incomplete
		}
		incomplete := false
		history, err := index.ForPolicy(task, &link.Policy, func(id string) (*rolepolicy.Policy, error) {
			read := load(id)
			incomplete = incomplete || read.err != nil
			if read.retained {
				return read.policy, nil
			}
			return read.policy, read.err
		})
		ok := err == nil && rolepolicy.ValidateImplementationHistory(task, runtimeobs.PolicyIdentity(a), history) == nil
		checks[key] = check{independent: ok, incomplete: incomplete}
		return ok, incomplete
	}
}

func workflowImplementationEvents(events []activity.Event, now time.Time, tasks map[string]bool) []runtimeobs.ImplementationObservation {
	observations := make([]runtimeobs.ImplementationObservation, 0)
	for _, e := range events {
		if e.Type == activity.Implementation && !e.OccurredAt.After(now) && !e.RecordedAt.After(now) && (tasks == nil || tasks[e.TaskID]) {
			observations = append(observations, runtimeobs.ImplementationObservation{
				TaskID: e.TaskID, Type: string(e.Type), AttemptID: e.RuntimeAttemptID, AgentID: e.AgentID, AssignmentID: e.AssignmentID})
		}
	}
	return observations
}
