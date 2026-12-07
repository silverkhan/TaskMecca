//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package orchestration

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestEvidenceOpenKeepsPinnedRootAfterReplacement(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "selected")
	outside := filepath.Join(base, "outside")
	for dir, content := range map[string]string{root: "sanitized", outside: "out-of-root"} {
		if err := os.MkdirAll(filepath.Join(dir, "nested"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "nested", "evidence"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if err := os.Rename(root, filepath.Join(base, "pinned")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	f, err := openEvidenceRelative(fd, "nested/evidence")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || string(data) != "sanitized" {
		t.Fatalf("open followed substitute root: %q, %v", data, err)
	}
	if _, err := OpenSanitizedEvidence(root, "nested/evidence"); err == nil {
		t.Fatal("fresh open followed substituted root")
	}
}

func TestEvidenceOpenRejectsDirectorySubstitutionAndFIFO(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "evidence"), []byte("out-of-root"), 0600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(nested, filepath.Join(root, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, nested); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSanitizedEvidence(root, "nested/evidence"); err == nil {
		t.Fatal("open followed replaced intermediate directory")
	}
	if err := unix.Mkfifo(filepath.Join(root, "fifo"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSanitizedEvidence(root, "fifo"); err == nil {
		t.Fatal("opened nonregular evidence")
	}
}

func TestEvidenceManifestKeepsOneRootAcrossDeclarationAndFiles(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "selected")
	write := func(dir, content string) {
		t.Helper()
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"declarations.json", "input.txt", "result.txt"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(root, "original")
	pinned, err := OpenEvidenceRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer pinned.Close()
	declaration, err := pinned.Open("declarations.json")
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(declaration)
	declaration.Close()
	if err != nil || string(content) != "original" {
		t.Fatalf("declaration=%q err=%v", content, err)
	}
	if err := os.Rename(root, filepath.Join(base, "previous")); err != nil {
		t.Fatal(err)
	}
	write(root, "replacement")
	files := []EvidenceFile{{Kind: "input", Path: "input.txt"}, {Kind: "result", Path: "result.txt"}}
	manifest, err := pinned.BuildManifest("same operation", files)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := BuildEvidenceManifest(root, "same operation", files)
	if err != nil {
		t.Fatal(err)
	}
	for i, file := range manifest.Files {
		if file.SHA256 != manifest.Files[0].SHA256 || file.SHA256 == fresh.Files[i].SHA256 {
			t.Fatalf("wrong root for %s", file.Path)
		}
	}
}
