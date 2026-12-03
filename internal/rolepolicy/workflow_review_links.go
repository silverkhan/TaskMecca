package rolepolicy

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/silverkhan/TaskMecca/internal/contractscope"
)

// WorkflowReviewLink is a read-only association from an accepted contract
// decision revision. It establishes the intended actor and report location.
type WorkflowReviewLink struct {
	ID       string
	LinkedAt time.Time
	Policy   Policy
}

func ReadWorkflowReviewLinks(project, task, raw string, now time.Time) ([]WorkflowReviewLink, error) {
	files, err := filepath.Glob(filepath.Join(project, "_task_mecca", "data", "contract_decisions", "events", "*.json"))
	if err != nil {
		return nil, err
	}
	var out []WorkflowReviewLink
	for _, file := range files {
		data, err := readDecisionFile(project, file)
		if err != nil {
			return nil, err
		}
		var d decision
		if err := json.Unmarshal(data, &d); err != nil {
			return nil, err
		}
		if d.TaskID != task || d.Kind != "worker_metadata" || d.Evidence == "" || d.EventID+".json" != filepath.Base(file) {
			continue
		}
		matches, _ := contractscope.MatchLegacyAcceptanceHash(DecisionScopeRaw(raw), d.BaseSHA256)
		at, err := time.Parse(time.RFC3339Nano, d.RecordedAt)
		if !matches || err != nil || at.After(now) {
			continue
		}
		p, err := ValidateWorkerMetadataEvent(d.WorkerMetadata, d.Text, d.Actor, d.PolicyKey, d.RolePolicySHA256, d.UserConfirmed)
		if err == nil {
			out = append(out, WorkflowReviewLink{ID: d.EventID, LinkedAt: at, Policy: *p})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LinkedAt.Equal(out[j].LinkedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].LinkedAt.Before(out[j].LinkedAt)
	})
	return out, nil
}

// ReadWorkflowReport reads one explicitly declared, bounded regular file in a
// worktree already proven by the caller. It follows no nested symlink.
func ReadWorkflowReport(worktree, path string) ([]byte, error) {
	relative, err := filepath.Rel(worktree, path)
	if err != nil {
		return nil, err
	}
	relative = filepath.ToSlash(relative)
	if err := validateSnapshotRelative(relative); err != nil {
		return nil, err
	}
	f, err := openSnapshotPath(worktree, relative)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 1 << 20
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(data) > limit {
		return nil, os.ErrInvalid
	}
	return data, err
}
