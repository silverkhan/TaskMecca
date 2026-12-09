package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/projectguard"
	"github.com/silverkhan/TaskMecca/internal/runtimeobs"
)

type batchTask struct {
	WorkerNotes        bool     `json:"worker_notes,omitempty"`
	RootNotes          bool     `json:"root_notes,omitempty"`
	RootSession        string   `json:"root_session,omitempty"`
	Key                string   `json:"key"`
	ID                 string   `json:"id"`
	Path               string   `json:"path"`
	SourceSHA256       string   `json:"source_sha256,omitempty"`
	DependsOn          []string `json:"depends_on"`
	ContentSHA256      string   `json:"content_sha256"`
	EventID            string   `json:"event_id"`
	RegistrationSHA256 string   `json:"registration_sha256,omitempty"`
}

type batchPlan struct {
	Status         string      `json:"status"`
	Project        string      `json:"project"`
	Prefix         string      `json:"prefix"`
	RequestID      string      `json:"request_id"`
	ManifestSHA256 string      `json:"manifest_sha256"`
	PlanDigest     string      `json:"plan_digest"`
	Folder         string      `json:"folder"`
	CatalogSHA256  string      `json:"catalog_sha256"`
	Tasks          []batchTask `json:"tasks"`
	Written        bool        `json:"written"`
}

type batchResult struct {
	ExecutionCollection *registrationCollectionStatus `json:"execution_collection,omitempty"`
	Status              string                        `json:"status"`
	RequestID           string                        `json:"request_id"`
	PlanDigest          string                        `json:"plan_digest"`
	Tasks               []batchItemResult             `json:"tasks"`
	Written             bool                          `json:"written"`
	NextAction          string                        `json:"next_action,omitempty"`
	Error               string                        `json:"error,omitempty"`
}

type batchItemResult struct {
	Key               string `json:"key"`
	ID                string `json:"id"`
	File              string `json:"file"`
	State             string `json:"state,omitempty"`
	Location          string `json:"location,omitempty"`
	Registered        bool   `json:"registered"`
	LifecycleRecorded bool   `json:"lifecycle_recorded"`
	Error             string `json:"error,omitempty"`
}

var safeBatchRequest = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)
var safeBatchKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._/-]{0,190}$`)

func batchUsage(out io.Writer) {
	fmt.Fprintln(out, "task-mecca contract plan --project DIR --input FILE --request-id KEY [--prefix B] --json")
	fmt.Fprintln(out, "task-mecca contract apply --project DIR --input FILE --request-id KEY --expect-plan DIGEST --approve [--prefix B] --json")
	fmt.Fprintln(out, "task-mecca contract status --project DIR --request-id KEY --json")
	fmt.Fprintln(out, "plan is read-only; apply registers tasks only (never authorizes execution). Retry with same key/input/digest.")
}

func runContractBatchCLI(action string, args []string, out, stderr io.Writer) (exitCode int) {
	flags := flag.NewFlagSet("contract "+action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	project := flags.String("project", ".", "exact project root")
	collectionProject := flags.String("collection-project", "", "owned isolated collection destination")
	requireCollection := flags.Bool("require-collection", false, "hold registration business work unless its current collector START and phase ACK succeed")
	input := flags.String("input", "-", "JSON manifest (or - for stdin)")
	requestID := flags.String("request-id", "", "stable registration request identity")
	prefix := flags.String("prefix", "B", "backlog ID prefix")
	expect := flags.String("expect-plan", "", "plan digest from read-only plan")
	approve := flags.Bool("approve", false, "explicit approval to register (never execution approval)")
	asJSON := flags.Bool("json", false, "machine-readable JSON")
	explanation := flags.String("explanation", "", "concrete current registration description")
	language := flags.String("language", "", "explicit explanation language: ko|en")
	fallback := flags.String("fallback-language", "", "explicit conversation fallback")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	chosenLanguage, languageErr := activityExplanationLanguage(*language, *fallback)
	if languageErr != nil {
		fmt.Fprintln(stderr, languageErr)
		return 2
	}
	*language = chosenLanguage
	if *language != "" && *language != "ko" && *language != "en" {
		fmt.Fprintln(stderr, "--language must be ko or en")
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional argument")
		return 2
	}
	if !safeBatchRequest.MatchString(*requestID) {
		fmt.Fprintln(stderr, "--request-id must be 1-96 letters/digits/-/_")
		return 2
	}
	if !regexp.MustCompile(`^[A-Z]+$`).MatchString(*prefix) {
		fmt.Fprintln(stderr, "--prefix must contain uppercase A-Z only")
		return 2
	}
	if action == "apply" && (!*approve || *expect == "") {
		fmt.Fprintln(stderr, "apply requires --approve and --expect-plan from contract plan; registration does not authorize execution")
		return 2
	}
	if action == "plan" && (*approve || *expect != "") {
		fmt.Fprintln(stderr, "plan never accepts approval or expected digest")
		return 2
	}
	abs, err := filepath.Abs(*project)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	hostProject := abs
	if action == "apply" && *collectionProject == "" {
		if source, e := runtimeobs.StaffedCollectionSource(abs); e != nil || source != "" {
			fmt.Fprintln(stderr, "staffed fixture registration requires canonical host and --collection-project")
			return 1
		}
	}
	if *collectionProject != "" {
		actor, scope, e := runtimeobs.CollectionActorWithScope(hostProject, *collectionProject, time.Now().UTC())
		if e != nil {
			fmt.Fprintln(stderr, e)
			return 1
		}
		if action == "apply" && scope.Staff != nil && actor.Role != "registrar" {
			fmt.Fprintln(stderr, "only the designated Registrar may register staffed-fixture tasks")
			return 1
		}
		abs = *collectionProject
	}
	// plan/status remain read-only, including runtime storage.
	var collection *registrationBoundary
	if action == "apply" {
		collection = beginRegistrationBoundary(abs, *requestID, stderr, *explanation, *language, hostProject)
		var originalErrors bytes.Buffer
		stderr = io.MultiWriter(stderr, &originalErrors)
		defer func() { collection.finish(exitCode, originalErrors.String()) }()
		if (*requireCollection || *collectionProject != "") && (!collection.started || collection.firstError != nil) {
			status := collection.status()
			if *asJSON {
				_ = json.NewEncoder(out).Encode(map[string]any{"ok": false, "business_started": false, "execution_collection": status, "next_action": "Collector owner: reconcile the exact request/start boundary ACK and retry the same request; original failures remain durable."})
			}
			fmt.Fprintln(stderr, "managed registration held before business work: current collector START/phase ACK failed")
			return 1
		}
	}
	if action == "status" {
		path := batchJournalPath(abs, *requestID)
		if err := safeBatchFolder(path, abs); err != nil {
			return printBatchResult(batchResult{RequestID: *requestID, Status: "unknown", Error: err.Error(), NextAction: batchReconcileAction}, *asJSON, out, stderr)
		}
		plan, err := readBatchPlan(path)
		if err != nil {
			fmt.Fprintln(stderr, err)
			if *asJSON {
				_ = printBatchResult(batchResult{RequestID: *requestID, Status: "unknown", Error: err.Error(), NextAction: batchReconcileAction}, true, out, stderr)
			}
			return 1
		}
		if plan.Project != abs || plan.RequestID != *requestID {
			return printBatchResult(batchResult{RequestID: *requestID, Status: "unknown", Error: "batch journal project or request does not match", NextAction: batchReconcileAction}, *asJSON, out, stderr)
		}
		result := batchStatus(plan)
		return printBatchResult(result, *asJSON, out, stderr)
	}
	raw, err := readContractInput(*input)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var manifest contractManifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&manifest); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var more any
	if err := dec.Decode(&more); err != io.EOF {
		fmt.Fprintln(stderr, "manifest must contain one JSON document")
		return 2
	}
	manifestHash := hashBatchBytes(raw)
	if action == "plan" {
		if code := validateContractBatchInput(abs, &manifest, *asJSON, out, stderr); code != 0 {
			return code
		}
		plan, err := makeContractBatchPlan(abs, *prefix, *requestID, manifest, manifestHash)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if *asJSON {
			return emitBatchJSON(plan, out, stderr)
		}
		fmt.Fprintf(out, "Plan %s (%d tasks), no files written\n", plan.PlanDigest, len(plan.Tasks))
		for _, item := range plan.Tasks {
			fmt.Fprintf(out, "%s -> %s, depends_on=%s\n", item.Key, item.ID, strings.Join(item.DependsOn, ","))
		}
		return 0
	}
	releaseGuard, err := projectguard.AcquireWrite(abs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer releaseGuard()
	release, err := lockBatchRegistration(abs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	defer release()
	path := batchJournalPath(abs, *requestID)
	if err := safeBatchFolder(path, abs); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	plan, err := readBatchPlan(path)
	newPlan := errors.Is(err, os.ErrNotExist)
	var completedReplay *batchResult
	if !newPlan {
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if plan.ManifestSHA256 != manifestHash || plan.Prefix != *prefix || plan.PlanDigest != *expect || plan.Project != abs || plan.RequestID != *requestID {
			fmt.Fprintln(stderr, "IDEMPOTENCY_CONFLICT: request already used different manifest, project, prefix or plan digest")
			return 3
		}
		// Exact, fully registered replays use the original durable evidence.
		// Current input rules apply only when registration can still write.
		if evidence := batchStatus(plan); evidence.Status == "success" {
			completedReplay = &evidence
		}
	}
	if completedReplay == nil {
		if code := validateContractBatchInput(abs, &manifest, *asJSON, out, stderr); code != 0 {
			return code
		}
	}
	if newPlan {
		plan, err = makeContractBatchPlan(abs, *prefix, *requestID, manifest, manifestHash)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if plan.PlanDigest != *expect {
			fmt.Fprintln(stderr, "STALE_PLAN: project/backlog/input changed; run contract plan again")
			return 3
		}
		if err = writeBatchPlan(path, plan); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	collection.phase("registration_apply")
	collection.bestEffort = !*requireCollection && *collectionProject == ""
	if !collection.bestEffort {
		if !collection.started || collection.disabled || collection.identityLost || collection.firstError != nil {
			if *asJSON {
				_ = json.NewEncoder(out).Encode(map[string]any{"ok": false, "business_started": false, "execution_collection": collection.status(), "next_action": "Collector owner: reconcile registration_apply phase ACK and retry this exact request; no business registration was performed."})
			}
			fmt.Fprintln(stderr, "managed registration held: registration_apply phase ACK failed before business work")
			return 1
		}
	}
	var result batchResult
	if completedReplay != nil {
		result = *completedReplay
	} else {
		result = applyContractBatch(plan, manifest, collection)
	}
	collection.linkRegisteredItems(plan, result)
	resultCode := 0
	if result.Status != "success" {
		resultCode = 3
	}
	collection.finish(resultCode, result.Error)
	result.ExecutionCollection = collection.status()
	if *asJSON {
		if err := json.NewEncoder(out).Encode(result); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		fmt.Fprintf(out, "%s: %d tasks, request=%s\n", result.Status, len(result.Tasks), result.RequestID)
		for _, item := range result.Tasks {
			fmt.Fprintf(out, "%s %s registered=%t lifecycle=%t %s\n", item.Key, item.ID, item.Registered, item.LifecycleRecorded, item.Error)
		}
		if result.Error != "" {
			fmt.Fprintln(out, result.Error)
		}
		if result.NextAction != "" {
			fmt.Fprintln(out, result.NextAction)
		}
	}
	if result.Status != "success" {
		return 3
	}
	return 0
}

func validateContractBatchInput(project string, manifest *contractManifest, asJSON bool, out, stderr io.Writer) int {
	findings := validateContractManifest(*manifest)
	for i, t := range manifest.Tasks {
		if !safeBatchKey.MatchString(t.Key) {
			findings = append(findings, contractFinding{Code: "INVALID_KEY", Path: fmt.Sprintf("tasks[%d].key", i), Message: "use stable ASCII source keys without spaces or newlines"})
		}
	}
	if len(findings) > 0 {
		result := contractResult{Status: "invalid", TaskCount: len(manifest.Tasks), Findings: findings, Written: false}
		return emitContractResult(result, asJSON, out, stderr, 2)
	}
	// Reuse the project's active canonical taxonomy; never silently create tags.
	for i := range manifest.Tasks {
		for j, tag := range manifest.Tasks[i].Tags {
			answer, tagErr := backlog.TagResolve(project, tag)
			if tagErr != nil {
				fmt.Fprintln(stderr, tagErr)
				return 2
			}
			found, _ := answer["found"].(bool)
			definition, _ := answer["tag"].(backlog.TagDefinition)
			if !found || definition.Status != "active" {
				fmt.Fprintf(stderr, "UNKNOWN_TAG tasks[%d].tags[%d]: %q must resolve to an active project tag\n", i, j, tag)
				return 2
			}
			manifest.Tasks[i].Tags[j] = definition.Canonical
		}
	}
	return 0
}

func emitBatchJSON(value any, out, stderr io.Writer) int {
	if err := json.NewEncoder(out).Encode(value); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
func printBatchResult(v batchResult, asJSON bool, out, stderr io.Writer) int {
	if asJSON {
		if err := json.NewEncoder(out).Encode(v); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(out, "%s request=%s\n", v.Status, v.RequestID)
	for _, task := range v.Tasks {
		fmt.Fprintf(out, "%s %s registered=%t event=%t %s %s\n", task.Key, task.ID, task.Registered, task.LifecycleRecorded, task.File, task.Error)
	}
	return 0
}
func hashBatchBytes(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
func batchJournalPath(project, id string) string {
	return filepath.Join(project, "_task_mecca", "data", "cli_batches", id+".json")
}

func makeContractBatchPlan(project, prefix, request string, m contractManifest, manifestSHA string) (batchPlan, error) {
	plan := batchPlan{Status: "ready", Project: project, Prefix: prefix, RequestID: request, ManifestSHA256: manifestSHA, Tasks: []batchTask{}, Written: false}
	folder, err := backlog.Select(project, "")
	if err != nil {
		return plan, err
	}
	if folder == "" {
		folder = filepath.Join(project, "_task_mecca", "data", "backlog")
	}
	plan.Folder = folder
	if err := safeBatchFolder(folder, project); err != nil {
		return plan, err
	}
	rows, err := backlog.Catalog(project, "")
	if err != nil {
		return plan, err
	}
	var catalog strings.Builder
	maxID := 0
	for _, row := range rows {
		fmt.Fprintf(&catalog, "%s\x00%s\x00%s\n", row.ID, row.Path, hashBatchBytes([]byte(row.RawMarkdown)))
		if strings.HasPrefix(row.ID, prefix+"-") {
			n, e := strconv.Atoi(strings.TrimPrefix(row.ID, prefix+"-"))
			if e == nil && n > maxID {
				maxID = n
			}
		}
		for _, task := range m.Tasks {
			if row.Fields["외부키"] != "" && row.Fields["외부키"] == task.Key {
				return plan, fmt.Errorf("EXTERNAL_KEY_EXISTS: %s already registered as %s", task.Key, row.ID)
			}
		}
	}
	plan.CatalogSHA256 = hashBatchBytes([]byte(catalog.String()))
	ids := map[string]string{}
	for i, task := range m.Tasks {
		number := maxID + i + 1
		if number > 999999 {
			return plan, fmt.Errorf("ID_LIMIT: no next %s identifier", prefix)
		}
		ids[task.Key] = fmt.Sprintf("%s-%d", prefix, number)
	}
	for i, task := range m.Tasks {
		number := maxID + i + 1
		id := ids[task.Key]
		var deps []string
		for _, key := range task.DependsOn {
			deps = append(deps, ids[key])
		}
		slugHash := hashBatchBytes([]byte(task.Key))[:10]
		path := filepath.Join(folder, fmt.Sprintf("%06d.%s.item-%s.todo.md", number, id, slugHash))
		content := renderRegisteredContract(task, id, deps)
		if err := verifyRenderedContract(task, content); err != nil {
			return plan, fmt.Errorf("FIELD_PRESERVATION %s: %w", task.Key, err)
		}
		item := batchTask{Key: task.Key, ID: id, Path: path, ContentSHA256: hashBatchBytes([]byte(content)), EventID: backlog.LifecycleEventID(id, "registered", "cli-batch:"+request+":"+task.Key), DependsOn: deps}
		item.RegistrationSHA256, err = batchRegistrationDigest(content, id, task.Key)
		if err != nil {
			return plan, fmt.Errorf("rendered registration document for %s: %w", id, err)
		}
		if task.SourceText != "" {
			item.SourceSHA256 = hashBatchBytes([]byte(task.SourceText))
		}
		plan.Tasks = append(plan.Tasks, item)
	}
	plan.PlanDigest = batchPlanDigest(plan)
	return plan, nil
}

func batchPlanDigest(plan batchPlan) string {
	body, _ := json.Marshal(struct {
		Project   string
		Prefix    string
		RequestID string
		Manifest  string
		Folder    string
		Catalog   string
		Tasks     []batchTask
	}{plan.Project, plan.Prefix, plan.RequestID, plan.ManifestSHA256, plan.Folder, plan.CatalogSHA256, plan.Tasks})
	return hashBatchBytes(body)
}

// Never write into a symlinked backlog directory; do not escape the project boundary.
func safeBatchFolder(folder, project string) error {
	relative, err := filepath.Rel(project, folder)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("unsafe backlog folder outside project")
	}
	for cur := folder; ; cur = filepath.Dir(cur) {
		info, err := os.Lstat(cur)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink path component denied: %s", cur)
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if cur == project {
			break
		}
		if filepath.Dir(cur) == cur {
			return errors.New("project boundary missing")
		}
	}
	return nil
}

func renderRegisteredContract(task contractTask, id string, deps []string) string {
	return renderContractMarkdown(task, contractRenderOptions{id: id, dependencies: deps})
}

// Reconstruct historical evidence only. New plans render directly with the
// assigned ID so replacement text can never change a manifest field.
func renderLegacyRegisteredContract(task contractTask, id string, deps []string) string {
	source := renderContractMarkdown(task, contractRenderOptions{legacy: true})
	source = strings.Replace(source, "# <ID> ", "# "+id+" ", 1)
	source = strings.Replace(source, "- 상태·결과: 등록 전 검토", "- 상태·결과: 등록됨", 1)
	source = strings.Replace(source, "- 확인·후속: ID 및 선행관계는 실제 등록 시 확정", "- 확인·후속: 등록 완료; 실행 승인·구현 완료와 별개", 1)
	if len(task.DependsOn) > 0 {
		source = strings.Replace(source, "- 선행: 미연결 외부 키 ["+strings.Join(task.DependsOn, ", ")+"]", "- 선행: "+strings.Join(deps, ", "), 1)
	}
	source = strings.Replace(source, "## 핵심 요약\n", "- 외부키: "+task.Key+"\n\n## 핵심 요약\n", 1)
	return source
}

func writeBatchPlan(path string, p batchPlan) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	staging, err := os.CreateTemp(filepath.Dir(path), ".batch-plan-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(staging.Name())
	if _, err = staging.Write(append(body, '\n')); err == nil {
		err = staging.Sync()
	}
	if closeErr := staging.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(staging.Name(), path); err != nil {
		return fmt.Errorf("atomic batch journal creation failed: %w", err)
	}
	return nil
}

func readBatchPlan(path string) (batchPlan, error) {
	var plan batchPlan
	info, err := os.Lstat(path)
	if err != nil {
		return plan, err
	}
	if !info.Mode().IsRegular() {
		return plan, errors.New("batch journal is not a regular file")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return plan, err
	}
	err = json.Unmarshal(body, &plan)
	if err == nil {
		if plan.PlanDigest == "" || plan.RequestID == "" || len(plan.Tasks) == 0 {
			err = errors.New("incomplete batch journal")
		}
	}
	return plan, err
}

// A retry retains any already-written registration's original actor episode.
// Only a new actual registration captures the admitted current Registrar.
func batchRegistrationFact(item batchTask, request string, collector *registrationBoundary, prior []backlog.LifecycleTransition) backlog.LifecycleTransition {
	fact := backlog.LifecycleTransition{TaskID: item.ID, EventID: item.EventID, Kind: "registered", Actor: "/root/registrar", EvidenceSource: "registrar_report", EvidenceRef: "cli-batch:" + request}
	if item.RootNotes {
		fact.Actor, fact.EvidenceSource = "/root", "root_report"
	} else if item.WorkerNotes {
		fact.Actor, fact.EvidenceSource = "/root/worker", "worker_report"
	}
	for _, old := range prior {
		if old.EventID == fact.EventID && old.TaskID == fact.TaskID && old.Kind == fact.Kind && old.Actor == fact.Actor && old.EvidenceSource == fact.EvidenceSource && old.EvidenceRef == fact.EvidenceRef {
			return old
		}
	}
	if collector != nil && collector.base.Role == "registrar" {
		fact.AttemptID = collector.base.AttemptID
	}
	return fact
}

func applyContractBatch(plan batchPlan, m contractManifest, admitted ...*registrationBoundary) batchResult {
	r := batchResult{Status: "success", RequestID: plan.RequestID, PlanDigest: plan.PlanDigest, Tasks: []batchItemResult{}, Written: true}
	var collector *registrationBoundary
	if len(admitted) > 0 {
		collector = admitted[0]
	}
	if collector != nil {
		if !collector.started || collector.disabled || collector.identityLost || collector.firstError != nil {
			if !collector.bestEffort {
				r.Status, r.Written, r.Error = "failed", false, "managed registration_apply ACK unresolved; preserve original collector error and retry exact request"
				return r
			}
			collector = nil
		} else if err := collector.verifyCurrent(); err != nil {
			collector.collectError("registration_apply", err)
			if !collector.bestEffort {
				r.Status, r.Written, r.Error = "failed", false, "managed registration actor changed before business: "+err.Error()
				return r
			}
			collector = nil
		}
	}
	if len(plan.Tasks) != len(m.Tasks) {
		r.Status = "failed"
		r.Error = "manifest/journal item count mismatch"
		return r
	}
	evidence := inspectBatchEvidence(plan, &m)
	r = evidence.result(plan)
	if evidence.unknown || evidence.blocked || len(evidence.pending) == 0 {
		return r
	}

	documents := make([][]byte, len(evidence.pending))
	for n, i := range evidence.pending {
		item := plan.Tasks[i]
		content := renderRegisteredContract(m.Tasks[i], item.ID, item.DependsOn)
		if err := verifyRenderedContract(m.Tasks[i], content); err != nil {
			r.Status, r.NextAction = "unknown", batchReconcileAction
			r.Tasks[i].Error = fmt.Sprintf("FIELD_PRESERVATION %s: %v", item.Key, err)
			return r
		}
		raw := []byte(content)
		digest, err := batchRegistrationDigest(content, item.ID, item.Key)
		if hashBatchBytes(raw) != item.ContentSHA256 || err != nil || digest != item.RegistrationSHA256 {
			r.Status, r.NextAction = "unknown", batchReconcileAction
			r.Tasks[i].Error = "manifest and journal do not reproduce the original registration document"
			return r
		}
		documents[n] = raw
	}
	if err := os.MkdirAll(plan.Folder, 0755); err != nil {
		r.Status, r.Error = "failed", err.Error()
		return r
	}
	for n, i := range evidence.pending {
		item := plan.Tasks[i]
		fact := batchRegistrationFact(item, plan.RequestID, collector, nil)
		if err := registerPendingBatchItem(plan, item, fact, documents[n]); err != nil {
			r = inspectBatchEvidence(plan, &m).result(plan)
			r.Status, r.Error = "partial", fmt.Sprintf("%s: %v", item.ID, err)
			if r.NextAction == "" {
				r.NextAction = batchReconcileAction
			}
			return r
		}
		if collector != nil {
			collector.registeredItems = append(collector.registeredItems, runtimeobs.RegistrationItem{Key: item.Key, TaskID: item.ID, EventID: item.EventID})
		}
		r.Written = true
	}
	result := inspectBatchEvidence(plan, &m).result(plan)
	result.Written = r.Written
	return result
}

func registerPendingBatchItem(plan batchPlan, item batchTask, fact backlog.LifecycleTransition, document []byte) error {
	path := batchIntentPath(plan, item)
	intent, err := json.Marshal(batchWriteIntent{PlanDigest: plan.PlanDigest, Fact: fact})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err := publishBatchFile(path, intent); err != nil {
		return fmt.Errorf("write registration intent: %w", err)
	}
	if err := publishBatchFile(item.Path, document); err != nil {
		return fmt.Errorf("write canonical item: %w", err)
	}
	_, err = backlog.RecordLifecycleTransition(plan.Project, fact, time.Now())
	return err
}

func publishBatchFile(path string, expected []byte) error {
	// Stage and fsync before atomic exclusive publication. A crash leaves
	// only an ignorable staging file, never a truncated canonical task.
	staging, err := os.CreateTemp(filepath.Dir(path), ".cli-batch-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(staging.Name())
	if _, err = staging.Write(expected); err == nil {
		err = staging.Sync()
	}
	if closeErr := staging.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(staging.Name(), path); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("FILE_CONFLICT: destination already exists: %s", path)
		}
		return fmt.Errorf("safe exclusive file publish failed (original retained): %w", err)
	}
	verify, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(verify, expected) {
		return errors.New("file verification failed")
	}
	return nil
}
