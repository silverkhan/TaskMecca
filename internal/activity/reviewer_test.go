package activity

import (
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
	"testing"
)

func TestA90ReviewerActivityAttributionAndReadOnlyBoundary(t *testing.T) {
	e := validEvent()
	e.Role = RoleReviewer
	e.Type = ControllerReview
	e.AssignmentID = "assignment"
	e.AgentID = "native"
	a := runtimeobs.Attempt{AttemptID: e.RuntimeAttemptID, RuntimeAgentID: e.AgentID, TaskID: e.TaskID, AgentPath: "/root/controller/reviewer/raichyu", BindingState: runtimeobs.BindingBound, CurrentState: runtimeobs.StateRunning, BindingEvidence: map[string]string{"assignment_id": e.AssignmentID}}
	assignments := []runtimeobs.Assignment{{AssignmentID: e.AssignmentID, TaskID: e.TaskID, AgentPath: a.AgentPath}}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAttribution(e, []runtimeobs.Attempt{a}, assignments); err != nil {
		t.Fatal(err)
	}
	e.Role = RoleWorker
	if err := ValidateAttribution(e, []runtimeobs.Attempt{a}, assignments); err == nil {
		t.Fatal("Worker label impersonated Reviewer")
	}
	e.Role = RoleReviewer
	e.Type = Implementation
	if err := e.Validate(); err == nil {
		t.Fatal("Reviewer recorded implementation")
	}
	e.Role = RoleWorker
	if err := e.Validate(); err != nil {
		t.Fatal("legacy Worker activity changed", err)
	}
}

func TestA117ReviewerActivityUsesExactPolicyOwnerForWorkerPath(t *testing.T) {
	event := validEvent()
	event.Role = RoleReviewer
	event.Type = ControllerReview
	event.AssignmentID = "review-assignment"
	event.AgentID = "reviewer"
	attempt := runtimeobs.Attempt{
		AttemptID: event.RuntimeAttemptID, RuntimeAgentID: event.AgentID, TaskID: event.TaskID,
		AgentPath: "/root/controller/naong", BindingState: runtimeobs.BindingBound,
		CurrentState: runtimeobs.StateRunning, BindingEvidence: map[string]string{"assignment_id": event.AssignmentID},
	}
	assignments := []runtimeobs.Assignment{{AssignmentID: event.AssignmentID, TaskID: event.TaskID, AgentPath: attempt.AgentPath}}
	policy := &rolepolicy.Policy{
		Reviewer:       rolepolicy.Owner{Role: "worker", AgentPath: attempt.AgentPath, NativeID: event.AgentID},
		Implementation: rolepolicy.Owner{Role: "worker", AgentPath: "/root/controller/pairi", NativeID: "implementation"},
	}
	for name, want := range map[string]bool{"exact": true, "wrong native": false, "wrong assignment": false, "wrong task": false, "self review": false} {
		t.Run(name, func(t *testing.T) {
			candidate := event
			reviewPolicy := *policy
			switch name {
			case "wrong native":
				reviewPolicy.Reviewer.NativeID = "other"
			case "wrong assignment":
				candidate.AssignmentID = "worker-assignment"
			case "wrong task":
				candidate.TaskID = "OTHER"
			case "self review":
				reviewPolicy.Implementation.NativeID = candidate.AgentID
			}
			if err := ValidateReviewerAttribution(candidate, []runtimeobs.Attempt{attempt}, assignments, &reviewPolicy); (err == nil) != want {
				t.Fatalf("attributed=%t err=%v", err == nil, err)
			}
		})
	}
}
