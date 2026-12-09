package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/projectguard"
	"github.com/silverkhan/TaskMecca/internal/worklog"
)

var workPrefix = regexp.MustCompile(`^[A-Z]+$`)

func workUsage(out io.Writer) {
	fmt.Fprintln(out, "task-mecca work register --project DIR --input MANIFEST.json [--prefix B] [--session NATIVE-ID]")
	fmt.Fprintln(out, "task-mecca work note --project DIR --key KEY --event-id ID [--kind start|note|wait|resume|finish|phase-start|phase-end] [--span ID] [--type WORK-TYPE] [--session NATIVE-ID] --text TEXT")
	fmt.Fprintln(out, "task-mecca work attach --project DIR --task TASK-ID --key KEY")
	fmt.Fprintln(out, "task-mecca work show --project DIR --key KEY")
	fmt.Fprintln(out, "The manifest contains one Root-authored task. Use its key for notes, even before registration. JSON output is automatic.")
}

func runWorkCLI(args []string, stdin io.Reader, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		workUsage(out)
		return 0
	}
	started := time.Now()
	action := args[0]
	flags := flag.NewFlagSet("work "+action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	project := flags.String("project", ".", "canonical project")
	var input, prefix, key, eventID, kind, text, task, workType, span *string
	session := flags.String("session", "", "provider-native Root session ID, when available")
	switch action {
	case "register":
		input = flags.String("input", "-", "single-task manifest file or - for stdin")
		prefix = flags.String("prefix", "B", "uppercase backlog prefix")
	case "note":
		key = flags.String("key", "", "stable task key")
		eventID = flags.String("event-id", "", "stable event ID, reused on retry")
		kind = flags.String("kind", "note", "start, note, wait, resume, finish, phase-start or phase-end")
		span = flags.String("span", "", "stable paired phase identifier")
		text = flags.String("text", "", "short work note")
		workType = flags.String("type", "", "work type for the note")
	case "attach":
		task = flags.String("task", "", "existing backlog ID")
		fallthrough
	case "show":
		key = flags.String("key", "", "stable task key")
	default:
		workUsage(stderr)
		return 2
	}
	if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil || flags.NArg() != 0 {
		return 2
	}
	reportError := func(err error) int {
		fmt.Fprintln(stderr, err)
		return 1
	}
	root, err := filepath.Abs(*project)
	if err != nil {
		return reportError(err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return reportError(err)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return reportError(errors.New("project must be an existing directory"))
	}
	switch action {
	case "register":
		if !workPrefix.MatchString(*prefix) {
			return reportError(errors.New("prefix must contain uppercase A-Z"))
		}
		var raw []byte
		if *input == "-" {
			raw, err = io.ReadAll(io.LimitReader(stdin, contractMaxInputBytes+1))
		} else {
			raw, err = readContractInput(*input)
		}
		if err != nil {
			return reportError(err)
		}
		manifest, err := workManifest(raw)
		if err != nil {
			return reportError(err)
		}
		result, err := registerWork(root, *prefix, *session, manifest, out, stderr)
		if err != nil {
			return reportError(err)
		}
		if code := printBatchResult(result, true, out, stderr); code != 0 {
			return code
		}
		if result.Status != "success" {
			return 1
		}
		return 0
	case "attach":
		id := strings.ToUpper(strings.TrimSpace(*task))
		if err := attachWork(root, id, *key, *session); err != nil {
			return reportError(err)
		}
		return emitBatchJSON(map[string]string{"task_id": id, "key": *key}, out, stderr)
	case "note":
		note, err := worklog.Append(root, *key, worklog.Note{ID: *eventID, Kind: *kind, Text: *text, Type: *workType, Session: *session, Span: *span})
		if err != nil {
			return reportError(err)
		}
		return emitBatchJSON(struct {
			Note      worklog.Note `json:"note"`
			AckMicros int64        `json:"ack_us"`
		}{note, time.Since(started).Microseconds()}, out, stderr)
	default:
		notes, err := worklog.Read(root, *key)
		if err != nil {
			return reportError(err)
		}
		return emitBatchJSON(notes, out, stderr)
	}
}

func workManifest(raw []byte) (contractManifest, error) {
	var manifest contractManifest
	if len(raw) > contractMaxInputBytes {
		return manifest, errors.New("manifest exceeds input limit")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return manifest, errors.New("expected one JSON document")
	}
	if len(manifest.Tasks) != 1 || !worklog.ValidKey(manifest.Tasks[0].Key) {
		return manifest, errors.New("work register requires exactly one task with a stable key")
	}
	if manifest.Tasks[0].RolePolicy != nil {
		return manifest, errors.New("use the managed contract flow for tasks with an explicit role policy")
	}
	if registrant := manifest.Tasks[0].RegisteredBy; registrant != "" && registrant != "/root" && registrant != "/root/worker" {
		return manifest, errors.New("work register accepts /root, or /root/worker for legacy records")
	}
	return manifest, nil
}

func registerWork(project, prefix, session string, manifest contractManifest, out, stderr io.Writer) (batchResult, error) {
	key := manifest.Tasks[0].Key
	request := "work-" + hashBatchBytes([]byte(key))
	if session != "" && !worklog.ValidKey(session) {
		return batchResult{}, errors.New("invalid session ID")
	}
	releaseGuard, err := projectguard.AcquireWrite(project)
	if err != nil {
		return batchResult{}, err
	}
	defer releaseGuard()
	release, err := lockBatchRegistration(project)
	if err != nil {
		return batchResult{}, err
	}
	defer release()

	path := batchJournalPath(project, request)
	if err := safeBatchFolder(path, project); err != nil {
		return batchResult{}, err
	}
	plan, err := readBatchPlan(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return batchResult{}, err
	}
	task := &manifest.Tasks[0]
	if task.RegisteredBy == "" {
		task.RegisteredBy = "/root"
		if len(plan.Tasks) == 1 && plan.Tasks[0].WorkerNotes {
			task.RegisteredBy = "/root/worker"
		}
	}
	if session != "" && task.RegisteredBy != "/root" {
		return batchResult{}, errors.New("Root session applies only to Root work")
	}
	serialized, marshalErr := json.Marshal(manifest)
	if marshalErr != nil {
		return batchResult{}, marshalErr
	}
	hash := hashBatchBytes(serialized)
	if errors.Is(err, os.ErrNotExist) {
		if validateContractBatchInput(project, &manifest, false, out, stderr) != 0 {
			return batchResult{}, errors.New("invalid work registration manifest")
		}
		plan, err = makeContractBatchPlan(project, prefix, request, manifest, hash)
		if err != nil {
			return batchResult{}, err
		}
		plan.Tasks[0].WorkerNotes = task.RegisteredBy == "/root/worker"
		plan.Tasks[0].RootNotes = task.RegisteredBy == "/root"
		plan.Tasks[0].RootSession = session
		plan.PlanDigest = batchPlanDigest(plan)
		if err = writeBatchPlan(path, plan); err != nil {
			return batchResult{}, err
		}
	} else if err != nil {
		return batchResult{}, err
	}
	if plan.Project != project || plan.RequestID != request || plan.Prefix != prefix || plan.ManifestSHA256 != hash ||
		len(plan.Tasks) != 1 || (!plan.Tasks[0].WorkerNotes && !plan.Tasks[0].RootNotes) || plan.Tasks[0].RootSession != session || plan.Tasks[0].Key != key {
		return batchResult{}, errors.New("work key already has a different registration")
	}
	result := applyContractBatch(plan, manifest)
	if result.Status == "success" {
		record := worklog.TaskRecord{Key: key, OwnsLifecycle: true, Session: session}
		if plan.Tasks[0].RootNotes {
			record.Actor = "/root"
		}
		if err := worklog.Link(project, plan.Tasks[0].ID, record); err != nil {
			result.Status, result.Error = "partial", err.Error()
			result.NextAction = "Retry work register with the same key and manifest to restore the note link."
		}
	}
	return result, nil
}

func attachWork(project, task, key, session string) error {
	if !worklog.ValidKey(key) {
		return errors.New("invalid work key")
	}
	release, err := projectguard.AcquireWrite(project)
	if err != nil {
		return err
	}
	defer release()
	_, exists, err := backlog.CachedTaskRecord(project, "", task)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("backlog task not found: %s", task)
	}
	return worklog.Link(project, task, worklog.TaskRecord{Key: key, Actor: "/root", Session: session})
}
