package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/handoff"
	"github.com/silverkhan/TaskMecca/internal/handoffjournal"
	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

// No caller timestamp, actor impersonation, native state JSON or automatic
// role/execution approval is accepted at this boundary.
func runRuntimeBoundaryCLI(args []string, out, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "runtime boundary record|list --project DIR --json")
		return 2
	}
	action := args[0]
	if action == "run" {
		return runManagedBoundary(args[1:], out, stderr)
	}
	f := flag.NewFlagSet("runtime boundary", flag.ContinueOnError)
	f.SetOutput(stderr)
	project := f.String("project", ".", "canonical project")
	collection := f.String("collection-project", "", "owned isolated collection destination")
	operation := f.String("operation", "", "stable registration request/operation ID")
	request := f.String("request-id", "", "exact originating request")
	key := f.String("key", "", "stable boundary key; retain on retry")
	kind := f.String("kind", "", "start|phase|wait|resume|end|task_link|handoff_request|handoff_delivery|handoff_claim|collection_failure")
	role := f.String("role", "", "observed controller|registrar|worker|reviewer")
	phase := f.String("phase", "", "actual current phase")
	thread := f.String("thread-id", "", "exact current T3 thread")
	native := f.String("session-id", "", "exact own native session")
	attempt := f.String("attempt", "", "exact observed runtime attempt")
	task := f.String("task", "", "list task filter")
	tasks := f.String("tasks", "", "comma-separated canonical task associations")
	measureTask := f.Bool("measure-task", false, "observe active work for one exactly bound task (START/END only)")
	recipientAttempt := f.String("recipient-attempt", "", "exact fixture handoff recipient attempt")
	deliveryMessage := f.String("delivery-message-id", "", "actual native message receipt on Controller delivery END")
	evidence := f.String("evidence", "", "actual boundary evidence")
	explanation := f.String("explanation", "", "one concrete sentence about the actual operation; original evidence stays separate")
	language := f.String("language", "", "explicit explanation language: ko|en")
	fallback := f.String("fallback-language", "", "explicit conversation fallback")
	related := f.String("related-id", "", "matching wait key or supported handoff ID")
	originalError := f.String("error", "", "original collection error; never replaces unknown with success")
	scope := f.String("wait-scope", "actor", "actor|task_next_stage")
	reason := f.String("reason", "", "actual wait reason; absent remains unknown")
	expected := f.String("expected-event", "", "expected event")
	owner := f.String("next-owner", "", "next owner")
	last := f.String("last-evidence", "", "last actual evidence")
	resume := f.String("resume-condition", "", "actual resume condition")
	previousAttempt := f.String("previous-attempt", "", "exact previous terminal episode for same-native task continuation; old stop remains unreported")
	f.Bool("json", false, "JSON response")
	if err := f.Parse(args[1:]); err != nil {
		return 2
	}
	if f.NArg() != 0 {
		return 2
	}
	selectedLanguage, languageErr := activityExplanationLanguage(*language, *fallback)
	if languageErr != nil {
		fmt.Fprintln(stderr, languageErr)
		return 2
	}
	now := time.Now().UTC()
	hostProject := *project
	var fixture runtimeobs.CollectionProject
	var fixtureActor runtimeobs.RoleStart
	if *collection != "" {
		a, scope, e := runtimeobs.CollectionActorWithScope(hostProject, *collection, now)
		if e != nil || a.Role != *role || a.Selector.SessionID != *native || a.Selector.ThreadID != *thread {
			fmt.Fprintf(stderr, "isolated boundary actor rejected: %v\n", e)
			return 1
		}
		fixtureActor, fixture = a, scope
		*project = *collection
	}
	if action == "list" {
		detail := activity.ReadExecutionCoverage(*project, *task, activity.Workflow{})
		if err := json.NewEncoder(out).Encode(detail); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if len(detail.CollectionErrors) > 0 {
			return 1
		}
		return 0
	}
	if action != "record" && action != "preview" {
		fmt.Fprintln(stderr, "unsupported boundary action")
		return 2
	}
	if *collection == "" {
		abs, err := filepath.Abs(*project)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if source, err := runtimeobs.StaffedCollectionSource(abs); err != nil || source != "" {
			fmt.Fprintln(stderr, "staffed fixture boundary requires canonical host and --collection-project")
			return 1
		}
	}
	if *native == "" || *native != os.Getenv("CODEX_THREAD_ID") || *thread == "" || (os.Getenv("T3CODE_THREAD_ID") != "" && *thread != os.Getenv("T3CODE_THREAD_ID")) {
		fmt.Fprintln(stderr, "exact own current Codex/T3 identity required; unsupported hosts remain unmeasured")
		return 1
	}
	receipt, err := runtimeobs.ReadT3Execution(runtimeobs.T3Selector{CanonicalProject: hostProject, ThreadID: *thread, SessionID: *native, RuntimeAgentID: *native}, now)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if receipt.State != runtimeobs.StateRunning {
		fmt.Fprintln(stderr, "current running native execution required; terminal/history is not a current operation")
		return 1
	}
	ledger, err := runtimeobs.BuildLedger(*project, 0, now)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var matched *runtimeobs.Attempt
	for _, a := range ledger.Attempts {
		if a.AttemptID == *attempt && a.SessionID == *native && !a.Terminal && a.NativeReceipt != nil && a.NativeReceipt.NativeAttemptID == receipt.NativeAttemptID && a.NativeReceipt.RunID == receipt.RunID {
			if matched != nil {
				fmt.Fprintln(stderr, "ambiguous current observed attempt")
				return 1
			}
			matched = &a
			break
		}
	}
	if matched == nil {
		fmt.Fprintln(stderr, "exact current observed attempt required; this command never self-binds")
		return 1
	}
	// Native role metadata describes this actor, not implementation authority.
	// In particular an unbound pre-registration operation needs no fake task.
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	metadata, err := runtimeobs.ResolveCodexThreadMetadata(ctx, *native)
	if err != nil || metadata.ID != *native || !boundaryRoleMatches(*role, metadata.Name) {
		fmt.Fprintf(stderr, "current native role metadata unavailable or mismatched: %v\n", err)
		return 1
	}
	b := runtimeobs.OperationBoundary{RequestID: *request, Key: *key, OperationID: *operation, Provider: receipt.Provider, NativeID: *native, AttemptID: *attempt, ThreadID: *thread, Role: *role, Kind: *kind, Phase: *phase, RelatedID: *related, Source: "current_native_boundary", Evidence: *evidence, Error: *originalError}
	if *previousAttempt != "" {
		if *kind != "resume" {
			fmt.Fprintln(stderr, "--previous-attempt only supports an actual resume boundary")
			return 2
		}
		current, terminal, e := runtimeobs.VerifyOperationResume(*project, hostProject, *attempt, *previousAttempt, *related, now)
		if e != nil || current.RuntimeAgentID != *native || current.NativeReceipt == nil || current.NativeReceipt.NativeAttemptID != receipt.NativeAttemptID {
			fmt.Fprintf(stderr, "same-native resume source rejected: %v\n", e)
			return 1
		}
		end, _ := time.Parse(time.RFC3339Nano, terminal.CompletedAt)
		b.SourceAt = &end
		b.PreviousAttemptID = *previousAttempt
		b.PreviousNativeStatus = terminal.NativeStatus
	}
	b.Explanation = *explanation
	b.ExplanationLanguage = selectedLanguage
	if strings.TrimSpace(*explanation) != "" {
		b.ExplanationOrigin = "written"
	}
	if *tasks != "" {
		b.TaskIDs = strings.Split(*tasks, ",")
		for i, id := range b.TaskIDs {
			id = strings.TrimSpace(id)
			b.TaskIDs[i] = id
			v, e := backlog.Inspect(*project, "", id)
			if e != nil || v["exists"] != true || v["duplicate_count"] != 1 {
				if e == nil {
					e = errors.New("unique canonical task association required")
				}
				fmt.Fprintln(stderr, e)
				return 1
			}
		}
	}
	if *kind == "wait" {
		b.Wait = &runtimeobs.BoundaryWait{Scope: *scope, Reason: *reason, ExpectedEvent: *expected, NextOwner: *owner, LastEvidence: *last, ResumeCondition: *resume}
	}
	if strings.HasPrefix(*kind, "handoff_") {
		ledger, e := handoffjournal.BuildLedger(*project, now)
		if e != nil {
			fmt.Fprintln(stderr, e)
			return 1
		}
		h, ok := ledger.Handoffs[*related]
		valid := ok && ((*kind == "handoff_request" && h.PreparedAt != "" && h.SourceAttemptID == *attempt) || (*kind == "handoff_delivery" && h.DeliveryStatus == "dispatch_ok" && h.SourceAttemptID == *attempt) || (*kind == "handoff_claim" && h.ClaimedAt != "" && h.ClaimedAttemptID == *attempt))
		if !valid {
			fmt.Fprintln(stderr, "exact supported handoff event and actor attempt required")
			return 1
		}
		b.TaskIDs = append(b.TaskIDs, h.TaskID)
	}
	if *measureTask && (*kind == "start" || *kind == "end") {
		if !taskBoundaryMatches(*matched, b) && !currentRegistrarRegistration(*project, b) {
			fmt.Fprintln(stderr, "measured work requires current observed task and role binding")
			return 1
		}
		if fixture.Staff != nil {
			b.RecipientAttemptID = *recipientAttempt
			b.DeliveryMessageID = *deliveryMessage
			if err := verifyStaffMeasurement(*project, fixture, fixtureActor, *matched, &b, now); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		b.MeasurementScope = "task"
		b.AssignmentID = matched.BindingEvidence["assignment_id"]
	}
	if (*recipientAttempt != "" || *deliveryMessage != "") && (b.MeasurementScope != "task" || fixture.Staff == nil) {
		fmt.Fprintln(stderr, "message evidence requires an exact staffed task measurement")
		return 1
	}
	b, err = runtimeobs.PrepareOperationBoundary(b, now)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if action == "preview" {
		if err := json.NewEncoder(out).Encode(map[string]any{"ok": true, "preview": true, "operational_written": false, "boundary": b, "execution_authorized": false}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	current, e := runtimeobs.ReadT3Execution(runtimeobs.T3Selector{CanonicalProject: hostProject, ThreadID: *thread, SessionID: *native, RuntimeAgentID: *native}, time.Now().UTC())
	if e != nil || current.State != runtimeobs.StateRunning || current.NativeAttemptID != receipt.NativeAttemptID || current.RunID != receipt.RunID {
		fmt.Fprintf(stderr, "native execution changed before boundary append: %v\n", e)
		return 1
	}
	b, recorded, err := runtimeobs.AppendOperationBoundary(*project, b, time.Now().UTC())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := json.NewEncoder(out).Encode(map[string]any{"ok": true, "recorded": recorded, "boundary": b, "execution_authorized": false}); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func verifyStaffMeasurement(project string, scope runtimeobs.CollectionProject, actor runtimeobs.RoleStart, attempt runtimeobs.Attempt, b *runtimeobs.OperationBoundary, now time.Time) error {
	task := b.TaskIDs[0]
	if task == scope.SourceTask {
		return errors.New("staffed fixture operations require the newly registered fixture task")
	}
	if err := verifyFixtureApproval(project, task, scope, actor); err != nil {
		return err
	}
	if b.Role == "worker" {
		return nil
	}
	if b.Role == "reviewer" {
		if b.Phase != "independent_review" {
			return errors.New("Reviewer fixture may measure independent review only")
		}
		d, err := projectContractDecision(project, task)
		if err != nil {
			return err
		}
		assessment, err := handoff.AssessReviewerPolicy(project, task, attempt.AttemptID, d.RolePolicy.Workspace, now)
		if err != nil || !assessment.Allowed || assessment.Implementation != "reviewer_readonly" || assessment.Source == nil {
			return fmt.Errorf("verified independent readonly review required: %v", err)
		}
		b.ReviewSourceSHA256 = assessment.Source.Digest()
		return nil
	}
	if b.Role == "registrar" && b.Phase != "handoff_delivery" {
		return nil
	}
	ledger, err := handoffjournal.BuildLedger(project, now)
	if err != nil {
		return err
	}
	h, ok := ledger.Handoffs[b.RelatedID]
	if !ok || h.TaskID != task {
		return errors.New("exact fixture handoff for the measured task required")
	}
	if b.Role == "registrar" {
		if h.SourceAttemptID == attempt.AttemptID && h.SourceAgentPath == actor.AgentPath && !h.Applied &&
			(b.Kind == "start" && h.ClaimedAt == "" || b.Kind == "end" && h.DeliveryStatus == "dispatch_ok" && strings.HasPrefix(h.Steps["dispatch"].Evidence, "t3_message:")) {
			return nil
		}
		return errors.New("Registrar delivery requires actual source and verified native dispatch")
	}
	target := h.Target.AttemptID == attempt.AttemptID && h.Target.RuntimeAgentID == actor.Selector.SessionID && h.Target.AgentPath == actor.AgentPath
	claimed := target && h.ClaimedAttemptID == attempt.AttemptID && h.ClaimedBy == actor.AgentPath && h.ClaimedAt != ""
	if b.Phase == "handoff_claim" {
		if target && !h.Applied && h.DeliveryStatus == "dispatch_ok" && strings.HasPrefix(h.Steps["dispatch"].Evidence, "t3_message:") &&
			(b.Kind == "start" && h.ClaimedAt == "" || b.Kind == "end" && claimed) {
			return nil
		}
		return errors.New("fresh verified delivery and exact current Controller claim required")
	}
	if claimed && (!h.Applied || b.Phase == "closure" && b.Kind == "end") {
		switch b.Phase {
		case "handoff_delivery":
			return verifyControllerFixtureDelivery(project, scope, attempt, *b, now)
		case "assignment", "worker_start", "handoff_prepare", "closure":
			return nil
		}
	}
	return errors.New("fresh fixture claim for exact role, current episode and lifecycle stage required")
}

func verifyControllerFixtureDelivery(project string, scope runtimeobs.CollectionProject, attempt runtimeobs.Attempt, b runtimeobs.OperationBoundary, now time.Time) error {
	ledger, err := runtimeobs.BuildLedger(project, 0, now)
	if err != nil {
		return err
	}
	var target *runtimeobs.Attempt
	for i := range ledger.Attempts {
		a := &ledger.Attempts[i]
		if a.AttemptID != b.RecipientAttemptID || a.TaskID != b.TaskIDs[0] || a.BindingState != runtimeobs.BindingBound || a.Terminal || a.NativeReceipt == nil || !runtimeobs.HasObservedExecution(*a) {
			continue
		}
		worker := a.AgentPath == scope.Owner.AgentPath && a.SessionID == scope.Owner.Selector.SessionID
		reviewer := scope.Staff.Reviewer != nil && a.AgentPath == scope.Staff.Reviewer.Path && a.SessionID == scope.Staff.Reviewer.NativeID
		if worker || reviewer {
			target = a
		}
	}
	if target == nil {
		return errors.New("exact current assigned Worker or independent Reviewer recipient required")
	}
	if err := runtimeobs.VerifyT3Attempt(*target, now); err != nil {
		return err
	}
	if b.Kind == "start" {
		return nil
	}
	rows, err := runtimeobs.ReadOperationBoundaries(project)
	if err != nil {
		return err
	}
	for _, start := range rows {
		if start.Kind == "start" && start.OperationID == b.OperationID && start.AttemptID == b.AttemptID && start.NativeID == b.NativeID &&
			start.RecipientAttemptID == target.AttemptID && start.RelatedID == b.RelatedID && start.Phase == b.Phase && len(start.TaskIDs) == 1 && start.TaskIDs[0] == b.TaskIDs[0] {
			return runtimeobs.VerifyT3HandoffDelivery(scope.Canonical, b.DeliveryMessageID, b.TaskIDs[0], b.RelatedID, *attempt.NativeReceipt, *target.NativeReceipt, start.ObservedAt, now)
		}
	}
	return errors.New("verified delivery START for current actor, task and recipient is missing")
}

func taskBoundaryMatches(a runtimeobs.Attempt, b runtimeobs.OperationBoundary) bool {
	role := rolepolicy.Role(a.AgentPath)
	if a.AgentPath == "/root/registrar" {
		role = "registrar"
	}
	return a.BindingState == runtimeobs.BindingBound && runtimeobs.HasObservedExecution(a) &&
		a.Provider == b.Provider && a.RuntimeAgentID == b.NativeID && a.SessionID == b.NativeID &&
		role == b.Role && len(b.TaskIDs) == 1 && a.TaskID == b.TaskIDs[0]
}

func currentRegistrarRegistration(project string, b runtimeobs.OperationBoundary) bool {
	if b.Role != "registrar" || len(b.TaskIDs) != 1 {
		return false
	}
	rows, err := runtimeobs.ReadOperationBoundaries(project)
	if err != nil {
		return false
	}
	for _, row := range rows {
		if row.Role != b.Role || row.Provider != b.Provider || row.ThreadID != b.ThreadID || row.NativeID != b.NativeID || row.AttemptID != b.AttemptID || row.Source != "registration_apply" || row.Kind != "task_link" {
			continue
		}
		for _, item := range row.RegistrationItems {
			if item.TaskID != b.TaskIDs[0] || item.EventID != backlog.LifecycleEventID(item.TaskID, "registered", "cli-batch:"+row.RequestID+":"+item.Key) {
				continue
			}
			scan, err := backlog.ReadLifecycleTransitions(project)
			if err != nil {
				return false
			}
			for _, event := range scan.Events {
				if event.AttemptID == b.AttemptID && event.Actor == "/root/registrar" && matchesBatchEvent(event, row.RequestID, batchTask{ID: item.TaskID, EventID: item.EventID}) {
					return true
				}
			}
		}
	}
	return false
}

func boundaryRoleMatches(role, name string) bool {
	patterns := map[string]string{"controller": `Controller`, "registrar": `Registrar`, "worker": `Worker_[A-Za-z0-9]+_G[1-9][0-9]*`, "reviewer": `Reviewer_[A-Za-z0-9]+_G[1-9][0-9]*`}
	pattern, ok := patterns[role]
	return ok && regexp.MustCompile(`^D[0-9]{4}_[0-9]{2}_`+pattern+`$`).MatchString(name)
}

// Registration apply owns this operation lifecycle; no agent heartbeat or
// extra reporting call is necessary. Each real invocation has a distinct stable
// operation identity, while RequestID groups retries of the same registration.
type registrationBoundary struct {
	bestEffort        bool
	registeredItems   []runtimeobs.RegistrationItem
	registrationScope string
	hostProject       string
	requestKey        string
	startReceipt      runtimeobs.T3Receipt
	nativeName        string
	identityLost      bool
	project           string
	base              runtimeobs.OperationBoundary
	stderr            io.Writer
	firstError        error
	failedKey         string
	disabled          bool
	finished          bool
	started           bool
	ended             bool
}

type registrationCollectionStatus struct {
	RequestReceiptKey string `json:"request_receipt_key,omitempty"`
	Status            string `json:"status"`
	RequestID         string `json:"request_id,omitempty"`
	OperationID       string `json:"operation_id,omitempty"`
	NativeID          string `json:"native_id,omitempty"`
	Started           bool   `json:"started"`
	Ended             bool   `json:"ended"`
	OriginalError     string `json:"original_error,omitempty"`
}

func beginRegistrationBoundary(project, request string, stderr io.Writer, description ...string) *registrationBoundary {
	hostProject := project
	if len(description) > 2 && description[2] != "" {
		hostProject = description[2]
	}
	requestKey := "registration-request:" + request + ":" + time.Now().UTC().Format("20060102T150405.000000000Z")
	_, intentErr := runtimeobs.RecordCollectionReceipt(project, runtimeobs.RequestCollectionReceipt(request, requestKey, "pending", "", time.Now().UTC()))
	fail := func(err error) *registrationBoundary {
		if intentErr != nil {
			err = errors.Join(err, fmt.Errorf("request intent unavailable: %w", intentErr))
		} else {
			_, persistErr := runtimeobs.RecordCollectionReceipt(project, runtimeobs.RequestCollectionReceipt(request, requestKey, "failed", err.Error(), time.Now().UTC()))
			err = errors.Join(err, persistErr)
		}
		fmt.Fprintf(stderr, "execution_boundary collection_failure/unmeasured: %v\n", err)
		return &registrationBoundary{project: project, requestKey: requestKey, stderr: stderr, disabled: true, firstError: err, base: runtimeobs.OperationBoundary{RequestID: request}}
	}
	if intentErr != nil {
		return fail(intentErr)
	}
	native, thread := os.Getenv("CODEX_THREAD_ID"), os.Getenv("T3CODE_THREAD_ID")
	if native == "" || thread == "" {
		return fail(errors.New("supported current native/T3 host identity unavailable; no registration start inferred"))
	}
	now := time.Now().UTC()
	sel := runtimeobs.T3Selector{CanonicalProject: hostProject, ThreadID: thread, SessionID: native, RuntimeAgentID: native}
	r, err := runtimeobs.ReadT3Execution(sel, now)
	if err != nil {
		return fail(err)
	}
	if r.State != runtimeobs.StateRunning {
		return fail(errors.New("registration START requires current running native execution"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	m, err := runtimeobs.ResolveCodexThreadMetadata(ctx, native)
	if err != nil {
		return fail(err)
	}
	role := ""
	for _, candidate := range []string{"controller", "registrar", "worker", "reviewer"} {
		if m.ID == native && boundaryRoleMatches(candidate, m.Name) {
			role = candidate
			break
		}
	}
	if role == "" {
		return fail(errors.New("exact current native role metadata unavailable; no role inferred"))
	}
	a, observed, err := runtimeobs.ObserveT3Execution(project, sel, time.Now().UTC())
	if err != nil {
		return fail(err)
	}
	if observed.NativeAttemptID != r.NativeAttemptID || observed.RunID != r.RunID {
		return fail(errors.New("native execution changed before registration START"))
	}
	start := time.Now().UTC()
	base := runtimeobs.OperationBoundary{RequestID: request, OperationID: "registration:" + request + ":" + r.NativeAttemptID + ":" + start.Format("20060102T150405.000000000Z"), Provider: r.Provider, NativeID: native, AttemptID: a.AttemptID, ThreadID: thread, Role: role, Source: "registration_apply", Evidence: "approved registration apply request " + request}
	base.Explanation = "Register approved task contracts"
	base.ExplanationLanguage = "en"
	base.ExplanationOrigin = "type_default"
	if len(description) > 1 && description[1] == "ko" {
		base.Explanation = "승인된 작업 계약을 등록합니다."
		base.ExplanationLanguage = "ko"
	}
	if len(description) > 0 && strings.TrimSpace(description[0]) != "" {
		base.Explanation = description[0]
		base.ExplanationOrigin = "written"
		base.ExplanationLanguage = ""
		if len(description) > 1 {
			base.ExplanationLanguage = description[1]
		}
	}
	c := &registrationBoundary{hostProject: hostProject, project: project, requestKey: requestKey, base: base, stderr: stderr, startReceipt: observed, nativeName: m.Name}
	c.write("start", "start", "", nil, "")
	c.phase("input_validation")
	return c
}

func (c *registrationBoundary) write(key, kind, phase string, tasks []string, originalError string) {
	if c == nil {
		return
	}
	if c.disabled {
		return
	}
	if c.identityLost {
		return
	}
	if err := c.verifyCurrent(); err != nil {
		c.identityLost = true
		c.collectError(key, fmt.Errorf("current registration identity not verified: %w", err))
		// Never journal this failure under a stale native actor. Keep only the
		// original request association, whose pending observation is independent.
		if c.requestKey != "" {
			_, persistErr := runtimeobs.RecordCollectionReceipt(c.project, runtimeobs.RequestCollectionReceipt(c.base.RequestID, c.requestKey, "failed", c.firstError.Error(), time.Now().UTC()))
			if persistErr != nil {
				c.collectError(key, persistErr)
			}
		}
		return
	}
	b := c.base
	b.Key = key
	b.Kind = kind
	b.Phase = phase
	b.TaskIDs = tasks
	if kind == "task_link" {
		b.MeasurementScope = c.registrationScope
		b.RegistrationItems = c.registeredItems
	}
	b.Error = originalError
	_, _, err := runtimeobs.AppendOperationBoundary(c.project, b, time.Now().UTC())
	if err != nil {
		c.collectError(key, err)
	} else {
		if kind == "start" {
			c.started = true
		}
		if kind == "end" {
			c.ended = true
		}
	}
}

// Stored START evidence is a comparison baseline, never permission for a later
// append. Resolve the own actor, role, observed episode and current live host
// receipt again. No identity loss is journaled under the obsolete actor.
func (c *registrationBoundary) verifyCurrent() error {
	if !c.ownIdentityMatches() {
		return errors.New("own native/T3 identity changed or unavailable")
	}
	r := c.startReceipt
	if !c.sameReceipt(r) || c.nativeName == "" {
		return errors.New("verified START receipt/role metadata missing")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	m, err := runtimeobs.ResolveCodexThreadMetadata(ctx, c.base.NativeID)
	if err != nil {
		return fmt.Errorf("current native role read: %w", err)
	}
	if m.ID != c.base.NativeID || m.Name != c.nativeName || !boundaryRoleMatches(c.base.Role, m.Name) {
		return errors.New("current native role metadata changed")
	}
	ledger, err := runtimeobs.BuildLedger(c.project, 0, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("current observed attempt read: %w", err)
	}
	matches := 0
	for _, a := range ledger.Attempts {
		if a.AttemptID != c.base.AttemptID {
			continue
		}
		matches++
		if a.Terminal || a.StateEvidenceSource != runtimeobs.EvidenceT3 || a.Provider != c.base.Provider || a.SessionID != c.base.NativeID || a.RuntimeAgentID != c.base.NativeID || a.NativeReceipt == nil || !c.sameReceipt(*a.NativeReceipt) || !runtimeobs.HasObservedExecution(a) {
			return errors.New("current observed attempt no longer matches START")
		}
	}
	if matches != 1 {
		return errors.New("current observed attempt missing or ambiguous")
	}
	// This is the final external read immediately before the append; a retry,
	// terminal state or another run cannot inherit the previous operation.
	now := time.Now().UTC()
	current, err := runtimeobs.ReadT3Execution(runtimeobs.T3Selector{CanonicalProject: c.hostCanonical(), ThreadID: c.base.ThreadID, SessionID: c.base.NativeID, RuntimeAgentID: c.base.NativeID}, now)
	if err != nil {
		return fmt.Errorf("current T3 receipt read: %w", err)
	}
	if !c.sameReceipt(current) || !c.ownIdentityMatches() {
		return errors.New("current running native/run/attempt changed before append")
	}
	return nil
}

func (c *registrationBoundary) hostCanonical() string {
	if c.hostProject != "" {
		return c.hostProject
	}
	return c.project
}
func (c *registrationBoundary) ownIdentityMatches() bool {
	return c.base.Provider == "codex" && c.base.NativeID != "" && c.base.ThreadID != "" && c.base.AttemptID != "" && os.Getenv("CODEX_THREAD_ID") == c.base.NativeID && os.Getenv("T3CODE_THREAD_ID") == c.base.ThreadID
}
func (c *registrationBoundary) sameReceipt(r runtimeobs.T3Receipt) bool {
	s := c.startReceipt
	return r.State == runtimeobs.StateRunning && r.CompletedAt == "" && r.Provider == c.base.Provider && r.SessionID == c.base.NativeID && r.ThreadID == c.base.ThreadID && r.CanonicalProject == c.hostCanonical() && r.Origin == "t3_local_projection_v2" && s.RunID != "" && s.NativeAttemptID != "" && r.RunID == s.RunID && r.NativeAttemptID == s.NativeAttemptID && r.StartedAt == s.StartedAt
}
func (c *registrationBoundary) collectError(key string, err error) {
	if c.firstError == nil {
		c.firstError = err
		c.failedKey = key
	} else {
		c.firstError = errors.Join(c.firstError, err)
	}
	fmt.Fprintf(c.stderr, "execution_boundary collection_failure key=%s: %v\n", key, err)
}
func (c *registrationBoundary) phase(phase string) {
	if c != nil {
		c.write("phase:"+phase, "phase", phase, nil, "")
	}
}
func (c *registrationBoundary) link(tasks []string) {
	if c != nil && len(tasks) > 0 {
		c.write("canonical_tasks", "task_link", "", tasks, "")
	}
}

func (c *registrationBoundary) linkRegisteredItems(plan batchPlan, result batchResult) {
	if c == nil {
		return
	}
	if c.base.Role != "registrar" {
		c.registeredItems = nil
		var ids []string
		for _, item := range result.Tasks {
			if item.Registered {
				ids = append(ids, item.ID)
			}
		}
		c.link(ids)
		return
	}
	confirmed := make(map[string]bool, len(result.Tasks))
	for _, item := range result.Tasks {
		confirmed[item.ID] = item.Registered && item.LifecycleRecorded
	}
	ids := make([]string, 0, len(c.registeredItems))
	verified := c.registeredItems[:0]
	for _, item := range c.registeredItems {
		if confirmed[item.TaskID] {
			ids = append(ids, item.TaskID)
			verified = append(verified, item)
		}
	}
	c.registeredItems = verified
	c.registrationScope = "registration_batch"
	if len(plan.Tasks) == 1 && result.Status == "success" {
		c.registrationScope = "registration_item"
	}
	c.link(ids)
	if result.Status == "success" && c.started && c.firstError == nil {
		if err := c.recoverRegistrationLinks(plan); err != nil {
			c.collectError("registration_link_recovery", err)
		}
	}
}

func (c *registrationBoundary) recoverRegistrationLinks(plan batchPlan) error {
	receipts, err := runtimeobs.ReadCollectionReceipts(c.project)
	if err != nil {
		return err
	}
	resolved := map[string]bool{}
	for _, r := range receipts {
		if r.Status == "ack" {
			resolved[r.Key] = true
		}
	}
	items := make(map[string]batchTask, len(plan.Tasks))
	for _, item := range plan.Tasks {
		items[item.ID] = item
	}
	for _, r := range receipts {
		b := r.Boundary
		if r.Status != "pending" || resolved[r.Key] || b == nil || b.Kind != "task_link" ||
			b.RequestID != plan.RequestID || b.OperationID == c.base.OperationID || b.Source != "registration_apply" ||
			b.Role != "registrar" || b.Provider != c.base.Provider || b.NativeID != c.base.NativeID || b.ThreadID != c.base.ThreadID || len(b.RegistrationItems) == 0 {
			continue
		}
		scan, err := backlog.ReadLifecycleTransitions(c.project)
		if err != nil {
			return err
		}
		for _, link := range b.RegistrationItems {
			item, ok := items[link.TaskID]
			if !ok || link.Key != item.Key || link.EventID != item.EventID {
				return errors.New("original registration link differs from approved batch item")
			}
			confirmed := false
			for _, event := range scan.Events {
				at, _ := time.Parse(time.RFC3339Nano, event.OccurredAt)
				if matchesBatchEvent(event, plan.RequestID, item) && event.Actor == "/root/registrar" &&
					event.AttemptID == b.AttemptID && !at.IsZero() && !at.After(b.ObservedAt) {
					confirmed = true
					break
				}
			}
			if !confirmed {
				return errors.New("original task link lacks exact registration fact")
			}
		}
		if err := c.verifyCurrent(); err != nil {
			return err
		}
		if err := runtimeobs.RecoverRegistrationLink(c.project, r, time.Now().UTC()); err != nil {
			return err
		}
		resolved[r.Key] = true
	}
	return nil
}
func (c *registrationBoundary) finish(code int, originalError string) {
	if c == nil {
		return
	}
	if c.finished || c.disabled {
		return
	}
	c.finished = true
	if c.identityLost {
		return
	}
	if c.firstError != nil {
		c.write("collection_failure:"+c.failedKey, "collection_failure", "", nil, c.firstError.Error())
		if c.identityLost {
			return
		}
	}
	if code != 0 && originalError == "" {
		originalError = fmt.Sprintf("registration apply exit code %d; original diagnostic unavailable", code)
	}
	c.write("end", "end", "", nil, originalError)
	if c.requestKey != "" {
		status := "ack"
		problem := ""
		if !c.ended || c.firstError != nil {
			status = "failed"
			problem = fmt.Sprint(c.firstError)
			if c.firstError == nil {
				problem = "operation end not durably acknowledged"
			}
		}
		if _, err := runtimeobs.RecordCollectionReceipt(c.project, runtimeobs.RequestCollectionReceipt(c.base.RequestID, c.requestKey, status, problem, time.Now().UTC())); err != nil {
			c.collectError("request_ack", err)
		}
	}
}

func (c *registrationBoundary) status() *registrationCollectionStatus {
	if c == nil {
		return nil
	}
	s := &registrationCollectionStatus{Status: "observed", RequestReceiptKey: c.requestKey, RequestID: c.base.RequestID, OperationID: c.base.OperationID, NativeID: c.base.NativeID, Started: c.started, Ended: c.ended}
	if c.disabled {
		s.Status = "unmeasured"
	} else if c.firstError != nil || !c.started || !c.ended {
		s.Status = "collection_failure"
	}
	if c.firstError != nil {
		s.OriginalError = c.firstError.Error()
	}
	return s
}

// runManagedBoundary admits work only after the actual current operation START
// ACK. The process inherits the caller's identity and executes without a shell.
// Its END/failure is retained even when the child fails; this is not Activity.
func runManagedBoundary(args []string, out, stderr io.Writer) int {
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep < 0 || sep+1 >= len(args) {
		fmt.Fprintln(stderr, "runtime boundary run OPTIONS -- PROGRAM ARGS")
		return 2
	}
	options := append([]string{}, args[:sep]...)
	command := args[sep+1:]
	for _, a := range options {
		if a == "--kind" {
			fmt.Fprintln(stderr, "run owns start/end kinds")
			return 2
		}
	}
	key := ""
	for i, a := range options {
		if a == "--key" && i+1 < len(options) {
			key = options[i+1]
		}
	}
	if key == "" {
		fmt.Fprintln(stderr, "stable --key required")
		return 2
	}
	makeArgs := func(kind, suffix string) []string {
		v := append([]string{"record"}, options...)
		for i := 1; i < len(v); i++ {
			if v[i] == "--key" && i+1 < len(v) {
				v[i+1] = key + suffix
			}
		}
		return append(v, "--kind", kind)
	}

	jsonMode := false
	for _, arg := range options {
		if arg == "--json" || arg == "-json" || arg == "--json=true" || arg == "-json=true" {
			jsonMode = true
		}
	}
	var ack, endACK bytes.Buffer
	result := map[string]any{"ok": false, "status": "not_run", "executed": false, "command": command, "collection_status": "start_pending"}
	receiptValue := func(raw []byte) any {
		if json.Valid(raw) {
			return json.RawMessage(raw)
		}
		return string(raw)
	}
	emit := func(code int) int {
		if jsonMode {
			result["start_ack"] = receiptValue(ack.Bytes())
			result["end_ack"] = receiptValue(endACK.Bytes())
			if err := json.NewEncoder(out).Encode(result); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		return code
	}
	if code := runRuntimeBoundaryCLI(makeArgs("start", ":start"), &ack, stderr); code != 0 {
		fmt.Fprintln(stderr, "work not executed: current operation START ACK failed")
		result["collection_status"] = "start_failed"
		result["error_code"] = "START_ACK_FAILED"
		result["next_action"] = "Reconcile the exact current START receipt before retrying business work."
		return emit(code)
	}
	// An already ACKed start cannot execute the business command a second time.
	var receipt struct {
		Recorded bool `json:"recorded"`
	}
	if json.Unmarshal(ack.Bytes(), &receipt) != nil || !receipt.Recorded {
		fmt.Fprintln(stderr, "operation already started; reconcile original result before retry")
		result["collection_status"] = "already_started"
		result["error_code"] = "OPERATION_ALREADY_STARTED"
		result["next_action"] = "Inspect the original operation result; do not rerun its business command."
		return emit(3)
	}
	fmt.Fprint(stderr, ack.String())
	cmd := exec.Command(command[0], command[1:]...)
	var childOut, childDiagnostic managedCommandCapture
	cmd.Stdout = out
	cmd.Stderr = stderr
	cmd.Stdin = os.Stdin
	if jsonMode {
		cmd.Stdout = &childOut
		cmd.Stderr = io.MultiWriter(stderr, &childDiagnostic)
	}
	childErr := cmd.Run()
	executed := cmd.Process != nil
	code := 0
	if childErr != nil {
		code = 1
		var exit *exec.ExitError
		if errors.As(childErr, &exit) && exit.ExitCode() > 0 {
			code = exit.ExitCode()
		}
		failure := append(makeArgs("collection_failure", ":failure"), "--error", childErr.Error())
		runRuntimeBoundaryCLI(failure, stderr, stderr)
		result["child_error"] = childErr.Error()
	}
	result["executed"] = executed
	if executed {
		result["child_exit_code"] = code
	}
	if jsonMode {
		result["stdout"] = childOut.buf.String()
		result["stderr"] = childDiagnostic.buf.String()
		result["stdout_bytes"] = childOut.total
		result["stderr_bytes"] = childDiagnostic.total
		result["stdout_truncated"] = childOut.total > int64(childOut.buf.Len())
		result["stderr_truncated"] = childDiagnostic.total > int64(childDiagnostic.buf.Len())
	}
	endArgs := makeArgs("end", ":end")
	if !executed {
		// The launcher ran, but no observed business process started.
		endArgs = append(endArgs, "--measure-task=false")
	}
	endCode := runRuntimeBoundaryCLI(endArgs, &endACK, stderr)
	fmt.Fprint(stderr, endACK.String())
	if endCode != 0 {
		fmt.Fprintln(stderr, "work ran but END ACK failed; preserve operation and reconcile exact key")
		result["status"] = "collection_gap"
		result["collection_status"] = "end_failed"
		result["error_code"] = "END_ACK_FAILED"
		result["next_action"] = "Collector owner: reconcile the original END key; the business command already ran and must not be repeated."
		return emit(endCode)
	}
	result["collection_status"] = "acknowledged"
	if code == 0 {
		result["ok"] = true
		result["status"] = "completed"
	} else if executed {
		result["status"] = "failed"
	}
	return emit(code)
}

// JSON output is explicit about bounded child-output capture. Streaming mode is
// unchanged. Truncation never turns missing bytes into an empty/not-run result.
type managedCommandCapture struct {
	buf   bytes.Buffer
	total int64
}

func (b *managedCommandCapture) Write(p []byte) (int, error) {
	b.total += int64(len(p))
	left := (1 << 20) - b.buf.Len()
	if left > len(p) {
		left = len(p)
	}
	if left > 0 {
		_, _ = b.buf.Write(p[:left])
	}
	return len(p), nil
}
