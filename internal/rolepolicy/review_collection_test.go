package rolepolicy

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedReviewReferenceRequiresExactCompanionBytes(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "review.md")
	companion := filepath.Join(dir, "review.json")
	raw := []byte(`{"TASK_MECCA_REVIEW":{"task_id":"B-667","report_sha256":"separate-report-digest"}}`)
	ref := ReviewReference{Path: "review.json", SHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}
	if err := os.WriteFile(companion, raw, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadReviewReference(report, ref)
	if err != nil || got.TaskID != "B-667" || got.ReportSHA256 == ref.SHA256 {
		t.Fatalf("wrong declaration or conflated digests: %+v, %v", got, err)
	}
	for _, path := range []string{"../review.json", "nested/review.json", "/review.json", "other.json", "review.md"} {
		altered := ReviewReference{Path: path, SHA256: ref.SHA256}
		if _, err := ReadReviewReference(report, altered); err == nil {
			t.Fatalf("unlinked path %q accepted", path)
		}
	}
	if err := os.WriteFile(companion, append(raw, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReviewReference(report, ref); err == nil || err.Error() != "review_reference_sha256_mismatch" {
		t.Fatalf("mutated companion: %v", err)
	}
	if err := os.Remove(companion); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(other, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, companion); err != nil {
		t.Skipf("fixture symlink unavailable: %v", err)
	}
	if _, err := ReadReviewReference(report, ref); err == nil {
		t.Fatal("linked companion outside the report directory accepted")
	}
}

func TestReviewDeclarationStrictJSON(t *testing.T) {
	for _, body := range []string{
		`{"task_id":"A-1","task_id":"A-2"}`,
		`{"task_id":"A-1","TASK_ID":"A-2"}`,
		`{"task_id":"A-1","foreign":"field"}`,
		`{"task_id":"A-1"} {}`,
		`{"source":{"files":{"x":"first","x":"second"}}}`,
		"{\"task_id\":\"" + string([]byte{0xff}) + "\"}",
	} {
		if _, err := DecodeReviewStatement([]byte(body)); err == nil {
			t.Fatalf("ambiguous declaration accepted: %q", body)
		}
	}
	body := []byte(`{"source":{"files":{"X":"first","x":"second"}}}`)
	if _, err := DecodeReviewStatement(body); err != nil {
		t.Fatalf("case-sensitive file paths rejected: %v", err)
	}
	oversize := []byte(strings.Repeat(" ", MaxReviewDeclarationBytes+1))
	ref := ReviewReference{SHA256: fmt.Sprintf("%x", sha256.Sum256(oversize))}
	if _, err := DecodeReferencedReview(oversize, ref); err == nil {
		t.Fatal("oversized reference accepted")
	}
}
