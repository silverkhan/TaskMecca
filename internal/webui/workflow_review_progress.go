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
	"sort"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

var workflowCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

type workflowReviewReport struct {
	TaskID        string `json:"task_id"`
	ReviewNative  string `json:"reviewer_native"`
	SessionNative string `json:"reviewer_native_session_id"`
	ActualNative  string `json:"actual_reviewer_native"`
	Attempt       string `json:"reviewer_attempt"`
	ActualAttempt string `json:"actual_reviewer_attempt"`
	SourceCommit  string `json:"source_commit"`
	Reviewed      string `json:"reviewed_source_commit"`
	Verdict       string `json:"verdict"`
	MarkdownHash  string `json:"report_sha256"`
}

func workflowGitCommand(ctx stdcontext.Context, worktree string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-C", worktree}, args...)...)
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GIT_") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1")
	return cmd
}

func workflowGit(ctx stdcontext.Context, worktree string, args ...string) ([]byte, bool) {
	cmd := workflowGitCommand(ctx, worktree, args...)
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
	markdownPath, jsonPath, valid := workflowReportPaths(r.ReportFile)
	if root == "" || root == p.Workspace || !valid {
		return nil
	}
	if attempt.TaskID != task || attempt.AttemptID != r.AttemptID || attempt.AgentPath != p.Reviewer.AgentPath ||
		attempt.SessionID != p.Reviewer.NativeID || attempt.RuntimeAgentID != p.Reviewer.NativeID ||
		attempt.BindingState != runtimeobs.BindingBound || !runtimeobs.HasObservedExecution(attempt) {
		return nil
	}
	raw, err := rolepolicy.ReadWorkflowReport(root, jsonPath)
	if err != nil {
		return nil
	}
	var report workflowReviewReport
	if json.Unmarshal(raw, &report) != nil || (report.TaskID != "" && report.TaskID != task) ||
		!workflowMatchingReviewFields(r.AttemptID, report.Attempt, report.ActualAttempt) ||
		!workflowMatchingReviewFields(p.Reviewer.NativeID, report.ReviewNative, report.SessionNative, report.ActualNative) {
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
	markdown, err := rolepolicy.ReadWorkflowReport(root, markdownPath)
	if err != nil {
		return nil
	}
	digest := sha256.Sum256(markdown)
	reportHash := hex.EncodeToString(digest[:])
	if (report.MarkdownHash != "" && report.MarkdownHash != reportHash) ||
		(r.ReportSHA256 != "" && r.ReportSHA256 != reportHash) || workflowMarkdownCommit(markdown) != commit {
		return nil
	}
	// An unpinned companion cannot change the verdict of the immutable
	// Markdown. Older companions without a task/hash also need the exact
	// task and both identities in the report and native publication below.
	if !workflowMarkdownVerdict(markdown, report.Verdict) ||
		((report.TaskID == "" || report.MarkdownHash == "") &&
			(!bytes.Contains(markdown, []byte(task)) || !bytes.Contains(markdown, []byte(r.AttemptID)) ||
				!bytes.Contains(markdown, []byte(p.Reviewer.NativeID)))) {
		return nil
	}
	gitCommit, ok := workflowGit(ctx, p.Workspace, "rev-parse", "--verify", commit+"^{commit}")
	if !ok || strings.TrimSpace(string(gitCommit)) != commit {
		return nil
	}
	return &activity.WorkflowReviewResult{Commit: commit, Verdict: report.Verdict, AttemptID: attempt.AttemptID, NativeID: attempt.RuntimeAgentID,
		DecisionID: link.ID, ReportSHA256: reportHash, LinkedAt: link.LinkedAt, VerifiedAt: time.Now().UTC()}
}

func workflowReportPaths(path string) (markdown, companion string, ok bool) {
	switch filepath.Ext(path) {
	case ".md":
		return path, strings.TrimSuffix(path, ".md") + ".json", true
	case ".json":
		return strings.TrimSuffix(path, ".json") + ".md", path, true
	default:
		return "", "", false
	}
}

func workflowMatchingReviewFields(expected string, fields ...string) bool {
	present := false
	for _, field := range fields {
		if field != "" {
			if field != expected {
				return false
			}
			present = true
		}
	}
	return present
}

var workflowVerdictToken = regexp.MustCompile(`\b(?:accepted|rejected|needs_changes)\b`)

func workflowReviewPreamble(markdown []byte) string {
	text := string(markdown)
	if cutoff := strings.Index(text, "\n## "); cutoff >= 0 {
		text = text[:cutoff]
	}
	if len(text) > 4096 {
		text = text[:4096]
	}
	return text
}

func workflowMarkdownCommit(markdown []byte) string {
	return workflowCommitToken.FindString(workflowReviewPreamble(markdown))
}

func workflowMarkdownVerdict(markdown []byte, expected string) bool {
	verdicts := workflowVerdictToken.FindAllString(workflowReviewPreamble(markdown), -1)
	if len(verdicts) == 0 {
		return false
	}
	for _, verdict := range verdicts {
		if verdict != expected {
			return false
		}
	}
	return true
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
	args := []string{"--literal-pathspecs", "log", "-1", "--first-parent", "--format=%H%x00%cI", "--before=" + now.UTC().Format(time.RFC3339Nano), "HEAD", "--"}
	raw, ok := workflowGit(ctx, p.Workspace, append(args, p.Scope...)...)
	if !ok {
		return nil
	}
	commit, timestamp, found := strings.Cut(strings.TrimSpace(string(raw)), "\x00")
	at, err := time.Parse(time.RFC3339Nano, timestamp)
	if !found || !workflowCommit.MatchString(commit) || err != nil || at.After(now) {
		return nil
	}
	return &activity.WorkflowSourceRevision{Commit: commit, Source: "linked_implementation_worktree_git", DecisionID: link.ID, At: at}
}

func workflowReviewProgress(project, task, raw string, events []activity.Event, attempts []runtimeobs.Attempt, rows []activity.WorkflowRow, now time.Time, previous ...*activity.WorkflowReviewProgress) *activity.WorkflowReviewProgress {
	out := &activity.WorkflowReviewProgress{Status: "unknown", ReviewState: "unknown", Reviews: []activity.WorkflowReviewResult{}}
	ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), 5*time.Second)
	defer cancel()
	var prior *activity.WorkflowReviewProgress
	if len(previous) > 0 {
		prior = previous[0]
	}
	links, linkErr := rolepolicy.ReadWorkflowReviewLinks(ctx, project, task, raw, now)
	out.RefreshIncomplete = linkErr != nil
	if len(links) == 0 {
		if out.RefreshIncomplete && workflowPriorProgressAt(prior, now) {
			return workflowRetainedReviewProgress(prior)
		}
		return out
	}
	roots := workflowWorktrees(ctx, project)
	if len(roots) == 0 {
		out.RefreshIncomplete = true
		if workflowPriorProgressAt(prior, now) {
			return workflowRetainedReviewProgress(prior)
		}
		return out
	}
	exact := map[string]runtimeobs.Attempt{}
	counts := map[string]int{}
	for _, a := range attempts {
		exact[a.AttemptID] = a
		counts[a.AttemptID]++
	}
	published := map[string]activity.WorkflowReviewResult{}
	conflicted := map[string]bool{}
	linkedAttempts := map[string]bool{}
	implemented := map[string]bool{}
	boundImplementers := map[string]bool{}
	for _, a := range attempts {
		if a.TaskID == task && a.BindingState == runtimeobs.BindingBound && runtimeobs.HasObservedExecution(a) &&
			counts[a.AttemptID] == 1 {
			boundImplementers[a.AgentPath+"\x00"+a.RuntimeAgentID] = true
		}
	}
	for _, link := range links {
		implemented[link.Policy.Implementation.NativeID] = true
	}
	for _, e := range events {
		a := exact[e.RuntimeAttemptID]
		if e.TaskID == task && e.Type == activity.Implementation && a.TaskID == task && e.AgentID == a.RuntimeAgentID &&
			e.AssignmentID != "" && e.AssignmentID == a.BindingEvidence["assignment_id"] && a.BindingState == runtimeobs.BindingBound {
			implemented[e.AgentID] = true
		}
	}
	independent := workflowReviewIndependence(ctx, project, task, links, attempts, events, now)
	terminals := map[string]time.Time{}
	checkedLinks := map[string]bool{}
	currentLinks := map[string]rolepolicy.WorkflowReviewLink{}
	priorResults := map[string]activity.WorkflowReviewResult{}
	if prior != nil {
		for _, review := range prior.Reviews {
			if !review.ResultObservedAt.After(now) && !review.LinkedAt.After(now) {
				priorResults[review.DecisionID] = review
			}
		}
	}
	for _, link := range links {
		currentLinks[link.ID] = link
		if r := link.Policy.Review; r != nil {
			linkedAttempts[r.AttemptID] = true
		}
	}
	out.LinkedCount = len(linkedAttempts)
	for i := len(links) - 1; i >= 0; i-- {
		if ctx.Err() != nil {
			break
		}
		link := links[i]
		p, r := link.Policy, link.Policy.Review
		if r == nil {
			continue
		}
		if counts[r.AttemptID] != 1 || implemented[p.Reviewer.NativeID] || !independent(link, exact[r.AttemptID]) ||
			!boundImplementers[p.Implementation.AgentPath+"\x00"+p.Implementation.NativeID] {
			continue
		}
		a := exact[r.AttemptID]
		if a.TaskID != task || a.AgentPath != p.Reviewer.AgentPath || a.SessionID != p.Reviewer.NativeID ||
			a.RuntimeAgentID != p.Reviewer.NativeID || a.BindingState != runtimeobs.BindingBound || !runtimeobs.HasObservedExecution(a) {
			continue
		}
		terminal, checked := terminals[a.AttemptID]
		if !checked {
			terminal = workflowReviewTerminal(ctx, project, a, now)
			terminals[a.AttemptID] = terminal
		}
		report := workflowReadReviewResult(ctx, task, link, roots, a, now)
		if report != nil {
			// An exact hash pinned by the Controller supplies publication
			// evidence. Older typed sidecars use the exact completed episode.
			if r.ReportSHA256 != "" {
				report.ResultObservedAt, report.ResultTimeSource = link.LinkedAt, "controller_report_link"
			} else if !terminal.IsZero() && (workflowPreviousReviewMatches(priorResults[link.ID], report, terminal) ||
				runtimeobs.VerifyLegacyWorkflowReviewPublication(ctx, a, task, r.ReportFile, report.Commit, report.Verdict,
					workflowDecisionTarget(link, report.Commit), terminal)) {
				report.ResultObservedAt, report.ResultTimeSource = terminal, "native_terminal"
			} else {
				report = nil
			}
			if report != nil {
				report.EvidenceSource = "linked_typed_review_report"
			}
		} else {
			report = workflowNativeReviewResult(ctx, project, task, link, roots, a, terminal, now, priorResults[link.ID])
		}
		checkedLinks[link.ID] = ctx.Err() == nil
		if report == nil {
			continue
		}
		key := report.AttemptID
		if prior, ok := published[key]; ok {
			conflicted[key] = prior.ReportSHA256 != report.ReportSHA256 || prior.Commit != report.Commit || prior.Verdict != report.Verdict || conflicted[key]
			if !conflicted[key] && report.LinkedAt.Before(prior.LinkedAt) {
				published[key] = *report
			}
			continue
		}
		published[key] = *report
	}
	if ctx.Err() != nil || out.RefreshIncomplete {
		out.RefreshIncomplete = true
		for id, result := range priorResults {
			if checkedLinks[id] {
				continue
			}
			link := currentLinks[id]
			r := link.Policy.Review
			a := exact[result.AttemptID]
			if _, seen := published[result.AttemptID]; !seen && r != nil && r.AttemptID == result.AttemptID &&
				counts[a.AttemptID] == 1 && a.TaskID == task && a.AgentPath == link.Policy.Reviewer.AgentPath &&
				runtimeobs.HasObservedExecution(a) && a.BindingState == runtimeobs.BindingBound &&
				a.RuntimeAgentID == result.NativeID && !implemented[result.NativeID] && independent(link, a) {
				published[result.AttemptID] = result
			}
		}
	}
	for _, result := range published {
		if conflicted[result.AttemptID] {
			continue
		}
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
	sort.Slice(out.Reviews, func(i, j int) bool {
		a, b := out.Reviews[i], out.Reviews[j]
		if a.ResultObservedAt.Equal(b.ResultObservedAt) {
			return a.AttemptID < b.AttemptID
		}
		return a.ResultObservedAt.Before(b.ResultObservedAt)
	})
	if count := len(out.Reviews); count > 0 {
		out.Status, out.CompletedCount = "observed", &count
		if count == 1 || out.Reviews[count-2].ResultObservedAt.Before(out.Reviews[count-1].ResultObservedAt) {
			out.LatestReviewed = &out.Reviews[count-1]
		}
	}
	out.UnverifiedCount = out.LinkedCount - len(out.Reviews)
	latest := links[len(links)-1]
	revisionCtx, cancelRevision := stdcontext.WithTimeout(stdcontext.Background(), 400*time.Millisecond)
	defer cancelRevision()
	out.Implementation = workflowImplementationRevision(revisionCtx, project, task, latest, roots, attempts, now)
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

func workflowRetainedReviewProgress(prior *activity.WorkflowReviewProgress) *activity.WorkflowReviewProgress {
	copy := *prior
	copy.RefreshIncomplete = true
	if copy.ReviewState == "execution_observed" {
		copy.CurrentReview = nil
		copy.ReviewState = "unknown"
	}
	return &copy
}

func workflowPriorProgressAt(prior *activity.WorkflowReviewProgress, now time.Time) bool {
	if prior == nil || (prior.Implementation != nil && prior.Implementation.At.After(now)) ||
		(prior.CurrentReview != nil && prior.CurrentReview.At.After(now)) ||
		(prior.DBVerification != nil && prior.DBVerification.At.After(now)) {
		return false
	}
	for _, r := range prior.Reviews {
		if r.LinkedAt.After(now) || r.ResultObservedAt.After(now) {
			return false
		}
	}
	return true
}

func workflowDecisionTarget(link rolepolicy.WorkflowReviewLink, commit string) bool {
	if r := link.Policy.Review; r != nil && r.SourceCommit == commit {
		return true
	}
	for _, token := range workflowDecisionCommitToken.FindAllString(link.Evidence, -1) {
		if strings.HasPrefix(commit, token) {
			return true
		}
	}
	return false
}

var workflowDecisionCommitToken = regexp.MustCompile(`[0-9a-f]{8,64}`)

func workflowPreviousReviewMatches(prior activity.WorkflowReviewResult, current *activity.WorkflowReviewResult, terminal time.Time) bool {
	return prior.EvidenceSource == "linked_typed_review_report" && prior.AttemptID == current.AttemptID &&
		prior.NativeID == current.NativeID && prior.ReportSHA256 == current.ReportSHA256 &&
		prior.Commit == current.Commit && prior.Verdict == current.Verdict && prior.ResultObservedAt.Equal(terminal)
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
