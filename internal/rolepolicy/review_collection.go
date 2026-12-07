package rolepolicy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/silverkhan/TaskMecca/internal/contractscope"
)

// ReviewReferenceMarker may only be consumed from a provider-verified final answer.
const ReviewReferenceMarker = "TASK_MECCA_REVIEW_REF "

const MaxReviewDeclarationBytes = 64 << 10

type ReviewReference struct {
	Path                    string `json:"path"`
	SHA256                  string `json:"sha256"`
	ImplementationAttemptID string `json:"implementation_attempt_id"`
	ContractSHA256          string `json:"contract_sha256"`
}

func (r ReviewReference) ValidateContext(implementationAttempt, contractSHA string) error {
	if implementationAttempt == "" || r.ImplementationAttemptID != implementationAttempt {
		return &ReviewCollectionError{
			Stage: "declaration", Code: "review_reference_implementation_attempt_mismatch", Field: "reference.implementation_attempt_id",
			Next: "Use the exact implementation attempt reviewed in the original publication.",
		}
	}
	if contractSHA == "" || r.ContractSHA256 != contractSHA {
		return &ReviewCollectionError{
			Stage: "declaration", Code: "review_reference_contract_mismatch", Field: "reference.contract_sha256",
			Next: "Verify the current contract digest. Material contract changes require independent review.",
		}
	}
	return nil
}

type ReviewCollection struct {
	Status            string   `json:"status"`
	Stage             string   `json:"stage"`
	Code              string   `json:"code,omitempty"`
	Field             string   `json:"field,omitempty"`
	Verified          []string `json:"verified,omitempty"`
	Unresolved        string   `json:"unresolved,omitempty"`
	Next              string   `json:"next,omitempty"`
	Format            string   `json:"format,omitempty"`
	DeclarationSHA256 string   `json:"declaration_sha256,omitempty"`
}

type ReviewCollectionError struct {
	Stage string
	Code  string
	Field string
	Next  string
}

func (e *ReviewCollectionError) Error() string { return e.Code }

func DecodeReviewStatement(raw []byte) (ReviewStatement, error) {
	var statement ReviewStatement
	err := decodeReviewJSON(raw, &statement, 16<<20)
	return statement, err
}

func DecodeReviewReference(raw []byte) (ReviewReference, error) {
	var reference ReviewReference
	err := decodeReviewJSON(raw, &reference, MaxReviewDeclarationBytes)
	if err != nil || reference.ImplementationAttemptID == "" || len(reference.ImplementationAttemptID) > 128 ||
		!preflightHash(reference.SHA256) || reference.SHA256 != strings.ToLower(reference.SHA256) ||
		!preflightHash(reference.ContractSHA256) || reference.ContractSHA256 != strings.ToLower(reference.ContractSHA256) {
		return ReviewReference{}, errors.New("review_reference_invalid")
	}
	return reference, nil
}

func decodeReviewJSON(raw []byte, v any, limit int) error {
	invalid := errors.New("review_declaration_invalid")
	if len(raw) == 0 || len(raw) > limit || !utf8.Valid(raw) ||
		!bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return invalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	if err := uniqueReviewJSON(json.NewDecoder(bytes.NewReader(raw)), 0, false); err != nil {
		return invalid
	}
	return nil
}

// Reject ambiguous duplicate fields, including case aliases of typed fields.
// Source file keys remain case-sensitive Git paths.
func uniqueReviewJSON(d *json.Decoder, depth int, fileMap bool) error {
	if depth > 8 {
		return errors.New("review_declaration_depth_limit")
	}
	tok, err := d.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return nil
	}
	keys := make(map[string]bool)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name := key.(string)
		if !fileMap {
			name = strings.ToLower(name)
		}
		if keys[name] {
			return errors.New("review_declaration_duplicate_key")
		}
		keys[name] = true
		if err := uniqueReviewJSON(d, depth+1, name == "files"); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func ReviewReferenceMatchesReport(report string, reference ReviewReference) bool {
	base := filepath.Base(report)
	return filepath.Ext(base) == ".md" && base != ".md" &&
		reference.Path == strings.TrimSuffix(base, ".md")+".json"
}

// ReadReviewReference accepts only the exact colocated companion of the
// policy-linked Markdown. Content is bounded, opened without following file
// symlinks and checked against the digest from the provider final.
func ReadReviewReference(report string, reference ReviewReference) (ReviewStatement, error) {
	if !ReviewReferenceMatchesReport(report, reference) {
		return ReviewStatement{}, errors.New("review_reference_report_path_mismatch")
	}
	dir, err := filepath.Abs(filepath.Dir(report))
	if err != nil {
		return ReviewStatement{}, errors.New("review_reference_unreadable")
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ReviewStatement{}, errors.New("review_reference_unreadable")
	}
	f, err := openSnapshotPath(root, reference.Path)
	if err != nil {
		return ReviewStatement{}, errors.New("review_reference_unreadable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxReviewDeclarationBytes {
		return ReviewStatement{}, errors.New("review_reference_unreadable")
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxReviewDeclarationBytes+1))
	if err != nil || len(raw) > MaxReviewDeclarationBytes {
		return ReviewStatement{}, errors.New("review_reference_unreadable")
	}
	after, err := f.Stat()
	if err != nil || int64(len(raw)) != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return ReviewStatement{}, errors.New("review_reference_changed_during_read")
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != root {
		return ReviewStatement{}, errors.New("review_reference_changed_during_read")
	}
	current, err := os.Lstat(filepath.Join(root, reference.Path))
	if err != nil || !os.SameFile(info, current) || !current.ModTime().Equal(after.ModTime()) {
		return ReviewStatement{}, errors.New("review_reference_changed_during_read")
	}
	return DecodeReferencedReview(raw, reference)
}

func DecodeReferencedReview(raw []byte, reference ReviewReference) (ReviewStatement, error) {
	if len(raw) > MaxReviewDeclarationBytes {
		return ReviewStatement{}, errors.New("review_reference_unreadable")
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != reference.SHA256 {
		return ReviewStatement{}, errors.New("review_reference_sha256_mismatch")
	}
	var envelope map[string]json.RawMessage
	if err := decodeReviewJSON(raw, &envelope, MaxReviewDeclarationBytes); err != nil || len(envelope) != 1 {
		return ReviewStatement{}, errors.New("review_reference_declaration_invalid")
	}
	statement, err := DecodeReviewStatement(envelope["TASK_MECCA_REVIEW"])
	if err != nil || statement.TaskID == "" {
		return ReviewStatement{}, errors.New("review_reference_declaration_invalid")
	}
	return statement, nil
}

func IsReviewDeclarationCompanion(raw []byte) bool {
	if len(raw) == 0 || len(raw) > MaxReviewDeclarationBytes {
		return false
	}
	var envelope map[string]json.RawMessage
	return json.Unmarshal(raw, &envelope) == nil && len(envelope["TASK_MECCA_REVIEW"]) != 0
}

// ReviewContractDigest binds the current requirements and material decision
// records. Post-review operational metadata and acceptance boxes do not change it.
func ReviewContractDigest(project, task, raw string) (string, error) {
	h := sha256.New()
	h.Write([]byte(contractscope.NormalizeAcceptance(DecisionScopeRaw(raw))))
	files, err := filepath.Glob(filepath.Join(project, "_task_mecca", "data", "contract_decisions", "events", "*.json"))
	if err != nil {
		return "", err
	}
	for _, file := range files {
		raw, err := readDecisionFile(project, file)
		if err != nil {
			return "", err
		}
		var event decision
		if err := json.Unmarshal(raw, &event); err != nil {
			return "", err
		}
		if event.TaskID != task {
			continue
		}
		switch event.Kind {
		case "supplement", "policy_pending", "policy_confirmed", "execution_revoked":
			sum := sha256.Sum256(raw)
			h.Write([]byte{0})
			h.Write(sum[:])
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ReviewRoleMatches preserves supported historical review-purpose Worker receipts.
func ReviewRoleMatches(p *Policy, reviewer Identity) bool {
	historicalWorker := p.Reviewer.Role == "worker" && p.Reviewer.AgentPath == "/root/controller/reviewer" &&
		reviewer.AgentPath == p.Reviewer.AgentPath && p.ReviewRequirement == nil && p.Review != nil &&
		p.Review.AttemptID == reviewer.AttemptID
	return historicalWorker || (p.Reviewer.Role != "unknown" && p.Reviewer.Role == Role(reviewer.AgentPath))
}
