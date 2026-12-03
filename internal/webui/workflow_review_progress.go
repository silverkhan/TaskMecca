package webui

import (
	"bytes"
	stdcontext "context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

var workflowCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type workflowReviewReport struct {
	TaskID       string `json:"task_id"`
	ReviewNative string `json:"reviewer_native"`
	Attempt      string `json:"reviewer_attempt"`
	SourceCommit string `json:"source_commit"`
	Reviewed     string `json:"reviewed_source_commit"`
	Verdict      string `json:"verdict"`
	MarkdownHash string `json:"report_sha256"`
}

func workflowGit(ctx stdcontext.Context, worktree string, args ...string) ([]byte, bool) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-C", worktree}, args...)...)
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GIT_") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1")
	reader, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, false
	}
	const limit = 256 << 10
	out, readErr := io.ReadAll(io.LimitReader(reader, limit+1))
	if len(out) > limit {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	return out, readErr == nil && waitErr == nil && len(out) <= limit
}

func workflowWorktrees(ctx stdcontext.Context, project string) []string {
	out, ok := workflowGit(ctx, project, "worktree", "list", "--porcelain", "-z")
	if !ok {
		return nil
	}
	var paths []string
	for _, part := range strings.Split(string(out), "\x00") {
		if worktree, ok := strings.CutPrefix(part, "worktree "); ok && filepath.IsAbs(worktree) {
			canonical, err := filepath.EvalSymlinks(worktree)
			if err == nil && canonical == worktree {
				paths = append(paths, worktree)
			}
		}
	}
	return paths
}

func workflowReportWorktree(path string, worktrees []string) string {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ""
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.EqualFold(part, ".git") {
			return ""
		}
	}
	matched := ""
	for _, root := range worktrees {
		if child, err := filepath.Rel(root, path); err == nil && child != "." && filepath.IsLocal(child) && len(root) > len(matched) {
			matched = root
		}
	}
	return matched
}

func workflowReadReviewResult(ctx stdcontext.Context, task string, link rolepolicy.WorkflowReviewLink, roots []string, attempt runtimeobs.Attempt, now time.Time) *activity.WorkflowReviewResult {
	p := link.Policy
	r := p.Review
	if r == nil || r.SourceWorkspace != p.Workspace || workflowReportWorktree(filepath.Join(r.SourceWorkspace, "HEAD"), roots) != r.SourceWorkspace {
		return nil
	}
	root := workflowReportWorktree(r.ReportFile, roots)
	if root == "" || root == p.Workspace || filepath.Ext(r.ReportFile) != ".md" {
		return nil
	}
	if attempt.TaskID != task || attempt.AttemptID != r.AttemptID || attempt.AgentPath != p.Reviewer.AgentPath ||
		attempt.SessionID != p.Reviewer.NativeID || attempt.RuntimeAgentID != p.Reviewer.NativeID ||
		attempt.BindingState != runtimeobs.BindingBound || !runtimeobs.HasObservedExecution(attempt) {
		return nil
	}
	raw, err := rolepolicy.ReadWorkflowReport(root, strings.TrimSuffix(r.ReportFile, ".md")+".json")
	if err != nil {
		return nil
	}
	var report workflowReviewReport
	if json.Unmarshal(raw, &report) != nil || report.TaskID != task || report.Attempt != r.AttemptID || report.ReviewNative != p.Reviewer.NativeID {
		return nil
	}
	commit := report.SourceCommit
	if commit == "" {
		commit = report.Reviewed
	}
	if !workflowCommit.MatchString(commit) || (report.Reviewed != "" && report.Reviewed != commit) ||
		(r.SourceCommit != "" && r.SourceCommit != commit) {
		return nil
	}
	switch report.Verdict {
	case "accepted", "rejected", "needs_changes":
	default:
		return nil
	}
	markdown, err := rolepolicy.ReadWorkflowReport(root, r.ReportFile)
	if err != nil {
		return nil
	}
	digest := sha256.Sum256(markdown)
	if hex.EncodeToString(digest[:]) != report.MarkdownHash ||
		(r.ReportSHA256 != "" && r.ReportSHA256 != report.MarkdownHash) || !bytes.Contains(markdown, []byte(commit)) {
		return nil
	}
	gitCommit, ok := workflowGit(ctx, p.Workspace, "rev-parse", "--verify", commit+"^{commit}")
	if !ok || strings.TrimSpace(string(gitCommit)) != commit {
		return nil
	}
	return &activity.WorkflowReviewResult{Commit: commit, Verdict: report.Verdict, AttemptID: attempt.AttemptID, NativeID: attempt.RuntimeAgentID,
		DecisionID: link.ID, ReportSHA256: report.MarkdownHash, LinkedAt: link.LinkedAt, VerifiedAt: now}
}

func workflowImplementationRevision(ctx stdcontext.Context, project, task string, link rolepolicy.WorkflowReviewLink, roots []string, attempts []runtimeobs.Attempt, now time.Time) *activity.WorkflowSourceRevision {
	p := link.Policy
	if p.Workspace == project || workflowReportWorktree(filepath.Join(p.Workspace, "HEAD"), roots) != p.Workspace {
		return nil
	}
	bound := false
	for _, a := range attempts {
		if a.TaskID == task && a.AgentPath == p.Implementation.AgentPath && a.RuntimeAgentID == p.Implementation.NativeID &&
			a.BindingState == runtimeobs.BindingBound && a.BindingEvidence["assignment_id"] != "" && runtimeobs.HasObservedExecution(a) {
			bound = true
		}
	}
	if !bound {
		return nil
	}
	raw, ok := workflowGit(ctx, p.Workspace, "log", "-1", "--format=%H%x00%cI", "--before="+now.UTC().Format(time.RFC3339Nano), "HEAD", "--")
	if !ok {
		return nil
	}
	commit, timestamp, found := strings.Cut(strings.TrimSpace(string(raw)), "\x00")
	at, err := time.Parse(time.RFC3339Nano, timestamp)
	if !found || !workflowCommit.MatchString(commit) || err != nil || at.After(now) {
		return nil
	}
	changed, ok := workflowGit(ctx, p.Workspace, "diff-tree", "--root", "--no-commit-id", "--name-only", "-r", "-z", commit, "--")
	if !ok {
		return nil
	}
	for _, path := range strings.Split(string(changed), "\x00") {
		if path != "" && rolepolicy.Covers(p.Scope, filepath.ToSlash(path)) {
			return &activity.WorkflowSourceRevision{Commit: commit, Source: "linked_implementation_worktree_git", DecisionID: link.ID, At: at}
		}
	}
	return nil
}

func workflowReviewProgress(project, task, raw string, events []activity.Event, attempts []runtimeobs.Attempt, rows []activity.WorkflowRow, now time.Time) *activity.WorkflowReviewProgress {
	out := &activity.WorkflowReviewProgress{Status: "unknown", ReviewState: "unknown", Reviews: []activity.WorkflowReviewResult{}}
	links, err := rolepolicy.ReadWorkflowReviewLinks(project, task, raw, now)
	if err != nil || len(links) == 0 || len(links) > 24 {
		return out
	}
	ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), time.Second)
	defer cancel()
	roots := workflowWorktrees(ctx, project)
	if len(roots) == 0 {
		return out
	}
	exact := map[string]runtimeobs.Attempt{}
	counts := map[string]int{}
	for _, a := range attempts {
		exact[a.AttemptID] = a
		counts[a.AttemptID]++
	}
	published := map[string]string{}
	conflicted := map[string]bool{}
	linkedAttempts := map[string]bool{}
	var results []activity.WorkflowReviewResult
	for _, link := range links {
		p := link.Policy
		if p.Review != nil {
			linkedAttempts[p.Review.AttemptID] = true
		}
		if p.Review == nil || counts[p.Review.AttemptID] != 1 {
			continue
		}
		a := exact[p.Review.AttemptID]
		history, err := runtimeobs.ProductImplementationHistory(project, task, &p, now)
		if err != nil || rolepolicy.ValidateImplementationHistory(task, runtimeobs.PolicyIdentity(a), history) != nil {
			continue
		}
		report := workflowReadReviewResult(ctx, task, link, roots, a, now)
		if report == nil {
			continue
		}
		key := report.AttemptID
		if prior, ok := published[key]; ok {
			conflicted[key] = prior != report.ReportSHA256 || conflicted[key]
			continue
		}
		published[key] = report.ReportSHA256
		results = append(results, *report)
	}
	seenReports := map[string]bool{}
	for _, result := range results {
		if conflicted[result.AttemptID] || seenReports[result.ReportSHA256] {
			continue
		}
		seenReports[result.ReportSHA256] = true
		measured := 0
		for _, row := range rows {
			if row.AgentID != result.NativeID {
				continue
			}
			for _, v := range row.Intervals {
				if v.AttemptID == result.AttemptID && v.Measured && v.End != nil &&
					(v.Type == string(activity.ControllerReview) || v.Type == string(activity.ControllerReReview)) && v.Outcome == result.Verdict {
					measured++
					result.DurationMillis = v.DurationMillis
				}
			}
		}
		if measured != 1 {
			result.DurationMillis = nil
		}
		out.Reviews = append(out.Reviews, result)
	}
	if count := len(out.Reviews); count > 0 {
		out.Status, out.CompletedCount = "observed", &count
		out.LatestReviewed = &out.Reviews[count-1]
	}
	latest := links[len(links)-1]
	out.Implementation = workflowImplementationRevision(ctx, project, task, latest, roots, attempts, now)
	if out.Implementation != nil {
		for _, review := range out.Reviews {
			if review.Commit == out.Implementation.Commit {
				out.ReviewState = review.Verdict
			}
		}
		if out.ReviewState == "unknown" {
			r := latest.Policy.Review
			if r != nil && r.SourceCommit == out.Implementation.Commit && counts[r.AttemptID] == 1 {
				a := exact[r.AttemptID]
				at, valid := time.Parse(time.RFC3339Nano, a.LastObservedAt)
				if valid == nil && !at.After(now) && now.Sub(at) <= 2*time.Minute && !a.Terminal && a.CurrentState == runtimeobs.StateRunning &&
					a.TaskID == task && a.AgentPath == latest.Policy.Reviewer.AgentPath && a.RuntimeAgentID == latest.Policy.Reviewer.NativeID &&
					a.BindingState == runtimeobs.BindingBound && runtimeobs.HasObservedExecution(a) &&
					workflowReportWorktree(r.ReportFile, roots) != "" {
					out.ReviewState = "execution_observed"
					out.CurrentReview = &activity.WorkflowVerification{Status: out.ReviewState, Commit: r.SourceCommit, Source: "linked_review_runtime", EventID: latest.ID, At: at}
					root := workflowReportWorktree(r.ReportFile, roots)
					_, reportErr := rolepolicy.ReadWorkflowReport(root, r.ReportFile)
					_, metadataErr := rolepolicy.ReadWorkflowReport(root, strings.TrimSuffix(r.ReportFile, ".md")+".json")
					if len(linkedAttempts) == 1 && out.CompletedCount == nil && os.IsNotExist(reportErr) && os.IsNotExist(metadataErr) {
						zero := 0
						out.Status, out.CompletedCount = "observed_zero", &zero
					}
				}
			}
		}
		out.DBVerification = workflowDBVerification(task, out.Implementation.Commit, latest.Policy, events, exact, counts, now)
	}
	return out
}

func workflowDBVerification(task, commit string, p rolepolicy.Policy, events []activity.Event, exact map[string]runtimeobs.Attempt, counts map[string]int, now time.Time) *activity.WorkflowVerification {
	var latest *activity.WorkflowVerification
	for _, e := range events {
		r := e.RunEvidence
		a := exact[e.RuntimeAttemptID]
		if e.TaskID != task || r == nil || r.GitSHA != commit || r.Scope != "db_integration" || e.Role != activity.RoleWorker ||
			e.AgentID != p.Implementation.NativeID || e.AgentID != a.RuntimeAgentID || a.AgentPath != p.Implementation.AgentPath ||
			a.TaskID != task || a.BindingState != runtimeobs.BindingBound || e.AssignmentID == "" ||
			e.AssignmentID != a.BindingEvidence["assignment_id"] || counts[e.RuntimeAttemptID] != 1 ||
			!runtimeobs.HasObservedExecution(a) || e.OccurredAt.After(now) || (latest != nil && !e.OccurredAt.After(latest.At)) {
			continue
		}
		status := ""
		switch e.Action {
		case activity.Start, activity.Switch:
			status = "reported_started"
		case activity.Stop:
			switch r.Result {
			case "passed", "failed", "cancelled":
				status = "reported_" + r.Result
			}
		}
		if status != "" {
			latest = &activity.WorkflowVerification{Status: status, Commit: commit, Source: "worker_activity_report", EventID: e.EventID, At: e.OccurredAt}
		}
	}
	return latest
}
