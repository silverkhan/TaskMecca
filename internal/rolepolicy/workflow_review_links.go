package rolepolicy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/silverkhan/TaskMecca/internal/contractscope"
)

// WorkflowReviewLink is a read-only association from an accepted contract
// decision revision. It establishes the intended actor and report location.
type WorkflowReviewLink struct {
	ID       string
	Evidence string
	LinkedAt time.Time
	Policy   Policy
}

type workflowDecisionIndex struct {
	mu       sync.Mutex
	evicted  bool
	modified time.Time
	cursor   *os.File
	seen     map[string]bool
	byTask   map[string][]decision
	files    map[string]decision
	bad      map[string]bool
}

var errWorkflowDecisionIncomplete = errors.New("workflow decision discovery incomplete")

var workflowDecisionCache = struct {
	sync.Mutex
	projects map[string]*workflowDecisionIndex
}{projects: map[string]*workflowDecisionIndex{}}

func workflowDecisionIndexFor(project string) *workflowDecisionIndex {
	workflowDecisionCache.Lock()
	defer workflowDecisionCache.Unlock()
	if cached := workflowDecisionCache.projects[project]; cached != nil {
		return cached
	}
	if len(workflowDecisionCache.projects) >= 32 {
		for key, index := range workflowDecisionCache.projects {
			if index.mu.TryLock() {
				if index.cursor != nil {
					index.cursor.Close()
					index.cursor = nil
				}
				index.evicted = true
				delete(workflowDecisionCache.projects, key)
				index.mu.Unlock()
				break
			}
		}
	}
	index := &workflowDecisionIndex{byTask: map[string][]decision{}, files: map[string]decision{}, bad: map[string]bool{}}
	if len(workflowDecisionCache.projects) < 32 {
		workflowDecisionCache.projects[project] = index
	} else {
		index.evicted = true
	}
	return index
}

// Decisions are immutable append-only files. Directory scans advance in
// bounded batches and publish usable rows as discovered. A broken unrelated
// file marks coverage incomplete while leaving valid task rows available.
func workflowDecisions(ctx context.Context, project, task string) ([]decision, error) {
	dir := filepath.Join(project, "_task_mecca", "data", "contract_decisions", "events")
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	index := workflowDecisionIndexFor(project)
	if !index.mu.TryLock() {
		return nil, errWorkflowDecisionIncomplete
	}
	defer func() {
		if index.evicted && index.cursor != nil {
			index.cursor.Close()
			index.cursor = nil
		}
		index.mu.Unlock()
	}()
	if index.cursor == nil && !info.ModTime().Equal(index.modified) {
		f, err := os.Open(dir)
		if err != nil {
			return append([]decision(nil), index.byTask[task]...), err
		}
		index.modified, index.cursor, index.seen = info.ModTime(), f, map[string]bool{}
	}
	if index.cursor != nil {
		const maxNames = 1024
		finished := false
		for i := 0; i < maxNames && ctx.Err() == nil; i++ {
			names, err := index.cursor.Readdirnames(1)
			if err == io.EOF {
				finished = true
				break
			}
			if err != nil {
				index.cursor.Close()
				index.cursor = nil
				index.modified = time.Time{}
				return append([]decision(nil), index.byTask[task]...), err
			}
			name := names[0]
			if filepath.Ext(name) != ".json" {
				continue
			}
			index.seen[name] = true
			if _, seen := index.files[name]; seen {
				continue
			}
			index.read(project, dir, name)

		}
		if finished {
			index.cursor.Close()
			index.cursor = nil
			if !info.ModTime().Equal(index.modified) {
				return append([]decision(nil), index.byTask[task]...), errWorkflowDecisionIncomplete
			}
			for name, d := range index.files {
				if index.seen[name] {
					continue
				}
				delete(index.files, name)
				if d.TaskID != "" {
					items := index.byTask[d.TaskID]
					for i := range items {
						if items[i].EventID == d.EventID {
							index.byTask[d.TaskID] = append(items[:i], items[i+1:]...)
							break
						}
					}
				}
			}
			for name := range index.bad {
				if !index.seen[name] {
					delete(index.bad, name)
				}
			}
		}
	} else {
		// Retry individual unreadable files after a completed traversal.
		// An unrelated broken record never restarts discovery.
		retried := 0
		for name := range index.bad {
			if retried == 32 || ctx.Err() != nil {
				break
			}
			index.read(project, dir, name)
			retried++
		}
	}
	items := append([]decision(nil), index.byTask[task]...)
	if index.cursor != nil || len(index.bad) > 0 {
		return items, errWorkflowDecisionIncomplete
	}
	return items, nil
}

func (index *workflowDecisionIndex) read(project, dir, name string) {
	var d decision
	raw, err := readDecisionFile(project, filepath.Join(dir, name))
	if err != nil || json.Unmarshal(raw, &d) != nil {
		index.bad[name] = true
		return
	}
	delete(index.bad, name)
	useful := d.Kind == "worker_metadata" || (d.Kind == "supplement" && strings.Contains(d.Text, Fence)) ||
		d.PolicyKey == "implementation-role-exception"
	if !useful || d.EventID+".json" != name {
		d = decision{}
	}
	index.files[name] = d
	if d.TaskID != "" {
		index.byTask[d.TaskID] = append(index.byTask[d.TaskID], d)
	}
}

func ReadWorkflowReviewLinks(ctx context.Context, project, task, raw string, now time.Time) ([]WorkflowReviewLink, error) {
	decisions, err := workflowDecisions(ctx, project, task)
	var out []WorkflowReviewLink
	matchesScope := map[string]bool{}
	scope := DecisionScopeRaw(raw)
	for _, d := range decisions {
		if d.Kind != "worker_metadata" || d.Evidence == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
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
			out = append(out, WorkflowReviewLink{ID: d.EventID, Evidence: d.Evidence, LinkedAt: at, Policy: *p})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LinkedAt.Equal(out[j].LinkedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].LinkedAt.Before(out[j].LinkedAt)
	})
	return out, err
}

// ReadWorkflowRolePolicy uses the same fold as Load with the read-only
// index. Incomplete discovery cannot prove an independent reviewer.
func ReadWorkflowRolePolicy(ctx context.Context, project, task, raw string, now time.Time) (*Policy, error) {
	events, err := workflowDecisions(ctx, project, task)
	if err != nil {
		return nil, err
	}
	eligible := events[:0]
	for _, event := range events {
		at, err := time.Parse(time.RFC3339Nano, event.RecordedAt)
		if err != nil {
			return nil, err
		}
		if !at.After(now) {
			eligible = append(eligible, event)
		}
	}
	p, _, err := loadRolePolicy(raw, eligible)
	return p, err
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
