//go:build darwin

package webui

import (
	"encoding/xml"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

const installReceiptSuffix = ".service-owner"

// RemoveInstalledWebOwnership retires the installer's receipt after uninstall.
func RemoveInstalledWebOwnership(exe string) error {
	canonical, err := filepath.EvalSymlinks(filepath.Dir(exe))
	if err != nil {
		return err
	}
	canonical = filepath.Join(canonical, filepath.Base(exe))
	receipt := canonical + installReceiptSuffix
	if string(readOwnedServiceFile(receipt, 4096)) != canonical+"\n" {
		return nil
	}
	if err := os.Remove(receipt); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

var darwinWebInstallation = sync.OnceValue(func() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	account, err := user.LookupId(strconv.Itoa(os.Getuid()))
	if err != nil || !filepath.IsAbs(account.HomeDir) {
		return false
	}
	return ownsDarwinWebService(exe, account.HomeDir, []string{"/opt/homebrew/bin", "/usr/local/bin"})
})

func ownsDarwinWebService(exe, accountHome string, systemBins []string) bool {
	canonical, err := filepath.EvalSymlinks(exe)
	if err != nil || !filepath.IsAbs(canonical) {
		return false
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	for _, dir := range systemBins {
		if sameExecutable(canonical, filepath.Join(dir, "task-mecca")) {
			return true
		}
	}
	if sameExecutable(canonical, filepath.Join(accountHome, ".local", "bin", "task-mecca")) {
		return true
	}
	// The installer binds this small receipt to the final path; upgrades
	// replace the binary at that path and leave the receipt in place.
	if receipt := readOwnedServiceFile(canonical+installReceiptSuffix, 4096); string(receipt) == canonical+"\n" {
		return true
	}
	// A pre-receipt custom installation can prove ownership through the
	// existing registration in the OS account's home, independent of HOME.
	registration := filepath.Join(accountHome, "Library", "LaunchAgents", launchdWebLabel+".plist")
	return ownsLegacyDarwinRegistration(canonical, readOwnedServiceFile(registration, 64*1024))
}

func sameExecutable(canonical, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && resolved == canonical
}

func readOwnedServiceFile(path string, maxSize int64) []byte {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > maxSize {
		return nil
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != uint32(os.Getuid()) {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || int64(len(data)) > maxSize {
		return nil
	}
	return data
}

func ownsLegacyDarwinRegistration(canonical string, data []byte) bool {
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Dicts   []struct {
			Values []struct {
				XMLName xml.Name
				Text    string `xml:",chardata"`
				Items   []struct {
					XMLName xml.Name
					Text    string `xml:",chardata"`
				} `xml:",any"`
			} `xml:",any"`
		} `xml:"dict"`
	}
	if xml.Unmarshal(data, &plist) != nil || len(plist.Dicts) != 1 {
		return false
	}
	values := plist.Dicts[0].Values
	label, executable := false, ""
	for i := 0; i < len(values); i += 2 {
		if values[i].XMLName.Local != "key" || i+1 == len(values) {
			return false
		}
		key, value := strings.TrimSpace(values[i].Text), values[i+1]
		switch key {
		case "Program":
			// Program overrides ProgramArguments[0]. Task Mecca writes only
			// ProgramArguments, so an override cannot prove ownership.
			return false
		case "Label":
			if label || value.XMLName.Local != "string" || len(value.Items) != 0 || value.Text != launchdWebLabel {
				return false
			}
			label = true
		case "ProgramArguments":
			if executable != "" || value.XMLName.Local != "array" || len(value.Items) < 3 {
				return false
			}
			for _, arg := range value.Items {
				if arg.XMLName.Local != "string" {
					return false
				}
			}
			if value.Items[1].Text != "web" || value.Items[2].Text != "--foreground" || !filepath.IsAbs(value.Items[0].Text) {
				return false
			}
			executable = value.Items[0].Text
		}
	}
	return label && sameExecutable(canonical, executable)
}
