//go:build darwin

package webui

import (
	"bytes"
	"debug/buildinfo"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Only first start accepts evidence from the old updater. The backup is not
// authority to manage an existing job or to remove installation-wide data.
func legacyWebStartup() (bool, error) {
	if isolatedDarwinWebLaunch() {
		return false, errWebProcessTestIsolation
	}
	exe, err := currentDarwinWebExecutable()
	if err != nil || !hasLegacyUpgradeBackup(exe) {
		return false, errWebProcessTestIsolation
	}
	return true, nil
}

func hasLegacyUpgradeBackup(exe string) bool {
	if filepath.Base(exe) != "task-mecca" {
		return false
	}
	if _, err := os.Lstat(exe + installReceiptSuffix); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	current, err := os.Stat(exe)
	if err != nil || !ownedExecutable(current) {
		return false
	}
	file, err := os.OpenFile(exe+".previous", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !ownedExecutable(info) || os.SameFile(current, info) {
		return false
	}
	previous, err := buildinfo.Read(file)
	return err == nil && previous.Path == "github.com/silverkhan/TaskMecca/cmd/task-mecca" &&
		previous.Main.Path == "github.com/silverkhan/TaskMecca"
}

func ownedExecutable(info os.FileInfo) bool {
	owner, ok := info.Sys().(*syscall.Stat_t)
	return ok && owner.Uid == uint32(os.Getuid()) && info.Mode().IsRegular() &&
		info.Mode().Perm()&0100 != 0 && info.Mode().Perm()&0022 == 0
}

func startLegacyWebProcess(exe string, args []string, project string) (func(bool) error, error) {
	if isolatedDarwinWebLaunch() || !hasLegacyUpgradeBackup(exe) {
		return nil, errWebProcessTestIsolation
	}
	return enrollLegacyWebJob(exe, launchdWebPlistPath(), []byte(renderLaunchdPlist(exe, args, project)), launchdCommand)
}

func enrollLegacyWebJob(exe, path string, contents []byte, command func(string, ...string) ([]byte, error)) (func(bool) error, error) {
	if path == "" {
		return nil, errors.New("cannot determine the macOS account LaunchAgent path")
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("cannot enroll while a registration at %s exists or is unknown; preserving it", path)
	}
	if _, err := checkLaunchdWebJobWith(command, exe, path, false); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(webServiceDir(), 0755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".task-mecca-first-launch-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	info, infoErr := file.Stat()
	_, writeErr := file.Write(contents)
	if err := errors.Join(infoErr, writeErr, file.Close()); err != nil {
		return nil, err
	}
	// Publish the complete plist atomically without replacing a registration
	// created by another invocation since the initial inspection.
	if err := os.Link(file.Name(), path); err != nil {
		return nil, fmt.Errorf("could not reserve an empty launchd registration: %w", err)
	}
	stillOurs := func() bool {
		current, err := os.Lstat(path)
		return err == nil && os.SameFile(info, current) && bytes.Equal(readOwnedServiceFile(path, 64*1024), contents)
	}
	cleanup := func(stop bool) error {
		if !stillOurs() {
			return errors.New("first-start registration changed; preserving it")
		}
		active, err := checkLaunchdWebJobWith(command, exe, path, true)
		if err != nil {
			return err
		}
		if active {
			if !stop {
				return errors.New("launchd job appeared during first start; preserving it")
			}
			if _, err := command("bootout", launchdWebTarget()); err != nil {
				return fmt.Errorf("could not stop failed first-start job: %w", err)
			}
			if active, err := checkLaunchdWebJobWith(command, exe, path, true); err != nil || active {
				return errors.New("cannot confirm first-start job stopped; preserving registration")
			}
		}
		if !stillOurs() {
			return errors.New("first-start registration changed; preserving it")
		}
		return os.Remove(path)
	}
	if !stillOurs() {
		return nil, errors.New("first-start registration changed before bootstrap; preserving it")
	}
	if _, err := checkLaunchdWebJobWith(command, exe, path, false); err != nil {
		return nil, errors.Join(err, cleanup(false))
	}
	if _, err := command("bootstrap", launchdUserDomain(), path); err != nil {
		return nil, errors.Join(fmt.Errorf("first Web bootstrap failed: %w", err), cleanup(false))
	}
	return func(healthy bool) error {
		if !healthy {
			return cleanup(true)
		}
		if !stillOurs() {
			return errors.New("first-start registration changed; preserving it")
		}
		if active, err := checkLaunchdWebJobWith(command, exe, path, true); err != nil || !active {
			return errors.New("cannot verify enrolled launchd job; preserving registration")
		}
		// The verified registration is itself a supported ownership record.
		// Keep it usable even if a receipt could not be written beside the CLI.
		_ = preserveDarwinWebOwner(exe)
		return nil
	}, nil
}
