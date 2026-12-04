package parent_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

// This test deliberately uses only the standard library. Its CLI descendants
// cannot inherit the marker set when a Go test binary links webui.
func TestChildCLI(t *testing.T) {
	if os.Getenv("TASK_MECCA_WEB_SERVICE_TEST") != "" {
		t.Fatal("ancestry fixture must start without the Web test marker")
	}
	if err := os.Unsetenv("TASK_MECCA_WEB_SERVICE_TEST"); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", `"$@"; exit $?`, "fixture-parent", "/usr/bin/sandbox-exec", "-p", os.Getenv("A110_FIXTURE_SANDBOX"),
		os.Getenv("A110_FIXTURE_CLI"), "uninstall", "--dry-run", "--json")
	if os.Getenv("A110_FIXTURE_FILTERED") == "1" {
		cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "TASK_MECCA_HOME=" + os.Getenv("TASK_MECCA_HOME")}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture CLI: %v\n%s", err, out)
	}
	var plan struct {
		Registration string `json:"service_registration"`
	}
	if err := json.Unmarshal(out, &plan); err != nil {
		t.Fatalf("decode uninstall plan: %v\n%s", err, out)
	}
	if plan.Registration != "" {
		t.Fatalf("CLI found a shared registration under a Go test ancestor: %q", plan.Registration)
	}
}
