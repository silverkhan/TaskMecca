package webui

import (
	stdcontext "context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

// Verification state is carried by the bounded workflow response cache.
// Every refresh rechecks the current links, bindings, independence and report
// bytes before reusing the expensive Git and native publication proof.
type workflowReviewChecks struct {
	verified map[workflowReviewProofKey]activity.WorkflowReviewResult
	cursor   string
}

type workflowReviewProofKey struct {
	link, binding, markdown, companion string
}

type workflowReviewCandidate struct {
	link       rolepolicy.WorkflowReviewLink
	attempt    runtimeobs.Attempt
	key        workflowReviewProofKey
	retainOnly bool
}

func workflowReviewKeyFor(link rolepolicy.WorkflowReviewLink, a runtimeobs.Attempt, files workflowReviewFiles) workflowReviewProofKey {
	// Only the legacy publication path consults the Controller evidence
	// text for its target. Pinned aliases share one expensive proof.
	var legacyTarget string
	if link.Policy.Review.ReportSHA256 == "" {
		legacyTarget = link.Evidence
	}
	association, _ := json.Marshal([]any{rolepolicy.PolicyDigest(&link.Policy), link.Policy.Review, legacyTarget, files.typedRoot, files.companionMissing})
	episode, _ := json.Marshal([]any{
		a.TaskID, a.AttemptID, a.SessionID, a.RuntimeAgentID, a.AgentPath, a.Provider, a.TurnID,
		a.BindingAt, a.BindingEvidence, a.StateEvidenceSource, a.StateObservationQuality,
		a.Terminal, a.EndedAt, a.CurrentState, a.NativeReceipt,
	})
	return workflowReviewProofKey{
		link: workflowReviewHash(association), binding: workflowReviewHash(episode),
		markdown: files.digest, companion: workflowReviewHash(files.companion),
	}
}

func workflowReviewHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (c workflowReviewCandidate) order() string {
	return c.link.LinkedAt.UTC().Format("2006-01-02T15:04:05.000000000Z") + "\x00" + c.link.ID
}

func workflowReviewAt(result activity.WorkflowReviewResult, link rolepolicy.WorkflowReviewLink, now time.Time) *activity.WorkflowReviewResult {
	if result.ReportSHA256 == "" {
		return nil
	}
	result.LinkedAt, result.DecisionID = link.LinkedAt, link.ID
	if result.ResultTimeSource == "controller_report_link" {
		result.ResultObservedAt = link.LinkedAt
	}
	if result.LinkedAt.After(now) || result.ResultObservedAt.After(now) {
		return nil
	}
	return &result
}

func workflowVerifyReviewCandidate(ctx stdcontext.Context, project, task string, c workflowReviewCandidate, files workflowReviewFiles, roots []string, now time.Time, commitExists func(string, string) bool, terminalFor func(runtimeobs.Attempt) time.Time) *activity.WorkflowReviewResult {
	r := c.link.Policy.Review
	report := workflowTypedReviewResult(task, c.link, files, c.attempt)
	if report != nil && commitExists(c.link.Policy.Workspace, report.Commit) {
		report.EvidenceSource = "linked_typed_review_report"
		if r.ReportSHA256 != "" {
			report.ResultObservedAt, report.ResultTimeSource = c.link.LinkedAt, "controller_report_link"
			return report
		}
		terminal := terminalFor(c.attempt)
		if !terminal.IsZero() && runtimeobs.VerifyLegacyWorkflowReviewPublication(ctx, c.attempt, task, r.ReportFile, report.Commit, report.Verdict, workflowDecisionTarget(c.link, report.Commit), terminal) {
			report.ResultObservedAt, report.ResultTimeSource = terminal, "native_terminal"
			return report
		}
	}
	return workflowNativeReviewResult(ctx, project, task, c.link, roots, c.attempt, terminalFor(c.attempt), files)
}

// A fresh round starts after the last attempted uncached link. Previously
// verified links establish coverage before the round, so slow or unreadable
// newer proofs cannot permanently starve older candidates.
func workflowReviewRound(candidates []workflowReviewCandidate, cursor string) []workflowReviewCandidate {
	for i, candidate := range candidates {
		if candidate.order() < cursor {
			return append(append([]workflowReviewCandidate(nil), candidates[i:]...), candidates[:i]...)
		}
	}
	return candidates
}
