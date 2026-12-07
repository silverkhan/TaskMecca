package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/silverkhan/TaskMecca/internal/orchestration"
)

func TestOrchestrationEvidenceCLI(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(action string, args ...string) (int, string) {
		t.Helper()
		var out, stderr bytes.Buffer
		flags := []string{"evidence", action, "--root", root}
		code := runOrchestrationCLI(append(flags, args...), &out, &stderr)
		if code != 0 {
			t.Log(stderr.String())
		}
		return code, out.String()
	}
	put("sample", "🙂data")
	if code, text := run("page", "--file", "sample"); code == 0 || text != "" {
		t.Fatal("read unstated evidence")
	}
	code, text := run("page", "--file", "sample", "--sanitized", "--max-bytes", "4")
	var page orchestration.EvidencePage
	if code != 0 || json.Unmarshal([]byte(text), &page) != nil || page.Text != "🙂" || page.NextOffset != 4 {
		t.Fatalf("unexpected page: %s", text)
	}
	put("declaration", `{"version":1,"scope":"fixture","files":[{"kind":"source","path":"sample"}]}`)
	code, text = run("manifest", "--declaration", "declaration", "--sanitized")
	if code != 0 {
		t.Fatal("manifest failed")
	}
	put("first", text)
	put("final", text)
	code, text = run("compare", "--first", "first", "--current", "final", "--sanitized")
	var comparison orchestration.EvidenceComparison
	if code != 0 || json.Unmarshal([]byte(text), &comparison) != nil || !comparison.Identical || comparison.ReviewAuthority {
		t.Fatalf("unexpected comparison: %s", text)
	}
	put("sample", "changed")
	if code, text := run("page", "--file", "sample", "--sanitized", "--sha256", page.SHA256); code == 0 || text != "" {
		t.Fatal("exported a page from a changed original")
	}
	if code, _ := run("compare", "--first", "first", "--current", "final", "--sanitized"); code == 0 {
		t.Fatal("claimed that changed files still match the final manifest")
	}
}
