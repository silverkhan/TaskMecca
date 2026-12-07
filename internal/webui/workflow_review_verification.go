package webui

import (
	stdcontext "context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	link, binding, markdown, companion, referenceContext string
}

type workflowReviewCandidate struct {
	link                               rolepolicy.WorkflowReviewLink
	attempt                            runtimeobs.Attempt
	key                                workflowReviewProofKey
	terminal                           time.Time
	boundAt                            time.Time
	retainOnly                         bool
	implementationAttempt, contractSHA string
}

func workflowReviewKeyFor(link rolepolicy.WorkflowReviewLink, a runtimeobs.Attempt, files workflowReviewFiles, terminal time.Time, implementationAttempt, contractSHA string) workflowReviewProofKey {
	// Only the legacy publication path consults the Controller evidence
	// text for its target. Pinned aliases share one expensive proof.
	var legacyTarget string
	if link.Policy.Review.ReportSHA256 == "" {
		legacyTarget = link.Evidence
	}
	association, _ := json.Marshal([]any{rolepolicy.PolicyDigest(&link.Policy), link.Policy.Review, legacyTarget, files.typedRoot, files.companionMissing, files.sameRootNative})
	episode, _ := json.Marshal([]any{
		a.TaskID, a.AttemptID, a.SessionID, a.RuntimeAgentID, a.AgentPath, a.Provider, a.TurnID,
		a.BindingAt, a.BindingSource, a.BindingEvidence, a.StateEvidenceSource, a.StateObservationQuality,
		a.Terminal, a.EndedAt, a.CurrentState, a.NativeReceipt, terminal,
	})
	return workflowReviewProofKey{
		link: workflowReviewHash(association), binding: workflowReviewHash(episode),
		markdown: files.digest, companion: workflowReviewHash(files.companion),
		referenceContext: implementationAttempt + "\x00" + contractSHA,
	}
}

func workflowReviewHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (c workflowReviewCandidate) order() string {
	return c.link.LinkedAt.UTC().Format("2006-01-02T15:04:05.000000000Z") + "\x00" + c.link.ID
}

func workflowReviewAt(result activity.WorkflowReviewResult, link rolepolicy.WorkflowReviewLink, boundAt, now time.Time) *activity.WorkflowReviewResult {
	if result.ReportSHA256 == "" {
		return nil
	}
	result.LinkedAt, result.DecisionID = link.LinkedAt, link.ID
	if result.ResultTimeSource == "controller_report_link" {
		result.ResultObservedAt = link.LinkedAt
	}
	result.AvailableAt = latestReviewTime(boundAt, latestReviewTime(result.LinkedAt, result.ResultObservedAt))
	if boundAt.IsZero() || result.AvailableAt.After(now) {
		return nil
	}
	return &result
}

func latestReviewTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func workflowVerifyReviewCandidate(ctx stdcontext.Context, project, task string, c workflowReviewCandidate, files workflowReviewFiles, roots []string,
	commitExists func(string, string) bool) (*activity.WorkflowReviewResult, string) {
	return workflowVerifyReviewPublication(c.terminal, func() (runtimeobs.WorkflowReviewFinals, error) {
		return runtimeobs.ReadWorkflowReviewFinals(ctx, project, c.attempt, task, c.terminal)
	}, func(finals runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult {
		return workflowVerifyReviewFinals(ctx, project, task, c, files, roots, commitExists, finals)
	})
}

func workflowVerifyReviewPublication(terminal time.Time, read func() (runtimeobs.WorkflowReviewFinals, error),
	verify func(runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult) (*activity.WorkflowReviewResult, string) {
	if terminal.IsZero() {
		return verify(nil), ""
	}
	finals, err := read()
	if err != nil {
		finals = nil
	}
	report := verify(finals)
	if err == nil || report != nil {
		return report, ""
	}
	var episode *rolepolicy.ReviewCollectionError
	if errors.As(err, &episode) && episode.Code == "review_provider_turn_link_unverified" {
		return nil, "provider_turn_link_unverified"
	}
	return nil, "native_readback_unavailable"
}

func workflowVerifyReviewFinals(ctx stdcontext.Context, project, task string, c workflowReviewCandidate, files workflowReviewFiles, roots []string,
	commitExists func(string, string) bool, finals runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult {
	r := c.link.Policy.Review
	terminal := c.terminal
	// The exact companion bytes are already bounded, read beneath the
	// approved report root, and included in the verification cache key.
	statement, ref, present, err := finals.Resolve(task, files.digest, c.attempt.AttemptID, func(ref rolepolicy.ReviewReference) (rolepolicy.ReviewStatement, error) {
		if err := ref.ValidateContext(c.implementationAttempt, c.contractSHA); err != nil {
			return rolepolicy.ReviewStatement{}, err
		}
		if !rolepolicy.ReviewReferenceMatchesReport(r.ReportFile, ref) {
			return rolepolicy.ReviewStatement{}, errors.New("review_reference_report_path_mismatch")
		}
		return rolepolicy.DecodeReferencedReview(files.companion, ref)
	})
	if present {
		if err != nil {
			return nil
		}
		if ref != nil {
			// A pinned declaration companion uses a distinct schema from
			// a legacy typed report companion. Resolve already verified it.
			files.companionMissing = true
		}
		report := workflowNativeReviewResult(ctx, project, c.link, roots, c.attempt, terminal, files, statement)
		if report != nil && workflowFinalTargetsAgree(finals, report.Commit) {
			if ref != nil {
				report.EvidenceSource = "native_review_reference"
			}
			return report
		}
		return workflowSameRootScopedReview(c, files, statement, finals)
	}
	if files.sameRootNative {
		return nil
	}
	report := workflowTypedReviewResult(task, c.link, files, c.attempt)
	if report == nil || !commitExists(c.link.Policy.Workspace, report.Commit) {
		return nil
	}
	report.EvidenceSource = "linked_typed_review_report"
	if r.ReportSHA256 != "" {
		if !workflowFinalTargetsAgree(finals, report.Commit) {
			return nil
		}
		for _, final := range finals {
			if _, agrees := rolepolicy.WorkflowVerdictAgreement(final, report.Verdict); !agrees {
				return nil
			}
		}
		report.ResultObservedAt, report.ResultTimeSource = c.link.LinkedAt, "controller_report_link"
		return report
	}
	if !finals.LegacyMatches(r.ReportFile, report.Commit, report.Verdict, workflowDecisionTarget(c.link, report.Commit)) {
		return nil
	}
	report.ResultObservedAt, report.ResultTimeSource = terminal, "native_terminal"
	return report
}

// A native-reviewed scoped snapshot can establish review history without
// establishing a specific Git revision. Recheck each time because the
// implementation workspace may change independently of report bytes.
func workflowSameRootScopedReview(c workflowReviewCandidate, files workflowReviewFiles, statement rolepolicy.ReviewStatement, finals runtimeobs.WorkflowReviewFinals) *activity.WorkflowReviewResult {
	p, r := c.link.Policy, c.link.Policy.Review
	if !files.sameRootNative || !files.companionMissing || c.terminal.IsZero() || r.SourceCommit != "" ||
		(r.ReportSHA256 != "" && r.ReportSHA256 != files.digest) ||
		statement.ImplementationNativeID != p.Implementation.NativeID ||
		!workflowReviewResultKind(statement.Result) || len(statement.Source.Files) == 0 || len(statement.Source.Files) > 128 ||
		!rolepolicy.WorkflowVerdictTargetAgrees(string(files.markdown), "") ||
		!workflowFinalTargetsAgree(finals, "") {
		return nil
	}
	if _, agrees := rolepolicy.WorkflowVerdictAgreement(string(files.markdown), statement.Result); !agrees {
		return nil
	}
	source, err := rolepolicy.Snapshot(p.Workspace, p.Scope)
	if err != nil || source.Digest() != statement.Source.Digest() {
		return nil
	}
	return &activity.WorkflowReviewResult{
		Verdict: statement.Result, AttemptID: c.attempt.AttemptID, NativeID: c.attempt.RuntimeAgentID,
		DecisionID: c.link.ID, ReportSHA256: files.digest, LinkedAt: c.link.LinkedAt, VerifiedAt: time.Now().UTC(),
		ResultObservedAt: c.terminal, ResultTimeSource: "native_terminal", EvidenceSource: "native_review_scoped_source",
	}
}

func workflowFinalTargetsAgree(finals runtimeobs.WorkflowReviewFinals, commit string) bool {
	for _, final := range finals {
		if !rolepolicy.WorkflowVerdictTargetAgrees(final, commit) {
			return false
		}
	}
	return true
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
