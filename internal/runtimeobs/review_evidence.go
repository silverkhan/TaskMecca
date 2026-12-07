package runtimeobs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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

// ReadNativeReview resolves declarations from one exact completed provider
// episode. The provider final must explicitly pin an attachment before it is read.
func ReadNativeReview(ctx context.Context, project string, a Attempt, task, reportPath, reportSHA, implementationAttempt, contractSHA string, now time.Time) (rolepolicy.ReviewStatement, *rolepolicy.ReviewReference, error) {
	zero := rolepolicy.ReviewStatement{}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var terminal time.Time
	if a.StateEvidenceSource == EvidenceT3 {
		if a.NativeReceipt == nil || !HasObservedExecution(a) {
			return zero, nil, reviewEpisodeError("review_native_identity_unverified_or_unsupported")
		}
		r := a.NativeReceipt
		selector := T3Selector{CanonicalProject: project, ThreadID: r.ThreadID, RunID: r.RunID, NativeAttemptID: r.NativeAttemptID, SessionID: a.SessionID, RuntimeAgentID: a.RuntimeAgentID}
		proof, err := ReadT3WorkflowTerminal(ctx, selector, now)
		if err != nil || proof.State != StateCompleted || proof.StartedAt != r.StartedAt {
			return zero, nil, reviewEpisodeError("review_native_completion_unverified")
		}
		terminal, err = time.Parse(time.RFC3339Nano, proof.CompletedAt)
		if err != nil || terminal.IsZero() || terminal.After(now) {
			return zero, nil, reviewEpisodeError("review_native_completion_unverified")
		}
	} else if !a.Terminal || a.CurrentState != StateCompleted || a.TurnID == "" {
		return zero, nil, reviewEpisodeError("review_native_completion_unverified")
	}
	finals, err := ReadWorkflowReviewFinals(ctx, project, a, task, terminal)
	if err != nil {
		var detail *rolepolicy.ReviewCollectionError
		if errors.As(err, &detail) {
			return zero, nil, detail
		}
		return zero, nil, reviewEpisodeError("review_native_readback_unverified")
	}
	statement, ref, present, err := finals.Resolve(task, reportSHA, a.AttemptID, func(ref rolepolicy.ReviewReference) (rolepolicy.ReviewStatement, error) {
		if err := ref.ValidateContext(implementationAttempt, contractSHA); err != nil {
			return rolepolicy.ReviewStatement{}, err
		}
		return rolepolicy.ReadReviewReference(reportPath, ref)
	})
	if !present {
		return zero, nil, &rolepolicy.ReviewCollectionError{
			Stage: "declaration", Code: "exact_native_review_result_missing_or_ambiguous", Field: "native_final",
			Next: "Recover an already published exact inline statement or a provider-pinned companion from this episode. If neither exists, collect a new independent review.",
		}
	}
	return statement, ref, err
}

func reviewEpisodeError(code string) error {
	return &rolepolicy.ReviewCollectionError{
		Stage: "native_episode", Code: code, Field: "reviewer_attempt",
		Next: "Verify the exact bound reviewer and completed provider episode, then retry the same assessment.",
	}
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

type reviewProviderTurn struct {
	id                 string
	started, completed time.Time
}

// readT3ReviewProviderTurn joins the same live, ownership-checked source used
// by terminal observation. Provider turn IDs are different from T3 attempts.
func readT3ReviewProviderTurn(ctx context.Context, project string, a Attempt, terminal time.Time) (reviewProviderTurn, error) {
	r := a.NativeReceipt
	if r == nil || !HasObservedExecution(a) || terminal.IsZero() || !filepath.IsAbs(project) ||
		filepath.Clean(project) != project || (r.CanonicalProject != "" && r.CanonicalProject != project) {
		return reviewProviderTurn{}, reviewEpisodeError("review_provider_turn_link_unverified")
	}
	store, err := localT3Store()
	if err != nil {
		return reviewProviderTurn{}, reviewEpisodeError("review_provider_turn_link_unverified")
	}
	query := `SELECT r.thread_id, r.run_id, r.status AS run_status,
 a.attempt_id, a.status AS attempt_status,
 json_extract(a.payload_json,'$.nativeThreadId') AS native_thread_id,
 json_extract(a.payload_json,'$.startedAt') AS attempt_started,
 json_extract(a.payload_json,'$.completedAt') AS attempt_completed,
 v.status AS turn_status, v.started_at AS turn_started, v.completed_at AS turn_completed,
 json_extract(v.payload_json,'$.nativeTurnRef.driver') AS turn_driver,
 json_extract(v.payload_json,'$.nativeTurnRef.strength') AS turn_strength,
 json_extract(v.payload_json,'$.nativeTurnRef.nativeId') AS native_turn_id
 FROM orchestration_v2_projection_runs r
 JOIN orchestration_v2_projection_run_attempts a
   ON a.run_id=r.run_id AND a.thread_id=r.thread_id AND a.provider=r.provider
 JOIN orchestration_v2_projection_provider_threads p
   ON p.provider_thread_id=r.provider_thread_id AND p.provider_thread_id=a.provider_thread_id
   AND p.thread_id=r.thread_id AND p.driver='codex'
 JOIN orchestration_v2_projection_threads t ON t.thread_id=r.thread_id
 JOIN projection_projects q ON q.project_id=t.project_id
 JOIN orchestration_v2_projection_provider_turns v
   ON v.run_attempt_id=a.attempt_id AND v.thread_id=a.thread_id AND v.provider_thread_id=a.provider_thread_id
 WHERE r.provider='codex' AND t.deleted_at IS NULL AND t.archived_at IS NULL
   AND q.deleted_at IS NULL AND q.archived_at IS NULL
   AND q.workspace_root=` + sqlLiteral(project) + `
   AND r.thread_id=` + sqlLiteral(r.ThreadID) + ` AND r.run_id=` + sqlLiteral(r.RunID) + `
   AND a.attempt_id=` + sqlLiteral(r.NativeAttemptID) + `
   AND json_extract(a.payload_json,'$.nativeThreadId')=` + sqlLiteral(a.SessionID) + `
 LIMIT 2;`
	raw, err := store.withContext(ctx).query(query)
	if err != nil {
		return reviewProviderTurn{}, reviewEpisodeError("review_provider_turn_link_unverified")
	}
	return reviewProviderTurnFromRows(raw, a.SessionID, *r, terminal)
}

func reviewProviderTurnFromRows(raw []byte, native string, r T3Receipt, terminal time.Time) (reviewProviderTurn, error) {
	var rows []struct {
		ThreadID         string `json:"thread_id"`
		RunID            string `json:"run_id"`
		RunStatus        string `json:"run_status"`
		AttemptID        string `json:"attempt_id"`
		AttemptStatus    string `json:"attempt_status"`
		NativeThreadID   string `json:"native_thread_id"`
		AttemptStarted   string `json:"attempt_started"`
		AttemptCompleted string `json:"attempt_completed"`
		TurnStatus       string `json:"turn_status"`
		TurnStarted      string `json:"turn_started"`
		TurnCompleted    string `json:"turn_completed"`
		TurnDriver       string `json:"turn_driver"`
		TurnStrength     string `json:"turn_strength"`
		NativeTurnID     string `json:"native_turn_id"`
	}
	unverified := reviewEpisodeError("review_provider_turn_link_unverified")
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 1 {
		return reviewProviderTurn{}, unverified
	}
	row := rows[0]
	if row.ThreadID != r.ThreadID || row.RunID != r.RunID || row.AttemptID != r.NativeAttemptID ||
		row.NativeThreadID != native || row.AttemptStarted != r.StartedAt ||
		row.RunStatus != "completed" || row.AttemptStatus != "completed" || row.TurnStatus != "completed" ||
		row.TurnDriver != "codex" || row.TurnStrength != "strong" || row.NativeTurnID == "" || len(row.NativeTurnID) > 128 {
		return reviewProviderTurn{}, unverified
	}
	attemptEnd, attemptErr := time.Parse(time.RFC3339Nano, row.AttemptCompleted)
	start, startErr := time.Parse(time.RFC3339Nano, row.TurnStarted)
	end, endErr := time.Parse(time.RFC3339Nano, row.TurnCompleted)
	if attemptErr != nil || !attemptEnd.Equal(terminal) || startErr != nil || endErr != nil || end.Before(start) {
		return reviewProviderTurn{}, unverified
	}
	return reviewProviderTurn{id: row.NativeTurnID, started: start, completed: end}, nil
}

func workflowFinalTurn(turn workflowNativeTurn, exact reviewProviderTurn) bool {
	return exact.id != "" && turn.ID == exact.id && turn.Status == "completed" &&
		(exact.started.IsZero() || turn.StartedAt == nil || exact.started.Unix() == *turn.StartedAt) &&
		(exact.completed.IsZero() || turn.CompletedAt == nil || exact.completed.Unix() == *turn.CompletedAt)
}

func workflowNativeFinalStatements(raw []byte, native string, turnRef reviewProviderTurn) ([]string, error) {
	var payload struct {
		Thread struct {
			ID    string               `json:"id"`
			Turns []workflowNativeTurn `json:"turns"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Thread.ID != native {
		return nil, errors.New("review_native_readback_mismatch")
	}
	var answers []string
	matchedTurns := 0
	for _, turn := range payload.Thread.Turns {
		if turn.ID != turnRef.id {
			continue
		}
		matchedTurns++
		if !workflowFinalTurn(turn, turnRef) {
			return nil, errors.New("review_exact_native_episode_mismatch")
		}
		for _, item := range turn.Items {
			if item.Type == "agentMessage" && item.Phase == "final_answer" {
				answers = append(answers, item.Text)
			}
		}
	}
	if matchedTurns != 1 {
		return nil, errors.New("review_exact_native_episode_missing_or_ambiguous")
	}
	return answers, nil
}

func workflowNativeReviewFromThread(raw []byte, a Attempt, task, reportSHA string, exact reviewProviderTurn) (rolepolicy.ReviewStatement, error) {
	answers, err := workflowNativeFinalStatements(raw, a.SessionID, exact)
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

func ReadWorkflowReviewFinals(ctx context.Context, project string, a Attempt, task string, terminal time.Time) (WorkflowReviewFinals, error) {
	turn := reviewProviderTurn{id: a.TurnID}
	if a.StateEvidenceSource == EvidenceT3 {
		var err error
		turn, err = readT3ReviewProviderTurn(ctx, project, a, terminal)
		if err != nil {
			return nil, err
		}
	}
	raw, err := readWorkflowNativeThread(ctx, a, task)
	if err != nil {
		return nil, err
	}
	return workflowNativeFinalStatements(raw, a.SessionID, turn)
}

// Detect the authority token even if its required ASCII separator is missing.
func reviewPublication(line, marker string) (string, bool) {
	token := strings.TrimSuffix(marker, " ")
	tail, found := strings.CutPrefix(line, token)
	if !found {
		return "", false
	}
	if tail != "" {
		next, _ := utf8.DecodeRuneInString(tail)
		if unicode.IsLetter(next) || unicode.IsDigit(next) || next == '_' {
			return "", false
		}
	}
	payload, canonical := strings.CutPrefix(line, marker)
	if !canonical {
		return "", true
	}
	return payload, true
}

// Resolve distinguishes absence from invalid declared authority. A present
// malformed or conflicting inline/ref marker always blocks fallback.
func (answers WorkflowReviewFinals) Resolve(task, reportSHA, attempt string, read func(rolepolicy.ReviewReference) (rolepolicy.ReviewStatement, error)) (rolepolicy.ReviewStatement, *rolepolicy.ReviewReference, bool, error) {
	var inline, reference string
	var declarations int
	var isReference bool
	for _, answer := range answers {
		for _, line := range strings.Split(answer, "\n") {
			line = strings.TrimSpace(line)
			if payload, declared := reviewPublication(line, rolepolicy.ReviewReferenceMarker); declared {
				reference = payload
				isReference = true
				declarations++
			} else if payload, declared := reviewPublication(line, rolepolicy.ReviewMarker); declared {
				inline = payload
				isReference = false
				declarations++
			}
		}
	}
	fail := func(code, field string) (rolepolicy.ReviewStatement, *rolepolicy.ReviewReference, bool, error) {
		return rolepolicy.ReviewStatement{}, nil, true, &rolepolicy.ReviewCollectionError{
			Stage: "declaration", Code: code, Field: field,
			Next: "Check the original completed reviewer publication and its pinned report/companion bytes. A changed declaration or verdict requires independent review.",
		}
	}
	if declarations == 0 {
		return rolepolicy.ReviewStatement{}, nil, false, nil
	}
	if declarations != 1 {
		return fail("exact_native_review_result_missing_or_ambiguous", "native_final")
	}

	var statement rolepolicy.ReviewStatement
	var ref *rolepolicy.ReviewReference
	if isReference {
		parsed, err := rolepolicy.DecodeReviewReference([]byte(reference))
		if err != nil || read == nil {
			return fail("review_reference_invalid", "native_final.reference")
		}
		statement, err = read(parsed)
		if err != nil {
			var contextError *rolepolicy.ReviewCollectionError
			if errors.As(err, &contextError) {
				return rolepolicy.ReviewStatement{}, nil, true, contextError
			}
			field := "reference.path"
			if err.Error() == "review_reference_sha256_mismatch" {
				field = "reference.sha256"
			} else if err.Error() == "review_reference_declaration_invalid" {
				field = "companion.TASK_MECCA_REVIEW"
			}
			return fail(err.Error(), field)
		}
		ref = &parsed
	} else {
		var err error
		statement, err = rolepolicy.DecodeReviewStatement([]byte(inline))
		if err != nil {
			return fail("review_inline_declaration_invalid", "native_final.inline")
		}
	}
	switch {
	case statement.TaskID != task:
		return fail("review_declaration_task_mismatch", "task_id")
	case statement.ReviewerAttemptID != attempt:
		return fail("review_declaration_attempt_mismatch", "reviewer_attempt_id")
	case statement.ReportSHA256 != reportSHA || reportSHA == "":
		return fail("review_declaration_report_sha256_mismatch", "report_sha256")
	}
	for _, final := range answers {
		if _, agrees := rolepolicy.WorkflowVerdictAgreement(final, statement.Result); !agrees {
			return fail("structured_review_conflicts_with_native_verdict", "result")
		}
	}
	return statement, ref, true, nil
}

func (answers WorkflowReviewFinals) Structured(task, reportSHA, attempt string) (rolepolicy.ReviewStatement, bool, error) {
	statement, _, present, err := answers.Resolve(task, reportSHA, attempt, nil)
	return statement, present, err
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
	var project string
	if a.NativeReceipt != nil {
		project = a.NativeReceipt.CanonicalProject
	}
	answers, err := ReadWorkflowReviewFinals(ctx, project, a, task, terminal)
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
