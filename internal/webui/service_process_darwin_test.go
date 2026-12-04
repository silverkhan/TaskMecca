//go:build darwin

package webui

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/silverkhan/TaskMecca/internal/notify"
)

func TestLaunchdRollbackScriptRestoresAndKickstarts(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	script := launchdRollbackScriptWithKickstart("/Applications/Task Mecca/task-mecca", "/Applications/Task Mecca/task-mecca.previous", "new-instance", 18765, 30, launchdWebKickstartCommand())
	for _, needle := range []string{"/api/health", "instance_id", "new-instance", "/bin/cp ", "upgrade-recovery.json", "rollback-", "rolled_back", "launchctl kickstart -k", "com.taskmecca.web"} {
		if !strings.Contains(script, needle) {
			t.Fatalf("macOS rollback helper missing %q", needle)
		}
	}
	command := "/bin/launchctl kickstart -k " + shQuote(launchdWebTarget())
	if !strings.HasSuffix(script, command) || strings.Count(script, command) != 1 {
		t.Fatal("production rollback must retain exactly one fixed LaunchAgent kickstart")
	}
}

func TestDarwinStopWithoutStateUsesLaunchdFallback(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	if _, err := readServiceState(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fixture must have no Web state: %v", err)
	}
	dir := t.TempDir()
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	exe, plist := filepath.Join(dir, "task-mecca"), filepath.Join(dir, "fixture.plist")
	for path, data := range map[string]string{exe: "fixture", plist: renderLaunchdPlist(exe, []string{"web", "--foreground"}, dir)} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	original := launchdWebCommand
	t.Cleanup(func() { launchdWebCommand = original })
	for _, tc := range []struct {
		name, program, path string
		err                 error
		stopped             bool
	}{
		{"same installation", exe, plist, nil, true},
		{"wrong program", exe + "-other", plist, nil, false},
		{"program missing", "", plist, nil, false},
		{"registration path missing", exe, "", nil, false},
		{"registration path differs", exe, plist + "-other", nil, false},
		{"registry unavailable", "", "", errors.New("fixture access denied"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stopped := false
			launchdWebCommand = func(action string, args ...string) ([]byte, error) {
				if len(args) != 1 || args[0] != launchdWebTarget() {
					t.Fatalf("unexpected fixture target: %v", args)
				}
				switch action {
				case "print":
					return []byte(fmt.Sprintf("\tpath = %s\n\tprogram = %s\n", tc.path, tc.program)), tc.err
				case "bootout":
					stopped = true
				default:
					t.Fatalf("unexpected launchctl invocation: %s", action)
				}
				return nil, nil
			}
			err := stopLaunchdWebJob(exe, plist)
			if stopped != tc.stopped || (err == nil) != tc.stopped {
				t.Fatalf("owner validation: stopped=%t, error=%v", stopped, err)
			}
		})
	}
}

func TestDarwinLoadedWebJobRequiresRegistration(t *testing.T) {
	const executable = "/fixture/task-mecca"
	original := launchdWebCommand
	t.Cleanup(func() { launchdWebCommand = original })
	launchdWebCommand = func(action string, args ...string) ([]byte, error) {
		if action != "print" {
			t.Fatalf("unexpected mutation: %s %v", action, args)
		}
		return []byte("\tprogram = " + executable + "\n\tpath = /fixture/LaunchAgent.plist\n"), nil
	}
	if err := stopLaunchdWebJob(executable, filepath.Join(t.TempDir(), "absent.plist")); err == nil {
		t.Fatal("a loaded job without independent registration evidence must be preserved")
	}
}

type fakeLaunchctlExit int

func (fakeLaunchctlExit) Error() string   { return "fixture launchctl lookup failed" }
func (e fakeLaunchctlExit) ExitCode() int { return int(e) }

func TestDarwinLaunchdDistinguishesMissingFromUnknown(t *testing.T) {
	original := launchdWebCommand
	t.Cleanup(func() { launchdWebCommand = original })
	for _, tc := range []struct {
		status  fakeLaunchctlExit
		message string
		absent  bool
	}{
		{113, `Could not find service "com.taskmecca.web" in domain`, true},
		{113, `Could not find service "other.service" in domain`, false},
		{1, `Could not find service "com.taskmecca.web" in domain`, false},
		{113, `unexpected response`, false},
	} {
		launchdWebCommand = func(string, ...string) ([]byte, error) { return []byte(tc.message), tc.status }
		active, err := checkLaunchdWebJob("/fixture/exe", "/fixture/job", false)
		if active || (err == nil) != tc.absent {
			t.Fatalf("lookup %d %q: active=%t, error=%v", tc.status, tc.message, active, err)
		}
	}
}

func TestDarwinStopIgnoresRecordedServiceInTestIsolation(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"instance_id":"recorded-service"}`))
	}))
	t.Cleanup(server.Close)
	if err := writeServiceState(ServiceState{
		InstanceID: "recorded-service", LocalURL: server.URL, ControlToken: "fixture-token",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := StopService(); err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("isolated stop contacted the recorded service %d times", got)
	}
	if _, err := readServiceState(); err != nil {
		t.Fatalf("isolated stop changed the recorded service state: %v", err)
	}
}

func TestDarwinProductionProcessRoutesBlockedInGoTests(t *testing.T) {
	t.Setenv(webServiceTestEnv, "") // The native Go test protection is also required.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	plist := filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", launchdWebLabel+".plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0700); err != nil {
		t.Fatal(err)
	}
	contents := renderLaunchdPlist("/fixture/task-mecca", nil, t.TempDir())
	if err := os.WriteFile(plist, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if !webProcessTestIsolation() {
		t.Fatal("Go test binaries must default to isolated mode")
	}
	if _, err := runLaunchdWebCommand("print", launchdWebTarget()); !errors.Is(err, errWebProcessTestIsolation) {
		t.Fatalf("launchd command was not blocked: %v", err)
	}
	if _, err := StopService(); err != nil {
		t.Fatal(err)
	}
	if err := RemoveManagedWebRegistration(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(plist); err != nil || string(got) != contents {
		t.Fatalf("protected registration was modified: %v", err)
	}
	if _, err := StartService(Config{}); !errors.Is(err, errWebProcessTestIsolation) {
		t.Fatalf("start was not blocked: %v", err)
	}
	if _, err := RestartService(Config{}); !errors.Is(err, errWebProcessTestIsolation) {
		t.Fatalf("restart was not blocked: %v", err)
	}
	if _, err := prepareManagedWebRestart(); !errors.Is(err, errWebProcessTestIsolation) {
		t.Fatalf("managed restart preparation was not blocked: %v", err)
	}
	if err := detachedWebRestart("/fixture/task-mecca", nil, ""); !errors.Is(err, errWebProcessTestIsolation) {
		t.Fatalf("detached restart was not blocked: %v", err)
	}
	if err := launchdRollbackWatchdog("/fixture/task-mecca", "/fixture/previous", "new", 1); !errors.Is(err, errWebProcessTestIsolation) {
		t.Fatalf("rollback watchdog was not blocked: %v", err)
	}
	if script := launchdRollbackScript("/fixture/task-mecca", "/fixture/previous", "new", 1); script != "exit 1" {
		t.Fatal("rollback script was not disabled")
	}
}

// Execute the watchdog with a fake kickstart. The string-only production
// rendering test checks the real launchctl command without executing it.
func fixtureLaunchdRollbackScript(t *testing.T, exe, previous, targetInstance string, port int) (string, string) {
	t.Helper()
	dir := t.TempDir()
	stub := filepath.Join(dir, "kickstart-stub")
	log := filepath.Join(dir, "kickstart-arguments.log")
	body := "#!/bin/sh\n/usr/bin/printf '%s\\n' \"$@\" >> " + shQuote(log) + "\n"
	if err := os.WriteFile(stub, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	command := shQuote(stub) + " kickstart -k " + shQuote(launchdWebTarget())
	script := launchdRollbackScriptWithKickstart(exe, previous, targetInstance, port, 1, command)
	if strings.Contains(script, "/bin/launchctl") || !strings.HasSuffix(script, command) {
		t.Fatal("execution fixture contains operational launchctl instead of stub")
	}
	return script, log
}
func assertFixtureKickstart(t *testing.T, log string) {
	t.Helper()
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "kickstart\n-k\n" + launchdWebTarget() + "\n"
	if string(got) != want {
		t.Fatalf("stub kickstart arguments: got %q want %q", got, want)
	}
}

func TestLaunchdRollbackFailureInjectionRestoresBinaryAndNotice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TASK_MECCA_HOME", home)
	dir := t.TempDir()
	exe := filepath.Join(dir, "task-mecca")
	previous := exe + ".previous"
	if err := os.WriteFile(exe, []byte("broken"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(previous, []byte("previous"), 0755); err != nil {
		t.Fatal(err)
	}
	// Port 1 is intentionally unavailable: inject a failed health check.
	script, log := fixtureLaunchdRollbackScript(t, exe, previous, "new-instance", 1)
	cmd := exec.Command("/bin/sh", "-c", script)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture rollback: %v %s", err, output)
	}
	assertFixtureKickstart(t, log)
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "previous" {
		t.Fatalf("rollback did not restore previous binary: %q", got)
	}
	notice := UpgradeRecoveryStatus()
	if notice == nil || notice.Status != "rolled_back" {
		t.Fatalf("rollback notice missing: %#v", notice)
	}
}

func TestLaunchdRollbackDoesNotAcceptOldHealthyInstance(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	dir := t.TempDir()
	exe := filepath.Join(dir, "task-mecca")
	previous := exe + ".previous"
	if err := os.WriteFile(exe, []byte("upgraded"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(previous, []byte("previous"), 0755); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"instance_id":"old-instance"}`))
	})}
	go server.Serve(listener)
	defer server.Close()

	// This is the race that previously escaped rollback: the old Web still
	// answers 200 while the watchdog is waiting for launchd to start the new one.
	script, log := fixtureLaunchdRollbackScript(t, exe, previous, "new-instance", port)
	cmd := exec.Command("/bin/sh", "-c", script)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture old-instance rollback: %v %s", err, output)
	}
	assertFixtureKickstart(t, log)
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "previous" {
		t.Fatalf("old healthy instance was mistaken for upgraded Web: %q", got)
	}
	if notice := UpgradeRecoveryStatus(); notice == nil || notice.Status != "rolled_back" {
		t.Fatalf("old-instance rollback notice missing: %#v", notice)
	}
}

func TestLaunchdMaintenanceActualChildReceivesGeneratedEnvironment(t *testing.T) {
	if os.Getenv("TASK_MECCA_A23_ENV_CHILD") == "1" {
		if !notify.TelegramTransportDisabled() {
			t.Fatal("child transport safety missing")
		}
		return
	}
	t.Setenv("TASK_MECCA_HOME", t.TempDir())
	t.Setenv("TASK_MECCA_TELEGRAM_TRANSPORT", "disabled")
	plist := renderLaunchdPlist(os.Args[0], []string{"-test.run=TestLaunchdMaintenanceActualChildReceivesGeneratedEnvironment"}, t.TempDir())
	extract := exec.Command("/usr/bin/plutil", "-extract", "EnvironmentVariables.TASK_MECCA_TELEGRAM_TRANSPORT", "raw", "-o", "-", "-")
	extract.Stdin = strings.NewReader(plist)
	value, err := extract.Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASK_MECCA_TELEGRAM_TRANSPORT", "")
	child := exec.Command(os.Args[0], "-test.run=TestLaunchdMaintenanceActualChildReceivesGeneratedEnvironment")
	child.Env = append(os.Environ(), "TASK_MECCA_A23_ENV_CHILD=1", "TASK_MECCA_TELEGRAM_TRANSPORT="+strings.TrimSpace(string(value)))
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("generated launchd environment child: %s %v", output, err)
	}
}

func TestLaunchdMaintenanceEnvironmentIsExplicitEvenWithoutCustomHome(t *testing.T) {
	t.Setenv("TASK_MECCA_HOME", "")
	t.Setenv("TASK_MECCA_TELEGRAM_TRANSPORT", "disabled")
	plist := renderLaunchdPlist("/fixture/task-mecca", []string{"web", "--foreground"}, "/fixture/project")
	if !strings.Contains(plist, "<key>TASK_MECCA_TELEGRAM_TRANSPORT</key><string>disabled</string>") {
		t.Fatal("managed child loses transport safety mode")
	}
	t.Setenv("TASK_MECCA_TELEGRAM_TRANSPORT", "")
	normal := renderLaunchdPlist("/fixture/task-mecca", []string{"web", "--foreground"}, "/fixture/project")
	if strings.Contains(normal, "TASK_MECCA_TELEGRAM_TRANSPORT") {
		t.Fatal("normal service unexpectedly disabled")
	}
}
