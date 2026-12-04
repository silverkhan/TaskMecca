//go:build darwin

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const darwinServiceTestProfile = `(version 1) (allow default) (deny process-exec (literal "/bin/launchctl")) (deny network-outbound)`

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
	t.Run("standard-library-only Go test parent", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		account, err := user.LookupId(strconv.Itoa(os.Getuid()))
		if err != nil {
			t.Fatal(err)
		}
		registration := filepath.Join(account.HomeDir, "Library", "LaunchAgents", "com.taskmecca.web.plist")
		profile := darwinServiceTestProfile + fmt.Sprintf(` (deny file-read* (literal %q))`, registration)
		env := append(os.Environ(), "A110_FIXTURE_CLI="+executable, "A110_FIXTURE_SANDBOX="+profile, "TASK_MECCA_WEB_SERVICE_TEST=")
		customName := filepath.Join(fixture, "fixture-custom-runner")
		build := exec.CommandContext(ctx, "go", "test", "-c", "-ldflags=-s -w", "-o", customName, "./testdata/a110-go-test-parent")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("compile standalone Go test: %v\n%s", err, out)
		}
		canonical, err := filepath.EvalSymlinks(executable)
		if err != nil {
			t.Fatal(err)
		}
		receipt := canonical + ".service-owner"
		for _, installed := range []bool{false, true} {
			if installed {
				if err := os.WriteFile(receipt, []byte(canonical+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Remove(receipt) })
			}
			for _, filtered := range []string{"0", "1"} {
				cmd := exec.CommandContext(ctx, customName, "-test.v")
				cmd.Env = append(env, "A110_FIXTURE_FILTERED="+filtered)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("custom Go test fixture (installed=%t, filtered=%s): %v\n%s", installed, filtered, err, out)
				}
			}
		}
	})
	t.Run("marked foreground owns its state", func(t *testing.T) {
		testIsolatedDarwinForeground(t, sandbox, fixture, executable, management)
	})

	// Independently block launchctl and network access if the CLI guard regresses.
	for _, tc := range []struct {
		args []string
		want string
		code int
	}{
		{nil, "managed Web processes are disabled in test isolation", 2},
		{[]string{"web", "start"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"web", "restart"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"web", "stop"}, "Task Mecca Web is not running", 0},
		{[]string{"web", "logs"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"upgrade"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"channel", "dev"}, "managed Web processes are disabled in test isolation", 2},
		{[]string{"uninstall", "--approve"}, "managed Web processes are disabled in test isolation", 2},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		args := append([]string{"-p", darwinServiceTestProfile, executable}, tc.args...)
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
	if _, err := os.Stat(executable); err != nil {
		t.Fatalf("isolated uninstall did not preserve the fixture binary: %v", err)
	}
	if got, err := os.ReadFile(plist); err != nil || string(got) != registration {
		t.Fatalf("protected registration was modified: %v", err)
	}
}

func testIsolatedDarwinForeground(t *testing.T, sandbox, fixture, executable, management string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	var sharedRequests atomic.Int32
	shared := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sharedRequests.Add(1)
		fmt.Fprintln(w, `{"instance_id":"shared-fixture"}`)
	}))
	t.Cleanup(shared.Close)
	sharedPath := filepath.Join(management, "web", "state.json")
	if err := os.MkdirAll(filepath.Dir(sharedPath), 0700); err != nil {
		t.Fatal(err)
	}
	sharedState := []byte(fmt.Sprintf(`{"pid":42,"instance_id":"shared-fixture","local_url":%q}`, shared.URL))
	if err := os.WriteFile(sharedPath, sharedState, 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(sharedPath) })

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	const instanceID, token = "isolated-fixture", "isolated-control-token"
	cmd := exec.CommandContext(ctx, sandbox, "-p", darwinServiceTestProfile, executable,
		"web", "--foreground", "--no-open", "--web-instance-id", instanceID, "--web-control-token", token)
	cmd.Dir = fixture
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = cmd.Wait()
			t.Logf("foreground output: %s", &output)
		}
	}()
	var isolated struct {
		InstanceID string `json:"instance_id"`
		Host       string `json:"host"`
		Port       int    `json:"port"`
		PID        int    `json:"pid"`
	}
	var privatePath string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		paths, err := filepath.Glob(filepath.Join(tmp, "task-mecca-web-test-*", "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) == 1 {
			privatePath = paths[0]
			data, err := os.ReadFile(privatePath)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &isolated); err != nil {
				t.Fatal(err)
			}
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if isolated.InstanceID != instanceID || isolated.Host != "127.0.0.1" || isolated.Port <= 0 || isolated.Port == 18765 || isolated.PID != cmd.Process.Pid {
		t.Fatalf("unexpected isolated state: %+v", isolated)
	}
	assertSharedState := func() {
		t.Helper()
		if got, err := os.ReadFile(sharedPath); err != nil || !bytes.Equal(got, sharedState) {
			t.Fatalf("inherited Web state changed: %v", err)
		}
		if got := sharedRequests.Load(); got != 0 {
			t.Fatalf("foreground contacted the inherited service %d times", got)
		}
	}
	assertSharedState()
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", isolated.Port)
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	for _, endpoint := range []string{"/api/upgrade", "/api/channel-switch", "/api/admin/restart", "/api/environment/enter-pr", "/api/environment/return-dev", "/api/runtime/hooks"} {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Task-Mecca-Action", "1")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_, bodyErr := io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if bodyErr != nil {
			t.Fatal(bodyErr)
		}
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("isolated %s: HTTP %d", endpoint, response.StatusCode)
		}
	}
	stop, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/admin/stop", nil)
	if err != nil {
		t.Fatal(err)
	}
	stop.Header.Set("X-Task-Mecca-Control", token)
	response, err := client.Do(stop)
	if err != nil {
		t.Fatal(err)
	}
	_, bodyErr := io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if bodyErr != nil {
		t.Fatal(bodyErr)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stop fixture: HTTP %d", response.StatusCode)
	}
	err = cmd.Wait()
	waited = true
	if err != nil {
		t.Fatalf("foreground shutdown: %v\n%s", err, &output)
	}
	assertSharedState()
	if _, err := os.Stat(filepath.Dir(privatePath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture state directory was not cleaned up: %v", err)
	}
}
