package rolepolicy

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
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

type workflowDecisionIndex struct {
	modified time.Time
	byTask   map[string][]decision
	files    map[string]decision
}

var workflowDecisionCache = struct {
	sync.Mutex
	projects map[string]workflowDecisionIndex
}{projects: map[string]workflowDecisionIndex{}}

// The canonical decision directory is append-only. Compare its directory
// stamp before reusing the index and parse only newly added names on refresh.
func workflowDecisions(ctx context.Context, project, task string) ([]decision, error) {
	dir := filepath.Join(project, "_task_mecca", "data", "contract_decisions", "events")
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	workflowDecisionCache.Lock()
	prior := workflowDecisionCache.projects[project]
	workflowDecisionCache.Unlock()
	if info.ModTime().Equal(prior.modified) {
		return prior.byTask[task], nil
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	next := workflowDecisionIndex{modified: info.ModTime(), byTask: map[string][]decision{}, files: map[string]decision{}}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		names, err := f.Readdirnames(128)
		for _, name := range names {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if filepath.Ext(name) != ".json" {
				continue
			}
			d, seen := prior.files[name]
			if !seen {
				raw, readErr := readDecisionFile(project, filepath.Join(dir, name))
				if readErr != nil {
					return nil, readErr
				}
				if err := json.Unmarshal(raw, &d); err != nil {
					return nil, err
				}
				if d.Kind != "worker_metadata" || d.EventID+".json" != name {
					d = decision{}
				}
			}
			next.files[name] = d
			if d.TaskID != "" {
				next.byTask[d.TaskID] = append(next.byTask[d.TaskID], d)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	workflowDecisionCache.Lock()
	if len(workflowDecisionCache.projects) >= 32 {
		clear(workflowDecisionCache.projects)
	}
	workflowDecisionCache.projects[project] = next
	workflowDecisionCache.Unlock()
	return next.byTask[task], nil
}

func ReadWorkflowReviewLinks(ctx context.Context, project, task, raw string, now time.Time) ([]WorkflowReviewLink, error) {
	decisions, err := workflowDecisions(ctx, project, task)
	if err != nil {
		return nil, err
	}
	var out []WorkflowReviewLink
	matchesScope := map[string]bool{}
	scope := DecisionScopeRaw(raw)
	for _, d := range decisions {
		if d.Evidence == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		matches, checked := matchesScope[d.BaseSHA256]
		if !checked {
			matches, _ = contractscope.MatchLegacyAcceptanceHash(scope, d.BaseSHA256)
			matchesScope[d.BaseSHA256] = matches
		}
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
