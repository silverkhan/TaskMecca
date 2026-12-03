package rolepolicy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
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
	complete bool
	dirty    map[string]bool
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
	index := &workflowDecisionIndex{byTask: map[string][]decision{}, files: map[string]decision{}, bad: map[string]bool{}, dirty: map[string]bool{}}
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
	items, _, err := workflowDecisionSnapshot(ctx, project, task)
	return items, err
}

// A completed scan establishes a basis for the history of a specific task.
// While discovering new names, the unchanged basis can revalidate a prior
// result. A known changed or unreadable task decision invalidates that basis.
func workflowDecisionSnapshot(ctx context.Context, project, task string) ([]decision, bool, error) {
	dir := filepath.Join(project, "_task_mecca", "data", "contract_decisions", "events")
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	index := workflowDecisionIndexFor(project)
	if !index.mu.TryLock() {
		return nil, false, errWorkflowDecisionIncomplete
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
			return nil, false, err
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
				return nil, false, err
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
				return nil, false, errWorkflowDecisionIncomplete
			}
			for name := range index.files {
				if !index.seen[name] {
					index.replace(name, decision{})
					delete(index.files, name)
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
	// A directory's modification time only tracks directory entries.
	// Re-read the explicitly indexed decisions for this task to detect
	// modifications, replacements and removals even mid-discovery.
	items := append([]decision(nil), index.byTask[task]...)
	const maxScopedDecisions = 1024
	if len(items) > maxScopedDecisions {
		return nil, false, errWorkflowDecisionIncomplete
	}
	for _, d := range items {
		if ctx.Err() != nil {
			return nil, false, errWorkflowDecisionIncomplete
		}
		index.read(project, dir, d.EventID+".json")
	}
	items = append(items[:0], index.byTask[task]...)
	if index.cursor != nil || len(index.bad) > 0 {
		return items, index.complete && !index.dirty[task], errWorkflowDecisionIncomplete
	}
	index.complete = true
	clear(index.dirty)
	return items, false, nil
}

func (index *workflowDecisionIndex) read(project, dir, name string) {
	var d decision
	raw, err := readDecisionFile(project, filepath.Join(dir, name))
	if err != nil || json.Unmarshal(raw, &d) != nil {
		index.bad[name] = true
		index.replace(name, decision{})
		return
	}
	delete(index.bad, name)
	useful := d.Kind == "worker_metadata" || (d.Kind == "supplement" && strings.Contains(d.Text, Fence)) || d.PolicyKey == "implementation-role-exception"
	if !useful || d.EventID+".json" != name {
		d = decision{}
	}
	index.replace(name, d)
}

func (index *workflowDecisionIndex) replace(name string, next decision) {
	previous, exists := index.files[name]
	if exists && reflect.DeepEqual(previous, next) {
		return
	}
	if previous.TaskID != "" {
		index.dirty[previous.TaskID] = true
		items := index.byTask[previous.TaskID]
		for i := range items {
			if items[i].EventID == previous.EventID {
				index.byTask[previous.TaskID] = append(items[:i], items[i+1:]...)
				break
			}
		}
	}
	index.files[name] = next
	if next.TaskID != "" {
		index.dirty[next.TaskID] = true
		index.byTask[next.TaskID] = append(index.byTask[next.TaskID], next)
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
	policy, _, err := ReadWorkflowReviewHistoryPolicy(ctx, project, task, raw, now)
	if err != nil {
		return nil, err
	}
	return policy, nil
}

// ReadWorkflowReviewHistoryPolicy exposes an unchanged scoped basis only for
// revalidating prior review results. The caller must preserve incomplete status.
func ReadWorkflowReviewHistoryPolicy(ctx context.Context, project, task, raw string, now time.Time) (*Policy, bool, error) {
	events, retained, discoveryErr := workflowDecisionSnapshot(ctx, project, task)
	if discoveryErr != nil && !retained {
		return nil, false, discoveryErr
	}
	eligible := events[:0]
	for _, event := range events {
		at, err := time.Parse(time.RFC3339Nano, event.RecordedAt)
		if err != nil {
			return nil, false, err
		}
		if !at.After(now) {
			eligible = append(eligible, event)
		}
	}
	p, _, err := loadRolePolicy(raw, eligible)
	if err != nil {
		return nil, false, err
	}
	return p, retained, discoveryErr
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
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() > limit {
		return nil, os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || int64(len(data)) != before.Size() || before.Size() != after.Size() ||
		!before.ModTime().Equal(after.ModTime()) {
		return nil, os.ErrInvalid
	}
	return data, nil
}
