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
 CREATE TABLE orchestration_v2_projection_provider_turns(provider_turn_id TEXT, thread_id TEXT,provider_thread_id TEXT,run_attempt_id TEXT,started_at TEXT,completed_at TEXT,status TEXT);
 INSERT INTO orchestration_v2_projection_provider_turns VALUES('provider-turn','thread','provider-thread','native-attempt-1',` + sqlLiteral(stamp(-5)) + `,NULL,'running');
 INSERT INTO orchestration_v2_projection_provider_turns VALUES('foreign-turn','thread','provider-thread','retry',` + sqlLiteral(stamp(-5)) + `,NULL,'running');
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
		Started: stamp(-2), Completed: stamp(-1), TurnStarted: stamp(-5), TurnStatus: "running", AttemptStatus: "running"}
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

	// Both rounded-out-of-bounds items are present in the source query.
	// A stale running receipt deliberately leaves the terminal bounds to
	// the current authoritative T3 projection of the exact same episode.
	const delta = 100 * time.Microsecond
	firstAt, turnEnd := at(-2).Add(delta), at(-1)
	nativeEnd := turnEnd.Add(5 * delta)
	asSQL := func(value time.Time) string { return sqlLiteral(value.Format(time.RFC3339Nano)) }
	sql(`UPDATE orchestration_v2_projection_provider_turns SET started_at=` + asSQL(firstAt) +
		`,completed_at=` + asSQL(turnEnd) + `,status='completed' WHERE provider_turn_id='provider-turn';
	    INSERT INTO orchestration_v2_projection_provider_turns VALUES('wide-turn','thread','provider-thread','native-attempt-1',` +
		asSQL(firstAt) + `,` + asSQL(nativeEnd.Add(5*delta)) + `,'completed');
	    INSERT INTO orchestration_v2_projection_provider_turns VALUES('missing-end','thread','provider-thread','native-attempt-1',` +
		asSQL(firstAt) + `,NULL,'completed');
	    UPDATE orchestration_v2_projection_run_attempts SET status='completed',payload_json=json_set(payload_json,'$.completedAt',` +
		asSQL(nativeEnd) + `);`)
	cases := []struct {
		id, turn  string
		from, end time.Time
		want      bool
	}{
		{"early", "provider-turn", firstAt.Add(-delta), turnEnd, false},
		{"turn-equality", "provider-turn", firstAt, turnEnd, true},
		{"within-turn", "provider-turn", firstAt.Add(delta), turnEnd.Add(-delta), true},
		{"late-turn", "provider-turn", firstAt, turnEnd.Add(delta), false},
		{"attempt-equality", "wide-turn", firstAt, nativeEnd, true},
		{"late-attempt", "wide-turn", firstAt, nativeEnd.Add(delta), false},
		{"terminal-without-end", "missing-end", firstAt, turnEnd, false},
	}
	for _, tc := range cases {
		sql(`INSERT INTO orchestration_v2_projection_turn_items VALUES('run-1','thread','provider-thread',` + sqlLiteral(tc.turn) +
			`,2,'command_execution','completed',json_object('startedAt',` + asSQL(tc.from) + `,'completedAt',` + asSQL(tc.end) +
			`,'exitCode',0,'input','git status','nativeItemRef',json_object('driver','codex','strength','strong','nativeId',` + sqlLiteral(tc.id) + `)));`)
	}
	items, err := store.readActivityItems(project, r, at(-3))
	if err != nil {
		t.Fatal(err)
	}
	eligible := make(map[string]bool)
	for _, item := range items {
		_, _, eligible[item.ID] = t3ActivityPair(a, actor, task, item, now)
	}
	for _, tc := range cases {
		if got, present := eligible[tc.id]; !present || got != tc.want {
			t.Errorf("%s: item returned=%t eligible=%t, want eligible=%t", tc.id, present, got, tc.want)
		}
	}
	sql(`UPDATE orchestration_v2_projection_run_attempts SET payload_json=json_remove(payload_json,'$.completedAt');`)
	items, err = store.readActivityItems(project, r, at(-3))
	if err != nil || len(items) == 0 {
		t.Fatalf("missing terminal attempt bound must be exposed to exact eligibility: %d, %v", len(items), err)
	}
	for _, item := range items {
		if _, _, accepted := t3ActivityPair(a, actor, task, item, now); accepted {
			t.Fatalf("terminal attempt without exact source end admitted %s", item.ID)
		}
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
			got, ok := resolveT3ActivityActor(a, task, &p, []Assignment{assignment}, claims, at, at.Add(time.Second))
			if !ok || got.Role != tc.role || (got.Claim != "") != tc.claim {
				t.Fatalf("actor %+v, resolved %v", got, ok)
			}
			if _, ok := resolveT3ActivityActor(a, "A-113", &p, []Assignment{assignment}, claims, at, at.Add(time.Second)); ok {
				t.Fatal("foreign task admitted")
			}
			if tc.claim {
				claim.ClaimedAttemptID = "previous-retry"
				claims["claim"] = claim
			} else {
				assignment.AgentPath = "/root/controller/other"
			}
			if _, ok := resolveT3ActivityActor(a, task, &p, []Assignment{assignment}, claims, at, at.Add(time.Second)); ok {
				t.Fatal("foreign assignment or claim admitted")
			}
			if tc.role == "reviewer" {
				a.RuntimeAgentID = "worker-title-with-wrong-native"
				assignment.AgentPath = a.AgentPath
				if _, ok := resolveT3ActivityActor(a, task, &p, []Assignment{assignment}, nil, at, at.Add(time.Second)); ok {
					t.Fatal("reviewer native mismatch fell back to worker role")
				}
			}
		})
	}
}

func TestT3ForegroundDescriptionRecognizesOnlyPlainStockShellBodies(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
	}{
		{"observed Controller shape", "/bin/zsh -lc 'git status --short'", "Inspect Git source"},
		{"observed Worker shape", "/bin/zsh -lc 'node --test /private/tmp/redacted/smoke.test.cjs'", "Run JavaScript verification"},
		{"Go verification", "/bin/zsh -lc 'go test ./internal/runtimeobs -run TestT3Activity -count 1'", "Run Go verification"},
		{"raw command preserved", "git status --short", "Inspect Git source"},
		{"raw foreground pipeline preserved", "git status --short | head -5", "Run foreground shell commands"},
		{"unexpected flags", "/bin/zsh -ic 'git status --short'", ""},
		{"additional flags", "/bin/zsh -lc -x 'git status --short'", ""},
		{"nonstock shell", "/tmp/zsh -lc 'git status --short'", ""},
		{"path-qualified command", "/bin/zsh -lc '/tmp/git status --short'", ""},
		{"unquoted command", "/bin/zsh -lc git status --short", ""},
		{"double-quoted wrapper", `/bin/zsh -lc "git status --short"`, ""},
		{"mixed inner quotes", `/bin/zsh -lc 'node --test "case name.cjs"'`, ""},
		{"multiple wrapper arguments", "/bin/zsh -lc 'git status --short' 'extra'", ""},
		{"trailing whitespace outside wrapper", "/bin/zsh -lc 'git status --short' ", ""},
		{"truncated wrapper", "/bin/zsh -lc 'git status --short", ""},
		{"empty body", "/bin/zsh -lc ''", ""},
		{"unknown subcommand", "/bin/zsh -lc 'git push'", ""},
		{"redirect", "/bin/zsh -lc 'git status > output.txt'", ""},
		{"eval", "/bin/zsh -lc 'eval git status'", ""},
		{"substitution", "/bin/zsh -lc 'git status $(helper)'", ""},
		{"background", "/bin/zsh -lc 'git status &'", ""},
		{"second command", "/bin/zsh -lc 'git status; git status'", ""},
		{"wildcard", "/bin/zsh -lc 'node --test *.cjs'", ""},
		{"comment", "/bin/zsh -lc 'git status # comment'", ""},
		{"line break", "/bin/zsh -lc 'git status\ngit status'", ""},
		{"backslash", "/bin/zsh -lc 'node --test case\\ name.cjs'", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := t3ForegroundDescription(tc.input); got != tc.want {
				t.Fatalf("description %q, want %q", got, tc.want)
			}
		})
	}
}

func TestT3ActivityClaimsFollowToolInterval(t *testing.T) {
	base := time.Date(2026, 12, 4, 6, 27, 0, 0, time.UTC)
	at := func(s int) time.Time { return base.Add(time.Duration(s) * time.Second) }
	stamp := func(s int) string { return at(s).Format(time.RFC3339Nano) }
	const task = "B-1"
	const controller = "/root/controller"
	a := Attempt{AttemptID: "controller-attempt", RuntimeAgentID: "controller-native",
		AgentPath: controller, BindingAt: stamp(0), BindingState: BindingBound}
	policy := &rolepolicy.Policy{Operational: rolepolicy.Owner{AgentPath: controller, NativeID: a.RuntimeAgentID}}
	claim := func(id, task string, start, end int) handoffjournal.Handoff {
		h := handoffjournal.Handoff{HandoffID: id, TaskID: task, ClaimedAt: stamp(start), ClaimedBy: controller,
			ClaimedAttemptID: a.AttemptID, Target: handoffjournal.Target{
				AgentPath: a.AgentPath, AttemptID: a.AttemptID, RuntimeAgentID: a.RuntimeAgentID,
			}}
		if end > 0 {
			h.Applied, h.AppliedAt = true, stamp(end)
		}
		return h
	}
	first := claim("registration", task, 1, 35)
	second := claim("completion", task, 79, 0)
	for _, tc := range []struct {
		name     string
		from, to int
		claims   []handoffjournal.Handoff
		want     string
	}{
		{"first exact claim", 1, 8, []handoffjournal.Handoff{first, second}, first.HandoffID},
		{"end exactly at first application", 30, 35, []handoffjournal.Handoff{first, second}, first.HandoffID},
		{"between claims", 35, 79, []handoffjournal.Handoff{first, second}, ""},
		{"after second claim", 79, 80, []handoffjournal.Handoff{first, second}, second.HandoffID},
		{"crosses lifetimes", 34, 80, []handoffjournal.Handoff{first, second}, ""},
		{"overlap contained within tool span", 1, 34, []handoffjournal.Handoff{first, claim("overlap", task, 2, 3)}, ""},
		{"other task overlap", 79, 82, []handoffjournal.Handoff{first, second, claim("foreign", "B-2", 80, 83)}, ""},
		{"only other task", 79, 80, []handoffjournal.Handoff{claim("foreign", "B-2", 79, 0)}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := map[string]handoffjournal.Handoff{}
			for _, item := range tc.claims {
				claims[item.HandoffID] = item
			}
			got, ok := resolveT3ActivityActor(a, task, policy, nil, claims, at(tc.from), at(tc.to))
			if ok != (tc.want != "") || got.Claim != tc.want {
				t.Fatalf("claim = %q (%t), want %q", got.Claim, ok, tc.want)
			}
		})
	}

	for _, change := range []func(*handoffjournal.Handoff){
		func(h *handoffjournal.Handoff) { h.ClaimedAttemptID = "different-attempt" },
		func(h *handoffjournal.Handoff) { h.Target.RuntimeAgentID = "different-native" },
		func(h *handoffjournal.Handoff) { h.Target.AgentPath = "/root/controller/other" },
		func(h *handoffjournal.Handoff) { h.TransferCount = 1 },
		func(h *handoffjournal.Handoff) { h.AppliedAt = "missing precise evidence"; h.Applied = true },
	} {
		wrong := second
		change(&wrong)
		if got, ok := resolveT3ActivityActor(a, task, policy, nil, map[string]handoffjournal.Handoff{
			wrong.HandoffID: wrong,
		}, at(80), at(81)); ok {
			t.Fatalf("mismatched or transferred claim admitted: %+v", got)
		}
	}
}

func TestT3ActivityIndependentReviewerUsesExactTaskBinding(t *testing.T) {
	start := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	end := start.Add(time.Second)
	reviewer := rolepolicy.Owner{Role: "worker", AgentPath: "/root/controller/reviewer", NativeID: "review-native"}
	author := rolepolicy.Owner{Role: "worker", AgentPath: "/root/controller/author", NativeID: "author-native"}
	policy := &rolepolicy.Policy{Reviewer: reviewer, Implementation: author}
	attempt := Attempt{AttemptID: "review-attempt", TaskID: "A-116", AgentPath: reviewer.AgentPath,
		RuntimeAgentID: reviewer.NativeID, BindingAt: start.Format(time.RFC3339Nano), BindingState: BindingBound}
	assignment := Assignment{AssignmentID: "author-assignment", TaskID: attempt.TaskID, AgentPath: author.AgentPath,
		AssignedAt: attempt.BindingAt}
	actor, ok := resolveT3ActivityActor(attempt, attempt.TaskID, policy, []Assignment{assignment}, nil, start, end)
	if !ok || actor.Role != "reviewer" || actor.Assignment != "" || actor.Claim != T3ReviewPolicyReferencePrefix+attempt.AttemptID {
		t.Fatalf("expected exact assignmentless reviewer, got %+v, eligible %v", actor, ok)
	}
	attempt.BindingEvidence = map[string]string{"assignment_id": assignment.AssignmentID}
	if _, ok := resolveT3ActivityActor(attempt, attempt.TaskID, policy, []Assignment{assignment}, nil, start, end); ok {
		t.Fatal("reviewer borrowed the implementation assignment")
	}
	attempt.BindingEvidence = nil
	policy.Implementation.NativeID = reviewer.NativeID
	if _, ok := resolveT3ActivityActor(attempt, attempt.TaskID, policy, nil, nil, start, end); ok {
		t.Fatal("the implementing native session cannot provide independent reviewer proof")
	}
	policy.Implementation.NativeID = author.NativeID
	policy.Review = &rolepolicy.Review{AttemptID: "different-episode"}
	if _, ok := resolveT3ActivityActor(attempt, attempt.TaskID, policy, nil, nil, start, end); ok {
		t.Fatal("proof for another review attempt was accepted")
	}
}
