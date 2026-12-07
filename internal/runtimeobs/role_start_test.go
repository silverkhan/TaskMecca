package runtimeobs

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
)

const b639T3 = "thread:delegated-task:command%3Amcp%3Aeef2e499-d425-4776-b1cc-5da583543e73%3Adelegate-task%3Aa65f3b07-2420-4814-a93d-27aec7600e62"
const b639Native = "01a1e2c1-7d76-7360-9fab-434be8de3265"

// Offline reproduction: the original guard fails before any host observation,
// for BOTH UUID-looking and opaque T3 IDs when passed the Controller role.
// It proves this source condition, not the unrecorded original executable version.
func TestA81B639OriginalFirstRejectionIsRoleNotUUID(t *testing.T) {
	for _, id := range []string{b639T3, "6b16c2e6-9c34-49ae-99a8-5b610343403c"} {
		in := WorkerStart{"/Users/hanati/projects/empfund", "/Users/hanati/.t3/worktrees/empfund/t3-ca90345a-1e83532959ea792b", "B-639", "assignment-bcd3c8d10faf1d2b6c64123933bed5aa", "/root/controller", T3Selector{ThreadID: id, SessionID: b639Native, RuntimeAgentID: b639Native}}
		called := false
		got, err := observeWorkerStart(in, time.Now(), func(string, T3Selector, time.Time) (Attempt, T3Receipt, error) {
			called = true
			return Attempt{}, T3Receipt{}, nil
		})
		want := "exact canonical project, source worktree, task, assignment, worker path and distinct native/T3 identities required"
		if err == nil || err.Error() != want || got.Stage != "identity" || called {
			t.Fatalf("original rejection changed: %+v %v called=%v", got, err, called)
		}
	}
}

func roleFixture(t *testing.T, role string) (RoleStart, t3Store, func(string), time.Time) {
	t.Helper()
	store, sql := t3Fixture(t)
	p := t.TempDir()
	if b, e := exec.Command("git", "init", "--quiet", p).CombinedOutput(); e != nil {
		t.Fatalf("temp repository: %s %v", b, e)
	}
	path := "/root/controller"
	if role == "worker" {
		path += "/naong"
	}
	now := time.Date(2026, 11, 12, 1, 10, 0, 0, time.UTC)
	if _, e := RecordAssignment(p, "assignment", "A-81", path, now); e != nil {
		t.Fatal(e)
	}
	// Deliberately synthetic projection, exclusively under t.TempDir().
	sql(`ALTER TABLE orchestration_v2_projection_threads ADD COLUMN project_id TEXT;
ALTER TABLE orchestration_v2_projection_threads ADD COLUMN payload_json TEXT;
CREATE TABLE projection_projects(project_id TEXT,workspace_root TEXT,deleted_at TEXT,archived_at TEXT);
INSERT INTO projection_projects VALUES('project',` + sqlLiteral(p) + `,NULL,NULL);
UPDATE orchestration_v2_projection_threads SET thread_id=` + sqlLiteral(b639T3) + `,project_id='project',payload_json=json_object('lineage',json_object('parentThreadId','parent','relationshipToParent','subagent'),'worktreePath',` + sqlLiteral(p) + `);
INSERT INTO orchestration_v2_projection_threads VALUES('parent',NULL,NULL,'project','{}');
UPDATE orchestration_v2_projection_runs SET thread_id=` + sqlLiteral(b639T3) + `;
UPDATE orchestration_v2_projection_provider_threads SET thread_id=` + sqlLiteral(b639T3) + `;
UPDATE orchestration_v2_projection_run_attempts SET thread_id=` + sqlLiteral(b639T3) + `,payload_json=json_object('nativeThreadId',` + sqlLiteral(b639Native) + `,'startedAt','2026-11-12T01:00:00Z');`)
	return RoleStart{p, p, "A-81", "assignment", role, path, "parent", T3Selector{ThreadID: b639T3, SessionID: b639Native, RuntimeAgentID: b639Native}}, store, sql, now
}

func TestA81FormalRoleCollectionOpaqueBindingAndRetry(t *testing.T) {
	for _, role := range []string{"controller", "worker"} {
		t.Run(role, func(t *testing.T) {
			in, store, _, now := roleFixture(t, role)
			observe := func(p string, s T3Selector, n time.Time) (Attempt, T3Receipt, error) {
				return observeT3Execution(p, s, n, store.read)
			}
			got, err := observeRoleCollection(in, now, store.verifyRoleScope, observe)
			if err != nil || got.Status != "bound" || got.Attempt.TaskID != "A-81" || got.Attempt.AgentPath != in.AgentPath || got.Attempt.BindingEvidence["assignment_id"] != in.AssignmentID {
				t.Fatalf("%+v %v", got, err)
			}
			for i := 1; i <= 2; i++ {
				retry, e := observeRoleCollection(in, now.Add(time.Duration(i)*time.Second), store.verifyRoleScope, observe)
				if e != nil || retry.Attempt.AttemptID != got.Attempt.AttemptID {
					t.Fatalf("retry %+v %v", retry, e)
				}
			}
			ledger, e := BuildLedger(in.CanonicalProject, 20, now.Add(2*time.Second))
			if e != nil || len(ledger.Attempts) != 1 {
				t.Fatalf("duplicate attempt %+v %v", ledger, e)
			}
			// Runtime binding never injects Hook events or Activity.
			if _, e = os.Stat(filepath.Join(in.CanonicalProject, "_task_mecca", "data", "activity")); !os.IsNotExist(e) {
				t.Fatal("collection wrote Activity")
			}
		})
	}
}

func TestA81FormalCollectionFailsClosedWithoutRuntimeWrite(t *testing.T) {
	for _, tc := range []struct {
		name, stage string
		change      func(*RoleStart, func(string))
	}{
		{"role", "role", func(i *RoleStart, _ func(string)) { i.Role = "worker" }},
		{"subcontroller", "role", func(i *RoleStart, _ func(string)) { i.AgentPath = "/root/controller/sub-other" }},
		{"nativeAsThread", "identity", func(i *RoleStart, _ func(string)) { i.Selector.ThreadID = b639Native }},
		{"threadAsNative", "identity", func(i *RoleStart, _ func(string)) { i.Selector.SessionID = b639T3; i.Selector.RuntimeAgentID = b639T3 }},
		{"wrapper", "identity", func(i *RoleStart, _ func(string)) {
			i.Selector.ThreadID = "thread:provider:codex:native-thread:" + b639Native
		}},
		{"wrongParent", "scope", func(i *RoleStart, _ func(string)) { i.ParentThreadID = "other" }},
		{"foreignParent", "scope", func(_ *RoleStart, q func(string)) {
			q("UPDATE orchestration_v2_projection_threads SET project_id='other' WHERE thread_id='parent';")
		}},
		{"foreignProject", "scope", func(_ *RoleStart, q func(string)) { q("UPDATE projection_projects SET workspace_root='/unavailable';") }},
		{"canonicalAsWrongSource", "scope", func(i *RoleStart, _ func(string)) { i.SourceWorktree = t.TempDir() }},
		{"wrongNative", "observation", func(i *RoleStart, _ func(string)) {
			i.Selector.SessionID = "other"
			i.Selector.RuntimeAgentID = "other"
		}},
		{"oldRun", "observation", func(i *RoleStart, _ func(string)) { i.Selector.RunID = "old" }},
		{"assignment", "assignment", func(i *RoleStart, _ func(string)) { i.AssignmentID = "missing" }},
		{"task", "assignment", func(i *RoleStart, _ func(string)) { i.TaskID = "B-639" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, store, sql, now := roleFixture(t, "controller")
			tc.change(&in, sql)
			got, e := observeRoleCollection(in, now, store.verifyRoleScope, func(p string, s T3Selector, n time.Time) (Attempt, T3Receipt, error) {
				return observeT3Execution(p, s, n, store.read)
			})
			if e == nil || got.Stage != tc.stage {
				t.Fatalf("%+v %v", got, e)
			}
			ledger, e := BuildLedger(in.CanonicalProject, 20, now)
			if e != nil || len(ledger.Attempts) != 0 {
				t.Fatalf("rejected identity wrote runtime %+v %v", ledger, e)
			}
		})
	}
}

func TestA81FormalScopeRepositoryAndBridgeLimits(t *testing.T) {
	in, store, sql, _ := roleFixture(t, "controller")
	other := t.TempDir()
	if b, e := exec.Command("git", "init", "--quiet", other).CombinedOutput(); e != nil {
		t.Fatalf("%s %v", b, e)
	}
	in.SourceWorktree = other
	sql(`UPDATE orchestration_v2_projection_threads SET payload_json=json_set(payload_json,'$.worktreePath',` + sqlLiteral(other) + `) WHERE thread_id=` + sqlLiteral(b639T3) + `;`)
	if e := store.verifyRoleScope(in); e == nil || !strings.Contains(e.Error(), "source_repository_mismatch") {
		t.Fatalf("foreign repository accepted %v", e)
	}
	sql("DROP TABLE projection_projects;")
	if e := store.verifyRoleScope(in); e == nil || !strings.Contains(e.Error(), "host_scope_unavailable") {
		t.Fatalf("unsupported bridge accepted %v", e)
	}
}

func TestA81FormalCollectionPartialObservationAndDelayedRetry(t *testing.T) {
	in, store, _, now := roleFixture(t, "controller")
	calls := 0
	scope := func(i RoleStart) error {
		calls++
		if calls == 3 {
			return errors.New("host scope changed")
		}
		return store.verifyRoleScope(i)
	}
	observe := func(p string, s T3Selector, n time.Time) (Attempt, T3Receipt, error) {
		return observeT3Execution(p, s, n, store.read)
	}
	got, e := observeRoleCollection(in, now, scope, observe)
	if e == nil || got.Stage != "observation" || got.Attempt.AttemptID == "" || got.Attempt.BindingState == BindingBound {
		t.Fatalf("partial observation hidden %+v %v", got, e)
	}
	retry, e := observeRoleCollection(in, now.Add(time.Minute), store.verifyRoleScope, observe)
	if e != nil || retry.Attempt.AttemptID != got.Attempt.AttemptID || retry.Status != "bound" {
		t.Fatalf("delayed retry %+v %v", retry, e)
	}
}

func TestA81FormalWorkerRetainsImplementationPolicyWorkspaceGate(t *testing.T) {
	in, store, _, now := roleFixture(t, "worker")
	policy := rolepolicy.Policy{SchemaVersion: 1, Implementation: rolepolicy.Owner{Role: "worker", AgentPath: in.AgentPath, NativeID: b639Native}, Operational: rolepolicy.Owner{Role: "controller", AgentPath: "/root/controller"}, Workspace: t.TempDir(), Method: "worker", Scope: []string{"internal"}}
	dir := filepath.Join(in.CanonicalProject, "_task_mecca", "data", "backlog")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	write := func() {
		t.Helper()
		b, _ := json.Marshal(policy)
		if e := os.WriteFile(filepath.Join(dir, "000081.A-81.fixture.todo.md"), []byte("# A-81 Fixture\n\n## 요건 정의서\n"+rolepolicy.Fence+string(b)+"\n```\n\n## 실행 정보\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write()
	observe := func(p string, s T3Selector, n time.Time) (Attempt, T3Receipt, error) {
		return observeT3Execution(p, s, n, store.read)
	}
	got, e := observeRoleCollection(in, now, store.verifyRoleScope, observe)
	if e == nil || got.Stage != "binding" || !strings.Contains(e.Error(), "role_policy_hold") || got.Attempt.BindingState == BindingBound {
		t.Fatalf("Worker policy bypassed %+v %v", got, e)
	}
	policy.Workspace = in.SourceWorktree
	write()
	retry, e := observeRoleCollection(in, now.Add(time.Second), store.verifyRoleScope, observe)
	if e != nil || retry.Status != "bound" || retry.Attempt.AttemptID != got.Attempt.AttemptID {
		t.Fatalf("policy retry %+v %v", retry, e)
	}
}

func TestA117WorkerShapedReviewerReachesExactHostScope(t *testing.T) {
	in, _, _, now := roleFixture(t, "worker")
	in.Role = "reviewer"
	hostDenied := errors.New("host scope rejected")
	called := false
	result, err := observeRoleCollection(in, now, func(got RoleStart) error {
		called = true
		if got.Role != "reviewer" || got.AgentPath != in.AgentPath {
			t.Fatalf("Reviewer identity changed: %+v", got)
		}
		return hostDenied
	}, func(string, T3Selector, time.Time) (Attempt, T3Receipt, error) {
		t.Fatal("observed a Reviewer after exact host scope was denied")
		return Attempt{}, T3Receipt{}, nil
	})
	if !called || result.Stage != "scope" || err == nil || err.Error() != hostDenied.Error() {
		t.Fatalf("result=%+v err=%v called=%t", result, err, called)
	}
}

func TestA117FormalReviewerUsesPolicyBeforeBinding(t *testing.T) {
	for _, path := range []string{"/root/controller/raichyu", "/root/controller/reviewer/raichyu"} {
		t.Run(path, func(t *testing.T) {
			in, store, _, now := roleFixture(t, "worker")
			in.Role = "reviewer"
			in.AgentPath = path
			in.AssignmentID = "review-assignment"
			project := in.CanonicalProject
			if _, err := RecordAssignment(project, in.AssignmentID, in.TaskID, path, now); err != nil {
				t.Fatal(err)
			}
			const implementer = "implementation-native"
			implPath := "/root/controller/pairi"
			if err := AppendExecutionEvent(project, ExecutionEvent{
				EventKind: "state", AttemptID: "implementation", Provider: "codex",
				SessionID: implementer, RuntimeAgentID: implementer, State: StateCompleted, Terminal: true,
				ObservedAt: now.Add(-time.Minute).Format(time.RFC3339Nano), EvidenceSource: EvidenceHook, ObservationQuality: QualityObserved,
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := BindAttempt(project, "implementation", in.TaskID, implPath, "explicit", "", nil, now); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(project, "product.go"), []byte("package fixture\n"), 0600); err != nil {
				t.Fatal(err)
			}
			policy := rolepolicy.Policy{
				SchemaVersion: 1, Method: "worker", Workspace: project, Scope: []string{"product.go"},
				Operational:    rolepolicy.Owner{Role: "controller", AgentPath: "/root/controller"},
				Implementation: rolepolicy.Owner{Role: "worker", AgentPath: implPath, NativeID: implementer},
				Reviewer:       rolepolicy.Owner{Role: rolepolicy.Role(path), AgentPath: path, NativeID: "wrong-native"},
			}
			dir := filepath.Join(project, "_task_mecca", "data", "backlog")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			writePolicy := func() {
				t.Helper()
				raw, err := json.Marshal(policy)
				if err != nil {
					t.Fatal(err)
				}
				md := "# A-81 Fixture\n\n## 요건 정의서\n" + rolepolicy.Fence + string(raw) + "\n```\n\n## 실행 정보\n"
				if err := os.WriteFile(filepath.Join(dir, "000081.A-81.fixture.todo.md"), []byte(md), 0600); err != nil {
					t.Fatal(err)
				}
			}
			observe := func(p string, s T3Selector, n time.Time) (Attempt, T3Receipt, error) {
				return observeT3Execution(p, s, n, store.read)
			}
			writePolicy()
			rejected, err := observeRoleCollection(in, now, store.verifyRoleScope, observe)
			if err == nil || rejected.Stage != "binding" || rejected.Attempt.BindingState == BindingBound {
				t.Fatalf("wrong reviewer passed: %+v err=%v", rejected, err)
			}
			policy.Reviewer.NativeID = in.Selector.SessionID
			writePolicy()
			bound, err := observeRoleCollection(in, now.Add(time.Second), store.verifyRoleScope, observe)
			if err != nil || bound.Status != "bound" || bound.Attempt.TaskID != in.TaskID || bound.Attempt.BindingEvidence["assignment_id"] != in.AssignmentID {
				t.Fatalf("exact reviewer not admitted: %+v err=%v", bound, err)
			}
			alternate := in
			alternate.AssignmentID = "alternate-review-assignment"
			otherAssignment, err := RecordAssignment(project, alternate.AssignmentID, alternate.TaskID, path, now)
			if err != nil {
				t.Fatal(err)
			}
			if err := verifyReviewerAssignment(project, otherAssignment, rejected.Attempt); err == nil || !strings.Contains(err.Error(), "reviewer_assignment_ambiguous") {
				t.Fatalf("unbound same-path assignments not held: %v", err)
			}
			rejectedRetry, err := observeRoleCollection(alternate, now.Add(2*time.Second), store.verifyRoleScope, observe)
			if err == nil || rejectedRetry.Stage != "binding" || !strings.Contains(err.Error(), "reviewer_assignment_mismatch") {
				t.Fatalf("alternate assignment accepted: %+v err=%v", rejectedRetry, err)
			}
			retry, err := observeRoleCollection(in, now.Add(3*time.Second), store.verifyRoleScope, observe)
			if err != nil || retry.Attempt.AttemptID != bound.Attempt.AttemptID || retry.Attempt.BindingEvidence["assignment_id"] != in.AssignmentID {
				t.Fatalf("exact bound retry did not survive: %+v err=%v", retry, err)
			}
		})
	}
}

func TestA117AssignmentBindingDoesNotFollowReplacementEpisode(t *testing.T) {
	project := t.TempDir()
	now := time.Now().UTC()
	path := "/root/controller/naong"
	assignment, err := RecordAssignment(project, "review-assignment", "A-117", path, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []struct {
		attempt string
		state   CanonicalState
	}{
		{"observed-episode", StateCompleted},
		{"replacement-episode", StateRunning},
	} {
		if err := AppendExecutionEvent(project, ExecutionEvent{
			EventKind: "state", AttemptID: state.attempt, ObservedAt: now.Format(time.RFC3339Nano),
			Provider: "codex", SessionID: "review-native", RuntimeAgentID: "review-native",
			State: state.state, Terminal: state.state == StateCompleted,
			EvidenceSource: EvidenceHook, ObservationQuality: QualityObserved,
		}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = bindRuntimeAgent(project, "review-native", assignment.TaskID, path, "", assignment.AssignmentID, "observed-episode", now)
	if err == nil || !strings.Contains(err.Error(), "unique active attempt") {
		t.Fatalf("binding followed a replacement episode: %v", err)
	}
	ledger, err := BuildLedger(project, 0, now)
	if err != nil || len(ledger.Attempts) != 2 {
		t.Fatalf("unexpected ledger: %+v err=%v", ledger, err)
	}
	for _, a := range ledger.Attempts {
		if a.BindingState == BindingBound {
			t.Fatalf("assignment written despite rejected START: %+v", a)
		}
	}
}
