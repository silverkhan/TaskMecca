// Package worklog stores session work notes, separate from measured Activity.
package worklog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/silverkhan/TaskMecca/internal/projectguard"
)

var token = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._/-]{0,190}$`)
var taskID = regexp.MustCompile(`^[A-Z]+-[0-9]+$`)

type Note struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Span    string    `json:"span,omitempty"`
	Type    string    `json:"type,omitempty"`
	Session string    `json:"session,omitempty"`
	Text    string    `json:"text,omitempty"`
	At      time.Time `json:"recorded_at"`
}

func ValidKey(key string) bool { return token.MatchString(key) }

func directory(project, collection string) string {
	return filepath.Join(project, "_task_mecca", "data", "work-notes", collection)
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func Append(project, key string, note Note) (Note, error) {
	if !ValidKey(key) || !ValidKey(note.ID) {
		return Note{}, errors.New("work key and event ID must be stable identifiers")
	}
	switch note.Kind {
	case "start", "note", "wait", "resume", "finish", "phase-start", "phase-end":
	default:
		return Note{}, errors.New("invalid work note kind")
	}
	switch note.Type {
	case "", "requirements", "research", "implementation", "targeted_test", "full_regression", "build_check", "review", "other":
	default:
		return Note{}, errors.New("unsupported work type")
	}
	phase := note.Kind == "phase-start" || note.Kind == "phase-end"
	if (phase && (!ValidKey(note.Span) || note.Type == "")) || (!phase && note.Span != "") {
		return Note{}, errors.New("phase notes require a work type and span ID")
	}
	if note.Session != "" && !ValidKey(note.Session) {
		return Note{}, errors.New("invalid session ID")
	}
	if !utf8.ValidString(note.Text) || len(note.Text) > 8192 || (note.Kind == "note" && strings.TrimSpace(note.Text) == "") {
		return Note{}, errors.New("note text must be valid UTF-8, at most 8192 bytes and nonempty for kind note")
	}
	release, err := projectguard.AcquireWrite(project)
	if err != nil {
		return Note{}, err
	}
	defer release()

	note.At = time.Now().UTC()
	path := filepath.Join(directory(project, digest(key)), digest(note.ID)+".json")
	data, err := json.Marshal(note)
	if err != nil {
		return Note{}, err
	}
	if err := publish(project, path, data); !errors.Is(err, os.ErrExist) {
		return note, err
	}
	var prior Note
	data, err = os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	if err := json.Unmarshal(data, &prior); err != nil {
		return Note{}, err
	}
	if prior.ID != note.ID || prior.Kind != note.Kind || prior.Text != note.Text || prior.Type != note.Type || prior.Session != note.Session || prior.Span != note.Span || prior.At.IsZero() {
		return Note{}, errors.New("event ID is already used by a different work note")
	}
	return prior, syncDirectory(filepath.Dir(path))
}

// TaskRecord distinguishes notes attached to existing tasks from a Worker
// record that also supplies reported lifecycle state.
type TaskRecord struct {
	Key           string `json:"key"`
	OwnsLifecycle bool   `json:"owns_lifecycle,omitempty"`
	Actor         string `json:"actor,omitempty"`
	Session       string `json:"session,omitempty"`
	Notes         []Note `json:"-"`
}

// Link associates an existing work key with a canonical backlog ID. The
// caller holds the project write guard.
func Link(project, task string, record TaskRecord) error {
	path, err := linkPath(project, task)
	if err != nil || !ValidKey(record.Key) || (record.Session != "" && !ValidKey(record.Session)) {
		return errors.New("invalid work key or backlog ID")
	}
	body, err := json.Marshal(record)
	if err != nil {
		return err
	}
	err = publish(project, path, body)
	if !errors.Is(err, os.ErrExist) {
		return err
	}
	prior, err := readTaskLink(path)
	if err != nil {
		return err
	}
	if prior.Key != record.Key || prior.OwnsLifecycle != record.OwnsLifecycle || prior.Actor != record.Actor || prior.Session != record.Session {
		return errors.New("backlog ID already links to a different work record")
	}
	return syncDirectory(filepath.Dir(path))
}

func linkPath(project, task string) (string, error) {
	if !taskID.MatchString(task) {
		return "", errors.New("invalid backlog ID")
	}
	return filepath.Join(directory(project, "tasks"), task+".json"), nil
}

func readTaskLink(path string) (TaskRecord, error) {
	var record TaskRecord
	data, err := os.ReadFile(path)
	if err != nil {
		return record, err
	}
	if err := json.Unmarshal(data, &record); err != nil {
		return record, err
	}
	if !ValidKey(record.Key) || (record.Session != "" && !ValidKey(record.Session)) {
		return record, errors.New("invalid work record key")
	}
	return record, nil
}

func ForTask(project, task string) (TaskRecord, error) {
	path, err := linkPath(project, task)
	if err != nil {
		return TaskRecord{}, nil
	}
	record, err := readTaskLink(path)
	if errors.Is(err, os.ErrNotExist) {
		return TaskRecord{}, nil
	}
	if err != nil {
		return TaskRecord{}, err
	}
	record.Notes, err = Read(project, record.Key)
	return record, err
}

// RootTask is a project-local work report, independent of provider liveness.
type RootTask struct {
	TaskID  string    `json:"task_id"`
	Session string    `json:"session,omitempty"`
	Kind    string    `json:"kind"`
	At      time.Time `json:"recorded_at"`
}

func RootTasks(project string) ([]RootTask, error) {
	dir := directory(project, "tasks")
	links, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tasks []RootTask
	var failures []error
	for _, link := range links {
		id := strings.TrimSuffix(link.Name(), ".json")
		if link.Type() != 0 || id == link.Name() || !taskID.MatchString(id) {
			continue
		}
		record, err := readTaskLink(filepath.Join(dir, link.Name()))
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if record.Actor != "/root" || !record.OwnsLifecycle {
			continue
		}
		notes, err := Read(project, record.Key)
		if err != nil {
			failures = append(failures, err)
			continue
		}
	latest:
		for i := len(notes) - 1; i >= 0; i-- {
			note := notes[i]
			switch note.Kind {
			case "start", "resume", "wait", "finish":
				if note.Kind != "finish" {
					session := note.Session
					if session == "" {
						session = record.Session
					}
					tasks = append(tasks, RootTask{TaskID: id, Session: session, Kind: note.Kind, At: note.At})
				}
				break latest
			}
		}
	}
	return tasks, errors.Join(failures...)
}

func Read(project, key string) ([]Note, error) {
	if !ValidKey(key) {
		return nil, errors.New("invalid work key")
	}
	dir := directory(project, digest(key))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Note{}, nil
	}
	if err != nil {
		return nil, err
	}
	notes := make([]Note, 0, len(entries))
	for _, entry := range entries {
		if entry.Type() != 0 || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var note Note
		if err := json.Unmarshal(data, &note); err != nil {
			return nil, fmt.Errorf("invalid work note %s: %w", entry.Name(), err)
		}
		if digest(note.ID)+".json" != entry.Name() || note.At.IsZero() {
			return nil, errors.New("invalid work note identity or timestamp")
		}
		notes = append(notes, note)
	}
	sort.Slice(notes, func(i, j int) bool {
		if notes[i].At.Equal(notes[j].At) {
			return notes[i].ID < notes[j].ID
		}
		return notes[i].At.Before(notes[j].At)
	})
	return notes, nil
}

func publish(project, path string, data []byte) error {
	dir := filepath.Dir(path)
	for current := dir; current != project; current = filepath.Dir(current) {
		if current == filepath.Dir(current) {
			return errors.New("work notes must be stored inside their project")
		}
		info, err := os.Lstat(current)
		if err == nil && !info.IsDir() {
			return errors.New("work note directory must be a real directory")
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".work-note-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	syncErr := file.Sync()
	if closeErr := file.Close(); syncErr != nil || closeErr != nil {
		return errors.Join(syncErr, closeErr)
	}
	if err := os.Link(file.Name(), path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

func syncDirectory(path string) error {
	if runtime.GOOS == "windows" {
		// Go cannot flush an opened directory handle on Windows.
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
