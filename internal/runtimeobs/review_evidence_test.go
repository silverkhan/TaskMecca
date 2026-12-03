package runtimeobs

import (
	"encoding/json"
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
	marshal := func(completion int64, kind string) []byte {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"thread": map[string]any{"id": a.SessionID, "turns": []any{
			map[string]any{"status": "completed", "startedAt": start.Unix(), "completedAt": completion, "items": []any{
				map[string]any{"type": kind, "phase": "final_answer", "text": rolepolicy.ReviewMarker + string(body)},
			}},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if got, err := workflowNativeReviewFromThread(marshal(end.Unix(), "agentMessage"), a, statement.TaskID, statement.ReportSHA256, end); err != nil || got.Result != statement.Result {
		t.Fatalf("exact completed declaration rejected: %+v %v", got, err)
	}
	for _, raw := range [][]byte{marshal(end.Unix()+1, "agentMessage"), marshal(end.Unix(), "userMessage")} {
		if got, err := workflowNativeReviewFromThread(raw, a, statement.TaskID, statement.ReportSHA256, end); err == nil {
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
