package webui

import (
	stdcontext "context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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
		RuntimeAgentID: "review-native", SessionID: "review-native", BindingState: runtimeobs.BindingBound, BindingAt: now.Add(-time.Hour).Format(time.RFC3339Nano),
		StateObservationQuality: runtimeobs.QualityObserved, StateEvidenceSource: runtimeobs.EvidenceHook}
	body := []byte("독립 검수 결과는 수정 필요(needs_changes)입니다.\n검수 대상: " + commit)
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
		BindingState: runtimeobs.BindingBound, BindingAt: now.Add(-time.Hour).Format(time.RFC3339Nano), BindingEvidence: map[string]string{"assignment_id": "assignment"},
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

func TestWorkflowReviewHistoryOrdersPublicationsAndKeepsScopedRevision(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
			"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		stamp := now.Add(-time.Minute).Format(time.RFC3339)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, raw)
		}
		return strings.TrimSpace(string(raw))
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(root, "init", "-q")
	git(root, "commit", "--allow-empty", "-qm", "base")
	impl := filepath.Join(root, "impl")
	git(root, "worktree", "add", "-qb", "product", impl)
	write(filepath.Join(impl, "task.go"), []byte("package fixture\n"))
	git(impl, "add", "task.go")
	git(impl, "commit", "-qm", "task revision")
	revision := git(impl, "rev-parse", "HEAD")
	write(filepath.Join(impl, "unrelated.md"), []byte("unrelated\n"))
	git(impl, "add", "unrelated.md")
	git(impl, "commit", "-qm", "unrelated")
	if revision == git(impl, "rev-parse", "HEAD") {
		t.Fatal("fixture did not create unrelated head")
	}
	task, raw := "Z-123", "# Z-123 Workflow fixture\n"
	dir := filepath.Join(root, "_task_mecca", "data", "contract_decisions", "events")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	body := []byte("검수 완료(accepted). 대상 커밋 " + revision + "\n")
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	bound := func(path, native, run string) runtimeobs.Attempt {
		return runtimeobs.Attempt{TaskID: task, AttemptID: run, AgentPath: path, RuntimeAgentID: native, SessionID: native,
			BindingState: runtimeobs.BindingBound, BindingAt: now.Add(-time.Hour).Format(time.RFC3339Nano), BindingEvidence: map[string]string{"assignment_id": "assignment-" + run},
			StateEvidenceSource: runtimeobs.EvidenceHook, StateObservationQuality: runtimeobs.QualityObserved}
	}
	worker := bound("/root/controller/worker", "worker-native", "worker-run")
	attempts := []runtimeobs.Attempt{worker}
	for i, reviewer := range []string{"reviewa", "reviewb"} {
		a := bound("/root/controller/"+reviewer, reviewer+"-native", reviewer+"-run")
		attempts = append(attempts, a)
		worktree := filepath.Join(root, reviewer)
		git(root, "worktree", "add", "--detach", "--no-checkout", worktree, revision)
		path := filepath.Join(worktree, "REPORT.md")
		write(path, body)
		write(filepath.Join(worktree, "REPORT.json"), []byte(fmt.Sprintf(`{"task_id":%q,"reviewer_attempt":%q,"reviewer_native":%q,"source_commit":%q,"verdict":"accepted","report_sha256":%q}`,
			task, a.AttemptID, a.RuntimeAgentID, revision, digest)))
		p := rolepolicy.Policy{SchemaVersion: 1, Method: "worker", Workspace: impl, Scope: []string{"task.go"},
			Implementation: rolepolicy.Owner{Role: "worker", AgentPath: worker.AgentPath, NativeID: worker.RuntimeAgentID},
			Operational:    rolepolicy.Owner{Role: "controller", AgentPath: "/root/controller"},
			Reviewer:       rolepolicy.Owner{Role: "worker", AgentPath: a.AgentPath, NativeID: a.RuntimeAgentID},
			Review:         &rolepolicy.Review{AttemptID: a.AttemptID, ReportFile: path, SourceWorkspace: impl, ReportSHA256: digest}}
		for _, suffix := range []string{"", "-duplicate"} {
			id := reviewer + suffix
			at := now.Add(time.Duration(i-2) * time.Second)
			if suffix != "" {
				at = at.Add(100 * time.Millisecond)
			}
			b, err := json.Marshal(map[string]any{"event_id": id, "task_id": task, "kind": "worker_metadata", "actor": "/root/controller",
				"evidence": "Fixture publication", "base_sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(rolepolicy.DecisionScopeRaw(raw)))),
				"recorded_at": at, "worker_metadata": p})
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(dir, id+".json"), b)
		}
	}
	early := workflowReviewProgress(root, task, raw, nil, attempts, nil, now.Add(-1500*time.Millisecond))
	if early.CompletedCount == nil || *early.CompletedCount != 1 || early.LatestReviewed.AttemptID != "reviewa-run" {
		t.Fatalf("later publication leaked before cutoff: %+v", early)
	}
	final := workflowReviewProgress(root, task, raw, nil, attempts, nil, now)
	if final.CompletedCount == nil || *final.CompletedCount != 2 || final.LatestReviewed.AttemptID != "reviewb-run" {
		t.Fatalf("identical reports collapsed distinct attempts or duplicates inflated results: %+v", final)
	}
	if final.Implementation == nil || final.Implementation.Commit != revision || final.ReviewState != "accepted" {
		t.Fatalf("unrelated HEAD caused the reviewed implementation to disappear: %+v", final)
	}
	if final.Reviews[0].DurationMillis != nil || final.Reviews[0].ResultObservedAt.Equal(final.Reviews[0].VerifiedAt) {
		t.Fatalf("published result fabricated work time or read clock: %+v", final.Reviews[0])
	}
	// Mutating only the unpinned JSON cannot rewrite the pinned verdict.
	meta := filepath.Join(root, "reviewb", "REPORT.json")
	original, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	write(meta, []byte(strings.Replace(string(original), `"accepted"`, `"needs_changes"`, 1)))
	altered := workflowReviewProgress(root, task, raw, nil, attempts, nil, now, final)
	if altered.CompletedCount == nil || *altered.CompletedCount != 1 || altered.LatestReviewed.NativeID != "reviewa-native" {
		t.Fatalf("mutable companion verdict was counted: %+v", altered)
	}
	write(meta, original)

	priorPolicy := rolepolicy.Policy{SchemaVersion: 1, Method: "worker", Scope: []string{"task.go"},
		Implementation: rolepolicy.Owner{AgentPath: "/root/controller/prior-owner"}}
	priorRaw, err := json.Marshal(priorPolicy)
	if err != nil {
		t.Fatal(err)
	}
	backlog := filepath.Join(root, "_task_mecca", "data", "backlog")
	if err := os.MkdirAll(backlog, 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(backlog, "000080.A-80.fixture.todo.md"), []byte("# A-80\n\n## 요건 정의서\n"+rolepolicy.Fence+string(priorRaw)+"\n```\n\n## 실행 정보\n"))
	stamp := now.Add(-time.Hour).Format(time.RFC3339Nano)
	oldEvents := []runtimeobs.ExecutionEvent{
		{EventKind: "state", ObservedAt: stamp, AttemptID: "prior-implementation", Provider: "codex", SessionID: "reviewb-native",
			RuntimeAgentID: "reviewb-native", State: runtimeobs.StateRunning, EvidenceSource: runtimeobs.EvidenceHook, ObservationQuality: runtimeobs.QualityObserved},
		{EventKind: "binding", ObservedAt: stamp, AttemptID: "prior-implementation", TaskID: "A-80", AgentPath: priorPolicy.Implementation.AgentPath,
			BindingSource: "explicit", EvidenceSource: runtimeobs.EvidenceManualBinding, ObservationQuality: runtimeobs.QualityAuthoritative},
	}
	for _, event := range oldEvents {
		if err := runtimeobs.AppendExecutionEvent(root, event); err != nil {
			t.Fatal(err)
		}
	}
	independent := workflowReviewProgress(root, task, raw, nil, attempts, nil, now, final)
	if independent.CompletedCount == nil || *independent.CompletedCount != 1 || independent.LatestReviewed.NativeID != "reviewa-native" {
		t.Fatalf("same-source prior implementer counted as independent: %+v", independent)
	}

	// A separate truncated decision may prevent complete discovery. Existing
	// valid task evidence survives, while the uncertain reviewer stays out.
	write(filepath.Join(dir, "broken.json"), []byte("{"))
	for i := 0; i < 2049; i++ {
		id := fmt.Sprintf("unrelated-%d", i)
		write(filepath.Join(dir, id+".json"), []byte(fmt.Sprintf(`{"event_id":%q,"task_id":"Z-234","kind":"supplement"}`, id)))
	}
	for i := 0; i < 4; i++ {
		w := workflowReviewProgress(root, task, raw, nil, attempts, nil, now, independent)
		if !w.RefreshIncomplete || w.CompletedCount == nil || *w.CompletedCount != 1 {
			t.Fatalf("bounded incomplete refresh %d lost trusted coverage: %+v", i, w)
		}
	}
	if err := os.Remove(filepath.Join(dir, "broken.json")); err != nil {
		t.Fatal(err)
	}
	var recovered *activity.WorkflowReviewProgress
	for i := 0; i < 4; i++ {
		recovered = workflowReviewProgress(root, task, raw, nil, attempts, nil, now, independent)
		if !recovered.RefreshIncomplete {
			break
		}
	}
	if recovered.RefreshIncomplete || recovered.CompletedCount == nil || *recovered.CompletedCount != 1 {
		t.Fatalf("discovery did not resume across requests: %+v", recovered)
	}

}

func TestWorkflowLinkedReviewVerdictAgreement(t *testing.T) {
	commit := strings.Repeat("a", 40)
	attempt := runtimeobs.Attempt{AttemptID: "review-attempt", RuntimeAgentID: "review-native"}
	link := rolepolicy.WorkflowReviewLink{Policy: rolepolicy.Policy{
		Reviewer: rolepolicy.Owner{NativeID: attempt.RuntimeAgentID},
		Review:   &rolepolicy.Review{AttemptID: attempt.AttemptID, SourceCommit: commit},
	}}
	for _, tc := range []struct {
		label, declaration, companion string
		want                          bool
	}{
		{"english", "Verdict: accepted. Reviewed commit " + commit, `"verdict":"accepted"`, true},
		{"korean", "검수 결과: **accepted**", `"verdict":"accepted"`, true},
		{"heading", "# Z-123 최종 후속 검수 — accepted", `"verdict":"accepted"`, true},
		{"same explicit verdicts", "# Z-123 Independent review — accepted\nVerdict: **accepted** for exact commit `" + commit + "`. The test passed.", `"verdict":"accepted"`, true},
		{"contradiction on same line", "Verdict: accepted. Reviewed commit " + commit + ". Verdict: not accepted.", `"verdict":"accepted"`, false},
		{"pending after declared source", "Verdict: accepted. Reviewed commit " + commit + ". Verdict: pending.", `"verdict":"accepted"`, false},
		{"withdrawn after heading", "Verdict: accepted\n\n## Notes\n\nThe verdict was withdrawn.", `"verdict":"accepted"`, false},
		{"pending after heading", "Verdict: accepted\n\n## Result\n\nFinal verdict: pending.", `"verdict":"accepted"`, false},
		{"conflicting reviewed source", "Verdict: accepted. Reviewed commit " + commit + ". Reviewed commit " + strings.Repeat("b", 40) + ".", `"verdict":"accepted"`, false},
		{"inline Korean agreement", "# Z-123 최종 검수 — accepted\nReviewed commit " + commit + "\n\n## 검수 근거\n결과를 확인했습니다. 판정: **accepted**. 검증을 완료했습니다.", `"verdict":"accepted"`, true},
		{"independent formatting", "## **Final verdict**: __accepted__", `"verdict":"accepted"`, true},
		{"whole label plus value formatting", "**Verdict:** *accepted*", `"verdict":"accepted"`, true},
		{"heading value", "### **최종 판정**\n\n`accepted`", `"verdict":"accepted"`, true},
		{"archived Korean citation", "**판정은 `needs_changes`입니다.** 대상 테스트를 실행했습니다.", `"verdict":"needs_changes"`, true},
		{"archived English citation", "**Verdict — needs_changes.** Existing checks passed.", `"verdict":"needs_changes"`, true},
		{"later bold contrary", "Verdict: accepted\n\n**Final verdict**: needs_changes", `"verdict":"accepted"`, false},
		{"later Korean pending", "검수 판정: accepted\n\n## __최종 판정__： 보류", `"verdict":"accepted"`, false},
		{"inline formatted pending", "Verdict: accepted. **Final verdict**: pending.", `"verdict":"accepted"`, false},
		{"heading pending value", "Verdict: accepted\n\n### 최종 판정\n\n보류", `"verdict":"accepted"`, false},
		{"negated", "Verdict: not accepted. Reviewed commit " + commit, `"verdict":"accepted"`, false},
		{"prose", "There was an accepted verdict on a different revision.", `"verdict":"accepted"`, false},
		{"ambiguous", "Verdict: accepted or needs_changes", `"verdict":"accepted"`, false},
		{"conflicting declarations", "Verdict: accepted\n판정: needs_changes", `"verdict":"accepted"`, false},
		{"conflicting companion", "Verdict: accepted", `"verdict":"needs_changes"`, false},
		{"duplicate companion", "Verdict: accepted", `"verdict":"needs_changes","Verdict":"accepted"`, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			body := []byte(tc.declaration + "\nReviewed commit " + commit + "\n")
			digest := workflowReviewHash(body)
			link.Policy.Review.ReportSHA256 = digest
			raw := fmt.Sprintf(`{"task_id":"Z-123","reviewer_attempt":"review-attempt","reviewer_native":"review-native","source_commit":%q,"report_sha256":%q,%s}`,
				commit, digest, tc.companion)
			result := workflowTypedReviewResult("Z-123", link, workflowReviewFiles{markdown: body, companion: []byte(raw), digest: digest, typedRoot: true}, attempt)
			if (result != nil) != tc.want {
				t.Fatalf("verdict result = %+v, want verified=%v", result, tc.want)
			}
		})
	}
}

func TestWorkflowPinnedReviewUsesExactContractAndImplementationRound(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reviewer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		output, err := exec.Command("git", append([]string{"-C", project}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture Git error: %v: %s", err, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("init", "-q")
	product := []byte("original scoped product\n")
	if err := os.WriteFile(filepath.Join(project, "source.txt"), product, 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "source.txt")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "fixture")
	commit := git("rev-parse", "HEAD")
	reportPath := filepath.Join(reviewer, "review.md")
	report := []byte("Verdict: accepted\nReviewed commit: " + commit + "\n")
	if err := os.WriteFile(reportPath, report, 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(report))
	statement := rolepolicy.ReviewStatement{
		TaskID: "B-2", ReviewerAttemptID: "reviewer-run", ImplementationNativeID: "worker-native",
		ReportSHA256: digest, Result: "accepted",
		Source: rolepolicy.Source{Files: map[string]string{"source.txt": fmt.Sprintf("%x", sha256.Sum256(product))}},
	}
	companion, err := json.Marshal(map[string]rolepolicy.ReviewStatement{"TASK_MECCA_REVIEW": statement})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(reviewer, "review.json"), companion, 0600); err != nil {
		t.Fatal(err)
	}
	c := workflowReviewCandidate{
		link: rolepolicy.WorkflowReviewLink{
			ID: "review-link", LinkedAt: time.Now(), Policy: rolepolicy.Policy{
				Workspace: project, Scope: []string{"source.txt"}, Implementation: rolepolicy.Owner{NativeID: "worker-native"},
				Review: &rolepolicy.Review{AttemptID: statement.ReviewerAttemptID, ReportFile: reportPath, SourceWorkspace: project, SourceCommit: commit, ReportSHA256: digest},
			},
		},
		attempt:  runtimeobs.Attempt{TaskID: statement.TaskID, AttemptID: statement.ReviewerAttemptID, RuntimeAgentID: "reviewer-native"},
		terminal: time.Now().Add(-time.Minute), implementationAttempt: "worker-run", contractSHA: strings.Repeat("a", 64),
	}
	ref, err := json.Marshal(rolepolicy.ReviewReference{
		Path: "review.json", SHA256: fmt.Sprintf("%x", sha256.Sum256(companion)),
		ImplementationAttemptID: c.implementationAttempt, ContractSHA256: c.contractSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	finals := runtimeobs.WorkflowReviewFinals{rolepolicy.ReviewReferenceMarker + string(ref)}
	roots := []string{project, reviewer}
	files := workflowReadReviewFiles(project, statement.TaskID, c.link, roots)
	ctx := stdcontext.Background()
	verify := func(candidate workflowReviewCandidate, finals runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult {
		return workflowVerifyReviewFinals(ctx, project, statement.TaskID, candidate, files, roots, func(string, string) bool { return true }, finals)
	}
	got := verify(c, finals)
	if got == nil || got.Verdict != "accepted" || got.EvidenceSource != "native_review_reference" || got.Commit != commit {
		t.Fatalf("exact native reference projected incorrectly: %+v", got)
	}
	oldKey := workflowReviewKeyFor(c.link, c.attempt, files, c.terminal, c.implementationAttempt, c.contractSHA)
	for _, fields := range [][2]string{{"worker-new-round", c.contractSHA}, {c.implementationAttempt, strings.Repeat("b", 64)}} {
		changed := c
		changed.implementationAttempt, changed.contractSHA = fields[0], fields[1]
		if key := workflowReviewKeyFor(changed.link, changed.attempt, files, changed.terminal, changed.implementationAttempt, changed.contractSHA); key == oldKey {
			t.Fatal("changed authority reused the cached proof key")
		}
		if got := verify(changed, finals); got != nil {
			t.Fatalf("stale authority projected as current: %+v", got)
		}
	}
	if got := verify(c, append(finals, "TASK_MECCA_REVIEW malformed")); got != nil {
		t.Fatalf("malformed inline was bypassed: %+v", got)
	}
}

func TestWorkflowSameRootReviewKeepsScopedVerdictSeparateFromGitRevision(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command("git", "-C", project, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("initialize fixture Git worktree: %v: %s", err, output)
	}
	evidence := filepath.Join(project, "_task_mecca", "data", "handoff-evidence", "historical-direct-review")
	if err := os.MkdirAll(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	productPath := filepath.Join(project, "source.txt")
	product := []byte("scope from the accepted review\n")
	if err := os.WriteFile(productPath, product, 0600); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(evidence, "review.md")
	report := []byte("Verdict: accepted\n")
	if err := os.WriteFile(reportPath, report, 0600); err != nil {
		t.Fatal(err)
	}
	statement := rolepolicy.ReviewStatement{
		TaskID: "B-2", ReviewerAttemptID: "reviewer-run", ImplementationNativeID: "worker-native",
		ReportSHA256: fmt.Sprintf("%x", sha256.Sum256(report)), Result: "accepted",
		Source: rolepolicy.Source{Files: map[string]string{"source.txt": fmt.Sprintf("%x", sha256.Sum256(product))}},
	}
	inline, err := json.Marshal(statement)
	if err != nil {
		t.Fatal(err)
	}
	c := workflowReviewCandidate{
		link: rolepolicy.WorkflowReviewLink{
			ID: "review-link", LinkedAt: time.Now(), Policy: rolepolicy.Policy{
				Workspace: project, Scope: []string{"source.txt"}, Implementation: rolepolicy.Owner{NativeID: "worker-native"},
				Review: &rolepolicy.Review{AttemptID: statement.ReviewerAttemptID, ReportFile: reportPath, SourceWorkspace: project},
			},
		},
		attempt:  runtimeobs.Attempt{TaskID: statement.TaskID, AttemptID: statement.ReviewerAttemptID, RuntimeAgentID: "reviewer-native"},
		terminal: time.Now().Add(-time.Minute),
	}
	roots := []string{project}
	files := workflowReadReviewFiles(project, statement.TaskID, c.link, roots)
	if !files.sameRootNative || files.digest != statement.ReportSHA256 || files.typedRoot {
		t.Fatalf("same-root native evidence was shadowed: %+v", files)
	}
	finals := runtimeobs.WorkflowReviewFinals{rolepolicy.ReviewMarker + string(inline)}
	check := func(candidate workflowReviewCandidate, finals runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult {
		return workflowVerifyReviewFinals(stdcontext.Background(), project, statement.TaskID, candidate, files, roots, func(string, string) bool { return false }, finals)
	}
	got := check(c, finals)
	if got == nil || got.Verdict != "accepted" || got.Commit != "" || got.EvidenceSource != "native_review_scoped_source" {
		t.Fatalf("exact reviewed snapshot did not yield a scoped verdict: %+v", got)
	}
	if got := check(c, runtimeobs.WorkflowReviewFinals{"Accepted. [Report](review.md)"}); got != nil {
		t.Fatalf("same-root prose claimed authority: %+v", got)
	}
	if got := check(c, runtimeobs.WorkflowReviewFinals{"TASK_MECCA_REVIEW malformed"}); got != nil {
		t.Fatalf("malformed authority projected a result: %+v", got)
	}
	wrongRound := c
	wrongRound.attempt.AttemptID = "previous-round"
	if got := check(wrongRound, finals); got != nil {
		t.Fatalf("wrong reviewer round projected a result: %+v", got)
	}
	pinned := c
	review := *pinned.link.Policy.Review
	review.SourceCommit = strings.Repeat("a", 40)
	pinned.link.Policy.Review = &review
	if got := check(pinned, finals); got != nil {
		t.Fatalf("unverified Git revision fell back to scoped verdict: %+v", got)
	}
	if err := os.WriteFile(productPath, []byte("changed snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := check(c, finals); got != nil {
		t.Fatalf("changed product reconstructed an old result: %+v", got)
	}
	wrongRoot := filepath.Join(project, "review.md")
	if err := os.WriteFile(wrongRoot, report, 0600); err != nil {
		t.Fatal(err)
	}
	review = *c.link.Policy.Review
	review.ReportFile = wrongRoot
	c.link.Policy.Review = &review
	if got := workflowReadReviewFiles(project, statement.TaskID, c.link, roots); got.digest != "" {
		t.Fatal("same-root evidence outside the canonical handoff-evidence directory was read")
	}
}

func TestWorkflowReviewReadbackFailureKeepsUnknownWithSanitizedCode(t *testing.T) {
	terminal := time.Now().Add(-time.Second)
	result := &activity.WorkflowReviewResult{Verdict: "accepted", EvidenceSource: "native_review_reference"}
	for _, tc := range []struct {
		name        string
		providerErr error
		verified    *activity.WorkflowReviewResult
		wantCode    string
	}{
		{name: "official proof remains observed", verified: result},
		{name: "unavailable provider", providerErr: errors.New("private launch error"), wantCode: "native_readback_unavailable"},
		{name: "unverified provider episode relation", providerErr: &rolepolicy.ReviewCollectionError{Code: "review_provider_turn_link_unverified"}, wantCode: "provider_turn_link_unverified"},
		{name: "completed provider reply with no authority"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, code := workflowVerifyReviewPublication(terminal, func() (runtimeobs.WorkflowReviewFinals, error) {
				return nil, tc.providerErr
			}, func(runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult {
				return tc.verified
			})
			if got != tc.verified || code != tc.wantCode {
				t.Fatalf("wrong publication status: result=%+v code=%q", got, code)
			}
		})
	}
	_, code := workflowVerifyReviewPublication(time.Time{}, func() (runtimeobs.WorkflowReviewFinals, error) {
		t.Fatal("a nonterminal attempt must not initiate provider proof")
		return nil, nil
	}, func(runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult { return nil })
	if code != "" {
		t.Fatalf("nonterminal result reported dependency failure: %q", code)
	}
}
