package webui

import (
	stdcontext "context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/goassets"
	"github.com/silverkhan/TaskMecca/internal/activity"
	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/install"
	"github.com/silverkhan/TaskMecca/internal/maintenance"
	"github.com/silverkhan/TaskMecca/internal/notify"
	"github.com/silverkhan/TaskMecca/internal/preview"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

const embeddedRoot = "template/_task_mecca/framework"

// Override only in isolated tests; the production endpoint never executes a PR.
var previewBuildsProvider = func(ctx stdcontext.Context, limit int) ([]preview.Build, error) {
	return preview.NewClient().ListBuilds(ctx, limit)
}

// The timestamp is placed on a request before the project monitoring guard.
// Detail timing can then distinguish lock queueing from actual rendering work.
type projectMonitoringStartKey struct{}

type Config struct {
	statePath    string
	Project      string
	Root         string
	Host         string
	Port         int
	OpenBrowser  bool
	Version      string
	InstanceID   string
	ControlToken string
	StartedAt    string
}

type context struct {
	scanRoot   string
	selected   string
	explicit   bool
	candidates []backlog.Candidate
}

func looksLikeBacklog(path string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(filepath.Clean(path))), "backlog")
}

func scanRoot(project, root string) string {
	taskMecca := filepath.Join(project, "_task_mecca")
	base := root
	if base == "" {
		base = taskMecca
	}
	if absolute, err := filepath.Abs(base); err == nil {
		base = absolute
	}
	framework := filepath.Join(taskMecca, "framework")
	if filepath.Clean(base) == filepath.Clean(taskMecca) || filepath.Clean(base) == filepath.Clean(framework) {
		return taskMecca
	}
	if looksLikeBacklog(base) {
		return filepath.Dir(base)
	}
	return base
}

func webContext(project, root string) (context, error) {
	scan := scanRoot(project, root)
	candidates, err := cachedBacklogDiscover(project, scan)
	if err != nil {
		return context{}, err
	}
	explicit := ""
	if root != "" && looksLikeBacklog(root) {
		explicit, err = filepath.Abs(root)
		if err != nil {
			return context{}, err
		}
	}
	selected := explicit
	if selected == "" && len(candidates) > 0 {
		selected = candidates[0].Path
	}
	return context{scanRoot: scan, selected: selected, explicit: explicit != "", candidates: candidates}, nil
}

func resolveBacklog(project string, ctx context, query url.Values) (string, []backlog.Candidate, error) {
	candidates := ctx.candidates
	if candidates == nil {
		var err error
		candidates, err = backlog.Discover(project, ctx.scanRoot)
		if err != nil {
			return "", nil, err
		}
	}
	allowed := map[string]bool{}
	for _, candidate := range candidates {
		absolute, _ := filepath.Abs(candidate.Path)
		allowed[filepath.Clean(absolute)] = true
	}
	requested := query.Get("backlog")
	if requested != "" {
		if absolute, err := filepath.Abs(requested); err == nil && allowed[filepath.Clean(absolute)] {
			return absolute, candidates, nil
		}
	}
	if ctx.selected != "" {
		absolute, _ := filepath.Abs(ctx.selected)
		if len(candidates) == 0 || allowed[filepath.Clean(absolute)] {
			return absolute, candidates, nil
		}
	}
	if len(candidates) > 0 {
		return candidates[0].Path, candidates, nil
	}
	return "", candidates, nil
}

func selectionPayload(ctx context, selected string, candidates []backlog.Candidate) map[string]any {
	clean := []map[string]any{}
	selectedAbs, _ := filepath.Abs(selected)
	for _, candidate := range candidates {
		candidateAbs, _ := filepath.Abs(candidate.Path)
		clean = append(clean, map[string]any{
			"path": candidate.Path, "name": candidate.Name, "canonical": candidate.Canonical,
			"under_data": candidate.UnderData, "backlog_named": candidate.BacklogNamed,
			"record_count": candidate.RecordCount, "latest_modified": candidate.LatestModified,
			"selected": filepath.Clean(candidateAbs) == filepath.Clean(selectedAbs),
		})
	}
	return map[string]any{
		"scan_root": ctx.scanRoot, "selected": selected,
		"auto_selected": !ctx.explicit, "candidates": clean,
	}
}

// Replaceable only in isolated HTTP tests; real Web uses maintenance.UpgradeWithProgress.
var webUpgradeRunner = maintenance.UpgradeWithProgress
var webUpgradeRunnerExpected = maintenance.UpgradeWithProgressExpected

var stableReleaseNotesIndexProvider = maintenance.StableReleaseNotesIndex
var stableReleaseNoteProvider = maintenance.StableReleaseNote
var currentChannelReleaseNoteProvider = maintenance.CurrentChannelReleaseNote
var releaseChannelOptionsProvider = maintenance.GetReleaseChannelOptions
var releaseChannelSwitchProvider = maintenance.SwitchChannel

func currentReleaseNote() (map[string]any, error) {
	data, err := fs.ReadFile(goassets.Template, embeddedRoot+"/release-notes/current.json")
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err = json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func releaseNotesIndex() ([]map[string]any, error) {
	data, err := stableReleaseNotesIndexProvider()
	if err == nil {
		var payload struct {
			Releases []map[string]any `json:"releases"`
		}
		if decodeErr := json.Unmarshal(data, &payload); decodeErr == nil {
			return payload.Releases, nil
		}
		err = json.Unmarshal(data, &payload)
	}
	current, currentErr := currentReleaseNote()
	if currentErr == nil {
		return []map[string]any{current}, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, currentErr
}

func releaseNoteDetail(version string) (map[string]any, error) {
	current, currentErr := currentReleaseNote()
	if currentErr == nil && strings.TrimSpace(fmt.Sprint(current["version"])) == version {
		return current, nil
	}
	var data []byte
	var err error
	if maintenance.CurrentChannel() == "dev" {
		data, err = currentChannelReleaseNoteProvider(version)
	} else {
		data, err = stableReleaseNoteProvider(version)
	}
	if err != nil {
		if currentErr != nil {
			return nil, fmt.Errorf("local release note: %v; remote release note: %w", currentErr, err)
		}
		return nil, err
	}
	var payload map[string]any
	if err = json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func safeReleaseNoteVersion(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, r := range value {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '.' || r == '-' {
			continue
		}
		return false
	}
	return !strings.Contains(value, "..")
}

func Handler(project, root, version string) (http.Handler, error) {
	return handler(project, root, version, "", "", nil, nil)
}

func handler(project, root, version, instanceID, controlToken string, restartCh chan<- maintenance.UpgradeResult, stopCh chan<- struct{}) (http.Handler, error) {
	// An isolated collection view must branch before ANY global boot recovery,
	// service feed, registry lookup, or monitor initialization. Ordinary Preview
	// and normal host management keep their existing gates below.
	_, collectionMarkerErr := os.Lstat(filepath.Join(project, ".collection-project.json"))
	if os.Getenv("TASK_MECCA_COLLECTION_SOURCE_PROJECT") != "" || collectionMarkerErr == nil {
		return collectionReadHandler(project, root, version)
	}
	// Dev instrumentation requires no environment variables or service restart.
	// The normal update process already restarts the Web binary.
	if strings.Contains(strings.ToLower(version), "-dev.") && !PreviewMode() {
		enableDevMonitorPerf()
	}
	if err := maintenance.ReconcileExecutionOnBoot(); err != nil {
		return nil, fmt.Errorf("environment transition recovery requires attention: %w", err)
	}
	// Global Hub boots without a project; project discovery comes from the
	// explicit registry and is requested only after UI project selection.
	initialCtx := context{}
	if !isGlobalWebRoot(project) {
		var initialErr error
		initialCtx, initialErr = webContext(project, root)
		if initialErr != nil {
			return nil, initialErr
		}
	}
	// A fresh boot identifier distinguishes each actual Web process start.
	// The managed service control identity intentionally remains stable across
	// launchd KeepAlive restarts and must not be reused for onboarding.
	bootID, bootErr := randomHex(12)
	if bootErr != nil {
		return nil, bootErr
	}
	monitorRoot := root
	if !isGlobalWebRoot(project) {
		if selected, _, selectErr := resolveBacklog(project, initialCtx, url.Values{}); selectErr == nil && selected != "" {
			monitorRoot = selected
		}
	}
	// The control/notification feed is a service responsibility, not a browser
	// subscription side effect. Start it even before a backlog exists; when
	// root is empty the periodic snapshot will discover the canonical backlog
	// as soon as Registrar creates it.
	if !PreviewMode() && !isGlobalWebRoot(project) {
		ensureDurableAttentionFeed(project, monitorRoot)
		// Web can start before "task-mecca init" (the documented onboarding
		// order). Do not create _task_mecca/.runtime in an uninitialized or
		// unregistered primary project: install.Init must see a clean target.
		// Previously initWebDelivery created web_delivery.json on Web boot,
		// causing the subsequent first init to reject the non-empty folder.
		// Only explicitly registered, active projects may initialize delivery.
		if maintenance.ProjectMonitoringAllowed(project) {
			_ = initWebDelivery(project)
		}
	}
	mux := http.NewServeMux()

	projectFor := func(r *http.Request) string {
		requested := strings.TrimSpace(r.URL.Query().Get("project"))
		if requested != "" && maintenance.IsRegisteredProject(requested) {
			if abs, err := filepath.Abs(requested); err == nil {
				return abs
			}
		}
		if !isGlobalWebRoot(project) {
			return project
		}
		// Compatibility for endpoints that have no selected project query.
		// Never fall back to the service directory or the invoking CWD.
		if projects, err := maintenance.ManagedProjects(); err == nil {
			for _, item := range projects {
				if item.Monitoring && item.Presence == "present" && item.Path != "" {
					return item.Path
				}
			}
		}
		return ""
	}

	writeJSON := func(w http.ResponseWriter, payload any, status int) {
		body, err := json.Marshal(payload)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}

	registerTerminalRoutes(mux, projectFor, writeJSON)

	// Storage management is restricted to application-owned log categories.
	// The existing maintenance header is required for every destructive call.
	mux.HandleFunc("/api/storage/logs", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		switch r.Method {
		case http.MethodGet:
			report, err := LogStorageReport(activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 500)
				return
			}
			writeJSON(w, report, 200)
		case http.MethodPost:
			if r.Header.Get("X-Task-Mecca-Action") != "1" {
				writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
				return
			}
			var request struct {
				ID string `json:"id"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&request); err != nil {
				writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
				return
			}
			released, err := ClearLogStorage(activeProject, request.ID)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			report, err := LogStorageReport(activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 500)
				return
			}
			report["released_bytes"] = released
			writeJSON(w, report, 200)
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, map[string]any{"error": "method not allowed"}, 405)
		}
	})

	// Preview discovery is read-only and exclusive to the Dev release channel.
	// Preview executable launch is deliberately NOT exposed until AID-148/149
	// establish a verified runtime isolation boundary.
	mux.HandleFunc("/api/preview/builds", func(w http.ResponseWriter, r *http.Request) {
		if maintenance.CurrentChannel() != "dev" {
			writeJSON(w, map[string]any{"error": "Preview Builds is available only in the Dev channel"}, http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			writeJSON(w, map[string]any{"error": "method not allowed"}, http.StatusMethodNotAllowed)
			return
		}
		limit := 20
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 30 {
				writeJSON(w, map[string]any{"error": "limit must be between 1 and 30"}, 400)
				return
			}
			limit = n
		}
		ctx, cancel := stdcontext.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		builds, err := previewBuildsProvider(ctx, limit)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error(), "error_code": preview.APIErrorCode(err)}, http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"repository": preview.Repository, "builds": builds, "execution_available": false}, 200)
	})

	registerPreviewRoutes(mux, writeJSON)
	registerEnvironmentRoutes(mux, version, restartCh, writeJSON)

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		execution, executionErr := maintenance.InstalledExecutionTarget()
		if executionErr != nil {
			writeJSON(w, map[string]any{"ok": false, "error": executionErr.Error()}, 503)
			return
		}
		writeJSON(w, map[string]any{"execution_target": execution, "ok": true, "version": version, "instance_id": instanceID, "boot_id": bootID, "pid": os.Getpid(), "telegram_transport_disabled": notify.TelegramTransportDisabled(), "preview_mode": PreviewMode(), "preview_pr": func() int { n, _ := previewIdentity(); return n }(), "preview_sha": func() string { _, sha := previewIdentity(); return sha }(), "preview_parent_url": previewParentURL()}, 200)
	})

	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		info := maintenance.CachedVersionInfo(version)
		if r.URL.Query().Get("refresh") == "1" {
			info = maintenance.RefreshVersionInfo(version)
		}
		activeProject := projectFor(r)
		projectInfo := map[string]any{"path": activeProject, "framework_version": "", "migration_available": false}
		for _, p := range maintenance.ListProjects() {
			if filepath.Clean(p.Path) != filepath.Clean(activeProject) {
				continue
			}
			projectInfo["framework_version"] = p.FrameworkVersion
			if p.FrameworkVersion != "" {
				needed, checkErr := install.FrameworkChangesRequired(activeProject)
				// If current managed-file status is unavailable, offer repair;
				// never silently declare a damaged framework current.
				projectInfo["migration_available"] = checkErr != nil || needed
			}
			break
		}
		writeJSON(w, map[string]any{"cli": info, "project": projectInfo}, 200)
	})

	mux.HandleFunc("/api/release-notes", func(w http.ResponseWriter, r *http.Request) {
		releases, readErr := releaseNotesIndex()
		if readErr != nil {
			writeJSON(w, map[string]any{"error": readErr.Error()}, 500)
			return
		}
		offset := 0
		if raw := r.URL.Query().Get("offset"); raw != "" {
			if value, e := strconv.Atoi(raw); e == nil && value >= 0 {
				offset = value
			}
		}
		limit := 20
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if value, e := strconv.Atoi(raw); e == nil && value > 0 {
				limit = value
			}
		}
		if limit > 50 {
			limit = 50
		}
		if offset > len(releases) {
			offset = len(releases)
		}
		end := offset + limit
		if end > len(releases) {
			end = len(releases)
		}
		items := releases[offset:end]
		writeJSON(w, map[string]any{"items": items, "offset": offset, "limit": limit, "total": len(releases), "has_more": end < len(releases)}, 200)
	})

	mux.HandleFunc("/api/release-notes/", func(w http.ResponseWriter, r *http.Request) {
		version := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/release-notes/"))
		if !safeReleaseNoteVersion(version) {
			writeJSON(w, map[string]any{"error": "invalid release note version"}, 400)
			return
		}
		payload, readErr := releaseNoteDetail(version)
		if readErr != nil {
			writeJSON(w, map[string]any{"error": readErr.Error(), "version": version}, 404)
			return
		}
		writeJSON(w, payload, 200)
	})

	mux.HandleFunc("/api/channel-options", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writeJSON(w, map[string]any{"error": "GET required"}, 405)
			return
		}
		writeJSON(w, releaseChannelOptionsProvider(version), 200)
	})

	mux.HandleFunc("/api/channel-switch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		var body struct {
			Channel string `json:"channel"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
			return
		}
		result, switchErr := releaseChannelSwitchProvider(version, body.Channel)
		if switchErr != nil {
			writeJSON(w, map[string]any{"error": switchErr.Error()}, 409)
			return
		}
		writeJSON(w, result, 200)
		if result.RestartRequired && restartCh != nil {
			select {
			case restartCh <- result:
			default:
			}
		}
	})

	// Reuse the same managed/detached restart handoff as upgrades without
	// invoking the updater or changing the executable. Never restart a Web
	// service as a child of the shell it is about to terminate.
	mux.HandleFunc("/api/admin/restart", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]any{"error": "POST required"}, http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" ||
			!terminalAccessAllowed(r, readTerminalSecuritySettings()) ||
			!terminalOriginAllowed(r) {
			writeJSON(w, map[string]any{"error": "restart requires an authorized local or Tailscale terminal connection"}, http.StatusForbidden)
			return
		}
		if restartCh == nil {
			writeJSON(w, map[string]any{"error": "Web restart unavailable in this server mode"}, http.StatusServiceUnavailable)
			return
		}
		// Enqueue before replying. The RunWeb loop schedules a detached
		// launcher only after this response has been accepted by the browser.
		select {
		case restartCh <- maintenance.UpgradeResult{RestartRequired: true}:
			writeJSON(w, map[string]any{"accepted": true, "boot_id": bootID}, http.StatusAccepted)
		default:
			writeJSON(w, map[string]any{"error": "Web restart already in progress"}, http.StatusConflict)
		}
	})

	mux.HandleFunc("/api/revision", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, _, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		revision, err := backlog.BacklogRevision(activeProject, selected)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		revision["project_path"] = activeProject
		revision["backlog"] = selected
		writeJSON(w, revision, 200)
	})

	mux.HandleFunc("/api/admin/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "POST required"}, 405)
			return
		}
		if stopCh == nil || controlToken == "" || r.Header.Get("X-Task-Mecca-Control") != controlToken {
			writeJSON(w, map[string]any{"error": "forbidden"}, 403)
			return
		}
		writeJSON(w, map[string]any{"ok": true}, 200)
		select {
		case stopCh <- struct{}{}:
		default:
		}
	})

	mux.HandleFunc("/api/backlog-folders", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, candidates, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		writeJSON(w, selectionPayload(activeCtx, selected, candidates), 200)
	})

	mux.HandleFunc("/api/backlog/tasks", func(w http.ResponseWriter, r *http.Request) {
		requestStart := time.Now()
		monitorWaitMS := 0.0
		if queuedAt, ok := r.Context().Value(projectMonitoringStartKey{}).(time.Time); ok {
			monitorWaitMS = time.Since(queuedAt).Seconds() * 1000
		}
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, candidates, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			if value, e := strconv.Atoi(raw); e == nil {
				page = value
			}
		}
		pageSize := 20
		if raw := r.URL.Query().Get("page_size"); raw != "" {
			if value, e := strconv.Atoi(raw); e == nil {
				pageSize = value
			}
		}
		split := func(value string) []string {
			out := []string{}
			seen := map[string]bool{}
			for _, part := range strings.Split(value, ",") {
				part = strings.TrimSpace(part)
				if part == "" || seen[part] {
					continue
				}
				seen[part] = true
				out = append(out, part)
			}
			return out
		}
		statuses := split(r.URL.Query().Get("status"))
		tags := split(r.URL.Query().Get("tags"))
		selectionDuration := time.Since(requestStart)
		listStart := time.Now()
		if r.Method == http.MethodGet && r.URL.Query().Get("projection") == "initial" {
			// Read-only first paint: file-backed rows only, no controller,
			// runtime, lifecycle or notification reconciliation.
			result, quickErr := backlog.BacklogInitialPage(activeProject, selected, page, pageSize, tags, r.URL.Query().Get("q"), r.URL.Query().Get("sort"))
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Server-Timing", fmt.Sprintf("selection;dur=%.1f, initial;dur=%.1f", selectionDuration.Seconds()*1000, time.Since(listStart).Seconds()*1000))
			if quickErr != nil {
				writeJSON(w, map[string]any{"error": quickErr.Error()}, 500)
				return
			}
			result["backlog_selection"] = selectionPayload(activeCtx, selected, candidates)
			result["project_path"] = activeProject
			writeJSON(w, result, 200)
			return
		}
		result, err := backlog.BacklogPage(activeProject, selected, page, pageSize, statuses, tags, r.URL.Query().Get("q"), r.URL.Query().Get("sort"), r.URL.Query().Get("projection"))
		elapsedMS := time.Since(listStart).Seconds() * 1000
		profile := map[string]float64{}
		if result != nil {
			if actual, ok := result["_server_profile"].(map[string]float64); ok {
				profile = actual
				delete(result, "_server_profile")
			}
		}
		w.Header().Set("Server-Timing", fmt.Sprintf("monitor_wait;dur=%.1f, selection;dur=%.1f, catalog;dur=%.1f, state;dur=%.1f, control;dur=%.1f, notification;dur=%.1f, backlog;dur=%.1f",
			monitorWaitMS, selectionDuration.Seconds()*1000, profile["catalog"], profile["state"], profile["control"], profile["notification"], elapsedMS))
		if monitorWaitMS+selectionDuration.Seconds()*1000+elapsedMS > 1500 {
			log.Printf("Task Mecca slow backlog API project=%q page=%d wait_ms=%.0f selection_ms=%.0f catalog_ms=%.0f control_ms=%.0f notification_ms=%.0f total_ms=%.0f failed=%t",
				filepath.Base(activeProject), page, monitorWaitMS, selectionDuration.Seconds()*1000,
				profile["catalog"], profile["control"], profile["notification"], monitorWaitMS+selectionDuration.Seconds()*1000+elapsedMS, err != nil)
		}
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		result["backlog_selection"] = selectionPayload(activeCtx, selected, candidates)
		result["project_path"] = activeProject
		writeJSON(w, result, 200)
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		if !maintenance.ProjectMonitoringAllowed(activeProject) {
			http.Error(w, "project monitoring is paused or unavailable", http.StatusConflict)
			return
		}
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			http.Error(w, ctxErr.Error(), 500)
			return
		}
		selected, _, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		feed := ensureAttentionFeed(activeProject, selected)
		ch, initial, cancel := feed.subscribe()
		defer cancel()
		if len(initial) > 0 {
			_, _ = fmt.Fprintf(w, "event: attention\ndata: %s\n\n", initial)
			flusher.Flush()
		}
		keepalive := time.NewTicker(15 * time.Second)
		defer keepalive.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case data, ok := <-ch:
				if !ok {
					return
				}
				_, _ = fmt.Fprintf(w, "event: attention\ndata: %s\n\n", data)
				flusher.Flush()
			case <-keepalive.C:
				_, _ = fmt.Fprint(w, ": keepalive\n\n")
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, candidates, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot, err := backlog.DashboardSnapshot(activeProject, selected, 5)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot["backlog_selection"] = selectionPayload(activeCtx, selected, candidates)
		snapshot["project_path"] = activeProject
		writeJSON(w, snapshot, 200)
	})

	mux.HandleFunc("/api/attention", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, candidates, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot, err := backlog.AttentionSnapshot(activeProject, selected, true)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot["backlog_selection"] = selectionPayload(activeCtx, selected, candidates)
		snapshot["project_path"] = activeProject
		writeJSON(w, snapshot, 200)
	})

	mux.HandleFunc("/api/workload", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, candidates, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot, err := backlog.WorkloadSnapshot(activeProject, selected)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot["backlog_selection"] = selectionPayload(activeCtx, selected, candidates)
		snapshot["project_path"] = activeProject
		writeJSON(w, snapshot, 200)
	})
	mux.HandleFunc("/api/monitor-performance", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, map[string]any{"error": "GET required"}, http.StatusMethodNotAllowed)
			return
		}
		// Diagnostics have no stable menu or endpoint, even if collection was
		// explicitly enabled for local troubleshooting.
		if !strings.Contains(strings.ToLower(version), "-dev.") || PreviewMode() {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, monitorPerfSnapshot(version), http.StatusOK)
	})

	mux.HandleFunc("/api/operations", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, map[string]any{"error": "GET required"}, http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, operationSnapshot(project), http.StatusOK)
	})

	// Display-name collection is separate from usage and current execution evidence.
	mux.HandleFunc("/api/runtime/workload-sessions", workloadSessionsHandler)
	mux.HandleFunc("/api/runtime/root-sessions", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		now := time.Now()
		ledger, err := runtimeobs.ReconcileLedger(activeProject, 10, now)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}

		if r.Method == "GET" {
			if changed, _ := runtimeobs.RefreshCodexRootNames(activeProject, ledger, now); changed {
				if refreshed, refreshErr := runtimeobs.ReconcileLedger(activeProject, 10, time.Now()); refreshErr == nil {
					ledger = refreshed
				}
			}
			rootID := strings.TrimSpace(r.URL.Query().Get("root_session_id"))
			if rootID != "" {
				root, rootErr := runtimeobs.FindRootSession(activeProject, ledger, rootID, now)
				if rootErr != nil {
					writeJSON(w, map[string]any{"error": rootErr.Error()}, 404)
					return
				}
				preview, previewErr := runtimeobs.PreviewRootSessionCleanup(activeProject, ledger, rootID, now)
				if previewErr != nil {
					writeJSON(w, map[string]any{"error": previewErr.Error()}, 500)
					return
				}
				writeJSON(w, map[string]any{"root_session": root, "cleanup": preview}, 200)
				return
			}
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
			includeStorage := r.URL.Query().Get("include_storage") == "1" || strings.EqualFold(r.URL.Query().Get("include_storage"), "true")
			pageData, pageErr := runtimeobs.QueryRootSessions(activeProject, ledger, page, pageSize, r.URL.Query().Get("status"), includeStorage, now)
			if pageErr != nil {
				writeJSON(w, map[string]any{"error": pageErr.Error()}, 500)
				return
			}
			writeJSON(w, pageData, 200)
			return
		}

		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "GET or POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		var body struct {
			Action        string `json:"action"`
			RootSessionID string `json:"root_session_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
			return
		}
		if strings.ToLower(strings.TrimSpace(body.Action)) != "cleanup" {
			writeJSON(w, map[string]any{"error": "action must be cleanup"}, 400)
			return
		}
		rootID := strings.TrimSpace(body.RootSessionID)
		if rootID == "" {
			writeJSON(w, map[string]any{"error": "root_session_id is required"}, 400)
			return
		}
		result, cleanupErr := runtimeobs.CleanupRootSession(activeProject, ledger, rootID, now)
		if cleanupErr != nil {
			writeJSON(w, map[string]any{"error": cleanupErr.Error()}, 409)
			return
		}
		refreshedLedger, refreshErr := runtimeobs.ReconcileLedger(activeProject, 10, time.Now())
		if refreshErr != nil {
			writeJSON(w, map[string]any{"ok": true, "result": result}, 200)
			return
		}
		refreshedRoots, rootsErr := runtimeobs.BuildRootSessions(activeProject, refreshedLedger, time.Now())
		if rootsErr != nil {
			writeJSON(w, map[string]any{"ok": true, "result": result}, 200)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "result": result, "root_sessions": refreshedRoots}, 200)
	})

	mux.HandleFunc("/api/runtime/storage", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		now := time.Now()
		ledger, err := runtimeobs.ReconcileLedger(activeProject, 10, now)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}

		if r.Method == "GET" {
			report, reportErr := runtimeobs.RuntimeStorageReport(activeProject, ledger, now)
			if reportErr != nil {
				writeJSON(w, map[string]any{"error": reportErr.Error()}, 500)
				return
			}
			writeJSON(w, report, 200)
			return
		}

		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "GET or POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		var body struct {
			Action string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
			return
		}
		if strings.ToLower(strings.TrimSpace(body.Action)) != "cleanup" {
			writeJSON(w, map[string]any{"error": "action must be cleanup"}, 400)
			return
		}
		result, cleanupErr := runtimeobs.CleanupRuntimeStorage(activeProject, ledger, now)
		if cleanupErr != nil {
			writeJSON(w, map[string]any{"error": cleanupErr.Error()}, 500)
			return
		}
		refreshed, refreshErr := runtimeobs.RuntimeStorageReport(activeProject, ledger, time.Now())
		if refreshErr != nil {
			writeJSON(w, map[string]any{"error": refreshErr.Error(), "result": result}, 500)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "result": result, "storage": refreshed}, 200)
	})

	mux.HandleFunc("/api/runtime/history", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writeJSON(w, map[string]any{"error": "GET required"}, 405)
			return
		}
		activeProject := projectFor(r)
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
		provider := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("provider")))
		stateFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("state")))
		if provider != "" && provider != "codex" && provider != "claude" {
			writeJSON(w, map[string]any{"error": "provider must be codex or claude"}, 400)
			return
		}
		now := time.Now()
		ledger, err := runtimeobs.ReconcileLedger(activeProject, 10, now)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		_, _ = runtimeobs.MaybeMaintainExecutionHistory(activeProject, ledger, now)
		history, err := runtimeobs.QueryExecutionHistory(activeProject, ledger, page, pageSize, provider, stateFilter, now)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		writeJSON(w, history, 200)
	})

	mux.HandleFunc("/api/runtime/hooks", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		if r.Method == "GET" {
			activeCtx, ctxErr := webContext(activeProject, "")
			if ctxErr != nil {
				writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
				return
			}
			selected, _, resolveErr := resolveBacklog(activeProject, activeCtx, r.URL.Query())
			if resolveErr != nil {
				writeJSON(w, map[string]any{"error": resolveErr.Error()}, 500)
				return
			}
			overview, overviewErr := backlog.RuntimeHookOverview(activeProject, selected)
			if overviewErr != nil {
				writeJSON(w, map[string]any{"error": overviewErr.Error()}, 500)
				return
			}
			writeJSON(w, overview, 200)
			return
		}
		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "GET or POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		var body struct {
			Provider string `json:"provider"`
			Action   string `json:"action"`
			Scope    string `json:"scope"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
			return
		}
		provider := strings.ToLower(strings.TrimSpace(body.Provider))
		if provider == "" {
			provider = "all"
		}
		action := strings.ToLower(strings.TrimSpace(body.Action))
		if action == "" {
			action = "enable"
		}
		scope := strings.ToLower(strings.TrimSpace(body.Scope))
		if scope == "" {
			scope = "project"
		}
		if scope != "project" && scope != "global" && scope != "device" {
			writeJSON(w, map[string]any{"error": "scope must be project, global, or device"}, 400)
			return
		}
		if provider != "all" && provider != "codex" && provider != "claude" {
			writeJSON(w, map[string]any{"error": "provider must be codex, claude, or all"}, 400)
			return
		}
		if action != "enable" && action != "disable" {
			writeJSON(w, map[string]any{"error": "action must be enable or disable"}, 400)
			return
		}
		providers := []string{"codex", "claude"}
		if provider != "all" {
			providers = []string{provider}
		}
		results := []runtimeobs.HookSetup{}
		for _, name := range providers {
			var setup runtimeobs.HookSetup
			var err error
			if scope == "device" {
				if action == "disable" {
					_, err = runtimeobs.SetObservationEnabled(name, false)
					if err == nil {
						setup, err = runtimeobs.DisableGlobalHooks(name)
					}
				} else {
					setup, err = runtimeobs.EnsureGlobalHooks(name)
					if err == nil {
						_, err = runtimeobs.SetObservationEnabled(name, true)
					}
				}
			} else if scope == "global" {
				if action == "disable" {
					setup, err = runtimeobs.DisableGlobalHooks(name)
				} else {
					setup, err = runtimeobs.EnsureGlobalHooks(name)
				}
			} else {
				if action == "disable" {
					setup, err = runtimeobs.DisableHooks(activeProject, name)
				} else {
					setup, err = runtimeobs.EnsureHooks(activeProject, name)
				}
			}
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error(), "provider": name}, 500)
				return
			}
			results = append(results, setup)
		}
		writeJSON(w, map[string]any{"ok": true, "action": action, "scope": scope, "hooks": results}, 200)
	})

	historyCache := &notificationHistoryCache{}
	mux.HandleFunc("/api/notifications/history", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, map[string]any{"error": "GET required"}, http.StatusMethodNotAllowed)
			return
		}
		rows, err := historyCache.read(projectFor(r), r.URL.Query().Get("since"))
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
			return
		}
		writeJSON(w, rows, http.StatusOK)
	})
	mux.HandleFunc("/api/notifications/push", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		if r.Method == http.MethodGet {
			key, err := webPushPublicKey(activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 500)
				return
			}
			reg, err := pushRegistrySnapshot(activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 500)
				return
			}
			writeJSON(w, map[string]any{"available": true, "public_key": key, "subscription_count": len(reg.Subscriptions)}, 200)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, map[string]any{"error": "method not allowed"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "action header required"}, 403)
			return
		}
		// Reject cross-origin writes even when DNS rebinding or permissive
		// browser CORS defaults would otherwise allow same-network requests.
		if origin := r.Header.Get("Origin"); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || parsed.Host != r.Host || (parsed.Scheme != "https" && parsed.Scheme != "http") {
				writeJSON(w, map[string]any{"error": "cross-origin push management forbidden"}, 403)
				return
			}
		}
		var payload pushSubscriptionRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&payload); err != nil {
			writeJSON(w, map[string]any{"error": "invalid subscription JSON"}, 400)
			return
		}
		if payload.Action == "test" {
			status, err := testWebPush(activeProject, payload.Endpoint)
			if err != nil {
				writeJSON(w, map[string]any{"error": "push transport unavailable"}, 502)
				return
			}
			if status != 201 && status != 202 {
				writeJSON(w, map[string]any{"error": "push service rejected test notification", "status": status}, 502)
				return
			}
			writeJSON(w, map[string]any{"accepted": true, "status": status}, 200)
			return
		}
		result, err := webPushSubscription(activeProject, payload)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 400)
			return
		}
		writeJSON(w, result, 200)
	})
	mux.HandleFunc("/api/notifications/web", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]any{"error": "POST required"}, http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "action header required"}, http.StatusForbidden)
			return
		}
		var payload map[string]string
		if err := json.NewDecoder(io.LimitReader(r.Body, 2048)).Decode(&payload); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, http.StatusBadRequest)
			return
		}
		action := payload["action"]
		decision, err := applyWebDelivery(projectFor(r), action, payload["event_id"], payload["token"], payload["client"])
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
			return
		}
		writeJSON(w, decision, http.StatusOK)
	})
	mux.HandleFunc("/api/notifications/deliveries", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		if r.Method != "GET" {
			writeJSON(w, map[string]any{"error": "GET required"}, 405)
			return
		}
		records, err := notify.DeliveryRecords(activeProject, r.URL.Query().Get("task_id"), r.URL.Query().Get("event_id"))
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		writeJSON(w, map[string]any{"deliveries": records}, 200)
	})
	mux.HandleFunc("/api/notifications/telegram", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		if r.Method == "GET" {
			status, err := notify.TelegramStatusFor(activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 500)
				return
			}
			writeJSON(w, status, 200)
			return
		}
		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "GET or POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		var body struct {
			Action         string          `json:"action"`
			Token          string          `json:"token"`
			Kinds          map[string]bool `json:"kinds"`
			ProjectEnabled *bool           `json:"project_enabled"`
			RecipientMode  string          `json:"recipient_mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
			return
		}
		action := strings.ToLower(strings.TrimSpace(body.Action))
		switch action {
		case "configure_shared":
			projects := maintenance.ListProjects()
			paths := make([]string, 0, len(projects))
			for _, item := range projects {
				paths = append(paths, item.Path)
			}
			if len(paths) == 0 {
				paths = append(paths, activeProject)
			}
			status, err := notify.ConfigureSharedTelegram(paths, body.Token, body.Kinds)
			if err != nil {
				writeJSON(w, map[string]any{"error": "Telegram shared recipient verification failed"}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "discover_shared":
			projects := maintenance.ListProjects()
			paths := make([]string, 0, len(projects))
			for _, item := range projects {
				paths = append(paths, item.Path)
			}
			if len(paths) == 0 {
				paths = append(paths, activeProject)
			}
			status, err := notify.DiscoverSharedTelegram(paths, activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": "Telegram shared recipient is not ready; send /start then try again"}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "recipient_mode":
			status, err := notify.SetTelegramRecipientMode(activeProject, body.RecipientMode)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "configure":
			status, err := notify.ConfigureTelegram(activeProject, body.Token, body.Kinds)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "discover":
			status, err := notify.DiscoverTelegramChat(activeProject)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "test":
			if err := notify.TestTelegram(activeProject); err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			writeJSON(w, map[string]any{"ok": true}, 200)
		case "kinds":
			status, err := notify.UpdateTelegramKinds(activeProject, body.Kinds)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "project_enabled":
			if body.ProjectEnabled == nil {
				writeJSON(w, map[string]any{"error": "project_enabled is required"}, 400)
				return
			}
			status, err := notify.SetProjectNotificationsEnabled(activeProject, *body.ProjectEnabled)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 400)
				return
			}
			writeJSON(w, status, 200)
		case "disable_all":
			projects := maintenance.ListProjects()
			paths := make([]string, 0, len(projects))
			for _, item := range projects {
				paths = append(paths, item.Path)
			}
			removed, err := notify.DisableAllTelegram(paths)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error(), "removed": removed}, 500)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "removed": removed}, 200)
		case "disable":
			if err := notify.DisableTelegram(activeProject); err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, 500)
				return
			}
			status, _ := notify.TelegramStatusFor(activeProject)
			writeJSON(w, status, 200)
		default:
			writeJSON(w, map[string]any{"error": "action must be configure, discover, test, kinds, disable, or disable_all"}, 400)
		}
	})
	mux.HandleFunc("/api/notifications/projects", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, map[string]any{"error": "GET required"}, http.StatusMethodNotAllowed)
			return
		}
		projects := maintenance.ListProjects()
		rows := make([]map[string]any, 0, len(projects))
		for _, item := range projects {
			status, err := notify.TelegramStatusFor(item.Path)
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
				return
			}
			rows = append(rows, map[string]any{"name": item.Name, "path": item.Path, "status": status})
		}
		writeJSON(w, map[string]any{"projects": rows}, http.StatusOK)
	})

	mux.HandleFunc("/api/issues", func(w http.ResponseWriter, r *http.Request) {
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, candidates, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot, err := backlog.IssuesSnapshot(activeProject, selected)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		snapshot["backlog_selection"] = selectionPayload(activeCtx, selected, candidates)
		snapshot["project_path"] = activeProject
		writeJSON(w, snapshot, 200)
	})

	mux.HandleFunc("/api/manual", func(w http.ResponseWriter, r *http.Request) {
		lang := strings.ToLower(r.URL.Query().Get("lang"))
		if lang == "" {
			lang = "ko"
		}
		readme := "README.md"
		session := "SESSION_GUIDE.md"
		if lang != "ko" {
			readme = "README." + lang + ".md"
			session = "SESSION_GUIDE." + lang + ".md"
		}
		read := func(name, fallback string) string {
			if data, err := fs.ReadFile(goassets.Template, embeddedRoot+"/"+name); err == nil {
				return string(data)
			}
			if data, err := fs.ReadFile(goassets.Template, embeddedRoot+"/"+fallback); err == nil {
				return string(data)
			}
			return ""
		}
		rootPrompt := ""
		if data, err := fs.ReadFile(goassets.Template, "template/_task_mecca/ROOT_PROMPT.md"); err == nil {
			rootPrompt = string(data)
		}
		writeJSON(w, map[string]any{
			"readme":           read(readme, "README.md"),
			"session_guide":    read(session, "SESSION_GUIDE.md"),
			"root_prompt":      rootPrompt,
			"root_prompt_path": "_task_mecca/ROOT_PROMPT.md",
			"language":         lang,
		}, 200)
	})

	mux.HandleFunc("/api/hub/projects", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			projects, err := maintenance.ManagedProjects()
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
				return
			}
			history, err := maintenance.ArchivedProjects()
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
				return
			}
			writeJSON(w, map[string]any{"projects": projects, "archives": history}, http.StatusOK)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "POST with maintenance confirmation required"}, http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Action      string `json:"action"`
			Path        string `json:"path"`
			HistoryID   string `json:"archive_id"`
			ConfirmPath string `json:"confirm_path"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			writeJSON(w, map[string]any{"error": "one JSON object required"}, http.StatusBadRequest)
			return
		}
		if body.Path != "" && body.ConfirmPath != "" && filepath.Clean(body.Path) != filepath.Clean(body.ConfirmPath) {
			writeJSON(w, map[string]any{"error": "confirmation path does not match target"}, http.StatusBadRequest)
			return
		}
		var err error
		if !filepath.IsAbs(body.Path) {
			writeJSON(w, map[string]any{"error": "absolute project path required"}, 400)
			return
		}
		if (body.Action == "archive" || body.Action == "forget") && body.ConfirmPath != body.Path {
			writeJSON(w, map[string]any{"error": "exact full path confirmation required"}, 400)
			return
		}
		switch body.Action {
		case "unregister":
			err := maintenance.SetProjectMonitoring(body.Path, false)
			if err == nil {
				stopProjectAttentionFeeds(body.Path)
				invalidateProjectDiscovery(body.Path)
				writeJSON(w, map[string]any{"result": "monitoring_paused"}, 200)
				return
			}
		case "register":
			err := maintenance.SetProjectMonitoring(body.Path, true)
			if err == nil {
				ensureOperationNotificationFeed(body.Path)
				invalidateProjectDiscovery(body.Path)
				writeJSON(w, map[string]any{"result": "monitoring_resumed"}, 200)
				return
			}
		case "archive":
			record, removeErr := maintenance.ArchiveProject(body.Path)
			if removeErr == nil {
				stopProjectAttentionFeeds(body.Path)
				invalidateProjectDiscovery(body.Path)
				writeJSON(w, record, 200)
				return
			} else {
				err = removeErr
			}
		case "add":
			err = maintenance.RegisterProject(body.Path)
			if err == nil {
				ensureOperationNotificationFeed(body.Path)
				invalidateProjectDiscovery(body.Path)
				writeJSON(w, map[string]any{"result": "registered"}, 200)
				return
			}
		case "restore":
			err = maintenance.RestoreArchivedProject(body.HistoryID, body.Path)
			if err == nil {
				ensureOperationNotificationFeed(body.Path)
				invalidateProjectDiscovery(body.Path)
				writeJSON(w, map[string]any{"result": "restored"}, 200)
				return
			}
		case "forget":
			err = maintenance.ForgetArchivedProject(body.HistoryID, body.Path)
			if err == nil {
				writeJSON(w, map[string]any{"result": "forgotten"}, 200)
				return
			}
		default:
			writeJSON(w, map[string]any{"error": "unsupported project action"}, http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"error": err.Error()}, http.StatusConflict)
	})
	mux.HandleFunc("/api/hub", func(w http.ResponseWriter, r *http.Request) {
		projects, registryErr := maintenance.ListProjectsChecked()
		if registryErr != nil {
			writeJSON(w, map[string]any{
				"error": "Project registry unavailable: " + registryErr.Error(),
			}, http.StatusInternalServerError)
			return
		}
		rows := make([]map[string]any, 0, len(projects))
		for _, p := range projects {
			counts := map[string]any{}
			if ctx, err := webContext(p.Path, ""); err == nil {
				if quick, err := backlog.QuickCounts(p.Path, ctx.selected); err == nil {
					counts = quick
				}
			}
			rows = append(rows, map[string]any{"name": p.Name, "path": p.Path, "framework_version": p.FrameworkVersion, "last_seen": p.LastSeen, "counts": counts, "migration_available": p.FrameworkVersion != "" && p.FrameworkVersion != version})
		}
		writeJSON(w, map[string]any{"cli": maintenance.CachedVersionInfo(version), "projects": rows, "current_project": func() string {
			if isGlobalWebRoot(project) {
				return ""
			}
			return project
		}()}, 200)
	})

	mux.HandleFunc("/api/upgrade-recovery", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writeJSON(w, map[string]any{"error": "GET required"}, 405)
			return
		}
		writeJSON(w, map[string]any{"recovery": UpgradeRecoveryStatus()}, 200)
	})

	upgradeTracker := &upgradeProgressTracker{}
	mux.HandleFunc("/api/upgrade-status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, map[string]any{"error": "GET required"}, 405)
			return
		}
		writeJSON(w, upgradeTracker.snapshot(), 200)
	})

	mux.HandleFunc("/api/upgrade", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		// New clients send the target already shown in the version badge.
		// Keep empty-body legacy callers working. This is a hint only: the
		// maintenance layer validates a fresh server-side cache and performs
		// an independent live VERSION/SHA256 verification before install.
		expectedVersion := ""
		if r.Body != nil {
			var request struct {
				ExpectedVersion string `json:"expected_version"`
			}
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
			decoder.DisallowUnknownFields()
			if decodeErr := decoder.Decode(&request); decodeErr != nil && !errors.Is(decodeErr, io.EOF) {
				writeJSON(w, map[string]any{"error": "invalid update request"}, 400)
				return
			}
			expectedVersion = request.ExpectedVersion
		}
		if restartCh != nil && !webProcessTestIsolation() {
			if err := PrepareInstalledWebUpgrade(); err != nil {
				writeJSON(w, map[string]any{"error": err.Error()}, http.StatusConflict)
				return
			}
		}
		if !upgradeTracker.begin() {
			writeJSON(w, map[string]any{"error": "update already in progress", "status": upgradeTracker.snapshot()}, 409)
			return
		}
		var result maintenance.UpgradeResult
		var err error
		if expectedVersion != "" {
			result, err = webUpgradeRunnerExpected(version, expectedVersion, upgradeTracker.step)
		} else {
			result, err = webUpgradeRunner(version, upgradeTracker.step)
		}
		if err != nil {
			upgradeTracker.finish("failed", err)
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		if result.RestartRequired && restartCh != nil {
			upgradeTracker.finish("restarting", nil)
		} else {
			upgradeTracker.finish("completed", nil)
		}
		writeJSON(w, result, 200)
		if result.RestartRequired && restartCh != nil {
			select {
			case restartCh <- result:
			default:
			}
		}
	})

	mux.HandleFunc("/api/migrate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeJSON(w, map[string]any{"error": "POST required"}, 405)
			return
		}
		if r.Header.Get("X-Task-Mecca-Action") != "1" {
			writeJSON(w, map[string]any{"error": "maintenance action header required"}, 403)
			return
		}
		var body struct {
			Project      string `json:"project"`
			Choice       string `json:"choice"`
			ExpectedPlan string `json:"expected_plan"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, map[string]any{"error": "invalid JSON"}, 400)
			return
		}
		target := strings.TrimSpace(body.Project)
		if !maintenance.IsManagedProject(target) {
			writeJSON(w, map[string]any{"error": "project is not registered"}, 403)
			return
		}
		result, err := install.MigrateWithPlan(target, version, body.Choice, body.ExpectedPlan)
		if err != nil {
			var required *install.ChoiceRequiredError
			if errors.As(err, &required) {
				writeJSON(w, result, 409)
			} else {
				writeJSON(w, map[string]any{"error": err.Error()}, 409)
			}
			return
		}
		writeJSON(w, map[string]any{
			"ok": true, "status": result.Status, "project": target, "framework_version": version,
			"from_version": result.FromVersion, "to_version": result.ToVersion,
			"instruction_refresh_required": result.InstructionRefreshRequired,
			"changed_instructions":         result.ChangedInstructions,
			"legacy_bootstrap":             result.LegacyBootstrap,
			"backup_path":                  result.BackupPath,
		}, 200)
	})

	mux.HandleFunc("/api/activity/project/filter", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			writeJSON(w, map[string]any{"error": "method not allowed"}, http.StatusMethodNotAllowed)
			return
		}
		project := projectFor(r)
		if !maintenance.ProjectMonitoringAllowed(project) {
			writeJSON(w, map[string]any{"error": "project monitoring unavailable"}, http.StatusForbidden)
			return
		}
		query := r.URL.Query()
		for _, key := range []string{"role", "type", "agent", "round", "from", "until"} {
			if len(query[key]) > 1 {
				writeJSON(w, map[string]any{"error": "duplicate activity filter parameter: " + key}, http.StatusBadRequest)
				return
			}
		}
		filter := activity.SegmentFilter{
			Role:    activity.Role(strings.TrimSpace(query.Get("role"))),
			Type:    activity.Type(strings.TrimSpace(query.Get("type"))),
			AgentID: strings.TrimSpace(query.Get("agent")),
		}
		if value := strings.TrimSpace(query.Get("round")); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil {
				writeJSON(w, map[string]any{"error": "invalid round"}, http.StatusBadRequest)
				return
			}
			filter.Round = &parsed
		}
		if value := strings.TrimSpace(query.Get("from")); value != "" {
			parsed, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				writeJSON(w, map[string]any{"error": "invalid from timestamp"}, http.StatusBadRequest)
				return
			}
			filter.From = &parsed
		}
		if value := strings.TrimSpace(query.Get("until")); value != "" {
			parsed, err := time.Parse(time.RFC3339Nano, value)
			if err != nil {
				writeJSON(w, map[string]any{"error": "invalid until timestamp"}, http.StatusBadRequest)
				return
			}
			filter.Until = &parsed
		}
		if err := filter.Validate(); err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, http.StatusBadRequest)
			return
		}
		readStart := time.Now()
		rows, err := (activity.Ledger{Project: project}).ListCached("")
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
			return
		}
		readMS := time.Since(readStart).Seconds() * 1000
		aggregateStart := time.Now()
		result, err := activity.SummarizeFilteredProject(rows, filter)
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, http.StatusBadRequest)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Server-Timing", fmt.Sprintf("activity_read;dur=%.1f,activity_filter;dur=%.1f", readMS, time.Since(aggregateStart).Seconds()*1000))
		writeJSON(w, result, http.StatusOK)
	})

	mux.HandleFunc("/api/activity/project", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			writeJSON(w, map[string]any{"error": "method not allowed"}, http.StatusMethodNotAllowed)
			return
		}
		project := projectFor(r)
		if !maintenance.ProjectMonitoringAllowed(project) {
			writeJSON(w, map[string]any{"error": "project monitoring unavailable"}, http.StatusForbidden)
			return
		}
		readStarted := time.Now()
		rows, err := (activity.Ledger{Project: project}).ListCached("")
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		readMS := time.Since(readStarted).Seconds() * 1000
		summaryStarted := time.Now()
		lifeEvidence, lifeErr := loadActivityLifecycle(project, time.Now().UTC())
		if lifeErr != nil {
			writeJSON(w, map[string]any{"error": lifeErr.Error()}, http.StatusInternalServerError)
			return
		}
		report := activity.SummarizeProjectWithLifecycle(rows, lifeEvidence.byTask)
		// The Workload dashboard needs aggregates only. Do not ship thousands
		// of full per-backlog timelines; drill into /api/activity for details.
		report.TaskSummaries = nil
		w.Header().Set("Server-Timing", fmt.Sprintf("activity_read;dur=%.1f,activity_aggregate;dur=%.1f", readMS, time.Since(summaryStarted).Seconds()*1000))
		writeJSON(w, report, http.StatusOK)
	})

	mux.HandleFunc("/api/activity", func(w http.ResponseWriter, r *http.Request) {
		trace := newActivityRequestTrace(w, r)
		ctx := r.Context()
		outcome, responseStatus := "interrupted", 0
		if trace != nil {
			stop := trace.watchCancellation(ctx)
			defer func() {
				stop()
				trace.finish(ctx, outcome, responseStatus)
			}()
		}
		respond := func(payload any, status int) {
			if ctx.Err() != nil {
				return
			}
			trace.enter(activityResponse)
			outcome, responseStatus = writeActivityRead(ctx, trace, w, payload, status)
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			respond(map[string]any{"error": "method not allowed"}, http.StatusMethodNotAllowed)
			return
		}
		project := projectFor(r)
		if !maintenance.ProjectMonitoringAllowed(project) {
			respond(map[string]any{"error": "project monitoring unavailable"}, http.StatusForbidden)
			return
		}
		taskID := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("task")))
		if taskID == "" {
			respond(map[string]any{"error": "task query is required"}, http.StatusBadRequest)
			return
		}
		trace.enter(activityLedger)
		readStarted := time.Now()
		now := readStarted.UTC()
		rows, err := (activity.Ledger{Project: project}).ListCached(taskID)
		if err != nil {
			respond(map[string]any{"error": err.Error()}, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		readMS := time.Since(readStarted).Seconds() * 1000
		if ctx.Err() != nil {
			return
		}
		trace.enter(activityAggregate)
		summaryStarted := time.Now()
		lifecycle, findings, lifeErr := readActivityLifecycleAt(project, taskID, now)
		if lifeErr != nil {
			respond(map[string]any{"error": lifeErr.Error()}, http.StatusInternalServerError)
			return
		}
		report := activityReadPayload(ctx, project, taskID, rows, lifecycle, findings, now, trace)
		// Runtime evidence scans are opt-in; normal Activity reads retain their
		// lightweight ledger-only path. A failure never replaces valid data.
		if ctx.Err() != nil {
			return
		}
		if r.URL.Query().Get("runtime_diagnostic") == "1" {
			diagnostic, diagnosticErr := readActivityRuntimeDiagnostic(project, taskID, workflowActivityAt(rows, now), now)
			if diagnosticErr != nil {
				report["runtime_diagnostic_error"] = diagnosticErr.Error()
			} else {
				report["runtime_diagnostic"] = diagnostic
			}
		}
		w.Header().Set("Server-Timing", fmt.Sprintf("activity_read;dur=%.1f,activity_aggregate;dur=%.1f", readMS, time.Since(summaryStarted).Seconds()*1000)+trace.providerTiming())
		respond(report, http.StatusOK)
	})

	mux.HandleFunc("/api/tasks/", func(w http.ResponseWriter, r *http.Request) {
		monitorWaitMS := 0.0
		if guardedAt, ok := r.Context().Value(projectMonitoringStartKey{}).(time.Time); ok {
			monitorWaitMS = time.Since(guardedAt).Seconds() * 1000
		}
		started := time.Now()
		activeProject := projectFor(r)
		activeCtx, ctxErr := webContext(activeProject, "")
		if ctxErr != nil {
			writeJSON(w, map[string]any{"error": ctxErr.Error()}, 500)
			return
		}
		selected, _, err := resolveBacklog(activeProject, activeCtx, r.URL.Query())
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error()}, 500)
			return
		}
		selectionMS := time.Since(started).Seconds() * 1000
		detailStarted := time.Now()
		id := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/tasks/")))
		if r.Method == http.MethodGet && r.URL.Query().Get("projection") == "content" {
			// Static document read: no controller/runtime reconciliation and no
			// notification/lifecycle write. The outer handler checks project
			// registration before allowing this route outside monitoring locks.
			contentStarted := time.Now()
			item, err := backlog.TaskContent(activeProject, selected, id)
			w.Header().Set("Cache-Control", "no-store")
			contentMS := time.Since(contentStarted).Seconds() * 1000
			w.Header().Set("Server-Timing", fmt.Sprintf("selection;dur=%.1f, content;dur=%.1f",
				selectionMS, contentMS))
			if selectionMS+contentMS > 1500 {
				log.Printf("Task Mecca slow content API project=%q task=%q selection_ms=%.0f content_ms=%.0f total_ms=%.0f failed=%t",
					filepath.Base(activeProject), id, selectionMS, contentMS, selectionMS+contentMS, err != nil)
			}
			if err != nil {
				writeJSON(w, map[string]any{"error": err.Error(), "id": id}, http.StatusNotFound)
				return
			}
			writeJSON(w, item, http.StatusOK)
			return
		}
		if r.Method == http.MethodGet && r.URL.Query().Get("projection") == "lifecycle" {
			// Read immutable canonical output without acquiring the monitoring
			// mutex. Refresh is a coalesced control job, never request work.
			projectionStarted := time.Now()
			backlog.ScheduleLifecycleProjectionRefresh(activeProject, selected, func(work func()) bool {
				return maintenance.WithProjectMonitoring(activeProject, work)
			})
			item, available := backlog.ReadLifecycleProjection(activeProject, selected, id)
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Server-Timing", fmt.Sprintf("monitor_wait;dur=0, selection;dur=%.1f, catalog;dur=0, control;dur=0, projection;dur=%.1f, detail;dur=%.1f", selectionMS, time.Since(projectionStarted).Seconds()*1000, time.Since(detailStarted).Seconds()*1000))
			status := http.StatusOK
			if !available {
				status = http.StatusAccepted
			} else if item["not_found"] == true {
				meta, _ := item["snapshot"].(map[string]any)
				if meta["trust"] == "verified" {
					status = http.StatusNotFound
				} else {
					status = http.StatusAccepted
				}
			}
			writeJSON(w, item, status)
			return
		}
		item, profile, err := backlog.TaskDetailWithTimings(activeProject, selected, id)
		w.Header().Set("Server-Timing", fmt.Sprintf("monitor_wait;dur=%.1f, selection;dur=%.1f, catalog;dur=%.1f, readiness;dur=%.1f, control;dur=%.1f, projection;dur=%.1f, detail;dur=%.1f",
			monitorWaitMS, selectionMS, profile.CatalogMS, profile.ReadinessMS, profile.ControlMS, profile.ProjectionMS, time.Since(detailStarted).Seconds()*1000))
		if err != nil {
			writeJSON(w, map[string]any{"error": err.Error(), "id": id}, 404)
			return
		}

		writeJSON(w, reviewerPresentationEnvelope(item, readReviewerPresentation(activeProject, id, nil)), 200)
	})

	sendEmbedded := func(w http.ResponseWriter, name string) {
		data, err := fs.ReadFile(goassets.Template, embeddedRoot+"/web/"+name)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		kind := mime.TypeByExtension(filepath.Ext(name))
		if kind == "" {
			kind = "application/octet-stream"
		}
		if strings.HasPrefix(kind, "text/") || strings.Contains(kind, "javascript") {
			kind = strings.Split(kind, ";")[0] + "; charset=utf-8"
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline' https://cdnjs.cloudflare.com https://cdn.jsdelivr.net; script-src 'self' https://cdnjs.cloudflare.com https://cdn.jsdelivr.net; img-src 'self' data:; connect-src 'self' https://cdnjs.cloudflare.com https://cdn.jsdelivr.net")
		_, _ = w.Write(data)
	}

	mux.HandleFunc("/terminal", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "terminal.html") })
	mux.HandleFunc("/terminal/", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "terminal.html") })
	mux.HandleFunc("/terminal.css", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "terminal.css") })
	mux.HandleFunc("/terminal.js", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "terminal.js") })
	mux.HandleFunc("/theme-boot.js", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "theme-boot.js") })
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "style.css") })
	mux.HandleFunc("/logo.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		sendEmbedded(w, "logo.svg")
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "app.js") })
	mux.HandleFunc("/select-ui.js", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "select-ui.js") })
	mux.HandleFunc("/perf-diagnostics.js", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "perf-diagnostics.js") })
	mux.HandleFunc("/sw.js", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "sw.js") })
	mux.HandleFunc("/manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		sendEmbedded(w, "manifest.webmanifest")
	})
	mux.HandleFunc("/vendor/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		clean := filepath.ToSlash(filepath.Clean(name))
		if !strings.HasPrefix(clean, "vendor/") || strings.Contains(clean, "..") {
			http.NotFound(w, r)
			return
		}
		sendEmbedded(w, clean)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { sendEmbedded(w, "index.html") })

	return previewGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		// These projections reconcile lifecycle/notification/runtime state even
		// on GET. Serialize them with pause/remove and refuse a stopped or absent
		// project before any side effect. Hub and file-presence checks stay readable.
		// Read-only content and lifecycle projections never synchronously write lifecycle/notification
		// state. Its permission check uses the management gate but deliberately
		// avoids the per-project monitoring mutex held by expensive scans.
		// Paused, removed and unregistered projects are still rejected.
		if r.Method == http.MethodGet && ((strings.HasPrefix(path, "/api/tasks/") && (r.URL.Query().Get("projection") == "content" || r.URL.Query().Get("projection") == "lifecycle")) ||
			(path == "/api/backlog/tasks" && r.URL.Query().Get("projection") == "initial")) {
			if !maintenance.ProjectMonitoringAllowed(projectFor(r)) {
				writeJSON(w, map[string]any{"error": "project monitoring is stopped or the folder is unavailable", "monitoring": false}, http.StatusConflict)
				return
			}
			mux.ServeHTTP(w, r)
			return
		}
		projectWrites := path == "/api/backlog/tasks" || path == "/api/snapshot" || path == "/api/attention" || path == "/api/workload" || path == "/api/issues" || strings.HasPrefix(path, "/api/tasks/") || strings.HasPrefix(path, "/api/runtime/") || path == "/api/notifications/deliveries" || path == "/api/notifications/telegram" || path == "/api/notifications/push" || path == "/api/notifications/web"
		if projectWrites {
			r = r.WithContext(stdcontext.WithValue(r.Context(), projectMonitoringStartKey{}, time.Now()))
			if !maintenance.WithProjectMonitoring(projectFor(r), func() { mux.ServeHTTP(w, r) }) {
				writeJSON(w, map[string]any{"error": "project monitoring is stopped or the folder is unavailable; resume monitoring from Hub to use live projections", "monitoring": false}, http.StatusConflict)
			}
			return
		}
		mux.ServeHTTP(w, r)
	})), nil
}

func isTailscaleIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	// Tailscale IPv4 addresses are allocated from 100.64.0.0/10.
	return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
}

func tailscaleIPv4() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			raw := addr.String()
			if slash := strings.IndexByte(raw, '/'); slash >= 0 {
				raw = raw[:slash]
			}
			ip := net.ParseIP(raw)
			if isTailscaleIPv4(ip) {
				return ip.String()
			}
		}
	}
	return ""
}

func resolveWebHost(requested string) (string, string) {
	requested = strings.TrimSpace(requested)
	if requested == "" || strings.EqualFold(requested, "auto") {
		if ts := tailscaleIPv4(); ts != "" {
			return ts, "tailscale"
		}
		return "127.0.0.1", "localhost"
	}
	if strings.EqualFold(requested, "localhost") {
		return "127.0.0.1", "localhost"
	}
	return requested, "explicit"
}

func findListener(host string, port int) (net.Listener, int, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return nil, 0, fmt.Errorf("Task Mecca Web cannot bind %s:%d: %w; another process may already use this port. Use --port <port> to choose another port", host, port, err)
	}
	return listener, listener.Addr().(*net.TCPAddr).Port, nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func scheduleWebRestart(result maintenance.UpgradeResult, config Config, port int) error {
	exe := result.Executable
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil {
			return err
		}
		exe, _ = filepath.EvalSymlinks(exe)
	}
	args := []string{"web", "--foreground", "--project", config.Project, "--host", config.Host, "--port", fmt.Sprint(port), "--no-open", "--web-instance-id", config.InstanceID, "--web-control-token", config.ControlToken}
	if config.Root != "" {
		args = append(args, "--root", config.Root)
	}

	handled, err := prepareManagedWebRestart()
	if err != nil {
		return err
	}
	if handled {
		// launchd owns the macOS background service with KeepAlive=true.
		// A detached watchdog verifies the upgraded Web and restores the
		// preserved executable before kickstarting launchd when health fails.
		return launchdRollbackWatchdog(exe, result.PreviousExecutable, config.InstanceID, port)
	}
	return detachedWebRestartWithRollback(exe, args, GlobalWebRoot(), result.PreviousExecutable, port)
}

var autoTailscaleIPv4Provider = tailscaleIPv4
var directTailscaleTLSProvider = ensureTailscaleTLS

func publishDirectTailscaleFailure(instanceID, message string) {
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Tailscale HTTPS is unavailable"
	}
	if err := updateServiceState(instanceID, func(state *ServiceState) {
		state.TailscaleURL = ""
		state.TLSEnabled = false
		state.TLSError = message
		state.TailscaleManaged = false
		state.TailscaleMode = ""
	}); err == nil {
		fmt.Println("tailscale HTTPS: unavailable")
		fmt.Println("  " + message)
		fmt.Println("  Local Web remains available; inspect: task-mecca web logs")
	}
}

func serveDirectTailscaleHTTPS(server *http.Server, port int, instanceID string, done <-chan struct{}) {
	tlsInfo := directTailscaleTLSProvider()
	select {
	case <-done:
		return
	default:
	}

	if !tlsInfo.Enabled {
		publishDirectTailscaleFailure(instanceID, tlsInfo.Error)
		return
	}

	raw, listenErr := listenTailscaleIP(tlsInfo.IP, port)
	if listenErr != nil {
		publishDirectTailscaleFailure(instanceID, fmt.Sprintf("Tailscale HTTPS cannot bind %s:%d: %v", tlsInfo.IP, port, listenErr))
		return
	}

	tlsConfig, tlsErr := tailscaleTLSConfig(tlsInfo)
	if tlsErr != nil {
		_ = raw.Close()
		publishDirectTailscaleFailure(instanceID, tlsErr.Error())
		return
	}

	remoteListener := tls.NewListener(raw, tlsConfig)
	select {
	case <-done:
		_ = remoteListener.Close()
		return
	default:
	}

	tailscaleURL := fmt.Sprintf("https://%s:%d/", tlsInfo.DNSName, port)
	if err := updateServiceState(instanceID, func(state *ServiceState) {
		state.TailscaleURL = tailscaleURL
		state.TLSEnabled = true
		state.TLSError = ""
		state.TailscaleManaged = false
		state.TailscaleMode = "direct"
	}); err != nil {
		_ = remoteListener.Close()
		return
	}
	fmt.Println("tailscale: " + tailscaleURL)

	serveErr := server.Serve(remoteListener)
	if serveErr != nil && serveErr != http.ErrServerClosed {
		select {
		case <-done:
			return
		default:
			publishDirectTailscaleFailure(instanceID, "Tailscale HTTPS listener stopped: "+serveErr.Error())
		}
	}
}

// configureMacTailscaleAsync runs after the local HTTP listener and service
// identity are available. A slow or broken Tailscale Serve must never delay
// task-mecca web start/restart or its local health check.
func configureMacTailscaleAsync(port int, instanceID string) {
	publish := func(url, mode, message string, managed bool) {
		_ = updateServiceState(instanceID, func(state *ServiceState) {
			state.TailscaleURL = url
			state.TLSEnabled = url != ""
			state.TLSError = message
			state.TailscaleManaged = managed && url != ""
			state.TailscaleMode = mode
		})
	}
	dns, ip, err := tailscaleStatusInfo()
	if err != nil {
		publish("", "unavailable", err.Error(), false)
		return
	}
	url, managed, err := ensureTailscaleServe(dns, port)
	if err != nil {
		publish("", "unavailable", err.Error(), false)
		return
	}
	if url == "" || dns == "" || ip == "" {
		publish("", "unavailable", "Tailscale Serve address unavailable", false)
		return
	}
	verifyErr := verifyTailscaleEndpoint(dns, ip, port, instanceID, 2*time.Second)
	if verifyErr != nil {
		firstErr := verifyErr
		if _, applyErr := applyTailscaleServe(port); applyErr == nil {
			verifyErr = verifyTailscaleEndpoint(dns, ip, port, instanceID, 2*time.Second)
		} else {
			verifyErr = fmt.Errorf("Serve reapply failed after verification (%v): %w", firstErr, applyErr)
		}
		if verifyErr != nil && managed {
			beforeReset := verifyErr
			if resetErr := refreshOwnedTailscaleServe(dns, port); resetErr == nil {
				verifyErr = verifyTailscaleEndpoint(dns, ip, port, instanceID, 2*time.Second)
			} else {
				verifyErr = fmt.Errorf("Serve reset failed after verification (%v): %w", beforeReset, resetErr)
			}
		}
	}
	if verifyErr != nil {
		publish("", "unavailable", verifyErr.Error(), false)
		return
	}
	publish(url, "serve", "", managed)
}

// PrepareForeground isolates a CLI test child's state from its inherited home.
// The caller defers cleanup when isolation was enabled.
func (config *Config) PrepareForeground() (cleanup func(), err error) {
	if !webProcessTestIsolation() {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "task-mecca-web-test-*")
	if err != nil {
		return nil, err
	}
	global := isGlobalWebRoot(config.Project)
	parentHome, hadParentHome := os.LookupEnv("TASK_MECCA_HOME")
	if err := os.Setenv("TASK_MECCA_HOME", dir); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	if global {
		config.Project = GlobalWebRoot()
	}
	config.statePath = filepath.Join(dir, "state.json")
	config.Host = "127.0.0.1"
	config.OpenBrowser = false
	if config.Port == DefaultPort {
		config.Port = 0
	}
	return func() {
		if hadParentHome {
			_ = os.Setenv("TASK_MECCA_HOME", parentHome)
		} else {
			_ = os.Unsetenv("TASK_MECCA_HOME")
		}
		_ = os.RemoveAll(dir)
	}, nil
}

func Run(config Config) error {
	// The Preview listener must never enter the normal Tailscale/auto-host
	// management path. Explicit loopback is mandatory for a Preview child.
	// Docker's isolated network requires the child to listen inside its
	// container. Only a sandbox-marked child may bind beyond loopback; Docker
	// publishes this port exclusively to the parent's 127.0.0.1.
	if PreviewMode() && !(config.Host == "127.0.0.1" || config.Host == "localhost" ||
		(config.Host == "0.0.0.0" && os.Getenv("TASK_MECCA_PREVIEW_SANDBOX") == "docker")) {
		return errors.New("Preview Web must bind to loopback or a Docker-isolated container")
	}
	if config.Port <= 0 && config.statePath == "" {
		config.Port = DefaultPort
	}
	if config.InstanceID == "" || config.ControlToken == "" {
		id, token, idErr := NewServiceIdentity()
		if idErr != nil {
			return idErr
		}
		config.InstanceID = id
		config.ControlToken = token
	}
	if config.StartedAt == "" {
		config.StartedAt = time.Now().Format(time.RFC3339)
	}

	restartCh := make(chan maintenance.UpgradeResult, 1)
	stopCh := make(chan struct{}, 1)
	handler, err := handler(config.Project, config.Root, config.Version, config.InstanceID, config.ControlToken, restartCh, stopCh)
	if err != nil {
		return err
	}
	if config.statePath != "" {
		isolatedHandler := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				switch r.URL.Path {
				case "/api/upgrade", "/api/channel-switch", "/api/admin/restart", "/api/environment/enter-pr", "/api/environment/return-dev", "/api/runtime/hooks":
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": errWebProcessTestIsolation.Error()})
					return
				}
			}
			isolatedHandler.ServeHTTP(w, r)
		})
	}

	requestedHost := strings.TrimSpace(config.Host)
	autoMode := requestedHost == "" || strings.EqualFold(requestedHost, "auto")
	var primaryListener net.Listener
	localURL := ""
	tailscaleURL := ""
	tailscaleManaged := false
	tailscaleMode := ""
	tlsError := ""
	bindHost := ""
	directTLSPending := false
	macTLSPending := false
	port := config.Port

	if autoMode {
		bindHost = "127.0.0.1"
		primaryListener, port, err = findListener(bindHost, config.Port)
		if err != nil {
			return err
		}
		localURL = fmt.Sprintf("http://127.0.0.1:%d/", port)

		if runtime.GOOS == "darwin" && !webProcessTestIsolation() {
			// Publish the local listener and health before querying/reconfiguring
			// Tailscale. On failure, the existing local Web must remain usable.
			macTLSPending = true
			tailscaleMode = "initializing"
		} else if runtime.GOOS != "darwin" && autoTailscaleIPv4Provider() != "" {
			// Windows/Linux HTTPS setup can involve a slow first certificate
			// provision. Publish the local service first and finish HTTPS in
			// the background so startup success never depends on that latency.
			directTLSPending = true
			tailscaleMode = "initializing"
		}
	} else {
		host, hostMode := resolveWebHost(requestedHost)
		bindHost = host
		primaryListener, port, err = findListener(host, config.Port)
		if err != nil {
			return err
		}
		localURL = fmt.Sprintf("http://%s:%d/", host, port)
		if hostMode == "tailscale" {
			tlsError = "explicit Tailscale IP binding uses HTTP; use --host auto for managed HTTPS"
		}
	}

	ctx := context{}
	if !isGlobalWebRoot(config.Project) {
		ctx, err = webContext(config.Project, config.Root)
		if err != nil {
			_ = primaryListener.Close()
			return err
		}
	}

	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	primaryErrCh := make(chan error, 1)
	go func() { primaryErrCh <- server.Serve(primaryListener) }()

	preferredURL := localURL
	if preferredURL == "" {
		preferredURL = tailscaleURL
	}
	statePath := config.statePath
	if statePath == "" {
		statePath = webStatePath()
	}
	if err = writeServiceStateAt(statePath, ServiceState{
		PID: os.Getpid(), InstanceID: config.InstanceID, ControlToken: config.ControlToken,
		Host: requestedHost, Port: port, URL: preferredURL, LocalURL: localURL, TailscaleURL: tailscaleURL,
		TLSEnabled: tailscaleURL != "", TLSError: tlsError,
		TailscaleManaged: tailscaleManaged, TailscaleMode: tailscaleMode,
		Version: config.Version, Project: config.Project, StartedAt: config.StartedAt, Running: true,
	}); err != nil {
		_ = primaryListener.Close()
		return err
	}
	defer removeServiceStateAt(statePath, config.InstanceID, os.Getpid())
	if macTLSPending {
		go configureMacTailscaleAsync(port, config.InstanceID)
	}

	fmt.Println("Task Mecca Web UI")
	if localURL != "" {
		fmt.Println("local:     " + localURL)
	}
	if tailscaleURL != "" {
		fmt.Println("tailscale: " + tailscaleURL)
	} else if directTLSPending || macTLSPending {
		fmt.Println("tailscale HTTPS: initializing in background")
	} else if autoMode && !webProcessTestIsolation() && tailscaleIPv4() != "" {
		fmt.Println("tailscale HTTPS: unavailable")
		if tlsError != "" {
			fmt.Println("  " + tlsError)
		}
		if runtime.GOOS == "darwin" {
			fmt.Println("  Task Mecca could not configure Tailscale Serve; inspect: task-mecca web logs")
		} else {
			fmt.Println("  Direct HTTPS was not verified; inspect: task-mecca web logs")
		}
	}
	if !autoMode {
		fmt.Println("network: explicit bind · " + bindHost)
	}
	// Monitoring belongs to the Web service process, not a browser/SSE client.
	monitorCtx, stopMonitor := stdcontext.WithCancel(stdcontext.Background())
	defer stopMonitor()
	go runOperationMonitor(monitorCtx, config.Project)

	if ctx.selected != "" {
		mode := "(auto)"
		if ctx.explicit {
			mode = "(explicit)"
		}
		fmt.Printf("backlog: %s %s\n", ctx.selected, mode)
	} else {
		fmt.Println("backlog: not initialized (Registrar creates data/backlog on first registration)")
	}
	fmt.Println("maintenance actions require explicit UI confirmation · Ctrl+C to stop")
	access := map[string]any{}
	if !isGlobalWebRoot(config.Project) {
		access = backlog.AccessObservation(config.Project)
	}
	if access["restriction_current"] == true {
		fmt.Println("WARNING: current runtime restriction detected · subagent dispatch will remain blocked until a fresh preflight succeeds")
	} else if access["checked_at"] != nil {
		fmt.Printf("access: last observed %s · fresh active preflight runs automatically before dispatch\n", strings.ToUpper(fmt.Sprint(access["status"])))
	} else {
		fmt.Println("access: not yet observed · fresh active preflight runs automatically before dispatch")
	}

	if config.OpenBrowser && localURL != "" {
		go func() { time.Sleep(200 * time.Millisecond); openBrowser(localURL) }()
	}

	lifecycleDone := make(chan struct{})
	if directTLSPending {
		go serveDirectTailscaleHTTPS(server, port, config.InstanceID, lifecycleDone)
	}

	shutdown := func() error {
		close(lifecycleDone)
		shutdownCtx, cancel := stdcontext.WithTimeout(stdcontext.Background(), 2*time.Second)
		shutdownErr := server.Shutdown(shutdownCtx)
		cancel()
		serveErr := <-primaryErrCh
		if shutdownErr != nil {
			return shutdownErr
		}
		if serveErr != nil && serveErr != http.ErrServerClosed {
			return serveErr
		}
		return nil
	}

	for {
		select {
		case result := <-restartCh:
			time.Sleep(250 * time.Millisecond)
			if restartErr := scheduleWebRestart(result, config, port); restartErr != nil {
				fmt.Fprintln(os.Stderr, "Task Mecca Web restart failed:", restartErr)
				continue
			}
			return shutdown()
		case <-stopCh:
			time.Sleep(100 * time.Millisecond)
			return shutdown()
		case serveErr := <-primaryErrCh:
			close(lifecycleDone)
			if serveErr != nil && serveErr != http.ErrServerClosed {
				return serveErr
			}
			return nil
		}
	}
}

func LogEnabled() bool { return os.Getenv("TASK_MECCA_WEB_LOG") == "1" }
