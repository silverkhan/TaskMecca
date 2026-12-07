package runtimeobs

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/handoffjournal"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
)

const (
	t3ActivityAttemptLimit = 6
	t3ActivityItemLimit    = 48
	t3ActivityWriteLimit   = 12
)

// T3ReviewPolicyReferencePrefix identifies task-bound reviewer proof in a
// T3 tool boundary's related_id.
const T3ReviewPolicyReferencePrefix = "review-policy:"

type t3ActivityItem struct {
	ID               string `json:"native_id"`
	Kind             string `json:"kind"`
	Status           string `json:"status"`
	Tool             string `json:"tool"`
	Command          string `json:"command"`
	Started          string `json:"started"`
	Completed        string `json:"completed"`
	TurnStarted      string `json:"turn_started"`
	TurnCompleted    string `json:"turn_completed"`
	TurnStatus       string `json:"turn_status"`
	AttemptCompleted string `json:"attempt_completed"`
	AttemptStatus    string `json:"attempt_status"`
}

type t3ActivityActor struct {
	Role       string
	Assignment string
	Claim      string
	From       time.Time
	Until      time.Time
}

// CollectT3Activity persists completed foreground tool intervals observed by
// the ordinary T3 provider path. It runs independently of Activity API reads.
func CollectT3Activity(ctx context.Context, project string, activatedAt, now time.Time) error {
	if activatedAt.IsZero() || !activatedAt.Before(now) {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	control, err := ObservationStatus("codex")
	if err != nil || !control.Enabled {
		return err
	}
	var enabledAt time.Time
	if control.ChangedAt != "" {
		enabledAt, err = time.Parse(time.RFC3339Nano, control.ChangedAt)
		if err != nil {
			return err
		}
		if enabledAt.After(activatedAt) {
			activatedAt = enabledAt
		}
	}
	ledger, err := BuildLedgerAsOf(project, 0, now)
	if err != nil {
		return err
	}
	attempts := make([]Attempt, 0)
	for _, a := range ledger.Attempts {
		r := a.NativeReceipt
		if a.BindingState == BindingBound && r != nil && r.Provider == "codex" &&
			(r.CanonicalProject == "" || r.CanonicalProject == project) &&
			a.Provider == r.Provider && a.SessionID == r.SessionID &&
			a.RuntimeAgentID == r.SessionID && a.AttemptID != "" && a.AgentPath != "" &&
			a.StateEvidenceSource == EvidenceT3 && HasObservedExecution(a) {
			attempts = append(attempts, a)
		}
	}
	if len(attempts) == 0 {
		return nil
	}
	receipts, err := ReadCollectionReceiptsAsOf(project, now)
	if err != nil {
		return err
	}
	ack := make(map[string]CollectionReceipt)
	for _, receipt := range receipts {
		if receipt.Boundary != nil && receipt.Boundary.Source == T3ActivitySource {
			prior := ack[receipt.Key]
			if prior.Status != "ack" && (receipt.Status == "ack" || !receipt.At.Before(prior.At)) {
				ack[receipt.Key] = receipt
			}
		}
	}

	recovery := make(map[string]time.Time)
	for _, receipt := range ack {
		b := receipt.Boundary
		if b.Kind != "start" || b.SourceAt == nil || b.SourceAt.Before(enabledAt) {
			continue
		}
		end := *b
		end.Key = "end"
		if receipt.Status == "ack" && ack["boundary:"+boundaryID(end)].Status == "ack" {
			continue
		}
		if first, exists := recovery[b.AttemptID]; !exists || b.SourceAt.Before(first) {
			recovery[b.AttemptID] = *b.SourceAt
		}
	}
	attempts = slices.DeleteFunc(attempts, func(a Attempt) bool {
		ended, _ := time.Parse(time.RFC3339Nano, a.NativeReceipt.CompletedAt)
		return !ended.IsZero() && now.Sub(ended) > time.Minute && recovery[a.AttemptID].IsZero()
	})
	if len(attempts) == 0 {
		return nil
	}

	slices.SortStableFunc(attempts, func(a, b Attempt) int {
		if a.Terminal != b.Terminal {
			if a.Terminal {
				return 1
			}
			return -1
		}
		return strings.Compare(b.LastObservedAt, a.LastObservedAt)
	})
	// Rotate eligible episodes across ticks, including long-lived quiet ones.
	if len(attempts) > t3ActivityAttemptLimit {
		const scanInterval = 15 * time.Second
		offset := int(now.Sub(activatedAt)/scanInterval) * t3ActivityAttemptLimit % len(attempts)
		rotated := append(slices.Clone(attempts[offset:]), attempts[:offset]...)
		attempts = rotated[:t3ActivityAttemptLimit]
	}
	assignments, err := ListAssignments(project)
	if err != nil {
		return err
	}
	claims, _, err := handoffjournal.BuildLedgerAsOf(project, now)
	if err != nil {
		return err
	}
	store, err := localT3Store()
	if err != nil {
		return err
	}

	remaining := t3ActivityWriteLimit
	var attributionIssues []error
	for _, a := range attempts {
		if ctx.Err() != nil || remaining == 0 {
			break
		}
		r := *a.NativeReceipt
		task := a.TaskID
		if task == "" {
			task = uniqueT3ClaimTask(a, claims.Handoffs)
		}
		if task == "" {
			continue
		}
		raw, err := rolepolicy.TaskMarkdown(project, task)
		if err != nil {
			attributionIssues = append(attributionIssues, fmt.Errorf("%s %s: task contract unavailable", task, a.AttemptID))
			continue
		}
		policy, err := rolepolicy.ReadWorkflowRolePolicy(ctx, project, task, raw, now)
		if err != nil {
			attributionIssues = append(attributionIssues, fmt.Errorf("%s %s: persisted role policy unavailable", task, a.AttemptID))
			continue
		}
		boundAt, err := time.Parse(time.RFC3339Nano, a.BindingAt)
		if err != nil {
			continue
		}
		// Only an existing durable START intent can reopen the scan window
		// after a restart. The observed tool and source timestamps still
		// have to match the original intent before either edge is replayed.
		floor := activatedAt
		if pending := recovery[a.AttemptID]; !pending.IsZero() && pending.Before(floor) {
			floor = pending
		}
		if floor.Before(boundAt) {
			floor = boundAt
		}
		items, err := store.withContext(ctx).readActivityItems(project, r, floor)
		if err != nil {
			return fmt.Errorf("T3 tool source unavailable: %w", err)
		}
		attributionMissing := false
		for _, item := range items {
			if ctx.Err() != nil || remaining == 0 {
				break
			}
			from, fromErr := time.Parse(time.RFC3339Nano, item.Started)
			to, toErr := time.Parse(time.RFC3339Nano, item.Completed)
			if fromErr != nil || toErr != nil || from.Before(floor) || !to.After(from) ||
				to.After(now) || t3ActivityDescription(item) == "" {
				continue
			}
			actor, ok := resolveT3ActivityActor(a, task, policy, assignments, claims.Handoffs, from, to)
			if !ok {
				attributionMissing = true
				continue
			}
			start, end, ok := t3ActivityPair(a, actor, task, item, now)
			if !ok {
				continue
			}
			startReceipt := ack["boundary:"+boundaryID(start)]
			endReceipt := ack["boundary:"+boundaryID(end)]
			if startReceipt.Status == "ack" && endReceipt.Status == "ack" {
				if !sameT3ActivityIntent(startReceipt, start) || !sameT3ActivityIntent(endReceipt, end) {
					attributionIssues = append(attributionIssues, errors.New("conflicting native tool boundary receipt"))
				}
				continue
			}
			if start.SourceAt.Before(activatedAt) && !sameT3ActivityIntent(startReceipt, start) {
				continue
			}
			// A review designation added later cannot relabel prior commands.
			eligible := true
			for _, at := range []*time.Time{start.SourceAt, end.SourceAt} {
				atPolicy, err := rolepolicy.ReadWorkflowRolePolicy(ctx, project, task, raw, *at)
				if err != nil {
					eligible = false
					break
				}
				asOf, ok := resolveT3ActivityActor(a, task, atPolicy, assignments, claims.Handoffs, from, to)
				if !ok || asOf != actor {
					eligible = false
					break
				}
			}
			if !eligible {
				continue
			}
			current, err := ObservationStatus("codex")
			if err != nil || current != control {
				return err
			}
			remaining--
			for _, edge := range []OperationBoundary{start, end} {
				if prior := ack["boundary:"+boundaryID(edge)]; prior.Status == "ack" {
					if !sameT3ActivityIntent(prior, edge) {
						return errors.New("conflicting native tool boundary receipt")
					}
					continue
				}
				if _, _, err := AppendOperationBoundary(project, edge, time.Now().UTC()); err != nil {
					return err
				}
			}
		}
		if attributionMissing {
			attributionIssues = append(attributionIssues, fmt.Errorf("%s %s: exact role assignment or claim unavailable for a tool interval", task, a.AttemptID))
		}
	}
	return errors.Join(ctx.Err(), errors.Join(attributionIssues...))
}

func sameT3ActivityIntent(receipt CollectionReceipt, edge OperationBoundary) bool {
	if receipt.Boundary == nil {
		return false
	}
	saved := receipt.Boundary
	return saved.Source == edge.Source && saved.SourceAt != nil && saved.SourceAt.Equal(*edge.SourceAt) &&
		saved.NativeRunID == edge.NativeRunID && saved.NativeAttemptID == edge.NativeAttemptID &&
		saved.NativeItemID == edge.NativeItemID && saved.ThreadID == edge.ThreadID &&
		saved.ActorPath == edge.ActorPath && saved.Role == edge.Role &&
		saved.AssignmentID == edge.AssignmentID && saved.RelatedID == edge.RelatedID &&
		slices.Equal(saved.TaskIDs, edge.TaskIDs)
}

func t3ClaimMatches(a Attempt, h handoffjournal.Handoff) bool {
	return h.ClaimedAt != "" && h.ClaimedAttemptID == a.AttemptID && h.ClaimedBy == a.AgentPath &&
		h.Target.AttemptID == a.AttemptID && h.Target.AgentPath == a.AgentPath &&
		h.Target.RuntimeAgentID == a.RuntimeAgentID
}

func uniqueT3ClaimTask(a Attempt, claims map[string]handoffjournal.Handoff) string {
	task := ""
	for _, h := range claims {
		if !t3ClaimMatches(a, h) {
			continue
		}
		if task != "" && task != h.TaskID {
			return ""
		}
		task = h.TaskID
	}
	return task
}

func resolveT3ActivityActor(a Attempt, task string, p *rolepolicy.Policy, assignments []Assignment, claims map[string]handoffjournal.Handoff, from, to time.Time) (t3ActivityActor, bool) {
	actor := t3ActivityActor{}
	boundAt, err := time.Parse(time.RFC3339Nano, a.BindingAt)
	if err != nil || task == "" || a.BindingState != BindingBound || (a.TaskID != "" && a.TaskID != task) ||
		from.Before(boundAt) || !to.After(from) {
		return actor, false
	}
	actor.From = boundAt
	matches := func(owner rolepolicy.Owner) bool {
		return owner.AgentPath == a.AgentPath && owner.NativeID == a.RuntimeAgentID
	}
	switch {
	case p != nil && matches(p.Reviewer) && p.Implementation.NativeID != a.RuntimeAgentID && p.Implementation.AgentPath != a.AgentPath:
		// Review owner position is authoritative. A worker-shaped path or
		// native display title is also used by valid independent reviewers.
		if p.Review != nil && p.Review.AttemptID != "" && p.Review.AttemptID != a.AttemptID {
			return actor, false
		}
		actor.Role = "reviewer"
	case p != nil && (p.Reviewer.AgentPath == a.AgentPath || p.Reviewer.NativeID == a.RuntimeAgentID):
		return actor, false
	case a.AgentPath == "/root/controller":
		if p == nil || p.Operational.AgentPath != a.AgentPath ||
			(p.Operational.NativeID != "" && !matches(p.Operational)) {
			return actor, false
		}
		actor.Role = "controller"
	case a.AgentPath == "/root/registrar":
		actor.Role = "registrar"
	case strings.HasPrefix(a.AgentPath, "/root/controller/sub-") && p != nil && matches(p.Operational):
		actor.Role = "sub_controller"
	case rolepolicy.WorkerPath(a.AgentPath) && (p == nil || (p.Implementation.AgentPath == a.AgentPath &&
		(p.Implementation.NativeID == "" || matches(p.Implementation)))):
		actor.Role = "worker"
	default:
		return actor, false
	}

	if a.TaskID == task && actor.Role != "controller" && actor.Role != "sub_controller" {
		id := a.BindingEvidence["assignment_id"]
		for _, assignment := range assignments {
			if id != "" && assignment.AssignmentID == id && assignment.TaskID == task && assignment.AgentPath == a.AgentPath {
				assignedAt, err := time.Parse(time.RFC3339Nano, assignment.AssignedAt)
				if err == nil && !assignedAt.After(boundAt) {
					actor.Assignment = id
					return actor, true
				}
			}
		}
	}
	// An independent reviewer can be directly task-bound without a worker
	// assignment. The policy is checked as of both source edges by the caller.
	// Keep that exact attempt as the attribution proof, separate from handoffs.
	if actor.Role == "reviewer" && a.TaskID == task && a.BindingEvidence["assignment_id"] == "" {
		actor.Claim = T3ReviewPolicyReferencePrefix + a.AttemptID
		return actor, true
	}
	for _, h := range claims {
		if !t3ClaimMatches(a, h) {
			continue
		}
		claimedAt, err := time.Parse(time.RFC3339Nano, h.ClaimedAt)
		if err != nil {
			return t3ActivityActor{}, false
		}
		var appliedAt time.Time
		if h.Applied {
			appliedAt, err = time.Parse(time.RFC3339Nano, h.AppliedAt)
			if err != nil || appliedAt.Before(claimedAt) {
				return t3ActivityActor{}, false
			}
		}
		// Claim lifetimes are half-open for overlap. Work may end at
		// application, but a new tool cannot start on the applied claim.
		if !claimedAt.Before(to) || (!appliedAt.IsZero() && !appliedAt.After(from)) {
			continue
		}
		if h.TaskID != task || actor.Claim != "" || h.TransferCount != 0 ||
			from.Before(claimedAt) || (!appliedAt.IsZero() && to.After(appliedAt)) {
			return t3ActivityActor{}, false
		}
		actor.Claim = h.HandoffID
		if claimedAt.After(actor.From) {
			actor.From = claimedAt
		}
		actor.Until = appliedAt
	}
	return actor, actor.Claim != ""
}

func t3ActivityPair(a Attempt, actor t3ActivityActor, task string, item t3ActivityItem, now time.Time) (OperationBoundary, OperationBoundary, bool) {
	description := t3ActivityDescription(item)
	r := a.NativeReceipt
	if r == nil {
		return OperationBoundary{}, OperationBoundary{}, false
	}
	start, startErr := time.Parse(time.RFC3339Nano, item.Started)
	end, endErr := time.Parse(time.RFC3339Nano, item.Completed)
	runStart, runErr := time.Parse(time.RFC3339Nano, r.StartedAt)
	turnStart, turnErr := time.Parse(time.RFC3339Nano, item.TurnStarted)
	if description == "" || item.ID == "" || len(item.ID) > 256 || strings.ContainsAny(item.ID, " \t\r\n") ||
		startErr != nil || endErr != nil || runErr != nil || turnErr != nil ||
		start.Before(runStart) || start.Before(turnStart) || start.Before(actor.From) ||
		!end.After(start) || end.After(now) ||
		!t3ActivityEndAllows(item.TurnCompleted, item.TurnStatus, end) ||
		!t3ActivityEndAllows(item.AttemptCompleted, item.AttemptStatus, end) ||
		(!actor.Until.IsZero() && end.After(actor.Until)) {
		return OperationBoundary{}, OperationBoundary{}, false
	}
	if r.CompletedAt != "" {
		runEnd, err := time.Parse(time.RFC3339Nano, r.CompletedAt)
		if err != nil || end.After(runEnd) {
			return OperationBoundary{}, OperationBoundary{}, false
		}
	}
	operation := sha256.Sum256([]byte(strings.Join([]string{r.ThreadID, r.RunID, r.NativeAttemptID, item.ID}, "\x00")))
	base := OperationBoundary{
		OperationID: fmt.Sprintf("t3-tool:%x", operation[:16]),
		Provider:    r.Provider, NativeID: r.SessionID, AttemptID: a.AttemptID, ThreadID: r.ThreadID,
		NativeRunID: r.RunID, NativeAttemptID: r.NativeAttemptID, NativeItemID: item.ID,
		Role: actor.Role, ActorPath: a.AgentPath, AssignmentID: actor.Assignment, RelatedID: actor.Claim,
		TaskIDs: []string{task}, MeasurementScope: "task", Source: T3ActivitySource,
		Evidence: "T3 provider tool start and completion", Explanation: description, ExplanationLanguage: "en", ExplanationOrigin: "type_default",
	}
	first, last := base, base
	first.Key, first.Kind, first.SourceAt = "start", "start", &start
	last.Key, last.Kind, last.SourceAt = "end", "end", &end
	return first, last, true
}

func t3ActivityEndAllows(value, status string, end time.Time) bool {
	if value == "" {
		return status == "running"
	}
	boundary, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && !end.After(boundary)
}

func t3ActivityDescription(item t3ActivityItem) string {
	if item.Status != "completed" && item.Status != "failed" {
		return ""
	}
	switch item.Kind {
	case "dynamic_tool":
		switch item.Tool {
		case "t3-code.t3_thread_read", "t3-code.t3_thread_list", "t3-code.t3_thread_search":
			return "Read T3 thread evidence"
		case "t3-code.t3_thread_send":
			return "Send T3 thread update"
		}
	case "file_change":
		if item.Status == "completed" {
			return "Edit files"
		}
	case "command_execution":
		return t3ForegroundDescription(item.Command)
	}
	return ""
}

func t3ForegroundDescription(command string) string {
	const stockShell = "/bin/zsh -lc '"
	if body, wrapped := strings.CutPrefix(command, stockShell); wrapped {
		body, closed := strings.CutSuffix(body, "'")
		// T3 serializes a simple command as one single-quoted -lc argument.
		// Accept plain words only. Shell syntax and ambiguous quoting stay
		// outside the measured subset, even when the first word is allowed.
		if !closed || strings.ContainsFunc(body, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
				r >= '0' && r <= '9' || strings.ContainsRune(" _./-:", r))
		}) {
			return ""
		}
		args := strings.Fields(body)
		if len(args) == 0 || strings.ContainsRune(args[0], '/') {
			return ""
		}
		return t3ForegroundCommand(args)
	}

	// Simple foreground sequences are common in the ordinary tool path.
	// Reject substitutions, redirects, background jobs and unknown pieces.
	if strings.ContainsAny(command, "`$<>\\") {
		return ""
	}
	command = strings.ReplaceAll(command, "&&", ";")
	if strings.Contains(command, "&") {
		return ""
	}
	parts := strings.FieldsFunc(command, func(r rune) bool {
		return r == ';' || r == '|' || r == '\n' || r == '\r'
	})
	description := ""
	for _, part := range parts {
		kind := t3ForegroundCommand(strings.Fields(part))
		if kind == "" {
			return ""
		}
		if description == "" {
			description = kind
		} else if description != kind {
			description = "Run foreground shell commands"
		}
	}
	return description
}

func t3ForegroundCommand(args []string) string {
	if len(args) == 0 {
		return ""
	}
	switch filepath.Base(args[0]) {
	case "rg", "ls", "stat", "pwd", "jq", "sort", "head", "tail", "cut", "wc":
		return "Inspect files"
	case "sed":
		if len(args) > 1 && args[1] == "-n" {
			return "Inspect files"
		}
	case "cat":
		if len(args) > 1 && args[1] != "-" {
			return "Read files"
		}
	case "git":
		if len(args) > 1 {
			switch args[1] {
			case "status", "diff", "log", "show", "rev-parse", "ls-files", "ls-tree":
				return "Inspect Git source"
			case "apply":
				return "Apply a source change"
			}
		}
	case "gofmt":
		return "Format Go source"
	case "go":
		if len(args) > 1 && (args[1] == "test" || args[1] == "build") {
			return "Run Go verification"
		}
	case "node":
		if len(args) > 1 && (args[1] == "--test" || args[1] == "--check") {
			return "Run JavaScript verification"
		}
	}
	return ""
}
