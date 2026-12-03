package runtimeobs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
)

// ProductImplementationHistory ties persisted implementation observations to
// actual bound natives. It also includes prior recipients of the implementation
// owner path, so renaming a role or starting another turn cannot reset history.
// Historical implementation observations are retained even after corrections;
// correction of a display/event is not evidence that product work was undone.
func ProductImplementationHistory(project, task string, p *rolepolicy.Policy, now time.Time) ([]rolepolicy.Identity, error) {
	l, err := BuildLedger(project, 0, now)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(project, "_task_mecca", "data", "activity", "events")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var events []ImplementationObservation
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		if len(raw) > 1<<20 {
			return nil, errors.New("implementation_history_event_too_large")
		}
		var e ImplementationObservation
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, err
		}
		if e.Type != "implementation" {
			continue
		}
		events = append(events, e)
	}
	index := IndexImplementationHistory(l.Attempts, events)
	return index.ForPolicy(task, p, func(task string) (*rolepolicy.Policy, error) {
		raw, err := rolepolicy.TaskMarkdown(project, task)
		if err != nil {
			return nil, err
		}
		old, _, err := rolepolicy.Load(project, task, raw)
		return old, err
	})
}

type ImplementationObservation struct {
	TaskID       string `json:"task_id"`
	Type         string `json:"type"`
	AttemptID    string `json:"runtime_attempt_id"`
	AgentID      string `json:"agent_id"`
	AssignmentID string `json:"assignment_id"`
}

type ImplementationHistoryIndex struct {
	byTask, byNative map[string][]Attempt
	implemented      map[string]bool
}

// IndexImplementationHistory shares the same attribution and scope rules
// with the formal gate, accepting one already collected read snapshot.
func IndexImplementationHistory(attempts []Attempt, events []ImplementationObservation) ImplementationHistoryIndex {
	i := ImplementationHistoryIndex{byTask: map[string][]Attempt{}, byNative: map[string][]Attempt{}, implemented: map[string]bool{}}
	byAttempt := map[string][]Attempt{}
	for _, a := range attempts {
		byAttempt[a.AttemptID] = append(byAttempt[a.AttemptID], a)
		i.byTask[a.TaskID] = append(i.byTask[a.TaskID], a)
		i.byNative[a.SessionID] = append(i.byNative[a.SessionID], a)
	}
	for _, e := range events {
		for _, a := range byAttempt[e.AttemptID] {
			if a.TaskID == e.TaskID && a.RuntimeAgentID == e.AgentID && e.AssignmentID != "" && a.BindingEvidence["assignment_id"] == e.AssignmentID {
				i.implemented[a.AttemptID] = true
			}
		}
	}
	return i
}

func (i ImplementationHistoryIndex) ForPolicy(task string, p *rolepolicy.Policy, loadPolicy func(string) (*rolepolicy.Policy, error)) ([]rolepolicy.Identity, error) {
	history := []rolepolicy.Identity{}
	for _, a := range i.byTask[task] {
		if i.implemented[a.AttemptID] || (p != nil && a.AgentPath == p.Implementation.AgentPath) {
			history = append(history, PolicyIdentity(a))
		}
	}
	if p == nil || p.Reviewer.NativeID == "" {
		return history, nil
	}
	for _, a := range i.byNative[p.Reviewer.NativeID] {
		// Reusing a native for review must preserve its prior same-source
		// implementation episodes, including explicit legacy activity.
		if a.TaskID == task || a.TaskID == "" || a.BindingState != BindingBound {
			continue
		}
		if !i.implemented[a.AttemptID] && !rolepolicy.WorkerPath(a.AgentPath) {
			continue
		}
		old, err := loadPolicy(a.TaskID)
		if err != nil || old == nil {
			return nil, errors.New("reviewer_product_history_scope_unknown")
		}
		if !i.implemented[a.AttemptID] && a.AgentPath != old.Implementation.AgentPath {
			continue
		}
		overlap := false
		for _, path := range old.Scope {
			if rolepolicy.Covers(p.Scope, path) {
				overlap = true
			}
		}
		for _, path := range p.Scope {
			if rolepolicy.Covers(old.Scope, path) {
				overlap = true
			}
		}
		if overlap {
			history = append(history, PolicyIdentity(a))
		}
	}

	return history, nil
}

func PolicyIdentity(a Attempt) rolepolicy.Identity {
	return rolepolicy.Identity{AttemptID: a.AttemptID, NativeID: a.SessionID, RuntimeAgentID: a.RuntimeAgentID, Provider: a.Provider, AgentPath: a.AgentPath, TaskID: a.TaskID, Bound: a.BindingState == BindingBound, Observed: a.SessionID != "" && a.RuntimeAgentID != "" && (a.StateEvidenceSource == EvidenceHook || a.StateEvidenceSource == EvidenceT3) && (a.StateObservationQuality == QualityObserved || a.StateObservationQuality == QualityAuthoritative)}
}

// ReadNativeReview reads the reviewer's actual final assistant result through
// the official provider interface. JSON files, role labels, Activity outcomes,
// and caller-supplied independent:true are not native review evidence.
// Other providers remain unknown until an equivalent adapter exists.
func ReadNativeReview(ctx context.Context, a Attempt, task, reportSHA string, now time.Time) (rolepolicy.ReviewStatement, error) {
	var zero rolepolicy.ReviewStatement
	identity := PolicyIdentity(a)
	if !identity.Bound || !identity.Observed || a.Provider != "codex" || a.SessionID == "" || a.TaskID != task {
		return zero, errors.New("review_native_identity_unverified_or_unsupported")
	}
	if a.StateEvidenceSource == EvidenceT3 {
		if e := VerifyT3Attempt(a, now); e != nil {
			return zero, e
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c, e := openCodexMetadata(ctx)
	if e != nil {
		return zero, e
	}
	defer c.close()
	raw, e := c.call("thread/read", map[string]any{"threadId": a.SessionID, "includeTurns": true})
	if e != nil {
		return zero, e
	}
	return nativeReviewFromThread(raw, a.SessionID, task, reportSHA, a.AttemptID)
}

func readWorkflowNativeThread(ctx context.Context, a Attempt, task string) ([]byte, error) {
	identity := PolicyIdentity(a)
	if !identity.Bound || !identity.Observed || a.Provider != "codex" ||
		a.SessionID != a.RuntimeAgentID || a.TaskID != task {
		return nil, errors.New("review_native_identity_unverified_or_unsupported")
	}
	c, err := openCodexMetadata(ctx)
	if err != nil {
		return nil, err
	}
	defer c.close()
	const maxThreadResponseBytes = 16 << 20
	c.seq++
	if err := json.NewEncoder(c.stdin).Encode(map[string]any{"id": c.seq, "method": "thread/read",
		"params": map[string]any{"threadId": a.SessionID, "includeTurns": true}}); err != nil {
		return nil, err
	}
	msg, err := readCodexRPCBounded(c.reader, float64(c.seq), maxThreadResponseBytes)
	return msg.Result, err
}

type workflowNativeTurn struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	StartedAt   *int64 `json:"startedAt"`
	CompletedAt *int64 `json:"completedAt"`
	Items       []struct {
		Type  string `json:"type"`
		Text  string `json:"text"`
		Phase string `json:"phase"`
	} `json:"items"`
}

func workflowFinalTurn(a Attempt, terminal time.Time, turn workflowNativeTurn) bool {
	if turn.Status != "completed" {
		return false
	}
	if a.StateEvidenceSource != EvidenceT3 {
		return a.TurnID != "" && turn.ID == a.TurnID
	}
	r := a.NativeReceipt
	if r == nil || turn.StartedAt == nil || turn.CompletedAt == nil {
		return false
	}
	start, err := time.Parse(time.RFC3339Nano, r.StartedAt)
	return err == nil && start.Unix() == *turn.StartedAt && terminal.Unix() == *turn.CompletedAt
}

func workflowNativeFinalStatements(raw []byte, a Attempt, terminal time.Time) ([]string, error) {
	var payload struct {
		Thread struct {
			ID    string               `json:"id"`
			Turns []workflowNativeTurn `json:"turns"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Thread.ID != a.SessionID {
		return nil, errors.New("review_native_readback_mismatch")
	}
	var answers []string
	for _, turn := range payload.Thread.Turns {
		if workflowFinalTurn(a, terminal, turn) {
			for _, item := range turn.Items {
				if item.Type == "agentMessage" && item.Phase == "final_answer" {
					answers = append(answers, item.Text)
				}
			}
		}
	}
	return answers, nil
}

func workflowNativeReviewFromThread(raw []byte, a Attempt, task, reportSHA string, terminal time.Time) (rolepolicy.ReviewStatement, error) {
	answers, err := workflowNativeFinalStatements(raw, a, terminal)
	if err != nil {
		return rolepolicy.ReviewStatement{}, err
	}
	statement, present, err := WorkflowReviewFinals(answers).Structured(task, reportSHA, a.AttemptID)
	if !present {
		return statement, errors.New("exact_native_review_result_missing_or_ambiguous")
	}
	return statement, err
}

// WorkflowReviewFinals are the final assistant answers of one exact completed
// native episode. Resolve all publication routes from the same readback.
type WorkflowReviewFinals []string

func ReadWorkflowReviewFinals(ctx context.Context, a Attempt, task string, terminal time.Time) (WorkflowReviewFinals, error) {
	raw, err := readWorkflowNativeThread(ctx, a, task)
	if err != nil {
		return nil, err
	}
	return workflowNativeFinalStatements(raw, a, terminal)
}

// Structured distinguishes a missing marker from a present but invalid or
// contradictory one. Only a missing declaration permits a legacy fallback.
func (answers WorkflowReviewFinals) Structured(task, reportSHA, attempt string) (rolepolicy.ReviewStatement, bool, error) {
	markers := 0
	for _, answer := range answers {
		for _, line := range strings.Split(answer, "\n") {
			if strings.HasPrefix(line, rolepolicy.ReviewMarker) {
				markers++
			}
		}
	}
	if markers == 0 {
		return rolepolicy.ReviewStatement{}, false, nil
	}
	if markers != 1 {
		return rolepolicy.ReviewStatement{}, true, errors.New("exact_native_review_result_missing_or_ambiguous")
	}
	statement, err := nativeReviewDeclaration(answers, task, reportSHA, attempt)
	if err != nil {
		return statement, true, err
	}
	for _, final := range answers {
		if _, agrees := rolepolicy.WorkflowVerdictAgreement(final, statement.Result); !agrees {
			return statement, true, errors.New("structured_review_conflicts_with_native_verdict")
		}
	}
	return statement, true, nil
}

// LegacyMatches requires one unambiguous complete final to publish the exact
// linked report and target. The path, Markdown and companion are checked separately.
func (answers WorkflowReviewFinals) LegacyMatches(path, commit, verdict string, targetBound bool) bool {
	if len(answers) != 1 || len(commit) < 8 {
		return false
	}
	answer := answers[0]
	return (strings.Contains(answer, "]("+path+")") || strings.Contains(answer, "]("+path+"#")) &&
		(targetBound || strings.Contains(answer, commit[:8])) && workflowFinalVerdict(answer, verdict) &&
		rolepolicy.WorkflowVerdictTargetAgrees(answer, commit)
}

func VerifyLegacyWorkflowReviewPublication(ctx context.Context, a Attempt, task, path, commit, verdict string, targetBound bool, terminal time.Time) bool {
	answers, err := ReadWorkflowReviewFinals(ctx, a, task, terminal)
	if err != nil {
		return false
	}
	_, present, _ := answers.Structured(task, "", a.AttemptID)
	return !present && answers.LegacyMatches(path, commit, verdict, targetBound)
}

func workflowFinalVerdict(answer, expected string) bool {
	return rolepolicy.WorkflowVerdictMatches(answer, expected)
}

func nativeReviewFromThread(raw []byte, native, task, reportSHA, attempt string) (rolepolicy.ReviewStatement, error) {
	var payload struct {
		Thread struct {
			ID    string               `json:"id"`
			Turns []workflowNativeTurn `json:"turns"`
		} `json:"thread"`
	}
	var result rolepolicy.ReviewStatement
	if err := json.Unmarshal(raw, &payload); err != nil {
		return result, err
	}
	if payload.Thread.ID != native {
		return result, errors.New("review_native_readback_mismatch")
	}
	var answers []string
	for _, turn := range payload.Thread.Turns {
		if turn.Status != "completed" {
			continue
		}
		for _, item := range turn.Items {
			if item.Type == "agentMessage" && item.Phase == "final_answer" {
				answers = append(answers, item.Text)
			}
		}
	}
	return nativeReviewDeclaration(answers, task, reportSHA, attempt)
}

func nativeReviewDeclaration(answers []string, task, reportSHA, attempt string) (rolepolicy.ReviewStatement, error) {
	var result rolepolicy.ReviewStatement
	count := 0
	for _, answer := range answers {
		for _, line := range strings.Split(answer, "\n") {
			raw, ok := strings.CutPrefix(line, rolepolicy.ReviewMarker)
			if !ok {
				continue
			}
			var s rolepolicy.ReviewStatement
			if json.Unmarshal([]byte(raw), &s) == nil && s.TaskID == task && s.ReportSHA256 == reportSHA && s.ReviewerAttemptID == attempt {
				result = s
				count++
			}
		}
	}
	if count != 1 {
		return result, errors.New("exact_native_review_result_missing_or_ambiguous")
	}
	return result, nil
}
