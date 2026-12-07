//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package orchestration

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func openEvidenceDirectory(root string) (*os.File, error) {
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	const directory = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	for _, part := range strings.Split(strings.TrimPrefix(root, "/"), "/") {
		if part == "" {
			continue
		}
		next, err := unix.Openat(fd, part, directory, 0)
		_ = unix.Close(fd)
		if err != nil {
			return nil, &os.PathError{Op: "open evidence root", Path: root, Err: err}
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), root), nil
}

func openEvidenceInDirectory(root *os.File, name string) (*os.File, error) {
	return openEvidenceRelative(int(root.Fd()), name)
}

func openEvidenceRelative(root int, name string) (*os.File, error) {
	parent := root
	defer func() {
		if parent != root {
			_ = unix.Close(parent)
		}
	}()
	parts := strings.Split(name, "/")
	for _, part := range parts[:len(parts)-1] {
		next, err := unix.Openat(parent, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, &os.PathError{Op: "open evidence directory", Path: name, Err: err}
		}
		if parent != root {
			_ = unix.Close(parent)
		}
		parent = next
	}
	fd, err := unix.Openat(parent, parts[len(parts)-1], unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open evidence file", Path: name, Err: err}
	}
	f := os.NewFile(uintptr(fd), filepath.FromSlash(name))
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("evidence must be a regular file")
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
