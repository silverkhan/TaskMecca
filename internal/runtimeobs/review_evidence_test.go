package runtimeobs

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/silverkhan/TaskMecca/internal/rolepolicy"
)

func TestA78NativeReviewRequiresActualFinalAssistantResult(t *testing.T) {
	statement := rolepolicy.ReviewStatement{TaskID: "A-78", ReviewerAttemptID: "review-run", ImplementationNativeID: "worker", ReportSHA256: "exact-report", Result: "accepted", Source: rolepolicy.Source{Files: map[string]string{"source.go": "hash"}}}
	encoded, _ := json.Marshal(statement)
	text := rolepolicy.ReviewMarker + string(encoded)
	fixture := func(id, status, kind, phase, body string) []byte {
		b, _ := json.Marshal(map[string]any{"thread": map[string]any{"id": id, "turns": []any{map[string]any{"status": status, "items": []any{map[string]any{"type": kind, "phase": phase, "text": body}}}}}})
		return b
	}
	good := fixture("reviewer", "completed", "agentMessage", "final_answer", text)
	if s, e := nativeReviewFromThread(good, "reviewer", "A-78", "exact-report", "review-run"); e != nil || s.Result != "accepted" {
		t.Fatal(s, e)
	}
	for _, tc := range []struct{ name, id, status, kind, phase, body, task, report string }{
		{"caller-json", "reviewer", "completed", "userMessage", "final_answer", text, "A-78", "exact-report"},
		{"commentary", "reviewer", "completed", "agentMessage", "commentary", text, "A-78", "exact-report"},
		{"unfinished", "reviewer", "inProgress", "agentMessage", "final_answer", text, "A-78", "exact-report"},
		{"other-native", "someone-else", "completed", "agentMessage", "final_answer", text, "A-78", "exact-report"},
		{"other-task", "reviewer", "completed", "agentMessage", "final_answer", text, "B-621", "exact-report"},
		{"other-report", "reviewer", "completed", "agentMessage", "final_answer", text, "A-78", "imported-json"},
		{"duplicate", "reviewer", "completed", "agentMessage", "final_answer", text + "\n" + text, "A-78", "exact-report"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := nativeReviewFromThread(fixture(tc.id, tc.status, tc.kind, tc.phase, tc.body), "reviewer", tc.task, tc.report, "review-run"); e == nil {
				t.Fatal("unproven review accepted")
			}
		})
	}
}

func TestWorkflowNativeReviewRejectsFinalInAnotherTurn(t *testing.T) {
	start := time.Date(2026, 12, 3, 1, 0, 0, 125000000, time.UTC)
	end := start.Add(time.Minute)
	a := Attempt{SessionID: "reviewer", AttemptID: "review-attempt", StateEvidenceSource: EvidenceT3,
		NativeReceipt: &T3Receipt{StartedAt: start.Format(time.RFC3339Nano)}}
	statement := rolepolicy.ReviewStatement{TaskID: "A-111", ReviewerAttemptID: a.AttemptID, ReportSHA256: "report-hash", Result: "needs_changes"}
	body, err := json.Marshal(statement)
	if err != nil {
		t.Fatal(err)
	}
	exact := reviewProviderTurn{id: "native-turn", started: start, completed: end}
	marshal := func(turnID string, completion int64, kind string) []byte {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"thread": map[string]any{"id": a.SessionID, "turns": []any{
			map[string]any{"id": turnID, "status": "completed", "startedAt": start.Unix(), "completedAt": completion, "items": []any{
				map[string]any{"type": kind, "phase": "final_answer", "text": rolepolicy.ReviewMarker + string(body)},
			}},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if got, err := workflowNativeReviewFromThread(marshal("native-turn", end.Unix(), "agentMessage"), a, statement.TaskID, statement.ReportSHA256, exact); err != nil || got.Result != statement.Result {
		t.Fatalf("exact completed declaration rejected: %+v %v", got, err)
	}
	for _, raw := range [][]byte{marshal("native-turn", end.Unix()+1, "agentMessage"), marshal("native-turn", end.Unix(), "userMessage"), marshal("wrong-turn", end.Unix(), "agentMessage")} {
		if got, err := workflowNativeReviewFromThread(raw, a, statement.TaskID, statement.ReportSHA256, exact); err == nil {
			t.Fatalf("foreign final accepted: %+v", got)
		}
	}
}

func TestWorkflowNativeLegacyVerdictIsExplicit(t *testing.T) {
	for _, line := range []string{
		"Verdict: not accepted.",
		"The report previously said accepted.",
		"Verdict: accepted or needs_changes",
		"Verdict: accepted\n판정: needs_changes",
		"Verdict: **accepted** followed by text",
	} {
		if workflowFinalVerdict(line+"\n\n[Report](/fixture/REPORT.md)", "accepted") {
			t.Errorf("ambiguous native verdict trusted: %q", line)
		}
	}
	for _, line := range []string{
		"**Verdict: accepted.**",
		"**Verdict:** **accepted**",
		"판정: **accepted**.",
		"검수 결과는 **accepted**입니다.",
		"**accepted — `887408dd`의 이전 P1 해소를 확인했습니다.**",
	} {
		if !workflowFinalVerdict(line+"\n\n[Report](/fixture/REPORT.md)", "accepted") {
			t.Errorf("explicit native verdict lost: %q", line)
		}
	}
}

func TestWorkflowStructuredReviewPrecedesLegacy(t *testing.T) {
	const commit = "5555555555555555555555555555555555555555"
	const wrong = "6666666666666666666666666666666666666666"
	statement := rolepolicy.ReviewStatement{TaskID: "Z-123", ReviewerAttemptID: "attempt", ReportSHA256: "report-hash", Result: "accepted"}
	encode := func(s rolepolicy.ReviewStatement) string {
		t.Helper()
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		return rolepolicy.ReviewMarker + string(b)
	}
	const link = "\n\n[Report](/fixture/REPORT.md)"
	for _, tc := range []struct {
		name, text              string
		official, valid, legacy bool
	}{
		{"legacy proof", "Verdict: accepted. Reviewed commit " + commit + link, false, false, true},
		{"later pending", "Verdict: accepted. Reviewed commit " + commit + ". Verdict: pending." + link, false, false, false},
		{"later reversal", "Verdict: accepted\n\nVerdict: needs_changes" + link, false, false, false},
		{"later formatted verdict", "Verdict: accepted\n\n**Final verdict**: needs_changes" + link, false, false, false},
		{"later first person pending", "Verdict: accepted\n\nMy final verdict is pending." + link, false, false, false},
		{"official and formatted Korean heading disagree", encode(statement) + "\n\n## **최종 판정**: 보류", true, false, false},
		{"later withdrawal", "Verdict: accepted\n\nI withdraw my acceptance." + link, false, false, false},
		{"different explicit target", "Verdict: accepted. Reviewed commit " + wrong + link, false, false, false},
		{"official statement without prose", encode(statement), true, true, false},
		{"official and prose agree", "Verdict: accepted\n\n" + encode(statement), true, true, false},
		{"official and later prose disagree", encode(statement) + "\n\nVerdict: rejected", true, false, false},
		{"malformed official bars legacy", "Verdict: accepted" + link + "\n" + rolepolicy.ReviewMarker + "{", true, false, false},
		{"duplicate official is ambiguous", encode(statement) + "\n" + encode(statement), true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			finals := WorkflowReviewFinals{tc.text}
			_, present, err := finals.Structured("Z-123", "report-hash", "attempt")
			if present != tc.official || (present && err == nil) != tc.valid {
				t.Fatalf("structured result: marker=%v error=%v", present, err)
			}
			legacy := !present && finals.LegacyMatches("/fixture/REPORT.md", commit, "accepted", true)
			if legacy != tc.legacy {
				t.Fatalf("legacy result verified=%v, want %v", legacy, tc.legacy)
			}
		})
	}
}

func TestG9ReviewFormsRequireExactPublication(t *testing.T) {
	statement := rolepolicy.ReviewStatement{
		TaskID: "B-667", ReviewerAttemptID: "G9", ImplementationNativeID: "impl",
		ReportSHA256: "markdown-report-sha", Result: "accepted",
		Source: rolepolicy.Source{Files: map[string]string{"source.go": "exact"}},
	}
	raw, err := json.Marshal(statement)
	if err != nil {
		t.Fatal(err)
	}
	companion, err := json.Marshal(map[string]json.RawMessage{"TASK_MECCA_REVIEW": raw})
	if err != nil {
		t.Fatal(err)
	}
	reference := rolepolicy.ReviewReference{
		Path: "review.json", SHA256: fmt.Sprintf("%x", sha256.Sum256(companion)),
		ImplementationAttemptID: "impl-attempt", ContractSHA256: strings.Repeat("f", 64),
	}
	pinned, err := json.Marshal(reference)
	if err != nil {
		t.Fatal(err)
	}
	inline := rolepolicy.ReviewMarker + string(raw)
	ref := rolepolicy.ReviewReferenceMarker + string(pinned)
	for _, tc := range []struct {
		name, final, code string
		present, read     bool
	}{
		{name: "prose", final: "Accepted. [Report](review.md)"},
		{name: "unverified attachment link", final: "Accepted. [Declaration](review.json)"},
		{name: "strict inline", final: inline, present: true},
		{name: "pinned artifact", final: ref, present: true, read: true},
		{name: "invalid inline blocks reference", final: "TASK_MECCA_REVIEW {malformed}\n" + ref, code: "exact_native_review_result_missing_or_ambiguous", present: true},
		{name: "duplicate authority", final: inline + "\n" + inline, code: "exact_native_review_result_missing_or_ambiguous", present: true},
		{name: "malformed authoritative inline", final: "TASK_MECCA_REVIEW", code: "review_inline_declaration_invalid", present: true},
		{name: "tab inline alone", final: "TASK_MECCA_REVIEW\t{malformed}", code: "review_inline_declaration_invalid", present: true},
		{name: "tab inline plus authority", final: "TASK_MECCA_REVIEW\t{malformed}\n" + inline, code: "exact_native_review_result_missing_or_ambiguous", present: true},
		{name: "tab reference alone", final: "TASK_MECCA_REVIEW_REF\t{malformed}", code: "review_reference_invalid", present: true},
		{name: "tab reference plus authority", final: "TASK_MECCA_REVIEW_REF\t{malformed}\n" + inline, code: "exact_native_review_result_missing_or_ambiguous", present: true},
		{name: "no separator", final: "TASK_MECCA_REVIEW{malformed}", code: "review_inline_declaration_invalid", present: true},
		{name: "different marker", final: "TASK_MECCA_REVIEW_EXAMPLE {example}"},
		{name: "verdict conflict", final: "Verdict: needs_changes\n" + ref, code: "structured_review_conflicts_with_native_verdict", present: true, read: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := false
			got, pinnedRef, present, err := (WorkflowReviewFinals{tc.final}).Resolve(statement.TaskID, statement.ReportSHA256, statement.ReviewerAttemptID, func(ref rolepolicy.ReviewReference) (rolepolicy.ReviewStatement, error) {
				read = true
				return rolepolicy.DecodeReferencedReview(companion, ref)
			})
			if present != tc.present || read != tc.read || (tc.code == "" && err != nil) || (tc.code != "" && (err == nil || err.Error() != tc.code)) {
				t.Fatalf("present=%v read=%v statement=%+v reference=%+v err=%v", present, read, got, pinnedRef, err)
			}
			if present && err == nil && (got.Result != "accepted" || (tc.read && (pinnedRef == nil || *pinnedRef != reference))) {
				t.Fatalf("incorrect result or reference: %+v %+v", got, pinnedRef)
			}
		})
	}
	for _, input := range []struct{ task, sha, attempt, field string }{
		{"B-2", statement.ReportSHA256, "G9", "task_id"},
		{"B-667", reference.SHA256, "G9", "report_sha256"},
		{"B-667", statement.ReportSHA256, "G8", "reviewer_attempt_id"},
	} {
		_, _, present, err := (WorkflowReviewFinals{ref}).Resolve(input.task, input.sha, input.attempt, func(ref rolepolicy.ReviewReference) (rolepolicy.ReviewStatement, error) {
			return rolepolicy.DecodeReferencedReview(companion, ref)
		})
		rejection, ok := err.(*rolepolicy.ReviewCollectionError)
		if !present || !ok || rejection.Field != input.field {
			t.Fatalf("changed target accepted or wrong diagnosis: %+v, %v", input, err)
		}
	}
}

func TestNativeReviewRequiresUniqueProviderEpisode(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	a := Attempt{SessionID: "reviewer", StateEvidenceSource: EvidenceT3}
	exact := reviewProviderTurn{id: "provider-turn", started: now.Add(-time.Minute), completed: now}
	turn := map[string]any{"id": exact.id, "status": "completed", "startedAt": exact.started.Unix(), "completedAt": exact.completed.Unix()}
	raw, err := json.Marshal(map[string]any{"thread": map[string]any{"id": a.SessionID, "turns": []any{turn, turn}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workflowNativeFinalStatements(raw, a.SessionID, exact); err == nil {
		t.Fatal("two matching provider turns were accepted")
	}
}

func TestT3ReviewProviderTurnUsesExactSourceRelation(t *testing.T) {
	start := time.Date(2026, time.December, 6, 13, 49, 15, 990000000, time.UTC)
	end := time.Date(2026, time.December, 6, 13, 51, 45, 507000000, time.UTC)
	nativeStart := time.Date(2026, time.December, 6, 13, 49, 16, 32000000, time.UTC)
	nativeEnd := end.Truncate(time.Second)
	r := T3Receipt{ThreadID: "t3-thread", RunID: "t3-run", NativeAttemptID: "t3-attempt", StartedAt: start.Format(time.RFC3339Nano)}
	fields := map[string]string{
		"thread_id": r.ThreadID, "run_id": r.RunID, "run_status": "completed",
		"attempt_id": r.NativeAttemptID, "attempt_status": "completed", "native_thread_id": "reviewer",
		"attempt_started": r.StartedAt, "attempt_completed": end.Format(time.RFC3339Nano),
		"turn_status": "completed", "turn_started": nativeStart.Format(time.RFC3339Nano), "turn_completed": nativeEnd.Format(time.RFC3339Nano),
		"turn_driver": "codex", "turn_strength": "strong", "native_turn_id": "observed-provider-turn",
	}
	marshal := func(rows ...map[string]string) []byte {
		t.Helper()
		b, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	got, err := reviewProviderTurnFromRows(marshal(fields), "reviewer", r, end)
	if err != nil || got.id != fields["native_turn_id"] || !got.started.Equal(nativeStart) || got.started.Unix() == start.Unix() {
		t.Fatalf("exact projected turn did not survive different T3 and provider timestamps: %+v %v", got, err)
	}
	for _, tc := range []struct{ field, value string }{
		{"run_id", "unrelated-run"}, {"run_status", "queued"}, {"attempt_id", "old-attempt"},
		{"attempt_status", "running"}, {"turn_status", "running"}, {"native_thread_id", "wrong-thread"},
		{"turn_strength", "weak"}, {"native_turn_id", ""}, {"attempt_completed", end.Add(time.Second).Format(time.RFC3339Nano)},
	} {
		t.Run(tc.field, func(t *testing.T) {
			changed := make(map[string]string, len(fields))
			for key, value := range fields {
				changed[key] = value
			}
			changed[tc.field] = tc.value
			if _, err := reviewProviderTurnFromRows(marshal(changed), "reviewer", r, end); err == nil {
				t.Fatal("inexact source relation accepted")
			}
		})
	}
	for _, bad := range [][]byte{marshal(), marshal(fields, fields)} {
		if _, err := reviewProviderTurnFromRows(bad, "reviewer", r, end); err == nil {
			t.Fatal("missing or ambiguous source relation accepted")
		}
	}
}
