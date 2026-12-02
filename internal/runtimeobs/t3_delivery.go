package runtimeobs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// VerifyT3HandoffDelivery reads exact host-owned message metadata. The message
// body is inspected only for the task/handoff marker and is never returned.
func VerifyT3HandoffDelivery(canonical, messageID, task, handoff string, source, target T3Receipt, prepared, now time.Time) error {
	if messageID == "" || task == "" || handoff == "" || source.ThreadID == "" || target.ThreadID == "" || source.ThreadID == target.ThreadID ||
		source.CanonicalProject != canonical || target.CanonicalProject != canonical || target.RunID == "" || prepared.IsZero() {
		return errors.New("exact prepared sender, recipient run and message identity required")
	}
	store, err := localT3Store()
	if err != nil {
		return err
	}
	marker := "TASK_MECCA_HANDOFF " + task + " " + handoff
	query := `SELECT m.created_at, instr(char(10)||replace(coalesce(json_extract(m.payload_json,'$.text'),''),char(13),'')||char(10),char(10)||` +
		sqlLiteral(marker) + `||char(10))>0 AS matches
		FROM orchestration_v2_projection_messages m
		JOIN orchestration_v2_projection_threads sender ON sender.thread_id=json_extract(m.payload_json,'$.senderThreadId')
		JOIN orchestration_v2_projection_threads recipient ON recipient.thread_id=m.thread_id AND recipient.project_id=sender.project_id
		JOIN projection_projects p ON p.project_id=recipient.project_id
		WHERE m.message_id=` + sqlLiteral(messageID) + ` AND m.thread_id=` + sqlLiteral(target.ThreadID) + ` AND m.run_id=` + sqlLiteral(target.RunID) +
		` AND sender.thread_id=` + sqlLiteral(source.ThreadID) + ` AND p.workspace_root=` + sqlLiteral(canonical) +
		` AND m.streaming=0 AND m.role='user' AND json_extract(m.payload_json,'$.creationSource')='mcp'
		  AND sender.deleted_at IS NULL AND recipient.deleted_at IS NULL AND p.deleted_at IS NULL;`
	raw, err := store.query(query)
	if err != nil {
		return fmt.Errorf("native T3 message source unavailable: %w", err)
	}
	var rows []struct {
		CreatedAt string `json:"created_at"`
		Matches   int    `json:"matches"`
	}
	if json.Unmarshal(raw, &rows) != nil || len(rows) != 1 || rows[0].Matches != 1 || strings.TrimSpace(rows[0].CreatedAt) == "" {
		return errors.New("message does not prove delivery of this handoff to its exact recipient run")
	}
	at, err := time.Parse(time.RFC3339Nano, rows[0].CreatedAt)
	sourceStarted, startErr := time.Parse(time.RFC3339Nano, source.StartedAt)
	if err != nil || startErr != nil || at.Before(prepared) || at.Before(sourceStarted) || at.After(now) {
		return errors.New("native message outside exact prepared handoff and sender run")
	}
	return nil
}
