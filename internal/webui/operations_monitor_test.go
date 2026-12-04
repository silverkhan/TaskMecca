package webui

import (
	"bytes"
	stdcontext "context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/maintenance"
	"github.com/silverkhan/TaskMecca/internal/notify"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

func testOperationProject(t *testing.T) string {
	t.Helper()
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "_task_mecca", "data", "backlog"), 0755); err != nil {
		t.Fatal(err)
	}
	return project
}

func testOperationHook(t *testing.T, project, event string, at time.Time) runtimeobs.ExecutionEvent {
	t.Helper()
	value, err := runtimeobs.ObserveHook(project, "codex", strings.NewReader(event), at)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// A pending native dispatch has identity but no verified execution receipt.
// Use it when exercising unknown-state delivery; project Hook setup is not
// evidence about the current attempt.
func testOperationUnverified(t *testing.T, project, session, native string, at time.Time) runtimeobs.Attempt {
	t.Helper()
	id := "pending-" + session
	err := runtimeobs.AppendExecutionEvent(project, runtimeobs.ExecutionEvent{EventID: id, EventKind: "state", AttemptID: id, Provider: "codex", SessionID: session, RuntimeAgentID: native, State: runtimeobs.StateRunning, ObservedAt: at.Format(time.RFC3339Nano), EvidenceSource: runtimeobs.EvidenceManualBinding, ObservationQuality: runtimeobs.QualityInferred})
	if err != nil {
		t.Fatal(err)
	}
	return runtimeobs.Attempt{AttemptID: id}
}

func TestOperationEpisodesPreserveEvidenceAcrossRestartAndRecurrence(t *testing.T) {
	t.Setenv("TASK_MECCA_STALE_WARN_SECONDS", "2")
	project := testOperationProject(t)
	backlogPath := filepath.Join(project, "_task_mecca", "data", "backlog", "000005.A-5.monitor.doing.md")
	if err := os.WriteFile(backlogPath, []byte("# A-5 Monitor\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := runtimeobs.EnsureHooks(project, "codex"); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Add(time.Second)
	start := testOperationHook(t, project, `{"session_id":"s","turn_id":"t","hook_event_name":"SubagentStart","agent_id":"worker"}`, base)
	if _, err := runtimeobs.BindAttempt(project, start.AttemptID, "A-5", "/root/controller/worker", "explicit", "", map[string]string{"source": "test"}, base.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	threshold := runtimeobs.StaleWarnDuration()
	if threshold != 2*time.Second {
		t.Fatalf("configured silence threshold=%v", threshold)
	}
	before, err := scanOperationProject(project, base.Add(threshold-time.Nanosecond))
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Incidents) != 0 {
		t.Fatalf("premature silence alert: %+v", before.Incidents)
	}

	first, err := scanOperationProject(project, base.Add(threshold+time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Incidents) != 1 || first.Incidents[0].Kind != "no_signal" || first.Incidents[0].Quality != "verification_required" {
		t.Fatalf("initial incident=%+v", first.Incidents)
	}
	id := first.Incidents[0].ID
	if first.Incidents[0].EndedAt != "" || first.Incidents[0].LastObservedAt == "" || first.Incidents[0].DetectedAt == "" {
		t.Fatalf("unsupported end time or missing evidence: %+v", first.Incidents[0])
	}
	second, err := scanOperationProject(project, base.Add(threshold+2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Incidents) != 1 || second.Incidents[0].ID != id {
		t.Fatalf("duplicate episode: %+v", second.Incidents)
	}

	activityAt := base.Add(threshold + 3*time.Second)
	testOperationHook(t, project, `{"session_id":"s","turn_id":"t","hook_event_name":"PreToolUse","agent_id":"worker","tool_use_id":"tool-1"}`, activityAt)
	recovered, err := scanOperationProject(project, activityAt.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Incidents[0].RecoveredAt == "" {
		t.Fatalf("recovery not recorded: %+v", recovered.Incidents)
	}
	returning, err := scanOperationProject(project, activityAt.Add(threshold+time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var recurrence *operationIncident
	for i := range returning.Incidents {
		if returning.Incidents[i].Kind == "no_signal" && returning.Incidents[i].ID != id {
			recurrence = &returning.Incidents[i]
		}
	}
	if recurrence == nil {
		t.Fatalf("recurrence not a new episode: %+v", returning.Incidents)
	}
	reloaded, err := readOperationJournal(project)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Incidents[0].ID != id || reloaded.Incidents[0].RecoveredAt == "" {
		t.Fatalf("restart lost evidence: %+v", reloaded.Incidents)
	}
	if _, err := os.Stat(backlogPath); err != nil {
		t.Fatalf("monitor changed backlog lifecycle: %v", err)
	}
}

func TestOperationClassifiesConfirmedStopUnverifiedRuntimeAndMonitoringGap(t *testing.T) {
	project := testOperationProject(t)
	originalVerifier := operationHookVerifier
	operationHookVerifier = func(string, string) bool { return false }
	defer func() { operationHookVerifier = originalVerifier }()
	base := time.Now().UTC()
	start := testOperationUnverified(t, project, "s2", "worker-2", base)
	if _, err := runtimeobs.BindAttempt(project, start.AttemptID, "A-5", "/root/controller/worker", "explicit", "", nil, base.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	unknown, err := scanOperationProject(project, base.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(unknown.Incidents) != 1 || unknown.Incidents[0].Kind != "runtime_unknown" || unknown.Incidents[0].EndedAt != "" {
		t.Fatalf("pending execution receipt must remain unverified: %+v", unknown.Incidents)
	}
	stop := runtimeobs.ExecutionEvent{EventKind: "state", ObservedAt: base.Add(3 * time.Second).Format(time.RFC3339Nano), AttemptID: start.AttemptID,
		Provider: "codex", RuntimeAgentID: "worker-2", State: runtimeobs.StateErrored, Terminal: true,
		EvidenceSource: runtimeobs.EvidenceHook, ObservationQuality: runtimeobs.QualityObserved}
	if err := runtimeobs.AppendExecutionEvent(project, stop); err != nil {
		t.Fatal(err)
	}
	ended, err := scanOperationProject(project, base.Add(4*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(ended.Incidents) != 2 || ended.Incidents[1].Kind != "errored" || ended.Incidents[1].Quality != "confirmed" || ended.Incidents[1].EndedAt == "" {
		t.Fatalf("confirmed stop misclassified: %+v", ended.Incidents)
	}
	if ended.Incidents[0].RecoveredAt == "" {
		t.Fatalf("unknown incident not closed: %+v", ended.Incidents)
	}
	gapAt := base.Add(operationGapAfter + time.Minute)
	gap, err := scanOperationProject(project, gapAt)
	if err != nil {
		t.Fatal(err)
	}
	last := gap.Incidents[len(gap.Incidents)-1]
	if last.Kind != "monitor_gap" || last.EndedAt != "" || last.RecoveredAt != gapAt.Format(time.RFC3339Nano) {
		t.Fatalf("gap invented session end or lost recovery: %+v", last)
	}
	restartAt := gapAt.Add(time.Second)
	restarted := testOperationHook(t, project, `{"session_id":"s3","hook_event_name":"SubagentStart","agent_id":"worker-3"}`, restartAt)
	if _, err := runtimeobs.BindAttempt(project, restarted.AttemptID, "A-5", "/root/controller/worker", "explicit", "", nil, restartAt.Add(time.Nanosecond)); err != nil {
		t.Fatal(err)
	}
	resumed, err := scanOperationProject(project, restartAt.Add(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Incidents[1].RecoveredAt != "" {
		t.Fatalf("mere new attempt hid confirmed failure: %+v", resumed.Incidents)
	}
}

func TestOperationMonitorScansAllProjectsWithoutBrowserSubscription(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	primary := testOperationProject(t)
	secondary := testOperationProject(t)
	// Stop and join both projects' feeds before TempDir/environment cleanup.
	stopProjectAttentionFeedsForTest(t, primary)
	stopProjectAttentionFeedsForTest(t, secondary)
	if err := maintenance.RegisterProject(primary); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.RegisterProject(secondary); err != nil {
		t.Fatal(err)
	}
	installA83MockCurrentExecution(t)
	base := time.Now().UTC()
	tasks := map[string]string{primary:"A-6", secondary:"A-7"}
	for _, project := range []string{primary, secondary} {
		a83TypedActionFixture(t, project, tasks[project], "Owner access required", "Owner: grant access", runtimeobs.StateRunning)
		// Delivery is for a current task, not an unlinked diagnostic.
		if err := os.WriteFile(filepath.Join(project, "_task_mecca", "data", "backlog", "000005.A-5.current.doing.md"), []byte("# A-5 Current fixture\n- Agent: /root/controller/worker\n"), 0600); err != nil {
			t.Fatal(err)
		}
		start := testOperationUnverified(t, project, "s3", "worker-3", base)
		if _, err := runtimeobs.BindAttempt(project, start.AttemptID, "A-5", "/root/controller/worker", "explicit", "", nil, base.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	original := operationDeliver
	defer func() { operationDeliver = original }()
	delivered := map[string][]notify.Event{}
	operationDeliver = func(project string, events []notify.Event) []error {
		delivered[project] = append(delivered[project], events...)
		return nil
	}
	// The server monitor's scan does not require an HTTP request or SSE client.
	scanOperationProjects(primary, base.Add(2*time.Second))
	for _, project := range []string{primary, secondary} {
		journal, err := readOperationJournal(project)
		if err != nil {
			t.Fatal(err)
		}
		if journal.LastScanAt == "" || len(journal.Incidents) != 1 || journal.Incidents[0].Kind != "runtime_unknown" || len(delivered[project]) != 1 || delivered[project][0].TaskID != tasks[project] || delivered[project][0].Kind != "intervention" || delivered[project][0].ID == journal.Incidents[0].ID {
			t.Fatalf("project %s not monitored/delivered: %+v %+v", project, journal, delivered[project])
		}
	}
	ctx, cancel := stdcontext.WithCancel(stdcontext.Background())
	cancel()
	runOperationMonitor(ctx, primary)
}

func TestOperationMonitorExcludesPausedProjectWithoutRemovingIt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	primary := testOperationProject(t)
	paused := testOperationProject(t)
	if err := maintenance.RegisterProject(primary); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.RegisterProject(paused); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.SetProjectMonitoring(paused, false); err != nil {
		t.Fatal(err)
	}
	projects := operationProjects(primary)
	if len(projects) != 1 || projects[0] != primary {
		t.Fatalf("monitor targets=%v; paused project must stay registered but be excluded", projects)
	}
	if _, err := os.Stat(paused); err != nil {
		t.Fatalf("pausing monitoring must preserve project folder: %v", err)
	}
}

func TestOperationMonitorDoesNotReAddPausedMissingOrRemovedPrimary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASK_MECCA_HOME", t.TempDir())

	paused := testOperationProject(t)
	if err := maintenance.RegisterProject(paused); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.SetProjectMonitoring(paused, false); err != nil {
		t.Fatal(err)
	}
	if got := operationProjects(paused); len(got) != 0 {
		t.Fatalf("paused primary resurrected as monitor target: %v", got)
	}

	missing := testOperationProject(t)
	if err := maintenance.RegisterProject(missing); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(missing, missing+"-moved"); err != nil {
		t.Fatal(err)
	}
	if got := operationProjects(missing); len(got) != 0 {
		t.Fatalf("missing primary resurrected as monitor target: %v", got)
	}

	removed := testOperationProject(t)
	if err := maintenance.RegisterProject(removed); err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.RemoveProject(removed); err != nil {
		t.Fatal(err)
	}
	if got := operationProjects(removed); len(got) != 0 {
		t.Fatalf("removed primary resurrected as monitor target: %v", got)
	}
}

func TestOperationDoingAssignmentWithoutHookIsNotDeclaredDead(t *testing.T) {
	project := testOperationProject(t)
	path := filepath.Join(project, "_task_mecca", "data", "backlog", "000005.A-5.assigned.doing.md")
	content := "# A-5 Assigned\n- Agent: /root/controller/worker\n- 변경범위: -\n- 선행: -\n- 연관: -\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	journal, err := scanOperationProject(project, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(journal.Incidents) != 1 || journal.Incidents[0].Kind != "runtime_unknown" || journal.Incidents[0].Quality != "verification_required" || journal.Incidents[0].EndedAt != "" {
		t.Fatalf("unlinked assignment declared dead or ignored: %+v", journal.Incidents)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("backlog state changed: %v", err)
	}
}

func BenchmarkOperationScanSyntheticProject(b *testing.B) {
	project := b.TempDir()
	backlogDir := filepath.Join(project, "_task_mecca", "data", "backlog")
	if err := os.MkdirAll(backlogDir, 0755); err != nil {
		b.Fatal(err)
	}
	for i := 1; i <= 25; i++ {
		body := fmt.Sprintf("# A-%d Synthetic\n- Agent: /root/controller/worker-%d\n- 변경범위: benchmark fixture\n- 선행: -\n- 연관: -\n", i, i)
		path := filepath.Join(backlogDir, fmt.Sprintf("%06d.A-%d.synthetic.doing.md", i, i))
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			b.Fatal(err)
		}
		if _, err := runtimeobs.RecordAssignment(project, fmt.Sprintf("assignment-%d", i), fmt.Sprintf("A-%d", i), fmt.Sprintf("/root/controller/worker-%d", i), time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)); err != nil {
			b.Fatal(err)
		}
	}
	now := time.Date(2026, 10, 12, 1, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := scanOperationProject(project, now.Add(time.Duration(i)*time.Second)); err != nil {
			b.Fatal(err)
		}
	}
}

func TestOperationExplicitOutcomesHaveDistinctEvidenceAndSeverity(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		state runtimeobs.CanonicalState
		kind  string
		alert bool
	}{
		{runtimeobs.StateInterrupted, "interrupted", true},
		{runtimeobs.StateErrored, "errored", true},
		{runtimeobs.StateShutdown, "shutdown", true},
		{runtimeobs.StateCompleted, "normal_exit", false},
	} {
		attempt := runtimeobs.Attempt{AttemptID: "run-1", TaskID: "A-5", CurrentState: tc.state,
			StateEvidenceSource: runtimeobs.EvidenceHook, StateObservationQuality: runtimeobs.QualityObserved,
			Terminal: true, StartedAt: now.Add(-time.Minute).Format(time.RFC3339Nano), LastObservedAt: now.Format(time.RFC3339Nano), EndedAt: now.Format(time.RFC3339Nano)}
		signal, ok := classifyOperation("/project", attempt, now, false)
		if !ok || signal.incident.Kind != tc.kind || signal.incident.Quality != "confirmed" || signal.alert != tc.alert {
			t.Fatalf("%s classified as %+v, ok=%v", tc.state, signal, ok)
		}
		attempt.StateObservationQuality = runtimeobs.QualityInferred
		inferred, found := classifyOperation("/project", attempt, now, false)
		if tc.state != runtimeobs.StateCompleted && (!found || inferred.incident.Kind != "runtime_unknown") {
			t.Fatalf("inferred terminal state declared confirmed: %+v", inferred)
		}
	}
}

func TestOperationUnknownRecoveryRequiresRecentExactAssignmentHook(t *testing.T) {
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.UTC)
	incident := operationIncident{Kind: "runtime_unknown", Quality: "verification_required", TaskID: "A-5", AgentPath: "/root/controller/worker", AttemptID: "attempt-1", AssignmentID: "assignment-1", DetectedAt: now.Add(-time.Minute).Format(time.RFC3339Nano), LastObservedAt: now.Add(-time.Minute).Format(time.RFC3339Nano)}
	attempt := runtimeobs.Attempt{AttemptID: "attempt-1", TaskID: "A-5", AgentPath: incident.AgentPath, BindingState: runtimeobs.BindingBound, CurrentState: runtimeobs.StateRunning, StateEvidenceSource: runtimeobs.EvidenceHook, StateObservationQuality: runtimeobs.QualityObserved, StartedAt: now.Add(-2 * time.Minute).Format(time.RFC3339Nano), LastObservedAt: now.Add(-time.Second).Format(time.RFC3339Nano), LastActivityAt: now.Add(-time.Second).Format(time.RFC3339Nano)}
	attempt.BindingEvidence = map[string]string{"assignment_id": "assignment-1"}
	if recoveredAt, ok := operationEvidenceRecovery(incident, []runtimeobs.Attempt{attempt}, now); !ok || recoveredAt != attempt.LastActivityAt {
		t.Fatalf("same assignment Hook evidence did not recover at source time: %s %v", recoveredAt, ok)
	}
	wrongAssignment := attempt
	wrongAssignment.BindingEvidence = map[string]string{"assignment_id": "assignment-2"}
	if _, ok := operationEvidenceRecovery(incident, []runtimeobs.Attempt{wrongAssignment}, now); ok {
		t.Fatal("unrelated assignment recovered warning")
	}
	noHook := attempt
	noHook.StateEvidenceSource = runtimeobs.EvidenceManualBinding
	if _, ok := operationEvidenceRecovery(incident, []runtimeobs.Attempt{noHook}, now); ok {
		t.Fatal("non-Hook binding recovered warning")
	}
	stale := attempt
	stale.LastActivityAt = now.Add(-runtimeobs.StaleWarnDuration()).Format(time.RFC3339Nano)
	if _, ok := operationEvidenceRecovery(incident, []runtimeobs.Attempt{stale}, now); ok {
		t.Fatal("stale activity recovered warning")
	}
	confirmed := incident
	confirmed.Quality = "confirmed"
	if _, ok := operationEvidenceRecovery(confirmed, []runtimeobs.Attempt{attempt}, now); ok {
		t.Fatal("confirmed failure was automatically recovered")
	}
}

func TestOperationIncidentSharedSeverityAndNotificationClassification(t *testing.T) {
	cases := []struct {
		incident operationIncident
		severity string
		kind     string
	}{
		{operationIncident{Kind: "runtime_unknown", Quality: "verification_required"}, "warning", ""},
		{operationIncident{Kind: "no_signal", Quality: "verification_required"}, "warning", ""},
		{operationIncident{Kind: "errored", Quality: "confirmed"}, "error", "interrupted"},
		{operationIncident{Kind: "monitor_gap", Quality: "monitoring_gap"}, "info", ""},
	}
	for _, tc := range cases {
		if got := operationIncidentSeverity(tc.incident); got != tc.severity {
			t.Errorf("severity(%+v)=%q want %q", tc.incident, got, tc.severity)
		}
		if got := operationNotificationKind(tc.incident); got != tc.kind {
			t.Errorf("notificationKind(%+v)=%q want %q", tc.incident, got, tc.kind)
		}
	}
}

func TestReadOperationJournalBackfillsSeverityWithoutLosingHistory(t *testing.T) {
	project := testOperationProject(t)
	prior := operationIncident{
		ID: "legacy-warning", Key: "attempt:run-1", Project: project,
		AttemptID: "run-1", AssignmentID: "assignment-1", TaskID: "A-5",
		AgentPath: "/root/controller/worker", Kind: "runtime_unknown",
		Quality: "verification_required", Evidence: "legacy observation",
		DetectedAt: "2026-10-12T11:00:00Z", LastObservedAt: "2026-10-12T11:01:00Z",
		RecoveredAt: "2026-10-12T11:02:00Z", RecoveryEvidence: "legacy recovery evidence",
	}
	if err := writeOperationJournal(project, operationJournal{
		Version: 1, Project: project, LastScanAt: "2026-10-12T11:03:00Z",
		NextSequence: 7, Incidents: []operationIncident{prior},
	}); err != nil {
		t.Fatal(err)
	}

	journal, err := readOperationJournal(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(journal.Incidents) != 1 || journal.Incidents[0].Severity != "warning" || journal.Incidents[0].RecoveryEvidence != prior.RecoveryEvidence || journal.NextSequence != 7 || journal.LastScanAt != "2026-10-12T11:03:00Z" {
		t.Fatalf("severity backfill changed legacy history: %+v", journal)
	}
	if err := writeOperationJournal(project, journal); err != nil {
		t.Fatal(err)
	}
	reloaded, err := readOperationJournal(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Incidents) != 1 || reloaded.Incidents[0].ID != prior.ID || reloaded.Incidents[0].Severity != "warning" || reloaded.Incidents[0].RecoveryEvidence != prior.RecoveryEvidence {
		t.Fatalf("restart lost backfilled incident history: %+v", reloaded.Incidents)
	}
}

func TestOperationScanRecoveryKeepsSourceTimeAndDoesNotRedeliverAfterRestart(t *testing.T) {
	project := testOperationProject(t)
	taskPath := filepath.Join(project, "_task_mecca", "data", "backlog", "000005.A-5.assigned.doing.md")
	if err := os.WriteFile(taskPath, []byte("# A-5 Assigned\n- Agent: /root/controller/worker\n- 변경범위: -\n- 선행: -\n- 연관: -\n"), 0644); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Add(-30 * time.Minute)
	assignment, err := runtimeobs.RecordAssignment(project, "assignment-recovery", "A-5", "/root/controller/worker", base)
	if err != nil {
		t.Fatal(err)
	}
	initialHook := testOperationHook(t, project, `{"session_id":"recovery-session","turn_id":"recovery-turn","hook_event_name":"SubagentStart","agent_id":"recovery-worker"}`, base.Add(time.Second))
	if _, err := runtimeobs.BindAttempt(project, initialHook.AttemptID, "A-5", "/root/controller/worker", "explicit", "", map[string]string{"assignment_id": assignment.AssignmentID}, base.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	originalVerifier := operationHookVerifier
	operationHookVerifier = func(string, string) bool { return false }
	defer func() { operationHookVerifier = originalVerifier }()
	originalDeliver := operationDeliver
	var delivered []notify.Event
	operationDeliver = func(_ string, events []notify.Event) []error {
		delivered = append(delivered, events...)
		return nil
	}
	defer func() { operationDeliver = originalDeliver }()

	// This attempt already has observed Hook execution; a project-level
	// verifier cannot downgrade it to unknown. Let its own signal become stale
	// before exercising source-timed recovery and restart delivery deduplication.
	firstAt := base.Add(runtimeobs.StaleWarnDuration() + time.Minute)
	first, err := scanOperationProject(project, firstAt)
	if err != nil {
		t.Fatalf("initial scan failed: %v", err)
	}
	var recoveredID string
	for _, incident := range first.Incidents {
		if incident.AttemptID == initialHook.AttemptID && incident.Kind == "no_signal" && incident.AssignmentID == assignment.AssignmentID && incident.RecoveredAt == "" {
			recoveredID = incident.ID
			break
		}
	}
	if recoveredID == "" {
		t.Fatalf("exact-attempt warning not recorded: %+v", first.Incidents)
	}
	deliverOperationIncidents(project, first)
	if len(delivered) != 0 {
		t.Fatal("diagnostic silence warning was externally delivered without a human cause")
	}
	initialDeliveryCount := len(delivered)

	hookAt := firstAt.Add(time.Second)
	if err := runtimeobs.AppendExecutionEvent(project, runtimeobs.ExecutionEvent{
		EventKind: "state", ObservedAt: hookAt.Format(time.RFC3339Nano), AttemptID: initialHook.AttemptID,
		Provider: "codex", RuntimeAgentID: "recovery-worker", State: runtimeobs.StateRunning,
		EvidenceSource: runtimeobs.EvidenceHook, ObservationQuality: runtimeobs.QualityObserved,
	}); err != nil {
		t.Fatal(err)
	}
	operationHookVerifier = func(string, string) bool { return true }
	for i := 0; i < 2; i++ {
		journal, err := scanOperationProject(project, hookAt.Add(time.Duration(i+2)*time.Second))
		if err != nil || len(journal.Incidents) != len(first.Incidents) {
			t.Fatalf("recovery scan %d changed incident history: %+v %v", i, journal.Incidents, err)
		}
		foundRecovered := false
		for _, incident := range journal.Incidents {
			if incident.ID == recoveredID && incident.RecoveredAt == hookAt.Format(time.RFC3339Nano) {
				foundRecovered = true
			}
		}
		if !foundRecovered {
			t.Fatalf("recovery scan %d lost source-timed incident %s: %+v", i, recoveredID, journal.Incidents)
		}
		deliverOperationIncidents(project, journal)
		if len(delivered) != initialDeliveryCount {
			t.Fatalf("recovery scan %d redelivered a resolved warning: %d events", i, len(delivered))
		}
	}
}

func TestOperationWebProcessContinuesAfterBrowserClose(t *testing.T) {
	if os.Getenv("TASK_MECCA_OPERATION_HELPER") == "1" {
		port, err := strconv.Atoi(os.Getenv("TASK_MECCA_OPERATION_PORT"))
		if err != nil {
			t.Fatal(err)
		}
		if err := Run(Config{Project: os.Getenv("TASK_MECCA_OPERATION_PROJECT"), Host: "127.0.0.1", Port: port,
			OpenBrowser: false, Version: "test", InstanceID: "ops-e2e", ControlToken: "ops-e2e-token"}); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	project := testOperationProject(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err := maintenance.RegisterProject(project); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestOperationWebProcessContinuesAfterBrowserClose$")
	cmd.Env = append(os.Environ(), "TASK_MECCA_OPERATION_HELPER=1", "TASK_MECCA_OPERATION_PROJECT="+project,
		"TASK_MECCA_OPERATION_PORT="+strconv.Itoa(port))
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	url := fmt.Sprintf("http://127.0.0.1:%d/api/operations", port)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		response, getErr := http.Get(url)
		if getErr == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("Web did not start: %v\n%s", err, output.String())
	}
	response.Body.Close() // Browser disconnects before the incident is created.
	path := filepath.Join(project, "_task_mecca", "data", "backlog", "000005.A-5.assigned.doing.md")
	if err := os.WriteFile(path, []byte("# A-5 Assigned\n- Agent: /root/controller/worker\n- 변경범위: -\n- 선행: -\n- 연관: -\n"), 0644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(operationScanInterval + 8*time.Second)
	var incident operationIncident
	for time.Now().Before(deadline) {
		journal, readErr := readOperationJournal(project)
		if readErr == nil && len(journal.Incidents) > 0 {
			incident = journal.Incidents[0]
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if incident.ID == "" || incident.Kind != "runtime_unknown" {
		t.Fatalf("server stopped monitoring after browser disconnect: %+v\n%s", incident, output.String())
	}
	response, err = http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	var api struct {
		Active   []operationIncident `json:"active"`
		Projects []map[string]any    `json:"projects"`
	}
	decodeErr := json.NewDecoder(response.Body).Decode(&api)
	response.Body.Close()
	if decodeErr != nil || len(api.Active) != 1 || api.Active[0].ID != incident.ID || len(api.Projects) != 1 || api.Projects[0]["last_scan_at"] == "" {
		t.Fatalf("Web did not expose incident and scan scope: %+v, error=%v", api, decodeErr)
	}
	// Browser-independent monitoring must preserve this unverified source in
	// the API, but may not consume it as an external notification. Real typed
	// human actions and retries are covered by the offline current-evidence
	// consumer fixtures; this process/control test runs only in remote CI.
	deliveryDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deliveryDeadline) {
		records, deliveryErr := notify.DeliveryRecords(project, "", incident.ID)
		if deliveryErr != nil || len(records) != 0 {
			t.Fatalf("unverified diagnostic entered delivery ledger: %v %+v", deliveryErr, records)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stopRequest, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/admin/stop", port), nil)
	if err != nil {
		t.Fatal(err)
	}
	stopRequest.Header.Set("X-Task-Mecca-Control", "ops-e2e-token")
	stopResponse, err := http.DefaultClient.Do(stopRequest)
	if err != nil {
		t.Fatalf("stop Web: %v\n%s", err, output.String())
	}
	stopResponse.Body.Close()
	if stopResponse.StatusCode != http.StatusOK {
		t.Fatalf("stop Web HTTP %d", stopResponse.StatusCode)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Web process exit: %v\n%s", err, output.String())
	}
	// Restart must preserve the incident and identify the offline interval as
	// a monitoring gap, never as a fabricated session termination time.
	journal, err := readOperationJournal(project)
	if err != nil {
		t.Fatal(err)
	}
	journal.LastScanAt = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano)
	if err := writeOperationJournal(project, journal); err != nil {
		t.Fatal(err)
	}
	second := exec.Command(os.Args[0], "-test.run=^TestOperationWebProcessContinuesAfterBrowserClose$")
	second.Env = cmd.Env
	var secondOutput bytes.Buffer
	second.Stdout, second.Stderr = &secondOutput, &secondOutput
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if second.ProcessState == nil {
			_ = second.Process.Kill()
			_ = second.Wait()
		}
	}()
	deadline = time.Now().Add(5 * time.Second)
	gapFound := false
	for time.Now().Before(deadline) {
		reloaded, readErr := readOperationJournal(project)
		if readErr == nil {
			for _, item := range reloaded.Incidents {
				if item.Kind == "monitor_gap" && item.EndedAt == "" && item.RecoveredAt != "" {
					gapFound = true
				}
			}
			if gapFound && reloaded.Incidents[0].ID == incident.ID {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !gapFound {
		t.Fatalf("restart did not retain episode and record gap: %s", secondOutput.String())
	}
	stopRequest, err = http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/admin/stop", port), nil)
	if err != nil {
		t.Fatal(err)
	}
	stopRequest.Header.Set("X-Task-Mecca-Control", "ops-e2e-token")
	stopResponse, err = http.DefaultClient.Do(stopRequest)
	if err != nil {
		t.Fatalf("stop restarted Web: %v", err)
	}
	stopResponse.Body.Close()
	if stopResponse.StatusCode != http.StatusOK {
		t.Fatalf("stop restarted Web HTTP %d", stopResponse.StatusCode)
	}
	if err := second.Wait(); err != nil {
		t.Fatalf("restarted Web exit: %v\n%s", err, secondOutput.String())
	}
}

func TestOperationMonitorDefaultT3ActivityUsesSelectedProjects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	active, paused := testOperationProject(t), testOperationProject(t)
	for _, project := range []string{active, paused} {
		if err := maintenance.RegisterProject(project); err != nil {
			t.Fatal(err)
		}
	}
	if err := maintenance.SetProjectMonitoring(paused, false); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	activated := now.Add(-operationScanInterval)
	var calls []string
	failed := collectT3ProjectActivity(stdcontext.Background(), paused, activated, now, func(ctx stdcontext.Context, project string, since, cutoff time.Time) error {
		if _, ok := ctx.Deadline(); !ok || !since.Equal(activated) || !cutoff.Equal(now) {
			t.Fatal("unexpected monitor context or cutoff")
		}
		calls = append(calls, project)
		return nil
	})
	if len(failed) != 0 || len(calls) != 1 || calls[0] != active {
		t.Fatalf("only the active project should be measured: calls=%v errors=%v", calls, failed)
	}
}
