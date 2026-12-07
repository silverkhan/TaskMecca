package orchestration

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidencePagePreservesRawHashAndRuneBoundaries(t *testing.T) {
	source := "가🙂x\r\n"
	wantHash := fmt.Sprintf("%x", sha256.Sum256([]byte(source)))
	var joined strings.Builder
	for offset := int64(0); offset < int64(len(source)); {
		page, err := ReadEvidencePage(strings.NewReader(source), offset, 4)
		if err != nil {
			t.Fatal(err)
		}
		if page.SHA256 != wantHash || page.TotalBytes != int64(len(source)) ||
			len(page.Text) > 4 || page.NextOffset <= offset || !page.Truncated {
			t.Fatalf("unexpected page: %+v", page)
		}
		joined.WriteString(page.Text)
		offset = page.NextOffset
	}
	if joined.String() != source {
		t.Fatal("pages lost original bytes")
	}
	for _, invalid := range []struct {
		source string
		offset int64
	}{
		{source: source, offset: 1},
		{source: source, offset: 100},
		{source: "good\xff"},
	} {
		if _, err := ReadEvidencePage(strings.NewReader(invalid.source), invalid.offset, 4); err == nil {
			t.Fatalf("invalid evidence accepted: %+v", invalid)
		}
	}
}

func TestEvidenceManifestG7G8G9(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files := []EvidenceFile{
		{Kind: "input", Path: "input"},
		{Kind: "environment", Path: "environment"},
		{Kind: "source", Path: "core"},
		{Kind: "adapter", Path: "adapter"},
		{Kind: "boundary", Path: "boundary"},
		{Kind: "product", Path: "product"},
		{Kind: "result", Path: "result"},
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range files {
		write(file.Path, file.Kind+" v1")
	}
	build := func(files []EvidenceFile) EvidenceManifest {
		t.Helper()
		result, err := BuildEvidenceManifest(root, "sanitized reviewed scope", files)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	compare := func(a, b EvidenceManifest) EvidenceComparison {
		t.Helper()
		result, err := CompareEvidenceManifests(a, b)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	initial := build(files)
	same := compare(initial, build(initial.Files))
	if !same.Identical || !same.Complete || same.ReviewAuthority || same.NextAction != "verify_review_authority_freshness_and_coverage" {
		t.Fatalf("G7 immutable proof: %+v", same)
	}
	for _, changed := range []string{"adapter", "boundary", "product"} {
		write(changed, changed+" v2")
	}
	if _, err := BuildEvidenceManifest(root, initial.Scope, initial.Files); err == nil {
		t.Fatal("previous declarations accepted for changed files")
	}
	g8 := compare(initial, build(files))
	if g8.Identical || len(g8.Changed) != 3 || g8.Changed[0].Path != "adapter" ||
		g8.Changed[1].Path != "boundary" || g8.Changed[2].Path != "product" {
		t.Fatalf("G8 changed exposure paths escaped checks: %+v", g8)
	}
	repaired := build(files)
	write("result", "G9 focused checks after repair")
	g9 := compare(repaired, build(files))
	if g9.Identical || len(g9.Changed) != 1 || g9.Changed[0].Path != "result" {
		t.Fatalf("G9 focused proof was treated as the same broad proof: %+v", g9)
	}
	incomplete := build(files[:3])
	if compare(incomplete, incomplete).Complete {
		t.Fatal("partial manifest became complete")
	}
	if err := os.Symlink(filepath.Join(root, "core"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../core", "linked"} {
		if _, err := OpenSanitizedEvidence(root, path); err == nil {
			t.Fatalf("unsafe evidence path accepted: %s", path)
		}
	}
}
