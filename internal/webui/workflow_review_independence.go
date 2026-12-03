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
func workflowReviewIndependence(ctx stdcontext.Context, project, task string, links []rolepolicy.WorkflowReviewLink, local []runtimeobs.Attempt, taskEvents []activity.Event, now time.Time) func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) bool {
	ledger, err := runtimeobs.BuildLedger(project, 0, now)
	if err == nil {
		for _, f := range ledger.Findings {
			if f.Code == "invalid_event_line" {
				return func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) bool { return false }
			}
		}
	}
	if err != nil {
		return func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) bool { return false }
	}
	natives := map[string]bool{}
	for _, l := range links {
		if l.Policy.Review != nil {
			natives[l.Policy.Reviewer.NativeID] = true
		}
	}
	foreign := map[string]bool{}
	attempts := append([]runtimeobs.Attempt(nil), local...)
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
			return func(rolepolicy.WorkflowReviewLink, runtimeobs.Attempt) bool { return false }
		}
	}
	foreign[task] = true
	index := runtimeobs.IndexImplementationHistory(attempts, workflowImplementationEvents(events, now, foreign))
	policies := map[string]*rolepolicy.Policy{}
	checks := map[string]bool{}
	return func(link rolepolicy.WorkflowReviewLink, a runtimeobs.Attempt) bool {
		key := rolepolicy.PolicyDigest(&link.Policy) + "\x00" + a.RuntimeAgentID
		if ok, seen := checks[key]; seen {
			return ok
		}
		history, err := index.ForPolicy(task, &link.Policy, func(id string) (*rolepolicy.Policy, error) {
			if p := policies[id]; p != nil {
				return p, nil
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			raw, err := rolepolicy.TaskMarkdown(project, id)
			if err != nil {
				return nil, err
			}
			p, err := rolepolicy.ReadWorkflowRolePolicy(ctx, project, id, raw, now)
			if err == nil && p != nil {
				policies[id] = p
			}
			return p, err
		})
		ok := err == nil && rolepolicy.ValidateImplementationHistory(task, runtimeobs.PolicyIdentity(a), history) == nil
		checks[key] = ok
		return ok
	}
}

func workflowImplementationEvents(events []activity.Event, now time.Time, tasks map[string]bool) []runtimeobs.ImplementationObservation {
	observations := make([]runtimeobs.ImplementationObservation, 0)
	for _, e := range events {
		if e.Type == activity.Implementation && !e.OccurredAt.After(now) && (tasks == nil || tasks[e.TaskID]) {
			observations = append(observations, runtimeobs.ImplementationObservation{
				TaskID: e.TaskID, Type: string(e.Type), AttemptID: e.RuntimeAttemptID, AgentID: e.AgentID, AssignmentID: e.AssignmentID})
		}
	}
	return observations
}
