package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
	"io"
	"os"
	"strings"
	"time"
)

func runRuntimeObserveT3CLI(args []string, out, stderr io.Writer) int {
	f := flag.NewFlagSet("runtime observe-t3", flag.ContinueOnError)
	f.SetOutput(stderr)
	project := f.String("project", ".", "canonical project (Controller sole writer)")
	collection := f.String("collection-project", "", "owned isolated evidence destination; host project remains read-only")
	initialize := f.Bool("collection-init", false, "create a new isolated fixture for the actual authorized source Worker")
	staffFile := f.String("collection-staff", "", "exact staff roster for an explicitly approved isolated lifecycle exercise")
	thread := f.String("thread-id", "", "exact T3 thread ID")
	session := f.String("session-id", "", "exact native CODEX_THREAD_ID")
	agent := f.String("agent-id", "", "exact native runtime ID (Codex session ID)")
	run := f.String("run-id", "", "optional expected current T3 run; rejects a changed run")
	assignment := f.String("assignment", "", "exact existing assignment for formal Worker or task-specific Controller collection")
	task := f.String("task-id", "", "exact registered task for formal task collection")
	worker := f.String("worker-path", "", "exact internal Worker path from START")
	role := f.String("role", "", "formal collection role: controller, registrar, worker or reviewer; never implementation authorization")
	agentPath := f.String("agent-path", "", "exact assigned role path for formal collection")
	parent := f.String("parent-thread-id", "", "exact managed parent verified against the live host store")
	handoff := f.String("handoff", "", "exact already claimed Controller handoff, never a claim request")
	phase := f.String("phase", "requirements_started", "actual current phase reminder only; never records Activity")
	source := f.String("source-worktree", "", "source cwd, never the canonical ledger destination")
	dry := f.Bool("dry-run", false, "verify actual source without writing any project ledger")
	asJSON := f.Bool("json", false, "JSON result")
	if err := f.Parse(args); err != nil {
		return 2
	}
	if f.NArg() != 0 || *thread == "" || *session == "" || *agent == "" {
		fmt.Fprintln(stderr, "--thread-id, --session-id and --agent-id required; state/receipt JSON is not accepted")
		return 2
	}
	sel := runtimeobs.T3Selector{ThreadID: *thread, SessionID: *session, RuntimeAgentID: *agent, RunID: *run}
	if *collection != "" {
		if *dry || *worker != "" || *handoff != "" {
			fmt.Fprintln(stderr, "isolated observation requires explicit formal role; dry-run, worker-path and handoff are not observation authority")
			return 2
		}
		in := runtimeobs.RoleStart{CanonicalProject: *project, SourceWorktree: *source, TaskID: *task, AssignmentID: *assignment, Role: *role, AgentPath: *agentPath, ParentThreadID: *parent, Selector: sel}
		if *initialize {
			var staff *runtimeobs.CollectionStaff
			if *staffFile != "" {
				raw, err := os.ReadFile(*staffFile)
				if err != nil || len(raw) > 32*1024 || json.Unmarshal(raw, &staff) != nil || staff == nil {
					fmt.Fprintln(stderr, "valid designated collection staff JSON required")
					return 1
				}
			}
			c, err := runtimeobs.CreateCollectionProject(*collection, in, time.Now().UTC(), staff)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return writeT3Result(out, *asJSON, map[string]any{"ok": true, "collection_project": c, "canonical_written": false})
		}
		if *staffFile != "" {
			fmt.Fprintln(stderr, "--collection-staff requires fixture initialization")
			return 2
		}
		actor, scope, err := runtimeobs.CollectionActorWithScope(*project, *collection, time.Now().UTC())
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if actor.Role != *role || actor.AgentPath != *agentPath || actor.SourceWorktree != *source || actor.ParentThreadID != *parent || actor.Selector.ThreadID != *thread || actor.Selector.SessionID != *session || *agent != *session {
			fmt.Fprintln(stderr, "isolated START differs from actual source actor")
			return 1
		}
		bootstrap := scope.Staff != nil && *task != "" && *assignment == "" && (*role == "controller" || *role == "registrar")
		if scope.Staff != nil && *task == scope.SourceTask {
			fmt.Fprintln(stderr, "staffed fixture enrollment requires its own newly registered task")
			return 1
		}
		if bootstrap && *role == "controller" {
			if err := verifyFixtureApproval(*collection, *task, scope, actor); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		if *task != "" && !bootstrap {
			row, e := runtimeobs.FindAssignment(*collection, *assignment)
			if e != nil || row.TaskID != *task || row.AgentPath != actor.AgentPath {
				fmt.Fprintln(stderr, "exact fixture task/role assignment required")
				return 1
			}
			if scope.Staff != nil && (*role == "reviewer" || *role == "worker") {
				if err := verifyFixtureApproval(*collection, *task, scope, actor); err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
			}
		}
		sel.CanonicalProject = *project
		a, r, err := runtimeobs.ObserveT3Execution(*collection, sel, time.Now().UTC())
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if bootstrap {
			if *role == "registrar" && !currentRegistrarRegistration(*collection, runtimeobs.OperationBoundary{Provider: r.Provider, ThreadID: r.ThreadID, NativeID: r.SessionID, AttemptID: a.AttemptID, Role: *role, TaskIDs: []string{*task}}) {
				fmt.Fprintln(stderr, "Registrar binding requires an exact newly registered item from this episode")
				return 1
			}
			// This scoped observation is only a recipient identity. The staff
			// Controller must actually claim the fresh fixture handoff for work.
			a, err = runtimeobs.BindAttempt(*collection, a.AttemptID, *task, actor.AgentPath, "explicit", "",
				map[string]string{"origin": "isolated_staff_observation", "runtime_agent_id": *session}, time.Now().UTC())
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		} else if *task != "" {
			assignmentRow, e := runtimeobs.FindAssignment(*collection, *assignment)
			if e != nil || assignmentRow.TaskID != *task || assignmentRow.AgentPath != actor.AgentPath {
				fmt.Fprintln(stderr, "exact fixture task/role assignment required")
				return 1
			}
			a, err = runtimeobs.BindRuntimeAgentForAssignment(*collection, *assignment, *session, "", time.Now().UTC())
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		return writeT3Result(out, *asJSON, map[string]any{"ok": true, "verified": true, "attempt": a, "receipt": r, "canonical_written": false, "activity_written": false, "next_action": "Report current actual phase and verify its ACK before work; no historical duration is inferred."})
	}
	if *initialize {
		fmt.Fprintln(stderr, "--collection-init requires --collection-project")
		return 2
	}
	formalMode := *role != "" || *agentPath != "" || *parent != ""
	startMode := *assignment != "" || *task != "" || *worker != "" || *source != "" || formalMode
	if formalMode && (*worker != "" || (*role != "controller" && *role != "worker" && *role != "registrar" && *role != "reviewer") || *agentPath == "" || *parent == "") {
		fmt.Fprintln(stderr, "formal collection requires --role controller|registrar|worker|reviewer --agent-path EXACT --parent-thread-id EXACT; do not mix --worker-path")
		return 2
	}
	if *handoff != "" && (!formalMode || *role != "controller") {
		fmt.Fprintln(stderr, "--handoff is only an existing formal Controller claim")
		return 2
	}
	if formalMode && *role == "controller" && (*task == "" || *assignment == "") {
		fmt.Fprintln(stderr, "Before task registration, use default runtime observe-t3 with exact thread/session/agent IDs and no formal role, task or assignment flags. Then use runtime bind <attempt-id> '' /root/controller. After registration, claim the exact task handoff. Formal Controller task collection requires the existing task and role assignment.")
		return 2
	}
	if startMode && !(formalMode && *role == "registrar" && *assignment == "") && (*assignment == "" || *task == "" || (!formalMode && *worker == "") || *source == "" || *project == ".") {
		fmt.Fprintln(stderr, "START integration requires explicit --project --assignment --task-id --worker-path --source-worktree")
		return 2
	}
	if startMode && (!formalMode || *role == "worker") {
		switch *phase {
		case "requirements_started", "implementation_started", "targeted_test_started", "full_regression_started", "build_started", "worker_completed":
		default:
			fmt.Fprintln(stderr, "unsupported Worker phase; use actual supported activity report event")
			return 2
		}
	}
	if formalMode && *role == "reviewer" && *phase != "review_started" && *phase != "review_outcome" && *phase != "review_accepted" && *phase != "review_rejected" && *phase != "review_needs_changes" {
		fmt.Fprintln(stderr, "Reviewer collection requires its actual --phase review_started or review outcome")
		return 2
	}
	if formalMode && *role == "registrar" && *assignment == "" && !*dry {
		result, err := runtimeobs.ObserveT3RoleStart(runtimeobs.RoleStart{CanonicalProject: *project, SourceWorktree: *source, TaskID: *task, Role: *role, AgentPath: *agentPath, ParentThreadID: *parent, Selector: sel}, time.Now().UTC())
		response := map[string]any{"verified": err == nil, "role_start": result, "role": "registrar", "activity_written": false, "implementation_authorized": false, "next_action": "Before registration, begin an exact current request/operation boundary and verify ACK. After registration, repeat formal observation with the exact registered --task-id and verify task binding before reporting the current Registrar phase. Never reconstruct past Activity."}
		if err != nil {
			response["collection_gap"] = err.Error()
			writeT3Result(out, *asJSON, response)
			return 1
		}
		return writeT3Result(out, *asJSON, response)
	}
	if *dry {
		if formalMode {
			fmt.Fprintln(stderr, "formal role collection dry-run is unsupported; use read-only runtime query/diagnose and exact official host reads. No binding was attempted.")
			return 2
		}
		receipt, err := runtimeobs.ReadT3Execution(sel, time.Now())
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return writeT3Result(out, *asJSON, map[string]any{"verified": true, "written": false, "receipt": receipt})
	}
	if startMode {
		var result runtimeobs.WorkerStartResult
		var err error
		if formalMode {
			result, err = runtimeobs.ObserveT3RoleStart(runtimeobs.RoleStart{CanonicalProject: *project, SourceWorktree: *source, TaskID: *task, AssignmentID: *assignment, Role: *role, AgentPath: *agentPath, ParentThreadID: *parent, Selector: sel}, time.Now())
		} else {
			result, err = runtimeobs.ObserveT3WorkerStart(runtimeobs.WorkerStart{CanonicalProject: *project, SourceWorktree: *source, TaskID: *task, AssignmentID: *assignment, WorkerPath: *worker, Selector: sel}, time.Now())
		}
		steps := t3StartSteps(result)
		response := map[string]any{"verified": err == nil, "worker_start": result, "binding_verified": err == nil, "activity_written": false, "receipt_steps": steps}
		if formalMode {
			delete(response, "worker_start")
			response["role_start"] = result
			response["role"] = *role
			response["implementation_authorized"] = false
			response["handoff_claimed"] = false
		}
		if err != nil {
			response["collection_gap"] = err.Error()
			switch {
			case result.Stage == "role":
				response["failure_kind"] = "role_path_mismatch"
			case result.Stage == "observation" && *run != "" && strings.Contains(err.Error(), "current run conflict"):
				response["failure_kind"] = "current_run_conflict"
			case result.Stage == "binding" && strings.HasPrefix(err.Error(), "role_policy_hold:"):
				response["failure_kind"] = "role_policy_hold"
				steps["role_policy"] = "held"
			}
			if result.Context.TaskID != "" && (result.Stage == "assignment" || result.Stage == "observation" || result.Stage == "binding") {
				response["controller_candidate"] = t3ControllerRecovery(result.Context.CanonicalProject, result.Context.TaskID, time.Now())
			}
			response["next_action"] = "Controller: diagnose exact identity/binding, retry current START; Worker: report current phase only after exact bound query. Partial observation may have persisted."
			if !formalMode && *worker == "/root/controller" {
				response["failure_kind"] = "worker_role_path_mismatch"
				response["next_action"] = "Controller is not a Worker child. Retain this original error; use formal --role controller --agent-path /root/controller --parent-thread-id EXACT_PARENT_T3 with the exact existing assignment and source cwd. Opaque T3 IDs are not required to be UUIDs. No binding, Hook delivery or claim is implied."
			}
			writeT3Result(out, *asJSON, response)
			return 1
		}
		if formalMode && *role == "controller" {
			response["next_action"] = "Operational Controller binding only. Query exact attempt, recover the SAME existing handoff, directly deliver, then claim using supported current context. Delivery/steered is not claim/applied; Worker implementation authorization remains separate."
			if *handoff == "" {
				response["activity_reporting"] = map[string]string{"status": "unverified", "diagnostic": "Exact current claimed handoff required for Controller Activity; binding alone is not claim or measured coordination."}
				response["collection_gap"] = "Controller phase reporting requires its exact current claimed handoff; no Activity was written"
			} else {
				reporting := activity.CheckReporting(result.Context.CanonicalProject, *task, activity.RoleController, result.Attempt.AttemptID, "", *handoff, *phase, time.Now())
				response["activity_reporting"] = reporting
				steps["activity"] = reporting.Status
				if reporting.Status == "unverified" || reporting.Status == "error" {
					response["collection_gap"] = reporting.Diagnostic
					writeT3Result(out, *asJSON, response)
					return 1
				}
				steps["handoff_claim"] = "checked_for_activity_attribution"
			}
			return writeT3Result(out, *asJSON, response)
		}
		reportRole, reportAssignment := activity.RoleWorker, *assignment
		if formalMode && *role == "registrar" {
			reportRole, reportAssignment = activity.RoleRegistrar, ""
		}
		if (formalMode && *role == "reviewer") || rolepolicy.ReviewerPath(result.Attempt.AgentPath) {
			reportRole = activity.RoleReviewer
		}
		if reportRole == activity.RoleWorker || reportRole == activity.RoleReviewer {
			steps["role_policy"] = "checked_for_binding"
		}
		reporting := activity.CheckReporting(result.Context.CanonicalProject, *task, reportRole, result.Attempt.AttemptID, reportAssignment, "", *phase, time.Now())
		response["activity_reporting"] = reporting
		steps["activity"] = reporting.Status
		if reporting.Status == "unverified" || reporting.Status == "error" {
			response["collection_gap"] = reporting.Diagnostic
			writeT3Result(out, *asJSON, response)
			return 1
		}
		response["next_action"] = "Deliver exact attempt and reporting requirement to the bound role; report its current actual phase, not a historical start. Report any transport/report failure as collection_gap."
		return writeT3Result(out, *asJSON, response)
	}
	resolved, err := runtimeobs.ResolveProject(*project)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	attempt, receipt, err := runtimeobs.ObserveT3Execution(resolved, sel, time.Now())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return writeT3Result(out, *asJSON, map[string]any{"verified": true, "written": true, "attempt": attempt, "receipt": receipt})
}

func verifyFixtureApproval(project, task string, scope runtimeobs.CollectionProject, actor runtimeobs.RoleStart) error {
	d, err := projectContractDecision(project, task)
	if err != nil {
		return err
	}
	if !d.ExecutionAuthorized || d.RolePolicyError != "" || d.RolePolicy == nil {
		return fmt.Errorf("fresh isolated task approval and structured role policy required")
	}
	matched := false
	for _, e := range d.Events {
		if e.EventID == d.ApprovalEventID && e.Kind == "execution_approved" && e.Evidence == scope.Staff.ApprovalRef {
			matched = true
		}
	}
	p := d.RolePolicy
	if !matched || p.Operational.NativeID != scope.Staff.Controller.NativeID || p.Operational.AgentPath != scope.Staff.Controller.Path ||
		p.Implementation.NativeID != scope.Owner.Selector.SessionID || p.Implementation.AgentPath != scope.Owner.AgentPath ||
		(actor.Role == "reviewer" && (p.Reviewer.Role != "reviewer" || p.Reviewer.NativeID != actor.Selector.SessionID || p.Reviewer.AgentPath != actor.AgentPath)) {
		return fmt.Errorf("isolated approval or exact role owners differ from designated fixture staff")
	}
	return nil
}

func verifyStaffControllerWrite(project, task, phase, path, requiredAttempt string, now time.Time) error {
	source, err := runtimeobs.StaffedCollectionSource(project)
	if err != nil || source == "" {
		return err
	}
	actor, scope, err := runtimeobs.CollectionActorWithScope(source, project, now)
	if err != nil {
		return err
	}
	if actor.Role != "controller" || task == scope.SourceTask {
		return fmt.Errorf("exact Controller for a new staffed-fixture task required")
	}
	switch phase {
	case "assignment":
		if path != scope.Owner.AgentPath && (scope.Staff.Reviewer == nil || path != scope.Staff.Reviewer.Path) {
			return fmt.Errorf("staffed fixture may assign only its designated Worker or Reviewer")
		}
	case "closure":
		if path != actor.AgentPath || requiredAttempt == "" {
			return fmt.Errorf("isolated closure must attributed to the exact Controller attempt")
		}
	}
	if err := verifyFixtureApproval(project, task, scope, actor); err != nil {
		return err
	}
	live, err := runtimeobs.ReadT3Execution(actor.Selector, now)
	if err != nil {
		return err
	}
	ledger, err := runtimeobs.BuildLedger(project, 0, now)
	if err != nil {
		return err
	}
	for _, a := range ledger.Attempts {
		if !a.Terminal && a.TaskID == task && a.AgentPath == actor.AgentPath && a.RuntimeAgentID == actor.Selector.SessionID && (requiredAttempt == "" || requiredAttempt == a.AttemptID) &&
			a.BindingState == runtimeobs.BindingBound && runtimeobs.HasObservedExecution(a) && a.NativeReceipt != nil &&
			live.State == runtimeobs.StateRunning && live.RunID == a.NativeReceipt.RunID && live.NativeAttemptID == a.NativeReceipt.NativeAttemptID {
			return runtimeobs.RequireCollectionACK(project, task, a.RuntimeAgentID, a.AttemptID, actor.Role, now, phase)
		}
	}
	return fmt.Errorf("current staffed-fixture Controller episode required")
}

// These are the scopes established by observe-t3 and its reporting check.
func t3StartSteps(result runtimeobs.WorkerStartResult) map[string]string {
	steps := map[string]string{
		"input_identity":     "unverified",
		"current_execution":  "unverified",
		"binding":            "unverified",
		"role_policy":        "separate_evidence_required",
		"activity":           "unverified",
		"dispatch":           "separate_evidence_required",
		"handoff_claim":      "separate_evidence_required",
		"execution_approval": "separate_evidence_required",
	}
	switch result.Stage {
	case "assignment", "observation", "binding", "activity_reporting":
		steps["input_identity"] = "checked"
	}
	if result.Stage == "binding" || result.Status == "bound" {
		steps["current_execution"] = "verified"
	}
	if result.Status == "bound" {
		steps["binding"] = "verified"
	}
	return steps
}

type t3RecoveryCandidate struct {
	Status    string `json:"status"`
	AttemptID string `json:"attempt_id,omitempty"`
	ThreadID  string `json:"thread_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
}

func t3ControllerRecovery(project, task string, now time.Time) t3RecoveryCandidate {
	decision, err := projectContractDecision(project, task)
	if err != nil || decision.RolePolicyError != "" || decision.RolePolicy == nil ||
		decision.RolePolicy.Operational.AgentPath != "/root/controller" {
		return t3RecoveryCandidate{Status: "no_exact_role_evidence"}
	}
	ledger, err := runtimeobs.BuildLedger(project, 0, now)
	if err != nil {
		return t3RecoveryCandidate{Status: "read_unavailable"}
	}
	return findT3ControllerCandidate(ledger.Attempts, task, decision.RolePolicy.Operational.NativeID, func(selector runtimeobs.T3Selector) (runtimeobs.T3Receipt, error) {
		return runtimeobs.ReadT3Execution(selector, now)
	})
}

// The current role owner is selected from exact, observed task bindings. A
// live provider read must agree with the bound episode before suggesting it.
func findT3ControllerCandidate(attempts []runtimeobs.Attempt, task, native string, read func(runtimeobs.T3Selector) (runtimeobs.T3Receipt, error)) t3RecoveryCandidate {
	result := t3RecoveryCandidate{Status: "no_exact_binding_evidence"}
	if native == "" {
		return result
	}
	var candidate *runtimeobs.Attempt
	for i := range attempts {
		a := &attempts[i]
		if a.TaskID != task || a.AgentPath != "/root/controller" || a.RuntimeAgentID != native ||
			a.BindingState != runtimeobs.BindingBound || !runtimeobs.HasObservedExecution(*a) || a.NativeReceipt == nil ||
			a.NativeReceipt.ThreadID == "" || a.NativeReceipt.CanonicalProject == "" {
			continue
		}
		if result.Status == "no_exact_binding_evidence" {
			result.Status = "stale_binding"
		}
		if a.Terminal {
			continue
		}
		if candidate != nil {
			return t3RecoveryCandidate{Status: "ambiguous_binding"}
		}
		candidate = a
	}
	if candidate == nil {
		return result
	}
	prior := candidate.NativeReceipt
	live, err := read(runtimeobs.T3Selector{CanonicalProject: prior.CanonicalProject, ThreadID: prior.ThreadID, SessionID: prior.SessionID, RuntimeAgentID: native})
	if err != nil {
		return t3RecoveryCandidate{Status: "current_run_unverified"}
	}
	if live.State != runtimeobs.StateRunning || live.RunID != prior.RunID || live.NativeAttemptID != prior.NativeAttemptID {
		return t3RecoveryCandidate{Status: "stale_binding"}
	}
	return t3RecoveryCandidate{Status: "verified_active", AttemptID: candidate.AttemptID, ThreadID: live.ThreadID, RunID: live.RunID}
}

func writeT3Result(out io.Writer, asJSON bool, v map[string]any) int {
	if asJSON {
		_ = json.NewEncoder(out).Encode(v)
	} else {
		fmt.Fprintln(out, v)
	}
	return 0
}
