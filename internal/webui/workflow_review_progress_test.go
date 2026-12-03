package webui

import (
	stdcontext "context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

func TestWorkflowReviewResultRequiresLinkedReportAndExactSource(t *testing.T) {
	project := t.TempDir()
	project, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	reviewer := filepath.Join(project, "reviewer")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", project}, args...)...)
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	git("init", "-q")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "--allow-empty", "-qm", "fixture")
	commit := git("rev-parse", "HEAD")
	git("worktree", "add", "--detach", "--no-checkout", reviewer, commit)
	now := time.Now()
	path := filepath.Join(reviewer, "REPORT.md")
	link := rolepolicy.WorkflowReviewLink{ID: "review-linked", LinkedAt: now,
		Policy: rolepolicy.Policy{Workspace: project, Reviewer: rolepolicy.Owner{NativeID: "review-native", AgentPath: "/root/controller/reviewer"},
			Review: &rolepolicy.Review{AttemptID: "review-attempt", ReportFile: path, SourceWorkspace: project, SourceCommit: commit}}}
	a := runtimeobs.Attempt{TaskID: "A-1", AttemptID: "review-attempt", AgentPath: link.Policy.Reviewer.AgentPath,
		RuntimeAgentID: "review-native", SessionID: "review-native", BindingState: runtimeobs.BindingBound,
		StateObservationQuality: runtimeobs.QualityObserved, StateEvidenceSource: runtimeobs.EvidenceHook}
	body := []byte("독립 검수 결과는 수정 필요입니다.\n검수 대상: " + commit)
	hash := sha256.Sum256(body)
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	meta := []byte(fmt.Sprintf(`{"task_id":"A-1","reviewer_attempt":"review-attempt","reviewer_native":"review-native","reviewed_source_commit":%q,"verdict":"needs_changes","report_sha256":"%x"}`, commit, hash))
	if err := os.WriteFile(filepath.Join(reviewer, "REPORT.json"), meta, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := stdcontext.Background()
	roots := workflowWorktrees(ctx, project)
	if result := workflowReadReviewResult(ctx, "A-1", link, roots, a, now); result == nil || result.Commit != commit || result.Verdict != "needs_changes" || result.DurationMillis != nil {
		t.Fatalf("unexpected verified result: %+v", result)
	}
	if result := workflowReadReviewResult(ctx, "A-2", link, roots, a, now); result != nil {
		t.Fatalf("foreign task: %+v", result)
	}
	wrong := a
	wrong.RuntimeAgentID = "foreign"
	if result := workflowReadReviewResult(ctx, "A-1", link, roots, wrong, now); result != nil {
		t.Fatalf("foreign reviewer: %+v", result)
	}
	if err := os.WriteFile(path, append(body, '!'), 0600); err != nil {
		t.Fatal(err)
	}
	if result := workflowReadReviewResult(ctx, "A-1", link, roots, a, now); result != nil {
		t.Fatalf("modified report: %+v", result)
	}
}

func TestWorkflowDBVerificationMatchesCurrentRevisionAndActor(t *testing.T) {
	now := time.Now()
	commit := strings.Repeat("a", 40)
	worker := rolepolicy.Owner{AgentPath: "/root/controller/w", NativeID: "worker"}
	a := runtimeobs.Attempt{TaskID: "A-1", AttemptID: "attempt", AgentPath: worker.AgentPath, RuntimeAgentID: worker.NativeID,
		BindingState: runtimeobs.BindingBound, BindingEvidence: map[string]string{"assignment_id": "assignment"},
		StateObservationQuality: runtimeobs.QualityObserved, StateEvidenceSource: runtimeobs.EvidenceHook}
	start := activity.Event{TaskID: a.TaskID, RuntimeAttemptID: a.AttemptID, AgentID: a.RuntimeAgentID, EventID: "start",
		AssignmentID: "assignment", Role: activity.RoleWorker, Action: activity.Start, OccurredAt: now.Add(-time.Second),
		RunEvidence: &activity.RunEvidence{Scope: "db_integration", GitSHA: commit}}
	other := start
	other.OccurredAt = now
	other.RunEvidence = &activity.RunEvidence{Scope: "db_integration", GitSHA: strings.Repeat("b", 40), Result: "passed"}
	other.Action = activity.Stop
	attempts, counts := map[string]runtimeobs.Attempt{a.AttemptID: a}, map[string]int{a.AttemptID: 1}
	check := func(events ...activity.Event) *activity.WorkflowVerification {
		return workflowDBVerification(a.TaskID, commit, rolepolicy.Policy{Implementation: worker}, events, attempts, counts, now)
	}
	if result := check(start, other); result == nil || result.Status != "reported_started" || result.EventID != "start" {
		t.Fatalf("stale result inherited: %+v", result)
	}
	start.AssignmentID = "foreign"
	if result := check(start, other); result != nil {
		t.Fatalf("foreign assignment linked: %+v", result)
	}
}
