package runtimeobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestA102ManagedAdmissionNeedsExactCurrentOperationACK(t *testing.T) {
	p := t.TempDir()
	now := time.Now().UTC()
	if err := AppendExecutionEvent(p, ExecutionEvent{EventID: "fixture-state", EventKind: "state", AttemptID: "fixture-run", Provider: "codex", SessionID: "fixture-native", RuntimeAgentID: "fixture-native", State: StateRunning, ObservedAt: now.Format(time.RFC3339Nano), EvidenceSource: EvidenceHook, ObservationQuality: QualityObserved}); err != nil {
		t.Fatal(err)
	}
	if _, err := BindAttempt(p, "fixture-run", "FIXTURE-1", "/root/registrar", "explicit", "", nil, now); err != nil {
		t.Fatal(err)
	}
	check := func() error {
		return RequireCollectionACK(p, "FIXTURE-1", "fixture-native", "fixture-run", "registrar", now)
	}
	if check() == nil {
		t.Fatal("no operation admitted")
	}
	b := OperationBoundary{Key: "fixture-start", OperationID: "fixture-operation", Provider: "codex", NativeID: "fixture-native", AttemptID: "fixture-run", Role: "registrar", Kind: "start", TaskIDs: []string{"FIXTURE-1"}, Source: "offline_fixture", Evidence: "synthetic explicit fixture start"}
	b, err := PrepareOperationBoundary(b, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCollectionReceipt(p, BoundaryCollectionReceipt(b, "pending", "", now)); err != nil {
		t.Fatal(err)
	}
	if check() == nil {
		t.Fatal("pending ACK admitted")
	}
	if _, _, err := AppendOperationBoundary(p, b, now); err != nil {
		t.Fatal(err)
	}
	if err := check(); err != nil {
		t.Fatal("ACK did not admit own operation", err)
	}
	phase := b
	phase.Key = "fixture-next"
	phase.Kind = "phase"
	phase, err = PrepareOperationBoundary(phase, now.Add(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCollectionReceipt(p, BoundaryCollectionReceipt(phase, "failed", "fixture original phase append failed", now)); err != nil {
		t.Fatal(err)
	}
	if check() == nil {
		t.Fatal("unresolved phase failure admitted")
	}
	if _, _, err := AppendOperationBoundary(p, phase, now.Add(2*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := check(); err != nil {
		t.Fatal("same-key recovery ACK did not admit", err)
	}
	if RequireCollectionACK(p, "FIXTURE-1", "fixture-native", "fixture-foreign-run", "registrar", now) == nil {
		t.Fatal("foreign episode admitted")
	}
	rows, err := ReadCollectionReceipts(p)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.Status == "failed" && r.Error == "fixture original phase append failed" {
			found = true
		}
	}
	if !found {
		t.Fatal("recovery erased original failure")
	}
}

func TestStaffHandoffDispatchACKMatchesScope(t *testing.T) {
	p := t.TempDir()
	now := time.Now().UTC()
	r := T3Receipt{Origin: "t3_local_projection_v2", Provider: "codex", SessionID: "registrar", ThreadID: "thread",
		NativeAttemptID: "native-attempt", RunID: "run", State: StateRunning, ObservedAt: now.Format(time.RFC3339Nano)}
	e := ExecutionEvent{EventID: "observed", EventKind: "state", AttemptID: "attempt", Provider: r.Provider, SessionID: r.SessionID,
		RuntimeAgentID: r.SessionID, TurnID: r.NativeAttemptID, State: r.State, ObservedAt: r.ObservedAt,
		EvidenceSource: EvidenceT3, ObservationQuality: QualityObserved, NativeReceipt: &r}
	if err := AppendExecutionEvent(p, e); err != nil {
		t.Fatal(err)
	}
	if _, err := BindAttempt(p, e.AttemptID, "A-1", "/root/registrar", "explicit", "", nil, now); err != nil {
		t.Fatal(err)
	}
	check := func(task, native, attempt, role, thread, handoff string) error {
		return RequireHandoffDispatchACK(p, task, native, attempt, role, thread, handoff, now)
	}
	b := OperationBoundary{Key: "start", OperationID: "delivery", Provider: r.Provider, NativeID: r.SessionID, ThreadID: r.ThreadID,
		AttemptID: e.AttemptID, Role: "registrar", Kind: "start", Source: "current_native_boundary", Evidence: "fixture delivery",
		MeasurementScope: "task", Phase: "handoff_delivery", TaskIDs: []string{"A-1"}, RelatedID: "handoff"}
	if _, _, err := AppendOperationBoundary(p, b, now); err != nil {
		t.Fatal(err)
	}
	if err := check("A-1", "registrar", "attempt", "registrar", "thread", "handoff"); err != nil {
		t.Fatal(err)
	}
	scope := []string{"A-1", "registrar", "attempt", "registrar", "thread", "handoff"}
	for i := range scope {
		other := append([]string(nil), scope...)
		other[i] = "different"
		if err := check(other[0], other[1], other[2], other[3], other[4], other[5]); err == nil {
			t.Errorf("accepted a different dispatch scope at field %d", i)
		}
	}
	b.Key, b.Kind = "end", "end"
	if _, _, err := AppendOperationBoundary(p, b, now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := check("A-1", "registrar", "attempt", "registrar", "thread", "handoff"); err == nil {
		t.Fatal("closed operation gave current mutation authority")
	}
}

func TestA98OutboxPendingFailureRetryAndACKPreserveOriginal(t *testing.T) {
	p := t.TempDir()
	now := time.Now().UTC()
	b := boundaryFixture()
	// Force the actual operation append to fail after durable preparation.
	if err := os.MkdirAll(OperationBoundaryPath(p), 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := AppendOperationBoundary(p, b, now); err == nil {
		t.Fatal("failed append claimed success")
	}
	rows, err := ReadCollectionReceipts(p)
	if err != nil || len(rows) != 2 || rows[0].Status != "pending" || rows[1].Status != "failed" || rows[1].Error == "" {
		t.Fatalf("failure not durable %v %+v", err, rows)
	}
	originalError := rows[1].Error
	if err := os.Remove(OperationBoundaryPath(p)); err != nil {
		t.Fatal(err)
	}
	actual, inserted, err := AppendOperationBoundary(p, b, now.Add(time.Minute))
	if err != nil || !inserted || !actual.ObservedAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("retry backdated/failed %+v %v", actual, err)
	}
	if _, again, err := AppendOperationBoundary(p, b, now.Add(2*time.Minute)); err != nil || again {
		t.Fatalf("retry duplicated boundary %v", err)
	}
	rows, err = ReadCollectionReceipts(p)
	if err != nil || rows[1].Error != originalError || rows[len(rows)-1].Status != "ack" {
		t.Fatal("failure erased or ACK absent", err, rows)
	}
	boundaries, err := ReadOperationBoundaries(p)
	if err != nil || len(boundaries) != 1 {
		t.Fatal("operation duplicated", err, boundaries)
	}
}

func TestA98RequestBeforeNativeHasNoAuthoritativeActor(t *testing.T) {
	p := t.TempDir()
	r := RequestCollectionReceipt("request", "stable-request-key", "pending", "", time.Now().UTC())
	if _, err := RecordCollectionReceipt(p, r); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCollectionReceipt(p, r); err != nil {
		t.Fatal(err)
	}
	rows, err := ReadCollectionReceipts(p)
	if err != nil || len(rows) != 1 || rows[0].Boundary != nil || rows[0].Activity != nil || rows[0].Status != "pending" {
		t.Fatal("request acquired actor", err, rows)
	}
	// A process exit after this durable pending record is explicitly recoverable,
	// and reading it neither closes execution nor manufactures an ACK.
	if rows[0].Owner == "" || rows[0].ResumeCondition == "" {
		t.Fatal("recovery responsibility missing")
	}
}

func TestA98OutboxWriteDeniedCorruptionAndSymlinkFailClosed(t *testing.T) {
	p := t.TempDir()
	foreign := filepath.Join(t.TempDir(), "preserve")
	if err := os.WriteFile(foreign, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(CollectionOutboxPath(p)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, CollectionOutboxPath(p)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := AppendOperationBoundary(p, boundaryFixture(), time.Now()); err == nil {
		t.Fatal("unwritable intent allowed append")
	}
	if _, err := os.Stat(OperationBoundaryPath(p)); !os.IsNotExist(err) {
		t.Fatal("boundary written despite missing durable intent")
	}
	raw, _ := os.ReadFile(foreign)
	if string(raw) != "original" {
		t.Fatal("foreign journal modified")
	}
	if err := os.Remove(CollectionOutboxPath(p)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(CollectionOutboxPath(p), []byte("{invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCollectionReceipts(p); err == nil {
		t.Fatal("corrupt pending hidden")
	}
	if _, _, err := AppendOperationBoundary(p, boundaryFixture(), time.Now()); err == nil {
		t.Fatal("corrupt durable intent ignored")
	}
}

func TestA98OutboxDetectsValidJSONContentCorruption(t *testing.T) {
	p := t.TempDir()
	r, err := RecordCollectionReceipt(p, RequestCollectionReceipt("request", "key", "pending", "", time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	r.Status = "ack"
	raw, _ := json.Marshal(r)
	if err := os.WriteFile(CollectionOutboxPath(p), append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadCollectionReceipts(p); err == nil {
		t.Fatal("altered receipt became a successful ACK")
	}
	if _, err := RecordCollectionReceipt(p, RequestCollectionReceipt("request", "key", "ack", "", time.Now())); err == nil {
		t.Fatal("corrupt receipt overwritten by retry")
	}
}

func TestCollectionReceiptReadErrorRespectsReadableEnvelopeTime(t *testing.T) {
	project := t.TempDir()
	path := CollectionOutboxPath(project)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 3, 0, 56, 39, 0, time.UTC)
	malformed := `{"at":"2026-12-03T00:56:39Z","boundary":"malformed"}` + "\n"
	if err := os.WriteFile(path, []byte(malformed), 0600); err != nil {
		t.Fatal(err)
	}
	for _, cutoff := range []time.Time{at.Add(-time.Nanosecond), at} {
		receipts, err := ReadCollectionReceiptsAsOf(project, cutoff)
		if len(receipts) != 0 || (err != nil) != cutoff.Equal(at) {
			t.Fatalf("cutoff %s: receipts=%v, error=%v", cutoff, receipts, err)
		}
	}
}

func TestT3ActivityOutboxCannotAffectManagedAdmission(t *testing.T) {
	project := t.TempDir()
	now := time.Now().UTC()
	const task, native, attempt = "A-113", "tool-collector-native", "tool-collector-attempt"
	event := ExecutionEvent{EventID: "activity-state", EventKind: "state", AttemptID: attempt,
		Provider: "codex", SessionID: native, RuntimeAgentID: native, State: StateRunning,
		ObservedAt: now.Format(time.RFC3339Nano), EvidenceSource: EvidenceHook, ObservationQuality: QualityObserved}
	if err := AppendExecutionEvent(project, event); err != nil {
		t.Fatal(err)
	}
	if _, err := BindAttempt(project, attempt, task, "/root/registrar", "explicit", "", nil, now); err != nil {
		t.Fatal(err)
	}
	start := OperationBoundary{Key: "start", OperationID: "t3-tool:auto", Provider: "codex",
		NativeID: native, AttemptID: attempt, ThreadID: "thread", NativeRunID: "run", NativeAttemptID: "native-attempt",
		NativeItemID: "tool", ActorPath: "/root/registrar", Role: "registrar", Kind: "start", SourceAt: &now,
		TaskIDs: []string{task}, AssignmentID: "assigned", Source: T3ActivitySource, MeasurementScope: "task", Evidence: "provider fixture"}
	if _, _, err := AppendOperationBoundary(project, start, now); err != nil {
		t.Fatal(err)
	}
	check := func(phase ...string) error {
		return RequireCollectionACK(project, task, native, attempt, "registrar", now, phase...)
	}
	if check() == nil {
		t.Fatal("a durable automatic START cannot authorize admission")
	}
	end := start
	end.Kind, end.Key = "end", "end"
	end.SourceAt = &now
	prepared, err := PrepareOperationBoundary(end, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCollectionReceipt(project, BoundaryCollectionReceipt(prepared, "pending", "", now)); err != nil {
		t.Fatal(err)
	}
	explicit := start
	explicit.Key, explicit.OperationID = "manual-start", "manual"
	explicit.Source, explicit.Phase = "current_native_boundary", "handoff_delivery"
	if _, _, err := AppendOperationBoundary(project, explicit, now); err != nil {
		t.Fatal(err)
	}
	if err := check("handoff_delivery"); err != nil {
		t.Fatal("automatic pending END blocked the explicit operation:", err)
	}
	if check("independent_review") == nil {
		t.Fatal("missing explicit phase unexpectedly authorized")
	}
}
