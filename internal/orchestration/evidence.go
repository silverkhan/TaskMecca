package orchestration

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxEvidencePageBytes = 64 * 1024

type EvidencePage struct {
	SHA256     string `json:"sha256"`
	TotalBytes int64  `json:"total_bytes"`
	Offset     int64  `json:"offset"`
	NextOffset int64  `json:"next_offset"`
	Text       string `json:"text"`
	Truncated  bool   `json:"truncated"`
}

// ReadEvidencePage hashes the entire original input, including bytes before
// and after the returned page. Offsets are UTF-8 byte boundaries.
func ReadEvidencePage(r io.Reader, offset int64, limit int) (EvidencePage, error) {
	if offset < 0 || limit < utf8.UTFMax || limit > MaxEvidencePageBytes {
		return EvidencePage{}, fmt.Errorf("offset must be nonnegative and page size must be %d–%d bytes", utf8.UTFMax, MaxEvidencePageBytes)
	}
	hash := sha256.New()
	reader := bufio.NewReader(io.TeeReader(r, hash))
	page := EvidencePage{Offset: offset, NextOffset: offset}
	var out strings.Builder
	var pageFull bool
	for {
		char, size, err := reader.ReadRune()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return EvidencePage{}, err
		}
		if char == utf8.RuneError && size == 1 {
			return EvidencePage{}, errors.New("evidence text is not valid UTF-8")
		}
		start := page.TotalBytes
		page.TotalBytes += int64(size)
		if start < offset {
			if page.TotalBytes > offset {
				return EvidencePage{}, errors.New("offset is inside a UTF-8 character")
			}
			continue
		}
		pageFull = pageFull || out.Len()+size > limit
		if !pageFull {
			out.WriteRune(char)
			page.NextOffset = page.TotalBytes
		}
	}
	if offset > page.TotalBytes {
		return EvidencePage{}, errors.New("offset exceeds original evidence size")
	}
	page.Text = out.String()
	page.SHA256 = hex.EncodeToString(hash.Sum(nil))
	page.Truncated = offset != 0 || page.NextOffset < page.TotalBytes
	return page, nil
}

type EvidenceFile struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256,omitempty"`
}

type EvidenceManifest struct {
	Version int            `json:"version"`
	Scope   string         `json:"scope"`
	Files   []EvidenceFile `json:"files"`
}

// EvidenceRoot holds one directory identity across all reads in an operation.
type EvidenceRoot struct {
	dir *os.File
}

func OpenEvidenceRoot(root string) (*EvidenceRoot, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	dir, err := openEvidenceDirectory(absolute)
	if err != nil {
		return nil, err
	}
	return &EvidenceRoot{dir: dir}, nil
}

func (root *EvidenceRoot) Close() error {
	return root.dir.Close()
}

// Open reads a regular file relative to the pinned root without following links.
func (root *EvidenceRoot) Open(name string) (*os.File, error) {
	if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != name || name == "." ||
		strings.ContainsAny(name, "\\:") {
		return nil, errors.New("expected clean relative evidence path")
	}
	return openEvidenceInDirectory(root.dir, name)
}

func OpenSanitizedEvidence(root, name string) (*os.File, error) {
	dir, err := OpenEvidenceRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return dir.Open(name)
}

func BuildEvidenceManifest(root, scope string, files []EvidenceFile) (EvidenceManifest, error) {
	dir, err := OpenEvidenceRoot(root)
	if err != nil {
		return EvidenceManifest{}, err
	}
	defer dir.Close()
	return dir.BuildManifest(scope, files)
}

// BuildManifest computes original hashes from a single pinned evidence root.
func (root *EvidenceRoot) BuildManifest(scope string, files []EvidenceFile) (EvidenceManifest, error) {
	if strings.TrimSpace(scope) == "" || len(files) == 0 {
		return EvidenceManifest{}, errors.New("evidence scope and file declarations required")
	}
	result := EvidenceManifest{Version: 1, Scope: scope, Files: slices.Clone(files)}
	slices.SortFunc(result.Files, compareEvidenceFiles)
	for i, declaration := range result.Files {
		switch declaration.Kind {
		case "source", "adapter", "boundary", "product", "input", "environment", "result":
		default:
			return EvidenceManifest{}, fmt.Errorf("unknown evidence kind %q", declaration.Kind)
		}
		if i > 0 && compareEvidenceFiles(result.Files[i-1], declaration) == 0 {
			return EvidenceManifest{}, fmt.Errorf("duplicate evidence declaration %q (%s)", declaration.Path, declaration.Kind)
		}
		if declaration.SHA256 != "" && !validEvidenceHash(declaration.SHA256) {
			return EvidenceManifest{}, fmt.Errorf("invalid declared evidence SHA-256 for %q", declaration.Path)
		}
		file, err := root.Open(declaration.Path)
		if err != nil {
			return EvidenceManifest{}, err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, file)
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			return EvidenceManifest{}, errors.Join(err, closeErr)
		}
		observed := hex.EncodeToString(hash.Sum(nil))
		if declaration.SHA256 != "" && declaration.SHA256 != observed {
			return EvidenceManifest{}, fmt.Errorf("declared SHA-256 differs from original evidence for %q", declaration.Path)
		}
		result.Files[i].SHA256 = observed
	}
	return result, nil
}

type EvidenceComparison struct {
	Identical       bool           `json:"identical"`
	Complete        bool           `json:"complete"`
	Changed         []EvidenceFile `json:"changed"`
	NextAction      string         `json:"next_action"`
	ReviewAuthority bool           `json:"review_authority"`
}

// CompareEvidenceManifests checks byte identity. The formal review flow still
// verifies the authority, independent reviewer, freshness and proof coverage.
func CompareEvidenceManifests(first, current EvidenceManifest) (EvidenceComparison, error) {
	if first.Version != 1 || current.Version != 1 || strings.TrimSpace(first.Scope) == "" || first.Scope != current.Scope {
		return EvidenceComparison{}, errors.New("exact matching evidence scope and supported manifest versions required")
	}
	past, err := evidenceIndex(first.Files)
	if err != nil {
		return EvidenceComparison{}, err
	}
	present, err := evidenceIndex(current.Files)
	if err != nil {
		return EvidenceComparison{}, err
	}
	result := EvidenceComparison{Changed: []EvidenceFile{}, NextAction: "recheck_changed_or_missing_evidence"}
	for key, file := range present {
		if past[key] != file {
			result.Changed = append(result.Changed, file)
		}
	}
	for key, file := range past {
		if _, ok := present[key]; !ok {
			file.SHA256 = ""
			result.Changed = append(result.Changed, file)
		}
	}
	slices.SortFunc(result.Changed, compareEvidenceFiles)
	result.Identical = len(result.Changed) == 0
	result.Complete = completeEvidenceManifest(first) && completeEvidenceManifest(current)
	if result.Identical && result.Complete {
		result.NextAction = "verify_review_authority_freshness_and_coverage"
	}
	return result, nil
}

func compareEvidenceFiles(a, b EvidenceFile) int {
	if byKind := strings.Compare(a.Kind, b.Kind); byKind != 0 {
		return byKind
	}
	return strings.Compare(a.Path, b.Path)
}

func evidenceIndex(files []EvidenceFile) (map[EvidenceFile]EvidenceFile, error) {
	index := make(map[EvidenceFile]EvidenceFile, len(files))
	for _, file := range files {
		if !filepath.IsLocal(file.Path) || file.Path == "." || filepath.ToSlash(filepath.Clean(file.Path)) != file.Path || !validEvidenceHash(file.SHA256) {
			return nil, errors.New("canonical evidence path and SHA-256 required in manifest")
		}
		switch file.Kind {
		case "source", "adapter", "boundary", "product", "input", "environment", "result":
		default:
			return nil, fmt.Errorf("unknown evidence kind %q", file.Kind)
		}
		key := EvidenceFile{Kind: file.Kind, Path: file.Path}
		if _, exists := index[key]; exists {
			return nil, errors.New("duplicate evidence files in manifest")
		}
		index[key] = file
	}
	return index, nil
}

func validEvidenceHash(hash string) bool {
	_, err := hex.DecodeString(hash)
	return len(hash) == sha256.Size*2 && hash == strings.ToLower(hash) && err == nil
}

func completeEvidenceManifest(manifest EvidenceManifest) bool {
	kinds := make(map[string]bool)
	for _, file := range manifest.Files {
		kinds[file.Kind] = true
	}
	source := kinds["source"] || kinds["adapter"] || kinds["boundary"] || kinds["product"]
	return source && kinds["input"] && kinds["environment"] && kinds["result"]
}
