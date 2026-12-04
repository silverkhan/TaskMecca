//go:build darwin

package webui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDarwinLegacyEnrollmentPreservesOccupiedOrUnknownSlot(t *testing.T) {
	for _, scenario := range []string{"existing plist", "loaded job", "unknown lookup", "plist appears", "job appears"} {
		t.Run(scenario, func(t *testing.T) {
			dir := darwinLegacyFixtureDir(t)
			path := filepath.Join(dir, "unique-fixture.plist")
			exe := filepath.Join(dir, "task-mecca")
			foreign := []byte("unrelated fixture registration")
			if scenario == "existing plist" {
				if err := os.WriteFile(path, foreign, 0600); err != nil {
					t.Fatal(err)
				}
			}
			prints := 0
			command := func(action string, _ ...string) ([]byte, error) {
				if action != "print" {
					t.Fatalf("unexpected fixture mutation: %s", action)
				}
				prints++
				switch {
				case scenario == "unknown lookup":
					return nil, errors.New("unavailable fixture registry")
				case scenario == "loaded job" || (scenario == "job appears" && prints > 1):
					return []byte("\tpath = /different/fixture.plist\n\tprogram = /different/fixture\n"), nil
				case scenario == "plist appears" && prints == 1:
					if err := os.WriteFile(path, foreign, 0600); err != nil {
						t.Fatal(err)
					}
				}
				return absentDarwinFixtureJob()
			}
			if _, err := enrollLegacyWebJob(exe, path, []byte("our fixture"), command); err == nil {
				t.Fatal("enrollment succeeded for a conflicting slot")
			}
			if scenario == "existing plist" || scenario == "plist appears" {
				if got, err := os.ReadFile(path); err != nil || string(got) != string(foreign) {
					t.Fatalf("foreign registration changed: %q %v", got, err)
				}
			}
		})
	}
}

func TestDarwinLegacyEnrollmentHealthFailureAllowsRetry(t *testing.T) {
	dir := darwinLegacyFixtureDir(t)
	path := filepath.Join(dir, "retry-fixture.plist")
	exe := filepath.Join(dir, "task-mecca")
	if err := os.WriteFile(exe, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	loaded := false
	bootouts := 0
	command := func(action string, _ ...string) ([]byte, error) {
		switch action {
		case "print":
			if !loaded {
				return absentDarwinFixtureJob()
			}
			return []byte(fmt.Sprintf("\tpath = %s\n\tprogram = %s\n", path, exe)), nil
		case "bootstrap":
			loaded = true
		case "bootout":
			loaded = false
			bootouts++
		default:
			t.Fatalf("unexpected fixture command: %s", action)
		}
		return nil, nil
	}
	start := func() func(bool) error {
		t.Helper()
		finish, err := enrollLegacyWebJob(exe, path, []byte("our fixture"), command)
		if err != nil {
			t.Fatal(err)
		}
		return finish
	}
	if err := start()(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) || loaded || bootouts != 1 {
		t.Fatalf("unhealthy fixture was not cleaned up: %v", err)
	}
	if err := start()(true); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(exe + installReceiptSuffix); err != nil || string(got) != exe+"\n" || !loaded || bootouts != 1 {
		t.Fatalf("healthy retry did not retain ownership: %v", err)
	}
}

func TestDarwinLegacyUninstallRejectsLiveOrAmbiguousState(t *testing.T) {
	dir := darwinLegacyFixtureDir(t)
	plist := filepath.Join(dir, "uninstall-fixture.plist")
	state := filepath.Join(dir, "fixture-state.json")
	command := func(action string, _ ...string) ([]byte, error) {
		if action != "print" {
			t.Fatalf("uninstall preflight invoked a mutating command: %s", action)
		}
		return absentDarwinFixtureJob()
	}
	inspect := func() error { return checkLegacyUninstallSlot("/fixture/task-mecca", plist, []string{state}, command) }
	if err := inspect(); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{`{"unknown":true}`, fmt.Sprintf(`{"pid":%d}`, os.Getpid())} {
		if err := os.WriteFile(state, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := inspect(); err == nil {
			t.Fatalf("accepted unsafe state: %s", data)
		}
		if actual, err := os.ReadFile(state); err != nil || string(actual) != data {
			t.Fatalf("state changed: %s %v", actual, err)
		}
	}
}

func absentDarwinFixtureJob() ([]byte, error) {
	return []byte(fmt.Sprintf("Could not find service %q in domain", launchdWebLabel)), fakeLaunchctlExit(113)
}

func darwinLegacyFixtureDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASK_MECCA_HOME", filepath.Join(dir, "management"))
	return dir
}
