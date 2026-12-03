package webui

import (
	stdcontext "context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

var workflowCommitToken = regexp.MustCompile(`\b(?:[0-9a-f]{64}|[0-9a-f]{40})\b`)
var workflowReviewKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func workflowReviewTerminal(ctx stdcontext.Context, project string, a runtimeobs.Attempt, now time.Time) time.Time {
	if a.NativeReceipt != nil && a.StateEvidenceSource == runtimeobs.EvidenceT3 && runtimeobs.HasObservedExecution(a) {
		r := a.NativeReceipt
		if !a.Terminal {
			sel := runtimeobs.T3Selector{CanonicalProject: project, ThreadID: r.ThreadID, RunID: r.RunID, NativeAttemptID: r.NativeAttemptID, SessionID: a.SessionID, RuntimeAgentID: a.RuntimeAgentID}
			proof, err := runtimeobs.ReadT3WorkflowTerminal(ctx, sel, now)
			if err != nil || proof.StartedAt != r.StartedAt {
				return time.Time{}
			}
			r = &proof
		}
		if r.State == runtimeobs.StateCompleted {
			at, err := time.Parse(time.RFC3339Nano, r.CompletedAt)
			start, startErr := time.Parse(time.RFC3339Nano, r.StartedAt)
			if err == nil && startErr == nil && !at.Before(start) && !at.After(now) {
				return at
			}
		}
	}
	if a.Terminal && a.CurrentState == runtimeobs.StateCompleted && a.StateEvidenceSource == runtimeobs.EvidenceHook &&
		a.TurnID != "" && runtimeobs.HasObservedExecution(a) {
		at, err := time.Parse(time.RFC3339Nano, a.EndedAt)
		if err == nil && !at.After(now) {
			return at
		}
	}
	return time.Time{}
}

func workflowOfficialReportRoot(project, task, attempt, path string, roots []string) string {
	if !workflowReviewKey.MatchString(task) || !workflowReviewKey.MatchString(attempt) {
		return ""
	}
	allowed := []string{filepath.Join(project, "_task_mecca", "data", "handoff-evidence", task)}
	for _, root := range roots {
		if root != project {
			allowed = append(allowed, root)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		allowed = append(allowed, filepath.Join(home, ".local", "state", "task-mecca-reviews", task, attempt))
	}
	return workflowReportWorktree(path, allowed)
}

func workflowReviewResultKind(verdict string) bool {
	return verdict == "accepted" || verdict == "rejected" || verdict == "needs_changes"
}

// A native statement supplies the immutable source manifest. Confirm every
// declared digest against the exact reviewed Git object, never mutable HEAD.
func workflowNativeSourceMatches(ctx stdcontext.Context, workspace, commit string, scope []string, source rolepolicy.Source) bool {
	if len(source.Files) == 0 || len(source.Files) > 128 {
		return false
	}
	args := []string{"--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", commit, "--"}
	names, ok := workflowGit(ctx, workspace, append(args, scope...)...)
	if !ok {
		return false
	}
	for _, path := range strings.Split(string(names), "\x00") {
		if path != "" && (source.Files[path] == "" || source.Files[path] == "absent") {
			return false
		}
	}
	for path, digest := range source.Files {
		if !filepath.IsLocal(path) || filepath.ToSlash(filepath.Clean(path)) != path || !rolepolicy.Covers(scope, path) {
			return false
		}
		if digest == "absent" {
			names, ok := workflowGit(ctx, workspace, "--literal-pathspecs", "ls-tree", "--name-only", commit, "--", path)
			if !ok || len(names) != 0 {
				return false
			}
			continue
		}
		if actual := workflowBlobDigest(ctx, workspace, commit, path); actual == "" || actual != digest {
			return false
		}
	}
	for _, path := range scope {
		found := false
		for file := range source.Files {
			if rolepolicy.Covers([]string{path}, file) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func workflowBlobDigest(ctx stdcontext.Context, workspace, commit, path string) string {
	cmd := workflowGitCommand(ctx, workspace, "cat-file", "blob", commit+":"+path)
	return workflowHashGitOutput(cmd)
}

func workflowHashGitOutput(cmd *exec.Cmd) string {
	r, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return ""
	}
	const limit = 32 << 20
	hash := sha256.New()
	n, readErr := io.Copy(hash, io.LimitReader(r, limit+1))
	if n > limit {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil || n > limit {
		return ""
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func workflowNativeReviewResult(ctx stdcontext.Context, project, task string, link rolepolicy.WorkflowReviewLink, roots []string,
	attempt runtimeobs.Attempt, terminal, now time.Time, prior activity.WorkflowReviewResult) *activity.WorkflowReviewResult {
	if terminal.IsZero() {
		return nil
	}
	p, r := link.Policy, link.Policy.Review
	if r == nil || r.SourceWorkspace != p.Workspace || filepath.Ext(r.ReportFile) != ".md" {
		return nil
	}
	workspace := p.Workspace
	if workflowReportWorktree(filepath.Join(workspace, "HEAD"), roots) != workspace {
		// The registered repository retains the same Git objects even
		// after the implementation worktree is removed.
		workspace = project
		if workflowReportWorktree(filepath.Join(workspace, "HEAD"), roots) != workspace {
			return nil
		}
	}
	root := workflowOfficialReportRoot(project, task, attempt.AttemptID, r.ReportFile, roots)
	if root == "" || root == p.Workspace {
		return nil
	}
	body, err := rolepolicy.ReadWorkflowReport(root, r.ReportFile)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	if r.ReportSHA256 != "" && r.ReportSHA256 != digest {
		return nil
	}
	if prior.EvidenceSource == "native_review_declaration" && prior.AttemptID == attempt.AttemptID &&
		prior.NativeID == attempt.RuntimeAgentID && prior.ReportSHA256 == digest && prior.ResultObservedAt.Equal(terminal) {
		return &prior
	}
	statement, err := runtimeobs.ReadWorkflowNativeReview(ctx, attempt, task, digest, terminal)
	if err != nil || !workflowReviewResultKind(statement.Result) || statement.ImplementationNativeID != p.Implementation.NativeID {
		return nil
	}
	candidates := []string{r.SourceCommit}
	if r.SourceCommit == "" {
		candidates = workflowCommitToken.FindAllString(string(body), 33)
		if len(candidates) > 32 {
			return nil
		}
	}
	seen := map[string]bool{}
	commit := ""
	for _, candidate := range candidates {
		if !workflowCommit.MatchString(candidate) || seen[candidate] {
			continue
		}
		seen[candidate] = true
		verified, ok := workflowGit(ctx, workspace, "rev-parse", "--verify", candidate+"^{commit}")
		if !ok || strings.TrimSpace(string(verified)) != candidate || !workflowNativeSourceMatches(ctx, workspace, candidate, p.Scope, statement.Source) {
			continue
		}
		if commit != "" {
			return nil // the statement does not distinguish these commits
		}
		commit = candidate
	}
	if commit == "" {
		return nil
	}
	return &activity.WorkflowReviewResult{Commit: commit, Verdict: statement.Result, AttemptID: attempt.AttemptID, NativeID: attempt.RuntimeAgentID,
		DecisionID: link.ID, ReportSHA256: digest, LinkedAt: link.LinkedAt, VerifiedAt: time.Now().UTC(),
		ResultObservedAt: terminal, ResultTimeSource: "native_terminal", EvidenceSource: "native_review_declaration"}
}
