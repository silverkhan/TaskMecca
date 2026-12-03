package runtimeobs

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/silverkhan/TaskMecca/internal/orchestration"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

func ObserveHook(project, provider string, input io.Reader, now time.Time) (ExecutionEvent, error) {
	release, lockErr := lockObservationControl()
	if lockErr != nil {
		return ExecutionEvent{}, lockErr
	}
	defer release()
	control, err := ObservationStatus(provider)
	if err != nil {
		return ExecutionEvent{}, err
	}
	if !control.Enabled {
		return ExecutionEvent{}, nil
	}
	if control.ChangedAt != "" {
		resumedAt, parseErr := time.Parse(time.RFC3339Nano, control.ChangedAt)
		if parseErr != nil {
			return ExecutionEvent{}, parseErr
		}
		if now.Before(resumedAt) {
			return ExecutionEvent{}, nil
		}
	}
	spike, err := ParseHookEvent(provider, input, now)
	if err != nil {
		return ExecutionEvent{}, err
	}
	// SessionStart is session-level metadata, not an execution attempt. Keep it
	// in the same append-only journal so Root Session aggregation can consume it,
	// while BuildLedger deliberately excludes it from attempt accounting.
	if strings.EqualFold(spike.HookEventName, "SessionStart") {
		if strings.TrimSpace(spike.SessionID) == "" {
			return ExecutionEvent{}, errors.New("SessionStart hook does not include session_id")
		}
		event := ExecutionEvent{
			EventKind: "session_metadata", ObservedAt: spike.ObservedAt,
			Provider: strings.ToLower(strings.TrimSpace(spike.Provider)), SessionID: spike.SessionID,
			SessionName: spike.SessionName, SessionTitle: spike.SessionTitle,
			AttemptID:     "rootmeta-" + rootSessionIDFor(spike.Provider, spike.SessionID),
			HookEventName: spike.HookEventName, Reason: fmt.Sprint(spike.Extra["source"]), EvidenceSource: EvidenceHook,
			ObservationQuality: QualityObserved, RawSHA256: spike.RawSHA256,
		}
		event.EventID = eventIDFor(event)
		if err := appendHookEventOnce(project, &event); err != nil {
			return ExecutionEvent{}, err
		}
		return event, nil
	}

	event, err := HookToExecutionEvent(spike)
	if err != nil {
		return ExecutionEvent{}, err
	}
	// Runtime agent identity is stable across worker reuse, but an execution
	// attempt is not. Resolve the immutable episode before persisting the hook.
	event.AttemptID = resolveAttemptID(project, spike)
	event.EventID = eventIDFor(event)

	// Some provider/tool event variants may omit session_id. Reuse a unique
	// live runtime-agent match if one exists; never guess when multiple
	// candidates exist.
	if event.SessionID == "" && event.RuntimeAgentID != "" {
		if ledger, readErr := BuildLedger(project, 5, now); readErr == nil {
			matches := []Attempt{}
			for _, attempt := range ledger.Attempts {
				if attempt.Provider == event.Provider && attempt.RuntimeAgentID == event.RuntimeAgentID && !attempt.Terminal {
					matches = append(matches, attempt)
				}
			}
			if len(matches) == 1 {
				event.AttemptID = matches[0].AttemptID
				event.EventID = eventIDFor(event)
			}
		}
	}

	if err := appendHookEventOnce(project, &event); err != nil {
		return ExecutionEvent{}, err
	}
	if err := collectHookBoundary(project, event, now); err != nil {
		return event, fmt.Errorf("hook boundary collection failed: %w", err)
	}
	return event, nil
}

// Codex Root Session display names are enriched through the official App Server only.
// The resolver is optional and must never become a liveness or identity source.
func FilterLedger(ledger Ledger, provider string) Ledger {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return ledger
	}
	filtered := ledger
	filtered.Attempts = nil
	filtered.Findings = nil
	allowed := map[string]bool{}
	for _, attempt := range ledger.Attempts {
		if attempt.Provider == provider {
			filtered.Attempts = append(filtered.Attempts, attempt)
			allowed[attempt.AttemptID] = true
		}
	}
	for _, finding := range ledger.Findings {
		if finding.AttemptID == "" || allowed[finding.AttemptID] {
			filtered.Findings = append(filtered.Findings, finding)
		}
	}
	return filtered
}

type CodexThreadMetadata struct {
	ID   string
	Name string
}
type codexRPCMessage struct {
	ID     any             `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

func codexCommand(ctx context.Context, args ...string) *exec.Cmd {
	if path, err := exec.LookPath("codex"); err == nil {
		return exec.CommandContext(ctx, path, args...)
	}
	if runtime.GOOS != "windows" {
		shell := strings.TrimSpace(os.Getenv("SHELL"))
		if shell == "" {
			shell = "/bin/sh"
		}
		return exec.CommandContext(ctx, shell, append([]string{"-lc", "exec codex \"$@\"", "task-mecca"}, args...)...)
	}
	return exec.CommandContext(ctx, "codex", args...)
}
func codexAppServerCommand(ctx context.Context) *exec.Cmd {
	return codexCommand(ctx, "app-server", "--listen", "stdio://")
}

func readCodexRPC(reader *bufio.Reader, wantedID float64) (codexRPCMessage, error) {
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return codexRPCMessage{}, err
		}
		var msg codexRPCMessage
		if json.Unmarshal(line, &msg) != nil || msg.ID == nil {
			continue
		}
		id, ok := msg.ID.(float64)
		if !ok || id != wantedID {
			continue
		}
		if len(msg.Error) > 0 && string(msg.Error) != "null" {
			return msg, fmt.Errorf("%s", strings.TrimSpace(string(msg.Error)))
		}
		return msg, nil
	}
}

func readCodexRPCBounded(reader *bufio.Reader, wantedID float64, remaining int) (codexRPCMessage, error) {
	for {
		var line []byte
		for {
			part, err := reader.ReadSlice('\n')
			remaining -= len(part)
			if remaining < 0 {
				return codexRPCMessage{}, fmt.Errorf("Codex response exceeds workflow read budget")
			}
			line = append(line, part...)
			if err == bufio.ErrBufferFull {
				continue
			}
			if err != nil {
				return codexRPCMessage{}, err
			}
			break
		}
		var msg codexRPCMessage
		if json.Unmarshal(line, &msg) != nil || msg.ID != wantedID {
			continue
		}
		if len(msg.Error) > 0 && string(msg.Error) != "null" {
			return msg, fmt.Errorf("%s", strings.TrimSpace(string(msg.Error)))
		}
		return msg, nil
	}
}

func ResolveCodexThreadMetadata(ctx context.Context, sessionID string) (CodexThreadMetadata, error) {
	if strings.TrimSpace(sessionID) == "" {
		return CodexThreadMetadata{}, errors.New("session_id is required")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	client, err := openCodexMetadata(ctx)
	if err != nil {
		return CodexThreadMetadata{}, err
	}
	defer client.close()
	return client.read(sessionID)
}

var (
	codexNameCacheMu           sync.Mutex
	codexNameCache             = map[string]time.Time{}
	codexNameRefreshTTL        = 30 * time.Second
	codexNameNegativeTTL       = 10 * time.Second
	resolveCodexThreadMetadata = ResolveCodexThreadMetadata
)

func EnrichCodexSessionName(project, sessionID string, now time.Time) (ExecutionEvent, bool, error) {
	if strings.TrimSpace(sessionID) == "" {
		return ExecutionEvent{}, false, errors.New("session_id is required")
	}
	return enrichCodexSessionName(project, sessionID, now, observeRootName(project, strings.TrimSpace(sessionID), now))
}

func enrichCodexSessionName(project, sessionID string, now time.Time, observation RootNameObservation) (ExecutionEvent, bool, error) {
	event := ExecutionEvent{
		EventKind: "session_metadata", ObservedAt: now.UTC().Format(time.RFC3339Nano),
		Provider: "codex", SessionID: strings.TrimSpace(sessionID),
		RootName:       &observation,
		AttemptID:      "rootmeta-" + rootSessionIDFor("codex", sessionID),
		Reason:         "root_display_metadata_v1",
		EvidenceSource: EvidenceReconciled, ObservationQuality: QualityObserved,
	}
	if observation.Source == "provider_name" {
		event.SessionName = observation.Name
	}
	event.EventID = eventIDFor(event)
	if err := AppendExecutionEvent(project, event); err != nil {
		return ExecutionEvent{}, false, err
	}
	return event, true, nil
}

func RefreshCodexRootNames(project string, ledger Ledger, now time.Time) (bool, error) {
	roots, err := BuildRootSessions(project, ledger, now)
	if err != nil {
		return false, err
	}
	sort.SliceStable(roots.Items, func(i, j int) bool {
		_, left, _ := orchestration.FindGroup(project, roots.Items[i].Provider, roots.Items[i].ProviderSessionID)
		_, right, _ := orchestration.FindGroup(project, roots.Items[j].Provider, roots.Items[j].ProviderSessionID)
		if left != right {
			return left
		}
		return roots.Items[i].DisplayNameCheckedAt < roots.Items[j].DisplayNameCheckedAt
	})
	changed := false
	// A bounded batch per user request; cached entries do not consume the batch.
	// A lookup is itself bounded by the existing native/T3 adapter timeouts.
	budget := 16
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	for _, root := range roots.Items {
		if root.Provider != "codex" || root.ProviderSessionID == "" {
			continue
		}
		// A Codex Root can look terminal/stale when the user only chats and no
		// tool hook fires. Do not gate provider metadata refresh on Task Mecca's
		// activity-derived status; thread/read is the authoritative source for
		// provider-side name changes.
		key := project + "\x00" + root.ProviderSessionID
		codexNameCacheMu.Lock()
		next := codexNameCache[key]
		if now.Before(next) {
			codexNameCacheMu.Unlock()
			continue
		}
		if budget == 0 || ctx.Err() != nil {
			codexNameCacheMu.Unlock()
			break
		}
		budget--
		codexNameCache[key] = now.Add(codexNameRefreshTTL)
		codexNameCacheMu.Unlock()

		observation := observeRootNameContext(ctx, project, root.ProviderSessionID, now)
		event, wrote, lookupErr := enrichCodexSessionName(project, root.ProviderSessionID, now, observation)
		if lookupErr != nil {
			codexNameCacheMu.Lock()
			codexNameCache[key] = now.Add(codexNameNegativeTTL)
			codexNameCacheMu.Unlock()
			continue
		}
		if !wrote {
			continue
		}
		resolvedName := rootFallbackName(root.CreatedAt)
		if event.RootName != nil && event.RootName.Name != "" {
			resolvedName = event.RootName.Name
		}
		if event.RootName != nil && (event.RootName.Status == "unavailable" || event.RootName.HostStatus == "unavailable") {
			codexNameCacheMu.Lock()
			codexNameCache[key] = now.Add(codexNameNegativeTTL)
			codexNameCacheMu.Unlock()
		}
		if resolvedName == root.DisplayName && event.RootName != nil && event.RootName.Source == root.DisplayNameSource && event.RootName.Status == root.DisplayNameStatus {
			continue
		}
		changed = true
	}
	return changed, nil
}
