//go:build darwin

package webui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinWebOwnershipUsesInstallationEvidence(t *testing.T) {
	root := t.TempDir()
	account := filepath.Join(root, "account")
	bin := filepath.Join(root, "system", "bin")
	fixture := filepath.Join(root, "runner", "task-mecca")
	custom := filepath.Join(root, "custom & tools", "task-mecca")
	userInstalled := filepath.Join(account, ".local", "bin", "task-mecca")
	legacy := filepath.Join(root, "legacy", "task-mecca")
	registration := filepath.Join(account, "Library", "LaunchAgents", launchdWebLabel+".plist")
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{fixture, custom, userInstalled, legacy} {
		write(path, "old binary")
	}
	assert := func(path string, want bool) {
		t.Helper()
		if got := ownsDarwinWebService(path, account, []string{bin}); got != want {
			t.Fatalf("ownership for %s = %t, want %t", path, got, want)
		}
	}
	// Classification only receives local installation evidence. A missing
	// ancestor or an arbitrarily named runner cannot qualify this artifact.
	inheritedHome := filepath.Join(root, "inherited")
	inheritedBin := filepath.Join(inheritedHome, ".local", "bin", "task-mecca")
	write(inheritedBin, "fixture binary")
	t.Setenv("HOME", inheritedHome)
	t.Setenv("PATH", filepath.Dir(fixture))
	assert(fixture, false)
	assert(inheritedBin, false)
	assert(userInstalled, true)
	assert(custom, false)
	canonicalCustom, err := filepath.EvalSymlinks(custom)
	if err != nil {
		t.Fatal(err)
	}
	write(custom+installReceiptSuffix, canonicalCustom+"\n")
	write(fixture+installReceiptSuffix, canonicalCustom+"\n")
	assert(fixture, false)
	assert(custom, true)
	write(custom+".replacement", "new binary")
	if err := os.Rename(custom+".replacement", custom); err != nil {
		t.Fatal(err)
	}
	assert(custom, true)
	if err := RemoveInstalledWebOwnership(custom); err != nil {
		t.Fatal(err)
	}
	assert(custom, false)

	legacyXML := renderLaunchdPlist(legacy, []string{"web", "--foreground"}, root)
	for _, malformed := range []string{
		`<plist><dict><key>Label</key></dict></plist>`,
		strings.Replace(legacyXML, "<dict>", "<dict><key>Program</key><string>/other/tool</string>", 1),
		strings.Replace(legacyXML, "<string>web</string>", "<integer>1</integer><string>web</string>", 1),
		renderLaunchdPlist(legacy, []string{"uninstall", "--foreground"}, root),
		renderLaunchdPlist(legacy+"-other", []string{"web", "--foreground"}, root),
		`<plist><dict><key>Label</key><string>com.example.other</string><key>ProgramArguments</key><array><string>` + xmlText(legacy) + `</string><string>web</string><string>--foreground</string></array></dict></plist>`,
	} {
		write(registration, malformed)
		assert(legacy, false)
	}
	write(registration, legacyXML)
	assert(legacy, true)
	assert(fixture, false)
	legacyCanonical, err := filepath.EvalSymlinks(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := preserveDarwinWebOwner(legacyCanonical); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy+".new", []byte("new verified binary"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(legacy+".new", legacy); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(registration); err != nil {
		t.Fatal(err)
	}
	assert(legacy, true)
	if err := RemoveInstalledWebOwnership(legacy); err != nil {
		t.Fatal(err)
	}
	write(registration, legacyXML)
	if err := os.Rename(registration, registration+".copy"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(registration+".copy", registration); err != nil {
		t.Fatal(err)
	}
	assert(legacy, false)

	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(legacy, filepath.Join(bin, "task-mecca")); err != nil {
		t.Fatal(err)
	}
	assert(legacy, true)
	assert(filepath.Join(bin, "task-mecca"), true)
}
