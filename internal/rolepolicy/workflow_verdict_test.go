package rolepolicy

import "testing"

func TestWorkflowVerdictFormattingPreservesMeaning(t *testing.T) {
	for _, phrase := range []struct {
		verdict, withdrawal, partial string
	}{
		{"Verdict: accepted", "I withdraw my verdict.", "I **withdraw** my verdict."},
		{"검수 판정: accepted", "판정을 철회합니다.", "판정을 **철회**합니다."},
	} {
		for _, declaration := range []string{phrase.verdict, "**" + phrase.verdict + "**", "__" + phrase.verdict + "__"} {
			if !WorkflowVerdictMatches(declaration, "accepted") {
				t.Errorf("affirmative declaration lost: %q", declaration)
			}
			for _, withdrawal := range []string{phrase.withdrawal, "**" + phrase.withdrawal + "**", "__" + phrase.withdrawal + "__", phrase.partial,
				"**" + phrase.withdrawal, phrase.withdrawal + "__", "### **" + phrase.withdrawal + "**"} {
				if _, agrees := WorkflowVerdictAgreement(declaration+"\n\n"+withdrawal, "accepted"); agrees {
					t.Errorf("withdrawal lost: %q", withdrawal)
				}
			}
		}
	}
	for _, line := range []string{"Verdict: **accepted", "Verdict: **accepted** or rejected", "**최종 판정**: 보류", "### **Verdict\naccepted", "### 최종 판정__\naccepted"} {
		if WorkflowVerdictMatches(line, "accepted") {
			t.Errorf("ambiguous or malformed declaration verified: %q", line)
		}
	}
}
