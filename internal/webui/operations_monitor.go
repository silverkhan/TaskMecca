package webui

import (
	stdcontext "context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/silverkhan/TaskMecca/internal/projectguard"
	"net/url"
	"os"
	"path/filepath"
    "reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/maintenance"
	"github.com/silverkhan/TaskMecca/internal/notify"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

const operationScanInterval = 15 * time.Second
const operationGapAfter = 2 * operationScanInterval

// An operation incident is an observation, never a backlog lifecycle decision.
type operationIncident struct {
	Provider         string                         `json:"provider,omitempty"`
	SessionID        string                         `json:"session_id,omitempty"`
	RuntimeAgentID   string                         `json:"runtime_agent_id,omitempty"`
	TurnID           string                         `json:"turn_id,omitempty"`
	HoldReason       string                         `json:"hold_reason,omitempty"`
	ResumeCondition  string                         `json:"resume_condition,omitempty"`
	Category         string                         `json:"category,omitempty"`
	ID               string                         `json:"id"`
	Key              string                         `json:"key"`
	Project          string                         `json:"project"`
	AttemptID        string                         `json:"attempt_id,omitempty"`
	AssignmentID     string                         `json:"assignment_id,omitempty"`
	TaskID           string                         `json:"task_id,omitempty"`
	AgentPath        string                         `json:"agent_path,omitempty"`
	Kind             string                         `json:"kind"`
	Quality          string                         `json:"quality"`
	Severity         string                         `json:"severity,omitempty"`
	Evidence         string                         `json:"evidence"`
	LastObservedAt   string                         `json:"last_observed_at,omitempty"`
	DetectedAt       string                         `json:"detected_at"`
	EndedAt          string                         `json:"ended_at,omitempty"`
	RecoveredAt      string                         `json:"recovered_at,omitempty"`
	Action           string                         `json:"action"`
	Resolution       *operationCompletionResolution `json:"resolution,omitempty"`
	RecoveryEvidence string                         `json:"recovery_evidence,omitempty"`
	PolicyResolution *operationPolicyResolution     `json:"policy_resolution,omitempty"`
}

// Action episodes aggregate a task's unresolved human reason independently
// from immutable per-agent/runtime incidents and the delivery audit ledger.
type operationAction struct {
	ID                string   `json:"id"`
	TaskID            string   `json:"task_id"`
	ReasonKey         string   `json:"reason_key"`
	Reason            string   `json:"reason"`
	NextAction        string   `json:"next_action"`
	Owner             string   `json:"owner"`
	Kind              string   `json:"kind"`
	DetectedAt        string   `json:"detected_at"`
	ResolvedAt        string   `json:"resolved_at,omitempty"`
	SourceIncidentIDs []string `json:"source_incident_ids,omitempty"`
	CanonicalSource   string   `json:"canonical_source"`
}

type operationJournal struct {
	Version             int                                            `json:"version"`
	Project             string                                         `json:"project"`
	LastScanAt          string                                         `json:"last_scan_at,omitempty"`
	NextSequence        int                                            `json:"next_sequence"`
	Incidents           []operationIncident                            `json:"incidents"`
	Stages              []operationStage                               `json:"stages,omitempty"`
	Actions             []operationAction                              `json:"actions,omitempty"`
	// A request-scoped observation overlay, never durable history or a stored
	// current-execution certificate. Readers refresh it independently.
	ExecutionEvidence   map[string]runtimeobs.CurrentExecutionSnapshot `json:"-"`
	lastPersistedScanAt string                                         `json:"-"`
}

var operationMu sync.Mutex
var operationDeliver = notify.Deliver
var operationHookVerifier = hookVerified
var operationExecutionLoader = currentExecutionEvidence

func snapshotDurableOperationJournal(j operationJournal) operationJournal {
	out := snapshotOperationJournal(j)
	out.Actions = append([]operationAction(nil), j.Actions...)
	for i := range out.Actions {
		out.Actions[i].SourceIncidentIDs = append([]string(nil), j.Actions[i].SourceIncidentIDs...)
	}
	out.ExecutionEvidence = nil
	return out
}

func sameDurableOperationJournal(a, b operationJournal) bool {
	return a.Version == b.Version && a.Project == b.Project && a.NextSequence == b.NextSequence &&
		((len(a.Actions) == 0 && len(b.Actions) == 0) || reflect.DeepEqual(a.Actions, b.Actions)) &&
		((len(a.Incidents) == 0 && len(b.Incidents) == 0) || reflect.DeepEqual(a.Incidents, b.Incidents)) &&
		((len(a.Stages) == 0 && len(b.Stages) == 0) || reflect.DeepEqual(a.Stages, b.Stages))
}

func operationJournalPath(project string) string {
	return filepath.Join(project, "_task_mecca", ".runtime", "operations", "session-monitor.json")
}

func readOperationJournal(project string) (operationJournal, error) {
	out := operationJournal{Version: 1, Project: project, Incidents: []operationIncident{}}
	data, err := os.ReadFile(operationJournalPath(project))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, err
	}
    out.lastPersistedScanAt=out.LastScanAt
    out.LastScanAt=operationHeartbeatTime(project,out.LastScanAt)
	if out.Incidents == nil {
		out.Incidents = []operationIncident{}
	}
	for i := range out.Incidents {
		if out.Incidents[i].Severity == "" {
			out.Incidents[i].Severity = operationIncidentSeverity(out.Incidents[i])
		}
	}
	return out, nil
}

func writeOperationJournal(project string, journal operationJournal) error {
	releaseGuard, guardErr := projectguard.AcquireWrite(project)
	if guardErr != nil {
		return guardErr
	}
	defer releaseGuard()

	path := operationJournalPath(project)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".session-monitor-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

type operationSignal struct {
	key      string
	incident operationIncident
	alert    bool
}

func hookVerified(project, provider string) bool {
	if provider != "codex" && provider != "claude" {
		return false
	}
	setups := []runtimeobs.HookSetup{}
	if setup, err := runtimeobs.HookStatus(project, provider); err == nil && setup.Installed {
		setups = append(setups, setup)
	}
	if setup, err := runtimeobs.GlobalHookStatus(provider); err == nil && setup.Installed {
		setups = append(setups, setup)
	}
	for _, setup := range setups {
		events, _, err := runtimeobs.HookEvidenceSince(project, provider, setup.ConfiguredAt)
		if err == nil && (events["start"] || events["stop"] || events["activity"]) {
			return true
		}
	}
	return false
}

func classifyOperation(project string, attempt runtimeobs.Attempt, now time.Time, _ bool) (operationSignal, bool) {
	if attempt.AttemptID == "" {
		return operationSignal{}, false
	}
	base := operationIncident{Provider: attempt.Provider, SessionID: attempt.SessionID, RuntimeAgentID: attempt.RuntimeAgentID, TurnID: attempt.TurnID, Project: project, AttemptID: attempt.AttemptID, AssignmentID: attempt.BindingEvidence["assignment_id"], TaskID: attempt.TaskID,
		AgentPath: attempt.AgentPath, LastObservedAt: attempt.LastObservedAt, EndedAt: attempt.EndedAt}
	key := "attempt:" + attempt.AttemptID
	confirmed := operationObservedExecution(attempt, now)
	switch attempt.CurrentState {
	case runtimeobs.StateErrored, runtimeobs.StateInterrupted, runtimeobs.StateShutdown:
		if confirmed {
			base.Kind, base.Quality, base.Evidence = string(attempt.CurrentState), "confirmed", operationObservedEvidence(attempt, false)
			base.Action = "Controller: 종료 근거와 작업 상태를 확인하고 재배정 또는 복구를 판단하세요."
			return operationSignal{key: key, incident: base, alert: true}, true
		}
		base.Kind, base.Quality, base.Evidence = "runtime_unknown", "verification_required", "terminal state lacks observed hook evidence"
	case runtimeobs.StateCompleted:
		if confirmed {
			base.Kind, base.Quality, base.Evidence = "normal_exit", "confirmed", operationObservedEvidence(attempt, true)
			base.Action = "종료가 확인되었습니다. 백로그 완료 여부는 Controller가 별도로 판단하세요."
			return operationSignal{key: key, incident: base}, true
		}
		return operationSignal{}, false
	default:
		last, err := time.Parse(time.RFC3339Nano, attempt.LastObservedAt)
		if confirmed && err == nil && now.Sub(last) >= runtimeobs.StaleWarnDuration() && !attempt.Terminal {
			base.Kind, base.Quality, base.Evidence = "no_signal", "verification_required", "verified hook has no recent signal"
			if attempt.StateEvidenceSource == runtimeobs.EvidenceT3 {
				base.Evidence = "observed execution has no recent signal"
			}
			base.Action = "Controller: 세션과 Hook 수신 경로를 확인하세요. 무신호만으로 Worker 종료를 확정하지 마세요."
			return operationSignal{key: key, incident: base}, true
		}
		if attempt.CurrentState != runtimeobs.StateRuntimeUnknown && confirmed {
			return operationSignal{}, false
		}
		base.Kind, base.Quality, base.Evidence = "runtime_unknown", "verification_required", "runtime identity or hook execution unverified"
	}
	if attempt.TaskID == "" && attempt.AgentPath == "" {
		return operationSignal{}, false
	}
	base.Action = "Controller: runtime identity와 Hook 승인·연결 근거를 확인하세요. Worker 종료로 단정하지 마세요."
	return operationSignal{key: key, incident: base}, true
}

func operationID(project, key string, sequence int) string {
	sum := sha256.Sum256([]byte(project + "\x00" + key + "\x00" + fmt.Sprint(sequence)))
	return "ops-" + hex.EncodeToString(sum[:8])
}

func operationIncidentSeverity(item operationIncident) string {
	if item.Quality == "confirmed" {
		return "error"
	}
	if item.Kind == "monitor_gap" {
		return "info"
	}
	return "warning"
}

func operationNotificationKind(item operationIncident) string {
	if item.Quality == "confirmed" {
		return "interrupted"
	}
	// Observation gaps and collector/handoff diagnostics carry no external
	// notification kind. Human actions are projected separately from their
	// exact canonical reason and next action, never from elapsed silence.
	return ""
}

func operationEvidenceRecovery(item operationIncident, attempts []runtimeobs.Attempt, now time.Time) (string, bool) {
	if item.Quality == "confirmed" || (item.Kind != "runtime_unknown" && item.Kind != "no_signal") || item.AssignmentID == "" {
		return "", false
	}
	anchor := item.LastObservedAt
	if anchor == "" {
		anchor = item.DetectedAt
	}
	since, err := time.Parse(time.RFC3339Nano, anchor)
	if err != nil || since.IsZero() {
		return "", false
	}
	for _, attempt := range attempts {
		if !operationIncidentIdentityMatches(item,attempt) || (item.AttemptID != "" && attempt.AttemptID != item.AttemptID) || !strings.EqualFold(attempt.TaskID, item.TaskID) || attempt.AgentPath != item.AgentPath || attempt.BindingState != runtimeobs.BindingBound || attempt.BindingEvidence["assignment_id"] != item.AssignmentID {
			continue
		}
		if attempt.CurrentState != runtimeobs.StateRunning || attempt.Terminal || !operationObservedExecution(attempt, now) {
			continue
		}
		observed, parseErr := time.Parse(time.RFC3339Nano, operationExecutionClock(attempt))
		if parseErr != nil || observed.IsZero() || !observed.After(since) || observed.After(now) || now.Sub(observed) >= runtimeobs.StaleWarnDuration() {
			continue
		}
		return observed.UTC().Format(time.RFC3339Nano), true
	}
	return "", false
}

// Verified execution evidence for the *same attempt* can retire an
// unverified warning even when the original binding had no assignment ID.
// Completion may predate detection, but must cover the warning source clock.
// It cannot retire a confirmed error, interruption, or shutdown.
func operationExactAttemptRecovered(item operationIncident, attempts []runtimeobs.Attempt, now time.Time) (string, string, bool) {
	if item.Quality != "verification_required" || (item.Kind != "runtime_unknown" && item.Kind != "no_signal") || item.AttemptID == "" {
		return "", "", false
	}
	detected, err := time.Parse(time.RFC3339Nano, item.DetectedAt)
	if err != nil || detected.IsZero() || detected.After(now) {
		return "", "", false
	}
	anchor := detected
	if item.LastObservedAt != "" {
		var anchorErr error
		anchor, anchorErr = time.Parse(time.RFC3339Nano, item.LastObservedAt)
		if anchorErr != nil || anchor.IsZero() || anchor.After(now) {
			return "", "", false
		}
	}
	for _, a := range attempts {
		if !operationIncidentIdentityMatches(item, a) || a.AttemptID != item.AttemptID || !strings.EqualFold(a.TaskID, item.TaskID) ||
			a.AgentPath != item.AgentPath || (item.AssignmentID != "" && a.BindingEvidence["assignment_id"] != item.AssignmentID) ||
			!operationObservedExecution(a, now) {
			continue
		}
		switch a.CurrentState {
		case runtimeobs.StateCompleted:
			if !a.Terminal {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, a.EndedAt)
			if err == nil && !at.After(now) && !at.Before(anchor) {
				return at.UTC().Format(time.RFC3339Nano), operationRecoveryEvidence(a, true), true
			}
		case runtimeobs.StateRunning:
			if a.Terminal {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, operationExecutionClock(a))
			if err == nil && at.After(detected) && at.After(anchor) && !at.After(now) && now.Sub(at) < runtimeobs.StaleWarnDuration() {
				return at.UTC().Format(time.RFC3339Nano), operationRecoveryEvidence(a, false), true
			}
		}
	}
	return "", "", false
}

// A canonical done task makes its previous unbound-assignment warning no
// longer actionable. Linked attempts still need exact completion evidence:
// a late Hook failure after task completion must never be hidden.
// Read only after a successful, unambiguous canonical inventory.
func operationCanonicalDoneRows(rows map[string][]backlog.Record, taskID string) bool {
 matches:=rows[strings.ToUpper(strings.TrimSpace(taskID))]
 return len(matches)==1 && matches[0].State=="done"
}

// The canonical archive is proof that an old *unbound assignment stage*
// is no longer pending. It is NOT proof that the Worker ran, reported or
// completed. Match one recorded assignment and reject post-archive claims.
// Attempts and failed handoffs are intentionally outside this predicate.
func operationArchivedAssignmentRetired(rows map[string][]backlog.Record, assignments []runtimeobs.Assignment, taskID, assignmentID, since string, now time.Time) bool {
 if strings.TrimSpace(taskID)=="" || strings.TrimSpace(assignmentID)=="" || strings.TrimSpace(since)=="" {return false}
 matches:=rows[strings.ToUpper(strings.TrimSpace(taskID))]
 if len(matches)!=1 || matches[0].State!="done" || matches[0].Location!="archive" || matches[0].ArchiveMonth=="" {return false}
 archive:=matches[0]
 archivedAt:=time.Time{}
 for _,stamp:=range []string{archive.Mtime,archive.Ctime}{
  at,err:=time.Parse(time.RFC3339Nano,stamp)
  if err==nil && !at.IsZero() && !at.After(now) && at.After(archivedAt){archivedAt=at}
 }
 if archivedAt.IsZero(){return false}
 source,err:=time.Parse(time.RFC3339Nano,since)
 if err!=nil||source.IsZero()||source.After(archivedAt){return false}
 found:=false
 for _,a:=range assignments{
  if !strings.EqualFold(a.TaskID,taskID){continue}
  at,err:=time.Parse(time.RFC3339Nano,a.AssignedAt)
  if err!=nil||at.IsZero()||at.After(archivedAt)||at.After(now){return false}
  if a.AssignmentID==assignmentID {
   if found||!at.Equal(source){return false}
   found=true
  }
 }
 return found
}

func scanOperationProject(project string, now time.Time) (operationJournal, error) {
	operationMu.Lock()
	defer operationMu.Unlock()
	release, err := lockOperationJournal(project)
	if err != nil {
		return operationJournal{}, err
	}
	defer release()
    started := time.Now()
	journal, err := readOperationJournal(project)
    recordMonitorPerf("operation_journal_read", time.Since(started), len(journal.Incidents), 0, false, false)
	if err != nil { return journal, err }
    previous:=snapshotDurableOperationJournal(journal)
    started = time.Now()
	ledger, err := runtimeobs.BuildLedger(project, 3, now)
    recordMonitorPerf("operation_build_ledger", time.Since(started), len(ledger.Attempts), 0, false, false)
	if err != nil { return journal, err }
    started = time.Now()
	nowText := now.UTC().Format(time.RFC3339Nano)
	evidenceAttempts := operationUnconflictedAttempts(ledger)
	completions := operationCompletionEvidence(project, ledger, now)
	policies := operationPolicies(project, ledger, now)
	recoveryPolicies := operationRecoveryPolicy(project, ledger, now)
	stages := currentOperationStages(operationStages(project, ledger, now), policies)
	// Lazily load only when an unverified session warning actually needs
	// resolution. Unavailable or ambiguous catalogs cannot close warnings.
	var canonicalRows map[string][]backlog.Record
	var canonicalLoaded, canonicalAvailable bool
	canonicalDone := func(taskID string) bool {
		if taskID == "" { return false }
		if !canonicalLoaded {
			canonicalRows, canonicalAvailable = operationCanonicalRows(project)
			canonicalLoaded = true
		}
		return canonicalAvailable && operationCanonicalDoneRows(canonicalRows, taskID)
	}
	// Use the same canonical inventory for stage retirement, but require an
	// archived done file and the exact historical assignment. Never infer
	// actual runtime completion from the archive.
	var assignmentList []runtimeobs.Assignment
	var assignmentsLoaded, assignmentsAvailable bool
	archiveRetires := func(taskID, assignmentID, since string) bool {
		if !canonicalLoaded {
			canonicalRows, canonicalAvailable = operationCanonicalRows(project)
			canonicalLoaded = true
		}
		if !canonicalAvailable { return false }
		if !assignmentsLoaded {
			var err error
			assignmentList, err = runtimeobs.ListAssignments(project)
			assignmentsAvailable = err == nil
			assignmentsLoaded = true
		}
		return assignmentsAvailable && operationArchivedAssignmentRetired(canonicalRows,assignmentList,taskID,assignmentID,since,now)
	}
	for i := range stages {
		if completion, ok := completions[stages[i].AttemptID]; ok && !stages[i].Failed {
			stages[i].Stage = "controller_verified_complete"
			stages[i].Since = completion.resolution.CompletedAt
			stages[i].Evidence = "Controller verified backlog completion"
			stages[i].GraceUntil = ""
		}
	}
	// The stage builder includes the latest durable assignment even when
	// that task has subsequently moved to archive. The archive retires only
	// its unbound assignment_pending stage, not any actual handoff failure.
	currentStages:=make([]operationStage,0,len(stages))
	for _,stage:=range stages{
		if stage.Stage=="assignment_pending" && !stage.Failed && stage.AttemptID=="" &&
			stage.Evidence=="latest durable assignment" &&
			archiveRetires(stage.TaskID,stage.AssignmentID,stage.Since) {continue}
		currentStages=append(currentStages,stage)
	}
	stages=currentStages
	journal.Stages = stages
    resolvedIndex := indexResolvedSources(journal)
    // All canonical state checks within this scan use the same inventory.
    canonicalDoing := func(taskID string) bool {
        if !canonicalLoaded {
            canonicalRows, canonicalAvailable = operationCanonicalRows(project)
            canonicalLoaded = true
        }
        if !canonicalAvailable { return false }
        matches := canonicalRows[strings.ToUpper(strings.TrimSpace(taskID))]
        return len(matches) == 1 && matches[0].Location == "active" && matches[0].State == "doing"
    }
    phaseStarted := time.Now()
	signals := map[string]operationSignal{}
	verified := map[string]bool{}
    var hookVerificationDuration, classificationDuration time.Duration
	for _, attempt := range ledger.Attempts {
		if _, ok := verified[attempt.Provider]; !ok {
            verifyStarted := time.Now()
			verified[attempt.Provider] = operationHookVerifier(project, attempt.Provider)
            hookVerificationDuration += time.Since(verifyStarted)
		}
        classifyStarted := time.Now()
        if operationAttemptBlocked(ledger, attempt) { attempt.StateObservationQuality = runtimeobs.ObservationQuality("unknown") }
        signal, classified := classifyOperation(project, attempt, now, verified[attempt.Provider])
        classificationDuration += time.Since(classifyStarted)
		if classified {
			// Retire *unlinked assignment* warnings on a completed task.
// Linked runtime attempts require stronger evidence, since a late
// Hook signal after task completion may be a new problem.
			if signal.alert && signal.incident.Quality=="verification_required" &&
                signal.incident.AttemptID=="" && signal.incident.Kind=="runtime_unknown" &&
                signal.incident.Evidence=="doing assignment has no linked runtime attempt" &&
                canonicalDone(signal.incident.TaskID) {continue}
			// Suppress the same obsolete source on every scan, not only while
			// its first incident is active. Otherwise resolution would recur.
			latestAssignmentStillCanonical := resolvedIndex.latestAssignmentResolved(signal.incident) && canonicalDoing(signal.incident.TaskID)
			if resolvedIndex.alreadyResolved(signal.incident, now) || latestAssignmentStillCanonical || (recoveryPolicies[strings.ToUpper(signal.incident.TaskID)] && latestOperationRecovery(signal.incident, evidenceAttempts, stages, now)) {
				continue
			}
			if stageSuppresses(signal.incident, stages, now) {
				continue
			}
			if operationCompletedUnknown(signal.incident, completions) != nil {
				continue
			}
			signals[signal.key] = signal
		}
	}
    recordMonitorPerf("operation_signal_hook_verification", hookVerificationDuration, len(verified), 0, false, false)
    recordMonitorPerf("operation_signal_classification", classificationDuration, len(ledger.Attempts), 0, false, false)
    recordMonitorPerf("operation_reconcile_signals", time.Since(phaseStarted), len(ledger.Attempts), len(signals), false, false)
    phaseStarted = time.Now()
	// A later observed attempt for the same task is recovery evidence for an
	// earlier terminal episode. Keep both attempts' history, but close the old
	// warning instead of leaving it active forever.
	for _, prior := range ledger.Attempts {
		// A later dispatch/start is not evidence that an actual failure was
		// resolved. Preserve confirmed failure episodes for explicit review.
		if prior.CurrentState == runtimeobs.StateErrored || prior.CurrentState == runtimeobs.StateInterrupted || prior.CurrentState == runtimeobs.StateShutdown {
			continue
		}
		if prior.TaskID == "" || !prior.Terminal || prior.EndedAt == "" {
			continue
		}
		ended, err := time.Parse(time.RFC3339Nano, prior.EndedAt)
		if err != nil {
			continue
		}
		for _, later := range evidenceAttempts {
			if later.AttemptID == prior.AttemptID || !strings.EqualFold(later.TaskID, prior.TaskID) {
				continue
			}
			started, parseErr := time.Parse(time.RFC3339Nano, later.StartedAt)
			if parseErr == nil && started.After(ended) && later.BindingState == runtimeobs.BindingBound && later.StateEvidenceSource == runtimeobs.EvidenceHook && (later.StateObservationQuality == runtimeobs.QualityObserved || later.StateObservationQuality == runtimeobs.QualityAuthoritative) && !later.Terminal {
				delete(signals, "attempt:"+prior.AttemptID)
				break
			}
		}
	}
    // A doing assignment without a linked attempt is an identity gap, not
    // evidence that the assigned Worker died. Only agent/doing membership
    // is needed: never compute the entire WorkloadSnapshot in this monitor.
    workloadStarted := time.Now()
    if ctx, ctxErr := webContext(project, ""); ctxErr == nil {
        if selected, _, selectErr := resolveBacklog(project, ctx, url.Values{}); selectErr == nil && selected != "" {
            if assignments, assignmentErr := backlog.MonitoringAssignments(project, selected); assignmentErr == nil {
                linkedTasks := make(map[string]bool, len(ledger.Attempts))
                for _, attempt := range ledger.Attempts {
                    linkedTasks[strings.ToUpper(attempt.TaskID)] = true
                }
                for id, agent := range assignments {
                    if linkedTasks[strings.ToUpper(id)] || canonicalDone(id) { continue }
                    key := "task:" + id
                    signals[key] = operationSignal{key:key, alert:true, incident:operationIncident{
                        Project:project, TaskID:id, AgentPath:agent,
                        Kind:"runtime_unknown", Quality:"verification_required",
                        Evidence:"doing assignment has no linked runtime attempt",
                        Action:"Controller: 배정 기록과 runtime identity를 대조하세요. Worker 종료를 단정하거나 백로그 상태를 자동 변경하지 마세요.",
                    }}
                }
            }
        }
    }
recordMonitorPerf("operation_monitor_assignments", time.Since(workloadStarted), len(ledger.Attempts), 0, false, false)
	for _, stage := range stages {
        if !operationStageNeedsAttention(stage,now) { continue }
		kind := "handoff_stalled"
		if stage.Failed {
			kind = "handoff_failed"
		}
		key := "stage:" + stage.AssignmentID + ":" + stage.Stage
		if stage.AttemptID != "" {
			key = "attempt:" + stage.AttemptID
			if existing, ok := signals[key]; ok && existing.incident.Kind != "runtime_unknown" && existing.incident.Kind != "no_signal" {
				continue
			}
			if existing, ok := signals[key]; ok && existing.incident.Evidence == "terminal state lacks observed hook evidence" {
				continue
			}
		} else {
			delete(signals, "task:"+stage.TaskID)
		}
		signals[key] = operationSignal{key: key, alert: true, incident: operationIncident{Project: project, TaskID: stage.TaskID, AttemptID: stage.AttemptID, AssignmentID: stage.AssignmentID, Kind: kind, Quality: "verification_required", Evidence: stage.Evidence, LastObservedAt: stage.Since, Action: "Controller: 인계 전달·완료검토 근거와 정체 원인을 확인하세요. 백로그 완료를 자동 추정하지 마세요."}}
	}
	for key, signal := range signals {
		if operationPolicyForIncident(signal.incident, policies) != nil {
			delete(signals, key)
			continue
		}
		if stageSuppresses(signal.incident, stages, now) {
			delete(signals, key)
		}
	}
	if prior, err := time.Parse(time.RFC3339Nano, journal.LastScanAt); err == nil && now.Sub(prior) > operationGapAfter {
		gap := operationIncident{Project: project, Kind: "monitor_gap", Quality: "monitoring_gap",
			Evidence: "web server scan gap; exact session stop time is unknown", LastObservedAt: journal.LastScanAt,
			Action: "Controller: 감시 공백 동안의 세션 상태를 별도 근거로 확인하세요.", RecoveredAt: nowText}
		signals["gap:"+journal.LastScanAt] = operationSignal{key: "gap:" + journal.LastScanAt, incident: gap, alert: true}
	}
    recordMonitorPerf("operation_reconcile_pre_history", time.Since(phaseStarted), len(ledger.Attempts), len(signals), false, false)
    phaseStarted = time.Now()
	active := map[string]int{}
	for i := range journal.Incidents {
		item := &journal.Incidents[i]
		if item.RecoveredAt != "" {
			continue
		}
		if item.Kind=="handoff_stalled" && item.Quality=="verification_required" &&
			item.AttemptID=="" && item.Evidence=="latest durable assignment" &&
			archiveRetires(item.TaskID,item.AssignmentID,item.LastObservedAt){
			item.RecoveredAt=nowText
			item.RecoveryEvidence="exact durable assignment retired by unique canonical archived done record; Worker/runtime completion not inferred"
			delete(signals,item.Key)
			continue
		}
		if stageSuppresses(*item, stages, now) {
			item.RecoveredAt = nowText
			item.RecoveryEvidence = "bounded normal handoff/review grace; runtime evidence unchanged"
			continue
		}
		if at,evidence,recovered:=operationExactAttemptRecovered(*item,evidenceAttempts,now);recovered{
			item.RecoveredAt=at
			item.RecoveryEvidence=evidence
			if signal,ok:=signals[item.Key];ok&&signal.incident.Quality=="verification_required"{delete(signals,item.Key)}
			continue
		}
		if item.Quality=="verification_required" && item.Kind=="runtime_unknown" &&
           item.AttemptID=="" && item.Evidence=="doing assignment has no linked runtime attempt" &&
           canonicalDone(item.TaskID) {
			item.RecoveredAt=nowText
			item.RecoveryEvidence="canonical task is done; unverified session warning no longer actionable, runtime terminal evidence unchanged"
			if signal,ok:=signals[item.Key];ok&&signal.incident.Quality=="verification_required"{delete(signals,item.Key)}
			continue
		}
		if at, recovered := operationEvidenceRecovery(*item, evidenceAttempts, now); recovered {
			item.RecoveredAt = at
			item.RecoveryEvidence = "same assignment has recent observed execution; prior runtime evidence unchanged"
			delete(signals, item.Key)
			continue
		}
		if recoveryPolicies[strings.ToUpper(item.TaskID)] && latestOperationRecovery(*item, evidenceAttempts, stages, now) {
			item.RecoveredAt = nowText
			item.RecoveryEvidence = "latest assignment has observed execution evidence; prior runtime evidence unchanged"
			delete(signals, item.Key)
			continue
		}
		if resolution := operationCompletedUnknown(*item, completions); resolution != nil {
			item.RecoveredAt = nowText
			item.Resolution = resolution
			delete(signals, item.Key)
			continue
		}
		if proof := operationPolicyForIncident(*item, policies); proof != nil {
			item.RecoveredAt = nowText
			item.PolicyResolution = proof
			item.RecoveryEvidence = proof.Reason + "; runtime evidence unchanged"
			delete(signals, item.Key)
			continue
		}
		key := item.Key
		if key == "" && item.AttemptID != "" {
			key = "attempt:" + item.AttemptID
		}
		if key == "" {
			continue
		}
		active[key] = i
		if signal, ok := signals[key]; ok && signal.incident.Kind == item.Kind {
			item.LastObservedAt = signal.incident.LastObservedAt
			delete(signals, key)
		} else if _, present := signals[key]; present {
			// A changed kind at the same attempt key is a new episode.
			item.RecoveredAt = nowText
			delete(active, key)
		} else if item.Kind != "runtime_unknown" {
			item.RecoveredAt = nowText
			delete(active, key)
		}
		// For runtime_unknown, missing a signal is not itself proof of
		// resolution (a sensor may simply have stopped reporting). The exact
		// Hook/canonical checks above retire it when evidence is available.
	}
    recordMonitorPerf("operation_reconcile_history", time.Since(phaseStarted), len(journal.Incidents), 0, false, false)
    phaseStarted = time.Now()
	keys := make([]string, 0, len(signals))
	for key := range signals {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		signal := signals[key]
		journal.NextSequence++
		signal.incident.ID = operationID(project, key, journal.NextSequence)
		signal.incident.Key = key
		signal.incident.DetectedAt = nowText
		signal.incident.Severity = operationIncidentSeverity(signal.incident)
		journal.Incidents = append(journal.Incidents, signal.incident)
	}
    recordMonitorPerf("operation_reconcile_finalize", time.Since(phaseStarted), len(signals), 0, false, false)
    recordMonitorPerf("operation_reconcile", time.Since(started), len(ledger.Attempts), len(journal.Incidents), false, false)
	journal.LastScanAt = nowText
	if !canonicalLoaded { canonicalRows, canonicalAvailable = operationCanonicalRows(project); canonicalLoaded = true }
	journal.ExecutionEvidence = currentExecutionEvidence(project, ledger, now, false)
	reconcileOperationActions(&journal, canonicalRows, canonicalAvailable, now)
    started = time.Now()
    unchanged:=previous.LastScanAt!="" && sameDurableOperationJournal(previous,journal)
    var writeErr error
    if unchanged {
        // No incident/stage change: persist only the scan clock. The
        // heartbeat is tied to the exact baseline journal file metadata.
        writeErr=writeOperationHeartbeat(project,journal.lastPersistedScanAt,nowText)
    }
    if !unchanged || writeErr!=nil {
        // First scan, unreadable heartbeat, or an actual evidence change:
        // always fall back to the canonical full atomic journal write.
        writeErr=writeOperationJournal(project,journal)
        unchanged=false
    }
    recordMonitorPerf("operation_journal_write", time.Since(started), len(journal.Incidents), 0, false, false)
    if unchanged { recordMonitorPerf("operation_journal_write_skipped", time.Since(started), len(journal.Incidents), 0, false, true) }
    if writeErr != nil { return journal, writeErr }
    return journal, nil
}

// Review stages are indexed once instead of searched anew for each historic
// incident. An incident without an attempt ID matches any review for its task.
func operationControllerReviews(stages []operationStage) map[string]map[string]bool {
    indexed := make(map[string]map[string]bool)
    for _, stage := range stages {
        if !stage.ControllerReview { continue }
        task := strings.ToLower(stage.TaskID)
        if indexed[task] == nil { indexed[task] = make(map[string]bool) }
        indexed[task][stage.AttemptID] = true
    }
    return indexed
}

func operationHumanReason(row backlog.Record) (string, string, string, bool) {
	if row.Location != "active" || (row.State != "doing" && row.State != "hold") {
		return "", "", "", false
	}
	owner := row.Fields["대기유형"]
	if owner != "user" && owner != "external" {
		return "", "", "", false
	}
	reason, next := strings.TrimSpace(row.Fields["대기"]), strings.TrimSpace(row.Fields["재개조건"])
	if !operationMeaningfulEvidence(reason) || !operationMeaningfulEvidence(next) {
		return "", "", "", false
	}
	return reason, next, owner, true
}

func operationReasonKey(task, reason string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(reason), " "))
	sum := sha256.Sum256([]byte(strings.ToUpper(task) + "\x00" + normalized))
	return hex.EncodeToString(sum[:])
}

// Canonical human cause episodes outlive Controller/Worker/native changes.
// A collector outage never resolves an episode. Only a readable unique current
// canonical row clearing/changing that cause supplies the resolution boundary.
func reconcileOperationActions(journal *operationJournal, rows map[string][]backlog.Record, available bool, now time.Time) {
	if !available {
		return
	}
	current := map[string]int{}
	stamp := now.UTC().Format(time.RFC3339Nano)
	for i := range journal.Actions {
		item := &journal.Actions[i]
		if item.ResolvedAt != "" {
			continue
		}
		matches := rows[strings.ToUpper(item.TaskID)]
		if len(matches) != 1 {
			continue
		}
		reason, _, _, ok := operationHumanReason(matches[0])
		if !ok || operationReasonKey(item.TaskID, reason) != item.ReasonKey {
			item.ResolvedAt = stamp
			continue
		}
		current[item.ReasonKey] = i
	}
	tasks := make([]string, 0, len(rows))
	for task := range rows {
		tasks = append(tasks, task)
	}
	sort.Strings(tasks)
	for _, task := range tasks {
		matches := rows[task]
		if len(matches) != 1 {
			continue
		}
		row := matches[0]
		reason, next, owner, ok := operationHumanReason(row)
		if !ok {
			continue
		}
		key := operationReasonKey(task, reason)
		index, exists := current[key]
		if !exists {
			journal.NextSequence++
			journal.Actions = append(journal.Actions, operationAction{ID: operationID(journal.Project, "human-action:"+key, journal.NextSequence), TaskID: task, ReasonKey: key, Reason: reason, NextAction: next, Owner: owner, Kind: "intervention", DetectedAt: stamp})
			index = len(journal.Actions) - 1
			current[key] = index
		}
		item := &journal.Actions[index]
		item.NextAction, item.Owner = next, owner
		item.CanonicalSource = row.Path + "@" + row.Mtime
		// Preserve a reference to original source episodes without changing
		// their IDs, timestamps, facts or the independent transport audit.
		seen := map[string]bool{}
		for _, id := range item.SourceIncidentIDs {
			seen[id] = true
		}
		for _, incident := range journal.Incidents {
			if strings.EqualFold(incident.TaskID, task) && incident.ID != "" && !seen[incident.ID] {
				item.SourceIncidentIDs = append(item.SourceIncidentIDs, incident.ID)
				seen[incident.ID] = true
			}
		}
	}
}

func operationActionEligible(action operationAction, rows map[string][]backlog.Record, available bool, evidence map[string]runtimeobs.CurrentExecutionSnapshot) (runtimeobs.CurrentExecutionSnapshot, bool) {
	s, found := evidence[strings.ToUpper(action.TaskID)]
	if !available || action.ResolvedAt != "" || !found || !s.Matched || !s.Fresh || !s.OfficialCurrent || s.FailedStage != "" {
		return s, false
	}
	observed, err := time.Parse(time.RFC3339Nano, s.ObservedAt)
	now := time.Now().UTC()
	if err != nil || observed.IsZero() || observed.After(now) || now.Sub(observed) > 2*time.Minute {
		return s, false
	}
	matches := rows[strings.ToUpper(action.TaskID)]
	if len(matches) != 1 {
		return s, false
	}
	reason, next, owner, ok := operationHumanReason(matches[0])
	if !ok || operationReasonKey(action.TaskID, reason) != action.ReasonKey || next != action.NextAction || owner != action.Owner {
		return s, false
	}
	// A real canonical blocker remains actionable while the exact native is
	// running. Completed work is never made stalled by its old observation.
	if s.State == runtimeobs.StateCompleted || s.State == runtimeobs.StateRuntimeUnknown {
		return s, false
	}
	return s, true
}

func operationActionableIncidents(journal operationJournal) []notify.Event {
    rows, available := operationCanonicalRows(journal.Project)
    events := make([]notify.Event, 0)
	for _, action := range journal.Actions {
		s, eligible := operationActionEligible(action, rows, available, journal.ExecutionEvidence)
		if !eligible {
			continue
		}
		kind := "intervention"
		switch s.State {
		case runtimeobs.StateWaitingApproval:
			kind = "approval"
		case runtimeobs.StateErrored, runtimeobs.StateInterrupted, runtimeobs.StateShutdown:
			kind = "interrupted"
		}
		events = append(events, notify.Event{ID: action.ID, TaskID: action.TaskID, Kind: kind, Title: action.TaskID, Message: action.Reason, ResumeCondition: action.NextAction, At: action.DetectedAt})
    }
    return events
}

func deliverOperationIncidents(project string, journal operationJournal) {
    started := time.Now()
	// Re-read under the same monitor journal lock immediately before handing
	// events to the idempotent transport. A caller's stale scan is no authority
	// to retry a reason that was resolved, changed or reassigned meanwhile.
	operationMu.Lock()
	release, err := lockOperationJournal(project)
	if err != nil {
		operationMu.Unlock()
		return
	}
	locked := true
	unlock := func() {
		if locked {
			release()
			operationMu.Unlock()
			locked = false
		}
	}
	defer unlock()
	current, err := readOperationJournal(project)
	if err != nil {
		return
	}
	previous := snapshotDurableOperationJournal(current)
	rows, available := operationCanonicalRows(project)
	reconcileOperationActions(&current, rows, available, time.Now().UTC())
	candidates := map[string]operationAction{}
	for _, action := range current.Actions {
		if action.ResolvedAt == "" {
			candidates[action.ID] = action
		}
	}
	ledger, err := runtimeobs.BuildLedger(project, 3, time.Now().UTC())
	if err != nil {
		return
	}
	current.ExecutionEvidence = operationExecutionLoader(project, ledger, time.Now().UTC(), true)
	// Official I/O can race canonical resolution or policy/native changes.
	// Reload the same shared pure projection, then retain only unchanged exact
	// identities and execution states. The same attempt can complete or resume
	// during official I/O; its earlier state must not authorize an obsolete
	// action. This is a separate boundary revalidation, not owner inference.
	latest, err := runtimeobs.BuildLedger(project, 3, time.Now().UTC())
	if err != nil {
		return
	}
	check := operationExecutionLoader(project, latest, time.Now().UTC(), false)
	for task, s := range current.ExecutionEvidence {
		other, ok := check[task]
		if !ok || !other.Matched || !reflect.DeepEqual(s.Identity, other.Identity) || s.AttemptID != other.AttemptID || s.State != other.State {
			delete(current.ExecutionEvidence, task)
		}
	}
	freshRows, freshAvailable := operationCanonicalRows(project)
	reconcileOperationActions(&current, freshRows, freshAvailable, time.Now().UTC())
	if !sameDurableOperationJournal(previous, current) {
		if err := writeOperationJournal(project, current); err != nil {
			return
		}
	}
	events := operationActionableIncidents(current)
	stable := events[:0]
	for _, event := range events {
		before, ok := candidates[event.ID]
		if ok && before.Reason == event.Message && before.NextAction == event.ResumeCondition {
			stable = append(stable, event)
		}
	}
	events = stable
	// The transport owns its own durable per-project idempotency lock. Do not
	// hold the global observation lock across an external network response.
	unlock()
    recordMonitorPerf("operation_alert_filter", time.Since(started), len(journal.Incidents), len(events), false, false)
    started = time.Now()
    _ = operationDeliver(project, currentOperationDeliveryEvents(project, events))
    recordMonitorPerf("operation_alert_delivery", time.Since(started), len(events), 0, false, false)
}
func operationProjects(primary string) []string {
	seen := map[string]bool{}
	projects := []string{}
	primaryKnown := false
	managed, err := maintenance.ManagedProjects()
	if err == nil {
		for _, item := range managed {
			if filepath.Clean(item.Path) == filepath.Clean(primary) {
				primaryKnown = true
			}
			// A registry entry may be retained for safe removal history or be
			// explicitly paused.  Neither is an active monitoring target, and
			// scanning it would make a removed/stopped project look live again.
			if !item.Monitoring || item.Presence != "present" || item.Path == "" || seen[item.Path] {
				continue
			}
			seen[item.Path] = true
			projects = append(projects, item.Path)
		}
		// A removed project is no longer managed, but its durable removal
		// history still makes it a known non-target.  Do not resurrect it just
		// because an old Web process still has it as its primary path.
		if !primaryKnown {
			if history, historyErr := maintenance.RemovalHistory(); historyErr == nil {
				for _, item := range history {
					if filepath.Clean(item.Path) == filepath.Clean(primary) {
						primaryKnown = true
						break
					}
				}
			}
		}
	}
	// Preserve the old fallback only for an unregistered primary project.
	// Registered-but-paused/missing and removed projects intentionally stay
	// outside the monitor's collection.
	if primary != "" && !primaryKnown && !seen[primary] && maintenance.ProjectMonitoringAllowed(primary) {
		projects = append(projects, primary)
	}
	sort.Strings(projects)
	return projects
}

// Each active project needs the canonical registration/start/completion feed,
// even when no browser tab is open. The operation scanner already discovers
// registered projects, but its incident delivery covers only runtime alerts.
func ensureOperationNotificationFeed(project string) {
	ctx, err := webContext(project, "")
	if err != nil {
		return
	}
	selected, _, err := resolveBacklog(project, ctx, url.Values{})
	if err != nil {
		return
	}
	ensureDurableAttentionFeed(project, selected)
}

func scanOperationProjects(primary string, now time.Time) {
	scanOperationProjectsWithPriority(primary,now,false)
}

// The first scan after a Web restart is mandatory: it detects downtime and
// preserves operation-gap evidence. Only subsequent periodic scans are best
// effort, allowing an active backlog HTTP request to finish first.
func scanOperationProjectsWithPriority(primary string, now time.Time, background bool) []string {
    projects := operationProjects(primary)
    reconcileAttentionFeedProjects(projects)
    return scanOperationProjectList(projects,now,background)
}

func scanOperationProjectList(projects []string, now time.Time, background bool) []string {
    skippedProjects := []string{}
    for _, project := range projects {
        start := time.Now()
        executed := false
        work := func() {
            executed = true
            ensureOperationNotificationFeed(project)
            journal, err := scanOperationProject(project, now)
            if err == nil {
                deliverOperationIncidents(project, journal)
            }
            // Includes the end-to-end operation monitor and delivery cost.
            recordMonitorPerf("operation_scan", time.Since(start), len(journal.Stages),
                len(journal.Incidents), false, false)
        }
        if background {
            maintenance.TryWithProjectMonitoring(project, work)
        } else {
            maintenance.WithProjectMonitoring(project, work)
        }
        if !executed {
            skippedProjects = append(skippedProjects, project)
            recordMonitorPerf("operation_skipped", time.Since(start), 0, 0, false, true)
        }
    }
    return skippedProjects
}

func collectT3ProjectActivity(ctx stdcontext.Context, primary string, activated, now time.Time, collect func(stdcontext.Context, string, time.Time, time.Time) error) map[string]error {
	projects := operationProjects(primary)
	budget, cancel := stdcontext.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	failed := make(map[string]error)
	if len(projects) == 0 || budget.Err() != nil {
		return failed
	}
	// Rotate the first project so one busy project cannot own the budget.
	first := int(now.Sub(activated)/operationScanInterval) % len(projects)
	for i := range projects {
		if budget.Err() != nil {
			break
		}
		project := projects[(first+i)%len(projects)]
		maintenance.TryWithProjectMonitoring(project, func() {
			if err := collect(budget, project, activated, now); err != nil && budget.Err() == nil {
				failed[project] = err
			}
		})
	}
	return failed
}

func runOperationMonitor(ctx stdcontext.Context, primary string) {
	activated := time.Now().UTC()
	scanOperationProjects(primary, activated)
	previousFailures := make(map[string]string)
	ticker := time.NewTicker(operationScanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			currentFailures := make(map[string]string)
			for project, err := range collectT3ProjectActivity(ctx, primary, activated, now.UTC(), runtimeobs.CollectT3Activity) {
				currentFailures[project] = err.Error()
				if previousFailures[project] != err.Error() {
					fmt.Fprintf(os.Stderr, "T3 Activity collection unavailable for %s: %v\n", project, err)
				}
			}
			previousFailures = currentFailures
			// A busy attention/backlog operation can temporarily hold the
			// shared project monitoring gate. Retry only the skipped targets
			// shortly instead of deferring their observation by a full 15s.
			pending := scanOperationProjectsWithPriority(primary, now.UTC(), true)
			for retry := 0; retry < 6 && len(pending) > 0; retry++ {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
				pending = scanOperationProjectList(pending, time.Now().UTC(), true)
			}
		}
	}
}

func operationSnapshot(primary string) map[string]any {
	projects := []map[string]any{}
	active := []operationIncident{}
	recent := []operationIncident{}
	resolved := []operationIncident{}
	stages := []operationStage{}
	holds, historical, diagnostics := []operationIncident{}, []operationIncident{}, []operationIncident{}
	actions := []operationAction{}
	executionEvidence := []runtimeobs.CurrentExecutionSnapshot{}
	for _, project := range operationProjects(primary) {
		journal, err := readOperationJournal(project)
		if err != nil {
			projects = append(projects, map[string]any{"path": project, "error": err.Error()})
			diagnostics = append(diagnostics, operationIncident{Project: project, Category: operationDiagnostic, Kind: "runtime_unknown", Quality: "verification_required", Evidence: "operations journal unavailable: " + err.Error(), Action: "Controller: 감시 기록을 읽을 수 없습니다. 기록과 읽기 권한을 확인하세요. 실행 종료를 추정하지 마세요."})
			continue
		}
		projects = append(projects, map[string]any{"path": project, "last_scan_at": journal.LastScanAt})
		stages = append(stages, journal.Stages...)
		actions = append(actions, journal.Actions...)
		// Rehydrate read-only diagnostics without persisting observation clocks
		// or policy/native projection into the source incident journal.
		if ledger, ledgerErr := runtimeobs.BuildLedger(project, 3, time.Now().UTC()); ledgerErr == nil {
			journal.ExecutionEvidence = currentExecutionEvidence(project, ledger, time.Now().UTC(), false)
		}
		for _, evidence := range journal.ExecutionEvidence {
			executionEvidence = append(executionEvidence, evidence)
		}
		rows, available := operationCanonicalRows(project)
		for _, incident := range journal.Incidents {
			incident.Category = operationViewCategory(incident, rows, available, time.Now().UTC())
			switch incident.Category {
			case operationHold:
				if matches := rows[strings.ToUpper(incident.TaskID)]; len(matches) == 1 {
					incident.HoldReason = matches[0].Fields["대기"]
					incident.ResumeCondition = matches[0].Fields["재개조건"]
				}
				holds = append(holds, incident)
			case operationHistory:
				historical = append(historical, incident)
			case operationDiagnostic:
				diagnostics = append(diagnostics, incident)
			}
			if (incident.Resolution != nil || incident.RecoveryEvidence != "") && incident.RecoveredAt != "" {
				resolved = append(resolved, incident)
			}
			if incident.RecoveredAt == "" && incident.Kind != "normal_exit" && incident.Category == operationCurrent {
				active = append(active, incident)
			}
			recent = append(recent, incident)
		}
	}
	sort.Slice(recent, func(i, j int) bool { return recent[i].DetectedAt > recent[j].DetectedAt })
	if len(recent) > 50 {
		recent = recent[:50]
	}
	sort.Slice(resolved, func(i, j int) bool { return resolved[i].RecoveredAt > resolved[j].RecoveredAt })
	if len(resolved) > 20 {
		resolved = resolved[:20]
	}
	return map[string]any{"snapshot_at": time.Now().Format(time.RFC3339Nano), "projects": projects, "active": active, "user_holds": holds, "observation_history": historical, "diagnostics": diagnostics, "recent": recent, "resolved_observations": resolved, "stages": stages, "human_actions": actions, "execution_evidence": executionEvidence, "telegram_transport_disabled": notify.TelegramTransportDisabled()}
}
