package runtimeobs

import (
	"errors"
	"fmt"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WorkerStart connects a real START identity envelope to the existing observer
// and assignment binder. It is a Controller operation, never a Worker write.
// SourceWorktree is context only; all reads and writes use CanonicalProject.
type WorkerStart struct {
	CanonicalProject string     `json:"canonical_project"`
	SourceWorktree   string     `json:"source_worktree"`
	TaskID           string     `json:"task_id"`
	AssignmentID     string     `json:"assignment_id"`
	WorkerPath       string     `json:"worker_path"`
	Selector         T3Selector `json:"selector"`
}

type WorkerStartResult struct {
	Status     string      `json:"status"`
	Stage      string      `json:"stage"`
	Context    WorkerStart `json:"context"`
	ReceivedAt string      `json:"collection_received_at"`
	Attempt    Attempt     `json:"attempt"`
	Receipt    T3Receipt   `json:"receipt"`
	Diagnostic string      `json:"diagnostic,omitempty"`
}

func ObserveT3WorkerStart(in WorkerStart, now time.Time) (WorkerStartResult, error) {
	return observeWorkerStart(in, now, ObserveT3Execution)
}

func observeWorkerStart(in WorkerStart, now time.Time, observe func(string, T3Selector, time.Time) (Attempt, T3Receipt, error)) (WorkerStartResult, error) {
	role := "worker"
	if rolepolicy.ReviewerPath(in.WorkerPath) {
		role = "reviewer"
	}
	return observeRoleStart(in, now, observe, role)
}

// Controller collection is operational binding only. Worker implementation
// authorization remains in its original path below.
func observeRoleStart(in WorkerStart, now time.Time, observe func(string, T3Selector, time.Time) (Attempt, T3Receipt, error), role string) (WorkerStartResult, error) {
	out := WorkerStartResult{Status: "collection_gap", Stage: "identity", Context: in, ReceivedAt: now.UTC().Format(time.RFC3339Nano)}
	fail := func(err error) (WorkerStartResult, error) { out.Diagnostic = err.Error(); return out, err }
	validPath := strings.HasPrefix(in.WorkerPath, "/root/controller/") && !strings.HasPrefix(in.WorkerPath, "/root/controller/sub-")
	if role == "controller" {
		validPath = in.WorkerPath == "/root/controller"
	}
	if in.CanonicalProject == "" || in.SourceWorktree == "" || in.TaskID == "" || in.AssignmentID == "" || !validPath || in.Selector.ThreadID == "" || in.Selector.SessionID == "" || in.Selector.RuntimeAgentID != in.Selector.SessionID || in.Selector.ThreadID == in.Selector.SessionID {
		return fail(fmt.Errorf("exact canonical project, source worktree, task, assignment, worker path and distinct native/T3 identities required"))
	}
	project, err := ResolveProject(in.CanonicalProject)
	if err != nil {
		return fail(err)
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		return fail(err)
	}
	requested, err := filepath.Abs(in.CanonicalProject)
	if err != nil {
		return fail(err)
	}
	requested, err = filepath.EvalSymlinks(requested)
	if err != nil || requested != project {
		return fail(fmt.Errorf("--project must name the canonical project root explicitly"))
	}
	source, err := filepath.Abs(in.SourceWorktree)
	if err != nil {
		return fail(err)
	}
	out.Context.CanonicalProject = project
	out.Context.SourceWorktree = source
	out.Stage = "assignment"
	assignment, err := FindAssignment(project, in.AssignmentID)
	if err != nil {
		return fail(err)
	}
	if assignment.TaskID != in.TaskID || assignment.AgentPath != in.WorkerPath {
		return fail(fmt.Errorf("START task/worker does not match exact canonical assignment"))
	}
	out.Stage = "observation"
	out.Attempt, out.Receipt, err = observe(project, in.Selector, now)
	if err != nil {
		return fail(err)
	}
	// Verify observer output before binding. No titles, caller-supplied state or
	// dispatch timestamps can substitute for the official structured receipt.
	if out.Receipt.ThreadID != in.Selector.ThreadID || out.Receipt.SessionID != in.Selector.SessionID || out.Attempt.RuntimeAgentID != in.Selector.RuntimeAgentID || out.Attempt.NativeReceipt == nil || *out.Attempt.NativeReceipt != out.Receipt || out.Receipt.Provider != "codex" || out.Receipt.RunID == "" || out.Receipt.NativeAttemptID == "" || (in.Selector.RunID != "" && in.Selector.RunID != out.Receipt.RunID) || out.Receipt.State != StateRunning || out.Attempt.Terminal {
		return fail(fmt.Errorf("observed native/T3 execution does not match current START"))
	}
	out.Stage = "binding"
	if role != "controller" {
		raw, policyErr := rolepolicy.TaskMarkdown(project, in.TaskID)
		if policyErr != nil && !errors.Is(policyErr, os.ErrNotExist) {
			return fail(policyErr)
		}
		policy, approved, policyErr := rolepolicy.Load(project, in.TaskID, raw)
		if policyErr != nil {
			return fail(policyErr)
		}
		identity := PolicyIdentity(out.Attempt)
		// The exact observed native and assignment mapping were checked above;
		// the following evaluation precedes the durable binding write.
		identity.Bound = true
		identity.TaskID = in.TaskID
		identity.AgentPath = in.WorkerPath
		view := rolepolicy.Evaluate(policy, identity, source, approved)
		if role == "reviewer" {
			if policy == nil {
				return fail(errors.New("structured_reviewer_policy_required"))
			}
			snapshot, err := rolepolicy.Snapshot(policy.Workspace, policy.Scope)
			if err != nil {
				return fail(err)
			}
			history, err := ProductImplementationHistory(project, in.TaskID, policy, now)
			if err != nil {
				return fail(err)
			}
			view = rolepolicy.EvaluateReviewer(policy, identity, policy.Workspace, snapshot, history)
		}
		if !view.Allowed {
			return fail(fmt.Errorf("role_policy_hold: %s; resume: %s", view.Reason, view.ResumeWhen))
		}
	}
	if role == "reviewer" {
		if err := verifyReviewerAssignment(project, assignment, out.Attempt); err != nil {
			return fail(err)
		}
	}
	bound, err := bindRuntimeAgent(project, in.Selector.RuntimeAgentID, assignment.TaskID, assignment.AgentPath, "", assignment.AssignmentID, out.Attempt.AttemptID, now)
	if err != nil {
		return fail(err)
	}
	if bound.AttemptID != out.Attempt.AttemptID || bound.BindingState != BindingBound || bound.TaskID != in.TaskID || bound.AgentPath != in.WorkerPath || bound.BindingEvidence["assignment_id"] != in.AssignmentID {
		return fail(fmt.Errorf("exact observed attempt was not bound; retry current START after diagnosis"))
	}
	out.Attempt = bound
	out.Status = "bound"
	out.Stage = "activity_reporting"
	return out, nil
}

func verifyReviewerAssignment(project string, requested Assignment, actual Attempt) error {
	if actual.BindingState == BindingBound {
		if actual.TaskID != requested.TaskID || actual.AgentPath != requested.AgentPath ||
			actual.BindingEvidence["assignment_id"] != requested.AssignmentID {
			return errors.New("reviewer_assignment_mismatch: the observed episode is bound to a different assignment")
		}
		return nil
	}
	assignments, err := ListAssignments(project)
	if err != nil {
		return err
	}
	for _, assignment := range assignments {
		if assignment.TaskID == requested.TaskID && assignment.AgentPath == requested.AgentPath && assignment.AssignmentID != requested.AssignmentID {
			return errors.New("reviewer_assignment_ambiguous: multiple assignments for the current task and reviewer path; verify the original dispatch and exact binding")
		}
	}
	return nil
}
