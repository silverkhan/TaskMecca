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
	"sync"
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
	if !workflowReviewBinding(task, link, attempt, now) {
		return nil
	}
	files := workflowReadReviewFiles("", task, link, roots)
	result := workflowTypedReviewResult(task, link, files, attempt)
	if result == nil || !workflowGitCommitExists(ctx, link.Policy.Workspace, result.Commit) {
		return nil
	}
	return result
}

func workflowReviewBinding(task string, link rolepolicy.WorkflowReviewLink, attempt runtimeobs.Attempt, now time.Time) bool {
	r := link.Policy.Review
	return r != nil && attempt.TaskID == task && attempt.AttemptID == r.AttemptID &&
		attempt.AgentPath == link.Policy.Reviewer.AgentPath && attempt.SessionID == link.Policy.Reviewer.NativeID &&
		attempt.RuntimeAgentID == link.Policy.Reviewer.NativeID && attempt.BindingState == runtimeobs.BindingBound &&
		runtimeobs.HasObservedExecution(attempt) && !workflowBindingAt(attempt, now).IsZero()
}

func workflowBindingAt(attempt runtimeobs.Attempt, now time.Time) time.Time {
	bound, err := time.Parse(time.RFC3339Nano, attempt.BindingAt)
	if err != nil || bound.After(now) {
		return time.Time{}
	}
	return bound
}

type workflowReviewFiles struct {
	markdown, companion []byte
	digest              string
	typedRoot           bool
	companionMissing    bool
	sameRootNative      bool
}

func workflowReadReviewFiles(project, task string, link rolepolicy.WorkflowReviewLink, roots []string) workflowReviewFiles {
	p, r := link.Policy, link.Policy.Review
	markdownPath, companionPath, valid := workflowReportPaths(r.ReportFile)
	if !valid || r.SourceWorkspace != p.Workspace {
		return workflowReviewFiles{}
	}
	root := workflowReportWorktree(r.ReportFile, roots)
	typed := root != "" && workflowReportWorktree(filepath.Join(p.Workspace, "HEAD"), roots) == p.Workspace
	sameRootNative := root == p.Workspace && root != ""
	if sameRootNative {
		// A registered canonical project can contain both product and
		// separately owned operational review evidence. Admit only the
		// exact linked Markdown beneath its configured evidence directory.
		if root != project || markdownPath != r.ReportFile {
			return workflowReviewFiles{}
		}
		evidenceRoot := filepath.Join(project, "_task_mecca", "data", "handoff-evidence")
		root = workflowReportWorktree(r.ReportFile, []string{evidenceRoot})
		typed = false
	} else if !typed && project != "" && markdownPath == r.ReportFile {
		root = workflowOfficialReportRoot(project, task, r.AttemptID, r.ReportFile, roots)
	}
	if root == "" || root == p.Workspace {
		return workflowReviewFiles{}
	}
	markdown, err := rolepolicy.ReadWorkflowReport(root, markdownPath)
	if err != nil {
		return workflowReviewFiles{}
	}
	companion, err := rolepolicy.ReadWorkflowReport(root, companionPath)
	if err != nil && !os.IsNotExist(err) {
		return workflowReviewFiles{}
	}
	digest := sha256.Sum256(markdown)
	return workflowReviewFiles{markdown: markdown, companion: companion, digest: hex.EncodeToString(digest[:]),
		typedRoot: typed, companionMissing: os.IsNotExist(err), sameRootNative: sameRootNative}
}

func workflowTypedReviewResult(task string, link rolepolicy.WorkflowReviewLink, files workflowReviewFiles, attempt runtimeobs.Attempt) *activity.WorkflowReviewResult {
	p, r := link.Policy, link.Policy.Review
	if !files.typedRoot || files.companionMissing {
		return nil
	}
	var report workflowReviewReport
	if !workflowDecodeReviewCompanion(files.companion, &report) || (report.TaskID != "" && report.TaskID != task) ||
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
	reportHash := files.digest
	if (report.MarkdownHash != "" && report.MarkdownHash != reportHash) ||
		(r.ReportSHA256 != "" && r.ReportSHA256 != reportHash) || workflowMarkdownCommit(files.markdown) != commit {
		return nil
	}
	// An unpinned companion cannot change the verdict of the immutable
	// Markdown. Older companions without a task/hash also need the exact
	// task and both identities in the report and native publication below.
	if !workflowMarkdownVerdict(files.markdown, report.Verdict) ||
		!rolepolicy.WorkflowVerdictTargetAgrees(string(files.markdown), commit) ||
		((report.TaskID == "" || report.MarkdownHash == "") &&
			(!bytes.Contains(files.markdown, []byte(task)) || !bytes.Contains(files.markdown, []byte(r.AttemptID)) ||
				!bytes.Contains(files.markdown, []byte(p.Reviewer.NativeID)))) {
		return nil
	}
	return &activity.WorkflowReviewResult{Commit: commit, Verdict: report.Verdict, AttemptID: attempt.AttemptID, NativeID: attempt.RuntimeAgentID,
		DecisionID: link.ID, ReportSHA256: reportHash, LinkedAt: link.LinkedAt, VerifiedAt: time.Now().UTC()}
}

func workflowDecodeReviewCompanion(raw []byte, report *workflowReviewReport) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for decoder.More() {
		field, err := decoder.Token()
		name, ok := field.(string)
		if err != nil || !ok {
			return false
		}
		name = strings.ToLower(name)
		if seen[name] {
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return false
		}
	}
	return json.Unmarshal(raw, report) == nil
}

func workflowGitCommitExists(ctx stdcontext.Context, workspace, commit string) bool {
	gitCommit, ok := workflowGit(ctx, workspace, "rev-parse", "--verify", commit+"^{commit}")
	return ok && strings.TrimSpace(string(gitCommit)) == commit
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
	return rolepolicy.WorkflowVerdictMatches(string(markdown), expected)
}

func workflowImplementationRevision(ctx stdcontext.Context, project, task string, link rolepolicy.WorkflowReviewLink, roots []string, attempts []runtimeobs.Attempt, now time.Time) *activity.WorkflowSourceRevision {
	p := link.Policy
	if p.Workspace == project || workflowReportWorktree(filepath.Join(p.Workspace, "HEAD"), roots) != p.Workspace {
		return nil
	}
	bound := false
	for _, a := range attempts {
		if a.TaskID == task && a.AgentPath == p.Implementation.AgentPath && a.RuntimeAgentID == p.Implementation.NativeID &&
			a.BindingState == runtimeobs.BindingBound && a.BindingEvidence["assignment_id"] != "" && runtimeobs.HasObservedExecution(a) && !workflowBindingAt(a, now).IsZero() {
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
	var prior *activity.WorkflowReviewProgress
	if len(previous) > 0 {
		prior = previous[0]
	}
	progress, _ := workflowReviewProgressFrom(project, task, raw, events, attempts, rows, now, prior, workflowReviewChecks{}, false)
	return progress
}

func workflowReviewProgressFrom(project, task, raw string, events []activity.Event, attempts []runtimeobs.Attempt, rows []activity.WorkflowRow, now time.Time, prior *activity.WorkflowReviewProgress, previous workflowReviewChecks, incrementally bool) (*activity.WorkflowReviewProgress, workflowReviewChecks) {
	out := &activity.WorkflowReviewProgress{Status: "unknown", ReviewState: "unknown", Reviews: []activity.WorkflowReviewResult{}}
	current := workflowReviewChecks{verified: map[workflowReviewProofKey]activity.WorkflowReviewResult{}, cursor: previous.cursor}
	ctx, cancel := stdcontext.WithTimeout(stdcontext.Background(), 5*time.Second)
	defer cancel()
	links, linkErr := rolepolicy.ReadWorkflowReviewLinks(ctx, project, task, raw, now)
	out.RefreshIncomplete = linkErr != nil
	if len(links) == 0 {
		return out, current
	}
	roots := workflowWorktrees(ctx, project)
	if len(roots) == 0 {
		out.RefreshIncomplete = true
		return out, current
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
	boundImplementers := map[string]time.Time{}
	type implementationBinding struct {
		at time.Time
		id string
	}
	currentImplementers := map[string]implementationBinding{}
	for _, a := range attempts {
		if a.TaskID == task && a.BindingState == runtimeobs.BindingBound && runtimeobs.HasObservedExecution(a) &&
			counts[a.AttemptID] == 1 {
			key := a.AgentPath + "\x00" + a.RuntimeAgentID
			at := workflowBindingAt(a, now)
			if at.IsZero() || a.BindingEvidence["assignment_id"] == "" {
				continue
			}
			if boundImplementers[key].IsZero() || at.Before(boundImplementers[key]) {
				boundImplementers[key] = at
			}
			current := currentImplementers[key]
			if at.After(current.at) {
				currentImplementers[key] = implementationBinding{at, a.AttemptID}
			} else if at.Equal(current.at) {
				currentImplementers[key] = implementationBinding{at: at}
			}
		}
	}
	for _, link := range links {
		implemented[link.Policy.Implementation.NativeID] = true
	}
	for _, e := range events {
		a := exact[e.RuntimeAttemptID]
		if e.TaskID == task && e.Type == activity.Implementation && !e.OccurredAt.After(now) && a.TaskID == task && e.AgentID == a.RuntimeAgentID &&
			e.AssignmentID != "" && e.AssignmentID == a.BindingEvidence["assignment_id"] && a.BindingState == runtimeobs.BindingBound && !workflowBindingAt(a, now).IsZero() {
			implemented[e.AgentID] = true
		}
	}
	independent := workflowReviewIndependence(ctx, project, task, links, attempts, events, now)
	terminals := map[string]time.Time{}
	terminalFor := func(a runtimeobs.Attempt) time.Time {
		terminal, checked := terminals[a.AttemptID]
		if !checked {
			terminal = workflowReviewTerminal(ctx, project, a, now)
			terminals[a.AttemptID] = terminal
		}
		return terminal
	}
	commits := map[string]bool{}
	commitExists := func(workspace, commit string) bool {
		key := workspace + "\x00" + commit
		valid, checked := commits[key]
		if !checked {
			valid = workflowGitCommitExists(ctx, workspace, commit)
			commits[key] = valid
		}
		return valid
	}
	publish := func(report *activity.WorkflowReviewResult) {
		key := report.AttemptID
		if prior, ok := published[key]; ok {
			conflicted[key] = prior.ReportSHA256 != report.ReportSHA256 || prior.Commit != report.Commit ||
				prior.Verdict != report.Verdict || conflicted[key]
			if conflicted[key] || !report.LinkedAt.Before(prior.LinkedAt) {
				return
			}
		}
		published[key] = *report
	}
	priorResults := map[string]activity.WorkflowReviewResult{}
	if prior != nil {
		for _, review := range prior.Reviews {
			if !review.ResultObservedAt.After(now) && !review.LinkedAt.After(now) && !review.AvailableAt.After(now) {
				priorResults[review.DecisionID] = review
			}
		}
	}
	for _, link := range links {
		if r := link.Policy.Review; r != nil {
			linkedAttempts[r.AttemptID] = true
		}
	}
	out.LinkedCount = len(linkedAttempts)
	var candidates []workflowReviewCandidate
	loadContractSHA := sync.OnceValues(func() (string, error) {
		return rolepolicy.ReviewContractDigest(project, task, raw)
	})
	for i := len(links) - 1; i >= 0 && ctx.Err() == nil; i-- {
		link := links[i]
		p, r := link.Policy, link.Policy.Review
		if r == nil || counts[r.AttemptID] != 1 || implemented[p.Reviewer.NativeID] {
			continue
		}
		a := exact[r.AttemptID]
		implKey := p.Implementation.AgentPath + "\x00" + p.Implementation.NativeID
		implAt := boundImplementers[implKey]
		if implAt.IsZero() || !workflowReviewBinding(task, link, a, now) {
			continue
		}
		boundAt := workflowBindingAt(a, now)
		if implAt.After(boundAt) {
			boundAt = implAt
		}
		ok, incomplete := independent(link, a)
		out.RefreshIncomplete = out.RefreshIncomplete || incomplete
		if !ok {
			continue
		}
		files := workflowReadReviewFiles(project, task, link, roots)
		if files.digest == "" {
			continue
		}
		// A formerly running episode can acquire an official final without
		// another activity report. Recheck its publication authority.
		terminal := terminalFor(a)
		var implementationAttempt, contractSHA string
		if rolepolicy.IsReviewDeclarationCompanion(files.companion) {
			implementationAttempt = currentImplementers[implKey].id
			var err error
			contractSHA, err = loadContractSHA()
			if err != nil {
				out.RefreshIncomplete = true
				continue
			}
		}
		key := workflowReviewKeyFor(link, a, files, terminal, implementationAttempt, contractSHA)
		if report := workflowReviewAt(previous.verified[key], link, boundAt, now); report != nil {
			current.verified[key] = *report
			publish(report)
			continue
		}
		if incomplete && priorResults[link.ID].ReportSHA256 != files.digest {
			continue
		}
		candidates = append(candidates, workflowReviewCandidate{
			link: link, attempt: a, key: key, terminal: terminal, boundAt: boundAt, retainOnly: incomplete,
			implementationAttempt: implementationAttempt, contractSHA: contractSHA,
		})
	}

	const maxNewProofs = 96
	checkedProofs := map[workflowReviewProofKey]bool{}
	readbackFailures := map[string]string{}
	for _, c := range workflowReviewRound(candidates, previous.cursor) {
		if report := workflowReviewAt(current.verified[c.key], c.link, c.boundAt, now); report != nil {
			publish(report)
			continue
		}
		if checkedProofs[c.key] {
			continue
		}
		if ctx.Err() != nil || (incrementally && len(checkedProofs) >= maxNewProofs) {
			out.RefreshIncomplete = true
			continue
		}
		current.cursor = c.order()
		checkedProofs[c.key] = true
		files := workflowReadReviewFiles(project, task, c.link, roots)
		if files.digest == "" || workflowReviewKeyFor(c.link, c.attempt, files, c.terminal, c.implementationAttempt, c.contractSHA) != c.key {
			continue
		}
		report, readbackCode := workflowVerifyReviewCandidate(ctx, project, task, c, files, roots, commitExists)
		if readbackCode != "" {
			readbackFailures[c.attempt.AttemptID] = readbackCode
		}
		if report == nil {
			continue
		}
		report = workflowReviewAt(*report, c.link, c.boundAt, now)
		if report == nil {
			continue
		}
		if c.retainOnly && !workflowSameReview(priorResults[c.link.ID], *report) {
			continue
		}
		if report.Commit != "" {
			current.verified[c.key] = *report
		}
		publish(report)
	}
	out.RefreshIncomplete = out.RefreshIncomplete || ctx.Err() != nil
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
	if len(readbackFailures) > 0 {
		for _, review := range out.Reviews {
			delete(readbackFailures, review.AttemptID)
		}
		affected := map[string]int{}
		for _, code := range readbackFailures {
			affected[code]++
		}
		for _, code := range []string{"provider_turn_link_unverified", "native_readback_unavailable"} {
			if count := affected[code]; count > 0 {
				out.Diagnostics = append(out.Diagnostics, activity.WorkflowReviewDiagnostic{
					Stage: "native_episode", Code: code, AffectedCount: count,
				})
			}
		}
		out.RefreshIncomplete = out.RefreshIncomplete || len(out.Diagnostics) > 0
	}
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
					workflowReviewBinding(task, latest, a, now) &&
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
	return out, current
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

func workflowSameReview(prior, current activity.WorkflowReviewResult) bool {
	return prior.EvidenceSource == current.EvidenceSource && prior.AttemptID == current.AttemptID &&
		prior.NativeID == current.NativeID && prior.ReportSHA256 == current.ReportSHA256 &&
		prior.Commit == current.Commit && prior.Verdict == current.Verdict &&
		prior.ResultObservedAt.Equal(current.ResultObservedAt) && prior.LinkedAt.Equal(current.LinkedAt)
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
			!runtimeobs.HasObservedExecution(a) || workflowBindingAt(a, now).IsZero() || e.OccurredAt.After(now) || (latest != nil && !e.OccurredAt.After(latest.At)) {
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
