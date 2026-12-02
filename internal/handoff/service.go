package handoff

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/contextlife"
	"github.com/silverkhan/TaskMecca/internal/contractscope"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
 "github.com/silverkhan/TaskMecca/internal/rolepolicy"
)

func Prepare(req PrepareRequest, now time.Time) (PrepareResult, error) {
	req.Project = strings.TrimSpace(req.Project)
	if req.Project == "" {
		req.Project = "."
	}
	req.TaskID = strings.ToUpper(strings.TrimSpace(req.TaskID))
	req.SourceAgentPath = strings.TrimSpace(req.SourceAgentPath)
	req.TargetAgentPath = strings.TrimSpace(req.TargetAgentPath)
	if req.TargetAgentPath == "" {
		req.TargetAgentPath = "/root/controller"
	}
	if req.TaskID == "" {
		return PrepareResult{}, errors.New("task_id is required")
	}
	if req.SourceAgentPath == "" {
		return PrepareResult{}, errors.New("source agent path is required")
	}
	if !validEventType(req.EventType) {
		return PrepareResult{}, fmt.Errorf("unsupported handoff event: %s", req.EventType)
	}

	inspection, err := backlog.Inspect(req.Project, "", req.TaskID)
	if err != nil {
		return PrepareResult{}, err
	}
	if inspection["exists"] != true {
		return PrepareResult{}, fmt.Errorf("task not found: %s", req.TaskID)
	}
	raw, _ := inspection["raw_markdown"].(string)
 policy, _, policyErr := rolepolicy.Load(req.Project, req.TaskID, raw)
 if policyErr != nil { return PrepareResult{}, policyErr }
 if policy != nil && (req.EventType == EventWorkerDone || req.EventType == EventCompletionReport) {
  assessment, e := AssessPolicy(req.Project, req.TaskID, req.SourceAttemptID, req.SourceWorkspace, false, now)
  if e!=nil{return PrepareResult{},e}
  if assessment.ImplementationIdentity.AgentPath!=req.SourceAgentPath{return PrepareResult{},errors.New("source_attempt_path_mismatch")}

 }

	currentContractSHA, err := ContractFingerprint(raw)
	if err != nil {
		return PrepareResult{}, fmt.Errorf("contract fingerprint: %w", err)
	}
	contractSHA := currentContractSHA
	if expected := strings.ToLower(strings.TrimSpace(req.ExpectedContractSHA256)); expected != "" {
		if len(expected) != 64 {
			return PrepareResult{}, errors.New("expected contract sha256 must be 64 hex characters")
		}
		if _, decodeErr := hex.DecodeString(expected); decodeErr != nil {
			return PrepareResult{}, errors.New("expected contract sha256 must be hexadecimal")
		}
		if expected != currentContractSHA {
			matches, _ := contractscope.MatchesFingerprint(raw, expected)
			if !matches {
				return PrepareResult{}, errors.New("contract_changed")
			}
		}
		contractSHA = expected
	}

	contextJSON, contextErr := prepareContext(req, now)
 if contextErr != nil { return PrepareResult{}, contextErr }
 evidence := map[string]string{}
	if contractSHA != currentContractSHA {
		evidence["current_contract_sha256"] = currentContractSHA
	}
	idParts := []string{req.TaskID, string(req.EventType), contractSHA}
	switch req.EventType {
	case EventRegistrationReady:
		auth := "false"
		if req.ExecutionAuthorized {
			auth = "true"
		}
		evidence["execution_authorized"] = auth
		idParts = append(idParts, auth)
	case EventWorkerDone, EventWorkerBlocked, EventCompletionReport:
		if strings.TrimSpace(req.SourceAttemptID) == "" {
			return PrepareResult{}, errors.New("worker event requires --source-attempt")
		}
		if strings.TrimSpace(req.ReportFile) == "" {
			return PrepareResult{}, errors.New("worker event requires --report-file")
		}
		reportPath := req.ReportFile
		if !filepath.IsAbs(reportPath) {
			reportPath = filepath.Join(req.Project, reportPath)
		}
		reportSHA, hashErr := reportFingerprint(reportPath)
		if hashErr != nil {
			return PrepareResult{}, fmt.Errorf("report fingerprint: %w", hashErr)
		}
		evidence["report_sha256"] = reportSHA
		idParts = append(idParts, req.SourceAttemptID, reportSHA)
	default:
		idParts = append(idParts, req.SourceAttemptID)
	}
	handoffID := stableID(idParts...)

	var result PrepareResult
	err = withLock(req.Project, func() error {

		freshInspection, checkErr := backlog.Inspect(req.Project, "", req.TaskID)
		if checkErr != nil {
			return checkErr
		}
		freshRaw, _ := freshInspection["raw_markdown"].(string)
		if freshInspection["exists"] != true {
			return errors.New("task_missing")
		}
		if matches, _ := contractscope.MatchesFingerprint(freshRaw, contractSHA); !matches {
			return errors.New("contract_changed_during_prepare")
		}
		raw = freshRaw
 if _, err := prepareContext(req, now); err != nil { return err }
		ledger, buildErr := buildLedgerUnlocked(req.Project, now)
		if buildErr != nil {
			return buildErr
		}
		if existing, ok := ledger.Handoffs[handoffID]; ok {
			if matches, _ := contractscope.MatchesFingerprint(raw, existing.ContractSHA256); !matches {
				return errors.New("canonical contract changed: existing handoff retarget denied")
			}
			result = PrepareResult{
				HandoffID: handoffID, Duplicate: true, ContractSHA256: existing.ContractSHA256,
				Target: existing.Target, Action: existing.Action,
				RequiresFreshPreflight: existing.RequiresFreshPreflight, Reason: "already_prepared",
			}
			if existing.Applied || existing.Action == ActionReportOnly || (existing.EventType == EventRegistrationReady && !req.ExecutionAuthorized) || existing.ClaimedBy != "" || strings.TrimSpace(req.TargetAttemptID) == "" || (req.TargetAttemptID == existing.Target.AttemptID && existing.Action != ActionHold) {
				return nil
			}

			target, action, fresh, reason, resolveErr := resolveTarget(req.Project, req.TargetAgentPath, req.SourceAttemptID, req.TargetAttemptID, now)
			if resolveErr != nil || !verifiedTargetObservation(req.Project, target, now) || !recoverableRuntimeIdentity(req.Project, existing.Target, target, now) {
				if reason == "" {
					reason = "retarget_identity_not_verified"
				}
				record := Record{HandoffID: handoffID, RecordKind: "retarget_hold", HoldReason: reason, ObservedAt: now.UTC().Format(time.RFC3339Nano)}
				if err := appendRecordUnlocked(req.Project, record); err != nil {
					return err
				}
				result.Action = ActionHold
				result.RequiresFreshPreflight = false
				result.Reason = reason
				return nil
			}
			if target == existing.Target && action == existing.Action && fresh == existing.RequiresFreshPreflight {
				return nil
			}
			record := Record{HandoffID: handoffID, RecordKind: "retargeted", TargetAgentPath: target.AgentPath, TargetAttemptID: target.AttemptID, TargetRuntimeAgentID: target.RuntimeAgentID, TargetRuntimeName: target.RuntimeName, TargetSessionID: target.SessionID, Provider: target.Provider, TargetState: target.State, Action: action, RequiresFreshPreflight: fresh, ObservedAt: now.UTC().Format(time.RFC3339Nano)}
			if err := appendRecordUnlocked(req.Project, record); err != nil {
				return err
			}
			result.Target = target
			result.Action = action
			result.RequiresFreshPreflight = fresh
			result.Reason = "retargeted_verified_runtime_identity"
			return nil
		}

		target := Target{AgentPath: req.TargetAgentPath}
		action := ActionReportOnly
		fresh := false
		reason := "execution_not_authorized"
		if !(req.EventType == EventRegistrationReady && !req.ExecutionAuthorized) {
			var resolveErr error
			target, action, fresh, reason, resolveErr = resolveTarget(
				req.Project, req.TargetAgentPath, req.SourceAttemptID, req.TargetAttemptID, now,
			)
			if resolveErr != nil {
				return resolveErr
			}
		}

		record := Record{
			HandoffID: handoffID, RecordKind: "prepared", EventType: req.EventType,
			TaskID: req.TaskID, ContractSHA256: contractSHA,
			SourceAgentPath: req.SourceAgentPath, SourceAttemptID: req.SourceAttemptID, SourceWorkspace: req.SourceWorkspace, ContextJSON: contextJSON,
			TargetAgentPath: target.AgentPath, TargetAttemptID: target.AttemptID,
			TargetRuntimeAgentID: target.RuntimeAgentID, TargetRuntimeName: target.RuntimeName,
			TargetSessionID: target.SessionID, Provider: target.Provider, TargetState: target.State,
			Action: action, RequiresFreshPreflight: fresh,
			ObservedAt: now.UTC().Format(time.RFC3339Nano), Evidence: evidence,
		}
		if err := appendRecordUnlocked(req.Project, record); err != nil {
			return err
		}
		result = PrepareResult{
			HandoffID: handoffID, Duplicate: false, ContractSHA256: contractSHA,
			Target: target, Action: action, RequiresFreshPreflight: fresh, Reason: reason,
		}
		return nil
	})
	if policy!=nil && (req.EventType==EventWorkerDone || req.EventType==EventCompletionReport) {
  assessed,policyErr:=AssessPolicy(req.Project,req.TaskID,req.SourceAttemptID,req.SourceWorkspace,false,now)
  result.RolePolicy=&assessed.View
  if policyErr!=nil{return result,policyErr}
 }
 return result, err
}

func Claim(project, handoffID, recipient, claimantAttemptID string, now time.Time) (ClaimResult, error) {
	handoffID = strings.TrimSpace(handoffID)
	recipient = strings.TrimSpace(recipient)
	claimantAttemptID = strings.TrimSpace(claimantAttemptID)
	if handoffID == "" || recipient == "" || claimantAttemptID == "" {
		return ClaimResult{}, errors.New("handoff_id, recipient and claimant attempt_id are required")
	}
	var result ClaimResult
	err := withLock(project, func() error {
		ledger, err := buildLedgerUnlocked(project, now)
		if err != nil {
			return err
		}
		row, ok := ledger.Handoffs[handoffID]
		if !ok {
			return fmt.Errorf("handoff not found: %s", handoffID)
		}
		// After a verified transfer, the journal itself is the exact
		// resource-scoped owner fence. Pending CLM generations may still
		// refer to the retired Controller, but cannot reactivate it.
		if recipient == "/root/controller" && row.TransferCount == 0 {
			if err := contextlife.MayClaimController(project, claimantAttemptID); err != nil {
				return err
			}
		}
		result.HandoffID = handoffID
		result.ClaimedBy = row.ClaimedBy
		result.ClaimedAttemptID = row.ClaimedAttemptID
		if row.Applied {
			result.AlreadyApplied = true
			return nil
		}
		if completionEvent(row.EventType) {
 if _, e := checkStoredContext(project, row, claimantAttemptID, now); e != nil { result.ClaimConflict=true; result.Reason=e.Error(); result.RecoveryHint="Preserve original report and collect matching current task/contract/source evidence; do not complete another task."; return nil }
 }
 if row.Action == ActionHold {
			result.ClaimConflict = true
			result.Reason = "handoff_on_hold"
			return nil
		}
		if row.TaskID != "" && row.ContractSHA256 != "" {
			inspection, inspectErr := backlog.Inspect(project, "", row.TaskID)
			if inspectErr != nil {
				return inspectErr
			}
			if inspection["exists"] != true {
				result.ContractChanged = true
				result.Reason = "task_missing"
				return nil
			}
			raw, _ := inspection["raw_markdown"].(string)
   policy,_,policyErr:=rolepolicy.Load(project,row.TaskID,raw)
   if policyErr!=nil{return policyErr}
   if policy!=nil && policy.Operational.NativeID!="" && policy.Operational.NativeID!=row.Target.SessionID {result.ClaimConflict=true;result.Reason="operational_owner_native_mismatch";result.RecoveryHint="Verify the actual operational owner and update the scoped contract policy.";return nil}
   if policy!=nil && (row.EventType==EventWorkerDone || row.EventType==EventCompletionReport) {
    assessed,e:=AssessPolicy(project,row.TaskID,row.SourceAttemptID,row.SourceWorkspace,false,now);result.RolePolicy=&assessed.View
    if e!=nil{result.ClaimConflict=true;result.Reason=e.Error();result.RecoveryHint=assessed.ResumeWhen;return nil}
   }

			currentSHA, hashErr := ContractFingerprint(raw)
			if hashErr != nil {
				return hashErr
			}
			result.CurrentContractSHA256 = currentSHA
			if currentSHA != row.ContractSHA256 {
				matches, exhaustive := contractscope.MatchesFingerprint(raw, row.ContractSHA256)
				if !matches {
					result.ContractChanged = true
					result.Reason = "contract_changed"
					if !exhaustive {
						result.Reason = "legacy_check_state_unverified"
					}
					return nil
				}
				result.ContractCompatibility = "acceptance_check_state_only"
			}
		}
		if row.Target.AgentPath != "" && row.Target.AgentPath != recipient {
			result.ClaimConflict = true
			result.Reason = "claimant_path_mismatch"
			return nil
		}
		if row.Target.AttemptID != "" && row.Target.AttemptID != claimantAttemptID {
			result.ClaimConflict = true
			result.Reason = "claimant_attempt_mismatch"
			if row.ClaimedBy == "" {
				result.RecoveryHint = "unclaimed: inspect the handoff and verify the resumed native Controller runtime; rerun handoff prepare for the same task/event/contract/authorization with --target-attempt CURRENT_ATTEMPT, then deliver and claim the original handoff ID; do not transfer or create a new authorization"
			} else {
				result.RecoveryHint = "claimed: inspect the exact prior claimed Controller attempt and current runtime; use handoff transfer --from-attempt OLD --to-attempt NEW --evidence PROOF only after owner/contract/runtime verification; do not rerun unclaimed retarget or forge a claim"
			}
			return nil
		}
		if row.ClaimedBy != "" {
			if row.ClaimedBy == recipient && row.ClaimedAttemptID == claimantAttemptID {
				result.AlreadyClaimed = true
			} else {
				result.ClaimConflict = true
				result.Reason = "claimed_by_other_runtime_attempt"
			}
			return nil
		}
		if err := verifyCurrentReceiptTarget(project, row.Target, now); err != nil {
			result.ClaimConflict = true
			result.Reason = err.Error()
			return nil
		}
		record := Record{
			HandoffID: handoffID, RecordKind: "claimed", ClaimedBy: recipient, ClaimedAttemptID: claimantAttemptID,
			ObservedAt: now.UTC().Format(time.RFC3339Nano),
		}
		if err := appendRecordUnlocked(project, record); err != nil {
			return err
		}
		result.Claimed = true
		result.ClaimedBy = recipient
		result.ClaimedAttemptID = claimantAttemptID
		return nil
	})
	return result, err
}

// Mark preserves historical call sites for never-transferred handoffs. A
// transferred handoff MUST specify its current exact owner with MarkAs.
func Mark(project, handoffID, step, resultValue, evidence string, now time.Time) (MarkResult, error) {
	return MarkAs(project, handoffID, step, resultValue, evidence, "", now)
}

func MarkAs(project, handoffID, step, resultValue, evidence, claimantAttemptID string, now time.Time) (MarkResult, error) {
	return markAs(project, handoffID, step, resultValue, evidence, claimantAttemptID, now, nil)
}

func markAs(project, handoffID, step, resultValue, evidence, claimantAttemptID string, now time.Time, authorize func(Handoff) error) (MarkResult, error) {
	handoffID = strings.TrimSpace(handoffID)
	step = strings.ToLower(strings.TrimSpace(step))
	resultValue = strings.ToLower(strings.TrimSpace(resultValue))
	if handoffID == "" || step == "" {
		return MarkResult{}, errors.New("handoff_id and step are required")
	}
	if resultValue != "ok" && resultValue != "failed" && resultValue != "unknown" {
		return MarkResult{}, errors.New("result must be one of: ok, failed, unknown")
	}
	if step == "dispatch" && authorize == nil {
		if source, err := runtimeobs.StaffedCollectionSource(project); err != nil {
			return MarkResult{}, err
		} else if source != "" {
			return MarkResult{}, errors.New("staffed dispatch requires exact sender and handoff authorization")
		}
	}
	var result MarkResult
	err := withLock(project, func() error {
		ledger, err := buildLedgerUnlocked(project, now)
		if err != nil {
			return err
		}
		row, ok := ledger.Handoffs[handoffID]
		if !ok {
			return fmt.Errorf("handoff not found: %s", handoffID)
		}
		result = MarkResult{HandoffID: handoffID, Step: step, Result: resultValue, Applied: row.Applied}
		// Prevent the old attempt (or unscoped legacy command) from writing
		// ANY step after an ownership transfer, including applied.
		if row.TransferCount > 0 && (claimantAttemptID == "" || row.ClaimedAttemptID != claimantAttemptID) {
			return errors.New("transferred handoff requires --source-attempt matching current claimant")
		}
		if claimantAttemptID != "" && row.ClaimedAttemptID != "" && row.ClaimedAttemptID != claimantAttemptID {
			return errors.New("handoff mark denied: claimant attempt mismatch")
		}
		if authorize != nil {
			if err := authorize(row); err != nil {
				return err
			}
		}

  if row.Applied && step == "applied" && resultValue == "ok" { result.Duplicate=true; return nil }
  if resultValue == "ok" && (step == "acceptance" || step == "applied") {
   if completionEvent(row.EventType) {
    current := claimantAttemptID; if current == "" { current = row.ClaimedAttemptID }; if current == "" { return errors.New("completion_current_claimant_required") }; if _, e := checkStoredContext(project,row,current,now); e != nil { return e }; if step == "applied" && row.Steps["acceptance"].Result != "ok" { return errors.New("completion_acceptance_required_before_applied") }
   }
   checked, policyErr := acceptancePolicyEvidence(project, row, step, evidence, now)
   if policyErr != nil { return policyErr }; evidence = checked
  }
appendCheckedRecord:=func(record Record)error{
   if resultValue=="ok" && (step=="acceptance" || step=="applied") {
    return rolepolicy.WithDecisionReadLease(project,func()error{
     if e:=validateAcceptanceEvidenceCurrent(project,row,evidence,now);e!=nil{return e}
     return appendRecordUnlocked(project,record)
    })
   }
   return appendRecordUnlocked(project,record)
  }
		if step == "applied" {
			if row.Applied {
				result.Duplicate = true
				result.Applied = true
				return nil
			}
			if resultValue != "ok" {
				return errors.New("applied step only accepts result=ok")
			}
			if row.ClaimedBy == "" || row.ClaimedAttemptID == "" {
				return errors.New("handoff cannot be marked applied before claim")
			}
			record := Record{
				HandoffID: handoffID, RecordKind: "applied", Step: step, Result: resultValue,
				ObservedAt: now.UTC().Format(time.RFC3339Nano), Evidence: detailEvidence(evidence),
			}
			if err := appendCheckedRecord(record); err != nil {
				return err
			}
			result.Applied = true
			return nil
		}
		if existing, exists := row.Steps[step]; exists {
			if existing.Result == resultValue && existing.Evidence == strings.TrimSpace(evidence) {
				result.Duplicate = true
				return nil
			}
			return fmt.Errorf("step %s already recorded as %s; do not overwrite handoff evidence", step, existing.Result)
		}
		kind := "step_unknown"
		if resultValue == "ok" {
			kind = "step_succeeded"
		}
		if resultValue == "failed" {
			kind = "step_failed"
		}
		record := Record{
			HandoffID: handoffID, RecordKind: kind, Step: step, Result: resultValue,
			ObservedAt: now.UTC().Format(time.RFC3339Nano), Evidence: detailEvidence(evidence),
		}
		if err := appendCheckedRecord(record); err != nil {
			return err
		}
		return nil
	})
	return result, err
}

func Reconcile(project string, now time.Time) (Ledger, error) {
	ledger, err := BuildLedger(project, now)
	if err != nil {
		return Ledger{}, err
	}
	for id, row := range ledger.Handoffs {
		if row.Applied {
			continue
		}
		if dispatch, ok := row.Steps["dispatch"]; ok && dispatch.Result != "ok" {
			ledger.Findings = append(ledger.Findings, Finding{
				Severity: "warning", Code: "dispatch_" + dispatch.Result, HandoffID: id,
				Message: "handoff dispatch is not confirmed successful",
			})
			continue
		}
		if row.ClaimedBy != "" {
			ledger.Findings = append(ledger.Findings, Finding{
				Severity: "info", Code: "claimed_not_applied", HandoffID: id,
				Message: "handoff was claimed but has not been marked applied",
			})
		} else {
			ledger.Findings = append(ledger.Findings, Finding{
				Severity: "info", Code: "pending_handoff", HandoffID: id,
				Message: "handoff is prepared and awaiting delivery or claim",
			})
		}
	}
	return ledger, nil
}

func validEventType(value EventType) bool {
	switch value {
	case EventRegistrationReady, EventWorkerDone, EventWorkerBlocked, EventUserDecisionRequired, EventCompletionReport:
		return true
	default:
		return false
	}
}

func stableID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "handoff-" + hex.EncodeToString(sum[:])[:20]
}

// sameVerifiedRuntimeIdentity permits an attempt change only when both
// attempts are tied to the same provider session and runtime agent. An agent
// path alone is not sufficient authority to retarget a handoff.
func sameVerifiedRuntimeIdentity(previous, next Target) bool {
	return strings.TrimSpace(previous.AgentPath) != "" &&
		previous.AgentPath == next.AgentPath &&
		strings.TrimSpace(previous.Provider) != "" &&
		strings.EqualFold(previous.Provider, next.Provider) &&
		strings.TrimSpace(previous.SessionID) != "" &&
		previous.SessionID == next.SessionID &&
		strings.TrimSpace(previous.RuntimeAgentID) != "" &&
		previous.RuntimeAgentID == next.RuntimeAgentID
}

func detailEvidence(value string) map[string]string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return map[string]string{"detail": value}
}

// A pending dispatch has no provider/session yet. Recover it only through the
// same immutable runtime ID and its now-verified T3 native session. The original
// attempt must still exist; a path/name is never sufficient.
func recoverableRuntimeIdentity(project string, previous, next Target, now time.Time) bool {
	if sameVerifiedRuntimeIdentity(previous, next) {
		return true
	}
	if previous.AgentPath != next.AgentPath || previous.RuntimeAgentID == "" || previous.RuntimeAgentID != next.RuntimeAgentID || previous.Provider != "" || previous.SessionID != "" {
		return false
	}
	ledger, err := runtimeobs.BuildLedger(project, 20, now)
	if err != nil {
		return false
	}
	var old, current *runtimeobs.Attempt
	for i := range ledger.Attempts {
		a := &ledger.Attempts[i]
		if a.AttemptID == previous.AttemptID {
			old = a
		}
		if a.AttemptID == next.AttemptID {
			current = a
		}
	}
	if old == nil || current == nil || old.BindingState != runtimeobs.BindingBound || old.AgentPath != previous.AgentPath || old.RuntimeAgentID != previous.RuntimeAgentID || current.BindingState != runtimeobs.BindingBound || !runtimeobs.HasObservedExecution(*current) {
		return false
	}
	if current.StateEvidenceSource == runtimeobs.EvidenceHook && old.AttemptID == current.AttemptID {
		return old.Provider == next.Provider && old.SessionID == next.SessionID
	}
	return current.NativeReceipt != nil && old.Provider == next.Provider && old.SessionID == next.SessionID && current.SessionID == next.RuntimeAgentID && runtimeobs.VerifyT3Attempt(*current, now) == nil
}
func verifyCurrentReceiptTarget(project string, target Target, now time.Time) error {
	ledger, err := runtimeobs.BuildLedger(project, 20, now)
	if err != nil {
		return err
	}
	for _, a := range ledger.Attempts {
		if a.AttemptID == target.AttemptID && a.StateEvidenceSource == runtimeobs.EvidenceT3 {
			if a.BindingState != runtimeobs.BindingBound || a.AgentPath != target.AgentPath || a.Provider != target.Provider || a.SessionID != target.SessionID || a.RuntimeAgentID != target.RuntimeAgentID || a.Terminal || a.CurrentState != runtimeobs.StateRunning {
				return errors.New("target_identity_changed")
			}
			return runtimeobs.VerifyT3Attempt(a, now)
		}
	}
	return nil
}

func verifiedTargetObservation(project string, target Target, now time.Time) bool {
	ledger, err := runtimeobs.BuildLedger(project, 20, now)
	if err != nil {
		return false
	}
	for _, a := range ledger.Attempts {
		if a.AttemptID == target.AttemptID {
			return a.BindingState == runtimeobs.BindingBound && a.AgentPath == target.AgentPath && a.Provider != "" && a.SessionID != "" && a.RuntimeAgentID != "" && runtimeobs.HasObservedExecution(a)
		}
	}
	return false
}
