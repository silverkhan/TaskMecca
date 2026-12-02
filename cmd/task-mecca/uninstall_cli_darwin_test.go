//go:build darwin

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDarwinBuiltCLIServiceIsolation(t *testing.T) {
	const sandbox = "/usr/bin/sandbox-exec"
	if _, err := os.Stat(sandbox); err != nil {
		t.Skipf("independent launchctl protection is unavailable: %v", err)
	}
	if os.Getenv("TASK_MECCA_WEB_SERVICE_TEST") != "1" {
		t.Fatal("new processes must inherit Web service isolation from go test")
	}

	fixture := t.TempDir()
	home := filepath.Join(fixture, "home")
	management := filepath.Join(home, ".task-mecca")
	plist := filepath.Join(home, "Library", "LaunchAgents", "com.taskmecca.web.plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0700); err != nil {
		t.Fatal(err)
	}
	const registration = `<plist><dict><key>Label</key><string>com.taskmecca.web</string><key>ProgramArguments</key><array/></dict></plist>`
	if err := os.WriteFile(plist, []byte(registration), 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(fixture, "task-mecca")
	buildCtx, cancelBuild := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelBuild()
	if out, err := exec.CommandContext(buildCtx, "go", "build", "-o", executable, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI fixture: %v\n%s", err, out)
	}
	t.Setenv("HOME", home)
	t.Setenv("TASK_MECCA_HOME", management)
	t.Setenv("TASK_MECCA_TELEGRAM_TRANSPORT", "disabled")
	if _, err := os.Stat(filepath.Join(management, "web", "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture must have no Web state: %v", err)
	}

	// Independently block launchctl and network access if the CLI guard regresses.
	const profile = `(version 1) (allow default) (deny process-exec (literal "/bin/launchctl")) (deny network-outbound)`
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{[]string{"web", "start"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"web", "restart"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"web", "stop"}, "Task Mecca Web is not running", 0},
		{[]string{"uninstall", "--approve"}, "Task Mecca program uninstall complete.", 0},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		args := append([]string{"-p", profile, executable}, tc.args...)
		cmd := exec.CommandContext(ctx, sandbox, args...)
		cmd.Dir = fixture
		out, err := cmd.CombinedOutput()
		cancel()
		var exitErr *exec.ExitError
		code := 0
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if code != tc.code || !strings.Contains(string(out), tc.want) {
			t.Fatalf("%v: code %d, output %q, want code %d and %q", tc.args, code, out, tc.code, tc.want)
		}
	}
	if _, err := os.Stat(executable); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture binary was not uninstalled: %v", err)
	}
	if got, err := os.ReadFile(plist); err != nil || string(got) != registration {
		t.Fatalf("protected registration was modified: %v", err)
	}
}
