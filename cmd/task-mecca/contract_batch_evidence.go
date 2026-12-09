package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/silverkhan/TaskMecca/internal/backlog"
	"github.com/silverkhan/TaskMecca/internal/contractscope"
)

const (
	batchReconcileAction = "Reconcile the reported canonical file, journal or lifecycle evidence with the original registration records before any retry. Keep the original request ID and preserve the current backlog paths."
	batchRetryAction     = "Resume the unstarted items with the original request ID, input and plan digest."
)

// The registration digest binds the original identity, contract, and source
// quotation independently of fields that are updated during normal work.
func batchRegistrationDigest(markdown, id, key string) (string, error) {
	markdown = strings.TrimPrefix(markdown, "\ufeff")
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	lines := strings.Split(markdown, "\n")
	if !strings.HasPrefix(lines[0], "# "+id+" ") || strings.TrimSpace(strings.TrimPrefix(lines[0], "# "+id+" ")) == "" {
		return "", errors.New("document heading does not identify the planned item")
	}
	var sections [][]string
	for _, line := range lines {
		if strings.HasPrefix(line, "## ") || len(sections) == 0 {
			sections = append(sections, nil)
		}
		sections[len(sections)-1] = append(sections[len(sections)-1], line)
	}

	var digest strings.Builder
	seen := map[string]bool{}
	keyCount := 0
	definitions := 0
	for _, section := range sections {
		heading := section[0]
		if seen[heading] {
			return "", fmt.Errorf("duplicate document section %q", heading)
		}
		seen[heading] = true
		switch heading {
		case "## 핵심 결과":
			// The completion summary may be added after registration.
			continue
		case "## 핵심 요약", "## 실행 정보", "## 작업 노트", "## 결과", "## 검증":
			// Keep the structural heading while excluding operational updates.
			section = section[:1]
		case "## 작업 개요":
			overview := []string{heading}
			for _, line := range section[1:] {
				switch {
				case strings.HasPrefix(line, "- Agent:"), strings.HasPrefix(line, "- 변경범위:"), strings.HasPrefix(line, "- 연관:"):
					continue
				case strings.HasPrefix(line, "- 외부키:"):
					keyCount++
					if line != "- 외부키: "+key {
						return "", errors.New("document external key does not match the original registration")
					}
				}
				overview = append(overview, line)
			}
			section = overview
		case "## 요건 정의서", "## 작업 정의":
			definitions++
			section = strings.Split(contractscope.NormalizeAcceptance(strings.Join(section, "\n")), "\n")
		}
		digest.WriteString(strings.TrimRight(strings.Join(section, "\n"), "\n"))
		digest.WriteString("\n")
	}
	if keyCount != 1 || definitions != 1 {
		return "", errors.New("document needs one original external key and one contract definition")
	}
	return hashBatchBytes([]byte(digest.String())), nil
}

func validateBatchJournal(plan batchPlan) error {
	if !safeBatchRequest.MatchString(plan.RequestID) || plan.PlanDigest != batchPlanDigest(plan) {
		return errors.New("batch journal digest or request ID is invalid")
	}
	if err := safeBatchFolder(plan.Folder, plan.Project); err != nil {
		return err
	}
	ids, keys := map[string]bool{}, map[string]bool{}
	for _, item := range plan.Tasks {
		number, err := strconv.Atoi(strings.TrimPrefix(item.ID, plan.Prefix+"-"))
		slug := hashBatchBytes([]byte(item.Key))[:10]
		name := fmt.Sprintf("%06d.%s.item-%s.todo.md", number, item.ID, slug)
		if err != nil || number < 1 || number > 999999 ||
			item.ID != fmt.Sprintf("%s-%d", plan.Prefix, number) ||
			!safeBatchKey.MatchString(item.Key) || ids[item.ID] || keys[item.Key] ||
			item.Path != filepath.Join(plan.Folder, name) ||
			item.EventID != backlog.LifecycleEventID(item.ID, "registered", "cli-batch:"+plan.RequestID+":"+item.Key) {
			return fmt.Errorf("batch journal item %q has invalid or duplicate identity", item.ID)
		}
		ids[item.ID], keys[item.Key] = true, true
	}
	return nil
}

type batchEvidence struct {
	items   []batchItemResult
	pending []int
	blocked bool
	unknown bool
	problem string
}

type batchWriteIntent struct {
	PlanDigest string                      `json:"plan_digest"`
	Fact       backlog.LifecycleTransition `json:"fact"`
}

func batchIntentPath(plan batchPlan, item batchTask) string {
	return filepath.Join(batchJournalPath(plan.Project, plan.RequestID)+".items", item.EventID+".json")
}

// Only unattempted items can be published on a retry. Once an intent exists,
// an absent file or event may have been removed after a successful registration.
func readBatchIntent(plan batchPlan, item batchTask) (*batchWriteIntent, error) {
	path := batchIntentPath(plan, item)
	if err := safeBatchFolder(path, plan.Project); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("registration intent is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var intent batchWriteIntent
	if json.Unmarshal(raw, &intent) != nil || intent.PlanDigest != plan.PlanDigest ||
		!matchesBatchEvent(intent.Fact, plan.RequestID, item) {
		return nil, errors.New("registration write intent conflicts with the original plan")
	}
	return &intent, nil
}

func matchesBatchEvent(event backlog.LifecycleTransition, request string, item batchTask) bool {
	if event.EventID != item.EventID || event.TaskID != item.ID || event.Kind != "registered" || event.EvidenceRef != "cli-batch:"+request {
		return false
	}
	if item.RootNotes {
		return event.Actor == "/root" && event.EvidenceSource == "root_report"
	}
	if item.WorkerNotes {
		return event.Actor == "/root/worker" && event.EvidenceSource == "worker_report"
	}
	return event.EvidenceSource == "registrar_report" && (event.Actor == "/root/registrar" || event.Actor == "/root/controller")
}

func batchCatalog(plan batchPlan) ([]backlog.Record, map[string][]string, string, error) {
	canonical, err := backlog.Select(plan.Project, "")
	if err != nil {
		return nil, nil, "", err
	}
	var rows []backlog.Record
	malformed := map[string][]string{}
	wanted := map[string]bool{}
	for _, item := range plan.Tasks {
		wanted[item.ID] = true
	}
	folders := []string{plan.Folder}
	if canonical != "" && canonical != plan.Folder {
		folders = append(folders, canonical)
	}
	for _, folder := range folders {
		if err := safeBatchFolder(folder, plan.Project); err != nil {
			return nil, nil, "", err
		}
		paths, err := backlog.History(folder)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, "", err
		}
		for _, path := range paths {
			parts := strings.SplitN(filepath.Base(path), ".", 3)
			if len(parts) < 2 || !wanted[strings.ToUpper(parts[1])] {
				continue
			}
			if err := safeBatchFolder(path, plan.Project); err != nil {
				return nil, nil, "", err
			}
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() {
				return nil, nil, "", fmt.Errorf("registration candidate is unreadable or not a regular file: %s", path)
			}
			malformed[strings.ToUpper(parts[1])] = append(malformed[strings.ToUpper(parts[1])], path)
		}
		catalog, err := backlog.Catalog(plan.Project, folder)
		if err != nil {
			return nil, nil, "", err
		}
		rows = append(rows, catalog...)
	}
	for _, row := range rows {
		paths := malformed[row.ID]
		for i, path := range paths {
			if path == row.Path {
				malformed[row.ID] = append(paths[:i], paths[i+1:]...)
				break
			}
		}
	}
	return rows, malformed, canonical, nil
}

func inspectBatchEvidence(plan batchPlan, original *contractManifest) batchEvidence {
	if err := validateBatchJournal(plan); err != nil {
		return batchEvidence{unknown: true, problem: err.Error()}
	}
	rows, malformed, canonical, err := batchCatalog(plan)
	if err != nil {
		return batchEvidence{unknown: true, problem: err.Error()}
	}
	eventFolder := filepath.Join(plan.Project, "_task_mecca", "data", "lifecycle", "events")
	if err := safeBatchFolder(eventFolder, plan.Project); err != nil {
		return batchEvidence{unknown: true, problem: err.Error()}
	}
	scan, err := backlog.ReadLifecycleTransitions(plan.Project)
	if err != nil {
		return batchEvidence{unknown: true, problem: err.Error()}
	}
	if original == nil {
		original = retainedBatchManifest(plan)
	}

	ev := batchEvidence{}
	badEvent := map[string]string{}
	for _, finding := range scan.Findings {
		badEvent[finding.EventID] = finding.Code
	}
	expectedEvents := map[string]bool{}
	for _, item := range plan.Tasks {
		expectedEvents[item.EventID] = true
	}
	for _, event := range scan.Events {
		if event.Kind == "registered" && event.EvidenceRef == "cli-batch:"+plan.RequestID && !expectedEvents[event.EventID] {
			ev.unknown = true
			ev.problem = "registration event for this request is absent from the journal: " + event.EventID
			break
		}
	}
	for i, item := range plan.Tasks {
		row := batchItemResult{ID: item.ID, Key: item.Key}
		var candidates []backlog.Record
		for _, candidate := range rows {
			if candidate.ID == item.ID || candidate.Fields["외부키"] == item.Key {
				candidates = append(candidates, candidate)
			}
		}
		var recorded backlog.LifecycleTransition
		eventConflict := badEvent[item.EventID]
		otherHistory := false
		for _, fact := range scan.Events {
			switch {
			case matchesBatchEvent(fact, plan.RequestID, item):
				recorded = fact
			case fact.EventID == item.EventID ||
				(fact.TaskID == item.ID && fact.Kind == "registered"):
				eventConflict = "wrong or duplicate registration event (" + fact.EventID + ")"
			case fact.TaskID == item.ID:
				otherHistory = true
			}
		}
		path := filepath.Join(eventFolder, item.EventID, "event.json")
		if err := safeBatchFolder(path, plan.Project); err != nil {
			eventConflict = err.Error()
		} else if recorded.EventID != "" {
			if _, err := time.Parse(time.RFC3339Nano, recorded.RecordedAt); err != nil {
				eventConflict = "invalid registration recording time"
			}
		}
		intent, intentErr := readBatchIntent(plan, item)
		if recorded.EventID != "" && intent != nil {
			identity := recorded
			identity.OccurredAt, identity.RecordedAt = "", ""
			if identity != intent.Fact {
				eventConflict = "registration event disagrees with its original write intent"
			}
		}
		if len(candidates) == 1 {
			candidate := candidates[0]
			row.File, row.State, row.Location = candidate.Path, candidate.State, candidate.Location
			row.Error = checkBatchCandidate(plan, item, candidate, canonical, original, i)
			row.Registered = row.Error == ""
		}
		row.LifecycleRecorded = recorded.EventID != "" && eventConflict == ""
		switch {
		case len(malformed[item.ID]) != 0:
			row.Registered = false
			row.Error = "malformed backlog candidate: " + strings.Join(malformed[item.ID], ", ")
		case len(candidates) > 1:
			var paths []string
			for _, candidate := range candidates {
				paths = append(paths, candidate.Path)
			}
			row.Error = "duplicate backlog candidates: " + strings.Join(paths, ", ")
		}
		if row.Error != "" {
			ev.unknown = true
		}
		switch {
		case eventConflict != "":
			ev.unknown = true
			addBatchItemError(&row, "registration lifecycle conflict: "+eventConflict)
		case intentErr != nil:
			ev.unknown = true
			addBatchItemError(&row, intentErr.Error())
		case item.RegistrationSHA256 != "" && intent == nil && (recorded.EventID != "" || len(candidates) > 0):
			ev.unknown = true
			addBatchItemError(&row, "registration write intent is missing")
		}
		if row.Error == "" && len(candidates) == 0 && recorded.EventID == "" &&
			intent == nil && !otherHistory && item.RegistrationSHA256 != "" && (canonical == "" || canonical == plan.Folder) {
			ev.pending = append(ev.pending, i)
			row.Error = "item has not been started"
		} else {
			if len(candidates) == 0 {
				addBatchItemError(&row, "current canonical item is missing")
			}
			if recorded.EventID == "" && eventConflict == "" {
				addBatchItemError(&row, "registration lifecycle event is missing")
			}
			ev.blocked = ev.blocked || row.Error != ""
		}
		ev.items = append(ev.items, row)
	}
	if len(scan.Findings) != 0 && ev.problem == "" {
		ev.unknown = true
		ev.problem = "lifecycle evidence contains incomplete or invalid events"
	}
	return ev
}

func addBatchItemError(row *batchItemResult, problem string) {
	if row.Error != "" {
		row.Error += "; "
	}
	row.Error += problem
}

func checkBatchCandidate(plan batchPlan, item batchTask, row backlog.Record, canonical string, original *contractManifest, index int) string {
	if row.ID != item.ID || row.Fields["외부키"] != item.Key {
		return "current item has a different ID or external key"
	}
	if canonical == "" || !strings.HasPrefix(row.Path, canonical+string(filepath.Separator)) ||
		strings.TrimLeft(row.SortKey, "0")+"."+row.ID+"."+row.Slug+".todo.md" != strings.TrimLeft(filepath.Base(item.Path), "0") {
		return "current item is outside the canonical backlog or has a different original filename identity"
	}
	if err := safeBatchFolder(row.Path, plan.Project); err != nil {
		return err.Error()
	}
	digest, err := batchRegistrationDigest(row.RawMarkdown, item.ID, item.Key)
	if err != nil {
		return "malformed registration document: " + err.Error()
	}
	expected := item.RegistrationSHA256
	if expected == "" {
		if hashBatchBytes([]byte(row.RawMarkdown)) == item.ContentSHA256 {
			return ""
		}
		rendered := originalBatchDocument(original, item, index)
		if rendered == nil {
			return "changed legacy document has no verified original registration baseline"
		}
		expected, err = batchRegistrationDigest(string(rendered), item.ID, item.Key)
		if err != nil {
			return "malformed original registration document: " + err.Error()
		}
	}
	if digest != expected {
		return "current registration contract or source differs from the registered original"
	}
	if item.SourceSHA256 != "" {
		if err := verifyContractSource(row.RawMarkdown, true, item.SourceSHA256); err != nil {
			return err.Error()
		}
	}
	return ""
}

func originalBatchDocument(manifest *contractManifest, item batchTask, index int) []byte {
	if manifest == nil || len(manifest.Tasks) <= index || manifest.Tasks[index].Key != item.Key {
		return nil
	}
	task := manifest.Tasks[index]
	raw := []byte(renderRegisteredContract(task, item.ID, item.DependsOn))
	if hashBatchBytes(raw) == item.ContentSHA256 {
		return raw
	}

	raw = []byte(renderLegacyRegisteredContract(task, item.ID, item.DependsOn))
	if hashBatchBytes(raw) == item.ContentSHA256 {
		return raw
	}
	return nil
}

func retainedBatchManifest(plan batchPlan) *contractManifest {
	for _, item := range plan.Tasks {
		if item.RegistrationSHA256 == "" {
			path := filepath.Join(plan.Project, "_task_mecca", "data", "registration-evidence", plan.RequestID, "manifest.json")
			if safeBatchFolder(path, plan.Project) != nil {
				return nil
			}
			if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil || hashBatchBytes(raw) != plan.ManifestSHA256 {
				return nil
			}
			var manifest contractManifest
			if json.NewDecoder(bytes.NewReader(raw)).Decode(&manifest) == nil {
				return &manifest
			}
			return nil
		}
	}
	return nil
}

func (e batchEvidence) result(plan batchPlan) batchResult {
	r := batchResult{RequestID: plan.RequestID, PlanDigest: plan.PlanDigest, Status: "success", Tasks: e.items, Error: e.problem}
	switch {
	case e.unknown:
		r.Status, r.NextAction = "unknown", batchReconcileAction
	case e.blocked:
		r.Status, r.NextAction = "partial", batchReconcileAction
	case len(e.pending) != 0:
		r.Status, r.NextAction = "partial", batchRetryAction
	}
	return r
}

func batchStatus(plan batchPlan) batchResult {
	return inspectBatchEvidence(plan, nil).result(plan)
}
