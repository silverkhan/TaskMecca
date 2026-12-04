package runtimeobs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/handoffjournal"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
)

func TestT3ActivityCollectorUsesExactProviderTurnAndReviewerPolicy(t *testing.T) {
	store, sql := t3Fixture(t)
	t.Setenv("HOME", filepath.Dir(filepath.Dir(store.dir)))
	project := t.TempDir()
	task := "A-112"
	path := "/root/controller/snorlax"
	now := time.Now().UTC().Truncate(time.Second).Add(-5 * time.Second)
	at := func(s int) time.Time { return now.Add(time.Duration(s) * time.Second) }
	stamp := func(s int) string { return at(s).Format(time.RFC3339Nano) }
	sql(`ALTER TABLE orchestration_v2_projection_threads ADD COLUMN project_id TEXT;
 UPDATE orchestration_v2_projection_threads SET project_id='project';
 CREATE TABLE projection_projects(project_id TEXT,workspace_root TEXT,deleted_at TEXT,archived_at TEXT);
 INSERT INTO projection_projects VALUES('project',` + sqlLiteral(project) + `,NULL,NULL);
 CREATE TABLE orchestration_v2_projection_provider_turns(provider_turn_id TEXT, thread_id TEXT,provider_thread_id TEXT,run_attempt_id TEXT,started_at TEXT,completed_at TEXT);
 INSERT INTO orchestration_v2_projection_provider_turns VALUES('provider-turn','thread','provider-thread','native-attempt-1',` + sqlLiteral(stamp(-5)) + `,NULL);
 INSERT INTO orchestration_v2_projection_provider_turns VALUES('foreign-turn','thread','provider-thread','retry',` + sqlLiteral(stamp(-5)) + `,NULL);
 CREATE TABLE orchestration_v2_projection_turn_items(run_id TEXT,thread_id TEXT,provider_thread_id TEXT,provider_turn_id TEXT,ordinal INTEGER,type TEXT,status TEXT,payload_json TEXT);
 UPDATE orchestration_v2_projection_run_attempts SET payload_json=json_set(payload_json,'$.startedAt',` + sqlLiteral(stamp(-5)) + `,'$.startedModes.runtimeMode','full-access');`)
	insert := func(id, turn, command string, start, end int) {
		sql(`INSERT INTO orchestration_v2_projection_turn_items VALUES('run-1','thread','provider-thread',` + sqlLiteral(turn) +
			`,1,'command_execution','completed',json_object('startedAt',` + sqlLiteral(stamp(start)) + `,'completedAt',` + sqlLiteral(stamp(end)) +
			`,'exitCode',0,'input',` + sqlLiteral(command) + `,'nativeItemRef',json_object('driver','codex','strength','strong','nativeId',` + sqlLiteral(id) + `)));`)
	}
	insert("eligible", "provider-turn", "git status --short reviewer-private-argument && rg -n identity app.js | head -5", -2, -1)
	insert("foreign", "foreign-turn", "git status", -2, -1)
	insert("old", "provider-turn", "git status", -5, -4)
	insert("prebinding", "provider-turn", "git status", -4, -2)
	insert("preactivation", "provider-turn", "git status", -3, -2)
	insert("wait", "provider-turn", "git status && sleep 2", -2, -1)
	insert("duplicated", "provider-turn", "git status", -2, -1)
	insert("duplicated", "provider-turn", "git status", -2, -1)
	const assignment = "assignment-606fcc9ef4e929f22a1e80dd74d026be"
	const native = "native-session"
	selector := T3Selector{ThreadID: "thread", SessionID: native, RuntimeAgentID: native}
	bind := func(root string) (Attempt, T3Receipt) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, "_task_mecca", "data", "backlog"), 0700); err != nil {
			t.Fatal(err)
		}
		// The A-112 reviewer used a worker-shaped path, title and owner role.
		raw := "# A-112 fixture\n\n## 요건 정의서\n\n" + rolepolicy.Fence + `{"schema_version":1,"implementation_owner":{"role":"worker","agent_path":"/root/controller/pairi","native_id":"author"},"review_owner":{"role":"worker","agent_path":"/root/controller/snorlax","native_id":"native-session"}}` + "\n```\n\n## 실행 정보\n"
		if err := os.WriteFile(filepath.Join(root, "_task_mecca", "data", "backlog", "000112.A-112.fixture.todo.md"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		observed, receipt, err := ObserveT3Execution(root, selector, at(-4))
		if err != nil || receipt.CanonicalProject != "" {
			t.Fatalf("ordinary receipt must omit the project: %+v %v", receipt, err)
		}
		if _, err := RecordAssignment(root, assignment, task, path, at(-4)); err != nil {
			t.Fatal(err)
		}
		bound, err := BindRuntimeAgentForAssignment(root, assignment, native, "", at(-3))
		if err != nil || bound.AttemptID != observed.AttemptID || bound.NativeReceipt == nil || *bound.NativeReceipt != receipt {
			t.Fatalf("normal observe and bind must preserve the receipt: %+v %v", bound, err)
		}
		return bound, receipt
	}
	bound, r := bind(project)
	attempt := bound.AttemptID
	wrong := t.TempDir()
	bind(wrong)
	if err := CollectT3Activity(context.Background(), wrong, at(-3).Add(500*time.Millisecond), now); err != nil {
		t.Fatal(err)
	}
	wrongRows, err := ReadOperationBoundaries(wrong)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range wrongRows {
		if row.Source == T3ActivitySource {
			t.Fatal("project-less receipt admitted outside the T3 thread's project")
		}
	}
	mismatched := r
	mismatched.CanonicalProject = wrong
	if mirror, err := store.readActivityItems(project, mismatched, at(-4)); err == nil || len(mirror) != 0 {
		t.Fatalf("contradictory carried project admitted: %d items, %v", len(mirror), err)
	}
	counted := func(rows []OperationBoundary, err error) ([]OperationBoundary, error) {
		return slices.DeleteFunc(rows, func(row OperationBoundary) bool { return row.Source != T3ActivitySource }), err
	}
	// Collect twice to exercise persisted ACK deduplication.
	if err := CollectT3Activity(context.Background(), project, at(-3).Add(500*time.Millisecond), now); err != nil {
		t.Fatal(err)
	}
	if err := CollectT3Activity(context.Background(), project, at(-3).Add(500*time.Millisecond), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	rows, err := counted(ReadOperationBoundaries(project))
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected only the exact eligible pair: %+v, %v", rows, err)
	}
	for _, row := range rows {
		if row.Role != "reviewer" || row.AssignmentID != assignment || row.AttemptID != attempt ||
			row.NativeItemID != "eligible" || row.ActorPath != path || !row.ObservedAt.After(*row.SourceAt) ||
			strings.Contains(row.Explanation+row.Evidence, "reviewer-private-argument") {
			t.Fatalf("wrong attribution, source timing or redaction: %+v", row)
		}
	}
	receipts, err := ReadCollectionReceipts(project)
	if err != nil {
		t.Fatal(err)
	}
	var acknowledged int
	for _, receipt := range receipts {
		if receipt.Status == "ack" && receipt.Boundary != nil && receipt.Boundary.Source == T3ActivitySource {
			acknowledged++
		}
	}
	if acknowledged != 2 {
		t.Fatalf("durable acknowledgments: %d, want 2", acknowledged)
	}
	// Simulate a process stopping with a durable provider START and no END.
	// A new monitor can recover it, but may not collect another preactivation pair.
	insert("recover", "provider-turn", "git status", -2, -1)
	insert("pre-restart", "provider-turn", "git status", -2, -1)
	a := Attempt{AttemptID: attempt, AgentPath: path, NativeReceipt: &r}
	item := t3ActivityItem{ID: "recover", Kind: "command_execution", Status: "completed", Command: "git status",
		Started: stamp(-2), Completed: stamp(-1)}
	actor := t3ActivityActor{Role: "reviewer", Assignment: assignment, From: at(-3)}
	start, _, ok := t3ActivityPair(a, actor, task, item, now)
	if !ok {
		t.Fatal("fixture provider pair invalid")
	}
	if _, _, err := AppendOperationBoundary(project, start, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := CollectT3Activity(context.Background(), project, now, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	rows, err = counted(ReadOperationBoundaries(project))
	if err != nil || len(rows) != 4 || rows[3].NativeItemID != "recover" || rows[3].Kind != "end" {
		t.Fatalf("restart must recover only original durable intent: rows=%+v, err=%v", rows, err)
	}
}

func TestT3ActivityActorRejectsOtherAssignmentsAndClaims(t *testing.T) {
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	stamp := at.Format(time.RFC3339Nano)
	const task = "A-112"
	reviewer := rolepolicy.Owner{Role: "worker", AgentPath: "/root/controller/snorlax", NativeID: "review-native"}
	worker := rolepolicy.Owner{Role: "worker", AgentPath: "/root/controller/pairi", NativeID: "worker-native"}
	controller := rolepolicy.Owner{Role: "controller", AgentPath: "/root/controller", NativeID: "controller-native"}
	sub := rolepolicy.Owner{Role: "sub_controller", AgentPath: "/root/controller/sub-review", NativeID: "sub-native"}
	policy := &rolepolicy.Policy{Reviewer: reviewer, Implementation: worker, Operational: controller}
	for _, tc := range []struct {
		role  string
		owner rolepolicy.Owner
		claim bool
	}{
		{"reviewer", reviewer, false}, {"worker", worker, false},
		{"registrar", rolepolicy.Owner{AgentPath: "/root/registrar", NativeID: "registrar-native"}, false},
		{"controller", controller, true}, {"sub_controller", sub, true},
	} {
		t.Run(tc.role, func(t *testing.T) {
			p := *policy
			if tc.role == "sub_controller" {
				p.Operational = sub
			}
			a := Attempt{AttemptID: "attempt", TaskID: task, AgentPath: tc.owner.AgentPath, RuntimeAgentID: tc.owner.NativeID,
				BindingAt: stamp, BindingState: BindingBound, BindingEvidence: map[string]string{"assignment_id": "assignment"}}
			assignment := Assignment{AssignmentID: "assignment", AgentPath: tc.owner.AgentPath, TaskID: task, AssignedAt: stamp}
			claim := handoffjournal.Handoff{
				HandoffID: "claim", TaskID: task, ClaimedBy: tc.owner.AgentPath, ClaimedAt: stamp, ClaimedAttemptID: a.AttemptID,
				Target: handoffjournal.Target{AgentPath: tc.owner.AgentPath, RuntimeAgentID: tc.owner.NativeID, AttemptID: a.AttemptID},
			}
			claims := map[string]handoffjournal.Handoff{}
			if tc.claim {
				claims["claim"] = claim
			}
			got, ok := resolveT3ActivityActor(a, task, &p, []Assignment{assignment}, claims)
			if !ok || got.Role != tc.role || (got.Claim != "") != tc.claim {
				t.Fatalf("actor %+v, resolved %v", got, ok)
			}
			if _, ok := resolveT3ActivityActor(a, "A-113", &p, []Assignment{assignment}, claims); ok {
				t.Fatal("foreign task admitted")
			}
			if tc.claim {
				claim.ClaimedAttemptID = "previous-retry"
				claims["claim"] = claim
			} else {
				assignment.AgentPath = "/root/controller/other"
			}
			if _, ok := resolveT3ActivityActor(a, task, &p, []Assignment{assignment}, claims); ok {
				t.Fatal("foreign assignment or claim admitted")
			}
			if tc.role == "reviewer" {
				a.RuntimeAgentID = "worker-title-with-wrong-native"
				assignment.AgentPath = a.AgentPath
				if _, ok := resolveT3ActivityActor(a, task, &p, []Assignment{assignment}, nil); ok {
					t.Fatal("reviewer native mismatch fell back to worker role")
				}
			}
		})
	}
}
