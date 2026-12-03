package handoffjournal

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func JournalPath(project string) string {
	return filepath.Join(project, "_task_mecca", ".runtime", "handoffs", "events.jsonl")
}
func BuildLedger(project string, now time.Time) (Ledger, error) {
	return buildLedger(project, now, false)
}

// BuildLedgerAsOf replays handoff transitions only through the cutoff.
// The next excluded timestamp lets a caller bound cache reuse.
func BuildLedgerAsOf(project string, now time.Time) (Ledger, time.Time, error) {
	return buildLedgerBefore(project, now, true)
}

func buildLedger(project string, now time.Time, asOf bool) (Ledger, error) {
	ledger, _, err := buildLedgerBefore(project, now, asOf)
	return ledger, err
}

func buildLedgerBefore(project string, now time.Time, asOf bool) (Ledger, time.Time, error) {
	var next time.Time
	out := Ledger{
		Version: 1, GeneratedAt: now.UTC().Format(time.RFC3339Nano),
		JournalPath: JournalPath(project), Handoffs: map[string]Handoff{}, Findings: []Finding{},
	}
	f, err := os.Open(out.JournalPath)
	if errors.Is(err, os.ErrNotExist) {
		return out, next, nil
	}
	if err != nil {
		return out, next, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		var record Record
		if err := json.Unmarshal([]byte(raw), &record); err != nil {
			out.Findings = append(out.Findings, Finding{
				Severity: "warning", Code: "invalid_record_line",
				Message: fmt.Sprintf("handoff journal line %d is invalid JSON: %v", line, err),
			})
			continue
		}
		if asOf {
			at, err := time.Parse(time.RFC3339Nano, record.ObservedAt)
			if err != nil {
				out.Findings = append(out.Findings, Finding{Severity: "warning", Code: "invalid_record_time", HandoffID: record.HandoffID, Message: "handoff record has no parseable observation time"})
				continue
			}
			if at.After(now) {
				if next.IsZero() || at.Before(next) {
					next = at
				}
				continue
			}
		}
		if strings.TrimSpace(record.HandoffID) == "" {
			out.Findings = append(out.Findings, Finding{
				Severity: "warning", Code: "missing_handoff_id",
				Message: fmt.Sprintf("handoff journal line %d has no handoff_id", line),
			})
			continue
		}
		row := out.Handoffs[record.HandoffID]
		if row.HandoffID == "" {
			row = Handoff{HandoffID: record.HandoffID, Steps: map[string]StepState{}}
		}
		if row.Steps == nil {
			row.Steps = map[string]StepState{}
		}
		row.RecordCount++
		switch record.RecordKind {
		case "prepared":
			row.EventType = record.EventType
			row.TaskID = record.TaskID
			row.ContractSHA256 = record.ContractSHA256
			row.SourceAgentPath = record.SourceAgentPath
			row.SourceAttemptID = record.SourceAttemptID
 row.SourceWorkspace = record.SourceWorkspace
 row.ContextJSON = record.ContextJSON
			row.Target = Target{
				AgentPath: record.TargetAgentPath, AttemptID: record.TargetAttemptID,
				RuntimeAgentID: record.TargetRuntimeAgentID, RuntimeName: record.TargetRuntimeName,
				SessionID: record.TargetSessionID, Provider: record.Provider, State: record.TargetState,
			}
			row.Action = record.Action
			row.RequiresFreshPreflight = record.RequiresFreshPreflight
			if row.PreparedAt == "" {
				row.PreparedAt = record.ObservedAt
			}
		case "retargeted":
			row.Target = Target{AgentPath: record.TargetAgentPath, AttemptID: record.TargetAttemptID, RuntimeAgentID: record.TargetRuntimeAgentID, RuntimeName: record.TargetRuntimeName, SessionID: record.TargetSessionID, Provider: record.Provider, State: record.TargetState}
			row.Action = record.Action
			row.RequiresFreshPreflight = record.RequiresFreshPreflight
		case "retarget_hold":
			row.Action = ActionHold
		case "claimed":
			if row.ClaimedBy == "" {
				row.ClaimedBy = record.ClaimedBy
				row.ClaimedAttemptID = record.ClaimedAttemptID
				row.ClaimedAt = record.ObservedAt
			}
		case "claim_transferred":
            // Append-only compare-and-swap fold. Original Claim, approval,
            // contract and all earlier review steps remain in the journal.
            if row.Applied || row.ClaimedBy != "/root/controller" ||
               row.ClaimedAttemptID == "" || row.ClaimedAttemptID != record.PreviousClaimedAttemptID ||
               row.Target.AgentPath != "/root/controller" ||
               (row.Target.AttemptID != "" && row.Target.AttemptID != record.PreviousClaimedAttemptID) ||
               record.ClaimedBy != "/root/controller" || record.ClaimedAttemptID == "" ||
               record.ClaimedAttemptID != record.TargetAttemptID ||
               record.ClaimedAttemptID == record.PreviousClaimedAttemptID ||
               record.TargetAgentPath != "/root/controller" || record.Provider == "" ||
               record.TargetSessionID == "" || record.TargetRuntimeAgentID == "" {
                out.Findings=append(out.Findings,Finding{Severity:"warning",Code:"invalid_claim_transfer",HandoffID:record.HandoffID,Message:"claim transfer did not match the preceding owner; ignored"})
                break
            }
            row.Target=Target{AgentPath:record.TargetAgentPath,AttemptID:record.TargetAttemptID,RuntimeAgentID:record.TargetRuntimeAgentID,RuntimeName:record.TargetRuntimeName,SessionID:record.TargetSessionID,Provider:record.Provider,State:record.TargetState}
            row.ClaimedAttemptID=record.ClaimedAttemptID
            row.ClaimedBy=record.ClaimedBy
            row.TransferCount++
            row.LastTransferFrom=record.PreviousClaimedAttemptID
            row.LastTransferredAt=record.ObservedAt
            row.Action=record.Action
            row.RequiresFreshPreflight=record.RequiresFreshPreflight
		case "redispatched":
			if row.PreparedAt == "" || row.Applied || row.Target.AttemptID == "" || row.Target.AttemptID != record.TargetAttemptID ||
			   record.Evidence["detail"] == "" || row.Steps["dispatch"].Result != "ok" {
				out.Findings = append(out.Findings, Finding{Severity:"warning", Code:"invalid_redispatch", HandoffID:record.HandoffID, Message:"redispatch did not match active target and original successful dispatch; ignored"})
				break
			}
			found := false
			for _, prior := range row.Redispatches { if prior.TargetAttemptID == record.TargetAttemptID && prior.Evidence == record.Evidence["detail"] { found = true; break } }
			if !found {
				row.Redispatches = append(row.Redispatches, RedispatchEvidence{TargetAttemptID:record.TargetAttemptID, Evidence:record.Evidence["detail"], ObservedAt:record.ObservedAt})
				row.RedispatchCount++
			}
		case "step_succeeded", "step_failed", "step_unknown":
			if _, exists := row.Steps[record.Step]; !exists {
				row.Steps[record.Step] = StepState{
					Result: record.Result, Evidence: record.Evidence["detail"], ObservedAt: record.ObservedAt,
				}
			}
		case "applied":
			row.Applied = true
			if row.AppliedAt == "" {
				row.AppliedAt = record.ObservedAt
			}
		default:
			out.Findings = append(out.Findings, Finding{
				Severity: "warning", Code: "unknown_record_kind", HandoffID: record.HandoffID,
				Message: "unknown handoff record kind: " + record.RecordKind,
			})
		}
		out.Handoffs[record.HandoffID] = row
	}
	if err := scanner.Err(); err != nil {
		return out, next, err
	}
	for id, row := range out.Handoffs {
		row.DeliveryStatus = "not_confirmed"
		if dispatch,ok:=row.Steps["dispatch"]; ok { row.DeliveryStatus = "dispatch_"+dispatch.Result }
		if row.RedispatchCount>0 { row.DeliveryStatus = "redispatch_confirmed" }
		row.ClaimStatus = "pending"
		if row.ClaimedBy!="" { row.ClaimStatus = "claimed" }
		out.Handoffs[id]=row
	}
	sort.SliceStable(out.Findings, func(i, j int) bool {
		if out.Findings[i].Severity != out.Findings[j].Severity {
			return out.Findings[i].Severity < out.Findings[j].Severity
		}
		return out.Findings[i].Code < out.Findings[j].Code
	})
	return out, next, nil
}
