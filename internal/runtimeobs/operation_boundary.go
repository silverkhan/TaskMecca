package runtimeobs

// Operation boundaries are current observations, independent of task allocation.
// They never supply execution authority or rewrite the Activity journal.
import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/projectguard"
)

type BoundaryWait struct {
	Scope           string `json:"scope"` // actor or task_next_stage
	Reason          string `json:"actual_reason"`
	ExpectedEvent   string `json:"expected_event"`
	NextOwner       string `json:"next_owner"`
	LastEvidence    string `json:"last_evidence"`
	ResumeCondition string `json:"resume_condition"`
}

func (w *BoundaryWait) Evidenced() bool {
	if w == nil || (w.Scope != "actor" && w.Scope != "task_next_stage") {
		return false
	}
	for _, value := range []string{w.Reason, w.ExpectedEvent, w.NextOwner, w.LastEvidence, w.ResumeCondition} {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "", "unknown", "미확인", "-":
			return false
		}
	}
	return true
}

const T3ActivitySource = "t3_native_tool"

type OperationBoundary struct {
	NativeRunID          string             `json:"native_run_id,omitempty"`
	NativeAttemptID      string             `json:"native_attempt_id,omitempty"`
	NativeItemID         string             `json:"native_item_id,omitempty"`
	ActorPath            string             `json:"actor_path,omitempty"`
	ReviewSourceSHA256   string             `json:"review_source_sha256,omitempty"`
	RecipientAttemptID   string             `json:"recipient_attempt_id,omitempty"`
	DeliveryMessageID    string             `json:"delivery_message_id,omitempty"`
	MeasurementScope     string             `json:"measurement_scope,omitempty"`
	RegistrationItems    []RegistrationItem `json:"registration_items,omitempty"`
	AssignmentID         string             `json:"assignment_id,omitempty"`
	PreviousAttemptID    string             `json:"previous_attempt_id,omitempty"`
	PreviousNativeStatus string             `json:"previous_native_status,omitempty"`
	Explanation          string             `json:"explanation,omitempty"`
	ExplanationLanguage  string             `json:"explanation_language,omitempty"`
	ExplanationOrigin    string             `json:"explanation_origin,omitempty"`
	RequestID            string             `json:"request_id,omitempty"`
	ID                   string             `json:"id"`
	Key                  string             `json:"key"`
	OperationID          string             `json:"operation_id"`
	Provider             string             `json:"provider"`
	NativeID             string             `json:"native_id"`
	AttemptID            string             `json:"attempt_id"`
	ThreadID             string             `json:"thread_id,omitempty"`
	Role                 string             `json:"role"`
	Kind                 string             `json:"kind"`
	Phase                string             `json:"phase,omitempty"`
	RelatedID            string             `json:"related_id,omitempty"` // wait ID, handoff ID or failed boundary key
	ObservedAt           time.Time          `json:"observed_at"`
	SourceAt             *time.Time         `json:"source_at,omitempty"` // original evidence time; never the measured start
	TaskIDs              []string           `json:"task_ids,omitempty"`
	Source               string             `json:"source"`
	Evidence             string             `json:"evidence"`
	Wait                 *BoundaryWait      `json:"wait,omitempty"`
	Error                string             `json:"error,omitempty"`
}

type RegistrationItem struct {
	Key     string `json:"key"`
	TaskID  string `json:"task_id"`
	EventID string `json:"event_id"`
}

func boundaryID(b OperationBoundary) string {
	raw, _ := json.Marshal([]string{b.Provider, b.NativeID, b.AttemptID, b.OperationID, b.Key})
	h := sha256.Sum256(raw)
	return "boundary-" + hex.EncodeToString(h[:])
}
func OperationBoundaryPath(project string) string {
	return filepath.Join(project, "_task_mecca", ".runtime", "execution-boundaries.jsonl")
}

func validateBoundary(b OperationBoundary) error {
	if b.PreviousAttemptID != "" && (b.Kind != "resume" || b.PreviousAttemptID == b.AttemptID || b.RelatedID == "" || b.SourceAt == nil) {
		return errors.New("native resume requires distinct previous episode, exact source boundary and native source time")
	}
	if b.ExplanationLanguage != "" && b.ExplanationLanguage != "ko" && b.ExplanationLanguage != "en" {
		return errors.New("unsupported boundary explanation language")
	}
	if b.ExplanationOrigin != "" && b.ExplanationOrigin != "written" && b.ExplanationOrigin != "type_default" {
		return errors.New("unsupported boundary explanation origin")
	}
	if b.Provider == "" || b.NativeID == "" || b.AttemptID == "" || b.OperationID == "" || b.Key == "" || b.Evidence == "" || b.Source == "" || b.ObservedAt.IsZero() {
		return errors.New("boundary requires exact native/attempt, stable operation/key and evidence")
	}
	if b.Provider != "codex" && b.Provider != "claude" {
		return errors.New("unsupported native boundary provider")
	}
	for _, value := range []string{b.NativeID, b.AttemptID, b.OperationID, b.Key, b.Evidence, b.Source} {
		if strings.TrimSpace(value) == "" {
			return errors.New("blank boundary identity/key/evidence")
		}
	}
	switch b.Role {
	case "controller", "registrar", "worker", "reviewer", "unknown":
	case "sub_controller":
		if b.Source != T3ActivitySource {
			return errors.New("unsupported boundary role")
		}
	default:
		return errors.New("unsupported boundary role")
	}
	switch b.Kind {
	case "start", "phase", "wait", "resume", "end", "task_link", "observation", "handoff_request", "handoff_delivery", "handoff_claim", "collection_failure":
	default:
		return errors.New("unsupported boundary kind")
	}
	if (b.Kind == "resume" || b.Kind == "handoff_request" || b.Kind == "handoff_delivery" || b.Kind == "handoff_claim") && b.RelatedID == "" {
		return errors.New("related wait/handoff boundary required")
	}
	if b.Kind == "task_link" && len(b.TaskIDs) == 0 {
		return errors.New("canonical tasks required for association")
	}
	switch b.MeasurementScope {
	case "":
	case "task":
		if (b.Kind != "start" && b.Kind != "end") || (b.Source != "current_native_boundary" && b.Source != T3ActivitySource) || len(b.TaskIDs) != 1 {
			return errors.New("task measurement requires one task and a current native START or END")
		}
	case "registration_item", "registration_batch":
		if b.Kind != "task_link" || b.Source != "registration_apply" || b.Role != "registrar" || b.RequestID == "" || len(b.RegistrationItems) != len(b.TaskIDs) || (b.MeasurementScope == "registration_item" && len(b.TaskIDs) != 1) {
			return errors.New("registration measurement requires exact Registrar request, item and task evidence")
		}
		for i, item := range b.RegistrationItems {
			if item.Key == "" || item.EventID == "" || item.TaskID != b.TaskIDs[i] {
				return errors.New("invalid registration item measurement link")
			}
		}
	default:
		return errors.New("unsupported operation measurement scope")
	}
	if b.Kind == "collection_failure" && b.Error == "" {
		return errors.New("original collection error required")
	}
	if (b.RecipientAttemptID != "" || b.DeliveryMessageID != "") &&
		(b.Role != "controller" || b.Phase != "handoff_delivery" || b.RecipientAttemptID == "" ||
			(b.Kind != "start" && b.Kind != "end") || (b.Kind == "end") != (b.DeliveryMessageID != "")) {
		return errors.New("delivery requires exact recipient attempt and observed END message")
	}
	if b.Wait != nil && b.Kind != "wait" {
		return errors.New("wait metadata only belongs to a wait boundary")
	}
	if b.Source == T3ActivitySource {
		if b.Provider != "codex" || b.ThreadID == "" || b.NativeRunID == "" || b.NativeAttemptID == "" ||
			b.NativeItemID == "" || b.ActorPath == "" || b.Role == "unknown" ||
			b.SourceAt == nil || b.SourceAt.IsZero() || b.SourceAt.After(b.ObservedAt) ||
			b.MeasurementScope != "task" || (b.AssignmentID == "" && b.RelatedID == "") ||
			(b.Kind != "start" && b.Kind != "end") || b.Key != b.Kind {
			return errors.New("provider tool boundary requires exact native item, actor, task and source time")
		}
	}
	return nil
}

// ValidateEpisodeResume does not close an old operation/wait. A new current
// boundary links the genuine terminal native source to the continuing exact
// task/role/assignment. Missing old stop reports stay missing.
func ValidateEpisodeResume(current, previous Attempt, related OperationBoundary, terminal T3Receipt, now time.Time) error {
	if current.Provider != previous.Provider || current.AttemptID == previous.AttemptID || current.RuntimeAgentID == "" || current.RuntimeAgentID != previous.RuntimeAgentID || current.SessionID != previous.SessionID || current.AgentPath != previous.AgentPath || current.TaskID == "" || current.TaskID != previous.TaskID || current.BindingState != BindingBound || previous.BindingState != BindingBound || current.Terminal || !previous.Terminal || current.NativeReceipt == nil || previous.NativeReceipt == nil || current.StateEvidenceSource != EvidenceT3 || previous.StateEvidenceSource != EvidenceT3 || !HasObservedExecution(current) || !HasObservedExecution(previous) {
		return errors.New("resume requires same native/task/role, distinct genuine current and terminal episodes")
	}
	assignment := current.BindingEvidence["assignment_id"]
	if assignment == "" || assignment != previous.BindingEvidence["assignment_id"] {
		return errors.New("resume requires exact continuing assignment, never live task reassignment")
	}
	if related.ID == "" || related.AttemptID != previous.AttemptID || related.NativeID != previous.RuntimeAgentID || related.Role != boundaryRoleFromPath(previous.AgentPath) || related.ThreadID != previous.NativeReceipt.ThreadID {
		return errors.New("resume source boundary differs from actual previous actor")
	}
	linked := false
	for _, task := range related.TaskIDs {
		if task == current.TaskID {
			linked = true
		}
	}
	if !linked {
		return errors.New("previous boundary has no exact continuing task association")
	}
	if terminal.Origin != "t3_local_projection_v2" || terminal.Provider != current.Provider || terminal.State == StateRunning || terminal.NativeAttemptID != previous.NativeReceipt.NativeAttemptID || terminal.RunID != previous.NativeReceipt.RunID || terminal.ThreadID != current.NativeReceipt.ThreadID || terminal.SessionID != current.SessionID {
		return errors.New("previous native terminal source does not match continuing actor")
	}
	end, err := time.Parse(time.RFC3339Nano, terminal.CompletedAt)
	if err != nil || end.After(now) {
		return errors.New("verified previous native completion required")
	}
	start, err := time.Parse(time.RFC3339Nano, current.NativeReceipt.StartedAt)
	if err != nil || start.Before(end) || start.After(now) {
		return errors.New("current native episode overlaps or precedes previous completion")
	}
	return nil
}

func VerifyOperationResume(project, canonical, currentID, previousID, relatedID string, now time.Time) (Attempt, T3Receipt, error) {
	ledger, err := BuildLedger(project, 0, now)
	if err != nil {
		return Attempt{}, T3Receipt{}, err
	}
	var current, previous Attempt
	for _, a := range ledger.Attempts {
		if a.AttemptID == currentID {
			current = a
		}
		if a.AttemptID == previousID {
			previous = a
		}
	}
	rows, err := ReadOperationBoundaries(project)
	if err != nil {
		return current, T3Receipt{}, err
	}
	var related OperationBoundary
	for _, b := range rows {
		if b.ID == relatedID {
			related = b
		}
	}
	if previous.NativeReceipt == nil {
		return current, T3Receipt{}, errors.New("previous observed T3 receipt required")
	}
	r := previous.NativeReceipt
	terminal, err := ReadT3HistoricalExecution(T3Selector{CanonicalProject: canonical, ThreadID: r.ThreadID, SessionID: previous.SessionID, RuntimeAgentID: previous.RuntimeAgentID, RunID: r.RunID, NativeAttemptID: r.NativeAttemptID}, now)
	if err != nil {
		return current, terminal, err
	}
	return current, terminal, ValidateEpisodeResume(current, previous, related, terminal, now)
}

// Reads never create storage. A corrupt line is reported along with valid rows,
// so a collection failure cannot silently become a complete/empty timeline.
func ReadOperationBoundaries(project string) ([]OperationBoundary, error) {
	path := OperationBoundaryPath(project)
	if err := boundaryPathSafe(project); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return []OperationBoundary{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := []OperationBoundary{}
	seen := map[string]OperationBoundary{}
	var failures []error
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), 1024*1024)
	for line := 1; s.Scan(); line++ {
		var b OperationBoundary
		if err := json.Unmarshal(s.Bytes(), &b); err != nil {
			failures = append(failures, fmt.Errorf("boundary line %d: %w", line, err))
			continue
		}
		if err := validateBoundary(b); err != nil || b.ID != boundaryID(b) {
			failures = append(failures, fmt.Errorf("invalid boundary line %d: %v", line, err))
			continue
		}
		if prior, ok := seen[b.ID]; ok {
			if !reflect.DeepEqual(prior, b) {
				failures = append(failures, fmt.Errorf("boundary ID conflict at line %d", line))
			}
			continue
		}
		seen[b.ID] = b
		out = append(out, b)
	}
	if err := s.Err(); err != nil {
		failures = append(failures, err)
	}
	return out, errors.Join(failures...)
}

func boundaryPathSafe(project string) error {
	for _, p := range []string{filepath.Join(project, "_task_mecca"), filepath.Join(project, "_task_mecca", ".runtime"), OperationBoundaryPath(project)} {
		st, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("boundary symlink refused: %s", p)
		}
	}
	return nil
}

// AppendOperationBoundary is idempotent by native+attempt+operation+key. Retries
// preserve the first observation time; conflicting reuse fails without mutation.
// now is supplied by the supported collector, never accepted as a CLI timestamp.
func AppendOperationBoundary(project string, b OperationBoundary, now time.Time) (OperationBoundary, bool, error) {
	var err error
	b, err = PrepareOperationBoundary(b, now)
	if err != nil {
		return b, false, err
	}
	if _, err = RecordCollectionReceipt(project, BoundaryCollectionReceipt(b, "pending", "", now)); err != nil {
		return b, false, fmt.Errorf("durable boundary intent unavailable: %w", err)
	}
	var recorded bool
	func() {
		var release func()
		release, err = projectguard.AcquireStateLock(project, "execution-boundaries")
		if err != nil {
			return
		}
		defer release()
		b, recorded, err = appendPreparedBoundary(project, b)
	}()
	if err != nil {
		_, failureErr := RecordCollectionReceipt(project, BoundaryCollectionReceipt(b, "failed", err.Error(), time.Now().UTC()))
		return b, false, errors.Join(err, failureErr)
	}
	if _, ackErr := RecordCollectionReceipt(project, BoundaryCollectionReceipt(b, "ack", "", time.Now().UTC())); ackErr != nil {
		return b, recorded, fmt.Errorf("boundary appended; ACK uncertain, reconcile same key before retry: %w", ackErr)
	}
	return b, recorded, nil
}

// RecoverRegistrationLink acknowledges a previously recorded task-link intent
// with its original timestamp. It never creates a START or END or reconstructs
// an intent that did not reach durable storage.
func RecoverRegistrationLink(project string, intent CollectionReceipt, now time.Time) error {
	if intent.Status != "pending" || intent.Boundary == nil {
		return errors.New("durable registration link intent required")
	}
	b := *intent.Boundary
	if b.Kind != "task_link" || b.Source != "registration_apply" ||
		(b.MeasurementScope != "registration_item" && b.MeasurementScope != "registration_batch") ||
		b.ObservedAt.After(intent.At) || intent.At.After(now) || intent.Key != "boundary:"+b.ID {
		return errors.New("invalid registration link intent")
	}
	prepared, err := PrepareOperationBoundary(b, b.ObservedAt)
	if err != nil || !reflect.DeepEqual(prepared, b) {
		return errors.New("invalid original registration boundary")
	}
	release, err := projectguard.AcquireStateLock(project, "execution-boundaries")
	if err != nil {
		return err
	}
	defer release()
	rows, err := ReadCollectionReceipts(project)
	if err != nil {
		return err
	}
	found := false
	for _, row := range rows {
		if row.Key != intent.Key {
			continue
		}
		if row.Status == "pending" {
			if !reflect.DeepEqual(row.Boundary, intent.Boundary) {
				return errors.New("ambiguous original registration link intent")
			}
			found = found || row.ID == intent.ID
		}
		if row.Status == "ack" && reflect.DeepEqual(row.Boundary, intent.Boundary) {
			return nil
		}
	}
	if !found {
		return errors.New("registration link intent is absent from outbox")
	}
	if _, _, err := appendPreparedBoundary(project, b); err != nil {
		return err
	}
	_, err = RecordCollectionReceipt(project, BoundaryCollectionReceipt(b, "ack", "", now))
	return err
}

// PrepareOperationBoundary performs the same validation used by the writer,
// without creating a journal/lock or backdating any measured boundary.
func PrepareOperationBoundary(b OperationBoundary, now time.Time) (OperationBoundary, error) {
	if now.IsZero() {
		return b, errors.New("current observation time required")
	}
	b.ObservedAt = now.UTC()
	b.ID = boundaryID(b)
	b.TaskIDs = append([]string(nil), b.TaskIDs...)
	sort.Strings(b.TaskIDs)
	b.TaskIDs = compactTasks(b.TaskIDs)
	b.RegistrationItems = append([]RegistrationItem(nil), b.RegistrationItems...)
	sort.Slice(b.RegistrationItems, func(i, j int) bool { return b.RegistrationItems[i].TaskID < b.RegistrationItems[j].TaskID })
	if err := validateBoundary(b); err != nil {
		return b, err
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return b, err
	}
	if len(raw) > 1024*1024-2 {
		return b, errors.New("boundary exceeds supported journal row size")
	}
	return b, nil
}

func appendPreparedBoundary(project string, b OperationBoundary) (OperationBoundary, bool, error) {
	rows, err := ReadOperationBoundaries(project)
	if err != nil {
		return b, false, err
	}
	for _, old := range rows {
		if old.ID == b.ID {
			same := b
			same.ObservedAt = old.ObservedAt
			if reflect.DeepEqual(same, old) {
				return old, false, nil
			}
			return b, false, errors.New("boundary key reused with conflicting evidence")
		}
	}
	if err = boundaryPathSafe(project); err != nil {
		return b, false, err
	}
	f, err := os.OpenFile(OperationBoundaryPath(project), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return b, false, err
	}
	raw, err := json.Marshal(b)
	if err == nil {
		raw = append(raw, '\n')
		var n int
		n, err = f.Write(raw)
		if err == nil && n != len(raw) {
			err = errors.New("short boundary append")
		}
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	return b, err == nil, err
}

func compactTasks(xs []string) []string {
	out := xs[:0]
	for _, x := range xs {
		if x != "" && (len(out) == 0 || out[len(out)-1] != x) {
			out = append(out, x)
		}
	}
	return out
}

// Automatic native events are observations, never measured work/phase/wait.
func collectNativeBoundary(project string, a Attempt, r T3Receipt, now time.Time) error {
	role := boundaryRoleFromPath(a.AgentPath)
	key := "native_start_observed"
	if r.State != StateRunning {
		key = "native_end_observed"
	}
	sourceAt, _ := time.Parse(time.RFC3339Nano, r.StartedAt)
	if r.CompletedAt != "" {
		sourceAt, _ = time.Parse(time.RFC3339Nano, r.CompletedAt)
	}
	tasks := []string{}
	if a.TaskID != "" {
		tasks = append(tasks, a.TaskID)
	}
	// Task binding can arrive later: association is a separate immutable event.
	_, _, err := AppendOperationBoundary(project, OperationBoundary{Key: key, OperationID: "native:" + r.NativeAttemptID, Provider: r.Provider, NativeID: r.SessionID, AttemptID: a.AttemptID, ThreadID: r.ThreadID, Role: "unknown", Kind: "observation", SourceAt: &sourceAt, Source: "t3_structured", Evidence: r.NativeAttemptID + ":" + string(r.State)}, now)
	if err != nil {
		return err
	}
	if len(tasks) > 0 {
		_, _, err = AppendOperationBoundary(project, OperationBoundary{Key: "task_binding:" + a.TaskID, OperationID: "native:" + r.NativeAttemptID, Provider: r.Provider, NativeID: r.SessionID, AttemptID: a.AttemptID, ThreadID: r.ThreadID, Role: role, Kind: "task_link", TaskIDs: tasks, Source: "runtime_binding", Evidence: a.AttemptID + ":" + a.TaskID}, now)
	}
	return err
}

func collectHookBoundary(project string, e ExecutionEvent, now time.Time) error {
	// Hooks without an exact native session cannot establish a new identity.
	// Existing hook journal still preserves those events and their diagnostics.
	if e.SessionID == "" || e.AttemptID == "" {
		return nil
	}
	sourceAt, err := time.Parse(time.RFC3339Nano, e.ObservedAt)
	if err != nil {
		return err
	}
	_, _, err = AppendOperationBoundary(project, OperationBoundary{Key: "hook:" + e.EventID, OperationID: "native:" + e.AttemptID, Provider: e.Provider, NativeID: e.SessionID, AttemptID: e.AttemptID, Role: "unknown", Kind: "observation", SourceAt: &sourceAt, Source: "provider_hook", Evidence: e.EventID + ":" + e.HookEventName}, now)
	if err != nil {
		return err
	}
	ledger, err := BuildLedger(project, 0, now)
	if err != nil {
		return err
	}
	matches := []Attempt{}
	for _, a := range ledger.Attempts {
		if a.AttemptID == e.AttemptID && a.SessionID == e.SessionID && (e.RuntimeAgentID == "" || a.RuntimeAgentID == e.RuntimeAgentID) {
			matches = append(matches, a)
		}
	}
	if len(matches) == 1 && matches[0].BindingState == BindingBound && matches[0].TaskID != "" {
		a := matches[0]
		_, _, err = AppendOperationBoundary(project, OperationBoundary{Key: "task_binding:" + a.TaskID, OperationID: "native:" + e.AttemptID, Provider: e.Provider, NativeID: e.SessionID, AttemptID: e.AttemptID, Role: boundaryRoleFromPath(a.AgentPath), Kind: "task_link", TaskIDs: []string{a.TaskID}, Source: "runtime_binding", Evidence: a.AttemptID + ":" + a.TaskID}, now)
	}
	return err
}

func boundaryRoleFromPath(path string) string {
	switch path {
	case "/root/controller":
		return "controller"
	case "/root/registrar":
		return "registrar"
	}
	if strings.HasPrefix(path, "/root/controller/reviewer/") {
		return "reviewer"
	}
	if strings.HasPrefix(path, "/root/controller/") {
		name := strings.TrimPrefix(path, "/root/controller/")
		if name != "" && !strings.Contains(name, "/") && !strings.HasPrefix(name, "sub-") {
			return "worker"
		}
	}
	return "unknown"
}
